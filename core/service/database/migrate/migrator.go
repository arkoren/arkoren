package migrate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/database"
	"arkoren.dev/foundation/query"
)

// Status describes one migration for [Migrator.Status].
type Status struct {
	// ID is the migration id.
	ID string

	// Group is the migration's group, or the empty string for the default
	// group and for a Missing migration.
	Group string

	// Ran reports whether the migration is recorded as applied.
	Ran bool

	// Batch is the batch that applied the migration, or zero.
	Batch int

	// RanAt is when the migration was applied, in UTC, or zero.
	RanAt time.Time

	// OutOfOrder marks a pending migration that precedes an applied one of
	// the same group.
	OutOfOrder bool

	// Missing marks a recorded migration that is not added to the migrator.
	Missing bool
}

// Migrator applies migrations to a database. Create one with [New].
type Migrator struct {
	// db is the database that migrations run on.
	db *database.Database

	// settings holds the merged construction options with defaults applied.
	settings Options

	// mu guards migrations.
	mu sync.Mutex

	// migrations holds the added definitions in Add order.
	migrations []Definition
}

// New creates a Migrator for db. It performs no I/O: the bookkeeping table is
// created, and the lock taken, by the first [Migrator.Up] or [Migrator.Status].
// Several literals are merged as [options.Merge] describes. The logger and event
// bus are shared, not copied.
//
// Example:
//
//	migrator := migrate.New(db, {
//		LockTimeout: time.Minute,
//	})
func New(db *database.Database, layers ...Options) *Migrator {
	settings := options.Merge(layers)

	settings.Logger = cmp.Or(settings.Logger, slog.Default())
	settings.Table = cmp.Or(settings.Table, defaultTable)
	settings.LockName = cmp.Or(settings.LockName, defaultLockName)
	settings.LockTimeout = cmp.Or(settings.LockTimeout, defaultLockTimeout)
	settings.OutOfOrder = cmp.Or(settings.OutOfOrder, OutOfOrderWarn)

	return &Migrator{db: db, settings: settings}
}

// Database returns the database the migrator runs on.
func (migrator *Migrator) Database() *database.Database {
	return migrator.db
}

// Add registers migrations in order. Add order is run order. It adds all of
// them or none. It returns [ErrInvalidMigration] for an invalid definition and
// [ErrDuplicateID] for an id that is already added. A definition restricted
// by [MigrationOptions.Only] to dialects that exclude the database's dialect is
// invalid: Add reports it as [ErrInvalidMigration] naming the id, the allowed
// dialects, and the database dialect, before anything is registered or run.
func (migrator *Migrator) Add(migrations ...Definition) error {
	migrator.mu.Lock()
	defer migrator.mu.Unlock()

	dialect := migrator.db.Dialect()
	seen := map[string]bool{}

	for _, migration := range migrations {
		if err := migration.Err(); err != nil {
			return fmt.Errorf("add migration: %w", err)
		}

		dialects := migration.Dialects()

		if dialects != nil && !slices.Contains(dialects, dialect) {
			return fmt.Errorf("add migration %s: %w: only for %v, database is %s",
				migration.ID(), ErrInvalidMigration, dialects, dialect)
		}

		taken := seen[migration.ID()] || slices.ContainsFunc(migrator.migrations, func(other Definition) bool {
			return other.ID() == migration.ID()
		})

		if taken {
			return fmt.Errorf("add migration %s: %w", migration.ID(), ErrDuplicateID)
		}

		seen[migration.ID()] = true
	}

	migrator.migrations = append(migrator.migrations, migrations...)

	return nil
}

// registered returns a copy of the added definitions.
func (migrator *Migrator) registered() []Definition {
	migrator.mu.Lock()
	defer migrator.mu.Unlock()

	return slices.Clone(migrator.migrations)
}

// Up applies pending migrations in Add order while retaining the lock-owning
// physical session. It stops at the first failure without reconnecting or
// replaying work; earlier migration commits stay recorded. Each transactional
// migration commits separately unless ctx already carries an outer transaction.
// See [Options.OutOfOrder] for pending migrations preceding applied ones.
// MySQL verifies canonical binary ledger storage before history or callbacks;
// unsupported layouts return ErrInvalidMigration without automatic conversion.
//
// Example:
//
//	err := migrator.Up(ctx)
//	if err != nil {
//		return err // Inspect the cause; never blindly replay nontransactional work.
//	}
func (migrator *Migrator) Up(ctx context.Context) error {
	definitions := migrator.registered()

	return migrator.locked(ctx, func(ctx context.Context, history ledger, records []record) error {
		applied := map[string]bool{}
		batch := 0

		for _, existing := range records {
			applied[existing.ID] = true
			batch = max(batch, existing.Batch)
		}

		batch++

		late := lateMigrations(definitions, applied)

		var pending, outOfOrder []Definition

		for index, definition := range definitions {
			if applied[definition.ID()] {
				continue
			}

			pending = append(pending, definition)

			if late[index] {
				outOfOrder = append(outOfOrder, definition)
			}
		}

		if err := migrator.checkOutOfOrder(ctx, outOfOrder); err != nil {
			return err
		}

		for _, definition := range pending {
			startedAt := time.Now()

			completed, err := migrator.runUp(ctx, history, definition, batch)
			migrator.emit(ctx, definition, batch, time.Since(startedAt), completed, err)

			if err != nil {
				return err
			}

			migrator.settings.Logger.InfoContext(ctx, "migration applied",
				slog.String("id", definition.ID()), slog.Duration("duration", time.Since(startedAt)))
		}

		return nil
	})
}

