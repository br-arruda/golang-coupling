//go:build unix

package main

import (
	"os"
	"syscall"
)

// endingSignals are those that end a Go program by default and that it can hear: a closed terminal sends the first. Go
// passes over the others that would end a program in another language, and lets nobody hear those of its own faults.
var endingSignals = []os.Signal{syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGABRT, syscall.SIGTERM}
