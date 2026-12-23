package iam

import (
	"arkoren.dev/core/http/link"
	"arkoren.dev/core/options"
	"arkoren.dev/core/service/crypto"
	"arkoren.dev/core/service/hash"
	"arkoren.dev/core/service/mail"
	"arkoren.dev/foundation/totp"

	"arkoren.dev/ark/iam/account"
	"arkoren.dev/ark/iam/apitoken"
	"arkoren.dev/ark/iam/password"
	"arkoren.dev/ark/iam/permission"
	"arkoren.dev/ark/iam/twofactor"
)

// Reset is the forgotten-password recovery of [Password]: a signer, a mailer and
// the application page the links open. It is [password.Reset]; build it with
// [NewReset].
//
// Example:
//
//	var reset *iam.Reset = iam.NewReset(signer, mailer, "https://app.example.com/reset-password")
type Reset = password.Reset

// ResetOptions configures [NewReset]: the email and the lifetime of the links.
// It is [password.ResetOptions].
//
// Example:
//
//	options := iam.ResetOptions{
//		TTL: 30 * time.Minute,
//	}
type ResetOptions = password.ResetOptions

// NewReset returns the forgotten-password recovery for
// [password.Options.Reset], which [NewPassword] takes. It is [password.NewReset]:
// signer, mailer and the page address are required, and [New] fails with
// [ErrInvalidConfig] when any is nil or invalid, or when [Options.Queue] is
// missing. With it the facade mounts the forgot and reset routes.
//
// Example:
//
//	identity, err := iam.New(db, store, {
//		Queue: dispatcher,
//		Password: iam.NewPassword(hasher, {
//			Reset: iam.NewReset(signer, mailer, "https://app.example.com/reset-password"),
//		}),
//	})
func NewReset(signer *link.Signer, mailer *mail.Mailer, page string, layers ...ResetOptions) *Reset {
	return password.NewReset(signer, mailer, page, layers...)
}

// Verification is the email verification of [Directory]: a signer, a mailer and
// the application page the links open. It is [account.Verification]; build it
// with [NewVerification].
//
// Example:
//
//	var verification *iam.Verification = iam.NewVerification(signer, mailer, "https://app.example.com/verify-email")
type Verification = account.Verification

// VerificationOptions configures [NewVerification]: the email and the lifetime
// of the links. It is [account.VerificationOptions].
//
// Example:
//
//	options := iam.VerificationOptions{
//		TTL: time.Hour,
//	}
type VerificationOptions = account.VerificationOptions

// NewVerification returns the email verification for
// [account.Options.Verification], which [NewDirectory] takes. It is
// [account.NewVerification]: signer, mailer and the page address are required,
// and [New] fails with [ErrInvalidConfig] when any is nil or invalid, or when
// [Options.Queue] is missing.
//
// Example:
//
//	identity, err := iam.New(db, store, {
//		Queue: dispatcher,
//		Directory: iam.NewDirectory({
//			Verification: iam.NewVerification(signer, mailer, "https://app.example.com/verify-email"),
//		}),
//	})
func NewVerification(signer *link.Signer, mailer *mail.Mailer, page string, layers ...VerificationOptions) *Verification {
	return account.NewVerification(signer, mailer, page, layers...)
}

// Directory configures the built-in users table. Build it with [NewDirectory]
// and give it to [Options.Directory]. The zero value is invalid.
//
// Example:
//
//	var directory *iam.Directory = iam.NewDirectory()
type Directory struct {
	// options is the merged literal of the directory.
	options account.Options

	// built is set by [NewDirectory]; the zero Directory is invalid.
	built bool
}

// NewDirectory returns the built-in users configuration for [Options.Directory].
// It takes the literal of the account package, [account.Options]: email
// verification ([account.Options.Verification], built by [NewVerification]) is
// its one setting a facade needs. The facade sets the instance, the queue and the
// bus itself, so a literal that sets Instance or Queue makes [New] fail with
// [ErrInvalidConfig]; Events may name another bus for the directory alone. It
// cannot be combined with [Options.Users].
//
// Example:
//
//	directory := iam.NewDirectory({
//		Verification: iam.NewVerification(signer, mailer, "https://app.example.com/verify-email", {
//			TTL: time.Hour,
//		}),
//	})
func NewDirectory(layers ...account.Options) *Directory {
	return &Directory{options: options.Merge(layers), built: true}
}

// Password turns login, password confirmation and change on. Build it with
// [NewPassword] and give it to [Options.Password]. The zero value is invalid.
//
// Example:
//
//	var passwords *iam.Password = iam.NewPassword(hasher)
type Password struct {
	// hasher hashes the passwords.
	hasher *hash.Hasher

	// options is the merged literal of the password package.
	options password.Options

	// built is set by [NewPassword]; the zero Password is invalid.
	built bool
}

// NewPassword returns the password feature for [Options.Password], hashing with
// hasher. A nil hasher makes [New] fail with [ErrInvalidConfig]. It takes the
// literal of the password package, [password.Options]: the policy, registration
// ([password.Options.Registration]), forgotten-password recovery
// ([password.Options.Reset], built by [NewReset], with which the facade mounts
// the forgot and reset routes) and the hooks, which run after the facade's own.
// The facade sets the instance and the queue itself, so a literal that sets
// Instance or Queue makes [New] fail; Events may name another bus for the
// package alone. While a user is in a second-factor lockout
// ([auth.Guard.LockedOut]), a correct password of that user is not refunded by
// the login throttle, so starting pending logins that cannot finish keeps
// costing throttle budget. The login asks the guard, so it needs no bus and
// fails closed if the lockout cannot be read.
//
// Example:
//
//	passwords := iam.NewPassword(hasher, {
//		Registration: true,
//		Reset:        iam.NewReset(signer, mailer, "https://app.example.com/reset-password"),
//	})
func NewPassword(hasher *hash.Hasher, layers ...password.Options) *Password {
	return &Password{hasher: hasher, options: options.Merge(layers), built: true}
}

