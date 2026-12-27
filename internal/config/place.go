package config

import (
	"path/filepath"
	"slices"
)

// place is the file that was read and the directory that is analyzed, both as absolute paths. The patterns of the file start at
// its directory.
type place struct{ analyzed, file string }

// File is the absolute path of the file that was read, or empty when there was none to read.
func (p place) File() string { return p.file }

// selectsNone says whether a pattern that starts inside the analyzed directory selects none of these names.
func (p place) selectsNone(pattern Pattern, names []string) bool {
	return p.StartsIn(p.analyzed, pattern) && !slices.ContainsFunc(names, patterns{pattern.Pattern}.selects)
}

func (p place) namesOf(paths []string) []string {
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = p.nameOf(path)
	}
	return names
}

// StartsIn says whether what comes before the first wildcard of a pattern is in a directory, given as an absolute path.
func (p place) StartsIn(directory string, pattern Pattern) bool {
	start := filepath.FromSlash(fixedStart(pattern.Pattern))
	if !filepath.IsAbs(start) {
		start = filepath.Join(filepath.Dir(p.file), start)
	}
	relative, err := filepath.Rel(directory, start)
	return err == nil && filepath.IsLocal(relative)
}

// nameOf is what the patterns see of an absolute path: with "/", the path from the directory of the file, which starts with ".."
// outside that directory. It is empty for what cannot be reached from there, as another volume of Windows. Outside the directory
// it has the names of the directories on the way, so patterns.selects keeps the wildcards from standing for them.
func (p place) nameOf(path string) string {
	relative, err := filepath.Rel(filepath.Dir(p.file), path)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(relative)
}
