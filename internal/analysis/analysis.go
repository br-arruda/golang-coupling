package analysis

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// Options is what the caller asks of an analysis.
type Options struct {
	// Path is the directory to analyze.
	Path string
	// Typed is the path in the form that the person gave it, for the errors to name it so; when it is empty, it is Path.
	Typed string
	// ConfigurationFile is the one to read; when it is empty, it is the nearest from the analyzed directory upward.
	ConfigurationFile string
	// TellsContext is for the review of a change and for the focus on a package, which tell the rules and the decisions that a person wrote for
	// who makes the change. ContextFile is the file that has them; when it is empty, it is the nearest from the analyzed directory upward. Nothing
	// that is judged reads them, so an analysis that does not ask for them does not open the file.
	TellsContext bool
	ContextFile  string
	// Months is the window of the history before Present; 0 stands for churn.DefaultMonths.
	Months int
	// WithoutHistory turns the history off.
	WithoutHistory bool
	// AllIssues lists the Low issues too.
	AllIssues bool
	// MaxDependencies and MaxDependents win over the limits of the configuration, unless they are nil.
	MaxDependencies, MaxDependents *uint
	// Present is the moment at which the window ends. It is given so that the same analysis can be repeated.
	Present time.Time
	// NotCompared says that no analysis of a revision is compared with this one, which then does not work out what only that asks.
	NotCompared bool
	// followsInside is FollowsInside of the reading.
	followsInside bool
	// tellsUndeclared is TellsUndeclared of the reading.
	tellsUndeclared bool
	// now is what was found in the directory now, for the analysis of a revision that is compared with it.
	now *discovery.Discovery
}

// Analysis is all that an output needs to know of a directory.
type Analysis struct {
	// Name is the import path of the analyzed directory in the module that holds it, or the name of the directory when no
	// module does.
	Name string
	// Root is the absolute path of the directory whose files were read, with no link in it. Every file of the project is told
	// by its path from there.
	Root string
	// Files is the number of Go files that the packages of the project are made of.
	Files   int
	Project *coupling.Project
	Report  balance.Report
	// History is how much was read of it.
	History balance.History
	// CoChanges are the source files of two packages of the project that the same commits changed, the most often first,
	// whether or not the packages refer to each other. There is none when no history was read.
	CoChanges []balance.CoChange
	// Outside is what the packages of the project use outside it.
	Outside balance.Outside
	// Manifest is what was not looked at.
	Manifest manifest.Manifest
	// Unsure is what of now nobody can compare with the revision that this is the analysis of, as nobody knows where it was, or what
	// it was, for code that no revision has.
	Unsure balance.Unsure
	// Moves are the packages that are elsewhere since the revision that this is the analysis of, as what they declare shows.
	Moves coupling.InferredMoves
	// ConfigurationFile is the absolute path of the one that was read, empty when there was none.
	ConfigurationFile string
	// Platform is the one whose files were read, and Limits are those of the issues, whoever gave them.
	Platform string
	Limits   balance.Limits
	// repository is the root of the one of the analyzed directory, empty when there is none and for the analysis of a revision.
	repository string
	// found is what there was to read, absent what is known to lack in it, asked what else the reading was to tell, and reading what was read
	// of it.
	found   *discovery.Discovery
	absent  absent
	asked   source.Options
	reading *source.Reading
	// past is what was learned of the history, for another analysis of the same repository.
	past *past
	// facts are those of the manifest.
	facts manifest.Facts
	// context is what a person declares for who changes it, nil when nobody asked for it or there is none.
	context *config.Context
	// settings are the rules by which it was read.
	settings rules
	// notRead are the packages and the modules of the project that were not read, by their names.
	notRead []string
	// countedOfNone are the packages of now, by import path, with a file that no revision has and that counts for what its package uses,
	// as no tool is told to have written it, when this is the analysis of a revision.
	countedOfNone map[string]bool
}

// Run analyzes a directory. A path that is no directory of a Go module, one with no package to read and a configuration that
// cannot be read are errors.
func Run(options Options) (*Analysis, error) {
	opened, err := options.open()
	if err != nil {
		return nil, err
	}
	return options.runAt(opened)
}

