package query

import "slices"

// filter appends a WHERE predicate, or keeps the first error: a query that
// already failed is returned as is, and a predicate that failed to build
// becomes the query's error.
func (query Query) filter(added predicate, err error) Query {
	if query.err != nil {
		return query
	}

	if err != nil {
		return query.withError(err)
	}

	query.predicates = append(slices.Clip(query.predicates), added)

	return query
}

// When adds condition as its own parenthesized AND group when ok is true and
// returns the query unchanged when it is false. Because the condition is a
// group, an OrWhere inside it cannot widen the rest of the query. With ok
// false nothing is recorded, not even an error carried by condition; with ok
// true an empty condition is the same sticky error as an empty
// [Query.WhereGroup]. Use it to apply optional filters without breaking the
// chain.
//
// Example:
//
//	search := "ada"
//	users := query.Table("users").
//		When(search != "", query.Where("name", "like", "%"+search+"%").OrWhere("email", search)).
//		When(false, query.Where("active", true))
//	_ = users
func (query Query) When(ok bool, condition Condition) Query {
	if !ok {
		return query
	}

	return query.WhereGroup(condition)
}

// Scope adds each condition as a parenthesized group that is ANDed after the
// entire nonempty user predicate chain, itself parenthesized when the
// statement compiles. Thus an OR in WhereRaw or a later OrWhere cannot bypass
// a scope, whatever order the calls come in. Raw expressions must still be
// trusted SQL with bound values; grouping does not validate or sandbox
// arbitrary SQL. Scopes also apply to UPDATE, DELETE, and [Query.Count], and
// satisfy the guard that [Query.Unfiltered] lifts. An empty condition adds
// nothing; a condition that recorded an error makes it a sticky error on the
// query. INSERT rejects scopes. An application scope is any function that
// returns a [Condition].
//
// Example:
//
//	func active() query.Condition {
//		return query.Where("active", true)
//	}
//
//	statement, err := query.Table("users").Where("role", "admin").Scope(active()).Build()
//	if err != nil {
//		return err
//	}
//	_ = statement.SQL() // SELECT * FROM "users" WHERE ("role" = ?) AND ("active" = ?)
func (query Query) Scope(conditions ...Condition) Query {
	for _, condition := range conditions {
		if query.err != nil {
			return query
		}

		if condition.err != nil {
			query = query.withError(condition.err)

			continue
		}

		if len(condition.predicates) == 0 {
			continue
		}

		query.scopes = append(slices.Clip(query.scopes), predicate{
			kind:       predicateGroup,
			boolean:    booleanAnd,
			predicates: condition.predicates,
		})
	}

	return query
}

// Where returns a copy of the query with an AND value comparison. Pass
// (column, value) for equality or (column, operator, value) for an explicit
// supported operator. Equality and inequality with a typed or untyped nil
// become IS NULL and IS NOT NULL. Invalid arguments record a sticky error.
//
// Example:
//
//	users := query.Table("users").Where("age", ">", 18)
//	_ = users
func (query Query) Where(column string, args ...any) Query {
	return query.filter(comparisonPredicate(booleanAnd, column, args...))
}

// WhereNull returns a copy of the query with an AND IS NULL comparison.
//
// Example:
//
//	users := query.Table("users").WhereNull("deleted_at")
//	_ = users
func (query Query) WhereNull(column string) Query {
	return query.filter(nullPredicate(booleanAnd, column, false))
}

// WhereNotNull returns a copy of the query with an AND IS NOT NULL comparison.
//
// Example:
//
//	users := query.Table("users").WhereNotNull("verified_at")
//	_ = users
func (query Query) WhereNotNull(column string) Query {
	return query.filter(nullPredicate(booleanAnd, column, true))
}

// WhereIn returns a copy of the query with an AND membership comparison. An
// empty value list, including an expanded nil slice, is always false and binds
// no arguments. Use an explicit type argument when no values infer T.
//
// Example:
//
//	users := query.Table("users").WhereIn("id", 1, 2, 3)
//	_ = users
func (query Query) WhereIn[T any](column string, values ...T) Query {
	return query.filter(inPredicate(booleanAnd, column, anyValues(values), false))
}

// WhereNotIn returns a copy of the query with an AND negative membership
// comparison. An empty value list, including an expanded nil slice, is always
// true and binds no arguments; it does not restrict an UPDATE or DELETE to
// fewer rows. Use an explicit type argument when no values infer T.
//
// Example:
//
//	users := query.Table("users").WhereNotIn("id", 1, 2, 3)
//	_ = users
func (query Query) WhereNotIn[T any](column string, values ...T) Query {
	return query.filter(inPredicate(booleanAnd, column, anyValues(values), true))
}

