package query_test

import (
	"fmt"
	"reflect"
	"testing"

	"arkoren.dev/foundation/query"
)

// ExampleCondition builds a reusable condition once and applies it as a group.
func ExampleCondition() {
	visible := query.Where("published", true).OrWhere("author_id", 7)

	statement, err := query.Table("posts").
		Where("tenant_id", 3).
		WhereGroup(visible).
		BuildFor(query.Postgres)

	if err != nil {
		panic(err)
	}

	fmt.Println(statement.SQL())
	// Output:
	// SELECT * FROM "posts" WHERE "tenant_id" = $1 AND ("published" = $2 OR "author_id" = $3)
}

// TestWhenAddsItsOwnGroup verifies an OR inside When cannot widen the query.
func TestWhenAddsItsOwnGroup(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		Where("tenant", 7).
		When(true, query.Where("name", "ada").OrWhere("email", "ada@example.test"))

	requireScopedStatement(t, definition, query.ANSI,
		`SELECT * FROM "users" WHERE "tenant" = ? AND ("name" = ? OR "email" = ?)`, 7, "ada", "ada@example.test")
}

// TestWhenFalseRecordsNothing verifies a disabled When ignores its condition
// completely, even an empty one or one carrying an error.
func TestWhenFalseRecordsNothing(t *testing.T) {
	t.Parallel()

	definition := query.Table("users").
		When(false, query.Condition{}).
		When(false, query.Where("", 1)).
		Where("tenant", 7)

	requireScopedStatement(t, definition, query.ANSI, `SELECT * FROM "users" WHERE "tenant" = ?`, 7)
}

// TestEmptyConditionIsAKeptError verifies every group form and an enabled When
// reject an empty condition with the empty-group error, and keep it.
func TestEmptyConditionIsAKeptError(t *testing.T) {
	t.Parallel()

	base := query.Table("users")
	empty := query.Condition{}
	queries := []query.Query{
		base.WhereGroup(empty),
		base.OrWhereGroup(empty),
		base.WhereNotGroup(empty),
		base.OrWhereNotGroup(empty),
		base.When(true, empty),
		query.Table("users").When(true, empty).Where("id", 1),
	}
	_, want := base.WhereGroup(empty).Build()

	for _, definition := range queries {
		_, err := definition.Build()

		if err == nil || err.Error() != want.Error() {
			t.Fatalf("Build error = %v, want %v", err, want)
		}
	}
}

// TestConditionErrorMatchesQueryError verifies a bad column fails the same way
// whether it was given to a Condition or directly to a Query, and stays first.
func TestConditionErrorMatchesQueryError(t *testing.T) {
	t.Parallel()

	_, direct := query.Table("users").Where("bad column", 1).Build()
	_, viaCondition := query.Table("users").WhereGroup(query.Where("bad column", 1).Where("", 2)).Build()
	_, viaWhen := query.Table("users").When(true, query.WhereNull("bad column")).Build()
	_, viaScope := query.Table("users").Scope(query.WhereNull("bad column")).Build()

	for name, err := range map[string]error{"group": viaCondition, "when": viaWhen, "scope": viaScope} {
		if err == nil || err.Error() != direct.Error() {
			t.Fatalf("%s error = %v, want %v", name, err, direct)
		}
	}
}

// TestNestedConditionsKeepStructure verifies groups, negated groups, and When
// compose inside conditions.
func TestNestedConditionsKeepStructure(t *testing.T) {
	t.Parallel()

	inner := query.Where("a", 1).OrWhere("b", 2)
	condition := query.WhereNotGroup(inner).
		OrWhereGroup(query.WhereNull("c")).
		When(true, query.Where("d", 4).OrWhere("e", 5)).
		When(false, query.Where("never", 0))

	requireScopedStatement(t, query.Table("users").WhereGroup(condition), query.ANSI,
		`SELECT * FROM "users" WHERE (NOT ("a" = ? OR "b" = ?) OR ("c" IS NULL) AND ("d" = ? OR "e" = ?))`, 1, 2, 4, 5)
}

