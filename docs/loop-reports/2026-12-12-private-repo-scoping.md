# Private Repository Support Design Proposal

## Goal
Expand catalog source support to include private repositories, which necessitates handling authentication via Personal Access Tokens (PATs) or equivalent mechanisms.

## Design Considerations
- **Security:** Secrets must never be stored in plaintext. Integration should leverage existing secure storage patterns (e.g., vault-like secrets or encrypted config).
- **UX:** Users need a simple way to configure credentials associated with catalog sources.
- **Verification:** Implementation requires testing against actual private repository access.

## Next Steps
- Determine the scope of credential management for catalog sources.
- Draft an ADR regarding the storage and usage of sensitive credentials within OpenDash.
