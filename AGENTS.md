# arkoren

Modular Go 1.28 toolkit (`github.com/arkoren/arkoren`) with independent modules
and no root module. `core/` is `arkoren.dev/core`: application lifecycle,
`http/` request handling, and `service/` contracts, memory drivers and
`<contract>test` conformance suites. `driver/<vendor>` holds modules that
implement a `core/service` contract and run its conformance suite; `ark/<name>`
holds every other opt-in module on core that ships behaviour: protocol modules
and features, with extra duties for those that own tables (currently
`ark/iam`);
`foundation/<name>` holds stdlib-only libraries. `cmd/arkoren` is the consumer
CLI; `cmd/arkoren-ci` is a separate stdlib-only development command, never a
release or consumer dependency. `cmd/arkoren-wiring` is a development-only
module that requires `ark/iam` and `ark/oauth` and tests them together
(they never import each other); it is never released. `scripts/` holds workflow fixtures. The committed
`go.work` joins imported and explicit development modules. Module
manifests declare real dependency versions, with no local `replace` directives; `GOWORK=off` checks remain the
independent-module authority.

During the incremental import, the ignored `go.local.work` preserves the full
local workspace. Select it per command with `GOWORK="$PWD/go.local.work"` from
the repository root (or use its absolute path from another directory). Keep
its checksum file ignored too; do not change global Go environment settings.
Source imports use canonical dependencies resolved from merged source and create
no release tags. For an explicitly authorized release, follow Publishing in
the `arkoren-codebase` skill. Source import authorization alone does not
authorize a release.

`.github/workflows/release-preview.yml` remains read-only. The separately
authorized publisher uses reviewed main code, exact-green evidence and signed
immutable batches. Follow Publishing in `arkoren-codebase` for provenance,
namespace policy, phased App credentials and same-SHA recovery. Preserve signed
v1 batch bytes. Publication never adopts dependency pins. Administrative policy
activation is separate from the publisher and requires explicit authorization.

## Go 1.28 rework

Work on `feat/go1.28` follows `.agents/rework/go1.28.md`: read it completely before
starting a task. It wins over the skills until they say the same, and it is deleted
before the branch merges into `main`. Code not yet reworked still uses the old API.

`make style MODULE=...` checks the multi-line literal rule. It fails only for modules
listed in `.github/style-modules.txt`; each task adds its module there. `make act
MODULE=...` runs the real CI jobs on the committed tree with `act` and Docker
(`MODULE=workflows` runs the tooling job). It refuses a dirty tree and lets one
integration job run at a time across worktrees. Until golangci-lint supports Go 1.28,
`make lint` is the module toolchain's gofmt, `go vet` and `make style`.

## Find code before reading it

Use glob and grep to locate the owning package and its callers; read the relevant
declarations and tests. Use `go doc arkoren.dev/core/<pkg>.<Symbol>` (or the
driver/foundation module path) for declarations and contracts. Consumer guides
live in `cmd/arkoren/skills/arkoren/references/guides/`; API declarations live in
Go doc comments and on pkg.go.dev, not duplicated local API pages.

Never read `go.sum`, `go.work.sum`, `website/package-lock.json`, or
`foundation/validate/wrappers.go`.

## Skills

- `arkoren-go`: load before writing Go; API, ownership, lifecycle and test rules.
- `arkoren-codebase`: load before crossing packages or adding a package/driver;
  boundaries, domain terms and coordinated changes.
- `developer-documentation`: load before changing READMEs, website prose, or
  consumer guides. Preserve source-backed safety, fidelity and driver matrices.

## Invariants

- A contract change updates its `<contract>test` suite, memory driver and every
  vendor implementation. Find implementations and all callers with grep and Go
  tooling; there is no generated contract map.
- Core has no third-party dependencies and never imports a driver, ark or CLI.
  Driver modules never require other driver modules; arks never require other
  arks or import drivers outside tests. An ark with tables stores user data by
  subject, registers `OnForget`, ships `Migrations()` and runs three-database
  integration tests (see `arkoren-codebase`). Foundation modules import only the standard library. `cmd/arkoren` may
  require core and its pinned MCP SDK; keep dependencies small because a
  `go tool` dependency enters the consumer's `go.mod`.
