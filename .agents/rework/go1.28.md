# Go 1.28 rework

Shared instructions for the rework on `feat/go1.28`. Every coder reads this whole
document before starting a task. Where it disagrees with a skill, this document
wins until the skill is updated. It is deleted before the branch merges into `main`.

The rework replaces callback builders with option literals, makes SQL queries and
validation rules fluent values, and makes migrations forward-only. There is no
compatibility layer: delete the old API in the same change that adds the new one.

## API rules

Go 1.28 lets a composite literal omit its type when the context supplies it:
`New(routes, {Addr: ":8080"})` with formatting as below.

### 1. A call takes at most one literal; required values stay arguments

A call takes at most one brace literal, and every value that needs braces is a
named field inside it. Things that live or are registered (components,
definitions) are built with `New`. Things you only send (`mail.Message`,
`push.Message`, the `payment` requests) are plain exported structs written where
they are sent, with no constructor, options struct or getters; the facade copies
and validates them before the driver. Required lists and maps that would stand
beside the options literal are fields of it (`Queues`, `Hostnames`, `Hosts`,
`Steps`, `Definitions`, `URLs`, `Scopes`) and still fail construction when
omitted. A function argument followed by an options literal is a named function,
not an inline closure. The trailing variadic layers stay.

```go
uploads := server.New(routes, {
	Addr:        "127.0.0.1:8081",
	ReadTimeout: 2 * time.Minute,
})

store := cache.New(driver)
```

- Signature: `func New(required..., options ...Options) T`. The variadic makes the
  literal optional.
- A scalar is required when it has no safe default and no environment fallback,
  exactly as before. Required arguments keep their current order.
- Per-call option functions (`workflow.Delay(d)`) become literals too:
  `client.Start(ctx, flow, id, input, {Delay: time.Hour})`, formatted as below.
- A function passed to arkoren is code that runs later, never configuration. The
  only exceptions are table definitions (rule 7) and `routes.Group` callbacks.

### 2. Names predict each other

- Field `X` takes `pkg.NewX(...)`, which returns `pkg.X` and accepts `pkg.XOptions`.
  A list field is the plural: `Providers` holds `iam.NewProvider(...)` values.
- The package's main constructor is `pkg.New` with `pkg.Options`.
- Calls without `New` are rules and behaviour, not things you build:
  `cors.Middleware`, `validate.String`, `schedule.Daily`.
- A part always uses its constructor, even with nothing required:
  `Tokens: iam.NewTokens()`, never `Tokens: {}`.
- Plain groups of values are nested literals: `Backoff: {Initial: ...}`.
- `Builder`, `BuilderFunc` and every `XBuilder` type disappear.

### 3. Literal layout

The literal passed directly to a call, and any top-level options literal, opens
on its own line with one field or element per line, even for a single field. Only
an empty `{}` stays on one line. A nested literal may sit on one line when the
whole line fits in 100 columns and the nested literal holds a single element or
is a short flat record.

```go
var admin = gate.NewRole("admin", {
	Grants: {manage},
})
```

Never `gate.NewRole("admin", {Grants: {manage}})`. Ordinary typed lists such as
`[]string{"a", "b"}` keep their normal formatting. Inside an options literal, leave
the list or map type out (`Tools: {`, not `Tools: []llm.Tool{`). `make style`
checks this in Go files; check Markdown by eye.

### 4. The zero value is the default

- A switch that is on by default is named for the off state: `DisableDevices`,
  `DisableRuntimeMetrics`, `DisableTransaction`. One that is off by default keeps a
  positive name: `Registration`, `SignUp`. This replaces the old ban on negative names.
- Where `0` already means the default, `-1` means off or unlimited.
- Rename `NoWorker` to `DisableWorker` and `NoReconnect` to `DisableReconnect`.
  MCP hints that default to true become `ClosedWorld` and `NonDestructive`.
- Defaults themselves do not change.

### 5. Later literals win

```go
var reports = queue.JobOptions{
	Queue:   "reports",
	Timeout: 45 * time.Second,
}

var ExportReport = queue.NewJob[Export]("export-report", reports, {
	Timeout: 10 * time.Minute,
})
```

