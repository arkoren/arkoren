package query_test

import (
	"reflect"
	"testing"

	"arkoren.dev/foundation/query"
)

// TestReturningInsert verifies RETURNING on INSERT.
func TestReturningInsert(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").Insert({
		"a": 1,
	}).Returning("id", "a")

	requireSQL(t, definition, query.Postgres, `INSERT INTO "users" ("a") VALUES ($1) RETURNING "id", "a"`)
	requireSQL(t, definition, query.SQLite, `INSERT INTO "users" ("a") VALUES (?) RETURNING "id", "a"`)
	requireUnsupported(t, definition, query.MySQL)
	requireUnsupported(t, definition, query.ANSI)
}

// TestReturningUpdate verifies RETURNING on UPDATE.
func TestReturningUpdate(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("id", 1).
		Update(map[string]any{"a": 1}).
		Returning("*")

	requireSQL(t, definition, query.Postgres, `UPDATE "users" SET "a" = $1 WHERE "id" = $2 RETURNING *`)
	requireSQL(t, definition, query.SQLite, `UPDATE "users" SET "a" = ? WHERE "id" = ? RETURNING *`)
	requireUnsupported(t, definition, query.MySQL)
	requireUnsupported(t, definition, query.ANSI)
}

// TestReturningDelete verifies RETURNING on DELETE.
func TestReturningDelete(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("id", 1).
		Delete().
		Returning("id")

	requireSQL(t, definition, query.Postgres, `DELETE FROM "users" WHERE "id" = $1 RETURNING "id"`)
	requireSQL(t, definition, query.SQLite, `DELETE FROM "users" WHERE "id" = ? RETURNING "id"`)
	requireUnsupported(t, definition, query.MySQL)
	requireUnsupported(t, definition, query.ANSI)
}

// TestReturningErrors verifies empty, invalid, and select usage fail.
func TestReturningErrors(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("t").
		Delete().
		Unfiltered().
		Returning())
	requireInvalid(t, query.Table("t").
		Delete().
		Unfiltered().
		Returning("a b"))
	requireInvalid(t, query.Table("t").Returning("id"))
}

// TestIncrementDecrement verifies expression updates on every dialect.
func TestIncrementDecrement(t *testing.T) {
	t.Parallel()

	definition := query.Table("posts").
		Where("id", 7).
		Increment("views", 1).
		Decrement("stock", 2)

	requireSQL(t, definition, query.ANSI,
		`UPDATE "posts" SET "views" = "views" + ?, "stock" = "stock" - ? WHERE "id" = ?`)
	requireSQL(t, definition, query.SQLite,
		`UPDATE "posts" SET "views" = "views" + ?, "stock" = "stock" - ? WHERE "id" = ?`)
	requireSQL(t, definition, query.Postgres,
		`UPDATE "posts" SET "views" = "views" + $1, "stock" = "stock" - $2 WHERE "id" = $3`)
	requireSQL(t, definition, query.MySQL,
		"UPDATE `posts` SET `views` = `views` + ?, `stock` = `stock` - ? WHERE `id` = ?")

	statement, err := definition.Build()

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(statement.Args(), []any{1, 2, 7}) {
		t.Fatalf("unexpected args: %#v", statement.Args())
	}
}

// TestUpdateComposesWithExpressions verifies map values precede expressions
// regardless of call order.
func TestUpdateComposesWithExpressions(t *testing.T) {
	t.Parallel()

	definition := query.Table("posts").
		Where("id", 7).
		Increment("views", 1).
		SetRaw("seen_at", "COALESCE(seen_at, ?)", "now").
		Update(map[string]any{"title": "x", "slug": "y"})

	requireSQL(t, definition, query.ANSI, `UPDATE "posts" SET "slug" = ?, "title" = ?, `+
		`"views" = "views" + ?, "seen_at" = COALESCE(seen_at, ?) WHERE "id" = ?`)
	requireSQL(t, definition, query.SQLite, `UPDATE "posts" SET "slug" = ?, "title" = ?, `+
		`"views" = "views" + ?, "seen_at" = COALESCE(seen_at, ?) WHERE "id" = ?`)
	requireSQL(t, definition, query.Postgres, `UPDATE "posts" SET "slug" = $1, "title" = $2, `+
		`"views" = "views" + $3, "seen_at" = COALESCE(seen_at, $4) WHERE "id" = $5`)
	requireSQL(t, definition, query.MySQL, "UPDATE `posts` SET `slug` = ?, `title` = ?, "+
		"`views` = `views` + ?, `seen_at` = COALESCE(seen_at, ?) WHERE `id` = ?")
}

// TestSetRawOnly verifies SetRaw alone is a valid update.
func TestSetRawOnly(t *testing.T) {
	t.Parallel()

	requireSQL(t, query.Table("t").Where("id", 1).SetRaw("a", "NOW()"), query.MySQL,
		"UPDATE `t` SET `a` = NOW() WHERE `id` = ?")
}

// TestExpressionErrors verifies invalid expression updates fail.
func TestExpressionErrors(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("t").Unfiltered().Increment("a", nil))
	requireInvalid(t, query.Table("t").Unfiltered().Increment("a b", 1))
	requireInvalid(t, query.Table("t").Unfiltered().SetRaw("a", " "))
	requireInvalid(t, query.Table("t").Unfiltered().SetRaw("a", "?"))
	requireInvalid(t, query.Table("t").
		Unfiltered().
		Increment("a", 1).
		Decrement("a", 1))
	requireInvalid(t, query.Table("t").
		Unfiltered().
		Increment("a", 1).
		Update(map[string]any{"a": 2}))
	requireInvalid(t, query.Table("t").Increment("a", 1))
	requireInvalid(t, query.Table("t").
		Increment("a", 1).
		Where("id", 1).
		Insert(map[string]any{"a": 1}))
}
