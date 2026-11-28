# ADR 0004: Trusted merge gate as a commit status from `pull_request_target`

- **Status:** Accepted
- **Date:** 2026-11-28

## Context

A required check that runs from the pull request's own workflow files can be modified by that pull
request. We verified the following against GitHub documentation on 2026-11-28:

1. `pull_request` and `pull_request_review` workflows run from the PR merge ref, which the PR
   controls. `pull_request_target`, `issue_comment` and `schedule` run from the default branch.
   Since 2025-12-08, `pull_request_target` always uses the default branch.
2. Only checks from `push`, `pull_request`, `pull_request_review`, `pull_request_target`,
   `deployment` and `deployment_status` workflow jobs can satisfy required checks. `workflow_run`
   cannot. Commit statuses and checks created by Apps are not subject to this restriction.
3. A ruleset can pin a required check to a source integration. If a check run and a commit status
   share a name, both must pass.
4. GitHub recommends against creating check runs with `GITHUB_TOKEN` and suggests commit statuses
   instead.
5. Ruleset "required workflows" exist only at organisation or enterprise level. Merge queues
   require organisation-owned repositories. Neither is available to this personal-account
   repository.
6. From 2026-12-02, `pull_request_target` is blocked by default in public repositories unless an
   Actions event policy allows it, optionally for specific workflow files. `actions/checkout` v7
   refuses to fetch fork PR code under `pull_request_target`.

## Decision

The trusted gate (`.github/workflows/oaf-gate.yml`) works as follows:

- It runs on `pull_request_target`, on `schedule` (every 30 minutes) and on `/recheck`, which is
  delivered through `issue_comment`.
- It checks out only the default branch and builds `af` from it, so it never executes PR code.
- It collects PR facts through the API as data and evaluates them against policy from the default
  branch.
- It publishes the commit status `oaf/merge-eligible` on the PR head: `pending`, then `success` or
  `failure`. An evaluator error leaves `pending` or sets `error`.
- It waits up to 30 minutes for pending required checks. Reviews submitted later are picked up by
  the sweep or by `/recheck`.

The ruleset requires `oaf/merge-eligible` from integration 15368 (GitHub Actions), plus native
pull-request rules: one approval, dismiss stale approvals, last-push approval, code owner review
and conversation resolution.

## Alternatives considered

- **Gate as an ordinary `pull_request` job:** spoofable by editing the workflow.
- **`workflow_run`-triggered gate:** cannot satisfy required checks, and receives no PR
  association for fork PRs.
- **Ruleset required workflows:** organisation or enterprise only.
- **Deployment-environment trick:** unverified semantics. Rejected.
- **Dedicated GitHub App publisher:** strongest, but requires hosting. Deferred to strict mode
  ([09-extensions](../../spec/09-extensions.md)).

## Consequences and residual risks

- **Fork contributors:** their `pull_request` tokens are read-only, so they cannot create
  statuses. A fork PR could add a job *named* `oaf/merge-eligible`, but that requires editing a
  workflow (a protected path needing code owner approval). Workflow runs for external contributors
  also require approval, and the real failing status still blocks because both must pass.
- **Write-access insiders:** a user with write access can push a branch whose `push` workflow
  publishes a forged Actions-sourced `oaf/merge-eligible` status. Pinning the source does not
  prevent this. This is a documented limitation of baseline enforcement; strict mode requires an
  App publisher.
- **Event policy dependency:** the gate depends on an Actions event policy permitting
  `pull_request_target` for `oaf-gate.yml`. If the policy is absent, the status never appears,
  which blocks merging (fail closed but disruptive). `af doctor` cannot read this policy through
  the API, so it reports it as unknown.
- **Stale configuration on re-runs:** a re-run uses the workflow definition of its original run.
  Policy changes take effect on the next event or sweep.
