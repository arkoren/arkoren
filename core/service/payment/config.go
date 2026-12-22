package payment

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	client := payment.New(driver, {
//		Events: bus,
//	})
//	_ = client.Driver()
type Options struct {
	// Telemetry selects the shared observability service without recording
	// payloads. Nil follows [telemetry.Default] on every operation, including
	// later changes.
	Telemetry *telemetry.Telemetry

	// Events selects the shared bus for best-effort operation-result
	// notifications. Nil, the default, publishes nothing. Listeners observe
	// API-call results, not settlement or authoritative provider state.
	// Listener errors and panics cannot change the returned result or error.
	Events *event.Bus
}
