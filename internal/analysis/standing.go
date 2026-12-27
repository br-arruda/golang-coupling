package analysis

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// standing is what a package declares at a point of the history, which goes from today back. A commit tells only the files that it
// changed, and what one of them declares may be what a declaration of another stands for.
type standing struct {
	// module is the path that the module of the package has then.
	module string
	// files are the texts of the declarations of each file, by its path in the repository.
	files map[string]map[string]string
	// texts are the same, by the name of the declaration and then by the file.
	texts map[string]map[string]string
	// methods are the whole names of those that had each name, "Type.Method" for "Method".
	methods map[string]map[string]bool
	// words are the names in each text that was looked at.
	words map[string][]string
}

// standingToday reads the files that a package has, whether or not the analysis reads them. A file that cannot be read, or that has
// an error, declares nothing that is known.
func (p *past) standingToday(place, module string, files []string) *standing {
	now := &standing{
		module: module,
		files:  map[string]map[string]string{}, texts: map[string]map[string]string{}, methods: map[string]map[string]bool{}, words: map[string][]string{},
	}
	for _, file := range files {
		if about, err := os.Stat(file); err != nil || !about.Mode().IsRegular() {
			continue
		}
		seen, inside, _ := p.exporter.Exports(textOf(file))
		now.set(path.Join(place, filepath.Base(file)), joined(seen, inside))
	}
	return now
}

// filesByDirectory are the Go files of each directory that may declare what others use of it, those that are not read among them.
func filesByDirectory(found *discovery.Discovery) map[string][]string {
	files := map[string][]string{}
	add := func(file string) { files[filepath.Dir(file)] = append(files[filepath.Dir(file)], file) }
	for _, pkg := range slices.Concat(found.Packages, found.TestSupport) {
		for _, file := range pkg.Files {
			add(file.Path)
		}
	}
	for _, file := range found.LeftOut {
		if file.Reason == discovery.NotBuilt || file.Reason == discovery.BehindTag || file.Reason == discovery.Excluded {
			add(file.Path)
		}
	}
	return files
}

// set puts these declarations in the place of those that a file had.
func (s *standing) set(file string, declared map[string]string) {
	for name := range s.files[file] {
		delete(s.texts[name], file)
	}
	s.files[file] = declared
	for name, text := range declared {
		if s.texts[name] == nil {
			s.texts[name] = map[string]string{}
			if _, method, isMethod := strings.Cut(name, "."); isMethod {
				if s.methods[method] == nil {
					s.methods[method] = map[string]bool{}
				}
				s.methods[method][name] = true
			}
		}
		s.texts[name][file] = text
	}
}

// textsOf are those that a name has, more than one when files for different systems declare it.
func (s *standing) textsOf(name string) []string { return slices.Sorted(maps.Values(s.texts[name])) }

// reaches says whether a declaration has one of these names in its text, or in that of one that it names, and so on. It may say so
// of one that stands for none of them, as for a method of the same name.
func (s *standing) reaches(name string, names map[string]string) bool {
	seen := map[string]bool{name: true}
	for left := []string{name}; len(left) > 0; left = left[1:] {
		if _, isOne := names[left[0]]; isOne {
			return true
		}
		for _, text := range s.texts[left[0]] {
			for _, each := range s.namesIn(text) {
				if _, isOne := names[each]; !seen[each] && (isOne || len(s.texts[each]) > 0) {
					seen[each] = true
					left = append(left, each)
				}
			}
		}
	}
	return false
}

// namesIn are the words of a text, and the methods that have one of them as their name.
func (s *standing) namesIn(text string) []string {
	words, isKnown := s.words[text]
	if !isKnown {
		words = source.NamesIn(text)
		s.words[text] = words
	}
	names := words
	for _, word := range words {
		names = slices.AppendSeq(names, maps.Keys(s.methods[word]))
	}
	return names
}

// before goes back over a commit of the package, and gives those of the names that were something else to another package before
// it: the text of the declaration changed, or that of one that it stands for, and what the two make of it is not the same. One
// that the commit adds or takes away is used by nobody before or after it, but for a name of Go, which has another meaning without it. A version with an error of syntax tells nothing, and
// the file stays as it was in the one that is known.
func (s *standing) before(files []churn.FileChange, declaredIn func(churn.Version) map[string]string, used namesOfToday) []string {
	was, is := offer{}, offer{}
	for _, file := range files {
		before, after := declaredIn(file.Before), declaredIn(file.After)
		was.addAll(before)
		is.addAll(after)
		if after != nil {
			s.set(file.Path, after)
		}
	}
	changed := map[string]string{}
	for name := range was {
		if is[name] != nil && !was.hasAsIn(is, name) {
			changed[name] = name
		}
	}
	for _, name := range source.NamesOfGo() {
		if (was[name] == nil) != (is[name] == nil) {
			changed[name] = name
		}
	}
	after := map[string][]string{}
	if len(changed) > 0 {
		for name := range used {
			if isThere := (was[name] == nil) == (is[name] == nil); isThere && s.reaches(name, changed) {
				after[name] = source.Resolved(name, s.module, s.textsOf)
			}
		}
	}
	for _, file := range files {
		if before := declaredIn(file.Before); before != nil {
			s.set(file.Path, before)
		}
	}
	s.module = moduleBefore(s.module, was, is)
	var altered []string
	for name, now := range after {
		if !slices.Equal(now, source.Resolved(name, s.module, s.textsOf)) {
			altered = append(altered, used[name])
		}
	}
	return altered
}

// moduleBefore is the path that a module had before a commit, which is another one when what the files imported of a package of it
// by a name was at the same place of another path, and none of them imported anything by the path of now.
func moduleBefore(module string, was, is offer) string {
	older := ""
	for name, texts := range was {
		before := importsOf(texts)
		for _, importPath := range before {
			if _, isOfModule := source.BelowModule(importPath, module); isOfModule {
				return module
			}
		}
		for by, importPath := range importsOf(is[name]) {
			below, isOfModule := source.BelowModule(importPath, module)
			path, isThere := strings.CutSuffix(before[by], below)
			if isOfModule && below != "" && isThere && path != "" && (older == "" || path < older) {
				older = path
			}
		}
	}
	if older == "" {
		return module
	}
	return older
}

func importsOf(texts []string) map[string]string {
	all := map[string]string{}
	for _, text := range texts {
		maps.Copy(all, source.ImportsOf(text))
	}
	return all
}
