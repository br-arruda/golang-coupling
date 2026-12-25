// The place of each box and of each line of a picture of couplings, in layers: a package is on the left of those that it depends
// on, as Go has no cycle of imports. The library is asked for with the first picture, so that no other view waits for it.
const library = () => import('../lib/dagre.esm.js');

const SPACES = { rankdir: 'LR', nodesep: 16, ranksep: 48, edgesep: 8 };

/** Where to draw these boxes, each with its size, and the lines, each from a box to another by their places in the list: the centre
 *  of each box, the points of each line, and the size of the whole. Or why there is no picture. */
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
    lines.forEach(({ from, to }, i) => graph.setEdge(String(from), String(to), {}, String(i)));
    dagre.layout(graph);
    const { width, height } = graph.graph();
    return {
        width, height,
        boxes: boxes.map((_, i) => (({ x, y }) => ({ x, y }))(graph.node(String(i)))),
        lines: lines.map(({ from, to }, i) => graph.edge(String(from), String(to), String(i)).points.map(({ x, y }) => ({ x, y }))),
    };
}
