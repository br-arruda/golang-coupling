import { drawn, el, pathParts, withPaths } from './dom.mjs';
import { PICTURE, besideThePage, chosenFrame, current, isDrawn, isHigh, linkInPicture, looksOfSubject, markChosen, noPictureFrame, notLoaded, nothingChosen, pictureFrame, wayInPicture } from './frames.mjs';
import { FIRST_OF_A_LIST, command, heading, isRoot, listOf, nameInWords, page, project, ways } from './parts.mjs';
import { pictureOf, sampleOf, sampleOfBox } from './picture.mjs';
import { addressOf, impactOf } from './route.mjs';
import { waitingPage } from './waiting.mjs';

// What a change of a package may reach. All that is said of it, with every number, is what the server gave: nothing is followed here.

const listOfGroup = i => `list-reached-${i}`;
// The names of the lists in an address.
const SECTIONS = ['direct', 'through-others'];
const ABOUT = 'about-this-answer';
const TITLE_OF_ABOUT = 'About this answer';
const LIMITS = 'limits';
const FITTING = 'list-named';

/** What the server is asked for the page of this package. */
export const requestOf = asked => `/api/impact${asked && `?${asked}`}`;

/** The page of what a change of a package may reach: what the server gave of it with the places of its picture, why it gave nothing, or
 *  that it is awaited. The first thing to do there is to choose a package, to see the path by which the change goes to it. */
export function impactPage(panel, route, open, answer, screen) {
    const { told, places } = answer;
    if (told) return pageOfImpact({ panel, told, places, route, open, ...screen });
    const asked = Object.fromEntries(new URLSearchParams(route.value));
    const pkg = panel.packages.find(({ path }) => path === asked.package);
    return waitingPage(panel, {
        title: 'What a change may reach', waits: `Finding what a change of ${pkg ? nameInWords(pkg) : 'the package'} may reach…`, name: 'What a change may reach',
        refused: { title: 'There is no answer for this address', next: waysFrom(asked, answer, open) },
    }, answer);
}

/** Where to go from a name that is of no package, or of more than one: to what a change of each of these may reach, or to the search,
 *  which finds no test support. */
const waysFrom = ({ package: name, 'max-depth': steps, order }, { candidates = [], test_support: isTestSupport }, open) => [
    candidates.length ? listOf(candidates.map(({ path, name: shown }) => el('li', null, el('a', { href: impactOf(path, { steps, order }) }, path === '.' ? nameInWords({ path }) : pathParts(shown)))),
        FIRST_OF_A_LIST, FITTING, open, rows => el('ul', { id: FITTING, class: 'list' }, rows)) : null,
    ways(!candidates.length && !isTestSupport && name && [`Search the packages for ${name}`, addressOf('search', name)], ['See all the packages', addressOf('overview')]),
];

function pageOfImpact(shown) {
    const { panel, told, places, route } = shown;
    const chosen = chosenIn(told, route.chosen);
    const none = route.chosen && !chosen ? whyNotChosen(panel, told, route.chosen) : '';
    const lists = told.groups.map((group, i) => listSection(shown, chosen, group, i));
    const picture = isDrawn(places) ? pictureSection(shown, chosen) : withoutPicture(shown);
    const about = aboutSection(shown);
    const drawnPage = page(panel, told.title, el('div', { class: 'page' }, told.total
        ? besideThePage(chosen, [headerOf(shown, none), limitsOf(shown)], isPictureFirst(shown) ? [picture, lists, about] : [lists, about, picture], chosenSection(shown, chosen))
        : [headerOf(shown, none), about]),
    none ? `${none} ${told.summary}` : told.summary);
    return { ...drawnPage, none: none || undefined };
}

/** A picture of some of the paths shows how far the change goes, and not what it reaches, which is what the lists are for. */
const isPictureFirst = ({ told, places, isLow }) => isDrawn(places) && !isLow && !told.picture.text;

const changed = ({ nodes, package: at }) => nodes[at];
const addressIn = (told, chosen, section) => impactOf(changed(told).path, { steps: told.max_depth, order: told.order }, chosen, section);
const nameOf = node => nameInWords(node);
const nameParts = node => (isRoot(node) ? nameInWords(node) : pathParts(node.name));
const nodeOf = ({ nodes }, reached) => nodes[reached.package];
const addressOfReached = (told, reached) => addressIn(told, { chosen: nodeOf(told, reached).path });

function headerOf(shown, none) {
    const { panel, told } = shown;
    const { title, name, summary, farthest, reached } = told;
    const [before, after] = title.split(name);
    const first = farthest && reached[farthest.reached[0]];
    return el('header', { class: 'title' }, project(panel), heading(before, pathParts(name), after),
        none ? el('div', { class: 'notice' }, el('p', null, withPaths(none))) : null,
        el('p', { class: 'quiet' }, summary),
        isNotReadBelow(shown) ? null : notReadIn(told),
        isAttentionBelow(shown) ? null : attentionIn(told),
        first ? ways([`${farthest.text} ${nameOf(nodeOf(told, first))}`, addressOfReached(told, first)]) : null,
        el('p', { class: 'numbers' }, linksOf(shown).map(([address, words, isAway]) => el('a', isAway ? { class: 'away' } : { href: address }, words))));
}

