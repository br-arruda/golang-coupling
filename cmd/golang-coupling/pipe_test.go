package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// pipeAt makes a pipe in the place of a file, and gives its path. Nobody writes in it, so to open it waits for ever.
func pipeAt(t *testing.T, root, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no pipe among the files of a directory")
	}
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if output, err := exec.Command("mkfifo", file).CombinedOutput(); err != nil {
		t.Fatalf("this test needs mkfifo: %v: %s", err, output)
	}
	return file
}

// wantAnEnd runs the command and gives what it exits with and prints. When it waits for the pipe, the test fails, and the pipe is opened to
// write and closed, again and again, so that nothing waits after the test.
func wantAnEnd(t *testing.T, pipe string, args ...string) (code int, printed, said string) {
	t.Helper()
	var stdout, stderr strings.Builder
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		code = run(args, present, &stdout, &stderr)
	}()
	limit := time.After(20 * time.Second)
	for isLate := false; ; {
		select {
		case <-ended:
			if isLate {
				t.FailNow()
			}
			return code, stdout.String(), stderr.String()
		case <-limit:
			if !isLate {
				t.Errorf("golang-coupling %v waits for the pipe", args)
			}
			isLate, limit = true, time.After(10*time.Millisecond)
			if opened, err := os.OpenFile(pipe, os.O_RDWR, 0); err == nil {
				_ = opened.Close()
			}
		}
	}
}

// soundShop is a repository with nothing that fails a gate, so that what does is the pipe.
func soundShop(t *testing.T) string {
	t.Helper()
	root, _ := generatedShop(t)
	write(t, filepath.Join(root, "web", "web.go"), "package web\n\nimport \"ex.com/m/gen\"\n\nfunc Do() int { return gen.B }\n")
	git(t, root, "commit", "--quiet", "--all", "--message", "with no generated code")
	return root
}

// shopWithAPipe is a repository with a pipe that has the name of a Go file of a package.
func shopWithAPipe(t *testing.T) (root, pipe string) {
	t.Helper()
	root = soundShop(t)
	return root, pipeAt(t, root, "gen/zz.go")
}

// Go does not build a package with such a file, so its couplings are not known whole: what a file that does not parse does to the grade and
// to the gate, it does too.
func TestAPipeWithTheNameOfAGoFileIsToldInEveryOutputAndNotWaitedFor(t *testing.T) {
	t.Parallel()
	root, pipe := shopWithAPipe(t)
	const unread = "1 file (gen/zz.go) could not be read or parsed, so "
	for _, flags := range []string{
		"", "--no-git --summary", "--json", "--ai", "--hotspots", "--impact gen", "--trace B", "--deps", "--check", "--check --baseline HEAD", "--baseline HEAD", "--changed-since HEAD",
	} {
		code, printed, said := wantAnEnd(t, pipe, append(strings.Fields(flags), root)...)

		if wantsAFailure := strings.HasPrefix(flags, "--check"); (code != 0) != wantsAFailure || said != "" {
			t.Errorf("with %q the command exits with %d and says %s", flags, code, said)
		}
		if !strings.Contains(printed, unread) || strings.Contains(printed, "that git ignores: gen/zz.go") {
			t.Errorf("with %q the output does not tell the file:\n%s", flags, printed)
		}
	}
}

// Go opens none of the first ones, by their names, and waits for the others too. A test counts there as any other file.
func TestAPipeIsToldAsGoTakesAFileOfItsName(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		code int
		says string
	}{
		{"gen/zz_windows.go", 0, "1 file (gen/zz_windows.go) does not build for "},
		{"gen/_zz.go", 0, ""},
		{"gen/zz_windows_test.go", 0, ""},
		{"gen/zz_test.go", exitNotPassed, "1 file (gen/zz_test.go) could not be read or parsed"},
	} {
		root := soundShop(t)
		pipe := pipeAt(t, root, test.name)

		code, printed, said := wantAnEnd(t, pipe, "--check", "--baseline", "HEAD", root)

		if code != test.code || !strings.Contains(printed, test.says) {
			t.Errorf("with the pipe %s the gate exits with %d and prints\n%s%s\nwant %d and %q", test.name, code, printed, said, test.code, test.says)
		}
	}
}

func TestALinkToAPipeIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	root := soundShop(t)
	pipe := pipeAt(t, root, "elsewhere")
	if err := os.Symlink("../elsewhere", filepath.Join(root, "gen", "link.go")); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "gen/link.go")
	git(t, root, "commit", "--quiet", "--message", "a link")

	for _, flags := range []string{"--summary", "--history=1", "--baseline HEAD", "--changed-since HEAD~1"} {
		if code, printed, said := wantAnEnd(t, pipe, append(strings.Fields(flags), root)...); code != 0 || !strings.Contains(printed, "gen/link.go") && flags != "--history=1" {
			t.Errorf("with %s the command exits with %d and prints\n%s%s", flags, code, printed, said)
		}
	}
}

// What says of which modules the project is, and the configuration that the command finds by itself, end the command when they are pipes, as
// when they cannot be read.
func TestAPipeInThePlaceOfAFileThatTheCommandNeedsEndsItWithItsName(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"go.mod", ".coupling.toml", "coupling.toml"} {
		root := soundShop(t)
		if err := os.Remove(filepath.Join(root, ".coupling.toml")); err != nil {
			t.Fatal(err)
		}
		pipe := pipeAt(t, root, name)

		code, printed, said := wantAnEnd(t, pipe, root)

		if code != exitError || printed != "" || strings.Count(said, "\n") != 1 || !strings.Contains(said, name) || !strings.Contains(said, "is not a regular file") {
			t.Errorf("with the pipe %s the command exits with %d and prints\n%s%s\nwant %d and a line with the name", name, code, printed, said, exitError)
		}
	}
}

// The person who runs the command names it, as with --config <(...) in a shell, where something writes in the pipe.
func TestTheConfigurationThatThePersonNamesMayBeAPipe(t *testing.T) {
	t.Parallel()
	const declares = "[analysis]\nexclude = ['gen/zz.go']\n"
	root := soundShop(t)
	write(t, filepath.Join(root, "gen", "zz.go"), "package gen\n")
	write(t, filepath.Join(root, ".git", "info", "exclude"), "/other.toml\n") // git tells a file as new, and no pipe
	for _, flags := range []string{"--summary", "--json", "--check", "--baseline HEAD", "--changed-since HEAD", "--history=1"} {
		file := filepath.Join(root, "other.toml")
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		write(t, file, declares)
		args := append(strings.Fields(flags), "--config", file, root)
		wantCode, want, _ := wantAnEnd(t, file, args...)
		pipe := pipeAt(t, root, "other.toml")
		written := make(chan error, 1)
		go func() { written <- os.WriteFile(pipe, []byte(declares), 0) }() // it waits for the command to open the pipe

		code, printed, said := wantAnEnd(t, pipe, args...)

		if code != wantCode || printed != want || said != "" {
			t.Errorf("with %q and a pipe the command exits with %d and prints\n%s%s\nwant %d and what a file of the same content gives:\n%s", flags, code, printed, said, wantCode, want)
		}
		if opened, err := os.OpenFile(pipe, os.O_RDWR, 0); err == nil {
			defer func() { _ = opened.Close() }() // so that a pipe that the command did not open keeps nothing waiting
		}
		if err := <-written; err != nil {
			t.Error(err)
		}
	}
}

// Where only a document changed since the revision, the files are read once more to tell that nothing else did.
func TestAPipeIsNotWaitedForAsTheReviewLooksForWhatDidNotChange(t *testing.T) {
	t.Parallel()
	shop := func() string {
		root := soundShop(t)
		write(t, filepath.Join(root, "NOTES"), "a document\n")
		git(t, root, "add", "NOTES")
		git(t, root, "commit", "--quiet", "--message", "a document")
		return root
	}
	const ofRevision = "They are those of HEAD~1"
	if printed := succeed(t, "--changed-since", "HEAD~1", shop()); !strings.Contains(printed, ofRevision) {
		t.Fatalf("with no pipe the review is\n%s\nwant %q", printed, ofRevision)
	}

	named := shop()
	pipe := pipeAt(t, named, "other.toml")
	written := make(chan error, 1)
	go func() { written <- os.WriteFile(pipe, []byte("[analysis]\nexclude = []\n"), 0) }() // it waits for the command to open the pipe
	if code, printed, said := wantAnEnd(t, pipe, "--changed-since", "HEAD~1", "--config", pipe, named); code != 0 || strings.Contains(printed, ofRevision) {
		t.Errorf("with a configuration that is a pipe the command exits with %d and prints\n%s%s", code, printed, said)
	}
	if err := <-written; err != nil {
		t.Error(err)
	}

	hidden := shop()
	git(t, hidden, "update-index", "--assume-unchanged", "gen/kept.go") // so that git tells no change of it
	pipe = pipeAt(t, hidden, "gen/kept.go")
	if code, printed, said := wantAnEnd(t, pipe, "--changed-since", "HEAD~1", hidden); code != 0 || strings.Contains(printed, ofRevision) || !strings.Contains(printed, "(gen/kept.go) could not be read") {
		t.Errorf("with a pipe that git does not tell the command exits with %d and prints\n%s%s", code, printed, said)
	}
}

