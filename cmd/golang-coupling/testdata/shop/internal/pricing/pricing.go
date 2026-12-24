// Package pricing decides what an order costs.
package pricing

// Discount is the share taken from every price, from 0 to 1.
var Discount float64

// Price is an amount in cents.
type Price struct{ Cents int }

// Of is the price of a number of things.
func Of(cents, quantity int) Price {
	return Price{Cents: int(float64(cents*quantity) * (1 - Discount))}
}
