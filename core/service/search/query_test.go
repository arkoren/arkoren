package search_test

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"arkoren.dev/core/service/search"
)

// TestQueryWhereAcceptsOperatorConstants exercises every public comparison
// constant at the declaration boundary; membership keeps its separate methods.
func TestQueryWhereAcceptsOperatorConstants(t *testing.T) {
	t.Parallel()

	for _, operator := range []search.Operator{
		search.OpEqual, search.OpNotEqual, search.OpLess,
		search.OpLessOrEqual, search.OpGreater, search.OpGreaterOrEqual,
	} {
		query := search.NewQuery(testIndex, "").Where("price", operator, 10)

		if err := query.Err(); err != nil {
			t.Fatalf("Where with %q: %v", operator, err)
		}
	}
}

// TestZeroQueryReportsInvalidDefinition checks zero queries expose both the
// query classification and their missing index definition before execution.
func TestZeroQueryReportsInvalidDefinition(t *testing.T) {
	t.Parallel()

	var query search.Query[doc]

	err := query.Err()

	if !errors.Is(err, search.ErrInvalidQuery) || !errors.Is(err, search.ErrInvalidName) {
		t.Fatalf("zero query Err = %v, want invalid query and index", err)
	}
}

// ExampleQuery_Err distinguishes invalid zero definitions from empty text,
// which is a valid query when constructed against a valid index.
func ExampleQuery_Err() {
	var zero search.Query[exampleProduct]
	fmt.Println(errors.Is(zero.Err(), search.ErrInvalidQuery))
	fmt.Println(search.NewQuery(exampleProducts, "").Err() == nil)
	// Output:
	// true
	// true
}

// TestTypedMembershipNormalizesNamedScalars preserves generic argument
// inference and named-type normalization through root and predicate methods.
func TestTypedMembershipNormalizesNamedScalars(t *testing.T) {
	t.Parallel()

	type category string
	type price int16
	type available bool
	query := search.NewQuery(testIndex, "").
		WhereIn("group", category("shoes"), category("boots")).
		WhereNotIn("price", price(10), price(20)).
		WhereGroup(search.WhereIn("on", available(true)).WhereNotIn("group", category("socks")))

	if err := query.Err(); err != nil {
		t.Fatal(err)
	}

	where := query.Inspect().Where

	if !slices.Equal(where[0].Values, []any{"shoes", "boots"}) ||
		!slices.Equal(where[1].Values, []any{float64(10), float64(20)}) {
		t.Fatalf("typed lists were not normalized: %+v", where)
	}

	if where[2].Group[0].Values[0] != true || where[2].Group[1].Values[0] != "socks" {
		t.Fatalf("typed predicates were not normalized: %+v", where[2])
	}
}

// TestPublishedIndexHasNoDeclarationSettings guards the publication boundary:
// an Index is configured only by its NewIndex literal, never afterwards.
func TestPublishedIndexHasNoDeclarationSettings(t *testing.T) {
	t.Parallel()

	index := reflect.TypeFor[search.Index[doc]]()

	for _, name := range []string{"Searchable", "Filterable", "Sortable", "Derive"} {
		if _, found := index.MethodByName(name); found {
			t.Fatalf("published Index exposes %s", name)
		}
	}
}

// testIndex is a valid index for query tests.
var testIndex = search.NewIndex("docs", docID, {
	Searchable: {
		"title",
	},
	Filterable: {
		"group",
		"price",
		"created_at",
		"on",
	},
	Sortable: {
		"price",
		"title",
	},
})

// TestQueryBuildsSpec checks text, predicates, and ordering survive query publication.
func TestQueryBuildsSpec(t *testing.T) {
	t.Parallel()

	query := search.NewQuery(testIndex, "red").Where("group", "shoes").OrWhere("price", "<=", 100).WhereIn("group", "a", "b").WhereNotIn("price", 1, 2).OrderBy("price").OrderByDesc("title")

	if err := query.Err(); err != nil {
		t.Fatalf("Err() = %v", err)
	}

	got := query.Inspect()
	want := search.Spec{
		Text: []search.Term{term("red", "prefix")},
		Where: []search.ConditionSpec{
			{
				Field:    "group",
				Operator: search.OpEqual,
				Value:    "shoes",
			},
			{
				Or:       true,
				Field:    "price",
				Operator: search.OpLessOrEqual,
				Value:    float64(100),
			},
			{
				Field:    "group",
				Operator: search.OpIn,
				Values:   []any{"a", "b"},
			},
			{
				Field:    "price",
				Operator: search.OpNotIn,
				Values:   []any{float64(1), float64(2)},
			},
		},
		Orders: []search.Order{{
			Field: "price",
		}, {
			Field: "title",
			Desc:  true,
		}},
	}

	if !specEqual(got, want) {
		t.Fatalf("Inspect() = %+v, want %+v", got, want)
	}
}

