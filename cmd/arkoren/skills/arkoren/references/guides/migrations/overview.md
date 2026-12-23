---
title: Overview
description: Define, register, apply, inspect, and test schema or data changes that only move forward.
summary:
  - Define ordered schema and data steps with stable migration identities.
  - Register changes, apply pending work, and inspect recorded history.
  - Correct a change with a new migration and package independent migration sequences.
order: 10
---

# Overview

A migration is a named, ordered change to your database schema or data. The
migrator executes its steps and records completion in a bookkeeping table, so
later runs can identify pending work. Your application owns registration and
execution; constructing a database driver does not run migrations.

Assume an already configured `db` from [Database Drivers](../database/drivers.md).
Import `arkoren.dev/core/service/database/migrate`,
`arkoren.dev/foundation/query/schema`, and `arkoren.dev/foundation/query` where used.

## Defining Changes

To introduce a `users` table, first describe the table:

```go
users := schema.Create("users", func(table *schema.Table) {
	table.ID()
	table.String("email", 255).Unique()
})
```

This prepares a [schema operation](schema-builder.md), not a database call.
Attach it to a stable migration identity. A migration is an ID and a
`Steps` list in an options literal, run in order:

```go
createUsers := migrate.NewMigration("create-users", {
	Steps: {users},
})
```

A step is anything that supplies SQL statements: a schema operation, a query, a
raw statement, or `migrate.Run` for Go code. The list must not be empty. Migrations
only move forward: there is no down step and no rollback. To undo a change, add a
new migration that reverses it, after reviewing the data it would destroy.
Definition construction is synchronous and performs no SQL.

An ID is 1–191 printable UTF-8 bytes with no whitespace. Prefer a short change
name such as `add-users-email-index`; numeric or date prefixes do not control
execution order. Never rename a recorded ID: the new name becomes pending and
the old name becomes missing. Keep definitions append-only and preserve their
relative order after application. Do not edit an applied definition to change
existing databases: add a new migration instead.

## Migration Steps

Schema operations and queries are steps as they are. Raw SQL goes in
`query.Raw`. Steps run in written order. For example, a data change can
normalize existing values:

```go
normalizeEmails := migrate.NewMigration("normalize-user-emails", {
	Steps: {query.Raw("UPDATE users SET email = LOWER(email)")},
})
```

This example assumes case normalization is an approved application
rule and existing uniqueness constraints permit the result. Test on representative
data before deployment; a SQL expression is not a substitute for deciding data policy.

For logic that needs the current dialect or several facade calls, use
`migrate.Run` with a function. With imports `context` and
`arkoren.dev/core/service/database`:

```go
lowerEmails := migrate.NewMigration("lower-user-emails", {
	Steps: {
		migrate.Run(func(ctx context.Context, db *database.Database) error {
			_, err := db.Exec(ctx, query.Raw("UPDATE users SET email = LOWER(email)"))

			return err
		}),
	},
})
```

Always forward the supplied context: it carries the migration's retained session
and any active transaction. A fresh context or direct `db.Driver()` call bypasses
the lock-owning connection and can deadlock a one-connection pool. Do not retain
the context or use it concurrently. Close streaming cursors before later
statements or boundaries.

A failing step reports its position. An empty step list, a nil step and an invalid
ID are kept in the definition's `Err()`, and `Add` rejects the definition with
`ErrInvalidMigration`. A construction error of a schema operation is found when
its statements are compiled, before any statement of that step runs;
dialect-specific failures occur during compilation.

Set `Only` beside `Steps` when the entire migration is intended for one
dialect. `Add` rejects the migration on another dialect rather than silently
skipping it, and rejects a list that is set but empty:

```go
indexEmails := migrate.NewMigration("index-users-email", {
	Steps:              {query.Raw("CREATE INDEX CONCURRENTLY users_email ON users (email)")},
	DisableTransaction: true,
	Only:               {query.Postgres},
})
```

`DisableTransaction` suits statements that cannot run in a transaction; read
[Commit Boundaries](deployment.md#commit-boundaries) first. For a change with
different implementations per dialect, leave `Only` out and switch on
`db.Dialect()` inside a `migrate.Run` step.

## Applying Changes

Create a migrator and register definitions in dependency order:

```go
migrator := migrate.New(db)
err := migrator.Add(createUsers, normalizeEmails)
```

`New` performs no I/O and takes an optional `migrate.Options` literal for the
ledger table, lock name, lock timeout, out-of-order policy, logger and event bus.
`Add` registers all supplied definitions or none; invalid
definitions and duplicate IDs return `migrate.ErrInvalidMigration` and
`migrate.ErrDuplicateID`. After handling registration errors, apply pending work:

```go
err := migrator.Up(ctx)
```

`Up` takes a named lock, prepares the bookkeeping table, reads history, and runs
pending definitions in `Add` order. The default table and lock name are both
`arkoren_migrations`. A successful run records completed migrations in one new
batch; another run skips recorded IDs. Each migration commits independently
when transactional DDL is supported. There is no operation-wide rollback:
earlier commits survive a later failure. Read [Deployment](deployment.md) before
using this in production or running nontransactional changes.

## Inspecting History

To compare registered definitions with recorded completion:

```go
statuses, err := migrator.Status(ctx)
```

The result lists registered definitions in `Add` order, then recorded but
unregistered IDs with `Missing`. Each entry includes `ID`, `Group`, `Ran`,
`Batch`, `RanAt`, and `OutOfOrder`. Status takes the same lock and creates the
ledger on a fresh database: it is not a read-only connection probe or a dry run.
An acquisition, session, inspection, or cleanup failure returns nil rather than
an unprotected partial snapshot.

## Package Migrations

A reusable package can return definitions in its own group:

```go
definitions := migrate.NewGroup("acme.users").Migrations(createUsers)
err := migrator.Add(definitions...)
```

The group prefixes short IDs, producing `acme.users/create-users`. Grouped short
IDs cannot contain `/`, and the complete ID must still fit 191 bytes. Definitions
already assigned to a group cannot be grouped again. Each group is an independent
append-only sequence for out-of-order checks, while overall `Add` order remains
run order. Add package migrations before application changes that use their tables.

Test definitions against each supported real database engine: apply to an empty
database, rerun to check recorded work is skipped, and verify schema and data.
Also exercise failure halfway through
nontransactional work; a successful clean install does not establish safe recovery.

For definitions, steps, and execution, see the
[`migrate` API reference](https://pkg.go.dev/arkoren.dev/core/service/database/migrate).
