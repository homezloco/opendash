# Design Fork: Private Catalog Authentication

**Chosen increment:** Expand catalog source support to private repositories (requires PAT/auth) — per PLAN.md "Later" item

**Date:** 2026-11-21 (most recent main commit date)

## Why a design fork?

This increment touches the catalog source boundary, which has two genuinely defensible architectural shapes:

### Approach 1: Stateless environment variable injection
- **Mechanism:** Users set `OPENDASH_GITHUB_TOKEN` as an environment variable
- **Pros:** Simple, no persistent credential storage, works with existing Docker runtimes
- **Cons:** Token visible in process listing; not suitable for multi-tenant shared instances

### Approach 2: Encrypted SQLite credential storage
- **Mechanism:** PATs stored encrypted in a local SQLite database, unlocked with a passphrase
- **Pros:** Credentials never appear in process env; suitable for shared/multi-tenant instances
- **Cons:** Requires SQLite dependency; adds complexity for key management and passphrase entry

Both approaches are viable under OpenDash's threat model. The choice depends on whether the deployment prioritizes simplicity (Approach 1) or credential privacy (Approach 2).

## Blast radius

- Touches: `internal/githubsource/` — the GitHub manifest resolver
- Does NOT touch: auth/session/CSRF path, Docker runtime boundary (`internal/runtime/docker`), catalog trust boundary (manifests still treated as trusted input)
- Generates: no generated files under `OPENDASH_APPS_ROOT`

## Next steps (deferred)

Wait for a human to choose one approach, then implement the selected design with appropriate tests.
