package schedule_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/service/schedule"
)

// noop supplies a successful entry handler without performing any work.
func noop(context.Context) error {
	return nil
}

// TestEntryValid checks that publication retains the declared identity, timing,
// and execution policy and computes the next matching run.
func TestEntryValid(t *testing.T) {
	t.Parallel()

	entry := schedule.NewEntry("report", schedule.UTC().Hour(3), noop, {
		DisableOverlap: true,
		Timeout:        time.Hour,
		Description:    "nightly report",
	})

	if err := entry.Err(); err != nil {
		t.Fatal(err)
	}

	if entry.Name() != "report" || entry.DescriptionValue() != "nightly report" {
		t.Fatalf("unexpected identity %+v", entry)
	}

	if entry.Overlapping() || entry.TimeoutValue() != time.Hour {
		t.Fatalf("unexpected execution policy %+v", entry)
	}

	if entry.Spec().Expression() != "0 3 * * *" {
		t.Fatalf("unexpected spec %+v", entry.Spec())
	}

	want := time.Date(2025, 6, 2, 3, 0, 0, 0, time.UTC)

	if got := entry.Next(time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)); !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// TestEntryOverlappingByDefault protects the default policy that permits a new
// invocation while the previous invocation is still running.
func TestEntryOverlappingByDefault(t *testing.T) {
	t.Parallel()

	entry := schedule.NewEntry("a", schedule.UTC().Hour(3), noop)

	if err := entry.Err(); err != nil {
		t.Fatal(err)
	}

	if !entry.Overlapping() {
		t.Fatal("overlap should be allowed by default")
	}
}

// checkEntryInvalid fails the test unless entry reports an error matching want
// and has no next run.
func checkEntryInvalid(t *testing.T, entry schedule.Entry, want error) {
	t.Helper()

	if err := entry.Err(); !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}

	if !entry.Next(time.Now()).IsZero() {
		t.Error("next of invalid entry should be zero")
	}
}

// TestEntryInvalidEmptyName requires a declaration error and no next run when
// the caller omits the entry identity.
func TestEntryInvalidEmptyName(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)

	checkEntryInvalid(t, schedule.NewEntry("", spec, noop), schedule.ErrInvalidName)
}

// TestEntryInvalidUppercase checks that entry names follow the lowercase async
// naming contract rather than silently normalizing caller input.
func TestEntryInvalidUppercase(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)

	checkEntryInvalid(t, schedule.NewEntry("Report", spec, noop), schedule.ErrInvalidName)
}

// TestEntryInvalidUnderscore checks that an underscore cannot replace the
// hyphen separator permitted in entry names.
func TestEntryInvalidUnderscore(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)

	checkEntryInvalid(t, schedule.NewEntry("my_job", spec, noop), schedule.ErrInvalidName)
}

// TestEntryInvalidLeadingHyphen rejects a separator without a preceding name
// segment and checks that the invalid entry has no next run.
func TestEntryInvalidLeadingHyphen(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)

	checkEntryInvalid(t, schedule.NewEntry("-job", spec, noop), schedule.ErrInvalidName)
}

// TestEntryInvalidTrailingHyphen rejects an unfinished final name segment and
// checks that the invalid entry has no next run.
func TestEntryInvalidTrailingHyphen(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)

	checkEntryInvalid(t, schedule.NewEntry("job-", spec, noop), schedule.ErrInvalidName)
}

// TestEntryInvalidSpace checks that names containing whitespace are rejected
// rather than trimmed or interpreted as multiple words.
func TestEntryInvalidSpace(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)

	checkEntryInvalid(t, schedule.NewEntry("my job", spec, noop), schedule.ErrInvalidName)
}

// TestEntryInvalidTooLong checks the first length beyond the 64-byte limit,
// keeping driver-visible identities within the shared naming contract.
func TestEntryInvalidTooLong(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)

	checkEntryInvalid(t, schedule.NewEntry(strings.Repeat("a", 65), spec, noop), schedule.ErrInvalidName)
}