// inTransaction runs fn in a child transaction on the pinned session when DDL
// is transactional and the definition requests it. completed distinguishes a
// successful body and confirmed commit with post-commit errors from a rolled-back
// body that itself returned [database.ErrAfterCommit]. A caller's outer transaction
// controls final commit; otherwise each migration commits independently.
func (migrator *Migrator) inTransaction(ctx context.Context, definition Definition, fn func(context.Context) error) (bool, error) {
	if !definition.Transactional() || !migrator.db.Dialect().TransactionalDDL() {
		err := fn(ctx)

		return err == nil, err
	}

	bodyCompleted := false

	err := migrator.db.WithTransaction(ctx, func(ctx context.Context) error {
		err := fn(ctx)

		bodyCompleted = err == nil

		return err
	})

	return err == nil || bodyCompleted && errors.Is(err, database.ErrAfterCommit), err
}

// runSteps runs steps in order with the scoped context and wraps failures with
// their step number. Cancellation prevents invoking subsequent steps, including
// [Run] steps that would otherwise do no SQL and ignore cancellation.
func runSteps(ctx context.Context, db *database.Database, steps []Step) error {
	for index, step := range steps {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("step %d: %w", index+1, err)
		}

		var err error

		if run, ok := step.(runStep); ok {
			err = run.fn(ctx, db)
		} else {
			err = execStatements(ctx, db, step.Statements())
		}

		if err != nil {
			return fmt.Errorf("step %d: %w", index+1, err)
		}
	}

	return nil
}

// execStatements executes statements in order with [database.Database.Exec].
// It rejects an empty list or a nil statement before running any of them, and
// wraps a failure as "statement N: ..." with N counted from 1. A schema
// operation that failed to construct returns its error from its first statement,
// so nothing of it runs. On a dialect without transactional DDL, a failure part
// way leaves the earlier statements applied.
func execStatements(ctx context.Context, db *database.Database, statements []query.Statementer) error {
	if len(statements) == 0 {
		return fmt.Errorf("%w: step has no statements", ErrInvalidMigration)
	}

	for index, statement := range statements {
		if statement == nil {
			return fmt.Errorf("%w: statement %d is nil", ErrInvalidMigration, index+1)
		}
	}

	for index, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			return fmt.Errorf("statement %d: %w", index+1, err)
		}
	}

	return nil
}

// runUp applies one migration and records it on the scoped executor. completed
// remains true after confirmed commit even if hooks or commit cleanup fail, so
// the caller can publish the actual outcome while still stopping on the error.
func (migrator *Migrator) runUp(ctx context.Context, history ledger, definition Definition, batch int) (bool, error) {
	completed, err := migrator.inTransaction(ctx, definition, func(ctx context.Context) error {
		if err := runSteps(ctx, migrator.db, definition.steps); err != nil {
			return err
		}

		return history.insert(ctx, definition.ID(), batch)
	})

	if err != nil {
		return completed, fmt.Errorf("migrate up %s: %w", definition.ID(), err)
	}

	return completed, nil
}

// Status lists the registered migrations in Add order, then recorded
// migrations that are not registered, marked Missing.
// Like [Migrator.Up], it takes the migration lock and creates the
// bookkeeping table when it does not exist, so it writes to a fresh database.
// Both preparation and history reads use the lock-owning session. Acquisition,
// session loss, or cleanup failures return a nil result rather than a snapshot
// whose protected scope did not complete successfully.
// On MySQL this also verifies canonical binary ledger storage. An unsupported
// or unverifiable existing table returns nil and an error, never an ALTER.
//
// Example:
//
//	statuses, err := migrator.Status(ctx)
//	if err != nil {
//		return err
//	}
//	for _, status := range statuses {
//		fmt.Println(status.ID, status.Ran)
//	}
func (migrator *Migrator) Status(ctx context.Context) ([]Status, error) {
	definitions := migrator.registered()

	var statuses []Status

	err := migrator.locked(ctx, func(_ context.Context, _ ledger, records []record) error {
		orderStatusHistory(records)

		byID := map[string]record{}
		applied := map[string]bool{}

		for _, existing := range records {
			byID[existing.ID] = existing
			applied[existing.ID] = true
		}

		late := lateMigrations(definitions, applied)

		known := map[string]bool{}

		for index, definition := range definitions {
			known[definition.ID()] = true

			existing, ran := byID[definition.ID()]
			statuses = append(statuses, Status{
				ID:         definition.ID(),
				Group:      definition.Group(),
				Ran:        ran,
				Batch:      existing.Batch,
				RanAt:      parseTime(existing.RanAt),
				OutOfOrder: late[index],
			})
		}

		for _, existing := range records {
			if !known[existing.ID] {
				statuses = append(statuses, Status{
					ID: existing.ID, Ran: true, Batch: existing.Batch,
					RanAt: parseTime(existing.RanAt), Missing: true,
				})
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return statuses, nil
}
