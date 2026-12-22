package query_test

import (
	"fmt"
	"reflect"
	"testing"

	"arkoren.dev/foundation/query"
)

// TestWhereRaw verifies WhereRaw and OrWhereRaw on every dialect.
func TestWhereRaw(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("active", true).
		WhereRaw("lower(email) = ?", "a@b.c").
		OrWhereRaw("age > ? AND age < ?", 1, 9)

	requireSQL(t, definition, query.ANSI,
		`SELECT * FROM "users" WHERE "active" = ? AND lower(email) = ? OR age > ? AND age < ?`)
	requireSQL(t, definition, query.SQLite,
		`SELECT * FROM "users" WHERE "active" = ? AND lower(email) = ? OR age > ? AND age < ?`)
	requireSQL(t, definition, query.Postgres,
		`SELECT * FROM "users" WHERE "active" = $1 AND lower(email) = $2 OR age > $3 AND age < $4`)
	requireSQL(t, definition, query.MySQL,
		"SELECT * FROM `users` WHERE `active` = ? AND lower(email) = ? OR age > ? AND age < ?")
}

// TestWhereRawInGroupAndUpdate verifies raw predicates work in groups and mutations.
func TestWhereRawInGroupAndUpdate(t *testing.T) {
	t.Parallel()

	definition := query.Table("t").
		Update(map[string]any{"a": 1}).
		WhereGroup(query.WhereRaw("x ?? 'k'").OrWhereRaw("y = ?", 2))

	requireSQL(t, definition, query.Postgres, `UPDATE "t" SET "a" = $1 WHERE (x ? 'k' OR y = $2)`)
}

// TestWhereRawErrors verifies empty expressions and wrong counts fail.
func TestWhereRawErrors(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("t").WhereRaw(""))
	requireInvalid(t, query.Table("t").OrWhereRaw("a = ?"))
	requireInvalid(t, query.Table("t").WhereRaw("a = 1", 2))
}

// rawScopedUsers combines filters around a raw disjunction with two mandatory
// scopes. Arguments are distinct so compilation also detects reordered binds.
func rawScopedUsers() query.Query {
	return query.Table("users").
		Where("enabled", true).
		WhereRaw("lower(email) = ? OR lower(backup_email) = ?", "first", "second").
		Where("verified", false).
		Scope(query.Where("tenant_id", 7), query.WhereRaw("region = ? OR region = ?", "east", "west"))
}

// requireScopedStatement checks both SQL grouping and binding order, including
// assignment arguments that must precede filters in an UPDATE.
func requireScopedStatement(t *testing.T, definition query.Query, dialect query.Dialect, sql string, args ...any) {
	t.Helper()

	statement, err := definition.BuildFor(dialect)

	if err != nil {
		t.Fatal(err)
	}

	if statement.SQL() != sql {
		t.Fatalf("SQL = %s\nwant %s", statement.SQL(), sql)
	}

	if !reflect.DeepEqual(statement.Args(), args) {
		t.Fatalf("args = %#v, want %#v", statement.Args(), args)
	}
}

// TestRawScopeSelect groups the complete user chain on every dialect, not
// just raw predicates, so neither branch can escape either scope.
func TestRawScopeSelect(t *testing.T) {
	t.Parallel()

	definition := rawScopedUsers()
	const ansi = `SELECT * FROM "users" WHERE ("enabled" = ? AND lower(email) = ? OR lower(backup_email) = ? AND "verified" = ?) AND ("tenant_id" = ?) AND (region = ? OR region = ?)`

	requireScopedStatement(t, definition, query.ANSI, ansi, true, "first", "second", false, 7, "east", "west")
	requireScopedStatement(t, definition, query.SQLite, ansi, true, "first", "second", false, 7, "east", "west")
	requireScopedStatement(t, definition, query.Postgres,
		`SELECT * FROM "users" WHERE ("enabled" = $1 AND lower(email) = $2 OR lower(backup_email) = $3 AND "verified" = $4) AND ("tenant_id" = $5) AND (region = $6 OR region = $7)`,
		true, "first", "second", false, 7, "east", "west")
	requireScopedStatement(t, definition, query.MySQL,
		"SELECT * FROM `users` WHERE (`enabled` = ? AND lower(email) = ? OR lower(backup_email) = ? AND `verified` = ?) AND (`tenant_id` = ?) AND (region = ? OR region = ?)",
		true, "first", "second", false, 7, "east", "west")
}

