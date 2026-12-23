package natsqueue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/queue"
	"arkoren.dev/driver/nats/internal/natsconn"
	"github.com/nats-io/nats.go"
)

// DefaultNATSURL is the NATS server URL [New] connects to when [Options.URLs]
// is empty. It points to a local server on the standard port.
// No connection is opened until Start.
//
// Example:
//
//	_, err := natsqueue.New("JOBS", {
//		Queues: {
//			Queues: {
//				"emails": {Subject: "jobs.emails", Durable: "email-workers"},
//			},
//			URLs: {
//				natsqueue.DefaultNATSURL,
//			},
//		},
//	})
//	if err != nil {
//		return err
//	}
const DefaultNATSURL = nats.DefaultURL

var (
	// ErrInvalidConfig is returned when a JetStream job driver configuration is invalid.
	// Constructors wrap it before any network I/O; native input values are not normalized.
	//
	// Example:
	//
	//	_, err := natsqueue.New("", {
	//		Queues: nil,
	//	})
	//	if errors.Is(err, natsqueue.ErrInvalidConfig) {
	//		return err
	//	}
	ErrInvalidConfig = errors.New("invalid JetStream job driver configuration")

	// ErrUnknownQueue is returned when a queue has no configured JetStream mapping.
	// Dispatch and Consume return it before publishing or reserving a message.
	//
	// Example:
	//
	//	if errors.Is(err, natsqueue.ErrUnknownQueue) {
	//		return fmt.Errorf("configure the logical queue: %w", err)
	//	}
	ErrUnknownQueue = errors.New("unknown job queue")

	// ErrResourcesNotProvisioned identifies missing or incompatible stream/consumer
	// resources. Lookup authorization, connection, and cancellation failures retain
	// their native identity without this classification. Start never repairs existing resources.
	//
	// Example:
	//
	//	if errors.Is(err, natsqueue.ErrResourcesNotProvisioned) {
	//		return fmt.Errorf("provision compatible JetStream resources: %w", err)
	//	}
	ErrResourcesNotProvisioned = errors.New("JetStream job resources are not provisioned")

	// ErrInvalidHandler is returned when Consume is given a nil handler.
	// An already-canceled context takes precedence over handler validation.
	//
	// Example:
	//
	//	if errors.Is(err, natsqueue.ErrInvalidHandler) {
	//		return fmt.Errorf("supply a delivery handler: %w", err)
	//	}
	ErrInvalidHandler = errors.New("invalid job delivery handler")

	// ErrInvalidDelivery is returned when a JetStream message cannot be converted to a job delivery.
	// Decode and metadata causes remain wrapped; malformed envelopes follow terminal failure policy.
	//
	// Example:
	//
	//	if errors.Is(err, natsqueue.ErrInvalidDelivery) {
	//		return fmt.Errorf("inspect producer envelope format: %w", err)
	//	}
	ErrInvalidDelivery = errors.New("invalid JetStream job delivery")

	// ErrUnsupportedRetryDelay is returned when a retry delay is negative.
	// No settlement is attempted; zero selects immediate native redelivery.
	//
	// Example:
	//
	//	if errors.Is(err, natsqueue.ErrUnsupportedRetryDelay) {
	//		return fmt.Errorf("retry delay must not be negative: %w", err)
	//	}
	ErrUnsupportedRetryDelay = errors.New("unsupported JetStream job retry delay")

	// ErrDriverClosed is returned when an operation is attempted after Stop.
	// A stopped driver cannot be restarted; construct a new driver for recovery.
	//
	// Example:
	//
	//	if errors.Is(err, natsqueue.ErrDriverClosed) {
	//		return fmt.Errorf("replace the stopped driver: %w", err)
	//	}
	ErrDriverClosed = errors.New("JetStream job driver is closed")

	// ErrDeliverySettled is returned when a delivery is settled more than once.
	// Concurrent settlement admission also returns it without a second side effect.
	//
	// Example:
	//
	//	if errors.Is(err, natsqueue.ErrDeliverySettled) {
	//		return fmt.Errorf("settle each delivery once: %w", err)
	//	}
	ErrDeliverySettled = errors.New("job delivery already settled")

	// ErrNotStarted is returned when an operation is attempted before Start.
	// Native Connection access alone does not prepare a borrowed driver's resources.
	//
	// Example:
	//
	//	if errors.Is(err, natsqueue.ErrNotStarted) {
	//		return fmt.Errorf("register driver startup first: %w", err)
	//	}
	ErrNotStarted = errors.New("JetStream job driver is not started")

	// ErrAlreadyStarted is returned when Start is called more than once.
	// Failed startup may be retried; successful startup is registered only once.
	//
	// Example:
	//
	//	if errors.Is(err, natsqueue.ErrAlreadyStarted) {
	//		return fmt.Errorf("duplicate startup registration: %w", err)
	//	}
	ErrAlreadyStarted = errors.New("JetStream job driver is already started")
)

