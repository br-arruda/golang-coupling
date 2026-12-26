package churn

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

// lfsPointer finds what Git LFS commits in the place of a content, whose checksum it has.
var lfsPointer = regexp.MustCompile(`^version https://git-lfs\.github\.com/spec/v1\noid sha256:([0-9a-f]{64})\nsize \d+\n$`)

// markFiltered finds, among files that do not have the text of the revision, those of which only a filter would tell whether
// they changed, and takes away the ones that did not. A file under Git LFS is known without its filter, unless an extension of
// it is used too.
func (r Revision) markFiltered(found candidates, files []*candidate) error {
	files, err := r.filteredAmong(files)
	if err != nil || len(files) == 0 {
		return err
	}
	entries := make([]entry, len(files))
	for i, each := range files {
		entries[i] = entry{each.object, each.Path}
	}
	contents, err := r.contentsOf(entries, "files to compare")
	if err != nil {
		contents = make([]string, len(files)) // of a partial clone: what they had is not known either
	}
	for i, each := range files {
		if pointer := lfsPointer.FindStringSubmatch(contents[i]); pointer == nil {
			each.MayBeSame = true
		} else if checksumOf(r.fileOf(each)) == pointer[1] {
			delete(found, each.Path)
		}
	}
	return nil
}

// filteredAmong gives those of the files that go through a filter, but for the ones that the index has as they are now: git
// compared them with it when they were staged.
func (r Revision) filteredAmong(files []*candidate) ([]*candidate, error) {
	filters, err := filtersOf(r.Root)
	if err != nil || len(filters) == 0 {
		return nil, err
	}
	files = slices.DeleteFunc(files, func(each *candidate) bool { return each.isKept })
	if len(files) == 0 {
		return nil, nil
	}
	var paths strings.Builder
	for _, each := range files {
		paths.WriteString(each.Path + "\x00")
	}
	list, err := git(r.Root, paths.String(), "check-attr", "--stdin", "-z", "filter")
	if err != nil {
		return nil, err
	}
	told := strings.Split(list, "\x00") // of each file, its path, "filter" and the name of the filter
	var filtered []*candidate
	for i, each := range files {
		if slices.Contains(filters, told[3*i+2]) {
			filtered = append(filtered, each)
		}
	}
	return filtered, nil
}

// checksumOf is empty for a file that cannot be read.
func checksumOf(file string) string {
	opened, err := regular.Open(file)
	if err != nil {
		return ""
	}
	defer func() { _ = opened.Close() }()
	sum := sha256.New()
	if _, err := io.Copy(sum, opened); err != nil {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))
}
