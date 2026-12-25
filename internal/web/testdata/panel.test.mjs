import assert from 'node:assert/strict';
import { test } from 'node:test';

import { all, browserAt, links, rows, text } from './dom.mjs';
import { pkg, shop } from './shop.mjs';
import { pathParts } from '../pages/js/dom.mjs';
import { addressOf, routeOf } from '../pages/js/route.mjs';
import { search } from '../pages/js/search.mjs';
import { failurePage, pageOf } from '../pages/js/views.mjs';

const at = (panel, view, value, open) => pageOf(panel, { view, value }, open).content;

test('an address leads to its page and back', () => {
    for (const [view, value, section, address] of [
        ['overview', '', '', '#/'], ['overview', '', 'not-analyzed', '#/not-analyzed'], ['directory', 'internal/order', '', '#/directories/internal/order'],
        ['directory', 'internal', 'used-by', '#/directories/internal?used-by'], ['package', '.', '', '#/packages/.'],
        ['package', 'a b/c#?%', '', '#/packages/a%20b/c%23%3F%25'], ['search', 'a/b c', '', '#/search/a/b%20c'],
    ]) {
        assert.equal(addressOf(view, value, section), address);
        assert.deepEqual(routeOf(address), { view, value, section });
    }
    for (const first of ['', '#', '#/search/']) assert.equal(routeOf(first).view, 'overview');
    for (const none of ['#/nothing', '#content', '#/packages/%']) assert.equal(routeOf(none).view, 'none');
});

test('the search has first the packages of exactly this name, the nearest to the root before, and the others by name', () => {
    const packages = ['a/b/store', 'store', 'a/storage/driver', 'b/store', 'internal/store', 'restore', 'a/storekeeper'].map(path => pkg(path));
    const found = query => search(packages, query).map(each => each.path);
    assert.deepEqual(found('store'), ['store', 'b/store', 'internal/store', 'a/b/store', 'a/storekeeper', 'restore']);
    assert.deepEqual(found('stor'), ['a/b/store', 'a/storage/driver', 'a/storekeeper', 'b/store', 'internal/store', 'restore', 'store']);
    assert.deepEqual(found(' ./Internal/Store/ '), ['internal/store']);
    assert.deepEqual(found('driver stor'), ['a/storage/driver']);
    assert.deepEqual(found('nothing'), []);
    assert.match(text(at(shop(), 'search', 'Internal order')), /Packages named “order” come first, the nearest to the root of the project before the others; the rest are in the order of their names\./);
});

test('the search finds a package by its true name and by the one that the page shows, and first the one that has the text as its name', () => {
    const of = (directory, path = directory, shown = `./${directory}`) => pkg(path, { name: shown, import_path: `example.com/shop/${directory}`, ...(path !== directory && { directory }) });
    const raw = String.raw;
    const bytes = of(raw`"x\xff"`, raw`x\xff`, raw`"./x\xff"`);
    const packages = [of(raw`0a\b`, raw`0a\\b`), of(raw`a\b`, raw`a\\b`), bytes, of(raw`x\xff`, raw`x\\xff`), { ...of('zero\u200bw', 'zero\u200bw', raw`"./zero\u200bw"`), import_name: raw`"example.com/shop/zero\u200bw"` },
        of('0x | y'), of('x | y'), of('y'), of(' s'), of(' s '), of('0 s '), of('"q"'), of('q'), of('a#b?c%5C'), of('Up'), of('up')];
    const found = query => search(packages, query).map(each => each.name);
    for (const [query, ...names] of [
        [raw`a\b`, raw`./a\b`, raw`./0a\b`], [raw`./a\b`, raw`./a\b`, raw`./0a\b`], [raw`a\\b`],
        [raw`x\xff`, raw`./x\xff`, bytes.name], [bytes.name, bytes.name, raw`./x\xff`],
        ['zero\u200bw', raw`"./zero\u200bw"`], [raw`"./zero\u200bw"`, raw`"./zero\u200bw"`], [raw`zero\u200bw`, raw`"./zero\u200bw"`], [raw`"./zero\u20`, raw`"./zero\u200bw"`],
        ['x | y', './x | y', './0x | y'], ['./x | y', './x | y', './0x | y'], [' ./x | y ', './x | y', './0x | y'], ['| y', './0x | y', './x | y'],
        [raw`"example.com/shop/zero\u200bw"`, raw`"./zero\u200bw"`],
        ['./ s ', './ s ', './ s', './0 s '], [' s', './ s', './ s ', './0 s '], ['./"q"', './"q"'], ['"q"', './"q"'], ['q', './q', './"q"'], ['a#b?c%5c', './a#b?c%5C'],
        ['up', './up', './Up'], ['Up', './Up', './up'],
    ]) assert.deepEqual(found(query), names, query);
    const unseen = [of('zero\u200bw/a', 'zero\u200bw/a', raw`"./zero\u200bw/a"`), of('zz/zero\u200bw', 'zz/zero\u200bw', raw`"./zz/zero\u200bw"`)];
    assert.deepEqual(search(unseen, 'zero\u200bw'), [unseen[1], unseen[0]]);
    assert.match(text(at(shop({ packages }), 'search', './x | y')), /Packages named “x \| y” come first/);
    assert.match(text(at(shop({ packages }), 'search', '| y')), /The packages are in the order of their names\. Enter opens the first\./);
});

