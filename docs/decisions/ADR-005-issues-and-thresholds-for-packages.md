# ADR-005 — The issues and their thresholds when the unit is a package

**Date:** 2026-12-23
**Status:** Accepted — revised in place on 2026-12-24, before any detector was written: the severity of every structural finding follows the volatility, what is strong is in ADR-007, and a history that is cut gives a lower bound. Revised again on 2026-12-24, after the first runs of the command: a volatility that is not known lowers no severity and allows no A; a commit that changes more than 8 packages is no evidence, and a tie that the tests show is not hidden (spike 22); and after the review of the fifth round and the first gate: a deletion is a change, a history made mostly of wide commits gives no volatility, and what a gate asks and what it never fails on; and after spike 41: an accidental volatility counts the days on which a package changed, not its commits, a hub is weighed by the commits that changed what it exports, and a write of a variable is a cascade only when the variable changed; and after spike 53 and the review of round 6: a hidden coupling is a diagnostic, and a project with no coupling between its packages is still graded by its issues; and with the comparison with a baseline: what is compared, and what a ratchet fails on; and with the lists of the navigation: how the packages to look at first are ranked, and that the outside modules are listed and none is flagged; and after the review of round 7 and spike 59: a hub is weighed by the commits that changed what another package uses, wide ones included and with no exception for generated files, a comparison finds an issue by the directories of its packages and reads both of its sides the same way, and the series of a history is described. Revised again after the review of round 12: a sparse checkout allows no grade above B, which the owner confirmed, and both sides of a comparison and each point of a series are read as the checkout writes files. And after the follow-ups of story 86: what was not read of a package lowers no severity, and a write of a variable is weighed by the commits that changed the variable, which the owner confirmed. And after bugs 87 and 88: what is not wholly known of what others use of a package counts by every commit that changed a declaration of it, and a submodule that is not checked out is told, and limits the grade when the project is built with its code. And after the review of round 12: a stray file checks no submodule out, a tie of two modules goes by their files and then to the one with the same path, a sparse checkout is decided with any git that is supported, and a package of the project that is imported and was not read limits the grade. And: a write is weighed by the types on its path too, and a package is read whole only when no file of it was left out, for any reason. Revised again with bug 97: a variable declared without a type is weighed also by the commits that changed what its first value names. Revised again after the review of round 13: a write of a variable is lowered only when all that it goes through was found, by the narrower rule that the owner accepted. Revised with story 56: a commit beside an import between the two packages is no evidence of a hidden coupling. Revised again on 2026-12-25 with story 40 and bugs 94 and 101: a place of the revision is of one module of now and what nobody can place is not compared, and all the code that the project is built with and that was not read limits the grade. Revised again with story 168: the commits that a file had in the package that it left count for the one that it came to. Revised again with bug 118: what is no part of the project counts for no width of a commit. Revised again with bugs 109 and 110: a file for another platform does not make a package one that was not read whole, and each sentence of an output says what is true of the code. Revised again on 2026-12-25 with stories 119 and 120 and with the readings of the findings: a vocabulary and a package of test support make no issue that counts, and what a High and a Medium issue were worth when they were read. Revised again on 2026-12-25 with the corrections of the review of round 15: an issue is set aside from a comparison only by a coupling that it counts (stories 40 and 121), what counts as a type that was found (stories 86 and 50), and a package that the configuration leaves out and that is not there (bug 94). revised after the reviews of rounds 17 and 18: what a used declaration stands for, test support by the directory of a package, and a coupling of a revision by what its code names and its copy lacks

## Context

The detectors of the original count things per module, and there a module is one Rust file. In the
port the unit is a Go package (ADR-003), which gathers several files, so every number that counts
per unit had to be looked at again.

Spike 2 (2026-12-23) measured Helm, Jaeger, Grafana, `xp-mcp-server` and the standard library of Go,
with test files and generated files left out. What it found, in the order Helm, Jaeger, Grafana,
`xp-mcp-server`:

- **Size.** The thresholds of the original for a god module (more than 30 functions or 15 types)
  flag 17%, 8%, 17% and 29% of the packages, and 33% of the public standard library. They follow the
  number of files: in Grafana they flag 67 of the 72 packages with 10 files or more. Applied to a
  file, the same numbers flag 1.0%, 0.6%, 1.6% and 0.6% of the files. Four times the numbers flag
  1.4%, 0%, 1.9% and 9.5% of the packages. The third criterion of the original, more than 20 impl
  blocks, read as types with methods, flags no package the other two miss.
- **Fan-out.** More than 15 packages of the same project imported is ordinary: 10% of the packages
  of Grafana and 15% of the public standard library. More than 30 is as rare for a package (0% to
  1.7%) as more than 15 is for a file (0% to 2.1%). No `main` package imports more than 13: in Go
  the `main` is thin and the wiring lives in a package it calls, as `pkg/cmd` in Helm (39 imports,
  imported only by `cmd/helm`).
- **Fan-in.** More than 20 importing packages finds the foundations (`errors`, `io` and `fmt` in the
  standard library; `pkg/setting` in Grafana), and so does any number up to 80. Of the 36 such
  packages of Grafana, 14 changed in 2 commits or fewer in six months and 11 in more than 10.
- **Churn.** With the numbers of the original (0 to 2 commits Low, 3 to 10 Medium, 11 or more High),
  the commits of a package put 5.6%, 9.3%, 16.4% and 47.6% of the packages in High, against 0.3%,
  4.3%, 5.6% and 25.3% of the files. With 0 to 5, 6 to 25 and 26 or more, the packages in High are
  1.4%, 4.9%, 5.5% and 28.6%. The largest count of one file of the package misses a change that is
  spread (`ngalert/models` of Grafana: 25 commits, 7 in its busiest file) and takes one hot file for
  the whole package. `xp-mcp-server` was 10 days old, with one author and small commits.
- **Co-change.** 18, 98, 394 and 27 strong pairs of files of different packages, of which 7, 33, 74
  and 4 with no import between the packages. Several of those are explained by something explicit:
  in Jaeger, the files that implement one interface changed with it; in Helm, 5 of the 7 come from
  sweeps of a linter or of the Go version that stayed under the limit of 50 files.

Spike 22 (2026-12-24) read the commits behind the hidden couplings that the first run of the whole
analysis gave (6 in Helm, 21 in Jaeger, 81 in Grafana, 1 in `xp-mcp-server`):

- **Sweeps.** Four of five pairs of Helm rest only on commits of a linter, a formatter or a version
  of Go, each over 12 to 37 files. The same commits count for every package they touch: `pkg/cmd` of
  Helm had 29 commits, 8 of them sweeps, and its one High issue was High for that.
- **No measure tells a sweep from a change that people decided.** The number of packages that a
  commit changes tells a wide change from a focused one, and most sweeps are wide: a commit changes
  1 or 2 packages at the median and 3 at the third quartile in the four projects, and all 8 commits
  of Helm above 8 packages are sweeps (3 of 13 in Jaeger, 24 of 96 in Grafana; the others are wide
  changes that people decided, as an interface changed in all its implementations). The number of
  files, the share of the packages of the project and the lines changed in each file separate them
  worse, and the last costs 43 s in Grafana against 1 s.
- **With the commits of more than 8 packages left out,** the hidden couplings become 1, 3, 37 and 1,
  the one of Helm being true (a fix made twice in two loaders), and the packages in High become 0%,
  3.6%, 4.4% and 28.6%, close to the shares the thresholds were taken from. Every limit from 7 to 12
  gives Helm the same findings; 5 loses 8 of the 12 pairs of Grafana that were judged true, and 15
  brings the sweeps of Helm back.
- **Tests.** The pair of `xp-mcp-server`, one of Jaeger and 7 of Grafana are between a package and
  another that its test files import; none of them was judged true.
- **A package that both refer to explains nothing:** code that is written twice uses the same types
  in both places, and leaving such pairs out removes 11 of the 13 that were judged true.

The original states as a principle that "a stable central abstraction is good design, not a defect",
and that a high number of dependents "is only dangerous when the hub is volatile"; its code applies
that only to a package the project classified.

The book the model comes from, which the owner gave as the reference of its logic on 2026-12-24,
says the same of every finding. Its balance is one expression: a coupling is balanced when it is
modular, or when what it depends on does not change. It gives no number for how many functions,
dependencies or dependents are too many, says that the size of a system is not its complexity, and
names many dependents and many dependencies only as counts. So a count measures how large a problem
would be, and the volatility says whether there is one.

## Decision

**The severity of a structural finding follows the volatility.** Each of the three findings about
one package (a god package, high efferent coupling, high afferent coupling) has a base severity,
given by how far the package is above the threshold, and the volatility of that package then decides
how much of it stands:

| What is known of the package | Severity |
|---|---|
| Subdomain Supporting or Generic | Low |
| Subdomain Core | The base |
| Not classified, volatility Low from an override or from the history | Low |
| Not classified, volatility Medium | Medium at most |
| Not classified, volatility High | The base |
| Not classified, and its volatility is not known | The base: what is not known is not stable |

**God package** (the God Module of the original). A package with more than 120 package-level
functions or more than 60 named types has a base severity of Medium; with more than 240 functions or
more than 120 types, of High. Methods are not functions here, as in the original, and an alias is
not a type. The count of impl blocks is not carried.

**A vocabulary is no God package that counts (story 119).** A package with more than 60 types, at
most 120 functions and methods together, and at most 700 statements of its own, read whole, is a
vocabulary: types with little behaviour are a contract that others share, and the size of a contract
is no mix of responsibilities by itself. A method counts when it has a body, however short: one that
passes a call on in a single expression is still a behaviour. The functions, the methods, the types
and the statements of generated files and of tests are not counted. It stays listed as Low, also in
a package declared Core, because its types may be the contracts of many subjects, with a sentence
that says what would make it count again. A package with a file that was not read, one for another
platform included, is not taken for one, since the code of that file was not counted. The six
packages of the kind that the readers judged false run 0 to 383 statements, and the lowest that was
judged true 2,177; any total from 450 to 966 gives the same result on the eleven projects of
validation, and 700 is the number that was fixed on seven of them before the last reading, kept for
that reason. A total and not a limit for each type, because a limit for each type can be diluted by
adding empty types, and with a total no added type makes a finding lighter.

The first form of the rule counted only the statements, and a review found what it let through: a
layer of 125 services with 625 methods of one expression each, 630 statements in all, was told as a
vocabulary, while the same layer with two local variables in each method was High. The packages that
the rule lowers on the eleven projects have 0 to 109 functions and methods together, and the lowest
that was judged true has 201. The limit is the one that the functions already had; a limit for the
methods alone would allow twice the behaviour. A method with an empty body counts too, so a package
of many types with a marker method each, as a syntax tree, is not told as a vocabulary. This is a
known edge: none of the packages that the rule lowers has such a method, and leaving those methods
out of the count would change the result of no package of the eleven projects, so there is no
evidence for an exception.

How it can be gamed, and what stops it:

- *Joining statements into one long expression* lowers the statements, but not the methods: this was
  the case of the services. Below 120 functions and methods it still works, and it shows in a
  review.
- *Joining many methods into a few long ones* lowers the methods, and the limit of statements counts
  what they run.
- *Adding empty types* changes nothing, since both limits are totals.
- *Moving code to another package* is the split that the issue asks for.
- *Leaving a file out of the reading* makes the package one that was not read whole, and so no
  vocabulary.
- *Marking a file as generated* takes its types and its functions out of the size too, and shows in
  a review.
- *Writing the behaviour as function literals in variables* escapes the count of methods, and only
  the limit of statements holds it. This is open: 125 services written so are still Low, at 626
  statements, and counting the literals would bring `provisioning/v0alpha1` of Grafana, which was
  judged false with high confidence and has 12 of them in its variables, to 121.

**What the findings were worth when they were read (spikes 107, 111, 112 and 117).** Three coding
agents that did not see one another's verdicts read the code behind 117 High and Medium issues of
eleven projects: Helm, Jaeger, Grafana, xp-mcp-server, etcd, Prometheus, the GitHub CLI, containerd,
traefik, hugo and gitea. Where two read the same issue they agreed on 45 of 52. With the issues that
have no agreed verdict left out, 17 of 24 High issues were judged true and 33 of 82 Medium ones, and
every project that is a C by a High issue has at least one High that was judged true. So a High
issue is worth reading first, and a Medium one is a place to look and not a verdict; the detectors
and the grade were left as they are but for the two rules that the readings passed, the vocabulary
above and the test support below. The readers were agents and not the maintainers of those projects.
Two rules were fixed before the last reading with their measure — lower no issue that was judged
true with high confidence, and at least half of the false ones — and failed it on four projects that
nobody had read: a wiring package (a High Efferent Coupling of at most 700 statements told as Low)
lowered 2 of 12 false issues and one that was true, and a list (ten functions of one signature
counted as one) lowered 1 of 8 false ones and three true ones. The first had looked certain on the
seven projects on which its number was chosen.

**High efferent coupling.** A package that depends on more distinct packages of the project than
`max_dependencies`, 30 by default (ADR-004), has a base severity of Medium, and of High above twice
that. An entrypoint is only Low, whatever its volatility. In Go an entrypoint is a `main` package,
or a package that only `main` packages import.

