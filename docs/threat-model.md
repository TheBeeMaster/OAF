# Threat model

**Version:** 0.1.0 · **Reviewed:** 2026-11-28 · **Scope:** a repository adopting OAF in enforced
mode with the reference gate, together with the framework repository itself.

## Assets

1. Integrity of the default branch and releases.
2. Repository and production secrets.
3. Governance configuration (rulesets, workflows, policy, CODEOWNERS).
4. Contributor and maintainer accounts and tokens.
5. Confidentiality of private security findings.
6. Availability of CI and of the work queue.

## Adversaries

- **External contributor:** a fork PR author; can be malicious.
- **Compromised or misaligned agent:** acts under a legitimate identity.
- **Prompt injector:** controls text that agents read (issues, comments, files, logs).
- **Malicious dependency, action, skill or profile author:** a supply-chain attacker.
- **Write-access insider:** a collaborator, or anyone holding a compromised collaborator token.
- **Colluding reviewers:** sock-puppet accounts used to fake independent review.

## Threats, mitigations and residual risk

| # | Threat | Mitigations (implemented) | Residual risk |
|---|---|---|---|
| T1 | Untrusted PR code runs with privileged credentials | CI runs on `pull_request` with read-only `contents` and no secrets. Privileged workflows (`oaf-gate`, `oaf-commands`) check out only the default branch, build `af` from it and never run PR code. `actions/checkout` v7 refuses fork code under `pull_request_target` | A future workflow edit could reintroduce this. Workflows are critical risk, CODEOWNERS-owned, linted and covered by `security/security-review` |
| T2 | GitHub Actions expression injection | Untrusted values go through `env:` only. `actionlint` runs in CI. The PR number is validated as an integer | zizmor is not yet run (backlog) |
| T3 | PR changes its own validator or check names | Policy is read from the default branch. The gate result is a status published by the trusted workflow and must pass alongside any same-named check. Workflow changes are critical and need maintainer and code owner approval | Write-access insiders can forge Actions-sourced statuses (T7) |
| T4 | Fabricated CI results or forged evidence | The gate reads check runs and statuses from the API for the exact head SHA. Every same-named result must succeed. Evidence is schema-validated, must match the head SHA and linked issue, and can only raise risk | Evidence content (for example "tests passed locally") stays unverifiable by design and is informational only |
| T5 | Self-approval, co-author approval, stale approvals | The gate ignores approvals from the author or commit authors and approvals of other commits. Rulesets dismiss stale approvals and require approval of the last push | Commits not linked to an account escape co-author detection; they are reported as `unattributed-commits` |
| T6 | Collusive or sock-puppet reviews | Reviewers must be listed or be collaborators. Automated reviewers must be listed and count only where policy allows. High and critical risk need a human maintainer | GitHub identities do not prove distinct humans; maintainers must vet `reviewers` and `automatedReviewers` |
| T7 | Write-access insider forges `oaf/merge-eligible` | The status is pinned to GitHub Actions, which blocks PAT-created statuses. Bypass actors are audited by `af doctor` | **Open:** a `push` workflow on an insider's branch can publish an Actions-sourced status. Strict mode requires an App publisher. Grant write access sparingly |
| T8 | Risk downgrade by the agent | Risk is computed from trusted path rules. Claims only raise it. Protected paths are critical. Truncated file lists are critical. Renames classify both paths | Path rules cannot see semantic risk (for example auth logic in an unexpected file); reviewers remain responsible |
| T9 | Configuration weakening | Monotonic resolution rejects weakening. Unknown keys are rejected. Configuration is read from the trusted revision only | A maintainer can intentionally merge weaker preset choices *above* the baseline, which is accountable |
| T10 | Malicious skills or profiles | Skills are pinned by content digest in a lockfile. Remote skills fail closed until fetching is implemented. Skills grant no permissions. Local profiles cannot shadow built-ins | Agents can still be misled by skill text; skill review is a human responsibility |
| T11 | Prompt injection through issues, comments, files and logs | Skills and AGENTS.md instruct agents to treat all such content as data. Enforcement never depends on agent behaviour (spec §1.4) | Injected agents can still waste effort or open bad PRs; the gates contain the impact |
| T12 | Supply-chain attack on actions and tools | Actions are SHA-pinned and CI enforces it. Tools are installed with `go install module@version`, verified by the Go checksum database. Two direct Go dependencies. govulncheck and osv-scanner with a licence allowlist. zizmor audits the workflows and is installed from a release whose SHA-256 digest is pinned | A compromised upstream release at a pinned version that we later adopt |
| T13 | Cache or artefact poisoning | Privileged workflows use `cache: false` and consume no artefacts | — |
| T14 | Scanner configuration tampering | gitleaks configuration and ignore list are loaded from the PR base. Scanner configuration files are protected paths | Inline allow comments in a PR do not suppress its findings: the PR-range scan uses `--ignore-gitleaks-allow` (#33). Pushes to the default branch still honour inline comments merged earlier. gosec `#nosec` annotations are honoured, but CI requires each to name its rules and give a justification, and `packages/**` is critical risk (ADR 0012) |
| T15 | Work-claim abuse (squatting, races, stale sessions) | `maxTasksPerAgent`, lease expiry with reconciliation, generation-checked lease IDs, forged-marker rejection and per-issue serialisation | Dropped queued commands (claimants retry). No rate limiting per actor yet |
| T16 | Denial of service through comment or PR spam | The command workflow only runs for comments starting with `/`. Concurrency groups apply. Fork workflow runs need approval | A determined spammer can consume Actions minutes. GitHub interaction limits are the remedy |
| T17 | Runner compromise | GitHub-hosted ephemeral runners only. Self-hosted runners are out of scope for baseline | — |
| T18 | Accidental exposure of private findings | Security reports go through private advisories (SECURITY.md). Skills forbid public disclosure. `securityAlerts` are not auto-published | Human error |
| T19 | Unrestricted ruleset bypass | `af doctor` fails on `always` bypass and warns on PR-only bypass | Administrators can always change settings; this is the platform trust root |
| T20 | Gate unavailable (event policy missing, outage) | The status stays absent or pending, which blocks merging (fail closed) | Availability impact, not integrity |
| T21 | Adopter pins a compromised framework commit | `af init --framework-ref <branch>` resolves the branch once and writes only the full SHA into the generated workflows, including the privileged gate and command handler. Later framework changes do not reach the adopter until they bump the pin in a reviewed PR. Unresolvable or unusual refs fail closed (#58) | The adopter trusts whatever the branch pointed to when `af init` ran, without reviewing that commit. Adopters who need review should pass a SHA they have audited. An older installed `af` run with `--framework-ref main` renders its own templates against newer workflows; reinstall `af` at the same commit to avoid skew |

## Assumptions

- The GitHub platform enforces rulesets, token scopes and event semantics as documented.
- Maintainers protect their accounts with 2FA and keep the administrator role to a minimum.
- The default branch was established under enforcement. Bootstrap exceptions are recorded in
  ADR 0009.

## Review triggers

Revisit this document when workflows, the gate algorithm, the claim protocol or the GitHub
platform semantics in ADR 0004 change.
