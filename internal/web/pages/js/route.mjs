// The page that is seen is in the address, with the commit at which it has the project when that is not now, and the section that a link
// led to, so that back, forward, a reload and a kept address all work.
const views = { directory: 'directories', package: 'packages', issues: 'issues', issue: 'issue', report: 'report', start: 'start', search: 'search', history: 'history' };
// The views whose address asks something of the server, and has beside it what is chosen in the page.
const asking = { couplings: '#/couplings/', impact: '#/impact/' };
const NOT_ANALYZED = '#/not-analyzed';

// Before any address of the project as it was at a commit.
const AT = '#/at/';
let shownAt = '';

/** Has every address that is written from here on lead to the project as it is in the page that is shown: at this commit, or now. */
export const writeFor = (at = '') => { shownAt = at; };

/** An address of the project now, as it is for the project at a commit. */
const inRevision = (address, at) => (at ? `${AT}${encodeURIComponent(at)}${address.slice(1)}` : address);

/** Takes apart an address: the commit, which few have, and what it is with none. */
function apart(hash) {
    const [, at, rest = '/'] = hash.startsWith(AT) ? hash.slice(AT.length).match(/^([^/?]+)(\/.*)?$/) ?? [] : [];
    return at ? { at: sectionOf(at), hash: `#${rest}` } : { hash };
}

/** The same page of the project at another commit, or now. */
export const samePageAt = (hash, at) => inRevision(apart(hash).hash, at);

/** Where the server gives this of the project in the page that is shown, or at this commit. */
export const givenAt = (path, at = shownAt) => (at ? `/at/${encodeURIComponent(at)}${path}` : path);

const encoded = value => value.split('/').map(encodeURIComponent).join('/');

/** The address of a view of the project as the page that is shown has it, or at this commit. */
export function addressOf(view, value = '', section = '', at = shownAt) {
    if (view === 'overview') return inRevision(section ? NOT_ANALYZED : '#/', at);
    return inRevision(`#/${views[view]}/${encoded(value)}${section && `?${encoded(section)}`}`, at);
}

/** The page of the history, which is of no commit alone, or one of its commits there. */
export const historyAddress = (commit = '') => addressOf('history', '', commit, '');

/** The address of some couplings: what is asked of the server for them, as it writes it, and what is chosen among them, which is the
 *  path of a package or of a module, or the two ends of a coupling. */
export const couplingsAddress = (asked, chosen, section) => askingAddress({ view: 'couplings', value: asked }, chosen, section);

/** The same of any view that asks the server. */
export function askingAddress({ view, value = '' }, chosen, section = '') {
    const query = new URLSearchParams(value);
    for (const [name, each] of Object.entries({ ...chosen, section })) if (each) query.set(name, each);
    return inRevision(`${asking[view]}${query.size ? `?${query}` : ''}`, shownAt);
}

/** The address of the couplings of a package or inside a directory. */
export const couplingsOf = (kind, path) => couplingsAddress(new URLSearchParams(path && { [kind]: path }));

/** The address of what a change of a package may reach, up to so many steps from it or with no limit, with its first list in an order
 *  or as the command has it. */
export const impactOf = (path, { steps, order } = {}, chosen, section) =>
    askingAddress({ view: 'impact', value: new URLSearchParams({ package: path, ...(steps && { 'max-depth': steps }), ...(order && { order }) }) }, chosen, section);

const OF_THE_PAGE = ['chosen', 'from', 'to', 'section'];

function askingRoute(view, asked) {
    const query = new URLSearchParams(asked);
    const [path, from, to, section] = OF_THE_PAGE.map(name => query.get(name) ?? '');
    OF_THE_PAGE.forEach(name => query.delete(name));
    return { view, value: String(query), section, chosen: from || to ? { from, to } : path ? { chosen: path } : null };
}

function sectionOf(named) {
    try {
        return decodeURIComponent(named);
    } catch {
        return named; // which is of no section
    }
}

export function routeOf(whole) {
    const { at, hash } = apart(whole);
    const route = routeOfNow(hash);
    return at && route.view !== 'history' ? { ...route, at } : route;
}

function routeOfNow(hash) {
    const [typed, named = ''] = hash.split('?');
    for (const [view, address] of Object.entries(asking)) if ([address, address.slice(0, -1)].includes(typed)) return askingRoute(view, hash.slice(typed.length + 1));
    const section = sectionOf(named);
    if (['', '#', '#/', '#/search/'].includes(typed)) return { view: 'overview', value: '', section };
    if (hash === NOT_ANALYZED) return { view: 'overview', value: '', section: 'not-analyzed' };
    const address = ['#/issues', '#/report', '#/start', '#/history'].includes(typed) ? `${typed}/` : typed;
    for (const [view, name] of Object.entries(views)) {
        const start = `#/${name}/`;
        if (!address.startsWith(start)) continue;
        try {
            return { view, value: address.slice(start.length).split('/').map(decodeURIComponent).join('/'), section };
        } catch {
            break; // an address that somebody cut
        }
    }
    return { view: 'none', value: '', section: '' };
}
