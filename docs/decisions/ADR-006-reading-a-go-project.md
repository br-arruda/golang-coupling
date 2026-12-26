# ADR-006 — How a Go project is read: types from source, with nothing compiled

**Date:** 2026-12-24
**Status:** Accepted — revised in place on 2026-12-24, after its review and story 12: the person chooses the reading of the packages outside the project, and a package belongs to the nearest module at or above it. Revised again after bug 91: a module of another repository below the analyzed one is of the project only where the build takes it from there. Revised again with bug 98: a generic type that grows with no end is found before the check, so that the reading ends. Revised again on 2026-12-25 with bugs 94, 101 and 102: a package below `testdata` that a read file imports is read, a `replace` names a directory in every form that Go takes, and each repository below the root is asked for its own sparse checkout. Revised again with bug 109: a package is read whole by the files that some choice of tags builds for the platform of the analysis. Revised again with story 120: a package that is wholly test support is set apart before the reading. Revised again with bug 94: a package that was not read, of a module that two importers put in different directories, is as volatile as the most volatile of these places. Revised again on 2026-12-26 with bug 150: the parser of the go command says whether a `go.mod` or a `go.work` parses, and a `replace` decides also with no requirement.

## Context

A coupling is a reference of a package to something another package declares (ADR-003), and its
strength depends on what that something is: a field, a method, a variable (ADR-007). Telling them
apart needs the types of Go, not only its syntax.

Spike 1 (2026-12-23 and 24) measured seven ways of reading Helm, Jaeger, Grafana and
`xp-mcp-server`, and took the reading of the Go toolchain as the reference:

- **With the toolchain** (`golang.org/x/tools/go/packages`, the dependencies from export data) every
  reference is found, and the first run compiles everything: 5 minutes for Helm, 21 for Grafana, with
  up to 6.1 GB of temporary space and a build cache of 6.2 GB. One month back in the history of Helm
  costs 97 seconds more, because what changed in the dependencies is compiled again. It fails as a
  whole when the project asks for a newer Go than the machine has, and a tool built with an older Go
  marks every package of a newer project as unsound.
- **From source, with the go command only listing the packages** (`go list -deps -json`, then
  `go/parser` and `go/types` over everything, without the function bodies outside the project): the
  same references as the toolchain, in 18 seconds for Helm and 27 for Jaeger with nothing built, and
  up to 2.7 GB of memory on Grafana. It needs the go command and the modules downloaded.
- **From source, with no program run** (the packages of the project type-checked, every other package
  an empty stub): 97.6% to 99.7% of the references between packages of the project, none attributed
  wrongly, in 0.3 to 3.2 seconds and at most 645 MB. What it misses passes through a type of another
  module.
- **Syntax only:** 43% to 60%. Every `pkg.Name` is found; no field read, field write or method call.

The spike also showed that a package whose files are all excluded by build constraints disappears
from what the go command lists, with no error, so a tool that declares what it did not read has to
walk the directories itself whatever reads the types.

The vision asks for a command a person installs with one line and turns on in the check of a pull
request, and for the history of the grade over several revisions.

## Decision

**The tool finds the packages itself, by walking the analyzed directory.**

