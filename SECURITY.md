# Security policy

## Reporting a vulnerability

**Do not open a public issue, discussion or pull request for a vulnerability.**

Report privately through GitHub's
[private vulnerability reporting](https://github.com/TheBeeMaster/OAF/security/advisories/new).
Include the affected component, version or commit, the impact and reproduction steps.

- We aim to acknowledge reports within 5 working days and to agree a disclosure timeline with you.
- We credit reporters in the advisory unless you prefer otherwise.
- AI agents that discover a vulnerability while working must stop, must not disclose it publicly,
  and must tell their operator to use the channel above.

## Scope

The following are in scope:

- the specification's security requirements;
- the policy engine and gate (`packages/engine`);
- the CLI;
- reusable and trusted workflows;
- schemas, profiles, skills and templates distributed to consumers.

Bypasses of merge eligibility, risk classification, claim ownership or configuration monotonicity
are vulnerabilities.

The known limitations documented in [docs/threat-model.md](docs/threat-model.md) and
[ADR 0004](docs/adr/0004-trusted-gate.md) are not vulnerabilities in themselves. One example is
the write-access forgery of Actions-sourced statuses. New ways to exploit those limitations from
lower privilege levels are vulnerabilities.

## Supported versions

During alpha, only the latest commit on `main` receives fixes.

## Leaked credentials

A credential committed to a repository must be **revoked and rotated**. Removing it from the
history is not sufficient.
