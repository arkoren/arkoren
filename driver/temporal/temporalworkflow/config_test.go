package temporalworkflow

import (
	"log/slog"
	"testing"

	"arkoren.dev/core/service/workflow"
	host "arkoren.dev/driver/temporal"
)

// TestDriverLaterLayerReplacesEarlier verifies later literals win field by field
// and that an unset field keeps the earlier value.
func TestDriverLaterLayerReplacesEarlier(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	driver, err := NewDriver(host.New(), {
		Prefix: "first",
		Logger: logger,
	}, {
		Prefix: "application",
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.config.Prefix != "application" || driver.config.Logger != logger {
		t.Fatalf("merged settings = %+v", driver.config)
	}
}

// TestDriverDefaults verifies that omitted layers select the default prefix and
// logger.
func TestDriverDefaults(t *testing.T) {
	t.Parallel()

	driver, err := NewDriver(host.New())

	if err != nil {
		t.Fatal(err)
	}

	if driver.config.Prefix != DefaultPrefix || driver.config.Logger != slog.Default() {
		t.Fatalf("default settings = %+v", driver.config)
	}
}

// TestRunnerLaterLayerReplacesEarlier verifies later literals win field by
// field for the runner and flow into its driver.
func TestRunnerLaterLayerReplacesEarlier(t *testing.T) {
	t.Parallel()

	registry, err := workflow.Handlers()

	if err != nil {
		t.Fatal(err)
	}

	runner, err := NewRunner(host.New(), registry, {
		Prefix: "first",
	}, {
		Prefix: "application",
	})

	if err != nil {
		t.Fatal(err)
	}

	if runner.config.Prefix != "application" || runner.Driver().config.Prefix != "application" {
		t.Fatalf("merged settings = %+v", runner.config)
	}
}

// TestRunnerUsesRequiredRegistry verifies the positional registry supplies both
// runner execution and its client driver without becoming a runner setting.
func TestRunnerUsesRequiredRegistry(t *testing.T) {
	t.Parallel()

	registry, err := workflow.Handlers()

	if err != nil {
		t.Fatal(err)
	}

	runner, err := NewRunner(host.New(), registry, {
		Prefix: "orders",
	})

	if err != nil {
		t.Fatal(err)
	}

	if runner.registry != registry || runner.Driver().config.Registry != registry {
		t.Fatal("runner and driver did not retain the required registry")
	}
}

// TestRunnerRejectsMissingRegistry verifies required registration validation
// remains a constructor error rather than being bypassed by callback settings.
func TestRunnerRejectsMissingRegistry(t *testing.T) {
	t.Parallel()

	if _, err := NewRunner(host.New(), nil); err == nil {
		t.Fatal("nil required registry was accepted")
	}
}

// TestDriverOptionalRegistry verifies the driver-only setting retains the live
// registry dependency rather than introducing a configuration snapshot API.
func TestDriverOptionalRegistry(t *testing.T) {
	t.Parallel()

	registry, err := workflow.Handlers()

	if err != nil {
		t.Fatal(err)
	}

	driver, err := NewDriver(host.New(), {
		Registry: registry,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.config.Registry != registry {
		t.Fatal("driver lost its optional registry")
	}
}