/** The links below the title. The last are to what is far below in the page, when something is. On a narrow screen they have one line. The
 *  one to the picture is not seen while the picture does not have what is chosen, and keeps its place, for the page not to move. The
 *  last one is to the section with the command, and where that section tells what was not read its name says so. */
function linksOf(shown) {
    const { told, places, isNarrow, route: { chosen } } = shown;
    const links = [[addressOf('package', changed(told).path), isNarrow ? 'Its page' : 'The page of this package']];
    if (told.not_read && !isNotReadBelow(shown)) links.push([addressOf('overview', '', 'not-analyzed'), 'What was not analyzed']);
    if (isDrawn(places) && !isPictureFirst(shown)) links.push([addressIn(told, chosen, PICTURE), 'The picture', whyNotDrawn(told, chosenIn(told, chosen)) !== null]);
    else if (isDrawn(places) && isHigh(places)) links.push([addressIn(told, chosen, SECTIONS[0]), 'The list']);
    if (told.total) links.push([addressIn(told, chosen, ABOUT), told.not_read && isNotReadBelow(shown) ? 'What was not read' : TITLE_OF_ABOUT]);
    return links;
}

// How much the answer asks for and rests on is above the lists where the first of them is still on the first screen. On a narrow one,
// where nothing of it is, a link above says that code was not read.
const isAttentionBelow = ({ told, isLow }) => isLow && told.total > 0;
const isNotReadBelow = ({ told, isNarrow }) => isNarrow && told.total > 0;

const notReadIn = ({ not_read: notRead }) => (notRead ? el('p', { class: 'quiet' }, notRead) : null);
const attentionIn = ({ attention }) => el('p', { class: 'quiet' }, el('strong', null, attention.title), ` ${attention.text}`);

/** What is not above of how much the answer asks for and rests on, and how to keep it. */
function aboutSection(shown) {
    const { told } = shown;
    const { kept } = told;
    return el('section', { 'aria-labelledby': ABOUT }, el('h2', { id: ABOUT, tabindex: '-1' }, TITLE_OF_ABOUT),
        isNotReadBelow(shown) ? notReadIn(told) : null, isAttentionBelow(shown) ? attentionIn(told) : null,
        isNotReadBelow(shown) && told.not_read ? ways(['See what was not analyzed', addressOf('overview', '', 'not-analyzed')]) : null,
        el('p', { class: 'quiet' }, kept.text, kept.command ? [' ', command(kept.command)] : null));
}

/** How far the search may go, when it is not the same for all. On a narrow screen it is folded, with the limit that the answer has: the
 *  limits have many rows there, which would be before the first package. */
function limitsOf({ told: { depths, order, ...told }, isNarrow, open }) {
    if (depths.length < 2) return null;
    const TITLE = 'How far to search';
    const list = el('ul', { class: 'filter' }, depths.map(({ steps, text, chosen }) =>
        el('li', null, el('a', { href: impactOf(changed(told).path, { steps, order }), ...(chosen && { 'aria-current': 'page' }) }, text))));
    if (!isNarrow) return el('nav', { class: 'limits', 'aria-labelledby': LIMITS }, el('h2', { id: LIMITS }, TITLE), list);
    return el('details', { class: 'filters', id: LIMITS, ...(open.includes(LIMITS) && { open: '' }) },
        el('summary', null, `${TITLE}: ${depths.find(({ chosen }) => chosen).limit}`), el('div', null, el('nav', { 'aria-label': TITLE }, list)));
}

/** Puts what the route has chosen in the page of the same impact that is drawn already. */
export function chooseIn(content, panel, route, { told, places }, screen) {
    const shown = { panel, told, places, route, ...screen };
    const chosen = chosenIn(told, route.chosen);
    markChosen(content, {
        header: headerOf(shown), aside: chosenSection(shown, chosen), row: chosen && addressOfReached(told, chosen), inPicture: new Set(onPathTo(told, chosen).map(each => addressOfReached(told, each))),
    });
}

const chosenIn = (told, asked) => (asked && told.reached.find(each => nodeOf(told, each).path === asked.chosen)) || null;

/** Whether what an address names is reached, or it names nothing. */
export const hasChosen = (told, asked) => !asked || chosenIn(told, asked) !== null;

/** The lists that have to be open for what is chosen to be in sight in them. */
export function openForChosen(told, asked) {
    const at = told.reached.indexOf(chosenIn(told, asked));
    return told.groups.flatMap(({ reached }, i) => (reached.indexOf(at) >= FIRST_OF_A_LIST ? [listOfGroup(i)] : []));
}

