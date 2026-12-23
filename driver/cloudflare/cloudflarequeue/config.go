package cloudflarequeue

import (
	"log/slog"
	"time"
)

// Options configures [New] and [NewFrom]. Queues is required; every other field
// is optional and its zero value selects the default documented on the field.
// When a constructor receives several literals, each non-zero field of a later
// one replaces the earlier value, a map whole (see [options.Merge]). The API
// token and account ID are positional arguments, so Options holds no
// credential. Native clients and
// loggers remain shared and caller-owned; [NewFrom] ignores Endpoint.
//
// Example:
//
//	driver, err := cloudflarequeue.New(token, accountID, {
//		Queues: {
//			Queues: {
//				"emails": queueID,
//			},
//			BatchSize: 10,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
type Options struct {
	// Queues maps application queue names to Cloudflare queue IDs. It is
	// required: an omitted or empty map, or an entry with a blank name or ID,
	// makes construction fail with [ErrInvalidConfig]. A later literal replaces
	// the map whole, and the constructor copies it.
	Queues map[string]string

	// Endpoint overrides the Cloudflare API base URL. Empty, the default, uses
	// https://api.cloudflare.com/client/v4/. [NewFrom] ignores it, because the
	// caller's client already has its endpoint.
	//
	// Example:
	//
	//	record := cloudflarequeue.Options{
	//		Endpoint: "http://localhost:8080/",
	//	}
	//	_ = record.Endpoint
	Endpoint string

	// BatchSize is the number of messages requested per pull, from 1 to 100;
	// other values fail construction with [ErrInvalidConfig]. The handlers of one
	// batch run one after another, so a large batch can outlast the leases of its
	// later messages. Zero, the default, uses 1.
	//
	// Example:
	//
	//	record := cloudflarequeue.Options{
	//		BatchSize: 10,
	//	}
	//	_ = record.BatchSize
	BatchSize int

	// VisibilityTimeout is how long a pulled message stays leased to this
	// consumer, from 1ms to 12 hours; other values fail construction. Cloudflare
	// cannot extend a lease, so a handler (and the handlers before it in the
	// batch) must finish within it or the message is delivered again. Zero, the
	// default, uses 30 seconds.
	//
	// Example:
	//
	//	record := cloudflarequeue.Options{
	//		VisibilityTimeout: time.Minute,
	//	}
	//	_ = record.VisibilityTimeout
	VisibilityTimeout time.Duration

	// PollInterval is the wait after an empty pull. It doubles on each further
	// empty pull up to MaxPollInterval and resets after a message arrives.
	// Negative values fail construction. Zero, the default, uses one second.
	//
	// Example:
	//
	//	record := cloudflarequeue.Options{
	//		PollInterval: 2 * time.Second,
	//	}
	//	_ = record.PollInterval
	PollInterval time.Duration

	// MaxPollInterval caps the wait between empty pulls. A positive value below
	// PollInterval is raised to it; negative values fail construction. Zero, the
	// default, uses ten seconds.
	//
	// Example:
	//
	//	record := cloudflarequeue.Options{
	//		MaxPollInterval: 5 * time.Second,
	//	}
	//	_ = record.MaxPollInterval
	MaxPollInterval time.Duration

	// Logger records delivery failures. Handler-returned errors (including
	// settlement failures), Fail causes and confirmed-settlement warnings are
	// logged as supplied; contents are not recursively sanitized, so keep
	// credentials and payloads out of application errors and apply redaction in
	// the application's logger if its handlers require it. Nil, the default,
	// selects [slog.Default] at construction.
	//
	// Example:
	//
	//	record := cloudflarequeue.Options{
	//		Logger: slog.New(slog.DiscardHandler),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}
