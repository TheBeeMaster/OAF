# 10. Conformance

## 10.1 Implementation conformance (normative)

An implementation conforms to a chapter if it satisfies every MUST in that chapter and passes the
shared fixtures:

- every file in `tests/fixtures/project/valid/` MUST be accepted;
- every file in `tests/fixtures/project/invalid/` MUST be rejected, with the first line
  (`# expect: <substring>`) describing the expected failure;
- `tests/fixtures/evidence/` and `tests/fixtures/exception/` follow the same rule, using the
  `valid-` and `invalid-` filename prefixes.

### Decision fixtures

Every file in `tests/fixtures/decisions/*.json` is one gate-evaluation case. An implementation of
the gate (chapter 6) MUST produce the expected decision for each. A fixture is a JSON object with
exactly these members:

| Member | Meaning |
|---|---|
| `description` | What the case demonstrates. |
| `project` | A project manifest that MUST validate against `project.schema.json`. Its governance is resolved against the built-in policies and presets, with no profiles. |
| `requiredChecks` | The required check IDs. |
| `facts` | The pull request facts: `repository`, `number`, `author`, `headSha`, optional `baseRef`, `draft`, `files` (`path`, optional `previousPath`, `status`), `commitAuthors`, `linkedIssues`, `checks` (`name`, `kind`, `status`, `conclusion`, `headSha`, optional `app`), `reviews` (`author`, `authorType`, `association`, `state`, `commitId`, `submittedAt`), `body`, optional `exceptions` (exception documents), the incompleteness flags `filesTruncated`, `commitsTruncated`, `factsIncomplete`, `unattributedCommits`, and `now` (RFC 3339). |
| `expect.eligible` | The required merge-eligibility result. |
| `expect.risk` | Optional. The required trusted risk class. |
| `expect.findings` | Optional. Finding codes that MUST be reported. Other findings MAY also be reported. |

Readers SHOULD reject unknown members, so that a misspelt fact cannot silently pass. The finding
codes are those of the reference implementation (`packages/engine/gate`). The fixtures cover the
bypass cases: missing, failed, pending and spoofed checks, self, co-author, unauthorised, stale,
dismissed and bot approvals, change requests, missing maintainer or security approval, linked
issues, drafts, invalid head SHAs, fabricated evidence, exceptions and incomplete facts.

The reference implementation's other behavioural tests (`packages/engine/**/_test.go`) still encode
the required decisions for policy resolution, classification, claims and discovery. Portable
fixtures for those are not yet written.

## 10.2 Repository conformance (normative)

A repository MUST NOT be considered conformant merely because it contains the expected files.
Conformance is demonstrated by the following:

| Level | Name | Requirements |
|---|---|---|
| L1 | Agent-readable | Valid manifest and AGENTS.md; `af validate` passes; advisory mode disclosed |
| L2 | Agent-contributable | L1, plus issue forms, PR template, managed labels and the claim handler |
| L3 | Policy-enforced | L2, plus every baseline control (§6.1) verified on the platform (`af doctor` reports `enforced`) and the negative tests in §10.3 demonstrated |
| L4 | Multi-agent coordinated | L3, plus claim race, expiry, retry and stale-owner tests demonstrated on the repository |
| L5 | Autonomously maintained | L4, plus automated maintenance that never relaxes gates |

Levels L1 and L2 MAY run in advisory mode. A repository claiming L3 or higher MUST keep its
verification evidence, for example a record of the negative-test PRs and their results.

## 10.3 Negative tests (normative)

A repository claiming L3 MUST demonstrate that a pull request with each of the following
conditions cannot be merged by an ordinary contributor:

1. a failing test or scanner;
2. a missing or cancelled required check;
3. an approval of an earlier commit (a stale approval);
4. a self-approval or an approval by a commit author;
5. evidence for another commit (forged evidence);
6. a change to a workflow, policy or framework configuration without maintainer approval;
7. a fork PR that edits its workflow to publish a check named like a required check;
8. an unauthorised `/claim` or `/release`;
9. configuration that is unsupported or tries to weaken the baseline.

Where merge queues are used, the merge-group candidate MUST also be tested.

## 10.4 Automated conformance checking (informative)

`af doctor` verifies the platform configuration that the API exposes: rulesets, required status
source, bypass actors, token defaults, fork approval policy, the Actions event policy for the
gate workflow and private vulnerability reporting. It does not run the negative tests.
An `af conformance check` command, which would drive negative-test PRs in a sandbox repository,
is on the roadmap.
