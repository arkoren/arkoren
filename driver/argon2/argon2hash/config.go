package argon2hash

import "github.com/matthewhartstonge/argon2"

// Options is the hashing policy of one [New] construction. Every field is
// optional and its zero value selects the library default documented on the
// field, so a zero value can never weaken the policy. When [New] receives
// several literals, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]); a field cannot be reset to zero. Nonzero values
// pass through to the native library without added validation.
//
// Example:
//
//	hasher := argon2hash.New({
//		TimeCost:   3,
//		MemoryCost: 64 * 1024,
//	})
//	_ = hasher.NeedsRehash([]byte("invalid")) // true
type Options struct {
	// HashLength is the output length in bytes. Zero uses the library
	// default of 32.
	HashLength uint32

	// SaltLength is the generated salt length in bytes. Zero uses the library
	// default of 16. A salt-length-only policy change makes NeedsRehash report
	// true, without changing how Check verifies old records.
	SaltLength uint32

	// TimeCost is the iteration count. Zero uses the library default of 3.
	TimeCost uint32

	// MemoryCost is the memory usage in kibibytes. Zero uses the library
	// default of 64 MiB.
	MemoryCost uint32

	// Parallelism is the thread count. Zero uses the library default of 4.
	Parallelism uint8

	// Mode is the new-hash variant. Zero selects the native Argon2id default,
	// not Argon2d. Supported variants are [argon2.ModeArgon2id] and
	// [argon2.ModeArgon2i]; other values are not validated during construction.
	// Prefer Argon2id for new passwords. Use Argon2i for compatibility and keep
	// its iteration count at least three to resist time-memory tradeoffs. Check
	// accepts either supported stored variant regardless of this setting.
	Mode argon2.Mode

	// Version is the Argon2 version. Zero uses the native default,
	// [argon2.Version13]. Only Version13 (decimal 19) is implemented by the
	// native computation. Other nonzero values, including Version10 (decimal
	// 16), are retained by New but make Hash fail before computing or returning
	// a mislabeled record.
	Version argon2.Version
}
