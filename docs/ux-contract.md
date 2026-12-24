# UX contract — golang-coupling

> Interface rules that every agent follows. The detail of each rule is in the record of the same
> identifier in `ux/`. Goal of the product: the section "Interface" of [the vision](project.md).

| ID | Rule |
|---|---|
| UX-001.1 | Use only the spaces 4, 8, 12, 16, 24, 32 and 48 px. |
| UX-001.2 | Put 24 px between two sections, also when one is stacked above the other, and 32 px between two columns. |
| UX-001.3 | Set the title of a page at 28 px (22 px below 768 px), the title of a section at 20 px, text at 16 px and what is secondary at 14 px. |
| UX-001.4 | Make a row of a list or of a table 36 px high, and 44 px below 768 px or under a coarse pointer; a button and the search are 44 px high. |
| UX-001.5 | Give every target at least the width of its height; a link to a directory inside the title of a page is the one exception. |
| UX-001.6 | Draw one kind of button, with a border and no colour of its own, and give a strong border only to the search. |
| UX-001.7 | Change the layout only at 768 px and at 1024 px, keep the page 1280 px wide at most and a table 840 px at most. |
| UX-001.8 | Below 768 px, show a row of a table as a block: the name first, then each number with its heading. |
| UX-001.9 | Break a path only after a "/". |
| UX-002.1 | Show the first 20 rows of a list and the first 50 results of a search, then one button "Show all N", 12 px below. |
| UX-002.2 | On going back, restore the lists that were open, the scroll and the focus on the link that was used. |
| UX-002.3 | In the search, Enter opens the package whose name is the text, else the first result, and the page says which order the results are in. |
| UX-002.4 | Name a package as the terminal does: its directory from the analyzed one (`./pkg/action`), a directory with "/" at its end, the root in words. |
| UX-002.5 | Draw the four states of every list and region: loading, empty with what to do next, an error with what happened and how to solve it, and filled. |
| UX-002.6 | Show what is not known as "Not known", never as a level, a zero or the colour of what is good. |
| UX-002.7 | Show the focus as an outline of 2 px that is whole on every row, the first and the last included. |

## Revoked

| ID | Rule | Revoked on | Replaced by |
|---|---|---|---|
