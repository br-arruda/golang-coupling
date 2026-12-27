package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/pelletier/go-toml/v2"

	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/regular"
)

// settings is the content of the file, which the keys of ADR-004 name.
type settings struct {
	Analysis   table      `toml:"analysis"`
	Subdomains table      `toml:"subdomains"`
	Volatility table      `toml:"volatility"`
	Thresholds Thresholds `toml:"thresholds"`
}

// known are the keys of each table; those of subdomains and of volatility are in the order in which they are tried.
// They are checked here because the library takes "Core" for "core" when it is asked to refuse an unknown key.
var known = map[string][]string{
	"analysis":   {"exclude", "prelude_packages"},
	"subdomains": {"core", "supporting", "generic"},
	"volatility": {"high", "medium", "low"},
	"thresholds": {"max_dependencies", "max_dependents"},
}

// Load reads the configuration that applies to the analyzed path: the named file or, when file is empty, the nearest
// one from that path upward. With no file to read, the defaults apply.
func Load(analyzed, file string) (*Config, error) {
	directory, err := directoryOf(analyzed)
	if err != nil {
		return nil, err
	}
	open := readerOf(file)
	if file, err = locate(directory, file, Names...); err != nil {
		return nil, err
	}
	declared, err := read(file, open)
	if err != nil {
		return nil, err
	}
	return &Config{Thresholds: declared.Thresholds, place: place{directory, file}, declared: declared}, nil
}

// locate is the absolute path of the named file, when the system finds it, or of the nearest one with these names when none is named.
func locate(directory, file string, names ...string) (string, error) {
	if file == "" {
		return nearest(directory, names), nil
	}
	if _, err := os.Stat(file); err != nil {
		return file, nil // as it was written: the absolute path is also made shorter, and may be the one of another file
	}
	return filepath.Abs(file)
}

// read gives what the file declares over the defaults, or the defaults alone when there is no file.
func read(file string, open reader) (settings, error) {
	declared := settings{Thresholds: Thresholds{MaxDependencies: 30, MaxDependents: 20}}
	if file == "" {
		return declared, nil
	}
	if err := declared.fill(file, open); err != nil {
		return declared, fmt.Errorf("the configuration file %s %w", legible.Name(file), err)
	}
	return declared, nil
}

// notThere is fs.ErrNotExist for who asks with errors.Is, in the words of the command.
type notThere struct{}

func (notThere) Error() string { return "does not exist" }
func (notThere) Unwrap() error { return fs.ErrNotExist }

// fill puts in the settings what the file declares. Its errors, and those of what it calls, go on from the name of the
// file, as "does not exist".
func (s *settings) fill(file string, open reader) error {
	content, err := contentOf(file, open)
	if err != nil {
		return err
	}
	if err := s.decode(content); err != nil {
		return err
	}
	for _, each := range s.patterns() {
		if !doublestar.ValidatePattern(each.Pattern) {
			return fmt.Errorf("has a pattern that is not valid: %s: %s", each.Key, legible.Name(each.Pattern))
		}
	}
	return nil
}

// reader gives the content of a file.
type reader func(file string) ([]byte, error)

// readerOf is the one for the file that a person names, or for the one that is found when they name none.
func readerOf(named string) reader {
	if named != "" {
		return os.ReadFile // which waits for who writes in a pipe, as the person who names one wants
	}
	return regular.Read // the project has the file, and nobody may write in a pipe that is there
}

// contentOf is what a file has. Its error goes on from the name of the file.
func contentOf(file string, open reader) ([]byte, error) {
	content, err := open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, notThere{}
	}
	if err != nil {
		if failed, ok := errors.AsType[*fs.PathError](err); ok {
			err = failed.Err // without the name of the system call and the path
		}
		return nil, fmt.Errorf("cannot be read: %w", err)
	}
	return content, nil
}

func (s settings) patterns() []Pattern {
	return slices.Concat(s.Analysis.patterns("analysis"), s.Subdomains.patterns("subdomains"), s.Volatility.patterns("volatility"))
}

// decode reads the content twice: first as any TOML, so that what remains to be wrong in the second is a value.
func (s *settings) decode(content []byte) error {
	document, err := documentOf(content)
	if err != nil {
		return err
	}
	switch unknown := unknownKeys(nil, document); len(unknown) {
	case 0:
	case 1:
		return fmt.Errorf("has the unknown key %s", unknown[0])
	default:
		return fmt.Errorf("has the unknown keys %s", strings.Join(unknown, ", "))
	}
	if err := toml.Unmarshal(content, s); err != nil {
		return fmt.Errorf("has a value that is not valid: %s%s", placeOf(err), whatItTakes(err))
	}
	return nil
}

// documentOf is the content as any TOML.
func documentOf(content []byte) (map[string]any, error) {
	var document map[string]any
	if err := toml.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("does not parse: %s%s", placeOf(err), legible.Words(strings.TrimPrefix(err.Error(), "toml: ")))
	}
	return document, nil
}

// unknownKeys are the names, in alphabetical order, of the keys below this path of the document that are not known.
func unknownKeys(path []string, below map[string]any) []string {
	var unknown []string
	for key, value := range below {
		at := slices.Concat(path, []string{key})
		if !isKnown(at) {
			unknown = append(unknown, legible.Name(strings.Join(at, ".")))
		} else if inner, ok := value.(map[string]any); ok {
			unknown = append(unknown, unknownKeys(at, inner)...)
		}
	}
	slices.Sort(unknown)
	return unknown
}

// isKnown says whether the path is the name of a table, or of a table and one of its keys.
func isKnown(path []string) bool {
	keys, ok := known[path[0]]
	return ok && (len(path) == 1 || len(path) == 2 && slices.Contains(keys, path[1]))
}

// placeOf is the line and the column of an error of TOML, to be put before what is wrong there.
func placeOf(err error) string {
	at, ok := errors.AsType[*toml.DecodeError](err)
	if !ok {
		return ""
	}
	line, column := at.Position()
	return fmt.Sprintf("line %d, column %d: ", line, column)
}

// whatItTakes says which values the key of an error takes, in place of the words of the library, which name types of Go.
// For a value inside an inline table the library gives only the name of the table.
func whatItTakes(err error) string {
	wrong, ok := errors.AsType[*toml.DecodeError](err)
	if !ok || len(wrong.Key()) == 0 {
		return legible.Words(err.Error())
	}
	key, takes := wrong.Key(), "a list of patterns"
	if key[0] == "thresholds" {
		takes = "a whole number that is not negative"
	}
	if len(key) == 1 {
		takes += " in each of its keys"
	}
	return strings.Join(key, ".") + " takes " + takes
}

// directoryOf is the absolute path of the analyzed directory, or of the directory of an analyzed file.
func directoryOf(analyzed string) (string, error) {
	absolute, err := filepath.Abs(analyzed)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(absolute); err == nil && !info.IsDir() {
		return filepath.Dir(absolute), nil
	}
	return absolute, nil
}

// Names are those that the configuration file may have, in the order in which it is looked for. A person may name any other one.
var Names = []string{".coupling.toml", "coupling.toml"}

// nearest is the first file with one of these names, in their order, of the first directory from this one upward that has one, or
// empty. A file that cannot be looked at counts as found, so that reading it says why.
func nearest(directory string, names []string) string {
	for {
		for _, name := range names {
			file := filepath.Join(directory, name)
			if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
				return file
			}
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return ""
		}
		directory = parent
	}
}
