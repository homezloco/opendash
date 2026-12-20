# Private repository authentication implementation plan

## Analysis
The current task is to "Expand catalog source support to private repositories (requires PAT/auth)." 

This is identified as a design fork because of the trade-off between providing convenience (storing credentials in the database or config) and maintaining security (avoiding plain-text storage and scope-creep). 

## Proposal
I propose a gated implementation:
1. Define a standard interface for `SecretProvider` to abstract away where credentials come from.
2. Implement a `EnvironmentSecretProvider` which reads from pre-configured environment variables (the safest approach for current self-hosted deployments).
3. Do not introduce a database-backed credential storage system at this stage to avoid scope-creep into user-facing secret management.

I am requesting human input on whether to proceed with this environment-variable approach or if a design involving secret stores (like Vault or similar) is expected.

## Status
Verification blocked pending feedback. No code changes implemented.
