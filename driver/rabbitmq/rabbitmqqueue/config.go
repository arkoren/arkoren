package rabbitmqqueue

import (
	"log/slog"
	"time"
)

// Options configures the connection-independent policy of [New] and [NewFrom].
// Queues is required; every other field is optional and its zero value selects the
// default documented on the field. The URL and connection are constructor
// arguments.
// When a constructor receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]); a field cannot be reset
// to zero by a later literal. The logger stays shared.
//
// Example:
//
//	driver, err := rabbitmqqueue.New(url, {
//		Queues: {
//			Queues: {
//				"emails": {Name: "jobs.emails", RoutingKey: "emails"},
//			},
//			Prefetch: 16,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	return driver.Start(ctx)
type Options struct {
	// Queues maps trusted logical application queue names to RabbitMQ topology.
	// It is required: an omitted or empty map makes construction fail with
	// [ErrInvalidConfig]. Names and routing keys must be nonblank and unique. A
	// later literal replaces the map whole, and the constructor copies it.
	Queues map[string]Queue

	// Exchange is the durable direct exchange. Empty selects [DefaultExchange];
	// whitespace-only names fail construction. Changing it does not rename
	// existing queues, bindings, or retry destinations.
	//
	// Example:
	//
	//	record := rabbitmqqueue.Options{
	//		Exchange: "billing:jobs",
	//	}
	//	_ = record.Exchange
	Exchange string

	// Prefetch limits unsettled deliveries per Consume call. Zero selects one;
	// negative values and counts above 65535 fail construction instead of being
	// truncated to AMQP's uint16 field. Handlers run sequentially within one
	// Consume call; use additional consumers for handler concurrency.
	//
	// Example:
	//
	//	record := rabbitmqqueue.Options{
	//		Prefetch: 16,
	//	}
	//	_ = record.Prefetch
	Prefetch int

	// RetryDelay is the delay used by Delivery.Retry(ctx, 0). Zero selects one
	// second; negative or unrepresentable TTL values fail construction. The
	// normalized default must not exceed MaxRetryDelay. Positive retry delays
	// round upward into broker queue buckets; expiry and forwarding can take
	// longer. See the package's dead-letter durability caveats.
	//
	// Example:
	//
	//	record := rabbitmqqueue.Options{
	//		RetryDelay: 5 * time.Second,
	//	}
	//	_ = record.RetryDelay
	RetryDelay time.Duration

	// MaxRetryDelay bounds requested retry delays. Zero permits the AMQP TTL
	// maximum, 4294967295 milliseconds (about 49 days). Negative or larger
	// limits fail construction. This bounds the requested delay, not upward
	// bucketing or the time the broker takes to forward a job. A retry beyond
	// the limit returns ErrUnsupportedRetryDelay without settlement.
	//
	// Example:
	//
	//	record := rabbitmqqueue.Options{
	//		MaxRetryDelay: time.Hour,
	//	}
	//	_ = record.MaxRetryDelay
	MaxRetryDelay time.Duration

	// FailureQueue selects a durable failure archive. Empty, the default,
	// disables the archive: Fail rejects without requeue, leaving
	// dead-lettering to broker policy. The archive must not also be a
	// configured work queue. A failed archive publication leaves the source
	// unsettled and returns an error. Failure envelopes contain message, error,
	// and raw_message (the original body, even for valid jobs); apply access
	// controls and retention for sensitive data.
	//
	// Example:
	//
	//	record := rabbitmqqueue.Options{
	//		FailureQueue: "jobs.failed",
	//	}
	//	_ = record.FailureQueue
	FailureQueue string

	// Logger records delivery failures. Nil selects slog.Default() at
	// construction. Handler failures are logged and returned to the Consume
	// caller; they do not leave the consumer silently stalled.
	//
	// Example:
	//
	//	record := rabbitmqqueue.Options{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}
