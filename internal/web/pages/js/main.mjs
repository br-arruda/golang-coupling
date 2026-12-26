import * as couplings from './couplings.mjs';
import { el } from './dom.mjs';
import { PICTURE, isInPicture } from './frames.mjs';
import * as impact from './impact.mjs';
import { HISTORY, isGoingOn } from './history.mjs';
import { evidenceAt, keyOf, linesOf, openFirst, saidOf } from './issues.mjs';
import { sectionIn } from './parts.mjs';
import { keepLooks, placesIn } from './picture.mjs';
import { MARGIN, RING, bringInSight, bringInSightOfPicture, contentsAt, drawnLinkTo, elementAt, isInSight, markSection, openPicture, pictureAt, placeOf, putContents, putPicture, putSheet, putTables, sheetAt, showInContents, showInPicture, showInTable, signCuts, startOfSight, tablesAt, trimRoom } from './place.mjs';
import { addressOf, askingAddress, givenAt, routeOf, writeFor } from './route.mjs';
import { CONTENTS } from './report.mjs';
import { bandOf, leadFrom, revisionPage } from './revision.mjs';
import { search } from './search.mjs';
import { openFor, stillOpen } from './start.mjs';
import { failurePage, pageOf } from './views.mjs';

const content = document.getElementById('content');
const query = document.getElementById('query');
const said = document.getElementById('said');
const home = document.getElementById('home');
let now = null; // the analysis of the project as it was when the command started
let panel = null; // the one that is shown, which may be of the project at a commit, and null while it is awaited
let failure = null;
let last = null; // the route of the page that is shown, the lists that are open in it, where the page was put for a section, and
// what is said of one that it does not have, until the person does more there
let settled; // the wait for the end of a scroll
const codes = new Map(); // for each commit, and for now, the lines around each place that was asked for, or why there are none
const answers = new Map(); // what the server gave to each request of a page, or why there is none
let drawnFor; // what the page that is shown asked for
let reached = null; // how the page that awaits an answer was reached, and where it was left
const revisions = new Map(); // what is known of each commit whose project was opened, from the one that was opened first
let visited = null; // the request of the project at a commit that is awaited
let following; // the wait until the history is asked for again
let pressed; // the last link that chose something, with its address, and where it is when it is not in a list

// The pages in which something is chosen, in a picture or in a list. Each does the same for its own.
const choosing = { couplings, impact };
// The widths at which a page has another order, and the pages that have it.
const [narrow, low] = ['(max-width: 767px)', '(max-width: 1023px)'].map(asked => matchMedia(asked));
const ordered = [[narrow, ['overview', 'couplings', 'impact']], [low, ['impact']]];
const screenNow = () => ({ isNarrow: narrow.matches, isLow: low.matches });

/** What the page of a route asks of the server, which stays as it was when the command started, but for the history. */
function askedBy({ view, value, at = '' }) {
    if (view === 'history') return value ? undefined : HISTORY;
    const path = view === 'report' ? (value ? undefined : '/api/report') : choosing[view]?.requestOf(value);
    return path && givenAt(path, at);
}
const answerTo = route => answers.get(askedBy(route)) ?? {};

function codeOf({ at = '' }) {
    if (!codes.has(at)) codes.set(at, new Map());
    return codes.get(at);
}

// Each entry of the history keeps how its page was left: the lists that were open, where it was scrolled to, with the contents of
// the report, the tables, the picture and what is chosen, and what had the focus last. The page is drawn again on a way back or forward, so the
// panel puts it as it was, and not the browser. The focus is kept when it moves: once the browser went to another entry, that of the
// page is out of reach.
history.scrollRestoration = 'manual';
const keep = more => history.replaceState({ ...history.state, ...more }, '');
const keepPlace = more => keep({ scroll: scrollY, contents: contentsAt(content), tables: tablesAt(content), picture: pictureAt(content), sheet: sheetAt(content), ...more });

const keepFocus = element => keep({ focus: placeOf(content, element) });

function leave() {
    clearTimeout(settled);
    keepPlace();
}

