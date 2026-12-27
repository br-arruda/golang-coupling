package source

import (
	"cmp"
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// Undeclared are the names that a package uses and that no file that was read declares, though no import of it leads to what may. Nobody knows
// where such a name leads: the file that declares it is not there, or was not read, and with it the imports of that file, or the file that uses
// the name has lost its own import.
type Undeclared struct {
	Package string
	Names   []string
}

// findUndeclared gives these names of a package. Each is one that nothing from outside the project could give, as what is outside leads to no
// package of the project. Nor is one that is declared and is used in a wrong way among them.
func (r *reader) findUndeclared(pkg *unit, checked checked) []string {
	if !r.options.TellsUndeclared || len(checked.errors) == 0 {
		return nil
	}
	slices.SortFunc(checked.errors, byPlace)
	j := &judge{reader: r, pkg: pkg, checked: checked, ofErrors: true}
	found := map[string]bool{}
	for _, file := range checked.files {
		before := map[string]bool{}
		ast.Inspect(file.tree, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.SelectorExpr:
				if name, ok := node.X.(*ast.Ident); ok && j.isUndefined(name) && !j.mayComeFromOutside(name) {
					before[name.Name] = true
				}
				if j.isInNothing(node) {
					found[node.Sel.Name] = true
				}
			case *ast.Ident:
				if !before[node.Name] && j.isUndefined(node) && !j.mayComeFromOutside(node) {
					found[node.Name] = true
				}
			}
			return true
		})
		maps.Copy(found, j.leftOf(before, file.tree))
		for _, each := range j.errorsIn(file.tree) {
			if method := j.missingMethod(each, file.tree); method != "" {
				found[method] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

// leftOf are the names before a dot, when there are more of them than imports whose names nobody knows. An import is taken to have a name that
// is the end of its path or a part of it, as "redis" is of "go-redis". Which of the others give the names that are left is not known.
func (j *judge) leftOf(names map[string]bool, tree *ast.File) map[string]bool {
	if len(names) == 0 {
		return nil
	}
	for _, each := range j.importsOf(tree, j.pkg) {
		if each.name == "" && j.byPath[each.path] == nil && IsStandard(each.written) {
			delete(names, nameByPath(each.written))
		}
	}
	left := slices.DeleteFunc(j.importsWithNoKnownName(tree), func(each *imported) bool {
		for _, name := range strings.FieldsFunc(nameByPath(each.written), func(r rune) bool { return r == '-' || r == '.' }) {
			if names[name] {
				delete(names, name)
				return true
			}
		}
		return false
	})
	if len(names) <= len(left) {
		return nil
	}
	return names
}

// isInNothing says whether what is before a dot is known not to have the name after it: a package of the project, or a type that may have it from
// nothing outside.
func (j *judge) isInNothing(selector *ast.SelectorExpr) bool {
	return slices.ContainsFunc(j.errorsIn(selector.Sel), func(each types.Error) bool {
		if qualifier, ok := selector.X.(*ast.Ident); ok {
			if imported, ok := j.info.Uses[qualifier].(*types.PkgName); ok {
				return strings.HasPrefix(each.Msg, "undefined: ") && !j.isOutside(imported.Imported().Path())
			}
		}
		return strings.Contains(each.Msg, " undefined (type ") && !j.mayHaveFromOutside(j.info.TypeOf(selector.X))
	})
}

// isOutside says whether a package is one from outside the project, or may be: of another module of the project the build may take the published
// version.
func (j *judge) isOutside(importPath string) bool {
	pkg := j.byPath[importPath]
	return pkg == nil || pkg.Module.Dir != j.pkg.Module.Dir && j.publishedFor(j.pkg.Module)[pkg.Module.Dir]
}

// publishedFor are the directories of the modules of the project of which the build of this one takes the published version, looked for once.
func (r *reader) publishedFor(by discovery.Module) map[string]bool {
	published, isKnown := r.published[by.Dir]
	if !isKnown {
		published = r.found.PublishedFor(by)
		r.published[by.Dir] = published
	}
	return published
}

// mayHaveFromOutside says whether something from outside may give a field or a method to a type.
func (j *judge) mayHaveFromOutside(of types.Type) bool {
	return j.leadsTo(of, membersFrom, func(each types.Type) bool {
		named, ok := each.(*types.Named)
		return isInvalid(each) || ok && named.Obj().Pkg() != nil && j.isOutside(named.Obj().Pkg().Path())
	})
}

func isInvalid(of types.Type) bool {
	basic, ok := of.(*types.Basic)
	return ok && basic.Kind() == types.Invalid
}

// mayComeFromOutside says whether an import with a dot of a package outside the project may give a name that nothing is before, and that neither this
// package nor one of the project that is imported so has it in a file that was not read.
func (j *judge) mayComeFromOutside(name *ast.Ident) bool {
	if !name.IsExported() || j.pkg.elsewhere.declares(name.Name) {
		return false
	}
	isOutside := false
	for _, each := range j.importsOf(j.fileOf(name).tree, j.pkg) {
		if each.name == dot {
			switch {
			case j.isOutside(each.path):
				isOutside = true
			case !j.trusts(each.path) || j.byPath[each.path].elsewhere.declares(name.Name):
				return false
			}
		}
	}
	return isOutside
}

// missingMethod is the method that an error says that a type lacks for what is done with it, empty for any other error and for a type that may have
// it from outside, or that is not found. The error has only the text of the type, which any value of the declaration may have in it.
func (j *judge) missingMethod(mistake types.Error, tree *ast.File) string {
	before, after, isOne := strings.Cut(mistake.Msg, "(missing method ")
	if !isOne {
		return ""
	}
	for _, verb := range []string{" does not implement ", " does not satisfy "} {
		if at := strings.LastIndex(before, verb); at >= 0 {
			before = before[:at]
		}
	}
	var all []*types.Var // of the types of the declaration
	for _, declaration := range tree.Decls {
		if mistake.Pos < declaration.Pos() || declaration.End() <= mistake.Pos {
			continue
		}
		ast.Inspect(declaration, func(node ast.Node) bool {
			if each, ok := node.(ast.Expr); ok && j.info.TypeOf(each) != nil {
				all = append(all, types.NewParam(each.Pos(), nil, "", j.info.TypeOf(each)))
			}
			return true
		})
	}
	isFound := false
	mayBeOutside := j.leadsTo(types.NewTuple(all...), partsAndResults, func(each types.Type) bool {
		isIt := j.isWrittenLast(each, before)
		isFound = isFound || isIt
		return isIt && j.mayHaveFromOutside(each)
	})
	if !isFound || mayBeOutside {
		return ""
	}
	method, _, _ := strings.Cut(after, ")")
	return method
}

// partsAndResults are the types that a type, or the results of a call, is made of.
func partsAndResults(of types.Type) []types.Type {
	if results, ok := of.(*types.Tuple); ok {
		return typesOf(results.Variables())
	}
	return partsOf(of)
}

// isWrittenLast says whether a text of the check ends with a type, as Go writes it: a package by its name, or by its path when two have the name.
func (j *judge) isWrittenLast(of types.Type, text string) bool {
	text = strings.TrimRight(text, " )")
	return slices.ContainsFunc([]func(*types.Package) string{(*types.Package).Name, func(pkg *types.Package) string { return strconv.Quote(pkg.Path()) }}, func(named func(*types.Package) string) bool {
		written := strings.TrimRight(types.TypeString(of, func(pkg *types.Package) string {
			if pkg.Path() == j.pkg.ImportPath {
				return ""
			}
			return named(pkg)
		}), " )")
		return text == written || strings.HasSuffix(text, " "+written) || strings.HasSuffix(text, "\t"+written)
	})
}

func byPlace(a, b types.Error) int { return cmp.Compare(a.Pos, b.Pos) }
