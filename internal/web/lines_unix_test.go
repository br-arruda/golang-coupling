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
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "pipe.go"), 0o600); err != nil {
		t.Fatal(err)
	}
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		wantRefused(t, askLines(naming(root, "pipe.go", 1), "pipe.go", 1), http.StatusForbidden, root)
	}()
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("the answer waits for the pipe")
	}
}
