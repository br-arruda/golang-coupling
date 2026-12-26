package analysis_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// tiedByCommits are two packages with a file each, which a test changes together so that only the history ties them.
var tiedByCommits = map[string]string{
	"go.mod": "module example.com/shop\n\ngo 1.24\n", "guide.md": "A shop.\n", "web/web.go": writesTheGenerated,
	"gen/gen.go": "package gen\n\nvar X int\n", "tax/tax.go": "package tax\n\nconst Rate = 1\n", "tax/tax_test.go": "package tax\n",
	"fee/fee.go": "package fee\n\nconst Fee = 1\n", ".gitignore": "/made/\n", "fee/testdata/a/a.go": "package a\n",
}

// rate has another number in both files that change together.
func rate(number int) map[string]string {
	return map[string]string{"tax/tax.go": fmt.Sprintf("package tax\n\nconst Rate = %d\n", number), "fee/fee.go": fmt.Sprintf("package fee\n\nconst Fee = %d\n", number)}
}

// issuesSince compares the issues of now with those that the analysis of the revision has, which the review gives or, for the
// comparison with a baseline, is always made.
func issuesSince(t *testing.T, options analysis.Options, name string) (isOfRevision bool, byReview, byBaseline balance.Comparison) {
	t.Helper()
	options.AllIssues = true
	if options.Present.IsZero() {
		options.Present = present
	}
	revision, err := analysis.RevisionOf(options, name)
	if err != nil {
		t.Fatal(err)
	}
	now, err := revision.Now()
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := revision.Run(realDirectory(t), now)
	if err != nil {
		t.Fatal(err)
	}
	if now, err = revision.Now(); err != nil { // the one above has learned of the past from the baseline
		t.Fatal(err)
	}
	found, then, err := revision.Review(realDirectory(t), now)
	if err != nil {
		t.Fatal(err)
	}
	return found.IssuesOfRevision, balance.Compare(then.Report, now.Report), balance.Compare(baseline.Report, now.Report)
}

