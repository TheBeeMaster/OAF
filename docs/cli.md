# `af` reference CLI

`af` is optional. Every protocol operation can also be done with git, the GitHub UI or `gh`.

## Install

```sh
go install github.com/TheBeeMaster/OAF/packages/cli/af@<commit>
# or, from a checkout:
go build -o af ./packages/cli/af
```

## Exit codes (stable)

| Code | Meaning |
|---|---|
| 0 | Success: valid, eligible, or work found |
| 1 | Negative result: invalid configuration, not eligible, nothing found, verification failed |
| 2 | Usage error |
| 3 | Environment or runtime error (I/O, network, authentication, not adopted) |

Every command that reports data accepts `--json`. Mutating commands accept `--dry-run`.

## Authentication

GitHub commands use `GITHUB_TOKEN` or `GH_TOKEN`. Outside Actions, they fall back to
`gh auth token`. The command handler and reconciler never fall back to `gh`. Required
permissions:

| Command | Token permissions |
|---|---|
| `work list/next`, `review next`, `policy classify --pr` | issues, pull-requests, checks: read |
| `work claim/release/heartbeat` | issues: write (it posts a comment) |
| `policy evaluate --publish-status` | statuses: write, plus read on the above (trusted workflow only) |
| `claims handle/reconcile` | issues: write, statuses: write (trusted workflow only) |
| `doctor` | administration: read to see bypass actors and Actions event policies |
| `init --labels` | issues: write |

## Commands

| Command | Purpose |
|---|---|
| `af version` | Tool and specification versions |
| `af validate` | Validate configuration (schema, composition, monotonic policy, skills, exceptions) |
| `af init [--profiles] [--maintainers] [--framework-ref SHA\|branch\|tag] [--labels] [--dry-run]` | Idempotent adoption; preserves existing files. A branch or tag is resolved to its current commit SHA, which is what gets pinned. Prints the enforcement steps for the repository |
| `af doctor [--offline]` | Local and platform enforcement checks; reports advisory, partial or enforced, with a fix for each warning and failure |
| `af enforcement [steps \| ruleset \| event-policy]` | Print the enforcement checklist with this repository's commands, or the ruleset and event-policy JSON to pipe into `gh api`. Never applies anything |
| `af profiles list \| show <id> \| validate` | Inspect profiles and the composed result |
| `af policy requirements` | Effective commands, required checks, approvals and protected paths |
| `af policy classify --files a,b \| --pr N` | Trusted risk classification |
| `af policy evaluate --pr N \| --all-open \| --facts file [--wait D] [--publish-status]` | Merge eligibility |
| `af pr evidence --work-item N --summary S --risk R` | Print an evidence block for `HEAD` |
| `af pr validate --pr N` | Local, advisory eligibility evaluation |
| `af work list \| next [--me] [--human] [--include-restricted]` | Ranked eligible work |
| `af work claim \| release \| heartbeat <issue> [lease-id]` | Post a claim-protocol command |
| `af review next` | The next PR to review independently |
| `af skills list [--builtin] \| verify \| lock` | Skill resolution and lockfile verification |
| `af claims handle \| reconcile` | Used by the trusted command workflow |
