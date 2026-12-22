package restateworkflow

import (
	"log/slog"
	"testing"

	"arkoren.dev/core/service/workflow"
	host "arkoren.dev/driver/restate"
)

// TestDriverLaterLayerReplacesEarlier verifies later literals win field by field
// and that an unset field keeps the earlier value.
func TestDriverLaterLayerReplacesEarlier(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	component, err := NewDriver(host.New(), {
		Prefix: "first",
		Logger: logger,
	}, {
		Prefix: "application",
	})

	if err != nil {
		t.Fatal(err)
	}

	if component.config.Prefix != "application" || component.config.Logger != logger {
		t.Fatalf("merged settings = %+v", component.config)
	}
}

// TestDriverDefaults verifies omitted layers select the default prefix and logger.
func TestDriverDefaults(t *testing.T) {
	t.Parallel()

	component, err := NewDriver(host.New())

	if err != nil {
		t.Fatal(err)
	}

	if component.config.Prefix != "arkoren" || component.config.Logger != slog.Default() {
		t.Fatalf("default settings = %+v", component.config)
	}
}

// TestRunnerLaterLayerReplacesEarlier verifies later literals win field by field
// for the runner.
func TestRunnerLaterLayerReplacesEarlier(t *testing.T) {
	t.Parallel()

	registry, err := workflow.Handlers()

	if err != nil {
		t.Fatal(err)
	}

	component, err := NewRunner(host.New(), registry, {
		Prefix: "first",
	}, {
		Prefix: "application",
	})

	if err != nil {
		t.Fatal(err)
	}

	if component.config.Prefix != "application" || component.config.Logger != slog.Default() {
		t.Fatalf("merged settings = %+v", component.config)
	}
}
