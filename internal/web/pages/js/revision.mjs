import { el } from './dom.mjs';
import { revisionInWords, ways } from './parts.mjs';
import { addressOf, historyAddress, samePageAt } from './route.mjs';
import { timeLeft } from './history.mjs';
import { waitingPage } from './waiting.mjs';

/** Above every page of the project as it was at a commit: which commit that is, the way to the same page of the project now, and of the
 *  commits of the history on each side of it. */
export const bandOf = (commit, hash) => el('nav', { class: 'at-commit', 'aria-label': 'Commit' },
    el('p', null, el('strong', null, revisionInWords(commit))),
    el('ul', null,
        el('li', null, el('a', { href: samePageAt(hash) }, 'Back to now')), beside('Earlier', commit.earlier, hash), beside('Later', commit.later, hash),
        el('li', null, el('a', { href: historyAddress(commit.is_point ? commit.short : '') }, 'The history'))));

/** The way to the commit on a side, whose name is for who does not see where the link leads. At an end of the history the word keeps its place. */
const beside = (word, at, hash) => el('li', null, at ? el('a', { href: samePageAt(hash, at) }, word, el('span', { class: 'unseen' }, `: ${at}`)) : el('span', null, word));

/** The page of the project at a commit while it is analyzed, or why it is not there. */
export function revisionPage(panel, at, { commit, isBehind, ...state }) {
    const title = `The project at ${commit?.short ?? at}`;
    return waitingPage(panel, {
        title, waits: waitsFor(commit, isBehind), name: title,
        refused: { title: 'This commit cannot be shown', next: ways(['See the history', historyAddress()], ['See the project as it is now', addressOf('overview', '', '', '')]) },
    }, state);
}

function waitsFor(commit, isBehind) {
    if (!commit) return 'Loading the commit…';
    if (!commit.seconds) return `Loading the project as it was on ${commit.day}…`;
    if (isBehind) return 'Two other commits are analyzed first, one at a time. This one comes after them…';
    return `Analyzing the project as it was on ${commit.day}. It takes ${timeLeft(commit.seconds)}…`;
}