- Each non-zero field of a later literal replaces the earlier one. Lists, maps and
  nested groups are replaced whole, never joined. A field cannot be reset to zero.
- `core/options.Merge` implements this and copies top-level slices and maps, so a
  caller cannot change published values afterwards. Foundation modules cannot import
  core; the few that need it keep a small private merge.
- Options structs have only exported fields, each documented with its default.
- Constructor pattern: `func New(required..., layers ...Options) T`. The variadic
  parameter is `layers` (`options` would shadow the package). The constructor runs
  `settings := options.Merge(layers)`, validates `settings`, then defaults zero
  values with `cmp.Or`. All three happen at construction, or at the start of a call
  that takes its own literal. An empty list or map counts as unset, so it neither
  replaces nor clears an earlier value. Where that would widen a restriction
  (`migrate.MigrationOptions.Only`), reject a list that is set but empty.
- `Derive` keeps its name where a definition has variants (`problem.Details`,
  `cache.Key`, `workflow.Step`) and takes literals instead of callbacks.

### 6. Queries are fluent and immutable

```go
orders := query.Table("orders").
	Select("id", "total").
	Where("tenant_id", tenant).
	When(status != "", query.Where("status", status)).
	WhereGroup(query.Where("paid", true).OrWhere("total", 0)).
	OrderBy("id").
	Limit(20)

rename := query.Table("users").Where("id", 7).Update({
	"name": "Ada",
})
```

- Every method returns a new query and leaves the receiver unchanged. `Derive` goes.
- `query.Where`, `query.WhereNull` and so on start a `Condition` value. `WhereGroup`,
  `When` and scopes take conditions, never callbacks.
- `When(ok, condition)` adds the condition as its own group, so an "or" inside it
  cannot widen the query. Scopes keep their guarantee that a later `OrWhere` cannot
  bypass them.
- `core/service/search` queries follow the same shape.

### 7. Tables keep their callback

`schema.Create`, `CreateIfNotExists` and `Alter` keep `func(table *schema.Table)`
with chained columns. Nothing inside table definitions changes.

### 8. Migrations are forward-only

```go
var AddSlug = migrate.NewMigration("add-slug", {
	Steps: {
		schema.Alter("posts", func(table *schema.Table) {
			table.String("slug", 255).Nullable()
		}),
		query.Raw("UPDATE posts SET slug = LOWER(title)"),
		migrate.Run(backfillSlugs),
	},
})

var IndexEmails = migrate.NewMigration("index-emails", {
	Steps:              {query.Raw("CREATE INDEX CONCURRENTLY users_email ON users (email)")},
	DisableTransaction: true,
	Only:               {query.Postgres},
})
```

- `migrate.Step` is an interface with `Statements() []query.Statementer`, satisfied by
  schema operations, queries and raw statements. `migrate.Run` wraps
  `func(context.Context, *database.Database) error`.
- `NewMigration(id string, options ...MigrationOptions)`; `Steps` is the required
  field of the literal.
- Remove `Down`, `Rollback`, `RollbackOption`, `Steps`, `Reversible`,
  `ErrIrreversible`, and the `migrate.Exec` and `migrate.Schema` wrappers.
- Keep the ledger table, its batch column, group names and every shipped migration ID
  unchanged: an existing database must report nothing pending after the upgrade.

### 9. Validation is a field map with typed chains

```go
var shipping = validate.Eq("Delivery", Shipping)

var checkout = validate.Struct[Checkout]({
	"Email":    validate.String().Trim().Required().Email(),
	"Phone":    validate.String().RequiredIf(shipping),
	"Delivery": validate.StringOf[Delivery]().Required().OneOf(Shipping, Pickup),
	"Address": validate.Ptr(validate.Struct[Address]({
		"City": validate.String().Trim().Required(),
	})).RequiredIf(shipping),
	"Lines": validate.Slice(validate.Struct[Line]({
		"SKU":      validate.String().Required(),
		"Quantity": validate.Int().Required().Between(1, 99),
	})).Required().Max(50),
}).Check(withinCreditLimit)
```

