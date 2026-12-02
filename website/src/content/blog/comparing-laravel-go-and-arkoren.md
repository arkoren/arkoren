---
title: "Laravel Go and Arkoren: Two Ways to Build Ambitious Go Applications"
description: "A constructive, source-level comparison of Laravel Go and Arkoren across module boundaries, application wiring, HTTP, data access, durable workflows, security, testing, and coding-agent ergonomics."
publishedAt: 2026-12-02
category: Architecture
authorDesk: "Laravel shaped how many of us think about developer experience. Seeing Taylor Otwell bring that philosophy directly to Go 1.27 is exciting for the whole ecosystem, and comparing our two designs side by side makes the real architectural trade-offs much clearer."
behindPost:
  title: "Read from the source, not the landing pages."
  text: "Every comparison in this article comes from inspecting both the Laravel Go 0.x framework and starter repositories alongside the Arkoren workspace, focusing on where the two designs converge and where they intentionally part ways."
readingShelf:
  - title: Laravel Go
    description: "Official Laravel Go overview and documentation."
    href: https://laravel.com/go
  - title: Introducing Laravel Go
    description: "Taylor Otwell's announcement of the Laravel Go beta."
    href: https://laravel.com/blog/introducing-laravel-for-go
  - title: Laravel Go on GitHub
    description: "The laravel/go-framework source repository."
    href: https://github.com/laravel/go-framework
  - title: Choosing Arkoren
    description: "Fit, trade-offs, and application responsibilities."
    href: /docs/guides/about/choosing-arkoren
explore:
  - title: Explore application composition
    description: "How Arkoren structures providers, startup, runners, and cleanup."
    href: /docs/guides/application/composition
  - title: Compare durable workflow drivers
    description: "How Arkoren's workflow contract maps onto Temporal, Restate, and Hatchet."
    href: /docs/guides/workflows/overview
  - title: Read the validation guide
    description: "Reusable, standard-library-only schemas across HTTP and internal callers."
    href: /docs/guides/validation/overview
author:
  name: Erik C. Forés
  title: Sr. Cloud Technical Lead
  url: https://erik.cat
  avatar: ../../assets/images/authors/erik-avatar.webp
  company:
    name: HP
    url: https://hp.com/
---

