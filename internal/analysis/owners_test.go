package analysis_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/gittest"
	"github.com/br-arruda/golang-coupling/internal/ownership"
)

// ownersSince tells the owners of what is not committed.
func ownersSince(t *testing.T, path string) *ownership.Told {
	t.Helper()
	options := analysis.Options{Path: path, TellsContext: true}
	revision, err := analysis.RevisionOf(options, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	now := run(t, options)
	got, _, err := revision.Review(realDirectory(t), now)
	if err != nil {
		t.Fatal(err)
	}
	return now.Owners(got)
}

// ownedShop has a module below the root of the repository, whose packages have these owners, and changes a name that others use.
func ownedShop(t *testing.T, more map[string]string) (root string) {
	t.Helper()
	files := map[string]string{".github/CODEOWNERS": "/shop/ @all\n/shop/web/ @web\n"}
	maps.Copy(files, below("shop", decidedShop(map[string]string{".coupling-context.toml": "version = 1\n"})))
	maps.Copy(files, more)
	root = repositoryOf(t, files)
	write(t, filepath.Join(root, "shop", "store", "store.go"), "package store\n\nvar Current int\n\nfunc Get(more ...int) int { return len(more) }\n")
	return root
}

func webOwners(t *testing.T, of *ownership.Told) string {
	t.Helper()
	if len(of.Names) != 1 || len(of.Names[0].Uses) != 1 {
		t.Fatalf("the owners are told of %+v, want one name with one use", of.Names)
	}
	use := of.Names[0].Uses[0]
	return string(use.Answer) + " " + strings.Join(use.Owners, " ")
}

func TestTheOwnersAreReadAtTheRootOfTheRepositoryAndNotOfTheAnalyzedDirectory(t *testing.T) {
	root := ownedShop(t, map[string]string{"shop/CODEOWNERS": "* @nobody\n"})

	got := ownersSince(t, filepath.Join(root, "shop"))

	if file, use := got.File, webOwners(t, got); file != ".github/CODEOWNERS" || use != "other @web" || got.HasChanged || got.Removed != "" {
		t.Errorf("it is told as %s by %q (changed %t, removed %q), want other @web by .github/CODEOWNERS, as it was", use, file, got.HasChanged, got.Removed)
	}
}

func TestAReviewSaysWhatTheChangeDidToTheFileOfTheOwners(t *testing.T) {
	const github, docs = ".github/CODEOWNERS", "docs/CODEOWNERS"
	removes := func(file string) func(*testing.T, string) {
		return func(t *testing.T, root string) {
			t.Helper()
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(file))); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, test := range map[string]struct {
		change                 func(t *testing.T, root string)
		file, removed, answers string
		hasChanged             bool
	}{
		"another text": {func(t *testing.T, root string) {
			t.Helper()
			write(t, filepath.Join(root, ".github", "CODEOWNERS"), "* @new\n")
		}, github, "", "same @new", true},
		"a new one that goes first": {func(t *testing.T, root string) {
			t.Helper()
			git(t, root, "rm", "--quiet", "--cached", github)
			git(t, root, "commit", "--quiet", "--message", "none")
		}, github, "", "other @web", true},
		"removed":                  {removes(github), docs, github, "same @docs", false},
		"the one that is not read": {removes(docs), github, "", "other @web", false},
	} {
		t.Run(name, func(t *testing.T) {
			root := ownedShop(t, map[string]string{docs: "* @docs\n"})
			test.change(t, root)

			got := ownersSince(t, filepath.Join(root, "shop"))

			if answers := webOwners(t, got); got.File != test.file || got.Removed != test.removed || got.HasChanged != test.hasChanged || answers != test.answers {
				t.Errorf("it is told as %s by %q (changed %t, removed %q), want %s by %q (%t, %q)", answers, got.File, got.HasChanged, got.Removed, test.answers, test.file, test.hasChanged, test.removed)
			}
		})
	}
}

// With components alone, nothing else of the review speaks of the context file.
func TestAChangeOfTheComponentsThatNameTheOwnersIsTold(t *testing.T) {
	const components = "version = 1\n[[components]]\nname = \"web\"\npackages = [\"web\"]\nowners = [\"@%s\"]\n"
	root := ownedShop(t, map[string]string{"shop/.coupling-context.toml": fmt.Sprintf(components, "web")})
	before := ownersSince(t, filepath.Join(root, "shop"))
	write(t, filepath.Join(root, "shop", ".coupling-context.toml"), fmt.Sprintf(components, "all"))
	after := ownersSince(t, filepath.Join(root, "shop"))

	if before.ContextHasChanged || !after.ContextHasChanged || after.HasChanged || webOwners(t, after) != "same @all" {
		t.Errorf("the change of the components is told as %t before it and %t after it, with the web %s, want false, true and same @all", before.ContextHasChanged, after.ContextHasChanged, webOwners(t, after))
	}
}

func TestAFileOfOwnersThatASparseCheckoutLeavesOutIsNotTakenAsOneThatIsNotThere(t *testing.T) {
	root := ownedShop(t, map[string]string{"docs/CODEOWNERS": "* @docs\n"})
	git(t, root, "config", "core.sparseCheckoutCone", "true")
	git(t, root, "sparse-checkout", "set", "shop", "docs")

	got := ownersSince(t, filepath.Join(root, "shop"))

	if use := webOwners(t, got); got.Lack != ownership.NotCheckedOut || got.File != ".github/CODEOWNERS" || use != "not-known " {
		t.Errorf("it is told as %s by %q, with the lack %q, want nothing to be known", use, got.File, got.Lack)
	}
}

func TestTheOwnersOfAFileInARepositoryOfItsOwnAreNotKnown(t *testing.T) {
	root := ownedShop(t, nil)
	gittest.Init(t, filepath.Join(root, "shop", "web"))

	if got := webOwners(t, ownersSince(t, filepath.Join(root, "shop"))); got != "not-known " {
		t.Errorf("a use in a repository of its own is told as %s, want its owners not known", got)
	}
}

func TestADecisionOnOtherOwnersIsAnsweredByTheOwnersOfTheProject(t *testing.T) {
	const decision = "version = 1\n[[decisions]]\nid = \"one\"\npackages = [\"store\"]\nreason = \"One\"\nreview_on = [\"cross-team\"]\n"
	for owners, want := range map[string]string{
		"* @all\n/shop/web/ @web\n": "one: to-review, cross-team Get\n0 others, 0 not known\n",
		"* @all\n":                  "one: kept\n0 others, 0 not known\n",
	} {
		root := ownedShop(t, map[string]string{".github/CODEOWNERS": owners, "shop/.coupling-context.toml": decision})
		if got := decidedIn(t, filepath.Join(root, "shop")); got != want {
			t.Errorf("with the owners %q the answers are\n%s\nwant\n%s", owners, got, want)
		}
	}
}

// A file that no use is looked for in may have one of the changed name. That keeps no decision about either of the two, where its owners are
// others or are not known.
func TestADecisionOnOtherOwnersIsNotKeptWhereAUserMayBeInAFileThatWasNotRead(t *testing.T) {
	const header = "version = 1\n"
	about := func(directory string) string {
		return "[[decisions]]\nid = \"" + directory + "\"\npackages = [\"" + directory + "\"]\nreason = \"One\"\nreview_on = [\"cross-team\"]\n"
	}
	const uses = "package jobs\n\nimport \"example.com/shop/shop/store\"\n\nfunc Run() { store.Get() }\n"
	const missed = "store: not-known, [cross-team] not for users-not-read [jobs/x.go]\n1 others, 1 not known\n"
	for name, test := range map[string]struct{ owners, file, text, want string }{
		"behind a tag":               {"* @all\n/shop/jobs/ @jobs\n", "x.go", "//go:build prod\n\n" + uses, missed},
		"that ties one of its names": {"* @all\n/shop/jobs/ @jobs\n", "x.go", "//go:build prod\n\npackage jobs\n\nimport _ \"unsafe\"\n\n//go:linkname get example.com/shop/shop/store.Get\nfunc get()\n", missed},
		"written by a tool":          {"* @all\n/shop/jobs/ @jobs\n", "x.go", "// Code generated by a tool. DO NOT EDIT.\n\n" + uses, missed},
		"of owners nobody knows":     {"* @all\n/shop/job[a-z]/ @jobs\n", "x.go", "//go:build prod\n\n" + uses, missed},
		"of the same owners":         {"* @all\n", "x.go", "//go:build prod\n\n" + uses, "store: kept\n1 others, 0 not known\n"},
		"of nobody":                  {"* @all\n/shop/jobs/\n", "x.go", "//go:build prod\n\n" + uses, "store: kept\n1 others, 0 not known\n"},
		"that imports another one":   {"* @all\n/shop/jobs/ @jobs\n", "x.go", "//go:build prod\n\npackage jobs\n\nimport _ \"os\"\n", "store: kept\n1 others, 0 not known\n"},
		"a test, which never counts": {"* @all\n/shop/jobs/ @jobs\n", "x_test.go", uses, "store: kept\n1 others, 0 not known\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := ownedShop(t, map[string]string{
				".github/CODEOWNERS": test.owners, "shop/jobs/jobs.go": "package jobs\n", "shop/jobs/" + test.file: test.text,
				"shop/.coupling-context.toml": header + about("store") + about("jobs"),
			})
			if got := decidedIn(t, filepath.Join(root, "shop")); got != test.want {
				t.Errorf("the answers are\n%s\nwant\n%s", got, test.want)
			}
		})
	}
}

