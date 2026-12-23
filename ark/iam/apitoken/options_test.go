package apitoken_test

import (
	"errors"
	"testing"

	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
	"arkoren.dev/core/service/database"

	"arkoren.dev/ark/iam/apitoken"
)

// newIssuerWith builds an issuer on the users and database of a test system
// with only configure applied, and returns the construction error.
func newIssuerWith(t *testing.T, db *database.Database, instance string, configure apitoken.Options) (*apitoken.Issuer, error) {
	t.Helper()

	sys := newSystem(t, db, instance+"_x")

	return apitoken.NewIssuer(sys.provider, db, cache.New(memorycache.New()), configure)
}

// TestGrantsRequireAGrantFunctionWithACatalog verifies a catalog without a
// grant function is an invalid configuration.
func TestGrantsRequireAGrantFunctionWithACatalog(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		_, err := newIssuerWith(t, db, instance, {
			Instance: instance,
			Grants: apitoken.NewGrants(nil, {
				Scopes: {"posts:read"},
			}),
		})
		if !errors.Is(err, apitoken.ErrInvalidConfig) {
			t.Fatalf("catalog without a grant function error = %v, want ErrInvalidConfig", err)
		}
	})
}

// TestGrantsRejectInvalidCatalog verifies empty and duplicate names are
// invalid.
func TestGrantsRejectInvalidCatalog(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		for _, catalog := range [][]string{{
			"",
		}, {
			"a",
			"a",
		}} {
			_, err := newIssuerWith(t, db, instance, {
				Instance: instance,
				Grants: apitoken.NewGrants(apitoken.AnyScope, {
					Scopes: catalog,
				}),
			})
			if !errors.Is(err, apitoken.ErrInvalidConfig) {
				t.Errorf("catalog %q error = %v, want ErrInvalidConfig", catalog, err)
			}
		}
	})
}

// TestNoTokenKindIsInvalid verifies disabling both kinds is refused.
func TestNoTokenKindIsInvalid(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		_, err := newIssuerWith(t, db, instance, {
			Instance:              instance,
			DisablePersonalTokens: true,
			DisableDeviceTokens:   true,
		})
		if !errors.Is(err, apitoken.ErrInvalidConfig) {
			t.Fatalf("no token kind error = %v, want ErrInvalidConfig", err)
		}
	})
}

// TestTokenKindsDefaultToEnabled verifies both kinds are on unless switched off.
func TestTokenKindsDefaultToEnabled(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		issuer, err := newIssuerWith(t, db, instance, {
			Instance: instance,
		})
		if err != nil || !issuer.PersonalTokens() || !issuer.DeviceTokens() {
			t.Fatalf("NewIssuer = %v; want both kinds on", err)
		}
	})
}

// TestZeroGrantsIsInvalid verifies a Grants literal that [apitoken.NewGrants]
// did not build fails construction instead of counting as no catalog: an empty
// part must never weaken the ceiling by accident.
func TestZeroGrantsIsInvalid(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		_, err := newIssuerWith(t, db, instance, apitoken.Options{
			Instance: instance,
			Grants:   &apitoken.Grants{},
		})
		if !errors.Is(err, apitoken.ErrInvalidConfig) {
			t.Fatalf("zero Grants error = %v, want ErrInvalidConfig", err)
		}
	})
}

// TestOnlyMinusOneTurnsALimitOff verifies the other negative values keep
// failing construction: only exactly -1 turns the device idle limit off, and
// the grant lifetime follows the same rule.
func TestOnlyMinusOneTurnsALimitOff(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		invalid := []apitoken.Options{
			{
				Instance:      instance,
				DeviceIdleTTL: -2,
			},
			{
				Instance: instance,
				MaxTTL:   -1,
			},
			{
				Instance: instance,
				Grants: apitoken.NewGrants(apitoken.AnyScope, {
					Scopes: {"posts:read"},
					TTL:    -2,
				}),
			},
		}
		for index, settings := range invalid {
			if _, err := newIssuerWith(t, db, instance, settings); !errors.Is(err, apitoken.ErrInvalidConfig) {
				t.Errorf("settings %d error = %v, want ErrInvalidConfig", index, err)
			}
		}
	})
}
