package source

import (
	"bytes"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/regular"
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
	if pkg.mistakes == 0 && !mayDeclareAny(pkg.tests, names) {
		return // most of the names are of packages from outside, whose names nothing here tells, and no file is parsed for them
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

// mayDeclareAny says without parsing them whether some file may declare one of these names at its top level. It is false only where none does:
// such a name is outside of braces and of any parentheses but those of a group, and has no dot after it, as the one of a package has.
func mayDeclareAny(files []string, names map[string]bool) bool {
	return len(names) > 0 && slices.ContainsFunc(files, func(file string) bool {
		text, err := regular.Read(file)
		return err != nil || hasAtTop(outsideBraces(text), names)
	})
}

func hasAtTop(text []byte, names map[string]bool) bool {
	var words scanner.Scanner
	words.Init(token.NewFileSet().AddFile("", -1, len(text)), text, func(token.Position, string) {}, 0) // what is wrong in it, its parser tells
	within, before, isOne := 0, token.EOF, false
	for {
		_, word, written := words.Scan()
		if isOne && word != token.PERIOD {
			return true
		}
		isGroup := before == token.VAR || before == token.CONST || before == token.TYPE
		switch {
		case word == token.EOF:
			return false
		case word == token.LPAREN && (within > 0 || !isGroup):
			within++
		case word == token.RPAREN && within > 0:
			within--
		}
		isOne = word == token.IDENT && within == 0 && before != token.PACKAGE && names[written]
		before = word
	}
}

// outsideBraces is the text of a file without what is in its braces, most of which are the bodies of functions.
func outsideBraces(text []byte) []byte {
	var left []byte
	depth, from := 0, 0
	for at := 0; at < len(text); at++ {
		switch text[at] {
		case '{':
			if depth++; depth == 1 {
				left = append(left, text[from:at+1]...)
			}
		case '}':
			if depth--; depth == 0 {
				from = at
			}
		case '"', '\'', '`':
			at = endOfQuoted(text, at)
		case '/':
			at = endOfComment(text, at)
		}
	}
	if depth > 0 {
		return left
	}
	return append(left, text[from:]...)
}

// endOfQuoted is where what is in quotes from here ends.
func endOfQuoted(text []byte, at int) int {
	for end := at + 1; end < len(text); end++ {
		switch {
		case text[end] == text[at]:
			return end
		case text[end] == '\\' && text[at] != '`':
			end++
		}
	}
	return len(text)
}

// endOfComment is where the comment that starts here ends, and this place where none does.
func endOfComment(text []byte, at int) int {
	end := ""
	switch {
	case bytes.HasPrefix(text[at:], []byte("//")):
		end = "\n"
	case bytes.HasPrefix(text[at:], []byte("/*")):
		end = "*/"
	default:
		return at
	}
	const start = len("//")
	length := bytes.Index(text[at+start:], []byte(end))
	if length < 0 {
		return len(text)
	}
	return at + start + length + len(end) - 1
}

// undeclared are the names that stand alone or before a dot and that no file of the package, read or not, declares, nor maybe an import with a dot.
func (j *judge) undeclared() map[string]bool {
	names := map[string]bool{}
	for _, each := range j.errors {
		name, isOne := strings.CutPrefix(each.Msg, "undefined: ")
		if isOne && !strings.Contains(name, ".") && !names[name] && !j.mayBeInFileNotRead(&ast.Ident{NamePos: each.Pos, Name: name}) {
			names[name] = true
		}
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
