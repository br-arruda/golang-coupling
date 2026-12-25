package main

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

// typesOfAnAPI is a project whose package api has 70 types, one method and a table of functions with this many statements.
func typesOfAnAPI(t *testing.T, statements int) string {
	t.Helper()
	var text strings.Builder
	text.WriteString("package api\n\n")
	for i := range 70 {
		fmt.Fprintf(&text, "type Item%d struct{ Name string }\n\n", i)
	}
	text.WriteString("func (i Item0) String() string { return i.Name }\n\nvar checks = map[string]func(int) int{\n\t\"next\": func(n int) int {\n")
	for range statements - 2 { // the two are what the method and the function return
		text.WriteString("\t\tn++\n")
	}
	text.WriteString("\t\treturn n\n\t},\n}\n")
	return projectOf(t, map[string]string{"go.mod": "module example.com/shop\n\ngo 1.24\n", "api/api.go": text.String()})
}

func TestAVocabularyIsLowInEachOutputInTheGateAndInThePanel(t *testing.T) {
	const what = "The package is a vocabulary: it is large only by its types (functions: 0/120, types: 70/60) and runs 700 statements of its own (threshold: 700)."
	vocabulary := typesOfAnAPI(t, 700)

	gate := succeed(t, "--check", "--fail-on", "medium", "--min-grade", "f", vocabulary)

	if strings.Contains(gate, "God Package") {
		t.Errorf("the gate printed\n%s\nwant nothing of the vocabulary", gate)
	}
	for output, printed := range map[string]string{
		"the report":   succeed(t, "--all", vocabulary),
		"the document": succeed(t, "--json", "--all", vocabulary),
		"the panel":    panelDocument(t, vocabulary),
	} {
		if !strings.Contains(printed, what) || !strings.Contains(printed, "Low") || strings.Contains(printed, "The package is large") {
			t.Errorf("%s has\n%s\nwant a Low issue with %q", output, printed, what)
		}
	}
}

func TestAPackageOfTypesThatRunsMoreCodeStaysAGodPackageThatCounts(t *testing.T) {
	var stdout, stderr strings.Builder

	status := run([]string{"--check", "--fail-on", "medium", "--min-grade", "f", typesOfAnAPI(t, 701)}, present, &stdout, &stderr)

	if want := "[Medium] God Package: ./api"; status != 1 || !strings.Contains(stdout.String(), want) {
		t.Errorf("the gate exited %d, says %q and printed\n%s\nwant 1 and %q", status, stderr.String(), stdout.String(), want)
	}
}

// panelDocument is what the panel shows of a project.
func panelDocument(t *testing.T, root string) string {
	t.Helper()
	asked, flags := newRequest(present)
	if err := asked.read(flags, []string{"--web", root}); err != nil {
		t.Fatal(err)
	}
	analyzed, err := panelOf(asked, newProgress(io.Discard))
	if err != nil {
		t.Fatal(err)
	}
	return string(analyzed.Document)
}