**High afferent coupling.** A package with more distinct packages of the project depending on it
than `max_dependents`, 20 by default, has a base severity of Medium, and of High above twice that. A
prelude package is not reported.

**A package that is wholly test support makes no issue and counts for none (story 120)**, as a test
file: a `_test.go` file makes no coupling, issue, dependent or size, and only its imports are read.
A package is test support when no code of the product imports it, also not a file behind a build
tag, when it is no command, and when each file of it that is no test has a declaration that takes
`testing.T`, `B`, `F`, `M`, `TB` or `PB`: a function or a method by the type of a parameter or of a
result; the receiver tells nothing, as its type is always one of the package, whose own declaration
is asked in the file that has it. The sign is asked of each package by its directory, and an import
of a path that several packages of the project have keeps them all in the product: as first written
it was asked by the import path, and a package of another module of the repository with the path of
a product package, and the sign, took the product package out of the grade, so that a gate passed
from D to B (the review of round 18). A package whose import path another package of the project has
is never test support, and a note names it: the review of round 20 found an issue of such a package
told as resolved, with the directory of the other, since the model had one place for each import
path then, which bug 130 corrected (ADR-006). Where a `use` or a `replace` in the analyzed directory
names a directory outside it, the code there is not read and may import any package, so no package
is test support, and a note names the directory; it does not hold the grade, as the rest of a module
whose `go.mod` is above the directory does not either. The price is paid only by the analysis of a
part of a repository: of 18 such parts of the eleven projects none changes its grade, and in 4 of
them one to three helpers count as product, as in `etcd/server`, from 160 to 163 couplings. A
`go.work` above the analyzed directory is not read: it is often one person's, so the same directory
would give different answers, and the copy of a revision does not have it. So one module of a
workspace that is analyzed alone still sets its helper apart (bug 134). Not taken for the sign, each
tried on the eleven projects, where none moves a grade or an issue: a type that is declared as a map
or a list of a type of a test, or with one as its type parameter, as `type X map[string]testing.TB`
— though a function with such a parameter, and a struct with such a field, have the sign; a file
that Go never builds, as `_x.go`; a file for another platform that has the sign itself; a file with
only methods of a type that holds a test in another file; a table of `func(*testing.T)` in a
variable; and an import with a dot. Each one more is one more way to take code out of the grade. An
import of `testing` is no sign, as code of the product may ask `testing.Testing()`: as first written
it was the sign, and a review found that one such import, or one `var _ = testing.Short`, took a
package of the product out of the grade, and a gate then passed from D to B. Where code of the
project was not read, no package is test support, as that code may import it, and a note names those
that would be; so a change that removes a package that is still imported makes all test support
count as the product, with its issues as new, until the project compiles again. When nothing else
would be left, all is product. The outputs name the packages that were taken so, in a note. On the
eleven projects this takes 44 packages and moves no grade, with either sign. An issue that is gone
because its package became test support is told apart: it is not resolved, and it fails no gate; in
the other direction the issues of the package are new, and the gate fails. A package that only
`main` packages and test support import is an entrypoint, so its High Efferent Coupling is Low: of
the eleven it happens to `tests/robustness/traffic` of etcd, and no issue moved. The two issues that
it was made for, both judged false, are gone. *Its price is two cases.* A third issue went with
them, which one reader judged true: a hub of Grafana with 21 dependents against a limit of 20, one
of them a helper of tests; with exactly 20 in the product it is not above the limit, and counting
test support as a dependent would make test support and test files two things. And a write from
`models/unittest` of gitea, where two of eight files import `testing`, still counts as High though
it was judged false. *Rejected:* a package where some file imports `testing`, which would have
reached twelve issues, most of them judged true; and a library such as testify as the sign, since it
can be used outside a test and a list of libraries would have to be kept. *How it can be gamed:* a
declaration that takes a type of `testing` in every file takes a package out of the grade, but only
one that nothing in the product imports and only where all the code of the project was read, at the
cost of a dependency on `testing` in code that ships; a reviewer sees the declaration in each file,
the note with the name, and the issues in a list of their own, which are not resolved.

**A hub is weighed by what its dependents use.** What the packages that depend on a hub know of it
is what they refer to. So the volatility that decides the severity of a High Afferent Coupling, when
it comes from the history, is given by the commits of the window that changed a declaration that the
package exported before the commit and that another package of the project refers to today, by the
limits that the commits of a package have (0 to 5 Low, 6 to 25 Medium, 26 or more High) and with the
same rule for a history that is cut. A function or a method counts by its signature, a type by what
it exports, a constant or a variable by its type and its value, and a field or a method that the
source names counts as a use of its type; a body, a comment, a tag of a field, a name that is not
exported, the name of a type parameter and a test file change nothing, and the files of a package
are compared together, so that a declaration that moves to another file is no change. A tag is left
out by choice, in a type with a name, in one that is written out and behind an alias: it changes
what reflection reads, as the name of a field in JSON, and what is the same type only among struct
types without a name, so the packages that use the type go on building. Each is compared with its
kind, and with what the names in it stand for in the package: the target of an alias, what a type is
defined as, what is embedded, and the package that an imported name comes from. An alias is written
as what it stands for, so another name for the same type is no change, and another type behind the
same name is one. Each type is looked at once, however many aliases lead to it: as first written a
chain of aliases, each a struct with two fields of the next, doubled the time of every output at
each level, 1.3 s at 18 levels, where 60 now take 0.03 s (bug 131). A part of a text of more than
4096 bytes is written once, and is stood for by a digest of its own text. In the review of a change
the revision is read with the paths that its packages have now — a package of the revision is the
one that is in the same directory now, when its old path is of no package now — so the path of a
module is in no text of a type, and decides neither an order nor a digest. A text has the words, the
signs and the literals of a declaration, and none of the lines of the printer, so that a type
written out inside another is the same as its alias. A constant is written as its value each time,
as an alias is written as what it stands for, and a length as its number wherever the constants of
the package give it. A name that is not the same on each system is written beside its values. So one
type has one text and another type another, whatever the order in which they are met and the names
that lead there. As first corrected a long alias was stood for by a number of order, and the review
of round 22 found a hub whose callers stop building told Low, and three shapes with nothing changed
told Medium; a search against the build of before, of 60,000 pairs of texts, 202,671 variables and
397 whole histories, then found no answer that differs. The review of round 23 found the next one in
the review of a change, where the texts of the revision were made with its own paths, which had
decided an order and the digests before the paths of now took their place: a variable whose type
embeds two long interfaces that start alike was told as changed for others when its module only got
another path, in 2 of 8 paths, and two short interfaces of two modules in 9 of 12 (bug 131). And
older than both: a length that a constant gives was written as a number of order, so that `func
A([n]int, [3]int, [q]int, [q]int)` and `func A([n]int, [m]int, [4]int, [m]int)` had one text and a
hub whose callers stop building was told Low, and a type written on several lines inside another
differed from its alias by its indentation, a change that is none (bug 142). A search of 100,000
pairs of texts against the build of before, with the checker of Go asked which types are the same,
found no pair told as the same where Go says another. The review of round 24 then found a short
struct as the only field of another counted by its alias, since the printer of Go writes it on one
line; two names whose values the files of two systems swap, with one text for two signatures; and a
rune of a backquote taken for the start of a string. In 120,000 pairs against the checker of Go no
two types have one text now, where 879 had, and 3 are told as changed though Go says the same, where
1,257 were, 127 of 158 that were read being a length written as its formula. The review of round 26
then found a length that rests on the size of a word taken as that of 64 bits, and a type that is a
struct on one system alone taken as one on all. A length is written as its number where the
constants of the package give the same one with words of 32 and of 64 bits, and as its two numbers,
that of 32 bits first, where they do not: Go has no other size of a word, so another formula with
the same two is the same text. Where a word of 32 bits has no place for a value, or where the length
also rests on a name that is not the same on each system, the formula stays, and another one with
the same values counts. A type stays a name, as a struct whose fields others reach, only where it is
a struct on every system. In 45,000 pairs against the checker of Go none is told as the same where
Go says another, and 13 are told as changed though Go says the same, where 229 were. What stays: a
type that is defined by the name of another is not the same text as one defined by what that name
stands for, so `type k int` changed to `type k T`, with `type T int`, counts though Go takes the two
for the same; a name that differs by system and that others do not see counts when it is only
renamed; and when the files of two systems swap the values of one name, with the signature as it
was, the change is not counted, since the texts do not say which value is of which system. A struct
inside the length of an array, as in `[unsafe.Sizeof(s{})]byte` or in `[len(v.F)]byte`, stays a
name, so a change of its fields that changes the length is not counted. The elements of an interface
and the terms of a union are put in order by the import paths of what they name, never by the names
that a file gives to its imports: as first written the order was decided before the paths took the
place of the names, and a hub whose seven commits only gave an import another name was told Medium
(bug 146). In 12,000 declarations, each written with five other sets of import names, the text is
the same in all 60,000 comparisons, and another package in the place of one is told in all 9,652. A
name before a dot is of the import whose path ends in it, or of the only import that the count of
the file leaves, as Go refuses an import of which nothing is used. As first written it was taken for
the one that had the name anywhere in its path, so beside `go-x`, whose package is `kit`, a change
of the path of `go-x` was looked for in `kit-tools` and not counted (bug 148). A name that may be of
more than one import is written with all of them and with itself: a change of any counts, which can
only add commits. A name that the file itself declares, as a variable of a function, is not taken
for an import, whatever the end of a path is. The limit: the end of an import path is taken for the
name of its package, so where it is not, a change may still be missed. Three shapes still count
though nothing changed for the others, all in the safe direction: a type of the package is put in
order by its own name, so one that others do not see, and that only gets another name, may move an
element; an alias in an interface is written out, so it is not the text of the interface that it
stands for; and a constant set from a name of another package has another form when its import goes
between a name and a dot. A chain of defined types, or of aliases as type arguments, still doubles,
in the checker of Go itself: `go build` takes 13.6 s at 24 levels of the first. A function that a
variable is set to is compared by its signature, and one that is called there by what it gives. A
struct that is only the type of something stays a name, since who reaches its own fields uses the
struct itself. Not so for a member that is promoted: a field or a method of an embedded type,
reached through a value whose type the user never writes, as in `x := h.New(); x.V`, is a use of the
embedded type and of no other. So a change of what a type embeds, or of what it is defined as, is
not counted for such a user, though it is for one that writes the type: the review of round 21 found
it, in code that stops building, and comparing the texts would not see it either, since the text of
the function is the same. What Go takes for the same, as `any` and `interface{}`, parentheses around
a type or another order of the terms of a union, is no change, nor is another path for the whole
module. Not followed: a field or a method that a variable of a type that is not exported is asked
for, as in `var X = def.T` or `var X = d.Mk()`. Values are compared as they are written, so `const X
= 3` changed to `const X = a + 2` with `a` as 1 counts, and so does a variable set to a function
that is written in place where before it was set to one by its name. A type that no longer satisfies
an interface of a dependent is not counted unless a dependent names the method, and an alias of
`any` embedded in an interface counts where a plain `any` does not. A new type of the package that
is called `string` or `int` changes every signature that uses that name, as it does for Go. So does
the commit that takes such a declaration away, and a struct with such a name counts as any other
type. As first written only the names that both sides of a commit have were compared, and neither
was counted; and a struct stayed a name in the text, so `type error struct{…}` was taken for the
`error` of Go (bug 159). A declaration that takes a name of Go counts for what names it by its text,
and not by its type: adding or removing `func min(a, b int) int` counts for `var V int = min(1, 2)`,
and `const nil = 0` for `var V any = nil`, though the type is the same; `const iota = 7` is not
counted. A struct stays a name in the text of what rests on it, so a constant or a length that is
the size of a struct of the package, as `const C = unsafe.Sizeof(t{})`, does not count when a field
of `t` changes; who uses the field itself is counted for it. The review of round 20 had found a
variable set to a function by its name, and an alias whose target changed, not counted: of the
eleven projects no hub moves by their correction. As first written the texts were compared, and the
review of round 17 found that a change through a declaration that is not exported was not counted
(stories 50 and 86); on the eleven projects no grade moves by it, and two hubs go from Low to
Medium, `ghtelemetry` of the GitHub CLI and `apimachinery/identity` of Grafana. An exported member
of a type that is not exported counts when another package uses it, as it does through a value that
a function gives; a new name for such a type does not, since no other package writes it. What is
only added puts nobody at risk, because nobody could use it, and neither does what no package uses.
A declaration that only takes another name is the same one, and is followed with its methods.
Generated files are compared like any other: whoever wrote a declaration, its users depend on it.
The two versions of each file are compared with the parser of Go, and the finding gives both
numbers. A commit of which a version of a file could not be parsed counts as one that may have
changed what is used, and the finding says how many those are: what was not read lowers no severity.
After such a version, which may hide a new name, each earlier commit that changed any declaration of
the package counts in the same way. And where the earlier versions of the files cannot be read at
all, as in a clone that has the commits and not their files, every commit of the window counts, the
wide ones too, and the finding says so: in such clones of the corpus five hubs of Grafana and one of
Jaeger are Medium where the rule of the narrow commits alone read Low, and no grade moves. Only the
hubs above the limit are read this way; a god package and a High Efferent Coupling keep the commits
of the package, since what they tell is inside it. In Grafana, none of the 435 commits of its hub of
162 dependents changed a declaration that another package uses, and 125 of the 192 of its hub of 274
dependents did. One limit is known: a function that is not exported and is reached with
`//go:linkname` does not count for a hub when its signature changes; the strong coupling itself is
reported.

