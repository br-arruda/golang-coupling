import assert from 'node:assert/strict';
import { test } from 'node:test';

import { all, browserAt, links, rows, text } from './dom.mjs';
import { issue, pkg, shop } from './shop.mjs';
import { addressOf, routeOf } from '../pages/js/route.mjs';
import { pageOf } from '../pages/js/views.mjs';

const start = (panel, open) => pageOf(panel, { view: 'start', value: '' }, open).content;
const sectionOf = (page, id) => all(page, 'section').find(each => each.attributes['aria-labelledby'] === id);
const first = (...told) => sectionOf(start(...told), 'look-first');
const together = (...told) => sectionOf(start(...told), 'changed-together');
const startWith = (ranking, changedTogether) => {
    const { start: whole } = shop();
    return { start: { ranking: { ...whole.ranking, ...ranking }, changed_together: { ...whole.changed_together, ...changedTogether } } };
};

test('the first page leads to where to start, which has an address of its own', async () => {
    assert.equal(addressOf('start'), '#/start/');
    assert.deepEqual(routeOf('#/start'), { view: 'start', value: '', section: '' });
    const browser = await browserAt('', shop());
    await browser.follow('#/start/');
    assert.equal(browser.focus, 'Where to start');
    assert.equal(document.title, 'Where to start · example.com/shop · golang-coupling');
    assert.deepEqual(browser.links.slice(1, 3), ['Packages to look at first 2 -> #/start/?look-first', 'Files that changed together 2 -> #/start/?changed-together']);
    await browser.follow('#/start/?changed-together');
    assert.equal(browser.focused, 'changed-together');
});

test('the packages to look at first are in the order of the document, each with why and the issues that count', () => {
    const section = first(shop());
    assert.match(text(section), /^Packages to look at first First come those whose issues weigh the most\. 1 /);
    const [list] = all(section, 'ol');
    assert.deepEqual(list.children.map(each => text(all(each, 'a')[0])),
        ['1 ./internal/order Weight of its issues: 2; a change may reach 1 package', '2 ./cmd/shop Weight of its issues: 2; a change may reach 0 packages']);
    assert.deepEqual(list.children.map(each => all(each, 'a').map(link => link.attributes.href)),
        [['#/packages/internal/order', '#/issue/worst', `#/issue/${shop().issues[1].id}`], ['#/packages/cmd/shop', '#/issue/worst']]);
    const [others, ...none] = all(section, 'details');
    assert.equal(text(all(others, 'summary')[0]), '1 other issue does not count for the grade');
    assert.deepEqual([others.attributes.open, none.length], [undefined, 0]);
    assert.equal(all(first(shop(), ['rest-1']), 'details')[0].attributes.open, '');
});

test('a long ranking shows its start, and the button that opens it leaves the focus on the package where the rest begins', async () => {
    const packages = Array.from({ length: 30 }, (_, i) => pkg(`p/${i}`, { ranked: { place: i + 1, why: 'Weight' }, issues: { counted: [0, 0], others: [] } }));
    const ranked = packages.map((_, i) => i);
    const browser = await browserAt('#/start/', shop({ packages, ...startWith({ total: 30, packages: ranked }) }));
    const shown = () => all(document.getElementById('content'), 'ol')[0].children.length;
    assert.equal(shown(), 20);
    await browser.press('Show all 30');
    assert.equal(shown(), 30);
    assert.equal(browser.focus, '21 ./p/20 Weight');
});

