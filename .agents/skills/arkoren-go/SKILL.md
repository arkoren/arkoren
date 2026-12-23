---
name: arkoren-go
description: >
  The Arkoren repository's API and Go rules: constructors and options,
  immutable definitions, lifecycle, naming, errors, async verbs, telemetry,
  and tests. Use when writing, changing, or reviewing Go code in this
  repository.
---

# Arkoren Go rules

These are the project's choices on top of idiomatic Go. Formatting, imports,
and most lint rules are enforced by tools (the goimports hook and
`golangci-lint`), so they are not repeated here. Review stable problem
identities and module boundaries explicitly; no repository AST gate enforces
these conventions.

Every module follows the option-literal rules below. They come from the Go 1.28
rework recorded in `.agents/rework/go1.28.md`, which is deleted before the rework
branch merges into `main`; this skill carries everything lasting from it.

## Package organization

`cmd/arkoren-ci` is an independent development-only Go 1.28 module. Keep it
stdlib-only and independent of core, foundation, drivers and `cmd/arkoren`.
Use standard flags and focused internal packages for implemented maintenance
operations, not plugin registries or empty future-port packages. It is not a
consumer command or release namespace; verify it with the shared Make checks
and `GOWORK=off` like every other CI module.

Maintenance subprocesses use explicit working directories, bounded contexts and
the narrow environment in `internal/process`. Metadata-reading gh receives only
the read token. App gh writes and atomic Git pushes receive an explicit scoped
token; only signing Git/SSH processes receive the temporary dedicated key path.
Public Go builds and git-cliff receive no credentials or ambient Git overrides.
Candidate trees supply data, not executable configuration. Keep native
cliff configuration and its single version pin embedded in the trusted command.
Ordinary module tests stay tool-independent; `make maintenance-check` explicitly
enables real Git/git-cliff/SSH fixtures. Preserve canonical-v1 signature bytes and
the full original plan during recovery. Keep administrative policy mutations out
of ordinary publication. Use native gh for auto-merge and prerelease creation;
leave release Markdown parsing to the existing website TypeScript implementation.

When reorganizing a package, use single-word Go filenames and pair each test
file with its actual source: `foo.go` and `foo_test.go`. Put examples in the
matching test file too. Split cross-cutting tests by the behavior they verify;
do not add empty source files to justify test filenames. Keep public declarations
in the owning package and cohesive private implementations in package-local
`internal/` packages. Prefer shared `core/internal/` only for actual shared use.

## Function and file size

No linter enforces these limits, so check them before reporting a change.

- **Complexity:** keep cyclomatic complexity at 10 or less per function, and
  ideally under 8. Count one for the function, plus each `if`, `for`, `case`,
  `&&` and `||`.
- **Wiring several features:** a constructor that wires several optional
  features gets one method per feature. Each method starts with a guard clause
  for the disabled case, so the top-level function reads as plain sequential
  calls.
- **File size:** keep each production file under about 600 lines. A longer
  file splits by role into single-word files:
  - `options.go` holds the `Options` struct, its field docs and `validate()`;
  - the main type keeps its own file;
  - each flow gets one file, such as `reset.go`, `bearer.go` or `resolve.go`.

  Move each test into the `_test.go` file paired with the code it exercises.
- **Validation and defaults:** construction validation lives in `validate()`,
  which the constructor calls after merging the literals with `options.Merge`.
  Zero numbers and durations then default through `cmp.Or`.
- **Hooks:** a hook that needs a component built later is a method on the owner
  that reads the field when it runs; never capture that component while
  building.
- **When to extract:** extract a step the caller reads as one action, such as a
  transaction body, a validation, or a lookup with its error mapping. Do not add:
  - single-use wrappers that only move a branch;
  - slices whose position carries meaning;
  - closure slices in place of plain calls.
- **Security-sensitive steps:** keep them in order with their comments,
  including no-op lock updates, dummy hashes, throttle-before-lookup and
  delete-as-single-use gates.

## Generated application documentation

In `cmd/arkoren/templates/`, document functions and methods at their
declarations. Keep comments specific to their behavior, inputs, ownership,
and failure handling. Put project setup and architecture guidance in the
generated README and AGENTS.md rather than repeating it above `package`.
Generated Go files have no package-level `Package ...` or `Command ...`
documentation and no generated `doc.go`. This exception applies to consumer
application templates; Arkoren library packages retain their package docs.

Generated function and method comments describe behavior without embedded usage
examples, including exported symbols. Keep usage examples in the generated README
or consumer guides: starter source already demonstrates the wiring. Template
symbols are exempt from the library's public-symbol example requirements.

Export generated bootstrap construction and configuration entry points, such as
`Application`, `Logger`, `Router`, and `Server`. Capitalized names keep them
distinct from lowercase imported package names; use the declared package name
rather than an import alias introduced only to avoid a helper-name collision.

## API shapes

The shapes below follow `.agents/rework/go1.28.md`. Go 1.28 lets a composite
literal omit its type when the context supplies it, so options read as
`New(routes, {Addr: ":8080"})` once formatted as rule 3 requires.

### 1. A call takes at most one literal; required values stay arguments

A call takes at most one brace literal, and every value that needs braces is a
named field inside it. Never write two adjacent literals such as
`mail.NewMessage({To: ...}, {Text: ...})`.

- Things that live or are registered (components, definitions) are built with
  `New`.
- Things you only send (a message, a request) are plain exported structs written
  where they are sent. No constructor, no options struct, no getters: the
  facade copies and validates them before the driver sees them.
- `New(required scalars or existing values..., {options})` stays for everything
  else. A required list or map that would stand beside the options literal is a
  field of that literal instead (`Queues`, `Hostnames`, `Hosts`, `Steps`,
  `Definitions`, `URLs`), checked at construction like a positional argument:
  omitting it fails with the package's `ErrInvalidConfig` and never means
  "allow all".
- Trailing variadic options layers stay: several layers, the later wins
  (`options.Merge`). A stored base variable plus one literal is fine.

```go
uploads := server.New(routes, {
	Addr:        "127.0.0.1:8081",
	ReadTimeout: 2 * time.Minute,
})

store := cache.New(driver)
```

- Signature: `func New(required..., options ...Options) T`. The variadic makes the
  literal optional.
- Values the caller already has (driver, handler, client) come first. A scalar is
  required when it has no safe default and no environment or default-chain
  fallback (secret, key, DSN, host, bucket, API key). Order required
  arguments as the vendor SDK does (`sql.Open(driverName, dsn)`); the constructor
  still validates the content and names it in the error. Everything else is an
  optional field, even when essential (a Redis address, a token from the
  environment). A required list or map is a documented field of the options
  struct, so the call keeps one literal.
- A function argument followed by an options literal is named, never inline:
  `workflow.New("onboard", onboard, {Retries: 3})`, with `onboard` a declared
  function. An inline closure followed by a literal hides where the call ends.
- Per-call variation is a literal on the call, named after it:
  `client.Start(ctx, flow, id, input, {Delay: time.Hour})`.
- A function passed to arkoren is code that runs later (handlers, loaders, hooks,
  key functions), never configuration. The exceptions are table definitions
  (rule 7) and `routes.Group` callbacks.

### 2. Names predict each other

- Field `X` takes `pkg.NewX(...)`, which returns `pkg.X` and accepts `pkg.XOptions`.
  A list field is the plural: `Providers` holds `iam.NewProvider(...)` values.
- The package's main constructor is `pkg.New` with `pkg.Options`. A separate role
  constructor takes its own `<Role>Options` (`NewConsumer`, `NewDispatcher`,
  `NewJob`).
- Calls without `New` are rules and behaviour, not things you build:
  `cors.Middleware`, `validate.String`, `schedule.Daily`.
- A part always uses its constructor, even with nothing required:
  `Tokens: iam.NewTokens()`, never `Tokens: {}`. A feature is on when its field
  is set and off when it is not.
- Plain groups of values are nested literals: `Backoff: {Initial: ...}`.
- A constructor that accepts parts rejects one its own constructor did not build
  (`Password: {}` compiles for a pointer field) with the package's
  `ErrInvalidConfig`.
- No `Builder`, `BuilderFunc` or `XBuilder` types exist. Low-level driver records
  that would end in `Options` are named `...Spec` (`workflow.StartSpec`).

### 3. Literal layout

The literal passed directly to a call, and any top-level options literal, opens
on its own line and puts one field or element per line, even for a single field.
Only an empty `{}` stays on one line. A nested literal may sit on one line when
the whole line fits in 100 columns and the nested literal holds a single element
or is a short flat record. A nested literal with several elements, or that does
not fit, is multi-line. It applies to Go source, tests, doc comments, templates,
guides, READMEs and website examples; `make style` checks Go source.

