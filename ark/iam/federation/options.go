package federation

import (
	"context"
	"errors"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/event"

	"arkoren.dev/ark/iam/internal/storage"
)

// Options configures [NewLinks]. Every field is optional and its zero value
// selects the default named on the field. When several literals are passed, a
// later non-zero field replaces the earlier one (see [options.Merge]); a hook
// of a later literal replaces the earlier hook, and a field cannot be reset to
// its zero value by a later literal.
//
// Example:
//
//	links, err := federation.NewLinks(provider, db, {
//		SignUp:   true,
//		Create:   createUser,
//		Fallback: hasPassword,
//	})
type Options struct {
	// Instance selects a named instance: the table is prefixed "<instance>_" and
	// the migration group gains ":<instance>". The name is 1 to 20 bytes of
	// [a-z0-9_] starting with a letter. The default, empty, is the default
	// instance.
	Instance string

	// Events publishes [LinkCreated], [LinkDeleted] and [AccountClaimed]. The
	// default, nil, publishes nothing.
	Events *event.Bus

	// SignUp lets a first login with an unknown external identity create a user
	// ([Options.Create]) and connect the identity to it, through
	// [Links.Resolve]. The default, false, makes such a login fail with
	// [ErrNoAccount] (403) and create nothing, so only people the application
	// already has can sign in with a provider: they log in another way and
	// connect it, or the application adds the user first. Logging in with an
	// identity already connected, and a logged-in user connecting a provider,
	// never need it. With true, a first login must carry an email the provider
	// proved ([auth.External.EmailVerified] and a nonempty email), or it fails
	// with [ErrEmailUnverified] (403) and creates nothing. [NewLinks] fails with
	// [ErrInvalidConfig] when it is true and no [Options.Create] is set. A
	// resolver made by [Links.Resolver] does not inherit it: see
	// [ResolverOptions.SignUp].
	SignUp bool

	// Create makes a local user for an external identity that is not connected
	// to anyone, during a logged-out login, when sign-up is enabled. It returns
	// the new user's subject; its errors pass through to the client (a taken
	// email is a 409 with the directory). One that wants to leave the identity
	// to the next function returns "" and no error. Use
	// [auth.External.EmailVerified] to decide whether the new user's email
	// counts as verified. The package never links by email: Create must not
	// return an existing user. A resolver's [ResolverOptions.Create] runs
	// before this one. Through the facade, an application function runs first
	// and the facade's after it. The default, nil, creates no user.
	Create func(ctx context.Context, external auth.External) (string, error)

	// TakeOver gives an identity whose email the provider verified to the
	// existing, never verified user who holds that address. A logged-out login
	// with an identity that is not connected calls it first, in the transaction
	// that connects the identity; this is how the real owner of an address
	// recovers an account that someone else registered with it before
	// verifying it. It works whether or not sign-up is enabled, because no user
	// is created.
	//
	// The function returns the subject to connect and log in, or "" when there
	// is none (no such user, or the user is verified), and it must leave
	// nothing the previous holder attached: the facade deletes the password,
	// connections, two-factor enrolment and tokens, marks the email verified
	// and rotates the user, all in the transaction of ctx, which a returned
	// error rolls back. It must only take over a user whose email was
	// unverified and only when [auth.External.EmailVerified] is true. A
	// disabled user is never logged in: the login is [auth.ErrUnauthenticated]
	// and everything rolls back. Through the facade, the facade's takeover runs
	// first and an application function only handles what it declined (returned
	// "" for). The default, nil, never links by email.
	TakeOver func(ctx context.Context, external auth.External) (string, error)

	// Fallback tells whether a user can still log in without their connections,
	// for example whether they have a password. The default, nil, means the
	// last connection of a user can never be removed. Through the facade, a user
	// has a fallback when the facade's check or the application's says so.
	Fallback func(ctx context.Context, subject string) (bool, error)

	// Verified tells whether a user's email is verified. [Links.ConnectHandler]
	// then answers 403 ([account.ErrEmailUnverified]'s problem) to an
	// unverified user: whoever registered an address first must not attach a
	// provider before its owner proves the address. The default, nil, admits
	// everyone, which is only right when the application enforces the rule
	// itself; the facade always sets it with the built-in users, and runs it
	// together with an application check so that a user is verified only when
	// every check says so.
	Verified func(ctx context.Context, subject string) (bool, error)
}

// ResolverOptions configures one [auth.Resolver] made by [Links.Resolver]. It
// holds the settings that may differ between providers sharing one connection
// store: whether a first login may create a user, the application's rule for
// creating it, and the claims to keep. When several literals are passed, a
// later non-zero field replaces the earlier one.
//
// Example:
//
//	resolve, err := links.Resolver({
//		SignUp: true,
//		Create: createWorkUser,
//	})
type ResolverOptions struct {
	// SignUp lets a first logged-out login with an unknown external identity
	// create a user for this resolver, as [Options.SignUp] does for
	// [Links.Resolve]. The default, false, is off whatever [Options.SignUp] says,
	// so a provider creates users only when its own resolver asks for it. With
	// true the identity must carry an email the provider proved, or the login
	// fails with [ErrEmailUnverified]; with false it fails with [ErrNoAccount].
	// The takeover of an unverified user ([Options.TakeOver]) is not affected by
	// it.
	SignUp bool

	// Create makes a local user for an unknown identity of this resolver, when
	// sign-up is enabled. It runs before [Options.Create] and follows its rules:
	// one that leaves the identity to the next function returns "" and no
	// error. With SignUp and no Create function in either place nothing could
	// create the user, so [Links.Resolver] logs one warning and the resolver
	// behaves as if sign-up were off. The default, nil, leaves it to
	// [Options.Create].
	Create func(ctx context.Context, external auth.External) (string, error)

	// KeepClaims names claims of this provider's verified identity that its
	// connections store, so the application can prefill a profile form from
	// [Links.List] (a name from Google, a login from GitHub). The default,
	// empty, keeps nothing. The claims are the provider's own suggestions: they
	// are unverified, never a basis for authorization, identity or matching
	// users, and each login can change them.
	//
	// A value is stored only when it is a JSON string, boolean or number, or a
	// list of strings; anything else is dropped with one warning per claim
	// name. Each login overwrites the claims it carries and keeps the rest, so
	// a provider that sends a claim only once (Apple's name, on the first
	// login) does not lose it, and a claim the provider stops sending stays
	// until the connection is removed. The stored JSON is capped at 8 KiB: an
	// update beyond it is skipped with a warning. They are stored at sign-up,
	// when a logged-in user connects the provider, and on every login (a failing
	// write never fails the login), and deleted with the connection (unlink,
	// [Links.UnlinkAll] and the forget hook).
	//
	// An empty name or a protocol claim (iss, sub, aud, exp, iat, nbf, nonce,
	// at_hash, auth_time, scope, azp, acr, amr) makes [Links.Resolver] fail with
	// [ErrInvalidConfig]. The connection store keeps nothing for [Links.Resolve]
	// and [Links.Link], which take no such setting.
	KeepClaims []string
}

// validate checks the settings no field can check alone.
func (settings Options) validate() error {
	if settings.SignUp && settings.Create == nil {
		return errors.New("SignUp needs a Create function")
	}

	return storage.ValidInstance(settings.Instance)
}
