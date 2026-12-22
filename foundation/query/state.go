package query

import "errors"

// errSourceMutation rejects turning a raw-sourced SELECT into a mutation.
var errSourceMutation = errors.New("a FromRaw source supports only select")

// ErrInvalidQuery identifies validation or compilation failures from Query and
// RawStatement. Build errors wrap the underlying cause as well as this sentinel,
// so callers can classify them without depending on diagnostic text.
//
// Example:
//
//	_, err := query.Table("invalid table").Build()
//	_ = errors.Is(err, query.ErrInvalidQuery)
var ErrInvalidQuery = errors.New("invalid query")

// Kind identifies the SQL statement a [Query] compiles to.
// Its zero value is KindSelect; obtain the actual kind from Query.Inspect.
//
// Example:
//
//	kind := query.Table("users").Inspect().Kind
//	_ = kind.String() // "SELECT"
type Kind uint8

const (
	// KindSelect is the zero kind, so a new Query selects.
	//
	// Example:
	//
	//	_ = query.Table("users").Inspect().Kind == query.KindSelect
	KindSelect Kind = iota

	// KindInsert compiles rows into INSERT.
	//
	// Example:
	//
	//	users := query.Table("users").Insert({
	//		"name": "Ada",
	//	})
	//	_ = users.Inspect().Kind == query.KindInsert
	KindInsert

	// KindUpdate compiles updates and predicates into UPDATE.
	//
	// Example:
	//
	//	users := query.Table("users").Where("id", 7).Update({
	//		"name": "Ada",
	//	})
	//	_ = users.Inspect().Kind == query.KindUpdate
	KindUpdate

	// KindDelete compiles predicates into DELETE.
	//
	// Example:
	//
	//	users := query.Table("users").Where("id", 7).Delete()
	//	_ = users.Inspect().Kind == query.KindDelete
	KindDelete
)

// String returns the statement keyword: SELECT, INSERT, UPDATE, or DELETE.
// Values outside the declared kinds retain the SELECT fallback.
//
// Example:
//
//	_ = query.Table("users").Inspect().Kind.String() // "SELECT"
func (kind Kind) String() string {
	switch kind {
	case KindInsert:
		return "INSERT"
	case KindUpdate:
		return "UPDATE"
	case KindDelete:
		return "DELETE"
	default:
		return "SELECT"
	}
}

// joinKind identifies a join operation.
type joinKind string

const (
	// innerJoin retains rows with a matching join condition.
	innerJoin joinKind = "INNER JOIN"

	// leftJoin retains unmatched rows from the left side.
	leftJoin joinKind = "LEFT JOIN"

	// rightJoin retains unmatched rows from the right side.
	rightJoin joinKind = "RIGHT JOIN"

	// crossJoin forms a Cartesian product without a join condition.
	crossJoin joinKind = "CROSS JOIN"
)

// join describes one structured table join.
type join struct {
	// kind selects the join keyword and whether a condition is rendered.
	kind joinKind

	// table is the validated name of the joined table.
	table identifier

	// first is the left column of the join comparison.
	first identifier

	// operator is the normalized comparison operator.
	operator string

	// second is the right column of the join comparison.
	second identifier
}

// order describes one structured ordering.
type order struct {
	// column is the validated ordering column.
	column identifier

	// direction is ASC or DESC and is reversed for backward seeks.
	direction string
}

// assignment associates a column with a bound value.
type assignment struct {
	// column is the validated target column; assignments sort by this name.
	column identifier

	// value is bound as an argument, not interpolated into SQL.
	value any
}

// lockMode identifies the row lock a SELECT requests.
type lockMode uint8

const (
	// lockNone is the zero mode: no row locking.
	lockNone lockMode = iota

	// lockUpdate requests FOR UPDATE.
	lockUpdate

	// lockShare requests FOR SHARE.
	lockShare
)

// source is the derived table of a SELECT built by [FromRaw] or
// [Query.Count]: either caller-supplied SQL or another published query.
type source struct {
	// raw retains named or positional binding until compilation.
	raw RawStatement

	// inner is a published query compiled into the same statement, so placeholder
	// numbering continues across the subquery.
	inner *Query
}

// expression is a computed UPDATE assignment: column = column op ?, or
// column = raw SQL.
type expression struct {
	// column is the target of the computed UPDATE assignment.
	column identifier

	// operator is "+" or "-" for [Query.Increment] and
	// [Query.Decrement]; it is empty for raw expressions.
	operator string

	// raw is the SQL assigned by [Query.SetRaw].
	raw string

	// args binds the placeholders of raw, or holds the single amount of an
	// increment or decrement.
	args []any
}

// upsert describes the conflict handling of an INSERT.
type upsert struct {
	// target lists the conflict columns; MySQL ignores it.
	target []identifier

	// update lists the columns overwritten from the inserted row.
	update []identifier

	// nothing skips conflicting rows instead of updating them.
	nothing bool
}

// queryState owns the SQL representation of a [Query]. A Query is a value and
// its methods work on a copy of this struct, so containers are never written
// in place: every append is append(slices.Clip(list), item), which reallocates
// instead of using spare capacity that a sibling fork of the same base also
// sees, and every pointer field is replaced rather than edited. Elements and
// nested containers are never written after construction. Arbitrary SQL
// argument objects stay shared with the caller.
type queryState struct {
	// kind selects the statement compiler; its zero value means SELECT.
	kind Kind

	// table is the validated target unless source supplies a derived table.
	table identifier

	// source replaces table with a derived table in SELECT statements.
	source *source

	// alias names a derived table; an empty alias uses the compiler default.
	alias identifier

	// columns is the select list; empty compiles as *.
	columns []identifier

	// distinct requests duplicate elimination in SELECT.
	distinct bool

	// joins preserves the order of declared table joins.
	joins []join

	// predicates is the WHERE clause, shared by SELECT, UPDATE, and DELETE.
	predicates []predicate

	// groups holds the GROUP BY columns in declaration order.
	groups []identifier

	// havings filters grouped results independently of WHERE predicates.
	havings []predicate

	// orders holds ordering columns and directions, including seek ordering.
	orders []order

	// limit caps result rows; nil omits the clause and differs from explicit zero.
	limit *int

	// offset skips rows; nil omits the clause and differs from explicit zero.
	offset *int

	// rows holds INSERT rows; every row has the same sorted columns.
	rows [][]assignment

	// updates holds sorted literal UPDATE assignments, before expressions.
	updates []assignment

	// expressions are computed UPDATE assignments, rendered after updates.
	expressions []expression

	// conflict adds upsert handling to INSERT.
	conflict *upsert

	// returning lists the columns an INSERT, UPDATE, or DELETE returns.
	returning []identifier

	// lock selects the SELECT row-lock clause; zero disables row locking.
	lock lockMode

	// skipLocked omits rows whose locks cannot be acquired immediately.
	skipLocked bool

	// noWait requests an immediate error rather than waiting for a row lock.
	noWait bool

	// scopes are predicate groups ANDed after predicates at compile time, so
	// later OR predicates cannot bypass them.
	scopes []predicate

	// unfiltered permits UPDATE and DELETE without predicates.
	unfiltered bool

	// err is the first error recorded; later calls leave it in place.
	err error
}

// withError records err when the query does not already contain an error.
// The receiver is a copy, so the original query stays valid.
func (query Query) withError(err error) Query {
	if query.err == nil {
		query.err = err
	}

	return query
}