- The packages of the project are those at or below the analyzed directory, and each belongs to the
  module of the nearest `go.mod` at or above its own directory. The modules of the project are those
  that hold one of them. When one has its `go.mod` above the analyzed directory, only its packages
  at or below the directory are read, and the report says that the rest was not. A package is told
  from another that has its import path by the directory of its module, written in brackets after
  the module path, as `ex.com/m(a)/deep/x/state`, in every output; where no path is shared nothing
  changes. An import is of the importer's own module first, when that module has the package, then
  of the one that a `go.work`, a `replace` or a `require` names; where none decides, the project is
  read once for each candidate, the import has the couplings of each and counts as one, the worst,
  and a note names the packages. Where nothing in the analyzed directory decides, an import is
  undecided among all the modules of the project with that path, whatever each lacks, since only a
  `go.work` or a `replace` that is not there says which is meant. While one of them lacks the
  package the grade is no A, and a note names the modules. The worst is taken once for each module
  that imports, as one `replace` there would decide for all its imports: for the couplings, the
  grade, the gates and `--hotspots`. The lists keep each issue, so they may be longer than the
  count; and in a comparison an issue of such an import fails no gate when the import already had
  one as severe, and is told among those that are new or worse with no failure (bug 138). As first
  corrected a module that lacked the package was no candidate, and the review of round 23 found a
  project whose package is generated and not there, beside a second module with the path of the
  first, told A with no note where it was B with two; and the issues of an undecided import were
  counted once for each candidate, so that a project was told D where either `replace` gives C. And
  a `require` of that path by a version decided the import for the published one, so that the same
  project was an A beside a note that a package of the checkout was not in it, as the review of
  round 25 found: a required version does not say which of two modules an import is of, and the
  import is undecided all the same. As first written the model kept one package for each import
  path, the last one read, so a second module with the path of the first took a High issue out and
  raised a grade from D to B (bug 130). In a search of 1,000 projects with such a module added, an
  issue of the first was lost in 687 before and in none after; with the import undecided in 743 of
  them, no letter is better than with the module under another path, nor worse than the worst that a
  `replace` gives. In 1,000 more, half of them with a `require` line in the importer, one letter is
  better than with a `replace`: its code imports a package that neither module has, which the
  published version gives, as it does where the path has one module. What still changes when such a
  module comes or goes: the identifier of an issue in `--json`, and the import paths of the root
  module, which gain `(.)`; a comparison pairs the issues by directory.
- A `replace` in the `go.work` or the `go.mod` decides also when the module that imports does not
  require what it replaces: Go then names that module and says that only the requirement is lacking
  (bug 150).
- `vendor`, `testdata` and the directories whose name starts with `.` or `_` are not walked, and a
  symbolic link to a directory is never followed, as for the go command. A package is read whole
  when every file that some choice of tags builds for the platform of the analysis was read (bug
  109): the system, the architecture, `cgo`, the compiler and the version of Go are fixed, and every
  other tag is free, that of an experiment that Go does not turn on by itself too, since
  `GOEXPERIMENT` sets it for the same platform; `boringcrypto` is told as
  `goexperiment.boringcrypto`, the only name that a build takes. With the platform come the tags
  that Go sets by itself for it: the level `amd64.v1` and the experiments that are on by default in
  the Go of `go.mod`. They are a list in the code that a test compares with the go command, because
  what `go/build` gives follows the environment of the machine; that test needs a `go` command, and
  fails when the Go that runs it sets other tags, so the list is changed with the Go of `go.mod`. An
  experiment that is on is one that a build may turn off, so a file that needs it off is told with
  `!goexperiment.x` and its package is not read whole, but for `regabiargs` and `regabiwrappers`,
  which amd64 always has. Where the Go of a project turns on other experiments, the files read are
  still those that the Go of the tool builds, as with the release tags. As first written none of
  these tags was set, and a file that Go builds was left out, with the names in it told as not found
  (bug 127). The name of a file and its constraint must both allow it, and which tags a file has is
  what `go/build` says that it read, so a byte order mark or a comment before the constraint changes
  nothing. A file that no choice builds cannot declare what the built code uses, or that code would
  not compile; what it uses, and what changed in what it declares, stays unknown, and a note says
  so. More than eight free tags, or a constraint that cannot be read, count as a file that may be
  built. A file that only a tag leaves out is told apart from one for another platform, with the
  fewest tags that build it. A package that is wholly test support (ADR-005) is found and then set
  apart before the reading, so its references, declarations and errors are not read. It is decided
  for each side of a comparison, and again each time a package below `testdata` is taken. The
  history takes a package of test support as it takes test files: a commit that changes only such
  files is not counted, their directories do not make a commit wide, and they are in no pair of
  files that changed together; they do count for the 50 files above which a commit ties nothing, as
  test files do and what is under `vendor` does not. Which packages are test support is known as of
  the analysis, so one that is gone since, or that is outside of the analyzed directory, counts as
  one of the product. As first written they counted as the product: on Grafana three commits were
  wide by them, one of them a sweep of test helpers, and 24 that changed nothing else were counted.
  A file whose name starts with `_` or `.` is in no build, so it counts for nothing in the history.
  A review compares nothing of it, and takes the packages whose tests import it as candidates. A
  package below `testdata`, or below a name that starts with `_`, is read when a file that is read
  imports it, as Go builds it then (bug 94).
