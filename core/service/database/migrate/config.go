package migrate

import (
	"log/slog"
	"time"

	"arkoren.dev/core/event"
)

// OutOfOrder says what [Migrator.Up] does with a pending migration that was
// added before a migration of the same group that already ran.
// Empty selects OutOfOrderWarn. The string values are stable configuration
// labels, not an ordered set. Other nonempty labels are invalid; Up and Status
// reject them before acquiring a session.
//
// Example:
//
//	migrator := migrate.New(db, {
//		OutOfOrder: migrate.OutOfOrderError,
//	})
type OutOfOrder string

const (
	// OutOfOrderWarn logs a warning and runs the migration. It is the default.
	OutOfOrderWarn OutOfOrder = "warn"

	// OutOfOrderAllow runs the migration without a warning.
	OutOfOrderAllow OutOfOrder = "allow"

	// OutOfOrderError fails with [ErrOutOfOrder] before any migration runs.
	OutOfOrderError OutOfOrder = "error"
)

const (
	// defaultTable is the default bookkeeping table.
	defaultTable = "arkoren_migrations"

	// defaultLockName is the default lock name.
	defaultLockName = "arkoren_migrations"

	// defaultLockTimeout is the default time to wait for the lock.
	defaultLockTimeout = 5 * time.Minute
)

// Options configures [New]. Every field is optional and its zero value selects
// the default named on it. When [New] receives several literals, each non-zero
// field of a later one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	migrator := migrate.New(db, {
//		Table:       "application_migrations",
//		LockTimeout: time.Minute,
//	})
type Options struct {
	// Logger receives migration logs. Nil uses [slog.Default].
	Logger *slog.Logger

	// Table is the bookkeeping table. Empty uses "arkoren_migrations".
	// Construction neither creates nor inspects the table; the first
	// [Migrator.Up] or [Migrator.Status] does. On MySQL, an unqualified name is
	// resolved against the retained session's current database before steps;
	// qualified names preserve their components. The operation then uses that
	// frozen target for metadata and all history SQL. Existing MySQL storage
	// must pass the package's binary-ledger verification; Table does not
	// authorize conversion or alter an existing ledger.
	Table string

	// LockName is the database lock that serializes migrators. Empty uses
	// "arkoren_migrations". Construction acquires no lock.
	LockName string

	// LockTimeout bounds session/pool acquisition and lock contention for
	// [Migrator.Up] and [Migrator.Status]. The timer stops before protected
	// preparation or migration work; caller cancellation still applies
	// throughout. Zero uses five minutes and a negative value waits until the
	// caller context ends. Expiry wraps both [ErrLockTimeout] and
	// [context.DeadlineExceeded]; caller cancellation is not a lock timeout.
	LockTimeout time.Duration

	// OutOfOrder sets how out-of-order pending migrations are handled. Empty
	// selects [OutOfOrderWarn]. Another unknown label makes Up and Status fail
	// with [ErrInvalidMigration] before session acquisition or SQL.
	OutOfOrder OutOfOrder

	// Events receives [Applied] and [Failed]. Nil, the default, publishes
	// nothing; listeners cannot change the outcome.
	Events *event.Bus
}
