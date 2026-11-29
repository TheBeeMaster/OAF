# ADR 0012: Go SAST with gosec

- **Status:** Accepted
- **Date:** 2026-11-29

## Context

The Go profile described SAST but had no SAST check, and this repository had none either (#35,
part of #8). govulncheck covers dependencies, not this code.

## Decision

- Use [gosec](https://github.com/securego/gosec) v2.30.0 (Apache-2.0, verified with `gh api`).
  Run it with `go run module@version`, so the Go checksum database verifies the module, as for the
  other Go tools (ADR 0007).
- Add a mandatory `go-sast` check to the `languages/go` profile, and a `go-sast` job to this
  repository's CI.
- **Inline suppressions.** gosec honours `#nosec` comments in the code under review. Running with
  `-nosec` would make every false positive a permanent failure. Instead:
  - every `#nosec` must name its rules and give a justification (`#nosec G304 -- reason`), and a
    CI step fails otherwise;
  - in this repository, all Go code is under `packages/**`, which is critical risk, so a
    maintainer approves every new annotation.
- Fix the findings that point at real weaknesses, and annotate only the false positives.

**Initial findings (14)**

| Rule | Count | Resolution |
|---|---|---|
| G304 / G703 (file path from a variable) in `workspace` | 2 | **Fixed.** `policy.exceptionsDir` and `skills.local` allowed `..` segments, so configuration could read outside the repository. The schema now rejects `..`, the engine checks `filepath.IsLocal`, and reads go through `os.Root`, so symlinks cannot escape. Negative tests added |
| G304 / G703 elsewhere | 6 | Annotated. The paths are operator-chosen CLI flags, or files af manages under `--dir` |
| G204 (subprocess with a variable) | 3 | Annotated. A fixed `git` binary with an argument list and no shell |
| G301 / G306 (permissions 0755 / 0644) | 3 | Annotated. These are checked-in repository files, which everyone reads |

## Consequences

- New Go code must pass gosec, or carry a justified, rule-specific annotation.
- Consumers of the Go profile must publish a `go-sast` check.

**Limits**

- In consumer repositories, `#nosec` annotations come from the change under review. The
  rule-and-justification requirement makes them visible, but does not stop them. Strict
  consumers can run gosec with `-nosec` instead.
- A compromised upstream release at the pinned version is out of scope (threat model T12).
