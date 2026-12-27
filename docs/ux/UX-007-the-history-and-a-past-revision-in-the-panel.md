# UX-007 — The history of the grade and the project at a past commit: a line that stays, two lists side by side, and a page that fills in

**Date:** 2026-12-26
**State:** Firmed — by the navigator in the place of the owner, who asked it to decide by itself; the owner may ask for any of these to be looked at again
**Origin:** story 82, a person moves along the history in the panel and sees the project as it was at each commit, and the three looks of the critic of frontends at it

## Context

The last view of the panel is the history of the grade
([ADR-009](../decisions/ADR-009-web-panel.md)): a page with a block for each commit of the series of
`--history`, and every other page of the panel for the project as it was at one of those commits. A
person comes to say when the grade of a project changed and what changed with it; the main action is
going from the block where it changed into the project at that commit and at the one before.

The writer of the pages cannot see a screen. The first look of the critic found the task done in two
presses, with a true answer, and failed the view on two points: "Back to now", "Earlier" and "Later"
led to another choice than the one on the page, and a page of a past revision could open with
nothing in sight that said so — of seven addresses opened fresh, the band that named the commit was
above the screen in six at 390 px and in five at 1280 px. The second look failed it on a hole of 52
px between two links of the first page, and found its two groups of links side by side for a short
name of a grade and stacked for a long one. These rules are how the screen was when the third look
approved it, at 320, 390, 768, 1024, 1280 and 1440 px, on Helm, on a project whose grade moved from
B to C, and on a shallow clone.

## Rules

1. **Say on every view of a past revision which revision it shows, in sight wherever the page opens,
   with one action back to now that keeps the view and what is chosen in it.** A line stays at the
   top of the window with the commit, its day and "Back to now"; from 768 px it has Earlier, Later
   and History too. The line is counted in the 45% of the sheet (UX-006.7) and in the top of the
   column that stays (UX-006.9); nothing that is brought into sight stops under it, with 8 px of
   room for a ring; and it answers only where it is drawn. The title of the window, the text for a
   reader of screens and a saved picture name the commit too, and inside a revision the logo leads
   to the first page of that revision.
   Verification: at 390 and 1280 px the line is on the screen at each of seven addresses opened
   fresh; a chosen coupling is kept through Earlier, Later and Back to now; the sheet with the line
   is 45% of the height; a press from 1 to 8 px below the line answers as the row under it.
2. **Say of two points of a history what is in one list and not in the other, what moved the grade
   first, and never that an issue is new or resolved where no comparison was made.** That verdict
   needs what `--baseline` works out, and a series does not have it.
   Verification: the block where a grade goes from B to C starts with the High issue that made it,
   with what it was before; no block has the words "new" or "resolved".
3. **Open the page of a history at once, say that it is being read and how much of it is done, tell
   how long is left only from its own analyses, and keep the place of the person while it fills
   in.** Before the first commit is done the page says that the time is not known: told from the
   analysis of now, it was twice the real time on Grafana.
   Verification: with no commit analyzed the page opens with its count; the block that is read stays
   where it is while those above fill in, but for one slide from y 116 to 283 when the block just
   above it fills, which is accepted.
4. **Say once, above a list, a reason that is the same for every item of it, and at each item only
   that it is the one said above.** In a shallow clone the reason of every marked grade is the same,
   and said at each of twelve blocks it was 16% of the page and hid the line that differs.
   Verification: on a shallow clone the reason is in the first sentence and in no block; a block
   with another reason says its own, whole.
5. **Change the layout only at 768 px and at 1024 px, by the width of the window alone and never by
   the length of a text: a text that does not fit takes one more line and the form stays. The page
   is 1280 px wide at most, a table or a list of names 840 px, a block of code as wide as the page
   gives.** It replaces UX-003.2, which did not say what the form may depend on.
   Verification: the two groups of links of the first page are side by side from 768 px and stacked
   below it, for "Well-balanced" and for "Room for improvement" alike, at 768, 900, 1024, 1280 and
   1440 px.

## What was decided against

- The Play button, the slider and the line of the score of the original: an analysis takes from
  seconds to minutes where Play moves every second, and the line is flat where the grade does not
  move. Earlier and Later stand in for them, and the task did not miss them.
- The commit named beside each title, in the place of a line that stays: it leaves a long scroll
  uncovered.
- The link to the whole report kept in its group below 768 px: one more row puts the title of the
  packages below the first screen at 390 px, so the link of the first screen reads "What was not
  analyzed, and the report", and the report is the first thing where it leads.

## What stays a limit

- Below 768 px Earlier and Later scroll away with the top of the page. The choice is kept, so the
  cost is the scroll.
- At 320 px the name of the commit shows 8 of its 12 characters; the whole name is in the title of
  the element and in the text for a reader of screens.
- Only tests hold a history whose grade changed twice or got better, and a commit that could not be
  analyzed: none of the three projects has one.
- A real reader of screens, a real touch device and a zoom of 200% were not tried.
