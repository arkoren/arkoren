package validate

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"arkoren.dev/foundation/validate/internal/fields"
)

// Fields maps Go field names to the rules that validate them. It is the
// argument of [Struct]. Keys are Go field names, never JSON names; every rule
// must validate the exact Go type of its field. Order the entries like the
// struct declares its fields: a map literal cannot repeat a key, and the order
// of entries never changes validation, which always runs in struct order.
//
// Example:
//
//	type Order struct {
//		Email string
//		Total int
//	}
//	rules := validate.Fields{
//		"Email": validate.String().Required().Email(),
//		"Total": validate.Int().Min(0),
//	}
//	schema := validate.Struct[Order](rules)
//	_ = schema
type Fields map[string]Rule

// Rule is a schema that [Struct] can attach to a field. Every schema this
// package constructs satisfies it, whatever the validated type. Its method set
// is private, so a type declared outside this package cannot satisfy it by
// accident; describe an existing type with a published schema, [Infer] or
// [Named] instead.
type Rule interface {
	anySchema
}

// objectRegistration retains a Go field name and its immutable schema value.
// A nil schema is retained so Struct can report it with other problems.
type objectRegistration struct {
	// name selects a Go field, never its JSON name.
	name string
	// schema retains the schema's exact validated type through anySchema.
	schema anySchema
}

// objField is a field of an object schema with its compiled node.
type objField struct {
	// info retains the selected field metadata used for extraction and
	// diagnostics.
	info *fields.Field
	// node retains the compiled child validator for this registration.
	node *node
	// schema retains the immutable child schema used for inspection and
	// composition.
	schema anySchema
}

// StructSchema validates a struct. Create one with [Struct].
//
// Errors are keyed by the JSON Pointer of each field, using the names the
// encoding/json/v2 package gives it. An object always checks its fields;
// wrap it in [Ptr] to make the whole object optional.
// A zero StructSchema is uninitialized: JSONSchema returns an error wrapping
// ErrInvalidSchema, and Parse and Validate panic with an error wrapping that
// sentinel through compilation. Use Struct[T](nil) for a valid schema without
// registered fields.
//
// Example:
//
//	schema := validate.Struct[struct {
//		Name string
//	}](nil)
//	value, err := schema.Parse(context.Background(), struct {
//		Name string
//	}{
//		Name: "Ada",
//	})
//	if err != nil {
//		panic(err)
//	}
//	fmt.Println(value.Name)
type StructSchema[T any] struct {
	// base retains shared immutable rule state for this concrete schema role.
	base[T]

	// env retains the enclosing struct type and resolved field metadata.
	env *env
	// fields lists compiled registrations in Go declaration order.
	fields []objField
	// top retains the compiled whole-object rules shared between execution calls.
	top *node
}

// Struct returns a schema for the struct type T. Fields names the Go fields to
// validate; every rule must validate exactly the type of its field, there is no
// conversion, so a named string field needs StringOf instantiated with that
// named type. Unregistered fields are not validated. A nil or empty Fields
// registers no fields; T must still be a supported struct. The map is read
// once and not retained, so later changes to it cannot reach the schema.
//
// Every method of the result returns a changed copy and recompiles its own
// whole-object rules, so struct-level rules such as Check and When are chain
// methods and a stored schema can be extended without affecting the original.
// Compiled fields execute in struct order, whatever the order of the literal.
//
// Struct panics with an error wrapping [ErrInvalidSchema] when registration
// is wrong. The message lists every problem, sorted by Go name: unknown names
// with suggestions, unexported or JSON-excluded fields, type mismatches (which
// name the field, its Go type and the rule's type, and suggest StringOf or its
// numeric siblings for a named type), bad condition fields and values,
// Required combined with Default, and defaults that fail their own schema.
// Invalid string lengths, numeric factors and non-finite numeric bounds are
// recorded without stopping construction and included in the same report.
//
// Example:
//
//	type Signup struct {
//		Email string
//	}
//	schema := validate.Struct[Signup]({
//		"Email": validate.String().Trim().Email().Required(),
//	})
//	value, err := schema.Parse(context.Background(), Signup{
//		Email: " ada@example.com ",
//	})
//	if err != nil {
//		panic(err)
//	}
//	fmt.Println(value.Email)
func Struct[T any](rules Fields) StructSchema[T] {
	typ := reflect.TypeFor[T]()

	if typ.Kind() != reflect.Struct {
		invalidf("Struct[%s]: the type must be a struct", typ)
	}

	current := &env{
		typ:  typ,
		info: fields.Inspect(typ),
	}

	rep := &report{
		defaults: true,
	}

	registrations := make([]objectRegistration, 0, len(rules))

	for _, name := range slices.Sorted(maps.Keys(rules)) {
		registrations = append(registrations, objectRegistration{
			name:   name,
			schema: rules[name],
		})
	}

	compiled := compileObjectFields(registrations, current, rep)

	rep.check("Struct[" + typ.String() + "]")

	slices.SortFunc(compiled, func(left, right objField) int {
		return slices.Compare(left.info.Index, right.info.Index)
	})

	schema := StructSchema[T]{
		env:    current,
		fields: compiled,
	}

	return schema.sealed()
}