- `Struct[T](fields Fields)`, where `Fields` is `map[string]Rule`.
- Every chain method returns a changed copy, so a stored rule can be extended safely.
- A chain is itself the published schema: it parses, validates and exports.
- `String()` is for `string`; `StringOf[S]()` for named string types. Numbers follow
  the same pattern: `Int()` and `IntOf[N]()`.
- Conditions are values: `Eq`, `NotEq`, `In`, `NotIn`, `Present`, `Absent`, `And`,
  `Or`, `Not`. `When(condition, rule)` takes a rule of the same type.
- Unknown fields, wrong types and conflicting rules still panic together when the
  schema is built. Fields still run in Go struct order. Error text, paths and exported
  JSON Schema do not change.

### 10. Generic constructors

Go cannot infer a literal's type when the parameter mentions a type parameter that is
inferred from another argument. When type arguments are written out
(`llm.NewAgent[Out]`) generic options work. Otherwise keep the options type
non-generic, and give a typed value a non-generic interface field that is checked at
construction. `mcp.NewTool` and `llm.NewTool` work this way and share one shape:

```go
var LookupOrder = mcp.NewTool("orders.get", findOrder, {
	Description: "One order with its current status.",
	Input:       orderInput,
	ReadOnly:    true,
	ClosedWorld: true,
})
```

A schema of the wrong type is reported by `Err()`, naming both types. Without `Input`
the schema is inferred from the Go type.

### What stays the same

Runtime behaviour, defaults, error identities, problem type strings, event names,
persisted formats, `Err()` on definitions, `(T, error)` on fallible components,
lifecycle methods, and ownership rules. A test may change how it configures a value,
not what it asserts, unless this document removes that behaviour.

`Password: {}` compiles for a pointer field and yields an unusable part. A constructor
that accepts parts must reject one that its own constructor did not build, with the
package's `ErrInvalidConfig`.

## Decisions made while planning

- Low-level driver records that already end in `Options` give up the name:
  `workflow.StartOptions`, `StepOptions` and `WorkflowOptions` become `StartSpec`,
  `StepSpec` and `WorkflowSpec`; `storage.ListOptions` and `SignOptions` become call
  literals on the facade, and drivers receive `ListSpec` and `SignSpec`.
- `iam.Provider`, the interface that OAuth clients satisfy, becomes
  `iam.ProviderClient`; `iam.NewProvider` returns `*iam.Provider`.
- A route's documentation is a `router.Operation` literal. Exported `XOperation`
  values become `router.Operation` variables. Joining lists with a shipped operation
  is the caller's job, for example with `slices.Concat`.

- A list that used to accumulate over several builder calls (search `Indexes`, crypto
  `Previous`, MCP `Tools`, queue `Queues`) is one list field. Callers with several
  sources join them with `slices.Concat`.
- `problem.Details.Derive` cannot clear a cause or remove a single header; derive from
  a base without them. Headers and extensions are replaced whole.
- An application hook never replaces the facade's own hook: IAM runs its own first,
  then the application's. That is composition of behaviour, not merging of literals.
- Security headers: zero means the recommended header, and a `DisableX` field turns
  one off.
- Positional identity arguments stay positional, such as the separator in
  `secret.NewNamespace("aws:tenants", "/")`.

- `query.Insert`, `InsertRows` and `Update` take `map[string]any`, because Go cannot
  omit a literal's type on a generic map parameter. Convert typed maps at the call.
- `query.Scope` no longer exists: a stored filter is a function returning
  `query.Condition`.

- Validation containers take children as values: `Slice(element)`, or `Slice[E]()` for
  no element rules; `Map(keys, values)` with `nil` for a side without rules;
  `Struct[T](nil)` for no field rules. `CountWhere` takes a count schema.

- `totp.Options.Window` zero means the default of one step; `-1` accepts only the
  current step. When converting any explicit `Setting(0)` or `Setting(false)` call,
  check whether zero now means the default, and use `-1` or the `DisableX` field.

- `mcp.ToolOptions` and `llm.ToolOptions` share `Description`, `Input` and
  `Available`. A nil `Available` offers the tool to everyone, so code that builds a
  policy must never return a nil function.
