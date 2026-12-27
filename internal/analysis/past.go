package analysis

import (
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// past is what an analysis learned of the commits and of the old texts of a repository, for another analysis of it in the same
// run: the present and a revision have most of them in common. It goes by the names that git gives, each to one content alone,
// so that it answers what git and the code would. It is in the memory of the run, and never in a file.
type past struct {
	// history has what the commits changed. The window of it is the one of its own analysis.
	history churn.History
	// moves are those of the commits.
	moves churn.KnownMoves
	// exporter gives what the texts declare, and seen and inside are what it gave.
	exporter     source.Exporter
	seen, inside exportsOfTexts
	// tied and declared are what countTied found.
	tied     map[tiedAt]answer
	declared map[churn.Version]declared
}

func newPast() *past {
	return &past{seen: exportsOfTexts{}, inside: exportsOfTexts{}, tied: map[tiedAt]answer{}, declared: map[churn.Version]declared{}}
}

// read keeps what a version declares, nil for one that is no Go file.
func (p *past) read(version churn.Version, text string) {
	p.seen[version], p.inside[version], _ = p.exporter.Exports(text)
}

func (p *past) isRead(version churn.Version) bool {
	_, isRead := p.seen[version]
	return isRead
}

// declaredIn is all that a version of a file declares, nothing for no file and nil for one that is no Go file.
func (p *past) declaredIn(version churn.Version) map[string]string {
	if p.seen.isUnparsed(version) {
		return nil
	}
	return joined(p.seen[version], p.inside[version])
}
