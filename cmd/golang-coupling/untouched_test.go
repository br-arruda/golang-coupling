package main

import (
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// datesOf has the date of each file of the directory, once they are all given the same old one.
func datesOf(t *testing.T, directory string, areMadeOld bool) map[string]time.Time {
	t.Helper()
	old := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	dates := map[string]time.Time{}
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if areMadeOld {
			if err := os.Chtimes(path, old, old); err != nil {
				return err
			}
		}
		info, err := os.Stat(path)
		if err == nil {
			dates[path] = info.ModTime()
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return dates
}

// wantUntouched does something, and wants each file of the directory of git with the content and the date that it had, and no
// other file.
func wantUntouched(t *testing.T, gitDirectory, what string, do func()) {
	t.Helper()
	dates, sums := datesOf(t, gitDirectory, true), sumsOf(t, gitDirectory)
	do()
	datesAfter, sumsAfter := datesOf(t, gitDirectory, false), sumsOf(t, gitDirectory)
	var touched []string
	for path, date := range datesAfter {
		if before, was := dates[path]; !was || !date.Equal(before) || sums[path] != sumsAfter[path] {
			touched = append(touched, strings.TrimPrefix(path, gitDirectory))
		}
	}
	if slices.Sort(touched); len(touched) != 0 || !maps.Equal(sums, sumsAfter) {
		t.Errorf("%s left %d files under the directory of git, which had %d; new, or with another date or content: %q", what, len(sumsAfter), len(sums), touched)
	}
}

// Where the index of a sparse checkout has directories in place of their files, git writes or renews their lists among the
// objects as it reads the index. Where it is in two parts, git renews the date of the shared one.
func TestNoFlagTouchesTheDirectoryOfGitWhateverTheFormOfTheIndex(t *testing.T) {
	t.Parallel()
	stage := func(t *testing.T, clone, port string) {
		write(t, filepath.Join(clone, "cmd", "shop", "main.go"), "package main\n\nvar Port = "+port+"\n\nfunc main() {}\n")
		git(t, clone, "add", "cmd")
	}
	commit := func(t *testing.T, clone string) {
		stage(t, clone, "81")
		git(t, clone, "commit", "--quiet", "--message", "another port")
	}
	sparse := func(t *testing.T) string {
		clone := sparseShop(t)
		git(t, clone, "sparse-checkout", "init", "--cone", "--sparse-index")
		git(t, clone, "sparse-checkout", "set", "cmd")
		commit(t, clone)
		if index, err := os.ReadFile(filepath.Join(clone, ".git", "index")); err != nil || !strings.Contains(string(index), "sdir") {
			t.Fatalf("the index has every file (error %v)", err)
		}
		return clone
	}
	binary := built(t)
	const whole = "a sparse index, a staged file and one that the rules leave out"
	for name, prepared := range map[string]func(t *testing.T) string{
		"a sparse index": sparse,
		"a sparse index and a staged file": func(t *testing.T) string {
			clone := sparse(t)
			stage(t, clone, "82")
			return clone
		},
		whole: func(t *testing.T) string {
			clone := sparse(t)
			stage(t, clone, "82")
			write(t, filepath.Join(clone, "internal", "rates", "now.go"), "package rates\n\nvar Current = 1\n")
			return clone
		},
		"every file in the index, which would be sparse when git writes it": func(t *testing.T) string {
			clone := sparseShop(t)
			git(t, clone, "sparse-checkout", "init", "--cone", "--no-sparse-index")
			git(t, clone, "sparse-checkout", "set", "cmd")
			commit(t, clone)
			stage(t, clone, "82")
			git(t, clone, "config", "--worktree", "index.sparse", "true")
			return clone
		},
		"an index in two parts": func(t *testing.T) string {
			clone := checkoutOf(t, sparseShop(t))
			commit(t, clone)
			git(t, clone, "update-index", "--split-index")
			write(t, filepath.Join(clone, "internal", "rates", "now.go"), "package rates\n\nvar Current = 1\n")
			git(t, clone, "-c", "splitIndex.maxPercentChange=100", "add", "--all")
			if index, err := os.ReadFile(filepath.Join(clone, ".git", "index")); err != nil || !strings.Contains(string(index), "link\x00") {
				t.Fatalf("the index is in one part (error %v)", err)
			}
			return clone
		},
	} {
		t.Run(name, func(t *testing.T) {
			clone := prepared(t)
			asks := []string{"", "--baseline HEAD~1", "--history=3", "--changed-since HEAD~1"} // each asks git for what no other does
			if name == whole {
				asks = append(asks, "--summary", "--json", "--check", "--ai", "--hotspots", "--deps", "--impact cmd/shop", "--trace Port",
					"--baseline HEAD", "--check --baseline HEAD~1", "--changed-since HEAD")
			}
			for _, flags := range asks {
				wantUntouched(t, filepath.Join(clone, ".git"), "golang-coupling "+flags, func() {
					var stderr strings.Builder
					if run(append(strings.Fields(flags), clone), present, &strings.Builder{}, &stderr); stderr.Len() != 0 {
						t.Errorf("golang-coupling %s said %q", flags, stderr.String())
					}
				})
			}
			wantUntouched(t, filepath.Join(clone, ".git"), "golang-coupling --web", func() {
				serving(t, exec.Command(binary, "--web", "--no-open", "--port", freePort(t), clone)).get(t, "/api/panel")
			})
		})
	}
}

func TestAnIndexThatCannotBeReadIsTheReasonThatIsToldWithWhatToDo(t *testing.T) {
	t.Parallel()
	clone := sparseShop(t)
	git(t, clone, "sparse-checkout", "init", "--cone", "--sparse-index")
	git(t, clone, "sparse-checkout", "set", "cmd")
	file := filepath.Join(clone, ".git", "index")
	index, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	write(t, file, "DIRC\x00\x00\x00\x05"+string(index[8:]))
	const reason = "the index of the repository has a form that is not known here, so it is damaged or of a newer git"
	const remedy = "; see what `git status` says of it and, where it reads it, install a newer golang-coupling"

	for _, flags := range []string{"--summary", "", "--json"} {
		printed := succeed(t, append(strings.Fields(flags), clone)...)
		if !strings.Contains(printed, "The history was not read because "+reason+", so ") || !strings.Contains(printed, remedy+".") || strings.Contains(printed, "git failed") {
			t.Errorf("golang-coupling %s printed\n%s\nwant that the index is why, with what to do", flags, printed)
		}
	}
	for _, flag := range []string{"--changed-since", "--baseline"} {
		var stdout, stderr strings.Builder
		status := run([]string{flag, "HEAD", clone}, present, &stdout, &stderr)
		if want := "golang-coupling: at the revision HEAD, " + reason + remedy + "\n"; status != 1 || stdout.Len() != 0 || stderr.String() != want {
			t.Errorf("golang-coupling %s HEAD exited %d, printed %q and said %q; want 1, nothing and %q", flag, status, stdout.String(), stderr.String(), want)
		}
	}
}