// TestRawScopeUpdate preserves assignment-first binds and isolates both raw
// branches from the tenant and region requirements on every dialect.
func TestRawScopeUpdate(t *testing.T) {
	t.Parallel()

	definition := rawScopedUsers().Update({
		"name": "changed",
	})
	const ansi = `UPDATE "users" SET "name" = ? WHERE ("enabled" = ? AND lower(email) = ? OR lower(backup_email) = ? AND "verified" = ?) AND ("tenant_id" = ?) AND (region = ? OR region = ?)`

	requireScopedStatement(t, definition, query.ANSI, ansi, "changed", true, "first", "second", false, 7, "east", "west")
	requireScopedStatement(t, definition, query.SQLite, ansi, "changed", true, "first", "second", false, 7, "east", "west")
	requireScopedStatement(t, definition, query.Postgres,
		`UPDATE "users" SET "name" = $1 WHERE ("enabled" = $2 AND lower(email) = $3 OR lower(backup_email) = $4 AND "verified" = $5) AND ("tenant_id" = $6) AND (region = $7 OR region = $8)`,
		"changed", true, "first", "second", false, 7, "east", "west")
	requireScopedStatement(t, definition, query.MySQL,
		"UPDATE `users` SET `name` = ? WHERE (`enabled` = ? AND lower(email) = ? OR lower(backup_email) = ? AND `verified` = ?) AND (`tenant_id` = ?) AND (region = ? OR region = ?)",
		"changed", true, "first", "second", false, 7, "east", "west")
}

// TestRawScopeDelete ensures destructive statements use the same complete
// grouping as reads on all supported dialects.
func TestRawScopeDelete(t *testing.T) {
	t.Parallel()

	definition := rawScopedUsers().Delete()
	const ansi = `DELETE FROM "users" WHERE ("enabled" = ? AND lower(email) = ? OR lower(backup_email) = ? AND "verified" = ?) AND ("tenant_id" = ?) AND (region = ? OR region = ?)`

	requireScopedStatement(t, definition, query.ANSI, ansi, true, "first", "second", false, 7, "east", "west")
	requireScopedStatement(t, definition, query.SQLite, ansi, true, "first", "second", false, 7, "east", "west")
	requireScopedStatement(t, definition, query.Postgres,
		`DELETE FROM "users" WHERE ("enabled" = $1 AND lower(email) = $2 OR lower(backup_email) = $3 AND "verified" = $4) AND ("tenant_id" = $5) AND (region = $6 OR region = $7)`,
		true, "first", "second", false, 7, "east", "west")
	requireScopedStatement(t, definition, query.MySQL,
		"DELETE FROM `users` WHERE (`enabled` = ? AND lower(email) = ? OR lower(backup_email) = ? AND `verified` = ?) AND (`tenant_id` = ?) AND (region = ? OR region = ?)",
		true, "first", "second", false, 7, "east", "west")
}

// TestRawScopeSinglePredicateAndCount covers the minimal bypass and verifies
// Count retains grouping without changing a reusable unscoped definition.
func TestRawScopeSinglePredicateAndCount(t *testing.T) {
	t.Parallel()

	base := query.Table("users").WhereRaw("lower(email) = ? OR lower(backup_email) = ?", "a", "b")
	scoped := base.Scope(active())

	requireScopedStatement(t, scoped, query.ANSI,
		`SELECT * FROM "users" WHERE (lower(email) = ? OR lower(backup_email) = ?) AND ("active" = ?)`, "a", "b", true)
	requireScopedStatement(t, scoped.Count(), query.ANSI,
		`SELECT COUNT(*) FROM "users" WHERE (lower(email) = ? OR lower(backup_email) = ?) AND ("active" = ?)`, "a", "b", true)
	requireScopedStatement(t, scoped.Select("role").GroupBy("role").Count(), query.ANSI,
		"SELECT COUNT(*) FROM (\n"+
			`SELECT "role" FROM "users" WHERE (lower(email) = ? OR lower(backup_email) = ?) AND ("active" = ?) GROUP BY "role"`+
			"\n"+`) AS "count"`, "a", "b", true)
	requireScopedStatement(t, base.Scope(query.Condition{}), query.ANSI,
		`SELECT * FROM "users" WHERE lower(email) = ? OR lower(backup_email) = ?`, "a", "b")
	requireScopedStatement(t, base, query.ANSI,
		`SELECT * FROM "users" WHERE lower(email) = ? OR lower(backup_email) = ?`, "a", "b")
}

// TestRawScopeNestedGroup keeps raw disjunctions contained when a scoped
// subquery is reused inside EXISTS; compiling it must not mutate its filters.
func TestRawScopeNestedGroup(t *testing.T) {
	t.Parallel()

	sub := query.Table("users").
		WhereGroup(query.WhereRaw("email = ? OR backup_email = ?", "a", "b")).
		Scope(active())

	requireScopedStatement(t, query.Table("posts").WhereExists(sub), query.Postgres,
		`SELECT * FROM "posts" WHERE EXISTS (SELECT * FROM "users" WHERE ((email = $1 OR backup_email = $2)) AND ("active" = $3))`, "a", "b", true)
	requireScopedStatement(t, sub, query.ANSI,
		`SELECT * FROM "users" WHERE ((email = ? OR backup_email = ?)) AND ("active" = ?)`, "a", "b", true)
}

