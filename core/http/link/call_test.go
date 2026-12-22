package link

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestMiddlewareBindingRunsAtRequestTime checks that the request-binding
// function is stored, never called while constructing the middleware, and called
// once per request.
func TestMiddlewareBindingRunsAtRequestTime(t *testing.T) {
	t.Parallel()

	signer, err := New(signingFixture(t))

	if err != nil {
		t.Fatal(err)
	}

	bindings := 0
	middleware := Middleware(signer, MiddlewareOptions{
		BindRequest: func(*http.Request) ([]byte, error) {
			bindings++

			return []byte("account revision"), nil
		},
	})

	if bindings != 0 {
		t.Fatal("runtime binding ran eagerly")
	}

	signed, err := signer.Sign("/reset", CallOptions{
		Binding: NewBinding([]byte("account revision")),
	})

	if err != nil {
		t.Fatal(err)
	}

	handler := middleware(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	if err := handler(httptest.NewRecorder(), httptest.NewRequest("GET", signed, nil)); err != nil {
		t.Fatal(err)
	}

	if bindings != 1 {
		t.Fatalf("binding calls = %d, want 1 at request time", bindings)
	}
}

// TestMiddlewareLaterLayerReplacesBinding checks that a later literal's
// BindRequest replaces the earlier one.
func TestMiddlewareLaterLayerReplacesBinding(t *testing.T) {
	t.Parallel()

	signer, err := New(signingFixture(t))

	if err != nil {
		t.Fatal(err)
	}

	middleware := Middleware(signer, MiddlewareOptions{
		BindRequest: func(*http.Request) ([]byte, error) {
			t.Fatal("replaced binding function ran")

			return nil, nil
		},
	}, MiddlewareOptions{
		BindRequest: func(*http.Request) ([]byte, error) {
			return []byte("later"), nil
		},
	})

	signed, err := signer.Sign("/reset", CallOptions{
		Binding: NewBinding([]byte("later")),
	})

	if err != nil {
		t.Fatal(err)
	}

	handler := middleware(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	if err := handler(httptest.NewRecorder(), httptest.NewRequest("GET", signed, nil)); err != nil {
		t.Fatal(err)
	}
}

// TestMiddlewareNilSignerPanics preserves required-input validation: a nil
// signer is rejected when the middleware is built.
func TestMiddlewareNilSignerPanics(t *testing.T) {
	t.Parallel()

	defer func() {
		if value := recover(); value != "link: signer must not be nil" {
			t.Fatalf("panic = %v", value)
		}
	}()
	Middleware(nil)
}

// TestNewBindingDistinguishesEmptyFromNone checks that the zero Binding means no
// binding while an empty or nil value is a binding.
func TestNewBindingDistinguishesEmptyFromNone(t *testing.T) {
	t.Parallel()

	if newCall([]CallOptions{{}}).bound {
		t.Fatal("zero literal is bound")
	}

	for _, value := range [][]byte{nil, {}} {
		call := newCall([]CallOptions{{
			Binding: NewBinding(value),
		}})

		if !call.bound || len(call.binding) != 0 {
			t.Fatalf("NewBinding(%#v) = %+v", value, call)
		}
	}
}
