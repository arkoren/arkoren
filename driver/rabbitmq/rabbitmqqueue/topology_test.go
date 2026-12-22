package rabbitmqqueue

import (
	"errors"
	"testing"
)

// TestNormalizeConfigAppliesDefaults verifies default AMQP driver settings.
func TestNormalizeConfigAppliesDefaults(t *testing.T) {
	t.Parallel()

	config, err := normalizeConfig(settings{
		Queues: map[string]Queue{
			"work": {
				Name:       "jobs.work",
				RoutingKey: "work",
			},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	assertDefaultAMQPConfig(t, config)
}

// TestNormalizeConfigRejectsMissingQueueRoutingKey verifies queue validation.
func TestNormalizeConfigRejectsMissingQueueRoutingKey(t *testing.T) {
	t.Parallel()

	_, err := normalizeConfig(settings{
		Queues: map[string]Queue{
			"work": {
				Name: "jobs.work",
			},
		},
	})

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("error = %v, want %v", err, ErrInvalidConfig)
	}
}
