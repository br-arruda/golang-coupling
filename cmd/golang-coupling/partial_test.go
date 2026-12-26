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
	t.Parallel()
	repository := changingShop(t)
	for _, filter := range []string{"blob:none", "tree:0"} {
		clone := partialClone(t, repository, filter)
		before := sumsOf(t, clone)
		for _, flags := range []string{
			"", "--summary", "--json", "--check", "--ai", "--hotspots", "--deps", "--impact internal/rates", "--trace Current",
			"--baseline HEAD~5", "--check --baseline HEAD~5", "--baseline HEAD~5 --json", "--history=3", "--history=3 --json",
			"--baseline 1234567890123456789012345678901234567890", "--changed-since HEAD", "--changed-since HEAD~5", "--changed-since HEAD~5 --json",
		} {
			run(append(strings.Fields(flags), clone), present, &strings.Builder{}, &strings.Builder{})

			if after := sumsOf(t, clone); !maps.Equal(after, before) {
				t.Errorf("golang-coupling %s in a clone with the filter %s left %d files, and there were %d", flags, filter, len(after), len(before))
				before = after
			}
		}
	}
}

func TestWhatAPartialCloneLacksIsToldOnceWithItsRemedy(t *testing.T) {
	t.Parallel()
	const remedy = "; fetch what is missing with `git fetch --refetch --no-filter`, or with `git -c fetch.negotiationAlgorithm=noop fetch --no-filter --depth=2147483647` where git is older than 2.36, or leave out `filter` and `sparse-checkout` in the checkout of a GitHub workflow"
	repository := changingShop(t)
	for filter, lacks := range map[string]string{"blob:none": "files to read (1 of 3)", "tree:0": "lists of the files in directories (at least 1)"} {
		clone := partialClone(t, repository, filter)
		reason := "the repository is a partial clone that lacks " + lacks

		for _, flag := range []string{"--baseline", "--changed-since"} {
			var stdout, stderr strings.Builder
			status := run([]string{flag, "HEAD~5", clone}, present, &stdout, &stderr)
			if want := "golang-coupling: at the revision HEAD~5, " + reason + remedy + "\n"; status != 1 || stdout.Len() != 0 || stderr.String() != want {
				t.Errorf("with the filter %s, %s exited %d and wrote %q, want 1 and %q", filter, flag, status, stderr.String(), want)
			}
		}

		if filter == "tree:0" { // which commits changed the code is not known, so there is none to analyze
			var stdout, stderr strings.Builder
			status := run([]string{"--history=3", clone}, present, &stdout, &stderr)
			if said := stderr.String(); status != 1 || stdout.Len() != 0 || strings.Count(said, "\n") != 1 ||
				!strings.HasPrefix(said, "golang-coupling: the repository is a partial clone that lacks lists of the files in directories (at least ") ||
				!strings.HasSuffix(said, ")"+remedy+"\n") {
				t.Errorf("with the filter %s, --history exited %d and wrote %q, want 1 and that the lists are missing, with the remedy", filter, status, said)
			}
			continue
		}
		series := succeed(t, "--history=3", clone)
		for want, times := range map[string]int{
			": " + reason + "\n": 2,
			"2 commits could not be analyzed because the repository is a partial clone that lacks what they need" + remedy + ".": 1,
			"git failed": 0,
		} {
			if got := strings.Count(series, want); got != times {
				t.Errorf("with the filter %s, --history says %q %d times, want %d:\n%s", filter, want, got, times, series)
			}
		}
	}
}

func TestASeriesOfWhichAPartialCloneLacksEveryCommitEndsWithTheRemedy(t *testing.T) {
	t.Parallel()
	repository := changingShop(t)
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, repository, "config", "uploadpack.allowFilter", "true")
	git(t, repository, "clone", "--quiet", "--no-local", "--no-checkout", "--filter=blob:none", repository, clone)

	var stdout, stderr strings.Builder
	status := run([]string{"--history=2", clone}, present, &stdout, &stderr)

	if said := stderr.String(); status != 1 || !strings.HasPrefix(said, "golang-coupling: none of the commits of the window could be analyzed; at the last one, ") ||
		!strings.HasSuffix(said, " in the checkout of a GitHub workflow\n") {
		t.Errorf("the command exited %d and wrote %q, want 1 and the remedy at the end", status, said)
	}
}
