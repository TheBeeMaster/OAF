# ADR 0011: Audit workflows with zizmor

- **Status:** Accepted
- **Date:** 2026-11-29

## Context

The privileged workflows (`oaf-gate.yml`, `oaf-commands.yml`) are the framework's most sensitive
code. actionlint checks syntax and shell scripts, but it is not a security audit. The workflows
were not audited for template injection, excessive permissions, credential persistence or
dangerous triggers (#34, part of #8).

## Decision

- Run [zizmor](https://github.com/zizmorcore/zizmor) (MIT licence, verified with `gh api`) as the
  `zizmor` job in `ci.yml`, and make it a required check.
- Pin it to v1.33.1. Install it from the GitHub release tarball and verify it against the SHA-256
  digest that the GitHub release API reports. zizmor is not a Go tool, so the Go checksum database
  does not apply.
- Audit `.github/workflows` only. `templates/**/*.tmpl` are not valid YAML until rendered.
- Run with `--no-config`, so a pull request cannot add a zizmor configuration that disables audits.
  Suppressions are allowed only as inline `# zizmor: ignore[...]` comments in workflow files,
  which are protected, critical-risk paths, and each one carries a written justification.
- Use the default persona. Online audits use the job's read-only token.

**Initial findings**

| Finding | Location | Resolution |
|---|---|---|
| `dangerous-triggers` (`pull_request_target`) | `oaf-gate.yml` | By design (ADR 0004). Ignored inline with justification |
| `dangerous-triggers` (`issue_comment`) | `oaf-commands.yml` | By design (ADR 0005). Ignored inline with justification |
| `self-repository` (low) | `ci.yml` | Kept `./` until actionlint supports `$/`. Ignored inline |

The same justified ignores are in the workflow templates, so adopters who run zizmor get the
same results.

## Consequences

- New or changed workflows must pass zizmor, or carry a justified inline ignore that a maintainer
  approves.
- Upgrading zizmor means updating both the version and the digest. New audits in later versions
  may produce new findings.

**Limits**

- The digest guards against a corrupted or swapped download. It does not protect against a
  compromised upstream release at the pinned version (threat model T12).
- The job runs from the pull request's `ci.yml`, like every other CI check. Changes to it are
  critical risk and need maintainer approval.
- The default persona hides low-confidence findings. Run `zizmor --persona auditor` for a deeper
  review.
