package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTheTraceOfANameGoesWithTheFlagsOfTheAnalysisAndOfTheOutput(t *testing.T) {
	root, file := projectOf(t, shop), filepath.Join(t.TempDir(), "trace.txt")
	configuration := filepath.Join(root, "stable.toml")
	write(t, configuration, "[subdomains]\ngeneric = ['internal/gone']\n")
	args := []string{"--trace", "Current", "--no-git", "--git-months", "2", "--blind-spots", "--config", configuration, root}

	if printed := succeed(t, append(args, "--output", file)...); printed != "" {
		t.Errorf("with a file the command printed %q, want nothing", printed)
	}

	want := succeed(t, args...)
	wantOnly(t, file, want)
	for _, part := range []string{
		"Dependency Trace: Current\n", "\n   ./internal/rates (variable) - internal/rates/now.go:3\n",
		"\n      🟠 Reset (VariableWrite, Functional) - internal/web/web.go:5\n", "it was turned off", "internal/gone", "dynamic-connascence: ",
	} {
		if !strings.Contains(want, part) {
			t.Errorf("golang-coupling %v printed\n%s\nwant it to contain %q", args, want, part)
		}
	}
}

func TestANameWithItsPackageInFrontIsTraced(t *testing.T) {
	root := projectOf(t, shop)
	for _, name := range []string{"./internal/rates.Current", "internal/rates.Current", "example.com/shop/internal/rates.Current"} {
		if printed := succeed(t, "--trace", name, root); !strings.Contains(printed, "Depended by (1 items)") {
			t.Errorf("golang-coupling --trace %s printed\n%s\nwant one use", name, printed)
		}
	}
}

func TestANameThatNothingDeclaresIsToldAndExitsWithOne(t *testing.T) {
	root := projectOf(t, shop)
	var stdout, stderr strings.Builder

	status := run([]string{"--trace", "current", root}, present, &stdout, &stderr)

	const says, suggests = "Item 'current' not found: ", "Similar items:\n  - Current (variable in ./internal/rates)\n"
	if status != 1 || stderr.Len() != 0 || !strings.HasPrefix(stdout.String(), says) || !strings.Contains(stdout.String(), suggests) {
		t.Errorf("the command exited %d, says %q and printed\n%s\nwant 1, nothing, %q and %q", status, stderr.String(), stdout.String(), says, suggests)
	}
}