// Go waits for such a file, or refuses it, as it does one that does not parse: nobody knows of which modules the project is.
func TestAGateDoesNotPassWithAModuleFileThatIsAPipe(t *testing.T) {
	t.Parallel()
	sound := map[string]string{"app/a.go": "package app\n"}
	if printed := succeed(t, "--check", projectOf(t, writingShop(sound))); !strings.Contains(printed, "Grade: A ") {
		t.Fatalf("with no pipe the gate is\n%s\nwant an A", printed)
	}
	for _, name := range []string{"go.work", "store/go.mod"} { // app/b.go imports the package of the second
		root := repositoryOf(t, writingShop(sound))
		pipe := pipeAt(t, root, name)
		says := "1 go.mod or go.work file (" + name + ") could not be read, or is refused by Go, so "
		for _, flags := range []string{"", "--summary", "--json", "--check --min-grade F", "--check --baseline HEAD --fail-on critical"} {
			code, printed, said := wantAnEnd(t, pipe, append(strings.Fields(flags), root)...)

			if isGate := strings.HasPrefix(flags, "--check"); (code == exitNotPassed) != isGate || said != "" {
				t.Errorf("with the pipe %s and %q the command exits with %d and says %q", name, flags, code, said)
			}
			if !strings.Contains(printed, says) || !strings.Contains(printed, "1 go.mod or go.work file(s) could not be read, or are refused by Go: ") || !strings.Contains(printed, "grade capped at B") {
				t.Errorf("with the pipe %s, %q prints\n%s\nwant %q and a grade that it caps", name, flags, printed, says)
			}
		}
	}
}

// closedAt writes a module file that nobody may read, and gives its path.
func closedAt(t *testing.T, root, name string) string {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	write(t, file, "module example.com/closed\n")
	closeTo(t, file)
	return file
}

func TestAGateDoesNotPassWithAModuleFileOfTheBuildThatNobodyMayRead(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"go.work", "store/go.mod"} {
		root := repositoryOf(t, writingShop(map[string]string{"app/a.go": "package app\n"}))
		closedAt(t, root, name)

		says := "  - 1 go.mod or go.work file (" + name + ") could not be read, or is refused by Go, so "
		if reasons, printed := blocked(t, "--check", "--min-grade", "F", root); !strings.HasPrefix(reasons, says) || !strings.Contains(printed, "Grade: B ") {
			t.Errorf("with %s closed the gate prints\n%s\nwant a B and a reason that starts with %q", name, printed, says)
		}
	}
}

// Go opens none of them to build the project: each is below its module, and nothing uses the code beside it. A go.work below a module is
// never of its build, whatever uses the code there.
func TestAModuleFileThatTheBuildDoesNotReadIsToldAndFailsNoGate(t *testing.T) {
	t.Parallel()
	for kind, takeAway := range map[string]func(t *testing.T, root, name string) string{"a pipe": pipeAt, "closed": closedAt} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			for _, name := range []string{"docs/go.mod", "docs/go.work", "node_modules/go.mod", "store/go.work"} {
				root := repositoryOf(t, writingShop(map[string]string{"app/a.go": "package app\n", "docs/a.md": "Text.\n", "node_modules/a.js": "\n"}))
				file := takeAway(t, root, name)

				says := "1 go.mod or go.work file (" + name + ") could not be read, or is refused by Go, and Go does not read it to build the project, "
				for _, flags := range []string{"--summary", "--json", "--check", "--check --baseline HEAD"} {
					code, printed, said := wantAnEnd(t, file, append(strings.Fields(flags), root)...)
					if code != 0 || said != "" || !strings.Contains(printed, says) || strings.Contains(printed, noGatePasses) || strings.Contains(printed, "capped at B") {
						t.Errorf("with %s as %s, %q exits with %d and prints\n%s%s\nwant 0, %q and a grade that nothing caps", name, kind, flags, code, printed, said, says)
					}
				}
			}
		})
	}
}

