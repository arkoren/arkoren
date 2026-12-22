package problem_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"arkoren.dev/foundation/problem"
)

// TestHeaderCopiesInputValues prevents caller slices from changing responses.
func TestHeaderCopiesInputValues(t *testing.T) {
	t.Parallel()

	values := []string{"first"}
	p := problem.New({
		Headers: {
			"x-owned": values,
		},
	})

	values[0] = "changed"

	if got := serveDetails(p, "/", "").Header().Get("X-Owned"); got != "first" {
		t.Fatal(got)
	}
}

// TestDeriveHeaderCanonicalizesNameAndCopiesValues verifies that header names are canonicalized and the input slice is detached.
func TestDeriveHeaderCanonicalizesNameAndCopiesValues(t *testing.T) {
	t.Parallel()

	values := []string{"first", "second"}
	result := problem.BadRequest().Derive({
		Headers: {
			"x-trace": values,
		},
	})

	values[0] = "modified"

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Accept", "application/problem+json")
	recorder := httptest.NewRecorder()

	result.ServeHTTP(recorder, request)

	expected := []string{"first", "second"}

	if actual := recorder.Header().Values("X-Trace"); !reflect.DeepEqual(actual, expected) {
		t.Fatalf("expected header values %#v, got %#v", expected, actual)
	}
}
