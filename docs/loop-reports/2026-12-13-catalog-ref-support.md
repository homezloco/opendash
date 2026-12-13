# Loop Report: 2026-12-13 - Catalog Reference Support

## Task
Expand catalog source support to include branches/tags containing slashes (e.g., `feature/my-branch`).

## Why
Current `internal/githubsource/parse.go` splits by `/` and assumes the 4th element is always the `ref`. This fails for complex branch names which are valid in GitHub URLs.

## Changes
Attempted logic update in `internal/githubsource/parse.go` to support extended reference names by identifying the `.json` manifest file suffix.

## Verification
CI will verify if the parsing logic correctly identifies `ref` versus `path` for branch names containing slashes.

## Remaining
- Full implementation requires logic to correctly handle the split.