test('the other issues of a package are a list of twenty, and then all of them', async () => {
    const issues = Array.from({ length: 32 }, (_, i) => issue(`i${i}`, { target: `target ${i}` }));
    const others = issues.map((_, i) => i).slice(1);
    const panel = shop({ issues, 
        packages: [pkg('a', { ranked: { place: 1, why: 'Weight' }, issues: { counted: [0], others, others_left_out: '31 other issues do not count for the grade' } })],
        ...startWith({ total: 1, packages: [0] }, { pairs: [], lists: [] }) });
    const browser = await browserAt('#/start/', panel);
    const shown = () => all(all(document.getElementById('content'), 'details')[0], 'li').length;
    assert.equal(shown(), 20);
    await browser.toggle('rest-1', true);
    await browser.press('Show all 31');
    assert.equal(shown(), 31);
    assert.match(browser.focus, /target 21$/);
    assert.equal(all(document.getElementById('content'), 'details')[0].attributes.open, '');
});

test('a project with no package to look at first says so, and where to go from there', () => {
    const none = startWith({ total: 0, packages: [], order: undefined, not_here: undefined, review: undefined, none: 'No package has an issue that counts for the grade.' });
    const low = first(shop(none));
    assert.equal(text(low), 'Packages to look at first No package has an issue that counts for the grade. See the 7 issues, the worst first See what was not analyzed');
    assert.deepEqual(links(low), ['See the 7 issues, the worst first -> #/issues/', 'See what was not analyzed -> #/not-analyzed']);
    assert.deepEqual(links(first(shop({ start: { ranking: none.start.ranking, changed_together: startWith({}, { pairs: [], lists: [] }).start.changed_together }, total_issues: 0, issues: [] }))), ['See what was not analyzed -> #/not-analyzed']);
});

test('the pairs of files are evidence of the history, and lead to an issue only where they are what it rests on', () => {
    const section = together(shop());
    assert.match(text(section), /This is what the history shows, evidence to confirm and not issues\. Highest ratio first Most commits first Evidence of an issue 1 2 pairs of files, from the highest ratio\./);
    assert.deepEqual(rows(all(section, 'table')[0]), ['File | Changed with | Commits together | Ratio | Issue',
        'cmd/shop/main.go | internal/store/store.go | at least 3 | 100% | Hidden Coupling', 'cmd/shop/main.go | internal/order/order.go | 4 | 57% | ']);
    assert.deepEqual(links(all(section, 'table')[0]), [`Hidden Coupling -> #/issue/${shop().issues[1].id}`]);
    assert.deepEqual(all(section, 'td').filter(each => each.attributes.class === 'link').map(text), ['Hidden Coupling', '']);
    assert.deepEqual(all(section, 'span').filter(each => /severity/.test(each.attributes.class)), [], 'no pair has a severity');
    assert.match(text(section), /8 commits were left out\.$/);
    const plain = together(shop(startWith({}, { issues: undefined, pairs: shop().start.changed_together.pairs.slice(1), lists: [{ name: 'ratio', order: '', total: 1, pairs: [0] }] })));
    assert.equal(rows(all(plain, 'table')[0])[0], 'File | Changed with | Commits together | Ratio');
});

test('with no history the page says why, what to do to have one, and what the ranking rests on', () => {
    const panel = shop(startWith({ history: 'The history gives no evidence here.' }, {
        about: undefined, issues: undefined, total: undefined, pairs: [], lists: [], none: 'Which files changed together is not known.',
        notes: ['The history was not read because it was turned off.'], remedy: 'Run the command again without `--no-git`.',
    }));
    const page = start(panel);
    assert.ok(links(page).includes('Files that changed together: Not known -> #/start/?changed-together'));
    assert.equal(text(together(panel)), 'Files that changed together Which files changed together is not known. The history was not read because it was turned off. Run the command again without --no-git .');
    assert.deepEqual(all(together(panel), 'table'), []);
    assert.match(text(first(panel)), /The history gives no evidence here\. See why/);
    assert.ok(links(first(panel)).includes('See why -> #/start/?changed-together'));
    assert.doesNotMatch(text(first(shop())), /See why/);
});

