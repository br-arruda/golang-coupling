import { text } from './dom.mjs';
import { ownLooksAt } from './looks.mjs';

// What of a page is wider than the screen, by the stylesheet. The height of a page is counted from how many lines its texts have, which
// takes for granted that each of them breaks, and only as far down as is asked. What no line may break is seen only by asking of every
// piece of the page whether there is room for it, so a page has this check beside that of its heights.

// How wide a letter is, in the size of its text: all those of code have one width, and the others have this much on average.
const LETTER = { code: 0.602, text: 0.55 };

const pixels = value => (/^-?[\d.]+(?:px)?$/.test(value ?? '') ? parseFloat(value) : 0);

/** What a declaration of one to four values gives to the left and to the right. */
function sidesOf(value = '') {
    const [top, right = top, , left = right] = value.split(/\s+(?![^(]*\))/);
    return pixels(left) + pixels(right);
}

/** The most that an element may have of the room that it is in. */
function mostOf(value, room) {
    const [, percent, less = 0] = value?.match(/^(?:calc\()?(\d+)%(?: - (\d+)px\))?$/) ?? [];
    return percent ? room * percent / 100 - less : pixels(value) || Infinity;
}

function above(node) {
    const found = [];
    for (let each = node.parent; each; each = each.parent) found.push(each);
    return found;
}

/** The looks of elements that are alike and in alike places are read from the sheet once: a list has the same for each of its rows. */
function knownLooksAt(width) {
    const own = ownLooksAt(width);
    const [places, known] = [new Map(), new Map()];
    const placeOf = node => {
        if (!node) return '';
        if (!places.has(node)) {
            const names = Object.keys(node.attributes).filter(name => name !== 'class').join(' ');
            places.set(node, `${placeOf(node.parent)} > ${node.tag}.${node.attributes.class ?? ''}[${names}]${node.tag === 'h1' && node.querySelector('a') ? 'a' : ''}`);
        }
        return places.get(node);
    };
    return (node, name) => {
        const key = `${placeOf(node)} ${name}`;
        if (!known.has(key)) known.set(key, own(node, name));
        return known.get(key);
    };
}

/** The pieces of a page that have no room on a screen of this width, each with the pixels that it takes and those that there are. What
 *  moves in a box of its own, and what is only for a reader of screens, makes no page wider. The columns of a grid are not told apart. */
export function tooWide(page, width) {
    const own = knownLooksAt(width);
    const around = node => sidesOf(own(node, 'padding')) + sidesOf(own(node, 'margin')) + 2 * pixels(own(node, 'border')?.split(' ')[0]);
    const nearest = (node, valueIn) => [node, ...above(node)].map(valueIn).find(value => value !== undefined && value !== 'inherit');
    const sizeOf = node => pixels(nearest(node, each => own(each, 'font-size') ?? own(each, 'font')?.match(/\d+px/)?.[0])) || 16;
    const isCode = node => /monospace/.test(nearest(node, each => own(each, 'font')));
    const isOutside = node => ['auto', 'scroll'].includes(own(node, 'overflow-x') ?? own(node, 'overflow-y')) || own(node, 'position') === 'absolute';
    const isWhole = node => ['nowrap', 'pre'].includes(own(node, 'white-space'));
    return page.querySelectorAll('*').flatMap(node => {
        const isBox = own(node, 'display') === 'inline-block' && own(node, 'max-width');
        const outer = above(node);
        if ((!isWhole(node) && !isBox) || [node, ...outer].some(isOutside)) return [];
        const room = outer.reduce((left, each) => left - around(each), width);
        const letters = text(node).length * sizeOf(node) * (isCode(node) ? LETTER.code : LETTER.text);
        // The ends of a text that has a border are in the line of its first and of its last piece.
        const block = outer.reduce((left, each) => left + (own(each, 'display') === undefined && each.tag === 'code' ? around(each) : 0), room);
        const takes = Math.min(letters + around(node), isBox ? mostOf(own(node, 'max-width'), block) : Infinity);
        return takes > room ? [{ text: text(node), takes: Math.round(takes), room }] : [];
    });
}
