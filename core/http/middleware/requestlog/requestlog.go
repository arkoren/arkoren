// Package requestlog logs returned handler errors and observed 5xx responses to
// a [slog.Logger]. Records contain the concrete path and raw error, which can
// contain personal identifiers or secrets; select appropriate access controls,
// retention, and redaction before exporting these logs.
//
// Install logging before recovery so recovered panics are observable errors:
//
//	routes := router.New()
//	routes.Use(requestlog.Middleware(), router.Recover())
//
// Successful hijacks are not failures. Status zero means no final status was
// observed, for example when a handler returns an error after taking ownership
// of the connection. Direct writes to that connection are outside HTTP hooks.
package requestlog

import (
	"log/slog"
	"net/http"

	"arkoren.dev/core/http/router"
	"arkoren.dev/core/options"
)

// Middleware logs requests that return an error or respond with a 5xx
// status. Each record carries the method, path, status, and error. It logs
// with the request context, so the telemetry log handler adds the trace and
// span IDs when the telemetry middleware ran earlier. Without a logger it
// uses [slog.Default].
// A successful hijack is not a failure. A returned error after hijacking is
// logged with status zero when no final HTTP status passed through the writer;
// bytes written directly to the owned connection cannot be observed here.
// Paths and raw errors can contain sensitive values. Use an appropriate logger
// and export policy, and place router.Recover inside this middleware to observe
// handler panics as returned errors.
//
// Example:
//
//	r.Use(requestlog.Middleware({
//		Logger: logger,
//	}))
func Middleware(layers ...Options) router.Middleware {
	config := options.Merge(layers)

	return func(next router.Handler) router.Handler {
		return func(writer http.ResponseWriter, r *http.Request) error {
			observe(r, config.Logger)

			return next(writer, r)
		}
	}
}

// orDefault returns logger, or the default logger when it is nil. It is
// resolved per request so later slog.SetDefault calls take effect.
func orDefault(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		return slog.Default()
	}

	return logger
}
