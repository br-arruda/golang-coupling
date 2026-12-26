package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// chain is a project where a change of rates reaches web, page and site, one step after the other.
var chain = map[string]string{
	"go.mod":                  "module example.com/shop\n",
	"internal/rates/rates.go": "package rates\n\nvar Current int\n",
	"internal/web/web.go":     "package web\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Reset() { rates.Current = 0 }\n",
	"internal/page/page.go":   "package page\n\nimport \"example.com/shop/internal/web\"\n\nfunc Show() { web.Reset() }\n",
	"internal/site/site.go":   "package site\n\nimport \"example.com/shop/internal/page\"\n\nfunc Open() { page.Show() }\n",
}

func TestTheImpactOfAPackageIsPrintedByAnyOfItsNames(t *testing.T) {
	root := projectOf(t, chain)
	t.Chdir(root)
	want := succeed(t, "--impact", "./internal/rates")

	for _, part := range []string{
		"Impact Analysis: ./internal/rates\n", " 🟡 MEDIUM (40/100; its volatility is not known, and counts as High)\n",
		"\n  ← ./internal/web (Functional)\n", "\n  Total affected: 3 packages (75% of the project)\n",
	} {
		if !strings.Contains(want, part) {
			t.Errorf("golang-coupling --impact printed\n%s\nwant it to contain %q", want, part)
		}
	}
	for _, args := range [][]string{
		{"--impact", "internal/rates"}, {"--impact=rates"}, {"--impact", "example.com/shop/internal/rates", root},
		{root, "--impact", "rates", "--summary=false", "--all=false", "--check=false"},
	} {
		if printed := succeed(t, args...); printed != want {
			t.Errorf("golang-coupling %v printed\n%s\nwant\n%s", args, printed, want)
		}
	}
}

func TestTheOtherFlagsGoWithAnImpact(t *testing.T) {
	root, file := projectOf(t, chain), filepath.Join(t.TempDir(), "impact.txt")
	stable := filepath.Join(root, "stable.toml")
	write(t, stable, "[subdomains]\ngeneric = ['**']\n")
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"--max-depth", "2"}, "  Total affected: at least 2 packages (50% of the project)\n"},
		{[]string{"--max-depth=3"}, "  Traversal: 3 hops\n"},
		{[]string{"--config", stable}, " 🟢 LOW (20/100)\n"},
		{[]string{"--no-git"}, "it was turned off"},
		{[]string{"--git-months", "3"}, "not in a git repository"},
		{[]string{"--blind-spots"}, "  - dynamic-connascence: "},
	} {
		args := append([]string{"--impact", "rates", root}, test.args...)
		printed := succeed(t, args...)

		if !strings.HasPrefix(printed, "Impact Analysis: ") || !strings.Contains(printed, test.want) {
			t.Errorf("golang-coupling %v printed\n%s\nwant an impact with %q", args, printed, test.want)
		}
		if saved := succeed(t, append(args, "-o", file)...); saved != "" {
			t.Errorf("with a file, golang-coupling %v printed %q, want nothing", args, saved)
		}
		wantOnly(t, file, printed)
	}
}

func TestAllThatAChangeReachesIsListedWhenItIsAskedFor(t *testing.T) {
	files := maps.Clone(chain)
	for at := range 20 {
		files[fmt.Sprintf("internal/user%02d/user.go", at)] = fmt.Sprintf(
			"package user%02d\n\nimport \"example.com/shop/internal/web\"\n\nfunc Use() { web.Reset() }\n", at)
	}
	root := projectOf(t, files)
	const last, more = "    ./internal/rates -> ./internal/web -> ./internal/user19\n", "    ... and 2 more — see --all\n"

	if printed := succeed(t, "--impact", "rates", root); !strings.Contains(printed, more) || strings.Contains(printed, last) {
		t.Errorf("the impact is\n%s\nwant it to contain %q and not %q", printed, more, last)
	}
	if printed := succeed(t, "--impact", "rates", "--all", root); strings.Contains(printed, "see --all") || !strings.Contains(printed, last) {
		t.Errorf("with --all, the impact is\n%s\nwant it to contain %q and nothing left out", printed, last)
	}
	if document := succeed(t, "--impact", "rates", "--json", root); document != succeed(t, "--impact", "rates", "--json", "--all", root) {
		t.Error("the document is another one with --all, want the same")
	}
}

func TestTheImpactIsADocumentWhenOneIsAskedFor(t *testing.T) {
	linkedAs(t, "1.2.3")

	printed := succeed(t, "--impact", "rates", "--max-depth", "1", "--json", projectOf(t, chain))

	var document struct {
		Version string `json:"analyzer_version"`
		Package struct {
			ImportPath string `json:"import_path"`
		}
		Cascading struct {
			MaxDepth int `json:"max_depth"`
		} `json:"cascading_impact"`
	}
	if err := json.Unmarshal([]byte(printed), &document); err != nil {
		t.Fatalf("%v in\n%s", err, printed)
	}
	if document.Version != "1.2.3" || document.Package.ImportPath != "example.com/shop/internal/rates" || document.Cascading.MaxDepth != 1 {
		t.Errorf("the document is\n%s\nwant the impact of internal/rates, one step away, by the version 1.2.3", printed)
	}
}

func TestANameThatIsNotOfOnePackageIsAnErrorThatShowsTheNames(t *testing.T) {
	root := projectOf(t, chain)
	write(t, filepath.Join(root, "lib", "web", "web.go"), "package web\n")
	for name, want := range map[string]string{
		"rate": "golang-coupling: no package of the project has the name \"rate\"\n\nAvailable packages:\n  1. ./internal/page\n",
		"web":  "golang-coupling: the name \"web\" fits 2 packages\n\nUse one of these names:\n  - ./internal/web\n  - ./lib/web\n",
	} {
		file := filepath.Join(t.TempDir(), "impact.txt")
		for _, others := range [][]string{nil, {"--json"}, {"-o", file}} {
			var stdout, stderr strings.Builder

			status := run(append([]string{"--impact", name, root}, others...), present, &stdout, &stderr)

			if status != 1 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), want) {
				t.Errorf("--impact %s %v exited %d, printed %q and says\n%s\nwant 1, nothing and\n%s", name, others, status, stdout.String(), stderr.String(), want)
			}
		}
		if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("--impact %s made the file (error %v), want none", name, err)
		}
	}
}
