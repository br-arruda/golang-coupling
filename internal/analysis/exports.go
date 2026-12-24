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
// keeps all its commits as the evidence: one that is mostly generated, whose other files say little of what it exports, and
// every one where the repository does not have the old texts, as a partial clone.
func describeExports(project *coupling.Project, found *source.Discovery, history churn.History, maxDependents uint) {
	generated, packages := mostlyGenerated(found), map[string]coupling.Package{}
	for _, pkg := range sharedPackages(project, maxDependents) {
		traits, _ := project.Traits(pkg)
		place, covered := placeIn(history.Root, traits.Directory)
		if covered && traits.Volatility.HistoryRead && !generated[pkg.ImportPath] {
			packages[place] = pkg
		}
	}
	changes, err := history.ChangesIn(slices.Collect(maps.Keys(packages)))
	if err != nil {
		return
	}
	evidence := exportsChangedBy(changes)
	for place, pkg := range packages {
		traits, _ := project.Traits(pkg)
		traits.Exports = evidence.of(place)
		project.Describe(pkg, traits)
	}
}

// mostlyGenerated has the import paths of the packages of which a tool wrote more than half of the files.
func mostlyGenerated(found *source.Discovery) map[string]bool {
	generated := map[string]bool{}
	for _, each := range found.Packages {
		count := 0
		for _, file := range each.Files {
			if file.Generated {
				count++
			}
		}
		generated[each.ImportPath] = 2*count > len(each.Files)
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

func (e exportChanges) of(place string) coupling.ExportEvidence {
	return coupling.ExportEvidence{Read: true, Commits: e.commits[place], Changed: slices.Sorted(maps.Keys(e.names[place]))}
}

func exportsChangedBy(changes []churn.Change) exportChanges {
	found, texts := exportChanges{map[string]int{}, map[string]map[string]bool{}}, exportReader{}
	for _, change := range changes {
		for place, files := range byDirectory(change) {
			names, isChanged := texts.changedBy(files)
			if !isChanged {
				continue
			}
			found.commits[place]++
			if found.names[place] == nil {
				found.names[place] = map[string]bool{}
			}
			for _, name := range names {
				found.names[place][name] = true
			}
		}
	}
	return found
}

func byDirectory(change churn.Change) map[string]churn.Change {
	directories := map[string]churn.Change{}
	for _, file := range change {
		directory := path.Dir(file.Path)
		directories[directory] = append(directories[directory], file)
	}
	return directories
}

// exportReader keeps what each text exports, by its identity: the text after a commit is the one before the next. It has
// nil for a text that is no Go file.
type exportReader map[string]map[string]string

// changedBy says whether one commit changed what these files of a package export together, and which declarations: one that
// only goes from a file to another did not change. A text that cannot be read counts as a change, whatever it had.
func (r exportReader) changedBy(files churn.Change) (names []string, isChanged bool) {
	before, after := offer{}, offer{}
	for _, file := range files {
		if file.Before.ID == file.After.ID {
			continue
		}
		isBeforeRead, isAfterRead := before.add(r.read(file.Before)), after.add(r.read(file.After))
		isChanged = isChanged || !isBeforeRead || !isAfterRead
	}
	names = before.differsFrom(after)
	return names, isChanged || len(names) > 0
}

func (r exportReader) read(version churn.Version) map[string]string {
	if version.ID == "" {
		return map[string]string{}
	}
	exports, isRead := r[version.ID]
	if !isRead {
		exports, _ = source.Exports(version.Text) // nil with an error
		r[version.ID] = exports
	}
	return exports
}

// offer is what some files of a package export: the texts of each declaration, more than one when files for different
// systems declare it.
type offer map[string][]string

// add adds what a file exports, and says whether the file could be read.
func (o offer) add(exports map[string]string) bool {
	for name, text := range exports {
		o[name] = append(o[name], text)
	}
	return exports != nil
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
