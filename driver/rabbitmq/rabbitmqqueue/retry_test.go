package rabbitmqqueue

import (
	"math"
	"testing"
	"time"
)

// TestRetryQueueNameUsesRoundedMilliseconds verifies AMQP TTL rounding in queue
// names.
func TestRetryQueueNameUsesRoundedMilliseconds(t *testing.T) {
	t.Parallel()

	consumer := retryQueueName("jobs.work", 1500*time.Millisecond+time.Nanosecond)

	if consumer != "jobs.work.retry.1501" {
		t.Fatalf("queue = %q, want jobs.work.retry.1501", consumer)
	}
}

// TestDelayedPublishingIncrementsAttemptAndSetsTTL verifies delayed message
// properties.
func TestDelayedPublishingIncrementsAttemptAndSetsTTL(t *testing.T) {
	t.Parallel()

	published := delayedPublishing("message-1", []byte("body"), 2, 1500*time.Millisecond+time.Nanosecond)

	if published.Expiration != "1501" {
		t.Fatalf("expiration = %q, want 1501", published.Expiration)
	}

	if published.Headers[attemptHeader] != int64(2) {
		t.Fatalf("attempt header = %v, want 2", published.Headers[attemptHeader])
	}

	if len(published.Headers) != 1 {
		t.Fatalf("headers = %v, want only the attempt header", published.Headers)
	}
}

// TestRetryQueueArgumentsDeadLetterToWorkExchange verifies retry dead-letter routing.
func TestRetryQueueArgumentsDeadLetterToWorkExchange(t *testing.T) {
	t.Parallel()

	arguments := retryQueueArguments("arkoren:jobs", "work", time.Minute)

	if arguments["x-expires"] != int64(2*time.Minute/time.Millisecond+time.Hour/time.Millisecond) {
		t.Fatalf("x-expires = %v", arguments["x-expires"])
	}

	if arguments["x-dead-letter-exchange"] != "arkoren:jobs" {
		t.Fatalf("dead-letter exchange = %v, want arkoren:jobs", arguments["x-dead-letter-exchange"])
	}

	if arguments["x-dead-letter-routing-key"] != "work" {
		t.Fatalf("dead-letter routing key = %v, want work", arguments["x-dead-letter-routing-key"])
	}
}

// TestRetryBucketRoundsUpAndBoundsQueues verifies that jittered delays share
// queues and are never shortened.
func TestRetryBucketRoundsUpAndBoundsQueues(t *testing.T) {
	t.Parallel()

	cases := map[time.Duration]time.Duration{
		time.Nanosecond:                   time.Second,
		1500 * time.Millisecond:           2 * time.Second,
		time.Minute:                       time.Minute,
		time.Minute + time.Millisecond:    time.Minute + 15*time.Second,
		time.Hour + time.Millisecond:      time.Hour + 5*time.Minute,
		24*time.Hour + time.Millisecond:   25 * time.Hour,
		math.MaxUint32 * time.Millisecond: math.MaxUint32 * time.Millisecond,
	}

	for delay, want := range cases {
		if got := retryBucket(delay); got != want {
			t.Fatalf("retryBucket(%s) = %s, want %s", delay, got, want)
		}
	}

	queues := map[string]bool{}

	for jitter := range 500 {
		queues[retryQueueName("jobs", retryBucket(10*time.Second+time.Duration(jitter+1)*time.Millisecond))] = true
	}

	if len(queues) > 1 {
		t.Fatalf("%d queues for delays within one second", len(queues))
	}
}
