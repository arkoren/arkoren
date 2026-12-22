package search

import (
	"errors"
	"fmt"
	"slices"

	"arkoren.dev/core/service/search/internal/scalar"
)

// Operator is a comparison in a [ConditionSpec]. The empty value is invalid for a
// comparison and appears only on group nodes. Where accepts the first six
// constants or their string spellings; membership uses WhereIn or WhereNotIn.
//
// Example:
//
//	query := search.NewQuery(Products, "").Where("price", search.OpLessOrEqual, 100)
//	if err := query.Err(); err != nil {
//		return err
//	}
type Operator string

// The operators of [ConditionSpec]. The first six are the ones [Condition.Where]
// accepts as its optional second argument.
const (
	// OpEqual is "=": the field equals the value.
	//
	// Example:
	//
	//	query := search.NewQuery(Products, "").Where("category", search.OpEqual, "shoes")
	//	if err := query.Err(); err != nil {
	//		return err
	//	}
	OpEqual Operator = "="

	// OpNotEqual is "!=": the field has a value other than the given one.
	// Missing, null, or differently typed fields do not match.
	//
	// Example:
	//
	//	query := search.NewQuery(Products, "").Where("category", search.OpNotEqual, "shoes")
	//	if err := query.Err(); err != nil {
	//		return err
	//	}
	OpNotEqual Operator = "!="

	// OpLess is "<": the field precedes the operand in its scalar ordering.
	// Booleans cannot use ordered comparisons.
	//
	// Example:
	//
	//	query := search.NewQuery(Products, "").Where("price", search.OpLess, 50)
	//	if err := query.Err(); err != nil {
	//		return err
	//	}
	OpLess Operator = "<"

	// OpLessOrEqual is "<=": equality is included in the upper bound.
	// It follows the same type restrictions as OpLess.
	//
	// Example:
	//
	//	query := search.NewQuery(Products, "").Where("price", search.OpLessOrEqual, 50)
	//	if err := query.Err(); err != nil {
	//		return err
	//	}
	OpLessOrEqual Operator = "<="

	// OpGreater is ">": the field follows the operand in its scalar ordering.
	// It follows the same type restrictions as OpLess.
	//
	// Example:
	//
	//	query := search.NewQuery(Products, "").Where("price", search.OpGreater, 10)
	//	if err := query.Err(); err != nil {
	//		return err
	//	}
	OpGreater Operator = ">"

	// OpGreaterOrEqual is ">=": equality is included in the lower bound.
	// It follows the same type restrictions as OpLess.
	//
	// Example:
	//
	//	query := search.NewQuery(Products, "").Where("price", search.OpGreaterOrEqual, 10)
	//	if err := query.Err(); err != nil {
	//		return err
	//	}
	OpGreaterOrEqual Operator = ">="

	// OpIn means the field equals one of [ConditionSpec.Values].
	// Use WhereIn to normalize and capture a nonempty operand list.
	//
	// Example:
	//
	//	filter := search.ConditionSpec{Field: "category", Operator: search.OpIn, Values: []any{"shoes"}}
	//	fmt.Println(filter.Operator)
	OpIn Operator = "in"

	// OpNotIn means the field has a value that equals none of
	// [ConditionSpec.Values].
	// Use WhereNotIn rather than supplying this constant to Where.
	//
	// Example:
	//
	//	filter := search.ConditionSpec{Field: "category", Operator: search.OpNotIn, Values: []any{"shoes"}}
	//	fmt.Println(filter.Operator)
	OpNotIn Operator = "not in"
)

// whereOperators maps the operator text accepted by [Condition.Where] to its
// operator.
var whereOperators = map[string]Operator{
	"=": OpEqual, "!=": OpNotEqual, "<": OpLess, "<=": OpLessOrEqual, ">": OpGreater, ">=": OpGreaterOrEqual,
}

