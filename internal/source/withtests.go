package source

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"slices"
)

// Go builds the test files of a package with it for "go vet" and "go test", so code that only the tests use may use what these files declare,
// though "go build" refuses it. Whether they take it is known only by a check of the package with those files, as they do it.

// needing is a package with errors that its test files may explain, and the names that nothing in it declares and that they do.
type needing struct {
	*judge
	files []string
	names map[string]bool
}

// keepNeeding keeps a package for settleNeeding when its test files may explain what is wrong in it. The number of its errors of types is of the
// package without them.
func (r *reader) keepNeeding(pkg *unit, checked checked) {
	if len(checked.errors) == 0 || pkg.Module.isForNewerGo() || !pkg.isKnownByNames() || pkg.isManyPrograms {
		return // of many programs each is run by its file, and no test is with it
	}
	j := &judge{reader: r, pkg: pkg, checked: checked, ofErrors: true}
	names := j.undeclared()
	if len(names) == 0 && pkg.mistakes == 0 {
		return
	}
	files, areKnown := pkg.testsBuilt()
	tests := declaredIn(files, pkg.Name)
	for name := range names {
		if len(tests.names[name]) == 0 {
			delete(names, name)
		}
	}
	if len(names) > 0 {
		pkg.mistakes = max(1, pkg.mistakes) // also where an import with no known name could be the one that gives it
	}
	isOne := len(names) > 0 || pkg.mistakes > 0 && len(tests.methods) > 0
	if isOne && areKnown && !tests.isUnknown { // no command of Go takes a package with a test that does not parse
		r.needing = append(r.needing, needing{j, files, names})
	}
}

// testsBuilt are the test files of the directory that Go builds for the platform with no tag, and whether it can tell that of all of them.
func (p *unit) testsBuilt() (files []string, areKnown bool) {
	areKnown = true
	for _, file := range p.tests {
		isBuilt, err := platform.MatchFile(filepath.Dir(file), filepath.Base(file))
		areKnown = areKnown && err == nil
		if isBuilt {
			files = append(files, file)
		}
	}
	return files, areKnown
}

// undeclared are the names that stand alone or before a dot and that no file of the package, read or not, declares, nor maybe an import with a dot.
func (j *judge) undeclared() map[string]bool {
	names := map[string]bool{}
	for _, file := range j.files {
		ast.Inspect(file.tree, func(node ast.Node) bool {
			if name, ok := node.(*ast.Ident); ok && !names[name.Name] && j.isUndefined(name) && !j.mayBeInFileNotRead(name) {
				names[name.Name] = true
			}
			return true
		})
	}
	return names
}

func (j *judge) isUndefined(name *ast.Ident) bool {
	return slices.ContainsFunc(j.errorsIn(name), func(each types.Error) bool { return isUndefined(each.Msg, name) })
}

// settleNeeding checks each of these packages with its test files, once all are read. One in which nothing is wrong then has no error of types
// of its own, and needs its tests.
func (r *reader) settleNeeding() {
	for _, each := range r.needing {
		if !each.hasLostImport() && each.isSoundWithTests() {
			each.pkg.mistakes, each.pkg.needsTests = 0, true
		}
	}
}

// hasLostImport says whether one of the names is used as a package of the project is, one with that name, or that another file of the package
// imports by it, which declares what follows the dot. Its import is then what the file lacks, whatever a test calls by the same name.
func (n needing) hasLostImport() bool {
	isLost := false
	for _, file := range n.judge.files {
		ast.Inspect(file.tree, func(node ast.Node) bool {
			selector, isSelector := node.(*ast.SelectorExpr)
			if !isSelector {
				return !isLost
			}
			name, isName := selector.X.(*ast.Ident)
			isLost = isLost || isName && n.names[name.Name] && n.isUndefined(name) && slices.ContainsFunc(n.packagesNamed(name.Name), func(each *unit) bool {
				return each.types != nil && each.types.Scope().Lookup(selector.Sel.Name) != nil || each.elsewhere.declares(selector.Sel.Name)
			})
			return !isLost
		})
	}
	return isLost
}

func (n needing) packagesNamed(name string) []*unit {
	found := slices.DeleteFunc(slices.Clone(n.all), func(each *unit) bool { return each == n.pkg || each.Name != name })
	for _, file := range n.judge.files {
		for _, each := range n.importsOf(file.tree, n.pkg) {
			if pkg := n.byPath[each.path]; pkg != nil && each.name == name {
				found = append(found, pkg)
			}
		}
	}
	return found
}

func (n needing) isSoundWithTests() bool {
	before := n.lacksSome
	defer func() { n.lacksSome = before }() // the tests are no part of what is read
	with, notRead := *n.pkg, *n.pkg.elsewhere
	with.isWithTests, with.elsewhere, with.mistakes, with.Files = true, &notRead, 0, slices.Clone(n.pkg.Files)
	for _, file := range n.files {
		if isOf(file, func(name string) bool { return name == n.pkg.Name }) {
			with.Files = append(with.Files, File{Path: file})
		}
	}
	checked := n.check(&with)
	(&judge{reader: n.reader, pkg: &with, checked: checked}).keepUnsure()
	n.findDoubtful(&with, checked)
	return with.isKnownByNames() && n.countMistakes(&with, checked) == 0
}
