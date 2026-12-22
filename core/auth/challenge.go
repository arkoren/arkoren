package auth

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"arkoren.dev/core/http/response"
	"arkoren.dev/core/http/router"
	"arkoren.dev/core/http/session"
	"arkoren.dev/core/service/cache"
)

// maxCredentialBody is the largest request body, in bytes, that a challenge or
// confirm route reads. Credential input is a short code or an assertion, so a
// small limit protects the route from oversized bodies.
const maxCredentialBody = 64 << 10

// SecondFactorChallenge is the body of the 202 response that tells a client its
// login needs a second factor, and which methods the user may choose from, in
// registration order. [Outcome.Challenge] returns it, and the client answers with
// a request to [Guard.ChallengeHandler].
//
// Example:
//
//	challenge := auth.SecondFactorChallenge{}
//	challenge.SecondFactor.Methods = []auth.Method{auth.MethodOTP}
//	body, err := json.Marshal(challenge) // {"second_factor":{"methods":["otp"]}}
type SecondFactorChallenge struct {
	// SecondFactor holds what the client needs to continue the login.
	SecondFactor struct {
		// Methods lists the user's enrolled second-factor methods, in
		// registration order. It is never empty in a challenge from [Guard.Begin].
		Methods []Method `json:"methods"`
	} `json:"second_factor"`
}

// Outcome is the result of [Guard.Begin]: either the user is logged in, or the
// login is parked until a second factor is verified. A login method returns it to
// the client with [Outcome.Response], so every method answers a parked login the
// same way. The zero Outcome is not complete and has no methods.
//
// Example:
//
//	outcome, err := guard.Begin(r, subject, auth.Factor{Method: auth.MethodPassword, Kind: auth.KindKnowledge})
//	if err != nil {
//		return err
//	}
//	return outcome.Response(w)
type Outcome struct {
	// complete is true when the user is logged in.
	complete bool

	// methods are the user's enrolled second-factor methods of a parked login.
	methods []Method
}

// Complete reports whether the user is logged in. When false, the login is
// parked and the request stays anonymous until a second factor is verified.
//
// Example:
//
//	if outcome.Complete() {
//		// Redirect into the application.
//	}
func (outcome Outcome) Complete() bool {
	return outcome.complete
}

// Methods returns a copy of the user's enrolled second-factor methods, in
// registration order. It is empty when the login is complete.
//
// Example:
//
//	fmt.Println(outcome.Methods()) // [otp]
func (outcome Outcome) Methods() []Method {
	return slices.Clone(outcome.methods)
}

// Challenge returns the body that asks the client for a second factor. For a
// complete login its methods are empty; use [Outcome.Response] unless you render
// the challenge yourself.
//
// Example:
//
//	body := outcome.Challenge()
//	fmt.Println(body.SecondFactor.Methods)
func (outcome Outcome) Challenge() SecondFactorChallenge {
	var challenge SecondFactorChallenge

	challenge.SecondFactor.Methods = outcome.Methods()

	return challenge
}

// Response writes the standard answer of a login route: 204 No Content when the
// login is complete, otherwise 202 Accepted with the JSON of
// [Outcome.Challenge]. The session cookie travels with it through the session
// middleware. It returns the error of the response writer.
//
// Example:
//
//	outcome, err := guard.Begin(r, subject, factor)
//	if err != nil {
//		return err
//	}
//	return outcome.Response(w)
func (outcome Outcome) Response(w http.ResponseWriter) error {
	if outcome.complete {
		return response.Status(w, http.StatusNoContent)
	}

	return response.JSON(w, http.StatusAccepted, outcome.Challenge())
}

// PendingLogin describes a login parked by [Guard.Begin]: who is waiting and
// which second-factor methods they can use.
//
// Example:
//
//	pending, err := guard.Pending(r)
//	if err != nil {
//		return err
//	}
//	fmt.Println(pending.Subject, pending.Methods)
type PendingLogin struct {
	// Subject is the user waiting to finish the login. It is for server-side use
	// only: the pending request is anonymous, so never send it to the client.
	Subject string

	// Methods are the user's enrolled second-factor methods, in registration order,
	// read when Pending ran.
	Methods []Method
}

