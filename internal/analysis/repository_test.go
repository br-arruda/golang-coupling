package analysis_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// present is the moment at which the tests read a history, whatever the clock of the machine says.
var present = time.Date(2026, time.August, 31, 12, 0, 0, 0, time.UTC)

func TestAPackageIsFoundInTheHistoryWhereverItsModuleIsAlsoThroughALink(t *testing.T) {
	t.Parallel()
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
			startRepository(t, repository)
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
			place, notThere := churn.Locate(analyzed)
			if notThere != nil {
				t.Fatal(notThere)
			}
			history, err := place.Read(churn.DefaultMonths, present, func(string) churn.Part { return churn.OfProduct })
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

// newRepository has the files that git gives to a new repository on this machine, by their paths, and nil for a directory.
var newRepository = sync.OnceValues(func() (map[string][]byte, error) {
	directory, err := os.MkdirTemp("", "new-repository-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(directory) }()
	command := exec.Command("git", "init", "--quiet", "--initial-branch=main", "--template=", directory)
	command.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool { return strings.HasPrefix(variable, "GIT_") })
	if output, err := command.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("this test needs git: git init: %w\n%s", err, output)
	}
	files := map[string][]byte{}
	return files, filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		inside, notInside := filepath.Rel(directory, path)
		if err := errors.Join(err, notInside); err != nil || entry.IsDir() {
			files[inside] = nil
			return err
		}
		files[inside], err = os.ReadFile(path)
		return err
	})
})

// startRepository does what git init does. Each test wants a repository or more, and to write its few files costs less than to
// start a program, which on Windows takes long.
func startRepository(t *testing.T, directory string) {
	t.Helper()
	files, err := newRepository()
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if content == nil {
			err = os.MkdirAll(filepath.Join(directory, name), 0o750)
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		write(t, filepath.Join(directory, name), string(content))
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

// commitChanges makes that number of commits as commitChange does.
func commitChanges(t *testing.T, repository string, number int, files ...string) {
	t.Helper()
	commitChangesAt(t, repository, slices.Repeat([]time.Time{present.AddDate(0, 0, -9)}, number), files...)
}

// commitChangesAt makes a commit at each of these moments, and each adds a line to each of these files. The first takes also
// what else there is to commit, as commitChangeAt does. One process of git writes all the others.
func commitChangesAt(t *testing.T, repository string, moments []time.Time, files ...string) {
	t.Helper()
	if len(moments) == 0 {
		return
	}
	commitChangeAt(t, repository, moments[0], files...)
	if len(moments) == 1 {
		return
	}
	contents := map[string]string{} // by the path from the root, with "/"
	for _, file := range files {
		content, err := os.ReadFile(file)
		inside, notInside := filepath.Rel(repository, file)
		if err := errors.Join(err, notInside); err != nil {
			t.Fatal(err)
		}
		contents[filepath.ToSlash(inside)] = string(content)
	}
	var commits strings.Builder
	for i, at := range moments[1:] {
		for name := range contents {
			contents[name] += "// one more line\n"
		}
		from := "" // the one before it in what is written here
		if i == 0 {
			from = "from refs/heads/main^0\n"
		}
		writeCommit(&commits, at, from, contents)
	}
	importCommits(t, repository, commits.String())
	git(t, repository, "reset", "--quiet", "--hard")
}

// daysBack are that number of days, from the present backward.
func daysBack(number int) []time.Time {
	var all []time.Time
	for day := range number {
		all = append(all, present.AddDate(0, 0, -day))
	}
	return all
}

// repositoryAfter is a repository with a commit of the first files, and one for each of the others, with the changes that
// commitFiles would make. One process of git writes them all.
func repositoryAfter(t *testing.T, first map[string]string, commits ...map[string]string) string {
	t.Helper()
	root := realDirectory(t)
	startRepository(t, root)
	var written strings.Builder
	has := map[string]string{}
	for _, files := range append([]map[string]string{first}, commits...) {
		before, given := maps.Clone(has), maps.Clone(files)
		var removed []string
		for name, content := range files {
			if has[name] = content; content == "" {
				delete(has, name)
				delete(given, name)
				removed = append(removed, name)
			}
		}
		if maps.Equal(before, has) {
			t.Fatalf("a commit changes nothing: %v", files)
		}
		writeCommit(&written, present.AddDate(0, 0, -9), "", given, removed...)
	}
	importCommits(t, root, written.String())
	git(t, root, "reset", "--quiet", "--hard")
	return root
}

// writeCommit adds a commit of the branch main with these files to what importCommits reads, which removes others.
func writeCommit(commits *strings.Builder, at time.Time, from string, files map[string]string, removed ...string) {
	fmt.Fprintf(commits, "commit refs/heads/main\ncommitter Someone <someone@example.com> %d +0000\ndata 8\na change\n%s", at.Unix(), from)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(commits, "M 100644 inline %s\ndata %d\n%s\n", name, len(files[name]), files[name])
	}
	for _, name := range removed {
		fmt.Fprintf(commits, "D %s\n", name)
	}
}

// importCommits puts these commits in the repository with one process of git, and leaves the files and the index as they were.
func importCommits(t *testing.T, repository, commits string) {
	t.Helper()
	// With no person of its own git asks the network for the name of the machine, and waits for the answer where there is none.
	// A small pack stays as it is: git would start another program to have its objects one by one.
	command := exec.Command("git", "-c", "user.name=Someone", "-c", "user.email=someone@example.com", "-c", "core.fsync=none", "-c", "fastimport.unpackLimit=1", "fast-import", "--quiet")
	command.Dir, command.Stdin = repository, strings.NewReader(commits)
	command.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool { return strings.HasPrefix(variable, "GIT_") })
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("this test needs git: git fast-import: %v\n%s", err, output)
	}
}

