package migrate_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"arkoren.dev/core/service/database"
	"arkoren.dev/core/service/database/migrate"
	"arkoren.dev/foundation/query"
	"arkoren.dev/foundation/query/schema"
)

// fakeDriver records executed SQL and fails on demand.
type fakeDriver struct {
	// executed holds the SQL statements in order.
	executed []string

	// failOn makes Exec fail for the statement with this 1-based position.
	failOn int

	// dialect is the dialect Dialect reports.
	dialect query.Dialect

	// failContaining makes Exec fail for any statement containing this text.
	failContaining string
}

// errFake marks the configured statement failure in migration tests.
var errFake = errors.New("fake failure")

// Exec records statements and fails at the configured execution number.
func (driver *fakeDriver) Exec(_ context.Context, statement string, _ ...any) (int64, error) {
	driver.executed = append(driver.executed, statement)

	if driver.failOn == len(driver.executed) {
		return 0, errFake
	}

	if driver.failContaining != "" && strings.Contains(statement, driver.failContaining) {
		return 0, errFake
	}

	return 1, nil
}

// Select accepts reads without populating the destination.
func (*fakeDriver) Select(context.Context, string, any, ...any) error {
	return nil
}

// Query returns the fixed failure because declaration tests do not use cursors.
func (*fakeDriver) Query(context.Context, string, ...any) (database.Rows, error) {
	return nil, errFake
}

// Dialect returns the dialect configured for statement rendering.
func (driver *fakeDriver) Dialect() query.Dialect {
	return driver.dialect
}

// Find accepts single-row reads without populating the destination.
func (*fakeDriver) Find(context.Context, string, any, ...any) error {
	return nil
}

// WithTransaction runs fn on the same recording driver, like a transaction that
// always commits.
func (driver *fakeDriver) WithTransaction(_ context.Context, fn func(database.Driver) error) error {
	return fn(driver)
}

// WithSession invokes fn with the same recording driver and dialect. This
// bridge adds no migration behavior; real drivers own physical sessions.
func (driver *fakeDriver) WithSession(_ context.Context, fn func(database.Driver) error) error {
	return fn(driver)
}

// Lock returns a successful no-op unlock callback.
func (*fakeDriver) Lock(context.Context, string) (func(context.Context) error, error) {
	return func(context.Context) error {
		return nil
	}, nil
}

// TryLock reports acquisition and returns a successful no-op unlock callback.
func (*fakeDriver) TryLock(context.Context, string) (func(context.Context) error, bool, error) {
	return func(context.Context) error {
		return nil
	}, true, nil
}

// noop supplies a successful migration step for declaration validation.
func noop(context.Context, *database.Database) error {
	return nil
}

// requireInvalid fails t unless the definition reports ErrInvalidMigration.
func requireInvalid(t *testing.T, definition migrate.Definition) {
	t.Helper()

	if err := definition.Err(); !errors.Is(err, migrate.ErrInvalidMigration) {
		t.Fatalf("Err() = %v, want ErrInvalidMigration", err)
	}
}

// TestMigrationRejectsEmptyID verifies an identity is required before registration.
func TestMigrationRejectsEmptyID(t *testing.T) {
	t.Parallel()

	requireInvalid(t, migrate.NewMigration("", {
		Steps: {
			migrate.Run(noop),
		},
	}))
}

// TestMigrationRejectsLongID verifies identities exceeding the storage limit fail.
func TestMigrationRejectsLongID(t *testing.T) {
	t.Parallel()

	requireInvalid(t, migrate.NewMigration(strings.Repeat("a", 192), {
		Steps: {
			migrate.Run(noop),
		},
	}))
}

// TestMigrationAcceptsMaxLengthID checks the inclusive identity length boundary.
func TestMigrationAcceptsMaxLengthID(t *testing.T) {
	t.Parallel()

	if err := migrate.NewMigration(strings.Repeat("a", 191), {
		Steps: {
			migrate.Run(noop),
		},
	}).Err(); err != nil {
		t.Fatal(err)
	}
}

