package analysis

import (
	"go/ast"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// describeUsed gives the packages that the detectors weigh by it what the commits of the history did to what other packages
// use of them. The others are not looked at, because the old texts of the files have to be read for it. A package that does not
// get it, because the repository does not have the old texts, as a partial clone, has all its commits as the evidence, the
// wide ones too, and that is the error.
func describeUsed(project *coupling.Project, history churn.History, maxDependents uint) error {
	packages, used := map[string]coupling.Package{}, map[string]namesOfToday{}
	for pkg, names := range sharedPackages(project, maxDependents) {
		traits, _ := project.Traits(pkg)
		if place, covered := placeIn(history.Root, traits.Directory); covered && traits.Volatility.HistoryRead {
			packages[place], used[place] = pkg, names
		}
	}
	texts := exportsOfTexts{}
	changes, err := history.ChangesIn(slices.Collect(maps.Keys(packages)), texts.read)
	evidence := texts.changesTo(used, changes)
	for place, pkg := range packages {
		traits, _ := project.Traits(pkg)
		traits.Used.Changes = evidence[place]
		traits.Used.Wide = history.WideDirectoryCommits[place]
		traits.Used.Read = err == nil
		traits.Used.Unreadable = err != nil
		project.Describe(pkg, traits)
	}
	return err
}

// namesOfToday has the declarations of a package that others use by the names that they have at a point of the history, each
// with the one of today.
type namesOfToday map[string]string

// sharedPackages are the hubs, which more than so many other packages depend on, and those whose variables others write, each
// with what others use of it. Who uses a field or a method uses its type too.
func sharedPackages(project *coupling.Project, maxDependents uint) map[coupling.Package]namesOfToday {
	written, used := map[coupling.Package]bool{}, map[coupling.Package]namesOfToday{}
	for _, c := range project.Couplings() {
		if used[c.Target] == nil {
			used[c.Target] = namesOfToday{}
		}
		for _, reference := range c.References {
			owner := ownerIn(reference.Name)
			used[c.Target][reference.Name], used[c.Target][owner] = reference.Name, owner
			written[c.Target] = written[c.Target] || reference.Kind == coupling.VariableWrite
		}
	}
	maps.DeleteFunc(used, func(pkg coupling.Package, _ namesOfToday) bool {
		return !written[pkg] && uint(len(project.Dependents(pkg))) <= maxDependents
	})
	return used
}

// ownerIn is the type in the name of a field or of a method, and any other name itself.
func ownerIn(name string) string {
	owner, _, _ := strings.Cut(name, ".")
	return owner
}

func byDirectory(change churn.Change) map[string][]churn.FileChange {
	directories := map[string][]churn.FileChange{}
	for _, file := range change.Files {
		directory := path.Dir(file.Path)
		directories[directory] = append(directories[directory], file)
	}
	return directories
}

// exportsOfTexts is what each text exports, by its version. It has nil for a text that is no Go file, and nothing for no file.
type exportsOfTexts map[churn.Version]map[string]string

func (e exportsOfTexts) read(version churn.Version, text string) {
	e[version], _ = source.Exports(text) // nil with an error
}

// changesTo gives, by the place of a package in the repository, the commits that changed what others use of it. The changes go
// from the last commit back, and the names go back with them.
func (e exportsOfTexts) changesTo(used map[string]namesOfToday, changes []churn.Change) map[string][]coupling.UseChange {
	found, hidden := map[string][]coupling.UseChange{}, map[string]*unparsedNames{}
	for place := range used {
		hidden[place] = &unparsedNames{after: offer{}}
	}
	for _, change := range changes {
		for place, files := range byDirectory(change) {
			if did := e.changeIn(files, used[place], hidden[place]); did.Unparsed || len(did.Altered)+len(did.Renamed) > 0 {
				found[place] = append(found[place], did)
			}
		}
	}
	return found
}

// changeIn says what one commit did to what others use of a package, from what these files of it export together: a
// declaration that only goes from a file to another did not change, nor did one that the commit adds or takes away, which
// nobody uses before or after it. A name that a declaration of today had before is added to those that are used. Once a
// version that could not be parsed may hide such a name, each earlier commit that changed any declaration may have changed
// that one.
func (e exportsOfTexts) changeIn(files []churn.FileChange, used namesOfToday, hidden *unparsedNames) coupling.UseChange {
	before, after := offer{}, offer{}
	isBeforeRead, isAfterRead := true, true
	for _, file := range files {
		isBeforeRead = before.add(e, file.Before) && isBeforeRead
		isAfterRead = after.add(e, file.After) && isAfterRead
	}
	did := coupling.UseChange{Unparsed: !isBeforeRead || !isAfterRead || hidden.mayHaveOne && before.isLostIn(after)}
	if !isBeforeRead {
		maps.Copy(hidden.after, after)
	}
	if !isAfterRead {
		hidden.lookFor(before, after, used)
	}
	for name, today := range used {
		if before[name] != nil && after[name] != nil && !before.hasAsIn(after, name) {
			did.Altered = append(did.Altered, today)
		}
	}
	for old, name := range renamed(before, after, used) {
		if isSeenByOthers(old, name) {
			did.Renamed = append(did.Renamed, used[name])
		}
		used[old] = used[name] // also when a declaration of today has the older name: it came after this commit
	}
	did.Altered, did.Renamed = inOrder(did.Altered), inOrder(did.Renamed)
	return did
}

// unparsedNames is what the versions that could not be parsed may hide of the names of a package.
type unparsedNames struct {
	// after is what the files exported once they could be parsed again.
	after offer
	// mayHaveOne says that a declaration of today may have got its name in one of these versions.
	mayHaveOne bool
}

// lookFor looks at a commit that left a version that cannot be parsed: a name may be hidden there when one that others use
// is in the files after these versions and not before them, and another is before them and no longer after.
func (u *unparsedNames) lookFor(before, after offer, used namesOfToday) {
	came, went := false, false
	for name := range used {
		came = came || u.after[name] != nil && before[name] == nil
	}
	for name := range before {
		went = went || u.after[name] == nil && after[name] == nil
	}
	u.mayHaveOne = u.mayHaveOne || came && went
}

func inOrder(names []string) []string {
	slices.Sort(names)
	return slices.Compact(names)
}

// offer is what some files of a package export: the texts of each declaration, more than one when files for different
// systems declare it.
type offer map[string][]string

// add adds what a file exports, and says whether the file could be read. No file exports nothing.
func (o offer) add(texts exportsOfTexts, version churn.Version) bool {
	for name, text := range texts[version] {
		o[name] = append(o[name], text)
	}
	return version == "" || texts[version] != nil
}

// hasAsIn says whether a declaration is the same in the other one.
func (o offer) hasAsIn(other offer, name string) bool {
	return slices.Equal(slices.Sorted(slices.Values(o[name])), slices.Sorted(slices.Values(other[name])))
}

// isSeenByOthers says whether another package may have to change for a new name. The one of a type that was not exported was
// written by none, by itself or in front of a field or of a method.
func isSeenByOthers(old, name string) bool {
	return ast.IsExported(old) || strings.TrimPrefix(old, ownerIn(old)) != strings.TrimPrefix(name, ownerIn(name))
}

// isLostIn says whether the other one lacks a declaration of this one or has another text for it.
func (o offer) isLostIn(other offer) bool {
	for name := range o {
		if !o.hasAsIn(other, name) {
			return true
		}
	}
	return false
}

// renamed gives the new name of each declaration that only got another one, by the old name: one that is gone, for one that is
// used, came, and is the same but for the name. Of several that are the same they are taken in the order of their names. The
// types come first, because the methods of one that got another name are no longer called as they were either.
func renamed(before, after offer, used namesOfToday) map[string]string {
	names, owners := map[string]string{}, map[string]string{}
	for _, ofMethods := range []bool{false, true} {
		gone := map[string][]string{}
		for _, old := range slices.Sorted(maps.Keys(before)) {
			if after[old] == nil && strings.Contains(old, ".") == ofMethods {
				shape := before.shapeOf(old, ownerIn(old))
				gone[shape] = append(gone[shape], old)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(after)) {
			if _, isUsed := used[name]; !isUsed || before[name] != nil || strings.Contains(name, ".") != ofMethods {
				continue
			}
			owner := ownerIn(name)
			if old, isRenamed := owners[owner]; isRenamed && ofMethods {
				owner = old
			}
			shape := after.shapeOf(name, owner)
			if olds := gone[shape]; len(olds) > 0 {
				names[olds[0]], gone[shape] = name, olds[1:]
				owners[name] = olds[0]
			}
		}
	}
	return names
}

var word = regexp.MustCompile(`\w+`)

// shapeOf is the texts of a declaration without its name, and with this one for the type that it is a method of.
func (o offer) shapeOf(name, owner string) string {
	isOwnedAs := ownerIn(name)
	own := strings.TrimPrefix(name, isOwnedAs+".")
	texts := slices.Sorted(slices.Values(o[name]))
	for i, text := range texts {
		texts[i] = word.ReplaceAllStringFunc(text, func(each string) string {
			switch each {
			case own:
				return "_"
			case isOwnedAs:
				return owner
			default:
				return each
			}
		})
	}
	return strings.Join(texts, "\n")
}
