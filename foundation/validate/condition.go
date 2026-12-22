package validate

import (
	"iter"
	"reflect"
	"slices"
)

// Eq observes equality with value, using the field's exact type or a constant
// of the same scalar family. A missing nested field never compares equal. The
// value is checked against the field when the enclosing struct is built.
//
// Example:
//
//	type Account struct {
//		Role  string
//		Token string
//	}
//	schema := validate.Struct[Account]({
//		"Token": validate.String().RequiredIf(validate.Eq("Role", "admin")),
//	})
//	_ = schema
func Eq(path string, value any) Condition {
	return Condition{
		bind: func(e *env, rep *report, where string) condFunc {
			return bindEquality(e, rep, where, "Eq", path, []any{value}, true)
		},
		describe: describeField("eq", path, "value", value),
	}
}

// NotEq observes inequality with value, using the same assignment checks as
// [Eq]. Unlike [Not] applied to [Eq], an unresolved nested path returns false.
// Direct scalar zero values remain ordinary comparisons.
//
// Example:
//
//	type Account struct {
//		Role  string
//		Token string
//	}
//	schema := validate.Struct[Account]({
//		"Token": validate.String().RequiredIf(validate.NotEq("Role", "guest")),
//	})
//	_ = schema
func NotEq(path string, value any) Condition {
	return Condition{
		bind: func(e *env, rep *report, where string) condFunc {
			return bindEquality(e, rep, where, "NotEq", path, []any{value}, false)
		},
		describe: describeField("not_eq", path, "value", value),
	}
}

// In observes membership in a copied value list. Constants follow the rules of
// [Eq]. Type mismatches are reported when the enclosing struct is built, and an
// unresolved nested path is false.
//
// Example:
//
//	type Account struct {
//		Role  string
//		Token string
//	}
//	schema := validate.Struct[Account]({
//		"Token": validate.String().RequiredIf(validate.In("Role", "admin", "editor")),
//	})
//	_ = schema
func In(path string, values ...any) Condition {
	values = slices.Clone(values)

	return Condition{
		bind: func(e *env, rep *report, where string) condFunc {
			return bindEquality(e, rep, where, "In", path, values, true)
		},
		describe: describeField("in", path, "values", values),
	}
}

// NotIn observes nonmembership in a copied value list. A missing intermediate
// pointer returns false rather than comparing a fabricated scalar zero.
//
// Example:
//
//	type Account struct {
//		Role  string
//		Token string
//	}
//	schema := validate.Struct[Account]({
//		"Token": validate.String().RequiredIf(validate.NotIn("Role", "guest", "banned")),
//	})
//	_ = schema
func NotIn(path string, values ...any) Condition {
	values = slices.Clone(values)

	return Condition{
		bind: func(e *env, rep *report, where string) condFunc {
			return bindEquality(e, rep, where, "NotIn", path, values, false)
		},
		describe: describeField("not_in", path, "values", values),
	}
}

// Present observes nonzero scalars and nonnil pointers, slices and maps. An
// allocated pointer to zero and an allocated empty collection are present, and
// an unreachable intermediate pointer makes the observation false.
//
// Example:
//
//	type Profile struct {
//		Tags  []string
//		Label string
//	}
//	schema := validate.Struct[Profile]({
//		"Label": validate.String().RequiredIf(validate.Present("Tags")),
//	})
//	_ = schema
func Present(path string) Condition {
	return Condition{
		bind: func(e *env, rep *report, where string) condFunc {
			info := e.lookupField(path, rep, where)

			if info == nil {
				return never
			}

			return func(obj reflect.Value) bool {
				return presentValue(info.Value(obj))
			}
		},
		describe: describeField("present", path, "", nil),
	}
}

// Absent complements [Present], including a path behind a nil intermediate
// pointer. It never allocates a pointer to make the path reachable.
//
// Example:
//
//	type Profile struct {
//		Parent *Profile
//		Name   string
//	}
//	schema := validate.Struct[Profile]({
//		"Name": validate.String().RequiredIf(validate.Absent("Parent")),
//	})
//	_ = schema
func Absent(path string) Condition {
	negated := Not(Present(path))
	negated.describe = describeField("absent", path, "", nil)

	return negated
}

