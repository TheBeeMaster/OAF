# ADR 0009: Bootstrap controls while the framework cannot yet govern itself

- **Status:** Accepted
- **Date:** 2026-11-28

## Context

The framework must be developed using itself, but at founding:

- the repository has one human maintainer (`TheBeeMaster`), and GitHub never allows a pull
  request author to approve their own pull request;
- the founding implementation was authored by an AI agent operating under the maintainer's
  identity, so no independent identity exists to review it;
- the trusted gate can only run once its workflow exists on the default branch;
- rulesets and the Actions event policy must be configured by an administrator.

## Decision

The following **temporary bootstrap controls** apply. Each is listed together with the framework
feature that replaces it.

| Bootstrap control | Replaced by |
|---|---|
| The founding pull request is reviewed by the maintainer and merged by the maintainer with an explicit, recorded decision. It is not self-approved. | Ruleset with code owner review plus the `oaf/merge-eligible` status (§6.1) |
| The repository is in **advisory** mode until the ruleset and event policy are applied; `af doctor` reports `ADVISORY` | `af doctor` reporting `ENFORCED` and the negative tests in spec §10.3 |
| The maintainer's own PRs need a second identity, either a human co-maintainer or an `automatedReviewers` identity for low risk. Until one exists, the maintainer uses a pull-request-only ruleset bypass, recorded in the PR | A second maintainer. Then remove the bypass actor |
| Agents working on this repository under the maintainer's identity cannot provide independent review | Agents with distinct GitHub identities listed in `automatedReviewers` |

## Consequences

The repository must not claim L3 conformance until the bootstrap controls are retired. The README
and AGENTS.md state the current mode.
