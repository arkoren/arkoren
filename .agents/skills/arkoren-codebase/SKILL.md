---
name: arkoren-codebase
description: >
  How the Arkoren repository fits together (contracts, facades, drivers,
  internal plumbing, HTTP path), its domain terms, and the files each kind of
  change must also touch. Use before a change that crosses packages or adds
  a package or driver.
---

# Arkoren codebase

Use glob and grep to locate packages, declarations, implementations and callers,
then read their source/tests or use `go doc` for a public contract. `AGENTS.md`
defines shared verification commands; no generated package or contract map is
maintained.

Before resuming unpublished Hatchet work, read the archived
[development and recovery notes](references/hatchet-recovery.md). They are
unverified contributor context, not consumer setup or a released API contract.

## Modules and boundaries

The repository has no root module; `arkoren.dev` is only a namespace. Every
path reads `<module>/vN/<package>`, so a core major version never looks like
"everything is v2".

| Tier | Path | Modules | Holds |
|---|---|---|---|
| Core | `core/` | one: `arkoren.dev/core` | Lifecycle, the HTTP path, services. No third-party dependencies. |
| Drivers | `driver/<vendor>/` | one per vendor | Implement a `core/service/<x>` contract and run its `<x>test` conformance suite. Seams in `core/auth` (`UserDriver`, `authtest`) do not make a package a driver. A driver may own infrastructure tables (`postgressearch`). Webhook and CAPTCHA adapters are undecided: the contract test decides each one when it is built. `driver/mcp` and `driver/oauth` moved to `ark/mcp` and `ark/oauth`; the latter plugs into `core/auth`. |
| Arks | `ark/<name>/` | one per ark, opt in with `go get` when released | Every other opt-in module that ships behaviour: protocol modules (OAuth client, SAML, MCP server, OAuth server) and features, with extra duties for arks that own tables. `ark/iam` (users, passwords, two-factor, tokens, linked accounts and permissions as six packages that never import each other), `ark/mcp` and `ark/oauth` are the first. |
| Foundation | `foundation/<name>/` | one per package | Standard-library-only building blocks. |
| CLI | `cmd/<name>/` | one: `arkoren.dev/cmd/arkoren` | The `arkoren` command, installed with `go install arkoren.dev/cmd/arkoren@latest` or recorded with `go get -tool arkoren.dev/cmd/arkoren@latest`. It uses the pinned official MCP SDK as a protocol client, without driver dependencies. Keep this footprint small because `go tool` dependencies land in the user's `go.mod`. Core remains SDK-free and never imports the CLI. |
| Development | `cmd/arkoren-ci/` | `arkoren.dev/cmd/arkoren-ci` | Repository maintenance only; standard library only, with no dependency on toolkit or consumer CLI modules. Public source and vanity resolution do not imply a supported release/install namespace. Excluded from releases and the library API catalog. |

Separate modules live only under `cmd/`, `driver/`, `ark/`, and `foundation/`,
never below a `core/` path, so core can move its folders in a new major.

The permanent `ci.yml` workflow discovers the complete canonical inventory.
Validate the exact committed tree: ignored local modules also count during local
discovery. Keep the required `website` job in its separate workflow, without
duplicating rendered docs in Go CI. Require both `CI gate` and `website`.

`.github/release-modules.json` schema 1 classifies `public` release roots and
explicit `development` roots. It is the sole reviewed namespace list, not a copy
of signed publication records. New public modules require reviewed policy and
baseline decisions; unknown command roots require a boundary review.
An optional `retired` list names directories that once published and must never
publish again (a module moved to another family). A directory cannot be both
`public` and `retired`, and a retired directory must not exist on disk: inventory
fails if it does. Retire a namespace in the same reviewed change that moves the
module, and remove its patterns from both creation rulesets.

`scripts/ci-modules.sh` owns the complete-source CI inventory, not a Go dependency planner. It lists
core, the CLI, explicit development commands and direct driver/foundation/optional ark roots;
Compose markers select integration suites. `scripts/ci-select.sh` validates this
inventory, then selects PR work from the tested merge tree against its exact base
parent, and main-push work against the workflow's last green main ancestor
(`scripts/ci-last-green.sh`), so a green main SHA always covers every change since
the previous green one. Driver/ark/CLI changes select owning modules; core,
foundation, manifests, suite markers, shared configuration and unknown paths select
full work. Missing comparison history, an unprovable green base and manual or other
events also select full work. Driver/ark/consumer CLI changes select the website
because package metadata and embedded guides are website inputs. Website-only
changes select no Go modules; tooling runs only for full work and `cmd/arkoren-ci`
changes. Preserve the `CI gate` and `website` names for release evidence.
Only empty selections permit skipped matrix or tooling jobs; the website job always reports
and skips expensive steps when unselected. Run selector and gate fixtures through
`make workflow-check`. Selection does not add local cross-module compatibility
coverage: standalone checks still use published dependency pins with `GOWORK=off`.
The separate scheduled/manual audit owns
toolchain vet, vulnerability scans and generator end-to-end
coverage. Keep module paths aligned with Make and run `make workflow-check`
after inventory or workflow changes.

Run `GOWORK=off go -C cmd/arkoren-ci run . inventory` from the checkout for
working-tree inspection, or append `--commit FULL_SHA` to validate a committed
inventory and its same-commit policy. CI/audits currently include 48 modules and
16 integration suites; releases include only the 46 approved public modules.
The development command uses standard flags, JSON stdout and JSON diagnostics on
stderr. Its focused internal packages own inventory, release planning, exact-SHA
evidence, signed publication, notes-PR ownership and policy checks. Native gh owns
auto-merge and prerelease creation. TypeScript remains the only release Markdown
importer/parser. Add no permanent wrapper framework or production planner
fallback. `release plan --historical-v1` explicitly recomputes old signed plans
from their original tree; normal planning still requires schema-1 approval.

Place new code by asking, in order:

1. Implements a core service contract for a vendor? Driver
   (`driver/<vendor>/`), checked from code: it runs the contract's `<x>test`
   suite. Anything else opt-in that needs a third-party library or owns domain
   data? Ark (`ark/<name>/`). A vendor alone does not justify a new contract.
   Webhook and CAPTCHA adapters are undecided; the contract test decides each
   when it is built.
2. A pure algorithm, standard library only, useful without Arkoren?
   `foundation/`.
3. Assumes the app's domain or product flow (users, teams, plans, roles;
   signup, checkout; its own routes, screens, or email wording)? An ark.
4. Needs a third-party library? Not core: a driver or an ark (rule 1).
5. Otherwise core: a mechanism any app could use. It may own an
   infrastructure table (an outbox, a job table), never a domain table.

Core services that compose contracts without a `Driver` of their own (such
as a future notification dispatcher or outbox) also live in `core/service/`.
An ark cannot import `core/internal`; core makes public what arks need.

Rules for every ark: it ships behaviour (not only a contract implementation);
Go API first; no driver imports outside tests; arks never require other arks.
An ark with tables has four more duties: it stores user data under a subject
text column (`String(255).Bytewise()`, through `foundation/query/schema` only,
never dialect SQL or hand-written DDL), registers `OnForget`, ships
`Migrations()` and runs integration tests on all three databases, with two
instances. Arks without tables (protocol modules such as OAuth client, SAML, MCP
server) have none of those four. Keep a provider compatibility matrix in the
ark's guide wherever providers vary. Modules that need a third-party library
stay separate arks; `ark/iam` is dependency-free (core, foundation, stdlib),
so it never imports `ark/oauth`. A development-only module,
`cmd/arkoren-wiring`, requires both and proves they fit against the published releases.

## How the pieces fit

Paths below are relative to `core/` unless they start with `cmd/`, `driver/`,
`ark/`, or `foundation/`.


**Contract packages** live in `service/<contract>/` and start from this layout; larger ones (`schedule`,
`telemetry`, `workflow`) split the main file by topic, such as
`driver.go` and `errors.go`:

| File | Holds |
|---|---|
| `doc.go` | Package comment: what the contract promises and what telemetry it emits. |
| `<contract>.go` | Sentinel errors, the `Driver` interface (or `PublisherDriver`, `ConsumerDriver`, ...) whose doc comments are the spec (every operation lives there; a vendor that cannot do one returns `ErrUnsupported`, and there are no optional capability interfaces), and the facade (`Cache`, `Storage`) built with `New(driver, configure...)`. |
| `config.go` | Private settings and role-specific construction builders. Mail and LLM retain Config solely as reporting records. Configurable native vendors use construction builders too. |
| `telemetry.go` | The facade's spans and metrics. |
| `memory<contract>/` | In-process driver: standard library and core only. |
| `<contract>test/` | `Run(t, newDriver, opts...)`, the conformance suite, and `Fake` when effects leave the process. |

The facade adds typed values and telemetry on top of the raw driver and
exposes `Driver()` and `DriverAs[T]()`, which looks through wrapping drivers
with `internal/unwrap`.

The user provider is a contract outside `service/`: `auth/` (`arkoren.dev/core/auth`)
holds `UserProvider`, the `UserDriver` lookup contract keyed by text subject,
`NewUserDriver[K, U]` for typed loaders, `memoryauth/` and the `authtest.RunUserDriver`
suite. `OnForget(fn)` hooks are unnamed, run in registration order in the caller's
context (so they join its transaction), and the first error stops `Forget`;
`Forget` then emits `auth.UserForgotten` only after every hook succeeded, as a
notification that never replaces a hook. Only `ErrUserNotFound` proves deletion.
`core/auth` also holds the identity side that moved from `http/auth`:
the non-generic `Identity`, `Authenticator`, `Middleware`, `Require` and
`Bearer`, with `core/auth/gate` and `core/auth/authtest`. `core/auth` imports
`http/router` and `http/session` for them; nothing in `http/` imports it
except `request`.

