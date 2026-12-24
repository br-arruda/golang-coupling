// Package store says how a record is kept.
package store

// Record is what is kept of an order.
type Record struct {
	Name  string
	Cents int
}

// Store keeps records.
type Store interface{ Put(Record) }
