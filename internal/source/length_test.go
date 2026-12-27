package source_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

func TestALengthIsItsNumberHoweverItIsComputed(t *testing.T) {
	for length, declarations := range map[string]string{
		"n + 1":                    "const n = 2",
		"w":                        "const w = n + 1\nconst n = 2",
		"z":                        "const z = w\nconst w = (n * 2) - 1\nconst n = 2",
		"m":                        "const m t = 3\ntype t int",
		"m - 1":                    "const m = u(4)\ntype u = t\ntype t uint8",
		"d / 2":                    "const d = 7",
		"o/2*2 - 4":                "const o float64 = 7",
		"f":                        "const f float64 = 3",
		"f * 2":                    "const f = 1.5",
		"len(word) + 1":            "const word = `ab`",
		"1<<s - 1":                 "const s = 2",
		"last":                     "const (\n\t_ = iota + 2\n\tlast\n)",
		"len([2]int{}) + 1":        "",
		"len(l{})":                 "type l [n]string\nconst n = 4 - 1",
		"'a' - 94":                 "",
		"0b11":                     "",
		"int(three)":               "const three = 3",
		"min(n, 3)":                "const n = 1 << 70",
		"int64(n >> 69) + 1":       "const n = 1 << 70",
		"1 + byte(len(string(b)))": "const b = \"ab\"",
	} {
		for of, use := range map[string]string{"a signature": "func A(p [LENGTH]int) {}", "a value": "var A = make(map[[LENGTH]int][]string)", "an alias": "type A = [][LENGTH]int"} {
			before, after := strings.ReplaceAll(use, "LENGTH", length)+"\n"+declarations, strings.ReplaceAll(use, "LENGTH", "3")
			if got, want := resolvedIn(t, "A", before), resolvedIn(t, "A", after); !slices.Equal(got, want) {
				t.Errorf("with the length %s in %s it is %q, want %q\n%s", length, of, got, want, declarations)
			}
		}
	}
}

// The size of a word is not the same on each system, and is one of two. A length that rests on it is both of its numbers, however they are
// computed, and is one where both sizes give the same.
func TestALengthThatRestsOnTheSizeOfAWordIsItsTwoNumbers(t *testing.T) {
	const word = "\nconst w = 32 << (^uint(0) >> 63)\nconst most = ^uintptr(0)\nconst large int = 1 << 40\ntype l [w]int"
	resolved := func(length string) []string { return resolvedIn(t, "A", "type A ["+length+"]int"+word) }
	for length, others := range map[string][]string{
		"w": {"32", "64", "w / 2", "96 - w"}, "w/8 + 1": {"5", "9"}, "most >> 28": {"15", "68719476735"}, "^uint(0) / 1e18": {"0", "18"},
		"large >> 38": {"4", "w / 8", "large >> 37"}, // which a word of 32 bits has no place for
	} {
		for _, other := range others {
			if got := resolved(length); slices.Equal(got, resolved(other)) {
				t.Errorf("the length %s is %q, which %s is too", length, got, other)
			}
		}
	}
	for length, same := range map[string][]string{"w": {"32 << (^uintptr(0) >> 63)", "64 / (3 - w/32)", "len(l{})", "4 * w / 4"}, "3": {"w / w * 3", "len(l{}) - w + 3", "int(3)", "uint(1)<<2 - 1"}} {
		for _, each := range same {
			if got, want := resolved(each), resolved(length); !slices.Equal(got, want) {
				t.Errorf("the length %s is %q, want %q as %s", each, got, want, length)
			}
		}
	}
}

