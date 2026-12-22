package natsqueue

import (
	"errors"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

// TestNormalizeConfigAppliesDefaults verifies the default consumer settings.
func TestNormalizeConfigAppliesDefaults(t *testing.T) {
	t.Parallel()

	config, err := normalizeConfig(settings{
		Stream: "JOBS",
		Queues: map[string]Queue{
			"work": {
				Subject: "jobs.work",
				Durable: "work",
			},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	assertDefaultJetStreamConfig(t, config)
}

// TestNormalizeConfigRejectsMissingDurable verifies durable names are required.
func TestNormalizeConfigRejectsMissingDurable(t *testing.T) {
	t.Parallel()

	_, err := normalizeConfig(settings{
		Stream: "JOBS",
		Queues: map[string]Queue{
			"work": {
				Subject: "jobs.work",
			},
		},
	})

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("error = %v, want %v", err, ErrInvalidConfig)
	}
}

// TestNormalizeConfigRejectsDuplicateSubject verifies queue subjects are unique.
func TestNormalizeConfigRejectsDuplicateSubject(t *testing.T) {
	t.Parallel()

	_, err := normalizeConfig(settings{
		Stream: "JOBS",
		Queues: map[string]Queue{
			"first": {
				Subject: "jobs.work",
				Durable: "first",
			},
			"second": {
				Subject: "jobs.work",
				Durable: "second",
			},
		},
	})

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("error = %v, want %v", err, ErrInvalidConfig)
	}
}

// TestValidateConsumerRejectsPushConsumer verifies push consumers are rejected.
func TestValidateConsumerRejectsPushConsumer(t *testing.T) {
	t.Parallel()

	err := validateConsumer(settings{
		Batch:         1,
		MaxAckPending: 1,
		AckWait:       time.Second,
	}, Queue{
		Subject: "jobs.work",
		Durable: "work",
	}, nats.ConsumerConfig{
		Durable:        "work",
		DeliverSubject: "deliver.work",
		AckPolicy:      nats.AckExplicitPolicy,
		FilterSubject:  "jobs.work",
	})

	if !errors.Is(err, ErrResourcesNotProvisioned) {
		t.Fatalf("error = %v, want %v", err, ErrResourcesNotProvisioned)
	}
}

// TestValidateStreamRejectsMissingQueueSubject verifies stream subjects are required.
func TestValidateStreamRejectsMissingQueueSubject(t *testing.T) {
	t.Parallel()

	err := validateStream(settings{
		Stream: "JOBS",
		Queues: map[string]Queue{
			"work": {
				Subject: "jobs.work",
				Durable: "work",
			},
		},
	}, nats.StreamConfig{
		Subjects: []string{
			"jobs.other",
		},
	})

	if !errors.Is(err, ErrResourcesNotProvisioned) {
		t.Fatalf("error = %v, want %v", err, ErrResourcesNotProvisioned)
	}
}
