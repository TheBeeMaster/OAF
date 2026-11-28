# ADR 0005: GitHub-native claims: assignment, lease markers, serialised handler

- **Status:** Accepted
- **Date:** 2026-11-28

## Context

Contributors need to avoid duplicate work without any mandatory external service. Labels and
assignments are not atomic locks. Actions concurrency groups serialise runs, but they keep at most
one pending run per group and cancel older pending runs. They are not a durable FIFO queue.

## Decision

- A `/claim` comment is processed by `.github/workflows/oaf-commands.yml` (`issue_comment`,
  default-branch context). It runs in the concurrency group `oaf-commands-<issue>` with
  `cancel-in-progress: false`, so at most one handler runs per issue at a time.
- The handler re-reads the issue, the comments and the lease marker, then decides with
  `claims.Decide`, a pure, tested function. If it accepts the claim, it assigns the claimant,
  sets `status:claimed` and posts an acknowledgement containing a lease marker:
  `<!-- oaf-lease {...} -->`.
- The lease marker records the owner, the ID (`<issue>-<generation>`), the generation and the
  expiry. Only markers written by the trusted automation identity count.
- GitHub silently drops assignees it cannot assign. The handler verifies the resulting assignee
  list and rolls back if the claimant is missing.
- `/heartbeat` renews a lease; `/release` and `/blocked` end one. The commands accept an optional
  lease ID, which must match the current lease.
- An hourly reconciler expires leases. An issue with a linked open PR moves to `status:review`;
  any other issue returns to `status:ready`. Pull requests are never closed automatically.

## Guarantees

**Provided:**

- Two concurrently *processed* claims cannot both be accepted, because processing is serialised
  per issue.
- Retries are idempotent.
- A stale owner cannot act on a successor's lease.
- Forged markers are ignored.

**Not provided:**

- Delivery. A queued `/claim` can be dropped when a third command arrives. Mitigation: claimants
  must observe the acknowledgement and retry, and the skills and AGENTS.md say so.
- Mutual exclusion with manual maintainer assignment that happens during processing.
- Precise expiry. Expiry happens within about one hour, the sweep interval.

## Alternatives considered

- **Labels only:** not atomic and forgeable by triagers. Rejected.
- **`POST /git/refs` create-if-absent as a lock:** plausibly atomic (422 on an existing ref), but
  the behaviour is not documented. It also needs `contents: write` in the handler and pollutes
  refs. Deferred until verified by tests against the live API.
- **External coordinator or GitHub App with a database:** provides real compare-and-set and
  durable queues. This is the optional strong-coordination extension; it must keep GitHub as the
  canonical record.

## Consequences

The protocol is honest about being advisory. It is sufficient for low and moderate contention,
which is the common case of a handful of agents per repository.
