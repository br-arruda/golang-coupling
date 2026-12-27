package manifest

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Note is something that one run did not look at.
type Note struct {
	// Name is short, in kebab-case, and never changes.
	Name string
	// Text is one sentence for a person.
	Text string
	// Quoted is the same sentence with each name in it between quotes that the name cannot close, and without the words of git,
	// for a reader that has to tell what the tool says from what a project may have written.
	Quoted string
	// Lacks is for a note about code that could not be read whole, and empty in any other: how much of it there is, as the reason of
	// a grade says it. No gate passes with such a note, and no grade is an A.
	Lacks string
	// marked is Text with the backquotes of its names told from those of the sentence, and empty where no name needs it.
	marked string
}

// Marked is the same sentence as Text, in which what is between two backquotes is code: a "\" comes before each backquote of a
// name, which is a letter as any other, and before each "\" of one.
func (n Note) Marked() string { return cmp.Or(n.marked, n.Text) }

func (n Note) withMarked(sentence string) Note {
	if sentence != n.Text {
		n.marked = sentence
	}
	return n
}

// Naming is how a sentence writes the names that it has.
type Naming struct{ isQuoted, isMarked bool }

// Name writes one name.
func (n Naming) Name(name string) string {
	if n.isQuoted {
		return legible.Quoted(name)
	}
	return n.words(legible.Name(name))
}

