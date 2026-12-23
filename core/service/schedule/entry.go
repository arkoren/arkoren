package schedule

import (
	"context"
	"fmt"
	"time"

	"arkoren.dev/core/internal/name"
	"arkoren.dev/core/options"
)

// Entry is an immutable named function that runs on a [Spec]. Construct it
// with [NewEntry]; its first declaration error is reported by [Entry.Err].
//
// Example:
//
//	entry := NewEntry("report", UTC().Hour(3), func(context.Context) error {
//		return nil
//	})
//	if err := entry.Err(); err != nil {
//		panic(err)
//	}
type Entry struct {
	// name identifies the entry.
	name string

	// fn is the function to run.
	fn func(context.Context) error

	// spec says when the entry runs.
	spec Spec

	// withoutOverlapping asks the driver not to start a run while the previous
	// run is still going.
	withoutOverlapping bool

	// timeout bounds one run. Zero means no limit.
	timeout time.Duration

	// description is free text for humans.
	description string

	// err is the first error found while building the entry.
	err error
}

// EntryOptions configures [NewEntry]. Every field is optional and its zero value
// is the default. A later literal replaces the non-zero fields of an earlier
// one (see [options.Merge]), so a shared policy can be refined per entry.
//
// Example:
//
//	entry := schedule.NewEntry("report", schedule.UTC().Hour(3), report, {
//		DisableOverlap: true,
//		Timeout:        time.Hour,
//	})
type EntryOptions struct {
	// DisableOverlap asks the driver not to start a run while the previous run
	// of the entry is still going. Overlap is allowed by default. Coordination
	// belongs to the driver; manual RunNow execution bypasses it.
	DisableOverlap bool

	// Timeout bounds one run. Zero, the default, means no limit; a negative
	// duration makes [Entry.Err] report [ErrInvalidEntry].
	// Cancellation is cooperative: a function must observe its context to stop.
	// Drivers can detach scheduled execution from runner cancellation while
	// draining. A positive timeout then remains an independent execution
	// deadline; zero does not impose a shutdown drain bound. RunNow retains
	// caller cancellation.
	Timeout time.Duration

	// Description is free text for people. It has no execution semantics. The
	// default is empty.
	Description string
}

// NewEntry creates an entry called entryName that runs fn when when says so.
// The name has 1-64 lowercase letters, digits, or hyphens, and does not start
// or end with a hyphen. When is required: there is no default schedule, and the
// zero [Spec] is invalid. Build it with the timing helpers such as [Daily],
// [Cron] or [UTC].
//
// Nothing panics. The first invalid input, in the order name, nil fn, when,
// timeout, is kept and reported by [Entry.Err] and [Scheduler.Add]: a bad name
// as [ErrInvalidName], everything else as [ErrInvalidEntry]. The optional layers
// are merged in order, later non-zero fields winning (see [EntryOptions]).
// Publication copies settings, not fn or its captures.
//
// Example:
//
//	report := func(context.Context) error {
//		return nil
//	}
//
//	entry := NewEntry("report", UTC().Hour(3), report, {
//		Timeout: time.Hour,
//	})
//	if err := entry.Err(); err != nil {
//		panic(err)
//	}
func NewEntry(entryName string, when Spec, fn func(context.Context) error, layers ...EntryOptions) Entry {
	settings := options.Merge(layers)

	entry := Entry{
		name:               entryName,
		fn:                 fn,
		spec:               when,
		withoutOverlapping: settings.DisableOverlap,
		timeout:            settings.Timeout,
		description:        settings.Description,
	}

	nameErr := name.Identifier(entryName)
	specErr := when.Err()

	switch {
	case nameErr != nil:
		entry.err = fmt.Errorf("%w: entry name: %w", ErrInvalidName, nameErr)
	case fn == nil:
		entry.err = fmt.Errorf("%w: %s: nil function", ErrInvalidEntry, entryName)
	case specErr != nil:
		entry.err = fmt.Errorf("%s: %w", entryName, specErr)
	case settings.Timeout < 0:
		entry.err = fmt.Errorf("%w: %s: negative timeout %s", ErrInvalidEntry, entryName, settings.Timeout)
	}

	entry.err = entry.Err()

	return entry
}

// Name returns the entry name.
// The identity remains unchanged after registration or execution.
//
//	for _, entry := range scheduler.Entries() {
//		fmt.Println(entry.Name())
//	}
func (entry Entry) Name() string {
	return entry.name
}

// Spec returns the spec that says when the entry runs.
// Transformations of the returned immutable value do not edit the entry.
//
//	for _, entry := range scheduler.Entries() {
//		fmt.Println(entry.Spec().Expression())
//	}
func (entry Entry) Spec() Spec {
	return entry.spec
}

// Overlapping reports whether a run may start while the previous run is
// still going. It is true unless [EntryOptions.DisableOverlap] was set.
// Coordination belongs to the driver; manual RunNow execution bypasses it.
//
//	for _, entry := range scheduler.Entries() {
//		fmt.Println(entry.Name(), entry.Overlapping())
//	}
func (entry Entry) Overlapping() bool {
	return !entry.withoutOverlapping
}

// TimeoutValue returns the bound on one run, or zero for no limit.
// It reports the configured cooperative deadline, not a forced termination.
//
//	for _, entry := range scheduler.Entries() {
//		fmt.Println(entry.Name(), entry.TimeoutValue())
//	}
func (entry Entry) TimeoutValue() time.Duration {
	return entry.timeout
}

// DescriptionValue returns the description of the entry.
// Empty text is valid and has no execution semantics.
//
//	for _, entry := range scheduler.Entries() {
//		fmt.Println(entry.DescriptionValue())
//	}
func (entry Entry) DescriptionValue() string {
	return entry.description
}

// Next returns the first run time strictly after the given time, or the zero
// time when the entry is invalid or nothing matches within five years.
//
//	after := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
//	for _, entry := range scheduler.Entries() {
//		fmt.Println(entry.Next(after))
//	}
func (entry Entry) Next(after time.Time) time.Time {
	if entry.Err() != nil {
		return time.Time{}
	}

	return entry.spec.Next(after)
}

// Err returns the first error found while building the entry, or nil. A bad
// name wraps [ErrInvalidName]; a nil function, a bad spec or timeout, and a
// missing spec wrap [ErrInvalidEntry]. An entry without a spec is invalid.
//
//	entry := schedule.NewEntry("report", schedule.UTC().Hour(3), nil)
//	if err := entry.Err(); err != nil {
//		fmt.Println(errors.Is(err, schedule.ErrInvalidEntry))
//	}
func (entry Entry) Err() error {
	if entry.err != nil {
		return entry.err
	}

	if entry.spec.Location() == nil {
		return fmt.Errorf("%w: %s: spec is required", ErrInvalidEntry, entry.name)
	}

	return entry.spec.Err()
}
