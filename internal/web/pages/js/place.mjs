import { routeOf } from './route.mjs';

// Where a person is in a page. An element that has the focus is told by its place among those of its tag, as the page is drawn again.
export const placeOf = (page, element) => ({ tag: element.localName, at: [...page.querySelectorAll(element.localName)].indexOf(element) });
export const elementAt = (page, place) => place && page.querySelectorAll(place.tag)[place.at];

// The contents of the report have a scroll of their own when they are longer than the screen.
const contentsIn = page => page.querySelector('.contents');

export const contentsAt = page => contentsIn(page)?.scrollTop ?? 0;

export function putContents(page, scroll) {
    const contents = contentsIn(page);
    if (contents) contents.scrollTop = scroll;
}

// So has a picture that is wider than its place.
const pictureIn = page => page.querySelector('.picture')?.querySelector('.wide');

export const pictureAt = page => pictureIn(page)?.scrollLeft ?? 0;

export function putPicture(page, scroll) {
    const box = pictureIn(page);
    if (box) box.scrollLeft = scroll;
}

/** Moves the picture, and not the page, as little as it takes to have in sight what is chosen in it. */
export function showInPicture(page) {
    const box = pictureIn(page);
    const chosen = box?.querySelector('.is-chosen');
    if (!chosen) return;
    const { left, right } = box.getBoundingClientRect();
    const at = chosen.getBoundingClientRect();
    if (at.left < left || at.right - at.left > right - left) box.scrollLeft -= left - at.left;
    else if (at.right > right) box.scrollLeft += at.right - right;
}

// What is chosen is over the end of a screen that has no room for it beside the list.
const hasSheet = () => matchMedia('(max-width: 1023px)').matches;
const MARGIN = 16;

/** Moves the page as little as it takes to have an element of it in sight, above what is over the end of the screen: or, for one that a
 *  person was led to, to have it at the top. */
export function bringInSight(page, element, isLedTo) {
    const sheet = page.querySelector('.topic')?.closest('aside');
    if (!element || sheet?.contains(element)) return;
    const end = (sheet && hasSheet() ? sheet.getBoundingClientRect().top : innerHeight) - MARGIN;
    const { top, bottom } = element.getBoundingClientRect();
    if (top >= MARGIN && bottom <= end) return;
    if (bottom - top > end - MARGIN && top < end && bottom > MARGIN) return; // a line of the picture may be higher than the screen
    scrollTo(0, scrollY + (top < MARGIN || isLedTo ? top - MARGIN : bottom - end));
}

// The least space that the stylesheet has at the end of a page.
const LAST = 32;

/** Takes away the room at the end of the page that was for what is not chosen any more, once none of it is in sight: before, the page
 *  would move. */
export function trimRoom(page) {
    const couplings = page.querySelector('.couplings');
    if (!couplings?.getAttribute('data-room') || page.querySelector('.topic')) return;
    const inSight = innerHeight - page.querySelector('.page').getBoundingClientRect().bottom;
    if (!hasSheet() || scrollY === 0 || inSight <= LAST) couplings.removeAttribute('data-room');
}

/** Moves the contents, and not the page, as little as it takes to have this link of theirs in sight. */
export function showInContents(page, link) {
    const contents = contentsIn(page);
    if (!link || !contents?.contains(link)) return;
    const box = contents.getBoundingClientRect();
    const { top, bottom } = link.getBoundingClientRect();
    if (top < box.top) contents.scrollTop -= box.top - top;
    else if (bottom > box.bottom) contents.scrollTop += bottom - box.bottom;
}

/** Marks in the contents the entry of the section that was chosen, or else of the one that is read where the page is. */
export function markSection(page, chosen) {
    const links = [...contentsIn(page)?.querySelectorAll('a') ?? []];
    const sections = links.map(link => routeOf(link.getAttribute('href')).section);
    const at = sections.includes(chosen) ? sections.indexOf(chosen) : placeIn(sections);
    if (links[at]?.getAttribute('aria-current')) return;
    links.forEach((link, i) => (i === at ? link.setAttribute('aria-current', 'location') : link.removeAttribute('aria-current')));
    showInContents(page, links[at]);
}

// A title that was chosen stops 16 px below the top of the window.
const TOP = 32;

/** The last section that began at the top of the window or above it. Before all of them it is the first, once it is in sight, and
 *  at the end of the page the last, whose title may never reach the top. */
function placeIn(sections) {
    if (scrollY > 0 && scrollY + innerHeight >= document.documentElement.scrollHeight - 1) return sections.length - 1;
    const tops = sections.map(section => document.getElementById(section).getBoundingClientRect().top);
    const last = tops.findLastIndex(top => top <= TOP);
    return last < 0 && tops[0] < innerHeight ? 0 : last;
}

/** The space that the stylesheet has on each side of the text of a cell, which hides nothing when it is out of sight. */
export const BESIDE_A_CELL = 8;

// How each side is told after "out of sight".
const SIDES = { left: 'on the left', right: 'on the right', top: 'above', bottom: 'below' };

/** A name with more lines than there is room for on a low screen moves with all that is below it, and only the way to close it stays. */
function giveRoomToName(page) {
    const topic = page.querySelector('.topic');
    const name = topic?.querySelector('h2');
    const deep = page.querySelector('.deep');
    if (!name || deep.contains(topic) || name.scrollHeight - name.clientHeight <= 1) return;
    const hadFocus = document.activeElement === name;
    deep.prepend(topic);
    if (hadFocus) name.focus({ preventScroll: true });
}

/** Says of each table or picture that is wider than its box, and of what is chosen when it is higher than its own, on which sides more of
 *  what it has is out of sight. The stylesheet puts the sign there. */
export function signCuts(page) {
    giveRoomToName(page);
    for (const cut of page.querySelectorAll('.cut')) {
        const deep = cut.querySelector('.deep');
        const [first, last] = deep ? ['top', 'bottom'] : ['left', 'right'];
        const { scrollLeft, scrollWidth, clientWidth, scrollTop, scrollHeight, clientHeight } = deep ?? cut.querySelector('.wide');
        const [before, all, inSight] = deep ? [scrollTop, scrollHeight, clientHeight] : [scrollLeft, scrollWidth, clientWidth];
        const sides = [before > BESIDE_A_CELL && first, all - inSight - before > BESIDE_A_CELL && last].filter(Boolean);
        // What moves is a stop of the keyboard, for it to be moved with; a wide one is always one.
        if (sides.length) deep?.setAttribute('tabindex', '0');
        else deep?.removeAttribute('tabindex');
        if (sides.join(' ') === (cut.getAttribute('data-more') ?? '')) continue;
        if (sides.length) cut.setAttribute('data-more', sides.join(' '));
        else cut.removeAttribute('data-more');
        cut.querySelector('.unseen').textContent = sides.length ? `More of this ${cut.getAttribute('data-what') ?? 'table'} is out of sight ${sides.map(side => SIDES[side]).join(' and ')}.` : '';
    }
}