- `llm.RunOption` functions are the `llm.RunOptions` literal, last on `Run` and
  `RunStream`.

- `search.Condition` is the fluent condition; the driver record is `ConditionSpec`.
- `storage.SignURL` and `Sign` take the lifetime as an argument, since it has no default.
- A negative cache TTL stays an error and never means "no expiry".

- `schedule.NewEntry(name, when, fn, options)`: timing is required, so it is an argument.
- Workflow step durations use `-1` for no delay, no cap or no limit, since zero now
  means the default. A constant backoff is `Factor: 1`. There is no named constant.

- `request.BodyOptions.MaxSize`: only exactly `-1` is unlimited; other negative values
  keep the limit, so a miscalculated size never opens an endpoint. Apply the same
  rule wherever "unlimited" removes a protection.
- Every `XOperation` is a `router.Operation` variable. A second media type goes in
  `Alternatives`. AsyncAPI channels, messages, servers and operations are keyed maps.

- Two trust or propagation settings given together narrow each other: a request
  must satisfy both. Neither set means trust nothing remote.
- `memorytelemetry` capacities: zero is the default, `-1` keeps nothing.
- `telemetry` merges `StartOptions` and `InstrumentOptions` by hand, because
  `options.Merge` allocates more on those paths.

- Where an empty value is stricter than an omitted one, the package keeps the two
  apart: CORS lists (nil is the default, empty allows nothing) and `link.NewBinding`.
- The compiler does not infer a generic options type from another argument.
  `webhook.Handle` and `webhook.Dispatch` return a non-generic `webhook.Binding`, and
  `auth.UserDriverOptions` functions are checked when the driver is built. An ark
  exports `[]webhook.Binding`; the application joins them with `slices.Concat`.

- `query.Values(v, {Only, Except})` takes a `ValuesOptions` literal, written on
  several lines. An empty `Only` still keeps every column.

- MQTT `Options.QoS`: zero is the default (1, at least once); `-1` selects QoS 0.
  Whenever a numeric zero was a weaker guarantee, zero becomes the default and `-1`
  selects the weak one.

- A setting that must be a conscious choice and whose zero is the weakest value is an
  argument, not a field: `gcpcaptcha.Middleware(verifier, extract, minScore, ...)`.
- A switch whose default depends on another setting is a named mode with an empty
  default, such as `openaillm.Options.StrictSchemas`.

- An IAM part takes the sub-package's own options: `iam.NewPassword(hasher, {...})` fills
  `password.Options`. A part that sets `Instance` or `Queue` fails construction: those
  belong to `iam.Options`.
- Token scopes and the function that limits who may grant them are one value,
  `apitoken.NewGrants(grantable, {Scopes: scopes})`.
- A standalone `federation` resolver signs users up only with its own `SignUp: true`; it
  no longer inherits the setting of `Links`.

- Generated projects: a bootstrap file such as `password_reset.go` provides a finished part
  (`*iam.Password`), and `iam.go` puts the parts in one literal with `compose.Use`.
- Versions written into generated projects live only in
  `cmd/arkoren/internal/scaffold/versions.go`; the final task replaces the pseudo-versions
  there, the toolchain line of `templates/go.mod.tmpl` and the image of
  `templates/Dockerfile.tmpl`.

### Contract changes for drivers

Conformance suites are `Run(t, newDriver, layers ...Options)`: `WithX(v)` is field `X`,
`WithoutX()` is `DisableX: true`.