// ConditionSpec is one node of a query's filter tree, as drivers see it. A
// condition is either a comparison of Field or, when Group is not empty, a
// parenthesized group of conditions.
//
// Conditions form a sequence. Each one after the first is joined to the one
// before it with AND, or with OR when Or is set, and AND binds tighter than
// OR, as in SQL: a AND b OR c means (a AND b) OR c. A document without the
// field, or with a null or differently typed value, matches no comparison on
// that field, "!=" and "not in" included.
// Inspect returns independent group and membership containers. Raw driver
// records are mutable and must obey these shapes when constructed directly.
//
// Example:
//
//	filter := search.ConditionSpec{Field: "category", Operator: search.OpEqual, Value: "shoes"}
//	spec := search.Spec{Where: []search.ConditionSpec{filter}}
//	_ = spec.Where
type ConditionSpec struct {
	// Or joins the condition to the previous one with OR instead of AND. It
	// has no meaning on the first condition of a sequence.
	//
	// Example: filter := search.ConditionSpec{Or: true, Field: "price", Operator: search.OpLess, Value: float64(10)}
	Or bool

	// Field is the filtered field. Empty for a group.
	// The field must appear in the corresponding Schema.Filterable list.
	//
	// Example: filter := search.ConditionSpec{Field: "category", Operator: search.OpEqual, Value: "shoes"}
	Field string

	// Operator is the comparison. Empty for a group.
	// Membership reads Values; ordinary comparisons read Value instead.
	//
	// Example: filter := search.ConditionSpec{Field: "price", Operator: search.OpGreater, Value: float64(10)}
	Operator Operator

	// Value is the operand of every operator except [OpIn] and [OpNotIn]:
	// a string, a float64, or a bool. Time values arrive as RFC 3339 UTC
	// strings. String comparison is case-insensitive.
	//
	// Example: filter := search.ConditionSpec{Field: "price", Operator: search.OpLess, Value: float64(50)}
	Value any

	// Values holds the operands of [OpIn] and [OpNotIn], each a string, a
	// float64, or a bool.
	// Published queries normalize operands and copy this outer list.
	//
	// Example: filter := search.ConditionSpec{Field: "category", Operator: search.OpIn, Values: []any{"shoes", "boots"}}
	Values []any

	// Group holds the nested sequence of a group. A group is never empty.
	// Group nodes leave Field, Operator, Value, and Values unused.
	//
	// Example:
	//
	//	filter := search.ConditionSpec{
	//		Group: {
	//			{
	//				Field:    "category",
	//				Operator: search.OpEqual,
	//				Value:    "shoes",
	//			},
	//		},
	//	}
	Group []ConditionSpec
}

// Order is one sort key of a query. Keys are applied in slice order before
// relevance and the final ID tiebreaker described by Driver.Search.
//
// Example:
//
//	spec := search.Spec{
//		Orders: {
//			{
//				Field: "price",
//				Desc:  true,
//			},
//		},
//	}
type Order struct {
	// Field is the sortable field.
	// It must appear in the corresponding Schema.Sortable list.
	//
	// Example: order := search.Order{Field: "price"}
	Field string

	// Desc sorts from the highest value to the lowest. Documents without the
	// field sort last in both directions.
	//
	// Example: order := search.Order{Field: "price", Desc: true}
	Desc bool
}

