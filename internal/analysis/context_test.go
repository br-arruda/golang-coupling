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
	"github.com/br-arruda/golang-coupling/internal/review"
)

const contextOfShop = `version = 1

[[rules]]
id = "cents"
packages = ["store", "web", "old", "kit"]
description = "A price is in cents"
verification = ["go test ./web"]

[[rules]]
id = "names"
packages = ["api/**", "cmd"]
description = "A name is never empty"
`

// ruledShop has packages that no code ties, but for kit, which is test support.
func ruledShop() map[string]string {
	return map[string]string{
		"go.mod": goModOfShop, ".coupling-context.toml": contextOfShop,
		"store/store.go": "package store\n\nfunc Get() {}\n\nfunc clean() {}\n", "store/store_test.go": "package store\n",
		"web/web.go": "package web\n\nfunc Serve() {}\n", "old/old.go": "package old\n\nfunc Old() {}\n",
		"kit/kit.go": "package kit\n\nimport \"testing\"\n\nfunc Help(testing.TB) {}\n",
		"api/api.go": "package api\n\nfunc Call() {}\n", "cmd/cmd.go": "package cmd\n\nfunc Run() {}\n",
	}
}

// declaredIn reads the context of a directory as the command does.
func declaredIn(t *testing.T, now *analysis.Analysis, path, file string) *analysis.Analysis {
	t.Helper()
	context, err := analysis.Options{Path: path}.Context(file)
	if err != nil {
		t.Fatal(err)
	}
	now.Declare(context)
	return now
}

// rulesIn tells each rule in a line: the packages that changed, and the others.
func rulesIn(shared *review.Shared) string {
	if shared == nil {
		return "no file"
	}
	var text strings.Builder
	names := func(all []review.Neighbour) string {
		var directories []string
		for _, each := range all {
			directories = append(directories, each.Directory+"="+each.ImportPath)
		}
		return strings.Join(directories, ",")
	}
	for _, each := range shared.Rules {
		_, _ = fmt.Fprintf(&text, "%s (%s; %s): %s | %s\n", each.ID, each.Description, strings.Join(each.Verification, ","), names(each.Touched), names(each.Others))
	}
	return strings.ReplaceAll(text.String(), "example.com/shop", "")
}

func TestARuleIsToldWhenAPackageOfItHasADeclarationThatChanged(t *testing.T) {
	const cents, names = "cents (A price is in cents; go test ./web): ", "names (A name is never empty; ): "
	t.Parallel()
	for name, test := range map[string]struct {
		files map[string]string // empty for one that is gone
		want  string
	}{
		"nothing":                 {nil, ""},
		"a name that others see":  {map[string]string{"store/store.go": "package store\n\nfunc Get(id int) {}\n\nfunc clean() {}\n"}, cents + "store=/store | kit=/kit,old=/old,web=/web\n"},
		"only inside":             {map[string]string{"store/store.go": "package store\n\nfunc Get() {}\n\nfunc clean() { _ = 1 }\n"}, cents + "store=/store | kit=/kit,old=/old,web=/web\n"},
		"a comment and a test":    {map[string]string{"store/store.go": "package store\n\n// Get gives.\nfunc Get() {}\n\nfunc clean() {}\n", "store/store_test.go": "package store\n\nfunc help() {}\n"}, ""},
		"test support":            {map[string]string{"kit/kit.go": "package kit\n\nimport \"testing\"\n\nfunc Help(testing.TB, int) {}\n"}, ""},
		"a package that is gone":  {map[string]string{"old/old.go": ""}, cents + "old=/old | kit=/kit,store=/store,web=/web\n"},
		"another name of package": {map[string]string{"old/old.go": "package older\n\nfunc Old() {}\n"}, cents + "old=/old | kit=/kit,store=/store,web=/web\n"},
		"a new package":           {map[string]string{"api/new/new.go": "package fresh\n"}, names + "api/new=/api/new | api=/api,cmd=/cmd\n"},
		"a package that moved, which is gone from one directory and new in another": {
			map[string]string{"old/old.go": "", "api/old/old.go": "package old\n\nfunc Old() {}\n"},
			cents + "old=/old | kit=/kit,store=/store,web=/web\n" + names + "api/old=/api/old | api=/api,cmd=/cmd\n",
		},
		"every package of a rule": {
			map[string]string{"api/api.go": "package api\n", "cmd/cmd.go": "package cmd\n\nfunc Run(int) {}\n"}, names + "api=/api,cmd=/cmd | \n",
		},
		"two rules": {
			map[string]string{"cmd/cmd.go": "package cmd\n\nfunc Run(int) {}\n", "web/web.go": "package web\n"},
			cents + "web=/web | kit=/kit,old=/old,store=/store\n" + names + "cmd=/cmd | api=/api\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := repositoryOf(t, ruledShop())
			for file, content := range test.files {
				if file := filepath.Join(root, filepath.FromSlash(file)); content == "" {
					if err := os.Remove(file); err != nil {
						t.Fatal(err)
					}
				} else {
					write(t, file, content)
				}
			}

			got := reviewWithContext(t, root, "")

			if told := rulesIn(got.Shared); told != test.want {
				t.Errorf("the rules are\n%s\nwant\n%s", told, test.want)
			}
			if got.Shared.File != ".coupling-context.toml" {
				t.Errorf("the file is %q, want it from the analyzed directory", got.Shared.File)
			}
		})
	}
}