```go
var admin = gate.NewRole("admin", {
	Grants: {manage},
})

var mailer = mail.New(driver, {
	From: {Name: "Acme", Email: "hello@acme.test"},
	To: {
		{Name: "Ana", Email: "ana@acme.test"},
		{Name: "Ben", Email: "ben@acme.test"},
	},
})
```

Never `gate.NewRole("admin", {Grants: {manage}})`, and never
`queue.JobOptions{Queue: "reports"}`. Ordinary typed lists such as
`[]string{"a", "b"}` keep their normal formatting.

### 4. The zero value is the default

- A switch that is on by default is named for the off state: `DisableDevices`,
  `DisableRuntimeMetrics`, `DisableTransaction`, `DisableWorker`,
  `DisableReconnect`. A switch that is off by default keeps a positive name:
  `Registration`, `SignUp`. A flag that describes a declaration (`Deprecated`,
  `Hidden`) is a plain field. MCP hints that default to true are `ClosedWorld`
  and `NonDestructive`.
- Where `0` already means the default, `-1` means off or unlimited (retention,
  retries, timeouts, limits). A negative value where "unlimited" makes no sense
  is invalid.
- Defaults themselves do not change.
- A feature whose dependency is off counts as off, with one `slog.Warn` at
  construction naming the setting and the reason. Missing required components,
  invalid values, contradictions and anything where ignoring would weaken a
  protection (fail open) fail with the package's `ErrInvalidConfig`.
- Configuration of something that always exists (`Directory`) and additive lists
  (`SecondFactor`, `StepUp`, `Authenticator`, `KeepClaims`) are plain fields, not
  switches.
- Configuration that depends on a flag is a plain `if` around the field or a
  conditional literal, never a callback.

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
  caller cannot change published values afterwards. Foundation modules cannot
  import core; the few that need it keep a small private merge. Detach deeper
  owned containers at publication as well, not arbitrary `any` values, functions,
  closure captures, clients or service pointers.
- Options structs have only exported fields, each documented with its default.
- `Derive` keeps its name where a definition has variants (`problem.Details`,
  `cache.Key`, `workflow.Step`, cache and other `Namespace` values) and takes
  literals. Elsewhere share a literal, as above; there is no other `Derive`.
- Constructors validate after the merge; a definition keeps the first invalid
  input and reports it from `Err()`.
- Constructor pattern: `func New(required..., layers ...Options) T`. The variadic is
  named `layers` (`options` would shadow the package). The constructor runs
  `settings := options.Merge(layers)`, validates `settings`, then defaults zero
  values with `cmp.Or`, all at construction or at the start of a call that takes its
  own literal. An empty list or map counts as unset, so it neither replaces nor
  clears an earlier value; where that would widen a restriction
  (`migrate.MigrationOptions.Only`), reject a list that is set but empty.
- `telemetry` merges `StartOptions` and `InstrumentOptions` by hand because
  `options.Merge` allocates more on those paths.
- An application hook never replaces the facade's own hook: IAM runs its own first,
  then the application's. That is composition of behaviour, not merging of literals.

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

- Every method returns a new query and leaves the receiver unchanged.
- `query.Where`, `query.WhereNull` and so on start a `Condition` value.
  `WhereGroup`, `When` and scopes take conditions, never callbacks.
- `When(ok, condition)` adds the condition as its own group, so an "or" inside it
  cannot widen the query. A scope is protected by AND against the whole user
  expression and other scopes, so a later `OrWhere` cannot bypass it. Empty scopes
  add nothing. Ordinary groups must end non-empty.
- Select replaces and AddSelect appends; Update replaces map values but retains
  computed assignments; Returning replaces. Keep typed bulk maps and Values
  options. `Count` and `Seek` stay immutable transformations; EXISTS accepts a
  published `Query` only. `OnConflict` configuration ends in `DoUpdate` or
  `DoNothing`.
- Only `Query` and raw statements compile or execute. Publication detaches owned
  containers, not arbitrary SQL argument objects. Derived queries keep inherited
  errors.
- `core/service/search` queries follow the same shape: a published `Query` has no
  setters, `WhereGroup` takes conditions and exposes no ordering and no
  `OrWhereGroup`; keep typed memberships, scalar/time normalization, finite-number
  checks and copies of nested and value-list inputs.

### 7. Tables keep their callback

