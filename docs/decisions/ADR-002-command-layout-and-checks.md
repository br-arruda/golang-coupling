# ADR-002 — The command, the layout of the module and its checks

**Date:** 2026-12-23
**Status:** Accepted — revised in place on 2026-12-24: which git commands are used and what they ask of git, the release check, and the finding of SonarQube about the `PATH`; and what the command prints is one thing at a time, by one table of its flags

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
- The command prints one thing at a time: the report, or what one flag chooses in its place (the
  summary, the document, the gate, the comparison with a revision, the impact, the trace, and those
  that follow). Two such flags together are a wrong use, told in a line, unless the pair has a
  meaning of its own, as the comparison with its gate, or a document of what has one. One table of
  the command holds the flags that choose, what each goes with and what it refuses; the refusals and
  the sentence of the help of each flag come from it, so that the help cannot say what the command
  does not do.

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
- `mise run release-check` rehearses a release and publishes nothing: it proves which tags may
  publish one (ADR-010), validates the configuration of GoReleaser, builds the archives and the
  images of every platform as a snapshot, and runs the binary of the machine and the image to see
  that each answers its version. It needs Docker. `mise run install-check` installs the command from
  the commit as `go install` does from GitHub, and checks the commit that it answers. The check of
  a pull request runs both.

**The programs it calls**

- Git is called as the `git` program, as the original does; there is no git library. One place of
  the code starts it, and tells every command to write nothing in the repository, to take no lock
  and to fetch nothing (bug 83).
- The only other program is the one that opens the browser for `--web`, the opener of the system,
  started in one place and never with `--no-open` (ADR-009). A test fails when a third place starts
  a program.
- The history is read with the plumbing commands of git (`rev-parse`, `rev-list`, `diff-tree`), whose
  output does not follow the settings of a person, and never by the words of a message of git, which
  change with its version and its language. The tests pass with git 2.30, the oldest that was tried.
- `git` is found through the `PATH` of the person, as the `go` command finds it. SonarQube reports that
  as a vulnerability (`go:S4036`); the finding is accepted where it is raised, with a `NOSONAR`
  comment that says why: an absolute path would not work on every system, the `PATH` is the person's
  own, and since Go 1.19 `os/exec` refuses a program found in the current directory.

## Alternatives considered

- `main` at the root of the module, for the shortest `go install` line — rejected: the owner's other
  Go project uses `cmd/<binary>` with `internal/`, and one convention across their projects is worth
  more than a shorter line.
- The `flag` package of the standard library — rejected: it has no short and long forms of one flag,
  and the interface of the original has both.
- `cobra` — rejected: it brings subcommands, and the tool has one command.
- A public Go API from the start, as the original has a library — rejected for now: nobody asked for
  it, and a public package is a promise of compatibility.
- `git log` with a date and a pattern of files, as the original reads the history — rejected after the
  review of the first stories: the settings and the variables of a person change what it writes, a
  commit with an old date hides the ones before it, and the option that avoids that needs git 2.37 and
  compares the trees of the whole history.
- Resolving `git` to a path before running it, which would silence SonarQube — rejected: it changes
  nothing about which program runs.

## Consequences

- The line to install is `go install github.com/br-arruda/golang-coupling/cmd/golang-coupling@latest`.
- The scan and the checks on macOS and Windows run only on GitHub: a branch has to be pushed for them
  to be seen.
- The tool depends on `git` being installed for everything that reads history, as the original does.
- Which other libraries the tool uses (for TOML, for glob patterns) is decided by the story that first
  needs one, and written in the decision that covers its subject.
