import { drawn, el, pathParts, withPaths } from './dom.mjs';
import { prose } from './issues.mjs';
import { FIRST_OF_A_LIST, NOT_KNOWN, command, count, directoryName, heading, isRoot, listOf, nameInWords, page, packages, project, ways, withNumber, withoutParts } from './parts.mjs';
import { drawingOf, kindOf, pictureOf, sampleOf, sampleOfBox } from './picture.mjs';
import { addressOf, couplingsAddress, couplingsOf } from './route.mjs';

const FILTERS = 'filters';
const PICTURE = 'picture';
const CLOSER = 'closer';
const CHOSEN = 'chosen';
const FIRST_TO_LOOK_AT = 5;

const NAMES = { issue: 'Issue', strength: 'Strength', distance: 'Distance', volatility: 'Volatility', modules: 'Modules outside the project' };
// The values that the server calls by a word of its own.
const VALUES = { issue: { '': 'All', any: 'With an issue' }, modules: { '': 'Not shown', shown: 'Shown' } };
// The same after the word "Filters", where a value of the server has the name of its filter before it.
const IN_A_LINE = { issue: { any: 'with an issue' }, modules: { shown: 'modules outside the project shown' } };
const valueInWords = (filter, value = '') => VALUES[filter]?.[value] ?? (value || 'All');

/** What the server is asked for the page of these couplings. */
export const requestOf = asked => `/api/graph${asked && `?${asked}`}`;

/** The page of the couplings of a part of the project: what the server gave of them with the places of their picture, why it gave
 *  nothing, or that they are awaited. The first thing to do there is to choose a coupling, in the picture or in the list. */
export function couplingsPage(panel, route, open, { told, places, why, isRefused, isTrying, tries }, isNarrow) {
    if (told) return pageOfCouplings({ panel, graph: told, places, route, open, isNarrow });
    const waits = 'Loading the couplings…';
    const failed = tries > 1 ? `The couplings still could not be loaded, after ${tries} tries.` : 'The couplings could not be loaded.';
    const title = isRefused ? 'There are no such couplings' : 'Couplings';
    return withoutParts(page(panel, title, el('div', { class: 'page' },
        el('header', { class: 'title' }, project(panel), heading(title)),
        reasonOf({ why, isRefused, isTrying }, failed) ?? el('p', { class: 'quiet' }, waits)), isRefused ? why : (why && !isTrying ? failed : waits)));
}

function reasonOf({ why, isRefused, isTrying }, failed) {
    if (!why) return null;
    if (isRefused) return el('div', { class: 'narrow' }, el('p', null, prose(why)), ways(['See the couplings of the whole project', couplingsAddress()]));
    return el('div', { class: 'failure' },
        el('p', null, `${failed} The command that serves this panel may have ended (${why}).`),
        el('p', null, 'Start it again, then try again: ', command('golang-coupling --web')),
        el('button', { type: 'button', 'data-does': 'ask', 'aria-disabled': Boolean(isTrying) }, isTrying ? 'Trying…' : 'Try again'));
}

function pageOfCouplings(shown) {
    const { panel, graph, places, route, isNarrow } = shown;
    const chosen = chosenIn(graph, route.chosen);
    const none = route.chosen && !chosen ? whyNotChosen(panel, graph, route.chosen) : null;
    const picture = isDrawn(places) ? pictureSection(shown, chosen) : null;
    const list = listSections(shown, chosen);
    const drawnPage = page(panel, graph.title, el('div', { class: 'page' },
        headerOf(shown, none),
        filtersOf(shown),
        leftOutOf(graph),
        el('div', { class: 'couplings', ...(chosen && { 'data-room': 'kept' }) },
            el('div', { class: 'parts' },
                picture ? (isNarrow ? [list, picture] : [picture, list]) : [list.slice(0, 1), noPicture(shown), list.slice(1)],
                picture || graph.picture.couplings.length ? directoriesIn(graph, 'Directories inside') : null,
                saveSection(graph, picture)),
            chosenSection(shown, chosen))), none ? `${none.text} ${graph.summary}` : graph.summary);
    return { ...drawnPage, none: none?.text, whyNot: section => (section === PICTURE ? noPictureInWords(graph, places) : undefined) };
}

const isDrawn = places => Boolean(places) && !places.why;

