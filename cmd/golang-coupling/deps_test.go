package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

var workspace = filepath.Join("testdata", "workspace")

func TestAllListsEveryPackageThatUsesAnOutsideModule(t *testing.T) {
	const last = "./internal/backup, ./internal/report\n"

	if first := succeed(t, "--no-git", "--deps", workspace); strings.Contains(first, last) || !strings.Contains(first, "./internal/backup and 1 more — see --all\n") {
		t.Errorf("without --all the command prints\n%s\nwant five packages and how many more there are", first)
	}
	if all := succeed(t, "--no-git", "--deps", "--all", workspace); !strings.Contains(all, last) || strings.Contains(all, "see --all") {
		t.Errorf("with --all the command prints\n%s\nwant every package", all)
	}
}

func TestTheDependenciesAreTheSameInTheirDocumentAndInTheOneOfTheWholeAnalysis(t *testing.T) {
	dependencies := func(args ...string) string {
		var document map[string]json.RawMessage
		if err := json.Unmarshal([]byte(succeed(t, append(args, "--no-git", "--json", workspace)...)), &document); err != nil {
			t.Fatal(err)
		}
		return string(document["external_dependencies"])
	}

	alone, whole := dependencies("--deps"), dependencies()

	if alone != whole || !strings.Contains(alone, `"total_modules": 4`) {
		t.Errorf("alone they are\n%s\nand in the whole analysis\n%s\nwant the same, with 4 modules", alone, whole)
	}
}
