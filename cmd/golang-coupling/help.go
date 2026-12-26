package main

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/pflag"
)

func usage(flags *pflag.FlagSet) string {
	return fmt.Sprintf(`Usage:
  %s [flags] [path]

Analyzes the coupling between the packages of a Go project and prints a report in Markdown: a grade,
and each issue with why it matters and what to do about it. With --summary, it prints a short text, and
with --json a document for a program.
The path is a directory in a Go module, or with modules below it (default: the current directory).
It may end in /... as for the go command: ./... is the current directory with all that is below it.

With --check, it prints a quality gate, for a pipeline: it exits with 0 when the project passes and with 1
when it does not. The gate asks for a grade of C or better and for no Critical issue. Each of --min-grade,
--max-critical and --fail-on changes only what it names; --min-grade F accepts every grade.
No gate passes on code that could not be read whole, whatever the flags ask for: a file that cannot be read, a
test too, or that does not parse, a go.mod or a go.work that cannot be read or that Go refuses, a package with
an error of types that comes from its own code, or on which the checker of Go itself fails, or a directory with
files of two packages. What a test that can be read has in it, a file for another system or behind a tag, one
that the configuration leaves out, a go.mod that the build does not read and a package that is not there do
not fail it by themselves.
Code that could not be read whole also makes the grade a B at best, and the reason of the grade says so.

A file that came to a package from another directory within the window of --git-months, with the same text or with
the same name and nearly all of its lines, which no other file had, brings the commits that it had there: they
count for both packages. Git keeps no moves, so this is inferred, and not every move is found: of most files that
got another name, of one split or joined and of a move made in two commits only a comparison with --baseline tells.
Where the volatility of a package is another by them, a note says so, with where its files came from and the
commits and the level with and without them. Another note says where it would be another by the commits of files
that may be the same and are not counted: there a grade that is better after a move may come from the move alone.

With --baseline, it analyzes the path also as it was at a revision of git, and prints what changed: the
grade, the balance score of the couplings, and each issue that is new, resolved or worsened. It writes nothing
in the repository.
With --baseline-tree too, what git does not have of that revision, as the code that is generated, is read from
a directory where the project made it again: the revision checked out there, with its own generator run. Every
file that git has at the revision has to be there as git has it, or the command names what is not and exits
with 1. Without the flag, that code is taken as it is now. The command runs nothing of the project, and writes
nothing in the directory.
With --check too, the gate is a ratchet: it fails only on an issue of the severity of --fail-on or above,
High when it is not given, that is new or rose to that severity. One that only grew within the severity
that it had is counted as worsened, and does not fail it. Code of now that could not be read whole does, and code
of the revision does not: an issue that it hides is told as new.

With --trace, it follows a function, a type, a constant, a variable, or a method or a field with its type in
front, across the packages: Client.Do. A name that several packages declare is told for each. Its package may
be in front, named as for --impact: store.New, internal/store.Client.Do or example.com/shop/internal/store.New.
The command exits with 1 when nothing declares the name.

With --history, it analyzes the path at commits of the branch that is checked out, spread across the window of
--git-months: of those that changed a Go file or a go.mod in it, tests aside, the oldest, the newest and others
between them. Each has the configuration of now and the history that it had on its day. What is not committed
is in none, but for what no commit has, as the code that git ignores, which is in each as it is now. It writes
nothing in the repository.

With --changed-since, it tells what the working tree changed from a revision of git, with what is staged, what
is not and the new files. First come the issues that are new, worsened or resolved, the same as with --baseline:
those of a package that changed, and then the others, each with why it is there. The command exits with 0 all
the same; the gate is --check --baseline. Then come, for each package, the functions, types, methods, fields,
constants and variables that were added, removed, changed in what other packages see, or changed only inside.
Under each that is not new and that other packages can see are its uses in them: those of now or, for one that
was removed, those at the revision and those that are left. Where no use was found, it says what could hide one.
It names the packages whose tests may cover the change, as candidates, with the go test command that runs them.
What changed in a package is followed by name to what uses it there, and then from package to package: those that
use a name which is as it was, and which may behave otherwise, are a list apart, with a command of its own. That is
weaker evidence, and no issue, grade nor gate takes it. It runs no test. It writes nothing in the repository.

With --agent, it prints one JSON document for a coding agent, short enough to be read whole: the review of
--changed-since, or with --focus a package that is about to change, of which nothing is told as changed: the
issues that it has now, those of the package alone and those that it has with others, and each name that others
can use, those with the most users first, with its users and the packages whose tests may cover it. Each list has
a limit, and says how many entries it left out; what was not analyzed is all there. The names of the project are
in fields of their own or between quotes, as data; no comment and no text of the source is in it. It runs nothing,
and approves nothing.

With either of the two, it reads the rules that packages share, which a person writes in .coupling-context.toml, as
the code may not show them. For each rule of a package that changed, or that is in focus, it names the other
packages that the file says share it, and what the file names to verify it, which it neither reads nor runs. Of a
rule that names nothing it asks which check would catch a break. What is declared there is told as that, apart from
what was found in the code, and changes no issue, no score, no grade and no gate. No other output reads the file.
The file may also have decisions that a person recorded: the packages, the reason, the evidence, the options that
were rejected, and what brings each back: changed, new-issue, worsened-issue and cross-team. A review says of each
decision that the change touches that it is to review, with what brought it back; that it is not known, with what
was missing to check it; or that it is kept, only when each of these was checked and none happened. The issues are
those that the review tells, and a decision excuses none. The evidence is not read. With --focus, the decisions of
the package come with no answer, as nothing changed yet.

A review also tells where a change crosses to code that others own: for each package, the names that changed and
that files of other owners use, with the owners of both sides, and once who owns code that uses a changed name and
no changed file. With --focus, it does the same for the names of the package. The owners are those
of CODEOWNERS, where GitHub looks for it: .github, the root of the repository and docs, where the last pattern that
matches a file decides; the components of .coupling-context.toml go over it. Where nobody can tell who owns a file,
it says that it is not known. A use of others is no issue, and changes no score, no grade and no gate. Nobody is
looked up, and no network is used.

With --web, it shows the analysis in the browser: the grade with its reason, every issue with the lines of code
that it rests on, the packages by directory with what ties them, what a change of one may reach, those to look at
first, what was not analyzed, and the whole report. The panel is served by the command itself, on this machine
alone and with no network, until Ctrl+C ends it. It shows the project as it was when the command started.

Flags:
%s`, name, descriptions(flags))
}

// descriptions are in place of those of pflag, which show "[=true|false]" after each flag that takes no value.
func descriptions(flags *pflag.FlagSet) string {
	var text strings.Builder
	columns := tabwriter.NewWriter(&text, 0, 0, 3, ' ', 0)
	flags.VisitAll(func(flag *pflag.Flag) {
		short := "    "
		if flag.Shorthand != "" {
			short = "-" + flag.Shorthand + ", "
		}
		value, description := pflag.UnquoteUsage(flag)
		form := strings.TrimSpace(flag.Name + " " + value)
		if value != "" && flag.NoOptDefVal != "" {
			form = fmt.Sprintf("%s[=%s]", flag.Name, value)
		}
		_, _ = fmt.Fprintf(columns, "  %s--%s\t%s\n", short, form, strings.ReplaceAll(description, "\n", "\n\t"))
	})
	_ = columns.Flush() // a strings.Builder refuses nothing
	return text.String()
}
