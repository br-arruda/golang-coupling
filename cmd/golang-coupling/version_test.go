package main

import (
	"os/exec"
	"runtime/debug"
	"strings"
	"testing"
)

func TestABinaryBuiltWithAVersionAnswersItFromADirectoryThatIsNoGoProject(t *testing.T) {
	command := exec.Command(built(t, "-ldflags", "-X main.version=1.2.3"), "--version")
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

func TestABuildThatIsNoReleaseAnswersItsCommitAndNeverAVersion(t *testing.T) {
	const commit = "579f9e85ae80f3a1b2c3d4e5f60718293a4b5c6d"
	for name, build := range map[string]struct {
		linked, recorded   string
		revision, modified string
		want               string
	}{
		"linked with a version":             {"1.2.3", "v9.9.9", commit, "true", "1.2.3"},
		"installed from a tag":              {"", "v1.2.3", "", "", "v1.2.3"},
		"installed from a tag of a preview": {"", "v1.2.3-rc.1", "", "", "v1.2.3-rc.1"},
		"of a commit after a tag":           {"", "v0.5.1-0.20261224044815-579f9e85ae80", commit, "false", "devel (commit 579f9e85ae80)"},
		"of a commit after a preview":       {"", "v0.5.0-rc.1.0.20261224044815-579f9e85ae80", commit, "false", "devel (commit 579f9e85ae80)"},
		"of a commit with no tag before":    {"", "v0.0.0-20261224044815-579f9e85ae80", commit, "false", "devel (commit 579f9e85ae80)"},
		"of a commit and changes":           {"", "v0.5.1-0.20261224044815-579f9e85ae80+dirty", commit, "true", "devel (commit 579f9e85ae80, modified)"},
		"of a tag and changes":              {"", "v0.5.0+dirty", commit, "true", "devel (commit 579f9e85ae80, modified)"},
		"installed from a commit":           {"", "v0.5.1-0.20261224044815-579f9e85ae80", "", "", "devel (commit 579f9e85ae80)"},
		"with no version but with a commit": {"", "(devel)", commit, "false", "devel (commit 579f9e85ae80)"},
		"with no version and no commit":     {"", "(devel)", "", "", "devel"},
		"with nothing recorded":             {"", "", "", "", "devel"},
	} {
		info := &debug.BuildInfo{Main: debug.Module{Version: build.recorded}, Settings: []debug.BuildSetting{
			{Key: "vcs", Value: "git"}, {Key: "vcs.revision", Value: build.revision}, {Key: "vcs.modified", Value: build.modified},
		}}
		if got := versionOf(build.linked, info); got != build.want {
			t.Errorf("a build %s answers %q, want %q", name, got, build.want)
		}
	}
	if got := versionOf("", nil); got != "devel" {
		t.Errorf("a build with no information answers %q, want devel", got)
	}
}

func linkedAs(t *testing.T, linked string) {
	t.Helper()
	saved := version
	version = linked
	t.Cleanup(func() { version = saved })
}
