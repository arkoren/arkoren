package redisbroadcast

import (
	"crypto/tls"
	"log/slog"
	"testing"

	"github.com/redis/go-redis/v9"
)

// TestNewFromUsesLogger checks the borrowed-client role accepts Logger without
// connecting or changing the native client.
func TestNewFromUsesLogger(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	driver := NewFrom(nil, {
		Logger: logger,
	})

	if driver.logger != logger {
		t.Fatal("borrowed-client construction ignored Logger")
	}
}

// TestNewLaterLayerReplacesPrefix checks that a later literal replaces only the
// fields it sets.
func TestNewLaterLayerReplacesPrefix(t *testing.T) {
	t.Parallel()

	driver := New({
		Prefix: "billing:",
		DB:     3,
	}, {
		Prefix: "shipping:",
	})
	t.Cleanup(func() {
		_ = driver.Client().Close()
	})

	if driver.prefix != "shipping:" || driver.Client().Options().DB != 3 {
		t.Fatalf("prefix = %q, DB = %d", driver.prefix, driver.Client().Options().DB)
	}
}

// TestNewFromAppliesOnlyBorrowedClientSettings checks connection settings are
// ignored and the caller remains the client's owner without network I/O.
func TestNewFromAppliesOnlyBorrowedClientSettings(t *testing.T) {
	t.Parallel()

	client := redis.NewClient(&redis.Options{
		Addr: "localhost:6380",
	})
	t.Cleanup(func() {
		_ = client.Close()
	})

	driver := NewFrom(client, {
		Addr:   "localhost:6381",
		DB:     9,
		Prefix: "billing:",
	})

	if driver.owned || driver.Client() != client {
		t.Fatal("borrowed client ownership changed")
	}

	if driver.prefix != "billing:" || client.Options().Addr != "localhost:6380" {
		t.Fatal("borrowed-client setting applicability changed")
	}

	if client.Options().DB != 0 {
		t.Fatal("construction mutated the native client")
	}
}

// TestOptionsTLSReachesClientOptions verifies the TLS setting is passed to the
// go-redis client without connecting.
func TestOptionsTLSReachesClientOptions(t *testing.T) {
	t.Parallel()

	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS13,
	}
	driver := New({
		TLS: tlsConfig,
	})
	t.Cleanup(func() {
		_ = driver.Client().Close()
	})

	if got := driver.Client().Options().TLSConfig; got != tlsConfig {
		t.Fatalf("TLSConfig = %v, want the configured value", got)
	}
}

// TestEmptyOptionsSelectDefaults checks that omitted and empty literals select
// TCP at localhost:6379, database zero, no TLS and the "arkoren." prefix, for
// New and for the borrowed-client constructor's prefix.
func TestEmptyOptionsSelectDefaults(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]Options{
		nil,
		{
			{},
		},
	} {
		driver := New(layers...)
		options := driver.Client().Options()

		if options.Network != "tcp" || options.Addr != "localhost:6379" || options.DB != 0 || options.TLSConfig != nil {
			t.Fatalf("defaults = %q %q %d %v", options.Network, options.Addr, options.DB, options.TLSConfig)
		}

		if driver.prefix != "arkoren." || NewFrom(driver.Client(), layers...).prefix != "arkoren." {
			t.Fatalf("prefix = %q", driver.prefix)
		}

		_ = driver.Client().Close()
	}
}
