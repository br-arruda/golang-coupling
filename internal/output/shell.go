package output

import (
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// commandLine is a command that a person may run. What it is made of comes from the project too, as the names of its
// directories, which may be those of the branch of somebody else: so a program reads it as a list, and a person reads the line
// that a POSIX shell and PowerShell take for that list, whatever the names have in them. On Windows the path of a project always
// has a character to quote.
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

// singleQuotes are the characters that end a text between single quotes in PowerShell. A POSIX shell knows only the first, and
// what it takes for a quote inside of a text ends the text in PowerShell too, which would run what comes after it.
const singleQuotes = "'\u2018\u2019\u201a\u201b"

// canBeShown says whether a word can be written so that a person can read it and that each of the two shells gives it back.
func canBeShown(word string) bool {
	return legible.Is(word) && !strings.ContainsAny(word, singleQuotes)
}

// plainCharacters are the characters that both shells take for themselves wherever they are in a word. Any other one may mean
// something to one of them, as "@" and "," to PowerShell, so what has one is quoted.
const plainCharacters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+%=:"

// forShell writes a word that canBeShown so that a shell gives it back as it is. Nothing between single quotes means anything
// to a shell but the quote that ends them. A word that starts with "=" is, to zsh, the path of the program with that name.
func forShell(word string) string {
	if word != "" && strings.Trim(word, plainCharacters) == "" && !strings.HasPrefix(word, "=") {
		return word
	}
	return "'" + word + "'"
}

// aboutShells says for which shells the commands of a text are written, where that matters: one with only plain words is the same
// in all of them.
func aboutShells(commands []commandLine) string {
	var text string
	if slices.ContainsFunc(commands, func(each commandLine) bool { return strings.Contains(each.String(), "'") }) {
		text += "A command here with single quotes is for a POSIX shell, as bash, and for PowerShell. cmd.exe takes them for a part of the " +
			"words, and may run what is between them: use one of the others.\n"
	}
	if slices.ContainsFunc(commands, func(each commandLine) bool { return len(each.environment) > 0 }) {
		text += "One that starts with GOWORK=off is for a POSIX shell. In PowerShell, set the variable before the rest of it, in a line of " +
			"its own: $env:GOWORK = 'off'.\n"
	}
	return text
}

// NotAFlag is a path that a command does not take for one of its flags. PowerShell gives a word that starts with "-" to a program
// in two parts when it has a dot, and drops "--%", with quotes and without.
func NotAFlag(at string) string {
	if strings.HasPrefix(at, "-") {
		return "./" + at
	}
	return at
}
