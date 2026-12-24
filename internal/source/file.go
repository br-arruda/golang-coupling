package source

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
)

// File is a Go file to read.
type File struct {
	// Path is the absolute path of the file.
	Path string
	// Generated says that a tool wrote the file: it is read for what the others refer to, and is no source of couplings.
	Generated bool
}

// LeftOut is a Go file that is not read.
type LeftOut struct {
	// Path is the absolute path of the file.
	Path   string
	Reason Reason
}

// Reason is why a file is not read, in words for a report.
type Reason string

// The reasons, in the order in which they are tried: a file is told with the first that applies.
const (
	// OutsideModules is a file with no go.mod of the project at or above it, or whose nearest one declares no path.
	OutsideModules Reason = "in no module of the project"
	TestFile       Reason = "test file"
	// Excluded is a file that the rule of the caller leaves out.
	Excluded Reason = "excluded"
	// NotBuilt is a file that its name, its build constraint or its package clause leaves out of the build.
	NotBuilt Reason = "not built for the platform of the analysis"
	// Unreadable is a file that cannot be opened, or whose package clause cannot be read.
	Unreadable Reason = "package clause that cannot be read"
)

// platform is the one of the analysis, whatever the machine is, so that a project gives the same answer everywhere.
var platform = build.Context{
	GOOS:        "linux",
	GOARCH:      "amd64",
	CgoEnabled:  true,
	Compiler:    "gc",
	ReleaseTags: build.Default.ReleaseTags, // those of the Go that built this program
}

// Platform is the one that decides which files build, as a report shows it: "linux/amd64 with cgo".
func Platform() string {
	cgo := map[bool]string{true: "with cgo", false: "without cgo"}
	return platform.GOOS + "/" + platform.GOARCH + " " + cgo[platform.CgoEnabled]
}

// notAPackage is the name that go/build keeps for a file that only documents a directory.
const notAPackage = "documentation"

// readFile reads a Go file up to its package clause, or gives the reason why it is left out.
func readFile(directory, name string, excludes func(file string) bool) (*ast.File, Reason) {
	file := filepath.Join(directory, name)
	if strings.HasSuffix(name, "_test.go") {
		return nil, TestFile
	}
	if excludes(file) {
		return nil, Excluded
	}
	builds, err := platform.MatchFile(directory, name)
	if !builds && err == nil {
		return nil, NotBuilt
	}
	// After an error of MatchFile, the clause tells a file that cannot be read from one with a wrong constraint.
	clause, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return nil, Unreadable
	}
	if !builds || clause.Name.Name == notAPackage {
		return nil, NotBuilt
	}
	return clause, ""
}
