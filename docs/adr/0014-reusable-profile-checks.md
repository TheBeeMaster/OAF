# ADR 0014: The reusable workflow runs every resolved profile check

- **Status:** Accepted
- **Date:** 2026-11-30
- **Decided by:** the maintainer, in session (#55)

## Context

A trial `af init` on a minimal Go repository resolved eight required checks. The reusable
workflow `oaf-checks.yml` published only two of them, `configuration` and `secrets`. Each adopter
had to hand-write the other six jobs, with names matching the check IDs, before
`oaf/merge-eligible` could ever pass. This was the largest obstacle to onboarding.

## Decision

`oaf-checks.yml` runs every required check that `af policy requirements` resolves for the pull
request:

- A `plan` job validates the inputs, builds `af` at `framework-ref`, validates the configuration
  and emits the resolved check IDs.
- A `check` matrix job runs one leg per check ID. Each leg runs that check's `run` command through
  `.github/scripts/oaf-run-check.sh`, taken from the framework at `framework-ref`. The leg
  publishes `<caller> / <check id>`.
- `secrets` stays a dedicated job, because it loads its scanner configuration from the base
  commit. It cannot be excluded.
- The framework installs its own pinned scanners, checksum-verified through the Go module proxy:
  gosec, govulncheck, osv-scanner and gitleaks. Go comes from the project's `go.mod`.
- `exclude-checks` lists check IDs that the adopter runs in its own jobs. An excluded check is
  never published by this workflow, so the gate blocks until the adopter's job passes. Naming an
  ID that does not resolve is an error, which catches typos.
- `working-directory` and `check-group` support subprojects. With `check-group`, every job
  publishes as `<group> (<check id>)`, a variant of the group check only. This repository uses
  that to run `examples/go-service` through the same workflow adopters call.

## Consequences

- A Go adopter needs no hand-written CI jobs.
- Other ecosystems are not set up yet. Their checks still run and fail loudly if the runner image
  lacks the tool; the adopter excludes them and writes their own job. Toolchain setup for them is
  follow-up work.
- If an adopter keeps its own job for a check without excluding it, both results must pass. The
  gate requires every result for a check ID on the head commit to pass, so a passing duplicate
  cannot mask a failing one (decision fixture `check-reusable-leg-cannot-mask-own-job`).
- The command comes from the pull request's own configuration. That gives it no more trust than
  any other PR code: it runs in unprivileged `pull_request` CI, and the set of required check IDs
  comes from trusted default-branch policy. A PR that removes a check is blocked by the gate as
  `missing`. A PR that changes a command must edit `.agent-framework/**` or a profile, which is
  classified critical and needs maintainer approval.
- Each leg builds `af`, which adds about a minute per check. Sharing one binary through an
  artifact would need another pinned action and is not worth it yet.
- Adopters already pinned to an earlier framework commit are unaffected. When they bump the pin,
  checks they run in their own jobs are also run by the workflow unless they add them to
  `exclude-checks`.
