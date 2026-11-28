# 04. Work coordination

## 4.1 Canonical sources (normative)

GitHub issues are the canonical implementation backlog. Pull requests are the canonical source of
review and remediation work. Failed checks on the default branch are top-priority work.
Security alerts MUST stay access-controlled and MUST NOT be copied automatically into public
issues.

## 4.2 Work item contract (normative)

A work item MUST NOT be marked ready until it states the problem, expected outcome, acceptance
criteria, scope, priority, dependencies and applicable restrictions. Bugs SHOULD include
reproduction steps and expected and observed behaviour. Issue forms in
`templates/github/ISSUE_TEMPLATE/` capture these fields.

## 4.3 Managed labels (normative)

Labels use the form `namespace:value`. Implementations MUST recognise:

| Namespace | Values |
|---|---|
| `type` | `bug`, `feature`, `security`, `debt`, `docs`, `investigation` |
| `status` | `proposed`, `ready`, `claimed`, `in-progress`, `blocked`, `review`, `completed` |
| `priority` | `p0` (highest) to `p3` |
| `agent` | `allowed`, `restricted`, `denied` |
| `risk` | `low`, `medium`, `high`, `critical` (a projection; trusted classification governs) |
| `size` | `xs`, `s`, `m`, `l` |
| `review` | `needed`, `security`, `architecture` |

Labels are projections of state set by maintainers or trusted automation. They MUST NOT be used as
authorisation. Only maintainers or trusted automation SHOULD apply `status:ready` and `priority:*`.

## 4.4 Discovery, eligibility and ranking (normative)

Given a requesting identity *me*, an implementation MUST exclude:

- issues not labelled `status:ready`;
- issues with one or more open blocking issues (GitHub issue dependencies);
- issues assigned to anyone other than *me*;
- for agent requesters, issues labelled `agent:denied`, and issues labelled `agent:restricted`
  unless a maintainer explicitly authorised the requester;
- draft pull requests;
- pull requests whose commits *me* authored, for review work;
- pull requests *me* has already reviewed at the current head.

It MUST then rank the remaining items by tier:

| Tier | Work |
|---|---|
| 0 | Failing checks on the default branch, then `type:security` with `p0`/`p1` |
| 1 | *me*'s own open PRs with failing checks or requested changes |
| 2 | Other contributors' PRs awaiting review |
| 3 | `type:bug` (and lower-priority `type:security`) |
| 4 | `type:feature` |
| 5 | Everything else (debt, docs, investigation, unlabelled type) |

Within a tier, items are ordered by priority (`p0` first, unlabelled last), then creation time
(oldest first), then number. Agents MUST NOT self-authorise `status:proposed` work.

## 4.5 Lifecycle (normative)

```text
proposed ─triage─► ready ─/claim─► claimed ─PR opened─► review ─verified merge─► completed
                     ▲  ◄─/release, expiry─┘                │
                     └──────── blocked ◄─/blocked───────────┘ (changes requested returns to claimed)
```

`in-progress` MAY be used by projects but is not required by the reference implementation.

When an issue is closed, trusted automation MUST clear its active status labels (`proposed`,
`ready`, `claimed`, `in-progress`, `blocked`, `review`) and release any active lease. An issue
closed as completed is then labelled `status:completed`; any other close reason leaves it without
a status label. The assignee is kept as the record of who did the work. The reference
implementation applies this on the `issues: closed` event and in the hourly reconciliation.

## 4.6 Claims and leases (normative)

A lease records the issue, owner (authenticated GitHub login), lease ID (`<issue>-<generation>`),
generation, start time, expiry time and state (`active`, `released` or `expired`).

1. Claim state MUST be recoverable from GitHub alone. The reference protocol records each lease
   as a marker `<!-- oaf-lease {json} -->` in an acknowledgement comment, and the owner as the
   issue assignee.
2. Only markers written by the configured trusted automation identity MUST be honoured. Markers
   written by anyone else are forgeable and MUST be ignored.
3. A claim MUST be rejected in each of these cases: the issue is closed or not ready; another
   active lease exists; the issue is assigned to someone else; the requester exceeds
   `maxTasksPerAgent`; or an agent restriction applies.
4. A repeated claim by the current owner MUST be idempotent: it returns the same lease.
5. A heartbeat or release that names a lease ID other than the current one MUST be rejected.
   This prevents a stale session from modifying its successor's claim.
6. Only the owner or a maintainer MAY release a claim or mark it blocked.
7. An expired lease MUST NOT close any pull request. If a linked open PR exists, the issue moves to
   `status:review` and stays assigned. Otherwise it returns to `status:ready` and is unassigned.
8. Claims MUST NOT confer repository permissions.

**Concurrency (normative):** the claim handler MUST process the commands for one issue serially.
Because the reference serialisation (an Actions concurrency group) can **drop** queued runs,
claimants MUST treat a claim as accepted only after observing the acknowledgement, and MUST retry
if none arrives. Implementations MUST NOT advertise transactional or atomic leases unless they
use a coordinator with tested atomic compare-and-set semantics
([ADR 0005](../docs/adr/0005-claims-on-github.md)).

## 4.7 Command protocol (normative)

Commands are the first non-empty line of an issue or PR comment and match exactly:
`/claim`, `/release [lease-id]`, `/heartbeat [lease-id]`, `/blocked [reason]`, `/recheck` or
`/help`.

1. Commands MUST be parsed as data. Arguments MUST NOT be interpreted by a shell or template
   engine.
2. The actor is the authenticated comment author. Permissions MUST be checked against GitHub,
   not against comment content.
3. Only newly created comments are processed. Edits MUST NOT re-trigger commands.
4. Every processed command SHOULD receive an acknowledgement stating the command, actor,
   disposition (`accepted` or `rejected`), reason and resulting lease.
5. `/recheck` re-runs the trusted merge-eligibility evaluation for a pull request.
