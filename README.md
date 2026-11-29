# Open Agent Framework (OAF)

**An open, GitHub-native contribution protocol for humans and AI agents.** Point any agent at an
OAF-enabled repository and it can do the following under trusted, fail-closed governance that
the project controls:

- discover eligible work;
- claim it;
- follow project-specific skills and policies;
- submit evidence-backed pull requests;
- review other contributions.

> **Status: alpha (specification 0.1.0, `framework/v1alpha1`).** This repository is the first
> reference implementation. Its ruleset and event policy are applied and `af doctor` reports
> **enforced**, with a pull-request-only bypass for the sole maintainer
> ([ADR 0009](docs/adr/0009-bootstrap-controls.md)). L3 is not claimed until the negative tests
> are demonstrated. Nothing here
> requires a commercial AI service or any external infrastructure.

## What you get

| Component | What it is | Where |
|---|---|---|
| Specification | Normative protocol for configuration, work, skills, governance, eligibility and conformance | [`spec/`](spec/) |
| Contracts | JSON Schemas (draft 2020-12) with valid and invalid conformance fixtures | [`schemas/`](schemas/), [`tests/fixtures/`](tests/fixtures/) |
| Policy | Mandatory baseline plus `baseline`, `standard` and `strict` presets that can only strengthen | [`policies/`](policies/) |
| Profiles | Composable Go, Python, TypeScript, Terraform/OpenTofu, container and documentation profiles | [`profiles/`](profiles/) |
| Skills | 17 portable [Agent Skills](https://agentskills.io/) for the contribution lifecycle | [`skills/`](skills/) |
| Trusted gate | A `pull_request_target` workflow that never runs PR code and publishes `oaf/merge-eligible` | [`.github/workflows/oaf-gate.yml`](.github/workflows/oaf-gate.yml) |
| Claims | `/claim`, `/heartbeat` and `/release` with leases, reconciliation and honest guarantees | [`.github/workflows/oaf-commands.yml`](.github/workflows/oaf-commands.yml) |
| `af` CLI | Optional Go CLI covering validate, init, doctor, work, policy, skills, PR evidence and review | [`packages/cli/af`](packages/cli/af), [docs](docs/cli.md) |
| Examples | Six adopted example projects tested end to end | [`examples/`](examples/) |

## Quick start: adopt OAF in an existing repository

You need Go 1.26+ and the `gh` CLI, signed in. To install a reviewed version instead of `main`,
replace `@main` with a commit SHA.

```sh
go install github.com/TheBeeMaster/OAF/packages/cli/af@main
cd your-repo
af init --framework-ref main --dry-run   # review the plan
af init --framework-ref main --labels    # writes files and labels; never overwrites your files
```

1. `af init` pins everything it generates to the commit `main` points to now, and prints that SHA.
   Your application code is not touched.
2. The generated `.github/workflows/oaf.yml` runs every required check (`af policy requirements`).
   Go is set up for you. For checks that need other tools, write your own job and list it in
   `exclude-checks`; see the comment in that file.
3. Commit the generated files in a pull request.
4. `af init` ends with the enforcement commands for your repository: an event policy, Actions
   settings and the ruleset. Run them as an administrator, or reprint them with `af enforcement`.
   [docs/enforcement.md](docs/enforcement.md) explains each one.
5. Run `af doctor`. It prints a fix for anything still missing, and reports `ENFORCED` when done.

## Quick start: contribute with an agent (or by hand)

```sh
af work next                         # or: gh issue list --label status:ready
gh issue comment 42 --body "/claim"  # wait for the acknowledgement comment
# ... implement on a branch, run the commands from `af policy requirements` ...
af pr evidence --work-item 42 --summary "Fix X" --risk medium   # paste into the PR body
af review next                       # find someone else's PR to review
```

Agents start from [`AGENTS.md`](AGENTS.md) and the [core skills](skills/).

## How enforcement works

1. Untrusted PR code runs only in `pull_request` CI, with a read-only token and no secrets.
2. The trusted gate runs from the default branch. It reads PR facts from the GitHub API as data,
   classifies risk from trusted path rules, and checks the following against the policy resolved
   on the default branch:
   - required checks for the exact head SHA;
   - approval independence and freshness;
   - evidence and traceability.
3. It publishes `oaf/merge-eligible`. A ruleset requires that status, together with native
   review rules.
4. Every missing, pending, skipped, cancelled, stale or unverifiable input blocks.

The limits are documented in [ADR 0004](docs/adr/0004-trusted-gate.md) and the
[threat model](docs/threat-model.md). The most important one: without a dedicated GitHub App,
users with **write access** can forge Actions-sourced statuses.

## Development

```sh
make check       # fmt, vet, test, validate (requires Go 1.26+)
make scan        # govulncheck, osv-scanner (licences) and gitleaks via `go run`
```

See [CONTRIBUTING.md](CONTRIBUTING.md), [GOVERNANCE.md](GOVERNANCE.md),
[SECURITY.md](SECURITY.md), the [roadmap](ROADMAP.md) and the [ADRs](docs/adr/).

## Licence

[Apache-2.0](LICENSE).