// Spec is the driver's view of a [Query]: what to match and in which order.
// [Query.Inspect] builds it; the index arrives separately as a [Schema].
// The zero record matches every document with the default relevance/ID order.
// Driver callers must supply validated, normalized field operands themselves.
//
// Example:
//
//	spec := search.NewQuery(Products, "red shoes").Inspect()
//	fmt.Println(len(spec.Text)) // 2
type Spec struct {
	// Text holds the parsed query text. No terms matches every document.
	// Driver implementations consume these terms, not the original query syntax.
	//
	// Example: terms := search.NewQuery(Products, "red shoes").Inspect().Text
	Text []Term

	// Where holds the filter sequence. Empty matches every document.
	// AND has higher precedence than OR; Group establishes explicit boundaries.
	//
	// Example:
	//
	//	spec := search.Spec{
	//		Where: {
	//			{
	//				Field:    "category",
	//				Operator: search.OpEqual,
	//				Value:    "shoes",
	//			},
	//		},
	//	}
	Where []ConditionSpec

	// Orders lists the sort keys in priority order. See [Driver.Search] for
	// how results with equal keys are ordered.
	//
	// Example:
	//
	//	spec := search.Spec{
	//		Orders: {
	//			{
	//				Field: "price",
	//			},
	//		},
	//	}
	Orders []Order
}

// Condition is an immutable sequence of filter conditions. Start one with a
// package function such as [Where], extend it with the same Where and OrWhere
// methods a [Query] has, and give it to [Query.WhereGroup] or [Query.When].
// Every method returns a new Condition and leaves its receiver unchanged, so a
// filter can be stored and shared, for example as an application scope. A
// filter cannot order and is not tied to an index: its fields are checked
// against the index's filterable list when a query uses it. The first invalid
// input is kept and reported when the filter is used in a query. The zero
// Condition is empty: as a group or an enabled When it is an error.
//
// Example:
//
//	visible := search.Where("category", "shoes").OrWhere("price", "<", 10)
//	query := search.NewQuery(Products, "red").WhereGroup(visible).Where("price", ">", 5)
//	if err := query.Err(); err != nil {
//		return err
//	}
type Condition struct {
	// conditions are the filters in order, already normalized. Nothing writes
	// them after construction and extending appends to a clipped copy, so
	// filters derived from one another never share writable memory.
	conditions []ConditionSpec

	// err is the first error recorded; later calls leave it in place.
	err error
}

// Where starts a filter with an AND comparison. It follows
// [Condition.Where].
//
// Example:
//
//	cheap := search.Where("price", "<", 50)
//	_ = cheap
func Where(field string, args ...any) Condition {
	return Condition{}.Where(field, args...)
}

// WhereIn starts a filter with an AND membership comparison. It follows
// [Condition.WhereIn].
//
// Example:
//
//	footwear := search.WhereIn("category", "boots", "shoes")
//	_ = footwear
func WhereIn[V any](field string, values ...V) Condition {
	return Condition{}.WhereIn(field, values...)
}

// WhereNotIn starts a filter with an AND negative membership comparison. It
// follows [Condition.WhereNotIn].
//
// Example:
//
//	other := search.WhereNotIn("category", "boots")
//	_ = other
func WhereNotIn[V any](field string, values ...V) Condition {
	return Condition{}.WhereNotIn(field, values...)
}

// add appends a condition to a copy of the filter, or keeps the first error.
func (filter Condition) add(condition ConditionSpec, err error) Condition {
	if filter.err != nil {
		return filter
	}

	if err != nil {
		filter.err = err

		return filter
	}

	filter.conditions = append(slices.Clip(filter.conditions), condition)

	return filter
}

// Where returns a copy of the filter with an AND comparison. Use
// Where(field, value) for equality or Where(field, operator, value) with
// "=", "!=", "<", "<=", ">", or ">=", supplied as a string or [Operator].
// Values accept named or unnamed strings, booleans, integers, floats, and exact
// [time.Time]. Booleans support only "=" and "!=". Unsupported or nonfinite
// values and unknown operators record a sticky error wrapping [ErrInvalidQuery]
// once the filter is used; undeclared fields are rejected there too.
//
// Example:
//
//	shoes := search.Where("category", "shoes").Where("price", "<=", 100)
//	_ = shoes
func (filter Condition) Where(field string, args ...any) Condition {
	return filter.add(comparison(false, field, args))
}

