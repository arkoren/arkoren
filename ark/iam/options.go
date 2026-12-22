package iam

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/event"
	"arkoren.dev/core/http/session"
	"arkoren.dev/core/service/queue"

	"arkoren.dev/ark/iam/internal/storage"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default named on the field. When several literals are passed, a later
// non-zero field replaces the earlier one (see [options.Merge]): a list, a
// feature part or a hook of a later literal replaces the earlier one whole, and
// a field cannot be reset to its zero value by a later literal.
//
// Each feature is off until its part is given: [Options.Password],
// [Options.TwoFactor], [Options.Tokens], [Options.Permissions],
// [Options.Providers] and [Options.Account] enable what they configure, so the
// call site states what is on. A part is built by its constructor
// ([NewPassword], [NewTwoFactor], [NewTokens], [NewPermissions], [NewProvider],
// [NewAccount], [NewDirectory], [NewUsers]); a part that no constructor built,
// such as an empty literal, never counts as the feature being off or on with
// defaults: [New] fails with [ErrInvalidConfig] naming it. To follow a
// configuration flag, build the literal in an if and pass it as a second layer.
//
// Two more settings stay off until the application asks for them: the ways new
// users appear on their own, self-service registration
// ([password.Options.Registration]) and sign-up with a provider
// ([ProviderOptions.SignUp]). Until one is enabled the application adds users
// itself, through [IAM.Directory] or its own users. Nested literals such as
// [Options.Guard] and [Options.Session] are replaced whole by a later literal,
// so a refinement repeats the fields it wants to keep.
//
// Example:
//
//	scheme := totp.New("Acme") // the name authenticator apps show for this account
//	identity, err := iam.New(db, store, {
//		Password:  iam.NewPassword(hasher),
//		TwoFactor: iam.NewTwoFactor(scheme, cipher),
//		Tokens:    iam.NewTokens(),
//		Providers: {
//			iam.NewProvider(google),
//			iam.NewProvider(github, {
//				SignUp: true,
//			}),
//		},
//	})
type Options struct {
	// Instance selects a named instance for every package: tables are prefixed
	// "<instance>_" and migration groups gain ":<instance>", so two facades can
	// share one database. The name is 1 to 20 bytes of [a-z0-9_] starting with
	// a letter. The default, empty, is the default instance. The literals of
	// the parts never set it: [New] fails with [ErrInvalidConfig] when they do.
	Instance string

	// Events publishes the events of every package on the bus: account,
	// password, two-factor, token and connection changes, and the core
	// [auth.CredentialEnrolled]. Events carry subjects only, never tokens,
	// codes or email addresses. The guard publishes [auth.SecondFactorLocked] on
	// it too, for your own listeners; the facade never depends on events,
	// because a failing listener must not change a decision. A part literal or
	// [Options.Guard] may name another bus for its own events. The default, nil,
	// publishes nothing.
	Events *event.Bus

	// Queue is the dispatcher on which the module stores its background work,
	// the emails of [password.Options.Reset] and [account.Options.Verification].
	// The module owns those jobs: it stores them on this dispatcher from the
	// request and sends the emails, through the mailer given to the reset and
	// verification, in the worker that runs [IAM.RegisterJobs]. Enabling reset
	// or verification without Queue makes [New] fail with [ErrInvalidConfig].
	// The jobs run on the queue [QueueName]; a consumer restricted with
	// queue.ConsumerOptions.Queues must list it. The default, nil, is valid
	// only without those two features. The literals of the parts never set it.
	Queue *queue.Dispatcher

	// ClientIP selects the address used by login records and all facade
	// throttles. Return an address without its port; throttles apply IPv6 /64
	// grouping independently. The function and its captures remain shared after
	// construction. Trust forwarded headers only from explicitly trusted
	// proxies, for example with arkoren.dev/core/http/clientip. The default,
	// nil, is the host of RemoteAddr: forwarding headers are ignored, which
	// behind a reverse proxy gives every user the proxy's counter.
	ClientIP func(*http.Request) string

	// SessionLifetime is the absolute lifetime of a login, set once for the
	// session middleware and the guard together; they must agree or login
	// records would outlive or undercut their sessions. The default, zero, is
	// [session.DefaultMaxLifetime], 24 hours; a negative value makes [New] fail
	// with [ErrInvalidConfig]. It replaces [auth.GuardOptions.SessionLifetime]
	// and [session.Options.MaxLifetime].
	SessionLifetime time.Duration

	// KeepPersonalTokens limits what a password change and enabling two-factor
	// revoke to the user's device tokens. The default, false, revokes every
	// token, personal ones included: someone who stole the password can log in
	// and create a personal token, and a user who then changes the password, or
	// protects the account with two-factor, would otherwise leave that token
	// working. Keep personal tokens only when your users rely on long-lived
	// tokens for scripts and integrations and you accept that trade-off; they
	// can still revoke them one by one. It has no effect without
	// [Options.Tokens]. A password reset always revokes every token, whatever
	// this says.
	KeepPersonalTokens bool

	// OnEmailProven runs when a completed password reset, or a provider login
	// that verified the email of an unverified user and took the account over,
	// proved the mailbox of a user whose email was not verified. It runs in that
	// transaction and after the built-in purge of connections, authenticator,
	// recovery codes and tokens. Use it to delete what the application or a
	// module registered through [Options.SecondFactor] or [Options.StepUp]
	// (passkeys, say) may have attached in the meantime; the facade cannot know
	// of them. An error rolls the reset or the login back. It does not run when
	// the email was already verified. The default, nil, runs nothing.
	OnEmailProven func(ctx context.Context, subject string) error

	// Guard customizes the [auth.Guard] the facade builds (the step-up window,
	// the attempt limit, the login limit). The facade's own settings win over
	// it: the session lifetime ([Options.SessionLifetime]), the session handle
	// (always the default one, which the provider handlers of ark/oauth use),
	// the client address source ([Options.ClientIP]) and, with
	// [Options.Permissions], the grants loader. Without [Options.Permissions] it
	// may set its own Grants. The event bus of [Options.Events] is used unless
	// Guard names another, for example to send the guard's events elsewhere.
	// Its credential registries are kept and the facade's are appended after
	// them: register second-factor and step-up credentials with
	// [Options.SecondFactor] and [Options.StepUp], not here, because a
	// credential registered here would be listed to users before the built-in
	// ones, and a method the facade also registers makes [New] fail with
	// [ErrInvalidConfig] as a duplicate.
	Guard auth.GuardOptions

	// Session customizes the session middleware that [IAM.Middleware]
	// installs (cookie name, domain, renewal). The facade's settings win over
	// it: the maximum lifetime ([Options.SessionLifetime]) and the default
	// handle, which the guard and the provider handlers of ark/oauth use.
	Session session.Options

	// SecondFactor registers more second-factor credentials after the built-in
	// ones, for third-party modules such as a passkey package. Methods are
	// listed to users in registration order. The default, empty, adds none.
	SecondFactor []auth.Credential

	// StepUp registers more step-up credentials after the built-in ones, for
	// third-party modules. Federated logins are not a step-up method by
	// default. The default, empty, adds none.
	StepUp []auth.Credential

	// Authenticator adds authenticators after the guard's and the token
	// issuer's, for example one that verifies JWTs, to the chain of
	// [IAM.Middleware]. The default, empty, adds none.
	Authenticator []auth.Authenticator

	// Users replaces the built-in users table with the application's own; see
	// [NewUsers]. The default, nil, uses the built-in directory, which
	// identifies users by email. It cannot be combined with
	// [Options.Directory]: [New] fails with [ErrInvalidConfig].
	Users *Users

	// Directory configures the built-in users table, email verification and the
	// lifetime of its links; see [NewDirectory]. The default, nil, builds the
	// directory without verification: the built-in users are not a feature
	// that can be off. It cannot be combined with [Options.Users].
	Directory *Directory

	// Password turns login, password confirmation and change on; see
	// [NewPassword]. The default, nil, leaves them off.
	Password *Password

	// TwoFactor turns the TOTP authenticator and recovery codes on; see
	// [NewTwoFactor]. The default, nil, leaves them off.
	TwoFactor *TwoFactor

	// Tokens turns personal access tokens and device tokens on; see
	// [NewTokens]. The default, nil, leaves them off.
	Tokens *Tokens

	// Permissions turns the permission store on; see [NewPermissions]. The
	// default, nil, leaves it off.
	Permissions *Permissions

	// Account turns GET /account on; see [NewAccount]. The default, nil,
	// mounts no route; [IAM.Account] still answers with the subject and the
	// email facts.
	Account *Account

	// Providers lists the external identity providers, each built by
	// [NewProvider]. A provider is mounted under its name, and the facade maps
	// its verified identities to users with the one connection store the
	// providers share, so the application writes no resolve function. A name
	// used twice makes [New] fail with [ErrInvalidConfig]. By default a
	// provider only logs in people the application already has: see
	// [ProviderOptions.SignUp]. The default, empty, mounts none.
	Providers []*Provider
}

