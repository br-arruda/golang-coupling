import { button, el } from './dom.mjs';
import { addressOf } from './route.mjs';
import { search } from './search.mjs';

const FIRST_OF_A_LIST = 20;
const FIRST_OF_A_SEARCH = 50;
const NOT_KNOWN = 'Not known';

const count = (number, one, many = `${one}s`) => `${number} ${number === 1 ? one : many}`;
const packages = number => count(number, 'package');
const command = text => el('code', null, text);

/** The page of a route: its title, its content, and what is said to a person who does not see that it changed. */
export function pageOf(panel, route) {
    switch (route.view) {
    case 'overview':
    case 'unseen':
        return page(panel, 'Overview', overview(panel));
    case 'directory': {
        const directory = panel.directories.find(each => each.path === route.value && each.path !== '');
        return directory ? page(panel, `./${directory.path}/`, directoryPage(panel, directory)) : missing(panel, `./${route.value}/`);
    }
    case 'package': {
        const pkg = panel.packages.find(each => each.path === route.value);
        return pkg ? page(panel, pkg.name, packagePage(panel, pkg)) : missing(panel, `./${route.value}`);
    }
    case 'search':
        return searchPage(panel, route.value);
    default:
        return missing(panel);
    }
}

function page(panel, title, content, said = '') {
    return { title: `${title} · ${panel.project} · golang-coupling`, content, said };
}

export function failurePage(why, again) {
    const heading = 'The analysis could not be loaded';
    return {
        title: `${heading} · golang-coupling`,
        content: el('div', { class: 'page narrow' },
            el('h1', { tabindex: '-1' }, heading),
            el('p', null, `The command that serves this panel may have ended (${why}). Start it again with `, command('golang-coupling --web'), ', then try again.'),
            button('Try again', again)),
        said: heading,
    };
}

function missing(panel, name) {
    const heading = name ? `${name} is not in this analysis` : 'There is no such page';
    return page(panel, heading, el('div', { class: 'page narrow' },
        el('h1', { tabindex: '-1' }, heading),
        name ? el('p', null, `The address may be of another project, or of an older analysis. This one is of ${panel.project}.`) : null,
        el('p', null, el('a', { href: addressOf('overview') }, 'See all the packages'))));
}

function overview(panel) {
    const { summary } = panel;
    return el('div', { class: 'page' },
        el('header', { class: 'title' },
            el('h1', { tabindex: '-1' }, panel.project),
            el('p', { class: 'quiet' }, `${packages(summary.total_packages)}, ${count(summary.internal_couplings, 'coupling')} between them`)),
        gradeSection(panel),
        el('div', { class: 'columns' },
            el('section', { 'aria-labelledby': 'packages' },
                el('h2', { id: 'packages' }, 'Packages'),
                summary.internal_couplings === 0 ? noCoupling() : null,
                entriesTable(panel, panel.directories[0])),
            unseenSection(panel.analysis_manifest)),
        el('footer', { class: 'quiet' }, `golang-coupling ${panel.analyzer_version}. The panel shows the project as it was when the command started: run it again to see a change.`));
}

function gradeSection({ summary, grade_label: label, grade_rationale: rationale }) {
    const counts = [['Critical', summary.critical_issues], ['High', summary.high_issues], ['Medium', summary.medium_issues], ['Low', summary.low_issues]];
    const isClean = counts.every(([, number]) => number === 0);
    return el('section', { class: 'grade', 'aria-labelledby': 'grade' },
        el('h2', { id: 'grade' },
            el('span', { class: 'unseen' }, 'Grade '),
            el('span', { class: `letter letter-${summary.health_grade.toLowerCase()}` }, summary.health_grade),
            el('span', null, label)),
        el('div', { class: 'why' },
            el('p', null, rationale.summary),
            isClean
                ? el('p', null, 'No issue was found. That is no proof that there is none: ', el('a', { href: addressOf('unseen') }, 'see what was not analyzed'),
                    '. To keep it so, let ', command('golang-coupling --check'), ' fail a build that brings one.')
                : el('p', null, el('a', { href: addressOf('unseen') }, 'See what was not analyzed'), '. To read each issue, run ', command('golang-coupling --all'), ' in the project.')),
        el('div', { class: 'counts' },
            el('h3', null, 'Issues'),
            el('dl', null, counts.map(([name, number]) => el('div', { class: number === 0 ? 'none' : `some ${name.toLowerCase()}` }, el('dt', null, name), el('dd', null, number))))));
}

