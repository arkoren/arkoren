package query_test

import (
	"reflect"
	"testing"

	"arkoren.dev/foundation/query"
)

// TestPostgresCountDropsIncompatibleRowLock verifies Count can discard a lock
// PostgreSQL rejects on the original DISTINCT definition, retaining bindings.
func TestPostgresCountDropsIncompatibleRowLock(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Select("id").
		Distinct().
		Where("active", true).
		ForShare()

	requireUnsupported(t, definition, query.Postgres)

	statement, err := definition.Count().BuildFor(query.Postgres)

	if err != nil {
		t.Fatal(err)
	}

	want := "SELECT COUNT(*) FROM (\nSELECT DISTINCT \"id\" FROM \"users\" " +
		"WHERE \"active\" = $1\n) AS \"count\""

	if statement.SQL() != want {
		t.Fatalf("SQL = %q, want %q", statement.SQL(), want)
	}

	if !reflect.DeepEqual(statement.Args(), []any{true}) {
		t.Fatalf("Args = %#v, want [true]", statement.Args())
	}
}

// TestCountPlain verifies a plain query swaps its columns for COUNT(*).
func TestCountPlain(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Select("id", "name").
		Where("active", true).
		OrderBy("name").
		Limit(10).
		Offset(5).
		ForUpdate().Count()

	requireSQL(t, definition, query.ANSI, `SELECT COUNT(*) FROM "users" WHERE "active" = ?`)
	requireSQL(t, definition, query.SQLite, `SELECT COUNT(*) FROM "users" WHERE "active" = ?`)
	requireSQL(t, definition, query.Postgres, `SELECT COUNT(*) FROM "users" WHERE "active" = $1`)
	requireSQL(t, definition, query.MySQL, "SELECT COUNT(*) FROM `users` WHERE `active` = ?")
}

// TestCountGrouped verifies a grouped query is wrapped.
func TestCountGrouped(t *testing.T) {
	t.Parallel()

	definition := query.Table("orders").
		Select("user_id").
		Where("paid", true).
		GroupBy("user_id").
		HavingRaw("SUM(total) > ?", 100).
		OrderBy("user_id").
		Limit(3).Count()

	requireSQL(t, definition, query.ANSI, "SELECT COUNT(*) FROM (\n"+
		`SELECT "user_id" FROM "orders" WHERE "paid" = ? GROUP BY "user_id" HAVING SUM(total) > ?`+
		"\n"+`) AS "count"`)
	requireSQL(t, definition, query.SQLite, "SELECT COUNT(*) FROM (\n"+
		`SELECT "user_id" FROM "orders" WHERE "paid" = ? GROUP BY "user_id" HAVING SUM(total) > ?`+
		"\n"+`) AS "count"`)
	requireSQL(t, definition, query.Postgres, "SELECT COUNT(*) FROM (\n"+
		`SELECT "user_id" FROM "orders" WHERE "paid" = $1 GROUP BY "user_id" HAVING SUM(total) > $2`+
		"\n"+`) AS "count"`)
	requireSQL(t, definition, query.MySQL, "SELECT COUNT(*) FROM (\n"+
		"SELECT `user_id` FROM `orders` WHERE `paid` = ? GROUP BY `user_id` HAVING SUM(total) > ?"+
		"\n"+") AS `count`")
}

// TestCountDistinct verifies a distinct query is wrapped.
func TestCountDistinct(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Select("role").
		Distinct().
		OrderBy("role").Count()

	requireSQL(t, definition, query.ANSI, "SELECT COUNT(*) FROM (\n"+
		`SELECT DISTINCT "role" FROM "users"`+"\n"+`) AS "count"`)
	requireSQL(t, definition, query.SQLite, "SELECT COUNT(*) FROM (\n"+
		`SELECT DISTINCT "role" FROM "users"`+"\n"+`) AS "count"`)
	requireSQL(t, definition, query.Postgres, "SELECT COUNT(*) FROM (\n"+
		`SELECT DISTINCT "role" FROM "users"`+"\n"+`) AS "count"`)
	requireSQL(t, definition, query.MySQL, "SELECT COUNT(*) FROM (\n"+
		"SELECT DISTINCT `role` FROM `users`"+"\n"+") AS `count`")
}

// TestCountRawSource verifies a raw-sourced query is wrapped and its
// placeholders stay numbered across the nesting.
func TestCountRawSource(t *testing.T) {
	t.Parallel()

	definition := query.FromRaw(query.Raw("SELECT id FROM events WHERE kind = ?", "click")).
		As("e").
		Where("id", ">", 10).Count()

	requireSQL(t, definition, query.Postgres, "SELECT COUNT(*) FROM (\n"+
		`SELECT * FROM (`+"\n"+`SELECT id FROM events WHERE kind = $1`+"\n"+`) AS "e" WHERE "id" > $2`+
		"\n"+`) AS "count"`)

	statement, err := definition.BuildFor(query.MySQL)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(statement.Args(), []any{"click", 10}) {
		t.Fatalf("unexpected args: %#v", statement.Args())
	}
}

