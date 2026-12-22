package query

import (
	"errors"
	"fmt"
)

// Query is an immutable SQL definition, compiled lazily for a chosen dialect.
// Start one with [Table] or [FromRaw] and describe it with chained methods.
// Every method returns a new Query and leaves its receiver unchanged, so a
// stored Query is a safe base for any number of variants, including from
// several goroutines. The first invalid input is kept and reported by Build
// and BuildFor wrapped in [ErrInvalidQuery]; later calls cannot repair it.
// The zero Query has no table and fails to build. Argument objects passed to
// the methods remain caller-owned: do not mutate them while compiling or
// executing.
//
// Example:
//
//	users := query.Table("users").Where("active", true).OrderBy("name")
//	admins := users.Where("role", "admin") // users is unchanged
//	statement, err := admins.BuildFor(query.Postgres)
//	if err != nil {
//		return err
//	}
//	_ = statement.SQL()
type Query struct {
	// queryState is the representation; no published method writes it in place.
	queryState
}

// Table starts a SELECT * query on the table name, which may be schema
// qualified ("public.users"). An invalid name returns a query that fails to
// build, whatever is chained on it. Chain methods to select columns, filter,
// order, or turn it into an INSERT, UPDATE, or DELETE.
//
// Example:
//
//	users := query.Table("users").Select("id", "name")
//	_ = users
func Table(name string) Query {
	table, err := parseIdentifier(name, false)

	return Query{
		queryState: queryState{
			kind:  KindSelect,
			table: table,
			err:   err,
		},
	}
}

// FromRaw starts a SELECT over a raw subquery, with default alias "t". Use
// [Query.As] to change the alias. Positional or named source arguments bind
// before outer predicates through the normal dialect compiler, not precompiled
// SQL. Empty SQL is invalid, and a FromRaw query supports only SELECT.
// Trusted SQL is required because the source text is not escaped.
//
// Example:
//
//	users := query.FromRaw(query.Raw("SELECT id FROM users WHERE active = ?", true)).
//		Where("id", ">", 10)
//	_ = users
func FromRaw(raw RawStatement) Query {
	_, err := rawIdentifier(raw.query)

	if err != nil {
		return Query{
			queryState: queryState{
				err: err,
			},
		}
	}

	return Query{
		queryState: queryState{
			source: &source{
				raw: raw,
			},
		},
	}
}

// From sets the query's source table, replacing the one given to [Table] and
// dropping any [FromRaw] source and alias.
//
// Example:
//
//	users := query.Table("users").From("accounts")
//	_ = users
func (query Query) From(name string) Query {
	if query.err != nil {
		return query
	}

	table, err := parseIdentifier(name, false)

	query.table = table
	query.source = nil
	query.alias = identifier{}
	query.err = err

	return query
}

// As names the subquery source of a [FromRaw] query. It is an error on
// queries without a raw source: plain tables cannot be aliased, and a table
// name with an alias, such as "posts p", is an invalid identifier.
//
// Example:
//
//	users := query.FromRaw(query.Raw("SELECT id FROM users")).As("members")
//	_ = users
func (query Query) As(alias string) Query {
	if query.err != nil {
		return query
	}

	if query.source == nil {
		return query.withError(errors.New("as requires a FromRaw source"))
	}

	parsed, err := parseIdentifier(alias, false)

	if err != nil || len(parsed.parts) != 1 {
		return query.withError(fmt.Errorf("invalid alias %q", alias))
	}

	query.alias = parsed

	return query
}

// IsSelect reports whether the query compiles to a SELECT statement, as
// opposed to an INSERT, UPDATE, or DELETE.
//
// Example:
//
//	users := query.Table("users")
//	_ = users.IsSelect() // true
func (query Query) IsSelect() bool {
	return query.kind == KindSelect
}

// Statements returns the query itself as the single statement it compiles to.
// It lets a Query be a step of a migration, which accepts anything with a
// Statements method, and keeps the shape of schema operations, whose
// statements come in execution order.
//
// Example:
//
//	statements := query.Table("users").Delete().Unfiltered().Statements()
//	statement, err := statements[0].BuildFor(query.Postgres)
//	if err != nil {
//		return err
//	}
//	_ = statement.SQL() // DELETE FROM "users"
func (query Query) Statements() []Statementer {
	return []Statementer{query}
}

// Build compiles the query into parameterized SQL for the [ANSI] dialect.
//
// Example:
//
//	statement, err := query.Table("users").Where("id", 7).Build()
//	if err != nil {
//		return err
//	}
//	_ = statement.SQL() // SELECT * FROM "users" WHERE "id" = ?
func (query Query) Build() (Statement, error) {
	return query.BuildFor(ANSI)
}

// BuildFor compiles the query into parameterized SQL for dialect. Raw
// expressions passed to *Raw methods use ? placeholders; BuildFor rewrites
// each ? outside quoted text and comments to the dialect placeholder, and
// ?? stands for a literal question mark. INSERT, UPDATE, and DELETE queries
// that carry clauses they cannot use, such as joins or limits, fail.
// SQLite rejects qualified INSERT, UPDATE, and conflict column names with
// ErrUnsupported; qualified table names and read-side references remain valid.
// Every failure matches [ErrInvalidQuery]; dialect gaps also match
// [ErrUnsupported]. The query is not changed and may be compiled repeatedly,
// including concurrently.
//
// Example:
//
//	statement, err := query.Table("users").Where("id", 7).BuildFor(query.Postgres)
//	if err != nil {
//		return err
//	}
//	_ = statement.SQL() // SELECT * FROM "users" WHERE "id" = $1
func (query Query) BuildFor(dialect Dialect) (Statement, error) {
	if query.err != nil {
		return Statement{}, fmt.Errorf("%w: %w", ErrInvalidQuery, query.err)
	}

	statementCompiler := compiler{
		dialect: dialect,
	}

	if err := statementCompiler.compile(query.queryState); err != nil {
		return Statement{}, fmt.Errorf("%w: %w", ErrInvalidQuery, err)
	}

	return Statement{
		query: statementCompiler.String(),
		args:  statementCompiler.args,
	}, nil
}
