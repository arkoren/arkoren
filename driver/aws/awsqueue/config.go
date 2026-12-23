package awsqueue

import (
	"log/slog"
	"time"
)

// Options configures [New] and [NewFrom]. Queues is required; every other field
// is optional and its zero value selects the default documented on the field.
// When a constructor receives several literals, each non-zero field of a later
// one replaces the earlier value, a map whole (see [options.Merge]). A field
// cannot be reset to its zero value by a later layer, and no field has a meaning for a negative or zero value other
// than the default or an error, so no protection can be weakened by omission.
//
// Example:
//
//	driver, err := awsqueue.New(ctx, {
//		Queues: {
//			Queues: {
//				"emails": "queue-url",
//			},
//			MaxMessages:       5,
//			VisibilityTimeout: time.Minute,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
type Options struct {
	// Queues maps application queue names to SQS queue URLs. It is required: an
	// omitted or empty map, or an entry with a blank name or URL, makes
	// construction fail with [ErrInvalidConfig]. A later literal replaces the
	// map whole, and the constructor copies it.
	Queues map[string]string

	// FailureQueueURL receives terminal failure reports when non-empty. The
	// default, empty, sends no failure reports. No queue is created.
	//
	// Example:
	//
	//	record := awsqueue.Options{
	//		FailureQueueURL: "https://sqs.eu-west-1.amazonaws.com/123456789012/failures",
	//	}
	//	_ = record.FailureQueueURL
	FailureQueueURL string

	// WaitTimeSeconds controls SQS long polling. The default, zero, uses 20
	// seconds; construction rejects other values outside 1 through 20.
	//
	// Example:
	//
	//	record := awsqueue.Options{
	//		WaitTimeSeconds: 1,
	//	}
	//	_ = record.WaitTimeSeconds
	WaitTimeSeconds int32

	// MaxMessages controls the maximum number of messages received per poll. The
	// default, zero, uses one message; construction rejects other values outside
	// 1 through 10.
	//
	// Example:
	//
	//	record := awsqueue.Options{
	//		MaxMessages: 5,
	//	}
	//	_ = record.MaxMessages
	MaxMessages int32

	// Logger records delivery failures. The default, nil, selects the driver's
	// existing default logging policy at construction. The logger is shared, not
	// copied.
	//
	// Example:
	//
	//	record := awsqueue.Options{
	//		Logger: slog.New(slog.DiscardHandler),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger

	// VisibilityTimeout is the requested lease and sets the half-timeout
	// heartbeat interval. The default, zero, is 30 seconds, not immediate
	// visibility or disabled renewal. [New] and [NewFrom] reject other values
	// outside one second through 12 hours inclusive with [ErrInvalidConfig]
	// before loading AWS configuration or making requests. Fractional seconds
	// round up for SQS; heartbeat ticks use half the configured duration, not
	// half the rounded value. Each renewal SDK operation is bounded by that half
	// duration or ten seconds, whichever is shorter. Renewal errors are logged
	// and can allow redelivery; see [Driver.Consume].
	//
	// Example:
	//
	//	record := awsqueue.Options{
	//		VisibilityTimeout: time.Minute,
	//	}
	//	_ = record.VisibilityTimeout
	VisibilityTimeout time.Duration
}
