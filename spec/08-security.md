# 08. Security requirements

## 8.1 Execution boundaries (normative)

1. Untrusted code is any code from a pull request: source, tests, build scripts and workflow
   changes. It MUST run only with read-only tokens, without secrets, and on ephemeral runners.
2. Privileged workflows are those triggered by `pull_request_target`, `workflow_run`,
   `issue_comment` or `schedule`, or that hold write tokens. They MUST NOT check out, build,
   install or execute pull request code. They MUST NOT download and execute PR artefacts.
3. Privileged workflows MUST build or obtain the evaluator from the trusted revision or from an
   immutable framework commit. They MUST disable dependency caches shared with untrusted scopes.
4. Untrusted values (titles, bodies, branch names, comments) MUST NOT be interpolated into
   `run:` scripts. Pass them through environment variables and treat them as data.
5. Every third-party action and reusable workflow MUST be pinned to a full commit SHA. Tools
   installed at run time MUST be version-pinned and integrity-verified (for example
   `go install module@version`, which the Go checksum database verifies).
6. Workflows MUST declare least-privilege `permissions`. The default MUST be `{}` or
   `contents: read`.
7. Scanners MUST NOT load their configuration or ignore lists from the change under test. The
   reference secret scan loads `.gitleaks.toml` and `.gitleaksignore` from the PR base commit.
8. Inline suppressions in the change under test MUST NOT suppress its findings. The reference
   secret scan runs on the PR range with `--ignore-gitleaks-allow`. A finding is accepted only
   through the base-revision ignore list or a trusted exception (§6).

## 8.2 Protected paths (normative)

These paths are trust boundaries:

- workflow files;
- action definitions;
- CODEOWNERS;
- `AGENTS.md` (including nested copies);
- `.agent-framework/`;
- scanner configuration;
- Dependabot configuration;
- release configuration.

Changes to them are classified critical (§6.4). They MUST be owned in CODEOWNERS, and code owner
review MUST be required. CODEOWNERS alone does not enforce anything.

## 8.3 GitHub platform facts and limits (normative where stated)

These facts were verified against GitHub documentation on 2026-11-28 (see
[ADR 0004](../docs/adr/0004-trusted-gate.md)):

- `pull_request` and `pull_request_review` workflows run from the PR merge ref, so the PR
  controls their workflow files. `pull_request_target`, `issue_comment` and `schedule` run from
  the default branch.
- Fork PRs receive read-only tokens and no secrets on `pull_request`.
- Only checks from `push`, `pull_request`, `pull_request_review`, `pull_request_target`,
  `deployment` and `deployment_status` workflows can satisfy required checks. Commit statuses and
  checks published by Apps are not subject to this restriction.
- A required check can be pinned to a source integration. If a check run and a commit status
  share a name, both MUST pass.
- From 2026-12-02, `pull_request_target` is blocked by default in public repositories unless an
  Actions event policy allows it. Repositories using the reference gate MUST configure that
  policy.
- Merge queues and ruleset-required workflows are unavailable to personal-account repositories.

Consequences:

- Pinning the gate to the GitHub Actions integration stops personal access tokens from forging it.
  It does **not** stop a user with write access from publishing an Actions-sourced status from a
  workflow on a branch they push.
- Repositories that must resist write-access insiders MUST publish the gate result with a
  dedicated GitHub App identity (strict mode).
- Implementations MUST disclose this limit and MUST NOT claim stronger guarantees.

## 8.4 Vulnerability handling (normative)

Repositories MUST provide a private reporting channel (GitHub private vulnerability reporting).
Implementations MUST NOT publish sensitive alert details in public issues, comments or evidence.

## 8.5 Threat model (informative)

The maintained threat model, with mitigations and residual risks, is
[docs/threat-model.md](../docs/threat-model.md).
