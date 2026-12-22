package rabbitmqqueue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"time"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/queue"
	"arkoren.dev/driver/rabbitmq/internal/amqpconn"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

const (
	// DefaultExchange is the durable direct exchange used for Arkoren jobs.
	DefaultExchange = "arkoren:jobs"
	// defaultPrefetch limits each consumer to one unsettled message.
	defaultPrefetch = 1
	// defaultRetryDelay postpones retries by one second when no delay is supplied.
	defaultRetryDelay = time.Second
	// attemptHeader stores the delivery attempt count in AMQP message headers.
	attemptHeader = "arkoren-attempt"
)

var (
	// ErrInvalidConfig is returned when connection settings or [Options] cannot
	// safely define a job driver. Constructors wrap it with the invalid setting;
	// callers can use errors.Is to distinguish configuration from network failures.
	//
	// Example:
	//
	// 	if errors.Is(err, rabbitmqqueue.ErrInvalidConfig) {
	// 		return fmt.Errorf("configure RabbitMQ jobs: %w", err)
	// 	}
	ErrInvalidConfig = errors.New("invalid AMQP job driver configuration")

	// ErrUnknownQueue is returned when an application queue has no configured topology.
	ErrUnknownQueue = errors.New("unknown job queue")

	// ErrInvalidHandler is returned when Consume is given a nil handler.
	ErrInvalidHandler = errors.New("invalid job delivery handler")

	// ErrInvalidDelivery is returned when an AMQP delivery cannot be settled or decoded.
	ErrInvalidDelivery = errors.New("invalid AMQP job delivery")

	// ErrDeliverySettled is returned when a delivery is settled more than once.
	ErrDeliverySettled = errors.New("job delivery already settled")

	// ErrDriverClosed is returned when an operation is attempted after Stop.
	ErrDriverClosed = errors.New("AMQP job driver is closed")

	// ErrNotStarted is returned when an operation is attempted before Start.
	ErrNotStarted = errors.New("AMQP job driver is not started")

	// ErrAlreadyStarted is returned when Start is called more than once.
	ErrAlreadyStarted = errors.New("AMQP job driver is already started")

	// ErrPublishNotConfirmed reports a negative confirmation or an unroutable
	// mandatory publication. The source delivery of a retry or failure transfer
	// remains unsettled; a positive confirmation alone is not routing evidence.
	//
	// Example:
	//
	//	if errors.Is(err, rabbitmqqueue.ErrPublishNotConfirmed) {
	//		return fmt.Errorf("check RabbitMQ bindings: %w", err)
	//	}
	ErrPublishNotConfirmed = errors.New("AMQP job publish was not confirmed")

	// ErrUnsupportedRetryDelay is returned when a retry delay exceeds the configured bound.
	ErrUnsupportedRetryDelay = errors.New("unsupported AMQP job retry delay")
)

// Queue maps a logical application queue to a fixed broker queue and routing key.
// Neither value is read from untrusted job message data. Both must be nonblank
// and unique within the map supplied to New or NewFrom.
//
// Example:
//
//	queues := map[string]rabbitmqqueue.Queue{
//		"emails": {
//			Name:       "jobs.emails",
//			RoutingKey: "emails",
//		},
//	}
//	driver, err := rabbitmqqueue.New(url, queues)
//	if err != nil {
//		return err
//	}
//	_ = driver
type Queue struct {
	// Name is the durable RabbitMQ queue name.
	// Example: Queue{Name: "jobs.emails", RoutingKey: "emails"}.
	Name string

	// RoutingKey binds Name to the exchange set with Options.Exchange.
	// For example, Queue{Name: "jobs.email", RoutingKey: "email"} binds that
	// broker queue with the application routing key "email".
	RoutingKey string
}

// settings is the validated state behind a [Driver]: the caller's merged
// [Options] with the required queue topology. Normalization fills every
// default, so a published settings value never holds an empty Exchange or a
// zero Prefetch or RetryDelay.
type settings struct {
	Options

	// Queues maps trusted logical application queue names to RabbitMQ topology.
	Queues map[string]Queue
}

