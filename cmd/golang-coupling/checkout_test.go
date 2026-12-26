package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// checkoutOf is a clone of the repository made with these options of git.
func checkoutOf(t *testing.T, repository string, options ...string) string {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, repository, append(append([]string{"clone", "--quiet", "--no-local"}, options...), repository, clone)...)
	return clone
}

// wantSaidOnce wants each of these texts once in what the command printed.
func wantSaidOnce(t *testing.T, printed string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if got := strings.Count(printed, text); got != 1 {
			t.Errorf("%q is there %d times, want once:\n%s", text, got, printed)
		}
	}
}

func TestACheckoutThatHasNoLinksAndNoChangeIsToldWithNoChangeAndItsUnreadFilesOnce(t *testing.T) {
	t.Parallel()
	repository := changingShop(t)
	write(t, filepath.Join(repository, "to"), "../rates/now.go")
	link := strings.TrimSpace(git(t, repository, "hash-object", "-w", "to"))
	git(t, repository, "update-index", "--add", "--cacheinfo", "120000,"+link+",internal/web/link.go")
	git(t, repository, "commit", "--quiet", "--message", "a link")

	printed := succeed(t, "--baseline", "HEAD", checkoutOf(t, repository, "-c", "core.symlinks=false"))

	wantSaidOnce(t, printed, "\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 1\n", "\nBalance Score delta (mean of the couplings): 0.000\n",
		"1 file (internal/web/link.go) could not be read or parsed, so the couplings in it are unknown; a gate does not pass on code that could not be read whole.")
	if strings.Contains(printed, "Notes of the baseline:") {
		t.Errorf("the baseline has notes of its own, want none:\n%s", printed)
	}
}

// lookOnlyInCommands makes the checkout of a clone sparse, with the files of cmd and those at the root. Before git 2.37 that has
// to be asked for.
func lookOnlyInCommands(t *testing.T, clone string) {
	t.Helper()
	git(t, clone, "config", "core.sparseCheckoutCone", "true")
	git(t, clone, "sparse-checkout", "set", "cmd")
}

// sparseShop is a clone of the changing shop, made with these options, whose sparse checkout has only its command.
func sparseShop(t *testing.T, options ...string) string {
	t.Helper()
	if len(options) == 0 {
		return copyOfOne(t, "sparse shop", func() string { return newSparseShop(t) })
	}
	return newSparseShop(t, options...)
}

func newSparseShop(t *testing.T, options ...string) string {
	t.Helper()
	repository := changingShop(t)
	write(t, filepath.Join(repository, "cmd", "shop", "main.go"), "package main\n\nvar Port = 80\n\nfunc main() {}\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a command")
	git(t, repository, "config", "uploadpack.allowFilter", "true")
	clone := checkoutOf(t, repository, append([]string{"--sparse"}, options...)...)
	lookOnlyInCommands(t, clone)
	return clone
}

func TestEveryOutputSaysOnceThatTheCheckoutIsSparse(t *testing.T) {
	t.Parallel()
	const note = "2 Go files in 2 directories (internal/rates and internal/web) are not in this checkout, which is sparse, so "
	clone := sparseShop(t)
	for _, flags := range []string{
		"", "--summary", "--json", "--check", "--ai", "--hotspots", "--hotspots --json", "--deps", "--deps --json", "--impact cmd/shop", "--trace Port",
	} {
		t.Run(flags, func(t *testing.T) {
			wantSaidOnce(t, succeed(t, append(strings.Fields(flags), clone)...), note+"the couplings of the code there are unknown")
		})
	}
	wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", clone), note+"what the code there uses and what changed in what it declares are unknown")
	for _, flags := range []string{"", "--summary", "--check", "--ai", "--json"} {
		if printed := succeed(t, append(strings.Fields(flags), clone)...); !strings.Contains(printed, "2 Go file(s) are not in the sparse checkout") {
			t.Errorf("with %q the reason of the grade is not that the checkout is sparse:\n%s", flags, printed)
		}
	}
}

