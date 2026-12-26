import { drawn } from './dom.mjs';
import { inLayers } from './layers.mjs';
import { isRoot } from './parts.mjs';

// The letters of a name all have one width, so that the box around it is known before it is drawn: this much for each, a little
// more than any letter of these fonts has.
const LETTER = { above: 7.3, own: 8.5 };
const LINE = 16;
const SPACE = 8;
const LEAST = 44; // the width of a box
const EDGE = 8; // around the whole, for what is along a line: a pointer finds it 7 px from it

/** The class of a coupling, which the stylesheet gives a line of its own. */
export function kindOf({ kind, classification, history }) {
    if (kind) return kind; // the server has one for the paths of a change
    if (history) return 'history';
    return classification ? classification.toLowerCase().replaceAll(' ', '-') : 'outside';
}

/** The two lines of a name: the directories above it, when it has some, and what it is called, with the version after it. */
export function linesOfName(node) {
    if (isRoot(node)) return ['root of the', 'project'];
    const [, above, own] = node.name.match(/^(.*?\/)?([^/]+(?:\/v\d+)?)$/);
    return ['./', '"./'].includes(above) || !above ? [node.name] : [above, own];
}

function sizeOf(node) {
    const lines = linesOfName(node);
    const widths = lines.map((line, i) => line.length * (i === lines.length - 1 ? LETTER.own : LETTER.above));
    return { width: Math.max(LEAST, ...widths) + 2 * SPACE, height: lines.length * LINE + 12 };
}

/** The place of all that the picture of these couplings has, or why there is none. It is null when the server says to draw nothing. */
export async function placesIn({ nodes, couplings, picture }, load) {
    if (picture.couplings.length === 0) return null;
    const lines = picture.couplings.map(at => couplings[at]);
    const at = [...new Set(lines.flatMap(({ from, to }) => [from, to]))];
    const sizes = at.map(node => sizeOf(nodes[node]));
    const place = await inLayers(sizes, lines.map(({ from, to, history }) => ({ from: at.indexOf(from), to: at.indexOf(to), hasNoArrow: history })), load);
    if (place.why) return place;
    const boxes = at.map((node, i) => ({ node, ...sizes[i], ...place.boxes[i] }));
    const { left, top, width, height } = boundsOf(boxes, place.lines);
    const moved = ({ x, y }) => ({ x: x - left, y: y - top });
    return {
        width: Math.ceil(width) + 2 * EDGE, height: Math.ceil(height) + 2 * EDGE,
        boxes: boxes.map(box => ({ ...box, ...moved(box) })),
        lines: picture.couplings.map((coupling, i) => ({ coupling, points: place.lines[i].map(moved) })),
    };
}

/** What has all the boxes and all the lines in it. A line may go around the outermost box, and never beyond its own points. */
function boundsOf(boxes, lines) {
    const corners = boxes.flatMap(({ x, y, width, height }) => [{ x: x - width / 2, y: y - height / 2 }, { x: x + width / 2, y: y + height / 2 }]);
    const all = [...corners, ...lines.flat()];
    const [left, top] = ['x', 'y'].map(axis => Math.min(...all.map(point => point[axis])));
    const [right, bottom] = ['x', 'y'].map(axis => Math.max(...all.map(point => point[axis])));
    return { left, top, width: right - left, height: bottom - top };
}

const text = ({ x, y }) => `${x.toFixed(1)} ${y.toFixed(1)}`;
const between = (one, other) => ({ x: (one.x + other.x) / 2, y: (one.y + other.y) / 2 });

/** A line through these points that turns with no corner. */
function through([first, ...others]) {
    const last = others.pop();
    let path = `M${text(first)}`;
    others.forEach((point, i) => { path += `Q${text(point)} ${text(between(point, others[i + 1] ?? last))}`; });
    return `${path}L${text(last)}`;
}

const HEAD = { long: 9, wide: 4.5 };

/** The line of a coupling, and its head at who is relied on, or neither end when the history alone ties the two. */
function strokeOf(points, hasNoArrow) {
    if (hasNoArrow) return { line: through(points) };
    const [before, end] = points.slice(-2);
    const length = Math.hypot(end.x - before.x, end.y - before.y) || 1;
    const [x, y] = [(end.x - before.x) / length, (end.y - before.y) / length];
    const foot = { x: end.x - x * HEAD.long, y: end.y - y * HEAD.long };
    const corner = side => ({ x: foot.x - side * y * HEAD.wide, y: foot.y + side * x * HEAD.wide });
    return { line: through([...points.slice(0, -1), foot]), head: `M${text(end)}L${text(corner(1))}L${text(corner(-1))}Z` };
}

const stroke = (kind, { line, head }, below) => [
    below.map(name => drawn('path', { class: name, d: line })),
    drawn('path', { class: 'line', d: line }),
    kind === 'pain-zone' ? drawn('path', { class: 'core', d: line }) : null,
    head ? drawn('path', { class: 'head', d: head }) : null,
];

