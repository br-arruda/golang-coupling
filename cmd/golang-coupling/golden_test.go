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
//	go run -ldflags "-X main.version=1.2.3" . --no-git --json --output testdata/shop.json testdata/shop
func TestTheBuiltCommandPrintsTheTextsThatAreKept(t *testing.T) {
	binary := built(t, "-ldflags", "-X main.version=1.2.3")
	for file, args := range map[string][]string{
		"shop.golden": {"--summary"}, "shop-report.golden": nil, "shop.json": {"--json"},
	} {
		want, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}

		got, err := exec.Command(binary, append(args, "--no-git", filepath.Join("testdata", "shop"))...).Output()

		if err != nil || string(got) != string(want) {
			t.Errorf("the command printed (error %v)\n%s\nwant that of %s\n%s", err, got, file, want)
		}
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
