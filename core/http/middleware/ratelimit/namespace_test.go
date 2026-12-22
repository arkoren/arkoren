package ratelimit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
)

// TestCounterNamespaceUsesSeparatorAndRuntimeTTL checks custom namespaces join
// both client and window, while counters and bool markers stay separate types.
func TestCounterNamespaceUsesSeparatorAndRuntimeTTL(t *testing.T) {
	t.Parallel()

	store := cache.New(memorycache.New())
	config := complete([]Options{{
		Namespace: cache.NewNamespace[int64]("tenant.rate", {
			Separator: "/",
			TTL:       time.Second,
		}),
		KeyFunc: func(*http.Request) string {
			return "client:part"
		},
		Limit:  1,
		Events: event.New(),
	}})

	request := httptest.NewRequest(http.MethodGet, "/", nil)

	if _, err := consume(request, store, config, epoch); err != nil {
		t.Fatal(err)
	}

	result, err := consume(request, store, config, epoch)

	if err != nil || !result.denied {
		t.Fatalf("denied = %#v, %v", result, err)
	}

	name := "tenant.rate/client:part/" + strconv.FormatInt(epoch.UnixNano()/time.Minute.Nanoseconds(), 10)
	ctx := context.Background()

	count, err := store.Get(ctx, cache.NewKey[int64](name))

	if err != nil || count != 1 {
		t.Fatalf("counter = %d, %v", count, err)
	}

	marked, err := store.Get(ctx, cache.NewKey[bool](name+"/denied"))

	if err != nil || !marked {
		t.Fatalf("denied marker = %v, %v", marked, err)
	}

	ttl, err := store.TTL(ctx, cache.NewKey[int64](name))

	if err != nil || ttl < time.Minute {
		t.Fatalf("counter TTL = %v, %v", ttl, err)
	}
}

// TestDeniedMarkersHonorDotAndEmptySeparators checks marker suffixes follow
// the same literal joining policy as counters, with runtime retention intact.
func TestDeniedMarkersHonorDotAndEmptySeparators(t *testing.T) {
	t.Parallel()

	for _, separator := range []string{".", ""} {
		store := cache.New(memorycache.New())
		config := complete([]Options{{
			Namespace: cache.NewNamespace[int64]("tenant", {
				Separator:        separator,
				DisableSeparator: separator == "",
				TTL:              time.Second,
			}),
			KeyFunc: func(*http.Request) string {
				return "client"
			},
			Limit:  1,
			Events: event.New(),
		}})

		request := httptest.NewRequest(http.MethodGet, "/", nil)

		if _, err := consume(request, store, config, epoch); err != nil {
			t.Fatal(err)
		}

		if _, err := consume(request, store, config, epoch); err != nil {
			t.Fatal(err)
		}

		name := "tenant" + separator + "client" + separator + "30000000" + separator + "denied"
		marker := cache.NewKey[bool](name)

		marked, err := store.Get(context.Background(), marker)

		if err != nil || !marked {
			t.Fatalf("separator %q: denied marker = %v, %v", separator, marked, err)
		}

		ttl, err := store.TTL(context.Background(), marker)

		if err != nil || ttl < time.Minute {
			t.Fatalf("separator %q: marker TTL = %v, %v", separator, ttl, err)
		}
	}
}

// TestDefaultDeniedMarkerPreservesExactIdentity checks the default colon
// policy still writes the legacy event marker without changing stored names.
func TestDefaultDeniedMarkerPreservesExactIdentity(t *testing.T) {
	t.Parallel()

	store := cache.New(memorycache.New())
	config := complete([]Options{{
		KeyFunc: func(*http.Request) string {
			return "client"
		},
		Limit:  1,
		Events: event.New(),
	}})

	request := httptest.NewRequest(http.MethodGet, "/", nil)

	for range 2 {
		if _, err := consume(request, store, config, epoch); err != nil {
			t.Fatal(err)
		}
	}

	marked, err := store.Get(context.Background(), cache.NewKey[bool]("arkoren:ratelimit:client:30000000:denied"))

	if err != nil || !marked {
		t.Fatalf("legacy denied marker = %v, %v", marked, err)
	}
}

// TestMiddlewareZeroNamespaceKeepsDefault checks a zero namespace, which a
// literal cannot tell from an omitted one, selects the default counters.
func TestMiddlewareZeroNamespaceKeepsDefault(t *testing.T) {
	t.Parallel()

	config := complete([]Options{{
		Namespace: cache.Namespace[int64]{},
	}})

	if config.Namespace.Name() != "arkoren:ratelimit" {
		t.Fatalf("namespace = %q", config.Namespace.Name())
	}

	Middleware(cache.New(memorycache.New()), {
		Namespace: cache.Namespace[int64]{},
	})
}