What others use of a package is not wholly known when a name that they use was not found in what
was read of it — its file is left out by the configuration or by a sparse checkout — when a name
that stands alone may be of it, or when nothing tells what a file that imports it uses. Then every
commit of the window that changed a declaration that the package offers counts, the wide ones
included, and the issue says how many names were not found; it never says that nothing that they
use changed. A commit that changed only the inside does not count: the history has the earlier
versions of the files that were left out. With the generated files of Grafana left out, this gives
its 59 hubs the severity of the whole reading, where three were too low before; counting every
commit of the window, as first asked, makes High a package that 162 others use and of which no
commit changed what they use. A name that a package of the same module, read whole, does not have
is a mistake of the code, and does not count.

The same holds when a declaration that others use rests on a type of the package that was not found:
they reach its methods and fields through the value, and those are of no reference. A declaration
rests on a type that it gives: by a result, by the type of a variable, a constant or a field, by
what a list, a map, a channel or a type argument holds, by an alias or a definition, and by what it
embeds. What a function takes is given by the caller, and does not count: who passes a value has it
from another declaration, or writes the name of its type. The direction turns at each function that
is a parameter: what a callback or an iterator is given comes from the package, and a declaration
rests on it. As first written no parameter counted, and the review of round 13 showed a package told
as stable whose iterator, written as a function that takes a function, gave a type of a file that
was left out (bug 92). Nothing types what was not read, so this is what the text of the declarations
says, in a package that was not read whole. The issue says how many such declarations there are and
names one. With the generated files of Grafana left out, and also with every `types.go` and
`model.go` out, the hubs keep the severity of the whole reading. A field or a method that a type
does not have in what was read is a name that was not found, and counts as one (bug 93): others call
`kit.New().Do()`, the type that `New` gives is read, and `Do` is in a file that was left out. Where
the type embeds one from outside the project, the name is taken as the outside one's in a package
that was read whole, and counts where a file was not read: with the generated files of Grafana left
out, both owners occur on the same types.

A package is read whole only when no file of it that could be built with the read code was left out:
excluded, unreadable, not checked out, or behind a build tag that some choice of tags satisfies for
the platform of the analysis (ADR-006). A file for another platform does not count since bug 109: a
name counts as not found only where a file that was not read could declare it for the platform of
the analysis, and such a file makes no commit count. As first written any file that was left out
did, and names were told as not found in code that compiles, when a type embeds one from outside and
its package has a file for another system. A test file is not of it, since no other package can use
its names, nor is a file that says another package name. The review of round 12 found that a name
declared only in a file behind a build tag still let its package read as stable; no hub and no write
of the four projects of validation moves by the correction. One limit is known and left: a method in
a file that was not read, that hides one of an embedded type, is tied to the embedded one.

**What a sentence says is true of the code (bug 110).** A sentence that gives the commits of a
package names the package. A count of dependencies or of dependents leaves out what only generated
files import, and says how many. The reason of a grade names a dimension only when the issues about
how two packages are coupled weigh more than those about the size of a package or the number of its
couplings, which are about no dimension; with every coupling balanced it says so. The score is the
mean of the couplings and the grade comes from the issues, and each says so where the two stand
together, as in the first line of the report. A High Efferent Coupling names the dependency that at
least half of the counted commits of the package, and three, changed too: that is evidence of the
history and weighs nothing. Six sentences of the outputs said something else on the four projects
that were read last; no issue, severity, grade or score moved by their correction on the eleven
projects of validation.

**A wide commit is no evidence.** A commit that changes Go files that are not tests in more than 8
packages (directories) counts neither for the commits of a package, nor for a file, nor for a pair
of files. A commit changes a directory when it adds, modifies, renames or deletes such a file of it,
so a removal across nine directories is as wide as an edit across nine. What is no part of the
project counts for no width (bug 118): the packages under `vendor`, under `testdata` and under a
directory whose name starts with `.` or `_`, by the one rule that the reading has, so that a package
there that a read file imports does count; and a commit that changes only such files is not counted
at all. As first written every directory with a Go file counted, so a project that vendors its
dependencies had its commits told as wide by what an update of a dependency changes: on containerd
24 commits were wide where 7 are, with no issue, severity or grade moved there nor on the other ten
projects of validation. The history says how many commits of the window it left out for that, and
the report shows it. A wide commit counts for one thing: the declarations that it changed and that
other packages use, for the weight of a hub and for a write of a variable; and where what it changed
of a package could not be read, it counts for that package as any other commit does. A sweep changes
none, and a change of a hub that is made with its users is the cascade that the finding warns of: of
the 32 wide commits of Jaeger and Grafana that changed such a declaration, all changed a package
that uses it (spike 59).

**A history made mostly of wide commits is no evidence at all.** When more than half of the commits
of the window that changed Go files, tests aside, are wide, the width is how the project works and
not the mark of a sweep: a package that no narrow commit changed is not thereby stable. The history
then gives no volatility and no pair of files, as if it had not been read, and the report says how
many of how many commits were wide. A checkout with a single commit is this case: its one commit
adds every package.

**Volatility from git.** The volatility of a package is given by the distinct commits of the window
that changed a Go file of it that is not a test, wide commits left out: 0 to 5 Low, 6 to 25 Medium,
26 or more High. When the history is cut by the edge of a shallow clone, that number is a lower
bound: 26 or more is still High, and with fewer the volatility is not known. It is not known either
when no history was read.

**Hidden coupling.** The numbers of the original stay: a pair of files of two packages that changed
together in at least 3 commits, with a ratio of at least 0.5, in commits of at most 8 packages and
50 Go files; High when the ratio is at least 0.8 over at least 8 commits, Medium otherwise. A pair
is not reported when its packages are adjacent, when either refers to the other, when a test file of
one imports the other, or when either is an entrypoint: a tie that the code shows is not hidden. Nor
is a commit evidence of one when one of the two packages imported the other before or after it, by
any Go file of the package, tests included: the tie was in the code then. The ratio keeps all the
commits below it, so leaving some out never raises it; a commit whose files the repository lacks
stays as evidence, and a note says of how many pairs that is so. On the corpus this takes away five
pairs that spike 53 had judged false, and none that it had judged true (story 56). It is reported
once per pair of packages, with its worst pair of files. Only the source files that the project has
now make a pair: a generated file, a file that was left out and a file that no longer exists do not,
because two files that a tool writes together say nothing of the code that people write.

A hidden coupling is a diagnostic, as an accidental volatility is: it is listed, with its files and
its commits, and counted neither for the grade nor by a gate; among the issues of one severity the
diagnostics come after those that count. Two spikes read the commits behind 46 hidden couplings, in
two windows of six months: with the best rule that held in both, 16 of the 36 that could be decided
were true (spike 53). Co-change is evidence of the history for a person to read, and a finding that
is false more often than true cannot weigh on a grade. In the original it counts for the grade.

**Accidental volatility.** A package of a Supporting or Generic subdomain whose days with a change
reach the third quartile of the days of the packages that changed, and at least 6, when at least 4
packages changed. A day is the one, in UTC, of the date by which a commit is in the window, and the
commits are those that count for the volatility of a package. It is Medium and a diagnostic: listed,
and not counted for the grade, as in the original. The original counts commits, and commits measure
how a project cuts its work: the two findings of this repository were packages written in some forty
commits of a single day (spike 41). Days need neither the date at which a package was born nor a
list of the packages that moved, and a package rewritten in an afternoon is no finding either. With
a history that is cut the days are a lower bound, as the commits are. Every other finding, and the
volatility of a package, still count commits.

**Primitive obsession.** As in the original: a function with at least 3 parameters of basic types
that are at least 60% of its parameters is Low.

**Global complexity and cascading change risk.** The quadrants of the original, for a coupling that
is strong (Functional or Intrusive, ADR-007) at the distance `DifferentPackage`. With High
volatility it is a Cascading Change Risk, High, and its description says whether that volatility was
declared (a Core subdomain) or comes from the history. Otherwise it is Global Complexity: Medium
with Medium volatility, Low, as acceptable, with Low volatility, and High when the volatility is not
known. The exemption of the original for the facade at the root of a crate is not carried: in Go a
name that a package only passes on is referred to where it is declared.

A coupling that is strong only for writes of variables of the other package shares only these
variables. Where the history was read, the project declared nothing, and no commit of the window,
the wide ones included, changed the type or the initial value of any of them, its volatility is Low,
however much the two packages change: the commits around a variable say nothing of it. Where a
commit did, the volatility is the highest of what the commits of the two packages give, as for any
coupling with a write (ADR-007), and what the number of commits that changed the variables gives, by
the same limits (0 to 5, 6 to 25, 26 or more). The count raises and never lowers: two packages that
change much, with a variable that one commit changed, are a Cascading Change Risk, and twelve wide
commits that each changed a variable between two quiet packages are Medium. A variable that the
window only added did not change. A write changes what its path names, so the commits that count are
those that changed the variable or a type of the project that the write goes through or writes — the
type of the variable when it has a name, and the type of each field, element or key on the way —
each commit once, and the finding names the types. A variable declared without a type takes it from
what its first value names: the commits that changed that function, method, variable or constant of
the project count as those of the variable, exported or not, and the finding names it. A function
writes the type of its result, so nothing is followed beyond it; a variable set from another is
followed to the end (bug 97). A type from outside the project has no history here and counts for
nothing. A type argument counts where the write goes through what has it, and where the whole value
is written, as who writes it makes it of the arguments. As first written only the declaration of the
variable was looked at, and the review of round 12 showed a write of a field of a variable whose
type has a name told as Low, with thirty commits that changed the type of that field. The five
writes of Helm and of Grafana that the rule had lowered go through no type of their project, and
stay Low. In a history that is cut, no change seen is not known, and not Low. Each package on the
way of a write gives what is known of it: what the project declared of it or, where it declared
nothing, the commits that changed what is on the way. The highest counts, and the sentence names
what gave it. What is declared of a package says nothing of the types of other packages behind it.
An Intrusive coupling, a coupling that is strong for another reason, and a history whose earlier
files cannot be read are weighed by the packages. The package of the variable is read as a hub is.

A write is lowered only when all that it goes through was found: the variable, read where it is
declared, and every type on its way, read or from outside the project. What was not found may lead
to more, which nobody can follow, so the two packages weigh the write then, by all their commits, as
before this rule, and the issue says that nothing tells every type. The commits that changed what
was found, or the declaration in the history of a type that was not, may raise the severity and
never lower it. A package of the project is one whose import path falls in a module of the project,
read or not. The rule was wider at first — a type that was not found counted by the commits that
changed what its package offers — and failed three reviews, each on another corner: a type whose
name was known and whose file was not, a type of a package of which nothing was read, and a way that
goes on behind such a type. Its writer said that it could not be made whole, since a type that was
not found hides the rest of its way, and the owner accepted the narrower rule on 2026-12-24. Its
price was measured with the files that declare the written variables left out: the six writes of
Helm and of Grafana are then all weighed by the packages, and five are above what the whole reading
gives, three of them by this rule.

**What counts as found (stories 86 and 50, as corrected after the review of round 15).** A type is
found when its declaration was read, or when it is from outside the project, a published version of
a module of the project included. A type that is worked out from such declarations is found too: the
write is followed through them, and the commits that changed one on the way count. Where code from
outside may lead to several of them, each counts. A package is from outside only when every place
that the project has for its module is a published version: where a `go.work` or the `go.mod` of
another module of the project puts it in a directory, it is of the project, and a type of it that
was not read is not found (the join of these stories with bug 94 found a write that went to Low
while the note still said that the package was not read). A written field is never a method, and a
type that was read has all of its own fields in its declaration. So a file that was not read changes
nothing of where a written field is. A field that is not found rests on an embedded type that was
not found, on a declaration that cannot be parsed, or on another version of the module of the type.
The review had found two writes raised to High with every type found: one through
`Box[http.Client]`, and one through a field that comes from `http.Server`, in a package with a file
for another platform. On the eleven projects of validation no write moved by the correction.

A severity of a write may still be too low. Two quiet packages give Low to a write whose way was not
found, though what is behind it may change often, and the issue says so. A name that a package read
whole does not have is taken as a mistake of the code, and may be of generated code that is not
committed. The length of an array that is a constant that changes, the types in the signature of a
variable of a function or an interface type, and the types of the fields inside the type of a whole
variable are not counted. And it may be too high. When the file of a variable, or of a type on the
way, is left out, all the commits of the two packages count. A generic type with an argument that
was not found still counts whole, whatever field is written; an argument from outside the project is
found, and no longer does. What is passed to a function from outside the project counts for the
variable that is set from it, as the function may give it back. A type that a file gets by a dot
import from outside the project counts as not found when the package of the file was not read whole.
Nothing is told of a write by a method, through a pointer that a function gives, through a local
copy, or after a type assertion, a call or a conversion.

