# ADR-008 — The review of a change is told by declarations, and the design review of the original is not ported whole

**Date:** 2026-12-24
**Status:** Accepted — taken by the navigator in the place of the owner, who asked it to decide by itself; it leaves a part of the parity with the original out, so the owner is told of it and may ask for the rest. Revised on 2026-12-24, with the first output (story 68): what another package sees of each kind of declaration, and what is compared on neither side; and with story 69: who uses each name that changed. Revised after the review of round 12: a struct changes for others, by the order or the number of its fields, where a literal of it with no keys was found. Revised with story 70: the packages whose tests may cover a change, as candidates. Revised again after the review of round 13: a literal with no keys depends on the sequence of the fields with their types, of any struct that an exported name leads to. Revised with story 71: the review starts with the issues that the change made. Revised again on 2026-12-25 with story 72 and bugs 103 and 113: the document for an agent, and a command that can be pasted into a POSIX shell and into PowerShell. Revised after the review of round 15: a field that stops being embedded, a struct with no name, the type of a variable and a name that a `//go:linkname` reaches; what the two analyses of a review share (story 115), and the issues of a package in focus (story 116). Revised after the review of round 17: the kind of a declaration and the package that a name comes from are compared, and a path that goes up from a link is read as the system reads it. revised after the review of round 19: what a constant comes from where its value is not known, and a path that the system refuses. Revised on 2026-12-26 with story 75: who owns the code that a change reaches, and which decisions a note about what was not read bears on

## Context

The original has a design review beside its report. Five flags read one assessment of nineteen
sections: `--design` prints all of it for the whole project, `--agent` gives a bounded JSON document
to a coding agent, `--focus MODULE` reviews one module and what it reaches, `--changed-since REF`
reviews what the working tree changed from a revision, and `--context PATH` adds facts that a person
declares in `.coupling-context.toml`. The vision asks for every command and every output of the
original, and nothing of this was ported.

Spike 62 read it, about 4,300 lines with their tests, against the port. Three things came out.

The review of the original is about modules: for a change it lists every module that a changed one
reaches. On the last commits of Helm and of Jaeger that could be placed (41 and 54), that list is 11
and 34 other packages at the median, where the packages that import a changed one are 6 and 3, and
those that use a name that the commit touched are 2 and 1. A list of a third of a project for a
small commit is one that a person stops reading.

The port can say the last number, and the original cannot: each reference of the port has the name
that it uses and the declaration that it is made in, the project can be read as it was at a revision
(ADR-005), and what a file exports is already compared between two versions of it.

Several sections of the assessment state what nothing backs. The alternatives of design carry scores
that are four constants put in the formula, the same for every pair. The scenarios are scores from
numbers that a person typed. The priorities multiply the findings by a value of the business that a
person declares. And four findings of abstractions (bodies that are equal, records with equal
fields, functions that only forward, a private type in a public signature) are normal Go, with no
test of the original that shows one as a defect.

The rules of the project apply to all of it: a declared fact is never shown as an observed one, what
is missing is a question and never a claim of safety, and a candidate of a test is no passing check.

## Decision

**The port reviews a change, and tells it by declarations.** `--changed-since REF` compares what the
files of each package declare at the revision and in the working tree, and says of each declaration
whether it was added, removed, changed in what other packages see, or changed only inside; of a
variable it may say that which of the last two it is cannot be known. Under each name that changed
or was removed it lists who uses it, and where. It gives the packages whose tests may cover the
change, as candidates, and the issues that the change made, worsened or resolved, from the
comparison that `--baseline` makes. `--agent` gives the same as one bounded document, for a change
or for the package that an agent is about to edit (`--focus PACKAGE`).

What follows from it:

- The revision is taken as it is given, as `--baseline` takes it, so that one name means one commit
  in every flag; when it is no ancestor of `HEAD` the text says so and gives the command with the
  merge base.
- Four lists never mix: what was found in the code, what was seen in the history, what a person
  declared, and what is not known. An empty list has its sentence, "none in what was read", with
  what was not read. A test is a candidate, and the document says that nothing was run.
- What a person declares — the rules that packages share, the decisions that were recorded, the
  owners — is read from `.coupling-context.toml`, the file of the original. It is a second file by
  intent: nothing in it can change a score, a severity or a grade, and a file that can and one that
  cannot are easy to tell apart. These come after the review of a change was used on a real project,
  since they are worth what people declare, and the original has no evidence that anyone does.
- Not ported: `--design` as one output of nineteen sections; the alternatives with scores; the
  scenarios; the priorities with a value and an effort; the exposures; the four findings of
  abstractions; the hierarchy; and the absolute path, the state of the tree and the fingerprints of
  the provenance, which the rule of the same bytes on every machine forbids.

**What another package sees of a declaration.** A change is told as one for others only when what a
package that uses the declaration depends on is not as it was, and as a change inside otherwise:

- of a function or a method, its signature, with no name of a parameter, and never its body; the
  name of a type parameter is no change, and the type parameters of a method follow those of its
  receiver in one sequence, so that a signature that takes one in place of the other has changed. A
  method whose receiver was a value and became a pointer changed for others, as a value no longer
  has it; the other way is a change inside;
- of a type, what it is, without the members that are declarations of their own: the exported fields
  of a struct and the exported methods of an interface, each compared by itself;