// TestConditionStartersMatchMethods verifies the package functions equal the
// methods of the same name on an empty Condition.
func TestConditionStartersMatchMethods(t *testing.T) {
	t.Parallel()

	members := query.Table("members").WhereColumn("members.group_id", "posts.group_id")
	starters := []query.Condition{
		query.Where("a", ">", 1),
		query.WhereNull("a"),
		query.WhereNotNull("a"),
		query.WhereIn("a", 1, 2),
		query.WhereNotIn("a", "x"),
		query.WhereBetween("a", 1, 2),
		query.WhereNotBetween("a", 1, 2),
		query.WhereColumn("a", "<", "b"),
		query.WhereRaw("a = ?", 1),
		query.WhereExists(members),
		query.WhereNotExists(members),
		query.WhereGroup(query.Where("a", 1)),
		query.WhereNotGroup(query.Where("a", 1)),
	}
	methods := []query.Condition{
		query.Condition{}.Where("a", ">", 1),
		query.Condition{}.WhereNull("a"),
		query.Condition{}.WhereNotNull("a"),
		query.Condition{}.WhereIn("a", 1, 2),
		query.Condition{}.WhereNotIn("a", "x"),
		query.Condition{}.WhereBetween("a", 1, 2),
		query.Condition{}.WhereNotBetween("a", 1, 2),
		query.Condition{}.WhereColumn("a", "<", "b"),
		query.Condition{}.WhereRaw("a = ?", 1),
		query.Condition{}.WhereExists(members),
		query.Condition{}.WhereNotExists(members),
		query.Condition{}.WhereGroup(query.Where("a", 1)),
		query.Condition{}.WhereNotGroup(query.Where("a", 1)),
	}

	for index, starter := range starters {
		got := compiled(query.Table("posts").WhereGroup(starter))
		want := compiled(query.Table("posts").WhereGroup(methods[index]))

		if got != want {
			t.Fatalf("starter %d = %s, want %s", index, got, want)
		}
	}
}

// TestConditionMethodsMatchQueryMethods verifies a Condition filters exactly as
// the Query methods do, by comparing a group of each against the plain chain.
func TestConditionMethodsMatchQueryMethods(t *testing.T) {
	t.Parallel()

	chained := query.Table("t").
		Where("a", 1).
		OrWhere("b", "<", 2).
		WhereNull("c").
		OrWhereNotNull("d").
		WhereIn("e", 1, 2).
		OrWhereNotIn("f", 3).
		WhereBetween("g", 1, 5).
		OrWhereNotBetween("h", 1, 5).
		WhereColumn("i", "j").
		OrWhereRaw("k = ?", 9)
	condition := query.Where("a", 1).
		OrWhere("b", "<", 2).
		WhereNull("c").
		OrWhereNotNull("d").
		WhereIn("e", 1, 2).
		OrWhereNotIn("f", 3).
		WhereBetween("g", 1, 5).
		OrWhereNotBetween("h", 1, 5).
		WhereColumn("i", "j").
		OrWhereRaw("k = ?", 9)

	requireSQL(t, chained, query.ANSI, `SELECT * FROM "t" WHERE "a" = ? OR "b" < ? AND "c" IS NULL OR "d" IS NOT NULL AND "e" IN (?, ?) OR "f" NOT IN (?) AND "g" BETWEEN ? AND ? OR "h" NOT BETWEEN ? AND ? AND "i" = "j" OR k = ?`)
	requireSQL(t, query.Table("t").WhereGroup(condition), query.ANSI, `SELECT * FROM "t" WHERE ("a" = ? OR "b" < ? AND "c" IS NULL OR "d" IS NOT NULL AND "e" IN (?, ?) OR "f" NOT IN (?) AND "g" BETWEEN ? AND ? OR "h" NOT BETWEEN ? AND ? AND "i" = "j" OR k = ?)`)
}

// TestWhereInKeepsTypedSlices verifies typed slices expand into the variadic
// parameter on the package function and on both receivers.
func TestWhereInKeepsTypedSlices(t *testing.T) {
	t.Parallel()

	type userID int

	ids := []userID{1, 2, 3}
	names := []string{"ada", "grace"}

	requireScopedStatement(t, query.Table("users").WhereIn("id", ids...), query.ANSI,
		`SELECT * FROM "users" WHERE "id" IN (?, ?, ?)`, userID(1), userID(2), userID(3))
	requireScopedStatement(t, query.Table("users").WhereGroup(query.WhereIn("name", names...).OrWhereNotIn("id", ids...)), query.ANSI,
		`SELECT * FROM "users" WHERE ("name" IN (?, ?) OR "id" NOT IN (?, ?, ?))`, "ada", "grace", userID(1), userID(2), userID(3))
	requireScopedStatement(t, query.Table("users").WhereIn[int]("id"), query.ANSI, `SELECT * FROM "users" WHERE 0 = 1`)
}