| Contract | Old | New |
|---|---|---|
| search | `Condition` in `Spec.Where` and `Group` | `ConditionSpec` |
| storage | `List(ctx, ListOptions)`, `SignURL(ctx, key, SignOptions)` | `ListSpec`, `SignSpec` (TTL always positive, method already defaulted) |
| workflow | `StartOptions`, `StepOptions`, `WorkflowOptions`; field `Options` on `WorkflowHandler`, `StepHandler`, `StartCall` | `StartSpec`, `StepSpec`, `WorkflowSpec`; field `Spec`. In a raw `StepSpec` zero still means no delay, cap or limit |
| telemetry | `telemetrytest.WithReader(fn)`; `Kind`, `Attrs`, `Keys`, `Unit`, `Description`, `Buckets` helpers | `telemetrytest.Options` field `Reader`; `StartOptions` and `InstrumentOptions` literals. Driver records are unchanged |
| migrate, query | callbacks in tests | step lists and fluent queries |
| llm | `llmtest.Run(t, newDriver, ...Option)` with `WithModel`, `WithEmbeddingModel`, `WithoutEmbeddings`, `WithoutImages`, `WithoutDocuments`, `WithoutReasoning`, `WithoutStructuredOutput` | `llmtest.Options` fields `Model`, `EmbeddingModel`, `DisableEmbeddings`, `DisableImages`, `DisableDocuments`, `DisableReasoning`, `DisableStructuredOutput` |
| auth | `authtest.Run` and `RunUserDriver` with `WithTimeout`, `WithInvalid`, `WithIdentity` | `authtest.Options` fields `Timeout`, `Invalid`, `Identity`; a nil `Invalid` skips the invalid-credential checks as before |

Add a decision here when a task needs one that this document does not cover. Raise it
with the coordinator first if it changes a public API.

## Branch mechanics

- Go is `go1.28rc1`. Every `go.mod` and `go.work` says `go 1.28` and
  `toolchain go1.28rc1`.
- Modules see each other's unreleased changes through pinned commits. After the
  coordinator pushes `feat/go1.28`, run
  `GOWORK=off go get arkoren.dev/core@<full commit>` in the module that needs it.
  Never pin a commit that is only on a task branch, never add a `replace`, and never
  run `go work sync` or a blanket `go mod tidy`.
- A module not reworked yet keeps its old published dependencies and must stay green.
- `core` is one module. When you change a package in it, update all its callers inside
  `core` in the same task.
- No release tags, no pull request to `main`, no change to publishing workflows.

## Working on a task

1. The coordinator creates your worktree and branch `go1.28/<task>` from
   `feat/go1.28`. Work only there. Never touch another worktree.
2. Load the `arkoren-go` skill, and `arkoren-codebase` when crossing packages. Load
   `developer-documentation` before editing guides or READMEs.
3. Change source, doc comments, runnable examples and tests together. Do not edit
   consumer guides outside the documentation tasks; list what they need in your report.
4. Run the module checks, then the CI jobs for the modules you changed with `act`
   (`make act MODULE=<module>`). Runs share container names and host ports: `make act`
   takes a shared lock, so wait for it rather than bypassing it.
5. Commit with a conventional message and no attribution lines. Do not push or merge.
6. Report: what changed, the commands you ran with their results, anything failing,
   decisions you took, and guide pages that need changes.

The coordinator reviews the diff, rebases if needed, merges into `feat/go1.28`, pushes,
and updates the table below. At most two coders work at once.

### Tool support

Some tools do not understand Go 1.28 yet. A failure that comes only from that is
acceptable when it is listed here with its replacement. A real failure is not. Never
delete a check: switch it off on the branch in one obvious place, so that the last task
can restore it.

