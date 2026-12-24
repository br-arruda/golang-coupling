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
)

// How an error starts, as in the original.
const (
	notRead    = "Failed to read config file"
	notParsed  = "Failed to parse config file"
	notPattern = "Invalid glob pattern"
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
	if file, err = locate(directory, file); err != nil {
		return nil, err
	}
	declared, err := read(file)
	if err != nil {
		return nil, err
	}
	return &Config{Thresholds: declared.Thresholds, analyzed: directory, file: file, declared: declared}, nil
}

// locate is the absolute path of the named file, or of the nearest one when none is named.
func locate(directory, file string) (string, error) {
	if file == "" {
		return nearest(directory), nil
	}
	return filepath.Abs(file)
}

// read gives what the file declares over the defaults, or the defaults alone when there is no file.
func read(file string) (settings, error) {
	declared := settings{Thresholds: Thresholds{MaxDependencies: 30, MaxDependents: 20}}
	if file == "" {
		return declared, nil
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return declared, fmt.Errorf("%s: %w", notRead, err)
	}
	if err := decode(content, &declared); err != nil {
		return declared, fmt.Errorf("%s: %s: %w", notParsed, placeOf(err, file), err)
	}
	for _, each := range declared.patterns() {
		if !doublestar.ValidatePattern(each.Pattern) {
			return declared, fmt.Errorf("%s: %s: %s: %s", notPattern, file, each.Key, each.Pattern)
		}
	}
	return declared, nil
}

func (s settings) patterns() []Pattern {
	return slices.Concat(s.Analysis.patterns("analysis"), s.Subdomains.patterns("subdomains"), s.Volatility.patterns("volatility"))
}

func decode(content []byte, declared *settings) error {
	var document map[string]any
	if err := toml.Unmarshal(content, &document); err != nil {
		return err
	}
	if unknown := unknownKeys(nil, document); len(unknown) > 0 {
		return fmt.Errorf("unknown key %s", strings.Join(unknown, ", "))
	}
	return toml.Unmarshal(content, declared)
}

// unknownKeys are the names, in alphabetical order, of the keys below this path of the document that are not known.
func unknownKeys(path []string, below map[string]any) []string {
	var unknown []string
	for key, value := range below {
		at := slices.Concat(path, []string{key})
		if !isKnown(at) {
			unknown = append(unknown, strings.Join(at, "."))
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

// placeOf is the file, with the line, the column and the key when the error of TOML has them.
func placeOf(err error, file string) string {
	at, ok := errors.AsType[*toml.DecodeError](err)
	if !ok {
		return file
	}
	line, column := at.Position()
	place := fmt.Sprintf("%s:%d:%d", file, line, column)
	if key := at.Key(); len(key) > 0 {
		place += ": " + strings.Join(key, ".")
	}
	return place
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

// nearest is the configuration file of the first directory from this one upward that has one, or empty. A file that
// cannot be looked at counts as found, so that reading it says why.
func nearest(directory string) string {
	for {
		for _, name := range []string{".coupling.toml", "coupling.toml"} {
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
