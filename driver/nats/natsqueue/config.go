package natsqueue

import (
	"log/slog"
	"time"

	"github.com/nats-io/nats.go"
)

// Options configures the connection and delivery policy of [New] and [NewFrom].
// Queues is required; every other field is optional and its zero value selects
// the default documented on the field. The required stream is a constructor
// argument.
// When a constructor receives several literals, each non-zero field of a later
// one replaces the earlier value, and lists are replaced whole (see
// [options.Merge]). A field cannot be reset to its zero value by a later
// literal. Native option functions, captures and the logger stay shared.
//
// Example:
//
//	driver, err := natsqueue.New("JOBS", {
//		Queues: {
//			Queues: {
//				"emails": {Subject: "jobs.emails", Durable: "emails"},
//			},
//			Batch:   4,
//			AckWait: time.Minute,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Connection()
type Options struct {
	// Queues maps application queue names to subjects and durable pull
	// consumers. It is required: an omitted or empty map makes construction
	// fail with [ErrInvalidConfig]. A later literal replaces the map whole, and
	// the constructor copies it.
	Queues map[string]Queue

	// URLs lists the NATS servers [New] connects to. Empty selects
	// [DefaultNATSURL]. New validates the entries without connecting; [NewFrom]
	// ignores the field because its connection is borrowed.
	//
	// Example:
	//
	//	record := natsqueue.Options{
	//		URLs: {
	//			"nats://localhost:4222",
	//		},
	//	}
	//	_ = record.URLs
	URLs []string

	// FailureSubject receives terminal failure envelopes. Empty, the default,
	// logs the failure through Logger and acknowledges the original. A
	// configured literal subject must differ from every work subject and
	// requires application-owned JetStream storage; publication must succeed
	// before the original is acknowledged. Failure envelopes contain job data
	// and error text, so restrict broker access.
	//
	// Example:
	//
	//	record := natsqueue.Options{
	//		FailureSubject: "jobs.failed",
	//	}
	//	_ = record.FailureSubject
	FailureSubject string

	// Provision permits Start to create missing stream and durable consumers.
	// The default, false, makes Start check existing resources read-only.
	// Existing incompatible resources are never changed, even when
	// provisioning is enabled.
	//
	// Example:
	//
	//	record := natsqueue.Options{
	//		Provision: true,
	//	}
	//	_ = record.Provision
	Provision bool

	// Batch is the number of messages each pull request asks for. Zero selects
	// one; negative values are invalid. Handlers process a fetched batch
	// sequentially while heartbeats retain all fetched messages. MaxAckPending
	// must accommodate the completed batch size.
	//
	// Example:
	//
	//	record := natsqueue.Options{
	//		Batch: 4,
	//	}
	//	_ = record.Batch
	Batch int

	// MaxAckPending caps unacknowledged messages for each durable consumer.
	// Zero selects Batch; positive values must be at least Batch and negative
	// values are invalid. Start requires matching native consumer limits so
	// independently constructed workers agree on reservations.
	//
	// Example:
	//
	//	record := natsqueue.Options{
	//		MaxAckPending: 64,
	//	}
	//	_ = record.MaxAckPending
	MaxAckPending int

	// AckWait is the native acknowledgement deadline. Zero selects 30 seconds;
	// values below two nanoseconds are invalid. Heartbeats run every half
	// AckWait until settlement or handler completion. It does not bound
	// pull-request expiry or guarantee exclusive processing during connection
	// failures.
	//
	// Example:
	//
	//	record := natsqueue.Options{
	//		AckWait: time.Minute,
	//	}
	//	_ = record.AckWait
	AckWait time.Duration

	// MaxDeliver caps deliveries for provisioned consumers. Zero leaves the
	// server default in effect and accepts an existing cap; negative values are
	// invalid. Exhaustion follows JetStream policy, not an automatic
	// failure-subject transfer.
	//
	// Example:
	//
	//	record := natsqueue.Options{
	//		MaxDeliver: 5,
	//	}
	//	_ = record.MaxDeliver
	MaxDeliver int

	// ConnectOptions are the native options, such as TLS or credentials, that
	// Start passes to nats.Connect for a connection created by [New]. [NewFrom]
	// ignores them. The functions and the objects they capture remain shared and
	// must be safe for native use; they run only during Start.
	//
	// Example:
	//
	//	record := natsqueue.Options{
	//		ConnectOptions: {
	//			nats.Name("billing"),
	//		},
	//	}
	//	_ = record.ConnectOptions
	ConnectOptions []nats.Option

	// Logger records delivery and heartbeat failures. Nil uses slog.Default;
	// use slog.DiscardHandler to suppress records. The logger stays shared.
	//
	// Example:
	//
	//	record := natsqueue.Options{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}
