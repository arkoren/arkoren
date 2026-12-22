package validate

import (
	"context"
	"reflect"
)

// PtrSchema validates a pointer and the value it points to. Create one
// with [Ptr]. A nil pointer is absent; a pointer to a zero value is
// present, which makes Ptr the way to accept false, 0 or "" as real values.
// Every method returns a changed copy.
//
// Example:
//
//	schema := validate.Ptr(validate.Int().Min(0))
//	value := 0
//	if err := schema.Validate(context.Background(), &value); err != nil {
//		panic(err)
//	}
type PtrSchema[T any] struct {
	// base retains shared immutable rule state for this concrete schema role.
	base[*T]

	// inner retains the pointee schema; violations stay at the pointer path.
	inner anySchema
	// constructed distinguishes a published definition from a zero schema.
	// Private conditional branches may intentionally omit pointee validation.
	constructed bool
}

// Ptr returns a schema for *T that validates the pointee with inner.
// Violations are reported at the pointer's own path. A nil inner schema panics
// with an error wrapping [ErrInvalidSchema]; a schema given as a pointer is
// captured as a value, so reassigning the caller's variable cannot change the
// published rules. The type argument is inferred from inner.
//
// Every method returns a changed copy, so a stored schema can be extended in
// several places without affecting the original.
//
// Example:
//
//	schema := validate.Ptr(validate.String().Min(1)).Required()
//	value := "Ada"
//	if err := schema.Validate(context.Background(), &value); err != nil {
//		panic(err)
//	}
func Ptr[T any](inner Schema[T]) PtrSchema[T] {
	if inner == nil {
		invalidf("Ptr requires an inner schema")
	}

	return PtrSchema[T]{
		inner:       schemaValue(inner),
		constructed: true,
	}
}

// rtype returns the exact validated Go type. Compilation uses it to reject
// mismatched field registrations without converting the input.
func (schema PtrSchema[T]) rtype() reflect.Type {
	return reflect.TypeFor[*T]()
}

// compile binds this schema's recorded rules and children to an execution
// node. Construction problems are collected in rep before publication.
func (schema PtrSchema[T]) compile(e *env, rep *report, where string) *node {
	typ := reflect.TypeFor[*T]()
	n := schema.build(e, rep, where, leafHooks[*T]{
		typ: typ,
		get: func(v reflect.Value) *T {
			pointer, _ := v.Interface().(*T)

			return pointer
		},
	})

	if schema.inner == nil {
		if !schema.constructed {
			rep.addf(where, "Ptr inner schema is nil")
		}

		return n
	}

	inner := schema.inner.compile(nil, rep, where+"*")

	n.mut = n.mut || inner.mut
	n.pre = func(st *state, v reflect.Value) {
		if v.IsNil() {
			return
		}

		cloned := reflect.New(typ.Elem())
		cloned.Elem().Set(v.Elem())
		v.Set(cloned)

		inner.prepare(st, v.Elem())
	}

	n.child = func(st *state, v reflect.Value) {
		if v.IsNil() {
			return
		}

		inner.runPrepared(st, v.Elem(), reflect.Value{}, true)
	}

	schema.verifyDefault(n, rep, where)

	return n
}

// Validate checks the input using the same preparation and rules as Parse,
// without returning the prepared value. It returns nil, [Errors], or a custom
// Check error; caller-owned input is not modified.
//
// Example:
//
//	schema := validate.Ptr(validate.String())
//	if err := schema.Validate(context.Background(), nil); err != nil {
//		panic(err)
//	}
func (schema PtrSchema[T]) Validate(ctx context.Context, v *T) error {
	_, err := schema.Parse(ctx, v)

	return err
}

// Parse checks the input and returns its normalized, defaulted result. It
// copies storage before applying schema changes and returns the zero value
// with [Errors] or a custom Check error when validation fails.
//
// Example:
//
//	schema := validate.Ptr(validate.String())
//	value, err := schema.Parse(context.Background(), nil)
//	if err != nil {
//		panic(err)
//	}
//	_ = value
func (schema PtrSchema[T]) Parse(ctx context.Context, v *T) (*T, error) {
	return execute(ctx, compileStandalone[*T](schema), v)
}

// Default sets the value used by Parse when the pointer is nil. Each
// result gets its own pointer to a copy of value.
//
// Example:
//
//	schema := validate.Ptr(validate.String()).Default("Ada")
//	value, err := schema.Parse(context.Background(), nil)
//	if err != nil {
//		panic(err)
//	}
//	fmt.Println(*value)
func (pointer PtrSchema[T]) Default(value T) PtrSchema[T] {
	pointer.base = pointer.setDefault(func() *T {
		copied := value

		return &copied
	})

	return pointer
}
