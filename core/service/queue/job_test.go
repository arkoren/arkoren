package queue_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/service/queue"
	"arkoren.dev/core/service/queue/queuetest"
)

// TestJobLayersLaterLiteralWins verifies that each non-zero field of a later
// literal replaces the earlier one and that unset fields keep their value.
func TestJobLayersLaterLiteralWins(t *testing.T) {
	t.Parallel()

	definition := queue.NewJob[email]("email", {
		Queue:    "emails",
		Attempts: 2,
		Timeout:  time.Second,
	}, {
		Timeout:     time.Minute,
		Description: "email",
	})

	if definition.Queue() != "emails" || definition.Attempts() != 2 {
		t.Fatalf("definition = %+v", definition)
	}

	if definition.TimeoutValue() != time.Minute || definition.DescriptionValue() != "email" {
		t.Fatalf("definition = %+v", definition)
	}
}

// TestJobPolicyReusesAcrossPayloadTypes checks the non-generic job options share
// policy without coupling independent definitions or their payload types.
func TestJobPolicyReusesAcrossPayloadTypes(t *testing.T) {
	t.Parallel()

	first := queue.NewJob[string]("first", emailPolicy)
	second := queue.NewJob[email]("second", emailPolicy, {
		Attempts: 5,
	})

	if first.Attempts() != 3 || second.Attempts() != 5 {
		t.Fatalf("attempts = %d, %d", first.Attempts(), second.Attempts())
	}

	if first.Queue() != "emails" || second.Queue() != "emails" {
		t.Fatal("shared policy did not apply routing")
	}
}

// TestJobErrorPrecedence checks that a name error wins over option errors and
// that attempts are reported before backoff and timeout.
func TestJobErrorPrecedence(t *testing.T) {
	t.Parallel()

	definition := queue.NewJob[email]("email", {
		Attempts: -1,
		Timeout:  -time.Second,
	})

	if err := definition.Err(); err == nil || !strings.Contains(err.Error(), "negative attempts") {
		t.Fatalf("Err = %v", err)
	}

	if err := queue.NewJob[email]("Bad", {
		Attempts: -1,
	}).Err(); err == nil || !strings.Contains(err.Error(), "job name") {
		t.Fatalf("Err = %v", err)
	}
}

// ExampleNewJob shows the immutable published routing and attempt settings.
// Definition errors are checked before the value is registered or dispatched.
func ExampleNewJob() {
	job := queue.NewJob[string]("send", {
		Queue:    "work",
		Attempts: 3,
		Timeout:  time.Minute,
	})

	if err := job.Err(); err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(job.Name(), job.Queue(), job.Attempts(), job.TimeoutValue())
	// Output: send work 3 1m0s
}

// TestJobDefaults verifies an omitted callback publishes the normal routing
// and driver-selected retry policy without a construction error.
func TestJobDefaults(t *testing.T) {
	t.Parallel()

	plain := queue.NewJob[email]("plain")

	if plain.Name() != "plain" || plain.Queue() != queue.DefaultQueue {
		t.Fatalf("plain job = %#v", plain)
	}

	if plain.Attempts() != 0 || plain.Err() != nil {
		t.Fatalf("plain job = %#v", plain)
	}
}

// TestJobSharedEmailPolicy checks the reusable fixture policy still publishes
// its routing and total attempt limit through the non-generic job options.
func TestJobSharedEmailPolicy(t *testing.T) {
	t.Parallel()

	if emailJob.Queue() != "emails" || emailJob.Attempts() != 3 {
		t.Fatalf("email job = %#v", emailJob)
	}
}

// TestJobMetadataVariant checks a fresh definition can add metadata and
// a timeout without mutating another published definition with the same name.
func TestJobMetadataVariant(t *testing.T) {
	t.Parallel()

	plain := queue.NewJob[email]("plain")
	described := queue.NewJob[email]("plain", {
		Description: "sends mail",
		Timeout:     time.Second,
	})

	if described.DescriptionValue() != "sends mail" || described.TimeoutValue() != time.Second {
		t.Fatalf("described job = %#v", described)
	}

	if plain.DescriptionValue() != "" || plain.TimeoutValue() != 0 {
		t.Fatal("setters modified the original job")
	}
}

// TestJobErrInvalidName checks an invalid identity is retained as a definition
// error instead of panicking during construction.
func TestJobErrInvalidName(t *testing.T) {
	t.Parallel()

	checkJobHasError(t, queue.NewJob[email]("Bad.Name"))
}

// TestJobEmptyQueueUsesDefault verifies the zero Queue selects DefaultQueue.
func TestJobEmptyQueueUsesDefault(t *testing.T) {
	t.Parallel()

	definition := queue.NewJob[email]("ok", {
		Queue: "",
	})

	if definition.Err() != nil || definition.Queue() != queue.DefaultQueue {
		t.Fatalf("definition = %+v", definition)
	}
}

