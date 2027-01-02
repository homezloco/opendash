# Loop Report: 2026-12-12 - Private Repository Catalog Design Fork

## Task
The `PLAN.md` lists "Expand catalog source support to private repositories (requires PAT/auth)" as the next unchecked item under "Now (hours)".

## Why This Is a Design Fork
This is a genuine design fork — two (or more) defensible shapes for handling authentication to private GitHub repositories, each with different trade-offs for security, usability, and implementation complexity. The loop protocol requires presenting options and waiting for human choice rather than guessing past it.

## Current State
- Public GitHub manifest fetching is implemented and working (see `internal/catalog/catalog.go` on `opendash/loop-2026-12-12-github-manifest-fetch` branch, PR #52)
- The catalog index (`index.json`) can reference manifest URLs of the form `https://github.com/{owner}/{repo}/blob/{branch}/{path}`
- No authentication mechanism exists yet for private repositories

## Candidate Designs

### Option A: Personal Access Token (PAT) via Environment Variable
**Mechanism**: A single `OPENDASH_GITHUB_TOKEN` environment variable (or similar) provides a classic PAT with `repo` scope. The catalog HTTP client adds `Authorization: Bearer <token>` to all GitHub requests.

**Pros**:
- Simple to implement: one env var, one header
- Works with existing PAT workflows users already know
- Minimal code changes — inject header in the existing fetch path

**Cons**:
- PATs are long-lived, broad-scope credentials (security surface)
- Single token = all private repos share same credentials
- No fine-grained access control (repo-level, org-level)
- Token rotation requires operator intervention

### Option B: GitHub App Installation Token (Per-Repository/Org)
**Mechanism**: Register a GitHub App; each installation yields a short-lived installation token (via `POST /app/installations/{id}/access_tokens`). The catalog stores installation IDs (not secrets) and mints tokens on-demand.

**Pros**:
- Short-lived tokens (1 hour) — reduced blast radius
- Fine-grained: per-repo or per-org install scoping
- Revocable per-install without rotating a global secret
- Aligns with GitHub's recommended pattern for server-to-server access

**Cons**:
- More complex: App registration, webhook for installation events, token minting logic
- Requires storing installation IDs (new persistence)
- Operator must install the App on each target org/repo

### Option C: OAuth User Token (Per-User, Interactive)
**Mechanism**: Standard OAuth web flow; user authorizes the OpenDash instance; refresh tokens stored encrypted; access tokens minted per-request.

**Pros**:
- User-centric: each admin uses their own identity
- Revocable per-user via GitHub settings
- Supports SSO-enforced orgs naturally

**Cons**:
- Requires interactive login flow (not suitable for headless/automated catalog sync)
- Token storage + encryption adds significant complexity
- Overkill for a catalog that is typically managed by a single administrator

## Recommendation
**Option B (GitHub App)** is the strongest fit for OpenDash's threat model:
- Single-administrator deployment (no multi-tenancy)
- Catalog sync runs unattended/headless
- Credentials must be stored at rest — short-lived tokens + installation IDs are safer than a long-lived PAT
- Aligns with GitHub's own guidance for server-to-server integrations

**Option A (PAT)** is the pragmatic "ship first" slice if the operator wants a working private-repo path *now* and will accept the security trade-off, with a clear upgrade path to Option B later.

## What I Cannot Verify (No Local Runtime)
- Actual token minting flow with a real GitHub App
- Installation webhook handling
- Encrypted storage of installation IDs (would need `internal/secretstore` or similar)

## Remaining
- Await operator decision on Option A (fast, PAT) vs Option B (robust, GitHub App)
- Once chosen, implement the selected auth injection in `internal/catalog/catalog.go` (the `FetchManifestFromURL` / HTTP client path)
- Add configuration schema for the chosen mechanism (env var vs App credentials)
- Write integration test against a private test repository