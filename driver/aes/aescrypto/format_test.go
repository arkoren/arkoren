package aescrypto_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"testing"

	"arkoren.dev/driver/aes/aescrypto"
)

// storedValue seals plaintext with the standard library using a fixed nonce,
// producing the stored layout (nonce, ciphertext, tag) that every release of
// the driver writes. It is independent of the driver code.
func storedValue(t *testing.T, raw []byte, additionalData []byte, plaintext []byte) []byte {
	t.Helper()

	block, err := aes.NewCipher(raw)

	if err != nil {
		t.Fatal(err)
	}

	gcm, err := cipher.NewGCM(block)

	if err != nil {
		t.Fatal(err)
	}

	nonce := bytes.Repeat([]byte{7}, gcm.NonceSize())

	return gcm.Seal(nonce, nonce, plaintext, additionalData)
}

// TestStoredFormatUnchanged verifies values in the stored layout, with and
// without additional data, decrypt through the driver, and that driver output
// opens with the standard library.
func TestStoredFormatUnchanged(t *testing.T) {
	t.Parallel()

	raw := []byte("12345678901234567890123456789012")
	plain := newDriverFor(t, raw, aescrypto.Options{})
	bound := newDriverFor(t, raw, aescrypto.Options{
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

	block, err := aes.NewCipher(raw)

	if err != nil {
		t.Fatal(err)
	}

	gcm, err := cipher.NewGCM(block)

	if err != nil {
		t.Fatal(err)
	}

	opened, err := gcm.Open(nil, encrypted[:gcm.NonceSize()], encrypted[gcm.NonceSize():], []byte("user-42"))

	if err != nil || string(opened) != "new" {
		t.Fatalf("standard library Open = %q, %v", opened, err)
	}
}

// newDriverFor builds a driver for raw key bytes and stops it with the test.
func newDriverFor(t *testing.T, raw []byte, settings aescrypto.Options) *aescrypto.Driver {
	t.Helper()

	driver, err := newEncryptionDriver(raw, settings)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = driver.Stop(t.Context()) })

	return driver
}
