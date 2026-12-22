package bodylimit_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arkoren.dev/core/http/middleware/bodylimit"
	"arkoren.dev/core/http/request"
	"arkoren.dev/core/http/router"
)

// rejectsDeclared reports whether a request that declares size bytes is
// rejected before the handler runs.
func rejectsDeclared(layers []bodylimit.Options, size int64) bool {
	handler := bodylimit.Middleware(layers...)(func(http.ResponseWriter, *http.Request) error {
		return nil
	})
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
	req.ContentLength = size

	return errors.Is(handler(httptest.NewRecorder(), req), request.ErrBodyTooLarge)
}

// TestOmittedZeroAndNegativeLimitsUseTheDefault checks that no value turns the
// ceiling off: omitted, zero, -1 and other negative limits all keep the default.
func TestOmittedZeroAndNegativeLimitsUseTheDefault(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]bodylimit.Options{
		nil,
		{
			{
				Limit: 0,
			},
		},
		{
			{
				Limit: -1,
			},
		},
		{
			{
				Limit: -1 << 40,
			},
		},
	} {
		if rejectsDeclared(layers, request.DefaultMaxBodySize) {
			t.Errorf("%v rejected a body at the default limit", layers)
		}

		if !rejectsDeclared(layers, request.DefaultMaxBodySize+1) {
			t.Errorf("%v accepted a body over the default limit", layers)
		}
	}
}

// TestLaterLayerReplacesLimit checks that the last non-zero limit wins and an
// unset later layer keeps the earlier one.
func TestLaterLayerReplacesLimit(t *testing.T) {
	t.Parallel()

	layers := []bodylimit.Options{{
		Limit: 10,
	}, {
		Limit: 20,
	}, {}}

	if rejectsDeclared(layers, 20) || !rejectsDeclared(layers, 21) {
		t.Fatal("later limit did not replace the earlier one")
	}
}

// TestConfiguredLimitComposesWithRouter keeps the middleware usable as router
// middleware with an explicit literal.
func TestConfiguredLimitComposesWithRouter(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Use(bodylimit.Middleware(bodylimit.Options{
		Limit: 4,
	}))
	routes.Post("/", func(http.ResponseWriter, *http.Request) error {
		return nil
	}, router.Operation{
		Summary: "Accept a body.",
	})

	recorder := httptest.NewRecorder()
	routes.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/", strings.NewReader("12345")))

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", recorder.Code)
	}
}
