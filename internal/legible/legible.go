// Package legible keeps what a name has in it from acting on who reads it. A project may be the work of anybody, and the name
// of a file may have a line break, an instruction of the terminal, or a character that is not seen or that turns the others
// around: written as it is, it could pass for a line of this command, or hide one.
package legible

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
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
	return Quoted(name)
}

// Quoted writes a name between the quotes of Go, whatever it has.
func Quoted(name string) string {
	return written(strconv.Quote(name), isHidden) // Quote leaves a letter as it is, also one that is not seen
}

// A package path is shorter than this, and a text that is longer hides the words around it.
const mostRepeated = 200

// Repeated writes between quotes, as Quoted does, what somebody asked for and an error repeats: it may be of any length, so that a
// long one is cut and its length is told.
func Repeated(text string) string {
	characters := 0
	for end := range text {
		if characters == mostRepeated {
			return fmt.Sprintf("%s… (the first %d of its %d characters)", Quoted(text[:end]), mostRepeated, utf8.RuneCountInString(text))
		}
		characters++
	}
	return Quoted(text)
}

// longest is how many characters are shown of a text that somebody wrote for others to read: about six lines of a terminal, more than a
// sentence needs, and few enough for no text to fill a screen, nor what an agent reads whole.
const longest = 500

// Cut is a text of any length as it is or, when it is long, what comes first of it, with its length. Its characters are not looked at.
func Cut(text string) string {
	letters := []rune(text)
	if len(letters) <= longest {
		return text
	}
	return fmt.Sprintf("%s… (the first %d of its %d characters)", string(letters[:longest]), longest, len(letters))
}

// Words writes the words of another program, which may have names in them, in one line: what is not read as it is becomes what
// Go writes for it between quotes, and the rest stays.
func Words(text string) string {
	return written(text, isHidden)
}

// Text writes a whole text, whose lines stay as they are, and each of them has its characters as Words writes them. It is for
// the place that prints, after which nothing looks at a name again: a name with a line break in it has to be quoted before.
func Text(text string) string {
	return written(text, func(character rune) bool { return character != '\n' && isHidden(character) })
}

// written is a text in which each of these characters, and each byte that is of none, is as Go writes it between quotes.
func written(text string, isToReplace func(rune) bool) string {
	if utf8.ValidString(text) && !strings.ContainsFunc(text, isToReplace) {
		return text
	}
	var all strings.Builder
	for len(text) > 0 {
		character, size := utf8.DecodeRuneInString(text)
		each := text[:size]
		if isToReplace(character) || character == utf8.RuneError && size == 1 {
			quoted := strconv.QuoteToASCII(each)
			each = quoted[1 : len(quoted)-1]
		}
		all.WriteString(each)
		text = text[size:]
	}
	return all.String()
}

// isHidden tells also the letters and the marks that Unicode says to show as nothing, as U+3164, which Go takes in a name.
func isHidden(character rune) bool {
	return !strconv.IsGraphic(character) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, character)
}
