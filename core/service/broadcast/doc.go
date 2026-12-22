// Package broadcast defines transport-neutral contracts for cross-process
// messages. Broadcast names use dot-separated tokens with portable wildcards
// for consumer registrations.
//
// [Message.Metadata] travels beside each payload; when telemetry is enabled
// [Publisher.Publish] injects the trace context into it and [Consumer]
// continues that trace in a consumer span per message. See [PublisherOptions]
// and [ConsumerOptions] for construction settings.
//
// # Events
//
// With [ConsumerOptions.Events], a [Consumer] publishes [ListenerFailed]
// ("broadcast.listener.failed") with the message ID, the message name, and the
// error for each listener that fails a delivery. Payloads never carry the
// message payload or metadata. Publishers and successful deliveries publish
// nothing.
//
// NewPublisher takes [PublisherOptions] literals (Telemetry and System);
// NewConsumer takes [ConsumerOptions] literals, which additionally have Events.
// Later literals replace the non-zero fields of earlier ones. Construction
// detaches settings, not drivers or services.
//
// Example:
//
//	publisher := broadcast.NewPublisher(driver, {
//		Telemetry: app.Telemetry(),
//	})
//	_ = publisher.Driver()
package broadcast