// OrWhere returns a copy of the filter with a comparison joined by OR. It
// follows [Condition.Where] validation. AND binds tighter than OR:
// Where(a).Where(b).OrWhere(c) means (a AND b) OR c.
//
// Example:
//
//	either := search.Where("category", "shoes").OrWhere("price", "<", 10)
//	_ = either
func (filter Condition) OrWhere(field string, args ...any) Condition {
	return filter.add(comparison(true, field, args))
}

// WhereIn returns a copy of the filter with an AND condition requiring the
// field to equal one of values. Typed values follow [Condition.Where]
// normalization and are copied into an owned list. Empty input, including an
// expanded nil/empty slice, records a sticky error. Use an explicit type
// argument when no values infer V.
//
// Example:
//
//	footwear := search.Where("price", ">", 5).WhereIn("category", "boots", "socks")
//	_ = footwear
func (filter Condition) WhereIn[V any](field string, values ...V) Condition {
	return filter.add(membership(field, OpIn, anyValues(values)))
}

// WhereNotIn returns a copy of the filter with an AND condition requiring the
// field to equal none of values. Input copying, normalization, empty list
// validation, and sticky errors follow [Condition.WhereIn].
//
// Example:
//
//	other := search.Where("price", ">", 5).WhereNotIn("category", "boots")
//	_ = other
func (filter Condition) WhereNotIn[V any](field string, values ...V) Condition {
	return filter.add(membership(field, OpNotIn, anyValues(values)))
}

// WhereGroup returns a copy of the filter with nested as its own parenthesized
// AND group. The group must contain conditions: an empty filter, or one that
// recorded an error, is kept as a sticky error.
//
// Example:
//
//	visible := search.Where("price", ">", 5).WhereGroup(search.Where("category", "shoes").OrWhere("price", "<", 10))
//	_ = visible
func (filter Condition) WhereGroup(nested Condition) Condition {
	return filter.add(group(nested))
}

// When returns a copy of the filter with nested as its own parenthesized AND
// group when ok is true, and the filter unchanged when it is false. With ok
// false nothing is recorded, not even an error carried by nested.
//
// Example:
//
//	admin := true
//	visible := search.Where("price", ">", 5).When(admin, search.Where("category", "shoes"))
//	_ = visible
func (filter Condition) When(ok bool, nested Condition) Condition {
	if !ok {
		return filter
	}

	return filter.WhereGroup(nested)
}

// Query is an immutable search over one [Index]: text, filters, and orders.
// Create it with [NewQuery], refine it with the chained methods, and run it
// with [Engine.Search]. Every method returns a new Query and leaves its
// receiver unchanged, so a stored Query is a safe base for any number of
// variants, including from several goroutines; variants never share writable
// memory. Conditions require filterable fields and orders require sortable
// fields. The first domain error is kept by [Query.Err], later calls cannot
// repair it, and Search returns it before calling the driver. Argument values
// are normalized and owned lists are copied; arbitrary caller objects are not
// deep-cloned. The zero value is invalid: Err reports the missing index.
//
// Example:
//
//	query := search.NewQuery(Products, "").Where("category", "shoes").OrderBy("price")
//	cheap := query.Where("price", "<", 50) // query is unchanged
//	if err := cheap.Err(); err != nil {
//		return err
//	}
type Query[T any] struct {
	// index is the index the query runs against.
	index Index[T]

	// schema is the index's schema, computed once for field validation.
	schema Schema

	// spec is the accumulated query. Nothing writes it after construction:
	// extending appends to a clipped copy.
	spec Spec

	// err is the first error found while building the query.
	err error
}

// NewQuery starts a query against index for text. Words are all required;
// "double quotes" make a phrase; a leading minus excludes a word or phrase;
// the last plain word matches as a prefix. Other text is an ordinary word,
// so parsing never fails and empty text matches every document. An invalid
// index stores [ErrInvalidQuery] wrapping the index error.
//
// Example:
//
//	query := search.NewQuery(Products, "red shoes").Where("category", "shoes")
//	if err := query.Err(); err != nil {
//		return err
//	}
func NewQuery[T any](index Index[T], text string) Query[T] {
	query := Query[T]{
		index:  index,
		schema: index.Schema(),
		spec:   Spec{Text: parseText(text)},
	}

	if err := index.Err(); err != nil {
		query.err = fmt.Errorf("search query: %w: %w", ErrInvalidQuery, err)
	}

	return query
}

