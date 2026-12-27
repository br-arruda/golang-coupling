package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheDocumentHasEveryIssueWhateverElseIsAskedFor(t *testing.T) {
	root := projectOf(t, shop)
	stable := filepath.Join(root, "stable.toml")
	write(t, stable, "[subdomains]\ngeneric = ['**']\n")
	linkedAs(t, "1.2.3")
	want := succeed(t, "--json", "-c", stable, root)

	for _, part := range []string{
		"  \"analyzer_version\": \"1.2.3\",\n", "    \"low_issues\": 1\n", "      \"severity\": \"Low\",\n",
		"        \"area\": \"dynamic-connascence\",\n",
	} {
		if !strings.Contains(want, part) {
			t.Errorf("golang-coupling --json printed\n%s\nwant it to contain %q", want, part)
		}
	}
	for _, args := range [][]string{{"--json", "--all"}, {"--json", "--all=false"}, {"--json", "--blind-spots"}, {"--json", "--summary=false"}} {
		if printed := succeed(t, append(args, "-c", stable, root)...); printed != want {
			t.Errorf("golang-coupling %v printed\n%s\nwant\n%s", args, printed, want)
		}
	}
	if printed := succeed(t, "--json=false", root); json.Valid([]byte(printed)) {
		t.Errorf("golang-coupling --json=false printed the document\n%s", printed)
	}
}

func TestTheFlagsOfTheAnalysisAndOfTheOutputGoWithTheDocument(t *testing.T) {
	root, file := projectOf(t, shop), filepath.Join(t.TempDir(), "report.json")
	args := []string{"--json", "--no-git", "--max-deps", "1", "--max-dependents", "1", root}

	if printed := succeed(t, append(args, "-o", file)...); printed != "" {
		t.Errorf("with a file the command printed %q, want nothing", printed)
	}

	want := succeed(t, args...)
	wantOnly(t, file, want)
	if !json.Valid([]byte(want)) || !strings.Contains(want, "it was turned off") {
		t.Errorf("golang-coupling %v printed\n%s\nwant a JSON document that says that the history was turned off", args, want)
	}
}
