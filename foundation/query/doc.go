// Package query builds parameterized SQL statements from structured,
// composable query state.
//
// [Query.Build] emits ANSI SQL: "?" placeholders, double-quoted
// identifiers, and OFFSET n ROWS / FETCH FIRST n ROWS ONLY for paging.
// [Query.BuildFor] compiles for a specific [Dialect]: [Postgres] numbers
// placeholders, [MySQL] quotes identifiers with backticks, and [MySQL],
// [SQLite], and [Postgres] page with LIMIT and OFFSET. An OFFSET without a
// LIMIT renders as LIMIT 18446744073709551615 OFFSET n on MySQL, LIMIT -1
// OFFSET n on SQLite, and a bare OFFSET n on Postgres. [SQLite] otherwise
// shares ANSI placeholders and identifier quoting. Use SelectRaw and
// HavingRaw for aggregates and other expressions the structured API cannot
// express.
//
// A [Query] is an immutable value. [Table] and [FromRaw] start one, and every
// method returns a new Query and leaves its receiver unchanged, so a stored
// query is a safe base for variants, including from several goroutines. The
// first invalid input is kept and reported by Build wrapped in
// [ErrInvalidQuery]; later calls cannot repair it. Containers passed in, such
// as column lists and row maps, are copied; argument objects are not. Values
// become positional bindings; identifiers are validated and quoted.
//
// Example:
//
//	import "arkoren.dev/foundation/query"
//
//	orders := query.Table("orders").
//		Select("id", "total").
//		Where("tenant_id", tenant).
//		When(status != "", query.Where("status", status)).
//		WhereGroup(query.Where("paid", true).OrWhere("total", 0)).
//		OrderBy("id").
//		Limit(20)
//
//	statement, err := orders.BuildFor(query.Postgres)
//	if err != nil {
//		return err
//	}
//	_ = statement.SQL()
//
//	rename := query.Table("users").Where("id", 7).Update({
//		"name": "Ada",
//	})
//	_ = rename
//
// # Conditions
//
// A [Condition] is an immutable list of filters. The package functions
// [Where], [WhereNull], [WhereIn], [WhereBetween], [WhereColumn],
// [WhereExists], [WhereRaw], [WhereGroup] and their NOT forms start one; its
// methods have the same Where and OrWhere names a Query has, plus When.
// [Query.WhereGroup], [Query.When] and [Query.Scope] take conditions, never
// callbacks. [Query.When] adds its condition as its own group, so an OR inside
// it cannot widen the query. An application scope is a function that returns a
// Condition. An empty condition given to a group or an enabled When is an
// error that stays on the query.
//
// # Raw sources, statements, and conditions
//
// [FromRaw] starts a SELECT from a subquery, rendered as FROM (sql) AS alias
// with the alias set by [Query.As] ("t" by default). Its arguments bind
// before the outer query's. WhereRaw and OrWhereRaw add verbatim conditions
// like HavingRaw. [Raw] wraps a whole statement for Exec, Select, and Find
// calls the structured API cannot express; it satisfies [Statementer] but is opaque.
// Both [Query] and [RawStatement] have a Statements method returning themselves,
// the shape a migration step needs.
//
// # Mutation features
//
// [Query.Returning] appends RETURNING on [Postgres] and [SQLite] and fails
// with [ErrUnsupported] elsewhere. [Query.OnConflict] followed by DoUpdate
// or DoNothing builds an upsert: ON CONFLICT on Postgres and SQLite, ON
// DUPLICATE KEY UPDATE with VALUES() or INSERT IGNORE on MySQL, and
// [ErrUnsupported] on [ANSI]. [Query.Increment], [Query.Decrement], and
// [Query.SetRaw] add computed assignments that compose with
// [Query.Update]. [Query.ForUpdate], [Query.ForShare],
// [Query.SkipLocked], and [Query.NoWait] lock selected rows on [Postgres]
// and [MySQL] 8; SQLite and ANSI fail with [ErrUnsupported].
// PostgreSQL row locks also reject DISTINCT, GROUP BY, and HAVING. SQLite
// rejects qualified written column names in INSERT, UPDATE, and conflict
// clauses with ErrUnsupported; qualified tables and read references remain
// available. Duplicate DoUpdate assignments are invalid on every dialect.
//
// # Introspection and pagination
//
// [Query.Inspect] returns a read-only [Spec] copy of the query's table,
// orders, paging, and shape: its [Kind] (SELECT, INSERT, UPDATE, or DELETE) and
// its [Order] list. [Query.Count] derives the matching COUNT(*)
// query, wrapping grouped, DISTINCT, HAVING, and raw-sourced queries in a
// subquery. [Query.Seek] adds keyset (cursor) pagination filters from the
// query's orders. Both transformations leave the base unchanged.
// Limit and Offset reject negative inputs. Limit(0) requests no rows rather
// than an unbounded result; Offset(0) remains an explicit zero in Inspect.
//
// # Scopes and exists
//
// [Query.Scope] groups the entire nonempty user filter chain, then ANDs
// each condition as its own group. Neither a later OrWhere nor a disjunction in
// [Query.WhereRaw] can bypass a scope. Scopes also apply to UPDATE, DELETE,
// and [Query.Count], and satisfy the [Query.Unfiltered] guard. An empty
// scope is a no-op. Raw text must remain trusted, constant SQL with bound
// values: grouping does not validate arbitrary SQL. Without scopes, raw
// precedence is unchanged.
// [Query.WhereExists] and its NOT and OR variants take a SELECT query,
// correlated with [Query.WhereColumn]. MySQL fails with error 1093 when an
// UPDATE or DELETE subquery reads the target table.
//
// UPDATE and DELETE statements without a WHERE clause are rejected unless
// [Query.Unfiltered] is called, which explicitly allows them to affect every
// row. INSERT, UPDATE, and DELETE queries that carry clauses they cannot
// render, such as joins, grouping, ordering, limits, or DISTINCT, fail at
// Build instead of silently dropping them.
// An empty WhereIn list is false; an empty WhereNotIn list is true. Neither
// binds arguments. A negative membership with no values therefore does not
// restrict the affected rows, even though it satisfies the WHERE guard.
//
// # Raw expressions and literal safety
//
// SelectRaw and HavingRaw render their expression verbatim and cannot be
// validated: never build one from user input; pass values as arguments. A raw
// expression that accepts arguments, such as HavingRaw, binds them through
// "?" placeholders, which BuildFor rewrites to the dialect placeholder.
// SelectRaw takes no arguments and copies its expression without scanning:
// write a single "?" for a PostgreSQL JSON operator there, not "??".
// Placeholders are counted outside '...', "...",
// and `...` quotes, -- line comments, and /* */ block comments. The number of
// placeholders must equal the number of arguments, and "??" writes a literal
// "?" (for example the PostgreSQL jsonb operator). An empty expression is an
// error. Block comments nest on ANSI and PostgreSQL; MySQL and SQLite end a
// block comment at the first */. PostgreSQL line comments end at CR or LF;
// other dialects use LF. Backslash escapes inside MySQL strings and
// PostgreSQL dollar quoting are not understood, so keep such text out of raw
// expressions or pass it as an argument.
// MySQL recognizes -- as a comment only before whitespace or a control
// character; otherwise the scanner retains the two subtraction/minus tokens.
// Structured IS DISTINCT FROM and IS NOT DISTINCT FROM comparisons fail with
// [ErrUnsupported] on MySQL; ILIKE and NOT ILIKE require PostgreSQL. These
// dialect checks also apply to column comparisons and join conditions.
//
// DDL lives in the subpackage [arkoren.dev/foundation/query/schema], which
// compiles to argument-free statements through [Raw] and reports dialect limits
// with [ErrUnsupported]. [Dialect.TransactionalDDL] tells whether DDL rolls
// back, and [Dialect.Quote] quotes one identifier part for a dialect.
//
// # Structs and named parameters
//
// [Values] turns a struct into a column-to-value map for [Query.Insert] and
// [Query.Update], and
// [Targets] returns the scan destinations of a result row for a struct, with
// one set of field rules (see [Values]). [RawNamed] writes caller SQL with
// :name placeholders instead of ?, so a map from [Values] can bind it.
// Only and Except retain copied column names. Only() adds no restriction;
// Except() drops nothing. Values retains field objects rather than converting
// them: a nonpointer embedded T with only a pointer Valuer maps its fields,
// whereas an embedded *T implementing Valuer stays one bound pointer value.
//
// Package query only builds statements. Database execution, result scanning,
// and transactions belong to the database contract and its drivers.
package query