A commit with a version of a file that cannot be parsed may have changed a variable only when that
file declares it in its last version before the break that can be parsed, or in the first one after
it: a variable that neither has is declared in another file, where a change of it is seen. In Helm,
two commits that broke and mended `pkg/kube/statuswait.go` made the write of
`ManagedFieldsManager`, declared in `client.go` and never changed, a High issue and the grade a C
in windows of 15 months and more.

The owner confirmed on 2026-12-24 that a write is weighed by the commits that changed its variable.
On the corpus, five writes go from Medium to Low, each read in its code and with no commit that
changed its variable: in Helm the redirection of the warnings (`chart/v2/util.Stderr`), and in
Grafana `web.Env`, `xorm.DefaultPostgresSchema`, `setting.IsEnterprise` and the seven build
variables of `setting`, all settings written once at the start. No grade moves. No write of the
corpus has a variable that a commit is known to have changed, so the part of the rule that raises a
severity rests on constructed cases alone.

**A volatility only lowers a severity when it is known.** Every finding that is weighed by the
volatility has the severity of its worst case when the volatility is not known: the base of a
structural finding, and High for a strong coupling to a distant package. So a run without history,
or on a shallow clone, never gives a milder finding than the same run with the history.

**The grade** is computed as in the original, from the issues that are not diagnostics, after the
default filter and the removal of duplicates, over the number of internal couplings. Two rules are
added. The grade is an A only when the volatility of every coupling between packages of the project
is known: otherwise it is a B at best, as it already is when there are too few couplings to judge,
and the reason for the grade says how many volatilities are not known. And the grade is a B at best
when Go files of the analyzed directory are not on the disk because the checkout is sparse: the
reason says how many, and every output has one note with the directories that are left out and how
to have them. The shop of the tests is a D when it is whole, and read as a B with one directory left
out and no word about it: without the limit, leaving a package out of the disk would buy a grade.
The owner confirmed the limit on 2026-12-24.

A third rule is of the same kind, and narrower. A submodule below the analyzed directory that is
not checked out is told in one note in every output, with how to have it. The grade is a B at best
only when what was read shows that the project is built with its code: a local `replace` of a
`go.mod` or of a `go.work` that points inside it, a `use` of a `go.work` that points inside it, or
an import whose path, from the module that holds it, falls inside it. Without such a sign the note
is all. A module that a `go.mod` requires by a published version is no sign, even when its
repository is that submodule, because the build does not take it from there; neither are
`.gitmodules`, a `go.mod` of the parent, nor a pattern of the configuration, which is declared and
not observed. For a sparse checkout the index says which Go files are missing; for a submodule
nothing of the parent says what is in it, and Jaeger measured the difference: it has two
submodules that are not checked out in the clone that is analyzed, its build takes neither, and a
limit for every such submodule would have turned its A into a B. A case made for it is a D with the
submodule on the disk, was an A without it, and is now a B. Both sides of a comparison and each
point of a series lack the same submodules as the checkout. A submodule that the configuration
leaves out is neither told nor weighed. The notes are three and share their words, so that they
cannot contradict each other: a submodule with which the project is built and that is not checked
out, which is the one that limits the grade; one that is not checked out and of which nothing says
that the project is built with it; and a module of another repository that is on the disk and was
not read as the project's (ADR-006).

A submodule is checked out when git says that its directory is the root of a repository of its
own, and a file of the index of that repository is on the disk. Whatever else is in the directory
is not the submodule: its note and the limit of the grade stay, and a Go file there is read as one
of the project and told as such. As first written, a submodule was taken as not checked out only
when its directory was empty, and the review of round 12 showed what that bought: one stray file
there — a `.DS_Store`, an empty Go file, a plain file in the place of the directory — gave an A
with no note, and a gate that asks for an A passed. Where git does not answer about the directory,
it is taken as checked out when it has more than the mark of a repository, since saying that it is
missing could be untrue.

A fourth limit rests on the same evidence with no index needed to see it (bug 94): a package of the
project that a file that was read imports, and of which nothing was found to read — generated code
that is not generated in the checkout, a copy of a project with no `.git` whose submodule is not
there — is told in one note in every output and allows no grade above B. So does a package of a
module of which nothing at all was read, which no note named as first written. A package that the
configuration leaves out and that is not there is told in a note of its own and does not change the
grade, as the person chose to leave it out: the review of round 15 found that it bought an A with no
word. What another note tells as not read is not counted again: a file for another platform, one
that the configuration or a sparse checkout leaves out, a submodule, a directory that cannot be
read; nor is a package that only a test imports. None of the four projects of validation has such a
package, so no grade of them moves. In a comparison, such a package of the revision is told in a
note of its own. What couples others with a package of which nothing was there to read at the
revision is told as new only where the code of the revision used nothing of it; where it did, that
use decides: one that only reads leaves a new strong coupling new, and any other is not compared
(story 40). A package counts as code from outside only when every place that the project has for its
module is a published version, whichever module of the project names the place (bug 94). A `replace`
puts a module in the project only by a directory, and for the version that is required: one whose
right side has a version is a published place, where the review of round 20 found a false High. In a
`go.work` whose modules require different versions, a `replace` for any of them counts, though Go
would use only the highest. What a `go.work` that uses the module replaces goes before the `go.mod`
of the module, also when the directory that the `go.mod` names is not there: the review of round 21
found a module told as not read where Go builds with the published one. A `replace` to a version, of
a module that nothing requires, is still read as the project's own: Go builds no package of such a
module, so no project that builds has the case. `GOWORK=off` in the environment is not followed: the
`go.work` of the directory decides, so that one directory gives one answer on every machine.

After the review of round 13 that limit is of all the code that the project is built with and that
was not read: besides a package that was not found, a module that a local `replace` or a `use` names
and that is not there, a directory that holds only the generator of its code, code behind a link or
in a directory that is not searched, code in a directory that cannot be read, and what the sparse
checkout of any repository of the project leaves out, each repository below the root being asked for
its own (bug 101). The reason of the grade counts them as packages or modules with which the project
is built and that were not read. A package that only a published version has is code from outside,
and limits nothing. Where git refuses a nested repository, as one of another owner, or takes it for
none because its `.git` lost a part, its files are read as those of the project, and a note names it
with the reason and the remedy; when its own files say that its checkout is sparse, nobody knows
which Go files it leaves out, the note says so, and the grade is held at B. A sparse checkout with
no index is told in the same way, as git gives no error for it (bug 101).

A project with no coupling between its packages is a B at best, since there is nothing to weigh its
issues against, and its issues still lower the grade: a C with a High issue that counts, a D with a
Critical one, an F with more than three. The original answers B before it looks at the issues.

**The comparison with a baseline.** `--baseline REF` analyzes the same directory as it was at a
revision, with the options, the configuration and the present moment of the current analysis, and
tells the issues that are new, resolved and worsened, naming the commit that the revision is. Two
issues are the same when their kind is and their packages are. A package is first the directory
where it is, from the analyzed one, whatever the path of its module; an issue that no directory
finds at the baseline is then looked for by the import paths of its packages, among the issues of
the baseline that are left; and one that neither finds is looked for where the files of its packages
were, as said below. So a module that changes its path, its directory or both, and a package that
moves inside its module, keep the issues that their code shows. No issue is paired twice, the two
packages of a hidden coupling have no order, and the comparison says which module paths are not
those of the baseline and which packages are in another directory. An issue is worsened when its
severity is higher, its score lower or its count larger, as in the original: the count is the
dependencies or the dependents of a High Efferent or Afferent Coupling, the functions or the types
of a God Package, whichever is further above its limit, and the basic parameters of a Primitive
Obsession; the other kinds have none, and worsen by their severity or their score. A worsened issue
is told with what it was, and the comparison says which of its issues are diagnostics. A strong
coupling is one issue to the comparison whatever its kind became: a Global Complexity that became a
Cascading Change Risk is told as worsened, and not as one issue resolved and another new. The
revision is read from a copy of its Go files, written from the objects of git into a temporary
directory that is removed at the end, also when a signal ends the command: the original adds a
worktree to the repository of the person, and a tool that reads writes nothing there.

**A package that moved** (story 166, from spike 165). A package with the code of another directory
was a new one: a move with nothing else changed failed the gate where the volatility is declared,
and where it is not, its High God Package was told as resolved, beside 17 new issues and a grade
from C to A. Git keeps no moves, so they are inferred. **A package of now is one that was in another
directory when what the two declare says so** (`internal/relocated`). Both trees of a comparison are
read already, so nothing is asked of git, and it does not matter how many commits made the move,
whether a merge did, nor whether it is committed or the clone is shallow.

- A declaration is what stands at the top of a file: a function, a method, a type, a constant or a
  variable. It is in both packages when it has the same kind and name in each. Its size is the
  names and the values that are written in it, without those of Go itself.
- With the same text, but for the comments and the layout, all of it is alike. With another, only
  the words that both have are, and these count only where the two packages share 5 declarations or
  more.
- The two are one package when more than half of the smaller one is alike, in size. The smaller one,
  so that a package that grew is still found.
- A declaration that stayed in its directory, or that was there already, is of no other package: a
  copy moves nothing.
- **What another package of the revision has as much alike is no sign of a move**, whether that one
  lost a file or stays. Many projects have packages of one template, each with its `Repository` and
  its `Handler`: where one of them goes and another comes, what the two share is what those that
  stay have too. It counts only where nothing can be new in it: all of the package of now is in the
  other with the same text. Where the others that have it lost a file too, as in a family that moves
  together, it is enough that all of the smaller one is.
- What a tool wrote, by the line of Go or by a "DO NOT EDIT" before the package clause, is not
  looked at.

It was first inferred from the files that each commit removed and added, by their texts and, where
these were not the same, by their names. The review showed that **a name of a file is no evidence**:
`doc.go` and `types.go` are in many packages, and the High issue of one that a commit removed then
excused the new High of other code in a gate. In Grafana the commit `e383d7fd63` gave a package from
another with which it shares four names of files and no declaration. That rule is gone, with its
walk over the commits.

The second review showed that asking only the packages that lost a file was not enough: with
`orders`, `products` and `invoices` of one template, a change that removes the first and adds the
last passed a gate that it has to fail, while `products` was there to say that the code is of the
family. In Grafana, `timeinterval` was told as come from `templategroup`.

The numbers were chosen on the eleven projects, at 90, 180 and 365 days, by reading what each choice
paired:

| Tried | What it did |
|---|---|
| Only declarations with the same text | Loses most of the 24 packages of migrations of gitea, moved in one commit that changed a parameter of every function |
| The names of the declarations alone | Pairs `New`, `Run`, `Register` or `main` of any two small packages |
| The words in common, with no least number of names | Pairs packages of 1 to 4 such functions, up to 97% alike |
| Without leaving out what a family has in each package | Pairs the manifests of one application of Grafana with those of another, 6 times in a year, as they have 12 functions that are the same in all |
| Without the names of the imported packages in the text | Pairs two packages of Jaeger that are one line, `var NewFactory = other.NewFactory`, each of another one |

Over a year the rule finds 70 packages. It found 71 before the packages that stay were asked. The
one that went is a loss: `internal/storage/elasticsearch/dbmodel` of Jaeger, now
`internal/storage/v2/elasticsearch/tracestore/core/dbmodel`, has 23 of its 25 declarations with the
same text, and half of their size is in `internal/uimodel` too, from where its types were once
copied. No issue of the year changed by it. The files gave 75: 59 were the same with the same
origin, 12 are only found now, as `apps/live/pkg/convert`, whose clause and file changed together,
and 16 are lost. Of the 16, 7 are parts of a package that stayed or were written again, and these
are no loss: `frontendsettings`, `datasource/converter`, `publicdashboards/internal` and
`ngalert/store/rules` of Grafana, `migrationtest` of gitea, `prototestutil` of containerd and
`core/mocks` of Jaeger. A reader calls the other 9 the same package:

- `esclient/mocks` of Jaeger and `apps/alerting/rules/pkg/apis/manifestdata` of Grafana, which a
  tool writes whole;
- `apps/dashboard/pkg/apis/dashboard/v1` and `apps/folder/pkg/apis/folder/v1` of Grafana, a new
  version of an interface in the place of the one before;
- `modelmigration/v1_6`, `v1_7` and `v1_25` of gitea and `apps/live/pkg/orgchannel` of Grafana, of 2
  or 3 declarations that all changed;
- `internal/storage/elasticsearch/mappings` of Jaeger, half alike.

What is told of each form of a move is:

| What was done | What is told |
|---|---|
| A package renamed, committed or not, by a merge or by hand, whatever its files are called | Its issues are those that it had |
| Several renamed at once, with the same names of files | The same. Where they are alike too, each is given another one |
| A package split in two | Each part came from it. An issue that both have is the one of the part whose issue the report has first, and is new in the other; one that stays in the first directory is that of the directory |
| Two packages joined in one | It came from the one that is alike in most, or has only the smaller one in it if it was there already. The issues of the other are resolved, and a note says in which package it is |
| A move before the revision, or a move and its return | Nothing: both sides have it |