function show(page, isSaid = true) {
    const [contents, tables] = [contentsAt(content), tablesAt(content)];
    document.title = page.title;
    const { commit, isRefused } = revisions.get(last?.route.at) ?? {};
    home.setAttribute('href', addressOf('overview', '', '', isRefused ? '' : last?.route.at));
    content.replaceChildren(...[commit && bandOf(commit, location.hash), page.content].filter(Boolean));
    putContents(content, contents);
    putTables(content, tables);
    signCuts(content);
    if (isSaid) said.textContent = page.said;
}

/** Draws the page that was reached, with these lists open, and says what it is unless it was said already. */
function draw(open, isSaid = true) {
    const page = pageOf(panel, last.route, open, codeOf(last.route), answerTo(last.route), screenNow());
    const picture = drawnFor === askedBy(last.route) ? pictureAt(content) : undefined;
    show(page, isSaid);
    if (picture === undefined) openPicture(content);
    else putPicture(content, picture);
    drawnFor = askedBy(last.route);
    if (isSaid) last.none = page.none;
    last.open = open;
    open.forEach(read);
    follow();
}

/** Asks for the lines of an evidence of the page, once, or again when they did not arrive. */
async function read(id) {
    const { route } = last;
    const evidence = evidenceAt(panel, route, id);
    const code = codeOf(route);
    const key = evidence && keyOf(evidence);
    const known = code.get(key);
    if (!evidence || known && (known.around || known.isTrying)) return;
    const put = answer => {
        const state = { ...answer, isPast: Boolean(route.at) };
        code.set(key, state);
        const shown = last.route.at === route.at && panel && evidenceAt(panel, last.route, id);
        if (!shown || keyOf(shown) !== key) return;
        const box = document.getElementById(`lines-${id}`);
        const hadFocus = box?.contains(document.activeElement);
        box?.replaceChildren(...[linesOf(evidence, id, state)].flat().filter(Boolean));
        if (hadFocus) (box.querySelector('button') ?? box.querySelector('pre'))?.focus({ preventScroll: true });
        said.textContent = [last.none, saidOf(evidence, state)].filter(Boolean).join(' ');
    };
    const tries = (known?.tries ?? 0) + 1;
    put({ ...known, isTrying: true });
    const isShown = () => last.route.at === route.at && last.route.value === route.value;
    const answer = await answered(givenAt(`/api/lines?file=${encodeURIComponent(evidence.file)}&line=${evidence.line}`, route.at), 'around', isShown);
    if (answer) put({ ...answer, tries });
    else code.delete(key);
}

/** What the server gives at an address, under this name, or why it gives nothing. It is busy when it asks to be asked again. */
async function given(address, name, signal) {
    try {
        const answer = await fetch(address, { signal });
        if (answer.status === 503) return { isBusy: true };
        if (answer.ok) return { [name]: await answer.json() };
        if (answer.headers.get('Content-Type') === 'application/json') return { isRefused: true, ...await answer.json() };
        return { isRefused: true, why: (await answer.text()).trim() || `it answered ${answer.status}` };
    } catch (error) {
        return { why: error.message };
    }
}

/** Asks for what the page of the route shows: once, or again when it did not arrive. A picture has its places before it is shown. */
async function ask(route) {
    const address = askedBy(route);
    const before = answerTo(route);
    const tries = (before.tries ?? 0) + 1;
    answers.set(address, { ...before, isTrying: true });
    const found = await answered(address, 'told', () => askedBy(last.route) === address);
    if (!found) {
        answers.delete(address);
        return;
    }
    const answer = { ...found, tries, givenAt: Date.now() };
    if (answer.told && choosing[route.view]) answer.places = await placesIn(answer.told);
    answers.set(address, answer);
    if (askedBy(last.route) !== address) return;
    if (answer.told) {
        const { how, ...left } = reached;
        keep(left); // the page that waited was short, and may have been scrolled since
        render(how);
    } else draw(last.open);
}

const aSecond = () => new Promise(done => { setTimeout(done, 1000); });

