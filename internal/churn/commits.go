package churn

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// commitsSince gives the commits made at that moment or after it, among the last one and all those before it, and how
// many more are at the edge of a shallow clone. The date of every one is read, because a commit with an old date may
// come after others with a recent one.
func commitsSince(root, last string, start time.Time) (commits []commit, edges int, err error) {
	// The two dashes keep a file with the name HEAD from being taken for it.
	list, err := git(root, "", "rev-list", "--timestamp", "--parents", last, "--")
	if err != nil {
		return nil, 0, err
	}
	var parentless []string
	for line := range strings.Lines(list) {
		date, family, _ := strings.Cut(strings.TrimSpace(line), " ")
		// Git always writes a number, and one too large for a date is still after the start.
		seconds, _ := strconv.ParseInt(date, 10, 64)
		if seconds < start.Unix() {
			continue
		}
		name, _, hasParents := strings.Cut(family, " ")
		commits = append(commits, commit{name, seconds / secondsOfADay})
		if !hasParents {
			parentless = append(parentless, name)
		}
	}
	atTheEdge, err := edgesAmong(root, parentless)
	if err != nil {
		return nil, 0, err
	}
	commits = slices.DeleteFunc(commits, func(each commit) bool { return slices.Contains(atTheEdge, each.name) })
	return commits, len(atTheEdge), nil
}

// writtenWithParent finds, in what git writes of its commits, each one that names a parent.
var writtenWithParent = regexp.MustCompile(`(?m)^([0-9a-f]+) commit \d+\ntree [0-9a-f]+\nparent `)

// edgesAmong gives the commits at the edge of a shallow clone, among those that git shows without parents: what was
// written in them still names the parents that the clone does not have. Git shows such a commit as adding every file.
// The list that git keeps of the edges is not enough, because the first commit of the repository can be in it.
func edgesAmong(root string, parentless []string) ([]string, error) {
	if len(parentless) == 0 {
		return nil, nil
	}
	written, err := git(root, strings.Join(parentless, "\n")+"\n", "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	var edges []string
	for _, match := range writtenWithParent.FindAllStringSubmatch(written, -1) {
		edges = append(edges, match[1])
	}
	return edges, nil
}

// change is what one commit did to Go files: to all of them, or to those of a project.
type change struct {
	commit string
	// day is the one of the commit.
	day int64
	// touched are all the files that it changed in any way, and written those that it added or modified. Those of a project are
	// without its tests.
	touched, written []string
	// writtenTests is how many files of the tests of a project it added or modified.
	writtenTests int
	// versions are what it did to the files that it touched.
	versions []FileChange
}

// changesOf gives the change of each of the commits, by its name and in their order. What is known of one is not asked again:
// git gives a name to nothing but one content. A renamed file is a removed one and an added one, because git is not
// told to look for renames: both directories are changed, whether or not git would find that it is one file. A merge
// changes nothing: its files are those of the commits it joins.
func changesOf(root string, commits []commit, known map[string]change) ([]change, error) {
	var unknown []commit
	for _, each := range commits {
		if _, isKnown := known[each.name]; !isKnown {
			unknown = append(unknown, each)
		}
	}
	var asked map[string]*change
	if len(unknown) > 0 || len(known) == 0 { // the first to ask does so for no commit too, as it finds what git cannot read
		var err error
		if asked, err = askedOf(root, unknown); err != nil {
			var read []string
			for _, each := range commits {
				read = append(read, each.name, each.name+"^@") // it is compared with its parents, which may be before the window
			}
			return nil, ofLists(root, err, read...)
		}
	}
	changes := make([]change, len(commits))
	for i, each := range commits {
		if did, isKnown := known[each.name]; isKnown {
			changes[i] = did
		} else {
			changes[i] = *asked[each.name]
		}
	}
	return changes, nil
}

// partsIn says of a file of the repository, by its path from the root, what part of the project it is, and asks for each directory
// once.
func partsIn(root string, partOf func(directory string) Part) func(file string) Part {
	known := map[string]Part{}
	return func(file string) Part {
		if isIgnoredByGo(path.Base(file)) {
			return NoPart
		}
		directory := path.Dir(file)
		part, isKnown := known[directory]
		if !isKnown {
			part = partOf(filepath.Join(root, filepath.FromSlash(directory)))
			known[directory] = part
		}
		if part == OfProduct && isTest(file) {
			return OfTests
		}
		return part
	}
}

// of is what a whole change did to the project, by what part of it each file is. It shares nothing with the whole one.
func (c change) of(partWith func(file string) Part) change {
	only := func(files []string, part Part) []string {
		return slices.DeleteFunc(slices.Clone(files), func(file string) bool { return partWith(file) != part })
	}
	c.writtenTests = len(only(c.written, OfTests))
	c.touched, c.written = only(c.touched, OfProduct), only(c.written, OfProduct)
	c.versions = slices.DeleteFunc(slices.Clone(c.versions), func(each FileChange) bool { return partWith(each.Path) != OfProduct })
	return c
}

// askedOf asks git for the changes of commits, by their names. They are whole: which files are part of the project is not
// the same for each history that takes them.
func askedOf(root string, commits []commit) (map[string]*change, error) {
	var names strings.Builder
	changes := map[string]*change{}
	for _, each := range commits {
		names.WriteString(each.name + "\n")
		changes[each.name] = &change{commit: each.name, day: each.day}
	}
	output, err := git(root, names.String(), "diff-tree", "--stdin", "-r", "--root", "--raw", "-z")
	if err != nil {
		return nil, err
	}
	var at *change
	done := ""
	for record := range strings.SplitSeq(output, "\x00") {
		next, isCommit := changes[record]
		switch {
		case done != "": // git writes what was done to a file before its path
			if strings.HasSuffix(record, ".go") {
				at.add(record, done)
			}
			done = ""
		case isCommit: // and the name of a commit before its files
			at = next
		default:
			done = record
		}
	}
	return changes, nil
}

// add adds what was done to a file, which git writes as the two modes, the two identities and a letter:
// ":100644 100644 <identity> <identity> M".
func (c *change) add(file, done string) {
	c.touched = append(c.touched, file)
	fields := strings.Fields(done)
	if status := fields[4]; status == "A" || status == "M" {
		c.written = append(c.written, file)
	}
	c.versions = append(c.versions, FileChange{
		Path: file, Before: versionOf(fields[0][1:], fields[2]), After: versionOf(fields[1], fields[3]),
	})
}

// versionOf is the version with that mode, none when it is no file: a link and a submodule have no text of their own.
func versionOf(mode, id string) Version {
	if !strings.HasPrefix(mode, "100") {
		return ""
	}
	return Version(id)
}

// isIgnoredByGo tells the name of a file that no build has, wherever it is.
func isIgnoredByGo(name string) bool {
	return strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".")
}

func isTest(file string) bool { return strings.HasSuffix(file, "_test.go") }