// runAt analyzes what the checkout has at the place that was opened.
func (o Options) runAt(opened opened) (*Analysis, error) {
	past, place := newPast(), opened.place
	found, err := o.analyze(rules{opened.settings, place.Directory, place.Directory}, notCheckedOutOf(place), past,
		func(months int, present time.Time, partOf func(string) churn.Part) (history churn.History, err error) {
			past.history, err = place.Read(months, present, partOf)
			return past.history, err
		})
	if of, ok := errors.AsType[*discovery.DirectoryError](err); ok {
		err = &discovery.DirectoryError{Directory: place.Given, Why: of.Why}
	}
	if err != nil {
		return nil, err
	}
	found.repository = place.Root()
	found.declare(opened.context)
	return found, nil
}

// opened is the directory to analyze, with the configuration that applies to it and, when it is asked for, what a person declares for who
// changes it.
type opened struct {
	place    *churn.Place
	settings *config.Config
	context  *config.Context
}

// open finds the directory and reads the files that a person writes for it, before anything is analyzed. The configuration, the reading
// and the history get the directory in one form, so that a path of one is found in another.
func (o Options) open() (opened, error) {
	if o.Months < 0 {
		return opened{}, fmt.Errorf("a history of %d months: the number cannot be negative", o.Months)
	}
	place, err := churn.Locate(o.Path)
	if err != nil {
		return opened{}, err
	}
	settings, err := loadConfiguration(place.Directory, o.ConfigurationFile)
	if err != nil {
		return opened{}, cmp.Or(closedTo(place), err)
	}
	found := opened{place: place, settings: settings}
	if o.TellsContext {
		if found.context, err = config.LoadContext(place.Directory, withoutLinks(o.ContextFile)); err != nil {
			return opened{}, cmp.Or(closedTo(place), err)
		}
	}
	return found, nil
}

// analyze analyzes the tree of the rules, which lacks what the first function tells. The second one reads its history, and what
// is known of the past is not read again.
func (o Options) analyze(settings rules, lacks lacks, past *past, reader historyReader) (*Analysis, error) {
	found, err := discovery.Find(settings.read, settings.Excludes)
	if err != nil {
		return nil, err
	}
	found.StandsFor, found.Now = settings.analyzed, o.now
	absent := lacks(found)
	leaveOut(found, absent, settings)
	if len(found.Packages) == 0 {
		return nil, nothingIn(o.typed(), found)
	}
	asked := source.Options{NotCompared: o.NotCompared, FollowsInside: o.followsInside, TellsUndeclared: o.tellsUndeclared}
	reading := read(found, asked, settings)
	project := reading.Project
	partOf := partsOf(project, found.TestSupport, settings)
	history, noHistory := o.readHistory(reader, partOf)
	limits := o.limits(settings.Config)
	history.FollowFiles(partOf, &past.moves)
	DescribeVolatility(project, settings, history, noHistory)
	if settings.read == settings.analyzed || o.NotCompared {
		describeArrivals(project, found, history) // a revision that now is compared with is told without, as a comparison tells those of now
	}
	notDescribed := describeUsed(project, history, past, filesByDirectory(found), limits.Dependents)
	describeCompanions(project, history, limits.Dependencies)
	pairs := coChanges(found, history)
	tiesNotRead := countTied(project, history, past, pairs)
	together := coChangesOf(pairs)
	ofHistory := balance.History{
		Read: noHistory == nil, Months: o.months(), Cut: history.IsCut(), Counted: history.Counted, Wide: history.Wide,
	}
	facts := factsOf(settings, found, reading, history, noHistory)
	notRead := unreadIn(settings, found.Root, reading.Unread)
	project.SetPackagesNotRead(len(notRead.ofProject()), len(notRead.ofAnother))
	facts.LackingVersions = lackingIn(notDescribed)
	facts.TiesNotRead = tiesNotRead
	told := manifest.New(facts)
	report := balance.NewReport(project, issuesOf(project, limits, together), ofHistory, o.AllIssues, notReadWhole(told)...)
	return &Analysis{
		Name:              nameOf(found),
		Root:              settings.read,
		Files:             filesOf(found),
		Project:           project,
		Report:            report,
		History:           ofHistory,
		CoChanges:         together,
		Outside:           balance.OutsideOf(project, found.Requirements().For),
		Manifest:          told,
		ConfigurationFile: settings.File(),
		Platform:          facts.Platform,
		Limits:            limits,
		found:             found,
		absent:            absent,
		asked:             asked,
		reading:           reading,
		past:              past,
		facts:             facts,
		settings:          settings,
		notRead:           notRead.ofProject(),
	}, nil
}