// TestMigrationRejectsWhitespaceID verifies spaces cannot enter migration identities.
func TestMigrationRejectsWhitespaceID(t *testing.T) {
	t.Parallel()

	requireInvalid(t, migrate.NewMigration("a b", {
		Steps: {
			migrate.Run(noop),
		},
	}))
}

// TestMigrationRejectsControlCharacterID verifies non-printing identities fail validation.
func TestMigrationRejectsControlCharacterID(t *testing.T) {
	t.Parallel()

	requireInvalid(t, migrate.NewMigration("a\x00b", {
		Steps: {
			migrate.Run(noop),
		},
	}))
}

// TestMigrationKeepsFirstError verifies later settings cannot erase an invalid identity.
func TestMigrationKeepsFirstError(t *testing.T) {
	t.Parallel()

	definition := migrate.NewMigration("", {
		Steps: {
			migrate.Run(noop),
		},
	})

	if !strings.Contains(definition.Err().Error(), "id") {
		t.Fatalf("Err() = %v", definition.Err())
	}
}

// TestDefinitionAccessors checks published identity, description, and execution policy.
func TestDefinitionAccessors(t *testing.T) {
	t.Parallel()

	definition := migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
		Description: "text",
	})

	if definition.ID() != "a" || definition.DescriptionValue() != "text" || !definition.Transactional() {
		t.Fatalf("unexpected accessors for %+v", definition)
	}
}

// TestDefinitionWithoutTransactionClearsTransactional checks the explicit transaction opt-out.
func TestDefinitionWithoutTransactionClearsTransactional(t *testing.T) {
	t.Parallel()

	if migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
		DisableTransaction: true,
	}).Transactional() {
		t.Fatal("Transactional() = true")
	}
}

// TestAddRejectsInvalidDefinitionAndAddsNone verifies registration is atomic on validation failure.
func TestAddRejectsInvalidDefinitionAndAddsNone(t *testing.T) {
	t.Parallel()

	migrator := migrate.New(database.New(&fakeDriver{}))

	err := migrator.Add(migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
	}), migrate.NewMigration("b", {
		Steps: nil,
	}))

	if !errors.Is(err, migrate.ErrInvalidMigration) {
		t.Fatalf("Add() = %v", err)
	}

	if err := migrator.Add(migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
	})); err != nil {
		t.Fatalf("a was added despite failure: %v", err)
	}
}

// TestAddRejectsDuplicateInSameCall checks duplicate detection within one registration batch.
func TestAddRejectsDuplicateInSameCall(t *testing.T) {
	t.Parallel()

	migrator := migrate.New(database.New(&fakeDriver{}))

	err := migrator.Add(migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
	}), migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
	}))

	if !errors.Is(err, migrate.ErrDuplicateID) {
		t.Fatalf("Add() = %v", err)
	}
}

// TestAddRejectsDuplicateOfEarlierCall checks duplicate detection against existing registrations.
func TestAddRejectsDuplicateOfEarlierCall(t *testing.T) {
	t.Parallel()

	migrator := migrate.New(database.New(&fakeDriver{}))

	if err := migrator.Add(migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
	})); err != nil {
		t.Fatal(err)
	}

	if err := migrator.Add(migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
	})); !errors.Is(err, migrate.ErrDuplicateID) {
		t.Fatalf("Add() = %v", err)
	}
}

// TestMigratorDatabaseReturnsDatabase verifies the original facade remains accessible.
func TestMigratorDatabaseReturnsDatabase(t *testing.T) {
	t.Parallel()

	db := database.New(&fakeDriver{})

	if migrate.New(db).Database() != db {
		t.Fatal("Database() mismatch")
	}
}

// TestUpRejectsInvalidTableName checks bookkeeping identifiers before SQL execution.
func TestUpRejectsInvalidTableName(t *testing.T) {
	t.Parallel()

	migrator := migrate.New(database.New(&fakeDriver{}), {
		Table: "bad name;",
	})

	if err := migrator.Up(context.Background()); !errors.Is(err, migrate.ErrInvalidMigration) {
		t.Fatalf("err = %v", err)
	}
}