function noCoupling() {
    return el('p', { class: 'notice' }, 'No package of this project depends on another, so there is no coupling to judge. If you expected more packages, end the command and give it the directory of the module: ',
        command('golang-coupling --web path/to/module'), '.');
}

function unseenSection({ notes, blind_spots: blindSpots }) {
    return el('section', { class: 'not-analyzed', 'aria-labelledby': 'not-analyzed' },
        el('h2', { id: 'not-analyzed', tabindex: '-1' }, 'What was not analyzed'),
        el('h3', null, 'In this run'),
        notes.length === 0
            ? el('p', null, 'Nothing else was left out of this run.')
            : notes.map(note => el('div', { class: 'note' }, el('h4', null, inWords(note.area)), el('p', null, note.description))),
        el('h3', null, 'In any analysis'),
        blindSpots.map(spot => el('details', null, el('summary', null, inWords(spot.area)), el('p', null, spot.description))));
}

function inWords(area) {
    const words = area.replaceAll('-', ' ');
    return words.charAt(0).toUpperCase() + words.slice(1);
}

/** The table of packages and directories. Its numbers are always of packages. */
function table(caption, rows) {
    return el('div', { class: 'table' }, el('table', null,
        el('caption', { class: 'unseen' }, caption),
        el('thead', null, el('tr', null, el('th', { scope: 'col' }, 'Name'), el('th', { scope: 'col', class: 'number' }, 'Depends on'), el('th', { scope: 'col', class: 'number' }, 'Used by'))),
        el('tbody', null, rows.map(({ link, more, of }) => el('tr', null,
            el('th', { scope: 'row' }, link, more ? el('span', { class: 'quiet' }, more) : null),
            el('td', { class: 'number' }, of.couplings_out ?? NOT_KNOWN),
            el('td', { class: 'number' }, of.couplings_in))))));
}

function entriesTable(panel, directory) {
    const hasDirectories = directory.entries.some(entry => entry.directory !== undefined);
    return [
        el('p', { class: 'quiet' }, 'The numbers count packages of the project.', hasDirectories ? ' For a directory, they count only those outside it.' : ''),
        table(`What is in ${directory.path ? `./${directory.path}/` : panel.project}`, directory.entries.map(entry => {
            const of = entry.package === undefined ? panel.directories[entry.directory] : panel.packages[entry.package];
            const isDirectory = entry.package === undefined;
            const what = entry.label === '.' ? 'the package of this directory' : of.not_read && 'not analyzed';
            return { of, link: linkTo(panel, entry, isDirectory ? `${entry.label}/` : entry.label), more: isDirectory ? packages(of.packages) : what };
        })),
    ];
}

function linkTo(panel, place, label) {
    if (place.package === undefined) {
        const { path } = panel.directories[place.directory];
        return el('a', { href: addressOf('directory', path) }, label ?? `./${path}/`);
    }
    const pkg = panel.packages[place.package];
    return el('a', { href: addressOf('package', pkg.path) }, label ?? pkg.name);
}

function directoryPage(panel, directory) {
    return el('div', { class: 'page' },
        breadcrumb(panel, directory.path, false),
        el('header', { class: 'title' },
            el('p', { class: 'quiet' }, 'Directory'),
            el('h1', { tabindex: '-1' }, `./${directory.path}/`),
            el('p', { class: 'quiet' }, packages(directory.packages)),
            directory.not_read ? el('p', null, `${count(directory.not_read, 'more package was', 'more packages were')} not analyzed, so what ${directory.not_read === 1 ? 'it depends' : 'they depend'} on is not in the numbers.`) : null),
        el('section', { 'aria-labelledby': 'packages' }, el('h2', { id: 'packages' }, 'Packages'), entriesTable(panel, directory)),
        el('div', { class: 'halves' },
            ties(panel, 'Depends on', directory.couplings_out, directory.depends_on, 'No dependency on a package outside it was found.'),
            ties(panel, 'Used by', directory.couplings_in, directory.depended_on_by, 'No use by a package outside it was found.')));
}

