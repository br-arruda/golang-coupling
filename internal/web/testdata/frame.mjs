// The box that a picture moves in, laid out as a browser does: what is drawn is where its places are, and the box goes no farther than
// the picture does.
const EDGE = 8; // what the view of a picture has on each side

const isFrame = node => node.attributes.class === 'wide' && node.parent?.attributes['data-what'] === 'picture';

function frameOf(node) {
    for (let each = node; each; each = each.parent) if (isFrame(each)) return each;
    return null;
}

/** From where to where a box or a line of a picture goes. */
function endsOf(node) {
    const rect = node.querySelector('rect');
    if (rect) return [Number(rect.attributes.x), Number(rect.attributes.x) + Number(rect.attributes.width)];
    const across = node.querySelector('.line').attributes.d.match(/-?[\d.]+/g).map(Number).filter((_, i) => i % 2 === 0);
    return [Math.min(...across), Math.max(...across)];
}

function scrolled(frame, width) {
    frame.scrollLeft = Math.max(0, Math.min(frame.scrollLeft, frame.querySelector('svg').attributes.width - width));
    return frame.scrollLeft;
}

/** The layout of a page whose picture has a frame of this width. */
export const inFrame = width => node => {
    if (isFrame(node)) return { left: 0, right: width, clientWidth: width, scrollWidth: Math.max(width, Number(node.querySelector('svg').attributes.width)) };
    const frame = ['a', 'g'].includes(node.localName) && frameOf(node);
    if (!frame) return {};
    const [left, right] = endsOf(node).map(at => at + EDGE - scrolled(frame, width));
    return { left, right };
};

/** Whether all of a box is in the frame of its picture. */
export function isInFrame(browser, box) {
    const { left, right } = box.getBoundingClientRect();
    const frame = browser.element('.picture').querySelector('.wide').getBoundingClientRect();
    return left >= frame.left && right <= frame.right;
}
