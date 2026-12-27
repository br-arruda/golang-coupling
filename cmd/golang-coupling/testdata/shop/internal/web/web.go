// Package web answers the requests of the customers.
package web

import (
	"net/http"

	"example.com/shop/internal/audit"
	"example.com/shop/internal/order"
	"example.com/shop/internal/pricing"
)

// Serve answers until the program ends.
func Serve(book order.Book) {
	http.HandleFunc("/sale", func(http.ResponseWriter, *http.Request) {
		pricing.Discount = 0.5
		audit.Note("the sale started")
	})
	http.HandleFunc("/buy", func(http.ResponseWriter, *http.Request) { book.Place("a lamp", 1000, 1) })
	_ = http.ListenAndServe(":8080", nil)
}
