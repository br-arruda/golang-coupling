package analysis_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
)

func TestTheAnalysisOfARevisionAsksGitForNothingOfThePastThatTheOneOfNowRead(t *testing.T) {
	// Others write a variable that a commit changed, and there are files that commits changed together: all that is read of the past.
	repository := shopThatChanged(t)
	rates := filepath.Join(repository, "services", "shop", "internal", "rates", "now.go")
	write(t, rates, "package rates\n\nvar Current int64\n")
	commitChange(t, repository, rates)
	options := analysis.Options{Path: filepath.Join(repository, "services", "shop"), Present: present}
	now := run(t, options)
	revision, err := analysis.RevisionOf(options, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	want := runAt(t, options, "HEAD")
	if len(want.Report.Issues) != 1 || want.Report.Issues[0].Kind != balance.HiddenCoupling || !strings.Contains(learnedOf(want), "Altered:[Current]") {
		t.Fatalf("the analysis is\n%s\nwant a hidden coupling, and a change of a variable that others write", learnedOf(want))
	}
	for name, analyze := range map[string]func(directory string) (*analysis.Analysis, error){
		"for a comparison": func(directory string) (*analysis.Analysis, error) { return revision.Run(directory, now) },
		"for a review": func(directory string) (*analysis.Analysis, error) {
			_, then, err := revision.Review(directory, now)
			return then, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			trace := filepath.Join(t.TempDir(), "trace")
			t.Setenv("GIT_TRACE", trace)

			then, err := analyze(realDirectory(t))

			if err != nil {
				t.Fatal(err)
			}
			told, err := os.ReadFile(trace)
			if err != nil {
				t.Fatal(err)
			}
			asked := commandsOf(string(told))
			listing := slices.IndexFunc(asked, func(command string) bool { return strings.HasPrefix(command, "built-in: git rev-list ") })
			// The commit with no parent is looked at, for the edge of a shallow clone.
			if listing < 0 || !slices.Equal(asked[listing+1:], []string{"built-in: git cat-file --batch"}) {
				t.Errorf("git was asked, after the list of the commits, for more than one thing:\n%s", told)
			}
			if got, want := learnedOf(then), learnedOf(want); got != want {
				t.Errorf("the analysis is\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// commandsOf are the commands that git ran, by the trace that it wrote. Git for Windows writes another line for each of them, with
// the directory that it is installed in.
func commandsOf(trace string) (commands []string) {
	for line := range strings.Lines(trace) {
		if _, command, isOne := strings.Cut(line, " trace: "); isOne && !strings.HasPrefix(command, "resolved executable dir: ") {
			commands = append(commands, strings.TrimSpace(command))
		}
	}
	return commands
}

func TestTheCommandsOfATraceAreTheSameOnEverySystem(t *testing.T) {
	const listing, reading = "08:35:51.722608 git.c:506               trace: built-in: git rev-list HEAD --\n", "08:35:51.722608 git.c:506               trace: built-in: git cat-file --batch\n"
	const starting = "08:35:51.800000 run-command.c:674       trace: run_command: git fetch\n"
	const installed = "08:35:51.695805 exec-cmd.c:266          trace: resolved executable dir: C:/Program Files/Git/ucrt64/bin\n"
	for system, trace := range map[string]string{"Linux": listing + reading + starting, "Windows": installed + listing + installed + reading + starting} {
		if got, want := commandsOf(trace), []string{"built-in: git rev-list HEAD --", "built-in: git cat-file --batch", "run_command: git fetch"}; !slices.Equal(got, want) {
			t.Errorf("on %s, the commands are %q, want %q", system, got, want)
		}
	}
}

// learnedOf tells the issues, and what the history says of each package.
func learnedOf(of *analysis.Analysis) string {
	var all strings.Builder
	for _, each := range of.Report.Issues {
		all.WriteString(each.Description + "\n")
	}
	for _, each := range of.Project.Packages() {
		traits, _ := of.Project.Traits(each)
		_, _ = fmt.Fprintf(&all, "%s: %+v, %+v\n", each.ImportPath, traits.Volatility, traits.Used)
	}
	return all.String()
}

// Go passes over a directory named testdata, but for a package that an import names. Which commits count for it, and which are
// wide only with it, is another at each of two moments with another such import, and what git told of the commits is the same.
func TestTheHistoryOfARevisionIsThatOfThePackagesThatItHad(t *testing.T) {
	t.Parallel()
	const alone, importing = "package a\n\nvar A int\n", "package a\n\nimport \"example.com/shop/testdata/kit\"\n\nvar A = kit.Limit\n"
	for name, test := range map[string]struct {
		then, now     string
		counted, wide int
	}{
		"a package now, and none then": {alone, importing, 5, 0},
		"a package then, and none now": {importing, alone, 4, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"go.mod": goModOfShop, "a/a.go": test.then, "testdata/kit/kit.go": "package kit\n\nvar Limit = 1\n"}
			for at := range churn.MaxDirectories - 1 {
				files[fmt.Sprintf("d%d/d.go", at)] = fmt.Sprintf("package d%d\n", at)
			}
			root := repositoryOf(t, files)
			commit := func(files map[string]string) {
				for file, text := range files {
					write(t, filepath.Join(root, filepath.FromSlash(file)), text)
				}
				git(t, root, "add", "--all")
				git(t, root, "commit", "--quiet", "--message", "a change")
			}
			for at := range 3 {
				commit(map[string]string{"testdata/kit/kit.go": fmt.Sprintf("package kit\n\nvar Limit = %d\n", at+2), "d0/d.go": fmt.Sprintf("package d0\n\nvar D = %d\n", at)})
			}
			commit(map[string]string{"d1/d.go": "package d1\n\nvar D = 1\n"})
			commit(map[string]string{"a/a.go": test.now})
			options := analysis.Options{Path: root, Present: present}
			revision, err := analysis.RevisionOf(options, "HEAD~1")
			if err != nil {
				t.Fatal(err)
			}
			want := runAt(t, options, "HEAD~1")

			got, err := revision.Run(realDirectory(t), run(t, options))

			if err != nil {
				t.Fatal(err)
			}
			if learnedOf(got) != learnedOf(want) || got.History != want.History {
				t.Errorf("the analysis is\n%s%+v\nwant\n%s%+v", learnedOf(got), got.History, learnedOf(want), want.History)
			}
			if got.History.Counted != test.counted || got.History.Wide != test.wide {
				t.Errorf("the history is %+v, want %d commits that count and %d wide", got.History, test.counted, test.wide)
			}
		})
	}
}
