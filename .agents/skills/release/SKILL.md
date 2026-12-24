---
name: release
description: Prepare or publish a golang-coupling version when the user requests a release. The Go port has no release process yet; read this before creating or pushing any tag.
argument-hint: "[version] [prepare or publish]"
---

# Release golang-coupling

The Go port has no release process yet. The workflow that published the Rust original to crates.io
was removed with its build ([ADR-001](../../../docs/decisions/ADR-001-written-in-go.md)), and the
story of the distribution will define how a version of the Go tool is built and published.

Until that story is done:

- Do not create a version tag, and do not push one. A request for a release is answered with this
  state, and with the story of the distribution as the next step.
- Never push the tags of the original (`v0.1.0` to `v0.5.0`). A clone that fetched `upstream` has
  them; this repository must not, because `go install github.com/br-arruda/golang-coupling/...@latest`
  would resolve to `v0.5.0`, which holds no Go command. Push a branch by its name, never with `--tags`.
- The checks of a change are `mise run check`, and the workflow of
  [.github/workflows/ci.yml](../../../.github/workflows/ci.yml) on a pull request.