var asLetters = strings.NewReplacer(`\`, `\\`, "`", "\\`")

// words are those of a project or of git, in which nothing is a mark.
func (n Naming) words(text string) string {
	if n.isMarked {
		return asLetters.Replace(text)
	}
	return text
}

// All writes each of these names.
func (n Naming) All(names []string) []string {
	written := make([]string, len(names))
	for at, name := range names {
		written[at] = n.Name(name)
	}
	return written
}

// NoteOf is the note with this name and what the function says, which is empty when there is nothing to tell.
func NoteOf(name string, says func(in Naming) string) Note {
	return Note{Name: name, Text: says(Naming{}), Quoted: says(Naming{isQuoted: true})}.withMarked(says(Naming{isMarked: true}))
}

// ImportsNotRead is the note of these files, which changed, which no analysis reads, and of which nobody knows what they import.
func ImportsNotRead(files []string) Note {
	return NoteOf("imports-not-read", func(in Naming) string {
		return in.listed(files,
			"changed file {names} is none that the analysis reads, and its imports could not be read either, so an issue of it may be about any package; look at it yourself",
			"changed files {names} are none that the analysis reads, and their imports could not be read either, so an issue of them may be about any package; look at them yourself")
	})
}

// NamesNowhere is the note of these names, each with the package that uses it, that no file that was read declares, now or at a revision.
func NamesNowhere(names []string, atRevision bool) Note {
	ends := "have {it} there and read, as one that a tool generates, or correct the name or its import"
	if atRevision {
		ends = "a revision whose code is whole ends this"
	}
	says := func(is, it, file string) string {
		return "{names} " + is + " declared in no file that was read, so nobody knows to which packages " + it + " may lead: " + strings.Replace(ends, "{it}", file, 1)
	}
	return NoteOf("names-declared-nowhere", func(in Naming) string {
		return in.listed(names, "name "+says("is", "it", "the file that declares it"), "names "+says("are", "they", "the files that declare them"))
	})
}

// notesOf are the notes with these names and sentences that have something to tell.
func notesOf(sentences func(in Naming) [][2]string) []Note {
	var all []Note
	quoted, marked := sentences(Naming{isQuoted: true}), sentences(Naming{isMarked: true})
	for at, each := range sentences(Naming{}) {
		if each[1] != "" {
			all = append(all, Note{Name: each[0], Text: each[1], Quoted: quoted[at][1]}.withMarked(marked[at][1]))
		}
	}
	return all
}

// OnlyForFindings says whether the note is about the history or the volatility, on which only a finding and a score rest. Any
// other note is about what was read of the code, and bears on whatever is told of it.
func (n Note) OnlyForFindings() bool {
	switch n.Name {
	case "history-not-read", "shallow-history", "mostly-wide-history", "wide-commits", "exports-not-read", "ties-not-read", "commits-from-elsewhere", "files-from-elsewhere", "files-from-elsewhere-not-read", "files-from-elsewhere-not-compared", "volatility-unknown":
		return true
	default:
		return false
	}
}

// NoHistory is why the history of git was not read, in words that follow "because".
type NoHistory string

// The reasons why there is no history.
const (
	NoRepository NoHistory = "the directory is not in a git repository"
	NoGit        NoHistory = "git is not installed"
	OldGit       NoHistory = "git is too old"
	UnreadIndex  NoHistory = "the index of the repository cannot be read"
	GitFailed    NoHistory = "git failed"
	PartialClone NoHistory = "the repository is a partial clone"
	TurnedOff    NoHistory = "it was turned off"
)

// toReadHistory is for the reasons whose note has no remedy.
var toReadHistory = map[NoHistory]string{
	TurnedOff:    "To have it read, run the command again without `--no-git`.",
	NoRepository: "To have it read, analyze a clone of the repository of the project: a copy of its files alone has no history.",
	GitFailed:    "To have it read, correct what git says and run the command again.",
}

// lost is what nobody knows of a file, of many, of the code of a place and of the other packages of a module that were not
// read, in words that "unknown" follows.
type lost struct{ inOne, inMany, inPlace, inOthers string }

var (
	ofCouplings = lost{"the couplings in it are", "the couplings in them are", "the couplings of the code there are", "the couplings of its other packages are"}

	ofDeclarations = lost{
		"what it uses and what changed in what it declares are", "what they use and what changed in what they declare are",
		"what the code there uses and what changed in what it declares are", "what its other packages use and what changed in them are",
	}
)

// notReadWhole is the one list of the code of the project that could not be read whole: it cannot be read or does not parse, a go.mod or a
// go.work of its build cannot be read or is refused by Go, its directory has files of two packages, it has errors of types that no code left
// unread may cause, or the checker of Go fails on it. It has what each of these notes, by its name, says that a grade lacks. What such code
// hides may be what a gate is for, so the gates and the grade both ask this list, and neither has one of its own (ADR-005).
func notReadWhole(facts Facts) map[string]string {
	return map[string]string{
		"files-unreadable":             fmt.Sprintf("%d file(s) could not be read or parsed", len(facts.Unreadable)),
		"module-files-not-parsed":      fmt.Sprintf("%d go.mod or go.work file(s) could not be read, or are refused by Go", len(facts.NotParsed)),
		"directories-of-many-packages": fmt.Sprintf("%d directory(ies) have files of more than one package", len(facts.Mixed)),
		"type-errors":                  fmt.Sprintf("%d package(s) have errors of types", len(facts.TypeErrors)),
		"types-not-checked":            fmt.Sprintf("%d package(s) have code whose types could not be checked", len(facts.Unchecked)),
	}
}

// notes are what these facts have to tell, in the order of a report.
func notes(facts Facts, unknown lost) []Note {
	all := notesOf(func(in Naming) [][2]string { return sentencesOf(facts, unknown, in) })
	lacks := notReadWhole(facts)
	for at, each := range all {
		if lack, isThere := lacks[each.Name]; isThere {
			all[at] = each.ending("", noGatePasses)
			all[at].Lacks = lack
		}
	}
	return all
}

const (
	// noGatePasses is what follows for a gate from code that could not be read whole.
	noGatePasses = "; a gate does not pass on code that could not be read whole"
	// mayBeOld is what follows for a comparison when that code is of the revision.
	mayBeOld = "; an issue that is told as new may then be an old one"
)

// AtRevision is the note as it is of the revision that the code of now is compared with, of which no gate asks that it be read whole.
func (n Note) AtRevision() Note { return n.withNoGate(mayBeOld) }

// AtCommit is the note as it is of a commit that is compared with nothing.
func (n Note) AtCommit() Note { return n.withNoGate("") }

// withNoGate has this in the place of what the note says of a gate.
func (n Note) withNoGate(says string) Note {
	if n.Lacks == "" {
		return n
	}
	return n.ending(noGatePasses, says)
}

// ending is the note with other words at the end of its sentence, before the full stop, and that a grade lacks nothing for.
func (n Note) ending(was, is string) Note {
	of := func(sentence string) string {
		if start, isOf := strings.CutSuffix(sentence, was+"."); isOf {
			return start + is + "."
		}
		return sentence
	}
	return Note{Name: n.Name, Text: of(n.Text), Quoted: of(n.Quoted), marked: of(n.marked)}
}

// helpsTests is what each file of a package of test support does.
const helpsTests = "has a declaration that takes a type of a test, as `testing.T` or `testing.TB`"

func sentencesOf(facts Facts, unknown lost, in Naming) [][2]string {
	return [][2]string{
		{"history-not-read", historyNotRead(facts, in)},
		{"shallow-history", shallowHistory(facts.Edges)},
		{"mostly-wide-history", mostlyWideHistory(facts)},
		{"wide-commits", wideCommits(facts)},
		{"exports-not-read", exportsNotRead(facts)},
		{"ties-not-read", tiesNotRead(facts)},
		{"files-not-checked-out", notCheckedOut(facts, unknown, in)},
		{"sparse-checkout-not-asked", notAsked(facts, unknown, in)},
		{"repositories-of-another-owner", ofAnotherOwner(facts, unknown, in)},
		{"repositories-refused", refusedForMore(facts, unknown, in)},
		{"submodules-not-checked-out", in.listed(facts.Submodules,
			"submodule {names} with which the project is built is not checked out, so "+unknown.inPlace+" unknown; have it "+checkOutSubmodules,
			"submodules {names} with which the project is built are not checked out, so "+unknown.inPlace+" unknown; have them "+checkOutSubmodules)},
		{"submodules-unused", in.listed(facts.SubmodulesUnused,
			"submodule {names} is not checked out, and "+notBuiltWith+" a module in it would not be read as one of the project, and "+
				unknown.inPlace+" unknown if any of it is Go with no go.mod of its own; have it "+checkOutSubmodules,
			"submodules {names} are not checked out, and "+notBuiltWith+" a module in them would not be read as one of the project, and "+
				unknown.inPlace+" unknown if any of it is Go with no go.mod of its own; have them "+checkOutSubmodules)},
		{"files-in-submodules", in.listed(facts.InSubmodules,
			"Go file {names} is in the directory of a submodule that is not checked out: it is not of the submodule, and was read as one of the project",
			"Go files {names} are in the directories of submodules that are not checked out: they are not of the submodules, and were read as those of the project")},
		{"packages-not-read", in.listed(facts.PackagesNotRead,
			"package of the project {names} that the code imports was not read, because no Go file of it was found to read, so "+unknown.inPlace+" unknown; "+indexNotRead(facts, "it has")+
				"generate it, or analyze where it is generated or checked out",
			"packages of the project {names} that the code imports were not read, because no Go file of them was found to read, so "+unknown.inPlace+" unknown; "+indexNotRead(facts, "they have")+
				"generate them, or analyze where they are generated or checked out")},
		{"packages-behind-a-go-mod", in.listed(facts.BehindGoMod,
			"package of the project {names} that the code imports was not read, because a go.mod in its directory, or between it and the one of its module, takes it out of that module, so "+unknown.inPlace+" unknown; correct the import or that go.mod",
			"packages of the project {names} that the code imports were not read, because a go.mod in the directory of each, or between it and the one of its module, takes it out of that module, so "+unknown.inPlace+" unknown; correct the imports or those go.mod files")},
		{"directories-not-searched", in.listed(facts.NotSearched,
			"directory {names} with code that the project is built with was not read, because "+notSearched+", so "+unknown.inPlace+" unknown; "+
				"to have it read, put the code in a directory that is searched",
			"directories {names} with code that the project is built with were not read, because "+notSearched+", so "+unknown.inPlace+" unknown; "+
				"to have them read, put the code in directories that are searched")},
		{"modules-not-found", in.listed(facts.ModulesNotFound,
			"directory {names} that a local `replace` or a `use` names for a module of the project has no go.mod, so "+unknown.inPlace+" unknown; "+
				"analyze where the code is there",
			"directories {names} that a local `replace` or a `use` names for modules of the project have no go.mod, so "+unknown.inPlace+" unknown; "+
				"analyze where the code is there")},
		{"packages-published", in.listed(facts.Published,
			"package {names} is not in this checkout, which has another version of its module: the build takes it from the published version that a go.mod requires, "+
				"so it was not read, as any code from outside the project",
			"packages {names} are not in this checkout, which has other versions of their modules: the build takes them from the published versions that a go.mod requires, "+
				"so they were not read, as any code from outside the project")},
		{"modules-unused", in.listed(facts.ModulesUnused,
			"module {names} of another repository, as a submodule is, was not read as one of the project, because "+notBuiltWith+
				" no local `replace` of a go.mod, no `use` of a go.work and no import of a directory in it",
			"modules {names} of other repositories, as a submodule is, were not read as those of the project, because "+notBuiltWith+
				" no local `replace` of a go.mod, no `use` of a go.work and no import of a directory in them")},
		{"files-not-built", in.listed(facts.NotBuilt,
			"file {names} does not build for "+facts.Platform+", so "+unknown.inOne+" unknown",
			"files {names} do not build for "+facts.Platform+", so "+unknown.inMany+" unknown")},
		{"files-behind-tags", behindTags(facts, in, unknown)},
		{"files-excluded", in.listed(facts.Excluded,
			"file {names} was left out by the configuration, so "+unknown.inOne+" unknown",
			"files {names} were left out by the configuration, so "+unknown.inMany+" unknown")},
		{"packages-excluded-not-found", in.listed(facts.ExcludedNotFound,
			"package, module or submodule {names} with which the project is built is left out by the configuration, and no Go file of it was found, "+
				"so there was nothing there to leave out, and "+unknown.inPlace+" unknown",
			"packages, modules or submodules {names} with which the project is built are left out by the configuration, and no Go file of them was found, "+
				"so there was nothing there to leave out, and "+unknown.inPlace+" unknown")},
		{"files-unreadable", in.listed(facts.Unreadable,
			"file {names} could not be read or parsed, so "+unknown.inOne+" unknown",
			"files {names} could not be read or parsed, so "+unknown.inMany+" unknown")},
		{"directories-unreadable", in.listed(facts.Closed,
			"directory or go.mod {names} could not be read, so the packages there, if any, were not analyzed",
			"directories or go.mod files {names} could not be read, so the packages there, if any, were not analyzed")},
		{"directories-of-many-packages", in.listed(facts.Mixed,
			"directory {names} has files of more than one package, which Go does not allow, so it was not read",
			"directories {names} have files of more than one package, which Go does not allow, so they were not read")},
		{"module-files-not-parsed", in.listed(facts.NotParsed,
			"go.mod or go.work file {names} could not be read, or is refused by Go, so of it only the path of its module was taken, if it gives one and no other, and the packages of a module with no such path were not read",
			"go.mod or go.work files {names} could not be read, or are refused by Go, so of them only the paths of their modules were taken, where each gives one and no other, and the packages of a module with no such path were not read")},
		{"module-files-not-used", in.listed(facts.NotParsedUnused,
			"go.mod or go.work file {names} could not be read, or is refused by Go, and Go does not read it to build the project, as it is below a module and nothing outside its directory uses the code there, so of it only the path of its module was taken, if it gives one and no other, and the packages of a module with no such path were not read",
			"go.mod or go.work files {names} could not be read, or are refused by Go, and Go does not read them to build the project, as they are below a module and nothing outside their directories uses the code there, so of them only the paths of their modules were taken, where each gives one and no other, and the packages of a module with no such path were not read")},
		{"modules-for-a-newer-go", in.listed(facts.ForNewerGo,
			"go.mod {names} asks for a newer Go than this command knows, which is "+facts.OwnGo+", so no error of types there was told, nor fails a gate, as that Go may take the code, and what only that Go knows may be missing; use a command that is built with it, as until then code that does not build may pass",
			"go.mod files {names} ask for a newer Go than this command knows, which is "+facts.OwnGo+", so no error of types there was told, nor fails a gate, as that Go may take the code, and what only that Go knows may be missing; use a command that is built with it, as until then code that does not build may pass")},
		{"files-in-no-module", in.listed(facts.OutsideModules,
			"Go file {names} is in no module that a go.mod defines, so it was not read",
			"Go files {names} are in no module that a go.mod defines, so they were not read")},
		{"test-support", in.listed(facts.TestSupport,
			"package {names} is test support, so it was read as test files are, and "+unknown.inOne+" not reported: "+
				"each file of it that is no test "+helpsTests+", and no code of the product that was found imports it",
			"packages {names} are test support, so they were read as test files are, and "+unknown.inMany+" not reported: "+
				"each file of them that is no test "+helpsTests+", and no code of the product that was found imports them")},
		{"test-support-not-known", in.listed(facts.MayBeTestSupport,
			"package {names} counts as code of the product, and may be test support: each file of it that is no test "+helpsTests+
				", and code of the project that was not read may import it or not",
			"packages {names} count as code of the product, and may be test support: each file of them that is no test "+helpsTests+
				", and code of the project that was not read may import them or not")},
		{"test-support-sharing-a-path", in.listed(facts.SharingPath,
			"package {names} counts as code of the product, and may be test support: each file of it that is no test "+helpsTests+
				", and another package of the project has its import path, which none that is set apart may share",
			"packages {names} count as code of the product, and may be test support: each file of them that is no test "+helpsTests+
				", and another package of the project has the import path of each, which none that is set apart may share")},
		{"imports-of-a-shared-path", in.listed(facts.Undecided, "", // never one alone
			"modules {names} share their module path with another one, and nothing in the analyzed directory says of which of them an import of another module is, "+
				"so it has the couplings of each and counts as one, the worst of them, also where one of them lacks the package; "+
				"a `replace` in the go.mod of the module that imports, or a go.work in the analyzed directory, says it")},
		{"modules-outside", in.listed(facts.Outside,
			"directory {names} that a `use` or a `replace` names is outside the analyzed one, so no code there was read, and what it uses of the packages here is unknown: "+
				"none of these is taken for test support; analyze a directory that has all of them",
			"directories {names} that a `use` or a `replace` names are outside the analyzed one, so no code there was read, and what it uses of the packages here is unknown: "+
				"none of these is taken for test support; analyze a directory that has all of them")},
		{"module-partly-read", about(in.nameOf(facts.PartialModule),
			"Only a part of the module ", " was read, as its go.mod is above the analyzed directory, and "+unknown.inOthers+
				" unknown; analyze the directory of that go.mod to read all of it.")},
		{"type-errors", in.listed(facts.TypeErrors,
			"package {names} has errors of types, so some of its references may be missing",
			"packages {names} have errors of types, so some of their references may be missing")},
		{"names-of-tests", in.listed(facts.NeedTests,
			"package {names} uses a name that only its own test files declare, so `go test` and `go vet` take it and `go build` refuses it, and what is used through that name is unknown",
			"packages {names} use names that only their own test files declare, so `go test` and `go vet` take them and `go build` refuses them, and what is used through those names is unknown")},
		{"programs-in-one-directory", in.listed(facts.ManyPrograms,
			"directory {names} has several programs, each with its `main` in a file of its own, so Go runs them by their files and `go build` refuses the directory as one package; here they count as one, where a name that several declare is what the first of these files says",
			"directories {names} have several programs each, every one with its `main` in a file of its own, so Go runs them by their files and `go build` refuses each directory as one package; here those of a directory count as one, where a name that several declare is what the first of these files says")},
		{"types-not-checked", in.listed(facts.Unchecked,
			"package {names} has code whose types could not be checked, as the checker of Go itself fails on it, so some of its references, and of those to it, may be missing; go build may fail on it too",
			"packages {names} have code whose types could not be checked, as the checker of Go itself fails on it, so some of their references, and of those to them, may be missing; go build may fail on it too")},
		{"import-cycles", in.listed(facts.ImportCycles,
			"cycle of imports {names} was found, which Go does not compile, so references between and through its packages may be missing",
			"cycles of imports {names} were found, which Go does not compile, so references between and through their packages may be missing")},
		{"package-names-untied", untied(facts, in)},
		{"names-alone-untied", untiedAlone(facts, in)},
		{"names-not-found", notFound(facts, in)},
		{"patterns-unmatched", in.listed(facts.Unmatched,
			"pattern of the configuration {names} selected nothing, so what it declares is not in effect; correct it or remove it",
			"patterns of the configuration {names} selected nothing, so what they declare is not in effect; correct them or remove them")},
		{"configuration-outside", about(in.nameOf(in.placeOf(facts.ConfigurationOutside)),
			"The configuration file ", " is outside the analyzed directory, so its patterns start at the directory of that "+
				"file and those for what was not analyzed are not checked.")},
		{"rules-unmatched", in.listed(facts.RulesUnmatched,
			"pattern of the declared rules, decisions and components {names} selected no package, so what it declares is told for none there; correct it or remove it",
			"patterns of the declared rules, decisions and components {names} selected no package, so what they declare is told for none there; correct them or remove them")},
		{"rules-removed", in.listed(facts.RulesRemoved,
			"pattern of the declared rules, decisions and components {names} selects no package any more, as the change removed what it selected, so what it declares is told for that this once; correct it or remove it",
			"patterns of the declared rules, decisions and components {names} select no package any more, as the change removed what they selected, so what they declare is told for that this once; correct them or remove them")},
		{"context-outside", about(in.nameOf(in.placeOf(facts.ContextOutside)),
			"The context file ", " is outside the analyzed directory, so its patterns start at the directory of that file, "+
				"and of its rules, decisions and components the packages that were not analyzed are not told.")},
		{"volatility-unknown", unknownVolatility(facts.UnknownVolatility, in)},
		{"commits-from-elsewhere", arrivals(facts.Arrivals, in)},
		{"files-from-elsewhere", arrivalsNotCounted(facts.ArrivalsNotCounted, in)},
		{"files-from-elsewhere-not-read", about(string(facts.ArrivalsLack), "Whether files came from another directory by a move that is not committed is not known, because ", ".")},
		{"files-from-elsewhere-not-compared", about(string(facts.ArrivalsDoubted), "Whether files that came to a package are those that another directory lost, with another text, is not known, because ", ".")},
		{"outside-packages-not-read", outsideNotRead(facts.OutsideNotRead)},
	}
}

// OnlyDeclared is what follows for a reader from a history that gives no evidence.
const OnlyDeclared = "the volatility is known only where the project declared it, and elsewhere a finding keeps its base severity"

func historyNotRead(facts Facts, in Naming) string {
	if facts.NoHistory == "" {
		return ""
	}
	reason, remedy := string(facts.NoHistory), ""
	words := in.words(legible.Words(onOneLine(facts.GitWords)))
	if words != "" && !in.isQuoted {
		reason += " (" + words + ")"
	}
	switch facts.NoHistory {
	case NoGit:
		remedy = "; install git to have it read"
	case OldGit:
		reason, remedy = facts.GitWords, "; install a newer git to have it read"
	case UnreadIndex:
		remedy = "; " + facts.IndexRemedy
		if !in.isQuoted {
			reason = words
		}
	case PartialClone:
		reason, remedy = thatLacks(facts.LackingHistory), "; "+fetchMissing
	}
	return "The history was not read because " + reason + ", so churn and co-change are unknown: " + OnlyDeclared + remedy + "."
}

func shallowHistory(edges int) string {
	if edges == 0 {
		return ""
	}
	return counted(edges,
		"commit of the window is at the edge of a shallow clone, so what it changed is not known and commits before it",
		"commits of the window are at the edge of a shallow clone, so what they changed is not known and commits before them",
	) + " may be missing: the commits of a package are a lower bound, " + AtWorstCase + "; the whole history can only make such a " +
		"volatility known, and those findings the same or milder; " + fetchAll + "."
}

// AtWorstCase is what follows for a reader from a history that lacks commits.
const AtWorstCase = "a volatility that the missing ones would decide is told as not known, and the findings that it weighs are at their worst case"

// fetchAll is what gives a shallow clone the rest of the history.
const fetchAll = "fetch the whole history with `git fetch --unshallow`, or with `fetch-depth: 0` in the checkout of a GitHub workflow"

// fetchMissing is what gives a partial clone what it lacks. A checkout of a workflow makes one when it is given either.
const fetchMissing = "fetch what is missing with `git fetch --refetch --no-filter`, " +
	"or with `git -c fetch.negotiationAlgorithm=noop fetch --no-filter --depth=2147483647` where git is older than 2.36, " +
	"or leave out `filter` and `sparse-checkout` in the checkout of a GitHub workflow"

// thatLacks says that the clone is a partial one, without this.
func thatLacks(what string) string { return string(PartialClone) + " that lacks " + what }

func mostlyWideHistory(facts Facts) string {
	if !facts.MostlyWide {
		return ""
	}
	return shareOfWideCommits(facts) + ", which is more than half, so neither the volatility nor the ties between packages " +
		"were read from the history: " + OnlyDeclared + "."
}

// wideCommits is for a history that is still evidence: the note of one that is not has the same numbers. What these commits
// changed tells whether they count, and where it could not be read they do.
func wideCommits(facts Facts) string {
	if facts.WideCommits == 0 || facts.MostlyWide {
		return ""
	}
	they, count := "they", "count"
	if facts.WideCommits == 1 {
		they, count = "it", "counts"
	}
	text := fmt.Sprintf("%d of %s that changed Go code, tests aside, did so in more than %d packages, so %s %s neither for how often a "+
		"package changes nor for what changes together. %s still %s", facts.WideCommits,
		counted(facts.WideCommits+facts.CountedCommits, "commit", "commits"), facts.MaxPackages, they, count,
		strings.ToUpper(they[:1])+they[1:], count)
	if facts.ExportsNotRead {
		return text + " in a package that many others use or whose variables another one writes, as what " + they +
			" changed of it could not be read."
	}
	return text + " for one thing: a change of what many packages use, or of a variable that another one writes."
}

func shareOfWideCommits(facts Facts) string {
	return strconv.Itoa(facts.WideCommits) + " of " + counted(facts.WideCommits+facts.CountedCommits, "commit", "commits") +
		" of the window that changed Go files, tests aside, did so in more than " + strconv.Itoa(facts.MaxPackages) + " packages"
}

func exportsNotRead(facts Facts) string {
	if !facts.ExportsNotRead {
		return ""
	}
	reason, remedy := "The earlier versions of the files could not be read from the repository", ""
	if facts.LackingVersions != "" {
		reason, remedy = "The repository is a partial clone that lacks "+facts.LackingVersions, "; "+fetchMissing
	}
	return reason + ", so what the commits changed of the declarations that other packages use is not known, and every commit " +
		"of a package that many others depend on, or whose variables others write, counts, the wide ones too" + remedy + "."
}

func tiesNotRead(facts Facts) string {
	if facts.TiesNotRead == 0 {
		return ""
	}
	return "The repository lacks earlier versions of files, so of " + counted(facts.TiesNotRead, "pair", "pairs") + " of files that changed " +
		"together it is not known whether one of their packages imported the other at some of the commits, which count; " + fetchMissing + "."
}

// notBuiltWith is what is said of the code of another repository for which there is no sign that the project needs it here.
const notBuiltWith = "nothing that was read (a go.work above the repository is not) says that the project is built with what is there:"

// indexNotRead is what is said before the remedy of packages that were not found: they may be there for git.
func indexNotRead(facts Facts, theyHave string) string {
	why := "git could not be asked"
	switch {
	case facts.IndexNotRead:
		why = "an index of git could not be read"
	case !slices.ContainsFunc(facts.Refused, func(each RefusedRepository) bool { return each.IsSparse }):
		return ""
	}
	return "which files a sparse checkout leaves out could not be told, as " + why + ": if " + theyHave + " none of them, "
}

// notSearched is why a directory was not read that is there.
const notSearched = "the search does not go through a symbolic link nor into `vendor`, `testdata` or a name that starts with \".\" or \"_\""

// checkOutSubmodules is what gives a checkout its submodules.
const checkOutSubmodules = "with `git submodule update --init --recursive`, or with `submodules: recursive` in the checkout of a GitHub workflow"

func notCheckedOut(facts Facts, unknown lost, in Naming) string {
	files, are := facts.NotCheckedOut, " are"
	if len(files) == 1 {
		are = " is"
	}
	where := ", or leave out `sparse-checkout` in the checkout of a GitHub workflow"
	switch below := facts.SparseBelow; len(below) {
	case 0:
	case 1:
		where = " in " + in.Name(below[0]) + ", which is a repository of its own"
	default:
		where = " in each repository that is sparse (" + in.enumerated(below) + ")"
	}
	follows := are + " not in this checkout, which is sparse, so " + unknown.inPlace + " unknown; have the whole of it with " +
		"`git sparse-checkout disable`" + where
	return about(in.listed(directoriesOf(files), "directory {names}"+follows, "directories {names}"+follows),
		counted(len(files), "Go file", "Go files")+" in ", "")
}

// directoriesOf are those of the files, sorted, each once.
func directoriesOf(files []string) []string {
	directories := make([]string, len(files))
	for i, each := range files {
		directories[i] = path.Dir(each)
	}
	slices.Sort(directories)
	return slices.Compact(directories)
}

func untied(facts Facts, in Naming) string {
	missing := missingThrough(facts.UntiedNames, "")
	return about(in.listed(facts.Untied,
		"file {names} could not be tied to one of its imports"+missing,
		"files {names} could not be tied to one of their imports"+missing),
		counted(facts.UntiedNames, "name of a package", "names of packages")+" in ", "")
}

func untiedAlone(facts Facts, in Naming) string {
	missing := missingThrough(facts.UntiedAloneNames, "")
	return about(in.listed(facts.UntiedAlone,
		"file {names} could not be tied to its package nor to an import with a dot"+missing,
		"files {names} could not be tied to their package nor to an import with a dot"+missing),
		counted(facts.UntiedAloneNames, "name that stands alone", "names that stand alone")+" in ", "")
}

func notFound(facts Facts, in Naming) string {
	of := " could not be found in what was read of the package of the project that may declare it"
	if facts.MissingNames > 1 {
		of = " could not be found in what was read of the packages of the project that may declare them"
	}
	missing := of + missingThrough(facts.MissingNames, ", but for the writes of a variable")
	return about(in.listed(facts.Missing, "file {names}"+missing, "files {names}"+missing),
		counted(facts.MissingNames, "name", "names")+" in ", "")
}

// missingThrough says what follows for a reader from this number of names that are tied to nothing, and what is still told. The
// references that are not missing are the exception.
func missingThrough(names int, exception string) string {
	through := "them"
	if names == 1 {
		through = "it"
	}
	return ", so the references through " + through + " are missing" + exception + "; an import left with none is told as one Contract " +
		"reference with no name, which says only that the package is used"
}

// unknownVolatility says also what it leaves as it is: a coupling that is weak or near scores the same whatever changes.
func unknownVolatility(packages []string, in Naming) string {
	const follows = " is not known, so the findings that it weighs are at their worst case, and, of the couplings that it weighs, only " +
		"a strong one to a distant package scores as if it were High; "
	return about(in.listed(packages,
		"package {names}"+follows+"declare its subdomain in the configuration to have it known",
		"packages {names}"+follows+"declare their subdomains in the configuration to have it known"), "The volatility of ", "")
}

func outsideNotRead(happened bool) string {
	if !happened {
		return ""
	}
	return "The packages outside the project were not read, so references that pass through their types may be missing."
}

// nameOf is Name for one that may not be there, and is empty then.
func (n Naming) nameOf(name string) string {
	if name == "" {
		return ""
	}
	return n.Name(name)
}

// placeOf is a file that is not of the project, by its path from the analyzed directory: where the machine has it is nothing
// that the quoted form tells.
func (n Naming) placeOf(file string) string {
	if n.isQuoted && file != "" {
		return path.Base(file)
	}
	return file
}

// behindTags tells the files that build for the platform with a tag apart from those for another one: the analysis sets no tag.
func behindTags(facts Facts, in Naming, unknown lost) string {
	if len(facts.BehindTags) == 0 {
		return ""
	}
	tags := "tag "
	if len(facts.Tags) > 1 {
		tags = "tags "
	}
	tags += in.enumerated(facts.Tags) + ", which the analysis does not set, so "
	return in.listed(facts.BehindTags, "file {names} was left out for the "+tags+unknown.inOne+" unknown",
		"files {names} were left out for the "+tags+unknown.inMany+" unknown")
}

// about is a sentence with this text between its two parts, or nothing when there is no text.
func about(text, before, after string) string {
	if text == "" {
		return ""
	}
	return before + text + after
}

// listed is a sentence that starts with the number of these names and has the first of them in place of "{names}", or
// nothing when there is none. They are in brackets, so that the full stop never touches one: the root of a project is ".".
func (n Naming) listed(names []string, one, many string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.Replace(counted(len(names), one, many), "{names}", "("+n.enumerated(names)+")", 1) + "."
}

// maxNames is how many names a note writes.
const maxNames = 5

func (n Naming) enumerated(names []string) string {
	names = n.All(slices.Sorted(slices.Values(names)))
	first, last := names[:len(names)-1], names[len(names)-1]
	if len(names) > maxNames {
		first, last = names[:maxNames], strconv.Itoa(len(names)-maxNames)+" more"
	}
	if len(first) == 0 {
		return last
	}
	return strings.Join(first, ", ") + " and " + last
}

// counted is a number and what it counts, in the form that goes with it.
func counted(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return strconv.Itoa(count) + " " + many
}

// onOneLine makes the words of git fit in a sentence. They end with a colon when git said nothing but its status.
func onOneLine(words string) string {
	return strings.TrimSuffix(strings.Join(strings.Fields(words), " "), ":")
}