// And holds when every condition holds. The conditions are copied. Without any
// condition the result is the empty expression, which is reported when the
// enclosing struct is built, like the zero Condition.
//
// Example:
//
//	type Account struct {
//		Role  string
//		Name  string
//		Token string
//	}
//	schema := validate.Struct[Account]({
//		"Token": validate.String().RequiredIf(validate.And(
//			validate.Eq("Role", "admin"),
//			validate.Present("Name"),
//		)),
//	})
//	_ = schema
func And(conditions ...Condition) Condition {
	if len(conditions) == 0 {
		return Condition{}
	}

	conditions = slices.Clone(conditions)

	return Condition{
		bind: func(e *env, rep *report, where string) condFunc {
			bound := bindAll(e, rep, where, conditions)

			return func(obj reflect.Value) bool {
				return !slices.ContainsFunc(bound, func(cond condFunc) bool {
					return !cond(obj)
				})
			}
		},
	}
}

// Or holds when any condition holds. The conditions are copied. Without any
// condition the result is the empty expression, which is reported when the
// enclosing struct is built, like the zero Condition.
//
// Example:
//
//	type Account struct {
//		Role  string
//		Token string
//	}
//	schema := validate.Struct[Account]({
//		"Token": validate.String().RequiredIf(validate.Or(
//			validate.Eq("Role", "admin"),
//			validate.Eq("Role", "editor"),
//		)),
//	})
//	_ = schema
func Or(conditions ...Condition) Condition {
	if len(conditions) == 0 {
		return Condition{}
	}

	conditions = slices.Clone(conditions)

	return Condition{
		bind: func(e *env, rep *report, where string) condFunc {
			bound := bindAll(e, rep, where, conditions)

			return func(obj reflect.Value) bool {
				return slices.ContainsFunc(bound, func(cond condFunc) bool {
					return cond(obj)
				})
			}
		},
	}
}

// Not negates a condition. This logical complement deliberately turns a false
// comparison on a missing nested path into true; use [NotEq] or [NotIn] to keep
// an unreachable path false.
//
// Example:
//
//	type Account struct {
//		Role  string
//		Token string
//	}
//	schema := validate.Struct[Account]({
//		"Token": validate.String().RequiredIf(validate.Not(validate.Eq("Role", "guest"))),
//	})
//	_ = schema
func Not(condition Condition) Condition {
	return Condition{
		bind: func(e *env, rep *report, where string) condFunc {
			bound := condition.bound(e, rep, where)

			return func(obj reflect.Value) bool {
				return !bound(obj)
			}
		},
	}
}

// If observes a pure function of the exact nearest enclosing struct type T.
// The function must not mutate its argument or values reachable from it. A nil
// function or a T that is not the enclosing struct is reported when the struct
// is built, not turned into a false result.
//
// Example:
//
//	type Form struct {
//		Enabled bool
//		Name    string
//	}
//	schema := validate.Struct[Form]({
//		"Name": validate.String().RequiredIf(validate.If(func(form Form) bool {
//			return form.Enabled
//		})),
//	})
//	_ = schema
func If[T any](fn func(T) bool) Condition {
	return Condition{
		bind: func(e *env, rep *report, where string) condFunc {
			if e.typ != reflect.TypeFor[T]() {
				rep.addf(where, "If[%s] does not match the enclosing object type %s", reflect.TypeFor[T](), e.typ)

				return never
			}

			if fn == nil {
				rep.addf(where, "If function is nil")

				return never
			}

			return func(obj reflect.Value) bool {
				typed, _ := obj.Interface().(T)

				return fn(typed)
			}
		},
	}
}

// Contains observes that some entry of the slice or map at path matches. A slice
// is matched as (index, element) and requires exact int indexes; a map is
// matched as (key, value) with exact key and value types, checked when the
// enclosing struct is built. Nil collections iterate as empty, so an empty
// collection never contains a match, and an unreachable nested path is false.
// Match must be pure and must not mutate observed values.
//
// Example:
//
//	type Report struct {
//		Scores []int
//		Note   string
//	}
//	schema := validate.Struct[Report]({
//		"Note": validate.String().RequiredIf(validate.Contains("Scores", func(index, value int) bool {
//			return value > 0
//		})),
//	})
//	_ = schema
func Contains[K comparable, V any](path string, match func(K, V) bool) Condition {
	validatePredicate(match)

	return collectionObservation(path, func(entries iter.Seq2[K, V]) bool {
		return containsEntry(entries, match)
	})
}

