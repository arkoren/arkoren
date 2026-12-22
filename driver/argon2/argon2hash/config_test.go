package argon2hash

import (
	"testing"

	"github.com/matthewhartstonge/argon2"
)

// TestConstructionLaterLiteralWins verifies each non-zero field of a later
// literal replaces the earlier one while zero fields keep it.
func TestConstructionLaterLiteralWins(t *testing.T) {
	t.Parallel()

	driver := New({
		TimeCost:   2,
		MemoryCost: 32,
	}, {
		TimeCost: 3,
	}, {
		TimeCost: 0,
	})

	if driver.config.TimeCost != 3 || driver.config.MemoryCost != 32 {
		t.Fatalf("config = %#v", driver.config)
	}
}

// TestConstructionAllFieldsApplied verifies every field reaches the native
// configuration unchanged.
func TestConstructionAllFieldsApplied(t *testing.T) {
	t.Parallel()

	driver := New({
		HashLength:  64,
		SaltLength:  24,
		TimeCost:    1,
		MemoryCost:  32,
		Parallelism: 2,
		Mode:        argon2.ModeArgon2i,
		Version:     argon2.Version10,
	})

	want := argon2.Config{
		HashLength:  64,
		SaltLength:  24,
		TimeCost:    1,
		MemoryCost:  32,
		Parallelism: 2,
		Mode:        argon2.ModeArgon2i,
		Version:     argon2.Version10,
	}

	if driver.config != want {
		t.Fatalf("config = %#v, want %#v", driver.config, want)
	}
}

// TestConstructionOmissionAndZeroDefaults verifies absent and zero settings
// keep the native defaults, never a weaker policy.
func TestConstructionOmissionAndZeroDefaults(t *testing.T) {
	t.Parallel()

	var layers []Options
	want := argon2.DefaultConfig()

	for _, driver := range []*Driver{New(), New(layers...), New(Options{})} {
		if driver.config != want {
			t.Fatalf("config = %#v, want %#v", driver.config, want)
		}
	}
}

// TestInvalidModePassedThrough verifies construction does not introduce eager
// native parameter validation or normalize nonzero unsupported parameters.
func TestInvalidModePassedThrough(t *testing.T) {
	t.Parallel()

	driver := New({
		Mode:        argon2.Mode(99),
		MemoryCost:  8,
		Parallelism: 1,
	})

	if driver.config.Mode != argon2.Mode(99) {
		t.Fatal("nonzero unsupported mode was rewritten")
	}
}
