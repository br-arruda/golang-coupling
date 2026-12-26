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

/** Where the picture was moved to, when there is one. */
export const pictureAt = page => pictureIn(page)?.scrollLeft;

export function putPicture(page, scroll) {
    const box = pictureIn(page);
    if (box) box.scrollLeft = scroll;
}

// So has each table that is wider than its box, which the rows of it name.
const tablesIn = page => [...page.querySelectorAll('.wide')].map(box => [box.querySelector('tbody')?.getAttribute('id'), box]).filter(([id]) => id);

/** Where each table was moved to, by its name. */
export const tablesAt = page => Object.fromEntries(tablesIn(page).map(([id, box]) => [id, box.scrollLeft]).filter(([, scroll]) => scroll));

export function putTables(page, scrolls = {}) {
    for (const [id, box] of tablesIn(page)) box.scrollLeft = scrolls[id] ?? 0;
}

/** Moves a table, and not the page, as little as it takes to have a link of it whole in sight and clear of the shade at its edges, or the
 *  start of one that has no room. */
export function showInTable(page, link) {
    const [, box] = (link.localName === 'a' && tablesIn(page).find(([, each]) => each.contains(link))) || [];
    if (!box) return;
    const from = box.getBoundingClientRect().left + box.clientLeft;
    const [left, right] = [link.getBoundingClientRect().left - from, link.getBoundingClientRect().right - from];
    const end = box.clientWidth - SHADE;
    if (left < SHADE || right - left > end - SHADE) box.scrollLeft += left - SHADE;
    else if (right > end) box.scrollLeft += Math.ceil(right - end);
}

// So has what is chosen, below its name.
const deepIn = page => page.querySelector('.deep');

export const sheetAt = page => deepIn(page)?.scrollTop;

export function putSheet(page, scroll) {
    const box = deepIn(page);
    if (box) box.scrollTop = scroll;
}

// The shade that says that the picture goes on is over this much of its box.
const SHADE = 24;

/** Puts in the middle of its box what the picture is about, with what is on each side of it, or its beginning at the start, when it has
 *  no room for all of it. A picture that is about nothing is put at its own start. */
export function openPicture(page) {
    putPicture(page, 0);
    const box = pictureIn(page);
    const subject = box?.querySelector('.is-subject');
    if (!subject) return;
    const { left, right } = subject.getBoundingClientRect();
    const hasRoom = right - left <= box.clientWidth;
    box.scrollLeft = left - box.getBoundingClientRect().left - box.clientLeft - (hasRoom ? (box.clientWidth - (right - left)) / 2 : SHADE);
}

/** The space to have before and after what is shown of a picture, so that it is clear of the shade. Where there is not enough for both
 *  ends, the end at which what comes first is has it first. */
function besideShown(free, shown, first) {
    const [before, after] = [first.left - shown.left, shown.right - first.right];
    if (before === after) return [Math.min(SHADE, free / 2), Math.min(SHADE, free / 2)];
    const most = Math.min(SHADE, free);
    const other = Math.min(SHADE, free - most);
    return before < after ? [most, other] : [other, most];
}

// Half of the widest border of a box, which a browser does not count in the place of the box.
const BORDER = 1.5;

/** The link of the picture to this address: the box, where a line has it too. */
export const drawnLinkTo = (page, address) => [...pictureIn(page)?.querySelectorAll('a') ?? []].findLast(link => link.getAttribute('href') === address);

/** Moves the picture, and not the page, as little as it takes to have in sight all that is marked in it with what it is about, or, when
 *  that has no room, what was chosen: the box, or the line, of this address. Of a line it is the boxes at its two ends, which have
 *  these addresses, or, when they have no room, the first of them. It gives what is to be in sight down the page, with what
 *  comes first of it at its end: of a line both ends, also where the picture has no room for the two across. */
export function showInPicture(page, address, endsOfLine = []) {
    const box = pictureIn(page);
    const marked = [...box?.querySelectorAll('.is-chosen') ?? []];
    if (!marked.length) return [];
    const ends = endsOfLine.map(end => drawnLinkTo(page, end)).filter(Boolean);
    const first = ends[0] ?? drawnLinkTo(page, address) ?? marked.at(-1); // the boxes are after the lines
    const start = box.getBoundingClientRect().left + box.clientLeft - box.scrollLeft;
    const placeOf = elements => {
        const places = elements.map(each => each.getBoundingClientRect());
        return { left: Math.min(...places.map(({ left }) => left)) - start, right: Math.max(...places.map(({ right }) => right)) - start };
    };
    const hasRoom = elements => placeOf(elements).right - placeOf(elements).left <= box.clientWidth;
    const all = ends.length ? ends : [...marked, ...box.querySelectorAll('.is-subject')];
    const across = hasRoom(all) ? [...all, first] : [first];
    box.scrollLeft = hasRoom(across) ? scrollFor(box, placeOf(across), placeOf([first])) : placeOf(across).left - SHADE;
    return ends.length ? [...ends, first] : across;
}

/** Where a picture is to be to have in sight all that is shown of it, with the borders: where it is, or as near to that as has the space
 *  beside it. It moves by whole pixels: where the only place is between two, what comes first is nearer to its space, by no more than the
 *  other end has. */
function scrollFor({ clientWidth, scrollLeft }, shown, first) {
    const border = Math.min(BORDER, (clientWidth - (shown.right - shown.left)) / 2);
    const [left, right] = [shown.left - border, shown.right + border];
    const [before, after] = besideShown(clientWidth - (right - left), shown, first);
    const [least, most] = [Math.ceil(right + after - clientWidth), Math.floor(left - before)];
    if (least <= most) return Math.max(least, Math.min(scrollLeft, most));
    const [from, to] = [Math.ceil(right - clientWidth), Math.floor(left)];
    return before < after ? Math.max(from, Math.min(least, to)) : Math.min(to, Math.max(most, from));
}

