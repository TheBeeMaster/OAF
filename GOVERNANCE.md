# Governance

> **Status: proposed.** This model was drafted by the founding implementation and takes effect
> only when the maintainer ratifies it, by merging it in a pull request that records the
> ratification. Until then, the maintainer decides directly.

## Roles

- **Maintainers:** listed in `.agent-framework/project.yaml` (`governance.maintainers`) and in
  CODEOWNERS. Maintainers triage work, approve protected changes, cut releases and administer the
  repository. The current maintainer is @TheBeeMaster.
- **Reviewers:** identities listed in `governance.reviewers` or `automatedReviewers`, or
  repository collaborators. Their approvals count as described in
  [spec/06-governance.md](spec/06-governance.md).
- **Contributors:** anyone, human or agent, following [CONTRIBUTING.md](CONTRIBUTING.md).

Agents always act under an accountable identity. An agent never holds administrator rights, and
no automation may approve pull requests.

## Decisions

- **Routine changes:** a pull request with the approvals that trusted policy requires.
- **Normative specification changes, new contracts, or changes to the baseline or presets:** a
  pull request with an ADR or spec change, open for at least 7 days for comment (72 hours for
  security fixes), approved by a maintainer.
- **Major changes:** an RFC, as a `type:investigation` issue with a design document, before
  implementation.

## Conflicts of interest

- Maintainers must not approve their own work. Where policy requires maintainer approval of a
  maintainer's change, another maintainer approves it.
- Until a second maintainer exists, the bootstrap controls in
  [ADR 0009](docs/adr/0009-bootstrap-controls.md) apply, and each use is recorded on the pull
  request.
- Maintainers disclose employment or financial interests relevant to a decision.

## Becoming a maintainer

Sustained, high-quality contributions and reviews lead to nomination by an existing maintainer.
Nominees need approval from the current maintainers, with no objection within 7 days. The change
is recorded by a pull request to `.agent-framework/project.yaml` and CODEOWNERS.

## Versioning and compatibility

- The specification and contracts follow semantic versioning.
- Alpha (`v1alpha1`) contracts may change, with migration notes in the [changelog](CHANGELOG.md).
- `v1` contracts stay backward compatible within a major version.
- Framework upgrades in consuming repositories are always explicit, pinned to a commit and
  reviewable.
