import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { all, browserAt, links, rows, text } from './dom.mjs';
import { ownLooksAt, ownLooksIn } from './looks.mjs';
import { tooWide } from './room.mjs';
import { shop } from './shop.mjs';
import { el } from '../pages/js/dom.mjs';
import { addressOf, routeOf } from '../pages/js/route.mjs';
import { pageOf } from '../pages/js/views.mjs';

const plain = words => [{ text: words }];
const section = (level, title, address, ...blocks) => ({ level, title, address, blocks });
const table = (header, rowsOfIt, numbers) => ({ kind: 'table', header, rows: rowsOfIt.map(row => row.map(plain)), numbers });

const reportOfShop = (changes = {}) => ({
    schema_version: 1, title: 'Coupling Analysis Report', blocks: [{ kind: 'paragraph', text: [{ text: 'Project', bold: true }, { text: ': ' }, { text: 'example.com/shop', code: true }] }],
    sections: [
        section(2, 'Executive Summary', 'executive-summary', { kind: 'paragraph', text: plain('It is at internal/order/order.go:48.') }, table(['Metric', 'Value'], [['Files', '3']], [1])),
        section(2, '🔧 Priorities', 'priorities', { kind: 'quote', text: plain('Look into it.') }),
        section(3, 'To Review', 'to-review', { kind: 'list', items: [{ text: [{ text: '1. ', bold: true }, { text: './a', bold: true, code: true }, { text: ' is so.' }], items: [{ text: plain('Because.') }] }, { text: plain('Second.') }] }),
        section(3, 'Later', 'later'),
        section(2, 'Worst', 'worst', table(['Source', 'Score', 'Reference'], [['./a', '0.00', 'at a.go:3'], ['./b', '0.50', 'at b.go:4']], [1])),
    ],
    ...changes,
});
const pageAt = (told, open) => pageOf(shop(), { view: 'report', value: '' }, open, undefined, { told });
const byClass = (node, tag, name) => all(node, tag).filter(each => each.attributes.class === name);
const loaded = async hash => {
    const browser = await browserAt(hash, shop());
    browser.givesLines(() => reportOfShop());
    return browser;
};

test('an address leads to the report and to a section of it, and back', () => {
    for (const [part, address] of [['', '#/report/'], ['worst', '#/report/?worst']]) {
        assert.equal(addressOf('report', '', part), address);
        assert.deepEqual(routeOf(address), { view: 'report', value: '', section: part });
    }
    assert.equal(routeOf('#/report').view, 'report');
    assert.ok(links(pageOf(shop(), { view: 'overview', value: '' }).content).includes('Read the whole report -> #/report/'));
});

test('the table of contents leads to each section, those of the third level below theirs', () => {
    const page = pageAt(reportOfShop());
    const [contents] = byClass(page.content, 'nav', 'contents');
    assert.deepEqual(links(contents), ['Executive Summary -> #/report/?executive-summary', '🔧 Priorities -> #/report/?priorities',
        'To Review -> #/report/?to-review', 'Later -> #/report/?later', 'Worst -> #/report/?worst']);
    const top = all(contents, 'ul')[0].children;
    assert.deepEqual(top.map(item => links(item).length), [1, 3, 1]);
    for (const { address, title } of reportOfShop().sections) {
        const heading = [...all(page.content, 'h2'), ...all(page.content, 'h3')].find(each => each.attributes.id === address);
        assert.equal(text(heading), title);
    }
});

test('each section leads back to the table of contents, but for a title with nothing below it', () => {
    const page = pageAt(reportOfShop());
    const sections = all(page.content, 'section');
    assert.equal(sections.length, 5);
    const back = ['Back to the contents -> #/report/?contents'];
    assert.deepEqual(sections.map(links), [back, back, back, [], back]);
    assert.equal(all(page.content, 'h2')[0].attributes.id, 'contents');
});

test('each block is drawn as what it is, with its words', () => {
    const page = pageAt(reportOfShop());
    assert.equal(page.title, 'Coupling Analysis Report · example.com/shop · golang-coupling');
    assert.equal(text(all(page.content, 'h1')[0]), 'Coupling Analysis Report');
    assert.match(text(all(page.content, 'header')[0]), /Project : example\.com\/shop/);
    assert.equal(text(all(page.content, 'blockquote')[0]), 'Look into it.');
    const [list] = byClass(page.content, 'ul', 'points');
    assert.equal(list.children.length, 2);
    assert.equal(list.children[0].textContent, '1. ./a is so.Because.');
    assert.equal(all(list, 'strong').length, 1, 'what is bold is one part, with the code in it');
    assert.equal(all(all(list, 'strong')[0], 'code')[0].textContent, './a');
    const worst = all(page.content, 'table')[1];
    assert.deepEqual(rows(worst), ['Source | Score | Reference', './a | 0.00 | at a.go:3', './b | 0.50 | at b.go:4']);
    assert.deepEqual(all(worst, 'td').slice(0, 2).map(cell => [cell.attributes['data-label'], cell.attributes.class]), [['Score', 'number'], ['Reference', undefined]]);
    assert.equal(all(worst, 'th').filter(cell => cell.attributes.scope === 'row').length, 2);
});

test('a wide table moves in a box of its own, which the keyboard reaches and which has a name', () => {
    const boxes = byClass(pageAt(reportOfShop()).content, 'div', 'wide');
    assert.deepEqual(boxes.map(box => [box.attributes.tabindex, box.attributes['aria-labelledby'], box.attributes['aria-describedby']]), [['0', 'executive-summary', 'executive-summary-list-1-cut'], ['0', 'worst', 'worst-list-0-cut']]);
});

test('a name that has HTML in it is a text', () => {
    const odd = '<img src=x onerror=alert(1)>';
    const told = reportOfShop({ title: odd, sections: [section(2, odd, 'odd', { kind: 'paragraph', text: [{ text: `./${odd}`, code: true }, { text: odd, bold: true }] },
        { kind: 'list', items: [{ text: plain(odd) }] }, table([odd, 'b'], [[odd, odd]]))] });
    const page = pageAt(told).content;
    assert.deepEqual(all(page, 'img'), []);
    assert.equal(all(page, 'section')[0].textContent.split(odd).length - 1, 7);
});