// The comparison that is always made in full says what is right, and the case what there is to find where only the history or the
// content of a file tells.
func TestTheIssuesAreThoseOfTheRevisionOnlyWhereNothingThatIsReadChanged(t *testing.T) {
	t.Parallel()
	const isOne, isNone = true, false
	writes := func(files map[string]string) func(t *testing.T, root string) {
		return func(t *testing.T, root string) {
			t.Helper()
			for name, content := range files {
				write(t, filepath.Join(root, filepath.FromSlash(name)), content)
			}
		}
	}
	commits := func(files ...map[string]string) func(t *testing.T, root string) {
		return func(t *testing.T, root string) {
			t.Helper()
			for _, each := range files {
				commitFiles(t, root, each)
			}
		}
	}
	runs := func(commands ...string) func(t *testing.T, root string) {
		return func(t *testing.T, root string) {
			t.Helper()
			for _, each := range commands {
				git(t, root, strings.Fields(each)...)
			}
		}
	}
	const more = "package tax\n\nimport \"example.com/shop/gen\"\n\nconst Rate = 1\n\nfunc Set() { gen.X = 1 }\n"
	for name, test := range map[string]struct {
		change       func(t *testing.T, root string)
		isOfRevision bool
		// isNew is whether the change brings an issue.
		isNew   bool
		options analysis.Options
	}{
		"nothing at all":                            {runs(), isOne, false, analysis.Options{}},
		"a document":                                {writes(map[string]string{"guide.md": "A larger shop.\n", "docs/more.md": "More.\n"}), isOne, false, analysis.Options{}},
		"commits of documents and of a go.sum":      {commits(map[string]string{"guide.md": "A larger shop.\n"}, map[string]string{"go.sum": "example.org/a v1.0.0 h1:a=\n"}), isOne, false, analysis.Options{}},
		"a document, with the history turned off":   {writes(map[string]string{"guide.md": "A larger shop.\n"}), isNone, false, analysis.Options{WithoutHistory: true}},
		"a document, with a history with no commit": {writes(map[string]string{"guide.md": "A larger shop.\n"}), isOne, false, analysis.Options{Present: present.AddDate(9, 0, 0)}},
		"a document, with neither":                  {writes(map[string]string{"guide.md": "A larger shop.\n"}), isNone, false, analysis.Options{Present: present.AddDate(9, 0, 0), WithoutHistory: true}},
		"a Go file":                                 {writes(map[string]string{"tax/tax.go": more}), isNone, true, analysis.Options{}},
		"a comment in a Go file":                    {writes(map[string]string{"tax/tax.go": tiedByCommits["tax/tax.go"] + "\n// Rate is known.\n"}), isNone, false, analysis.Options{}},
		"a test":                                    {writes(map[string]string{"tax/tax_test.go": "package tax\n\nimport _ \"example.com/shop/fee\"\n"}), isNone, false, analysis.Options{}},
		"a Go file that is new":                     {writes(map[string]string{"tax/more.go": strings.Replace(more, "const Rate = 1", "", 1)}), isNone, true, analysis.Options{}},
		"a Go file that git ignores":                {writes(map[string]string{"made/made.go": strings.Replace(more, "package tax", "package made", 1)}), isNone, false, analysis.Options{}},
		"a Go file that is gone":                    {runs("rm --quiet fee/fee.go"), isNone, false, analysis.Options{}},
		"a Go file that Go passes over":             {writes(map[string]string{"fee/testdata/a/a.go": "package a\n\nconst A = 1\n"}), isNone, false, analysis.Options{}},
		"a go.mod":                                  {writes(map[string]string{"go.mod": "module example.com/shop\n\ngo 1.25\n"}), isNone, false, analysis.Options{}},
		"a go.mod that is new":                      {writes(map[string]string{"tax/go.mod": "module example.com/tax\n"}), isNone, false, analysis.Options{}},
		"a go.work":                                 {writes(map[string]string{"go.work": "go 1.24\n\nuse .\n"}), isNone, false, analysis.Options{}},
		"a configuration":                           {writes(map[string]string{".coupling.toml": "[subdomains]\ncore = ['gen']\n"}), isNone, false, analysis.Options{}},
		"a link to a directory, with the name of another version of the module": {func(t *testing.T, root string) {
			t.Helper()
			if err := os.Symlink("gen", filepath.Join(root, "v2")); err != nil {
				t.Skipf("this system does not let the tests make a link: %v", err)
			}
		}, isNone, false, analysis.Options{}},
		"the submodules": {writes(map[string]string{".gitmodules": "[submodule \"a\"]\n\tpath = a\n\turl = ../a\n"}), isNone, false, analysis.Options{}},
		"a directory of another version of the module": {writes(map[string]string{"v2/guide.md": "The second.\n"}), isNone, false, analysis.Options{}},
		"a file with such a name":                      {writes(map[string]string{"v2": "The second.\n"}), isOne, false, analysis.Options{}},
		"a directory with such a name in another one":  {writes(map[string]string{"web/v2/guide.md": "The second.\n"}), isOne, false, analysis.Options{}},
		"commits that were put back":                   {commits(rate(2), rate(3), rate(4), rate(1)), isNone, true, analysis.Options{}},
		"commits of what Go passes over, put back":     {commits(map[string]string{"fee/testdata/a/a.go": "package a\n\nconst A = 1\n"}, map[string]string{"fee/testdata/a/a.go": "package a\n"}), isNone, false, analysis.Options{}},
		"a file that git takes as unchanged": {func(t *testing.T, root string) {
			t.Helper()
			git(t, root, "update-index", "--assume-unchanged", "tax/tax.go")
			write(t, filepath.Join(root, "tax", "tax.go"), more)
		}, isNone, true, analysis.Options{}},
		"a revision of another branch, beside documents": {runs(
			"switch --quiet --create other", "commit --quiet --allow-empty --message other", "tag --force first", "switch --quiet -", "commit --quiet --allow-empty --message more",
		), isNone, false, analysis.Options{}},
		"a revision that is no ancestor": {runs("switch --quiet --orphan other", "commit --quiet --allow-empty --message other", "checkout --quiet first -- .", "commit --quiet --message other"), isNone, false, analysis.Options{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := repositoryOf(t, tiedByCommits)
			git(t, root, "tag", "first")
			test.change(t, root)
			test.options.Path = root

			isOfRevision, byReview, byBaseline := issuesSince(t, test.options, "first")

			if isOfRevision != test.isOfRevision {
				t.Errorf("that the issues are those of the revision is %t, want %t", isOfRevision, test.isOfRevision)
			}
			if !reflect.DeepEqual(byReview, byBaseline) {
				t.Errorf("the review compares\n%+v\nwant what the whole comparison gives\n%+v", byReview, byBaseline)
			}
			if isNew := len(byReview.New) > 0; isNew != test.isNew {
				t.Errorf("the new issues are %+v, want some: %t", byReview.New, test.isNew)
			}
		})
	}
}

