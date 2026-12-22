package oauthauth

import (
	"slices"
	"strings"
	"testing"
)

// TestClientCopiesInputLists checks that the client owns its scope and audience
// lists, so the caller's literal can change after construction.
func TestClientCopiesInputLists(t *testing.T) {
	t.Parallel()

	scopes := []string{"openid", "email"}
	audiences := []string{"api"}
	native := []string{"app"}

	client, err := New(OIDC("https://issuer.example"), testCipher(t), "client", {
		Scopes:          scopes,
		Audiences:       audiences,
		NativeAudiences: native,
		DisablePKCE:     true,
	})

	if err != nil {
		t.Fatal(err)
	}

	scopes[0] = "input-mutated"
	audiences[0] = "input-mutated"
	native[0] = "input-mutated"

	if !slices.Equal(client.config.Scopes, []string{"openid", "email"}) {
		t.Fatal("scope storage escaped")
	}

	if !slices.Equal(client.config.Audiences, []string{"api"}) || !slices.Equal(client.config.NativeAudiences, []string{"app"}) {
		t.Fatal("audience storage escaped")
	}

	if !client.config.DisablePKCE {
		t.Fatal("explicit PKCE disable was lost")
	}
}

// TestClientLaterLayerReplacesWholeList checks that a later literal replaces a
// list instead of joining it, and keeps the fields it does not set.
func TestClientLaterLayerReplacesWholeList(t *testing.T) {
	t.Parallel()

	client, err := New(OIDC("https://issuer.example"), testCipher(t), "client", {
		Scopes: {
			"openid",
			"email",
		},
		Name: "first",
	}, {
		Scopes: {
			"openid",
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(client.config.Scopes, []string{"openid"}) || client.Name() != "first" {
		t.Fatalf("config = %v", client.config)
	}
}

// TestClientEmptyAudienceListClearsEarlierList checks that an explicitly empty
// audience list, stricter than a list, replaces an earlier one and that an
// omitted list leaves it in force.
func TestClientEmptyAudienceListClearsEarlierList(t *testing.T) {
	t.Parallel()

	client, err := New(OIDC("https://issuer.example"), testCipher(t), "client", {
		Audiences: {
			"api",
		},
		NativeAudiences: {
			"app",
		},
	}, {
		Audiences:       []string{},
		NativeAudiences: []string{},
	})

	if err != nil {
		t.Fatal(err)
	}

	if len(client.config.Audiences) != 0 || len(client.config.NativeAudiences) != 0 {
		t.Fatalf("empty lists did not clear: %v", client.config)
	}

	client, err = New(OIDC("https://issuer.example"), testCipher(t), "client", {
		Audiences: {
			"api",
		},
	}, {
		Name: "later",
	})

	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(client.config.Audiences, []string{"api"}) {
		t.Fatalf("omitted list changed audiences: %v", client.config)
	}
}

// TestClientEmptyLiteralKeepsSecureDefaults checks that omitted options and an
// empty literal both keep PKCE on and the secure cookie naming.
func TestClientEmptyLiteralKeepsSecureDefaults(t *testing.T) {
	t.Parallel()

	client, err := New(OIDC("https://issuer.example"), testCipher(t), "client")

	if err != nil {
		t.Fatal(err)
	}

	if !client.pkce() || client.prefix != "__Host-oauth." {
		t.Fatal("omitted options changed secure defaults")
	}

	client, err = New(OIDC("https://issuer.example"), testCipher(t), "client", Options{})

	if err != nil {
		t.Fatal(err)
	}

	if !client.pkce() || client.config.AllowInsecure {
		t.Fatal("empty literal changed secure defaults")
	}
}

// TestClientExplicitPKCEDisableChangesAuthorization checks false survives the
// complete login path rather than merely surviving draft publication.
func TestClientExplicitPKCEDisableChangesAuthorization(t *testing.T) {
	t.Parallel()

	client := newClient(t, OIDC(newTestProvider(t).server.URL), {
		DisablePKCE: true,
	})

	query := login(t, client, cookieJar{})

	if query.Get("code_challenge") != "" || query.Get("code_challenge_method") != "" {
		t.Fatal("explicit false still sent a PKCE challenge")
	}

	if query.Get("nonce") == "" || query.Get("state") == "" {
		t.Fatal("disabling PKCE disabled unrelated login defenses")
	}
}

// TestClientOptionsKeepSettings verifies independent settings and secure defaults
// after the merge.
func TestClientOptionsKeepSettings(t *testing.T) {
	t.Parallel()

	config := mergeOptions([]Options{{
		ClientSecret: "secret",
		RedirectURL:  "https://app.example/callback",
		Scopes: {
			"openid",
		},
		Audiences: {
			"api",
		},
		Name:          "n",
		AllowInsecure: true,
	}})

	if config.Name != "n" || !config.AllowInsecure || config.DisablePKCE ||
		!slices.Equal(config.Scopes, []string{"openid"}) || !slices.Equal(config.Audiences, []string{"api"}) {
		t.Fatalf("config = %#v", config)
	}

	if defaults := mergeOptions(nil); defaults.Name != "" || defaults.DisablePKCE {
		t.Errorf("defaults = %#v", defaults)
	}
}

// TestNewRejectsUnsafeChallengeURL verifies the challenge URL must be a safe
// local redirect target.
func TestNewRejectsUnsafeChallengeURL(t *testing.T) {
	t.Parallel()

	for _, target := range []string{"//evil.example", "https://evil.example/challenge", `/\evil.example`} {
		_, err := New(OIDC("https://issuer.example"), testCipher(t), "cid", {
			ChallengeURL: target,
		})

		if err == nil {
			t.Errorf("New accepted challenge URL %q", target)
		}
	}
}

// TestNewAcceptsLocalChallengeURL verifies a local path is kept and, not being
// a secret, shows in diagnostics.
func TestNewAcceptsLocalChallengeURL(t *testing.T) {
	t.Parallel()

	client, err := New(OIDC("https://issuer.example"), testCipher(t), "cid", {
		ChallengeURL: "/login/challenge",
	})

	if err != nil {
		t.Fatal(err)
	}

	if client.config.ChallengeURL != "/login/challenge" || !strings.Contains(client.config.String(), "/login/challenge") {
		t.Errorf("config = %v", client.config)
	}
}