- of a struct, also the sequence of its fields with their types, where a literal of it with no keys
  was found in another package: such a literal stops compiling, or gives another field with no
  error. Where one was found, any change of that sequence — a field more or less, another order, a
  field in a place that is another field or has another type — tells the struct as changed for
  others. Fields that change places in a struct with one that is not exported are a change only
  inside, since no other package can write such a literal. Another package can write one of a struct
  whose fields are all exported and that an exported name leads to: its own, an alias, a type
  defined from it, or a list or a map that leaves the type out; the literal is found by the type
  that it is written for, through the types that other packages define from the struct. A field that
  only has another name in the same place, with the same type, is no change of the struct. The
  review says the reason and shows those literals first. Where none was found in what was read, the
  struct is told as if there were none, and is named under what is not known: one may be in a test,
  in a generated file or outside the project. A struct that lost its last field has no field to tie
  the values of such a literal to, and the literal is found all the same. Where a field is removed
  and such a literal is found, the entry of the field says that the literals are told with the
  struct, and not that nothing is left without it. As first written the rule compared the order and
  the number of the fields of an exported struct, and the review of round 13 showed a field removed
  with another put in its place, and a struct that is not exported reached by an exported alias,
  both told as inside. The order of the methods of an interface is nothing that another package
  depends on;
- of a field, its type; a field whose type has no name is one declaration, whole, so a change of a
  part of it is told by the name of the field, where a trace names the part. A field that stops
  being embedded has changed for others too, though its name and its type are the same: the struct
  no longer has the fields and the methods that came with it. Those that are still used are listed
  under it. As first written the two had the same text and nothing was told, as the review of round
  15 found;
- of a constant, its type and its value as Go computes it, so that `1000` and `1_000` are the same,
  and, where that is not known, what it comes from: the values that are known, and what is written
  in place of the names of the package, since the value goes into the packages that use it;
- of a variable, its type, with no name of a parameter or of a result; the value is inside. The type
  is the one that the type checker found, when it has a whole one at the revision and now. When it
  has not, the two texts decide, if each names the type: the one that is written, or the one of a
  literal, of a conversion to a type that is written out, of a comparison. When a text does not name
  it either, as in `errors.New("a")`, whose package is not read, the change is told in a group of
  its own: "Changed, or what it rests on did, and whether other packages can see it is not known, as
  its type, its value or a length in it was not found on both sides", `changed-maybe-for-others` in
  the documents. A constant, or the length of an array, that rests on a value of a package outside
  the project is told in the same group when what it comes from is not as it was, through as many
  declarations of the package as it takes, but not through the result of a function. The same value
  written in another way, as `os.O_RDWR | os.O_RDWR`, is told there though nothing changed. A dot
  import in place of a named one is not, since a name that a dot import gives is written with the
  package that it is of, also where a field of it is read, while a key that may be a field and a
  member of a value are left as they are written (bug 133). A name with a capital that nothing
  declares, before a dot and beside an import with a dot, may be a package whose path does not tell
  its name, as `Kit` of `go-kit`, or a value of that import. It is told apart by a count, since Go
  refuses an import that nothing uses: with as many such names as imports whose names are not known,
  all of them are packages. Where the count does not tell, the name is written with every import
  that it may be of, so a change of the path of any of them is told, and so is a name that is only
  written in one of these imports, though nothing changed. As corrected in the eighth batch such a
  name was always taken for a value of the import with a dot, and the review of round 23 found the
  path of its import changed, and a constant with another value, with nothing told. Of 774 changes
  of these shapes between files that build, none with another value is left untold, where 28 of 432
  were, and 104 of 342 with the same value are told, where 168 were. As first written these imports
  kept the paths of the revision, so a module that only got another path told such a constant as
  changed; and a package of the module that is not there, or was not read, kept the path that the
  file wrote, where it now has the path that its module has now, when the build tells which module
  that is. The end of an import path is taken as the name of its package, and no other part of it
  is: as first written a name was tied to the import whose path looked like it, so that `kit` of
  `example.org/ext/go-x`, beside `example.org/ext/kit-tools`, was taken for the second, and a change
  of the path of the first was told of nothing (bug 145). In a file with one import left whose name
  its path does not tell, that import has the name that is left; with more than one, each name that
  is left is written with all of them and with itself, so that one name in the place of another is
  told. As first written the name was left out where there were as many names as imports, so that
  `x.T` changed to `y.T`, between `example.org/ext/go-x` and `example.org/ext/go-y`, was told as
  nothing though the callers stop building, as the review of round 26 found. Of 671 changes between
  files that build, with two or three such imports, 58 real ones were missed, and none is. Of about
  12,000 files of the eleven projects 246 have such an import: the count decides 238 and leaves 8
  open. What stays: where the paths of two or more imports of a file do not tell their names, the
  text of such a name rests on how many of these imports the file has, so each declaration of the
  file that uses one is told, though nothing changed, when another such import is added or dropped,
  when the path of another one changes, when what uses the name moves to a file of its own, or when
  one of these imports only gets another name in the file or has its name written; and a package
  whose name is not the end of its path, where that end is the name of another package of the file,
  is taken for the other one, and a change of the path that the name really comes from is not told.
  And a module that gets another path stays a known bug of this review: a declaration may be told as
  changed though nothing changed, in shapes that were not all looked for. The owner closed the
  search for them on 2026-12-25 (bug 131): who changes the name of a module is not reading this
  review for a broken reference. An exported name that a file of the package that was not read may
  declare is still told there. The key of a literal that is written with the type of an array, of a
  slice or of a map is a value, and is written with its package, so a dot in the place of the name
  of an import changes nothing there; as first written every key was left as it was written, and a
  constant that is the index of a literal, as in `[...]int{math.MaxInt8: 1}`, was told as changed
  for others when a dot took the place of the name of its import. The key of an inner literal whose
  own type is not written, as in `[]*[4]int{{MaxInt8: 1}}`, may be a field, and is left as it is
  written: a dot there tells the declaration itself as changed. A key of a literal whose type was
  not read, as in `k.M{MaxInt8: 1}`, may be a field or a constant, and it is left as it is written:
  when it is a constant and a dot takes the place of the name of its import, what rests on it is
  told as one that may be another. A name that nothing in what was read declares is taken as not
  known when it may be declared elsewhere: when its package was not read whole, or when its file has
  an import with a dot whose package is not known. A size or a length that rests on it is then not
  known either, and what rests on that is told as one that may be another, as with a named import.
  As first written such a name counted as known, and nothing was told of what rests on
  `unsafe.Sizeof(T{})` when another type of that import took the place of `T`, nor of what rests on
  `len([...]int{MaxInt8: 1})`, with a dot import of `math`, when another constant took the place of
  the index (bug 140). The checker of Go does not look at what a type that is not known is given, as
  `T` in `kit.G[T]`, so a name there is taken for what its file or its package has under it. The
  length of an array in what such a type is given, as in `kit.G[[a]int]`, is checked apart, as the
  only constant of a copy of its package with the imports of its file: that gives its value with
  each size of a word, and what each name in it stands for. A length that rests on a value that was
  not read is then not known there, as anywhere. As first written the names in it counted as known,
  and nothing was told of `func F(ext.G[[a]int])` when `const a = ext.N * 2` became `ext.N * 3`,
  though its callers stop building (bug 158). A part whose value is known is written with what its
  type is defined as, and not only with the name of the type, as in `unsafe.Sizeof(first +
  ku.Small)`: the value does not say how many bytes it takes, nor how it is divided. The same goes
  for a type or a variable of another package of the project, through its fields, its elements and
  what its pointers lead to. A function type or an interface of another package that the formula
  names is written whole, since the formula may call it, as in `unsafe.Sizeof(kit.Fn(nil)())`. One
  that is only reached by its name through another type, as a field of the type `Fn`, is told only
  as such: what a call of it gives is not followed. As first written a known part had the name of
  its type alone, and nothing was told of a constant that rests on it, beside a value that was not
  read, when `type kind int8` became `int64` (bug 155). The type of a variable has the name of each
  embedded field beside its type, since others select the field by the name that the type is written
  by, which may be an alias: `struct{ T0 }` that becomes `struct{ T1 }`, with `type T1 = T0`, is
  told as changed for others, where it was told as changed inside though a package that selects
  `N.T0` stops building, and the same type by a dot or by a qualified name is not (bug 144). A limit
  of it: `struct{ byte }` that becomes `struct{ uint8 }` is told too, though no other package can
  select that field; the history of a hub, which has a text of its own, does not count it. What a
  package declares is checked with words of 32 bits as well as of 64, and a length, a constant or
  the type of a variable that is not the same with both is compared by both: `const wordBits = 32 <<
  (^uint(0) >> 63)` that becomes `64` changes for others every declaration with a length that rests
  on it, though nothing changes on a system of 64 bits. As first written only 64 bits were looked
  at, and it was told as changed only inside (bug 152). A length that rests on what another file of
  the package declares, as `[len(t{}.F)]byte`, is taken from the reading of the project. Code that a
  word of 32 bits has no place for is compared by its value with 64 alone. The history of a hub
  works its lengths out apart, from the texts of single declarations at many commits, with no
  imports and no checkout, where a review has both sides whole; the two share the sizes and the way
  in which both numbers are written. The second check costs about a tenth more processor time in a
  comparison with a revision, and nothing in a plain analysis. A length that is checked apart is
  checked in one copy of its package, which keeps no imports: as first written a copy was made for
  each length, and the time grew with the square of their number — a file of 3,000 such lengths took
  39 seconds, and takes 1.6. Known limits, all on systems of 32 bits, each with a test that keeps
  what is told today: the check with words of 32 bits reads the files of the platform of the
  reading, so a constant with one file for each system, as `maxInt` in `int_amd64.go` and
  `int_386.go`, has no value there, and what rests on it is compared with 64 bits alone — a change
  that only 32 bits show is told as changed only inside; a formula with a function literal in it is
  compared with 64 bits alone too, as the bodies of functions are not checked again; and a length
  that 64 bits refuse and 32 give, as with `const c int8 = 1 << (w - 26)`, is not known, and a
  change of `w` is not told of what has it, while the output says that the package has errors of
  types. A constant of a package in another module is not trusted, even where a `replace` or a
  `go.work` puts that module in place, because a `go.mod` may ask for another version of it: so when
  a package gets a module of its own, what rests on a constant of its old module is told as one that
  may be another though the value is the same. As first written only its own text was compared, and
  the review of round 19 found a constant told as no change though its value was another. As first
  written the text of the value decided alone, and the review of round 15 showed a call that infers
  its type told as inside when the type changed. The group is rare: over 800 commits of Helm it has
  9 of the 2,319 declarations that are not as they were. Eight are errors made by `errors.New`,
  whose import went from `github.com/pkg/errors` to `errors`, and one is `Timestamper`, whose
  `time.Now` is now of another package.

