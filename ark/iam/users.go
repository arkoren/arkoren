package iam

import (
	"context"
	"errors"
	"log/slog"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/options"

	"arkoren.dev/ark/iam/account"
)

// Users is the application's own user store, which replaces the built-in users
// table in [Options.Users]. The facade then migrates no users table, never
// creates or deletes users itself, and talks to the application's users only
// through the functions of its [UsersOptions]. Build it with [NewUsers]. The
// zero value is invalid.
//
// Email verification is the application's with its own users. The built-in
// directory refuses unverified users the actions an earlier holder of the
// address could abuse (connecting a provider, enrolling two-factor, creating
// tokens) and, when a password reset proves the mailbox, removes what such a
// holder attached. With your own users the facade does the same through
// [UsersOptions.Verified] and [UsersOptions.ProveEmail], which are required
// whenever [UsersOptions.Create] is set (new users start unverified); without
// them (users created elsewhere) the facade does neither, and the application
// must enforce the rule itself.
//
// Example:
//
//	identity, err := iam.New(db, store, {
//		Users: iam.NewUsers(provider, {
//			Lookup:     store.SubjectAndEmail,
//			Rotate:     store.BumpVersion,
//			Verified:   store.EmailVerified,
//			ProveEmail: store.MarkEmailVerified,
//			Create:     store.Create,
//		}),
//	})
type Users struct {
	// provider serves the users to the guard.
	provider *auth.UserProvider

	// options holds the functions of the application's users.
	options UsersOptions
}

// UsersOptions holds the functions the facade calls on the application's users,
// in [NewUsers]. When several literals are passed, a later non-zero field
// replaces the earlier one.
//
// Example:
//
//	users := iam.NewUsers(provider, {
//		Lookup: store.SubjectAndEmail,
//		Rotate: store.BumpVersion,
//	})
type UsersOptions struct {
	// Lookup returns the subject of the user with identifier, whatever the
	// application uses to log in (an email, a username), and the address to send
	// mail to, as stored with the user and never the typed identifier. An unknown
	// user must return an error wrapping [auth.ErrUserNotFound]. It is required
	// with [Options.Password].
	Lookup func(ctx context.Context, identifier string) (subject, address string, err error)

	// Create adds a user and returns the subject. It serves registration (with
	// verified false) and the first login with an external identity (the
	// identifier is then the provider's email, possibly empty, and verified is
	// [auth.External.EmailVerified]); its errors pass through to the client. Both
	// are off by default: [password.Options.Registration] and
	// [ProviderOptions.SignUp] must be enabled, and [New] ignores each, with a
	// warning, when Create is unset.
	//
	// Create must fail on an existing identifier and never return the existing
	// user: connecting an identity to someone by email is how accounts get taken
	// over. For a taken identifier return an error wrapping [ErrIdentifierTaken]
	// (the built-in directory's [account.ErrEmailTaken] is recognized too):
	// registration then answers like a new user and notifies the owner, instead
	// of answering 409. It requires [UsersOptions.Verified] and
	// [UsersOptions.ProveEmail].
	Create func(ctx context.Context, identifier string, verified bool) (subject string, err error)

	// Rotate bumps [auth.UserRecord.Version], which ends every session, pending
	// login and API token of the user. A password reset calls it inside its
	// transaction. It is required with [Options.Password].
	Rotate func(ctx context.Context, subject string) error

	// Verified reports whether the user's email is verified. The handlers that
	// connect a provider, enroll two-factor or create tokens then answer 403
	// [account.ErrEmailUnverified] to unverified users, and [IAM.RequireVerified]
	// checks it on each request. It must be set together with ProveEmail, and is
	// required whenever Create is set.
	Verified func(ctx context.Context, subject string) (bool, error)

	// ProveEmail runs in the transaction of a completed password reset because
	// the link reached the mailbox. It marks the email verified and reports
	// whether it was unverified before; if so the facade deletes the user's
	// connections, two-factor enrollment, recovery codes and tokens, which may
	// belong to whoever registered the address first. An error rolls the reset
	// back. It must be set together with Verified.
	ProveEmail func(ctx context.Context, subject string) (wasUnverified bool, err error)
}

// NewUsers returns the application's own users for [Options.Users]. provider
// serves them to the guard (its UserRecord.Version must change when
// [UsersOptions.Rotate] runs). A nil provider makes [New] fail with
// [ErrInvalidConfig].
//
// Example:
//
//	users := iam.NewUsers(provider, {
//		Lookup: store.SubjectAndEmail,
//		Rotate: store.BumpVersion,
//	})
func NewUsers(provider *auth.UserProvider, layers ...UsersOptions) *Users {
	return &Users{provider: provider, options: options.Merge(layers)}
}

// validate checks the functions the enabled features need; password tells
// whether [Options.Password] is given.
func (users *Users) validate(password bool) error {
	switch {
	case users.provider == nil:
		return errors.New("Users provider is required")
	case password && (users.options.Lookup == nil || users.options.Rotate == nil):
		return errors.New("UsersOptions.Lookup and UsersOptions.Rotate are required with Password")
	case (users.options.Verified == nil) != (users.options.ProveEmail == nil):
		return errors.New("UsersOptions.Verified and UsersOptions.ProveEmail must be set together")
	case users.options.Create != nil && users.options.Verified == nil:
		return errors.New("UsersOptions.Verified and ProveEmail are required with UsersOptions.Create: new users start unverified")
	}

	return nil
}

