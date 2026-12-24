# ADR-001 — The tool is written in Go, with cargo-coupling as the reference of behaviour

**Date:** 2026-12-23
**Status:** Accepted

## Context

The owner needs a coupling signal for Go projects, first of all for `br-arruda/xp-mcp-server`, which
AI agents wrote entirely. `cargo-coupling` gives that signal to Rust projects and reads only Rust.
The owner forked `nwiizo/cargo-coupling` into this repository to keep its history and to give
context to whoever writes the Go tool.

Asked on 2026-12-23 whether a technology was required, the owner chose "it is mandatory that the
tool be written in Go; cargo-coupling serves as the reference of behaviour". On the same day the
owner added that the Rust code may be removed as and when the writers prefer, because the fork
exists to preserve the history.

## Decision

- The tool is written in Go, in this repository, as the module `github.com/br-arruda/golang-coupling`.
- The reference of behaviour is `cargo-coupling` at commit `e0ec005` (version 0.5.0), the commit this
  fork started from.
- Parity is of the model as its documentation states it and of what a person sees (commands, outputs
  and formats). It is not parity of defects: where the code of the original contradicts its own
  documentation, or holds a part that can never run, the port follows the documented intent or leaves
  the dead part out. Each such difference is written in the decision that covers its subject.
- Go has no counterpart for some Rust concepts (crates, `pub(crate)`, traits, `impl` blocks, macros).
  Their place in the model is decided in the decision about the model in Go, not by translating names.
- The Rust sources stay in the tree, unchanged, only while they help to write the Go code, and are
  removed as the Go code replaces them. They are never built or tested by this repository again.
  Story 65 removed them on 2026-12-24: the original of any file is read from the history, at the
  commit that the fork started from, with `git show e0ec005ab8fa4b161791f5bc4c9dbe627407c2a6:<path>`.

## Alternatives considered

- Keep the tool in Rust and teach it to read Go — rejected by the owner, who required Go.
- Decide between the two in the architecture, after an experiment — it was the recommendation of the
  navigator; the owner decided for Go at once.

## Consequences

- A contributor needs Go and git, and no Rust.
- No code is shared with the original. An improvement of the model made upstream does not arrive by a
  merge: it is ported by hand when it is wanted.
- The Go parser and type checker are in the standard library of Go; how the tool reads Go code is a
  decision of its own.
- The frontend in `web-assets/` is static HTML, CSS and JavaScript with no build step, so the Go
  program can serve it once the names that are of Rust are adapted.
- The MIT license of the original stays, with its copyright notice; the port adds its own line.
- The history of the Rust code stays in git: `git show e0ec005:<path>` reads any file of the original
  after it is removed.
