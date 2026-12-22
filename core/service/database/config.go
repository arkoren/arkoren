package database

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/pagination"
	"arkoren.dev/core/service/telemetry"
)

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value, lists and groups whole (see [options.Merge]).
//
// Example:
//
//	db := database.New(driver, {
//		Namespace: "billing",
//	})
type Options struct {
	// Telemetry receives the spans and metrics of every operation. Nil uses
	// [telemetry.Default], resolved each time an operation runs, so calling
	// [telemetry.SetDefault] after [New] still takes effect.
	Telemetry *telemetry.Telemetry

	// System is the db.system.name attribute, such as "postgresql", "mysql",
	// or "sqlite". Empty derives it from the dialect the driver reports
	// through [Driver.Dialect], and falls back to "other_sql".
	System string

	// Namespace is the db.namespace attribute, usually the database name.
	// Empty omits it.
	Namespace string

	// QueryText records the compiled SQL verbatim as db.query.text. Bound
	// arguments are omitted, but literal values and comments are not redacted.
	// It is off by default to avoid automatically exporting sensitive SQL;
	// enable it only for SQL audited as safe to export.
	QueryText bool

	// CursorCodec signs and verifies the cursors of [Database.CursorPaginate]
	// and rejects cursors it did not sign with [pagination.ErrCursorDecode].
	// Nil leaves them unsigned plain base64 JSON, which a client can forge
	// (the position only; the query's own filters still apply). Switching an
	// existing deployment to a codec invalidates cursors clients already hold.
	CursorCodec *pagination.CursorCodec

	// Events receives [TransactionCommitted] and [TransactionRolledBack].
	// Nil, the default, publishes nothing.
	Events *event.Bus
}
