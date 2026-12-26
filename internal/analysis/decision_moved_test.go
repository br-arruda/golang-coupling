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
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// movedShop is changedShopWith with shelf in the place of store, changed this number of times, and with a decision for each of these places
// and each trigger of the issues alone.
func movedShop(t *testing.T, more map[string]string, times int, places ...string) (root string) {
	t.Helper()
	files := map[string]string{"store/store.go": "", "web/web.go": webOf("shelf")}
	maps.Copy(files, more)
	var decisions strings.Builder
	decisions.WriteString("version = 1\n")
	for _, place := range places {
		for _, trigger := range config.Triggers[1:3] {
			_, _ = fmt.Fprintf(&decisions, "\n[[decisions]]\nid = \"%s %s\"\npackages = [\"%s\"]\nreason = \"One\"\nreview_on = [\"%s\"]\n", place, trigger, place, trigger)
		}
	}
	files[".coupling-context.toml"] = decisions.String()
	root = changedShopWith(t, files, nil)
	for time := range times {
		write(t, filepath.Join(root, "shelf", "shelf.go"), strings.Replace(files["shelf/shelf.go"], "tax.Of(0)", fmt.Sprintf("tax.Of(%d)", time+1), 1))
		git(t, root, "commit", "--quiet", "--message", "again", "--", "shelf/shelf.go")
	}
	return root
}

func webOf(directory string) string {
	return "package web\n\nimport \"example.com/shop/" + directory + "\"\n\nvar Level int\n\nfunc Serve() int { return " + directory + ".Get() }\n"
}

// Every note on the files or the packages that came from another directory, against each trigger of the issues and each place that a decision
// may be about: rack, where the code of shelf is now, which web uses and which uses tax, and far, which has nothing to do with it.
func TestADecisionOnAPackageThatMovedIsKeptOnlyWhenNoIssueOfItMayBeMissing(t *testing.T) {
	t.Parallel()
	const (
		shelf    = "package shelf\n\nimport \"example.com/shop/tax\"\n\nvar Size int\n\nfunc Get() int { return tax.Of(1) }\n\nfunc Put(n int) { _ = tax.Of(0) }\n"
		sets     = "\nfunc set() { tax.Rate = 2 }\n"
		more     = "\ntype One struct{ a, b, c int }\n\ntype Two struct{ d, e, f int }\n\nfunc (One) Do() int { return 1 }\n\nfunc (Two) Do() int { return 2 }\n"
		rewrites = "package rack\n\nimport \"example.com/shop/tax\"\n\ntype Case struct{}\n\nfunc (Case) Open() {}\n\nfunc Get() int { return 1 }\n" + sets
		larger   = "package rack\n\ntype One struct{}\n\ntype Two struct{}\n\ntype Six struct{}\n\nfunc (One) Do() {}\n\nfunc (Two) Do() {}\n\nfunc (Six) Do() {}\n"
		setsWeb  = "package far\n\nimport \"example.com/shop/web\"\n\nfunc Away() { web.Level = 1 }\n"
		none     = "rack: new K, worsened K\ntax: new K, worsened K\nweb: new K, worsened K\nfar: new K, worsened K\n"
		ofTax    = "rack: new R, worsened N\ntax: new R, worsened N\nweb: new K, worsened K\nfar: new K, worsened K\n"
	)
	moves := func(t *testing.T, root string) {
		t.Helper()
		put(t, root, "shelf/shelf.go", "rack/shelf.go")
		write(t, filepath.Join(root, "web", "web.go"), webOf("rack"))
	}
	replaces := func(t *testing.T, root string) {
		t.Helper()
		if err := os.RemoveAll(filepath.Join(root, "shelf")); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(root, "rack", "x.go"), rewrites)
		write(t, filepath.Join(root, "web", "web.go"), webOf("rack"))
	}
	for name, test := range map[string]struct {
		more  map[string]string
		times int // how often shelf was changed where it was
		moved func(t *testing.T, root string)
		want  string
		why   review.Why // of all that is not known
	}{
		"commits-from-elsewhere": {map[string]string{"shelf/shelf.go": shelf}, 6, moves, none, ""},
		"files-from-elsewhere": {map[string]string{"shelf/shelf.go": shelf}, 6, func(t *testing.T, root string) {
			t.Helper()
			moves(t, root)
			write(t, filepath.Join(root, "rack", "shelf.go"), strings.Replace(shelf, "package shelf", "package rack", 1)+"\nfunc Count() int { return 1 }\n")
		},
			"rack: new N, worsened N\ntax: new N, worsened N\nweb: new N, worsened N\nfar: new K, worsened K\n", review.VolatilityNotWhole},
		"the volatility is the same": {map[string]string{"shelf/shelf.go": shelf}, 1, moves, none, ""},
		"the volatility is declared": {map[string]string{"shelf/shelf.go": shelf, ".coupling.toml": "[subdomains]\ncore = [\"rack\", \"shelf\"]\n"}, 6, moves, none, ""},
		"packages-from-elsewhere":    {map[string]string{"shelf/shelf.go": shelf + sets}, 1, moves, none, ""},
		"packages-from-elsewhere, with an issue more": {map[string]string{"shelf/shelf.go": shelf + more + sets, "far/far.go": "package far\n\nvar Rate int\n"}, 1, func(t *testing.T, root string) {
			t.Helper()
			moves(t, root)
			text := strings.Replace(strings.Replace(shelf, "package shelf", "package rack", 1), "import ", "import \"example.com/shop/far\"\n\nimport ", 1)
			write(t, filepath.Join(root, "rack", "shelf.go"), text+more+strings.Replace(sets, "tax", "far", 1))
		}, "rack: new R, worsened K\ntax: new K, worsened K\nweb: new K, worsened K\nfar: new R, worsened K\n", ""},
		"packages-not-paired":        {map[string]string{"shelf/shelf.go": shelf + sets}, 1, replaces, ofTax, review.IssuesNotPaired},
		"none was there to be found": {map[string]string{"shelf/shelf.go": shelf}, 1, replaces, strings.ReplaceAll(ofTax, "worsened N", "worsened K"), ""},
		"packages-not-paired, beside a new issue of others": {map[string]string{"shelf/shelf.go": shelf + sets}, 1, func(t *testing.T, root string) {
			t.Helper()
			replaces(t, root)
			write(t, filepath.Join(root, "far", "far.go"), setsWeb)
		}, strings.ReplaceAll(ofTax, "new K", "new R"), review.IssuesNotPaired},
		"packages-in-others": {map[string]string{"shelf/shelf.go": shelf + sets, "rack/rack.go": larger}, 1, moves, ofTax, review.IssuesNotPaired},
		"packages-in-others, with no issue but one of others": {map[string]string{"shelf/shelf.go": shelf, "rack/rack.go": larger, "far/far.go": setsWeb}, 1, func(t *testing.T, root string) {
			t.Helper()
			moves(t, root)
			write(t, filepath.Join(root, "rack", "shelf.go"), strings.NewReplacer("package shelf", "package rack", "tax.Of(0)", "tax.Of(1)").Replace(shelf)+sets)
			write(t, filepath.Join(root, "far", "far.go"), "package far\n")
		}, strings.ReplaceAll(ofTax, "worsened N", "worsened K"), ""},
		"packages-in-others, at the other end": {map[string]string{"shelf/shelf.go": shelf, "rack/rack.go": larger, "web/web.go": webOf("shelf") + "\nfunc set() { shelf.Size = 1 }\n"}, 1, func(t *testing.T, root string) {
			t.Helper()
			moves(t, root)
			write(t, filepath.Join(root, "web", "web.go"), webOf("rack")+"\nfunc set() { rack.Size = 1 }\n")
		}, "rack: new R, worsened N\ntax: new K, worsened K\nweb: new R, worsened N\nfar: new K, worsened K\n", review.IssuesNotPaired},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			places := []string{"rack", "tax", "web", "far"}
			root := movedShop(t, test.more, test.times, places...)
			test.moved(t, root)

			got := reviewSince(t, root)

			answers := map[string]string{}
			for _, each := range got.Decided.Told {
				answers[each.ID] = map[review.Answer]string{review.ToReview: "R", review.NotKnown: "N", review.Kept: "K"}[each.Answer]
				for _, missing := range each.Missing {
					if missing.Why != test.why || !slices.Equal(missing.Names, []string{"rack"}) {
						t.Errorf("%s is not known for %s of %v, want %s of rack", each.ID, missing.Why, missing.Names, test.why)
					}
				}
			}
			var all strings.Builder
			for _, place := range places {
				_, _ = fmt.Fprintf(&all, "%s: new %s, worsened %s\n", place, answers[place+" new-issue"], answers[place+" worsened-issue"])
			}
			if all.String() != test.want {
				t.Errorf("the answers are\n%s\nwant\n%s\nfor\n%s", all.String(), test.want, answersOf(got.Decided))
			}
		})
	}
}

