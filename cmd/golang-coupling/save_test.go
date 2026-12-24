package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWhatIsPrintedGoesWholeToAFileInPlaceOfTheOutput(t *testing.T) {
	root := projectOf(t, shop)
	for _, output := range [][]string{{"--output"}, {"-o"}, {"--summary", "-o"}} {
		want := succeed(t, append([]string{root}, output[:len(output)-1]...)...)
		for _, before := range []string{"", strings.Repeat("an older and longer report\n", 1000)} {
			file := filepath.Join(t.TempDir(), "report.txt")
			if before != "" {
				write(t, file, before)
			}

			if printed := succeed(t, append(append([]string{root}, output...), file)...); printed != "" {
				t.Errorf("with %v the command printed %q, want nothing", output, printed)
			}

			wantOnly(t, file, want)
		}
	}
}

func TestAFileThatCannotBeWrittenIsAnError(t *testing.T) {
	root, directory := projectOf(t, shop), t.TempDir()
	for _, file := range []string{directory, filepath.Join(directory, "missing", "report.txt")} {
		var stdout, stderr strings.Builder

		status := run([]string{root, "-o", file}, present, &stdout, &stderr)

		if said := stderr.String(); status != 1 || stdout.Len() != 0 || !strings.HasPrefix(said, "golang-coupling: cannot write "+file+": ") || strings.Contains(said, "open") {
			t.Errorf("writing to %s exited %d, printed %q and says %q; want 1, nothing and the file", file, status, stdout.String(), said)
		}
	}
}

func TestWhatFailsLeavesTheFileAsItWas(t *testing.T) {
	file := filepath.Join(t.TempDir(), "report.txt")
	write(t, file, "before")

	if status := run([]string{filepath.Join(t.TempDir(), "missing"), "-o", file}, present, io.Discard, io.Discard); status != 1 {
		t.Errorf("an analysis that cannot be made exited %d, want 1", status)
	}
	wantOnly(t, file, "before")

	full := errors.New("the disk is full")
	err := save(file, func(w io.Writer) error {
		_, _ = io.WriteString(w, "a part")
		return full
	})
	if !errors.Is(err, full) {
		t.Errorf("the error is %v, want %v", err, full)
	}
	wantOnly(t, file, "before")
}

func TestAFileThatIsReplacedKeepsItsPermissionsAndTheLinkToIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such permissions, and may refuse to make a link")
	}
	root := projectOf(t, shop)
	file, link := filepath.Join(t.TempDir(), "report.txt"), filepath.Join(t.TempDir(), "link.txt")
	write(t, file, "before")
	if err := os.Chmod(file, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}

	succeed(t, root, "-o", link)

	wantOnly(t, file, succeed(t, root))
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("the file is now %v (error %v), want the permissions 0640", info, err)
	}
}

func TestAnOutputThatIsNoFileIsWrittenAndNeverReplaced(t *testing.T) {
	before, err := os.Stat(os.DevNull)
	if err != nil || before.Mode().IsRegular() {
		t.Skipf("this system does not show %s as a device: %v", os.DevNull, err)
	}

	succeed(t, projectOf(t, shop), "-o", os.DevNull)

	if after, err := os.Stat(os.DevNull); err != nil || after.Mode() != before.Mode() {
		t.Errorf("%s is now %v (error %v), want it as it was", os.DevNull, after, err)
	}
}

// wantOnly compares the content of the file, which has to be alone in its directory.
func wantOnly(t *testing.T, file, want string) {
	t.Helper()
	if got, err := os.ReadFile(file); err != nil || string(got) != want {
		t.Errorf("%s has %q (error %v), want %q", file, got, err, want)
	}
	if entries, err := os.ReadDir(filepath.Dir(file)); err != nil || len(entries) != 1 {
		t.Errorf("beside the file there are %v (error %v), want nothing else", entries, err)
	}
}