test('a long list and a long table show their start, and the button that opens one leaves the focus where the rest begins', async () => {
    const names = Array.from({ length: 30 }, (_, i) => `row ${i}`);
    const told = reportOfShop({ sections: [section(2, 'Long', 'long', { kind: 'list', items: names.map(name => ({ text: plain(name), items: [{ text: plain('below') }] })) }, table(['Name', 'Is'], names.map(name => [name, 'x'])))] });
    const browser = await browserAt('#/', shop());
    browser.givesLines(() => told);
    await browser.follow('#/report/');
    const shown = tag => (tag === 'tr' ? all(document.getElementById('content'), 'tbody')[0] : byClass(document.getElementById('content'), 'ul', 'points')[0]).children.length;
    assert.deepEqual([shown('li'), shown('tr')], [20, 20]);
    await browser.press('Show all 30');
    assert.deepEqual([shown('li'), shown('tr')], [30, 20]);
    assert.equal(browser.focus, 'row 20 below');
    await browser.press('Show all 30');
    assert.deepEqual([shown('li'), shown('tr')], [30, 30]);
    assert.equal(browser.focus, 'row 20 x');
});

test('the report is asked for when its view opens, and only once', async () => {
    const browser = await loaded('#/');
    assert.deepEqual(browser.asked, []);
    await browser.follow('#/report/');
    assert.deepEqual(browser.asked, ['/api/report']);
    assert.match(browser.text, /Coupling Analysis Report/);
    assert.equal(browser.focus, 'Coupling Analysis Report');
    await browser.follow('#/report/?worst');
    assert.equal(browser.focused, 'worst');
    assert.equal(browser.shownFrom, 'worst');
    await browser.back();
    await browser.back();
    await browser.follow('#/report/');
    assert.deepEqual(browser.asked, ['/api/report']);
});

test('an address with a name after the one of the report is of no page, and asks for no report', async () => {
    const browser = await browserAt('#/report/x', shop());
    assert.match(browser.text, /There is no such page/);
    assert.deepEqual(browser.asked, []);
});

test('the wait for the report is seen and heard', async () => {
    const browser = await loaded('#/');
    const answer = browser.slow();
    await browser.follow('#/report/');
    assert.match(browser.text, /Report Loading the report…$/);
    assert.equal(browser.said, 'Loading the report…');
    answer();
    await browser.settle();
    await browser.settle();
    assert.match(browser.text, /Coupling Analysis Report/);
    assert.equal(browser.said, '');
});

test('the address of a section that was kept shows it once the report arrives', async () => {
    const browser = await browserAt('#/report/?worst', shop());
    browser.givesLines(() => reportOfShop());
    assert.match(browser.text, /The report could not be loaded\./, 'nothing was there to give it');
    await browser.press('Try again');
    await browser.settle();
    assert.equal(browser.shownFrom, 'worst');
    assert.equal(browser.focused, 'worst');
});

test('the way back to the report finds the place that was left, also when the report arrives only then', async () => {
    const browser = await loaded('#/');
    const answer = browser.slow();
    await browser.follow('#/report/');
    await browser.scrollTo(700);
    await browser.follow('#/');
    await browser.back();
    await browser.scrollTo(0); // as a page that is short yet leaves it
    answer();
    for (let i = 0; i < 4; i += 1) await browser.settle();
    assert.equal(browser.scroll, 700);
    assert.match(browser.text, /Coupling Analysis Report/);
    assert.deepEqual(browser.asked, ['/api/report']);
});

test('a report that arrives when another page is shown is not put in it', async () => {
    const browser = await loaded('#/');
    const answer = browser.slow();
    await browser.follow('#/report/');
    await browser.back();
    answer();
    for (let i = 0; i < 4; i += 1) await browser.settle();
    assert.doesNotMatch(browser.text, /Coupling Analysis Report/);
    await browser.follow('#/report/');
    assert.match(browser.text, /Coupling Analysis Report/);
    assert.deepEqual(browser.asked, ['/api/report']);
});

test('a report that does not arrive is told with what to do, and each try answers in other words', async () => {
    const browser = await browserAt('#/', shop());
    browser.givesLines(() => new Error('Failed to fetch'));
    await browser.follow('#/report/');
    assert.match(browser.text, /The report could not be loaded\. The command that serves this panel may have ended \(Failed to fetch\)\. Start it again, then try again: golang-coupling --web Try again$/);
    assert.equal(browser.said, 'The report could not be loaded.');
    browser.givesLines(() => ({ status: 500, text: '' }));
    await browser.press('Try again');
    assert.match(browser.text, /The report still could not be loaded, after 2 tries\. .*it answered 500/);
    assert.equal(browser.said, 'The report still could not be loaded, after 2 tries.');
    assert.equal(browser.focus, 'Try again');

    browser.givesLines(() => reportOfShop());
    const answer = browser.slow();
    await browser.press('Try again');
    assert.equal(browser.focus, 'Trying…');
    assert.equal(browser.said, 'Loading the report…');
    answer();
    await browser.settle();
    await browser.settle();
    assert.equal(browser.focus, 'Coupling Analysis Report');
    assert.deepEqual(browser.asked, ['/api/report', '/api/report', '/api/report']);
});

// The contents are a box from 16 to 116 px of the window, with an entry in each 40 px of what is in it.
const layContents = browser => browser.lays(node => {
    const box = browser.element('.contents');
    if (node === box) return { top: 16, bottom: 116 };
    const i = box ? box.querySelectorAll('a').indexOf(node) : -1;
    return i < 0 ? {} : { top: 16 + i * 40 - box.scrollTop, bottom: 56 + i * 40 - box.scrollTop };
});

test('the contents stay where they were when a section is chosen in them, and are there again on the way back', async () => {
    const browser = await loaded('#/');
    layContents(browser);
    await browser.follow('#/report/');
    await browser.scrollBox(browser.element('.contents'), 110);
    await browser.follow('#/report/?worst');
    assert.equal(browser.element('.contents').scrollTop, 110);
    await browser.scrollBox(browser.element('.contents'), 120);
    await browser.follow('#/');
    await browser.back();
    assert.equal(browser.element('.contents').scrollTop, 120, 'left by a link of another page');
    await browser.scrollBox(browser.element('.contents'), 115);
    await browser.back();
    assert.equal(browser.element('.contents').scrollTop, 110);
    assert.equal(browser.focus, 'Worst');
});

test('a link of the contents that has the focus again is in sight, whatever became of the window', async () => {
    const browser = await loaded('#/report/');
    layContents(browser);
    await browser.press('Try again');
    await browser.settle();
    await browser.follow('#/report/?worst');
    await browser.back();
    assert.equal(browser.focus, 'Worst');
    assert.equal(browser.element('.contents').scrollTop, 100);
});

