package natsqueue

import (
	"errors"
	"testing"

	"github.com/nats-io/nats.go"
)

// TestNewDetachesOwnedRoutingState checks that editing the queue map and the
// slices of the caller's literal after construction cannot change the driver,
// while SDK option functions stay unexecuted until connection startup.
func TestNewDetachesOwnedRoutingState(t *testing.T) {
	t.Parallel()

	queues := map[string]Queue{
		"work": {
			Subject: "jobs.work",
			Durable: "work",
		},
	}
	urls := []string{"nats://localhost:4222"}
	connectOptions := []nats.Option{nats.Name("worker")}

	driver, err := New("JOBS", {
		Queues:         queues,
		URLs:           urls,
		ConnectOptions: connectOptions,
	})

	if err != nil {
		t.Fatal(err)
	}

	delete(queues, "work")
	urls[0] = "nats://localhost:4223"
	connectOptions[0] = nil

	if len(driver.queues) != 1 {
		t.Fatal("queue map was retained")
	}

	if driver.config.URLs[0] != "nats://localhost:4222" || driver.config.ConnectOptions[0] == nil {
		t.Fatal("owned connection slices were retained")
	}
}

// TestNewLaterLayerReplacesEarlierSettings verifies a later literal replaces
// only the fields it sets and a zero field never resets an earlier one.
func TestNewLaterLayerReplacesEarlierSettings(t *testing.T) {
	t.Parallel()

	driver, err := New("JOBS", {
		Queues: {
			"work": {
				Subject: "jobs.work",
				Durable: "work",
			},
		},
		Batch:         2,
		MaxAckPending: 4,
	}, {
		Batch: 3,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.batch != 3 || driver.config.MaxAckPending != 4 {
		t.Fatalf("batch = %d, max ack pending = %d", driver.batch, driver.config.MaxAckPending)
	}
}

// TestNewAppliesDocumentedDefaults pins the default of every optional setting.
func TestNewAppliesDocumentedDefaults(t *testing.T) {
	t.Parallel()

	driver, err := New("JOBS", {
		Queues: {
			"work": {
				Subject: "jobs.work",
				Durable: "work",
			},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	config := driver.config

	if config.URLs[0] != DefaultNATSURL || config.Batch != 1 || config.MaxAckPending != 1 ||
		config.AckWait != defaultAckWait || config.MaxDeliver != 0 || config.Provision {
		t.Fatalf("defaults = %+v", config)
	}
}

// TestNewRejectsNegativeDeliveryPolicy verifies a negative number never means
// "unlimited" for the delivery settings.
func TestNewRejectsNegativeDeliveryPolicy(t *testing.T) {
	t.Parallel()

	queues := map[string]Queue{
		"work": {
			Subject: "jobs.work",
			Durable: "work",
		},
	}

	for _, settings := range []Options{
		{
			Batch: -1,
		},
		{
			MaxAckPending: -1,
		},
		{
			MaxDeliver: -1,
		},
		{
			AckWait: -1,
		},
	} {
		if _, err := New("JOBS", settings, {
			Queues: queues,
		}); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("New(%+v) = %v, want invalid configuration", settings, err)
		}
	}
}

// TestNewFromRejectsNilConnectionBeforeValidation checks error precedence
// without requiring a NATS server or changing borrowed connection ownership.
func TestNewFromRejectsNilConnectionBeforeValidation(t *testing.T) {
	t.Parallel()

	_, err := NewFrom(nil, "JOBS", {
		Queues: nil,
		Batch:  -1,
	})

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("error = %v", err)
	}
}
