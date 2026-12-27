// Package manifest says what an analysis did not look at, so that a report with no issues is never read as a project
// with no problems.
package manifest

import (
	"slices"
)

// Manifest is what one analysis did not look at.
type Manifest struct {
	// BlindSpots are those that no run can avoid, the same on every run.
	BlindSpots []BlindSpot
	// Notes are what this run lost, always in the same order.
	Notes []Note
	// Names are all of those of a note that writes only the first, by the name of the note.
	Names map[string][]string
	// ToReadHistory is what to do to have the history read, empty when it was read and when the note that says why it was not
	// says this too.
	ToReadHistory string
}

// Facts are what happened in one analysis that a report has to tell. A field with its zero value tells that nothing did.
type Facts struct {
	// Platform is the one whose files were read, as "linux/amd64 with cgo". It is never empty.
	Platform string

	// NoHistory is why the history was not read, empty when it was.
	NoHistory NoHistory
	// GitWords are those with which git failed, when that is why: the text of the error, without "git failed" before it.
	// When it is that git is too old, they say which one there is and which is needed, and when it is the index, what it is.
	GitWords string
	// IndexRemedy is what a person can do where the index is why.
	IndexRemedy string
	// Edges is the number of commits of the window at the edge of a shallow clone.
	Edges int
	// WideCommits is the number of commits of the window left out because they changed more than MaxPackages packages.
	WideCommits int
	// CountedCommits is the number of those that changed a Go file that is not a test and were not left out.
	CountedCommits int
	// MostlyWide says that so many of the commits are wide that the history was not used as evidence.
	MostlyWide bool
	// ExportsNotRead says that the earlier versions of the files could not be read, which tell what the commits changed of
	// the declarations that other packages use.
	ExportsNotRead bool
	// LackingHistory and LackingVersions are what a partial clone does not have, with how much of it, of the history and of
	// the earlier versions of the files: "files (2 of 3)". They are empty when that is not why.
	LackingHistory, LackingVersions string
	// TiesNotRead is the number of pairs of files with commits of which nobody could read whether one of their packages imported
	// the other.
	TiesNotRead int
	// MaxPackages is how many packages a commit that counts changes at most.
	MaxPackages int

	// PartialModule is the path of the module of which only a part was read, as its go.mod is above the analyzed directory.
	PartialModule string
	// ConfigurationOutside is the configuration file, when it is not in the analyzed directory.
	ConfigurationOutside string
	// ContextOutside is the file with the rules that packages share, when it was asked for and is not in the analyzed directory.
	ContextOutside string
	// OutsideNotRead says that the packages outside the project were not read.
	OutsideNotRead bool

	// The names below are written in the notes as they are given here, sorted: a file and a directory by its path from the
	// analyzed directory, with "/".

	// NotBuilt are the files that do not build for the platform.
	NotBuilt []string
	// BehindTags are the files that build for it only with a tag, and Tags are those tags, each once.
	BehindTags, Tags []string
	// NotCheckedOut are the Go files that the repository has and a sparse checkout does not.
	NotCheckedOut []string
	// SparseBelow are the directories of the repositories that leave them out, when one of these is not the one of the analyzed
	// directory, which is then "." among them.
	SparseBelow []string
	// Submodules are those that are not checked out and with which the project is built.
	Submodules []string
	// SubmodulesUnused are the others that are not checked out, of which nobody knows here what is in them.
	SubmodulesUnused []string
	// InSubmodules are the Go files that were read in the directories of these, and are not of them.
	InSubmodules []string
	// PackagesNotRead are the packages of the project that what was read imports, of which no file was found and which nothing
	// else here tells.
	PackagesNotRead []string
	// IndexNotRead says that nothing tells what a sparse checkout leaves out, as git could not read the index of a repository.
	IndexNotRead bool
	// Refused are the repositories with code that was read and of which git tells nothing.
	Refused []RefusedRepository
	// BehindGoMod are such packages that are there, and that a go.mod of their own, or above them in their module, takes out of it.
	BehindGoMod []string
	// NotSearched are the directories of such packages and of modules with which the project is built that the search for the files
	// does not go into, and ModulesNotFound those that a go.mod or a go.work names for a module and that have no go.mod.
	NotSearched, ModulesNotFound []string
	// Published are the import paths of the packages that a module of the project does not have in this checkout, and that are taken
	// from the version of it that a go.mod requires.
	Published []string
	// ModulesUnused are the directories of the modules of other repositories with which the project is not built.
	ModulesUnused []string
	// Excluded are the files that the configuration leaves out.
	Excluded []string
	// ExcludedNotFound are the packages, the modules and the submodules with which the project is built, that the configuration
	// leaves out and of which no Go file was found.
	ExcludedNotFound []string
	// Unreadable are the files that could not be read or did not parse.
	Unreadable []string
	// Closed are the directories, and the go.mod files, that could not be read.
	Closed []string
	// Mixed are the directories whose files declare more than one package name.
	Mixed []string
	// NotParsed are the go.mod and go.work files that Go refuses, as they do not parse or cannot be read.
	NotParsed []string
	// NotParsedUnused are those of them that Go does not read when it builds the project: they are below a module, and nothing leads there.
	NotParsedUnused []string
	// ForNewerGo are the go.mod files that ask for a version of Go that is newer than OwnGo, the one that this program knows, as "Go 1.27".
	ForNewerGo []string
	OwnGo      string
	// OutsideModules are the Go files in no module.
	OutsideModules []string
	// TestSupport are the packages that were read as test files are.
	TestSupport []string
	// MayBeTestSupport are those that would be, if nothing that may import them were unknown, and that count as any other.
	MayBeTestSupport []string
	// SharingPath are those that would be, if no other package of the project had their import path, and that count as any other.
	SharingPath []string
	// Undecided are the modules that share their path with another one and that an import of a third module may be of, with nothing that
	// tells which.
	Undecided []string
	// Outside are the directories outside the analyzed one that a go.work or a go.mod of it names, whose code may use the project.
	Outside []string
	// TypeErrors are the packages with errors of types.
	TypeErrors []string
	// NeedTests are the packages whose code uses what only their own test files declare.
	NeedTests []string
	// ManyPrograms are the packages of which more than one file is a program of its own.
	ManyPrograms []string
	// Unchecked are the packages with declarations whose types Go could not check, as its own check fails on them.
	Unchecked []string
	// ImportCycles are the cycles of imports, each as "a -> b -> a".
	ImportCycles []string
	// Untied are the files with names of packages that could not be tied to one of their imports, and UntiedNames is the
	// number of these names.
	Untied      []string
	UntiedNames int
	// UntiedAlone are the files with exported names that stand alone and that could not be tied to their package nor to one of
	// their imports with a dot, and UntiedAloneNames is the number of these names.
	UntiedAlone      []string
	UntiedAloneNames int
	// Missing are the files with names that were not found in what was read of the packages of the project that may declare
	// them, those of the fields and of the methods of their types too, and MissingNames is the number of these names.
	Missing      []string
	MissingNames int
	// Unmatched are the patterns of the configuration that selected nothing, each with its key, as "subdomains.core: a/**".
	Unmatched []string
	// RulesUnmatched are the patterns of the rules that packages share and of the decisions that selected none, each with the id of its rule
	// or decision, as "cents: a/**".
	RulesUnmatched []string
	// RulesRemoved are those that selected a package at the revision, and select none now, in a review alone.
	RulesRemoved []string
	// UnknownVolatility are the packages whose volatility is not known.
	UnknownVolatility []string
	// Arrivals are the packages, by their names, whose volatility would be another without what their files did where they came from, and
	// ArrivalsNotCounted those whose volatility does not count that and would be another with it. One package may be in both.
	Arrivals, ArrivalsNotCounted []Arrival
	// ArrivalsLack is why what is not committed was not looked at for these, empty when it was.
	ArrivalsLack NoHistory
	// ArrivalsDoubted is why some files that may have come from elsewhere with changes were not compared with what they were, empty when none is so.
	ArrivalsDoubted NoHistory
}

// New writes the manifest of the analysis with these facts.
func New(facts Facts) Manifest {
	return Manifest{BlindSpots: blindSpots(facts.Platform), Notes: notes(facts, ofCouplings), Names: namesOf(facts), ToReadHistory: toReadHistory[facts.NoHistory]}
}

// OfChange is New for an output that compares what the files declare with what they declared, and tells no coupling.
func OfChange(facts Facts) Manifest {
	return Manifest{BlindSpots: blindSpots(facts.Platform), Notes: notes(facts, ofDeclarations), Names: namesOf(facts)}
}

// NotReadWhole are the notes about code of the project that could not be read whole.
func (m Manifest) NotReadWhole() []Note {
	return slices.DeleteFunc(slices.Clone(m.Notes), func(each Note) bool { return each.Lacks == "" })
}

// OfReading leaves out the notes about the history and the volatility, for an output with no finding and no score, which are
// all that rests on them.
func (m Manifest) OfReading() Manifest {
	m.Notes = slices.DeleteFunc(slices.Clone(m.Notes), Note.OnlyForFindings)
	return m
}
