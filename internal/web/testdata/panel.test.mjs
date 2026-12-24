import assert from 'node:assert/strict';
import { test } from 'node:test';

import { all, browserAt, links, rows, text } from './dom.mjs';
import { addressOf, routeOf } from '../pages/js/route.mjs';
import { search } from '../pages/js/search.mjs';
import { failurePage, pageOf } from '../pages/js/views.mjs';

const pkg = (path, facts = {}) => ({
    path, name: path === '.' ? '.' : `./${path}`, import_path: path === '.' ? 'example.com/shop' : `example.com/shop/${path}`,
    volatility: { level: 'High', basis: '14 commits' }, functions: 3, types: 1,
    couplings_out: 0, couplings_in: 0, depends_on: [], depended_on_by: [], ...facts,
});

// A project with cmd/shop, internal/order, internal/order/tax and internal/store.
const shop = (changes = {}) => ({
    schema_version: 1, analyzer_version: '1.2.3', project: 'example.com/shop', grade_label: 'Healthy',
    summary: { health_grade: 'B', total_packages: 4, internal_couplings: 3, critical_issues: 0, high_issues: 0, medium_issues: 2, low_issues: 5 },
    grade_rationale: { summary: 'Driven by 2 medium issue(s).' },
    analysis_manifest: { notes: [{ area: 'wide-commits', description: '8 commits were left out.' }], blind_spots: [{ area: 'local-complexity', description: 'It is not looked for.' }] },
    packages: [
        pkg('cmd/shop', { couplings_out: 1, depends_on: [1] }),
        pkg('internal/order', { couplings_out: 2, couplings_in: 1, depends_on: [2, 3], depended_on_by: [0] }),
        pkg('internal/order/tax', { couplings_in: 1, depended_on_by: [1], volatility: { basis: 'no evidence' } }),
        pkg('internal/store', { couplings_in: 1, depended_on_by: [1] }),
    ],
    directories: [
        { path: '', packages: 4, couplings_out: 0, couplings_in: 0, depends_on: [], depended_on_by: [], entries: [{ label: 'cmd/shop', package: 0 }, { label: 'internal', directory: 1 }] },
        { path: 'internal', packages: 3, couplings_out: 0, couplings_in: 1, depends_on: [], depended_on_by: [{ package: 0, packages: 1 }], entries: [{ label: 'order', directory: 2 }, { label: 'store', package: 3 }] },
        { path: 'internal/order', packages: 2, couplings_out: 1, couplings_in: 1, depends_on: [{ package: 3, packages: 1 }], depended_on_by: [{ package: 0, packages: 1 }], entries: [{ label: '.', package: 1 }, { label: 'tax', package: 2 }] },
    ],
    ...changes,
});
const at = (panel, view, value) => pageOf(panel, { view, value }).content;

test('an address leads to its page and back', () => {
    for (const [view, value, address] of [
        ['overview', '', '#/'], ['unseen', '', '#/not-analyzed'], ['directory', 'internal/order', '#/directories/internal/order'],
        ['package', '.', '#/packages/.'], ['package', 'a b/c#?%', '#/packages/a%20b/c%23%3F%25'], ['search', 'a/b c', '#/search/a/b%20c'],
    ]) {
        assert.equal(addressOf(view, value), address);
        assert.deepEqual(routeOf(address), { view, value });
    }
    assert.deepEqual(routeOf(''), { view: 'overview', value: '' });
    for (const none of ['#/nothing', '#content', '#/packages/%']) assert.equal(routeOf(none).view, 'none');
});

test('the search has first what is nearest to what was written', () => {
    const packages = ['a/storage/driver', 'b/store', 'internal/store', 'restore', 'store', 'storekeeper'].map(path => pkg(path));
    const found = query => search(packages, query).map(each => each.path);
    assert.deepEqual(found('store'), ['store', 'b/store', 'internal/store', 'storekeeper', 'restore']);
    assert.deepEqual(found(' ./Internal/Store/ '), ['internal/store']);
    assert.deepEqual(found('driver stor'), ['a/storage/driver']);
    assert.deepEqual(found('nothing'), []);
});

test('the search finds an import path, and the name of the project does not find every package before those that have it', () => {
    const packages = ['cmd/shop', 'internal/order'].map(path => pkg(path));
    assert.deepEqual(search(packages, 'shop').map(each => each.path), ['cmd/shop']);
    assert.deepEqual(search(packages, 'example.com/shop/internal').map(each => each.path), ['internal/order']);
});

test('the first page has the grade with its reason, the counts, the packages and what was not analyzed', () => {
    const page = at(shop(), 'overview', '');
    const told = text(page);
    for (const want of ['example.com/shop', 'B', 'Healthy', 'Driven by 2 medium issue(s).', '4 packages', '3 couplings', 'Critical 0', 'High 0', 'Medium 2', 'Low 5',
        'Wide commits', '8 commits were left out.', 'Local complexity', 'It is not looked for.', '1.2.3']) assert.ok(told.includes(want), `${want} in ${told}`);
    assert.deepEqual(rows(page), ['Name | Depends on | Used by', 'cmd/shop | 1 | 0', 'internal/ 3 packages | 0 | 1']);
    assert.ok(links(page).includes('internal/ -> #/directories/internal'));
    assert.ok(links(page).includes('cmd/shop -> #/packages/cmd/shop'));
});

test('a project with no issue says that it is no proof, and what to do next', () => {
    const none = { ...shop().summary, critical_issues: 0, high_issues: 0, medium_issues: 0, low_issues: 0 };
    const told = text(at(shop({ summary: none }), 'overview', ''));
    assert.match(told, /No issue was found\. That is no proof that there is none/);
    assert.match(told, /golang-coupling --check/);
    assert.doesNotMatch(text(at(shop(), 'overview', '')), /No issue was found/);
});

