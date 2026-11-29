#!/usr/bin/env bash
# Runs one required check, exactly as `af policy requirements` resolves it
# from the project's profiles (issue #55). Used by the reusable workflow
# oaf-checks.yml, one matrix leg per check.
#
# Usage: oaf-run-check.sh <af binary> <project directory> <check id>
#
# Runs in unprivileged pull_request CI only. The command comes from the pull
# request's own configuration, so it gets the same trust as any other PR code.
# Fails closed: an unknown check or a check without a command fails.
set -euo pipefail

af="$1"
dir="$2"
id="$3"

check="$("$af" policy requirements --dir "$dir" --json |
  jq -c --arg id "$id" '[.requiredChecks[] | select(.id == $id)] | first // empty')"
if [[ -z "$check" ]]; then
  echo "::error::$dir does not resolve a required check named $id"
  exit 1
fi
run="$(jq -r '.run // ""' <<<"$check")"
if [[ -z "$run" ]]; then
  echo "::error::$id has no command; run it in your own job and pass it in exclude-checks"
  exit 1
fi

cd "$dir"
echo "$id: $run"
if ! bash -euo pipefail -c "$run"; then
  echo "::error::$id failed: $run"
  exit 1
fi
echo "pass $id"