// A point is read as the revision of a comparison is, so the newest one of a clean tree is what the summary says of it.
func TestTheNewestPointOfTheSeriesHasTheGradeOfTheSummary(t *testing.T) {
	t.Parallel()
	generates := projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", ".gitignore": "gen/\n", ".coupling.toml": "[subdomains]\ncore = ['gen']\n",
		"web/web.go": "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Set() { gen.X = 1 }\n", "main.go": "package main\n\nfunc main() {}\n",
	})
	git(t, generates, "init", "--quiet", "--initial-branch=main")
	git(t, generates, "add", "--all")
	git(t, generates, "commit", "--quiet", "--message", "a shop")
	write(t, filepath.Join(generates, "gen", "g.go"), "package gen\n\nvar X int\n")
	for name, test := range map[string]struct{ root, summary, point, note string }{
		"code that git ignores": {
			generates, "\nGrade: D (from the issues) | Balance Score (mean of the couplings): 0.00/1.00 | Packages: 3\n", "  D      0.000         3          1        0  ",
			"\n  - 1 file that no revision has was taken with what the checkout has now, so what changed in such a file, and whether it was there at the time, " +
				"is not told: 1 that git ignores (gen/g.go).\n",
		},
		"a sparse checkout": {
			sparseShop(t), "\nGrade: B (from the issues) | Balance Score (mean of the couplings): 1.00/1.00 | Packages: 1\n", "  B*     1.000         1          0        0  ",
			"\n  - 2 Go files in 2 directories (internal/rates and internal/web) are not in this checkout, which is sparse, ",
		},
	} {
		t.Run(name, func(t *testing.T) {
			wantSaidOnce(t, succeed(t, "--summary", test.root), test.summary)
			wantSaidOnce(t, succeed(t, "--history=1", test.root), test.point, test.note)
			wantSaidOnce(t, succeed(t, "--history=1", "--json", test.root), strings.TrimSpace(strings.TrimPrefix(test.note, "\n  - ")))
		})
	}
}

// Git tells of the commit where a shallow clone starts the files that it has, and not which of them it changed.
func TestTheSeriesOfAShallowCloneSaysThatWhatItsFirstCommitChangedIsNotKnown(t *testing.T) {
	t.Parallel()
	const counted = "The first of them is counted, although it may have changed none of these files: this shallow clone starts there, and does not have what it changed.\n"
	repository := changingShop(t)
	commit := func(file, content string) {
		write(t, filepath.Join(repository, file), content)
		git(t, repository, "add", "--all")
		git(t, repository, "commit", "--quiet", "--message", "a change")
	}
	commit("README.md", "A shop.\n")
	commit("main.go", "package main\n")
	for depth, want := range map[string]string{
		"1": "\n1 of 1 commit of the branch", "2": "\n2 of 2 commits of the branch",
	} {
		printed := succeed(t, "--history", checkoutOf(t, repository, "--depth="+depth))

		wantSaidOnce(t, printed, want, "of history before it.\n"+counted, "\n  - The history starts at ")
	}
	if printed := succeed(t, "--history", repository); strings.Contains(printed, counted) {
		t.Errorf("the whole repository is taken for a shallow clone:\n%s", printed)
	}
	commit("only.md", "")
	git(t, repository, "rm", "--quiet", "-r", "internal", "main.go", "go.mod")
	commit("other.md", "")
	commit("go.mod", shop["go.mod"])
	commit("main.go", "package main\n")
	if printed := succeed(t, "--history", checkoutOf(t, repository, "--depth=3")); strings.Contains(printed, counted) || !strings.Contains(printed, "\n2 of 2 commits") {
		t.Errorf("a first commit with no Go file, which changed none, is counted:\n%s", printed)
	}
}

func TestAChangedFileThatASparseCheckoutLeavesOutIsToldOnceWithThatReason(t *testing.T) {
	t.Parallel()
	repository := changingShop(t)
	write(t, filepath.Join(repository, "cmd", "shop", "main.go"), "package main\n\nfunc main() {}\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a command")
	write(t, filepath.Join(repository, "internal", "web", "new.go"), "package web\n\nfunc New() {}\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a change")
	clone := checkoutOf(t, repository, "--sparse")
	lookOnlyInCommands(t, clone)

	printed := succeed(t, "--changed-since", "HEAD~1", clone)

	wantSaidOnce(t, printed, "\n  Changed files that were not compared:\n    - 1 file that is not in this checkout, which is sparse: internal/web/new.go\n", "internal/web/new.go")
	wantSaidOnce(t, strings.Join(strings.Fields(succeed(t, "--changed-since", "HEAD~1", "--json", clone)), ""),
		`"files_not_compared":[{"reason":"not-checked-out","files":["internal/web/new.go"]}]`)
}