/** What the server gives at an address, which is asked for again each second while the server is busy or still finds what there is, as
 *  long as it is wanted. */
async function answered(address, name, isWanted, signal) {
    for (;;) {
        const answer = await given(address, name, signal);
        if (!answer.isBusy && !answer[name]?.is_reading) return answer;
        if (!isWanted()) return null;
        await aSecond();
        if (!isWanted()) return null;
    }
}

/** Asks for the project at a commit, whose analysis may have to be made, and shows it. A person who goes to another commit meanwhile
 *  leaves the request, so that the server does not make an analysis for nobody. */
async function visit(at) {
    const request = new AbortController();
    visited = { at, request };
    const { signal } = request;
    const { commit: before, tries = 0 } = revisions.get(at) ?? {};
    const tell = state => {
        revisions.set(at, { ...revisions.get(at), ...state });
        awaitRevision();
    };
    tell({ isTrying: true, tries: tries + 1 });
    const { told: commit = before, ...failed } = before ? {} : await given(givenAt('/api/commit', at), 'told', signal);
    if (signal.aborted) return;
    if (commit) tell({ commit });
    const isWanted = () => {
        if (!signal.aborted) tell({ isBehind: true });
        return !signal.aborted;
    };
    const answer = commit ? await answered(givenAt('/api/panel', at), 'told', isWanted, signal) : failed;
    if (signal.aborted) return;
    visited = null;
    if (!answer.told) {
        revisions.set(at, { commit, tries: tries + 1, ...answer });
        awaitRevision();
        return;
    }
    revisions.delete(at); // it is the last that was opened
    revisions.set(at, { commit, panel: answer.told });
    forgetTheOldest();
    const { how, ...left } = reached;
    keep(left);
    render(how);
}

// Each has all of the document of the project, and all that was asked for of it. The server keeps more of them.
const MOST_REVISIONS = 3;

function forgetTheOldest() {
    for (const at of [...revisions.keys()].slice(0, -MOST_REVISIONS)) {
        revisions.delete(at);
        codes.delete(at);
        for (const address of [...answers.keys()]) if (address.startsWith(givenAt('/', at))) answers.delete(address);
    }
}

/** Draws the page of a project that is awaited, or why it does not arrive. What had the focus has it again. */
function awaitRevision() {
    const { at } = last.route;
    const page = revisionPage(now, at, revisions.get(at) ?? {});
    const place = content.contains(document.activeElement) && document.activeElement.localName !== 'h1' && placeOf(content, document.activeElement);
    const hadFocus = content.contains(document.activeElement);
    show(page, said.textContent !== page.said);
    if (hadFocus) ((place && elementAt(content, place)) || content.querySelector('h1')).focus({ preventScroll: true });
}

/** Asks for the history again, a second after it was given, until all of it is there or another page is shown. A person who comes back to
 *  it later has it asked for at once. */
function follow() {
    clearTimeout(following);
    const { told, why, givenAt: then } = answerTo(last.route);
    if (last.route.view === 'history' && told && !why && isGoingOn(told)) following = setTimeout(goOn, Math.max(0, then + 1000 - Date.now()));
}

async function goOn() {
    const { told: before } = answers.get(HISTORY);
    const { told, why } = await given(HISTORY, 'told');
    answers.set(HISTORY, told ? { told, givenAt: Date.now() } : { told: before, why: why ?? 'it gives no answer' });
    if (askedBy(last.route) !== HISTORY) return;
    const page = pageOf(panel, last.route, last.open, codeOf(last.route), answerTo(last.route), screenNow());
    refresh(page);
    if (why) said.textContent = 'The history does not arrive any more.';
    else if (!isGoingOn(told)) said.textContent = `All the commits are analyzed. ${page.said}`;
    follow();
}

/** Puts in the page that is shown each part that is another one now, and leaves the others as they are, with what a person has open,
 *  marked or under the pointer there. What is in sight stays where it is while what is above it gets longer. */