test('the search speaks of the packages of exactly this name only when there is one', () => {
    for (const query of ['ord', 'internal', 'example.com']) {
        const told = text(at(shop(), 'search', query));
        assert.match(told, /The packages are in the order of their names\. Enter opens the first\./, query);
        assert.doesNotMatch(told, /come first/, query);
    }
});

test('a search that finds one package explains no order', () => {
    const told = text(at(shop(), 'search', 'store'));
    assert.match(told, /1 package matches “store” Enter opens it\. The numbers count/);
    assert.doesNotMatch(told, /order|first/);
});

test('the search finds an import path, and the name of the project does not find every package before those that have it', () => {
    const packages = ['cmd/shop', 'internal/order'].map(path => pkg(path));
    assert.deepEqual(search(packages, 'shop').map(each => each.path), ['cmd/shop']);
    assert.deepEqual(search(packages, 'example.com/shop/internal').map(each => each.path), ['internal/order']);
});

test('the first page has the grade with its reason, the counts, the packages and what was not analyzed', () => {
    const page = at(shop(), 'overview', '');
    const told = text(page);
    for (const want of ['example.com/shop', 'B', 'Healthy', 'Driven by 1 medium issue(s).', '4 packages', '3 couplings', 'Critical 0', 'High 0', 'Medium 2 1 diagnostic Low 5',
        'A diagnostic does not count for the grade.', 'Wide commits', '8 commits were left out.', 'Local complexity', 'It is not looked for.', '1.2.3']) assert.ok(told.includes(want), `${want} in ${told}`);
    assert.deepEqual(rows(page), ['Name | Depends on | Used by', './cmd/shop | 1 | 0', './internal/ 3 packages | 0 | 1']);
    assert.ok(links(page).includes('./internal/ -> #/directories/internal'));
    assert.ok(links(page).includes('./cmd/shop -> #/packages/cmd/shop'));
});

test('with no diagnostic nothing is said of them', () => {
    const none = { critical_issues: 0, high_issues: 0, medium_issues: 0, low_issues: 0 };
    assert.doesNotMatch(text(at(shop({ diagnostics: none }), 'overview', '')), /diagnostic/);
});

