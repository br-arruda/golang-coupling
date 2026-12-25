# Reference of the model

How this tool reads each dimension in Go, in short. The decisions have the whole rule, its evidence
and what was rejected; the code decides.

## Integration strength

[ADR-007](../../../docs/decisions/ADR-007-strength-of-a-reference-in-go.md): each reference has a
kind, the kind gives the strength, and a coupling has the strongest of its references.

| Strength | Value | What the source knows | In Go |
|---|---|---|---|
| Intrusive | 1.0 | What was not offered for integration | `//go:linkname`; a conversion through `unsafe` that reads a value of another type as a type of the other package |
| Functional | 0.75 | A state that both packages change | A write to a variable of the other package |
| Model | 0.5 | The shape of its data | A field read, written or given in a literal; a struct that is embedded, or that another type is defined from |
| Contract | 0.25 | What it promises to do | Everything else: calls, the use of types and constants, interfaces, the read of a variable |

Functional and Intrusive are strong; Model and Contract are weak. Functional coupling in the sense of
the model is wider than what a reference shows: a rule written twice, an order of calls or a
transaction is functional too, and the tool can only point at files that change together. A lower
strength is no reason by itself to add an interface: one that exposes the internal model of a package
still shares that model.

## Distance

[ADR-003](../../../docs/decisions/ADR-003-unit-and-dimensions-in-go.md): the unit is the package.

| Distance | Value | The target is |
|---|---|---|
| Adjacent | 0.25 | Above, below or beside the source in the directories of one module, with `internal`, `pkg` and `cmd` taken out of the path. The root is above none, and two packages right below it are not beside each other |
| Different | 0.5 | Any other package of the project |
| External | 1.0 | Outside the project; listed by `--deps`, and no issue |

`SameFunction` (0.0) is kept for the vocabulary, and nothing is given it. Adjacent is near; the others
are far. The tool measures only where the code is. Teams, deployment and the calls at run time also
make a distance: ask about them when they matter, and do not infer them from the directories.

## Volatility

[ADR-003](../../../docs/decisions/ADR-003-unit-and-dimensions-in-go.md),
[ADR-004](../../../docs/decisions/ADR-004-configuration-file.md) and
[ADR-005](../../../docs/decisions/ADR-005-issues-and-thresholds-for-packages.md): it is that of the
target, or the highest of the two sides and of the written variables when the source writes a
variable of the target; Low when it only writes and no commit changed them. For each
package, it is the first of these that there is:

1. the subdomain: Core is High, Supporting and Generic are Low;
2. the override of `[volatility]`;
3. the commits of the window that changed the package: 0 to 5 Low, 6 to 25 Medium, 26 or more High.
   A commit that changes more than 8 packages counts for nothing.

When there is none, it is not known, and not Low: the worst case stands.

- **Essential volatility** is what the business asks for. A Core subdomain changes because it is what
  the product competes with.
- **Accidental volatility** is the change that the business does not explain. The tool reports it, as
  a diagnostic, for a package of a Supporting or Generic subdomain that keeps changing.
- **Accidental involatility** is a change that the business wants and the cost forbids. No commit shows
  it: ask.

## Connascence

A finer vocabulary for a strength, useful in a review. The tool reports none of it by name.

| Static, seen in the code | Two sides agree on |
|---|---|
| Name | The name of a function or of a field |
| Type | A type |
| Meaning | What a value stands for, as a number with a special sense |
| Position | The order of parameters |
| Algorithm | The same computation, on both sides |

| Dynamic, seen when it runs | Two sides depend on |
|---|---|
| Execution | The order of the calls |
| Timing | The moment of the calls |
| Values | Values that have to be consistent |
| Identity | The same instance |

The dynamic ones are a blind spot of the analysis, and `--blind-spots` describes it with the others.