// The file may declare a name that others use, or use one that others own.
func TestADecisionOnOtherOwnersIsNotKeptWhereAChangedFileThatWasNotComparedMayBeAnEndOfAUse(t *testing.T) {
	const uses = "package main\n\nimport \"example.com/shop/shop/store\"\n\nfunc main() { store.Get() }\n"
	const written, tag = "// Code generated by a tool. DO NOT EDIT.\n\npackage web\n", "//go:build prod\n\n"
	for name, test := range map[string]struct{ about, file, text, more, want string }{
		"declared there and used where nobody looks": {"jobs", "web/gen.go", written, "// More.\n", "1 others, 1 not known\n"},
		"used in a directory that Go leaves out":     {"store", "_tools/x.go", uses, "// More.\n", "one: not-known, [cross-team] not for files-not-compared directory-left-out[_tools/x.go]\n0 others, 0 not known\n"},
	} {
		root := ownedShop(t, map[string]string{
			"shop/jobs/x.go": tag + strings.ReplaceAll(strings.ReplaceAll(uses, "store", "web"), "Get", "Serve"), "shop/" + test.file: test.text, ".github/CODEOWNERS": "* @all\n",
			"shop/.coupling-context.toml": "version = 1\n[[decisions]]\nid = \"one\"\npackages = [\"" + test.about + "\"]\nreason = \"One\"\nreview_on = [\"cross-team\"]\n",
			"shop/jobs/jobs.go":           "package main\n",
		})
		write(t, filepath.Join(root, "shop", filepath.FromSlash(test.file)), test.text+test.more)
		if got := decidedIn(t, filepath.Join(root, "shop")); got != test.want {
			t.Errorf("a name %s: the answers are\n%s\nwant\n%s", name, got, test.want)
		}
	}
}

// The code that is gone is in no list of the files of now, and what it used is not known.
func TestADecisionOnOtherOwnersIsNotKeptWhereAFileThatWasNotReadIsGone(t *testing.T) {
	root := ownedShop(t, map[string]string{
		"shop/jobs/jobs.go": "package jobs\n", "shop/jobs/x.go": "//go:build prod\n\npackage jobs\n\nimport \"example.com/shop/shop/store\"\n\nfunc Run() { store.Get() }\n",
		"shop/.coupling-context.toml": "version = 1\n[[decisions]]\nid = \"one\"\npackages = [\"store\"]\nreason = \"One\"\nreview_on = [\"cross-team\"]\n",
		".github/CODEOWNERS":          "* @all\n/shop/jobs/ @jobs\n",
	})
	if err := os.Remove(filepath.Join(root, "shop", "jobs", "x.go")); err != nil {
		t.Fatal(err)
	}

	const want = "one: not-known, [cross-team] not for files-not-compared build-tag[jobs/x.go]\n0 others, 0 not known\n"
	if got := decidedIn(t, filepath.Join(root, "shop")); got != want {
		t.Errorf("the answers are\n%s\nwant\n%s", got, want)
	}
}
