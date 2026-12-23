package mqttbroadcast

import (
	"log/slog"
	"testing"
	"time"
)

// TestNewFromUsesLogger checks the borrowed-client role retains the supplied
// logger rather than applying a connection-only policy or substituting one.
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

// TestNewCopiesURLs checks caller-owned failover URLs cannot change the driver
// after parsed native URLs are stored.
func TestNewCopiesURLs(t *testing.T) {
	t.Parallel()

	urls := []string{"mqtt://localhost:1883"}
	driver, err := New({
		URLs: urls,
	})

	if err != nil {
		t.Fatal(err)
	}

	urls[0] = "mqtt://localhost:1885"

	if got := driver.clientConfig.ServerUrls[0].String(); got != "mqtt://localhost:1883" {
		t.Fatalf("server URL = %q, want captured URL", got)
	}
}

// TestQoSZeroSelectsAtLeastOnce verifies the zero value never weakens delivery:
// an unset QoS is the default level 1.
func TestQoSZeroSelectsAtLeastOnce(t *testing.T) {
	t.Parallel()

	driver, err := New({
		URLs: {"mqtt://localhost:1883"},
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.qos != 1 || NewFrom(nil).qos != 1 {
		t.Fatalf("default QoS = %d / %d, want 1", driver.qos, NewFrom(nil).qos)
	}
}

// TestQoSMinusOneSelectsAtMostOnce checks the only spelling of QoS 0 and that a
// later literal can replace an earlier level.
func TestQoSMinusOneSelectsAtMostOnce(t *testing.T) {
	t.Parallel()

	driver, err := New({
		URLs: {"mqtt://localhost:1883"},
		QoS:  2,
	}, {
		QoS: -1,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.qos != 0 {
		t.Fatalf("QoS = %d, want 0", driver.qos)
	}
}

// TestInvalidQoSNeverWrapsToValidLevel checks values that would alias a valid
// level under naive byte conversion stay invalid.
func TestInvalidQoSNeverWrapsToValidLevel(t *testing.T) {
	t.Parallel()

	for _, qos := range []int{-2, 3, 256, 257, 258, -255} {
		if _, err := New({
			URLs: {"mqtt://localhost:1883"},
			QoS:  qos,
		}); err == nil {
			t.Fatalf("New accepted QoS %d", qos)
		}
	}
}

// TestNewFromAppliesOnlyBorrowedClientSettings preserves the native cyclic
// SetClient/HandlePublish bridge: nil is valid until the client is attached.
func TestNewFromAppliesOnlyBorrowedClientSettings(t *testing.T) {
	t.Parallel()

	driver := NewFrom(nil, {
		QoS:       2,
		Username:  "ignored",
		Password:  "ignored",
		KeepAlive: time.Second,
	})

	if driver.owned || driver.Client() != nil {
		t.Fatal("borrowed client ownership changed")
	}

	if driver.qos != 2 {
		t.Fatal("borrowed client ignored QoS")
	}
}

// TestNewRejectsMissingURLs checks required-input validation without
// connection I/O.
func TestNewRejectsMissingURLs(t *testing.T) {
	t.Parallel()

	if _, err := New({
		URLs: nil,
	}); err == nil {
		t.Fatal("empty URL list accepted")
	}
}