// messageIDLength is the number of random bytes in generated message IDs.
// Sixteen bytes provides 128 bits of collision-resistant entropy.
const messageIDLength = 16

// defaultAckWait is the native acknowledgement policy applied to omitted or
// explicitly zero AckWait. Pull expiry is controlled separately by fetchWait.
const defaultAckWait = 30 * time.Second

// minimumAckWait keeps the half-deadline heartbeat interval strictly positive.
// No arbitrary millisecond floor is imposed on otherwise valid native policy.
const minimumAckWait = 2 * time.Nanosecond

// Queue maps one application queue to a JetStream subject and durable pull consumer.
// Both strings are required and copied as values with the constructor's owned
// [Options.Queues] map. Distinct logical queues require distinct subjects and durable names.
//
// Example:
//
//	driver, err := natsqueue.New("JOBS", {
//		Queues: {
//			Queues: {
//				"emails": {Subject: "jobs.emails", Durable: "email-workers"},
//			},
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Connection()
type Queue struct {
	// Subject receives dispatched jobs for this queue.
	// It must be a literal native subject, not a wildcard filter.
	//
	// Example:
	//
	//	mapping := natsqueue.Queue{
	//		Subject: "jobs.emails",
	//		Durable: "email-workers",
	//	}
	//	_ = mapping.Subject
	Subject string

	// Durable is the durable pull consumer name for this queue.
	// It must fit native asset-name syntax and remain stable across workers.
	//
	// Example:
	//
	//	mapping := natsqueue.Queue{
	//		Subject: "jobs.emails",
	//		Durable: "email-workers",
	//	}
	//	_ = mapping.Durable
	Durable string
}

// settings is the validated state behind a [Driver]: the caller's merged
// [Options] with the required stream. Normalization fills
// every default, so a published settings value never holds a zero Batch,
// MaxAckPending, AckWait or empty URLs.
type settings struct {
	Options

	// Stream is the JetStream stream containing all configured queue subjects.
	Stream string
}

// Driver implements [queue.DispatcherDriver] and [queue.ConsumerDriver].
// It uses durable JetStream pull consumers, so concurrent workers safely compete for one queue's messages.
// Connection failures can still duplicate processing; keep handlers idempotent.
// The zero Driver is invalid: construct with New or NewFrom before use.
//
// Example:
//
//	driver, err := natsqueue.New("JOBS", {
//		Queues: {
//			Queues: {
//				"emails": {Subject: "jobs.emails", Durable: "email-workers"},
//			},
//		},
//	})
//	if err != nil {
//		return err
//	}
//	compose.Cleanup(driver.Stop)
//	compose.Startup(driver.Start)
type Driver struct {
	// stream identifies the JetStream stream that stores queued jobs.
	stream string
	// queues maps application queue names to their JetStream settings.
	queues map[string]Queue
	// failureSubject receives terminal delivery failures when configured.
	failureSubject string
	// batch limits the number of jobs requested in each pull.
	batch int
	// ackWait is the consumer acknowledgement deadline.
	ackWait time.Duration
	// config is the normalized configuration used by Start.
	config settings
	// jetStream performs the required JetStream operations; nil until Start.
	jetStream nats.JetStreamContext
	// connection is the NATS connection used by the driver; nil until Start.
	connection *nats.Conn
	// owned reports whether the driver must drain the connection on close.
	owned bool
	// mu protects connection, jetStream, and closed.
	mu sync.Mutex
	// closed reports whether Stop has already run.
	closed bool
	// logger records delivery and settlement failures.
	logger *slog.Logger
}

var _ queue.DispatcherDriver = (*Driver)(nil)
var _ queue.ConsumerDriver = (*Driver)(nil)

// NewFrom configures a JetStream job driver using conn. The caller retains
// ownership of conn and must keep it open for the driver's lifetime.
// [Driver.Start] provisions or validates JetStream resources without dialing.
// Later [Options] literals replace earlier ones field by field. A nil conn
// returns ErrInvalidConfig before any other validation. URLs and ConnectOptions
// are ignored because the borrowed conn is never reconfigured; delivery policy
// applies and [Options.Queues] is copied.
//
// Example:
//
//	driver, err := natsqueue.NewFrom(conn, "JOBS", {
//		Queues: {
//			Queues: {
//				"emails": {Subject: "jobs.emails", Durable: "emails"},
//			},
//			Batch: 4,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Connection()
func NewFrom(conn *nats.Conn, stream string, layers ...Options) (*Driver, error) {
	if conn == nil {
		return nil, fmt.Errorf("%w: nil NATS connection", ErrInvalidConfig)
	}

	config, err := normalizeConfig(settings{
		Options: options.Merge(layers),
		Stream:  stream,
	})

	if err != nil {
		return nil, err
	}

	return newDriver(conn, config), nil
}