- The modules above are all of the project when they are of its repository, also when one requires
  a published version of another: their code and their history are of this repository. Every other
  package is outside it, and an import path belongs to the module of the project with the longest
  path that is its prefix up to a `/`.
- A module in a repository of its own below the analyzed one — a submodule, a clone inside a clone
  or a linked working tree, each known by its `.git` entry, with no command of git — is of the
  project only where the build takes it from there: a local `replace` of a `go.mod` or of a
  `go.work`, a `use` of a `go.work`, or an import whose path falls in its directory. These three are
  read for that decision alone, also from a `go.work` above the analyzed directory in the same
  repository, and a module taken so may have others to take. A `replace` names a directory in every
  form that `modfile.IsDirectoryPath` takes, on every system, so one written as `.\lib` is a
  directory on Linux too (bug 102). A path of a `use` or of a `replace` is read with its quotes, as
  Go reads it, in a single line and in a block, and a test compares with what the go command gives:
  as first written a line was cut at its spaces first, so `use "./a b"` named a directory that is
  not there, and the note about it held the grade at B (bug 129). An empty block on one line, as
  `use ()`, ends on that line: as first written it hid the next single line of the same word, and
  the note about a directory that is not there held a grade at B too (bug 135). A `go.work` above
  the repository is not read, and the notes on code with which the project may be built say so. Any
  `use` or `replace`, in a `go.work` or a `go.mod` of the analyzed directory, that names a directory
  outside it keeps every package out of test support, and a note names the place as the file writes
  it. What is there is not asked, nor whether it is there: as corrected before, the `go.mod` of that
  directory was read to see whether it required the project back, and the review of round 23 found
  that a checkout of the part alone, which does not have it, gave B where the whole one gave D (bug
  134; the owner accepted the rule on 2026-12-25). One whose links lead back inside is not outside.
  In the eleven projects no root has such a line; of their modules, 17 have one, 116 `replace` lines
  in all. Each repository below the root is asked for what its own sparse checkout leaves out (bug
  101). A published version that a `go.mod` requires is no such sign, since the build does not take
  it from the disk. Any other such module is told in a note, is not read, and what the project uses
  of its path is outside the project. Go code there with no `go.mod` of its own belongs to the
  module above it, as for the go command. Where the analyzed directory is in no repository, every
  module below it is of the project.
- The volatility of a package of such a module that is taken is not known, since the history that is
  read is not its own: its findings are at their worst case and the grade is no A, unless the
  project declares it. When two importers put a module in different directories, a package of it
  that was not read is as volatile as the most volatile of these places, and one of which nothing is
  known is taken at its worst; the finding names the places, and a missing package is named in each
  place where a module that imports it puts it. As first written the place was the first that a map
  gave, and the severity of a write changed between two runs of the same command (bug 94). Each side
  of a comparison and each point of a series decides by its own files, with the code of the other
  repository as it is now.
- Each Go file is a source, a generated file (kept with its package, because the others refer to what
  it declares; it is no source of couplings, ADR-003), a test file, a file that does not build for the
  platform of the analysis, a file that the configuration leaves out, or a file that cannot be read.
  The last four are left out, and each is told with its reason.