const headerOf = ({ panel, graph, places, route, isNarrow }, none) => el('header', { class: 'title' }, project(panel), titleOf(panel, graph),
    none ? el('div', { class: 'notice' }, el('p', null, withPaths(none.text)), none.link ? ways(none.link) : null) : null,
    el('p', { class: 'quiet' }, graph.summary),
    linksOf(graph, route.chosen, isDrawn(places) ? wayBelow(isNarrow, places) : wayToNoPicture(graph, places)));

// With a picture of this height the list below it starts out of the first screen.
const HIGH = 400;

/** What comes second in the page, for a link above to lead to it when it is far. */
function wayBelow(isNarrow, { height }) {
    if (isNarrow) return [PICTURE, 'The picture'];
    return height > HIGH && [`of-${listOfGroup(0)}`, 'The list'];
}

/** Puts what the route has chosen in the page of the same couplings that is drawn already, which is then as it would be drawn again: that
 *  takes seconds with thousands of rows. */
export function chooseIn(content, panel, route, { told: graph, places }, isNarrow) {
    const shown = { panel, graph, places, route, isNarrow };
    const chosen = chosenIn(graph, route.chosen);
    content.querySelector('header').replaceWith(headerOf(shown));
    content.querySelector('.chosen')?.replaceWith(chosenSection(shown, chosen));
    if (chosen) content.querySelector('.couplings').setAttribute('data-room', 'kept'); // it is taken away where the page is known to stay
    const row = chosen && (chosen.node ? addressOfNode(graph, chosen.node) : addressOfCoupling(graph, chosen.coupling));
    const inPicture = new Set([row, ...(chosen?.node ? graph.couplings.filter(each => touches(graph, each, chosen.node)).map(each => addressOfCoupling(graph, each)) : [])]);
    for (const link of content.querySelector('.parts').querySelectorAll('a')) {
        const address = link.getAttribute('href');
        if (!link.closest('svg')) {
            if (address === row) link.setAttribute('aria-current', 'true');
            else link.removeAttribute('aria-current');
        } else link.setAttribute('class', looksWhen(inPicture.has(address), link.getAttribute('class').replace(IS_CHOSEN, '')));
    }
}

/** Whether these couplings have what an address names, or it names nothing. */
export const hasChosen = (graph, asked) => !asked || chosenIn(graph, asked) !== null;

const IS_CHOSEN = ' is-chosen';
const looksWhen = (isChosen, looks) => `${looks}${isChosen ? IS_CHOSEN : ''}`;

/** The name of the couplings, in which each directory above them leads to its own, with the same filters. */
function titleOf(panel, { title, name, above }) {
    const inName = above.filter(({ path }) => path);
    let from = 0;
    const parts = inName.flatMap(({ path, query }) => {
        const to = directoryName(path).length;
        const link = el('a', { href: couplingsAddress(query) }, el('span', { class: 'name' }, pathParts(name.slice(from, to - 1))), el('span', { class: 'end' }, '/'));
        from = to;
        return [link, el('wbr')];
    });
    return heading(title.slice(0, -name.length), parts, name.startsWith('./') ? pathParts(name.slice(from)) : name);
}

/** The links below the title. The last is to a section of the page that is after the list. */
function linksOf({ query, scope, above }, chosen, below) {
    const { package: pkg, directory } = scope;
    const links = [
        above.length > 0 && [couplingsAddress(above[0].query), 'The whole project'],
        pkg && [addressOf('package', pkg), 'The page of this package'],
        directory && [addressOf('directory', directory), 'The page of this directory'],
        below && [couplingsAddress(query, chosen, below[0]), below[1]],
    ].filter(Boolean);
    return links.length ? el('p', { class: 'numbers' }, links.map(([address, words]) => el('a', { href: address }, words))) : null;
}

/** The filters, folded, with what they are now. Each value has how many couplings there would be with it. */
function filtersOf({ graph: { filters }, open }) {
    const chosen = filters.filter(each => each.chosen).map(({ name, chosen: value }) => IN_A_LINE[name]?.[value] ?? `${NAMES[name].toLowerCase()} ${value}`);
    return el('details', { class: 'filters', id: FILTERS, ...(open.includes(FILTERS) && { open: '' }) },
        el('summary', null, `Filters: ${chosen.join(', ') || 'none'}`),
        el('div', null, filters.map(({ name, chosen: value = '', values }) => el('nav', { 'aria-label': NAMES[name] }, el('h2', null, NAMES[name]),
            el('ul', { class: 'filter' }, values.map(each => {
                const words = `${valueInWords(name, each.name)} ${each.count}`;
                const isChosen = (each.name ?? '') === value;
                return el('li', null, each.count || isChosen
                    ? el('a', { href: couplingsAddress(each.query), ...(isChosen && { 'aria-current': 'page' }) }, words)
                    : el('span', null, words));
            }))))));
}

