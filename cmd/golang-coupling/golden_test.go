package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The project has its own configuration, and its history is not read, so that nothing of this repository changes what is
// printed. After a change that is wanted, these write the files again:
//
//	go run . --no-git --summary --output testdata/shop.golden testdata/shop
//	go run . --no-git --output testdata/shop-report.golden testdata/shop
//	go run . --trace Book.Place --output testdata/shop-trace.golden testdata/shop
//	go run . --no-git --ai --output testdata/shop-ai.golden testdata/shop
//	go run -ldflags "-X main.version=1.2.3" . --no-git --json --output testdata/shop.json testdata/shop
//	go run . --no-git --impact store --output testdata/shop-impact.golden testdata/shop
//	go run -ldflags "-X main.version=1.2.3" . --no-git --impact store --json --output testdata/shop-impact.json testdata/shop
//	go run . --no-git --hotspots --output testdata/shop-hotspots.golden testdata/shop
//	go run . --no-git --hotspots=1 --verbose --output testdata/shop-hotspots-verbose.golden testdata/shop
//	go run . --deps --output testdata/workspace-deps.golden testdata/workspace
//	go run -ldflags "-X main.version=1.2.3" . --deps --json --output testdata/workspace-deps.json testdata/workspace
func TestTheBuiltCommandPrintsTheTextsThatAreKept(t *testing.T) {
	binary := built(t, "-ldflags", "-X main.version=1.2.3")
	shop, workspace := filepath.Join("testdata", "shop"), filepath.Join("testdata", "workspace")
	for file, args := range map[string][]string{
		"shop.golden": {"--summary"}, "shop-report.golden": nil, "shop.json": {"--json"},
		"shop-impact.golden": {"--impact", "store"}, "shop-impact.json": {"--impact", "store", "--json"},
		"shop-ai.golden":       {"--ai"},
		"shop-hotspots.golden": {"--hotspots"}, "shop-hotspots-verbose.golden": {"--hotspots=1", "--verbose"},
	} {
		expectPrinted(t, file, 0, exec.Command(binary, append(args, "--no-git", shop)...))
	}
	expectPrinted(t, "shop-trace.golden", 0, exec.Command(binary, "--trace", "Book.Place", shop))
	expectPrinted(t, "workspace-deps.golden", 0, exec.Command(binary, "--deps", workspace))
	expectPrinted(t, "workspace-deps.json", 0, exec.Command(binary, "--deps", "--json", workspace))
}

// A gate does not go with --no-git, so it is asked for on a copy of the project that is in no repository. To write the
// files again, make that copy and run, with and without --min-grade A:
//
//	go run . --check --config <copy>/stable-prices.toml --output testdata/shop-gate-passed.golden <copy>
func TestTheBuiltCommandPrintsTheGatesThatAreKept(t *testing.T) {
	binary, project := built(t), t.TempDir()
	if err := os.CopyFS(project, os.DirFS(filepath.Join("testdata", "shop"))); err != nil {
		t.Fatal(err)
	}
	gate := []string{"--check", "--config", filepath.Join(project, "stable-prices.toml"), project}

	expectPrinted(t, "shop-gate-passed.golden", 0, exec.Command(binary, gate...))
	expectPrinted(t, "shop-gate-failed.golden", 1, exec.Command(binary, append(gate, "--min-grade", "A")...))
}

// The command ends its lines with "\n" on every system, and git on Windows may end those of a file that it checks out with
// "\r\n": without this rule, the texts that are kept differ only there.
func TestEachFileThatIsKeptIsCheckedOutWithTheSameEndsOfLinesOnEverySystem(t *testing.T) {
	var kept []string
	err := filepath.WalkDir("testdata", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			kept = append(kept, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	wantRepositoryOfTheseTests(t)
	rules := strings.Split(strings.TrimSpace(git(t, ".", append([]string{"check-attr", "eol", "--"}, kept...)...)), "\n")

	if len(kept) == 0 || len(rules) != len(kept) {
		t.Fatalf("git tells %d rules of %d files, want one of each", len(rules), len(kept))
	}
	for _, rule := range rules {
		if !strings.HasSuffix(rule, ": eol: lf") {
			t.Errorf("the .gitattributes files say %q, want lf", rule)
		}
	}
}

// wantRepositoryOfTheseTests skips a test that asks git of the files beside it where nothing says that they are in a
// repository, as in an archive that was extracted, or where a worktree names one that is not on this machine.
func wantRepositoryOfTheseTests(t *testing.T) {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; directory = filepath.Dir(directory) {
		mark := filepath.Join(directory, ".git")
		if info, err := os.Lstat(mark); err == nil {
			if info.IsDir() {
				return
			}
			text, err := os.ReadFile(mark)
			if err != nil {
				t.Fatal(err)
			}
			repository := strings.TrimSpace(strings.TrimPrefix(string(text), "gitdir:"))
			if !filepath.IsAbs(repository) {
				repository = filepath.Join(directory, repository)
			}
			if _, err := os.Stat(repository); errors.Is(err, fs.ErrNotExist) {
				t.Skipf("the repository of this worktree, %s, is not here", repository)
			}
			return
		}
		if directory == filepath.Dir(directory) {
			t.Skip("these files are in no repository of git")
		}
	}
}

// expectPrinted runs the command, which has to print the text of this file and to exit with this code.
func expectPrinted(t *testing.T, file string, code int, command *exec.Cmd) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("testdata", file))
	if err != nil {
		t.Fatal(err)
	}

	got, err := command.Output()

	if command.ProcessState.ExitCode() != code || string(got) != string(want) {
		t.Errorf("%v exited %d (error %v) and printed\n%s\nwant %d and that of %s\n%s",
			command.Args, command.ProcessState.ExitCode(), err, got, code, file, want)
	}
}

// built is the path of the command, built with these options.
func built(t *testing.T, options ...string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "golang-coupling")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	arguments := append(append([]string{"build"}, options...), "-o", binary, ".")
	if output, err := exec.Command("go", arguments...).CombinedOutput(); err != nil {
		t.Fatalf("building the command: %v\n%s", err, output)
	}
	return binary
}