// What is left out by the configuration, or is of a repository with which nothing is built, is not what the gate is for.
func TestAModuleFileThatIsAPipeAndIsNotOfTheAnalysisFailsNoGate(t *testing.T) {
	t.Parallel()
	for name, inPlace := range map[string][2]string{
		"store/go.mod":  {".coupling.toml", "[analysis]\nexclude = ['store/**']\n"},
		"store/go.work": {".coupling.toml", "[analysis]\nexclude = ['store/**']\n"},
		"other/go.mod":  {"other/.git/HEAD", "ref: refs/heads/main\n"},
	} {
		root := repositoryOf(t, writingShop(map[string]string{"app/a.go": "package app\n", "app/b.go": "package app\n"}))
		write(t, filepath.Join(root, filepath.FromSlash(inPlace[0])), inPlace[1])
		pipe := pipeAt(t, root, name)

		if code, printed, said := wantAnEnd(t, pipe, "--check", "--min-grade", "F", root); code != 0 || strings.Contains(printed, "go.work file") {
			t.Errorf("with the pipe %s the gate exits with %d and prints\n%s%s\nwant one that passes", name, code, printed, said)
		}
	}
}

func TestAPipeInAPreparedRevisionIsRefusedWithItsName(t *testing.T) {
	t.Parallel()
	root, _ := generatedShop(t)
	base := filepath.Join(t.TempDir(), "base")
	git(t, root, "worktree", "add", "--quiet", base, "v1")
	for _, name := range []string{"gen/zz.go", "gen/kept.go"} {
		pipe := pipeAt(t, base, name)

		code, printed, said := wantAnEnd(t, pipe, "--check", "--baseline", "v1", "--baseline-tree", base, root)

		if code != exitError || printed != "" || strings.Count(said, "\n") != 1 || !strings.Contains(said, name) {
			t.Errorf("with the pipe %s the command exits with %d and prints\n%s%s\nwant %d and a line with the name", name, code, printed, said, exitError)
		}
		git(t, base, "clean", "--quiet", "--force")
		if err := os.Remove(pipe); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		git(t, base, "checkout", "--quiet", "--", ".")
	}
}

// Git itself waits for a pipe that has the name of a file with its rules.
func TestAPipeWithTheNameOfAFileThatGitReadsIsToldAndNotWaitedFor(t *testing.T) {
	t.Parallel()
	root, generated := generatedShop(t)
	write(t, filepath.Join(root, "gen", "x.pb.go"), generated)
	write(t, filepath.Join(root, "web", "web.go"), "package web\n")
	git(t, root, "config", "filter.any.clean", "cat") // so that git is asked which files go through it
	for name, flag := range map[string]string{"gen/.gitignore": "--baseline", "web/.gitattributes": "--changed-since"} {
		pipe := pipeAt(t, root, name)

		code, printed, said := wantAnEnd(t, pipe, flag, "HEAD", root)

		if code != exitError || printed != "" || strings.Count(said, "\n") != 1 || !strings.Contains(said, "git failed: it reads the rules of "+name+", which is a pipe") {
			t.Errorf("with the pipe %s the command exits with %d and prints\n%s%s\nwant %d and a line with the name", name, code, printed, said, exitError)
		}
		if err := os.Remove(pipe); err != nil {
			t.Fatal(err)
		}
	}
}

// shopWithNoFilter is a repository with a change since the commit before the last one, and with no filter: git is then not asked for the
// attributes of the files, and reads them all the same.
func shopWithNoFilter(t *testing.T) string {
	t.Helper()
	root := soundShop(t)
	write(t, filepath.Join(root, "web", "web.go"), "package web\n")
	git(t, root, "commit", "--quiet", "--all", "--message", "with no import")
	return root
}

func wantToldAsThePipeOfGit(t *testing.T, pipe, name string, args ...string) {
	t.Helper()
	code, printed, said := wantAnEnd(t, pipe, args...)
	if code != exitError || printed != "" || strings.Count(said, "\n") != 1 || !strings.Contains(said, "git failed: it reads the rules of "+name+", which is a pipe") {
		t.Errorf("%v with the pipe %s exits with %d and prints\n%s%s\nwant %d and a line with the name", args, name, code, printed, said, exitError)
	}
}