test('a file and a package whose names have HTML in them are texts', () => {
    const odd = '<img src=x onerror=alert(1)>';
    const panel = shop({
        packages: [pkg(odd, { ranked: { place: 1, why: odd }, issues: { counted: [0], others: [] } })], issues: [issue('odd', { source: odd, target: odd })],
        ...startWith({ total: 1, packages: [0] }, { pairs: [{ file_a: odd, file_b: odd, commits: '3', ratio: '100%', issue: 0 }], lists: [{ name: 'ratio', order: '', total: 1, pairs: [0] }] }),
    });
    const page = start(panel);
    assert.deepEqual(all(page, 'img'), []);
    assert.equal(page.textContent.split(odd).length - 1, 5);
});

test('a file is shown as the terminal prints it', () => {
    const [name, other] = [String.raw`"zero\u200bw/a.go"`, String.raw`"x\xff/a.go"`];
    const panel = shop(startWith({}, { pairs: [{ file_a: 'zero\u200bw/a.go', name_a: name, file_b: other, commits: '3', ratio: '100%' }], lists: [{ name: 'ratio', order: '', total: 1, pairs: [0] }] }));
    assert.deepEqual(rows(together(panel)).at(-1).split(' | ').slice(0, 2), [name, other]);
});

test('the pairs have another order, which is a link with an address of its own and stays at the pairs', async () => {
    const browser = await browserAt('#/start/', shop());
    const pairs = () => rows(all(document.getElementById('content'), 'table')[0]).slice(1).map(row => row.split(' | ')[1]);
    const chosen = () => all(document.getElementById('content'), 'a').filter(link => link.attributes['aria-current'] === 'page').map(text);
    assert.deepEqual([pairs(), chosen()], [['internal/store/store.go', 'internal/order/order.go'], ['Highest ratio first']]);
    await browser.follow('#/start/commits?changed-together');
    assert.deepEqual([pairs(), chosen()], [['internal/order/order.go', 'internal/store/store.go'], ['Most commits first']]);
    assert.match(browser.text, /2 pairs of files, from the most commits together\./);
    assert.equal(browser.said, '2 pairs of files, from the most commits together.');
    assert.equal(browser.focused, 'changed-together');
    assert.ok(browser.links.includes('Packages to look at first 2 -> #/start/commits?look-first'));
    await browser.follow('#/start/?changed-together');
    assert.equal(chosen()[0], 'Highest ratio first');
    assert.match(text(pageOf(shop(), { view: 'start', value: 'zzz' }).content), /There is no such page/);
    const { pairs: both, lists } = shop().start.changed_together;
    assert.match(text(pageOf(shop(startWith({}, { pairs: both, lists: lists.slice(0, 2) })), { view: 'start', value: 'issues' }).content), /There is no such page/);
    const none = shop(startWith({}, { pairs: [], lists: [], none: 'No two files.' }));
    assert.match(text(pageOf(none, { view: 'start', value: 'commits' }).content), /No two files\./);
});

test('the pairs that lead to an issue are a list of their own, whose link has their number', async () => {
    const browser = await browserAt('#/start/', shop());
    assert.match(browser.text, /1 of the pairs leads to an issue\./);
    assert.ok(browser.links.includes('Evidence of an issue 1 -> #/start/issues?changed-together'));
    await browser.follow('#/start/issues?changed-together');
    assert.deepEqual(rows(all(document.getElementById('content'), 'table')[0]).slice(1), ['cmd/shop/main.go | internal/store/store.go | at least 3 | 100% | Hidden Coupling']);
    assert.match(browser.text, /1 of 2 pairs of files, from the highest ratio\./);
    assert.doesNotMatch(browser.text, /1 of the pairs/, 'the list says of itself how many it has');
});

