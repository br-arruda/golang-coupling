package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// library is one that others wrote, as libraries.json has it: where it was fetched, once, and each of its files as it is in
// the binary, which is as it was published.
type library struct {
	Name, Version, Address, Integrity, Licence string
	Files                                      []struct {
		PublishedAs string `json:"published_as"`
		Path        string `json:"path"`
		SHA256      string `json:"sha256"`
	}
}

func libraries(t *testing.T) []library {
	t.Helper()
	text, err := os.ReadFile("libraries.json")
	if err != nil {
		t.Fatal(err)
	}
	var all []library
	if err := json.Unmarshal(text, &all); err != nil {
		t.Fatal(err)
	}
	return all
}

func TestEveryFileOfALibraryIsTheOneThatWasFetched(t *testing.T) {
	recorded := map[string]bool{}
	for _, each := range libraries(t) {
		if want := "https://registry.npmjs.org/" + each.Name + "/-/"; !strings.HasPrefix(each.Address, want) || !strings.HasSuffix(each.Address, "-"+each.Version+".tgz") {
			t.Errorf("%s was fetched at %s, want its version %s below %s", each.Name, each.Address, each.Version, want)
		}
		if !strings.HasPrefix(each.Integrity, "sha512-") || !slices.Contains([]string{"MIT", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0"}, each.Licence) {
			t.Errorf("%s has the integrity %q and the licence %q, want a SHA-512 and a licence that lets the binary carry it", each.Name, each.Integrity, each.Licence)
		}
		hasLicence := false
		for _, file := range each.Files {
			recorded[file.Path] = true
			answer := ask(http.MethodGet, address, file.Path)
			sum := sha256.Sum256(answer.Body.Bytes())
			if got := hex.EncodeToString(sum[:]); answer.Code != http.StatusOK || got != file.SHA256 {
				t.Errorf("%s answers %d, with the checksum %s, want 200 and %s", file.Path, answer.Code, got, file.SHA256)
			}
			hasLicence = hasLicence || file.PublishedAs == "package/LICENSE" && strings.Contains(answer.Body.String(), "Permission is hereby granted")
		}
		if !hasLicence {
			t.Errorf("%s has no text of its licence in the binary", each.Name)
		}
	}
	for path := range pagesByPath() {
		if strings.HasPrefix(path, "/lib/") && !recorded[path] {
			t.Errorf("%s is in the binary, and nothing says where it is from", path)
		}
	}
}

// A script that is imported with the others stops all of them when it does not load.
func TestAPageAsksForALibraryOnlyWhenItNeedsIt(t *testing.T) {
	files := pagesByPath()
	statically := regexp.MustCompile(`from '[^']*/lib/`)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if found := statically.Find(files[name].text); found != nil {
			t.Errorf("%s has %s, so that no view works without the library", name, found)
		}
	}
	maps.DeleteFunc(files, func(name string, _ file) bool { return strings.HasPrefix(name, "/lib/") })
	for name := range files {
		if answer := askAt(panel{address: address, files: files}, name); answer.Code != http.StatusOK {
			t.Errorf("with no library %s answers %d, want 200", name, answer.Code)
		}
	}
	if answer := askAt(panel{address: address, files: files}, "/lib/dagre.esm.js"); answer.Code != http.StatusNotFound {
		t.Errorf("a library that is missing answers %d, want 404", answer.Code)
	}
}
