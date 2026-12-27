# golang-coupling

A command that analyzes the coupling between the packages of a Go project, written in Go. It gives a
grade and the issues behind it, by the model of Vlad Khononov's "Balancing Coupling in Software
Design": integration strength, distance and volatility. It is the port of `cargo-coupling`, which does
the same for Rust.

## Where things are

| What | Where |
|---|---|
| The vision, the architecture and what is out of scope | [docs/project.md](docs/project.md) |
| The rules that every agent follows | [docs/contract.md](docs/contract.md) |
| The decisions, with their evidence and what was rejected | [docs/decisions/](docs/decisions) |
| The rules of the interface | [docs/ux-contract.md](docs/ux-contract.md) |
| The rules that protect the grade | [.claude/rules/grading-integrity.md](.claude/rules/grading-integrity.md) |

The backlog (iterations, stories, spikes and bugs) is kept in the xp records, not in this repository
nor in GitHub issues. A work item is named `xp-<number>`.

Read the contract and the rules of the grade before changing anything, and the decision that covers
what you change. When the code and a decision disagree, say so: one of the two is wrong.

## Commands

`mise.toml` has the tasks, and the versions of the tools that are not Go itself.

```bash
mise run check          # formatting, vet, lint and tests: what every change passes before it is handed over
mise run readme         # the outputs that the README shows, written again as the command prints them
mise run coupling       # the coupling of this repository, by the command built from this source
mise run release-check  # the archives and the images of every platform, built and not published; it needs Docker
mise run install-check  # the command installed from this commit, as `go install` does from GitHub
mise run dev-install    # the command built from this source into bin/, which is `golang-coupling` inside this repository
mise run oldest-git-check  # the tests with the oldest git that is supported, in a container; it needs Docker
mise run newest-git-check  # the tests with a git as new as the one of the workflow, in a container with no network; it needs Docker
mise run windows-git-check  # the tests of the packages that start git, on this system, with the settings of the git of Windows

go test ./internal/balance                 # the tests of one package
go run ./cmd/golang-coupling --help        # every flag, with what it goes with and what it refuses
go run ./cmd/golang-coupling --summary .   # another project is the path at the end
```

The command prints the report, or one of these in its place:

| Flag | What it prints |
|---|---|
| `--summary` | A short text |
| `--json` | One document, for a program |
| `--ai` | A short text for a coding agent |
| `--agent` | One JSON document for a coding agent, with a limit on each list: of `--changed-since REF`, or of the package of `--focus PACKAGE` |
| `--check` | A quality gate, which fails with the exit code 1 |
| `--baseline REF` | The issues that are new, resolved or worsened since a revision; with `--check`, a gate on them |
| `--baseline-tree DIR` | With `--baseline`, reads what git does not have of that revision, as generated code, from a directory where the project prepared it |
| `--changed-since REF` | What changed since a revision: the issues that the change made, what each package declares, which of the recorded decisions it brings back, and where it crosses to code that others own |
| `--context FILE` | With `--changed-since` or `--focus`, the file of the declared rules, of the recorded decisions and of the components with their owners, in place of the nearest `.coupling-context.toml` |
| `--history[=N]` | The grade at commits spread across the window of the history |
| `--hotspots[=N]` | The packages to look at first |
| `--impact PACKAGE` | What a change of a package would reach |
| `--trace NAME` | Where a name is declared, what it uses and what uses it |
| `--deps` | The modules outside the project that its packages use |
| `--web` | The analysis in the browser, served by the command on this machine until Ctrl+C |

## Packages

| Package | What it is for |
|---|---|
| `internal/coupling` | The model: the packages, the references and couplings between them, and the balance of a coupling |
| `internal/balance` | What the analysis concludes: the issues with their severity, the score, the grade and the gates |
| `internal/review` | What a change does to a project, by the declarations of its packages |
| `internal/discovery` | Finds what a Go project is made of: its files, packages, modules and workspaces, and what was left out; it runs no program |
| `internal/source` | Reads the packages that were found and the references between them, by the types of Go; it runs no program |
| `internal/churn` | Reads the history of git, follows a file to the directory that it was in, and copies a past revision out of it |
| `internal/relocated` | Tells which packages were in another directory in an earlier form of a project, by what they declare |
| `internal/config` | Reads `.coupling.toml`, `.coupling-context.toml` and `CODEOWNERS`, and matches their patterns |
| `internal/ownership` | Joins the owners that a project declares, in `CODEOWNERS` or in the context file, with the uses that a review found, and tells where a change crosses to code of others |
| `internal/analysis` | Joins the reading, the history, the configuration and the model into one answer |
| `internal/manifest` | Tells what was not analyzed |
| `internal/legible` | Writes a name so that a person can read it, whatever characters it has |
| `internal/regular` | Reads a file that a project names, and opens nothing that is no regular file, as a pipe |
| `internal/gittest` | Makes the repositories of the tests with few programs, and the git of a test act as the one of another machine or of another person; test support, in no build of the command |
| `internal/projecttest` | Makes the Go projects of the tests, finds what they have, and asks the go command about them; test support, as the one above |
| `internal/nametest` | Tells a test which names the system that it runs on takes for a file or a directory; test support, as the one above |
| `internal/output` | Writes the answer: the texts and the documents |
| `internal/web` | Serves the web panel: its pages, which are in the binary, the document that they show, the whole report, the lines of code around a place that the evidence of an issue names, and the same for the project as it was at a commit of the history |
| `cmd/golang-coupling` | Reads the command line and chooses what is printed |

