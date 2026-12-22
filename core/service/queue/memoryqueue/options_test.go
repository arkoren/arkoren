package memoryqueue

import (
	"testing"
	"time"
)

// TestOptionsPreserveNegativeRetryDelay keeps the prior runtime retry policy;
// construction must not introduce new normalization or scheduling behavior.
func TestOptionsPreserveNegativeRetryDelay(t *testing.T) {
	t.Parallel()

	driver := New({
		RetryDelay: -time.Second,
	})

	if driver.broker.RetryDelay != -time.Second {
		t.Fatalf("retry delay = %s", driver.broker.RetryDelay)
	}
}

// TestOptionsLaterLiteralWins verifies that the last non-zero field is kept.
func TestOptionsLaterLiteralWins(t *testing.T) {
	t.Parallel()

	driver := New({
		RetryDelay: time.Second,
	}, {
		RetryDelay: time.Minute,
	}, {})

	if driver.broker.RetryDelay != time.Minute {
		t.Fatalf("retry delay = %s", driver.broker.RetryDelay)
	}
}

// TestNewWithoutOptionsUsesDefaults verifies that the literal is optional.
func TestNewWithoutOptionsUsesDefaults(t *testing.T) {
	t.Parallel()

	if driver := New(); driver == nil || driver.broker.RetryDelay != 0 {
		t.Fatalf("driver = %+v", driver)
	}
}
