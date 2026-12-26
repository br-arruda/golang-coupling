package churn

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/regular"
)

// indexToRead gives the file of the index that a command of git reads in this directory, and what removes it afterward when
// it is a copy. Git writes in the repository as it reads two forms of the index: for one that is sparse, with a directory in
// place of its files, it writes their lists among the objects, or renews the dates of those that it has; for one in two
// parts, it renews the date of the shared one. The copy has every file and one part, and is no part of the repository.
func indexToRead(directory string) (file string, remove func(), err error) {
	gitDirectory, err := gitDirectoryOf(directory)
	if err != nil {
		return "", nil, err
	}
	file = filepath.Join(gitDirectory, "index")
	content, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) || err == nil && !mayNeedACopy(content) {
		return file, func() {}, nil // git takes an index that is not there as an empty one
	}
	if err != nil {
		return "", nil, UnreadIndex{Why: "cannot be read: " + err.Error()}
	}
	whole, err := wholeIndex(directory, gitDirectory, content)
	if err != nil {
		return "", nil, err
	}
	return copyOfIndex(file, whole)
}

// gitDirectoryOf is the directory where git keeps the repository. Git is asked for it only where it is not the one named .git
// there: in a linked worktree, in a submodule, and below the root.
func gitDirectoryOf(directory string) (string, error) {
	if found := filepath.Join(directory, ".git"); isRepository(found) {
		return found, nil
	}
	told, err := git(directory, "", "rev-parse", "--absolute-git-dir")
	return filepath.FromSlash(strings.TrimSuffix(told, "\n")), err
}

// headOfARepository is what git wants in the file HEAD of a repository.
var headOfARepository = regexp.MustCompile(`^(ref:\s*refs/|[0-9a-f]{40})`)

// isRepository tells a directory that git takes for a repository, by what git looks at. One that is not is passed over, and git
// looks above.
func isRepository(directory string) bool { return isRepositoryIn(directory, directory) }

