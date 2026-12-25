package analysis_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// present is the moment at which the tests read a history, whatever the clock of the machine says.
var present = time.Date(2026, time.August, 31, 12, 0, 0, 0, time.UTC)

func TestAPackageIsFoundInTheHistoryWhereverItsModuleIsAlsoThroughALink(t *testing.T) {
	for name, test := range map[string]struct {
		module           string
		throughLink      bool
		commitsOfPricing int
	}{
		"the module at the root of the repository":  {".", false, 3},
		"the module below the root":                 {"services/shop", false, 2},
		"the module at the root, through a link":    {".", true, 3},
		"the module below the root, through a link": {"services/shop", true, 2},
	} {
		t.Run(name, func(t *testing.T) {
			repository := t.TempDir()
			git(t, repository, "init", "--quiet", "--initial-branch=main")
			below := filepath.Join(repository, filepath.FromSlash(test.module))
			commitChange(t, repository, filepath.Join(below, "main.go"), filepath.Join(below, "pricing", "rules.go"))
			commitChange(t, repository, filepath.Join(below, "pricing", "rules.go"))
			commitChange(t, repository, filepath.Join(repository, "pricing", "of_another_module.go"))
			given := repository
			if test.throughLink {
				given = linkTo(t, repository)
			}
			analyzed := filepath.Join(given, filepath.FromSlash(test.module))
			write(t, filepath.Join(below, ".coupling.toml"), "[subdomains]\ncore = ['pricing']\n")
			project := projectIn(t, analyzed, ".", "pricing", "quiet")
			history, err := churn.Read(analyzed, churn.DefaultMonths, present)
			if err != nil {
				t.Fatal(err)
			}

			analysis.DescribeVolatility(project, load(t, analyzed), history, nil)

			wantTraits(t, project, analyzed, ".", false, coupling.VolatilityEvidence{HistoryRead: true, Commits: 1, Days: 1})
			wantTraits(t, project, analyzed, "pricing", false, coupling.VolatilityEvidence{Subdomain: coupling.Core, HistoryRead: true, Commits: test.commitsOfPricing, Days: 1})
			wantTraits(t, project, analyzed, "quiet", false, coupling.VolatilityEvidence{HistoryRead: true})
			if traits, _ := project.Traits(packageOf("quiet")); traits.Volatility.Volatility() != coupling.LowVolatility {
				t.Errorf("a package that no commit changed is %s, want Low", traits.Volatility.Volatility())
			}
		})
	}
}

// git runs a command of git, which these tests need on the machine. No variable of git reaches it: a hook sets those
// that name the repository of the person.
func git(t *testing.T, directory string, arguments ...string) {
	t.Helper()
	gitAt(t, directory, present.AddDate(0, 0, -9), arguments...)
}

func gitAt(t *testing.T, directory string, at time.Time, arguments ...string) {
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
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("this test needs git: git %v: %v\n%s", arguments, err, output)
	}
}

// commitChange makes one commit that adds a line to each of these files.
func commitChange(t *testing.T, repository string, files ...string) {
	t.Helper()
	commitChangeAt(t, repository, present.AddDate(0, 0, -9), files...)
}

func commitChangeAt(t *testing.T, repository string, at time.Time, files ...string) {
	t.Helper()
	for _, file := range files {
		before, err := os.ReadFile(file)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		write(t, file, string(before)+"// one more line\n")
	}
	git(t, repository, "add", "--all")
	gitAt(t, repository, at, "commit", "--quiet", "--message", "a change")
}

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func linkTo(t *testing.T, directory string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(directory, link); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}
	return link
}
