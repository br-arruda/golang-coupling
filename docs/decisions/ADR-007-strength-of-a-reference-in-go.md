# ADR-007 — The strength of a reference in Go: what a package knows of another

**Date:** 2026-12-24
**Status:** Accepted — revised in place on 2026-12-24, after the review of its first detectors: the volatility of a coupling follows a write of a variable, whatever its strongest reference; and after spike 41: a write of a variable is a cascade only when a commit changed the variable. Revised again with bug 108: a pointer converted back to its own type through `unsafe` is no Intrusive coupling. revised after the review of round 18: a conversion through `unsafe` by what the pointer may hold where it is converted

## Context

The original gives a strength to each use by the syntax and the visibility of Rust: the access to a
field or the construction of a type that is not public is Intrusive, a call is Functional, the use of
a type is Model, the implementation of a trait is Contract. Go has no such visibilities: a package
can only use what another package exports, so the rules of the original have nothing to hold on to,
and this decision had to be taken anew.

The model comes from Vlad Khononov's book, "Balancing Coupling in Software Design", which the owner
gave as the reference of its logic on 2026-12-24. The book defines the four levels by the knowledge
that two modules share, not by syntax (chapter 7):

- **Intrusive:** the downstream uses what the upstream did not offer for integration; the book's
  words are the aspects "not originally intended for integration". Its examples are private members
  reached by reflection and the database of another service.
- **Functional:** the functionalities of the two modules are interrelated: they share business rules,
  an order of execution, a transaction, or state. No side is upstream: a change of either reaches the
  other. The book places here what structured design calls common, external and control coupling;
  its example of external coupling is a variable that one class writes and another reads.
- **Model:** the modules share the model of the domain, that is, the shape of its data.
- **Contract:** the modules share only a model made for integration, which hides how the upstream
  works. A method that an object offers is such a contract: in the book's own example (chapter 13),
  reading a field of another object is model coupling, and it becomes contract coupling when the
  object exposes a method that answers the same question.

The book also places contract and model at the low end of its scale and functional and intrusive at
the high end, calls that scale arbitrary, and says that a level is a kind of knowledge, never the
number of connections.

Spike 1 counted the references between packages of one project in Helm, Jaeger, Grafana and
`xp-mcp-server`, 157,426 in all: fields are 40% of them, calls of methods 16%, types in signatures
14%, calls of functions 9%. A variable of another package is assigned in 15 places, each a real
assignment; its address is taken in 39, of which 25 are descriptions of gRPC services that nobody
writes. Twelve conversions through `unsafe` name a type of another package, one `//go:linkname`
reaches another package, and no struct of another package is built with an unkeyed literal.

The rules of the project forbid the co-change of git from establishing a strength: it is evidence of
the history, reported as a finding of its own.

## Decision

**A reference has a kind, which says what the source knows of the target, and the kind gives the
strength.**

| Strength | What the source knows | Kinds of reference in Go |
|----------|-----------------------|--------------------------|
| Intrusive | What was not offered for integration | A `//go:linkname` that names a symbol of the other package; a conversion through `unsafe` that reads a value of another type as one of its types, which depends on how the memory of both is laid out |
| Functional | State that both packages change | A write to a variable of the other package: an assignment, `++`, `--`, an operation with assignment, or a write to a field or an element reached through it |
| Model | The shape of its data | The read, the write or the address of a field of a struct it declares; a field given in a literal of such a struct; the embedding of such a struct; a type defined from such a struct |
| Contract | What it promises to do | Everything else: a call of a function or of a method, on a concrete type or through an interface; the use of a type, of a constant or of the value of a function; the read of a variable; the embedding of an interface; an import to which no name that the file uses is tied, because it uses none or because which ones they are is not known |

