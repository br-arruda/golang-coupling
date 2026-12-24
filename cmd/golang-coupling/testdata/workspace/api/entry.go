// Package api is what the ledger offers to others.
package api

import "example.org/log"

// Entry is a line of the ledger.
type Entry struct {
	Account string
	Cents   int
	Log     log.Logger
}
