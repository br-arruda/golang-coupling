package balance

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Outside is what the packages of a project use outside it. Nothing in it is an issue: a module that many packages use is
// most often used so by design.
type Outside struct {
	// Modules come from the one that the most packages use, and then by path.
	Modules []OutsideModule
	// StandardPackages is how many packages of the standard library the project uses, and StandardUsers how many of its
	// packages use one.
	StandardPackages, StandardUsers int
	// NotRead is how many packages of the modules of the project itself were used and not read. They are in no list.
	NotRead int
}

// OutsideModule is a module outside the project that its packages use.
type OutsideModule struct {
	// Path is the one of the module or, when nobody requires one that explains it, an import path.
	Path string
	// Required are the requirements that the packages use it by, in the order of their versions. There is none when the module is not known.
	Required []coupling.Requirement
	// Users are the packages of the project that refer to it, by import path.
	Users []coupling.Package
	// Uses is what each of them relies on the module by, in the same order.
	Uses []OutsideUse
	// References is how many they make.
	References int
	// Strength is the one of most of the references, the stronger one on a tie.
	Strength coupling.Strength
}

// OutsideUse is all the references that a package of the project makes to a module.
type OutsideUse struct {
	User coupling.Package
	// Strength is the strongest of them, as it is of a coupling.
	Strength   coupling.Strength
	References int
}

// References is how many the packages of the project make to the modules.
func (o Outside) References() int {
	total := 0
	for _, each := range o.Modules {
		total += each.References
	}
	return total
}

// Requirer is what the project requires of the module that has an import path, which this package uses: empty when nothing
// explains the import path, and own when it is of the project itself.
type Requirer func(from coupling.Package, importPath string) (required coupling.Requirement, own bool)

// OutsideOf counts what the packages of a project use outside it.
func OutsideOf(project *coupling.Project, requires Requirer) Outside {
	modules := map[string]*usage{}
	standard, notRead := newUsage(), newUsage()
	for _, c := range project.Couplings() {
		if c.Internal() {
			continue
		}
		required, own := requires(c.Source, c.Target.ImportPath)
		switch path := cmp.Or(required.Path, c.Target.ImportPath); {
		case own:
			notRead.add(c, required)
		case required.Path == "" && isStandard(path):
			standard.add(c, required)
		default:
			if modules[path] == nil {
				modules[path] = newUsage()
			}
			modules[path].add(c, required)
		}
	}
	return Outside{
		Modules: byBreadth(modules), StandardPackages: len(standard.targets), StandardUsers: len(standard.users),
		NotRead: len(notRead.targets),
	}
}

// isStandard says whether an import path is of the standard library, whose first element has no dot.
func isStandard(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

// usage gathers the couplings to one thing outside the project.
type usage struct {
	users      map[coupling.Package]*OutsideUse
	targets    map[coupling.Package]bool
	required   map[coupling.Requirement]bool
	references map[coupling.Strength]int
}

func newUsage() *usage {
	return &usage{map[coupling.Package]*OutsideUse{}, map[coupling.Package]bool{}, map[coupling.Requirement]bool{}, map[coupling.Strength]int{}}
}

func (u *usage) add(c coupling.Coupling, required coupling.Requirement) {
	if u.users[c.Source] == nil {
		u.users[c.Source] = &OutsideUse{User: c.Source}
	}
	of := u.users[c.Source]
	of.References += len(c.References)
	if c.Strength.Value() > of.Strength.Value() {
		of.Strength = c.Strength
	}
	u.targets[c.Target] = true
	if required.Path != "" {
		u.required[required] = true
	}
	for _, each := range c.References {
		u.references[each.Kind.Strength()]++
	}
}

func byBreadth(modules map[string]*usage) []OutsideModule {
	var all []OutsideModule
	for path, used := range modules {
		all = append(all, used.module(path))
	}
	slices.SortFunc(all, func(a, b OutsideModule) int {
		return cmp.Or(cmp.Compare(len(b.Users), len(a.Users)), cmp.Compare(a.Path, b.Path))
	})
	return all
}

func (u *usage) module(path string) OutsideModule {
	module := OutsideModule{
		Path: path,
		Required: slices.SortedFunc(maps.Keys(u.required), func(a, b coupling.Requirement) int {
			return cmp.Or(compareVersions(a.Version, b.Version), falseFirst(a.Replaced, b.Replaced))
		}),
		Users: slices.SortedFunc(maps.Keys(u.users), func(a, b coupling.Package) int { return cmp.Compare(a.ImportPath, b.ImportPath) }),
	}
	for _, user := range module.Users {
		module.Uses = append(module.Uses, *u.users[user])
	}
	for strength, count := range u.references {
		module.References += count
		if most := u.references[module.Strength]; count > most || count == most && strength.Value() > module.Strength.Value() {
			module.Strength = strength
		}
	}
	return module
}
