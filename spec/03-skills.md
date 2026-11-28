# 03. Skills

## 3.1 Format (normative)

A skill is a directory that contains `SKILL.md` and conforms to the
[Agent Skills specification](https://agentskills.io/specification):

- The YAML frontmatter MUST contain `name`: 1–64 characters of lowercase alphanumerics and single
  hyphens. It MUST equal the skill's directory name.
- The frontmatter MUST also contain `description` (1–1024 characters).
- `license`, `compatibility` (≤500 characters), `metadata` (string map) and `allowed-tools` are
  OPTIONAL.
- `scripts/`, `references/` and `assets/` subdirectories are OPTIONAL.

An OAF **skill ID** is `<group>/<name>` (for example `core/claim-work`). Framework skills MUST
also contain these sections: Purpose, When to activate, Preconditions, Required capabilities,
Procedure, Security restrictions, Expected outputs, Completion criteria, and Failure and
escalation. Third-party skills SHOULD contain them.

## 3.2 Sources (normative)

| Source | Lock `source` | Notes |
|---|---|---|
| Framework built-in | `builtin` | Shipped with the pinned framework version |
| Project-local | `local:<path>` | Exposed to agents with the ID prefix `local/` |
| Remote GitHub | `github:<owner>/<repo>/<path>` | MUST pin `commit` (full SHA) and record `approvedBy` |

Skills resolve from the union of the selected profiles' `skills` (unless
`skills.inheritFromProfiles: false`), `skills.include` and all local skills. Referencing a skill
that does not resolve MUST be a validation error.

## 3.3 Lockfile and digests (normative)

`.agent-framework/skills.lock.yaml` (`schemas/v1alpha1/lock.schema.json`) MUST list every
resolved skill with a content digest. The digest is computed as follows:

1. Collect every regular file in the skill directory. Symbolic links and special files MUST cause
   an error.
2. Normalise CRLF line endings to LF.
3. Sort the files by slash-separated relative path.
4. For each file in order, feed `path NUL decimal-length NUL bytes` into SHA-256.
5. The digest is `sha256:` followed by the lowercase hex of the result.

Verification MUST fail in each of these cases:

- a resolved skill is not locked;
- a locked skill no longer resolves;
- a digest or source differs;
- a remote entry cannot be fetched at its pinned commit and re-digested.

## 3.4 Trust (normative)

1. Skills are supply-chain dependencies. Adding or changing a remote skill MUST require maintainer
   approval. The lockfile and manifest are protected paths.
2. Loading a skill MUST NOT, by itself, authorise running its scripts, network access or credential
   use.
3. Skills changed by a pull request MUST NOT influence the trusted evaluation or review of that
   pull request.
4. Skill text is guidance for agents. It MUST NOT be relied on to enforce any control.

> **Reference implementation gap:** remote skill fetching and installation are not yet
> implemented. `af skills verify` therefore fails closed on any `github:` entry.

## 3.5 Runtime adapters (informative)

Agent runtimes discover skills in different directories. An adapter MAY copy or link the canonical
skill directories into a runtime-specific location. The canonical content stays in the
framework's `skills/` directory or the project's local skills directory, and digests are always
computed over the canonical content.
