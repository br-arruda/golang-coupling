---
name: explain-issue
description: Explain a kind of issue of golang-coupling, or one finding, with how it is detected, its limits and its possible remedies. Use for interpretation without a full analysis.
argument-hint: "[kind of issue or finding]"
---

# Explain an issue

Say what the finding means, which change it could make hard, and whether the evidence supports acting
on it. A small example in Go helps when the question is about the kind and not about one finding.

The rules, the numbers and why they are so are in
[ADR-005](../../../docs/decisions/ADR-005-issues-and-thresholds-for-packages.md); the code decides the
exact condition. Read only the detector that the question is about:

| Kind | Detector |
|---|---|
| Global Complexity, Cascading Change Risk | [strong.go](../../../internal/balance/strong.go) |
| God Package, High Efferent Coupling, High Afferent Coupling | [structure.go](../../../internal/balance/structure.go) |
| Primitive Obsession (always Low) | [primitive.go](../../../internal/balance/primitive.go) |
| Hidden Coupling (a diagnostic) | [hidden.go](../../../internal/balance/hidden.go) |
| Accidental Volatility (a diagnostic) | [accidental.go](../../../internal/balance/accidental.go) |

The texts that a report shows for each kind are in
[explanation.go](../../../internal/balance/explanation.go), and `--hotspots --verbose` prints them
beside the findings.

What changes a severity, and belongs in the explanation when it applies:

- The severity follows the volatility: the same count is Low in a package that is stable, and the
  worst case stands when the volatility is not known.
- A package with many dependents is weighed by the commits that changed what another package uses
  of it, and not by all of its commits. When a name that others use was not found in what was read, as
  in a file that was left out or that is built only with a tag or for another platform, the commits
  that changed any declaration that the package offers count, and the issue says how many names were
  not found. A method that was not found on a type that was read is such a name. It is the same when a
  declaration that others use rests on a type that was not found, as a function that returns one.
- A write of a variable of another package is weighed by the commits that changed the variable, a
  type of the project that the write goes through, or what gives its value to a variable with no
  written type, as `New` in `var X = New()`; the issue says which of them changed.
  When something on that way was not found in what was read, all the commits of the two packages count
  too, and the issue says that nothing tells every type that the write goes through.
- A commit before or after which one of the two packages imported the other, a test file included,
  does not count for a Hidden Coupling; the issue says how many were left out.
- The many dependencies of an entrypoint are Low: a `main` package, or a package that only `main`
  packages import.
- A package that is large only by its types, and whose own code has at most 120 functions and methods
  together and at most 700 statements, is a vocabulary: its God Package is Low whatever its volatility,
  and the issue says both numbers and what would make it count. A method counts when it has a body,
  however short. The statements are those of its functions, its methods and its function literals.
  Nothing of generated files nor of tests counts. It is no vocabulary when a file of it was not
  read, and the issue says so. It stays listed because its types may be of many subjects: look at
  whether its users take it apart.
- A package that is wholly test support makes no issue and counts for none, as a test file: each file of
  it that is no test has a declaration that takes a type of a test, as `testing.T` or `testing.TB`, and no
  code of the product that was found imports it. The note
  `test-support` names them. A package where only some file does so is code of the product.
- The project may have its own limits and its own subdomains in `.coupling.toml`.

Recommend a remedy only for a problem that was shown. An interface, a facade or a package that is
split is an option and no default, and keeping the boundary is a valid answer.
[The model](../balanced-coupling/SKILL.md) explains the trade-off. A question about a concept needs no
analysis.
