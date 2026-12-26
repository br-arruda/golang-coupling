import { couplingsPage } from './couplings.mjs';
import { el, pathParts, withCode } from './dom.mjs';
import { issuePage, issuesOf, issuesPage, noIssue } from './issues.mjs';
import { FIRST_OF_A_LIST, NOT_KNOWN, SEVERITIES, about, command, count, directoryName, heading, isRoot, linkTo, listOf, missing, nameInWords, nameWithLinks, packages, page, project, seeTheIssues, showAll, ways, withNumber, withSectionOf } from './parts.mjs';
import { historyPage } from './history.mjs';
import { impactPage } from './impact.mjs';
import { reportPage } from './report.mjs';
import { addressOf, couplingsAddress, couplingsOf, historyAddress, impactOf } from './route.mjs';
import { nameIn, search } from './search.mjs';
import { inRanking, startPage } from './start.mjs';

const FIRST_OF_A_SEARCH = 50;

/** The page of a route: its title, its content, and what is said to a person who does not see that it changed. The lists whose
 *  names are open are shown whole, the code has what the server gave of each place that was asked for, and the answer what it gave
 *  for the page, when it is one that asks. The screen has less than 768 px when it is narrow, and less than 1024 when it is low. A button says in data-does what it does, and the panel does it. */
export const pageOf = (panel, route, ...drawnWith) => withSectionOf(route, drawnFor(panel, route, ...drawnWith));

function drawnFor(panel, route, open = [], code = new Map(), answer = {}, screen = {}) {
    switch (route.view) {
    case 'overview':
        return page(panel, 'Overview', overview(panel, open, screen));
    case 'directory': {
        const directory = panel.directories.find(each => each.path === route.value && each.path !== '');
        return directory ? page(panel, directoryName(directory), directoryPage(panel, directory, open)) : missing(panel, directoryName({ path: route.value }));
    }
    case 'package': {
        const pkg = panel.packages.find(each => each.path === route.value);
        return pkg ? page(panel, nameInWords(pkg), packagePage(panel, pkg, open)) : missing(panel, `./${route.value}`);
    }
    case 'issues':
        return issuesPage(panel, route.value, open);
    case 'issue':
        return issuePage(panel, route.value, open, code);
    case 'report':
        return route.value ? missing(panel) : reportPage(panel, answer, open);
    case 'couplings':
        return couplingsPage(panel, route, open, answer, screen);
    case 'impact':
        return impactPage(panel, route, open, answer, screen);
    case 'start':
        return startPage(panel, route.value, open);
    case 'history':
        return route.value ? missing(panel) : historyPage(panel, answer, open);
    case 'search':
        return searchPage(panel, route.value, open);
    default:
        return missing(panel);
    }
}

/** The page of an analysis that did not arrive, for this reason. It is tried again when isTrying, and was before when isAgain. */
export function failurePage({ why, isTrying = false, isAgain = false }) {
    const title = 'The analysis could not be loaded';
    const again = 'The analysis is still not available';
    return {
        title: `${title} · golang-coupling`,
        content: el('div', { class: 'page narrow' },
            heading(isAgain ? again : title),
            el('p', null, `The command that serves this panel may have ended (${why}). Start it again with `, command('golang-coupling --web'), ', then try again.'),
            el('button', { type: 'button', 'data-does': 'try', 'aria-disabled': isTrying }, isTrying ? 'Trying…' : 'Try again')),
        said: isTrying ? 'Loading the analysis…' : (isAgain ? again : title),
    };
}

function overview(panel, open, { isNarrow }) {
    const { summary } = panel;
    return el('div', { class: 'page' },
        el('header', { class: 'title' },
            heading(pathParts(panel.project)),
            el('p', { class: 'quiet' }, `${packages(summary.total_packages)}, ${count(summary.internal_couplings, 'coupling')} between them`)),
        gradeSection(panel, isNarrow),
        el('div', { class: 'columns' },
            packagesSection(panel, panel.directories[0], open, summary.internal_couplings === 0 ? noCoupling() : null),
            unseenSection(panel, open, isNarrow)),
        el('footer', { class: 'quiet' }, `golang-coupling ${panel.analyzer_version}. ${panel.revision
            ? 'This is the project as that commit has it, analyzed with the configuration of now and the history before it.'
            : 'The panel shows the project as it was when the command started: run it again to see a change.'}`));
}

/** On a narrow screen this is with what was not analyzed, so that it moves the packages no farther down, and the link to that names it. */
const theReport = () => el('li', null, el('a', { href: addressOf('report') }, 'Read the whole report'));

