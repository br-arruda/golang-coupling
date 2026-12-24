import { addressOf } from './route.mjs';

// Where a person is in the report. Its contents have a scroll of their own when they are longer than the screen.
const contentsIn = page => page.querySelector('.contents');

export const contentsAt = page => contentsIn(page)?.scrollTop ?? 0;

export function putContents(page, scroll) {
    const contents = contentsIn(page);
    if (contents) contents.scrollTop = scroll;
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

export const entryOf = (page, section) => [...contentsIn(page)?.querySelectorAll('a') ?? []]
    .find(link => link.getAttribute('href') === addressOf('report', '', section));

/** Says of each table that is wider than its box on which sides more of it is out of sight. The stylesheet puts the sign there. */
export function signCuts(page) {
    for (const cut of page.querySelectorAll('.cut')) {
        const { scrollLeft, scrollWidth, clientWidth } = cut.querySelector('.wide');
        const sides = [scrollLeft >= 1 && 'left', scrollWidth - clientWidth - scrollLeft >= 1 && 'right'].filter(Boolean);
        if (sides.join(' ') === (cut.getAttribute('data-more') ?? '')) continue;
        if (sides.length) cut.setAttribute('data-more', sides.join(' '));
        else cut.removeAttribute('data-more');
        cut.querySelector('.unseen').textContent = sides.length ? `More of this table is out of sight ${sides.map(side => `on the ${side}`).join(' and ')}.` : '';
    }
}
