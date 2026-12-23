// Package broker owns MQTT routing, subscription transitions, and lifecycle
// admission. All mutable native-manager and handler state has one owner here.
package broker

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"arkoren.dev/core/service/broadcast"
	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
)

// rawHandler receives uninterpreted bytes through the public Subscribe API.
// Envelope validation belongs to Consume, not to raw subscribers.
type rawHandler = func([]byte)

// topicHandler retains the actual MQTT publication topic alongside its bytes.
// Consume uses this transport identity before handing an envelope to core.
type topicHandler = func(string, []byte)

// defaultMaxConcurrentDeliveries bounds concurrent handler invocations.
const defaultMaxConcurrentDeliveries = 1024

// Driver implements [broadcast.PublisherDriver] and
// [broadcast.ConsumerDriver] using MQTT v5
// protocol for publish/subscribe messaging. It uses the Eclipse
// Paho Go client with automatic reconnection support. New uses clean sessions;
// NewFrom preserves the native manager's session configuration.
//
// Event names are automatically converted to MQTT topic format
// where dots become slashes and asterisks become plus signs for
// single-level wildcard matching. Hash symbols remain unchanged
// for multi-level wildcards.
//
// The broker supports fan-out messaging where multiple handlers
// can subscribe to the same topic and all will receive messages.
//
// Wildcard patterns: dots are converted to MQTT '/' separators, '*' is
// converted to MQTT '+' (single-level), and '#' matches multiple levels
// (must be the last token).
//
// New owns a clean, nonpersistent MQTT session; NewFrom borrows the caller's
// native session and its policy. Stop is terminal in both cases. The zero value
// is not usable; construct drivers with New or NewFrom. Delivery limits and
// acknowledgement behavior are described by HandlePublish and Subscribe.
//
// Example:
//
//	driver, err := mqttbroadcast.New({
//		URLs: {"mqtt://localhost:1883"},
//	})
//	if err != nil {
//		return err
//	}
//	publisher := broadcast.NewPublisher(driver)
//	_ = publisher // Start the driver and register Stop with its lifecycle owner.
type Driver struct {
	// lifecycle serializes route admission with Stop so no WaitGroup work is
	// added after shutdown begins waiting.
	lifecycle sync.Mutex
	// closed reports whether Stop has stopped delivery admission.
	closed bool

	// client is the autopaho connection manager with auto-reconnection. It is
	// nil until Start (or SetClient) and is guarded by lifecycle.
	client *autopaho.ConnectionManager
	// owned reports whether the driver creates client in Start and must
	// disconnect it in Stop.
	owned bool
	// clientConfig is the connection configuration Start passes to autopaho.
	clientConfig autopaho.ClientConfig
	// cancel stops the connection manager's internal context; it is set by
	// Start and called by Stop.
	cancel context.CancelFunc

	// qos is the quality of service level for publish and subscribe.
	qos byte

	// mu protects the handlers and subscriptions maps during
	// concurrent access.
	mu sync.RWMutex
	// subscriptionGate serializes broker requests with local subscription changes.
	// It is never held by delivery callbacks, which use mu only for snapshots.
	subscriptionGate chan struct{}

	// handlers stores topic-aware callbacks keyed by subscription topic and
	// handler ID. Raw subscribers and envelope consumers share these refcounts.
	handlers map[string]map[string]topicHandler

	// subscriptions tracks active MQTT broker subscriptions
	// by topic to enable proper cleanup and unsubscribe.
	subscriptions map[string]bool

	// nextID generates unique handler identifiers for
	// proper unsubscribe behavior.
	nextID atomic.Uint64

	// sem limits the number of concurrent delivery goroutines
	// to prevent resource exhaustion under high throughput.
	sem chan struct{}

	// work tracks admitted handler deliveries and reconnect restoration so Stop
	// can wait without allowing new work to race its Wait call.
	work sync.WaitGroup

	// logger records recovered handler panics and failed reconnect subscriptions.
	logger *slog.Logger
}

// ErrNotStarted reports that no connection manager is attached. New attaches
// one in Start; NewFrom(nil) requires SetClient after native hook configuration.
//
// Example:
//
//	if err := driver.Ping(ctx); errors.Is(err, mqttbroadcast.ErrNotStarted) {
//		return err // Start or attach the native manager before readiness checks.
//	}
var ErrNotStarted = errors.New("MQTT broadcast driver is not started")

