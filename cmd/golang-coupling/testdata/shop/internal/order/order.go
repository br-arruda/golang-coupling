// Package order keeps what was bought.
package order

import (
	"example.com/shop/internal/pricing"
	"example.com/shop/internal/store"
)

// Book is where the orders are.
type Book struct{ Orders store.Store }

// Place keeps an order and gives what it costs.
func (b Book) Place(name string, cents, quantity int) int {
	price := pricing.Of(cents, quantity)
	b.Orders.Put(store.Record{Name: name, Cents: price.Cents})
	return price.Cents
}