// Driver implements [queue.DispatcherDriver] and [queue.ConsumerDriver]
// with durable RabbitMQ work queues. Dispatch returns only after RabbitMQ publisher
// confirms the persistent publish. It does not confirm that a worker processed it.
//
// Each Consume call opens its own channel, so multiple consumers safely compete for
// messages on the same durable queue.
// Broker queue types, retention, replication, and protected dead-letter forwarding
// remain operational prerequisites, not guarantees established by this type.
//
// Example:
//
//	driver, err := rabbitmqqueue.New(url, {
//		"emails": {
//			Name:       "jobs.emails",
//			RoutingKey: "emails",
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = queue.NewDispatcher(driver)
type Driver struct {
	// connection is shared by publishing and per-consumer channels.
	connection *amqp091.Connection
	// publisher is the reusable, confirmation-enabled publishing channel.
	publisher *amqp091.Channel
	// config contains the completed, detached construction settings.
	config settings
	// url is retained for the deferred connection opened by Start.
	url string
	// owned determines whether Stop closes the native connection.
	owned bool
	// abort closes the owned socket without a broker RPC; nil for NewFrom.
	abort func() error

	// mu protects connection lifecycle state, never broker confirmation waits.
	mu sync.Mutex
	// publishGate permits one in-flight publish so basic.return, which has no
	// delivery tag, can be paired with its corresponding confirmation.
	publishGate chan struct{}
	// returns buffers the sole outstanding mandatory publication's return.
	returns <-chan amqp091.Return
	// pending retains a canceled caller's confirmation until the next publish
	// can drain its outcome; a late return must never fail a different job.
	pending *amqp091.DeferredConfirmation
	// closed prevents operations after Stop releases driver resources.
	closed bool
	// logger reports handler and settlement errors without attaching job bodies.
	logger *slog.Logger
}

var _ queue.DispatcherDriver = (*Driver)(nil)
var _ queue.ConsumerDriver = (*Driver)(nil)

// Connection returns the shared native connection without transferring ownership.
// New returns nil until successful Start; NewFrom exposes its supplied connection
// immediately. The pointer remains available after Stop; an owned connection is
// then closed, while a borrowed connection still belongs to its caller.
// Native operations bypass the driver's routing and lifecycle protections.
//
// Example:
//
//	connection := driver.Connection()
//	if connection != nil && connection.IsClosed() {
//		return errors.New("RabbitMQ connection is closed")
//	}
func (driver *Driver) Connection() *amqp091.Connection {
	driver.mu.Lock()
	defer driver.mu.Unlock()

	return driver.connection
}

// New rejects a blank url, validates queues and optional policy, and returns a
// driver that owns its future connection. url is the AMQP connection string, for example
// amqp://user:password@host:5672/vhost; it has no safe default, so it is a
// required positional argument. queues is a nonempty trusted routing map with
// unique broker queue names and routing keys, copied at construction and
// again at publication. It has no environment fallback or default topology.
// The URL typically carries credentials: prefer amqps:// and load it from a
// secret manager.
//
// New returns an error wrapping [ErrInvalidConfig] that names URL when url is
// blank, and one for invalid merged settings. Later [Options] literals replace
// earlier ones field by field. It performs no network IO:
// call [Driver.Start] to dial RabbitMQ, declare the durable topology, and
// enable publisher confirms. [Driver.Stop] releases the
// connection.
//
// Example:
//
//	driver, err := rabbitmqqueue.New("amqp://guest:guest@localhost:5672/", map[string]rabbitmqqueue.Queue{
//		"default": {
//			Name:       "jobs",
//			RoutingKey: "jobs",
//		},
//	})
//	if err != nil {
//		return err
//	}
//	return driver.Start(ctx)
func New(url string, queues map[string]Queue, layers ...Options) (*Driver, error) {
	config := settings{
		Options: options.Merge(layers),
		Queues:  maps.Clone(queues),
	}

	if strings.TrimSpace(url) == "" {
		return nil, fmt.Errorf("%w: URL is required", ErrInvalidConfig)
	}

	config, err := normalizeConfig(config)

	if err != nil {
		return nil, err
	}

	driver := newDriver(config, nil)
	driver.url = url

	return driver, nil
}

// NewFrom returns a driver that uses connection. The caller retains ownership of
// connection: [Driver.Stop] closes only the driver's publish channel, not the
// supplied connection. The caller must keep it open for the driver's lifetime.
// queues is the required trusted routing map, with the same ownership and
// validation rules as New. It cannot be supplied through [Options].
// All [Options] settings apply as with [New]. Construction performs no network I/O; the
// topology is declared by [Driver.Start], which does not dial.
//
// NewFrom returns nil and an error wrapping [ErrInvalidConfig] for a nil
// connection, invalid configuration, or enabled SDK automatic recovery. Recovery
// reuses channel objects and delivery tags, allowing an old delivery to settle a
// different job after reconnection. Rejection neither closes connection nor
// changes its recovery configuration. The caller must not enable recovery or
// reconnect this connection in place while the driver uses it. Instead, cancel
// and wait for consumers, stop the driver, then create a new driver with [New]
// or a fresh non-recovering connection. Keep job handlers idempotent because
// reconnecting can still cause redelivery.
//
// Example:
//
//	driver, err := rabbitmqqueue.NewFrom(connection, map[string]rabbitmqqueue.Queue{
//		"emails": {
//			Name:       "app.emails",
//			RoutingKey: "emails",
//		},
//	})
//	if err != nil {
//		return err
//	}
//	return driver.Start(ctx)
func NewFrom(connection *amqp091.Connection, queues map[string]Queue, layers ...Options) (*Driver, error) {
	config, err := normalizeConfig(settings{
		Options: options.Merge(layers),
		Queues:  maps.Clone(queues),
	})

	if err != nil {
		return nil, err
	}

	if connection == nil {
		return nil, fmt.Errorf("%w: nil connection", ErrInvalidConfig)
	}

	if connection.IsRecoveryEnabled() {
		return nil, fmt.Errorf("%w: connection automatic recovery is unsupported", ErrInvalidConfig)
	}

	return newDriver(config, connection), nil
}

