package churn_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// repository is a temporary git repository that no setting of the machine reaches.
type repository struct {
	t   *testing.T
	dir string
}

func newRepository(t *testing.T) repository {
	t.Helper()
	isolateGit(t)
	r := repository{t: t, dir: t.TempDir()}
	r.git("init", "--quiet", "--initial-branch=main")
	return r
}

func isolateGit(t *testing.T) {
	t.Helper()
	for _, variable := range os.Environ() {
		if name, value, _ := strings.Cut(variable, "="); strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, value) // registers the return of the value after the test
			if err := os.Unsetenv(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	settings := filepath.Join(t.TempDir(), "empty.gitconfig")
	if err := os.WriteFile(settings, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", settings)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, role := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+role+"_NAME", "Someone")
		t.Setenv("GIT_"+role+"_EMAIL", "someone@example.com")
	}
}

func (r repository) git(args ...string) string {
	r.t.Helper()
	command := exec.Command("git", args...)
	command.Dir = r.dir
	output, err := command.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

// change gives each file a content it never had, and leaves the commit to the caller.
func (r repository) change(files ...string) {
	r.t.Helper()
	for _, file := range files {
		full := filepath.Join(r.dir, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			r.t.Fatal(err)
		}
		before, err := os.ReadFile(full)
		if err != nil && !os.IsNotExist(err) {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(full, append(before, "// one more line of "+file+"\n"...), 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
}

// commit records everything that differs in the working tree, as done at that moment.
func (r repository) commit(at time.Time) {
	r.t.Helper()
	r.t.Setenv("GIT_AUTHOR_DATE", at.Format(time.RFC3339))
	r.t.Setenv("GIT_COMMITTER_DATE", at.Format(time.RFC3339))
	r.git("add", "--all")
	r.git("commit", "--quiet", "--message", "a change")
}

func (r repository) commitChange(at time.Time, files ...string) {
	r.t.Helper()
	r.change(files...)
	r.commit(at)
}

func daysAgo(days int) time.Time { return time.Now().AddDate(0, 0, -days) }

// commitSigned commits with a signature that no key made: showing it makes git write lines about it.
func (r repository) commitSigned(at time.Time, files ...string) {
	r.t.Helper()
	r.commitChange(at, files...)
	head := r.git("cat-file", "commit", "HEAD")
	signature := "gpgsig -----BEGIN SSH SIGNATURE-----\n U1NIU0lH\n -----END SSH SIGNATURE-----\n\n"
	signed := filepath.Join(r.t.TempDir(), "commit")
	if err := os.WriteFile(signed, []byte(strings.Replace(head, "\n\n", "\n"+signature, 1)+"\n"), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.git("reset", "--quiet", "--hard", r.git("hash-object", "-t", "commit", "-w", signed))
}
