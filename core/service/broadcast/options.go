package broadcast

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// PublisherOptions configures [NewPublisher]. Every field is optional and its
// zero value is the default. When [NewPublisher] receives several literals, each
// non-zero field of a later one replaces the earlier value (see
// [options.Merge]). Publishers have no Events field: only a [Consumer]
// reports listener failures.
//
// Example:
//
//	publisher := broadcast.NewPublisher(driver, {
//		System: "custom",
//	})
type PublisherOptions struct {
	// Telemetry receives the spans and metrics of every publish. Nil uses
	// [telemetry.Default], resolved each time a message is published, so a
	// later [telemetry.SetDefault] still takes effect.
	Telemetry *telemetry.Telemetry

	// System is the messaging.system telemetry attribute. Empty asks the
	// driver: a driver, or a driver it wraps, that has a
	// MessagingSystem() string method names its system, such as "redis".
	// Otherwise the attribute is "_OTHER".
	System string
}

// ConsumerOptions configures [NewConsumer]. Every field is optional and its
// zero value is the default. Later literals replace the non-zero fields of
// earlier ones (see [options.Merge]).
//
// Example:
//
//	consumer := broadcast.NewConsumer(driver, {
//		Events: app.Events(),
//	})
type ConsumerOptions struct {
	// Telemetry receives the spans and metrics of every delivery. Nil uses
	// [telemetry.Default], resolved each time a message is processed.
	Telemetry *telemetry.Telemetry

	// System is the messaging.system telemetry attribute. Empty asks the
	// driver, as for [PublisherOptions.System].
	System string

	// Events receives [ListenerFailed] after a listener of the consumer fails.
	// Nil, the default, publishes nothing. Listeners of the bus never change the
	// delivery result.
	Events *event.Bus
}