test('the page of a package has why it is among the first, and its issues as the ranking has them', async () => {
    const issuesOf = (panel, value, open) => sectionOf(pageOf(panel, { view: 'package', value }, open).content, 'issues');
    const order = issuesOf(shop(), 'internal/order');
    assert.match(text(order), /^Issues Number 1 of the 2 packages to look at first\. Weight of its issues: 2; a change may reach 1 package\. See the ranking Medium Global Complexity/);
    assert.deepEqual(all(order, 'a').map(link => link.attributes.href), ['#/start/?package/internal/order', '#/issue/worst', `#/issue/${shop().issues[1].id}`]);
    assert.equal(text(all(order, 'summary')[0]), '1 other issue does not count for the grade');

    const packages = [pkg('low', { issues: { counted: [], others: [1], others_left_out: '1 issue does not count for the grade' } }), pkg('none'), pkg('gone', { not_read: true }),
        pkg('alone', { ranked: { place: 1, why: 'Weight' }, issues: { counted: [0], others: [] } })];
    const panel = shop({ packages, ...startWith({ total: 1, packages: [3] }) });
    assert.match(text(issuesOf(panel, 'low')), /^Issues 1 issue does not count for the grade\. Medium Diagnostic Hidden Coupling/);
    assert.equal(all(issuesOf(panel, 'low'), 'details').length, 0, 'nothing else is there to see first');
    assert.equal(text(issuesOf(panel, 'none')), 'Issues No issue of this package was found. That is no proof that there is none. See what was not analyzed');
    assert.equal(text(issuesOf(panel, 'gone')), 'Issues Not known');
    assert.match(text(issuesOf(panel, 'alone')), /The only package to look at first\. Weight\. See the ranking/);
});

/** What stands between the title of a section and the first item of its list. */
function beforeList({ children }) {
    return children.slice(1, children.findIndex(each => all(each, 'ol').length + all(each, 'ul').filter(list => list.attributes.id).length)).map(text);
}

test('before the first package to look at first there is one sentence on the order, and what the history lacks', () => {
    const before = panel => beforeList(first(panel));
    const { order, not_here: notHere, review } = shop().start.ranking;
    assert.deepEqual(before(shop()), [order]);
    const history = 'The history gives no evidence here.';
    assert.deepEqual(before(shop(startWith({ history }))), [order, history, 'See why']);
    const told = text(first(shop()));
    assert.ok(told.endsWith(notHere) && !told.includes(review), told);
});

test('before the first issue of a package there is only its place in the ranking, with the way there, or that none of them counts', () => {
    const issuesOf = (value, panel = shop()) => sectionOf(pageOf(panel, { view: 'package', value }).content, 'issues');
    const { review } = shop().start.ranking;
    const ranked = issuesOf('internal/order');
    assert.deepEqual(beforeList(ranked), ['Number 1 of the 2 packages to look at first. Weight of its issues: 2; a change may reach 1 package.', 'See the ranking']);
    assert.ok(text(ranked).endsWith(review));
    const low = pkg('low', { issues: { counted: [], others: [1], others_left_out: '1 issue does not count for the grade' } });
    const plain = issuesOf('low', shop({ packages: [...shop().packages, low] }));
    assert.deepEqual(beforeList(plain), ['1 issue does not count for the grade.']);
    assert.ok(!text(plain).includes(review), 'what to review is of a package that is ranked');
});

test('where the history is told, what the base severity is', () => {
    const why = together(shop(startWith({}, { about: undefined, issues: undefined, pairs: [], lists: [], none: 'Not known.', notes: ['It was not read.'], base_severity: 'It is the worst case.' })));
    assert.equal(text(why), 'Files that changed together Not known. It was not read. It is the worst case.');
});

test('a single pair of files has no links to other orders', () => {
    const { pairs, lists } = shop().start.changed_together;
    const section = together(shop(startWith({}, { pairs: pairs.slice(0, 1), lists: [{ ...lists[0], total: 1, pairs: [0] }] })));
    assert.deepEqual([all(section, 'nav').length, rows(all(section, 'table')[0]).length], [0, 2]);
});

const manyRanked = () => {
    const packages = Array.from({ length: 30 }, (_, i) => pkg(`p/${i}?`, { ranked: { place: i + 1, why: 'Weight' }, issues: { counted: [0], others: [1], others_left_out: '1 other' } }));
    return shop({ packages, ...startWith({ total: 30, packages: packages.map((_, i) => i) }) });
};
const rankedNow = () => all(document.getElementById('content'), 'ol')[0].children.length;