The directory comes first, then the import path, and the declarations last, as only they are
inferred: a package that has taken the place of another is compared with it. The outputs say that it
is inferred, and which package came from where; `--json` has every pair, with how many declarations
are in both and how many of these have the same text. An issue that such a pair, or one by the
import path, shows with a lower severity is listed in each of them with what it was. That is needed:
the commits made before a move count only for a file that is certainly the same (story 168, below),
so where the code changed much on the way and no volatility is declared the package looks stable, and
the grade may rise with no better code. For the same reason a note says how many of the resolved
issues have a package that is elsewhere now, as a hidden coupling rests on the history alone, which
is not followed.

Where an import may be of more than one package, one of these issues excuses another of the same
import. A package that came from elsewhere has that of the import where it was, and only when the
import is no more there and no other part of the package took it.

A pair that is wrong tells a new issue as an old one, and one that is missed tells an old issue as
new, which fails a gate that should pass. The second is the safer mistake, so what is in doubt is
not paired. **Known limits**, with what each gives:

- **a new issue that is told as an old one**, so that a gate passes. Each is rare, and each has the
  note that says which package came from which, for a person to read:
  - one package of a template goes and another of it comes, and the revision has no third one to
    show what is of the template;
  - two small packages share one large declaration, as the same `Config` of 12 fields in the `mysql`
    that goes and the `postgres` that comes. With 7 fields they are not paired;
  - a stand-in goes and the real package of the same interface comes, alike by the words of the
    signatures of its methods;
- **an old issue that is told as new**, so that a gate fails: a package that got another directory
  and mostly another text in one change, one of fewer than 5 declarations that all changed, as a
  function that got a parameter, one whose type was renamed with it (`user.UserStore` to
  `account.AccountStore`), one with little of its own beside what a package that stays has too, and
  code that a tool wrote and that moved, as `api/pb` to `gen/pb`, also where the issue is of another
  package that writes one of its variables. A note names the packages that are no more and those
  that are new with an issue of the same kind. A person moves the package in one change and writes
  it again in the next, or, where that cannot be, reads the note and lets the gate of that one
  change fail: the next revision to compare with has the package where it is;
- one package joined to another that was there already is known only by the files that came:
  functions pasted into a file that was there are not looked for;
- two packages that exchanged their directories and kept the names of their files are each compared
  with the one that was in their place;
- `--changed-since` still tells the declarations as gone from one package and added to another
  (ADR-008).

**What the files of a package did in another directory** (story 167). A comparison tells a move
since its revision; a person who has only the report or the gate learned nothing of one, and one
commit that renames `cmd/xp` of xp-mcp-server takes its grade from C to A. So the history follows
each file that is there now back through the commits of the window, and what is not committed counts
as one commit more, that nothing counts. A file that a commit removed and one that it added are one
file when they have the same text, or when they have the same name (`movesIn`) **and more than half
of the lines of the shorter one** (`followed`). The comments of a line, the package clause, the
imports and the brackets count for neither. A file with another name is followed too where it is the
only one, tests aside, that left its directory and the only one that came to the other, and nothing
but its package clause and its comments changed: so `old/old.go` becomes `fresh/fresh.go`. Every
output says how many of the files came with another text, and the documents name each file with the
path that it had and with whether it rests on the same text. The commits that a file had in the
directory where the window first has it, and in those on its way, are put beside those of the
package that it is in now. It is told only where the level of the volatility is another by them, or
would be: in a table of the report, in a note of each output that tells issues, and in a field of the
documents beside the commits that were counted. In a comparison, the note of the pairing says only
what follows for the issues of a package that this one already tells; the analysis of the revision is
told without. A volatility that the project declares is moved by no commit, so nothing is told there.
Story 167 only told all this. What counts since story 168 is below.

On the eleven projects that was five packages: `internal/storage/v2/elasticsearch` (2 of its 3 files,
11 commits that would be 26, Medium to High),
`cmd/jaeger/internal/extension/jaegerquery/internal/mcptools/internal/handlers` (8 of 10, 24 to 26,
Medium to High) and `internal/storage/elasticsearch/esclient/mocks` (its only file, 5 to 6, Low to
Medium) of Jaeger, and `pkg/services/pluginsintegration/pluginroute/appsettings` (5 of 15, 10 to 28,
Medium to High) and `pkg/services/apiserver/keys` (4 of 5, 3 to 7, Low to Medium) of Grafana. A note
on each package that is new in the window was left: 363 of 3,063 are, and 350 of those
are not High.

**A name alone is no evidence**, for a file as for a package: `types.go`, `repository.go` and
`doc.go` are names that many directories have, and one wrong pair brings the commits of another
file. This was measured on 91 states of the eleven projects, each three months from the next over
two years. With the names alone the note was there 74 times; with the lines it is there 72 times,
for 58 packages, on 438 files, 240 of them with another text. The two that went were wrong:
`pkg/apimachinery/validation` of Grafana, a new text in the place of an old one, and
`pkg/api/frontendsettings`, a small part of a file that was split. The four files that the commit
`e383d7fd63` of Grafana seems to move from one `informer` to another share less than a fifth of
their lines, and are not followed. Of 265 pairs with one name and two texts, 233 share at least 7
lines in 10 and 26 at most half: the measure has two heaps, and where between them the line is
changes little. The declarations, which tell a package, tell a file worse: the two of `keys` that
came from `provisioning/informer` had each of their types renamed on the way, and share most of
their lines and hardly a declaration.

The file with another name that is alone was added after a review, as the usual rename of a package
of one file was told by nobody. Over the same 91 states it finds 7 more files, 6 of Grafana and one
of cli, each the same by reading, and none of them wrong. No level changes by them, since the
packages of these projects have more files. It asks git for the texts of such files alone, and the
time does not show it.

There is no floor on the share of the files, as the half of the pairing. It would leave out right
ones, as `pkg/storage/unified/resourcepb`, with 2 files of 6 and no commit in place of 12, the one
move of two years that hid the severity of an issue; and what a floor was for, the wrong pair, the
lines leave out. The note says how many files of how many.

What it does not tell:

- the volatility of what others use of a hub, which weighs High Afferent Coupling. The commits are
  followed for it too, but the level that is compared is the one of the package;
- that a file is of a template. Where one commit removes a package of a family and adds another of
  it, the files of the second have the names of those of the first and most of their lines, and are
  told as come from there: `orders/repository.go` to `invoices/repository.go`, `cmd/export/main.go`
  to `cmd/lint/main.go`, and, on the code of Grafana, 4 of the 5 files of `timeinterval` from
  `templategroup`, whose 4 commits would be 6. Git calls some of them renames too, from 51% to 93%
  alike. The note says that they may be other files, and their commits are not counted;
- a move that a merge commit makes by itself, as the history reads no change of a merge; and one
  made in two commits, by which a file is added in one and removed from where it was in another.
  Nothing says that they were missed. A comparison with a revision before them has the move, as it
  reads the two trees;
- a commit made on a branch beside the one that moved the file, and joined after it: it stays with
  the old directory. In six months of the eleven projects there is none, and in two years 7 files
  have one or two;
- the move that a wide commit made is followed, and that commit counts for no package, as any wide
  one;
- in a shallow clone, what is before its last commits: the numbers are lower bounds, and only a
  level of High is known. In a partial clone without the texts, a file that came with another text
  is not followed, and a note says so; one with the same text is, as its version tells it. Where git
  cannot compare the working tree, a note says that a move with no commit may be missing;
- a file that came with another name and another text, unless it is alone and only its package
  clause and its comments changed, or with so many changes that most of its lines are others; a
  small file as `doc.go`, whose lines are all comments, when they changed; and one that was split,
  whose commits would count twice.

**The commits count where the file is certainly the same** (story 168, which the owner accepted). A
package that moved is as volatile as it was, and to take it for a stable one is a finding that is
wrong for every project. In clones of four projects of validation one commit that only gives another
directory to the packages with High issues took the grade from C to A: `cmd/xp` of xp-mcp-server,
`internal/cri/server` of containerd, `hugolib` of hugo, and `tsdb`, `storage` and `cmd/prometheus` of
Prometheus. Each keeps its C and its issues now, with the move committed or not. No threshold moved.

- **For both packages.** The commits that changed a file where it was, with their days and with what
  they changed of what others use, count for the package that it came to, and still for the one that
  it left. Counting only for the first lowered 6 packages at 39 earlier states of the projects. One
  commit that changed both the file there and another file here counts once. The Accidental Volatility
  of a package that a person classified counts them too. What others use of a
  package that files came to is read twice, with these files followed and as the directory alone has
  it, and the commits of both count, since a move that added a name to the package is a change of
  what it offers. So no move gives a package fewer commits, a lower volatility or the project a
  better grade: a test moves packages of generated projects, some more than once, and looks.
- **Only where the file is the same.** The rule that tells a move asks for more than half of the lines
  of the shorter text, and by it the files of one template pass for each other. To count, both texts
  have to have **9 lines in 10 of the longer one**, or the same text, and that has to be so also
  without the lines that another file of the project had when the commit was made: each file with the
  same name or the same text, and for a file with another name each one that is alone in its directory.
  What is left when their lines are taken away is what tells this file from them, and with nothing
  left it is not told from them. So a file of a template with nothing of its own brings no
  commits to any package, whether the others of the template stay or go with it.
- **Told, and not counted,** are the others. A note of its own says where the volatility would be
  another with their commits, apart from the one that says where it is another by those that count.
  The table and the documents have both, with each file and whether it counts. A recorded decision is
  not known by the first note alone (ADR-008).

Nine in ten was chosen on the 91 states above, of whose 971 files with another text 578 have it and
468 have 19 in 20. With 8 in 10 there are 738, and five more levels: `esclient/mocks` and `v1adapter`
of Jaeger, `modelmigration/v1_27` of gitea and `pkg/services/apiserver/keys` of Grafana, each a move
that is true. With 19 in 20 two are lost that are true too, `repository/local` and `iam/user` of
Grafana. What was weighed against them is what would be wrong. Of the 32,325 pairs of files of the
eleven projects with one name and in two directories now, which are two files by that alone, 3,976
would be told if a commit removed the one and added the other, and 1,549 have 9 lines in 10. Without
the lines of the others 118 are left, and 152 with 8 in 10. Nearly all of these are two versions of
one interface, as `v0alpha1` and `v1beta1`, where one that takes the place of the other is its
successor. The share alone does not separate a family; the lines of the others do. The `timeinterval`
that was told to come from `templategroup` gets no commit of it.

What moves on the eleven projects on 2026-12-26, against the command before it: 23 of 3,063 packages
have more commits, none has fewer, and one has another level,
`cmd/jaeger/internal/extension/jaegerquery/internal/mcptools/internal/handlers` of Jaeger, with 26
commits in place of 24, from Medium to High. No issue that counts changes its severity, and no grade
changes. The window ends today, so the numbers go down with the days. Three are told and not counted:
`esclient/mocks` of Jaeger, and `keys` and `pluginroute/appsettings` of Grafana.

At the 91 states above no package has fewer commits or a lower level, and no grade changes. 59 times,
for 48 packages, the level is higher: 51 times Medium in place of Low, and 8 times High in place of
Medium. One severity that counts rises, the High Afferent Coupling of `pkg/apimachinery/utils` of
Grafana two years ago, from Low to Medium: `resource.go` had come to it from `common/v0alpha1`, and 7
commits in place of 5 changed what others use of it. The packages are, with the most commits that
each had and has at one state:

- **Helm:** `pkg/cmd` (6, 45), `internal/plugin` (23, 27), `internal/chart/v3/lint/rules` (2, 20),
  `internal/statusreaders` (4, 8), `pkg/chart/v2/loader` (4, 10), `pkg/repo/v1` (3, 6).
- **Jaeger:** `internal/storage/v2/v1adapter` (9, 35), `internal/storage/v2/elasticsearch` (11, 28),
  `storage_v2/v1adapter` (3, 13), `internal/storage/integration` (5, 19), `v1/cassandra` (2, 7),
  `v1/elasticsearch` (3, 9) and `v1/grpc` (0, 9) of `internal/storage`, `internal/storage/v2/api/tracestore`
  (5, 12), `internal/storage/elasticsearch/dbmodel` (1, 6), `internal/proto-gen/storage/v2` (2, 10),
  `internal/sampling/samplingstrategy/file` (1, 6), `cmd/query/app/querysvc/v2/adjuster` (1, 13), and in
  `jaegerquery` `querysvc` (5, 6), `internal/mcptools` (4, 8) and its `handlers` (24, 27) and `types`
  (1, 6).
