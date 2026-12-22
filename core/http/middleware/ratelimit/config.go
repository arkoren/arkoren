package ratelimit

import (
	"net/http"
	"reflect"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/options"
	"arkoren.dev/core/service/cache"
	"arkoren.dev/foundation/problem"
)

// Defaults applied by [Middleware] to every [Options] field left at its zero
// value.
const (
	// defaultLimit is the request count when [Options.Limit] is zero.
	defaultLimit = 60

	// defaultWindow is the window length when [Options.Window] is zero.
	defaultWindow = time.Minute
)

// Options configures [Middleware]. Every field is optional and its zero value
// selects the default named on the field. When several literals are passed, a
// later non-zero field replaces the earlier one (see [options.Merge]).
//
// Example:
//
//	r := router.New()
//	r.Use(ratelimit.Middleware(store, {
//		Limit:  1024,
//		Window: time.Second,
//	}))
type Options struct {
	// Limit is the number of requests allowed within Window. The default,
	// zero, is 60; positive int values are accepted without a float precision
	// limit. A negative count makes [Middleware] panic: a limit cannot be
	// turned off.
	Limit int

	// Window is the length of the sliding window over which Limit applies. The
	// default, zero, is one minute. Other values must be positive and at most
	// half the largest time.Duration, because counters and recovery intervals
	// span two windows; [Middleware] panics for an invalid window.
	Window time.Duration

	// KeyFunc extracts the client-specific portion of the cache key. The
	// default, nil, is the request's remote address reduced by [AddressKey].
	KeyFunc func(*http.Request) string

	// Namespace selects the counter namespace and separator. Window indices are
	// joined after the client key using the same separator, which also joins
	// the denied-event marker suffix. Counter and marker retention is always
	// twice Window, independently of the namespace TTL. The default, the zero
	// namespace, is cache.NewNamespace[int64]("arkoren:ratelimit"), so an
	// explicitly zero namespace no longer panics; an invalid namespace built
	// with [cache.NewNamespace] still does.
	Namespace cache.Namespace[int64]

	// ErrorResponse is returned when a request exceeds Limit. A completely zero
	// problem, the default, selects [ErrRateLimited]. A nonzero problem is
	// preserved even when its Status is zero: the HTTP renderer completes
	// absent members, including status 500, without changing the configured
	// identity, detail, headers, or extensions. Denial and event publication
	// do not depend on that rendered status.
	ErrorResponse problem.Details

	// Events receives [Exceeded]. The default, nil, publishes nothing.
	Events *event.Bus
}

// complete merges layers and replaces unset numeric, key, namespace and problem
// settings with their defaults. Status zero alone does not mean an absent
// problem: headers, causes, extensions, or other members can still be
// intentional configuration, and the HTTP renderer owns completion of those.
func complete(layers []Options) Options {
	config := options.Merge(layers)

	if config.Limit == 0 {
		config.Limit = defaultLimit
	}

	if config.Window == 0 {
		config.Window = defaultWindow
	}

	if config.KeyFunc == nil {
		config.KeyFunc = clientIP
	}

	if reflect.ValueOf(config.Namespace).IsZero() {
		config.Namespace = cache.NewNamespace[int64]("arkoren:ratelimit")
	}

	if reflect.ValueOf(config.ErrorResponse).IsZero() {
		config.ErrorResponse = ErrRateLimited
	}

	return config
}