A type that is not exported is seen, with its exported fields and methods, when another package may
get a value of it. So is a name that is not exported and that a `//go:linkname` of another package
of the project reaches, with that package among its users. The review took it for one that no other
package sees, though a trace showed the use. Nothing that a `main` package declares is seen, since
no package can import it: its changes are counted and listed only with `--all`. How the code is laid
out, and its comments, are in no comparison. The declarations are compared by their kind and by
their texts, in which each name of another package is the import path that its file gives it, and
what Go takes for the same is written in one way. The type of a variable and the value of a constant
are compared where the reading tells them. The files of a changed package that did not change are
compared too, as what they declare may rest on one that did. A variable whose type nothing tells is
compared by what its type rests on too: the lengths in its value, and the type of each function,
variable, field and method that the value names, through as many declarations of the package as it
takes; of a function of the package that is not generic, only the results count. The value of a
constant counts only in a length, and a type that has a name is told by itself. As first written
only the text was compared, and `var V = ext.New[[a]int]()` told nothing when `a` changed (bug 160).
Over the eleven projects two more declarations are told, both `wire.NewSet` of Grafana with a
function of another signature: nothing says that the result of a function that was not read does not
rest on what it is given, so that it may have changed is the honest answer. Such a variable may be
told though nothing changed for others: both of `var U, V = f()` when one result of `f` is another,
one whose function gives `t` in the place of `ext.A` where `type t = ext.A`, and one set by a
method, or by a function of another package, that gives what was not read, when a parameter of it is
another. Not told are: a member of a value of another package of the project whose type was not
read, as `kit.W.F`; a declaration of a package with no changed file, though it may rest on what
changed in another, as the length of an array does on a constant; and a file that a build line now
keeps from some systems. The output says so. As first written the kind was not compared and a name
of another package was its letters, and the review of round 17 found a constant that became a
variable told as no change, and a function whose import now named another package told as changed
inside. Whether the values of a type can still be compared or be a key of a map, whether it can
still be converted to another struct type, and its layout in memory are not judged. The output says
so. A struct with no name, inside a type, a variable or a signature, is compared whole, with its
tags and the fields that it does not export: all of it makes the type, and a package that writes
that struct out has to write the same. As first written those two were left out, and the review of
round 15 found the change told as inside. Three changes that break a user with no use to show are
told under what is not known, each only when the change is of its kind: a struct with its fields in
another order or with a field more, which a struct with no name can no longer be assigned to; a
field with another tag, which what reads the tags as the program runs sees, and which a struct with
no name can no longer be assigned to; and a new field or method of a type that another embeds, or
that embeds one, where a name may then come from two places. An exported method added to an
interface is told as added, and not that the types that satisfied it no longer do. And some changes
are told for others though most users go on building. These are examples, and not a list of all: an
alias written in a signature or a field in place of its type; a parameter that takes more than it
did, as `string` that became `any` or `io.ReadWriter` that became `io.Reader`; a named interface in
place of the same one written out; a struct that became a list of the same values; a type defined
from another with the same fields; an exported constant whose text names a hidden one that only got
another name; and a name of a package that two imports may give, when one of the two changed. Not
told, and known only by reading: the value of a package outside may change with its version in
`go.mod`, with no change in the text of the project.