// validate checks the combinations of settings that no package can see, in
// order: the instance (which [IAM.Migrations] uses even for features that are
// off), the client address source, the feature parts, the providers, the
// application's users and directory, the session lifetime.
func (settings Options) validate() error {
	if err := storage.ValidInstance(settings.Instance); err != nil {
		return err
	}
	if err := settings.validateParts(); err != nil {
		return err
	}
	if err := validateProviders(settings.Providers); err != nil {
		return err
	}
	if settings.Users != nil {
		if settings.Directory != nil {
			return errors.New("Directory configures the built-in users and cannot be combined with Users")
		}
		if err := settings.Users.validate(settings.Password != nil); err != nil {
			return err
		}
	}
	if settings.SessionLifetime < 0 {
		return errors.New("negative session lifetime")
	}

	return nil
}

// validateParts checks that every feature part was built by its constructor
// and that none of them sets what the facade owns. A zero part is a mistake,
// never a feature that is off or on with defaults. A nil hasher or cipher is
// left to the constructors of the packages, which reject it.
func (settings Options) validateParts() error {
	var failures []error
	if part := settings.Directory; part != nil {
		failures = append(failures, checkPart("Directory", part.built, part.options.Instance, part.options.Queue))
	}
	if part := settings.Password; part != nil {
		failures = append(failures, checkPart("Password", part.built, part.options.Instance, part.options.Queue))
	}
	if part := settings.TwoFactor; part != nil {
		failures = append(failures, checkPart("TwoFactor", part.built, part.options.Instance, nil))
	}
	if part := settings.Tokens; part != nil {
		failures = append(failures, checkPart("Tokens", part.built, part.options.Instance, nil))
	}
	if part := settings.Permissions; part != nil {
		failures = append(failures, checkPart("Permissions", part.built, part.options.Instance, nil))
	}
	if part := settings.Account; part != nil && !part.built {
		failures = append(failures, unbuilt("Account"))
	}

	return errors.Join(failures...)
}

// unbuilt is the error of a part that no constructor built.
func unbuilt(name string) error {
	return fmt.Errorf("%s was not built by New%s: an empty part is neither on nor off", name, name)
}

// checkPart reports a part that no constructor built, and a part whose literal
// sets the instance or the queue, which only the facade's [Options.Instance]
// and [Options.Queue] may set for every package at once.
func checkPart(name string, built bool, instance string, dispatcher *queue.Dispatcher) error {
	switch {
	case !built:
		return unbuilt(name)
	case instance != "":
		return fmt.Errorf("%s sets Instance, which belongs to the facade's Options.Instance", name)
	case dispatcher != nil:
		return fmt.Errorf("%s sets Queue, which belongs to the facade's Options.Queue", name)
	}

	return nil
}