// TestGroupPrefixesIDs verifies grouped migrations receive stable qualified identities.
func TestGroupPrefixesIDs(t *testing.T) {
	t.Parallel()

	definitions := migrate.NewGroup("acme.users").Migrations(
		migrate.NewMigration("create-users", {
			Steps: {
				migrate.Run(noop),
			},
		}),
		migrate.NewMigration("add-email-index", {
			Steps: {
				migrate.Run(noop),
			},
		}),
	)

	if len(definitions) != 2 || definitions[0].Group() != "acme.users" || definitions[1].Group() != "acme.users" {
		t.Fatalf("definitions = %+v", definitions)
	}

	if definitions[0].ID() != "acme.users/create-users" || definitions[1].ID() != "acme.users/add-email-index" {
		t.Fatalf("ids = %q, %q", definitions[0].ID(), definitions[1].ID())
	}

	if err := definitions[0].Err(); err != nil {
		t.Fatal(err)
	}
}

// TestGroupRejectsSlashInID checks group qualification cannot be confused with an existing prefix.
func TestGroupRejectsSlashInID(t *testing.T) {
	t.Parallel()

	requireInvalid(t, migrate.NewGroup("acme.users").Migrations(migrate.NewMigration("acme.users/create-users", {
		Steps: {
			migrate.Run(noop),
		},
	}))[0])
}

// TestGroupRejectsTooLongID verifies the group prefix counts toward the identity limit.
func TestGroupRejectsTooLongID(t *testing.T) {
	t.Parallel()

	group := migrate.NewGroup("acme.users")
	fits := strings.Repeat("x", 191-len("acme.users/"))

	if err := group.Migrations(migrate.NewMigration(fits, {
		Steps: {
			migrate.Run(noop),
		},
	}))[0].Err(); err != nil {
		t.Fatalf("longest id rejected: %v", err)
	}

	definition := group.Migrations(migrate.NewMigration(fits+"x", {
		Steps: {
			migrate.Run(noop),
		},
	}))[0]

	requireInvalid(t, definition)

	if err := definition.Err(); !strings.Contains(err.Error(), "acme.users") {
		t.Fatalf("Err() = %v, want group named", err)
	}
}

// TestUngroupedIDMayContainSlash preserves opaque identities outside group qualification.
func TestUngroupedIDMayContainSlash(t *testing.T) {
	t.Parallel()

	if err := migrate.NewMigration("acme/create-users", {
		Steps: {
			migrate.Run(noop),
		},
	}).Err(); err != nil {
		t.Fatal(err)
	}
}

// TestGroupedIDAppearsInStatus verifies reporting retains qualified identities and group metadata.
func TestGroupedIDAppearsInStatus(t *testing.T) {
	t.Parallel()

	migrator := migrate.New(database.New(&fakeDriver{dialect: query.SQLite}))

	if err := migrator.Add(migrate.NewGroup("acme.users").Migrations(migrate.NewMigration("create-users", {
		Steps: {
			migrate.Run(noop),
		},
	}))...); err != nil {
		t.Fatal(err)
	}

	statuses, err := migrator.Status(t.Context())

	if err != nil {
		t.Fatal(err)
	}

	if len(statuses) != 1 || statuses[0].ID != "acme.users/create-users" || statuses[0].Group != "acme.users" {
		t.Fatalf("statuses = %+v", statuses)
	}
}

// TestMigrationWithoutGroupHasDefaultGroup checks the metadata of unqualified definitions.
func TestMigrationWithoutGroupHasDefaultGroup(t *testing.T) {
	t.Parallel()

	if got := migrate.NewMigration("create-users", {
		Steps: {
			migrate.Run(noop),
		},
	}).Group(); got != "" {
		t.Fatalf("Group() = %q", got)
	}
}

// TestGroupRejectsInvalidName checks malformed group names fail before publication.
func TestGroupRejectsInvalidName(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", "has space", strings.Repeat("x", 192)} {
		requireInvalid(t, migrate.NewGroup(name).Migrations(migrate.NewMigration("x", {
			Steps: {
				migrate.Run(noop),
			},
		}))[0])
	}
}

