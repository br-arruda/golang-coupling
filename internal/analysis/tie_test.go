package analysis_test

import (
	"path/filepath"
	"slices"
	"testing"
)

// The generated file is ignored by git and imports the package whose variable it writes, always by the path of now.
func TestAFileOfNoRevisionMeansAtTheBaselineWhatItMeansNow(t *testing.T) {
	const (
		taken = "1 file that no revision has was taken as unchanged, with what the checkout has now, so what changed in such a file is not told: 1 that git ignores ("
		apart = "1 file that no revision has ("
		isNew = ") is of a module, or imports one, that the revision has neither in the same directory nor with the same path, so its couplings there are told as new."
	)
	generated := func(imports string) string {
		return "package gen\n\nimport (\n\t\"fmt\"\n\n\tr \"" + imports + "\"\n)\n\nfunc Set() { r.Current = len(fmt.Sprint()) }\n"
	}
	for name, test := range map[string]struct {
		before, now map[string]string
		// moved are the directories to move, and generated is the ignored file, with what it imports.
		moved     [][2]string
		generated [2]string
		couplings []string
		note      string
	}{
		"a module with another path": {
			before:    map[string]string{"shop/go.mod": "module example.com/shop\n"},
			now:       map[string]string{"shop/go.mod": "module example.com/shop/v2\n"},
			generated: [2]string{"shop/gen/g.go", "example.com/shop/v2/rates"},
			couplings: []string{"example.com/shop/gen -> example.com/shop/rates"},
			note:      taken + "shop/gen/g.go).",
		},
		"a module that a part of another one became": {
			before:    map[string]string{"go.mod": "module example.com/all\n"},
			now:       map[string]string{"shop/rates/go.mod": "module example.com/rates\n"},
			generated: [2]string{"gen/g.go", "example.com/rates"},
			couplings: []string{"example.com/all/gen -> example.com/all/shop/rates"},
			note:      taken + "gen/g.go).",
		},
		"a module in another directory": {
			before:    map[string]string{"shop/go.mod": "module example.com/shop\n"},
			moved:     [][2]string{{"shop", "store"}},
			generated: [2]string{"store/gen/g.go", "example.com/shop/rates"},
			couplings: []string{"example.com/shop/gen -> example.com/shop/rates"},
			note:      taken + "store/gen/g.go).",
		},
		"two modules that changed places": {
			before:    map[string]string{"shop/go.mod": "module example.com/shop\n"},
			moved:     [][2]string{{"shop", "third"}, {"other", "shop"}, {"third", "other"}},
			generated: [2]string{"other/gen/g.go", "example.com/shop/rates"},
			couplings: []string{"example.com/shop/gen -> example.com/shop/rates"},
			note:      taken + "other/gen/g.go).",
		},
		"two modules that exchanged their paths": {
			before:    map[string]string{"shop/go.mod": "module example.com/shop\n"},
			now:       map[string]string{"shop/go.mod": "module example.com/other\n", "other/go.mod": "module example.com/shop\n"},
			generated: [2]string{"shop/gen/g.go", "example.com/other/rates"},
			couplings: []string{"example.com/shop/gen -> example.com/shop/rates"},
			note:      taken + "shop/gen/g.go).",
		},
		"a module in another directory with another path": {
			before:    map[string]string{"go.mod": "module example.com/all\n", "shop/go.mod": "module example.com/shop\n"},
			now:       map[string]string{"store/go.mod": "module example.com/store\n"},
			moved:     [][2]string{{"shop", "store"}},
			generated: [2]string{"store/gen/g.go", "example.com/store/rates"},
			note:      apart + "store/gen/g.go" + isNew,
		},
		"an import of a module in another directory with another path": {
			before:    map[string]string{"go.mod": "module example.com/all\n", "shop/go.mod": "module example.com/shop\n"},
			now:       map[string]string{"store/go.mod": "module example.com/store\n"},
			moved:     [][2]string{{"shop", "store"}},
			generated: [2]string{"gen/g.go", "example.com/store/rates"},
			note:      taken + "gen/g.go). " + apart + "gen/g.go" + isNew,
		},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{".gitignore": "gen/\n", "other/go.mod": "module example.com/other\n", "other/o.go": "package other\n", "shop/rates/r.go": "package rates\n\nvar Current int\n"}
			for file, content := range test.before {
				files[file] = content
			}
			repository := repositoryOf(t, files)
			for _, each := range test.moved {
				git(t, repository, "mv", each[0], each[1])
			}
			for file, content := range test.now {
				write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
			}
			git(t, repository, "add", "--all")
			git(t, repository, "commit", "--quiet", "--message", "a change")
			write(t, filepath.Join(repository, filepath.FromSlash(test.generated[0])), generated(test.generated[1]))

			now, then, _, note := comparedWith(t, repository, "HEAD~1")

			var couplings []string
			for _, each := range then.Project.Couplings() {
				if each.Internal() {
					couplings = append(couplings, each.Source.ImportPath+" -> "+each.Target.ImportPath)
				}
			}
			if !slices.Equal(couplings, test.couplings) || now.Report.InternalCouplings != 1 {
				t.Errorf("the baseline has the couplings %v, want %v; now there is %d, want 1", couplings, test.couplings, now.Report.InternalCouplings)
			}
			wantNote(t, note, test.note)
		})
	}
}
