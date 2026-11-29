# Roadmap

Actionable work is tracked in [GitHub issues](https://github.com/TheBeeMaster/OAF/issues). This
file records milestones and their exit criteria. Status as of 2026-11-28 (after PRs #2, #24, #26 and #27).

## Phase 0: discovery and architecture ✅

- Founding RFC reviewed, platform research verified (ADR 0004), threat model, ADRs 0001–0009.

## Phase 1: foundation ✅

- [x] Repository documentation, normative specification 0.1.0 (`spec/`)
- [x] `framework/v1alpha1` schemas with valid and invalid fixtures
- [x] Issue forms, PR template, managed labels (template)
- [x] 17 core skills (Agent Skills format)
- [x] CI: build, cross-platform tests, lint, govulncheck, osv-scanner (vulnerabilities and
  licences), gitleaks, actionlint, SHA-pin enforcement

## Phase 2: governance and enforcement 🚧

- [x] Baseline policy and presets with monotonic resolution
- [x] Trusted risk classification
- [x] Fail-closed merge-eligibility engine with bypass tests
- [x] Trusted gate workflow (`oaf/merge-eligible`): verified live on PRs #24, #26 and #27. It published
  pending, then failure, on PR heads. It detected stale evidence and re-evaluated on PR edit,
  `/recheck` and the scheduled sweep
- [x] Configuration-repair recovery mode (#9)
- [x] Provision the ruleset (with a pull-request-only maintainer bypass) and the Actions event
  policy on this repository (#3). `af doctor` verifies both
- [ ] Demonstrate the spec §10.3 negative tests on this repository → L3
- [x] Detect added `gitleaks:allow` suppressions; add zizmor; add gosec or another Go SAST (#8)
- [x] Enable private vulnerability reporting; `af doctor` checks it (#4)

## Phase 3: adoption and profiles 🚧

- [x] Composable profiles: base, Go, Python, TypeScript, Terraform/OpenTofu, container, docs
- [x] `af init` (idempotent), `af validate`, `af doctor`, `af policy`, `af skills`, `af pr evidence`
- [x] Six example projects with end-to-end configuration tests
- [x] Example CI that runs each example's own toolchain checks (#11)
- [ ] `af conformance check` (sandbox negative-test driver)
- [ ] Portable, data-driven decision fixtures for third-party evaluators

## Phase 4: distributed collaboration 🚧

- [x] Work discovery and ranking (`af work list|next`, `af review next`)
- [x] Claim protocol with leases, generations, reconciliation (`oaf-commands.yml`): live `/claim`
  accepted on #7, #9 and #25. Non-command comments are skipped. Lifecycle completion runs on
  `issues: closed` (#25)
- [ ] Live claim race, expiry and retry tests on a sandbox repository → L4
- [ ] Per-actor rate limits for commands

## Phase 5: ecosystem and extensions

- [ ] Remote skills and profiles (fetch at pinned commit, verify digest, approval workflow)
- [ ] Runtime adapters for agent clients
- [ ] Optional GitHub App (unforgeable check publisher, atomic leases) → strict mode
- [ ] Optional MCP adapter
- [ ] Release process: signed releases, SBOM, provenance attestations; migrate to `go.yaml.in/yaml/v4`