// TestGroupRejectsGroupedDefinition verifies definitions cannot acquire a second group prefix.
func TestGroupRejectsGroupedDefinition(t *testing.T) {
	t.Parallel()

	grouped := migrate.NewGroup("a").Migrations(migrate.NewMigration("x", {
		Steps: {
			migrate.Run(noop),
		},
	}))

	requireInvalid(t, migrate.NewGroup("b").Migrations(grouped...)[0])
}

// TestGroupKeepsFirstError verifies invalid groups do not hide earlier definition errors.
func TestGroupKeepsFirstError(t *testing.T) {
	t.Parallel()

	definition := migrate.NewGroup("has space").Migrations(migrate.NewMigration("bad id", {
		Steps: nil,
	}))[0]

	if err := definition.Err(); err == nil || !strings.Contains(err.Error(), "bad id") || strings.Contains(err.Error(), "group") {
		t.Fatalf("Err() = %v", err)
	}
}

// TestAddReportsInvalidGroup checks registration surfaces group validation failures.
func TestAddReportsInvalidGroup(t *testing.T) {
	t.Parallel()

	migrator := migrate.New(database.New(&fakeDriver{}))

	err := migrator.Add(migrate.NewGroup("").Migrations(migrate.NewMigration("x", {
		Steps: {
			migrate.Run(noop),
		},
	}))...)

	if !errors.Is(err, migrate.ErrInvalidMigration) {
		t.Fatalf("err = %v", err)
	}
}

// TestOnlyAcceptedWhenDialectListed checks the active dialect can register restricted definitions.
func TestOnlyAcceptedWhenDialectListed(t *testing.T) {
	t.Parallel()

	migrator := migrate.New(database.New(&fakeDriver{dialect: query.Postgres}))

	err := migrator.Add(migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
		Only: {
			query.MySQL,
			query.Postgres,
		},
	}))

	if err != nil {
		t.Fatalf("Add() = %v", err)
	}
}

// TestOnlyRejectedWhenDialectNotListed checks incompatible definitions cannot register.
func TestOnlyRejectedWhenDialectNotListed(t *testing.T) {
	t.Parallel()

	driver := &fakeDriver{dialect: query.SQLite}
	migrator := migrate.New(database.New(driver))

	err := migrator.Add(migrate.NewMigration("cache", {
		Steps: {
			migrate.Run(noop),
		},
		Only: {
			query.Postgres,
		},
	}))

	if !errors.Is(err, migrate.ErrInvalidMigration) {
		t.Fatalf("Add() = %v", err)
	}

	for _, want := range []string{"cache", "postgres", "sqlite"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not mention %q", err, want)
		}
	}

	if len(driver.executed) != 0 {
		t.Fatalf("SQL ran: %v", driver.executed)
	}
}

// TestOnlyReplacesAndDeduplicates verifies repeated settings replace the dialect restriction.
func TestOnlyReplacesAndDeduplicates(t *testing.T) {
	t.Parallel()

	definition := migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
		Only: {
			query.Postgres,
			query.SQLite,
			query.Postgres,
		},
	})

	got := definition.Dialects()

	if len(got) != 2 || got[0] != query.Postgres || got[1] != query.SQLite {
		t.Fatalf("Dialects() = %v", got)
	}
}

// TestDialectsNilByDefaultAndCopied checks unrestricted defaults and detached accessor results.
func TestDialectsNilByDefaultAndCopied(t *testing.T) {
	t.Parallel()

	if migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
	}).Dialects() != nil {
		t.Fatal("Dialects() not nil by default")
	}

	definition := migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
		Only: {
			query.Postgres,
		},
	})

	definition.Dialects()[0] = query.MySQL

	if got := definition.Dialects(); got[0] != query.Postgres {
		t.Fatalf("Dialects() = %v after mutation", got)
	}
}