// directoryUsers presents the built-in directory as [Users], so the packages are
// wired the same way whoever owns the users.
func directoryUsers(directory *account.Directory) Users {
	return Users{
		provider: directory.Provider(),
		options: UsersOptions{
			Lookup: directory.Lookup,
			Create: func(ctx context.Context, email string, verified bool) (string, error) {
				if verified {
					return directory.CreateVerified(ctx, email)
				}

				return directory.Create(ctx, email)
			},
			Rotate:     directory.Rotate,
			Verified:   directory.Verified,
			ProveEmail: directory.ProveEmail,
		},
	}
}

// proveEmail returns the hook a password reset runs in its transaction to turn
// the proof of mailbox ownership into a verified email, purging the account
// when it was not verified before. It is nil when there is nothing to prove
// with: the application's own users without [UsersOptions.Verified].
func (identity *IAM) proveEmail(prove func(context.Context, string) (bool, error)) func(context.Context, string) error {
	if prove == nil {
		return nil
	}

	return func(ctx context.Context, subject string) error {
		wasUnverified, err := prove(ctx, subject)
		if err != nil || !wasUnverified {
			return err
		}

		return identity.purge(ctx, subject)
	}
}

// purge deletes what whoever registered an unverified address first may have
// attached to the account: connected providers, the authenticator and recovery
// codes, tokens, then what [Options.OnEmailProven] removes. The reset itself
// rotates the user and the handler ends the logins.
func (identity *IAM) purge(ctx context.Context, subject string) error {
	for _, remove := range identity.purgers() {
		if err := remove(ctx, subject); err != nil {
			return err
		}
	}

	return nil
}

// purgers lists the removals of [IAM.purge] for the enabled packages. It
// runs when a reset happens, because the packages are built after the hook.
func (identity *IAM) purgers() []func(context.Context, string) error {
	var removals []func(context.Context, string) error
	if identity.links != nil {
		removals = append(removals, identity.links.UnlinkAll)
	}
	if identity.factors != nil {
		removals = append(removals, identity.factors.Remove)
	}
	if identity.issuer != nil {
		removals = append(removals, identity.issuer.RevokeAll)
	}
	if identity.emailProven != nil {
		removals = append(removals, identity.emailProven)
	}

	return removals
}

// takeOver returns the [federation.Options.TakeOver] function of the facade,
// built only with the built-in users (the application's own
// [UsersOptions.Lookup] takes whatever it logs in with, which need not be an
// email): the owner of an email a provider verified takes over the user who
// registered that address and never verified it. It exists because registration
// with a password creates an unverified user: without it whoever typed an
// address first would keep the real owner out of the one login they can prove,
// and could have attached a password, a provider, an authenticator or tokens
// that stay valid after the owner arrives.
//
// Only positive evidence counts: the identity must have EmailVerified set (the
// ark/oauth presets set it only for a provider-verified address: Google's
// email_verified, GitHub's primary verified address, Microsoft's xms_edov, never
// Microsoft's mutable email claim alone), and the user must be unverified. The
// work is the one a password reset that proves the mailbox does, plus removing
// the password and rotating the user. It runs in the transaction of the login,
// so it is all or nothing and the order of its steps is not observable; it
// differs from "delete the password, purge, mark verified" only in marking the
// email first, because proveEmail is the atomic test of "was unverified": a
// user verified a moment earlier reports false and nothing is removed. An
// unknown or verified address returns "" and the login proceeds as usual.
func (identity *IAM) takeOver(users Users) func(context.Context, auth.External) (string, error) {
	return func(ctx context.Context, external auth.External) (string, error) {
		if !external.EmailVerified || external.Email == "" {
			return "", nil
		}
		subject, _, err := users.options.Lookup(ctx, external.Email)
		if errors.Is(err, auth.ErrUserNotFound) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		// Mark the email verified; only a user that was unverified is taken over.
		wasUnverified, err := users.options.ProveEmail(ctx, subject)
		if err != nil || !wasUnverified {
			return "", err
		}
		if err := identity.evict(ctx, users, subject); err != nil {
			return "", err
		}

		return subject, nil
	}
}

// evict removes what the registrant of a taken-over account attached to it, in
// the transaction of the login: the password, so it cannot log in again; the
// connections, authenticator, recovery codes, tokens and the application's
// [Options.OnEmailProven] hook, through [IAM.purge]; and the sessions, by
// bumping the user's version. It returns the first error, which rolls the login
// back.
func (identity *IAM) evict(ctx context.Context, users Users, subject string) error {
	// The password is the registrant's: delete it so it cannot log in again.
	if identity.verifier != nil {
		if err := identity.verifier.Remove(ctx, subject); err != nil {
			return err
		}
	}
	// Connections, authenticator, recovery codes, tokens and the application's
	// OnEmailProven hook: whatever the registrant attached.
	if err := identity.purge(ctx, subject); err != nil {
		return err
	}
	// Bump the version: every session and pending login of the registrant ends.
	if err := users.options.Rotate(ctx, subject); err != nil {
		return err
	}
	// The new version already makes their sessions stale; this also deletes the
	// login records, so none of them is listed or revived. After the commit,
	// because it works on the cache, and best effort: an error from an
	// after-commit hook would surface from the login's transaction as a failure
	// of a takeover that is already committed, and the rotation has ended the
	// sessions either way. The guard is built after the links, so it is read
	// when the hook runs.
	_ = identity.db.AfterCommit(ctx, func(ctx context.Context) error {
		if err := identity.guard.RevokeAll(ctx, subject); err != nil {
			slog.ErrorContext(ctx, "access: delete login records after a takeover", "subject", subject, "error", err)
		}

		return nil
	})

	return nil
}
