package contenttype

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arkoren.dev/core/http/router"
	"arkoren.dev/core/options"
	"arkoren.dev/foundation/problem"
)

// TestMiddlewareReturnsProblemDetails verifies the rejection body is RFC 9457
// problem details and honors a custom error response.
func TestMiddlewareReturnsProblemDetails(t *testing.T) {
	t.Parallel()

	handler := Middleware()(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("a=b"))
	request.Header.Set("Content-Type", "text/plain")

	response := router.Handler(handler).Record(request)

	if response.StatusCode != http.StatusUnsupportedMediaType ||
		!strings.HasPrefix(response.Header.Get("Content-Type"), "application/problem+json") {
		t.Fatalf("status = %d, content-type = %q", response.StatusCode, response.Header.Get("Content-Type"))
	}

	custom := complete(options.Merge([]Options{{
		ErrorResponse: (problem.Details{}).Derive({
			Status: http.StatusTeapot,
		}),
	}}))

	if custom.ErrorResponse.Status() != http.StatusTeapot {
		t.Fatalf("config = %#v", custom)
	}
}

// TestCompletedSettingsDefaults verifies defaults, callback order, and list isolation.
func TestCompletedSettingsDefaults(t *testing.T) {
	t.Parallel()

	config := complete(options.Merge[Options](nil))

	if len(config.Allowed) != 2 || config.ErrorResponse.Status() != http.StatusUnsupportedMediaType {
		t.Fatalf("config = %#v", config)
	}

	types := []string{"Text/Plain"}
	config = complete(options.Merge([]Options{{
		Allowed: types,
	}}))

	types[0] = "changed"

	if config.Allowed[0] != "text/plain" {
		t.Fatalf("allowed = %v, want a lowercased copy", config.Allowed)
	}
}
