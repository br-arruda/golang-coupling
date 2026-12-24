package output

import (
	"io"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// DependenciesJSON is what the project uses outside it for a program, with every package that uses each module.
type DependenciesJSON struct {
	Dependencies
	// Version is the one of the tool.
	Version string
}

type dependenciesDocument struct {
	SchemaVersion   int              `json:"schema_version"`
	AnalyzerVersion string           `json:"analyzer_version"`
	Outside         outsideDocument  `json:"external_dependencies"`
	Manifest        manifestDocument `json:"analysis_manifest"`
}

// outsideDocument is the same in the document of the whole analysis. A breadth is a number of packages of the project.
type outsideDocument struct {
	Modules    int              `json:"total_modules"`
	References int              `json:"total_references"`
	Standard   standardDocument `json:"standard_library"`
	// NotRead is how many packages of the project itself were used and not read. They are in no list.
	NotRead      int              `json:"own_packages_not_read"`
	Dependencies []moduleDocument `json:"dependencies"`
}

type standardDocument struct {
	Packages int `json:"packages_used"`
	Breadth  int `json:"breadth"`
}

// moduleDocument has no version when no go.mod of the project tells the module of what is imported. The import path is then
// in place of the one of the module.
type moduleDocument struct {
	Path     string            `json:"module"`
	Versions []versionDocument `json:"versions,omitempty"`
	Breadth  int               `json:"breadth"`
	// Percentage is over the packages of the project.
	Percentage rounded           `json:"percentage"`
	References int               `json:"total_references"`
	Strength   coupling.Strength `json:"dominant_strength"`
	Users      []string          `json:"source_packages"`
}

type versionDocument struct {
	Version  string `json:"version"`
	Replaced bool   `json:"is_replaced"`
}

// Write writes the document at once, indented and with a line break at the end.
func (d DependenciesJSON) Write(w io.Writer) error {
	return writeIndented(w, dependenciesDocument{
		SchemaVersion:   schemaVersion,
		AnalyzerVersion: d.Version,
		Outside:         outsideOf(d.Outside, len(d.Project.Packages())),
		Manifest:        manifestOf(d.Manifest.OfReading()),
	})
}

// outsideOf tells what a project of this many packages uses outside it.
func outsideOf(outside balance.Outside, packages int) outsideDocument {
	return outsideDocument{
		Modules:    len(outside.Modules),
		References: outside.References(),
		Standard:   standardDocument{Packages: outside.StandardPackages, Breadth: outside.StandardUsers},
		NotRead:    outside.NotRead,
		Dependencies: listOf(outside.Modules, func(module balance.OutsideModule) moduleDocument {
			return moduleDocument{
				Path: module.Path,
				Versions: listOf(module.Required, func(each coupling.Requirement) versionDocument {
					return versionDocument{Version: each.Version, Replaced: each.Replaced}
				}),
				Breadth:    len(module.Users),
				Percentage: rounded(float64(len(module.Users)) / float64(packages) * 100),
				References: module.References,
				Strength:   module.Strength,
				Users:      listOf(module.Users, func(pkg coupling.Package) string { return pkg.ImportPath }),
			}
		}),
	}
}
