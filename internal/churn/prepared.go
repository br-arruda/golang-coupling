package churn

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/regular"
)

// Prepared is what a directory, which a project prepared to stand for a revision, has of it, by the paths from its root with "/".
type Prepared struct {
	// Files are all of those that the revision has, also of the submodules that are there.
	Files map[string]bool
	// Missing are those that are not there, but for what a sparse checkout of the repository leaves out, and Changed those that are
	// not as git has them. What only a checkout writes otherwise, as other ends of lines, is no change.
	Missing, Changed []string
	// LacksBySparse says that one is missing because the checkout in the directory is sparse itself.
	LacksBySparse bool
	// MayDiffer are those that go through a filter of git, so that only the filter, which is not started, would tell.
	MayDiffer []string
	// Submodules are those that are there, and Lacking those that are not, but for what is in one that is not.
	Submodules, Lacking []string
	// otherwise are the files that are taken for those of the revision and do not have the same bytes: MayDiffer, and what only a
	// checkout writes so. What Git LFS gives is none, as its checksum is of the revision.
	otherwise map[string]blob
}

// blob is a content in a repository.
type blob struct {
	of     Revision
	object string
}

// Committed gives the content that git has of those of these files of the revision which the directory has with other bytes.
func (p Prepared) Committed(files []string) (map[string][]byte, error) {
	asked := map[Revision][]entry{}
	for _, file := range files {
		if has, ok := p.otherwise[file]; ok {
			asked[has.of] = append(asked[has.of], entry{has.object, file})
		}
	}
	committed := map[string][]byte{}
	for of, entries := range asked {
		contents, err := of.contentsOf(entries, "files to read")
		if err != nil {
			return nil, err
		}
		for i, each := range entries {
			committed[each.path] = []byte(contents[i])
		}
	}
	return committed, nil
}

// PreparedIn compares a directory, given by its absolute path, with the revision. It reads every file there, as what an index says of
// them may have been set by hand, and writes nothing.
func (r Revision) PreparedIn(directory string) (Prepared, error) {
	as, err := checkoutOf(r.Root)
	if err != nil {
		return Prepared{}, err
	}
	found, err := r.preparedIn(directory, r.Root, as)
	if err == nil && len(found.Missing) > 0 && isMarked(directory) {
		if there, err := checkoutOf(directory); err == nil { // it only tells more of what is missing
			leftOut, err := there.leavesOut(found.Missing)
			found.LacksBySparse = err == nil && slices.ContainsFunc(found.Missing, func(file string) bool { return leftOut[file] })
		}
	}
	return found, err
}

// isMarked says whether a directory has the mark of a repository.
func isMarked(directory string) bool {
	_, err := os.Lstat(filepath.Join(directory, ".git"))
	return err == nil
}

// preparedIn is PreparedIn for a revision of a repository that may be a submodule in that directory. The checkout is the one that is compared
// with it, empty for none, and says which files go through a filter: the directory would excuse itself.
func (r Revision) preparedIn(directory, checkout string, as writing) (Prepared, error) {
	listed, err := r.listed()
	if err != nil {
		return Prepared{}, err
	}
	leftOut, err := as.leavesOut(pathsOf(listed))
	if err != nil {
		return Prepared{}, err
	}
	found := Prepared{Files: map[string]bool{}, otherwise: map[string]blob{}}
	var links, files []entry
	for _, each := range listed {
		place := filepath.Join(directory, filepath.FromSlash(each.path))
		if each.kind == ofSubmodule {
			if err := found.addSubmodule(each.entry, place, checkout); err != nil {
				return Prepared{}, err
			}
			continue
		}
		found.Files[each.path] = true
		info, err := os.Lstat(place)
		switch {
		case err != nil && !isAbsent(err):
			return Prepared{}, err
		case err != nil:
			if !leftOut[each.path] {
				found.Missing = append(found.Missing, each.path)
			}
		case info.Mode().IsRegular():
			files = append(files, each.entry) // a link too, as a checkout without links has a file with where it leads
		case each.kind == ofLink && info.Mode()&fs.ModeSymlink != 0:
			links = append(links, each.entry)
		default:
			found.Changed = append(found.Changed, each.path)
		}
	}
	err = errors.Join(r.compareLinks(&found, directory, links), r.compareFiles(&found, directory, checkout, files))
	for _, each := range [][]string{found.Missing, found.Changed, found.MayDiffer} {
		slices.Sort(each)
	}
	return found, err
}

// isAbsent says that a file is not there, also where a file is in the place of a directory above it.
func isAbsent(err error) bool {
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	failed, ok := errors.AsType[*fs.PathError](err)
	if !ok {
		return false
	}
	above, err := os.Stat(filepath.Dir(failed.Path))
	return err != nil && !errors.Is(err, fs.ErrPermission) || err == nil && !above.IsDir()
}

