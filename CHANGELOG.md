# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- The reusable workflow `oaf-checks.yml` now runs every required check that the project's
  profiles resolve, one job per check, so Go adopters need no hand-written CI jobs. New inputs:
  `exclude-checks`, `working-directory` and `check-group` (#55, ADR 0014). When you bump your
  framework pin, add any checks you run in your own jobs to `exclude-checks`.
- Guided onboarding (#58):
  - `af init --framework-ref` accepts a branch or tag, resolves it to the commit it names now, and
    pins that SHA. It fails closed if the ref cannot be resolved.
  - `af init` ends with the enforcement commands for the repository.
  - New `af enforcement [steps|ruleset|event-policy]` prints the checklist and the JSON to pipe
    into `gh api`. It never applies anything.
  - Each `af doctor` warning and failure now has a fix.
  - `af init` refuses to make an organisation login the default CODEOWNERS maintainer.

### Fixed

- The `AGENTS.md` section and pull request template that `af init` generates now pass
  markdownlint's default rules, so documentation-profile adopters no longer fail `docs-lint` on
  day one. The PR template keeps a single inline exception for MD041, since a PR body starts with
  its sections. Existing adopters get the new `AGENTS.md` section on the next `af init`. The PR
  template is never overwritten, so they must copy it by hand (#50).
- `af doctor` no longer fails the event-policy check for private or internal repositories, where
  GitHub does not block `pull_request_target` by default (#36).
- Configuration-repair PRs can be evaluated in recovery mode while the trusted configuration is
  invalid, instead of every PR being blocked (#9).
- Closed issues now move to `status:completed` (or have their status labels cleared when closed
  as not planned), and active leases are released (#25).

### Changed

- The YAML parser moves from `go.yaml.in/yaml/v3` to `go.yaml.in/yaml/v4` v4.0.0. Strictness is
  unchanged (duplicate keys, single document, string keys, alias-expansion limits) and now has
  direct tests. Some parse error messages are worded differently (#20).
- `artefacts/container` profile: `container-image` now names its command (`docker build` then
  `trivy image --exit-code 1 --severity HIGH,CRITICAL`). Previously it had none (#47).

### Security

- `.github/scripts/**` is now a protected path in this repository. The script behind the required
  `examples` check was classified medium risk, so it could have been changed without maintainer
  approval (#53).

- Go code is analysed by gosec v2.30.0 in a required `go-sast` check, which is also added to the
  Go profile. Configuration can no longer read exception or local-skill directories outside the
  repository: `..` segments are rejected, and reads go through `os.Root`, so symlinks cannot
  escape (#35).
- Workflows are audited by zizmor v1.33.1 in a required `zizmor` check. The by-design privileged
  triggers carry justified inline ignores (#34).
- On pull requests, the `secrets` check now ignores inline gitleaks allow comments, so a change
  can no longer suppress its own findings (#33).

### Added

- CI runs the go-service and python-app examples' own required checks, using the commands
  `af policy requirements` resolves from their profiles, in a new required `examples` check. The
  Python tools are hash-pinned in `examples/python-app/dev-requirements.txt` (#45, part of #11).
- CI also runs the typescript-app and docs-site examples' checks. typescript-app gains exact
  devDependencies (typescript 6.0.3, eslint 10.16.0, typescript-eslint 8.74.0), a lockfile, an
  eslint config and a real test. docs-site pins markdownlint-cli2 0.24.2, with katex overridden to
  0.19.1 for GHSA-238p-pmpm-9mq7. Example tooling may also use BlueOak-1.0.0 and PSF-2.0 licences,
  in a separate osv-scanner run. The framework's own allowlist is unchanged (ADR 0013) (#46, part
  of #11).
- CI also runs the terraform-module and container-app examples' checks, with tofu 1.13.10, tflint
  0.66.0 and trivy 0.76.2 installed from release archives checked against SHA-256 (#47, part of
  #11). container-app is now a buildable multi-stage image with digest-pinned bases.
- Portable gate decision fixtures in `tests/fixtures/decisions/` (49 cases covering the bypass
  scenarios), loaded by the Go tests and specified in spec §10.1 (#13).
- `af doctor` reports whether private vulnerability reporting is enabled. It is a disclosure
  control, so it warns but does not change the enforcement level (#4).
- `af doctor` verifies that the Actions event policy lets the gate run on `pull_request_target`,
  and no longer reports `ENFORCED` when it cannot (#3).
- Contributions now need a Developer Certificate of Origin sign-off, enforced by a required `dco`
  check (#29).
- Tests for the GitHub API client using an in-memory fake (#7).

- Normative specification 0.1.0 (`spec/`) and `framework/v1alpha1` JSON Schemas for project,
  profile, policy, evidence, lockfile and exception documents, with conformance fixtures.
- Mandatory baseline policy and `baseline`, `standard` and `strict` presets. Configuration can
  strengthen but never weaken them.
- Built-in profiles: base, Go, Python, TypeScript, Terraform/OpenTofu, container, documentation.
- Seventeen core Agent Skills covering onboarding, work discovery and claims, planning,
  implementation, bug fixing, testing, PR creation, independent review, architecture review,
  security review, CI and dependency remediation, documentation and handover.
- Policy engine with:
  - strict configuration loading;
  - deterministic profile composition;
  - trusted risk classification;
  - fail-closed merge eligibility;
  - claim protocol decisions;
  - work discovery ranking.
- `af` reference CLI: `validate`, `init`, `doctor`, `profiles`, `policy`, `pr`, `work`, `review`,
  `skills`, `claims`.
- Reusable `oaf-checks` workflow, the trusted `oaf-gate` workflow, and the `oaf-commands` handler
  and reconciler.
- Adoption templates and six example projects.

### Security

- Known limitation: on baseline enforcement, users with write access can forge Actions-sourced
  `oaf/merge-eligible` statuses. See ADR 0004 and the threat model.
