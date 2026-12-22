package application

import (
	"cmp"
	"log/slog"
	"os"
	"runtime/debug"
	"time"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/telemetry"
)

// defaultShutdownTimeout bounds the shutdown performed by
// [Application.Run] unless [Options.ShutdownTimeout] says otherwise.
const defaultShutdownTimeout = 30 * time.Second

// defaultReadinessInterval is the cadence used when no positive interval is set.
const defaultReadinessInterval = 5 * time.Second

// readinessTimeoutMultiplier selects two fifths of the completed interval.
const readinessTimeoutMultiplier = 2

// readinessTimeoutDivisor completes the default timeout ratio.
const readinessTimeoutDivisor = 5

// cleanupTimeout supplies a minimum uncanceled cleanup budget on rollback and
// shutdown, so resource releases still get a usable context after cancellation.
const cleanupTimeout = 10 * time.Second

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]), so a shared base can be
// refined per process. A field cannot be reset to zero by a later literal: a
// true Debug or HealthDetails stays on. New does no lifecycle I/O; the
// dependencies (Telemetry, LogHandler) stay shared with the caller.
//
// Example:
//
//	app := application.New({
//		Name:        "billing",
//		Environment: application.Production,
//	})
type Options struct {
	// Name is the service name. When set, the logger carries it as the
	// service attribute and telemetry drivers receive it as the resource's
	// service name. Empty, the default, omits both.
	Name string

	// Version is the service version. When set, the logger carries it as the
	// version attribute and telemetry drivers receive it in the resource.
	// Empty selects the main module version stamped into the binary by the go
	// command (a tag such as v1.4.0 or a pseudo-version), and stays empty
	// when the binary has none.
	Version string

	// Environment is the deployment environment. Empty selects [Development].
	Environment Environment

	// Debug lowers the log level to debug in every environment. False, the
	// default, logs at info level.
	Debug bool

	// ShutdownTimeout bounds the shutdown performed by [Application.Run].
	// Zero or negative selects 30 seconds.
	ShutdownTimeout time.Duration

	// ReadinessInterval is the ticker cadence for background readiness
	// passes. The first pass starts immediately; later passes wait for a
	// tick, not a full interval after completion. Passes never overlap, and
	// slow checks can delay the next pass. A result older than three
	// intervals counts as not ready. Zero or negative selects 5 seconds.
	ReadinessInterval time.Duration

	// ReadinessTimeout bounds each readiness pass. Checks must honor
	// cancellation: the application waits for all callbacks and cannot
	// forcibly interrupt them. Zero or negative selects two fifths of the
	// final interval (2 seconds by default).
	ReadinessTimeout time.Duration

	// HealthDetails includes failing check errors in verbose readiness and
	// MCP health diagnostics. False, the default, reports "reason withheld"
	// instead of backend error text, which can contain internals; enable it
	// only when every affected diagnostic endpoint is operator-protected.
	// It does not change trusted in-process check or event values.
	HealthDetails bool

	// LogHandler builds the log handler from the application's level variable
	// so that [Application.SetLogLevel] keeps working; handlers should honor
	// it. Nil, the default, selects text output with source locations for
	// [Development] and JSON otherwise. The factory runs once inside [New],
	// after the literals are merged, with the final log level; its panics
	// propagate.
	LogHandler func(level slog.Leveler) slog.Handler

	// Telemetry is the handle the application starts after composition and
	// stops after cleanup; [Application.Telemetry] returns the same handle, so
	// callers must not start or stop it separately. Nil, the default, supplies
	// a no-op handle unless [Composer.MCPTools] attaches diagnostic capture.
	// Logger correlation needs only a valid span context, not this setting.
	Telemetry *telemetry.Telemetry
}

// complete merges layers and resolves every default, returning the settings
// [New] wires. The result is an independent value; Telemetry and LogHandler
// stay shared.
func complete(layers []Options) Options {
	settings := options.Merge(layers)

	settings.Environment = cmp.Or(settings.Environment, Development)

	if settings.Version == "" {
		settings.Version = mainVersion(debug.ReadBuildInfo())
	}

	if settings.ShutdownTimeout <= 0 {
		settings.ShutdownTimeout = defaultShutdownTimeout
	}

	if settings.ReadinessInterval <= 0 {
		settings.ReadinessInterval = defaultReadinessInterval
	}

	if settings.ReadinessTimeout <= 0 {
		settings.ReadinessTimeout = settings.ReadinessInterval * readinessTimeoutMultiplier / readinessTimeoutDivisor
	}

	return settings
}

// newDefaultHandler returns the handler for environment: human-readable
// text with source locations for [Development], JSON otherwise.
func newDefaultHandler(environment Environment, level slog.Leveler) slog.Handler {
	if environment == Development {
		return slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			AddSource: true,
			Level:     level,
		})
	}

	return slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: level,
	})
}