const leftOutOf = ({ left_out: leftOut }) => (leftOut.length === 0 ? null : el('ul', { class: 'left-out' }, leftOut.map(({ text, link, query }) =>
    el('li', null, el('span', null, text), link ? el('a', { href: couplingsAddress(query) }, link) : null))));

// ---- The picture ----

function pictureSection({ panel, graph, places }, chosen) {
    const link = (looks, isChosen, address, words, parts) => drawn('a', { class: looksWhen(isChosen, looks), href: address, tabindex: '-1' }, drawn('title', null, words), parts);
    const linked = {
        line: (coupling, looks, parts) => link(looks, coupling === chosen?.coupling || touches(graph, coupling, chosen?.node), addressOfCoupling(graph, coupling), `${endsInWords(graph, coupling)}. ${factsOf(coupling)}`, parts),
        box: (node, looks, parts) => link(looks, node === chosen?.node, addressOfNode(graph, node), node.name, parts),
    };
    return el('section', { class: 'picture', 'aria-labelledby': PICTURE },
        el('h2', { id: PICTURE, tabindex: '-1' }, 'Picture'),
        el('p', { class: 'quiet', id: 'in-the-picture' }, `${graph.picture.text ? `${graph.picture.text} ` : 'The list has all that is in the picture. '}An arrow goes from a package to what it relies on.`),
        el('div', { class: 'cut', 'data-what': 'picture' }, el('p', { class: 'unseen', id: 'picture-cut' }),
            el('div', { class: 'wide', role: 'group', tabindex: '0', 'aria-labelledby': PICTURE, 'aria-describedby': 'in-the-picture picture-cut' }, pictureOf(graph, places, linked))),
        el('ul', { class: 'key', 'aria-label': 'Key of the picture' }, keyOf(panel, graph, places).map(({ sample, text }) => el('li', null, sample(), el('span', null, text)))));
}

const touches = ({ nodes }, { from, to }, node) => node !== undefined && (nodes[from] === node || nodes[to] === node);

/** What each kind of line and of box of this picture is, in words, with a sample of it. */
function keyOf({ levels }, { nodes, couplings }, { boxes, lines }) {
    const inPicture = lines.map(({ coupling }) => couplings[coupling]);
    const ends = boxes.map(({ node }) => nodes[node]);
    const line = (coupling, text) => inPicture.some(each => kindOf(each) === kindOf(coupling)) && { sample: attributes => sampleOf(coupling, attributes), text };
    const box = (node, isSo, text) => ends.some(isSo) && { sample: attributes => sampleOfBox(node, attributes), text };
    return [
        ...levels.classification.map(({ name, meaning }) => line({ classification: name }, `${name}: ${meaning}`)),
        line({ history: true }, 'Only in the history: no code ties the two, and the same commits changed them'),
        line({}, 'To a module outside the project'),
        box({ kind: 'module' }, ({ kind }) => kind === 'module', 'A module outside the project'),
        box({ kind: 'package', not_read: true }, ({ not_read: notRead }) => notRead, 'A package that was not analyzed'),
    ].filter(Boolean);
}

/** The picture for a file, which says by itself what it shows. */
export function drawingFor(panel, graph, places) {
    const { project: name, title, summary, filters, picture } = graph;
    const chosen = filters.filter(each => each.chosen).map(each => `${NAMES[each.name]}: ${valueInWords(each.name, each.chosen)}`);
    const texts = [name, summary, chosen.length ? `Filters. ${chosen.join('. ')}.` : '', picture.text ?? '', 'An arrow goes from a package to what it relies on.'];
    return drawingOf(graph, places, [title, ...texts.filter(Boolean)], keyOf(panel, graph, places));
}

/** The name of a file with these couplings, before its extension. */
export const fileNameOf = ({ scope }) => ['couplings', ...(scope.package ?? scope.directory ?? '').split(/[^\w.-]+/)].filter(each => each && each !== '.').join('-');

function noPictureInWords({ picture }, places) {
    return places?.why ? 'The picture could not be drawn.' : `There is no picture. ${picture.text ?? ''}`.trim();
}

function wayToNoPicture({ couplings, inside }, places) {
    const why = 'Why there is no picture';
    if (couplings.length === 0) return null;
    if (places?.why) return [PICTURE, why];
    return [CLOSER, inside.some(({ picture }) => picture) ? `${why}, and the parts that have one` : why];
}

