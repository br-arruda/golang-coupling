package gittest

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// says is what git writes in this directory.
func says(t *testing.T, directory string, arguments ...string) string {
	t.Helper()
	said, err := gitAt(directory, arguments...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", arguments, err, said)
	}
	return strings.TrimSpace(string(said))
}

func TestEachRepositoryThatIsStartedIsANewOneOfItsKind(t *testing.T) {
	for _, format := range []string{"sha1", "sha256", "sha1"} {
		directory := t.TempDir()

		Init(t, directory, "--object-format="+format)

		if said := says(t, directory, "status", "--short", "--branch"); said != "## No commits yet on main" {
			t.Errorf("git says of the repository %q, want one with no commit on main", said)
		}
		if said := says(t, directory, "rev-parse", "--show-object-format"); said != format {
			t.Errorf("the names of the objects are of %s, want %s", said, format)
		}
		Import(t, directory, Commit{At: time.Now(), Files: map[string]string{"a.go": ""}}) // which the next one does not have
	}
}

// Git for Windows has core.autocrlf in the settings of the machine, and a checkout then has "\r\n" where the commit has "\n".
func TestTheFilesOfACheckoutAreAsTheyWereCommittedWhateverTheMachineConverts(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "machine.gitconfig")
	if err := os.WriteFile(settings, []byte("[core]\n\tautocrlf = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", settings)
	directory := t.TempDir()
	Init(t, directory)
	Import(t, directory, Commit{At: time.Now(), Files: map[string]string{"go.mod": "module example.com/shop\n"}})

	says(t, directory, "reset", "--quiet", "--hard")

	if got, err := os.ReadFile(filepath.Join(directory, "go.mod")); err != nil || string(got) != "module example.com/shop\n" {
		t.Errorf("the file has %q (error %v), want what was committed", got, err)
	}
}

func TestTheCommitsThatAreWrittenAtOnceAreThoseThatGitWouldMakeOneByOne(t *testing.T) {
	directory, elsewhere := t.TempDir(), strings.Repeat("1", 40)
	Init(t, directory)
	first := Import(t, directory,
		Commit{At: time.Date(2026, time.August, 1, 23, 30, 0, 0, time.UTC), Files: map[string]string{"a.go": "one\n", "in/with space é.go": "", "in/deep/b.go": "no end of line"}},
		Commit{
			At: time.Date(2026, time.August, 2, 1, 2, 3, 0, time.FixedZone("west", -3*60*60)), Files: map[string]string{"a.go": "one\ntwo\n"},
			Links: map[string]string{"in/link": "../a.go"}, Submodules: map[string]string{"lib": elsewhere}, Removed: []string{"in/deep"},
		},
	)

	second := Import(t, directory, Commit{At: time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC), Removed: []string{"lib", "in/link"}})

	want := strings.Join([]string{
		second[0] + " " + first[1] + " 2026-07-01T00:00:00Z", first[1] + " " + first[0] + " 2026-08-02T01:02:03-03:00", first[0] + "  2026-08-01T23:30:00Z",
	}, "\n")
	if got := strings.ReplaceAll(says(t, directory, "log", "--format=%H %P %cI", "main"), "+00:00", "Z"); got != want {
		t.Errorf("the commits are\n%s\nwant\n%s", got, want)
	}
	for name, want := range map[string][]string{
		first[0]:  {"100644 blob a.go", "100644 blob in/deep/b.go", "100644 blob in/with space é.go"},
		first[1]:  {"100644 blob a.go", "100644 blob in/with space é.go", "120000 blob in/link", "160000 commit lib"},
		second[0]: {"100644 blob a.go", "100644 blob in/with space é.go"},
	} {
		var got []string
		for line := range strings.SplitSeq(strings.Trim(says(t, directory, "ls-tree", "-r", "-z", name), "\x00"), "\x00") {
			entry, file, _ := strings.Cut(line, "\t")
			got = append(got, entry[:strings.LastIndex(entry, " ")]+" "+file)
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("the commit %s has %q, want %q", name, got, want)
		}
	}
	for object, want := range map[string]string{first[1] + ":a.go": "one\ntwo", first[1] + ":in/link": "../a.go", first[0] + ":in/deep/b.go": "no end of line"} {
		if got := says(t, directory, "show", object); got != want {
			t.Errorf("%s has %q, want %q", object, got, want)
		}
	}
	if left, err := os.ReadDir(directory); err != nil || len(left) != 1 {
		t.Errorf("the directory has %v (error %v), want only the one of git", left, err)
	}
}

// The git of Windows is installed with this setting.
func TestTheFilesThatAreCheckedOutHaveTheLinesOfTheCommitWhateverGitDoesToThem(t *testing.T) {
	directory := t.TempDir()
	Init(t, directory)
	Import(t, directory, Commit{At: time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC), Files: map[string]string{"go.mod": "module example.com/shop\n"}})
	says(t, directory, "config", "core.autocrlf", "true")

	CheckOut(t, directory)

	if got, err := os.ReadFile(filepath.Join(directory, "go.mod")); err != nil || string(got) != "module example.com/shop\n" {
		t.Errorf("the file has %q (error %v), want the text of the commit", got, err)
	}
	if changed := says(t, directory, "status", "--porcelain"); changed != "" {
		t.Errorf("git tells %q of a checkout with no change, want nothing", changed)
	}
}

func TestWhatATreeWritesIsAsItWasRead(t *testing.T) {
	from, moment := t.TempDir(), time.Now().Add(-time.Hour).Truncate(time.Second)
	program := filepath.Join(from, "in", "deep", "program")
	if err := os.MkdirAll(filepath.Join(from, "empty"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(program), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, []byte("text"), 0o500); err != nil { // #nosec G306 -- that a program stays one is what is tested
		t.Fatal(err)
	}
	if err := os.Chtimes(program, moment, moment); err != nil {
		t.Fatal(err)
	}
	tree, to := TreeOf(t, from), filepath.Join(t.TempDir(), "new")
	want, err := os.Stat(program)
	if err != nil {
		t.Fatal(err)
	}

	tree.Write(t, to)

	if again := TreeOf(t, to); !slices.Equal(slices.Sorted(maps.Keys(again)), slices.Sorted(maps.Keys(tree))) {
		t.Errorf("the copy has %v, want what %s has", again, from)
	}
	got, err := os.Stat(filepath.Join(to, "in", "deep", "program"))
	if err != nil || got.Mode() != want.Mode() || !got.ModTime().Equal(moment) {
		t.Errorf("the file is %+v (error %v), want it with the permissions and the date of %+v", got, err, want)
	}
	if text, err := os.ReadFile(filepath.Join(to, "in", "deep", "program")); err != nil || string(text) != "text" {
		t.Errorf("the file has %q (error %v), want its text", text, err)
	}
}
