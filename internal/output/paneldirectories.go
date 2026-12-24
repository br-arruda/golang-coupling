package output

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// panelDirectory is a directory with more than one package below it, as a page shows it: what is in it, and what ties it to
// the rest of the project. The first of the list is the analyzed one, which has nothing outside it.
type panelDirectory struct {
	// Path is from the analyzed directory, and empty for that one.
	Path string `json:"path"`
	// Packages is how many were read below it, its own with them.
	Packages int `json:"packages"`
	// NotRead is how many more there are of which nothing but what uses them is known, so that Out may be more than told.
	NotRead int `json:"not_read,omitempty"`
	// Entries are its own package, if it has one, and then what is below it, by name.
	Entries []panelEntry `json:"entries"`
	// Out is how many packages outside the directory those below it depend on, and In how many depend on them.
	Out        int         `json:"couplings_out"`
	In         int         `json:"couplings_in"`
	DependsOn  []panelPart `json:"depends_on"`
	Dependents []panelPart `json:"depended_on_by"`
}

// panelPlace is a package or a directory, by its place in the list of the document that has it.
type panelPlace struct {
	Package   *int `json:"package,omitempty"`
	Directory *int `json:"directory,omitempty"`
}

type panelEntry struct {
	// Label is the path from the directory that has the entry, and "." for its own package.
	Label string `json:"label"`
	panelPlace
}

// panelPart is where some of the packages are that a directory is tied to, with how many they are. It is an entry of the
// directory at which the two paths part, so that both ends of a tie are rows of one table.
type panelPart struct {
	panelPlace
	Packages int `json:"packages"`
}

// directoryNode is a directory on the way to a package.
type directoryNode struct {
	path string
	// own is the place of its own package, negative when it has none.
	own   int
	below map[string]*directoryNode
}

func newDirectoryNode(path string) *directoryNode {
	return &directoryNode{path: path, own: -1, below: map[string]*directoryNode{}}
}

// put puts the package of this place in the directory with this path from the node.
func (n *directoryNode) put(path string, place int) {
	for element := range strings.SplitSeq(path, "/") {
		if element == "." {
			break
		}
		next := n.below[element]
		if next == nil {
			next = newDirectoryNode(strings.TrimPrefix(n.path+"/"+element, "/"))
			n.below[element] = next
		}
		n = next
	}
	n.own = place
}

// first is the node, or the first one below it that holds more than the way to another.
func (n *directoryNode) first() *directoryNode {
	for n.own < 0 && len(n.below) == 1 {
		for _, only := range n.below {
			n = only
		}
	}
	return n
}

// step is one of the entries that lead to a package: the directory that has it, and its place among those that it has.
type step struct{ directory, entry int }

// directoryTree makes the list of the directories, and keeps for each package the steps from the analyzed one.
type directoryTree struct {
	packages    []panelPackage
	directories []panelDirectory
	steps       [][]step
}

func directoriesWith(packages []panelPackage) []panelDirectory {
	root := newDirectoryNode("")
	for place, each := range packages {
		root.put(each.Path, place)
	}
	tree := directoryTree{packages: packages, steps: make([][]step, len(packages))}
	tree.add("", root.first())
	tree.tie()
	return tree.directories
}

// add puts in the list a directory with what the node has, and gives its place and the packages below it.
func (t *directoryTree) add(path string, node *directoryNode) (place int, below []int) {
	place = len(t.directories)
	t.directories = append(t.directories, panelDirectory{Path: path, Entries: []panelEntry{}})
	put := func(label string, at panelPlace, packages []int) {
		of := &t.directories[place]
		for _, pkg := range packages {
			t.steps[pkg] = append([]step{{place, len(of.Entries)}}, t.steps[pkg]...)
			if t.packages[pkg].NotRead {
				of.NotRead++
			} else {
				of.Packages++
			}
		}
		of.Entries = append(of.Entries, panelEntry{Label: label, panelPlace: at})
		below = append(below, packages...)
	}
	if node.own >= 0 {
		put(".", panelPlace{Package: &node.own}, []int{node.own})
	}
	for _, name := range slices.Sorted(maps.Keys(node.below)) {
		next := node.below[name].first()
		label := strings.TrimPrefix(strings.TrimPrefix(next.path, path), "/")
		if len(next.below) == 0 {
			put(label, panelPlace{Package: &next.own}, []int{next.own})
			continue
		}
		directory, packages := t.add(next.path, next)
		put(label, panelPlace{Directory: &directory}, packages)
	}
	return place, below
}

// ties are, for a directory, the packages that it is tied to, by the entry that they are under.
type ties map[step]map[int]bool

func (t ties) add(at step, pkg int) {
	if t[at] == nil {
		t[at] = map[int]bool{}
	}
	t[at][pkg] = true
}

// tie tells each directory what the packages below it depend on outside it, and what depends on them.
func (t *directoryTree) tie() {
	out, in := make([]ties, len(t.directories)), make([]ties, len(t.directories))
	for i := range t.directories {
		out[i], in[i] = ties{}, ties{}
	}
	for source, each := range t.packages {
		for _, target := range each.DependsOn {
			from, to := t.steps[source], t.steps[target]
			parting := 0
			for from[parting] == to[parting] {
				parting++
			}
			for _, inside := range from[parting+1:] {
				out[inside.directory].add(to[parting], target)
			}
			for _, inside := range to[parting+1:] {
				in[inside.directory].add(from[parting], source)
			}
		}
	}
	for i := range t.directories {
		of := &t.directories[i]
		of.Out, of.DependsOn = t.parts(out[i])
		of.In, of.Dependents = t.parts(in[i])
	}
}

// parts gives how many packages there are in the ties, and the entries that they are under, from the one with the most.
func (t *directoryTree) parts(of ties) (packages int, parts []panelPart) {
	for _, count := range of {
		packages += len(count)
	}
	places := slices.SortedFunc(maps.Keys(of), func(a, b step) int {
		return cmp.Or(cmp.Compare(len(of[b]), len(of[a])), strings.Compare(t.pathOf(a), t.pathOf(b)))
	})
	return packages, listOf(places, func(at step) panelPart {
		return panelPart{panelPlace: t.directories[at.directory].Entries[at.entry].panelPlace, Packages: len(of[at])}
	})
}

func (t *directoryTree) pathOf(at step) string {
	entry := t.directories[at.directory].Entries[at.entry]
	if entry.Package != nil {
		return t.packages[*entry.Package].Path
	}
	return t.directories[*entry.Directory].Path
}