function refresh(page) {
    const partsOf = within => new Map([...within.querySelectorAll('.live')].map(part => [part.getAttribute('id'), part]));
    const shown = partsOf(content);
    const first = [...shown.values()].find(part => part.getBoundingClientRect().bottom > 0);
    const [name, top] = [first?.getAttribute('id'), first?.getBoundingClientRect().top];
    for (const [id, part] of partsOf(page.content)) {
        const old = shown.get(id);
        if (old.textContent === part.textContent) continue;
        const place = old.contains(document.activeElement) && placeOf(old, document.activeElement);
        old.replaceWith(part);
        if (place) (elementAt(part, place) ?? content.querySelector('h1')).focus({ preventScroll: true });
    }
    const moved = scrollY > 0 && name ? document.getElementById(name).getBoundingClientRect().top - top : 0;
    if (moved) scrollTo(0, scrollY + moved);
}

/** Shows the page of the address. It was just opened, a link was followed to it, the person went back or forward to it, or it arrived
 *  after it was tried again. A person who is writing in the search stays there. */
function render(how) {
    if (!now) return;
    const route = routeOf(location.hash);
    writeFor(route.at);
    if (visited && visited.at !== route.at) {
        visited.request.abort();
        revisions.delete(visited.at);
        visited = null;
    }
    const band = content.querySelector('.at-commit');
    if (band) leadFrom(band, location.hash); // the page may stay, with something else chosen in it
    panel = route.at ? revisions.get(route.at)?.panel ?? null : now;
    if (!panel) return renderAwaited(route, how);
    const { told, isTrying, isRefused } = answerTo(route);
    const open = history.state?.open ?? openFirst(panel, route);
    const wanted = [...openFor(panel, route), ...(told && route.chosen ? choosing[route.view].openForChosen(told, route.chosen) : [])];
    keep({ open: [...open, ...wanted.filter(id => !open.includes(id))] });
    const { scroll, focus, contents, tables, picture, sheet } = history.state;
    const isWriting = document.activeElement === query;
    const from = last?.route;
    const isWaiting = Boolean(reached);
    reached = null;
    const isLedToChosen = told && !isWaiting && how === 'followed' && isWayToChosen(from, route);
    const isInPage = told && !isWaiting && isChoiceIn(from, route) && choosing[route.view].hasChosen(told, route.chosen);
    if (isInPage && how === 'followed') return choose(from, route);
    const shown = last;
    last = { route };
    if (askedBy(route) && !told) {
        reached = { how, scroll, focus, contents, tables, picture, sheet };
        if (!isTrying && !isRefused) ask(route);
    }
    if (isInPage) {
        drawChoice(shown);
        signCuts(content);
    } else draw(history.state.open, !isLedToChosen);
    if (!isWriting || route.view !== 'search') query.value = route.view === 'search' ? route.value : '';
    const isNew = how === 'followed' || how === 'tried' || scroll === undefined;
    if (isNew && route.section && !isWriting) {
        reach(route.section);
        return keepPlace();
    }
    scrollTo(0, isNew ? 0 : scroll);
    if (isNew && whatIsChosen()) bringInSight(content, rowTo(askingAddress(route, route.chosen)), true);
    markSection(content);
    if (!isNew) {
        putContents(content, contents ?? 0);
        putTables(content, tables);
        signCuts(content);
    }
    if (how === 'returned') putSheet(content, sheet ?? 0); // a reload gives the focus to its title, which may be in there
    if (isNew) showChosen();
    else if (picture !== undefined) putPicture(content, picture);
    if (isWriting) return;
    keepPlace();
    if (how === 'opened' && !whatIsChosen()) return;
    const focused = isNew || how === 'opened' ? whatIsChosen() : elementAt(content, focus);
    if (focused && choosing[route.view]) bringInSight(content, focused);
    if (how === 'returned' && !isInPage) focused?.setAttribute('data-returned', '');
    (focused || content.querySelector('h1')).focus({ preventScroll: true });
    if (!isNew) putTables(content, tables); // the focus moves the table to its link when the last thing that was used is the keyboard
    trimRoom(content);
    showInContents(content, focused);
}

