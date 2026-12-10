# Loop Report: 2026-11-21-private-catalog-auth-design-fork

The current task in `PLAN.md` is to expand catalog support to private repositories. This constitutes a design fork, as established by the documentation in `docs/loop-reports/2026-11-26-design-fork-private-catalog-auth.md`.

As per the loop instructions, when a task is a design fork (two defensible shapes), I must present the options and wait rather than guess.

Options for private catalog authentication:
1. **Stateless Environment Variable Injection**: Injecting credentials (e.g., PAT) as environment variables via the deployment environment. 
   - *Pros*: Simple, integrates with existing CI/CD patterns.
   - *Cons*: Potential credential leakage in logs or environment inspection.
2. **Encrypted SQLite Credential Storage**: Managing credentials within the OpenDash local database, encrypted with a master key.
   - *Pros*: More robust, minimizes exposure surface, allows for credential rotation.
   - *Cons*: Increased complexity, requires key management strategy for the operator.

The project currently uses `PLAN.md` to track progress. I have created this branch to document the impasse and request human guidance on which path to pursue for private repository support.