function gradeSection(panel, isNarrow) {
    const { summary, diagnostics, grade_label: label, grade_rationale: rationale } = panel;
    const severities = SEVERITIES.map(name => {
        const field = `${name.toLowerCase()}_issues`;
        return { name, issues: summary[field], notGraded: diagnostics[field] };
    });
    const hasDiagnostics = severities.some(({ notGraded }) => notGraded > 0);
    return el('section', { class: 'grade', 'aria-labelledby': 'grade' },
        el('h2', { id: 'grade' },
            el('span', { class: 'unseen' }, 'Grade '),
            el('span', { class: `letter letter-${summary.health_grade.toLowerCase()}` }, summary.health_grade),
            el('span', null, label)),
        el('div', { class: 'why' },
            el('p', null, withCode(rationale.summary)),
            panel.total_issues === 0 ? noIssue(false) : null,
            el('div', { class: 'both' }, el('ul', { class: 'ways' },
                panel.total_issues === 0 ? null : el('li', { class: 'next' },
                    el('a', { href: addressOf('issues') }, seeTheIssues(panel))),
                el('li', null, el('a', { href: addressOf('start') }, 'See where to start')),
                summary.internal_couplings === 0 ? null : el('li', null, el('a', { href: couplingsAddress() }, 'See the couplings between the packages')),
                el('li', null, el('a', { href: historyAddress() }, 'See the history of the grade'))),
            el('ul', { class: 'ways' },
                el('li', null, el('a', { href: addressOf('overview', '', 'not-analyzed') }, isNarrow ? 'What was not analyzed, and the report' : 'See what was not analyzed')),
                isNarrow ? null : theReport()))),
        el('div', { class: 'counts' },
            el('h3', null, 'Issues'),
            el('dl', null, severities.map(({ name, issues, notGraded }) => el('div', issues === 0 ? { class: 'none' } : null,
                el('dt', null, name), el('dd', null, issues === 0 ? 0 : el('a', { href: addressOf('issues', name.toLowerCase()), 'aria-label': `${issues} ${name}` }, issues)), notGraded > 0 ? el('dd', { class: 'quiet' }, count(notGraded, 'diagnostic')) : null))),
            hasDiagnostics ? el('p', { class: 'quiet' }, 'A diagnostic does not count for the grade.') : null));
}

function noCoupling() {
    return el('p', { class: 'notice' }, 'No package of this project depends on another, so there is no coupling to judge. If you expected more packages, end the command and give it the directory of the module: ',
        command('golang-coupling --web DIR'), '.');
}

function unseenSection(panel, open, isNarrow) {
    const { notes, blind_spots: blindSpots } = panel.analysis_manifest;
    return el('section', { class: 'not-analyzed', 'aria-labelledby': 'not-analyzed' },
        el('h2', { id: 'not-analyzed', tabindex: '-1' }, 'What was not analyzed'),
        isNarrow ? el('ul', { class: 'ways' }, theReport()) : null,
        el('h3', null, 'In this run'),
        notes.length === 0
            ? el('p', null, 'Nothing else was left out of this run.')
            : notes.map(note => el('div', { class: 'note' }, el('h4', null, inWords(note.area)), el('p', null, withCode(note.description)), namesOf(panel, note.area, open))),
        el('h3', null, 'In any analysis'),
        blindSpots.map(spot => el('details', { id: spot.area, ...(open.includes(spot.area) && { open: '' }) },
            el('summary', null, inWords(spot.area)), el('p', null, withCode(spot.description)))));
}

/** All the names of a note whose text has only the first of them. */
function namesOf(panel, area, open) {
    const names = panel.names_not_analyzed?.[area];
    if (!names) return null;
    if (!open.includes(area)) return showAll(names.length, area, 0);
    return el('ul', { id: area, class: 'names' }, names.map(name => el('li', { tabindex: '-1' }, pathParts(name))));
}

function inWords(area) {
    const words = area.replaceAll('-', ' ');
    return words.charAt(0).toUpperCase() + words.slice(1);
}

/** The table of packages and directories. Its numbers are always of packages. On a narrow screen they are below the name, each
 *  with its heading beside it, and the roles keep it a table for who does not see it. */
function table(id, caption, places) {
    const number = (label, value) => el('td', { role: 'cell', class: 'number', 'data-label': label }, value ?? NOT_KNOWN);
    return el('table', { role: 'table' },
        el('caption', { class: 'unseen' }, caption),
        el('thead', { role: 'rowgroup' }, el('tr', { role: 'row' }, ['Name', 'Depends on', 'Used by'].map((name, i) => el('th', { role: 'columnheader', scope: 'col', ...(i && { class: 'number' }) }, name)))),
        el('tbody', { role: 'rowgroup', id }, places.map(({ link, more, of }) => el('tr', { role: 'row' },
            el('th', { role: 'rowheader', scope: 'row' }, link, more ? el('span', { class: 'quiet' }, more) : null),
            number('Depends on', of.couplings_out), number('Used by', of.couplings_in)))));
}

