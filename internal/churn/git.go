package churn

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The reasons why there is no history, for a report to say which.
var (
	ErrNoRepository = errors.New("not inside a git repository")
	ErrNoGit        = errors.New("git is not installed")
	ErrGitFailed    = errors.New("git failed")
)

// oldestMinor is the number after "2." of the oldest git that is supported, the one of Ubuntu 22.04. The tests run with it.
const oldestMinor = 34

// OldGit is why no history and no revision was read of a repository: git is older than the oldest one that is supported. It
// has its version. NotCheckedOut alone asks such a git.
type OldGit struct{ Version string }

func (o OldGit) Error() string {
	return fmt.Sprintf("git %s is older than 2.%d, the oldest that is supported", o.Version, oldestMinor)
}

// gitVersion finds the version in what git answers for it, which has more after it on some systems.
var gitVersion = regexp.MustCompile(`^git version ((\d+)\.(\d+)(?:\.\d+)*)`)

// isSupported gives OldGit as the error when it is not. A version that cannot be read is taken as one that is.
func isSupported(directory string) error {
	answer, err := git(directory, "", "version")
	if err != nil {
		return err
	}
	of := gitVersion.FindStringSubmatch(answer)
	if of == nil {
		return nil
	}
	major, _ := strconv.Atoi(of[2])
	minor, _ := strconv.Atoi(of[3])
	if major < 2 || major == 2 && minor < oldestMinor {
		return OldGit{of[1]}
	}
	return nil
}

