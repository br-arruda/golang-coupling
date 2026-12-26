package source

import (
	goversion "go/version"
	"path/filepath"
	"slices"
)

// language is the version of the language that the go.mod of a module asks for, as "go1.21", empty when it asks for none.
func (m Module) language() string {
	for _, words := range directives(m.goMod, "go") {
		if len(words) > 0 {
			return goversion.Lang("go" + words[0])
		}
	}
	return ""
}

// ownLanguage is the version of the language that this program knows, the one of the Go that built it.
func ownLanguage() string { return platform.ReleaseTags[len(platform.ReleaseTags)-1] }

// isForNewerGo says whether the module asks for a version of Go that this program does not know, whose rules may take what the ones here
// refuse, and which may have a name that this one lacks.
func (m Module) isForNewerGo() bool { return goversion.Compare(m.language(), ownLanguage()) > 0 }

// ForNewerGo are the absolute paths of the go.mod files of the project that ask for a version of Go that this program does not know.
func (d *Discovery) ForNewerGo() []string {
	var all []string
	for _, each := range d.Modules {
		if each.isForNewerGo() {
			all = append(all, filepath.Join(each.Dir, goModFile))
		}
	}
	slices.Sort(all)
	return all
}

// OwnGo is the version of Go that ForNewerGo compares with, as "Go 1.27".
func OwnGo() string { return "Go " + ownLanguage()[len("go"):] }
