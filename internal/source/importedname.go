package source

import (
	"go/ast"
	"slices"
	"strconv"
	"strings"
)

// importedNames are the names by which a file has what it imports, as far as the file alone tells: the one of an import that is
// written with none is in the package, and the path only suggests it.
type importedNames struct {
	tree *ast.File
	// byName are the paths of each name, and dotted those of what is imported with a dot. Both are nil until one is asked for.
	byName map[string][]string
	dotted []string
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
func (i *importedNames) importing(names []string) string {
	if len(names) == 0 || len(i.tree.Imports) == 0 {
		return ""
	}
	if i.byName == nil {
		i.byName = map[string][]string{}
		for _, spec := range i.tree.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			switch {
			case err != nil:
			case spec.Name == nil:
				i.byName[nameByPath(importPath)] = append(i.byName[nameByPath(importPath)], importPath)
			case spec.Name.Name == dot:
				i.dotted = append(i.dotted, importPath)
			default:
				i.byName[spec.Name.Name] = append(i.byName[spec.Name.Name], importPath)
			}
		}
	}
	var text strings.Builder
	for _, name := range names {
		paths := i.byName[name]
		if name == dot {
			paths = i.dotted
		} else if paths == nil {
			paths = i.having(name)
		}
		if len(paths) > 0 {
			text.WriteString(importKeyword + name + " " + strconv.Quote(strings.Join(slices.Sorted(slices.Values(paths)), betweenPaths)) + "\n")
		}
	}
	return text.String()
}

// having are the imports with no name that have this one in a part of their path or, when none has, those by whose path no other
// name of the file is: the package tells its name, and the file does not.
func (i *importedNames) having(name string) []string {
	var having, left []string
	used := qualifiersIn(i.tree)
	for _, spec := range i.tree.Imports {
		if importPath, err := strconv.Unquote(spec.Path.Value); err == nil && spec.Name == nil {
			if slices.Contains(partsOfPath(importPath), name) {
				having = append(having, importPath)
			} else if !slices.Contains(used, nameByPath(importPath)) {
				left = append(left, importPath)
			}
		}
	}
	if len(having) > 0 {
		return having
	}
	return left
}

// ImportsOf are the import paths in a text that Exports gave, by the names that its file has for them.
func ImportsOf(text string) map[string]string {
	byName, _ := splitImports(text)
	return byName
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
