package rabbitmqbroadcast

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/broadcast"
	"arkoren.dev/driver/rabbitmq/internal/amqpconn"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// rawHandler receives a complete native body without envelope validation.
// Driver.Publish encodes that body as a JSON broadcast.Message, not only Payload.
type rawHandler = func([]byte)

// ErrSubscriptionClosed reports that the broker closed a subscription, for
// example because the connection dropped. Consume returns it so the caller
// can reconnect instead of waiting forever on a dead subscription.
var ErrSubscriptionClosed = errors.New("AMQP subscription closed")

// ErrInvalidConfig reports that [New] received an invalid argument, such as a
// blank connection URL. Test for it with [errors.Is].
var ErrInvalidConfig = errors.New("invalid AMQP broadcast driver configuration")

// ErrNotStarted reports that the driver was used before Start.
var ErrNotStarted = errors.New("AMQP broadcast driver is not started")

// ErrAlreadyStarted reports that Start was called more than once.
var ErrAlreadyStarted = errors.New("AMQP broadcast driver is already started")

// Driver implements [broadcast.PublisherDriver] and
// [broadcast.ConsumerDriver] using RabbitMQ's
// AMQP protocol for publish/subscribe messaging. It uses a topic
// exchange to broadcast events to all subscribed consumers, with
// each subscriber receiving messages in their own exclusive queue.
//
// The broker maintains a single connection with one channel for
// publishing and creates individual channels for each subscriber,
// following RabbitMQ best practices for concurrent access.
//
// Wildcard patterns: '*' matches a single dot-separated word and '#'
// matches zero or more words, following AMQP topic exchange semantics.
// Queues are exclusive, ephemeral, and automatically acknowledged; publication
// confirms broker acceptance, not subscriber processing or offline retention.
//
// Example:
//
//	driver, err := rabbitmqbroadcast.New(url)
//	if err != nil {
//		return err
//	}
//	_ = broadcast.NewPublisher(driver)
type Driver struct {
	// conn is the shared AMQP connection used for all operations.
	conn *amqp091.Connection

	// pubCh is the dedicated channel for publishing messages.
	pubCh *amqp091.Channel

	// exchange is the name of the topic exchange where events are published.
	exchange string

	// url is the connection string [New] dials; empty when the connection is
	// caller-owned.
	url string

	// owned reports whether Stop must close conn.
	owned bool
	// abort closes the owned socket without a broker RPC; nil for NewFrom.
	abort func() error

	// config holds the settings used by Start to connect.
	config Options

	// mu protects conn, pubCh, and concurrent use of the publish channel.
	mu sync.Mutex
	// publishGate serializes publisher-channel use with cancelable admission,
	// separately from lifecycle state and Stop's connection release.
	publishGate chan struct{}
	// closed rejects further operations once Stop has released the driver.
	closed bool

	// logger records handler errors and recovered panics without attaching bodies.
	logger *slog.Logger
}

var _ broadcast.PublisherDriver = (*Driver)(nil)
var _ broadcast.ConsumerDriver = (*Driver)(nil)

// Connection returns the shared native connection without transferring ownership.
// New returns nil until successful Start; NewFrom exposes the supplied connection
// immediately. The pointer remains available after Stop; an owned connection is
// then closed, while a borrowed connection still belongs to its caller.
// Native operations bypass the driver's envelope and lifecycle protections.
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

	return driver.conn
}

// DefaultAMQPExchange is the default name for the topic exchange
// used by Driver when no custom exchange is specified.
const DefaultAMQPExchange = "arkoren:events"

// New returns a Driver that owns its future connection. url is the AMQP
// connection string in the format amqp://username:password@host:port/vhost.
// It has no safe default, so it is a required positional argument rather than
// an [Options] field.
//
// WARNING: url typically contains credentials and is kept as a plain string
// for the lifetime of the driver. Use TLS (amqps://) to protect them in
// transit, load the URL from the environment or a secret manager rather than
// hard-coding it, and prefer short-lived credentials where the broker
// supports them.
//
// New returns an error wrapping [ErrInvalidConfig] that names URL when url is
// blank. It performs no network IO: call [Driver.Start] to dial RabbitMQ,
// open the publish channel, and declare the exchange. If no exchange name is
// specified, DefaultAMQPExchange is used.
//
// Example:
//
//	driver, err := rabbitmqbroadcast.New("amqp://guest:guest@localhost:5672/", {
//		Exchange: "myapp:events",
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Connection()
func New(url string, layers ...Options) (*Driver, error) {
	config := options.Merge(layers)

	if strings.TrimSpace(url) == "" {
		return nil, fmt.Errorf("%w: URL is required", ErrInvalidConfig)
	}

	config.Exchange = amqpExchange(config)

	driver := newDriver(nil, config)
	driver.url = url

	return driver, nil
}

