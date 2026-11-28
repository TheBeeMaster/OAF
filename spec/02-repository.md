# 02. Repository discovery and configuration

## 2.1 Discovery (normative)

A repository has adopted OAF if and only if `.agent-framework/project.yaml` exists on its default
branch.

| Path | Requirement | Purpose |
|---|---|---|
| `.agent-framework/project.yaml` | MUST | Project manifest |
| `AGENTS.md` | MUST | Entry point for agents. MUST identify the manifest, the work discovery procedure, the commands and the trust boundaries |
| `.agent-framework/skills.lock.yaml` | MUST if any skill resolves | Skill pins |
| `.agent-framework/profiles/<id>/profile.yaml` | MAY | Project-local profiles; IDs MUST start with `local/` |
| `.agent-framework/skills/<group>/<name>/SKILL.md` | MAY | Project-local skills (via `skills.local`) |
| `.agent-framework/exceptions/*.yaml` | MAY | Policy exceptions |
| `.github/CODEOWNERS` | SHOULD | Owners for protected paths |

Adoption MUST NOT require restructuring existing project code. Existing `AGENTS.md` content MUST
be preserved. The reference `af init` manages only the section between `<!-- oaf:begin` and
`<!-- oaf:end -->`.

## 2.2 Document processing (normative)

Every configuration document (manifest, profile, policy, lockfile, exception or evidence) MUST be
processed as follows. Any failure MUST reject the document.

1. Size MUST NOT exceed 1 MiB.
2. The input MUST be exactly one YAML 1.2 document. Duplicate mapping keys, non-string mapping
   keys and empty documents MUST be rejected.
3. The document MUST validate against the JSON Schema (draft 2020-12) for its kind in
   `schemas/v1alpha1/`. Implementations MUST NOT fetch schemas from the network at validation
   time.
4. Unknown properties in core objects MUST be rejected. Extension data MUST live under
   `extensions` with domain-namespaced keys (for example `example.com/feature`).
5. Unsupported `apiVersion` or `kind` values MUST be rejected.

Implementations MUST report every problem found, with the document location, and MUST NOT
silently ignore malformed or unknown security-sensitive configuration.

## 2.3 Project manifest (normative)

The manifest schema is `schemas/v1alpha1/project.schema.json`. Its top-level keys are
`apiVersion`, `kind`, `metadata`, `framework`, `profiles`, `work`, `skills`, `commands`,
`governance`, `policy`, `security` and `extensions`.

- `framework.version` is a space-separated list of comparators (`>=0.1.0 <0.2.0`). All of them
  MUST hold.
- `profiles` entries are either a profile ID or `{id, paths}`, where `paths` scopes the profile's
  checks.
- `commands` are informational development commands. They are not security controls.

## 2.4 Resolution order and precedence (normative)

The effective configuration is resolved in this order:

1. the framework **baseline** policy (`policies/baseline.yaml`), embedded in the implementation;
2. the selected **preset** (`governance.preset`, default `baseline`);
3. the selected **profiles**, with `base` always applied first and the rest in manifest order
   ([05-profiles.md](05-profiles.md));
4. the **project** configuration.

Mandatory controls combine monotonically. A later layer MAY strengthen and MUST NOT weaken a
control, and an attempted weakening MUST be a validation error. The combination rules for each
control are in [06-governance.md §6.2](06-governance.md). Conflicts between profiles MUST be
validation errors. An implementation MUST NOT pick a winner.

## 2.5 Trusted configuration (normative)

A trusted evaluator MUST read configuration, profiles, policy and exceptions from the trusted
revision. It MUST NOT read them from the pull request head or the merge candidate. Changes to
configuration therefore take effect only after they have been merged under the policy that was
in force before them.

## 2.6 Failure behaviour (normative)

If the configuration of the trusted revision is invalid, a trusted evaluator MUST treat every pull
request as ineligible. The exception is a pull request whose purpose is to repair the
configuration. Its eligibility MUST then be evaluated against the framework baseline with risk
`critical`.

**Reference implementation:** when the trusted configuration is invalid,
`af policy evaluate --publish-status` publishes `error` on every non-repair head and exits with
code 3. A repair PR is one whose complete file list, including rename sources, lies within
`.agent-framework/**`. It is evaluated against the embedded baseline at critical risk, with only
the baseline mandatory checks required. Only the repository owner counts as maintainer, and only
when the owner is a user account. Repair PRs in organisation-owned repositories therefore stay
blocked until an administrator intervenes (fail closed).

## 2.7 Reference implementation coverage (informative)

The following manifest keys are validated, and weakening of them is rejected, but release 0.1.0
does not yet act on them. They are tracked in the backlog:

- `work.sources`: discovery always uses issues, pull requests and default-branch checks.
  Dependency alerts, security findings and release work are not yet discovered.
- `work.allocation.requireClaim` and `work.allocation.strategy`.
- `work.contributors.requireFork`.
- `governance.merge.strategy`: enforce it with the ruleset's `allowed_merge_methods`.
- `security.blockSeverity`: no scanner results are parsed yet. Each scanner's own exit status
  decides its check result.
