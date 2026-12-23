package migrate

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/database"
	"arkoren.dev/foundation/query"
)

// maxIDLength is the longest allowed migration id, in bytes.
const maxIDLength = 191

// Func performs one Go step of a migration, wrapped by [Run]. The context
// routes every facade operation onto the lock-owning physical session and, for
// transactional migrations, its current transaction. Always forward this
// context to database calls; a fresh context or direct Driver call bypasses the
// scope and can deadlock a one-connection pool. The context expires when its
// enclosing session or transaction callback ends; do not retain it or use it
// concurrently.
//
// Example:
//
//	step := func(ctx context.Context, db *database.Database) error {
//		_, err := db.Exec(ctx, query.Raw("UPDATE users SET active = TRUE"))
//		return err
//	}
//	_ = migrate.Run(step)
type Func = func(ctx context.Context, db *database.Database) error

// Step is one unit of work of a migration. It is satisfied by schema
// operations ([schema.Create], [schema.Alter] and the rest), queries
// ([query.Table]) and raw statements ([query.Raw]), and by [Run] for Go code.
//
// The migrator executes a step by compiling every statement of Statements for
// the database's dialect and running them in order with
// [database.Database.Exec], on the migration's session and, when it has one, its
// transaction. A construction error of the step, such as an invalid schema
// operation, comes back when its statement is compiled, so nothing of that step
// runs. A step that returns no statements, or a nil statement, fails the
// migration with [ErrInvalidMigration] before running anything of it.
//
// A type from another package can implement Step to contribute SQL: it can emit
// any statements, but it cannot run Go code or read results. Use [Run] for that.
// Statements is called when the migration runs, not when it is declared, so it
// must be cheap, deterministic and free of side effects.
//
// Example:
//
//	var createUsers = migrate.NewMigration("create-users", {
//		Steps: {
//			schema.Create("users", func(table *schema.Table) {
//				table.ID()
//			}),
//			query.Raw("UPDATE users SET active = TRUE"),
//		},
//	})
type Step interface {
	// Statements returns the statements to execute, in order.
	Statements() []query.Statementer
}

// runStep is the [Step] returned by [Run]. Its Statements are empty because
// the migrator recognizes it and calls fn instead.
type runStep struct {
	// fn is the Go code to run, nil when [Run] received nil.
	fn Func
}

// Statements returns nil: a Run step executes fn, not SQL.
func (runStep) Statements() []query.Statementer {
	return nil
}

// Run returns a step that calls fn with the migration's database and context.
// It runs in order with the SQL steps around it, on the same session and in the
// same transaction. fn is called when the migration is applied, never when it is
// declared. A nil fn is reported as a nil step by [NewMigration]; the error of
// fn fails the migration like a failed statement does.
//
// Example:
//
//	var backfill = migrate.NewMigration("backfill-slugs", {
//		Steps: {
//			query.Raw("ALTER TABLE posts ADD COLUMN slug TEXT"),
//			migrate.Run(func(ctx context.Context, db *database.Database) error {
//				_, err := db.Exec(ctx, query.Raw("UPDATE posts SET slug = LOWER(title)"))
//				return err
//			}),
//		},
//	})
func Run(fn Func) Step {
	return runStep{fn: fn}
}

// MigrationOptions configures [NewMigration]. Steps is required and every other
// field is optional. A later literal replaces the non-zero fields of an earlier
// one, a list whole (see [options.Merge]).
//
// Example:
//
//	var indexEmails = migrate.NewMigration("index-emails", {
//		Steps: {
//			query.Raw("CREATE INDEX CONCURRENTLY users_email ON users (email)"),
//		},
//		DisableTransaction: true,
//	})
type MigrationOptions struct {
	// Steps lists the steps that apply the migration, run in order: schema
	// operations, queries, raw statements and [Run] steps. It is required: an
	// omitted or empty list, and a nil step (including a [Run] of nil), is kept
	// as the definition's [Definition.Err], which names the position of the
	// offending step, and [Migrator.Add] rejects the definition with
	// [ErrInvalidMigration]. [NewMigration] copies the list; the steps
	// themselves and anything their functions capture are shared.
	Steps []Step

	// DisableTransaction runs the migration without a transaction of its own.
	// Its steps still use the lock-owning session, and still join a transaction
	// the caller already supplied. Without an enclosing transaction, a failure
	// can leave partial schema changes without a bookkeeping row, so the
	// migration must be safe to run again after deliberate recovery. Needed for
	// statements that cannot run in a transaction, such as PostgreSQL's
	// CREATE INDEX CONCURRENTLY.
	DisableTransaction bool

	// Only restricts the migration to the listed dialects. [Migrator.Add]
	// rejects the migration with [ErrInvalidMigration] when the migrator's
	// database uses another dialect: it never skips a migration silently, and it
	// fails before any SQL runs. Duplicates are removed. Nil, the default, means
	// every dialect. A list that is set but empty is an error rather than "every
	// dialect", so a computed list cannot lift the restriction by accident.
	//
	// Use it for a shipped migration that only makes sense on one dialect, such
	// as a PostgreSQL-only cache table. A migration whose logic differs per
	// dialect should not use Only; switch on [database.Database.Dialect] inside
	// a [Run] step instead.
	Only []query.Dialect

	// Description is free text for humans, returned by
	// [Definition.DescriptionValue]. It is not stored in the ledger.
	Description string
}

