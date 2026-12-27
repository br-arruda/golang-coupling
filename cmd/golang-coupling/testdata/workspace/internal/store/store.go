// Package store keeps the entries.
package store

import (
	"example.com/ledger/api"
	"example.org/log/sink"
	"example.org/sql"
	"example.org/sql/driver"
)

func init() { driver.Timeout = 3 } // seconds

// Add keeps an entry.
func Add(entry api.Entry) error {
	sink.Flush()
	return sql.Exec(sql.Statement{Text: "insert", Limit: 1}, entry.Account, entry.Cents)
}