test('what is between backquotes in a text is code', () => {
    const manifest = { notes: [{ area: 'wide-commits', description: 'Run `git fetch`.' }], blind_spots: [{ area: 'untyped-access', description: '`unsafe` and `C` are not read.' }] };
    const page = at(shop({ analysis_manifest: manifest }), 'overview', '');
    assert.doesNotMatch(text(page), /`/);
    const code = all(page, 'code').map(text);
    for (const want of ['git fetch', 'unsafe', 'C']) assert.ok(code.includes(want), want);
});

test('a backquote of a name in a note is no mark of code', () => {
    const description = '2 files (a\\`b/x.go and c\\\\`run it`d) are left out: run `git fetch`, not ` alone.';
    const page = at(shop({ analysis_manifest: { notes: [{ area: 'odd', description }], blind_spots: [] } }), 'overview', '');
    assert.match(text(page), /2 files \(a`b\/x\.go and c\\ ?run it ?d\) are left out: run ?git fetch ?, not ` alone\./);
    assert.deepEqual(all(page, 'code').map(text).slice(0, 2), ['run it', 'git fetch']);
});

test('every name that a note leaves out can be read', () => {
    const names = ['a/a.go', 'a/b.go', 'a/c.go', 'a/d.go', 'a/e.go', 'a/f.go'];
    const panel = shop({ names_not_analyzed: { 'wide-commits': names } });
    const page = at(panel, 'overview', '');
    assert.deepEqual(all(page, 'button').map(text), ['Show all 6']);
    assert.doesNotMatch(text(page), /f\.go/);
    const whole = at(panel, 'overview', '', ['wide-commits']);
    assert.deepEqual(all(all(whole, 'ul').find(list => list.attributes.class === 'names'), 'li').map(text), names);
    assert.deepEqual(all(whole, 'button'), []);
});

test('a line breaks only between the parts of a path', () => {
    const [link] = all(at(shop(), 'search', 'tax'), 'a');
    assert.deepEqual(link.children.map(child => child.tag === 'wbr' ? '|' : `${child.attributes.class}:${text(child)}`),
        ['part:./', '|', 'part:internal/', '|', 'part:order/', '|', 'part:tax']);
    assert.equal(pathParts('grafana-testdata-datasource')[0].attributes.class, 'part long');
    assert.equal(pathParts('a-name-that-no-line-of-a-narrow-screen-has-room-for')[0], 'a-name-that-no-line-of-a-narrow-screen-has-room-for');
});

test('what a package is tied to is said by the number of the document, also when its list is not whole', () => {
    const told = facts => text(at(shop({ packages: [pkg('cmd/shop', facts)] }), 'package', 'cmd/shop'));
    const none = /No dependency on another package of the project was found/;
    assert.match(told({ couplings_out: 0 }), none);
    assert.doesNotMatch(told({ couplings_out: 3 }), none);
    assert.match(told({ couplings_out: 3 }), /Depends on 3 packages/);
});

test('a project with no issue says that it is no proof, and what to do next', () => {
    const none = { ...shop().summary, critical_issues: 0, high_issues: 0, medium_issues: 0, low_issues: 0 };
    const told = text(at(shop({ summary: none, total_issues: 0, issue_standings: {}, issues: [] }), 'overview', ''));
    assert.match(told, /No issue was found\. That is no proof that there is none/);
    assert.match(told, /let golang-coupling --check --fail-on medium fail a build that brings one that counts for the grade\./);
    assert.doesNotMatch(text(at(shop(), 'overview', '')), /No issue was found/);
});

test('a project with no coupling between its packages says so, and what to do next', () => {
    const alone = shop({ packages: [pkg('.')], directories: [{ ...shop().directories[0], packages: 1, entries: [{ package: 0 }] }] });
    alone.summary = { ...alone.summary, total_packages: 1, internal_couplings: 0 };
    const told = text(at(alone, 'overview', ''));
    assert.match(told, /1 package,/);
    assert.match(told, /No package of this project depends on another/);
    assert.match(told, /golang-coupling --web/);
    assert.doesNotMatch(text(at(shop(), 'overview', '')), /No package of this project depends/);
});

test('a run that left nothing else out says so', () => {
    const page = at(shop({ analysis_manifest: { notes: [], blind_spots: shop().analysis_manifest.blind_spots } }), 'overview', '');
    assert.match(text(page), /Nothing else was left out of this run/);
});

test('a directory has what is in it, how much it is tied to with a link to where it is named, and leads back', () => {
    const page = at(shop(), 'directory', 'internal/order');
    assert.deepEqual(rows(page), ['Name | Depends on | Used by', './internal/order package in this directory | 2 | 1', './internal/order/tax | 0 | 1']);
    assert.deepEqual(links(page), ['example.com/shop -> #/', './internal/ -> #/directories/internal',
        'Depends on 1 -> #/directories/internal/order?depends-on', 'Used by 1 -> #/directories/internal/order?used-by',
        'See the couplings inside this directory -> #/couplings/?directory=internal%2Forder',
        './internal/order -> #/packages/internal/order', './internal/order/tax -> #/packages/internal/order/tax',
        './internal/store -> #/packages/internal/store', './cmd/shop -> #/packages/cmd/shop']);
    assert.equal(text(all(page, 'h1')[0]), './internal/order/');
    assert.match(text(page), /Directory with 2 packages/);
});

test('a package has its facts, what it depends on and what uses it', () => {
    const page = at(shop(), 'package', 'internal/order');
    const told = text(page);
    for (const want of ['Package example.com/shop/internal/order', 'High', '14 commits', '3 functions, 1 type', 'Depends on 2 packages', 'Used by 1 package']) {
        assert.ok(told.includes(want), `${want} in ${told}`);
    }
    assert.equal(text(all(page, 'h1')[0]), './internal/order');
    assert.deepEqual(all(page, 'h2').map(title => title.attributes.id), ['issues', 'volatility', 'depends-on', 'used-by']);
    const own = all(page, 'section').find(each => each.attributes['aria-labelledby'] === 'volatility');
    assert.match(text(own), /^Volatility and declarations Volatility High .* Declares 3 functions, 1 type/);
    assert.deepEqual(links(page), ['example.com/shop -> #/', './internal/ -> #/directories/internal', './internal/order/ -> #/directories/internal/order',
        'Depends on 2 -> #/packages/internal/order?depends-on', 'Used by 1 -> #/packages/internal/order?used-by', 'See what a change of it may reach -> #/impact/?package=internal%2Forder',
        'See its couplings, and how strong each is -> #/couplings/?package=internal%2Forder',
        'See the ranking -> #/start/?package/internal/order', 'Medium Global Complexity ./cmd/shop → ./internal/order -> #/issue/worst',
        'Medium Diagnostic Hidden Coupling ./cmd/shop → ./internal/store -> #/issue/hidden',
        './internal/order/tax -> #/packages/internal/order/tax', './internal/store -> #/packages/internal/store', './cmd/shop -> #/packages/cmd/shop']);
});

test('in a title each link ends before its "/", which is seen apart from it', () => {
    const [title] = all(at(shop(), 'package', 'internal/order/tax'), 'h1');
    assert.deepEqual(all(title, 'a').map(link => link.children.map(child => `${child.attributes.class}:${text(child)}`)),
        [['name:./internal', 'end:/'], ['name:order', 'end:/']]);
    assert.equal(text(title), './internal/order/tax');
});

test('the package at the root is told in words, which are of its link', () => {
    const root = pkg('.', { couplings_out: 1, depends_on: [1] });
    const panel = shop({ packages: [root, pkg('store', { couplings_in: 1, depended_on_by: [0] })], directories: [{ ...shop().directories[0], entries: [{ package: 0 }, { package: 1 }] }] });
    assert.deepEqual(rows(at(panel, 'overview', '')), ['Name | Depends on | Used by', '. (package at the root of the project) | 1 | 0', './store | 0 | 1']);
    assert.ok(links(at(panel, 'overview', '')).includes('. (package at the root of the project) -> #/packages/.'));
    assert.equal(text(all(at(panel, 'package', '.'), 'h1')[0]), '. (package at the root of the project)');
    assert.match(text(at(panel, 'package', 'store')), /Used by 1 package \. \(package at the root of the project\)$/);
});

test('what is not known is told as not known', () => {
    const told = text(at(shop(), 'package', 'internal/order/tax'));
    assert.match(told, /Volatility Not known no evidence/);
    assert.match(told, /\.coupling\.toml/);
    assert.match(told, /Depends on No dependency on another package of the project was found\./);

    const panel = shop();
    panel.packages[3] = { path: 'internal/store', name: './internal/store', import_path: 'x/internal/store', not_read: true, volatility: { basis: 'no evidence' }, couplings_in: 1, depended_on_by: [1] };
    panel.directories[1].not_read = 1;
    const store = text(at(panel, 'package', 'internal/store'));
    assert.match(store, /This package was not analyzed/);
    assert.match(store, /Declares Not known/);
    assert.match(store, /Depends on: Not known Used by 1 /);
    assert.match(store, /Depends on Not known/);
    assert.doesNotMatch(store, /undefined|NaN|null|\b0\b/);
    assert.ok(rows(at(panel, 'directory', 'internal')).includes('./internal/store not analyzed | Not known | 1'));
    assert.match(text(at(panel, 'directory', 'internal')), /1 more package was not analyzed/);
});

// Thirty packages, each used by the one named hub, and all of them in one directory.
function many() {
    const each = Array.from({ length: 30 }, (_, i) => pkg(`p/${String(i).padStart(2, '0')}`, { couplings_out: 1, depends_on: [30] }));
    const packages = [...each, pkg('hub', { couplings_in: 30, depended_on_by: each.map((_, i) => i) })];
    const [root] = shop().directories;
    return shop({ packages, directories: [{ ...root, entries: [{ package: 30 }, { directory: 1 }] }, { ...root, path: 'p', packages: 30, entries: each.map((_, i) => ({ package: i })) }] });
}
const ofP = browser => browser.links.filter(link => /^\.\/p\/\d/.test(link)).length;

test('a long list shows its start, and then all of it from where it stopped', async () => {
    for (const address of ['#/packages/hub', '#/directories/p']) {
        const browser = await browserAt(address, many());
        assert.equal(ofP(browser), 20, address);
        await browser.scrollTo(700);
        await browser.press('Show all 30');
        assert.equal(ofP(browser), 30, address);
        assert.equal(browser.focus, './p/20');
        assert.equal(browser.scroll, 700);
        assert.doesNotMatch(browser.text, /Show all/);
    }
});

test('back finds the list open, the place and the link that was used', async () => {
    const browser = await browserAt('#/packages/hub', many());
    await browser.press('Show all 30');
    await browser.scrollTo(6833);
    await browser.follow('#/packages/p/25');
    assert.equal(browser.scroll, 0);
    await browser.back();
    assert.equal(ofP(browser), 30);
    assert.equal(browser.scroll, 6833);
    assert.equal(browser.focus, './p/25');
});

test('a detail that was open is open on the way back', async () => {
    const browser = await browserAt('', shop());
    await browser.toggle('local-complexity', true);
    await browser.follow('#/packages/cmd/shop');
    await browser.back();
    assert.equal(document.getElementById('local-complexity').attributes.open, '');
    await browser.toggle('local-complexity', false);
    await browser.follow('#/packages/cmd/shop');
    await browser.back();
    assert.equal(document.getElementById('local-complexity').attributes.open, undefined);
});

test('a link to a section of the page leads to it, closes nothing, and does so again when it is used again', async () => {
    const browser = await browserAt('#/packages/hub', many());
    await browser.press('Show all 30');
    for (let i = 0; i < 2; i += 1) {
        document.shownFrom = null;
        await browser.follow('#/packages/hub?used-by');
        assert.equal(browser.focused, 'used-by');
        assert.equal(browser.shownFrom, 'used-by');
        assert.equal(ofP(browser), 30);
        assert.equal(browser.entries, 2);
    }
});

test('the search shows what it found, and what to do when it found nothing', () => {
    const page = pageOf(shop(), { view: 'search', value: 'order' });
    assert.deepEqual(rows(page.content), ['Name | Depends on | Used by', './internal/order | 2 | 1', './internal/order/tax | 0 | 1']);
    assert.equal(page.said, '2 packages match “order”');
    const none = pageOf(shop(), { view: 'search', value: 'nothing' });
    assert.match(text(none.content), /No package matches “nothing”/);
    assert.deepEqual(all(none.content, 'button').map(text), ['Clear the search']);
});

test('an address of something that the project does not have says so and leads on', () => {
    for (const [view, value] of [['package', 'gone'], ['directory', 'gone'], ['none', ''], ['report', 'gone']]) {
        const page = at(shop(), view, value);
        assert.match(text(page), /not in this analysis|no such page/);
        assert.ok(links(page).includes('See all the packages -> #/'));
    }
});

test('a name with a tag is a text of the page', () => {
    const name = '<img src=x onerror=alert(1)>';
    const panel = shop({ project: name });
    panel.packages[0] = { ...panel.packages[0], path: name, name };
    for (const page of [at(panel, 'overview', ''), at(panel, 'package', name), at(panel, 'search', '<img')]) {
        assert.equal(all(page, 'img').length, 0);
        assert.ok(text(page).includes(name));
    }
});

const [UNSEEN, SHOWN] = ['zero\u200bw', String.raw`zero\u200bw`];

/** A project in which the directory of two packages has a character that is not seen, and two others have names that are no text. */
const oddShop = () => shop({
    packages: [
        pkg('zerow'), pkg(`${UNSEEN}/a`, { name: `"./${SHOWN}/a"`, import_name: `"example.com/shop/${SHOWN}/a"` }), pkg(`${UNSEEN}/b`, { name: `"./${SHOWN}/b"`, import_name: `"example.com/shop/${SHOWN}/b"` }),
        pkg(String.raw`x\xfe`, { name: String.raw`"./x\xfe"` }), pkg(String.raw`x\xff`, { name: String.raw`"./x\xff"`, couplings_out: 1, depends_on: [1] }),
    ],
    directories: [
        { path: '', packages: 5, couplings_out: 0, couplings_in: 0, depends_on: [], depended_on_by: [], entries: [{ package: 0 }, { directory: 1 }, { package: 3 }, { package: 4 }] },
        { path: UNSEEN, name: `"./${SHOWN}/"`, packages: 2, couplings_out: 0, couplings_in: 0, depends_on: [], depended_on_by: [], entries: [{ package: 1 }, { package: 2 }] },
    ],
});

test('a name is shown as the terminal prints it, and leads to its own package', () => {
    const panel = oddShop();
    const overview = at(panel, 'overview', '');
    const rowsOf = links(overview).filter(link => /directories|packages\//.test(link));
    assert.deepEqual(rowsOf, [
        './zerow -> #/packages/zerow', `"./${SHOWN}/" -> #/directories/zero%E2%80%8Bw`,
        String.raw`"./x\xfe" -> #/packages/x%5Cxfe`, String.raw`"./x\xff" -> #/packages/x%5Cxff`,
    ]);
    for (const { path, name } of panel.packages) {
        const { view, value } = routeOf(addressOf('package', path));
        const drawn = pageOf(panel, { view, value }, []);
        assert.equal(text(all(drawn.content, 'h1')[0]), name);
        assert.ok(!(text(drawn.content) + drawn.title).includes('\u200b'), name);
        assert.ok(drawn.title.startsWith(name), name);
    }
    const page = at(panel, 'package', `${UNSEEN}/a`);
    assert.ok(links(all(page, 'h1')[0]).includes(`"./${SHOWN}/ -> #/directories/zero%E2%80%8Bw`), links(all(page, 'h1')[0]).join('\n'));
    assert.ok(text(page).includes(`"example.com/shop/${SHOWN}/a"`));
    assert.equal(text(all(at(panel, 'directory', UNSEEN), 'h1')[0]), `"./${SHOWN}/"`);
});

