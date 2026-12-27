// Package report prints the entries.
package report

import (
	"strings"

	"example.com/ledger/api"
	"example.net/table"
	"example.org/log"
)

// Print writes an entry in a table.
func Print(entry api.Entry) string {
	entry.Log.Info("printed")
	log.Default().Info("printed")
	return strings.TrimSpace(table.Of(entry.Account))
}