- **Grafana:** in `apps/provisioning/pkg` `apis/provisioning/v0alpha1` (10, 30), `controller` (5, 7),
  `generated/applyconfiguration/provisioning/v0alpha1` (3, 7), `repository` (4, 20) and its `git`
  (2, 11), `github` (2, 11) and `local` (0, 8); `apps/dashboard/pkg/migration/schemaversion` (5, 11),
  `apps/dashboard/pkg/apis/dashboard/v0alpha1` (4, 8), `alertingnotifications/v0alpha1` (4, 6),
  `pkg/apis/datasource/v0alpha1` (4, 8), `pkg/apis/iam/v0alpha1` (4, 7), `pkg/operators` (5, 6),
  `pkg/plugins/definition` (3, 9), `pkg/services/authz/proto/v1` (5, 9), `pkg/services/ofrep` (3, 9),
  `pkg/services/ngalert/api/prometheus` (1, 6), `pkg/storage/unified/search/builders` (5, 8), and in
  `pkg/registry/apis` `datasource/converter` (2, 7), `iam/team` (3, 6), `iam/user` (4, 6) and
  `provisioning/webhooks/pullrequest` (2, 9).
- **gitea:** `modelmigration` (25, 26), `modelmigration/v28` (3, 6). **cli:** `pkg/cmd/pr/update-branch`
  (1, 7). **containerd:** `api/runtime/bootstrap/v1` (5, 8).

Twelve more are told and not counted there. One of them is `pkg/storage/unified/resourcepb` of
Grafana, the one move of two years that hid the severity of an issue: a tool wrote its two files
again without a part of what they had, so that 64% and 73% of the lines of the longer text are in
both, and its level stays Low with the note beside it.

What it costs: the texts of the files that moved, and one list of the files of the last commit. `--summary`
takes as long as before on Helm, Jaeger and Grafana, and 8% more on gitea, 6.0 s in place of 5.6, where
287 files of its migrations moved within the window.

What is not counted, so that a package may still look more stable after it. **A note tells these two**,
where the level would be another by them:

- a file moved with more than a tenth of its lines changed, while more than half of the lines of the
  shorter text are the same;
- packages of one template that moved together, or of which another stays.

**The plain report says nothing of these**, and its grade may be better by the move alone:

- a file with half of its lines or more changed, as one whose functions all changed and kept their
  names;
- a move made in two commits, by which a file is added in one and removed where it was in the next;
- a move that a merge commit made itself;
- a file that was split in several, and two that were joined in one;
- a file that got another name beside another file that moved, though only the package clauses changed:
  `internal/tax/{tax,rates}.go` that becomes `internal/fiscal/{fiscal,rates}.go`, a usual rename of a
  package. The review of round 38 found 13 such ones in about 1,750 moves of 24 months of ten projects;
- a file that got another name, alone in its package, with a function added;
- a file that is gone where two copies of it come;
- a package that was written again, with each declaration renamed as well.

A gate or a comparison with `--baseline`, from a revision before the move, tells all of these but the
last, as it goes by what the packages declare: the note says where the package was, and the issue is
listed with the severity that it had. Where the count of the issue grew too, as with the function that
was added, the issue is among the worsened ones instead, and the gate says only how many of these are
below High. The last is a new package for it. A copy whose file stays, and an edit made on a branch
beside the one that moved the file and merged after it, are not followed either. The pairs of files
that change together are not on purpose: followed, 7 of 10 new hidden couplings at 50 states were
false, as the code showed the tie at the time.

So this makes the trick harder and shows most of it in a review, and it does not close it.

What is counted and may surprise:

- a package that gets a volatile file is as volatile as the file, so an issue that it had may be more
  severe after the move, and a gate with `--baseline` may fail on it: the code that changes often is in
  it now. For a hub, which is weighed by what others use of it, no note says that the commits came with
  the file, as the level of the package itself may be the same;
- a package that is removed and one that has nothing to do with it and comes in the same commit, both
  with the same small file, are taken for a move of that file. Its commits count, and the note says
  from where they came.

In a partial clone without the texts, nobody can tell whether a file that came with changes counts.
Where that could make the level another one, the volatility is not known, and the commits are told as
the least that there are. All its other numbers are there.

Following the files belongs to the reading of the history, in `internal/churn`, with its rule. It is
another one than that of a package that moved since a revision, in `internal/relocated`, which
compares two trees and asks no commit. What stays in `internal/analysis` is what needs the packages
that were read: which of them a directory is, how many files it has, and whether the level is
another.

**The two sides of a comparison are read the same way.** What no revision can have — a file that git
ignores, the code of a submodule, what a link leads to, a file outside the repository — is taken as
the checkout has it now, on both sides, and the comparison says how many such files it took as
unchanged and of which kinds: what changed in such a file is not told. A link to a file that the
revision has is read from the revision, and a submodule or a link that the change added, or a link
that now leads elsewhere, is part of the change. Without this, a pipeline that writes code before
the gate fails on every pull request. A clone that lacks the objects of the revision is told as a
shallow one is, in one sentence with the remedy, and nothing is fetched.

The revision is also read as this checkout writes files. Where the checkout has no links
(`core.symlinks` is false, as Git for Windows sets it), a link of the revision is copied as the file
with its text, which is what the working tree has: read as a link there, a tree with no change told
an issue as resolved. In a sparse checkout the files of the revision that the rules leave out are
not copied: the index says it for a path that it has, and git for the others, by `git
sparse-checkout check-rules` or, before 2.41, by putting the rules of the checkout on an index
apart, in the temporary directory, which changes no file of the repository and runs no hook. So a
package that nobody has on the disk is neither new nor resolved, with any git that is supported, and
a package with a file outside the checkout is told neither as gone nor as new. When git answers in
neither way, the revision is not compared, and the command says why. And the code that no revision
has goes into the copy where its module was, by a rule that says when it does not know. A place of
the revision is of one module of now, and a module has one place. The files that are the same, but
for the paths that they import, decide first. Where they do not, the names of the packages, the path
and the directory decide only when none contradicts another. Else nobody has the place, and the
issues about that code are not compared: they are told apart, in a section of their own and as
`not_compared_issues` in `--json`, and fail no gate. The same holds for a coupling of the revision
whose code names something of the target that the copy of the revision lacks, whatever became of the
file since, and for that coupling alone: a name of code that is generated and that git did not have
then, or of one file that the configuration leaves out — a package that is left out whole is not
treated as lacking. For a package that was read on neither side the code alone tells, on both sides,
and a name that both lack makes the coupling not sure too. As first written the rule asked what git
ignores now, and five reviews found a gate that failed with nothing new once such a file was put in
git, removed or moved by hand; nothing asks that now, but for a file of the using package that git
ignores and that no tool is told to have written. An issue is not compared only because of a
coupling that it counts or is about, and a hub is new when it was within the limit at the revision
even with every coupling that is not sure (story 40, as corrected after the review of round 15,
which found a new High hub set aside by a coupling that it did not count). Such a coupling is
compared after all by what the code of the revision did with the name (story 121). Where each use
only reads it, whatever the name was of, the coupling was no strong one, and a Global Complexity or
a Cascading Change Risk on it is new and fails the gate. The same holds for an issue that is worse:
a strong coupling by what is there is known, and only what the code did with the lost names can hide
more. It stays not compared where a write of the revision went through a type that was not found, as
its severity may have been higher, unless the code of now lacks the same name and nothing else of
the package is lost. The names are compared one by one, and one is missed also where something known
stands beside it, as in `New(Conf{N: 1})` or `Box[L]` (bug 139, which the review of round 23 found
corrected for some shapes only). A package outside the project, and the code of C, are never read,
so what they give is not known and is nothing that a revision lost: it sets no issue aside. As
corrected for round 23 a member that a type of the project gets from an embedded type of outside, as
a method of `http.Client`, counted as a lost name, and the review of round 25 found a real rise set
aside with all the code in git. A generated method of a type that embeds one from outside cannot be
told from a promoted one, and is taken as promoted. In 6,000 random changes for each state of the
generated file, none is told wrongly as new. With the file back in git none is told wrongly as
worse, and 232 of 479 that are truly worse are set aside; with the file still ignored and there,
none and none. With the file gone on both sides nothing tells a type that was generated from a
mistake of the code, so an issue beside such a write may be told as worse though it is not: 11 of
the 6,000, and 46 of 450 on the shapes of a review. The number depends on how many writes go through
a lost type with no other lost name in the package. A pipeline that generates nothing is in that
state on every run. A write, an address given away, a slice or a selection of it, a conversion to it
of what the file shows to be an unsafe pointer, a package that was not found, and a file of the
using package that git ignores and no tool is told to have written keep the issue among those not
compared: the rule tells an issue as new only on what the revision shows, never on what it does not
find. A value that a lost name gives is not followed: only what the code does with the name itself
counts. Twice the rule followed the value that is converted, first through every name of its
declaration and then through what tells its type, and each time a review found both faults at once:
a gate that passed with a new High, since a conversion that cannot go through `unsafe`, as one of a
generated constant to a type that is an `int`, was taken for one that may, and a gate that failed
with nothing new, since the following was never whole (rounds 20 and 21). The reviewer of round 21
then ran three rules on the same cases. With the following, 25 of 119 ordinary conversions near a
lost name hid a new High. With nothing set aside for a lost name, as the original does, 86 of 650
random changes were told wrongly as new, 54 of them failing the gate. With this rule, neither. Its
price is that a conversion through `unsafe` of a value that a lost name gives is told as new where
the revision lacks the name, in 163 of 384 such shapes of its writer and in 234 of 263 of the
reviewer of round 22, as the share depends on the shapes that are chosen; real code has few, as
ADR-007 counted twelve conversions through `unsafe` that name a type of another package in all that
it measured. What it leaves is the rule itself: where the code of the revision selects from the lost
name or takes its address, a new strong coupling stays among those not compared, 5 of 166 ordinary
conversions near a lost name in its writer's search, and 26 of 306 issues that were truly new in
1,950 random changes, none of which was told wrongly as new. The review of round 22 approved it, and
the owner accepted it on 2026-12-25, in place of the plainer rule of the original. Real code has
shapes that it leaves — the registration of a gRPC service gives the address of a generated value
away, and the style of Kubernetes selects from one — but few: with the generated files of Grafana
left out by the configuration, 8 of 343 pairs of packages that would rest on lost names are kept
unsure by such a use, and none of the 343 has a strong coupling today. A key or a member that comes
from a type outside the project is no name of the project. As first corrected any name that the
checker did not resolve in a file with a dot import counted as a lost name of the project, and the
review of round 20 found a gate that passed with a new High by one line of an import, and a note of
names not found on Grafana where none was lost. In a file with a dot import of the project and one
from outside, a lone name that nothing declares is of neither, so it makes no coupling unsure:
without that, 27 of 106 issues that were truly new were hidden with all the code in git, and with it
23 and 19 of 650 changes of that shape are told wrongly as new. The reviewer of round 22 read 60,586
Go files of the local module cache and of the corpus, and found no file of a product with that
shape. A file that did not parse at the revision has no coupling there, so what the change makes
readable is told as new, and the note of the baseline names the file. A note of names that were not
found says the cause that it has: a file that was left out for a tag that the analysis does not set,
or for another platform, is named as such, and generated code only for names in no such file. An
address counts here as more than a read, unlike in ADR-007, as who gets it may write. A selection of
the lost name itself stays not compared, since a field cannot be told from a method value there; a
field or a method that is gone, of a type that is still there, counts as a read. A hub and a Hidden
Coupling are not about one name, so the rule does not reach them. In 1,400 random changes the issues
not compared that were truly new went from 6 to 2, and none was told as new that was not. The cost
is that an issue that is truly new may be among those not compared, and the gate lets it pass: in a
random search of about 1,600 cases of modules moved, renamed, exchanged and deleted, with generated
code that git ignores, no issue was wrongly told as new, and of the issues not compared between a
third and a half were truly new. With the rule of what the copy lacks, a random search of ignored
files against the same files in git, with modules moved and renamed too, told 158 of 1,040 cases
wrongly as new before and none of 536 after, and set aside 12 of about 288 issues that were truly
new. As first written a rule chose a module on every tie — the same directory, then the path alone,
then the files that are equal — and three reviews in a row found a gate that failed with nothing
new, each on another corner of the same question; the owner accepted beforehand that the next
failure would bring this rule in its place. What is left, and known: issues are paired by directory
first, so a chain of modules that exchange their directories is told as new, also with all the code
in git; a submodule that moved
is told as not read at the revision; the files of a nested clone go by their path of now, as does a
`go.mod` that git ignores; and a file that is ignored now and that the revision tracked in its place
is that of the revision. A `go.mod` under `testdata` or `vendor` names no module here. In a sparse
checkout a comparison also says how many issues told as resolved may be in the files that are not
checked out; the gate does not change by it.

**A revision that the project prepared (story 141).** `--baseline-tree DIR`, with `--baseline`, is
for a project whose generated code is not in git: it checks the revision out in a directory and runs
its own generator there, and the comparison has no name that was not found, as long as the generator
ran whole there; what it did not write is not compared, as said below. It is also the way out where
such a file is gone on both sides, and for a generated method of a type that embeds one from
outside. The tool checks that the directory is not the checkout nor in what is analyzed, that the
commit checked out there, if any, is the revision, and that every file that git has is there with
the same content: a file that is missing or changed is named, and the command exits with 1 and
compares nothing. Where the checkout in the directory is sparse and leaves out a file that is
missing, the message says so, with the command that writes every file: a working tree made by `git
worktree add` from a sparse checkout is sparse by the same rules, and with a sparse index the git of
2.56 no longer writes a file that the rules leave out when it is checked out by its path, as the
tests of this story found in the workflow.