`schema.Create`, `CreateIfNotExists` and `Alter` take `func(table *schema.Table)`
with chained columns. Validate the table name before invoking the callback and the
whole declaration after it; an omitted callback yields the normal invalid operation
for missing columns or actions. Snapshot the root, actions and children before
lazy SQL rendering, so a retained `*schema.Table` cannot change a published
operation. Nil callbacks and panics propagate. Arbitrary column defaults are not
recursively cloned.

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
```

- `NewMigration(id string, options ...MigrationOptions)`. `Steps` is the
  required field of the literal (a missing or empty list is an invalid
  migration, kept in `Err()`). A `migrate.Step` is an interface satisfied by
  schema operations, queries and raw statements; `migrate.Run` wraps a Go
  function. The other fields are `DisableTransaction` and a dialect restriction
  `Only`; an empty `Only` list is an error. A later literal replaces `Steps`
  whole.
- Construction copies owned step and dialect slices without invoking migration
  functions and rejects empty or nil steps as domain errors; the application's
  migrator stays the only DDL executor. Published definitions keep their getters
  and grouping behavior.
- There is no `Down`, rollback or reversibility. The ledger table, its batch
  column, group names and shipped migration IDs never change.
- `NewGroup`/`Migrations` remain; the migrator takes a role-specific options literal.

### 9. Validation is a field map with typed chains

```go
var checkout = validate.Struct[Checkout]({
	"Email": validate.String().Trim().Required().Email(),
	"Lines": validate.Slice(validate.Struct[Line]({
		"SKU": validate.String().Required(),
	})).Required().Max(50),
}).Check(withinCreditLimit)
```

- `Struct[T](fields Fields)`, with `Fields` a `map[string]Rule` keyed by Go field
  names. Every chain method returns a changed copy, so a stored rule can be
  extended safely, and a chain is itself the published schema: it parses,
  validates and exports.
- `String()` is for `string`, `StringOf[S]()` for named string types; numbers
  follow with `Int()` and `IntOf[N]()`. `Ptr` is the explicit pointee adapter.
- Conditions are values (`Eq`, `NotEq`, `In`, `NotIn`, `Present`, `Absent`, `And`,
  `Or`, `Not`); `When(condition, rule)` takes a rule of the same type. Conditions
  are observations: they neither normalize input nor emit violations; collection
  predicates keep their index/value or key/value arguments. Collection
  assertions stay separate from transformations; derived-count constraints are
  validation-only. Rules refer to Go field paths relative to the enclosing struct.
- Unknown fields, wrong types and conflicting rules panic together, aggregated,
  when the schema is built (startup or tests). Fields still run in Go struct
  order; error text, paths and exported JSON Schema do not change. Schemas stay
  safe for concurrent reuse; publication detaches owned rules and children. See
  the validation guides for presence, nil traversal, grouping and ordering.

### 10. Generic constructors

Go cannot infer a literal's type when the parameter mentions a type parameter
inferred from another argument. With explicit type arguments (`llm.NewAgent[Out]`)
generic options work. Otherwise keep the options type non-generic and give a typed
value a non-generic interface field that is checked at construction. `mcp.NewTool`
and `llm.NewTool` share one shape: name and handler positional, `Description`,
`Input` (schema), `ReadOnly`, `ClosedWorld` and the other hints as fields. A
schema of the wrong type is reported by `Err()` naming both types; without
`Input` the schema is inferred from the Go type.

### 11. Decisions that follow from the rules

- **Driver records** that would end in `Options` are `...Spec`: `workflow.StartSpec`,
  `StepSpec`, `WorkflowSpec` (field `Spec`; in a raw `StepSpec` zero still means no
  delay, cap or limit), `storage.ListSpec` and `SignSpec` (TTL always positive,
  method defaulted), `search.ConditionSpec` (`search.Condition` is the fluent value).
  `storage.SignURL` and `Sign` take the lifetime as an argument, since it has no
  default. `iam.ProviderClient` is the interface OAuth clients satisfy;
  `iam.NewProvider` returns `*iam.Provider`.
- **Zero and `-1`.** Where a numeric zero was a weaker guarantee, zero becomes the
  default and `-1` selects the weak one: `totp.Options.Window` (zero is one step,
  `-1` only the current step), MQTT `QoS` (zero is 1, `-1` is QoS 0),
  `memorytelemetry` capacities (zero is the default, `-1` keeps nothing), workflow
  step durations (`-1` is no delay, no cap or no limit; a constant backoff is
  `Factor: 1`, with no named constant). When converting an explicit `Setting(0)` or
  `Setting(false)`, check whether zero now means the default and use `-1` or the
  `DisableX` field. Where "unlimited" removes a protection only exactly `-1`
  unlimits (`request.BodyOptions.MaxSize`); other negative values keep the limit. A
  negative cache TTL stays an error and never means "no expiry".
- **Conscious choices.** A setting that must be a conscious choice and whose zero is
  its weakest value is an argument, not a field:
  `gcpcaptcha.Middleware(verifier, extract, minScore, ...)`. A switch whose default
  depends on another setting is a named mode with an empty default
  (`openaillm.Options.StrictSchemas`). Timing that makes an entry meaningful is an
  argument (`schedule.NewEntry(name, when, fn, options)`). Positional identity
  arguments stay positional (`secret.NewNamespace("aws:tenants", "/")`).
- **Empty is stricter than omitted** in a few places, which keep the two apart: CORS
  lists (nil is the default, empty allows nothing) and `link.NewBinding`. Security
  headers: zero means the recommended header and a `DisableX` field turns one off.
  Two trust or propagation settings given together narrow each other (a request must
  satisfy both); with neither set nothing remote is trusted.
- **One list field.** A list that used to accumulate over several calls (search
  `Indexes`, crypto `Previous`, MCP `Tools`, queue `Queues`) is one field; callers
  with several sources join them with `slices.Concat`. An ark exports
  `[]webhook.Binding` and the application joins them the same way.
- **Routes.** A route's documentation is a `router.Operation` literal and every
  `XOperation` is a `router.Operation` variable. A second media type goes in
  `Alternatives`. AsyncAPI channels, messages, servers and operations are keyed maps.
- **Queries.** `query.Insert`, `InsertRows` and `Update` take `map[string]any`
  because Go cannot omit a literal's type on a generic map parameter; convert typed
  maps at the call. A stored filter is a function returning `query.Condition`.
  `query.Values(v, {Only, Except})` takes a `ValuesOptions` literal written on several
  lines; an empty `Only` still keeps every column.
- **Validation containers** take children as values: `Slice(element)`, or `Slice[E]()`
  for no element rules; `Map(keys, values)` with `nil` for a side without rules;
  `Struct[T](nil)` for no field rules. `CountWhere` takes a count schema.
- **Tools.** `mcp.ToolOptions` and `llm.ToolOptions` share `Description`, `Input` and
  `Available`. A nil `Available` offers the tool to everyone, so code that builds a
  policy never returns a nil function. `llm.RunOptions` is the last literal of `Run`
  and `RunStream`.
- **Generics.** The compiler does not infer a generic options type from another
  argument, so `webhook.Handle` and `webhook.Dispatch` return the non-generic
  `webhook.Binding`, and the functions of `auth.UserDriverOptions` are checked when
  the driver is built.
- **IAM parts** take the sub-package's own options (`iam.NewPassword(hasher, {...})`
  fills `password.Options`); a part that sets `Instance` or `Queue` fails
  construction because those belong to `iam.Options`. Token scopes and the function
  that limits who may grant them are one value, `apitoken.NewGrants(grantable, {Scopes: scopes})`. A standalone `federation` resolver signs users up only with its own
  `SignUp: true`; it does not inherit `Links`.

### Components, definitions and messages

**Components** (drivers, facades, anything with `Start`, `Stop` or `Run`) are
configured once, at construction, and have no setters afterwards. Constructors do
no lifecycle I/O and validate configuration after the merge.

- `NewFrom(client, <required settings the client lacks>..., options...)` wraps a
  native client. Its doc states which settings apply and who closes the client;
  some conversions take ownership. A conversion with nothing to configure takes no
  options. There is no `NewWith` or runtime struct.
- Middleware is `<pkg>.Middleware(required..., options ...Options)`.

**Definitions** (jobs, tasks, entries, steps, workflows, migrations, schemas,
queries) are immutable values, usually package-level variables.

- `New<Noun>(identity[, fn], options...)`; the function only when the definition
  carries code. Published definitions expose getters (existing `X()` or
  `XValue()` names), not setters.
- The first invalid input is kept and reported by `Err()`; registration (`Handle`,
  `Add`, `Handlers`) and use (`Dispatch`) return it wrapped with the package
  sentinel. Only `workflow.NewSignal` panics for domain validation.
- A handler belongs in the definition only when an engine replays it
  (`workflow.New`, `workflow.NewStep`); otherwise register it separately
  (`consumer.Handle(job, fn)`), so dispatch-only processes skip its imports.
- A zero `queue.Job[T]` is invalid: `Err` detects the missing identity, and
  `Handle` and `Dispatch` reject it with `ErrInvalidName` before registration or
  encoding.

**Outbound messages and requests** are plain exported structs written where they
are sent, with no constructor, options struct or getters: `mail.Message`,
`push.Message` and the `payment` requests (`CheckoutRequest`, `RefundRequest`
and the rest) go straight to `Send` or the payment client. The facade deep
copies the value (mail attachments detach their bytes, push data and mail
recipient slices are cloned) and validates the copy before the driver sees it,
so the caller may reuse or edit its value afterwards and fakes record detached
copies. `Validate` reports the first invalid field in a fixed order wrapping
the package sentinel without echoing input values; the payment requests also
refuse to encode to JSON while invalid, with an unchanged wire format. An
omitted mail From can come from Mailer defaults, applied to the copy so the
caller's value never changes. Push retention is per message: the facade zero
selects the sender default, a positive value overrides it and a negative value
disables retention. The driver receives only the resolved `SendConfig` (zero
for no retention), never the unresolved facade value.

**Workflows and steps** keep positional names and typed handlers, then options. A
nil handler is an `ErrNilFunc` domain error. Set `MaxDuration` before registration
(`Handlers` still reports its absence). Registration snapshots handlers.
`Step.Derive` copies name, function, policy and first error before applying a
literal, without reapplying defaults; use it for a local `Context.Step` policy.
Keep pointer handles, replay semantics, signals, runtime records and per-start and
per-wait options. `Child` acquires cancellation ownership only when it atomically
creates the run; joining preserves the existing run's owner and replay retains
that decision. Drivers lacking the guarantee return `ErrUnsupported` before
submission; Restate and Hatchet reject `Child`, and `Spawn` is detached work, not
a lifetime-equivalent fallback.

**LLM agents** use `NewAgent[Out](name, options)`. Any output type other than exact
`string` (including a named string) requires `Output`; validation runs after the
merge. Detach owned tool containers and rendered schema bytes at input and
publication, not schema implementations or captures. Keep typed `NewTool`, raw
driver records, separate model and embedder construction roles, `Run`/`RunStream`
options, fake APIs and conformance-suite options.

**LLM tools** keep positional name and typed handler, with `Description` and
`Input` as options (rule 10). Render and clone schema bytes before options apply.
Keep positional validation precedence and sticky errors. An `Available` of nil is
invalid; omission allows use. Availability has no cache: filter advertised tools
once per `Run`/`RunStream` and recheck after the concurrency slot, before
decode/Parse/handler; retain hidden tools guarded. Denial is the model-safe
`ErrToolUnavailable`; policy errors preserve causes under `ErrToolAvailability`
(execution also `ErrPermanent`) and never expose policy text. Resource
authorization stays in application handlers. Share schema, handler and policy with
MCP rather than writing tool converters.

**MCP tools** use `NewTool(name, typedHandler, options)`. Publish immutable
heterogeneous `Tool` values; handlers are positional and shared. Input parsing runs
once. Output rules describe the emitted object; adapters validate exact encoded
bytes rather than normalize output. Managed MCP uses
`validate.FromJSONSchemaStrict` for exact numeric comparisons; only
`validate.Errors` denotes a schema mismatch, while cancellation, malformed JSON and
validator resource refusals remain internal failures, never repair advice.
Annotations are hints, not policy. Preserve error identity in core and redact
internal failures at the adapter; only `ToolError` messages are client-safe. Keep
the SDK in the driver module. See the shipped MCP guide for wiring and security.

**Search definitions** use `NewIndex(name, key, options)` and
`NewQuery(index, text, options)`, both non-generic. Index lists are
copied at capture and publication; getters and `Schema` sort and deduplicate.
`Index.Err` is computed from the completed schema and key. `Query` keeps its first
error and copies owned containers. Custom `Indexer` implementations expose `Err`
as well as `Schema`; validate `Err` before capturing the schema. Raw `Schema` and
`Spec` records stay unchanged. The engine's `Indexes` lists every registration.

**Schedule entries** keep positional names and execution functions, then options.
A nil execution function is `ErrInvalidEntry`. `When` is required after the merge;
an invalid spec keeps the first error. Publication copies entry settings and the
immutable `Spec`, not execution functions, captures or `time.Location`. Overlap is
enabled by default (`DisableOverlap`); zero timeout is unlimited and a negative
timeout is invalid. Keep `Add` atomicity, registration order, `ErrRunning`,
Spec/DST/Next behavior and deferred jobs unchanged.

**Problem details** use `problem.New({...})` and `Details.Derive`. New defaults zero
status to 500, empty type to `about:blank`, then an empty title from the final
status. Derive preserves stored members, including inherited titles and decoded
absent status. Standard members have read-only accessors; `Extension` returns
value and presence and `Extensions` copies the outer map. Detach outer extension
maps and header slices on input and publication, not nested `any` values. Headers and extensions are replaced whole by a later literal (rule 5); to drop a
cause or a header, derive from a base that never had it. Plain JSON omits zero
status; HTTP completes it. Decode fresh state and assign only on success, clearing
unrelated old cause and headers. Matching is the stored Type/Status/Title tuple,
with normal `Unwrap`/`As` pointer and value behavior. HTTP status helpers use `New`,
so they store `about:blank` and match equivalent `New` constructions. Keep the
explicit 422 "Unprocessable Content" title. Raw zero and decoded absent members
retain absence; `Is` performs no normalization.

### Naming locals and formatting examples

Name published locals and ordinary parameters so imported package names stay
available: `store` and `files` when cache and storage share a scope, `app` for
application values (see [Application role](#application-role)), `table` for a
schema callback. Keep legitimate native SDK aliases and aliases that distinguish
two imported packages with the same declared name; remove an alias used only to
work around a local name. Apply this to source, tests, comments, skills, guides
and standalone website examples. Add no forwarding APIs or compatibility aliases
for naming.

Examples put every named function and function-literal body on a new line and its
closing brace on its own line, including collection-operation callbacks. Omit
generic type arguments Go can infer; keep them when inference cannot determine
them. Wrap a long fluent chain one call per line with the dot at the end of the
line, as in rule 6; keep short chains on one line. A multiline callback body does
not require a break before its method call.

**Package routes.** Every package that serves HTTP registers its routes on a
router: one `XHandler()` method per route, where custom paths make sense, plus
`Register(r *router.Router)` (or `Register<Set>` when one type owns several
route sets, e.g. `Application.RegisterProbes`). `Register` registers sensible
default paths and operations, applies no middleware or prefix of its own, and is
used as `routes.Group(prefix, pkg.Register)`, behind whatever middleware the
group carries. Its signature stays `func(*router.Router)` so the method value
works as a group callback and as a direct call. Protocol endpoints register
exact methods and are not `http.Handler` values: the MCP server registers
`POST` at the group path (`routes.Group("/mcp", endpoint.Register)`) and the
router answers every other method with 405. Packages whose routes are coupled by
fixed relative asset names (`swagger.Viewer`) offer `Register` only, with no
per-route handler methods. Only applications adapt foreign `http.Handler`
values, with `router.HTTP` (plus `http.StripPrefix` on a catch-all route when
the handler needs its prefix removed). There is no `Mount`.

**Handler operations.** Every exported handler (`XHandler()`, a `router.Handler`
value) ships an exported `XOperation` variable of type `router.Operation` in its own
package, written like `application.LiveOperation`: summary, description, tags,
every path/query parameter, the body schema, each response with its schema
(cookies and `Location` as response headers), and every problem the handler
returns through `Problem` with its real identity. Every registration passes it
as the last argument: `Register*` functions, templates, doc examples and guides.
A type that offers only `Register` (`swagger.Viewer`) passes unexported operations
inside it. Multi-method registrations carry no operation ID. A catch-all
(`{path...}`, `Any`) cannot export: avoid one, or pass an operation that sets
`Hidden: true`. Joining lists with a shipped operation is the caller's job, for
example with `slices.Concat`.
A module uses only operations and options of the core it requires.
Name path wildcards once per template: OpenAPI export rejects `/x/{id}` beside
`/x/{name}`. Document auth in the description and its 401/403 problems; `Security`
needs schemes the application declares. Test that the registered routes export
with no errors and that each operation has a summary and its statuses.


## Collection results

Return collections where callers process data results. Accept standard
containers or iterators where interoperability matters. Keep execution,
delivery, and lifecycle protocols explicit.

- Application-facing eager results and detached inspection snapshots use
  `collection.Slice` or `collection.Map`; deferred fallible data producers use
  `collection.TryLazySlice` or `collection.TryLazyMap`. Prefer native results
  over parallel convenience accessors that only wrap the same data.
- Keep raw driver contracts, SDK records, registration inputs, and HTTP stream
  inputs in their standard types unless their own contract requires a change.
  Collection producers supply `Iter()` at standard iterator seams.
- Preserve existing copy depth, ordering, nil/empty representations, and result
  envelopes. Wrapping does not copy. Page transformations affect the returned
  window, not server totals, ordering, or navigation tokens; diagnostic cursors,
  loss/reset information, and completion records remain authoritative.
- Lazy sources own cancellation, cleanup, and repeat-traversal behavior. Stop
  after yield returns false, and document repeated I/O, partial prefixes on
  errors, and source limits. Collection JSON materializes finite sources;
  it does not provide network streaming or automatic resource management.
- Before changing DTO fields, test JSON shape, inferred schema fidelity, and
  exact-type validation. Preserve custom-marshaler opacity unless the type
  explicitly declares its wire shape. Foundation modules remain stdlib-only.
  Eager collections declare `JSONSchemaType() reflect.Type`; lazy sources remain
  opaque. Use the explicit `validate.Named` adapter for logical
  container rules. It preserves source exact-type requirements and does not
  turn logical byte-element constraints into a base64 wire schema.
- Introduce collections to remove caller complexity, not to rewrite ordinary
  internal loops or invent enumeration contracts. Queue settlement, event
  dispatch, lifecycle callbacks, and useful value-plus-error outcomes retain
  their specialized semantics.


## Configuration

Per-area behaviour on top of the shared rules in [API shapes](#api-shapes).
Publication always detaches owned roots and containers, never live services,
loggers, native objects, providers, functions or closure captures.

- Zero numbers and durations use the default; `-1` means disabled or unlimited
  where that makes sense. Where an empty value must mean "off" (security headers),
  the zero value selects the recommended headers and a field named for the off
  state expresses off.
- Durations are `time.Duration`. Logging is `Logger *slog.Logger`, nil meaning
  `slog.Default()`; services get the logger from `app.Logger()`, never the
  `*application.Application`. One option name takes one type everywhere
  (`Telemetry *telemetry.Telemetry`, `Logger *slog.Logger`).
- **Application, event, memorytelemetry and app-owned MCP capture.** Use the domain
  parameter names `events`, `tools` and `store` and the
  [application role](#application-role). `Composer.MCPTools(prefix, options)`
  returns native `[]mcp.Tool` and attaches capture before startup. The prefix must
  be nonempty and is used directly for all app and telemetry names and CLI groups:
  `"app"` produces `app.info`, `app.logs` and `app.traces`; an empty prefix returns
  `mcp.ErrInvalidTool` before options or capture. The `Limits` option
  (`application.CaptureLimits`) sizes new capture. Composition explicitly selects
  and registers the returned tools; apply `Tool.WithAvailability` to copies for
  capability policy and keep resource authorization in shared typed application
  handlers. Core stays SDK-free. CLI metadata belongs to each tool, not a parallel
  catalog or protocol. `telemetrytest.New` forwards the memorytelemetry options
  once; its suite options stay separate.
- **Queue.** `NewJob[T](name, options)`, `NewConsumer(driver, options)` and
  `NewDispatcher(driver, options)`. Build job variants from a shared policy literal
  and a later local override (rule 5); there is no `Job.Derive`. Keep the
  `TimeoutValue` and `DescriptionValue` getters and the first job error with its
  existing timing. The dispatcher exposes only `Telemetry`/`System`; the consumer
  adds `Queues`, `UnknownNameAttempts` and `Events`. The consumer snapshots
  `Queues` and detaches the completed restriction at publication; empty consumes
  all handled queues. A nil `BackoffFunc` is a valid setting. `Handle` captures
  policy. Telemetry and event buses stay shared services, and nil telemetry
  resolves `Default` per operation.
- **HTTP construction** (auth, gate, client, link, middleware, `router.Recover`,
  server, session and telemetry's HTTP roles). Keep recommended defaults distinct
  from later normalization, especially explicit empty security headers. Store
  request hooks; never invoke them during construction or replay user options
  through delegating constructors. Webhook `Event.Map` returns a new
  credential-free definition with the same provider key. Run the original decoder
  before the pure, no-I/O conversion and preserve the first definition error; a
  nil conversion is a domain error. Conversion errors follow decoder semantics
  (503 or authenticated `ErrSkip`), never accept semantics (every error is 503).
  Prefer `Map` for application-owned queue DTOs over duplicate envelope decoding
  or a public Decode operation.
- **Auth guard.** Share one immutable `auth.NewGuard(provider, store)` across
  `Authenticator`, `Begin`, `Pending`, `PendingHandler`, `ChallengeHandler`,
  `ConfirmHandler`, `Fresh`, `RecentLogin` and `Logout`; `guard.LogoutHandler(...)`
  is the logout handler (a method, following the `XHandler` convention; there is no
  package-level `auth.Logout`). `Complete`, `Fail` and `Confirm` are unexported: a
  module registers `auth.Credential` values and core's handlers verify them.
  `Begin(r, subject, factors...)` returns an `Outcome` (Complete, Methods,
  Challenge, Response); on a session already logged in as that subject it adds the
  factors and skips second-factor checks. The guard owns session state: one session
  record under `arkoren:auth:session`, a pending login under `arkoren:auth:pending`,
  every transition regenerating the ID, and the provider asked on every request
  (not found or disabled is `ErrNoCredentials`, a changed `UserRecord.Version` too).
  Credentials (Method, Kind, Enrolled, Verify with a `jsontext.Value` input) are
  plain `SecondFactor` and `StepUp` list values so core never imports an ark; both
  registries keep registration order and reject duplicate methods. The attempt
  counter is reserved atomically before `Verify` and shared across methods;
  `ErrInvalidCredential` keeps the attempt, any other Verify error refunds it.
  Factor time is the guard's clock unless the caller supplies an earlier non-zero
  `Factor.At`, which is kept (a claim can age a factor, never refresh it); factors
  replace by (Method, Kind). `Fresh` needs an enrolled `StepUp` method's factor
  (any recent factor when the user has none); `Identity.Session` is set only by
  `Guard.Authenticator` and `RequireSession` guards credential routes. Each login
  also creates a `LoginRecord` (random ID kept in the session record's `login_id`)
  in one cache entry per subject under `arkoren:auth:logins`, written under a
  per-subject cache lock with bounded `CompareAndPut` and living for the guard's
  `SessionLifetime`, which must equal the session middleware's `MaxLifetime`;
  older records are hidden and pruned. The authenticator treats a missing record as
  `ErrNoCredentials`; `Logins`, `Revoke*`, `RevokeAll` and the forget hook manage
  them. Records hold the user agent and client address (`DisableDevices: true`
  drops both): personal data that never enters telemetry or events.
  `RequireLevel` and `Guard.RequireFresh` read the `Identity` from the context, so
  tokens with factors work; `ErrStepUpRequired` is 403. Authenticators,
  `Middleware`, `Require` and `Bearer` are non-generic over `auth.Identity`; the
  application user rides in `Record().Value` and is read with
  `auth.UserFromContext[U]` or `request.User[U]`. Check mutation errors before
  continuing; a request without a session returns `session.ErrNoSession`.
  Default session wiring stays handle-free. Custom context slots share one
  `session.NewHandle()` through the session options, the guard options and
  `request.WithSessionHandle`. A zero `Handle` restores the default slot; copies
  keep identity, separate allocations differ. `NewContextFor`/`FromContextFor` are
  typed low-level forms. Handles do not isolate cookies, storage or authorization.
- **ark/oauth and ark/iam.** `ark/oauth` logs in through `Guard.Begin` with a
  federated factor: `CallbackHandler(guard, resolve)` maps the verified
  `auth.External` to a subject string (an `auth.Resolver`), `NativeHandler` does the
  same for a Google or Apple ID token after `NonceHandler`, `guard.LogoutHandler()`
  owns the logout route, and a second factor redirects to the client's
  `ChallengeURL` or fails with `ErrNoChallengeURL`. `ark/iam` composes the guard,
  the packages and the routes (`web.Group("/", identity.Register)`, with
  `identity.XHandler()` for custom paths); its facade rules live in the
  `arkoren-codebase` skill. A client IP option overrides the direct-peer address
  for trusted proxy deployments.
- **Broadcast, cache, crypto, database/migrator, feature, hash, mail, payment,
  push, secret, storage and the in-process drivers.** The broadcast publisher
  options carry only `Telemetry`/`System`; the consumer adds `Events`. Crypto
  `Previous` copies the interface slice, not the drivers; mail `ReplyTo` replaces
  and copies addresses. `Mailer.Config` stays a detached reporting record, never an
  input. `memorysecret` copies map and byte slices. Payment and push select
  `Telemetry`/`Events`; secret selects both for facade provider operations and
  mutation notifications. Hash and crypto select `Telemetry` for metrics only,
  without context-bearing operation methods.
- **LLM, search, schedule and workflow components.** LLM model options hold
  `Telemetry`/`Events`/`Provider` plus `MaxTokens`/`MaxSteps`; embedder options
  hold the same three plus `Dimensions`/`Purpose`. `Config` stays a reporting
  record from both getters, not a constructor input. The search engine's `Indexes`
  are copied registrations. The
  scheduler sets `Logger`/`Telemetry`/`Events`; the workflow client sets
  `Codec`/`Telemetry`/`Events`; `NewRegistry` sets `Codec`/`Telemetry` for
  independent worker configuration. `memoryschedule` and `memoryworkflow` set
  `Logger`, keeping the workflow registry as the first required argument. Nil
  telemetry stays dynamic.
- **Native drivers.** Shared hosts, workflow drivers and runners, AWS SQS broadcast
  and OAuth clients each take their own role-specific options type, applied at the
  constructor's documented validation boundary; required nil host or registry
  guards keep their original timing. Settings-free constructors (Azure,
  filesystem, Resend, SNS and the native conversions documented without options)
  stay settings-free. PostgreSQL `NewFrom(pool)` takes no options: configure
  `pgxpool` first. MySQL and SQLite `NewFrom` take ownership and apply positive
  pool limits; Redis cache conversion and GCP `Stop` also close supplied native
  clients; other ownership rules are package-specific, not inferred from `NewFrom`.
  Native SDK records and hooks, runtime and per-call options, and conformance-suite
  options stay separate. The LaunchDarkly SDK runs at `Start`. The OpenSearch
  `Client` configuration hook runs once during `New`, never `NewFrom`; owned native
  creation and SDK validation run at `Start`, and its `Client` accessor is nil
  before creation and after `Stop` while borrowed access is immediate. OpenAI hooks
  run per request, and OpenAI `NewFrom` ignores connection settings but validates
  them as `New` does (API, strict schemas, embed batch size and request hooks
  apply). OpenFeature and LaunchDarkly `NewFrom` take no options. Cloud SDK
  credential and configuration loading keeps its context and fallback chain.
  Redacted `Config` records stay reporting only; add no universal settings getter
  and do not sanitize native objects recursively.
- **Driver details.** AES and ChaCha `AdditionalData` replaces and copies at input
  and publication; keys stay privately owned. Argon2 zero settings restore native
  defaults and bcrypt zero selects `DefaultCost` before clamping. Strict schemas and
  PKCE are on by default (`DisableStrictSchemas`, `DisablePKCE`) and OpenAI
  `MaxRetries` uses `-1` for none. Temporal `NewFrom` honors `DisableWorker` and
  `WorkerStopTimeout`; a nonzero native worker timeout wins. OpenFeature outer maps
  and OAuth `Scopes`/`Audiences` copy at input and publication, not nested values.
  The Google client's `HostedDomain` checks the verified `hd` claim, not only the
  chooser hint. Other OAuth presets have no options, and OAuth `Config` is redacted
  diagnostics only.

## Lifecycle and context

- At the top of each composition function or factory callback, bind the app
  handles it uses to direct locals: `events := compose.App().Events()`,
  `logger := compose.App().Logger()`, and `telemetry := compose.App().Telemetry()`.
  Add a blank line after this group, before construction and wiring. Extract only
  handles actually used; retaining only `app := compose.App()` is not a substitute.
  Keep an app local when using app-owned operations such as probe handlers.
  Apply this convention to templates, examples, and guides too. Preserve imported
  package names: choose another descriptive local if a handle would shadow one.
- Process entry points use `application.NewSignalContext(parent)` and immediately
  defer its stop function, including around startup failures. It delegates SIGINT
  and SIGTERM cancellation to `os/signal.NotifyContext`; stop releases signal
  registration even after parent cancellation. It leaves terminal settings and
  echoed `^C` unchanged. Keep signal workers and terminal detection out of
  generated entry points.
- I/O lives in `Start(ctx)` (connect), `Stop(ctx)` (release; with an expired
  ctx it still releases everything, and its doc says what it waits for), and
  `Ping(ctx)` (readiness). No `Shutdown` or `Close` aliases.
- Drivers never import `application`; composers wire `Startup`, `Cleanup`,
  `Run`, and `Check`. No `Component` functions or driver context-key options. Session
  lookup alone has request.WithSessionHandle for its per-call role.
- `application.New` resolves settings without lifecycle I/O. `Start` and `Run`
  accept ordered `ComposerFunc` callbacks. Composition completes before startup
  callbacks, then supervised runners and background checks launch. Only composers
  register lifecycle work; applications expose control and observation.
  `application.Run(ctx, app, compose...)` and `application.Start` build the
  application from a root `*Provider[*Application]` on one composer: providers
  its settings use are ordinary providers whose cleanup the application owns,
  and `compose.App()` while it is still being built panics with
  `ErrProviderCycle`. Nil provider panics `ErrNilFunc`; a nil result returns
  `ErrNilApplication`; build failures report once on stderr.
- Compose modules with typed function arguments and return values. Register
  cleanup once at the acquiring owner, immediately after acquisition. Cleanup
  runs in reverse order on composition failure, startup failure, and shutdown,
  before telemetry finalization. Startup callbacks may register acquired cleanup;
  they cannot add startup callbacks, runners, or checks.
- `Composer.Defer(func())` registers an infallible release on the Cleanup stack,
  not at the end of the composing Go function. It is valid during composition
  and executing Startup callbacks. `MustDefer(func(), error)` combines successful
  acquisition with Defer and aborts through Require on error; it is composition-only
  like Must. Failed acquisitions register nothing and own their partial cleanup.
  Both reject nil successful releases; use Cleanup for context-aware/fallible
  releases. Preserve reverse ordering, once-only execution, and panic handling.
- Application lifecycle failures are reported by the application before telemetry
  finalization. Rollback logs the startup/composition cause with cleanup errors;
  shutdown logs cleanup and runner-wait errors before stopping telemetry. Callers
  use Run's result for exit status or recovery, not duplicate post-Run logging.
  Pre-start failures and telemetry-finalization failures reach the configured
  handler only; the latter bypass the failed exporter.
- Starting is dispatched after composition and successful telemetry startup,
  before user Startup callbacks. Listeners registered during composition can
  log through active application telemetry. Composition/telemetry-start failures
  dispatch Failed without Starting. There is no built-in app starting log.
- `application.Provide(build func(*Composer) T) *Provider[T]` declares a value the
  process holds exactly once (router, database). `Composer.Use(provider)` accepts
  only a `*Provider[T]`, runs `build` on first use in a composition and returns
  the cached value afterwards, keyed by the provider pointer and scoped to one
  `Start`/`Run`, so applications never share values. Everything else is an
  ordinary constructor; one that registers lifecycle is an exported
  `New<Thing>(composer, args...)` returning a fresh instance. A provider calls
  `Use` on its dependencies before registering its own Startup/Cleanup, so
  dependencies start first and stop last. Re-entering a provider that is still
  building panics with `ErrProviderCycle` naming the type chain; a nil build
  panics with `ErrNilFunc` at `Provide`; a failed build (Must/Require abort) is
  never cached. Use is composition-only (`ErrInvalidPhase` otherwise). `Composer.Supply(provider, value)` sets a provider's value for the composition without running its build, so its Startup/Cleanup/Check never register; it panics `ErrNilFunc` for nil and `ErrInvalidPhase` outside composition, for a provider already built or supplied and for one still building. It is for tests: a test root provider passed to `application.Start` supplies values (the root is built first) and returns `compose.Use(server.App)`; `arkoren check` allows `Supply` only in `_test.go` files. Root
  `ComposerFunc = func(*Composer)` remains an alias for `Start`/`Run`.
- Conditional wiring is a plain Go `if` on `composer.App().Debug()` (the
  construction-time flag, independent of environment or log level) or
  `composer.App().Environment()` (exact match). There are no `UseWhen`,
  `UseIn`, `UseInAny` or `UseDebug`, no `Factory` or `Action`. Errors abort
  through Must/MustDefer/Require. A `Run` whose only runner returns nil ends the
  application cleanly, which one-shot commands such as migrate rely on.
- `Composer.Must`, `MustDefer`, and `Require` abort synchronous composition with a private,
  execution-specific panic recovered into the original error by `Start`/`Run`.
  This is the explicit exception to ordinary returned-error handling. Do not use
  these helpers in runners, startup callbacks, cleanup, or spawned goroutines.
  Unrelated composition panics propagate after acquired cleanup.
- A function takes `ctx` first only when it does I/O, may block, or must
  respect cancellation.
- Context helpers are `NewContext`/`FromContext` (`New<X>Context`/`<X>FromContext`
  when a package stores several). A package-level `With*` is always an option.

## Naming

- Driver types are `Driver` (one per package; `awsbroadcast` has `SNSDriver`
  and `SQSDriver`), interfaces are `*Driver`, receivers `driver`, `Config`
  parameters `config`. Receivers are full lowercase type names, never `c`.
- Native accessors: `Client()`, `DB()`/`SQL()`, or `Connection()`. Facades
  expose `Driver()` and `DriverAs[T]()` methods.
- Names never repeat the package (`cors.Options`, `cache.ErrNotFound`).
- American spelling (`canceled`). Canonical initialisms (`ID`, `URL`, `HTTP`, `TTL`).

### Application role

Import `arkoren.dev/core/application` with its declared package name. Outside
that package, name application instances `app`, for example
`app := application.New()`. Same-package receivers may remain
`application`: they do not shadow an import of their own package. Keep the
general anti-shadowing and import-alias rules above for every other role.

## Errors

Persistent application key inputs use `arkoren.dev/foundation/key`: encryption
drivers and link/cursor signing take `key.Shared` with exactly 32 bytes, including
previous keys; use independent secrets for each purpose. VAPID and Apple Sign In
take ECDSA P-256 `key.Signing`; Apple keys remain Apple-issued. X25519
`key.Exchange` supplies native keys to existing protocols; callers own peer
authentication and KDF domain separation, not raw ECDH encryption keys. Keep
signing and exchange identities separate; the key package has no derivation API.
Preserve zero-value
rejection at consumer boundaries. Import raw/native material only through the key
constructors; keep format validation and ownership there. Provider-issued API and
webhook credentials retain their provider-specific representations. Generate new
material only during explicit provisioning, never to repair a missing startup key.

TLS identities and public CA bundles use `foundation/certificate`, independently
of application keys. Keep native `tls.Config` as the transport-policy interface:
the server `TLS` option enables HTTPS and `client.Transport(base)` preserves a native
transport's TLS settings. `client.NewTransport(config)` clones the current native
default and shallow-clones the supplied TLS config; nil preserves default TLS.
Retire its owned pool through `http.Client.CloseIdleConnections`.
`Bundle.Pool` is private-only; `Bundle.SystemPool` adds system roots and reports
loading failures without private-only fallback. Neither changes OS trust.
Loading checks material and key matching, not hostname,
time, purpose, or external trust. Configure native values before sharing them;
native configurations and callbacks remain shared. Root provisioning and system
trust are explicit CLI actions, never startup repair or a loader side effect.

- Sentinels are `ErrX` variables; wrap with `%w` naming the operation; compare
  with `errors.Is`/`errors.As`. Drivers map backend not-found to the contract's
  `ErrNotFound`.
- Errors arkoren owns with HTTP meaning are `problem.Details` sentinels
  (`request.ErrInvalidJSON`), rendered by the router, and carry a string-literal
  a string-literal `Type: "tag:arkoren.dev,2026-09:<module>:<package path in module>:<kebab name>"`
  in their `problem.New` literal, with explicit `Title` and `Status` fields
  for review; the generic templates in `foundation/problem` stay
  `about:blank`. Domain and contract
  sentinels stay plain errors; applications map them with `http/middleware/errormap`.
- Request data is parsed with a `foundation/validate` schema through
  `request.ParseJSON`, and that same schema is the operation's body schema. Every
  failure a client can cause is a `problem.Details` sentinel with a stable
  `Type`, rendered by the router; handlers write no ad-hoc validation, plain-text
  or hand-built JSON error bodies. Exceptions are protocol-fixed formats (probe
  bodies, MCP JSON-RPC, OAuth redirects), and a plain `http.Handler` without a
  router (Prometheus) writes the problem document itself.
- Never discard an error silently; after a side effect, write `_ =` with a
  comment saying why.

## Async packages

`queue`, `broadcast`, `schedule`, `workflow`, and `event`:

- Names of jobs, tasks, entries, steps, workflows, and signals are `[a-z0-9-]`,
  1–64 bytes, no edge hyphen. Event and broadcast names are dotted identifiers;
  patterns add `*` and a final `#`. `internal/name` validates both.
