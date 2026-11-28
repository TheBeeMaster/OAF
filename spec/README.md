# Open Agent Framework Specification

**Version:** 0.1.0 (draft) · **Configuration API:** `framework/v1alpha1` · **Status:** alpha. Breaking changes are possible before 1.0.

This directory holds the normative specification of the Open Agent Framework (OAF). The founding
design intent is in [`../framework.md`](../framework.md). Where this specification and
`framework.md` differ, this specification governs; each deviation is recorded in an
[architecture decision record](../docs/adr/).

## Documents

| # | Document | Scope |
|---|---|---|
| 01 | [Overview and trust model](01-overview.md) | Terminology, roles, architecture, trust domains |
| 02 | [Repository discovery and configuration](02-repository.md) | Files, manifest, validation, resolution, failure behaviour |
| 03 | [Skills](03-skills.md) | Skill format, discovery, resolution, lockfiles, trust |
| 04 | [Work coordination](04-work.md) | Work items, labels, discovery, eligibility, ranking, lifecycle, claims, commands |
| 05 | [Profiles](05-profiles.md) | Profile format and deterministic composition |
| 06 | [Governance and risk](06-governance.md) | Baseline, presets, risk classification, approvals, independence, exceptions |
| 07 | [Evidence and merge eligibility](07-merge-eligibility.md) | Evidence format, gate algorithm, status publication |
| 08 | [Security requirements](08-security.md) | Execution boundaries, workflow rules, GitHub enforcement |
| 09 | [Extensions](09-extensions.md) | Extension namespace, optional GitHub App and MCP adapters |
| 10 | [Conformance](10-conformance.md) | Implementation and repository conformance |

Machine-readable contracts are in [`../schemas/v1alpha1/`](../schemas/v1alpha1/). Shared
conformance fixtures are in [`../tests/fixtures/`](../tests/fixtures/).

## Conventions

The key words **MUST**, **MUST NOT**, **REQUIRED**, **SHALL**, **SHALL NOT**, **SHOULD**,
**SHOULD NOT**, **RECOMMENDED**, **MAY** and **OPTIONAL** are to be interpreted as described in
[RFC 2119](https://www.rfc-editor.org/rfc/rfc2119) and [RFC 8174](https://www.rfc-editor.org/rfc/rfc8174)
when, and only when, they appear in all capitals.

Each document labels its content as one of the following:

- **Normative:** requirements on implementations or repositories.
- **Informative:** explanation and rationale.
- **Reference implementation:** how the `af` CLI and the workflows in this repository satisfy the
  requirements. Other implementations MAY differ.

An *implementation* is software that reads OAF configuration and makes decisions from it, such as
an evaluator, CLI, App or MCP server. A *conforming repository* is a GitHub repository that has
adopted OAF and satisfies [10-conformance.md](10-conformance.md).

## Versioning

- The specification uses semantic versioning. During `0.x`, minor versions MAY contain breaking
  changes. Each one MUST be listed in the [changelog](../CHANGELOG.md) together with a migration note.
- `apiVersion` identifies the configuration contract (`framework/v1alpha1`). An implementation MUST
  reject documents with an `apiVersion` it does not support.
- A project declares the framework versions it accepts in `framework.version`. An implementation
  MUST refuse configuration whose constraint it does not satisfy.
- Contracts graduate from `v1alpha1` to `v1beta1` and then `v1` only with documented compatibility
  guarantees (see [GOVERNANCE.md](../GOVERNANCE.md)).
