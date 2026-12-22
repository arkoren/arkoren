package certificate_test

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"arkoren.dev/foundation/certificate"
)

// TestRootSubsecondValidity rejects a lifetime too short for whole-second
// X.509 encoding instead of generating a certificate with no future lifetime.
func TestRootSubsecondValidity(t *testing.T) {
	t.Parallel()

	_, err := certificate.GenerateRoot("Example development", {
		Validity: time.Millisecond,
	})

	if !errors.Is(err, certificate.ErrInvalid) {
		t.Fatalf("subsecond root validity: %v", err)
	}
}

// TestServerSubsecondValidity rejects an unrepresentable leaf lifetime before
// randomness or signing is used.
func TestServerSubsecondValidity(t *testing.T) {
	t.Parallel()

	root, err := certificate.GenerateRoot("Example development")

	if err != nil {
		t.Fatal(err)
	}

	_, err = certificate.GenerateServer(root, []string{"localhost"}, {
		Validity: time.Millisecond,
	})

	if !errors.Is(err, certificate.ErrInvalid) {
		t.Fatalf("subsecond leaf validity: %v", err)
	}
}

// TestRootZeroValidityDefault checks the zero-duration convention rather than
// treating zero as an explicitly expired certificate.
func TestRootZeroValidityDefault(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		root, err := certificate.GenerateRoot("Example development", {
			Validity: 0,
		})

		if err != nil {
			t.Fatal(err)
		}

		if !root.Bundle().Certificates()[0].NotAfter.Equal(time.Now().Add(5 * 365 * 24 * time.Hour)) {
			t.Fatal("zero did not select root default")
		}
	})
}

// TestServerZeroValidityDefault checks the explicit-zero default policy at a deterministic generation time.
func TestServerZeroValidityDefault(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		root, err := certificate.GenerateRoot("Example development")

		if err != nil {
			t.Fatal(err)
		}

		leaf, err := certificate.GenerateServer(root, []string{"localhost"}, {
			Validity: 0,
		})

		if err != nil {
			t.Fatal(err)
		}

		if !leaf.Bundle().Certificates()[0].NotAfter.Equal(time.Now().Add(90 * 24 * time.Hour)) {
			t.Fatal("zero did not select server default")
		}
	})
}

// TestRootLaterLayerWins verifies that the last non-zero Validity of several
// root layers is used, and that a zero layer does not reset it.
func TestRootLaterLayerWins(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		root, err := certificate.GenerateRoot("Example development", {
			Validity: time.Hour,
		}, {
			Validity: 2 * time.Hour,
		}, {})

		if err != nil {
			t.Fatal(err)
		}

		if !root.Bundle().Certificates()[0].NotAfter.Equal(time.Now().Add(2 * time.Hour)) {
			t.Fatal("last layer did not win")
		}
	})
}

// TestServerLaterLayerWins verifies that the last non-zero Validity of several
// server layers is used, and that a zero layer does not reset it.
func TestServerLaterLayerWins(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		root, err := certificate.GenerateRoot("Example development")

		if err != nil {
			t.Fatal(err)
		}

		leaf, err := certificate.GenerateServer(root, []string{"localhost"}, {
			Validity: time.Hour,
		}, {
			Validity: 2 * time.Hour,
		}, {})

		if err != nil {
			t.Fatal(err)
		}

		if !leaf.Bundle().Certificates()[0].NotAfter.Equal(time.Now().Add(2 * time.Hour)) {
			t.Fatal("last layer did not win")
		}
	})
}

// TestNegativeValidityIsInvalid verifies that a negative lifetime is rejected
// for both roots and servers, even when an earlier layer was valid.
func TestNegativeValidityIsInvalid(t *testing.T) {
	t.Parallel()

	_, err := certificate.GenerateRoot("Example development", {
		Validity: time.Hour,
	}, {
		Validity: -time.Hour,
	})

	if !errors.Is(err, certificate.ErrInvalid) {
		t.Fatalf("negative root validity: %v", err)
	}

	root, err := certificate.GenerateRoot("Example development")

	if err != nil {
		t.Fatal(err)
	}

	_, err = certificate.GenerateServer(root, []string{"localhost"}, {
		Validity: -time.Hour,
	})

	if !errors.Is(err, certificate.ErrInvalid) {
		t.Fatalf("negative server validity: %v", err)
	}
}