- `Listen` registers a fan-out listener and returns `(Unsubscribe, error)`;
  `Handle` registers the single handler; `Publish` (broadcast) and `Dispatch`
  (events, queue) send; `Run(ctx)` blocks until ctx ends (fits `compose.Run`).
- `Permanent(err)` stops retries (`ErrPermanent`; in `llm` it ends a `Run`). Sentinels keep one meaning:
  `ErrInvalidName`, `ErrDuplicateName`, `ErrUnknownName`, `ErrRunning`.
- Queue `JobFailed` follows successful terminal settlement, not merely a failed
  handler. Shutdown rescheduling bypasses the immediate retry cap without
  discounting reported attempts. Scheduler Run retains ownership through drain;
  detached executions must cooperate with their own deadlines and cancellation.
- Only `application` publishes lifecycle events. Components that report what happened
  take an `Events *event.Bus` option (nil publishes nothing), publish package-level
  `event.NewTopic` topics (`event.NewSignal` without data) named
  `<area>.<noun>.<past-participle>` with `bus.Emit` (`bus.Signal`) after the
  outcome is known, and never let a listener change it.
  Free functions publish nothing (their caller does), runner exits are left to
  `application.Failed`, drivers never publish, and payloads carry no secrets, tokens,
  session IDs, contents, or full URLs.
  Mail, payment, push, search, secret, and LLM operation notifications use bounded failure
  classifications instead of raw errors. They report API observations, not
  settlement, delivery, atomic index updates, or external credential rollout.

