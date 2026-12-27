package analysis_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/gittest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// decidedShop has a package that others read, with a decision about it and one about the package that reads it.
func decidedShop(more map[string]string) map[string]string {
	files := map[string]string{
		"go.mod":                 goModOfShop,
		"store/store.go":         "package store\n\nvar Current int\n\nfunc Get() int { return Current }\n",
		"web/web.go":             "package web\n\nimport \"example.com/shop/store\"\n\nfunc Serve() int { return store.Get() }\n",
		"api/api.go":             "package api\n\nfunc Call() {}\n",
		".coupling-context.toml": decisionOf("about-store", `"store"`) + decisionOf("about-web", `"web"`) + decisionOf("about-api", `"api"`),
	}
	files[".coupling-context.toml"] = "version = 1\n" + files[".coupling-context.toml"]
	maps.Copy(files, more)
	return files
}

func decisionOf(id, packages string) string {
	return "\n[[decisions]]\nid = \"" + id + "\"\npackages = [" + packages + "]\nreason = \"One\"\nreview_on = [\"changed\", \"new-issue\", \"worsened-issue\"]\n"
}

// decidedIn tells the answers of a review in short, and the names of the notes that keep the issues from being compared whole.
func decidedIn(t *testing.T, path string, context ...string) string {
	t.Helper()
	found := reviewSince(t, path, context...)
	return answersOf(found.Decided)
}

// reviewSince reviews what is not committed, with the answer to each decision.
func reviewSince(t *testing.T, path string, context ...string) *review.Review {
	t.Helper()
	options := analysis.Options{Path: path, AllIssues: true, TellsContext: true, ContextFile: strings.Join(context, "")}
	revision, err := analysis.RevisionOf(options, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	now, err := revision.NowToReview()
	if err != nil {
		t.Fatal(err)
	}
	got, then, err := revision.Review(realDirectory(t), now)
	if err != nil {
		t.Fatal(err)
	}
	comparison := balance.Compare(then.Report, now.Report, then.Moves.Pairs()...)
	now.Decide(got, then, &comparison, now.Owners(got))
	return got
}

func answersOf(decided *review.Decided) string {
	var text strings.Builder
	for _, each := range decided.Told {
		_, _ = fmt.Fprintf(&text, "%s: %s", each.ID, each.Answer)
		for _, fired := range each.Fired {
			_, _ = fmt.Fprintf(&text, ", %s", fired.Trigger)
			for _, of := range fired.Packages {
				_, _ = fmt.Fprintf(&text, " %s", of.Directory)
			}
			for _, issue := range fired.Issues {
				_, _ = fmt.Fprintf(&text, " %s", issue.Kind)
			}
			for _, crossed := range fired.Crossed {
				_, _ = fmt.Fprintf(&text, " %s", crossed.Name)
			}
		}
		for _, missing := range each.Missing {
			_, _ = fmt.Fprintf(&text, ", %v not for %s %s%s%v", missing.Triggers, missing.Why, missing.Reason, map[bool]string{true: "at the revision"}[missing.AtRevision], missing.Names)
		}
		text.WriteString("\n")
	}
	for _, each := range decided.Gaps {
		_, _ = fmt.Fprintf(&text, "gap %v %s %t\n", each.Triggers, each.Note.Name, each.AtRevision)
	}
	_, _ = fmt.Fprintf(&text, "%d others, %d not known\n", decided.Others, decided.OthersNotKnown)
	return text.String()
}

func TestTheDecisionsAreAnsweredByWhatChangedInTheProject(t *testing.T) {
	const writes = "package web\n\nimport \"example.com/shop/store\"\n\nfunc Serve() { store.Current = 1 }\n"
	const storeAndWeb = "about-store: to-review, new-issue Global Complexity\nabout-web: to-review, changed web, new-issue Global Complexity\n"
	t.Parallel()
	for name, test := range map[string]struct {
		files map[string]string // empty for one that is gone
		want  string
	}{
		"nothing":                  {nil, "3 others, 0 not known\n"},
		"an issue at either end":   {map[string]string{"web/web.go": writes}, storeAndWeb + "1 others, 0 not known\n"},
		"a file that is not Go":    {map[string]string{"store/schema.sql": "select 1"}, "about-store: not-known, [changed] not for files-not-compared not-go[store/schema.sql]\n2 others, 0 not known\n"},
		"a package that is gone":   {map[string]string{"api/api.go": ""}, "about-api: to-review, changed api, [new-issue worsened-issue] not for pattern-selects-no-package at the revision[api]\n2 others, 0 not known\n"},
		"code that does not parse": {map[string]string{"api/api.go": "package api\nfunc (\n"}, "about-api: not-known, [changed] not for files-not-read-whole [api/api.go], [new-issue worsened-issue] not for issues-not-compared-whole []\ngap [new-issue worsened-issue] files-unreadable false\n2 others, 2 not known\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := repositoryOf(t, decidedShop(nil))
			for file, content := range test.files {
				if file := filepath.Join(root, filepath.FromSlash(file)); content == "" {
					if err := os.Remove(file); err != nil {
						t.Fatal(err)
					}
				} else {
					write(t, file, content)
				}
			}

			if got := decidedIn(t, root); got != test.want {
				t.Errorf("the answers are\n%s\nwant\n%s", got, test.want)
			}
		})
	}
}

