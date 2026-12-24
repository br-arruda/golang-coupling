package analysis_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// checkoutOf is a clone of the repository made with these options of git.
func checkoutOf(t *testing.T, repository string, options ...string) string {
	t.Helper()
	clone := filepath.Join(realDirectory(t), "clone")
	git(t, repository, append(append([]string{"clone", "--quiet", "--no-local"}, options...), repository, clone)...)
	return clone
}

// Go cannot build a package with such a file, so what is said of it is true on both sides.
func TestALinkIsUnchangedInACheckoutThatHasNoLinksAndNoChange(t *testing.T) {
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": "package web\n", "gen/gen.go": "package gen\n\nvar X int\n",
		"shared/set.txt": writesTheGenerated, "to-set": "../shared/set.txt", "to-outside": "../../set.go",
	})
	for link, to := range map[string]string{"web/set.go": "to-set", "web/outside.go": "to-outside"} {
		git(t, repository, "update-index", "--add", "--cacheinfo", "120000,"+objectOf(t, repository, "HEAD:"+to)+","+link)
	}
	git(t, repository, "commit", "--quiet", "--message", "links")
	clone := checkoutOf(t, repository, "-c", "core.symlinks=false")

	wantNoChange(t, clone, 0)

	now, then, _, _ := comparedWith(t, clone, "HEAD")
	unread := manifest.Note{Name: "files-unreadable", Text: "2 files (web/outside.go and web/set.go) could not be read or parsed, so the couplings in them are unknown."}
	if !slices.Contains(now.Manifest.Notes, unread) || !slices.Equal(then.Manifest.Notes, now.Manifest.Notes) {
		t.Errorf("the notes are\n%+v\nand those of the revision\n%+v\nwant the same, with %+v", now.Manifest.Notes, then.Manifest.Notes, unread)
	}
}
