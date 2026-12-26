package main

import (
	"errors"
	"strings"
	"testing"
)

func TestAnAnswerThatCannotBeWrittenIsAnError(t *testing.T) {
	for _, flag := range []string{"--help", "--version"} {
		var stderr strings.Builder

		status := run([]string{flag}, present, brokenWriter{}, &stderr)

		if want := "golang-coupling: the disk is full\n"; status != 1 || stderr.String() != want {
			t.Errorf("golang-coupling %s exited %d, error output %q; want 1 and %q", flag, status, stderr.String(), want)
		}
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("the disk is full") }
