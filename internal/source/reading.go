package source

import (
	"cmp"
	"maps"
	"reflect"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// readForAny reads the packages once and, where an import may be of more than one of them, once more with each of the others in its place.
// All that one of these readings tells of the couplings counts, as nothing tells which one is right. What a reading lacks counts only
// when all of them lack it.
func (o Options) readForAny(found *discovery.Discovery) *Reading {
	var all *Reading
	left, isRead := []string{""}, map[string]bool{}
	undecided := map[importedBy]choice{}
	for len(left) > 0 {
		preferred := left[0]
		left = left[1:]
		if isRead[preferred] {
			continue
		}
		isRead[preferred] = true
		reading, open := o.readWith(found, preferred)
		if all == nil {
			all = reading
		} else {
			all.join(reading)
		}
		maps.Copy(undecided, open)
		for _, of := range open {
			for _, each := range of.among[1:] { // the first reading has the first one
				left = append(left, each.Path)
			}
		}
		slices.Sort(left)
	}
	places := map[string]bool{}
	for _, at := range slices.SortedFunc(maps.Keys(undecided), func(a, b importedBy) int {
		return cmp.Or(cmp.Compare(a.module, b.module), cmp.Compare(a.written, b.written))
	}) {
		var among []string
		for _, each := range undecided[at].among {
			places[each.Dir] = true
			among = append(among, each.Path)
		}
		all.Project.TakeForAny(coupling.Choice{By: undecided[at].by, Among: among}, at.written)
	}
	all.Undecided = slices.Sorted(maps.Keys(places))
	return all
}

// join adds what another reading of the same files tells.
func (r *Reading) join(other *Reading) {
	r.Project.Join(other.Project)
	r.Cycles = append(r.Cycles, slices.DeleteFunc(slices.Clone(other.Cycles), func(each []string) bool {
		return slices.ContainsFunc(r.Cycles, func(one []string) bool { return slices.Equal(one, each) })
	})...)
	slices.SortFunc(r.Cycles, slices.Compare)
	r.Unread = append(r.Unread, other.Unread...)
	slices.SortFunc(r.Unread, discovery.Unread.Compare)
	r.Unread = slices.Compact(r.Unread)
	r.OutsideNotRead = r.OutsideNotRead || other.OutsideNotRead
	r.Unchecked = slices.Compact(slices.Sorted(slices.Values(slices.Concat(r.Unchecked, other.Unchecked))))
	r.NeedTests = slices.DeleteFunc(r.NeedTests, func(each string) bool { return !slices.Contains(other.NeedTests, each) })
	r.ManyPrograms = slices.DeleteFunc(r.ManyPrograms, func(each string) bool { return !slices.Contains(other.ManyPrograms, each) })
	r.Literals = literalsInOrder(slices.Concat(r.Literals, other.Literals))
	maps.Copy(r.Unkeyed, other.Unkeyed)
	maps.Copy(r.Embedded, other.Embedded)
	maps.Copy(r.Embedding, other.Embedding)
	r.Undeclared = inBoth(r.Undeclared, other.Undeclared, func(each Undeclared) string { return each.Package }, func(each Undeclared) int { return len(each.Names) })
	addUsers(r.Inside, other.Inside)
	addUsers(r.Beside, other.Beside)
	maps.Copy(r.InField, other.InField)
	maps.Copy(r.Constraints, other.Constraints)
	r.TypeErrors = inBoth(r.TypeErrors, other.TypeErrors, func(each TypeErrors) string { return each.Package }, func(each TypeErrors) int { return each.Count })
	for _, each := range []struct{ of, more *[]Untied }{{&r.Untied, &other.Untied}, {&r.Alone, &other.Alone}, {&r.Missing, &other.Missing}} {
		*each.of = inBoth(*each.of, *each.more, func(one Untied) string { return one.File }, func(one Untied) int { return one.Names })
	}
	r.Lost = slices.DeleteFunc(r.Lost, func(each Lost) bool { return !slices.Contains(other.Lost, each) })
	onlyInBoth(r.MayUse, other.MayUse)
	onlyInBoth(r.Variables, other.Variables)
	onlyInBoth(r.Constants, other.Constants)
	onlyInBoth(r.Formulas, other.Formulas)
	onlyInBoth(r.Lengths, other.Lengths)
	onlyInBoth(r.Numbers, other.Numbers)
}

// addUsers adds to the users of each name those that it does not have.
func addUsers[T comparable](own, others map[TypeName][]T) {
	for name, users := range others {
		for _, each := range users {
			if !slices.Contains(own[name], each) {
				own[name] = append(own[name], each)
			}
		}
	}
}

// inBoth are those of the first list that are of something that the second list has too, each with the lower count of the two.
func inBoth[T any](own, others []T, of func(T) string, count func(T) int) []T {
	var both []T
	for _, each := range own {
		if at := slices.IndexFunc(others, func(one T) bool { return of(one) == of(each) }); at >= 0 {
			both = append(both, slices.MinFunc([]T{each, others[at]}, func(a, b T) int { return cmp.Compare(count(a), count(b)) }))
		}
	}
	return both
}

// onlyInBoth leaves in the first map what the second one has too, with the same value.
func onlyInBoth[K comparable, V any](own, others map[K]V) {
	maps.DeleteFunc(own, func(key K, value V) bool {
		other, isThere := others[key]
		return !isThere || !reflect.DeepEqual(value, other)
	})
}
