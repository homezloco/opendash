# Loop Report: 2026-12-12-private-repo-auth-proposal

## Chosen item and why

Item: **Expand catalog source support to private repositories (requires PAT/auth)** from `PLAN.md` (`## Later`).

Why:
- All items under `PLAN.md` `## Now (hours)` are completed on `main`.
- The first unchecked item in the queue is expanding catalog source support to private repositories.
- Per `loop.md` rules: "If the top candidate is a real design fork (two defensible shapes — a human should choose)... write the report proposing it and stop — never ship dead code."

## Blast-radius analysis

Changing credential handling touches:
- Catalog manifest resolution and network calls (`internal/githubsource` / `internal/catalog`).
- Secret consumption and storage boundaries (`SECURITY.md` invariants).
- Potential persistence (SQLite schema if tokens are stored per-source).
- API surface for managing catalog sources if credentials are passed or returned.

## Design Fork & Trade-offs

Adding PAT/auth support for private GitHub catalog repositories introduces a credential architectural choice:

1. **Option A: Environment Variable Authentication (`OPENDASH_GITHUB_TOKEN`)**
   - *Behavior*: Pass `Bearer` / `token` authorization headers using `OPENDASH_GITHUB_TOKEN` from environment when fetching GitHub catalog sources.
   - *Pros*: Aligns with zero-database-secret-storage design; simple, no SQLite migration or API model expansion; no token redaction/exposure risk via REST API.
   - *Cons*: Single global token; cannot target multiple private repositories across different GitHub orgs/accounts with distinct access requirements.

2. **Option B: Per-Source Stored Credentials (Encrypted SQLite + API extension)**
   - *Behavior*: Store encrypted GitHub tokens per catalog source in SQLite, configured via UI/API.
   - *Pros*: Granular credential management for distinct private repositories.
   - *Cons*: Requires master key / key derivation design for SQLite secret encryption, secret redaction handling in API responses, larger blast radius and security maintenance overhead.

## What was done

- Audited candidate queue in `PLAN.md` and confirmed all `Now` items are completed on `main`.
- Prepared design proposal report outlining trade-offs between environment-based PAT token authentication vs per-source SQLite secret storage.
- Stopped implementation to avoid introducing unapproved secret management patterns without human design selection.

## What could NOT be verified

- No application code diffs were committed; branch contains this decision report for human evaluation. CI on branch will verify document structure.

## What remains

- Human decision on Option A vs Option B credential handling model.
- Implementation of the chosen PAT/auth mechanism in `internal/githubsource` once option is selected.
