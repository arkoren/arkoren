#!/usr/bin/env bash
# Print the newest main commit on which WORKFLOW last succeeded, or nothing.
# Any green ancestor is a safe selection base: every later change is in the diff.
# An empty answer makes ci-select.sh validate everything, so lookup errors fail open.
set -uo pipefail

if [[ $# -eq 1 && ( "$1" == --help || "$1" == -h ) ]]; then
  printf '%s\n' 'Usage: bash scripts/ci-last-green.sh WORKFLOW_FILE TESTED_SHA' \
    'Requires gh (GH_TOKEN with actions: read), jq and GITHUB_REPOSITORY.'
  exit 0
fi
[[ $# -eq 2 ]] || { printf 'CI last green: expected WORKFLOW_FILE TESTED_SHA\n' >&2; exit 2; }
workflow=$1
tested=$2
repository=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is required}

runs=$(gh api "repos/$repository/actions/workflows/$workflow/runs?branch=main&status=success&per_page=50" 2>/dev/null) || exit 0
jq -r --arg tested "$tested" '
  [.workflow_runs[]? | select(.head_branch == "main" and .conclusion == "success" and
    (.event == "push" or .event == "workflow_dispatch") and
    (.head_sha | test("^[0-9a-f]{40}$")) and .head_sha != $tested)]
  | first | .head_sha // empty' <<< "$runs" 2>/dev/null || true
