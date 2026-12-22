#!/usr/bin/env bash
# Run the real CI job of the committed tree of this checkout with nektos act.
#
# Usage: bash scripts/act.sh MODULE
#   MODULE is a canonical module root (core, driver/redis, ...) or "workflows".
#   A module runs the `check` job of .github/workflows/ci.yml, plus its
#   `integration` job when it has a compose.yaml. "workflows" runs the `tooling` job.
#
# The committed tree is cloned into a temporary directory, so uncommitted work is
# never tested: a dirty checkout is refused, and the clone works from a Git
# worktree whose .git is a file. act derives container names from the job alone and
# integration jobs publish fixed host ports, so two runs would remove each other's
# containers: every run takes a lock shared by all worktrees of the repository (a
# directory in the common Git directory). A lock whose owner process is gone is
# reclaimed.
#
# Environment:
#   ACT                   act binary (default: act)
#   ACT_IMAGE             runner image for ubuntu-latest
#                         (default: catthehacker/ubuntu:act-latest)
#   ACT_LOCK_TIMEOUT      seconds to wait for the lock (default 3600)
#   ACT_LOCK_POLL         seconds between lock attempts (default 5)
#   ACT_LOCK_DIR          lock directory (default: <common git dir>/arkoren-act.lock)
#   ACT_KEEP              set to keep the temporary directory for inspection
#
# No secrets are passed to act: GITHUB_TOKEN is empty and a stub `gh` hides the
# user's GitHub login from act's own token lookup. Exit status: act's own status
# for the first failing job, 2 for usage errors, 1 for refused preconditions.
set -euo pipefail

usage() {
  sed -n '2,/^set -euo/p' "${BASH_SOURCE[0]}" | sed '$d' | sed 's/^# \{0,1\}//'
}

