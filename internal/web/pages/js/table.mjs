import { cellParts, el, isLongPath, isPath, pathParts, withPaths } from './dom.mjs';
import { addressOf } from './route.mjs';

const has = (parts, isSo) => parts.some(({ text }) => text.split(/\s+/).some(isSo));

/** Whether a table has more than one column of paths. One alone gets the width that the others leave, and needs no other. */
export const hasColumnsOfPaths = ({ header, rows = [] }) => header.filter((_, i) => rows.some(row => has(row[i], isPath))).length > 1;

/** A table in a box in which it moves when the screen is narrower, with the words that say where it is cut, for who does not see
 *  the sign at that edge. On a narrow screen each row is a block, in which each cell has its heading, and the roles keep it a table
 *  for who does not see it. A cell is the parts of its text, or what the page drew of it, and its name is that of the element with
 *  this address. The columns of links have what the page drew, and those of names have a link in the parts of some text. */
export function wideTable({ header, numbers = [], links = [], names = [] }, rows, id, address, isOfPaths) {
    const drawn = isOfPaths ? inCell : words;
    const drawnCell = cell => (Array.isArray(cell) ? drawn(cell) : cell);
    const ofNames = column => names.includes(column) && { class: 'of-names' };
    const kind = column => (numbers.includes(column) ? { class: 'number' } : links.includes(column) ? { class: 'link' } : ofNames(column));
    return el('div', { class: 'cut' }, el('p', { class: 'unseen', id: `${id}-cut` }),
        el('div', { class: 'wide', role: 'group', tabindex: '0', 'aria-labelledby': address, 'aria-describedby': `${id}-cut` }, el('table', { role: 'table', 'aria-labelledby': address },
            el('thead', { role: 'rowgroup' }, el('tr', { role: 'row' }, header.map((name, i) => el('th', { role: 'columnheader', scope: 'col', ...kind(i) }, name)))),
            el('tbody', { role: 'rowgroup', id }, rows.map(row => el('tr', { role: 'row', tabindex: '-1' }, row.map((cell, i) => (i === 0
                ? el('th', { role: 'rowheader', scope: 'row', ...ofNames(i) }, drawnCell(cell))
                : el('td', { role: 'cell', 'data-label': header[i] ?? '', ...kind(i) }, drawnCell(cell))))))))));
}

/** The parts of the text of a cell of a table with columns of paths. The one that has a long path has a least width, or the path
 *  would break at each directory. */
function inCell(parts) {
    return has(parts, isLongPath) ? el('span', { class: 'path' }, words(parts, cellParts)) : words(parts, cellParts);
}

/** Where the server says that a part of a text leads to: the page of a package or of an issue. */
const targetOf = ({ package: path, issue }) => (path ? addressOf('package', path) : issue && addressOf('issue', issue));

export const isLink = part => Boolean(targetOf(part));

/** The parts of a text, with those that are bold one after the other in one element. */
export function words(parts, ofPath = pathParts) {
    const drawnParts = [];
    let bold = null;
    for (const each of parts) {
        const { text, bold: isBold, code } = each;
        const written = code ? el('code', null, ofPath(text)) : withPaths(text, ofPath);
        const part = isLink(each) ? el('a', { class: 'named', href: targetOf(each) }, written) : written;
        if (isBold && bold) bold.append(...[part].flat(Infinity));
        else {
            bold = isBold ? el('strong', null, part) : null;
            drawnParts.push(bold ?? part);
        }
    }
    return drawnParts;
}
