# ADR-002 — The command, the layout of the module and its checks

**Date:** 2026-12-23
**Status:** Accepted — revised in place on 2026-12-24: which git commands are used and what they ask of git, the release check, and the finding of SonarQube about the `PATH`; and what the command prints is one thing at a time, by one table of its flags. Revised again with bugs 90 and 99 and story 95: the oldest git that is supported and the job that tests with it, what keeps git from writing while it reads an index, and the linters of the workflows and of the scripts. Revised again on 2026-12-25 with bugs 103, 104, 113 and 114: a name that cannot be read is quoted in every output, where a directory is in its repository is asked of git, one script runs the tests with their limit of time, and no value of an option is the name of a program for an older git. Revised again with story 105: the check lints every script and every composite action that git has, and a rule of a linter is turned off only with its reason beside it. Revised again with the second turn of bug 113 and with bug 104 seen on Windows: the limit of the tests, the tests below a link, and the name that git gives for a directory below a junction. Revised again on 2026-12-25: an error names the analyzed directory by its full path when the person wrote a dot, and a test classes every flag by what it asks of git.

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
  `golangci-lint` and the tests, which write the coverage profile `coverage/go.out`. One script runs
  the tests, `scripts/run-tests.sh`, for the check, for the workflow and for the job of the oldest
  git, so that their limit of time is written once: 15 minutes for each package, where `go test`
  gives ten and two packages had grown past them on Windows, with no test that hangs (bug 113); the
  limit was 20 minutes until the tests started fewer programs, and is now twice what the slowest
  package took on Windows. `mise run check` runs every test with the temporary directory below a
  symbolic link, as macOS and Windows have it, and the check with the oldest git runs them without:
  three tests failed on those two systems alone because git gives a directory by its resolved name.
  They also run with the setting of the runners of the workflow, which trust every directory —
  `safe.directory` is `*` in the configuration of the system on Linux and on Windows, and in that of
  the person on macOS — and `mise run newest-git-check` runs them with a git of the version of the
  runners, 2.56, in a container with no network: a test that needs git to refuse a repository undoes
  what the machine trusts, and asks git whether it refuses (bug 126). As first written such tests
  rested on a variable of git alone, passed on a machine that trusts nothing, and failed on the
  three systems of the workflow. And `mise run windows-git-check` runs the tests of the packages
  that start git with the settings that the git of Windows gives as it is installed —
  `core.autocrlf` is true, so a checkout ends the lines of a text with "\r\n", and each repository
  that it makes has `core.symlinks` as false, so a link is a file with where it leads — on this
  system, by a stand-in for git with a configuration of its own, and with no Docker: two batches of
  joins in a row went red on Windows alone, each for tests that rested on one of the two settings
  and that no other check ran so (bug 147). It cannot show the system itself, which only the
  workflow has: the paths with "\", the names that Windows refuses, and the time of its machines.
  The scripts that read what the tests print read it in the language C, and a test puts each tool of
  the shell behind a stand-in that refuses any other: the `awk` of macOS stops at a byte that is not
  UTF-8, and a `grep` leaves its line out without a word. A test that makes a file or a directory
  with a name that some system cannot have asks `internal/nametest` which names its system takes,
  and says what it leaves out; nothing fails yet when a new test does not ask (bug 128, the third
  push that failed on macOS or on Windows alone on such a name). It prints the tests that were
  skipped, the time of each package and the 30 slowest tests, also when a package runs out of time.
- `mise.toml` pins the versions of the tools that are not Go itself.
- The check also lints the workflows and the scripts, with `actionlint` 1.7.12, `shellcheck` 0.12.0
  at its lowest level, `style`, and `zizmor` 1.33.1, which runs offline so that a commit has the
  same answer on every day. They are tools of the `lint` task alone, so no other task installs them.
  The check lints what runs with no compiler that reads it (story 105): the files are those that git
  has, and the new ones that it does not ignore — each shell script, by its name or by a first line
  that names a shell; the workflows; and the composite actions. `actionlint` reads no steps of an
  action, so it is given each one as a workflow that is called with its inputs, by `yq` 4.55.1, and
  `zizmor` reads the actions too and fails on one that it cannot read. A step whose shell is not
  `bash` or `sh` by that name, nor a known other language, is refused, since no linter reads it, and
  a link is read as what it leads to: the review of round 18 passed `shell: /bin/bash {0}` and a
  configuration of a linter behind a link. Not read: a step with no `shell` in a job on Windows.
  What turns a rule of these linters off, in a script, in a workflow, in an action or in a
  configuration, has its reason beside it, or the check fails. Which comments turn a rule off is not
  guessed: each linter that finds nothing runs again where it does not see those that have no reason
  beside them, and what it finds then is refused. Each value in the settings of `zizmor` and
  `actionlint` has a reason; a `.shellcheckrc`, and settings that git ignores, are refused. A script
  is known by its name or its first line, and one whose first line names a program that is not known
  is refused, not passed over. A test puts in one mistake of each kind and wants it told, as a
  linter that reads nothing finds nothing. The jobs of a release take no cache and no artifact of
  another run: `zizmor` refuses the caches that it knows, and the one of
  `docker/setup-buildx-action`, on by default, is turned off by hand. Not read: a script inside
  another one, as what a heredoc writes; the commands in `mise.toml` and in the `Dockerfile`; and a
  rule that is turned off by a flag or by a variable of the environment. Not told: whether the words
  of a reason say anything, and a script that nothing names as one. The jobs of the release use no
  cache, because a workflow that publishes should take nothing that another run left (story 95).
