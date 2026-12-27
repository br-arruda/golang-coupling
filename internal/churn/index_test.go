package churn_test

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// readings are all that is read of a repository through its index.
type readings struct {
	Absent      churn.Absent
	Uncommitted []string
	Differences []churn.Difference
	Ignored     []string
	Changed     [][]string
}

func readingsOf(t *testing.T, directory string) readings {
	t.Helper()
	place := located(t, directory)
	root, absent, notListed := place.NotCheckedOut()
	uncommitted, noStatus := churn.Uncommitted(root, ".")
	differences, noDifference := revisionIn(t, place, "HEAD~1").Differences()
	ignored, notAsked := churn.Ignored(root, []string{"b/gen.go", "a/gen.go", "a/kept/gen.go", "a/new.go"})
	branch, noBranch := place.BranchOf(6, present)
	changed, noChange := branch.Changed(".")
	if err := errors.Join(notListed, noStatus, noDifference, notAsked, noBranch, noChange); err != nil {
		t.Fatal(err)
	}
	return readings{absent, uncommitted, differences, ignored, changed}
}

// manyFiles is a repository with files at several depths, of which some directories have the same content.
func manyFiles(t *testing.T, options ...string) repository {
	t.Helper()
	r := repository{t: t, dir: copyOf(t, "many files "+strings.Join(options, " "), func(directory string) { newManyFiles(t, directory, options...) })}
	r.checkOut()
	return r
}

func newManyFiles(t *testing.T, directory string, options ...string) {
	t.Helper()
	r := newRepositoryIn(t, directory, options...)
	files := map[string]string{"go.mod": "module example.com/a\n", ".gitignore": "gen.go\n", "a/" + strings.Repeat("long", 40) + "/a.go": "package a\n"}
	for _, directory := range []string{"a", "a-b", "a.b", "b", "b/deep", "b/deep/er", "c", "c/deep", "c/deep/er", "sub", "z"} {
		for _, file := range []string{"a.go", "é.go", "link", "sdir", "z.go"} {
			files[directory+"/"+file] = "package " + file + "\n"
		}
	}
	r.put(files)
	r.commit(daysAgo(9))
	r.change("a/a.go", "b/deep/a.go", "a/kept/gen.go")
	r.git("add", "--force", "a", "b")
	r.git("update-index", "--chmod=+x", "b/deep/z.go")
	r.git("commit", "--quiet", "--message", "a program and a file that is ignored")
}

// sparseIndex leaves in the checkout only these directories, and in the index one entry for each of the others.
func sparseIndex(r repository, directories ...string) repository {
	r.git("sparse-checkout", "init", "--cone", "--sparse-index")
	r.git(append([]string{"sparse-checkout", "set"}, directories...)...)
	return r
}

// entriesOf is the number of entries that an index starts with. A sparse one has fewer than there are files, and this tells it from
// one with every file: a text that is looked for in an index is also found in the date or the inode of a file, once in many runs.
func entriesOf(index string) int { return int(binary.BigEndian.Uint32([]byte(index[8:12]))) }

// filesOf counts the zero bytes, and not the lines: git may add an advice about a sparse index, which has none.
func filesOf(r repository) int { return strings.Count(r.git("ls-files", "-z"), "\x00") }

