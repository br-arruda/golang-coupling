# UX-006 — The picture of the couplings: a picture, a sheet over the page, a column that stays, and an order by a measure

**Date:** 2026-12-25
**State:** Firmed — by the navigator in the place of the owner, who asked it to decide by itself; the owner may ask for any of these to be looked at again
**Origin:** story 78, the packages and their couplings as a graph in the web panel, and the three looks of the critic of frontends at it; the critic wrote most of these rules in its first look, and measured each in the third

## Context

The fifth view of the panel draws the couplings between the packages: a box for a package, a line
for a pair, laid out by one library and drawn by the pages themselves as SVG
([ADR-009](../decisions/ADR-009-web-panel.md)). A person comes to find a package and see its
couplings in each direction, to find the couplings with the worst balance, and to see only the
hidden ones; the main action is choosing a coupling or a package to see what it is.

The writer of the pages cannot see a screen, so the first look of the critic was the first that any
eye had at the picture. It failed the view on six points: the saved picture had no lines and black
boxes; a link of the panel of what was chosen fell into one letter a line; in a large project,
where no picture is drawn, the first coupling was one to nearly three screens down, behind what
stood in for the picture; "the worst balance first" stood over lists where every score is 1.00;
below 1024 px the sheet of what was chosen hid its own "Close" and tabbing through it moved the
page behind; and a line left the drawing. The second look found one of them left, the room around
a link of two lines. These rules are how the screen was when the third look approved it, at
1280×800 and at 390×844, on a project that is drawn whole, one of 350 packages, Helm, Jaeger and
Grafana.

## Rules

1. **A picture is never the only way to a thing nor its only sign: a list on the same page has all
   that it shows, in words.** A reader of screens is told so, and the drawing itself is hidden from
   it.
   Verification: the group of the picture is described by "The list has all that is in the
   picture"; every coupling and every package of the picture is a row of a list of the page.
2. **A kind of line differs from the others by its width or its dashes as well as by its colour,
   and "not known" never has the colour of good.**
   Verification: in both themes each kind has a width and a pattern of its own in the picture, in
   its key and in the saved file; a coupling that is not classified is a grey line of dashes and
   dots.
3. **Nothing is drawn outside the edges of a picture; what does not fit scrolls inside its box, and
   the edge says on which side there is more.** The drawing is sized by its lines as well as by its
   boxes.
   Verification: with the modules shown, no point of a line is outside the drawing, on the small
   project and on two directories of Helm; a wide picture has its shade on the side that has more.
4. **A line answers to a press within 7 px of it, shows that it is under the pointer, and names
   itself; for the keyboard a picture is one stop, and its parts are reached by the list.**
   Verification: a press within 5 px found a line at 26 or 27 of 27 points; Tab stops once at the
   picture.
5. **A saved picture shows, opened alone, the same lines, boxes and key as the screen**, with its
   title and its filters.
   Verification: a test reads each path, box and text of the saved file with no stylesheet and
   compares it with the page, in both themes; six files were opened alone by the critic.
6. **Where a picture is not drawn, the page says why, and what stands in for it comes after the
   first rows of the list that carries the main action, at every width.** A link at the top leads
   to the reasons and to the parts that have a picture.
   Verification: the first coupling is at y 461 at 1280 px on Helm, Jaeger and Grafana, and at 634
   to 658 at 390 px.
7. **A sheet over the page covers at most 45% of the height, is fixed to the end of the screen, and
   shows its title and "Close" with no scroll; a name with more lines than fit scrolls with the
   rest, and "Close" stays.**
   Verification: 380 px at 390×844 and 360 px at 768×800, "Close" seen on opening and one Tab away;
   at 320×568 the eight lines of a name are read and "Close" is in place.
8. **Esc closes a sheet; opening it, tabbing through it and closing it never move the page behind;
   after it closes the focus is on what opened it, in sight; and the page scrolls until its last
   item is above the sheet.** A row that is chosen low on the screen is brought above the sheet.
   Verification: seven runs at 390, 768 and 1280 px, by "Close" and by Esc; a row chosen at y 717
   is brought to 300.
9. **A column that stays beside a list shows the first line of what was chosen at any scroll, and
   scrolls by itself when it is taller than the screen; before a choice it says what to choose,
   and only from what the page has.**
   Verification: the first line is at y 33 with the longest name of Grafana, also at row 3000.
10. **An order by a measure shows the measure in the row, or says when all have the same.** The
    sentence of an order is true of the list that it stands over.
    Verification: "All 246 have the balance score 1.00, the best there is" on Helm; a row shows its
    score where the scores of its list differ.
11. **The underline of a link goes into every piece of a path inside it**, at every width.
    Verification: a test reads the stylesheet at 390, 767, 768 and 1280 px.
12. **An address that names an item that opens beside its list puts the focus on the title of what
    is chosen, with its row marked and in sight.** It is how
    [UX-005](UX-005-where-to-start-in-the-panel.md), rule 7, reads for such a list.
    Verification: an address of a coupling of Grafana opens with its row at y 16 and the focus on
    the title, also for the row at about 3000.
13. **Where a link moves the page to what is chosen in a picture, the page also passes the blank
    above the first box in sight. The blank stays when the page did not have to move, or when
    passing it would push more of the page off the screen than the blank is high; a press inside the
    picture never moves the page for a blank.** As first built, the link to the farthest package of
    Helm left 338 px of blank at 390 px, with the chosen box out of sight (story 122).
    Verification: over every package of Helm and of `large` whose picture has the farthest one in
    it, at 390 and at 1280 px, the chosen box is whole in sight, where 17 of 61 on Helm were not,
    and the largest blank left is 98 px.
