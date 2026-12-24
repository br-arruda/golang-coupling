package churn

import (
	"strconv"
	"strings"
	"time"
)

// commitsSince gives the commits made at that moment or after it, among the last one and all those before it. The date
// of every one is read, because a commit with an old date may come after others with a recent one.
func commitsSince(root string, start time.Time) ([]string, error) {
	// The two dashes keep a file with the name HEAD from being taken for it.
	list, err := git(root, "", "rev-list", "--timestamp", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	var commits []string
	for line := range strings.Lines(list) {
		date, commit, _ := strings.Cut(strings.TrimSpace(line), " ")
		// Git always writes a number, and one too large for a date is still after the start.
		if seconds, _ := strconv.ParseInt(date, 10, 64); seconds >= start.Unix() {
			commits = append(commits, commit)
		}
	}
	return commits, nil
}

// goFilesOf gives the Go files, tests included, that each of the commits added or modified. A renamed or copied file is
// an added one here, because git is not told to look for them. A merge has none: they are those of the commits it joins.
func goFilesOf(root string, commits []string) ([][]string, error) {
	output, err := git(root, strings.Join(commits, "\n")+"\n",
		"diff-tree", "--stdin", "-r", "--root", "--diff-filter=AM", "--name-only", "-z")
	if err != nil {
		return nil, err
	}
	isCommit := map[string]bool{}
	for _, commit := range commits {
		isCommit[commit] = true
	}
	var changes [][]string
	for record := range strings.SplitSeq(output, "\x00") {
		if isCommit[record] { // git writes the name of a commit before its files
			changes = append(changes, nil)
		} else if strings.HasSuffix(record, ".go") {
			last := len(changes) - 1
			changes[last] = append(changes[last], record)
		}
	}
	return changes, nil
}

func isTest(file string) bool { return strings.HasSuffix(file, "_test.go") }
