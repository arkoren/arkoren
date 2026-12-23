package apitoken

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/options"

	"arkoren.dev/ark/iam/internal/storage"
)

// prefixPattern accepts the token prefixes: 2 to 16 lowercase letters or digits.
var prefixPattern = regexp.MustCompile(`^[a-z0-9]{2,16}$`)

// unlimited is the one negative value that turns a limit off or fixes the
// grant: exactly -1. Any other negative value is a construction error, so a
// computed lifetime that went wrong never silently removes a protection.
const unlimited = -1

// Options configures [NewIssuer]. Every field is optional and its zero value
// selects the default named on the field. When several literals are passed, a
// later non-zero field replaces the earlier one (see [options.Merge]); a field
// cannot be reset to its zero value by a later literal, which is why the two
// token kinds are switched off by a field named for the off state.
//
// Example:
//
//	issuer, err := apitoken.NewIssuer(provider, db, store, {
//		Grants: apitoken.NewGrants(apitoken.AnyScope, {
//			Scopes: {"posts:read", "posts:write"},
//		}),
//		MaxTTL: 90 * 24 * time.Hour,
//	})
type Options struct {
	// Instance selects a named instance: the table is prefixed "<instance>_" and
	// the migration group gains ":<instance>". The name is 1 to 20 bytes of
	// [a-z0-9_] starting with a letter. The default, empty, is the default
	// instance.
	Instance string

	// Events publishes [Issued] and [Revoked]. The default, nil, publishes
	// nothing.
	Events *event.Bus

	// Grants is the scope catalog together with the grant ceiling that caps it;
	// see [NewGrants]. The default, nil, gives tokens no scopes. A value that
	// [NewGrants] did not build makes [NewIssuer] fail with [ErrInvalidConfig].
	Grants *Grants

	// Prefix is the token prefix: 2 to 16 lowercase letters or digits. The
	// default is [DefaultPrefix], "ark". Changing it invalidates no stored
	// token, but tokens issued under the old prefix are no longer recognized.
	Prefix string

	// MaxTTL caps the lifetime of tokens: a longer expiry of a personal token is
	// refused, and a personal or device token without one expires after MaxTTL.
	// The default, zero, means no cap: a device token is then limited only by
	// [Options.DeviceIdleTTL] and by revocation at logout. A negative value
	// makes [NewIssuer] fail with [ErrInvalidConfig].
	MaxTTL time.Duration

	// DeviceIdleTTL is how long a device token may go unused before it stops
	// working: its last use (or its creation, when it was never used) plus
	// DeviceIdleTTL is the deadline, and every use moves it. Last use is
	// written at most once an hour, so the deadline can be early by up to an
	// hour. The default, zero, is [DefaultDeviceIdleTTL], 90 days; exactly -1
	// turns the limit off, which lets a device token that is only revoked at
	// logout live forever on a phone nobody uses. Any other negative value
	// makes [NewIssuer] fail with [ErrInvalidConfig]. It does not apply to
	// personal tokens, which have [Options.MaxTTL] and their own expiry. A
	// lapsed token is rejected whether or not its row still exists;
	// [Issuer.Prune] deletes the rows, and -1 makes it skip them.
	DeviceIdleTTL time.Duration

	// DisablePersonalTokens turns off the personal access tokens users create
	// for themselves ([Issuer.CreateHandler]). The default, false, enables
	// them. With true, [Issuer.CreateHandler] panics at composition and the
	// facade mounts no POST /tokens. [Issuer.Issue] stays available to the
	// application. Disabling both kinds makes [NewIssuer] fail with
	// [ErrInvalidConfig].
	DisablePersonalTokens bool

	// DisableDeviceTokens turns off the device tokens a first-party app gets for
	// a login ([Issuer.ExchangeHandler], [Issuer.DeleteCurrentHandler]). The
	// default, false, enables them. With true both panic at composition and the
	// facade mounts neither POST /device-tokens nor DELETE
	// /device-tokens/current. [Issuer.IssueDevice] stays available to the
	// application.
	DisableDeviceTokens bool

	// Verified tells whether a user's email is verified. [Issuer.CreateHandler]
	// and [Issuer.ExchangeHandler] then answer 403 (the problem of
	// account.ErrEmailUnverified) to an unverified user, so whoever registered
	// an address first cannot mint a credential before its owner proves the
	// address. The default, nil, admits everyone, which is only right when the
	// application enforces the rule itself; the facade always sets it with the
	// built-in users, and runs it together with an application check so that a
	// user is verified only when every check says so. [Issuer.Issue] and
	// [Issuer.IssueDevice] are not gated.
	Verified func(ctx context.Context, subject string) (bool, error)
}

// Grants is the scope catalog of an [Issuer] together with the function that
// caps which of those scopes each user may hold. Build it with [NewGrants] and
// give it to [Options.Grants]. The zero value is invalid.
//
// The two travel together because a catalog without a ceiling would let a user
// mint a token that can do more than they can. The grant is a ceiling checked at
// issue (a scope outside it is [ErrScopeNotGranted]) and again when the token
// authenticates, so a user who loses a permission loses the matching scope of
// tokens already issued; see [GrantsOptions.TTL] for how often that check
// runs. A change of the user's UserRecord.Version (a password reset, the
// application's own rotation) ends every token whatever the mode.
//
// Example:
//
//	grants := apitoken.NewGrants(apitoken.AnyScope, {
//		Scopes: {
//			Scopes: {"posts:read"},
//		},
//	})
type Grants struct {
	// grantable returns the catalog scopes a subject may hold now.
	grantable func(context.Context, string) ([]string, error)

	// options holds the merged catalog and grant lifetime; Merge copied the
	// catalog.
	options GrantsOptions
}

