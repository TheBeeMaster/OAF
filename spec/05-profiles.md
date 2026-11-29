# 05. Profiles

## 5.1 Format (normative)

A profile (`schemas/v1alpha1/profile.schema.json`) declares the following:

| Field | Meaning |
|---|---|
| `metadata.id` | MUST equal the profile's directory path. Local profiles use the prefix `local/` |
| `metadata.version` | Semantic version |
| `appliesWhen` | Detection hint (`always`, `anyFile` globs) |
| `requires` | Profiles that MUST also be selected (never added implicitly) |
| `conflicts` | Profiles that MUST NOT also be selected |
| `commands` | Default development commands |
| `checks` | Validators, each with `id`, `category`, `mandatory`, an optional `run`, `appliesWhen`, `tool` (`name`, `version`, `licence`, `source`) and `permissions` |
| `riskRules` | Path rules raising risk |
| `skills` | Skill IDs |
| `evidence` | Evidence keys expected for changes in scope |

Checks that run untrusted code MUST NOT request write permissions.

## 5.2 Composition (normative)

Given the selection `S = [base] + manifest.profiles`:

1. `base` MUST always be applied first. It MUST NOT be path-scoped.
2. Selecting an unknown profile, or the same profile twice, MUST be an error.
3. If a selected profile `requires` an unselected profile, that MUST be an error.
4. If a selected profile `conflicts` with another selected profile, that MUST be an error.
5. **Commands:** if two profiles define the same command with different values, that MUST be an
   error unless the project manifest defines that command, in which case the manifest value is
   used.
6. **Checks:** check IDs share one namespace. Identical definitions from several profiles merge.
   Their sources are recorded, and their path scopes are unioned, where an unscoped selection
   covers all paths. Differing definitions under the same ID MUST be an error. This prevents a
   profile from silently redefining a mandatory check.
7. Risk rules, skills and evidence keys accumulate. Classification takes the maximum
   ([06-governance.md](06-governance.md)), so adding rules can never lower risk.
8. The result MUST be deterministic for a given input.

## 5.3 Required checks (normative)

The required check set is the union of:

- the policy's mandatory checks (baseline, preset and `policy.requiredChecks`);
- every `mandatory: true` check of a selected profile, unless the check declares `appliesWhen`
  globs and no file in its scope matches them on the trusted revision.

A required check is satisfied only as described in [07-merge-eligibility.md](07-merge-eligibility.md).
A skipped required check is a failure. Non-applicability can only be established by trusted
policy (the rule above), never by a contributor or by a job deciding to skip itself.

## 5.4 Built-in profiles (reference implementation)

| ID | Detects | Required checks |
|---|---|---|
| `base` | always | `configuration`, `secrets` |
| `languages/go` | `go.mod` | `go-build`, `go-test`, `go-lint`, `go-sast`, `go-vuln`, `dependencies` |
| `languages/python` | `pyproject.toml`, `requirements*.txt` | `python-lint`, `python-test`, `python-sast`, `dependencies` |
| `languages/typescript` | `tsconfig.json` | `ts-typecheck`, `ts-lint`, `ts-test`, `dependencies` |
| `infrastructure/terraform` | `*.tf` | `tf-format`, `tf-validate`, `tf-lint`, `iac-scan` |
| `artefacts/container` | `Dockerfile` | `container-config`, `container-image` (`container-sbom` optional) |
| `project-types/documentation` | `*.md` | `docs-lint` (`docs-links` optional) |

Planned extension profiles: Rust, C/C++, embedded firmware, Kubernetes, Ansible, mobile, data
engineering and machine learning. Each is added as a new directory under `profiles/` without any
change to the core ([09-extensions.md](09-extensions.md)).
