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

/** Says of each table or picture that is wider than its box on which sides more of what it has is out of sight. The stylesheet puts the sign
 *  there. */
export function signCuts(page) {
    for (const cut of page.querySelectorAll('.cut')) {
        const { scrollLeft, scrollWidth, clientWidth } = cut.querySelector('.wide');
        const sides = [scrollLeft > BESIDE_A_CELL && 'left', scrollWidth - clientWidth - scrollLeft > BESIDE_A_CELL && 'right'].filter(Boolean);
        if (sides.join(' ') === (cut.getAttribute('data-more') ?? '')) continue;
        if (sides.length) cut.setAttribute('data-more', sides.join(' '));
        else cut.removeAttribute('data-more');
        cut.querySelector('.unseen').textContent = sides.length ? `More of this ${cut.getAttribute('data-what') ?? 'table'} is out of sight ${sides.map(side => `on the ${side}`).join(' and ')}.` : '';
    }
}