test('a name that is written longer has the directories above it at their places', () => {
    const panel = shop({ packages: [pkg('a/r\u202el/c', { name: String.raw`"./a/r\u202el/c"` })], directories: ['', 'a', 'a/r\u202el'].map(path => ({ path, entries: [] })) });
    const name = all(at(panel, 'package', 'a/r\u202el/c'), 'h1')[0];
    assert.deepEqual(links(name), ['"./a/ -> #/directories/a', String.raw`r\u202el/ -> #/directories/a/r%E2%80%AEl`]);
    assert.equal(text(name), String.raw`"./a/r\u202el/c"`);

    const outside = shop({ packages: [pkg('x.io/m/a', { name: 'x.io/m/a' })], directories: ['', 'x.io/m'].map(path => ({ path, entries: [] })) });
    assert.deepEqual(links(all(at(outside, 'package', 'x.io/m/a'), 'h1')[0]), ['x.io/m/ -> #/directories/x.io/m'], 'a directory that is not known has no "./"');
});

test('an analysis that does not arrive is told with what to do', () => {
    const page = failurePage({ why: 'it answered 500' });
    assert.match(text(page.content), /could not be loaded/);
    assert.match(text(page.content), /golang-coupling --web/);
    assert.deepEqual(all(page.content, 'button').map(text), ['Try again']);
});

