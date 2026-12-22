package query

// The package functions in this file start a [Condition] with one predicate,
// so a filter can be written, stored, and passed around before any query
// exists. Each equals calling the method of the same name on an empty
// Condition; continue a condition with the Where and OrWhere methods.

// Where starts a condition with an AND value comparison. Pass (column, value)
// for equality or (column, operator, value) for an explicit supported
// operator. Equality and inequality with a typed or untyped nil become IS NULL
// and IS NOT NULL. Invalid arguments record a sticky error.
//
// Example:
//
//	active := query.Where("age", ">", 18)
//	_ = active
func Where(column string, args ...any) Condition {
	return Condition{}.Where(column, args...)
}

// WhereNull starts a condition with an AND IS NULL comparison.
//
// Example:
//
//	active := query.WhereNull("deleted_at")
//	_ = active
func WhereNull(column string) Condition {
	return Condition{}.WhereNull(column)
}

// WhereNotNull starts a condition with an AND IS NOT NULL comparison.
//
// Example:
//
//	active := query.WhereNotNull("verified_at")
//	_ = active
func WhereNotNull(column string) Condition {
	return Condition{}.WhereNotNull(column)
}

// WhereIn starts a condition with an AND membership comparison. An empty value
// list, including an expanded nil slice, is always false and binds no
// arguments. Use an explicit type argument when no values infer T.
//
// Example:
//
//	active := query.WhereIn("id", 1, 2, 3)
//	_ = active
func WhereIn[T any](column string, values ...T) Condition {
	return Condition{}.WhereIn(column, values...)
}

// WhereNotIn starts a condition with an AND negative membership comparison. An
// empty value list, including an expanded nil slice, is always true and binds
// no arguments; it does not restrict an UPDATE or DELETE to fewer rows. Use an
// explicit type argument when no values infer T.
//
// Example:
//
//	active := query.WhereNotIn("id", 1, 2, 3)
//	_ = active
func WhereNotIn[T any](column string, values ...T) Condition {
	return Condition{}.WhereNotIn(column, values...)
}

// WhereBetween starts a condition with an AND inclusive range comparison.
//
// Example:
//
//	active := query.WhereBetween("age", 18, 65)
//	_ = active
func WhereBetween(column string, minimum, maximum any) Condition {
	return Condition{}.WhereBetween(column, minimum, maximum)
}

// WhereNotBetween starts a condition with an AND negative range comparison.
//
// Example:
//
//	active := query.WhereNotBetween("age", 18, 65)
//	_ = active
func WhereNotBetween(column string, minimum, maximum any) Condition {
	return Condition{}.WhereNotBetween(column, minimum, maximum)
}

// WhereColumn starts a condition with an AND comparison between columns. Pass
// (first, second) for equality or (first, operator, second) for an explicit
// supported operator.
//
// Example:
//
//	active := query.WhereColumn("updated_at", ">", "created_at")
//	_ = active
func WhereColumn(first string, args ...string) Condition {
	return Condition{}.WhereColumn(first, args...)
}

// WhereRaw starts a condition with an AND filter rendered verbatim, such as
// "lower(email) = ?", with args bound to its placeholders. The placeholder
// rules of Query.HavingRaw apply: the number of ? placeholders must equal
// len(args), and ?? writes a literal question mark. Never pass user input as
// expression: it is not escaped.
//
// Example:
//
//	active := query.WhereRaw("lower(email) = ?", "ada@example.test")
//	_ = active
func WhereRaw(expression string, args ...any) Condition {
	return Condition{}.WhereRaw(expression, args...)
}

// WhereExists starts a condition with an AND EXISTS (sub) filter. The subquery
// must be a SELECT; correlate it with WhereColumn. MySQL rejects an UPDATE or
// DELETE whose subquery reads the target table (error 1093). The subquery's
// own error is kept.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	visible := query.WhereExists(members)
//	_ = visible
func WhereExists(sub Query) Condition {
	return Condition{}.WhereExists(sub)
}

// WhereNotExists starts a condition with an AND NOT EXISTS (sub) filter. See
// WhereExists for the subquery rules.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	visible := query.WhereNotExists(members)
//	_ = visible
func WhereNotExists(sub Query) Condition {
	return Condition{}.WhereNotExists(sub)
}

// WhereGroup starts a condition with a parenthesized AND group of the nested
// condition. The group must contain predicates: an empty condition, or one
// that recorded an error, is kept as a sticky error.
//
// Example:
//
//	active := query.WhereGroup(query.Where("paid", true).OrWhere("total", 0))
//	_ = active
func WhereGroup(nested Condition) Condition {
	return Condition{}.WhereGroup(nested)
}

// WhereNotGroup starts a condition with a negated, parenthesized AND group of
// the nested condition. The group must contain predicates, as for WhereGroup.
//
// Example:
//
//	active := query.WhereNotGroup(query.Where("banned", true).OrWhere("spam", true))
//	_ = active
func WhereNotGroup(nested Condition) Condition {
	return Condition{}.WhereNotGroup(nested)
}
