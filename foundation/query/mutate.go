package query

import (
	"errors"
	"maps"
	"slices"
)

// Insert turns the query into a single-row INSERT of values, a map from
// column to the value bound for it. The map is read once, and columns are
// sorted for deterministic SQL. Use [Values] to build the map from a struct.
// A later Insert replaces the rows of an earlier one.
//
// Example:
//
//	users := query.Table("users").Insert({
//		"name":  "Ada",
//		"email": "ada@example.test",
//	})
//	_ = users
func (query Query) Insert(values map[string]any) Query {
	return query.InsertRows(values)
}

// InsertRows turns the query into a multi-row INSERT, one map per row. Every
// row must name the same columns; a mismatch fails at Build. The maps are read
// once, and columns are sorted for deterministic SQL.
//
// Example:
//
//	users := query.Table("users").InsertRows({
//		"name": "Ada",
//	}, {
//		"name": "Grace",
//	})
//	_ = users
func (query Query) InsertRows(values ...map[string]any) Query {
	if query.err != nil {
		return query
	}

	if query.source != nil {
		return query.withError(errSourceMutation)
	}

	rows, err := makeRows(values)

	query.kind = KindInsert
	query.rows = rows
	query.err = err

	return query
}

// Update turns the query into an UPDATE that sets the columns of values. It
// replaces the values of an earlier Update but keeps the expressions added by
// [Query.Increment], [Query.Decrement], and [Query.SetRaw]. Without a WHERE
// clause or [Query.Scope], Build rejects it unless [Query.Unfiltered] is set.
//
// Example:
//
//	rename := query.Table("users").Where("id", 7).Update({
//		"name": "Ada",
//	})
//	_ = rename
func (query Query) Update(values map[string]any) Query {
	if query.err != nil {
		return query
	}

	if query.source != nil {
		return query.withError(errSourceMutation)
	}

	updates, err := makeAssignments(values)

	query.kind = KindUpdate
	query.updates = updates
	query.err = err

	return query
}

// Delete turns the query into a DELETE. Without a WHERE clause or
// [Query.Scope], Build rejects it unless [Query.Unfiltered] is set.
//
// Example:
//
//	remove := query.Table("sessions").Where("expires_at", "<", time.Now()).Delete()
//	_ = remove
func (query Query) Delete() Query {
	if query.source != nil {
		return query.withError(errSourceMutation)
	}

	query.kind = KindDelete

	return query
}

// Unfiltered allows an UPDATE or DELETE without a WHERE clause, affecting
// every row. Without it, Build rejects such statements. It has no effect on
// SELECT or INSERT.
//
// Example:
//
//	purge := query.Table("sessions").Delete().Unfiltered()
//	_ = purge
func (query Query) Unfiltered() Query {
	query.unfiltered = true

	return query
}

// Increment turns the query into an UPDATE that adds by to column, rendered as
// column = column + ?. It composes with [Query.Update] and other expressions;
// assigning one column twice fails at Build. A nil amount is an error.
//
// Example:
//
//	views := query.Table("posts").Where("id", 7).Increment("views", 1)
//	_ = views
func (query Query) Increment(column string, by any) Query {
	return query.addExpression(column, "+", "", []any{by})
}

// Decrement turns the query into an UPDATE that subtracts by from column,
// rendered as column = column - ?. See [Query.Increment].
//
// Example:
//
//	stock := query.Table("products").Where("id", 7).Decrement("stock", 2)
//	_ = stock
func (query Query) Decrement(column string, by any) Query {
	return query.addExpression(column, "-", "", []any{by})
}

// SetRaw turns the query into an UPDATE that assigns the SQL expression to
// column, such as SetRaw("seen_at", "COALESCE(seen_at, ?)", now). Placeholder
// rules follow [Query.HavingRaw]. Never pass user input as expression.
//
// Example:
//
//	seen := query.Table("users").Where("id", 7).SetRaw("seen_at", "COALESCE(seen_at, ?)", time.Now())
//	_ = seen
func (query Query) SetRaw(column, expression string, args ...any) Query {
	if _, err := rawIdentifier(expression); err != nil {
		return query.withError(err)
	}

	return query.addExpression(column, "", expression, args)
}

// addExpression turns the query into an UPDATE and appends a computed
// assignment.
func (query Query) addExpression(column, operator, raw string, args []any) Query {
	if query.err != nil {
		return query
	}

	if query.source != nil {
		return query.withError(errSourceMutation)
	}

	parsed, err := parseIdentifier(column, false)

	if err != nil {
		return query.withError(err)
	}

	if operator != "" && isNil(args[0]) {
		return query.withError(errors.New("increment amount cannot be nil"))
	}

	query.kind = KindUpdate
	query.expressions = append(slices.Clip(query.expressions), expression{
		column:   parsed,
		operator: operator,
		raw:      raw,
		args:     slices.Clone(args),
	})

	return query
}

// Returning asks INSERT, UPDATE, and DELETE to return the listed columns,
// such as "id" or "*". It replaces an earlier Returning. It is supported on
// [Postgres] and [SQLite]; building for [MySQL] or [ANSI], or for a SELECT,
// fails (ANSI and MySQL with [ErrUnsupported]). Execute such statements as
// queries, not exec calls.
//
// Example:
//
//	created := query.Table("users").Insert({
//		"name": "Ada",
//	}).Returning("id")
//	_ = created
func (query Query) Returning(columns ...string) Query {
	if query.err != nil {
		return query
	}

	if len(columns) == 0 {
		return query.withError(errors.New("returning requires at least one column"))
	}

	parsed, err := parseIdentifiers(columns, true)

	if err != nil {
		return query.withError(err)
	}

	query.returning = parsed

	return query
}

// parseIdentifiers validates a list of identifiers.
func parseIdentifiers(values []string, wildcard bool) ([]identifier, error) {
	identifiers := make([]identifier, 0, len(values))

	for _, value := range values {
		parsed, err := parseIdentifier(value, wildcard)

		if err != nil {
			return nil, err
		}

		identifiers = append(identifiers, parsed)
	}

	return identifiers, nil
}

// makeAssignments sorts a map into deterministic column assignments.
func makeAssignments(values map[string]any) ([]assignment, error) {
	columns := slices.Sorted(maps.Keys(values))
	assignments := make([]assignment, 0, len(columns))

	for _, column := range columns {
		parsed, err := parseIdentifier(column, false)

		if err != nil {
			return nil, err
		}

		assignments = append(assignments, assignment{
			column: parsed,
			value:  values[column],
		})
	}

	return assignments, nil
}

// makeRows converts maps into deterministic insert rows.
func makeRows(values []map[string]any) ([][]assignment, error) {
	rows := make([][]assignment, 0, len(values))

	for _, value := range values {
		row, err := makeAssignments(value)

		if err != nil {
			return nil, err
		}

		rows = append(rows, row)
	}

	return rows, nil
}
