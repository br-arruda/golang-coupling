package source_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// The lengths in what an unread type is given are checked one by one. What each of them takes must not grow with how many there are, as with
// a copy of the package for each. It is counted by the bytes that the reading asks for, and not by a clock, so no other test runs beside it.
func TestTheReadingOfManyLengthsInATypeThatWasNotReadGrowsWithTheirNumber(t *testing.T) {
	bytesFor := func(count int) uint64 {
		var code strings.Builder
		code.WriteString("package a\n\nimport \"example.org/ext\"\n")
		for i := range count {
			_, _ = fmt.Fprintf(&code, "\nconst c%d = %d\n\nfunc F%d(ext.G[[c%d]int]) {}\n", i, i, i, i)
		}
		found := find(t, write(t, map[string]string{"go.mod": "module m\n", "a/a.go": code.String()}))
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		reading := source.Read(found)
		runtime.ReadMemStats(&after)
		if got := len(reading.Numbers["a/a.go"]); got != count {
			t.Fatalf("the reading has %d lengths, want %d", got, count)
		}
		return after.TotalAlloc - before.TotalAlloc
	}

	const few, times = 300, 8

	one, many := bytesFor(few), bytesFor(few*times)

	if many > 2*times*one {
		t.Errorf("%d lengths take %d bytes and %d times as many take %d, which is %.1f times as much, want about the times of the lengths", few, one, times, many, float64(many)/float64(one))
	}
}
