// Package audit tells what happened. Nothing is declared of it, so its volatility is not known.
package audit

import "log"

// Note writes what happened.
func Note(what string) { log.Print(what) }