test('a section that is opened by its address has its entry in sight in the contents', async () => {
    const browser = await browserAt('#/report/?worst', shop());
    layContents(browser);
    browser.givesLines(() => reportOfShop());
    await browser.press('Try again');
    await browser.settle();
    assert.equal(browser.focused, 'worst');
    assert.equal(browser.element('.contents').scrollTop, 100);
});

test('a path in a table breaks only when it is long, and then in a column with a least width', () => {
    const long = './pkg/registry/apps/alerting/notifications';
    const cells = [[{ text: './pkg/chart/v2/util', code: true }], [{ text: long, code: true }], [{ text: 'VariableWrite of ' }, { text: 'Env', code: true }, { text: ' at cmd/helm/helm.go:36' }],
        [{ text: 'VariableWrite at pkg/registry/apps/register.go:260' }]];
    const told = reportOfShop({ sections: [section(2, 'Worst', 'worst', { kind: 'table', header: ['a', 'b', 'c', 'd'], rows: [cells] })] });
    const [row] = all(all(pageAt(told).content, 'tbody')[0], 'tr');
    assert.deepEqual(row.children.map(cell => [byClass(cell, 'span', 'path').length, all(cell, 'wbr').length]), [[0, 0], [1, 5], [0, 0], [1, 3]]);
    assert.deepEqual(row.children.map(cell => cell.textContent), ['./pkg/chart/v2/util', long, 'VariableWrite of Env at cmd/helm/helm.go:36', 'VariableWrite at pkg/registry/apps/register.go:260']);
    assert.deepEqual(byClass(row.children[0], 'span', 'part').map(text), ['./pkg/chart/v2/util']);
});

test('a path of 21 letters is a long one, as the least width has room for 20', () => {
    const cells = [[{ text: './a/2345678901234567', code: true }], [{ text: './a/23456789012345678', code: true }]];
    const told = reportOfShop({ sections: [section(2, 'Worst', 'worst', { kind: 'table', header: ['a', 'b'], rows: [cells] })] });
    const [row] = all(pageAt(told).content, 'tbody')[0].children;
    assert.deepEqual(row.children.map(cell => byClass(cell, 'span', 'path').length), [0, 1]);
});

test('a table with one column of paths has no least width for it, and its paths break after each directory', () => {
    const cells = [[{ text: './pkg/kube', code: true }], [{ text: '3' }], [{ text: 'Unknown' }]];
    const told = reportOfShop({ sections: [section(2, 'Packages', 'packages', { kind: 'table', header: ['a', 'b', 'c'], rows: [cells, [[{ text: './pkg/registry/apps/alerting', code: true }], cells[1], cells[2]]] })] });
    const [body] = all(pageAt(told).content, 'tbody');
    assert.equal(byClass(body, 'span', 'path').length, 0);
    assert.deepEqual(byClass(body.children[0], 'span', 'part').map(text), ['./', 'pkg/', 'kube']);
});

test('a table that is cut says on which side more is out of sight, to who sees it and to who does not, for as long as it is so', async () => {
    const browser = await loaded('#/');
    let width = 840;
    browser.lays(node => (node.attributes.class === 'wide' && node.attributes['aria-labelledby'] === 'worst' ? { scrollWidth: 1000, clientWidth: width } : {}));
    await browser.follow('#/report/');
    const cuts = () => document.getElementById('content').querySelectorAll('.cut').map(cut => [cut.attributes['data-more'] ?? null, text(cut.querySelector('.unseen'))]);
    const cutAt = () => cuts()[1];
    assert.deepEqual(cuts()[0], [null, '']);
    assert.deepEqual(cutAt(), ['right', 'More of this table is out of sight on the right.']);
    const box = document.getElementById('content').querySelectorAll('.wide')[1];
    await browser.scrollBox(box, 0, 80);
    assert.deepEqual(cutAt(), ['left right', 'More of this table is out of sight on the left and on the right.']);
    await browser.scrollBox(box, 0, 152);
    assert.deepEqual(cutAt(), ['left', 'More of this table is out of sight on the left.']);
    await browser.scrollBox(box, 0, 0);
    width = 992; // what is out of sight is the space beside the text of the last column
    browser.resize();
    assert.deepEqual(cutAt(), [null, '']);
    await browser.scrollBox(box, 0, 8);
    assert.deepEqual(cutAt(), [null, '']);
    width = 991;
    await browser.scrollBox(box, 0, 0);
    assert.deepEqual(cutAt()[0], 'right');
    width = 1000;
    browser.resize();
    assert.deepEqual(cutAt(), [null, '']);
});

test('the entry of the section that is read is marked in the contents, and stays in sight there', async () => {
    const browser = await loaded('#/');
    // The sections begin 200, 1200, 1300, 1400 and 2400 px from the start of a page of 2900, which moves 2100 at most.
    const starts = { 'executive-summary': 200, priorities: 1200, 'to-review': 1300, later: 1400, worst: 2400 };
    const contents = () => browser.element('.contents');
    browser.isHigh(2900);
    browser.lays(node => {
        const start = starts[node.attributes.id];
        if (start) return { top: start - scrollY, bottom: start + 26 - scrollY, reach: () => scrollTo(0, Math.min(start - 16, 2100)) };
        const i = contents()?.querySelectorAll('a').indexOf(node) ?? -1;
        if (node === contents()) return { top: 16, bottom: 116 };
        return i < 0 ? {} : { top: 16 + i * 40 - contents().scrollTop, bottom: 56 + i * 40 - contents().scrollTop };
    });
    const marked = () => all(contents(), 'a').filter(link => link.attributes['aria-current'] === 'location').map(text);
    await browser.follow('#/report/');
    assert.deepEqual(marked(), ['Executive Summary'], 'the first one is in sight, and none began above it');
    await browser.scrollTo(1100);
    assert.deepEqual(marked(), ['Executive Summary']);
    await browser.scrollTo(1290);
    assert.deepEqual(marked(), ['To Review']);
    assert.equal(contents().scrollTop, 20);
    await browser.follow('#/report/?priorities');
    assert.deepEqual(marked(), ['🔧 Priorities']);
    await browser.scrollTo(2100);
    assert.deepEqual(marked(), ['Worst'], 'the end of the page is the last section, whose title does not reach the top');
    starts.later = 2350;
    await browser.scrollTo(0);
    await browser.follow('#/report/?later');
    await browser.scrollTo(2100);
    assert.deepEqual(marked(), ['Later'], 'what was chosen, where the page can move no further');
    starts['executive-summary'] = 900;
    await browser.scrollTo(0);
    assert.deepEqual(marked(), [], 'what is above the first section, as the contents on a narrow screen');
});