What git has is read as it was committed, in a submodule as at the top level. A file that a filter
of git changes is told as not known, except for line endings, `$Id$` and LFS, and what was committed
is read of it. Only the repository that is compared says which files have a filter: the
configuration, the attributes and the replaced objects of a submodule in the directory excuse
nothing, and a file that only they would explain is refused as changed. As first written a changed
file of a submodule behind a filter was read from the directory, beside a note that said the
opposite, as the review of round 27 found.

The files besides are not checked: whether the generator ran, whether it was the right one, or
whether a person wrote them. What a tracked link leads to is one of them when git does not have it,
or when the way there goes by a link that git does not have, as a `current` that leads to a version.
Such a link is named with the one on the way, and never cut, also in an honest directory: nothing in
git says where it led at the revision. As first corrected only the end of the way was looked at, and
a tracked link through an ignored one was read with nothing told, as the review of round 29 found. A
note tells them, and sets apart those that do not say that a tool wrote them, as such a file would
make the issues of a change look old: a Go file with no mark, and every `go.mod` and `go.work`,
which have none and move packages between modules. A Go file says that a tool wrote it when a
comment before its package clause has, in any case of letters, `code generated`, `do not edit`,
`autogenerated file` or `generated by: swagger codegen`, or when its name starts with `zz_`, with no
comment at all; so `// Please do not edit without asking.` is a mark (ADR-003). The couplings of
such a file count on neither side, so a mark hides no issue. Those set apart are never cut from the
note, since the one that hides an issue may be any of them; the others may be only counted in a
text, and `--json` has them all. The gate does not fail for them: a generator that leaves no mark is
common, and the note is for the person to read. A mark is believed. As first written the target of a
link was read with no word, a `go.mod` besides was not set apart, and the names were cut after the
fifth, so that the gate passed on a real new issue with nothing that named the file which hid it.

Where the code of the revision uses names that are not in the directory either, the issues that rest
on them are not compared and fail no gate, and the note says to run the generator there and compare
again. A pipeline has to stop at a generator that failed, as that of the README does.

The command runs no program of the project and writes nothing there; the history, the configuration
and the options are those of the comparison without the flag, and a `.coupling.toml` in the
directory is not read. A prepared revision that does not parse is a revision as any other: it fails
no gate by itself, and an issue that it hides is told as new, or as not compared when the names of
the target were not found there. In 6,000 random changes with the revision prepared, in the three
states of the generated file, with links, links through a link that git does not have, files besides
and a submodule inside a submodule among their shapes, none is told wrongly as new, none wrongly as
worse and none is left not compared, where without the flag 53 of 2,000 are wrongly worse with the
file gone on both sides; and in the 221 where a file or a link besides changed what the gate says,
the note named it each time. Four things are refused or have to be there: a tracked file with a
`working-tree-encoding` and a tracked file that the generator wrote again are told as changed, and a
`go.work` that git ignores and a submodule that the checkout has, also one inside another, must be
in the directory: as first written only those of the top were asked for, and a directory made
without `--recursive` was compared with a note that blamed a generator. And four limits stay: a
generated module in a directory that the search passes over, as `./_g`, which a `replace` reached at
the revision and that has moved since, is not read from the directory, and the note says that it had
nothing to read at the revision; a `go.mod` left in a submodule that has none makes its module one
that the project is not built with when nothing imports it: its issues are then told as new, and the
note names the directory and not the file, while where something imports it the file is named; a
submodule with filtered files that the checkout lacks is refused, as nothing outside the directory
vouches for the filter; and the objects of a submodule of the directory are not checked against
their names. By the owner's word of 2026-12-26 the story got no review after its third correction:
what is still found in corners of this kind is written here as a limit.

**The ratchet.** With `--check`, the comparison is a gate that fails only on an issue of the
severity of `--fail-on` or above, High when it is not given, that is new or that rose to that
severity since the revision; a diagnostic never fails it. An issue that only grew in its count, or
fell in its score, within the severity that it had is listed as worsened and does not fail the gate,
which says so. The code of the original fails on every worsened issue, though its documentation says
that the ratchet fails only on new ones: on Grafana, 200 commits back, that fails for one more
dependency in a package that was already High.

**No gate passes on code that could not be read whole (bug 150).** A gate that failed on sound code
passed on the same code once it was broken, as the reviews of rounds 25 and 26 found: an error of
syntax, the marks of a merge in the `go.mod`, or an import that was removed took the coupling out of
the reading. So `--check` fails, with or without `--baseline` and whatever its flags ask for, when
code of now could not be read whole: a file that cannot be read, a test too, as Go builds no package
with it, or that does not parse, its build constraint included; a `go.mod` or a `go.work` that
cannot be read or that Go refuses; a directory with files of two packages; a package with an error
of types that comes from its own code; or a package on which the checker of Go itself fails. An
error of types fails a gate only where nothing that the tool did not read can explain it, and in
doubt it fails nothing: the code is then as if the package had no error, beside the notes of what
was not read. The gate exits with 1, as a gate that failed, and not with 2, since the command line
is right. The reason is the note that every output has, and `--json` marks that note with
`fails_check`. Of a `go.mod` that Go refuses only the path of its module is taken, when it gives one
and no other; when no module has a path, the command ends with the error and no report. It is the
rule by which `--check` refuses `--no-git`, for what could not be looked at. Such a file is of the
build when no module holds its directory, and a `go.mod` also when an import from outside of it, a
`replace` or a `go.work` leads there. Go never reads any other to build the project, as the `go.mod`
of a template with `module {{module}}`, a `docs/go.mod` that nobody may read, or any `go.work` below
a module, for which Go looks only from where it is run upward. So these have a note of their own,
fail nothing and hold no grade; the cost is that the marks of a merge in a module that nothing uses
are told and pass. A `go.mod` that was read and that Go refuses is told only when a Go file that is
no test is in its directory or below it, up to the next `go.mod`: with none, no code was left
unread, also where a `go.work` uses the directory and `go build` stops there. One that cannot be
read is told in any case, since nothing below it was looked at, and so is a `go.work`. These do not
fail a gate by themselves: what a test that can be read has in it; a file for another system, behind
a tag, or left out by the configuration; a directory that is not walked or that cannot be opened;
code that is in no module; a cycle of imports; and a package that the code imports and that is not
there, or that a `go.mod` of its own takes out of the module, which holds the grade at B. In a
comparison, a revision that could not be read whole fails nothing: an issue that it hides is told as
new, or as not compared when the names of the target were not found there, and the note of the
revision says that an issue told as new may be an old one. On the eleven projects nothing changed.

**What explains an error of types (bug 150).** As first written, any package with a file that was
not read had no error told, and nothing else did: the review of round 29 read 182 public modules,
and in 7 a package that `go build` takes failed the gate, while one file behind a tag let a broken
package pass. What was not read is now known by name, and an error is told unless what it rests on,
through any number of declarations, may come from there:

- a file that is left out, for its system, its architecture, its tags or the configuration, explains
  the names that it declares at the top level, unless it is a function with the same signature in
  every file. A method that it gives to a type explains only the errors that say that the type lacks
  it, or has it otherwise than an interface asks. Only a file that could not be parsed explains
  every error of its package;
- the test files of a package explain what only they declare, since `go vet` and `go test` build
  them together, as in the module of the end-to-end tests of temporal. So the package is checked
  again with those that Go builds for the system of the analysis with no tag, and it has no error of
  its own only when nothing is wrong in it then. A note names it, as `go build` refuses it. No test
  explains anything where one of the directory does not parse, since every command of Go refuses the
  package; where what the test declares is used in another way; or where a name before a dot is the
  one of a package of the project that has what follows: that is an import that was lost, whatever a
  test calls by the same name;
- a package `main` with `main` in more than one file has several programs, each of them run by its
  file, as `go run tools/a.go` does. What two of these files declare again, `main` itself or a
  helper that each has, is no error of the code, and a note names the directory, which `go build`
  refuses as one package. The checker of Go goes on in each body, so the couplings of the directory
  are the references of every program, each counted once, with a name that several declare read as
  the first of them declares it. A name that a file without a `main` declares too, or that one file
  has twice, is told;
- a package that was not read explains what is of it, and a name before a dot, a builtin of Go as
  `cap` among them, when the path of an import does not tell the name. An import with a dot explains
  exported names that stand alone. One of another module of the project explains no other name than
  its own where the file uses it by that;
- an import of the standard library explains its own name, and no other: the command has the list of
  these packages, which a test compares with the one of Go;
- cgo and swig make names in no file: the ones that start with `_C` in a package that imports `"C"`,
  and every name beside a file of swig;
- each module is checked by the rules of the version in its `go.mod`, as a function that Go 1.20
  takes is refused by the inference of 1.21. When that version is newer than the Go which built the
  command, no error of types of the module is told, and a note says so, that code which does not
  build may pass, and asks for a newer build. A module with no version is checked by the newest
  rules, though Go takes 1.16 for it: that one has no generic code, for which alone the older rules
  take what the newer refuse;
- a name that stands alone, or that a package of the project should have, and that no file declares,
  is missing whatever is in doubt around it;
- what is in doubt explains the errors of the statements that rest on it, through any number of
  variables of the function, and not those of the other statements. For a statement with others in
  it, as an `if`, only what it has of its own counts. An unused variable and a missing return are
  the exception: anything in doubt in the whole function explains them, as the check passes over a
  call of `panic` with an error in what it is given.

As first corrected, one method in a file for another system put the whole type in doubt, and one
name in doubt a whole function: the review of round 31 found a type with an `open` for each system
whose other methods could have any error and an A. How much of the wrong code is told was measured
with one error at a time, a field asked of a new local `int`, in 60 functions taken at random: of
bettercap 41 were told, 41 with the first of the two corrected, and 60 with both; of gopsutil 25, 56
and 59; and of tailscale 41, 43 and 59. The two that are left are in packages of test support, which
are not read. It is the easiest error to tell, as nothing outside the function has a part in it, so
these numbers say how little a doubt spreads and not that all errors are told.

The measure is `go build` itself, on 561 public modules, 120 of them taken evenly from one day of
the index of Go and the others chosen by kind: cgo, Windows, generics, generated code of Kubernetes,
and old code. Of the 538 that have a package to read, with 30,269 packages, 23 had an error of types
told as first written, in 100 packages, and in 14 of them all were wrong: of their 72 packages Go
compiles 70, for Linux or for Windows, one needs a C compiler for Windows, and one is refused for an
import alone. Now 8 have one, in 29 packages, which Go refuses for both, and two of these passed as
first written: 22 lack a generated file, and the others an import, a type or a variable, or give a
value of a wrong type. One of the 29 is empty without cgo, and builds so. In five modules more, one
directory each is of several programs, and has the note of these alone; the couplings, the grade and
the issues of the five are what they were.

These stay, and each is on the side that passes: an error in a statement that names something in
doubt, or something of a package outside the project or with a type that is made of one from there,
as a struct with such a field, whatever the error is, unless it is that no file declares a name or
that a type which is known lacks one; a variable whose own type could not be found; code that only a
newer Go than 1.16 takes, in a module whose `go.mod` gives no version; every error of types in a
module that asks for a newer Go than the one that built the command, with a note as its only sign;
the names that the files with a `main` of one directory declare twice, also when a file was meant to
replace the other, with a note as their only sign; the strength of a coupling of such a directory,
where two of its programs give the same name to values of other types, as the second write of
`state.N` is then read as the one of the first, which the note says; and a package imported twice,
once with a name and once without, when it is from outside and another name before a dot is missing,
as the import may be the one that gives it.

These fail a gate, and are right to: a generated file that is missing in a package of which other
files use its names, so the gate runs after the generator; syntax that only a newer Go has, as the
file could not be read, which six files of the repository of Go itself have; and a module with a
broken `go.mod` that is below another, which imports it, though the build may take a published
version of it. And these fail one though the project builds, each rare, and stay so: a broken
`go.mod` that a `replace` leads to and that no code imports, or only a test does; Go code that must
not compile, as the fixture of a compiler's test or a template with `package {{name}}`, outside of a
`testdata` directory, also in a module that nothing uses, since in a repository of many modules a
file that does not parse hides couplings of the project, so the configuration has to leave it out; a
directory of several programs that declare the same helper or type and not the same way, as the uses
of the later one are read with the first; code that uses a name of a test behind a tag, or for
another system, which only `go vet` with that tag or for that system takes; a function that both a
file with no constraint and one for Linux declare, in a package that builds only elsewhere; and a
length that is right only for words of 32 bits, as `[unsafe.Sizeof(uintptr(0))]byte` given to a
`[4]byte`.

**The gate is no build.** It fails on what the tool sees that it could not read, and a pipeline runs
the generator and `go build` before it. Some of what `go build` refuses fails no gate by itself: an
import that no module gives, as `"store"` for `"ex.com/s/store"`; an import that nothing uses; a
cycle of imports; and a `go.work` above the analyzed directory that Go refuses. The first of them
takes a coupling of the project out of the reading, and is not told: the reading does not know every
`go.work` that a build may have, and a path that only a newer Go has in its standard library would
fail the gate of a project that builds. Among about 4,600 imports between the modules of the eleven
projects, there is none that the build does not give.

