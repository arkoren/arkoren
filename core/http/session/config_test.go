package session

import (
	"encoding/json/jsontext"
	"reflect"
	"testing"
	"time"

	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
)

// requireConstructionPanic fails unless building the middleware from layers
// panics.
func requireConstructionPanic(t *testing.T, layers ...Options) {
	t.Helper()

	defer func() {
		if recover() == nil {
			t.Error("invalid options were not rejected")
		}
	}()
	Middleware(cache.New(memorycache.New()), layers...)
}

// TestMiddlewareAcceptsNoLiterals checks omitted and empty layer lists build
// the default middleware.
func TestMiddlewareAcceptsNoLiterals(t *testing.T) {
	t.Parallel()

	var omitted []Options
	Middleware(cache.New(memorycache.New()), omitted...)
	Middleware(cache.New(memorycache.New()), []Options{}...)
	Middleware(cache.New(memorycache.New()), {})
}

// TestTombstoneTTLWithoutMaxLifetime checks tombstone retention against idle
// and maximum lifetime settings so retiring an ID remains effective under
// either policy.
func TestTombstoneTTLWithoutMaxLifetime(t *testing.T) {
	t.Parallel()

	config := complete([]Options{{
		MaxLifetime: -1,
	}, {
		TTL: time.Hour,
	}})

	if got := tombstoneTTL(config); got != time.Hour {
		t.Fatalf("tombstoneTTL = %s, want 1h", got)
	}

	config = complete([]Options{{
		MaxLifetime: 3 * time.Hour,
	}})

	if got := tombstoneTTL(config); got != 3*time.Hour {
		t.Fatalf("tombstoneTTL = %s, want 3h", got)
	}
}

// TestCompleteFillsSecureDefaults verifies every zero field of the literal
// selects its secure default, including the host-prefixed cookie name.
func TestCompleteFillsSecureDefaults(t *testing.T) {
	t.Parallel()

	config := complete(nil)

	want := Options{
		Name:               HostPrefix + DefaultCookie,
		Namespace:          cache.NewNamespace[jsontext.Value]("arkoren:session"),
		Path:               "/",
		SameSite:           "lax",
		TTL:                DefaultTTL,
		MaxLifetime:        DefaultMaxLifetime,
		ExpirationDelta:    DefaultExpirationDelta,
		PersistenceTimeout: 5 * time.Second,
	}

	if !reflect.DeepEqual(config, want) {
		t.Fatalf("config = %#v, want %#v", config, want)
	}

	if config.AllowInsecure || config.Partitioned || config.Domain != "" {
		t.Fatal("insecure or domain-wide default")
	}
}

// TestCompleteDefaultNameFollowsCookieAttributes verifies the host prefix is
// dropped, never forced, when insecure cookies, a domain or a path rule it out.
func TestCompleteDefaultNameFollowsCookieAttributes(t *testing.T) {
	t.Parallel()

	for _, layer := range []Options{
		{
			AllowInsecure: true,
		},
		{
			Domain: "example.com",
		},
		{
			Path: "/app",
		},
	} {
		if got := complete([]Options{layer}).Name; got != DefaultCookie {
			t.Fatalf("name for %#v = %q", layer, got)
		}
	}
}