test('each page has one heading of the first level and a title of its own', () => {
    const titles = new Set();
    for (const [view, value] of [['overview', ''], ['directory', 'internal'], ['package', 'internal/order'], ['search', 'order'], ['none', '']]) {
        const page = pageOf(shop(), { view, value });
        assert.equal(all(page.content, 'h1').length, 1, view);
        titles.add(page.title);
    }
    assert.equal(titles.size, 5);
});

test('the first Tab of a page that was just opened is of the top, and a link that was followed leads to the heading', async () => {
    const browser = await browserAt('', shop());
    assert.match(browser.text, /^example\.com\/shop 4 packages/);
    assert.equal(browser.focused, null);
    await browser.scrollTo(300);
    await browser.follow('#/packages/cmd/shop');
    assert.equal(browser.focus, './cmd/shop');
    assert.equal(browser.scroll, 0);
    assert.equal(document.title, './cmd/shop · example.com/shop · golang-coupling');
});

test('the link to what was not analyzed leads to it, each time', async () => {
    const browser = await browserAt('', shop());
    for (let i = 0; i < 2; i += 1) {
        document.shownFrom = null;
        await browser.follow('#/not-analyzed');
        assert.equal(browser.focused, 'not-analyzed');
        assert.equal(browser.shownFrom, 'not-analyzed');
    }
    await browser.back();
    assert.equal(browser.focus, 'See what was not analyzed');
});