**The platform of the analysis is fixed: linux/amd64 with cgo,** and the release tags of the Go that
built the tool. It is never the platform of the machine, so that the same project gives the same
answer on a laptop and in the check of a pull request (contract). A file that imports `C` is read
with the names of `C` unknown.

**The types come from the source.** Every package of the project is parsed with `go/parser` and
checked with `go/types`, in the order of their imports. Nothing is compiled, and no program is run to
read the code.

**A package outside the project is read in one of two ways, and the person chooses which.**

1. By default it is not read: an empty package stands in its place. What the code names of it
   directly (`pkg.Name`) is still a reference to it; what passes through its types is not seen. This
   is the reading that needs nothing on the machine, the one the tests of the tool run on, and the
   first to be delivered.
2. When the person asks for it, the `go` command lists the dependencies of the project, and the
   standard library and the modules are read from source too, without their function bodies: the
   reading then finds what the toolchain finds. When that cannot be done (no `go`, modules not
   downloaded, a project that asks for a newer Go) the command fails and says why. It never falls
   back in silence: what is on a machine must not change the findings of a commit (contract).

**The parser of the go command says whether a `go.mod` or a `go.work` parses (bug 150).** It is
`golang.org/x/mod/modfile`, of v0.42.0 and under a BSD licence, so the tool refuses what Go refuses.
A parser of our own was rejected, as it took the first of two `module` lines. A version that is the
name of a branch is accepted, and a directory written with `\` is accepted on every system. Of 938
real files, those of the eleven projects among them, it refuses none.

**What a project names is opened only when it is a regular file, or a link to one (bug 153).** A
project may give the name of a source file to a pipe, a socket or a device, or to a link to one. To
open a pipe waits for whoever writes in it, and the command waited for ever. Go does no better: `go
build` waits for the pipe too, and fails on a socket and on a device. A Go file that is none, or
that nobody may read, a test too, is told as one that could not be read, as Go builds no package
with it, with what follows for the grade and the gates (ADR-005); one that Go leaves out by its name
alone, as a file for another system, changes nothing. A `go.mod` below the analyzed module, or a
`go.work`, that is none is told as a module file that could not be read, and fails a gate only when
it is of the build (ADR-005). The `go.mod` of the analyzed module, and a configuration that the
command finds by itself, end the command with their names, and a prepared revision that has one is
refused. The file of `--config` is named by the person, and may be a pipe: its patterns start at its
own directory, so they match nothing and only its thresholds apply. Everything is opened by one
package, `internal/regular`, which the reading, the history, the configuration and the comparison
use. Git opens the files of its rules by itself, so a command of git that runs for two seconds is
ended when `.gitignore`, `.gitattributes` or `.gitmodules` is a pipe, the last also through a link,
and the error names the pipe; every command of git that the tool starts is in one list with what it
reads, and one that is not there counts as one that reads the files. As first corrected the commands
of the review of a change were not on that list, and it still waited for ever on a pipe named
`.gitattributes`, as the review of round 30 found. Limits: a slow but sound git is ended too when
such a pipe is where git does not read, as in an ignored directory; what is inside `.git` is not
looked at for pipes; and a program that swaps a file for a pipe between the look and the open can
still make the command wait.

**An error of types never stops a reading.** The references that were resolved are kept. A generic
type that embeds an ever larger instance of itself is refused by Go, but its type checker looks for
a missing member of it without end. The rule of Go, a cycle of instances that grows, is looked for
before the check. The embedded fields on such a cycle are read as fields with a name, so the members
that they would promote are not found, and the package is told among those with errors of types. A
type made of itself — an interface that embeds itself, a struct that holds itself, an alias of
itself — is always an error of the code, as every name on the way was found in the package, and is
told as one (bug 98). The checker of Go itself panics on some code that does not compile, as on a
generic alias among types that lead back to each other. One such shape has no mistake in it, an
alias in a cycle (go.dev/issue/78296), on which the compiler of Go 1.27.5 fails too: its package is
told as not checked whole, in a note that names it. No panic was met in the eleven projects, in the
standard library nor in the files of Go's own tests (bug 162). The panic is held at the call of the
checker and nowhere else, so a mistake of this program still ends the command. Nothing of a check
that panicked is used: it is made again, and gets as much of each declaration as it ends with. A
function keeps its body when only its signature fails, and a sound declaration stays whole beside
others that fail; as first written the body went with the signature, and a sound function lost its
body beside five types that fail, as the review of round 25 found. What fails in the body of a
function hides what that body uses through values, though not what it names. In a package with
dozens of declarations that fail only together, some sound ones may stay without their bodies, as
the runs of the check have a limit. The package is named in a note, the grade is a B at best, no
gate passes on it (ADR-005), and what the checker writes of its panic is kept off the standard
error. A file whose build constraint does not parse is told as one that could not be read, where it
was told as one that this platform does not build. As first written nothing held the panic, and one
such file in a branch gave a stack with the paths of the machine in place of a report (bug 143). A
stack that overflows, memory that runs out and a check that never ends are not held.

**Every report says what the reading left out:** the platform; the files left out, by reason; the
directories with more than one package name; the part of a module outside the analyzed directory;
and whether the packages outside the project were read, with the warning that references through
their types may be missing when they were not. And every report declares, the same on each run, what
no reading of references can show: among them, that a type satisfies an interface of another package
with no declaration that says so, so that a method added to the interface breaks code that no
reference ties to it.

## Alternatives considered

- The toolchain reading — rejected: a first run of minutes and gigabytes makes the check of a pull
  request and the history unaffordable, and it fails whole on the version of Go.
- Only the reading that asks the go command for the list of packages — kept as the second way, not
  the only one: every run and every test would need the go command and the modules, and a history
  offline would read nothing.
- The second reading whenever the `go` command is at hand, and the first otherwise — rejected in the
  review of this decision: two machines would give different findings for one commit, which is why
  the platform of the machine was rejected too.
- Syntax only — rejected: it sees no field and no method, which is where the strengths differ.
- The platform of the machine — rejected: a commit would get different findings from two people, and
  a baseline recorded on one system would not compare on another. A flag to choose another platform
  or build tags is a later story.
- Every platform at once — rejected for now: the type checker needs one consistent set of files.
- `go.work` as the definition of the project — rejected for now: only one project of the corpus has
  one, and the modules below the analyzed directory are the same set when a person analyzes the root
  of the workspace.
- Every module found on the disk below the analyzed directory as a module of the project, as first
  decided — rejected by what Jaeger measured (bug 91): at one commit it was an A with 249 packages
  with its submodule `idl` not checked out, and a B with 259 packages, 689 internal couplings and
  one more Medium issue with it checked out, though its build takes that module from a published
  version and never from the directory. A grade that depends on what else is on the disk is no
  signal of the project.

## Consequences

- A reading costs seconds and needs nothing installed, so the history over twelve revisions costs
  about as much as one reading with the toolchain cache warm.
- The loader of packages is ours to maintain; in the spike it was about 150 lines.
- With the default reading, up to 2.4% of the references between packages of a project may be
  missing (the corpus measured 0.3% to 2.4%), and a type of the project defined from a type of
  another module is not known to be a struct. None is attributed wrongly, and the report says which
  reading it used.
- A project that only builds for another platform has files left out, which the report lists; the
  person sees why a package is missing instead of a silent absence.
- Syntax newer than the Go that built the tool does not parse: a release has to be built with a
  current Go. Each module is checked by the version of its own `go.mod`, and one that asks for a
  newer Go than that has no error of types told, with a note that says so (bug 150).
- The references to packages outside the project are fewer than the real ones with the default
  reading. They count for no issue (ADR-005), only for the shares that a report shows.
