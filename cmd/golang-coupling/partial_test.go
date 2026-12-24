package main

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// partialClone is a clone of the repository without the objects that this filter leaves out, and with what git has for the
// files that are checked out.
func partialClone(t *testing.T, repository, filter string) string {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, repository, "config", "uploadpack.allowFilter", "true")
	git(t, repository, "clone", "--quiet", "--no-local", "--filter="+filter, repository, clone)
	return clone
}

// sumsOf has the checksum of each file of the directory.
func sumsOf(t *testing.T, directory string) map[string]string {
	t.Helper()
	sums := map[string]string{}
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		sums[path] = fmt.Sprintf("%x", sha256.Sum256(content))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return sums
}

func TestNoFlagAddsNorChangesAFileOfAPartialClone(t *testing.T) {
	repository := changingShop(t)
	for _, filter := range []string{"blob:none", "tree:0"} {
		clone := partialClone(t, repository, filter)
		before := sumsOf(t, clone)
		for _, flags := range []string{
			"", "--summary", "--json", "--check", "--ai", "--hotspots", "--deps", "--impact internal/rates", "--trace Current",
			"--baseline HEAD~5", "--check --baseline HEAD~5", "--baseline HEAD~5 --json", "--history=3", "--history=3 --json",
			"--baseline 1234567890123456789012345678901234567890",
		} {
			run(append(strings.Fields(flags), clone), present, &strings.Builder{}, &strings.Builder{})

			if after := sumsOf(t, clone); !maps.Equal(after, before) {
				t.Errorf("golang-coupling %s in a clone with the filter %s left %d files, and there were %d", flags, filter, len(after), len(before))
				before = after
			}
		}
	}
}