[Laravel Go](https://laravel.com/go) just [landed in beta](https://laravel.com/blog/introducing-laravel-for-go). Seeing Laravel arrive natively in Go is genuinely good news for Go developers. Both Laravel Go and Arkoren target Go 1.27, both build directly on `net/http`, both are pre-1.0, and both owe a real debt to Laravel's conviction that application libraries feel better when their pieces are designed to work together.

Yet once you open the source code of `laravel/go-framework` and `arkoren/arkoren`, a clear divide appears. Laravel Go is an **integrated, full-stack web framework**: one module, one cohesive set of conventions, and a direct path from routing and Inertia views to database models, queues, and workflows. Arkoren is a **modular application toolkit**: independently versioned contracts, standard-library foundations, separate vendor drivers, and opt-in domain arks that you can adopt one piece at a time.

Neither bet is universally right. Each solves a real set of problems well and accepts real trade-offs to do it. Comparing the two across six areas of actual source code shows where each design shines, where it adds friction, and what each project can learn from the other.

## Two Architectural Bets

The difference starts in `go.mod`.

Laravel Go ships as a single module, `go.laravel.com`. Its `go.mod` declares 18 direct requirements, including PostgreSQL (`pgx/v5`), MySQL (`go-sql-driver/mysql`), SQLite (`modernc.org/sqlite`), Redis (`go-redis/v9`), OpenTelemetry, and `godotenv`. Database drivers live as subpackages inside that module, and applications register the drivers they want in `bootstrap/app.go`. Go's linker still excludes packages your binary never imports, so your compiled binary does not automatically link every database driver, but the single framework module carries a broad dependency graph and moves together on one version.

Arkoren splits the same surface across independent modules. In the committed `go.work` workspace, there are 48 modules: `arkoren.dev/core`, 7 standard-library-only `foundation/*` modules, 34 `driver/*` modules, 3 opt-in `ark/*` modules (`ark/iam`, `ark/mcp`, `ark/oauth`), and 3 commands. `core/go.mod` has zero third-party dependencies; it requires only five Arkoren foundation modules. Vendor SDKs live behind separate driver modules that implement core contracts.

| Dimension | Laravel Go | Arkoren |
| --- | --- | --- |
| Distribution | Single framework module (`go.laravel.com`) | Multi-module workspace (`core`, `foundation/*`, `driver/*`, `ark/*`) |
| Core third-party dependencies | 18 direct requirements in framework `go.mod` | Zero in `core/go.mod` and `foundation/*` |
| Adoption model | Full-stack application structure from day one | Adopt one package or wire the full toolkit |
| Release cadence | Coordinated single framework version | Independent per-module versioning |

**The trade-off:** Laravel Go minimizes decision fatigue and version skew. One `go get` gives you a tested, coherent stack where routing, sessions, models, queues, and tracing already know about each other. Arkoren protects your dependency graph and lets you adopt validation, queries, or a queue contract inside an existing service without reorganizing your project, at the cost of managing more module boundaries and wiring pieces explicitly.

## Application Wiring and Lifecycle

Both projects reject reflection-heavy dynamic DI containers, and both try to keep Go code readable. They diverge on how dependencies travel through a running application and how startup and shutdown are supervised.

### Service lookup vs. composition-time providers

In a Laravel Go starter application, `main` calls `laravel.Run(bootstrap.Options())`. Shared dependencies are constructed once via `Services: laravel.BuildServices(services.New)` and attached to the application scope. At runtime, handlers, jobs, listeners, and console commands pull them out of `context.Context` through `laravel.ServicesOf[T](ctx)`, which the starter wraps as `services.From(ctx)`.

Each incoming request receives a fresh application scope (with fresh per-request feature and cache memoization) exposing those shared services. The upside is immediate ergonomics: handlers and jobs do not need long constructor parameter lists. The downside is that missing scopes or unregistered service types surface as runtime panics rather than compile-time errors, and a function's real dependencies are hidden inside its body rather than visible in its signature.

Arkoren moves dependency assembly strictly to startup. `application.Provide[T](func(*application.Composer) T)` declares a provider; `composer.Use(provider)` builds it once per composition, memoizes it by provider identity, and detects dependency cycles before startup begins. Once constructed, handlers and services receive ordinary typed collaborators through constructors rather than reading them from `context.Context`:

```go
app := application.New()
err := app.Run(ctx, func(compose *application.Composer) {
	listener := server.New(routes)
	compose.Cleanup(listener.Stop)
	compose.Startup(listener.Start)
	compose.Run(listener.Serve)
})
```

### Shutdown, background work, and readiness

Both projects care deeply about graceful shutdown, and each includes operational primitives the other lacks:

- **Laravel Go** wires signal handling inside `App.Serve`, draining HTTP requests, in-process ticks, and tracked background work within `SERVER_SHUTDOWN_TIMEOUT` (and canceling remaining request contexts with `web.ErrShutdown` if the HTTP deadline expires). Two conveniences stand out: `Background(ctx, work)` tracks non-durable post-response work, waits for an active database transaction to commit before running, and discards the work on rollback; `Tick` runs per-host intervals with jitter, non-overlap, and an optional final flush on shutdown. Laravel Go also ships file-backed maintenance mode (`down` and `up` commands).
- **Arkoren** enforces a strict phase order in `core/application`: all composition finishes first, then ordered `Startup` callbacks run, then supervised `Run` loops and readiness checks start. Registered `Cleanup` hooks run once in reverse order on shutdown or on any composition or startup failure. Shutdown defaults to a 30-second budget, with at least 10 seconds reserved for cleanup and telemetry finalization. Out of the box, `core/application` also exposes separate `/livez`, `/readyz`, and `/startupz` handlers, where readiness requires an initial passing check and rejects stale cached results older than three intervals.

Configuration follows the same split. Laravel Go centralizes settings in `config.Config` and `config.ReadEnv`, loading `.env` via `godotenv`, giving process environment variables precedence, and collecting parse errors for startup reporting. Arkoren keeps `.env` loading out of `core` altogether; the generated starter imports `godotenv/autoload` at the application boundary and passes explicit configuration callbacks to constructors.

## HTTP, Validation, and Errors

Both projects build directly on `net/http`, and both interoperate with standard `http.Handler` middleware. Their handler signatures reveal their different primary audiences.

### Handlers and routing

Laravel Go wraps HTTP in an application-focused request/response pair: `type Handler func(r *web.Request) *web.Response`. Middleware receives `(r *web.Request, next web.Next) *web.Response`, where `next` returns a finished response after errors and panics have already been rendered. `routing.Router` compiles routes with prefix, domain, name, and middleware groups, supports named URL generation and signed URLs, and pairs with explicit `model.FromRoute[T](r, "post")` (supporting keys like `{post:slug}` and turning missing rows into 404s).

Arkoren keeps native `net/http` types in the handler signature and returns errors directly: `type Handler func(http.ResponseWriter, *http.Request) error`. Its router wraps `http.ServeMux` with middleware, route groups, and centralized error rendering, alongside separate packages for server timeouts, typed responses (JSON, templates, SSE), and signed links (`core/http/link`).

### Typed validation

Both frameworks took care to avoid untyped string-tag validation, and they arrived at two different, equally thoughtful Go idioms.

Laravel Go binds rules directly to struct fields using pointers inside a `Rules()` method on the form struct:

```go
func (f *StorePost) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Title, rule.Required, rule.Max(255)))
}

form, err := r.Validate[StorePost]()
```

Using `&f.Title` means a misspelled field name fails to compile. `r.Validate[T]()` handles JSON, URL-encoded forms, and multipart uploads, and `validation.Sometimes[T]` cleanly distinguishes an omitted field from an explicit `null` in `PATCH` requests. Validation can also be invoked directly outside HTTP via `validation.Validate`.

Arkoren defines reusable schemas in `arkoren.dev/foundation/validate`, a standard-library-only module with no dependency on `core` or HTTP:

```go
var signupSchema = validate.Struct[Signup](func(s *validate.StructBuilder[Signup]) {
	s.Field("Email", func(email *validate.StringBuilder[string]) {
		email.Trim().Email().Required()
	})
})

input, err := request.ParseJSON(r, signupSchema)
```

Field names are strings, though schema construction validates them against the struct type and rejects unknown fields or mismatched types immediately. In return, schemas combine normalization (like `Trim()`), defaults, and validation in one immutable definition that can be shared across HTTP handlers, CLI tools, and queue consumers without pulling in an HTTP package.

### Error handling and frontend orientation

When validation fails in Laravel Go, `web.Fail(err)` hands the `*InputError` to the HTTP kernel: if the request is non-JSON and has an active session, Laravel redirects back and flashes validation errors and old input; if it is a JSON request, Laravel returns a `422` JSON payload. Non-fatal diagnostics flow through `laravel.Report(ctx, err)`. Paired with built-in Inertia (React, Vue, Svelte), server-rendered views, Vite asset bundling, head metadata, and CSRF middleware, Laravel Go gives full-stack browser apps a complete loop out of the box.

Arkoren treats structured HTTP errors as a first-class contract through `arkoren.dev/foundation/problem`, an immutable [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) Problem Details implementation. Toolkit failures carry stable `tag:` problem types (such as `tag:arkoren.dev,2026-09:core:http/request:validation-failed`), expose machine-readable field errors on `422`, and keep internal causes strictly server-side so diagnostics never leak onto the wire. Arkoren includes template rendering and sessions, but its HTTP layer is designed for APIs and backend services first rather than owning the frontend toolchain.

## Data Access, Queries, and Migrations

This is one of the sharpest philosophical contrasts between the two codebases.

### Models and eager loading vs. dialect-aware SQL

Laravel Go ships both a fluent `db/` query builder and a convention-driven `model/` layer. Models are ordinary Go structs with `model` tags declaring `belongs-to`, `has-one`, `has-many`, `many-to-many`, polymorphic, and `through` relationships. `model.Query[T]()` returns typed slices and supports `With("user", "comments.user")` eager loading, executing one query per relationship to prevent accidental N+1 queries. To catch mistakes early, `model.Query` validates unqualified column names and relationship paths against the model struct at runtime and panics on typos (most useful during tests). It also includes `pagination/` with URL link helpers and `factory/` for test fixtures.

Arkoren deliberately stops at the SQL boundary. `arkoren.dev/foundation/query` is a standard-library-only, dialect-aware query builder that turns mutable builder callbacks into immutable statements (`query.Table`, `query.Values`), quotes identifiers, rejects unfiltered `UPDATE` and `DELETE` statements unless explicitly allowed, and supports count and seek transformations for pagination. `arkoren.dev/core/service/database` executes those statements and scans into typed values (`database.Find[T]`, `database.Select[T]`) over `driver/postgres` (`pgxpool`), `driver/mysql`, or `driver/sqlite`, all verified by the shared `databasetest.Run` conformance suite. There is no ORM or relationship loader: if you want joins or batched loading, you write the SQL shape explicitly.

### Transactions and migrations

Both frameworks propagate transactions cleanly through `context.Context` with callback helpers (`db.Transaction` in Laravel Go, `database.WithTransaction` in Arkoren), committing on `nil` and rolling back on error or panic. Two subtle differences matter in production:

- **Nested transactions and after-commit hooks:** Laravel Go supports nested transactions via savepoints and reports failed after-commit callbacks while still returning `nil` after a successful commit. Arkoren delegates nested-transaction support to the driver (returning `ErrNestedTransaction` where unsupported) and surfaces post-commit hook failures as `ErrAfterCommit` so callers know the commit succeeded and must not blindly retry the transaction.
- **Migration locking and dialect transactions:** Both compile Go migrations into the application binary using fluent schema builders (`schema.Create`). Laravel Go runs each migration and its history write inside a transaction by default (even on MySQL, documenting that MySQL DDL implicitly commits), uses a separate lock connection on PostgreSQL and MySQL, and provides rich CLI commands (`fresh`, `seed`, schema dumps). Arkoren retains a single physical session for locking, history, and execution (session advisory locks on PostgreSQL, `GET_LOCK` on MySQL, in-process plus file locking on SQLite), runs per-migration transactions on PostgreSQL and SQLite while intentionally skipping transactions for MySQL DDL, and requires table-owning arks (like `ark/iam`) to return `Migrations()` for application-owned execution rather than running DDL behind your back.

## Queues, Durable Workflows, and Concurrency

Both projects recognize that modern backend applications need more than request/response handlers. Both ship typed queues, scheduling, and durable workflows, and the workflow comparison is especially revealing.

### Queued jobs

In Laravel Go, a job is a Go struct with `Handle(ctx context.Context) error`. Tagging a model field with `queue:"model"` serializes only the model's ID onto the queue and reloads a fresh record before `Handle` executes. Built-in chains and batches (with completion and failure callbacks) cover multi-job coordination across database, Redis, SQS, sync, and discard connections.

In Arkoren, `queue.NewJob[T](name, ...)` defines a typed payload and retry policy separately from execution. A `Dispatcher` enqueues payloads; a `Consumer` registers `Handle(job, func(context.Context, T) error)`. Settlement outcomes are explicit: `nil` acknowledges, ordinary errors retry within policy, and `RetryAfter`, `Reject`, and `Permanent` signal exact disposition across separate driver modules (`driver/nats`, `driver/rabbitmq`, `driver/aws`; note that `driver/redis` covers cache and broadcast, not queues).

### Durable workflows: built-in runtime vs. dedicated engines

This is perhaps the cleanest illustration of the two philosophies.

**Laravel Go builds durable workflows directly on top of its existing queue workers and database.** You implement `Handle(*workflow.Run) error`, register the workflow, and call `workflow.Start(ctx, value)`. Each queued advance replays `Handle` from the top, returning memoized step results from `run.Step` or `run.Do` and suspending execution without holding a worker during `run.Sleep`, `run.WaitFor`, or timeout-aware `run.WaitWithin`. External webhooks or approvals resume waiting runs through `workflow.Resume`. There is no separate orchestration service to deploy: you only need the queue backend you already run and the five database tables created by Laravel's workflow migration (an in-memory store exists for tests). Laravel also exposes stable step attempt metadata so external side effects can be made idempotent across crash and retry.

**Arkoren treats durable execution as a service contract backed by dedicated engines.** `workflow.New[In, Out]` defines a typed workflow, `workflow.NewStep` defines recorded steps, and typed signals coordinate external events alongside sleeps, selects, and child/spawned workflows. A worker registry hosts the definitions while a client starts and signals runs. An in-memory driver covers local tests (non-durable, single-process), while production runs delegate persistence, replay, and cluster recovery to dedicated engine drivers: `driver/temporal`, `driver/restate`, and `driver/hatchet`.

| Workflow concern | Laravel Go | Arkoren |
| --- | --- | --- |
| Operational footprint | Existing database (5 tables) + queue workers | Dedicated workflow engine (Temporal, Restate, or Hatchet) |
| Execution model | Queue-driven journaled replay inside the app | Engine-managed replay and scheduling via driver contract |
| Best fit | Teams wanting multi-day flows with zero extra services | Teams already running or needing battle-tested durable engines |

### Scheduling and in-process concurrency

Laravel Go pairs a fluent cron and sub-minute `schedule/` DSL (`Schedule.Call`, `Command`, `Job`, overlap prevention) with a `task/` package for structured in-process concurrency (`task.Run`, `task.Go`, `Both`, bounded `Map`/`Each`). `task.Run` propagates application scope, authenticated user, and tracing span across goroutines, converts panics into errors, and cancels sibling contexts on the first failure.

Arkoren separates scheduling behind a replaceable `schedule.Driver` contract (`NewEntry`, deferred jobs, cancellation) where timing and cross-process coordination belong to the chosen driver. Its `core/event` bus is intentionally synchronous on the caller's goroutine (`Dispatch` stops on first error; `Emit` logs errors and panics), keeping latency and durability boundaries explicit rather than blurring local listeners with background jobs.

## Security, Arks, and Ecosystem Breadth

Both projects cover authentication, sessions, encryption, hashing, and feature flags, but they draw different boundaries around what belongs in core versus opt-in modules.

- **Authentication and social login:** Laravel Go provides `auth.User[U](ctx)`, session helpers with flash data and CSRF protection, password reset and email verification helpers, and built-in OAuth social login (`social.Redirect` / `social.User`) for Google, GitHub, and Microsoft, leaving local user lookup and creation to your application. Arkoren splits core session and guard primitives (`core/auth`, `auth.Guard`, typed `session.NewField[T]`) from opt-in domain arks: `ark/iam` adds accounts, passwords, TOTP second factors, API tokens, federation, and permissions (owning its tables via `Migrations()` and user-deletion cleanup via `OnForget`), while `ark/oauth` handles OAuth/OIDC callbacks using short-lived encrypted cookies. Remarkably, `ark/iam` and `ark/oauth` never import each other; `ark/oauth` satisfies IAM's `Provider` interface structurally using only `core` types.
- **Cryptography, secrets, and feature flags:** Laravel Go ships AES encryption with previous-key rotation (`crypt.New`), bcrypt password hashing, and a **mutable** feature-flag store (`feature.Define`, atomic add/set/bulk update/purge over memory or database) suited to application-owned rollouts. Arkoren puts AES, ChaCha20, bcrypt, and Argon2 in separate driver modules, adds standalone `foundation/key` and `foundation/certificate` packages, provides a versioned `core/service/secret` contract (`driver/vault`, AWS, GCP, Azure), and defines `core/service/feature` as a **read-only evaluation** contract aimed at external flag platforms (`driver/launchdarkly`, `driver/openfeature`).
- **Distinctive surface area:** Both cover cache, storage, mail, search, and broadcasting. Beyond that shared ground, Laravel Go leans into full-stack web batteries: a built-in Reverb WebSocket server written in Go (`reverb:start`), unified notifications with Slack and SMS packages, an outgoing HTTP client, and a process runner. Arkoren leans into backend service and protocol integrations: provider-neutral payments (`driver/stripe`, `driver/paypal`, `driver/mollie`), LLM drivers (`driver/openai`), WebPush (`driver/webpush`), AsyncAPI document publishing (`core/asyncapi`), and SDK-independent MCP tool definitions (`core/mcp` + `ark/mcp`).

## Observability, Testing, and Coding Agents

Both projects were built in an era where observability and coding agents are first-class concerns, not afterthoughts.

### Observability and live diagnostics

Laravel Go focuses on zero-friction OpenTelemetry: set `OTEL_EXPORTER_OTLP_ENDPOINT` and the framework exports automatic spans across HTTP requests, console commands, queued jobs, database queries, cache calls, and outgoing HTTP, with `tracing.Start` for custom spans.

Arkoren provides a backend-neutral `core/service/telemetry` contract (`driver/otel`, `driver/prometheus`) and optional W3C `traceresponse` HTTP headers. Where Arkoren pushes in a distinct direction is **live operational inspection**: an application can expose diagnostic MCP tools (such as retained traces and logs), and the `arkoren` CLI discovers those tools dynamically from their schemas, generating flags and help text on the fly and emitting JSON or NDJSON when piped (`arkoren app:traces`, `arkoren app:trace <id>`).

### Application fakes vs. contract conformance suites

Laravel Go shines at full-stack application testing. `laraveltest.New(t, options)` boots an isolated application with cleanup registered on `t`, waits for request-started background work before assertions, includes a controllable clock (`Travel`, `TravelTo`, `Freeze`, `TravelBack`), and lets you install service fakes directly on the returned client (mail, queue, workflow, HTTP client, events, broadcasts, notifications, processes, Slack, SMS). The starter's `tests.New(t)` adds memory stores, a sync queue, and database refresh so feature tests stay short and readable.

Arkoren shines at **driver portability verification**. Every service contract ships a reusable `<contract>test` conformance suite (`cachetest.Run`, `databasetest.Run`, `queuetest.Run`, and so on) alongside an in-memory driver. Every vendor driver runs the same behavioral suite against real infrastructure in integration tests, giving consumers a documented compatibility matrix instead of informal promises that two backends behave alike.

### AI and coding-agent ergonomics

Both projects treat coding agents as real users of the codebase, from complementary angles:

- **Laravel Go** embeds an `AGENTS.md` and seven focused skills directly in the starter application, instructing agents on project conventions and pointing them to version-matched Markdown documentation bundled inside the installed framework module.
- **Arkoren** ships its single-source consumer documentation tree inside `cmd/arkoren` (`arkoren skills install`, `update`, and `status`, protecting local edits during updates), publishes structured `llms.txt` indexes on the website, and extends agent workflows past static docs into live runtime inspection via MCP and machine-readable CLI output.

## What Each Project Can Learn from the Other

A constructive comparison is most useful when it turns into concrete engineering takeaways.

**What Arkoren can learn from Laravel Go:**

- **Structured in-process concurrency and transaction-aware background work.** Laravel Go's `task.Run` (propagating context, user, and trace with panic recovery and sibling cancellation) and `Background(ctx, work)` (deferring non-durable post-response work until database commit) solve recurring application problems cleanly without pretending to be durable queues.
- **Presence-aware validation and test-harness ergonomics.** `validation.Sometimes[T]` for `PATCH` payloads and `laraveltest.New(t)` with a built-in controllable clock and concise feature-test helpers set a high bar for everyday developer productivity.
- **Immediate OTLP onboarding and starter conventions.** Making local tracing work with a single environment variable and putting concise, version-matched instructions at the root of every generated project reduces the time from `new` to a working, observable service.
- **A low-ops persistent workflow option.** While dedicated engines like Temporal and Restate excel at scale, Laravel Go's queue-and-database workflow runtime proves how compelling a zero-extra-service durable workflow driver can be for smaller deployments.

**What Laravel Go can learn from Arkoren:**

- **Reusable driver conformance suites.** Where Laravel Go supports multiple backends for databases, caches, queues, and search, explicit shared `<contract>test` suites would make cross-driver behavioral guarantees verifiable rather than implicit.
- **Dialect-aware migration transactions and retained-session locking.** Avoiding implicit-commit transactions on MySQL DDL and keeping lock, history, and execution on one physical session prevents subtle failure modes during multi-instance rollouts.
- **Explicit composition-time wiring and standardized HTTP Problem Details.** Catching missing dependencies and cycles at startup rather than via runtime context panics, and offering an optional RFC 9457 Problem Details renderer alongside browser redirects, strengthens API-heavy services.
- **Schema-driven live MCP diagnostics.** Pairing static agent skills with live, structured trace and health inspection closes the loop between writing code and diagnosing it in motion.

## Choosing Between Them

Both projects are pre-1.0, both embrace Go 1.27 and `net/http`, and both make Go feel far more cohesive for real applications than stitching together a dozen unrelated libraries by hand.

Choose **Laravel Go** if you want a unified, full-stack web framework where Inertia or server-rendered views, form validation with session redirects, relational models with eager loading, Reverb WebSockets, notifications, and queue-backed workflows all work together out of the box under one versioned framework.

Choose **Arkoren** if you are building Go services or APIs where dependency boundaries matter, if you want to adopt individual standard-library foundations or service contracts inside an existing codebase, if you need swap-tested vendor drivers (across databases, queues, secrets, payments, LLMs, or Temporal/Restate/Hatchet workflows), or if you prefer explicit startup composition, RFC 9457 Problem Details, and opt-in domain arks over a full-stack monolith.

The Go ecosystem is stronger for having both: one showing how cohesive a batteries-included Go web framework can be, and the other showing how far shared conventions can go without taking control away from the application.