// compileObjectFields checks sorted registrations against the struct and
// compiles each valid schema through the existing validation engine. Problems
// are collected in rep in Go-name order, so the combined report is
// deterministic whatever the order of the caller's map.
func compileObjectFields(registrations []objectRegistration, current *env, rep *report) []objField {
	var compiled []objField

	for _, registration := range registrations {
		name := registration.name

		field, ok := current.info.ByGo[name]

		if !ok {
			rep.addf(name, "%s", unknownFieldProblem(current.info, name))

			continue
		}

		schema := registration.schema

		if isNilSchema(schema) {
			rep.addf(name, "the schema is nil")

			continue
		}

		if schema.rtype() != field.Type {
			rep.addf(name, "%s", mismatchProblem(field.Type, schema.rtype()))

			continue
		}

		compiled = append(compiled, objField{
			info:   field,
			node:   schema.compile(current, rep, name),
			schema: schema,
		})
	}

	return compiled
}

// isNilSchema reports whether a registered rule is a nil interface or a nil
// pointer to a schema, either of which would panic when compiled.
func isNilSchema(schema anySchema) bool {
	if schema == nil {
		return true
	}

	value := reflect.ValueOf(schema)

	return value.Kind() == reflect.Pointer && value.IsNil()
}

// constructors names the scalar constructor that accepts a named type of each
// kind family, used to suggest a fix for a type mismatch.
var constructors = map[reflect.Kind]string{
	reflect.String:  "StringOf",
	reflect.Int:     "IntOf",
	reflect.Int8:    "IntOf",
	reflect.Int16:   "IntOf",
	reflect.Int32:   "IntOf",
	reflect.Int64:   "IntOf",
	reflect.Uint:    "UintOf",
	reflect.Uint8:   "UintOf",
	reflect.Uint16:  "UintOf",
	reflect.Uint32:  "UintOf",
	reflect.Uint64:  "UintOf",
	reflect.Float32: "FloatOf",
	reflect.Float64: "FloatOf",
	reflect.Bool:    "BoolOf",
}

// mismatchProblem describes a rule registered on a field of another type. A
// named scalar type used with the rule of its predeclared type, such as a
// Delivery field with String(), is the common slip, so the message names the
// constructor that fits. Exact types are still required: nothing converts.
func mismatchProblem(field, rule reflect.Type) string {
	problem := fmt.Sprintf("the schema validates %s but the field has type %s", rule, field)
	constructor, scalar := constructors[field.Kind()]

	if scalar && field.Name() != "" && field.PkgPath() != "" && rule.PkgPath() == "" && rule.Kind() == field.Kind() {
		problem += fmt.Sprintf("; use validate.%s[%s]() for the named type", constructor, field)
	}

	return problem
}

// sealed caches the node used for standalone validation, when the schema
// can be compiled outside another object.
func (schema StructSchema[T]) sealed() StructSchema[T] {
	rep := &report{}

	if node := schema.compile(nil, rep, ""); len(rep.lines) == 0 {
		schema.top = node
	} else {
		schema.top = nil
	}

	return schema
}

// rtype returns the exact validated Go type, including for a zero schema that
// has no resolved environment yet. Composition can check type compatibility
// before compile reports that the definition is uninitialized.
func (schema StructSchema[T]) rtype() reflect.Type {
	return reflect.TypeFor[T]()
}

// resolve maps a Go field name to its JSON name for [At].
func (schema StructSchema[T]) resolve(name string) (string, bool) {
	field, ok := schema.env.info.ByGo[name]

	if !ok {
		return "", false
	}

	return field.JSONName, true
}

