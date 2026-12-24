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
	// Uses are the references made inside the declaration, to other packages of the project or not. A part of a type has all
	// those of the type.
	Uses []Use
	// UsedBy are the references that other packages of the project make to what is declared.
	UsedBy []Use
}

// Use is a reference with the package at its other end.
type Use struct {
	Package   Package
	Reference Reference
}

// Trace follows a name in each package that declares it, by import path. The name may have a package in front, as a person
// reads it or by its import path, and a dot between the two: it is then of that package alone. The "./" may be left out when
// another "/" tells the package from a type: "store.New" is the part New of a type store.
func (p *Project) Trace(name string) []Trace {
	var traces []Trace
	for _, pkg := range p.Packages() {
		names := []string{name, p.inPackage(pkg, name)}
		for _, each := range p.declarations[pkg] {
			if slices.Contains(names, each.Name) {
				traces = append(traces, p.trace(pkg, each))
			}
		}
	}
	return traces
}

// inPackage is a name without the package in front of it, or empty when what is there is not this package.
func (p *Project) inPackage(pkg Package, name string) string {
	for _, front := range p.namesOf(pkg) {
		if inside, ok := strings.CutPrefix(name, front+"."); ok {
			return inside
		}
	}
	return ""
}

// namesOf are the ways to tell a package in front of a name.
func (p *Project) namesOf(pkg Package) []string {
	shown := p.DisplayName(pkg)
	names := []string{shown, pkg.ImportPath}
	if short := strings.TrimPrefix(shown, "./"); strings.Contains(short, "/") {
		names = append(names, short)
	}
	return names
}

func (p *Project) trace(pkg Package, declaration Declaration) Trace {
	trace := Trace{Package: pkg, Declaration: declaration}
	for tied, references := range p.references {
		for _, each := range references {
			if tied.source == pkg && each.isMadeIn(declaration) {
				trace.Uses = append(trace.Uses, Use{tied.target, each})
			}
			if tied.target == pkg && each.isTo(declaration) {
				trace.UsedBy = append(trace.UsedBy, Use{tied.source, each})
			}
		}
	}
	slices.SortFunc(trace.Uses, compareUses)
	slices.SortFunc(trace.UsedBy, compareUses)
	return trace
}

func compareUses(a, b Use) int {
	return cmp.Or(comparePackages(a.Package, b.Package), compareReferences(a.Reference, b.Reference))
}

func (r Reference) isMadeIn(declaration Declaration) bool {
	name := declaration.Name
	if declaration.IsPart {
		name = declaration.Owner()
	}
	return slices.Contains(strings.Split(r.In, ", "), name)
}

// isTo says whether a reference to the package of a declaration is to it. A field of a struct with no name has no type in
// front of its own, which may be that of another thing.
func (r Reference) isTo(declaration Declaration) bool {
	return r.Name == declaration.Name && r.Kind.isOfField() == (declaration.Kind == FieldDeclaration)
}

func (k Kind) isOfField() bool {
	return slices.Contains([]Kind{FieldRead, FieldWrite, FieldAddress, LiteralField}, k)
}

// Similar lists the declarations whose names contain a text, in any case of letters: those that have it as their own name,
// then those that have it in their own name, and then those that have it only in what is in front, each by name and package.
// In front is the type of a method or of a field and, when the text has a dot as "store.New" has, the package.
func (p *Project) Similar(text string) []Declared {
	text = strings.ToLower(text)
	var similar []Declared
	for _, pkg := range p.Packages() {
		fronts := []string{""}
		if strings.Contains(text, ".") {
			fronts = p.namesOf(pkg)
		}
		for _, each := range p.declarations[pkg] {
			if slices.ContainsFunc(fronts, func(front string) bool {
				return strings.Contains(strings.ToLower(front+"."+each.Name), text)
			}) {
				similar = append(similar, Declared{pkg, each})
			}
		}
	}
	slices.SortStableFunc(similar, func(a, b Declared) int {
		return cmp.Or(
			cmp.Compare(a.Declaration.farFrom(text), b.Declaration.farFrom(text)),
			cmp.Compare(a.Declaration.Name, b.Declaration.Name),
		)
	})
	return similar
}

// farFrom orders the declarations by how little their own names are like a text in lower case.
func (d Declaration) farFrom(text string) int {
	own := strings.ToLower(strings.TrimPrefix(d.Name, d.Owner()+"."))
	switch {
	case own == text:
		return 0
	case strings.Contains(own, text):
		return 1
	default:
		return 2
	}
}
