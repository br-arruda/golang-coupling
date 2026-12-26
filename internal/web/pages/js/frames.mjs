import { drawn, el, withPaths } from './dom.mjs';
import { ways } from './parts.mjs';

// What the pages that have a picture, a list, and what is chosen in one of them have alike: that of the couplings, and that of what
// a change may reach.
export const PICTURE = 'picture';
const CHOSEN = 'chosen';

export const isDrawn = places => Boolean(places) && !places.why;

// With a picture of this height a list below it starts out of the first screen.
const HIGH = 400;
export const isHigh = ({ height }) => height > HIGH;

const IS_CHOSEN = ' is-chosen';
const looksWhen = (isChosen, looks) => `${looks}${isChosen ? IS_CHOSEN : ''}`;

/** The looks of a box when the page is about its package: the picture opens on it. */
export const looksOfSubject = (looks, isSubject) => `${looks}${isSubject ? ' is-subject' : ''}`;

/** What marks the link of a list that is chosen. */
export const current = isChosen => isChosen && { 'aria-current': 'true' };

/** What answers to a press in a picture, named by these words. The keyboard goes by the list. */
export const linkInPicture = (looks, isChosen, address, words, parts) => drawn('a', { class: looksWhen(isChosen, looks), href: address, tabindex: '-1' }, drawn('title', null, words), parts);

/** The section of a picture: what it is, the drawing, which moves in its box, and each kind of line and of box in it, in words. */
export const pictureFrame = (text, drawing, key) => el('section', { class: 'picture', 'aria-labelledby': PICTURE },
    el('h2', { id: PICTURE, tabindex: '-1' }, 'Picture'),
    el('p', { class: 'quiet', id: 'in-the-picture' }, text),
    el('div', { class: 'cut', 'data-what': 'picture' }, el('p', { class: 'unseen', id: 'picture-cut' }),
        el('div', { class: 'wide', role: 'group', tabindex: '0', 'aria-labelledby': PICTURE, 'aria-describedby': 'in-the-picture picture-cut' }, drawing)),
    el('ul', { class: 'key', 'aria-label': 'Key of the picture' }, key.map(({ sample, text: told }) => el('li', null, sample(), el('span', null, told)))));

/** In the place of a picture: why there is none. */
export const noPictureFrame = (told, looks) => el('section', { class: 'picture', 'aria-labelledby': PICTURE }, el('h2', { id: PICTURE, tabindex: '-1' }, 'Picture'), el('p', { class: looks }, told));

export const notLoaded = (why, inTheList) => noPictureFrame(`The picture could not be drawn, as the file that places its boxes did not load (${why}). ${inTheList} If the command that serves this panel ended, start it again; then load this page again.`, 'notice');

/** What is there before a choice: how to make one. */
export const nothingChosen = words => el('aside', { class: 'chosen is-empty', 'aria-label': 'What is chosen' }, el('p', { class: 'quiet' }, words));

const NOT_THERE = 'not-in-the-picture';

/** The way to what is chosen in the picture, from any row and at every width, or why the picture does not have it. */
export const wayInPicture = (why, address) => (why ? el('p', { class: 'quiet', id: NOT_THERE }, withPaths(why)) : ways(['See it in the picture', address]));

/** Whether what is chosen, if anything is, is marked in a picture. */
export const isInPicture = content => Boolean(content.querySelector('.picture')?.querySelector('.wide') && content.querySelector('.topic') && !isAbsent(content));
const isAbsent = content => content.querySelector('.topic').querySelector('h2').getAttribute('aria-describedby') === NOT_THERE;

/** What is known of what is chosen, after the way to it in the picture, when there is one. Its title has the focus when it is chosen, and
 *  says to who hears it that the picture does not have it. Its name and the way to close it stay in sight, and the rest moves below them when it has no room. */
export const chosenFrame = (title, closed, inPicture, about) => el('aside', { class: 'chosen', 'aria-labelledby': CHOSEN },
    el('div', { class: 'topic' }, el('h2', { id: CHOSEN, tabindex: '-1', ...(inPicture?.getAttribute('id') === NOT_THERE && { 'aria-describedby': NOT_THERE }) }, title), el('a', { class: 'close', href: closed }, 'Close')),
    el('div', { class: 'cut', 'data-what': 'text' }, el('p', { class: 'unseen', id: 'chosen-cut' }),
        el('div', { class: 'deep', role: 'group', 'aria-labelledby': CHOSEN, 'aria-describedby': 'chosen-cut' }, inPicture, about)));

/** What is chosen is beside the rest, or over the end of the screen, for which the page then keeps room. */
export const besideTheRest = (isChosen, parts, aside) => el('div', { class: 'couplings', ...roomFor(isChosen) }, el('div', { class: 'parts' }, parts), aside);

/** The same with what is above the parts beside what is chosen too, which then starts where the page does. */
export const besideThePage = (isChosen, above, parts, aside) => el('div', { class: 'couplings from-the-top', ...roomFor(isChosen) },
    el('div', { class: 'above-parts' }, above, el('div', { class: 'parts' }, parts)), aside);

const roomFor = isChosen => isChosen && { 'data-room': 'kept' };

/** Puts a choice in a page that is drawn already, which is then as if it was drawn again: that takes seconds with thousands of rows. The
 *  row has this address, and what is marked in the picture these. */
export function markChosen(content, { header, aside, row, inPicture }) {
    content.querySelector('header').replaceWith(header);
    content.querySelector('.chosen')?.replaceWith(aside);
    if (row) content.querySelector('.couplings').setAttribute('data-room', 'kept'); // it is taken away where the page is known to stay
    for (const link of content.querySelector('.parts').querySelectorAll('a')) {
        const address = link.getAttribute('href');
        if (!link.closest('svg')) {
            if (address === row) link.setAttribute('aria-current', 'true');
            else link.removeAttribute('aria-current');
        } else link.setAttribute('class', looksWhen(inPicture.has(address), link.getAttribute('class').replace(IS_CHOSEN, '')));
    }
}
