package rediscache

import (
	"crypto/tls"
	"testing"
)

// TestNewMergesLayersAndConvertsNatively checks the constructor, including its
// native conversion path, without opening a Redis connection.
func TestNewMergesLayersAndConvertsNatively(t *testing.T) {
	t.Parallel()

	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS13,
	}
	driver := New({
		Addr: "localhost:6380",
		TLS:  tlsConfig,
	}, {
		Addr: "localhost:6381",
	})
	t.Cleanup(func() {
		_ = driver.Client().Close()
	})

	if driver.Client().Options().Addr != "localhost:6381" {
		t.Fatal("the later layer did not replace Addr")
	}

	if driver.Client().Options().TLSConfig != tlsConfig {
		t.Fatal("native TLS ownership changed")
	}

	if NewFrom(driver.Client()) != driver {
		t.Fatal("NewFrom is no longer a native conversion")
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
// TCP at localhost:6379 with database zero and no TLS.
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

		_ = driver.Client().Close()
	}
}
