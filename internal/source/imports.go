package source

import (
	"go/parser"
	"go/token"
	"slices"
	"strconv"
)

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