func TestAPipeThatGitReadsAsItLooksForWhatChangedIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	for _, flags := range []string{"--changed-since", "--agent --changed-since"} {
		root := shopWithNoFilter(t)

		wantToldAsThePipeOfGit(t, pipeAt(t, root, ".gitattributes"), ".gitattributes", append(strings.Fields(flags), "HEAD~1", root)...)
	}

	root := soundShop(t)
	write(t, filepath.Join(root, "web", ".gitattributes"), "*.go text\n")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "with attributes")
	later := time.Now().Add(time.Hour) // git looks into a file whose date is not the one that it knows, whatever second the test runs in
	if err := os.Chtimes(filepath.Join(root, "web", "web.go"), later, later); err != nil {
		t.Fatal(err)
	}
	wantToldAsThePipeOfGit(t, pipeAt(t, root, "web/.gitattributes"), "web/.gitattributes", "--changed-since", "HEAD~1", root)
}

// Git goes into such a directory, as it is no repository but for the name in it.
func TestAPipeThatGitReadsBesideWhatIsNoRepositoryIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	for mark, content := range map[string]string{"n/.git/HEAD": "ref: refs/heads/main\n", "n/.git": "gitdir: nowhere\n"} {
		root := shopWithNoFilter(t)
		write(t, filepath.Join(root, filepath.FromSlash(mark)), content)

		wantToldAsThePipeOfGit(t, pipeAt(t, root, "n/.gitignore"), "n/.gitignore", "--changed-since", "HEAD~1", root)
	}
}

// Git reads the list of the submodules where a commit has another version of one, and follows a link to it, which it does with no other of
// its files.
func TestAPipeInThePlaceOfTheListOfTheSubmodulesIsNotWaitedFor(t *testing.T) {
	t.Parallel()
	whole, _ := shopWithASubmodule(t, nil)
	git(t, filepath.Join(whole, "lib"), "commit", "--quiet", "--allow-empty", "--message", "another")
	git(t, whole, "commit", "--quiet", "--all", "--message", "another version of the library")
	const why = "it reads the rules of .gitmodules, which is a pipe"
	for _, isLink := range []bool{false, true} {
		pipe := pipeAt(t, whole, ".gitmodules")
		if isLink {
			outside := t.TempDir()
			if err := os.Remove(pipe); err != nil {
				t.Fatal(err)
			}
			pipe = pipeAt(t, outside, "a-pipe")
			if err := os.Symlink(pipe, filepath.Join(whole, ".gitmodules")); err != nil {
				t.Fatal(err)
			}
		}
		for _, flags := range []string{"--summary", "--check --min-grade F", "--baseline HEAD~1", "--changed-since HEAD~1", "--history=1"} {
			if _, printed, said := wantAnEnd(t, pipe, append(strings.Fields(flags), whole)...); !strings.Contains(printed+said, why) {
				t.Errorf("with the pipe (by a link: %t) and %q the command prints\n%s%s\nwant why git was ended", isLink, flags, printed, said)
			}
		}
	}
}

// Go refuses to build a package with a file that nobody may read, a test too, as it does one that is a pipe.
func TestATestFileThatNobodyMayReadIsToldAsAnyOtherAndFailsTheGate(t *testing.T) {
	t.Parallel()
	for name, says := range map[string]string{
		"gen/zz_test.go": "1 file (gen/zz_test.go) could not be read or parsed", "gen/zz.go": "1 file (gen/zz.go) could not be read or parsed",
		"gen/zz_windows_test.go": "",
	} {
		root := soundShop(t)
		write(t, filepath.Join(root, filepath.FromSlash(name)), "package gen\n")
		closeTo(t, filepath.Join(root, filepath.FromSlash(name)))

		code, printed, said := wantAnEnd(t, root, "--check", "--min-grade", "F", root)

		if (code == exitNotPassed) != (says != "") || said != "" || !strings.Contains(printed, says) {
			t.Errorf("with %s closed the gate exits with %d and prints\n%s%s\nwant %q", name, code, printed, said, says)
		}
	}
}

// closeTo makes a file one that nobody may read, where the system obeys.
func closeTo(t *testing.T, file string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("this system lets the person who runs the tests read anything")
	}
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
}
