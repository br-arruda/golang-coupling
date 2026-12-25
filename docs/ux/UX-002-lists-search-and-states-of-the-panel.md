# UX-002 — How the panel behaves: long lists, going back, the search, names, states and what is not known

**Date:** 2026-12-24
**State:** Firmed — by the navigator in the place of the owner, who asked it to decide by itself; the owner may ask for any of these to be looked at again; its rule 2 is replaced by [UX-004](UX-004-the-report-and-its-contents-in-the-panel.md)
**Origin:** story 76, the first view of the web panel, and the four looks of the critic of frontends at it

## Context

A project may have a thousand packages (Grafana has 1031), and a person comes to the panel to find
one of them, or to read what was not analyzed, without having learned the screen before (the vision,
"Interface"). The first two looks of the critic failed the screen for what a person lost while moving
in it: going back emptied the list that had been opened and returned to the top; Enter in the search
opened a package other than the one whose name was typed; a button that opened a list sat at three
different distances from it; and two controls answered with nothing. These rules are how the screen
behaved when it was approved.

## Rules

1. **Show the first 20 rows of a list and the first 50 results of a search, then one button
   "Show all N", 12 px below.** A person sees how many there are before asking for them all.
   Verification: a directory of 78 packages shows 20 and "Show all 78"; a search with 1010 results
   shows 50; the button is 12 px below a table, a list and a note.
2. **On going back, restore the lists that were open, the scroll and the focus on the link that was
   used.** A person who opens a package from the 274th row comes back to the 274th row.
   Verification: with 274 rows open, the scroll before and after going back is the same number, at
   1280 and at 390 px, and the link that was followed has the focus.
3. **In the search, Enter opens the package whose name is the text, else the first result, and the
   page says which order the results are in.** Packages named exactly as the text come first, the
   nearest to the root of the project before the others; the rest are in the order of their names. What is typed
   is compared with the name of the directory and with the name that the page shows, and never with the address
   of a link.
   Verification: "setting" on Grafana opens `./pkg/setting`, "store" opens `./pkg/services/store`; with
   no result the page says so where the search looked, with a button that clears it.
4. **Name a package as the terminal does: its directory from the analyzed one (`./pkg/action`), a
   directory with "/" at its end, the root in words.** One name for one thing, in the report, in the
   document and on the screen.
   Verification: the same package has the same name in `--summary` and in the panel, also when the name has a
   character that is not seen or a byte that is not UTF-8; `--json` has the name itself, and the document of the
   panel has both.
5. **Draw the four states of every list and region: loading, empty with what to do next, an error
   with what happened and how to solve it, and filled.** A project with no coupling between its
   packages, and one with no issue, each say so.
   Verification: the two small projects of the tests of the panel; the document withheld, where
   "Try again" answers "Trying…" and then says that it is still not available.
6. **Show what is not known as "Not known", never as a level, a zero or the colour of what is good.**
   It is the first rule of the tool, on the screen too.
   Verification: a package with a volatility that is not known, in the document and on its page.
7. **Show the focus as an outline of 2 px that is whole on every row, the first and the last
   included.** A person who uses the keyboard always sees where they are.
   Verification: the outline of the first and of the last row of a table and of a list, at both widths.

## Options seen

- A trail of the directories above the title of a page — removed after the second look: the title
  itself has a link to each directory above it, and the two said the same thing twice.
- Every row of a long list at once — rejected: on Grafana the first page was 1031 rows before the
  part that says what was not analyzed.
- Enter opens the first result in the order of the names — rejected by the critic: "setting" opened
  a package whose path merely contains the word.
- A level drawn for a volatility that is not known, as the pages of the original do (they draw it as
  High, or drop it once a filter is touched) — rejected by ADR-009: the browser judges nothing.

## Effect

A person finds a package by typing its name and pressing Enter, opens it, and comes back to where
they were. What is lost: the whole list of a large project is one more press away, and the search
shows at most 50 results before that press.
