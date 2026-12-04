# Loop Report: 2026-12-04 - Private Repo Auth Design Fork

## Chosen Task
Audit and refine design strategy for private repository catalog support ("Expand catalog source support to private repositories").

## Why
This is the top-ranked item in `PLAN.md`. However, it introduces complex requirements regarding credential management (PATs, SSH keys) that directly conflict with the OpenDash security model (minimal scope, no secrets injection).

## Findings
- The current implementation path for private repositories involves handling authentication tokens.
- Per `loop.md`, design decisions that contradict the existing security model or require credential-handling changes MUST NOT be implemented unilaterally.
- I am reporting this as a design fork. A human review is required to choose between:
    1. Implementing a vault-like secure secret storage mechanism for PATs within OpenDash.
    2. Deprecating private repo support or requiring external pre-provisioned credentials in a shared volume.

## Verification
None implemented. This report serves to pause the automated loop until human review of the security architectural impact is provided.

## Next
Wait for human instruction on the preferred security approach for secret management.
