---
name: check-balance
description: Check the grade of a Go project with golang-coupling, or run a quality gate for CI. Use for quick summaries, minimum grades, or a ratchet against a baseline.
argument-hint: "[path] [gate options]"
---

# Check the balance

For a quick check, run this from the root of this repository with the requested path (default `.`),
and report the grade, its reason and what was not analyzed:

```bash
go run ./cmd/golang-coupling --summary .
```

For a gate, take the threshold or the baseline of the user:

```bash
go run ./cmd/golang-coupling --check --min-grade C .
go run ./cmd/golang-coupling --check --baseline HEAD~1 --fail-on high .
```

- Alone, `--check` asks for a grade of C or better and for no Critical issue. Each of `--min-grade`,
  `--max-critical` and `--fail-on` changes only what it names.
- With `--baseline`, it is a ratchet: it fails only on an issue that is new, or that rose, to the
  severity of `--fail-on` or above, High when it is not given. An issue that only grew within its
  severity is listed as worsened and does not fail it.
- A package that only moved brings no new issue, so it fails no ratchet. The gate lists its issues that
  are less severe now: say so with the grade, as the move may be all that raised it.
- With or without `--baseline`, a note tells the packages whose files may have come from another directory in
  the window of the history, where their volatility would be another with the commits that they had there and
  that are not counted. Say it beside a grade that passed: the grade may be that of the move, and not of the
  code. Another note tells those whose volatility counts such commits, as the files are taken for the same.
  Without `--baseline` some moves have no note, as one with other names of files or one in two commits.
- A gate with `--baseline` may fail on the High Afferent Coupling of a package that a volatile file came to:
  its commits came with it, and no note says so. Look at which files came before you blame the change.
- For a project whose generated code is not in git, `--baseline-tree DIR` beside `--baseline` reads the
  revision from a directory where the project made that code again, so that nothing stays not compared.
  How to prepare it is in [the commands](../golang-coupling/commands.md).
- A diagnostic fails no gate, and `--no-git` is refused with `--check`.
- No gate passes on code that could not be read whole, whatever the flags ask for: a file that cannot be
  read, a test too, or that does not parse, a `go.mod` or a `go.work` of the build that cannot be read or
  that Go refuses, a package with an error of types of its own, or on which the checker of Go itself
  fails, or a directory with files of two packages. Say which one it is, and have the code corrected: no flag
  changes this, and to leave the file out by the configuration only hides it. Such code also makes the
  grade a B at best, and the reason of the grade says so. Of a revision, it fails no gate, and a note
  says that an issue told as new may be an old one.
- An error of types is told only when nothing that was not read can explain it, as a package from
  outside, or a file for another system that declares the name. A name that only a test of the package
  declares fails nothing where `go vet` takes the package with its tests, nor does a name that several
  programs of one directory declare, each in the file with its `main`: a note says that `go build`
  refuses the package. When it says that a name is missing and the project generates code, run the
  generator first.
- The gate is no build: it fails on what the tool sees that it could not read, so a pipeline runs `go
  build`, and the generator, before it. Some of what `go build` refuses fails no gate by itself: an
  import that no module gives, as `"store"` for `"ex.com/s/store"`, which takes a coupling out of the
  reading with no word; an import that nothing uses; a cycle of imports; and a `go.work` above the
  analyzed directory that Go refuses.

The command exits with 0 when the gate passes, 1 when it fails or when the analysis cannot run, and 2
when the command line is wrong. `go run` turns every failure into 1, so build the command when a
script reads the code:

```bash
go build -o bin/golang-coupling ./cmd/golang-coupling
bin/golang-coupling --check .
```

Say why the gate passed or failed, from its text. The grade comes from the issues and from whether
there was enough to judge, never from the balance score. A low grade alone asks for no change of the
code; for a diagnosis, follow [analyze](../analyze/SKILL.md).
