package iam

import (
	"context"

	"arkoren.dev/core/auth"

	"arkoren.dev/ark/iam/password"
)

// createExternal returns the function that makes a user for an unknown external
// identity with the provider's email. Sign-up refuses an identity without a
// proven email before it gets here, so the user is created verified; the flag
// still follows [auth.External.EmailVerified], because the application's own
// [UsersOptions.Create] receives it. It is nil without [UsersOptions.Create], which makes
// [ProviderOptions.SignUp] fail construction. Whether it is used at all is
// SignUp's decision.
func createExternal(create func(context.Context, string, bool) (string, error)) func(context.Context, auth.External) (string, error) {
	if create == nil {
		return nil
	}

	return func(ctx context.Context, external auth.External) (string, error) {
		return create(ctx, external.Email, external.EmailVerified)
	}
}

// revokeTokens ends the user's token access after a credential change, a
// password change or enabling two-factor: every personal and device token, or
// only the device tokens with [Options.KeepPersonalTokens]. Whoever just proved
// the old credential, or the stolen password, may have minted a personal token
// that would otherwise outlive the change. The issuer is built after the
// password and two-factor packages, so it is read when the hook runs.
func (identity *IAM) revokeTokens(ctx context.Context, subject string) error {
	if identity.issuer == nil {
		return nil
	}
	if identity.keepPersonal {
		return identity.issuer.RevokeDevices(ctx, subject)
	}

	return identity.issuer.RevokeAll(ctx, subject)
}

// verifyNew asks for the verification email of a user who just registered. It
// does nothing without [account.Options.Verification].
func (identity *IAM) verifyNew(ctx context.Context, subject, _ string) error {
	if !identity.directory.VerificationEnabled() {
		return nil
	}

	return identity.directory.RequestVerification(ctx, subject)
}

// tellOwner is the work of a registration that meets a taken address, chosen so
// that it costs what the work for a new address costs ([IAM.verifyNew]):
// without [account.Options.Verification] no job is stored on either path.
// With it, the owner gets a reset notice ([password.Options.Reset], which
// registration with the built-in users requires), whose link also proves the
// mailbox. An unknown identifier is no owner.
func (identity *IAM) tellOwner(ctx context.Context, identifier string) error {
	if !identity.directory.VerificationEnabled() {
		return nil
	}

	return identity.verifier.RequestReset(ctx, password.ResetRequest{Identifier: identifier, Notice: true})
}
