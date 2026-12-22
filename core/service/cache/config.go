package cache

import (
	"arkoren.dev/core/service/telemetry"
)

// DefaultName is the store name reported in telemetry when [Options.Name] is
// empty.
//
// Example:
//
//	store := cache.New(driver, {
//		Name: cache.DefaultName,
//	})
const DefaultName = "default"

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	store := cache.New(driver, {
//		Name: "sessions",
//	})
type Options struct {
	// Telemetry receives the spans and metrics of every operation. Nil uses
	// [telemetry.Default], resolved each time an operation runs, so calling
	// [telemetry.SetDefault] after [New] still takes effect.
	Telemetry *telemetry.Telemetry

	// Name identifies the store in the arkoren.cache.store telemetry
	// attribute, which tells apart several caches in one process. Choose a
	// short, fixed value such as "sessions". Empty reports [DefaultName].
	Name string
}