// Definition describes one immutable migration, published by [NewMigration].
// Its accessors never expose owned containers. Construction errors are retained
// for [Definition.Err] and rejected by [Migrator.Add] before SQL runs.
//
// Example:
//
//	definition := migrate.NewMigration("create-users", {
//		Steps: {
//			query.Raw("CREATE TABLE users (id INTEGER)"),
//		},
//	})
//	if err := definition.Err(); err != nil {
//		return err
//	}
type Definition struct {
	// id identifies the migration.
	id string

	// steps are the steps that apply the migration, in order.
	steps []Step

	// withoutTransaction disables the migration transaction.
	withoutTransaction bool

	// description is free text for humans.
	description string

	// dialects lists the dialects the migration may run on; nil means every
	// dialect.
	dialects []query.Dialect

	// group names the sequence the migration belongs to; empty is the
	// default group.
	group string

	// err is the first error found while building the definition.
	err error
}

// NewMigration publishes a definition with a stable bookkeeping id of 1-191
// printable UTF-8 bytes without whitespace. The steps that apply it are the
// required [MigrationOptions.Steps], so even a migration without other options
// takes one literal. Several literals are merged as [MigrationOptions] describes.
//
// Nothing is executed or compiled here. An invalid id, an empty or missing step
// list, an Only list that is set but empty, or a nil step (including a [Run] of
// nil) is kept as the definition's [Definition.Err], which names the position of
// the offending step, and [Migrator.Add] rejects the definition with
// [ErrInvalidMigration]. The step slice and the dialect list are copied; the
// steps themselves and anything their functions capture are shared.
//
// Example:
//
//	var addSlug = migrate.NewMigration("add-slug", {
//		Steps: {
//			schema.Alter("posts", func(table *schema.Table) {
//				table.String("slug", 255).Nullable()
//			}),
//			query.Raw("UPDATE posts SET slug = LOWER(title)"),
//		},
//	})
//
//	var indexEmails = migrate.NewMigration("index-emails", {
//		Steps: {
//			query.Raw("CREATE INDEX CONCURRENTLY users_email ON users (email)"),
//		},
//		DisableTransaction: true,
//		Only: {
//			query.Postgres,
//		},
//	})
func NewMigration(id string, layers ...MigrationOptions) Definition {
	settings := options.Merge(layers)

	definition := Definition{
		id:                 id,
		steps:              settings.Steps,
		withoutTransaction: settings.DisableTransaction,
		description:        settings.Description,
	}

	for _, dialect := range settings.Only {
		if !slices.Contains(definition.dialects, dialect) {
			definition.dialects = append(definition.dialects, dialect)
		}
	}

	switch {
	case !validID(id):
		definition.err = fmt.Errorf("%w: id %q must be 1-%d printable characters without white space",
			ErrInvalidMigration, id, maxIDLength)
	case slices.ContainsFunc(layers, hasEmptyOnly):
		definition.err = fmt.Errorf("%w: %s: Only is empty; omit it to allow every dialect", ErrInvalidMigration, id)
	case len(settings.Steps) == 0:
		definition.err = fmt.Errorf("%w: %s: no steps", ErrInvalidMigration, id)
	default:
		for index, step := range settings.Steps {
			if isNil(step) {
				definition.err = fmt.Errorf("%w: %s: step %d is nil", ErrInvalidMigration, id, index+1)

				break
			}
		}
	}

	return definition
}

// hasEmptyOnly reports whether layer sets Only to a list without dialects.
// [options.Merge] treats such a list as unset, so it is checked per layer.
func hasEmptyOnly(layer MigrationOptions) bool {
	return layer.Only != nil && len(layer.Only) == 0
}

