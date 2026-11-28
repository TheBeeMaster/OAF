# 06. Governance and risk

## 6.1 Mandatory baseline (normative)

Every repository in enforced mode MUST:

1. protect the default branch against deletion and non-fast-forward (force) pushes;
2. require pull requests for all changes;
3. require at least one approving review. Stale approvals MUST be dismissed when new commits are
   pushed, and the most recent push MUST be approved by someone other than its pusher;
4. require code owner review, with CODEOWNERS covering every protected path;
5. require all review conversations to be resolved;
6. require the trusted merge-eligibility result (§7.6) as a status check, pinned to the source
   that publishes it;
7. configure no unrestricted bypass. Any emergency bypass MUST be limited to named maintainers,
   MUST be pull-request-only where the platform supports it, and MUST be audited;
8. set the default `GITHUB_TOKEN` permissions to read-only, and prevent GitHub Actions from
   approving pull requests;
9. require linked work items (traceability);
10. run the mandatory checks resolved by policy and profiles.

The mandatory baseline policy document is `policies/baseline.yaml`.

## 6.2 Monotonic combination (normative)

| Control | Combination | Weakening (MUST be rejected) |
|---|---|---|
| `defaultRisk` | maximum | a project value lower than the resolved value |
| `blockSeverity` | minimum (stricter) | a project value higher than the resolved value |
| `requireLinkedIssue` | logical OR | `false` when the resolved value is `true` |
| mandatory checks | union | removal is impossible by construction |
| protected paths | union | removal is impossible by construction |
| risk rules | concatenation, maximum per path | a project rule whose risk is below the resolved `defaultRisk` (a profile rule below it is not applied) |
| `minApprovals`, `humanApprovals` | maximum | a lower value |
| `maintainerApproval`, `securityApproval` | OR | `false` when the resolved value is `true` |
| `allowAutomatedReviewers` | AND | `true` when the resolved value is `false` |

After combination, approval requirements MUST be made monotonic in risk: a higher risk never
requires less than a lower one. `humanApprovals` raises `minApprovals` to at least its value.
A preset that weakens the baseline MUST be rejected by implementations.

If the resolved policy requires maintainer or security approval, `governance.maintainers` or
`governance.securityReviewers` MUST be non-empty. An unsatisfiable policy is a validation error.

## 6.3 Presets (normative)

| Risk | `baseline` | `standard` | `strict` |
|---|---|---|---|
| low | 1 approval (automated allowed) | 1 (automated allowed) | 1 human |
| medium | 1 human | 2, including 1 human maintainer | 2, including 1 human maintainer |
| high | 1 human maintainer | 2 human, including maintainer and security | 2 human, including maintainer and security |
| critical | 1 human maintainer | 2 human, including maintainer and security | 2 human, including maintainer and security |

`strict` additionally sets `defaultRisk: high` and `blockSeverity: medium`. The `baseline` preset
deliberately departs from framework.md §8.2, which required two human reviewers for high and
critical risk. A project with a single maintainer cannot meet that requirement
([ADR 0006](../docs/adr/0006-governance-presets.md)).

## 6.4 Risk classification (normative)

Risk is determined by trusted policy from the changed paths:

1. Every changed path is classified, including the previous path of a rename or copy.
2. A path matching `protectedPaths` is `critical`.
3. Otherwise a path's risk is the maximum over all matching risk rules. A path matching no rule
   receives `defaultRisk`. Only baseline rules may classify a path below `defaultRisk`, and they
   match by documentation file extension only.
4. The change risk is the maximum over all paths. A change with no reported paths receives
   `defaultRisk`.
5. If the evaluator cannot obtain the complete list of changed paths, the change MUST be
   classified `critical`.
6. A contributor-claimed risk MAY raise the classification and MUST NOT lower it.
7. Changes to the following areas MUST be classified high or critical by the baseline:
   authentication, authorisation, cryptography, secrets, IAM, database migrations, release and
   signing, CI/CD workflows, governance and framework configuration, agent instructions
   (`AGENTS.md`) and scanner configuration.

Glob semantics: patterns match slash-separated repository-relative paths case-sensitively, `*`,
`?` and `[...]` match within a segment, and a `**` segment matches zero or more segments.

## 6.5 Approvals and independence (normative)

For each reviewer, only the most recent `APPROVED`, `CHANGES_REQUESTED` or `DISMISSED` review
counts. An approval counts toward the requirement only if all of the following hold:

1. the reviewer is not the PR author and did not author or commit any commit in the PR;
2. the approval targets the evaluated head commit;
3. the reviewer is authorised: listed in `maintainers`, `securityReviewers`, `reviewers` or
   `automatedReviewers`, or, when `trustCollaborators` is true (the default), a non-automated
   account with `OWNER`, `MEMBER` or `COLLABORATOR` association;
4. if the reviewer is automated (account type `Bot`, or listed in `automatedReviewers`), it is
   listed in `automatedReviewers` and the risk's rule allows automated reviewers. Automated
   approvals never count as human approvals.

Any reviewer whose latest review is `CHANGES_REQUESTED` blocks merge eligibility. If the commit
list is incomplete, independence cannot be verified, so it MUST block. Commits not linked to a
GitHub account MUST be reported.

Distinct GitHub identities are the minimum technical control. They do not prove distinct humans or
independent models, and the account type cannot prove that a human performed a review. Projects
that need human-only approval MUST list their human reviewers and keep accountable maintainer
processes (see the [threat model](../docs/threat-model.md)).

## 6.6 Exceptions (normative)

A policy exception (`schemas/v1alpha1/exception.schema.json`) names:

- the affected check and, optionally, the finding fingerprint;
- the path scope;
- the owner and the approver;
- the justification and the compensating controls;
- the expiry date.

1. Exceptions are honoured only when read from the trusted revision.
2. An exception MUST be approved by a maintainer or security reviewer who is neither its owner nor
   the PR author, nor a commit author of the PR.
3. An exception is valid through the end of its expiry date (UTC) and MUST then be ignored.
4. An exception waives a **failed** required check only when its scope covers every changed path.
   It MUST NOT waive a missing or pending check.
5. A leaked credential requires rotation. An exception or a removal from the diff is not
   sufficient.
