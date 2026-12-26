# UX-004 — The report of the panel and its table of contents; going forward as going back

**Date:** 2026-12-24
**State:** Firmed — by the navigator in the place of the owner, who asked it to decide by itself; the owner may ask for any of these to be looked at again; its rule 7 is replaced by [UX-005](UX-005-where-to-start-in-the-panel.md), rule 3
**Origin:** story 79, the whole report in the web panel, and the two looks of the critic of frontends at it; it replaces the rule 2 of [UX-002](UX-002-lists-search-and-states-of-the-panel.md)

## Context

The third view of the panel shows the whole report that the command prints in the terminal, as a
page: headings, paragraphs, lists and tables that the page builds from a structure that the server
gives, with a table of contents beside the text on a wide screen and above it on a narrow one. A
person comes to read, and most often to find one part — the couplings with the worst balance — and
to copy it into a review (the vision, "Interface"). The first look of the critic failed it on three
points: the three links of the first page were 32 to 48 px high and their areas of touch overlapped,
so that a tap near the bottom of one opened the next; the contents, longer than their box, lost
their own scroll when a section was chosen, and on going back the focus was below the box, out of
sight; and an entry of the contents that takes two lines had no room above and below, so that six
lines read as six entries. The same look asked how five rules read for a report. These rules are
how the screen was when it was approved, at 1280×800 and at 390×844.

## Rules

1. **Show the text of the report with the words of the command as they are, also where the panel
   has another word or another label for the same thing.** The report says "Unknown" where the
   panel says "Not known" (UX-002.6), and shows a severity as the circle and the word of the
   terminal, and not as the label of the panel (UX-003.4): a person who copies a part of it has
   what the command prints.
   Verification: a test holds the words of the page, in their order, against those of the command.
2. **An entry of a table of contents is a row (UX-003.1), and the entry of the section that is
   being read is marked, in a sign and for a reader of screens.** A person on a page of many
   screens knows where they are.
   Verification: one line is 36 px (44 px below 768 px) and two lines are 56 px; scrolling a report
   from its top to its end moves the mark forward and never back.
3. **Set a title of the third level at 16 px bold, code inside text one step of the scale below the
   text around it, and two names of equal weight in one row at one size.** UX-001.3 had no size for
   these, and the first screen had 14.4 and 12.6 px.
   Verification: no text of a report is outside 22, 20, 16, 14 and 12 px; the source and the target
   of a coupling measure the same in a block at 390 px.
4. **Let a table that needs more than its box move inside it, and show at each edge where it is
   cut, in a sign and in words, that more is out of sight.** The page itself never moves sideways
   (UX-003.2), and a table that is cut right after a word does not look whole.
   Verification: at the widths where the table of the worst couplings is cut, a line and a shade
   are at the cut edge and go when that end is reached; the box says which side has more.
5. **Draw no target with an area of touch beyond its own box, so that no two overlap.** A link
   inside a sentence above a row took the tap meant for the row.
   Verification: a hit test at every point of each link of the first page, at 390 and at 1280 px.
6. **On going back or forward, restore the lists that were open, the scroll — of the page and of a
   list that has its own — and the focus on what last had it in that page; an entry that gets the
   focus, or whose section is opened by its address, is brought into view.** It replaces UX-002.2,
   which spoke only of going back, of the page, and of the link by which a page was left: a page
   left by the buttons of the browser had no such link, and came back with the focus on its title.
   A person who is writing in the search keeps the focus there, and one who moved the page only
   with the mouse gets the focus back where it truly was, which may be out of sight. A table that
   moves sideways (rule 4) is a list with its own scroll, and is where the person left it.
   Verification: on a report whose contents are longer than their box, choosing the last entry,
   going back and going forward leave the contents where they were and the focus inside the box.
7. **Say that an address names nothing when it names a section that is not there, once for each
   address, where a reader of screens hears it too.** The top of the report opened in silence reads
   as the section that was asked for.
   Verification: `?nope` on any report, and the address of a section that a short report lacks.
8. **Make each name of a package or of an issue that the report writes a link to its page, and add
   no word to the text of the command.** The code that writes a name marks it, and the document of
   the panel has the address beside the words: the page finds no name by reading. A person goes from
   what the report says to the page that shows it, and what they copy is still what the command
   prints (rule 1). It is story 96.
   Verification: the 627 links of Helm, `shop` and `large` are, in their order, words and address,
   the marks of the document; each of their 225 addresses opens the page that its line names; the
   text of every section is that of the command.