// TwoFactor turns the TOTP authenticator and recovery codes on. Build it with
// [NewTwoFactor] and give it to [Options.TwoFactor]. The zero value is invalid.
//
// Example:
//
//	var second *iam.TwoFactor = iam.NewTwoFactor(totp.New("Acme"), cipher)
type TwoFactor struct {
	// scheme holds the TOTP parameters and the issuer.
	scheme totp.Scheme

	// cipher encrypts the secrets.
	cipher *crypto.Encrypter

	// options is the merged literal of the twofactor package.
	options twofactor.Options

	// built is set by [NewTwoFactor]; the zero TwoFactor is invalid.
	built bool
}

// NewTwoFactor returns the two-factor feature for [Options.TwoFactor]. scheme
// holds the TOTP parameters and the issuer, the service name authenticator apps
// show (see [totp.New]); an invalid scheme, or a nil cipher, makes [New] fail
// with [ErrInvalidConfig]. cipher encrypts the secrets (use a key reserved for
// them). It takes the literal of the twofactor package, [twofactor.Options]; the
// facade sets the instance itself, so a literal that sets Instance makes [New]
// fail, and its hooks run after the facade's own.
//
// Example:
//
//	scheme := totp.New("Acme") // the name authenticator apps show for this account
//	second := iam.NewTwoFactor(scheme, cipher, {
//		RecoveryCodes: 8,
//	})
func NewTwoFactor(scheme totp.Scheme, cipher *crypto.Encrypter, layers ...twofactor.Options) *TwoFactor {
	return &TwoFactor{scheme: scheme, cipher: cipher, options: options.Merge(layers), built: true}
}

// Tokens turns personal access tokens and device tokens on. Build it with
// [NewTokens] and give it to [Options.Tokens]. The zero value is invalid.
//
// Example:
//
//	var tokens *iam.Tokens = iam.NewTokens()
type Tokens struct {
	// options is the merged literal of the apitoken package.
	options apitoken.Options

	// built is set by [NewTokens]; the zero Tokens is invalid.
	built bool
}

// NewTokens returns the token feature for [Options.Tokens]. It takes the literal
// of the apitoken package, [apitoken.Options]: the scope catalog and the grant
// ceiling ([apitoken.Options.Grants], built by [apitoken.NewGrants]), the kinds
// ([apitoken.Options.DisablePersonalTokens],
// [apitoken.Options.DisableDeviceTokens]), the prefix and the lifetime caps.
// Without a catalog tokens carry no scopes; with [Options.Permissions] and no
// Grants the ceiling is the user's permissions (see [NewPermissions]). The
// facade sets the instance itself, so a literal that sets Instance makes [New]
// fail, and its Verified check runs after the facade's own.
//
// Example:
//
//	tokens := iam.NewTokens({
//		Grants: apitoken.NewGrants(apitoken.AnyScope, {
//			Scopes: {"posts:read", "posts:write"},
//		}),
//	})
func NewTokens(layers ...apitoken.Options) *Tokens {
	return &Tokens{options: options.Merge(layers), built: true}
}

// Permissions turns the permission store on. Build it with [NewPermissions] and
// give it to [Options.Permissions]. The zero value is invalid.
//
// Example:
//
//	var permissions *iam.Permissions = iam.NewPermissions({
//		Roles: {
//			Viewer,
//			Editor,
//			Admin,
//		},
//	})
type Permissions struct {
	// options is the merged literal of the permission package.
	options permission.Options

	// built is set by [NewPermissions]; the zero Permissions is invalid.
	built bool
}

// NewPermissions returns the permission store for [Options.Permissions]: roles
// and permissions assigned to users, built on the core gate definitions. It
// takes the literal of the permission package, [permission.Options]: the
// definitions ([permission.Options.Roles], [permission.Options.Define]),
// [permission.Options.KeepOne], [permission.Options.CacheTTL] and the opt-in
// routes ([permission.Options.SelfService], [permission.Options.Management]).
// The facade sets the instance itself, so a literal that sets Instance makes
// [New] fail.
//
// With the store enabled the facade wires it in two places:
//
//   - the guard calls [permission.Store.Load] on every authenticated session
//     request ([auth.GuardOptions.Grants]), so session identities carry the
//     user's expanded roles and permissions for gate.HasPermission and
//     gate.HasRole; this setting wins over [Options.Guard];
//   - with [Options.Tokens], the token ceiling becomes
//     apitoken.NewGrants(store.Permissions, {
//     	Scopes: store.Catalog(),
//     }), unless the tokens
//     literal names its own Grants, so a token never carries more than its owner
//     holds. A positive [apitoken.GrantsOptions.TTL] caches the ceiling on top
//     of [permission.Options.CacheTTL], so a revoke can take both lifetimes to
//     reach a token: keep it at zero, the default, and cache in the store.
//
// Sessions then carry scopes and pass scope and permission rules, so every
// route a session cookie can reach needs CSRF protection.
//
// Example:
//
//	permissions := iam.NewPermissions({
//		Roles: {
//			Viewer,
//			Editor,
//			Admin,
//		},
//		KeepOne: {
//			Admin,
//		},
//	})
func NewPermissions(layers ...permission.Options) *Permissions {
	return &Permissions{options: options.Merge(layers), built: true}
}
