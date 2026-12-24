import { cellParts, el, isLongPath, isPath, pathParts, withPaths } from './dom.mjs';
import { FIRST_OF_A_LIST, command, heading, listOf, page, project } from './parts.mjs';
import { addressOf } from './route.mjs';

const CONTENTS = 'contents';
const linkTo = ({ address, title }) => el('a', { href: addressOf('report', '', address) }, title);

/** Whether an address leads to a part of the report. A page has other elements with a name, which are of no section. */
export const hasSection = (told, section) => section === CONTENTS || Boolean(told?.sections.some(({ address }) => address === section));

/** The page of the report, at the address of this section when it names one: what the server gave, why it gave nothing after so
 *  many tries, or that it is awaited. */
export function reportPage(panel, { told, why, isTrying, tries }, open, section) {
    if (told) {
        const isMissing = section && !hasSection(told, section);
        const missing = 'This report has no such section.';
        return page(panel, told.title, el('div', { class: 'page' },
            el('header', { class: 'title' }, project(panel), heading(told.title), isMissing ? el('p', { class: 'notice' }, missing) : null, told.blocks.map((block, i) => drawn(block, `title-${i}`, '', open))),
            el('div', { class: 'report' }, contents(told.sections), el('div', { class: 'text' }, told.sections.map(each => sectionOf(each, open))))), isMissing ? missing : '');
    }
    const waits = 'Loading the report…';
    const failed = tries > 1 ? `The report still could not be loaded, after ${tries} tries.` : 'The report could not be loaded.';
    return page(panel, 'Report', el('div', { class: 'page' },
        el('header', { class: 'title' }, project(panel), heading('Report')),
        why ? el('div', { class: 'failure' },
            el('p', null, `${failed} The command that serves this panel may have ended (${why}).`),
            el('p', null, 'Start it again, then try again: ', command('golang-coupling --web')),
            el('button', { type: 'button', 'data-does': 'report', 'aria-disabled': Boolean(isTrying) }, isTrying ? 'Trying…' : 'Try again'))
            : el('p', { class: 'quiet' }, waits)), why && !isTrying ? failed : waits);
}

/** A link to each section, with those of the third level below the one that they are a part of. */
function contents(sections) {
    const groups = [];
    for (const section of sections) {
        if (section.level === 2 || groups.length === 0) groups.push({ section, parts: [] });
        else groups.at(-1).parts.push(section);
    }
    return el('nav', { class: 'contents', 'aria-labelledby': CONTENTS },
        el('h2', { id: CONTENTS, tabindex: '-1' }, 'Contents'),
        el('ul', null, groups.map(({ section, parts }) => el('li', null, linkTo(section),
            parts.length ? el('ul', null, parts.map(part => el('li', null, linkTo(part)))) : null))));
}

function sectionOf({ level, title, address, blocks }, open) {
    return el('section', { 'aria-labelledby': address },
        el(level === 2 ? 'h2' : 'h3', { id: address, tabindex: '-1' }, title),
        blocks.map((block, i) => drawn(block, `${address}-list-${i}`, address, open)),
        blocks.length ? el('p', { class: 'back' }, linkTo({ address: CONTENTS, title: 'Back to the contents' })) : null);
}

/** A block of the report. A list or a table has the name of its section. */
function drawn(block, id, address, open) {
    switch (block.kind) {
    case 'list':
        return listOf(block.items, FIRST_OF_A_LIST, id, open, items => points(items, id));
    case 'table':
        return listOf(block.rows ?? [], FIRST_OF_A_LIST, id, open, rows => table(block, rows, id, address, hasColumnsOfPaths(block)));
    case 'quote':
        return el('blockquote', null, words(block.text));
    default:
        return el('p', null, words(block.text));
    }
}

const points = (items, id) => el('ul', { class: 'points', ...(id && { id }) }, items.map(({ text, items: below }) =>
    el('li', { tabindex: '-1' }, words(text), below ? points(below) : null)));

/** A table in a box in which it moves when the screen is narrower, with the words that say where it is cut, for who does not see
 *  the sign at that edge. On a narrow screen each row is a block, in which each cell has its heading, and the roles keep it a table
 *  for who does not see it. */
function table({ header, numbers = [] }, rows, id, address, isOfPaths) {
    const drawnCell = isOfPaths ? inCell : words;
    const kind = column => numbers.includes(column) && { class: 'number' };
    return el('div', { class: 'cut' }, el('p', { class: 'unseen', id: `${id}-cut` }),
        el('div', { class: 'wide', role: 'group', tabindex: '0', 'aria-labelledby': address, 'aria-describedby': `${id}-cut` }, el('table', { role: 'table', 'aria-labelledby': address },
            el('thead', { role: 'rowgroup' }, el('tr', { role: 'row' }, header.map((name, i) => el('th', { role: 'columnheader', scope: 'col', ...kind(i) }, name)))),
            el('tbody', { role: 'rowgroup', id }, rows.map(row => el('tr', { role: 'row', tabindex: '-1' }, row.map((cell, i) => (i === 0
                ? el('th', { role: 'rowheader', scope: 'row' }, drawnCell(cell))
                : el('td', { role: 'cell', 'data-label': header[i] ?? '', ...kind(i) }, drawnCell(cell))))))))));
}

const has = (parts, isSo) => parts.some(({ text }) => text.split(/\s+/).some(isSo));

/** Whether a table has more than one column of paths. One alone gets the width that the others leave, and needs no other. */
const hasColumnsOfPaths = ({ header, rows = [] }) => header.filter((_, i) => rows.some(row => has(row[i], isPath))).length > 1;

/** The parts of the text of a cell of such a table. The one that has a long path has a least width, or the path would break at each directory. */
function inCell(parts) {
    return has(parts, isLongPath) ? el('span', { class: 'path' }, words(parts, cellParts)) : words(parts, cellParts);
}

/** The parts of a text, with those that are bold one after the other in one element. */
function words(parts, ofPath = pathParts) {
    const drawnParts = [];
    let bold = null;
    for (const { text, bold: isBold, code } of parts) {
        const part = code ? el('code', null, ofPath(text)) : withPaths(text, ofPath);
        if (isBold && bold) bold.append(...[part].flat(Infinity));
        else {
            bold = isBold ? el('strong', null, part) : null;
            drawnParts.push(bold ?? part);
        }
    }
    return drawnParts;
}
