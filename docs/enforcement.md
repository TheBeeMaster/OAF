# Provisioning enforcement

This guide moves a repository from **advisory** to **enforced** mode. Every step changes
repository governance, so a repository administrator must perform it deliberately. `af` never
applies these settings on its own. `af enforcement` (and the end of `af init`) prints these steps
with your repository's name filled in, and `af doctor` prints a fix for each problem it finds.

## 1. Prerequisites

- `af init` has run, and its files are merged to the default branch, including
  `.github/workflows/oaf-gate.yml`. For consumers this means `af init --framework-ref main` (or a
  commit SHA); the generated files are pinned to a full commit SHA either way.
- `.github/CODEOWNERS` lists real maintainers.
- `af validate` passes on the default branch.

## 2. Allow the trusted gate to use `pull_request_target`

From 2026-12-02, public repositories block `pull_request_target` by default. Under
**Settings → Actions → General → Workflow execution protections**, add an event policy that allows
`pull_request_target` for `.github/workflows/oaf-gate.yml` only. The reference gate never
executes pull request code (see ADR 0004). With the API:

```sh
af enforcement event-policy   # review the policy
af enforcement event-policy | gh api --method POST repos/OWNER/REPO/actions/policies --input -
```

`af doctor` reads the policies. It fails if an active policy covering the gate leaves out
`pull_request_target`, or if none allows it after the cutoff. It does not report `ENFORCED` when it
cannot read them.

## 3. Harden Actions settings

- Workflow permissions: **Read repository contents** (the default `GITHUB_TOKEN` is read-only).
- Disable **Allow GitHub Actions to create and approve pull requests**.
- Fork pull request workflows: **Require approval for all external contributors**.

With the API:

```sh
gh api --method PUT repos/OWNER/REPO/actions/permissions/workflow \
  -f default_workflow_permissions=read -F can_approve_pull_request_reviews=false
gh api --method PUT repos/OWNER/REPO/actions/permissions/fork-pr-contributor-approval \
  -f approval_policy=all_external_contributors
```

## 4. Create the default-branch ruleset

Review the ruleset first (`af enforcement ruleset`, the same as `templates/ruleset.json`). Then, as
an administrator:

```sh
af enforcement ruleset | gh api --method POST repos/OWNER/REPO/rulesets --input -
```

The ruleset requires these, with no bypass actors:

- pull requests with one approval;
- stale approvals dismissed;
- approval of the last push;
- code owner review;
- conversation resolution;
- squash merges;
- the `oaf/merge-eligible` status from GitHub Actions (integration 15368);
- protection against deletion and force pushes.

**Solo maintainers:** GitHub never lets you approve your own pull requests. Either add a second
reviewer identity, or add yourself as a bypass actor with `bypass_mode: pull_request` and record
every bypass in the pull request (ADR 0009). `af enforcement ruleset --solo` prints the ruleset with
that bypass for repository admins already added. `af doctor` reports pull-request-only bypass as a
warning and unrestricted bypass as a failure.

## 5. Verify

```sh
af doctor            # expect: Enforcement level: ENFORCED
```

Then demonstrate the negative tests in [spec/10-conformance.md §10.3](../spec/10-conformance.md)
using throwaway pull requests. For example, cancel a required job, push after an approval, or
edit a workflow from a fork. Record the results. Until these tests are done, do not claim L3.

## What `af doctor` cannot see

- Whether reviewers listed as humans are humans.
- Organisation-level rulesets that the token cannot read.
