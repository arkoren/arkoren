package storage

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// DefaultName is the store name reported in telemetry when [Options.Name] is
// empty.
//
// Example:
//
//	files := storage.New(driver, {
//		Name: storage.DefaultName,
//	})
//	_ = files.Driver()
const DefaultName = "default"

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]). The telemetry service,
// the event bus and the driver stay shared with the caller.
//
// Example:
//
//	files := storage.New(driver, {
//		Name: "uploads",
//	})
//	_ = files.Driver()
type Options struct {
	// Telemetry receives the spans and metrics of every operation. Nil uses
	// [telemetry.Default], resolved each time an operation runs, so calling
	// [telemetry.SetDefault] after [New] still takes effect.
	Telemetry *telemetry.Telemetry

	// Name identifies the store in the arkoren.storage.store telemetry
	// attribute and in mutation events, which tells apart several stores in one
	// process. Choose a short, fixed, non-secret label such as "uploads", not a
	// user ID or object key. Empty reports [DefaultName].
	Name string

	// Events receives [ObjectWritten] and [ObjectDeleted] after successful
	// writes and deletes. Nil, the default, publishes nothing.
	Events *event.Bus
}
