# Improvement Report: Private Repository Catalog Support Design

## Context
The goal is to extend catalog source support to private GitHub repositories, which requires authenticated requests (PAT/OAuth).

## Findings
Existing infrastructure in `internal/githubsource/resolve.go` already includes logic for setting an `Authorization` header if a token is present:

```go
func (r *Resolver) setHeaders(req *http.Request) {
    // ...
    if r.Token != "" {
        req.Header.Set("Authorization", "Bearer "+r.Token)
    }
    // ...
}
```

However, there is no standardized way to inject secrets into `Resolver` across the application. 

## Design Options
1. **Hardcoded Environment Variable (`GITHUB_TOKEN`)**: Simplest, but forces a single global token for all private catalog sources.
2. **Context-aware Configuration**: Allow manifest definitions to specify a secret name/key in the catalog source configuration, requiring a lookup service or secret manager.
3. **Implicit Auth**: If a catalog URL is detected as private or requires authentication, attempt to use a pre-provisioned system-wide GitHub token (if set).

## Recommendation
Implement a variant of Option 3 as a first step: support an optional `GITHUB_TOKEN` environment variable that the `Resolver` consumes if present. This avoids complex secret management while solving the immediate requirement for private repository access.

## What remains
- Implementation of the environment variable reading logic in `internal/githubsource` or the package initializing the `Resolver`.
- Verification of token security (ensuring it's only sent to `github.com` endpoints).
