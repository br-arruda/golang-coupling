package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheGateIsPrintedAndAProjectBelowItExitsWithOne(t *testing.T) {
	root := projectOf(t, shop) // a D with one High issue
	lenient := filepath.Join(root, "lenient.toml")
	write(t, lenient, "[subdomains]\ngeneric = ['**']\n")
	t.Chdir(root)
	for _, test := range []struct {
		args   []string
		status int
		blocks string // the last lines
	}{
		{nil, 1, "Blocking Issues:\n  - Grade D is below minimum C\n"},
		{[]string{"."}, 1, "Blocking Issues:\n  - Grade D is below minimum C\n"},
		{[]string{"-c", lenient}, 0, ""},

		{[]string{"--min-grade", "D"}, 0, ""},
		{[]string{"--min-grade=d"}, 0, ""},
		{[]string{"--min-grade", "B"}, 1, "Blocking Issues:\n  - Grade D is below minimum B\n"},
		{[]string{"--min-grade", "F"}, 0, ""},
		{[]string{"--max-critical", "7"}, 1, "Blocking Issues:\n  - Grade D is below minimum C\n"},
		{[]string{"--fail-on", "critical"}, 1, "Blocking Issues:\n  - Grade D is below minimum C\n"},
		{[]string{"--fail-on", "HIGH"}, 1, "Blocking Issues:\n  - Grade D is below minimum C\n  - 1 issue at High severity or higher\n    - [High] Global Complexity: ./internal/web → ./internal/rates\n"},
		{[]string{"--fail-on", "medium", "-c", lenient}, 0, ""},
		{[]string{"--fail-on", "low", "-c", lenient}, 1, "Blocking Issues:\n  - 1 issue at Low severity or higher\n    - [Low] Global Complexity: ./internal/web → ./internal/rates\n"},
		{[]string{"--min-grade", "a", "--max-critical", "0", "--fail-on", "high"}, 1,
			"Blocking Issues:\n  - Grade D is below minimum A\n  - 1 issue at High severity or higher\n    - [High] Global Complexity: ./internal/web → ./internal/rates\n"},
	} {
		var stdout, stderr strings.Builder

		status := run(append([]string{"--check"}, test.args...), present, &stdout, &stderr)

		told, _, isClosed := strings.Cut(stdout.String(), "\nNot Analyzed (blind spots):\n")
		gate, blocks, _ := strings.Cut(told, "Blocking Issues:\n")
		if status != test.status || stderr.Len() != 0 || !isClosed || !strings.HasPrefix(gate, "Coupling Quality Gate\n") ||
			blocks != strings.TrimPrefix(test.blocks, "Blocking Issues:\n") {
			t.Errorf("golang-coupling --check %v exited %d, says %q and printed\n%s\nwant %d, nothing and the gate, with\n%s",
				test.args, status, stderr.String(), stdout.String(), test.status, test.blocks)
		}
	}
}

// No issue that the analysis finds is Critical today, so the number that reaches the gate is not seen in what is printed.
func TestTheNumberOfCriticalIssuesToAllowReachesTheGate(t *testing.T) {
	for _, want := range []uint{0, 3} {
		asked, flags := newRequest(present)

		err := asked.read(flags, []string{"--check", fmt.Sprintf("--max-critical=%d", want)})

		if got := asked.gate.MaxCritical; err != nil || got == nil || *got != want {
			t.Errorf("--max-critical=%d gives the gate %+v (error %v)", want, asked.gate, err)
		}
	}
}

