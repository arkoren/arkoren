package server

import (
	"crypto/tls"
	"time"

	"arkoren.dev/core/event"
)

// Defaults applied by [New] to every [Options] field left at its zero value.
const (
	// defaultAddr is the listen address when [Options.Addr] is empty.
	defaultAddr = ":8080"

	// defaultReadHeaderTimeout is the header read limit when
	// [Options.ReadHeaderTimeout] is zero.
	defaultReadHeaderTimeout = 10 * time.Second

	// defaultReadTimeout is the whole-request read limit when
	// [Options.ReadTimeout] is zero.
	defaultReadTimeout = 30 * time.Second

	// defaultWriteTimeout is the response write limit when
	// [Options.WriteTimeout] is zero.
	defaultWriteTimeout = 60 * time.Second

	// defaultIdleTimeout is the keep-alive idle limit when [Options.IdleTimeout]
	// is zero.
	defaultIdleTimeout = 120 * time.Second

	// defaultMaxHeaderBytes is the request header limit when
	// [Options.MaxHeaderBytes] is zero (1 MiB).
	defaultMaxHeaderBytes = 1 << 20

	// defaultShutdownTimeout is the graceful drain budget of [Server.Serve] when
	// [Options.ShutdownTimeout] is zero.
	defaultShutdownTimeout = 15 * time.Second
)

// Options configures [New]. Every field is optional and its zero value selects
// the secure default named on the field. When [New] receives several literals,
// each non-zero field of a later one replaces the earlier value (see
// [options.Merge]), so a field cannot be reset to its zero value by a later
// literal; omit the earlier setting instead. The published server keeps its own
// copy of the values; the native TLS configuration and the event bus stay shared.
//
// Example:
//
//	srv := server.New(handler, {
//		Addr:         "127.0.0.1:8080",
//		WriteTimeout: -1, // long-lived streams
//	})
//	compose.Startup(srv.Start)
type Options struct {
	// Addr is the TCP address to listen on, such as ":8080" or
	// "127.0.0.1:9090". The default is ":8080".
	Addr string

	// TLS selects HTTPS with a shared native configuration; nil, the default,
	// serves plaintext HTTP. The configuration, its certificates and its
	// callback captures are shared, not cloned: finish configuring it before
	// [Server.Start] and leave it unchanged afterward, except through the
	// callbacks crypto/tls supports. [New] performs no TLS I/O or validation.
	// [Server.Start] rejects missing credentials and obviously invalid static
	// certificates before binding; callbacks are never invoked to validate
	// construction or startup, and HTTPS never falls back to plaintext.
	TLS *tls.Config

	// ReadHeaderTimeout limits the time allowed to read request headers,
	// protecting against Slowloris attacks. The default is 10 seconds. A
	// negative value is passed to net/http, which then applies no limit.
	ReadHeaderTimeout time.Duration

	// ReadTimeout limits the time to read the whole request, including the
	// body. The default is 30 seconds. A negative value is passed to net/http,
	// which then applies no limit.
	ReadTimeout time.Duration

	// WriteTimeout limits the time to write the response. The default is 60
	// seconds. A negative value disables the deadline for long-lived streams.
	WriteTimeout time.Duration

	// IdleTimeout limits the keep-alive idle time between requests. The default
	// is 120 seconds. A negative value is passed to net/http, which then
	// applies no limit.
	IdleTimeout time.Duration

	// MaxHeaderBytes limits the size of request headers. The default is 1 MiB;
	// net/http also applies its own default to a negative value.
	MaxHeaderBytes int

	// ShutdownTimeout bounds the graceful drain in [Server.Serve]. The default
	// is 15 seconds; a negative value expires the drain deadline immediately. A
	// timeout closes tracked HTTP connections, not hijacked connections or
	// arbitrary handler goroutines. [Server.Stop] instead uses the context its
	// caller supplies.
	ShutdownTimeout time.Duration

	// Events receives [Listening] and [ShutdownTimedOut]. Nil, the default,
	// publishes nothing.
	Events *event.Bus
}
