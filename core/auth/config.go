package auth

import (
	"context"
	"net/http"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/http/session"
	"arkoren.dev/foundation/problem"
)

// UserProviderOptions configures [NewUserProvider]. Several literals merge as
// described for [options.Merge]: a later non-zero field replaces an earlier one.
//
// Example:
//
//	users, err := auth.NewUserProvider(driver, {
//		Events: app.Events(),
//	})
type UserProviderOptions struct {
	// Events receives [UserForgotten] after a successful [UserProvider.Forget].
	// The default, nil, emits nothing. The bus is a shared service, not copied.
	Events *event.Bus
}

// MiddlewareOptions configures [Require], [RequireLevel], [RequireSession] and
// [Guard.RequireFresh]. Several literals merge as described for [options.Merge]:
// a later non-zero field replaces an earlier one.
//
// Example:
//
//	r.Use(auth.Require({
//		ErrorResponse: problem.Unauthorized("Bearer"),
//	}))
type MiddlewareOptions struct {
	// ErrorResponse is the problem returned for anonymous requests. The default,
	// a completely zero problem, is [ErrUnauthenticated] with a
	// "WWW-Authenticate: Bearer" challenge.
	ErrorResponse problem.Details

	// Events receives [Rejected] when the middleware rejects an anonymous
	// request. The default, nil, publishes nothing.
	Events *event.Bus
}

// Defaults of [GuardOptions].
const (
	// defaultChallengeTTL is how long a pending login waits for its second factor.
	defaultChallengeTTL = 5 * time.Minute

	// defaultMaxAttempts is how many wrong second factors discard a pending login.
	defaultMaxAttempts = 5

	// defaultMaxLogins is how many login records one user keeps.
	defaultMaxLogins = 50

	// defaultFresh is how recently a factor must have been verified to count as
	// fresh.
	defaultFresh = 15 * time.Minute
)

