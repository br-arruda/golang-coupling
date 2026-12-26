package coupling

import (
	"cmp"
	"slices"
	"strings"
)

// Declared is a declaration with the package that makes it.
type Declared struct {
	Package     Package
	Declaration Declaration
}

// Trace is what crosses packages through one declaration. Its lists are by package, file and line.
type Trace struct {
	Package     Package
	Declaration Declaration
	// Uses are the references made inside the declaration, to other packages of the project or not. A part of one has all
	// those of the whole.
	Uses []Use
	// UsedBy are the references that other packages of the project make to what is declared.
	UsedBy []Use
}

// Use is a reference with the package at its other end.
type Use struct {
	Package   Package
	Reference Reference
}

// Trace follows a name in each package that declares it, by import path. What is in front of a dot may be a type or a
// package, as Named takes it, so "store.New" is the part New of a type store in any package, and also the New of each package
// that is named store.
func (p *Project) Trace(name string) []Trace {
	inside := p.insidePackages(name)
	var traces []Trace
	for _, pkg := range p.Packages() {
		names := append(inside[pkg], name)
		for _, each := range p.declarations[pkg] {
			if slices.Contains(names, each.Name) {
				traces = append(traces, p.trace(pkg, each))
			}
		}
	}
	return traces
}

// insidePackages has, for each package that may be in front of a name, what comes after it. A package may have dots in its
// own name, so each dot is tried as the end of one.
func (p *Project) insidePackages(name string) map[Package][]string {
	inside := map[Package][]string{}
	for at, letter := range name {
		if letter != '.' || at == 0 {
			continue
		}
		for _, pkg := range p.Named(name[:at]) {
			inside[pkg] = append(inside[pkg], name[at+1:])
		}
	}
	return inside
}

func (p *Project) trace(pkg Package, declaration Declaration) Trace {
	trace, whole := Trace{Package: pkg, Declaration: declaration}, declaration.Whole()
	for tied, references := range p.references {
		for _, each := range references {
			if tied.source == pkg && slices.Contains(strings.Split(each.In, ", "), whole) {
				trace.Uses = append(trace.Uses, Use{tied.target, each})
			}
			if tied.target == pkg && each.Name == declaration.Name {
				trace.UsedBy = append(trace.UsedBy, Use{tied.source, each})
			}
		}
	}
	slices.SortFunc(trace.Uses, compareUses)
	slices.SortFunc(trace.UsedBy, compareUses)
	return trace
}

// UsesOf lists the references that other packages of the project make to a name of a package and to its parts, which are the
// names that start with it and a ".", by package, file and line. The package may be one that the project does not have.
func (p *Project) UsesOf(pkg Package, name string) []Use {
	var uses []Use
	for tied, references := range p.references {
		if tied.target != pkg {
			continue
		}
		for _, each := range references {
			if each.Name == name || strings.HasPrefix(each.Name, name+".") {
				uses = append(uses, Use{tied.source, each})
			}
		}
	}
	slices.SortFunc(uses, compareUses)
	return uses
}

// UsesByName are the references that other packages of the project make to a package, by the name that each uses and in no order.
func (p *Project) UsesByName(pkg Package) map[string][]Use {
	uses := map[string][]Use{}
	for tied, references := range p.references {
		if tied.target != pkg {
			continue
		}
		for _, each := range references {
			uses[each.Name] = append(uses[each.Name], Use{tied.source, each})
		}
	}
	return uses
}

func compareUses(a, b Use) int {
	return cmp.Or(comparePackages(a.Package, b.Package), compareReferences(a.Reference, b.Reference))
}

// Similar lists the declarations whose names contain a text, in any case of letters: those that have it as their own name,
// then those that have it in their own name, and then those that have it only in what is in front, each by name and package.
// In front is the type of a method or of a field and, when the text has a dot as "store.New" has, the package. When no name
// contains the text, they are the ones that withLastPartOf gives.
func (p *Project) Similar(text string) []Declared {
	text = strings.ToLower(text)
	var similar []Declared
	for _, pkg := range p.Packages() {
		fronts := []string{""}
		if strings.Contains(text, ".") {
			fronts = []string{p.DisplayName(pkg), pkg.ImportPath, WrittenPath(pkg.ImportPath)}
		}
		for _, each := range p.declarations[pkg] {
			if slices.ContainsFunc(fronts, func(front string) bool {
				return strings.Contains(strings.ToLower(front+"."+each.Name), text)
			}) {
				similar = append(similar, Declared{pkg, each})
			}
		}
	}
	if len(similar) == 0 {
		return p.withLastPartOf(text)
	}
	slices.SortStableFunc(similar, func(a, b Declared) int {
		return cmp.Or(
			cmp.Compare(a.Declaration.farFrom(text), b.Declaration.farFrom(text)),
			cmp.Compare(a.Declaration.Name, b.Declaration.Name),
		)
	})
	return similar
}

// withLastPartOf lists the declarations whose own name is what a name in lower case has after its last dot, for one that has
// a level too few or a wrong one in front: those inside what it names there come first, and then each by name and package.
func (p *Project) withLastPartOf(name string) []Declared {
	parts := strings.Split(name, ".")
	front, own := parts[:len(parts)-1], parts[len(parts)-1]
	var inside, others []Declared
	for _, pkg := range p.Packages() {
		for _, each := range p.declarations[pkg] {
			top, _, _ := strings.Cut(strings.ToLower(each.Name), ".")
			switch {
			case each.farFrom(own) != 0:
			case slices.Contains(front, top):
				inside = append(inside, Declared{pkg, each})
			default:
				others = append(others, Declared{pkg, each})
			}
		}
	}
	byName := func(a, b Declared) int { return cmp.Compare(a.Declaration.Name, b.Declaration.Name) }
	slices.SortStableFunc(inside, byName)
	slices.SortStableFunc(others, byName)
	return append(inside, others...)
}

// farFrom orders the declarations by how little their own names are like a text in lower case.
func (d Declaration) farFrom(text string) int {
	own := strings.ToLower(d.Name[strings.LastIndex(d.Name, ".")+1:])
	switch {
	case own == text:
		return 0
	case strings.Contains(own, text):
		return 1
	default:
		return 2
	}
}
