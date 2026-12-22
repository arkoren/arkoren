package query_test

import (
	"errors"
	"testing"

	"arkoren.dev/foundation/query"
)

// TestUpsertRejectsDuplicateAssignments verifies duplicate update names are
// invalid across dialects and stay invalid after a later completion.
func TestUpsertRejectsDuplicateAssignments(t *testing.T) {
	t.Parallel()

	invalid := query.Table("users").
		Insert(map[string]any{"name": "Ada"}).
		OnConflict("name").DoUpdate("name", "name")
	overridden := invalid.OnConflict("name").DoNothing()

	for _, dialect := range []query.Dialect{query.Postgres, query.SQLite, query.MySQL} {
		_, err := invalid.BuildFor(dialect)

		if !errors.Is(err, query.ErrInvalidQuery) {
			t.Fatalf("BuildFor(%s) = %v, want ErrInvalidQuery", dialect, err)
		}

		_, err = overridden.BuildFor(dialect)

		if !errors.Is(err, query.ErrInvalidQuery) {
			t.Fatalf("overridden BuildFor(%s) = %v, want ErrInvalidQuery", dialect, err)
		}
	}
}

// TestOnConflictDoUpdate verifies upsert on every dialect.
func TestOnConflictDoUpdate(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Insert(map[string]any{"email": "a", "name": "n"}).
		OnConflict("email").DoUpdate("name")

	requireSQL(t, definition, query.Postgres, `INSERT INTO "users" ("email", "name") VALUES ($1, $2) `+
		`ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name"`)
	requireSQL(t, definition, query.SQLite, `INSERT INTO "users" ("email", "name") VALUES (?, ?) `+
		`ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name"`)
	requireSQL(t, definition, query.MySQL, "INSERT INTO `users` (`email`, `name`) VALUES (?, ?) "+
		"ON DUPLICATE KEY UPDATE `name` = VALUES(`name`)")
	requireUnsupported(t, definition, query.ANSI)
}

// TestOnConflictMultipleColumns verifies multi-column targets and updates.
func TestOnConflictMultipleColumns(t *testing.T) {
	t.Parallel()

	definition := query.Table("t").OnConflict("a", "b").DoUpdate("c", "d").Insert({
		"a": 1,
	})

	requireSQL(t, definition, query.Postgres, `INSERT INTO "t" ("a") VALUES ($1) `+
		`ON CONFLICT ("a", "b") DO UPDATE SET "c" = EXCLUDED."c", "d" = EXCLUDED."d"`)
	requireSQL(t, definition, query.MySQL, "INSERT INTO `t` (`a`) VALUES (?) "+
		"ON DUPLICATE KEY UPDATE `c` = VALUES(`c`), `d` = VALUES(`d`)")
}

// TestOnConflictDoNothing verifies DoNothing on every dialect.
func TestOnConflictDoNothing(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").Insert({
		"a": 1,
	}).OnConflict("a").DoNothing()

	requireSQL(t, definition, query.Postgres,
		`INSERT INTO "users" ("a") VALUES ($1) ON CONFLICT ("a") DO NOTHING`)
	requireSQL(t, definition, query.SQLite,
		`INSERT INTO "users" ("a") VALUES (?) ON CONFLICT ("a") DO NOTHING`)
	requireSQL(t, definition, query.MySQL, "INSERT IGNORE INTO `users` (`a`) VALUES (?)")
	requireUnsupported(t, definition, query.ANSI)
}

// TestOnConflictDoNothingWithoutTarget verifies the target is optional for DoNothing.
func TestOnConflictDoNothingWithoutTarget(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").Insert({
		"a": 1,
	}).OnConflict().DoNothing()

	requireSQL(t, definition, query.Postgres, `INSERT INTO "users" ("a") VALUES ($1) ON CONFLICT DO NOTHING`)
	requireSQL(t, definition, query.SQLite, `INSERT INTO "users" ("a") VALUES (?) ON CONFLICT DO NOTHING`)
}

// TestOnConflictWithReturning verifies upsert composes with RETURNING.
func TestOnConflictWithReturning(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Insert(map[string]any{"a": 1}).
		OnConflict("a").DoUpdate("a").
		Returning("id")

	requireSQL(t, definition, query.Postgres, `INSERT INTO "users" ("a") VALUES ($1) `+
		`ON CONFLICT ("a") DO UPDATE SET "a" = EXCLUDED."a" RETURNING "id"`)
}

// TestOnConflictErrors verifies invalid upserts fail.
func TestOnConflictErrors(t *testing.T) {
	t.Parallel()

	insert := query.Table("t").Insert({
		"a": 1,
	})

	requireInvalid(t, insert.OnConflict("a").DoUpdate())
	requireInvalid(t, insert.OnConflict("a b").DoNothing())
	requireInvalid(t, insert.OnConflict("a").DoUpdate("b c"))
	requireInvalid(t, query.Table("t").
		Where("a", 1).
		Delete().
		OnConflict("a").DoNothing())

	_, err := insert.OnConflict().DoUpdate("a").BuildFor(query.Postgres)

	if !errors.Is(err, query.ErrInvalidQuery) {
		t.Fatalf("got %v, want ErrInvalidQuery", err)
	}

	_, err = insert.OnConflict().DoUpdate("a").BuildFor(query.SQLite)

	if !errors.Is(err, query.ErrInvalidQuery) {
		t.Fatalf("got %v, want ErrInvalidQuery", err)
	}

	if _, err = insert.OnConflict().DoUpdate("a").BuildFor(query.MySQL); err != nil {
		t.Fatal(err)
	}
}

// TestOnConflictLeavesReceiver verifies the insert definition is not changed.
func TestOnConflictLeavesReceiver(t *testing.T) {
	t.Parallel()

	insert := query.Table("t").Insert({
		"a": 1,
	})

	_ = insert.OnConflict("a").DoNothing()

	requireSQL(t, insert, query.Postgres, `INSERT INTO "t" ("a") VALUES ($1)`)
}
