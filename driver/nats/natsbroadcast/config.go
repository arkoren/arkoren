package natsbroadcast

import (
	"crypto/tls"
	"log/slog"
	"time"
)

// Options configures [New] and [NewFrom]. Every field is optional and its zero
// value selects the default documented on the field. When a constructor
// receives several literals, each non-zero field of a later one replaces the
// earlier value; lists are replaced whole (see [options.Merge]). [NewFrom]
// applies only Prefix, QueueGroup and Logger.
//
// [Options.String], [Options.GoString], [Options.LogValue], and fmt verbs
// dispatched to [Options.Format] hide URL userinfo, Password, Token, and
// NKeySeed without changing the record. URL entries with parse errors or no
// authority hostname, including schemeless entries, are replaced wholesale.
// This affects diagnostics, not native dialing. Other fields and native objects
// are not recursively sanitized.
//
// The fields still contain raw values. Reading them, serializing the record, or
// converting it to a method-free type does not apply redaction. Go also bypasses
// all formatting methods for invalid %p on an Options value and invalid %w on a
// value or pointer: these format errors can expose fields even without a type
// conversion. For externally chosen fmt formats, pass record.String(), not record.
//
// Example:
//
//	driver, err := natsbroadcast.New({
//		Name:  "billing",
//		Token: os.Getenv("NATS_TOKEN"),
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
//
// WARNING: Credential fields (Username, Password, Token,
// NKeySeed) are stored as plain strings in memory for the
// lifetime of this struct. Callers should:
//  1. Always use TLS (set TLS) to protect credentials
//     in transit.
//  2. Load credentials from environment variables or a secret
//     manager rather than hard-coding them.
//  3. Prefer short-lived credentials or NKey/JWT auth via
//     CredentialsFile where supported.
type Options struct {
	// URLs is a list of NATS server URLs to connect to.
	// Multiple URLs enable automatic failover in clustered deployments.
	// If empty, defaults to DefaultNATSURL.
	// Redacted diagnostics detach this slice and hide all parsed userinfo. Entries
	// without an authority hostname or with parse errors are hidden completely,
	// including schemeless entries that remain valid for native connections.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		URLs: {
	//			natsbroadcast.DefaultNATSURL,
	//		},
	//	}
	//	slog.Info("connection settings", "settings", record)
	URLs []string

	// Name identifies this client connection in NATS server logs and
	// monitoring.
	// Useful for debugging and tracing connection issues.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		Name: "billing",
	//	}
	//	slog.Info("connection settings", "settings", record)
	Name string

	// MaxReconnects is the maximum number of reconnection attempts. Zero
	// uses [DefaultNATSMaxReconnects] and -1 allows unlimited reconnects.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		MaxReconnects: 10,
	//	}
	//	slog.Info("reconnect policy", "settings", record)
	MaxReconnects int

	// DisableReconnect disables reconnection entirely when true. The default,
	// false, keeps the native reconnect policy. It takes precedence over
	// MaxReconnects and ReconnectWait. NewFrom ignores it.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		DisableReconnect: true,
	//	}
	//	slog.Info("reconnect policy", "settings", record)
	DisableReconnect bool

	// ReconnectWait is the time to wait between reconnection attempts.
	// Defaults to DefaultNATSReconnectWait (2 seconds).
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		ReconnectWait: time.Second,
	//	}
	//	slog.Info("reconnect policy", "settings", record)
	ReconnectWait time.Duration

	// Timeout bounds native connection establishment, not Publish or Ping.
	// Zero uses the native default; negative values are invalid in New.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		Timeout: time.Second,
	//	}
	//	slog.Info("connection settings", "settings", record)
	Timeout time.Duration

	// Username is the username for basic authentication.
	// Used in combination with Password when the NATS server requires auth.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		Username: "billing",
	//	}
	//	slog.Info("authentication settings", "settings", record)
	Username string

	// Password is the password for basic authentication.
	// Used in combination with Username when the NATS server requires auth.
	// Options's redacted diagnostics hide nonempty passwords; the field retains
	// plaintext. See Options for fmt paths that bypass its diagnostic methods.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		Password: os.Getenv("NATS_PASSWORD"),
	//	}
	//	slog.Info("authentication settings", "settings", record)
	Password string

	// Token is a bearer token for token-based authentication.
	// Alternative to username/password authentication.
	// Options's redacted diagnostics hide nonempty values, not erase them from
	// memory. See Options for fmt paths that bypass its diagnostic methods.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		Token: os.Getenv("NATS_TOKEN"),
	//	}
	//	slog.Info("authentication settings", "settings", record)
	Token string

	// NKeySeed is the seed for NKey authentication.
	// NKey provides cryptographic authentication without transmitting secrets.
	// This is encoded user seed material, never a filesystem path. Options's
	// redacted diagnostics hide the seed, but the string remains in memory for
	// nonce signing. See Options for fmt paths that bypass its diagnostic methods.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		NKeySeed: os.Getenv("NATS_NKEY_SEED"),
	//	}
	//	slog.Info("authentication settings", "settings", record)
	NKeySeed string

	// CredentialsFile is the path to a credentials file containing JWT and
	// NKey.
	// This is the recommended authentication method for production
	// deployments.
	// The native SDK loads the file during connection/authentication in Start.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		CredentialsFile: "/run/secrets/nats.creds",
	//	}
	//	slog.Info("authentication settings", "settings", record)
	CredentialsFile string

	// RootCAs is a list of paths to root CA certificate files.
	// Used to verify the NATS server's certificate when using TLS.
	// The native SDK loads these files during Start, not New.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		RootCAs: {
	//			"/run/secrets/root.pem",
	//		},
	//	}
	//	slog.Info("TLS settings", "settings", record)
	RootCAs []string

	// Prefix namespaces subjects, so Consume receives only Arkoren
	// broadcasts instead of every subject in the account. Defaults to
	// "arkoren".
	// It must be a literal NATS subject; native spelling is preserved.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		Prefix: "billing",
	//	}
	//	slog.Info("routing settings", "settings", record)
	Prefix string

	// QueueGroup, when set, makes the replicas of one service share each
	// message instead of all receiving it: NATS delivers it to one member
	// of the group. Leave it empty for fan-out to every consumer.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		QueueGroup: "billing-workers",
	//	}
	//	slog.Info("routing settings", "settings", record)
	QueueGroup string

	// TLS enables TLS encryption for the NATS connection.
	// Native configurations remain shared; configure them before concurrent use.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		TLS: &tls.Config{
	//			MinVersion: tls.VersionTLS12,
	//		},
	//	}
	//	slog.Info("TLS settings", "settings", record)
	TLS *tls.Config

	// Logger records recovered handler panics. Nil uses slog.Default.
	// The logger is shared and also receives envelope-handler failures.
	//
	// Example:
	//
	//	record := natsbroadcast.Options{
	//		Logger: slog.New(slog.DiscardHandler),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}
