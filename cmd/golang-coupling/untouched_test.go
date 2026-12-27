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

	"github.com/spf13/pflag"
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

// readings are command lines that have between them every flag, each with the line that it reads the repository as: a line that
// is there as itself is run on each form of the index, and TestEachFlagReadsTheRepositoryAsTheLineThatIsNamedForIt holds the
// others to theirs. FILE is one that may be written, CONFIG a configuration, RULES a file of declared rules, and BASE another working tree of the clone, with the commit
// before the last, whose index is in the same directory of git.
var readings = []struct{ flags, as string }{
	{"", ""},
	{"--baseline HEAD~1", "--baseline HEAD~1"},
	{"--baseline HEAD~1 --baseline-tree BASE", "--baseline HEAD~1 --baseline-tree BASE"},
	{"--history=3", "--history=3"},
	{"--changed-since HEAD~1", "--changed-since HEAD~1"},
	{"--web --no-open --port PORT", "--web --no-open --port PORT"},
	{"--agent --focus cmd/shop", "--agent --focus cmd/shop"}, // which asks for the files of the owners that a sparse checkout leaves out

	{"--summary --blind-spots", ""},
	{"--json --output FILE", ""},
	{"--all --config CONFIG", ""},
	{"--git-months 6 --max-deps 1 --max-dependents 1", ""},
	{"--no-git", ""},
	{"--check --min-grade F --max-critical 9 --fail-on critical", ""},
	{"--impact cmd/shop --max-depth 1", ""},
	{"--trace Port", ""},
	{"--ai", ""},
	{"--hotspots --verbose", ""},
	{"--deps", ""},
	{"--help", ""},
	{"--version", ""},
	{"--check --baseline HEAD~1", "--baseline HEAD~1"},
	{"--agent --changed-since HEAD~1", "--changed-since HEAD~1"},
	{"--changed-since HEAD~1 --context RULES", "--changed-since HEAD~1"},
}

// linesOf are the command lines that are run on each form of the index.
func linesOf() (own []string) {
	for _, each := range readings {
		if each.as == each.flags {
			own = append(own, each.flags)
		}
	}
	return own
}

// wantUntouchedBy runs a line of the readings on a clone, and wants the directory of git as it was.
func wantUntouchedBy(t *testing.T, clone, line string) {
	t.Helper()
	written := filepath.Join(t.TempDir(), "written")
	configuration := filepath.Join(clone, "configuration.toml") // in the repository, as where another is git is asked for that one too
	write(t, configuration, "")
	declared := filepath.Join(clone, "rules.toml")
	write(t, declared, "version = 1\n")
	base := filepath.Join(t.TempDir(), "base")
	if strings.Contains(line, "BASE") {
		git(t, clone, "worktree", "add", "--quiet", "--detach", base, "HEAD~1")
		git(t, base, "sparse-checkout", "disable") // it is sparse as the clone, which may have a file that the rules leave out
	}
	wantUntouched(t, filepath.Join(clone, ".git"), "golang-coupling "+line, func() {
		var args []string
		for _, each := range strings.Fields(line) {
			switch each {
			case "FILE":
				each = written
			case "CONFIG":
				each = configuration
			case "RULES":
				each = declared
			case "BASE":
				each = base
			case "PORT":
				each = freePort(t)
			}
			args = append(args, each)
		}
		args = append(args, clone)
		if slices.Contains(args, "--web") {
			served := serving(t, exec.Command(built(t), args...))
			served.get(t, "/api/panel")
			historyOf(t, served) // it reads the past too, and stays until the end of the test, so it is to ask git for nothing more
			return
		}
		var stderr strings.Builder
		if run(args, present, &strings.Builder{}, &stderr); stderr.Len() != 0 {
			t.Errorf("golang-coupling %s said %q", line, stderr.String())
		}
	})
}

// sparseIndexOf is a clone whose index has directories in place of their files.
func sparseIndexOf(t *testing.T) string {
	t.Helper()
	clone := sparseShop(t)
	git(t, clone, "sparse-checkout", "init", "--cone", "--sparse-index")
	git(t, clone, "sparse-checkout", "set", "cmd")
	commitPort(t, clone)
	if index, err := os.ReadFile(filepath.Join(clone, ".git", "index")); err != nil || !strings.Contains(string(index), "sdir") {
		t.Fatalf("the index has every file (error %v)", err)
	}
	return clone
}