// In the clone that a workflow makes with a filter and a sparse checkout, the files that the checkout has are all there is.
func TestASparseCheckoutWithNoChangeIsToldWithNoChange(t *testing.T) {
	t.Parallel()
	const note = "2 Go files in 2 directories (internal/rates and internal/web) are not in this checkout, which is sparse, "
	for name, options := range map[string][]string{"a clone": nil, "a partial clone": {"--filter=blob:none"}} {
		t.Run(name, func(t *testing.T) {
			clone := sparseShop(t, options...)
			before := sumsOf(t, clone)

			printed := succeed(t, "--baseline", "HEAD", clone)
			document := succeed(t, "--baseline", "HEAD", "--json", clone)
			gate := succeed(t, "--check", "--baseline", "HEAD", clone)

			wantSaidOnce(t, printed, "\nGrade: B -> B\n0 internal couplings, and 2 Go file(s) are not in the sparse checkout: too little data",
				"\nBalance Score delta (mean of the couplings): 0.000\n", "\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 0\n", note)
			wantSaidOnce(t, document, note, `"baseline_notes": []`)
			wantSaidOnce(t, gate, note)
			if after := sumsOf(t, clone); !maps.Equal(after, before) {
				t.Errorf("the clone has %d files, and there were %d: want each as it was", len(after), len(before))
			}
		})
	}
}

func TestAReviewTellsWhatChangedOnlyInWhatTheCheckoutHas(t *testing.T) {
	t.Parallel()
	repository := changingShop(t)
	git(t, repository, "mv", "internal/web", "internal/site")
	write(t, filepath.Join(repository, "cmd", "shop", "main.go"), "package main\n\nfunc main() {}\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a move")
	clone := checkoutOf(t, repository, "--sparse")
	lookOnlyInCommands(t, clone)

	printed := succeed(t, "--changed-since", "HEAD~1", "--all", clone)

	if strings.Contains(printed, "(the package is gone)") || strings.Contains(printed, "\n./internal/") {
		t.Errorf("the review tells of a package that the checkout does not have:\n%s", printed)
	}
	wantSaidOnce(t, printed, "(internal/rates and internal/site) are not in this checkout, which is sparse, so ")
}

// The package has its issue where it is now, which the checkout does not have.
func TestAnIssueToldAsResolvedMayBeInTheFilesThatASparseCheckoutLeavesOut(t *testing.T) {
	t.Parallel()
	const note = "  - 1 issue of the baseline is told as resolved, and may be in the Go files that are not in this checkout, which is sparse.\n"
	repository := changingShop(t)
	git(t, repository, "mv", "internal/web", "site")
	git(t, repository, "commit", "--quiet", "--message", "a move")
	sparse, inPlace := checkoutOf(t, repository), checkoutOf(t, repository)
	git(t, sparse, "config", "core.sparseCheckoutCone", "true")
	git(t, sparse, "sparse-checkout", "set", "internal")
	git(t, inPlace, "rm", "--quiet", "-r", "site")

	diff := succeed(t, "--baseline", "HEAD~1", "--all", sparse)
	wantSaidOnce(t, diff, "\n  Resolved: 1\n", "\nNotes of the baseline:\n"+note)
	wantSaidOnce(t, succeed(t, "--check", "--baseline", "HEAD~1", sparse), "\nNotes of the baseline:\n"+note)
	wantSaidOnce(t, succeed(t, "--baseline", "HEAD~1", "--json", sparse), strings.TrimPrefix(strings.TrimSpace(note), "- "))
	for _, printed := range []string{
		succeed(t, "--baseline", "HEAD~1", "--all", inPlace), // the whole of it was read
		succeed(t, "--baseline", "HEAD", "--all", sparse),    // and here nothing is resolved
	} {
		if strings.Contains(printed, "told as resolved") {
			t.Errorf("an issue is told as one that may be elsewhere, want none:\n%s", printed)
		}
	}
}

