# 09. Extensions

## 9.1 Extension points (normative)

| Extension point | Mechanism | Core change needed |
|---|---|---|
| Project configuration | `extensions.<domain>/<name>` objects in the manifest | none |
| Profiles | New profile directories (framework), `local/` profiles (project); remote profiles are planned | none |
| Skills | Local skills; remote skills pinned in the lockfile | none |
| Checks | Any CI job publishing a check whose name matches a required check ID | none |
| Evaluators | Independent implementations of chapters 02–07 | none |
| Adapters | Runtime-specific skill exposure (§3.5) | none |

1. Extensions MUST NOT weaken the baseline. Implementations MUST apply the same monotonic
   resolution to extension-provided policy.
2. Extensions MUST declare version compatibility, required permissions, supported capabilities and
   immutable source identifiers.
3. Extensions MUST be approved by maintainers through a pull request that changes protected
   configuration.
4. Implementations MUST ignore extension objects they do not understand. They MUST NOT ignore
   unknown core keys.

## 9.2 Optional GitHub App (normative for implementers)

An OAF GitHub App MAY provide:

- a dedicated, unforgeable check publisher (strict mode);
- authenticated claim allocation with atomic leases;
- agent identity;
- cross-repository coordination.

An App:

1. MUST use the narrowest installation permissions and short-lived tokens;
2. MUST keep its credentials out of reach of untrusted jobs;
3. MUST preserve GitHub as the canonical work record;
4. MUST NOT provide a merge path that bypasses rulesets;
5. MUST NOT be required for baseline adoption.

## 9.3 Optional MCP adapter (normative for implementers)

An MCP server MAY expose:

- repository context;
- work discovery, claim, heartbeat and release;
- skill lookup;
- pull request creation;
- review submission;
- check status;
- policy evaluation.

Every tool MUST enforce the same authorisation as the underlying GitHub operation, performed with
the caller's own identity. No tool may introduce a merge or approval bypass. MCP results are
untrusted input to agents.

Neither component is implemented in this release.