- GitHub Actions runs the check on Linux for every pull request and every push to `master`, builds
  and tests on macOS on Intel and on Windows, and runs the SonarQube Cloud scan (organization
  `br-arruda`, region `us`), which waits for the quality gate. The actions are pinned by commit.
  macOS is tested on Intel and not on arm64 since 2026-12-24, because GitHub had no arm64 runner
  free and cancelled the jobs, which marked every run as failed; it goes back to `macos-latest`
  when those jobs start again, and before the fall of 2027, when GitHub ends its support of macOS
  on Intel. Until then the binary for macOS on arm64 is built and not tested.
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
  and to fetch nothing. No command starts a program that the repository names: the daemon that
  watches the files and every transport are closed for all of them, the commits that start alike
  are named with `rev-list` and not with `log`, which would start the program that checks
  signatures, and every filter of the attributes is turned off for the commands that look at the
  files (`status`, `diff-index`, `hash-object`), because the one of Git LFS writes in the
  repository. Where only a filter would tell whether a file changed, the review says that it is
  not known; a file under Git LFS is known by the checksum in its pointer, and a Go file is
  compared by its own text. A filter with "=" in its name cannot be turned off, and ends the
  command with an error (bug 83).
- Git can write while it only reads, when it reads the index. For a sparse index it writes the lists
  of the directories among the objects, or renews the dates of those that it has; for a split one it
  renews the date of the shared part; and a full one it may make sparse in memory, with the same
  effect. The commands used here that read the index are `check-attr`, `check-ignore`, `diff-index`,
  `diff-tree`, `ls-files` and `status`, and `rev-parse` and `cat-file` do so for a name that starts
  with ":", which is refused. Those six read a whole copy of a sparse or split index, kept in the
  temporary directory while the command runs, and `index.sparse` is off for every command. Every
  other command is given no index, so one that is added later and reads it fails, and does not
  write. The commands that decide what a sparse checkout leaves out before git 2.41 (`update-index`,
  `sparse-checkout reapply`, `ls-files`) work on an index of their own in the temporary directory.
  The others that are used (`cat-file`, `config`, `for-each-ref`, `hash-object` without `-w`,
  `ls-tree`, `merge-base`, `rev-list`, `sparse-checkout check-rules`, `version`) read no index. The
  copy is made by code of the tool that reads and writes the format of the index, and an index in a
  form that it does not know ends what needs it with an error, never with a guess. The checksum of
  an index is not looked at, as git does not look at it when it reads; only `git fsck` does. That of
  the shared part of a split index is its name, and one that differs is refused, as git refuses it.
  So is a split index with no name for its shared part, as `index.skipHash` leaves it, which git
  reads as if it had only what changed. The copy has a checksum that holds (bug 99). The tests that
  try each form of the index run one flag of each kind and not every flag, to fit the time of the
  tests on Windows; a test classes every flag by what it asks of git, read in the trace that git
  itself writes, and fails when a flag is in no class, so that a new flag cannot be left out of them
  (bug 113).
