package postgresdatabase

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Options configures [New]. [NewFrom] takes none because pgxpool limits are
// fixed when a pool is created. Every field is optional and its zero value keeps
// the pgxpool default. When New receives several literals, each non-zero field
// of a later one replaces the earlier value (see [options.Merge]). New rejects
// negative values with [ErrInvalidConfig].
//
// Example:
//
//	driver, err := postgresdatabase.New(dsn, {
//		MaxOpenConns: 10,
//	})
//	if err != nil {
//		return err
//	}
//	return driver.Start(ctx)
type Options struct {
	// MaxOpenConns limits open connections when positive; it is the pgxpool
	// MaxConns setting. Zero keeps the pgxpool default of the larger of four and
	// the number of CPUs.
	MaxOpenConns int

	// MaxIdleConns is accepted for symmetry with the other SQL drivers and has
	// no effect: pgxpool has no idle limit, it closes connections idle for
	// longer than ConnMaxIdleTime instead.
	MaxIdleConns int

	// ConnMaxLifetime limits connection reuse when positive; it is the pgxpool
	// MaxConnLifetime setting. Zero keeps the pgxpool default of one hour.
	ConnMaxLifetime time.Duration

	// ConnMaxIdleTime limits connection idle time when positive; it is the
	// pgxpool MaxConnIdleTime setting. Zero keeps the pgxpool default of thirty
	// minutes.
	ConnMaxIdleTime time.Duration
}

// invalidDSNError hides native parse text, whose best-effort password redaction
// cannot cover every malformed DSN. The unmodified cause remains discoverable
// for explicit inspection, but its own message is not safe diagnostic output.
type invalidDSNError struct {
	// cause retains the native parser error and its original DSN privately.
	cause error
}

// Error returns a fixed diagnostic rather than copying native DSN fragments.
// Even a malformed password or an accidentally secret option stays out of it.
func (*invalidDSNError) Error() string {
	return ErrInvalidConfig.Error() + ": invalid data source name"
}

// Unwrap preserves the native cause for errors.Is and errors.As inspection.
// Callers must not log unwrapped native messages as if they were redacted.
func (err *invalidDSNError) Unwrap() error {
	return err.cause
}

// Is associates the safe diagnostic with the package configuration sentinel.
// Native error matching continues through Unwrap rather than being replaced.
func (*invalidDSNError) Is(target error) bool {
	return target == ErrInvalidConfig
}

// validate rejects missing DSNs and negative limits before native parsing.
// NewFrom deliberately does not validate or modify an already-created pool.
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

// nativePoolConfig parses the DSN and overlays positive completed settings on
// pgx defaults. Eager minima are rejected rather than silently disabled, and the
// maintenance period must support time.NewTicker. MaxIdleConns has no equivalent.
func nativePoolConfig(dsn string, settings Options) (*pgxpool.Config, error) {
	poolConfig, err := pgxpool.ParseConfig(dsn)

	if err != nil {
		return nil, &invalidDSNError{cause: err}
	}

	if poolConfig.MinConns != 0 || poolConfig.MinIdleConns != 0 {
		return nil, fmt.Errorf("%w: nonzero pool minima require a startup-created pool and NewFrom", ErrInvalidConfig)
	}

	if poolConfig.HealthCheckPeriod <= 0 {
		return nil, fmt.Errorf("%w: pool_health_check_period must be positive", ErrInvalidConfig)
	}

	if settings.MaxOpenConns > 0 {
		poolConfig.MaxConns = int32(min(settings.MaxOpenConns, math.MaxInt32))
	}

	if settings.ConnMaxLifetime > 0 {
		poolConfig.MaxConnLifetime = settings.ConnMaxLifetime
	}

	if settings.ConnMaxIdleTime > 0 {
		poolConfig.MaxConnIdleTime = settings.ConnMaxIdleTime
	}

	return poolConfig, nil
}