function packagesSection(panel, directory, open, notice) {
    const hasDirectories = directory.entries.some(entry => entry.directory !== undefined);
    const places = directory.entries.map(entry => {
        if (entry.package === undefined) {
            const of = panel.directories[entry.directory];
            return { of, link: linkTo(panel, entry), more: packages(of.packages) };
        }
        const of = panel.packages[entry.package];
        return { of, link: linkTo(panel, entry), more: about(of, of.path === directory.path && 'package in this directory') };
    });
    const caption = `What is in ${directory.path ? directoryName(directory) : panel.project}`;
    return el('section', { 'aria-labelledby': 'packages' },
        el('h2', { id: 'packages' }, 'Packages'),
        notice,
        el('p', { class: 'quiet' }, 'The numbers count packages of the project.', hasDirectories ? ' For a directory, they count only those outside it.' : ''),
        listOf(places, FIRST_OF_A_LIST, 'list-packages', open, shown => table('list-packages', caption, shown)));
}

function directoryPage(panel, directory, open) {
    const { path, couplings_out: out, couplings_in: used } = directory;
    return el('div', { class: 'page' },
        el('header', { class: 'title' },
            project(panel),
            heading(nameWithLinks(directoryName(directory), directoriesAbove(panel, path))),
            el('p', { class: 'quiet' }, `Directory with ${packages(directory.packages)}`),
            directory.not_read ? el('p', null, `${count(directory.not_read, 'more package was', 'more packages were')} not analyzed, so what ${directory.not_read === 1 ? 'it depends' : 'they depend'} on is not in the numbers.`) : null,
            numbers('directory', path, out, used),
            ways(['See the couplings inside this directory', couplingsOf('directory', path)])),
        packagesSection(panel, directory, open),
        el('div', { class: 'halves' },
            ties(panel, 'Depends on', out, directory.depends_on, 'No dependency on a package outside it was found.', open),
            ties(panel, 'Used by', used, directory.depended_on_by, 'No use by a package outside it was found.', open)));
}

function packagePage(panel, pkg, open) {
    const place = at => ({ package: at });
    const { level, basis, subdomain, rests_on: restsOn, for_dependents: forDependents, left_out: leftOut } = pkg.volatility;
    const around = panel.directories.find(({ path }) => path === pkg.path);
    return el('div', { class: 'page' },
        el('header', { class: 'title' },
            project(panel),
            heading(isRoot(pkg) ? nameInWords(pkg) : nameWithLinks(pkg.name, directoriesAbove(panel, pkg.path))),
            el('p', { class: 'quiet' }, isRoot(pkg) ? '' : 'Package ', pathParts(pkg.import_name ?? pkg.import_path)),
            around ? el('p', null, 'It is in the directory ', el('a', { href: addressOf('directory', pkg.path) }, pathParts(directoryName(around))), `, with ${packages(around.packages)}.`) : null,
            pkg.not_read ? el('p', { class: 'notice' }, 'This package was not analyzed, so only what uses it is known.') : null,
            numbers('package', pkg.path, pkg.couplings_out, pkg.couplings_in),
            ways(!pkg.not_read && ['See what a change of it may reach', impactOf(pkg.path)], ['See its couplings, and how strong each is', couplingsOf('package', pkg.path)])),
        issuesSection(panel, pkg, open),
        el('section', { 'aria-labelledby': 'volatility' }, el('h2', { id: 'volatility', tabindex: '-1' }, 'Volatility and declarations'),
            el('dl', { class: 'facts' },
                el('div', null, el('dt', null, 'Volatility'), el('dd', null, level ?? NOT_KNOWN, el('span', { class: 'quiet' }, basis))),
                subdomain ? el('div', null, el('dt', null, 'Subdomain'), el('dd', null, subdomain, el('span', { class: 'quiet' }, 'declared in the configuration'))) : null,
                el('div', null, el('dt', null, 'Declares'),
                    el('dd', null, pkg.functions === undefined ? NOT_KNOWN : `${count(pkg.functions, 'function')}, ${count(pkg.types, 'type')}`))),
            el('div', { class: 'reason' },
                restsOn ? el('p', null, restsOn) : null,
                forDependents ? el('p', null, forDependents) : null,
                level || pkg.not_read ? null : el('p', null, 'If you know how much this package tends to change, name the package under ', command('[subdomains]'), ' in ', command('.coupling.toml'), '.'),
                leftOut ? el('p', { class: 'quiet' }, leftOut) : null)),
        el('div', { class: 'halves' },
            ties(panel, 'Depends on', pkg.couplings_out, pkg.depends_on?.map(place), 'No dependency on another package of the project was found.', open),
            ties(panel, 'Used by', pkg.couplings_in, pkg.depended_on_by.map(place), 'No use by another package of the project was found.', open)));
}

