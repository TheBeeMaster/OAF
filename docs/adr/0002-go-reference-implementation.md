# ADR 0002: Go for the reference CLI and policy engine

- **Status:** Accepted
- **Date:** 2026-11-28

## Context

`framework.md` proposed Go provisionally. The reference implementation must meet these
requirements:

- run on Linux, macOS and Windows without a language runtime;
- run inside GitHub Actions jobs and on contributors' machines;
- embed its schemas, policy and skills so the trusted evaluator cannot be redirected to other
  contracts;
- have a small, auditable dependency set, because it is part of the trusted computing base;
- use no AI provider.

## Decision

Use Go (minimum 1.26; developed with 1.27.4). Production code has two direct dependencies:

- `github.com/santhosh-tekuri/jsonschema/v6` (Apache-2.0), for JSON Schema draft 2020-12;
- `go.yaml.in/yaml/v3` (MIT/Apache-2.0), the YAML organisation's maintained successor to the
  archived `gopkg.in/yaml.v3`.

The GitHub client uses only the standard library (`net/http`), not a third-party SDK.

## Alternatives considered

- **TypeScript (Node):** the strongest Actions ecosystem, but it needs a runtime and has a large
  transitive dependency surface in the trusted path.
- **Python:** needs a runtime, and packaging is harder to make hermetic.
- **Rust:** comparable properties, but slower contributor onboarding and longer CI builds.

## Consequences

- A single static binary. `go build` is used in workflows from a pinned commit.
- `go:embed` binds the evaluator to the contracts of its own version.
- Scanners written in Go (gitleaks, osv-scanner, govulncheck, actionlint) can be installed with
  `go install module@version`, which the Go checksum database verifies.
- `go.yaml.in/yaml/v3` receives security fixes only. Migrating to `go.yaml.in/yaml/v4` (stable
  since 2026-11-04) is tracked in the backlog.
