import { addressOf, routeOf } from './route.mjs';
import { search } from './search.mjs';
import { failurePage, pageOf } from './views.mjs';

const content = document.getElementById('content');
const query = document.getElementById('query');
const said = document.getElementById('said');
let panel = null;

function show(page) {
    document.title = page.title;
    content.replaceChildren(page.content);
    said.textContent = page.said;
}

/** Shows the page of the address. It was just opened, a link was followed to it, or the person came back to it, when the
 *  browser puts it where it was. A person who is writing in the search stays there. */
function render(how) {
    if (!panel) return;
    const route = routeOf(location.hash);
    const isWriting = document.activeElement === query;
    show(pageOf(panel, route));
    if (!isWriting || route.view !== 'search') query.value = route.view === 'search' ? route.value : '';
    if (isWriting && route.view === 'search') {
        scrollTo(0, 0);
        return;
    }
    if (route.view === 'unseen') document.getElementById('not-analyzed').focus();
    else if (!isWriting && how !== 'opened') content.querySelector('h1').focus({ preventScroll: true });
    if (how === 'followed' && route.view !== 'unseen') scrollTo(0, 0);
}

// An entry of the history that was never shown is a link that was followed; any other is a way back.
addEventListener('popstate', () => {
    const how = history.state ? 'back' : 'followed';
    if (how === 'followed') history.replaceState({ seen: true }, '');
    render(how);
});

function leaveSearch() {
    query.value = '';
    if (history.state?.fromPage) history.back();
    else {
        history.replaceState({ seen: true }, '', addressOf('overview'));
        render('followed');
    }
}

query.addEventListener('input', () => {
    const isSearching = routeOf(location.hash).view === 'search';
    const text = query.value.trim();
    if (text) {
        const state = isSearching ? history.state : { seen: true, fromPage: true };
        history[isSearching ? 'replaceState' : 'pushState'](state, '', addressOf('search', text));
        render('followed');
    } else if (isSearching) leaveSearch();
});

document.getElementById('search').addEventListener('submit', event => {
    event.preventDefault();
    const [first] = panel ? search(panel.packages, query.value) : [];
    if (!first) return;
    query.blur();
    location.hash = addressOf('package', first.path);
});

content.addEventListener('click', event => {
    if (event.target.dataset.clears !== 'search') return;
    query.focus();
    leaveSearch();
});

document.getElementById('skip').addEventListener('click', event => {
    event.preventDefault();
    content.focus();
});

async function load() {
    try {
        const answer = await fetch('/api/panel');
        if (!answer.ok) throw new Error(`it answered ${answer.status}`);
        panel = await answer.json();
    } catch (error) {
        show(failurePage(error.message, load));
        return;
    }
    if (!history.state) history.replaceState({ seen: true }, '');
    render('opened');
}

load();