**What is compared on neither side.** A changed file that could not be read or that does not parse,
on one side at least, is compared on none, and is told with its first error: what it declares would
read as all new or all gone. A changed file that the analysis leaves out — a test, a generated file,
a file for another system, one that the configuration excludes — is told by its reason and not
compared. And a Go file that the analysis reads and of which nothing tells an earlier version — one
that git ignores, one behind a link, one of a submodule — is told under what is not known: whether
it changed cannot be said. The same holds for a file that a sparse checkout leaves out and for one
behind a filter of git that only the filter could compare, each with a reason of its own; a file
under Git LFS is known by the checksum in its pointer. A file of a package below `testdata` that an
import names is told as not in the checkout when a sparse one leaves it out, and not as one of a
directory that Go leaves out.

**Who uses what changed** (story 69). Under each name that was removed or changed and that other
packages can see are its uses in the other packages of the project, by package, each with the kind
of the reference, its strength, the file and the line.

- A name that changed only inside has its uses listed too, when other packages can see it: what it
  does may have changed for them, and its callers are the ones to test.
- A use is listed once, under the most specific name that changed; the wider name says how many are
  told under its parts. A use of a part that has no entry of its own is listed under the wider name,
  and names the part.
- The uses of a removed name are those at the revision, told as of the revision. One that is still
  in the working tree is told as found in the code, with nothing left that declares it. A
  `//go:linkname` is always told so, as it names what it reaches whether or not anything declares
  it. It is not told when the name may come from an embedded type outside the project, and it is
  missed when it goes through a local variable whose type is a struct with no name: the text says
  "was found".
- The packages that depend on the package directly are a list, and those reached through others a
  number, by the walk that `--impact` makes from all the direct dependents. For a change that no
  other package can see, what it reaches inside its package is not followed, and that number of
  direct dependents is the bound.
- "No use was found" always comes with what could hide one: the package is below `internal`, where
  the users found are all that the language allows — unless only a part of its module was read — or
  it is a command, or it can have users outside the project; and the files for another platform or
  behind a build tag that were not read.
- The revision is read whole, since its issues are compared, and as the checkout writes files
  (ADR-005): what a sparse checkout leaves out is neither added nor removed, a link is told as it
  was, and a file of no revision that has no place there has its uses not told of the revision. The
  notes that hold only for the revision are told apart from those of now, and speak of uses and of
  declarations, but for those that say how the issues of the two sides were matched.

**The packages whose tests may cover the change** (story 70). The review names them: those that
changed, those that use a name that was removed or changed, and those whose test files import a
package that changed. The unit is the package, which is what `go test` runs; matching a test by the
last part of a called name would match every `New` and `Close`. They are candidates: the command
runs no test, prints the `go test` commands for a person, one for each module, and never cuts them.
A changed package with no test file is told as that, and not as untested; one whose test files were
not read is told apart. Of a test file only the imports are read, so a package whose tests reach the
change through other packages, or through a name that is as it was, is missed. On 60 commits each of
Helm and of Jaeger a change had a median of 4 and of 3 candidates, and at most 21. A command that
the review prints, pasted into a POSIX shell or into PowerShell, runs exactly the program and the
arguments that it shows, whatever the names are, by one rule on every system: a word that is not all
of characters known to be plain is between single quotes, `@` and `,` among them, and so is one that
starts with `=`, which zsh takes for the path of a program; a name with a single quote, straight or
typographic, or with a character that is not seen as it is gets no command and is told; and `--json`
gives each command as a list of arguments, which is what a program uses, the one that finds the
merge base among them where there is one to show (`merge_base_command`). The commands of this tool,
the gate and the review from the merge base, have the path as the person typed it and the flags that
change what is judged: `--config`, `--git-months`, `--max-deps` and `--max-dependents`. Without them
the gate could judge by another configuration than the review. A path is read as the system reads
it: a `..` after a link is what is above the place that the link leads to, as the shell, git and `go
test -C` take it, and so it is for every flag. A path that the system refuses is refused as it was
typed, also when its text, made shorter, leads to what is there: the review of round 19 found a
review of another directory, and a printed command that did not run, for a `..` after a link that
leads nowhere. On Windows the system itself shortens such a path by its text, and the tool does as
it does; a configuration whose name starts with `-` is printed with `./` before it, since PowerShell
takes such a word apart. `go test` runs from the directory that the path stands for: none has to be
named for `.` and `./...`, and `./shop/...` gives `go test -C ./shop`. As first written the `/...`
stayed in the name of the directory, and the review of round 15 got a command that Go refused.
`cmd.exe` is not supported, as it takes no single quotes, and `GOWORK=off` in front is for a POSIX
shell alone: the review says both, and what to do in PowerShell. As first written such a name was
put between double quotes, inside which a shell still runs what `$(…)` holds, and the join of the
story ran the command of a directory name by pasting the line. As corrected then, the rule was for a
POSIX shell alone; in PowerShell a single quote inside a name ends the text, a typographic one too,
and what follows it ran (bug 113). The cost of the one rule is that a path such as `/home/o'brien/x`
gets no command, in any shell nor in `--json`.