func TestAnIndexOfAnyFormIsReadAsOneWithEveryFileInOnePart(t *testing.T) {
	whole := func(r repository) { r.git("sparse-checkout", "init", "--cone", "--no-sparse-index") }
	inOnePart := func(r repository) { r.git("update-index", "--no-split-index") }
	changes := func(r repository) {
		r.git("rm", "--quiet", "a/link")
		r.change("a/a.go", "a/new.go", "a/gen.go")
		r.git("add", "a")
		r.git("add", "--force", "a/gen.go")
		r.git("rm", "--quiet", "--cached", "a/kept/gen.go")
		r.put(map[string]string{"a/z.go": "package changed\n"})
		r.git("add", "a/z.go")
		r.put(map[string]string{"a/z.go": "package z.go\n"}) // which is staged with another text
	}
	inTwoParts := func(r repository) {
		r.git("config", "splitIndex.maxPercentChange", "100")
		r.git("update-index", "--split-index")
		changes(r)
		r.git("rm", "--quiet", "-r", "b/deep", "z/z.go")
		r.change("b/deep.go", "go.mod")
		r.git("add", "b", "go.mod")
	}
	isUsual := func(r repository) bool { // that it is in two parts does not show in its entries, which may be all in the first one
		index := filesIn(t, filepath.Join(r.dir, ".git"))["index"]
		return entriesOf(index) == filesOf(r) && r.git("rev-parse", "--shared-index-path") == ""
	}
	wants := map[string]readings{} // of the usual form, which is read once for the cases that have the same files, staged and not
	for name, test := range map[string]struct {
		options []string
		prepare func(r repository)
		plain   func(r repository)
		has     string // what the checkout and the index have, whatever the form
	}{
		"sparse":                {nil, func(r repository) { sparseIndex(r, "a", "c/deep") }, whole, "two directories"},
		"sparse, with changes":  {nil, func(r repository) { sparseIndex(r, "a", "c/deep"); changes(r) }, whole, "two directories and changes"},
		"sparse, of the form 4": {nil, func(r repository) { sparseIndex(r, "a"); r.git("update-index", "--index-version", "4"); changes(r) }, whole, "a directory and changes"},
		"sparse, with SHA-256":  {[]string{"--object-format=sha256"}, func(r repository) { sparseIndex(r, "a"); changes(r) }, whole, "a directory and changes"},
		"sparse, with a file that is there against the rules": {nil, func(r repository) { sparseIndex(r, "a"); r.change("c/new.go") }, whole, "a directory and a file"},
		"in two parts":                   {nil, inTwoParts, inOnePart, "everything and changes"},
		"in two parts, with SHA-256":     {[]string{"--object-format=sha256"}, inTwoParts, inOnePart, "everything and changes"},
		"in two parts, of the form 4":    {nil, func(r repository) { r.git("update-index", "--index-version", "4"); inTwoParts(r) }, inOnePart, "everything and changes"},
		"in two parts, as it was shared": {nil, func(r repository) { r.git("update-index", "--split-index") }, inOnePart, "everything"},
	} {
		t.Run(name, func(t *testing.T) {
			r := manyFiles(t, test.options...)
			test.prepare(r)
			if isUsual(r) {
				t.Fatal("the index has the usual form")
			}

			got := readingsOf(t, r.dir)

			want, isRead := wants[test.has]
			if !isRead {
				test.plain(r)
				if !isUsual(r) {
					t.Fatal("git left the index in its form")
				}
				want = readingsOf(t, r.dir)
				wants[test.has] = want
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("what is read is\n%+v\nwant, as of the same index in the usual form,\n%+v", got, want)
			}
		})
	}
}

// Git takes a file with the size and the date that the index has as the same, but for one that changed when the index was
// written or later, which it compares.
func TestAFileThatChangedInTheMomentOfASparseIndexIsAChange(t *testing.T) {
	r := sparseIndex(manyFiles(t), "a")
	file, index := filepath.Join(r.dir, "a", "a.go"), filepath.Join(r.dir, ".git", "index")
	moment := time.Now().Add(-time.Hour).Truncate(time.Second)
	set := func(path string) {
		if err := os.Chtimes(path, moment, moment); err != nil {
			t.Fatal(err)
		}
	}
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	r.git("config", "core.trustctime", "false")
	set(file)
	r.git("update-index", "--refresh")
	r.put(map[string]string{"a/a.go": strings.ToUpper(string(text))})
	set(file)
	set(index)

	if got, err := churn.Uncommitted(r.dir, "."); err != nil || !reflect.DeepEqual(got, []string{"a/a.go"}) {
		t.Errorf("the files that are not as committed are %q (error %v), want a/a.go", got, err)
	}
}

