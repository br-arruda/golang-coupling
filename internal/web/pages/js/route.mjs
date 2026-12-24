// The page that is seen is in the address, so that back, forward, a reload and a kept address all work.
const views = { directory: 'directories', package: 'packages', search: 'search' };

export function addressOf(view, value = '') {
    if (view === 'overview') return '#/';
    if (view === 'unseen') return '#/not-analyzed';
    return `#/${views[view]}/${value.split('/').map(encodeURIComponent).join('/')}`;
}

export function routeOf(hash) {
    if (hash === '' || hash === '#' || hash === '#/') return { view: 'overview', value: '' };
    if (hash === '#/not-analyzed') return { view: 'unseen', value: '' };
    for (const [view, name] of Object.entries(views)) {
        const start = `#/${name}/`;
        if (!hash.startsWith(start)) continue;
        try {
            return { view, value: hash.slice(start.length).split('/').map(decodeURIComponent).join('/') };
        } catch {
            break; // an address that somebody cut
        }
    }
    return { view: 'none', value: '' };
}
