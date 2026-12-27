package manifest

import (
	"fmt"
	"strconv"
	"strings"
)

// Arrival is a package with files that came from other directories within the window of the history.
type Arrival struct {
	Package string
	// Files is how many it has, and From where some came from, the directory of the most of them first.
	Files int
	From  []Origin
	// Is has the commits that count for its volatility, and WouldBe those without the ones that changed these files where they were or, where
	// these do not count, with them.
	Is, WouldBe Volatility
}

// Origin is a directory that this number of files came from, some of them changed by the commit that moved them.
type Origin struct {
	Directory      string
	Files, Changed int
}

// Volatility is a level with the commits that give it. It is empty when these are not enough to tell, as IsCut says that there may be more.
type Volatility struct {
	Commits int
	Level   string
	IsCut   bool
}

// What closes each of the two notes: why a file that moved is no fact. Neither has a name in it.
const (
	InferredMoves = "Git keeps no moves: this is inferred, from the files that a commit removed and added, with the same text, or with the same name and nearly all of the lines, " +
		"where no other file of the project had them. One that got another name and another package clause counts only as the one file that left its directory and the one that came."
	DoubtfulMoves = "Git keeps no moves, and these may be other files: they have the same name and most of the lines, or lines that another file of the project had too, as in packages of one template."
)

// arrivals says of these packages where files of them came from, and what would be another volatility without the commits that they had there.
func arrivals(packages []Arrival, in Naming) string {
	if len(packages) == 0 {
		return ""
	}
	whose := "its"
	if len(packages) > 1 {
		whose = "their"
	}
	return counted(len(packages), "package has", "packages have") + " files that came from another directory within the window of the history, and " + whose +
		" volatility counts the commits that changed them there, without which it would be another: " + eachOf(packages, in, " without them") + ". " + InferredMoves
}

// arrivalsNotCounted says the same of those that would have another volatility with these commits.
func arrivalsNotCounted(packages []Arrival, in Naming) string {
	if len(packages) == 0 {
		return ""
	}
	return counted(len(packages), "package has", "packages have") + " files that may have come from another directory within the window of the history, and would have " +
		"another volatility with the commits that changed them there, which neither it nor the grade counts: " + eachOf(packages, in, " with them") + ". " + DoubtfulMoves
}

func eachOf(packages []Arrival, in Naming, how string) string {
	told := make([]string, 0, maxNames+1)
	for _, each := range packages[:min(maxNames, len(packages))] {
		told = append(told, fmt.Sprintf("%s, with %s, has %s, and would have %s%s", in.Name(each.Package), cameFrom(each, in), each.Is, each.WouldBe, how))
	}
	if more := len(packages) - maxNames; more > 0 {
		told = append(told, "and "+strconv.Itoa(more)+" more")
	}
	return strings.Join(told, "; ")
}

// cameFrom is how many of the files of a package came from each directory.
func cameFrom(to Arrival, in Naming) string {
	var from []string
	for at, each := range to.From[:min(maxNames, len(to.From))] {
		number := strconv.Itoa(each.Files)
		switch {
		case each.Files == to.Files && to.Files == 1:
			number = "its only file"
		case each.Files == to.Files:
			number = "all its " + number + " files"
		case at == 0:
			number += " of its " + strconv.Itoa(to.Files) + " files"
		}
		text := number + " from " + in.Name(each.Directory)
		if each.Changed > 0 {
			text += " (" + strconv.Itoa(each.Changed) + " with changes)"
		}
		from = append(from, text)
	}
	if more := len(to.From) - maxNames; more > 0 {
		from = append(from, "others from "+counted(more, "more directory", "more directories"))
	}
	if last := len(from) - 1; last > 0 {
		return strings.Join(from[:last], ", ") + " and " + from[last]
	}
	return from[0]
}

func (v Volatility) String() string {
	commits, level := counted(v.Commits, "commit", "commits"), v.Level
	if v.IsCut {
		commits = "at least " + commits
	}
	if level == "" {
		level = "not known"
	}
	return commits + " (" + level + ")"
}

// namesOfArrivals are those of the packages.
func namesOfArrivals(packages []Arrival) []string {
	var names []string
	for _, each := range packages {
		names = append(names, each.Package)
	}
	return names
}
