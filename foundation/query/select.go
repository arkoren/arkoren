package query

import (
	"errors"
	"slices"
)

// Select replaces the selected columns. An empty selection compiles as *.
// Columns may be qualified ("users.id") or "*" / "users.*".
//
// Example:
//
//	users := query.Table("users").Select("id", "name")
//	_ = users
func (query Query) Select(columns ...string) Query {
	if query.err != nil {
		return query
	}

	query.columns = nil

	return query.AddSelect(columns...)
}

// AddSelect appends selected columns to those already selected.
//
// Example:
//
//	users := query.Table("users").Select("id").AddSelect("name")
//	_ = users
func (query Query) AddSelect(columns ...string) Query {
	if query.err != nil {
		return query
	}

	parsed, err := parseIdentifiers(columns, true)

	if err != nil {
		return query.withError(err)
	}

	query.columns = append(slices.Clip(query.columns), parsed...)

	return query
}

// SelectRaw appends expression, such as "COUNT(*) AS total", to the
// selected columns verbatim. An empty expression is an error. Never pass user
// input: it is not escaped. Unlike [Query.HavingRaw], SelectRaw takes no
// arguments and does not scan placeholders: a ? is copied as written, so use
// the single ? for PostgreSQL's JSON operator, not the ?? binding escape.
//
// Example:
//
//	users := query.Table("users").Select("role").SelectRaw("COUNT(*) AS total").GroupBy("role")
//	_ = users
func (query Query) SelectRaw(expression string) Query {
	if query.err != nil {
		return query
	}

	raw, err := rawIdentifier(expression)

	if err != nil {
		return query.withError(err)
	}

	query.columns = append(slices.Clip(query.columns), raw)

	return query
}

// Distinct makes the select statement return distinct rows.
//
// Example:
//
//	roles := query.Table("users").Select("role").Distinct()
//	_ = roles
func (query Query) Distinct() Query {
	query.distinct = true

	return query
}

// Join appends an inner join with a column comparison, such as
// Join("posts", "posts.user_id", "=", "users.id").
//
// Example:
//
//	posts := query.Table("users").Join("posts", "posts.user_id", "=", "users.id")
//	_ = posts
func (query Query) Join(table, first, operator, second string) Query {
	return query.addJoin(innerJoin, table, first, operator, second)
}

// LeftJoin appends a left join with a column comparison.
//
// Example:
//
//	posts := query.Table("users").LeftJoin("posts", "posts.user_id", "=", "users.id")
//	_ = posts
func (query Query) LeftJoin(table, first, operator, second string) Query {
	return query.addJoin(leftJoin, table, first, operator, second)
}

// RightJoin appends a right join with a column comparison.
//
// Example:
//
//	posts := query.Table("users").RightJoin("posts", "posts.user_id", "=", "users.id")
//	_ = posts
func (query Query) RightJoin(table, first, operator, second string) Query {
	return query.addJoin(rightJoin, table, first, operator, second)
}

// CrossJoin appends a cross join, which has no condition.
//
// Example:
//
//	pairs := query.Table("users").CrossJoin("roles")
//	_ = pairs
func (query Query) CrossJoin(table string) Query {
	return query.addJoin(crossJoin, table, "", "", "")
}

// addJoin validates and appends one structured join.
func (query Query) addJoin(kind joinKind, table, first, operator, second string) Query {
	if query.err != nil {
		return query
	}

	joined, err := makeJoin(kind, table, first, operator, second)

	if err != nil {
		return query.withError(err)
	}

	query.joins = append(slices.Clip(query.joins), joined)

	return query
}

// GroupBy appends grouping columns.
//
// Example:
//
//	totals := query.Table("orders").Select("customer_id").SelectRaw("SUM(total)").GroupBy("customer_id")
//	_ = totals
func (query Query) GroupBy(columns ...string) Query {
	if query.err != nil {
		return query
	}

	parsed, err := parseIdentifiers(columns, false)

	if err != nil {
		return query.withError(err)
	}

	query.groups = append(slices.Clip(query.groups), parsed...)

	return query
}

// Having appends an AND aggregate filter. Use a compatible grouped or
// aggregate selection; the database validates grouping semantics. Comparison
// arguments follow [Query.Where].
//
// Example:
//
//	busy := query.Table("orders").GroupBy("customer_id").Having("COUNT(*)", ">", 5)
//	_ = busy
func (query Query) Having(column string, args ...any) Query {
	return query.addHaving(booleanAnd, column, args...)
}

// OrHaving appends an OR aggregate filter. Selection and grouping
// requirements are those of [Query.Having].
//
// Example:
//
//	busy := query.Table("orders").GroupBy("customer_id").
//		Having("COUNT(*)", ">", 5).
//		OrHaving("SUM(total)", ">", 1000)
//	_ = busy
func (query Query) OrHaving(column string, args ...any) Query {
	return query.addHaving(booleanOr, column, args...)
}

// HavingRaw appends an AND aggregate filter rendered verbatim, such as
// "COUNT(*) > ?", with args bound to its placeholders. An empty expression is
// an error, and the number of ? placeholders must equal len(args); write ??
// for a literal question mark. Never pass user input as expression: it is not
// escaped.
//
// Example:
//
//	busy := query.Table("orders").GroupBy("customer_id").HavingRaw("COUNT(*) > ?", 5)
//	_ = busy
func (query Query) HavingRaw(expression string, args ...any) Query {
	if query.err != nil {
		return query
	}

	built, err := rawPredicate(booleanAnd, expression, args)

	if err != nil {
		return query.withError(err)
	}

	query.havings = append(slices.Clip(query.havings), built)

	return query
}

