package csrf

import (
	"fmt"
	"net/http"
	"reflect"

	"arkoren.dev/core/http/router"
	"arkoren.dev/core/options"
	"arkoren.dev/foundation/problem"
)

// ErrBlocked is the default error returned when a CSRF attack is detected.
// It contains a structured problem response with appropriate HTTP status and details
// that can be safely returned to clients without exposing security implementation details.
//
// Example:
//
//	failure := csrf.ErrBlocked.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrBlocked = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/middleware/csrf:blocked",
	Title:  "Cross-Origin Request Blocked",
	Detail: "The request was rejected because its origin or fetch context did not meet security requirements.",
	Status: http.StatusForbidden,
})

// Middleware returns a middleware that protects against Cross-Site Request
// Forgery attacks using Go's built-in http.CrossOriginProtection. It panics
// when a trusted origin is malformed. Safe methods (GET, HEAD, OPTIONS) are
// never checked, so they must not change state. With [Options.Events] every
// blocked request publishes [Blocked].
// Requests without Sec-Fetch-Site or Origin headers are allowed; this policy is
// not authentication. No trusted cross-origin exceptions are added by default.
//
// Example:
//
//	routes := router.New()
//	routes.Use(csrf.Middleware())
func Middleware(layers ...Options) router.Middleware {
	config := options.Merge(layers)

	protection := config.Protection

	if protection == nil {
		protection = http.NewCrossOriginProtection()
	}

	for _, origin := range config.TrustedOrigins {
		if err := protection.AddTrustedOrigin(origin); err != nil {
			panic(fmt.Sprintf("csrf: %v", err))
		}
	}

	response := config.ErrorResponse

	if reflect.ValueOf(response).IsZero() {
		response = ErrBlocked
	}

	return func(next router.Handler) router.Handler {
		return func(w http.ResponseWriter, r *http.Request) error {
			if err := protection.Check(r); err != nil {
				config.Events.Emit(r.Context(), Blocked, BlockedEvent{
					Method: r.Method,
					Path:   r.URL.Path,
					Origin: r.Header.Get("Origin"),
					Err:    err,
				})

				return response.Derive({
					Cause: err,
				})
			}

			return next(w, r)
		}
	}
}
