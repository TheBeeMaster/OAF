# 07. Evidence and merge eligibility

## 7.1 Evidence (normative)

A pull request MAY carry one evidence block in its body:

````text
```oaf-evidence
schemaVersion: "0.1.0"
workItem: 142
headSha: "<40-hex commit>"
change: {summary: "...", claimedRisk: medium}
...
```
````

Evidence MUST validate against `schemas/v1alpha1/evidence.schema.json`. Evidence is an untrusted
claim. The evaluator MUST independently verify every fact it relies on, and MUST block the
evaluation in each of these cases:

- more than one evidence block is present;
- the block is invalid;
- `headSha` differs from the evaluated head (stale or fabricated evidence);
- `workItem` is not among the PR's linked issues.

Evidence MUST NOT contain secrets, private prompts or sensitive logs.

## 7.2 Facts (normative)

The evaluator collects the following facts from GitHub:

- the PR author, head SHA, draft state and body;
- the complete changed-file list, with previous paths;
- the complete commit author and committer list;
- the reviews;
- the linked closing issues;
- every check run and commit status on the head SHA.

Facts MUST come from the platform API, not from contributor-supplied artefacts.

## 7.3 Required check satisfaction (normative)

A check result *matches* a required check ID if its name, after removing a trailing matrix suffix
` (variant)`, equals the ID or ends with ` / <ID>`, which is the form reusable workflows produce.

A required check is satisfied only if **at least one** matching result exists on the head SHA and
**every** matching result on the head SHA has completed with conclusion `success`.

- **missing:** no match exists on the head, or matches exist only on other commits;
- **pending:** a match has not completed;
- **failed:** a match concluded anything other than `success`, including `skipped`, `cancelled`,
  `neutral`, `timed_out`, `action_required`, `stale` and `startup_failure`.

Requiring every match to succeed means a spoofed or duplicate success cannot mask a real failure
*that the evaluator observes*. The reference implementation lists check runs with
`filter=latest`, so it sees only the most recent run per name. Whether GitHub returns separate
entries for same-named runs in different check suites has not been verified against the live
API (tracked in the backlog). If a review, check or status listing is truncated, evaluation
MUST block.

The evaluator's own result is never an input. A policy that resolves no required checks MUST
produce an ineligible result.

## 7.4 Eligibility algorithm (normative)

A pull request is **eligible** if and only if none of the following *blocking* conditions holds:

1. the trusted policy is unavailable or invalid;
2. the head SHA is not a full commit SHA;
3. the pull request is a draft;
4. the evidence is invalid, stale or unlinked (§7.1);
5. the commit, review, check-run or status listings are incomplete;
6. `requireLinkedIssue` is set and no closing issue is linked;
7. any required check is missing, pending or failed, unless a failed check is waived by a valid
   exception (§6.6);
8. no required checks resolved;
9. any reviewer's latest review requests changes;
10. a count of counted, human, maintainer or security approvals (§6.5) is below the requirement
    for the classified risk.

The decision MUST list every finding, both blocking and informational, with a stable code. The
reference codes are defined in `packages/engine/gate/gate.go`.

## 7.5 Re-evaluation (normative)

The result is bound to one head SHA. The evaluator MUST re-evaluate whenever:

- the head changes;
- the PR is edited or relabelled;
- a check completes;
- a review is submitted or dismissed.

When an event cannot trigger the evaluator directly, the implementation MUST provide a periodic
sweep or an explicit `/recheck`. A result for an earlier head MUST NOT authorise a later one.

## 7.6 Publication (normative)

The evaluator publishes its result as a commit status with context `oaf/merge-eligible` on the
evaluated head SHA:

1. It MUST set `pending` before evaluating.
2. It then sets `success` or `failure`.
3. If the evaluation errors, it sets `error`, or leaves the status `pending`.

Every outcome except `success` blocks merging. The ruleset MUST require this context, pinned to
the publishing integration.

When merge queues are used, the evaluator MUST also evaluate the merge-group commit. The
reference implementation does not yet do so; merge queues are unavailable to personal-account
repositories.
