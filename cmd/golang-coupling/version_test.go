package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestABinaryBuiltWithAVersionAnswersItFromADirectoryThatIsNoGoProject(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "golang-coupling")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-ldflags", "-X main.version=1.2.3", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the command: %v\n%s", err, output)
	}
	command := exec.Command(binary, "--version")
	command.Dir = t.TempDir()

	output, err := command.Output()

	if want := "golang-coupling 1.2.3\n"; err != nil || string(output) != want {
		t.Errorf("golang-coupling --version: error = %v, printed %q; want %q", err, output, want)
	}
}

func TestTheVersionIsPrintedAloneOnOneLine(t *testing.T) {
	linkedAs(t, "1.2.3")
	for _, flag := range []string{"--version", "-V"} {
		var stdout, stderr strings.Builder

		status := run([]string{flag}, present, &stdout, &stderr)

		if want := "golang-coupling 1.2.3\n"; status != 0 || stdout.String() != want || stderr.Len() != 0 {
			t.Errorf("golang-coupling %s exited %d, printed %q, error output %q; want 0, %q and nothing",
				flag, status, stdout.String(), stderr.String(), want)
		}
	}
}

func TestTheVersionIsTheLinkedOneThenTheOneGoRecordedThenDevel(t *testing.T) {
	recorded := func(version string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: version}}
	}
	for _, build := range []struct {
		name   string
		linked string
		info   *debug.BuildInfo
		want   string
	}{
		{"linked with a version", "1.2.3", recorded("v9.9.9"), "1.2.3"},
		{"installed from a tag", "", recorded("v1.2.3"), "v1.2.3"},
		{"with no version recorded", "", recorded(""), "(devel)"},
		{"with no build information", "", nil, "(devel)"},
	} {
		if got := versionOf(build.linked, build.info); got != build.want {
			t.Errorf("a build %s answers %q, want %q", build.name, got, build.want)
		}
	}
}

func linkedAs(t *testing.T, linked string) {
	t.Helper()
	saved := version
	version = linked
	t.Cleanup(func() { version = saved })
}
