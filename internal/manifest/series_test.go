package manifest_test

import (
	"reflect"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func TestASeriesTellsWhatIsAtNoneOfItsPoints(t *testing.T) {
	for name, test := range map[string]struct {
		facts manifest.SeriesFacts
		want  []manifest.Note
	}{
		"a point for each commit": {manifest.SeriesFacts{Commits: 12, Taken: 12}, nil},
		"commits between the points": {manifest.SeriesFacts{Commits: 234, Taken: 12}, []manifest.Note{{Name: "commits-between-points", Text: "222 of 234 commits " +
			"of the branch in the window that changed the code are at no point, so what came and went between two points is not seen; --history=N takes up to N of them."}}},
		"one commit between the points": {manifest.SeriesFacts{Commits: 3, Taken: 2}, []manifest.Note{{Name: "commits-between-points", Text: "1 of 3 commits " +
			"of the branch in the window that changed the code is at no point, so what came and went between two points is not seen; --history=N takes up to N of them."}}},
		"a shallow clone": {manifest.SeriesFacts{Commits: 2, Taken: 2, CutAt: "0123456789ab of 2026-08-22"}, []manifest.Note{{Name: "series-cut",
			Text: "The history starts at 0123456789ab of 2026-08-22, inside the window, because this is a shallow clone that does not have the commits " +
				"before it; fetch the whole history with `git fetch --unshallow`, or with `fetch-depth: 0` in the checkout of a GitHub workflow."}}},
		"a commit that a partial clone lacks": {manifest.SeriesFacts{Commits: 2, Taken: 2, Lacking: 1}, []manifest.Note{{Name: "commits-of-partial-clone",
			Text: "1 commit could not be analyzed because the repository is a partial clone that lacks what it needs; fetch what is missing with " +
				"`git fetch --refetch --no-filter`, or leave out `filter` and `sparse-checkout` in the checkout of a GitHub workflow."}}},
		"commits that a partial clone lacks": {manifest.SeriesFacts{Commits: 3, Taken: 3, Lacking: 2}, []manifest.Note{{Name: "commits-of-partial-clone",
			Text: "2 commits could not be analyzed because the repository is a partial clone that lacks what they need; fetch what is missing with " +
				"`git fetch --refetch --no-filter`, or leave out `filter` and `sparse-checkout` in the checkout of a GitHub workflow."}}},
		"a file that is not committed": {manifest.SeriesFacts{Commits: 1, Taken: 1, Uncommitted: []string{"a/b.go"}}, []manifest.Note{{Name: "files-not-committed",
			Text: "1 file (a/b.go) has changes that are not committed, and each point is a commit, so they are at none."}}},
		"a file that git ignores": {manifest.SeriesFacts{Commits: 1, Taken: 1, Ignored: []string{"gen/g.go"}}, []manifest.Note{{Name: "files-ignored",
			Text: "1 file (gen/g.go) is ignored by git, and each point is a commit, so it is at none."}}},
		"files that git ignores": {manifest.SeriesFacts{Commits: 1, Taken: 1, Ignored: []string{"gen/g.go", "a.go"}}, []manifest.Note{{Name: "files-ignored",
			Text: "2 files (a.go and gen/g.go) are ignored by git, and each point is a commit, so they are at none."}}},
		"files that are not committed": {manifest.SeriesFacts{Commits: 1, Taken: 1, Uncommitted: []string{"b.go", "a/b.go"}}, []manifest.Note{{Name: "files-not-committed",
			Text: "2 files (a/b.go and b.go) have changes that are not committed, and each point is a commit, so they are at none."}}},
	} {
		if got := manifest.OfSeries(test.facts); !reflect.DeepEqual(got, test.want) {
			t.Errorf("of %s the notes are %q, want %q", name, got, test.want)
		}
	}
}