// WhereBetween returns a copy of the query with an AND inclusive range
// comparison.
//
// Example:
//
//	users := query.Table("users").WhereBetween("age", 18, 65)
//	_ = users
func (query Query) WhereBetween(column string, minimum, maximum any) Query {
	return query.filter(betweenPredicate(booleanAnd, column, minimum, maximum, false))
}

// WhereNotBetween returns a copy of the query with an AND negative range
// comparison.
//
// Example:
//
//	users := query.Table("users").WhereNotBetween("age", 18, 65)
//	_ = users
func (query Query) WhereNotBetween(column string, minimum, maximum any) Query {
	return query.filter(betweenPredicate(booleanAnd, column, minimum, maximum, true))
}

// WhereColumn returns a copy of the query with an AND comparison between
// columns. Pass (first, second) for equality or (first, operator, second) for
// an explicit supported operator.
//
// Example:
//
//	users := query.Table("users").WhereColumn("updated_at", ">", "created_at")
//	_ = users
func (query Query) WhereColumn(first string, args ...string) Query {
	return query.filter(columnPredicate(booleanAnd, first, args...))
}

// WhereRaw returns a copy of the query with an AND filter rendered verbatim,
// such as "lower(email) = ?", with args bound to its placeholders. The
// placeholder rules of Query.HavingRaw apply: the number of ? placeholders
// must equal len(args), and ?? writes a literal question mark. Never pass user
// input as expression: it is not escaped.
//
// Example:
//
//	users := query.Table("users").WhereRaw("lower(email) = ?", "ada@example.test")
//	_ = users
func (query Query) WhereRaw(expression string, args ...any) Query {
	return query.filter(rawPredicate(booleanAnd, expression, args))
}

// WhereExists returns a copy of the query with an AND EXISTS (sub) filter. The
// subquery must be a SELECT; correlate it with WhereColumn. MySQL rejects an
// UPDATE or DELETE whose subquery reads the target table (error 1093). The
// subquery's own error is kept.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	posts := query.Table("posts").WhereExists(members)
//	_ = posts
func (query Query) WhereExists(sub Query) Query {
	return query.filter(existsPredicate(booleanAnd, sub, false))
}

// WhereNotExists returns a copy of the query with an AND NOT EXISTS (sub)
// filter. See WhereExists for the subquery rules.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	posts := query.Table("posts").WhereNotExists(members)
//	_ = posts
func (query Query) WhereNotExists(sub Query) Query {
	return query.filter(existsPredicate(booleanAnd, sub, true))
}

// WhereGroup returns a copy of the query with a parenthesized AND group of the
// nested condition. The group must contain predicates: an empty condition, or
// one that recorded an error, is kept as a sticky error.
//
// Example:
//
//	users := query.Table("users").WhereGroup(query.Where("paid", true).OrWhere("total", 0))
//	_ = users
func (query Query) WhereGroup(nested Condition) Query {
	return query.filter(groupPredicate(booleanAnd, false, nested))
}

// WhereNotGroup returns a copy of the query with a negated, parenthesized AND
// group of the nested condition. The group must contain predicates, as for
// WhereGroup.
//
// Example:
//
//	users := query.Table("users").WhereNotGroup(query.Where("banned", true).OrWhere("spam", true))
//	_ = users
func (query Query) WhereNotGroup(nested Condition) Query {
	return query.filter(groupPredicate(booleanAnd, true, nested))
}

// OrWhere returns a copy of the query with an OR value comparison. Argument
// forms and nil handling follow Where.
//
// Example:
//
//	users := query.Table("users").Where("age", ">", 18).OrWhere("role", "owner")
//	_ = users
func (query Query) OrWhere(column string, args ...any) Query {
	return query.filter(comparisonPredicate(booleanOr, column, args...))
}

// OrWhereNull returns a copy of the query with an OR IS NULL comparison.
//
// Example:
//
//	users := query.Table("users").WhereNull("deleted_at").OrWhereNull("deleted_at")
//	_ = users
func (query Query) OrWhereNull(column string) Query {
	return query.filter(nullPredicate(booleanOr, column, false))
}

// OrWhereNotNull returns a copy of the query with an OR IS NOT NULL
// comparison.
//
// Example:
//
//	users := query.Table("users").WhereNotNull("verified_at").OrWhereNotNull("verified_at")
//	_ = users
func (query Query) OrWhereNotNull(column string) Query {
	return query.filter(nullPredicate(booleanOr, column, true))
}

// OrWhereIn returns a copy of the query with an OR membership comparison. An
// empty value list, including an expanded nil slice, is always false and binds
// no arguments. Use an explicit type argument when no values infer T.
//
// Example:
//
//	users := query.Table("users").WhereIn("id", 1, 2, 3).OrWhereIn("id", 1, 2, 3)
//	_ = users
func (query Query) OrWhereIn[T any](column string, values ...T) Query {
	return query.filter(inPredicate(booleanOr, column, anyValues(values), false))
}