## Telemetry

Inbound HTTP trace propagation defaults to TrustNone, including an explicit nil
TrustRemote policy. Opt into TrustInternal, TrustedNetworks, or another predicate
only when the deployment establishes trust; a proxy's private peer address alone
does not establish trust in client-supplied trace headers. Secureheaders omits
HSTS by default; applications or ingress operators explicitly choose a policy
after establishing HTTPS. Keep the generated starter on these package defaults.

Core facades doing I/O take a `Telemetry` option (role-specific for messaging and
LLM). Without an explicit service they follow
`telemetry.Default()` per call and cost nothing when off. Never record
payloads, keys, addresses, or secret values; personal identifiers are opt-in.
Database query text is off by default. `QueryText: true` exports compiled SQL
verbatim, including literals and comments; enable it only for SQL audited as safe
to export. Separate bound arguments do not make SQL text itself private.

Hash and crypto keep their contextless APIs and record aggregate metrics only,
without synthetic root spans. Record each logical operation once: a hash mismatch
is not a backend error, and successful previous-key decryption is not a failed
decryption or proof of persisted rotation. Secret facade instrumentation covers
facade calls; raw driver access bypasses it.

SpanRecorder.Parent reports the actual backend-selected parent, including native
context precedence. Decorators forward it. Observer snapshots use that result
rather than infer the parent from the incoming facade context.