// TestEntryInvalidNilFunction verifies that a missing execution body remains a
// declaration error instead of a construction-time panic.
func TestEntryInvalidNilFunction(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)

	checkEntryInvalid(t, schedule.NewEntry("job", spec, nil), schedule.ErrInvalidEntry)
}

// TestEntryInvalidZeroSpec checks that explicitly supplying the zero Spec does
// not satisfy the requirement for a valid timing declaration.
func TestEntryInvalidZeroSpec(t *testing.T) {
	t.Parallel()

	checkEntryInvalid(t, schedule.NewEntry("job", schedule.Spec{}, noop), schedule.ErrInvalidEntry)
}

// TestEntryInvalidInvalidSpec requires the entry to retain an invalid timing
// declaration and remain unschedulable.
func TestEntryInvalidInvalidSpec(t *testing.T) {
	t.Parallel()

	checkEntryInvalid(t, schedule.NewEntry("job", schedule.UTC().Hour(30), noop), schedule.ErrInvalidEntry)
}

// TestEntryInvalidEmptySpec checks that selecting UTC alone does not define a
// runnable calendar schedule.
func TestEntryInvalidEmptySpec(t *testing.T) {
	t.Parallel()

	checkEntryInvalid(t, schedule.NewEntry("job", schedule.UTC(), noop), schedule.ErrInvalidEntry)
}

// TestEntryInvalidNegativeTimeout rejects negative execution limits while
// leaving zero available to mean an unlimited invocation.
func TestEntryInvalidNegativeTimeout(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)

	checkEntryInvalid(t, schedule.NewEntry("job", spec, noop, {
		Timeout: -time.Second,
	}), schedule.ErrInvalidEntry)
}

