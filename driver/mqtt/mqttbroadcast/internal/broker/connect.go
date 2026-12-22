package broker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
)

// Start creates the autopaho connection manager and waits until the first
// connection is established or ctx ends. The manager outlives ctx: it runs on
// an internal context that [Driver.Stop] cancels. For NewFrom, Start is a no-op;
// attach the borrowed manager before publishing or consuming.
// Start rejects an already canceled context, a stopped driver, or a repeated
// owned start. A failed connection wait cancels and retires the new manager.
//
// Example:
//
//	if err := driver.Start(ctx); err != nil {
//		return err
//	}
//	// The acquiring owner must later call driver.Stop with a cleanup context.
func (driver *Driver) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	client, err := driver.startClient(ctx)

	if err != nil || client == nil {
		return err
	}

	if err := client.AwaitConnection(ctx); err != nil {
		driver.retireClient(client)

		return err
	}

	return nil
}

// startClient publishes a newly created manager under the lifecycle lock, but
// never waits for connection while holding that lock. Paho's connection callback
// also admits work under lifecycle and must remain able to finish on cancellation.
// A borrowed driver returns nil because its native owner already started it.
func (driver *Driver) startClient(ctx context.Context) (*autopaho.ConnectionManager, error) {
	driver.lifecycle.Lock()
	defer driver.lifecycle.Unlock()

	if driver.closed {
		return nil, errors.New("mqtt broker is closed")
	}

	if !driver.owned {
		return nil, nil
	}

	if driver.client != nil {
		return nil, ErrAlreadyStarted
	}

	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	client, err := autopaho.NewConnection(runCtx, driver.clientConfig)

	if err != nil {
		cancel()

		return nil, err
	}

	driver.client = client
	driver.cancel = cancel

	return client, nil
}

// retireClient cancels an owned manager after a failed initial connection wait.
// Cancellation and native termination happen outside lifecycle, allowing an
// already-dispatched connection callback to complete rather than deadlocking.
func (driver *Driver) retireClient(client *autopaho.ConnectionManager) {
	driver.lifecycle.Lock()
	cancel := driver.cancel
	driver.lifecycle.Unlock()

	cancel()
	<-client.Done()

	driver.lifecycle.Lock()
	driver.client = nil
	driver.cancel = nil
	driver.lifecycle.Unlock()
}

// connection returns the shared native manager while the driver remains open.
// Missing managers return ErrNotStarted; stopped drivers never permit operations.
func (driver *Driver) connection() (*autopaho.ConnectionManager, error) {
	driver.lifecycle.Lock()
	defer driver.lifecycle.Unlock()

	if driver.closed {
		return nil, errors.New("mqtt broker is closed")
	}

	if driver.client == nil {
		return nil, ErrNotStarted
	}

	return driver.client, nil
}

// mqttClientConfig validates QoS, the wire keepalive interval, and broker URLs
// before publishing a fresh driver and its native configuration. It performs no
// network I/O; New marks the returned driver as owning its future manager.
func mqttClientConfig(values []string, config Config) (*Driver, autopaho.ClientConfig, error) {
	if err := validateQoS(config.QoS); err != nil {
		return nil, autopaho.ClientConfig{}, err
	}

	keepAlive, err := mqttKeepAlive(config.KeepAlive)

	if err != nil {
		return nil, autopaho.ClientConfig{}, err
	}

	urls, err := mqttURLs(values)

	if err != nil {
		return nil, autopaho.ClientConfig{}, err
	}

	broker := newMQTTBroker(config.QoS, config.Logger)

	return broker, mqttConnectionConfig(config, urls, keepAlive, broker), nil
}

// mqttKeepAlive converts the public duration policy to MQTT's unsigned seconds.
// Zero restores the default, negative disables, and positive values must fit
// exactly; rejecting fractions avoids silently changing the requested interval.
func mqttKeepAlive(value time.Duration) (uint16, error) {
	if value < 0 {
		return 0, nil
	}

	if value == 0 {
		value = DefaultMQTTKeepAlive
	}

	if value%time.Second != 0 || value > 65535*time.Second {
		return 0, errors.New("MQTT KeepAlive must be whole seconds from 1s through 65535s, " +
			"zero for default, or negative to disable")
	}

	return uint16(value / time.Second), nil
}