// Of these git tells no change, or not that it is of Go files.
func TestTheIssuesAreThoseOfTheRevisionOnlyWhereWhatGitDoesNotTellIsAsItWas(t *testing.T) {
	t.Parallel()
	const lib = "package lib\n\nconst Lib = 1\n"
	in := func(root, name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	for name, test := range map[string]struct {
		files        map[string]string // of the first commit, besides those of tiedByCommits
		change       func(t *testing.T, root string)
		isOfRevision bool
	}{
		"nothing, beside a package that is not there": {map[string]string{"web/more.go": "package web\n\nimport \"example.com/shop/made\"\n\nfunc More() { made.X = 1 }\n"}, func(*testing.T, string) {}, true},
		"a module that git ignores": {nil, func(t *testing.T, root string) {
			t.Helper()
			write(t, in(root, "made/go.mod"), "module example.com/made\n")
			write(t, in(root, "made/made.go"), "package made\n")
		}, false},
		"a Go file that git ignores and that the configuration leaves out": {map[string]string{".coupling.toml": "[analysis]\nexclude = ['made/**']\n"}, func(t *testing.T, root string) {
			t.Helper()
			write(t, in(root, "made/made.go"), "package made\n")
		}, false},
		"a module that git ignores and with which nothing is built": {map[string]string{"go.work": "go 1.24\n\nuse .\n"}, func(t *testing.T, root string) {
			t.Helper()
			write(t, in(root, "made/go.mod"), "module example.com/made\n")
			write(t, in(root, "made/made.go"), "package made\n")
		}, false},
		"a directory that git ignores and nobody can read": {nil, func(t *testing.T, root string) {
			t.Helper()
			write(t, in(root, "made/made.go"), "package made\n")
			closeTo(t, in(root, "made"), 0)
		}, false},
		"a repository in the place of a directory": {map[string]string{"lib/lib.go": lib}, func(t *testing.T, root string) {
			t.Helper()
			git(t, in(root, "lib"), "init", "--quiet")
			git(t, in(root, "lib"), "add", "--all")
			git(t, in(root, "lib"), "commit", "--quiet", "--message", "its first")
		}, false},
		"a repository with no Go file": {nil, func(t *testing.T, root string) {
			t.Helper()
			write(t, in(root, "made/guide.md"), "Made.\n")
			git(t, in(root, "made"), "init", "--quiet")
		}, true},
		"an empty file that git takes as unchanged and is gone": {map[string]string{"lib/lib.go": lib, "lib/empty.go": ""}, func(t *testing.T, root string) {
			t.Helper()
			git(t, root, "update-index", "--assume-unchanged", "lib/empty.go")
			if err := os.Remove(in(root, "lib/empty.go")); err != nil {
				t.Fatal(err)
			}
		}, false},
		"a directory that git takes as unchanged and is a link": {map[string]string{"lib/lib.go": lib}, func(t *testing.T, root string) {
			t.Helper()
			git(t, root, "update-index", "--assume-unchanged", "lib/lib.go")
			outside := filepath.Join(realDirectory(t), "lib")
			if err := os.Rename(in(root, "lib"), outside); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, in(root, "lib")); err != nil {
				t.Skipf("this system does not let the tests make a link: %v", err)
			}
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := repositoryOf(t, together(tiedByCommits, test.files))
			test.change(t, root)

			isOfRevision, byReview, byBaseline := issuesSince(t, analysis.Options{Path: root}, "HEAD")

			if isOfRevision != test.isOfRevision {
				t.Errorf("that the issues are those of the revision is %t, want %t", isOfRevision, test.isOfRevision)
			}
			if !reflect.DeepEqual(byReview, byBaseline) {
				t.Errorf("the review compares\n%+v\nwant what the whole comparison gives\n%+v", byReview, byBaseline)
			}
		})
	}
}

// Git tells the file with the text, whose name is of no Go file.
func TestTheIssuesAreNotThoseOfTheRevisionWhereAGoFileIsALinkToATextThatChanged(t *testing.T) {
	t.Parallel()
	root := directoryOf(t, tiedByCommits)
	write(t, filepath.Join(root, "texts", "tax.txt"), "package tax\n")
	if err := os.Symlink("../texts/tax.txt", filepath.Join(root, "tax", "more.go")); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}
	gittest.Init(t, root)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "the first")
	before, _, _ := issuesSince(t, analysis.Options{Path: root}, "HEAD")
	write(t, filepath.Join(root, "texts", "tax.txt"), "package tax\n\nimport \"example.com/shop/gen\"\n\nfunc Set() { gen.X = 1 }\n")

	after, byReview, byBaseline := issuesSince(t, analysis.Options{Path: root}, "HEAD")

	if !before || after {
		t.Errorf("that the issues are those of the revision is %t before the text changed and %t after it, want only the first", before, after)
	}
	if len(byReview.New) == 0 || !reflect.DeepEqual(byReview, byBaseline) {
		t.Errorf("the review compares\n%+v\nwant what the whole comparison gives, with a new issue\n%+v", byReview, byBaseline)
	}
}

