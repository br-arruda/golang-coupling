package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// The project has its own configuration, and its history is not read, so that nothing of this repository changes what is
// printed. After a change that is wanted, these write the files again:
//
//	go run . --no-git --summary --output testdata/shop.golden testdata/shop
//	go run . --no-git --output testdata/shop-report.golden testdata/shop
//	go run . --no-git --trace Book.Place --output testdata/shop-trace.golden testdata/shop
//	go run -ldflags "-X main.version=1.2.3" . --no-git --json --output testdata/shop.json testdata/shop
//	go run . --no-git --impact store --output testdata/shop-impact.golden testdata/shop
//	go run -ldflags "-X main.version=1.2.3" . --no-git --impact store --json --output testdata/shop-impact.json testdata/shop
//	go run . --no-git --deps --output testdata/workspace-deps.golden testdata/workspace
//	go run -ldflags "-X main.version=1.2.3" . --no-git --deps --json --output testdata/workspace-deps.json testdata/workspace
func TestTheBuiltCommandPrintsTheTextsThatAreKept(t *testing.T) {
	binary := built(t, "-ldflags", "-X main.version=1.2.3")
	shop, workspace := filepath.Join("testdata", "shop"), filepath.Join("testdata", "workspace")
	for file, args := range map[string][]string{
		"shop.golden": {"--summary"}, "shop-report.golden": nil, "shop.json": {"--json"},
		"shop-impact.golden": {"--impact", "store"}, "shop-impact.json": {"--impact", "store", "--json"},
		"shop-trace.golden": {"--trace", "Book.Place"},
	} {
		expectPrinted(t, file, 0, exec.Command(binary, append(args, "--no-git", shop)...))
	}
	expectPrinted(t, "workspace-deps.golden", 0, exec.Command(binary, "--no-git", "--deps", workspace))
	expectPrinted(t, "workspace-deps.json", 0, exec.Command(binary, "--no-git", "--deps", "--json", workspace))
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
