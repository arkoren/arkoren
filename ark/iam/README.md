# arkoren.dev/ark/iam

Login, optional registration, two-factor authentication, API tokens, social sign-in
and permissions and roles for an Arkoren application, as JSON routes on core's
`auth.Guard`.

```sh
go get arkoren.dev/ark/iam
```

It requires `arkoren.dev/core` v0.13.0 or later. Your application brings the
database driver, cache, hasher and cipher, and runs `identity.Migrations()`.

The module has no third-party dependencies (core, foundation and the standard
library) and never imports `arkoren.dev/ark/oauth`: a provider joins through the
small `iam.ProviderClient` interface that `*oauthauth.Client` satisfies.

| Package | Owns | Tables |
| --- | --- | --- |
| `iam` | the facade: `New`, `Options`, `Register`, `Provider`, `Users` | none |
| `account` | users by email, signed email verification links, the user provider | `users` |
| `password` | login, optional register, confirm, change, forgot and reset with signed links | `password_hashes` |
| `twofactor` | TOTP and recovery codes | `totp_secrets`, `recovery_codes` |
| `apitoken` | personal and device tokens, the bearer authenticator | `api_tokens` |
| `federation` | links external identities to users | `federation_links` |
| `permission` | roles and permissions (core `gate` values) assigned to users | `permission_grants` |

The packages never import each other; only the root does. Table names take a
`<instance>_` prefix for a named instance, and the application runs the
migrations: the module never runs DDL.

```go
scheme := totp.New("Acme") // the name authenticator apps show for this account
identity, err := iam.New(db, store, {
	Queue: dispatcher, // the module's emails are queue jobs
	Password: iam.NewPassword(hasher, {
		Registration: true, // off by default: omit it when you add users yourself
		Reset:        iam.NewReset(signer, mailer, "https://app.example.com/reset-password"), // required with registration and the built-in users
	}),
	Directory: iam.NewDirectory({
		Verification: iam.NewVerification(signer, mailer, "https://app.example.com/verify-email"),
	}),
	TwoFactor: iam.NewTwoFactor(scheme, cipher),
	Tokens:    iam.NewTokens(),
	Providers: {
		iam.NewProvider(google),
		iam.NewProvider(github, {
			SignUp: true, // off by default, set per provider
		}),
	},
	Account: iam.NewAccount({ // GET /account
		Login: true,
	}),
})
if err != nil {
	return err
}
if err := migrator.Add(identity.Migrations()...); err != nil { // every feature, enabled or not
	return err
}
if err := identity.RegisterJobs(consumer); err != nil { // in the process that sends the emails
	return err
}
web := routes.With(csrf.Middleware(), identity.Middleware())
web.Group("/", identity.Register)
```

A feature is on when its part is set and off when it is nil; build the literal
in an `if` to follow a configuration flag. A part that no constructor built, such
as `Password: {}`, fails `iam.New` with `iam.ErrInvalidConfig`. A setting whose feature is off is
ignored with one `slog` warning, while missing components, invalid values and
contradictions still fail `iam.New`. `GET /account` answers the subject, the
email facts and the parts `iam.AccountOptions` turns on. IAM never encodes
application data: compose your own `GET /me` from `identity.Account(ctx)` and
your profile. `iam.ProviderOptions.KeepClaims` stores chosen provider claims on
the connection, to prefill a profile form.

IAM uses the direct request peer by default. Behind a trusted proxy, configure
`Options.ClientIP` using the [Client Addresses guide](../../cmd/arkoren/skills/arkoren/references/guides/http-networking/client-addresses.md).
The routes above require CSRF protection; the example uses core `csrf.Middleware`.

Reset and verification links are signed values from core's `link.Signer`, bound to
the password hash or the email state, so the module keeps no token tables and
starts no goroutine. IAM queues its own jobs on the dispatcher you give
`Options.Queue` and sends through the mailer you give `NewReset` and `NewVerification`,
in the process that calls `identity.RegisterJobs(consumer)`; you declare no job
or handler. The emails have default wording, and `ResetOptions.Email` and
`VerificationOptions.Email` replace it. The jobs run on the queue `iam.QueueName`
("iam"): a consumer restricted with `Queues` must list it. Enabling reset or
verification without `Queue` fails `iam.New`, and without them the
forgot-password, reset and verification routes are not mounted.

`identity.Migrations()` returns every feature's migration groups whatever is
enabled, so turning a feature on later needs no migrator change; only your own
`Options.Users` removes the built-in users group. Groups are append-only.

`Options.Permissions` stores role and permission assignments for core
`gate.Role` and `gate.Permission` values. The guard then loads each session's
expanded roles and permissions on every request, so `gate.HasPermission` and
`gate.HasRole` work without a query, and tokens are capped at the owner's
permissions. Sessions pass scope rules too, so keep CSRF protection on every
route a session can reach. See the
[Permissions guide](../../cmd/arkoren/skills/arkoren/references/guides/iam/permissions.md).

Device tokens that nobody uses, expired tokens and tokens that a password reset
ended stay in the table until you prune them. `identity.Prune` has the shape of a scheduled function; run it daily:

```go
schedule.NewEntry("access-prune", schedule.UTC().Hour(3), identity.Prune)
```

The hooks the facade sets on its packages (token revocation after a password
change, the verified-email gates, the takeover, user creation, the registration
notices) run before the hooks you give in the part literals, so an application
hook cannot drop them. A later literal passed to `iam.New` replaces the lists and
parts of an earlier one whole. A provider login whose email the provider verified takes over an
unverified account and publishes `federation.AccountClaimed`; a first provider
sign-up needs a proven email. A reset does not purge the connections of a verified
user, so review them after one. Read the [IAM guide](../../cmd/arkoren/skills/arkoren/references/guides/iam/overview.md)
for the route table, the responses and the security rules, and the API on
[pkg.go.dev](https://pkg.go.dev/arkoren.dev/ark/iam).

## Tests

`go test -short ./...` runs on in-memory SQLite. `make integration MODULE=ark/iam`
starts PostgreSQL and MySQL with Compose and runs every test on all three
databases, including two instances sharing one database.