// Every observes universal matching over the slice or map at path, including
// present empty collections. Nil collections use empty iteration; unreachable
// nested paths return false. Match must be pure and must not mutate observed
// values.
//
// Example:
//
//	type Report struct {
//		Scores []int
//		Note   string
//	}
//	schema := validate.Struct[Report]({
//		"Note": validate.String().RequiredIf(validate.Every("Scores", func(index, value int) bool {
//			return value > 0
//		})),
//	})
//	_ = schema
func Every[K comparable, V any](path string, match func(K, V) bool) Condition {
	validatePredicate(match)

	return collectionObservation(path, func(entries iter.Seq2[K, V]) bool {
		return everyEntry(entries, match)
	})
}

// UniqueBy observes that the projections of the entries at path are distinct,
// without emitting diagnostics. Exact key and value types are checked when the
// enclosing struct is built, and project must be pure. A nil project panics
// with an error wrapping [ErrInvalidSchema].
//
// Example:
//
//	type Report struct {
//		Scores []int
//		Note   string
//	}
//	schema := validate.Struct[Report]({
//		"Note": validate.String().RequiredIf(validate.UniqueBy("Scores", func(index, value int) int {
//			return value
//		})),
//	})
//	_ = schema
func UniqueBy[K comparable, V any, U comparable](path string, project func(K, V) U) Condition {
	if project == nil {
		invalidf("UniqueBy projection is nil")
	}

	return collectionObservation(path, func(entries iter.Seq2[K, V]) bool {
		return uniqueEntries(entries, project)
	})
}

// CountWhere observes pure numeric constraints on the number of entries at path
// that match. Zero is checked as present, and invalid constraint settings fail
// construction: count may carry only pure numeric rules, never a default,
// normalizer, presence rule, condition, field comparison or Check.
//
// Example:
//
//	type Report struct {
//		Scores []int
//		Note   string
//	}
//	schema := validate.Struct[Report]({
//		"Note": validate.String().RequiredIf(validate.CountWhere("Scores", func(index, value int) bool {
//			return value > 0
//		}, validate.Int().Min(2))),
//	})
//	_ = schema
func CountWhere[K comparable, V any](path string, match func(K, V) bool, count IntSchema[int]) Condition {
	validatePredicate(match)

	constraint := countConstraint(count)

	return collectionObservation(path, func(entries iter.Seq2[K, V]) bool {
		return countHolds(constraint, matchingCount(entries, match))
	})
}

// Has observes exact map-key existence at path, even when the entry's value is
// zero. Its key type is inferred and checked when the enclosing struct is built.
//
// Example:
//
//	type Report struct {
//		Scores map[string]int
//		Note   string
//	}
//	schema := validate.Struct[Report]({
//		"Note": validate.String().RequiredIf(validate.Has("Scores", "admin")),
//	})
//	_ = schema
func Has[K comparable](path string, key K) Condition {
	return keyObservation(path, []K{key}, func(count, total int) bool {
		return count == total
	})
}

// HasAny observes whether any listed map key exists at path. An empty list
// returns false; the caller's key slice is copied before the observation is
// retained.
//
// Example:
//
//	type Report struct {
//		Scores map[string]int
//		Note   string
//	}
//	schema := validate.Struct[Report]({
//		"Note": validate.String().RequiredIf(validate.HasAny("Scores", "admin", "editor")),
//	})
//	_ = schema
func HasAny[K comparable](path string, keys ...K) Condition {
	return keyObservation(path, keys, func(count, total int) bool {
		return count > 0
	})
}

// HasAll observes whether every listed map key exists at path, independent of
// stored values. An empty list is true even for nil maps, and an unreachable
// nested path is false. The caller's key slice is copied.
//
// Example:
//
//	type Report struct {
//		Scores map[string]int
//		Note   string
//	}
//	schema := validate.Struct[Report]({
//		"Note": validate.String().RequiredIf(validate.HasAll("Scores", "name", "age")),
//	})
//	_ = schema
func HasAll[K comparable](path string, keys ...K) Condition {
	return keyObservation(path, keys, func(count, total int) bool {
		return count == total
	})
}