// ErrAlreadyStarted reports a repeated Start on an owned, already-started
// manager. Borrowed managers have a no-op Start while the driver remains open.
//
// Example:
//
//	if err := driver.Start(ctx); err != nil {
//		if errors.Is(err, mqttbroadcast.ErrAlreadyStarted) {
//			return err // Register startup once with the acquiring owner.
//		}
//		return err
//	}
var ErrAlreadyStarted = errors.New("MQTT broadcast driver is already started")

var _ broadcast.PublisherDriver = (*Driver)(nil)
var _ broadcast.ConsumerDriver = (*Driver)(nil)

// Config is the resolved transport policy the public mqttbroadcast constructors
// pass to [New] and [NewFrom]: QoS level, keepalive and authentication. The
// broker URLs are a separate required argument. Unlike mqttbroadcast.Options,
// every field here means exactly what it says: the zero QoS is QoS 0 and the
// zero KeepAlive requests the default interval. The public constructors map their
// zero-is-default literal onto it, so a zero Options never selects QoS 0.
//
// WARNING: Credential fields (Username, Password) are stored
// as plain strings in memory for the lifetime of this struct.
// Callers should:
//  1. Always use TLS (mqtts:// URLs) to protect credentials
//     in transit.
//  2. Load credentials from environment variables or a secret
//     manager rather than hard-coding them.
//  3. Consider short-lived or certificate-based credentials
//     where the broker supports them.
type Config struct {
	// QoS specifies the MQTT quality of service level: 0 (at most once),
	// 1 (at least once), or 2 (exactly once). The zero value is QoS 0.
	QoS byte

	// Username is optional broker authentication data, empty by default.
	// Formatting preserves it; do not treat Config as safe for personal data.
	Username string

	// Password is optional broker authentication data, empty by default.
	// Formatting redacts nonempty passwords, but direct field access does not.
	Password string

	// KeepAlive is the maximum interval between outbound MQTT control packets.
	// Zero selects 30 seconds; negative disables keepalive. Positive values must
	// be whole seconds in the range 1 second through 65535 seconds, inclusive.
	// This is the CONNECT request; a broker can override it in CONNACK.
	KeepAlive time.Duration

	// Logger records recovered handler panics and reconnect subscription errors.
	// Nil selects slog.Default() at construction; the logger remains shared.
	Logger *slog.Logger
}

// DefaultMQTTQoS is the level the public constructors select when the caller
// leaves QoS unset: at least once.
const DefaultMQTTQoS byte = 1

// DefaultMQTTKeepAlive is the default keep-alive interval in
// duration units used to maintain the MQTT connection. A zero setting
// restores this interval; a negative interval disables keepalive.
const DefaultMQTTKeepAlive time.Duration = 30 * time.Second

// New creates a Driver that connects to the MQTT brokers at urls, using the
// resolved transport policy for QoS level and authentication. Each URL has the form
// mqtt://host:port, or mqtts://host:port for TLS; several URLs enable
// automatic failover between brokers. The URLs have no safe default, so they
// are a required positional argument rather than a [Config] field.
//
// New rejects empty URLs, unsupported schemes, missing hosts, invalid ports,
// invalid QoS, URL userinfo, and unrepresentable keepalive durations without
// echoing credentials. MQTT/TCP/TLS URLs require a port and no path or query; ws/wss
// URLs may use their default ports and preserve paths and queries. No URL may
// contain a fragment. It performs no network IO: call [Driver.Start] to
// connect. The driver uses clean sessions and automatic reconnection.
//
// Example:
//
//	driver, err := mqttbroadcast.New({
//		URLs: {"mqtt://localhost:1883"},
//		QoS:  1,
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Client()
func New(urls []string, config Config) (*Driver, error) {
	urls = slices.Clone(urls)

	if len(urls) == 0 {
		return nil, errors.New("MQTT URLs are required")
	}

	broker, clientConfig, err := mqttClientConfig(urls, config)

	if err != nil {
		return nil, err
	}

	broker.clientConfig = clientConfig
	broker.owned = true

	return broker, nil
}

