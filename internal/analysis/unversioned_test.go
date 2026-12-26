package analysis_test

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

const writesTheGenerated = "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Set() { gen.X = 1 }\n"

// comparedWith compares the analysis of now with that of the revision, and gives the note about what no revision has.
func comparedWith(t *testing.T, path, revision string) (now, then *analysis.Analysis, changed balance.Comparison, note string) {
	t.Helper()
	return comparedFrom(t, path, revision, "")
}

// comparedFrom is comparedWith for a revision that was prepared in a directory, when one is given.
func comparedFrom(t *testing.T, path, revision, prepared string) (now, then *analysis.Analysis, changed balance.Comparison, note string) {
	t.Helper()
	options := analysis.Options{Path: path, AllIssues: true, Present: present}
	now = run(t, options)
	found, err := analysis.RevisionOf(options, revision)
	if err != nil {
		t.Fatal(err)
	}
	if prepared != "" {
		if err := found.ReadFrom(prepared); err != nil {
			t.Fatal(err)
		}
	}
	then, err = found.Run(realDirectory(t), now)
	if err != nil {
		t.Fatal(err)
	}
	for _, each := range then.Manifest.Notes {
		if each.Name == "files-of-no-revision" {
			note = each.Text
		}
	}
	return now, then, balance.Compare(then.Report, now.Report), note
}

// wantNoChange wants the analysis of HEAD to be that of a checkout with no change, with so many issues, and gives both.
func wantNoChange(t *testing.T, path string, issues int) (now, then *analysis.Analysis, note string) {
	t.Helper()
	return wantNoChangeFrom(t, path, "", issues)
}

// wantNoChangeFrom is wantNoChange for HEAD prepared in a directory, when one is given.
func wantNoChangeFrom(t *testing.T, path, prepared string, issues int) (now, then *analysis.Analysis, note string) {
	t.Helper()
	now, then, changed, note := comparedFrom(t, path, "HEAD", prepared)
	if len(changed.New)+len(changed.Resolved)+len(changed.Worsened) != 0 || changed.Unchanged != issues {
		t.Errorf("in %s the comparison with HEAD is %+v, want only %d issues that are unchanged", path, changed, issues)
	}
	if !reflect.DeepEqual(then.Report, now.Report) || !reflect.DeepEqual(then.CoChanges, now.CoChanges) || then.Name != now.Name || then.Files != now.Files {
		t.Errorf("in %s the analysis of HEAD is\n%+v\nwant that of now\n%+v", path, then, now)
	}
	return now, then, note
}

func wantNote(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("the note is %q, want %q", got, want)
	}
}

func linkIn(t *testing.T, root, file, to string) {
	t.Helper()
	if err := os.Symlink(filepath.FromSlash(to), filepath.Join(root, filepath.FromSlash(file))); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}
}

func TestIgnoredCodeIsUnchangedInACheckoutWithNoChange(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": writesTheGenerated, ".gitignore": "/gen/\n",
		".coupling.toml": "[analysis]\nexclude = ['gen/left_out.go']\n",
	})
	for file, content := range map[string]string{
		"gen.go": "package gen\n\nvar X int\n", "left_out.go": "package gen\n", "gen_windows.go": "package gen\n", "testdata/a.go": "package testdata\n",
	} {
		write(t, filepath.Join(repository, "gen", file), content)
	}

	_, _, note := wantNoChange(t, repository, 1)

	wantNote(t, note, "1 file that no revision has was taken as unchanged, with what the checkout has now, so what changed in such a file is not told: "+
		"1 that git ignores (gen/gen.go).")
}

func TestTheCodeOfASubmoduleIsUnchangedInACheckoutWithNoChange(t *testing.T) {
	t.Parallel()
	inner := repositoryOf(t, map[string]string{"gen.go": "package gen\n\nvar X int\n", "deep/deep.go": "package deep\n"})
	repository := repositoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "web/web.go": writesTheGenerated})
	git(t, repository, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", inner, "gen")
	git(t, repository, "commit", "--quiet", "--message", "a submodule")

	_, _, note := wantNoChange(t, repository, 1)

	wantNote(t, note, "2 files that no revision has were taken as unchanged, with what the checkout has now, so what changed in such a file is not told: "+
		"2 of submodules (gen/gen.go, gen/deep/deep.go).")
}

