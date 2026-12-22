package query_test

import (
	"fmt"
	"sync"
	"testing"

	"arkoren.dev/foundation/query"
)

// extenders lists every Query method that appends to a list. Each takes a
// distinct column so forks of one base differ in what they add.
func extenders() map[string]func(query.Query, int) query.Query {
	return map[string]func(query.Query, int) query.Query{
		"Where": func(definition query.Query, n int) query.Query {
			return definition.Where(fmt.Sprintf("w%d", n), n)
		},
		"WhereRaw": func(definition query.Query, n int) query.Query {
			return definition.WhereRaw("raw = ?", n)
		},
		"WhereGroup": func(definition query.Query, n int) query.Query {
			return definition.WhereGroup(query.Where(fmt.Sprintf("g%d", n), n))
		},
		"WhereExists": func(definition query.Query, n int) query.Query {
			return definition.WhereExists(query.Table("other").Where("k", n))
		},
		"When": func(definition query.Query, n int) query.Query {
			return definition.When(true, query.Where(fmt.Sprintf("n%d", n), n))
		},
		"Scope": func(definition query.Query, n int) query.Query {
			return definition.Scope(query.Where(fmt.Sprintf("s%d", n), n))
		},
		"Seek": func(definition query.Query, n int) query.Query {
			return definition.Seek([]any{n}, false)
		},
		"AddSelect": func(definition query.Query, n int) query.Query {
			return definition.AddSelect(fmt.Sprintf("c%d", n))
		},
		"SelectRaw": func(definition query.Query, n int) query.Query {
			return definition.SelectRaw(fmt.Sprintf("COUNT(%d)", n))
		},
		"Join": func(definition query.Query, n int) query.Query {
			return definition.Join(fmt.Sprintf("j%d", n), "j.id", "=", "t.id")
		},
		"GroupBy": func(definition query.Query, n int) query.Query {
			return definition.GroupBy(fmt.Sprintf("g%d", n))
		},
		"Having": func(definition query.Query, n int) query.Query {
			return definition.Having("total", ">", n)
		},
		"HavingRaw": func(definition query.Query, n int) query.Query {
			return definition.HavingRaw("SUM(x) > ?", n)
		},
		"OrderBy": func(definition query.Query, n int) query.Query {
			return definition.OrderBy(fmt.Sprintf("o%d", n))
		},
		"Limit": func(definition query.Query, n int) query.Query {
			return definition.Limit(n)
		},
	}
}

// compiled returns the SQL and arguments of definition, or its error, as one
// comparable string.
func compiled(definition query.Query) string {
	statement, err := definition.BuildFor(query.Postgres)

	if err != nil {
		return err.Error()
	}

	return fmt.Sprint(statement.SQL(), statement.Args())
}

// TestForksOfOneBaseNeverShareMemory extends one base two ways with every pair
// of appending methods, from bases whose lists have spare capacity, and checks
// neither fork changes the other or the base. A list appended without clipping
// would let the second fork overwrite the first.
func TestForksOfOneBaseNeverShareMemory(t *testing.T) {
	t.Parallel()

	methods := extenders()

	for size := range 9 {
		base := query.Table("t").OrderBy("id")

		for index := range size {
			for name, extend := range methods {
				if name == "Limit" || name == "Seek" {
					continue
				}

				base = extend(base, index)
			}
		}

		want := compiled(base)

		if _, err := base.BuildFor(query.Postgres); err != nil {
			t.Fatalf("size %d: base is invalid, which would hide aliasing: %v", size, err)
		}

		for firstName, first := range methods {
			for secondName, second := range methods {
				left := first(base, 100)
				leftSQL := compiled(left)
				right := second(base, 200)

				if got := compiled(left); got != leftSQL {
					t.Fatalf("size %d: %s then %s changed the first fork:\n got %s\nwant %s", size, firstName, secondName, got, leftSQL)
				}

				if got := compiled(base); got != want {
					t.Fatalf("size %d: %s then %s changed the base:\n got %s\nwant %s", size, firstName, secondName, got, want)
				}

				if got, again := compiled(right), compiled(second(base, 200)); got != again {
					t.Fatalf("size %d: %s fork differs from a fresh one:\n got %s\nwant %s", size, secondName, got, again)
				}
			}
		}
	}
}

