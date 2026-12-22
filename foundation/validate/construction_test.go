package validate_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"arkoren.dev/foundation/validate"
)

// TestStructEmptyScalarChild checks that a scalar rule without settings is a
// valid registration that accepts the zero value.
func TestStructEmptyScalarChild(t *testing.T) {
	t.Parallel()

	type form struct {
		// Name holds the name observed by string rules or sibling conditions.
		Name string
	}

	schema := validate.Struct[form]({
		"Name": validate.String(),
	})

	if err := schema.Validate(context.Background(), form{}); err != nil {
		t.Fatal(err)
	}
}

// TestSliceTypedNilPointerIsDomainError protects construction from calling a
// promoted value-receiver method through a nil schema pointer.
func TestSliceTypedNilPointerIsDomainError(t *testing.T) {
	t.Parallel()

	var element *validate.IntSchema[int]

	requireInvalidReuse(t, func() {
		validate.Slice(element)
	})
}

// TestSliceAcceptsAtMostOneElementSchema checks that a second element schema is
// a construction error rather than silently replacing the first.
func TestSliceAcceptsAtMostOneElementSchema(t *testing.T) {
	t.Parallel()

	message := requirePanic(t, func() {
		validate.Slice(validate.Int(), validate.Int())
	})

	if !strings.Contains(message, "at most one element schema") {
		t.Fatalf("message = %q", message)
	}
}

// TestSliceNilElementMeansUnchecked checks that a nil element schema is the
// same as omitting it.
func TestSliceNilElementMeansUnchecked(t *testing.T) {
	t.Parallel()

	schema := validate.Slice[int](nil).Min(1)

	if err := schema.Validate(context.Background(), []int{0}); err != nil {
		t.Fatal(err)
	}
}

// TestPtrNilInnerIsDomainError checks that Ptr needs a pointee schema.
func TestPtrNilInnerIsDomainError(t *testing.T) {
	t.Parallel()

	requireInvalidReuse(t, func() {
		validate.Ptr[int](nil)
	})
}

// TestMapNilSidesMeanUnchecked checks that a map with only collection rules is
// written with nil keys and values.
func TestMapNilSidesMeanUnchecked(t *testing.T) {
	t.Parallel()

	schema := validate.Map[string, int](nil, nil).Has("age")

	if err := schema.Validate(context.Background(), map[string]int{"age": 0}); err != nil {
		t.Fatal(err)
	}

	if err := schema.Validate(context.Background(), map[string]int{}); err == nil {
		t.Fatal("missing key passed")
	}
}

// requirePanic fails unless fn panics with an error wrapping
// validate.ErrInvalidSchema, and returns the panic message.
func requirePanic(t *testing.T, fn func()) string {
	t.Helper()

	var message string

	func() {
		defer func() {
			recovered := recover()

			err, ok := recovered.(error)

			if !ok || !errors.Is(err, validate.ErrInvalidSchema) {
				t.Fatalf("panic = %#v, want an error wrapping ErrInvalidSchema", recovered)
			}

			message = err.Error()
		}()

		fn()
	}()

	return message
}

// requireInvalidReuse distinguishes a deliberate construction error from an
// incidental runtime panic or silent publication of a weakened schema.
func requireInvalidReuse(t *testing.T, construct func()) {
	t.Helper()

	defer func() {
		err, ok := recover().(error)

		if !ok || !errors.Is(err, validate.ErrInvalidSchema) {
			t.Fatalf("construction panic = %v, want ErrInvalidSchema", err)
		}
	}()

	construct()
}
