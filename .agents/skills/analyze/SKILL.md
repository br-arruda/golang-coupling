---
name: analyze
description: Run golang-coupling on a Go project and interpret its report, its history or its comparison with a revision. Use check-balance for a quick grade or a CI gate.
argument-hint: "[path] [analysis options]"
---

# Coupling analysis

Run the requested analysis from the root of this repository, on `.` when no target is named. Another
project is the path given to the command. One output is usually enough; this one is short and written
for an agent:

```bash
go run ./cmd/golang-coupling --ai .
```

It holds the ten worst issues that are not Low. `--all`, without `--ai`, lists the Low ones too.
Every other output is in [the commands](../golang-coupling/commands.md), and `--help` is the
reference of the flags.

Explain the grade with the reason that the output gives, the findings that matter, and what was not
analyzed, which closes every output. Before a finding becomes a recommendation, read the source that
it names and the `.coupling.toml` of the project. Four things are easy to misread:

- An issue marked as a diagnostic (Hidden Coupling, Accidental Volatility) is evidence of the history
  to look into. It is no verdict, and counts for no grade and no gate.
- The balance score is not where the grade comes from: the grade comes from the issues, and the score
  is the mean of the couplings. A 1.00 beside a C is no contradiction: every coupling is balanced, and
  a package is too large, or has too many dependencies or dependents.
- A volatility that is not known (no history, a shallow clone) is taken as the worst case, and the
  grade is then no A. Give the command its history instead of explaining the grade away.
- A package that a note tells as having files that may have come from another directory may look more stable
  than its code is: the commits before the move are not counted for it. The note has both levels. Look at
  the Low issues of that package, with `--all`, before you say that the project has no problem there.
- No such note does not mean that nothing moved: a move with other names of files, or in two commits, is not
  found. After one, compare with a revision before it: `--baseline REF` has the issues with what they were.

A comparison with a revision tells apart, as not compared, an issue that rests on generated code that
git did not have. `--baseline-tree DIR` has it compared: see
[the commands](../golang-coupling/commands.md).

A note that ends with "a gate does not pass on code that could not be read whole" is about code that
cannot be read, a test too, or that does not parse, a `go.mod` or a `go.work` that cannot be read or
that Go refuses, or code that has an error of types, is of two packages in one directory, or that Go
cannot check. It also makes the grade a B at best, and the reason of the grade says so: say it first, as
an issue may be in what was not read, and have the code corrected before the grade is explained.

Compare two results only with the same history, thresholds and subdomains, and never change one of
them to improve a grade: see [the rules of the signal](../../../.claude/rules/grading-integrity.md).
[The model](../balanced-coupling/SKILL.md) helps when a finding needs interpretation.

The analysis is complete when the results that were asked for, their evidence and their limits are
explained. Change code only when the request asks for it.
