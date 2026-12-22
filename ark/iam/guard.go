package iam

import (
	"cmp"
	"slices"
	"time"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/http/router"
	"arkoren.dev/core/http/session"
)

// buildGuard builds the guard with the credential registries, and the
// middleware chain around it. The application's [Options.Guard] literal is the
// base and the facade's own settings are applied over it, so what the facade
// owns (the session lifetime, the default session handle, the client address
// and, with [Options.Permissions], the grants loader) cannot be overridden.
// Registries append: credentials the literal registers directly stay in front of
// the facade's; see [Options.Guard]. The event bus of [Options.Events] is used
// unless the literal names another, because the facade does not depend on it.
func (identity *IAM) buildGuard(settings Options) error {
	secondFactor, stepUp := identity.credentials(settings)
	identity.secondFactor = len(secondFactor) > 0
	identity.stepUp = len(stepUp) > 0
	lifetime := cmp.Or(settings.SessionLifetime, session.DefaultMaxLifetime)
	policy := settings.Guard
	policy.Events = cmp.Or(policy.Events, settings.Events)
	policy.Handle = session.Handle{}
	policy.SessionLifetime = lifetime
	policy.SecondFactor = slices.Concat(policy.SecondFactor, secondFactor)
	policy.StepUp = slices.Concat(policy.StepUp, stepUp)
	policy.ClientIP = identity.clientIP
	if identity.permissions != nil {
		policy.Grants = identity.permissions.Load
	}
	guard, err := auth.NewGuard(identity.provider, identity.store, policy)
	if err != nil {
		return err
	}
	identity.guard = guard
	identity.middleware = identity.chain(settings, lifetime)

	return nil
}

// credentials returns the second-factor and step-up registries: the built-in
// methods of the enabled packages (second factor: totp then recovery; step up:
// password then totp), then those of [Options.SecondFactor] and
// [Options.StepUp].
func (identity *IAM) credentials(settings Options) (secondFactor, stepUp []auth.Credential) {
	if identity.verifier != nil {
		stepUp = append(stepUp, identity.verifier.Credential())
	}
	if identity.factors != nil {
		secondFactor = append(secondFactor, identity.factors.Credential(), identity.factors.RecoveryCredential())
		stepUp = append(stepUp, identity.factors.Credential())
	}

	return append(secondFactor, settings.SecondFactor...), append(stepUp, settings.StepUp...)
}

// chain returns the session middleware followed by the authenticators: the
// guard's, the token issuer's when enabled, then [Options.Authenticator]'s. The
// application's [Options.Session] literal is the base and the facade's lifetime
// and default handle are applied over it, so they cannot be overridden.
func (identity *IAM) chain(settings Options, lifetime time.Duration) router.Middleware {
	authenticators := []auth.Authenticator{identity.guard.Authenticator()}
	if identity.issuer != nil {
		authenticators = append(authenticators, identity.issuer.Authenticator())
	}
	cookies := settings.Session
	cookies.MaxLifetime = lifetime
	cookies.Handle = session.Handle{}
	sessions := session.Middleware(identity.store, cookies)
	authenticate := auth.Middleware(append(authenticators, settings.Authenticator...)...)

	return func(next router.Handler) router.Handler {
		return sessions(authenticate(next))
	}
}
