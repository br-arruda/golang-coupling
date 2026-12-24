import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { all, text } from './dom.mjs';
import { shop } from './shop.mjs';
import { pageOf } from '../pages/js/views.mjs';

// The measures that the stylesheet gives, for what no browser is needed to tell.
const sheet = readFileSync(new URL('../pages/css/panel.css', import.meta.url), 'utf8').replace(/\/\*[^]*?\*\//g, '');
const [whole] = sheet.split(/\n@media \(min-width: 768px\)/); // what holds at every width

/** What the rules with exactly this selector declare at every width, the last of them first in force. */
function declared(selector) {
    const found = {};
    for (const [, selectors, body] of whole.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
        if (!selectors.split(',').some(each => each.trim() === selector)) continue;
        for (const [, name, value] of body.matchAll(/([a-z-]+):\s*([^;]+);/g)) found[name] = value;
    }
    return found;
}

test('the links of the first page are rows of a list, each as high as a row and none over another', () => {
    const why = panel => all(pageOf(panel, { view: 'overview', value: '' }).content, 'div').find(each => each.attributes.class === 'why');
    const waysOf = panel => all(why(panel), 'ul').find(each => each.attributes.class === 'ways').children.map(text);
    assert.deepEqual(waysOf(shop()), ['See the 7 issues, the worst first', 'See what was not analyzed', 'Read the whole report']);
    const clean = shop({ total_issues: 0, issues: [] });
    assert.deepEqual(waysOf(clean), ['See what was not analyzed', 'Read the whole report']);
    assert.equal(all(why(clean), 'a').length, 2, 'no link in the text above the rows, whose area would be over theirs');
    const { display, 'min-height': height } = declared('.ways a');
    assert.deepEqual([display, height], ['inline-flex', 'var(--row)']);
});

test('an entry of the contents is a row, with 8 px above and below its lines', () => {
    const { padding, 'min-height': height, 'line-height': line } = declared('.contents a');
    assert.deepEqual([height, padding, line], ['var(--row)', '8px 8px 8px 0', '20px'], 'one of one line stays 36 px high, and one of two is 56');
});
