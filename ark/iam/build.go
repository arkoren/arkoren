package iam

import (
	"cmp"
	"context"
	"errors"
	"log/slog"

	"arkoren.dev/core/auth"

	"arkoren.dev/ark/iam/account"
	"arkoren.dev/ark/iam/apitoken"
	"arkoren.dev/ark/iam/federation"
	"arkoren.dev/ark/iam/internal/web"
	"arkoren.dev/ark/iam/password"
	"arkoren.dev/ark/iam/permission"
	"arkoren.dev/ark/iam/twofactor"
)

// build constructs the packages and the guard from validated settings: users,
// passwords, two-factor, permissions, tokens, connections. The permission store
// comes before the tokens because their ceiling reads it, and each enabled
// package adds its readiness check. Migrations are not collected here: they
// depend only on the instance, so [IAM.Migrations] ships every feature's group
// whether or not the feature was built. Hooks that need a package built later
// read it when they run, not here.
func (identity *IAM) build(settings Options) error {
	users, err := identity.buildUsers(settings)
	if err != nil {
		return err
	}
	identity.provider, identity.verified = users.provider, users.options.Verified
	if err := identity.buildPassword(settings, users); err != nil {
		return err
	}
	if err := identity.buildTwoFactor(settings); err != nil {
		return err
	}
	if err := identity.buildPermissions(settings); err != nil {
		return err
	}
	if err := identity.buildTokens(settings); err != nil {
		return err
	}
	if err := identity.buildLinks(settings, users); err != nil {
		return err
	}
	if identity.permissions != nil {
		identity.pingers = append(identity.pingers, identity.permissions.Ping)
	}

	identity.buildAccount(settings)

	return identity.buildGuard(settings)
}

// ignore logs the one warning of a setting that [New] leaves out because what it
// depends on is off. Settings whose dependency is missing, but whose absence
// would weaken a protection, fail construction instead.
func ignore(setting, reason string) {
	slog.WarnContext(context.Background(), "access: setting ignored", "setting", setting, "reason", reason)
}

// buildUsers returns the application's [Users], or builds the built-in
// directory and presents it as [Users]. The facade's instance, bus and queue come
// first and the literal of [Options.Directory] after them, so it can give the
// directory its own bus.
func (identity *IAM) buildUsers(settings Options) (Users, error) {
	if settings.Users != nil {
		return *settings.Users, nil
	}
	layers := []account.Options{
		{
			Instance: settings.Instance,
			Events:   settings.Events,
			Queue:    settings.Queue,
		},
	}
	if settings.Directory != nil {
		layers = append(layers, settings.Directory.options)
	}
	directory, err := account.NewDirectory(identity.db, identity.store, identity.clientIP, layers...)
	if err != nil {
		return Users{}, err
	}
	identity.directory = directory
	identity.pingers = append(identity.pingers, directory.Ping)

	return directoryUsers(directory), nil
}

// buildPassword builds the password verifier when [Options.Password] is given.
// The facade's own hooks run before the application's, which add to them
// instead of replacing them. With the built-in users, registration asks for an
// email through two hooks that read the directory and the verifier when they
// run: a new user gets a verification, and the owner of a taken address a
// notice ([IAM.tellOwner]).
func (identity *IAM) buildPassword(settings Options, users Users) error {
	if settings.Password == nil {
		return nil
	}
	passwords := settings.Password.options
	passwords.Instance = settings.Instance
	passwords.Events = cmp.Or(passwords.Events, settings.Events)
	passwords.Queue = settings.Queue
	passwords.AfterChange = web.Then(identity.revokeTokens, passwords.AfterChange)
	if identity.directory != nil {
		passwords.Registered = web.Both(identity.verifyNew, passwords.Registered)
		passwords.Taken = web.Then(identity.tellOwner, passwords.Taken)
	}
	verifier, err := password.NewVerifier(identity.provider, identity.db, identity.store, identity.clientIP, settings.Password.hasher, identity.passwordUsers(users), passwords)
	if err != nil {
		return err
	}
	identity.registration = verifier.Registration()
	if identity.registration && identity.directory != nil && !verifier.ResetEnabled() {
		ignore("password.Options.Registration", "registration with the built-in users needs password.Options.Reset: it is how the owner of an address that someone else registered learns of it and takes the account back")
		identity.registration = false
	}
	identity.verifier = verifier
	identity.pingers = append(identity.pingers, verifier.Ping)

	return nil
}

