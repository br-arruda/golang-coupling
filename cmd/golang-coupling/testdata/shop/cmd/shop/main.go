// Command shop serves the shop.
package main

import (
	"example.com/shop/internal/order"
	"example.com/shop/internal/store/memory"
	"example.com/shop/internal/web"
)

func main() {
	web.Serve(order.Book{Orders: memory.New()})
}
