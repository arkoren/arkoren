package chacha20crypto

// Options configures the authenticated context of one [New] construction.
// Every field is optional and its zero value selects the default documented on
// the field. When [New] receives several literals, each non-zero field of a
// later one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	driver, err := chacha20crypto.New(ring, {
//		AdditionalData: []byte("user-42"),
//	})
//	if err != nil {
//		return err
//	}
//	return driver.Stop(context.Background())
type Options struct {
	// AdditionalData is the additional authenticated data (AAD) bound to every
	// ciphertext. The default, nil or empty, binds no additional data. It is
	// authenticated but not encrypted, so decryption must use the same value as
	// encryption: a driver without AAD cannot decrypt what a driver with AAD
	// protected, and the reverse. New copies the bytes, so changing the slice
	// afterwards never changes a driver. An empty slice counts as unset, so a
	// later literal cannot clear the AAD an earlier one set.
	AdditionalData []byte
}
