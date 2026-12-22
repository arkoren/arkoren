package restateworkflow

import (
	"log/slog"
)

// DriverOptions configures [NewDriver]. Every field is optional and its zero
// value selects the default documented on the field. When the constructor
// receives several literals, each non-zero field of a later one replaces the
// earlier value (see [options.Merge]). The host and logger stay shared.
//
// Example:
//
//	driver, err := NewDriver(restate.New(), {
//		Prefix: "orders",
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = driver
type DriverOptions struct {
	// Prefix names the Restate services: "arkoren" and the workflow
	// "onboard" give the service ArkorenWf_onboard. Dots, dashes, and other
	// separators of the prefix are dropped and the next letter is
	// upper-cased. The runner and every driver that talks to it must use the
	// same prefix. Empty selects "arkoren".
	//
	// Example:
	//
	//	record := DriverOptions{
	//		Prefix: "orders",
	//	}
	//	_ = record.Prefix
	Prefix string

	// Logger receives log lines. Nil selects [slog.Default].
	//
	// Example:
	//
	//	record := DriverOptions{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}

// RunnerOptions configures [NewRunner]. Its fields and defaults match
// [DriverOptions]; later literals replace the non-zero fields of earlier ones
// (see [options.Merge]). Nil hosts and registries are construction errors, not
// optional settings.
//
// Example:
//
//	registry, err := workflow.Handlers()
//	if err != nil {
//		panic(err)
//	}
//	runner, err := NewRunner(restate.New(), registry, {
//		Prefix: "orders",
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = runner.Services()
type RunnerOptions struct {
	// Prefix names the Restate services as [DriverOptions.Prefix] does. The
	// runner and every driver that talks to it must use the same prefix. Empty
	// selects "arkoren".
	//
	// Example:
	//
	//	record := RunnerOptions{
	//		Prefix: "orders",
	//	}
	//	_ = record.Prefix
	Prefix string

	// Logger receives log lines. Nil selects [slog.Default].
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
// [Runner]. It has the fields of both option types, so each constructor
// converts its merged literal directly.
type settings DriverOptions
