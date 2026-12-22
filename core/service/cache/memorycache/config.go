package memorycache

import (
	"cmp"
	"time"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/cache/memorycache/internal/storage"
)

// DefaultCleanup is the sweep interval used when [Options.Cleanup] is zero.
const DefaultCleanup = time.Minute

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	driver := memorycache.New({
//		Cleanup: -1,
//	})
type Options struct {
	// Cleanup is the minimum interval between sweeps that remove expired
	// entries nobody reads again. Writes ([Driver.Put], [Driver.Add],
	// [Driver.Increment], [Driver.Decrement], [Driver.IncrementWithTTL],
	// [Driver.TryLock])
	// sweep inline when the last sweep is older than Cleanup, and the
	// janitor started by [Driver.Start] sweeps on the same interval. Zero
	// uses [DefaultCleanup]; negative disables all sweeping, so expired
	// entries are then removed only when their key is accessed.
	Cleanup time.Duration
}

// New creates a Driver with the merged options. It starts no goroutines;
// unless Cleanup is negative, [Driver.Start] launches a janitor that
// [Driver.Stop] ends, and writes sweep expired entries inline either way.
// Expired entries are never returned, whether or not a sweep ran.
//
// Example:
//
//	driver := memorycache.New({
//		Cleanup: -1,
//	})
//	store := cache.New(driver)
//	_ = store.Driver()
func New(layers ...Options) *Driver {
	settings := options.Merge(layers)

	return &Driver{store: storage.NewStore(cmp.Or(settings.Cleanup, DefaultCleanup))}
}