/** In the place of the picture, and after the first rows of the list, which is what the page is for: the file of the picture that did
 *  not load, or the ways to a part of the project that makes one. */
function noPicture({ panel, graph, places }) {
    const { picture, couplings, inside, scope } = graph;
    if (places?.why) {
        return el('section', { class: 'picture', 'aria-labelledby': PICTURE }, el('h2', { id: PICTURE, tabindex: '-1' }, 'Picture'),
            el('p', { class: 'notice' }, `The picture could not be drawn, as the file that places its boxes did not load (${places.why}). The list has every coupling of it. If the command that serves this panel ended, start it again; then load this page again.`));
    }
    if (couplings.length === 0) return null;
    const first = scope.directory ? [] : panel.start.ranking.packages.slice(0, FIRST_TO_LOOK_AT).map(at => panel.packages[at]);
    return [
        el('section', { class: 'closer', 'aria-labelledby': CLOSER }, el('h2', { id: CLOSER, tabindex: '-1' }, 'Choose a part to see its picture'),
            el('p', null, picture.text, inside.length ? ' Choose a directory that has one, or find a package with the search.' : ' There is no directory below this one to choose. Choose a package, or a filter.'),
            inside.length ? listOfDirectories(inside) : null),
        first.length ? el('section', { class: 'closer', 'aria-labelledby': 'first' }, el('h2', { id: 'first' }, 'Or a package to look at first'),
            el('ul', { class: 'list' }, first.map(pkg => el('li', null, el('a', { href: couplingsOf('package', pkg.path) }, isRoot(pkg) ? nameInWords(pkg) : pathParts(pkg.name)), el('span', { class: 'quiet' }, pkg.ranked.why)))),
            ways(['See where to start', addressOf('start')])) : null,
    ];
}

const listOfDirectories = inside => el('ul', { class: 'list' }, inside.map(({ name, query, text }) =>
    el('li', null, el('a', { href: couplingsAddress(query) }, pathParts(name)), el('span', { class: 'quiet' }, text))));

const directoriesIn = ({ inside }, title) => (inside.length === 0 ? null : el('section', { class: 'closer', 'aria-labelledby': CLOSER },
    el('h2', { id: CLOSER, tabindex: '-1' }, title), listOfDirectories(inside)));

// ---- The list, which has all that there is ----

const listOfGroup = i => `list-couplings-${i}`;
const [BEYOND, ENDS] = ['list-beyond', 'list-ends'];

/** The parts of the list, each with its name in the page, the couplings or the nodes that it has, and the row of one of them. */
function partsOf(graph) {
    return [
        ...graph.groups.map((group, i) => ({ ...group, id: listOfGroup(i), of: group.couplings.map(at => graph.couplings[at]) })),
        ...(graph.beyond.count ? [{ ...graph.beyond, title: 'With the rest of the project', id: BEYOND, of: graph.beyond.couplings }] : []),
        { ...graph.ends, id: ENDS, of: graph.ends.nodes.map(at => graph.nodes[at]), isOfNodes: true },
    ];
}

/** The lists that have to be open for what is chosen to be in sight in them. */
export function openForChosen(graph, asked) {
    const chosen = asked && chosenIn(graph, asked);
    if (!chosen) return [];
    return partsOf(graph).filter(({ of }) => of.indexOf(chosen.coupling ?? chosen.node) >= FIRST_OF_A_LIST).map(({ id }) => id);
}

function listSections({ graph, open }, chosen) {
    return partsOf(graph).map(({ id, title, text, count: number, of, isOfNodes, scores_differ: scoresDiffer }) => el('section', { 'aria-labelledby': `of-${id}` },
        el('h2', { id: `of-${id}`, tabindex: '-1' }, withNumber(title, number)),
        text ? el('p', { class: 'quiet' }, text) : null,
        of.length ? listOf(of.map(each => (isOfNodes ? rowOfNode(graph, each, chosen) : rowOfCoupling(graph, each, chosen, scoresDiffer))), FIRST_OF_A_LIST, id, open,
            shown => el('ul', { id, class: isOfNodes ? 'list' : 'list ties' }, shown), number) : null));
}

const current = isChosen => isChosen && { 'aria-current': 'true' };

