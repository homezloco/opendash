# Loop Report: 2026-11-21 - Private Repository Catalog Source Design Fork Proposal

## Candidate Selection
- **Source**: `PLAN.md` -> `## Later` -> `- [ ] Expand catalog source support to private repositories (requires PAT/auth).`
- **Reasoning**: All items under `PLAN.md`'s `## Now (hours)` section are already marked complete (`[x]`). The next candidate on the backlog is expanding catalog source support to private GitHub repositories using authentication (PATs).

## Design Fork Analysis
As specified in `loop.md`, when a task involves credential handling or security boundaries with multiple defensible implementations, it represents a design fork that requires human decision before code is committed.

Private repository authentication for catalog manifests presents two primary design paths:

### Option A: Environment Variable Secret Injection (Stateless)
- **Mechanism**: Read authentication tokens from host environment variables (e.g. `OPENDASH_CATALOG_GITHUB_TOKEN`).
- **Pros**: Keeps secrets strictly outside persistent database storage; preserves zero-secret application state in SQLite.
- **Cons**: Requires host-level configuration; does not support dynamic UI credential management per catalog repository.

### Option B: Secret Provider / Encrypted Database Persistence
- **Mechanism**: Implement a `SecretProvider` interface allowing encrypted PAT storage in SQLite or integration with a external vault.
- **Pros**: Allows dynamic runtime addition of credentials via API/UI.
- **Cons**: Introduces token persistence at rest and encryption key management requirements into OpenDash core.

## Verification & Next Steps
- **Action Taken**: Documented the design fork choices in this report on branch `opendash/loop-2026-11-21-private-repo-design-proposals`.
- **CI Verification**: CI checks report formatting and branch integrity.
- **Remaining**: Human operator selection between Option A (environment injection) and Option B (secret provider) prior to implementing credential injection in `internal/catalog`.
