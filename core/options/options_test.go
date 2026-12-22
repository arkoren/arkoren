package options_test

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/options"
)

// group is a nested options group.
type group struct {
	Initial time.Duration
	Max     time.Duration
}

// sample covers every field kind a real options struct uses.
type sample struct {
	Name     string
	Count    int
	Enabled  bool
	Timeout  time.Duration
	Tags     []string
	Labels   map[string]string
	Backoff  group
	Hook     func() string
	Writer   io.Writer
	Pointer  *int
	Matrix   [2]int
	Anything any
}

func TestMergeNoLayersIsZero(t *testing.T) {
	t.Parallel()

	got := options.Merge[sample](nil)

	if got.Name != "" || got.Tags != nil || got.Labels != nil || got.Hook != nil {
		t.Fatalf("Merge(nil) = %+v, want zero", got)
	}
}

func TestMergeSingleLayerIsCopied(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Name:    "a",
		Count:   3,
		Enabled: true,
	}})

	if got.Name != "a" || got.Count != 3 || !got.Enabled {
		t.Fatalf("Merge = %+v", got)
	}
}

func TestMergeLaterNonZeroFieldWins(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Name:  "base",
		Count: 1,
	}, {
		Count: 2,
	}, {
		Name: "last",
	}})

	if got.Name != "last" || got.Count != 2 {
		t.Fatalf("Merge = %+v, want Name last and Count 2", got)
	}
}

func TestMergeZeroDoesNotReset(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Count:   5,
		Enabled: true,
	}, {
		Count:   0,
		Enabled: false,
	}})

	if got.Count != 5 || !got.Enabled {
		t.Fatalf("Merge = %+v, want earlier values kept", got)
	}
}

func TestMergeNegativeNumberIsSet(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Count:   5,
		Timeout: time.Second,
	}, {
		Count:   -1,
		Timeout: -1,
	}})

	if got.Count != -1 || got.Timeout != -1 {
		t.Fatalf("Merge = %+v, want -1 values", got)
	}
}

func TestMergeDurationField(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Timeout: time.Minute,
	}, {
		Timeout: 2 * time.Second,
	}})

	if got.Timeout != 2*time.Second {
		t.Fatalf("Timeout = %s, want 2s", got.Timeout)
	}
}

func TestMergeReplacesListsWhole(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Tags: []string{"a", "b"},
	}, {
		Tags: []string{"c"},
	}})

	if len(got.Tags) != 1 || got.Tags[0] != "c" {
		t.Fatalf("Tags = %v, want [c]", got.Tags)
	}
}

func TestMergeReplacesMapsWhole(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{
		{
			Labels: map[string]string{"a": "1", "b": "2"},
		},
		{
			Labels: map[string]string{"c": "3"},
		},
	})

	if len(got.Labels) != 1 || got.Labels["c"] != "3" {
		t.Fatalf("Labels = %v, want only c", got.Labels)
	}
}

func TestMergeEmptyListIsUnset(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Tags:   []string{"a"},
		Labels: map[string]string{"a": "1"},
	}, {
		Tags:   []string{},
		Labels: map[string]string{},
	}})

	if len(got.Tags) != 1 || len(got.Labels) != 1 {
		t.Fatalf("Merge = %+v, want earlier list and map kept", got)
	}
}

func TestMergeEmptyListStaysNilWhenNeverSet(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Tags:   []string{},
		Labels: map[string]string{},
	}})

	if got.Tags != nil || got.Labels != nil {
		t.Fatalf("Merge = %+v, want nil list and map", got)
	}
}

func TestMergeCopiesTopLevelSlice(t *testing.T) {
	t.Parallel()

	tags := []string{"a", "b"}
	got := options.Merge([]sample{{
		Tags: tags,
	}})
	tags[0] = "changed"

	if got.Tags[0] != "a" {
		t.Fatalf("Tags = %v, want a copy unaffected by the caller", got.Tags)
	}
}

func TestMergeCopiesTopLevelMap(t *testing.T) {
	t.Parallel()

	labels := map[string]string{"a": "1"}
	got := options.Merge([]sample{{
		Labels: labels,
	}})
	labels["a"] = "changed"
	labels["b"] = "2"

	if got.Labels["a"] != "1" || len(got.Labels) != 1 {
		t.Fatalf("Labels = %v, want a copy unaffected by the caller", got.Labels)
	}
}

func TestMergeCopyIsShallow(t *testing.T) {
	t.Parallel()

	type shared struct{ Refs []*int }

	value := 1
	got := options.Merge([]shared{{
		Refs: []*int{&value},
	}})

	if got.Refs[0] != &value {
		t.Fatal("slice elements must be shared, not deep-copied")
	}
}

