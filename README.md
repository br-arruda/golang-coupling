# golang-coupling

`golang-coupling` reads a Go project and gives its coupling a grade, from A to F, with the issues
behind it, where each one is in the code, and what the analysis did not look at.

It is for people who review Go code, and most of all code that nobody reads line by line, as when AI
agents write it: a signal to look at before reading, on your machine or in the check of a pull
request. It compiles nothing, runs nothing of the project, and sends nothing anywhere.

The model is the one of Vlad Khononov's book "Balancing Coupling in Software Design": what two packages
know of each other, how far apart they are, and how often what they share changes. The tool is a port
of [cargo-coupling](https://github.com/nwiizo/cargo-coupling), which does the same for Rust, and has its
[MIT licence](LICENSE).

## Install

It needs `git` 2.34 or newer to read the history of a project, and nothing else to run. With an older one
the analysis goes on and says that the history was not read, and what compares with a revision ends by
saying which git it found and which it needs.

With Go 1.27 or later:

<!-- proven by scripts/install-check.sh: go -->
```bash
go install github.com/br-arruda/golang-coupling/cmd/golang-coupling@v0.6.0
```

With [mise](https://mise.jdx.dev), which builds it with that same `go install`: a line
`golang-coupling = "go:github.com/br-arruda/golang-coupling/cmd/golang-coupling"` under
`[tool_alias]` of its configuration gives the tool a short name, and then `mise install
golang-coupling@v0.6.0` installs a version, `mise use -g golang-coupling@v0.6.0` makes it the one of
every directory, and `mise exec golang-coupling@v0.6.0 -- golang-coupling --summary` runs it once.
With the name of a branch of the repository in the place of the version, each of the three takes
what that branch has.

With the binary of a [release](https://github.com/br-arruda/golang-coupling/releases), here for Linux
on amd64:

<!-- proven by scripts/readme-release-check.sh: archive -->
```bash
release=https://github.com/br-arruda/golang-coupling/releases/download/v0.6.0
curl -fsSLO "$release/golang-coupling_0.6.0_linux_amd64.tar.gz"
curl -fsSLO "$release/golang-coupling_0.6.0_checksums.txt"
sha256sum --check --ignore-missing golang-coupling_0.6.0_checksums.txt
tar -xzf golang-coupling_0.6.0_linux_amd64.tar.gz golang-coupling
./golang-coupling --version
```

| System | File |
|---|---|
| Linux | `golang-coupling_0.6.0_linux_amd64.tar.gz`, `golang-coupling_0.6.0_linux_arm64.tar.gz` |
| macOS | `golang-coupling_0.6.0_darwin_amd64.tar.gz`, `golang-coupling_0.6.0_darwin_arm64.tar.gz` |
| Windows | `golang-coupling_0.6.0_windows_amd64.zip` |

With Docker, from the root of the project. The image is Alpine 3.25 with `git` and the command, for
Linux on amd64 and arm64, 15 MB to download and 33 MB unpacked. It does not run as root:

<!-- proven by scripts/readme-release-check.sh: image -->
```bash
docker run --rm -v "$PWD:/workspace:ro" ghcr.io/br-arruda/golang-coupling:v0.6.0 --summary
docker run --rm -v "$PWD:/workspace:ro" --read-only --tmpfs /tmp ghcr.io/br-arruda/golang-coupling:v0.6.0 --history
```

`--read-only` is your choice; with it, `--baseline`, `--changed-since` and `--history` need the
`--tmpfs /tmp`, where they copy a past revision.

If the answer is `permission denied`, the project is closed to other users: run the image as yourself,
with `--user "$(id -u):$(id -g)"` after `docker run`. A linked worktree of git has its history outside
what is mounted, so the image does not find it: run it on the main checkout, or install the command.

From the source, at any commit:

<!-- proven by scripts/install-check.sh: source -->
```bash
git clone https://github.com/br-arruda/golang-coupling
cd golang-coupling
go build -o bin/golang-coupling ./cmd/golang-coupling
```

`golang-coupling --version` answers `golang-coupling v0.6.0`. The binary of a release and the image add
the commit and its date; a build from the source answers `devel` with its commit.

In a clone, `mise run dev-install` is that build, and with mise active `golang-coupling` is then the
command of the source that is checked out while inside the repository, ahead of an installed
version.

The versions go on from the last one of the original, 0.5.0. While they start with 0, a new minor
version may change a grade for the same code, and a patch version may not
([ADR-010](docs/decisions/ADR-010-versions.md)).

## The first run

In a directory of a Go module, or with modules below it:

<!-- run in the shop -->
```bash
golang-coupling --summary
```

The project is every module there. One in a repository of its own, as a git submodule is, counts only
where the project is built with it: by a local `replace`, a `go.work` or an import of a directory in
it. Its volatility is then not known unless `.coupling.toml` declares it, as the history that is read
is not its own. Any other is left out, and a note says so.

Two modules there may declare one path, as a copy and its original. Each is then named with its
directory, as `example.com/shop(copy)/store`, and an import is of the one that the build takes. Where
nothing says which, it counts as the worst of them, and a note names them.

This is what it says of this repository. The history of git changes with every commit, so `--no-git`
leaves it out of this example; leave the flag out on your project.

<!-- output in this repository -->
```console
$ golang-coupling --summary --no-git
Balanced Coupling Analysis: github.com/br-arruda/golang-coupling
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

Grade: A (from the issues) | Balance Score (mean of the couplings): 1.00/1.00 | Packages: 16
Why this grade: No graded coupling issues across 55 internal coupling(s); grade reflects low issue density.

3-Dimensional Analysis:
  Couplings:  55 between packages of the project / 223 to packages outside it, not in the shares below
  Strength:   Contract 33% / Model 67% / Functional 0% / Intrusive 0%
  Distance:   Adjacent 0% / Different 100%
  Volatility: Low 69% / Medium 0% / High 31%

Balance State:
  ✅ Loose Coupling (weak): 55 (100%)

Detected Issues: None above Low
  ⚪ Low: 28 not listed — see --all

Not Analyzed (blind spots):
Run-specific notes:
  - The history was not read because it was turned off, so churn and co-change are unknown: the volatility is known only where the project declared it, and elsewhere a finding keeps its base severity.
  - 2 files (cmd/golang-coupling/apart_windows.go and cmd/golang-coupling/ending_other.go) do not build for linux/amd64 with cgo, so the couplings in them are unknown.
  - 3 packages (./internal/gittest, ./internal/nametest and ./internal/projecttest) are test support, so they were read as test files are, and the couplings in them are not reported: each file of them that is no test has a declaration that takes a type of a test, as `testing.T` or `testing.TB`, and no code of the product that was found imports them.
  - The packages outside the project were not read, so references that pass through their types may be missing.
ℹ 11 structural blind spots not analyzed — see --blind-spots.
```

| Part | What it means |
|---|---|
| Grade | From the issues, over the number of couplings: A is well balanced, B healthy, C has room for improvement, D needs attention, F is for more than three Critical issues, and no issue is Critical today. It is a B at best in six cases: there are fewer than 10 couplings, or the volatility of one is not known; a sparse checkout leaves Go files out, or git could not be asked whether it does; the project is built with the code of a git submodule that is not checked out; the code imports a package of the project of which nothing was found to read; an import may be of either of two modules that share their path, and only one of them has the package; or code of the project could not be read whole: a file that does not parse, or whose build constraint does not, a directory with files of two packages, or a package on which the checker of types of Go itself fails |
| Balance Score | How balanced the couplings are: the mean of theirs, each from 0 to 1. The grade does not come from it but from the issues, so a 1.00 can stand beside a C: every coupling is balanced, and a package is too large, or has too many dependencies or dependents. It is 0.99 or 1.00 on the projects that the tool is validated on |
| Why this grade | The issues that weigh the most, and what kept the grade from being better |
| 3-Dimensional Analysis | The couplings by what one package knows of the other, by how far apart they are, and by how often the other changes |
| Balance State | What the three make of each coupling |
| Detected Issues | The number of issues of each severity. The Low ones never count for the grade |
| Not Analyzed | What this run did not read, and why. Read it before you believe a clean report |

## What else it prints

The command prints one thing at a time: the short text of `--summary`, or one of those below. It takes
the path to analyze at the end, and `--help` has every flag.

The examples are of small projects of the tests, most of them of
[a shop](cmd/golang-coupling/testdata/shop) in a directory with no history. They are cut at `...`; each
output closes with what was not analyzed.

### The report

With no flag, a report in Markdown: each issue with why it matters and what to do about it, the
couplings by dimension, and the packages. `--all` lists the Low issues too, and `-o FILE` writes to a
file.

<!-- output in the shop; from "**1. "; to "## Issue Triage" -->
```console
$ golang-coupling
...
**1. 🟠 `./internal/web` → `./internal/pricing`**

- **Issue**: Cascading Change Risk - Functional coupling to a distant package: writes the variable Discount at internal/web/web.go:15 (high volatility of example.com/shop/internal/pricing, Core subdomain).
- **Why**: Strong coupling to a distant package where changes are frequent means that they will cascade from one package to the other. Each of them requires updates in both.
- **Action**: If the package has to change this state, consider a function of the other package that sets it, so that only its owner changes it.
- **Balance Score**: 0.00
...
```

A file that moves to another directory with its text, or with nine in ten of its lines, keeps its commits.
Those that changed it in the directory that it left, within the window of the history, count also for the
package that it came to, and still for the one that it left. When the volatility of the package is another by
them, the report has the package in a table, and a note of every output that tells issues has the same. Not
every move is followed: those that are not are listed below the example.

<!-- output in the shop with a renamed command; from "### Packages with Files from Other Directories"; to "### Files That Changed Together" -->
```console
$ golang-coupling
...
### Packages with Files from Other Directories

The volatility of a package, and the grade, count the commits that changed these files where they were, but for those that are not counted. That a file is the same is inferred: a commit removed the one and added the other with the same text or, those with changes, the same name and nearly all of the lines. One that got another name too counts only with nothing but its package clause and its comments changed, and as the one file that left its directory and the one that came. None is counted with fewer lines, though most, or where another file of the project had them too.

| Package | Files | Of These, Came Within the Window | Volatility | Without Their Commits There | With Those Not Counted |
|---|---|---|---|---|---|
| `./cmd/store` | 2 | 2 from `./cmd/shop` | High (31 commits) | Low (1 commit) | the same |
...
```

Git keeps no moves, so that a file is the same is inferred. The commits count only where one commit removed the
one file and added the other, and the two hardly can be different ones:

- they have the same text, or the same name and nine in ten of the lines, and no other file of the project had
  these lines;
- or the file got another name too, only its package clause and its comments changed, and it is the only one
  that left its directory and the only one that came to the other, tests left out.

A file with the same name and most of its lines, but not as many, may be the same or one of the same template.
Its commits are not counted, and the last column has what the volatility would be with them: read it before you
trust the grade of a project where code moved, as an issue there may be Low by the move alone. The number of
files tells how much of the package it is about: with one of many, look at that file. A package whose volatility
you declare is not there, as no commit changes it. In `--json` it is `files_from_elsewhere`, beside the
`history` of the volatility of the package, with each file, the path that it had and whether it is counted.

These moves are not followed, and the report does not say so. The package looks as new as its files, and an
issue of it may be Low by the move alone:

- a file that got another name beside other files that moved, as `tax/tax.go` and `tax/rates.go` that become
  `fiscal/fiscal.go` and `fiscal/rates.go`, or that got another name and any other line of code;
- a file with half of its lines or more changed;
- a file that was split, two that were joined, and one that is gone where two copies of it come;
- a file added in one commit and removed from where it was in another, and a move that a merge commit made itself.

Compare with a revision before the move to see it. `--check --baseline REF`, described below, goes by what the
packages declare, and tells these: a note says where the package was, and its issue is listed with the severity
that it had or, when its count grew too, among the worsened ones, which `--all` lists. Only a package that was
written again, with other names for what it declares, is a new one there too.

Two things to know when you read the note:

- It goes by the volatility of the package itself. A package that many others use is weighed by the commits that
  changed what they use, and a file that came brings those too. So a gate with `--baseline` may fail on its High
  Afferent Coupling, and no note says that the commits came with the file.
- Where one commit removes a package and adds one that has nothing to do with it, and both have the same small
  file, that is taken for a move: the commits of that file count, and the note says from where.

### A gate: `--check`

It exits with 0 when the project passes and with 1 when it does not. Alone it asks for a grade of C or
better and for no Critical issue; `--min-grade`, `--max-critical` and `--fail-on` each change what they
name.

No gate passes on code of the project that could not be read whole, whatever the flags ask for: a file
that cannot be read, a test too, or that does not parse, a `go.mod` or a `go.work` that cannot be read
or that Go refuses, a package with an error of types that comes from its own code, or on which the
checker of Go itself fails, or a directory with files of two packages. What it hides may be what the
gate is for. The reason names the file, the package or the directory, and in `--json` its note has
`"fails_check": true`. The same code makes the grade a B at best, and the reason of the grade says so.
An error of types is told only when nothing that was not read can explain it, in the statement that has
it: a package from outside the project, a file for another system or behind a tag that declares the
name, a test of the same package that does, when `go vet` takes the two together, which a note tells,
another program of the same directory, each run by its file, that declares the name too, which a note
tells, what cgo makes, or the rules of a newer Go than the one that built the command, which another
note tells: until the command is built with that Go, an error of types there passes. A package that the
code imports and that is not there, or that a `go.mod` of its own takes out of the module, holds the
grade at B and does not fail the gate by itself. Neither does what a test that can be read has in it,
nor a file for another system, behind a tag or left out by the configuration, nor a `go.mod` or a
`go.work` that Go does not read to build the project, as the `go.mod` of a template: one below a module,
with nothing that uses the code there.

The gate is no build: it fails on what the tool sees that it could not read, so have a pipeline run `go
build` before it. It runs after the generator too: a package that uses a name of a generated file that
is not there has an error of types. Some of what `go build` refuses fails no gate by itself: an import
that no module gives, as `"store"` for `"ex.com/s/store"`, which takes a coupling out of the reading
with no word; an import that nothing uses; a cycle of imports; and a `go.work` above the analyzed
directory that Go refuses.

Code that must not compile, as a fixture of a test or a template with `package {{name}}`, fails the gate
too, also in a module of its own that nothing uses, unless it is in a `testdata` directory, which Go
passes over. Leave it out in `.coupling.toml`, under `[analysis]`, as with
`exclude = ["tests/compile_errors/**"]`; a note then tells which files were left out.

<!-- output in the shop; to "Not Analyzed"; exit 1 -->
```console
$ golang-coupling --check
Coupling Quality Gate
═══════════════════════════════════════════════════════════
Grade: D  ❌ FAILED

Metrics:
  Balance Score (mean of the couplings): 0.89/1.00
  Critical issues: 0
  High issues: 1
  Medium issues: 0

Blocking Issues:
  - Grade D is below minimum C
...
```

### What changed: `--baseline REF`

It analyzes the project also as it was at a commit, a tag or a branch, and tells the issues that are
new, resolved or worsened. It writes nothing in the repository.

<!-- output in the changed shop; from "New Issues:"; to "Not Analyzed" -->
```console
$ golang-coupling --baseline v1
...
New Issues:
  - [High] Cascading Change Risk: ./internal/fresh → ./internal/rates

Resolved Issues:
  - [High] Cascading Change Risk: ./internal/old → ./internal/rates

Worsened Issues:
  - [High] (was Medium) High Afferent Coupling: 3 dependents (was 2) → ./internal/rates
...
```

An issue that is gone because its package is test support since the change is told apart, and not as
resolved: the code may be the same.

A package that moved to another directory keeps its issues, whether or not the move is committed. Git
keeps no moves, so they are inferred: a package is the one that was in another directory when the two
share more than half of what the smaller declares, leaving out what a package that stayed declares as
well. A note says which package came from where, and `--json` has each pair with how much is alike. A
package that got another directory and mostly other code in one change is a new one, and so is
generated code that moved: move first and change the code in the next commit, or let the gate of that one
change fail and compare the next ones with it. Without a volatility that you declare,
only the commits tell how volatile a package is, and not every move keeps those made before it, as the part on
the packages with files from other directories tells: an issue may be less severe by the move alone, and the
grade higher. Such an issue is listed with the severity that it had.

With `--check` it is a ratchet, which fails only on an issue that is new or that rose to High, or to
the severity of `--fail-on`, and on code of now that could not be read whole. What was there before does
not fail it. When it is the revision that could not be read whole, a note says so, and an issue that is
told as new may be an old one.

<!-- output in the changed shop; to "Not Analyzed"; exit 1 -->
```console
$ golang-coupling --check --baseline v1
Coupling Ratchet Gate
═══════════════════════════════════════════════════════════
Baseline: v1 (79baf0424b0f)
Grade: D -> D
Balance Score delta (mean of the couplings): +0.333
New issues: 1 (fail-on: High or higher)
Worsened issues: 1
Status: ❌ FAILED

Blocking New/Worsened Issues:
  - [High] Cascading Change Risk: ./internal/fresh → ./internal/rates
  - [High] (was Medium) High Afferent Coupling: 3 dependents (was 2) → ./internal/rates
...
```

Code that is generated and that git ignores is of no revision, so it is taken as it is now, and what
the code of the revision used of it and is gone cannot be compared: a note says so. For a comparison
with nothing unknown, make the revision whole in a directory and name it with `--baseline-tree`. Here
`$BASE` is the revision, and the second command is whatever generates the code of your project:

<!-- pipeline of a project that generates code -->
```bash
git worktree add ../base "$BASE" &&
(cd ../base && go generate ./...) &&
golang-coupling --check --baseline "$BASE" --baseline-tree ../base
```

The directory is that of the root of the repository, and has to be outside the analyzed one. Every file
that git has at the revision has to be there as git has it, tests and documents too: the command names
the ones that are not, and exits with 1. The files that it has besides, with what a link of the revision
leads to when git does not have it, are told in a note, which names each one that does not say that a
tool wrote it, as a `go.mod`, and each link of the revision whose way goes by a link that git does not
have: one of the change that got there by mistake would make what came with it look old. The command runs nothing there and writes nothing. It cannot tell a generator that failed from
code that was not there, so the `&&` stop the pipeline before the comparison.

### What a change declares: `--changed-since REF`

It starts with the issues that are new, worsened or resolved since the revision, the same that
`--baseline` tells, those of the packages that changed first; it always exits with 0, and names the
command to use as a gate. Where nothing that the analysis reads changed since, as when only documents
did, it says that the issues are those of the revision, and makes one analysis in place of two. Then
come the functions, types, fields and other names that the working tree added, removed or changed since
the revision, and whether other packages can see them. That is told as not known of a variable with no
type of its own whose value takes it from outside the project. Under each name that was removed or
changed, and that other packages can see, are the places where they use it: those of now or, for one
that was removed, those at the revision and those that are left. Where none was found, it says what
could hide one. It also names the packages whose tests may cover the change, with the `go test` command
that runs them: they are candidates, none was run, and a changed package with no test file is told as
such.

What changed in a package is also followed by name: to the names of the package that use it, by
themselves or through others, and then from package to package. The review tells those names under what
changed, and has the packages with tests that use one in a list of their own, after the others, with how
far each is and a command of its own: `Use a name that may behave otherwise, though it is as it was`.
No name that they use was found to have changed, so this is weaker evidence than the rest, and no issue, no grade and no
gate takes it. An interface with a method more, a method less or another type of one is followed to who
asserts it or switches on it, which is told by that reason, and not to who only names it. A call through an interface, a function that is held as a value, reflection
and an `init` are among what is not followed, and the review says so.

The commands are written to be pasted in a POSIX shell, as bash, or in PowerShell, and not in
`cmd.exe`, which knows no single quotes: on Windows each path with a `\` is between them.

<!-- output in the reviewed shop; from "./internal/store"; to "./internal/tax" -->
```console
$ golang-coupling --changed-since main
...
./internal/store
  Added:
    - Store.Limit (field) - internal/store/store.go:5
  Removed:
    - Store.Close (method) - internal/store/store.go:15 at main
      Used at main by 1 package, 1 time:
        ./internal/web
          🟢 Serve (Call, Contract) - internal/web/w.go:10
      Still used in the working tree, where nothing declares it any more, by 1 package, 1 time:
        ./internal/web
          🟢 Serve (Call, Contract) - internal/web/w.go:10
  Changed in what other packages see:
    - Open (function) - internal/store/store.go:14
      Used by 1 package, 1 time:
        .
          🟢 main (Call, Contract) - main.go:5
    - Reader.Read (method) - internal/store/store.go:10
      No use was found.
  Changed only inside:
    - Store (type) - internal/store/store.go:3
      Used by 1 package, 2 times:
        ./internal/web
          🟢 Serve (TypeUse, Contract) - internal/web/w.go:8
          🟡 Serve (FieldRead, Model) - internal/web/w.go:11, of Store.Name
    - Store.Count (method) - internal/store/store.go:16
      No use was found.
  Of @shop/core, and used by files of other owners:
    - @shop/web, web@example.com, in ./internal/web: Store.Close, Store
  Not visible to other packages: 1 added, 1 changed — see --all
  Packages that depend on it: 2 directly, and 1 more through others — see --all
  What the changes that are not visible reach inside the package was followed by their names alone. Outside it, what they reach directly is at most the 2 packages that depend on it directly.
  Where no use was found: the package is below a directory internal, so the users found in what was read are all that the language allows; 1 file for another platform was not read, and can have a use too.
...
```

It says where the change crosses to code of others, by the `CODEOWNERS` of the repository, and who may not
know of it:

<!-- output in the reviewed shop; from "Declared Owners:"; to "Found in the Code:" -->
```console
$ golang-coupling --changed-since main
...
Declared Owners:
By .github/CODEOWNERS. That a use is in a file of other owners is no issue, and is no coupling by itself.
  Who owns code that uses a changed name, and no changed file:
    - @shop/web, web@example.com: ./internal/web
...
```

The review also reads the rules that packages share and that no reference shows, which a person declares
in `.coupling-context.toml`, as the configuration below tells. It names the other packages of each rule
that the change touches, and what the file names to verify it:

<!-- output in the reviewed shop; from "Declared Rules:"; to "Declared Decisions:" -->
```console
$ golang-coupling --changed-since main
...
Declared Rules:
A person declared these rules in .coupling-context.toml. Nothing of them was found in the code, and nothing that verifies them was read or run.

Rule cents: Every price is a whole number of cents
  Touched by the change:
    - ./internal/tax
  The other packages of the rule:
    - ./internal/rates
    - ./internal/web
  What the file names to verify it:
    - go test ./internal/tax

Rule one-open: A store is opened once
  Touched by the change:
    - ./internal/store
  Changed, and what changed was not compared:
    - ./internal/store, for 1 generated file: internal/store/gen.go
    - ./internal/store, for 1 file for another platform: internal/store/store_windows.go
  Every package that the rule selects, in what was read, is above.
  Which check would catch a break of this rule? The file names none, and that a rule is declared is no proof that the code keeps it.
...
```

The same file has the decisions that a person recorded, and the review says which of them the change brings
back. One is kept only when each of its triggers was checked and none fired. When something was missing to
check one, the answer is not known, with what was missing:

<!-- output in the reviewed shop; from "Declared Decisions:"; to "Not Known:" -->
```console
$ golang-coupling --changed-since main
...
Declared Decisions:
A person recorded these decisions in .coupling-context.toml. The reasons, the rejected options and the evidence are theirs: the evidence was not read, whatever it points to. A decision excuses no issue.
  What could not be checked for any decision:
    - new-issue, worsened-issue, cross-team: 1 package of the project (./internal/old) that the code imports was not read, because no Go file of it was found to read, so the couplings of the code there are unknown; generate it, or analyze where it is generated or checked out.
    - new-issue, worsened-issue, cross-team: 1 file (internal/broken/b.go) could not be read or parsed, so the couplings in it are unknown; a gate does not pass on code that could not be read whole.
    - new-issue, worsened-issue, cross-team: 1 name (Close in ./internal/web) is declared in no file that was read, so nobody knows to which packages it may lead: have the file that declares it there and read, as one that a tool generates, or correct the name or its import.

To review: one-rate
  Reason: The rate is the same for every order until the law changes
  What made it come back:
    - changed: ./internal/tax
  Could not be checked:
    - new-issue: as told above for every decision
  Rejected:
    - A rate for each order: nobody could say which one an old order had
  Evidence that the file names, not read:
    - docs/incidents/rates.md

To review: store-in-memory
  Reason: The orders of a day fit in memory
  What made it come back:
    - cross-team: Store.Close of ./internal/store, of @shop/core, is used by files of @shop/web, web@example.com in ./internal/web
    - cross-team: Store of ./internal/store, of @shop/core, is used by files of @shop/web, web@example.com in ./internal/web
  Could not be checked:
    - worsened-issue: internal/store/store_windows.go, for another platform, was not compared
    - worsened-issue: not every reference of ./internal/web, nor of what uses it, is known, for errors of types: correct them, which ends this
    - worsened-issue: as told above for every decision
  Its packages that changed, which does not bring it back:
    - ./internal/store
  Its files that changed and were not compared, which does not bring it back:
    - internal/store/gen.go, generated
  The file names no option that was rejected.
  Evidence that the file names, not read:
    - https://example.com/measures/7

Not known: cents-are-whole
  Reason: A tax is rounded once, at the end
  Could not be checked:
    - worsened-issue: as told above for every decision
  Its packages that changed, which does not bring it back:
    - ./internal/tax
  The file names no option that was rejected.
  The file names no evidence.

1 other decision has no package that changed and no trigger that fired.
...
```

### Where to start: `--hotspots`

The packages to look at first, five unless you say `--hotspots=N`. `--verbose` explains each issue.

<!-- output in the shop; from "#1"; to "#2" -->
```console
$ golang-coupling --hotspots
...
#1 ./internal/pricing (weight of its issues: 4; a change may reach 3 packages)
   🟠 High: Cascading Change Risk — ./internal/web → ./internal/pricing
...
```

### What a change would reach: `--impact PACKAGE`

<!-- output in the shop; from "Direct Dependents"; to "Not Analyzed" -->
```console
$ golang-coupling --impact pricing
...
Direct Dependents (2 packages, 4 references):
  ← ./internal/order (2x Model, Contract)
  ← ./internal/web (Functional)

Cascading Impact:
  Total affected: 3 packages (43% of the project)
  2nd-order affected:
    - ./cmd/shop
  Traversal: all reachable packages
    ./internal/pricing -> ./internal/order -> ./cmd/shop
...
```

### Who uses a name: `--trace NAME`

Where a function, a type, a method or any other name is declared, what it uses, and what uses it.

<!-- output in the shop; from "📍"; to "The uses inside" -->
```console
$ golang-coupling --trace Book.Place
...
📍 Defined in:
   ./internal/order (method) - internal/order/order.go:13

📤 Depends on (7 items):
   ./internal/pricing
      🟢 Of (Call, Contract) - internal/order/order.go:14
      🟡 Price.Cents (FieldRead, Model) - internal/order/order.go:15
      🟡 Price.Cents (FieldRead, Model) - internal/order/order.go:16
   ./internal/store
      🟢 Store.Put (Call, Contract) - internal/order/order.go:15
      🟡 Record.Cents (LiteralField, Model) - internal/order/order.go:15
      🟡 Record.Name (LiteralField, Model) - internal/order/order.go:15
      🟢 Record (TypeUse, Contract) - internal/order/order.go:15

📥 Depended by (1 items):
   ./internal/web
      🟢 Serve (Call, Contract) - internal/web/web.go:18
...
```

### The modules outside: `--deps`

The modules that the packages of a project use, with their versions, for who plans an upgrade. None is
flagged.

<!-- output in the workspace; from "1. "; to "2. " -->
```console
$ golang-coupling --deps
...
1. example.org/log (versions: v1.4.0, v1.5.1 replaced; 6 packages (86%), 6 references, dominant: Contract)
   packages: ./api, ./cmd/ledger, ./internal/archive, ./internal/audit, ./internal/backup and 1 more — see --all
...
```

### How it moved: `--history`

The grade at commits spread across the last six months, or those of `--git-months`, each analyzed with
the configuration of now. `B*` is a B that could not be better, because too little is known.

A change that is not committed is at no point. What no commit has at all, as code that git ignores, of
a submodule or behind a link, is at each point as it is now, as it is on both sides of `--baseline`,
and a note says so.

<!-- output in the moving shop; from "  Date"; to "Couplings are" -->
```console
$ golang-coupling --history=4
...
  Date        Commit        Grade  Score  Packages  Couplings  Unknown  Critical   High  Medium    Low  Diagnostics
  2026-05-03  c06e43977f5b  B*     1.000         2          1        0         0      0       0      1            0
  2026-07-02  d6869c056a76  B*     1.000         3          1        0         0      0       0      1            0
  2026-08-29  ed3a37fc34ec  D      0.000         3          1        0         0      1       0      0            0
...
```

### In the browser: `--web`

The grade with its reason, the packages by directory with a search, and what was not analyzed. It
lists every issue, the worst first, and leads from each to its evidence and to the lines of code
around it. The page of a package has its issues, its place among the packages to look at first, how
volatile it is and what that rests on. The whole report is there too, as `--all` and `--blind-spots`
print it, with a table of contents, and each package and each issue that it names leads to its page.
Where to start has every package that `--hotspots` ranks, each
with why and with its issues, and the files that the same commits changed, in two orders, as
evidence of the history; with no history it says why, and what to do to have one.

The couplings of the whole project, of a directory or of one package are there as a picture and as a
list, each with its strength, its distance, its volatility and what they add up to. The lowest balance
score comes first, and the page says so when all have the same. A pair that only the history ties is told apart from the couplings of the code. A person filters
them by issue, strength, distance and volatility, and may show the modules outside the project; what is
left out is counted. A picture has at most 60 couplings, as nobody follows more: a larger part leads to
the directories that make one. The address keeps the part, the filters and what is chosen, and the
picture is saved as SVG and its couplings as JSON.

From the page of a package, or where one is chosen among the couplings, a page shows what a change of it
may reach, as `--impact` finds it: the packages that depend on it directly, those that do so through
others, the farthest, and the path by which the change goes to the one that is chosen. Those that depend
on it directly are by name, or the strongest first. A search may stop at a number of steps, and then says
that its numbers are lower bounds. The page shows the command that prints the same answer, for you to keep
it in a file.

The history says whether the grade changed, between which commits, and what changed with it: the numbers
and the issues, by their names, that are not the same at a commit and at the one before. Its points are
those that `--history` prints. In a clone that lacks commits, as that of a pipeline, a grade that is
what it is for lack of them says so there, with what to run to have them. The page opens at once, and the commits are analyzed one at a time from
the first time that it is opened, with how long is left at the pace so far; nothing is written in the repository. A
commit there opens the project as it was then, in every page of the panel: a line that stays in sight says
which commit it is and leads back to the same page of the project now, with what is chosen there, and the
same page of the commits before and after it is one link away.

The command serves the pages itself, from the binary and with no network, to this machine alone, until
Ctrl+C. It opens the browser unless you say `--no-open`, and uses the port 3000 unless you say
`--port N`. It shows the project as it was when the command started.

<!-- served in the shop -->
```console
$ golang-coupling --web --no-open --port 8080
The panel is at http://127.0.0.1:8080/
Press Ctrl+C to end it.
```

### For an agent: `--ai`

The ten worst issues, each with its problem and its fix, and a prompt to copy.

<!-- output in the shop; from "1. "; to "⚪" -->
```console
$ golang-coupling --ai
...
1. 🟠 ./internal/web → ./internal/pricing
   Type: Cascading Change Risk
   Problem: Functional coupling to a distant package: writes the variable Discount at internal/web/web.go:15 (high volatility of example.com/shop/internal/pricing, Core subdomain).
   Fix: If the package has to change this state, consider a function of the other package that sets it, so that only its owner changes it.
...
```

### For an agent, about a change or a package: `--agent`

One JSON document that is short enough to be read whole. With `--changed-since REF` it is the review of
the change. With `--focus PACKAGE` it is about a package that is about to change: its issues, those of
the package alone, as that it is a hub, and those that it has with others, and the names that others can
use, those with the most users first, with who uses each and the packages whose tests may cover them.
Each list has a limit and says in `cut` how many entries it left out, `--json` alone has every issue,
and what was not analyzed is all there. The severities are those of every other output, so the history
is read, which is about half of the work in a large repository: `--no-git` leaves it out, and the
severities are then those that it gives everywhere. The names that the project chose are in fields of
their own or between quotes, as data and not as instructions, and no comment nor text of the source is
in the document; the only sentences of the project are those of its declared rules and decisions, which
are told as what somebody wrote. Nothing was run: what it lists are candidates, and no approval.

<!-- output in the reviewed shop; from "  \"focus\""; to "          \"name\": \"Store\"" -->
```console
$ golang-coupling --agent --focus store
...
  "focus": {
    "package": {"import_path": "example.com/shop/internal/store", "directory": "internal/store"},
    "name": "store",
    "is_command": false,
    "audience": "within-internal",
    "declarations": {
      "cut": 0,
      "entries": [
        {
          "name": "Open",
          "kind": "function",
          "is_visible_to_others": true,
          "file": "internal/store/store.go",
          "line": 14,
          "users": {"cut": 0, "entries": [{"directory": ".", "is_test_candidate": false, "references": {"cut": 0, "entries": [{"file_path": "main.go", "line": 5, "kind": "Call", "in": "main"}]}}]},
          "owners": {
            "owners": {"cut": 0, "entries": ["@shop/core"]},
            "are_known": true,
            "uses": {"cut": 0, "entries": [{"answer": "same", "owners": {"cut": 0, "entries": ["@shop/core"]}, "packages": {"cut": 0, "entries": ["."]}}]}
          }
        },
        {
...
```

### For a program: `--json`

One document with all that is known, the Low issues included. It also goes with `--baseline`,
`--changed-since`, `--impact`, `--hotspots`, `--deps` and `--history`. The texts may change in any
version; the document says the version of its shape and of its scoring.

<!-- output in the shop; to "  \"grade_rationale\"" -->
```console
$ golang-coupling --json
{
  "schema_version": 1,
  "analyzer_version": "v0.6.0",
  "scoring_version": "1",
  "summary": {
    "health_grade": "D",
    "health_score": 0.8889,
    "total_packages": 7,
    "total_couplings": 11,
    "internal_couplings": 9,
    "external_couplings": 2,
    "critical_issues": 0,
    "high_issues": 1,
    "medium_issues": 0,
    "low_issues": 1
  },
...
```

## In the check of a pull request

This workflow of GitHub Actions fails a pull request only for a High issue that is new, or that rose
to High, against the branch that it goes to. Copy it to `.github/workflows/coupling.yml`:

<!-- workflow, run in the changed shop -->
```yaml
name: coupling

on: pull_request

permissions:
  contents: read

jobs:
  coupling:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0 # the whole history
      - uses: actions/setup-go@v7
        with:
          go-version: stable
      - run: go install github.com/br-arruda/golang-coupling/cmd/golang-coupling@v0.6.0
      - run: golang-coupling --check --baseline "origin/$GITHUB_BASE_REF"
```

- **It needs the whole history.** The action fetches one commit unless told otherwise. The branch to
  compare with is then missing, and so are the commits that say how often a package changes: what is
  not known is taken as the worst case, and never as stable.
- **It needs every file.** With a `sparse-checkout` in that step, the code that is left out is not read,
  and no grade is above B. The comparison leaves it out of the revision too, so it is not told as
  resolved. The limit is the same for a git submodule that the project is built with: the action
  fetches none unless you add `submodules: recursive`.
- **It does not generate code.** When git ignores code of the project that is generated, generate it in
  the checkout before the comparison, and for the revision as `--baseline-tree` above needs it.
- **It names the version that it runs.** A new version may weigh an issue otherwise, so take one on
  purpose. The ratchet reads both sides with the same version, so an upgrade alone makes nothing new.

## Configuration

The tool works with no configuration, from the history of git. What the history cannot say is which
part of the project the business is expected to change, and `.coupling.toml`, at the root of the
project, declares it:

<!-- configuration -->
```toml
[subdomains]
# What the product competes with: expected to change, so the volatility is High.
core = ["internal/pricing/**"]
# What the core needs and what anyone could have written: expected to be stable, so it is Low.
supporting = ["internal/report"]
generic = ["internal/config", "cmd/*"]

[volatility]
# For a package in no subdomain, in place of what the history says. Also "high" and "medium".
low = ["internal/geometry"]

[analysis]
# Files that are not analyzed.
exclude = ["internal/legacy/**"]
# Packages that every other is expected to use: never reported for their many dependents.
prelude_packages = ["internal/log"]

[thresholds]
# A package with more than these is reported. These are the defaults.
max_dependencies = 30
max_dependents = 20
```

- A pattern starts at the directory of the file. `*` stays inside one element of the path, and `**`
  matches any number of them: `internal/pricing/**` is that package and all that is below it.
- The volatility of a package comes from its subdomain, then from `[volatility]`, then from the
  commits of the last six months.
- A file that came from another directory in these months with its text, or with nine in ten of its lines, brings
  the commits that it had there, which count for both packages. Where the commits decide and that gives the
  package another volatility, a note says so. Another one says where the commits of files that may be the same,
  and that are not counted, would do it. Some moves are not followed, and no note tells them.
- A key that the tool does not know is an error, and a pattern that selects nothing is told in the
  report.
- Declare what the business is, and not what makes the grade better. A grade that was arranged tells
  nobody anything.

The nearest file from the analyzed directory upward is read, and `--config FILE` names another. The
patterns start at the directory of the file that is read, so of one that a shell writes in a pipe, as
`--config <(…)`, the thresholds apply and the patterns select nothing.
[ADR-004](docs/decisions/ADR-004-configuration-file.md) has the rest.

### Rules that packages share

Two packages may keep the same rule with no reference between them, as the unit of a price or the order
of two calls. `.coupling-context.toml` declares such rules for whoever reviews a change:

<!-- declared rules -->
```toml
version = 1

[[rules]]
id = "price-in-cents"
packages = ["internal/pricing/**", "internal/report"]
description = "Every price is a whole number of cents"
# How the rule is verified, for a person: the command neither reads nor runs it. It may be left out.
verification = ["go test ./internal/pricing"]
```

- Only `--changed-since` and `--agent` read the file: the nearest one from the analyzed directory upward, or
  the one of `--context FILE`.
- Each rule of a package with a declaration that changed, or of the package of `--focus`, is told with
  its id, its file and the other packages that share it. A package of which a Go file changed and was not
  compared, as generated code, is told in a list of its own, with the reason. A rule that names no
  verification is told with a question: which check would catch a break of it.
- The rules are those of the file as it is now, and the review says when the file itself changed. A text
  of more than 500 characters is cut there, and `--json` has it whole.
- Of the context file of `cargo-coupling`, only `[[rules]]`, `[[decisions]]` and `[[components]]` are read, with
  `packages` in the place of `modules`. Any other section is an error that says so.
- It is what a person declares, and is told apart from what was found in the code. It is no coupling and
  changes no issue, no severity, no score, no grade and no gate.
- The patterns are those of `.coupling.toml`. One that selects nothing is told among what was not
  analyzed, and a key that the tool does not know, a repeated id or an empty text is an error.

### Decisions that a change may bring back

A decision rests on something, and a change may take it away. The same file records the decisions with what
brings each back to who reviews:

<!-- declared decisions -->
```toml
version = 1

[[decisions]]
id = "price-in-two-places"
packages = ["internal/pricing/**", "internal/report"]
reason = "Both trust boundaries must validate the price"
# What brings it back: one of these four, or more.
review_on = ["changed", "new-issue", "worsened-issue", "cross-team"]
# For a person: the command shows them, and reads nothing that they point to. Both may be left out.
rejected_options = ["Validate it only in the report: the API would trust its caller"]
evidence = ["docs/incidents/price.md"]
```

- `changed` is for a package with a declaration that is not as it was. `new-issue` and `worsened-issue` are
  for the issues of the review about one of the packages, also the Low ones: they are those that
  `--baseline` tells, and nothing is judged again. `cross-team` is for a changed name that files of other
  owners use, as the next section tells, when the name or the use is of one of the packages.
- `--changed-since` answers for each decision with a package that changed or may have changed, or with a
  trigger that fired: to review, not known or kept. The others are counted, and never called kept.
  Below the count are those of which a trigger could not be checked, with the reason and, where a person can end
  it, with what does.
- An answer is not known when a changed file was not compared, as generated code, when the history is
  incomplete, as in a shallow clone, when code could not be read whole, or when a pattern selects nothing. A
  changed file that is not Go counts too, where the patterns select its directory: a decision may rest on
  anything there, as a schema or a `README.md`. The file of the decisions itself does not count: the review says
  when it changed. A file that is not Go touches no rule, which is about what packages share in their code. The
  files of the tests, and those below `testdata`, count for neither.
- An issue has two ends, so a changed file that the analysis does not read, as one behind a build tag, leaves
  not known the issues of its own package and those of the packages that it imports, or that a `//go:linkname`
  of it names. So does a file that git ignores: no revision has it to compare with, so the decision on its package
  is not known in any review, until the file is in git or the decision has no such package. The issues of a package
  that was removed or moved are not known either, as an issue of where it went is not looked for.
- Code that was read and of which not every reference is known, as that of a package with errors of types, leaves
  not known only the decisions on the packages that it may reach: its own, those that use it, and those that any
  of these uses, however many steps away. Code that was not read at all may use any package, so it leaves them all
  not known, and so does a name that nothing that was read declares, as that of a generated file that is not in the
  checkout: make such files before the review.
- A package with files that may have come from another directory, whose volatility would be another with the commits
  that they had there and that are not counted, leaves not known the issues of its own decisions and of those on the packages with a coupling to
  it, until you declare its subdomain. An issue told as new that a package which is no more may have had leaves
  `worsened-issue` not known, for the packages of that issue.
- `cross-team` is not known where the owners of a use are not, and where a file that nobody looked into, as generated
  code or a file behind a build tag, may have such a use: one that imports a package with a changed name and whose
  owners are others, or one that changed, in the packages of the decision or in those that they use. A use through a
  type from outside the project, as `store.T` in `atomic.Pointer[store.T]`, is never found, which the decision says.
- With `--focus`, the decisions about the package come with no answer, as nothing changed yet.
- A decision excuses nothing. It hides no issue and changes no severity, no score, no grade and no gate.

### Owners of the code that a change reaches

A review reads the owners of the files from the first of `.github/CODEOWNERS`, `CODEOWNERS` and
`docs/CODEOWNERS` that the repository has, as GitHub does, and says where a change crosses to code of others. It
needs no configuration. The context file may name other owners for some packages:

<!-- declared owners -->
```toml
version = 1

[[components]]
name = "pricing"
packages = ["internal/pricing/**"]
# The owners of these packages, whatever CODEOWNERS says: @user, @organization/team or an email.
owners = ["@acme/pricing"]
```

- For each package, the review tells the changed names that files of other owners use, with the owners of both sides.
  The names that cross to the same owners are in one line, and `--json` has each apart. At the top it tells once
  who owns code that uses a changed name, and no changed file: those who may not know of it.
- The owners are of files, and a package may have more than one. The last pattern that matches a file decides,
  and a line with a pattern and no owner leaves its files with none. Two files with one owner in common are
  of the same, as GitHub asks for the approval of one.
- A file is of the same owners, of others, of nobody, or it is not known. It is not known when the project has no
  such file, when it could not be read, and when the file may be under a line in a form that is not read: `!`, `[ ]`
  and `\#`, which GitHub does not read either. Each such line is told with its number.
- The owners are those of the files as they are in the checkout, and the review says when the change has CODEOWNERS,
  or the context file, too. GitHub takes the one of the branch that a pull request goes to.
- The first component that selects a package decides. Of a component of `cargo-coupling`, a key that this command
  does not follow, as `business_value`, is an error that names it.
- It is what a person declares. A use of others is no coupling by itself and no issue, and changes no severity, no
  score, no grade and no gate. Nobody is looked up, and no network is used.

## How it judges

The unit is the package. A coupling is what one package refers to in another, and it has three
dimensions:

- **Strength**, what one knows of the other. *Contract*: what it calls or names. *Model*: the shape of
  its data, as the fields of a struct. *Functional*: a state that both change, as a variable that one
  writes in the other. *Intrusive*: what was never offered, reached with `go:linkname` or `unsafe`. The
  last two are strong.
- **Distance**, where they are. Packages above, below or beside each other are near, and any other two
  are far.
- **Volatility**, how often the other changes: what the project declares, or else its commits.

A strong coupling is fine between neighbours, and far apart when the other hardly changes. A strong,
far and volatile one is an issue, because a change of one side keeps reaching the other. So are a very
large package, and one with very many dependencies or dependents, when they keep changing: the
same count in a package that is stable is Low. So is a package that is large only by its types and has
few functions, few methods and little code of its own, as the types of an API: it is told as a
vocabulary. The rules and the reason for each are in the decisions on
[the dimensions](docs/decisions/ADR-003-unit-and-dimensions-in-go.md),
[the strength](docs/decisions/ADR-007-strength-of-a-reference-in-go.md) and
[the issues](docs/decisions/ADR-005-issues-and-thresholds-for-packages.md).

Test files are in none of this, and neither is a package that is wholly test support: one that no code
of the product imports, and of which each file that is no test has a declaration that takes a type of a
test, as `testing.T` or `testing.TB`, by a parameter, a result or a field. One file with none, or that
was not read, makes the package one of the product, and so does one import of it from there. Code that
only asks `testing.Testing()` is of the product, and another library for tests, as testify, is no sign.
Where code of the project was not read, it may import any package: none is taken as test support then,
and a note says which would be. The same holds where a `go.work` or a `go.mod` there names, by a `use`
or a `replace`, a directory outside the analyzed one, whether it is there or not. A note names the first
five of these packages, and `--json` has each one, as it has for every note that is cut.

## What it does not see, and what a finding is not

**A finding is a place to look, and no proof of a defect.** Keeping the code as it is can be the right
answer. And a report with no issue says that none was found in what was read, not that there is none.

No run sees these, and every output says so; `--blind-spots` describes each:

- what happens only when the program runs: the order of calls, their timing, values that have to agree;
- a rule that is written twice, with no reference between the two places;
- the teams that own the packages, and what is deployed together;
- things that sit together and have little to do with each other;
- what goes through reflection, `cgo` or assembly, and a type that satisfies an interface of another
  package;
- whether a struct is the model of your domain or only the options of a function: both read as Model;
- a variable written through its address, and a change of behaviour behind the same declaration;
- files for a platform other than linux/amd64, and what only tests, the packages that support them or
  generated files depend on.

The packages outside the project are not read either, so 0.3% to 2.4% of the references between its own
packages were missed on the projects below, and none was attributed wrongly
([ADR-006](docs/decisions/ADR-006-reading-a-go-project.md)).

**How often a finding was true.** The rules were measured on eleven Go projects — Helm, Jaeger,
Grafana, etcd, Prometheus, the GitHub CLI, containerd, traefik, hugo, gitea and a smaller one — and
the verdicts are of coding agents that read the code, not of the maintainers of those projects, so
take them as a sign of what to expect and not as a rate for your project:

| What | What was read | What the tool does with it |
|---|---|---|
| High issues | Three readers read 117 High and Medium issues, and 11 got no agreed verdict; of the 24 High that did, 17 were judged true | They count for the grade and the ratchet: read them first |
| Medium issues | Of the 82 with an agreed verdict, 33 were judged true | They count for the grade by their share of the couplings: a place to look, not a verdict |
| Hidden Coupling: files of two packages that change together, with no reference between them, nor an import at the commits that count | Of 46, 36 could be decided, and with the best rule that was tried 16 of them were true | A diagnostic: it is listed, and counts for no grade and no gate |
| A module outside the project that many packages use | 4 of 58 were judged a problem | `--deps` lists them and flags none |
| A weak coupling between neighbouring packages | None of 20 was a problem to report | It is no issue |

The decisions give no such count for the Low issues, and the counts above are from before two rules
that the readings led to: a package of types with little code, and one that only supports tests, no
longer count. Strong references are rare in Go, 28 of 157,426 in the first four of those projects, so most of
what you will see is about large packages, packages with many dependencies or dependents, and files that
change together. The numbers come from
[ADR-005](docs/decisions/ADR-005-issues-and-thresholds-for-packages.md),
[ADR-003](docs/decisions/ADR-003-unit-and-dimensions-in-go.md) and
[ADR-007](docs/decisions/ADR-007-strength-of-a-reference-in-go.md), which also say what was tried
and rejected.

## Credit and licence

This is a fork of [cargo-coupling](https://github.com/nwiizo/cargo-coupling), by nwiizo. The commands,
the outputs and the way of scoring were ported from it; what counts as strong, the findings and their
thresholds were decided again for Go, with the package as the unit, in
[the decisions](docs/decisions). The model is Vlad Khononov's, and mistakes in applying it are of this
tool.

Under the MIT licence, with the copyright of the original: [LICENSE](LICENSE). The binary carries, for
the web panel, [dagre](https://github.com/dagrejs/dagre), by Chris Pettitt, under
[its own MIT licence](internal/web/pages/lib/dagre.LICENSE.txt). The licences of the Go modules that it is
built with are in [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES). Who changes the tool starts at
[AGENTS.md](AGENTS.md).