func TestALengthThatIsNoNumberThatIsKnownStaysAsItIsWritten(t *testing.T) {
	for name, versions := range map[string][2]string{
		"a constant that is another":                    {"[w]int\nconst w = n + 1\nconst n = 2", "[w]int\nconst w = n + 1\nconst n = 3"},
		"one of another package":                        {"[k.N + 1]int", "[k.N + 2]int"},
		"one of another package, behind a name":         {"[n]int\nconst n = k.N + 1", "[n]int\nconst n = k.N + 2"},
		"one that is less than nothing":                 {"[n]int\nconst n = 1 - 2", "[n]int\nconst n = 1 - 3"},
		"one that is larger than its type":              {"[n]int\nconst n uint8 = 255 + 1", "[n]int\nconst n uint8 = 255 + 2"},
		"one that is larger than any length":            {"[1 << 70]int", "[1 << 71]int"},
		"a part of a number":                            {"[n]int\nconst n = 1 / 2.0", "[n]int\nconst n = 1 / 4.0"},
		"a function of the package called as one of Go": {"[len(`ab`)]int\nfunc len(string) int { return 0 }", "[2]int"},
		"a constant that is itself":                     {"[n]int\nconst n = n + 1", "[n]int\nconst n = n + 2"},
		"nothing that is there":                         {"[gone]int", "[left]int"},
		"no length, which the values give":              {"any = [...]int{1, 2}", "any = [...]int{1, 2, 3}"},
		"no length, for a length":                       {"any = [...]int{1, 2}", "any = [2]int{1, 2}"},
	} {
		if before, after := resolvedIn(t, "A", "import \"m/k\"\nvar A "+versions[0]), resolvedIn(t, "A", "import \"m/k\"\nvar A "+versions[1]); slices.Equal(before, after) {
			t.Errorf("%s: it is %q in both of\n%s\n\n%s", name, before, versions[0], versions[1])
		}
	}
}

// A length that is not the same on each system has the name of what is not. One that is the same is its number.
func TestALengthThatDiffersBySystemHasTheNameThatDoes(t *testing.T) {
	resolved := func(length string) []string {
		texts := map[string][]string{
			"A": {"var A [" + length + "]int"}, "n": {"const n = 2", "const n = 4"}, "m": {"const m = 4", "const m = 2"},
			"w": {"const w = n + 1"}, "l": {"type l [2]int", "type l [3]int"}, "one": {"const one = 1", "const one = 2 - 1"},
		}
		return source.Resolved("A", "", func(name string) []string { return texts[name] })
	}
	for _, other := range [][2]string{{"n + 1", "m + 1"}, {"w", "m + 1"}, {"n", "2"}, {"len(l{})", "2"}, {"len(l{})", "3"}, {"n + 1", "3"}, {"n + 1", "5"}} {
		if before, after := resolved(other[0]), resolved(other[1]); slices.Equal(before, after) {
			t.Errorf("%s and %s are both %q", other[0], other[1], before)
		}
	}
	for _, same := range [][2]string{{"one + 1", "2"}, {"one", "1"}} {
		if before, after := resolved(same[0]), resolved(same[1]); !slices.Equal(before, after) {
			t.Errorf("%s is %q and %s is %q, want the same", same[0], before, same[1], after)
		}
	}
}

// A length with a type that has itself in its own length is not worked out: the checker of Go would panic on it, and is not asked. It is not
// in the way of the others of the declaration.
func TestALengthWithATypeThatRestsOnItselfStaysAsItIsWritten(t *testing.T) {
	resolved := func(length string) []string {
		texts := map[string][]string{
			"A": {"var A map[[" + length + "]int][n + 1]int"}, "n": {"const n = 2"}, "T": {"type T [len([]T{{}})]int"},
			"w": {"const w = len([]func(){func() { type own [len([]own{{}})]int }}) + n"},
		}
		return source.Resolved("A", "", func(name string) []string { return texts[name] })
	}
	for _, length := range []string{"len([]T{{}})", "len([]func(){func() { type own [len([]own{{}})]int }}) + n", "w"} {
		if got := resolved(length); len(got) != 1 || slices.Equal(got, resolved("3")) || !strings.Contains(got[0], "[ 3 ] int") {
			t.Errorf("with the length %s it is %q, want the length as it is written, and 3 for the other", length, got)
		}
	}
}

func TestALengthOfAChainOfConstantsIsWorkedOutOnce(t *testing.T) {
	const levels, forEach = 300, 10
	asked := 0
	got := source.Resolved("A", "", func(name string) []string {
		asked++
		switch {
		case name == "A":
			return []string{"var A [" + strings.Repeat("a", levels) + "]int"}
		case strings.Trim(name, "a") != "":
			return nil
		case len(name) == 1:
			return []string{"const a = 0"}
		default:
			return []string{"const " + name + " = " + name[1:] + " + " + name[1:] + " - " + name[1:] + " + 1"}
		}
	})
	if want := []string{"var ([ 299 ] int = )"}; !slices.Equal(got, want) || asked > levels*forEach {
		t.Errorf("after %d questions for the texts of %d names it is %q, want %q and at most %d", asked, levels, got, want, levels*forEach)
	}
}
