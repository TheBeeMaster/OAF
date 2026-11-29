# ADR 0013: Licence allowlist for example tooling

- **Status:** Accepted
- **Date:** 2026-11-29
- **Decided by:** the maintainer, in session (#46)

## Context

CI runs each example's own required checks (#11). The typescript-app and docs-site examples need
locked npm development tools: ESLint with typescript-eslint, and markdownlint-cli2. Their
dependency trees include two licences that are not on the repository's allowlist (Apache-2.0,
MIT, BSD-2-Clause, BSD-3-Clause, ISC, MPL-2.0):

| Licence | Package | Pulled in by |
|---|---|---|
| BlueOak-1.0.0 | `minimatch`, `@isaacs/nonrecursive-glob-match` | ESLint, typescript-eslint |
| PSF-2.0 | `argparse` | markdownlint-cli2 (via `js-yaml`) |

Both licences are permissive and OSI-approved. None of these packages can be replaced while the
profile commands use these tools. The packages are development-only and are never part of the
`af` binary or anything else the project distributes.

## Decision

- The `dependencies` job's main osv-scanner run excludes `examples/` and keeps the existing
  allowlist unchanged. That run covers the framework's own Go module.
- A second osv-scanner run covers `examples/` recursively. It uses the same allowlist plus
  BlueOak-1.0.0 and PSF-2.0. Vulnerabilities are checked in the same way in both runs.
- Any further licence needs a new decision. The examples' allowlist does not grow by default.

## Consequences

- The framework's shipped dependencies are held to the original allowlist.
- An example could add a dependency under BlueOak-1.0.0 or PSF-2.0 without further review. This is
  accepted because examples are not distributed.
- The main run relies on osv-scanner's `--x-exclude` flag, which is experimental. If the flag
  stops excluding, the main run fails closed: examples are scanned against the strict allowlist
  and fail.
- A bare `--x-exclude examples` matches any directory named `examples`, not only the top-level
  one. A nested `examples/` directory elsewhere would be scanned by neither run. Today `./examples`
  is the only one. Adding another needs this exclusion narrowed first.
