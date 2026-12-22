package query_test

import (
	"errors"
	"reflect"
	"testing"

	"arkoren.dev/foundation/query"
)

// BenchmarkQueryShortStatic measures construction plus dialect compilation.
func BenchmarkQueryShortStatic(benchmark *testing.B) {
	benchmark.ReportAllocs()

	for benchmark.Loop() {
		_, err := query.Table("users").
			Select("id", "name").
			Where("active", true).
			Limit(20).BuildFor(query.Postgres)

		if err != nil {
			benchmark.Fatal(err)
		}
	}
}

// BenchmarkQueryLongConditional measures append-heavy chains with branches.
func BenchmarkQueryLongConditional(benchmark *testing.B) {
	benchmark.ReportAllocs()

	for benchmark.Loop() {
		statement := query.Table("users").Select("id", "name", "email", "created_at")

		for index := range 20 {
			if index%2 == 0 {
				statement = statement.Where("score", ">", index)
			}
		}

		_, err := statement.OrderBy("created_at").OrderBy("id").Limit(50).BuildFor(query.Postgres)

		if err != nil {
			benchmark.Fatal(err)
		}
	}
}

// BenchmarkQueryFork measures extending an already-built base.
func BenchmarkQueryFork(benchmark *testing.B) {
	base := query.Table("users").Where("tenant_id", 7).WhereNull("deleted_at")

	benchmark.ReportAllocs()

	for benchmark.Loop() {
		_, err := base.Select("id", "name").Where("active", true).BuildFor(query.Postgres)

		if err != nil {
			benchmark.Fatal(err)
		}
	}
}

// BenchmarkQueryGroups measures nested condition construction.
func BenchmarkQueryGroups(benchmark *testing.B) {
	benchmark.ReportAllocs()

	for benchmark.Loop() {
		_, err := query.Table("users").
			WhereGroup(query.Where("role", "admin").OrWhere("role", "editor")).
			Where("active", true).BuildFor(query.Postgres)

		if err != nil {
			benchmark.Fatal(err)
		}
	}
}

// BenchmarkQuerySubqueries measures published EXISTS compilation and binding.
func BenchmarkQuerySubqueries(benchmark *testing.B) {
	benchmark.ReportAllocs()

	for benchmark.Loop() {
		members := query.Table("members").WhereColumn("members.user_id", "users.id").Where("tenant_id", 7)

		_, err := query.Table("users").WhereExists(members).Where("active", true).BuildFor(query.Postgres)

		if err != nil {
			benchmark.Fatal(err)
		}
	}
}

// TestTableSelectsEveryColumnByDefault checks the default SELECT.
func TestTableSelectsEveryColumnByDefault(t *testing.T) {
	t.Parallel()

	requireSQL(t, query.Table("users"), query.ANSI, `SELECT * FROM "users"`)
}

// TestQueryKeepsInheritedError checks later valid settings cannot repair it.
func TestQueryKeepsInheritedError(t *testing.T) {
	t.Parallel()

	base := query.Table("invalid table")
	_, before := base.Build()
	_, after := base.From("users").Build()

	if !errors.Is(after, query.ErrInvalidQuery) || before.Error() != after.Error() {
		t.Fatalf("inherited error changed: %v -> %v", before, after)
	}
}

// TestQueryVariantsAreIndependent checks branches cannot change their base.
func TestQueryVariantsAreIndependent(t *testing.T) {
	t.Parallel()

	base := query.Table("users").Where("active", true)
	admins := base.Where("role", "admin")
	editors := base.OrWhere("role", "editor")

	requireScopedStatement(t, base, query.ANSI, `SELECT * FROM "users" WHERE "active" = ?`, true)
	requireScopedStatement(t, admins, query.ANSI,
		`SELECT * FROM "users" WHERE "active" = ? AND "role" = ?`, true, "admin")
	requireScopedStatement(t, editors, query.ANSI,
		`SELECT * FROM "users" WHERE "active" = ? OR "role" = ?`, true, "editor")
}

// TestQueryArgumentsKeepCallerOwnership checks publication copies containers,
// not arbitrary SQL argument values that drivers may interpret by identity.
func TestQueryArgumentsKeepCallerOwnership(t *testing.T) {
	t.Parallel()

	value := []byte("first")
	users := query.Table("users").Where("payload", value)

	value[0] = 'F'

	statement, err := users.Build()

	if err != nil {
		t.Fatal(err)
	}

	if string(statement.Args()[0].([]byte)) != "First" {
		t.Fatal("publication recursively copied a caller-owned SQL argument")
	}
}

// TestFromRawNamedSourceBindsBeforeOuterArguments checks the existing named binder
// handles repetition, casts, quoting, and comments before outer positional values.
func TestFromRawNamedSourceBindsBeforeOuterArguments(t *testing.T) {
	t.Parallel()

	args := map[string]any{"tenant": 7}
	users := query.FromRaw(query.RawNamed(
		"SELECT ':ignored' AS label, id::text FROM users WHERE tenant = :tenant OR tenant = :tenant /* :ignored */", args)).
		As("members").
		Where("id", 9).
		OrderBy("id")

	args["tenant"] = 99

	requireScopedStatement(t, users, query.Postgres,
		"SELECT * FROM (\nSELECT ':ignored' AS label, id::text FROM users WHERE tenant = $1 OR tenant = $2 /* :ignored */\n) AS \"members\" WHERE \"id\" = $3 ORDER BY \"id\" ASC", 7, 7, 9)

	statement, err := users.Count().BuildFor(query.Postgres)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(statement.Args(), []any{7, 7, 9}) {
		t.Fatalf("count arguments = %v", statement.Args())
	}

	statement, err = users.Seek([]any{10}, false).BuildFor(query.Postgres)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(statement.Args(), []any{7, 7, 9, 10}) {
		t.Fatalf("seek arguments = %v", statement.Args())
	}
}

