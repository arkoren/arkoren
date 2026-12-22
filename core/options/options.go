// Package options merges layered option literals. It is a helper for module
// authors: the constructors of core, drivers and arks use it, and applications
// normally never import it.
//
// # Convention
//
// A constructor takes its optional settings as a trailing variadic of its
// package's options struct, so callers write one literal, or several when a
// shared base is refined:
//
//	func New(driver Driver, layers ...Options) *Store {
//		settings := options.Merge(layers)
//		settings.Table = cmp.Or(settings.Table, "entries")
//		...
//	}
//
// The parameter is named layers, never options, because the name options
// would hide this package inside the constructor. The merged value is named
// settings. Merging, validation and default completion happen in this order,
// once, at construction: merge the layers, validate the merged value, then fill
// zero fields with defaults using [cmp.Or].
//
// # Rules
//
// A field of a later layer replaces the same field of an earlier one when it is
// not the zero value. The zero value therefore means "not set", and a field
// cannot be reset to zero by a later layer. Replacement is whole: a slice, a
// map, a pointer or a nested struct is taken as it is and never joined with the
// earlier one. A nested group is an ordinary struct field, so a non-zero nested
// struct replaces the earlier group entirely, including the fields it leaves
// unset.
//
// An empty slice or map is a zero value, whether it is nil or not. It neither
// replaces an earlier list nor clears it, and it stays nil in the result when no
// layer sets it.
//
// The options struct must have only exported fields. [Merge] panics when it
// finds an unexported one, because such a field could never be set from another
// package and would silently stay at its zero value.
package options

import (
	"fmt"
	"reflect"
)

// Merge returns one options value built from layers, earlier layers first.
// Each field of the result is the value of the last layer that sets it, where
// "sets" means the field is not its zero value (see the package documentation
// for nested groups, slices and maps). With no layers it returns the zero T.
//
// T must be a struct type with only exported fields. Merge panics with a
// message naming the type and field when T is not a struct or has an unexported
// field: that is a mistake in the options type, found by any test that builds
// the value, not a condition callers can cause at run time.
//
// Top-level slices and maps of the result are copies, so a caller who keeps
// the literal it passed cannot change a published value by editing it later.
// The copy is shallow: slice elements, map values, pointers and nested structs
// are shared with the layers. Functions, interfaces and pointers are never
// copied. The layers themselves are not modified.
//
// Merge uses reflection and costs tens of nanoseconds for a small struct. Use it
// at construction and for the options of a call that does I/O, not in tight
// loops.
//
// Example:
//
//	type Options struct {
//		Table   string
//		Timeout time.Duration
//		Tags    []string
//	}
//
//	base := Options{
//		Table:   "entries",
//		Timeout: time.Minute,
//	}
//	merged := options.Merge([]Options{
//		base,
//		{
//			Timeout: time.Second,
//		},
//	})
//	fmt.Println(merged.Table, merged.Timeout) // entries 1s
func Merge[T any](layers []T) T {
	var merged T

	target := reflect.ValueOf(&merged).Elem()
	kind := target.Type()

	if kind.Kind() != reflect.Struct {
		panic(fmt.Sprintf("options: %s is not a struct", kind))
	}

	for index := range kind.NumField() {
		if !kind.Field(index).IsExported() {
			panic(fmt.Sprintf("options: %s has unexported field %s", kind, kind.Field(index).Name))
		}
	}

	for _, layer := range layers {
		source := reflect.ValueOf(layer)

		for index := range source.NumField() {
			field := source.Field(index)

			if isUnset(field) {
				continue
			}

			target.Field(index).Set(detach(field))
		}
	}

	return merged
}

// isUnset reports whether value counts as not set: its zero value, or an empty
// slice or map.
func isUnset(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Slice, reflect.Map:
		return value.Len() == 0
	default:
		return value.IsZero()
	}
}

// detach returns value, or a shallow copy when value is a slice or a map, so
// the merged result never aliases a layer's top-level container.
func detach(value reflect.Value) reflect.Value {
	switch value.Kind() {
	case reflect.Slice:
		return reflect.AppendSlice(reflect.MakeSlice(value.Type(), 0, value.Len()), value)
	case reflect.Map:
		clone := reflect.MakeMapWithSize(value.Type(), value.Len())

		for entries := value.MapRange(); entries.Next(); {
			clone.SetMapIndex(entries.Key(), entries.Value())
		}

		return clone
	default:
		return value
	}
}