test('a project with no coupling between its packages says so, and what to do next', () => {
    const alone = shop({ packages: [pkg('.')], directories: [{ ...shop().directories[0], packages: 1, entries: [{ label: '.', package: 0 }] }] });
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

test('a directory has what is in it and what it is tied to, and leads back', () => {
    const page = at(shop(), 'directory', 'internal/order');
    assert.deepEqual(rows(page), ['Name | Depends on | Used by', '. the package of this directory | 2 | 1', 'tax | 0 | 1']);
    assert.deepEqual(links(page), ['example.com/shop -> #/', 'internal -> #/directories/internal', '. -> #/packages/internal/order', 'tax -> #/packages/internal/order/tax',
        './internal/store -> #/packages/internal/store', './cmd/shop -> #/packages/cmd/shop']);
    assert.match(text(page), /Directory \.\/internal\/order\/ 2 packages/);
});

test('a package has its facts, what it depends on and what uses it', () => {
    const page = at(shop(), 'package', 'internal/order');
    const told = text(page);
    for (const want of ['Package ./internal/order', 'example.com/shop/internal/order', 'High', '14 commits', '3 functions, 1 type', 'Depends on 2 packages', 'Used by 1 package']) {
        assert.ok(told.includes(want), `${want} in ${told}`);
    }
    assert.deepEqual(links(page), ['example.com/shop -> #/', 'internal -> #/directories/internal', 'order -> #/directories/internal/order',
        './internal/order/tax -> #/packages/internal/order/tax', './internal/store -> #/packages/internal/store', './cmd/shop -> #/packages/cmd/shop']);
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
    assert.match(store, /Depends on Not known/);
    assert.doesNotMatch(store, /undefined|NaN|null|\b0\b/);
    assert.ok(rows(at(panel, 'directory', 'internal')).includes('store not analyzed | Not known | 1'));
    assert.match(text(at(panel, 'directory', 'internal')), /1 more package was not analyzed/);
});

test('a long list shows its start and then all of it', () => {
    const many = Array.from({ length: 30 }, (_, i) => pkg(`p${i}`));
    many.push(pkg('hub', { couplings_in: 30, depended_on_by: many.map((_, i) => i) }));
    const page = at(shop({ packages: many }), 'package', 'hub');
    assert.equal(links(page).filter(link => link.startsWith('./p')).length, 20);
    const [more] = all(page, 'button');
    assert.equal(text(more), 'Show all 30');
    more.listeners.click();
    assert.equal(links(page).filter(link => link.startsWith('./p')).length, 30);
    assert.equal(all(page, 'button').length, 0);
    assert.equal(text(document.activeElement), './p20');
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
    for (const [view, value] of [['package', 'gone'], ['directory', 'gone'], ['none', '']]) {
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

test('an analysis that does not arrive is told with what to do', () => {
    const page = failurePage('it answered 500', () => {});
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
    await browser.follow('#/packages/internal/order');
    assert.match(browser.text, /Package \.\/internal\/order/);
    assert.equal(browser.focused, 'h1');
    assert.deepEqual(browser.scrolled, [0]);
    assert.equal(document.title, './internal/order · example.com/shop · golang-coupling');
});

test('back shows the page before, where the browser had it', async () => {
    const browser = await browserAt('#/directories/internal', shop());
    await browser.follow('#/packages/internal/store');
    await browser.back();
    assert.match(browser.text, /Directory \.\/internal\//);
    assert.deepEqual(browser.scrolled, [0]);
});

test('the link to what was not analyzed leads to it', async () => {
    const browser = await browserAt('', shop());
    await browser.follow('#/not-analyzed');
    assert.equal(browser.focused, 'not-analyzed');
    assert.deepEqual(browser.scrolled, []);
});

test('writing in the search shows what it finds, says how many, and is one step of the history', async () => {
    const browser = await browserAt('#/directories/internal', shop());
    for (const words of ['o', 'or', 'order']) await browser.write(words);
    assert.equal(browser.hash, '#/search/order');
    assert.equal(browser.said, '2 packages match “order”');
    assert.equal(browser.focused, 'query');
    assert.equal(browser.entries, 2);
    await browser.enter();
    assert.equal(browser.hash, '#/packages/internal/order');
    assert.equal(browser.written, '');
    assert.equal(browser.focused, 'h1');
    await browser.back();
    assert.equal(browser.written, 'order');
    await browser.back();
    assert.match(browser.text, /Directory/);
    assert.equal(browser.written, '');
});

test('a search that is emptied or cleared gives back the page where it started', async () => {
    const browser = await browserAt('#/directories/internal', shop());
    await browser.write('order');
    await browser.write('');
    assert.match(browser.text, /Directory/);
    assert.equal(browser.focused, 'query');
    await browser.write('nothing');
    await browser.enter();
    assert.match(browser.text, /No package matches/);
    await browser.press('Clear the search');
    assert.match(browser.text, /Directory/);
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

test('an analysis that does not arrive is told, and trying again shows it', async () => {
    const browser = await browserAt('', new Error('Failed to fetch'), { status: 500 }, shop());
    assert.match(browser.text, /could not be loaded .*Failed to fetch/);
    assert.equal(browser.said, 'The analysis could not be loaded');
    await browser.press('Try again');
    assert.match(browser.text, /it answered 500/);
    await browser.press('Try again');
    assert.match(browser.text, /Healthy/);
});