test('the address of a section that the report does not have says so, seen and heard', async () => {
    const none = 'This report has no such section.';
    const browser = await loaded('#/');
    const answer = browser.slow();
    await browser.follow('#/report/');
    location.hash = '#/report/?nope';
    await browser.settle();
    assert.doesNotMatch(browser.text, /no such section/, 'nobody knows it before the report arrives');
    answer();
    for (let i = 0; i < 4; i += 1) await browser.settle();
    assert.match(text(browser.element('header')), new RegExp(`Coupling Analysis Report ${none}`));
    assert.equal(browser.said, none);
    assert.equal(browser.focus, 'Coupling Analysis Report');
    for (const id of ['query', 'content', 'worst-list-0']) { // what the page has under a name that is of no section
        location.hash = `#/report/?${id}`;
        await browser.settle();
        assert.equal(browser.said, none);
        assert.equal(browser.focus, 'Coupling Analysis Report');
    }
    for (const address of ['#/report/', '#/report/?worst', '#/report/?contents']) {
        location.hash = address;
        await browser.settle();
        assert.doesNotMatch(browser.text, /no such section/);
        assert.equal(browser.said, '');
    }
});

test('going forward to a section of the report leaves the focus where it was', async () => {
    const browser = await loaded('#/');
    await browser.follow('#/report/');
    await browser.follow('#/report/?worst');
    await browser.scrollTo(900);
    await browser.back();
    assert.equal(browser.focus, 'Worst', 'the entry of the contents');
    await browser.forward();
    assert.deepEqual([browser.focused, browser.scroll], ['worst', 900]);
    byClass(document.getElementById('content'), 'div', 'wide')[1].focus();
    await browser.back();
    await browser.forward();
    assert.equal(document.activeElement.attributes['aria-labelledby'], 'worst', 'the box of a table');
});

test('that the report has no such section is said once, and not again when a list of the page is opened', async () => {
    const browser = await browserAt('#/', shop());
    const long = { kind: 'list', items: Array.from({ length: 30 }, (_, i) => ({ text: plain(`row ${i}`) })) };
    browser.givesLines(() => reportOfShop({ sections: [section(2, 'Long', 'long', long, long)] }));
    location.hash = '#/report/?nope';
    for (let i = 0; i < 4; i += 1) await browser.settle();
    const times = () => browser.told.filter(each => each === 'This report has no such section.').length;
    assert.equal(times(), 1);
    await browser.press('Show all 30');
    await browser.press('Show all 30');
    assert.match(browser.text, /row 29.*row 29/);
    assert.match(browser.text, /no such section/);
    assert.equal(times(), 1);
    location.hash = '#/report/?nor-this';
    await browser.settle();
    assert.equal(times(), 2, 'another address');
});

// ---- What the report names ----

const code = (path, more) => ({ text: `./${path}`, code: true, package: path, ...more });
const issueOf = (words, id, more) => ({ text: words, issue: id, ...more });
const ARROW = { text: ' → ' };
const COUNTED = { text: 'New: 9 of 10 parameters', code: true, issue: 'hidden' };
const NAMED = [
    section(2, 'Priorities', 'priorities', ...[1, 2].flatMap(i => [
        { kind: 'paragraph', text: [{ text: `${i}. 🔴 `, bold: true }, code('cmd/shop', { bold: true }), { ...ARROW, bold: true }, code('internal/order', { bold: true })] },
        { kind: 'list', items: [{ text: [{ text: 'Issue', bold: true }, { text: ': Global Complexity - ' }, issueOf('It writes X at a.go:3', 'worst'), { text: ' (it is so in ./cmd/shop).' }] }, { text: [{ text: 'Why', bold: true }, { text: ': It is.' }] }] }])),
    section(2, 'Triage', 'triage', { kind: 'list', items: [{ text: [issueOf('Global Complexity', 'worst', { bold: true }), { text: ' ' }, code('cmd/shop'), ARROW, code('internal/order')] }, { text: [issueOf('Primitive Obsession', 'hidden', { bold: true }), { text: ' ' }, code('.', { text: '.' }), ARROW, { text: COUNTED.text, code: true }] }] }),
    section(3, 'Global Complexity (3 instances)', 'global-complexity', { kind: 'list', items: [
        { text: [{ text: '🔴 ' }, { text: 'Critical', bold: true }, { text: ' ' }, code('cmd/shop'), { text: ' — told above as ' }, issueOf('priority 1', 'worst')] },
        { text: [{ text: '⚪ ' }, { text: 'Low', bold: true }, { text: ' ' }, code('cmd/shop')], items: [{ text: [{ text: 'Issue', bold: true }, { text: ': ' }, issueOf('It writes Y at b.go:4', 'worst'), { text: ' (it is so).' }] }] },
        { text: [{ text: '⚪ ' }, { text: 'Low', bold: true }, { text: ' ' }, code('cmd/shop'), ARROW, COUNTED], items: [{ text: [{ text: 'Issue', bold: true }, { text: ': The function New has 10.' }] }] },
    ] }),
    section(3, 'Worst', 'worst', { kind: 'table', header: ['Source', 'Target', 'Score', 'Where'], numbers: [2],
        rows: [[[code('cmd/shop')], [code('internal/order')], plain('0.00'), [{ text: 'Limit', code: true }, { text: ' at cmd/shop/main.go:21' }]], [[{ text: './gone', code: true }], [code('internal/order/tax')], plain('0.50'), plain('x')]] }),
];
const without = value => JSON.parse(JSON.stringify(value, (key, each) => (['package', 'issue'].includes(key) ? undefined : each)));
const namesIn = node => links(node).filter(link => !link.includes('#/report/'));

