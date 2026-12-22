package natsbroadcast

import (
	"log/slog"
	"testing"

	"github.com/nats-io/nats.go"
)

// TestNewFromUsesLogger checks borrowed connections still accept Logger without
// creating or reconfiguring a native connection.
func TestNewFromUsesLogger(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	driver, err := NewFrom(&nats.Conn{}, {
		Logger: logger,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.logger != logger {
		t.Fatal("borrowed-connection construction ignored Logger")
	}
}

// TestNewCopiesOwnedConnectionSlices checks that editing the slices of a
// retained literal after construction cannot change the driver.
func TestNewCopiesOwnedConnectionSlices(t *testing.T) {
	t.Parallel()

	urls := []string{"nats://localhost:4222"}
	roots := []string{"root.pem"}
	driver, err := New({
		URLs:    urls,
		RootCAs: roots,
	})

	if err != nil {
		t.Fatal(err)
	}

	urls[0] = "nats://localhost:4223"
	roots[0] = "other.pem"

	if driver.urls != "nats://localhost:4222" {
		t.Fatalf("urls = %q, want the original server", driver.urls)
	}
}

// TestNewFromAppliesOnlyBorrowedConnectionSettings avoids SDK connection
// options, including invalid credentials, while preserving routing settings.
func TestNewFromAppliesOnlyBorrowedConnectionSettings(t *testing.T) {
	t.Parallel()

	connection := &nats.Conn{}
	driver, err := NewFrom(connection, {
		NKeySeed: "invalid-seed-that-must-not-be-read",
		RootCAs: {
			"missing-file-that-must-not-be-read",
		},
		Prefix:     "billing",
		QueueGroup: "workers",
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.owned || driver.Connection() != connection {
		t.Fatal("borrowed connection ownership changed")
	}

	if driver.prefix != "billing" || driver.queueGroup != "workers" {
		t.Fatal("borrowed connection routing settings were ignored")
	}
}

// TestNewLaterLayerReplacesEarlierSettings verifies a later literal replaces
// only the fields it sets, so it can repair an invalid earlier value before
// validation runs.
func TestNewLaterLayerReplacesEarlierSettings(t *testing.T) {
	t.Parallel()

	driver, err := New({
		NKeySeed: "invalid",
		Prefix:   "shipping",
	}, {
		NKeySeed: "",
		Prefix:   "billing",
	})

	if err == nil {
		t.Fatal("an empty later NKeySeed must not clear the earlier invalid one")
	}

	driver, err = New({
		Prefix:     "shipping",
		QueueGroup: "workers",
	}, {
		Prefix: "billing",
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.prefix != "billing" || driver.queueGroup != "workers" {
		t.Fatalf("prefix = %q, queue group = %q", driver.prefix, driver.queueGroup)
	}
}

// TestNewRejectsNegativeWaits verifies negative durations stay invalid and only
// zero selects the defaults.
func TestNewRejectsNegativeWaits(t *testing.T) {
	t.Parallel()

	for _, settings := range []Options{
		{
			Timeout: -1,
		},
		{
			ReconnectWait: -1,
		},
	} {
		if _, err := New(settings); err == nil {
			t.Fatalf("New(%v) accepted a negative duration", settings)
		}
	}
}
