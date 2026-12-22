package query

import (
	"errors"
	"fmt"
	"strings"
)

// Conflict selects how an INSERT handles rows that violate a unique
// constraint. Create one with [Query.OnConflict] and finish it with
// [Conflict.DoUpdate] or [Conflict.DoNothing], each of which returns a new
// [Query]. A Conflict is an immutable value: finishing it twice yields two
// independent queries, and the query it came from is unchanged.
//
// Example:
//
//	conflict := query.Table("users").Insert({
//		"email": "ada@example.test",
//		"name":  "Ada",
//	}).OnConflict("email")
//	upsert := conflict.DoUpdate("name")
//	skip := conflict.DoNothing()
//	_, _ = upsert, skip
type Conflict struct {
	// parent is the query that DoUpdate or DoNothing extends.
	parent Query

	// target lists the validated conflict columns.
	target []identifier
}

// OnConflict begins upsert handling for an INSERT, naming the columns of the
// unique constraint that may conflict. [Postgres] and [SQLite] use them as the
// ON CONFLICT target and require a nonempty target for [Conflict.DoUpdate].
// [MySQL] reacts to any unique key and ignores the target, including an empty
// one. [Conflict.DoNothing] permits omission on all supported dialects;
// upserts are unsupported on [ANSI]. Invalid columns are recorded on the query
// the completion returns.
//
// Example:
//
//	upsert := query.Table("users").Insert({
//		"email": "ada@example.test",
//		"name":  "Ada",
//	}).OnConflict("email").DoUpdate("name")
//	_ = upsert
func (query Query) OnConflict(columns ...string) Conflict {
	if query.err != nil {
		return Conflict{
			parent: query,
		}
	}

	parsed, err := parseIdentifiers(columns, false)

	if err != nil {
		return Conflict{
			parent: query.withError(err),
		}
	}

	return Conflict{
		parent: query,
		target: parsed,
	}
}

// DoUpdate overwrites the listed columns of the existing row with the values
// the INSERT proposed. It renders SET "c" = EXCLUDED."c" on [Postgres] and
// [SQLite], and ON DUPLICATE KEY UPDATE `c` = VALUES(`c`) on [MySQL]. VALUES()
// is deprecated since MySQL 8.0.20 but works on every MySQL and MariaDB.
// The column list must be nonempty and contain no duplicate assignments.
// Invalid input is a sticky error on the returned query.
//
// Example:
//
//	upsert := query.Table("users").Insert({
//		"email": "ada@example.test",
//		"name":  "Ada",
//	}).OnConflict("email").DoUpdate("name")
//	_ = upsert
func (conflict Conflict) DoUpdate(columns ...string) Query {
	query := conflict.parent

	if query.err != nil {
		return query
	}

	if len(columns) == 0 {
		return query.withError(errors.New("do update requires at least one column"))
	}

	parsed, err := parseIdentifiers(columns, false)

	if err != nil {
		return query.withError(err)
	}

	if err := duplicateAssignmentError(parsed); err != nil {
		return query.withError(err)
	}

	query.conflict = &upsert{
		target: conflict.target,
		update: parsed,
	}

	return query
}

// DoNothing skips rows that conflict. It renders ON CONFLICT DO NOTHING on
// [Postgres] and [SQLite], and INSERT IGNORE on [MySQL], which also downgrades
// other errors, such as invalid values, to warnings.
//
// Example:
//
//	ignore := query.Table("users").Insert({
//		"email": "ada@example.test",
//	}).OnConflict("email").DoNothing()
//	_ = ignore
func (conflict Conflict) DoNothing() Query {
	query := conflict.parent

	if query.err != nil {
		return query
	}

	query.conflict = &upsert{
		target:  conflict.target,
		nothing: true,
	}

	return query
}

// duplicateAssignmentError rejects repeated written columns in UPDATE and
// upsert assignments. It compares validated names without changing their
// order or contents; database-specific case folding remains database-owned.
func duplicateAssignmentError(columns []identifier) error {
	seen := make(map[string]struct{}, len(columns))

	for _, column := range columns {
		name := strings.Join(column.parts, ".")

		if _, found := seen[name]; found {
			return fmt.Errorf("column %q is assigned more than once", name)
		}

		seen[name] = struct{}{}
	}

	return nil
}