test('going forward puts a page as it was left, as going back does: its lists, its scroll and its focus', async () => {
    const names = ['a/a.go', 'a/b.go', 'a/c.go', 'a/d.go', 'a/e.go', 'a/f.go'];
    const panel = shop({ names_not_analyzed: { 'wide-commits': names } });
    const content = () => document.getElementById('content');
    const views = {
        '#/not-analyzed': 'What was not analyzed', '#/directories/internal': './internal/', '#/packages/internal/order': './internal/order',
        '#/issues/': 'Issues', '#/issue/worst': 'Global Complexity', '#/search/order': 'Search', '#/nowhere': 'There is no such page',
    };
    for (const [address, title] of Object.entries(views)) {
        const browser = await browserAt('', panel);
        location.hash = address;
        await browser.settle();
        const first = browser.focus;
        await browser.back();
        await browser.forward();
        assert.equal(browser.focus, first, `${address}, whose focus was not moved, nor the page: ${title}`);
        const last = all(content(), 'a').at(-1);
        last.focus();
        await browser.scrollTo(300);
        await browser.back();
        await browser.forward();
        assert.deepEqual([browser.focus, browser.scroll], [text(last), 300], address);
    }
    const browser = await browserAt('#/issues/', panel);
    location.hash = '#/';
    await browser.settle();
    await browser.press('Show all 6');
    const inList = browser.focus;
    await browser.back();
    await browser.forward();
    assert.equal(browser.focus, inList, 'what has the focus may be no link');
    assert.match(browser.text, /f\.go/);
});