func TestTheIssuesAreNotThoseOfTheRevisionWhereTheCheckoutLacksSomething(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, tiedByCommits)
	commitFiles(t, repository, map[string]string{"docs/guide.md": "A larger shop.\n"})
	commitFiles(t, repository, map[string]string{"docs/guide.md": "A shop.\n"})
	withSubmodule := checkoutOf(t, repository)
	git(t, withSubmodule, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", repository, "lib")
	git(t, withSubmodule, "commit", "--quiet", "--message", "a submodule")
	commitFiles(t, withSubmodule, map[string]string{"guide.md": "A larger shop.\n"})
	asBefore := checkoutOf(t, withSubmodule)
	moved := checkoutOf(t, withSubmodule)
	git(t, moved, "update-index", "--cacheinfo", "160000,"+objectOf(t, repository, "HEAD~1")+",lib")
	git(t, moved, "commit", "--quiet", "--message", "another commit of the submodule")
	for name, test := range map[string]struct {
		path         string
		isOfRevision bool
	}{
		"none":                {checkoutOf(t, repository), true},
		"commits before some": {checkoutOf(t, repository, "--depth=2"), false},
		"files":               {sparseShop(t, repository, "web", "gen"), false},
		"documents":           {sparseShop(t, repository, "web", "gen", "tax", "fee"), true},
		"nothing of a submodule, whose code git does not tell": {withSubmodule, false},
		"a submodule that did not change":                      {asBefore, true},
		"a submodule that is at another commit":                {moved, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			isOfRevision, byReview, byBaseline := issuesSince(t, analysis.Options{Path: test.path}, "HEAD~1")

			if isOfRevision != test.isOfRevision {
				t.Errorf("that the issues are those of the revision is %t, want %t", isOfRevision, test.isOfRevision)
			}
			if !reflect.DeepEqual(byReview, byBaseline) {
				t.Errorf("the review compares\n%+v\nwant what the whole comparison gives\n%+v", byReview, byBaseline)
			}
		})
	}
}

// A configuration that is gone changed as one that is written otherwise did, whichever of its names it had, and nothing now tells the name.
func TestTheIssuesAreNotThoseOfTheRevisionWhereItsConfigurationIsGone(t *testing.T) {
	t.Parallel()
	const configuration = "[subdomains]\ncore = ['gen']\n"
	for _, name := range config.Names {
		for where, analyzed := range map[string]string{"in the analyzed directory": ".", "above it": "app"} {
			for how, commands := range map[string][]string{"in a commit": {"rm --quiet " + name, "commit --quiet --message gone"}, "in the working tree": {"rm --quiet " + name}} {
				t.Run(name+" "+where+", "+how, func(t *testing.T) {
					t.Parallel()
					root := repositoryOf(t, together(below(analyzed, tiedByCommits), map[string]string{name: configuration}))
					git(t, root, "tag", "first")
					for _, each := range commands {
						git(t, root, strings.Fields(each)...)
					}

					isOfRevision, byReview, byBaseline := issuesSince(t, analysis.Options{Path: filepath.Join(root, analyzed)}, "first")

					if isOfRevision {
						t.Error("the issues are told as those of the revision")
					}
					if !reflect.DeepEqual(byReview, byBaseline) {
						t.Errorf("the review compares\n%+v\nwant what the whole comparison gives\n%+v", byReview, byBaseline)
					}
				})
			}
		}
	}
}

// The module of the analyzed directory starts above it, where the search does not go, and an import path may name what is there.
func TestTheIssuesAreNotThoseOfTheRevisionWithAnotherVersionBesideTheAnalyzedDirectory(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{"v2": false, "web": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "app/app.go": "package app\n", name + "/guide.md": "Another one.\n"})

			isOfRevision, byReview, byBaseline := issuesSince(t, analysis.Options{Path: filepath.Join(root, "app")}, "HEAD")

			if isOfRevision != want || !reflect.DeepEqual(byReview, byBaseline) {
				t.Errorf("that the issues are those of the revision is %t, and the review compares\n%+v\nwant %t, and what the whole comparison gives\n%+v", isOfRevision, byReview, want, byBaseline)
			}
		})
	}
}

