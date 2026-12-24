package churn

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// commitsSince gives the commits made at that moment or after it, among the last one and all those before it, and how
// many more are at the edge of a shallow clone. The date of every one is read, because a commit with an old date may
// come after others with a recent one.
func commitsSince(root, last string, start time.Time) (commits []string, edges int, err error) {
	// The two dashes keep a file with the name HEAD from being taken for it.
	list, err := git(root, "", "rev-list", "--timestamp", "--parents", last, "--")
	if err != nil {
		return nil, 0, err
	}
	var parentless []string
	for line := range strings.Lines(list) {
		date, family, _ := strings.Cut(strings.TrimSpace(line), " ")
		// Git always writes a number, and one too large for a date is still after the start.
		if seconds, _ := strconv.ParseInt(date, 10, 64); seconds < start.Unix() {
			continue
		}
		commit, _, hasParents := strings.Cut(family, " ")
		commits = append(commits, commit)
		if !hasParents {
			parentless = append(parentless, commit)
		}
	}
	atTheEdge, err := edgesAmong(root, parentless)
	if err != nil {
		return nil, 0, err
	}
	commits = slices.DeleteFunc(commits, func(commit string) bool { return slices.Contains(atTheEdge, commit) })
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

// change is what one commit did to Go files, tests included.
type change struct {
	// touched are all the files that it changed in any way, and written those that it added or modified.
	touched, written []string
}

// changesOf gives the change of each of the commits. A renamed file is a removed one and an added one, because git is not
// told to look for renames: both directories are changed, whether or not git would find that it is one file. A merge
// changes nothing: its files are those of the commits it joins.
func changesOf(root string, commits []string) ([]change, error) {
	output, err := git(root, strings.Join(commits, "\n")+"\n", "diff-tree", "--stdin", "-r", "--root", "--name-status", "-z")
	if err != nil {
		return nil, err
	}
	isCommit := map[string]bool{}
	for _, commit := range commits {
		isCommit[commit] = true
	}
	var changes []change
	status := ""
	for record := range strings.SplitSeq(output, "\x00") {
		switch {
		case status != "": // git writes what was done to a file before its path
			if strings.HasSuffix(record, ".go") {
				changes[len(changes)-1].add(record, status)
			}
			status = ""
		case isCommit[record]: // and the name of a commit before its files
			changes = append(changes, change{})
		default:
			status = record
		}
	}
	return changes, nil
}

func (c *change) add(file, status string) {
	c.touched = append(c.touched, file)
	if status == "A" || status == "M" {
		c.written = append(c.written, file)
	}
}

func isTest(file string) bool { return strings.HasSuffix(file, "_test.go") }