test('writing in the search shows what it finds, says how many, and is one step of the history', async () => {
    const browser = await browserAt('#/directories/internal', shop());
    await browser.scrollTo(90);
    for (const words of ['o', 'or', 'order']) await browser.write(words);
    assert.equal(browser.hash, '#/search/order');
    assert.equal(browser.said, '2 packages match “order”');
    assert.equal(browser.focused, 'query');
    assert.equal(browser.scroll, 0);
    assert.equal(browser.entries, 2);
    await browser.enter();
    assert.equal(browser.hash, '#/packages/internal/order');
    assert.equal(browser.written, '');
    assert.equal(browser.focus, './internal/order');
    await browser.back();
    assert.equal(browser.written, 'order');
    assert.equal(browser.focused, 'a');
    await browser.back();
    assert.match(browser.text, /Directory with/);
    assert.equal(browser.written, '');
    assert.equal(browser.scroll, 90);
});

test('the space at the end of a name that is searched is kept, and Enter opens the package that has it', async () => {
    const browser = await browserAt('#/', shop({ packages: ['a', 'a '].map(path => pkg(path)) }));
    await browser.write('a ');
    assert.equal(browser.hash, '#/search/a%20');
    await browser.enter();
    assert.equal(browser.hash, '#/packages/a%20');
});

