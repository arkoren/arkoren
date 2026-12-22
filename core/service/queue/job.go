package queue

import (
	"cmp"
	"fmt"
	"math"
	"time"

	"arkoren.dev/core/internal/name"
	"arkoren.dev/core/options"
)

// DefaultQueue is the queue used by jobs created without [JobOptions.Queue].
// It is a literal routing destination, not an instruction to a native broker.
//
//	job := queue.NewJob[string]("send")
//	fmt.Println(job.Queue() == queue.DefaultQueue)
const DefaultQueue = "default"

// Job names one kind of job and fixes the payload type T it carries, together
// with the queue, retry, and timeout settings that are application code
// rather than transport data. Create it with [NewJob] and configure it with
// [JobOptions] literals.
//
// A Job is an immutable value. The first error found is kept and reported by
// [Job.Err]. [Consumer.Handle] and [Dispatcher.Dispatch] reject a job whose Err
// is not nil with [ErrInvalidName]. Always create jobs with [NewJob]; the zero
// value has no name and no queue, and [Job.Err] reports it as invalid.
//
// Example:
//
//	var SendWelcome = queue.NewJob[Welcome]("send-welcome", {
//		Queue:    "emails",
//		Attempts: 5,
//		Backoff: {
//			Initial: time.Second,
//			Factor:  2,
//			Max:     time.Minute,
//		},
//		Timeout: 30 * time.Second,
//	})
type Job[T any] struct {
	// name is the stable application identifier of the job.
	name string

	// queue is the queue the job is dispatched to.
	queue string

	// attempts is the total allowed attempts. Zero uses the driver default.
	attempts int

	// backoff returns the delay before the given retry attempt. Nil uses the
	// driver default.
	backoff func(attempt int) time.Duration

	// timeout bounds one attempt. Zero means no limit.
	timeout time.Duration

	// description is free text for humans.
	description string

	// err is the first error found while building the job.
	err error
}

// JobOptions configures [NewJob]. Every field is optional and its zero value is
// the default. A later literal replaces the non-zero fields of an earlier one,
// so a shared policy can be refined per job (see [options.Merge]). A field
// cannot be reset to zero by a later literal.
//
// Example:
//
//	var reports = queue.JobOptions{
//		Queue:   "reports",
//		Timeout: 45 * time.Second,
//	}
//
//	var ExportReport = queue.NewJob[Export]("export-report", reports, {
//		Timeout: 10 * time.Minute,
//	})
type JobOptions struct {
	// Queue is the queue the job is dispatched to. Empty, the default, uses
	// [DefaultQueue].
	Queue string

	// Attempts is the total number of attempts, including the first one, before
	// an ordinary handler error becomes a permanent failure. Zero, the default,
	// uses the driver default. A negative value makes [Job.Err] report an error.
	// The limit is enforced only when the driver reports [Message.Attempts];
	// otherwise the driver's own redelivery limit applies.
	Attempts int

	// Backoff is the retry delay policy: a delay that grows by a factor with
	// each retry. The zero value, the default, uses the driver's delay.
	// BackoffFunc takes precedence when both are set.
	Backoff Backoff

	// BackoffFunc computes the delay before a retry. It receives the number of
	// the attempt about to run (always at least 2); negative delays count as
	// zero. Nil, the default, uses Backoff, or the driver default when that is
	// unset too. The function and its captured state remain application-owned
	// and must be safe for concurrent use.
	BackoffFunc func(attempt int) time.Duration

	// Timeout bounds each attempt of the handler. An attempt that exceeds it has
	// its context canceled and counts as a failed attempt; an attempt interrupted
	// by consumer shutdown is retried without applying the attempt cap to that
	// interruption. Reported delivery counts still advance and can exhaust the
	// cap on a later ordinary failure. Zero, the default, means no limit. A
	// negative value makes [Job.Err] report an error.
	Timeout time.Duration

	// Description is free text for people. It does not affect delivery. The
	// default is empty.
	Description string
}

// Backoff is the exponential retry delay of a job (see [JobOptions.Backoff]).
// The delay before the first retry is Initial and is multiplied by Factor for
// each later retry. A negative Initial or Max makes [Job.Err] report an error.
//
// Example:
//
//	var policy = queue.JobOptions{
//		Backoff: {
//			Initial: time.Second,
//			Factor:  2,
//			Max:     time.Minute,
//		},
//	}
type Backoff struct {
	// Initial is the delay before the first retry. Zero means no delay.
	Initial time.Duration

	// Factor multiplies the delay after each retry. A value below one, and NaN,
	// count as one (a constant delay). Overflow saturates at the largest
	// duration.
	Factor float64

	// Max caps the delay. Zero means no cap.
	Max time.Duration
}

