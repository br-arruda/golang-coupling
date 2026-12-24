package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// settings is the content of the file, which the keys of ADR-004 name.
type settings struct {
	Thresholds Thresholds `toml:"thresholds"`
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
		return declared, err
	}
	err = toml.Unmarshal(content, &declared)
	return declared, err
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
