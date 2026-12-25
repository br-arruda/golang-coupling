package output

import (
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

// commandLine is a command that a person may run. What it is made of comes from the project too, as the names of its
// directories, which may be those of the branch of somebody else: so a program reads it as a list, and a person reads the line
// that a POSIX shell takes for that list, whatever the names have in them.
type commandLine struct {
	// environment has variables with their values, only for this command.
	environment, arguments []string
}

// String is the line for a shell. Each word has to be one that canBeShown.
func (c commandLine) String() string {
	var words []string
	for _, each := range [][]string{c.environment, c.arguments} {
		for _, word := range each {
			words = append(words, forShell(word))
		}
	}
	return strings.Join(words, " ")
}

// commandDocument is a command as a program starts it, without a shell.
type commandDocument struct {
	// Environment is absent when the command needs none.
	Environment []string `json:"environment,omitempty"`
	Arguments   []string `json:"arguments"`
}

func (c commandLine) document() commandDocument { return commandDocument{c.environment, c.arguments} }

// plainCharacters are the characters that a shell takes for themselves wherever they are in a word. Any other one may mean something to
// it, so what has one is quoted.
const plainCharacters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+@%=:,"

// forShell writes a word so that a POSIX shell gives it back as it is. Nothing between single quotes means anything to it but
// the quote that ends them.
func forShell(word string) string {
	if word != "" && strings.Trim(word, plainCharacters) == "" {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// canBeShown says whether a word is read in a line as it is: with no line break, no other control character, and none that
// is not seen or that changes the order in which the others are.
func canBeShown(word string) bool {
	if !utf8.ValidString(word) {
		return false
	}
	return !strings.ContainsFunc(word, func(each rune) bool { return !strconv.IsGraphic(each) })
}

// notAFlag is a path that a command does not take for one of its flags.
func notAFlag(at string) string {
	if strings.HasPrefix(at, "-") {
		return "./" + path.Clean(at)
	}
	return at
}
