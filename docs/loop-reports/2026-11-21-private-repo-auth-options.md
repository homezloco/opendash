# Loop Report: 2026-11-21 - Private Repository Catalog Source Auth (Design Fork)

## Task Chosen
Expand catalog source support to private repositories (requires Personal Access Token / Authentication).

## Blast Radius & Security Analysis
- **Secrets Boundary**: Adding authentication for catalog manifests requires managing PATs/credentials safely without leaking them into logs, database dumps, or API responses.
- **Catalog Trust Boundary**: Catalog manifests fetched over HTTP/HTTPS remain trusted input, but private repos require authenticating HTTPS requests to `api.github.com` or `raw.githubusercontent.com`.

## Design Fork Proposals
Two defensible implementation shapes exist for private repository catalog authentication:

### Option A: Environment Variable / Global Static Secret (`OPENDASH_CATALOG_GITHUB_TOKEN`)
- **Mechanism**: OpenDash reads an environment variable (e.g. `OPENDASH_CATALOG_GITHUB_TOKEN`) at startup and passes `Authorization: Bearer <token>` when fetching GitHub catalog sources.
- **Pros**: Zero database schema changes; fully compliant with 0600 file / process environment secret isolation; minimal surface area.
- **Cons**: Single token shared for all GitHub catalog sources; cannot configure distinct tokens per manifest repo via API.

### Option B: Per-Source Stored Credential in SQLite Config
- **Mechanism**: OpenDash extends catalog source configuration schema to store token references or encrypted tokens per catalog source.
- **Pros**: Supports multiple private repositories across different GitHub orgs/accounts.
- **Cons**: Requires secret storage/encryption strategy in SQLite, schema migration, and careful filtering in API responses to prevent secret leakage.

## Verification & Status
- **Status**: Stopped at design fork decision per loop protocol.
- **Code Changes**: None (documentation proposal only; no dead code shipped).

## Remaining
- Await human decision on Option A vs Option B before implementing private repository authentication logic in `internal/catalog`.
