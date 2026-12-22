package migrate

import (
	"context"
	"time"

	"arkoren.dev/core/event"
)

// MigrationEvent is the payload of [Applied] and [Failed].
type MigrationEvent struct {
	// ID is the migration identifier.
	ID string

	// Group is the migration group; empty for the application's own.
	Group string

	// Batch is the batch the migration was applied in.
	Batch int

	// Duration is how long the migration ran.
	Duration time.Duration

	// Err is the error that failed the migration; nil for [Applied].
	Err error
}

var (
	// Applied is published after [Migrator.Up] applies and records one
	// migration.
	Applied = event.NewTopic[MigrationEvent]("database.migration.applied")

	// Failed is published when applying a migration fails; the run stops
	// there.
	Failed = event.NewTopic[MigrationEvent]("database.migration.failed")
)

// emit reports the migration's actual completion, not merely its returned error.
// A confirmed commit followed by cleanup or hook failure publishes Applied with
// a nil payload error; incomplete work publishes Failed with the underlying error.
// The caller still stops the run on any error, including post-commit failures.
func (migrator *Migrator) emit(ctx context.Context, definition Definition, batch int, duration time.Duration, completed bool, err error) {
	payload := MigrationEvent{
		ID:       definition.ID(),
		Group:    definition.Group(),
		Batch:    batch,
		Duration: duration,
	}

	if !completed {
		payload.Err = err

		migrator.settings.Events.Emit(ctx, Failed, payload)

		return
	}

	migrator.settings.Events.Emit(ctx, Applied, payload)
}