// Begin is the single entry for every login method. Call it after the method
// verified its credential, passing every factor the login proved: a password
// login passes one, a passkey that proved possession and inherence passes two. The
// guard stamps each factor with its own clock, keeping only a supplied [Factor.At]
// that is earlier than that clock (a claim can age a factor, never refresh it). Begin looks
// subject up with the provider first: a deleted or disabled user is
// [ErrUnauthenticated], and other provider errors, including [ErrInvalidSubject],
// are returned unchanged. Passing no factor is an error.
//
// When the session is already logged in as subject, Begin adds the factors to
// the logged-in session (a factor with the same [Method] and [Kind] replaces the
// older one), keeps the login record, skips the second-factor rules, regenerates
// the session ID and returns a complete outcome. The user already passed every
// check, so a logged-in user who connects a provider or re-authenticates keeps
// the factors they have and is never challenged again. Because the login record
// stays, [Guard.RecentLogin] does not see such a silent re-login as a new login.
// A different subject, an anonymous session and a pending login take the path
// below.
//
// Otherwise, when the factors already reach [LevelMulti], Begin logs the user in
// without a challenge. If not, it asks every credential registered with
// [GuardOptions.SecondFactor] whether the user is enrolled. With no enrolled
// method it logs the user in; otherwise it replaces any logged-in user with a
// pending login that expires after [GuardOptions.ChallengeTTL], regenerates the
// session ID and returns an outcome that is not complete: the request stays
// anonymous until [Guard.ChallengeHandler] verifies a method. An error from an
// Enrolled function fails the login with that error and changes nothing.
//
// Logging in creates a [LoginRecord] for the device (see [Guard.Logins]) and
// removes the record of the login the session replaces, so Begin can also return
// the cache or lock errors of the record store; the session is then unchanged.
// A parked login creates its record when the challenge succeeds.
//
// Begin does not verify the credential: call it only after it checked out.
//
// Example:
//
//	outcome, err := guard.Begin(r, subject, auth.Factor{Method: auth.MethodPassword, Kind: auth.KindKnowledge})
//	if err != nil {
//		return err
//	}
//	return outcome.Response(w) // 204, or 202 with the methods to choose from
func (guard *Guard) Begin(r *http.Request, subject string, factors ...Factor) (Outcome, error) {
	if len(factors) == 0 {
		return Outcome{}, errors.New("auth: begin without a factor")
	}

	current, err := guard.session(r)

	if err != nil {
		return Outcome{}, err
	}

	user, err := guard.provider.Find(r.Context(), subject)

	if gone(err) {
		return Outcome{}, ErrUnauthenticated
	}

	if err != nil {
		return Outcome{}, err
	}

	// A session already logged in as this subject passed every check for it, so
	// the new factors join the existing login instead of replacing it.
	// It does not load grants, so a permission store outage cannot break a
	// second-factor or step-up login.
	stored, _, err := guard.active(r)

	if err == nil && stored.Subject == user.Subject {
		if err := guard.confirm(r, factors...); err != nil {
			return Outcome{}, err
		}

		return Outcome{complete: true}, nil
	}

	if err != nil && !errors.Is(err, ErrNoCredentials) {
		return Outcome{}, err
	}

	now := time.Now()

	var stamped []Factor

	for _, factor := range factors {
		stamped = withFactor(stamped, factor, now)
	}

	var methods []Method

	if NewIdentity(user.Subject, {
		Factors: stamped,
	}).Level() < LevelMulti {
		methods, err = enrolled(r.Context(), user.Subject, guard.settings.SecondFactor)

		if err != nil {
			return Outcome{}, err
		}
	}

	if len(methods) == 0 {
		if err := guard.start(r, current, user, stamped); err != nil {
			return Outcome{}, err
		}

		return Outcome{complete: true}, nil
	}

	waiting := pendingLogin{Subject: user.Subject, Factors: stamped, Version: hashVersion(user.Version), Expires: now.Add(guard.settings.ChallengeTTL).UTC()}

	if err := guard.release(r.Context(), current); err != nil {
		return Outcome{}, err
	}

	if err := current.Delete(sessionField); err != nil {
		return Outcome{}, err
	}

	if err := current.Put(pendingField, waiting); err != nil {
		return Outcome{}, err
	}

	current.Regenerate()

	return Outcome{methods: methods}, nil
}