function packagePage(panel, pkg) {
    const place = at => ({ package: at });
    const { level, basis } = pkg.volatility;
    return el('div', { class: 'page' },
        breadcrumb(panel, pkg.path, true),
        el('header', { class: 'title' },
            el('p', { class: 'quiet' }, 'Package'),
            el('h1', { tabindex: '-1' }, pkg.name),
            el('p', { class: 'quiet' }, pkg.import_path),
            pkg.not_read ? el('p', { class: 'notice' }, 'This package was not analyzed, so only what uses it is known.') : null),
        el('dl', { class: 'facts' },
            el('div', null, el('dt', null, 'Volatility'), el('dd', null, level ?? NOT_KNOWN, el('span', { class: 'quiet' }, basis))),
            el('div', null, el('dt', null, 'Declares'),
                el('dd', null, pkg.functions === undefined ? NOT_KNOWN : `${count(pkg.functions, 'function')}, ${count(pkg.types, 'type')}`))),
        level || pkg.not_read ? null : el('p', null, 'How much this package tends to change is not known. If you know it, name the package under ', command('[subdomains]'), ' in ', command('.coupling.toml'), '.'),
        el('div', { class: 'halves' },
            ties(panel, 'Depends on', pkg.couplings_out, pkg.depends_on?.map(place), 'No dependency on another package of the project was found.'),
            ties(panel, 'Used by', pkg.couplings_in, pkg.depended_on_by.map(place), 'No use by another package of the project was found.')));
}

/** What something depends on, or what uses it, from the one side of the project to the other. */
function ties(panel, heading, number, places, none) {
    const id = heading.toLowerCase().replaceAll(' ', '-');
    let told = el('p', null, none);
    if (places === undefined) told = el('p', null, NOT_KNOWN);
    else if (places.length > 0) told = longList(places.map(place => el('li', null, linkTo(panel, place), place.packages > 1 || place.directory !== undefined ? el('span', { class: 'quiet' }, packages(place.packages)) : null)));
    return el('section', { 'aria-labelledby': id },
        el('h2', { id }, heading, number ? el('span', { class: 'quiet' }, packages(number)) : null),
        told);
}

function longList(items) {
    const list = el('ul', { class: 'list' }, items.slice(0, FIRST_OF_A_LIST));
    if (items.length <= FIRST_OF_A_LIST) return list;
    return el('div', null, list, showAll(items.length, whole => {
        list.append(...items.slice(FIRST_OF_A_LIST));
        whole(items[FIRST_OF_A_LIST].children[0]);
    }));
}

/** A button that gives its place to the rest of what it is under, and the focus to the first of it. */
function showAll(number, show) {
    const place = el('p', null);
    place.append(button(`Show all ${number}`, () => show(first => {
        place.replaceChildren();
        first.focus();
    })));
    return place;
}

/** The directories above a page, each a link, and where it is. */
function breadcrumb(panel, path, isPackage) {
    const above = panel.directories.filter(({ path: each }) => each !== '' && (path.startsWith(`${each}/`) || (isPackage && path === each)));
    let from = '';
    const labels = above.map(({ path: each }) => {
        const label = each.slice(from.length).replace(/^\//, '');
        from = each;
        return el('li', null, el('a', { href: addressOf('directory', each) }, label));
    });
    const here = path.slice(from.length).replace(/^\//, '') || '.';
    return el('nav', { class: 'breadcrumb', 'aria-label': 'Where this is' }, el('ol', null,
        el('li', null, el('a', { href: addressOf('overview') }, panel.project)),
        labels,
        el('li', { 'aria-current': 'page' }, here)));
}

function searchPage(panel, query) {
    const found = search(panel.packages, query);
    const rowOf = pkg => ({ of: pkg, link: el('a', { href: addressOf('package', pkg.path) }, pkg.name), more: pkg.not_read && 'not analyzed' });
    if (found.length === 0) {
        const heading = `No package matches “${query}”`;
        return page(panel, heading, el('div', { class: 'page' },
            el('h1', { tabindex: '-1' }, heading),
            el('p', null, 'The search looks in the directory and in the import path of each package. Try fewer letters, or clear the search to go back.'),
            el('button', { type: 'button', 'data-clears': 'search' }, 'Clear the search')), heading);
    }
    const said = `${packages(found.length)} ${found.length === 1 ? 'matches' : 'match'} “${query}”`;
    const results = el('div', null, table(said, found.slice(0, FIRST_OF_A_SEARCH).map(rowOf)));
    const rest = found.length > FIRST_OF_A_SEARCH && showAll(found.length, whole => {
        const every = table(said, found.map(rowOf));
        results.replaceChildren(every);
        whole(every.children[0].children[2].children[FIRST_OF_A_SEARCH].children[0].children[0]);
    });
    return page(panel, `Search for ${query}`, el('div', { class: 'page' },
        el('h1', { tabindex: '-1' }, said),
        el('p', { class: 'quiet' }, 'Enter opens the first. The numbers count packages of the project.'),
        results, rest), said);
}
