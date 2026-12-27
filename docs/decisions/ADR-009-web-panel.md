# ADR-009 — The web panel: pages of its own in the binary, after the views of the original, fed by a document of its own

**Date:** 2026-12-24
**Status:** Accepted — taken by the navigator in the place of the owner, who asked it to decide by itself; it leaves a part of the panel of the original out, so the owner is told of it and may ask for the rest. Revised on 2026-12-24, with the first view (story 76): the pages are written anew, and are not those of the original changed. Revised with story 79: the report of the panel is the whole one, given by the server as a document that the page draws. Revised on 2026-12-25 with story 78: the graph is the tool's own SVG laid out by dagre, with no Cytoscape, and always of a scope of at most 60 couplings.

## Context

The original shows the couplings of a project in the browser. `--web` starts a server on the machine
(port 3000 unless `--port` says another), opens the browser unless `--no-open` is given, and serves
one HTML page, two style sheets and nineteen scripts with no build step, kept under `web-assets/`.
The page loads four libraries from a CDN, with no integrity attribute: the graph, its layout, a
network in three dimensions and a renderer of Markdown. The architecture of the port said that the
panel would be those pages, served by the standard library of Go, with the libraries from the CDN.

Spike 63 served the pages untouched from the Go analysis and ran their own start. Five things came
out.

- With no network the panel shows nothing: the start stops at the graph library, and the page says
  that the data failed to load, though it arrived.
- The first view says "0 modules" for a Go project, because it accepts only files that end in `.rs`;
  with that one test removed it works, and it needs no library.
- The document of `--json` cannot feed the graph: it has the packages and the issues, and no list of
  couplings.
- The pages decide by themselves. A volatility that is not known is drawn as High, or disappears
  once a filter is touched; a package with no value reads as good; the reason for a grade is rebuilt
  in the browser; the impact of a change is computed there in three ways that disagree.
- The report enters the page as HTML that is not cleaned, names of the project enter it unescaped,
  and the same server gives the lines of source files — of a repository that may be someone else's.

The owner asks that a screen be made with their skill of usability and approved by their critic of
frontends before it is called ready.

## Decision

**The panel follows the views of the original, one at a time, in pages written anew for Go, kept as
plain files with no build step, carried inside the binary with all that they load, and fed by one
document that the server writes for them.** The browser shows; it judges nothing.

The pages of the original could not be kept and changed, as first decided here. They break what the
same decision asks: the page loads its four libraries from another host and has a handler written
in it, and seven of its scripts write into the page as HTML, which the rule of no network and the
policy of content forbid. And they conclude in the browser: the script of the first view groups the
modules and counts the pairs by itself, and accepts only files of Rust. What the first view takes
from the original is its idea — the directories first, a search, and what a package depends on
beside what depends on it — and each view to come takes the layout and the words of its own, with
the gestures and the colours of the graph. `web-assets/` stays as that reference until the last of
them is done.

- `--web` serves on the machine alone, at `--port` or 3000, and opens the browser unless `--no-open`.
- The binary carries the pages and one library, the layout of the graph (`@dagrejs/dagre` 3.1.5,
  MIT, 50,596 bytes), with the text of its licence and the checksum of the file as it was fetched,
  in `internal/web/libraries.json`. The picture of the couplings is the tool's own SVG, laid out by
  that library (story 78): Cytoscape, which the original loads from another host, is not carried —
  it would add 442 KB, it draws on a canvas that the keyboard and a reader of screens do not reach,
  and it writes a style element that the policy of content of the server refuses. What a person
  loses is dragging a box and zooming. The picture is always of a scope with at most 60 couplings —
  the whole of a small project, else a directory or one package — since no layout makes a dense
  graph read, and a list on the same page has all of it; the server filters and counts for it
  (`/api/graph`), and the picture that is saved is the SVG of the screen. With the library taken out
  the lists stand in for the picture. A wrong address of a route is refused in one order, written
  once: a query that cannot be read, then a name that is not known, then a name with no value or
  with more than one, then a value that is wrong. So the same address gets the same bytes, where the
  review of round 16 got one of three answers by the order of a map; and a refusal repeats at most
  200 characters of a name. Nothing is loaded from another host, and a test fails when a page names
  one. The report is shown without a library.
- The document of the panel comes from the same analysis as every other output. It has the list of
  the couplings, the grade with its reason, the issues with their evidence, and what was not
  analyzed; what is not known is told as not known. No count, level, classification, impact or
  reason is derived in the browser.
- The report of the panel is the whole one, which the command prints with `--all` and
  `--blind-spots`, so that the page leaves nothing of it out. The server gives it as a document of
  its own — the sections with their addresses, and in each the paragraphs, the lists and the tables
  — read from the text that the command prints, so that the two never differ. The page draws that
  document and reads no Markdown, and every word enters it as text. The words are those of the
  command, also where the panel has another word for the same thing (story 79).