// TestCompleteAppliesEverySetting verifies each setting and that later
// literals replace earlier ones field by field.
func TestCompleteAppliesEverySetting(t *testing.T) {
	t.Parallel()

	called := false
	handle := NewHandle()
	config := complete([]Options{{
		Name:      "first",
		Namespace: cache.NewNamespace[jsontext.Value]("first"),
		Path:      "/ignored",
	}, {
		Name:            "n",
		Namespace:       cache.NewNamespace[jsontext.Value]("p"),
		Path:            "/app",
		Domain:          "example.com",
		AllowInsecure:   true,
		SameSite:        "strict",
		Partitioned:     true,
		TTL:             time.Minute,
		MaxLifetime:     time.Hour,
		ExpirationDelta: time.Second,
		Handle:          handle,
		ErrorHandler: func(error) {
			called = true
		},
		PersistenceTimeout: 2 * time.Second,
	}, {}})
	config.ErrorHandler(nil)

	config.ErrorHandler = nil
	want := Options{
		Name:               "n",
		Namespace:          cache.NewNamespace[jsontext.Value]("p"),
		Path:               "/app",
		Domain:             "example.com",
		AllowInsecure:      true,
		SameSite:           "strict",
		Partitioned:        true,
		TTL:                time.Minute,
		MaxLifetime:        time.Hour,
		ExpirationDelta:    time.Second,
		Handle:             handle,
		PersistenceTimeout: 2 * time.Second,
	}

	if !called || !reflect.DeepEqual(config, want) {
		t.Fatalf("config = %#v", config)
	}
}

// TestCompleteDisablesOnlyWithMinusOne verifies only exactly -1 turns the
// absolute lifetime and the renewal window off; zero and other negative values
// keep the defaults, so the cap is never lost to a stray negative value.
func TestCompleteDisablesOnlyWithMinusOne(t *testing.T) {
	t.Parallel()

	off := complete([]Options{{
		MaxLifetime:     -1,
		ExpirationDelta: -1,
	}})

	if off.MaxLifetime != -1 || off.ExpirationDelta != -1 {
		t.Fatalf("disabled = %v, %v", off.MaxLifetime, off.ExpirationDelta)
	}

	for _, value := range []time.Duration{0, -2, -time.Hour, -1 << 63} {
		kept := complete([]Options{{
			MaxLifetime:     value,
			ExpirationDelta: value,
		}})

		if kept.MaxLifetime != DefaultMaxLifetime || kept.ExpirationDelta != DefaultExpirationDelta {
			t.Fatalf("%v: kept = %v, %v", value, kept.MaxLifetime, kept.ExpirationDelta)
		}
	}
}

// TestMiddlewareRejectsInvalidOptions verifies the options that stay
// construction errors, each judged on the merged value.
func TestMiddlewareRejectsInvalidOptions(t *testing.T) {
	t.Parallel()

	requireConstructionPanic(t, {
		TTL: -time.Second,
	})
	requireConstructionPanic(t, {
		PersistenceTimeout: -time.Second,
	})
	requireConstructionPanic(t, {
		SameSite: "sideways",
	})
	requireConstructionPanic(t, {
		Namespace: cache.NewNamespace[jsontext.Value](""),
	})
	requireConstructionPanic(t, {
		Name:          HostPrefix + "x",
		AllowInsecure: true,
	})
	requireConstructionPanic(t, {
		Name:   HostPrefix + "x",
		Domain: "example.com",
	})
	requireConstructionPanic(t, {
		Name: SecurePrefix + "x",
	}, {
		AllowInsecure: true,
	})
}

// TestMiddlewareLaterLiteralRepairsEarlierInvalidOptions verifies validation
// runs once on the merged value.
func TestMiddlewareLaterLiteralRepairsEarlierInvalidOptions(t *testing.T) {
	t.Parallel()

	Middleware(cache.New(memorycache.New()), {
		TTL:      -time.Second,
		SameSite: "sideways",
	}, {
		TTL:      time.Hour,
		SameSite: "strict",
	})
}

// TestMiddlewareZeroNamespaceKeepsDefault checks an explicit zero namespace,
// which a literal cannot tell from an omitted one, selects the default.
func TestMiddlewareZeroNamespaceKeepsDefault(t *testing.T) {
	t.Parallel()

	config := complete([]Options{{
		Namespace: cache.Namespace[jsontext.Value]{},
	}})

	if config.Namespace.Name() != "arkoren:session" {
		t.Fatalf("namespace = %q", config.Namespace.Name())
	}
}
