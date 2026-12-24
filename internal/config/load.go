package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// How an error starts, as in the original.
const (
	notRead   = "Failed to read config file"
	notParsed = "Failed to parse config file"
)

// settings is the content of the file, which the keys of ADR-004 name.
type settings struct {
	Thresholds Thresholds `toml:"thresholds"`
}

// known are the keys of each table. The library cannot tell which key it does not know, because it takes "Core" for
// "core".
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
	if file == "" {
		file = nearest(directory)
	}
	if file != "" {
		if file, err = filepath.Abs(file); err != nil {
			return nil, err
		}
	}
	declared, err := read(file)
	if err != nil {
		return nil, err
	}
	return &Config{Thresholds: declared.Thresholds, file: file}, nil
}

// read gives what the file declares over the defaults, or the defaults alone when there is no file.
func read(file string) (settings, error) {
	declared := settings{Thresholds: Thresholds{MaxDependencies: 15, MaxDependents: 20}}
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
	return declared, nil
}

func decode(content []byte, declared *settings) error {
	var document map[string]any
	if err := toml.Unmarshal(content, &document); err != nil {
		return err
	}
	if unknown := unknownKeys(document); len(unknown) > 0 {
		return fmt.Errorf("unknown key %s", strings.Join(unknown, ", "))
	}
	return toml.Unmarshal(content, declared)
}

// unknownKeys are the names of the tables and of the keys that are not known, in alphabetical order.
func unknownKeys(document map[string]any) []string {
	var unknown []string
	for table, value := range document {
		keys, ok := known[table]
		if !ok {
			unknown = append(unknown, table)
			continue
		}
		declared, _ := value.(map[string]any)
		for key := range declared {
			if !slices.Contains(keys, key) {
				unknown = append(unknown, table+"."+key)
			}
		}
	}
	slices.Sort(unknown)
	return unknown
}

// placeOf is the file, with the line and the column when the error of TOML has them.
func placeOf(err error, file string) string {
	if at, ok := errors.AsType[*toml.DecodeError](err); ok {
		line, column := at.Position()
		return fmt.Sprintf("%s:%d:%d", file, line, column)
	}
	return file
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