// active is a scope restricting rows to active ones.
func active() query.Condition {
	return query.Where("active", true)
}

// TestScopeDoesNotLeakOrIntoSelect verifies user OR predicates are wrapped.
func TestScopeDoesNotLeakOrIntoSelect(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("a", 1).
		OrWhere("b", 2).
		Scope(active())

	requireSQL(t, definition, query.ANSI, `SELECT * FROM "users" WHERE ("a" = ? OR "b" = ?) AND ("active" = ?)`)
}

// TestScopeDoesNotLeakOrIntoUpdate verifies UPDATE wraps user OR predicates.
func TestScopeDoesNotLeakOrIntoUpdate(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("a", 1).
		OrWhere("b", 2).
		Scope(active()).
		Update(map[string]any{"x": 1})

	requireSQL(t, definition, query.ANSI, `UPDATE "users" SET "x" = ? WHERE ("a" = ? OR "b" = ?) AND ("active" = ?)`)
}

// TestScopeDoesNotLeakOrIntoDelete verifies DELETE wraps user OR predicates.
func TestScopeDoesNotLeakOrIntoDelete(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("a", 1).
		OrWhere("b", 2).
		Scope(active()).
		Delete()

	requireSQL(t, definition, query.ANSI, `DELETE FROM "users" WHERE ("a" = ? OR "b" = ?) AND ("active" = ?)`)
}

// TestScopeDoesNotLeakOrIntoCount verifies plain Count keeps the scope once.
func TestScopeDoesNotLeakOrIntoCount(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("a", 1).
		OrWhere("b", 2).
		Scope(active()).Count()

	requireSQL(t, definition, query.ANSI, `SELECT COUNT(*) FROM "users" WHERE ("a" = ? OR "b" = ?) AND ("active" = ?)`)
}

// TestScopeAppliesOnceToDerivedCount verifies a wrapped Count does not repeat the scope.
func TestScopeAppliesOnceToDerivedCount(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Select("role").
		Where("a", 1).
		OrWhere("b", 2).
		Scope(active()).
		GroupBy("role").Count()

	requireSQL(t, definition, query.ANSI, "SELECT COUNT(*) FROM (\n"+
		`SELECT "role" FROM "users" WHERE ("a" = ? OR "b" = ?) AND ("active" = ?) GROUP BY "role"`+
		"\n"+`) AS "count"`)
}

// TestSeekDoesNotLeakOr verifies Seek wraps user OR predicates.
func TestSeekDoesNotLeakOr(t *testing.T) {
	t.Parallel()

	definition := query.Table("posts").
		Where("a", 1).
		OrWhere("b", 2).
		OrderBy("id").Seek([]any{5}, false)

	requireSQL(t, definition, query.ANSI,
		`SELECT * FROM "posts" WHERE ("a" = ? OR "b" = ?) AND ("id" > ?) ORDER BY "id" ASC`)
}

// TestScopeSurvivesLaterOrWhere verifies OrWhere after Scope stays inside the user group.
func TestScopeSurvivesLaterOrWhere(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("a", 1).
		Scope(active()).
		OrWhere("b", 2)

	requireSQL(t, definition, query.ANSI, `SELECT * FROM "users" WHERE ("a" = ? OR "b" = ?) AND ("active" = ?)`)
}

// TestScopeGroupsPlainPredicates verifies even AND-only user predicates are
// grouped, so scope isolation does not depend on inspecting predicate syntax.
func TestScopeGroupsPlainPredicates(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").Where("a", 1).Scope(active())

	requireSQL(t, definition, query.ANSI, `SELECT * FROM "users" WHERE ("a" = ?) AND ("active" = ?)`)
}

// TestScopeAppliesMultipleScopesAsGroups verifies each scope is its own group.
func TestScopeAppliesMultipleScopesAsGroups(t *testing.T) {
	t.Parallel()

	tenant := query.Where("tenant", 3).OrWhere("shared", true)
	definition := query.Table("users").Scope(active(), tenant)

	requireSQL(t, definition, query.ANSI, `SELECT * FROM "users" WHERE ("active" = ?) AND ("tenant" = ? OR "shared" = ?)`)
}

// TestScopeIgnoresEmptyScopes verifies an empty protected declaration is a no-op.
func TestScopeIgnoresEmptyScopes(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("a", 1).
		OrWhere("b", 2).
		Scope(query.Condition{})

	requireSQL(t, definition, query.ANSI, `SELECT * FROM "users" WHERE "a" = ? OR "b" = ?`)
}

