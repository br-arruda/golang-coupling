package analysis

import (
	"cmp"
	"go/ast"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// describeUsed gives the packages that the detectors weigh by it what the commits of the history did to what other packages
// use of them. The others are not looked at, because the old texts of the files have to be read for it. A package that does not
// get it, because the repository does not have the old texts, as a partial clone, has all its commits as the evidence, the
// wide ones too, and that is the error.
func describeUsed(project *coupling.Project, history churn.History, past *past, files map[string][]string, maxDependents uint) error {
	packages, shared := map[string]coupling.Package{}, map[string]*sharedPackage{}
	for pkg, names := range sharedPackages(project, maxDependents) {
		traits, _ := project.Traits(pkg)
		if place, covered := placeOf(project, pkg, history.Root); covered && traits.Volatility.HistoryRead {
			packages[place] = pkg
			shared[place] = &sharedPackage{used: names, unfound: traits.Unfound, module: coupling.WrittenPath(pkg.ModulePath), files: files[traits.Directory]}
		}
	}
	changes, err := history.ChangesIn(slices.Collect(maps.Keys(packages)), past.isRead, past.read)
	evidence := past.changesTo(shared, changes)
	for place, pkg := range packages {
		traits, _ := project.Traits(pkg)
		traits.Used.Changes = evidence[place]
		traits.Used.Wide = history.CountOf(place).Wide
		traits.Used.Read = err == nil
		traits.Used.Unreadable = err != nil
		describe(project, pkg, traits)
	}
	return err
}

// describe keeps what was learned of a package, of one that was not read too.
func describe(project *coupling.Project, pkg coupling.Package, traits coupling.Traits) {
	if slices.Contains(project.NotRead(), pkg) {
		project.DescribeNotRead(pkg, traits)
	} else {
		project.Describe(pkg, traits)
	}
}

// namesOfToday has the declarations of a package that others use by the names that they have at a point of the history, each
// with the one of today.
type namesOfToday map[string]string

// sharedPackage is what is known today of one of these.
type sharedPackage struct {
	used    namesOfToday
	unfound coupling.Unfound
	module  string
	// files are those that it has, by their absolute paths.
	files []string
}

// sharedPackages are the hubs, which more than so many other packages depend on, those whose variables others write and those
// of the types that these writes go through, each with what others use of it. Who uses a field or a method uses its type too.
func sharedPackages(project *coupling.Project, maxDependents uint) map[coupling.Package]namesOfToday {
	written, used := map[coupling.Package]bool{}, map[coupling.Package]namesOfToday{}
	use := func(pkg coupling.Package, name string) {
		if used[pkg] == nil {
			used[pkg] = namesOfToday{}
		}
		owner := ownerIn(name)
		used[pkg][name], used[pkg][owner] = name, owner
	}
	for _, c := range project.Couplings() {
		for _, reference := range c.References {
			use(c.Target, reference.Name)
			written[c.Target] = written[c.Target] || reference.Kind == coupling.VariableWrite
		}
		for _, each := range project.WrittenTypes(c) {
			use(each.Package, each.Name)
			written[each.Package] = true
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

// withArrived has, for a directory with files that came to it from others, those changes of a commit too.
func withArrived(change churn.Change) map[string][]churn.FileChange {
	directories := byDirectory(change)
	for directory, files := range change.Arrived {
		directories[directory] = slices.Concat(directories[directory], files)
	}
	return directories
}

// exportsOfTexts is what each text exports, by its version. It has nil for a text that is no Go file, and nothing for no file.
type exportsOfTexts map[churn.Version]map[string]string

// changesTo gives, by the place of a package in the repository, the commits that changed what others use of it, with those that changed one
// of its files where it was before it came to the package. Such a file is followed as one, so the commit that moved it changed only what it
// changed in it. For one that does not count so and that changed more in the package by itself, this counts: no move takes away a commit.
func (p *past) changesTo(shared map[string]*sharedPackage, changes []churn.Change) map[string][]coupling.UseChange {
	found := p.changesOf(shared, changes, withArrived)
	arrived := map[string]*sharedPackage{}
	for _, change := range changes {
		for place := range change.Arrived {
			arrived[place] = shared[place]
		}
	}
	for place, byItself := range p.changesOf(arrived, changes, byDirectory) {
		for _, each := range byItself {
			if !slices.ContainsFunc(found[place], func(one coupling.UseChange) bool { return one.Commit == each.Commit }) {
				found[place] = append(found[place], each)
			}
		}
		slices.SortFunc(found[place], func(a, b coupling.UseChange) int { return cmp.Compare(a.Commit, b.Commit) })
	}
	return found
}

// changesOf gives the commits that changed what others use of these packages, by the files of each that a commit changed. The changes go
// from the last commit back, and the names go back with them. Of a package of whose use something was not found, a commit that
// changed any declaration may have changed what they use. What the packages declare and do not export is in the texts of
// inside: it counts for a variable that is set from it, by its name, and for what stands for it.
func (p *past) changesOf(shared map[string]*sharedPackage, changes []churn.Change, filesOf func(churn.Change) map[string][]churn.FileChange) map[string][]coupling.UseChange {
	commits, numbers := map[string][][]churn.FileChange{}, map[string][]int{}
	for i, change := range changes {
		for place, files := range filesOf(change) {
			if shared[place] != nil {
				commits[place], numbers[place] = append(commits[place], files), append(numbers[place], i+1)
			}
		}
	}
	found := map[string][]coupling.UseChange{}
	for place, commits := range commits {
		of := shared[place]
		used := maps.Clone(of.used)
		declared := p.standingToday(place, of.module, of.files)
		hidden := &unparsedNames{after: offer{}, doubts: p.seen.doubtsOf(commits)}
		hiddenInside := &unparsedNames{after: offer{}, doubts: p.inside.doubtsOf(commits)}
		for at, files := range commits {
			altered := declared.before(files, p.declaredIn, used)
			did := p.seen.changeIn(files, used, hidden, at, declared)
			didInside := p.inside.changeIn(files, used, hiddenInside, at, declared)
			did.Altered = inOrder(altered)
			did.Doubtful = inOrder(append(did.Doubtful, didInside.Doubtful...))
			did.Unparsed = did.Unparsed || len(didInside.Doubtful) > 0
			if of.unfound.Any() {
				p.seen.addUnfound(&did, files, used, of.unfound)
			}
			did.Commit = numbers[place][at]
			if did.Unparsed || did.Offered || len(did.Altered)+len(did.Renamed) > 0 {
				found[place] = append(found[place], did)
			}
		}
	}
	return found
}

// changeIn says what one commit did to the names of what others use of a package, from what these files of it export together, and
// what it may have done to the rest where a version of one could not be parsed. A name that a declaration of today had before is
// added to those that are used. Once a version that could not be parsed may hide such a name, each earlier commit that changed any
// declaration may have changed that one.
func (e exportsOfTexts) changeIn(files []churn.FileChange, used namesOfToday, hidden *unparsedNames, at int, declared *standing) coupling.UseChange {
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
	if did.Unparsed {
		did.Doubtful = hidden.doubtful(at, used, declared)
	}
	for old, name := range renamed(before, after, used) {
		if isSeenByOthers(old, name) {
			did.Renamed = append(did.Renamed, used[name])
		}
		used[old] = used[name] // also when a declaration of today has the older name: it came after this commit
	}
	did.Renamed = inOrder(did.Renamed)
	return did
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
	o.addAll(texts[version])
	return version == "" || texts[version] != nil
}

func (o offer) addAll(declared map[string]string) {
	for name, text := range declared {
		o[name] = append(o[name], text)
	}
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
