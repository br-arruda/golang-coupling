package analysis

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// lackedNames is where the names are that the code of the revision uses and that were not found.
type lackedNames struct {
	// leftOut are the files that the analysis leaves out for a tag or for the platform and that declare one of them.
	leftOut []discovery.LeftOut
	// isElsewhere says that one is in no such file.
	isElsewhere bool
}

// whereAre looks for the names of these uses in the files of the packages that the analysis of the revision leaves out.
func (a *Analysis) whereAre(all []lack) lackedNames {
	directories, read := map[string]string{}, map[string][]string{}
	for _, each := range a.reading.Unread {
		directories[each.ImportPath] = each.Directory
	}
	for _, each := range a.found.Packages {
		directories[each.ImportPath] = each.Dir
		for _, file := range each.Files {
			read[each.Dir] = append(read[each.Dir], file.Path)
		}
	}
	leftOut := map[string][]discovery.LeftOut{}
	for _, each := range a.found.LeftOut {
		if each.Reason == discovery.BehindTag || each.Reason == discovery.NotBuilt {
			directory := filepath.Dir(each.Path)
			leftOut[directory] = append(leftOut[directory], each)
		}
	}
	where, having := lackedNames{}, map[string]discovery.LeftOut{}
	for _, each := range all {
		directory, isFound := directories[each.target], false
		for _, file := range leftOut[directory] {
			if a.mayGive(file, read[directory], each.name) {
				having[file.Path], isFound = file, true
			}
		}
		where.isElsewhere = where.isElsewhere || !isFound
	}
	for _, file := range slices.Sorted(maps.Keys(having)) {
		where.leftOut = append(where.leftOut, having[file])
	}
	return where
}

// mayGive says whether a file declares the name, or the type that the name is a member of. Where the use tells no name, it may be any
// that the files which were read do not declare.
func (a *Analysis) mayGive(file discovery.LeftOut, read []string, name string) bool {
	declared := a.past.standingToday("", "", []string{file.Path})
	if name != "" && name != ofMember {
		of, _, _ := strings.Cut(name, ".")
		return len(declared.texts[name])+len(declared.texts[of]) > 0
	}
	others := a.past.standingToday("", "", read)
	for each := range declared.texts {
		if len(others.texts[each]) == 0 {
			return true
		}
	}
	return false
}

// text says of what code the names are, after "as those".
func (l lackedNames) text(in manifest.Naming, root, platform string) string {
	var behindTags, notBuilt, tags, all []string
	for _, each := range l.leftOut {
		if name := pathFrom(root, each.Path); each.Reason == discovery.BehindTag {
			behindTags, tags = append(behindTags, name), append(tags, strings.Split(each.Tags, ",")...)
		} else {
			notBuilt = append(notBuilt, name)
		}
	}
	files := func(names []string, one, many string) {
		if len(names) > 0 {
			all = append(all, "of "+counted(len(names), "file that "+one, "files that "+many)+" ("+discovery.FirstNames(in.All(names))+")")
		}
	}
	slices.Sort(tags)
	tags = slices.Compact(tags)
	word := "tags "
	if len(tags) == 1 {
		word = "tag "
	}
	forTags := word + discovery.FirstNames(in.All(tags)) + ", which the analysis does not set"
	files(behindTags, "was left out for the "+forTags, "were left out for the "+forTags)
	files(notBuilt, "does not build for "+platform, "do not build for "+platform)
	if l.isElsewhere || len(all) == 0 {
		all = append(all, "of code that is generated and that git did not have then, or that the configuration leaves out")
	}
	last := len(all) - 1
	if last == 0 {
		return all[0]
	}
	return strings.Join(all[:last], ", ") + ", or " + all[last]
}