// validateQoS accepts only MQTT's three delivery levels. New validates at
// construction; NewFrom, whose signature has no error result, validates at use.
func validateQoS(qos byte) error {
	if qos > 2 {
		return errors.New("MQTT QoS must be 0, 1, or 2")
	}

	return nil
}

// mqttURLs parses and validates each broker address without returning its input
// in errors. net/url errors can contain credentials even when parsing failed,
// so syntax errors deliberately carry only the one-based position.
func mqttURLs(values []string) ([]*url.URL, error) {
	urls := make([]*url.URL, len(values))

	for index, value := range values {
		parsed, err := url.Parse(value)

		if err != nil {
			return nil, fmt.Errorf("invalid MQTT URL %d: malformed URL", index+1)
		}

		if err := validateMQTTURL(parsed); err != nil {
			return nil, fmt.Errorf("invalid MQTT URL %d: %w", index+1, err)
		}

		urls[index] = parsed
	}

	return urls, nil
}

// validateMQTTURL checks transport-specific syntax against pinned autopaho's
// supported schemes. TCP dialers do not infer ports or use paths and queries;
// WebSocket dialers do. Error text contains no caller-controlled URL values.
func validateMQTTURL(address *url.URL) error {
	if address.User != nil {
		return errors.New("URL credentials are not supported; use Username and Password")
	}

	switch strings.ToLower(address.Scheme) {
	case "mqtt", "tcp", "ssl", "tls", "mqtts", "mqtt+ssl", "tcps":
		if address.Path != "" || address.RawQuery != "" {
			return errors.New("TCP and TLS URLs cannot contain a path or query")
		}

		if address.Port() == "" {
			return errors.New("TCP and TLS URLs require a port")
		}
	case "ws", "wss":
		// WebSocket paths, queries, and default ports are meaningful to Paho.
	default:
		return errors.New("unsupported scheme")
	}

	if address.Fragment != "" {
		return errors.New("URL fragments are not supported")
	}

	return validateMQTTAddress(address)
}

// validateMQTTAddress requires an actual host and a usable numeric port when
// supplied. WebSocket URLs may omit the port to use their transport's default.
func validateMQTTAddress(address *url.URL) error {
	if address.Hostname() == "" {
		return errors.New("host is required")
	}

	if address.Port() == "" {
		return nil
	}

	port, err := strconv.ParseUint(address.Port(), 10, 16)

	if err != nil || port == 0 {
		return errors.New("port must be between 1 and 65535")
	}

	return nil
}

// newMQTTBroker allocates independent handler maps and admission gates without
// creating a native manager. The logger is shared, with nil resolved once here;
// New and NewFrom separately decide native ownership and attachment.
func newMQTTBroker(qos byte, value *slog.Logger) *Driver {
	return &Driver{
		qos:              qos,
		handlers:         make(map[string]map[string]topicHandler),
		subscriptions:    make(map[string]bool),
		sem:              make(chan struct{}, defaultMaxConcurrentDeliveries),
		subscriptionGate: make(chan struct{}, 1),
		logger:           brokerLogger(value),
	}
}

// mqttConnectionConfig describes New's nonpersistent session and installs its
// receive/reconnect callbacks without opening a connection. Parsed URLs belong
// to the construction path; the driver retains this private native configuration.
func mqttConnectionConfig(
	config Config,
	urls []*url.URL,
	keepAlive uint16,
	broker *Driver,
) autopaho.ClientConfig {
	clientConfig := autopaho.ClientConfig{
		ServerUrls:                    urls,
		KeepAlive:                     keepAlive,
		CleanStartOnInitialConnection: true,
		SessionExpiryInterval:         0,
		ClientID:                      "",
		OnPublishReceived:             []func(paho.PublishReceived) (bool, error){broker.HandlePublish},
		OnConnectionUp:                broker.HandleConnectionUp,
	}

	if config.Username != "" {
		clientConfig.ConnectUsername = config.Username
		clientConfig.ConnectPassword = []byte(config.Password)
	}

	return clientConfig
}
