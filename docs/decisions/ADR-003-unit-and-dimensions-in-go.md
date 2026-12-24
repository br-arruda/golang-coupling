# ADR-003 — The unit of the analysis and the three dimensions in Go

**Date:** 2026-12-23
**Status:** Accepted — revised in place on 2026-12-23: the package at the root of a module is adjacent to no other, and in a workspace a person reads import paths. Revised on 2026-12-24: a coupling is one per pair of packages, a volatility that is not known is not Low, and what is strong is in ADR-007; and again after the review of the model: the volatility of a coupling follows a write of a variable, and a coupling of unknown volatility is not classified

## Context

The model of the original has a unit (what a coupling connects) and three dimensions: integration
strength, distance and volatility. In the original the unit is a Rust module, which is one file; the
distance comes from the tree of modules of a crate; and the strength of an access depends on the
visibility Rust gives the type (`pub`, `pub(crate)`, private).

Go is built differently, and its own rules say where the boundaries are:

- "Code within a package can access unexported identifiers in the package" (Google Go style, best
  practices, "Package size"): the files of a package share everything, so a file is no boundary.
- An identifier of another package can be used only when it is exported, and "it is illegal for a
  package to import itself, directly or indirectly" (Go specification, "Import declarations"): the
  compiler forbids import cycles.
- "A module is a collection of packages that are released, versioned, and distributed together" (Go
  modules reference).
- A package below a directory named `internal` can be imported only from the tree rooted at the
  parent of that directory (`cmd/go`, "Internal packages"), and "a common convention is placing all
  commands in a repository into a `cmd` directory" (go.dev, "Organizing a Go module").

The reading of the original that the port started from (2026-12-23) also showed that file-as-unit
would invent boundaries Go does not have: every file of a package would be coupled "intrusively" to
its siblings, which is how every Go package is written.

## Decision

**The unit is the Go package.** A coupling connects two packages: there is one per ordered pair, and
every reference of the first to the second is kept as its evidence, with its kind, its file, its line
and the name referred to. References inside one package are not couplings.

- The identity of a package is its import path. Outputs for a machine use it whole. Outputs for a
  person show a package of the analyzed project as its directory from the root of its module, with
  `./` in front (`./internal/balance`, and `.` for the package at the root), and every other package
  by its import path, so that the two never read alike. When the project is a workspace of several
  modules, a person reads the import path of every package, because two modules may have the same
  directories.
- Test files (`_test.go`) and generated files (a line matching `^// Code generated .* DO NOT EDIT\.$`
  before the package clause) are not sources of couplings and do not count in the size of a package.
  A package made only of generated files still exists as a target. Every report says that tests and
  generated files were left out.
- `vendor`, `testdata` and directories whose name starts with `.` or `_` are not part of a project,
  as for the `go` command. A directory with its own `go.mod` is another module.

**Integration strength** keeps the four levels and values of the original: Intrusive 1.0, Functional
0.75, Model 0.5, Contract 0.25. Which reference gets which level, that a coupling has the strongest
of its references, and that it is strong from Functional on, is ADR-007.

**Distance** keeps the four values of the original, with names of Go:

| Level | Value | Rule |
|-------|-------|------|
| `SameFunction` | 0.0 | Kept for the vocabulary of the model; the reading never assigns it, as in the original |
| `AdjacentPackage` | 0.25 | Two packages of the project whose directories are close in the tree (below) |
| `DifferentPackage` | 0.5 | Any other pair of packages of the analyzed project, also across the modules of a workspace |
| `ExternalModule` | 1.0 | The target is outside the analyzed project: the standard library or another module |

Two packages are adjacent when, after the layout directories `internal`, `pkg` and `cmd` are taken
out of both paths, one path is equal to or a prefix of the other, or both have the same parent and
that parent is not the root of the module. A package whose path is then empty (the one at the root
of the module, or one that sits in a layout directory itself, as `./internal`) is adjacent to no
other: the root is no ancestor, as the root of a crate is none in the original. So
`./internal/store/sql` is adjacent to `./internal/store/mem` and to `./internal/store`;
`./cmd/server` is adjacent to `./internal/server`; `./internal/a` is not adjacent to `./internal/b`;
and `.` is not adjacent to `./store`.

"Internal" keeps the meaning of the original: a coupling whose distance is not `ExternalModule`.

**Volatility** keeps the three levels and values of the original (Low 0.0, Medium 0.5, High 1.0) and
the mapping of the subdomains (Core is High, Supporting and Generic are Low). How the history of git
turns into a level for a package is in ADR-005. The volatility of a coupling is the one of its target,
and the higher of its two packages when one of its references writes a variable of the other
(ADR-007). A volatility that is not known is not Low: where the original takes Low for what it did
not read, the port scores the coupling as if it were High, and says that it does not know.

**The balance** is unchanged: `score = max(|strength - distance|, 1 - volatility)`, with the same
five interpretations as the original, and its five classifications, in which a coupling is strong
from Functional on (ADR-007), far from `DifferentPackage` on, and volatile when High. A sixth is
added, `Not Classified`, for a coupling whose volatility is not known where the classification
depends on it (strong and far, or weak and close): the score takes what is not known as the worst
case, and a classification would state it as a fact. High Cohesion and Loose Coupling do not depend
on the volatility, and stay. In a summary the strong, far and volatile couplings read `Pain Zone`, as
in the original, since an issue of the kind Global Complexity is another thing (ADR-005).

**Cycles are not analyzed.** The Go compiler refuses a cycle of imports, so the detection of the
original, its section in the reports and its gate (`--max-circular`) are not carried. The reports say
that Go forbids them.

## Alternatives considered

- The file as the unit, as in the original — rejected: a Go file is no boundary of visibility, and
  every package would be reported as intrusive coupling between its own files.
- The names of the original for the distances (`SameModule`, `DifferentModule`, `DifferentCrate`) —
  rejected: in Go a module is what the original calls a crate, so `DifferentModule` would name the
  value 0.5 for a reader of the original and suggest 1.0 to a reader of Go.
- Siblings under any common parent as adjacent, as in the original — rejected: in the layout Go
  recommends, every package sits under `internal`, and all of them would be adjacent to each other,
  which would also exempt every pair from the finding of hidden coupling.
- Only the import path as the name, also for a person — rejected: the prefix of the module repeats on
  every line and hides the part that tells packages apart.

## Consequences

- Fan-in, fan-out and the size of a unit are now per package, and a package is larger than a Rust
  file: the thresholds of the original for them cannot be carried as they are. Spike 2 measures this.
- The number of internal couplings, which the grade divides its issues by, is the number of pairs of
  packages of the project with a reference from one to the other, not the number of references.
- The identities in JSON are stable across machines and revisions, which the baseline and the history
  need.
- `internal`, `pkg` and `cmd` are the only names with a meaning for the distance. A project with
  another layout gets `DifferentPackage` where a person might see closeness; that errs to the side of
  not exempting a pair from a finding.
- Nothing the tool reports depends on a cycle, so a reader of the original will miss that section; the
  report states why.