**Code that could not be read whole holds the grade at B (bug 151).** A file that could not be read
or parsed, its build constraint included, a `go.mod` or a `go.work` that is of the build and that
cannot be read or that Go refuses, a directory with files of two packages, a package with an error
of types of its own code, and a package on which the checker of Go fails: it is the same list that
fails a gate, kept once, in the manifest, so that nothing can fail a gate and leave an A, or the
reverse. As first written only the last of them held the grade, and a project of 12 couplings with a
file that did not parse was an A beside a note that its couplings were unknown. None of the eleven
projects of validation has such code, so no grade of them moves.

**The series of a history.** `--history[=N]` grades the directory as it was at up to N commits, 12
when no number is given: those of the first parents of `HEAD` in the window that changed what is
analyzed — a Go file that is no test, or a `go.mod`, that the configuration does not leave out, and
a merge by what it brought — the oldest, the newest and others with as many commits between each
two. Each is analyzed as the revision of a comparison is, with the configuration of now, so that a
point is the grade that the report gives for that commit today; the oldest comes first. The text
says how far behind `HEAD` the newest point is, a commit that cannot be analyzed is listed as
skipped with its reason, and the series draws no conclusion: no word such as improving is printed,
since two grades of a project that changed its size say nothing by their difference. In a clone
that lacks the lists of the files of its commits the series stops with one sentence and the remedy,
because it cannot know which commits changed the code.

A point is read whole as the revision of a comparison is: what no revision can have is in each
point as the checkout has it now, and the series says so once, with how many files and of which
kinds. So the newest point of a clean tree is the grade that the report gives, and a project that
writes code before it is analyzed does not read as another project in its own history. What it
costs is told by that note alone: at a point from before such code was imported, its package and
its couplings are counted as if they had been there; at a point from before its module existed, the
code is not taken, and the note says that its couplings are not at that point. The rules of a
checkout with no links and of a sparse one hold at each point. At the edge of a shallow clone the
first commit is a point, since it is all that the clone has, and the heading says that what it
changed is not known.

**The packages to look at first.** `--hotspots` ranks the packages that have an issue which counts
for the grade: first by the weight of those issues, 8 for a Critical one, 4 for a High and 2 for a
Medium, as in the original, then by the number of packages that a change of the package may reach,
and then by name. The two numbers are shown apart and are never added. A Low issue and a diagnostic
weigh nothing, since neither counts for a grade.

**The modules outside the project.** `--deps` lists the modules that the packages of the project
use, the one that the most packages use first, and flags none: the list is for a person who plans
an upgrade or a replacement of a module, with the packages that it would reach. No finding of the
port is Critical.

**Not carried:**

- Public Field Exposure: exported fields are how Go publishes a record, and the original itself says
  that "public fields are not automatically an encapsulation defect".
- Inappropriate Intimacy: in the original it needs a score below 0.5 for a case whose score is never
  below 0.5, so it can never be reported.
- Circular Dependency (ADR-003), and the four kinds the original declares and never reports:
  Unnecessary Abstraction, Shallow Module, Pass-Through Method and High Cognitive Load.

## Alternatives considered

- The numbers of the original as they are — rejected: they would report a third of the standard
  library of Go as god packages and a tenth of Grafana for ordinary imports.
- Counting per file — rejected: a file is no unit in Go (ADR-003).
- Thresholds relative to each project, as a percentile — rejected: the same package would be
  reported or not according to its neighbours, and a project could change its findings by adding
  packages.
- The largest count of one file as the volatility of a package — rejected: it does not see a change
  that is spread over the files, and sees a list that grows every day as the whole package.
- A higher threshold for the dependents — rejected: no number separates a stable foundation from a
  hub that changes; the volatility does.
- Reporting a pair that changes together only when no path of imports joins its packages — left for
  the validation on the corpus: the spike counted, and read no pair to judge it.
- Other limits and measures for a wide commit — rejected on what spike 22 measured: 5 packages loses
  most of the true pairs of Grafana and 15 keeps the sweeps of Helm; a limit in files, a share of
  the packages of the project and the lines changed in each file separate worse; a weight in place
  of a limit loses the true pair of Helm, and a report could no longer say in how many commits two
  files changed together.
- Leaving the wide commits out of the pairs only — rejected: the commits of a package would still
  count the sweeps, which is what made the one High issue of Helm.
- Not reporting a pair when a package that both refer to changed in the same commits — rejected: it
  removes 11 of the 13 pairs that were judged true, since code written twice uses the same types.
- A hidden coupling that counts for the grade, as in the original and as first decided — rejected on
  what spike 53 measured. Three rules that would have kept it counting were measured with it: not
  counting a commit in which a package that both depend on changed what it exports still loses 7 of
  the 13 pairs judged true; four facts of the reading that together took every false pair of one
  window left 12% true in the other; and counting only the pairs of 5 commits or more leaves 7
  pairs, 5 of them true, and loses 11 of the 16 true ones.
- Medium for a strong coupling to a distant package whose volatility is not known, as first decided
  here — rejected: run without the history, the one High issue of Helm became Medium and its grade
  went from C to A, which is what the original forbids as gaming the grade.
- A grade of C at best, or no grade, without a known volatility — rejected: a project that cannot
  give its history, as an archive of its sources, would be told of problems that nobody saw. B is
  what the original already gives when it has too little to certify.
- The cap only when most volatilities are not known — rejected: any share is arbitrary, and an A
  says that the three dimensions were looked at for every coupling.
- A ratchet that fails on every worsened issue, as the code of the original — rejected: it fails a
  pipeline for one more import, or one more function, in a package that is already told, which is
  where the work of a project is, and a gate that fails there is turned off. A flag for the stricter
  rule waits for someone to ask for it.
- A worktree of git for the revision of a baseline, as the original — rejected: it writes in the
  repository of the person, and is left behind when the command is interrupted.
- Every commit of a package for the severity of its hub and for a write of its variables, as first
  decided — rejected on what spike 41 read: of the 15 High issues of Grafana, 7 were judged false,
  six of them findings about what a package shares that were weighed by every commit of the package.
- A generated file that exports nothing, and a package of mostly generated files that is not read
  this way, as first decided with story 50 — rejected by the review of round 7 and by spike 59: the
  finding said that 4 of 425 commits changed what a package exports where 166 others changed the
  constants of a generated file, so a severity was lowered by what was not compared. Counting the
  declarations that another package uses needs no such exception: that hub of Grafana is Low because
  nobody uses what its commits change, whoever wrote it.
- Five other ways to weigh a hub, measured by spike 59 on the hubs of Helm, Jaeger and Grafana —
  rejected: keeping the rule and correcting only its words still lowers a severity by what was not
  read; the dependents that feel each change loses 3 of the 5 hubs judged true, and its limit cannot
  be reached by a hub just above 20; leaving out the commits that only add needs the exception for
  generated files; what is used without the wide commits sorts the verdicts as well and does not see
  the cascades, leaving 4 hubs too low; and counting field by field, so that a new field does not
  change its struct, leaves 1 High of 3: that is the reading of what breaks a compilation, and the
  model asks about the knowledge that is shared, which the shape of a type is part of.
- The commits of a package for its accidental volatility, as the original counts — rejected for the
  reason above. Three other rules for a package that was just written were measured by spike 41 and
  rejected: days for every volatility, and leaving out the first 14 or 30 days of a package, each
  take xp-mcp-server from C to A by lowering findings that were judged true; a volatility that is
  not known for a package born in the window takes Jaeger from A to B for one false finding.
- The sum of the weight of the issues and of the reach of a package for its place among the
  hotspots, as the original has it — rejected on what story 44 measured: on Grafana the sums are 499
  to 692, of which the issues weigh 2 to 10, so the order is that of the reach alone, and a High
  issue in a package that few depend on never surfaces. The original has tens of modules, where the
  two numbers are of one size.
- A finding for an outside module that many packages use, Critical as in the original — rejected on
  spike 47: of the 58 such modules of four projects, 4 were judged a problem, and a module that many
  packages use is most often used so by design.

- A note alone for a sparse checkout, with the grade as the files on the disk give it — rejected,
  with the owner: the grade is what a person reads first, and a pipeline that checks out a part of
  a repository would get the grade of that part under the name of the whole.
- The series leaving out the code that no commit has, with a note that says so, as first written —
  rejected by the review of round 12: for one commit with a clean tree the summary said D with three
  packages and the series said B with two, and nothing let a person make the two agree.

- A write of a variable weighed by the number of commits that changed the variable alone, by the
  limits of a package, as first asked of the writer — rejected by the navigator before it was
  joined: it lowered from High to Low a write whose variable one to five commits changed between
  packages that change much, and nothing measured asks for that. A count over one declaration is
  not on the scale of the commits of a whole package.
- The same narrowing of a version that cannot be parsed for hubs, by the declarations that the
  file has before and after the break — not done: it can only lower hubs, a type may have its
  methods in several files and a declaration one version per system, and it needs its own run of
  the corpus over the longer windows first.

## Consequences

- The numbers were chosen so that what was rare per file stays as rare per package. That assumes the
  share of the original per file is right, which the spike did not prove; the validation on the
  corpus reads what each number reports.
- A project with no history and no classification gets the base severity for every structural
  finding, High for every strong coupling to a distant package, and Low for none. Turning the
  history off, or giving a shallow clone, cannot lower a finding: the original takes Low for what it
  did not read, and the port does not.
- The checkout of a workflow that fetches a single commit therefore gets no A and its strong
  couplings as High. The report says how to fetch the history, and declaring the subdomains makes
  the volatility known without it.
- No grade is better without the history than with it: the two findings that need the history, a
  hidden coupling and an accidental volatility, are diagnostics, and every other finding is at its
  worst case when the volatility is not known.
- The gate (`--check`) is not refused on a capped grade: it says the cap beside the grade and closes
  with what was not analyzed, as every report does, so that a pipeline reads why. What it refuses is
  the flag that asks to look at less, `--no-git`. Each of its flags changes only what it names (a
  grade of C or better, no Critical issue, and no severity to fail on, unless said otherwise): in
  the original a flag drops what the others ask by default, so that adding `--fail-on critical`
  loosens a gate. And a diagnostic, which never counts for a grade, fails no gate: a gate that fails
  on what no change of the code corrects invites a change of the configuration instead.
- No detector of this ADR gives a Critical issue, as none of the main report of the original does:
  its only Critical finding is in its report of dependencies, which the port lists and does not
  judge (`--deps`). So the grades that need one (D by a Critical issue, and F) and the limit of
  Critical issues of the gate cannot be reached.
- A large package, a hub or a package with many dependencies that did not change in the window is
  only Low: it is listed when all the issues are asked for and never counts for the grade. That is
  what the model says of code that does not change, and it is the main difference from the original
  for a mature project.
- A project that classifies its packages is judged by what it declared, and the history only shows
  as the diagnostic of accidental volatility.
- An absolute number of commits follows the pace and the habits of a project: small commits that are
  not squashed count more than one commit per pull request.
- The day of a commit is the one of the date that git orders it by, the committer's: a branch that
  is rebased gives its commits the day of the rebase, so that work of two weeks can count as one
  day. That errs on the side of no finding. No project in hand shows the rule on a real finding: the
  corpus declares no subdomain, and this repository has one day of history.
- A wide change that people decided is left out with the sweeps (about 72 commits of Grafana and 10
  of Jaeger in six months), so what it says of the volatility of what changed is lost; a sweep of 8
  packages or fewer still counts, and a project of fewer than 9 packages gets nothing from the rule.
- After the two rules, 12 of the 30 hidden couplings of Grafana were judged true by one reader, and
  4 more name a file that a tool wrote: a hidden coupling is a place to look and no verdict, and
  since spike 53 the tool says so and does not count it. On the corpus the Medium issues that count
  go from 3 to 2 in Helm, from 4 to 2 in Jaeger and from 85 to 59 in Grafana, and no grade changes.
- On Grafana the High issues go from 15 to 9 with the weighing of a hub and of a write by what is
  shared, 8 of the 9 judged true by the one reader of spike 41, and no grade of the corpus changes.
  The reading costs time: the analysis of Grafana goes from about 7 s to about 10 s, nearly all of
  it parsing the earlier versions of the files of its 59 hubs. With the rule of what is used (story
  86) those hubs are 3 High, 10 Medium and 46 Low, as spike 59 measured: one rises from Low to
  Medium and six fall from Medium to Low, no issue of another kind changes its severity, and no
  grade of the corpus changes. The rule was chosen after its 11 clear verdicts were known, and those
  are of one reader.
- A change of a name that many packages use is made with its users in one commit, which is wide: it
  counts for the hub and for nothing else. `interface{}` that becomes `any`, or an import that gets
  another local name, counts as a change of what is exported. A name is followed through a rename by
  its text, so that declarations that differ only in their names are paired in the order of the
  alphabet, and a declaration that was removed and came back counts by the change of the first one
  too.
- A change of any number here needs evidence over the whole corpus, never one project (contract).
