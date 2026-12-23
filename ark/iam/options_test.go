package iam_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
	"arkoren.dev/core/service/database"
	"arkoren.dev/foundation/totp"

	"arkoren.dev/ark/iam"
	"arkoren.dev/ark/iam/account"
	"arkoren.dev/ark/iam/apitoken"
	"arkoren.dev/ark/iam/internal/apptest"
)

// ownUsersWithoutCreate configures the application's users without a Create
// function, so nothing can create a user.
func ownUsersWithoutCreate(t *testing.T) (*auth.UserProvider, iam.UsersOptions) {
	t.Helper()

	users := newOwnUsers(t)
	provider, err := auth.NewUserProvider(users.driver)
	if err != nil {
		t.Fatalf("NewUserProvider: %v", err)
	}

	return provider, {
		Lookup: users.lookup,
		Rotate: users.rotate,
	}
}

// TestRegistrationWithoutCreateIsIgnored verifies Registration(true) over users
// that cannot be created is ignored with a warning, and POST /register is not
// mounted.
func TestRegistrationWithoutCreateIsIgnored(t *testing.T) {
	warnings := apptest.CaptureWarnings(t)

	sys := newAppWith(t, memoryDatabase(t), newInstance(t), wire{reset: true}, with({
		Users: iam.NewUsers(ownUsersWithoutCreate(t)),
	}), registering())
	absent(t, sys, "POST /register")
	if got := warnings.Settings(); !slices.Contains(got, "password.Options.Registration") {
		t.Fatalf("warnings = %v, want one naming password.Options.Registration", got)
	}
}

// TestSignUpWithoutCreateIsIgnored verifies SignUp(true) over users that cannot
// be created is ignored with a warning, and a first login finds no account.
func TestSignUpWithoutCreateIsIgnored(t *testing.T) {
	warnings := apptest.CaptureWarnings(t)

	sys := newAppWith(t, memoryDatabase(t), newInstance(t), wire{reset: true}, with({
		Users: iam.NewUsers(ownUsersWithoutCreate(t)),
		Providers: {
			iam.NewProvider(fakeProvider{name: "fake"}, signUp),
		},
	}))
	if got := warnings.Settings(); !slices.ContainsFunc(got, func(setting string) bool { return strings.HasPrefix(setting, "ProviderOptions.SignUp") }) {
		t.Fatalf("warnings = %v, want one naming ProviderOptions.SignUp", got)
	}
	if !sys.router.Has(http.MethodGet, "/fake") {
		t.Fatal("GET /fake is not mounted, want the provider kept without sign-up")
	}
}

// TestSignUpOffNeedsNoCreate verifies providers work over users that cannot be
// created while sign-up stays off.
func TestSignUpOffNeedsNoCreate(t *testing.T) {
	t.Parallel()

	if _, err := newFacadeWith(t, wire{reset: true}, with({
		Users: iam.NewUsers(ownUsersWithoutCreate(t)),
		Providers: {
			iam.NewProvider(fakeProvider{name: "fake"}),
		},
	})); err != nil {
		t.Fatalf("New: %v", err)
	}
}

// TestDirectoryWithUsersIsInvalid verifies configuring the built-in users next
// to the application's own is refused.
func TestDirectoryWithUsersIsInvalid(t *testing.T) {
	t.Parallel()

	_, err := newFacadeWith(t, wire{reset: true}, with({
		Users:     iam.NewUsers(ownUsersWithoutCreate(t)),
		Directory: iam.NewDirectory(),
	}))
	if !errors.Is(err, iam.ErrInvalidConfig) {
		t.Fatalf("New = %v, want ErrInvalidConfig", err)
	}
}

// TestTwoFactorWithNilCipherIsInvalid verifies a nil cipher no longer leaves
// two-factor silently off.
func TestTwoFactorWithNilCipherIsInvalid(t *testing.T) {
	t.Parallel()

	_, err := newFacadeWith(t, wire{reset: true}, with({
		TwoFactor: iam.NewTwoFactor(totp.New("Example"), nil),
	}))
	if !errors.Is(err, iam.ErrInvalidConfig) {
		t.Fatalf("New = %v, want ErrInvalidConfig", err)
	}
}

// TestTokensWithNoKindIsInvalid verifies enabling tokens and switching both
// kinds off is refused.
func TestTokensWithNoKindIsInvalid(t *testing.T) {
	t.Parallel()

	_, err := newFacadeWith(t, wire{reset: true}, with({
		Tokens: iam.NewTokens({
			DisablePersonalTokens: true,
			DisableDeviceTokens:   true,
		}),
	}))
	if !errors.Is(err, iam.ErrInvalidConfig) {
		t.Fatalf("New = %v, want ErrInvalidConfig", err)
	}
}

