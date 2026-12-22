package cache_test

import (
	"errors"
	"testing"

	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

// TestCacheLaterLiteralReplacesName verifies that a later literal replaces the
// fields it sets and keeps the others of an earlier literal.
func TestCacheLaterLiteralReplacesName(t *testing.T) {
	t.Parallel()

	fake := telemetrytest.New()
	store := cache.New(memorycache.New(), {
		Telemetry: fake.Telemetry(t),
		Name:      "first",
	}, {
		Name: "sessions",
	})

	if _, err := store.Get(t.Context(), cache.NewKey[string]("absent")); !errors.Is(err, cache.ErrNotFound) {
		t.Fatal(err)
	}

	fake.AssertSpan(t, "cache get", telemetry.String("arkoren.cache.store", "sessions"))
}

// TestCacheZeroNameReportsDefault verifies that an empty name reports
// cache.DefaultName.
func TestCacheZeroNameReportsDefault(t *testing.T) {
	t.Parallel()

	fake := telemetrytest.New()
	store := cache.New(memorycache.New(), {
		Telemetry: fake.Telemetry(t),
	})

	if _, err := store.Get(t.Context(), cache.NewKey[string]("absent")); !errors.Is(err, cache.ErrNotFound) {
		t.Fatal(err)
	}

	fake.AssertSpan(t, "cache get", telemetry.String("arkoren.cache.store", cache.DefaultName))
}
