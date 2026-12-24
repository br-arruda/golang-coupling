import { evidenceAt, keyOf, linesOf, openFirst, saidOf } from './issues.mjs';
import { sectionIn } from './parts.mjs';
import { contentsAt, elementAt, markSection, placeOf, putContents, showInContents, signCuts } from './place.mjs';
import { addressOf, routeOf } from './route.mjs';
import { search } from './search.mjs';
import { openFor } from './start.mjs';
import { failurePage, pageOf } from './views.mjs';

const content = document.getElementById('content');
const query = document.getElementById('query');
const said = document.getElementById('said');
let panel = null;
let failure = null;
let last = null; // the route of the page that is shown, the lists that are open in it, where the page was put for a section, and
// what is said of one that it does not have, until the person does more there
let settled; // the wait for the end of a scroll
const code = new Map(); // the lines around each place that was asked for, or why there are none
let report = {}; // the report, once its view was opened, or why there is none
let reached; // how the page of the report was reached while the report is awaited, and where it was left

// Each entry of the history keeps how its page was left: the lists that were open, where it was scrolled to, with the contents of
// the report, and what had the focus last. The page is drawn again on a way back or forward, so the panel puts it as it was, and
// not the browser. The focus is kept when it moves: once the browser went to another entry, that of the page is out of reach.
history.scrollRestoration = 'manual';
const keep = more => history.replaceState({ ...history.state, ...more }, '');
const keepPlace = more => keep({ scroll: scrollY, contents: contentsAt(content), ...more });

const keepFocus = element => keep({ focus: placeOf(content, element) });

function leave() {
    clearTimeout(settled);
    keepPlace();
}

function show(page, isSaid = true) {
    const contents = contentsAt(content);
    document.title = page.title;
    content.replaceChildren(page.content);
    putContents(content, contents);
    signCuts(content);
    if (isSaid) said.textContent = page.said;
}

/** Draws the page that was reached, with these lists open, and says what it is unless it was said already. */
function draw(open, isSaid = true) {
    const page = pageOf(panel, last.route, open, code, report);
    show(page, isSaid);
    if (isSaid) last.none = page.none;
    last.open = open;
    open.forEach(read);
}

/** Asks for the lines of an evidence of the page, once, or again when they did not arrive. */
async function read(id) {
    const evidence = evidenceAt(panel, last.route, id);
    const key = evidence && keyOf(evidence);
    const known = code.get(key);
    if (!evidence || known && (known.around || known.isTrying)) return;
    const put = state => {
        code.set(key, state);
        const now = evidenceAt(panel, last.route, id);
        if (!now || keyOf(now) !== key) return;
        const box = document.getElementById(`lines-${id}`);
        const hadFocus = box?.contains(document.activeElement);
        box?.replaceChildren(...[linesOf(evidence, id, state)].flat().filter(Boolean));
        if (hadFocus) (box.querySelector('button') ?? box.querySelector('pre'))?.focus({ preventScroll: true });
        said.textContent = [last.none, saidOf(evidence, state)].filter(Boolean).join(' ');
    };
    const tries = (known?.tries ?? 0) + 1;
    put({ ...known, isTrying: true });
    put({ ...await given(`/api/lines?file=${encodeURIComponent(evidence.file)}&line=${evidence.line}`, 'around'), tries });
}

/** What the server gives at an address, under this name, or why it gives nothing. */
async function given(address, name) {
    try {
        const answer = await fetch(address);
        return answer.ok ? { [name]: await answer.json() } : { isRefused: true, why: (await answer.text()).trim() || `it answered ${answer.status}` };
    } catch (error) {
        return { why: error.message };
    }
}

/** Asks for the report, which stays as it was when the command started: once, or again when it did not arrive. */
async function readReport() {
    const tries = (report.tries ?? 0) + 1;
    report = { ...report, isTrying: true };
    report = { ...await given('/api/report', 'told'), tries };
    if (last.route.view !== 'report') return;
    if (report.told) {
        const { how, ...left } = reached;
        keep(left); // the page that waited was short, and may have been scrolled since
        render(how);
    } else draw(last.open);
}

const isSamePage = (a, b) => a.view === b.view && a.value === b.value;

