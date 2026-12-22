package search_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"arkoren.dev/core/service/search"
)

// ExampleIndexer demonstrates complete type-erased definition validation.
// Index already implements both methods required for engine registration.
func ExampleIndexer() {
	var definition search.Indexer = exampleProducts

	if err := definition.Err(); err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(definition.Schema().Name)
	// Output: products
}

// ExampleIndex_Schema demonstrates independent field-list storage rather than
// a borrowed slice into the immutable index.
func ExampleIndex_Schema() {
	snapshot := exampleProducts.Schema()
	snapshot.Searchable[0] = "description"
	fmt.Println(exampleProducts.Schema().Searchable)
	// Output: [title]
}

// doc is the document type of the package tests.
type doc struct {
	// ID is the stable document identity used for indexing and result checks.
	ID string `json:"id"`
	// Title is the searchable display text used by query fixtures.
	Title string `json:"title"`
	// Group is the category used by filtering fixtures.
	Group string `json:"group"`
	// Price is the numeric value used by filtering and ordering fixtures.
	Price float64 `json:"price"`
}

// docID returns the stable identity used by package declaration tests.
func docID(document doc) string {
	return document.ID
}

// TestIndexSchemaIsSortedAndUnique checks repeated field declarations normalize at publication.
func TestIndexSchemaIsSortedAndUnique(t *testing.T) {
	t.Parallel()

	index := search.NewIndex("docs", docID, {
		Searchable: []string{"title", "body", "body"},
		Filterable: []string{"price", "group", "price"},
		Sortable:   []string{"price"},
	})

	want := search.Schema{
		Name:       "docs",
		Searchable: []string{"body", "title"},
		Filterable: []string{"group", "price"},
		Sortable:   []string{"price"},
	}

	if got := index.Schema(); !got.Equal(want) {
		t.Fatalf("Schema() = %+v, want %+v", got, want)
	}

	if err := index.Err(); err != nil {
		t.Fatalf("Err() = %v", err)
	}

	if !slices.Equal(index.SearchableValue(), want.Searchable) || !slices.Equal(index.FilterableValue(), want.Filterable) ||
		!slices.Equal(index.SortableValue(), want.Sortable) || index.Name() != "docs" {
		t.Fatalf("getters disagree with the schema: %v %v %v", index.SearchableValue(), index.FilterableValue(), index.SortableValue())
	}
}

// TestSchemaIgnoresSetterOrder checks equivalent declaration orders produce equal schemas.
func TestSchemaIgnoresSetterOrder(t *testing.T) {
	t.Parallel()

	firstSchema := search.NewIndex("docs", docID, {
		Searchable: {
			"b",
			"a",
		},
	}).Schema()

	secondSchema := search.NewIndex("docs", docID, {
		Searchable: []string{"a", "b"},
	}).Schema()

	if !firstSchema.Equal(secondSchema) {
		t.Fatalf("schemas differ: %+v vs %+v", firstSchema, secondSchema)
	}

	if firstSchema.Equal(search.NewIndex("docs", docID, {
		Searchable: {
			"a",
		},
	}).Schema()) {
		t.Fatal("schemas with different searchable fields are equal")
	}
}

// TestIndexInvalidNames checks an empty identity invalidates the definition.
func TestIndexInvalidNames(t *testing.T) {
	t.Parallel()

	wantInvalidIndex(t, "empty index name", search.NewIndex("", docID, {
		Searchable: {
			"title",
		},
	}))
}

// wantInvalidIndex checks malformed definitions retain the portable name sentinel.
// name keeps assertion diagnostics specific to the declaration being checked.
func wantInvalidIndex(t *testing.T, name string, index search.Index[doc]) {
	t.Helper()

	if err := index.Err(); !errors.Is(err, search.ErrInvalidName) {
		t.Errorf("%s: Err() = %v, want ErrInvalidName", name, err)
	}
}

// TestIndexRejectsUppercaseName checks identities use the portable lowercase syntax.
func TestIndexRejectsUppercaseName(t *testing.T) {
	t.Parallel()

	wantInvalidIndex(t, "uppercase index name", search.NewIndex("Docs", docID, {
		Searchable: {
			"title",
		},
	}))
}

// TestIndexRejectsHyphenatedName checks identities exclude nonportable separators.
func TestIndexRejectsHyphenatedName(t *testing.T) {
	t.Parallel()

	wantInvalidIndex(t, "hyphen in index name", search.NewIndex("my-docs", docID, {
		Searchable: {
			"title",
		},
	}))
}

