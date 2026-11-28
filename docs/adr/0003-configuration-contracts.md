# ADR 0003: YAML + JSON Schema contracts, native Go policy engine

- **Status:** Accepted
- **Date:** 2026-11-28

## Context

Configuration is authored by people but enforced by machines. Unknown or malformed
security-sensitive configuration must fail safely. `framework.md` suggested OPA/Rego for policy.

## Decision

1. **Format:** humans author YAML. Every document must be a single YAML document with no
   duplicate or non-string keys.
2. **Validation:** contracts are JSON Schema draft 2020-12 documents in `schemas/v1alpha1/`, with
   `additionalProperties: false` on every core object. Extensions are domain-namespaced.
3. **Embedding:** schemas are embedded and never loaded from the network.
4. **Policy evaluation:** the core rules are implemented as typed Go code in `packages/engine`.
   These rules are monotonic resolution, risk classification and the merge-eligibility
   algorithm. The normative behaviour is specified in prose in `spec/`, so other implementations
   do not depend on the reference engine's internals.
5. **OPA/Rego:** not part of the core. It remains a candidate for an extension point for
   project-specific policy, evaluated with `conftest` as an ordinary required check.

## Alternatives considered

- **OPA as the core engine:** expressive and widely used. However, embedding OPA adds a large
  dependency tree to the trusted evaluator. Expressing the gate in Rego would also make the
  baseline harder for third parties to reimplement from the specification alone, and harder to
  review for fail-closed behaviour. The core rules are small and closed-form.
- **CUE:** strong validation, but less familiar to contributors and a heavier toolchain.

## Consequences

- Strict validation produces precise, located errors. The validator reports unreliable instance
  locations for `propertyNames` failures, so messages also include the schema keyword location.
- Adding a core configuration key requires a schema change, which is a protected, critical-risk
  change in this repository.