// TestCountRejectsMutation verifies only selects can be counted.
func TestCountRejectsMutation(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("t").Delete().Where("a", 1).Count())
}

// TestCountLeavesReceiver verifies Count does not change the original.
func TestCountLeavesReceiver(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").OrderBy("id").Limit(5)

	_ = definition.Count()

	requireSQL(t, definition, query.Postgres, `SELECT * FROM "users" ORDER BY "id" ASC LIMIT 5`)
}

// TestSeekForward verifies the expanded keyset filter for mixed directions.
func TestSeekForward(t *testing.T) {
	t.Parallel()

	definition := query.Table("posts").
		Where("published", true).
		OrderBy("score").
		OrderByDesc("created_at").
		OrderBy("id").Seek([]any{1, 2, 3}, false)

	const ansi = `SELECT * FROM "posts" WHERE ("published" = ?) AND ("score" > ? OR ("score" = ? AND ` +
		`"created_at" < ?) OR ("score" = ? AND "created_at" = ? AND "id" > ?)) ` +
		`ORDER BY "score" ASC, "created_at" DESC, "id" ASC`

	requireSQL(t, definition, query.ANSI, ansi)
	requireSQL(t, definition, query.SQLite, ansi)
	requireSQL(t, definition, query.Postgres, `SELECT * FROM "posts" WHERE ("published" = $1) AND `+
		`("score" > $2 OR ("score" = $3 AND "created_at" < $4) OR ("score" = $5 AND `+
		`"created_at" = $6 AND "id" > $7)) ORDER BY "score" ASC, "created_at" DESC, "id" ASC`)
	requireSQL(t, definition, query.MySQL, "SELECT * FROM `posts` WHERE (`published` = ?) AND "+
		"(`score` > ? OR (`score` = ? AND `created_at` < ?) OR (`score` = ? AND "+
		"`created_at` = ? AND `id` > ?)) ORDER BY `score` ASC, `created_at` DESC, `id` ASC")

	statement, err := definition.BuildFor(query.MySQL)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(statement.Args(), []any{true, 1, 1, 2, 1, 2, 3}) {
		t.Fatalf("unexpected args: %#v", statement.Args())
	}
}

// TestSeekBackward verifies backward flips comparisons and directions.
func TestSeekBackward(t *testing.T) {
	t.Parallel()

	definition := query.Table("posts").OrderByDesc("created_at").OrderBy("id").Seek([]any{"x", 9}, true)

	requireSQL(t, definition, query.ANSI, `SELECT * FROM "posts" WHERE ("created_at" > ? OR `+
		`("created_at" = ? AND "id" < ?)) ORDER BY "created_at" ASC, "id" DESC`)
	requireSQL(t, definition, query.SQLite, `SELECT * FROM "posts" WHERE ("created_at" > ? OR `+
		`("created_at" = ? AND "id" < ?)) ORDER BY "created_at" ASC, "id" DESC`)
	requireSQL(t, definition, query.Postgres, `SELECT * FROM "posts" WHERE ("created_at" > $1 OR `+
		`("created_at" = $2 AND "id" < $3)) ORDER BY "created_at" ASC, "id" DESC`)
	requireSQL(t, definition, query.MySQL, "SELECT * FROM `posts` WHERE (`created_at` > ? OR "+
		"(`created_at` = ? AND `id` < ?)) ORDER BY `created_at` ASC, `id` DESC")
}

// TestSeekSingleOrder verifies one ordering yields one comparison.
func TestSeekSingleOrder(t *testing.T) {
	t.Parallel()

	requireSQL(t, query.Table("t").OrderBy("id").Seek([]any{5}, false), query.Postgres,
		`SELECT * FROM "t" WHERE ("id" > $1) ORDER BY "id" ASC`)
}

// TestSeekErrors verifies invalid seeks fail.
func TestSeekErrors(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("t").Seek([]any{1}, false))
	requireInvalid(t, query.Table("t").OrderBy("a").Seek([]any{1, 2}, false))
	requireInvalid(t, query.Table("t").OrderBy("a").Seek(nil, false))
	requireInvalid(t, query.Table("t").OrderBy("a").Seek([]any{nil}, false))
	requireInvalid(t, query.Table("t").OrderBy("a").Seek([]any{(*int)(nil)}, true))
	requireInvalid(t, query.Table("t").
		OrderBy("a").
		Delete().
		Where("a", 1).Seek([]any{1}, false))
}

// TestSeekLeavesReceiver verifies Seek does not reverse the original orders.
func TestSeekLeavesReceiver(t *testing.T) {
	t.Parallel()

	definition := query.Table("t").OrderBy("id")

	_ = definition.Seek([]any{1}, true)

	requireSQL(t, definition, query.ANSI, `SELECT * FROM "t" ORDER BY "id" ASC`)
}
