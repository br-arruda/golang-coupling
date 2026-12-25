# UX-005 — Where to start in the panel: the order of a list, what stands before it, and an address that names nothing

**Date:** 2026-12-24
**State:** Firmed — by the navigator in the place of the owner, who asked it to decide by itself; the owner may ask for any of these to be looked at again
**Origin:** story 81, the packages to look at first and the files that changed together in the web panel, and the three looks of the critic of frontends at it; it replaces the rule 9 of [UX-001](UX-001-measures-of-the-panel.md) and the rule 7 of [UX-004](UX-004-the-report-and-its-contents-in-the-panel.md)

## Context

The fourth view of the panel answers "where do I start": the ranking of the packages that
`--hotspots` prints, each with its weight and its issues, and below it the pairs of files that
changed together, which are evidence of the history and no coupling. A person comes to name the
first package to look at and to say why, and the main action is the link to that package.

The critic failed the view twice. The first look found the pair of Grafana with the most commits
together, 42, in row 396 of 651, since the order of the command is by the ratio and the order was
told only in small grey text; an address that named a section that is not there opened the top of
the page in silence; and the table of the pairs was 1232 px wide where every other is 840 px. The
second look found that two sentences added before the ranking, in answer to its own notes, had
pushed the first package below the first screen of a phone when there is no history: y 875 on a
screen of 844. These rules are how the screen was when the third look approved it, at 1280×800 and
at 390×844, with the first package at y 420 with a history, 608 with none and 584 on a shallow
clone.

## Rules

1. **Say the order of a list in the text before it, and offer the other order that a person
   expects as a link; the server gives each order, and the page sorts nothing.** The first order is
   the one of the command, so that the panel and the terminal agree; the text names both numbers
   and says that a pair with more commits may be further down. A list of one item has neither the
   sentence nor the link.
   Verification: on Grafana the pair with 42 commits is row 1 of "Most commits first", by the link
   and by its address; a test holds both orders against the document.
2. **Where a column is filled only in some rows, say in how many, with a link that shows only
   those; with that filter on, the count is said once.** A column that is empty for 624 of 651 rows
   hides the 27 that lead to an issue.
   Verification: "27 of the pairs lead to an issue" on Grafana, and one sentence with the filter on.
3. **Say that an address names nothing when it names a part that is not there, in every view, in
   words that are true of what was named, once for each address, where a reader of screens hears it
   too.** It replaces UX-004.7, which spoke of the report alone. A package that is in the project
   and not in the ranking is told as that, and not as a section that is not there; where another
   message follows at once, as the loading of the lines of code, the sentence stays in it.
   Verification: a false section on the first page, the ranking, the issues, an issue, a package, a
   directory and the report; the address of the ranking with a package that is not ranked.
4. **Show the sign of a cut edge only when something of the content is out of sight, and let no
   section be wider than the page for what it holds.** A table with two columns of paths is 840 px
   wide at most as every other (UX-003.2); what it has beyond its box moves inside the box
   (UX-004.4), and the empty side of a last cell, 8 px, is no content.
   Verification: with the 651 pairs shown, no overflow of the page at eleven widths from 320 to
   1440 px, and no shade at 1024, 1280 and 1440 px, where 5 px are out of sight.
5. **Between the title of a list that carries the main action of a page and its first item, put at
   most the sentence that says what the list is and its order, and what explains why something is
   missing or not known.** Those lists are the ranking of the packages, the issues of a package and
   the list of the issues. Everything else is after the list or behind a link: what to review in a
   ranked package is after the issues of that package, and what joins two sentences of the command
   is where "See why" leads.
   Verification: at 390×844 the first package, its weight and its first issue are whole on the
   first screen with a history, with none, on a shallow clone and with `--no-git`; a test of the
   pages holds what stands before each list.
6. **Break a path only after a "/", but for a part that is wider than the screen below 768 px,
   which breaks inside itself.** It replaces UX-001.9: a part that could not break made its section
   wider than the page.
   Verification: no page moves sideways at 320 px with the longest paths of Grafana.
7. **A link to an item of a list opens the list as far as the item, brings its row into view and
   gives it the focus; a filter of one list leaves the other lists of the page as they were.**
   "See the ranking" from the thirty-first package led to the top of a list that showed twenty, and
   choosing an order of the pairs closed a ranking that was open.
   Verification: from package 31 of Grafana the 49 open and its row is 16 px below the top, with a
   whole outline; the 49 stay open through both filters and on going back.
8. **The page that a ranking leads to says why its subject is ranked: its issues, those that count
   for the grade first, and its place and its weight with a link back to the ranking.** The main
   action led to a page that had no issue, no weight and no place.
   Verification: the page of the first package of each project; a package that is not ranked has
   its issues and no place.

## Options seen

- The order by commits as the first order of the pairs — rejected by the navigator: the panel shows
  what the command says, and two outputs with two first orders make a person doubt one of them.
- Sorting in the browser, by a press on the heading of a column — rejected: the browser derives
  nothing (ADR-009), and a table of blocks on a narrow screen has no heading to press.
- "What to review in a package of the ranking" before the ranking, where the second look found it —
  rejected by the measure: with the sentence that explains a missing history it put the first
  package below the first screen of a phone.
- The whole remedy of a shallow clone, `git fetch --unshallow`, as a step of its own — not done: it
  is part of one sentence of the manifest of the command, which the panel shows as it is
  (UX-004.1).

## Effect

A person names the first package to look at, with its weight and its first issue, in one press and
with no scroll at both sizes, in every state that has a ranking; reaches its page and comes back to
the same row; and finds the files that changed together the most often in three presses, told as
evidence to confirm. What is lost: the sentence of what to review is no longer on the page of the
ranking, and it stays abstract for a person who does not know the model, since it is the text of
the command; a reader of screens may hear the sentence of a missing section twice on the page of an
issue when the lines of code are slow; and a browser that always shows its bars shows one under a
table that hides only the empty side of its last column.