// specEqual compares normalized query snapshots while treating nil and empty
// containers as equivalent. It checks nested conditions as well as root state.
func specEqual(actual, expected search.Spec) bool {
	return slices.Equal(actual.Text, expected.Text) && slices.Equal(actual.Orders, expected.Orders) &&
		conditionsEqual(actual.Where, expected.Where)
}

// conditionsEqual compares filter trees recursively, including membership
// operands. Fixtures contain normalized comparable scalars, not arbitrary any.
func conditionsEqual(actual, expected []search.ConditionSpec) bool {
	return slices.EqualFunc(actual, expected, func(x, y search.ConditionSpec) bool {
		return x.Or == y.Or && x.Field == y.Field && x.Operator == y.Operator && x.Value == y.Value &&
			slices.Equal(x.Values, y.Values) && conditionsEqual(x.Group, y.Group)
	})
}

// TestQueryWhereGroup checks grouped predicates preserve their nested boolean structure.
func TestQueryWhereGroup(t *testing.T) {
	t.Parallel()

	query := search.NewQuery(testIndex, "").Where("group", "shoes").WhereGroup(search.Where("on", true).OrWhere("price", ">", 3))

	if err := query.Err(); err != nil {
		t.Fatalf("Err() = %v", err)
	}

	where := query.Inspect().Where

	if len(where) != 2 || len(where[1].Group) != 2 || where[1].Field != "" || !where[1].Group[1].Or {
		t.Fatalf("where = %+v, want a flat condition then a group of two", where)
	}
}

// TestQueryInspectReturnsACopy verifies callers cannot mutate published query containers.
func TestQueryInspectReturnsACopy(t *testing.T) {
	t.Parallel()

	query := search.NewQuery(testIndex, "x").WhereIn("group", "a", "b").OrderBy("price")

	spec := query.Inspect()
	spec.Where[0].Values[0] = "changed"
	spec.Orders[0].Desc = true
	spec.Text[0].Value = "changed"

	again := query.Inspect()

	if again.Where[0].Values[0] != "a" || again.Orders[0].Desc || again.Text[0].Value != "x" {
		t.Fatalf("mutating Inspect() changed the query: %+v", again)
	}
}

// TestQueryNormalizesValues checks string filter values retain their contents.
func TestQueryNormalizesValues(t *testing.T) {
	t.Parallel()

	wantNormalizedValue(t, "text", "text")
}

// wantNormalizedValue checks a filter operand's published representation.
// It returns after declaration failure so inspection cannot mask the cause.
func wantNormalizedValue(t *testing.T, value, want any) {
	t.Helper()

	query := search.NewQuery(testIndex, "").Where("group", value)

	if err := query.Err(); err != nil {
		t.Errorf("Where(%v) failed: %v", value, err)

		return
	}

	if got := query.Inspect().Where[0].Value; got != want {
		t.Errorf("Where(%v) value = %#v, want %#v", value, got, want)
	}
}

// TestQueryNormalizesBoolean checks boolean operands retain their primitive type.
func TestQueryNormalizesBoolean(t *testing.T) {
	t.Parallel()

	wantNormalizedValue(t, true, true)
}

// TestQueryNormalizesInt8 checks small signed integers publish as float64.
func TestQueryNormalizesInt8(t *testing.T) {
	t.Parallel()

	wantNormalizedValue(t, int8(3), float64(3))
}

// TestQueryNormalizesUint16 checks unsigned integers publish as float64.
func TestQueryNormalizesUint16(t *testing.T) {
	t.Parallel()

	wantNormalizedValue(t, uint16(4), float64(4))
}

// TestQueryNormalizesNegativeInt64 checks numeric normalization retains the sign.
func TestQueryNormalizesNegativeInt64(t *testing.T) {
	t.Parallel()

	wantNormalizedValue(t, int64(-5), float64(-5))
}

// TestQueryNormalizesFloat32 checks narrow floating-point operands widen to float64.
func TestQueryNormalizesFloat32(t *testing.T) {
	t.Parallel()

	wantNormalizedValue(t, float32(1.5), float64(1.5))
}

