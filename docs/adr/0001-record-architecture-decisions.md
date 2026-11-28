# ADR 0001: Record architecture decisions

- **Status:** Accepted
- **Date:** 2026-11-28

## Context

OAF is intended to be implemented independently by third parties and maintained by rotating human
and agent contributors. Its decisions must be durable, discoverable and independent of any
conversation history.

## Decision

We record every significant architectural, security or governance decision as an ADR in
`docs/adr/`. Each ADR states its context, the decision, the alternatives considered and the
consequences. Changing an accepted decision requires a new ADR that supersedes it. ADRs are
protected as specification text (medium risk in this repository's policy).

## Consequences

Agents and new maintainers can reconstruct the rationale from the repository alone. Deviations
from `framework.md` are always traceable to an ADR.
