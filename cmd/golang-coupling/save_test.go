package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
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

func TestAFileThatThePersonProtectedIsLeftAsItIs(t *testing.T) {
	file := filepath.Join(t.TempDir(), "report.txt")
	write(t, file, "before")
	protect(t, file, 0o444)
	var stdout, stderr strings.Builder

	status := run([]string{projectOf(t, shop), "-o", file}, present, &stdout, &stderr)

	if want := "golang-coupling: cannot write " + file + ": "; status != 1 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), want) {
		t.Errorf("writing to a protected file exited %d, printed %q and says %q; want 1, nothing and %q",
			status, stdout.String(), stderr.String(), want)
	}
	wantOnly(t, file, "before")
}

func TestAFileIsWrittenAlsoWhenItsDirectoryCannotBe(t *testing.T) {
	root, directory := projectOf(t, shop), t.TempDir()
	file := filepath.Join(directory, "report.txt")
	write(t, file, "before")
	protect(t, directory, 0o555)

	succeed(t, root, "-o", file)

	wantOnly(t, file, succeed(t, root))
}

func TestALinkToWhatDoesNotExistYetStaysALink(t *testing.T) {
	root, file, link := projectOf(t, shop), filepath.Join(t.TempDir(), "report.txt"), filepath.Join(t.TempDir(), "link.txt")
	if err := os.Symlink(file, link); err != nil {
		t.Skipf("this system refuses to make a link: %v", err)
	}

	succeed(t, root, "-o", link)

	wantOnly(t, file, succeed(t, root))
	if info, err := os.Lstat(link); err != nil || info.Mode().Type() != fs.ModeSymlink {
		t.Errorf("the link is now %v (error %v), want a link", info, err)
	}
}

// protect takes from everyone the right to write to a file, or to add files to a directory, until the test ends.
func protect(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("the permissions of a file stop neither root nor, as they are set here, a program on Windows")
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, before.Mode()) })
}

func TestADiskWithNoSpaceLeavesTheFileAsItWas(t *testing.T) {
	const before = "before"
	file, link := filepath.Join(t.TempDir(), "report.txt"), filepath.Join(t.TempDir(), "link.txt")
	write(t, file, before)
	missing := filepath.Join(t.TempDir(), "missing.txt")
	if err := os.Symlink(missing, link); err != nil {
		t.Skipf("this system refuses to make a link: %v", err)
	}
	for _, output := range []string{file, link, missing} {
		saveWithSpaceFor(t, "0", output)
	}

	wantOnly(t, file, before)
	if entries, err := os.ReadDir(filepath.Dir(missing)); err != nil || len(entries) != 0 {
		t.Errorf("an empty file was left: %v (error %v)", entries, err)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Errorf("the link is gone: %v", err)
	}
}

func TestADiskThatFillsUpLeavesOnlyThePartThatWasWritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "report.txt")
	write(t, file, strings.Repeat("before\n", 1000))

	whole := saveWithSpaceFor(t, "1", file)

	if got, err := os.ReadFile(file); err != nil || len(got) == 0 || len(got) >= len(whole) || !strings.HasPrefix(whole, string(got)) {
		t.Errorf("the file has %q (error %v), want a part of the text", got, err)
	}
}

// saveWithSpaceFor asks for a report in the file with room for this many blocks only, which has to fail, and gives the
// text that has no room. The limit of the shell on the size of a file takes the place of a disk that is full.
func saveWithSpaceFor(t *testing.T, blocks, file string) string {
	t.Helper()
	shell, err := exec.LookPath("sh")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("this test needs the limits that a shell sets")
	}
	root := projectOf(t, shop)
	command := exec.Command(shell, "-c", `ulimit -f "$0" && exec "$@"`, blocks, built(t), root, "-o", file)

	said, err := command.CombinedOutput()

	if command.ProcessState.ExitCode() != 1 || !strings.HasPrefix(string(said), "golang-coupling: cannot write "+file+": ") {
		t.Errorf("with no room for the text the command ended with %v and says %q, want 1 and that it cannot write %s", err, said, file)
	}
	return succeed(t, root)
}

func TestAPipeIsWrittenAndADeviceThatRefusesTheTextIsAnError(t *testing.T) {
	for _, device := range []string{"/dev/stdout", "/dev/full"} {
		if _, err := os.Stat(device); err != nil {
			t.Skipf("this system has no %s", device)
		}
	}
	binary, root := built(t), projectOf(t, shop)

	printed, err := exec.Command(binary, root, "-o", "/dev/stdout").Output()
	if want := succeed(t, root); err != nil || string(printed) != want {
		t.Errorf("what is written to the pipe of the output is %q (error %v), want %q", printed, err, want)
	}

	var stderr strings.Builder
	status := run([]string{root, "-o", "/dev/full"}, present, io.Discard, &stderr)
	if said := stderr.String(); status != 1 || said != "golang-coupling: cannot write /dev/full: no space left on device\n" {
		t.Errorf("a device that refuses the text exited %d and says %q, want 1 and why", status, said)
	}
}

func TestAFileThatIsReplacedKeepsItsPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such permissions")
	}
	root, file := projectOf(t, shop), filepath.Join(t.TempDir(), "report.txt")
	write(t, file, "before")
	if err := os.Chmod(file, 0o640); err != nil {
		t.Fatal(err)
	}

	succeed(t, root, "-o", file)

	wantOnly(t, file, succeed(t, root))
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("the file is now %v (error %v), want the permissions 0640", info, err)
	}
}

func TestAFileThatIsReplacedThroughALinkKeepsTheLink(t *testing.T) {
	root, file, link := projectOf(t, shop), filepath.Join(t.TempDir(), "report.txt"), filepath.Join(t.TempDir(), "link.txt")
	write(t, file, "before")
	if err := os.Symlink(file, link); err != nil {
		t.Skipf("this system refuses to make a link: %v", err)
	}

	succeed(t, root, "-o", link)

	wantOnly(t, file, succeed(t, root))
	if info, err := os.Lstat(link); err != nil || info.Mode().Type() != fs.ModeSymlink {
		t.Errorf("the link is now %v (error %v), want a link", info, err)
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
