import assert from 'node:assert/strict';
import { test } from 'node:test';

import { all, browserAt, links, text } from './dom.mjs';
import { issue, pkg, shop } from './shop.mjs';
import { addressOf, routeOf } from '../pages/js/route.mjs';
import { pageOf } from '../pages/js/views.mjs';

const at = (panel, view, value, open) => pageOf(panel, { view, value }, open).content;
const items = (node, list) => all(all(node, 'ul').find(each => each.attributes.id === list), 'li').map(text);
const around = (line, changes = {}) => ({ file: 'cmd/shop/main.go', line, changed: false, lines: [line - 1, line, line + 1].map(number => ({ number, text: `\tline ${number}` })), ...changes });
const numberOf = address => Number(new URL(address, 'http://panel').searchParams.get('line'));

test('an address of the issues, of those of a severity and of one leads to its page and back', () => {
    for (const [view, value, address] of [['issues', '', '#/issues/'], ['issues', 'high', '#/issues/high'], ['issue', 'e24a67b5ded84731', '#/issue/e24a67b5ded84731']]) {
        assert.equal(addressOf(view, value), address);
        assert.deepEqual(routeOf(address), { view, value, section: '' });
    }
    assert.equal(routeOf('#/issues').view, 'issues');
});

test('the first page leads to the issues, and each count to those that it counts', () => {
    const told = links(at(shop(), 'overview', ''));
    for (const want of ['See the 7 issues, the worst first -> #/issues/', '2 -> #/issues/medium', '5 -> #/issues/low']) assert.ok(told.includes(want), `${want} in ${told}`);
    assert.ok(!told.some(link => /critical|high/.test(link)));
    const { summary } = shop();
    const ofLow = links(at(shop({ summary: { ...summary, medium_issues: 0 }, total_issues: 5 }), 'overview', ''));
    assert.ok(ofLow.includes('See the 5 issues, all of them Low -> #/issues/'), `${ofLow}`);
    assert.doesNotMatch(text(at(shop(), 'overview', '')), /--all/, 'the panel lists every issue, and sends nobody to the terminal for them');
});

test('the issues are in the order of the document, and a diagnostic is told apart from what counts for the grade', () => {
    const page = pageOf(shop(), { view: 'issues', value: '' });
    assert.deepEqual(items(page.content, 'list-issues').slice(0, 3), [
        'Medium Global Complexity ./cmd/shop → ./internal/order', 'Medium Diagnostic Hidden Coupling ./cmd/shop → ./internal/store', 'Low Primitive Obsession ./cmd/shop → a: 4 of 4 parameters']);
    assert.match(text(page.content), /1 of 7 counts for the grade\./);
    assert.equal(page.said, '7 issues');
});

test('a row says in its link its severity and that it is a diagnostic, and has a colour only when it counts for the grade', () => {
    const rows = all(all(at(shop(), 'issues', ''), 'ul').find(each => each.attributes.id === 'list-issues'), 'li');
    for (const row of rows) assert.equal(text(all(row, 'a')[0]), text(row));
    assert.deepEqual(rows.slice(0, 3).map(row => all(row, 'span').find(each => /^severity/.test(each.attributes.class)).attributes.class),
        ['severity severity-medium', 'severity', 'severity']);
});

