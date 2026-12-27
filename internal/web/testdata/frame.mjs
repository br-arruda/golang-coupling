// The box that a picture moves in, laid out as a browser does: what is drawn is where its places are, and the box goes no farther than
// the picture does.
export const EDGE = 8; // what the view of a picture has on each side

const isFrame = node => node.attributes.class === 'wide' && node.parent?.attributes['data-what'] === 'picture';

function frameOf(node) {
    for (let each = node; each; each = each.parent) if (isFrame(each)) return each;
    return null;
}

/** From where to where a box or a line of a picture goes, across it and down. */
function endsOf(node) {
    const rect = node.querySelector('rect');
    if (rect) {
        const [x, y, width, height] = ['x', 'y', 'width', 'height'].map(name => Number(rect.attributes[name]));
        return [x, x + width, y, y + height];
    }
    const points = node.querySelector('.line').attributes.d.match(/-?[\d.]+/g).map(Number);
    const [across, down] = [0, 1].map(axis => points.filter((_, i) => i % 2 === axis));
    return [across, down].flatMap(all => [Math.min(...all), Math.max(...all)]);
}

function scrolled(frame, width) {
    frame.scrollLeft = Math.max(0, Math.min(frame.scrollLeft, frame.querySelector('svg').attributes.width - width));
    return frame.scrollLeft;
}

/** The layout of a page whose picture has a frame of this width, which starts so far from the top of the page. */
export const inFrame = (width, start = 0) => node => {
    const top = start - scrollY;
    if (isFrame(node)) return { top, bottom: top + Number(node.querySelector('svg').attributes.height), left: 0, right: width, clientWidth: width, scrollWidth: Math.max(width, Number(node.querySelector('svg').attributes.width)) };
    const frame = ['a', 'g'].includes(node.localName) && frameOf(node);
    if (!frame) return {};
    const [left, right, first, last] = endsOf(node).map(at => at + EDGE);
    const moved = scrolled(frame, width);
    return { left: left - moved, right: right - moved, top: top + first, bottom: top + last };
};

/** Whether all of a box is in the frame of its picture. */
export function isInFrame(browser, box) {
    const { left, right } = box.getBoundingClientRect();
    const frame = browser.element('.picture').querySelector('.wide').getBoundingClientRect();
    return left >= frame.left && right <= frame.right;
}
