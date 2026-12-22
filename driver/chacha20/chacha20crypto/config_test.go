package chacha20crypto

import (
	"bytes"
	"context"
	"testing"

	"arkoren.dev/foundation/key"
)

// encryptionFixture creates a deterministic one-key ring for construction checks.
func encryptionFixture(t *testing.T) key.Ring[key.Shared] {
	t.Helper()

	material, err := key.NewShared(make([]byte, 32))

	if err != nil {
		t.Fatal(err)
	}

	ring, err := key.NewRing(material)

	if err != nil {
		t.Fatal(err)
	}

	return ring
}

// TestOptionsLaterLiteralReplacesAdditionalData verifies the last non-empty
// literal wins and that an empty one neither replaces nor clears it.
func TestOptionsLaterLiteralReplacesAdditionalData(t *testing.T) {
	t.Parallel()

	driver, err := New(encryptionFixture(t), {
		AdditionalData: []byte("first"),
	}, {
		AdditionalData: []byte("second"),
	}, {
		AdditionalData: []byte{},
	})

	if err != nil {
		t.Fatal(err)
	}

	if string(driver.additionalData) != "second" {
		t.Fatalf("AAD = %q", driver.additionalData)
	}
}

// TestOptionsAdditionalDataDetached verifies the driver owns its AAD copy.
func TestOptionsAdditionalDataDetached(t *testing.T) {
	t.Parallel()

	data := []byte("context")
	driver, err := New(encryptionFixture(t), {
		AdditionalData: data,
	})

	if err != nil {
		t.Fatal(err)
	}

	data[0] = 'X'

	if string(driver.additionalData) != "context" {
		t.Fatal("AAD aliased caller data")
	}
}

// TestConstructionOmissionDefaults verifies zero literals preserve the key and
// default to empty AAD.
func TestConstructionOmissionDefaults(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]Options{nil, {}} {
		driver, err := New(encryptionFixture(t), layers...)

		if err != nil {
			t.Fatal(err)
		}

		if len(driver.additionalData) != 0 {
			t.Fatal("default AAD was not empty")
		}
	}
}

// TestConstructionValidatesKey verifies a zero ring is rejected.
func TestConstructionValidatesKey(t *testing.T) {
	t.Parallel()

	if _, err := New(key.Ring[key.Shared]{}, {
		AdditionalData: []byte("context"),
	}); err == nil {
		t.Fatal("zero ring accepted")
	}
}

// TestConstructionKeyOwnershipAndZeroing verifies input keys are copied before
// retention and Stop clears only the driver's owned material.
func TestConstructionKeyOwnershipAndZeroing(t *testing.T) {
	t.Parallel()

	raw := bytes.Repeat([]byte{42}, 32)
	material, err := key.NewShared(raw)

	if err != nil {
		t.Fatal(err)
	}

	ring, err := key.NewRing(material)

	if err != nil {
		t.Fatal(err)
	}

	driver, err := New(ring)

	if err != nil {
		t.Fatal(err)
	}

	raw[0] = 1

	if driver.keys[0][0] != 42 {
		t.Fatal("driver retained caller key")
	}

	if err := driver.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(driver.keys[0], make([]byte, 32)) || raw[0] != 1 {
		t.Fatal("Stop did not exclusively clear the owned key")
	}
}