func TestTheGateJudgesTheAnalysisThatTheOtherFlagsAskFor(t *testing.T) {
	t.Parallel()
	root := changingShop(t)
	write(t, filepath.Join(root, "internal", "tax", "tax.go"), "package tax\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Of() int { return rates.Current }\n")
	write(t, filepath.Join(root, "internal", "web", "page.go"), "package web\n\nimport \"example.com/shop/internal/tax\"\n\nfunc Page() int { return tax.Of() }\n")
	const none = "  Balance Score (mean of the couplings): 1.00/1.00\n  Critical issues: 0\n  High issues: 0\n  Medium issues: 0\n"
	const high = "  Balance Score (mean of the couplings): 0.67/1.00\n  Critical issues: 0\n  High issues: 1\n  Medium issues: 0\n"
	const cascade = "    - [High] Cascading Change Risk: ./internal/web → ./internal/rates\n"
	for _, test := range []struct{ flag, metrics, blocks string }{
		{"--git-months=4", high, "1 issue at Low severity or higher\n" + cascade},
		{"--git-months=2", none, "1 issue at Low severity or higher\n    - [Low] Global Complexity: ./internal/web → ./internal/rates\n"},
		{"--max-deps=1", high, "2 issues at Low severity or higher\n" + cascade + "    - [Low] High Efferent Coupling: ./internal/web → 2 dependencies\n"},
		{"--max-dependents=1", "  Balance Score (mean of the couplings): 0.67/1.00\n  Critical issues: 0\n  High issues: 1\n  Medium issues: 1\n",
			"2 issues at Low severity or higher\n" + cascade + "    - [Medium] High Afferent Coupling: 2 dependents → ./internal/rates\n"},
	} {
		var stdout, stderr strings.Builder

		run([]string{"--check", "--min-grade", "F", "--fail-on", "low", test.flag, root}, present, &stdout, &stderr)

		want := "\nMetrics:\n" + test.metrics + "\nBlocking Issues:\n  - " + test.blocks + "\nNot Analyzed"
		if !strings.Contains(stdout.String(), want) || stderr.Len() != 0 {
			t.Errorf("with %s the gate is\n%s\nand the error output is %q; want it to contain\n%s", test.flag, stdout.String(), stderr.String(), want)
		}
	}
}

func TestTheGateSaysThatTheHistoryWasNotReadAndDescribesTheBlindSpotsWhenAsked(t *testing.T) {
	root := projectOf(t, shop)
	const lost = "\nRun-specific notes:\n  - The history was not read because the directory is not in a git repository, "
	for _, test := range []struct {
		args          []string
		shows, leaves string
	}{
		{nil, "see --blind-spots", "- dynamic-connascence: "},
		{[]string{"--blind-spots"}, "- dynamic-connascence: ", "see --blind-spots"},
	} {
		printed := succeed(t, append(test.args, "--check", "--min-grade", "D", root)...)

		if !strings.Contains(printed, lost) || !strings.Contains(printed, test.shows) || strings.Contains(printed, test.leaves) {
			t.Errorf("golang-coupling --check %v printed\n%s\nwant it to contain %q and %q, and not %q", test.args, printed, lost, test.shows, test.leaves)
		}
	}
}

func TestAGateIsSavedInAFileWithTheSameExitCode(t *testing.T) {
	root := projectOf(t, shop)
	for grade, want := range map[string]int{"A": 1, "F": 0} {
		file := filepath.Join(t.TempDir(), "gate.txt")
		var stdout, stderr strings.Builder

		status := run([]string{"--check", "--min-grade", grade, "--output", file, root}, present, &stdout, &stderr)

		saved, err := os.ReadFile(file)
		if status != want || stdout.Len() != 0 || stderr.Len() != 0 || err != nil || !strings.HasPrefix(string(saved), "Coupling Quality Gate\n") {
			t.Errorf("a gate that asks for %s exited %d, printed %q, says %q and saved (error %v)\n%s\nwant %d, nothing and the gate in the file",
				grade, status, stdout.String(), stderr.String(), err, saved, want)
		}
	}
}

func TestAnErrorIsNotTakenForAGateThatFails(t *testing.T) {
	var stdout, stderr strings.Builder

	status := run([]string{"--check", filepath.Join(t.TempDir(), "missing")}, present, &stdout, &stderr)

	if status != 1 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "golang-coupling: the path does not exist: ") {
		t.Errorf("the gate of a path that does not exist exited %d, printed %q and says %q; want 1, nothing and that it does not exist",
			status, stdout.String(), stderr.String())
	}
}
