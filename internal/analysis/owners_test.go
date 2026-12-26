package analysis_test

import (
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
