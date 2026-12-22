package requestlog

import "log/slog"

// Options configures [Middleware]. Every field is optional. When several
// literals are passed, a later non-zero field replaces the earlier one (see
// [options.Merge]).
//
// Example:
//
//	r := router.New()
//	r.Use(requestlog.Middleware({
//		Logger: slog.Default(),
//	}))
type Options struct {
	// Logger receives the failed-request records. The default, nil, is
	// [slog.Default], resolved for every request so later slog.SetDefault
	// calls take effect.
	Logger *slog.Logger
}
