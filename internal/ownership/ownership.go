// Package ownership tells whether a change crosses to code that others own: who owns the file that declares each changed name, and the files
// that use it. All of it is what a person declared, and nothing that is judged rests on it.
package ownership

import (
	"cmp"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// Sources are what declares the owners of a project. Its files and directories are named from the analyzed one, with "/".
type Sources struct {
	// CodeOwners is nil when the project is in no repository, and Err is why the file that it found could not be read.
	CodeOwners *config.CodeOwners
	Err        error
	// LeftOut is the file that GitHub would take and that the checkout, which is sparse, does not have. It is empty when there is none.
	LeftOut string
	// Context may be nil, and its components go over CodeOwners. ContextFile is how its file is told.
	Context     *config.Context
	ContextFile string
	// DirectoryOf is where the machine has a directory, and PlaceOf is a file by its path from the root of the repository, false for one that is
	// out of it or in another one inside it.
	DirectoryOf func(directory string) string
	PlaceOf     func(file string) (string, bool)
}

// Told is who owns the two sides of each use of a name that changed.
type Told struct {
	// File is the one of the repository, by its path from the root, and ContextFile the one with the components, empty when it has none.
	File, ContextFile string
	// Lack is why no file of the repository tells the owners, empty when one does, and Err the error of the one that was not read.
	Lack Lack
	Err  error
	// NotRead are the lines of File that were not read.
	NotRead []config.NotReadLine
	// HasChanged says that the change has File too, and Removed is another one of the owners that it removed.
	HasChanged bool
	// ContextHasChanged is the same of ContextFile.
	ContextHasChanged bool
	Removed           string
	// Names are those that changed and that others use, in the order of the review.
	Names []Name
	// ToTell are the others that own files with a use and that own no changed file, those with the most packages first.
	ToTell []review.Owned
	// Unknown are the files of either side of which the owners are not known, in order.
	Unknown []string

	from *owned
}

// Lack is why no file of a repository tells the owners. Its text is short, in kebab-case, and never changes.
type Lack string

// The lacks.
const (
	NoFile        Lack = "no-file"
	NotRead       Lack = "not-read"
	NotCheckedOut Lack = "not-checked-out"
	NoRepository  Lack = "no-repository"
)

// Name is a declaration with the owners of the file that has it, and with those of its uses.
type Name struct {
	Name, File string
	Owners     []string
	IsKnown    bool
	// Uses are by answer and then by owners. A package with files of more than one owner is in more than one.
	Uses []Use
}

// Use is the packages with files of the same owners that use a name.
type Use struct {
	Answer Answer
	Owners []string
	// Packages are in order, and Files those with the uses.
	Packages []review.Neighbour
	Files    []string
}

// Answer says whose the uses of a name are. Its text is short, in kebab-case, and never changes.
type Answer string

// The answers.
const (
	// Other is for files with owners of which none owns the name.
	Other Answer = "other"
	// NotKnown is for a use of which the owners of one side are not known.
	NotKnown Answer = "not-known"
	// NoOwner is for files that are known to have none.
	NoOwner Answer = "no-owner"
	// Same is for files with an owner that owns the name too: GitHub asks for the approval of one.
	Same Answer = "same"
)

// answers are all of them, in the order of a name.
var answers = []Answer{Other, NotKnown, NoOwner, Same}

// Of tells the owners of what a review has as changed.
func Of(change *review.Review, from Sources) *Told {
	owned := &owned{Sources: from, known: map[string]owners{}}
	told := &Told{from: owned}
	told.describe(owned)
	told.ContextHasChanged = change.ContextHasChanged && told.ContextFile != ""
	for _, each := range change.OwnersFiles {
		told.HasChanged = told.HasChanged || each.Path == told.File && !each.IsRemoved
		if each.IsRemoved && slices.Index(config.CodeOwnersFiles, each.Path) < told.rank() { // the one that was taken before the change
			told.Removed = each.Path
		}
	}
	for _, pkg := range change.Packages {
		for _, each := range pkg.Declarations {
			if each.Uses != nil && len(each.Uses.Found)+len(each.Uses.Left) > 0 {
				told.Names = append(told.Names, owned.name(each))
			}
		}
	}
	unknown := map[string]bool{}
	for _, name := range told.Names {
		if !name.IsKnown {
			unknown[name.File] = true
		}
		for _, use := range name.Uses {
			for _, file := range use.Files {
				if _, isKnown := owned.of(file); !isKnown {
					unknown[file] = true
				}
			}
		}
	}
	told.Unknown = slices.Sorted(maps.Keys(unknown))
	told.ToTell = toTell(told.Names, owned.ofChanged(change))
	return told
}

// describe says where the owners come from.
func (t *Told) describe(from *owned) {
	if from.Context != nil && len(from.Context.Components) > 0 {
		t.ContextFile = from.ContextFile
	}
	switch {
	case from.CodeOwners == nil:
		t.Lack = NoRepository
		return
	case from.LeftOut != "":
		t.File, t.Lack = from.LeftOut, NotCheckedOut
	case from.Err != nil:
		t.File, t.Lack, t.Err = from.CodeOwners.File, NotRead, from.Err
	case from.CodeOwners.File == "":
		t.Lack = NoFile
	default:
		t.File, t.NotRead = from.CodeOwners.File, from.CodeOwners.NotRead
	}
}

// rank is the place of File among those that GitHub looks for, after all of them when there is none.
func (t *Told) rank() int {
	if at := slices.Index(config.CodeOwnersFiles, t.File); at >= 0 {
		return at
	}
	return len(config.CodeOwnersFiles)
}

// Note is why nobody is known to own any file, nil when a person declared an owner.
func (t *Told) Note() *manifest.Note {
	if t.IsAnyKnown() {
		return nil
	}
	return &manifest.Note{Name: "owners-" + string(t.Lack), Text: t.Says(legible.Name), Quoted: t.Says(strconv.Quote)}
}

// Says is the sentence of the Lack, with the name of a file as the function writes it. It is empty when a file tells the owners.
func (t *Told) Says(name func(string) string) string {
	var why string
	switch t.Lack {
	case "":
		return ""
	case NoFile:
		why = "none of " + strings.Join(config.CodeOwnersFiles[:2], ", ") + " and " + config.CodeOwnersFiles[2] + " is at the root of the repository"
	case NotRead:
		why = name(t.File) + " " + t.Err.Error()
	case NotCheckedOut:
		why = name(t.File) + " is not in this checkout, which is sparse"
	case NoRepository:
		why = "the analyzed directory is in no repository of git"
	}
	files := "the files"
	if t.ContextFile != "" {
		files += " of which " + name(t.ContextFile) + " says nothing"
	}
	return "Who owns " + files + " is not known: " + why + "."
}

// IsAnyKnown says whether a person declared an owner, of whatever file.
func (t *Told) IsAnyKnown() bool { return t.Lack == "" || t.ContextFile != "" }

// NameOf is the one of a declaration, nil when no other package uses it.
func (t *Told) NameOf(declaration review.Declaration) *Name {
	at := slices.IndexFunc(t.Names, func(each Name) bool { return each.Name == declaration.Name && each.File == declaration.File })
	if at < 0 {
		return nil
	}
	return &t.Names[at]
}

// Crossed are the names with a use of other owners, where the name or the use is in one of these packages, and the files of such uses of
// which the owners are not known.
func (t *Told) Crossed(isOf func(directory string) bool) (crossed []review.Crossed, unknown []string) {
	for _, name := range t.Names {
		in := review.Crossed{Name: name.Name, Directory: path.Dir(name.File), Owners: name.Owners}
		isName := isOf(in.Directory)
		for _, use := range name.Uses {
			packages := slices.DeleteFunc(slices.Clone(use.Packages), func(each review.Neighbour) bool { return !isName && !isOf(each.Directory) })
			switch {
			case len(packages) == 0:
			case use.Answer == Other:
				in.Others = append(in.Others, review.Owned{Owners: use.Owners, Packages: packages})
			case use.Answer == NotKnown:
				for _, file := range append([]string{name.File}, use.Files...) {
					isThere := file == name.File || slices.ContainsFunc(packages, func(each review.Neighbour) bool { return each.Directory == path.Dir(file) })
					if isThere && slices.Contains(t.Unknown, file) {
						unknown = append(unknown, file)
					}
				}
			}
		}
		if len(in.Others) > 0 {
			crossed = append(crossed, in)
		}
	}
	slices.Sort(unknown)
	return crossed, slices.Compact(unknown)
}

// MayCross says whether a use in the first file of a name that the other one declares would be of other owners, or whether nobody knows.
func (t *Told) MayCross(user, declaring string) bool {
	name := Name{}
	name.Owners, name.IsKnown = t.from.of(declaring)
	answer := name.answer(t.from.of(user))
	return answer == Other || answer == NotKnown
}

// owned gives the owners of the files of a project, and looks for those of each once.
type owned struct {
	Sources
	known map[string]owners
}

type owners struct {
	names   []string
	isKnown bool
}

func (o *owned) of(file string) ([]string, bool) {
	is, wasAsked := o.known[file]
	if !wasAsked {
		is.names, is.isKnown = o.find(file)
		o.known[file] = is
	}
	return is.names, is.isKnown
}

func (o *owned) find(file string) ([]string, bool) {
	if o.Context != nil && len(o.Context.Components) > 0 {
		if names, isDeclared := o.Context.OwnersOf(o.DirectoryOf(path.Dir(file))); isDeclared {
			return names, true
		}
	}
	if o.CodeOwners == nil || o.LeftOut != "" {
		return nil, false
	}
	place, isInside := o.PlaceOf(file)
	if !isInside {
		return nil, false
	}
	return o.CodeOwners.Of(place)
}

// ofChanged are the owners of the files that changed, as keyOf has each.
func (o *owned) ofChanged(change *review.Review) map[string]bool {
	var files []string
	for _, each := range change.Packages {
		files = append(files, each.Files...)
	}
	for _, each := range change.Unknown.NotCompared {
		files = append(files, each.Files...)
	}
	for _, each := range change.Unknown.Broken {
		files = append(files, each.File)
	}
	all := map[string]bool{}
	for _, file := range files {
		names, _ := o.of(file)
		for _, each := range names {
			all[keyOf(each)] = true
		}
	}
	return all
}

// keyOf is a name of GitHub as it compares it, which is the same with capital letters.
func keyOf(owner string) string { return strings.ToLower(owner) }

// keyOfAll is the same for the same owners in another order.
func keyOfAll(owners []string) string {
	keys := make([]string, len(owners))
	for i, each := range owners {
		keys[i] = keyOf(each)
	}
	slices.Sort(keys)
	return strings.Join(keys, " ")
}

func shareOne(some, others []string) bool {
	return slices.ContainsFunc(some, func(one string) bool {
		return slices.ContainsFunc(others, func(other string) bool { return keyOf(one) == keyOf(other) })
	})
}

// name puts together the uses of a declaration that have one answer and the same owners.
func (o *owned) name(declaration review.Declaration) Name {
	name := Name{Name: declaration.Name, File: declaration.File}
	name.Owners, name.IsKnown = o.of(name.File)
	for _, user := range slices.Concat(declaration.Uses.Found, declaration.Uses.Left) {
		for _, reference := range user.References {
			names, isKnown := o.of(reference.File)
			answer := name.answer(names, isKnown)
			at := slices.IndexFunc(name.Uses, func(each Use) bool { return each.Answer == answer && keyOfAll(each.Owners) == keyOfAll(names) })
			if at < 0 {
				at = len(name.Uses)
				name.Uses = append(name.Uses, Use{Answer: answer, Owners: names})
			}
			use := &name.Uses[at]
			if !slices.Contains(use.Files, reference.File) {
				use.Files = append(use.Files, reference.File)
			}
			if !slices.Contains(use.Packages, user.Neighbour) {
				use.Packages = append(use.Packages, user.Neighbour)
			}
		}
	}
	for _, each := range name.Uses {
		slices.SortFunc(each.Packages, byDirectory)
	}
	slices.SortStableFunc(name.Uses, func(a, b Use) int {
		return cmp.Or(slices.Index(answers, a.Answer)-slices.Index(answers, b.Answer), len(b.Packages)-len(a.Packages), cmp.Compare(keyOfAll(a.Owners), keyOfAll(b.Owners)))
	})
	return name
}

func byDirectory(a, b review.Neighbour) int { return cmp.Compare(a.Directory, b.Directory) }

// answer says whose a use of the name is, by the owners of its file.
func (n Name) answer(owners []string, isKnown bool) Answer {
	switch {
	case !isKnown:
		return NotKnown
	case len(owners) == 0:
		return NoOwner // whoever owns the name, there is nobody to tell
	case !n.IsKnown:
		return NotKnown
	case shareOne(owners, n.Owners):
		return Same
	default:
		return Other
	}
}

// toTell are the owners of the uses that others own, but for those of a changed file.
func toTell(names []Name, ofChanged map[string]bool) []review.Owned {
	var all []review.Owned
	for _, name := range names {
		for _, use := range name.Uses {
			if use.Answer != Other || slices.ContainsFunc(use.Owners, func(each string) bool { return ofChanged[keyOf(each)] }) {
				continue
			}
			at := slices.IndexFunc(all, func(each review.Owned) bool { return keyOfAll(each.Owners) == keyOfAll(use.Owners) })
			if at < 0 {
				at = len(all)
				all = append(all, review.Owned{Owners: use.Owners})
			}
			for _, each := range use.Packages {
				if !slices.Contains(all[at].Packages, each) {
					all[at].Packages = append(all[at].Packages, each)
				}
			}
		}
	}
	for _, each := range all {
		slices.SortFunc(each.Packages, byDirectory)
	}
	slices.SortStableFunc(all, func(a, b review.Owned) int {
		return cmp.Or(len(b.Packages)-len(a.Packages), cmp.Compare(keyOfAll(a.Owners), keyOfAll(b.Owners)))
	})
	return all
}