// The document concludes, and the pages only show it. These numbers and words are of no list that the pages have.
test('every number and reason of the issues is the one of the document, also when its list is not whole', () => {
    const summary = { ...shop().summary, critical_issues: 0, high_issues: 1, medium_issues: 41, low_issues: 58 };
    const issue_standings = { all: 'Told of all.', high: 'Told of the High one.', medium: 'Told of the Medium ones.', low: 'Told of the Low ones.' };
    const few = Array.from({ length: 21 }, (_, i) => issue(`i${i}`, { counts_for_grade: i > 3, standing: 'Told of this one.' }));
    const panel = shop({ summary, total_issues: 100, issue_standings, issues: few });

    const filter = ['All 100', 'Critical 0', 'High 1', 'Medium 41', 'Low 58'];
    for (const [value, said, told, button] of [['', '100 issues', 'Told of all.', 'Show all 100'], ['high', '1 High issue', 'Told of the High one.'],
        ['medium', '41 Medium issues', 'Told of the Medium ones.', 'Show all 41'], ['low', '58 Low issues', 'Told of the Low ones.']]) {
        const page = pageOf(panel, { view: 'issues', value });
        assert.equal(page.said, said);
        assert.deepEqual(items(page.content, undefined), filter);
        assert.deepEqual(all(page.content, 'p').filter(p => p.attributes.class === 'quiet').map(text), [told]);
        assert.deepEqual(all(page.content, 'button').map(text), button ? [button] : []);
        assert.doesNotMatch(text(page.content), /No issue/);
    }
    assert.match(text(at(panel, 'issues', 'critical')), /No issue of this project is Critical\. See all 100 issues/);
    assert.ok(links(at(panel, 'overview', '')).includes('See the 100 issues, the worst first -> #/issues/'));
    assert.match(text(at(panel, 'issue', 'i0')), /Medium Told of this one\./);
});

test('the filter shows the issues of a severity, and says which one is chosen', () => {
    const page = at(shop(), 'issues', 'medium');
    assert.equal(items(page, 'list-issues').length, 2);
    assert.deepEqual(items(page, undefined), ['All 7', 'Critical 0', 'High 0', 'Medium 2', 'Low 5']);
    const chosen = all(page, 'a').filter(link => link.attributes['aria-current']);
    assert.deepEqual(chosen.map(text), ['Medium 2']);
    assert.equal(text(all(page, 'h1')[0]), 'Medium issues');
    assert.match(text(page), /1 of 2 counts for the grade\./);
    assert.ok(!links(page).some(link => link.startsWith('High')), 'a severity with no issue is no link');
});

test('a severity with no issue, and a project with none, say so and what to do next', () => {
    const none = at(shop(), 'issues', 'high');
    assert.match(text(none), /No issue of this project is High\. See all 7 issues/);
    const clean = at(shop({ issues: [], total_issues: 0, issue_standings: {} }), 'issues', '');
    assert.match(text(clean), /No issue was found\. That is no proof that there is none/);
    assert.match(text(clean), /let golang-coupling --check --fail-on medium fail a build that brings one that counts for the grade\./);
    const wrong = at(shop(), 'issues', 'worst');
    assert.match(text(wrong), /There is no such page/);
    assert.deepEqual(links(wrong), ['See the issues -> #/issues/']);
});

test('a long list of issues shows its start, and going back finds it as it was', async () => {
    const issues = Array.from({ length: 30 }, (_, i) => issue(`i${i}`, { evidence: [] }));
    const browser = await browserAt('#/issues/', shop({ issues, total_issues: 30 }));
    const shown = () => browser.links.filter(link => link.includes('#/issue/')).length;
    assert.equal(shown(), 20);
    await browser.press('Show all 30');
    assert.equal(shown(), 30);
    await browser.scrollTo(1400);
    await browser.follow('#/issue/i25');
    assert.equal(browser.scroll, 0);
    await browser.back();
    assert.equal(shown(), 30);
    assert.equal(browser.scroll, 1400);
    assert.match(browser.focus, /^Medium Global Complexity/);
});

test('an issue has what was found, why, what to do, its packages and its evidence', () => {
    const page = pageOf(shop(), { view: 'issue', value: 'worst' });
    const told = text(page.content);
    for (const want of ['Global Complexity ./cmd/shop → ./internal/order', 'Medium It counts for the grade.', 'It writes the variable Limit at cmd/shop/main.go:21.',
        'Strong coupling to a distant package.', 'Consider a function.', 'The references, the strongest first.', 'cmd/shop/main.go:21 writes the variable Limit', 'cmd/shop/main.go:9 calls Of']) {
        assert.ok(told.includes(want), `${want} in ${told}`);
    }
    assert.deepEqual(links(page.content), ['example.com/shop -> #/', 'Issues -> #/issues/', './cmd/shop -> #/packages/cmd/shop', './internal/order -> #/packages/internal/order']);
    assert.equal(page.title, 'Global Complexity: ./cmd/shop → ./internal/order · example.com/shop · golang-coupling');
});