**What a change reaches through names that are as they were** (story 100). A change of a name that
other packages cannot see, or of the body of one that they can, is followed inside its package to
the names that others can see, and from there from package to package, to a fixed point; each line
tells how many packages away it is, and through which name. Helm `d17e603d4` was the miss that asked
for it: the change is in a function that is not visible, and the commit had to change the tests of
`pkg/chart/v2/lint`, `pkg/action` and `pkg/cmd`, one, two and three packages away, none of which was
a candidate. The packages that are reached are candidates for the tests in a list of their own,
last, with a command of its own: no declaration that they use was found to have changed, which is
weaker evidence, and the output says so. It moves no issue, no score and no gate, as what is
followed is not in the model of the couplings; the references come from the walk that ties a package
to the others, kept only for the analysis of now of a review.

What starts it is every name that is not as it was, by the part of it that changed. A struct starts
from each field that is not as it was, hidden or not, and in a struct the field is what uses its
type or its length, so the way goes on to who uses that field and not to all who name the struct.
What is new or gone starts at who has the same text and gets another thing by it: a method or a
field over a promoted one, added or taken away, or another type that is embedded. An interface
starts only at who rests on its set of methods, a declaration that asserts it or switches on it,
also through one that embeds it, and only when a method is new, gone or of another type. Who asserts
is told by a reason of its own, since the interface itself did change. Who names an interface in a
parameter, a field or a result is not followed, nor is who gives a value of its own type for it,
which the compiler checks. Nothing is followed from a changed file that was not compared, and the
review says so in a sentence of its own. The first review (round 33B) found that a hidden field with
another type reached nobody, that a type in a field stopped at the struct, and that a method added
over a promoted one was missed. The second (round 34B) found that, as corrected then, a method more
in an interface was followed from its name to all who name it: 21 packages for one getter on a
commit of Hugo, where 2 are right.

What is not followed is told wherever something was followed, also when nothing was reached, since
silence would read as "nothing else is reached": a call through an interface, a function that is
held as a value and called later, a variable that one function sets and another reads, an `init`, a
struct that is only copied, compared or converted, reflection, and a member of a value or of an
embedded type from outside the project, as the reading has no types of other modules
([ADR-006](ADR-006-reading-a-go-project.md)). Two limits are written here alone: a method of an
interface with no name is taken for the function of the package with the same name, and when the
constraint of a generic struct and one of its fields change at once only the field is followed. A
table of 130 pairs of a change and a use holds the ways, as the packages of one test, and another
one 12 changes of an interface against 29 ways to have to do with it.

Measured on the commits of story 70: the candidates of a commit go from a median of 4 to 7 on Helm
and of 3 to 4 on Jaeger, the most from 21 to 25 and to 26, and in all from 359 to 498 and from 322
to 374 on 60 commits of each; no list is most of a project. On the 202 of the last 300 commits of
Hugo that change code, 845 packages are reached, 21 at the most in one commit. How useful the added
candidates are is told by a proxy only, the tests that a commit changed in packages whose code it
left: on Helm 19 of 45 such packages were candidates already and 5 more are among those added, and
on Jaeger 32 of 40 and none more. So the group is weak evidence, and is kept apart and last for
that. A review of Grafana takes 28.8 seconds of processor time where it took 27.7. Who uses a
visible name that changed is told under that name and followed no further: one such name reaches
more packages than a hidden one, so its evidence would be weaker still.

`--agent` gives one JSON document with a format and a version of its own,
`golang-coupling/agent-review`, for a change (`--changed-since REF`) or for a package that is about
to change (`--focus PACKAGE`), and is refused without one of the two (story 72). Each list has a
limit and says how many entries it left out; what was not analyzed is never cut. It has no path of
the machine and nothing of its state. Nothing that the project wrote is in it but names, each in a
field of its own or between quotes in a sentence, and the texts of the declared rules and decisions,
which it tells as what somebody wrote and cuts at 500 characters, because an agent may take what it
reads for a request. A focus tells no change. It tells the issues of now that have the package as
their source or as their target, in two lists: those about the package itself and those with others,
so that the couplings of a hub leave a place for what is said of the hub. None of them is said to
come from a change. That needs the history, which on Grafana brings a focus from about 9 to 15
seconds of processor time; `--no-git` leaves it out, with its note (story 116). The issues of a
change that nobody can compare with the revision have a list of their own, `not_compared`, which is
there only when there is one, and none of them says whether a changed package made it. Both forms
say how many files were not read for being for another platform or behind a build tag, since a use
may be in them.

**A package that moved** (story 166). The issues of a package that came from another directory are
paired as in a comparison with a baseline, and a note says which packages these are and that it is
inferred (ADR-005). The names in it are not: the review tells the package as gone from one directory
and as new in the other, with each declaration as removed and as added, since that is what who
imports it has to change for. The tests to run are those of the new directory.