// TestAddWithDialectMismatchAddsNone verifies incompatible registration batches are atomic.
func TestAddWithDialectMismatchAddsNone(t *testing.T) {
	t.Parallel()

	migrator := migrate.New(database.New(&fakeDriver{dialect: query.SQLite}))

	err := migrator.Add(migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
	}), migrate.NewMigration("b", {
		Steps: {
			migrate.Run(noop),
		},
		Only: {
			query.Postgres,
		},
	}))

	if !errors.Is(err, migrate.ErrInvalidMigration) {
		t.Fatalf("Add() = %v", err)
	}

	if err := migrator.Add(migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
	})); err != nil {
		t.Fatalf("a was added despite failure: %v", err)
	}
}

// position returns the index of the first executed statement containing text,
// or -1.
func position(executed []string, text string) int {
	return slices.IndexFunc(executed, func(statement string) bool {
		return strings.Contains(statement, text)
	})
}

// upWith applies one migration on a fresh fake driver and returns the driver
// and the error of Up.
func upWith(t *testing.T, driver *fakeDriver, definition migrate.Definition) error {
	t.Helper()

	driver.dialect = query.SQLite

	migrator := migrate.New(database.New(driver))

	if err := migrator.Add(definition); err != nil {
		t.Fatal(err)
	}

	return migrator.Up(t.Context())
}

// TestMigrationRejectsNoSteps verifies a migration needs work to do.
func TestMigrationRejectsNoSteps(t *testing.T) {
	t.Parallel()

	requireInvalid(t, migrate.NewMigration("a", {
		Steps: nil,
	}))
	requireInvalid(t, migrate.NewMigration("a", {
		Steps: {},
	}))
}

// TestMigrationRejectsNilStepNamingPosition verifies a nil step is reported with
// its one-based position, for a nil interface and for Run of nil alike.
func TestMigrationRejectsNilStepNamingPosition(t *testing.T) {
	t.Parallel()

	nilInterface := migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
			nil,
		},
	})
	nilRun := migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
			query.Raw("SELECT 1"),
			migrate.Run(nil),
		},
	})

	requireInvalid(t, nilInterface)
	requireInvalid(t, nilRun)

	if !strings.Contains(nilInterface.Err().Error(), "step 2 is nil") {
		t.Fatalf("Err() = %v, want position 2", nilInterface.Err())
	}

	if !strings.Contains(nilRun.Err().Error(), "step 3 is nil") {
		t.Fatalf("Err() = %v, want position 3", nilRun.Err())
	}
}

// TestMigrationDetachesStepAndDialectSlices verifies editing the caller's slices
// after construction cannot change a published definition.
func TestMigrationDetachesStepAndDialectSlices(t *testing.T) {
	t.Parallel()

	steps := []migrate.Step{query.Raw("original-statement")}
	dialects := []query.Dialect{query.SQLite, query.Postgres}
	definition := migrate.NewMigration("owned", {
		Steps: steps,
		Only:  dialects,
	})

	steps[0] = query.Raw("replaced-statement")
	dialects[0] = query.MySQL

	driver := &fakeDriver{}

	if err := upWith(t, driver, definition); err != nil {
		t.Fatal(err)
	}

	if position(driver.executed, "original-statement") < 0 || position(driver.executed, "replaced-statement") >= 0 {
		t.Fatalf("executed = %q, want the original step", driver.executed)
	}

	if !slices.Equal(definition.Dialects(), []query.Dialect{query.SQLite, query.Postgres}) {
		t.Fatalf("Dialects() = %v", definition.Dialects())
	}
}

// TestMigrationOptionsLaterLiteralWins verifies layered options replace only
// the fields the later literal sets, lists whole.
func TestMigrationOptionsLaterLiteralWins(t *testing.T) {
	t.Parallel()

	definition := migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
		Description:        "first",
		DisableTransaction: true,
		Only: {
			query.SQLite,
			query.Postgres,
		},
	}, {
		Description: "second",
		Only: {
			query.MySQL,
		},
	})

	if definition.DescriptionValue() != "second" || definition.Transactional() {
		t.Fatalf("description = %q, transactional = %v", definition.DescriptionValue(), definition.Transactional())
	}

	if !slices.Equal(definition.Dialects(), []query.Dialect{query.MySQL}) {
		t.Fatalf("Dialects() = %v, want [mysql]", definition.Dialects())
	}
}