/** The names of the two ends. Only who relies on the other comes first: what the history ties has no first one. */
const endsOf = ({ nodes }, { from, to, history }, write) => [write(nodes[from]), history ? ' and ' : ' → ', write(nodes[to])];
const nameOf = node => (node.kind === 'package' ? nameInWords(node) : node.name);
const nameParts = node => (node.kind === 'package' && isRoot(node) ? nameInWords(node) : pathParts(node.name));
const endsInWords = (graph, coupling) => endsOf(graph, coupling, nameOf).join('');

function factsOf({ classification, strength, distance, volatility, references, history, issue }) {
    return [
        classification, history && 'Only in the history', strength && `Strength ${strength}`, distance && `distance ${distance}`,
        volatility && `volatility ${volatility === NOT_KNOWN ? 'not known' : volatility}`,
        references && count(references, 'reference'), issue && `issue: ${issue.kind}, ${issue.severity}`,
    ].filter(Boolean).join(' · ');
}

/** The other end alone where the title of the list says how the package of the page is tied to it, and the score first when those of
 *  its list differ: where all have the same, the text before the list says it. */
function rowOfCoupling(graph, coupling, chosen, scoresDiffer) {
    const { from, to, direction } = coupling;
    const isOneOther = direction === 'in' || direction === 'out';
    return el('li', null, el('a', { href: addressOfCoupling(graph, coupling), ...current(coupling === chosen?.coupling) },
        sampleOf(coupling), ' ',
        el('span', { class: 'named' }, el('span', { class: 'kind' }, isOneOther ? nameParts(graph.nodes[direction === 'out' ? to : from]) : endsOf(graph, coupling, nameParts)), ' ',
            el('span', { class: 'ends' }, scoresDiffer && coupling.score ? `Balance score ${coupling.score} · ` : null, factsOf(coupling)))));
}

function rowOfNode(graph, node, chosen) {
    const more = [node.kind === 'module' && 'outside the project', node.not_read && 'not analyzed', isAlone(graph, node) && 'no coupling here'].filter(Boolean).join(', ');
    return el('li', null, el('a', { href: addressOfNode(graph, node), ...current(node === chosen?.node) }, nameParts(node)), more ? el('span', { class: 'quiet' }, more) : null);
}

const isAlone = ({ nodes, ends }, node) => ends.alone.includes(nodes.indexOf(node));

// ---- What is chosen ----

const addressOfNode = ({ query }, { path }) => couplingsAddress(query, { chosen: path });
const addressOfCoupling = ({ query, nodes }, { from, to }) => couplingsAddress(query, { from: nodes[from].path, to: nodes[to].path });

function chosenIn({ nodes, couplings, beyond }, asked) {
    if (!asked) return null;
    if (asked.chosen) {
        const node = nodes.find(({ path }) => path === asked.chosen);
        return node ? { node } : null;
    }
    const coupling = [...couplings, ...beyond.couplings].find(({ from, to }) => nodes[from].path === asked.from && nodes[to].path === asked.to);
    return coupling ? { coupling } : null;
}

/** Why what the address names is not here, and where it is when the project has it. */
function whyNotChosen(panel, graph, { chosen, from, to }) {
    const named = path => panel.packages.find(each => each.path === path);
    const isModule = path => panel.modules.some(each => each.path === path);
    const inWords = path => (named(path) ? nameInWords(named(path)) : path);
    const unknown = [...new Set([chosen, from, to])].filter(path => path && !named(path) && !isModule(path)).map(path => `"${path}"`);
    if (unknown.length) return { text: `${unknown.join(' and ')} ${unknown.length > 1 ? 'are' : 'is'} not in this analysis.` };
    if (chosen && named(chosen)) {
        return { text: `${inWords(chosen)} is in the project, and has no coupling here.`, link: [`See the couplings of ${inWords(chosen)}`, couplingsOf('package', chosen)] };
    }
    if (chosen) return { text: `${chosen} is a module outside the project, and no coupling with it is here.` };
    if (!from || !to) return { text: `The address names one end of a coupling, ${inWords(from || to)}, and not the other.` };
    const [source, target] = [from, to].map(path => panel.packages.findIndex(each => each.path === path));
    const module = panel.modules.findIndex(each => each.path === to);
    const isThere = panel.couplings.some(each => each.source === source && (target < 0 ? each.module === module : each.target === target));
    const pair = `${inWords(from)} → ${inWords(to)}`;
    if (!isThere) return { text: `The project has no coupling ${pair}.` };
    const whole = new URLSearchParams({ package: from, ...(target < 0 && { modules: 'shown' }) });
    return { text: `The coupling ${pair} is in the project, and not here.`, link: ['See it among those of its package', couplingsAddress(whole, { from, to })] };
}

