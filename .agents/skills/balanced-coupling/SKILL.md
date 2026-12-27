---
name: balanced-coupling
description: Interpret coupling between Go packages with Khononov's model of strength, distance and volatility. Use for conceptual questions; use analyze to run a report and coupling-review to inspect the boundaries of packages.
user-invocable: false
---

# The model of balanced coupling

The model, of Vlad Khononov's "Balancing Coupling in Software Design", weighs what it costs that two
packages have to change together. It is a lens for a person: the exact conditions and the severities of
the tool are in the code and in the decisions that [model-reference.md](model-reference.md) names.

```text
BALANCE = (STRENGTH XOR DISTANCE) OR NOT VOLATILITY
```

| Strength | Distance | Volatility | The tool says | What it means |
|---|---|---|---|---|
| Strong | Near | Any | High Cohesion | What changes together sits together |
| Weak | Any | Any | Loose Coupling | The two share little, wherever they sit |
| Strong | Far | Low | Acceptable | Costly if it changed, and it hardly does |
| Strong | Far | Medium | Global Complexity | Look at it when either side changes |
| Strong | Far | High | Pain Zone | Look at it first |
| Strong | Far | Not known | Not Classified | Scored as the worst case until it is known |

The model also names a weak coupling between things that sit together, the local complexity. The tool
reads references between packages, which do not show it, and declares it as a blind spot.

## When you interpret

- Name the level (packages of a module, modules of a workspace) and the knowledge that both sides
  share. The levels of the tool are fixed rules over the syntax; they are clues to that knowledge and
  no proof of it.
- The volatility of the business (the subdomain, in `.coupling.toml`) decides where it is declared. The
  commits of the history count where it is not, and a sprint of commits is no evidence that the
  business is volatile.
- Few commits may also mean that a change is put off because it is hard. And a generic function may
  stay the same while its supplier changes.
- An entrypoint depends on many packages by design; a stable package that many others depend on is
  good design.
- Two packages that change together with no reference between them are a place to look into. Find the
  rule or the assumption that they share before calling it a defect.
- Moving code nearer makes a joint change cheaper, and ties the build, the tests and the release of
  both. An asynchronous message removes neither the schema nor the rule that two sides share.

Keep the history, the limits and the subdomains the same when two results are compared, and give what
was not analyzed beside a report with no issue.

Read [model-reference.md](model-reference.md) for the levels in Go, the distance and the volatility,
and [explain-issue](../explain-issue/SKILL.md) for one detector.