test('what the server says that a word leads to is a link to its page, and nothing else is', () => {
    const page = pageAt(reportOfShop({ sections: NAMED })).content;
    const [shopOf, order] = ['./cmd/shop -> #/packages/cmd/shop', './internal/order -> #/packages/internal/order'];
    assert.deepEqual(all(page, 'section').map(namesIn), [
        [shopOf, order, 'It writes X at a.go:3 -> #/issue/worst', shopOf, order, 'It writes X at a.go:3 -> #/issue/worst'],
        ['Global Complexity -> #/issue/worst', shopOf, order, 'Primitive Obsession -> #/issue/hidden', '. -> #/packages/.'],
        [shopOf, 'priority 1 -> #/issue/worst', shopOf, 'It writes Y at b.go:4 -> #/issue/worst', shopOf, 'New: 9 of 10 parameters -> #/issue/hidden'],
        [shopOf, order, './internal/order/tax -> #/packages/internal/order/tax'],
    ]);
    // The same words are of packages of the panel, and with no word of the server they are only read.
    assert.deepEqual(all(pageAt(reportOfShop({ sections: without(NAMED) })).content, 'section').flatMap(namesIn), []);
});

test('a link adds no word to the report and changes none, and what is bold stays one part', () => {
    const [linked, plainOne] = [NAMED, without(NAMED)].map(sections => pageAt(reportOfShop({ sections })).content);
    assert.equal(linked.textContent, plainOne.textContent);
    const sentOf = texts => texts.map(({ text: words }) => words).join('');
    const items = NAMED.flatMap(({ blocks }) => blocks.flatMap(block => block.items ?? []));
    const [sent, drawn] = [items.map(({ text: own, items: below = [] }) => sentOf(own) + below.map(each => sentOf(each.text)).join('')),
        byClass(linked, 'div', 'text')[0].children.flatMap(each => all(each, 'ul')).filter(list => !list.parent.closest('ul')).flatMap(list => list.children)];
    assert.deepEqual(drawn.map(each => each.textContent), sent, 'letter for letter, with its spaces');
    for (const link of [...byClass(linked, 'a', 'named'), ...byClass(linked, 'a', 'told')]) {
        const { class: _, href, 'aria-labelledby': line, ...others } = link.attributes;
        assert.deepEqual(others, {}, 'nor has it a name of its own for who does not see it');
        if (line) assert.ok(href.startsWith('#/issue/') && link.closest('li').children[0].attributes.id === line, 'but that of its line');
    }
    const codeIn = page => all(page, 'code').map(each => each.textContent);
    assert.deepEqual(codeIn(linked), codeIn(plainOne).toSpliced(codeIn(plainOne).lastIndexOf(COUNTED.text), 1), 'but what was counted, which opens an issue');
    for (const tag of ['strong', 'li', 'td', 'th']) assert.deepEqual(all(linked, tag).map(each => each.textContent), all(plainOne, tag).map(each => each.textContent), tag);
});

test('a name of the report is as high as a row in its own place, and its table is as high as with none', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const [lists, tables] = ['ul', 'table'].map(tag => all(content, tag).flatMap(each => byClass(each, 'a', 'named')));
    assert.deepEqual([lists.length, tables.length], [10, 3]);
    for (const [width, row] of [[320, 44], [390, 44], [768, 36], [1280, 36]]) {
        const own = ownLooksAt(width);
        for (const link of lists) {
            assert.deepEqual([own(link, 'display'), own(link, 'min-width'), own(link, 'max-width'), own(link, 'padding'), own(link, 'line-height')], ['inline-block', `${row}px`, '100%', `calc((${row}px - 24px) / 2) 0`, '24px']);
        }
        for (const link of tables) {
            const cell = link.closest('td') ?? link.closest('th');
            assert.deepEqual([cell.attributes.class, own(cell, 'padding'), own(link, 'display'), own(link, 'padding')], width < 768
                ? ['of-names', '0', 'inline-block', `calc((${row}px - 24px) / 2) 0`] : ['of-names', '0 8px', 'block', `max(8px, (${row}px - 24px) / 2) 0`], 'in place of the 8 px of the cell');
        }
    }
    for (const screen of [320, 390, 600, 767]) assert.deepEqual(tooWide(content, screen), []);
});

const pixels = value => { // of a measure of the sheet, as "8px", "calc(44px - 16px)" or "calc((44px - 16px) / 2) 0"
    const [, row, less, half] = value.match(/^calc\(\(?(\d+)px - (\d+)px\)?( \/ 2)?\)/) ?? [];
    return row ? (row - less) / (half ? 2 : 1) : parseFloat(value);
};
const LINE = 24;
const LETTERS = 22; // how high a link in a sentence is by its letters alone, at the most of those of the systems

test('the lines of an issue are evenly apart and nearer to each other than to the next issue', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const [priorities, triage, category] = byClass(content, 'div', 'text')[0].children;
    const [[title, about, next]] = [priorities.children.slice(1)];
    const [[first, second]] = [all(triage, 'ul')[0].children];
    const inFull = all(category, 'ul')[0];
    assert.deepEqual([title, about, all(triage, 'ul')[0], inFull].map(each => each.attributes.class), ['names', 'points', 'points of-links', 'points of-links in-full']);
    for (const width of [320, 390, 768, 1280]) {
        const own = ownLooksAt(width);
        const row = width < 768 ? 44 : 36;
        const [told] = byClass(about, 'a', 'told');
        assert.equal(own(told, 'display'), undefined, 'a link in a sentence moves none of its lines');
        for (const each of [title, first, second, ...inFull.children]) assert.equal(own(each, 'line-height'), `${row}px`, 'also a line with no link');

        // From the middle of a line to the middle of the next, in one issue and between two.
        const GAP = 12; // of a section
        const toSentence = GAP + pixels(own(about, 'margin-top') ?? '0');
        const toNext = GAP + pixels(own(next, 'margin-top'));
        const [ofTitle, ofPriorities] = [Math.max(row, row / 2 + toSentence + LINE / 2), LINE / 2 + toNext + row / 2];
        assert.ok(ofPriorities > ofTitle, `${ofPriorities} between two priorities and ${ofTitle} in one at ${width} px`);

        const between = pixels(own(second, 'margin-top'));
        assert.ok(between >= 8, `${row + between} between two issues and ${row} in one at ${width} px`);
        const [, issue, after] = inFull.children;
        const below = all(issue, 'ul')[0];
        const [inIssue, toAfter] = [Math.max(row, row / 2 + pixels(own(below, 'margin-top')) + LINE / 2), LINE / 2 + pixels(own(after, 'margin-top')) + row / 2];
        assert.ok(toAfter >= inIssue + 4 && own(below, 'line-height') === `${LINE}px`, `${toAfter} between two issues told in full and ${inIssue} in one at ${width} px`);
    }
});

