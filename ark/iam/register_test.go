package iam_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/http/router"
	"arkoren.dev/foundation/totp"

	"arkoren.dev/ark/iam"
	"arkoren.dev/ark/iam/apitoken"
)

// TestRegisterOnlyRegistersEnabledFeatures verifies the route table per feature set.
func TestRegisterOnlyRegistersEnabledFeatures(t *testing.T) {
	t.Parallel()

	all := map[string][]string{
		"password":  strings.Split("POST /register,POST /login,PUT /password,POST /password/forgot,POST /password/reset", ","),
		"twofactor": strings.Split("POST /two-factor/setup,POST /two-factor,DELETE /two-factor,POST /two-factor/recovery-codes,POST /login/challenge,GET /login/pending", ","),
		"tokens":    strings.Split("GET /tokens,POST /tokens,DELETE /tokens/abc,POST /device-tokens,DELETE /device-tokens/current", ","),
		"providers": strings.Split("GET /fake,GET /fake/callback,GET /connections,POST /connections/fake,DELETE /connections/abc", ","),
		"always":    strings.Split("POST /logout,GET /sessions,DELETE /sessions,DELETE /sessions/abc,DELETE /account,POST /email/verify,POST /email/verify/resend", ","),
	}
	features := map[string]layer{
		"password": registering(),
		"twofactor": with({
			TwoFactor: iam.NewTwoFactor(totp.New("Example"), cipher(t)),
		}),
		"tokens": with({
			Tokens: iam.NewTokens(),
		}),
		"providers": with({
			Providers: {
				iam.NewProvider(fakeProvider{name: "fake"}),
			},
		}),
		"always": with({}),
	}
	for enabled := range all {
		sys := newApp(t, memoryDatabase(t), newInstance(t), features[enabled])
		for feature, routes := range all {
			want := feature == enabled || feature == "always"
			for _, route := range routes {
				method, path, _ := strings.Cut(route, " ")
				if got := sys.router.Has(method, path); got != want {
					t.Errorf("with only %s: %s mounted = %v, want %v", enabled, route, got, want)
				}
			}
		}
	}
}