func reviewWithContext(t *testing.T, path, file string) *review.Review {
	t.Helper()
	options := analysis.Options{Path: path, AllIssues: true}
	revision, err := analysis.RevisionOf(options, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := revision.Review(realDirectory(t), declaredIn(t, run(t, options), path, file))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTheRulesOfAPackageInFocusAreThoseThatSelectIt(t *testing.T) {
	root := directoryOf(t, ruledShop())
	found := declaredIn(t, run(t, analysis.Options{Path: root, WithoutHistory: true}), root, "")
	for _, pkg := range found.Project.Packages() {
		if pkg.ImportPath != "example.com/shop/api" {
			continue
		}
		if got, want := rulesIn(found.Focus(pkg).Shared), "names (A name is never empty; ): api=/api | cmd=/cmd\n"; got != want {
			t.Errorf("the rules are\n%s\nwant\n%s", got, want)
		}
	}
}

func TestWithNoContextFileAReviewHasNoRuleAndNoWordOfIt(t *testing.T) {
	files := ruledShop()
	delete(files, ".coupling-context.toml")
	root := repositoryOf(t, files)

	if got := reviewWithContext(t, root, ""); got.Shared != nil {
		t.Errorf("the rules are %+v, want none", got.Shared)
	}
}

func TestAPatternOfARuleThatSelectsNoPackageIsANoteOfWhatWasNotAnalyzed(t *testing.T) {
	files := ruledShop()
	// The one of a package that is not built here is no mistake.
	files[".coupling-context.toml"] = strings.Replace(contextOfShop, `"cmd"`, `"cmd", "gone/**", "system"`, 1)
	files["system/x_windows.go"] = "package system\n"
	root := repositoryOf(t, files)

	got := notesByName(reviewWithContext(t, root, ""))

	if note := got["rules-unmatched"]; !strings.Contains(note, "1 pattern of the declared rules (names: gone/**) selected no package") {
		t.Errorf("the notes are %+v, want the pattern with the id of its rule", got)
	}
}

func notesByName(of *review.Review) map[string]string {
	notes := map[string]string{}
	for _, each := range of.Unknown.Manifest.Notes {
		notes[each.Name] = each.Text
	}
	return notes
}

func TestTheRulesOfAFileAboveTheAnalyzedDirectoryAreToldForWhatWasAnalyzed(t *testing.T) {
	files := map[string]string{".coupling-context.toml": strings.Replace(contextOfShop, `"store", "web", "old", "kit"`, `"shop/*", "other"`, 1), "other/go.mod": "module example.com/other\n", "other/o.go": "package other\n"}
	for file, content := range ruledShop() {
		if file != ".coupling-context.toml" {
			files["shop/"+file] = content
		}
	}
	repository := repositoryOf(t, files)
	write(t, filepath.Join(repository, "shop", "web", "web.go"), "package web\n")

	got := reviewWithContext(t, filepath.Join(repository, "shop"), "")

	want := "cents (A price is in cents; go test ./web): web=/web | api=/api,cmd=/cmd,kit=/kit,old=/old,store=/store\n"
	if told := rulesIn(got.Shared); told != want || got.Shared.File != ".coupling-context.toml" {
		t.Errorf("of %q the rules are\n%s\nwant\n%s", got.Shared.File, told, want)
	}
	notes := notesByName(got)
	if !strings.Contains(notes["context-outside"], "The context file ../.coupling-context.toml is outside") || notes["rules-unmatched"] != "" {
		t.Errorf("the notes are %q, want the one of the file above alone", slices.Sorted(maps.Keys(notes)))
	}
}

func TestTheContextDoesNotChangeWhatIsJudged(t *testing.T) {
	root := directoryOf(t, ruledShop())
	got := run(t, analysis.Options{Path: root, WithoutHistory: true, AllIssues: true})
	score, issues := got.Report.Score, slices.Clone(got.Report.Issues)

	declaredIn(t, got, root, "")

	if got.Report.Score != score || !slices.Equal(got.Report.Issues, issues) {
		t.Errorf("the report has become %+v", got.Report)
	}
}

func TestAContextOfADirectoryThatIsNotThereIsToldAsTheAnalysisTellsIt(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")

	_, err := analysis.Options{Path: missing}.Context("")
	_, want := analysis.Run(analysis.Options{Path: missing})

	if err == nil || want == nil || err.Error() != want.Error() {
		t.Errorf("the error is %v, want %v", err, want)
	}
}
