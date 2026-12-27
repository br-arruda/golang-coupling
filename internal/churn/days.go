package churn

// secondsOfADay divide the date of a commit, which git writes in seconds in UTC and with no leap second.
const secondsOfADay = 24 * 60 * 60

// commit is one of the window, by its name, with the day in UTC of the date that puts it there. A day is its number from
// the first of 1970, which is the same wherever the history is read.
type commit struct {
	name string
	day  int64
}

// directoryOnDay is a directory that a commit of that day changed.
type directoryOnDay struct {
	directory string
	day       int64
}

// countDays adds this day to each directory of which it was not seen yet.
func (h *History) countDays(seen map[directoryOnDay]bool, directories []string, day int64) {
	for _, directory := range directories {
		if on := (directoryOnDay{directory, day}); !seen[on] {
			seen[on] = true
			h.DirectoryDays[directory]++
		}
	}
}
