import { el, pathParts } from './dom.mjs';
import { prose, row } from './issues.mjs';
import { FIRST_OF_A_LIST, NOT_KNOWN, heading, isRoot, listOf, missing, nameInWords, page, project } from './parts.mjs';
import { addressOf } from './route.mjs';
import { wideTable } from './table.mjs';

const FIRST = { id: 'look-first', title: 'Packages to look at first' };
const TOGETHER = { id: 'changed-together', title: 'Files that changed together' };

const ways = (...links) => el('ul', { class: 'ways' }, links.filter(Boolean).map(([text, address]) => el('li', null, el('a', { href: address }, text))));

// The ways to read the pairs of files, by their names in the document. The first has no name in the address.
const LISTS = { ratio: 'Highest ratio first', commits: 'Most commits first', issues: 'Evidence of an issue' };
const listAddress = name => addressOf('start', name === 'ratio' ? '' : name, TOGETHER.id);

/** Where to start: the packages that weigh the most, and what the history shows of the files, in the list of this name. The first
 *  thing to do there is to open the first package. */
export function startPage(panel, name, open) {
    const { ranking, changed_together: together } = panel.start;
    const list = name ? together.lists.find(each => each.name === name) : together.lists[0];
    if (name && !list && (!LISTS[name] || together.lists.length > 0)) return missing(panel);
    const link = ({ id, title }, total) => el('a', { href: addressOf('start', name, id) }, `${title} ${total ?? NOT_KNOWN.toLowerCase()}`);
    return page(panel, 'Where to start', el('div', { class: 'page start' },
        el('header', { class: 'title' }, project(panel), heading('Where to start'),
            el('p', { class: 'numbers' }, link(FIRST, ranking.total), link(TOGETHER, together.total))),
        section(FIRST, rankingIn(panel, ranking, open)),
        section(TOGETHER, pairsIn(panel, together, list, open))), name && list ? list.order : '');
}

const section = ({ id, title }, told) => el('section', { 'aria-labelledby': id }, el('h2', { id, tabindex: '-1' }, title), told);

function rankingIn(panel, { order, review, none, history, total, packages }, open) {
    const number = panel.total_issues;
    return [
        el('p', { class: 'quiet' }, order),
        history ? [el('p', null, prose(history)), ways(['See why', addressOf('start', '', TOGETHER.id)])] : null,
        none ? [el('p', null, none), ways(
            number > 0 && [number === 1 ? 'See the issue' : `See the ${number} issues, the worst first`, addressOf('issues')],
            ['See what was not analyzed', addressOf('overview', '', 'not-analyzed')])] : null,
        packages.length ? listOf(packages.map((each, i) => rankedIn(panel, each, i, open)), FIRST_OF_A_LIST, 'list-ranking', open,
            shown => el('ol', { id: 'list-ranking', class: 'ranking' }, shown), total) : null,
        review ? el('p', null, review) : null,
    ];
}

/** A package of the ranking: its place and why it has it, in one link to its page, and its issues below. */
function rankedIn(panel, { package: at, why, issues, others, others_left_out: leftOut }, i, open) {
    const pkg = panel.packages[at];
    const id = `others-${i}`;
    const list = (places, name) => listOf(places.map(place => row(panel.issues[place])), FIRST_OF_A_LIST, name, open,
        shown => el('ul', { id: name, class: 'list issues' }, shown));
    return el('li', null,
        el('a', { class: 'ranked', href: addressOf('package', pkg.path) }, el('span', { class: 'rank' }, i + 1), ' ',
            el('span', { class: 'named' }, el('span', { class: 'kind' }, isRoot(pkg) ? nameInWords(pkg) : pathParts(pkg.name)), ' ', el('span', { class: 'why-first' }, why))),
        list(issues, `counted-${i}`),
        leftOut ? el('details', { id, ...(open.includes(id) && { open: '' }) }, el('summary', null, leftOut), list(others, `rest-${i}`)) : null);
}

function pairsIn(panel, { about, issues, none, notes, remedy, pairs, lists }, list, open) {
    const text = none ? null : { class: 'quiet' };
    const path = file => [{ text: file, code: true }]; // as the report has it
    const cells = ({ file_a: one, file_b: other, commits, ratio, issue: at }) => [path(one), path(other), [{ text: commits }], [{ text: ratio }],
        ...(issues ? [at === undefined ? null : issueOf(panel.issues[at])] : [])];
    const table = { header: ['File', 'Changed with', 'Commits together', 'Ratio', ...(issues ? ['Issue'] : [])], numbers: [2, 3], links: [4] };
    return [
        about ? el('p', null, about) : null,
        list ? [listsIn(lists, list), el('p', null, list.order)] : null,
        issues ? el('p', { class: 'quiet' }, issues) : null,
        none ? el('p', null, none) : null,
        list ? listOf(list.pairs.map(place => cells(pairs[place])), FIRST_OF_A_LIST, 'list-pairs', open, rows => wideTable(table, rows, 'list-pairs', TOGETHER.id, true), list.total) : null,
        notes.map(note => el('p', text, prose(note))),
        remedy ? el('p', text, prose(remedy)) : null,
    ];
}

const listsIn = (lists, chosen) => el('nav', { 'aria-label': 'Ways to read the pairs' }, el('ul', { class: 'filter' }, lists.map(each => el('li', null,
    el('a', { href: listAddress(each.name), ...(each === chosen && { 'aria-current': 'page' }) }, LISTS[each.name], each.name === 'issues' ? ` ${each.total}` : '')))));

const issueOf = ({ id, issue_type: kind }) => el('a', { href: addressOf('issue', id) }, kind);