// GuardOptions configures [NewGuard]. Every field is optional and its zero value
// selects the default named on the field. Several literals merge as described
// for [options.Merge]: a later non-zero field replaces an earlier one, and a
// later SecondFactor or StepUp list replaces the earlier list whole, so give the
// complete list in one literal. A negative duration or count is a construction
// error; none of these limits can be turned off.
//
// Example:
//
//	guard, err := auth.NewGuard(users, store, {
//		ChallengeTTL: 10 * time.Minute,
//		MaxAttempts:  3,
//		SecondFactor: {
//			totp.Credential(),
//		},
//	})
type GuardOptions struct {
	// Handle selects the request session bridge shared with
	// [session.Middleware], so one application can run several independent
	// sessions. The default, the zero handle, is the default bridge. It changes
	// neither cookie nor storage policy.
	Handle session.Handle

	// ChallengeTTL is how long a pending login (see [Guard.Begin]) accepts its
	// second factor. The default, zero, is five minutes.
	ChallengeTTL time.Duration

	// MaxAttempts is how many credential checks, each reserved by
	// [Guard.ChallengeHandler] or [Guard.ConfirmHandler] before the credential
	// is verified, one user gets within a ChallengeTTL window, across all
	// methods and sessions, before a pending login is discarded and the user is
	// locked out of the second factor and of step-up. The first lockout lasts
	// the window. Every wrong second-factor code also counts against a 24 hour
	// budget per user that lasts across windows (a wrong step-up code counts
	// only when it uses up the window's attempts, so occasional typos never add
	// up): each time it grows by MaxAttempts, or a window's attempts are used
	// up, a lockout starts that is twice as long as the previous one (window x
	// 2^n, capped at 24 hours, or at the window when that is longer). So
	// staying just under the limit in every window does not avoid the lockout.
	// The budget expires 24 hours after its first failure (not after the last),
	// and a successful challenge or [Guard.Unlock] clears it. Lockouts chain:
	// anyone who knows the password can keep a user locked out of the second
	// factor and of step-up for up to 24 hours at a time, so treat a lockout as
	// a sign that the password is compromised and reset it.
	// [SecondFactorLocked] reports each lockout (see Events). A check that
	// fails with an infrastructure error is refunded. The default, zero, is
	// five.
	MaxAttempts int

	// SecondFactor lists the credentials that may finish a parked login, in
	// registration order, which is the order of [Outcome.Methods]. A user who is
	// enrolled in any of them, and whose login did not already prove two kinds
	// of factor, must present one of their enrolled methods before
	// [Guard.Begin] logs them in; [Guard.ChallengeHandler] verifies it. Core
	// never imports the module that owns the credential: it receives plain
	// functions in a [Credential]. The default, empty, registers none.
	// [NewGuard] rejects a duplicate method within this list, an empty method
	// and a nil [Credential.Enrolled]. The same credential may also be listed
	// in StepUp. The list is copied.
	SecondFactor []Credential

	// StepUp lists the credentials that may re-prove a logged-in user, in
	// registration order, which is the order of the methods in
	// [ErrStepUpRequired]: [Guard.ConfirmHandler] verifies one and records the
	// factor on the session, and [Guard.Fresh] counts only these methods as
	// fresh when the user has one enrolled. List the methods a user can use to
	// prove themselves again, such as the password and an authenticator, not a
	// federated login. The default, empty, registers none. [NewGuard] applies
	// the same checks as for SecondFactor. The list is copied.
	StepUp []Credential

	// FreshFor is how recent a factor must be for [Guard.Fresh] to accept it.
	// The default, zero, is 15 minutes. [Guard.RequireFresh] takes its own
	// window per route.
	FreshFor time.Duration

	// DisableDevices stops login records from keeping the User-Agent and client
	// address of each login, which is what makes the device list readable. The
	// default, false, keeps both. With true the records hold only IDs and
	// times. Both values are personal data; they are never put in telemetry or
	// events.
	DisableDevices bool

	// ClientIP finds the address of a login record. The default, nil, is the
	// host of r.RemoteAddr, which behind a reverse proxy is the proxy. Behind a
	// proxy, pass a function that trusts forwarded headers only from your
	// proxies: ratelimit.TrustedProxyKey (package core/http/middleware/ratelimit)
	// returns such a function. It reports IPv4 addresses as they are but
	// reduces IPv6 addresses to their /64 prefix, which is what the record then
	// stores. The result is cut to 255 bytes.
	ClientIP func(*http.Request) string

	// MaxLogins is how many login records one user keeps. The default, zero, is
	// 50. A new login beyond it drops the oldest record, which logs that device
	// out.
	MaxLogins int

	// Events receives [SecondFactorLocked] when a user is locked out of the
	// second factor. The default, nil, publishes nothing.
	Events *event.Bus

	// SessionLifetime is the maximum session lifetime configured on
	// [session.Middleware] with [session.Options.MaxLifetime], which the session
	// package does not expose to other packages. A user's list of login records
	// lives that long after its last write, and a record older than it is never
	// listed and is removed by the next write, so no record outlives its
	// sessions. The default, zero, is [session.DefaultMaxLifetime]; set it when
	// the middleware uses another value. It cannot express a disabled maximum.
	SessionLifetime time.Duration

	// Grants loads the roles and scopes of a logged-in user, typically from an
	// application-owned permission store. [Guard.Authenticator] calls it once per
	// authenticated request, after the provider has found the user and the login
	// record check has passed, and puts the result on the [Identity] with
	// [IdentityOptions.Roles] and [IdentityOptions.Scopes], so gate rules such as
	// gate.HasPermission and gate.HasRole can read them. It is not called for
	// anonymous, pending or rejected requests, nor by [Guard.Begin].
	//
	// Grants receives the request context and the subject. Both returned slices
	// are copied into the identity; nil and empty mean none. Roles should be the
	// expanded set (every role the user holds, including the roles those
	// include), because rules compare names and never expand a hierarchy. Scopes
	// are the user's effective permission names.
	//
	// An error stops authentication: the authenticator returns it wrapped as
	// "auth: load grants: ...", the request fails, and no identity without roles
	// and scopes is ever produced. The wrapping keeps [errors.Is] working, so, as
	// with any [Authenticator], an error matching [ErrNoCredentials] makes the
	// request anonymous instead.
	//
	// Cost and availability: it runs on every authenticated session request, so
	// an outage of its store fails every logged-in request, and its latency adds
	// to each one. Cache inside it (for example with cache.Remember and a short
	// TTL) and clear the entry when grants change; a cached result delays
	// revocation by up to its lifetime.
	//
	// Security: once Grants is set, session identities carry scopes, so they pass
	// gate.HasScopes and gate.HasPermission routes that previously only bearer
	// tokens could pass. Every such route reachable with the session cookie
	// needs CSRF protection. For example, an /api group that skips
	// csrf.Middleware because "only tokens call it" must not run
	// session.Middleware and this authenticator: mount it on a router that
	// authenticates with auth.Bearer alone, or keep CSRF in front of it.
	//
	// The default, nil, gives session identities no roles and no scopes.
	Grants func(ctx context.Context, subject string) (roles, scopes []string, err error)
}
