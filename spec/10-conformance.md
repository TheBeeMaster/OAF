# 10. Conformance

## 10.1 Implementation conformance (normative)

An implementation conforms to a chapter if it satisfies every MUST in that chapter and passes the
shared fixtures:

- every file in `tests/fixtures/project/valid/` MUST be accepted;
- every file in `tests/fixtures/project/invalid/` MUST be rejected, with the first line
  (`# expect: <substring>`) describing the expected failure;
- `tests/fixtures/evidence/` and `tests/fixtures/exception/` follow the same rule, using the
  `valid-` and `invalid-` filename prefixes.

The reference implementation's behavioural tests (`packages/engine/**/_test.go`) encode the
required decisions for policy resolution, classification, gate evaluation, claims and discovery.
A portable, data-driven version of those decision tests is planned.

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
