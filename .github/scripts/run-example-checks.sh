#!/usr/bin/env bash
# Runs an example project's required checks, exactly as `af policy
# requirements` resolves them from its profiles (issue #11).
#
# Usage: run-example-checks.sh <af binary> <example directory>
#
# Runs in the unprivileged pull_request CI only. The commands come from the
# pull request's own profiles, so they get the same trust as any other PR code.
set -euo pipefail

af="$1"
dir="$2"

# Checks covered by this repository's own jobs instead of per example:
#   secrets       the repository-level gitleaks scan covers every path,
#                 including examples/ (oaf-checks.yml). gitleaks scans git
#                 history, so it is not meaningful inside a subdirectory.
#   dependencies  the repository-level osv-scanner job scans recursively,
#                 including each example's manifests and lockfiles (ci.yml).
covered=" secrets dependencies "

checks="$("$af" policy requirements --dir "$dir" --json | jq -c '.requiredChecks[]')"
if [[ -z "$checks" ]]; then
  echo "::error::$dir resolves no required checks"
  exit 1
fi

failed=()
ran=0
cd "$dir"
while IFS= read -r c; do
  id="$(jq -r .id <<<"$c")"
  run="$(jq -r '.run // ""' <<<"$c")"
  if [[ "$covered" == *" $id "* ]]; then
    echo "skip $id: covered by the repository-level job"
    continue
  fi
  if [[ -z "$run" ]]; then
    echo "::error::$id has no command, so it cannot run here"
    failed+=("$id")
    continue
  fi
  echo "::group::$id: $run"
  ran=$((ran + 1))
  if bash -euo pipefail -c "$run"; then
    echo "::endgroup::"
    echo "pass $id"
  else
    echo "::endgroup::"
    echo "::error::$id failed: $run"
    failed+=("$id")
  fi
done <<<"$checks"

if ((${#failed[@]})); then
  echo "::error::failed checks in $dir: ${failed[*]}"
  exit 1
fi
if ((ran == 0)); then
  echo "::error::no checks ran in $dir"
  exit 1
fi
echo "$dir: $ran checks passed"
