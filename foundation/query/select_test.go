package query_test

import (
	"errors"
	"fmt"
	"testing"

	"arkoren.dev/foundation/query"
)

// TestZeroPagingRemainsExplicit verifies zero limit/offset survive publication
// and inspection without selecting the omitted/unbounded behavior.
func TestZeroPagingRemainsExplicit(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").Limit(0).Offset(0)

	spec := definition.Inspect()

	if spec.Limit == nil || spec.Offset == nil {
		t.Fatal("explicit zero paging disappeared from Inspect")
	}

	if *spec.Limit != 0 || *spec.Offset != 0 {
		t.Fatalf("paging = %d, %d, want explicit zeros", *spec.Limit, *spec.Offset)
	}

	statement, err := definition.BuildFor(query.SQLite)

	if err != nil {
		t.Fatal(err)
	}

	if want := `SELECT * FROM "users" LIMIT 0 OFFSET 0`; statement.SQL() != want {
		t.Fatalf("SQL = %q, want %q", statement.SQL(), want)
	}
}

// TestNegativePagingErrorsStaySticky verifies replacing invalid pagination
// does not repair the original declaration error, through a later Limit or Offset.
func TestNegativePagingErrorsStaySticky(t *testing.T) {
	t.Parallel()

	queries := []query.Query{
		query.Table("users").Limit(-1).Limit(20),
		query.Table("users").Offset(-1).Offset(0),
	}

	for _, definition := range queries {
		_, err := definition.BuildFor(query.Postgres)

		if !errors.Is(err, query.ErrInvalidQuery) {
			t.Fatalf("BuildFor = %v, want ErrInvalidQuery", err)
		}
	}
}

// ExampleQuery_HavingRaw selects an aggregate before filtering its single
// group, rather than retaining the incompatible default wildcard selection.
func ExampleQuery_HavingRaw() {
	statement, err := query.Table("users").SelectRaw("COUNT(*) AS total").HavingRaw("COUNT(*) > ?", 5).BuildFor(query.Postgres)

	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(statement.SQL(), statement.Args())
	// Output:
	// SELECT COUNT(*) AS total FROM "users" HAVING COUNT(*) > $1 [5]
}

// ExampleQuery_OrHaving filters a compatible grouped selection and appends
// the second group filter with OR while retaining binding order.
func ExampleQuery_OrHaving() {
	statement, err := query.Table("users").
		Select("role").
		GroupBy("role").
		Having("role", "admin").
		OrHaving("role", "owner").BuildFor(query.Postgres)

	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(statement.SQL(), statement.Args())
	// Output:
	// SELECT "role" FROM "users" GROUP BY "role" HAVING "role" = $1 OR "role" = $2 [admin owner]
}

// TestForUpdate verifies FOR UPDATE placement and dialect support.
func TestForUpdate(t *testing.T) {
	t.Parallel()

	definition := query.Table("jobs").
		Where("state", "new").
		OrderBy("id").
		Limit(1).
		ForUpdate()

	requireSQL(t, definition, query.Postgres,
		`SELECT * FROM "jobs" WHERE "state" = $1 ORDER BY "id" ASC LIMIT 1 FOR UPDATE`)
	requireSQL(t, definition, query.MySQL,
		"SELECT * FROM `jobs` WHERE `state` = ? ORDER BY `id` ASC LIMIT 1 FOR UPDATE")
	requireUnsupported(t, definition, query.SQLite)
	requireUnsupported(t, definition, query.ANSI)
}

// TestForShare verifies FOR SHARE.
func TestForShare(t *testing.T) {
	t.Parallel()

	definition := query.Table("jobs").ForShare()

	requireSQL(t, definition, query.Postgres, `SELECT * FROM "jobs" FOR SHARE`)
	requireSQL(t, definition, query.MySQL, "SELECT * FROM `jobs` FOR SHARE")
	requireUnsupported(t, definition, query.SQLite)
	requireUnsupported(t, definition, query.ANSI)
}

// TestSkipLocked verifies SKIP LOCKED.
func TestSkipLocked(t *testing.T) {
	t.Parallel()

	definition := query.Table("jobs").ForUpdate().SkipLocked()

	requireSQL(t, definition, query.Postgres, `SELECT * FROM "jobs" FOR UPDATE SKIP LOCKED`)
	requireSQL(t, definition, query.MySQL, "SELECT * FROM `jobs` FOR UPDATE SKIP LOCKED")
	requireUnsupported(t, definition, query.SQLite)
	requireUnsupported(t, definition, query.ANSI)
}

// TestNoWait verifies NOWAIT.
func TestNoWait(t *testing.T) {
	t.Parallel()

	definition := query.Table("jobs").ForShare().NoWait()

	requireSQL(t, definition, query.Postgres, `SELECT * FROM "jobs" FOR SHARE NOWAIT`)
	requireSQL(t, definition, query.MySQL, "SELECT * FROM `jobs` FOR SHARE NOWAIT")
	requireUnsupported(t, definition, query.SQLite)
	requireUnsupported(t, definition, query.ANSI)
}

// TestLockErrors verifies misuse of lock options fails.
func TestLockErrors(t *testing.T) {
	t.Parallel()

	requireInvalid(t, query.Table("t").SkipLocked())
	requireInvalid(t, query.Table("t").NoWait())
	requireInvalid(t, query.Table("t").
		ForUpdate().
		SkipLocked().
		NoWait())
	requireInvalid(t, query.Table("t").
		Where("a", 1).
		ForUpdate().
		Delete())
	requireInvalid(t, query.Table("t").
		ForShare().
		Update(map[string]any{"a": 1}).
		Unfiltered())
}
