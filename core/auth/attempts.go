package auth

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"arkoren.dev/core/service/cache"
	"arkoren.dev/foundation/problem"
)

// check runs one credential check for subject against credentials: it decodes the
// request body, finds the method it names, reserves an attempt, asks the
// credential whether the user is enrolled and calls its Verify. It is the shared
// body of [Guard.ChallengeHandler] and [Guard.ConfirmHandler]. It returns the
// verified factor (method and kind filled from the credential, not yet stamped)
// and the user's attempt count after the reservation.
//
// An unknown method, or one without Verify, is [ErrUnknownMethod] before any
// attempt is reserved. The attempt is then reserved with an atomic increment
// before anything is verified, so concurrent requests each get a distinct count
// and at most [GuardOptions.MaxAttempts] of them pass: a read followed by a later
// increment would let every request that read the counter before the limit
// through. A count over the limit, or a lockout in force (see [Guard.reject]),
// returns errLockedOut and keeps the reservation. stepUp says the check belongs to
// [Guard.ConfirmHandler]; it only changes how [Guard.reject] counts a wrong code.
// A method the user is not enrolled in is [ErrInvalidCredential], counted like a
// wrong code so the two cannot be told apart. An error wrapping
// [ErrInvalidCredential] from Verify stays counted; any other error from Enrolled
// or Verify refunds the attempt and is returned unchanged.
func (guard *Guard) check(r *http.Request, subject string, credentials []Credential, stepUp bool) (Factor, int64, error) {
	// core/http/request imports this package, so the body is decoded here
	// instead of with request.JSON, with its own size limit. Every decoding
	// failure, including an oversized body, is a 400 here; the body is never
	// partly trusted, and no attempt is reserved yet.
	var body map[string]jsontext.Value

	if err := json.UnmarshalRead(http.MaxBytesReader(nil, r.Body, maxCredentialBody), &body); err != nil {
		return Factor{}, 0, problem.BadRequest().Derive({
			Detail: "The request body is not a JSON object.",
			Cause:  err,
		})
	}

	var method Method

	if raw, ok := body["method"]; !ok || json.Unmarshal(raw, &method) != nil {
		return Factor{}, 0, ErrUnknownMethod
	}

	index := slices.IndexFunc(credentials, func(credential Credential) bool {
		return credential.Method == method && credential.Verify != nil
	})

	if index < 0 {
		return Factor{}, 0, ErrUnknownMethod
	}

	credential := credentials[index]

	delete(body, "method")

	input, err := json.Marshal(body)

	if err != nil {
		return Factor{}, 0, err
	}

	ctx := r.Context()

	locked, err := guard.LockedOut(ctx, subject)

	if err != nil {
		return Factor{}, 0, err
	}

	if locked {
		return Factor{}, 0, errLockedOut
	}

	failures, _, err := guard.store.IncrementWithTTL(ctx, guard.attempts.Key(subject), 1, guard.settings.ChallengeTTL)

	if err != nil {
		return Factor{}, 0, err
	}

	if failures > int64(guard.settings.MaxAttempts) {
		return Factor{}, failures, errLockedOut
	}

	// An infrastructure failure, unlike a wrong code, is not the user's doing, so
	// the attempt goes back.
	refund := func(cause error) (Factor, int64, error) {
		guard.refund(ctx, subject)

		return Factor{}, failures, cause
	}

	ok, err := credential.Enrolled(ctx, subject)

	if err != nil {
		return refund(err)
	}

	if !ok {
		return Factor{}, failures, guard.reject(ctx, subject, failures, stepUp, ErrInvalidCredential)
	}

	factor, err := credential.Verify(r, subject, input)

	if errors.Is(err, ErrInvalidCredential) {
		return Factor{}, failures, guard.reject(ctx, subject, failures, stepUp, err)
	}

	if err != nil {
		return refund(err)
	}

	factor.Method = credential.Method

	if factor.Kind == "" {
		factor.Kind = credential.Kind
	}

	return factor, failures, nil
}

// LockedOut reports whether subject is inside a second-factor lockout, the
// escalating block that [Guard.ChallengeHandler] and [Guard.ConfirmHandler]
// start when a user uses up their [GuardOptions.MaxAttempts] (see
// [SecondFactorLocked]). While it lasts every challenge or confirmation of the
// subject fails without verifying anything, in any session. It only reads the
// lockout entry, which expires on its own: it reserves no attempt, counts no
// failure and never starts or extends a lockout, so it is safe to call on every
// request. A cache failure is returned with false; decide for yourself whether to
// fail closed.
//
// Use it for control flow, such as a login route that must not refund a login
// throttle while the user is locked, because a correct password then only parks
// a pending login that cannot finish. Do not use [SecondFactorLocked] for that:
// [event.Bus.Emit] logs listener errors instead of returning them, so a failing
// listener would fail open.
//
// Example:
//
//	locked, err := guard.LockedOut(ctx, subject)
//	if err != nil {
//		return err
//	}
//	if locked {
//		return errors.New("second factor locked")
//	}
func (guard *Guard) LockedOut(ctx context.Context, subject string) (bool, error) {
	_, err := guard.store.Get(ctx, guard.locks.Key(subject))

	if errors.Is(err, cache.ErrNotFound) {
		return false, nil
	}

	return err == nil, err
}

