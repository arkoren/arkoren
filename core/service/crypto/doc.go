// Package crypto defines the authenticated-encryption contract and an Encrypter
// facade for typed values. It uses its primary driver for encryption and tries
// configured previous drivers in order for decryption, allowing gradual rotation.
//
// # Rotation
//
// Two mechanisms signal that stored ciphertext should be re-encrypted. A driver
// built from a key.Ring (the AES and ChaCha20 drivers take one) encrypts with
// the ring's current key and decrypts with the current key or any previous key;
// its Decrypt reports previous when a previous key authenticated the value.
// That is how a key of one cipher is rotated. [Options.Previous] lists whole
// older drivers, for moving between ciphers or parameters; success in one of
// them is also a previous result. DecryptWithRotation and
// DecryptRawWithRotation return the combined signal: when it is true, encrypt
// the plaintext with the Encrypter and persist the replacement.
//
// New takes optional [Options] literals; later literals replace earlier fields,
// and Previous is a complete list. The live drivers remain shared. New
// validates the primary first and all fallbacks afterwards. It does not
// encrypt, decrypt, connect or start a driver during construction.
//
// Optional aggregate metrics count and time complete facade calls, including
// JSON encoding/decoding failures and all key attempts. Decryption records one
// final logical outcome, never primary or intermediate fallback failures.
// A successful previous_key outcome means the caller can rotate the value,
// not that a replacement was persisted. DecryptWithRotation's boolean reports
// which driver authenticated the ciphertext, even if later JSON decoding fails;
// only use or rotate the decoded value after a nil error. A decoding failure
// records an error outcome, never previous_key. Labels contain bounded operation,
// outcome and error classes, never keys, plaintext, ciphertext or native errors.
// No spans or events are created. Nil Options.Telemetry follows telemetry.Default
// per call; telemetry.New(nil) disables reporting without timing or instrument
// construction on calls. The telemetry service remains shared.
// Driver and application JSON codec panics propagate unchanged. A panicking
// call has no completed logical result and records neither count nor duration,
// including when a previous key succeeded before JSON decoding panicked.
//
// Example:
//
//	encrypter, err := crypto.New(current, {
//		Previous: {
//			previous,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = encrypter
package crypto