// GrantsOptions configures [NewGrants]. Scopes is the catalog and TTL is
// optional. A later literal replaces the non-zero fields of an earlier one, the
// catalog whole (see [options.Merge]).
//
// Example:
//
//	grants := apitoken.NewGrants(grantable, {
//		Scopes: {
//			Scopes: {"posts:read", "posts:write"},
//			TTL:    time.Minute,
//		},
//	})
type GrantsOptions struct {
	// Scopes is the catalog of scope names a token may carry. Names must be
	// unique and non-empty, or [NewIssuer] fails with [ErrInvalidConfig]; an
	// empty catalog is valid and means no token scope can be granted. The list
	// is copied.
	Scopes []string

	// TTL is how often an authenticating token re-checks the user's grant:
	//
	//   - zero (the default) calls the grant function on every request that
	//     authenticates with a token, so a change applies at once, at the cost
	//     of one call per request;
	//   - a positive TTL caches the answer per subject for TTL in the shared
	//     store, so a change applies within TTL and the function runs at most
	//     about once per TTL per user (concurrent misses are coalesced);
	//   - exactly -1 fixes the scopes at creation: the token keeps what it was
	//     issued with and the function is not called again. A demoted user
	//     keeps their tokens' scopes until they are revoked.
	//
	// Whatever the mode, a token ends when the user's UserRecord.Version
	// changes, and an error from the grant function or the store fails the
	// request instead of widening the scopes. Any other negative value makes
	// [NewIssuer] fail with [ErrInvalidConfig].
	TTL time.Duration
}

// NewGrants returns the scope catalog and grant ceiling for [Options.Grants].
// [GrantsOptions.Scopes] is the catalog; grantable returns, for a subject, the catalog scopes
// that user may hold now: a personal token may carry any subset of the catalog
// and grant, and a device token carries all of it. Names in grantable's answer
// outside the catalog are ignored, so it may return the user's whole permission
// set; the one exception is the private marker that [AnyScope] returns, which
// stands for the whole catalog, so a literal "*" in the answer is only a scope
// named "*". Use [AnyScope] when every user may hold every scope.
//
// A nil grantable, and an empty or duplicate scope name, make [NewIssuer] fail
// with [ErrInvalidConfig]. The scope names are copied; grantable is shared.
// Several literals are merged as [GrantsOptions] describes.
//
// Example:
//
//	grants := apitoken.NewGrants(grantableScopes, {
//		Scopes: {
//			Scopes: {"posts:read", "posts:write", "users:write"},
//		},
//	})
//
// where grantableScopes is a named function:
//
//	func grantableScopes(ctx context.Context, subject string) ([]string, error) {
//		if isAdmin(ctx, subject) {
//			return []string{"posts:read", "posts:write", "users:write"}, nil
//		}
//
//		return []string{"posts:read", "posts:write"}, nil
//	}
func NewGrants(grantable func(ctx context.Context, subject string) ([]string, error), layers ...GrantsOptions) *Grants {
	return &Grants{
		grantable: grantable,
		options:   options.Merge(layers),
	}
}

// deviceIdle returns the idle limit with its default applied: zero for no
// limit.
func (settings Options) deviceIdle() time.Duration {
	switch settings.DeviceIdleTTL {
	case unlimited:
		return 0
	case 0:
		return DefaultDeviceIdleTTL
	}

	return settings.DeviceIdleTTL
}

// validate checks the settings no field can check alone.
func (settings Options) validate() error {
	if err := storage.ValidInstance(settings.Instance); err != nil {
		return err
	}
	if !prefixPattern.MatchString(settings.Prefix) {
		return fmt.Errorf("prefix %q must be 2 to 16 lowercase letters or digits", settings.Prefix)
	}
	if settings.MaxTTL < 0 {
		return errors.New("negative maximum lifetime")
	}
	if settings.DeviceIdleTTL < unlimited {
		return fmt.Errorf("device idle lifetime %v: only %d turns the limit off", settings.DeviceIdleTTL, unlimited)
	}
	if settings.DisablePersonalTokens && settings.DisableDeviceTokens {
		return errors.New("both token kinds are disabled: leave personal or device tokens enabled")
	}

	return settings.Grants.validate()
}

// validate checks the scope catalog and its grant function: names are unique
// and non-empty, the function exists and the lifetime is one of the documented
// modes. A nil Grants is valid and means no catalog.
func (grants *Grants) validate() error {
	if grants == nil {
		return nil
	}
	if grants.grantable == nil {
		return errors.New("Grants needs a grant function: build it with NewGrants, passing AnyScope to grant every scope")
	}
	if grants.options.TTL < unlimited {
		return fmt.Errorf("grant lifetime %v: only %d fixes the scopes at issue", grants.options.TTL, unlimited)
	}
	catalog := slices.Sorted(slices.Values(grants.options.Scopes))
	if slices.Contains(catalog, "") || slices.Contains(catalog, anyScope) || len(slices.Compact(catalog)) != len(grants.options.Scopes) {
		return errors.New("scopes must be unique and non-empty")
	}

	return nil
}
