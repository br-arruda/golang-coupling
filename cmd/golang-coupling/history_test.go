package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTheHistoryOfTheWindowReachesTheSummaryAndTheDocument(t *testing.T) {
	root := projectOf(t, shop)
	git(t, root, "init", "--quiet", "--initial-branch=main")
	content := shop["internal/rates/now.go"]
	for range 26 {
		content += "// one more line\n"
		write(t, filepath.Join(root, "internal", "rates", "now.go"), content)
		git(t, root, "add", "--all")
		git(t, root, "commit", "--quiet", "--message", "a change")
	}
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
          "is_cut": false
        }`
	if printed := succeed(t, "--json", root); !strings.Contains(printed, inDocument) {
		t.Errorf("golang-coupling --json printed\n%s\nwant it to contain\n%s", printed, inDocument)
	}
}

// git runs a command of git, which this test needs on the machine, three months before the present. No variable of git
// reaches it: a hook sets those that name the repository of the person.
func git(t *testing.T, directory string, arguments ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{
		"-c", "user.name=Someone", "-c", "user.email=someone@example.com", "-c", "commit.gpgSign=false", "-c", "core.hooksPath=",
	}, arguments...)...)
	command.Dir = directory
	date := present.AddDate(0, -3, 0).Format(time.RFC3339)
	command.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool { return strings.HasPrefix(variable, "GIT_") })
	command.Env = append(command.Env, "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("this test needs git: git %v: %v\n%s", arguments, err, output)
	}
}