// inDirectories gives each case, by its name, a directory of one repository that has them all: an analysis of that repository
// tells of each case what one of the case alone tells, and starts the programs of one.
func inDirectories[T any](cases map[string]T) map[string]string {
	directories := map[string]string{}
	for i, name := range slices.Sorted(maps.Keys(cases)) {
		directories[name] = fmt.Sprintf("case%02d", i+1)
	}
	return directories
}

// below gives these files in a directory, whose modules have paths of their own there: example.com/shop is example.com/<directory>/shop.
func below(directory string, files map[string]string) map[string]string {
	paths := strings.NewReplacer("example.com/", "example.com/"+directory+"/", "ex.com/", "ex.com/"+directory+"/")
	moved := map[string]string{}
	for name, content := range files {
		moved[directory+"/"+name] = paths.Replace(content)
	}
	return moved
}

// became is what a case has at the revision, and what it has now in the place of it.
type became struct{ before, now map[string]string }

// repositoryOfCases is a repository with a commit of these files and one of what each case has at the revision, in its directory,
// but for what git ignores by this pattern: the name of a directory with "/" after it, or one of files. The working tree has then
// what each has now. With a commit for each, none is so wide that the history is not read.
func repositoryOfCases(t *testing.T, ignored string, files map[string]string, cases map[string]became) string {
	t.Helper()
	isIgnored := func(name string) bool {
		isOne, err := path.Match(ignored, path.Base(name))
		return err == nil && isOne || strings.HasSuffix(ignored, "/") && strings.Contains(name, "/"+ignored)
	}
	directories := slices.Sorted(maps.Keys(cases))
	var commits []map[string]string
	for _, directory := range directories {
		commit := below(directory, cases[directory].before)
		maps.DeleteFunc(commit, func(name, _ string) bool { return isIgnored(name) })
		commits = append(commits, commit)
	}
	repository := repositoryAfter(t, together(files, map[string]string{".gitignore": ignored + "\n"}), commits...)
	for _, directory := range directories {
		if err := os.RemoveAll(filepath.Join(repository, directory)); err != nil {
			t.Fatal(err)
		}
		for file, content := range below(directory, cases[directory].now) {
			write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
		}
	}
	return repository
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
