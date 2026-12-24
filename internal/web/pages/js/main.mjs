import { addressOf, routeOf } from './route.mjs';
import { search } from './search.mjs';
import { failurePage, pageOf } from './views.mjs';

const content = document.getElementById('content');
const query = document.getElementById('query');
const said = document.getElementById('said');
const linksOf = node => [...node.querySelectorAll('a')];
let panel = null;
let failure = null;
let last = null; // the route of the page that is shown, and the lists that are open in it
let settled; // the wait for the end of a scroll

// Each entry of the history keeps how its page was left: the lists that were open, where it was scrolled to and which of its
// links was used. The page is drawn again on a way back, so the panel puts it as it was, and not the browser.
history.scrollRestoration = 'manual';
const keep = more => history.replaceState({ ...history.state, ...more }, '');

function leave(link) {
    clearTimeout(settled);
    keep({ scroll: scrollY, link });
}

function show(page) {
    document.title = page.title;
    content.replaceChildren(page.content);
    said.textContent = page.said;
}

const isSamePage = (a, b) => a.view === b.view && a.value === b.value;

/** Shows the page of the address. It was just opened, a link was followed to it, the person came back to it, or it arrived
 *  after it was tried again. A person who is writing in the search stays there. */
function render(how) {
    if (!panel) return;
    const route = routeOf(location.hash);
    const { open = [], scroll, link } = history.state;
    const isWriting = document.activeElement === query;
    show(pageOf(panel, route, open));
    last = { route, open };
    if (!isWriting || route.view !== 'search') query.value = route.view === 'search' ? route.value : '';
    const isNew = how === 'followed' || how === 'tried' || scroll === undefined;
    if (isNew && route.section && !isWriting) return reach(route.section);
    scrollTo(0, isNew ? 0 : scroll);
    if (isWriting || how === 'opened') return;
    (how === 'back' && linksOf(content)[link] || content.querySelector('h1')).focus({ preventScroll: true });
}

function reach(section) {
    const heading = document.getElementById(section) ?? content.querySelector('h1');
    heading.scrollIntoView();
    heading.focus({ preventScroll: true });
}

/** An entry of the history that was never shown is a link that was followed; any other is a way back. */
addEventListener('popstate', () => {
    clearTimeout(settled);
    const how = history.state ? 'back' : 'followed';
    if (how === 'followed') {
        const isSame = last && isSamePage(last.route, routeOf(location.hash));
        keep({ open: isSame ? last.open : [] });
    }
    render(how);
});

addEventListener('scroll', () => {
    clearTimeout(settled);
    settled = setTimeout(() => keep({ scroll: scrollY }), 150);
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
    leave(0); // the first link of the results is the one that Enter opens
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
        show(pageOf(panel, last.route, open));
        last.open = open;
        scrollTo(0, scroll);
        const whole = document.getElementById(list);
        (linksOf(whole)[first] ?? whole.querySelectorAll('li')[first]).focus({ preventScroll: true });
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
        leave(linksOf(content).indexOf(link));
        if (link.getAttribute('href') === location.hash) { // the browser would do nothing
            event.preventDefault();
            reach(routeOf(location.hash).section);
        }
        return;
    }
    const button = event.target.closest('button');
    if (button) does[button.dataset.does](button.dataset);
});

// A detail that is opened is kept with the lists. The event does not bubble.
content.addEventListener('toggle', ({ target }) => {
    const others = last.open.filter(id => id !== target.id);
    last.open = target.open ? [...others, target.id] : others;
    keep({ open: last.open });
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
    if (!history.state) keep({ open: [] });
    render(how);
}

load('opened');
