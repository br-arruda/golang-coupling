package churn

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// changedFiles are the files of a commit, each as "a/x.go -one" for one that is gone, "+one" for one that came and "one-two" for one
// that stayed, with a word for each text.
func changedFiles(lines ...string) []FileChange {
	var files []FileChange
	for _, line := range lines {
		path, texts, _ := strings.Cut(line, " ")
		if after, isNew := strings.CutPrefix(texts, "+"); isNew {
			files = append(files, FileChange{Path: path, After: Version(after)})
			continue
		}
		before, after, _ := strings.Cut(strings.TrimPrefix(texts, "-"), "-")
		files = append(files, FileChange{Path: path, Before: Version(before), After: Version(after)})
	}
	return files
}

// These are the names of the files that spike 165 found: what a commit removed and added is told as moved by three signs, and nothing
// else is.
func TestAFileThatACommitMovedIsKnownByItsTextOrByItsName(t *testing.T) {
	for name, test := range map[string]struct {
		files []string
		want  map[string]string
	}{
		"the same text": {
			[]string{"a/x.go -one", "b/x.go +one"}, map[string]string{"b/x.go": "a/x.go"},
		},
		"the same text with another name": {
			[]string{"a/x.go -one", "b/y.go +one"}, map[string]string{"b/y.go": "a/x.go"},
		},
		"the same text more than once, by the name and then by the order": {
			[]string{"a/doc.go -one", "a/x.go -one", "a/z.go -one", "b/w.go +one", "b/x.go +one"},
			map[string]string{"b/x.go": "a/x.go", "b/w.go": "a/doc.go"},
		},
		"the only file with its name": {
			[]string{"a/x.go -one", "b/x.go +two"}, map[string]string{"b/x.go": "a/x.go"},
		},
		"the only file with its name, but for those of the same text": {
			[]string{"a/x.go -one", "b/x.go +one", "c/x.go -two", "d/x.go +three"}, map[string]string{"b/x.go": "a/x.go", "d/x.go": "c/x.go"},
		},
		"between two directories where another file moved": {
			[]string{"a/x.go -one", "b/x.go +one", "a/doc.go -two", "b/doc.go +three", "c/doc.go -four", "d/doc.go +five"},
			map[string]string{"b/x.go": "a/x.go", "b/doc.go": "a/doc.go"},
		},
		"to two directories where others moved": {
			[]string{"a/x.go -one", "b/x.go +one", "a/y.go -two", "c/y.go +two", "a/doc.go -three", "b/doc.go +four", "c/doc.go +five"},
			map[string]string{"b/x.go": "a/x.go", "c/y.go": "a/y.go"},
		},
		"from two directories where others moved": {
			[]string{"a/x.go -one", "c/x.go +one", "b/y.go -two", "c/y.go +two", "a/doc.go -three", "b/doc.go -four", "c/doc.go +five"},
			map[string]string{"c/x.go": "a/x.go", "c/y.go": "b/y.go"},
		},
		"a copy":                               {[]string{"a/x.go one-two", "b/x.go +one"}, nil},
		"with another name and another text":   {[]string{"a/x.go -one", "b/y.go +two"}, nil},
		"one of more files with the same name": {[]string{"a/doc.go -one", "b/doc.go +two", "c/doc.go +three"}, nil},
	} {
		slices.Reverse(test.files) // git gives them in the order of their paths, which decides nothing but which of the same is which
		for range 2 {
			slices.Reverse(test.files)
			if got, _ := movesIn(changedFiles(test.files...)); !maps.Equal(got, test.want) {
				t.Errorf("%s: the files that %q moved are %q, want %q", name, test.files, got, test.want)
			}
		}
	}
}
