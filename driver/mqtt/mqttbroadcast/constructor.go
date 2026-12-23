package mqttbroadcast

import (
	"github.com/eclipse/paho.golang/autopaho"

	"arkoren.dev/core/options"
	"arkoren.dev/driver/mqtt/mqttbroadcast/internal/broker"
)

// invalidQoS is the transport level handed to the broker for an [Options.QoS]
// that names no delivery level, so the broker's validation rejects it. It is
// never produced by arithmetic on a valid level.
const invalidQoS = 255

// New validates the required [Options.URLs] and the merged [Options] layers and
// constructs an owned clean-session driver without network I/O. URL failures
// never echo credentials. Supported native transports preserve paths and
// queries only for WebSockets. A zero QoS selects [DefaultMQTTQoS], -1 selects
// QoS 0 and any other value than 1 or 2 is rejected. A positive keepalive must
// fit whole seconds. Start later acquires the native manager; Stop owns
// cancellation and disconnect. The URL slice is copied.
//
// Example:
//
//	driver, err := mqttbroadcast.New({
//		URLs: {
//			URLs: {"mqtt://localhost:1883"},
//			QoS:  2,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Client()
func New(layers ...Options) (*Driver, error) {
	settings := options.Merge(layers)
	transport, err := broker.New(settings.URLs, transportConfig(settings))

	if err != nil {
		return nil, err
	}

	return publishDriver(transport), nil
}

// NewFrom borrows a native manager without changing session, authentication,
// keepalive, TLS, loggers, or reconnect policy. Only QoS and Logger apply.
// Nil stages the native callback bridge: install HandlePublish and
// HandleConnectionUp before manager creation, then attach with SetClient.
// Invalid QoS is reported at use. Stop releases only this driver's filters,
// never disconnecting the manager. Do not share its filters with native users;
// their owner disconnects afterward.
//
// Example:
//
//	driver := mqttbroadcast.NewFrom(nil, {
//		QoS: 2,
//	})
//	_ = driver.Client()
func NewFrom(client *autopaho.ConnectionManager, layers ...Options) *Driver {
	return publishDriver(broker.NewFrom(client, transportConfig(options.Merge(layers))))
}

// transportConfig resolves the zero-is-default literal into the broker's exact
// record. QoS zero becomes the default level and exactly -1 becomes QoS 0; every
// other value outside 1 and 2 becomes [invalidQoS] rather than wrapping into a
// valid byte, so no miscalculated number can silently select at-most-once.
func transportConfig(settings Options) broker.Config {
	qos := byte(invalidQoS)

	switch settings.QoS {
	case 0:
		qos = DefaultMQTTQoS
	case -1:
		qos = 0
	case 1, 2:
		qos = byte(settings.QoS)
	}

	return broker.Config{
		QoS:       qos,
		Username:  settings.Username,
		Password:  settings.Password,
		KeepAlive: settings.KeepAlive,
		Logger:    settings.Logger,
	}
}

// publishDriver retains immutable construction metadata around the sole broker
// owner. The native configuration is inspected only here, before startup.
func publishDriver(transport *broker.Driver) *Driver {
	config, owned, qos, logger := transport.Construction()

	return &Driver{broker: transport, clientConfig: config,
		owned: owned, qos: qos, logger: logger}
}