// TestConditionHasNoStatementMethods verifies a Condition can only filter: it
// cannot compile or change the shape of a statement.
func TestConditionHasNoStatementMethods(t *testing.T) {
	t.Parallel()

	if _, ok := any(query.Condition{}).(query.Statementer); ok {
		t.Fatal("Condition implements Statementer")
	}

	condition := reflect.TypeFor[query.Condition]()

	for _, name := range []string{
		"Build", "BuildFor", "Inspect", "IsSelect", "Count", "Seek", "Statements", "Scope",
		"From", "As", "Select", "AddSelect", "SelectRaw", "Distinct", "Join", "LeftJoin",
		"GroupBy", "Having", "OrderBy", "Limit", "Offset", "Insert", "InsertRows", "Update",
		"Delete", "Increment", "SetRaw", "Returning", "Unfiltered", "OnConflict", "ForUpdate",
	} {
		if _, ok := condition.MethodByName(name); ok {
			t.Fatalf("Condition exposes %s", name)
		}
	}
}

// TestQueryAndRawStatementListThemselvesAsStatements verifies the migration
// step shape: one statement, compiling like the definition itself.
func TestQueryAndRawStatementListThemselvesAsStatements(t *testing.T) {
	t.Parallel()

	steps := []interface{ Statements() []query.Statementer }{
		query.Table("users").Where("id", 7).Delete(),
		query.Raw("CREATE INDEX users_email ON users (email)"),
	}
	definitions := []query.Statementer{
		query.Table("users").Where("id", 7).Delete(),
		query.Raw("CREATE INDEX users_email ON users (email)"),
	}

	for index, step := range steps {
		statements := step.Statements()

		if len(statements) != 1 {
			t.Fatalf("step %d lists %d statements, want 1", index, len(statements))
		}

		got, err := statements[0].BuildFor(query.Postgres)

		if err != nil {
			t.Fatal(err)
		}

		want, err := definitions[index].BuildFor(query.Postgres)

		if err != nil {
			t.Fatal(err)
		}

		if got.SQL() != want.SQL() || !reflect.DeepEqual(got.Args(), want.Args()) {
			t.Fatalf("step %d compiles to %q %v, want %q %v", index, got.SQL(), got.Args(), want.SQL(), want.Args())
		}
	}
}

// TestConflictCompletionsAreIndependent verifies one Conflict finished twice
// yields two queries and leaves the insert it came from unchanged.
func TestConflictCompletionsAreIndependent(t *testing.T) {
	t.Parallel()

	insert := query.Table("users").Insert({
		"email": "ada@example.test",
		"name":  "Ada",
	})
	conflict := insert.OnConflict("email")
	update := conflict.DoUpdate("name")
	skip := conflict.DoNothing()

	requireScopedStatement(t, insert, query.Postgres,
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2)`, "ada@example.test", "Ada")
	requireScopedStatement(t, update, query.Postgres,
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name"`,
		"ada@example.test", "Ada")
	requireScopedStatement(t, skip, query.Postgres,
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2) ON CONFLICT ("email") DO NOTHING`, "ada@example.test", "Ada")
}

// TestQueryCopiesCallerContainers verifies slices and maps given to a query are
// copied, so later edits by the caller cannot change it. Argument objects are
// not copied, as documented.
func TestQueryCopiesCallerContainers(t *testing.T) {
	t.Parallel()

	columns := []string{"id"}
	ids := []int{1, 2}
	row := map[string]any{
		"email": "ada@example.test",
		"name":  "Ada",
	}
	raw := []any{3}
	users := query.Table("users").
		Select(columns...).
		WhereIn("id", ids...).
		WhereRaw("tenant = ?", raw...).
		Scope(query.WhereIn("id", ids...))
	insert := query.Table("users").Insert(row).OnConflict("email").DoUpdate("name")

	columns[0] = "password"
	ids[0] = 9
	row["name"] = "Changed"
	raw[0] = 99

	requireScopedStatement(t, users, query.ANSI,
		`SELECT "id" FROM "users" WHERE ("id" IN (?, ?) AND tenant = ?) AND ("id" IN (?, ?))`, 1, 2, 3, 1, 2)
	requireScopedStatement(t, insert, query.Postgres,
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name"`,
		"ada@example.test", "Ada")
}