/** Shows that the project at the commit of the address is awaited. The page is put as it was left once it is there. */
function renderAwaited(route, how) {
    const { scroll, focus, contents, tables, picture, sheet } = history.state ?? {};
    last = { route };
    clearTimeout(following);
    reached = { how, scroll, focus, contents, tables, picture, sheet };
    if (visited || revisions.get(route.at)?.isRefused) awaitRevision();
    else visit(route.at);
    scrollTo(0, 0);
    if (how !== 'opened' && document.activeElement !== query) content.querySelector('h1').focus({ preventScroll: true });
}

/** Whether a link leads from a page to the same page, with something else chosen in it. */
const isChoiceIn = (from, to) => isSamePage(from, to) && !to.section;
const isSamePage = (from, to) => Boolean(choosing[to.view]) && from?.at === to.at && from?.view === to.view && from.value === to.value;

/** Whether a link leads from a page to the picture in it, with the same chosen. What is said of the page was heard already. */
const isWayToChosen = (from, to) => to.section === PICTURE && Boolean(to.chosen) && isSamePage(from, to) && askingAddress(from, from.chosen) === askingAddress(to, to.chosen);

/** Shows what was chosen in a page, or closes it. What is chosen is said beside the list and the picture, or over the end
 *  of the screen, and has the focus; after it is closed, what opened it has it. The page moves only as much as it takes for what was
 *  pressed, and then for what gets the focus again, to be in sight. */
function choose(from, route) {
    const scroll = scrollY;
    const shown = last;
    last = { route };
    drawChoice(shown);
    scrollTo(0, scroll);
    const shownThere = showChosen();
    signCuts(content);
    const opener = openerOf(route.chosen ? route : from);
    // A link above leads to the whole of a path; in the picture, what was pressed is there already, or a part of it.
    const isPicked = opener?.closest('header') ? bringInSightOfPicture(content, shownThere, true) : opener?.closest('svg') && bringInSightOfPicture(content, shownThere.length ? [drawnLinkTo(content, askingAddress(route, route.chosen))] : []);
    if (!isPicked) bringInSight(content, opener);
    (whatIsChosen() ?? opener ?? content.querySelector('h1')).focus({ preventScroll: true });
    trimRoom(content);
    keepPlace();
}

/** Marks what the route has chosen in the page that was shown, or draws the page again when another list is open in it. The name of what
 *  is chosen is heard as it gets the focus, so what is said is only where it is marked. */
function drawChoice(shown) {
    const { open } = history.state;
    const isSame = open.length === shown.open.length && open.every(id => shown.open.includes(id));
    if (isSame) {
        choosing[last.route.view].chooseIn(content, panel, last.route, answerTo(last.route), screenNow());
        last.open = open;
    } else draw(open, false);
    said.textContent = whatIsChosen() ? `It is marked in the list${isInPicture(content) ? ' and in the picture' : ''}.` : 'Nothing is chosen.';
}

/** Has in sight, in the picture, what the page has chosen, and gives it. */
function showChosen() {
    const { route } = last;
    const { told } = answerTo(route);
    return showInPicture(content, askingAddress(route, route.chosen), told && route.chosen ? choosing[route.view].endsInPicture?.(told, route.chosen) : []);
}

const whatIsChosen = () => content.querySelector('.topic')?.querySelector('h2');

/** What was pressed for this to be chosen, or the link of the list to it when an address chose it. Where the page was drawn again since,
 *  it is the one in its place: of a picture the box, which is after the line that may have the same address. */
function openerOf(route) {
    const address = askingAddress(route, route.chosen);
    if (pressed?.address !== address) return rowTo(address);
    if (content.contains(pressed.link)) return pressed.link;
    const drawnIn = pressed.isIn && content.querySelector(pressed.isIn);
    return (drawnIn && [...drawnIn.querySelectorAll('a')].findLast(link => link.getAttribute('href') === address)) || rowTo(address);
}