// shopWithASubmodule is a repository whose library is in a submodule, with its command changed since v1, and a clone of it that
// does not have the submodule. These files are over those that it has.
func shopWithASubmodule(t *testing.T, files map[string]string) (whole, clone string) {
	t.Helper()
	library, whole := projectOf(t, map[string]string{
		"go.mod": "module example.com/lib\n", "lib.go": "package lib\n\nimport \"example.com/lib/state\"\n\nfunc Set() { state.X = 1 }\n", "state/state.go": "package state\n\nvar X int\n",
	}), projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "main.go": "package main\n\nfunc main() {}\n", "web/web.go": "package web\n\nvar Port int\n",
	})
	for file, content := range files {
		write(t, filepath.Join(whole, filepath.FromSlash(file)), content)
	}
	for _, repository := range []string{library, whole} {
		git(t, repository, "init", "--quiet", "--initial-branch=main")
		git(t, repository, "add", "--all")
		git(t, repository, "commit", "--quiet", "--message", "a start")
	}
	git(t, whole, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", library, "lib")
	git(t, whole, "commit", "--quiet", "--message", "a library")
	git(t, whole, "tag", "v1")
	write(t, filepath.Join(whole, "more.go"), "package main\n\nvar more = 1\n")
	git(t, whole, "add", "--all")
	git(t, whole, "commit", "--quiet", "--message", "more")
	return whole, checkoutOf(t, whole)
}

func TestEveryOutputSaysOnceWhichSubmodulesAreNotCheckedOut(t *testing.T) {
	t.Parallel()
	const start = "1 submodule (lib) is not checked out, and nothing that was read (a go.work above the repository is not) says that the project is built with what is there: a module in it would not be read " +
		"as one of the project, and "
	const end = " unknown if any of it is Go with no go.mod of its own; have it with "
	const unused = "1 module (lib) of another repository, as a submodule is, was not read as one of the project, because "
	whole, clone := shopWithASubmodule(t, nil)
	for _, flags := range []string{
		"", "--summary", "--json", "--check", "--ai", "--hotspots", "--hotspots --json", "--deps", "--deps --json", "--impact web", "--trace Port",
	} {
		t.Run(flags, func(t *testing.T) {
			before := sumsOf(t, clone)
			wantSaidOnce(t, succeed(t, append(strings.Fields(flags), clone)...), start+"the couplings of the code there are"+end)
			wantSaidOnce(t, succeed(t, append(strings.Fields(flags), whole)...), unused)
			if after := sumsOf(t, clone); !maps.Equal(after, before) {
				t.Errorf("the clone has %d files, and there were %d: want each as it was", len(after), len(before))
			}
		})
	}
	for _, flags := range []string{"--changed-since v1", "--changed-since v1 --json"} {
		wantSaidOnce(t, succeed(t, append(strings.Fields(flags), clone)...), start+"what the code there uses and what changed in what it declares are"+end)
		wantSaidOnce(t, succeed(t, append(strings.Fields(flags), whole)...), unused)
	}
}

// The uses of a name that was removed are those of the revision, which lacks the same submodule as the checkout, and is not built
// with the one that the checkout has.
func TestAReviewThatReadsTheRevisionSaysOnceWhichSubmoduleWasNotRead(t *testing.T) {
	t.Parallel()
	whole, clone := shopWithASubmodule(t, nil)
	for repository, note := range map[string]string{whole: "1 module (lib) of another repository", clone: "1 submodule (lib) is not checked out"} {
		write(t, filepath.Join(repository, "web", "web.go"), "package web\n")

		printed := succeed(t, "--changed-since", "v1", repository)

		wantSaidOnce(t, printed, "- Port (variable) - web/web.go:3 at v1\n", note)
		if strings.Contains(printed, "Notes of v1") {
			t.Errorf("the review tells of the revision what it tells of now:\n%s", printed)
		}
	}
}

func TestEveryOutputSaysOnceWhichPackageThatIsImportedWasNotRead(t *testing.T) {
	t.Parallel()
	const start = "1 package of the project (./gen) that the code imports was not read, because no Go file of it was found to read, so "
	root := projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "main.go": "package main\n\nimport \"example.com/shop/web\"\n\nfunc main() { web.Set() }\n",
		"web/web.go": "package web\n\nimport \"example.com/shop/gen\"\n\nvar Port int\n\nfunc Set() { gen.X = Port }\n",
	})
	git(t, root, "init", "--quiet", "--initial-branch=main")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a start")
	for _, flags := range []string{
		"", "--summary", "--json", "--check", "--ai", "--hotspots", "--hotspots --json", "--deps", "--deps --json", "--impact web", "--trace Port",
		"--baseline HEAD", "--baseline HEAD --json", "--check --baseline HEAD",
	} {
		t.Run(flags, func(t *testing.T) {
			wantSaidOnce(t, succeed(t, append(strings.Fields(flags), root)...), start+"the couplings of the code there are unknown; generate it, or ")
		})
	}
	write(t, filepath.Join(root, "web", "web.go"), "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Set() { gen.X = 1 }\n")
	wantSaidOnce(t, succeed(t, "--changed-since", "HEAD", root), start+"what the code there uses and what changed in what it declares are unknown; ")
}

