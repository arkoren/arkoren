package validate

import (
	"reflect"
)

// String returns a schema for string. Every method returns a changed copy of
// the schema, so one that is stored in a variable can be extended in several
// places without affecting the original. Lengths count runes, not bytes. Use
// [StringOf] for a named string type.
//
// Example:
//
//	schema := validate.String().Trim().Required()
//	value, err := schema.Parse(context.Background(), " Ada ")
//	if err != nil {
//		panic(err)
//	}
//	fmt.Println(value)
func String() StringSchema[string] {
	return StringSchema[string]{}
}

// StringOf returns a schema for the string type S, such as a named type
// declared as type Role string. Registering a rule on a struct field requires
// the field's exact type, so a field of type Role takes StringOf[Role](), never
// String(). Construction reports the mismatch and suggests this constructor.
//
// Example:
//
//	type Role string
//	schema := validate.StringOf[Role]().OneOf("admin", "member")
//	if err := schema.Validate(context.Background(), Role("admin")); err != nil {
//		panic(err)
//	}
func StringOf[S ~string]() StringSchema[S] {
	return StringSchema[S]{}
}

// schemaValue unwraps a schema given as a pointer, so the published schema
// holds a value that later changes to the caller's variable cannot reach. A
// typed nil pointer is a construction error, not a promoted-method panic at
// execution. A plain nil interface is returned unchanged and reported by the
// enclosing construction.
func schemaValue[T any](schema Schema[T]) Schema[T] {
	if schema == nil {
		return nil
	}

	value := reflect.ValueOf(schema)

	if value.Kind() != reflect.Pointer {
		return schema
	}

	if value.IsNil() {
		invalidf("schema pointer is nil")
	}

	snapshot, ok := value.Elem().Interface().(Schema[T])

	if !ok {
		invalidf("a schema pointer must point to a published schema value")
	}

	return snapshot
}