/** What the panel has of what is chosen, or how to choose something. Its name and the way to close it stay in sight, and the rest moves
 *  below them when it has no room. */
function chosenSection({ panel, graph, places }, chosen) {
    if (!chosen) {
        return graph.nodes.length === 0 ? null : el('aside', { class: 'chosen is-empty', 'aria-label': 'What is chosen' },
            el('p', { class: 'quiet' }, `Choose ${graph.couplings.length + graph.beyond.count ? 'a coupling or a package' : 'a package'}, ${isDrawn(places) ? 'in the picture or in the list' : 'in the list'}, to see here what is known of it.`));
    }
    const [title, ...about] = chosen.node ? aboutNode(panel, graph, chosen.node) : aboutCoupling(panel, graph, chosen.coupling);
    return el('aside', { class: 'chosen', 'aria-labelledby': CHOSEN },
        el('div', { class: 'topic' }, el('h2', { id: CHOSEN, tabindex: '-1' }, title), el('a', { class: 'close', href: couplingsAddress(graph.query) }, 'Close')),
        el('div', { class: 'cut', 'data-what': 'text' }, el('p', { class: 'unseen', id: 'chosen-cut' }),
            el('div', { class: 'deep', role: 'group', 'aria-labelledby': CHOSEN, 'aria-describedby': 'chosen-cut' }, about)));
}

const facts = (...entries) => el('dl', { class: 'facts' }, entries.filter(Boolean).map(([name, value, more]) => el('div', null, el('dt', null, name), el('dd', null, value, more ? el('span', { class: 'quiet' }, more) : null))));

function aboutCoupling({ levels }, graph, coupling) {
    const { classification, strength, distance, volatility, score, references, history, issue, from, to } = coupling;
    const level = (kind, name) => name && [levels[kind].find(each => each.name === name).meaning];
    const alone = node => node.query !== undefined && node.path !== graph.scope.package && [`See only the couplings of ${nameOf(node)}`, couplingsAddress(node.query)];
    return [
        endsOf(graph, coupling, nameParts),
        el('p', { class: 'standing' }, sampleOf(coupling), el('strong', null, history ? 'Only in the history' : classification ?? 'To a module outside the project')),
        el('p', { class: 'quiet' }, history ? level('issue', issue.kind) : level('classification', classification) ?? 'Nothing but the strength is known of what is outside the project.'),
        issue ? ways([`See the issue: ${issue.kind}, ${issue.severity}`, addressOf('issue', issue.id)]) : null,
        history ? null : facts(
            ['Strength', strength, level('strength', strength)],
            distance && ['Distance', distance, level('distance', distance)],
            ['Volatility', volatility, level('volatility', volatility)],
            score && ['Balance score', score, 'From 0.00, the worst, to 1.00'],
            ['References', references]),
        ways(alone(graph.nodes[from]), alone(graph.nodes[to])),
    ];
}

function aboutNode(panel, graph, node) {
    const title = nameParts(node);
    if (node.kind === 'module') return [title, el('p', null, 'A module outside the project'), el('p', { class: 'quiet' }, panel.modules.find(({ path }) => path === node.path).versions)];
    const pkg = panel.packages.find(({ path }) => path === node.path);
    const { level, basis } = pkg.volatility;
    return [
        title,
        isAlone(graph, node) ? el('p', null, 'It has no coupling here.') : null,
        pkg.not_read ? el('p', null, 'This package was not analyzed, so only what uses it is known.') : null,
        pkg.ranked ? el('p', null, `${pkg.ranked.why}.`) : null,
        facts(
            ['Depends on', pkg.couplings_out === undefined ? NOT_KNOWN : packages(pkg.couplings_out), 'of the whole project'],
            ['Used by', packages(pkg.couplings_in), 'of the whole project'],
            ['Volatility', level ?? NOT_KNOWN, basis]),
        ways(graph.scope.package === node.path ? null : ['See only its couplings', couplingsAddress(node.query)], ['See the page of this package', addressOf('package', node.path)]),
    ];
}

function saveSection(graph, hasPicture) {
    const name = fileNameOf(graph);
    return el('section', { class: 'save', 'aria-labelledby': 'save' }, el('h2', { id: 'save' }, 'Save'),
        hasPicture ? el('button', { type: 'button', 'data-does': 'save' }, 'Save the picture (SVG)') : null,
        ways(['Save these couplings (JSON)', requestOf(graph.query), `${name}.json`]));
}
