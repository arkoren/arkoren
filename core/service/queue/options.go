package queue

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// ConsumerOptions configures [NewConsumer]. Every field is optional and its zero
// value is the default. When [NewConsumer] receives several literals, each
// non-zero field of a later one replaces the earlier value, and a list is
// replaced whole (see [options.Merge]). A field cannot be reset to zero by a
// later literal. Construction copies Queues, so editing the caller's slice
// afterwards changes nothing; the telemetry service and the event bus stay
// shared.
//
// Example:
//
//	consumer := queue.NewConsumer(driver, {
//		Queues:              {"emails"},
//		UnknownNameAttempts: 20,
//	})
type ConsumerOptions struct {
	// Telemetry receives the spans and metrics of every delivery. Nil uses
	// [telemetry.Default], resolved each time a delivery is processed, so a
	// later [telemetry.SetDefault] still takes effect.
	Telemetry *telemetry.Telemetry

	// System is the messaging.system attribute. Empty derives it from the
	// driver and falls back to "_OTHER" when the driver reports none.
	System string

	// Queues restricts consumption to the named queues. Empty, the default,
	// consumes every queue that has a handled job. [Consumer.Run] skips queues
	// without handled jobs even when they are named here. An empty list in a
	// later literal does not clear an earlier one.
	Queues []string

	// UnknownNameAttempts caps how often a delivery of an unregistered job name
	// is retried (with a 30-second delay) before it fails. Zero, the default,
	// allows ten attempts; a negative value retries indefinitely. The cap takes
	// effect only when the driver reports [Message.Attempts].
	UnknownNameAttempts int

	// Events receives the job outcomes (see [JobFailed] and its siblings). Nil,
	// the default, publishes nothing. Listeners never change the settlement.
	Events *event.Bus
}

// DispatcherOptions configures [NewDispatcher]. Every field is optional and its
// zero value is the default. Later literals replace the non-zero fields of
// earlier ones (see [options.Merge]). Dispatchers have none of the
// consumer-only settings of [ConsumerOptions].
//
// Example:
//
//	dispatcher := queue.NewDispatcher(driver, {
//		System: "custom",
//	})
type DispatcherOptions struct {
	// Telemetry receives the spans and metrics of every dispatch. Nil uses
	// [telemetry.Default], resolved at each dispatch.
	Telemetry *telemetry.Telemetry

	// System is the messaging.system attribute. Empty derives it from the
	// driver and falls back to "_OTHER" for drivers without a system.
	System string
}