// TestIndexRejectsLongName checks the identity length limit before driver use.
func TestIndexRejectsLongName(t *testing.T) {
	t.Parallel()

	wantInvalidIndex(t, "long index name", search.NewIndex(strings.Repeat("a", 65), docID, {
		Searchable: {
			"title",
		},
	}))
}

// TestIndexRejectsInvalidSearchableField checks searchable field names are validated.
func TestIndexRejectsInvalidSearchableField(t *testing.T) {
	t.Parallel()

	wantInvalidIndex(t, "bad searchable", search.NewIndex("docs", docID, {
		Searchable: {
			"Title",
		},
	}))
}

// TestIndexRejectsInvalidFilterableField checks nested field paths are not portable names.
func TestIndexRejectsInvalidFilterableField(t *testing.T) {
	t.Parallel()

	wantInvalidIndex(t, "bad filterable", search.NewIndex("docs", docID, {
		Searchable: {
			"title",
		},
		Filterable: {
			"a.b",
		},
	}))
}

// TestIndexRejectsEmptySortableField checks sortable declarations cannot name an empty field.
func TestIndexRejectsEmptySortableField(t *testing.T) {
	t.Parallel()

	wantInvalidIndex(t, "bad sortable", search.NewIndex("docs", docID, {
		Searchable: {
			"title",
		},
		Sortable: {
			"",
		},
	}))
}

// TestIndexRequiresSearchableField checks filter-only definitions are incomplete.
func TestIndexRequiresSearchableField(t *testing.T) {
	t.Parallel()

	wantInvalidIndex(t, "no searchable field", search.NewIndex("docs", docID, {
		Filterable: {
			"price",
		},
	}))
}

// TestIndexRequiresKeyFunction checks document identities require a supplied extractor.
func TestIndexRequiresKeyFunction(t *testing.T) {
	t.Parallel()

	wantInvalidIndex(t, "nil key function", search.NewIndex[doc]("docs", nil, {
		Searchable: {
			"title",
		},
	}))
}

// TestIndexValidNames checks portable names at the accepted syntax boundaries.
func TestIndexValidNames(t *testing.T) {
	t.Parallel()

	index := search.NewIndex(strings.Repeat("a", 64), docID, {
		Searchable: {
			"title_2",
			"0",
			"_",
		},
	})

	if err := index.Err(); err != nil {
		t.Fatalf("Err() = %v", err)
	}
}

// TestIndexPublicationDetachesFields verifies input, getter, and schema
// ownership independently of the index's published definition.
func TestIndexPublicationDetachesFields(t *testing.T) {
	t.Parallel()

	fields := []string{"title", "body"}
	index := search.NewIndex("docs", docID, {
		Searchable: fields,
		Filterable: fields,
		Sortable:   fields,
	})

	fields[0] = "changed"

	want := search.Schema{
		Name:       "docs",
		Searchable: []string{"body", "title"},
		Filterable: []string{"body", "title"},
		Sortable:   []string{"body", "title"},
	}

	index.SearchableValue()[0] = "changed"
	index.FilterableValue()[0] = "changed"
	index.SortableValue()[0] = "changed"
	schema := index.Schema()
	schema.Searchable[0] = "changed"
	schema.Filterable[0] = "changed"
	schema.Sortable[0] = "changed"

	if !index.Schema().Equal(want) {
		t.Fatalf("publication changed: %+v, want %+v", index.Schema(), want)
	}
}

// TestIndexLaterListReplacesEarlier checks layered literals replace each list
// as a whole and keep lists that a later literal leaves empty.
func TestIndexLaterListReplacesEarlier(t *testing.T) {
	t.Parallel()

	index := search.NewIndex("docs", docID, {
		Searchable: []string{"title"},
		Filterable: []string{"group"},
	}, {
		Searchable: []string{"body"},
	})

	want := search.Schema{Name: "docs", Searchable: []string{"body"}, Filterable: []string{"group"}}

	if !index.Schema().Equal(want) {
		t.Fatalf("Schema() = %+v, want %+v", index.Schema(), want)
	}
}

// TestIndexWithoutSearchableFieldIsInvalid checks omitted options and an empty
// literal keep the normal domain error instead of panicking.
func TestIndexWithoutSearchableFieldIsInvalid(t *testing.T) {
	t.Parallel()

	for _, index := range []search.Index[doc]{
		search.NewIndex("docs", docID),
		search.NewIndex("docs", docID, {}),
	} {
		if !errors.Is(index.Err(), search.ErrInvalidName) {
			t.Fatalf("Err = %v, want missing searchable field", index.Err())
		}
	}
}
