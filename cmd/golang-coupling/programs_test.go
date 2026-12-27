package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// namesPrograms makes each setting by which a repository names a program for git to start, and each hook, name one that
// writes its own name in the file that is given back.
func namesPrograms(t *testing.T, repository string) (trace string) {
	t.Helper()
	directory := t.TempDir()
	trace = filepath.Join(directory, "trace")
	hooks := filepath.Join(directory, "hooks")
	leaves := func(name, then string) string {
		return fmt.Sprintf("echo %s >>'%s'; %s", name, filepath.ToSlash(trace), then)
	}
	settings := map[string]string{
		"core.hooksPath": filepath.ToSlash(hooks), "log.showSignature": "true", "status.submoduleSummary": "true",
		"filter.store.required": "true", "filter.serve.required": "true",
	}
	for name, then := range map[string]string{
		// The second driver has the form that git prefers to the other two.
		"filter.store.clean": "tr a-z A-Z", "filter.store.smudge": "tr A-Z a-z", "filter.serve.process": "exit 1", "filter.a.b.clean": "cat",
		"diff.told.textconv": "cat", "diff.told.command": "exit 0", "diff.external": "exit 0", "core.fsmonitor": "exit 1", "merge.told.driver": "exit 1",
		"core.pager": "cat", "pager.status": "cat", "pager.log": "cat", "core.sshCommand": "exit 1", "core.askPass": "exit 1", "core.editor": "exit 1",
		"core.alternateRefsCommand": "exit 0", "uploadpack.packObjectsHook": "exit 1",
		"credential.helper": "exit 1", "gpg.program": "exit 1", "gpg.ssh.program": "exit 1", "gpg.x509.program": "exit 1",
	} {
		settings[name] = leaves(name, then)
		if strings.HasPrefix(name, "credential") {
			settings[name] = "!" + settings[name]
		}
	}
	for _, command := range []string{
		"cat-file", "check-attr", "check-ignore", "config", "diff-index", "diff-tree", "for-each-ref", "hash-object", "log", "ls-files", "ls-tree", "merge-base",
		"rev-list", "rev-parse", "sparse-checkout", "status", "update-index",
	} {
		settings["alias."+command] = "!" + leaves("alias."+command, "exit 1")
	}
	for name, value := range settings {
		git(t, repository, "config", name, value)
	}
	for _, hook := range []string{"post-index-change", "post-checkout", "reference-transaction", "pre-auto-gc", "fsmonitor-watchman"} {
		write(t, filepath.Join(hooks, hook), "#!/bin/sh\n"+leaves(hook, "exit 0")+"\n")
		if err := os.Chmod(filepath.Join(hooks, hook), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// A git before 2.36 has no daemon to turn off, and takes any value of that setting for the name of a program.
	write(t, filepath.Join(directory, "false"), "#!/bin/sh\n"+leaves("false", "exit 1")+"\n")
	if err := os.Chmod(filepath.Join(directory, "false"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory+string(filepath.ListSeparator)+os.Getenv("PATH"))
	return trace
}

func TestNoFlagStartsAProgramThatTheRepositoryNames(t *testing.T) {
	repository := changingShop(t)
	write(t, filepath.Join(repository, ".gitattributes"), "*.bin filter=store diff=told merge=told\n*.dat filter=serve diff=told\n*.txt filter=a.b\nnow.go filter=store diff=told\n")
	files := []string{"a.bin", "b.dat", "c.txt", "internal/rates/now.go"}
	for _, file := range files[:3] {
		write(t, filepath.Join(repository, file), "one\n")
	}
	write(t, filepath.Join(repository, files[3]), "package rates\n\nvar Current = 26 // one\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "files behind filters")
	trace := namesPrograms(t, repository)
	binary := built(t)
	later := time.Now().Add(-time.Hour)
	for _, change := range []struct{ state, was, is string }{
		{"touched", "", ""}, {"changed, with the size that they had", "one", "two"},
	} {
		for _, file := range files {
			full := filepath.Join(repository, file)
			text, err := os.ReadFile(full)
			if err != nil {
				t.Fatal(err)
			}
			write(t, full, strings.Replace(string(text), change.was, change.is, 1))
			later = later.Add(time.Minute) // git compares the content of a file whose date is not the one that it knows
			if err := os.Chtimes(full, later, later); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Remove(trace); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		before := sumsOf(t, repository)

		for _, flags := range []string{
			"", "--summary", "--json", "--check", "--ai", "--hotspots", "--deps", "--impact internal/rates", "--trace Current",
			"--baseline HEAD", "--baseline HEAD~5", "--check --baseline HEAD~5", "--history=3", "--changed-since HEAD", "--changed-since HEAD~5",
		} {
			var stderr strings.Builder
			status := run(append(strings.Fields(flags), repository), present, &strings.Builder{}, &stderr)
			if isGate := strings.Contains(flags, "--check"); stderr.Len() != 0 || status != 0 && !isGate {
				t.Errorf("golang-coupling %s with the files %s exited %d and said %q", flags, change.state, status, stderr.String())
			}
			wantNoTrace(t, trace, "golang-coupling "+flags+" with the files "+change.state)
		}
		served := serving(t, exec.Command(binary, "--web", "--no-open", "--port", freePort(t), repository))
		served.get(t, "/api/panel")
		wantNoTrace(t, trace, "golang-coupling --web with the files "+change.state)

		if after := sumsOf(t, repository); !maps.Equal(after, before) {
			t.Errorf("with the files %s, the repository has %d files that are not as they were or are new", change.state, len(after)-len(before))
		}
	}

	// The test shows nothing when git would not have started them either.
	_ = exec.Command("git", "-C", repository, "status").Run() // the program of the second driver fails
	if started, err := os.ReadFile(trace); err != nil || !strings.Contains(string(started), "filter.store.clean") || !strings.Contains(string(started), "filter.serve.process") {
		t.Errorf("git itself started only %q (error %v), want the filters", started, err)
	}
}

func wantNoTrace(t *testing.T, trace, of string) {
	t.Helper()
	started, err := os.ReadFile(trace)
	if os.IsNotExist(err) {
		return
	}
	names := strings.Fields(string(started))
	slices.Sort(names)
	t.Errorf("%s started %q (error %v), want no program of the repository", of, slices.Compact(names), err)
	if err := os.Remove(trace); err != nil {
		t.Fatal(err)
	}
}
