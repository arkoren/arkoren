package validate

import (
	"context"
	"slices"
)

// Contains requires a matching normalized slice entry. An allocated empty
// slice fails; nil optional slices skip the assertion. Match must be pure.
//
// Example:
//
//	schema := validate.Slice[int]().Contains(func(index, value int) bool {
//		return value > 0
//	})
//
//	_ = schema
func (items SliceSchema[E]) Contains(match func(int, E) bool) SliceSchema[E] {
	validatePredicate(match)

	items.base = items.addRule(func(ctx context.Context, values []E) error {
		if containsEntry(contextEntries(ctx, sliceEntries(values)), match) {
			return nil
		}

		return Fail("slice.contains", nil)
	})

	return items
}

// Every checks every normalized entry and reports each failing index. Empty
// slices pass vacuously. Match must not mutate observed values.
//
// Example:
//
//	schema := validate.Slice[int]().Every(func(index, value int) bool {
//		return value >= 0
//	})
//
//	_ = schema
func (items SliceSchema[E]) Every(match func(int, E) bool) SliceSchema[E] {
	validatePredicate(match)

	items.base = items.with(op[[]E]{
		kind: opEntries,
		entries: func(st *state, values []E) {
			reportEvery(st, contextEntries(st.ctx, sliceEntries(values)), match, "slice.every")
		},
	})

	return items
}

// UniqueBy requires distinct comparable projections. Each repeated projection
// fails at its index with the first conflicting index in violation parameters.
// Project must not mutate observed values.
//
// Example:
//
//	schema := validate.Slice[string]().UniqueBy(func(index int, value string) int {
//		return len(value)
//	})
//
//	_ = schema
func (items SliceSchema[E]) UniqueBy[U comparable](project func(int, E) U) SliceSchema[E] {
	if project == nil {
		invalidf("UniqueBy projection is nil")
	}

	items.base = items.with(op[[]E]{
		kind: opEntries,
		entries: func(st *state, values []E) {
			reportDuplicates(st, contextEntries(st.ctx, sliceEntries(values)), project, "slice.unique_by")
		},
	})

	return items
}

// CountWhere validates the matching entry count. Zero is always present.
// Only pure numeric constraints are allowed, not defaults, normalization,
// presence, field references, conditions or operational Check functions.
//
// Example:
//
//	schema := validate.Slice[int]().CountWhere(func(index, value int) bool {
//		return value > 0
//	}, validate.Int().Min(1))
//
//	_ = schema
func (items SliceSchema[E]) CountWhere(match func(int, E) bool, count IntSchema[int]) SliceSchema[E] {
	validatePredicate(match)

	constraint := countConstraint(count)

	items.base = items.with(op[[]E]{
		kind: opEntries,
		entries: func(st *state, values []E) {
			reportCount(st, constraint, matchingCount(contextEntries(st.ctx, sliceEntries(values)), match), "slice.count_where")
		},
	})

	return items
}

// Contains requires a matching map entry in sorted key order. Key and value
// always come from one entry. Empty maps fail; nil optional maps skip the rule.
//
// Example:
//
//	schema := validate.Map[string, int](nil, nil).Contains(func(key string, value int) bool {
//		return key == "admin" && value > 0
//	})
//
//	_ = schema
func (entries MapSchema[K, V]) Contains(match func(K, V) bool) MapSchema[K, V] {
	validatePredicate(match)

	entries.base = entries.addRule(func(ctx context.Context, values map[K]V) error {
		if containsEntry(contextEntries(ctx, mapEntries(values)), match) {
			return nil
		}

		return Fail("map.contains", nil)
	})

	return entries
}

// Every reports each failing map key separately in deterministic order. Empty
// maps pass vacuously. Match must not mutate values or their reachable data.
//
// Example:
//
//	schema := validate.Map[string, int](nil, nil).Every(func(key string, value int) bool {
//		return value >= 0
//	})
//
//	_ = schema
func (entries MapSchema[K, V]) Every(match func(K, V) bool) MapSchema[K, V] {
	validatePredicate(match)

	entries.base = entries.with(op[map[K]V]{
		kind: opEntries,
		entries: func(st *state, values map[K]V) {
			reportEvery(st, contextEntries(st.ctx, mapEntries(values)), match, "map.every")
		},
	})

	return entries
}

