package memoryschedule

import "log/slog"

// Options configures [New]. Every field is optional and its zero value is the
// default. Later literals replace the non-zero fields of earlier ones (see
// [options.Merge]).
//
// Example:
//
//	driver := memoryschedule.New({
//		Logger: slog.Default(),
//	})
type Options struct {
	// Logger receives run failures and recovered panics. Nil, the default, uses
	// [slog.Default], resolved at construction. The logger is shared, not
	// cloned.
	Logger *slog.Logger
}