// passwordUsers adapts users to the password package: registration creates
// unverified users, a taken address is [password.ErrIdentifierTaken] (the
// directory's [account.ErrEmailTaken] is mapped), and a reset proves the email.
func (identity *IAM) passwordUsers(users Users) password.Users {
	adapted := password.Users{Lookup: users.options.Lookup, Rotate: users.options.Rotate, ProveEmail: identity.proveEmail(users.options.ProveEmail)}
	if create := users.options.Create; create != nil {
		adapted.Create = func(ctx context.Context, identifier string) (string, error) {
			subject, err := create(ctx, identifier, false)
			if errors.Is(err, account.ErrEmailTaken) {
				return "", password.ErrIdentifierTaken
			}

			return subject, err
		}
	}

	return adapted
}

// buildTwoFactor builds the two-factor store when [Options.TwoFactor] is given.
func (identity *IAM) buildTwoFactor(settings Options) error {
	if settings.TwoFactor == nil {
		return nil
	}
	part := settings.TwoFactor
	factors := part.options
	factors.Instance = settings.Instance
	factors.Events = cmp.Or(factors.Events, settings.Events)
	factors.Verified = web.All(identity.verified, factors.Verified)
	factors.OnEnable = web.Then(identity.revokeTokens, factors.OnEnable)
	factors.Methods = append(append([]auth.Credential{}, settings.SecondFactor...), factors.Methods...)
	built, err := twofactor.NewFactors(identity.provider, identity.db, identity.store, part.scheme, part.cipher, factors)
	if err != nil {
		return err
	}
	identity.factors = built
	identity.pingers = append(identity.pingers, built.Ping)

	return nil
}

// buildPermissions builds the permission store when [Options.Permissions] is
// given. Its migrations are added by build, after the connections'.
func (identity *IAM) buildPermissions(settings Options) error {
	if settings.Permissions == nil {
		return nil
	}
	policy := settings.Permissions.options
	policy.Instance = settings.Instance
	policy.Events = cmp.Or(policy.Events, settings.Events)
	store, err := permission.NewStore(identity.provider, identity.db, identity.store, policy)
	if err != nil {
		return err
	}
	identity.permissions = store

	return nil
}

// buildTokens builds the token issuer when [Options.Tokens] is given. With the
// permission store, the ceiling is the user's permissions, unless the tokens
// literal names its own grants.
func (identity *IAM) buildTokens(settings Options) error {
	if settings.Tokens == nil {
		return nil
	}
	tokens := settings.Tokens.options
	tokens.Instance = settings.Instance
	tokens.Events = cmp.Or(tokens.Events, settings.Events)
	tokens.Verified = web.All(identity.verified, tokens.Verified)
	if store := identity.permissions; store != nil && tokens.Grants == nil {
		tokens.Grants = apitoken.NewGrants(store.Permissions, {
			Scopes: store.Catalog(),
		})
	}
	issuer, err := apitoken.NewIssuer(identity.provider, identity.db, identity.store, tokens)
	if err != nil {
		return err
	}
	identity.issuer = issuer
	identity.pingers = append(identity.pingers, issuer.Ping)

	return nil
}

// buildLinks builds the connection store when [Options.Providers] lists any
// provider, and one resolver per provider over it, each with the provider's own
// sign-up and kept-claims settings. A provider's [ProviderOptions.Create] runs
// before the facade's own creation, so an application function can refuse or
// handle an identity first.
func (identity *IAM) buildLinks(settings Options, users Users) error {
	if len(settings.Providers) == 0 {
		return nil
	}
	linkOptions := federation.Options{
		Instance: settings.Instance,
		Events:   settings.Events,
		Verified: identity.verified,
		Create:   createExternal(users.options.Create),
	}
	if identity.verifier != nil {
		linkOptions.Fallback = identity.verifier.Has
	}
	if identity.directory != nil {
		linkOptions.TakeOver = identity.takeOver(users)
	}
	links, err := federation.NewLinks(identity.provider, identity.db, linkOptions)
	if err != nil {
		return err
	}
	for _, entry := range settings.Providers {
		signUp := entry.options.SignUp
		if signUp && users.options.Create == nil {
			ignore("ProviderOptions.SignUp ("+entry.client.Name()+")", "UsersOptions.Create is unset, so no user can be created")
			signUp = false
		}
		resolve, err := links.Resolver(federation.ResolverOptions{
			SignUp:     signUp,
			Create:     entry.options.Create,
			KeepClaims: entry.options.KeepClaims,
		})
		if err != nil {
			return err
		}
		identity.providers = append(identity.providers, mountedProvider{client: entry.client, resolve: resolve})
	}
	identity.links = links
	identity.pingers = append(identity.pingers, links.Ping)

	return nil
}
