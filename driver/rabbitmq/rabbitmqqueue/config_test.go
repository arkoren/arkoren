package rabbitmqqueue

import (
	"errors"
	"testing"
	"time"
)

// TestNewDetachesOwnedQueueMap verifies routing cannot be changed through the
// input map after construction, without dialing RabbitMQ.
func TestNewDetachesOwnedQueueMap(t *testing.T) {
	t.Parallel()

	queues := map[string]Queue{
		"work": {
			Name:       "jobs.work",
			RoutingKey: "work",
		},
	}
	driver, err := New("amqp://localhost:5672/", {
		Queues: queues,
	})

	if err != nil {
		t.Fatal(err)
	}

	delete(queues, "work")

	if len(driver.config.Queues) != 1 {
		t.Fatal("routing map was retained")
	}
}

// TestNewRejectsBlankURLBeforeSettings keeps required-input validation ahead of
// optional policy validation.
func TestNewRejectsBlankURLBeforeSettings(t *testing.T) {
	t.Parallel()

	_, err := New(" ", {
		Queues:   nil,
		Prefetch: -1,
	})

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("error = %v, want invalid configuration", err)
	}
}

// TestNewLaterLayerReplacesEarlierSettings verifies a later literal replaces
// only the fields it sets and a zero field never resets an earlier one.
func TestNewLaterLayerReplacesEarlierSettings(t *testing.T) {
	t.Parallel()

	driver, err := New("amqp://localhost:5672/", {
		Queues: {
			"work": {
				Name:       "jobs.work",
				RoutingKey: "work",
			},
		},
		Exchange: "billing:jobs",
		Prefetch: 4,
	}, {
		Prefetch: 8,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.config.Exchange != "billing:jobs" || driver.config.Prefetch != 8 {
		t.Fatalf("exchange = %q, prefetch = %d", driver.config.Exchange, driver.config.Prefetch)
	}
}

// TestNewAppliesDocumentedDefaults pins the default of every optional setting.
func TestNewAppliesDocumentedDefaults(t *testing.T) {
	t.Parallel()

	driver, err := New("amqp://localhost:5672/", {
		Queues: {
			"work": {
				Name:       "jobs.work",
				RoutingKey: "work",
			},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	config := driver.config

	if config.Exchange != DefaultExchange || config.Prefetch != defaultPrefetch ||
		config.RetryDelay != defaultRetryDelay || config.FailureQueue != "" {
		t.Fatalf("defaults = %+v", config)
	}
}

// TestNewRejectsNegativeLimits verifies a negative number never means
// "unlimited" for the prefetch and retry settings.
func TestNewRejectsNegativeLimits(t *testing.T) {
	t.Parallel()

	queues := map[string]Queue{
		"work": {
			Name:       "jobs.work",
			RoutingKey: "work",
		},
	}

	for _, settings := range []Options{
		{
			Prefetch: -1,
		},
		{
			RetryDelay: -time.Second,
		},
		{
			MaxRetryDelay: -time.Second,
		},
	} {
		settings.Queues = queues

		if _, err := New("amqp://localhost:5672/", settings); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("New(%+v) = %v, want invalid configuration", settings, err)
		}
	}
}