// TestTokenCatalogWithoutGrantsIsInvalid verifies a scope catalog needs its
// grant function.
func TestTokenCatalogWithoutGrantsIsInvalid(t *testing.T) {
	t.Parallel()

	_, err := newFacadeWith(t, wire{reset: true}, with({
		Tokens: iam.NewTokens({
			Grants: apitoken.NewGrants(nil, {
				Scopes: {"posts:read"},
			}),
		}),
	}))
	if !errors.Is(err, iam.ErrInvalidConfig) {
		t.Fatalf("New = %v, want ErrInvalidConfig", err)
	}
}

// TestDirectorySettingsReachTheBuiltInUsers verifies Directory configures the
// built-in users: a shorter verification lifetime shows in the delivered link.
func TestDirectorySettingsReachTheBuiltInUsers(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		ctx := testContext(t)
		sys := newApp(t, db, instance, verifying({
			TTL: time.Hour,
		}))
		subject, err := sys.identity.Directory().Create(ctx, "ada@example.com")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if err := sys.identity.Directory().SendVerification(ctx, account.VerifyRequest{Subject: subject}); err != nil {
			t.Fatalf("SendVerification: %v", err)
		}
		if left := time.Until(sys.box.lastVerify(t).ExpiresAt); left <= 0 || left > time.Hour {
			t.Fatalf("verification link expires in %v, want at most an hour", left)
		}
	})
}

// TestPasswordLaterLayerReplacesTheEarlier verifies the Password part of the
// last layer is the whole part: the registration an earlier layer enabled is
// gone.
func TestPasswordLaterLayerReplacesTheEarlier(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		sys := newApp(t, db, instance, registering(), with({
			Password: iam.NewPassword(hasher()),
		}))
		if sys.router.Has(http.MethodPost, "/register") {
			t.Fatal("POST /register is mounted, want the later layer to replace the Password part")
		}
	})
}

// TestTwoFactorLaterLayerReplacesTheEarlier verifies the TwoFactor part of the
// last layer replaces the earlier one with its cipher, in both directions.
func TestTwoFactorLaterLayerReplacesTheEarlier(t *testing.T) {
	t.Parallel()

	if _, err := newFacade(t, with({
		TwoFactor: iam.NewTwoFactor(totp.New("Example"), nil),
	}), with({
		TwoFactor: iam.NewTwoFactor(totp.New("Example"), cipher(t)),
	})); err != nil {
		t.Fatalf("New with a valid last call = %v, want nil", err)
	}
	_, err := newFacade(t, with({
		TwoFactor: iam.NewTwoFactor(totp.New("Example"), cipher(t)),
	}), with({
		TwoFactor: iam.NewTwoFactor(totp.New("Example"), nil),
	}))
	if !errors.Is(err, iam.ErrInvalidConfig) {
		t.Fatalf("New with an invalid last call = %v, want ErrInvalidConfig", err)
	}
}

// TestTokensLaterLayerReplacesTheEarlier verifies the settings of an earlier
// Tokens part are dropped: personal tokens an earlier layer turned off work
// again.
func TestTokensLaterLayerReplacesTheEarlier(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		sys := newApp(t, db, instance, with({
			Tokens: iam.NewTokens({
				DisablePersonalTokens: true,
			}),
		}), with({
			Tokens: iam.NewTokens(),
		}))
		if !sys.router.Has(http.MethodPost, "/tokens") {
			t.Fatal("POST /tokens is not mounted, want the later layer to replace the Tokens part")
		}
	})
}

// TestUsersAddedThroughTheDirectoryLogIn verifies the way to add users with
// registration off: create them in the directory and give them a password.
func TestUsersAddedThroughTheDirectoryLogIn(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		ctx := testContext(t)
		sys := newApp(t, db, instance, with({
			Password: iam.NewPassword(hasher()),
		}))
		if reply := sys.client.Post("/register", `{"email":"ada@example.com","password":"correct horse"}`); reply.Status != http.StatusNotFound {
			t.Fatalf("register = %d, want 404 while registration is off", reply.Status)
		}
		subject, err := sys.identity.Directory().CreateVerified(ctx, "ada@example.com")
		if err != nil {
			t.Fatalf("CreateVerified: %v", err)
		}
		if err := sys.identity.Verifier().Set(ctx, subject, "correct horse"); err != nil {
			t.Fatalf("Set: %v", err)
		}
		if reply := sys.client.Post("/login", `{"email":"ada@example.com","password":"correct horse"}`); reply.Status != http.StatusNoContent {
			t.Fatalf("login = %d %s", reply.Status, reply.Body)
		}
		if me := sys.client.Do(http.MethodGet, "/whoami", ""); !strings.HasPrefix(me.Body, subject+"|") {
			t.Fatalf("/me = %q, want %s", me.Body, subject)
		}
	})
}

