package bcrypthash

// Options is the cost policy of one [New] construction. Its zero value selects
// [DefaultCost]. When [New] receives several literals, each non-zero field of a
// later one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	hasher := bcrypthash.New({
//		Cost: 12,
//	})
//	_ = hasher.NeedsRehash([]byte("invalid")) // true
type Options struct {
	// Cost is the bcrypt work factor. Zero selects [DefaultCost]. Any other
	// value is clamped to the range [bcrypt.MinCost, bcrypt.MaxCost], so a
	// negative or miscalculated cost yields the minimum, never an error;
	// measure the cost you choose. A later literal cannot reset it to zero.
	Cost int
}