// add appends conditions after the existing ones, or keeps the first error. An
// error from building the conditions or a field that is not filterable
// becomes the query's error.
func (query Query[T]) add(conditions []ConditionSpec, err error) Query[T] {
	if query.Err() != nil {
		return query
	}

	if err != nil {
		return query.fail(invalidQuery(query.schema.Name, "%v", err))
	}

	if field, found := unfilterable(query.schema.Filterable, conditions); found {
		return query.fail(invalidQuery(query.schema.Name, "field %q is not filterable", field))
	}

	query.spec.Where = append(slices.Clip(query.spec.Where), conditions...)

	return query
}

// Where returns a copy of the query with an AND comparison. Use
// Where(field, value) for equality or Where(field, operator, value) with
// "=", "!=", "<", "<=", ">", or ">=", supplied as a string or [Operator].
// Values accept named or unnamed strings, booleans, integers, floats, and exact
// [time.Time]. Booleans support only "=" and "!=". Undeclared fields,
// unsupported or nonfinite values, and unknown operators store
// [ErrInvalidQuery], without replacing an earlier error.
//
// Example:
//
//	query := search.NewQuery(Products, "").Where("category", "shoes")
//	if err := query.Err(); err != nil {
//		return err
//	}
func (query Query[T]) Where(field string, args ...any) Query[T] {
	filter := Where(field, args...)

	return query.add(filter.conditions, filter.err)
}

// OrWhere returns a copy of the query with a comparison joined by OR. It
// follows [Query.Where] validation. AND binds tighter than OR:
// Where(a).Where(b).OrWhere(c) means (a AND b) OR c.
//
// Example:
//
//	query := search.NewQuery(Products, "").Where("category", "shoes").OrWhere("price", "<", 10)
//	if err := query.Err(); err != nil {
//		return err
//	}
func (query Query[T]) OrWhere(field string, args ...any) Query[T] {
	filter := Condition{}.OrWhere(field, args...)

	return query.add(filter.conditions, filter.err)
}

// WhereIn returns a copy of the query with an AND condition requiring the
// field to equal one of values. Typed values follow [Query.Where]
// normalization and are copied into an owned list. Empty input, including an
// expanded nil/empty slice, stores [ErrInvalidQuery]; the first error is kept.
//
// Example:
//
//	query := search.NewQuery(Products, "").WhereIn("category", "boots", "socks")
//	if err := query.Err(); err != nil {
//		return err
//	}
func (query Query[T]) WhereIn[V any](field string, values ...V) Query[T] {
	filter := WhereIn(field, values...)

	return query.add(filter.conditions, filter.err)
}

// WhereNotIn returns a copy of the query with an AND condition requiring the
// field to equal none of values. Input copying, normalization, empty list
// validation, and sticky errors follow [Query.WhereIn].
//
// Example:
//
//	query := search.NewQuery(Products, "").WhereNotIn("category", "boots")
//	if err := query.Err(); err != nil {
//		return err
//	}
func (query Query[T]) WhereNotIn[V any](field string, values ...V) Query[T] {
	filter := WhereNotIn(field, values...)

	return query.add(filter.conditions, filter.err)
}

// WhereGroup returns a copy of the query with filter as its own parenthesized
// AND group, so an OrWhere inside it cannot widen the rest of the query. The
// group must contain conditions over filterable fields: an empty filter, or
// one that recorded an error, stores [ErrInvalidQuery]. The first query error
// is kept.
//
// Example:
//
//	query := search.NewQuery(Products, "").WhereGroup(search.Where("category", "shoes").OrWhere("price", "<", 10))
//	if err := query.Err(); err != nil {
//		return err
//	}
func (query Query[T]) WhereGroup(filter Condition) Query[T] {
	nested, err := group(filter)

	return query.add([]ConditionSpec{nested}, err)
}