// NewFrom borrows an autopaho manager without lifecycle I/O or changing its
// session, authentication, keepalive, TLS, native loggers, or reconnect policy.
// Only QoS and Logger apply. QoS defaults to 1; invalid levels are reported by
// Publish or Subscribe before contacting Paho because NewFrom returns no error.
// Stop clears this driver's registrations and attempts to unsubscribe its filters
// but never disconnects client. The native owner must disconnect after consumers
// and the driver stop. Avoid sharing the driver's filters with other native users.
//
// Install receive and connection hooks in ClientConfig before creating the
// manager: ConnectionManager has no setter for OnConnectionUp. Stage with nil,
// configure both HandlePublish and HandleConnectionUp, then attach the borrowed
// manager once with SetClient. Preserve existing native hooks when composing
// these callbacks; the example starts from a fresh native configuration.
//
// Example:
//
//	driver := mqttbroadcast.NewFrom(nil)
//	config := autopaho.ClientConfig{
//		ServerUrls: {
//			{
//				Scheme: "mqtt",
//				Host:   "localhost:1883",
//			},
//		},
//		OnConnectionUp: driver.HandleConnectionUp,
//		ClientConfig: paho.ClientConfig{
//			OnPublishReceived: {
//				driver.HandlePublish,
//			},
//		},
//	}
//	manager, err := autopaho.NewConnection(ctx, config)
//	if err != nil {
//		return err
//	}
//	driver.SetClient(manager)
//	runErr := broadcast.NewConsumer(driver).Run(ctx)
//	cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
//	defer cancel()
//	return errors.Join(runErr, driver.Stop(cleanup), manager.Disconnect(cleanup))
func NewFrom(client *autopaho.ConnectionManager, config Config) *Driver {
	driver := newMQTTBroker(config.QoS, config.Logger)
	driver.SetClient(client)

	return driver
}

// SetClient attaches the borrowed manager after configuring native callbacks.
// Use it once on a staged NewFrom(nil), before Publish, Subscribe, or Consume.
// It does not transfer ownership, install hooks, or reopen a stopped driver.
// Replacing a live manager or using SetClient on New's owned driver is unsupported.
//
// Example:
//
//	driver := mqttbroadcast.NewFrom(nil)
//	config := autopaho.ClientConfig{
//		ServerUrls: {
//			{
//				Scheme: "mqtt",
//				Host:   "localhost:1883",
//			},
//		},
//		OnConnectionUp: driver.HandleConnectionUp,
//		ClientConfig: paho.ClientConfig{
//			OnPublishReceived: {
//				driver.HandlePublish,
//			},
//		},
//	}
//	manager, err := autopaho.NewConnection(ctx, config)
//	if err != nil {
//		return err
//	}
//	driver.SetClient(manager)
//	// The native owner disconnects manager after driver.Stop.
func (driver *Driver) SetClient(client *autopaho.ConnectionManager) {
	driver.lifecycle.Lock()
	defer driver.lifecycle.Unlock()

	driver.client = client
}

// brokerLogger resolves nil to slog.Default() when the driver is constructed.
// The selected logger remains shared; it does not configure Paho's own logging.
func brokerLogger(value *slog.Logger) *slog.Logger {
	if value == nil {
		return slog.Default()
	}

	return value
}

// logError records a broker error through its configured logger.
func (driver *Driver) logError(message string, args ...any) {
	brokerLogger(driver.logger).Error(message, args...) //nolint:sloglint // MQTT router callbacks carry no context
}

// Publish encodes message as a broadcast envelope and publishes it on the MQTT
// topic derived from its concrete name. It rejects an already canceled context
// before encoding or contacting Paho. QoS 1 and 2 wait for the protocol result;
// a failure reason is an error even when Paho returns no error. Success does not
// confirm application processing, and a timeout does not prove nondelivery.
//
// Example:
//
//	err := driver.Publish(ctx, broadcast.Message{
//		Name: "sensors.temperature",
//		Payload: []byte(`21`),
//	})
//	if err != nil {
//		return err
//	}
func (driver *Driver) Publish(ctx context.Context, message broadcast.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := broadcast.ValidateName(message.Name); err != nil {
		return err
	}

	if err := validateQoS(driver.qos); err != nil {
		return err
	}

	payload, err := json.Marshal(message)

	if err != nil {
		return err
	}

	client, err := driver.connection()

	if err != nil {
		return err
	}

	topic := convertTopic(message.Name)

	response, err := client.Publish(ctx, &paho.Publish{
		Topic:   topic,
		QoS:     driver.qos,
		Payload: payload,
		Properties: &paho.PublishProperties{
			ContentType: "application/octet-stream",
		},
	})

	if err != nil {
		return err
	}

	if response.ReasonCode >= 0x80 {
		return fmt.Errorf("MQTT publish rejected with reason code 0x%02x", response.ReasonCode)
	}

	return nil
}

