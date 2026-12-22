package link

import (
	"errors"
	"testing"

	"arkoren.dev/foundation/key"
)

// TestSignerCopiesIgnoredQueryNames checks that the signer keeps its own copy of
// the query names, so a caller editing its slice later changes nothing.
func TestSignerCopiesIgnoredQueryNames(t *testing.T) {
	t.Parallel()

	names := []string{"utm_source"}
	signer, err := New(signingFixture(t), Options{
		IgnoreQuery: names,
	})

	if err != nil {
		t.Fatal(err)
	}

	names[0] = "changed"

	if signer.ignoredQuery[0] != "utm_source" {
		t.Fatal("signer aliases the caller's slice")
	}
}

// TestSignerValidationFollowsMerge preserves invalid-secret validation timing
// while letting a later literal replace an invalid optional setting.
func TestSignerValidationFollowsMerge(t *testing.T) {
	t.Parallel()

	_, err := New(key.Ring[key.Shared]{}, Options{
		Origin: "invalid",
	}, Options{
		Origin: "https://app.example.com",
	})

	if !errors.Is(err, ErrInvalidSecret) {
		t.Fatalf("err = %v, want ErrInvalidSecret", err)
	}

	if _, err := New(signingFixture(t), Options{
		Origin: "invalid",
	}, Options{
		Origin: "https://app.example.com",
	}); err != nil {
		t.Fatalf("later origin did not replace the invalid one: %v", err)
	}
}

// signingFixture creates validated material for construction-only scenarios.
func signingFixture(t *testing.T) key.Ring[key.Shared] {
	t.Helper()

	material, err := key.NewShared([]byte("current secret current secret 32"))

	if err != nil {
		t.Fatal(err)
	}

	ring, err := key.NewRing(material)

	if err != nil {
		t.Fatal(err)
	}

	return ring
}
