# Loop Report: 2026-11-21 - Private Catalog Authentication Design Fork

## Chosen Item & Audit
- Audited `PLAN.md`'s "Now (hours)" section: all listed items (GitHub catalog manifest support and validation) are already completed (`[x]`).
- The remaining item under "Later" is: `Expand catalog source support to private repositories (requires PAT/auth)`.
- Per `loop.md` heuristics and security policies (`SECURITY.md`), introducing PAT/authentication support for private repositories represents a fundamental security design fork with two defensible shapes:
  1. **Option A (Stateless Environment Variable Injection)**: Read `OPENDASH_GITHUB_TOKEN` from environment variables at runtime. Minimal surface area, no database storage, but lacks multi-token granularity per repository.
  2. **Option B (Encrypted Credential Storage / SecretProvider)**: Store encrypted PATs in SQLite with a `SecretProvider` service interface. Allows granular credentials per repository/catalog source, but increases secret handling complexity and attack surface.
- Per `loop.md` rule 2, when encountering a genuine design fork that affects security boundaries/credential handling, the loop writes a proposal report and stops for human decision rather than implementing dead code or weakening security boundaries.

## Changes
- Created design fork proposal report at `docs/loop-reports/2026-11-21-private-catalog-design-fork.md`.

## Unverified
- Cannot run runtime commands directly; verification of branch pushed code is performed by GitHub Actions CI workflows.

## Remaining Work
- Operator review and selection of private repository authentication strategy (Option A vs Option B).
- Upon selection, implement the chosen authentication strategy in `internal/catalog`.