// connect runs nats.Connect and abandons it when ctx ends first.
func connect(ctx context.Context, config settings) (*nats.Conn, error) {
	type result struct {
		// conn is the connection to return or close after cancellation.
		conn *nats.Conn
		// err records the native connection failure, if any.
		err error
	}

	results := make(chan result, 1)
	go func() {
		conn, err := nats.Connect(strings.Join(config.URLs, ","), config.ConnectOptions...)
		results <- result{
			conn: conn,
			err:  err,
		}
	}()

	select {
	case <-ctx.Done():
		go func() {
			if outcome := <-results; outcome.conn != nil {
				outcome.conn.Close()
			}
		}()

		return nil, ctx.Err()
	case outcome := <-results:
		if outcome.err != nil {
			return nil, fmt.Errorf("connect to NATS: %w", outcome.err)
		}

		return outcome.conn, nil
	}
}

// newDriver publishes completed settings around an optional native connection.
// Absence of a supplied connection selects ownership of the later Start result.
func newDriver(conn *nats.Conn, config settings) *Driver {
	return &Driver{
		stream:         config.Stream,
		queues:         config.Queues,
		failureSubject: config.FailureSubject,
		batch:          config.Batch,
		ackWait:        config.AckWait,
		config:         config,
		connection:     conn,
		owned:          conn == nil,
		logger:         driverLogger(config.Logger),
	}
}

// started returns the JetStream context or ErrNotStarted.
func (driver *Driver) started() (nats.JetStreamContext, error) {
	driver.mu.Lock()
	defer driver.mu.Unlock()

	if driver.closed {
		return nil, ErrDriverClosed
	}

	if driver.jetStream == nil {
		return nil, ErrNotStarted
	}

	return driver.jetStream, nil
}

// queue returns the configured JetStream topology for name.
func (driver *Driver) queue(name string) (Queue, error) {
	jobQueue, ok := driver.queues[name]

	if !ok {
		return Queue{}, fmt.Errorf("%w: %s", ErrUnknownQueue, name)
	}

	return jobQueue, nil
}

// Ping verifies that the NATS connection is alive and that the JetStream API
// answers. It returns [ErrNotStarted] before [Driver.Start] and
// [ErrDriverClosed] after [Driver.Stop]. It publishes no data.
// The native AccountInfo request respects cancellation and its native timeout.
//
// Example:
//
//	compose.Check("jetstream", driver.Ping)
func (driver *Driver) Ping(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	jetStream, err := driver.started()

	if err != nil {
		return err
	}

	if _, err := jetStream.AccountInfo(nats.Context(ctx)); err != nil {
		return fmt.Errorf("ping JetStream: %w", err)
	}

	return nil
}

// Stop drains the NATS connection only when the driver created it with
// [New]; a connection passed to [NewFrom] stays open. Drain flushes pending
// acknowledgements and publishes; Stop waits until the connection closes, subject
// to ctx and native DrainTimeout. Cancellation forces Close and returns the
// context error, even for an already-expired context. It does not join application
// workers: cancel and wait for Consume first. A second Stop is a no-op.
// Native drain-timeout failures remain identifiable as nats.ErrDrainTimeout.
//
// Example:
//
//	compose.Cleanup(driver.Stop)
func (driver *Driver) Stop(ctx context.Context) error {
	driver.mu.Lock()

	if driver.closed {
		driver.mu.Unlock()

		return nil
	}

	driver.closed = true
	connection := driver.connection
	driver.mu.Unlock()

	if !driver.owned || connection == nil {
		return nil
	}

	if err := natsconn.Drain(ctx, connection); err != nil {
		return fmt.Errorf("drain NATS connection: %w", err)
	}

	return nil
}

// driverLogger returns the shared configured logger or slog.Default for nil.
func driverLogger(value *slog.Logger) *slog.Logger {
	if value == nil {
		return slog.Default()
	}

	return value
}

// MessagingSystem returns "nats", the messaging.system telemetry value that
// the queue and broadcast facades report for this driver.
// It performs no I/O and enables no instrumentation by itself.
//
// Example:
//
//	slog.Info("queue transport", "system", driver.MessagingSystem())
func (driver *Driver) MessagingSystem() string {
	return "nats"
}