// reject is called with every wrong credential check of subject and always
// returns cause, so the handler's wrong-code cleanup (discarding the pending
// login, rotating the session ID) runs whatever happens to the cache. Each call
// adds one failure to the subject's 24 hour budget ([budgetTTL]), which is what
// escalates: with n = (budget-1) / MaxAttempts, the lockout lasts the challenge
// window doubled n times, capped at [maxLockout] (or at the window when that is
// longer). A lockout starts when the window's attempts are used up (failures >=
// MaxAttempts) or when the budget reaches a multiple of MaxAttempts, so an
// attacker who stays under the limit in every window is locked too, after
// enough windows.
//
// The lock is written with [cache.Cache.Add] so that, when several requests see
// the condition at once, one creates it and publishes [SecondFactorLocked]; the
// others find it in place and publish nothing. A wrong step-up code (stepUp) only
// counts once it uses up the window's attempts; see the first lines of the body.
// The writes ignore cancellation of ctx. A cache failure while counting or
// locking is logged and swallowed: it must not turn a wrong code into a server
// error, and the window counter has already refused further checks past the
// limit.
func (guard *Guard) reject(ctx context.Context, subject string, failures int64, stepUp bool, cause error) error {
	limit := int64(guard.settings.MaxAttempts)

	// A wrong step-up code of a logged-in user is a typo far more often than a
	// guess, so it escalates only once it has used up the window's attempts,
	// where it is a lockout anyway. Wrong second-factor codes always count.
	if stepUp && failures < limit {
		return cause
	}

	// The counters and the lock are written even when the request is canceled
	// (a client that hangs up after a wrong code must not skip the lockout), like
	// the refund of an attempt.
	ctx = context.WithoutCancel(ctx)

	budget, _, err := guard.store.IncrementWithTTL(ctx, guard.budgets.Key(subject), 1, budgetTTL)

	if err != nil {
		slog.ErrorContext(ctx, "auth: count second-factor failure", "error", err)

		return cause
	}

	if failures < limit && budget%limit != 0 {
		return cause
	}

	window := guard.settings.ChallengeTTL
	longest := max(window, maxLockout)
	duration := window

	for range (budget - 1) / limit {
		if duration >= longest {
			break
		}

		duration *= 2
	}

	duration = min(duration, longest)
	until := time.Now().Add(duration).UTC()

	added, err := guard.store.Add(ctx, guard.locks.Key(subject, {
		TTL: duration,
	}), until)

	if err != nil {
		slog.ErrorContext(ctx, "auth: lock second factor", "error", err)

		return cause
	}

	if added {
		guard.settings.Events.Emit(ctx, SecondFactorLocked, SecondFactorLockedEvent{Subject: subject, Until: until})
	}

	return cause
}

// Unlock ends the second-factor lockout of subject at once and forgets its
// escalation: it deletes the lockout, the 24 hour failure budget and the current
// window's attempt count, so the user has [GuardOptions.MaxAttempts] fresh
// attempts and the next lockout starts again at one window. Call it where the
// application has proven the user another way: after a password reset, from an
// administrator's console, or from a recovery flow. It is safe to call for a
// subject that is not locked.
//
// A lockout is not only an attacker's slowdown: anyone who holds the password can
// start pending logins and spend the attempts, chaining lockouts of up to 24
// hours each, which locks the real user out of the second factor and of step-up.
// Treat a [SecondFactorLocked] event as a sign that the password is known to
// someone else, and reset it when you unlock. It returns the first cache error.
// The lockout entry is deleted last, so a partial failure leaves the user locked
// (never unlocked with the old escalation still counted); call it again.
//
// Example:
//
//	if err := guard.Unlock(ctx, subject); err != nil {
//		return err
//	}
func (guard *Guard) Unlock(ctx context.Context, subject string) error {
	if err := guard.store.Delete(ctx, guard.budgets.Key(subject)); err != nil {
		return err
	}

	if err := guard.store.Delete(ctx, guard.attempts.Key(subject)); err != nil {
		return err
	}

	return guard.store.Delete(ctx, guard.locks.Key(subject))
}

// refund gives one reserved attempt of subject back. It adds -1 with a TTL
// instead of calling Decrement, which on a counter that expired or was cleared
// meanwhile would create one that never expires. Its error is ignored on
// purpose: a failed refund leaves the attempt counted, which is the safe side,
// and cannot change the outcome of a request that already succeeded or failed.
// The context is detached so a canceled request still gives the attempt back.
func (guard *Guard) refund(ctx context.Context, subject string) {
	_, _, _ = guard.store.IncrementWithTTL(context.WithoutCancel(ctx), guard.attempts.Key(subject), -1, guard.settings.ChallengeTTL)
}
