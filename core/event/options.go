package event

import "log/slog"

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	events := event.New({
//		Logger: slog.Default(),
//	})
type Options struct {
	// Logger receives the listener errors and panics that [Bus.Emit]
	// swallows. Nil, the default, uses [slog.Default], resolved when one is
	// logged, so a later [slog.SetDefault] still takes effect. The logger is
	// shared, not copied.
	Logger *slog.Logger
}
