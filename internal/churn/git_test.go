package churn_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// startsAProgram are the ways that the standard library has of starting one.
var startsAProgram = map[string][]string{
	"os/exec": {"Command", "CommandContext", "Cmd"},
	"os":      {"StartProcess"},
	"syscall": {"Exec", "ForkExec", "StartProcess", "CreateProcess"},
}

// The one place gives each command of git what keeps it from writing in the repository, so a command that is started
// elsewhere would not have it. The second program is what opens the browser, for the web panel, and the last two are of tests alone:
// one starts git, and the other only asks the go command what it lists.
func TestOnlyOnePlaceStartsGitAndOnlyOneTheBrowser(t *testing.T) {
	var found []string
	for _, directory := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(filepath.FromSlash(directory), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			for _, function := range file.Decls {
				for range startsIn(file, function) {
					name := "a declaration"
					if declared, ok := function.(*ast.FuncDecl); ok {
						name = declared.Name.Name
					}
					found = append(found, filepath.ToSlash(path)+" in "+name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	want := []string{
		"../../cmd/golang-coupling/web.go in open", "../../internal/churn/git.go in gitCommand", "../../internal/gittest/gittest.go in gitAt",
		"../../internal/projecttest/projecttest.go in ListedByGo",
	}
	if !slices.Equal(slices.Compact(found), want) {
		t.Errorf("a program is started at %q, want only at %q", found, want)
	}
}

// startsIn are the uses, in a declaration of the file, of what starts a program. The type of a command is no start when it
// is only what a function gives or a struct has.
func startsIn(file *ast.File, declaration ast.Decl) []string {
	var starts []string
	ast.Inspect(declaration, func(node ast.Node) bool {
		switch node.(type) {
		case *ast.FuncType, *ast.StructType:
			return false
		}
		selected, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if from, ok := selected.X.(*ast.Ident); ok {
			for path, names := range startsAProgram {
				if isImportedAs(file, path, from.Name) && slices.Contains(names, selected.Sel.Name) {
					starts = append(starts, path+"."+selected.Sel.Name)
				}
			}
		}
		return true
	})
	return starts
}

func isImportedAs(file *ast.File, path, name string) bool {
	return slices.ContainsFunc(file.Imports, func(each *ast.ImportSpec) bool {
		if each.Path.Value != `"`+path+`"` {
			return false
		}
		if each.Name != nil {
			return each.Name.Name == name
		}
		return path[strings.LastIndex(path, "/")+1:] == name
	})
}

// partialClone is a clone without the objects that the filter leaves out, of a repository with three commits to the same files, with
// the first commit and where that repository is.
func partialClone(t *testing.T, filter string) (clone repository, first, origin string) {
	t.Helper()
	directory := copyOf(t, "partial clone with "+filter, func(directory string) {
		r := newRepositoryIn(t, filepath.Join(directory, "whole"))
		r.git("config", "uploadpack.allowFilter", "true")
		var commits []made
		for i := range 3 {
			commits = append(commits, on(daysAgo(3-i), "a/a.go", "b.go", "go.mod"))
		}
		names := r.imports(commits...)
		r.cloneBeside("--filter=" + filter)
		r.put(map[string]string{"first": names[0]})
	})
	origin = filepath.Join(directory, "whole")
	return repository{t: t, dir: filepath.Join(directory, "clone")}, filesIn(t, origin)["first"], origin
}

// A git before 2.45 does not know the variable that forbids the fetch.
func TestAGitThatDoesNotKnowHowToForgoTheFetchMakesNoneEither(t *testing.T) {
	for _, filter := range []string{"blob:none", "tree:0"} {
		t.Run(filter, func(t *testing.T) {
			clone, first, _ := partialClone(t, filter)
			before := filesIn(t, clone.dir)
			replaceGit(t, forgetsTheVariable)

			_, notCopied := revisionOf(t, clone.dir, first).Copy(".", t.TempDir())
			history, notRead := located(t, clone.dir).Read(6, present, everything)
			if notRead == nil {
				_, notRead = history.ChangesIn([]string{"a"}, noneIsKnown, func(churn.Version, string) {})
			}

			for _, err := range []error{notCopied, notRead} {
				if _, isPartial := errors.AsType[churn.Partial](err); !isPartial {
					t.Errorf("the error is %v, want that of a partial clone", err)
				}
			}
			if after := filesIn(t, clone.dir); !maps.Equal(after, before) {
				t.Errorf("the clone has %d files, and had %d", len(after), len(before))
			}
		})
	}
}

func TestEveryCommandOfGitIsToldToWriteNothing(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a/a.go")
	if err := os.WriteFile(filepath.Join(r.dir, "a", "a.go"), []byte("package a\n\n// Changed.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.git("config", "filter.f.clean", "cat")
	const noFilter = "-c filter.f.clean= -c filter.f.smudge= -c filter.f.process= -c filter.f.required=false "
	told := filepath.Join(t.TempDir(), "told")
	t.Setenv(toldGit, told)
	replaceGit(t, tellsWhatItIsTold)
	revision, err := located(t, r.dir).RevisionOf("HEAD")
	if err != nil {
		t.Fatal(err)
	}
	_, missing := located(t, r.dir).RevisionOf("missing") // it is looked for in more ways
	history, err := revision.Read(6, present, churn.History{}, everything)
	_, failed := history.ChangesIn([]string{"a"}, noneIsKnown, func(churn.Version, string) {})
	_, notCopied := revision.Copy(".", t.TempDir())
	branch, noBranch := located(t, r.dir).BranchOf(6, present)
	_, noChange := branch.Changed("a")
	_, notAsked := churn.Ignored(revision.Root, []string{"a/a.go"})
	_, noStatus := churn.Uncommitted(revision.Root, ".")
	_, noDifference := revision.Differences()
	_, noAncestry := revision.Ancestry()
	if err := errors.Join(err, failed, notCopied, noBranch, noStatus, noDifference, noAncestry, noChange, notAsked); err != nil || missing == nil {
		t.Fatalf("the errors are %v and, of a revision that is missing, %v", err, missing)
	}

	commands, err := os.ReadFile(told)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for command := range strings.Lines(string(commands)) {
		said, isTold := strings.CutPrefix(command, "GIT_NO_LAZY_FETCH=1 GIT_ALLOW_PROTOCOL=none GIT_OPTIONAL_LOCKS=0 GIT_INDEX_FILE=")
		index, said, isToldMore := strings.Cut(said, " -c core.fsmonitor= -c index.sparse=false ")
		if !isTold || !isToldMore {
			t.Fatalf("a command of git was told only %q", command)
		}
		// Those that look at the files are told also to start no filter.
		said, hasNone := strings.CutPrefix(said, noFilter)
		name := strings.Fields(said)[0]
		if looks := slices.Contains([]string{"diff-index", "hash-object", "status"}, name); looks != hasNone {
			t.Errorf("git %s was told to start no filter: %t, want %t", name, hasNone, looks)
		}
		// Git may write as it reads the index, so only those that need one have it.
		reads := slices.Contains([]string{"check-attr", "check-ignore", "diff-index", "diff-tree", "ls-files", "status"}, name)
		if reads != (index != os.DevNull) {
			t.Errorf("git %s was given the index %q: want none (%s) for a command that does not read it, and only for one", name, index, os.DevNull)
		}
		seen[name] = true
	}
	want := []string{
		"cat-file", "check-attr", "check-ignore", "config", "diff-index", "diff-tree", "for-each-ref", "hash-object", "ls-files", "ls-tree", "merge-base", "rev-list",
		"rev-parse", "status", "version",
	}
	if got := slices.Sorted(maps.Keys(seen)); !slices.Equal(got, want) {
		t.Errorf("the commands are %q, want %q", got, want)
	}
}

// What is needed of git came to it one version after another, so with an older one some command would fail or say less.
func TestAGitThatIsTooOldIsSaidSoAndReadsNothing(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a.go")
	for answer, version := range map[string]string{
		"git version 2.30.6": "2.30.6", "git version 2.33.8.windows.1": "2.33.8", "git version 1.99.0": "1.99.0", "git version 2.4": "2.4",
		"git version 2.34.0": "", "git version 2.39.5 (Apple Git-154)": "", "git version 2.100.0-rc1": "", "git version 3.0.0": "", "git of mine": "",
	} {
		t.Run(answer, func(t *testing.T) {
			replaceGit(t, saysThatItIs+answer)
			place := located(t, r.dir)

			history, unread := place.Read(6, present, everything)
			_, noRevision := place.RevisionOf("HEAD")
			_, noBranch := place.BranchOf(6, present)

			for _, err := range []error{unread, noRevision, noBranch} {
				if version == "" && err != nil {
					t.Errorf("the error is %v, want none", err)
				}
				want := "git " + version + " is older than 2.34, the oldest that is supported"
				if _, isOld := errors.AsType[churn.OldGit](err); version != "" && (!isOld || err.Error() != want) {
					t.Errorf("the error is %v, want %s", err, want)
				}
			}
			if isRead := history.Counted > 0; isRead != (version == "") {
				t.Errorf("the history was read: %t, want %t", isRead, version == "")
			}
			if _, _, err := place.NotCheckedOut(); err != nil {
				t.Errorf("what is not checked out, which any git tells, gives the error %v", err)
			}
		})
	}
	directory := t.TempDir()
	if _, err := located(t, directory).Read(6, present, everything); !errors.Is(err, churn.ErrNoRepository) {
		t.Errorf("outside of a repository the error is %v, whatever git there is", err)
	}
}
