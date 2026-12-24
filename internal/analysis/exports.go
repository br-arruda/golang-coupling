package analysis

import (
	"maps"
	"path"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// describeExports gives the packages that the detectors weigh by it what the commits of the history did to what they export.
// The others are not looked at, because the old texts of the files have to be read for it. A package that does not get it
// keeps all its commits as the evidence, and says why: one that is mostly generated, whose other files say little of what it
// exports, and every one where the repository does not give the old texts, as a partial clone.
func describeExports(project *coupling.Project, found *source.Discovery, history churn.History, maxDependents uint) {
	generated, packages := mostlyGenerated(found), map[string]coupling.Package{}
	for _, pkg := range sharedPackages(project, maxDependents) {
		traits, _ := project.Traits(pkg)
		place, covered := placeIn(history.Root, traits.Directory)
		if !covered || !traits.Volatility.HistoryRead {
			continue
		}
		if evidence, isGenerated := generated[pkg.ImportPath]; isGenerated {
			traits.Exports = evidence
			project.Describe(pkg, traits)
			continue
		}
		packages[place] = pkg
	}
	texts := exportsOfTexts{}
	changes, err := history.ChangesIn(slices.Collect(maps.Keys(packages)), texts.read)
	evidence := texts.changedBy(changes)
	for place, pkg := range packages {
		traits, _ := project.Traits(pkg)
		traits.Exports = evidence.of(place)
		if err != nil {
			traits.Exports = coupling.ExportEvidence{Unreadable: true}
		}
		project.Describe(pkg, traits)
	}
}

// mostlyGenerated has, by import path, the packages of which a tool wrote more than half of the files, with the numbers of
// them, which are all that is told of what such a package exports.
func mostlyGenerated(found *source.Discovery) map[string]coupling.ExportEvidence {
	generated := map[string]coupling.ExportEvidence{}
	for _, each := range found.Packages {
		count := 0
		for _, file := range each.Files {
			if file.Generated {
				count++
			}
		}
		if 2*count > len(each.Files) {
			generated[each.ImportPath] = coupling.ExportEvidence{Generated: count, Files: len(each.Files)}
		}
	}
	return generated
}

// sharedPackages are the hubs, which more than so many other packages depend on, and those whose variables others write.
func sharedPackages(project *coupling.Project, maxDependents uint) []coupling.Package {
	written := map[coupling.Package]bool{}
	for _, c := range project.Couplings() {
		if slices.ContainsFunc(c.References, func(r coupling.Reference) bool { return r.Kind == coupling.VariableWrite }) {
			written[c.Target] = true
		}
	}
	return slices.DeleteFunc(project.Packages(), func(pkg coupling.Package) bool {
		return !written[pkg] && uint(len(project.Dependents(pkg))) <= maxDependents
	})
}

// exportChanges counts, by the place of a package in the repository, the commits that changed what it exports, and has the
// names of the declarations that they changed.
type exportChanges struct {
	commits map[string]int
	names   map[string]map[string]bool
}

func (e exportChanges) add(place string, names []string) {
	e.commits[place]++
	if e.names[place] == nil {
		e.names[place] = map[string]bool{}
	}
	for _, name := range names {
		e.names[place][name] = true
	}
}

func (e exportChanges) of(place string) coupling.ExportEvidence {
	return coupling.ExportEvidence{Read: true, Commits: e.commits[place], Changed: slices.Sorted(maps.Keys(e.names[place]))}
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

func (e exportsOfTexts) changedBy(changes []churn.Change) exportChanges {
	found := exportChanges{map[string]int{}, map[string]map[string]bool{}}
	for _, change := range changes {
		if change.Wide {
			continue
		}
		for place, files := range byDirectory(change) {
			if names, isChanged := e.changedIn(files); isChanged {
				found.add(place, names)
			}
		}
	}
	return found
}

// changedIn says whether one commit changed what these files of a package export together, and which declarations: one that
// only goes from a file to another did not change. A text that cannot be read counts as a change, whatever it had, and what
// happens to a file with the name of a generated one does not.
func (e exportsOfTexts) changedIn(files []churn.FileChange) (names []string, isChanged bool) {
	before, after := offer{}, offer{}
	for _, file := range files {
		if source.IsGeneratedName(path.Base(file.Path)) {
			continue
		}
		isBeforeRead, isAfterRead := before.add(e, file.Before), after.add(e, file.After)
		isChanged = isChanged || !isBeforeRead || !isAfterRead
	}
	names = before.differsFrom(after)
	return names, isChanged || len(names) > 0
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

// differsFrom gives the names of what one of the two has and the other does not, or has otherwise.
func (o offer) differsFrom(other offer) []string {
	var names []string
	for name := range o {
		if !slices.Equal(slices.Sorted(slices.Values(o[name])), slices.Sorted(slices.Values(other[name]))) {
			names = append(names, name)
		}
	}
	for name := range other {
		if o[name] == nil {
			names = append(names, name)
		}
	}
	return names
}
