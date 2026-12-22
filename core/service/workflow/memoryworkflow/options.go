package memoryworkflow

import "log/slog"

// Options configures [New]. A later literal replaces the non-zero fields of an
// earlier one (see [options.Merge]).
//
// Example:
//
//	driver := memoryworkflow.New(registry, {
//		Logger: slog.Default(),
//	})
type Options struct {
	// Logger receives run and handler diagnostics. The logger is shared, not
	// cloned. Nil, the default, selects [slog.Default] at construction.
	Logger *slog.Logger
}