func TestMergeNestedGroupReplacedWhole(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{
		{
			Backoff: group{Initial: time.Second, Max: time.Minute},
		},
		{
			Backoff: group{Initial: time.Millisecond},
		},
	})

	if got.Backoff.Initial != time.Millisecond || got.Backoff.Max != 0 {
		t.Fatalf("Backoff = %+v, want the later group whole with Max zero", got.Backoff)
	}
}

func TestMergeZeroNestedGroupIsUnset(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Backoff: group{Initial: time.Second},
	}, {
		Backoff: group{},
	}})

	if got.Backoff.Initial != time.Second {
		t.Fatalf("Backoff = %+v, want earlier group kept", got.Backoff)
	}
}

func TestMergeFunctionField(t *testing.T) {
	t.Parallel()

	first := func() string { return "first" }
	second := func() string { return "second" }

	got := options.Merge([]sample{{
		Hook: first,
	}, {}, {
		Hook: second,
	}})

	if got.Hook() != "second" {
		t.Fatalf("Hook() = %q, want second", got.Hook())
	}

	got = options.Merge([]sample{{
		Hook: first,
	}, {}})

	if got.Hook() != "first" {
		t.Fatalf("Hook() = %q, want first kept", got.Hook())
	}
}

func TestMergeInterfaceField(t *testing.T) {
	t.Parallel()

	var first, second strings.Builder

	got := options.Merge([]sample{{
		Writer: &first,
	}, {
		Writer: &second,
	}, {}})

	if got.Writer != io.Writer(&second) {
		t.Fatalf("Writer = %v, want the second writer", got.Writer)
	}
}

func TestMergeAnyField(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Anything: 1,
	}, {
		Anything: "two",
	}, {}})

	if got.Anything != "two" {
		t.Fatalf("Anything = %v, want two", got.Anything)
	}
}

func TestMergePointerFieldIsSharedNotCopied(t *testing.T) {
	t.Parallel()

	one, two := 1, 2

	got := options.Merge([]sample{{
		Pointer: &one,
	}, {
		Pointer: &two,
	}, {}})

	if got.Pointer != &two {
		t.Fatalf("Pointer = %v, want the pointer of the last layer", got.Pointer)
	}
}

func TestMergePointerToZeroValueIsSet(t *testing.T) {
	t.Parallel()

	one, zero := 1, 0

	got := options.Merge([]sample{{
		Pointer: &one,
	}, {
		Pointer: &zero,
	}})

	if got.Pointer != &zero {
		t.Fatal("a non-nil pointer to a zero value must replace the earlier pointer")
	}
}

func TestMergeArrayField(t *testing.T) {
	t.Parallel()

	got := options.Merge([]sample{{
		Matrix: [2]int{1, 2},
	}, {
		Matrix: [2]int{0, 3},
	}, {}})

	if got.Matrix != [2]int{0, 3} {
		t.Fatalf("Matrix = %v, want [0 3]", got.Matrix)
	}
}

func TestMergeDoesNotModifyLayers(t *testing.T) {
	t.Parallel()

	layers := []sample{{
		Name: "a",
		Tags: []string{"x"},
	}, {
		Name: "b",
	}}

	_ = options.Merge(layers)

	if layers[0].Name != "a" || layers[1].Name != "b" || layers[0].Tags[0] != "x" {
		t.Fatalf("layers changed: %+v", layers)
	}
}

func TestMergeUnexportedFieldPanics(t *testing.T) {
	t.Parallel()

	type hidden struct {
		Name  string
		inner int
	}

	message := recoverMessage(t, func() {
		options.Merge([]hidden{{
			Name: "x",
		}})
	})

	if !strings.Contains(message, "unexported field inner") {
		t.Fatalf("panic = %q, want it to name the unexported field", message)
	}
}

func TestMergeUnexportedFieldPanicsWithoutLayers(t *testing.T) {
	t.Parallel()

	type hidden struct{ inner int }

	recoverMessage(t, func() {
		options.Merge[hidden](nil)
	})
}

func TestMergeNonStructPanics(t *testing.T) {
	t.Parallel()

	message := recoverMessage(t, func() {
		options.Merge([]int{1})
	})

	if !strings.Contains(message, "not a struct") {
		t.Fatalf("panic = %q, want not a struct", message)
	}
}

// recoverMessage runs fn and returns its panic text, failing the test when fn
// does not panic.
func recoverMessage(t *testing.T, fn func()) (message string) {
	t.Helper()

	defer func() {
		recovered := recover()

		if recovered == nil {
			t.Fatal("expected a panic")
		}

		message = fmt.Sprint(recovered)
	}()

	fn()

	return ""
}

// Example shows the constructor convention: layers are merged once, then the
// merged value is validated and completed with defaults.
func Example() {
	type Options struct {
		Table   string
		Timeout time.Duration
	}

	base := Options{
		Table:   "entries",
		Timeout: time.Minute,
	}
	settings := options.Merge([]Options{base, {
		Timeout: time.Second,
	}})

	fmt.Println(settings.Table, settings.Timeout)
	// Output: entries 1s
}
