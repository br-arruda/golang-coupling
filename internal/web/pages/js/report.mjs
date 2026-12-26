import { el } from './dom.mjs';
import { FIRST_OF_A_LIST, heading, listOf, page, project } from './parts.mjs';
import { addressOf } from './route.mjs';
import { hasColumnsOfPaths, hasNames, isLink, wideTable, words } from './table.mjs';
import { waitingPage } from './waiting.mjs';

export const CONTENTS = 'contents';
const linkTo = ({ address, title }) => el('a', { href: addressOf('report', '', address) }, title);

/** The page of the report: what the server gave, why it gave nothing after so many tries, or that it is awaited. */
export function reportPage(panel, answer, open) {
    const { told } = answer;
    if (told) {
        return page(panel, told.title, el('div', { class: 'page' },
            el('header', { class: 'title' }, project(panel), heading(told.title), told.blocks.map((block, i) => drawn(block, `title-${i}`, '', open))),
            el('div', { class: 'report' }, contents(told.sections), el('div', { class: 'text' }, told.sections.map(each => sectionOf(each, open))))));
    }
    return waitingPage(panel, { title: 'Report', waits: 'Loading the report…', name: 'The report' }, { ...answer, isRefused: false }); // there is one report, so nobody asks for another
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
        return listOf(block.rows ?? [], FIRST_OF_A_LIST, id, open, rows => wideTable({ ...block, names: columnsOfNames(block) }, rows, id, address, hasColumnsOfPaths(block)));
    case 'quote':
        return el('blockquote', null, words(block.text));
    default:
        return el('p', hasNames(block.text) && { class: 'names' }, words(block.text));
    }
}

/** The columns in which some text leads to the page of what it names. */
const columnsOfNames = ({ header, rows = [] }) => header.flatMap((_, i) => (rows.some(row => row[i]?.some(isLink)) ? [i] : []));

/** The kind of a list: of names that lead somewhere, each with what is told of it below it or not, or any other. */
function kindOf(items) {
    if (!items.every(({ text }) => hasNames(text))) return 'points';
    return items.some(({ items: below }) => below) ? 'points of-links in-full' : 'points of-links';
}

/** A list. Where each item is a line of names, the line is the name of the issue in it, as many have the same words. What is told below
 *  it is no part of that. */
function points(items, id) {
    const kind = kindOf(items);
    const lineOf = (text, line) => (id && kind !== 'points' ? el('span', { id: line }, words(text, undefined, line)) : words(text));
    return el('ul', { class: kind, ...(id && { id }) }, items.map(({ text, items: below }, i) =>
        el('li', { tabindex: '-1' }, lineOf(text, `${id}-${i}`), below ? points(below) : null)));
}
