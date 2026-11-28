# ADR 0007: Initial scanner and tool selection

- **Status:** Accepted
- **Date:** 2026-11-28

## Decision

| Purpose | Tool | Licence | How it is pinned | Notes |
|---|---|---|---|---|
| Secrets | gitleaks 8.30.1 | MIT | `go install …@v8.30.1` | The CLI is used, not `gitleaks-action`, which needs a licence for organisations. Configuration and ignore list are loaded from the PR base. |
| Go vulnerabilities | govulncheck 1.10.0 | BSD-3-Clause | `go run …@v1.10.0` | Reachability-aware |
| Dependency vulnerabilities and licences | osv-scanner 2.7.1 | Apache-2.0 | `go run …@v2.7.1` | `--licenses` allowlist enforces licence policy |
| Workflow lint | actionlint 1.7.12 | MIT | `go run …@v1.7.12` | Includes expression-injection checks |
| Python | ruff, pytest, bandit | MIT, MIT, Apache-2.0 | Project-pinned | Python profile |
| TypeScript | tsc, eslint | Apache-2.0, MIT | Project lockfile | TypeScript profile |
| Terraform/OpenTofu | tofu, tflint, trivy config | MPL-2.0, MPL-2.0, Apache-2.0 | Project-pinned | Terraform profile |
| Containers | trivy, syft | Apache-2.0 | Project-pinned | Container profile |
| Docs | markdownlint-cli2, lychee | MIT, Apache-2.0 | Project-pinned | Documentation profile |

Actions are pinned to full commit SHAs: `actions/checkout` v7.0.1 `3d3c42e5…` and
`actions/setup-go` v7.1.0 `d8cbb804…`. CI enforces SHA pinning.

## Alternatives considered

- **Semgrep:** the CE engine is LGPL-2.1, but the registry rules ship under the Semgrep Rules
  License, which restricts some commercial use. It is not a default. Projects MAY add it, or
  Opengrep, as an extension check. Per-language SAST uses permissive tools instead: bandit
  (Python), and `go vet` plus govulncheck (Go). A dedicated Go SAST tool (gosec) is in the backlog.
- **CodeQL:** strong and free for public repositories, but not open source and limited for private
  repositories without GitHub Advanced Security. It is a good optional extension.
- **Checkov:** Apache-2.0 and comparable to trivy for IaC. One IaC scanner is enough initially.
- **zizmor:** an excellent workflow security auditor. Adding it, pinned by version and digest, is
  in the backlog.

## Consequences

Every tool version is explicit and reviewable. Profile `tool.version` fields record the versions
the framework has verified. Upgrades are ordinary pull requests in the critical-risk
`profiles/**` scope.