- Separate modules live under `cmd/`, `driver/`, `ark/`, and `foundation/`, never
  below `core/`. Drivers never run DDL: packages needing tables ship
  `Migrations()` for application-owned execution (see `arkoren-codebase`).
- Public API changes update Go doc comments and relevant guides/examples.
  Construction takes required arguments and one options literal (`New(required...,
  options ...Options)`, parts as `pkg.NewX` with `pkg.XOptions`); no builders or
  `BuilderFunc` aliases exist. Non-empty typeless and `...Options` literals are
  always written on several lines. Migrations are forward-only. Preserve stable
  problem identities and shipped migration groups. Review options naming, problem
  conventions and module boundaries; there is no repository-wide AST gate.
- Consumer documentation has one authored tree, `cmd/arkoren/skills/arkoren/`,
  directly embedded by the CLI and read by the website. Update relevant consumer
  rules and contributor skills (`.agents/skills/`, linked from `.claude/skills/`)
  with behavior changes. `make generate` updates
  only the consumer guide index; no API, map or archive generation is required.
- Every service drivers page requires a compatibility matrix. After driver-page
  edits or driver/contract behavior changes, recheck each affected provider's
  coverage, evidence, portable statuses and shared presentation using
  `developer-documentation`.

## Commands

Run `make` from the root for help. Select a canonical module root explicitly:

```sh
make test MODULE=core PKG=./http/... RUN=TestRequest
make check MODULE=core
make integration MODULE=driver/redis
make generate
make docs
make workflow-check
GOWORK=off go -C cmd/arkoren-ci run . inventory
```

`.github/release-modules.json` is the versioned classification authority: public
release namespaces, explicit development-only roots and optional `retired`
directories (once published, never again: they must be absent from disk and from
both creation rulesets, and keep only their bootstrap `v0.1.0` tag). CI discovers all canonical
filesystem modules, including ignored local ones (a clean checkout currently has 48 modules
and 16 integrations); release preparation validates only the exact committed public set
(46). `inventory --commit FULL_SHA` reads policy and manifests from that commit.
The Go command owns inventory, release plans, exact-SHA evidence, publication,
notes-PR ownership and administrative policy checks. Native gh owns auto-merge
and prerelease creation; website TypeScript owns Markdown import/validation.
Historical-v1 decoding is explicit recovery, not current namespace approval;
signed canonical-v1 bytes must remain unchanged.

`test` runs short tests with normal built-in vet defaults. `check` runs
golangci-lint (including configured govet) and short race tests with test-time
vet disabled to avoid duplicate work. Ordinary module test and race results
retain Go caching: neither target passes `-count=1`.
Race targets set `CGO_ENABLED=1` only on the test
command and require a C compiler; do not change global Go environment settings.
All shared Go recipes use `GOWORK=off` to verify module requirements.

Configured govet is the routine paired-check authority. Standalone toolchain
`make vet MODULE=...` runs in scheduled/manual audits to bypass golangci-lint's generated
diagnostic, exclusion and version filtering. It does not restore fieldalignment
or shadow: those analyzers are not enabled by default toolchain vet either.

`integration` starts healthy Compose services, runs uncached full race tests,
prints failure logs and removes containers and volumes on exit, including handled
interrupt/termination signals. Without `COMPOSE_PROJECT_NAME`, it creates a unique
`arkoren-integration-<random>` project so teardown cannot remove a pre-existing
default vendor project. An explicit project name is honored, including in CI;
integration removes that project's containers and volumes, so use only a disposable
project. Fixed host ports still require other services to release those ports.

Manual `services` and `cleanup` share the intentional persistent default project
`arkoren-manual-<module-with-slashes-replaced-by-hyphens>` (for example,
`arkoren-manual-driver-redis`). Both honor `COMPOSE_PROJECT_NAME`; pass the same
name to both commands. Manual cleanup does not target unique integration projects.