// NewFrom returns a Driver that uses an existing AMQP connection. Start opens
// the publish channel and declares the topic exchange, which is idempotent when
// the exchange already exists with matching configuration. The caller retains
// ownership of conn.
// Later [Options] literals replace earlier ones field by field.
//
// Example:
//
//	driver, err := rabbitmqbroadcast.NewFrom(conn, {
//		Exchange: "billing.events",
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Connection()
func NewFrom(conn *amqp091.Connection, layers ...Options) (*Driver, error) {
	if conn == nil {
		return nil, errors.New("nil AMQP connection")
	}

	return newDriver(conn, options.Merge(layers)), nil
}

// newDriver publishes detached policy around an optional borrowed connection.
// Without a supplied connection, Start acquires one owned socket.
func newDriver(conn *amqp091.Connection, config Options) *Driver {
	return &Driver{
		conn:        conn,
		exchange:    amqpExchange(config),
		owned:       conn == nil,
		config:      config,
		logger:      brokerLogger(config.Logger),
		publishGate: make(chan struct{}, 1),
	}
}

// Start dials RabbitMQ when the driver owns its connection, opens the
// publisher channel in confirm mode, and declares the event exchange.
// Cancellation covers owned TLS/AMQP negotiation and topology RPCs by closing
// the socket. Borrowed RPCs require a responsive peer or caller-managed close.
// Serialize Start and Stop through the application lifecycle.
//
// Example:
//
//	if err := driver.Start(ctx); err != nil {
//		return fmt.Errorf("start broadcasts: %w", err)
//	}
func (driver *Driver) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	driver.mu.Lock()
	defer driver.mu.Unlock()

	if driver.closed {
		return ErrNotStarted
	}

	if driver.pubCh != nil {
		return ErrAlreadyStarted
	}

	conn := driver.conn
	dialed := false

	if conn == nil {
		var err error
		conn, driver.abort, err = amqpconn.Dial(ctx, driver.url)

		if err != nil {
			return err
		}

		dialed = true
	}

	var pubCh *amqp091.Channel
	err := amqpconn.Run(ctx, driver.abort, func() error {
		var err error
		pubCh, err = openPublisherChannel(conn, driver.exchange)

		return err
	})

	if err != nil {
		if dialed {
			// Startup already failed; closing the new connection is best-effort cleanup.
			_ = amqpconn.Close(ctx, conn, driver.abort)
		}

		return err
	}

	driver.conn = conn
	driver.pubCh = pubCh

	return nil
}

// connection returns the AMQP connection or ErrNotStarted.
func (driver *Driver) connection() (*amqp091.Connection, error) {
	driver.mu.Lock()
	defer driver.mu.Unlock()

	if driver.closed || driver.pubCh == nil {
		return nil, ErrNotStarted
	}

	return driver.conn, nil
}

// brokerLogger retains an explicit logger or resolves slog.Default() once at
// construction. Nil does not silence handler failures or recovered panics.
func brokerLogger(value *slog.Logger) *slog.Logger {
	if value == nil {
		return slog.Default()
	}

	return value
}

// Ping opens and closes a fresh native channel without publishing an event.
// Cancellation interrupts an owned connection and every channel sharing it.
// With NewFrom, native RPCs require a responsive peer or caller-managed socket
// deadlines/connection close: the driver never closes a borrowed connection.
//
// Example:
//
//	if err := driver.Ping(ctx); err != nil {
//		return fmt.Errorf("RabbitMQ readiness: %w", err)
//	}
func (driver *Driver) Ping(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	conn, err := driver.connection()

	if err != nil {
		return err
	}

	return amqpconn.Run(ctx, driver.abort, func() error {
		ch, err := conn.Channel()

		if err != nil {
			return err
		}

		return ch.Close()
	})
}

// Stop closes admission and releases an owned connection before any
// publisher-channel close handshake. It does not wait for handler execution or
// broker confirmations. Graceful close permits at most five seconds or ctx's
// earlier end; cancellation still closes the socket and returns the context
// error. NewFrom closes only the publisher channel, whose non-cancelable SDK
// close RPC requires a responsive peer or caller-managed connection close.
// Repeated Stop calls return nil; the driver cannot be restarted afterward.
// Serialize Stop with Start.
//
// Example:
//
//	if err := driver.Stop(ctx); err != nil {
//		return fmt.Errorf("release broadcasts: %w", err)
//	}
func (driver *Driver) Stop(ctx context.Context) error {
	driver.mu.Lock()

	if driver.closed {
		driver.mu.Unlock()

		return nil
	}

	driver.closed = true
	conn := driver.conn
	pubCh := driver.pubCh
	abort := driver.abort
	driver.mu.Unlock()

	if driver.owned && conn != nil {
		return amqpconn.Close(ctx, conn, abort)
	}

	if pubCh != nil {
		return pubCh.Close()
	}

	return nil
}

// MessagingSystem returns "rabbitmq", the messaging.system telemetry value that
// the queue and broadcast facades report for this driver.
func (driver *Driver) MessagingSystem() string {
	return "rabbitmq"
}
