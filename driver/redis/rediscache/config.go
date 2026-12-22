package rediscache

import (
	"cmp"
	"crypto/tls"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When New receives several literals, each
// non-zero field of a later one replaces the earlier value (see [options.Merge]).
// [NewFrom] takes no options: the supplied client carries its own settings.
// Formatting and slog methods redact Password, so logging an Options value never
// prints the secret. Native TLS values remain shared rather than deep-cloned.
//
// Example:
//
//	driver := rediscache.New({
//		Addr:     "localhost:6379",
//		Password: "example",
//	})
//	_ = driver.Client()
type Options struct {
	// Network is the network type passed to the Redis client.
	// New defaults to "tcp"; "unix" selects a Unix-domain socket.
	//
	// Example:
	//
	//	record := rediscache.Options{
	//		Network: "tcp",
	//	}
	//	_ = record.Network
	Network string

	// Addr is the Redis server address. New defaults to "localhost:6379";
	// for Network "unix", supply the socket's filesystem path instead.
	//
	// Example:
	//
	//	record := rediscache.Options{
	//		Addr: "cache.internal:6379",
	//	}
	//	_ = record.Addr
	Addr string

	// Username is the optional ACL username; New defaults to an empty username.
	//
	// Example:
	//
	//	record := rediscache.Options{
	//		Username: "billing",
	//	}
	//	_ = record.Username
	Username string

	// Password is the optional ACL password. Empty sends no password. Formatting
	// the complete record redacts it; reading this field returns the secret.
	//
	// Example:
	//
	//	record := rediscache.Options{
	//		Password: "example",
	//	}
	//	_ = record.String() // Contains [REDACTED], not the password.
	Password string

	// DB is the Redis logical database number. New defaults to database zero.
	//
	// Example:
	//
	//	record := rediscache.Options{
	//		DB: 1,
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
	//	record := rediscache.Options{
	//		TLS: &tls.Config{
	//			MinVersion: tls.VersionTLS12,
	//		},
	//	}
	//	_ = record.TLS.MinVersion
	TLS *tls.Config
}

// withDefaults fills the connection settings omitted from settings with their
// defaults: TCP and localhost:6379.
func (settings Options) withDefaults() Options {
	settings.Network = cmp.Or(settings.Network, "tcp")
	settings.Addr = cmp.Or(settings.Addr, "localhost:6379")

	return settings
}
