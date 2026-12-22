package feature_test

import (
	"testing"

	"arkoren.dev/core/service/feature"
	"arkoren.dev/core/service/feature/memoryfeature"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

// TestLaterLiteralReplacesNameAndTelemetry verifies the last non-zero Name and
// Telemetry select what the facade reports while it keeps the live driver.
func TestLaterLiteralReplacesNameAndTelemetry(t *testing.T) {
	t.Parallel()

	fake := telemetrytest.New()
	driver := memoryfeature.New()
	flags := feature.New(driver, {
		Telemetry: telemetry.New(nil),
		Name:      "first",
	}, {
		Telemetry: fake.Telemetry(t),
		Name:      "primary",
	})

	checkout := feature.NewFlag("checkout", false)

	if err := driver.Set(checkout, true); err != nil {
		t.Fatal(err)
	}

	value, err := flags.Value(t.Context(), checkout, feature.Subject{})

	if err != nil {
		t.Fatal(err)
	}

	if !value {
		t.Fatal("published flags did not retain the live driver")
	}

	fake.AssertSpan(t, "feature evaluate", telemetry.String("feature_flag.provider.name", "primary"))
}