// addHaving appends an aggregate comparison joined by boolean.
func (query Query) addHaving(boolean booleanOperator, column string, args ...any) Query {
	if query.err != nil {
		return query
	}

	built, err := comparisonPredicate(boolean, column, args...)

	if err != nil {
		return query.withError(err)
	}

	query.havings = append(slices.Clip(query.havings), built)

	return query
}

// OrderBy appends ascending ordering for column.
//
// Example:
//
//	users := query.Table("users").OrderBy("name").OrderByDesc("id")
//	_ = users
func (query Query) OrderBy(column string) Query {
	return query.addOrder(column, "ASC")
}

// OrderByDesc appends descending ordering for column.
//
// Example:
//
//	users := query.Table("users").OrderByDesc("created_at")
//	_ = users
func (query Query) OrderByDesc(column string) Query {
	return query.addOrder(column, "DESC")
}

// Latest orders descending by column.
//
// Example:
//
//	users := query.Table("users").Latest("created_at")
//	_ = users
func (query Query) Latest(column string) Query {
	return query.OrderByDesc(column)
}

// Oldest orders ascending by column.
//
// Example:
//
//	users := query.Table("users").Oldest("created_at")
//	_ = users
func (query Query) Oldest(column string) Query {
	return query.OrderBy(column)
}

// addOrder appends one structured ordering.
func (query Query) addOrder(column, direction string) Query {
	if query.err != nil {
		return query
	}

	parsed, err := parseIdentifier(column, false)

	if err != nil {
		return query.withError(err)
	}

	query.orders = append(slices.Clip(query.orders), order{
		column:    parsed,
		direction: direction,
	})

	return query
}

// Limit restricts the maximum number of returned rows. Only SELECT accepts
// it; INSERT, UPDATE, and DELETE reject it at Build.
// Omission leaves the result unbounded. Zero explicitly requests no rows;
// negative input records an error that later calls cannot repair. A later
// Limit replaces an earlier valid one.
//
// Example:
//
//	page := query.Table("users").OrderBy("id").Limit(20)
//	_ = page
func (query Query) Limit(limit int) Query {
	if limit < 0 {
		return query.withError(errors.New("limit cannot be negative"))
	}

	query.limit = &limit

	return query
}

// Offset skips rows before returning results. It may be used without Limit;
// each dialect then emits its own unbounded-limit form. Only SELECT accepts
// it.
// Omission adds no offset clause. Zero explicitly skips no rows and remains
// visible through Inspect; negative input records a sticky validation error.
//
// Example:
//
//	page := query.Table("users").OrderBy("id").Limit(20).Offset(40)
//	_ = page
func (query Query) Offset(offset int) Query {
	if offset < 0 {
		return query.withError(errors.New("offset cannot be negative"))
	}

	query.offset = &offset

	return query
}

// ForUpdate locks the selected rows against concurrent writes until the
// transaction ends, rendered as FOR UPDATE. Locking is supported on
// [Postgres] and [MySQL]; [SQLite] has no row locks and [ANSI] has no portable
// form, so those dialects fail with [ErrUnsupported]. Only SELECT accepts it.
// PostgreSQL also rejects DISTINCT, GROUP BY, and HAVING with a row lock,
// returning ErrUnsupported. Raw expressions remain database-validated.
//
// Example:
//
//	next := query.Table("jobs").Where("state", "ready").ForUpdate().SkipLocked().Limit(1)
//	_ = next
func (query Query) ForUpdate() Query {
	query.lock = lockUpdate

	return query
}

// ForShare locks the selected rows against concurrent updates while allowing
// other readers to lock them, rendered as FOR SHARE. MySQL needs 8.0 or later.
// See [Query.ForUpdate] for dialect support.
//
// Example:
//
//	row := query.Table("accounts").Where("id", 7).ForShare()
//	_ = row
func (query Query) ForShare() Query {
	query.lock = lockShare

	return query
}

// SkipLocked makes a locking SELECT skip rows another transaction has
// locked. It requires [Query.ForUpdate] or [Query.ForShare] and cannot
// combine with [Query.NoWait].
//
// Example:
//
//	next := query.Table("jobs").ForUpdate().SkipLocked().Limit(1)
//	_ = next
func (query Query) SkipLocked() Query {
	query.skipLocked = true

	return query
}

// NoWait makes a locking SELECT fail at once when a row is locked by another
// transaction. It requires [Query.ForUpdate] or [Query.ForShare] and cannot
// combine with [Query.SkipLocked].
//
// Example:
//
//	row := query.Table("accounts").Where("id", 7).ForUpdate().NoWait()
//	_ = row
func (query Query) NoWait() Query {
	query.noWait = true

	return query
}

// makeJoin validates a structured join.
func makeJoin(kind joinKind, table, first, operator, second string) (join, error) {
	tableIdentifier, err := parseIdentifier(table, false)

	if err != nil || kind == crossJoin {
		return join{
			kind:  kind,
			table: tableIdentifier,
		}, err
	}

	built, err := columnPredicate(booleanAnd, first, operator, second)

	if err != nil {
		return join{}, err
	}

	return join{
		kind:     kind,
		table:    tableIdentifier,
		first:    built.column,
		operator: built.operator,
		second:   built.second,
	}, nil
}
