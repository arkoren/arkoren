package secret_test

import (
	"context"
	"errors"
	"testing"

	"arkoren.dev/core/event"
	"arkoren.dev/core/service/secret"
	"arkoren.dev/core/service/secret/memorysecret"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

// TestLaterLiteralReplacesServices verifies that the last non-zero Telemetry
// and Events fields select the shared services that observe an operation.
func TestLaterLiteralReplacesServices(t *testing.T) {
	t.Parallel()

	fake := telemetrytest.New()
	other := telemetrytest.New()
	bus := event.New()
	unused := event.New()
	notifications := 0
	unusedNotifications := 0
	bus.Listen(secret.MutationSucceeded, func(context.Context, secret.MutationEvent) error {
		notifications++

		return errors.New("listener failure cannot replace result")
	})
	unused.Listen(secret.MutationSucceeded, func(context.Context, secret.MutationEvent) error {
		unusedNotifications++

		return nil
	})

	store := secret.New(memorysecret.New(), {
		Telemetry: other.Telemetry(t),
		Events:    unused,
	}, {
		Telemetry: fake.Telemetry(t),
		Events:    bus,
	})

	if _, err := store.Put(t.Context(), "private", nil); err != nil {
		t.Fatal(err)
	}

	if notifications != 1 || unusedNotifications != 0 || len(fake.Spans()) != 1 || len(other.Spans()) != 0 {
		t.Fatalf("notifications=%d unused=%d spans=%d other=%d",
			notifications, unusedNotifications, len(fake.Spans()), len(other.Spans()))
	}
}