// Every trigger of the first was checked, with its package among what changed, and the second has one that fired.
func TestADecisionIsKeptWhenAllThatWouldBringItBackWasCheckedAndNothingDid(t *testing.T) {
	root := repositoryOf(t, decidedShop(map[string]string{
		".coupling-context.toml": "version = 1\n" + strings.Replace(decisionOf("issues-only", `"web"`), `"changed", `, "", 1) + decisionOf("all", `"web"`),
	}))
	write(t, filepath.Join(root, "web", "web.go"), "package web\n\nimport \"example.com/shop/store\"\n\nfunc Serve() int { return store.Get() + 1 }\n")

	if got, want := decidedIn(t, root), "all: to-review, changed web\nissues-only: kept\n0 others, 0 not known\n"; got != want {
		t.Errorf("the answers are\n%s\nwant\n%s", got, want)
	}
}

// Nothing that an analysis reads changed, so the issues of now are those of the revision: they were compared, whole, with one analysis made.
func TestAReviewWithOneAnalysisHasTheTriggersOfTheIssuesChecked(t *testing.T) {
	root := repositoryOf(t, decidedShop(map[string]string{
		".coupling-context.toml": "version = 1\n" + strings.Replace(decisionOf("issues-only", `"store"`), `"changed", `, "", 1) + decisionOf("all", `"store"`),
	}))
	write(t, filepath.Join(root, "store", "schema.sql"), "select 1")

	found := reviewSince(t, root)

	if !found.IssuesOfRevision {
		t.Error("the revision was analyzed too, want one analysis")
	}
	if got, want := answersOf(found.Decided), "all: not-known, [changed] not for files-not-compared not-go[store/schema.sql]\nissues-only: kept\n0 others, 0 not known\n"; got != want {
		t.Errorf("the answers are\n%s\nwant\n%s", got, want)
	}
}

// The code of the revision that does not parse may have had the issue that is there now: it would be told as new and not as worse.
func TestCodeOfTheRevisionThatDoesNotParseLeavesOnlyTheWorseIssuesUnknown(t *testing.T) {
	root := repositoryOf(t, decidedShop(map[string]string{"api/api.go": "package api\nfunc (\n"}))
	write(t, filepath.Join(root, "api", "api.go"), "package api\n\nfunc Call() {}\n")
	write(t, filepath.Join(root, "store", "store.go"), "package store\n\nvar Current int\n\nfunc Get() int { return 1 }\n")

	const want = "about-store: to-review, changed store, [worsened-issue] not for issues-not-compared-whole []\n" +
		"about-api: not-known, [changed] not for files-not-read-whole [api/api.go], [worsened-issue] not for issues-not-compared-whole []\n" +
		"gap [worsened-issue] files-unreadable true\n1 others, 1 not known\n"
	if got := decidedIn(t, root); got != want {
		t.Errorf("the answers are\n%s\nwant\n%s", got, want)
	}
}