// Of a module that has the path that it had, the path says where its package went, whatever it declares now.
func TestAPackageOfAModuleThatMovedMayHaveNoIssueOfAnotherOne(t *testing.T) {
	t.Parallel()
	const kit = "package kit\n\nimport \"example.com/shop/%[1]s\"\n\nfunc %[2]s() { %[1]s.Rate = 2 }\n"
	files := map[string]string{"go.work": "go 1.24\n\nuse .\nuse ./shelf\n", "shelf/go.mod": "module example.com/kit\n\ngo 1.24\n", "shelf/shelf.go": fmt.Sprintf(kit, "tax", "Get"),
		"web/web.go": "package web\n", "far/far.go": "package far\n\nvar Rate int\n"}
	root := movedShop(t, files, 0, "rack", "far")
	if err := os.RemoveAll(filepath.Join(root, "shelf")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "go.work"), "go 1.24\n\nuse .\nuse ./rack\n")
	write(t, filepath.Join(root, "rack", "go.mod"), files["shelf/go.mod"])
	write(t, filepath.Join(root, "rack", "x.go"), fmt.Sprintf(kit, "far", "Other"))

	got := decidedIn(t, root)

	if !strings.Contains(got, "far new-issue: to-review, new-issue Global Complexity\n") || !strings.Contains(got, "far worsened-issue: kept\n") || !strings.Contains(got, "rack worsened-issue: kept\n") {
		t.Errorf("the answers are\n%s\nwant a new issue of rack and far, and none that may have got worse", got)
	}
}

// The two that say that something is not known name no package, so any may be the one.
func TestWhereItIsNotKnownWhichFilesCameFromElsewhereNoDecisionOnIssuesIsKept(t *testing.T) {
	t.Parallel()
	for _, note := range []string{"files-from-elsewhere-not-read", "files-from-elsewhere-not-compared"} {
		root := changedShopWith(t, nil, nil)
		options := analysis.Options{Path: root, TellsContext: true}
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
		now.Manifest.Notes = append(now.Manifest.Notes, manifest.Note{Name: note})
		comparison := balance.Compare(then.Report, now.Report)

		now.Decide(got, then, &comparison, now.Owners(got))

		if got, want := answersOf(got.Decided), "gap [new-issue worsened-issue] "+note+" false\n0 others, 0 not known\n"; !strings.HasSuffix(got, want) || strings.Contains(got, "kept") {
			t.Errorf("the answers are\n%s\nwant none kept, and in the end\n%s", got, want)
		}
	}
}