func TestASparseIndexWhoseListsAPartialCloneLacksIsToldWithTheRemedy(t *testing.T) {
	r := sparseIndex(manyFiles(t), "a")
	r.git("config", "remote.origin.promisor", "true")
	command := exec.Command("git", "pack-objects", "--quiet", filepath.Join(r.dir, ".git", "kept"))
	command.Dir, command.Stdin = r.dir, strings.NewReader(r.git("rev-parse", "HEAD", "HEAD^{tree}")+"\n")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	packs, _ := filepath.Glob(filepath.Join(r.dir, ".git", "kept-*"))
	objects := filepath.Join(r.dir, ".git", "objects")
	if err := errors.Join(os.RemoveAll(objects), os.MkdirAll(filepath.Join(objects, "pack"), 0o750)); err != nil {
		t.Fatal(err)
	}
	for _, pack := range packs {
		if err := os.Rename(pack, filepath.Join(objects, "pack", strings.Replace(filepath.Base(pack), "kept", "pack", 1))); err != nil {
			t.Fatal(err)
		}
	}

	_, _, err := churn.NotCheckedOut(r.dir)

	wantPartial(t, err, "lists of the files in directories (at least 4)")
}

func TestAnIndexOfAnUnknownFormIsToldAsSuchWithWhatToDo(t *testing.T) {
	r := sparseIndex(manyFiles(t), "a")
	file := filepath.Join(r.dir, ".git", "index")
	index, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	const want = "the index of the repository has a form that is not known here, so it is damaged or of a newer git; " +
		"see what `git status` says of it and, where it reads it, install a newer golang-coupling"
	for name, content := range map[string]string{
		"a later form":           "DIRC\x00\x00\x00\x05" + string(index[8:]),
		"a part of a later git":  strings.Replace(string(index), "sdir\x00", "next\x00\x00\x00\x00sdir\x00", 1),
		"half of it":             string(index[:len(index)/2]) + "sdir\x00",
		"more files than it has": "DIRC\x00\x00\x00\x03\xff\xff\xff\xff" + string(index[12:]),
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := churn.NotCheckedOut(r.dir); err == nil || err.Error() != want {
			t.Errorf("of %s the error is %v, want %q", name, err, want)
		}
	}
}

// Git reads an index whatever its sum is, and the shared part of one only when its sum is its name.
func TestAnIndexWithASharedPartThatIsNotItsOwnIsAnErrorAsItIsForGit(t *testing.T) {
	last := func(text string) string { return text[len(text)-20:] }
	for name, damage := range map[string]func(index, shared string) (newIndex, newName, newShared string){
		"another sum": func(index, shared string) (string, string, string) {
			return index, hex.EncodeToString([]byte(last(shared))), shared[:len(shared)-4] + "XXXX"
		},
		"no sum and no name, as index.skipHash leaves it": func(index, shared string) (string, string, string) {
			none := strings.Repeat("\x00", 20)
			return strings.Replace(index, last(shared), none, 1), hex.EncodeToString([]byte(none)), shared[:len(shared)-20] + none
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := manyFiles(t)
			r.git("update-index", "--split-index")
			r.change("a/a.go")
			r.git("-c", "splitIndex.maxPercentChange=100", "add", "a/a.go")
			found, _ := filepath.Glob(filepath.Join(r.dir, ".git", "sharedindex.*"))
			if len(found) != 1 {
				t.Fatalf("there are %d shared parts, want one", len(found))
			}
			files := filesIn(t, filepath.Join(r.dir, ".git"))
			index, named, shared := damage(files["index"], files[filepath.Base(found[0])])
			if err := os.Remove(found[0]); err != nil {
				t.Fatal(err)
			}
			r.put(map[string]string{".git/index": index, ".git/sharedindex." + named: shared})

			_, _, err := churn.NotCheckedOut(r.dir)

			if _, isUnread := errors.AsType[churn.UnreadIndex](err); !isUnread {
				t.Errorf("the error is %v, want that of an index that cannot be read", err)
			}
		})
	}
}

