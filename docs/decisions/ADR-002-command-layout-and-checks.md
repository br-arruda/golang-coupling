# ADR-002 — The command, the layout of the module and its checks

**Date:** 2026-12-23
**Status:** Accepted

## Context

The Go module starts empty. Every story needs to know what the command is called, where the code
goes, and which checks a change has to pass. These are smaller choices that belong together. The
owner keeps another Go project, `br-arruda/xp-mcp-server`, whose conventions are known to work for
them; on 2026-12-23 the owner also asked for the SonarQube scan to be configured here.

## Decision

**The command**

- The binary is `golang-coupling`. It is called as `golang-coupling [flags] [path]`, and `path`
  defaults to `.`. There is no `coupling` subcommand: the original has one only because `cargo` asks
  it of its extensions.
- The flags keep the names of the original wherever the feature exists, in the GNU style, long and
  short, with the optional values the original has (`--hotspots[=N]`, `--history[=N]`). They are read
  with `github.com/spf13/pflag`; there is one command, so no command framework.
- The exit codes are those of the original: 0 for success, 1 for a gate that failed or an error while
  running, 2 for a wrong use of the command line.

**The layout**

- `cmd/golang-coupling` holds `main`; everything else is under `internal/`. The module offers no Go
  API to other programs until someone needs one.
- A package is named after what it holds in the domain (`coupling`, `balance`, `volatility`), never
  `util`, `common`, `helpers` or `model`.
- `go.mod` asks for Go 1.27.

**The checks**

- `mise run check` is the one command for a person, an agent and CI: formatting (`gofmt`), `go vet`,
  `golangci-lint` and the tests, which write the coverage profile `coverage/go.out`.
- `mise.toml` pins the versions of the tools that are not Go itself.
- GitHub Actions runs the check on Linux for every pull request and every push to `master`, builds
  and tests on macOS and Windows, and runs the SonarQube Cloud scan (organization `br-arruda`, region
  `us`), which waits for the quality gate. The actions are pinned by commit.
- A commit is a Conventional Commit whose description states the intent, and names the item it
  belongs to in a trailer, `Refs: xp-<number>`.

**The programs it calls**

- Git is called as the `git` program, as the original does; there is no git library.

## Alternatives considered

- `main` at the root of the module, for the shortest `go install` line — rejected: the owner's other
  Go project uses `cmd/<binary>` with `internal/`, and one convention across their projects is worth
  more than a shorter line.
- The `flag` package of the standard library — rejected: it has no short and long forms of one flag,
  and the interface of the original has both.
- `cobra` — rejected: it brings subcommands, and the tool has one command.
- A public Go API from the start, as the original has a library — rejected for now: nobody asked for
  it, and a public package is a promise of compatibility.

## Consequences

- The line to install is `go install github.com/br-arruda/golang-coupling/cmd/golang-coupling@latest`.
- The scan and the checks on macOS and Windows run only on GitHub: a branch has to be pushed for them
  to be seen.
- The tool depends on `git` being installed for everything that reads history, as the original does.
- Which other libraries the tool uses (for TOML, for glob patterns) is decided by the story that first
  needs one, and written in the decision that covers its subject.
