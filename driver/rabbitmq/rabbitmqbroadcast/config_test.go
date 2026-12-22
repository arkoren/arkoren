package rabbitmqbroadcast

import (
	"errors"
	"log/slog"
	"testing"
)

// TestNewPublishesExchange checks the exchange of the merged literals reaches
// the driver and an empty one selects the default.
func TestNewPublishesExchange(t *testing.T) {
	t.Parallel()

	driver, err := New("amqp://localhost:5672/", {
		Exchange: "shipping.events",
	}, {
		Exchange: "billing.events",
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.exchange != "billing.events" {
		t.Fatalf("exchange = %q", driver.exchange)
	}

	driver, err = New("amqp://localhost:5672/")

	if err != nil {
		t.Fatal(err)
	}

	if driver.exchange != DefaultAMQPExchange {
		t.Fatalf("default exchange = %q", driver.exchange)
	}
}

// TestNewRejectsBlankURL checks the required URL is validated at construction.
func TestNewRejectsBlankURL(t *testing.T) {
	t.Parallel()

	if _, err := New(" "); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("error = %v, want invalid configuration", err)
	}
}

// TestNewFromRejectsNilConnection checks a nil borrowed connection is an
// error rather than a driver that would fail on first use.
func TestNewFromRejectsNilConnection(t *testing.T) {
	t.Parallel()

	if _, err := NewFrom(nil, {
		Exchange: "billing.events",
	}); err == nil {
		t.Fatal("nil connection accepted")
	}
}

// TestNewUsesLogger checks the supplied logger is shared, not replaced.
func TestNewUsesLogger(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	driver, err := New("amqp://localhost:5672/", {
		Logger: logger,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.logger != logger {
		t.Fatal("Logger was ignored")
	}
}
