package query

import "slices"

// Condition is an immutable list of filter predicates. Start one with a
// package function such as [Where] or [WhereNull], extend it with the same
// Where and OrWhere methods a [Query] has, and give it to [Query.WhereGroup],
// [Query.When], or [Query.Scope]. Every method returns a new Condition and
// leaves its receiver unchanged, so a condition can be stored and shared, for
// example as an application scope. A condition cannot select, join, or order,
// and compiles nowhere on its own. The first invalid input is kept and
// reported when the condition is used in a query. The zero Condition is empty:
// as a group or an enabled When it is an error, as a scope it adds nothing.
//
// Example:
//
//	visible := query.Where("published", true).OrWhere("author_id", 7)
//	posts := query.Table("posts").WhereGroup(visible).Where("tenant_id", 3)
//	_ = posts
type Condition struct {
	// predicates are the filters in order; nothing writes them after
	// construction, and extending appends to a clipped copy.
	predicates []predicate

	// err is the first error recorded; later calls leave it in place.
	err error
}

// filter appends a predicate to a copy of the condition, or keeps the first
// error.
func (condition Condition) filter(added predicate, err error) Condition {
	if condition.err != nil {
		return condition
	}

	if err != nil {
		condition.err = err

		return condition
	}

	condition.predicates = append(slices.Clip(condition.predicates), added)

	return condition
}

// When returns a copy of the condition with nested as its own parenthesized
// AND group when ok is true, and the condition unchanged when it is false.
// Because the nested condition is a group, an OrWhere inside it cannot widen
// the rest of the condition. With ok false nothing is recorded; with ok true
// an empty nested condition is the same sticky error as an empty
// [Condition.WhereGroup].
//
// Example:
//
//	admin := true
//	visible := query.Where("published", true).When(admin, query.Where("draft", true).OrWhere("archived", true))
//	_ = visible
func (condition Condition) When(ok bool, nested Condition) Condition {
	if !ok {
		return condition
	}

	return condition.WhereGroup(nested)
}

// Where returns a copy of the condition with an AND value comparison. Pass
// (column, value) for equality or (column, operator, value) for an explicit
// supported operator. Equality and inequality with a typed or untyped nil
// become IS NULL and IS NOT NULL. Invalid arguments record a sticky error.
//
// Example:
//
//	active := query.Where("active", true).Where("age", ">", 18)
//	_ = active
func (condition Condition) Where(column string, args ...any) Condition {
	return condition.filter(comparisonPredicate(booleanAnd, column, args...))
}

// WhereNull returns a copy of the condition with an AND IS NULL comparison.
//
// Example:
//
//	active := query.Where("active", true).WhereNull("deleted_at")
//	_ = active
func (condition Condition) WhereNull(column string) Condition {
	return condition.filter(nullPredicate(booleanAnd, column, false))
}

// WhereNotNull returns a copy of the condition with an AND IS NOT NULL
// comparison.
//
// Example:
//
//	active := query.Where("active", true).WhereNotNull("verified_at")
//	_ = active
func (condition Condition) WhereNotNull(column string) Condition {
	return condition.filter(nullPredicate(booleanAnd, column, true))
}

// WhereIn returns a copy of the condition with an AND membership comparison.
// An empty value list, including an expanded nil slice, is always false and
// binds no arguments. Use an explicit type argument when no values infer T.
//
// Example:
//
//	active := query.Where("active", true).WhereIn("id", 1, 2, 3)
//	_ = active
func (condition Condition) WhereIn[T any](column string, values ...T) Condition {
	return condition.filter(inPredicate(booleanAnd, column, anyValues(values), false))
}

// WhereNotIn returns a copy of the condition with an AND negative membership
// comparison. An empty value list, including an expanded nil slice, is always
// true and binds no arguments; it does not restrict an UPDATE or DELETE to
// fewer rows. Use an explicit type argument when no values infer T.
//
// Example:
//
//	active := query.Where("active", true).WhereNotIn("id", 1, 2, 3)
//	_ = active
func (condition Condition) WhereNotIn[T any](column string, values ...T) Condition {
	return condition.filter(inPredicate(booleanAnd, column, anyValues(values), true))
}

// WhereBetween returns a copy of the condition with an AND inclusive range
// comparison.
//
// Example:
//
//	active := query.Where("active", true).WhereBetween("age", 18, 65)
//	_ = active
func (condition Condition) WhereBetween(column string, minimum, maximum any) Condition {
	return condition.filter(betweenPredicate(booleanAnd, column, minimum, maximum, false))
}

