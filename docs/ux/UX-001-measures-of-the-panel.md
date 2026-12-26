# UX-001 — The measures of the panel: spaces, type, rows, targets and widths

**Date:** 2026-12-24
**State:** Firmed — by the navigator in the place of the owner, who asked it to decide by itself; the owner may ask for any of these to be looked at again. Its rules 4 and 7 were replaced on 2026-12-24 by [UX-003](UX-003-issues-evidence-and-code-in-the-panel.md), rules 1 and 2; its rule 9 was replaced by [UX-005](UX-005-where-to-start-in-the-panel.md), rule 6
**Origin:** story 76, the first view of the web panel, and the four looks of the critic of frontends at it

## Context

The first view of the panel shows the grade of a project with its reason, its packages by directory
with a search, and what was not analyzed. A person looks at it now and then, on a desktop, and has to
read it on a phone too (the vision, "Interface"). Its author set measures while writing it, and the
critic of frontends failed the screen three times before approving it: for targets that a finger
missed, for a table too wide to tie a name to its numbers, for names of packages broken in the middle
of a word, and last for two sections that sat 32 px apart where every other two sat 24 px apart.
These rules are the measures as they were when the screen was approved, at 1280×800 and at 390×844.

## Rules

1. **Use only the spaces 4, 8, 12, 16, 24, 32 and 48 px.** A space inside a group is always smaller
   than the space between groups.
   Verification: no other length of margin, padding or gap in `internal/web/pages/css/panel.css`.
2. **Put 24 px between two sections, also when one is stacked above the other, and 32 px between two
   columns.** A person reads equal distances as "the same kind of thing".
   Verification: measured before each title of a section at 320, 390, 767, 768, 1023, 1024 and 1280 px
   of width, on the first page, on a directory and on a package: 24 px in all.
3. **Set the title of a page at 28 px (22 px below 768 px), the title of a section at 20 px, text at
   16 px and what is secondary at 14 px.** Four sizes, so that the order of title, section and item
   shows without colour.
   Verification: the computed size of `h1`, `h2`, the text and `.quiet`.
4. **Make a row of a list or of a table 36 px high, and 44 px below 768 px or under a coarse pointer;
   a button and the search are 44 px high.** Rows that touch each other are accepted: the whole row
   answers for its link.
   Verification: the height of a row at 1280 and at 390 px; outside the title of a page every target
   answers in at least 36×36 px at 1280 and 44×44 px at 390.
5. **Give every target at least the width of its height; a link to a directory inside the title of a
   page is the one exception.** There a short name, as `db/`, answers in about 40×46 px at 390 px: a
   wrong touch opens a directory of the same path, and going back undoes it.
   Verification: the box that answers for each link, by the element at its corners.
6. **Draw one kind of button, with a border and no colour of its own, and give a strong border only to
   the search.** The search is the one main action of the first view.
   Verification: every `button` has the same style; only `.search input` has a border of 2 px in the
   colour of a link.
7. **Change the layout only at 768 px and at 1024 px, keep the page 1280 px wide at most and a table
   840 px at most.** In a wider table the eye loses the line between a name and its numbers.
   Verification: the widths of `main` and of a `table` at 1280 px and above.
8. **Below 768 px, show a row of a table as a block: the name first, then each number with its
   heading.** No table scrolls sideways.
   Verification: at 390 and at 320 px no page is wider than the screen.
9. **Break a path only after a "/".** A name of a package is read by its parts.
   Verification: none of the 1010 results of a search on Grafana breaks elsewhere, at 390 and at 320 px.

## Options seen

- Two sections 32 px apart when stacked, as when side by side — rejected by the critic: on a narrow
  screen they read as another kind of group than the rest of the page.
- A table as wide as the page — rejected by the critic at 1280 px: the numbers were too far from the
  name that they belong to.
- A link inside a title as wide as every other target — not done: a name of two letters would stand
  apart from the path that it is a part of, and the title would no longer read as one path.

## Effect

A person sees the same distances and the same sizes on every page of the panel, on a desktop and on a
phone, and can touch every row. What is lost: a page that fills a very wide screen, and tables that
show more columns than a phone has room for.