- A conversion through `unsafe` is Intrusive when the pointer may hold, where it is converted, the
  address of a value whose type is not known to be the target's own (bugs 108 and 125): a pointer
  converted back to its own type reads no memory of another. An assignment takes the place of those
  before it; a branch counts for what comes after it unless it leaves — by `return`, a jump,
  `panic`, an empty `select`, or one of the functions of the standard library that say of themselves
  that they never return: `os.Exit`, `log.Fatal` and `log.Panic` with their variants, and
  `runtime.Goexit` — and what a loop sets counts for its next turn. What else the pointer may hold
  there clears nothing. Where a function inside sets the pointer or has the conversion, and nothing
  tells when it runs, it is Intrusive only when every address that the pointer may hold is of
  another type. A pointer that is only given shows nothing, and the reference is the use of the
  type. So it is too when the address is moved, when a loop sets the pointer, or when another
  function has its address. The way of a `goto` is not followed. As first corrected every assignment
  counted whatever came after it, and a function whose branches each convert a pointer back to the
  type that it was just given was told as Intrusive, which took a project from B to D (the review of
  round 18); of 3,500 generated functions every path was then worked out, and of their 40,219
  conversions none was told wrongly and none was missed. That is of the shapes that were generated:
  branches, `switch`, `select`, loops, labels, `fallthrough`, `return`, `panic`, two pointers, and
  functions called where they are written, with every condition free of the others. It says nothing
  of conditions that depend on each other, of functions that are kept or deferred, of `goto`, nor of
  calls that never return, and the review of round 20 found two ordinary shapes outside it that were
  told wrongly. Conditions are not related to each other: where one `if` sets the pointer and a
  later one with the same condition converts it, the address of the other branch still counts, and
  the conversion is told as Intrusive. The more common form is an `else` that sets an error, or a
  flag, on which a later `if` returns: it is told too. `Exit` by a dot import of `os`, and
  `(log).Fatal()` in parentheses, are not known to leave. A package of the project that has the name
  of one of the standard library is not taken for it, also beside an import of the standard one
  under another name (bug 133). A function of the project that always panics, or a method such as
  `Fatal` of a `log.Logger`, is not known to leave. A function that is called where it is written is
  followed only in part: neither what its `defer` sets when it ends nor what a recovered panic
  leaves is worked out. A call in a `case` or on the right of `&&` is taken as always made, and a
  `fallthrough` that has a label is not followed. A type that was not read, as one of C or of a
  module that is not read, counts as another, and the sentence says so. Left unseen: a value given
  to a callback as another type, a pointer to a type that was not read held in a field or given by a
  function, the package of the type that is converted from, a pointer kept in a field, a list, an
  `any` or a variable of the package, and a target named by a local alias, or given to a generic
  function that converts.
- A reference belongs to the package that declares what is referred to: a field or a method reached
  through an embedded type is of the package that declares that field or method.
- **Every import that a file uses gives at least one reference.** Go refuses an import of which
  nothing is used, so the import alone proves that the package is used, and says nothing of how.
  Where the names cannot be tied to it — an import with a dot of a package that was not read, two
  imports whose package names are not sure, a name that is declared in a file that was not read —
  the import gives one reference with no name, Contract, the weakest claim, and a note counts the
  names that were not tied. The name of a package that was not read is known by three things only:
  the end of its import path, the count of the names of the file, and what another file of the same
  module proves, since a package has one name in every file. A file proves a name when the count
  leaves one import for one name, also with what other files proved. Two names proved for one path
  tell nothing. What stays open is tied to nothing: each import has one Contract reference with no
  name, and the note counts the names. Until bug 148 a part of the path was enough, and the
  references of `kit` could go to `kit-tools`. Measured over the 9,615 files of the eleven projects
  that use a package that was not read: the end of no path tells 229 names, the count decides 215,
  and the other files the last 14, in 7 files; the old guess was wrong for none of them. When a file
  proves what another could not tell, the project is read once more, which happens in two of the
  eleven. The limit: the end of a path is taken for the name of the package. It was right in the
  42,360 cases that had a copy to compare with, and nothing notices where it is not; such a mistake
  then spreads through the proofs, since the count of its file proves another name wrongly, also for
  a file that has no such import. In 2,900 random projects with no path that ends in the name of
  another package, no module gets a reference that it does not have, where the guess by a part of
  the path was wrong in 327. A write is the exception: only a variable of another package can be
  written, so a write of a name that was not found, written with the name of its package (`kit.Gone
  = 1`), is a reference to that variable, Functional. A write through an import with a dot is of a
  name that stands alone, which may be of the file's own package: it is not told as a write, and the
  note counts the name. An import that is written only for its effect, with `_`, is known to use no
  name, and the evidence says the two apart. Before the review of round 12 such an import gave
  nothing, and `--deps` did not list a module that was imported with a dot.
