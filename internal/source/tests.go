package source

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Tested is a directory of the project with test files. It may have no other Go file, and is then no package to read.
type Tested struct {
	ImportPath string
	// Dir is the absolute path of the directory.
	Dir    string
	Module Module
	// OutOfWorkspace says that the nearest go.work does not use the module, so that the go command refuses its packages there.
	OutOfWorkspace bool
	// Files are its test files by name, those of its "_test" twin too.
	Files []TestedFile
}

// TestedFile is a test file.
type TestedFile struct {
	// Path is the absolute path of the file.
	Path string
	// Builds says that it is built for the platform of the analysis with no tag.
	Builds bool
	// Imports are the import paths that it writes, none when it cannot be parsed.
	Imports []string
}

// Tests are the directories with test files, in the order of the directories. Nothing of an analysis needs them: they are
// read when they are asked for. A directory with more than one package, which Go cannot test, is not there.
func (d *Discovery) Tests() []Tested {
	var all []Tested
	isOut := map[Module]bool{}
	for home, module := range d.modules {
		isOut[module] = d.isOutOfWorkspace(module, home)
	}
	for _, each := range d.directories {
		module, isInModule := d.modules[each.home]
		if !isInModule || slices.ContainsFunc(d.Mixed, func(mixed Mixed) bool { return mixed.Dir == each.path }) {
			continue
		}
		found := Tested{ImportPath: module.importPathOf(each.path), Dir: each.path, Module: module, OutOfWorkspace: isOut[module]}
		for _, name := range each.files {
			if strings.HasSuffix(name, testSuffix) {
				found.Files = append(found.Files, testedFile(each.path, name))
			}
		}
		if len(found.Files) > 0 {
			all = append(all, found)
		}
	}
	return all
}

func testedFile(directory, name string) TestedFile {
	builds, err := platform.MatchFile(directory, name)
	file := TestedFile{Path: filepath.Join(directory, name), Builds: builds && err == nil}
	tree, err := parser.ParseFile(token.NewFileSet(), file.Path, nil, parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil {
		return file
	}
	for _, each := range tree.Imports {
		if importPath, err := strconv.Unquote(each.Path.Value); err == nil {
			file.Imports = append(file.Imports, importPath)
		}
	}
	return file
}