For data-result, pagination, inspection-snapshot, or iterator interface changes,
apply [Collection results](../arkoren-go/SKILL.md#collection-results). That rule
distinguishes native collection outputs from standard driver/transport inputs
and preserves ownership, schema fidelity, and execution protocols.

Cache value operations use immutable `Key[T]` definitions, not independently
typed string lookups. Start with `NewKey[T]` and an exact name. Optional
`Namespace[T]` definitions share literal prefixes and inherited write TTL for
related keys; they join names with `:` by default. Construction callbacks and
`Derive` publish detached settings; `Subnamespace` composes a child prefix.
Namespaces do not isolate storage or provide bulk operations. Drivers remain
string/byte based. HTTP consumers accept namespaces rather than literal prefix
settings. Preserve consumed-link, deduplication, counter, session-record and
lock identities unless an explicit storage migration is intended; session
records retain their custom raw-JSON codec and lifetime policy.

Secret, feature, and session also own immutable Namespace definitions that
compose ordinary Secret/Flag/Field leaves, with no driver-interface change.
Keep these in their definition packages, not common provider plumbing. Secret
requires a positional separator chosen for the provider; feature/session use
colon by default. Feature children inherit the exact fallback. Session field
namespaces prefix fields inside a record, unlike Builder.Namespace's cache
namespace for whole records. Preserve auth's fixed arkoren:auth:user entry.
Namespace joining is literal, not isolation, authorization, provider registration,
or schema enforcement. Preserve deployed cache dot joins with Separator(".")
when upgrading: changing receipt identities can admit replays; Remember locks
must keep the same final key identity. Built-in session/rate counters already
choose colon explicitly. The arkoren-go skill records callback/error rules.

Queue `NewJob`, `NewConsumer`, and `NewDispatcher` publish immutable settings
from variadic role-specific callbacks. The consumer owns queue restriction
copies; dispatcher builders expose no consumer-only settings. Retained drafts
cannot change published values. Callback policies replace the former queue
Config/Option family. Raw driver and delivery operations and conformance/drain
options remain unchanged. Configurable
memory and vendor drivers now use their own construction callbacks too.

**Driver packages** live at `driver/<vendor>/<vendor><contract>/`. Prefer
`config.go` for private settings, public builders, and their function aliases;
`driver.go` for the public driver, constructors, lifecycle, and native accessor;
and focused single-word files for substantial operation families. Keep public
declarations in their existing package. Extract cohesive private mechanisms into
package-local `internal/` packages; use vendor-parent internals only when sibling
packages actually share the implementation. Tests match their real source files,
including conformance invocations guarded by `testing.Short()`.

**Shared plumbing** lives under the narrowest common owner. Core-wide
`internal/` contains `clientop` (facade telemetry), `errtype` and `semconv`
(telemetry names), `name`
(identifier rules for jobs, entries, topics, and events), `unwrap`, and `hook`
(request lifecycle hooks shared with telemetry). Queue and broadcast share
`service/internal/messaging`; HTTP readers share `http/internal/bodysize`.
LLM-only attribute translation lives in `service/llm/internal/genai`.

**HTTP path** (`http/`): `server` serves an `http.Handler` with safe timeouts →
`router` runs handlers that return `error` and renders `problem.Details`
errors centrally → `http/middleware/*` are `func(router.Handler) router.Handler`
→ handlers use `request` and `response`; `auth` resolves who is acting as an
`auth.Identity` (any `Authenticator` checked with `auth/authtest.Run`),
`auth/gate` authorizes it, and `link` signs URLs. Pagination types (DTOs and small
helpers shared by `service/database` and `request`) live in `pagination`; `request` reads their query parameters. `http/webhook` receives provider notifications: a `Source` (credentials, authentication) and credential-free `Event` definitions come from a vendor package, library or ark, and the application's `Builder` binds handlers and owns policy (deduplication scope, event bus, limits); it has no name, `Driver` or receiver object.
`Event.Map` composes pure payload conversion with the original decoder for
application-owned queue DTOs; it preserves the provider key and leaves the
original definition reusable. Webhook receipts commit safe failures locally
(including the native 413 problem) before returning errors that preserve class
and cause. `application` owns execution, probes, and lifecycle events.
Its `Composer` alone registers `Startup`, `Cleanup`, `Defer`, `MustDefer`, `Run`, and `Check`.
All composition succeeds before startup callbacks execute; runners launch only
after startup succeeds. Compose modules with ordinary typed parameters and
return values; shared resources have one explicit cleanup owner.

Streaming responses tolerate deadline-setting errors only when they match
`http.ErrNotSupported`. Other failures return before initial commitment or the
next data write. Preserve the router's committed-response handling: a later
stream failure must not append a replacement problem body. Propagate available
flush errors. Iterator producers are joined, not abandoned; they must stop after
yield returns false and use cooperative shutdown for blocking work outside yield.

**CAPTCHA adapters** live in the existing Cloudflare and GCP modules as
`cloudflarecaptcha` and `gcpcaptcha`. They expose vendor-local verifiers and
optional route middleware, not a core `Driver`, facade, or memory implementation.
Google uses CreateAssessment and retains valid low-score assessments for
application policy. Keep token extraction explicit, verify once, and fail closed
without automatic retries. See the consumer CAPTCHA guide for integration and
security constraints.

**Payments** use one outbound `payment.Driver` for SDK preparation, hosted
purchases, explicit refunds, and existing-plan subscription controls. Author
immutable requests through `New*Request` constructors and role-specific drafts;
published getters and context-first validation replace mutable request fields.
`NewMoney(currency, minor)` validates integer units; `ParseMoney` parses exact
decimals. Observations remain records. `PreparePayment` belongs to the facade
and returns typed, protocol-labeled authorization/order/session handoffs with
only observed references. Preparation never implies authorization or capture.
Unsupported operations return `ErrUnsupported` and have independent conformance
coverage. Facade notifications report provider-call outcomes, not settlement or
durable reconciliation work. Keep SDK handoff secrets outside telemetry,
notifications and ordinary diagnostic formatting. Mollie's classic callbacks are
unsigned hints requiring authenticated resource lookup, not authenticated
`webhook.Source` deliveries. Applications own order authorization, persistence,
reconciliation, and fulfillment; these integrations introduce no billing ark or
driver-owned tables. See the consumer payments guides for supported profiles.

**Package routes** follow the rule in `arkoren-go` (API shapes): every package
serving HTTP offers `XHandler()` methods where custom paths make sense plus
`Register`/`Register<Set>` (`Application.RegisterProbes`, `mcpserver.Server`,
`swagger.Viewer`), attached as `routes.Group(prefix, pkg.Register)` with no
middleware or prefix of their own. Protocol endpoints register exact methods
(MCP: `POST`); only applications adapt foreign handlers with `router.HTTP`.
`router.Router` has no `Mount`. The generated starter will use `RegisterProbes`
after the next core release.

**HTTP documentation** belongs to the router's actual registrations. Optional
operation callbacks describe requests and responses; they do not change handler,
validation, error-mapping, or authentication behavior. Keep the public route-list
and MCP diagnostic wire shapes unchanged. OpenAPI JSON and Swagger UI handlers
are explicitly registered by the application (`swagger.New(url)` returns a
`Viewer` whose `Register` adds four exact GET routes with relative asset URLs and
their operations). Every shipped handler has its own `XOperation` and every
registration in the repository passes it (see Handler operations in `arkoren-go`);
each module defines operations with only the core API its `go.mod` requires, so an
ark never calls an operation added to core in the same change. The Swagger UI
package lives at `core/http/swagger`, with pinned frontend assets and no
third-party Go dependency.
Keep its assets and rendering out of router imports. Document schema-export
limitations instead of claiming that annotations enforce wire conformance.

**AsyncAPI documentation** lives in `core/asyncapi`: explicit immutable documents,
not runtime inventories. Keep broker behavior unchanged; this package ships no viewer.
JSONTopic/JSONJob capture actual definitions for JSON-envelope transports: base64
wire payloads plus plain logical schema components linked by an x- pointer.
Preserve the self-contained draft-07 schema gate (references, identifiers and dependencies
are rejected) and once-cached JSON/Handler export, including errors. See
`cmd/arkoren/skills/arkoren/references/guides/asyncapi/overview.md` for application wiring.

**MCP tools** live in `core/mcp`, not `service/`: immutable SDK-independent
typed definitions, with `ark/mcp/mcpserver` (an ark, not a driver) as the HTTP protocol adapter.
Services may expose their own `[]mcp.Tool` methods; composition registers tools
explicitly. Keep SDK dependencies out of core and do not add a contract-map row.
Applications own `ToolBuilder.Available` capability policy; shared typed service
handlers own resource Gate checks for all transports. Policies filter complete,
unpaginated discovery and guard calls before decode; failures fail closed even
when wrapping `ToolError`. Keep SDK imports in adapter/composition and authenticate
outer HTTP with `auth.Middleware(auth.Bearer(verifyAccessToken))` followed by
`auth.Require()` before `routes.Group("/mcp", endpoint.Register)`; attach the same
concrete application user type to the identity's record in the verifier that
policy lookups read. Optional
`gate.Require(canUseMCP)` controls endpoint admission, not resource access.
For an ark client without app permissions, wrap its typed operation
in an app-owned authorized handler, then build the tool; see the shipped guide
for optional hypothetical ark factories. OAuth metadata/challenges need separate setup, not a driver
dependency. Native SDK additions are unmanaged and remain visible in native
discovery. MCP `tools/list` is the only catalog. See the shipped MCP guide for
transport limits.

**Async packages** (`queue`, `broadcast`, `schedule`, `workflow`,
`event`) share names, verbs, and sentinels; see the `arkoren-go` skill. `llm`
agent and tool names use the same rules, and `llm.Permanent` follows the same
meaning. `llm` has no memory driver: `llmtest.Fake` is its in-process driver, and
its span and metric names are `gen_ai.*` constants in `core/internal/semconv`.

Workflow clients and workers configure telemetry independently through
ClientBuilder and NewRegistry/RegistryBuilder. Instrument only client calls and
actual step-handler attempts, never replayed orchestration. StartOptions.Trace
is separate serialized propagation data; each workflow driver copies and
forwards it to supported child/spawn and native attempt boundaries. Temporal
traced envelopes require workers-first rollout. Local action events do not
report authoritative engine completion.

**Outbound messages** (`mail`, `push`) are immutable values built with positional
mandatory inputs and optional MessageBuilder callbacks. Mail keeps recipients
and text/HTML alternatives positional; From can come from facade defaults.
Push keeps recipient and visible title positional, with retention in SendOption.
Its driver receives completed SendConfig settings and submits one destination;
subscription storage, browser display, fan-out and retry policy belong to the
application. Standard Web Push lives in `driver/webpush/webpushpush`; native
mobile drivers are separate future integrations. Like LLM, push uses its
recording `pushtest.Fake` rather than a memory delivery engine. Optional facade
notifications report submission acceptance/failure, never device delivery.

**Diagnostics** are native `core/mcp.Tool` definitions. Owners expose
`MCPTools(prefix) []mcp.Tool` (`router`, `schedule`, `memorytelemetry`);
`Composer.MCPTools(prefix, ...MCPToolsBuilderFunc) ([]mcp.Tool, error)`
attaches capture before startup. `MCPToolsBuilder.Limits(application.CaptureLimits)`
sizes new capture. Composer requires a nonempty prefix and uses it directly for
every app and telemetry tool: `MCPTools("app")` yields `app.info`, `app.logs`,
and `app.traces`, all in CLI group `app`. The consumer explicitly selects tools, adds capability policy
to copies with `Tool.WithAvailability`, and registers them through the MCP adapter.
Resource Gate checks stay in shared typed application methods. There is no
parallel inspection protocol, manifest, extension registry, or SSE endpoint.
CLI presentation belongs to ToolInfo.CLI and namespaced MCP metadata, independent
of protocol tool names. Cursor follow uses repeated bounded tool calls.
Safe structured failures belong to result metadata, never successful output.

The app owns started/healthy/ready condition tools and their server-side
wait/timeout inputs. Keep their outputs distinct and share readiness evaluation with
the probes. Reads observe cached health without running checks; health with fresh
remains the explicit diagnostic operation. Waits are bounded and cancelable, with
the last typed output in safe failure details on timeout or terminal state.
Healthy/ready alone accept fail_fast with wait=true: fresh failed background passes
(including cached ones) return safe tool failures with result and check details; pending/stale
health keeps waiting. Default waits tolerate failures. Started has no fail_fast input.

Application/event/memorytelemetry also publish copied roots from construction callbacks;
telemetrytest.New forwards memorytelemetry.Builder callbacks once. Follow the
[application role](../arkoren-go/SKILL.md#application-role) for application values
and construction callbacks. Dependencies, loggers and closure
captures remain shared. HTTP construction also uses dedicated builders, including
telemetry's server middleware and outgoing transport. Client retry construction
composes completed propagation settings through one internal telemetry callback,
never replaying user policies. Session middleware owns cookie/persistence policy;
auth.NewGuard owns the session login state machine (type Guard, renamed from Login in core v0.7.0) and GuardBuilder.Handle;
request lookup owns per-call WithSessionHandle. Share one session.NewHandle()
across those roles; zero selects the default context slot. Handles do not isolate
cookies, cache records, or authorization. Core owns the auth seams, not the
methods: auth.Credential registries (GuardBuilder.SecondFactor and StepUp),
Guard.Begin returning an Outcome, one challenge and one confirm handler
dispatched on the body's "method", Fresh/RequireFresh/RecentLogin freshness,
the Identity.Session marker with RequireSession, and the auth.External and
auth.Resolver types. Core names only RFC 8176 methods; modules (twofactor,
oauth) declare their own and publish auth.CredentialEnrolled. There is no
provider interface in core. Authorization vocabulary is core too:
gate.Permission and gate.Role (immutable values, no registry, Err not panic;
the rule constructors HasPermission/HasAnyPermission/HasRole/HasAnyRole panic
on none or invalid) check Identity.Scopes and Identity.Roles, which are opaque
strings so auth never imports gate. GuardBuilder.Grants loads a session's roles
(the expanded set) and scopes per request and an error fails it; tokens carry
scopes only. A store assigns them; core ships none. ark/iam/permission is one:
Store.Load is the guard's Grants (the facade wires it after Builder.Guard
callbacks), Store.Permissions with Store.Catalog is the apitoken ceiling (set
before Builder.Tokens callbacks, so an explicit Grants replaces it), KeepOne
revokes and forgets lock the holders FOR UPDATE on PostgreSQL/MySQL, counting
holders through including roles, Load bypasses the cache inside a transaction
(detected through AfterCommit), granting a role needs its permissions and its
expanded role names, stale stored names are ignored, and its routes (GET /me/permissions with SelfService, /users/{subject}
with Management) need a fresh session holding the management permission and
refuse escalation. Begin never calls Grants (Guard.active is the login check).
Roles precompute Expand/Permissions in NewRole; two different same-name roles
in one hierarchy are ErrDuplicateName. ark/iam is the facade over
these seams: iam.New(db, store, configure) builds the guard with the default
registries (second factor: otp then recovery; step up: pwd then otp; federated is
no step-up method), Register registers the JSON routes of the enabled features, and
every credential handler requires Identity.Session and guard.Fresh (a user with
no step-up method is fresh after any login). Registration and sign-up on a first provider login are off by default (password.Builder.Registration,
iam.ProviderBuilder.SignUp, per provider), and the token scope catalog takes its grant ceiling
(apitoken.Builder.Grants, GrantTTL, AnyScope) with the shared cache given to NewIssuer. Handlers that read a body are wrapped in internal/web RequireJSON (core contenttype, application/json only, inside each handler constructor, never DELETE). A provider login whose email is verified takes over an unverified built-in user (federation.Builder.TakeOver, set only with the directory: delete password, purge, mark verified, rotate, link, in the login transaction), (it publishes federation.AccountClaimed and, after commit, calls guard.RevokeAll; a first sign-up needs a proven email, federation:email-unverified), and IAM.Prune (apitoken.Issuer.Prune) is the scheduled cleanup of idle device, expired and version-dead tokens (GET /tokens hides the version-dead ones). Registration with the built-in users needs password.Builder.Reset. The package hooks the facade sets (password AfterChange/Registered/Taken, twofactor OnEnable/Verified, apitoken Verified, federation Verified/Fallback/TakeOver/Create) add up with the application's callbacks through internal/web (Then, Both, All, Any, First) instead of replacing them: keep new hook setters composing. The facade exposes no federation callbacks: `Builder.Provider(provider, configure ...ProviderBuilderFunc)` takes one call per provider (a duplicate name is ErrInvalidConfig) with its own `SignUp(bool)` and `Create(fn)`; it keeps one `federation.Links` and gives each provider's handlers `Links.Resolver(configure...)`, whose Create runs before the facade's. `Builder.OnEmailProven` and the other hook and list setters add up; `Password`, `TwoFactor`, `Tokens` and `Permissions` replace their earlier call (a feature is on when its method is called, with no `enabled` argument; a setting whose feature is off is ignored with one `slog.Warn`; GET /account comes from `Builder.Account` (and `IAM.Account(ctx)`) and never encodes application data). AnyScope returns a private marker, so a literal "*" from a grant function is only a scope name; apitoken and the throttles use core ratelimit.AddressKey, not a local bucket. Packages account, password,
twofactor, apitoken, federation and permission never import each other; subjects are strings
and cross-package writes join the context transaction of the one Database. A
password reset calls Users.Rotate, which bumps UserRecord.Version and ends
sessions, pending logins and API tokens; tokens never carry factors. Password reset and email verification are off until `password.Builder.Reset(signer, mailer, resetURL, configure...)` and `account.Builder.Verification(signer, mailer, verifyURL, configure...)` are given (the URLs are the app pages the links open, required, absolute, no fragment; `ResetBuilder.Email`/`VerificationBuilder.Email` replace the default plain-text email and are the only override). IAM queues its own jobs on the app's dispatcher and sends through the app's mailer, keeps no token tables and starts no goroutine: `identity.Queue(dispatcher)` (also `Queue` on the `password`/`account` builders for standalone use) is required with either feature or `New` fails with `ErrInvalidConfig`; the jobs are built per instance by `storage.NewJob` (names `iam-password-reset`/`iam-email-verification` plus `-<instance>` with `_` written `-`, queue `iam.QueueName`), the facade never exposes a job, handler or dispatch func, and `identity.RegisterJobs(consumer)` registers the handlers of the enabled features (`Verifier.RegisterJobs`, `Directory.RegisterJobs`; keep a new job's registration there) in the worker process. `RegisterJobs` cannot read the consumer's queue restriction until ark/iam requires a core with `Consumer.Queues()`; a restricted consumer must list `iam.QueueName`. Links are core `link.Signer` values bound to the password hash (reset) or to the email and verified flag (verification), so state changes kill them; a send may run more than once and an email the mailer rejects as `mail.ErrInvalidMessage` is `queue.Permanent`. Keep the forgot route storing the identifier as typed, and the conditional write that makes a reset single use. `IAM.Migrations()` returns every feature's group for the instance whatever is enabled (definitions live in `internal/migration`, the packages' `Migrations` methods delegate to them), omitting only the built-in users with `Builder.Users`; groups are append-only. `IAM.Ping` checks the enabled features only. ark/oauth requires core v0.8.x: Client.Name(),
LoginHandler() and CallbackHandler(guard, auth.Resolver) (with NonceHandler() and
NativeHandler(guard, auth.Resolver) for Google and Apple ID tokens) match the
Provider and NativeProvider interfaces that ark/iam declares, so Client
satisfies them structurally. CallbackHandler passes the verified auth.External to
the resolver and the returned subject to Guard.Begin with oauth.MethodFederated
(the guard stamps the factor time, keeping an earlier provider auth_time, which can only make the factor older; fresh=1 is recorded in the sealed login state; a generic OIDC provider trusts no email_verified unless OIDCBuilder.TrustEmail(true), and a multi-audience ID token needs azp equal to the client ID; federated
is not a step-up method; ChallengeURL on a pending second factor), and
guard.LogoutHandler() owns the logout route; Verify returns auth.External
(scopes in Claims["scope"]), which the application maps for auth.Bearer. Session data uses
shared immutable `Field[T]` definitions; persisted JSON retains its existing
names and format. Session middleware, not fields or cache namespace TTL, owns
renewal and absolute lifetime. Guard keeps one session record (arkoren:auth:session) and a pending login
(arkoren:auth:pending), not separate stored identities: preserve their raw JSON.
Login records (`core/auth/records.go`) keep one cache entry per subject under
arkoren:auth:logins, independent of the session middleware's namespace, with
`GuardBuilder.SessionLifetime` as TTL because session settings are not exposed.
Old arkoren:auth:user sessions are anonymous. Mutation success is not durable save.
Broadcast, cache,
crypto, database/migrator, feature, mail and storage facades and configurable
memorybroadcast/cache/queue/secret/storage and slogmail use direct construction
policies too. PublisherBuilder omits Events; consumer alone exposes it. Crypto
Previous appends copied interfaces, mail ReplyTo replaces copied addresses,
and memorysecret Values copies both map and byte slices. Mailer.Config remains
a detached reporting record, not a constructor input. LLM ModelBuilder and
EmbedderBuilder separate generation from embedding settings and preserve both
Config reporting getters. Search Builder.Indexes appends copied registrations;
schedule Builder sets Logger/Telemetry/Events, workflow ClientBuilder sets
Codec/Events, and memoryschedule/memoryworkflow Builder sets Logger. Required
workflow registry position stays unchanged. These constructors use direct ordered
once-only callbacks and detached publication too.

Configurable native vendors use the same direct, ordered once-only construction
rule on fresh private drafts at the constructor's documented validation boundary.
Required nil host/registry guards retain their original timing. Shared hosts use
Builder; workflow components use DriverBuilder/RunnerBuilder; AWS SQS broadcast
uses SQSBuilder; OAuth uses ClientBuilder/GoogleBuilder. Publish completed
settings through private composition, never replay user callbacks. Copy owned
maps/slices at input and publication; keep live clients/providers/hooks shared.
Preserve SDK credential-loading contexts and environment chains, request-time
OpenAI hooks, Start-time LaunchDarkly hooks and New-only OpenSearch hooks.
OpenSearch defers owned native construction and SDK validation to Start; its
Client accessor is nil before creation and after Stop. NewFrom keeps immediate
borrowed access and never invokes the configuration hook.
Existing redacted Config records stay reporting-only. Native SDK records and
per-call/runtime/suite options remain unchanged. Settings-free Azure, filesystem,
Resend, SNS and native conversions have no empty builders. NewFrom ownership and
applicable settings are package-specific: SQL pools and Redis cache conversions
are closed by Stop; borrowed S3 and shared-host clients remain caller-owned.
Temporal NewFrom honors NoWorker and WorkerStopTimeout too; a nonzero native
worker timeout takes precedence.

OpenAI NewFrom ignores connection settings but validates them as New does;
API/StrictSchemas/EmbedBatchSize and request hooks apply. OpenFeature and
LaunchDarkly NewFrom have no callbacks. OpenFeature ambient outer maps and OAuth
scope/audience slices copy at input and publication, not arbitrary nested values.
Explicit StrictSchemas(false), MaxRetries(0) and PKCE(false) keep their meanings;
PKCE starts enabled. GoogleBuilder.HostedDomain checks the verified hd claim,
not only the chooser hint. Other OAuth presets have no optional builders; OAuth
Config remains redacted diagnostics only. Only Temporal DriverBuilder exposes
Registry; RunnerBuilder has none and NewRunner's positional registry supplies
both runner and driver. SDK option records retain their native shallow ownership.

Migration definitions, workflows/steps, and LLM agents also publish independent
settings from declaration callbacks. Required execution functions remain stored,
not invoked as construction policies. Workflow registration snapshots handlers
and still requires MaxDuration; Step.Derive provides local policy variants without
reapplying defaults. Search indexes and queries publish from nongeneric
IndexBuilder/QueryBuilder callbacks; groups share a restricted PredicateBuilder
with no ordering or OrWhereGroup. Query.Derive preserves inherited errors and
detaches nested conditions/value lists. Index.Err validates the completed
schema/key rather than storing an incomplete draft's missing-field error.
Schedule entries publish from EntryBuilder callbacks, with required When checked
after callbacks; nil execution functions remain domain errors. Entry settings
copy immutable Spec, not execution functions or captures. All these callbacks
run directly once, synchronously in order on one fresh draft; nil entries panic,
expanded nil/empty slices omit edits, and retained drafts cannot change published
definitions. No migration/workflow/agent/index/entry Derive is added. Engine
and scheduler construction use their component Builder callbacks. Spec,
scalar/composite/object-wide schemas, per-call options, SDK hooks, and
conformance-suite options remain separate concerns.
See the arkoren-go skill for each declaration family's validation and ownership.

**Application keys** live in the stdlib-only `foundation/key` module. Immutable
Shared (exactly 32 symmetric bytes), Signing (ECDSA P-256), and Exchange (X25519)
values centralize generation, strict parsing,
explicit file loading, redacted formatting, and detached exports. Encryption,
link/cursor signing (including previous secrets), Web Push, and Apple Sign In
require typed inputs; changing these boundaries updates all callers and examples.
The offline `arkoren key generate|check|public` command uses the same package,
creates private files exclusively, and bypasses MCP settings. Provider credentials
remain provider-issued (including Apple's signing key). CLI selectors are only
`shared`, `signing`, and `exchange`; generation requires explicit `--out`.
Asymmetric public output defaults to SPKI PEM; `--format vapid` is signing-only.
Exchange supplies native keys to existing protocols: callers authenticate peers
and own KDF domain separation; raw ECDH output is not an encryption key. Keep
signing and exchange identities separate. There is no key-derivation API. Provider tokens
and TLS certificate management are separate concerns. See the consumer
Application Keys and Key Commands guides before changing formats or provisioning.

**Certificates** live in the independent stdlib-only `foundation/certificate`
module. Immutable Identity values contain certificate chains and matching private
keys; Bundle values contain public certificates. Local root/server generation is
separate from loading existing server or mTLS client identities. Native exports
detach owned material. Parsing does not establish time, hostname, purpose, or trust
validity. Keep OS trust operations in the offline CLI, not the library or server.
`server.Builder.TLS(*tls.Config)` opts into HTTPS through the existing lifecycle;
`client.NewTransport(*tls.Config)` clones the native default with retry/telemetry
and standard client idle-pool cleanup; `client.Transport(base)` wraps custom
transports. `Bundle.Pool` is private-only; `Bundle.SystemPool` adds system roots
without changing OS trust and preserves system-loading errors. Core needs no
certificate-module dependency. CLI trust/untrust targets machine-wide stores and
matches exact certificates; tests use isolated backends, never the host trust
store. Before changing these paths, read the consumer TLS Certificates and
Certificate Commands guides for supported formats, platforms, and recovery.

**Foundation modules** (`foundation/certificate`, `collection`, `key`, `problem`, `query`,
`validate`, `totp`) use the standard library only and know nothing of `arkoren.dev`.
Query publishes immutable `Query` values from mutable root and restricted
predicate callbacks; only published statements compile or execute. Keep concrete
Query checks in database row-return guards, telemetry, and pagination in sync.
Pagination derives local window settings, while Count and Seek remain immutable
transformations. Scopes retain independent protected AND boundaries; ordinary
groups share one restricted draft and reject a final empty expression. Raw source
statements retain positional/named binding through the existing dialect compiler.
SQL schema declarations in `foundation/query/schema` publish detached table,
action, and child snapshots before lazy rendering. Their variadic callbacks
share one draft; name validation precedes invocation and whole-declaration
validation follows it. Keep this publication boundary when changing renderers;
arbitrary default values are not recursively cloned.

Validation schemas in `foundation/validate` publish immutable definitions from
variadic typed builder callbacks. `StructBuilder[T]` registers direct typed child
callbacks with its generic `Field` method; composite drafts use `Keys`, `Values`,
and pointer `Value`. Constructor types are inferred from typed callbacks.
Registrations use Go names; duplicates are errors, not replacements. Typed `Use`
attaches reusable published schemas. Follow the callback, publication, and
condition rules in `arkoren-go`; consumers continue to accept `Schema[T]`.
One `ConditionBuilder` composes cross-field and collection observations. Bind
nested Go field paths at construction and keep pure predicate evaluation
separate from violation reporting. Collection assertions never transform input.
The module remains standard-library-only; reuse collection naming and callback
conventions without importing `foundation/collection`. Preserve JSON error
paths, input ownership, and deterministic diagnostics. This API does not alter
MCP, LLM, query, or other construction APIs.
Unprepared execution prepares each value once before entering prepared execution;
prepared execution never repeats normalization or child preparation. Fatal state
stops execution before another unprepared value is mutated. Preserve the existing
default, presence, rule, and child-check ordering when changing these paths.

HTTP problem sentinels expose immutable standard-member accessors, not public
wire fields. Construct with problem.New and derive occurrences with Details.Derive;
keep literal toolkit Type/Title/Status settings directly in sentinel callbacks for
review of stable identity and shared presentation. JSON v2 delegates to one
private tagged representation; HTTP rendering and mutable ResponseContext remain
runtime concerns. MCP metadata records retain their public fields.

**The CLI** (`cmd/arkoren`, `package main`) combines offline project creation and skill management with
a native MCP protocol client. It initializes a connection, reads `tools/list`,
and invokes exact advertised names with `tools/call`. Optional
`_meta["arkoren.dev/cli"]` supplies `group:operation` commands, roles, positional
arguments, examples, and cursor support. Tools without this metadata remain
callable by exact name. Do not infer diagnostic roles from names or hardcode
owner operations. Local command names win only unqualified. Schema-guided JSON
input remains server-validated. Snake_case properties accept kebab-case flag
aliases; exact properties win and map keys remain literal. Follow uses bounded
cursor calls, not a second transport. Never replay a mutation automatically. Output shapes: `arkoren-go`, CLI output shapes.
Keep output failures, safe structured failures, timeout budgets, and cancellation
explicit in the CLI and its end-to-end MCP tests.

The root package owns process entry, static command composition, and embedded
assets. Private mechanisms live in `internal/remote` (discovery, exact wire JSON,
input, wait/follow, and connection ownership), `internal/console` (rendering and
output failures), `internal/files` (confined traversal and safe creation),
`internal/trust` (native trust backends), `internal/skill` (managed bundles and
manifests), and `internal/scaffold` (project rendering and creation).
Scaffolding consumes skill and file mechanisms, not the reverse. Keep embed
anchors at the module root and inject `fs.FS`; the authored skills and template
trees retain their existing locations. Move platform implementations together
with their selection policy and preserve equivalent build constraints.

Exact generic JSON is captured at the SDK's public Connection boundary and
restored only after SDK success. Capture correlates request IDs, but retains one
result per method: preserve sequential `tools/list` and `tools/call` requests.
Before adding concurrent calls of either method, make capture and restoration
per-request rather than per-method. Capture does not bypass SDK decoding errors
or authorize replay after a failed call.

Static commands use `github.com/urfave/cli/v3` in the CLI module only. Build a
fresh command tree per invocation with injected streams and context; Arkoren
owns error reporting and process exit. Keep reserved-global extraction before
dispatch and pass remote arguments directly to the schema-aware MCP parser.
Do not generate a parallel command tree from discovered tools. Resolve endpoint
settings lazily so offline commands and their help never read configuration.
Use urfave's generated static help, including nested command help; keep safety
guidance in command descriptions rather than duplicate handwritten help pages.
Terminal help decorates urfave's default section labels with bold using
per-command templates; keep shared framework templates unchanged and honor
`--no-color` and nonempty `NO_COLOR`. Nonterminal help remains plain.
Bare invocation and `--help` show offline root help with exit 0. `--version`
uses urfave's local version output without configuration or discovery; endpoint
and negotiated protocol information belongs to `status`, not a version command.
Help attaches to the selected command with `-h`/`--help`; there is no explicit
`help` command. Remote discovery uses `tools`, with `--json` for the native
catalog and CLI rules. A remote command's help requires discovery; local help
stays offline.
Remote names are exact MCP names or metadata-derived `group:operation` names,
without built-in diagnostic command aliases. Roles still drive diagnostic
semantics, not command-name shortcuts.

`new` and `new --help` bypass MCP endpoint settings; help is offline. Creation requires exactly one
positional destination (`arkoren new billing` or `arkoren new .`), with optional flags before or after it: module
(absolute destination basename by default, invalid names fail without normalization),
skills-dir (project-relative, default `.agents/skills`), no-agent-files,
dry-run, skip-tidy, and yes flags. Bare `new` reports usage with exit 2 without writing; `--folder` is
removed. Help needs no destination. It writes application files: a cmd executable
(main.go for signals, exit status and `application.Run(ctx, server.App, server.Compose)`),
internal/bootstrap (providers only: logging.go for the `LogHandler` provider, router.go for `Router` with the
welcome route, server.go for `Server`, which owns listener policy and lifecycle, mcp.go for `MCP`),
internal/bootstrap/server (app.go: the `App` provider with the application settings; compose.go: the explicit
list of what the process runs), go.mod, README, Makefile,
Dockerfile, .dockerignore, .gitignore, .editorconfig, .env and .env.example.
No application tests are generated. Every exported declaration of internal/bootstrap is an `application.Provide`
variable that returns the component it makes live or a construction callback for one (a fragment provider such as
`PasswordReset` returning `password.BuilderFunc`, resolved with `compose.Use` inside the facade's callback, which
`arkoren check` treats as composition: a function literal taking `*pkg.XBuilder` of an `arkoren.dev` package); `arkoren add feature` writes `internal/bootstrap/<feature>.go`
with the store, service and surface providers, features never import `application` or bootstrap, and
`arkoren check` enforces both (`feature-imports-application`, `bootstrap-action-func`) and `composer-supply-outside-tests`
(`Composer.Supply` only in `_test.go`). `arkoren add ark iam --with ...` (features only; sign-in providers moved to `add ark oauth`) and `arkoren add ark oauth <provider>...` (google, github, microsoft, apple, oidc; inserts `identity.Provider` into an existing `iam.go`, and `add ark iam` wires declared clients) write the
ark's providers from `templates/add/ark/` (IAM, IAMRouter, IAMJobs, one fragment file per feature, and every missing shared
provider by name with local defaults), insert `compose.Use` lines (`Migrate`, which applies migrations at server startup through a generated `Migrator`, or `IAM.Migrations` inserted into an existing one; `IAMRouter`, mounted under `/auth`), append safe defaults to `.env` (never secrets or key paths), and fetch the ark with `go get` at the version pinned in
`internal/layout/ark.go` (`modulePins`; bump a pin with the release plan's proposal in the same change as the template or
API it needs). The IAM code in `skills/arkoren-structure/references/examples.md` is compared with the generator's output
by `TestExamplesMatchAddArkOutput`; regenerate the example when a template changes.
The go.mod template pins `arkoren.dev/core` to the release that ships with the CLI (the Provider API and
`application.Run`), so bump
it in the same change as any core API the templates need, using the version the release plan proposes
(`arkoren-ci release plan`). Tests build the scaffold against checkout modules with local replaces because
that version does not exist on the proxy until the release is published.
By default it also writes user-owned AGENTS.md and the managed skills (`arkoren` and `arkoren-structure`) under
`<skills-dir>/<name>`, each with its own manifest; `skill.Names` lists them and `skills install|update|status`
handle them together (the first is the result's top level, the rest are under `related_skills`; a conflict in
any skill blocks all writes; `update` installs a skill missing from an older project). `--no-agent-files` skips both;
a custom skills-dir and opt-out conflict. AGENTS.md is project notes plus pointers to both skills, not
toolkit-contributor rules. Existing instruction and skill
paths participate in the same no-overwrite preflight as application files.
Templates mirror the output tree under cmd/arkoren/templates, with .tmpl suffixes and fixed cmd/server for
the command directory. Rendering discovers files recursively in lexical order; add templates at their
output-relative paths rather than maintaining a separate file list. bootstrap.Server reads HTTP_ADDR during
composition; empty/unset preserves :8080. The executable blank-imports
godotenv/autoload: initialization loads .env, preserves existing environment values,
and ignores loading errors. server.App enables debug only for APP_DEBUG=true.
Server owns its Started subscription through MustDefer and unsubscribe cleanup; an inline
callback logs Addr as address after `app started` and runner launch. Keep logging separate from Serve and readiness
transitions; do not format browser URLs or infer schemes, hosts, or public domains.
Compose selects MCP with `if compose.App().Debug()`. Providers construct the component and make it live; Compose
is a list of `compose.Use` calls: feature providers, MCP, then Server. The router tools read routes at call time,
so MCP's position does not matter. The welcome handler serves embedded, self-contained HTML with documentation
links at the root route registered by the Router provider. Full application InfoHandler remains
opt-in and unmounted; applications own access controls for its operational data.
The unauthenticated endpoint selects read-only application, route, and telemetry
tools. MCP registers `compose.Must(compose.MCPTools("app"))` and
`routes.MCPTools("http")` with separate appending `listener.Tools` calls,
without a redundant read-only filter. Composer.MCPTools attaches bounded
in-memory capture with no external export. Router registers the application's telemetry
middleware before routes with the default TrustNone; without debug capture or a configured
driver it is a no-op. MCP shares the same telemetry handle, main listener and
inherited middleware, with no separate server or lifecycle bindings.
The starter registers secureheaders, telemetry, then same-origin csrf middleware
before routes. Package defaults omit HSTS pending deployment-owned HTTPS policy,
grants no CORS permissions or extra trusted origins, and preserves the welcome
handler's stronger CSP. Safe methods must remain free of state changes; scope
exceptional cross-origin routes explicitly. CSRF is not authentication and
allows requests without browser-origin headers. These defaults do not add host
validation, proxy trust, cookie policy, or protection for exposed debug tools.
HTTP_ADDR controls diagnostics exposure, so documentation requires debug off in
production and loopback binding for development.
The generated .env selects loopback and debug, is exclusive-created with mode 0600,
and is gitignored. The example disables debug. Neither needs secrets; no unused keys
or tokens are generated. ARKOREN_MCP_URL points the CLI at /mcp on the HTTP listener.
The starter uses providers and direct constructor calls only: no DI flag or container
dependency. application.Run builds server.App, composes server.Compose and runs the app; MCP
construction errors and real lifecycle failures propagate. The application reports
failures before telemetry finalization; pre-start and finalization errors reach
the configured handler only. The executable's run helper returns application.Run directly,
using application.NewSignalContext(context.Background()) and deferring its stop
function before main maps failure to exit 1 (0 on clean shutdown). Core owns
SIGINT/SIGTERM registration through os/signal.NotifyContext; terminal echo is
unchanged and generated code owns no signal worker.
The generated app owns the lifecycle. Missing/empty destinations proceed;
nonempty destinations including `.git` require default-no confirmation or explicit `--yes` noninteractively.
Generated-path collisions always fail, including an existing go.sum when tidy is enabled.
Dry-run lists choices, files, and conflicts without prompting, writing, or network access.
After writing, creation runs `go mod tidy` in the generated directory with
`GOWORK=off`; `--skip-tidy` leaves dependency setup to the caller for offline creation.
Dependency failures preserve the generated files, return failure without a success
report, and direct the caller to retry `go mod tidy` in that directory.
Generated application files and AGENTS.md are user-owned: no application generator
state, driver/feature generation, regeneration, or Git initialization.
See `cmd/arkoren/skills/arkoren/references/guides/first-steps/creating-a-project.md` for the user workflow.

`skills install|update|status` and `skills --help` also bypass
endpoint settings. `--dir` names the skills parent (default `.agents/skills`)
relative to the current directory, with no parent search. `--dry-run` is read-only.
The CLI directly embeds the sole authored consumer tree at
`cmd/arkoren/skills/arkoren/`, so go install works independently. `make generate`
updates only that skill's guide index; it does not generate an archive or API pages.
Never bundle contributor skills or fetch GitHub/main/latest automatically.
The manifest `.arkoren-skill.json` records schema, name, content revision, and
managed path hashes. Revisions identify content, not Go-module compatibility.
Install requires an empty directory or matching unchanged installation; update
requires valid ownership. Local edits/deletions, unsafe links, and new-path
collisions block all writes. Preserve unrelated files; remove only unchanged
obsolete managed files. Recheck hashes before writes, replace files atomically,
and commit the manifest last. The whole update is not transactional; errors name
partial work for manual recovery. No force-overwrite or AGENTS.md mutation.
Run only one installer at a time. Updating the CLI supplies new documentation;
there is no independent remote skill release/lookup path.

`run` takes an `environment` (streams, env lookup, working
directory, terminal flag) so the end-to-end tests drive it against a real
MCP endpoint over httptest. CLI bearer precedence is `-token`, then environment
`ARKOREN_MCP_TOKEN`, then the same key in `.env`. Supply an existing bearer API
key, JWT, or OAuth access token;
token acquisition/refresh, cookies, and mutual TLS are not automatic client features.
The retired inspection-token variable has no compatibility alias.
All stdout paths share a first-error boundary: short writes become
`io.ErrShortWrite`, and output failures, including EPIPE, take precedence over
command status and exit with code 1. The executable ignores SIGPIPE so broken
pipes reach this policy. Final stderr diagnostics are best effort; output failure
is never successful follow cancellation.

## Terms

Use these words in docs, errors, and APIs.

- **Arkoren**: a modular Go toolkit: libraries the application imports and
  calls, built on standard types (`http.Handler`, `*slog.Logger`,
  `context.Context`), each module usable alone, with drivers the application
  chooses. Never "framework": no dependency injection, and nothing calls
  application code except functions it registers. Name its own code
  "core", "Arkoren packages", or the package itself.
- **Transaction**: the outermost unit of work on a database, committed or
  rolled back as a whole; code joins it by running with a context inside it.
  Not "tx context" or "unit of work".
- **Nested transaction**: a transaction started inside another on the same
  database; it rolls back only its own work, which is final only when the
  outermost commits. Savepoints are the mechanism, not the term.
- **After-commit hook**: a best-effort callback run once the outermost
  transaction commits, lost if the process crashes first. Not "on-commit
  callback".
- **Migration group**: an ordered sequence of migrations shipped by one
  package, ordered and checked apart from the application's own. Not
  "namespace".

## Decisions

Settled; reopen only with the owner.

- **Transactions travel in the context.** `WithTransaction(ctx, fn)` hands
  `fn` a context carrying the transaction, and every `*Database` call joins
  the one its context carries; there is no `tx` handle. Service layers that
  only take `ctx` compose into one unit of work, and other contracts (an
  outbox, a database queue) can enlist without knowing the driver. Nested
  calls are savepoints, so an inner failure undoes only inner work on every
  database. Consequences: create one `*Database` per driver; a goroutine
  outliving the transaction gets `sql.ErrTxDone`; no transaction options
  (isolation, read-only) until needed.
- **Sessions pin execution, not commits.** `WithSession(ctx, fn)` carries one
  retained physical connection through the context. All facade SQL, locking,
  and transaction creation join its ordered session/transaction scope chain;
  completed matching scopes fail instead of falling back to a root pool.
  Sessions never reconnect or replay work. Nested sessions borrow the connection
  but expire their own handles and release their new nontransactional locks.
  Transaction acquisitions belong to the outermost transaction and survive
  nested rollback/panic; preexisting session locks remain session-owned. Locks
  are non-reentrant by native key. Close cursors and release locks before pool
  return; discard uncertain sessions. Confirmed commit followed by cleanup
  failure wraps `ErrAfterCommit`, so the facade still emits committed and runs
  hooks. A callback-origin marker still requests rollback. Root/native access
  bypasses scopes. Wrappers preserve wrapping in both callback methods.
- **The dialect is a runtime value.** Every `database.Driver` reports
  `Dialect()` from a closed set (ANSI, PostgreSQL, MySQL, SQLite); there is no
  `Database[D]` type parameter and no ANSI fallback. Portable code compiles for
  whatever the driver reports, so the same app runs on SQLite in tests and
  PostgreSQL in production. Dialect-specific code checks at runtime
  (`migrate.MigrationBuilder.Only`, `db.Dialect()` in a constructor).

- **Packages ship migrations; they never run DDL.** Drivers never run SQL
  DDL. A driver or package that needs tables exposes
  `Migrations() []migrate.Definition`, and the application adds it to its
  migrator.
  Define each item with `migrate.NewMigration` and a callback whose parameter is
  `migration *migrate.MigrationBuilder`; put Up/Down/Only settings in that callback.
  Published definitions keep their
  getters and grouping behavior, not fluent configuration setters. Construction
  copies owned step/dialect slices without invoking migration functions; the
  application's migrator remains the only DDL execution owner. Migrator and
  driver construction use their role-specific callbacks; rollback options remain.
  - Instances: optional `Builder.Instance(name)`; default `""`, otherwise
    `[a-z0-9_]`, 1-40 bytes.
  - Group: `arkoren.dev:<module>:<package>`, plus `:<instance>` when set
     (driver migration tests check the shipped group identities and behavior). Two instances without
    `Builder.Instance` collide at `Add` with `ErrDuplicateID`.
  - Ids: short, stable step names (`documents-create-table`). `migrate`
    prefixes them with the group; never write `group/` by hand (a slash in a
    grouped id is `ErrInvalidMigration`).
  - Tables: `<table>` for the default instance, `<instance>_<table>`
    otherwise. Table names are not configurable. Renaming an instance is
    unsupported.
  - Each shipped migration touches one table and creates it strictly, without
    `IF NOT EXISTS`, so a leftover table fails loudly.
  - The constructor's readiness check (`Ping` or `Start`) verifies the tables
    exist, read-only, and fails with the contract's `ErrNotFound`, naming
    `Migrations()`. It never creates them.
  - `Migrations()` depends only on the instance and structural choices (such as
    the application's own users replacing the built-in users table), never on
    feature switches: a module with optional features returns every feature's
    groups, generated without constructing the disabled features (share the
    definitions through the module's `internal/` package and have the
    subpackages' methods delegate), so enabling a feature later needs no new
    migrator call. Groups are append-only; never rename a group or an id or edit
    a shipped step. Readiness checks still cover the enabled features only.

## Publishing

### Dry-run planning

`Release preview (dry run)` proposes versions and notes only. The separately
authorized unattended publisher below owns publication. The preview has only
`contents: read` and `actions: read`; keep tag rules and release credentials out
of this workflow. It consumes API metadata, not upstream artifacts or caches.

Automatic previews follow successful main-push CI and check out the upstream
`workflow_run.head_sha`, not `github.sha` or the latest main tip. Before planning,
the evidence helper requires the latest eligible CI and Website runs and their
`CI gate` and `website` jobs to succeed at that exact SHA. A later failed or
pending run cannot be replaced with an earlier green run. Missing/pending runs
have a bounded 15-minute wait; failures block immediately. Manual dispatch takes
an explicit full SHA on the selected branch; main accepts push/manual evidence,
other branches require successful manual CI and Website runs at that SHA. Manual
mode is also validated-only and never authorizes publication.

The planner reads canonical tracked modules from the committed tree, excluding
ignored/untracked private modules, nested examples, worktrees and caches. It uses
each module's own latest reachable plain directory-prefixed `v0.X.Y` tag. Tags
must have monotonically comparable ancestry; malformed tags, v1+, multiple
versions for one module on one commit, and conflicting histories block the plan.
Other modules may share a tag commit. An exact escaped tag pattern selects the
module's baseline before git-cliff constructs its commit-keyed tag map.

git-cliff owns conventional-commit parsing, version increments and release notes.
The version pin is `cmd/arkoren-ci/internal/release/tool.json`, embedded by the
command alongside trusted cliff configuration. Workflows read `release tool`
and install that version with SHA-pinned `taiki-e/install-action`, checksum
verification enabled and `fallback: none`. Check the pinned action manifest and
upstream release assets before updating it. Local installation is an explicit
prerequisite, not a custom archive installer. Run `make maintenance-check` using
that binary, plus `make workflow-check`, before merging planner changes.
Use the [upstream release](https://github.com/orhun/git-cliff/releases),
[bump policy](https://git-cliff.org/docs/configuration/bump/) and
[GitHub workflow-run semantics](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#workflow_run)
when changing tool pins or trigger/evidence handling.

Changes accumulate from each module's release tag, including changes from earlier
failed CI runs. Actual changed files determine module ownership, not commit
scope. A multi-module commit applies its classification to every touched payload.
Fixes propose patches; features and breaking changes propose minors under 0.x.
Unknown/nonconventional payload commits and conventional maintenance changes
conservatively propose patches. Reverts do not cancel earlier semantic changes:
feature plus revert still proposes a minor. Ordinary merges add no duplicate
entry; merge-only payload resolutions block planning and require an explicit
non-merge change commit. Signed ordinary merges remain supported.

Root website, CI and contributor instructions do not affect module versions.
Within modules, Markdown/reStructuredText, `_test.go`, `testdata/`, `tests/`,
`docs/`, agent/CI directories and license files are non-payload paths. Other
files are conservatively payload. The CLI's `cmd/arkoren/skills/` tree is embedded
runtime payload: even `docs(cli): ...` changes there propose a patch (features or
breaking markers still take precedence). Keep other embedded runtime assets out
of excluded documentation/test paths. Ignore-file/filter omissions block the
plan instead of silently dropping selected commits.

Missing tags never bootstrap an existing module's import history. For a genuinely
new tracked module, a local `--initial-module DIRECTORY` explicitly requests a
`v0.1.0` entry; its manifest must be absent from every reachable release baseline.
Automatic and dispatched workflows intentionally offer no initial-module override:
review that new-module policy before extending them. No eligible payload means
no proposal. Plans do not adopt dependencies, cascade releases, query unpublished
proxy versions, modify manifests, write changelogs/version commits, open release
PRs, or create tags/releases. Artifacts expire after 14 days.

For local inspection, build `cmd/arkoren-ci` and run `arkoren-ci release plan`
with `--repo` selecting the checkout, `--sha` the full commit ID and `--output`
outside the checkout. Set `GIT_CLIFF` to the pinned binary if needed.
`release evidence --output FILE` validates GitHub trigger metadata and checkout
before reading paginated workflow/job metadata with a read-only gh credential.
Local plans explicitly say they have no attached CI
evidence; Actions attaches exact-SHA evidence. The JSON contains every module's
path, baseline/current/proposed version, matching commit messages/files, notes,
SHA and skip decision. Review the Actions summary and JSON together. A nonempty
plan is a proposal, not release authorization.

### Unattended publication

If the publisher is administratively paused, retain global creation protection
without bypass until the reviewed implementation and merged-main checks pass.
Restoration requires explicit authorization and readback of the existing exact
App-only creation policy. A code merge alone does not authorize policy changes.

`Publish modules` follows successful trusted main-push CI, using the upstream
`head_sha`. It executes reviewed main code, independently recomputes the planner
result and requires fresh exact-SHA `CI gate` AND `website` evidence before
publication credentials. Recovery also requires exact-green evidence for the
current main implementation executing the older signed plan. Manual dispatch selects an exact main SHA; it is an
emergency retry, not a routine release approval. Missing/pending evidence has a
bounded wait; failed/cancelled evidence blocks. No upstream artifacts or caches
are executed. The preview remains independently read-only.

Every phase reads the current remote main SHA through the API and fetches that
exact commit (`git fetch --no-tags origin <sha>`, anonymous; the repository is
public and the checkout keeps no credentials) when the job-start checkout lacks
it, because release-notes and Dependabot merges advance main mid-run. Ancestry of
the publisher code and batch SHA is checked against that API-read main only. Git
exit 1 is untrusted history; any other git failure or a failed fetch is a
distinct operational error. A fully tagged older batch therefore still finishes
its prereleases after main advances; `fresh` still refuses stale new proposals.

The public module inventory must match `.github/release-modules.json`'s `public`
array; `development` modules never enter plans or namespaces. New modules need
a reviewed allowlist, baseline policy and administrative creation-ruleset update;
the publisher cannot grant itself namespaces. Only plain directory-prefixed
`v0.X.Y` versions are allowed. With neither a new proposal nor an incomplete batch,
no App token, private signing-key file, tag or release is needed. Public probes
only target already-created refs. Do not manufacture payload to test activation.
Source imports still require their separate import/baseline policy.

Publication jobs are serialized without cancellation. A fresh batch must target
the current main tip; an older unsigned candidate stops so the latest green
main plan covers accumulated changes since each module's tag. Once signed tags
exist, recovery finishes their original batch even if main advances. Every tag
annotation stores the complete original planner result, exact notes, expected
module set, SHA and SHA-256 plan digest. Recovery verifies the signature and
recomputes the original result in a disposable clone with only that batch's tags
removed. Keep planner/tool changes compatible with recorded-batch recovery.
Recorded batches check their plan inventory against the policy committed at
their own plan SHA (original-array or policy-less commits keep their committed
public inventory), so adding a public module never invalidates earlier signed
batches. Every existing tag's directory must still be in the current public
policy or be retired, so removing a namespace from `public` without retiring it
blocks publication; fresh plans compare against the current policy exactly. A
retired directory is accepted only for its skipped bootstrap `v0.1.0` tag; any
later tag there is an error, because a retired namespace never published a
signed batch. `release policy check` requires retired selectors to be absent
from both creation rulesets, so the global lock blocks new tags there; update
and deletion stay blocked by the immutable ruleset.
Canonical v1 JSON retains Python `ensure_ascii=True`, sorted keys and compact
comma/colon separators. Policy schema versions do not change signed batch schema
or the original module records. Historical commits without classification policy
or with the original array allowlist retain their original committed-public
inventory during recomputation.

Plan schema 3 uses readable release titles and matching note headings: `Core v0.1.1`,
`CLI v0.1.3`, `Driver: RabbitMQ v0.1.1`, and `Foundation: Validate v0.1.0`.
Go tags retain directory prefixes. `internal/release/title.go` owns schema-3
category and brand spellings; changing those spellings for existing modules
requires a new rendering schema. git-cliff still owns note generation and version
selection; the planner supplies the display title as native context metadata.
Keep `DRY RUN` in the preview summary, outside canonical notes.
Plan schema 4 is schema 3 plus `release.EscapeHTML` on notes: the website importer
rejects raw HTML, so unquoted placeholders such as `/<name>` from commit bodies are
escaped outside code spans (which may wrap onto continuation lines, never across
blocks) and fences; it errs toward escaping (indented lines too) and escapes
autolinks other than HTTP(S)/mailto. Schemas 1-3 stay byte-frozen for recovery;
schema 4 freezes when its first batch is signed, so later output changes need a
new schema.
Schema 2 retains tag-shaped neutral headings through frozen `neutral.toml`;
schema 1 retains frozen `historical.toml`, including its preview label.
Recovery selects both note rendering and GitHub release titles from the recorded
schema; the signed annotation envelope and canonical-v1 JSON encoding remain
unchanged. Preserve existing release names, bodies and signed tags exactly.
New batches require their schema's canonical heading before signing; tests cover
native notes, preview labeling, publication input, and byte-exact recovery of
both older schemas.

Tags are SSH-signed annotated objects using the dedicated automation principal
`arkoren-releases@arkoren.dev`, not an App authentication key or human key.
`.github/release-signing.allowed-signers` pins the reviewed Ed25519 public key
(fingerprint `SHA256:sNZGlY9u6kzYA+agDXpdk/nM5qa3tVt/RDeQPfF6UXM`). The separate
repository secret `ARKOREN_RELEASES_TAG_SIGNING_KEY` supplies its private half.
Each job checks the public/private match, uses private temporary files and verifies
tags against that committed trust file. No account/global signing trust is
modified. This proves the pinned automation signature; GitHub's web UI may not
show a Verified badge for this identity. App authentication alone does not sign tags.

The existing Arkoren Releases App (`5540931`, installation `176874315`) uses
`ARKOREN_RELEASES_PRIVATE_KEY` with a repository-only installation token requesting
Contents write only. Ordinary `GITHUB_TOKEN` retains Contents/Actions read for
evidence. App releases emit `release.published` events for website notes; built-in
write tokens would suppress that downstream automation. The App has no
administration permission or main bypass. It creates no release PR, manifest pin,
version constant, changelog commit, binary asset or aggregate project release.

The Go command exposes explicit `release publish prepare|preflight|tags|verify|releases`
phases. The workflow mints a tag-write token only after preparation, revokes it
immediately after the short tag phase, then runs public verification without App
credentials. Only after successful public builds does the official App-token
action mint a fresh release-write token. A local same-job verification receipt
binds the full manifest and executing code SHA; release creation revalidates it,
source plans, exact-green evidence and remote signed objects. Receipts are not
upstream artifacts or independent authorization. Token expiry during public
builds cannot invalidate the later release-write credential.

The publisher pushes all batch tags atomically, without a force option. A lost
response is reconciled against exact remote tag objects and verified annotations.
Conflicts stop; existing tags are never moved or deleted. After refs exist,
bounded retries check the normal public Go proxy and checksum database, build
each exact downloaded module with `GOWORK=off` and install the exact CLI version
when released. Only then are GitHub releases created idempotently with the
planner's exact notes, `prerelease=true` and `make_latest=false`. Creation is
confirmed by re-reading the full release listing with bounded backoff (about
3m43s) because GitHub can briefly omit or show stale just-created releases;
pre-existing conflicts stop immediately, and exhaustion fails without
recreating, so a same-SHA rerun resumes. A complete release
set is the durable completion checkpoint: every public build passed before any
release in that batch was created. Missing releases resume from signed annotations
even when the current planner sees nothing unreleased. Existing differing
notes/flags stop instead of being overwritten: prepare checks every existing
release of every signed batch, completed or not, and reports all conflicts with
tag, field and remedy. A plain edit of a release body therefore blocks all later
publication. The only accepted body drift is a reviewed
`.github/release-corrections.json` entry (schema 1: tag, `body_sha256` of the exact
API body, reason), read from the executing main checkout; created releases always
carry the signed notes, and an entry naming no published signed release is an
error. Pin first, then `gh release edit TAG --notes-file FILE` with those exact
bytes, so no blocking window opens. `release notes audit` runs the same check
read-only before the notes import (full-history checkout), surfacing an edit on
its `release.edited` event. The website importer names the failing release and
this remedy; never tell maintainers to edit release bodies directly. A public verification failure
preserves versions and retries those same versions; it is not a new bump.

Version-tag immutability remains non-bypassable in ruleset `26273278` (update,
deletion and non-fast-forward). Two creation-only rulesets split its former
creation lock: one locks global version namespaces except the reviewed canonical
module `/v0.*` selectors; the other covers only those selectors and permits
Integration App `5540931` alone. Root, unknown, Hatchet and v1+ creation remains
locked. Main ruleset `26273253` is unchanged. `arkoren-ci release policy check`
audits these selectors with existing administrative read access; add `--locked`
when global creation is temporarily locked. The separately authorized
`release policy activate --output NEW_SNAPSHOT_DIRECTORY` requires both existing
creation-only rulesets to match exactly before removing only the original
creation rule. It records before/after snapshots, requires exact-green main
evidence and restores the global creation lock on uncertain activation.
The publisher never invokes administrative policy changes.

For emergency recovery, dispatch `release-publish.yml` on main with `sha` set to
the original full batch SHA. It revalidates main ancestry, signatures, source plan
and fresh exact-SHA CI evidence, completes missing publications and checks public
consumers. For a new unsigned candidate made stale by main advancement, dispatch
the latest exact-green main instead. Use `preflight-only=true` to validate App
scope and sign/verify only in a disposable local repository, without remote writes.
Do not delete/move refs or invent another version to hide a failure. Inspect the
workflow stage and original tag annotation; resolve provenance/configuration
conflicts through a reviewed fix. An empty-plan preflight does not prove a live
tag push, release event or website-note PR: the first genuine payload exercises
those operations. Website-note PRs use their own green-only native auto-merge;
their merge triggers the normal Cloudflare website deployment, not module pins.
The notes reconciler owns branch freshness after main pushes and release events;
its schedule recovers missed events. Preserve signed, fast-forward-only history
and compare ancestry as well as trees. Inspect existing PRs even for empty imports:
close a superseded owned PR only after confirming no pending additions disappear.
Retry with fresh isolated checkouts and imports, never stale prepared bytes. Keep
the App token out of Git, npm and read-only inspection; only verified publication
receives it. A successful sync requests auto-merge, not proof of an actual merge.
Persistent failures remain blocked and visible; no bypass or merge-queue policy
activation belongs to this reconciler.

### Module and dependency boundaries

Consumer documentation uses canonical module installation commands for available
modules. Mark unpublished integrations as pending; do not present their install
commands as usable. Keep contributor build instructions separate.

Keep the committed root `go.work` for shared development. Its relative `use`
paths name only imported modules and expand as modules land. Module manifests
declare real dependency versions without local `replace` directives; verify
each module with `GOWORK=off`, independently of the workspace. For future core
imports, resolve canonical foundation pseudo-versions from the merged foundation
import commit instead of inventing versions. Source imports create no release
tags. The ignored `go.local.work` may retain excluded local modules; select it
per command with `GOWORK="$PWD/go.local.work"` from the repository root, or use
its absolute path elsewhere. Keep `go.local.work.sum` ignored.
The website must answer `?go-get=1` on every path below `arkoren.dev` (a
catch-all route) with
`<meta name="go-import" content="arkoren.dev git https://github.com/arkoren/arkoren">`;
Go maps `arkoren.dev/core` to the `core/` folder by path. Each module is
tagged with its folder as prefix (`core/v1.2.0`, `driver/aws/v1.0.0`) and
versioned independently, including during 0.x development. There is no root
module or root version tag. If the repository is ever split,
repository names follow the first path segment (`arkoren.dev/<repo>` is
`github.com/arkoren/<repo>`). The consumer skill tree, `website/`, and `.agents/`
hold no Go code.

The manual v0.1.0 bootstrap is complete: six foundation modules, core, 36 driver
modules and the CLI retain their immutable signed baseline tags and prereleases.
Hatchet remains unpublished and excluded. Dependency adoption is explicit, not
an automatic consequence of publication. A contract change coordinates affected
consumers, but modules need not share one release version or merge commit.
The publisher never edits manifests or runs tidy. For an intentional dependency
update, use publicly available versions, review scoped `GOWORK=off` manifest/sum
changes and verify every affected module independently. Foundation remains
stdlib-only. Workspace resolution, local replacements and disabled checksum
verification cannot substitute for a missing published dependency.

## Make a change

Each row lists what must change together. Finish with `make check MODULE=...`
for each affected module. After guide changes also run
`make generate` and `make docs`. API declarations live in Go doc comments and
on pkg.go.dev; the website's API catalog links modules rather than copying them.

| Change | Also touch |
|---|---|
| Fix a bug in one package | A test reproducing it, plus affected project-skill guides, API notes, and contributor instructions when documented behavior or safety constraints change. For driver/contract behavior changes, recheck the service's compatibility matrix under the developer-documentation matrix rules. |
| Change a contract's interface or documented behavior | The `Driver` doc comments, `<contract>test` suite, memory implementation, every vendor implementation found through grep/Go tooling, relevant guides and the service drivers page's compatibility matrix. |
| Add a driver to an existing vendor module | Copy a sibling's layout; package doc comments and examples, README discoverability, Choosing a Driver, and the provider section and compatibility-matrix row on the contract's drivers guide. |
| Add a vendor-local HTTP adapter without a service contract | Package doc comments/examples, the feature guide and Choosing a Driver's protocol-adapter catalog, and README discoverability. Update consumer safety rules; no memory driver is required. |
| Add a vendor module | As above, plus `driver/<vendor>/go.mod` requiring a real core version, a relative `use` line in `go.work` for shared development, and `driver/<vendor>/compose.yaml` when tests need services (fixed `127.0.0.1` ports not used by another module). Verify with `GOWORK=off`; never require another driver module or add local replaces. |
| Add a core package or middleware | Follow the boundary rules above; include `doc.go`, public examples and relevant consumer guides. Middleware takes `Middleware(required..., configure...)`. |
| Change a public API | Update Go doc comments/examples, all callers, relevant consumer guides and affected contributor rules. Keep matching public `BuilderFunc` aliases consistent with drafts and callback signatures. |
| Add an ark | `ark/<name>/go.mod` requiring a real core version, a relative `use` line in `go.work` for shared development, package docs/examples and relevant guides. Verify with `GOWORK=off`; use no local replaces. It may not import `core/internal` or another ark. Update the Arks guide's availability statement and the website module catalog when the first ark ships. |
| Add a driver or package that needs tables | Ship `Migrations()` with stable groups and short ids; validate `Builder.Instance`; use read-only readiness checks returning `ErrNotFound` and naming `Migrations()`. Tests must execute migrations before use and exercise two instances. Document application-owned migration execution in package docs and driver guides. Preserve existing group identities and test actual behavior rather than just source spelling. |
| Add diagnostic MCP tools to a package | `MCPTools(prefix)` on the owner, direct tool/adapter tests, Go doc examples and diagnostic guides. Composition selects and authorizes tools. |
| Change MCP CLI metadata or safe failures | The `cmd/arkoren` decoding and renderers, its end-to-end MCP tests, and the `guides/cli/` pages. |
| Change a foundation module | The module's README, Go doc comments/examples and relevant guides; for `validate`, run `GOWORK=off go generate ./...` in it (a test fails on drift). |
| Add, remove, or rename a module | Update relative `use` paths in `go.work`, real dependency requirements and the website module API catalog. Keep paths canonical for `scripts/ci-modules.sh`; run its fixtures through `make workflow-check` and inspect both emitted inventories. |

Refresh the only generated consumer documentation with:

```sh
make generate
make docs
```

Generation uses the website's Node dependencies and shared navigation tree.
The website build checks index freshness without writing. Review public builder
aliases, stable problem identities and dependency boundaries explicitly; there
is no repository-wide AST policy suite. Module compilation and executable
examples verify indirect callers, method values, generic inference and behavior.