// WhereNotBetween returns a copy of the condition with an AND negative range
// comparison.
//
// Example:
//
//	active := query.Where("active", true).WhereNotBetween("age", 18, 65)
//	_ = active
func (condition Condition) WhereNotBetween(column string, minimum, maximum any) Condition {
	return condition.filter(betweenPredicate(booleanAnd, column, minimum, maximum, true))
}

// WhereColumn returns a copy of the condition with an AND comparison between
// columns. Pass (first, second) for equality or (first, operator, second) for
// an explicit supported operator.
//
// Example:
//
//	active := query.Where("active", true).WhereColumn("updated_at", ">", "created_at")
//	_ = active
func (condition Condition) WhereColumn(first string, args ...string) Condition {
	return condition.filter(columnPredicate(booleanAnd, first, args...))
}

// WhereRaw returns a copy of the condition with an AND filter rendered
// verbatim, such as "lower(email) = ?", with args bound to its placeholders.
// The placeholder rules of Query.HavingRaw apply: the number of ? placeholders
// must equal len(args), and ?? writes a literal question mark. Never pass user
// input as expression: it is not escaped.
//
// Example:
//
//	active := query.Where("active", true).WhereRaw("lower(email) = ?", "ada@example.test")
//	_ = active
func (condition Condition) WhereRaw(expression string, args ...any) Condition {
	return condition.filter(rawPredicate(booleanAnd, expression, args))
}

// WhereExists returns a copy of the condition with an AND EXISTS (sub) filter.
// The subquery must be a SELECT; correlate it with WhereColumn. MySQL rejects
// an UPDATE or DELETE whose subquery reads the target table (error 1093). The
// subquery's own error is kept.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	visible := query.Where("published", true).WhereExists(members)
//	_ = visible
func (condition Condition) WhereExists(sub Query) Condition {
	return condition.filter(existsPredicate(booleanAnd, sub, false))
}

// WhereNotExists returns a copy of the condition with an AND NOT EXISTS (sub)
// filter. See WhereExists for the subquery rules.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	visible := query.Where("published", true).WhereNotExists(members)
//	_ = visible
func (condition Condition) WhereNotExists(sub Query) Condition {
	return condition.filter(existsPredicate(booleanAnd, sub, true))
}

// WhereGroup returns a copy of the condition with a parenthesized AND group of
// the nested condition. The group must contain predicates: an empty condition,
// or one that recorded an error, is kept as a sticky error.
//
// Example:
//
//	active := query.Where("active", true).WhereGroup(query.Where("paid", true).OrWhere("total", 0))
//	_ = active
func (condition Condition) WhereGroup(nested Condition) Condition {
	return condition.filter(groupPredicate(booleanAnd, false, nested))
}

// WhereNotGroup returns a copy of the condition with a negated, parenthesized
// AND group of the nested condition. The group must contain predicates, as for
// WhereGroup.
//
// Example:
//
//	active := query.Where("active", true).WhereNotGroup(query.Where("banned", true).OrWhere("spam", true))
//	_ = active
func (condition Condition) WhereNotGroup(nested Condition) Condition {
	return condition.filter(groupPredicate(booleanAnd, true, nested))
}

// OrWhere returns a copy of the condition with an OR value comparison.
// Argument forms and nil handling follow Where.
//
// Example:
//
//	active := query.Where("active", true).Where("age", ">", 18).OrWhere("role", "owner")
//	_ = active
func (condition Condition) OrWhere(column string, args ...any) Condition {
	return condition.filter(comparisonPredicate(booleanOr, column, args...))
}

// OrWhereNull returns a copy of the condition with an OR IS NULL comparison.
//
// Example:
//
//	active := query.Where("active", true).WhereNull("deleted_at").OrWhereNull("deleted_at")
//	_ = active
func (condition Condition) OrWhereNull(column string) Condition {
	return condition.filter(nullPredicate(booleanOr, column, false))
}

// OrWhereNotNull returns a copy of the condition with an OR IS NOT NULL
// comparison.
//
// Example:
//
//	active := query.Where("active", true).WhereNotNull("verified_at").OrWhereNotNull("verified_at")
//	_ = active
func (condition Condition) OrWhereNotNull(column string) Condition {
	return condition.filter(nullPredicate(booleanOr, column, true))
}

// OrWhereIn returns a copy of the condition with an OR membership comparison.
// An empty value list, including an expanded nil slice, is always false and
// binds no arguments. Use an explicit type argument when no values infer T.
//
// Example:
//
//	active := query.Where("active", true).WhereIn("id", 1, 2, 3).OrWhereIn("id", 1, 2, 3)
//	_ = active
func (condition Condition) OrWhereIn[T any](column string, values ...T) Condition {
	return condition.filter(inPredicate(booleanOr, column, anyValues(values), false))
}

