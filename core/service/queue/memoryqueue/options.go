package memoryqueue

import (
	"log/slog"
	"time"
)

// Options configures [New]. Every field is optional and its zero value is the
// default. Later literals replace the non-zero fields of earlier ones (see
// [options.Merge]).
//
// Example:
//
//	driver := memoryqueue.New({
//		RetryDelay: time.Second,
//	})
type Options struct {
	// RetryDelay is the delay of a retry that requests none of its own. Zero,
	// the default, and negative values enqueue such a retry immediately; a
	// positive value defers it. An explicit nonzero delay requested by the
	// delivery keeps its precedence.
	RetryDelay time.Duration

	// Logger records delivery failures and recovered panics. Nil, the default,
	// uses [slog.Default], resolved at construction.
	Logger *slog.Logger
}