// TestQueryNormalizesFloat64 checks existing float64 values remain unchanged.
func TestQueryNormalizesFloat64(t *testing.T) {
	t.Parallel()

	wantNormalizedValue(t, 2.25, 2.25)
}

// TestQueryNormalizesNamedString checks named operands lose their Go-specific type.
func TestQueryNormalizesNamedString(t *testing.T) {
	t.Parallel()

	type status string

	wantNormalizedValue(t, status("ok"), "ok")
}

// TestQueryNormalizesTimestamp checks offsets normalize to UTC without losing precision.
func TestQueryNormalizesTimestamp(t *testing.T) {
	t.Parallel()

	moment := time.Date(2026, time.March, 4, 12, 30, 0, 500, time.FixedZone("plus-two", 2*60*60))

	wantNormalizedValue(t, moment, "2026-03-04T10:30:00.0000005Z")
}

// wantInvalidQuery checks declaration errors retain the portable query sentinel.
// name identifies the failing declaration in diagnostics shared by these tests.
func wantInvalidQuery(t *testing.T, name string, query search.Query[doc]) {
	t.Helper()

	if err := query.Err(); !errors.Is(err, search.ErrInvalidQuery) {
		t.Errorf("%s: Err() = %v, want ErrInvalidQuery", name, err)
	}
}

// TestQueryRejectsInvalidInput checks undeclared fields fail before execution.
func TestQueryRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "undeclared field", search.NewQuery(testIndex, "").Where("missing", "x"))
}

// TestQueryRejectsNonFilterableField checks searchable fields do not imply filtering support.
func TestQueryRejectsNonFilterableField(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "field not filterable", search.NewQuery(testIndex, "").Where("title", "x"))
}

// TestQueryRejectsNonSortableField checks ascending ordering requires a sortable field.
func TestQueryRejectsNonSortableField(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "not sortable", search.NewQuery(testIndex, "").OrderBy("group"))
}

// TestQueryRejectsNonSortableFieldDescending checks descending ordering has the same restriction.
func TestQueryRejectsNonSortableFieldDescending(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "not sortable desc", search.NewQuery(testIndex, "").OrderByDesc("group"))
}

// TestQueryRejectsNilOperand checks missing values cannot become portable comparisons.
func TestQueryRejectsNilOperand(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "nil value", search.NewQuery(testIndex, "").Where("group", nil))
}

// TestQueryRejectsStructOperand checks comparisons accept only supported scalar values.
func TestQueryRejectsStructOperand(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "struct value", search.NewQuery(testIndex, "").Where("group", struct{}{}))
}

// TestQueryRejectsSliceOperand checks ordinary comparisons cannot encode membership lists.
func TestQueryRejectsSliceOperand(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "slice value", search.NewQuery(testIndex, "").Where("group", []string{"a"}))
}

// TestQueryRejectsNaN checks non-finite values cannot enter published predicates.
func TestQueryRejectsNaN(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "NaN", search.NewQuery(testIndex, "").Where("price", math.NaN()))
}

// TestQueryRejectsInfinity checks infinite operands fail before backend encoding.
func TestQueryRejectsInfinity(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "infinity", search.NewQuery(testIndex, "").Where("price", math.Inf(1)))
}

// TestQueryRejectsUnknownOperator checks unrecognized comparison syntax fails validation.
func TestQueryRejectsUnknownOperator(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "unknown operator", search.NewQuery(testIndex, "").Where("price", "~", 1))
}

// TestQueryRejectsNonStringOperator checks explicit operators must be strings.
func TestQueryRejectsNonStringOperator(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "non-string operator", search.NewQuery(testIndex, "").Where("price", 1, 2))
}

// TestQueryRejectsMissingOperand checks field-only comparisons are incomplete.
func TestQueryRejectsMissingOperand(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "no value", search.NewQuery(testIndex, "").Where("price"))
}

// TestQueryRejectsExtraComparisonArguments checks comparisons have one operand.
func TestQueryRejectsExtraComparisonArguments(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "too many arguments", search.NewQuery(testIndex, "").Where("price", "<", 1, 2))
}

// TestQueryRejectsBooleanOrdering checks booleans cannot use ordered comparisons.
func TestQueryRejectsBooleanOrdering(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "ordering a boolean", search.NewQuery(testIndex, "").Where("on", "<", true))
}

// TestQueryRejectsEmptyMembership checks membership declarations need at least one value.
func TestQueryRejectsEmptyMembership(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "empty in", search.NewQuery(testIndex, "").WhereIn[string]("group"))
}

