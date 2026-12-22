package redisbroadcast

import (
	"cmp"
	"crypto/tls"
	"log/slog"
)

// Options configures [New] and [NewFrom]. Every field is optional and its zero
// value selects the default documented on the field. When a constructor
// receives several literals, each non-zero field of a later one replaces the
// earlier value (see [options.Merge]). [NewFrom] applies only Prefix and
// Logger. Formatting and slog methods redact Password, so logging an Options
// value never prints the secret. Native TLS values remain shared rather than
// deep-cloned.
//
// Example:
//
//	driver := redisbroadcast.New({
//		Prefix:   "billing:",
//		Password: "example",
//	})
//	_ = driver.Client()
type Options struct {
	// Network is the network type passed to the Redis client.
	// New defaults to "tcp"; "unix" uses Addr as a socket path.
	//
	// Example:
	//
	//	record := redisbroadcast.Options{
	//		Network: "tcp",
	//	}
	//	_ = record.Network
	Network string

	// Addr is the Redis server address. New defaults to "localhost:6379".
	//
	// Example:
	//
	//	record := redisbroadcast.Options{
	//		Addr: "events.internal:6379",
	//	}
	//	_ = record.Addr
	Addr string

	// Username is the optional ACL username. New defaults to an empty username.
	//
	// Example:
	//
	//	record := redisbroadcast.Options{
	//		Username: "billing",
	//	}
	//	_ = record.Username
	Username string

	// Password is the optional ACL password. Empty sends no password. Formatting
	// the complete record redacts it; reading this field returns the secret.
	//
	// Example:
	//
	//	record := redisbroadcast.Options{
	//		Password: "example",
	//	}
	//	_ = record.String() // Contains [REDACTED], not the password.
	Password string

	// DB is the Redis connection's logical database number; New defaults to zero.
	// Pub/Sub ignores it: it does not isolate channels or subscription delivery.
	//
	// Example:
	//
	//	record := redisbroadcast.Options{
	//		DB: 0,
	//	}
	//	_ = record.DB
	DB int

	// TLS enables TLS for the connection when non-nil, for example a
	// *tls.Config with MinVersion and RootCAs set. The default, nil, connects
	// without TLS. [New] passes it to the client as is; [NewFrom] ignores it
	// because the supplied client carries its own.
	//
	// Example:
	//
	//	record := redisbroadcast.Options{
	//		TLS: &tls.Config{
	//			MinVersion: tls.VersionTLS12,
	//		},
	//	}
	//	_ = record.TLS.MinVersion
	TLS *tls.Config

	// Prefix is prepended literally to channel names, including Redis glob
	// metacharacters. It defaults to "arkoren." when empty. Consume rejects
	// envelopes whose names differ from the actual channel suffix; Subscribe
	// delivers raw bytes and requires non-overlapping application namespaces.
	// Redis Pub/Sub ignores DB. Use broker channel ACLs or separate instances
	// for authorization, not prefixes alone. Prefixes "billing:" and "shipping:"
	// select disjoint namespaces.
	//
	// Example:
	//
	//	record := redisbroadcast.Options{
	//		Prefix: "billing:",
	//	}
	//	_ = record.Prefix
	Prefix string

	// Logger records recovered handler panics. Nil uses slog.Default.
	// The logger remains shared; construction does not clone it.
	//
	// Example:
	//
	//	record := redisbroadcast.Options{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}

// withDefaults fills the settings omitted from settings with their defaults:
// TCP, localhost:6379 and the "arkoren." prefix.
func (settings Options) withDefaults() Options {
	settings.Network = cmp.Or(settings.Network, "tcp")
	settings.Addr = cmp.Or(settings.Addr, "localhost:6379")
	settings.Prefix = cmp.Or(settings.Prefix, "arkoren.")

	return settings
}