// pending returns the unexpired pending login of current. An absent, unreadable
// or expired one is [ErrUnauthenticated]; expiry also clears it so a stale
// challenge cannot linger.
func (guard *Guard) pending(current *session.Session) (pendingLogin, error) {
	waiting, err := current.Get(pendingField)

	if missing(err) {
		return waiting, ErrUnauthenticated
	}

	if err != nil {
		return waiting, err
	}

	if !time.Now().Before(waiting.Expires) {
		if err := current.Delete(pendingField); err != nil {
			return waiting, err
		}

		return waiting, ErrUnauthenticated
	}

	return waiting, nil
}

// pendingUser returns the pending login of current and its user, loaded from the
// provider. A user deleted or disabled during the challenge, or whose
// [UserRecord.Version] differs from the one seen at [Guard.Begin] (compared in
// constant time), discards the pending login and is [ErrUnauthenticated]. It does
// not look at the attempt counter: [Guard.check] reserves attempts and reports
// the lockout, and [Guard.Pending] reads it.
func (guard *Guard) pendingUser(r *http.Request, current *session.Session) (pendingLogin, UserRecord, error) {
	waiting, err := guard.pending(current)

	if err != nil {
		return waiting, UserRecord{}, err
	}

	user, err := guard.provider.Find(r.Context(), waiting.Subject)

	if err != nil && !gone(err) {
		return waiting, UserRecord{}, err
	}

	if gone(err) || subtle.ConstantTimeCompare([]byte(waiting.Version), []byte(hashVersion(user.Version))) != 1 {
		if err := current.Delete(pendingField); err != nil {
			return waiting, UserRecord{}, err
		}

		return waiting, UserRecord{}, ErrUnauthenticated
	}

	return waiting, user, nil
}

// Pending returns the login parked by [Guard.Begin]: the subject and the
// second-factor methods the user can use now. It is read-only: it spends no
// attempt, so a page can call it freely to render the choice of methods (see
// [Guard.PendingHandler]). It returns [ErrUnauthenticated] when there is no
// pending login, it expired (which also clears it), the user was deleted or
// disabled, its [UserRecord.Version] changed (for example by a password change)
// in the meantime (which discards it), or the user is locked out by
// [GuardOptions.MaxAttempts]. Other provider, store and Enrolled errors pass
// through.
//
// Example:
//
//	pending, err := guard.Pending(r)
//	if err != nil {
//		return err
//	}
//	fmt.Println(pending.Methods)
func (guard *Guard) Pending(r *http.Request) (PendingLogin, error) {
	current, err := guard.session(r)

	if err != nil {
		return PendingLogin{}, err
	}

	waiting, _, err := guard.pendingUser(r, current)

	if err != nil {
		return PendingLogin{}, err
	}

	// Reading, not reserving: the user is locked out once no attempt is left.
	failures, err := guard.store.Get(r.Context(), guard.attempts.Key(waiting.Subject))

	if err != nil && !errors.Is(err, cache.ErrNotFound) {
		return PendingLogin{}, err
	}

	locked, err := guard.LockedOut(r.Context(), waiting.Subject)

	if err != nil {
		return PendingLogin{}, err
	}

	if locked || failures >= int64(guard.settings.MaxAttempts) {
		if err := current.Delete(pendingField); err != nil {
			return PendingLogin{}, err
		}

		return PendingLogin{}, ErrUnauthenticated
	}

	methods, err := enrolled(r.Context(), waiting.Subject, guard.settings.SecondFactor)

	if err != nil {
		return PendingLogin{}, err
	}

	return PendingLogin{Subject: waiting.Subject, Methods: methods}, nil
}

