package source

import (
	"go/parser"
	"go/token"
	"slices"
	"strconv"
)

// ImportsIn gives the name of the package of a Go file and the import paths in it, by its text. One whose package or whose
// imports cannot be parsed is an error; what comes after them does not matter.
func ImportsIn(text string) (pkg string, imports []string, err error) {
	tree, err := parser.ParseFile(token.NewFileSet(), "", text, parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil {
		return "", nil, err
	}
	for _, each := range tree.Imports {
		if path, err := strconv.Unquote(each.Path.Value); err == nil {
			imports = append(imports, path)
		}
	}
	return tree.Name.Name, imports, nil
}

// WithImports is the text of a Go file with each path that it imports replaced by the one that the function gives for it. The
// lines stay as they are, and so does a text whose imports cannot be read.
func WithImports(text []byte, pathFor func(importPath string) string) []byte {
	positions := token.NewFileSet()
	tree, err := parser.ParseFile(positions, "", text, parser.ImportsOnly)
	if err != nil {
		return text
	}
	file := positions.File(tree.FileStart)
	for _, each := range slices.Backward(tree.Imports) { // from the last, as each one moves what follows it
		path, err := strconv.Unquote(each.Path.Value)
		if err != nil {
			continue
		}
		if other := pathFor(path); other != path {
			text = slices.Replace(slices.Clone(text), file.Offset(each.Path.Pos()), file.Offset(each.Path.End()), []byte(strconv.Quote(other))...)
		}
	}
	return text
}
