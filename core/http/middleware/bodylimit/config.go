package bodylimit

// Options configures [Middleware]. Every field is optional. When several
// literals are passed, a later non-zero field replaces the earlier one (see
// [options.Merge]).
//
// Example:
//
//	r := router.New()
//	r.Use(bodylimit.Middleware({
//		Limit: 1 << 20,
//	}))
type Options struct {
	// Limit is the maximum body size in bytes. Zero, the default, and every
	// negative value select [request.DefaultMaxBodySize]: the limit cannot be
	// turned off, so a miscalculated size never opens a route.
	Limit int64
}