// When returns a copy of the query with filter as its own parenthesized AND
// group when ok is true, and the query unchanged when it is false. With ok
// false nothing is recorded, not even an error carried by filter; with ok true
// it follows [Query.WhereGroup]. Use it to apply optional filters without
// breaking the chain.
//
// Example:
//
//	cheapOnly := true
//	query := search.NewQuery(Products, "").When(cheapOnly, search.Where("price", "<", 50))
//	if err := query.Err(); err != nil {
//		return err
//	}
func (query Query[T]) When(ok bool, filter Condition) Query[T] {
	if !ok {
		return query
	}

	return query.WhereGroup(filter)
}

// OrderBy returns a copy of the query with an ascending sort key after the
// existing orders. The field must be declared sortable on the index; otherwise
// it stores [ErrInvalidQuery] without replacing an earlier error.
//
// Example:
//
//	query := search.NewQuery(Products, "").OrderBy("price")
//	if err := query.Err(); err != nil {
//		return err
//	}
func (query Query[T]) OrderBy(field string) Query[T] {
	return query.order(field, false)
}

// OrderByDesc returns a copy of the query with a descending sort key after the
// existing orders. Validation and sticky errors follow [Query.OrderBy];
// missing values sort last in either direction.
//
// Example:
//
//	query := search.NewQuery(Products, "").OrderByDesc("price")
//	if err := query.Err(); err != nil {
//		return err
//	}
func (query Query[T]) OrderByDesc(field string) Query[T] {
	return query.order(field, true)
}

// Err returns the first problem found while building the query, or nil. A
// non-nil error wraps [ErrInvalidQuery]. The zero value is invalid and also
// preserves the underlying [ErrInvalidName] from its missing index.
//
// Example:
//
//	query := search.NewQuery(Products, "red")
//	if err := query.Err(); err != nil {
//		return err
//	}
func (query Query[T]) Err() error {
	if query.err != nil {
		return query.err
	}

	if query.index.key == nil {
		return fmt.Errorf("search query: %w: %w", ErrInvalidQuery, query.index.Err())
	}

	return nil
}

// Inspect returns the query as a [Spec] for drivers. The result owns independent
// text, condition, nested group, membership-list, and order containers. Changing
// the returned spec cannot change the query or any query derived from it.
//
// Example:
//
//	query := search.NewQuery(Products, "red").OrderBy("price")
//	if err := query.Err(); err != nil {
//		return err
//	}
//	spec := query.Inspect()
//	_ = spec.Orders
func (query Query[T]) Inspect() Spec {
	return cloneSpec(query.spec)
}

// cloneSpec detaches the known owned containers. Normalized scalar values need
// no recursive cloning; arbitrary caller objects are not retained here.
func cloneSpec(spec Spec) Spec {
	return Spec{
		Text:   slices.Clone(spec.Text),
		Where:  cloneConditions(spec.Where),
		Orders: slices.Clone(spec.Orders),
	}
}

// order returns a copy of the query with a sort key appended.
func (query Query[T]) order(field string, desc bool) Query[T] {
	if query.Err() != nil {
		return query
	}

	if !slices.Contains(query.schema.Sortable, field) {
		return query.fail(invalidQuery(query.schema.Name, "field %q is not sortable", field))
	}

	query.spec.Orders = append(slices.Clip(query.spec.Orders), Order{Field: field, Desc: desc})

	return query
}

// fail records err as the first error of the query.
func (query Query[T]) fail(err error) Query[T] {
	query.err = err

	return query
}

