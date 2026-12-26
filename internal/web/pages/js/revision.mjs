import { el } from './dom.mjs';
import { ways } from './parts.mjs';
import { addressOf, historyAddress, samePageAt } from './route.mjs';
import { timeLeft } from './history.mjs';
import { waitingPage } from './waiting.mjs';

/** Above every page of the project as it was at a commit: which commit that is and the way to the same page of the project now, in a line
 *  that stays in sight, and the ways to that of the commits of the history on each side of it. */
export function bandOf(commit, hash) {
    const band = el('nav', { class: 'at-commit', 'aria-label': 'Commit' },
        el('p', { class: 'commit-line' },
            el('strong', { class: 'which', title: `At ${commit.short}, ${commit.day}` },
                el('span', { class: 'name' }, el('span', null, 'At '), el('span', { class: 'commit' }, commit.short)),
                el('span', { class: 'end' }, el('span', { class: 'unseen' }, ', '), commit.day)),
            el('a', { 'data-at': '' }, 'Back to now')),
        el('ul', null, beside('Earlier', commit.earlier), beside('Later', commit.later),
            el('li', null, el('a', { href: historyAddress(commit.is_point ? commit.short : '') }, 'History'))));
    leadFrom(band, hash);
    return band;
}

/** The way to the commit on a side, whose name is for who does not see where the link leads. At an end of the history the word keeps its place. */
const beside = (word, at) => el('li', null, at ? el('a', { 'data-at': at }, word, el('span', { class: 'unseen' }, `: ${at}`)) : el('span', null, word));

/** Has the links of a band lead to the same page as this address at another commit, or now, with what is chosen there. */
export function leadFrom(band, hash) {
    for (const link of band.querySelectorAll('a')) {
        const at = link.getAttribute('data-at');
        if (at !== null) link.setAttribute('href', samePageAt(hash, at));
    }
}

/** The page of the project at a commit while it is analyzed, or why it is not there. */
export function revisionPage(panel, at, { commit, isBehind, ...state }) {
    const title = `The project at ${commit?.short ?? at}`;
    return waitingPage(panel, {
        title, waits: waitsFor(commit, isBehind), name: title,
        refused: { at: '', title: 'This commit cannot be shown', next: ways(['See the history', historyAddress()], ['See the project as it is now', addressOf('overview', '', '', '')]) },
    }, state);
}

function waitsFor(commit, isBehind) {
    if (!commit) return 'Loading the commit…';
    if (commit.is_ready) return `Loading the project as it was on ${commit.day}…`;
    if (isBehind) return 'Two other commits are analyzed first, one at a time. This one comes after them…';
    return `Analyzing the project as it was on ${commit.day}${commit.seconds ? `. It takes ${timeLeft(commit.seconds)}` : ''}…`;
}