// Git lists files that are not so in the index that it writes with both settings, and what its remedy says is all that mends it.
func TestAnIndexInTwoPartsWithNoNameForTheSharedOneIsMendedByWhatTheErrorSays(t *testing.T) {
	r := manyFiles(t)
	r.git("sparse-checkout", "set", "a")
	want := r.git("ls-files", "-t")
	r.git("config", "index.skipHash", "true")
	r.git("update-index", "--split-index")
	r.put(map[string]string{"a/new.go": "package a\n"})
	r.git("add", "a/new.go")
	if found, _ := filepath.Glob(filepath.Join(r.dir, ".git", "sharedindex."+strings.Repeat("0", 40))); len(found) == 0 {
		t.Skip("this git does not know index.skipHash, which is of git 2.40")
	}

	_, _, err := churn.NotCheckedOut(r.dir)

	const told = "the index of the repository is in two parts, where index.skipHash leaves out the name of the shared one, so git " +
		"itself lists files that are not so; turn it off with `git config index.skipHash false`, remove the file that " +
		"`git rev-parse --git-path index` names, and write it again with `git reset`, which changes no file of yours and leaves nothing staged"
	if err == nil || err.Error() != told {
		t.Fatalf("the error is %v, want %q", err, told)
	}
	r.git("config", "index.skipHash", "false")
	if err := os.Remove(filepath.Join(r.dir, r.git("rev-parse", "--git-path", "index"))); err != nil {
		t.Fatal(err)
	}
	r.git("reset", "--quiet")
	if _, _, err := churn.NotCheckedOut(r.dir); err != nil {
		t.Errorf("after what the error says, the error is %v", err)
	}
	if got := r.git("ls-files", "-t"); got != want {
		t.Errorf("after what the error says, git lists\n%s\nwant\n%s", got, want)
	}
}

func TestTheCopyOfAnIndexHasTheSumOfItsContent(t *testing.T) {
	for format, sum := range map[string]func(content string) string{
		"sha1":   func(content string) string { all := sha1.Sum([]byte(content)); return string(all[:]) },
		"sha256": func(content string) string { all := sha256.Sum256([]byte(content)); return string(all[:]) },
	} {
		t.Run(format, func(t *testing.T) {
			r := sparseIndex(manyFiles(t, "--object-format="+format), "a")
			files := filesOf(r)
			kept := filepath.Join(t.TempDir(), "kept")
			t.Setenv(toldGit, kept)
			replaceGit(t, keepsTheIndex)

			if _, _, err := churn.NotCheckedOut(r.dir); err != nil {
				t.Fatal(err)
			}

			read, err := os.ReadFile(kept)
			if err != nil {
				t.Fatal(err)
			}
			index := string(read)
			if entriesOf(index) != files {
				t.Fatal("git was not given the copy")
			}
			at := len(index) - len(sum(""))
			if got, want := index[at:], sum(index[:at]); got != want {
				t.Errorf("the sum of the copy is %x, want %x", got, want)
			}
		})
	}
}

// Git passes over what only has the name of the directory of a repository, and reads the index of the one above.
func TestTheIndexIsTheOneOfTheRepositoryThatGitFindsThere(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"nothing":                      {},
		"a mark of no branch":          {"HEAD": "somewhere\n", "objects/pack/none": "", "refs/none": ""},
		"no objects":                   {"HEAD": "ref: refs/heads/main\n", "refs/none": ""},
		"a file where the branches go": {"HEAD": "ref: refs/heads/main\n", "objects/pack/none": "", "refs": ""},
		// Git asks only whether it may enter there, as into a directory.
		"a file that may be run where the branches go": {"HEAD": "ref: refs/heads/main\n", "objects/pack/none": "", "refs": "#!/bin/sh\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := repository{t: t, dir: copyOf(t, "a directory with two files", func(directory string) {
				newRepositoryIn(t, directory).commitChange(daysAgo(9), "a/a.go", "a/b.go")
			})}
			if err := os.WriteFile(filepath.Join(r.dir, "a", "b.go"), []byte("package a\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			inside := filepath.Join(r.dir, "a", ".git")
			err := os.MkdirAll(inside, 0o700)
			for file, content := range files {
				file = filepath.Join(inside, filepath.FromSlash(file))
				err = errors.Join(err, os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(content), 0o600))
				if strings.HasPrefix(content, "#!") {
					err = errors.Join(err, os.Chmod(file, 0o700))
				}
			}
			if err != nil {
				t.Fatal(err)
			}

			got, err := churn.Uncommitted(r.dir, "a")

			want := []string{"a/b.go"}
			if repository := (repository{t: t, dir: filepath.Join(r.dir, "a")}); repository.git("rev-parse", "--show-prefix") == "" {
				want = []string{"a.go", "b.go"} // of the one that git takes a for, with no commit; on Windows each file may be run
			}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("not committed are %q (error %v), want %q", got, err, want)
			}
		})
	}
}