// TestRegisterNeverPanicsOnAcceptedConfiguration verifies Register succeeds for every
// feature combination New accepts, and mounts a route only when its requirement
// holds: forgot and reset need Reset, the email routes need Verification,
// register needs Registration, and each token kind's routes need that kind.
func TestRegisterNeverPanicsOnAcceptedConfiguration(t *testing.T) {
	t.Parallel()

	ownProvider := func(t *testing.T) (*auth.UserProvider, *ownUsers) {
		t.Helper()
		users := newOwnUsers(t)
		provider, err := auth.NewUserProvider(users.driver)
		if err != nil {
			t.Fatalf("NewUserProvider: %v", err)
		}

		return provider, users
	}
	verified := func(context.Context, string) (bool, error) { return true, nil }
	proved := func(context.Context, string) (bool, error) { return false, nil }
	emailRoutes := []string{"POST /email/verify", "POST /email/verify/resend"}
	resetRoutes := []string{"POST /password/forgot", "POST /password/reset"}
	own := func(users *ownUsers, create bool) iam.UsersOptions {
		settings := iam.UsersOptions{
			Lookup: users.lookup,
			Rotate: users.rotate,
		}
		if create {
			settings.Create = users.create
			settings.Verified = verified
			settings.ProveEmail = proved
		}

		return settings
	}
	everything := func(t *testing.T) layer {
		return with({
			TwoFactor: iam.NewTwoFactor(totp.New("Example"), cipher(t)),
			Tokens:    iam.NewTokens(),
			Providers: {
				iam.NewProvider(fakeProvider{name: "fake"}, signUp),
			},
		})
	}
	type scenario struct {
		name  string
		wire  wire
		build func(t *testing.T) []layer
		// absent lists routes that must not be mounted.
		absent []string
	}
	var tests []scenario
	add := func(name string, w wire, absent []string, build func(t *testing.T) []layer) {
		tests = append(tests, scenario{name, w, build, absent})
	}
	add("nothing", wire{}, slices.Concat(emailRoutes, resetRoutes), func(*testing.T) []layer {
		return nil
	})
	add("password with neither reset nor verification", wire{}, slices.Concat([]string{"POST /register"}, emailRoutes, resetRoutes), func(*testing.T) []layer {
		return []layer{
			with({
				Password: iam.NewPassword(hasher()),
			}),
		}
	})
	add("password without registration", both, []string{"POST /register"}, func(*testing.T) []layer {
		return []layer{recovering()}
	})
	add("password with registration and reset only", wire{reset: true}, emailRoutes, func(*testing.T) []layer {
		return []layer{registering()}
	})
	add("password with registration, reset and verification", both, nil, func(*testing.T) []layer {
		return []layer{registering()}
	})
	add("twofactor", both, resetRoutes, func(t *testing.T) []layer {
		return []layer{
			with({
				TwoFactor: iam.NewTwoFactor(totp.New("Example"), cipher(t)),
			}),
		}
	})
	add("tokens", both, resetRoutes, func(*testing.T) []layer {
		return []layer{
			with({
				Tokens: iam.NewTokens(),
			}),
		}
	})
	add("personal tokens only", both, []string{"POST /device-tokens", "DELETE /device-tokens/current"}, func(*testing.T) []layer {
		return []layer{
			with({
				Tokens: iam.NewTokens({
					DisableDeviceTokens: true,
				}),
			}),
		}
	})
	add("device tokens only", both, []string{"POST /tokens"}, func(*testing.T) []layer {
		return []layer{
			with({
				Tokens: iam.NewTokens({
					DisablePersonalTokens: true,
				}),
			}),
		}
	})
	add("token catalog with a grant function", both, nil, func(*testing.T) []layer {
		return []layer{
			with({
				Tokens: iam.NewTokens({
					Grants: apitoken.NewGrants(apitoken.AnyScope, {
						Scopes: {"posts:read"},
						TTL:    time.Minute,
					}),
				}),
			}),
		}
	})
	add("providers", both, nil, func(*testing.T) []layer {
		return []layer{
			with({
				Providers: {
					iam.NewProvider(fakeProvider{name: "fake"}),
				},
			}),
		}
	})
	add("providers with sign-up", both, nil, func(*testing.T) []layer {
		return []layer{
			with({
				Providers: {
					iam.NewProvider(fakeProvider{name: "fake"}, signUp),
				},
			}),
		}
	})
	add("everything", both, nil, func(t *testing.T) []layer {
		return []layer{registering(), everything(t)}
	})
	add("own users without create", wire{}, slices.Concat([]string{"POST /register", "DELETE /account"}, emailRoutes, resetRoutes), func(t *testing.T) []layer {
		provider, users := ownProvider(t)

		return []layer{
			with({
				Users:    iam.NewUsers(provider, own(users, false)),
				Password: iam.NewPassword(hasher()),
			}),
		}
	})
	add("own users without create, with reset", wire{reset: true}, slices.Concat([]string{"POST /register", "DELETE /account"}, emailRoutes), func(t *testing.T) []layer {
		provider, users := ownProvider(t)

		return []layer{
			with({
				Users: iam.NewUsers(provider, own(users, false)),
			}),
			recovering(),
		}
	})
	add("own users with create and registration", wire{}, slices.Concat([]string{"DELETE /account"}, emailRoutes, resetRoutes), func(t *testing.T) []layer {
		provider, users := ownProvider(t)

		return []layer{
			with({
				Users: iam.NewUsers(provider, own(users, true)),
			}),
			registering(),
		}
	})
	add("own users with create, without registration", wire{}, []string{"POST /register", "DELETE /account"}, func(t *testing.T) []layer {
		provider, users := ownProvider(t)

		return []layer{
			with({
				Users:    iam.NewUsers(provider, own(users, true)),
				Password: iam.NewPassword(hasher()),
			}),
		}
	})
	add("own users with everything", wire{reset: true}, slices.Concat([]string{"DELETE /account"}, emailRoutes), func(t *testing.T) []layer {
		provider, users := ownProvider(t)

		return []layer{
			with({
				Users: iam.NewUsers(provider, own(users, true)),
			}),
			registering(),
			everything(t),
		}
	})
	for _, test := range tests {
		identity, err := newFacadeWith(t, test.wire, test.build(t)...)
		if err != nil {
			t.Fatalf("%s: New: %v", test.name, err)
		}
		r := router.New()
		if panics(func() { identity.Register(r) }) {
			t.Errorf("%s: Register panicked", test.name)
		}
		for _, route := range test.absent {
			method, path, _ := strings.Cut(route, " ")
			if r.Has(method, path) {
				t.Errorf("%s: %s is mounted without its requirement", test.name, route)
			}
		}
	}
}