| Tool | Problem | On the branch |
|---|---|---|
| golangci-lint v2.14.0 | Built with Go 1.27 it refuses `go 1.28`; rebuilt with rc1 it cannot read export data (`could not load export data`). v2.16.0 built with rc1 fails the same way (`unstable iexport format version 6`). v2.16.0 built with rc1 and `golang.org/x/tools@master` (`go get golang.org/x/tools@master` in a clone, then `go build ./cmd/golangci-lint`) lints `core` and `foundation/*` cleanly, but needs a source build in CI and flags one new `errcheck` finding (`core/http/server/lifecycle.go`, discarded `<-served`) that v2.14.0 did not | `make lint` is `gofmt -l` from the module's own rc1 toolchain (must print nothing), `go vet`, then `make style`. `.golangci.yml` is untouched and the CI `golangci-lint-action` install step is kept but unused. Restore: put the one-line `golangci-lint run` recipe (kept in the comment above `lint` in the `Makefile`) back and delete the comment, once a release builds with Go 1.28 |
| gofmt | The Go 1.27 `gofmt` cannot parse elided literals | The lint recipe uses `$(go env GOROOT)/bin/gofmt` inside the module, which is the rc1 one. Never use the global `gofmt` |
| `actions/setup-go` v7 | None. It reads the `toolchain go1.28rc1` line of `go.mod` and installs `1.28.0-rc.1` from go.dev | Nothing to restore. When rc1 becomes 1.28.0 the manifests change, not the workflows |
| nektos `act` 0.2.99 | Not a Go 1.28 problem. Runs on `linux/arm64` only when the host is arm64; `amd64`-only behaviour is not covered. Not run: the `website` workflow and the `gate` job. Always reports run 1 attempt 1, so the Compose project is `ci-1-1-<module>`. Writes its cache to `~/.cache/act` and `~/.cache/actcache` (outside the checkout) | `make act MODULE=<module>`; see `scripts/act.sh --help` |
| Generated projects | `go.mod.tmpl` says `go 1.28`, which no released toolchain satisfies, and the Dockerfile uses `golang:1.28rc1` | The cli task adds the toolchain line; the final task removes both once 1.28 is released |
| `make style` | New check, no upstream tool | Enforced per module through `.github/style-modules.txt`; each task adds its module. Remove the file and the `style` call from `lint` in the final task only if rule 3 is dropped |

## Tasks

| ID | Task | Needs | Status |
|---|---|---|---|
| infra | Go 1.28rc1 in all manifests, CI, `make act`, `make style`, lint fallback | | done |
| skills | `arkoren-go`, `arkoren-codebase`, `developer-documentation`, `AGENTS.md` | | done |
| query | `foundation/query`: rules 6 and 8 (`Statements` on every step) | infra | done |
| validate | `foundation/validate`: rule 9 | infra | done |
| problem | `foundation/problem`, `certificate`, `totp` | infra | done |
| core-data | `core/options`, `database`, `migrate`, `pagination`; adopt the new `query` | query | done |
| core-schema | Adopt the new `validate` in all of `core`; `mcp`, `llm` | validate, core-data | done |
| core-http | Adopt the new `problem` in all of `core`; `router`, `request`, `response`, `swagger`, `server`, `asyncapi` | problem, core-schema | done |
| core-web | `client`, `link`, `middleware`, `session`, `webhook`, `auth`, `auth/gate` | core-http | done |
| core-docs | Rule 3 in doc comments of `core` and `foundation`, enforced by `make style` | core-web | done |
| core-app | `application`, `event`, `telemetry` | core-data | done |
| core-async | `queue`, `broadcast`, `schedule`, `workflow` | core-data | done |
| core-services | `cache`, `crypto`, `hash`, `mail`, `payment`, `push`, `secret`, `storage`, `feature`, `search` | core-data | done |
| driver-data | `sqlite`, `mysql`, `postgres`, `redis`, `meilisearch`, `opensearch` | all core | done |
| driver-async | `nats`, `rabbitmq`, `mqtt`, `temporal`, `restate` | all core | done |
| driver-cloud | `aws`, `azure`, `gcp`, `cloudflare`, `vault`, `filesystem`, `launchdarkly`, `openfeature`, `openai` | all core | done |
| driver-other | `aes`, `argon2`, `bcrypt`, `chacha20`, `webpush`, `mailgun`, `postmark`, `resend`, `smtp`, `mollie`, `paypal`, `stripe`, `otel`, `prometheus` | all core | done |
| ark-oauth-mcp | `ark/oauth`, `ark/mcp` | all core | done |
| ark-iam | `ark/iam` | driver-data, driver-other | done |
| cli | `cmd/arkoren`: code, templates, `check` rules, generated-project test | ark-iam, ark-oauth-mcp | done |
| guides-core | Guides for application, HTTP, validation, database, migrations and queries | all core | done |
| guides-services | Remaining guides, driver pages, consumer `SKILL.md`, website examples | cli | done |
| wiring | `cmd/arkoren-wiring`, leftover sweep of code, doc comments and contributor skills | ark-iam, ark-oauth-mcp | done |
| final | Restore tool checks, real versions and toolchain, remove mentions of this document, full CI | everything, Go 1.28.0 | todo |
