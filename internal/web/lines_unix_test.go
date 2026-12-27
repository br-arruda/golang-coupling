//go:build unix

package web

import (
	"net/http"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// To open a pipe waits for whoever writes in it.
func TestAPipeIsRefusedAndNotWaitedFor(t *testing.T) {
	root := newDirectory(t)
	if err := syscall.Mkfifo(filepath.Join(root, "pipe.go"), 0o600); err != nil {
		t.Fatal(err)
	}
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		answer := askLines(naming(root, "pipe.go", 1), "pipe.go", 1)
		wantRefused(t, answer, http.StatusForbidden, root)
		wantWhy(t, answer, "it is not a file")
	}()
	select {
	case <-answered:
	case <-time.After(time.Minute): // as nothing else ends a wait for a pipe
		t.Fatal("the answer waits for the pipe")
	}
}