func TestWhatALinkLeadsToIsUnchangedInACheckoutWithNoChange(t *testing.T) {
	t.Parallel()
	outside := directoryOf(t, map[string]string{"x.go": "package gen\n\nvar X int\n"})
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": writesTheGenerated, "gen/doc.go": "package gen\n", "shared/text": "package gen\n\nvar Y int\n",
	})
	linkIn(t, repository, "gen/x.go", outside+"/x.go")
	linkIn(t, repository, "gen/y.go", "../shared/text")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "links")

	_, _, note := wantNoChange(t, repository, 1)

	wantNote(t, note, "1 file that no revision has was taken as unchanged, with what the checkout has now, so what changed in such a file is not told: "+
		"1 behind links (gen/x.go).")
}

// everyInput is a repository in a module that is above it, with all that an analysis reads and no revision has, and with what
// is behind a link only when it is asked for: a system may refuse to make one.
func everyInput(t *testing.T, withLinks bool) string {
	t.Helper()
	inner := repositoryOf(t, map[string]string{"go.mod": "module example.com/lib\n", "lib.go": "package lib\n\nvar X int\n"})
	above := directoryOf(t, map[string]string{"go.mod": "module example.com/all\n", "in/repository/x": "", "x.go": "package gen\n\nvar Behind int\n"})
	repository := filepath.Join(above, "in", "repository")
	for file, content := range map[string]string{
		".gitignore": "ignored*\ngo.work\n",
		"web/web.go": "package web\n\nimport (\n\t\"example.com/all/in/repository/gen\"\n\t\"example.com/all/in/repository/ignored\"\n\t\"example.com/lib\"\n" +
			"\t\"example.com/tool\"\n)\n\nfunc Set() { gen.Beside, ignored.X, lib.X, tool.X = 1, 1, 1, 1 }\n",
		"gen/gen.go": "package gen\n", "mixed/mixed.go": "package mixed\n", "apart/apart.go": "package apart\n", "tool/tool.go": "package tool\n\nvar X int\n",
	} {
		write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
	}
	if withLinks {
		linkIn(t, repository, "gen/behind.go", "../../../x.go")
		write(t, filepath.Join(repository, "web", "behind.go"), "package web\n\nimport \"example.com/all/in/repository/gen\"\n\nfunc SetBehind() { gen.Behind = 1 }\n")
	}
	gittest.Init(t, repository)
	git(t, repository, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", inner, "lib")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "the first")
	for file, content := range map[string]string{
		"gen/ignored_beside.go": "package gen\n\nvar Beside int\n", "gen/ignored_test.go": "package gen\n\nimport _ \"example.com/all/in/repository/web\"\n",
		"mixed/ignored_main.go": "package main\n", "ignored/x.go": "package ignored\n\nvar X int\n", "go.work": "go 1.27\n\nuse ./lib\n", "lib/ignored.go": "package lib\n\nvar Y int\n",
		"apart/go.mod": "", "tool/go.mod": "module example.com/tool\n",
	} {
		write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
	}
	write(t, filepath.Join(repository, ".git", "info", "exclude"), "/apart/go.mod\n/tool/go.mod\n")
	git(t, repository, "clone", "--quiet", "--no-local", inner, "ignored-repository")
	write(t, filepath.Join(repository, "ignored-repository", "go.mod"), "module example.com/other\n")
	if withLinks {
		write(t, filepath.Join(repository, "ignored-link", "README.md"), "")
		linkIn(t, repository, "ignored-link/link.go", "../../../x.go")
	}
	return repository
}

func TestWhateverAnAnalysisOfNowReadsIsUnchangedInACheckoutWithNoChange(t *testing.T) {
	t.Parallel()
	const follows = " files that no revision has were taken as unchanged, with what the checkout has now, so what changed in such a file is not told: "
	const ignored = " that git ignores (apart/go.mod, tool/go.mod, go.work, gen/ignored_beside.go, gen/ignored_test.go and "
	const ofSubmodules = " more), 3 of submodules (lib/go.mod, lib/ignored.go, lib/lib.go), "
	const above = "1 outside the repository (../../go.mod)."
	for name, test := range map[string]struct {
		withLinks bool
		want      string
	}{
		"with links":    {true, "13" + follows + "8" + ignored + "3" + ofSubmodules + "1 behind links (gen/behind.go), " + above},
		"without links": {false, "11" + follows + "7" + ignored + "2" + ofSubmodules + above},
	} {
		t.Run(name, func(t *testing.T) {
			repository := everyInput(t, test.withLinks)
			before := stateOf(t, repository)

			if couplings := run(t, analysis.Options{Path: repository}).Report.InternalCouplings; couplings != 4 {
				t.Errorf("the analysis of now has %d couplings between packages of the project, want those of web to gen, ignored, lib and tool", couplings)
			}
			_, _, note := wantNoChange(t, repository, 2)
			wantNoChange(t, filepath.Join(repository, "web"), 0)
			wantNoChange(t, filepath.Join(repository, "tool"), 0)

			wantNote(t, note, test.want)
			if after := stateOf(t, repository); !maps.Equal(after, before) {
				t.Errorf("the files of the repository were\n%v\nand are\n%v", before, after)
			}
		})
	}
}

func TestWhatTheChangeDidWithCodeOfNoRevisionIsStillNew(t *testing.T) {
	t.Parallel()
	files := map[string]string{"go.mod": "module example.com/shop\n", "web/web.go": "package web\n", ".gitignore": "/gen/\nforced.go\n",
		".coupling.toml": "[subdomains]\ncore = ['gen', 'lib']\n"}
	inner, outside := repositoryOf(t, map[string]string{"gen.go": "package gen\n\nvar X int\n"}), directoryOf(t, map[string]string{"x.go": writesTheGenerated})
	change := func(t *testing.T, edit func(t *testing.T, root string)) (changed balance.Comparison, then *analysis.Analysis, note string) {
		t.Helper()
		repository := repositoryOf(t, files)
		write(t, filepath.Join(repository, "gen", "gen.go"), "package gen\n\nvar X int\n")
		edit(t, repository)
		_, then, changed, note = comparedWith(t, repository, "HEAD~1")
		return changed, then, note
	}
	commit := func(t *testing.T, root string) {
		t.Helper()
		git(t, root, "add", "--all")
		git(t, root, "commit", "--quiet", "--message", "a change")
	}
	for name, edit := range map[string]func(t *testing.T, root string){
		"a coupling to a package that git ignores": func(t *testing.T, root string) {
			t.Helper()
			write(t, filepath.Join(root, "web", "web.go"), writesTheGenerated)
			commit(t, root)
		},
		"a file that git does not have yet": func(t *testing.T, root string) {
			t.Helper()
			write(t, filepath.Join(root, "web", "web.go"), "package web\n\nvar X int\n")
			commit(t, root)
			write(t, filepath.Join(root, "web", "set.go"), writesTheGenerated)
		},
		"a file that git has although it is told to ignore it": func(t *testing.T, root string) {
			t.Helper()
			write(t, filepath.Join(root, "web", "forced.go"), writesTheGenerated)
			git(t, root, "add", "--force", "web/forced.go")
			commit(t, root)
		},
		"a link": func(t *testing.T, root string) {
			t.Helper()
			linkIn(t, root, "web/set.go", outside+"/x.go")
			commit(t, root)
		},
		"a link that leads elsewhere": func(t *testing.T, root string) {
			t.Helper()
			linkIn(t, root, "web/set.go", "../web/web.go/none")
			git(t, root, "add", "--all")
			git(t, root, "commit", "--quiet", "--amend", "--message", "the first")
			if err := os.Remove(filepath.Join(root, "web", "set.go")); err != nil {
				t.Fatal(err)
			}
			linkIn(t, root, "web/set.go", outside+"/x.go")
			commit(t, root)
		},
		"a submodule": func(t *testing.T, root string) {
			t.Helper()
			write(t, filepath.Join(root, "web", "web.go"), strings.ReplaceAll(writesTheGenerated, "shop/gen", "shop/lib"))
			git(t, root, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", inner, "lib")
			commit(t, root)
		},
	} {
		t.Run(name, func(t *testing.T) {
			changed, then, note := change(t, edit)

			if len(changed.New) == 0 || changed.New[0].Kind != balance.CascadingChangeRisk || changed.New[0].Severity != balance.High {
				t.Errorf("the comparison is %+v, want one with a new strong coupling", changed)
			}
			if then.Report.InternalCouplings != 0 || !strings.HasSuffix(note, ": 1 that git ignores (gen/gen.go).") {
				t.Errorf("the revision has %d couplings and the note %q, want none and that only gen.go was taken", then.Report.InternalCouplings, note)
			}
		})
	}
}