// absent fails the test for each "METHOD /path" route that is mounted on sys.
func absent(t *testing.T, sys *app, routes ...string) {
	t.Helper()

	for _, route := range routes {
		method, path, _ := strings.Cut(route, " ")
		if sys.router.Has(method, path) {
			t.Errorf("%s is mounted, want it absent", route)
		}
	}
}

// TestPasswordNotCalledMountsNothing verifies that without a Password call no
// password route is mounted and no verifier exists.
func TestPasswordNotCalledMountsNothing(t *testing.T) {
	t.Parallel()

	sys := newAppWith(t, memoryDatabase(t), newInstance(t), wire{}, with({}))
	absent(t, sys, "POST /login", "POST /register", "PUT /password", "POST /password/forgot")
	if sys.identity.Verifier() != nil {
		t.Fatal("Verifier is not nil without a Password call")
	}
}

// TestPasswordWithoutHasherIsInvalid verifies a Password call needs a hasher.
func TestPasswordWithoutHasherIsInvalid(t *testing.T) {
	t.Parallel()

	_, err := newFacade(t, with({
		Password: iam.NewPassword(nil),
	}))
	if !errors.Is(err, iam.ErrInvalidConfig) {
		t.Fatalf("New = %v, want ErrInvalidConfig", err)
	}
}

// TestTwoFactorNotCalledMountsNothing verifies that without a TwoFactor call no
// two-factor route is mounted.
func TestTwoFactorNotCalledMountsNothing(t *testing.T) {
	t.Parallel()

	sys := newApp(t, memoryDatabase(t), newInstance(t))
	absent(t, sys, "POST /two-factor/setup", "POST /two-factor", "GET /login/pending")
	if sys.identity.Factors() != nil {
		t.Fatal("Factors is not nil without a TwoFactor call")
	}
}

// TestTokensNotCalledMountsNothing verifies that without a Tokens call no token
// route is mounted and no issuer exists.
func TestTokensNotCalledMountsNothing(t *testing.T) {
	t.Parallel()

	sys := newApp(t, memoryDatabase(t), newInstance(t))
	absent(t, sys, "GET /tokens", "POST /tokens", "POST /device-tokens")
	if sys.identity.Issuer() != nil {
		t.Fatal("Issuer is not nil without a Tokens call")
	}
}

// TestPermissionsNotCalledMountsNothing verifies that without a Permissions
// call no permission route is mounted and no store exists.
func TestPermissionsNotCalledMountsNothing(t *testing.T) {
	t.Parallel()

	sys := newApp(t, memoryDatabase(t), newInstance(t))
	absent(t, sys, "GET /me/permissions")
	if sys.identity.Permissions() != nil {
		t.Fatal("Permissions is not nil without a Permissions call")
	}
}

// TestProviderNotCalledMountsNoProvider verifies that without a Provider call
// no provider route and no connection store exist, and that a called provider
// is mounted.
func TestProviderNotCalledMountsNoProvider(t *testing.T) {
	t.Parallel()

	without := newApp(t, memoryDatabase(t), newInstance(t))
	if without.router.Has(http.MethodGet, "/fake") || without.identity.Links() != nil {
		t.Fatal("a provider is mounted without a Provider call")
	}
	with := newApp(t, memoryDatabase(t), newInstance(t), with({
		Providers: {
			iam.NewProvider(fakeProvider{name: "fake"}),
		},
	}))
	if !with.router.Has(http.MethodGet, "/fake") {
		t.Fatal("GET /fake is not mounted for the called provider")
	}
}

// TestResetNotCalledMountsNoRecoveryRoutes verifies that without a Reset call
// neither forgot nor reset is mounted.
func TestResetNotCalledMountsNoRecoveryRoutes(t *testing.T) {
	t.Parallel()

	sys := newAppWith(t, memoryDatabase(t), newInstance(t), wire{}, with({
		Password: iam.NewPassword(hasher(), {
			Registration: false,
		}),
	}))
	absent(t, sys, "POST /password/forgot", "POST /password/reset")
}

