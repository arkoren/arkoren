package temporalworkflow

import (
	"log/slog"

	"arkoren.dev/core/service/workflow"
)

// DefaultPrefix is the name prefix used when [DriverOptions.Prefix] or
// [RunnerOptions.Prefix] is empty.
//
// Example:
//
//	driver, err := NewDriver(temporal.New(), {
//		Prefix: DefaultPrefix,
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = driver
const DefaultPrefix = "arkoren"

// DriverOptions configures [NewDriver]. Every field is optional. When the
// constructor receives several literals, each non-zero field of a later one
// replaces the earlier value (see [options.Merge]). Dependencies and native SDK
// internals keep their existing ownership.
//
// Example:
//
//	driver, err := NewDriver(temporal.New(), {
//		Prefix: "orders",
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = driver
type DriverOptions struct {
	// Prefix names the Temporal workflow types ("<prefix>-wf-<name>"), the
	// activity types ("<prefix>-step-<name>"), and the signals
	// ("<prefix>.sig.<name>"). Empty selects [DefaultPrefix]. A runner and the
	// drivers that talk to it must use the same prefix.
	//
	// Example:
	//
	//	record := DriverOptions{
	//		Prefix: "orders",
	//	}
	//	_ = record.Prefix
	Prefix string

	// Logger receives log lines of the driver. Nil selects [slog.Default].
	//
	// Example:
	//
	//	record := DriverOptions{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger

	// Registry lets a [Driver] know the workflows: it sets the Temporal
	// execution timeout from MaxDuration and returns [workflow.ErrNotFound]
	// for an unregistered name. A [Runner] fills it in for its own driver.
	// Without it the run has no server-side execution timeout; the runner
	// still enforces MaxDuration inside the workflow.
	//
	// Example:
	//
	//	registry, err := workflow.Handlers()
	//	if err != nil {
	//		panic(err)
	//	}
	//	record := DriverOptions{
	//		Registry: registry,
	//	}
	//	_ = record.Registry
	Registry *workflow.Registry
}

// RunnerOptions configures [NewRunner]. Every field is optional and later
// literals replace the non-zero fields of earlier ones (see [options.Merge]).
// There is no Registry field: the required registry argument of [NewRunner]
// supplies both the runner and its driver.
//
// Example:
//
//	registry, err := workflow.Handlers()
//	if err != nil {
//		panic(err)
//	}
//	runner, err := NewRunner(temporal.New(), registry, {
//		Prefix: "orders",
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = runner.Driver()
type RunnerOptions struct {
	// Prefix names the Temporal workflow types, activity types and signals as
	// [DriverOptions.Prefix] does. Empty selects [DefaultPrefix].
	//
	// Example:
	//
	//	record := RunnerOptions{
	//		Prefix: "orders",
	//	}
	//	_ = record.Prefix
	Prefix string

	// Logger receives log lines of the runner and its driver. Nil selects
	// [slog.Default].
	//
	// Example:
	//
	//	record := RunnerOptions{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}

// settings is the completed construction policy shared by a [Driver] and a
// [Runner]. It has the fields of [DriverOptions] so the driver constructor can
// convert its merged literal directly; the runner constructor fills Registry
// itself.
type settings DriverOptions
