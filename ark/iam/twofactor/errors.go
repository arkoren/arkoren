package twofactor

import (
	"errors"
	"net/http"

	"arkoren.dev/ark/iam/internal/storage"
	"arkoren.dev/foundation/problem"
)

// ErrNotMigrated is returned by [Factors.Ping] when the tables do not exist.
// Add [Factors.Migrations] to the application's migrator and run them.
//
// Example:
//
//	if errors.Is(factors.Ping(ctx), twofactor.ErrNotMigrated) {
//		// run the migrator
//	}
var ErrNotMigrated = storage.ErrNotMigrated

// ErrInvalidCode is the one answer to a wrong, expired, replayed or spent code,
// and to a user who has no such credential, so a response never tells which. It
// is a problem with status 422.
//
// Example:
//
//	_, err := factors.Verify(ctx, subject, "123456")
//	if errors.Is(err, twofactor.ErrInvalidCode) {
//		// ask for the code again
//	}
var ErrInvalidCode = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:twofactor:invalid-code",
	Title:  "Invalid code",
	Detail: "The code is incorrect or has already been used.",
	Status: http.StatusUnprocessableEntity,
})

// ErrAlreadyEnabled is returned by setup when the user already has an
// authenticator. Remove it first to enroll another. It is a problem with status
// 409.
//
// Example:
//
//	_, err := factors.Enroll(ctx, subject, "ada@example.com")
//	if errors.Is(err, twofactor.ErrAlreadyEnabled) {
//		// two-factor is already on
//	}
var ErrAlreadyEnabled = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:twofactor:already-enabled",
	Title:  "Two-factor already enabled",
	Detail: "Two-factor authentication is already enabled. Disable it before enrolling another authenticator.",
	Status: http.StatusConflict,
})

// ErrNotEnabled is returned when an operation needs an enabled authenticator
// and the user has none. It is a problem with status 409.
//
// Example:
//
//	_, err := factors.Regenerate(ctx, subject)
//	if errors.Is(err, twofactor.ErrNotEnabled) {
//		// enroll first
//	}
var ErrNotEnabled = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:twofactor:not-enabled",
	Title:  "Two-factor not enabled",
	Detail: "Two-factor authentication is not enabled.",
	Status: http.StatusConflict,
})

// ErrNotEnrolling is returned by [Factors.Activate] when the user never ran
// setup, so there is no pending secret to confirm. It is a problem with status
// 409.
//
// Example:
//
//	_, err := factors.Activate(ctx, subject, "123456")
//	if errors.Is(err, twofactor.ErrNotEnrolling) {
//		// call setup first
//	}
var ErrNotEnrolling = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:twofactor:not-enrolling",
	Title:  "No enrollment in progress",
	Detail: "Start the setup before confirming a code.",
	Status: http.StatusConflict,
})

// ErrThrottled is returned when too many wrong codes were entered while
// enabling two-factor. The response carries Retry-After in seconds. It is a
// problem with status 429.
//
// Example:
//
//	if errors.Is(err, twofactor.ErrThrottled) {
//		// wait for Retry-After
//	}
var ErrThrottled = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:twofactor:throttled",
	Title:  "Too many attempts",
	Detail: "Too many wrong codes. Try again later.",
	Status: http.StatusTooManyRequests,
})

// ErrInvalidConfig is wrapped by the errors of [NewFactors] for an unusable
// configuration.
//
// Example:
//
//	_, err := twofactor.NewFactors(nil, nil, nil, totp.Scheme{}, nil)
//	fmt.Println(errors.Is(err, twofactor.ErrInvalidConfig)) // true
var ErrInvalidConfig = errors.New("twofactor: invalid configuration")
