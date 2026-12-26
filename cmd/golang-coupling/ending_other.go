//go:build !unix

package main

import (
	"os"
	"syscall"
)

// endingSignals are those that end a Go program by default and that it can hear. On Windows the first is Ctrl+C and
// Ctrl+Break, and the second is a closed terminal, the end of the session and that of the system.
var endingSignals = []os.Signal{os.Interrupt, syscall.SIGTERM}
