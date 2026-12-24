# UX-003 — The issues of the panel, their evidence and the lines of code; three readings of UX-001

**Date:** 2026-12-24
**State:** Firmed — by the navigator in the place of the owner, who asked it to decide by itself; the owner may ask for any of these to be looked at again
**Origin:** story 77, the issues of the web panel, and the two looks of the critic of frontends at it; it replaces the rules 4 and 7 of [UX-001](UX-001-measures-of-the-panel.md)

## Context

The second view of the panel lists the issues of a project, the worst first, and leads from each to
its evidence and to the lines of code around it; the page of a package says how volatile it is and
why. A person comes to find the worst issue and read its code, without having learned the screen
(the vision, "Interface"). The first look of the critic failed it on three points: the label
"Medium" broke as "Mediu" over "m" on a narrow screen and pushed the names of its rows out of line;
the rows of the list had no room, so that the second line of an issue was as near to the next issue
as to its own name; and the button that asks for the lines of code again answered with the same
words in 17 ms, as if it did nothing. The same look asked what three rules of UX-001 meant for a
row with two lines of text, for a filter, and for a block of code. These rules are how the screen
was when it was approved, at 1280×800 and at 390×844.

## Rules

1. **Make a row of a list or of a table at least 36 px high, and at least 44 px below 768 px or
   under a coarse pointer; a row with two lines of text has 8 px above and below; a button and the
   search are 44 px high.** It replaces UX-001.4, which did not say that the heights are the least.
   Verification: every row of the list of issues at 320, 390, 767, 768 and 1280 px.
2. **Change the layout only at 768 px and at 1024 px, keep the page 1280 px wide at most and a table
   or a list of names 840 px at most; a block of code is as wide as the page gives it.** It replaces
   UX-001.7, which did not speak of code.
   Verification: the widths of `main`, of a table, of the list of issues and of a block of code.
3. **A filter that changes what a list shows is navigation: a link, as high as a row, and no
   button.** Going back undoes it, and its address can be kept.
   Verification: the filter of the severities is made of links, and the address has the severity.
4. **Give the label of a severity one width that fits its longest word, and never break it; fill it
   only for an issue that counts for the grade, and outline it for the others.** A person tells at a
   glance what counts, and every name of the list starts at one place.
   Verification: the label is the same size in every row and on the page of an issue; no name starts
   elsewhere than the others, at every width.
5. **Show code as text, with the number of each line in a column of its own that stays at the left,
   every line as wide as the longest, and the scroll inside the block.** The indentation is the one
   of the file, and the line of the evidence stays marked however far the block is scrolled.
   Verification: the levels of indentation are equally apart; scrolled to its end, the highlight
   covers the block and the numbers are in sight; a tag written in the code is read as text.
6. **A control that tries again answers in words that change at each try, where a screen reader
   hears them too.** A person who presses it sees that it did something.
   Verification: with the file of an evidence removed, the words count the tries.
7. **Put the worst issue first in a list of issues, and open the first evidence of an issue.** The
   main action of each screen needs no search and no extra press.
   Verification: the task "find the worst issue and read the line of code of its evidence" takes two
   presses at both sizes.

## Options seen

- A label as wide as its word — rejected by the critic: "Medium" is wider than "High" and "Low", and
  the names of the rows stood at two places.
- The number of a line inside the line of code — rejected by the critic: the tab counted from the
  number, so the first level of indentation was 13 px and the others 34 px.
- A reserved height for the lines while they load, right for every file — not done: the page does not
  know how long a file is before the answer comes, and a reserve that is right for a short file
  leaves a hole for the others. The block is shorter than the reserve only near the start or the end
  of a file, or on an error.
- A route that gives the lines of any Go file of the project — rejected by its writer and by ADR-009:
  the route gives only a place that an evidence of the document names, so nothing that the analysis
  left out can be reached.

## Effect

A person reads the list of issues as a table with one column of names, sees which issues count for
the grade, and reads the code of an evidence with its true indentation without leaving the page.
What is lost: a block of code can be shorter than the space kept for it, so what is below it moves
up once the lines arrive.
