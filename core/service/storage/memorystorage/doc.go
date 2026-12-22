// Package memorystorage provides a concurrent in-memory storage driver. Its Open and
// Stat methods wrap [storage.ErrNotFound] when a key is absent. [Options.ListLimit]
// changes the page size List uses when a request sets no limit.
//
// New takes an Options literal for ListLimit. Nonpositive limits resolve to 100.
// Construction performs no object I/O and starts no background work.
//
// Open returns an independent seekable snapshot; callers close it. Put never
// closes a supplied reader and checks cancellation between reads, but cannot
// interrupt a reader already blocked inside Read. Listing checks cancellation
// while scanning and copying metadata, returns no partial page on cancellation,
// and retains ordinary lexical cursor behavior. Sorting and mutex waits remain
// synchronous; pages across separate calls are not a transactional snapshot.
//
// Example:
//
//	driver := memorystorage.New({
//		ListLimit: 25,
//	})
//	store := storage.New(driver)
//	_ = store.Driver()
package memorystorage