// PendingHandler returns the handler of the route that tells a client which
// second-factor methods it can use: GET answers 200 with {"methods":["otp"]}. It
// calls [Guard.Pending], so it spends no attempt, and returns its errors; an
// anonymous request without a pending login gets [ErrUnauthenticated]. Mount it
// on the same router stage as the login route, without [Require].
//
// Example:
//
//	web.Get("/login/second-factor", guard.PendingHandler(), auth.PendingOperation)
func (guard *Guard) PendingHandler() router.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		pending, err := guard.Pending(r)

		if err != nil {
			return err
		}

		return response.JSON(w, http.StatusOK, struct {
			Methods []Method `json:"methods"`
		}{pending.Methods})
	}
}

// ChallengeHandler returns the handler of the route that finishes a parked login
// (see [Guard.Begin]). It takes a JSON body {"method": "otp", ...}: "method"
// names one of the methods registered with [GuardOptions.SecondFactor] and the
// other members are that method's input, passed to [Credential.Verify]. In order,
// it:
//
//  1. finds the pending login, answering [ErrUnauthenticated] without one;
//  2. decodes the body and answers [ErrUnknownMethod] (422)
//     for a missing, unregistered or redirect-only method;
//  3. reserves one of the user's [GuardOptions.MaxAttempts] attempts, shared
//     across all methods and sessions, and answers [ErrUnauthenticated] once
//     they are used up, discarding the pending login;
//  4. answers [ErrInvalidCredential] for a method the user is not enrolled in, as
//     for a wrong code;
//  5. calls Verify. A wrong code ([ErrInvalidCredential]) keeps the attempt
//     counted, rotates the session ID, and discards the pending login on the last
//     attempt; any other error refunds the attempt and is returned;
//  6. on success logs the user in with the factors proved at Begin plus the
//     verified one (creating the [LoginRecord]), clears the attempt count,
//     rotates the session ID and answers 204.
//
// The attempt limit lives in the shared store, not the session, so a new
// session, a new Begin or requests forking one pending cookie in parallel cannot
// reset or exceed it. A lockout lets anyone who knows the subject delay that
// user's second factor, so also rate-limit by address. The handler needs
// [session.Middleware] but not [Require].
//
// Example:
//
//	web.Post("/login/second-factor", guard.ChallengeHandler(), auth.ChallengeOperation)
func (guard *Guard) ChallengeHandler() router.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		current, err := guard.session(r)

		if err != nil {
			return err
		}

		waiting, user, err := guard.pendingUser(r, current)

		if err != nil {
			return err
		}

		factor, failures, err := guard.check(r, waiting.Subject, guard.settings.SecondFactor, false)

		if errors.Is(err, errLockedOut) {
			if err := current.Delete(pendingField); err != nil {
				return err
			}

			return ErrUnauthenticated
		}

		if errors.Is(err, ErrInvalidCredential) {
			if failures >= int64(guard.settings.MaxAttempts) {
				if deleteErr := current.Delete(pendingField); deleteErr != nil {
					return deleteErr
				}
			}

			current.Regenerate()

			return err
		}

		if err != nil {
			return err
		}

		if err := guard.start(r, current, user, withFactor(waiting.Factors, factor, time.Now())); err != nil {
			return err
		}

		if err := guard.store.Delete(r.Context(), guard.attempts.Key(waiting.Subject)); err != nil {
			return err
		}

		if err := guard.store.Delete(r.Context(), guard.budgets.Key(waiting.Subject)); err != nil {
			return err
		}

		return response.Status(w, http.StatusNoContent)
	}
}

