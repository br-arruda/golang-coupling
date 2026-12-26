package legible_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

func TestANameIsWrittenAsItIsWhenAPersonReadsItSoAndAsGoQuotesItWhenNot(t *testing.T) {
	for _, each := range []string{"", ".", "./internal/web", "a b", "日本", "$(a)", `a"b\n`, "cafe\u0301", "é\u00a0b", "👩"} {
		if got := legible.Name(each); got != each || !legible.Is(each) {
			t.Errorf("%q is written %q, want it as it is", each, got)
		}
	}
	for _, each := range []string{
		"a\nb", "a\rb", "a\tb", "a\x00", "\x1b[2K", "a\x7f", "a\u0085b", "a\u009b2K", "a\u2028b", "a\u202eb", "a\u2066b", "a\u200bb", "a\ufeffb", "a\u00adb", "a\xffb",
	} {
		if got := legible.Name(each); got != strconv.Quote(each) || legible.Quoted(each) != got || legible.Is(each) {
			t.Errorf("%q is written %q, want it as Go quotes it", each, got)
		}
	}
}

// These are letters to Go, which takes them in the name of a function, and a person sees nothing or a space.
func TestALetterThatIsNotSeenIsWrittenByItsNumber(t *testing.T) {
	for each, want := range map[string]string{"a\u115fb": `"a\u115fb"`, "\u1160": `"\u1160"`, "\u3164": `"\u3164"`, "\uffa0é\"": `"\uffa0é\""`, "\u034f": `"\u034f"`} {
		if got := legible.Name(each); got != want || legible.Is(each) || legible.Quoted(each) != want {
			t.Errorf("%q is written %q and %q between quotes, want %q", each, got, legible.Quoted(each), want)
		}
	}
	if got := legible.Words("a\u3164b"); got != `a\u3164b` {
		t.Errorf("the words are written %q, want the letter by its number", got)
	}
	if got := legible.Quoted("é"); got != `"é"` {
		t.Errorf("a name that is read as it is gives %q between quotes", got)
	}
}

func TestTheLinesOfATextStayAndNothingElseActsOnWhoReadsThem(t *testing.T) {
	for text, want := range map[string]string{
		"": "", "\n": "\n", "a\n\n  é ⚠️\n": "a\n\n  é ⚠️\n", "a\x1b[2K\nb\r\nc\u202e": `a\x1b[2K` + "\n" + `b\r` + "\n" + `c\u202e`,
	} {
		if got := legible.Text(text); got != want {
			t.Errorf("%q is written %q, want %q", text, got, want)
		}
	}
}

func TestTheWordsOfAnotherProgramStayAndWhatCannotBeReadInThemIsWrittenAsGoDoes(t *testing.T) {
	for text, want := range map[string]string{
		"":                                  "",
		`the file "a" is not there: é 👩`:    `the file "a" is not there: é 👩`,
		"a\nb\x1b[2K\x7f\u202e\u009b\u200b": `a\nb\x1b[2K\x7f\u202e\u009b\u200b`,
		"a\xff\ufffdb'\"":                   `a\xff` + "\ufffd" + `b'"`,
	} {
		if got := legible.Words(text); got != want {
			t.Errorf("%q is written %q, want %q", text, got, want)
		}
	}
}

func TestAWordThatWasGivenIsRepeatedBetweenQuotesUpToALengthThatAPersonReads(t *testing.T) {
	most := strings.Repeat("é", 200)
	for text, want := range map[string]string{
		"":                `""`,
		"a\nb\xff":        `"a\nb\xff"`,
		"a\u3164b":        `"a\u3164b"`,
		most:              `"` + most + `"`,
		most + "b":        `"` + most + `"… (the first 200 of its 201 characters)`,
		most + "\xff\xff": `"` + most + `"… (the first 200 of its 202 characters)`,
	} {
		if got := legible.Repeated(text); got != want {
			t.Errorf("%q is written %q, want %q", text, got, want)
		}
	}
}

func TestALongTextIsCutAndItsLengthIsTold(t *testing.T) {
	whole := strings.Repeat("é", 500)
	if got := legible.Cut(whole); got != whole {
		t.Errorf("a text of 500 characters is written %q, want it whole", got)
	}
	if got, want := legible.Cut(whole+"ab"), whole+"… (the first 500 of its 502 characters)"; got != want {
		t.Errorf("a longer one is written\n%q, want\n%q", got, want)
	}
}
