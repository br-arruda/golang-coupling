package discovery

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

// IsWholeIn says whether to read the copy of a repository below this directory, where another one stands for the analyzed one, would be to
// read this project again: it has each file on which the reading depends, and each that it has is as it is here. It reads the texts of
// the files, and asks git nothing: a link leads to what no name of it tells, and git may be told to look at no change of a file.
//
// The copy lacks the directories with nothing to read. Whether one is there matters in one case, the major version in an import path,
// and what is there twice, behind a link to a directory or in a repository of its own, is as nowhere: both are answered by no.
func (d *Discovery) IsWholeIn(copied, analyzed string) bool {
	if len(d.Closed) > 0 || slices.ContainsFunc(d.directories, func(each directory) bool { return each.repository != "" && len(each.files) > 0 }) {
		return false
	}
	isThere := func(path string) bool {
		_, err := os.Lstat(filepath.Join(analyzed, d.fromAnalyzed(path)))
		return err == nil
	}
	for _, file := range d.toRead() {
		if !isThere(file) {
			return false
		}
	}
	for _, module := range d.modules {
		if slices.ContainsFunc(versionsIn(module.Dir), func(version string) bool { return !isThere(version) }) {
			return false
		}
	}
	return d.hasAllOf(copied, analyzed)
}

// versionsIn are the directories of a module with the name of a major version, which isOfAnotherVersion asks for: also one that the search
// does not go into, as behind a link, or beside the analyzed directory.
func versionsIn(module string) []string {
	entries, _ := os.ReadDir(module) // where it cannot be read, the search has told it
	var all []string
	for _, each := range entries {
		if path := filepath.Join(module, each.Name()); isMajorVersion(each.Name()) && isDirectory(path) {
			all = append(all, path)
		}
	}
	return all
}

// toRead are the absolute paths of the files that the search found, those that it left out too. Nothing is read of a module with which the
// project is not built.
func (d *Discovery) toRead() []string {
	files := slices.Clone(d.Inputs)
	for _, each := range d.LeftOut {
		files = append(files, each.Path)
	}
	return files
}

// fromAnalyzed is the way to a path from the analyzed directory, as the system writes it.
func (d *Discovery) fromAnalyzed(path string) string {
	inside, err := filepath.Rel(d.Root, path)
	if err != nil {
		return path
	}
	return inside
}

// hasAllOf says whether each file of the copy is here, at the same place and with the same text.
func (d *Discovery) hasAllOf(copied, analyzed string) bool {
	isBehindLink := map[string]bool{} // by the directory
	err := filepath.WalkDir(copied, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() == repositoryMark {
			return err
		}
		inside, err := filepath.Rel(analyzed, path)
		if err != nil {
			return err
		}
		here := filepath.Join(d.Root, inside)
		directory := filepath.Dir(here)
		if _, isKnown := isBehindLink[directory]; !isKnown {
			resolved, err := filepath.EvalSymlinks(directory)
			isBehindLink[directory] = err != nil || resolved != directory
		}
		if isBehindLink[directory] {
			return errOther
		}
		is, notHere := regular.Read(here)
		was, notThere := regular.Read(path)
		if notHere != nil || notThere != nil || !IsSameText(is, was) {
			return errOther
		}
		return nil
	})
	return err == nil
}

// IsSameText says whether two texts are the same but for how their lines end, which git may convert in a checkout, and which it does by
// default on Windows. Go reads no such difference, not even in a string of many lines.
func IsSameText(one, other []byte) bool {
	withOneEnd := func(text []byte) []byte { return bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n")) }
	return bytes.Equal(one, other) || bytes.Equal(withOneEnd(one), withOneEnd(other))
}

// errOther ends a search at the first file that is not the same.
var errOther = errors.New("a file is not the same")