// OrWhereNotIn returns a copy of the condition with an OR negative membership
// comparison. An empty value list, including an expanded nil slice, is always
// true and binds no arguments; it does not restrict an UPDATE or DELETE to
// fewer rows. Use an explicit type argument when no values infer T.
//
// Example:
//
//	active := query.Where("active", true).WhereNotIn("id", 1, 2, 3).OrWhereNotIn("id", 1, 2, 3)
//	_ = active
func (condition Condition) OrWhereNotIn[T any](column string, values ...T) Condition {
	return condition.filter(inPredicate(booleanOr, column, anyValues(values), true))
}

// OrWhereBetween returns a copy of the condition with an OR inclusive range
// comparison.
//
// Example:
//
//	active := query.Where("active", true).WhereBetween("age", 18, 65).OrWhereBetween("age", 18, 65)
//	_ = active
func (condition Condition) OrWhereBetween(column string, minimum, maximum any) Condition {
	return condition.filter(betweenPredicate(booleanOr, column, minimum, maximum, false))
}

// OrWhereNotBetween returns a copy of the condition with an OR negative range
// comparison.
//
// Example:
//
//	active := query.Where("active", true).WhereNotBetween("age", 18, 65).OrWhereNotBetween("age", 18, 65)
//	_ = active
func (condition Condition) OrWhereNotBetween(column string, minimum, maximum any) Condition {
	return condition.filter(betweenPredicate(booleanOr, column, minimum, maximum, true))
}

// OrWhereColumn returns a copy of the condition with an OR comparison between
// columns. Pass (first, second) for equality or (first, operator, second) for
// an explicit supported operator.
//
// Example:
//
//	active := query.Where("active", true).WhereColumn("updated_at", ">", "created_at").OrWhereColumn("updated_at", ">", "created_at")
//	_ = active
func (condition Condition) OrWhereColumn(first string, args ...string) Condition {
	return condition.filter(columnPredicate(booleanOr, first, args...))
}

// OrWhereRaw returns a copy of the condition with an OR filter rendered
// verbatim, such as "lower(email) = ?", with args bound to its placeholders.
// The placeholder rules of Query.HavingRaw apply: the number of ? placeholders
// must equal len(args), and ?? writes a literal question mark. Never pass user
// input as expression: it is not escaped.
//
// Example:
//
//	active := query.Where("active", true).WhereRaw("lower(email) = ?", "ada@example.test").OrWhereRaw("lower(email) = ?", "ada@example.test")
//	_ = active
func (condition Condition) OrWhereRaw(expression string, args ...any) Condition {
	return condition.filter(rawPredicate(booleanOr, expression, args))
}

// OrWhereExists returns a copy of the condition with an OR EXISTS (sub)
// filter. The subquery must be a SELECT; correlate it with WhereColumn. MySQL
// rejects an UPDATE or DELETE whose subquery reads the target table (error
// 1093). The subquery's own error is kept.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	visible := query.Where("published", true).WhereExists(members).OrWhereExists(members)
//	_ = visible
func (condition Condition) OrWhereExists(sub Query) Condition {
	return condition.filter(existsPredicate(booleanOr, sub, false))
}

// OrWhereNotExists returns a copy of the condition with an OR NOT EXISTS (sub)
// filter. See WhereExists for the subquery rules.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	visible := query.Where("published", true).WhereNotExists(members).OrWhereNotExists(members)
//	_ = visible
func (condition Condition) OrWhereNotExists(sub Query) Condition {
	return condition.filter(existsPredicate(booleanOr, sub, true))
}

// OrWhereGroup returns a copy of the condition with a parenthesized OR group
// of the nested condition. The group must contain predicates: an empty
// condition, or one that recorded an error, is kept as a sticky error.
//
// Example:
//
//	active := query.Where("active", true).WhereGroup(query.Where("paid", true).OrWhere("total", 0)).OrWhereGroup(query.Where("paid", true).OrWhere("total", 0))
//	_ = active
func (condition Condition) OrWhereGroup(nested Condition) Condition {
	return condition.filter(groupPredicate(booleanOr, false, nested))
}

// OrWhereNotGroup returns a copy of the condition with a negated,
// parenthesized OR group of the nested condition. The group must contain
// predicates, as for WhereGroup.
//
// Example:
//
//	active := query.Where("active", true).WhereNotGroup(query.Where("banned", true).OrWhere("spam", true)).OrWhereNotGroup(query.Where("banned", true).OrWhere("spam", true))
//	_ = active
func (condition Condition) OrWhereNotGroup(nested Condition) Condition {
	return condition.filter(groupPredicate(booleanOr, true, nested))
}
