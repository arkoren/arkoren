package search

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// DefaultName labels operations when [Options.Name] is empty. It distinguishes
// the ordinary unnamed engine from explicitly named engines.
//
// Example:
//
//	engine := search.New(driver, {
//		Name: search.DefaultName,
//	})
//	_ = engine.Driver()
const DefaultName = "default"

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]), so Indexes is a
// complete list: join lists with slices.Concat before passing them. The
// telemetry service, the event bus and the index implementations stay shared.
//
// Example:
//
//	engine := search.New(driver, {
//		Indexes:   []search.Indexer{Products, Users},
//		Telemetry: app.Telemetry(),
//		Name:      "catalog",
//	})
//	_ = engine.Driver()
type Options struct {
	// Events is the shared bus receiving best-effort in-process Synced,
	// Dropped, and Failed notifications. Nil, the default, disables them.
	// Events do not establish index consistency and are not a durable audit
	// log; query and document operations emit none.
	Events *event.Bus

	// Indexes registers the engine's indexes, created with [NewIndex], in
	// order. The list is copied; nil and empty lists register nothing. Nil
	// entries and duplicate names keep their use-time errors wrapping
	// [ErrInvalidName]. Index implementations are shared, not recursively
	// cloned.
	Indexes []Indexer

	// Telemetry is the shared instrumentation service. Nil follows
	// [telemetry.Default] per operation.
	Telemetry *telemetry.Telemetry

	// Name is the engine's stable telemetry label. Empty reports
	// [DefaultName]; it does not rename indexes.
	Name string
}