/** Shows the page of the address. It was just opened, a link was followed to it, the person went back or forward to it, or it arrived
 *  after it was tried again. A person who is writing in the search stays there. */
function render(how) {
    if (!panel) return;
    const route = routeOf(location.hash);
    const open = history.state?.open ?? openFirst(panel, route);
    keep({ open: [...open, ...openFor(panel, route).filter(id => !open.includes(id))] });
    const { scroll, focus, contents } = history.state;
    const isWriting = document.activeElement === query;
    last = { route };
    if (route.view === 'report' && !report.told) {
        reached = { how, scroll, focus, contents };
        if (!report.isTrying) readReport();
    }
    draw(history.state.open);
    if (!isWriting || route.view !== 'search') query.value = route.view === 'search' ? route.value : '';
    const isNew = how === 'followed' || how === 'tried' || scroll === undefined;
    if (isNew && route.section && !isWriting) {
        reach(route.section);
        return keepPlace();
    }
    scrollTo(0, isNew ? 0 : scroll);
    markSection(content);
    if (!isNew) putContents(content, contents ?? 0);
    if (isWriting) return;
    keepPlace();
    if (how === 'opened') return;
    const focused = !isNew && elementAt(content, focus);
    (focused || content.querySelector('h1')).focus({ preventScroll: true });
    showInContents(content, focused);
}

function reach(section) {
    const heading = sectionIn(content, section) ?? content.querySelector('h1');
    if (heading.localName !== 'a') heading.setAttribute('tabindex', '-1'); // for a section to which no page has a link
    heading.scrollIntoView();
    heading.focus({ preventScroll: true });
    markSection(content, section);
    last.chosenAt = scrollY;
}

/** An entry of the history that was never shown is a link that was followed; any other is a way back or forward. */
addEventListener('popstate', () => {
    clearTimeout(settled);
    const how = history.state ? 'returned' : 'followed';
    if (how === 'followed') {
        const isSame = last && isSamePage(last.route, routeOf(location.hash));
        keep(isSame ? { open: last.open } : {});
    }
    render(how);
});

// The scroll of a box in the page, as the contents are, does not bubble.
addEventListener('scroll', ({ target }) => {
    clearTimeout(settled);
    settled = setTimeout(keepPlace, 150);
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
    const text = query.value.trim();
    if (text) {
        if (!isSearching) leave();
        const state = { open: [], fromPage: isSearching ? history.state.fromPage : true };
        history[isSearching ? 'replaceState' : 'pushState'](state, '', addressOf('search', text));
        render('followed');
    } else if (isSearching) leaveSearch();
});

document.getElementById('search').addEventListener('submit', event => {
    event.preventDefault();
    const [first] = panel ? search(panel.packages, query.value) : [];
    if (!first) return;
    leave();
    keepFocus(content.querySelector('a')); // the first link of the results is the one that Enter opens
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
    async report() {
        if (report.isTrying) return;
        reached.how = 'tried';
        const reading = readReport();
        draw(last.open);
        content.querySelector('button').focus();
        await reading;
        if (!report.told && last.route.view === 'report') content.querySelector('button').focus();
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
        leave();
        keepFocus(link); // which not every browser gives the focus to when it is clicked
        if (link.getAttribute('href') === location.hash) { // the browser would do nothing
            event.preventDefault();
            reach(routeOf(location.hash).section);
        }
        return;
    }
    const button = event.target.closest('button');
    if (button) does[button.dataset.does](button.dataset);
});

content.addEventListener('focusin', ({ target }) => keepFocus(target));

// A detail that is opened is kept with the lists. The event does not bubble.
content.addEventListener('toggle', ({ target }) => {
    if (target.open && !last.open.includes(target.id)) last.none = ''; // it was heard; a browser tells also of those that are drawn open
    const others = last.open.filter(id => id !== target.id);
    last.open = target.open ? [...others, target.id] : others;
    keep({ open: last.open });
    if (target.open) read(target.id);
}, true);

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
        panel = await answer.json();
    } catch (error) {
        fail({ why: error.message, isAgain: how === 'tried' });
        return;
    }
    failure = null;
    query.disabled = false;
    render(how);
}

load('opened');
