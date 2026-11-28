# ADR 0006: Governance presets and the solo-maintainer baseline

- **Status:** Accepted
- **Date:** 2026-11-28

## Context

`framework.md` §8.2 sets these defaults:

- high-risk changes need two authorised human reviewers, including relevant security or owner
  review;
- critical changes need the same, plus maintainer authority.

It also requires that presets never remove the mandatory baseline. Many repositories, including
this one at founding, have a single maintainer. If two human approvals were mandatory everywhere,
those projects could never merge high-risk changes without a bypass. That would push them to
unrestricted bypass, which is worse.

## Decision

- The **mandatory baseline** for every risk level requires:
  - at least one independent, authorised approval on the head commit;
  - no outstanding change requests;
  - a human approval for medium risk and above;
  - a maintainer approval for high and critical risk;
  - no automated approvals at high or critical risk.
- The **standard** preset implements framework.md §8.2 exactly.
- The **strict** preset additionally requires a human approval at every risk level, uses
  `defaultRisk: high` and blocks findings of medium severity and above.
- Presets and project overrides can only strengthen the baseline. `af` verifies the built-in
  presets against the baseline at load time, and that check caught an inconsistency during
  development.

## Consequences

- Solo-maintainer projects can adopt OAF in enforced mode. They still need a second identity to
  approve the maintainer's own pull requests, because GitHub does not allow self-approval
  ([ADR 0009](0009-bootstrap-controls.md)).
- Projects with two or more maintainers SHOULD use `standard`.