/** The link of the list to this address, which the picture and the text above it may have too. */
const rowTo = address => [...content.querySelector('.parts').querySelectorAll('li')].map(item => item.querySelector('a')).find(link => link?.getAttribute('href') === address);

/** Goes to the contents of the report where they are beside its text: they move to their own start, and the page stays where it is. */
function goToContents(heading) {
    heading.focus({ preventScroll: true });
    markSection(content);
    putContents(content, 0);
    last.chosenAt = scrollY;
}

/** Shows a section of the page, whose title has the focus. A link to the picture leads to what is chosen in it, which may be far below
 *  the title: the picture has the focus when the title is out of sight. When what was chosen is in sight, as after
 *  it was pressed in the picture, the page moves only for the rest of its path to be too, and the ring of the picture shows where the link led. */
function reach(section) {
    const heading = sectionIn(content, section) ?? content.querySelector('h1');
    if (section === CONTENTS && !low.matches) return goToContents(heading);
    if (heading.localName !== 'a') heading.setAttribute('tabindex', '-1'); // for a section to which no page has a link
    const chosen = section === PICTURE && whatIsChosen() ? showChosen() : [];
    if (!chosen.length || !isInSight(content, chosen.at(-1))) heading.scrollIntoView();
    const isBrought = bringInSightOfPicture(content, chosen, true);
    const isOut = isBrought && heading.getBoundingClientRect().top < startOfSight() - MARGIN + RING;
    const there = isOut ? content.querySelector('.picture').querySelector('.wide') : heading;
    if (isOut) there.setAttribute('data-led', '');
    there.focus({ preventScroll: true });
    markSection(content, section);
    last.chosenAt = scrollY;
}

/** An entry of the history that was never shown is a link that was followed; any other is a way back or forward. */
addEventListener('popstate', () => {
    clearTimeout(settled);
    const how = history.state ? 'returned' : 'followed';
    if (how === 'followed') {
        const open = last?.open && stillOpen(last.route, routeOf(location.hash), last.open, narrow.matches);
        keep(open ? { open } : {});
    }
    render(how);
});

// The scroll of a box in the page, as the contents are, does not bubble.
addEventListener('scroll', ({ target }) => {
    clearTimeout(settled);
    settled = setTimeout(keepPlace, 150);
    if (target === document) trimRoom(content);
    if (target !== document) signCuts(content);
    else if (last && scrollY !== last.chosenAt) markSection(content);
}, true);

addEventListener('resize', () => {
    signCuts(content);
    markSection(content);
});

function leaveSearch() {
    query.value = '';
    if (history.state?.fromPage) history.back();
    else {
        history.replaceState({ open: [] }, '', addressOf('overview'));
        render('followed');
    }
}

query.addEventListener('input', () => {
    const isSearching = routeOf(location.hash).view === 'search';
    if (query.value.trim()) {
        if (!isSearching) leave();
        const state = { open: [], fromPage: isSearching ? history.state.fromPage : true };
        history[isSearching ? 'replaceState' : 'pushState'](state, '', addressOf('search', query.value));
        render('followed');
    } else if (isSearching) leaveSearch();
});

document.getElementById('search').addEventListener('submit', event => {
    event.preventDefault();
    const [first] = panel ? search(panel.packages, query.value) : [];
    if (!first) return;
    leave();
    keepFocus(content.querySelector('.page').querySelector('a')); // the first link of the results is the one that Enter opens
    query.blur();
    location.hash = addressOf('package', first.path);
});

