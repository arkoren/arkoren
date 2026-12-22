package memorybroadcast

import "testing"

// TestOptionsZeroLimitUsesDefault preserves the existing nonpositive
// concurrency default without starting workers during construction.
func TestOptionsZeroLimitUsesDefault(t *testing.T) {
	t.Parallel()

	if driver := New(); cap(driver.limit) != DefaultMaxConcurrentDeliveries {
		t.Fatalf("delivery limit = %d", cap(driver.limit))
	}
}

// TestOptionsNegativeLimitUsesDefault preserves the same default for negative
// limits, rather than disabling or unbounding delivery concurrency.
func TestOptionsNegativeLimitUsesDefault(t *testing.T) {
	t.Parallel()

	driver := New({
		MaxConcurrentDeliveries: -1,
	})

	if cap(driver.limit) != DefaultMaxConcurrentDeliveries {
		t.Fatalf("delivery limit = %d", cap(driver.limit))
	}
}

// TestOptionsLaterLiteralWins verifies that a later literal replaces the limit
// and an empty one keeps it.
func TestOptionsLaterLiteralWins(t *testing.T) {
	t.Parallel()

	driver := New({
		MaxConcurrentDeliveries: 1,
	}, {
		MaxConcurrentDeliveries: 7,
	}, {})

	if cap(driver.limit) != 7 {
		t.Fatalf("delivery limit = %d", cap(driver.limit))
	}
}
