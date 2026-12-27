package nametest

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

var names = map[string][]string{ // by the systems that refuse them
	"": {
		"a", "a b", " a", ".a", "a.go", "a/b.go", "./a", "../a", "/a", "é", "日本", "a\u202e", "a\u200b", "a\ufffd", "a`b", "[a](b)", "#a", "%5C", "a&b", "$(a)", "~a", "_a_",
		"a'", "console", "auxiliary.go", "com", "com10",
	},
	"windows": {
		`a\b`, `\`, "a\nb", "a\x1b7", "a\tb", "a|b", "<a", "a>", `"a"`, "a?", "*a", "a:b", "a ", "a.", "...", "a /b.go", "a./b", "aux", "NUL.go", "a/con", "com1.txt", "LPT9",
	},
	"darwin windows": {"a\xff", "\xfe/a.go", "a/\xff.go"},
}

func TestEachSystemTakesTheNamesThatItCanMake(t *testing.T) {
	for refusedBy, names := range names {
		for _, system := range []string{"linux", "darwin", "windows"} {
			taken, refused := split(system, names, takes)
			wantTaken, wantRefused := names, []string(nil)
			if strings.Contains(refusedBy, system) {
				wantTaken, wantRefused = nil, names
			}
			if !slices.Equal(taken, wantTaken) || !slices.Equal(refused, wantRefused) {
				t.Errorf("%s takes %q and not %q, want %q and not %q", system, taken, refused, wantTaken, wantRefused)
			}
		}
	}
}

func TestABackslashPartsANameOnWindowsAlone(t *testing.T) {
	names := []string{"a", `a\b`, "a|b", "a\xff", `c/a\`}
	for system, want := range map[string][]string{"linux": names, "darwin": names, "windows": {"a", "a|b", "a\xff"}} {
		if whole, _ := split(system, names, isWhole); !slices.Equal(whole, want) {
			t.Errorf("%s reads as one name each of %q, want %q", system, whole, want)
		}
	}
	if got, _ := split(runtime.GOOS, names, isWhole); !slices.Equal(Whole(t, names...), got) {
		t.Errorf("a test is given other names than %q", got)
	}
}

// What is written above of a system is true of the one that runs this.
func TestThisSystemMakesTheNamesThatItIsToldToTake(t *testing.T) {
	for _, names := range names {
		taken, _ := split(runtime.GOOS, names, takes)
		for _, name := range taken {
			if strings.Contains(name, "/") {
				continue // each is a name in the names above, or leads out of the directory
			}
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
				t.Errorf("%s does not take the name %q: %v", runtime.GOOS, name, err)
				continue
			}
			if made, err := os.ReadDir(root); err != nil || len(made) != 1 || made[0].Name() != name {
				t.Errorf("for the name %q the system made %v (error %v)", name, made, err)
			}
		}
	}
}

// ofTheTest keeps what a test is told, and says whether it was skipped.
type ofTheTest struct {
	testing.TB
	said      string
	isSkipped bool
}

func (o *ofTheTest) Helper()         {}
func (o *ofTheTest) Log(says ...any) { o.said = says[0].(string) }
func (o *ofTheTest) Skip(says ...any) {
	o.isSkipped = true
	o.Log(says...)
}

func TestATestIsToldInPlainLettersWhatItsSystemDoesNotTake(t *testing.T) {
	const odd = "a\xff\n"
	taken, refused := split(runtime.GOOS, []string{"a", odd}, takes)
	some, only, need, plain := &ofTheTest{}, &ofTheTest{}, &ofTheTest{}, &ofTheTest{}

	got := Taken(some, "a", odd)
	Taken(only, odd)
	Need(need, "a", odd)
	Need(plain, "a", "b")

	isRefused := len(refused) > 0
	if !slices.Equal(got, taken) || some.isSkipped || only.isSkipped != isRefused || need.isSkipped != isRefused || plain.isSkipped || plain.said != "" {
		t.Errorf("%s gives %q, and the tests were skipped: %t, %t, %t and %t", runtime.GOOS, got, some.isSkipped, only.isSkipped, need.isSkipped, plain.isSkipped)
	}
	for _, each := range []*ofTheTest{some, only, need} {
		if strings.Contains(each.said, `"a\xff\n"`) != isRefused || !utf8.ValidString(each.said) || strings.Contains(each.said, "\n") {
			t.Errorf("a test is told %q, want the names that are refused between quotes, when there are some", each.said)
		}
	}
}
