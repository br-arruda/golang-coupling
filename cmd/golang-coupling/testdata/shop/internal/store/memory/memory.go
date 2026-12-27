// Package memory keeps the records while the program runs.
package memory

import "example.com/shop/internal/store"

// Memory is a store that forgets everything at the end.
type Memory struct{ records []store.Record }

// New is an empty store.
func New() *Memory { return &Memory{} }

// Put keeps a record.
func (m *Memory) Put(record store.Record) { m.records = append(m.records, record) }