test('an issue says whether it counts for the grade', () => {
    assert.match(text(at(shop(), 'issue', 'hidden')), /Medium A diagnostic\. It does not count for the grade\./);
    assert.match(text(at(shop(), 'issue', 'a')), /Low A Low issue does not count for the grade\./);
});

test('what the history shows has files and no line to open', () => {
    const page = at(shop(), 'issue', 'hidden');
    assert.deepEqual(all(page, 'details'), []);
    assert.deepEqual(items(page, 'list-evidence'), ['cmd/shop/main.go changed in 3 commits together with the other', 'internal/store/store.go changed in 3 commits together with the other']);
});

test('an issue with no evidence leads to its package, and one that is not there to the others', () => {
    const page = at(shop({ issues: [issue('alone')] }), 'issue', 'alone');
    assert.match(text(page), /See what the volatility of the package rests on: \.\/cmd\/shop$/);
    const gone = at(shop(), 'issue', 'gone');
    assert.match(text(gone), /This issue is not in this analysis/);
    assert.ok(links(gone).includes('See the issues -> #/issues/'));
});

test('an issue of too many couplings names the package of each and how much it is used', () => {
    const evidence = [{ file: 'internal/order/a.go', line: 3, what: 'calls Of', package: 1, references: 12 }, { file: 'a.go', line: 4, what: 'calls Of', package: 3, references: 1 }];
    assert.deepEqual(items(at(shop({ issues: [issue('many', { evidence })] }), 'issue', 'many'), 'list-evidence').map(item => item.replace(/ Loading.*/, '')),
        ['internal/order/a.go:3 calls Of ./internal/order, 12 references', 'a.go:4 calls Of ./internal/store, 1 reference']);
});

test('the code of the first evidence is there with no more to do, and the others wait to be opened', async () => {
    const browser = await browserAt('#/issues/', shop());
    browser.givesLines(address => around(numberOf(address)));
    await browser.follow('#/issue/worst');
    assert.deepEqual(browser.asked, ['/api/lines?file=cmd%2Fshop%2Fmain.go&line=21']);
    const [code] = all(document.getElementById('evidence-0'), 'pre');
    assert.equal(code.textContent, '20\tline 20\n21\tline 21\n22\tline 22\n');
    assert.deepEqual(all(code, 'span').filter(part => part.attributes.class === 'text').map(part => part.textContent), ['\tline 20\n', '\tline 21\n', '\tline 22\n'], 'the tab of a line counts from the start of the code');
    assert.equal(browser.said, 'cmd/shop/main.go, lines 20 to 22');
    assert.equal(all(code, 'mark').map(line => line.textContent).join(), '21\tline 21\n');
    assert.equal(code.attributes['aria-label'], 'cmd/shop/main.go, lines 20 to 22');

    await browser.toggle('evidence-1', true);
    assert.equal(browser.asked.length, 2);
    assert.match(browser.text, /line 10/);
    await browser.toggle('evidence-1', false);
    await browser.toggle('evidence-1', true);
    assert.equal(browser.asked.length, 2, 'what was read is not asked for again');
});

test('the address of an issue that was kept shows its code too', async () => {
    const browser = await browserAt('#/issue/worst', shop());
    await browser.settle();
    assert.deepEqual(browser.asked, ['/api/lines?file=cmd%2Fshop%2Fmain.go&line=21']);
});

test('the way back to an issue finds the evidence that was open, with its code, and the place', async () => {
    const browser = await browserAt('#/issues/', shop());
    browser.givesLines(address => around(numberOf(address)));
    await browser.follow('#/issue/worst');
    await browser.toggle('evidence-0', false);
    await browser.toggle('evidence-1', true);
    await browser.scrollTo(420);
    await browser.follow('#/packages/internal/order');
    await browser.back();
    assert.equal(document.getElementById('evidence-0').attributes.open, undefined);
    assert.equal(document.getElementById('evidence-1').attributes.open, '');
    assert.match(browser.text, /line 9/);
    assert.equal(browser.scroll, 420);
    assert.equal(browser.asked.length, 2);
});

