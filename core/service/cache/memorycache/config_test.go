package memorycache

import (
	"testing"
	"time"
)

// TestZeroCleanupUsesDefault verifies that a zero Cleanup means one minute.
func TestZeroCleanupUsesDefault(t *testing.T) {
	t.Parallel()

	if got := New().store.Cleanup; got != time.Minute {
		t.Fatalf("cleanup = %s, want 1m", got)
	}
}

// TestNegativeCleanupIsKept verifies that a negative Cleanup is kept
// and that no janitor starts at construction.
func TestNegativeCleanupIsKept(t *testing.T) {
	t.Parallel()

	driver := New({
		Cleanup: -1,
	})

	if driver.store.Cleanup != -1 || driver.store.Cancel != nil {
		t.Fatal("negative cleanup was not kept or a janitor started")
	}
}

// TestLaterCleanupReplacesEarlier verifies that the last non-zero literal wins.
func TestLaterCleanupReplacesEarlier(t *testing.T) {
	t.Parallel()

	driver := New({
		Cleanup: time.Second,
	}, {
		Cleanup: time.Hour,
	}, {})

	if driver.store.Cleanup != time.Hour {
		t.Fatalf("cleanup = %s, want 1h", driver.store.Cleanup)
	}
}
