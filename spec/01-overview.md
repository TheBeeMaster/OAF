# 01. Overview and trust model

## 1.1 Purpose (informative)

OAF lets any GitHub repository accept coordinated contributions from humans and AI agents
without giving up control of engineering quality, security or maintainer authority. Contributors
bring their own agents, models and compute. GitHub is the system of record and the enforcement
surface. OAF adds versioned contracts, policy, skills and a trusted evaluator on top of it.

## 1.2 Terminology

- **Contributor:** a human or agent operating under a GitHub identity.
- **Agent:** software that performs contribution work using a model. An agent always acts
  through an accountable GitHub identity. OAF never trusts an agent more than that identity.
- **Maintainer:** an identity listed in `governance.maintainers` that also holds write access or
  higher.
- **Trusted revision:** the head of the protected default branch. Configuration and policy are
  read from it, never from the change under evaluation.
- **Trusted evaluator:** software running from the trusted revision, outside contributor control,
  that computes merge eligibility.
- **Work item:** a GitHub issue, or a pull request for review and remediation work.
- **Claim:** coordination state that indicates who is working on an issue. A claim is not a
  permission.
- **Evidence:** structured, contributor-supplied statements about a change. Evidence is a claim,
  not proof.

## 1.3 Architecture (informative)

```text
contributors (humans, agents) ──► GitHub issues / PRs / comments
                                        │
             untrusted CI (pull_request) ──► check runs on the PR head
                                        │
 trusted evaluator (default branch) ── reads PR facts as data ──► oaf/merge-eligible status
                                        │
              ruleset: PR + reviews + oaf/merge-eligible required ──► merge
```

The framework has five layers:

1. specification and schemas;
2. skills and profiles;
3. work coordination;
4. validation and governance;
5. optional integrations.

The CLI, an App or an MCP server are adapters to these contracts, not alternative authorities.

## 1.4 Trust domains (normative)

| Domain | Examples | Trust |
|---|---|---|
| Platform | GitHub authentication, rulesets, Actions isolation | Trusted, within documented limits |
| Trusted revision | Default-branch configuration, policy, workflows | Trusted once merged under enforcement |
| Trusted evaluator | Gate workflow, App | Trusted; MUST NOT execute untrusted code |
| Contributor content | Issues, comments, PR bodies, diffs, commits, evidence, logs, artefacts | **Untrusted** |
| Third-party extensions | Remote skills, profiles, actions | Untrusted until pinned and approved |

1. Implementations MUST treat all contributor content as untrusted data, including content written
   by maintainers' agents.
2. Instructions found inside untrusted content MUST NOT change an implementation's behaviour.
3. Security and governance decisions MUST be made by deterministic logic over trusted
   configuration and platform-attested facts. AI output MAY inform reviewers but MUST NOT be the
   sole basis of an enforcement decision.
4. A claim, a label, an assignment or an evidence statement MUST NOT be treated as authorisation.

## 1.5 Enforcement modes (normative)

A repository operates in one of three modes. It MUST NOT claim a stronger mode than it has
configured and verified ([10-conformance.md](10-conformance.md)).

- **Advisory:** configuration and checks exist, but platform rules do not prevent merging around
  them. This mode MUST be disclosed in AGENTS.md or the README.
- **Enforced:** the baseline controls in [06-governance.md](06-governance.md) are configured as
  platform rules without unrestricted bypass, and negative tests demonstrate them.
- **Strict:** enforced, plus the `strict` preset and a dedicated check publisher identity (a
  GitHub App) whose results ordinary write-access users cannot forge.
