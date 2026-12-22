package server_test

import (
	"net/http"
	"testing"
	"time"

	"arkoren.dev/core/http/server"
)

// TestNewAppliesDefaults checks the secure address, timeout and header-size
// values published when no literal is supplied.
func TestNewAppliesDefaults(t *testing.T) {
	t.Parallel()

	srv := server.New(http.NotFoundHandler())
	native := srv.HTTP()

	if native.Addr != ":8080" || native.ReadHeaderTimeout != 10*time.Second ||
		native.ReadTimeout != 30*time.Second || native.WriteTimeout != 60*time.Second ||
		native.IdleTimeout != 120*time.Second || native.MaxHeaderBytes != 1<<20 ||
		native.TLSConfig != nil {
		t.Fatalf("server = %#v", native)
	}
}

// TestNewFillsZeroFieldsOfPartialLiteral checks that fields left at zero keep
// their defaults when another field is set.
func TestNewFillsZeroFieldsOfPartialLiteral(t *testing.T) {
	t.Parallel()

	native := server.New(http.NotFoundHandler(), {
		Addr: ":9090",
	}).HTTP()

	if native.Addr != ":9090" || native.ReadTimeout != 30*time.Second || native.IdleTimeout != 120*time.Second {
		t.Fatalf("server = %#v", native)
	}
}

// TestNewLaterLiteralsReplaceEarlierFields checks that later literals replace
// the fields they set while preserving the remaining configured settings.
func TestNewLaterLiteralsReplaceEarlierFields(t *testing.T) {
	t.Parallel()

	native := server.New(http.NotFoundHandler(), {
		Addr: ":1",
	}, {
		Addr: ":2",
	}, {
		ReadHeaderTimeout: time.Second,
	}, {
		ReadTimeout: 2 * time.Second,
	}, {
		IdleTimeout: 3 * time.Second,
	}, {
		MaxHeaderBytes: 4,
	}).HTTP()

	if native.Addr != ":2" || native.ReadHeaderTimeout != time.Second || native.ReadTimeout != 2*time.Second ||
		native.IdleTimeout != 3*time.Second || native.MaxHeaderBytes != 4 {
		t.Fatalf("server = %#v", native)
	}
}

// TestNewPassesNegativeLimitsToNetHTTP pins the meaning of a negative value for
// the timeouts net/http interprets itself, so they stay unchanged by the
// defaults.
func TestNewPassesNegativeLimitsToNetHTTP(t *testing.T) {
	t.Parallel()

	native := server.New(http.NotFoundHandler(), {
		ReadHeaderTimeout: -1,
		ReadTimeout:       -1,
		IdleTimeout:       -1,
	}).HTTP()

	if native.ReadHeaderTimeout != -1 || native.ReadTimeout != -1 || native.IdleTimeout != -1 {
		t.Fatalf("server = %#v", native)
	}
}
