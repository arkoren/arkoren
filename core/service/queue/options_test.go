package queue_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"arkoren.dev/core/service/queue"
	"arkoren.dev/core/service/queue/queuetest"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

// TestComponentsPublishTelemetryAndSystem checks that both components report
// the configured telemetry service and messaging system.
func TestComponentsPublishTelemetryAndSystem(t *testing.T) {
	t.Parallel()

	fake := telemetrytest.New()
	service := fake.Telemetry(t)
	driver := queuetest.New()
	dispatcher := queue.NewDispatcher(driver, {
		Telemetry: service,
		System:    "custom",
	})
	consumer := queue.NewConsumer(driver, {
		Telemetry: service,
		System:    "custom",
	})

	if err := consumer.Handle(emailJob, failWith(nil)); err != nil {
		t.Fatal(err)
	}

	if err := dispatcher.Dispatch(t.Context(), emailJob, email{}); err != nil {
		t.Fatal(err)
	}

	if err := driver.Drain(t.Context(), consumer); err != nil {
		t.Fatal(err)
	}

	fake.AssertSpan(t, "send emails", telemetry.String("messaging.system", "custom"))
	fake.AssertSpan(t, "process emails", telemetry.String("messaging.system", "custom"))
}

// TestConsumerQueuesSnapshotsInput checks that editing the caller's slice after
// construction cannot change the published restriction.
func TestConsumerQueuesSnapshotsInput(t *testing.T) {
	t.Parallel()

	queues := []string{"emails"}
	driver := &recordingDriver{
		failQueue: "emails",
	}
	consumer := queue.NewConsumer(driver, {
		Queues: queues,
	})
	queues[0] = "changed"

	checkConsumerQueue(t, consumer, driver)
}

// TestConsumerQueuesReturnsCopy checks that the accessor cannot edit the
// published restriction.
func TestConsumerQueuesReturnsCopy(t *testing.T) {
	t.Parallel()

	consumer := queue.NewConsumer(&recordingDriver{}, {
		Queues: {
			"emails",
		},
	})
	consumer.Queues()[0] = "changed"

	if got := consumer.Queues(); !slices.Equal(got, []string{"emails"}) {
		t.Fatalf("Queues = %v", got)
	}
}

// TestConsumersReusePolicyIndependently checks a shared literal refined by a
// later one on only one consumer.
func TestConsumersReusePolicyIndependently(t *testing.T) {
	t.Parallel()

	policy := queue.ConsumerOptions{
		Queues: {
			"emails",
		},
	}
	queue.NewConsumer(&recordingDriver{}, policy, {
		Queues: {
			"changed",
		},
	})

	driver := &recordingDriver{
		failQueue: "emails",
	}
	consumer := queue.NewConsumer(driver, policy)

	checkConsumerQueue(t, consumer, driver)
}

// TestConsumerEmptyQueuesKeepsRestriction checks that an empty list in a later
// literal is unset: it neither replaces nor clears the earlier restriction.
func TestConsumerEmptyQueuesKeepsRestriction(t *testing.T) {
	t.Parallel()

	driver := &recordingDriver{
		failQueue: "emails",
	}
	consumer := queue.NewConsumer(driver, {
		Queues: {
			"emails",
		},
	}, {
		Queues: []string{},
	})

	checkConsumerQueue(t, consumer, driver)
}

// TestConsumerUnknownNameAttemptsDefault checks that the zero value keeps the
// ten-attempt cap with its 30-second retry delay.
func TestConsumerUnknownNameAttemptsDefault(t *testing.T) {
	t.Parallel()

	delivery := &jobDelivery{
		message: queue.Message{
			Name:     "unknown",
			Attempts: 1,
		},
	}
	consumer := queue.NewConsumer(jobConsumerDriver{
		delivery: delivery,
	})

	if err := consumer.Handle(emailJob, failWith(nil)); err != nil {
		t.Fatal(err)
	}

	if err := consumer.Run(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !delivery.retried || delivery.retryDelay != 30*time.Second {
		t.Fatalf("settlement = %+v", delivery)
	}
}

// checkConsumerQueue verifies the consumer reaches its failing driver without
// a clock wait; a changed restriction yields ErrNoQueues instead.
func checkConsumerQueue(t *testing.T, consumer *queue.Consumer, driver *recordingDriver) {
	t.Helper()

	if err := consumer.Handle(emailJob, failWith(nil)); err != nil {
		t.Fatal(err)
	}

	if err := consumer.Run(context.Background()); errors.Is(err, queue.ErrNoQueues) || err == nil {
		t.Fatalf("Run error = %v, want driver failure", err)
	}

	if !slices.Equal(driver.queues, []string{"emails"}) {
		t.Fatalf("consumed queues = %v, want [emails]", driver.queues)
	}
}
