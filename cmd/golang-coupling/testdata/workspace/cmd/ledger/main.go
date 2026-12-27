// Command ledger adds an entry.
package main

import (
	"fmt"
	"os"

	"example.com/ledger/api"
	"example.com/ledger/internal/store"
	"example.org/log"
)

func main() {
	logger := log.New(os.Stderr)
	fmt.Println(store.Add(api.Entry{Account: "cash", Log: logger}))
}
