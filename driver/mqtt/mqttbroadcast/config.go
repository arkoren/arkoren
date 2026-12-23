package mqttbroadcast

import (
	"log/slog"
	"time"
)

// Options configures [New] and [NewFrom]. URLs is required by [New] and ignored
// by [NewFrom]; every other field is optional and its zero value selects the
// default documented on the field. When a constructor receives several
// literals, each non-zero field of a later one replaces the earlier value, the
// URL list whole (see [options.Merge]); a field cannot be reset to zero by a
// later literal.
// [NewFrom] applies only QoS and Logger. Loggers and native managers stay
// shared.
//
// Formatting and slog redact Password; direct field access does not.
//
// Example:
//
//	driver, err := mqttbroadcast.New({
//		URLs: {
//			URLs:      {"mqtt://localhost:1883"},
//			QoS:       2,
//			KeepAlive: 45 * time.Second,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Client()
//
// WARNING: Credential fields (Username, Password) are stored as plain strings
// in memory for the lifetime of this struct. Callers should always use TLS
// (mqtts:// URLs) to protect credentials in transit, and load them from
// environment variables or a secret manager rather than hard-coding them.
type Options struct {
	// URLs lists the broker URLs [New] connects to. It is required by [New]: an
	// omitted or empty list makes construction fail, with the same error as an
	// invalid URL. Native transports and URL validation are as documented on
	// [New]; failures never echo credentials. [NewFrom] ignores the field
	// because its manager is borrowed. The list is copied.
	URLs []string

	// QoS selects the MQTT delivery level. Zero selects [DefaultMQTTQoS]
	// (1, at least once); 1 is at least once, 2 is exactly once at the protocol
	// level and -1 selects QoS 0, at most once. Any other value is invalid:
	// New rejects it, and NewFrom, which has no error result, reports it from
	// Publish and Subscribe before contacting Paho. A zero or miscalculated
	// number therefore never selects the weaker at-most-once level.
	//
	// Example:
	//
	//	record := mqttbroadcast.Options{
	//		QoS: -1,
	//	}
	//	_ = record.QoS
	QoS int

	// Username is optional authentication data, empty by default. New applies
	// Password only when Username is nonempty; URL userinfo is rejected rather
	// than used for authentication. NewFrom ignores it. Use TLS and load
	// credentials from application configuration rather than source.
	//
	// Example:
	//
	//	record := mqttbroadcast.Options{
	//		Username: "billing",
	//	}
	//	_ = record.Username
	Username string

	// Password is optional authentication data, empty by default and applied
	// only with a nonempty Username. NewFrom ignores it. Formatting redacts a
	// nonempty password; the string is retained in memory, so load real
	// passwords from a secret source and use TLS.
	//
	// Example:
	//
	//	record := mqttbroadcast.Options{
	//		Password: "example",
	//	}
	//	_ = record.String() // Contains [REDACTED], not the password.
	Password string

	// KeepAlive is the maximum idle interval between outbound control packets,
	// requested in CONNECT; the broker can override it in CONNACK. Zero selects
	// [DefaultMQTTKeepAlive] (30 seconds) and a negative duration disables
	// keepalive. Positive values must be whole seconds from 1 through 65535;
	// New rejects fractions and larger values instead of truncating them.
	// NewFrom ignores it because its manager owns connection policy.
	//
	// Example:
	//
	//	record := mqttbroadcast.Options{
	//		KeepAlive: 45 * time.Second,
	//	}
	//	_ = record.KeepAlive
	KeepAlive time.Duration

	// Logger records handler panics and reconnect failures. Nil selects
	// slog.Default() at construction. The logger stays shared.
	//
	// Example:
	//
	//	record := mqttbroadcast.Options{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}

// DefaultMQTTQoS is the delivery level [Options.QoS] selects when it is zero:
// 1, at least once. QoS 0 must be requested explicitly with -1.
//
// Example:
//
//	_ = mqttbroadcast.DefaultMQTTQoS
const DefaultMQTTQoS = 1

// DefaultMQTTKeepAlive is the keepalive interval [Options.KeepAlive] selects
// when it is zero.
//
// Example:
//
//	_ = mqttbroadcast.DefaultMQTTKeepAlive
const DefaultMQTTKeepAlive time.Duration = 30 * time.Second