/** The issues of a package, below why it is one of those to look at first when it is, and what to review in it after them. */
function issuesSection(panel, pkg, open) {
    const { issues, ranked, not_read: isNotRead } = pkg;
    const { total, review } = panel.start.ranking;
    return el('section', { class: 'of-package', 'aria-labelledby': 'issues' }, el('h2', { id: 'issues', tabindex: '-1' }, 'Issues'),
        ranked ? [el('p', null, `${total === 1 ? 'The only package' : `Number ${ranked.place} of the ${total} packages`} to look at first. ${ranked.why}.`),
            ways(['See the ranking', addressOf('start', '', inRanking(pkg))])] : null,
        issues && issues.counted.length === 0 ? el('p', null, `${issues.others_left_out}.`) : null,
        issues ? el('div', { class: 'grouped' }, issuesOf(panel, issues, '', open)) : null,
        ranked ? el('p', null, review) : null,
        issues || !isNotRead ? null : el('p', null, NOT_KNOWN),
        issues || isNotRead ? null : [el('p', null, 'No issue of this package was found. That is no proof that there is none.'),
            ways(['See what was not analyzed', addressOf('overview', '', 'not-analyzed')])]);
}

/** The directories above a path, each with the address of its page. */
const directoriesAbove = (panel, path) => panel.directories.filter(({ path: above }) => above !== '' && path.startsWith(`${above}/`))
    .map(({ path: above }) => ({ path: above, address: addressOf('directory', above) }));

/** How many packages the page is tied to, each number a link to the section that names them. */
function numbers(view, path, out, used) {
    const link = (label, number) => el('a', { href: addressOf(view, path, idOf(label)) }, withNumber(label, number));
    return el('p', { class: 'numbers' }, link('Depends on', out), link('Used by', used));
}

const idOf = label => label.toLowerCase().replaceAll(' ', '-');

/** What something depends on, or what uses it, from the one side of the project to the other. */
function ties(panel, label, number, places, none, open) {
    const id = idOf(label);
    let told = el('p', null, none);
    if (number === undefined) told = el('p', null, NOT_KNOWN);
    else if (number > 0) {
        const items = places.map(place => {
            const more = place.package === undefined || place.packages > 1 ? packages(place.packages) : about(panel.packages[place.package]);
            return el('li', null, linkTo(panel, place), more ? el('span', { class: 'quiet' }, more) : null);
        });
        told = listOf(items, FIRST_OF_A_LIST, `list-${id}`, open, shown => el('ul', { id: `list-${id}`, class: 'list' }, shown));
    }
    return el('section', { 'aria-labelledby': id },
        el('h2', { id, tabindex: '-1' }, label, number ? el('span', { class: 'quiet' }, packages(number)) : null),
        told);
}

/** How the packages that a search found are ordered, and what Enter does. */
function orderOf(found, query) {
    if (found.length === 1) return 'Enter opens it.';
    const name = nameIn(found, query);
    const order = name
        ? `Packages named “${name}” come first, the nearest to the root of the project before the others; the rest are in the order of their names.`
        : 'The packages are in the order of their names.';
    return `${order} Enter opens the first.`;
}

function searchPage(panel, query, open) {
    const found = search(panel.packages, query);
    if (found.length === 0) {
        const none = `No package matches “${query}”`;
        return page(panel, none, el('div', { class: 'page' },
            heading(none),
            el('p', null, 'The search looks in the directory and in the import path of each package. Try fewer letters, or clear the search to go back.'),
            el('button', { type: 'button', 'data-does': 'clear' }, 'Clear the search')), none);
    }
    const said = `${packages(found.length)} ${found.length === 1 ? 'matches' : 'match'} “${query}”`;
    const places = found.map(pkg => ({ of: pkg, link: linkTo(panel, { package: panel.packages.indexOf(pkg) }), more: about(pkg) }));
    return page(panel, `Search for ${query}`, el('div', { class: 'page' },
        heading(said),
        el('p', { class: 'quiet' }, `${orderOf(found, query)} The numbers count packages of the project.`),
        el('section', null, listOf(places, FIRST_OF_A_SEARCH, 'list-search', open, shown => table('list-search', said, shown)))), said);
}