// The sheet as it is under a finger on a screen that is not narrow, where a row is 44 px high too.
const ROWS = [[320, 44, 'any'], [390, 44, 'any'], [1280, 44, 'coarse'], [1280, 36, 'fine']];
const underFinger = (value, row) => value.replace('36px -', `${row}px -`);

test('a touch that is nearer to what is told of an issue than to the names above it does not open what they name', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const [, issue, after] = content.querySelector('.in-full').children;
    const [[link], [below]] = [byClass(issue, 'a', 'named'), all(issue, 'ul')];
    for (const [width, row, pointer] of ROWS.filter(([, high]) => high === 44)) {
        const own = (node, name) => pixels(underFinger(ownLooksAt(width)(node, name), row));
        const beneath = own(link, 'padding'); // of the target, below its line
        const between = beneath + own(below, 'margin-top');
        assert.ok(beneath <= between / 2, `${beneath} of the ${between} px between the two lines at ${width} px, ${pointer} pointer`);
        const toNext = own(after, 'margin-top') + beneath;
        assert.ok(toNext >= between + 8, `${toNext} px to the next issue`);
    }
});

test('an issue whose count takes two lines is as far from the next one as any other', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const count = byClass(content, 'span', 'after-arrow').map(each => each.children[1]).find(each => each.tag === 'code');
    assert.match(text(count), /parameters/);
    const list = count.closest('ul');
    // The lines of a count are of code of 14 px and 17 px apart, the first on the line of the arrow; code goes 5 px below its line with its
    // border, and a line of names 16 px, or 12 where a row is 36 px high.
    const [PITCH, BELOW] = [17, 5];
    for (const [width, row] of [[320, 44], [390, 44], [768, 36], [1280, 36]]) {
        const own = ownLooksAt(width);
        const under = row === 44 ? 16 : 12;
        const space = pixels(own(count, 'margin-bottom') ?? '0');
        assert.ok(BELOW + space <= under, 'one line is where it was');
        const between = pixels(own(list.children[1], 'margin-top'));
        const toNext = Math.max(under, PITCH + BELOW + space) - under + row + between - PITCH; // from the last line of the count
        assert.ok(toNext >= row + 8 || row === 36 && toNext >= row + 2, `${toNext} px to the next issue, and ${row} between two lines of one, at ${width} px`);
    }
});

test('an issue of a list with a line for each has its line as its name for a reader of screens, also where the kinds are the same', async () => {
    const kind = i => issueOf('Global Complexity', `issue-${i}`, { bold: true });
    const triage = Array.from({ length: 30 }, (_, i) => ({ text: [kind(i), { text: ' ' }, code(`a/part${i}`), ...(i % 3 ? [ARROW, code('internal/order')] : [])] }));
    const told = reportOfShop({ sections: [...NAMED, section(3, 'Structural', 'structural', { kind: 'list', items: triage }), section(3, 'Later', 'later', { kind: 'list', items: triage.slice(0, 2) })] });
    const browser = await browserAt('#/', shop());
    browser.givesLines(() => told);
    await browser.follow('#/report/');
    await browser.press('Show all 30');
    const byId = name => browser.element('.text').querySelectorAll('*').filter(({ attributes }) => attributes.id === name);
    const listOf = title => byId(title)[0].parent.querySelector('.of-links');
    const issuesIn = list => list.querySelectorAll('a').filter(({ attributes }) => attributes.href.startsWith('#/issue/'));
    const nameOf = link => {
        const { 'aria-labelledby': line } = link.attributes;
        if (!line) return text(link);
        assert.equal(byId(line).length, 1, `${line} is one line`);
        return byId(line)[0].textContent;
    };
    const names = issuesIn(listOf('structural')).map(nameOf);
    assert.deepEqual(names.slice(0, 2), ['Global Complexity ./a/part0', 'Global Complexity ./a/part1 → ./internal/order']);
    assert.equal(new Set(names).size, 30);
    assert.deepEqual(issuesIn(listOf('later')).map(nameOf), names.slice(0, 2), 'each list has lines of its own');
    assert.deepEqual(issuesIn(listOf('global-complexity')).map(nameOf), ['🔴 Critical ./cmd/shop — told above as priority 1', 'It writes Y at b.go:4', '⚪ Low ./cmd/shop → New: 9 of 10 parameters'], 'what is told below a line is no part of it');
    assert.deepEqual(names, triage.map(({ text: parts }) => parts.map(each => each.text).join('')), 'which are those of the command, letter for letter');
});

test('on a narrow screen two links of one line are more than 8 px apart', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const [kind] = byClass(byClass(content, 'div', 'text')[0].children[1], 'a', 'named');
    assert.equal(text(kind), 'Global Complexity');
    assert.deepEqual([320, 390, 767, 768].map(width => ownLooksAt(width)(kind, 'margin-right')), ['8px', '8px', '8px', undefined]);
});

test('two links of one line are as far apart under a finger, on a screen of any width', () => {
    const sheet = readFileSync(new URL('../pages/css/panel.css', import.meta.url), 'utf8');
    const [rules] = sheet.split('@media (max-width: 767px), (pointer: coarse) {')[1].split(/\n\}/);
    assert.match(rules, /--row: 44px/);
    assert.match(rules, /\.points strong \.named \{ margin-right: 8px; \}/);
});

test('a link in a sentence is as high as its lines, and its ring is around its words in each of them', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const told = byClass(content, 'a', 'told');
    assert.equal(told.length, 3);
    for (const width of [390, 500, 768, 1280]) {
        const [own, byKeyboard, byPointer] = [ownLooksAt(width), ownLooksIn(':focus-visible', width), ownLooksIn(':focus:not(:focus-visible)', width)];
        for (const link of told) {
            const [above, beside] = own(link, 'padding').split(' ').map(parseFloat);
            const high = LETTERS + 2 * above;
            assert.ok(high <= LINE, `${high} px of ring on lines of ${LINE} px: the edge of one is over no other line at ${width} px`);
            assert.deepEqual([own(link, 'box-decoration-break'), own(link, 'margin')], ['clone', `0 -${beside}px`], 'around each line, and no letter moves');
            link.attributes['data-returned'] = '';
            for (const ring of [byKeyboard, byPointer]) assert.deepEqual([ring(link, 'outline'), ring(link, 'box-shadow')], ['none', 'inset 0 0 0 2px var(--link)'], 'inside that box');
        }
    }
});

