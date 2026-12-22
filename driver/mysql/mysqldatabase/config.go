package mysqldatabase

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Options configures [New] and [NewFrom]. Every field is optional and its zero
// value leaves the database/sql setting unconfigured. When a constructor
// receives several literals, each non-zero field of a later one replaces the
// earlier value (see [options.Merge]). New rejects negative values with
// [ErrInvalidConfig]; NewFrom applies only positive values.
//
// Example:
//
//	driver, err := mysqldatabase.New(dsn, {
//		MaxOpenConns: 10,
//	})
//	if err != nil {
//		return err
//	}
//	return driver.Start(ctx)
type Options struct {
	// MaxOpenConns limits open connections when positive. Zero leaves the
	// database/sql setting unconfigured.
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

// invalidDSNError gives native parse failures a credential-safe message while
// preserving their original cause for deliberate errors.Is/errors.As inspection.
// Unwrapped native errors are not suitable for ordinary diagnostic output.
type invalidDSNError struct {
	// cause is the native parser failure, which can contain supplied DSN values.
	cause error
}

// Error omits native error text because even an invalid bool or duration value
// can contain credentials accidentally placed in the wrong DSN parameter.
func (*invalidDSNError) Error() string {
	return ErrInvalidConfig.Error() + ": invalid data source name"
}

// Unwrap preserves native error identity without including its text in Error.
// Callers inspecting it explicitly must not treat its message as redacted.
func (err *invalidDSNError) Unwrap() error {
	return err.cause
}

// Is adds the package configuration sentinel without dropping the native cause.
// This keeps New's configuration failures distinguishable from runtime failures.
func (*invalidDSNError) Is(target error) bool {
	return target == ErrInvalidConfig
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

// newFrom applies completed pool settings without replaying caller policies.
// It takes ownership of pool; only positive settings replace native limits.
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

// withParseTime adds the timestamp default only when the native parameter list
// omits parseTime. Like the native parser, it finds the database after the final
// slash and parameters after that database's first question mark. Credentials
// and Unix socket addresses may contain either delimiter and are left intact.
func withParseTime(dsn string) string {
	_, parameters, found := strings.Cut(dsn[strings.LastIndexByte(dsn, '/')+1:], "?")

	for parameter := range strings.SplitSeq(parameters, "&") {
		key, _, assigned := strings.Cut(parameter, "=")

		if key == "parseTime" && assigned {
			return dsn
		}
	}

	if found {
		return dsn + "&parseTime=true"
	}

	return dsn + "?parseTime=true"
}