// ConfirmHandler returns the handler of the route that lets a logged-in user
// prove themselves again. It works like [Guard.ChallengeHandler] against the
// methods registered with [GuardOptions.StepUp], with the same body, order,
// shared attempt count and refund rule, except that there is no pending login:
// it requires an [Identity] with [Identity.Session] in the request context
// (install [Middleware] with [Guard.Authenticator] before it), answering
// [ErrUnauthenticated] otherwise, so a bearer token can never confirm. A user who
// used up their attempts, or who is locked out (the lockout blocks step-up too,
// and lasts up to 24 hours; see [GuardOptions.MaxAttempts] and [Guard.Unlock]),
// gets [ErrInvalidCredential], like a wrong code. On
// success it records the factor on the session (a factor with the same [Method]
// and [Kind] replaces the older one, so [Guard.Fresh] passes), gives back the
// attempt it reserved, rotates the session ID and answers 204. It leaves the
// count of wrong codes alone, so confirming one method never resets the limit on
// guessing another. The session this guard holds must be logged in as the
// identity's subject, otherwise the answer is [ErrUnauthenticated].
//
// Example:
//
//	web.With(auth.RequireSession()).Post("/confirm", guard.ConfirmHandler(), auth.ConfirmOperation)
func (guard *Guard) ConfirmHandler() router.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		identity, ok := FromContext(r.Context())

		if !ok || !identity.Session() {
			return ErrUnauthenticated
		}

		// The identity may come from another guard's authenticator, so the session
		// this guard writes to must hold the same user.
		stored, _, err := guard.valid(r)

		if errors.Is(err, ErrNoCredentials) || err == nil && stored.Subject != identity.Subject() {
			return ErrUnauthenticated
		}

		if err != nil {
			return err
		}

		factor, _, err := guard.check(r, identity.Subject(), guard.settings.StepUp, true)

		if errors.Is(err, errLockedOut) {
			return ErrInvalidCredential
		}

		if err != nil {
			return err
		}

		if err := guard.confirm(r, factor); err != nil {
			return err
		}

		// A confirmation does not clear the count: whoever holds the session and
		// one credential could otherwise reset the limit and keep guessing another.
		// The attempt it reserved goes back instead, so confirming costs nothing.
		guard.refund(r.Context(), identity.Subject())

		return response.Status(w, http.StatusNoContent)
	}
}

// confirm records freshly verified factors on the logged-in session and
// regenerates the session ID. A factor with the same method and kind as a
// recorded one replaces it (see withFactor). It returns [ErrUnauthenticated] when
// the session holds no logged-in user. It does not verify anything: callers call
// it only after the factors checked out.
func (guard *Guard) confirm(r *http.Request, factors ...Factor) error {
	current, err := guard.session(r)

	if err != nil {
		return err
	}

	stored, err := current.Get(sessionField)

	if missing(err) {
		return ErrUnauthenticated
	}

	if err != nil {
		return err
	}

	now := time.Now()

	for _, factor := range factors {
		stored.Factors = withFactor(stored.Factors, factor, now)
	}

	if err := current.Put(sessionField, stored); err != nil {
		return err
	}

	current.Regenerate()

	return nil
}

// MustAccept panics unless method is registered in the [GuardOptions.SecondFactor]
// or [GuardOptions.StepUp] registry. A module that cannot work without its
// method being accepted by the application's guard (a TOTP module whose
// enrolment routes assume challenges accept "otp") calls it at composition time,
// so a miswired application fails at startup instead of leaving users unable to
// log in. It reads only the immutable settings and is safe for concurrent use.
//
// Example:
//
//	guard.MustAccept(auth.MethodOTP)
func (guard *Guard) MustAccept(method Method) {
	registered := func(credential Credential) bool { return credential.Method == method }

	if slices.ContainsFunc(guard.settings.SecondFactor, registered) || slices.ContainsFunc(guard.settings.StepUp, registered) {
		return
	}

	panic(fmt.Sprintf("auth: guard does not accept method %q", method))
}