**The issues of the change** (story 71). The review starts with the issues of the comparison with
the revision, from the same two analyses that `--baseline` makes: those with a changed package as
their source or their target come first, and each of the others says what is not the same on the two
sides, only when the analyses show it. The configuration is that of now on both sides, so it is
never the reason. The review fails no pipeline, and names the gate that does. On 120 commits of Helm
and of Jaeger the review and `--baseline` told the same issues in all of them. It costs what the
comparison costs, less what the two analyses share (story 115): the analysis of a revision takes
from the one of the present what git names by its content or by its commit, in the memory of the run
and never in a file. On Grafana, a review or a comparison with a revision takes 24 to 28 seconds of
processor time, against 40 to 43 when the issues first came into the review, and one analysis takes
about 15; the sharing itself saves 10% to 15%, and the rest came with the other changes of that
work. Its peak of memory is 701 to 779 MB, against 538 to 691 MB before, and what raised it was not
isolated. In 410 answers on four projects, not one byte changed with the sharing. The points of
`--history` share nothing: twelve of Grafana take about 180 seconds of processor time and less than
500 MB. The issues stay in the review by default, and the owner is told of the cost. Where nothing
that the analysis reads changed, the review makes one analysis and says that the issues are those of
the revision (story 106). The names of the changed files do not tell that: a Go file may be a link
to a text, git may be told to take a file as unchanged, and commits that were put back leave the
same files with another history. So the texts of the files on the two sides are compared, but for
how their lines end, and the commits of the two histories that changed a Go file. Where something
differs or cannot be told, as in a shallow clone, for a revision that is no ancestor or for a Go
file that git ignores, both analyses are made. On 133 pairs of commits of eleven projects the
documents were those that two analyses give; 115 of the pairs met the condition by the names, and
none of these told an issue. In 176 histories made at random, with ties, commits put back and dates
out of order, the documents were the same too, and all 22 that had a new, worsened or resolved issue
took both analyses. The comparison takes 2 to 5 seconds on Grafana against about 30 for the second
analysis, and such a review 26 seconds of processor time against 39. The revision is still copied,
since the rest of the review reads it. As first written the names of the configuration were listed a
second time, without `coupling.toml`, so its removal was told as nothing changed; they are those of
the search for the file now, written once. And a link named as a major version, `v2`, to a directory
of the module was followed on one side only, which hid a fall of the grade: such a name that is a
directory and is not in the copy takes both analyses. Some changes take both analyses and change
nothing, which costs only time: the mode of a Go file, a commit of tests that was put back, and Go
files under `testdata`, `vendor`, or a directory that starts with `_` or `.`.

**The rules that a person declares** (story 73). `--changed-since` and `--focus` read
`.coupling-context.toml`, the nearest one from the analyzed directory upward, or the file of
`--context FILE`. Of the original, `[[rules]]` and `[[decisions]]` are ported, with `version = 1`; a
rule has an id, the packages, a description and how the rule is verified. For each rule of a package
that changed, or that is in focus, the review names the other packages of the rule, in a list of its
own. A rule is told for a package with a declaration that is not as it was. It is also told, in a
list of its own with the reason, for a package of which a Go file changed and was not compared, as
generated code: that package did change, and what changed in it is not known. As first written such
a package touched no rule, and the review said that no rule selects a package that changed, which
the review of round 31 found. It asks one question, of a rule that names no verification. A rule is
no coupling: no other output opens the file, and nothing that is judged changes with it — eleven
outputs give the same bytes with no file, with a file and with a broken one. The rules are those of
the file as it is now: the review says when that file changed or was removed in the change, and does
not read the one of the revision. Each rule starts with the word "Rule", so that an id cannot pass
for a heading of the review, and a text that a person wrote is cut at 500 characters wherever it is
read whole. Not ported: going on from a declared neighbour to who uses it, as a declared fact is no
step of a path in the code; the tests of those neighbours as candidates, as nothing read says that
they cover the change; `suggested_boundary` and the other questions; and the reasons that join a
rule with the history or the code. `modules` is an error that names `packages`, and each other
section of the original is an error too, so that nobody believes that it is followed. Limits: a
package of a rule that is only for another platform, or behind a build tag, is not among the other
packages; and a file of the rules that is a link to nothing is taken for no file, as the
configuration is.

**The decisions that a person recorded** (story 74). The same file records decisions:
`[[decisions]]` has an id, the packages, a reason, `review_on` with one or more of `changed`,
`new-issue`, `worsened-issue` and `cross-team` (story 75), and for a person the options that were
rejected and the evidence, which is shown and never read. A review answers each decision that the
change touches: to review when a trigger fired, with what fired; not known when none fired and one
could not be checked, with what was missing and what a person can do; and kept only when each of its
triggers was checked and none fired. The decisions that the change does not touch are counted, and
never called kept. Those of them of which a trigger could not be checked are named below the count,
with what was missing and what ends it, once for all those with the same reason, as with a count
alone nobody knows what to look at; what bears on every decision is told once, above. The issues are
those of the comparison of the review, by its keys and severities, a Low one too: a threshold here
would be a second model. A decision changes no issue, severity, score, grade or gate, and nothing
that is judged reads the file. With `--focus` there is no answer, as nothing changed yet. Not
carried: the original says `retain` when no trigger fired and there was a comparison at all, without
looking at what the comparison could not compare, which is "kept" for what nobody checked.