9. **Open an issue, in the triage, by its kind at the start of every line; elsewhere by the words
   that tell it apart — what was counted, the start of its description, or the priority under which
   it is told — and never by its severity. Only a package has the look of code, and for a reader of
   screens an issue in a list of names is called by its whole line.** As first drawn 37 links read
   "Low", and a count that opened an issue looked as the package beside it.
   Verification: the kind is the link in every row of the triage (101 of 101 on the three projects);
   every link to a package has the border and the letters of code, and no link to an issue has; no
   two links to an issue in one section have the same name for a reader of screens.
10. **In a table of the report a link answers in its own box and nowhere else, with its ring around
    that box, in the first column as in the others; when it gets the focus by the keyboard it is
    brought whole into sight, clear of the shade, and a press by a pointer moves nothing.** Source
    and Target answered differently, and a link half under the shade took the focus where it was.
    Verification: presses on the blank of the cells of a table open nothing; in a table that was
    moved sideways, Tab to a link that is half out of sight brings it whole into the box.
11. **Put the way back to the contents 24 px below what each section ends with, at every width.
    Beside the text it puts the title of the contents in sight, with its ring whole, and leaves the
    page where it is.** A person at the keyboard in a list of 56 rows has a way out of it, and one
    who presses it sees where it led.
    Verification: one press under each section of the three projects at 1280×800: the focus is on
    the title, which is 16 px from the top, and the page moved by 0.
12. **Below 768 px or under a coarse pointer, keep two links of one line at least 8 px apart.
    Targets that are stacked, each in a line of its own, may touch.** UX-003.1 makes each of them 44
    px high there, so two lines of links leave nothing between them.
    Verification: the smallest gap between two links of one line at 320, 390 and 767 px, and under a
    coarse pointer at 768, 1024 and 1280 px.
13. **A link that is a part of a sentence is as high as its lines and has no area of touch of its
    own; its ring goes around its words in each line, and over no other text.** It is the exception
    to UX-003.1, whose heights are for a link that stands alone: a name, a kind, a count, a link of
    a table. With a box of 47 px on lines 24 px apart, the ring of such a link crossed the words
    around it, and its target reached the way back to the contents (rule 5).
    Verification: the pieces of a description that takes several lines are 21 px high on lines 24 px
    apart, each with its own ring, by the keyboard and after a return, at 390 and at 1280 px; no two
    targets overlap at 13 widths from 1280 to 320 px.
14. **On a return, a table is where the person left it, also where the link that gets the focus is
    not whole in sight. A link that the person reaches by the keyboard still comes into sight, clear
    of the shade (rule 10).** Rules 6 and 10 disagreed there: after a key or a reload on the page in
    between, the focus came back by the way of the keyboard, and a table that was left at 206 px
    came back at 180 (story 157). The place where the person left the table wins, as it is what they
    were reading.
    Verification: 12 returns by the mouse on `large` and `shop`, after nothing, after Tab, after a
    reload and after both: the table is where it was left, at 206, 120 and 60 px and at 133 and 100;
    from 8 places Tab still brings a Source and a Target whole into sight.
15. **Where a sentence with a link is told below a line of links, the box of that line ends before
    the middle between the two: 12 px of space where a row is 44 px high, below 768 px and under a
    coarse pointer.** With 4 px the box of the package ended 5 px above the first line of a
    description, and a touch just above the description opened the package (story 157). The area of
    a link in a sentence stays that of its lines (rule 13), so the space is what there was to
    change. Known limit: a browser gives a touch that misses to the nearest target, so a finger 7 to
    13 px above the line still opens the package, with nothing under it; a larger space cannot
    remove that, as the box of 44 px is always nearer than the middle. It costs a wrong page and one
    way back.
    Verification: the box of a package link ends 13 px above the first line of the description below
    it, in the 54 such descriptions of the three projects at 390 and at 320 px, and nothing is under
    a point 3 to 12 px above that line in 168 probes.

## Options seen

- The marks of Markdown shown as text, as the terminal has them — rejected by the navigator: a
  person in a browser does not read `| --- |`, and a wide table as text cannot be read at 390 px.
  The server gives the structure, and no Markdown is read in the browser.
- The report as the command cuts it without `--all` — rejected: it would tell the person to run
  with a flag that `--web` refuses.
- The contents folded, or with only the main sections, on a narrow screen — not done: the critic
  finds the whole contents above the text defensible for a report of many screens, and one tap
  fewer leads to a section.
- A least width of 216 px for every column of paths — to be made narrower, and only for a table
  with two such columns, with the next screen: it cut a table that used to fit.

## Effect

A person finds the couplings with the worst balance in two presses and one short scroll at both
sizes, always knows which section they are reading, and sees when a table has more than what is in
sight. What is lost: on a narrow screen the contents take more than one screen before the first
word of the report, and the report has no link to the page of a package or of an issue (story 96).
