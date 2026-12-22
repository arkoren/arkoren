package ratelimit

import (
	"net/http"
	"testing"
	"time"

	"arkoren.dev/core/service/cache"
	"arkoren.dev/foundation/problem"

	"arkoren.dev/core/service/cache/memorycache"
)

// TestCompletedSettingsReturnsIndependentErrorResponses verifies independent defaults.
func TestCompletedSettingsReturnsIndependentErrorResponses(t *testing.T) {
	t.Parallel()

	first := complete([]Options{})

	first.ErrorResponse = first.ErrorResponse.Derive({
		Extensions: {
			"retry_after": "later",
		},
	})

	second := complete([]Options{})

	if second.ErrorResponse.Extensions() != nil || second.ErrorResponse.Status() != ErrRateLimited.Status() ||
		second.ErrorResponse.Title() != ErrRateLimited.Title() {
		t.Fatalf("second config = %#v", second)
	}
}

// TestCompletedSettingsAppliesLayers verifies each setting after replacement.
func TestCompletedSettingsAppliesLayers(t *testing.T) {
	t.Parallel()

	config := complete([]Options{{
		Limit: 1,
	}, {
		Limit:  5,
		Window: time.Second,
		KeyFunc: func(*http.Request) string {
			return "k"
		},
		Namespace: cache.NewNamespace[int64]("p"),
		ErrorResponse: (problem.Details{}).Derive({
			Status: http.StatusTeapot,
		}),
	}, {}})

	if config.Limit != 5 || config.Window != time.Second || config.KeyFunc(nil) != "k" ||
		config.Namespace.Name() != "p" || config.ErrorResponse.Status() != http.StatusTeapot {
		t.Fatalf("config = %#v", config)
	}
}

// TestCompletedSettingsFillsZeroValues verifies defaults after replacement.
func TestCompletedSettingsFillsZeroValues(t *testing.T) {
	t.Parallel()

	config := complete([]Options{{}})

	if config.Limit != 60 || config.Window != time.Minute || config.KeyFunc == nil ||
		config.ErrorResponse.Status() != http.StatusTooManyRequests {
		t.Fatalf("config = %#v", config)
	}
}

// TestMiddlewareAcceptsNoLiterals checks omitted and empty layer lists build
// the default limiter.
func TestMiddlewareAcceptsNoLiterals(t *testing.T) {
	t.Parallel()

	var omitted []Options
	Middleware(cache.New(memorycache.New()), omitted...)
	Middleware(cache.New(memorycache.New()), []Options{}...)
	Middleware(cache.New(memorycache.New()), {})
}