// TestJobErrInvalidAttempts checks negative attempt limits are rejected in the
// published definition.
func TestJobErrInvalidAttempts(t *testing.T) {
	t.Parallel()

	checkJobHasError(t, queue.NewJob[email]("ok", {
		Attempts: -1,
	}))
}

// TestJobErrInvalidBackoff verifies a negative backoff duration is retained as
// a construction error for later registration or dispatch.
func TestJobErrInvalidBackoff(t *testing.T) {
	t.Parallel()

	checkJobHasError(t, queue.NewJob[email]("ok", {
		Backoff: {
			Initial: -time.Second,
			Factor:  2,
		},
	}))
}

// TestJobErrInvalidTimeout checks negative execution budgets produce a
// definition error rather than an immediately expired job.
func TestJobErrInvalidTimeout(t *testing.T) {
	t.Parallel()

	checkJobHasError(t, queue.NewJob[email]("ok", {
		Timeout: -time.Second,
	}))
}

// TestJobBackoffExponential checks successive attempts multiply the initial
// retry delay by the configured factor.
func TestJobBackoffExponential(t *testing.T) {
	t.Parallel()

	checkBackoffDelays(t, queue.NewJob[email]("a", {
		Backoff: {
			Initial: time.Second,
			Factor:  2,
		},
	}),
		[]int{2, 3, 4},
		[]time.Duration{time.Second, 2 * time.Second, 4 * time.Second})
}

// TestJobBackoffCapped verifies exponential growth stops at the configured
// maximum retry delay.
func TestJobBackoffCapped(t *testing.T) {
	t.Parallel()

	checkBackoffDelays(t, queue.NewJob[email]("a", {
		Backoff: {
			Initial: time.Second,
			Factor:  2,
			Max:     3 * time.Second,
		},
	}),
		[]int{2, 3, 4},
		[]time.Duration{time.Second, 2 * time.Second, 3 * time.Second})
}

// TestJobBackoffConstant checks a growth factor below one is normalized to
// preserve the initial delay across retry attempts.
func TestJobBackoffConstant(t *testing.T) {
	t.Parallel()

	checkBackoffDelays(t, queue.NewJob[email]("a", {
		Backoff: {
			Initial: time.Second,
			Factor:  0.5,
		},
	}),
		[]int{2, 3, 4},
		[]time.Duration{time.Second, time.Second, time.Second})
}

// TestJobBackoffOverflow checks extreme exponential growth saturates safely
// instead of wrapping into a negative retry delay.
func TestJobBackoffOverflow(t *testing.T) {
	t.Parallel()

	checkBackoffDelays(t, queue.NewJob[email]("a", {
		Backoff: {
			Initial: time.Hour,
			Factor:  1000,
		},
	}),
		[]int{2, 3, 30},
		[]time.Duration{time.Hour, 1000 * time.Hour, math.MaxInt64})
}

// TestJobBackoffFuncWinsOverBackoff checks the custom function takes
// precedence when a literal sets both delay policies.
func TestJobBackoffFuncWinsOverBackoff(t *testing.T) {
	t.Parallel()

	job := queue.NewJob[email]("emails-send", {
		Backoff: {
			Initial: time.Minute,
			Factor:  2,
		},
		BackoffFunc: func(int) time.Duration {
			return time.Second
		},
	})

	if err := job.Err(); err != nil {
		t.Fatal(err)
	}

	if delay := backoffDelay(t, job, 2); delay != time.Second {
		t.Fatalf("retry delay = %s, want the custom function", delay)
	}
}

// TestZeroJobErr rejects an unconstructed definition independently of use.
func TestZeroJobErr(t *testing.T) {
	t.Parallel()

	var job queue.Job[email]

	if err := job.Err(); err == nil {
		t.Fatal("zero Job.Err() = nil")
	}
}

// TestJobOptionsCannotSupplyIdentity checks that an empty constructor
// identity stays invalid after options are applied.
func TestJobOptionsCannotSupplyIdentity(t *testing.T) {
	t.Parallel()

	job := queue.NewJob[email]("", {
		Queue:    "emails",
		Attempts: 3,
	})

	if err := job.Err(); err == nil {
		t.Fatal("zero job with settings became valid")
	}
}

// TestInvalidJobIsRejected verifies both dispatch and handler registration
// reject an invalid definition with ErrInvalidName.
func TestInvalidJobIsRejected(t *testing.T) {
	t.Parallel()

	invalid := queue.NewJob[email]("Bad Name")
	consumer := queue.NewConsumer(jobConsumerDriver{})

	if err := consumer.Handle(invalid, failWith(nil)); !errors.Is(err, queue.ErrInvalidName) {
		t.Fatalf("Handle error = %v, want ErrInvalidName", err)
	}

	dispatcher := queue.NewDispatcher(queuetest.New())

	if err := dispatcher.Dispatch(context.Background(), invalid, email{}); !errors.Is(err, queue.ErrInvalidName) {
		t.Fatalf("Dispatch error = %v, want ErrInvalidName", err)
	}
}