// TestQueryRejectsInvalidMembershipOperand checks each membership value is validated.
func TestQueryRejectsInvalidMembershipOperand(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "in with a bad value", search.NewQuery(testIndex, "").WhereIn[any]("group", "a", nil))
}

// TestQueryRejectsNonFilterableMembership checks exclusion lists require a filterable field.
func TestQueryRejectsNonFilterableMembership(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "in on a bad field", search.NewQuery(testIndex, "").WhereNotIn("title", "a"))
}

// TestQueryRejectsInvalidGroupedTerm checks child predicate failures reach the root query.
func TestQueryRejectsInvalidGroupedTerm(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "group with a bad term", search.NewQuery(testIndex, "").WhereGroup(search.Where("missing", 1)))
}

// TestQueryRejectsInvalidIndex checks index declaration failures invalidate a query.
func TestQueryRejectsInvalidIndex(t *testing.T) {
	t.Parallel()

	wantInvalidQuery(t, "invalid index", search.NewQuery(search.NewIndex("Bad", docID, {
		Searchable: {
			"title",
		},
	}), ""))
}

// TestQueryOnAnInvalidIndexCarriesTheIndexError checks query publication retains index diagnostics.
func TestQueryOnAnInvalidIndexCarriesTheIndexError(t *testing.T) {
	t.Parallel()

	err := search.NewQuery(search.NewIndex("Bad", docID, {
		Searchable: {
			"title",
		},
	}), "").Err()

	if !errors.Is(err, search.ErrInvalidQuery) || !errors.Is(err, search.ErrInvalidName) {
		t.Fatalf("Err() = %v, want ErrInvalidQuery and ErrInvalidName", err)
	}
}

// TestQueryKeepsTheFirstError verifies later declarations cannot erase the first failure.
func TestQueryKeepsTheFirstError(t *testing.T) {
	t.Parallel()

	query := search.NewQuery(testIndex, "").Where("missing", 1).Where("title", 2).OrderBy("group")

	if err := query.Err(); err == nil || !errors.Is(err, search.ErrInvalidQuery) {
		t.Fatalf("Err() = %v", err)
	}

	if got := query.Err().Error(); got != search.NewQuery(testIndex, "").Where("missing", 1).
		Err().
		Error() {
		t.Fatalf("Err() = %q is not the first error", got)
	}
}

// TestQueryForksDoNotShareMemory builds two queries from one base whose slices
// have spare capacity and checks that neither fork sees the other's conditions
// or orders, and that the base is unchanged.
func TestQueryForksDoNotShareMemory(t *testing.T) {
	t.Parallel()

	base := search.NewQuery(testIndex, "red").
		Where("group", "a").
		Where("group", "b").
		Where("group", "c").
		OrderBy("price").
		OrderBy("title")
	want := base.Inspect()
	first := base.Where("group", "first").OrderByDesc("price")
	second := base.Where("group", "second").OrderByDesc("title")

	if first.Err() != nil || second.Err() != nil {
		t.Fatalf("forks failed: %v, %v", first.Err(), second.Err())
	}

	if got := first.Inspect().Where[3].Value; got != "first" {
		t.Fatalf("first fork condition = %v", got)
	}

	if got := second.Inspect().Where[3].Value; got != "second" {
		t.Fatalf("second fork condition = %v", got)
	}

	if got := first.Inspect().Orders[2].Field; got != "price" {
		t.Fatalf("first fork order = %q", got)
	}

	if got := second.Inspect().Orders[2].Field; got != "title" {
		t.Fatalf("second fork order = %q", got)
	}

	if !specEqual(base.Inspect(), want) {
		t.Fatalf("a fork changed the base: %+v", base.Inspect())
	}
}

// TestQueryInvalidForkKeepsBase checks that an invalid call yields a failing
// copy and leaves the receiver valid and reusable.
func TestQueryInvalidForkKeepsBase(t *testing.T) {
	t.Parallel()

	base := search.NewQuery(testIndex, "red").Where("group", "a")
	invalid := base.Where("missing", 1)

	if err := invalid.Err(); !errors.Is(err, search.ErrInvalidQuery) {
		t.Fatalf("invalid fork Err = %v", err)
	}

	if err := base.Err(); err != nil {
		t.Fatalf("base Err = %v", err)
	}

	if err := invalid.Where("group", "b").OrderBy("price").Err(); !errors.Is(err, search.ErrInvalidQuery) {
		t.Fatalf("later calls repaired the error: %v", err)
	}
}

