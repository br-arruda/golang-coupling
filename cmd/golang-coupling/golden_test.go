package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// The project has its own configuration, and its history is not read, so that nothing of this repository changes the
// summary. After a change that is wanted, this writes the file again:
//
//	go run . --no-git --output testdata/shop.golden testdata/shop
func TestTheBuiltCommandPrintsTheSummaryThatIsKept(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("testdata", "shop.golden"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := exec.Command(built(t), "--summary", "--no-git", filepath.Join("testdata", "shop")).Output()

	if err != nil || string(got) != string(want) {
		t.Errorf("the command printed (error %v)\n%s\nwant\n%s", err, got, want)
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
