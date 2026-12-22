package feature

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// DefaultName is the provider name reported in telemetry when [Options.Name]
// is empty.
//
// Example:
//
//	flags := feature.New(driver, {
//		Name: feature.DefaultName,
//	})
//	_ = flags.Driver()
const DefaultName = "default"

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]). The telemetry service,
// the event bus and the driver stay shared with the caller.
//
// Example:
//
//	flags := feature.New(driver, {
//		Name: "primary",
//	})
//	_ = flags.Driver()
type Options struct {
	// Telemetry receives the spans and metrics of every evaluation. Nil uses
	// [telemetry.Default], resolved each time an evaluation runs, so calling
	// [telemetry.SetDefault] after [New] still takes effect.
	Telemetry *telemetry.Telemetry

	// Name identifies the provider in the feature_flag.provider.name telemetry
	// attribute, which tells apart several [Flags] in one process. Choose a
	// short, fixed value such as "launchdarkly". Empty reports [DefaultName].
	Name string

	// Events receives [EvaluationFailed] when the driver fails an evaluation.
	// Nil, the default, publishes nothing. Listeners cannot change the
	// evaluated result.
	Events *event.Bus
}