// TestMigrationRejectsEmptyOnly verifies a set but empty dialect list is an
// error in any literal instead of silently allowing every dialect.
func TestMigrationRejectsEmptyOnly(t *testing.T) {
	t.Parallel()

	definition := migrate.NewMigration("a", {
		Steps: {
			migrate.Run(noop),
		},
		Only: {
			query.Postgres,
		},
	}, {
		Only: {},
	})

	if err := definition.Err(); !errors.Is(err, migrate.ErrInvalidMigration) {
		t.Fatalf("Err() = %v, want ErrInvalidMigration", err)
	}
}

// TestUpRunsStatementsInOrder verifies SQL steps run in declaration order.
func TestUpRunsStatementsInOrder(t *testing.T) {
	t.Parallel()

	driver := &fakeDriver{}
	err := upWith(t, driver, migrate.NewMigration("a", {
		Steps: {
			query.Raw("DROP TABLE a"),
			query.Raw("DROP TABLE b"),
		},
	}))

	if err != nil {
		t.Fatal(err)
	}

	first, second := position(driver.executed, "DROP TABLE a"), position(driver.executed, "DROP TABLE b")

	if first < 0 || second != first+1 {
		t.Fatalf("executed = %q", driver.executed)
	}
}

// TestUpRunsSchemaOperationStatementsInOrder verifies a schema operation is a
// step and contributes all of its statements, in order.
func TestUpRunsSchemaOperationStatementsInOrder(t *testing.T) {
	t.Parallel()

	driver := &fakeDriver{}
	err := upWith(t, driver, migrate.NewMigration("a", {
		Steps: {
			schema.Create("users", func(table *schema.Table) {
				table.ID()
				table.String("email", 255).Unique()
			}),
			schema.Drop("old"),
		},
	}))

	if err != nil {
		t.Fatal(err)
	}

	create, unique, drop := position(driver.executed, `CREATE TABLE "users"`), position(driver.executed, "CREATE UNIQUE INDEX"), position(driver.executed, `DROP TABLE "old"`)

	if create < 0 || unique != create+1 || drop != unique+1 {
		t.Fatalf("executed = %q", driver.executed)
	}
}

// TestUpMixesRunAndSQLStepsInOrder verifies a Run step executes between the SQL
// steps around it, on the same database.
func TestUpMixesRunAndSQLStepsInOrder(t *testing.T) {
	t.Parallel()

	driver := &fakeDriver{}
	err := upWith(t, driver, migrate.NewMigration("a", {
		Steps: {
			query.Raw("before-run"),
			migrate.Run(func(ctx context.Context, db *database.Database) error {
				_, err := db.Exec(ctx, query.Raw("inside-run"))

				return err
			}),
			query.Raw("after-run"),
		},
	}))

	if err != nil {
		t.Fatal(err)
	}

	before := position(driver.executed, "before-run")

	if before < 0 || position(driver.executed, "inside-run") != before+1 || position(driver.executed, "after-run") != before+2 {
		t.Fatalf("executed = %q", driver.executed)
	}
}

// TestUpWrapsStepAndStatementNumber verifies a failure names the step and the
// statement counted from one, and later steps do not run.
func TestUpWrapsStepAndStatementNumber(t *testing.T) {
	t.Parallel()

	driver := &fakeDriver{failContaining: "DROP TABLE b"}
	err := upWith(t, driver, migrate.NewMigration("a", {
		Steps: {
			query.Raw("DROP TABLE a"),
			migrate.Run(noop),
			query.Raw("DROP TABLE b"),
			query.Raw("DROP TABLE c"),
		},
	}))

	if !errors.Is(err, errFake) || !strings.Contains(err.Error(), "step 3: statement 1: ") {
		t.Fatalf("err = %v", err)
	}

	if position(driver.executed, "DROP TABLE c") >= 0 {
		t.Fatalf("executed after the failure: %q", driver.executed)
	}
}

