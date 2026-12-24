package source

import (
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Requirements are what the go.mod files of a project ask for.
type Requirements struct {
	found *Discovery
	// byModule are those of the go.mod of each module of the project, by the path that they ask for.
	byModule map[string]map[string]coupling.Requirement
}

// Requirements reads the go.mod files of the modules of the project.
func (d *Discovery) Requirements() Requirements {
	all := Requirements{found: d, byModule: map[string]map[string]coupling.Requirement{}}
	for _, module := range d.Modules {
		all.byModule[module.Path] = requirementsOf(module.goMod)
	}
	return all
}

// For is what the project asks for of the module that has an import path, which a package of the project uses: by the
// go.mod of the module of that package or, when that one says nothing of it, by those of the others, as in a workspace. It
// is empty when none does, and for an import path of the project itself.
func (r Requirements) For(from coupling.Package, importPath string) (required coupling.Requirement, own bool) {
	required = longest(r.byModule[from.ModulePath], importPath)
	if required.Path == "" {
		for _, module := range r.found.Modules {
			if other := longest(r.byModule[module.Path], importPath); len(other.Path) > len(required.Path) {
				required = other
			}
		}
	}
	if module, holds := r.found.ModuleOf(importPath); holds && len(module.Path) >= len(required.Path) {
		return coupling.Requirement{}, true
	}
	return required, false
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
	for _, words := range directives(goMod, "replace") {
		if len(words) < 3 {
			continue
		}
		// Its form is "path => place" for every version, and "path version => place" for one.
		if of, asked := required[words[0]]; asked && (words[1] == "=>" || words[1] == of.Version) {
			of.Replaced = true
			required[words[0]] = of
		}
	}
	return required
}

// directives are the lines of a go.mod that this word starts, alone or in a block, each as the words after it.
func directives(goMod, word string) [][]string {
	var found [][]string
	block := ""
	for line := range strings.Lines(goMod) {
		words := wordsOf(line)
		switch {
		case len(words) == 0:
		case words[0] == ")":
			block = ""
		case block == word:
			found = append(found, words)
		case block != "":
		case len(words) > 1 && words[1] == "(":
			block = words[0]
		case words[0] == word:
			found = append(found, words[1:])
		}
	}
	return found
}

// wordsOf are the words of a line of a go.mod, without the comment nor the quotes.
func wordsOf(line string) []string {
	code, _, _ := strings.Cut(line, "//")
	words := strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(code))
	for i, word := range words {
		if unquoted, err := strconv.Unquote(word); err == nil {
			words[i] = unquoted
		}
	}
	return words
}