// OrWhereNotIn returns a copy of the query with an OR negative membership
// comparison. An empty value list, including an expanded nil slice, is always
// true and binds no arguments; it does not restrict an UPDATE or DELETE to
// fewer rows. Use an explicit type argument when no values infer T.
//
// Example:
//
//	users := query.Table("users").WhereNotIn("id", 1, 2, 3).OrWhereNotIn("id", 1, 2, 3)
//	_ = users
func (query Query) OrWhereNotIn[T any](column string, values ...T) Query {
	return query.filter(inPredicate(booleanOr, column, anyValues(values), true))
}

// OrWhereBetween returns a copy of the query with an OR inclusive range
// comparison.
//
// Example:
//
//	users := query.Table("users").WhereBetween("age", 18, 65).OrWhereBetween("age", 18, 65)
//	_ = users
func (query Query) OrWhereBetween(column string, minimum, maximum any) Query {
	return query.filter(betweenPredicate(booleanOr, column, minimum, maximum, false))
}

// OrWhereNotBetween returns a copy of the query with an OR negative range
// comparison.
//
// Example:
//
//	users := query.Table("users").WhereNotBetween("age", 18, 65).OrWhereNotBetween("age", 18, 65)
//	_ = users
func (query Query) OrWhereNotBetween(column string, minimum, maximum any) Query {
	return query.filter(betweenPredicate(booleanOr, column, minimum, maximum, true))
}

// OrWhereColumn returns a copy of the query with an OR comparison between
// columns. Pass (first, second) for equality or (first, operator, second) for
// an explicit supported operator.
//
// Example:
//
//	users := query.Table("users").WhereColumn("updated_at", ">", "created_at").OrWhereColumn("updated_at", ">", "created_at")
//	_ = users
func (query Query) OrWhereColumn(first string, args ...string) Query {
	return query.filter(columnPredicate(booleanOr, first, args...))
}

// OrWhereRaw returns a copy of the query with an OR filter rendered verbatim,
// such as "lower(email) = ?", with args bound to its placeholders. The
// placeholder rules of Query.HavingRaw apply: the number of ? placeholders
// must equal len(args), and ?? writes a literal question mark. Never pass user
// input as expression: it is not escaped.
//
// Example:
//
//	users := query.Table("users").WhereRaw("lower(email) = ?", "ada@example.test").OrWhereRaw("lower(email) = ?", "ada@example.test")
//	_ = users
func (query Query) OrWhereRaw(expression string, args ...any) Query {
	return query.filter(rawPredicate(booleanOr, expression, args))
}

// OrWhereExists returns a copy of the query with an OR EXISTS (sub) filter.
// The subquery must be a SELECT; correlate it with WhereColumn. MySQL rejects
// an UPDATE or DELETE whose subquery reads the target table (error 1093). The
// subquery's own error is kept.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	posts := query.Table("posts").WhereExists(members).OrWhereExists(members)
//	_ = posts
func (query Query) OrWhereExists(sub Query) Query {
	return query.filter(existsPredicate(booleanOr, sub, false))
}

// OrWhereNotExists returns a copy of the query with an OR NOT EXISTS (sub)
// filter. See WhereExists for the subquery rules.
//
// Example:
//
//	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
//	posts := query.Table("posts").WhereNotExists(members).OrWhereNotExists(members)
//	_ = posts
func (query Query) OrWhereNotExists(sub Query) Query {
	return query.filter(existsPredicate(booleanOr, sub, true))
}

// OrWhereGroup returns a copy of the query with a parenthesized OR group of
// the nested condition. The group must contain predicates: an empty condition,
// or one that recorded an error, is kept as a sticky error.
//
// Example:
//
//	users := query.Table("users").WhereGroup(query.Where("paid", true).OrWhere("total", 0)).OrWhereGroup(query.Where("paid", true).OrWhere("total", 0))
//	_ = users
func (query Query) OrWhereGroup(nested Condition) Query {
	return query.filter(groupPredicate(booleanOr, false, nested))
}

// OrWhereNotGroup returns a copy of the query with a negated, parenthesized OR
// group of the nested condition. The group must contain predicates, as for
// WhereGroup.
//
// Example:
//
//	users := query.Table("users").Where("active", true).OrWhereNotGroup(query.Where("banned", true).OrWhere("spam", true))
//	_ = users
func (query Query) OrWhereNotGroup(nested Condition) Query {
	return query.filter(groupPredicate(booleanOr, true, nested))
}