// UniqueBy requires distinct comparable projections in sorted map-key order.
// Each duplicate fails at its key with the first conflicting key in parameters.
//
// Example:
//
//	schema := validate.Map[string, int](nil, nil).UniqueBy(func(key string, value int) int {
//		return value
//	})
//
//	_ = schema
func (entries MapSchema[K, V]) UniqueBy[U comparable](project func(K, V) U) MapSchema[K, V] {
	if project == nil {
		invalidf("UniqueBy projection is nil")
	}

	entries.base = entries.with(op[map[K]V]{
		kind: opEntries,
		entries: func(st *state, values map[K]V) {
			reportDuplicates(st, contextEntries(st.ctx, mapEntries(values)), project, "map.unique_by")
		},
	})

	return entries
}

// CountWhere validates the matching entry count with forced presence. Only
// pure numeric constraints are allowed; invalid settings fail construction.
//
// Example:
//
//	schema := validate.Map[string, int](nil, nil).CountWhere(func(key string, value int) bool {
//		return value > 0
//	}, validate.Int().Max(3))
//
//	_ = schema
func (entries MapSchema[K, V]) CountWhere(match func(K, V) bool, count IntSchema[int]) MapSchema[K, V] {
	validatePredicate(match)

	constraint := countConstraint(count)

	entries.base = entries.with(op[map[K]V]{
		kind: opEntries,
		entries: func(st *state, values map[K]V) {
			reportCount(st, constraint, matchingCount(contextEntries(st.ctx, mapEntries(values)), match), "map.count_where")
		},
	})

	return entries
}

// Has requires key existence, independent of the stored value's presence.
// Nil optional maps skip the rule; allocated empty maps fail.
//
// Example:
//
//	schema := validate.Map[string, int](nil, nil).Has("admin")
//	_ = schema
func (entries MapSchema[K, V]) Has(key K) MapSchema[K, V] {
	entries.base = entries.addRule(func(_ context.Context, values map[K]V) error {
		if _, ok := values[key]; ok {
			return nil
		}

		return Fail("map.has", map[string]any{"key": key})
	})

	return entries
}

// HasAny requires at least one listed key. The input list is copied and an
// empty list always fails for a present map, regardless of stored zero values.
//
// Example:
//
//	schema := validate.Map[string, int](nil, nil).HasAny("admin", "editor")
//	_ = schema
func (entries MapSchema[K, V]) HasAny(keys ...K) MapSchema[K, V] {
	keys = slices.Clone(keys)

	entries.base = entries.addRule(func(_ context.Context, values map[K]V) error {
		for _, key := range keys {
			if _, ok := values[key]; ok {
				return nil
			}
		}

		return Fail("map.has_any", map[string]any{"keys": slices.Clone(keys)})
	})

	return entries
}

// HasAll requires every listed key. The input list is copied; an empty list
// passes vacuously. Values at existing keys may be zero.
//
// Example:
//
//	schema := validate.Map[string, int](nil, nil).HasAll("name", "age")
//	_ = schema
func (entries MapSchema[K, V]) HasAll(keys ...K) MapSchema[K, V] {
	keys = slices.Clone(keys)

	entries.base = entries.addRule(func(_ context.Context, values map[K]V) error {
		for _, key := range keys {
			if _, ok := values[key]; !ok {
				return Fail("map.has_all", map[string]any{"keys": slices.Clone(keys), "missing": key})
			}
		}

		return nil
	})

	return entries
}

// Len requires exactly size entries, annotating minProperties and maxProperties
// in JSON Schema. Keys count even when their stored values are zero.
//
// Example:
//
//	schema := validate.Map[string, int](nil, nil).Len(2)
//	_ = schema
func (entries MapSchema[K, V]) Len(size int) MapSchema[K, V] {
	entries.base = entries.addRule(func(_ context.Context, values map[K]V) error {
		if len(values) == size {
			return nil
		}

		return Fail("map.len", map[string]any{"len": size})
	}).annotate("minProperties", size).annotate("maxProperties", size)

	return entries
}
