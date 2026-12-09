# Loop Report: 2026-11-21 - Private Repository Catalog Support

## Task
The current `PLAN.md` identifies "Expand catalog source support to private repositories (requires PAT/auth)" as the next task.

## Investigation

### Current State
- GitHub-hosted catalog manifests are supported via `internal/githubsource/` package
- The `Resolver` in `internal/githubsource/resolve.go` reads `OPENDASH_GITHUB_TOKEN` from environment for authentication
- Public repositories work without credentials; private repositories require a PAT
- `ValidateManifest` in `internal/catalog/catalog.go` validates GitHub URLs in `manifest.Source` and `manifest.Compose.File`

### Design Fork Identified
Two defensible architectural approaches for private catalog authentication:

#### Option A: Stateless Env Var Injection
- User sets `OPENDASH_GITHUB_TOKEN` in the OpenDash container environment
- Simple, no credential storage in OpenDash
- Token visible in process env / docker inspect
- Works for single-user/single-admin deployments

#### Option B: Encrypted SQLite Credential Storage
- OpenDash stores PATs encrypted in its SQLite database
- Per-source credentials (different tokens for different private repos/orgs)
- Requires encryption key management (derived from admin password?)
- More complex but supports multi-source private catalogs

### Blast Radius
- **Auth boundary**: Single-administrator session/CSRF path (`internal/auth/`, `internal/api/handlers.go`)
- **Runtime boundary**: Docker runtime (`internal/runtime/docker/`) - no changes needed
- **Catalog trust boundary**: Manifests are trusted input - credential handling is separate
- **Secrets**: No new secret types consumed; uses existing `OPENDASH_GITHUB_TOKEN` env var

## Decision Required
This is a genuine design fork — both approaches are defensible. A human should choose:
1. **Stateless env var** (simpler, matches current pattern, limited to one token)
2. **Encrypted storage** (more flexible, supports multiple private sources, more complex)

## What Changed
Documentation only — no code changes. This report records the design fork so it can be resolved before implementation.

## What Remains
- Human decision on authentication approach
- Once decided, implement the chosen approach
- Update `PLAN.md` to reflect completion

## Verification
No code changes to verify. CI will verify any future implementation.