// TestForksAfterLimitAndSelectStayIndependent checks the setters that replace
// rather than append, including the pointer fields, on shared bases.
func TestForksAfterLimitAndSelectStayIndependent(t *testing.T) {
	t.Parallel()

	base := query.Table("users").Select("id", "name").Limit(5).Offset(1)
	narrow := base.Select("id").Limit(1)
	wide := base.AddSelect("email").Offset(9)

	requireScopedStatement(t, base, query.Postgres, `SELECT "id", "name" FROM "users" LIMIT 5 OFFSET 1`)
	requireScopedStatement(t, narrow, query.Postgres, `SELECT "id" FROM "users" LIMIT 1 OFFSET 1`)
	requireScopedStatement(t, wide, query.Postgres, `SELECT "id", "name", "email" FROM "users" LIMIT 5 OFFSET 9`)

	if got := *base.Inspect().Limit; got != 5 {
		t.Fatalf("base limit = %d, want 5", got)
	}
}

// TestComputedAssignmentsForkIndependently extends one UPDATE with computed
// assignments in two directions, from bases with spare capacity.
func TestComputedAssignmentsForkIndependently(t *testing.T) {
	t.Parallel()

	for size := range 9 {
		base := query.Table("t").Where("id", 1).Update({
			"a": 1,
		})

		for index := range size {
			base = base.Increment(fmt.Sprintf("c%d", index), 1)
		}

		want := compiled(base)
		left := base.Increment("left", 1)
		leftSQL := compiled(left)
		right := base.Decrement("right", 2).SetRaw("raw", "NOW()")

		if got := compiled(left); got != leftSQL {
			t.Fatalf("size %d: a sibling fork changed the first fork:\n got %s\nwant %s", size, got, leftSQL)
		}

		if got := compiled(base); got != want {
			t.Fatalf("size %d: forks changed the base:\n got %s\nwant %s", size, got, want)
		}

		if _, err := right.BuildFor(query.Postgres); err != nil {
			t.Fatal(err)
		}
	}
}

// TestConditionForksStayIndependent extends one condition in two directions,
// from conditions with spare capacity, and checks each fork as a query group.
func TestConditionForksStayIndependent(t *testing.T) {
	t.Parallel()

	for size := range 9 {
		shared := query.Where("a", 0)

		for index := range size {
			shared = shared.OrWhere("b", index)
		}

		left := shared.Where("left", 1)
		leftSQL := compiled(query.Table("users").WhereGroup(left))
		sharedSQL := compiled(query.Table("users").WhereGroup(shared))
		right := shared.OrWhere("right", 2)

		if got := compiled(query.Table("users").WhereGroup(left)); got != leftSQL {
			t.Fatalf("size %d: a sibling fork changed the first fork:\n got %s\nwant %s", size, got, leftSQL)
		}

		if got := compiled(query.Table("users").WhereGroup(shared)); got != sharedSQL {
			t.Fatalf("size %d: forks changed the condition:\n got %s\nwant %s", size, got, sharedSQL)
		}

		if _, err := query.Table("users").WhereGroup(right).BuildFor(query.Postgres); err != nil {
			t.Fatal(err)
		}
	}
}

// TestQueryUsesOneBaseConcurrently builds variants of one base from many
// goroutines. Run with -race: any write into shared memory is reported.
func TestQueryUsesOneBaseConcurrently(t *testing.T) {
	t.Parallel()

	base := query.Table("users").Where("tenant_id", 7).Select("id")
	group := query.Where("a", 1).OrWhere("b", 2)

	var wait sync.WaitGroup

	for worker := range 16 {
		wait.Go(func() {
			for round := range 50 {
				variant := base.
					Where("worker", worker).
					WhereGroup(group.Where("round", round)).
					When(round%2 == 0, group).
					Scope(group).
					OrderBy("id").
					Limit(round)

				if _, err := variant.BuildFor(query.Postgres); err != nil {
					t.Error(err)

					return
				}

				if _, err := base.Count().BuildFor(query.MySQL); err != nil {
					t.Error(err)

					return
				}
			}
		})
	}

	wait.Wait()
	requireScopedStatement(t, base, query.ANSI, `SELECT "id" FROM "users" WHERE "tenant_id" = ?`, 7)
}