// notReadWhole is the code that the manifest tells as not read whole, for the grade and the gates.
func notReadWhole(told manifest.Manifest) []balance.NotReadWhole {
	var all []balance.NotReadWhole
	for _, each := range told.NotReadWhole() {
		all = append(all, balance.NotReadWhole{Lacks: each.Lacks, Reason: strings.TrimSuffix(each.Text, ".")})
	}
	return all
}

// read reads what was found, and once more with each package that an import names in a directory that the search passes over. When
// there is code of the project that was not read, it reads what would be test support too.
func read(found *discovery.Discovery, asked source.Options, settings rules) *source.Reading {
	for {
		reading := asked.Read(found)
		if !found.TakeImported(reading.Unread, settings.Excludes) && !found.KeepAsProduct(reading.Unread) {
			return reading
		}
	}
}

// errTurnedOff is why there is no history when the caller wants none.
var errTurnedOff = errors.New("the history was turned off")

// loadConfiguration reads the named file, or the one that applies to the analyzed directory when none is named. The patterns
// start at the directory of the file, so its links are resolved as those of the analyzed path are.
func loadConfiguration(root, named string) (*config.Config, error) {
	return config.Load(root, withoutLinks(named))
}

// withoutLinks is a file by the directory that its links lead to, empty for none. One in a directory that cannot be resolved stays as
// it was typed, and reading it says why.
func withoutLinks(named string) string {
	if named == "" {
		return ""
	}
	directory, name := filepath.Split(named) // which keeps a ".." after a link, for the system to follow the link first
	place, err := churn.Locate(directory)
	if err != nil {
		return named
	}
	return filepath.Join(place.Directory, name)
}

// closedTo is the error of a directory that cannot be read or entered, and nil for any other. The search for the
// configuration is the first to meet one, and takes it for a file that cannot be read.
func closedTo(place *churn.Place) error {
	_, err := os.ReadDir(place.Directory)
	if err == nil {
		_, err = os.Stat(place.Directory + string(filepath.Separator) + ".")
	}
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		return &discovery.DirectoryError{Directory: place.Given, Why: fmt.Errorf("cannot be read: %w", failed.Err)}
	}
	return nil
}

// historyReader reads that number of months of a history before the present, by what part of the project each directory of the
// checkout is.
type historyReader func(months int, present time.Time, partOf func(directory string) churn.Part) (churn.History, error)

// readHistory gives the history, or the error that says why there is none, which does not stop the analysis.
func (o Options) readHistory(read historyReader, partOf func(directory string) churn.Part) (churn.History, error) {
	if o.WithoutHistory {
		return churn.History{}, errTurnedOff
	}
	return read(o.months(), o.Present, partOf)
}

// typed is the path for an error to name. A dot, or nothing, tells no one which directory it is, so that is told instead, as
// churn.Place does.
func (o Options) typed() string {
	if filepath.Clean(o.Path) == "." {
		if full, err := churn.WithoutLinks(o.Path); err == nil {
			return full
		}
	}
	return cmp.Or(o.Typed, o.Path)
}

func (o Options) months() int { return cmp.Or(o.Months, churn.DefaultMonths) }

// limits are those of the caller, and those of the configuration where the caller gives none.
func (o Options) limits(settings *config.Config) balance.Limits {
	limits := balance.Limits{Dependencies: settings.Thresholds.MaxDependencies, Dependents: settings.Thresholds.MaxDependents}
	if o.MaxDependencies != nil {
		limits.Dependencies = *o.MaxDependencies
	}
	if o.MaxDependents != nil {
		limits.Dependents = *o.MaxDependents
	}
	return limits
}

// nameOf is the import path that the analyzed directory has in the module that holds it, and the name of the directory
// when no module does.
func nameOf(found *discovery.Discovery) string {
	inside, err := filepath.Rel(found.Enclosing.Dir, found.Root)
	if found.Enclosing.Declared() == "" || err != nil {
		return filepath.Base(found.Root)
	}
	return path.Join(found.Enclosing.Declared(), filepath.ToSlash(inside))
}

func filesOf(found *discovery.Discovery) int {
	files := 0
	for _, each := range found.Packages {
		files += len(each.Files)
	}
	return files
}

func issuesOf(project *coupling.Project, limits balance.Limits, together []balance.CoChange) []balance.Issue {
	return slices.Concat(
		balance.Structure(project, limits),
		balance.StrongCouplings(project),
		balance.HiddenCouplings(project, together),
		balance.AccidentalVolatilities(project),
		balance.PrimitiveObsessions(project),
	)
}