After guide changes run `generate` and `docs`. Generation requires installed
website dependencies; docs also requires Playwright Chromium. The website build
checks guide-index freshness without repairing it and validates metadata.
Rendered tests check links and navigation. Offline source-link containment and
custom Markdown/editorial policy checks are retired; review source conventions
and relative links explicitly. A rendered build is not proof of API correctness
or editorial quality.

`.github/workflows/ci.yml` uses the strict `scripts/ci-modules.sh` inventory.
Validate from a clean committed checkout: ignored local modules also count when
running discovery locally. The separate website workflow owns rendered docs;
it is not duplicated in the Go workflow.

After workflow edits run `workflow-check` (discovery/Make fixtures and actionlint), the affected shared
recipes, and inspect real GitHub CI results. There is no local workflow emulator.
Full CI checks every canonical module on isolated runners (six check jobs and
three integration jobs at a time, independently), plus workflow tooling checks
and rendered docs. `scripts/ci-modules.sh` owns the bounded inventory; module
changes must preserve its canonical paths and pass its fixtures. Compose modules
run lint in check and full race suites in integration.
Require both `CI gate` (all Go/tooling jobs) and the separate `website` check.
PRs and main pushes select owning driver/ark/CLI modules; core, foundation, manifest,
suite-marker, shared configuration and unknown-path changes select the full suite.
The shared `scripts/ci-select.sh` selector validates the complete inventory before
selection. PRs compare the tested merge tree with its exact base parent. Main pushes
compare with the newest main commit on which the same workflow last succeeded
(`scripts/ci-last-green.sh`), so work from failed main runs is retried and every
green main SHA covers all changes since the previous green one; release evidence
relies on this. A missing, non-ancestor or unprovable base, missing or mismatched
history, manual dispatch and every other event select full work. Driver/ark/consumer
CLI changes also select the website, which reads package metadata and embedded
consumer guides. Website-only changes select no Go modules. Tooling runs on full
selections and `cmd/arkoren-ci` changes (workflow, script and Makefile changes are
already full). The gate rejects failures, cancellations, missing jobs, invalid plans
and skips unless the corresponding selection is empty. The required `website` job
always reports; an unselected change skips only its expensive validation steps.
The tooling job also runs `make maintenance-check` (real Git/cliff/SSH and
GitHub boundary fixtures). The native git-cliff version is owned by
`cmd/arkoren-ci/internal/release/tool.json`; `release tool` emits that pin as JSON.
CI installs it with SHA-pinned install-action, checksums enabled and fallback off.
Locally install that exact version (for example `cargo install --locked git-cliff
--version VERSION`) and optionally set `GIT_CLIFF` to its binary. Ordinary module
checks do not require git-cliff; `maintenance-check` explicitly runs real-tool
fixtures and fails if it is missing or wrong. No Python runtime is required.
The separate Monday/Thursday 03:17 UTC audit runs all-module toolchain vet and
govulncheck and the CLI generated-project end-to-end test.
Manual audit dispatch checks the selected ref; scheduled audits use the default
branch. Audit summaries record the resolved SHA, tools, and all failing modules.
Vulnerability scans are audit-only, not a dependency-PR merge gate.
Dependabot groups weekly minor/patch version updates for GitHub Actions and
website npm. Go modules get security updates only: version updates stay off
because a library's go.mod raises consumers' minimum versions. Website
`overrides` pin satori's exact `fflate` to a patched version; remove it when
satori ships the fix. `dependabot-auto-merge.yml` requests native squash
auto-merge for every non-major Dependabot PR through the required checks; it
uses `pull_request_target` and must never check out PR code. Majors stay manual.
Its `GITHUB_TOKEN` merges do not trigger main-push CI, so a merged Go security
fix enters release planning with the next maintainer-triggered main CI run.

Answer plans, proposals, comparisons and findings in the conversation. Write
them to a file only when requested, under `.claude/tmp/` (temporary, gitignored,
not a source of truth). Durable instructions belong in a skill. Preserve existing
temporary user work.

Never run `go work sync` or a blanket `go mod tidy`: they rewrite unrelated
modules and bump dependencies.
