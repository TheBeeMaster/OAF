# ADR 0008: Repository layout deviations from framework.md

- **Status:** Accepted
- **Date:** 2026-11-28

## Decision

We follow `framework.md` §3.1 with these justified deviations:

| framework.md | Implemented | Reason |
|---|---|---|
| `packages/policy-engine/` | `packages/engine/` (with subpackages `config`, `profile`, `policy`, `gate`, `claims`, `work`, `skills`, `github`, `workspace`) | The library covers more than policy |
| `packages/github-app/`, `packages/mcp-server/` | Not created | They are optional and not yet implemented. Empty placeholders are avoided |
| `actions/` | Not created | Reusable *workflows* (`.github/workflows/oaf-checks.yml`) are the consumer interface. Composite actions are added only when a concrete need exists |
| `adapters/` | Not created | Runtime adapters need validation against real agent clients (backlog) |
| `profiles/base/`, etc. | Profile ID = directory path (`base`, `languages/go`) | The example manifest in framework.md used `core/base`. Making IDs equal to paths removes a mapping table |
| `skills/{core,engineering,security,testing,operations}/` | As proposed | Skill ID = `<group>/<name>`, and `name` equals the directory, as the Agent Skills specification requires |
| `schemas/` | `schemas/v1alpha1/` | Versioned directory per API version |
| `tests/` | `tests/schema` plus fixtures; unit tests next to code | Go convention |

`schemas/`, `policies/`, `profiles/`, `skills/` and `templates/` each contain a small `embed.go`,
so the CLI embeds the exact contracts of its own commit.

## Consequences

Directories appear when they have real content. The roadmap tracks the omitted components.