/** A short line as those of a kind of coupling are, which the words beside it name. */
export function sampleOf(coupling, attributes = {}, below = []) {
    const kind = kindOf(coupling);
    return drawn('svg', { class: `sample tie ${kind}`, width: 48, height: 16, viewBox: '0 0 48 16', 'aria-hidden': 'true', ...attributes },
        stroke(kind, strokeOf([{ x: 2, y: 8 }, { x: 46, y: 8 }], coupling.history), below));
}

const looksOf = ({ kind, not_read: notRead }) => `box ${kind}${notRead ? ' not-read' : ''}`;

/** A box as those of a package that was not analyzed, or of a module. */
export const sampleOfBox = (node, attributes = {}) => drawn('svg', { class: `sample ${looksOf(node)}`, width: 48, height: 16, viewBox: '0 0 48 16', 'aria-hidden': 'true', ...attributes },
    drawn('rect', { x: 8, y: 1, width: 32, height: 14, rx: 3 }));

/** All the lines and then all the boxes. Each is put in the element that linked gives for it, which may be a link: it gets what is
 *  drawn, a class for it, and the coupling or the node. */
function contentsOf({ nodes, couplings }, { boxes, lines }, linked, below) {
    return [
        lines.map(({ coupling, points }) => {
            const of = couplings[coupling];
            return linked.line(of, `tie ${kindOf(of)}`, stroke(kindOf(of), strokeOf(points, of.history), below));
        }),
        boxes.map(({ node, x, y, width, height }) => {
            const of = nodes[node];
            const [left, top] = [x - width / 2, y - height / 2];
            const names = linesOfName(of);
            return linked.box(of, looksOf(of), [
                drawn('rect', { x: left.toFixed(1), y: top.toFixed(1), width: width.toFixed(1), height, rx: 4 }),
                names.map((name, i) => drawn('text', { class: i === names.length - 1 ? 'own' : 'above', x: (left + SPACE).toFixed(1), y: (top + LINE * (i + 1) + 1).toFixed(1) }, name)),
            ]);
        }),
    ];
}

const viewOf = ({ width, height }) => ({ width, height, viewBox: `${-EDGE} ${-EDGE} ${width} ${height}` });

/** The picture in a page, at its natural size. What is below each line is wider than it, for a pointer and for one that is chosen. */
export const pictureOf = (graph, places, linked) => drawn('svg', { ...viewOf(places), 'aria-hidden': 'true' }, contentsOf(graph, places, linked, ['touch', 'band', 'gap']));

/** The picture as a drawing of its own, whole, with these texts above it and the key below, each entry a sample and its words. */
export function drawingOf(graph, places, [title, ...texts], key) {
    const plain = { line: (_, looks, parts) => drawn('g', { class: looks }, parts), box: (_, looks, parts) => drawn('g', { class: looks }, parts) };
    const row = 24;
    const top = 16 + row * (texts.length + 1);
    const words = [...texts, ...key.map(({ text: told }) => `        ${told}`)];
    const width = Math.max(places.width, title.length * 12.2, ...words.map(each => each.length * LETTER.own)) + 32;
    const height = top + places.height + 16 + row * key.length + 16;
    return drawn('svg', { class: 'picture', ...viewOf({ width, height }), viewBox: `0 0 ${width.toFixed(0)} ${height}`, width: width.toFixed(0) },
        drawn('rect', { class: 'ground', width: '100%', height: '100%' }),
        drawn('text', { class: 'name', x: 16, y: 32 }, title),
        texts.map((told, i) => drawn('text', { class: 'own', x: 16, y: 32 + row * (i + 1) }, told)),
        drawn('g', { transform: `translate(${16 + EDGE} ${top + EDGE})` }, contentsOf(graph, places, plain, [])),
        key.map(({ sample, text: told }, i) => {
            const y = top + places.height + 16 + row * i;
            return [sample({ x: 16, y }), drawn('text', { class: 'own', x: 80, y: y + 13 }, told)];
        }));
}

// What a drawing has from the stylesheet of the page, and takes with it.
const LOOKS = ['fill', 'stroke', 'stroke-width', 'stroke-dasharray', 'stroke-linecap'];
const LOOKS_OF_TEXT = ['fill', 'font-family', 'font-size', 'font-weight'];

/** Writes in each element of a drawing the looks that it has in the page, as attributes: alone, it looks the same. All are read before
 *  one is written: what an element looks like comes also from the class of those that it is in. */
export function keepLooks(drawing, looksIn) {
    const elements = [...drawing.querySelectorAll('*')];
    const read = elements.map(element => {
        const looks = looksIn(element);
        const names = { text: LOOKS_OF_TEXT, path: LOOKS, rect: LOOKS }[element.localName] ?? [];
        return names.map(name => [name, looks.getPropertyValue(name)]);
    });
    elements.forEach((element, i) => {
        for (const [name, value] of read[i]) element.setAttribute(name, value);
        element.removeAttribute('class');
    });
    drawing.removeAttribute('class');
    return drawing;
}