// TestUpRunStepErrorFailsMigration verifies the error of a Run step is wrapped
// with its position and keeps its identity.
func TestUpRunStepErrorFailsMigration(t *testing.T) {
	t.Parallel()

	err := upWith(t, &fakeDriver{}, migrate.NewMigration("a", {
		Steps: {
			query.Raw("SELECT 1"),
			migrate.Run(func(context.Context, *database.Database) error {
				return errFake
			}),
		},
	}))

	if !errors.Is(err, errFake) || !strings.Contains(err.Error(), "step 2: ") {
		t.Fatalf("err = %v", err)
	}
}

// TestUpInvalidSchemaOperationRunsNothingOfItsStep verifies a schema operation
// that failed to construct reports its error without executing any SQL of its own.
func TestUpInvalidSchemaOperationRunsNothingOfItsStep(t *testing.T) {
	t.Parallel()

	driver := &fakeDriver{}
	err := upWith(t, driver, migrate.NewMigration("a", {
		Steps: {
			schema.Create("t"),
			query.Raw("after-invalid"),
		},
	}))

	if !errors.Is(err, query.ErrInvalidQuery) || !strings.Contains(err.Error(), "step 1: statement 1: ") {
		t.Fatalf("err = %v", err)
	}

	if position(driver.executed, `CREATE TABLE "t"`) >= 0 || position(driver.executed, "after-invalid") >= 0 {
		t.Fatalf("executed = %q", driver.executed)
	}
}

// emptyStep is a foreign Step that contributes no statements.
type emptyStep struct{}

// Statements returns no statements.
func (emptyStep) Statements() []query.Statementer {
	return nil
}

// sqlStep is a foreign Step that contributes two raw statements.
type sqlStep struct{}

// Statements returns the statements the migrator executes in order.
func (sqlStep) Statements() []query.Statementer {
	return []query.Statementer{query.Raw("foreign-one"), query.Raw("foreign-two")}
}

// TestUpRunsForeignStepStatements verifies a step type from another package
// can contribute SQL: its statements run in order like any other step.
func TestUpRunsForeignStepStatements(t *testing.T) {
	t.Parallel()

	driver := &fakeDriver{}

	if err := upWith(t, driver, migrate.NewMigration("a", {
		Steps: {
			sqlStep{},
		},
	})); err != nil {
		t.Fatal(err)
	}

	first := position(driver.executed, "foreign-one")

	if first < 0 || position(driver.executed, "foreign-two") != first+1 {
		t.Fatalf("executed = %q", driver.executed)
	}
}

// TestUpStepWithoutStatementsFails verifies a foreign step that contributes
// nothing fails the migration instead of silently succeeding.
func TestUpStepWithoutStatementsFails(t *testing.T) {
	t.Parallel()

	err := upWith(t, &fakeDriver{}, migrate.NewMigration("a", {
		Steps: {
			emptyStep{},
		},
	}))

	if !errors.Is(err, migrate.ErrInvalidMigration) || !strings.Contains(err.Error(), "step 1: ") {
		t.Fatalf("err = %v", err)
	}
}

// TestUpNilStatementFailsBeforeRunningItsStep verifies a nil statement is
// detected before any statement of the same step executes.
func TestUpNilStatementFailsBeforeRunningItsStep(t *testing.T) {
	t.Parallel()

	driver := &fakeDriver{}
	err := upWith(t, driver, migrate.NewMigration("a", {
		Steps: {
			nilStatementStep{},
		},
	}))

	if !errors.Is(err, migrate.ErrInvalidMigration) || position(driver.executed, "never-runs") >= 0 {
		t.Fatalf("err = %v, executed = %q", err, driver.executed)
	}
}

// nilStatementStep is a foreign Step whose list holds a nil statement.
type nilStatementStep struct{}

// Statements returns a statement followed by a nil one.
func (nilStatementStep) Statements() []query.Statementer {
	return []query.Statementer{query.Raw("never-runs"), nil}
}