14. **A box that is pressed in a picture is moved clear of the shade of a cut edge, by no more than
    the free room at the other end of its path: the path whole in sight wins over the pressed box
    clear of the shade. Less than 1 px out of sight is nothing, and gets neither a shade nor a
    sentence.** A move by the whole 24 px pushed the package that the page is about under the shade
    of the other side. The free room is counted with the borders of the boxes, 1.5 px on each
    side, and the same press ends in the same place where the path has only one (story 156).
    Verification: 640 presses on Helm at 390 px and 359 at 1280 px leave no shade on a side where
    nothing is out of sight.
15. **Below 768 px the lines of a title are 28 px apart, and a link in a title is 44 px high, but
    for a link between two lines of links, which has its own line of 28 px.** Three rows that are 28
    px apart cannot each be 44 px high; it adds to the exception of UX-001.5.
    Verification: the title of a package whose name takes two lines at 390 px, and its links.
16. **The boxes at both ends of the coupling that is chosen in a picture are in sight, clear of the
    shade where there is room. Where the two do not fit, the one that its row names first is whole;
    a box that is wider than the frame is shown from its beginning. It holds up and down as it does
    sideways.** On the page of the couplings the picture showed the box that was pressed and left
    the other end where it was: at 390 px one end was cut or out of sight in 268 of 419 choices of
    Helm (story 154). On the page of a package the row names the other package first, which is the
    one that the person chose.
    Verification: 461 choices of Helm at each width: no box cut where both fit (414 at 390 px, all
    at 1280), all clear of the shade where there is room for it; of the 47 that do not fit at 390
    px, the end that the row names is whole in 46, and the last is a box of 396 px in a frame of
    356.
17. **A link at the top of what a change may reach leads to the section that has the command, at
    every width where that section is not right below the title. Where the section tells what was
    not read, which is below 768 px, the link is named "What was not read"; elsewhere "About this
    answer".** At 1280 px no link from the top led there (story 156). A name that says both, "Not
    read · command", was read as the state of something or as two links, and did not fit the line;
    and "What was not read" from 768 px on promised what the section does not have there, beside
    "What was not analyzed".
    Verification: the link is there at 320, 390, 768 and 1280 px on a page that reaches something,
    puts the focus on the title of the section, in sight, and Back returns to it; a page that
    reaches nothing has none.
18. **Beside what is chosen in the page of the couplings and in the one of what a change may reach,
    the way to it in the picture comes first, at every width: "See it in the picture", right below
    the name. Where the picture does not have what was chosen, the same place says so, with what
    alone the picture has — the first 20 of a list, or the couplings inside a directory — and no
    link leads to a picture with nothing marked.** At 1280 px a chosen row had no way to the
    picture, which could be 2,103 px above the screen, and at 390 px the link of the header led to a
    picture with nothing marked for a coupling after the first 20 (story 161). A link in the header
    would not serve the last row of a long list, so the link is in what opens beside the list. A
    picture that drew the chosen coupling beyond its first 20 was rejected: its boxes would change
    place at each choice, and the saved file would depend on it. The price: the link pushes the
    classification down 56 px in the sheet at 390 px. The page of what a change may reach follows it
    since story 163: from the last row of an impact of Helm the box was 2,622 px above the screen at
    1280 px, and one press brings its whole path into sight.
    Verification: over the pages of Helm that have a picture, at 390 and at 1280 px, of about 800
    chosen couplings and 570 chosen packages none got neither the link nor the sentence, none got
    both, and no link led to a picture with nothing marked; the sentence takes two lines at 390 px
    in 298 of 298 cases.
19. **A link that is taken away by a choice keeps its place, so that nothing moves under the person,
    and is out of the order of Tab and of the reader of screens.** At 390 px the link "The picture"
    of the header is hidden while something that is not drawn is chosen; without its place the rows
    would move when a person chooses.
    Verification: nothing in the list moves with a choice, and the hidden link is in neither the
    order of Tab nor the accessibility tree.
20. **A link to a place that is already in sight still shows where it leads, by the ring of that
    place, for the mouse as for the keyboard, and moves the page only as far as what is chosen
    needs.** After a box of the picture was pressed, "See it in the picture" stays, as it is the way
    back for a person who then scrolls to the lists. Pressed with the box in sight it showed nothing
    with a mouse, and at 390 px it moved the page 109 px to the title of the picture with nothing
    gained (story 163). What is in sight is asked of the box that is chosen; the page moves only
    when the rest of its path is out of sight and would fit, and then by the smallest move that
    shows it.
    Verification: at 1280 px, with a box pressed and the title of the picture above the screen, the
    link leaves the page where it is and the picture has its ring; at 390 px, with
    `./pkg/chart/v2/util` of Helm pressed at y 269, the link moves the page 0 px; the live region
    says the same sentence before and after.

## What was decided against

- A picture of the whole of a large project: no layout makes a dense graph read, so a picture is
  always of a scope with at most 60 couplings, and the list has the rest.
- The list first only on a narrow screen: right for a picture, and wrong for what stands in for
  one, which pushed the first coupling of a large project up to 2,305 px down.
- Dragging a box and zooming: they came with a library that draws on a canvas, which the keyboard
  and a reader of screens do not reach.

## What waits for the next screens

Inside a link of the panel of what is chosen the lines are 20 px apart at 768 px and more, a little
tight for a name of three or four lines. And each new link of the first page pushes the table of
the packages down: its first row is at 635 of 800 px at 1280 px, so the links are grouped before a
sixth is added.

No rule here says where a picture that is wider than its frame opens. The first look at the next
screen, what a change of a package may reach, found what that costs: a picture that opened on its
far end, with the package that the page is about and its direct dependents out of sight. The rule
that the navigator settled for it is firmed with that screen, when the critic has measured it: a
picture that is wider than its frame opens on the subject of the page, and after a choice shows
what was chosen whole.