// compile binds this schema's recorded rules and children to an execution
// node. Construction problems are collected in rep before publication; a zero
// schema contributes a diagnostic without dereferencing its missing environment.
func (schema StructSchema[T]) compile(e *env, rep *report, where string) *node {
	if schema.env == nil {
		rep.addf(where, "Struct schema is uninitialized; use Struct")

		return &node{}
	}

	n := schema.build(e, rep, where, leafHooks[T]{
		typ: schema.env.typ,
		get: func(v reflect.Value) T {
			object, _ := v.Interface().(T)

			return object
		},
		resolve: schema.resolve,
	})

	n.always = true

	for _, field := range schema.fields {
		n.mut = n.mut || field.node.mut
	}

	fields := schema.fields
	embedded := mutableEmbeddedPointers(schema.env.typ, fields)

	n.pre = func(st *state, v reflect.Value) {
		prepareFields(st, v, fields, embedded)
	}

	n.child = func(st *state, v reflect.Value) {
		runFields(st, v, fields)
	}

	schema.verifyDefault(n, rep, where)

	return n
}

// prepareFields detaches mutable embedded pointers before preparing fields,
// so sibling conditions observe defaults without changing caller-owned data.
func prepareFields(st *state, v reflect.Value, fields []objField, embedded [][]int) {
	detachEmbeddedPointers(st, v, embedded)

	for _, field := range fields {
		if st.stopped() {
			return
		}

		if value, err := v.FieldByIndexErr(field.info.Index); err == nil {
			field.node.applyDefault(st, value)
		}
	}
}

// runFields validates already prepared fields in struct order. An unreachable
// promoted field is checked as zero without allocating an embedded pointer.
func runFields(st *state, v reflect.Value, fields []objField) {
	// A field behind a nil embedded pointer is checked as its zero value:
	// non-addressable, so nothing is defaulted or normalized and Parse
	// never allocates the pointer.
	for _, field := range fields {
		if st.stopped() {
			return
		}

		value, err := v.FieldByIndexErr(field.info.Index)

		if err != nil {
			value = reflect.Zero(field.info.Type)
		}

		st.push(field.info.JSONName)
		field.node.runPrepared(st, value, v, false)
		st.pop()
	}
}

// Validate checks the input using the same preparation and rules as Parse,
// without returning the prepared value. It returns nil, [Errors], or a custom
// Check error; caller-owned input is not modified.
//
// Example:
//
//	schema := validate.Struct[struct{}](nil)
//	if err := schema.Validate(context.Background(), struct{}{}); err != nil {
//		panic(err)
//	}
func (schema StructSchema[T]) Validate(ctx context.Context, v T) error {
	_, err := schema.Parse(ctx, v)

	return err
}

// Parse checks the input and returns its normalized, defaulted result. It
// copies storage before applying schema changes and returns the zero value
// with [Errors] or a custom Check error when validation fails.
//
// Example:
//
//	schema := validate.Struct[struct{}](nil)
//	value, err := schema.Parse(context.Background(), struct{}{})
//	if err != nil {
//		panic(err)
//	}
//	_ = value
func (schema StructSchema[T]) Parse(ctx context.Context, v T) (T, error) {
	n := schema.top

	if n == nil {
		n = compileStandalone[T](schema)
	}

	return execute(ctx, n, v)
}

// unknownFieldProblem explains why name cannot be used as a field
// reference, with a suggestion when one is close.
func unknownFieldProblem(info *fields.Struct, name string) string {
	if reason, ok := info.Rejected[name]; ok {
		return fmt.Sprintf("field %q cannot be validated: %s", name, reason)
	}

	for _, field := range info.Fields {
		if field.JSONName == name && field.GoName != name {
			return fmt.Sprintf("no field named %q; use the Go field name %q, not its JSON name", name, field.GoName)
		}
	}

	best, bestDistance := "", len(name)/3+2

	for _, candidate := range slices.Sorted(maps.Keys(info.ByGo)) {
		if distance := editDistance(strings.ToLower(name), strings.ToLower(candidate)); distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}

	if best != "" {
		return fmt.Sprintf("unknown field %q (did you mean %q?)", name, best)
	}

	return fmt.Sprintf("unknown field %q", name)
}

// editDistance returns the Levenshtein distance between two strings.
func editDistance(left, right string) int {
	previous := make([]int, len(right)+1)

	for index := range previous {
		previous[index] = index
	}

	for row := 1; row <= len(left); row++ {
		current := make([]int, len(right)+1)
		current[0] = row

		for column := 1; column <= len(right); column++ {
			cost := 1

			if left[row-1] == right[column-1] {
				cost = 0
			}

			current[column] = min(previous[column]+1, current[column-1]+1, previous[column-1]+cost)
		}

		previous = current
	}

	return previous[len(right)]
}
