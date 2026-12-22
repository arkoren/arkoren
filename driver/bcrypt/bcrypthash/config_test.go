package bcrypthash

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// TestConstructionLaterLiteralWins verifies a non-zero cost of a later literal
// replaces the earlier one and a zero cost keeps it.
func TestConstructionLaterLiteralWins(t *testing.T) {
	t.Parallel()

	driver := New({
		Cost: 6,
	}, {
		Cost: 7,
	}, {
		Cost: 0,
	})

	if driver.cost != 7 {
		t.Fatalf("cost = %d", driver.cost)
	}
}

// TestConstructionOmissionAndZeroDefaults verifies absent and zero costs
// select the established default.
func TestConstructionOmissionAndZeroDefaults(t *testing.T) {
	t.Parallel()

	var layers []Options

	for _, driver := range []*Driver{New(), New(layers...), New(Options{})} {
		if driver.cost != DefaultCost {
			t.Fatalf("cost = %d", driver.cost)
		}
	}
}

// TestConstructionClampsInvalidCosts verifies costs outside bcrypt's range are
// clamped rather than rejected, and a negative cost never weakens the hash.
func TestConstructionClampsInvalidCosts(t *testing.T) {
	t.Parallel()

	negative := New({
		Cost: -1,
	})
	low := New({
		Cost: 1,
	})
	high := New({
		Cost: 100,
	})

	if negative.cost != DefaultCost {
		t.Fatalf("negative cost = %d, want the default", negative.cost)
	}

	if low.cost != bcrypt.MinCost || high.cost != bcrypt.MaxCost {
		t.Fatal("cost bounds changed")
	}
}