func TestAShallowCloneLeavesTheIssuesOfADecisionUnknown(t *testing.T) {
	root := repositoryOf(t, decidedShop(nil))
	commitFiles(t, root, map[string]string{"api/api.go": "package api\n\nfunc Call(int) {}\n"})
	clone := filepath.Join(realDirectory(t), "clone")
	git(t, root, "clone", "--quiet", "--no-local", "--depth=1", root, clone)

	const want = "gap [new-issue worsened-issue] shallow-history false\n3 others, 3 not known\n"
	if got := decidedIn(t, clone); got != want {
		t.Errorf("the answers are\n%s\nwant\n%s", got, want)
	}
}

// A pattern that stands for something that nobody read may be the one of what changed.
func TestADecisionIsNotKeptWhereAPatternStandsForWhatWasNotRead(t *testing.T) {
	for name, test := range map[string]struct{ packages, want string }{
		"nothing":                 {`"api", "gone/**"`, "[changed new-issue worsened-issue] not for pattern-selects-no-package [gone/**]"},
		"outside":                 {`"api", "../beside"`, "[changed new-issue worsened-issue] not for pattern-starts-outside [../beside]"},
		"a package that is there": {`"api", "gen"`, "[changed new-issue worsened-issue] not for place-not-read [gen], [new-issue worsened-issue] not for issues-not-compared-whole []"},
	} {
		t.Run(name, func(t *testing.T) {
			more := map[string]string{".coupling-context.toml": "version = 1\n" + strings.Replace(decisionOf("one", test.packages), `"changed", `, "", 1)}
			if strings.Contains(test.packages, "gen") { // it is generated, and nobody did
				more["web/web.go"] = "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Serve() int { return gen.Get() }\n"
			}
			root := repositoryOf(t, decidedShop(more))
			write(t, filepath.Join(root, "api", "api.go"), "package api\n\nfunc Call(int) {}\n")

			if got, want := decidedIn(t, root), "one: not-known, "+strings.ReplaceAll(test.want, "changed ", "")+"\n"; !strings.HasPrefix(got, want) {
				t.Errorf("the answers are\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// onIssues is a decision about a package that only its issues bring back.
func onIssues(directory string) string {
	return strings.Replace(decisionOf(directory, `"`+directory+`"`), `"changed", `, "", 1)
}

// changedShopWith has tax, which store imports, store, which web imports, and far, with a decision about the issues of each. All have a file
// that is no Go and that is not committed, so that each decision is told.
func changedShopWith(t *testing.T, more map[string]string, first func(t *testing.T, root string)) (root string) {
	t.Helper()
	files := map[string]string{
		"go.mod":                 goModOfShop,
		"tax/tax.go":             "package tax\n\nvar Rate = 1\n\nfunc Of(n int) int { return n * Rate }\n",
		"store/store.go":         "package store\n\nimport \"example.com/shop/tax\"\n\nfunc Get() int { return tax.Of(1) }\n",
		"web/web.go":             "package web\n\nimport \"example.com/shop/store\"\n\nfunc Serve() int { return store.Get() }\n",
		"far/far.go":             "package far\n\nfunc Away() {}\n",
		".coupling-context.toml": "version = 1\n" + onIssues("tax") + onIssues("store") + onIssues("web") + onIssues("far"),
	}
	maps.Copy(files, more)
	maps.DeleteFunc(files, func(_, content string) bool { return content == "" })
	root = directoryOf(t, files)
	gittest.Init(t, root)
	if first != nil {
		first(t, root)
	}
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "the first")
	for _, each := range []string{"tax", "store", "web", "far"} {
		write(t, filepath.Join(root, each, "notes.txt"), "a note")
	}
	return root
}

// changedShop is one in which these files are then written, or removed when they are empty.
func changedShop(t *testing.T, before, after map[string]string) (root string) {
	t.Helper()
	root = changedShopWith(t, before, nil)
	for file, content := range after {
		if file := filepath.Join(root, filepath.FromSlash(file)); content == "" {
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
		} else {
			write(t, file, content)
		}
	}
	return root
}

const (
	reads  = "package store\n\nimport \"example.com/shop/tax\"\n\nfunc read() int { return tax.Of(2) }\n"
	writes = "package store\n\nimport \"example.com/shop/tax\"\n\nfunc write() { tax.Rate = 4 }\n"
)

func TestAFileWithNoEarlierVersionKeepsNoDecisionAboutTheEndsOfItsIssues(t *testing.T) {
	const both = "[new-issue worsened-issue] not for "
	for name, test := range map[string]struct{ ignored, text, want string }{
		"in git": {"", writes, "tax: to-review, new-issue Global Complexity\nstore: to-review, new-issue Global Complexity\nweb: kept\nfar: kept\n0 others, 0 not known\n"},
		"ignored": {"gen.go\n", writes, "tax: not-known, " + both + "importers-with-no-earlier-version ignored[store/gen.go]\n" +
			"store: not-known, " + both + "files-with-no-earlier-version ignored[store/gen.go]\nweb: kept\nfar: kept\n0 others, 0 not known\n"},
		// What a tool wrote is the source of no coupling, and its declarations count for its package.
		"ignored, and written by a tool": {"gen.go\n", "// Code generated by a tool. DO NOT EDIT.\n\n" + writes, "store: not-known, " + both +
			"files-with-no-earlier-version ignored[store/gen.go]\ntax: kept\nweb: kept\nfar: kept\n0 others, 0 not known\n"},
	} {
		root := changedShop(t, map[string]string{".gitignore": test.ignored}, map[string]string{"store/gen.go": test.text})
		if got := decidedIn(t, root); got != test.want {
			t.Errorf("with the file %s the answers are\n%s\nwant\n%s", name, got, test.want)
		}
	}
}

func TestAChangedFileThatIsNotReadKeepsNoDecisionAboutThePackagesThatItImports(t *testing.T) {
	const kept, both = "web: kept\nfar: kept\n0 others, 0 not known\n", "[new-issue worsened-issue] not for "
	const tag = "//go:build prod\n\n"
	const tied = "package store\n\nimport _ \"unsafe\"\n\n//go:linkname of example.com/shop/tax.Of\nfunc of(int) int\n\nfunc call() int { return of(1) }\n"
	for name, test := range map[string]struct{ file, before, after, want string }{
		"one that is read":   {"store/x.go", reads, writes, "tax: to-review, new-issue Global Complexity\nstore: to-review, new-issue Global Complexity\n" + kept},
		"behind a build tag": {"store/x.go", tag + reads, tag + writes, "tax: not-known, " + both + "importers-not-compared build-tag[store/x.go]\nstore: not-known, " + both + "files-not-compared build-tag[store/x.go]\n" + kept},
		"with other imports": {"store/x.go", tag + reads, tag + "package store\n\nimport \"fmt\"\n\nvar _ = fmt.Sprint\n", "store: not-known, " + both + "files-not-compared build-tag[store/x.go]\ntax: kept\n" + kept},
		// It needs no import of the package that it names.
		"tied by its name":     {"store/x.go", tag + reads, tag + tied, "tax: not-known, " + both + "importers-not-compared build-tag[store/x.go]\nstore: not-known, " + both + "files-not-compared build-tag[store/x.go]\n" + kept},
		"tied by it, and read": {"store/x.go", "package store\n", tied, "tax: to-review, new-issue Global Complexity\nstore: to-review, new-issue Global Complexity\n" + kept},
		"removed":              {"store/x.go", tag + reads, "", "store: not-known, " + both + "files-not-compared build-tag[store/x.go]\ntax: kept\n" + kept},
		"with imports that do not parse": {"store/x.go", tag + reads, tag + "package store\n\nimport tax\n", "tax: not-known, " + both + "issues-not-compared-whole []\nstore: not-known, " + both +
			"files-not-compared build-tag[store/x.go], " + both + "issues-not-compared-whole []\nweb: not-known, " + both + "issues-not-compared-whole []\nfar: not-known, " + both +
			"issues-not-compared-whole []\ngap [new-issue worsened-issue] imports-not-read false\n0 others, 0 not known\n"},
	} {
		root := changedShop(t, map[string]string{test.file: test.before}, map[string]string{test.file: test.after})
		if got := decidedIn(t, root); got != test.want {
			t.Errorf("with a file %s the answers are\n%s\nwant\n%s", name, got, test.want)
		}
	}
}

// An issue of the package in its new place is of no package that the pattern selects.
func TestTheFileOfTheDecisionsBringsNoneBackByItself(t *testing.T) {
	const decisions, more = "version = 1\n[[decisions]]\nid = \"one\"\npackages = [\"store\"]\nreason = \"One\"\nreview_on = [\"changed\"]\n", "# more\n"
	const byReadme = "one: not-known, [changed] not for files-not-compared not-go[store/README.md]\n0 others, 0 not known\n"
	for name, test := range map[string]struct{ file, content, want string }{
		"a new one":               {"", "", "1 others, 0 not known\n"},
		"one that changed":        {"store/.coupling-context.toml", decisions, "1 others, 0 not known\n"},
		"a document of a package": {"store/README.md", "one", byReadme},
	} {
		files := decidedShop(map[string]string{".coupling-context.toml": "version = 1\n"})
		if test.file != "" {
			files[test.file] = test.content
		}
		root := repositoryOf(t, files)
		if test.file != "" {
			write(t, filepath.Join(root, filepath.FromSlash(test.file)), test.content+more)
		}
		context := filepath.Join(root, "store", ".coupling-context.toml")
		write(t, context, strings.ReplaceAll(decisions, "\"store\"", "\"**\"")+more)
		if got := decidedIn(t, root, context); got != test.want {
			t.Errorf("with %s the answers are\n%s\nwant\n%s", name, got, test.want)
		}
	}
}

func TestADecisionAboutAPackageThatIsGoneIsNotKept(t *testing.T) {
	const moved = "package tax\n\nvar Rate = 1\n\nfunc Of(n int) int { return n * Rate }\n"
	const both = "[new-issue worsened-issue] not for "
	storeWrites := strings.ReplaceAll(writes, "shop/tax", "shop/billing/tax") + "\nfunc Get() int { return tax.Of(1) }\n"
	for name, test := range map[string]struct {
		packages string
		after    map[string]string
		want     string
	}{
		"the only one":              {`"tax"`, map[string]string{"tax/tax.go": "", "billing/tax/tax.go": moved, "store/store.go": storeWrites}, "not-known, " + both + "pattern-selects-no-package at the revision[tax]"},
		"one of those of a pattern": {`"{tax,far}"`, map[string]string{"tax/tax.go": "", "billing/tax/tax.go": moved, "store/store.go": storeWrites}, "not-known, " + both + "packages-gone [tax]"},
		"one that stayed":           {`"tax"`, map[string]string{"tax/tax.go": moved + "\nfunc more() {}\n"}, "kept"},
	} {
		before := map[string]string{".coupling-context.toml": "version = 1\n" + strings.Replace(decisionOf("one", test.packages), `"changed", `, "", 1)}
		got := decidedIn(t, changedShop(t, before, test.after))
		if want := "one: " + test.want + "\n0 others, 0 not known\n"; got != want {
			t.Errorf("of a decision about %s the answer is\n%s\nwant\n%s", name, got, want)
		}
	}
}

func TestTheDecisionsOfAPackageInFocusAreThoseThatSelectIt(t *testing.T) {
	found := run(t, analysis.Options{Path: directoryOf(t, decidedShop(nil)), WithoutHistory: true, TellsContext: true})
	for _, pkg := range found.Project.Packages() {
		focus := found.Focus(pkg)
		var ids []string
		for _, each := range focus.Recorded.Decisions {
			ids = append(ids, each.ID)
		}
		if want := []string{"about-" + strings.TrimPrefix(pkg.ImportPath, "example.com/shop/")}; !slices.Equal(ids, want) || focus.Shared != nil {
			t.Errorf("of %s the decisions are %q and the rules %+v, want %q and none", pkg.ImportPath, ids, focus.Shared, want)
		}
	}
}
