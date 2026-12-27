import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { test } from 'node:test';

import { contrast } from './contrast.mjs';
import { all, browserAt, links, text } from './dom.mjs';
import { ownLooksAt } from './looks.mjs';
import { tooWide } from './room.mjs';
import { shop } from './shop.mjs';
import { el } from '../pages/js/dom.mjs';
import { BESIDE_A_CELL } from '../pages/js/place.mjs';
import { heading, nameWithLinks, project } from '../pages/js/parts.mjs';
import { pageOf } from '../pages/js/views.mjs';

// The measures that the stylesheet gives, for what no browser is needed to tell.
const sheet = readFileSync(new URL('../pages/css/panel.css', import.meta.url), 'utf8').replace(/\/\*[^]*?\*\//g, '');
const [whole] = sheet.split(/\n@media \(min-width: 768px\)/); // what holds at every width
const [, narrow] = sheet.split(/\n@media \(max-width: 767px\) \{/);

/** What the rules with exactly this selector declare, at every width or in this part of the sheet. */
function declared(selector, part = whole) {
    const found = {};
    for (const [, selectors, body] of part.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
        if (!selectors.split(',').some(each => each.trim() === selector)) continue;
        for (const [, name, value] of body.matchAll(/([a-z-]+):\s*([^;]+);/g)) found[name] = value;
    }
    return found;
}

test('the links of the first page are rows of a list, each as high as a row and none over another', () => {
    const why = panel => all(pageOf(panel, { view: 'overview', value: '' }).content, 'div').find(each => each.attributes.class === 'why');
    const waysOf = panel => why(panel).querySelectorAll('.ways').map(list => list.children.map(text));
    assert.deepEqual(waysOf(shop()), [['See the 7 issues, the worst first', 'See where to start', 'See the couplings between the packages', 'See the history of the grade'], ['See what was not analyzed', 'Read the whole report']], 'the result, and how it was made');
    const clean = shop({ total_issues: 0, issues: [] });
    assert.deepEqual(waysOf(clean), [['See where to start', 'See the couplings between the packages', 'See the history of the grade'], ['See what was not analyzed', 'Read the whole report']]);
    assert.equal(all(why(clean), 'a').length, 5, 'no link in the text above the rows, whose area would be over theirs');
    const { display, 'min-height': height } = declared('.ways a');
    assert.deepEqual([display, height], ['inline-flex', 'var(--row)']);
});

test('the two groups of links have the same form at a width with a grade of any name, and the space of any two rows', () => {
    for (const label of ['A', 'Well-balanced', 'Immediate action required']) {
        const { content } = pageOf(shop({ grade_label: label }), { view: 'overview', value: '' });
        el('main', null, content);
        const [grade] = content.querySelectorAll('.grade');
        const [both] = grade.querySelectorAll('.both');
        for (const [width, columns, around] of [[320, undefined, undefined], [390, undefined, undefined], [767, undefined, undefined], [768, 'auto auto', undefined], [900, 'auto auto', undefined], [1023, 'auto auto', undefined], [1024, 'auto auto', 'minmax(0, 1fr) auto'], [1280, 'auto auto', 'minmax(0, 1fr) auto'], [1440, 'auto auto', 'minmax(0, 1fr) auto']]) {
            const own = ownLooksAt(width);
            assert.deepEqual([own(both, 'display'), own(both, 'grid-template-columns'), own(grade, 'grid-template-columns')], ['grid', columns, around], `at ${width} px`);
            for (const list of both.querySelectorAll('.ways')) assert.deepEqual([own(list, 'display'), own(list, 'gap'), own(list, 'align-content')], ['grid', '8px', 'start'], 'a list with fewer rows than the one beside it is no farther apart');
        }
        // What is beside them has its own column, in which no word of the grade is.
        assert.ok(!both.parent.contains(grade.querySelector('.counts')) && !grade.querySelector('.counts').contains(both));
        assert.deepEqual([320, 1023, 1024].map(width => ownLooksAt(width)(grade.querySelector('.counts'), 'grid-column')), [undefined, undefined, '2']);
    }
});

test('on a narrow screen the whole report is with what was not analyzed, which its link says, and a turn of the screen moves it and the focus with it', async () => {
    const browser = await browserAt('', shop());
    const report = () => browser.links.filter(link => link.endsWith('-> #/report/'));
    const isInSection = () => links(document.getElementById('content').querySelector('.not-analyzed')).some(link => link.endsWith('-> #/report/'));
    assert.deepEqual([report().length, isInSection()], [1, false]);
    await browser.tabTo(all(document.getElementById('content'), 'a').find(link => text(link) === 'Read the whole report'));
    await browser.turnTo(390);
    assert.deepEqual([report().length, isInSection()], [1, true]);
    assert.equal(browser.focus, 'Read the whole report');
    const ways = document.getElementById('content').querySelector('.why').querySelectorAll('.ways').map(list => list.children.map(text));
    assert.deepEqual([ways[0].length, ways[1]], [4, ['What was not analyzed, and the report']]);
    assert.equal(text(document.getElementById('content').querySelector('.not-analyzed').children[1]), 'Read the whole report', 'it is the first thing where that link leads');
    await browser.turnTo(768);
    assert.deepEqual([report().length, isInSection()], [1, false]);
});

test('a name with links has its lines as near as one with none, and each link is as high as a row where no other is above or below it', () => {
    const panel = shop({ directories: [], packages: [] });
    const [withLinks, withNone] = [nameWithLinks('./internal/order/tax', [{ path: 'internal', address: '#/directories/internal' }, { path: 'internal/order', address: '#/directories/internal/order' }]), 'What a change may reach']
        .map(name => el('header', { class: 'title' }, project(panel), heading(name)));
    for (const header of [withLinks, withNone]) el('main', null, header);
    const [title, plain] = [withLinks, withNone].map(header => header.querySelector('h1'));
    const links = all(title, 'a');
    assert.equal(links.length, 2);
    for (const [width, row] of [[320, 44], [390, 44], [767, 44], [768, 36], [1280, 36]]) {
        const own = ownLooksAt(width);
        const pixels = (node, name) => (own(node, name) ?? '0').split(' ').map(parseFloat);
        const lineOf = node => (own(node, 'line-height').endsWith('px') ? 1 : pixels(node, 'font-size')[0]) * parseFloat(own(node, 'line-height'));
        assert.equal(own(title, 'line-height'), own(plain, 'line-height'), `at ${width} px`);
        const line = lineOf(title);
        const letters = pixels(title, 'font-size')[0] * 1.16; // the least that the fonts of the page have
        const [most, less = 0] = own(links[0], 'padding').match(/\d+(?=px)/g).map(Number);
        const beyond = most - less - (line - letters) / 2;
        assert.ok(Math.round(line + beyond) >= row, `the first line of a name answers in ${line + beyond} px at ${width} px, and so does the last`);
        const above = pixels(title, 'padding')[0] + pixels(withLinks, 'gap')[0];
        assert.ok(beyond <= above, `it goes ${beyond} px above its line, where there are ${above} px below the link to the project`);
        // The letters of a line are over what the link of another has there.
        for (const link of links) for (const part of ['.name', '.end']) assert.deepEqual([own(link.querySelector(part), 'position'), own(link, 'position')], ['relative', undefined]);
    }
    assert.equal(declared('.title h1 a:focus-visible').outline, 'none', 'the outline is around the letters alone, and not over the other lines');
    assert.match(declared('.title h1 a:focus-visible .name').outline, /^2px solid /);
});

test('an entry of the contents is a row, with 8 px above and below its lines', () => {
    const { padding, 'min-height': height, 'line-height': line } = declared('.contents a');
    assert.deepEqual([height, padding, line], ['var(--row)', '8px 8px 8px 12px', '20px'], 'one of one line stays 36 px high, and one of two is 56');
});

test('code is one step of the scale below the text around it, and never between two steps', () => {
    assert.match(declared('code').font, /^14px /);
    for (const small of ['.quiet', '.not-analyzed .note', '.not-analyzed details']) {
        assert.equal(declared(small)['font-size'], '14px');
        assert.equal(declared(`${small} code`)['font-size'], '12px');
    }
    assert.doesNotMatch(sheet, /font(-size)?: [\d.]+r?em/);
});

test('the source and the target of a coupling have one size also where a row is a block', () => {
    assert.equal(declared('.wide tbody th', narrow)['font-size'], undefined);
    for (const cell of ['.wide td', '.wide td.number']) assert.equal(declared(cell, narrow)['font-size'], '16px');
    assert.equal(declared('.wide td::before', narrow)['font-size'], '14px');
});

test('a column of long paths is 180 px wide at least where a row is a line, and has no least width where it is a block', () => {
    const wide = sheet.split(/\n@media \(min-width: 768px\) \{/)[1].split('\n}')[0];
    assert.deepEqual(declared('.wide .path', wide), { display: 'block', 'min-width': '180px' });
    assert.deepEqual([declared('.wide .path'), declared('.wide .path', narrow)], [{}, {}]);
});

test('the edge where a table is cut has a line and a shade, only while more is out of sight there', () => {
    for (const [side, edge, across] of [['left', '::before', 'width'], ['right', '::after', 'width'], ['top', '::before', 'height'], ['bottom', '::after', 'height']]) {
        const sign = declared(`.cut[data-more~="${side}"]${edge}`);
        assert.equal(sign[side], '0');
        assert.equal(sign[`border-${side}`], '2px solid var(--edge)');
        assert.match(sign.background, /^linear-gradient\(.*var\(--shade\), transparent\)$/);
        assert.equal(sign[across], '24px');
        assert.equal(sign['pointer-events'], 'none');
    }
    assert.equal(sheet.match(/--shade:/g).length, 2, 'one of each theme');
});

test('the entry of the section that is read has a bar before it, and not only another colour', () => {
    assert.equal(declared('.contents a').position, 'relative');
    const { content, 'border-left': bar } = declared('.contents a[aria-current]::before');
    assert.deepEqual([content, bar], ['""', '4px solid var(--link)']);
});

test('what is touched where to start is a row, and none is over another', () => {
    for (const row of ['.ranked', '.grouped summary']) assert.equal(declared(row)['min-height'], 'var(--row)');
    assert.equal(declared('.ranked').padding, '8px 12px');
    // The cell of a link has no space of its own above and below it: the link has 8 px there, for one line or for two.
    const [medium, wide] = [768, 1024].map(width => sheet.split(`\n@media (min-width: ${width}px) {`)[1].split('\n}')[0]);
    assert.equal(declared('.wide tbody td.link', medium).padding, '0 8px');
    const { display, padding, margin, 'min-height': height } = declared('.wide .link a');
    assert.deepEqual([display, padding, margin, height], ['flex', '8px 0', undefined, 'var(--row)']);
    assert.equal(declared('.wide .link', wide)['white-space'], 'nowrap');
    assert.equal(declared('.wide td:empty', narrow).display, 'none');
});

// A class that two parts of the sheet give to things of two pages changes one with the other.
test('a class that the page of a change brought is of nothing else', () => {
    const scripts = new URL('../pages/js/', import.meta.url);
    for (const name of ['way', 'steps', 'limits', 'reached', 'quiet order']) {
        const users = readdirSync(scripts).filter(file => new RegExp(`class: '(?:[\\w ]* )?${name}(?: [\\w ]*)?'`).test(readFileSync(new URL(file, scripts), 'utf8')));
        assert.deepEqual(users, ['impact.mjs'], name);
    }
});

const KINDS = ['pain-zone', 'not-classified', 'global-complexity', 'acceptable', 'loose-coupling', 'high-cohesion', 'history', 'outside'];

test('each kind of line is told from the ground and by more than its colour, and what is not known has not the one of what is good', () => {
    const [light, dark] = [...sheet.matchAll(/:root \{([^}]*)\}/g)].map(([, body]) => Object.fromEntries([...body.matchAll(/--([a-z]+): (#[0-9a-f]{6});/g)].map(([, name, value]) => [name, value])));
    const colourOf = kind => (declared(`.tie.${kind}`)['--tie'] ?? declared('.tie')['--tie']).match(/--([a-z]+)/)[1];
    for (const theme of [light, { ...light, ...dark }]) {
        for (const name of [...KINDS.map(colourOf), 'edge']) assert.ok(contrast(theme[name], theme.ground) >= 3, `${name} ${theme[name]} on ${theme.ground}`);
    }
    const drawn = KINDS.map(kind => {
        const { 'stroke-width': width, 'stroke-dasharray': dashes } = { ...declared('.tie .line'), ...declared(`.tie.${kind} .line`) };
        return `${width} ${dashes}`;
    });
    assert.equal(new Set(drawn).size, KINDS.length, drawn.join(', '));
    assert.notEqual(colourOf('not-classified'), colourOf('loose-coupling'));
    assert.notEqual(colourOf('outside'), colourOf('loose-coupling'));
});

test('what is chosen is in sight where the page is: beside it on a wide screen, and else over the end of it', () => {
    const wide = sheet.split('\n@media (min-width: 1024px) {')[1].split('\n}')[0];
    const { position, right, bottom, left, 'max-height': most } = declared('.chosen');
    assert.deepEqual([position, right, bottom, left, most], ['fixed', '0', '0', '0', 'calc(45vh - var(--above))']);
    assert.deepEqual([declared('.deep')['overflow-y'], declared('.deep')['overscroll-behavior'], declared('.topic').flex], ['auto', 'contain', 'none'], 'the rest moves, and its name does not');
    for (const inColumn of ['.chosen .cut', '.deep']) assert.equal(declared(inColumn)['min-height'], '0', 'else it would be as high as what it has');
    const { position: beside, top, bottom: end, 'align-self': align, 'max-height': high } = declared('.chosen', wide);
    assert.deepEqual([beside, top, end, align, high], ['sticky', 'calc(16px + var(--above))', 'auto', 'start', 'calc(100vh - 32px - var(--above))']);
    // The ring of the focus is 2 px wide and 2 px from the name, and what is below the name is 8 px from it.
    assert.deepEqual([declared('.topic h2:focus')['outline-offset'], declared('.chosen').gap, declared('.deep').padding], ['2px', '8px', '0 8px 4px']);
    const narrower = sheet.split('\n@media (max-width: 1023px) {')[1].split('\n}')[0];
    assert.equal(declared(':root:has([data-room]) main', narrower)['padding-bottom'], 'calc(45vh - var(--above) + 48px)', 'the page goes on until its last item is above the sheet');
    assert.equal(declared('.couplings').display, undefined, 'in a grid of one column it would stay in its own row');
});

test('a table that moves in a box is 840 px wide at most, as any other', () => {
    assert.equal(declared('.cut')['max-width'], '840px');
    // Its cells have less space beside them than those of the others, for its columns to fit.
    const medium = sheet.split('\n@media (min-width: 768px) {')[1].split('\n}')[0];
    for (const cell of ['.wide thead th', '.wide tbody th']) assert.equal(declared(cell, medium).padding, `${BESIDE_A_CELL}px`);
});

test('what is wider than its place moves or breaks there, and the page never moves sideways', () => {
    // An element of a grid is as wide as its content when nothing says that it may be less, and the page with it.
    for (const inGrid of ['.page > *', '.columns > *', '.halves > *', '.ways li', 'section > *', '.report > *', '.code > *']) assert.equal(declared(inGrid)['min-width'], '0', inGrid);
    assert.equal(declared('.wide')['overflow-x'], 'auto');
    const { 'max-width': widest, 'white-space': breaks } = declared('.wide .part', narrow);
    assert.deepEqual([widest, breaks], ['100%', 'normal']);

    for (const [view, value] of [['overview', ''], ['directory', 'internal'], ['package', 'internal/store'], ['issues', ''], ['issue', 'worst'], ['start', ''], ['search', 'store'], ['none', '']]) {
        const { content } = pageOf(shop(), { view, value });
        el('main', null, content);
        for (const screen of [320, 390, 600, 768]) assert.deepEqual(tooWide(content, screen), [], `${view} at ${screen} px`);
    }
});