// addSubmodule compares a submodule, when it is there, with the commit that the revision names.
func (p *Prepared) addSubmodule(named entry, place, checkout string) error {
	if _, isThere := checkedOut(place); !isThere {
		p.Lacking = append(p.Lacking, named.path)
		return nil
	}
	p.Submodules = append(p.Submodules, named.path)
	commit, err := git(place, "", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(commit) != named.object {
		p.Changed = append(p.Changed, named.path)
		return nil
	}
	if checkout != "" {
		checkout = filepath.Join(checkout, filepath.FromSlash(named.path))
		if _, isThere := checkedOut(checkout); !isThere {
			checkout = ""
		}
	}
	inner, err := Revision{Root: place, Commit: named.object, asNamed: true}.preparedIn(place, checkout, asCommitted{})
	if err != nil {
		return err
	}
	for file := range inner.Files {
		p.Files[named.path+"/"+file] = true
	}
	for file, has := range inner.otherwise {
		p.otherwise[named.path+"/"+file] = has
	}
	for into, all := range map[*[]string][]string{&p.Missing: inner.Missing, &p.Changed: inner.Changed, &p.MayDiffer: inner.MayDiffer, &p.Submodules: inner.Submodules, &p.Lacking: inner.Lacking} {
		for _, each := range all {
			*into = append(*into, named.path+"/"+each)
		}
	}
	return nil
}

func (r Revision) compareLinks(found *Prepared, directory string, links []entry) error {
	written, err := r.contentsOf(links, "symbolic links to compare")
	if err != nil {
		return err
	}
	for i, each := range links {
		to, err := os.Readlink(filepath.Join(directory, filepath.FromSlash(each.path)))
		if err != nil {
			return err
		}
		if filepath.ToSlash(to) != written[i] {
			found.Changed = append(found.Changed, each.path)
		}
	}
	return nil
}

// atOnce is how many files with another content than the one of git are held at the same time.
const atOnce = 1000

func (r Revision) compareFiles(found *Prepared, directory, checkout string, files []entry) error {
	if len(files) == 0 {
		return nil
	}
	var paths strings.Builder
	for _, each := range files {
		place := filepath.Join(directory, filepath.FromSlash(each.path))
		opened, err := regular.Open(place)
		if err != nil {
			return err // git would end at it, and tell only its number
		}
		if err := opened.Close(); err != nil {
			return err
		}
		paths.WriteString(quotedForGit(filepath.ToSlash(place)) + "\n")
	}
	list, err := git(r.Root, paths.String(), "hash-object", "--no-filters", "--stdin-paths")
	if err != nil {
		return err
	}
	objects := strings.Fields(list)
	if len(objects) != len(files) {
		return fmt.Errorf("%w: it told %d of %d files", ErrGitFailed, len(objects), len(files))
	}
	var others []entry
	for i, each := range files {
		if objects[i] != each.object {
			others = append(others, each)
		}
	}
	for some := range slices.Chunk(others, atOnce) {
		if err := r.compareTexts(found, directory, checkout, some); err != nil {
			return err
		}
	}
	return nil
}

// compareTexts looks at files whose content is not that of git, for one that a checkout may have written so.
func (r Revision) compareTexts(found *Prepared, directory, checkout string, files []entry) error {
	contents, err := r.contentsOf(files, "files to compare")
	if err != nil {
		return err
	}
	var changed []*candidate
	for i, each := range files {
		found.otherwise[each.path] = blob{r, each.object}
		place := filepath.Join(directory, filepath.FromSlash(each.path))
		if pointer := lfsPointer.FindStringSubmatch(contents[i]); pointer != nil { // what the filter gives is known without it
			if checksumOf(place) != pointer[1] {
				found.Changed = append(found.Changed, each.path)
			}
			delete(found.otherwise, each.path)
			continue
		}
		text, err := regular.Read(place)
		if err != nil {
			return err
		}
		if !bytes.Equal(asCommittedText(text), asCommittedText([]byte(contents[i]))) {
			changed = append(changed, &candidate{Difference: Difference{Path: each.path}})
		}
	}
	var filtered []*candidate
	if checkout != "" {
		if filtered, err = (Revision{Root: checkout}).filteredAmong(slices.Clone(changed)); err != nil {
			return err
		}
	}
	for _, each := range changed {
		if slices.Contains(filtered, each) {
			found.MayDiffer = append(found.MayDiffer, each.Path)
		} else {
			found.Changed = append(found.Changed, each.Path)
		}
	}
	return nil
}

// identity is what git writes in the place of "$Id$" where the attribute ident asks for it.
var identity = regexp.MustCompile(`\$Id: [^$\n]*\$`)

// asCommittedText is a text without what git changes in it as it writes a checkout, with no filter.
func asCommittedText(text []byte) []byte {
	return identity.ReplaceAllLiteral(bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n")), []byte("$Id$"))
}

// quotedForGit is a path as git reads it from a list, whatever characters it has.
func quotedForGit(path string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(path) + `"`
}

// CheckedOutIn is the commit that is checked out in a directory with the mark of a repository, and empty for any other directory: that of
// a repository above it is not of its files.
func CheckedOutIn(directory string) (string, error) {
	if !isMarked(directory) {
		return "", nil
	}
	place, err := Locate(directory)
	if err != nil {
		return "", err
	}
	head, err := place.RevisionOf("HEAD")
	if err != nil {
		return "", fmt.Errorf("what is checked out in %s is not known: %w", legible.Name(directory), err)
	}
	return head.Commit, nil
}
