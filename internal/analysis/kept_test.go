package analysis_test

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// quarter is a project of twelve packages, d0 to d11: each imports some of those after it, writes a variable of one and calls functions of the
// others, and each of its 60 commits changes one or two files, in what others use or not. The numbers come from the seed.
func quarter(t *testing.T, seed uint64) string {
	t.Helper()
	const packages, files = 12, 2
	random := rand.New(rand.NewPCG(seed, 168))
	uses := map[string][2]string{}
	for one := range packages {
		var imports, body string
		for other := one + 1; other < packages; other++ {
			switch random.IntN(4) {
			case 0:
				body += fmt.Sprintf("\td%d.Level0 = 1\n", other)
			case 1:
				body += fmt.Sprintf("\td%d.Do1(%d)\n", other, one)
			default:
				continue
			}
			imports += fmt.Sprintf("\t\"example.com/shop/d%d\"\n", other)
		}
		uses[fmt.Sprintf("d%d/f0.go", one)] = [2]string{imports, body}
	}
	types := []string{"int", "int64", "uint8", "float64"}
	versions, inside := map[string]int{}, map[string]int{}
	textOf := func(file string) string {
		directory, at := path.Dir(file), strings.TrimSuffix(strings.TrimPrefix(path.Base(file), "f"), ".go")
		use := uses[file]
		return fmt.Sprintf("package %[1]s\n\nimport (\n%[3]s)\n\nvar Level%[2]s %[5]s\n\nfunc Do%[2]s(of int) int { return of }\n\nfunc %[1]sIs%[2]s() int {\n%[4]s\treturn %[6]d\n}\n",
			directory, at, use[0], use[1], types[versions[file]%len(types)], inside[file])
	}
	commits := []gittest.Commit{{At: present.AddDate(-1, 0, 0), Files: map[string]string{"go.mod": goModOfShop}}}
	for one := range packages {
		for at := range files {
			file := fmt.Sprintf("d%d/f%d.go", one, at)
			commits[0].Files[file] = textOf(file)
		}
	}
	for at := range 60 {
		changed := map[string]string{}
		for range 1 + random.IntN(2) {
			file := fmt.Sprintf("d%d/f%d.go", random.IntN(packages)*random.IntN(packages)/packages, random.IntN(files))
			if random.IntN(3) == 0 {
				versions[file]++
			}
			inside[file]++
			changed[file] = textOf(file)
		}
		commits = append(commits, gittest.Commit{At: present.AddDate(0, 0, at/2-60), Files: changed})
	}
	root := realDirectory(t)
	gittest.Init(t, root)
	gittest.Import(t, root, commits...)
	gittest.CheckOut(t, root)
	return root
}

// renames gives a package another directory beside its own, as a person does: its files get the new clause, and those that import it the new
// path.
func renames(t *testing.T, root, was, is string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(was), "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		put(t, root, was+"/"+filepath.Base(file), is+"/"+filepath.Base(file))
	}
	replaced := strings.NewReplacer(`shop/`+was+`"`, `shop/`+is+`"`, path.Base(was)+".", path.Base(is)+".")
	err = filepath.WalkDir(root, func(file string, _ os.DirEntry, err error) error {
		if err != nil || filepath.Ext(file) != ".go" {
			return err
		}
		text, err := os.ReadFile(file)
		if changed := replaced.Replace(string(text)); err == nil && changed != string(text) {
			write(t, file, changed)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

var fromLow = []coupling.Volatility{coupling.LowVolatility, coupling.MediumVolatility, coupling.HighVolatility}

// evidenceOf has, by the directory of each package of the shop, how volatile it is and how volatile what others use of it is, with what was
// counted for each.
func evidenceOf(got *analysis.Analysis) map[string][2]coupling.VolatilityEvidence {
	all := map[string][2]coupling.VolatilityEvidence{}
	for _, each := range got.Project.Packages() {
		traits, _ := got.Project.Traits(each)
		all[strings.TrimPrefix(each.ImportPath, "example.com/shop/")] = [2]coupling.VolatilityEvidence{traits.Volatility, traits.VolatilityForDependents()}
	}
	return all
}

// A person who moves code, with or without meaning it, starts no history again: no package looks more stable for it, and no grade is better.
// Which grade a project has rests on the volatility, so this is what a move could be used for.
func TestNoMoveMakesAVolatilityLowerNorAGradeBetter(t *testing.T) {
	t.Parallel()
	for seed := range uint64(12) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			root := quarter(t, seed)
			one := uint(1)
			options := analysis.Options{Path: root, AllIssues: true, Present: present, MaxDependents: &one, MaxDependencies: &one}
			before := run(t, options)
			went := map[string]string{} // by the directory before, the one now
			random := rand.New(rand.NewPCG(seed, 1))
			for step := range 4 {
				was := fmt.Sprintf("d%d", random.IntN(6))
				from := was
				if now, isMoved := went[was]; isMoved {
					from = now
				}
				went[was] = fmt.Sprintf("m%dof%s", step, was)
				renames(t, root, from, went[was])

				for _, where := range []string{"in no commit", "in a commit"} {
					if where == "in a commit" {
						git(t, root, "add", "--all")
						git(t, root, "commit", "--quiet", "--message", "moves")
					}
					after := run(t, options)

					is, are := evidenceOf(before), evidenceOf(after)
					for _, directory := range slices.Sorted(maps.Keys(is)) {
						now := directory
						if to, isMoved := went[directory]; isMoved {
							now = to
						}
						for at, of := range []string{"it", "what others use of it"} {
							had, has := is[directory][at], are[now][at]
							if has.Commits < had.Commits || has.Days < had.Days || slices.Index(fromLow, has.Volatility()) < slices.Index(fromLow, had.Volatility()) {
								t.Errorf("step %d, %s: the volatility of %s, for %s, was %+v and as %s it is %+v", step, where, directory, of, had, now, has)
							}
						}
					}
					if after.Report.Grade > before.Report.Grade {
						t.Errorf("step %d, %s: the grade was %s and is %s", step, where, before.Report.Grade, after.Report.Grade)
					}
				}
			}
		})
	}
}