Workflow client spans observe commands and result waiting; worker spans observe
actual step attempts, not replayed orchestration or terminal execution. Configure
both processes independently. `StartSpec.Trace` is a copied serialized carrier,
separate from application Metadata; drivers forward it deterministically and
Registry.NewTraceContext extracts it only at native attempt boundaries. Keep
run IDs, payloads and metadata out of automatic telemetry. Upgrade Temporal
workers before enabling traced producers; old workers cannot decode traced
envelopes. Client events remain local action observations, not terminal events.

Span names: where an OpenTelemetry semantic convention defines the name,
follow it exactly (HTTP `{METHOD} {route}`, messaging `{operation}
{destination}`, database `{OPERATION} {collection}` with uppercase operations
such as `SELECT`, `LOCK`). Every other span is `{component} {operation}`, both
lowercase, the operation one snake_case word or phrase (`cache get`,
`cache try_lock`, `schedule run`), never a name, key, or other value; those go
in attributes (`arkoren.<component>.<field>`).

## Code

- Use string-backed enums with explicit string constants for API, configuration,
  and stored values, so their representation does not depend on declaration
  order. Keep numeric `iota` for internal states, AST tags, and bit flags;
  intrinsically numeric protocol values stay numeric. Preserve each API's empty
  zero behavior: document whether `""` is invalid, unspecified, or selects a
  default, separately from explicit values such as `"auto"` or `"unknown"`.
  Normalize defaults at the owning boundary; distinguish empty values from
  explicit constants and document changes to persisted representations.