// newDriver publishes detached routing and policy around an optional borrowed
// connection. Without a supplied connection, Start acquires one owned socket.
func newDriver(config settings, connection *amqp091.Connection) *Driver {
	return &Driver{
		connection:  connection,
		config:      config,
		owned:       connection == nil,
		logger:      driverLogger(config.Logger),
		publishGate: make(chan struct{}, 1),
	}
}

// Start dials RabbitMQ when the driver owns its connection, opens the publisher
// channel, declares the configured topology, and enables publisher confirms.
// Cancellation during owned setup closes the socket. Borrowed setup requires a
// responsive peer or caller-managed connection close; the SDK RPCs lack context.
// Serialize Start and Stop through the application lifecycle.
//
// Example:
//
//	if err := driver.Start(ctx); err != nil {
//		return fmt.Errorf("start job transport: %w", err)
//	}
func (driver *Driver) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	driver.mu.Lock()
	defer driver.mu.Unlock()

	if driver.closed {
		return ErrDriverClosed
	}

	if driver.publisher != nil {
		return ErrAlreadyStarted
	}

	connection := driver.connection
	dialed := false

	if connection == nil {
		var err error
		connection, driver.abort, err = amqpconn.Dial(ctx, driver.url)

		if err != nil {
			return err
		}

		dialed = true
	}

	var publisher *amqp091.Channel
	err := amqpconn.Run(ctx, driver.abort, func() error {
		var err error
		publisher, err = openPublisher(connection, driver.config)

		return err
	})

	if err != nil {
		if dialed {
			// Startup already failed; closing the new connection is best-effort cleanup.
			_ = amqpconn.Close(ctx, connection, driver.abort)
		}

		return err
	}

	driver.connection = connection
	driver.publisher = publisher
	driver.returns = publisher.NotifyReturn(make(chan amqp091.Return, 1))

	return nil
}

// driverLogger retains an explicit logger or resolves slog.Default() once at
// construction. It does not silence delivery failures when Logger is nil.
func driverLogger(value *slog.Logger) *slog.Logger {
	if value == nil {
		return slog.Default()
	}

	return value
}

// Ping opens and closes a fresh channel without publishing data. Cancellation
// interrupts an owned connection, including its other channels. With NewFrom,
// the caller must bound native RPCs through transport deadlines or connection
// close; this method never closes a borrowed connection to enforce ctx.
//
// Example:
//
//	if err := driver.Ping(ctx); err != nil {
//		return fmt.Errorf("RabbitMQ readiness: %w", err)
//	}
func (driver *Driver) Ping(ctx context.Context) error {
	driver.mu.Lock()
	abort := driver.abort
	driver.mu.Unlock()

	return amqpconn.Run(ctx, abort, func() error {
		channel, err := driver.consumerChannel()

		if err != nil {
			return err
		}

		return channel.Close()
	})
}

// Stop prevents further operations and releases the owned connection directly,
// without first waiting for a publisher-channel close or a pending confirmation.
// Graceful connection close permits at most five seconds or ctx's earlier end;
// cancellation, including an already-expired ctx, still closes the owned socket
// and returns the context error. It does not wait for job handlers.
// NewFrom closes only the publisher channel; the caller must bound an
// unresponsive borrowed channel-close RPC. Cancel and join consumers first.
// A second Stop returns ErrDriverClosed. Serialize Stop with Start.
//
// Example:
//
//	if err := driver.Stop(ctx); err != nil {
//		return fmt.Errorf("release RabbitMQ jobs: %w", err)
//	}
func (driver *Driver) Stop(ctx context.Context) error {
	driver.mu.Lock()

	if driver.closed {
		driver.mu.Unlock()

		return ErrDriverClosed
	}

	driver.closed = true
	publisher := driver.publisher
	connection := driver.connection
	owned := driver.owned
	abort := driver.abort
	driver.mu.Unlock()

	if owned && connection != nil {
		return amqpconn.Close(ctx, connection, abort)
	}

	if publisher != nil {
		return publisher.Close()
	}

	return nil
}

// MessagingSystem returns "rabbitmq", the messaging.system telemetry value that
// the queue and broadcast facades report for this driver.
func (driver *Driver) MessagingSystem() string {
	return "rabbitmq"
}