test('a file whose name the terminal prints in another way is told so, and its lines are asked for by the true one', async () => {
    const shown = String.raw`"zero\u200bw/a.go"`;
    const odd = issue('worst', { source: String.raw`"./zero\u200bw"`, evidence: [{ file: 'zero\u200bw/a.go', name: shown, line: 21, what: 'calls Of' }, { file: 'zero\u200bw/a.go', name: shown, what: 'changed' }] });
    const browser = await browserAt('#/issues/', shop({ issues: [odd] }));
    browser.givesLines(address => around(numberOf(address)));
    await browser.follow('#/issue/worst');
    assert.deepEqual(browser.asked, ['/api/lines?file=zero%E2%80%8Bw%2Fa.go&line=21']);
    assert.equal(browser.said, `${shown}, lines 20 to 22`);
    assert.equal(all(document.getElementById('evidence-0'), 'pre')[0].attributes['aria-label'], `${shown}, lines 20 to 22`);
    assert.ok(browser.text.includes(`${shown}:21 calls Of`) && browser.text.includes(`${shown} changed`), browser.text);
    assert.ok(!(browser.text + document.title).includes('\u200b'));
});

test('the backquotes of the names in a description are letters of it', () => {
    const page = pageOf(shop({ issues: [issue('worst', { description: 'The files a`b.go and c`d.go changed together.' })] }), { view: 'issue', value: 'worst' });
    assert.ok(text(page.content).includes('The files a`b.go and c`d.go changed together.'));
});

test('the wait for the lines is seen', async () => {
    const browser = await browserAt('#/issues/', shop());
    browser.givesLines(address => around(numberOf(address)));
    const answer = browser.slow();
    await browser.follow('#/issue/worst');
    assert.match(text(document.getElementById('lines-evidence-0')), /^Loading the lines…$/);
    assert.equal(browser.said, 'Loading the lines of cmd/shop/main.go…');
    answer();
    await browser.settle();
    await browser.settle();
    assert.match(text(document.getElementById('lines-evidence-0')), /line 21/);
});

test('a backquote in the name of a file that cannot be read is told as any other letter', async () => {
    const browser = await browserAt('#/issues/', shop());
    browser.givesLines(() => ({ status: 404, text: '`a`/main.go cannot be read: no such file or directory.\n' }));
    await browser.follow('#/issue/worst');
    assert.match(browser.text, /could not be shown\. `a`\/main\.go cannot be read/);
});

test('lines that the server refuses, or that do not arrive, are told with what to do, and are asked for again', async () => {
    const browser = await browserAt('#/issues/', shop());
    browser.givesLines(() => ({ status: 404, text: 'cmd/shop/main.go cannot be read: no such file or directory.\n' }));
    await browser.follow('#/issue/worst');
    assert.match(browser.text, /The lines could not be shown\. cmd\/shop\/main\.go cannot be read: no such file or directory\. Run the command again to analyze the project as it is now: golang-coupling --web Try again/);

    assert.equal(browser.said, 'The lines could not be shown.');

    browser.givesLines(() => new Error('Failed to fetch'));
    await browser.press('Try again');
    assert.match(browser.text, /The lines still could not be shown, after 2 tries\./);
    assert.equal(browser.said, 'The lines still could not be shown, after 2 tries.');
    assert.match(browser.text, /The command that serves this panel may have ended \(Failed to fetch\)\. Start it again, then try again: golang-coupling --web/);
    assert.equal(browser.focus, 'Try again');

    await browser.press('Try again');
    assert.equal(browser.said, 'The lines still could not be shown, after 3 tries.');

    browser.givesLines(address => around(numberOf(address)));
    const answer = browser.slow();
    const pressed = browser.press('Try again');
    await pressed;
    assert.equal(browser.focus, 'Trying…');
    answer();
    await browser.settle();
    await browser.settle();
    assert.match(browser.text, /line 21/);
    assert.equal(browser.focused, 'pre');
    assert.equal(browser.said, 'cmd/shop/main.go, lines 20 to 22');
});

