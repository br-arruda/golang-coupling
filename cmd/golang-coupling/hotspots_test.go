package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheHotspotsArePrintedWithOrWithoutANumber(t *testing.T) {
	root := projectOf(t, shop)
	const (
		first  = "#1 ./internal/rates (weight of its issues: 4; a change may reach 1 package)\n   🟠 High: Global Complexity — ./internal/web → ./internal/rates\n\n"
		second = "\n#2 ./internal/web (weight of its issues: 4; a change may reach 0 packages)\n"
	)
	for _, test := range []struct {
		args      []string
		title     string
		showsBoth bool
	}{
		{args: []string{"--hotspots"}, title: "Top 5 ", showsBoth: true},
		{args: []string{"--hotspots", "--summary=false", "--check=false"}, title: "Top 5 ", showsBoth: true},
		{args: []string{"--hotspots=2"}, title: "Top 2 ", showsBoth: true},
		{args: []string{"--hotspots=1"}, title: "Top 1 "},
	} {
		printed := succeed(t, append(test.args, root)...)

		if !strings.HasPrefix(printed, test.title+"Refactoring Targets\n") || !strings.Contains(printed, first) ||
			strings.Contains(printed, second) != test.showsBoth {
			t.Errorf("golang-coupling %v printed\n%s\nwant %q, %q and, only when there is place for two, %q", test.args, printed, test.title, first, second)
		}
	}
}

func TestTheOtherFlagsGoWithTheHotspots(t *testing.T) {
	root, file := projectOf(t, shop), filepath.Join(t.TempDir(), "hotspots.txt")
	write(t, filepath.Join(root, "internal", "web", "open.go"), "package web\n\nfunc Open(host, path, user string) {}\n")
	stable := filepath.Join(root, "stable.toml")
	write(t, stable, "[subdomains]\ngeneric = ['**']\n")
	for _, test := range []struct {
		args []string
		want string
	}{
		{nil, "   ⚪ 1 other does not count for the grade — see --all\n"},
		{[]string{"--all"}, "   ⚪ Low: Primitive Obsession — ./internal/web → Open: 3 of 3 parameters\n"},
		{[]string{"--verbose"}, "   💡 What it means:\n"},
		{[]string{"--config", stable}, "✅ No significant hotspots detected.\n"},
		{[]string{"--max-dependents", "1", "--no-git"}, "it was turned off"},
		{[]string{"--git-months", "3"}, "not in a git repository"},
		{[]string{"--blind-spots"}, "  - dynamic-connascence: "},
	} {
		args := append([]string{"--hotspots", root}, test.args...)
		printed := succeed(t, args...)

		if !strings.HasPrefix(printed, "Top 5 Refactoring Targets\n") || !strings.Contains(printed, test.want) {
			t.Errorf("golang-coupling %v printed\n%s\nwant hotspots with %q", args, printed, test.want)
		}
		if saved := succeed(t, append(args, "-o", file)...); saved != "" {
			t.Errorf("with a file, golang-coupling %v printed %q, want nothing", args, saved)
		}
		wantOnly(t, file, printed)
	}
}

func TestTheHotspotsAreADocumentWhenOneIsAskedFor(t *testing.T) {
	linkedAs(t, "1.2.3")
	root := projectOf(t, shop)
	for args, want := range map[string]int{"--hotspots": 2, "--hotspots=1": 1} {
		printed := succeed(t, args, "--json", root)

		var document struct {
			Version  string `json:"analyzer_version"`
			Hotspots []struct {
				Weight   int `json:"issues_weight"`
				Affected int `json:"total_affected"`
			}
		}
		if err := json.Unmarshal([]byte(printed), &document); err != nil {
			t.Fatalf("%v in\n%s", err, printed)
		}
		if document.Version != "1.2.3" || len(document.Hotspots) != want || document.Hotspots[0].Weight != 4 || document.Hotspots[0].Affected != 1 || strings.Contains(printed, "health_grade") {
			t.Errorf("golang-coupling %s --json printed\n%s\nwant only the first %d hotspots, by the version 1.2.3", args, printed, want)
		}
	}
}

// The number of the flag may be left out, so what comes after a space is the path.
func TestANumberApartFromTheFlagOfTheHotspotsIsToldFromAPath(t *testing.T) {
	root := projectOf(t, shop)
	t.Chdir(root)
	const joins = "; to ask for that number of packages, join it to the flag: --hotspots="
	for _, test := range []struct {
		args []string
		says string
	}{
		{[]string{"--hotspots", "3"}, "the path does not exist: 3" + joins + "3"},
		{[]string{"--json", "--hotspots", "12"}, "the path does not exist: 12" + joins + "12"},
		{[]string{"--hotspots", "0"}, "the path does not exist: 0"},
		{[]string{"--hotspots", "3a"}, "the path does not exist: 3a"},
		{[]string{"--hotspots=2", "3"}, "the path does not exist: 3"},
		{[]string{"3"}, "the path does not exist: 3"},
	} {
		var stdout, stderr strings.Builder

		status := run(test.args, present, &stdout, &stderr)

		if want := "golang-coupling: " + test.says + "\n"; status != 1 || stdout.Len() != 0 || stderr.String() != want {
			t.Errorf("golang-coupling %v exited %d, printed %q and says %q; want 1, nothing and %q",
				test.args, status, stdout.String(), stderr.String(), want)
		}
	}

	write(t, filepath.Join(root, "3", "three.go"), "package three\n")
	if printed := succeed(t, "--hotspots", "3"); !strings.HasPrefix(printed, "Top 5 ") {
		t.Errorf("with a directory named 3, golang-coupling --hotspots 3 printed\n%s\nwant its first five", printed)
	}
}
