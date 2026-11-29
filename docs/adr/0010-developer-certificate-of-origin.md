# ADR 0010: Developer Certificate of Origin for contributions

- **Status:** Accepted
- **Date:** 2026-11-29

## Context

The repository is licensed under Apache-2.0. Section 5 of that licence covers inbound
contributions, but it does not record where a change came from. Much of the code is written by AI
agents, so it matters who certifies the right to submit each change. The maintainer considered
three options (#21): no contributor agreement, the Developer Certificate of Origin (DCO), or a
Contributor Licence Agreement (CLA). A CLA would need an external signing service and would deter
contributors.

## Decision

- Contributions are accepted under the [DCO 1.1](https://developercertificate.org/). Every
  non-merge commit in a pull request carries a `Signed-off-by:` trailer whose email matches the
  commit author's email.
- An agent signs off only for the accountable human it acts for, and only with that human's
  agreement. The agent is named in `Co-authored-by:`. The certification is the human's.
- A `dco` job in `ci.yml` enforces this. It is listed in `requiredChecks`, so the trusted gate
  blocks a pull request when the job fails, is skipped or is missing.
- The job reads commits from the pull request commits API and never checks out or runs pull
  request code. Merge commits are skipped. A commit is exempt when its GitHub author is a `[bot]`
  account and GitHub reports its signature as verified, which covers Dependabot.

## Consequences

- Contributors must use `git commit -s`. Unsigned commits are fixed with
  `git rebase --signoff` and a force-push to the contributor's branch.
- Commits merged before this ADR are not signed off and are not rewritten.

**Limits**

- The check proves only that a trailer is present and that its email matches the author email,
  which the committer controls. It does not prove identity, as with any DCO check.
- The API lists at most 250 commits per pull request. Larger pull requests fail closed.
- The job runs from `ci.yml` on the pull request branch. A pull request could change the job to
  pass, but `.github/workflows/**` is a protected, critical path that needs maintainer approval.
  This is the same as every other CI check.
- Merge commits are skipped, so any conflict resolution in them is not covered by a sign-off.