// TestZeroQueryStaysInvalidWhenChained checks that chaining cannot repair the
// missing index of a zero query and keeps its underlying cause.
func TestZeroQueryStaysInvalidWhenChained(t *testing.T) {
	t.Parallel()

	var base search.Query[doc]
	query := base.Where("missing", 1).OrderBy("price")

	if err := query.Err(); !errors.Is(err, search.ErrInvalidQuery) || !errors.Is(err, search.ErrInvalidName) {
		t.Fatalf("Err = %v, want invalid query and index", err)
	}
}

// TestQueryConcurrentUse forks one shared query from many goroutines; run under
// the race detector it proves forks never write shared memory.
func TestQueryConcurrentUse(t *testing.T) {
	t.Parallel()

	base := search.NewQuery(testIndex, "red").Where("group", "a").OrderBy("price")
	want := base.Inspect()

	var group sync.WaitGroup

	for i := range 16 {
		group.Go(func() {
			fork := base.Where("price", ">", i).OrWhere("group", "b").OrderByDesc("title")

			if err := fork.Err(); err != nil {
				t.Errorf("fork %d: %v", i, err)
			}

			if got := len(fork.Inspect().Where); got != 3 {
				t.Errorf("fork %d has %d conditions", i, got)
			}
		})
	}

	group.Wait()

	if !specEqual(base.Inspect(), want) {
		t.Fatalf("concurrent forks changed the base: %+v", base.Inspect())
	}
}

// TestQueryWhen checks that When adds its filter as a group only when enabled
// and ignores a failing filter while disabled.
func TestQueryWhen(t *testing.T) {
	t.Parallel()

	base := search.NewQuery(testIndex, "").Where("group", "a")
	skipped := base.When(false, search.Where("missing", 1))

	if err := skipped.Err(); err != nil || len(skipped.Inspect().Where) != 1 {
		t.Fatalf("disabled When = %+v, %v", skipped.Inspect(), err)
	}

	applied := base.When(true, search.Where("on", true).OrWhere("price", ">", 3))

	if err := applied.Err(); err != nil {
		t.Fatal(err)
	}

	where := applied.Inspect().Where

	if len(where) != 2 || len(where[1].Group) != 2 || !where[1].Group[1].Or {
		t.Fatalf("enabled When where = %+v, want a flat condition then a group of two", where)
	}

	if err := base.When(true, search.Where("missing", 1)).Err(); !errors.Is(err, search.ErrInvalidQuery) {
		t.Fatalf("enabled invalid When Err = %v", err)
	}
}

// TestEmptyFilterGroupsAreInvalid covers the zero filter, a group with no
// conditions of its own and a filter that carries an earlier error.
func TestEmptyFilterGroupsAreInvalid(t *testing.T) {
	t.Parallel()

	for name, query := range map[string]search.Query[doc]{
		"zero filter":    search.NewQuery(testIndex, "").WhereGroup(search.Condition{}),
		"enabled when":   search.NewQuery(testIndex, "").When(true, search.Condition{}),
		"nested empty":   search.NewQuery(testIndex, "").WhereGroup(search.Where("on", true).WhereGroup(search.Condition{})),
		"failing filter": search.NewQuery(testIndex, "").WhereGroup(search.Where("on", true).Where("on", math.NaN())),
	} {
		if err := query.Err(); !errors.Is(err, search.ErrInvalidQuery) {
			t.Fatalf("%s: Err = %v", name, err)
		}
	}
}

// TestFilterForksDoNotShareMemory checks that filters, which callers may keep
// as shared scopes, never share storage between extensions.
func TestFilterForksDoNotShareMemory(t *testing.T) {
	t.Parallel()

	base := search.Where("group", "a").Where("group", "b").Where("group", "c")
	first := search.NewQuery(testIndex, "").WhereGroup(base.Where("group", "first"))
	second := search.NewQuery(testIndex, "").WhereGroup(base.Where("group", "second"))

	if got := first.Inspect().Where[0].Group[3].Value; got != "first" {
		t.Fatalf("first filter condition = %v", got)
	}

	if got := second.Inspect().Where[0].Group[3].Value; got != "second" {
		t.Fatalf("second filter condition = %v", got)
	}
}

// ExampleQuery_When applies an optional filter without breaking the chain.
func ExampleQuery_When() {
	cheapOnly := true
	query := search.NewQuery(exampleProducts, "red").When(cheapOnly, search.Where("price", "<", 50))

	if err := query.Err(); err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(len(query.Inspect().Where[0].Group))
	// Output: 1
}
