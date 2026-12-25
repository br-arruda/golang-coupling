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
			t.Errorf("%q is written %s, want it as it is", each, got)
		}
	}
	for _, each := range []string{
		"a\nb", "a\rb", "a\tb", "a\x00", "\x1b[2K", "a\x7f", "a\u0085b", "a\u009b2K", "a\u2028b", "a\u202eb", "a\u2066b", "a\u200bb", "a\ufeffb", "a\u00adb", "a\xffb",
	} {
		if got := legible.Name(each); got != strconv.Quote(each) || legible.Is(each) {
			t.Errorf("%q is written %s, want it as Go quotes it", each, got)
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
			t.Errorf("%q is written %s, want %s", text, got, want)
		}
	}
}

func TestAWordThatWasGivenIsRepeatedBetweenQuotesUpToALengthThatAPersonReads(t *testing.T) {
	most := strings.Repeat("é", 200)
	for text, want := range map[string]string{
		"":                `""`,
		"a\nb\xff":        `"a\nb\xff"`,
		most:              `"` + most + `"`,
		most + "b":        `"` + most + `"… (the first 200 of its 201 characters)`,
		most + "\xff\xff": `"` + most + `"… (the first 200 of its 202 characters)`,
	} {
		if got := legible.Quoted(text); got != want {
			t.Errorf("%q is written %s, want %s", text, got, want)
		}
	}
}