if [[ $# -eq 1 && ( "$1" == --help || "$1" == -h ) ]]; then
  usage
  exit 0
fi
[[ $# -eq 1 ]] || { printf 'Usage: bash scripts/act.sh MODULE (see --help)\n' >&2; exit 2; }
module="$1"
act="${ACT:-act}"
image="${ACT_IMAGE:-catthehacker/ubuntu:act-latest}"
lock_timeout="${ACT_LOCK_TIMEOUT:-3600}"
lock_poll="${ACT_LOCK_POLL:-5}"

if [[ "$module" != workflows ]] && ! printf '%s\n' "$module" | grep -Eq '^(core|cmd/arkoren|cmd/arkoren-ci|cmd/arkoren-wiring|(driver|foundation|ark)/[a-z0-9][a-z0-9-]*)$'; then
  printf 'MODULE must be a canonical module root or workflows\n' >&2
  exit 2
fi
command -v "$act" >/dev/null 2>&1 || { printf 'act is not installed (set ACT to its path)\n' >&2; exit 1; }
command -v docker >/dev/null 2>&1 || { printf 'docker is required\n' >&2; exit 1; }

top=$(git rev-parse --show-toplevel)
[[ "$module" == workflows || -f "$top/$module/go.mod" ]] || { printf 'MODULE has no go.mod\n' >&2; exit 2; }
if [[ -n "$(git -C "$top" status --porcelain)" ]]; then
  printf 'The working tree is dirty. act validates the committed tree: commit or clean first.\n' >&2
  exit 1
fi
sha=$(git -C "$top" rev-parse HEAD)

jobs=(check)
if [[ "$module" == workflows ]]; then
  jobs=(tooling)
elif [[ -f "$top/$module/compose.yaml" ]]; then
  jobs=(check integration)
fi

scratch=$(mktemp -d "${TMPDIR:-/tmp}/arkoren-act.XXXXXX")
lock=''
project=''

# Remove only what this run created: its temporary directory, its lock and the
# Compose project of its own integration job.
cleanup() {
  local status=$?
  trap - EXIT INT TERM
  if [[ -n "$project" ]]; then
    docker ps -aq --filter "label=com.docker.compose.project=$project" | xargs docker rm -f >/dev/null 2>&1 || true
    docker volume ls -q --filter "label=com.docker.compose.project=$project" | xargs docker volume rm -f >/dev/null 2>&1 || true
    docker network ls -q --filter "label=com.docker.compose.project=$project" | xargs docker network rm >/dev/null 2>&1 || true
  fi
  if [[ -n "$lock" ]]; then
    rm -f -- "$lock/pid" "$lock/owner" && rmdir -- "$lock" 2>/dev/null || true
  fi
  if [[ -n "${ACT_KEEP:-}" ]]; then
    printf 'Kept %s\n' "$scratch" >&2
  else
    rm -rf -- "$scratch"
  fi
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Take the repository-wide lock, reclaiming one whose owner died.
# A lock directory without a recorded owner can only be left by a crash between
# mkdir and the pid write; it is never reclaimed automatically, so the timeout
# message names it for manual removal.
acquire_lock() {
  local common dir owner waited=0
  common=$(git -C "$top" rev-parse --path-format=absolute --git-common-dir)
  dir="${ACT_LOCK_DIR:-$common/arkoren-act.lock}"
  until mkdir "$dir" 2>/dev/null; do
    owner=$(cat "$dir/pid" 2>/dev/null || true)
    if [[ -n "$owner" ]] && ! kill -0 "$owner" 2>/dev/null; then
      printf 'Reclaiming stale act lock of process %s\n' "$owner" >&2
      rm -f -- "$dir/pid" "$dir/owner"
      rmdir -- "$dir" 2>/dev/null || true
      continue
    fi
    if (( waited >= lock_timeout )); then
      printf 'Timed out waiting for the act lock %s (owner %s); remove it if no act run is active\n' "$dir" "${owner:-unknown}" >&2
      exit 1
    fi
    printf 'act lock held by process %s (%s); waiting\n' "${owner:-?}" "$(cat "$dir/owner" 2>/dev/null || echo unknown)" >&2
    sleep "$lock_poll"
    waited=$((waited + lock_poll))
  done
  printf '%s\n' "$$" > "$dir/pid"
  printf '%s %s\n' "$top" "$module" > "$dir/owner"
  lock="$dir"
}

# Clone the committed tree. Fetching the exact commit works for detached HEADs
# and keeps the clone independent of the worktree's .git file.
repo="$scratch/repo"
git clone --quiet --no-checkout --no-hardlinks "$top" "$repo"
git -C "$repo" fetch --quiet --no-tags "$top" "$sha"
git -C "$repo" checkout --quiet --detach "$sha"

# Hide the user's GitHub login: act asks `gh auth token` when no token is given.
mkdir "$scratch/bin"
printf '#!/bin/sh\nexit 1\n' > "$scratch/bin/gh"
chmod +x "$scratch/bin/gh"
export PATH="$scratch/bin:$PATH"
unset GITHUB_TOKEN GH_TOKEN

# Pull the runner image once, then keep act from checking the registry again.
docker image inspect "$image" >/dev/null 2>&1 || docker pull --quiet "$image" >/dev/null

acquire_lock

# act's own cache server is off: saving the Go cache at the end of a job can hang
# forever or drop its connection. Jobs download modules again instead.
for job in "${jobs[@]}"; do
  args=(workflow_dispatch -W .github/workflows/ci.yml -j "$job" -P "ubuntu-latest=$image" --pull=false --rm --no-cache-server -s GITHUB_TOKEN=)
  case "$job" in
    check) args+=(--matrix "module:$module") ;;
    integration)
      # The workflow names its Compose project ci-RUN_ID-ATTEMPT-MODULE and act
      # always reports run 1 attempt 1, so the name is fixed and, under the
      # lock, only ever used by this script.
      project="ci-1-1-${module//\//-}"
      # Compose runs on the host daemon, which resolves bind mounts such as the
      # OpenTelemetry collector's log directory on the host. Mounting the clone at
      # the same path in the job makes both sides see the same files.
      args+=(--matrix "module:$module" --bind)
      ;;
  esac
  [[ "$(uname -m)" == arm64 || "$(uname -m)" == aarch64 ]] && args+=(--container-architecture linux/arm64)
  printf '== act %s: %s ==\n' "$job" "$module" >&2
  (cd "$repo" && "$act" "${args[@]}")
done