// functionsOf are the first files of a package with so many functions, none of which another package uses.
func functionsOf(pkg string, count int) map[string]string {
	files := map[string]string{}
	for at := range 2 {
		var text strings.Builder
		_, _ = fmt.Fprintf(&text, "package %s\n", path.Base(pkg))
		if path.Base(pkg) == "main" || strings.HasPrefix(pkg, "cmd/") {
			text.Reset()
			text.WriteString("package main\n")
		}
		for each := range count / 2 {
			_, _ = fmt.Fprintf(&text, "\nfunc do%dOf%d() int { return %d }\n", each, at, each)
		}
		files[fmt.Sprintf("%s/f%d.go", pkg, at)] = text.String()
	}
	return files
}

// Each is the shape of a project of validation where one commit that only gave its packages another directory took the grade from C to A
// (spike 165): cmd/xp of xp-mcp-server, internal/cri/server of containerd, hugolib of hugo, and tsdb, storage and cmd/prometheus of Prometheus.
func TestAProjectKeepsItsGradeWhenItsVolatilePackagesGetAnotherDirectory(t *testing.T) {
	t.Parallel()
	// server depends on 7 packages, and app writes a variable of store, whose type changes.
	imports, uses, parts := "", "", map[string]string{}
	for at := range 7 {
		imports += fmt.Sprintf("\t\"example.com/shop/p%d\"\n", at)
		uses += fmt.Sprintf("\tp%[1]d.Do(%[1]d)\n", at)
		parts[fmt.Sprintf("p%d/p.go", at)] = fmt.Sprintf("package p%d\n\n// Do does.\nfunc Do(int) {}\n", at)
	}
	for at := range 25 { // couplings with nothing to tell, as a grade goes by the share of those that have
		parts[fmt.Sprintf("q%d/q.go", at)] = fmt.Sprintf("package q%d\n\nimport (\n\t\"example.com/shop/q%d\"\n\t\"example.com/shop/q%d\"\n)\n\n// Do does.\nfunc Do() {\n\tq%[2]d.Do()\n\tq%[3]d.Do()\n}\n", at, at+1, at+2)
	}
	parts["q25/q.go"], parts["q26/q.go"] = "package q25\n\n// Do does.\nfunc Do() {}\n", "package q26\n\n// Do does.\nfunc Do() {}\n"
	server := func(pkg string) string {
		return "package " + pkg + "\n\nimport (\n" + imports + ")\n\nfunc serve() {\n" + uses + "}\n\nvar turn = 0\n"
	}
	const (
		store = "package store\n\n// Limit is one.\nvar Limit int\n\n// Get gets.\nfunc Get() int { return 1 }\n\n// Put puts.\nfunc Put() int { return 2 }\n"
		app   = "package main\n\nimport \"example.com/shop/internal/store\"\n\nfunc main() { store.Limit = 1 }\n"
	)
	for name, test := range map[string]struct {
		files  map[string]string
		change func(commit int) map[string]string
		moves  map[string]string
		want   []string // the High issues, of the packages at their first directories
	}{
		"a command that is large": {files: functionsOf("cmd/xp", 242), moves: map[string]string{"cmd/xp": "cmd/xpcli"},
			change: func(commit int) map[string]string {
				return map[string]string{"cmd/xp/f0.go": functionsOf("cmd/xp", 242)["cmd/xp/f0.go"] + fmt.Sprintf("\nvar turn = %d\n", commit)}
			}, want: []string{"God Package cmd/xp"}},
		"a package that depends on many": {files: map[string]string{"internal/server/server.go": server("server")}, moves: map[string]string{"internal/server": "internal/service"},
			change: func(commit int) map[string]string {
				return map[string]string{"internal/server/server.go": strings.Replace(server("server"), "turn = 0", fmt.Sprintf("turn = %d", commit), 1)}
			}, want: []string{"High Efferent Coupling internal/server"}},
		"a large package that depends on many": {files: together(functionsOf("lib", 242), map[string]string{"lib/lib.go": server("lib")}), moves: map[string]string{"lib": "library"},
			change: func(commit int) map[string]string {
				return map[string]string{"lib/lib.go": strings.Replace(server("lib"), "turn = 0", fmt.Sprintf("turn = %d", commit), 1)}
			}, want: []string{"God Package lib", "High Efferent Coupling lib"}},
		"three packages, of which one writes a variable of another": {
			files: together(functionsOf("tsdb", 242), map[string]string{"internal/store/store.go": store, "cmd/app/main.go": app}),
			moves: map[string]string{"tsdb": "db", "internal/store": "internal/storage", "cmd/app": "cmd/server"},
			change: func(commit int) map[string]string {
				return map[string]string{
					"tsdb/f0.go":              functionsOf("tsdb", 242)["tsdb/f0.go"] + fmt.Sprintf("\nvar turn = %d\n", commit),
					"internal/store/store.go": strings.Replace(store, "Limit int", "Limit "+[]string{"int", "int64"}[commit%2], 1),
				}
			}, want: []string{"Cascading Change Risk cmd/app", "God Package tsdb"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := repositoryThatChanged(t, together(parts, test.files), test.change)
			three := uint(3)
			options := analysis.Options{Path: root, MaxDependencies: &three}
			wantHigh := func(when string, moved map[string]string) {
				t.Helper()
				got := run(t, options)
				var high []string
				for _, each := range got.Report.Issues {
					source := strings.TrimPrefix(each.Source, "example.com/shop/")
					for was, is := range moved {
						if source == is {
							source = was
						}
					}
					if each.Severity == balance.High {
						high = append(high, string(each.Kind)+" "+source)
					}
				}
				if slices.Sort(high); got.Report.Grade != balance.GradeC || !slices.Equal(high, test.want) {
					t.Errorf("%s the grade is %s, with %q that are High, want C and %q", when, got.Report.Grade, high, test.want)
				}
			}

			wantHigh("before the move", nil)
			for was, is := range test.moves {
				renames(t, root, was, is)
			}
			wantHigh("with the move in no commit", test.moves)
			git(t, root, "add", "--all")
			git(t, root, "commit", "--quiet", "--message", "moves")
			wantHigh("with the move in a commit", test.moves)
		})
	}
}

