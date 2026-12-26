package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// In a project where only a document changed since the revision, one analysis may tell both sides, and with a comment in the code each side has its
// own. What a gate says of errors of types is the same in the two, and as without a comparison.
func TestAGateSaysTheSameOfAnErrorOfTypesInAComparisonWhereNoCodeChanged(t *testing.T) {
	t.Parallel()
	const s = "package app\n\n// S is one.\ntype S struct{}\n\n"
	const opens = "package app\n\nfunc (s *S) open() {}\n"
	for name, test := range map[string]struct {
		files    map[string]string
		isPassed bool
		says     string
	}{
		"an error beside a method of each system": {files: map[string]string{
			"app/a.go": s + "// F writes.\nfunc (s *S) F(store int) { store.State.N = 1 }\n", "app/z_linux.go": opens, "app/z_windows.go": opens,
		}, says: "1 package (./app) has errors of types"},
		"a method of another system": {files: map[string]string{
			"app/a.go": s + "// F opens.\nfunc (s *S) F() { s.open() }\n", "app/z_windows.go": opens,
		}, isPassed: true, says: "(app/z_windows.go)"},
		"a name of its tests": {files: map[string]string{
			"app/a.go": "package app\n\n// F opens.\nfunc F() int { return open() }\n", "app/a_test.go": "package app\n\nfunc open() int { return 1 }\n",
		}, isPassed: true, says: "1 package (./app) uses a name that only its own test files declare"},
		"the programs of one directory": {files: map[string]string{
			"tools/a.go": "package main\n\nfunc main() {}\n", "tools/b.go": "package main\n\nfunc main() {}\n",
		}, isPassed: true, says: "1 directory (./tools) has several programs"},
	} {
		for _, changed := range []string{"README.md", "kit/k.go"} {
			t.Run(name+" and "+changed, func(t *testing.T) {
				t.Parallel()
				files := writingShop(test.files)
				root := repositoryOf(t, files)
				write(t, filepath.Join(root, filepath.FromSlash(changed)), files[changed]+"\n// More.\n")
				git(t, root, "add", "--all")
				git(t, root, "commit", "--quiet", "--message", "more")

				for flags, isGate := range map[string]bool{
					"--check --min-grade F": true, "--check --baseline HEAD~1": true, "--check --baseline HEAD~1 --fail-on low": true, "--changed-since HEAD~1": false, "--changed-since HEAD~1 --json": false,
				} {
					var stdout, stderr strings.Builder
					code := run(append(strings.Fields(flags), root), present, &stdout, &stderr)
					if want := isGate && !test.isPassed; (code == exitNotPassed) != want || stderr.Len() > 0 || !strings.Contains(stdout.String(), test.says) {
						t.Errorf("%s exits with %d and prints\n%s%s\nwant a gate that fails: %t, and %q", flags, code, stdout.String(), stderr.String(), want, test.says)
					}
					if !isGate {
						isOne := strings.Contains(stdout.String(), "nothing that the analysis reads changed since") || strings.Contains(stdout.String(), fmt.Sprintf("%q: true", "are_those_of_revision"))
						if want := changed == "README.md"; isOne != want {
							t.Errorf("%s tells both sides by one analysis: %t, want %t", flags, isOne, want)
						}
					}
				}
			})
		}
	}
}
