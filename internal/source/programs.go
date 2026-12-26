package source

import (
	"go/token"
	"go/types"
	"strings"
)

// onlyInPrograms are where the files of a package main declare each name that no file has twice and that only files which declare main have: each
// of these is a program of its own, and Go is given it by its name. So what two of them declare is in no program twice.
func onlyInPrograms(pkg *unit, files []syntax) map[token.Pos]bool {
	if pkg.Name != "main" {
		return nil
	}
	type declared struct{ holder, name string }
	places, isOther := map[declared][]token.Pos{}, map[declared]bool{}
	for _, file := range files {
		inFile := map[declared][]token.Pos{}
		for _, each := range basedIn(file.tree) {
			for _, name := range each.names {
				inFile[declared{each.holder, name.Name}] = append(inFile[declared{each.holder, name.Name}], name.Pos())
			}
		}
		for each, at := range inFile {
			places[each] = append(places[each], at...)
			isOther[each] = isOther[each] || len(at) > 1 || len(inFile[declared{name: "main"}]) == 0
		}
	}
	found := map[token.Pos]bool{}
	for each, at := range places {
		for _, place := range at {
			found[place] = !isOther[each]
		}
	}
	return found
}

// isBetweenPrograms says whether an error is only that two programs of one directory declare the same name.
func (j *judge) isBetweenPrograms(mistake types.Error) bool {
	isMethod := strings.HasPrefix(mistake.Msg, "method ") && strings.Contains(mistake.Msg, " already declared at ")
	return j.ofPrograms[mistake.Pos] && (isMethod || strings.HasSuffix(mistake.Msg, " redeclared in this block"))
}
