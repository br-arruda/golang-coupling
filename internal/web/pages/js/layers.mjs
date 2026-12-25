// The place of each box and of each line of a picture of couplings, in layers: a package is on the left of those that it depends
// on, as Go has no cycle of imports. The library is asked for with the first picture, so that no other view waits for it.
const library = () => import('../lib/dagre.esm.js');

const SPACES = { rankdir: 'LR', nodesep: 16, ranksep: 48, edgesep: 8 };

/** Where to draw these boxes, each with its size, and the lines, each from a box to another by their places in the list: the centre
 *  of each box, the points of each line, and the size of the whole. A line that hasNoArrow is of no direction, and turns none of the
 *  others. Or why there is no picture. */
export async function inLayers(boxes, lines, load = library) {
    let dagre;
    try {
        dagre = await load();
    } catch (error) {
        return { why: error.message };
    }
    const graph = new dagre.Graph({ multigraph: true });
    graph.setGraph({ ...SPACES });
    boxes.forEach(({ width, height }, i) => graph.setNode(String(i), { width, height }));
    const layer = layersOf(boxes.length, lines);
    const isTurned = ({ from, to, hasNoArrow }) => hasNoArrow && layer[from] > layer[to];
    const ends = line => (isTurned(line) ? [line.to, line.from] : [line.from, line.to]).map(String);
    lines.forEach((line, i) => graph.setEdge(...ends(line), {}, String(i)));
    dagre.layout(graph);
    const { width, height } = graph.graph();
    return {
        width, height,
        boxes: boxes.map((_, i) => (({ x, y }) => ({ x, y }))(graph.node(String(i)))),
        lines: lines.map((line, i) => {
            const points = graph.edge(...ends(line), String(i)).points.map(({ x, y }) => ({ x, y }));
            return isTurned(line) ? points.reverse() : points;
        }),
    };
}

/** How many lines with an arrow lead to each box, one after the other, at most. */
function layersOf(number, lines) {
    const layer = Array(number).fill(0);
    const arrows = lines.filter(({ hasNoArrow }) => !hasNoArrow);
    for (let turn = 0, isMoving = true; isMoving && turn < number; turn++) {
        isMoving = false;
        for (const { from, to } of arrows) {
            if (layer[to] > layer[from]) continue;
            layer[to] = layer[from] + 1;
            isMoving = true;
        }
    }
    return layer;
}