- The server is one of a person's machine, and is written as one that a page of another site may
  call: it answers only a request made to its own address, it sends a policy of content that allows
  no other origin and no script written in the page, it gives lines only of a place that an evidence
  of its document names, in a Go file below the analyzed directory, and every name of the project
  enters the page as text. A page names a thing as the terminal does (UX-002): the document of the
  panel has the true path of a package, of a directory and of a file, and beside it the name as the
  command prints it where that is another text, as for a character that is not seen or a byte that
  is not UTF-8. An address is made from the path, with each such byte written by its number and each
  `\` twice, so that no two have the same; it is for a link and for nothing else, and the search of
  the pages compares what is typed with the true name and with the name of the page. The lines of a
  file are asked by the name that the document gives, and a refusal names the file as the terminal
  does. As first written the page showed the true name, two packages whose names are not UTF-8 had
  one address, and after the first correction the search looked in the address (stories 79 and 81,
  bug 103). What a change of a package may reach is asked of the server, which gives each package
  with the name of the terminal and the address that it has in the document of the panel; a package
  in an address is tried first as an address, since the links carry one, and then as a name (story
  80). The impact page of a package that is test support says what `--impact` says of it, from one
  sentence of the code, and offers no search there, which would find nothing (bug 136).
- The views come one story at a time, each with only the controls that work: the grade, the
  structure and what was not analyzed first, then the issues with their evidence and source, the
  graph, the report, the impact, where to start, and the history.
- The history of the grade is a view of the panel (story 82). Its page opens at once and says
  whether the grade changed, between which commits, and what differs between two points: what is in
  one list of issues and not in the other, and never that an issue is new or resolved, since that
  needs the comparison that `--baseline` makes and a series does not. The series is the one of
  `--history`, from the same code. Every page of the panel is also there for the project as it was
  at a commit of the window, at an address of its own, with a line that stays in sight with the
  commit, its day and one way back to now that keeps the view and what is chosen. The analyses of
  the past commits start at the first visit of the page of the history, one at a time, each from a
  copy of the revision that is removed, and nothing is written in the repository; an address of a
  commit that is not one of the window is refused. A request in which the browser says nothing of
  the site that it comes from is let through: the check of `Host` and the bound of the queue still
  hold, so such a request can start at most the analyses of the commits of the window, one at a
  time. How long is left is told only from the analyses of the history itself, and not before the
  first is done: told from the analysis of now it was twice the time on Grafana, most likely by the
  load of the machine. On Grafana the twelve commits took 421 s, each analysis 21 to 92 s, with
  2,044 MB at the highest and 1,064 at rest, and 91 MB on disk at most, with nothing left after the
  end and the clone as it was. In a shallow clone the page says once, in the words of the command,
  why every point has the grade of the worst case.
- Not carried from the original: `--api-endpoint`, which does not work across origins as it stands
  there; of the timeline, the Play button, the slider and the line of the score, since an analysis
  takes from seconds to minutes where Play moves every second, and the line is flat where the grade
  does not move — Earlier and Later stand in for them, and a person who had to say when a grade
  changed did not miss them; the texts in Japanese and the language toggle (out of scope in the
  vision); the graph of the items inside a package and the tree of items, which need references that
  the port does not read (ADR-003); cycles, which Go refuses; connascence; the health of a module, a
  second scale beside the grade; the clusters and the network in three dimensions. The space of the
  three dimensions is not planned: with the levels of the model and a weak coupling loose wherever
  it sits (ADR-003), the couplings fall on a handful of points, which the report already counts.

## Alternatives considered

- **The pages as they are, with the libraries from the CDN**, as the architecture said. It is the
  least work. Against it: the panel shows nothing with no network, in a tool that otherwise needs
  nothing installed and runs where a pipeline runs; and code of a third party, with no check of its
  integrity, would run in the page that shows the analysis and the source of a private repository.
- **The document of `--json` with a list of couplings added, in the shape that the pages expect**,
  with stand-ins where the port has no value. It would leave the scripts nearly untouched. Against
  it: the three places where the pages turn what is not known into a level or into "good" would
  stay, and a panel that says more than the analysis knows breaks the first rule of the project.
  The panel has its own document, and the document of `--json` stays the one of the report.
- **A renderer of Markdown carried with the graph library**, to show the report as the original
  does. Against it: it is the path by which text of the analyzed project would enter the page as
  HTML, and the report is the tool's own text, of a few known forms.

## Consequences

- A person sees the panel with no network, and nothing of the analysis leaves the machine.
- The binary grows by the pages, which are 38 KB with the first view (the pages of the original
  were about 460 KB), and by the graph library when its view comes, whose size was not
  measured. The library is fetched once by someone with a network, who checks its licence and
  records its checksum; a newer version of it is a step made by hand.
- The panel has a document of its own to keep beside the one of `--json`, and pages of its own to
  keep: nothing of it follows the original by itself, and a change there is read and ported by hand.
- Opening the browser is the second program that the command starts, after git (ADR-002). It is
  started in one place, only when `--web` is given without `--no-open`, and no test or check of the
  repository may reach the real one.
- Each screen waits for the critic of frontends, and a story of the panel is not done before its
  approval, at 1280 and at 390 pixels of width.
- `web-assets/` stayed when the Rust sources were removed (story 65); `src/web/` went with them,
  and is read from the history at the commit of the original that the fork started from:
  `git ls-tree -r --name-only e0ec005 src/web/` lists it, and `git show e0ec005:<path>` reads a file.
- The parity that the vision asks for does not hold for what is listed as not carried. The owner is
  told, and may ask for any of it as a story.
- The view that plans a change waits for the review of a change (ADR-008).