- JSON is `encoding/json/v2`. Prefer `cmp.Or`, type switches, `maps.Clone`,
  `slices.Clone`, `strings.CutPrefix`, `strings.SplitSeq` over hand-written loops
  and single-use helpers. Guard clauses, no `else` after `return`.
- json/v2 writes map members in random order. Pass `json.Deterministic(true)`
  whenever the bytes matter beyond one decode: returned as a documented payload,
  compared, hashed, signed, used as a key, cursor, ETag or deduplication input,
  re-encoded under replay, or written to exported or golden output. That
  includes `any` and generic values (they may hold maps) and raw JSON embedded
  in a deterministic document, which the outer option does not reorder. A
  `MarshalJSON` method that calls `json.Marshal` drops the caller's option;
  prefer `MarshalJSONTo`. Test with several keys over repeated encodings: one
  run, or a few keys, can pass by chance.
- CLI output follows the shapes in [CLI output shapes](#cli-output-shapes).
- Value types holding maps or slices return modified copies; copy caller-owned
  input before keeping it and internal state before returning it.
- Detach owned containers at publication as well as input capture. Retained
  construction drafts must not change published settings. This is not recursive
  cloning of arbitrary `any` values (including schema defaults), functions,
  closure captures, clients, or service pointers; preserve their ownership rules.
- Document every exported identifier and struct field; comments start with
  the name and are full sentences.
- Packages and drivers that need tables ship `Migrations()` with short ids and
  never run DDL; the rules (groups, the `Instance` option, tables, readiness check)
  are in the `arkoren-codebase` skill under Decisions.
- Cache facades take immutable `cache.Key[T]` values. Prefer `NewKey[T]` with
  an exact name; use optional feature-owned `cache.Namespace[T]` definitions
  when related keys need a shared prefix and inherited TTL. Names are literal:
  the default `:` separator joins namespace and entry names without escaping
  or normalization. Set TTL and separator in the options literal;
  `Derive` publishes independent variants, and `Subnamespace` composes a child
  prefix. Zero TTL means no expiry; reads do not refresh it. Namespaces do not
  isolate storage or provide bulk operations. Counters take `Key[int64]`;
  counter-window and lock-lease durations retain their separate semantics.
  Dots within names and standalone NewKey bytes stay unchanged. Preserve deployed
  dot-default joins with `Separator: "."`; changing receipt names can admit replays,
  and Remember leases must follow the same final key. Built-in session/rate-limit
  namespaces already select colon explicitly and need no migration. Raw
  drivers continue to accept opaque strings and bytes.
  Guarded writes use `Driver.CompareAndPut` as one atomic comparison/write;
  wrappers transform both `Match.Key` and `Entry.Key`. Preserve mismatch
  nonmutation and uncertain-error semantics rather than falling back to Put.
- Feature evaluations and memory setup share `feature.NewFlag(name, fallback)`
  definitions. `Value` and `ValueDetail` take the definition and subject;
  memory `Set` and `SetFor` take that same definition and a matching value.
  Zero/empty definitions are invalid. Provider schemas remain external;
  preserve runtime conversion checks and fallback/error behavior.
- Secrets are named by `scheme:name` references (no `?field`/`?version`).
  Readers share immutable `secret.NewSecret[T](reference)` or
  `secret.NewBinding[T](key)` definitions (a binding resolves through
  the `Bindings` option (a lookup) and is `ErrUnbound` when unset; no defaults) and
  call `store.Get(ctx, definition)`; the store never parses references, the
  `secretmux` driver routes on the scheme. Drivers carry bytes; decoding lives in
  the definition by `T`: string (UTF-8, one trailing newline dropped), `[]byte`,
  `encoding.TextUnmarshaler`, else JSON. Read-only sources and text-only backends
  return `secret.ErrUnsupported`. The definition binds the reference and
  decoding type, not a value or pinned version. Raw
  drivers retain `Reference` and `Value`. JSON-compatible schema drift can
  still decode successfully; definitions do not enforce a provider schema.
  Preserve provider version strings. Concrete versions identify immutable
  payloads within one existing logical secret. Permanent deletion and recreation
  can reuse selectors. Recovery restores the retained secret instead.
- HTTP session fields use immutable `session.NewField[T](name)` definitions
  shared by reads, writes, and deletes. Validate definitions with `Err`; handle
  `Put` and `Delete` errors before proceeding. Decode persisted JSON as the
  field's type, but reject mismatched in-memory Go types rather than converting
  them through JSON. Preserve physical field names and the persisted format.
  Fields do not own TTL: middleware owns session renewal and absolute lifetime,
  independently of the cache namespace's write TTL. Shared field definitions
  do not isolate identity slots: every auth.Guard on one physical session shares
  the fixed arkoren:auth:session and arkoren:auth:pending entries. Guard writes
  then rotates; Logout deletes then rotates, retaining unrelated fields.
  Preserve raw persisted JSON and middleware TTL; the exact-bytes persistence
  test guards the session record shape.

Optional `secret.Namespace` (not generic: its `Secret[T]` method picks each leaf's type), `feature.Namespace[T Primitive]`, and
`session.Namespace[T]` compose ordinary definitions, not namespace-bound stores.
Prefer standalone definitions first. Secret requires positional prefix and
separator (`NewNamespace("aws:tenants", "/")`; the prefix carries the scheme); feature takes
prefix and exact inherited fallback; session takes prefix. Feature/session
default to `:`. Their non-generic options configure only `Separator`; `Derive`
and `Subnamespace` publish detached variants. The parent separator joins the
child prefix before options change future joins. Empty prefix/child and zero
namespaces are invalid; inherited errors reach leaves. Child Secret/Flag/Field
takes no options; Flag has no fallback override. Names are literal, empty separator
concatenates, and numeric suffixes require explicit string conversion. Validate
or encode untrusted components to avoid ambiguous joins; no escaping, provider
registration/schema, isolation, or authorization is added. Session field
namespaces differ from the session `Namespace` option (a `cache.Namespace[jsontext.Value]`) for
whole records and never alter TTL, handles, identity APIs, or arkoren:auth:user.
Check secret provider naming constraints and prefer feature subject targeting
over dynamic keys unless those flags exist. See the corresponding consumer
guides for provider qualifications and migration examples.

## CLI output shapes

**Rendering.** Every CLI-authored document is JSON. Only `console.Format`,
reached through `env.Result` or `WriteJSON`, turns it into text, and only when
the destination stream is a terminal; `--json`, `--compact` or a pipe keep JSON.
Commands write no text of their own, except help, prompts, raw key exports and
`map --text`. Keep stdout failure precedence. Text shortens what a reader does
not need exactly and JSON never does: a 64-character revision or fingerprint
prints as its first 12 characters, and a path under the working directory
prints relative to it (`console.Style.Dir`); a step's `command` stays exact.

**Shapes.** Each command uses exactly one.

- **Local actions** (`new`, `add *`, `skills install|update`, `key generate`,
  `certificate generate`, trust) use the result envelope in this order:
  `summary`, `ok` or `dry_run`, command fields, `changes`, `warnings`,
  `next_steps`. `changes` holds `console.Change` records whose action is one of
  `create|edit|remove|write|require|tidy`; every file a command changes is a
  change, never a counter such as `written_files`. A change path is
  project-relative for project files and absolute for any other file. A dry-run
  summary starts with "Would" and must predict the real outcome: a preview that
  would fail on conflicts says "Would fail: ...", sets `ok` false, lists the
  conflicts as `problems` and ends with the exit status the real run would have.
- **Local checks and reports** (`check`, `key check`, `certificate check`,
  `skills status`) always carry `ok` and `problems`, an empty array when ok. A
  `console.Problem` is `{rule or field, path, line, message}`. Invalid material
  or a stale installation is a problem with `ok` false and exit 1; only a
  failure to read a file the user named is an error. `status` reports health in
  `ok`; `state` is a lifecycle word and `status` an outcome. `type` is only an
  error type; key commands say `kind`.
- **Listings and inventories** (`tools`, `map`, `--version`) are plain data
  with no summary.
- **Errors** are `{"error": ErrorReport, "next_steps": [...]}` on stderr, and
  **warnings** are `{"warnings": [...]}`.
- **Follow** output is NDJSON. **Remote tool results** pass through unchanged
  and use the generic renderer. Shipped MCP list tools return
  `{items, truncated[, cursor]}`; the renderer prints that as a bare table, so
  new shipped tools keep that wrapper and flat item records. A cursor list
  signals more records with `truncated` alone, never a second flag. Tools emit
  absolute RFC 3339 times only, plain numbers (`duration_ms`, `heap_alloc_bytes`)
  and no relative or derived duplicates such as `age`, `next_in` or a duration
  string; the CLI adds "(5s ago)" and readable units. Omit empty containers.

**Next steps.** `next_steps` is always a top-level array of `console.Step`
(`{text, command}`), on successes and errors, never nested. `text` is one
imperative sentence. `command` is present only when a single exact, pasteable
command performs the step; quote values with `console.Quote`. A step that needs
a value or judgment from the reader is text only. When a nested state reports an
error (`tools` with an unreachable or unconfigured inspector) keep the nested
error data and hoist its steps to the top-level `next_steps`.

**Warnings.** A `console.Warning` (`{message, details}`) is something a
successful command left alone, such as unchanged system trust. It is a top-level
`warnings` member, rendered `! message` with details as bullets, never a step.
The trust commands' stderr document is the same shape.

**Errors.** `error.message` says what went wrong and never what to do; every
remedy is a step. `error.type` is always set from the closed list below, and the
exit code follows the type (`console.ExitCodeFor`). A remote tool's own type
passes through, except `usage`, `not_configured` and `unauthorized`, which would
change the exit code and become `tool_error`.

| Type | Meaning | Exit |
| --- | --- | --- |
| `usage` | Unknown command, missing or surplus argument, unknown or malformed flag | 2 |
| `not_configured` | A required setting such as the inspector URL is absent | 2 |
| `unreachable` | The inspector did not answer | 1 |
| `unauthorized` | HTTP 401 | 4 |
| `invalid_input` | The server rejected the request, or a named file is missing | 1 |
| `file_conflict` | Existing files block a local action; nothing was written | 1 |
| `tool_error` | A remote tool or protocol failure without a type of its own | 1 |
| `internal` | An unexpected local failure | 1 |

Return failures with `console.Fail(type, steps, format, args...)` or
`console.UsageError`; `remote.DescribeError` classifies everything else
(`ToolFailure` marks remote-path failures as `tool_error`). Do not hand-write a
type or an exit code. A usage error names the argument or flag at fault and the
accepted values, never echoes a pasted value, and gets a "See usage" step with
`arkoren <command> --help` unless it supplies its own. Bare command groups print
their help to stdout and exit 0. An abbreviated default view ends its steps with
the same command line plus `--verbose` (`console.VerboseStep`; a bearer token
in the line is replaced by `$ARKOREN_MCP_TOKEN`).

**Flags.** Messages, steps, help text and guides spell flags with two dashes
(`--url`, `--dry-run`); single-letter flags keep one (`-f`). The parser still
accepts a single dash.

**Report types.** A report is a struct whose fields follow reading order, never
`map[string]any`; shared types (`Change`, `Action`, `Step`, `Warning`,
`Problem`) live in `console`. Add no field that is always true or false, except
`ok` on a check: a failure is otherwise an error. Long lists stay lists of plain
values. Default reports use counts and concise diagnostics, and `--verbose` adds
file inventories, schemas and safe build identifiers. Keep conflict paths as
data, not comma-joined messages; previews print one stdout report with their
exit verdict. Preserve remote payloads, raw exports, redaction and trust
warnings in every mode.

**Adding a command.** Pick one shape, add a text-mode golden test
(`cmd/arkoren/terminal_test.go`) and a JSON shape test, and update the field
description in the CLI guide under
`cmd/arkoren/skills/arkoren/references/guides/cli/`.

## Tests

- Standard `testing` only: `t.Fatal`/`t.Fatalf`, no assertion libraries.
  `t.Parallel()` first unless state is shared; `t.Cleanup`, not `defer`.
- One test function per scenario, named for it (`TestSessionRegenerateChangesID`).
  No table-driven tests. Avoid `t.Run`; use it only to group scenarios that
  share setup. A loop over plain values is fine for several checks on one
  result, or for inputs that all expect the same outcome under a name saying
  what they share (`TestEntryValidNames`); values needing different
  expectations make a table test, so split them.
- External test packages (`package foo_test`) by default.
- Control time with `testing/synctest`; drivers and fakes take no clock options.
- Each contract has `<contract>test.Run(t, newDriver, layers ...Options)`, which
  every driver calls; infrastructure-backed drivers skip it under `testing.Short()`.
  Suite options are an `Options` literal and express what a vendor cannot do
  (`ErrUnsupported`), never different semantics; a spec gap is settled in the
  contract's doc. What a vendor cannot do is a `DisableX` field (`llmtest.Options`:
  `DisableEmbeddings`, `DisableImages`, `DisableDocuments`, `DisableReasoning`,
  `DisableStructuredOutput`, plus `Model` and `EmbeddingModel`; `authtest.Options`:
  `Timeout`, `Invalid`, `Identity`, where a nil `Invalid` skips the
  invalid-credential checks; `telemetrytest.Options.Reader`).
- Every operation lives in the contract's `Driver`; a vendor that cannot do one
  returns `ErrUnsupported`. No optional capability interfaces and no type
  assertions for extras: wrappers embed or forward the whole `Driver`.
- Contracts with effects leaving the process (mail, queue, broadcast, workflow,
  schedule) offer a `Fake`: `New()`, `Assert<Verb>(t, handle, preds...)` with
  the typed handle, past-tense accessors (`Dispatched()`), `Drain`, `FailNext`,
  `FailWith`, `Reset`. `llm` has no memory driver; `llmtest.Fake` scripts replies
  (`Reply`, `ReplyToolCall`) and records `Generated()`/`Embedded()`. Use fakes or memory drivers; hand-roll only vendor SDK fakes.
- Tests configure values with the same literals as production code (rule 3
  applies); they may change how a value is configured, not what they assert.
- HTTP: `httptest.NewRequest` with `handler.ServeHTTP`, or `router.Record(req)`.
