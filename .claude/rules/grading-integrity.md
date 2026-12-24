# Grade and signal integrity rules

The value of the tool is a coupling signal that a person can trust. These rules protect it.

## NEVER (gaming)

- Raise a grade with `--no-git`, by moving files or packages so that their churn starts again, by
  loosening thresholds, or by changing the subdomains of `.coupling.toml` to hide a real signal. The
  tool closes the first door by itself, and no change may open it again: a volatility that is not known
  is taken as the worst case and allows no A
  ([ADR-005](../../docs/decisions/ADR-005-issues-and-thresholds-for-packages.md)).
- Treat the letter of the grade as a target to reach by any means. A metric that can be gamed is
  worthless.

## MUST

- Improve a grade only by (a) a genuine change of the structure that preserves the behaviour, or (b)
  the correction of a *real* false positive that is wrong for ALL projects, and not only for this
  repository. The evidence is written in the decision that covers the detector.
- When an issue is added or adjusted, use the
  [model of balance](../../.agents/skills/balanced-coupling/SKILL.md) for the conceptual trade-off, and
  the current detector, in `internal/balance`, for the exact conditions and the severity. The table of
  the model does not define the severities of the command. Confirm the change with regression cases.
- Score with the **essential** volatility, the one of the subdomain, where a package is classified. The
  raw churn of git goes to the `Accidental Volatility` diagnostic, and not to the severity.
- Do not flag as a defect what is expected by design:
  - an entrypoint, which is a `main` package or a package that only `main` packages import: its many
    dependencies are only Low, and what changes together with it is no hidden coupling;
  - a stable central abstraction: many dependents are only Low while what they use of the package
    is stable. When its volatility is not known, it is not taken as stable.

  The exemption that the original has for the facade at the root of a crate is not carried: in Go a
  name that a package only passes on is referred to where it is declared (ADR-005).
- Keep the grades of the command and of the web panel the same: the same metrics, the same thresholds,
  the same path in the code.
- Use the same detector and the same severity in every output of the command, in the edges of the panel
  and in its inspectors. What only shows a result must not bring another model of scoring, nor rebuild a
  dimension that is missing.
- Treat what changed together in git as evidence of the history. It cannot establish a Functional
  strength, a High essential volatility, nor a coordinate in the model of three dimensions.
- Keep evidence that is unknown, inferred and declared apart. A package that a person chose to look at
  is no observed change of the source, and a candidate of a test is no check that passed.

## Verify

- After a change of the scoring or of an issue: run `mise run coupling` on this checkout, and explain any
  change of the grade from the evidence. Make sure that there is no regression for a project without
  `.coupling.toml`: the projects that the port is validated on, which [the vision](../../docs/project.md)
  names, have none.
- Verify the cases at the boundaries of the model, and that the order of the input changes nothing, with
  observable tests beside the code, in `internal/coupling` and `internal/balance`. A rule and what
  measured it are written in [the decisions](../../docs/decisions).