// NewJob returns the job called jobName that carries payloads of type T and
// runs on [DefaultQueue] unless a literal names another queue. The name is the
// stable identifier used to find the handler of a delivery; it must satisfy the
// shared identifier rule of 1-64 lowercase letters, digits, or hyphens with no
// hyphen at either end.
//
// The optional layers are merged in order, later non-zero fields winning (see
// [JobOptions]). Nothing panics: the first invalid input, in the order name,
// attempts, backoff, timeout, is kept and reported by [Job.Err]. Closure
// captures of BackoffFunc stay shared.
//
//	job := queue.NewJob[string]("email", {
//		Attempts: 3,
//	})
//	if err := job.Err(); err != nil {
//		return err
//	}
func NewJob[T any](jobName string, layers ...JobOptions) Job[T] {
	settings := options.Merge(layers)

	job := Job[T]{
		name:        jobName,
		queue:       cmp.Or(settings.Queue, DefaultQueue),
		attempts:    settings.Attempts,
		backoff:     settings.BackoffFunc,
		timeout:     settings.Timeout,
		description: settings.Description,
	}

	if err := name.Identifier(jobName); err != nil {
		job.err = fmt.Errorf("job name: %w", err)

		return job
	}

	switch {
	case settings.Attempts < 0:
		job.err = fmt.Errorf("job %s: negative attempts %d", jobName, settings.Attempts)
	case settings.Backoff.Initial < 0 || settings.Backoff.Max < 0:
		job.err = fmt.Errorf("job %s: negative backoff", jobName)
	case settings.Timeout < 0:
		job.err = fmt.Errorf("job %s: negative timeout %s", jobName, settings.Timeout)
	}

	if job.backoff == nil && settings.Backoff != (Backoff{}) {
		job.backoff = settings.Backoff.delay
	}

	return job
}

// delay returns the delay before the given retry attempt: Initial grown by
// Factor for each retry after the first, capped at Max when Max is set.
func (backoff Backoff) delay(attempt int) time.Duration {
	factor := backoff.Factor

	if factor < 1 || math.IsNaN(factor) {
		factor = 1
	}

	delay := float64(backoff.Initial) * math.Pow(factor, float64(max(attempt-2, 0)))

	if backoff.Max > 0 {
		delay = min(delay, float64(backoff.Max))
	}

	if delay >= math.MaxInt64 {
		return math.MaxInt64
	}

	return time.Duration(delay)
}

// Name returns the job name.
// It is empty for the invalid zero Job; NewJob preserves the declared identity.
//
//	job := queue.NewJob[string]("send")
//	fmt.Println(job.Name()) // send
func (job Job[T]) Name() string {
	return job.name
}

// Queue returns the queue the job is dispatched to.
// NewJob defaults to DefaultQueue; a zero Job has no queue and must not be used.
//
//	job := queue.NewJob[string]("send")
//	fmt.Println(job.Queue()) // default
func (job Job[T]) Queue() string {
	return job.queue
}

// Attempts returns the total allowed attempts, or zero for the driver
// default.
// It counts the first delivery as an attempt when drivers report delivery counts.
//
//	job := queue.NewJob[string]("send", {
//		Attempts: 3,
//	})
//	fmt.Println(job.Attempts()) // 3
func (job Job[T]) Attempts() int {
	return job.attempts
}

// TimeoutValue returns the bound on one attempt, or zero for no limit.
// Execution must cooperate with its canceled context; this is not preemption.
//
//	job := queue.NewJob[string]("send")
//	fmt.Println(job.TimeoutValue() == 0) // true
func (job Job[T]) TimeoutValue() time.Duration {
	return job.timeout
}

// DescriptionValue returns the free text set with [JobOptions.Description].
// An omitted description is empty and does not affect routing or execution.
//
//	job := queue.NewJob[string]("send", {
//		Description: "Sends a reminder",
//	})
//	fmt.Println(job.DescriptionValue())
func (job Job[T]) DescriptionValue() string {
	return job.description
}

// Err returns the first error found while building the job, or nil for a
// valid definition. The zero Job is invalid; only [NewJob] supplies its identity.
// [Consumer.Handle] and [Dispatcher.Dispatch] wrap this error with
// [ErrInvalidName] before registering a handler or encoding a payload.
//
//	job := queue.NewJob[string]("send-welcome")
//	if err := job.Err(); err != nil {
//		return err
//	}
func (job Job[T]) Err() error {
	if job.err != nil {
		return job.err
	}

	if job.name == "" {
		return fmt.Errorf("job name: %w", name.Identifier(job.name))
	}

	return nil
}
