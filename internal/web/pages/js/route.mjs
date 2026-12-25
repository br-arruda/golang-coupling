// The page that is seen is in the address, and the section that a link led to, so that back, forward, a reload and a kept
// address all work.
const views = { directory: 'directories', package: 'packages', issues: 'issues', issue: 'issue', report: 'report', start: 'start', search: 'search' };
const COUPLINGS = '#/couplings/';
const NOT_ANALYZED = '#/not-analyzed';

const encoded = value => value.split('/').map(encodeURIComponent).join('/');

export function addressOf(view, value = '', section = '') {
    if (view === 'overview') return section ? NOT_ANALYZED : '#/';
    return `#/${views[view]}/${encoded(value)}${section && `?${encoded(section)}`}`;
}

/** The address of some couplings: what is asked of the server for them, as it writes it, and what is chosen among them, which is the
 *  path of a package or of a module, or the two ends of a coupling. */
export function couplingsAddress(asked = '', chosen = {}, section = '') {
    const query = new URLSearchParams(asked);
    for (const [name, value] of Object.entries({ ...chosen, section })) if (value) query.set(name, value);
    return `${COUPLINGS}${query.size ? `?${query}` : ''}`;
}

/** The address of the couplings of a package or inside a directory. */
export const couplingsOf = (kind, path) => couplingsAddress(new URLSearchParams(path && { [kind]: path }));

const OF_THE_PAGE = ['chosen', 'from', 'to', 'section'];

function couplingsRoute(asked) {
    const query = new URLSearchParams(asked);
    const [path, from, to, section] = OF_THE_PAGE.map(name => query.get(name) ?? '');
    OF_THE_PAGE.forEach(name => query.delete(name));
    return { view: 'couplings', value: String(query), section, chosen: from || to ? { from, to } : path ? { chosen: path } : null };
}

function sectionOf(named) {
    try {
        return decodeURIComponent(named);
    } catch {
        return named; // which is of no section
    }
}

export function routeOf(hash) {
    const [typed, named = ''] = hash.split('?');
    if ([COUPLINGS, COUPLINGS.slice(0, -1)].includes(typed)) return couplingsRoute(hash.slice(typed.length + 1));
    const section = sectionOf(named);
    if (['', '#', '#/', '#/search/'].includes(typed)) return { view: 'overview', value: '', section };
    if (hash === NOT_ANALYZED) return { view: 'overview', value: '', section: 'not-analyzed' };
    const address = ['#/issues', '#/report', '#/start'].includes(typed) ? `${typed}/` : typed;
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
