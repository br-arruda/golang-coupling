package churn_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// put writes these files, whose names use "/", with exactly this content.
func (r repository) put(files map[string]string) {
	r.t.Helper()
	for name, content := range files {
		file := filepath.Join(r.dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
}

// filesIn are the files below a directory, by their paths from it with "/", each with its content.
func filesIn(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		relative, _ := filepath.Rel(root, path)
		files[filepath.ToSlash(relative)] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestTheCopyOfARevisionHasWhatAnAnalysisOfADirectoryReads(t *testing.T) {
	r := newRepository(t)
	inShop := map[string]string{
		"shop/go.mod": "module example.com/shop\n", "shop/shop.go": "package shop\n", "shop/shop_test.go": "package shop\n",
		"shop/deep/er/with space é.go": "package er\n\x00\r\n// blob 3\n", "shop/deep/go.mod": "module example.com/deep\n",
		"shop/deep/empty.go": "", "shop/deep/unended.go": "package deep",
	}
	r.put(inShop)
	r.put(map[string]string{
		"go.work": "go 1.27\n", "go.mod": "module example.com/all\n", "all.go": "package all\n", "shop/README.md": "Shop.\n", "shop/go.sum": "x\n",
		"other/go.mod": "module example.com/other\n", "other/other.go": "package other\n", "shopping/list.go": "package shopping\n",
	})
	r.commit(daysAgo(9))
	r.git("tag", "v1")
	r.put(map[string]string{"shop/shop.go": "package changed\n", "shop/new.go": "package shop\n"})
	r.git("rm", "--quiet", "-r", "shop/deep")
	r.commit(daysAgo(8))
	above := map[string]string{"go.work": "go 1.27\n", "go.mod": "module example.com/all\n"}
	for directory, want := range map[string]map[string]string{
		"shop":         inShop,
		"shop/deep/er": {"shop/go.mod": inShop["shop/go.mod"], "shop/deep/go.mod": inShop["shop/deep/go.mod"], "shop/deep/er/with space é.go": inShop["shop/deep/er/with space é.go"]},
		".": {
			"all.go": "package all\n", "other/go.mod": "module example.com/other\n", "other/other.go": "package other\n",
			"shopping/list.go": "package shopping\n",
		},
	} {
		want = maps.Clone(want)
		maps.Copy(want, above)
		if directory == "." {
			maps.Copy(want, inShop)
		}
		to := t.TempDir()

		passedOver, err := revisionOf(t, r.dir, "v1").Copy(directory, to)

		if err != nil || !reflect.DeepEqual(passedOver, churn.PassedOver{}) {
			t.Fatalf("the copy of %s passed over %+v (error %v), want nothing", directory, passedOver, err)
		}

		if got := filesIn(t, to); !maps.Equal(got, want) {
			t.Errorf("the copy of %s has %q, want %q", directory, got, want)
		}
	}
}

func TestTheCopyOfARevisionHasWhatWasCommittedAndNotWhatACheckoutMakesOfIt(t *testing.T) {
	r := newRepository(t)
	r.put(map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a // $Id$\n"})
	r.commit(daysAgo(9))
	r.put(map[string]string{".gitattributes": "*.go text eol=crlf ident filter=broken\n"})
	r.commit(daysAgo(8))
	to := t.TempDir()

	if _, err := revisionOf(t, r.dir, "HEAD").Copy(".", to); err != nil {
		t.Fatal(err)
	}

	if got := filesIn(t, to)["a.go"]; got != "package a // $Id$\n" {
		t.Errorf("the copy has %q, want what was committed", got)
	}
}

func TestALinkOutOfTheRevisionAndASubmoduleArePassedOverInTheCopyAndAnyOtherLinkIsItsFile(t *testing.T) {
	inner := newRepository(t)
	inner.commitChange(daysAgo(9), "inner.go")
	r := newRepository(t)
	r.put(map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n"})
	r.put(map[string]string{"outside": "../../a.go", "to-a": "a.go", "to-text": "../notes/text", "notes/text": "package text\n"})
	link, commit := r.git("hash-object", "-w", "outside"), inner.git("rev-parse", "HEAD")
	toA, toText := r.git("hash-object", "-w", "to-a"), r.git("hash-object", "-w", "to-text")
	r.git("add", "--all")
	for entry, mode := range map[string]string{
		"link.go": "120000," + link, "in/link.go": "120000," + link, "in/other": "120000," + link, "in/sub": "160000," + commit, "sub.go": "160000," + commit,
		"b.go": "120000," + toA, "in/a.go": "120000," + toA, "in/text.go": "120000," + toText,
	} {
		r.git("update-index", "--add", "--cacheinfo", mode+","+entry)
	}
	r.git("commit", "--quiet", "--message", "links and submodules")
	for directory, test := range map[string]struct {
		copied     map[string]string
		passedOver churn.PassedOver
	}{
		".": {
			map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n", "b.go": "package a\n", "in/text.go": "package text\n"},
			churn.PassedOver{Links: []churn.SymbolicLink{{"in/a.go", "a.go"}, {"in/link.go", "../../a.go"}, {"link.go", "../../a.go"}}, Submodules: []string{"in/sub", "sub.go"}},
		},
		"in": {
			map[string]string{"go.mod": "module example.com/a\n", "in/text.go": "package text\n"},
			churn.PassedOver{Links: []churn.SymbolicLink{{"in/a.go", "a.go"}, {"in/link.go", "../../a.go"}}, Submodules: []string{"in/sub"}},
		},
	} {
		to := t.TempDir()

		passedOver, err := revisionOf(t, r.dir, "HEAD").Copy(directory, to)

		if err != nil || !reflect.DeepEqual(passedOver, test.passedOver) {
			t.Errorf("the copy of %s passed over %+v (error %v), want %+v", directory, passedOver, err, test.passedOver)
		}
		if got := filesIn(t, to); !maps.Equal(got, test.copied) {
			t.Errorf("the copy of %s has %q, want %q", directory, got, test.copied)
		}
	}
}

func TestADirectoryThatARevisionDoesNotHaveIsSaidSo(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a/a.go", "docs/guide.md", "file")
	revision := revisionOf(t, r.dir, "HEAD")
	for _, directory := range []string{"b", "a/b", "doc", "../a", "file"} {
		if _, err := revision.Copy(directory, t.TempDir()); !errors.Is(err, churn.ErrNoDirectory) {
			t.Errorf("the error of the directory %s is %v, want %v", directory, err, churn.ErrNoDirectory)
		}
	}
	if _, err := revision.Copy("docs", t.TempDir()); err != nil {
		t.Errorf("a directory with no file to read gives the error %v, want none", err)
	}
}

func TestAnObjectThatIsNotInTheRepositoryIsAnError(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "turned\u202e.go")
	revision, object := revisionOf(t, r.dir, "HEAD"), r.git("rev-parse", "HEAD:turned\u202e.go")
	file := filepath.Join(r.dir, ".git", "objects", object[:2], object[2:])
	if err := errors.Join(os.Chmod(file, 0o600), os.Remove(file)); err != nil {
		t.Fatal(err)
	}

	_, err := revision.Copy(".", t.TempDir())

	if !errors.Is(err, churn.ErrGitFailed) || !strings.Contains(err.Error(), `the content of "turned\u202e.go" is not in the repository`) {
		t.Errorf("the error is %v, want one of git that names the file", err)
	}
}