// unfilterable returns the first field of conditions, searching nested groups
// in order, that filterable does not list.
func unfilterable(filterable []string, conditions []ConditionSpec) (string, bool) {
	for _, condition := range conditions {
		if field, found := unfilterable(filterable, condition.Group); found {
			return field, true
		}

		if condition.Field != "" && !slices.Contains(filterable, condition.Field) {
			return condition.Field, true
		}
	}

	return "", false
}

// comparison builds a comparison condition from the arguments of Where. The
// error text names the field and omits the index, which the query adds.
func comparison(or bool, field string, args []any) (ConditionSpec, error) {
	operator, operand, err := comparisonArguments(args)

	if err != nil {
		return ConditionSpec{}, fmt.Errorf("where %q: %v", field, err)
	}

	value, err := scalar.Value(operand)

	if err != nil {
		return ConditionSpec{}, fmt.Errorf("field %q: %v", field, err)
	}

	_, boolean := value.(bool)
	ordered := operator != OpEqual && operator != OpNotEqual

	if boolean && ordered {
		return ConditionSpec{}, fmt.Errorf("field %q: booleans support only = and !=", field)
	}

	return ConditionSpec{Or: or, Field: field, Operator: operator, Value: value}, nil
}

// membership builds an AND in or not-in condition over values.
func membership(field string, operator Operator, values []any) (ConditionSpec, error) {
	if len(values) == 0 {
		return ConditionSpec{}, fmt.Errorf("field %q: empty value list", field)
	}

	normalized := make([]any, len(values))

	for i, value := range values {
		var err error

		if normalized[i], err = scalar.Value(value); err != nil {
			return ConditionSpec{}, fmt.Errorf("field %q: %v", field, err)
		}
	}

	return ConditionSpec{Field: field, Operator: operator, Values: normalized}, nil
}

// group builds a parenthesized AND group of nested. The group shares the
// filter's conditions, which nothing writes.
func group(nested Condition) (ConditionSpec, error) {
	if nested.err != nil {
		return ConditionSpec{}, nested.err
	}

	if len(nested.conditions) == 0 {
		return ConditionSpec{}, errors.New("empty group")
	}

	return ConditionSpec{Group: nested.conditions}, nil
}

// comparisonArguments interprets the equality shorthand or explicit comparison
// form before scalar normalization. Only string and Operator spellings are
// accepted; membership operators still require WhereIn or WhereNotIn.
func comparisonArguments(args []any) (Operator, any, error) {
	if len(args) == 1 {
		return OpEqual, args[0], nil
	}

	if len(args) != 2 {
		return "", nil, errors.New("want a value or an operator and a value")
	}

	var operator Operator

	switch value := args[0].(type) {
	case string:
		operator = whereOperators[value]
	case Operator:
		operator = whereOperators[string(value)]
	}

	if operator == "" {
		return "", nil, fmt.Errorf("unknown operator %v", args[0])
	}

	return operator, args[1], nil
}

// invalidQuery returns an error that wraps [ErrInvalidQuery] and names the
// index. It is a function rather than a method because go vet's printf
// analysis mixes up the facts of methods on generic types, and would then
// report calls of other methods as printf wrappers.
func invalidQuery(index, format string, args ...any) error {
	return fmt.Errorf("search query on %s: %w: %s", index, ErrInvalidQuery, fmt.Sprintf(format, args...))
}

// anyValues converts a typed slice to the []any that normalizeValue takes.
func anyValues[V any](values []V) []any {
	converted := make([]any, len(values))

	for i, value := range values {
		converted[i] = value
	}

	return converted
}

// cloneConditions copies a condition sequence, including nested groups and
// value lists.
func cloneConditions(conditions []ConditionSpec) []ConditionSpec {
	cloned := slices.Clone(conditions)

	for i := range cloned {
		cloned[i].Values = slices.Clone(cloned[i].Values)
		cloned[i].Group = cloneConditions(cloned[i].Group)
	}

	return cloned
}
