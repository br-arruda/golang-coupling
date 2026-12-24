import { FITS_A_LINE, el, pathParts } from './dom.mjs';
import { addressOf } from './route.mjs';

export const FIRST_OF_A_LIST = 20;
export const NOT_KNOWN = 'Not known';
export const SEVERITIES = ['Critical', 'High', 'Medium', 'Low'];

export const count = (number, one, many = `${one}s`) => `${number} ${number === 1 ? one : many}`;
export const packages = number => count(number, 'package');
/** What is typed in a terminal. It breaks only between two words, and only when no line of a narrow screen has room for it. */
export const command = text => (text.length > FITS_A_LINE
    ? el('code', null, text.split(/( )/).map(word => (word === ' ' ? word : el('span', { class: 'part' }, word))))
    : el('code', { class: 'command' }, text));
export const heading = (...children) => el('h1', { tabindex: '-1' }, children);

// A directory has everywhere this name, and a package the one that the command prints in a terminal.
export const directoryName = path => `./${path}/`;

export function page(panel, title, content, said = '') {
    return { title: `${title} · ${panel.project} · golang-coupling`, content, said };
}

/** The page of an address that leads nowhere, or to something that the project does not have, and where to go from it. */
export function missing(panel, name, next = el('a', { href: addressOf('overview') }, 'See all the packages')) {
    const title = name ? `${name} is not in this analysis` : 'There is no such page';
    return page(panel, title, el('div', { class: 'page narrow' },
        name ? heading(pathParts(name), ' is not in this analysis') : heading(title),
        name ? el('p', null, `The address may be of another project, or of an older analysis. This one is of ${panel.project}.`) : null,
        el('p', null, next)));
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
        const { path } = panel.directories[place.directory];
        return el('a', { href: addressOf('directory', path) }, pathParts(directoryName(path)));
    }
    const pkg = panel.packages[place.package];
    return el('a', { href: addressOf('package', pkg.path) }, isRoot(pkg) ? nameInWords(pkg) : pathParts(pkg.name));
}

/** The way back to the whole project, above the name of what is in it. */
export const project = panel => el('nav', { 'aria-label': 'Project' }, el('a', { href: addressOf('overview') }, pathParts(panel.project)));