| Trigger | Fires when | Not checked when |
|---|---|---|
| all four | | a pattern of the decision selects nothing on either side, starts outside the analyzed directory, or selects a place that was not read |
| `changed` | a package has a declaration that is not as it was, or was added, removed or renamed | a file in its directories changed and was not compared, could not be read, or has no earlier version; test files do not count |
| `new-issue` | an issue that the comparison tells as new has one of its packages at either end | there was no comparison; an issue about its packages was not compared; code of now was not read whole; the history was not read, was cut or lacks parts; a changed file that the analysis does not read, or a file with no earlier version, is in one of its packages or imports one; a package that a pattern selected at the revision is there no more |
| `worsened-issue` | the same, with one that worsened | the same, and also when code of the revision was not read whole: an issue that this hid is told as new |
| `cross-team` | a file uses a changed name that other people own, and the name or the use is in a package of the decision | nobody declared an owner; the owners of such a use are not known; a changed Go file was not compared and may be an end of such a use; a file of now that is not read for its uses imports a package with a changed name of others; code of either side was not read whole |

An issue has two ends, and what was not read is looked for at both: the file has the end that
refers, so the other end is a package that its imports name, and a `//go:linkname` counts as an
import of the package that it names. Where the imports of such a file cannot be read, no decision
has its issues checked, which is told once. A file that a tool wrote names none, as the model takes
no coupling from it. As first written only the directories of the decision were looked at, and the
review of round 33 found three decisions kept for what nobody had checked: a new issue in a file
that git ignores, one in a changed file of another package behind a build line, and one in a package
that only moved. The correction crossed 26 reasons for which a file is not read or not compared with
the three triggers and four places of the file, each on a repository in which the file has a new
issue, and the run found a fourth way, a file behind a filter of git. With the fourth trigger as a
column the table found a fifth, before any review: a file that did not change and that nobody reads
for its uses, as generated code or one behind a build tag, may use a changed name that others own,
and the decision was kept. It is told now, with the file named. The table has 46 reasons and 736
cells: 12 to review, 387 not known and 337 kept.

A note about what was not read leaves not known only the decisions that it may bear on. Where it
names packages that were read and of which not every reference is known — errors of types, names
that were not found, a cycle of imports, a program that needs its tests, several programs in one
directory, a module for a newer Go — these are the decisions on those packages, on those that use
them, and on those that any of these uses, however many steps away. The packages that they import
were not enough: a name with no type hides what is used through it, also in another package, and a
type may come from a package that nobody there imports. A note about code that was not read at all,
as a package with no file or a file that does not parse, bears on every decision, as nobody knows
what that code uses. As first written every note did, so one directory of tools with two programs
left not known all the decisions of a project: 72 of 72 in a copy of Helm, where 1 is now, 248 of
248 in Jaeger (10, of which 9 are for two packages whose files came from another directory), 122 of
122 in Prometheus (3) and 324 of 324 in containerd (7). A go.mod that Go refuses and does not read
to build the project hides no issue: what changed below it is told by its files.

A name that nothing that was read declares bears on every decision, with the name, its package and
what ends it told once. The type of such a name comes through an import of a file that is not there
or was not read, or the file that uses it has lost its own import, so nothing that was found tells
where it leads. The review of round 36 found a decision kept in a checkout that lacked a generated
file, and to review where the file was; the rows of the table that would have caught it, the import
in what was not read against each trigger and each place, all failed. It is looked for by the errors
of types themselves, and not by the notes, so it is also seen in a module for a newer Go, beside a
declaration that could not be checked, in a cycle and in a directory of several programs, and for a
name that only a test, a file behind a build tag or one for another platform declares, or a file
that the configuration leaves out. A name is declared nowhere only when nothing from outside the
project could give it, as what is outside leads to no package here. The question is asked of a name
that stands alone or before a dot, which an import with a dot, or one whose name nobody knows, may
give; of a name of a package of the project; and of a field or a method of a type, also one that an
interface asks for, which a type from outside that it has embedded may give. Of another module that
the build takes as published, because its go.mod requires it and no file puts the one of the project
in its place, what is published may give it. A wrong argument, a value of a wrong type or any other
error between names that are declared is none of these: the notes stay narrow for them. Two programs
in one directory and a module for a newer Go have no hole of their own: each file there is read with
its imports, so what a name of it leads to is among the packages that the note reaches. In the
copies of Helm, Jaeger, Prometheus and containerd above, the answers with two programs are the same
1, 1, 3 and 7; with a file of a command or a client that lost an import all the decisions are not
known, where 64, 14, 100 and 272 were. None of eleven projects has such a name, and none of the 473
published modules, with 11,787 packages, that a scan of a module cache read. As first written the
question was asked at one of the places and not at the others, and the scan by the review of round
37 found the name told of seven modules that build, `quic-go` and `client-go` among them, where
every decision was then not known. The names are looked for only when a review has recorded
decisions to answer: for every analysis they cost 11% of the processor time of a report of Grafana.
Limits, each a decision that is kept though nobody checked it, in code that does not build: an
import from outside that nothing uses, beside a lost one, hides the lost name, as it may be the one
that gives it, also when it is of another package with the same last element, as
`example.com/x/store`, but not when it is of Go itself; and a method that only a file which is
missing, or was not read, declares, on a type that has one from outside embedded, also one of Go as
`sync.Mutex`, is taken for one of what is embedded.

Where files of a package may have come from another directory and nothing makes it certain, the
volatility does not count the commits that they had there (story 168), so an issue of it may be
missing or milder. The note that says so leaves not known the decisions on the
issues of the packages that it names and of those with a coupling to one, and no other: an issue is
of one package or of one coupling, so it goes no step further, unlike a reference that is missing.
Where the commits are counted nothing is missing, so the note on that is no gap.
The two notes that say that nobody looked whether files came from elsewhere name no package, so they
bear on every decision. When a package is no more, and what the packages declare does not show which
one it became, or shows that it is a part of another, an issue of it that got worse is told as new.
`new-issue` brings such a decision back, and `worsened-issue` alone is not known, for either end of
the issue. A Low issue counts here, though the note of the comparison leaves it out. The packages
that are paired leave nothing open. A limit: two packages that changed together where the files
were, and that do not refer to one another, are told in no such note, and a decision on the other
one is kept.

