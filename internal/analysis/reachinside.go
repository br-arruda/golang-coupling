package analysis

// reachInside works out which names of a package reach others, by who uses each. It goes over each use once, whatever number of names is
// asked for: those that reach each other are taken as one, and what is reached from there is kept.
type reachInside struct {
	usersOf func(string) []string
	// shown are the names that are told, and place where each of them is there.
	shown []string
	place map[string]int
	// at are the names that were met, by the order in which they were, and open those of which the round is not known yet.
	at   map[string]*met
	open []*met
}

// met is a name on the way.
type met struct {
	order, lowest int
	isDone        bool
	// reaches has a bit for each of shown that it leads to. Names of one round, and those with one way out, share it.
	reaches []uint64
}

func reachIn(usersOf func(string) []string, shown []string) *reachInside {
	r := &reachInside{usersOf: usersOf, shown: shown, place: map[string]int{}, at: map[string]*met{}}
	for i, each := range shown {
		r.place[each] = i
	}
	return r
}

// shownFrom are those of shown that these names are, or that use one of them, by themselves or through others, in order.
func (r *reachInside) shownFrom(from []string) []string {
	var reaches []uint64
	for _, each := range from {
		reaches = r.with(reaches, r.meet(each).reaches)
	}
	var all []string
	for i, each := range r.shown {
		if reaches != nil && reaches[i/64]&(1<<(i%64)) != 0 {
			all = append(all, each)
		}
	}
	return all
}

// meet goes to a name and to all that use it, by the way of Tarjan: the names that lead back to one another end together.
func (r *reachInside) meet(name string) *met {
	if known := r.at[name]; known != nil {
		return known
	}
	is := &met{order: len(r.at), lowest: len(r.at)}
	r.at[name] = is
	first := len(r.open)
	r.open = append(r.open, is)
	if place, isShown := r.place[name]; isShown {
		is.reaches = make([]uint64, (len(r.shown)+63)/64)
		is.reaches[place/64] |= 1 << (place % 64)
	}
	for _, each := range r.usersOf(name) {
		user := r.meet(each)
		if !user.isDone {
			is.lowest = min(is.lowest, user.lowest)
		}
		is.reaches = r.with(is.reaches, user.reaches)
	}
	if is.lowest == is.order {
		for _, each := range r.open[first:] {
			each.isDone, each.reaches = true, is.reaches
		}
		r.open = r.open[:first]
	}
	return is
}

// with is what both have. Neither is changed, as each may be shared.
func (r *reachInside) with(one, other []uint64) []uint64 {
	if one == nil {
		return other
	}
	if other == nil {
		return one
	}
	isMore := false
	for i := range one {
		isMore = isMore || other[i]&^one[i] != 0
	}
	if !isMore {
		return one
	}
	both := make([]uint64, len(one))
	for i := range one {
		both[i] = one[i] | other[i]
	}
	return both
}
