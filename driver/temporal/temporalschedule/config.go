package temporalschedule

import (
	"log/slog"
	"time"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When the constructor receives several
// literals, each non-zero field of a later one replaces the earlier value (see
// [options.Merge]); a field cannot be reset to zero by a later literal. The
// supplied host and logger remain shared dependencies.
//
// Example:
//
//	driver, err := temporalschedule.New(temporal.New(), {
//		Prefix:     "orders",
//		MaxRunTime: 10 * time.Minute,
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = driver
type Options struct {
	// Prefix starts the name of every workflow, activity, schedule ID, and
	// deferred workflow ID. Empty selects "arkoren". Schedules whose ID starts
	// with Prefix and a hyphen are managed by the driver and may be deleted.
	//
	// Example:
	//
	//	record := temporalschedule.Options{
	//		Prefix: "orders",
	//	}
	//	_ = record.Prefix
	Prefix string

	// MaxRunTime bounds one run when the entry has no timeout. Zero selects
	// one hour. A negative value also selects one hour: it never disables the
	// activity bound. A positive entry timeout overrides this fallback.
	//
	// Example:
	//
	//	record := temporalschedule.Options{
	//		MaxRunTime: 10 * time.Minute,
	//	}
	//	_ = record.MaxRunTime
	MaxRunTime time.Duration

	// CatchupWindow is how far back Temporal fires missed runs after an
	// outage. Zero selects one minute, as does a negative value; use a
	// positive duration to change missed-tick recovery.
	//
	// Example:
	//
	//	record := temporalschedule.Options{
	//		CatchupWindow: time.Hour,
	//	}
	//	_ = record.CatchupWindow
	CatchupWindow time.Duration

	// Logger receives driver log lines. Nil selects [slog.Default].
	//
	// Example:
	//
	//	record := temporalschedule.Options{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}

const (
	// defaultPrefix is the name prefix [Options.Prefix] selects when empty.
	defaultPrefix = "arkoren"

	// defaultMaxRunTime is the run bound [Options.MaxRunTime] selects when it
	// is not positive.
	defaultMaxRunTime = time.Hour

	// defaultCatchupWindow is the window [Options.CatchupWindow] selects when
	// it is not positive.
	defaultCatchupWindow = time.Minute
)
