import assert from 'node:assert/strict';
import { test } from 'node:test';

import { inLayers } from '../pages/js/layers.mjs';

const box = { width: 120, height: 28 };
// A command, two packages that it wires, and one that both use.
const boxes = [box, { width: 200, height: 46 }, box, box];
const lines = [{ from: 0, to: 1 }, { from: 0, to: 2 }, { from: 1, to: 3 }, { from: 2, to: 3 }, { from: 0, to: 3 }];

test('a package is on the left of those that it depends on, and no box is over another', async () => {
    const drawn = await inLayers(boxes, lines);
    for (const { from, to } of lines) assert.ok(drawn.boxes[from].x + boxes[from].width / 2 < drawn.boxes[to].x - boxes[to].width / 2);
    const [, one, other] = drawn.boxes;
    assert.ok(Math.abs(one.y - other.y) >= (46 + 28) / 2);
    for (const [i, { x, y }] of drawn.boxes.entries()) {
        assert.ok(x - boxes[i].width / 2 >= 0 && x + boxes[i].width / 2 <= drawn.width && y - boxes[i].height / 2 >= 0 && y + boxes[i].height / 2 <= drawn.height);
    }
});

test('each line goes from the edge of its first box to that of its last, and the same picture is drawn each time', async () => {
    const drawn = await inLayers(boxes, lines);
    lines.forEach(({ from, to }, i) => {
        const points = drawn.lines[i];
        const isOn = (place, { x, y }) => Math.abs(x - drawn.boxes[place].x) <= boxes[place].width / 2 + 0.01 && Math.abs(y - drawn.boxes[place].y) <= boxes[place].height / 2 + 0.01;
        assert.ok(isOn(from, points[0]) && isOn(to, points.at(-1)), `${from} to ${to}`);
    });
    assert.deepEqual(await inLayers(boxes, lines), drawn);
    assert.deepEqual((await inLayers([box], [])).lines, []);
});

test('with no library there is no picture, and why is told', async () => {
    assert.deepEqual(await inLayers(boxes, lines, () => Promise.reject(new Error('Failed to fetch'))), { why: 'Failed to fetch' });
});

test('a line with no arrow turns none of those that have one', async () => {
    const drawn = await inLayers([box, box, box], [{ from: 0, to: 1 }, { from: 1, to: 2 }, { from: 2, to: 0, hasNoArrow: true }]);
    const [first, second, third] = drawn.boxes.map(({ x }) => x);
    assert.ok(first < second && second < third);
    const points = drawn.lines[2];
    assert.ok(points[0].x > points.at(-1).x, 'its points still go from the first of its ends to the other');
});
