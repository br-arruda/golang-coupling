package analysis

import (
	"path"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// countTied counts, for each pair of files that would show a hidden coupling, the commits before or after which one of the two
// packages imported the other: at those the code showed the tie (ADR-005). Only these pairs are read, because the files of both
// packages have to be read at each of their commits. It gives the number of the pairs with a commit of which that is not known,
// because the repository lacks a file: such a commit stays as evidence.
func countTied(project *coupling.Project, history churn.History, past *past, together []pairOfFiles) (unknown int) {
	packages := &pastOfPackages{Past: history.Past(), tied: past.tied, declared: past.declared}
	defer packages.Close()
	for i, each := range together {
		if !balance.IsHidden(project, each.CoChange) {
			continue
		}
		isUnknown := false
		for _, commit := range history.Together(each.files) {
			answer := packages.areTiedAt(commit, placedIn(each.files.First, each.First), placedIn(each.files.Second, each.Second))
			if answer.isTied {
				together[i].Tied++
			}
			isUnknown = isUnknown || answer.isUnknown
		}
		if isUnknown {
			unknown++
		}
	}
	return unknown
}

// placed is a package of the project and its directory in the repository.
type placed struct {
	directory, importPath string
}

func placedIn(file string, pkg coupling.Package) placed {
	return placed{path.Dir(file), coupling.WrittenPath(pkg.ImportPath)}
}

// pastOfPackages is what the packages imported at the commits. Many commits have the same files, so each is parsed once.
type pastOfPackages struct {
	*churn.Past
	tied     map[tiedAt]answer
	declared map[churn.Version]declared
}

type tiedAt struct {
	commit     string
	one, other placed
}

// answer says whether two packages were tied. It is unknown when no file that was read shows the tie and one could not be read.
type answer struct{ isTied, isUnknown bool }

// declared is the package and the imports of a file.
type declared struct {
	pkg     string
	imports []string
}

func (p *pastOfPackages) areTiedAt(commit string, one, other placed) answer {
	at := tiedAt{commit, one, other}
	if known, ok := p.tied[at]; ok {
		return known
	}
	var found answer
	for _, state := range []churn.State{churn.After(commit), churn.Before(commit)} {
		for _, each := range [][2]placed{{one, other}, {other, one}} {
			isTied, isUnknown := p.imports(state, each[0], each[1])
			found.isTied = found.isTied || isTied
			found.isUnknown = found.isUnknown || isUnknown
		}
	}
	found.isUnknown = found.isUnknown && !found.isTied
	p.tied[at] = found
	return found
}

// imports says whether a file of the first package imported the second at a state of the files, by the import path that this
// one had there. Every Go file counts, a test, one that a tool wrote and one for another platform too, as each is of the
// package somewhere.
func (p *pastOfPackages) imports(state churn.State, from, to placed) (isTied, isUnknown bool) {
	files, err := p.Files(state, from.directory)
	if err != nil {
		return false, true
	}
	if len(files) == 0 {
		return false, false
	}
	importPath, isUnknown := p.importPathAt(state, to)
	for name, version := range files {
		if !strings.HasSuffix(name, ".go") || strings.HasPrefix(name, "_") || strings.HasPrefix(name, ".") {
			continue
		}
		file, err := p.declaredIn(version)
		if err != nil {
			isUnknown = true
			continue
		}
		if file.pkg != "main" && slices.Contains(file.imports, importPath) { // one of main is a program beside the package
			return !p.areOfTwins(state, from, to), false
		}
	}
	return false, isUnknown
}

// areOfTwins says whether two packages were of two modules with one path at a state: neither module was then what the other one imports
// by that path, which is its own.
func (p *pastOfPackages) areOfTwins(state churn.State, one, other placed) bool {
	first, firstIn, _ := p.moduleAt(state, one)
	second, secondIn, _ := p.moduleAt(state, other)
	return first != "" && first == second && firstIn != secondIn
}

// importPathAt is the one of a package at a state: the path of its module, by the nearest go.mod, may have been another. Where
// no go.mod tells, it is the one of today.
func (p *pastOfPackages) importPathAt(state churn.State, pkg placed) (importPath string, isUnknown bool) {
	module, in, isUnknown := p.moduleAt(state, pkg)
	if module == "" {
		return pkg.importPath, isUnknown
	}
	inside := pkg.directory
	if in != "." {
		inside = strings.TrimPrefix(strings.TrimPrefix(inside, in), "/")
	}
	return path.Join(module, inside), false
}

// moduleAt is the path of the module that has a package at a state, and the directory of it in the repository, empty when no go.mod tells.
func (p *pastOfPackages) moduleAt(state churn.State, pkg placed) (module, in string, isUnknown bool) {
	goMod, in, err := p.Nearest(state, pkg.directory, "go.mod")
	if err != nil {
		return "", "", true
	}
	if goMod == "" {
		return "", "", false
	}
	text, err := p.Text(goMod)
	if err != nil {
		return "", "", true
	}
	return discovery.ModulePathIn(text), in, false
}

// declaredIn gives nothing for a version that is no Go file.
func (p *pastOfPackages) declaredIn(version churn.Version) (declared, error) {
	if known, ok := p.declared[version]; ok {
		return known, nil
	}
	text, err := p.Text(version)
	if err != nil {
		return declared{}, err
	}
	var file declared
	file.pkg, file.imports, _ = source.ImportsIn(text)
	p.declared[version] = file
	return file, nil
}
