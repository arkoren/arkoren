package oauthauth

import (
	"testing"

	"arkoren.dev/core/auth"
)

// TestGoogleLaterLayerReplacesHostedDomain checks that the last literal sets the
// verified-domain restriction and the authorization hint.
func TestGoogleLaterLayerReplacesHostedDomain(t *testing.T) {
	t.Parallel()

	provider := Google({
		HostedDomain: "first.example",
	}, {
		HostedDomain: "example.com",
	})

	_, err := provider.identity(auth.External{
		Issuer: googleIssuer,
		Claims: map[string]any{"hd": "example.com"},
	})

	if err != nil {
		t.Fatal(err)
	}

	if provider.authParams["hd"] != "example.com" {
		t.Fatal("authorization hint did not follow the later literal")
	}

	_, err = provider.identity(auth.External{
		Issuer: googleIssuer,
		Claims: map[string]any{"hd": "first.example"},
	})

	if err == nil {
		t.Fatal("earlier hosted domain still accepted")
	}
}

// TestGoogleEmptyOptionsKeepPreset checks that an empty literal adds no
// hosted-domain restriction and leaves Google's required default scopes.
func TestGoogleEmptyOptionsKeepPreset(t *testing.T) {
	t.Parallel()

	provider := Google(GoogleOptions{})

	if len(provider.authParams) != 0 || len(provider.scopes) != 3 {
		t.Fatal("empty literal changed the preset")
	}
}

// requireGoogleVerify verifies a token with the given claims against a Google
// provider built with settings: Verify must fail exactly when wantErr is set, and
// on success must report the test issuer and the wantEmail address.
func requireGoogleVerify(
	t *testing.T,
	idp *testProvider,
	settings GoogleOptions,
	claims map[string]any,
	wantErr bool,
	wantEmail string,
) {
	t.Helper()

	client := newClient(t, google(idp.server.URL, settings))

	identity, err := client.Verify(t.Context(), idp.sign(claims))

	if (err != nil) != wantErr {
		t.Fatalf("Verify() error = %v, wantErr %v", err, wantErr)
	}

	if err == nil && (identity.Issuer != idp.server.URL || identity.Email != wantEmail) {
		t.Errorf("identity = %q %q", identity.Issuer, identity.Email)
	}
}

// TestGoogleFullIssuer verifies the Google full issuer case: issuer normalization, hosted domain and email checks.
func TestGoogleFullIssuer(t *testing.T) {
	t.Parallel()

	idp := newTestProvider(t)

	requireGoogleVerify(t, idp, GoogleOptions{}, map[string]any{"email": "a@b.c", "email_verified": true}, false, "a@b.c")
}

// TestGoogleBareIssuer verifies the Google bare issuer case: issuer normalization, hosted domain and email checks.
func TestGoogleBareIssuer(t *testing.T) {
	t.Parallel()

	idp := newTestProvider(t)
	bare := idp.server.URL[len("http://"):]

	requireGoogleVerify(t, idp, GoogleOptions{}, map[string]any{"iss": bare, "email": "a@b.c", "email_verified": true}, false, "a@b.c")
}

// TestGoogleOtherIssuer verifies the Google other issuer case: issuer normalization, hosted domain and email checks.
func TestGoogleOtherIssuer(t *testing.T) {
	t.Parallel()

	idp := newTestProvider(t)

	requireGoogleVerify(t, idp, GoogleOptions{}, map[string]any{"iss": "https://evil.test"}, true, "")
}

// TestGoogleUnverifiedEmail verifies the Google unverified email case: issuer normalization, hosted domain and email checks.
func TestGoogleUnverifiedEmail(t *testing.T) {
	t.Parallel()

	idp := newTestProvider(t)

	requireGoogleVerify(t, idp, GoogleOptions{}, map[string]any{"email": "a@b.c", "email_verified": false}, false, "")
}

// TestGoogleMissingVerified verifies the Google missing verified case: issuer normalization, hosted domain and email checks.
func TestGoogleMissingVerified(t *testing.T) {
	t.Parallel()

	idp := newTestProvider(t)

	requireGoogleVerify(t, idp, GoogleOptions{}, map[string]any{"email": "a@b.c"}, false, "")
}

// TestGoogleHostedDomainMatch verifies the Google hd match case: issuer normalization, hosted domain and email checks.
func TestGoogleHostedDomainMatch(t *testing.T) {
	t.Parallel()

	idp := newTestProvider(t)

	requireGoogleVerify(t, idp, GoogleOptions{
		HostedDomain: "b.c",
	}, map[string]any{"hd": "b.c"}, false, "")
}

// TestGoogleHostedDomainMismatch verifies the Google hd mismatch case: issuer normalization, hosted domain and email checks.
func TestGoogleHostedDomainMismatch(t *testing.T) {
	t.Parallel()

	idp := newTestProvider(t)

	requireGoogleVerify(t, idp, GoogleOptions{
		HostedDomain: "b.c",
	}, map[string]any{"hd": "x.y"}, true, "")
}

// TestGoogleHostedDomainAbsent verifies the Google hd absent case: issuer normalization, hosted domain and email checks.
func TestGoogleHostedDomainAbsent(t *testing.T) {
	t.Parallel()

	idp := newTestProvider(t)

	requireGoogleVerify(t, idp, GoogleOptions{
		HostedDomain: "b.c",
	}, nil, true, "")
}

// TestGoogleHostedDomainParam verifies the hd authorization parameter and defaults.
func TestGoogleHostedDomainParam(t *testing.T) {
	t.Parallel()

	provider := Google({
		HostedDomain: "b.c",
	})

	if provider.authParams["hd"] != "b.c" || provider.issuer != "https://accounts.google.com" || len(provider.scopes) != 3 {
		t.Errorf("provider = %+v", provider)
	}

	if params := Google().authParams; len(params) != 0 {
		t.Errorf("authParams = %v", params)
	}
}