test('no two targets of a section overlap, whatever its last line has', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const ofSection = 12; // between two parts of a section
    for (const width of [390, 500, 768, 1280]) {
        const own = ownLooksAt(width);
        const above = pixels(own(byClass(content, 'a', 'told')[0], 'padding')) + (LETTERS - LINE) / 2; // what a link on the last line has below it
        const back = byClass(content, 'p', 'back')[0];
        const size = pixels(own(back, 'font-size'));
        const below = pixels(own(all(back, 'a')[0], 'padding')) + (LETTERS * size / 16 - 1.5 * size) / 2;
        const between = ofSection + pixels(own(back, 'margin-top') ?? '0');
        assert.equal(between, 24);
        assert.ok(above + below < between, `${above + below} px of targets in ${between} px at ${width} px`);
    }
});

test('what was counted opens its issue with no border around it, which is the look of a package', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    const links = [...byClass(content, 'a', 'named'), ...byClass(content, 'a', 'told')];
    assert.deepEqual(new Set(links.map(link => [link.attributes.href.split('/')[1], all(link, 'code').length].join())), new Set(['packages,1', 'issue,0']));
});

test('an arrow stays with the name after it, wherever the line breaks', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const arrows = byClass(content, 'span', 'after-arrow');
    assert.deepEqual(arrows.map(text), ['→ ./internal/order', '→ ./internal/order', '→ ./internal/order', '→ New: 9 of 10 parameters', '→ New: 9 of 10 parameters']);
    assert.equal(content.textContent.split('→').length - 1, arrows.length, 'none is alone');
    for (const width of [390, 1280]) {
        const own = ownLooksAt(width);
        assert.deepEqual(arrows.map(each => [own(each, 'display'), own(each, 'max-width'), own(each.children[0], 'flex')]), arrows.map(() => ['inline-flex', '100%', 'none']));
    }
});

test('each name in a row of a table answers in its own box and has the ring around it, in the first column as in the others', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const links = byClass(all(content, 'table')[0], 'a', 'named');
    assert.deepEqual(links.map(link => (link.closest('th') ? 'th' : 'td')), ['th', 'td', 'td']);
    for (const width of [390, 1280]) {
        const [own, after, focused, afterFocused] = [ownLooksAt(width), ownLooksIn('::after', width), ownLooksIn(':focus-visible', width), ownLooksIn(':focus-visible::after', width)];
        for (const link of links) {
            assert.equal(after(link, 'content') ?? 'none', 'none', 'nothing over the cell answers for it');
            assert.deepEqual([focused(link, 'outline'), focused(link, 'outline-offset')], ['2px solid var(--link)', '-2px']);
            assert.equal(own(link, 'display'), width < 768 ? 'inline-block' : 'block');
        }
        assert.equal(afterFocused(links[1], 'outline'), undefined);
    }
});

test('a table that was moved in its box is there again on the way back, and when more of its rows are shown', async () => {
    const rowsOf = Array.from({ length: 30 }, (_, i) => [[code('cmd/shop')], [code('internal/order')], plain(`row ${i}`)]);
    const told = reportOfShop({ sections: [section(2, 'Worst', 'worst', { kind: 'table', header: ['Source', 'Target', 'Where'], rows: rowsOf })] });
    const answer = address => (address === '/api/report' ? told : new Error('no lines'));
    const browser = await browserAt('#/', shop());
    browser.lays(node => (node.attributes.class === 'wide' ? { scrollWidth: 1000, clientWidth: 794 } : {}));
    browser.givesLines(answer);
    await browser.follow('#/report/');
    const place = () => [browser.element('.wide').scrollLeft, browser.element('.cut').attributes['data-more'], browser.scroll];
    await browser.scrollTo(900);
    assert.deepEqual(place(), [0, 'right', 900]);
    await browser.scrollBox(browser.element('.wide'), 0, 206);
    assert.deepEqual(place(), [206, 'left', 900]);
    await browser.touch(browser.element('table').querySelectorAll('a')[3]);
    assert.equal(browser.hash, '#/packages/internal/order');
    await browser.back();
    assert.deepEqual([...place(), browser.focus], [206, 'left', 900, './internal/order']);
    await browser.press('Show all 30');
    assert.deepEqual(place(), [206, 'left', 900], 'the rows that were asked for are read where the others were');
    await browser.scrollBox(browser.element('.wide'), 0, 100);
    await browser.touch(browser.element('table').querySelectorAll('a')[1]);
    await browser.reload();
    await browser.back();
    assert.deepEqual(place(), [100, 'left right', 900], 'also when the report arrives only then');
    await browser.follow('#/');
    await browser.follow('#/report/');
    assert.deepEqual(place(), [0, 'right', 0], 'a report that is opened anew is at its start');
});

test('a table is where the person left it on the way back, also when the keyboard was used or the page loaded again in between', async () => {
    const cells = [8, 180, 760]; // from the start of the table
    const told = reportOfShop({ sections: [section(2, 'Worst', 'worst', { kind: 'table', header: ['A', 'B', 'C'], rows: [[[code('cmd/shop')], [code('internal/order')], [code('internal/order/tax')]]] })] });
    const browser = await browserAt('#/', shop());
    browser.givesLines(address => (address === '/api/report' ? told : new Error('no lines')));
    const wide = () => browser.element('.wide');
    browser.lays(node => {
        if (!wide()) return {};
        if (node === wide()) return { left: 0, right: 790, scrollWidth: 1000, clientWidth: 790 };
        const at = wide().querySelectorAll('a').indexOf(node);
        return at < 0 ? {} : { left: cells[at] - wide().scrollLeft, right: cells[at] + 128 - wide().scrollLeft };
    });
    await browser.follow('#/report/');
    const links = () => wide().querySelectorAll('a');
    for (const [from, at] of [[206, 1], [60, 0], [206, 2]]) {
        for (const between of [() => {}, () => browser.key('Tab'), () => browser.reload()]) {
            await browser.scrollBox(wide(), 0, from);
            await browser.touch(links()[at]);
            await between();
            document.isByKeyboard = true; // a browser shows the focus after a key, and after the page was loaded again
            await browser.back();
            assert.deepEqual([wide().scrollLeft, history.state.tables, document.activeElement === links()[at]], [from, { 'worst-list-0': from }, true]);
            document.isByKeyboard = false;
        }
    }
    await browser.scrollBox(wide(), 0, 206);
    await browser.tabTo(links()[1]);
    assert.equal(wide().scrollLeft, 156, 'and a link that the person goes to by the keyboard still comes into sight');
});

