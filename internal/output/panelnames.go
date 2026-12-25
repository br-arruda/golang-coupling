package output

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// The pages show a name as the terminal prints it, and lead to what has it by the true one. So the document has the true name of
// a package, of a directory, of a file and of a module, and beside it that of the terminal where it is another. A text that a page
// only shows, as a description, is as the terminal prints it.

// textOf is a name as JSON can hold it, which has only characters: the true one or, when some byte of it is of none, the one that
// the terminal prints, so that two such names are not the same. The evidence is of Go files, and none of them has a name that ends
// as this one does, with a quote.
func textOf(name string) string {
	if utf8.ValidString(name) {
		return name
	}
	return legible.Quoted(name)
}

// nameIfOther is what the terminal prints for a name, or nothing when it is what textOf gives.
func nameIfOther(name string) string {
	if shown := legible.Name(name); shown != textOf(name) {
		return shown
	}
	return ""
}

// addressOf is a path with each byte that is of no character by its number, and with each "\" twice, so that no two paths have one
// address, and that of a directory is the start of those of what is in it.
func addressOf(path string) string {
	var address strings.Builder
	for len(path) > 0 {
		character, size := utf8.DecodeRuneInString(path)
		switch {
		case character == utf8.RuneError && size == 1:
			_, _ = fmt.Fprintf(&address, `\x%02x`, path[0])
		case character == '\\':
			address.WriteString(`\\`)
		default:
			address.WriteString(path[:size])
		}
		path = path[size:]
	}
	return address.String()
}

// directoryIfOther is the path of a package, or nothing when it is its address.
func directoryIfOther(path string) string {
	if directory := textOf(path); directory != addressOf(path) {
		return directory
	}
	return ""
}

// manifest is the one of the document of --json, with its names as the terminal prints them and its sentences as Marked gives them.
func (p Panel) manifest() manifestDocument {
	told := manifestOf(p.Manifest)
	for i := range told.Notes {
		told.Notes[i].Description = legible.Words(p.Manifest.Notes[i].Marked())
		told.Notes[i].Names = listOf(told.Notes[i].Names, legible.Name)
	}
	return told
}

// names are those of the notes of the manifest, as the terminal prints them.
func (p Panel) names() map[string][]string {
	told := make(map[string][]string, len(p.Manifest.Names))
	for area, names := range p.Manifest.Names {
		told[area] = listOf(names, legible.Name)
	}
	return told
}