- What the tool writes outside the repository is in one directory of the run, `golang-coupling-*` in
  the temporary directory, readable by its owner only and there only while it has something: the
  copy of a revision, the copy of an index, and the index apart of a sparse checkout before git
  2.41. One place removes it, at the normal end or on a signal that can be heard: on Unix SIGHUP,
  SIGINT, SIGQUIT, SIGABRT and SIGTERM; on Windows Ctrl+C, Ctrl+Break, a closed terminal and the end
  of the session. It is removed before the answer is written, and a command that a signal ended
  gives no answer. A command that a signal ends first ends each git that it started: it starts no
  other, asks each to end, waits for a second, has the system end those that are left, and waits for
  two more. Then it removes the directory, which it tries for about a second, as on Windows an open
  file cannot be removed, and exits with the code of the signal. A git that is still there after
  that is left, so the command does not hang on it. The program that opens the browser is not ended
  (bug 123): as first written the removal did not wait for a git that still ran, and one was still
  there after the exit in 45 of 220 runs. Git may end of the signal before the command has heard it,
  so after a git that such a signal ended the command waits up to a second for its own, and then
  exits with the code of that signal and writes nothing: as first written it took the end of git for
  an answer, and in 12 of 9,984 runs that the signal reached it exited 1, in five of them saying
  that the revision was not that of a commit; none of 9,987 does after the correction. When the
  command has no signal of its own after that second, the end of git is a failure of git as any
  other: a revision that was asked for is refused with git's words, and a report goes on with no
  history and a note that says so. Only the program that was started is ended: where the `git` of
  the `PATH` is a script that starts the real one without `exec`, a signal to the command alone
  leaves that one to end by itself. What Windows gives for a git ended by Ctrl+C was read and not
  run. SIGKILL and a loss of power leave the directory behind, and no later run removes it. As first
  written, the copy of an index was removed only at the normal end, and the review of round 14 saw
  it stay in 22 of 72 interrupted runs (bug 99).
- The only other program is the one that opens the browser for `--web`, the opener of the system,
  started in one place and never with `--no-open` (ADR-009). A test fails when a third place starts
  a program.
- The monitor of the file system is turned off with `core.fsmonitor=` and no value, for every git:
  before 2.36 any value is the name of a program to start. Until bug 114 the tool passed `false`, so
  with a git before 2.36 it started the program named `false` of the `PATH`, and the sentence that
  only two programs are started was untrue for it. What else the tool passes was read in the
  documentation of git 2.34 and means there what it means now, or is not known there and has another
  way; the list is below.
- The history is read with the plumbing commands of git (`rev-parse`, `rev-list`, `diff-tree`), whose
  output does not follow the settings of a person, and never by the words of a message of git, which
  change with its version and its language.
- Where the analyzed directory is in its repository is asked of git, and not taken from two absolute
  paths: git and Go may write the same directory in two ways, as behind a junction or a drive made
  by `subst` on Windows (bug 104). The name that git gives is used where Go keeps it as it is,
  because Go resolves nothing that is below a junction: with the junction as the root of the
  repository no package was found in the history, and a directory below a junction was refused
  outright. An error about the analyzed directory names it as the person wrote it, and gives its
  full path when they wrote a dot or nothing; an error about a file in it gives the full path of the
  file.
- A name with a character that a person cannot read as it is — a control character, one that is not
  seen, one that turns the text around — is shown as Go quotes it in every text and error of the
  command, and the words that the tool passes on from git, from the system and from its libraries
  are escaped the same way. A letter that Go takes in a name and that shows nothing, as U+3164, is
  written by its number, which Go does not do. One package has the rule, `internal/legible` (bug
  103). Each place quotes the names that it writes. After it, every text for a person goes through
  one function, `writeText`, that writes by number what a place forgot. It cannot know a line break
  of a name from one of the text, so it is a net and does not replace the quoting. A document has
  the name itself, escaped as JSON does. JSON has only characters, so a byte of a name that is not
  UTF-8 is given as U+FFFD, and two names that differ only in such bytes read the same there. A text
  shows the bytes. The report is Markdown, so a name is also written there so that a reader of
  Markdown takes it whole: as code, between more backquotes than it has together; with `\|` for a
  `|` in a cell of a table, in code and outside; and escaped in a sentence and in a note where it
  would start a link, an emphasis or a tag. A test wants each row of every table of the report to
  have as many cells as its header, for 45 names of that kind. Not escaped: what only one reader
  takes, as `$a$` for a formula. And a name that already has `\|`, in a cell of a table, is still
  split by one parser of Markdown though another takes it whole; the page of the panel reads the
  document and not the Markdown, and is right for both (stories 79 and 81).
