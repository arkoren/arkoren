#!/usr/bin/env bash
# Test scripts/act.sh with stub act and docker tools and a real Git fixture.
set -euo pipefail

usage() {
  cat <<'HELP'
Usage: bash scripts/act_test.sh [--help]

Run from any directory. Requires Bash, Git, and standard Unix utilities.
act and docker are stubbed; no container, network or GitHub login is used.
All temporary files are removed on exit.
HELP
}

if [[ $# -eq 1 && ( "$1" == --help || "$1" == -h ) ]]; then
  usage
  exit 0
fi
[[ $# -eq 0 ]] || { printf 'Unexpected arguments; use --help for usage\n' >&2; exit 2; }
command -v git >/dev/null 2>&1 || { printf 'Tests require Git\n' >&2; exit 1; }

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
script="$script_dir/act.sh"
scratch=$(mktemp -d "${TMPDIR:-/tmp}/arkoren-act-test.XXXXXX")
trap 'rm -rf -- "$scratch"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
case_name='fixture setup'

fail() {
  printf 'FAIL: %s: %s\n' "$case_name" "$*" >&2
  [[ ! -f "$scratch/error" ]] || cat "$scratch/error" >&2
  [[ ! -f "$scratch/act.log" ]] || { printf '\nact calls:\n' >&2; cat "$scratch/act.log" >&2; }
  exit 1
}

# The stub act records its arguments, working directory and PATH-visible gh
# result, and exits with the status the case asks for.
mkdir -p "$scratch/bin" "$scratch/tmp"
cat > "$scratch/bin/act" <<'SH'
#!/bin/sh
printf 'act cwd=%s gh=%s args=%s\n' "$(pwd)" "$(gh auth token >/dev/null 2>&1 && echo leaked || echo hidden)" "$*" >> "$ACT_LOG"
test -f .github/workflows/ci.yml || exit 7
[ -z "${ACT_SLEEP:-}" ] || sleep "$ACT_SLEEP"
exit "${STUB_ACT_STATUS:-0}"
SH
cat > "$scratch/bin/docker" <<'SH'
#!/bin/sh
printf 'docker %s\n' "$*" >> "$ACT_LOG"
exit 0
SH
cat > "$scratch/bin/gh" <<'SH'
#!/bin/sh
echo real-token
SH
chmod +x "$scratch/bin/act" "$scratch/bin/docker" "$scratch/bin/gh"
export ACT="$scratch/bin/act" ACT_LOG="$scratch/act.log" PATH="$scratch/bin:$PATH" TMPDIR="$scratch/tmp"
export ACT_LOCK_POLL=1 ACT_LOCK_TIMEOUT=2

# Build a repository with a worktree: the worktree's .git is a file.
main="$scratch/main"
git init -q -b main "$main"
mkdir -p "$main/.github/workflows" "$main/core" "$main/driver/redis"
: > "$main/.github/workflows/ci.yml"
printf 'module arkoren.dev/core\n' > "$main/core/go.mod"
printf 'module arkoren.dev/driver/redis\n' > "$main/driver/redis/go.mod"
: > "$main/driver/redis/compose.yaml"
git -C "$main" add .
git -C "$main" -c user.name=Fixture -c user.email=fixture@example.invalid -c commit.gpgsign=false commit -q -m fixture
git -C "$main" worktree add -q "$scratch/tree" -b task
tree="$scratch/tree"
lock_dir="$scratch/lock"
export ACT_LOCK_DIR="$lock_dir"

# Run act.sh from the worktree, capturing output and the status.
run_act() {
  : > "$ACT_LOG"
  status=0
  (cd "$tree" && bash "$script" "$@") > "$scratch/output" 2> "$scratch/error" || status=$?
}

case_name='check job only for a module without Compose'
printf '  %s\n' "$case_name"
run_act core
[[ $status -eq 0 ]] || fail "status $status"
grep -q -- '-j check' "$ACT_LOG" || fail 'check job not selected'
grep -q -- '--matrix module:core' "$ACT_LOG" || fail 'matrix not restricted'
grep -q -- 'integration' "$ACT_LOG" && fail 'integration ran without compose.yaml'
grep -q 'gh=hidden' "$ACT_LOG" || fail 'gh login visible to act'
grep -q -- '-s GITHUB_TOKEN= ' "$ACT_LOG" || grep -q -- '-s GITHUB_TOKEN=$' "$ACT_LOG" || fail 'token not empty'

case_name='runs inside a clone of the committed tree, not the worktree'
printf '  %s\n' "$case_name"
grep -q "cwd=$tree" "$ACT_LOG" && fail 'ran in the worktree'
grep -q "/tmp/arkoren-act\\..*/repo gh=" "$ACT_LOG" || fail 'did not run in the temporary clone'

case_name='temporary directory and lock are removed'
printf '  %s\n' "$case_name"
[[ -z "$(ls "$scratch/tmp")" ]] || fail "left $(ls "$scratch/tmp")"
[[ ! -e "$lock_dir" ]] || fail 'lock left behind'

case_name='compose module runs check then integration under the lock'
printf '  %s\n' "$case_name"
run_act driver/redis
[[ $status -eq 0 ]] || fail "status $status"
[[ $(grep -c '^act ' "$ACT_LOG") -eq 2 ]] || fail 'expected two act runs'
[[ $(grep '^act ' "$ACT_LOG" | sed -n 1p) == *'-j check'* ]] || fail 'check not first'
[[ $(grep '^act ' "$ACT_LOG" | sed -n 2p) == *'-j integration'* ]] || fail 'integration not second'
grep -q 'com.docker.compose.project=ci-1-1-driver-redis' "$ACT_LOG" || fail 'own compose project not cleaned'
[[ ! -e "$lock_dir" ]] || fail 'lock left behind'

case_name='workflows runs the tooling job'
printf '  %s\n' "$case_name"
run_act workflows
[[ $status -eq 0 ]] || fail "status $status"
grep -q -- '-j tooling' "$ACT_LOG" || fail 'tooling job not selected'

case_name='act failure becomes the exit status and still cleans up'
printf '  %s\n' "$case_name"
STUB_ACT_STATUS=3 run_act driver/redis
[[ $status -eq 3 ]] || fail "status $status"
[[ $(grep -c '^act ' "$ACT_LOG") -eq 1 ]] || fail 'ran integration after check failed'
[[ ! -e "$lock_dir" && -z "$(ls "$scratch/tmp")" ]] || fail 'left lock or temporary files'

case_name='dirty tree is refused'
printf '  %s\n' "$case_name"
printf 'x\n' > "$tree/untracked"
run_act core
[[ $status -eq 1 ]] || fail "status $status"
grep -q 'dirty' "$scratch/error" || fail 'missing dirty diagnostic'
[[ ! -s "$ACT_LOG" ]] || fail 'act ran on a dirty tree'
rm -f -- "$tree/untracked"

case_name='invalid module is a usage error'
printf '  %s\n' "$case_name"
run_act ../etc
[[ $status -eq 2 ]] || fail "status $status"

case_name='live lock holder blocks until the timeout'
printf '  %s\n' "$case_name"
mkdir "$lock_dir"
sleep 30 &
holder=$!
printf '%s\n' "$holder" > "$lock_dir/pid"
run_act driver/redis
kill "$holder" 2>/dev/null || true
wait "$holder" 2>/dev/null || true
[[ $status -eq 1 ]] || fail "status $status"
grep -q 'Timed out' "$scratch/error" || fail 'missing timeout diagnostic'
[[ -d "$lock_dir" ]] || fail 'another run lock was removed'
grep -q -- '-j integration' "$ACT_LOG" && fail 'integration ran without the lock'

case_name='stale lock of a dead process is reclaimed'
printf '  %s\n' "$case_name"
# $holder was just reaped, so its pid is dead and recorded in the lock.
run_act driver/redis
[[ $status -eq 0 ]] || fail "status $status"
grep -q 'Reclaiming stale' "$scratch/error" || fail 'stale lock not reclaimed'
[[ ! -e "$lock_dir" ]] || fail 'lock left behind'

printf 'act fixtures passed\n'
