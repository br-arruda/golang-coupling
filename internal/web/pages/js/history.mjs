import { el, withPaths } from './dom.mjs';
import { issuesAt, prose } from './issues.mjs';
import { count, heading, page, project, ways, withoutParts } from './parts.mjs';
import { addressOf, historyAddress } from './route.mjs';
import { waitingPage } from './waiting.mjs';

// The history of the project: when its grade changed, and what changed with it. Its numbers and its sentences are what the server gave;
// what is told here is how far the analyses are, which goes on while the page is on the screen.
export const HISTORY = '/api/history';
const TITLE = 'History';

/** Whether there is more to come than what was given. */
export const isGoingOn = ({ left }) => left > 0;

/** The page of the history as far as it is analyzed, why there is none, or that it is awaited. The first thing to read there is when the
 *  grade changed, and the first to do, to go to what changed with it. */
export function historyPage(panel, { told, ...answer }, open) {
    if (!told) return waitingPage(panel, { title: TITLE, waits: 'Reading which commits there are…', name: 'The history' }, { ...answer, isRefused: false });
    if (told.why) {
        return withoutParts(page(panel, TITLE, el('div', { class: 'page' }, el('header', { class: 'title' }, project(panel), heading(TITLE)),
            el('div', { class: 'narrow failure' }, el('p', null, withPaths(told.why)), ways(['See the project as it is now', addressOf('overview')]))), told.why));
    }
    const { answer: first, remedy, about: [which, ...more], legend, commits, notes } = told.history;
    const drawn = page(panel, TITLE, el('div', { class: 'page history' },
        el('header', { class: 'title' }, project(panel), heading(TITLE),
            el('div', { class: 'live', id: 'answer' }, el('p', { class: 'answer' }, prose(first)), remedy ? el('p', { class: 'remedy' }, prose(remedy)) : null),
            changesOf(told.history),
            progressOf(told, answer)),
        el('section', { 'aria-labelledby': 'commits' }, el('h2', { id: 'commits', tabindex: '-1' }, 'Commits'),
            el('p', { class: 'quiet' }, `${which} The newest is the first here. Open one to see the project as it was then.`),
            el('ol', { class: 'moments' }, commits.map(each => momentOf(each, told, open)))),
        el('section', { class: 'about-history', 'aria-labelledby': 'about' }, el('h2', { id: 'about', tabindex: '-1' }, 'About this history'),
            [...more, ...legend].map(each => el('p', null, each)), notes.filter(({ description }) => description !== remedy).map(({ description }) => el('p', null, prose(description))))), [first, remedy].filter(Boolean).join(' '));
    return { ...drawn, whyNot: section => (/^[0-9a-f]{12,}$/.test(section) ? `${section} is not among the commits of this history.` : undefined) };
}

/** The way to each change of the grade, and what differs from the one end of the history to the other. */
function changesOf({ changes, whole }) {
    const words = changes.length === 1 ? () => 'See what changed with it' : ({ text }) => text;
    return el('div', { class: 'live', id: 'changes' },
        changes.length ? ways(...changes.map(each => [words(each), historyAddress(each.short)])) : null,
        whole ? el('p', { class: 'quiet' }, `From the oldest commit to the newest: ${whole.join(' · ') || 'no number differs'}.`) : null);
}

/** How far the analyses are. What is left is about, and may grow, as the time of each is that of the machine now. */
function progressOf({ seconds, is_late: isLate, history: { commits } }, { why }) {
    const [lost, analyzed] = [commits.filter(each => each.why).length, commits.filter(each => each.grade).length];
    const waiting = commits.length - lost - analyzed; // by the commits that are shown, so that no two numbers of the page disagree
    const done = `${analyzed} of ${count(commits.length, 'commit')} analyzed${lost ? `, and ${lost} could not be` : ''}`;
    if (why) {
        return el('div', { class: 'live failure', id: 'progress' }, el('p', null, `${done}. The rest does not arrive: the command that serves this panel may have ended (${why}).`),
            el('button', { type: 'button', 'data-does': 'follow' }, 'Try again'));
    }
    return el('p', { class: 'live quiet', id: 'progress' }, waiting ? `${done}${restIn(seconds, isLate)}. The analyses go on when you leave this page.` : `${done}.`);
}

const A_FEW = 10;

/** What is left, by the time that the commits before took, which is of the machine then: a first one has none to go by. */
function restIn(seconds, isLate) {
    if (!seconds) return '. How long the rest takes is not known yet';
    if (seconds >= A_FEW) return `, ${timeLeft(seconds)} left at the pace so far`;
    return isLate ? '. What is left takes longer than it seemed' : ', a few seconds left';
}

/** A time as a person says it, and no more exact than it is known. */
export function timeLeft(seconds) {
    if (seconds < A_FEW) return 'a few seconds';
    if (seconds < 90) return `about ${Math.round(seconds / 10) * 10} seconds`;
    const minutes = Math.round(seconds / 60);
    return minutes < 90 ? `about ${minutes} minutes` : `about ${count(Math.round(minutes / 30) / 2, 'hour')}`;
}

/** A commit: its numbers with what differs from the one before, or why it has none. */
function momentOf(commit, { running }, open) {
    const { short, day, grade } = commit;
    return el('li', { class: 'moment live', id: `row-${short}` },
        el('h3', { id: short, tabindex: '-1' }, commit.why ? withPaths(`${short} of ${day}`) : el('a', { href: addressOf('overview', '', '', short) }, el('span', null, withPaths(`${short} of ${day}`)))),
        grade ? [
            el('p', { class: 'standing' }, el('span', { class: 'unseen' }, 'Grade '), el('span', { class: `letter small letter-${grade[0].toLowerCase()}` }, grade), el('span', null, commit.numbers)),
            commit.mark ? el('p', { class: 'quiet' }, commit.mark) : null,
            commit.no_step ? el('p', { class: 'quiet' }, commit.no_step) : differencesOf(commit, open),
        ] : el('p', { class: 'quiet' }, whyNoNumbers(commit, running)));
}

function whyNoNumbers({ commit, why }, running) {
    if (why) return withPaths(`It could not be analyzed: ${why}. Start the panel again to have it tried again.`);
    return commit === running ? 'Being analyzed now…' : 'Waiting to be analyzed.';
}

/** What differs from the point before. Its issues are folded, unless the grade changed with them. */
function differencesOf({ short, step: { from, numbers, note, grade, issues, lists } }, open) {
    const id = `differs-${short}`;
    const named = () => lists.map((list, i) => el('div', { class: 'differ' }, el('h4', null, list.title), issuesAt(list.issues, list.short, `list-${short}-${i}`, open)));
    return [
        el('p', { class: 'quiet' }, `${from}: ${numbers.join(' · ') || (issues ? 'no number, and the issues below' : 'no number and no issue')}.`, note ? ` ${note}` : null),
        grade ? el('div', { class: 'moved' }, el('p', null, el('strong', null, grade.text)), el('dl', null,
            el('div', null, el('dt', null, 'Before'), el('dd', null, prose(grade.was))), el('div', null, el('dt', null, 'Here'), el('dd', null, prose(grade.is))))) : null,
        issues && grade ? el('div', { class: 'grouped' }, el('p', { class: 'total' }, issues), named()) : null,
        issues && !grade ? el('details', { class: 'grouped', id, ...(open.includes(id) && { open: '' }) }, el('summary', null, issues), named()) : null,
    ];
}