- The oldest git that is supported is 2.34, the one of Ubuntu 22.04. A job of the workflow runs
  every test with it, in a container, and `mise run oldest-git-check` does the same on a machine
  with Docker. With an older one no history and no revision is read: an analysis goes on and says
  which git it found and which it needs, with the history told as not read, and what needs a
  revision ends with the same words and the exit code 1. Such a git is still asked where the
  repository is and what its checkout leaves out (`rev-parse` and `ls-files`, and `cat-file` for a
  sparse index), because without that the code that is left out would look as if nobody had it; git
  2.30.6 answers it rightly. A version that cannot be read is taken as supported. As first written
  here, the oldest git that was tried was 2.30, by hand, where twelve tests failed and nothing of
  the repository ran them (bug 90).
- `git` is found through the `PATH` of the person, as the `go` command finds it. SonarQube reports that
  as a vulnerability (`go:S4036`); the finding is accepted where it is raised, with a `NOSONAR`
  comment that says why: an absolute path would not work on every system, the `PATH` is the person's
  own, and since Go 1.19 `os/exec` refuses a program found in the current directory.

**What the tool passes to git (bug 114).** Every call of git in the tests of the four packages that
use it was recorded, 25,415 calls, and those of the tool were told from those of the tests; each
option and setting was then looked up in the documentation of the tag `v2.34.1`, and the text of the
options of the tool was compared with that of 2.53.0, with no difference that changes what the tool
asks for.

| To | Options | Read in |
|---|---|---|
| every command | `-c core.fsmonitor=`, `-c index.sparse=false` | `git-config`, and a run |
| commands on the files | `-c filter.<name>.clean=`, `.smudge=`, `.process=`, `.required=false` | `gitattributes` |
| the index apart | `--work-tree`, `-c core.hooksPath`, `-c core.splitIndex=false`, `-c core.sparseCheckoutCone=false` | `git`, `git-config` |
| `cat-file` | `--batch`, `--batch-check`, `-e` | its page |
| `check-attr`, `check-ignore` | `--stdin`, `-z` | their pages |
| `config` | `--get-regexp`, `--name-only`, `--null`, `--type=bool` | its page |
| `diff-index` | `--ignore-submodules=dirty`, `-z` | its page |
| `diff-tree` | `--name-only`, `--raw`, `--root`, `--stdin`, `-r`, `-z` | its page |
| `for-each-ref` | `--format` with `lstrip` | its page |
| `hash-object` | `--stdin-paths` | its page |
| `ls-files` | `--exclude-standard`, `--full-name`, `--others`, `--stage`, `-t`, `-z` | its page |
| `ls-tree` | `--full-tree`, `-r`, `-z` | its page |
| `rev-list` | `--filter=blob:none`, `--first-parent`, `--format`, `--missing=print`, `--no-walk`, `--objects`, `--parents`, `--stdin`, `--timestamp` | its page |
| `rev-parse` | `--absolute-git-dir`, `--disambiguate`, `--git-dir`, `--is-shallow-repository`, `--quiet`, `--show-object-format`, `--show-prefix`, `--show-toplevel`, `--verify` | its page |
| `status` | `--ignore-submodules=all`, `--no-renames`, `--porcelain`, `--untracked-files=all`, `-z` | its page |
| `update-index` | `--index-info`, `-z` | its page |
| `merge-base`, `version`, `sparse-checkout reapply` | none | |
| by the environment | `GIT_ALLOW_PROTOCOL`, `GIT_OPTIONAL_LOCKS`, `GIT_INDEX_FILE` | `git` |

Not known to git 2.34: `GIT_NO_LAZY_FETCH` is not in its sources, which ignore it, and
`GIT_ALLOW_PROTOCOL=none` stops the fetch by itself, as a run answered "transport 'file' not
allowed"; and `sparse-checkout check-rules -z` ends there with the code 129, and the tool then uses
the index apart. With `core.fsmonitor=false`, 2.34.1 started the program named `false`; with the
empty value, `status`, `ls-files` and `diff-index` started none. The same reading found one mistake
of the tests: `sparse-checkout set --no-cone`, which 2.34.1 does not know for `set` and takes as one
more pattern with the exit code 0, in five tests that now give it to `init`.

## Alternatives considered

- `git --attr-source` with an empty tree, to turn the filters off — rejected: it needs git 2.40,
  leaves the attributes of `.git/info` in force, and would lose the conversion of the ends of
  lines, which git does by itself and which a file that did not change depends on.
- A directory of objects of the tool's own, with that of the repository as an alternate, so that
  what git writes while it reads an index goes there — rejected: git still renews the dates of the
  objects in the alternate.
- `git ls-files --sparse`, which reads a sparse index without filling it — rejected: git 2.34 does
  not have it, it writes too when a file is there against the rules of the checkout, and the other
  commands that read the index would still write.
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
