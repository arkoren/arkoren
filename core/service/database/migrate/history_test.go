package migrate

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/service/database"
	"arkoren.dev/foundation/query"
)

// TestUpAppendedGroupMigrationDoesNotConflictWithApplicationHistory verifies
// interleaved groups have independent append-only sequences, not global order.
func TestUpAppendedGroupMigrationDoesNotConflictWithApplicationHistory(t *testing.T) {
	t.Parallel()

	state := &routingState{records: []record{{
		ID:    "package/first",
		Batch: 1,
	}, {
		ID:    "app",
		Batch: 1,
	}}}
	migrator := New(database.New(&routingDriver{state: state}), {
		OutOfOrder: OutOfOrderError,
	})

	if err := migrator.Add(NewGroup("package").Migrations(
		NewMigration("first", {
			Steps: {
				query.Raw("up-first"),
			},
		}),
		NewMigration("second", {
			Steps: {
				query.Raw("up-second"),
			},
		}),
	)...); err != nil {
		t.Fatal(err)
	}

	if err := migrator.Add(NewMigration("app", {
		Steps: {
			query.Raw("up-app"),
		},
	})); err != nil {
		t.Fatal(err)
	}

	if err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(state.calls, "transaction exec up-second") {
		t.Fatalf("Up calls = %v, want up-second", state.calls)
	}
}

// TestUpRejectsEarlierPendingMigrationWithinGroup verifies the error policy
// stops before executing any step, while Status exposes the same classification.
func TestUpRejectsEarlierPendingMigrationWithinGroup(t *testing.T) {
	t.Parallel()

	state := &routingState{records: []record{{
		ID:    "package/second",
		Batch: 1,
	}}}
	migrator := New(database.New(&routingDriver{state: state}), {
		OutOfOrder: OutOfOrderError,
	})

	if err := migrator.Add(NewGroup("package").Migrations(
		NewMigration("first", {
			Steps: {
				query.Raw("up-first"),
			},
		}),
		NewMigration("second", {
			Steps: {
				query.Raw("up-second"),
			},
		}),
	)...); err != nil {
		t.Fatal(err)
	}

	statuses, err := migrator.Status(t.Context())

	if err != nil {
		t.Fatal(err)
	}

	if !statuses[0].OutOfOrder || statuses[1].OutOfOrder {
		t.Fatalf("Status = %+v", statuses)
	}

	if err := migrator.Up(t.Context()); !errors.Is(err, ErrOutOfOrder) {
		t.Fatalf("Up = %v, want ErrOutOfOrder", err)
	}

	if slices.Contains(state.calls, "transaction exec up-first") {
		t.Fatal("out-of-order step executed")
	}
}

// TestUpRejectsUnknownOutOfOrderPolicy verifies a misspelled safety policy
// fails before acquiring a session or running the pending migration.
func TestUpRejectsUnknownOutOfOrderPolicy(t *testing.T) {
	t.Parallel()

	state := &routingState{}
	migrator := New(database.New(&routingDriver{state: state}), {
		OutOfOrder: "erorr",
	})

	if err := migrator.Add(NewMigration("pending", {
		Steps: {
			query.Raw("up-pending"),
		},
	})); err != nil {
		t.Fatal(err)
	}

	if err := migrator.Up(t.Context()); !errors.Is(err, ErrInvalidMigration) {
		t.Fatalf("Up = %v, want ErrInvalidMigration", err)
	}

	if state.sessions != 0 {
		t.Fatal("invalid policy acquired a session")
	}
}

// TestStatusRejectsUnknownOutOfOrderPolicy verifies inspection does not create
// a bookkeeping table when the supplied execution policy is invalid.
func TestStatusRejectsUnknownOutOfOrderPolicy(t *testing.T) {
	t.Parallel()

	state := &routingState{}
	migrator := New(database.New(&routingDriver{state: state}), {
		OutOfOrder: "unknown",
	})

	_, err := migrator.Status(t.Context())

	if !errors.Is(err, ErrInvalidMigration) || state.sessions != 0 {
		t.Fatalf("Status = %v, sessions = %d", err, state.sessions)
	}
}