// What a person tells git to leave out of the checkout is left out of the copy of the revision too, so it is read on no side.
func TestTheIssuesAreThoseOfTheRevisionWhereWhatIsGoneIsReadOnNoSide(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{".coupling.toml": "[subdomains]\ncore = ['gen']\n", "tax/go.mod": "module example.com/tax\n", "go.work": "go 1.24\n\nuse .\n"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := repositoryOf(t, together(tiedByCommits, map[string]string{name: content}))
			git(t, root, "update-index", "--skip-worktree", name)
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
				t.Fatal(err)
			}

			isOfRevision, byReview, byBaseline := issuesSince(t, analysis.Options{Path: root}, "HEAD")

			if !isOfRevision || !reflect.DeepEqual(byReview, byBaseline) {
				t.Errorf("that the issues are those of the revision is %t, and the review compares\n%+v\nwant true, and what the whole comparison gives\n%+v", isOfRevision, byReview, byBaseline)
			}
		})
	}
}

// Such a go.work says only which submodules the project is built with, so it is read where there is one, and there the revision lacks it.
func TestAWorkspaceAboveThatGitIgnoresCountsWhereItIsRead(t *testing.T) {
	t.Parallel()
	other := repositoryOf(t, tiedByCommits)
	for name, test := range map[string]struct{ hasSubmodule, isOfRevision bool }{"with no submodule": {false, true}, "with a submodule": {true, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repository := repositoryOf(t, together(below("app", tiedByCommits), map[string]string{".gitignore": "/go.work\n"}))
			if test.hasSubmodule {
				git(t, repository, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", other, "app/lib")
				git(t, repository, "commit", "--quiet", "--message", "a submodule")
			}
			root := checkoutOf(t, repository)
			write(t, filepath.Join(root, "go.work"), "go 1.24\n\nuse ./app\n")

			isOfRevision, byReview, byBaseline := issuesSince(t, analysis.Options{Path: filepath.Join(root, "app")}, "HEAD")

			if isOfRevision != test.isOfRevision {
				t.Errorf("that the issues are those of the revision is %t, want %t", isOfRevision, test.isOfRevision)
			}
			if !reflect.DeepEqual(byReview, byBaseline) {
				t.Errorf("the review compares\n%+v\nwant what the whole comparison gives\n%+v", byReview, byBaseline)
			}
		})
	}
}

// The configuration of now judges both sides, so another one changes no issue, but something that the analysis reads did change.
func TestTheIssuesAreThoseOfTheRevisionOnlyWithTheConfigurationThatItHas(t *testing.T) {
	t.Parallel()
	const configuration = "[subdomains]\ncore = ['gen']\n"
	named := func(files map[string]string) string { return repositoryOf(t, together(tiedByCommits, files)) }
	isIgnored := named(map[string]string{".gitignore": ".coupling.toml\n"})
	write(t, filepath.Join(isIgnored, ".coupling.toml"), configuration)
	isKept := named(map[string]string{"shop.toml": configuration})
	git(t, isKept, "update-index", "--assume-unchanged", "shop.toml")
	write(t, filepath.Join(isKept, "shop.toml"), "[subdomains]\ncore = ['tax']\n")
	outside := filepath.Join(realDirectory(t), "shop.toml")
	write(t, outside, configuration)
	asCommitted := named(map[string]string{"settings/shop.toml": configuration})
	converted := checkoutOf(t, named(map[string]string{".coupling.toml": configuration}), "-c", "core.autocrlf=true")
	for name, test := range map[string]struct {
		root, file   string
		isOfRevision bool
	}{
		"that is in the commit":                          {named(map[string]string{".coupling.toml": configuration}), "", true},
		"that is in the commit and is named":             {asCommitted, filepath.Join(asCommitted, "settings", "shop.toml"), true},
		"whose lines end in another way in the checkout": {converted, "", true},
		"that git ignores":                               {isIgnored, "", false},
		"that git takes as unchanged":                    {isKept, filepath.Join(isKept, "shop.toml"), false},
		"that is outside the repository":                 {named(nil), outside, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			isOfRevision, _, _ := issuesSince(t, analysis.Options{Path: test.root, ConfigurationFile: test.file}, "HEAD")

			if isOfRevision != test.isOfRevision {
				t.Errorf("that the issues are those of the revision is %t, want %t", isOfRevision, test.isOfRevision)
			}
		})
	}
}
