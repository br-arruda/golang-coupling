package source

import (
	"go/ast"
	"slices"
	"strconv"
	"strings"
)

// importedNames are the names by which a file has what it imports, as far as the file alone tells: the one of an import that is
// written with none is in the package.
type importedNames struct {
	// written are the paths of each name that an import is written with, and a dot is one of these.
	written map[string][]string
	// giving are the imports that are written with no name, for the names before a dot of the file.
	giving nameGivers
}

// importedNamesOf looks at a file while it has all that it uses, as one of its names may tell of which import another is.
func importedNamesOf(tree *ast.File) importedNames {
	names := importedNames{written: map[string][]string{}}
	var untold []string
	for _, spec := range tree.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		switch {
		case err != nil:
		case spec.Name == nil:
			untold = append(untold, importPath)
		default:
			names.written[spec.Name.Name] = append(names.written[spec.Name.Name], importPath)
		}
	}
	if len(untold) > 0 {
		used := map[string]bool{}
		ast.Inspect(tree, func(node ast.Node) bool {
			if selector, ok := node.(*ast.SelectorExpr); ok {
				if name, ok := selector.X.(*ast.Ident); ok && name.Obj == nil { // which the file does not declare, as a function does a variable
					used[name.Name] = len(names.written[name.Name]) == 0
				}
			}
			return true
		})
		names.giving = giversOfNames(used, untold)
	}
	return names
}

const (
	importKeyword = "import "
	// betweenPaths is between those of which nothing tells which one gives a name.
	betweenPaths = "+"
)

// qualifiersIn are the names of a node that may be of an import: those before a dot and, as an import with a dot gives any, a dot
// when one that is exported stands alone.
func qualifiersIn(node ast.Node) []string {
	var found []string
	ast.Inspect(node, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			if name, ok := node.X.(*ast.Ident); ok {
				found = append(found, name.Name)
			} else {
				found = append(found, qualifiersIn(node.X)...)
			}
			return false
		case *ast.Ident:
			if node.IsExported() {
				found = append(found, dot)
			}
		}
		return true
	})
	slices.Sort(found)
	return slices.Compact(found)
}

// importing writes what the file imports by these names, each in a line of its own.
func (i importedNames) importing(names []string) string {
	var text strings.Builder
	for _, name := range names {
		if paths := i.of(name); len(paths) > 0 {
			text.WriteString(importKeyword + name + " " + strconv.Quote(strings.Join(slices.Sorted(slices.Values(paths)), betweenPaths)) + "\n")
		}
	}
	return text.String()
}

// of are the imports that a name may be of. Where nothing tells which one it is, any of them may give what another package has of the
// declaration, so a change of each counts.
func (i importedNames) of(name string) []string {
	if written := i.written[name]; len(written) > 0 || name == dot {
		return written
	}
	paths := i.giving.of(name)
	if ast.IsExported(name) && i.giving.tied[name] == "" {
		return slices.Concat(paths, i.written[dot]) // it may be a value of what is imported with a dot
	}
	return paths
}

// ImportsOf are the import paths in a text that Exports gave, by the names that its file has for them. Each of those that a name may be of
// is there, by its place among them.
func ImportsOf(text string) map[string]string {
	all := map[string]string{}
	byName, _ := splitImports(text)
	for name, importPaths := range byName {
		for place, importPath := range strings.Split(importPaths, betweenPaths) {
			all[name+strings.Repeat(betweenPaths, place)] = importPath
		}
	}
	return all
}

// splitImports takes the lines of the imports from a text of Exports.
func splitImports(text string) (byName map[string]string, declaration string) {
	byName = map[string]string{}
	for strings.HasPrefix(text, importKeyword) {
		line, rest, _ := strings.Cut(text, "\n")
		name, quoted, _ := strings.Cut(strings.TrimPrefix(line, importKeyword), " ")
		byName[name], _ = strconv.Unquote(quoted)
		text = rest
	}
	return byName, text
}