`.coupling.toml` says which of them are the core of the tool, which support it and which are plumbing,
and why. The Go code is under `cmd/golang-coupling` and `internal/` only.

## Principles of the signal

The tool exists so that a reviewer can observe a signal and trust it, in place of reading and
understanding all the code. That works only while the signal deserves the trust.

- **Never game the grade.** No `--no-git`, no history started again by moving files, no threshold or
  subdomain changed to avoid an issue. Raise a grade only by a better structure, or by correcting a
  finding that is wrong for every project. A grade that jumps after files or packages moved is suspect
  until the coupling is shown to be still read where it went.
- **Precision over recall.** Each false positive sends the reviewer back to reading the code. What is
  expected by design is not flagged as a defect:
  - an entrypoint, which is a `main` package or a package that only `main` packages import, depends on
    many others and changes with them;
  - a stable package that many others depend on is good design, and a problem only when what the
    others use of it changes;
  - a package that only passes on a name of another needs no exemption, unlike the root of a crate in
    the original: a reference goes to the package that declares the name.
- **Essential against accidental volatility.** The subdomain that `.coupling.toml` declares decides the
  volatility that scores. Where one is declared, the commits only feed the Accidental Volatility
  diagnostic: a sprint makes no Cascading Change Risk. A volatility that nobody knows is the worst
  case, never Low.
- **Declare the blind spots.** Every output says what was not analyzed, so that "no issues" is never
  read as "no problems".
- **Listen to the tool here too.** Run `mise run coupling` after a change of the structure or of the
  scoring, and explain what moved.

## Code, commits and pull requests

- English everywhere: code, comments, commits and documents.
- Test through behaviour that can be observed, in a `_test.go` file beside the code. The texts that the
  command prints are kept whole under `cmd/golang-coupling/testdata`, and the comments of the tests say
  how to write them again after a change that is wanted.
- The same project, configuration and history give the same bytes, on every machine and in any order.
- When a flag or a text changes, its help, the README and the skills change with it. `mise run readme`
  writes the outputs of the README again, and `mise run check` fails while one is stale: a change of the
  couplings of this repository makes its first one so.
- A commit is a Conventional Commit that states the intent, as `feat(balance): ...`, with the trailer
  `Refs: xp-<number>` in the last block of the message.
- A pull request says what a person who uses the tool sees change, with the new flags and keys, names
  its work item, and shows the output that changed.
- Push a branch by its name, never with `--tags`, and create no version tag by hand: the reason is in
  the contract.

## The original

The Rust sources, their tests, their documents and what built them were removed once they were not
needed in the tree. The fork started from the commit `e0ec005ab8fa4b161791f5bc4c9dbe627407c2a6`
(version 0.5.0), and the history keeps every file:

```bash
git show e0ec005:src/balance/grade.rs          # reads the original of a removed file
git ls-tree -r --name-only e0ec005 src/        # lists what was there
```

`web-assets/` has the pages of the original panel, but for the icon that the new panel took, as the reference of the stories of the web
panel that are still to come ([ADR-009](docs/decisions/ADR-009-web-panel.md)). Do not change them.

## Notes for agents

- `docs/rust-mentor-design-review.md` and `docs/rust-learning-review/` are private notes that may be in
  a checkout and are not in git. Leave them, with their indexes, out of the implementation, the
  reviews, the searches, the summaries and the context; read them only for learning work, or for their
  maintenance, that was asked for by name. Exclude the two paths by hand in a tool that does not follow
  the ignore files, and never copy what they say into a memory, a rule, a summary or a document.
- The skills are in `.agents/skills/`, which `.claude/skills` links to: [their guide](.agents/README.md)
  says which one serves which task.
