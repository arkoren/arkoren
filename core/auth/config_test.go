package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"arkoren.dev/core/http/router"
	"arkoren.dev/foundation/problem"
)

// TestRequireLaterLiteralReplacesErrorResponse verifies that the last literal
// with a non-zero ErrorResponse wins, and that an empty literal keeps it.
func TestRequireLaterLiteralReplacesErrorResponse(t *testing.T) {
	t.Parallel()

	handler := Require(MiddlewareOptions{
		ErrorResponse: problem.Forbidden(),
	}, MiddlewareOptions{
		ErrorResponse: problem.NotFound(),
	}, {})(func(http.ResponseWriter, *http.Request) error { return nil })

	err := handler(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	details, ok := err.(problem.Details)

	if !ok || details.Status() != http.StatusNotFound {
		t.Fatalf("error = %v, want the later 404 problem", err)
	}
}

// TestRequireZeroErrorResponseIsDefault verifies that a zero problem gives the
// 401 Bearer challenge.
func TestRequireZeroErrorResponseIsDefault(t *testing.T) {
	t.Parallel()

	var next router.Handler = func(http.ResponseWriter, *http.Request) error { return nil }

	err := Require()(next)(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	details, ok := err.(problem.Details)

	if !ok || details.Status() != http.StatusUnauthorized {
		t.Fatalf("error = %v, want 401", err)
	}
}
