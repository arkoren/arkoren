package client

import (
	"log/slog"
	"net/http"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// Options configures [Transport] and [NewTransport]. Every field is optional
// and its zero value selects the default named on the field. When several
// literals are passed, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]); a field cannot be reset to zero by a later
// literal. The published transport keeps its own copy of the values; the
// telemetry service, logger, event bus and function captures stay shared.
//
// Example:
//
//	outgoing := &http.Client{
//		Transport: client.Transport(nil, {
//			Attempts:       5,
//			AttemptTimeout: 10 * time.Second,
//		}),
//	}
type Options struct {
	// Attempts is the total number of attempts, including the first. The
	// default, zero, is 3. Exactly -1 disables retries, so every request is
	// attempted once. Any other negative value keeps the default of 3.
	Attempts int

	// Backoff returns the delay before attempt number attempt, which is at
	// least 2 (the first retry). The default, nil, is [Backoff] with an
	// initial delay of 100ms, factor 2, and maximum of 10s. A negative result
	// counts as zero.
	Backoff func(attempt int) time.Duration

	// AttemptTimeout bounds each attempt, from sending the request to reading
	// the response body. Zero, the default, and negative values set no
	// per-attempt bound; the total time is still bounded by the request
	// context. Upgrades retain this context and its deadline until Body.Close;
	// native I/O determines how it honors them.
	AttemptTimeout time.Duration

	// RetryIf reports whether the outcome of an attempt should be retried:
	// exactly one of the response and the error is non-nil. It never overrides
	// the method and body rules of [Transport], and is not called once the
	// request context is done. The default, nil, retries transport errors and
	// the status codes 408, 429, 502, 503, and 504.
	RetryIf func(*http.Response, error) bool

	// Telemetry instruments each attempt as its own client span. The default,
	// nil, follows [telemetry.Default], resolved per request.
	Telemetry *telemetry.Telemetry

	// Propagate decides, per outgoing request, whether trace context is
	// injected; see [telemetry.TransportOptions.Propagation]. The default, nil,
	// injects only to internal destinations ([telemetry.PropagateInternal]).
	Propagate func(*http.Request) bool

	// Logger receives one Debug record per retry. The default, nil, is
	// [slog.Default].
	Logger *slog.Logger

	// Events receives [RequestFailed]. The default, nil, publishes nothing.
	Events *event.Bus
}