// TestFromRawNamedSourceDialectGoldens checks source and outer placeholders share
// one dialect compiler, with the same binding order under every supported dialect.
func TestFromRawNamedSourceDialectGoldens(t *testing.T) {
	t.Parallel()

	users := query.FromRaw(query.RawNamed("SELECT id FROM users WHERE tenant = :tenant",
		map[string]any{"tenant": 7})).
		As("members").
		Where("id", ">", 10)

	requireScopedStatement(t, users, query.ANSI,
		"SELECT * FROM (\nSELECT id FROM users WHERE tenant = ?\n) AS \"members\" WHERE \"id\" > ?", 7, 10)
	requireScopedStatement(t, users, query.SQLite,
		"SELECT * FROM (\nSELECT id FROM users WHERE tenant = ?\n) AS \"members\" WHERE \"id\" > ?", 7, 10)
	requireScopedStatement(t, users, query.Postgres,
		"SELECT * FROM (\nSELECT id FROM users WHERE tenant = $1\n) AS \"members\" WHERE \"id\" > $2", 7, 10)
	requireScopedStatement(t, users, query.MySQL,
		"SELECT * FROM (\nSELECT id FROM users WHERE tenant = ?\n) AS `members` WHERE `id` > ?", 7, 10)
}

// TestFromRawDefaultAlias verifies the default alias and binding order.
func TestFromRawDefaultAlias(t *testing.T) {
	t.Parallel()

	definition := query.FromRaw(query.Raw("SELECT id, n FROM x WHERE k = ?", "a")).
		Select("id").
		Where("n", ">", 3)

	requireSQL(t, definition, query.ANSI,
		"SELECT \"id\" FROM (\nSELECT id, n FROM x WHERE k = ?\n) AS \"t\" WHERE \"n\" > ?")
	requireSQL(t, definition, query.SQLite,
		"SELECT \"id\" FROM (\nSELECT id, n FROM x WHERE k = ?\n) AS \"t\" WHERE \"n\" > ?")
	requireSQL(t, definition, query.Postgres,
		"SELECT \"id\" FROM (\nSELECT id, n FROM x WHERE k = $1\n) AS \"t\" WHERE \"n\" > $2")
	requireSQL(t, definition, query.MySQL,
		"SELECT `id` FROM (\nSELECT id, n FROM x WHERE k = ?\n) AS `t` WHERE `n` > ?")

	statement, err := definition.Build()

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(statement.Args(), []any{"a", 3}) {
		t.Fatalf("unexpected args: %#v", statement.Args())
	}
}

// TestFromRawAs verifies a custom alias on every dialect.
func TestFromRawAs(t *testing.T) {
	t.Parallel()

	definition := query.FromRaw(query.Raw("SELECT 1 AS a")).As("one")

	requireSQL(t, definition, query.ANSI, "SELECT * FROM (\nSELECT 1 AS a\n) AS \"one\"")
	requireSQL(t, definition, query.SQLite, "SELECT * FROM (\nSELECT 1 AS a\n) AS \"one\"")
	requireSQL(t, definition, query.Postgres, "SELECT * FROM (\nSELECT 1 AS a\n) AS \"one\"")
	requireSQL(t, definition, query.MySQL, "SELECT * FROM (\nSELECT 1 AS a\n) AS `one`")
}

// TestFromRawPlaceholderMismatch verifies the placeholder count is checked.
func TestFromRawPlaceholderMismatch(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.FromRaw(query.Raw("SELECT ?")))
}

// TestFromRawEmpty verifies a blank source fails.
func TestFromRawEmpty(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.FromRaw(query.Raw(" ")))
}

// TestFromRawRejectsMutations verifies a raw source cannot be mutated.
func TestFromRawRejectsMutations(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.FromRaw(query.Raw("SELECT 1")).Insert({
		"a": 1,
	}))
	requireInvalid(t, query.FromRaw(query.Raw("SELECT 1")).Update({
		"a": 1,
	}).Unfiltered())
	requireInvalid(t, query.FromRaw(query.Raw("SELECT 1")).Delete().Unfiltered())
	requireInvalid(t, query.FromRaw(query.Raw("SELECT 1")).Increment("a", 1).Unfiltered())
}

// TestAsRequiresSource verifies As fails on a table definition and on a bad alias.
func TestAsRequiresSource(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("users").As("u"))
	requireInvalid(t, query.FromRaw(query.Raw("SELECT 1")).As("a.b"))
	requireInvalid(t, query.FromRaw(query.Raw("SELECT 1")).As("bad alias"))
}

// TestFromReplacesRawSource verifies From returns to a plain table.
func TestFromReplacesRawSource(t *testing.T) {
	t.Parallel()

	requireSQL(t, query.FromRaw(query.Raw("SELECT 1")).As("x").From("users"), query.ANSI,
		`SELECT * FROM "users"`)
}
