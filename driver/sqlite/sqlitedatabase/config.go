package sqlitedatabase

import (
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Options configures [New] and [NewFrom]. Every field is optional and its zero
// value leaves the database/sql setting unconfigured, except that [New] limits
// an in-memory database to one connection when MaxOpenConns is zero. When a
// constructor receives several literals, each non-zero field of a later one
// replaces the earlier value (see [options.Merge]). New rejects negative values
// with [ErrInvalidConfig]; NewFrom applies only positive values.
//
// Example:
//
//	driver, err := sqlitedatabase.New("app.db", {
//		MaxOpenConns: 10,
//	})
//	if err != nil {
//		return err
//	}
//	return driver.Start(ctx)
type Options struct {
	// MaxOpenConns limits open connections when positive. Zero leaves the
	// database/sql setting unconfigured; [New] then uses one connection for
	// in-memory databases.
	MaxOpenConns int

	// MaxIdleConns limits idle connections when positive. Zero leaves the
	// database/sql setting unconfigured.
	MaxIdleConns int

	// ConnMaxLifetime limits connection reuse when positive. Zero leaves it
	// unconfigured.
	ConnMaxLifetime time.Duration

	// ConnMaxIdleTime limits connection idle time when positive. Zero leaves it
	// unconfigured.
	ConnMaxIdleTime time.Duration
}

// memoryDSN recognizes memory databases using native filename and URI parameter
// boundaries, never substrings in ordinary paths. Malformed URI escapes return
// false here; native opening remains responsible for reporting DSN errors.
func memoryDSN(dsn string) bool {
	name, parameters, _ := strings.Cut(dsn, "?")

	if name == ":memory:" {
		return true
	}

	if !strings.HasPrefix(name, "file:") {
		return false
	}

	name, err := url.PathUnescape(strings.TrimPrefix(name, "file:"))

	if err != nil {
		return false
	}

	if name == ":memory:" {
		return true
	}

	values, err := url.ParseQuery(parameters)

	return err == nil && values.Get("mode") == "memory"
}

// validate rejects a blank dsn and negative pool limits.
func validate(dsn string, settings Options) error {
	if strings.TrimSpace(dsn) == "" {
		return fmt.Errorf("%w: data source name cannot be blank", ErrInvalidConfig)
	}

	if min(settings.MaxOpenConns, settings.MaxIdleConns) < 0 {
		return fmt.Errorf("%w: pool limits cannot be negative", ErrInvalidConfig)
	}

	if min(settings.ConnMaxLifetime, settings.ConnMaxIdleTime) < 0 {
		return fmt.Errorf("%w: pool limits cannot be negative", ErrInvalidConfig)
	}

	return nil
}

// newFrom applies completed settings without replaying caller policies.
// It takes ownership of pool and does not alter its DSN or memory policy.
func newFrom(pool *sql.DB, settings Options) *Driver {
	if settings.MaxOpenConns > 0 {
		pool.SetMaxOpenConns(settings.MaxOpenConns)
	}

	if settings.MaxIdleConns > 0 {
		pool.SetMaxIdleConns(settings.MaxIdleConns)
	}

	if settings.ConnMaxLifetime > 0 {
		pool.SetConnMaxLifetime(settings.ConnMaxLifetime)
	}

	if settings.ConnMaxIdleTime > 0 {
		pool.SetConnMaxIdleTime(settings.ConnMaxIdleTime)
	}

	return &Driver{
		db:   pool,
		pool: pool,
	}
}

// withTimeFormat appends _time_format=sqlite to dsn unless it already sets
// _time_format. modernc.org/sqlite reads the parameter after the first "?",
// for plain paths, ":memory:", and "file:" URIs alike, and ignores it when
// opening the file. A blank dsn is returned unchanged so [New] reports it.
func withTimeFormat(dsn string) string {
	if dsn == "" {
		return dsn
	}

	_, parameters, found := strings.Cut(dsn, "?")

	for parameter := range strings.SplitSeq(parameters, "&") {
		key, _, assigned := strings.Cut(parameter, "=")

		if key == "_time_format" && assigned {
			return dsn
		}
	}

	if found {
		return dsn + "&_time_format=sqlite"
	}

	return dsn + "?_time_format=sqlite"
}
