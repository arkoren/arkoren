package schedule

import (
	"log/slog"

	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]). Loggers, telemetry and
// event buses are shared services and are never copied.
//
// Example:
//
//	scheduler := schedule.New(driver, {
//		Logger:    app.Logger(),
//		Telemetry: app.Telemetry(),
//	})
type Options struct {
	// Logger receives scheduler logs. Nil, the default, uses [slog.Default],
	// resolved at construction.
	Logger *slog.Logger

	// Telemetry receives the span and metrics of every scheduled run. Nil uses
	// [telemetry.Default], resolved each time a run starts, so calling
	// [telemetry.SetDefault] after [New] still takes effect.
	Telemetry *telemetry.Telemetry

	// Events receives [RunFailed], [RunSkipped], [TaskDeferred], and
	// [TaskCanceled]. Nil, the default, publishes nothing.
	Events *event.Bus
}