/** The packages that a change goes through to one that it reaches, and that one. */
const onPathTo = ({ reached }, chosen) => (chosen ? reached.filter(each => chosen.path.includes(each.package)) : []);

/** Why what the address names is not here. */
function whyNotChosen(panel, told, { chosen }) {
    const pkg = panel.packages.find(({ path }) => path === chosen);
    if (!pkg) return chosen ? `"${chosen}" is not in this analysis.` : 'The address names no package.';
    if (chosen === changed(told).path) return `${nameOf(pkg)} is the package that changes.`;
    return `${nameOf(pkg)} is in the project, and is not among the packages that were found here.`;
}

// ---- The picture ----

function pictureSection({ told, places }, chosen) {
    const marked = onPathTo(told, chosen);
    const reachedAt = new Map(told.reached.map(each => [nodeOf(told, each), each]));
    const link = (looks, node, parts) => {
        const reached = reachedAt.get(node);
        return linkInPicture(looks, marked.includes(reached), addressOfReached(told, reached), `${nameOf(node)}. ${reached.text}`, parts);
    };
    return pictureFrame(`${told.picture.text ?? 'The list has all that is in the picture.'} An arrow goes from a package to what it relies on, so a change goes against the arrows.`,
        pictureOf(told, places, {
            line: ({ from }, looks, parts) => link(looks, told.nodes[from], parts),
            box: (node, looks, parts) => (node === changed(told) ? drawn('g', { class: looksOfSubject(looks, true) }, parts) : link(looks, node, parts)),
        }), key);
}

const key = [
    { sample: () => sampleOf({ kind: 'direct' }), text: 'It depends directly on the package that changes' },
    { sample: () => sampleOf({ kind: 'through' }), text: 'It depends on it through others' },
    { sample: () => sampleOf({ kind: 'through' }, { class: 'sample tie through is-chosen' }, ['band', 'gap']), text: 'The path to the package that is chosen' },
    { sample: () => sampleOfBox({ kind: 'changed' }), text: 'The package that changes' },
];

const withoutPicture = ({ told, places }) => (places?.why ? notLoaded(places.why, 'The list has every package, each with its path.') : noPictureFrame(told.picture.text, 'quiet'));

// ---- The lists, which have all that there is ----

const listSection = ({ told, open }, chosen, { title, text, count, reached, other }, i) => el('section', { 'aria-labelledby': SECTIONS[i] },
    el('h2', { id: SECTIONS[i], tabindex: '-1' }, title),
    el('p', { class: 'quiet order' }, el('span', null, text),
        other ? el('a', { href: impactOf(changed(told).path, { steps: told.max_depth, order: other.order }, null, SECTIONS[i]) }, other.text) : null),
    count ? listOf(reached.map(at => rowOf(told, told.reached[at], chosen)), FIRST_OF_A_LIST, listOfGroup(i), open, rows => el('ul', { id: listOfGroup(i), class: 'list reached' }, rows), count) : null);

const rowOf = (told, reached, chosen) => el('li', null, el('a', { href: addressOfReached(told, reached), ...current(reached === chosen) },
    el('span', { class: 'kind' }, nameParts(nodeOf(told, reached))), ' ', el('span', { class: 'ends' }, withPaths(reached.text))));

// ---- What is chosen ----

/** Why the picture does not have what is chosen, or null when it does or nothing is. */
const whyNotDrawn = ({ picture, reached }, chosen) => (!chosen || picture.couplings.includes(reached.indexOf(chosen)) ? null : `Not in the picture, which has only ${picture.only}.`);

function chosenSection({ told, places }, chosen) {
    if (!chosen) return nothingChosen(`Choose a package, ${isDrawn(places) ? 'in the picture or in the list' : 'in the list'}, to see here the path by which a change reaches it.`);
    const node = nodeOf(told, chosen);
    return chosenFrame(nameParts(node), addressIn(told), isDrawn(places) ? wayInPicture(whyNotDrawn(told, chosen), addressIn(told, { chosen: node.path }, PICTURE)) : null, [
        el('p', null, withPaths(chosen.text)),
        el('div', { class: 'way' }, el('h3', { id: 'path' }, 'The path of the change'), el('p', { class: 'quiet' }, 'It starts at ', nameParts(changed(told)), ', and each package relies on the one before it.'),
            el('ol', { class: 'steps', 'aria-labelledby': 'path' }, onPathTo(told, chosen).map(each => el('li', null, el('span', { class: 'rank' }, each.steps), ' ',
                each === chosen ? el('strong', null, nameParts(nodeOf(told, each))) : el('a', { href: addressOfReached(told, each) }, el('span', null, nameParts(nodeOf(told, each)))))))),
        ways(['See what a change of this package may reach', impactOf(node.path)], ['See the page of this package', addressOf('package', node.path)]),
    ]);
}