func stagePort(t *testing.T, clone, port string) {
	t.Helper()
	write(t, filepath.Join(clone, "cmd", "shop", "main.go"), "package main\n\nvar Port = "+port+"\n\nfunc main() {}\n")
	git(t, clone, "add", "cmd")
}

func commitPort(t *testing.T, clone string) {
	t.Helper()
	stagePort(t, clone, "81")
	git(t, clone, "commit", "--quiet", "--message", "another port")
}

// Where the index of a sparse checkout has directories in place of their files, git writes or renews their lists among the
// objects as it reads the index. Where it is in two parts, git renews the date of the shared one. On the form that has the most
// to tell, every flag is run by the test after this one.
func TestNoFlagTouchesTheDirectoryOfGitWhateverTheFormOfTheIndex(t *testing.T) {
	t.Parallel()
	for name, prepared := range map[string]func(t *testing.T) string{
		"a sparse index": sparseIndexOf,
		"a sparse index and a staged file": func(t *testing.T) string {
			clone := sparseIndexOf(t)
			stagePort(t, clone, "82")
			return clone
		},
		"every file in the index, which would be sparse when git writes it": func(t *testing.T) string {
			clone := sparseShop(t)
			git(t, clone, "sparse-checkout", "init", "--cone", "--no-sparse-index")
			git(t, clone, "sparse-checkout", "set", "cmd")
			commitPort(t, clone)
			stagePort(t, clone, "82")
			git(t, clone, "config", "--worktree", "index.sparse", "true")
			return clone
		},
		"an index in two parts": func(t *testing.T) string {
			clone := checkoutOf(t, sparseShop(t))
			commitPort(t, clone)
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
			for _, line := range linesOf() {
				wantUntouchedBy(t, clone, line)
			}
		})
	}
}

// Git itself writes down the commands that it is given. A flag that gives it only commands that a named line gives it too reads
// the index as that line does, whatever its form, since the arguments of a command alone choose the index that it gets. One
// that gives it another command has to be run on each form.
func TestEachFlagReadsTheRepositoryAsTheLineThatIsNamedForIt(t *testing.T) {
	_, flags := newRequest(present)
	isIn := map[string]bool{}
	for _, each := range readings {
		for _, word := range strings.Fields(each.flags) {
			name, _, _ := strings.Cut(word, "=")
			isIn[name] = true
		}
	}
	flags.VisitAll(func(flag *pflag.Flag) {
		if !isIn["--"+flag.Name] {
			t.Errorf("no line of the readings has --%s: add one, as itself when it asks git for what no other does", flag.Name)
		}
	})
	clone := sparseIndexOf(t)
	stagePort(t, clone, "82")
	write(t, filepath.Join(clone, "internal", "rates", "now.go"), "package rates\n\nvar Current = 1\n") // which the rules leave out
	trace := filepath.Join(t.TempDir(), "trace")
	t.Setenv("GIT_TRACE", trace)
	asked := map[string][]string{}
	for _, each := range readings {
		if err := os.WriteFile(trace, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		wantUntouchedBy(t, clone, each.flags)
		asked[each.flags] = commandsIn(t, trace)
	}
	for _, line := range linesOf() {
		if len(asked[line]) == 0 {
			t.Errorf("golang-coupling %s gave git no command, so nothing can be compared with it", line)
		}
	}
	for _, each := range readings {
		others := slices.DeleteFunc(slices.Clone(asked[each.flags]), func(command string) bool { return slices.Contains(asked[each.as], command) })
		if len(others) > 0 {
			t.Errorf("golang-coupling %s asks git for what %q does not, so it reads as itself or as another line:\n%s", each.flags, each.as, strings.Join(others, "\n"))
		}
	}
}

// commandsIn are the commands that git wrote in its trace, without the time and the place in its sources.
func commandsIn(t *testing.T, trace string) (commands []string) {
	t.Helper()
	text, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(text)) {
		if _, command, isOne := strings.Cut(line, " trace: "); isOne {
			commands = append(commands, strings.TrimSpace(command))
		}
	}
	return commands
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
