package chacha20crypto_test

import (
	"bytes"
	"testing"

	"golang.org/x/crypto/chacha20poly1305"

	"arkoren.dev/driver/chacha20/chacha20crypto"
)

// storedValue seals plaintext with x/crypto using a fixed nonce,
// producing the stored layout (nonce, ciphertext, tag) that every release of
// the driver writes. It is independent of the driver code.
func storedValue(t *testing.T, raw []byte, additionalData []byte, plaintext []byte) []byte {
	t.Helper()

	aead, err := chacha20poly1305.New(raw)

	if err != nil {
		t.Fatal(err)
	}

	nonce := bytes.Repeat([]byte{7}, aead.NonceSize())

	return aead.Seal(nonce, nonce, plaintext, additionalData)
}

// TestStoredFormatUnchanged verifies values in the stored layout, with and
// without additional data, decrypt through the driver, and that driver output
// opens with x/crypto.
func TestStoredFormatUnchanged(t *testing.T) {
	t.Parallel()

	raw := []byte("12345678901234567890123456789012")
	plain := newDriverFor(t, raw, chacha20crypto.Options{})
	bound := newDriverFor(t, raw, chacha20crypto.Options{
		AdditionalData: []byte("user-42"),
	})

	stored := storedValue(t, raw, nil, []byte("old"))
	got, _, err := plain.Decrypt(stored)

	if err != nil || string(got) != "old" {
		t.Fatalf("Decrypt(stored) = %q, %v", got, err)
	}

	stored = storedValue(t, raw, []byte("user-42"), []byte("old-bound"))
	got, _, err = bound.Decrypt(stored)

	if err != nil || string(got) != "old-bound" {
		t.Fatalf("Decrypt(stored bound) = %q, %v", got, err)
	}

	if _, _, err := plain.Decrypt(stored); err == nil {
		t.Fatal("driver without AAD decrypted a value bound to AAD")
	}

	encrypted, err := bound.Encrypt([]byte("new"))

	if err != nil {
		t.Fatal(err)
	}

	aead, err := chacha20poly1305.New(raw)

	if err != nil {
		t.Fatal(err)
	}

	opened, err := aead.Open(nil, encrypted[:aead.NonceSize()], encrypted[aead.NonceSize():], []byte("user-42"))

	if err != nil || string(opened) != "new" {
		t.Fatalf("x/crypto Open = %q, %v", opened, err)
	}
}

// newDriverFor builds a driver for raw key bytes and stops it with the test.
func newDriverFor(t *testing.T, raw []byte, settings chacha20crypto.Options) *chacha20crypto.Driver {
	t.Helper()

	driver, err := newEncryptionDriver(raw, settings)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = driver.Stop(t.Context()) })

	return driver
}
