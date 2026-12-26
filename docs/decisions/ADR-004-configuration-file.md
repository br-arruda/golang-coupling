# ADR-004 — The configuration file

**Date:** 2026-12-23
**Status:** Accepted — revised in place on 2026-12-23: a package may have 30 dependencies by default, after spike 2; a pattern may start with `./`. Revised on 2026-12-24, twice: a wildcard never leaves the directory of the file, and what is outside it is selected only by a pattern that starts with `..`

## Context

The original reads `.coupling.toml`, where a project declares its subdomains, overrides of
volatility, thresholds, modules that are expected to be used everywhere, and files to leave out. Its
patterns select Rust files, because there a module is a file. In the port the unit is a package
(ADR-003). The reading of the original (2026-12-23) also showed three things a person cannot see from
its documentation: a key it does not know is ignored in silence; `[volatility].ignore` is read and
has no effect; and its patterns let `*` match a `/`.

The configuration decides the essential volatility that scores a coupling, so a mistake in it changes
the grade.

## Decision

- The file is `.coupling.toml`, or `coupling.toml` when the first is absent, searched from the
  analyzed path upward to the root of the file system, as in the original; `--config` names one
  instead. A file given by `--config` that is missing, a file that is not valid TOML and a pattern
  that is not valid are errors.
- The keys:

  | Key | Default | Selects | Meaning |
  |-----|---------|---------|---------|
  | `analysis.exclude` | none | files | Files that are not analyzed |
  | `analysis.prelude_packages` | none | packages | Packages expected to be used everywhere: never reported for many dependents |
  | `subdomains.core`, `.supporting`, `.generic` | none | packages | The subdomain of a package; the first that matches, in that order |
  | `volatility.high`, `.medium`, `.low` | none | packages | An override of the volatility; the first that matches, in that order |
  | `thresholds.max_dependencies` | 30 | | `--max-deps` |
  | `thresholds.max_dependents` | 20 | | `--max-dependents` |

- **A key the tool does not know is an error**, with its name, so that a typo is never read as no
  configuration.
- A pattern is rooted at the directory of the configuration file and uses `/`. A pattern that selects
  packages is matched against the directory of each package (`internal/balance`; `.` for the root);
  one that selects files against the path of each file. A pattern may start with `./`, as the reports
  show a package, and that start is ignored. A wildcard never leaves the directory of the
  configuration file: what is outside that directory is selected only by a pattern that itself starts
  with the `..` elements that lead to it, as `../other/internal/**`, and what cannot be reached from
  there (another volume of Windows) by no pattern. So where a project was checked out never changes
  what `**/build/**` selects.
- Patterns have the usual meaning of Go tools and of `.gitignore`: `*` matches inside one element of
  the path, `**` matches any number of elements, `?` one character, `[...]` a class and `{a,b}`
  alternatives. `internal/store/**` selects `internal/store` and every package below it, and `*`
  selects the packages of the first level and the one at the root.
- The volatility that scores a coupling comes, in this order, from the subdomain of the target, from
  an override of `[volatility]`, and from the history of git. That is the order of the code that
  scores in the original (`src/metrics/target.rs`) and of its README; a comment in its
  `src/config.rs` says the opposite and is out of date. Both files are read at the commit of the
  original that the fork started from: `git show e0ec005:src/metrics/target.rs`.
- The default of `max_dependencies` is twice the one of the original. Spike 2 measured that, with the
  package as the unit, more than 15 imported packages of the same project is ordinary (10% of the
  packages of Grafana, 15% of the public standard library of Go), while more than 30 is as rare (0%
  to 1.7%) as more than 15 is for a file, which is the unit the number of the original was set for.
  The default of `max_dependents` stays: a package gathers the files that depend on it, so 20 packages
  are no fewer than 20 files.
- A value on the command line wins over the file, and the file over the default.
- TOML is read with `github.com/pelletier/go-toml/v2`, which the owner's other Go project already
  uses, and patterns with `github.com/bmatcuk/doublestar/v4`. The tests of the configuration state the
  behaviour above, so a change of either library that breaks it is seen.

## Alternatives considered

- `prelude_modules`, the name of the original — rejected: in Go a module is what `go.mod` defines, and
  the key selects packages.
- Ignoring unknown keys, as the original does — rejected: `[subdomain]` in place of `[subdomains]`
  would leave a project unclassified and its grade computed from churn, with nothing said.
- Carrying `[volatility].ignore` — rejected: it has no effect in the original.
- Carrying `analysis.exclude_tests` — rejected: test files are never analyzed (ADR-003), so the key
  would have nothing to turn off.
- Letting `*` match a `/`, as the original does — rejected: no Go tool does, and `internal/web/*`
  selecting packages three levels down would surprise who writes it.
- Matching what is outside the directory of the file by its absolute path, as the original does, or
  by its path from that directory with `..` open to the wildcards — both rejected: the two reviews of
  the first stories showed `**/build/**` selecting every package of a project only because it was
  checked out under a directory named `build`, first by the absolute path and then by the directories
  between the file and the project.
- The package patterns of the `go` command (`./internal/...`) for packages and globs for files —
  rejected for now: two languages of patterns in one file, where `internal/store/**` already says the
  same.

## Consequences

- A configuration written for the original does not work unchanged: its patterns name Rust files, and
  `prelude_modules`, `exclude_tests` and `volatility.ignore` are refused with their names.
- A pattern that matches nothing is not an error, since the project may not have that part yet; the
  report lists such patterns among what was not analyzed, as the original does.
- The search goes above the root of the repository, so a file in a parent directory applies to every
  project below it; the outputs that show the settings say which file was read.
