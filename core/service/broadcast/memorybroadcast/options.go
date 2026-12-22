package memorybroadcast

import "log/slog"

// Options configures [New]. Every field is optional and its zero value is the
// default. Later literals replace the non-zero fields of earlier ones (see
// [options.Merge]).
//
// Example:
//
//	driver := memorybroadcast.New({
//		MaxConcurrentDeliveries: 8,
//	})
type Options struct {
	// MaxConcurrentDeliveries limits simultaneously running delivery handlers.
	// Zero, the default, and any negative value select
	// [DefaultMaxConcurrentDeliveries]; the limit cannot be turned off.
	MaxConcurrentDeliveries int

	// Logger records recovered delivery panics and failures. Nil, the default,
	// uses [slog.Default], resolved at construction.
	Logger *slog.Logger
}