// isNil reports whether step is missing: a nil interface or a [Run] of nil.
func isNil(step Step) bool {
	if step == nil {
		return true
	}

	run, ok := step.(runStep)

	return ok && run.fn == nil
}

// validID reports whether id is non-empty, short enough, printable, and free
// of white space.
func validID(id string) bool {
	if id == "" || len(id) > maxIDLength || !utf8.ValidString(id) {
		return false
	}

	for _, character := range id {
		if !unicode.IsPrint(character) || unicode.IsSpace(character) {
			return false
		}
	}

	return true
}

// ID returns the migration id.
func (definition Definition) ID() string {
	return definition.id
}

// DescriptionValue returns the description text.
func (definition Definition) DescriptionValue() string {
	return definition.description
}

// Dialects returns a copy of the dialects set by [MigrationOptions.Only], in the
// order given and without duplicates. Nil means the migration runs on every
// dialect. Changing the result does not affect the definition.
//
// Example:
//
//	definition := migrate.NewMigration("create-cache", {
//		Steps: {
//			query.Raw("CREATE TABLE cache (id INTEGER)"),
//		},
//		Only: {
//			query.Postgres,
//		},
//	})
//	dialects := definition.Dialects() // An independent, one-element slice.
func (definition Definition) Dialects() []query.Dialect {
	return slices.Clone(definition.dialects)
}

// Group returns the name of the group set by [MigrationGroup.Migrations], or
// the empty string for the default group.
func (definition Definition) Group() string {
	return definition.group
}

// Transactional reports whether the migration asks for a transaction. The
// dialect can still run it without one; see the package documentation.
func (definition Definition) Transactional() bool {
	return !definition.withoutTransaction
}

// Err returns the first error found while building the definition: an invalid
// id, an empty step list, a nil step or an invalid group. Nil means the
// definition can be added to a [Migrator].
func (definition Definition) Err() error {
	return definition.err
}

// MigrationGroup names an ordered sequence of migrations that a package
// ships. Out-of-order detection compares migrations only within one group,
// so a package release that adds a migration does not count as out of order
// against the application's own migrations. Create one with [NewGroup].
type MigrationGroup struct {
	// name is the group name.
	name string
}

// NewGroup returns a [MigrationGroup] called name. The name has the same rules
// as a migration id: 1-191 bytes, all printable and none white space. Any valid
// name works; Arkoren's own packages follow the repository's
// "arkoren.dev:<module>:<package>" convention, which this package does not
// enforce.
//
// Example:
//
//	func Migrations() []migrate.Definition {
//		return migrate.NewGroup("acme.users").Migrations(
//			migrate.NewMigration("create-users", {
//				Steps: {
//					query.Raw("CREATE TABLE users (id INTEGER)"),
//				},
//			}),
//		)
//	}
func NewGroup(name string) MigrationGroup {
	return MigrationGroup{name: name}
}

// Migrations returns copies of definitions that belong to the group, in the
// same order. Each copy's id becomes the group name, a slash, and the short id
// the package gave it, so a package writes stable step names
// ("create-users") and the group decides the full id ("acme.users/create-users")
// that [Definition.ID], [Migrator.Status], and [MigrationEvent] report.
//
// A definition becomes invalid, and [Migrator.Add] reports it as
// [ErrInvalidMigration], when the group name is invalid, when it already
// belongs to a group, when its short id contains a slash (which also rejects
// ids prefixed by hand), or when the combined id is longer than 191 bytes.
// Ungrouped ids may contain slashes.
func (group MigrationGroup) Migrations(definitions ...Definition) []Definition {
	grouped := make([]Definition, len(definitions))

	for index, definition := range definitions {
		switch {
		case definition.err != nil:
		case !validID(group.name):
			definition.err = fmt.Errorf("%w: %s: group %q must be 1-%d printable characters without white space",
				ErrInvalidMigration, definition.id, group.name, maxIDLength)
		case definition.group != "":
			definition.err = fmt.Errorf("%w: %s: already in group %q", ErrInvalidMigration, definition.id, definition.group)
		case strings.Contains(definition.id, "/"):
			definition.err = fmt.Errorf("%w: id %q in group %q must not contain %q: the group prefixes ids itself",
				ErrInvalidMigration, definition.id, group.name, "/")
		case len(group.name)+1+len(definition.id) > maxIDLength:
			definition.err = fmt.Errorf("%w: id %q in group %q is longer than %d bytes once prefixed",
				ErrInvalidMigration, definition.id, group.name, maxIDLength)
		default:
			definition.group = group.name
			definition.id = group.name + "/" + definition.id
		}

		grouped[index] = definition
	}

	return grouped
}
