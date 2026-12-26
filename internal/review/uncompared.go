package review

import (
	"cmp"
	"path"
	"slices"
	"strings"
)

// NotReadWhole is the reason of the files of Broken, where they are told with those that were not compared for another one.
const NotReadWhole Reason = "not-read-whole"

// Uncompared is a package of which files changed and were not compared, all for one reason. It did change, but for a file that is Filtered, and
// what changed in it is not known.
type Uncompared struct {
	// Neighbour has no import path for a directory of which no package was read.
	Neighbour
	Reason Reason
	Files  []string
}

// Uncompared are the changed files that were not compared, by directory and then by reason, without those that only the tests read. These are the
// packages of the project, now and at the revision, of which one may be in what changed as a whole, as a submodule or a link.
func (r *Review) Uncompared(packages []Neighbour) []Uncompared {
	var all []Uncompared
	add := func(directory, file string, reason Reason) {
		at := slices.IndexFunc(all, func(each Uncompared) bool { return each.Directory == directory && each.Reason == reason })
		if at < 0 {
			at = len(all)
			all = append(all, Uncompared{Neighbour: Neighbour{Directory: directory}, Reason: reason})
			if known := slices.IndexFunc(packages, func(each Neighbour) bool { return each.Directory == directory }); known >= 0 {
				all[at].Neighbour = packages[known]
			}
		}
		if !slices.Contains(all[at].Files, file) { // one that does not parse on either side comes twice
			all[at].Files = append(all[at].Files, file)
		}
	}
	take := func(reason Reason, files ...string) {
		for _, file := range files {
			if isOfTests(file) {
				continue
			}
			isInside := false
			for _, each := range packages {
				if each.Directory == file || strings.HasPrefix(each.Directory, file+"/") {
					add(each.Directory, file, reason)
					isInside = true
				}
			}
			switch {
			case isInside:
			case reason == Submodules:
				add(file, file, reason)
			default:
				add(path.Dir(file), file, reason)
			}
		}
	}
	for _, each := range r.Unknown.NotCompared {
		if each.Reason != Tests {
			take(each.Reason, each.Files...)
		}
	}
	for _, each := range r.Unknown.Broken {
		take(NotReadWhole, each.File)
	}
	order := append(slices.Clone(Reasons), NotReadWhole)
	slices.SortStableFunc(all, func(a, b Uncompared) int {
		return cmp.Or(cmp.Compare(a.Directory, b.Directory), slices.Index(order, a.Reason)-slices.Index(order, b.Reason))
	})
	return all
}

// isOfTests says whether a file is one that go test alone reads, by its name or by the one of a directory that it is in.
func isOfTests(file string) bool {
	return strings.HasSuffix(file, "_test.go") || slices.Contains(strings.Split(path.Dir(file), "/"), "testdata")
}
