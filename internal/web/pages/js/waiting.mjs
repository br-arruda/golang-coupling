import { el } from './dom.mjs';
import { prose } from './issues.mjs';
import { command, heading, page, project, withoutParts } from './parts.mjs';

/** The page of an answer that did not arrive: it is awaited, it was refused, or nobody answered. The words are of what is awaited: its
 *  title, what is said while it is, how it is called where it fails, and for a refusal its title and what follows its reason. */
export function waitingPage(panel, { title, waits, name, refused }, { why, isRefused, isTrying, tries }) {
    const failed = `${name} ${tries > 1 ? `still could not be loaded, after ${tries} tries.` : 'could not be loaded.'}`;
    const shown = isRefused ? refused.title : title;
    return withoutParts(page(panel, shown, el('div', { class: 'page' },
        el('header', { class: 'title' }, project(panel), heading(shown)),
        reasonOf({ why, isRefused, isTrying }, failed, refused) ?? el('p', { class: 'quiet' }, waits)), isRefused ? why : (why && !isTrying ? failed : waits)));
}

/** A reason of many lines has each on its own, as the names to choose from are. */
function reasonOf({ why, isRefused, isTrying }, failed, refused) {
    if (!why) return null;
    if (isRefused) return el('div', { class: 'narrow failure' }, why.split('\n').filter(Boolean).map(line => el('p', null, prose(line.trim()))), refused.next);
    return el('div', { class: 'failure' },
        el('p', null, `${failed} The command that serves this panel may have ended (${why}).`),
        el('p', null, 'Start it again, then try again: ', command('golang-coupling --web')),
        el('button', { type: 'button', 'data-does': 'ask', 'aria-disabled': Boolean(isTrying) }, isTrying ? 'Trying…' : 'Try again'));
}