// What a file did elsewhere says how much a package changes, and never that two files change together: at those commits the code showed how the
// two were tied, and followed, 7 of 10 such pairs were false (spike 165).
func TestThePairsOfFilesThatChangeTogetherAreNotFollowed(t *testing.T) {
	t.Parallel()
	const one, two = "package one\n\n// One is %d.\nfunc One() {}\n", "package two\n\n// Two is %d.\nfunc Two() {}\n"
	root := repositoryThatChanged(t, map[string]string{"one/one.go": one, "two/two.go": two}, func(commit int) map[string]string {
		return map[string]string{"one/one.go": fmt.Sprintf(one, commit), "two/two.go": fmt.Sprintf(two, commit)}
	})
	options := analysis.Options{Path: root}
	if before := run(t, options); len(before.CoChanges) != 1 || len(before.Report.Issues) != 1 {
		t.Fatalf("before the move the pairs are %+v and the issues %+v, want one of each", before.CoChanges, before.Report.Issues)
	}

	renames(t, root, "one", "first")

	got := run(t, options)
	if traits, _ := got.Project.Traits(packageOf("first")); len(got.CoChanges) != 0 || traits.Volatility.Commits != 30 {
		t.Errorf("the pairs are %+v and the package has %d commits, want no pair and 30", got.CoChanges, traits.Volatility.Commits)
	}
}
