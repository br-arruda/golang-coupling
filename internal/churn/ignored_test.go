package churn_test

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

func TestTheIgnoredFilesAreThoseThatGitDoesNotHaveAndIsToldToIgnore(t *testing.T) {
	r := newRepository(t)
	r.put(map[string]string{"gen/kept.go": "package gen\n", "a.go": "package a\n"})
	r.commit(daysAgo(9))
	r.put(map[string]string{".gitignore": "gen/\n*_gen.go\n!in/\n", "gen/é with space.go": "", "in/a_gen.go": "", "new.go": ""})
	r.git("add", ".gitignore")
	before := filesIn(t, r.dir)

	got, err := churn.Ignored(r.dir, []string{"a.go", "gen/kept.go", "gen/é with space.go", "in/a_gen.go", "new.go"})

	if want := []string{"gen/é with space.go", "in/a_gen.go"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("the ignored files are %q (error %v), want %q", got, err, want)
	}
	for _, none := range [][]string{nil, {"a.go", "new.go"}} {
		if got, err := churn.Ignored(r.dir, none); err != nil || len(got) != 0 {
			t.Errorf("of %q the ignored files are %q (error %v), want none", none, got, err)
		}
	}
	if _, err := churn.Ignored(r.dir, []string{"../a.go"}); !errors.Is(err, churn.ErrGitFailed) {
		t.Errorf("the error of a file outside the repository is %v, want %v", err, churn.ErrGitFailed)
	}
	if after := filesIn(t, r.dir); !maps.Equal(after, before) {
		t.Error("git changed a file of the repository")
	}
}
