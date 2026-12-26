package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/gittest"
)

func TestTheHistoryOfTheWindowReachesTheSummaryAndTheDocument(t *testing.T) {
	t.Parallel()
	root := changingShop(t)
	const volatile, stable = "Volatility: Low 0% / Medium 0% / High 100%", "Volatility: Low 100% / Medium 0% / High 0%"
	for _, test := range []struct {
		args []string
		want string
	}{
		{nil, volatile},
		{[]string{"--git-months", "2"}, stable},
		{[]string{"--git-months=4"}, volatile},
	} {
		if printed := succeed(t, append(test.args, "--summary", root)...); !strings.Contains(printed, test.want) {
			t.Errorf("golang-coupling %v printed\n%s\nwant it to contain %q", test.args, printed, test.want)
		}
	}
	const inDocument = `"basis": "History",
        "history": {
          "commits": 26,
          "days": 1,
          "wide_commits": 0,
          "commits_changing_what_others_use": 25,
          "is_cut": false
        }`
	const read = `
  "history": {
    "was_read": true,
    "months": 6,
    "is_cut": false,
    "counted_commits": 26,
    "wide_commits": 0
  },`
	printed := succeed(t, "--json", root)
	for _, want := range []string{read, inDocument} {
		if !strings.Contains(printed, want) {
			t.Errorf("golang-coupling --json printed\n%s\nwant it to contain\n%s", printed, want)
		}
	}
}

// shopWithPairs is a project with a history in which a file changed in three commits together with each of so many others.
func shopWithPairs(t *testing.T, pairs int) string {
	t.Helper()
	root := t.TempDir()
	gittest.Init(t, root)
	var commits []gittest.Commit
	for commit := range 3 {
		line := fmt.Sprintf("\n// change %d\n", commit)
		files := maps.Clone(shop)
		files["internal/rates/now.go"] += line
		for page := range pairs {
			files[fmt.Sprintf("internal/web/page%02d.go", page)] = "package web\n" + line
		}
		commits = append(commits, gittest.Commit{At: present.AddDate(0, -3, 0), Files: files})
	}
	gittest.Import(t, root, commits...)
	git(t, root, "reset", "--quiet", "--hard")
	return root
}

func TestTheFilesThatChangedTogetherReachEachOutputThatTellsThem(t *testing.T) {
	const pages = 11 // one more than the report shows when not all are asked for
	root := shopWithPairs(t, pages)
	for _, test := range []struct {
		args  []string
		shown int
	}{{nil, 10}, {[]string{"--all"}, pages}} {
		printed := succeed(t, append(test.args, root)...)

		_, together, _ := strings.Cut(printed, "\n### Files That Changed Together\n")
		for _, want := range []string{
			fmt.Sprintf("\n%d of %d pairs ", test.shown, pages),
			"\n| `internal/rates/now.go` | `internal/web/page00.go` | 3 | 100% |\n",
		} {
			if !strings.Contains(together, want) {
				t.Errorf("golang-coupling %v printed\n%s\nwant %q under the files that changed together", test.args, printed, want)
			}
		}
	}
	const inDocument = `"temporal_couplings": [
    {
      "file_a": "internal/rates/now.go",
      "file_b": "internal/web/page00.go",
      "co_change_count": 3,
      "coupling_ratio": 1,
      "is_strong": true
    },`
	const forAgent = `
Temporal Coupling (implicit dependencies):
  Evidence of the history for a person or an agent to look into, and no finding.
  internal/rates/now.go ↔ internal/web/page00.go (3 co-changes, 100% ratio)
`
	if printed := succeed(t, "--ai", root); !strings.Contains(printed, forAgent) || !strings.Contains(printed, "\n  ... and 6 more pairs\n") {
		t.Errorf("golang-coupling --ai printed\n%s\nwant it to contain\n%s\nand to count the pairs beyond the fifth", printed, forAgent)
	}
	if printed := succeed(t, "--json", root); !strings.Contains(printed, inDocument) {
		t.Errorf("golang-coupling --json printed\n%s\nwant it to contain\n%s", printed, inDocument)
	}
}

// projectThatChanged makes a repository with these files and 26 commits, three months before the present, each of which gives the
// file another number in this text. It gives the names of the commits too.
func projectThatChanged(t *testing.T, files map[string]string, file, text string) (root string, commits []string) {
	t.Helper()
	root = t.TempDir()
	gittest.Init(t, root)
	var all []gittest.Commit
	for number := range 26 {
		each := gittest.Commit{At: present.AddDate(0, -3, 0), Files: map[string]string{}}
		if number == 0 {
			maps.Copy(each.Files, files)
		}
		each.Files[file] = fmt.Sprintf(text, number)
		all = append(all, each)
	}
	commits = gittest.Import(t, root, all...)
	git(t, root, "reset", "--quiet", "--hard")
	return root, commits
}

// changingShop is a project whose history has 26 commits to the variable that the other package writes, three months before
// the present.
func changingShop(t *testing.T) string {
	t.Helper()
	return copyOfOne(t, "changing shop", func() string {
		root, _ := projectThatChanged(t, shop, "internal/rates/now.go", "package rates\n\nvar Current = %d\n")
		return root
	})
}

// git gives what a command of git writes, which these tests need on the machine, three months before the present. No
// variable of git reaches it: a hook sets those that name the repository of the person.
func git(t *testing.T, directory string, arguments ...string) string {
	t.Helper()
	return gitAt(t, directory, present.AddDate(0, -3, 0), arguments...)
}

// gitAt is git at another moment.
func gitAt(t *testing.T, directory string, at time.Time, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{
		"-c", "user.name=Someone", "-c", "user.email=someone@example.com", "-c", "commit.gpgSign=false", "-c", "tag.gpgSign=false",
		"-c", "core.hooksPath=", "-c", "core.excludesFile=",
		// Git starts none of these, which go on after the command ends and change the files of the repository under the test:
		// the maintenance after a commit, its name before git 2.29, and the daemon that watches the files. A git before
		// 2.36 takes "false" for the name of a program, and then puts an index in two parts together.
		"-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "core.fsmonitor=",
		// What is written is not awaited on the disk, as git does on Windows for each object.
		"-c", "core.fsync=none",
	}, arguments...)...)
	command.Dir = directory
	date := at.Format(time.RFC3339)
	command.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool { return strings.HasPrefix(variable, "GIT_") })
	command.Env = append(command.Env, "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("this test needs git: git %v: %v\n%s", arguments, err, output)
	}
	return string(output)
}

func TestTheHistoryIsNotReadForWhatShowsNothingOfIt(t *testing.T) {
	for _, test := range []struct {
		args     []string
		isUnread bool
	}{
		{[]string{"--trace", "New"}, true}, {[]string{"--deps"}, true}, {[]string{"--deps", "--json"}, true},
		{nil, false}, {[]string{"--json"}, false}, {[]string{"--impact", "store"}, false}, {[]string{"--no-git"}, true},
	} {
		asked, flags := newRequest(present)

		if err := asked.read(flags, test.args); err != nil || asked.analysis.WithoutHistory != test.isUnread {
			t.Errorf("golang-coupling %v goes without the history: %t (error %v), want %t", test.args, asked.analysis.WithoutHistory, err, test.isUnread)
		}
	}
}
