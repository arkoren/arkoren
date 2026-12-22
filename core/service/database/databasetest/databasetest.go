package databasetest

import (
	"testing"
	"time"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/database"
	"arkoren.dev/core/service/database/databasetest/internal/suite"
)

// defaultTimeout bounds each subtest's operations unless [Options.Timeout]
// overrides it.
const defaultTimeout = 30 * time.Second

// Options configures [Run]. Every field is optional; a later literal replaces
// the non-zero fields of an earlier one (see [options.Merge]).
//
// Example:
//
//	databasetest.Run(t, newDriver, {
//		Timeout: time.Minute,
//	})
type Options struct {
	// Timeout bounds the context handed to each subtest, for slow remote
	// databases. Zero or negative keeps the default of 30 seconds.
	Timeout time.Duration
}

// Run executes the conformance suite against drivers returned by newDriver.
//
// newDriver is called once per subtest and must return a driver connected to
// an empty or disposable database, registering any cleanup on t. Run creates
// and drops its own tables and never touches other ones.
//
// Run reports every deviation with t.Errorf or t.Fatalf in a subtest named
// after the behavior.
//
// Example:
//
//	databasetest.Run(t, func(t *testing.T) database.Driver {
//		return newTestDriver(t)
//	}, {
//		Timeout: time.Minute,
//	})
func Run(t *testing.T, newDriver func(t *testing.T) database.Driver, layers ...Options) {
	t.Helper()

	settings := options.Merge(layers)

	if settings.Timeout <= 0 {
		settings.Timeout = defaultTimeout
	}

	suite.Run(t, newDriver, settings.Timeout)
}
