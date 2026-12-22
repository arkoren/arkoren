package twofactor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/event"

	"arkoren.dev/ark/iam/internal/storage"
)

// Options configures [NewFactors]. Every field is optional and its zero value
// selects the default named on the field. When several literals are passed, a
// later non-zero field replaces the earlier one (see [options.Merge]), and a
// list or a hook of a later literal replaces the earlier one whole; a field
// cannot be reset to its zero value by a later literal.
//
// Example:
//
//	scheme := totp.New("Acme") // the name authenticator apps show for this account
//	factors, err := twofactor.NewFactors(provider, db, store, scheme, cipher, {
//		RecoveryCodes: 8,
//	})
type Options struct {
	// Instance selects a named instance: tables are prefixed "<instance>_" and
	// the migration group gains ":<instance>". The name is 1 to 20 bytes of
	// [a-z0-9_] starting with a letter. The default, empty, is the default
	// instance.
	Instance string

	// Events publishes [Enabled], [Disabled], [Regenerated] and
	// [RecoveryUsed], and the core [auth.CredentialEnrolled] event. The
	// default, nil, publishes nothing.
	Events *event.Bus

	// RecoveryCodes is how many recovery codes enabling two-factor creates, 1
	// to 100. The default, zero, is [DefaultRecoveryCodes]; a negative value
	// or one above 100 makes [NewFactors] fail with [ErrInvalidConfig].
	RecoveryCodes int

	// StepUpWindow is how recent the authenticator code (or recovery code) must
	// be for [Factors.DisableHandler] and [Factors.RecoveryCodesHandler]. The
	// default, zero, is [DefaultStepUpWindow]; a negative value makes
	// [NewFactors] fail with [ErrInvalidConfig]. Core's freshness check also
	// accepts a recent password, which is not enough to weaken two-factor, so
	// these handlers look at the factors of the session themselves. The guard's
	// own window is not readable, so when you change it with
	// auth.GuardOptions.FreshFor, set the same value here.
	StepUpWindow time.Duration

	// Verified tells whether a user's email is verified. [Factors.SetupHandler]
	// and [Factors.EnableHandler] then answer 403 (the problem of
	// account.ErrEmailUnverified) to an unverified user, so whoever registered
	// an address first cannot enroll an authenticator before its owner proves
	// the address. The default, nil, admits everyone, which is only right when
	// the application enforces the rule itself; the facade always sets it with
	// the built-in users, and runs it together with an application check so
	// that a user is verified only when every check says so.
	Verified func(ctx context.Context, subject string) (bool, error)

	// OnEnable runs in [Factors.EnableHandler] in the same transaction as the
	// activation, after ending the user's other logins, for what must not
	// outlive a new second factor (the facade revokes the user's device
	// tokens). If it fails the transaction rolls back: two-factor stays off and
	// no recovery code is shown. Through the facade, the facade's revocation
	// runs first and this hook after it, and both run even when one fails:
	// their errors are joined. The default, nil, runs nothing.
	OnEnable func(ctx context.Context, subject string) error

	// Methods are second-factor credentials from other modules (a passkey
	// package, say) whose recent proof also lets [Factors.DisableHandler] and
	// [Factors.RecoveryCodesHandler] proceed, and which the 403 step-up answer
	// offers when the user has them enrolled. Do not pass a password
	// credential: a password is the one proof these handlers exist to look
	// beyond. The default, empty, adds none.
	Methods []auth.Credential
}

// validate checks the settings no field can check alone.
func (settings Options) validate() error {
	if err := storage.ValidInstance(settings.Instance); err != nil {
		return err
	}
	if settings.RecoveryCodes < 0 || settings.RecoveryCodes > maxRecoveryCodes {
		return fmt.Errorf("recovery codes must be 1 to %d", maxRecoveryCodes)
	}
	if settings.StepUpWindow < 0 {
		return errors.New("negative step-up window")
	}

	return nil
}