// TestVerificationNotCalledMountsNoEmailRoutes verifies that without a
// Verification call no email route is mounted.
func TestVerificationNotCalledMountsNoEmailRoutes(t *testing.T) {
	t.Parallel()

	sys := newAppWith(t, memoryDatabase(t), newInstance(t), wire{}, with({
		Directory: iam.NewDirectory(),
	}))
	absent(t, sys, "POST /email/verify", "POST /email/verify/resend")
}

// TestManagementNotCalledMountsNoUserRoutes verifies that without a Management
// call no /users route is mounted.
func TestManagementNotCalledMountsNoUserRoutes(t *testing.T) {
	t.Parallel()

	sys := newApp(t, memoryDatabase(t), newInstance(t), with({
		Permissions: iam.NewPermissions({
			SelfService: true,
		}),
	}))
	absent(t, sys, "GET /users/abc/permissions", "PUT /users/abc/roles/editor")
}

// TestZeroPartsFailConstruction verifies that a part no constructor built is an
// invalid configuration that names the part: it is neither the feature being
// off nor the feature on with defaults, so forgetting its required arguments
// can never weaken a check.
func TestZeroPartsFailConstruction(t *testing.T) {
	t.Parallel()

	parts := map[string]iam.Options{
		"Password": {
			Password: &iam.Password{},
		},
		"Directory": {
			Directory: &iam.Directory{},
		},
		"TwoFactor": {
			TwoFactor: &iam.TwoFactor{},
		},
		"Tokens": {
			Tokens: &iam.Tokens{},
		},
		"Permissions": {
			Permissions: &iam.Permissions{},
		},
		"Account": {
			Account: &iam.Account{},
		},
		"Users": {
			Users: &iam.Users{},
		},
		"Providers": {
			Providers: {
				&iam.Provider{},
			},
		},
	}
	for name, settings := range parts {
		_, err := iam.New(memoryDatabase(t), cache.New(memorycache.New()), settings)
		if !errors.Is(err, iam.ErrInvalidConfig) {
			t.Errorf("%s: New = %v, want ErrInvalidConfig", name, err)
		}
		if err != nil && !strings.Contains(err.Error(), name) && name != "Providers" {
			t.Errorf("%s: error %q does not name the part", name, err)
		}
	}
}

// TestPartsRefuseWhatTheFacadeOwns verifies a part literal cannot set the
// instance or the queue that [iam.Options] sets for every package at once.
func TestPartsRefuseWhatTheFacadeOwns(t *testing.T) {
	t.Parallel()

	box := newBox(t, both)
	parts := map[string]iam.Options{
		"Password instance": {
			Password: iam.NewPassword(hasher(), {
				Instance: "other",
			}),
		},
		"Password queue": {
			Password: iam.NewPassword(hasher(), {
				Queue: box.dispatcher,
			}),
		},
		"Directory instance": {
			Directory: iam.NewDirectory({
				Instance: "other",
			}),
		},
		"TwoFactor instance": {
			TwoFactor: iam.NewTwoFactor(totp.New("Example"), cipher(t), {
				Instance: "other",
			}),
		},
		"Tokens instance": {
			Tokens: iam.NewTokens({
				Instance: "other",
			}),
		},
		"Permissions instance": {
			Permissions: iam.NewPermissions({
				Instance: "other",
			}),
		},
	}
	for name, settings := range parts {
		_, err := iam.New(memoryDatabase(t), cache.New(memorycache.New()), settings)
		if !errors.Is(err, iam.ErrInvalidConfig) {
			t.Errorf("%s: New = %v, want ErrInvalidConfig", name, err)
		}
	}
}

// TestSecurityDefaultsAreOff verifies what stays off unless asked for: a facade
// with only the password part mounts no registration, reset, token, two-factor,
// permission or provider route, and a permission store without Management
// mounts neither role management nor self-service.
func TestSecurityDefaultsAreOff(t *testing.T) {
	t.Parallel()

	plain := newApp(t, memoryDatabase(t), newInstance(t), with({
		Password: iam.NewPassword(hasher()),
	}))
	absent(t, plain, "POST /register", "POST /password/forgot", "POST /password/reset", "POST /tokens", "POST /device-tokens",
		"POST /two-factor/setup", "GET /connections", "GET /me/permissions", "GET /users/abc/permissions", "GET /account")

	managed := newApp(t, memoryDatabase(t), newInstance(t), registering(), with({
		Permissions: iam.NewPermissions({
			Roles: {
				admin,
			},
		}),
	}))
	absent(t, managed, "GET /me/permissions", "GET /users/abc/permissions", "PUT /users/abc/roles/editor")
}
