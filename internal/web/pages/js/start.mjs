import { el, pathParts } from './dom.mjs';
import { issuesOf, prose } from './issues.mjs';
import { FIRST_OF_A_LIST, heading, isRoot, listOf, missing, nameInWords, page, project, seeTheIssues, ways, withNumber } from './parts.mjs';
import { addressOf } from './route.mjs';
import { wideTable } from './table.mjs';

const FIRST = { id: 'look-first', title: 'Packages to look at first' };
const TOGETHER = { id: 'changed-together', title: 'Files that changed together' };

// The ways to read the pairs of files, by their names in the document. The first has no name in the address.
const LISTS = { ratio: 'Highest ratio first', commits: 'Most commits first', issues: 'Evidence of an issue' };
const listAddress = name => addressOf('start', name === 'ratio' ? '' : name, TOGETHER.id);

const [LIST, PAIRS] = ['list-ranking', 'list-pairs'];

/** What an address names a package of the ranking by. */
export const inRanking = pkg => `package/${pkg.path}`;

/** The lists that have to be open for what an address names in this page to be shown. */
export const openFor = (panel, { view, section }) => (view === 'start'
    && panel.start.ranking.packages.slice(FIRST_OF_A_LIST).some(at => inRanking(panel.packages[at]) === section) ? [LIST] : []);

/** Of these lists, open in the page of a route, those that stay open in that of another, or none for a page to open as at first. The
 *  pairs of files in another order are another list, and the ranking is the same. The filters of the couplings stay as they are, for
 *  another one to be chosen, but on a narrow screen, where they are above the list. In another order of who depends on a package
 *  directly, the list of the others is the same. */
export function stillOpen(from, to, open, isNarrow) {
    if (from.view !== to.view) return undefined;
    if (from.value === to.value) return open;
    if (to.view === 'couplings') return open.filter(id => id === 'filters' && !isNarrow);
    if (to.view === 'impact') return withoutOrder(from) === withoutOrder(to) ? open.filter(id => id !== 'list-reached-0') : undefined;
    return to.view === 'start' ? open.filter(id => id !== PAIRS) : undefined;
}

function withoutOrder({ value }) {
    const asked = new URLSearchParams(value);
    asked.delete('order');
    return String(asked);
}

/** Where to start: the packages that weigh the most, and what the history shows of the files, in the list of this name. The first
 *  thing to do there is to open the first package. */
export function startPage(panel, name, open) {
    const { ranking, changed_together: together } = panel.start;
    const list = name ? together.lists.find(each => each.name === name) : together.lists[0];
    if (name && !list && (!LISTS[name] || together.lists.length > 0)) return missing(panel);
    const link = ({ id, title }, total) => el('a', { href: addressOf('start', name, id) }, withNumber(title, total));
    const drawn = page(panel, 'Where to start', el('div', { class: 'page start' },
        el('header', { class: 'title' }, project(panel), heading('Where to start'),
            el('p', { class: 'numbers' }, link(FIRST, ranking.total), link(TOGETHER, together.total))),
        section(FIRST, rankingIn(panel, ranking, name, open)),
        section(TOGETHER, pairsIn(panel, together, list, open))), name && list ? list.order : '');
    return { ...drawn, whyNot: section => notRanked(panel, section) };
}

function notRanked(panel, section) {
    const pkg = panel.packages.find(each => inRanking(each) === section);
    return pkg && `${nameInWords(pkg)} is not in the ranking of the packages to look at first.`;
}

const section = ({ id, title }, told) => el('section', { 'aria-labelledby': id }, el('h2', { id, tabindex: '-1' }, title), told);

/** Before the first package there is only the sentence on the order, and what the history lacks. */
function rankingIn(panel, { order, not_here: notHere, none, history, total, packages }, name, open) {
    const number = panel.total_issues;
    return [
        order ? el('p', { class: 'quiet' }, order) : null,
        history ? [el('p', null, prose(history)), ways(['See why', addressOf('start', name, TOGETHER.id)])] : null,
        none ? [el('p', null, none), ways(
            number > 0 && [seeTheIssues(panel), addressOf('issues')],
            ['See what was not analyzed', addressOf('overview', '', 'not-analyzed')])] : null,
        packages.length ? listOf(packages.map(at => rankedIn(panel, panel.packages[at], open)), FIRST_OF_A_LIST, LIST, open,
            shown => el('ol', { id: LIST, class: 'ranking' }, shown), total) : null,
        notHere ? el('p', { class: 'quiet' }, notHere) : null,
    ];
}

/** A package of the ranking: its place and why it has it, in one link to its page, and its issues below. */
function rankedIn(panel, pkg, open) {
    const { place, why } = pkg.ranked;
    return el('li', { class: 'grouped' },
        el('a', { id: inRanking(pkg), class: 'ranked', href: addressOf('package', pkg.path) }, el('span', { class: 'rank' }, place), ' ',
            el('span', { class: 'named' }, el('span', { class: 'kind' }, isRoot(pkg) ? nameInWords(pkg) : pathParts(pkg.name)), ' ', el('span', { class: 'why-first' }, why))),
        issuesOf(panel, pkg.issues, `-${place}`, open));
}

function pairsIn(panel, { about, issues, none, notes, remedy, base_severity: baseSeverity, pairs, lists }, list, open) {
    const text = none ? null : { class: 'quiet' };
    const path = file => [{ text: file, code: true }]; // as the report and the terminal have it
    const cells = ({ file_a: one, file_b: other, name_a: nameOfOne = one, name_b: nameOfOther = other, commits, ratio, issue: at }) => [path(nameOfOne), path(nameOfOther), [{ text: commits }], [{ text: ratio }],
        ...(issues ? [at === undefined ? null : issueOf(panel.issues[at])] : [])];
    const table = { header: ['File', 'Changed with', 'Commits together', 'Ratio', ...(issues ? ['Issue'] : [])], numbers: [2, 3], links: [4] };
    return [
        about ? el('p', null, about) : null,
        list ? [lists.length > 1 ? listsIn(lists, list) : null, el('p', null, list.order)] : null,
        issues && list?.name !== 'issues' ? el('p', { class: 'quiet' }, issues) : null,
        none ? el('p', null, none) : null,
        list ? listOf(list.pairs.map(place => cells(pairs[place])), FIRST_OF_A_LIST, PAIRS, open, rows => wideTable(table, rows, PAIRS, TOGETHER.id, true), list.total) : null,
        notes.map(note => el('p', text, prose(note))),
        remedy ? el('p', text, prose(remedy)) : null,
        baseSeverity ? el('p', text, baseSeverity) : null,
    ];
}

const listsIn = (lists, chosen) => el('nav', { 'aria-label': 'Ways to read the pairs' }, el('ul', { class: 'filter' }, lists.map(each => el('li', null,
    el('a', { href: listAddress(each.name), ...(each === chosen && { 'aria-current': 'page' }) }, LISTS[each.name], each.name === 'issues' ? ` ${each.total}` : '')))));

const issueOf = ({ id, issue_type: kind }) => el('a', { href: addressOf('issue', id) }, kind);