// TestEntryValidNames exercises permitted name shapes and the exact length
// boundary, with the same successful validation expected for every input.
func TestEntryValidNames(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"a", "0", "a-b", "a--b", "job-1", strings.Repeat("a", 64)} {
		entry := schedule.NewEntry(name, schedule.UTC().Hour(1), noop)

		if err := entry.Err(); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// TestEntryKeepsFirstError protects declaration diagnostics: a later invalid
// schedule must not replace the earlier invalid-name error.
func TestEntryKeepsFirstError(t *testing.T) {
	t.Parallel()

	entry := schedule.NewEntry("Bad", schedule.UTC().Hour(30), noop)

	if err := entry.Err(); err == nil || !strings.Contains(err.Error(), "name") {
		t.Fatalf("got %v, want the name error", err)
	}
}

// TestEntryTimeoutDefaultIsUnlimited protects the declaration default without
// depending on timeout replacement or an invalid entry's read-only getters.
func TestEntryTimeoutDefaultIsUnlimited(t *testing.T) {
	t.Parallel()

	entry := schedule.NewEntry("report", schedule.UTC().Hour(3), noop)

	if err := entry.Err(); err != nil {
		t.Fatal(err)
	}

	if entry.TimeoutValue() != 0 {
		t.Fatalf("default timeout = %v", entry.TimeoutValue())
	}
}

// TestEntryInvalidNameWinsOverOptions preserves first-error precedence: the
// name error is reported even when the options are invalid too.
func TestEntryInvalidNameWinsOverOptions(t *testing.T) {
	t.Parallel()

	entry := schedule.NewEntry("Bad", schedule.UTC().Hour(3), noop, {
		Timeout:     -time.Second,
		Description: "invalid name",
	})

	checkEntryInvalid(t, entry, schedule.ErrInvalidName)

	if entry.DescriptionValue() != "invalid name" {
		t.Fatalf("description = %q", entry.DescriptionValue())
	}
}

// TestEntryNilHandlerIsDomainError keeps nil execution functions as domain
// errors that name the problem and keep the other published settings.
func TestEntryNilHandlerIsDomainError(t *testing.T) {
	t.Parallel()

	entry := schedule.NewEntry("report", schedule.UTC().Hour(3), nil, {
		Description: "kept",
	})

	checkEntryInvalid(t, entry, schedule.ErrInvalidEntry)

	if !strings.Contains(entry.Err().Error(), "nil function") || entry.DescriptionValue() != "kept" {
		t.Fatalf("error = %v, description = %q", entry.Err(), entry.DescriptionValue())
	}
}

// TestEntryConstructionDoesNotRunHandler verifies that policy callbacks and
// the required execution function have separate roles during declaration.
func TestEntryConstructionDoesNotRunHandler(t *testing.T) {
	t.Parallel()

	entry := schedule.NewEntry("report", schedule.UTC().Hour(3), func(context.Context) error {
		t.Fatal("construction invoked handler")

		return nil
	})

	if err := entry.Err(); err != nil {
		t.Fatal(err)
	}
}

// TestEntryLaterLiteralReplacesFields permits a shared policy followed by a
// local override: only the fields the later literal sets are replaced.
func TestEntryLaterLiteralReplacesFields(t *testing.T) {
	t.Parallel()

	policy := schedule.EntryOptions{
		Timeout:     time.Minute,
		Description: "shared",
	}
	entry := schedule.NewEntry("report", schedule.UTC().Hour(3), noop, policy, {
		Timeout: time.Hour,
	})

	if err := entry.Err(); err != nil {
		t.Fatal(err)
	}

	if entry.TimeoutValue() != time.Hour || entry.DescriptionValue() != "shared" {
		t.Fatalf("timeout = %v, description = %q", entry.TimeoutValue(), entry.DescriptionValue())
	}
}

// TestEntryInvalidSpecWinsOverTimeout protects first-error precedence: an
// invalid timing declaration is reported before an invalid timeout.
func TestEntryInvalidSpecWinsOverTimeout(t *testing.T) {
	t.Parallel()

	entry := schedule.NewEntry("report", schedule.UTC().Hour(30), noop, {
		Timeout: -time.Second,
	})

	checkEntryInvalid(t, entry, schedule.ErrInvalidEntry)

	if !strings.Contains(entry.Err().Error(), "hour") {
		t.Fatalf("spec error lost: %v", entry.Err())
	}
}

// TestEntrySpecTransformationsRemainIndependent verifies that changing a local
// immutable Spec value cannot alter an entry that already captured it.
func TestEntrySpecTransformationsRemainIndependent(t *testing.T) {
	t.Parallel()

	spec := schedule.UTC().Hour(3)
	entry := schedule.NewEntry("report", spec, noop)

	spec = spec.Minute(30)

	if entry.Spec().Expression() != "0 3 * * *" || spec.Expression() != "30 3 * * *" {
		t.Fatalf("entry = %q, input = %q", entry.Spec().Expression(), spec.Expression())
	}
}

// TestEntrySpecFieldInputRemainsIndependent verifies caller-owned field slices
// are already captured by immutable Spec values before entry publication.
func TestEntrySpecFieldInputRemainsIndependent(t *testing.T) {
	t.Parallel()

	hours := []int{3, 4}
	entry := schedule.NewEntry("report", schedule.UTC().Hour(hours...), noop)

	hours[0] = 12

	if entry.Spec().Expression() != "0 3,4 * * *" {
		t.Fatalf("entry captured mutable input: %q", entry.Spec().Expression())
	}
}

// ExampleNewEntry checks declaration errors and observes the completed policy.
// The execution function is stored, not invoked by construction.
func ExampleNewEntry() {
	report := func(context.Context) error {
		return nil
	}

	entry := schedule.NewEntry("report", schedule.UTC().Hour(3), report, {
		Timeout: 10 * time.Second,
	})

	if err := entry.Err(); err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(entry.Name(), entry.Spec().Expression(), entry.TimeoutValue())
	// Output: report 0 3 * * * 10s
}
