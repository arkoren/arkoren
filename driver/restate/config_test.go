package restate

import (
	"testing"
)

// TestHostLaterLayerReplacesEarlier verifies later literals win field by field
// and an unset field keeps the earlier value.
func TestHostLaterLayerReplacesEarlier(t *testing.T) {
	t.Parallel()

	component := New({
		Addr:       "first",
		AuthKey:    "token",
		ClientOnly: true,
	}, {
		Addr: "127.0.0.1:0",
	})

	if component.config.Addr != "127.0.0.1:0" || component.config.AuthKey != "token" || !component.config.ClientOnly {
		t.Fatalf("merged settings = %+v", component.config)
	}
}

// TestHostCopiesIdentityKeys verifies the input slice is detached before the
// host can serve requests.
func TestHostCopiesIdentityKeys(t *testing.T) {
	t.Parallel()

	keys := []string{"publickeyv1_first"}
	host := New({
		IdentityKeys: keys,
	})

	keys[0] = "input changed"

	if host.config.IdentityKeys[0] != "publickeyv1_first" {
		t.Fatal("identity keys were not detached at construction")
	}
}

// TestHostRequiresIdentityKeysByDefault verifies the zero literal never opens an
// unauthenticated endpoint: Start still needs keys or an explicit AllowInsecure.
func TestHostRequiresIdentityKeysByDefault(t *testing.T) {
	t.Parallel()

	host := New()

	if host.config.AllowInsecure || len(host.config.IdentityKeys) != 0 {
		t.Fatalf("default settings weakened endpoint authentication: %+v", host.config)
	}
}

// TestHostNormalizesEmptySettings verifies completed drafts receive the existing
// endpoint defaults without creating a listener or changing security policy.
func TestHostNormalizesEmptySettings(t *testing.T) {
	t.Parallel()

	host := New({
		Addr:       "",
		IngressURL: "",
		AdminURL:   "",
	})

	if host.config.Addr != ":9080" || host.config.AdvertisedURL != "http://localhost:9080" {
		t.Fatal("empty endpoint settings did not use defaults")
	}

	if host.config.IngressURL != "http://localhost:8080" || host.config.AdminURL != "http://localhost:9070" {
		t.Fatal("empty API URLs did not use defaults")
	}

	if host.config.AllowInsecure || host.Addr() != nil {
		t.Fatal("construction changed endpoint security or opened a listener")
	}
}
