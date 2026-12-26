package analysis

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// The names of a package may use one another in any way, and the ones that are asked for come in any order. A walk from each says what is right.
func TestWhatEachNameReachesIsWhatAWalkFromItFinds(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		names := make([]string, 1+random.IntN(90))
		for i := range names {
			names[i] = fmt.Sprintf("n%02d", i)
		}
		users := map[string][]string{}
		for range random.IntN(2 * len(names)) {
			of := names[random.IntN(len(names))]
			users[of] = append(users[of], names[random.IntN(len(names))])
		}
		shown := slices.DeleteFunc(slices.Clone(names), func(string) bool { return random.IntN(4) == 0 })
		reach := reachIn(func(name string) []string { return users[name] }, shown)
		for range names {
			from := []string{names[random.IntN(len(names))], names[random.IntN(len(names))]}
			seen, left := map[string]bool{}, slices.Clone(from)
			for len(left) > 0 {
				next := left[0]
				left = left[1:]
				if !seen[next] {
					seen[next] = true
					left = append(left, users[next]...)
				}
			}
			want := slices.DeleteFunc(slices.Clone(shown), func(name string) bool { return !seen[name] })

			if got := reach.shownFrom(from); !slices.Equal(got, want) {
				t.Fatalf("with the users %v, %v are used by %v, want %v", users, from, got, want)
			}
		}
	}
}