// isRepositoryIn is for the directory of a linked working tree, which has only its own part of the repository.
func isRepositoryIn(own, shared string) bool {
	head, err := regular.Read(filepath.Join(own, "HEAD"))
	if err != nil || !headOfARepository.Match(head) {
		return false
	}
	for _, each := range []string{"objects", "refs"} {
		if info, err := os.Stat(filepath.Join(shared, each)); err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

// copyOfIndex writes this content with the date of the index: git compares the text of a file that changed at that moment or
// later, because its size and its date may be those that the index has.
func copyOfIndex(index string, content []byte) (file string, remove func(), err error) {
	info, err := os.Stat(index)
	if err != nil {
		return "", nil, err
	}
	directory, removeAll, err := Temporary("index")
	if err != nil {
		return "", nil, err
	}
	// What cannot be removed now, as a file that a program of the system looks into, is removed when the command ends.
	remove = func() { _ = removeAll() }
	file = filepath.Join(directory, "index")
	if err := errors.Join(os.WriteFile(file, content, 0o600), os.Chtimes(file, info.ModTime(), info.ModTime())); err != nil {
		remove()
		return "", nil, err
	}
	return file, remove, nil
}

// The parts of an index after its files that say that it is sparse, and that it is only what changed since a shared one.
const (
	sparsePart = "sdir"
	sharedPart = "link"
)

// mayNeedACopy is quick, and true also where the name of a file has the letters of one of the parts at its end.
func mayNeedACopy(content []byte) bool {
	return bytes.Contains(content, []byte(sparsePart+"\x00")) || bytes.Contains(content, []byte(sharedPart+"\x00"))
}

// wholeIndex gives this index with every file and in one part.
func wholeIndex(directory, gitDirectory string, content []byte) ([]byte, error) {
	format, err := git(directory, "", "rev-parse", "--show-object-format")
	if err != nil {
		return nil, err
	}
	identity := sha1.Size
	if strings.TrimSpace(format) == "sha256" {
		identity = sha256.Size
	}
	entries, shared, err := entriesIn(content, identity)
	if err != nil {
		return nil, err
	}
	if len(shared) != 0 {
		if entries, err = joined(entries, shared, gitDirectory, identity); err != nil {
			return nil, err
		}
	}
	if entries, err = withFiles(directory, entries); err != nil {
		return nil, err
	}
	return written(entries, identity), nil
}

// indexed is one file of an index, or a directory of a sparse one, whose path ends with "/".
type indexed struct {
	// known is what git learned of the file on the disk, in 40 bytes.
	known []byte
	// object is the identity of the content.
	object []byte
	// flags has the stage of a merge, and more has the mark of a file that the checkout leaves out.
	flags, more uint16
	path        string
}

const (
	modeAt      = 24 // the place of the mode in what is known
	pathLength  = 0x0fff
	hasMore     = 0x4000
	stageOfFlag = 0x3000
	isSkipped   = 0x4000 // in the second flags
)

func (e indexed) mode() uint32 { return binary.BigEndian.Uint32(e.known[modeAt:]) }

// The modes of git.
const (
	directoryMode = 0o040000
	linkMode      = 0o120000
	submoduleMode = 0o160000
	fileMode      = 0o100644
	programMode   = 0o100755
)

// UnreadIndex is why what needs the index of the repository was not read: a copy of it was needed and could not be made.
type UnreadIndex struct {
	// Why follows "the index of the repository".
	Why string
	// remedy is empty where git tells a person which of the two, the index or this program, is to be mended.
	remedy string
}

func (u UnreadIndex) Error() string { return u.Reason() + "; " + u.Remedy() }

// Remedy is what a person can do.
func (u UnreadIndex) Remedy() string {
	return cmp.Or(u.remedy, "see what `git status` says of it and, where it reads it, install a newer golang-coupling")
}

// Reason is the error without its remedy.
func (u UnreadIndex) Reason() string { return "the index of the repository " + u.Why }

// errUnknownIndex is of an index that is damaged, or of a form that did not exist when this was written.
var errUnknownIndex = UnreadIndex{Why: "has a form that is not known here, so it is damaged or of a newer git"}

// errOtherPart is of an index in two parts that git refuses.
var errOtherPart = UnreadIndex{Why: "is in two parts, and does not name the shared one that is there"}

// errNoPart is of an index that git wrote in two parts with index.skipHash, where the name of the shared one is only zeros. Git
// then reads what changed as if it were all, with no error, and keeps that when it writes the index in one part.
var errNoPart = UnreadIndex{
	Why: "is in two parts, where index.skipHash leaves out the name of the shared one, so git itself lists files that are not so",
	// Without the removal, git takes what it reads there for what it knows of the files, also when it resets the index.
	remedy: "turn it off with `git config index.skipHash false`, remove the file that `git rev-parse --git-path index` names, and " +
		"write it again with `git reset`, which changes no file of yours and leaves nothing staged",
}

// errNoIndex is of a sparse checkout whose index is gone. Git takes that as an index with nothing in it, with no error.
var errNoIndex = UnreadIndex{
	Why:    "is not there",
	remedy: "write it again with `git reset`, which changes no file of yours and leaves nothing staged",
}

// unread is what is left to read of an index. After its end it gives zeros, and says so.
type unread struct {
	left    []byte
	isShort bool
}

func (u *unread) next(size int) []byte {
	if size > len(u.left) {
		u.left, u.isShort = nil, true
		return make([]byte, min(size, 64)) // of what has a fixed size
	}
	taken := u.left[:size]
	u.left = u.left[size:]
	return taken
}

func (u *unread) number() int { return int(binary.BigEndian.Uint32(u.next(4))) }

func (u *unread) flags() uint16 { return binary.BigEndian.Uint16(u.next(2)) }

// text gives what comes before the next zero, which it passes over.
func (u *unread) text() string {
	end := bytes.IndexByte(u.left, 0)
	if end < 0 {
		u.next(len(u.left) + 1)
		return ""
	}
	return string(u.next(end + 1)[:end])
}

// shorter is a number of any size, as the form 4 of an index has it: seven bits in each byte, the last one below 128.
func (u *unread) shorter() int {
	digit := u.next(1)[0]
	value := int(digit & 127)
	for digit >= 128 && !u.isShort {
		digit = u.next(1)[0]
		value = (value+1)<<7 + int(digit&127)
	}
	return value
}

// entriesIn reads an index, and gives also what it says of the shared one when it is in two parts.
func entriesIn(content []byte, identity int) (entries []indexed, shared []byte, err error) {
	if len(content) < 12+identity || string(content[:4]) != "DIRC" {
		return nil, nil, errUnknownIndex
	}
	rest := &unread{left: content[4 : len(content)-identity]} // without the sum at the end
	form, count := rest.number(), rest.number()
	if form < 2 || form > 4 {
		return nil, nil, errUnknownIndex
	}
	var last string
	for ; count > 0 && !rest.isShort; count-- {
		each := entryIn(rest, identity, form == 4, last)
		entries, last = append(entries, each), each.path
	}
	for len(rest.left) > 0 {
		name := string(rest.next(4))
		content := rest.next(rest.number())
		switch {
		case name == sharedPart:
			shared = content
		case name != sparsePart && name[0] >= 'a':
			return nil, nil, errUnknownIndex // git writes so the name of what a reader has to know
		}
	}
	if rest.isShort {
		return nil, nil, errUnknownIndex
	}
	return entries, shared, nil
}

// entryIn reads an entry. In the form 4, its path is told by what it has after the start of the last one.
func entryIn(rest *unread, identity int, isShorter bool, last string) indexed {
	before := len(rest.left)
	each := indexed{known: rest.next(40), object: rest.next(identity), flags: rest.flags()}
	if each.flags&hasMore != 0 {
		each.more = rest.flags()
	}
	if isShorter {
		kept := len(last) - rest.shorter()
		if kept < 0 {
			rest.isShort = true
			return each
		}
		each.path = last[:kept] + rest.text()
		return each
	}
	each.path = rest.text()
	if used := before - len(rest.left); used%8 != 0 { // zeros fill it up
		rest.next(8 - used%8)
	}
	return each
}

// joined puts the entries of an index in the shared one, by what it says of that: its identity, and which of the entries
// there, by their places, are gone and which are changed. Those that changed come first, without their paths.
func joined(entries []indexed, shared []byte, gitDirectory string, identity int) ([]indexed, error) {
	rest := &unread{left: shared}
	name := rest.next(identity)
	if len(bytes.Trim(name, "\x00")) == 0 {
		return nil, errNoPart
	}
	content, err := os.ReadFile(filepath.Join(gitDirectory, "sharedindex."+hex.EncodeToString(name)))
	if err != nil {
		return nil, UnreadIndex{Why: "has a shared part that cannot be read: " + err.Error()}
	}
	if !bytes.HasSuffix(content, name) {
		return nil, errOtherPart // its sum is its name
	}
	all, _, err := entriesIn(content, identity)
	if err != nil {
		return nil, err
	}
	var gone, changed []int
	if len(rest.left) > 0 {
		gone, changed = places(rest, len(all)), places(rest, len(all))
	}
	if rest.isShort || len(changed) > len(entries) {
		return nil, errUnknownIndex
	}
	for i, place := range changed {
		entries[i].path = all[place].path
		all[place] = entries[i]
	}
	isGone := map[int]bool{}
	for _, place := range gone {
		isGone[place] = true
	}
	kept := entries[len(changed):]
	for place, each := range all {
		if !isGone[place] {
			kept = append(kept, each)
		}
	}
	return kept, nil
}

// places reads a set of places below a limit, in the form that git calls EWAH: words of 64 bits, where one tells how many
// words after it are the same and how many are written.
func places(rest *unread, limit int) []int {
	rest.number() // how many bits it has
	words := rest.number()
	var set []int
	at := 0
	add := func(bits uint64) {
		for bit := range 64 {
			if bits>>bit&1 == 1 && at+bit < limit {
				set = append(set, at+bit)
			}
		}
		at += 64
	}
	for words > 0 && !rest.isShort {
		marker := binary.BigEndian.Uint64(rest.next(8))
		words--
		for same := marker >> 1 & 0xffffffff; same > 0 && at < limit; same-- {
			add(-(marker & 1))
		}
		for written := marker >> 33; written > 0 && !rest.isShort; written-- {
			add(binary.BigEndian.Uint64(rest.next(8)))
			words--
		}
	}
	rest.number() // the place of the last marker
	return set
}

// withFiles puts the files of each directory in its place, as files that the checkout leaves out.
func withFiles(directory string, entries []indexed) ([]indexed, error) {
	var above []indexed
	for _, each := range entries {
		if each.mode() == directoryMode {
			above = append(above, each)
		}
	}
	entries = slices.DeleteFunc(entries, func(each indexed) bool { return each.mode() == directoryMode })
	for len(above) > 0 {
		lists, err := listsOf(directory, above)
		if err != nil {
			return nil, err
		}
		var below []indexed
		for _, each := range above {
			for _, inside := range lists[Version(hex.EncodeToString(each.object))] {
				inside.path = each.path + inside.path
				if inside.mode() == directoryMode {
					below = append(below, inside)
				} else {
					entries = append(entries, inside)
				}
			}
		}
		above = below
	}
	return entries, nil
}

// listsOf reads what is in each of these directories, by the identity of its list.
func listsOf(directory string, above []indexed) (map[Version][]indexed, error) {
	lists := map[Version][]indexed{}
	var wanted strings.Builder
	for _, each := range above {
		id := Version(hex.EncodeToString(each.object))
		if _, isWanted := lists[id]; !isWanted {
			lists[id] = nil
			wanted.WriteString(string(id) + "\n")
		}
	}
	output, err := git(directory, wanted.String(), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	_, lost := splitTexts(bufio.NewReader(strings.NewReader(output)), func(id Version, text string) {
		lists[id] = listIn(text, len(id)/2)
	})
	return lists, lost
}

// listIn reads the list of a directory: the mode of each, a space, its name, a zero and its identity.
func listIn(text string, identity int) []indexed {
	var list []indexed
	for text != "" {
		description, after, _ := strings.Cut(text, "\x00")
		if len(after) < identity {
			break
		}
		digits, name, _ := strings.Cut(description, " ")
		told, _ := strconv.ParseUint(digits, 8, 32)
		mode := modeInIndex(uint32(told))
		if mode == directoryMode {
			name += "/"
		}
		known := make([]byte, 40)
		binary.BigEndian.PutUint32(known[modeAt:], mode)
		list = append(list, indexed{known: known, object: []byte(after[:identity]), more: isSkipped, path: name})
		text = after[identity:]
	}
	return list
}

// modeInIndex is the mode that git has in the index for one of a list, where a file of an old one may have others.
func modeInIndex(mode uint32) uint32 {
	switch {
	case mode == directoryMode, mode == linkMode, mode == submoduleMode:
		return mode
	case mode&0o100 != 0:
		return programMode
	default:
		return fileMode
	}
}

// written gives an index in the form 3 with these entries, in the order that git wants, and their sum at its end.
func written(entries []indexed, identity int) []byte {
	slices.SortStableFunc(entries, func(a, b indexed) int {
		return cmp.Or(strings.Compare(a.path, b.path), cmp.Compare(a.flags&stageOfFlag, b.flags&stageOfFlag))
	})
	content := []byte("DIRC\x00\x00\x00\x03")
	content = binary.BigEndian.AppendUint32(content, uint32(len(entries)))
	for _, each := range entries {
		start := len(content)
		flags := each.flags&^(pathLength|hasMore) | uint16(min(len(each.path), pathLength))
		if each.more != 0 {
			flags |= hasMore
		}
		content = append(append(content, each.known...), each.object...)
		content = binary.BigEndian.AppendUint16(content, flags)
		if each.more != 0 {
			content = binary.BigEndian.AppendUint16(content, each.more)
		}
		content = append(content, each.path...)
		content = append(content, make([]byte, 8-(len(content)-start)%8)...) // at least one zero
	}
	if identity == sha256.Size {
		sum := sha256.Sum256(content)
		return append(content, sum[:]...)
	}
	sum := sha1.Sum(content) // NOSONAR go:S4790: the sum that git has at the end of an index, which protects nothing
	return append(content, sum[:]...)
}
