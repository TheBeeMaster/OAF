# Contributing

OAF is developed with its own protocol. Humans and agents follow the same steps. Agents should
also read [AGENTS.md](AGENTS.md).

## 1. Find work

- Issues labelled `status:ready` that are unassigned are available. Run `af work next`, or
  `gh issue list --label status:ready --search "no:assignee"`.
- New ideas start as issues using the **Work item** form and become `status:proposed`.
  Maintainers triage them. Please do not start large work on unready issues.
- Bugs use the **Bug report** form. **Vulnerabilities go to private advisories** (see
  [SECURITY.md](SECURITY.md)).

## 2. Claim it

Comment `/claim` on the issue and wait for the automation's acknowledgement. Renew long-running
work with `/heartbeat`, and release with `/release`. Claims coordinate work; they grant no
permissions. If the claim automation is not yet active, ask a maintainer to assign you.

> **Windows / Git Bash:** MSYS path conversion rewrites a bare `/claim` argument into a Windows
> path (for example `gh issue comment 7 --body "/claim"` posts `C:/Program Files/Git/claim`), so
> the command never runs. Use `af work claim 7`, or the GitHub web UI, or prefix the command with
> `MSYS_NO_PATHCONV=1`.

## 3. Implement

- Branch from `main` in a fork (external contributors) or a branch.
- Keep changes small and focused, with one work item per PR.
- Run the local checks:

  ```sh
  make check   # gofmt, go vet, go test, af validate
  make scan    # govulncheck, osv-scanner, gitleaks
  ```

- Add tests, including negative and bypass tests for anything security-relevant.
- Update `CHANGELOG.md` for user-visible changes, the specification for normative changes, and an
  ADR for significant decisions.

## 4. Open a pull request

- Fill in the PR template and link the issue (`Closes #N`).
- Optionally include an `oaf-evidence` block (`af pr evidence ...`), and keep `headSha` current.
- Report real results only. "Not run" is an acceptable answer; a fabricated "passed" is not.

## 5. Review

- Reviews need an independent identity. Never approve your own work or a PR containing your
  commits.
- Follow [`skills/engineering/review-pr`](skills/engineering/review-pr/SKILL.md). Report findings
  with severity, location, impact and remediation.
- High-risk and critical paths need maintainer review. In this repository that covers
  `packages/**`, `schemas/**`, `policies/**`, `profiles/**`, `templates/**`, workflows and
  `.agent-framework/**`. Check with `af policy classify --pr N`.

## Conduct

Participation is governed by the [Code of Conduct](CODE_OF_CONDUCT.md).
