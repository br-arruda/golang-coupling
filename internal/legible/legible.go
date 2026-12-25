// Package legible keeps what a name has in it from acting on who reads it. A project may be the work of anybody, and the name
// of a file may have a line break, an instruction of the terminal, or a character that is not seen or that turns the others
// around: written as it is, it could pass for a line of this command, or hide one.
package legible

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Is says whether a name is read in a line as it is: it has only characters, with no line break, no other control one, and
// none that is not seen or that changes the order in which the others are.
func Is(name string) bool {
	return utf8.ValidString(name) && !strings.ContainsFunc(name, isHidden)
}

// Name writes a name in a text for a person: as it is or, when it is not read so, as Go quotes it.
func Name(name string) string {
	if Is(name) {
		return name
	}
	return strconv.Quote(name)
}

// A package path is shorter than this, and a text that is longer hides the words around it.
const mostRepeated = 200

// Quoted writes between quotes, as Go does, what somebody asked for and an error repeats: it may be of any length, so that a
// long one is cut and its length is told.
func Quoted(text string) string {
	characters := 0
	for end := range text {
		if characters == mostRepeated {
			return fmt.Sprintf("%q… (the first %d of its %d characters)", text[:end], mostRepeated, utf8.RuneCountInString(text))
		}
		characters++
	}
	return strconv.Quote(text)
}

// Words writes the words of another program, which may have names in them, in one line: what is not read as it is becomes what
// Go writes for it between quotes, and the rest stays.
func Words(text string) string {
	if Is(text) {
		return text
	}
	var written strings.Builder
	for len(text) > 0 {
		character, size := utf8.DecodeRuneInString(text)
		each := text[:size]
		if isHidden(character) || character == utf8.RuneError && size == 1 {
			quoted := strconv.Quote(each)
			each = quoted[1 : len(quoted)-1]
		}
		written.WriteString(each)
		text = text[size:]
	}
	return written.String()
}

func isHidden(character rune) bool { return !strconv.IsGraphic(character) }