test('a link of a table that gets the focus by the keyboard is brought whole in sight, clear of the shade', async () => {
    const [box, link] = [{ left: 0, right: 790 }, { width: 128 }];
    const cells = [8, 200, 760]; // from the start of the table
    const told = reportOfShop({ sections: [section(2, 'Worst', 'worst', { kind: 'table', header: ['A', 'B', 'C'], rows: [[[code('cmd/shop')], [code('internal/order')], [code('internal/order/tax')]]] })] });
    const browser = await browserAt('#/', shop());
    browser.givesLines(() => told);
    await browser.follow('#/report/');
    const wide = () => browser.element('.wide');
    browser.lays(node => {
        if (node === wide()) return { ...box, scrollWidth: 1000, clientWidth: 790 };
        const at = wide().querySelectorAll('a').indexOf(node);
        return at < 0 ? {} : { left: cells[at] - wide().scrollLeft, right: cells[at] + link.width - wide().scrollLeft };
    });
    const links = () => wide().querySelectorAll('a');
    const scrolls = [];
    for (const [from, at] of [[133, 0], [133, 1], [190, 1], [0, 2], [133, 2]]) {
        await browser.scrollBox(wide(), 0, from);
        await browser.tabTo(links()[at]);
        scrolls.push(wide().scrollLeft);
    }
    assert.deepEqual(scrolls, [0, 133, 176, 122, 133], 'and one that is in sight moves nothing');
    await browser.scrollBox(wide(), 0, 133);
    links()[0].focus();
    assert.equal(wide().scrollLeft, 133, 'nor does what a pointer presses');
});

test('beside the text, the way to the contents puts their title in sight and leaves the page where it is, from every section', async () => {
    for (const [width, isBeside] of [[1280, true], [1024, true], [1023, false], [390, false]]) {
        const browser = await browserAt('#/', shop());
        browser.givesLines(() => reportOfShop({ sections: NAMED }));
        await browser.turnTo(width);
        await browser.follow('#/report/');
        const column = () => browser.element('.contents');
        browser.lays(node => { // each entry is 200 px high, in a column of 300
            const at = column()?.querySelectorAll('a').indexOf(node) ?? -1;
            if (node === column()) return { top: 16, bottom: 316 };
            if (at >= 0) return { top: 56 + at * 200 - column().scrollTop, bottom: 256 + at * 200 - column().scrollTop };
            const place = NAMED.findIndex(({ address }) => address === node.attributes?.id);
            return place < 0 ? {} : { top: place * 1000 - scrollY, bottom: place * 1000 + 26 - scrollY };
        });
        browser.isHigh(9000);
        for (let i = 0; i < NAMED.length; i++) {
            await browser.scrollTo(i * 1000 + 100);
            if (isBeside && i > 1) assert.ok(column().scrollTop > 0, 'the entry of what is read is in sight');
            document.shownFrom = '';
            await browser.touch(byClass(document.getElementById('content'), 'p', 'back')[i].children[0]);
            assert.equal(browser.focus, 'Contents');
            if (isBeside) assert.deepEqual([column().scrollTop, browser.scroll, document.shownFrom], [0, i * 1000 + 100, ''], `from ${NAMED[i].title} at ${width} px`);
            else assert.equal(document.shownFrom, 'contents', 'above the text, the page goes to them');
        }
    }
});

test('the contents beside the text stay whole on the screen to the end of the page, with room for the ring of their title', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    const main = el('main', null, content);
    const [contents] = byClass(content, 'nav', 'contents');
    const title = all(contents, 'h2')[0];
    const own = ownLooksAt(1280);
    const less = Number(own(contents, 'max-height').match(/^calc\(100vh - (\d+)px - 0px\)$/)[1]);
    const below = parseFloat(own(main, 'padding').split(' ')[2]);
    assert.ok(less >= parseFloat(own(contents, 'top').slice('calc('.length)) + below, 'or the end of the page would push their start off the screen');
    assert.equal(ownLooksIn(':focus', 1280)(title, 'outline-offset'), '-2px', 'the box that moves cuts what is out of it');
    assert.ok(own(title, 'padding').split(' ').every(each => parseFloat(each) >= 4), 'and the ring is over no letter');
});

test('at every width a list ends with the way to the contents', () => {
    const { content } = pageAt(reportOfShop({ sections: NAMED }));
    el('main', null, content);
    const back = byClass(content, 'p', 'back');
    assert.equal(back.length, NAMED.length);
    for (const width of [320, 768, 1024, 1280]) assert.deepEqual(back.map(each => ownLooksAt(width)(each, 'display')), back.map(() => undefined));
});

test('the way back shows which link it returns to, also to who pressed it', async () => {
    const browser = await browserAt('#/', shop());
    browser.givesLines(address => (address === '/api/report' ? reportOfShop({ sections: NAMED }) : new Error('no lines')));
    await browser.follow('#/report/');
    const returned = () => browser.element('.page').querySelectorAll('a').filter(link => link.attributes['data-returned'] !== undefined);
    const link = browser.element('table').querySelectorAll('a')[1];
    await browser.touch(link);
    assert.deepEqual(returned(), []);
    await browser.back();
    assert.deepEqual(returned(), [document.activeElement]);
    assert.equal(browser.focus, './internal/order');
    const shown = ownLooksIn(':focus:not(:focus-visible)', 1280);
    assert.equal(shown(document.activeElement, 'outline'), '2px solid var(--link)');
});

test('from the worst coupling of the report a person opens the page of one of its packages, and comes back to it', async () => {
    const browser = await browserAt('#/', shop());
    browser.givesLines(address => (address === '/api/report' ? reportOfShop({ sections: NAMED }) : new Error('no lines')));
    await browser.follow('#/report/');
    await browser.follow('#/report/?worst');
    await browser.scrollTo(900);
    const link = browser.element('table').querySelectorAll('a')[1];
    await browser.touch(link);
    assert.equal(browser.hash, '#/packages/internal/order');
    assert.match(browser.text, /\.\/internal\/order Package/);
    await browser.back();
    assert.deepEqual([browser.hash, browser.scroll, browser.focus], ['#/report/?worst', 900, './internal/order']);
    await browser.follow('#/issue/worst');
    assert.match(browser.text, /It writes the variable Limit/);
});