test('a search that is emptied or cleared gives back the page where it started', async () => {
    const browser = await browserAt('#/directories/internal', shop());
    await browser.write('order');
    await browser.write('');
    assert.match(browser.text, /Directory with/);
    assert.equal(browser.focused, 'query');
    await browser.write('nothing');
    await browser.enter();
    assert.match(browser.text, /No package matches/);
    await browser.press('Clear the search');
    assert.match(browser.text, /Directory with/);
    assert.equal(browser.written, '');
    assert.equal(browser.focused, 'query');
});

test('the address of a search that was kept shows it, and clearing it leads to the first page', async () => {
    const browser = await browserAt('#/search/order', shop());
    assert.equal(browser.written, 'order');
    await browser.write('');
    assert.equal(browser.hash, '#/');
    assert.match(browser.text, /Healthy/);
});

test('an analysis that does not arrive is told, the wait for another try is seen, and the search waits too', async () => {
    const browser = await browserAt('', new Error('Failed to fetch'), { status: 500 }, shop());
    assert.match(browser.text, /could not be loaded .*Failed to fetch/);
    assert.equal(browser.said, 'The analysis could not be loaded');
    assert.equal(browser.canSearch, false);

    for (const then of [
        () => {
            assert.match(browser.text, /still not available .*it answered 500/);
            assert.equal(browser.said, 'The analysis is still not available');
            assert.equal(browser.focus, 'Try again');
        },
        () => {
            assert.match(browser.text, /Healthy/);
            assert.equal(browser.focus, 'example.com/shop');
            assert.equal(browser.canSearch, true);
        },
    ]) {
        const answer = browser.slow();
        await browser.press('Try again');
        assert.equal(browser.focus, 'Trying…');
        assert.equal(browser.said, 'Loading the analysis…');
        await browser.press('Trying…'); // one try at a time
        answer();
        await browser.settle();
        then();
    }
});

test('an address that names a part that its view does not have says so once, in every view, and one that it has says nothing', async () => {
    const views = {
        '#/': ['The first page', 'packages'], '#/directories/internal': ['The page of this directory', 'used-by'], '#/packages/internal/order': ['The page of this package', 'depends-on'],
        '#/issues/': ['The list of issues'], '#/issue/worst': ['The page of this issue', 'evidence'], '#/start/': ['The page “Where to start”', 'look-first'], '#/search/order': ['The search'],
    };
    for (const [address, [name, part]] of Object.entries(views)) {
        const none = `${name} has no such section.`;
        for (const section of ['zzz', 'query']) {
            const browser = await browserAt('#/nowhere', shop());
            location.hash = `${address}?${section}`;
            await browser.settle();
            assert.ok(browser.said.startsWith(none), address);
            assert.equal(browser.said.split(none).length, 2, address);
            assert.equal(browser.text.split(none).length, 2, address);
            assert.equal(browser.focused, 'h1');
        }
        if (!part) continue;
        const browser = await browserAt('#/nowhere', shop());
        location.hash = `${address}?${part}`;
        await browser.settle();
        assert.doesNotMatch(browser.text + browser.said, /no such section/);
        assert.equal(browser.focused, part);
        assert.equal(document.activeElement.attributes.tabindex, '-1');
    }
    const nowhere = await browserAt('#/packages/gone?used-by', shop());
    assert.doesNotMatch(nowhere.text, /no such section/, 'there is no such package, which is said');
    for (const short of ['#/issues?x', '#/start?x', '#/report?x']) assert.deepEqual([routeOf(short).view, routeOf(short).section], [short.slice(2, -2), 'x']);
});