test('the link from a package to the ranking leads to its row there, which is shown, and going back returns to the package', async () => {
    const browser = await browserAt('#/packages/p/25%3F', manyRanked());
    await browser.follow('#/start/?package/p/25%3F');
    assert.equal(rankedNow(), 30);
    assert.equal(browser.focus, '26 ./p/25? Weight');
    assert.equal(document.shownFrom, 'package/p/25?');
    assert.equal(document.activeElement.attributes.tabindex, undefined, 'the row is a link, which the keyboard reaches');
    assert.doesNotMatch(browser.text, /no such section/);
    await browser.back();
    assert.equal(browser.focus, 'See the ranking');
    await browser.forward();
    assert.deepEqual([rankedNow(), browser.hash], [30, '#/start/?package/p/25%3F']);

    const early = await browserAt('#/start/?package/p/3%3F', manyRanked());
    assert.deepEqual([rankedNow(), early.focus], [20, '4 ./p/3? Weight']);
    const none = await browserAt('#/start/?package/gone', manyRanked());
    assert.match(none.text, /The page “Where to start” has no such section\./);
    assert.equal(rankedNow(), 20);
});

test('an address that somebody cut in the name of its section still opens its view', () => {
    assert.deepEqual(routeOf('#/start/?package/%'), { view: 'start', value: '', section: 'package/%' });
});

test('another order of the pairs leaves the ranking as it was, and starts its own list again', async () => {
    const panel = manyRanked();
    const { pairs: [one] } = panel.start.changed_together;
    const pairs = Array.from({ length: 30 }, () => one);
    const list = { order: '', total: 30, pairs: pairs.map((_, i) => i) };
    panel.start.changed_together = { ...panel.start.changed_together, notes: [], pairs, lists: [{ ...list, name: 'ratio' }, { ...list, name: 'commits' }] };
    panel.start.ranking.history = 'The history lacks commits.';
    const browser = await browserAt('#/start/', panel);
    await browser.press('Show all 30'); // the packages
    await browser.press('Show all 30'); // the pairs, now the only list with more
    await browser.toggle('rest-26', true);
    const now = () => [rankedNow(), document.getElementById('rest-26')?.attributes.open, rows(all(document.getElementById('content'), 'table')[0]).length - 1];
    assert.deepEqual(now(), [30, undefined, 30], 'the browser opens it, and the page is not drawn again');
    await browser.follow('#/start/commits?changed-together');
    assert.deepEqual(now(), [30, '', 20]);
    assert.ok(browser.links.includes('See why -> #/start/commits?changed-together'), 'the way to why keeps the order');
    await browser.back();
    assert.deepEqual(now(), [30, '', 30]);
    await browser.follow('#/');
    await browser.follow('#/start/');
    assert.deepEqual(now(), [20, undefined, 20], 'the page that is opened again from another is as at first');
});

test('an address that names a package of the project that is not ranked says so once, seen and heard', async () => {
    const said = async (address, panel = shop()) => {
        const browser = await browserAt('#/nowhere', panel);
        location.hash = address;
        await browser.settle();
        assert.equal(browser.focused, 'h1');
        assert.equal(browser.text.split(browser.said).length, 2, 'it is seen as it is heard');
        return browser.said;
    };
    assert.equal(await said('#/start/?package/internal/store'), './internal/store is not in the ranking of the packages to look at first.');
    assert.equal(await said('#/start/?package/.', shop({ packages: [...shop().packages, pkg('.')] })), '. (package at the root of the project) is not in the ranking of the packages to look at first.');
    for (const none of ['package/gone', 'internal/store', 'package/']) assert.equal(await said(`#/start/?${none}`), 'The page “Where to start” has no such section.');
});