// TestScopePropagatesError verifies a scope's error fails the build.
func TestScopePropagatesError(t *testing.T) {
	t.Parallel()

	broken := query.Where("", 1)

	requireInvalid(t, query.Table("users").Scope(broken))
}

// TestScopeRejectedOnInsert verifies INSERT cannot carry scopes.
func TestScopeRejectedOnInsert(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("users").Scope(active()).Insert({
		"a": 1,
	}))
}

// TestScopeSatisfiesUnfilteredGuard verifies a scope counts as a filter.
func TestScopeSatisfiesUnfilteredGuard(t *testing.T) {
	t.Parallel()

	requireSQL(t, query.Table("users").Scope(active()).Delete(), query.ANSI, `DELETE FROM "users" WHERE ("active" = ?)`)
}

// TestScopeKeepsBuilderImmutable verifies Scope does not modify its receiver.
func TestScopeKeepsBuilderImmutable(t *testing.T) {
	t.Parallel()

	base := query.Table("users").Where("a", 1)

	_ = base.Scope(active())

	requireSQL(t, base, query.ANSI, `SELECT * FROM "users" WHERE "a" = ?`)
}

// members returns a correlated membership subquery.
func members() query.Query {
	return query.Table("members").
		WhereColumn("members.group_id", "posts.group_id").
		Where("members.user_id", 7)
}

// TestWhereExistsCompilesSubquery verifies the EXISTS variants.
func TestWhereExistsCompilesSubquery(t *testing.T) {
	t.Parallel()

	const inner = `SELECT * FROM "members" WHERE "members"."group_id" = "posts"."group_id" AND "members"."user_id" = ?`
	base := query.Table("posts").Where("public", true)

	requireSQL(t, base.WhereExists(members()), query.ANSI, `SELECT * FROM "posts" WHERE "public" = ? AND EXISTS (`+inner+`)`)
	requireSQL(t, base.WhereNotExists(members()), query.ANSI, `SELECT * FROM "posts" WHERE "public" = ? AND NOT EXISTS (`+inner+`)`)
	requireSQL(t, base.OrWhereExists(members()), query.ANSI, `SELECT * FROM "posts" WHERE "public" = ? OR EXISTS (`+inner+`)`)
	requireSQL(t, base.OrWhereNotExists(members()), query.ANSI, `SELECT * FROM "posts" WHERE "public" = ? OR NOT EXISTS (`+inner+`)`)
}

// TestWhereExistsNumbersPostgresPlaceholders verifies $n continues across the subquery.
func TestWhereExistsNumbersPostgresPlaceholders(t *testing.T) {
	t.Parallel()

	definition := query.Table("posts").
		Where("a", 1).
		WhereExists(members()).
		Where("b", 2)

	statement, err := definition.BuildFor(query.Postgres)

	if err != nil {
		t.Fatal(err)
	}

	want := `SELECT * FROM "posts" WHERE "a" = $1 AND EXISTS (SELECT * FROM "members" WHERE ` +
		`"members"."group_id" = "posts"."group_id" AND "members"."user_id" = $2) AND "b" = $3`

	if statement.SQL() != want {
		t.Fatalf("got %s\nwant %s", statement.SQL(), want)
	}

	if !reflect.DeepEqual(statement.Args(), []any{1, 7, 2}) {
		t.Fatalf("args = %v", statement.Args())
	}
}

// TestWhereExistsPropagatesSubqueryError verifies a broken subquery fails the build.
func TestWhereExistsPropagatesSubqueryError(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("posts").WhereExists(query.Table("members").Where("", 1)))
}

// TestWhereExistsRejectsNonSelect verifies the subquery must be a SELECT.
func TestWhereExistsRejectsNonSelect(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("posts").WhereExists(query.Table("members").Where("a", 1).Delete()))
}

// TestWhereExistsAppliesSubqueryScopes verifies scopes inside the subquery compile.
func TestWhereExistsAppliesSubqueryScopes(t *testing.T) {
	t.Parallel()

	sub := query.Table("members").
		Where("a", 1).
		OrWhere("b", 2).
		Scope(active())

	requireSQL(t, query.Table("posts").WhereExists(sub), query.ANSI,
		`SELECT * FROM "posts" WHERE EXISTS (SELECT * FROM "members" WHERE ("a" = ? OR "b" = ?) AND ("active" = ?))`)
}

// ExampleQuery_Scope applies a protected scope, leaving the whole user
// disjunction inside its own AND boundary.
func ExampleQuery_Scope() {
	statement, err := query.Table("users").
		Where("role", "admin").
		OrWhere("role", "owner").
		Scope(query.Where("active", true)).BuildFor(query.Postgres)

	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(statement.SQL())
	fmt.Println(statement.Args())
	// Output:
	// SELECT * FROM "users" WHERE ("role" = $1 OR "role" = $2) AND ("active" = $3)
	// [admin owner true]
}
