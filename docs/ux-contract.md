# UX contract — golang-coupling

> Interface rules that every agent follows. The detail of each rule is in the record of the same
> identifier in `ux/`. Goal of the product: the section "Interface" of [the vision](project.md).

| ID | Rule |
|---|---|
| UX-001.1 | Use only the spaces 4, 8, 12, 16, 24, 32 and 48 px. |
| UX-001.2 | Put 24 px between two sections, also when one is stacked above the other, and 32 px between two columns. |
| UX-001.3 | Set the title of a page at 28 px (22 px below 768 px), the title of a section at 20 px, text at 16 px and what is secondary at 14 px. |
| UX-003.1 | Make a row at least 36 px high, 44 px below 768 px or under a coarse pointer, with 8 px above and below two lines of text; a button and the search are 44 px. |
| UX-001.5 | Give every target at least the width of its height; a link to a directory inside the title of a page is the one exception. |
| UX-001.6 | Draw one kind of button, with a border and no colour of its own, and give a strong border only to the search. |
| UX-007.5 | Change the layout only at 768 and 1024 px, by the width of the window alone and never by the length of a text: a text that does not fit takes one more line and the form stays. The page is 1280 px wide at most, a table or a list of names 840 px, a block of code as wide as the page gives. |
| UX-003.3 | Make a filter that changes what a list shows a link, as high as a row, and no button. |
| UX-001.8 | Below 768 px, show a row of a table as a block: the name first, then each number with its heading. |
| UX-005.6 | Break a path only after a "/", but for a part that is wider than the screen below 768 px, which breaks inside itself. |
| UX-003.4 | Give the label of a severity one width that fits its longest word and never break it; fill it only for an issue that counts for the grade. |
| UX-003.5 | Show code as text, the number of each line in a column of its own that stays at the left, every line as wide as the longest, the scroll inside the block. |
| UX-002.1 | Show the first 20 rows of a list and the first 50 results of a search, then one button "Show all N", 12 px below. |
| UX-004.6 | On going back or forward, restore the lists that were open, the scroll of the page and of a list that has its own, and the focus on what last had it in that page; bring into view an entry that gets the focus or whose section is opened by its address. |
| UX-002.3 | In the search, Enter opens the package whose name is the text, else the first result, and the page says which order the results are in. |
| UX-002.4 | Name a package as the terminal does: its directory from the analyzed one (`./pkg/action`), a directory with "/" at its end, the root in words. |
| UX-002.5 | Draw the four states of every list and region: loading, empty with what to do next, an error with what happened and how to solve it, and filled. |
| UX-002.6 | Show what is not known as "Not known", never as a level, a zero or the colour of what is good. |
| UX-002.7 | Show the focus as an outline of 2 px that is whole on every row, the first and the last included. |
| UX-003.6 | Make a control that tries again answer in words that change at each try, where a screen reader hears them too. |
| UX-003.7 | Put the worst issue first in a list of issues, and open the first evidence of an issue. |
| UX-004.1 | Show the text of the report with the words of the command as they are, also where the panel has another word or label for the same thing. |
| UX-004.2 | Treat an entry of a table of contents as a row, and mark the entry of the section that is being read. |
| UX-004.3 | Set a title of the third level at 16 px bold, code inside text one step of the scale below the text around it, and two names of equal weight in one row at one size. |
| UX-004.4 | Let a table that needs more than its box move inside it, and show at each cut edge, in a sign and in words, that more is out of sight. |
| UX-004.5 | Draw no target with an area of touch beyond its own box, so that no two overlap. |
| UX-005.1 | Say the order of a list in the text before it, and offer the other order that a person expects as a link; the server gives each order, and the page sorts nothing. |
| UX-005.2 | Where a column is filled only in some rows, say in how many, with a link that shows only those. |
| UX-005.3 | Say that an address names nothing when it names a part that is not there, in every view, in words that are true of what was named, once for each address, heard as well as seen. |
| UX-005.4 | Show the sign of a cut edge only when something of the content is out of sight, and let no section be wider than the page for what it holds. |
| UX-005.5 | Between the title of a list that carries the main action and its first item, put at most the sentence that says what the list is and its order, and what explains why something is missing or not known. |
| UX-005.7 | Make a link to an item of a list open the list as far as the item, bring its row into view and give it the focus; a filter of one list leaves the other lists of the page as they were. |
| UX-005.8 | On the page that a ranking leads to, say why its subject is ranked: its issues, its place and its weight, with a link back. |
| UX-006.1 | Never make a picture the only way to a thing nor its only sign: a list on the same page has all that it shows, in words. |
| UX-006.2 | Tell a kind of line from the others by its width or its dashes as well as by its colour, and never give "not known" the colour of good. |
| UX-006.3 | Draw nothing outside the edges of a picture; let what does not fit scroll inside its box, with a sign of the side that has more. |
| UX-006.4 | Let a line answer to a press within 7 px of it, show that it is under the pointer and name itself; for the keyboard a picture is one stop, and its parts are reached by the list. |
| UX-006.5 | Make a saved picture show, opened alone, the same lines, boxes and key as the screen. |
| UX-006.6 | Where a picture is not drawn, say why, and put what stands in for it after the first rows of the list that carries the main action, at every width. |
| UX-006.7 | Keep a sheet over the page to 45% of the height at most, fixed to the end of the screen, with its title and "Close" in sight; a name with more lines than fit scrolls with the rest, and "Close" stays. |
| UX-006.8 | Close a sheet with Esc; never move the page behind by opening, tabbing through or closing it; put the focus back on what opened it, in sight; and let the page scroll until its last item is above the sheet. |
| UX-006.9 | In a column that stays beside a list, keep the first line of what was chosen on the screen at any scroll, let a column taller than the screen scroll by itself, and say before a choice what to choose, only from what the page has. |
| UX-006.10 | Show the measure of an order in the row, or say when all have the same; the sentence of an order is true of the list that it stands over. |
| UX-006.11 | Carry the underline of a link into every piece of a path inside it. |
| UX-006.12 | For an address that names an item that opens beside its list, put the focus on the title of what is chosen, with its row marked and in sight. |
| UX-004.8 | Make each name of a package or of an issue that the report writes a link to its page, and add no word to the text of the command. |
| UX-004.9 | Open an issue, in the triage, by its kind at the start of every line, and elsewhere by the words that tell it apart: what was counted, the start of its description, or the priority under which it is told; never by its severity. Only a package has the look of code, and for a reader of screens an issue in a list of names is called by its whole line. |
| UX-004.10 | In a table of the report, let a link answer in its own box and nowhere else, with its ring around that box in every column, and bring it whole into sight when it gets the focus by the keyboard. |
| UX-004.11 | Put the way back to the contents 24 px below what each section ends with, at every width; beside the text it puts the title of the contents in sight and leaves the page where it is. |
| UX-004.12 | Keep two links of one line at least 8 px apart below 768 px or under a coarse pointer; targets that are stacked, each in a line of its own, may touch. |
| UX-004.13 | Give a link that is a part of a sentence the height of its lines and no area of touch of its own, with its ring around its words in each line and over no other text; it is the exception to UX-003.1. |
| UX-006.13 | Where a link moves the page to what is chosen in a picture, pass the blank above the first box in sight too, unless the page did not have to move or passing it would push more off the screen than the blank is high; a press inside the picture never moves the page for a blank. |
| UX-006.14 | Move a box that is pressed in a picture clear of the shade of a cut edge, by no more than the free room at the other end of its path, counted with the borders of the boxes; less than 1 px out of sight is nothing, and gets no sign; the same press ends in the same place where the path has only one. |
| UX-006.15 | Below 768 px, set the lines of a title 28 px apart; a link in a title is 44 px high, but for one between two lines of links, which has its own line of 28 px. |
| UX-004.14 | On a return, leave a table where the person left it, also where the link that gets the focus is not whole in sight; a link that is reached by the keyboard still comes into sight. |
| UX-004.15 | Where a sentence with a link is told below a line of links, end the box of that line before the middle between the two. |
| UX-006.16 | Have in sight the boxes at both ends of the coupling that is chosen in a picture, clear of the shade where there is room; where the two do not fit, the one that its row names first, and a box wider than the frame from its beginning. |
| UX-006.17 | Lead from the top of what a change may reach to the section that has the command, at every width where that section is not right below the title; where the section tells what was not read, the name of the link says so. |
| UX-006.18 | Beside what is chosen in the page of the couplings and in the one of what a change may reach, put first the way to it in the picture, at every width; where the picture does not have it, say so there, with what alone the picture has, and offer no link to a picture with nothing marked. |
| UX-006.19 | Let a link that is taken away by a choice keep its place, so that nothing moves under the person, and take it out of the order of Tab and of the reader of screens. |
| UX-007.1 | Say on every view of a past revision which revision it shows, in sight wherever the page opens, with one action back to now that keeps the view and what is chosen in it. |
| UX-007.2 | Say of two points of a history what is in one list and not in the other, what moved the grade first, and never that an issue is new or resolved where no comparison was made. |
| UX-007.3 | Open the page of a history at once, say that it is being read and how much of it is done, tell how long is left only from its own analyses, and keep the place of the person while it fills in. |
| UX-007.4 | Say once, above a list, a reason that is the same for every item of it, and at each item only that it is the one said above. |
| UX-006.20 | Let a link to a place that is already in sight show where it leads, by the ring of that place, for the mouse as for the keyboard, and move the page only as far as what is chosen needs. |

## Revoked

| ID | Rule | Revoked on | Replaced by |
|---|---|---|---|
| UX-001.4 | Make a row of a list or of a table 36 px high, and 44 px below 768 px or under a coarse pointer; a button and the search are 44 px high. | 2026-12-24 | UX-003.1 |
| UX-001.7 | Change the layout only at 768 px and at 1024 px, keep the page 1280 px wide at most and a table 840 px at most. | 2026-12-24 | UX-003.2 |
| UX-002.2 | On going back, restore the lists that were open, the scroll and the focus on the link that was used. | 2026-12-24 | UX-004.6 |
| UX-001.9 | Break a path only after a "/". | 2026-12-24 | UX-005.6 |
| UX-004.7 | Say that an address names nothing when it names a section that is not there, once for each address. | 2026-12-24 | UX-005.3 |
| UX-003.2 | Change the layout only at 768 and 1024 px; the page is 1280 px wide at most, a table or a list of names 840 px, a block of code as wide as the page gives. | 2026-12-26 | UX-007.5 |
