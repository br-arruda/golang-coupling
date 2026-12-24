---
name: hotspots
description: Rank the packages of a Go project to look at first with golang-coupling. Use when asked where to start a refactoring or which packages deserve investigation first.
argument-hint: "[path] [--hotspots=N] [--verbose]"
---

# Hotspots

Run the ranking on the requested path (default `.`), with the requested number of packages; without
one, the text shows five and `--json` ten:

```bash
go run ./cmd/golang-coupling --hotspots .
go run ./cmd/golang-coupling --hotspots=10 --verbose .
```

`--verbose` explains each issue: what it means, why it matters and what to check before changing the
code. The packages come by the weight of their issues that count for the grade (8 for each Critical
one, 4 for a High, 2 for a Medium) and, among equals, by how many packages a change of them may
reach. The two numbers are shown apart and never added: keep them so, and compute no score of your
own. A package with only Low issues or diagnostics is not in the ranking.

Open the first packages in the source. For each, say what a change of it would reach
(`--impact PACKAGE` lists it), whether its business is expected to change, and one next action. A
place in the ranking is a reason to look, and none to add an interface or to split a package. When
you recommend another order, give it apart from the ranking, with the reason.

"No significant hotspots" means that no issue counts for the grade in what was read. Report it with
what was not analyzed.
