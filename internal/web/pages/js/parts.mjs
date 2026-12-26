import { FITS_A_LINE, el, pathParts, withPaths } from './dom.mjs';
import { addressOf } from './route.mjs';

export const FIRST_OF_A_LIST = 20;
export const NOT_KNOWN = 'Not known';

/** A name with its number, or set apart from what says that nobody knows it. */
export const withNumber = (name, number) => (number === undefined ? `${name}: ${NOT_KNOWN}` : `${name} ${number}`);
export const SEVERITIES = ['Critical', 'High', 'Medium', 'Low'];

export const count = (number, one, many = `${one}s`) => `${number} ${number === 1 ? one : many}`;
/** The words of the link to all the issues. They have an order only when their severities are not all one. */
export function seeTheIssues({ summary, total_issues: total }) {
    if (total === 1) return 'See the issue';
    const [first, ...others] = SEVERITIES.filter(name => summary[`${name.toLowerCase()}_issues`] > 0);
    return `See the ${total} issues, ${others.length ? 'the worst first' : `all of them ${first}`}`;
}
export const packages = number => count(number, 'package');
// After each part of a path. What it starts with, "./" or "/", is no part: it says nothing at the end of a line.
const AFTER_A_PART = /(?<=\/)(?<!^["']?\.{0,2}\/)/;

/** What is typed in a terminal. It breaks only between two words and after each part of a path, and only when no line of a narrow screen
 *  has room for it. A part that has no room by itself breaks where it must. */
export const command = text => (text.length > FITS_A_LINE
    ? el('code', { class: 'long' }, text.split(/( )/).map(word => (word === ' ' ? word : word.split(AFTER_A_PART).flatMap((part, i) => [i > 0 && el('wbr'), el('span', { class: 'part' }, part)]))))
    : el('code', { class: 'command' }, text));
export const heading = (...children) => el('h1', { tabindex: '-1' }, children);

/** A directory has everywhere the name of the terminal, as a package has: the document has it where it is not this one. */
export const directoryName = ({ path, name = `./${path}/` }) => name;

/** The name of something, in which each directory above it is a link to its address. The "/" at the end of each is told apart, so that
 *  two links do not look like one. The terminal may write the letters of a path in another way, and never the "/" between them. */
export function nameWithLinks(name, above) {
    const parts = name.split('/');
    const isFromRoot = /^"?\.$/.test(parts[0]);
    let from = 0;
    const links = above.flatMap(({ path, address }) => {
        const to = path.split('/').length + Number(isFromRoot);
        const link = el('a', { href: address }, el('span', { class: 'name' }, pathParts(parts.slice(from, to).join('/'))), el('span', { class: 'end' }, '/'));
        from = to;
        return [link, el('wbr')];
    });
    return [...links, pathParts(parts.slice(from).join('/'))];
}

/** The commit that a page has the project at, in words. */
export const revisionInWords = ({ short, day }) => `The project at ${short}, of ${day}`;

export function page(panel, title, content, said = '') {
    const { project: name, revision } = panel;
    return { title: `${title}${revision ? ` at ${revision.short}` : ''} · ${name} · golang-coupling`, content, said: revision ? `${revisionInWords(revision)}. ${said}`.trim() : said };
}

/** A page in the place of the one that the address is of, whose sections are not known to be missing. */
export const withoutParts = drawn => ({ ...drawn, hasNoParts: true });

/** What an address names in a page: the title of a section, or a package of the ranking. A page has other elements with a name,
 *  which no address leads to. */
export const sectionIn = (content, name) => ['h2', 'h3', '.ranked'].flatMap(which => [...content.querySelectorAll(which)]).find(each => each.getAttribute('id') === name);

const VIEWS = {
    overview: 'The first page', directory: 'The page of this directory', package: 'The page of this package', issues: 'The list of issues',
    issue: 'The page of this issue', report: 'This report', start: 'The page “Where to start”', search: 'The search', couplings: 'This page of couplings', impact: 'This page of what a change may reach', history: 'The page of the history',
};

/** The page of a route, which says that the address names a section that the page does not have, when it does, and has apart what it
 *  says of that, for what is said of the page while it is not heard yet. A page that knows more of what is not there says it. */
export function withSectionOf({ view, section }, drawn) {
    if (!section || drawn.hasNoParts || sectionIn(drawn.content, section)) return drawn;
    const none = drawn.whyNot?.(section) ?? `${VIEWS[view]} has no such section.`;
    drawn.content.querySelector('h1').after(el('p', { class: 'notice' }, withPaths(none)));
    return { ...drawn, none, said: `${none} ${drawn.said}`.trim() };
}

/** The page of an address that leads nowhere, or to something that the project does not have, and where to go from it. */
export function missing(panel, name, next = el('a', { href: addressOf('overview') }, 'See all the packages')) {
    const title = name ? `${name} is not in this analysis` : 'There is no such page';
    return withoutParts(page(panel, title, el('div', { class: 'page narrow' },
        name ? heading(pathParts(name), ' is not in this analysis') : heading(title),
        name ? el('p', null, panel.revision ? `The project may not have had it at ${panel.revision.short}.` : `The address may be of another project, or of an older analysis. This one is of ${panel.project}.`) : null,
        el('p', null, next))));
}

/** The first of these, or all of them when the list is open, and the button that opens it, with how many rows it shows or the
 *  number that the document has. */
export function listOf(items, first, id, open, list, number = items.length) {
    const isWhole = open.includes(id) || items.length <= first;
    return [list(isWhole ? items : items.slice(0, first)), isWhole ? null : showAll(number, id, first)];
}

export const showAll = (number, id, first) => el('p', { class: 'more' }, el('button', { type: 'button', 'data-does': 'open', 'data-list': id, 'data-first': first }, `Show all ${number}`));

export const isRoot = pkg => pkg.path === '.';
export const nameInWords = pkg => (isRoot(pkg) ? '. (package at the root of the project)' : pkg.name);

/** What is said beside the name of a package. The one at the root says in its name what it is. */
export const about = (pkg, more = '') => [!isRoot(pkg) && more, pkg.not_read && 'not analyzed'].filter(Boolean).join(', ');

export function linkTo(panel, place) {
    if (place.package === undefined) {
        const directory = panel.directories[place.directory];
        return el('a', { href: addressOf('directory', directory.path) }, pathParts(directoryName(directory)));
    }
    const pkg = panel.packages[place.package];
    return el('a', { href: addressOf('package', pkg.path) }, isRoot(pkg) ? nameInWords(pkg) : pathParts(pkg.name));
}

/** Links that are rows, each a text and its address, and the name of the file that it is saved in when it is. */
export const ways = (...links) => el('ul', { class: 'ways' }, links.filter(Boolean).map(([text, address, file]) => el('li', null, el('a', { href: address, ...(file && { download: file }) }, el('span', null, withPaths(text))))));

/** The way back to the whole project, as the page has it or at this commit, above the name of what is in it. */
export const project = (panel, at) => el('nav', { 'aria-label': 'Project' }, el('a', { href: addressOf('overview', '', '', at) }, pathParts(panel.project)));
