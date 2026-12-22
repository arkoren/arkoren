package restateschedule

import (
	"log/slog"
	"time"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When the constructor receives several
// literals, each non-zero field of a later one replaces the earlier value (see
// [options.Merge]); a field cannot be reset to zero by a later literal. The
// host and logger remain shared dependencies.
//
// Example:
//
//	driver, err := restateschedule.New(restate.New(), {
//		Prefix:     "orders",
//		MaxRunTime: 10 * time.Minute,
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = driver
type Options struct {
	// Prefix names the Restate services: "arkoren" gives ArkorenSchedule,
	// ArkorenScheduleIndex, and ArkorenRunner. Dots, dashes, and other
	// separators are dropped and the next letter is upper-cased. Empty selects
	// "arkoren".
	//
	// Example:
	//
	//	record := restateschedule.Options{
	//		Prefix: "orders",
	//	}
	//	_ = record.Prefix
	Prefix string

	// MaxRunTime bounds one run, as the abort and inactivity timeout of the
	// Tick and Run handlers. Zero selects one hour; any negative value keeps
	// the Restate server defaults, as before.
	//
	// Example:
	//
	//	record := restateschedule.Options{
	//		MaxRunTime: 10 * time.Minute,
	//	}
	//	_ = record.MaxRunTime
	MaxRunTime time.Duration

	// Logger receives driver log lines. Nil selects [slog.Default].
	//
	// Example:
	//
	//	record := restateschedule.Options{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}
