package discovery

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Requirements are what the go.mod files of a project ask for.
type Requirements struct {
	found *Discovery
	// byModule are those of the go.mod of each module of the project, by its Path and then by the path that they ask for.
	byModule map[string]map[string]coupling.Requirement
	// inDirectory are, for each module of the project, those of its requirements that its build takes from a directory. What it takes
	// from a published version is not among them, with a replace or without.
	inDirectory map[string]map[string]bool
}

// Requirements reads the go.mod files of the modules of the project, and what the go.work files replace for them.
func (d *Discovery) Requirements() Requirements {
	all := Requirements{found: d, byModule: map[string]map[string]coupling.Requirement{}, inDirectory: map[string]map[string]bool{}}
	for _, module := range d.Modules {
		required := requirementsOf(module.goMod)
		inDirectory := map[string]bool{}
		for modulePath, place := range d.replacesFor(module, required) {
			of := required[modulePath]
			of.Replaced = true
			required[modulePath] = of
			inDirectory[modulePath] = isDirectoryPath(place)
		}
		all.byModule[module.Path], all.inDirectory[module.Path] = required, inDirectory
	}
	return all
}

// replacesFor are what the build of a module puts in the place of what it requires, by the path of what is replaced: what a go.work
// that uses the module says, before what its go.mod does.
func (d *Discovery) replacesFor(module Module, required map[string]coupling.Requirement) map[string]string {
	places := replacesOf(module.goMod, required)
	for _, each := range d.workspaces {
		if each.uses(module) {
			maps.Copy(places, replacesOf(each.goWork, required))
		}
	}
	return places
}

// For is what the project asks for of the module that has an import path, which a package of the project uses: by the
// go.mod of the module of that package or, when that one says nothing of it, by those of the others, as in a workspace. It
// is empty when none does, and for an import path of the project itself.
func (r Requirements) For(from coupling.Package, importPath string) (required coupling.Requirement, own bool) {
	written := r.found.Written(importPath)
	required = longest(r.byModule[from.ModulePath], written)
	if required.Path == "" {
		for _, module := range r.found.Modules {
			if other := longest(r.byModule[module.Path], written); len(other.Path) > len(required.Path) {
				required = other
			}
		}
	}
	if module, holds := r.found.ModuleOf(importPath); holds && len(module.Declared()) >= len(required.Path) && !isOfAnotherVersion(module, written) {
		return coupling.Requirement{}, true
	}
	return required, false
}

// isOfAnotherVersion says whether an import path that starts as a module does is of another major version of it, which is
// another module: "example.com/a/v2/web", for the module "example.com/a". It is of this one when the module has a directory
// of that name.
func isOfAnotherVersion(module Module, written string) bool {
	if isMajorVersion(path.Base(module.Declared())) {
		return false
	}
	next, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(written, module.Declared()), "/"), "/")
	if !isMajorVersion(next) {
		return false
	}
	info, err := os.Stat(filepath.Join(module.Dir, next))
	return err != nil || !info.IsDir()
}

// isMajorVersion tells the last part that the path of a module has from its version 2 on.
func isMajorVersion(part string) bool {
	number, isVersion := strings.CutPrefix(part, "v")
	major, err := strconv.Atoi(number)
	return isVersion && err == nil && major > 1 && strconv.Itoa(major) == number
}

// longest is the requirement with the longest path that is the import path or its start up to a "/".
func longest(required map[string]coupling.Requirement, importPath string) coupling.Requirement {
	for end := len(importPath); end > 0; end = strings.LastIndex(importPath[:end], "/") {
		if found, ok := required[importPath[:end]]; ok {
			return found
		}
	}
	return coupling.Requirement{}
}

func requirementsOf(goMod string) map[string]coupling.Requirement {
	required := map[string]coupling.Requirement{}
	for _, words := range directives(goMod, "require") {
		if len(words) == 2 {
			required[words[0]] = coupling.Requirement{Path: words[0], Version: words[1]}
		}
	}
	return required
}

// replacesOf are what a go.mod or a go.work puts in the place of these requirements, a directory or the path of a published module, by
// the path of what is replaced. As in Go, a replace for a version is only for that one, and goes before one for every version.
func replacesOf(file string, required map[string]coupling.Requirement) map[string]string {
	places, isForVersion := map[string]string{}, map[string]bool{}
	for _, words := range directives(file, "replace") {
		// Its form is "path => place" for every version, and "path version => place" for one.
		to := slices.Index(words, "=>") + 1
		if to < 2 || to == len(words) {
			continue
		}
		of, isRequired := required[words[0]]
		if isEvery := to == 2; isRequired && (isEvery && !isForVersion[of.Path] || !isEvery && words[1] == of.Version) {
			places[of.Path], isForVersion[of.Path] = words[to], !isEvery
		}
	}
	return places
}

// directives are the lines of a go.mod, or of a go.work, that this word starts, alone or in a block, each as the words after it.
func directives(file, word string) [][]string {
	var found [][]string
	block := ""
	for line := range strings.Lines(file) {
		words := wordsOf(line)
		switch {
		case len(words) == 0:
		case words[0] == ")":
			block = ""
		case block == word:
			found = append(found, unquoted(words))
		case len(words) > 1 && words[1] == "(":
			if !slices.Equal(words[2:], []string{")"}) { // or it ends where it starts
				block = words[0]
			}
		case words[0] == word:
			found = append(found, unquoted(words[1:]))
		}
	}
	return found
}

// wordsOf are the words of a line of such a file, without the comment. As in Go, a string in quotes is one word, whatever is in it,
// and a parenthesis outside of one stands alone. The quotes are left, as "(" in them starts no block.
func wordsOf(line string) []string {
	var words []string
	for {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			return words
		}
		end := endOfWord(line)
		words, line = append(words, line[:end]), line[end:]
	}
}

// endOfWord is where the first word of a line ends, which starts with it.
func endOfWord(line string) int {
	switch line[0] {
	case '(', ')':
		return 1
	case '"', '`':
		if quoted, err := strconv.QuotedPrefix(line); err == nil {
			return len(quoted)
		}
	}
	for at, char := range line {
		if at > 0 && (unicode.IsSpace(char) || char == '(' || char == ')' || strings.HasPrefix(line[at:], "//")) {
			return at
		}
	}
	return len(line)
}

// unquoted are the words without the quotes of those that have them.
func unquoted(words []string) []string {
	for i, word := range words {
		if text, err := strconv.Unquote(word); err == nil {
			words[i] = text
		}
	}
	return words
}