- **The coupling of two packages has the strongest strength among its references** (ADR-003).
- **A coupling is strong when it is Functional or Intrusive, and weak when it is Model or Contract.**
  The five classifications of a coupling use this cut.
- **A coupling with a write to a variable of the other package has both packages as upstream,** so
  its volatility is the higher of the two, also when another of its references makes it Intrusive: the
  state that the two share does not go away because something stronger was added. For a coupling that
  is strong only for such writes, the commits of the two packages count only when a commit of the
  window changed one of the variables, or may have; the number of these commits counts as a third,
  and the highest holds. When no commit changed them the volatility is Low (ADR-005): the shared
  state is the variable, and the commits elsewhere in the two packages do not move it.
- The values of the four strengths stay those of ADR-003.

**What the syntax of Go does not show is declared in every report,** never guessed:

- functional coupling with no reference: an order of calls, a transaction, a rule written twice.
  The history may show it as a hidden coupling (ADR-005);
- reflection and `unsafe` that reach unexported members without naming a type of the other package;
- whether a struct is the model of a domain or a type made for integration, such as options or a
  request: both read as Model, the stronger of the two readings;
- a write through an address that was taken or by a method with a pointer receiver.

## Alternatives considered

- The mapping of the original carried over (a call is Functional, a type is Model, a field of a type
  of an `internal` package is Intrusive) — rejected: the book's own example calls a method a contract
  and the read of a field model coupling, and Go would be reported as intrusive for the one way it
  has to share a record between packages.
- An unkeyed literal of a struct of another package as Intrusive — rejected: in the book the order of
  the values is a degree inside a level, not a level; the corpus has none; and `go vet` reports them.
- The address of a variable, or a call of a method with a pointer receiver on it, as a write —
  rejected: most of the places in the corpus write nothing, and a finding that is wrong sends the
  reviewer back to the code.
- Telling a domain model from an integration type by its methods or its name — rejected: no sign of
  it is reliable.
- The co-change of two packages as evidence of Functional strength — rejected by the rules of the
  project.
- The scale of the book in place of the values of the original — measured by spike 33 and not
  taken: where it puts a different package decides the result, and the book calls it arbitrary. The
  values of the levels stay as an order of the strengths, and the score of a coupling no longer
  uses them (ADR-003, "The score follows the classification").

## Consequences

- In Go almost every coupling between packages is weak, because the language lets a package use only
  what another exports. Of 157,426 references in the corpus, 28 are strong. Global Complexity and
  Cascading Change Risk will be rare, and each one is a place a person can read in a minute.
- What carries the signal in a Go project is then how the structure meets the volatility (ADR-005):
  the hubs, the packages with many dependencies and the large ones that change often, and the pairs
  that change together with no reference between them.
- The shares of Contract and Model say how much of the coupling of a project is knowledge of the
  shape of data, which is what a change of a struct breaks.
- Nothing of the model depends on the visibility rules of Rust any more, so a reader of the original
  will find fewer strong couplings here than there for code that does the same.
- A new kind of reference is added in one place, with its strength and the passage of the book that
  supports it.
