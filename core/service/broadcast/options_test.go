package broadcast_test

import (
	"testing"

	"arkoren.dev/core/service/broadcast"
	"arkoren.dev/core/service/broadcast/broadcasttest"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

// TestPublisherOptionsPublishTelemetryAndSystem verifies that the literal's
// telemetry and system reach the producer span.
func TestPublisherOptionsPublishTelemetryAndSystem(t *testing.T) {
	t.Parallel()

	fake := telemetrytest.New()
	driver := broadcasttest.New()
	publisher := broadcast.NewPublisher(driver, {
		Telemetry: fake.Telemetry(t),
		System:    "test-system",
	})

	if err := publisher.Publish(t.Context(), topicString, "test"); err != nil {
		t.Fatal(err)
	}

	fake.AssertSpan(t, "send users.created", telemetry.String("messaging.system", "test-system"))
}

// TestConsumerOptionsPublishTelemetryAndSystem verifies the same for the
// consumer span, independently of the publisher settings.
func TestConsumerOptionsPublishTelemetryAndSystem(t *testing.T) {
	t.Parallel()

	fake := telemetrytest.New()
	driver := broadcasttest.New()
	consumer := broadcast.NewConsumer(driver, {
		Telemetry: fake.Telemetry(t),
		System:    "test-system",
	})

	if err := broadcast.NewPublisher(driver).Publish(t.Context(), topicString, "test"); err != nil {
		t.Fatal(err)
	}

	if err := driver.Drain(t.Context(), consumer); err != nil {
		t.Fatal(err)
	}

	fake.AssertSpan(t, "process users.created", telemetry.String("messaging.system", "test-system"))
}

// TestOptionsLaterLiteralWins verifies that a later literal replaces the
// non-zero fields of an earlier one and leaves the others.
func TestOptionsLaterLiteralWins(t *testing.T) {
	t.Parallel()

	fake := telemetrytest.New()
	driver := broadcasttest.New()
	publisher := broadcast.NewPublisher(driver, {
		Telemetry: fake.Telemetry(t),
		System:    "first",
	}, {
		System: "second",
	})

	if err := publisher.Publish(t.Context(), topicString, "test"); err != nil {
		t.Fatal(err)
	}

	fake.AssertSpan(t, "send users.created", telemetry.String("messaging.system", "second"))
}
