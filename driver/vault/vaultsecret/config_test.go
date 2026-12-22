package vaultsecret

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/vault/api"

	"arkoren.dev/core/service/secret"
)

// TestNewMergesLayersBeforeValidation verifies that a later address replaces
// an invalid earlier address before SDK validation of the completed settings.
func TestNewMergesLayersBeforeValidation(t *testing.T) {
	t.Parallel()

	driver, err := New({
		Address: "://invalid",
	}, {
		Address: "http://127.0.0.1:8200",
	})

	if err != nil || driver == nil {
		t.Fatalf("New = %v, %v", driver, err)
	}
}

// failingAuth is an auth method whose login always fails.
type failingAuth struct{}

// Login always returns an error.
func (failingAuth) Login(context.Context, *api.Client) (*api.Secret, error) {
	return nil, errors.New("denied")
}

// TestNewWithAuthReturnsNotStartedBeforeStart verifies that a driver with an
// auth method refuses requests until Start logs in.
func TestNewWithAuthReturnsNotStartedBeforeStart(t *testing.T) {
	t.Parallel()

	driver, err := New({
		Auth: failingAuth{},
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := driver.Delete(t.Context(), "name"); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("Delete error = %v, want ErrNotStarted", err)
	}
}

// TestStartFailsWhenLoginFails verifies that Start surfaces login errors.
func TestStartFailsWhenLoginFails(t *testing.T) {
	t.Parallel()

	driver, err := New({
		Auth: failingAuth{},
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := driver.Start(t.Context()); err == nil {
		t.Fatal("Start error = nil, want login error")
	}
}

// TestNewPublishesMergedMountAndToken uses a local Vault-shaped response to
// observe the merged mount and token, and that later edits to a literal the
// caller kept cannot change a published driver.
func TestNewPublishesMergedMountAndToken(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/application/data/name" || request.Header.Get("X-Vault-Token") != "original" {
			t.Errorf("request = %s, token = %q", request.URL.Path, request.Header.Get("X-Vault-Token"))
		}

		if _, err := io.WriteString(writer, `{"data":{"data":{"value":"test"},"metadata":{"version":1}}}`); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	base := Options{
		Address: server.URL,
		Token:   "original",
	}
	driver, err := New(base, {
		Mount: "application",
	})

	if err != nil {
		t.Fatal(err)
	}

	base.Token = "later"
	base.Mount = "later"

	if _, err := driver.Get(t.Context(), secret.Reference{
		Name: "name",
	}); err != nil {
		t.Fatal(err)
	}
}

// builderAuth records native login use without making a network request.
// Construction must retain the handle without calling Login.
type builderAuth struct {
	// calls counts login invocations on this caller-owned method.
	calls int
}

// Login records one SDK invocation and returns a deterministic failure. The
// failure lets Start exercise error propagation without starting renewal.
func (auth *builderAuth) Login(context.Context, *api.Client) (*api.Secret, error) {
	auth.calls++

	return nil, errors.New("builder login denied")
}

// TestAuthIsSharedAndDeferred checks that construction retains the native auth
// handle without calling it and that Start then uses it.
func TestAuthIsSharedAndDeferred(t *testing.T) {
	t.Parallel()

	auth := &builderAuth{}
	driver, err := New({
		Auth:   auth,
		Logger: slog.New(slog.DiscardHandler),
	})

	if err != nil {
		t.Fatal(err)
	}

	if auth.calls != 0 || driver.renewal == nil {
		t.Fatal("construction invoked auth or lost managed authentication")
	}

	if err := driver.Start(t.Context()); err == nil {
		t.Fatal("Start lost the configured auth method")
	}

	if auth.calls != 1 {
		t.Fatalf("native auth calls = %d, want 1", auth.calls)
	}
}

// TestOmittedOptionsConstructStaticDrivers verifies no layers and an empty
// layer construct independent static-token drivers with the default mount.
func TestOmittedOptionsConstructStaticDrivers(t *testing.T) {
	t.Parallel()

	first, err := New()

	if err != nil {
		t.Fatal(err)
	}

	second, err := New({})

	if err != nil {
		t.Fatal(err)
	}

	if first == second || first.renewal != nil || second.renewal != nil || !first.started.Load() {
		t.Fatal("empty options did not publish independent static drivers")
	}
}

// TestInvalidAddressFailsAfterMerge preserves SDK validation timing: the merged
// address is validated, not an earlier layer's.
func TestInvalidAddressFailsAfterMerge(t *testing.T) {
	t.Parallel()

	_, err := New({
		Address: "://invalid",
	}, {
		Mount: "application",
	})

	if err == nil {
		t.Fatal("invalid address accepted")
	}
}
