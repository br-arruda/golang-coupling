package discovery

import (
	goversion "go/version"
	"path/filepath"
	"slices"
)

// languageIn is the version of the language that the text of a go.mod asks for, as "go1.21", empty when it asks for none.
func languageIn(goMod string) string {
	for _, words := range directives(goMod, "go") {
		if len(words) > 0 {
			return goversion.Lang("go" + words[0])
		}
	}
	return ""
}

// ownLanguage is the version of the language that this program knows, the one of the Go that built it.
func ownLanguage() string { return platform.ReleaseTags[len(platform.ReleaseTags)-1] }

// IsForNewerGo says whether the module asks for a version of Go that this program does not know, whose rules may take what the ones here
// refuse, and which may have a name that this one lacks.
func (m Module) IsForNewerGo() bool { return goversion.Compare(m.language, ownLanguage()) > 0 }

// Language is the version of the language by which the packages of the module are checked, empty where it asks for none and for one that
// IsForNewerGo: the check knows no later rules than its own, which it takes when it is told none.
func (m Module) Language() string {
	if m.IsForNewerGo() {
		return ""
	}
	return m.language
}

// ForNewerGo are the absolute paths of the go.mod files of the project that ask for a version of Go that this program does not know.
func (d *Discovery) ForNewerGo() []string {
	var all []string
	for _, each := range d.Modules {
		if each.IsForNewerGo() {
			all = append(all, filepath.Join(each.Dir, goModFile))
		}
	}
	slices.Sort(all)
	return all
}

// OwnGo is the version of Go that ForNewerGo compares with, as "Go 1.27".
func OwnGo() string { return "Go " + ownLanguage()[len("go"):] }