const does = {
    clear() {
        query.focus();
        leaveSearch();
    },
    open({ list, first }) {
        const open = [...last.open, list];
        leave();
        keep({ open });
        const { scroll } = history.state;
        draw(open, false);
        scrollTo(0, scroll);
        markSection(content);
        const row = document.getElementById(list).children[first]; // which may have many links
        (row.querySelector('a') ?? row.querySelector('summary') ?? row).focus({ preventScroll: true });
    },
    async read({ evidence: id }) {
        last.none = '';
        const again = () => document.getElementById(`lines-${id}`)?.querySelector('button');
        const reading = read(id);
        again()?.focus();
        await reading;
        (again() ?? document.getElementById(`lines-${id}`)?.querySelector('pre'))?.focus({ preventScroll: true });
    },
    async ask() {
        const { route } = last;
        if (!panel) {
            if (visited) return;
            reached.how = 'tried';
            await visit(route.at);
            return;
        }
        if (answerTo(route).isTrying) return;
        reached.how = 'tried';
        const asking = ask(route);
        draw(last.open);
        content.querySelector('button').focus();
        await asking;
        if (answerTo(route).why && askedBy(last.route) === askedBy(route)) content.querySelector('button')?.focus();
    },
    /** Asks for the rest of the history again. */
    async follow() {
        await goOn();
        content.querySelector('button')?.focus();
    },
    /** Saves the picture as a file, which has the looks that the page gives to it now. */
    save() {
        const { told, places } = answerTo(last.route);
        const drawing = couplings.drawingFor(panel, told, places);
        const box = el('div', { class: 'unseen', 'aria-hidden': 'true' }, drawing);
        content.append(box);
        const text = new XMLSerializer().serializeToString(keepLooks(drawing, getComputedStyle));
        box.remove();
        const name = `${couplings.fileNameOf(panel, told)}.svg`;
        const address = URL.createObjectURL(new Blob([text], { type: 'image/svg+xml' }));
        el('a', { href: address, download: name }).click();
        setTimeout(() => URL.revokeObjectURL(address), 1000);
        said.textContent = `The picture is saved as ${name}.`;
    },
    async try() {
        if (failure.isTrying) return;
        fail({ ...failure, isTrying: true });
        content.querySelector('button').focus();
        await load('tried');
        if (failure) content.querySelector('button').focus();
    },
};

content.addEventListener('click', event => {
    const link = event.target.closest('a');
    if (link) {
        const address = link.getAttribute('href');
        leave();
        if (!link.closest('aside') && routeOf(address).chosen) pressed = { address, link, isIn: (link.closest('svg') && '.picture') || (link.closest('header') && 'header') };
        keepFocus(link); // which not every browser gives to a link that is clicked
        if (address === location.hash) { // the browser would do nothing
            event.preventDefault();
            const { section, chosen } = routeOf(address);
            if (chosen && !section && whatIsChosen()) whatIsChosen().focus({ preventScroll: true });
            else reach(section);
        }
        return;
    }
    const button = event.target.closest('button');
    if (button) does[button.dataset.does](button.dataset);
});

content.addEventListener('focusin', ({ target }) => {
    keepFocus(target);
    if (target.matches(':focus-visible')) showInTable(content, target); // what a pointer is on does not move under it
});

addEventListener('keydown', event => {
    const close = event.key === 'Escape' && document.activeElement !== query && content.querySelector('.close');
    if (close) close.click();
});

// A detail that is opened is kept with the lists. The event does not bubble.
content.addEventListener('toggle', ({ target }) => {
    if (target.open && !last.open.includes(target.id)) last.none = ''; // it was heard; a browser tells also of those that are drawn open
    const others = last.open.filter(id => id !== target.id);
    last.open = target.open ? [...others, target.id] : others;
    keep({ open: last.open });
    if (target.open) read(target.id);
}, true);

// The order of the list and the picture is of the page, and not only of its looks, so that the keyboard goes as the eye does.
for (const [width, views] of ordered) {
    width.addEventListener('change', () => {
        if (!panel || !views.includes(last?.route.view)) return;
        draw(last.open, false);
        signCuts(content);
    });
}

document.getElementById('skip').addEventListener('click', event => {
    event.preventDefault();
    content.focus();
});

function fail(why) {
    failure = why;
    show(failurePage(why));
}

async function load(how) {
    try {
        const answer = await fetch('/api/panel');
        if (!answer.ok) throw new Error(`it answered ${answer.status}`);
        now = await answer.json();
    } catch (error) {
        fail({ why: error.message, isAgain: how === 'tried' });
        return;
    }
    failure = null;
    query.disabled = false;
    render(how);
}

load('opened');