A changed file that is not Go makes `changed` not known where the patterns select its directory,
with the file named: a decision may rest on anything there, as a schema. It touches no rule, which
is about what packages share in their code. The file of the decisions itself is left out, as the
review says when it changed. On the last hundred commits of this repository and of Helm, with one
decision for each package, no answer was not known for a file that is not Go alone; on twenty
commits of Helm and of Jaeger no trigger of the issues was not known. A note that the tool does not
know is taken as a gap, so that a new note about what was not read makes the answer not known until
somebody says otherwise. Limits: an ignored file never ends by itself, so the decision on its
package is not known in every review until the file is in git or the decision leaves that package
out, which the text says; an ignored file that was there at the revision and is gone now is seen by
nobody; and an ignored `go.work` is taken as it is now.

**The owners of the code that a change reaches** (story 75). The review tells the owners of a
changed name and of the files that use it, when they are not the same. They come from the first of
`.github/CODEOWNERS`, `CODEOWNERS` and `docs/CODEOWNERS` at the root of the repository, where GitHub
looks, with the last pattern that matches winning, and before it from `[[components]]` of the
context file, whose first component that selects a package decides, as in the original. Owners are
of files: a package with files of two owners is told as it is. A use is of the same owners, of
others, of nobody, or its owners are not known, and the last is never one of the others. One owner
in common is enough, as GitHub asks for the approval of one: in Prometheus each line has the default
team and one or two people more, so comparing the whole sets would tell every use as a crossing.

The forms of a pattern are those of GitHub's page about code owners (read on 2026-12-26) and of
gitignore, which it refers to. A line in another form (`!`, `[ ]`, `\#`, which GitHub does not read
either, an element that is empty or goes up, an owner that is no `@user`, `@org/team` or email) is a
note with its number, and what it may stand for is not known. Of the 1,357 rules of Grafana none is
in such a form. With no such file one sentence says so, and nothing is asked for each package.

The review tells once, before what was found in the code, who owns code that uses a changed name and
no changed file, as those may not know of the change. In each package it tells which names cross to
which owners, with the names of the same owners in one line. As first written each name had its own
line, and a commit of Grafana had nine in a row that said the same. On the last hundred commits of
Grafana that change Go code, 21 cross owners and 10 reach owners with no changed file. The block of
a review that crosses has 8 lines at the median, a twentieth of the review, and 18 of 261 at the
most.

It judges nothing. A use of others is no coupling by itself, no issue asks who owns a file, and the
outputs that judge give the same bytes with the files, with none and with broken ones. Limits: the
owners are those of the files of the checkout, where GitHub takes the file of the branch that a pull
request goes to, and the review says when the change has one of the files; a person and a team that
has them read as two; and whether an owner exists or may write to the repository is not looked up.
And a use through a type from outside the project is not seen, as `cur.Load().Reset()` with a `cur`
of `atomic.Pointer[store.T]`, or `slices.MinFunc(...).Reset()`: nothing outside is read, not even Go
itself. It cannot leave the answer not known, as nearly every project has such types, so each
decision for which no use of others was found says it, in the text and in both documents.

## Alternatives considered

- **The assessment of the original, whole.** It would keep the parity and the single command.
  Against it: its scope is every module that a change reaches, which the measurement shows to be
  unreadable at the size of a Go project; a third of its sections give a number or a judgment that
  nothing in the code backs, which the first rule of the project forbids to show as a finding; and
  its priorities, its external interfaces and its comparison are in the port already (`--hotspots`,
  `--deps`, `--baseline`). It stays possible on top of what is decided here.
- **A review by packages**, with the list of all that a changed package reaches — rejected on the
  same measurement. The reach stays in the review as a number, and as a list when it is asked for.
- **The merge base as the revision**, since the original compares with the tip of a branch and so
  shows as changed what that branch gained meanwhile — rejected: the comparison with a baseline
  takes a revision as given, and two meanings for one argument are worse than a warning that names
  the command.
- **The changed lines of git with the spans of the declarations**, as the original reads a change —
  rejected: the comparison of the declarations is not misled by formatting or by a declaration that
  moves between files, needs no spans, and tells what other packages see apart from the inside,
  which the lines cannot.
- **A struct told as changed for others whenever its fields change their order or their number**,
  whether or not a literal with no keys was found, as first decided after the review of round 12 —
  rejected by a measurement: in 300 commits of Helm and of Jaeger it told 37 structs, 34 of them for
  a field added, which is the most common compatible change in Go, and none had such a literal in
  its project; nor was there one, of a struct of another package, in the code of Helm, Jaeger,
  Grafana and xp-mcp-server as it was then. Each would have sent a reviewer to read code for
  nothing.
- **The declared facts in `.coupling.toml`** — rejected: that file changes what a grade rests on
  (ADR-004), and a reviewer of a pull request has to see at a glance which of the two was touched.
- **Asking that a test writes the changed name**, to name fewer candidates — rejected for now: on
  Helm and on Jaeger it would leave 19 of 140 and 34 of 157 of the candidates by import, and would
  lose the tests that reach the change through another function.

## Consequences

- The parity that the vision asks for does not hold for `--design` nor for the sections left out.
  What a person loses with each is in the report of spike 62; the owner is told, and may ask for any
  of them as a story.
- A change inside a function that is not exported is the most common change and the weakest answer:
  no reference inside a package is read (ADR-003), so the review gives the packages that depend on
  the package directly as a bound, and says that it is one.
- A review that finds no user of a changed name is no proof that the change is safe. The text says
  so, with what could hide a user: a file for another platform, a module outside the project, a type
  that satisfies an interface with no declaration.
- The comparison of declarations needs what a file declares and does not export, and the bodies,
  which the reading of the exports (story 50) leaves out.
- The view of the web panel that plans a change waits for these stories (ADR-009).
