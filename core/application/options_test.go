package application

import (
	"log/slog"
	"testing"
	"time"

	"arkoren.dev/core/service/telemetry"
)

// TestOptionsDefaults checks the completed zero value: development, the 30
// second shutdown budget, readiness cadence, and nothing that exposes more than
// before (no debug level, no health details).
func TestOptionsDefaults(t *testing.T) {
	settings := complete(nil)

	if settings.Environment != Development {
		t.Fatalf("Environment = %q, want %q", settings.Environment, Development)
	}

	if settings.ShutdownTimeout != defaultShutdownTimeout {
		t.Fatalf("ShutdownTimeout = %v, want %v", settings.ShutdownTimeout, defaultShutdownTimeout)
	}

	if settings.ReadinessInterval != 5*time.Second || settings.ReadinessTimeout != 2*time.Second {
		t.Fatalf("readiness = %v/%v, want 5s/2s", settings.ReadinessInterval, settings.ReadinessTimeout)
	}

	if settings.Debug || settings.HealthDetails || settings.LogHandler != nil || settings.Telemetry != nil || settings.Name != "" {
		t.Fatalf("unexpected non-zero settings: %+v", settings)
	}
}

// TestOptionsEmptyLiteralMatchesNoLayers checks that an empty literal is the
// same as passing none.
func TestOptionsEmptyLiteralMatchesNoLayers(t *testing.T) {
	t.Parallel()

	got := complete([]Options{{}})
	want := complete(nil)

	if got.Environment != want.Environment || got.ShutdownTimeout != want.ShutdownTimeout || got.ReadinessInterval != want.ReadinessInterval {
		t.Fatalf("empty literal = %+v, no layers = %+v", got, want)
	}
}

// TestOptionsApply verifies every field reaches the completed settings.
func TestOptionsApply(t *testing.T) {
	t.Parallel()

	handle := telemetry.New(nil)
	build := func(slog.Leveler) slog.Handler {
		return slog.DiscardHandler
	}
	settings := complete([]Options{{
		Name:              "billing",
		Version:           "1.2.3",
		Environment:       Production,
		Debug:             true,
		HealthDetails:     true,
		ShutdownTimeout:   time.Second,
		ReadinessInterval: time.Second,
		ReadinessTimeout:  time.Minute,
		LogHandler:        build,
		Telemetry:         handle,
	}})

	if settings.Name != "billing" || settings.Version != "1.2.3" || settings.Environment != Production ||
		!settings.Debug || !settings.HealthDetails || settings.ShutdownTimeout != time.Second ||
		settings.ReadinessInterval != time.Second || settings.ReadinessTimeout != time.Minute ||
		settings.LogHandler == nil || settings.Telemetry != handle {
		t.Fatalf("options not applied: %+v", settings)
	}
}

// TestOptionsLaterLiteralReplacesOnlyItsFields checks that a later literal
// changes the fields it sets and keeps the rest of the earlier literal.
func TestOptionsLaterLiteralReplacesOnlyItsFields(t *testing.T) {
	t.Parallel()

	settings := complete([]Options{{
		Environment:     Staging,
		Debug:           true,
		ShutdownTimeout: time.Minute,
	}, {
		Environment: Production,
	}})

	if settings.Environment != Production || !settings.Debug || settings.ShutdownTimeout != time.Minute {
		t.Fatalf("settings = %+v", settings)
	}
}

// TestOptionsFalseCannotTurnOffEarlierTrue documents that the zero value is
// unset: a later literal cannot switch debug or health details back off.
func TestOptionsFalseCannotTurnOffEarlierTrue(t *testing.T) {
	t.Parallel()

	settings := complete([]Options{{
		Debug:         true,
		HealthDetails: true,
	}, {
		Debug:         false,
		HealthDetails: false,
	}})

	if !settings.Debug || !settings.HealthDetails {
		t.Fatalf("settings = %+v", settings)
	}
}

// TestOptionsNonPositiveDurationsSelectDefaults keeps the former meaning of a
// zero or negative duration: the default, never unlimited or immediate.
func TestOptionsNonPositiveDurationsSelectDefaults(t *testing.T) {
	t.Parallel()

	settings := complete([]Options{{
		ShutdownTimeout:   -1,
		ReadinessInterval: -time.Second,
		ReadinessTimeout:  -1,
	}})

	if settings.ShutdownTimeout != defaultShutdownTimeout || settings.ReadinessInterval != defaultReadinessInterval ||
		settings.ReadinessTimeout != 2*time.Second {
		t.Fatalf("settings = %+v", settings)
	}
}

// TestOptionsReadinessTimeoutFollowsInterval checks that the default timeout is
// two fifths of an explicit interval.
func TestOptionsReadinessTimeoutFollowsInterval(t *testing.T) {
	t.Parallel()

	if got := complete([]Options{{
		ReadinessInterval: 10 * time.Second,
	}}).ReadinessTimeout; got != 4*time.Second {
		t.Fatalf("ReadinessTimeout = %v, want 4s", got)
	}
}

// TestOptionsExplicitVersionWins checks that build metadata never overwrites an
// explicit version.
func TestOptionsExplicitVersionWins(t *testing.T) {
	t.Parallel()

	if got := complete([]Options{{
		Version: "2.0.0",
	}}).Version; got != "2.0.0" {
		t.Fatalf("Version = %q, want 2.0.0", got)
	}
}

// TestNewUsesOptions checks that New wires the runtime fields from the literal.
func TestNewUsesOptions(t *testing.T) {
	t.Parallel()

	handle := telemetry.New(nil)
	application := New({
		Environment: Staging,
		Debug:       true,
		Telemetry:   handle,
	})

	if application.Environment() != Staging || !application.Debug() || application.Telemetry() != handle {
		t.Fatalf("Environment() = %q, Debug() = %v", application.Environment(), application.Debug())
	}
}

// TestNewLogHandlerFactoryRunsOnceAfterMerge keeps handler construction after
// the literals are merged, with the final log level.
func TestNewLogHandlerFactoryRunsOnceAfterMerge(t *testing.T) {
	t.Parallel()

	factories := 0
	application := New({
		LogHandler: func(level slog.Leveler) slog.Handler {
			factories++

			if level.Level() != slog.LevelDebug {
				t.Fatal("handler factory ran before the final settings")
			}

			return slog.DiscardHandler
		},
	}, {
		Debug: true,
	})
	application.Logger().InfoContext(t.Context(), "record")

	if factories != 1 {
		t.Fatalf("factories = %d, want 1", factories)
	}
}

// TestNewLogHandlerPanicPropagates preserves the factory's panic value.
func TestNewLogHandlerPanicPropagates(t *testing.T) {
	t.Parallel()

	defer func() {
		if got := recover(); got != "factory failed" {
			t.Fatalf("panic = %v", got)
		}
	}()
	New({
		LogHandler: func(slog.Leveler) slog.Handler {
			panic("factory failed")
		},
	})
}

// TestNewSharesTelemetryAndIgnoresLaterEdits checks that the dependency stays
// shared while later edits of the literal change nothing.
func TestNewSharesTelemetryAndIgnoresLaterEdits(t *testing.T) {
	t.Parallel()

	handle := telemetry.New(nil)
	literal := Options{
		Name:      "first",
		Telemetry: handle,
	}
	application := New(literal)
	literal.Name = "changed"
	literal.Telemetry = nil

	if application.name != "first" || application.Telemetry() != handle {
		t.Fatalf("name = %q, telemetry shared = %v", application.name, application.Telemetry() == handle)
	}
}