test('lines that arrive when another issue is shown are not put in it', async () => {
    const browser = await browserAt('#/issues/', shop());
    browser.givesLines(address => around(numberOf(address)));
    const answer = browser.slow();
    await browser.follow('#/issue/worst');
    await browser.back();
    await browser.follow('#/issue/a');
    answer();
    for (let i = 0; i < 4; i += 1) await browser.settle();
    assert.match(browser.text, /cmd\/shop\/a\.go:5/);
    assert.match(browser.text, /line 5/);
    assert.doesNotMatch(browser.text, /line 21/);
});

test('a file that changed and a line that goes on are told as such, and the code is a text', async () => {
    const browser = await browserAt('#/issues/', shop());
    browser.givesLines(() => around(21, { changed: true, lines: [{ number: 21, text: '<img src=x onerror=alert(1)>', cut: true }] }));
    await browser.follow('#/issue/worst');
    assert.match(browser.text, /This file changed after the analysis began/);
    assert.match(browser.text, /<img src=x onerror=alert\(1\)> … the line goes on/);
    assert.deepEqual(all(document.getElementById('content'), 'img'), []);
});

test('a package says how volatile it is, why, and what counts for those that depend on it', () => {
    const packages = [
        pkg('declared', { volatility: { level: 'High', basis: 'Core subdomain', subdomain: 'Core', rests_on: 'The configuration declares it.' } }),
        pkg('used', { volatility: { level: 'High', basis: '30 commits', rests_on: 'It comes from the commits.', for_dependents: 'The volatility of what others use of it is Low.', left_out: 'Some commits are left out.' } }),
        pkg('unknown', { volatility: { basis: 'no evidence', rests_on: 'No history was read.', for_dependents: 'Its volatility is not known, and counts as High.' } }),
    ];
    const told = name => text(at(shop({ packages }), 'package', name));
    assert.match(told('declared'), /Volatility High Core subdomain Subdomain Core declared in the configuration .* The configuration declares it\./);
    assert.match(told('used'), /Volatility High 30 commits Declares .* It comes from the commits\. The volatility of what others use of it is Low\. Some commits are left out\./);
    const reason = all(at(shop({ packages }), 'package', 'used'), 'div').find(each => each.attributes.class === 'reason');
    assert.deepEqual(all(reason, 'p').map(p => p.attributes.class), [undefined, undefined, 'quiet'], 'what is left out is last, and secondary');
    assert.match(told('unknown'), /Volatility Not known no evidence .* No history was read\. Its volatility is not known, and counts as High\. If you know how much/);
    assert.doesNotMatch(told('used'), /Subdomain|If you know/);
});

test('the way back to the lines that did not arrive asks for them again, and the focus goes from the button to them', async () => {
    const browser = await browserAt('#/issue/worst', shop());
    assert.match(browser.text, /Try again/);
    all(document.getElementById('content'), 'button').find(button => text(button) === 'Try again').focus();
    location.hash = '#/';
    await browser.settle();
    browser.givesLines(address => around(numberOf(address)));
    const answer = browser.slow();
    await browser.back();
    assert.equal(browser.focus, 'Trying…');
    answer();
    for (let i = 0; i < 4; i += 1) await browser.settle();
    assert.equal(browser.focused, 'pre');
});

test('that the page of an issue has no such section is said with what is said of its lines, and not again for others', async () => {
    const evidence = [21, 40].map(line => ({ file: 'cmd/shop/main.go', line, what: 'calls Of' }));
    const none = 'The page of this issue has no such section.';
    const browser = await browserAt('#/nowhere', shop({ issues: [issue('worst', { evidence })] }));
    browser.givesLines(address => around(numberOf(address)));
    const answer = browser.slow();
    location.hash = '#/issue/worst?zzz';
    await browser.settle();
    assert.equal(browser.said, `${none} Loading the lines of cmd/shop/main.go…`);
    answer();
    for (let i = 0; i < 3; i += 1) await browser.settle();
    assert.equal(browser.said, `${none} cmd/shop/main.go, lines 20 to 22`, 'the lines may arrive before what was said of the wait is heard');
    await browser.toggle('evidence-0', true); // as a browser tells of one that is drawn open
    await browser.toggle('evidence-1', true);
    assert.equal(browser.said, 'cmd/shop/main.go, lines 39 to 41');
});
