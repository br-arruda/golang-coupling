// The page that is seen is in the address, and the section that a link led to, so that back, forward, a reload and a kept
// address all work.
const views = { directory: 'directories', package: 'packages', issues: 'issues', issue: 'issue', report: 'report', start: 'start', search: 'search' };
const NOT_ANALYZED = '#/not-analyzed';

export function addressOf(view, value = '', section = '') {
    if (view === 'overview') return section ? NOT_ANALYZED : '#/';
    return `#/${views[view]}/${value.split('/').map(encodeURIComponent).join('/')}${section && `?${section}`}`;
}

export function routeOf(hash) {
    const [typed, section = ''] = hash.split('?');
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