// What is chosen is over the end of a screen that has no room for it beside the list.
const hasSheet = () => matchMedia('(max-width: 1023px)').matches;
export const MARGIN = 16;
/** The space that the ring of a title takes above it, as the stylesheet has it, and 2 px of ground. */
export const RING = 8;

/** How far from the top of the window what a person is led to stops: below the line that says at which commit the project is, when there is
 *  one. The stylesheet has its height, for a browser that brings something into sight by itself. */
export const startOfSight = () => (parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) || 0) + MARGIN;

/** Moves the page as little as it takes to have an element of it in sight, above what is over the end of the screen: or, for one that a
 *  person was led to, to have it at the top. Of a line of the picture, which may go from one end of it to the other, a part is enough. */
export function bringInSight(page, element, isLedTo) {
    if (!element || sheetIn(page)?.contains(element)) return;
    const place = element.getBoundingClientRect();
    const isLine = element.closest('svg') && !element.querySelector('rect');
    if (isLine && place.top < endOfSight(page) && place.bottom > startOfSight()) return;
    moveTo(place, endOfSight(page), isLedTo);
}

/** Whether all of these are in sight down the page, with the space that is left beside what a person is led to. */
export function isInSight(page, shown) {
    return shown.length > 0 && shown.map(each => each.getBoundingClientRect()).every(({ top, bottom }) => top >= startOfSight() && bottom <= endOfSight(page));
}

/** Moves the page as little as it takes to have in sight what showInPicture gave, or only what was chosen when that is higher than the
 *  screen, where some of the picture is on it already. Whether it is so is what this gives. Where a link led a person there and the page
 *  moved, it moves past the part of the picture that is blank above the first box in sight too. */
export function bringInSightOfPicture(page, shown, isLedTo) {
    const [start, end] = [startOfSight(), endOfSight(page)];
    const box = pictureIn(page);
    const frame = box?.getBoundingClientRect();
    if (!shown.length || frame.top >= end || frame.bottom <= start) return false;
    const all = shown.map(each => each.getBoundingClientRect());
    const whole = { top: Math.min(...all.map(({ top }) => top)), bottom: Math.max(...all.map(({ bottom }) => bottom)) };
    const wanted = whole.bottom - whole.top <= end - start ? shown : shown.slice(-1);
    const before = scrollY;
    moveTo(wanted.length > 1 ? whole : all.at(-1), end);
    if (isLedTo && scrollY !== before) passBlank(box, wanted);
    return true;
}

/** Moves the page until the first of these, or of the boxes of the picture that are on the screen, is at the top of it, when the picture
 *  has a blank above it there that is higher than what the page has on the screen before the picture. */
function passBlank(box, wanted) {
    const start = startOfSight();
    const { left, top: from } = box.getBoundingClientRect();
    const inSight = [...box.querySelectorAll('.box')].map(each => each.getBoundingClientRect()).filter(each => each.right > left && each.left < left + box.clientWidth && each.bottom > start);
    const top = Math.min(...[...inSight, ...wanted.map(each => each.getBoundingClientRect())].map(each => each.top));
    const before = Math.max(from - start, 0);
    if (top - start - before > Math.max(SHADE, before)) scrollTo(0, scrollY + top - start);
}

const sheetIn = page => page.querySelector('.topic')?.closest('aside');
const endOfSight = page => (sheetIn(page) && hasSheet() ? sheetIn(page).getBoundingClientRect().top : innerHeight) - MARGIN;

function moveTo({ top, bottom }, end, isLedTo) {
    const start = startOfSight();
    if (top >= start && bottom <= end) return;
    if (bottom - top > end - start && top < end && bottom > start) return;
    scrollTo(0, scrollY + (top < start || isLedTo ? top - start : bottom - end));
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

// A title that was chosen stops 16 px below the top of the window. One is there with this much more above it too.
const NEAR = 16;

/** The last section that began at the top of the window or above it. Before all of them it is the first, once it is in sight, and
 *  at the end of the page the last, whose title may never reach the top. */
function placeIn(sections) {
    if (scrollY > 0 && scrollY + innerHeight >= document.documentElement.scrollHeight - 1) return sections.length - 1;
    const tops = sections.map(section => document.getElementById(section).getBoundingClientRect().top);
    const last = tops.findLastIndex(top => top <= startOfSight() + NEAR);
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
    const deep = deepIn(page);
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
        // Less than a pixel is nothing that is out of sight. A picture is as wide as the next whole one, so it may have that much more at its end.
        const more = cut.getAttribute('data-what') === 'picture' ? 1 : 0;
        const sides = [Math.floor(before) > BESIDE_A_CELL && first, Math.floor(all - inSight - before) > BESIDE_A_CELL + more && last].filter(Boolean);
        // What moves is a stop of the keyboard, for it to be moved with; a wide one is always one.
        if (sides.length) deep?.setAttribute('tabindex', '0');
        else deep?.removeAttribute('tabindex');
        if (sides.join(' ') === (cut.getAttribute('data-more') ?? '')) continue;
        if (sides.length) cut.setAttribute('data-more', sides.join(' '));
        else cut.removeAttribute('data-more');
        cut.querySelector('.unseen').textContent = sides.length ? `More of this ${cut.getAttribute('data-what') ?? 'table'} is out of sight ${sides.map(side => SIDES[side]).join(' and ')}.` : '';
    }
}