// holdsRepository tells a directory of a repository that git refused to read from one that has none. Git ends both with
// the same status and only its words differ, which change with its version and language: its layout does not.
func holdsRepository(directory string) bool {
	if _, err := git(directory, "", "rev-parse", "--git-dir"); err == nil {
		return true // a bare repository, which has no ".git"
	}
	directory, err := WithoutLinks(directory)
	if err != nil {
		return true // its parents are not known, so the words of git stand
	}
	for {
		if _, err := os.Lstat(filepath.Join(directory, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return false
		}
		directory = parent
	}
}

// git runs a command of git in a directory, with that input, and gives what it wrote.
func git(directory, input string, arguments ...string) (string, error) {
	program := gitCommand(directory, input, arguments...)
	read := readBy(arguments)
	if read.index {
		index, remove, err := indexToRead(directory)
		if err != nil {
			return "", err
		}
		defer remove()
		program.command.Env = append(program.command.Env, "GIT_INDEX_FILE="+index)
	}
	if read.files {
		program.reads = rootOf(directory)
	}
	written, err := program.output()
	if err != nil {
		return "", failure(err)
	}
	return string(written), nil
}

// reads is what a command of git reads by itself, besides the objects, the references and the configuration.
type reads struct {
	// files says that it opens files of the working tree that git gives a meaning to, those of rulesOfGit: it waits for ever for one that is
	// a pipe, unless this package ends it.
	files bool
	// index says that it reads the index, and is given the one that indexToRead makes.
	index bool
}

// commands are all those of git that this package starts, each with what it reads: a test fails for one that is not here. Which ones wait
// for a pipe was measured, with one in the place of each of the files, with git 2.53.
var commands = map[string]reads{
	"check-attr":   {files: true, index: true}, // .gitattributes
	"check-ignore": {files: true, index: true}, // .gitignore
	"diff-index":   {files: true, index: true}, // .gitattributes, for a file whose date is not the one of the index
	"diff-tree":    {files: true, index: true}, // .gitmodules, once a commit has another version of a submodule
	"hash-object":  {files: true},              // .gitattributes, for the filters and the ends of the lines
	"ls-files":     {files: true, index: true}, // .gitignore, for the files that git does not know
	"status":       {files: true, index: true}, // the first two, as ls-files and as diff-index

	// These read the objects, the references or the configuration, and nothing of the working tree.
	"cat-file": {}, "config": {}, "for-each-ref": {}, "ls-tree": {}, "merge-base": {}, "rev-list": {}, "rev-parse": {}, "version": {},
	// These read the rules of a sparse checkout, which are among the files of the repository, and an index and a working tree that
	// keptInAnotherIndex makes.
	"sparse-checkout": {}, "update-index": {},
}

// readBy is what the command among these arguments reads. One that is not known may read the files, so that it is not left to wait.
func readBy(arguments []string) reads {
	if known, isKnown := commands[commandIn(arguments)]; isKnown {
		return known
	}
	return reads{files: true}
}

// commandIn is the command of git among its arguments, after the settings and the flags of git itself.
func commandIn(arguments []string) string {
	for len(arguments) > 1 && strings.HasPrefix(arguments[0], "-") {
		if arguments[0] == "-c" {
			arguments = arguments[1:]
		}
		arguments = arguments[1:]
	}
	return arguments[0]
}

// onlyToRead keeps each command of git from writing in the repository, which this package only reads.
var onlyToRead = []string{
	// What a partial clone lacks is not fetched from its remote.
	"GIT_NO_LAZY_FETCH=1",
	// Nor by a git before 2.45, which does not know the one above: no transport has this name, so it may use none.
	"GIT_ALLOW_PROTOCOL=none",
	// What a command learns of the files is not kept in the index, for which git takes a lock.
	"GIT_OPTIONAL_LOCKS=0",
	// Git may write in the repository as it reads the index. So no command has one to read, and fails where it would, but for
	// those to which the function git gives what indexToRead makes. This is no index.
	"GIT_INDEX_FILE=" + os.DevNull,
	// Git says why it failed in its own words, and not in those of the language of the person: the line that has them is found by its mark.
	"LC_ALL=C",
}

// gitCommand is the one place that starts git, or any program. What is not asked of git here is as important: no command writes
// in the repository, takes a lock, fetches, nor starts a program that the repository names. Those are the daemon that watches
// the files, the transports and what they ask for a password, all closed here; the filters of the files, which gitOnFiles
// closes; the hooks, which only a command that writes an index starts, and keptInAnotherIndex closes them; and the pager, the
// aliases, the programs that show a difference and those that check a signature, which no command that is used here starts.
func gitCommand(directory, input string, arguments ...string) gitProgram {
	arguments = append([]string{
		// The daemon that watches the files has its own in the repository, and a command that looks at the files starts it.
		// It is turned off with no value: a git before 2.36 takes any, as "false", for the name of a program that it starts.
		"-c", "core.fsmonitor=",
		// An index with every file is not made sparse as it is read, for which git writes the lists of the directories.
		"-c", "index.sparse=false",
	}, arguments...)
	// Go refuses a git found in the current directory, which is how another program could take its place.
	command := exec.Command("git", arguments...) // NOSONAR go:S4036: the git of the person, found through their PATH by design (ADR-002)
	command.Dir = directory
	command.Stdin = strings.NewReader(input)
	command.Env = append(slices.DeleteFunc(command.Environ(), namesARepository), onlyToRead...)
	return gitProgram{command: command}
}

// gitOnFiles is git for a command that looks at the files of the working tree, and the only way to run one. To know whether a
// file is the one that it has, git gives its content to the program that a filter names, and that may write anywhere, as the
// one of Git LFS does in the repository. Here every filter is turned off, so a file that goes through one has for git the
// content that it has on the disk.
func gitOnFiles(directory, input string, arguments ...string) (string, error) {
	names, err := filtersOf(directory)
	if err != nil {
		return "", err
	}
	var off []string
	for _, name := range names {
		if strings.Contains(name, "=") {
			return "", fmt.Errorf("the filter %q of the configuration of git cannot be turned off, for the \"=\" in its name", name)
		}
		for _, setting := range []string{"clean=", "smudge=", "process=", "required=false"} {
			off = append(off, "-c", "filter."+name+"."+setting)
		}
	}
	return git(directory, input, append(off, arguments...)...)
}

// filtersOf gives the names of the filters that the configuration of git has for this directory, from any of its files.
func filtersOf(directory string) ([]string, error) {
	list, err := git(directory, "", "config", "--null", "--name-only", "--get-regexp", `^filter\..*\.`)
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for setting := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		names = append(names, setting[len("filter."):strings.LastIndex(setting, ".")])
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func failure(err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return ErrNoGit
	}
	if waited, ok := errors.AsType[waitedFor](err); ok {
		return fmt.Errorf("%w: %w", ErrGitFailed, waited)
	}
	var message string
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		// In one line, as git writes a name as it is, and the end of one could pass for a line of this command.
		message = strings.Join(strings.Fields(string(exit.Stderr)), " ")
	}
	return fmt.Errorf("%w: %w: %s", ErrGitFailed, err, message)
}

// namesARepository tells a variable that makes git read another repository than the one of its directory. Git sets them
// for the programs that a hook runs.
func namesARepository(variable string) bool {
	name, _, _ := strings.Cut(variable, "=")
	return slices.Contains([]string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY"}, name)
}
