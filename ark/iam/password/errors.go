package password

import (
	"errors"
	"net/http"

	"arkoren.dev/foundation/problem"
)

// ErrInvalidCredentials is the one answer to a failed login or password check:
// unknown user, wrong password, user without a password or disabled user. It is
// a problem with status 422.
//
// Example:
//
//	_, err := verifier.Authenticate(ctx, "ada@example.com", "wrong")
//	if errors.Is(err, password.ErrInvalidCredentials) {
//		// show "wrong email or password"
//	}
var ErrInvalidCredentials = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:password:invalid-credentials",
	Title:  "Invalid credentials",
	Detail: "The identifier or password is incorrect.",
	Status: http.StatusUnprocessableEntity,
})

// ErrInvalidPassword is returned when a new password fails the policy (by
// default 8 to 72 bytes; see [Options.Policy]). It is a problem with status 422.
//
// Example:
//
//	err := verifier.Set(ctx, subject, "short")
//	fmt.Println(errors.Is(err, password.ErrInvalidPassword)) // true
var ErrInvalidPassword = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:password:invalid-password",
	Title:  "Invalid password",
	Detail: "The password does not meet the requirements.",
	Status: http.StatusUnprocessableEntity,
})

// ErrInvalidToken is returned for a reset link that is malformed, forged,
// expired or already used (the password it was bound to has changed). One
// answer covers all of them, so a client learns nothing about which. It is a
// problem with status 422.
//
// Example:
//
//	_, err := verifier.Reset(ctx, signed, "a new password")
//	if errors.Is(err, password.ErrInvalidToken) {
//		// ask the user to request a new link
//	}
var ErrInvalidToken = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:password:invalid-token",
	Title:  "Invalid token",
	Detail: "The token is invalid or has expired.",
	Status: http.StatusUnprocessableEntity,
})

// ErrThrottled is returned by the login and change handlers when too many
// attempts were made. The response carries Retry-After in seconds. It is a
// problem with status 429.
//
// Example:
//
//	if errors.Is(err, password.ErrThrottled) {
//		// wait for Retry-After
//	}
var ErrThrottled = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:password:throttled",
	Title:  "Too many attempts",
	Detail: "Too many failed attempts. Try again later.",
	Status: http.StatusTooManyRequests,
})

// ErrInvalidConfig is wrapped by the errors of [NewVerifier] for an unusable
// configuration.
//
// Example:
//
//	_, err := password.NewVerifier(nil, nil, nil, nil, nil, password.Users{})
//	fmt.Println(errors.Is(err, password.ErrInvalidConfig)) // true
var ErrInvalidConfig = errors.New("password: invalid configuration")

// ErrIdentifierTaken is what [Users.Create] returns, or wraps, when the
// identifier already belongs to a user. [Verifier.RegisterHandler] answers the
// same 202 as for a new user and notifies the owner instead of revealing it, so
// the error never reaches the client. It is a plain error, not a problem: with
// the built-in directory the facade maps its own [account.ErrEmailTaken] to it.
//
// Example:
//
//	create := func(ctx context.Context, identifier string) (string, error) {
//		if exists(identifier) {
//			return "", password.ErrIdentifierTaken
//		}
//		return insert(ctx, identifier)
//	}
var ErrIdentifierTaken = errors.New("password: identifier taken")
