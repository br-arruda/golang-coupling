package main

import (
	"fmt"
	"strconv"
)

// optional is the value of a flag that may go without its number, which is then told as 0.
type optional struct{ number }

// noNumber is what pflag gives to the flag when nothing follows it.
const noNumber = "true"

// Set is called by pflag with what follows the flag, if anything does.
func (o optional) Set(text string) error {
	if text == noNumber {
		o.take(0)
		return nil
	}
	return o.number.Set(text)
}

// howToJoinNumber ends the error of a path that does not exist and reads as the number that a flag was left without, as
// "--hotspots 3" gives it. It is empty for any other.
func (r *request) howToJoinNumber() string {
	if number, err := strconv.ParseUint(r.path, 10, 31); err != nil || number == 0 {
		return ""
	}
	for _, each := range []struct {
		given      *int
		flag, asks string
	}{
		{r.hotspots, "hotspots", "that number of packages"},
		{r.history, "history", "up to that number of commits"},
	} {
		if each.given != nil && *each.given == 0 {
			return fmt.Sprintf("; to ask for %s, join it to the flag: --%s=%s", each.asks, each.flag, r.path)
		}
	}
	return ""
}
