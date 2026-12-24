package main

import (
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/output"
)

// addHotspots declares the flags of the hotspots.
func (r *request) addHotspots(flags *pflag.FlagSet) {
	flags.Var(optional{number{1, func(n int) { r.hotspots = &n }}}, "hotspots",
		"print the `N` packages to look at first: those whose issues weigh the most (8 each\n"+
			"Critical one, 4 each High one and 2 each Medium one) and, among equals, those\n"+
			"whose change may reach the most packages (default: the report; without N, the\n"+
			"first five, and the first ten with --json)")
	flags.Lookup("hotspots").NoOptDefVal = noNumber
	flags.BoolVar(&r.verbose, "verbose", false,
		"with --hotspots, explain each issue in the text: what it means, why it is a problem\nand what to check before changing the code")
}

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

// hotspotsOf is what writes the first packages to look at, as a text or as a document.
func hotspotsOf(asked *request, summary output.Summary) func(io.Writer) error {
	hotspots := output.Hotspots{Summary: summary, Count: *asked.hotspots, All: asked.all, Verbose: asked.verbose}
	if asked.json {
		return output.HotspotsJSON{Hotspots: hotspots, Version: ownVersion()}.Write
	}
	return hotspots.Write
}