// exits runs the command, which has to end with this code, and gives what it printed.
func exits(t *testing.T, code int, args ...string) string {
	t.Helper()
	var stdout, stderr strings.Builder
	if status := run(args, present, &stdout, &stderr); status != code || stderr.Len() != 0 {
		t.Fatalf("golang-coupling %v exited %d, error output %q; want %d and nothing", args, status, stderr.String(), code)
	}
	return stdout.String()
}

// Twelve packages with no issue, and a library with one that is graded, in a submodule.
func TestCodeInASubmoduleThatIsNotCheckedOutKeepsTheGradeAtABAtBest(t *testing.T) {
	t.Parallel()
	files, imports, calls := map[string]string{}, "", ""
	for i := range 12 {
		name := fmt.Sprintf("p%d", i)
		files[name+"/p.go"] = "package " + name + "\n\nfunc Do() {}\n"
		imports, calls = imports+"\t\"example.com/shop/"+name+"\"\n", calls+"\t"+name+".Do()\n"
	}
	files["main.go"] = "package main\n\nimport (\n" + imports + ")\n\nfunc main() {\n" + calls + "}\n"
	const note = "1 submodule (lib) with which the project is built is not checked out, "
	const capped = "1 submodule(s) with Go code of the project were not read: too little data to certify balance; grade capped at B."
	t.Run("the project is built with it", func(t *testing.T) {
		files["go.mod"] = "module example.com/shop\n\nrequire example.com/lib v0.0.0\n\nreplace example.com/lib => ./lib\n"
		files["web/web.go"] = "package web\n\nimport \"example.com/lib\"\n\nvar Port int\n\nfunc Set() { lib.Set() }\n"
		whole, clone := shopWithASubmodule(t, files)

		wantSaidOnce(t, succeed(t, "--summary", whole), "\nGrade: D (from the issues) | ", "\n  - [High] Global Complexity: ./lib → ./lib/state\n")
		exits(t, 1, "--check", whole)
		wantSaidOnce(t, succeed(t, "--summary", clone), "\nGrade: B (from the issues) | ", "\nWhy this grade: "+capped, note)
		wantSaidOnce(t, exits(t, 0, "--check", clone), note)
		wantSaidOnce(t, exits(t, 1, "--check", "--min-grade", "A", clone), note)
		wantSaidOnce(t, succeed(t, "--baseline", "HEAD", clone), "\nGrade: B -> B\n"+capped+"\nBalance Score delta (mean of the couplings): 0.000\n",
			"\n  New: 0\n  Resolved: 0\n  Worsened: 0\n  Unchanged: 0\n", note)
		wantSaidOnce(t, exits(t, 0, "--check", "--baseline", "HEAD", clone), note)
		wantSaidOnce(t, succeed(t, "--history=1", clone), "  B*     1.000        14 ", "or with code in a submodule that was not read, it is a B at best", note)
	})
	t.Run("nothing says that the project is built with it", func(t *testing.T) {
		files["go.mod"] = "module example.com/shop\n\nrequire example.com/lib v1.0.0\n"
		whole, clone := shopWithASubmodule(t, files)

		for place, note := range map[string]string{whole: "1 module (lib) of another repository, ", clone: "1 submodule (lib) is not checked out, and "} {
			wantSaidOnce(t, succeed(t, "--summary", place), "\nGrade: A (from the issues) | Balance Score (mean of the couplings): 1.00/1.00 | Packages: 14\n", note)
			wantSaidOnce(t, succeed(t, "--baseline", "HEAD", place), "\nGrade: A -> A\n", note)
			wantSaidOnce(t, succeed(t, "--history=1", place), "  A      1.000        14 ", note)
			wantSaidOnce(t, succeed(t, "--deps", place), "\n1. example.com/lib (version: v1.0.0; ", note)
		}
	})
}