// TestUpAfterUpgradeKeepsOldLedgerRowsApplied verifies an existing database
// reports nothing pending after the forward-only upgrade: rows written by the
// version that still had Down steps (plain and grouped ids, batch numbers and
// UTC timestamps) mark the same migrations as applied, no step runs again, and
// Status reports them in Add order with their batches.
func TestUpAfterUpgradeKeepsOldLedgerRowsApplied(t *testing.T) {
	t.Parallel()

	ranAt := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	state := &routingState{records: []record{
		{
			ID:    "acme.users/create-users",
			Batch: 1,
			RanAt: ranAt,
		},
		{
			ID:    "create-posts",
			Batch: 1,
			RanAt: ranAt,
		},
		{
			ID:    "add-slug",
			Batch: 2,
			RanAt: ranAt.Add(time.Hour),
		},
	}}
	migrator := New(database.New(&routingDriver{state: state}))

	if err := migrator.Add(append(NewGroup("acme.users").Migrations(NewMigration("create-users", {
		Steps: {
			query.Raw("up-users"),
		},
	})), NewMigration("create-posts", {
		Steps: {
			query.Raw("up-posts"),
		},
	}), NewMigration("add-slug", {
		Steps: {
			query.Raw("up-slug"),
			Run(func(context.Context, *database.Database) error {
				t.Error("an applied migration ran again")

				return nil
			}),
		},
	}))...); err != nil {
		t.Fatal(err)
	}

	if err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}

	for _, call := range state.calls {
		if strings.Contains(call, "up-") || strings.Contains(call, "INSERT") {
			t.Fatalf("Up ran work for applied migrations: %v", state.calls)
		}
	}

	statuses, err := migrator.Status(t.Context())

	if err != nil {
		t.Fatal(err)
	}

	want := []Status{
		{
			ID:    "acme.users/create-users",
			Group: "acme.users",
			Ran:   true,
			Batch: 1,
			RanAt: ranAt,
		},
		{
			ID:    "create-posts",
			Ran:   true,
			Batch: 1,
			RanAt: ranAt,
		},
		{
			ID:    "add-slug",
			Ran:   true,
			Batch: 2,
			RanAt: ranAt.Add(time.Hour),
		},
	}

	if !slices.Equal(statuses, want) {
		t.Fatalf("statuses = %+v, want %+v", statuses, want)
	}
}

// TestUpAfterUpgradeRecordsNextBatchAfterOldRows verifies a new migration is
// recorded in the batch after the highest old one, so history stays continuous.
func TestUpAfterUpgradeRecordsNextBatchAfterOldRows(t *testing.T) {
	t.Parallel()

	state := &routingState{records: []record{{
		ID:    "create-posts",
		Batch: 4,
		RanAt: time.Unix(1, 0).UTC(),
	}}}
	migrator := New(database.New(&routingDriver{state: state}))

	if err := migrator.Add(NewMigration("create-posts", {
		Steps: {
			query.Raw("up-posts"),
		},
	}), NewMigration("add-slug", {
		Steps: {
			query.Raw("up-slug"),
		},
	})); err != nil {
		t.Fatal(err)
	}

	if err := migrator.Up(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(state.calls, "transaction exec up-slug") || slices.Contains(state.calls, "transaction exec up-posts") {
		t.Fatalf("calls = %v", state.calls)
	}

	// The ledger row has the same SQL the version with Down steps wrote.
	const oldInsert = `transaction exec INSERT INTO "arkoren_migrations" ("batch", "id", "ran_at") VALUES (?, ?, ?)`

	if !slices.Contains(state.calls, oldInsert) {
		t.Fatalf("no ledger insert like the old version's: %v", state.calls)
	}
}
