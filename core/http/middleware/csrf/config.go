package csrf

import (
	"net/http"

	"arkoren.dev/core/event"
	"arkoren.dev/foundation/problem"
)

// Options configures [Middleware]. Every field is optional. When several
// literals are passed, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]). The middleware keeps its own copy of the
// trusted-origin list; the protection engine and event bus stay shared.
//
// Example:
//
//	r := router.New()
//	r.Use(csrf.Middleware({
//		TrustedOrigins: {
//			"https://app.example.com",
//		},
//	}))
type Options struct {
	// TrustedOrigins is the list of trusted origins allowed to make
	// cross-origin requests. They are added to Protection when both are set.
	// The default, none, trusts no cross-origin exception, and an empty list
	// can never add one. A malformed origin panics when the middleware is
	// built.
	TrustedOrigins []string

	// Protection is the engine that checks requests. The default, nil, builds a
	// new [http.CrossOriginProtection]. A provided value is shared and mutated
	// to add TrustedOrigins.
	Protection *http.CrossOriginProtection

	// ErrorResponse is the problem returned for a blocked request. Only the
	// complete zero value, the default, uses [ErrBlocked].
	ErrorResponse problem.Details

	// Events receives [Blocked]. The default, nil, publishes nothing.
	Events *event.Bus
}
