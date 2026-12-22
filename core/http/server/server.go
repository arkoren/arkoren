package server

import (
	"cmp"
	"context"
	"net"
	"net/http"
	"sync"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/options"
)

// Server is an HTTP server with a separate bind step, so an unavailable
// address fails startup before serving begins. Register it on an
// application composer as startup work, acquired cleanup, and a runner:
//
//	srv := server.New(handler)
//	compose.Cleanup(srv.Stop)
//	compose.Startup(srv.Start)
//	compose.Run(srv.Serve)
type Server struct {
	// http is the underlying server.
	http *http.Server

	// shutdownTimeout bounds the graceful drain in Serve.
	shutdownTimeout time.Duration

	// events receives [Listening] and [ShutdownTimedOut]. Nil publishes nothing.
	events *event.Bus

	// mu guards the fields below.
	mu sync.Mutex

	// listener is the bound listener. It is nil before Start.
	listener net.Listener

	// serving is set once Serve has taken ownership of the listener.
	serving bool

	// shuttingDown is closed once shutdown begins. It is carried by every
	// request context, see [ShuttingDown].
	shuttingDown chan struct{}

	// signalOnce makes closing shuttingDown safe from Serve, Stop, and the
	// http.Server shutdown hook.
	signalOnce sync.Once
}

// New creates a [Server] serving handler. The optional literals are merged in
// order (see [Options]) and zero fields then receive secure defaults. The
// server retains independent copies of the values, not the literals. It does
// not bind; call [Server.Start]. Plaintext HTTP is the default; [Options.TLS]
// opts into HTTPS, and its native configuration remains shared and is validated
// at Start, not construction.
//
// Example:
//
//	srv := server.New(handler, {
//		Addr: "127.0.0.1:8080",
//	})
//	fmt.Println(srv.Addr())
func New(handler http.Handler, layers ...Options) *Server {
	settings := options.Merge(layers)

	server := &Server{
		http: &http.Server{
			Addr:              cmp.Or(settings.Addr, defaultAddr),
			Handler:           handler,
			TLSConfig:         settings.TLS,
			ReadHeaderTimeout: cmp.Or(settings.ReadHeaderTimeout, defaultReadHeaderTimeout),
			ReadTimeout:       cmp.Or(settings.ReadTimeout, defaultReadTimeout),
			WriteTimeout:      max(cmp.Or(settings.WriteTimeout, defaultWriteTimeout), 0),
			IdleTimeout:       cmp.Or(settings.IdleTimeout, defaultIdleTimeout),
			MaxHeaderBytes:    cmp.Or(settings.MaxHeaderBytes, defaultMaxHeaderBytes),
		},
		shutdownTimeout: cmp.Or(settings.ShutdownTimeout, defaultShutdownTimeout),
		events:          settings.Events,
		shuttingDown:    make(chan struct{}),
	}
	server.http.BaseContext = func(net.Listener) context.Context {
		return context.WithValue(context.Background(), shuttingDownKey{}, server.shuttingDown)
	}
	// Covers a caller that shuts the underlying http.Server down directly.
	server.http.RegisterOnShutdown(server.signalShutdown)

	return server
}

// HTTP returns the shared underlying [http.Server] for native configuration.
// Set its fields, including TLSConfig, before [Server.Start]. Configuration
// mutation after Start is unsupported. A non-nil TLSConfig selects HTTPS just
// as [Options.TLS] does; nil selects plaintext HTTP.
//
// Example:
//
//	srv := server.New(handler)
//	srv.HTTP().TLSConfig = &tls.Config{
//		Certificates: []tls.Certificate{identity},
//	}
func (server *Server) HTTP() *http.Server {
	return server.http
}

// Addr returns the bound listener address, or the configured address when
// the server has not started. After [Server.Start], a port-zero address reports
// the operating system's chosen port; reading it does not start the server.
//
// Example:
//
//	srv := server.New(http.NotFoundHandler(), {
//		Addr: "127.0.0.1:8080",
//	})
//	fmt.Println(srv.Addr())
func (server *Server) Addr() string {
	server.mu.Lock()
	defer server.mu.Unlock()

	if server.listener == nil {
		return server.http.Addr
	}

	return server.listener.Addr().String()
}