// Ping waits for an available connection or ctx cancellation, without issuing a
// broker PING request. It rejects a stopped driver or missing native manager.
// Availability does not establish that consumer subscriptions are ready.
//
// Example:
//
//	if err := driver.Ping(ctx); err != nil {
//		return err
//	}
func (driver *Driver) Ping(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	client, err := driver.connection()

	if err != nil {
		return err
	}

	return client.AwaitConnection(ctx)
}

// Stop permanently closes admission and waits for admitted deliveries and
// reconnect tasks until ctx ends. It always clears local registrations and
// attempts subscription release, even after a drain timeout. New's manager is
// canceled and disconnected; NewFrom's manager stays connected and only this driver's
// topic filters are unsubscribed. Do not share the same filters with native
// users: MQTT subscriptions belong to the client, not to individual callbacks.
//
// Borrowed-client unsubscription has a separate ten-second acknowledgement
// timeout, even for an expired ctx. Cleanup serializes with subscription RPCs;
// neither ctx nor Stop can forcibly interrupt arbitrary native I/O or handlers.
// Errors from draining and cleanup are joined. Call the native owner afterward
// if failed unsubscription requires closing its session. Cancel Consume contexts
// separately: Stop does not end their context-waiting loops.
//
// Example:
//
//	cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
//	defer cancel()
//	if err := driver.Stop(cleanup); err != nil {
//		return err
//	}
func (driver *Driver) Stop(ctx context.Context) error {
	driver.lifecycle.Lock()
	driver.closed = true
	client := driver.client
	cancel := driver.cancel
	driver.lifecycle.Unlock()

	waitErr := waitGroupContext(ctx, &driver.work)

	if cancel != nil {
		cancel()
	}

	cleanupErr := driver.releaseSubscriptions(ctx)

	if driver.owned && client != nil {
		cleanupErr = errors.Join(cleanupErr, client.Disconnect(ctx))
	}

	return errors.Join(waitErr, cleanupErr)
}

// releaseSubscriptions detaches local callbacks even if broker cleanup fails.
// Serialization includes pending subscribe, unsubscribe, and reconnect requests,
// so no earlier operation can repopulate the maps after this method completes.
func (driver *Driver) releaseSubscriptions(ctx context.Context) error {
	driver.subscriptionGate <- struct{}{}
	defer func() {
		<-driver.subscriptionGate
	}()

	driver.mu.Lock()
	topics := make([]string, 0, len(driver.subscriptions))

	for topic := range driver.subscriptions {
		topics = append(topics, topic)
	}

	clear(driver.handlers)
	clear(driver.subscriptions)
	driver.mu.Unlock()

	if driver.owned {
		return nil
	}

	return driver.unsubscribeTopics(ctx, topics)
}

// waitGroupContext waits for admitted work, returning a preexisting context error
// without starting a waiter. Later cancellation stops only this wait; the waiter
// and callbacks finish when the group completes, not by forcibly stopping work.
func waitGroupContext(ctx context.Context, group *sync.WaitGroup) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	done := make(chan struct{})

	go func() {
		group.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// MessagingSystem returns "mqtt", the messaging.system telemetry value that
// the broadcast facades report for this driver. Native operations bypass facade
// telemetry; this method emits no metrics or events itself.
//
// Example:
//
//	driver := mqttbroadcast.NewFrom(nil)
//	if driver.MessagingSystem() != "mqtt" {
//		return errors.New("unexpected broadcast transport")
//	}
func (driver *Driver) MessagingSystem() string {
	return "mqtt"
}

// Client returns the shared manager without transferring lifecycle ownership.
func (driver *Driver) Client() *autopaho.ConnectionManager {
	driver.lifecycle.Lock()
	defer driver.lifecycle.Unlock()

	return driver.client
}

// Construction returns immutable construction metadata before startup. Native
// callbacks and the once-selected logger remain shared with the broker owner.
func (driver *Driver) Construction() (autopaho.ClientConfig, bool, byte, *slog.Logger) {
	return driver.clientConfig, driver.owned, driver.qos, driver.logger
}
