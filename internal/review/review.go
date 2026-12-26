// Package review tells what a change does to a project, by the declarations of its packages: which were added, removed or
// changed, and whether other packages can see it.
package review

import (
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// Review is what the working tree has otherwise than a revision, in one directory. What was found in the code is apart from
// what is not known. Files are named by their paths from that directory, with "/", and every list has one order.
type Review struct {
	// Name is the one of the project. It is never empty.
	Name string
	// Revision is as the person named it, and Commit is the whole name of its commit.
	Revision, Commit string
	// Parted is where the revision and what is checked out parted, nil when the revision is an ancestor.
	Parted *Parted
	// IssuesOfRevision says that the issues of now are those of the revision, as nothing that the analysis reads changed since. One
	// analysis then told both.
	IssuesOfRevision bool
	// Changed are the directories where a Go file changed that is no test, compared or not, in order.
	Changed []string
	// Packages are those with a file that was compared, by directory, also the ones where nothing was found.
	Packages []Package
	// IsFollowed says that something that was there changed in a package that others can import, and that it was followed to the names that reach it.
	IsFollowed bool
	// Tests are the candidates to be run for the change. None was run.
	Tests TestCandidates
	// Shared is nil when no file declares a rule.
	Shared *Shared
	// Decided is nil when no file has a decision, and has no answer before Decide.
	Decided *Decided
	// OwnersFiles are those of config.CodeOwnersFiles among what changed, in no order.
	OwnersFiles []OwnersFile
	// ContextHasChanged says that the file of the declared rules, decisions and components is among what changed too.
	ContextHasChanged bool
	Unknown           Unknown
}

// Parted is the last commit that the revision and what is checked out both have.
type Parted struct {
	// At is its whole name, empty when none is known.
	At string
	// IsCut says that none is known in a shallow clone, which may not have it.
	IsCut bool
}

// Unknown is what the review does not know of the change.
type Unknown struct {
	// NotCompared are the changed files that were not looked into, in the order of the reasons, and those that may have changed.
	NotCompared []NotCompared
	// Broken are the changed files that could not be read or do not parse.
	Broken []Broken
	// Unversioned are the Go files that an analysis reads and of which nothing tells an earlier version, by the reasons Ignored,
	// Links and Submodules. Whether they changed is not known.
	Unversioned []NotCompared
	// Structs are those that changed only for a literal with no keys, when none was found: "Type" by the directory of its package.
	Structs []Named
	// Rearranged are the structs with the same fields in another order, or with one more, that a struct with no name of another
	// package could be assigned to.
	Rearranged []Named
	// Tagged are the fields of which the tag is another, each as "Type.Field".
	Tagged []Named
	// Promoted are the new members, each as "Type.Member", of a type that is embedded in another or that embeds one: the same
	// name may come from two places.
	Promoted []Named
	// Elsewhere is how many files changed in the repository out of the directory.
	Elsewhere int
	// OtherPlatform is how many files for another platform the project has, whose uses are in no list.
	OtherPlatform int
	// BehindTags is how many files that are built only with a tag it has, whose uses are in no list either.
	BehindTags int
	// Manifest is what was not read of the whole project.
	Manifest manifest.Manifest
	// AtRevision has the notes about the revision that the manifest does not have. It is empty when no use was looked for there.
	AtRevision []manifest.Note
}

// NotCompared are the changed files that were not compared for one reason.
type NotCompared struct {
	Reason Reason
	Files  []string
}

// Named is a type of a package, or a member of one, by the directory of the package.
type Named struct{ Directory, Name string }

// Reason is why a changed file is not compared. Its text is short, in kebab-case, and never changes.
type Reason string

// The reasons.
const (
	Tests         Reason = "test"
	TestSupport   Reason = "test-support"
	Generated     Reason = "generated"
	NotGo         Reason = "not-go"
	Ignored       Reason = "ignored"
	NotBuilt      Reason = "other-platform"
	BehindTag     Reason = "build-tag"
	Excluded      Reason = "excluded"
	NotCheckedOut Reason = "not-checked-out"
	NeverRead     Reason = "directory-left-out"
	Links         Reason = "link"
	Submodules    Reason = "submodule"
	Filtered      Reason = "filtered"
	InNoModule    Reason = "no-module"
	InClosedPlace Reason = "directory-unreadable"
	InMixedPlace  Reason = "many-packages"
)

// Reasons are those of the changed files, in the order of a report. No file that git ignores is known to have changed. A
// Filtered one may be as it was: only a filter of git, which is not started, would tell.
var Reasons = []Reason{
	Tests, TestSupport, Generated, NotGo, NotBuilt, BehindTag, Excluded, NotCheckedOut, NeverRead, Links, Submodules, Filtered, InNoModule, InMixedPlace, InClosedPlace,
}

// Broken is a changed file that could not be read or does not parse, on one side at least. It is compared on none, as what
// it declares would read as if it were all new or all gone.
type Broken struct {
	File string
	// AtRevision says that it is the one of the revision, and not the one of the working tree.
	AtRevision bool
	// Line and Error are those of the first error, and Line is 0 for a file that could not be read.
	Line  int
	Error string
}

// Package is a package with files that were compared.
type Package struct {
	// Directory is its path from the analyzed one, with "/", or "." for that one.
	Directory string
	// ImportPath and Name are those of now or, when it is gone, those that it had.
	ImportPath, Name string
	// Was is the name that it had, when it has another.
	Was string
	// Is is Added or Removed for a whole package, and empty for one that is on both sides or when a file that could not be read may
	// have it.
	Is Change
	// Command says that no package can import it, so that nothing that it declares is seen.
	Command bool
	// Files are those that were compared.
	Files []string
	// Declarations are the ones that are not as they were, by change and name. The members of a type that is all new or all gone
	// are not in it.
	Declarations []Declaration
	// Dependents are the packages of the project that depend on it directly, and Further those that do through others: at the
	// revision, for a package that is gone. They are looked for when a declaration was removed or changed.
	Dependents, Further []Neighbour
	// Audience is who may use it besides those that were read.
	Audience Audience
}

// IsTouched says whether something that the package had is not as it was.
func (p Package) IsTouched() bool {
	return slices.ContainsFunc(p.Declarations, func(each Declaration) bool { return each.Change != Added })
}

// Neighbour is another package of the project, with its directory as Package has it.
type Neighbour struct{ ImportPath, Directory string }

// Audience is who may use a package of which no user was found. Its text is short, in kebab-case, and never changes.
type Audience string

// The audiences.
const (
	// Nobody is for a command, which no package imports.
	Nobody Audience = "nobody"
	// WithinInternal is for a package below a directory internal, when all that the language lets import it was looked into.
	WithinInternal Audience = "within-internal"
	// RestOfModule is for such a package when only a part of its module was looked into.
	RestOfModule Audience = "rest-of-module"
	// Anyone is for any other package: who uses it outside the project is not known.
	Anyone Audience = "anyone"
)

// Change is what was done to a declaration or to a package.
type Change string

// The changes.
const (
	Added   Change = "added"
	Removed Change = "removed"
	// Visible is a change of what another package sees.
	Visible Change = "changed-for-others"
	// Unsure is a change of which it is not known whether another package sees it: of a variable that is written with no type, when
	// what its value gives is not known on both sides, and of a constant or an array when what its value or its length comes from is not
	// as it was and that value is not known.
	Unsure Change = "changed-maybe-for-others"
	// Inside is a change that no other package sees.
	Inside Change = "changed-inside"
)

// Changes are all of them, in the order of a report.
var Changes = []Change{Added, Removed, Visible, Unsure, Inside}

// Declaration is one that is not as it was.
type Declaration struct {
	// Name is the one that a trace gives it.
	Name   string
	Kind   coupling.DeclarationKind
	Change Change
	// Visible says whether another package can name it, now or at the revision.
	Visible bool
	// File and Line are where it is or, when it was removed, where it was.
	File string
	Line int
	// Unkeyed says that a literal of the struct with no keys, which another package could write, no longer has its values in
	// the fields that they were in: the number, the order or the types of the fields are not as they were.
	Unkeyed bool
	// NoStruct says, of such a one, that the type is no longer written as a struct, so what a literal gives is not known.
	NoStruct bool
	// Otherwise is the change that it has without those literals, empty when it has none.
	Otherwise Change
	// Unembedded says that the type that it is a field of had what it has, as it was embedded, and no longer does.
	Unembedded bool
	// Uses is nil for one that was added and for one that no other package can name.
	Uses *Uses
	// ReachedBy are the names of the same package that others can name, that are declared as they were, and that use this one, by
	// themselves or through others of the package: they may behave otherwise. One that was added or removed has some only where it is in
	// the place of another, as a method over one that is promoted, so that who names it with the same text gets another thing.
	ReachedBy []string
}

// Uses are where other packages of the project use a declaration that was removed or changed, by its name or by that of a
// part of it. They come by package, and the references of each by file and line. When the change is of the literals with no
// keys, the packages that have one, and the values in it, come before the others.
type Uses struct {
	// Found are those of now or, for a declaration that was removed, those of the revision.
	Found []User
	// Left are those of now of a declaration that was removed, and those of what a type no longer has: by the name of the type, and
	// told of the type or of the field that it had them from.
	Left []User
	// LiteralsUnder is the struct of a field that was removed, when it changed for its literals with no keys: they do not write
	// the name of the field, so they are told under the struct and not in Left. It is empty for any other.
	LiteralsUnder string
	// OfParts is how many are of a part that was removed or changed too, and are told only there.
	OfParts int
}

// User is a package that uses a declaration, with its references to it.
type User struct {
	Neighbour
	References []Reference
}

// Reference is one place where a package uses a declaration.
type Reference struct {
	coupling.Reference
	// Unkeyed says that it is a value in a struct literal with no keys, which its place ties to the field.
	Unkeyed bool
}

// Focus is what others rely on of a package that somebody is about to change. Nothing of it changed yet.
type Focus struct {
	// Name is the one of the project.
	Name string
	// Package has as its declarations all that another package can name, those with the most users first and with no Change,
	// and has no list of files.
	Package Package
	// Tests are the candidates to be run for a change of the package, of which it is told as the one that changed.
	Tests TestCandidates
	// Shared is as the one of a review.
	Shared *Shared
	// Recorded is nil when no file has a decision.
	Recorded *Recorded
	// OtherPlatform and BehindTags are how many files the project has for another platform and behind a build tag, whose uses are in no list.
	OtherPlatform, BehindTags int
	// Manifest is what was not read of the whole project.
	Manifest manifest.Manifest
}
