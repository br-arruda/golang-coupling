import assert from 'node:assert/strict';
import { cpSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { pathToFileURL } from 'node:url';

import { all, browserAt, links, text } from './dom.mjs';
import { inFrame, isInFrame } from './frame.mjs';
import { looksAlone, looksIn, ownLooksAt, ownLooksIn } from './looks.mjs';
import { tooWide } from './room.mjs';
import { pkg, shop } from './shop.mjs';
import { drawingFor, fileNameOf } from '../pages/js/couplings.mjs';
import { el } from '../pages/js/dom.mjs';
import { keepLooks, kindOf, linesOfName, pictureOf, placesIn } from '../pages/js/picture.mjs';
import { couplingsAddress, couplingsOf, routeOf, writeFor } from '../pages/js/route.mjs';
import { pageOf } from '../pages/js/views.mjs';

// What the server gives, which a test of the server holds.
const answers = JSON.parse(readFileSync(new URL('couplings.json', import.meta.url), 'utf8'));
const small = query => structuredClone(answers.small[query]);

const named = (...names) => names.map(name => ({ name, meaning: `What ${name} is` }));
const levels = {
    classification: named('Pain Zone', 'Not Classified', 'Global Complexity', 'Acceptable', 'Loose Coupling', 'High Cohesion'), strength: named('Intrusive', 'Functional', 'Model', 'Contract'),
    distance: named('Adjacent', 'Different'), volatility: named('High', 'Medium', 'Low', 'Not known'), issue: named('Cascading Change Risk', 'Global Complexity', 'Hidden Coupling'),
};

/** The document of the project that has the couplings of an answer. */
function panelOf({ nodes, couplings, ends }) {
    const of = kind => ends.nodes.map(at => nodes[at]).filter(node => node.kind === kind);
    const [packages, modules] = [of('package'), of('module')];
    return shop({
        packages: packages.map(({ path, not_read: notRead }, i) => pkg(path, notRead ? { not_read: true, volatility: {}, couplings_out: undefined } : { couplings_out: i, couplings_in: 2 })),
        modules: modules.map(({ path }) => ({ path, versions: 'version: v0.1.0' })),
        couplings: couplings.map(({ from, to }) => ({ source: packages.indexOf(nodes[from]), ...(nodes[to].kind === 'module' ? { module: modules.indexOf(nodes[to]) } : { target: packages.indexOf(nodes[to]) }) })),
        levels, start: { ranking: { packages: [], total: 0 }, changed_together: { total: 0, lists: [], pairs: [], notes: [] } },
    });
}
const panel = panelOf(small('modules=shown'));

const byClass = (node, name) => node.querySelectorAll(`.${name}`);
async function drawnAt(query, { chosen = null, open, isNarrow, section = '', graph = small(query), load } = {}) {
    const places = await placesIn(graph, load);
    return pageOf(panel, { view: 'couplings', value: query, chosen, section }, open, undefined, { told: graph, places }, { isNarrow });
}
const pictureIn = page => byClass(page.content, 'picture')[0];
const linesIn = page => pictureIn(page).querySelectorAll('.wide')[0].querySelectorAll('.tie');
const boxesIn = page => pictureIn(page).querySelectorAll('.wide')[0].querySelectorAll('.box');
const titles = page => all(page.content, 'h2').filter(title => !title.parent.attributes['aria-label']).map(text);

test('an address has the part, the filters and what is chosen, and leads back to them', () => {
    for (const [asked, chosen, section, address] of [
        ['', null, '', '#/couplings/'], ['directory=pkg%2Fchart&strength=Model', null, '', '#/couplings/?directory=pkg%2Fchart&strength=Model'],
        ['volatility=Not+known', { chosen: 'a b/c&d' }, '', '#/couplings/?volatility=Not+known&chosen=a+b%2Fc%26d'],
        ['', { from: 'a', to: 'x.io/sql' }, 'picture', '#/couplings/?from=a&to=x.io%2Fsql&section=picture'],
    ]) {
        assert.equal(couplingsAddress(asked, chosen ?? {}, section), address);
        assert.deepEqual(routeOf(address), { view: 'couplings', value: asked, chosen, section });
    }
    assert.equal(routeOf('#/couplings').view, 'couplings');
    assert.equal(couplingsOf('package', '.'), '#/couplings/?package=.');
});

test('the picture has one line for each pair that the server says to draw, of the kind of its classification', async () => {
    const graph = small('');
    const page = await drawnAt('');
    const lines = linesIn(page);
    assert.equal(lines.length, graph.picture.couplings.length);
    graph.picture.couplings.forEach((at, i) => {
        const coupling = graph.couplings[at];
        const { class: looks, href } = lines[i].attributes;
        assert.equal(looks, `tie ${kindOf(coupling)}`);
        assert.deepEqual(routeOf(href).chosen, { from: graph.nodes[coupling.from].path, to: graph.nodes[coupling.to].path });
        assert.equal(byClass(lines[i], 'head').length, coupling.history ? 0 : 1, 'what only the history ties has no arrow');
    });
    assert.deepEqual(graph.couplings.map(kindOf), ['not-classified', 'loose-coupling', 'loose-coupling', 'loose-coupling', 'history']);
    assert.deepEqual(boxesIn(page).map(box => box.attributes.class), ['box package', 'box package', 'box package not-read', 'box package', 'box package']);
});

test('the key says in words each kind of line and of box that is in the picture, and no other', async () => {
    const keyAt = async query => all(byClass(pictureIn(await drawnAt(query)), 'key')[0], 'li').map(text);
    const history = 'Only in the history: no code ties the two, and the same commits changed them';
    assert.deepEqual(await keyAt(''), ['Not Classified: What Not Classified is', 'Loose Coupling: What Loose Coupling is', history, 'A package that was not analyzed']);
    assert.deepEqual(await keyAt('issue=Hidden+Coupling'), [history]);
    assert.ok((await keyAt('modules=shown')).includes('A module outside the project'));
});

test('the list has all that the server gives, in its order and its groups, with its numbers', async () => {
    for (const query of ['', 'modules=shown', 'directory=internal%2Forder', 'package=internal%2Fstore', 'package=internal%2Fstore%2Fgone']) {
        const graph = small(query);
        const { content } = await drawnAt(query);
        const sections = [...graph.groups, ...(graph.beyond.count ? [{ title: 'With the rest of the project', ...graph.beyond }] : []), graph.ends];
        const told = titles({ content });
        for (const { title, count: number, text: words } of sections) {
            assert.ok(told.includes(`${title} ${number}`), `${title} ${number} in ${told}`);
            assert.ok(text(content).includes(words), words);
        }
        const rows = byClass(content, 'ties').flatMap(list => all(list, 'a')).map(row => routeOf(row.attributes.href).chosen);
        const pair = ({ from, to }) => ({ from: graph.nodes[from].path, to: graph.nodes[to].path });
        assert.deepEqual(rows, [...graph.groups.flatMap(({ couplings }) => couplings.map(at => pair(graph.couplings[at]))), ...graph.beyond.couplings.map(pair)]);
    }
});

test('a row says in words how strong a coupling is, and of a pair of the history that no code ties it', async () => {
    const rows = all((await drawnAt('')).content, 'a').map(text);
    assert.ok(rows.includes('./internal/order → ./internal/store Balance score 0.00 · Not Classified · Strength Functional · distance Different · volatility not known · 2 references · issue: Global Complexity, High'), rows.join('\n'));
    assert.ok(rows.includes('./internal/order/tax and ./internal/store Only in the history · issue: Hidden Coupling, Medium'));
    const ofPackage = (await drawnAt('package=internal%2Fstore')).content;
    assert.ok(all(ofPackage, 'a').map(text).includes('./internal/order Not Classified · Strength Functional · distance Different · volatility not known · 2 references · issue: Global Complexity, High'), 'the title says the other end');
    assert.deepEqual(titles({ content: ofPackage }).filter(title => /Depends|Used|together/.test(title)), ['Depends on 1', 'Used by 1', 'Changed together, with no code between them 1']);
});

test('a row shows its score where the scores of its list differ, and else the text before the list says the one that all have', async () => {
    const rowsOf = ({ content }, i = 0) => all(byClass(content, 'ties')[i], 'li').map(text);
    const whole = await drawnAt('');
    assert.deepEqual(rowsOf(whole).map(row => row.match(/Balance score \d\.\d\d/)?.[0]), ['Balance score 0.00', 'Balance score 1.00', 'Balance score 1.00', 'Balance score 1.00']);
    assert.match(text(whole.content), /Couplings of the code 4 1 of the 4 has a balance score below 1\.00, the best there is, and comes first\./);
    const same = await drawnAt('', { graph: answers.large[''] });
    assert.match(text(same.content), /All 85 have the balance score 1\.00, the best there is: the strongest first,/);
    assert.ok(rowsOf(same).every(row => !row.includes('Balance score')));
});

test('each filter has its values with what each would show, and what they leave out is said with the way back to it', async () => {
    const { content } = await drawnAt('strength=Contract');
    const [filters] = byClass(content, 'filters');
    assert.equal(text(all(filters, 'summary')[0]), 'Filters: strength Contract');
    for (const want of ['Contract 2 -> #/couplings/?strength=Contract', 'All 5 -> #/couplings/', 'Not known 0', 'Shown 3 -> #/couplings/?modules=shown&strength=Contract']) {
        assert.ok(want.endsWith(' 0') ? text(filters).includes(want) : links(filters).includes(want), `${want} in ${links(filters)}`);
    }
    assert.equal(text(byClass(content, 'left-out')[0]), 'The filters leave out 3 of 5 couplings. Take the filters away 2 couplings to modules outside the project are not here. Show the modules');
    assert.ok(links(byClass(content, 'left-out')[0]).includes('Take the filters away -> #/couplings/'));
    assert.equal(text(all((await drawnAt('')).content, 'summary')[0]), 'Filters: none');
});

test('filters that leave nothing say so, with the way back, and draw nothing', async () => {
    const { content, said } = await drawnAt('strength=Intrusive');
    assert.equal(said, 'No coupling is here, so there is no picture.');
    assert.match(text(content), /No coupling is here, so there is no picture\..*The filters leave out 5 of 5 couplings\. Take the filters away/);
    assert.equal(pictureIn({ content }), undefined);
    assert.ok(!text(content).includes('Save the picture'));
});

test('before a choice the page says what to choose, and only from what it has', async () => {
    const hint = async (...asked) => text(byClass((await drawnAt(...asked)).content, 'is-empty')[0]);
    assert.equal(await hint(''), 'Choose a coupling or a package, in the picture or in the list, to see here what is known of it.');
    assert.equal(await hint('strength=Intrusive'), 'Choose a package, in the list, to see here what is known of it.');
    assert.equal(await hint('', { graph: answers.large[''] }), 'Choose a coupling or a package, in the list, to see here what is known of it.');
});

test('the filters that are chosen are named as in the rest of the page', async () => {
    const graph = small('issue=Hidden+Coupling');
    const chosen = (name, value) => { graph.filters.find(each => each.name === name).chosen = value; };
    const told = async () => text(all((await drawnAt('', { graph })).content, 'summary')[0]);
    chosen('strength', 'Intrusive');
    assert.equal(await told(), 'Filters: issue Hidden Coupling, strength Intrusive');
    chosen('issue', 'any');
    chosen('modules', 'shown');
    assert.equal(await told(), 'Filters: with an issue, strength Intrusive, modules outside the project shown');
});

test('on a narrow screen the list is before the picture, which a link leads to, in the order of the page', async () => {
    const [wide, narrow] = [titles(await drawnAt('')), titles(await drawnAt('', { isNarrow: true }))];
    assert.ok(wide.indexOf('Picture') < wide.indexOf('Couplings of the code 4'));
    assert.ok(narrow.indexOf('Picture') > narrow.indexOf('Packages 6'));
    assert.ok(links((await drawnAt('', { isNarrow: true })).content).includes('The picture -> #/couplings/?section=picture'));
});

test('nothing of the page is wider than a narrow screen', async () => {
    for (const [query, chosen] of [['', { from: 'internal/order', to: 'internal/store' }], ['modules=shown', { chosen: 'internal/store' }]]) {
        const { content } = await drawnAt(query, { chosen, isNarrow: true, open: ['filters'] });
        el('main', null, content);
        for (const screen of [320, 390, 600]) assert.deepEqual(tooWide(content, screen), [], `${query} at ${screen} px`);
    }
});

test('a large project has no picture and says why, then the directories, with those that have one told from the others', async () => {
    const graph = answers.large[''];
    const { content } = await drawnAt('', { graph });
    assert.equal(pictureIn({ content }), undefined);
    const [closer] = byClass(content, 'closer');
    assert.equal(text(closer), 'Choose a part to see its picture 85 couplings would make a picture that nobody can follow: it has at most 60. Choose a directory that has one, or find a package with the search. '
        + './a/ 25 packages, 24 couplings: has a picture ./b/ 25 packages, 61 couplings: too many for a picture ./c/ 25 packages, no coupling here');
    assert.match(text((await drawnAt('directory=b', { graph: answers.large['directory=b'] })).content), /There is no directory below this one to choose\./);
});

// The list is what the page is for, and what stands in for the picture is after its first rows.
test('where no picture is drawn the list comes first at every width, and a link at the top leads to why and to the parts that have one', async () => {
    const failed = { load: () => Promise.reject(new Error('Failed to fetch')) };
    for (const isNarrow of [false, true]) {
        for (const [query, more, words, section] of [
            ['', { graph: answers.large[''] }, 'Why there is no picture, and the parts that have one', 'closer'],
            ['directory=b', { graph: answers.large['directory=b'] }, 'Why there is no picture', 'closer'],
            ['', failed, 'Why there is no picture', 'picture'],
        ]) {
            const { content } = await drawnAt(query, { ...more, isNarrow });
            const told = titles({ content });
            assert.match(told[0], /^Couplings of the code/, told.join(', '));
            const after = all(content, 'h2').filter(title => !title.parent.attributes['aria-label'])[1];
            assert.equal(after.attributes.id, section, 'it follows the first rows');
            assert.ok(links(all(content, 'header')[0]).includes(`${words} -> ${couplingsAddress(query, {}, section)}`), links(all(content, 'header')[0]).join('\n'));
            const before = all(content, 'section')[0].children.map(child => child.tag);
            assert.deepEqual(before.slice(0, 3), ['h2', 'p', 'ul'], 'the title of the list, one text, and its rows');
        }
    }
    assert.ok(!links((await drawnAt('strength=Intrusive')).content).some(link => link.startsWith('Why there is no picture')), 'with no coupling there is nothing to draw');
});

test('what is chosen is told beside the picture and the list, and marked in both', async () => {
    const page = await drawnAt('', { chosen: { from: 'internal/order', to: 'internal/store' } });
    const [about] = byClass(page.content, 'chosen');
    const told = text(about);
    for (const want of ['./internal/order → ./internal/store', 'Not Classified', 'Strength Functional What Functional is', 'Volatility Not known What Not known is', 'References 2']) assert.ok(told.includes(want), `${want} in ${told}`);
    assert.ok(links(about).includes('See the issue: Global Complexity, High -> #/issue/a1'));
    assert.ok(links(about).includes('Close -> #/couplings/'));
    assert.equal(byClass(pictureIn(page), 'is-chosen').length, 1);
    assert.deepEqual(all(page.content, 'a').filter(link => link.attributes['aria-current'] === 'true').map(link => routeOf(link.attributes.href).chosen), [{ from: 'internal/order', to: 'internal/store' }]);
    const node = await drawnAt('', { chosen: { chosen: 'internal/store' } });
    assert.equal(byClass(pictureIn(node), 'is-chosen').length, 4, 'a package is marked with its three lines');
    assert.match(text(byClass(node.content, 'chosen')[0]), /Used by 2 packages/);
    const hidden = text(byClass((await drawnAt('', { chosen: { from: 'internal/order/tax', to: 'internal/store' } })).content, 'chosen')[0]);
    assert.match(hidden, /Only in the history What Hidden Coupling is/);
    assert.doesNotMatch(hidden, /Strength|Volatility/);
});

test('a choice leads to the picture at every width, or says why the picture does not have it', async () => {
    const hub = answers.hub['package=in%2Fhub'];
    const ofHub = panelOf(hub);
    const first = 'Not in the picture, which has only the first 20 of the 22 that depend on ./in/hub.';
    const inside = 'Not in the picture, which has only the couplings inside ./internal/.';
    for (const [graph, chosen, why] of [
        [small(''), { from: 'internal/order', to: 'internal/store' }], [small(''), { chosen: 'internal/store' }],
        [small(''), { chosen: 'tools' }, 'It has no coupling here, so the picture does not have it.'],
        [small('directory=internal'), { from: 'internal/order', to: 'internal/store' }],
        [small('directory=internal'), { from: 'cmd/shop', to: 'internal/order' }, inside],
        [small('directory=internal'), { chosen: 'cmd/shop' }, inside],
        [hub, { from: 'a19', to: 'in/hub' }], [hub, { chosen: 'a19' }], [hub, { from: 'in/hub', to: 'b00' }],
        [hub, { from: 'a20', to: 'in/hub' }, first], [hub, { chosen: 'a21' }, first],
        [small('package=tools'), { chosen: 'tools' }, 'It has no coupling here.'],
    ]) {
        for (const isNarrow of [false, true]) {
            const page = pageOf(graph === hub ? ofHub : panel, { view: 'couplings', value: graph.query, chosen, section: '' }, [], undefined, { told: graph, places: await placesIn(graph) }, { isNarrow });
            const what = `${graph.query} ${JSON.stringify(chosen)}`;
            const [about] = byClass(page.content, 'deep')[0].children;
            if (why) assert.equal(text(about), why, what);
            else assert.deepEqual(links(about), [`See it in the picture -> ${couplingsAddress(graph.query, chosen, 'picture')}`], what);
            const [title] = all(byClass(page.content, 'topic')[0], 'h2');
            assert.deepEqual(title.attributes['aria-describedby'], why && pictureIn(page) ? about.attributes.id : undefined, `${what}: the title that gets the focus is read with why`);
            assert.equal(!why, pictureIn(page) !== undefined && byClass(pictureIn(page), 'is-chosen').length > 0, `${what}: a link leads only to what is marked`);
        }
    }
});

test('the link above to the picture is not there while the picture does not have what is chosen, and nothing of the page moves', async () => {
    const graph = answers.hub['package=in%2Fhub'];
    const above = async chosen => {
        const page = pageOf(panelOf(graph), { view: 'couplings', value: graph.query, chosen, section: '' }, [], undefined, { told: graph, places: await placesIn(graph) }, { isNarrow: true });
        return all(byClass(page.content, 'numbers')[0], 'a').map(link => [text(link), link.attributes.href !== undefined, link.attributes.class]);
    };
    // It is between two others: alone in the last line of a narrow screen it would leave one with nothing in it.
    const [whole, its] = [['The whole project', true, undefined], ['The page of this package', true, undefined]];
    for (const chosen of [null, { from: 'a19', to: 'in/hub' }]) assert.deepEqual(await above(chosen), [whole, ['The picture', true, undefined], its]);
    assert.deepEqual(await above({ from: 'a20', to: 'in/hub' }), [whole, ['The picture', false, 'away'], its]);
    for (const width of [390, 1280]) {
        const own = ownLooksAt(width);
        const [seen, away] = [{ href: '#/' }, { class: 'away' }].map(attributes => el('p', { class: 'numbers' }, el('a', attributes)).children[0]);
        assert.deepEqual([seen, away].map(link => own(link, 'visibility')), [undefined, 'hidden']);
        for (const looks of ['display', 'padding', 'min-width', 'line-height']) assert.equal(own(away, looks), own(seen, looks), looks);
    }
});

test('from the last row of a page the choice leads to its ends in the picture, and the way back to the row', async () => {
    const query = 'modules=shown&package=internal%2Fstore';
    const graph = small(query);
    for (const [screen, width, end] of [[1280, 838, 800], [390, 356, 440]]) {
        const browser = await opened('#/');
        const ROW = 4000;
        const START = screen === 1280 ? 400 : 6000;
        const inPicture = inFrame(width, START);
        browser.lays(node => {
            if (node.tag === 'aside' && screen === 390) return { top: end, bottom: 800 };
            if (node.attributes.id === 'picture') return { top: START - 60 - scrollY, bottom: START - 34 - scrollY, reach: () => scrollTo(0, START - 76) };
            if (node.tag === 'a' && node.parent?.tag === 'li' && !node.attributes.class) return { top: ROW - scrollY, bottom: ROW + 36 - scrollY };
            return inPicture(node);
        });
        await browser.turnTo(screen);
        await go(browser, couplingsAddress(query));
        for (const { from, to } of graph.picture.couplings.map(at => graph.couplings[at])) {
            const chosen = { from: graph.nodes[from].path, to: graph.nodes[to].path };
            scrollTo(0, ROW - 300);
            await browser.follow(couplingsAddress(graph.query, chosen));
            const before = browser.scroll;
            const isIn = () => [from, to].map(at => browser.element('.picture').querySelector('.wide').querySelectorAll('.box').find(({ attributes }) => attributes.href === couplingsAddress(graph.query, { chosen: graph.nodes[at].path })).getBoundingClientRect())
                .every(({ left, right, top, bottom }) => left >= 0 && right <= width && top >= 0 && bottom <= end);
            assert.ok(!isIn(), `${screen}: the picture is out of the screen at the row`);
            await browser.touch(browser.element('.deep').querySelector('a'));
            assert.ok(isIn(), `${screen} ${JSON.stringify(chosen)}`);
            assert.equal(browser.element('.topic').querySelector('h2').textContent.length > 0, true, 'the choice stays');
            await browser.back();
            assert.equal(browser.scroll, before);
            await browser.key('Escape');
        }
    }
});

// The link is a flex box, for its row to be as high as one: each child of it would be a column.
test('a link that is a row has its text in one piece, however many parts its path has', async () => {
    const long = 'pkg/registry/apis/provisioning/webhooks/pullrequest';
    const graph = structuredClone(small(''));
    Object.assign(graph.nodes[graph.couplings[0].from], { path: long, name: `./${long}` });
    const pages = [
        await drawnAt('', { graph, chosen: { from: long, to: graph.nodes[graph.couplings[0].to].path } }),
        await drawnAt('directory=internal%2Forder', { chosen: { chosen: 'tools' } }), await drawnAt('strength=Contract'), pageOf(panel, { view: 'overview', value: '' }),
    ];
    const rows = pages.flatMap(({ content }) => ['ways', 'left-out'].flatMap(name => byClass(content, name))).flatMap(list => all(list, 'a'));
    assert.ok(rows.some(row => text(row) === `See only the couplings of ./${long}`));
    for (const row of rows) assert.equal(row.children.length, 1, text(row));
});

/** A length of the stylesheet, in pixels: "8px", or a calc of some. */
const pixels = value => (value === undefined ? 0 : Function(`return ${value.replace(/calc|px/g, '')}`)());

/** The links that are rows of these pages, but for those of a table of the report, which has more in a row. */
async function rowsOfPages() {
    const chosen = { from: 'internal/order', to: 'internal/store' };
    const pages = [
        ...['', 'package=internal%2Fstore', 'directory=internal%2Forder'].map(query => drawnAt(query, { chosen: query ? undefined : chosen })), drawnAt('', { isNarrow: true }), drawnAt('', { graph: answers.large[''] }),
        ...[['overview', ''], ['package', 'internal/order'], ['directory', 'internal'], ['start', '']].map(([view, value]) => pageOf(shop(), { view, value, section: '' })),
    ];
    const lists = (await Promise.all(pages)).flatMap(({ content }) => {
        el('main', null, content);
        return [...byClass(content, 'ways'), ...byClass(content, 'numbers'), ...all(content, 'nav').filter(nav => nav.attributes['aria-label'] === 'Project'), ...byClass(content, 'list')];
    });
    return lists.flatMap(list => all(list, 'a'));
}

test('a link that is a row has 8 px above and below its text, however many lines it takes, and one line is as high as any row of its place', async () => {
    const rows = await rowsOfPages();
    for (const want of ['See only the couplings of ./internal/order', 'See the couplings between the packages', 'See its couplings, and how strong each is', 'See the couplings inside this directory', 'Why there is no picture, and the parts that have one']) {
        assert.ok(rows.some(row => text(row) === want), want);
    }
    for (const [width, high] of [[390, 44], [767, 44], [768, 36], [1280, 36]]) {
        const [own, looks] = [ownLooksAt(width), looksIn('light', width)];
        for (const row of rows) {
            const [above] = own(row, 'padding').match(/calc\(.*\)(?= )|\S+/);
            const line = looks(row).getPropertyValue('line-height') ?? '24px';
            assert.ok(pixels(above) >= 8, `${text(row)} at ${width} px: ${above}`);
            if (row.querySelector('.kind')) continue; // what a coupling or an issue is has a line of its own below its names
            // What is chosen has names of many lines, which have the 24 px of the text around them, and so one line has 40.
            const isInPanel = Boolean(row.closest('aside'));
            assert.equal(line, isInPanel || width < 768 ? '24px' : '20px', `${text(row)} at ${width} px`);
            assert.equal(Math.max(pixels(own(row, 'min-height')), pixels(line) + 2 * pixels(above)), isInPanel ? Math.max(high, 40) : high, `${text(row)} at ${width} px`);
        }
    }
});

test('what a coupling or an issue is keeps the height of its lines, whose names are links as those of the other lists', () => {
    for (const kind of ['issues', 'ties']) {
        const row = el('a', null, el('span', { class: 'ends' }));
        el('main', null, el('ul', { class: `list ${kind}` }, el('li', null, row)));
        for (const width of [390, 1280]) assert.equal(looksIn('light', width)(row.children[0]).getPropertyValue('line-height'), '1.5');
    }
});

// The line below a link does not go into a piece of it that is a box in the line, as those of a path are on a narrow screen.
test('every piece of a path in a link is underlined as the rest of the link, at every width', async () => {
    const chosen = { from: 'internal/order', to: 'internal/store' };
    const { content } = await drawnAt('', { chosen });
    el('main', null, content);
    const links = [...byClass(content, 'ways').flatMap(list => all(list, 'a')), ...['wide', 'report'].map(name => {
        const link = el('a', null, el('span', { class: 'part' }, 'pkg/'));
        el('main', null, el('div', { class: name }, link));
        return link;
    })];
    const pieces = links.flatMap(link => byClass(link, 'part'));
    assert.ok(pieces.length > 4);
    for (const width of [390, 767, 768, 1280]) {
        const own = ownLooksAt(width);
        for (const piece of pieces) {
            const isBox = own(piece, 'display') === 'inline-block';
            assert.equal(isBox, width < 768);
            if (isBox) assert.equal(own(piece, 'text-decoration'), 'underline', `${text(piece)} at ${width} px`);
        }
    }
    const [title] = byClass(content, 'topic');
    for (const piece of byClass(title, 'part')) assert.equal(ownLooksAt(390)(piece, 'text-decoration'), undefined, 'the name of what is chosen is no link');
});

test('two links that are rows, one below the other, have 8 px between them', () => {
    for (const width of [390, 1280]) {
        const gapOf = name => ownLooksAt(width)(el('div', { class: name }), 'gap');
        assert.deepEqual(['ways', 'numbers'].map(gapOf), ['8px', '8px 24px']);
        assert.equal(ownLooksAt(width)(el('div', { class: 'ways' }), 'display'), 'grid');
    }
});

test('an address that names what is not here says so in true words, with where it is', async () => {
    for (const [query, chosen, want, link] of [
        ['', { chosen: 'nothing' }, '"nothing" is not in this analysis.'],
        ['', { from: 'x', to: 'y' }, '"x" and "y" are not in this analysis.'],
        ['', { from: 'x', to: 'x' }, '"x" is not in this analysis.'],
        ['', { from: 'tools', to: 'a b/c' }, '"a b/c" is not in this analysis.'],
        ['directory=internal%2Forder', { chosen: 'tools' }, './tools is in the project, and has no coupling here.', 'See the couplings of ./tools -> #/couplings/?package=tools'],
        ['', { chosen: 'x.io/sql' }, 'x.io/sql is a module outside the project, and no coupling with it is here.'],
        ['', { from: 'tools', to: 'cmd/shop' }, 'The project has no coupling ./tools → ./cmd/shop.'],
        ['strength=Contract', { from: 'internal/order', to: 'internal/store' }, 'The coupling ./internal/order → ./internal/store is in the project, and not here.',
            'See it among those of its package -> #/couplings/?package=internal%2Forder&from=internal%2Forder&to=internal%2Fstore'],
        ['', { from: 'cmd/shop', to: 'x.io/sql' }, 'The coupling ./cmd/shop → x.io/sql is in the project, and not here.',
            'See it among those of its package -> #/couplings/?package=cmd%2Fshop&modules=shown&from=cmd%2Fshop&to=x.io%2Fsql'],
        ['', { from: 'cmd/shop', to: '' }, 'The address names one end of a coupling, ./cmd/shop, and not the other.'],
    ]) {
        const page = await drawnAt(query, { chosen });
        const [notice] = byClass(page.content, 'notice');
        assert.ok(text(notice).startsWith(want), `${text(notice)}, want ${want}`);
        assert.deepEqual(links(notice), link ? [link] : []);
        assert.ok(page.said.startsWith(want));
        assert.deepEqual(byClass(page.content, 'chosen').map(each => each.attributes.class), ['chosen is-empty']);
    }
    const tools = await drawnAt('', { chosen: { chosen: 'tools' } });
    assert.match(text(byClass(tools.content, 'chosen')[0]), /^\.\/tools Close It has no coupling here, so the picture does not have it\./, 'a package of the part is told, though it has none');
});

test('with no library the page says what to do, and has all the rest', async () => {
    const page = await drawnAt('', { load: () => Promise.reject(new Error('Failed to fetch')) });
    assert.match(text(pictureIn(page)), /^Picture The picture could not be drawn, .*did not load \(Failed to fetch\)\. The list has every coupling of it\..*load this page again\.$/);
    assert.equal(all(byClass(page.content, 'ties')[0], 'a').length, 4);
    assert.ok(!text(page.content).includes('Save the picture'));
});

test('when the file of the library is not there, only the picture is missing', async () => {
    const pages = mkdtempSync(join(tmpdir(), 'pages-'));
    try {
        cpSync(new URL('../pages', import.meta.url), pages, { recursive: true });
        rmSync(join(pages, 'lib'), { recursive: true });
        const [views, picture] = await Promise.all(['views', 'picture'].map(name => import(pathToFileURL(join(pages, 'js', `${name}.mjs`)))));
        const graph = small('');
        const places = await picture.placesIn(graph);
        assert.match(places.why, /dagre/);
        const couplings = views.pageOf(panel, { view: 'couplings', value: '', chosen: null, section: '' }, [], undefined, { told: graph, places });
        assert.match(text(couplings.content), /Couplings of the code 4 .*The picture could not be drawn/);
        for (const [view, value] of [['overview', ''], ['directory', 'internal'], ['package', 'tools'], ['issues', ''], ['issue', 'worst'], ['start', ''], ['search', 'order']]) {
            assert.ok(text(views.pageOf(panel, { view, value, section: '' }).content).length > 20, view);
        }
    } finally {
        rmSync(pages, { recursive: true });
    }
});

test('every number of the page is one that the server gave, and nothing is put in another order', async () => {
    const graph = answers.large['directory=b'];
    const told = structuredClone(graph);
    told.groups[0].count = 1234;
    told.ends.count = 5678;
    told.filters[1].values[3].count = 4321;
    told.summary = 'What the server says.';
    told.groups[0].couplings.reverse();
    const page = await drawnAt('directory=b', { graph: told });
    const words = text(page.content);
    for (const want of ['Couplings of the code 1234', 'Show all 1234', 'Packages 5678', 'Show all 5678', 'Model 4321', 'What the server says.']) assert.ok(words.includes(want), want);
    const [first] = all(byClass(page.content, 'ties')[0], 'a').map(row => routeOf(row.attributes.href).chosen);
    const last = graph.couplings.at(-1);
    assert.deepEqual(first, { from: graph.nodes[last.from].path, to: graph.nodes[last.to].path });
    for (const name of ['couplings', 'picture', 'layers']) {
        assert.doesNotMatch(readFileSync(new URL(`../pages/js/${name}.mjs`, import.meta.url), 'utf8'), /\.(?:sort|toSorted|reduce)\(/, name);
    }
});

// A saved file has no stylesheet. So what each part of it looks like alone is held against what it looks like on the page.
test('a saved picture looks alone as the one of the page: its lines, its boxes and its key, in both themes', async () => {
    const graph = small('modules=shown');
    graph.couplings.forEach((coupling, i) => { if (!coupling.history && coupling.classification) coupling.classification = levels.classification[i % 6].name; });
    const places = await placesIn(graph);
    const NAMES = { path: ['fill', 'stroke', 'stroke-width', 'stroke-dasharray', 'stroke-linecap'], rect: ['fill', 'stroke', 'stroke-width', 'stroke-dasharray'], text: ['fill', 'font-size', 'font-weight', 'font-family'] };
    const partsOf = (drawing, looks) => drawing.querySelectorAll('*').filter(({ tag }) => NAMES[tag]).map(part => `${part.tag} ${NAMES[part.tag].map(name => looks(part).getPropertyValue(name)).join(' | ')}`);
    const saved = {};
    for (const theme of ['light', 'dark']) {
        const drawing = drawingFor(panel, graph, places);
        el('body', null, el('main', null, drawing));
        const onThePage = partsOf(drawing, looksIn(theme));
        const kinds = drawing.querySelectorAll('*').filter(({ attributes }) => /^(sample )?tie /.test(attributes.class ?? '')).map(tie => tie.attributes.class);
        const [key, lines] = [kinds.filter(kind => kind.startsWith('sample ')), kinds.filter(kind => !kind.startsWith('sample '))];
        assert.deepEqual(new Set(key.map(kind => kind.slice('sample '.length))), new Set(lines), 'a sample for each kind of line');
        const heads = all(drawing, 'path').map(({ attributes }) => attributes.class === 'head');
        const alone = keepLooks(drawing, looksIn(theme));
        alone.parent = undefined;
        assert.deepEqual(partsOf(alone, looksAlone), onThePage);
        assert.ok(alone.querySelectorAll('*').every(({ attributes }) => attributes.class === undefined && attributes.style === undefined));
        all(alone, 'path').forEach(({ attributes: { fill, stroke } }, i) => assert.match(heads[i] ? fill : stroke, /^#[0-9a-f]{6}$/, heads[i] ? 'a head is filled' : 'a line has a stroke'));
        for (const { attributes: { fill } } of all(alone, 'rect')) assert.notEqual(fill, 'rgb(0, 0, 0)');
        saved[theme] = partsOf(alone, looksAlone);
    }
    assert.notDeepEqual(saved.light, saved.dark);
});

test('the drawing for a file is whole and says what it shows', async () => {
    const graph = small('strength=Contract');
    const drawing = drawingFor(panel, graph, await placesIn(graph));
    const words = text(drawing);
    for (const want of ['The couplings of the whole project', 'shop', '2 couplings between 3 packages.', 'Filters. Strength: Contract.', 'Loose Coupling: What Loose Coupling is', './internal/order']) assert.ok(words.includes(want), `${want} in ${words}`);
    assert.equal(all(drawing, 'a').length, 0);
    assert.equal(fileNameOf({}, small('directory=internal%2Forder')), 'couplings-internal-order');
    assert.equal(fileNameOf({}, graph), 'couplings');
});

/** Points along a line of a picture, near enough to each other for none of it to be missed. */
function pointsAlong(d) {
    const numbers = d.match(/-?[\d.]+/g).map(Number);
    const given = numbers.flatMap((x, i) => (i % 2 ? [] : [[x, numbers[i + 1]]]));
    const along = [given.shift()];
    for (const [step] of d.matchAll(/[QL]/g)) {
        const start = along.at(-1);
        if (step === 'L') { along.push(given.shift()); continue; }
        const [turn, end] = given.splice(0, 2);
        for (let t = 0.05; t < 1.01; t += 0.05) along.push([0, 1].map(axis => (1 - t) ** 2 * start[axis] + 2 * t * (1 - t) * turn[axis] + t ** 2 * end[axis]));
    }
    return along;
}

// Real pictures, whose lines go around boxes. The widest that is drawn along a line is what a pointer finds, 14 px.
test('no line of a picture leaves it, with its whole width', async () => {
    const pictures = JSON.parse(readFileSync(new URL('pictures.json', import.meta.url), 'utf8'));
    for (const [name, { nodes, couplings }] of Object.entries(pictures)) {
        const graph = { nodes, couplings, picture: { couplings: couplings.map((_, i) => i) } };
        const told = (_, looks, parts) => el('g', { class: looks }, parts);
        const drawing = pictureOf(graph, await placesIn(graph), { line: told, box: told });
        const [left, top, width, height] = drawing.attributes.viewBox.split(' ').map(Number);
        assert.deepEqual([drawing.attributes.width, drawing.attributes.height].map(Number), [width, height]);
        for (const line of byClass(drawing, 'touch')) {
            for (const [x, y] of pointsAlong(line.attributes.d)) {
                assert.ok(x - 7 >= left && x + 7 <= left + width && y - 7 >= top && y + 7 <= top + height, `${name}: ${x.toFixed(0)}, ${y.toFixed(0)} in ${drawing.attributes.viewBox}`);
            }
        }
        for (const { attributes: { x, y, width: wide, height: high } } of all(drawing, 'rect')) {
            assert.ok(Number(x) >= 0 && Number(y) >= 0 && Number(x) + Number(wide) <= left + width && Number(y) + Number(high) <= top + height, name);
        }
    }
});

test('a name is in two lines, the directories and what it is called, with its version', () => {
    const lines = name => linesOfName({ path: name, name });
    assert.deepEqual(lines('./pkg/chart/v2/loader'), ['./pkg/chart/v2/', 'loader']);
    assert.deepEqual(lines('github.com/spf13/cobra/v2'), ['github.com/spf13/', 'cobra/v2']);
    for (const one of ['./cmd', 'sql']) assert.deepEqual(lines(one), [one]);
    assert.deepEqual(lines('.'), ['root of the', 'project']);
});

test('the couplings have the names that the terminal prints, in the title, in the list and in the picture', async () => {
    const [directory, module] = [String.raw`"./in/r\u202el/"`, String.raw`"x.io/s\u200bql"`];
    const graph = small('directory=internal%2Forder');
    Object.assign(graph, { name: directory, title: `The couplings inside ${directory}`, above: [{ query: '' }, { path: 'in', query: 'directory=in' }] });
    Object.assign(graph.nodes[0], { name: String.raw`"./in/r\u202el/a"` });
    const page = await drawnAt('directory=internal%2Forder', { graph });
    const title = all(page.content, 'h1')[0];
    assert.equal(text(title), `The couplings inside ${directory}`);
    assert.ok(links(title).includes('"./in/ -> #/couplings/?directory=in'), links(title).join('\n'));
    assert.ok(text(pictureIn(page)).includes(String.raw`r\u202el/a"`));
    assert.deepEqual(linesOfName({ path: 'x', name: String.raw`"./x\xff"` }), [String.raw`"./x\xff"`]);

    const known = { ...panel, modules: [...panel.modules, { path: 'x.io/s\u200bql', name: module, versions: '' }] };
    const none = pageOf(known, { view: 'couplings', value: '', chosen: { chosen: 'x.io/s\u200bql' }, section: '' }, [], undefined, { told: small(''), places: await placesIn(small('')) });
    assert.ok(text(none.content).includes(`${module} is a module outside the project`));
});

test('a name with a tag is a text of the picture', async () => {
    const graph = small('');
    graph.nodes[0].name = './<img src=x>';
    const page = await drawnAt('', { graph });
    assert.equal(all(page.content, 'img').length, 0);
    assert.ok(text(boxesIn(page)[0]).includes('<img src=x>'));
});

// ---- In a browser ----

const answersOf = address => small(address.replace(/^\/api\/graph\??/, '')) ?? { status: 404, text: 'No package "nope" is in this analysis.' };
async function opened(hash, given = answersOf) {
    const slow = await browserAt('#/', panel);
    slow.givesLines(given);
    if (hash !== '#/') await go(slow, hash);
    return slow;
}
const go = async (browser, hash) => {
    location.hash = hash;
    for (let i = 0; i < 8; i++) await browser.settle();
    await new Promise(done => setTimeout(done, 60));
};
const settled = () => new Promise(done => setTimeout(done, 60));

const LINE = '#/couplings/?from=internal%2Forder&to=internal%2Fstore';
const lineIn = browser => browser.element('.picture').querySelectorAll('a').find(link => link.attributes.href === LINE);
const rowIn = browser => browser.element('.ties').querySelectorAll('a').find(link => link.attributes.href === LINE);

/** Lays the page out in a window of 800 px: where the row, the line and the sheet are in it, from the top of the page. */
const laidOut = (browser, { row = 1500, line = 300 }) => browser.lays(node => {
    const [isRow, isLine] = [node === rowIn(browser), node === (browser.element('.picture') && lineIn(browser))];
    if (isRow || isLine) return { top: (isRow ? row : line) - browser.scroll, bottom: (isRow ? row : line) + 40 - browser.scroll };
    return node.tag === 'aside' ? { top: 440, bottom: 800 } : {};
});

const PAST = '818fd2e734a2';
/** The page of the couplings at a commit, or of all that a hash names there. */
async function openedAt(hash) {
    const browser = await browserAt('', panel);
    const past = { ...panel, revision: { commit: PAST, short: PAST, day: '2026-10-26' } };
    browser.givesLines(address => ({ [`/at/${PAST}/api/commit`]: { commit: PAST, short: PAST, day: '2026-10-26', earlier: 'a'.repeat(12), later: 'b'.repeat(12) }, [`/at/${PAST}/api/panel`]: past })[address] ?? small(''));
    location.hash = `#/at/${PAST}${hash}`;
    for (let i = 0; i < 12; i++) await browser.settle();
    await new Promise(done => setTimeout(done, 60));
    return browser;
}
const besideNow = browser => links(browser.element('.at-commit')).slice(0, 3).map(link => link.split(' -> ')[1]);
const inEach = address => [address, `#/at/${'a'.repeat(12)}${address.slice(1)}`, `#/at/${'b'.repeat(12)}${address.slice(1)}`];

test('the ways to another commit lead to what is chosen at the moment, however it was chosen', async () => {
    const browser = await openedAt('/couplings/');
    const chosen = () => browser.element('.ties').querySelectorAll('a').map(link => link.attributes.href);
    const [first, second] = chosen().map(address => `#${address.slice(`#/at/${PAST}`.length)}`);
    assert.deepEqual(besideNow(browser), inEach('#/couplings/'));
    await browser.follow(chosen()[0]);
    assert.deepEqual(besideNow(browser), inEach(first), 'a row');
    await browser.follow(browser.links.find(link => link.startsWith('See it in the picture')).split(' -> ')[1]);
    assert.ok(besideNow(browser).every(address => address.endsWith('section=picture')));
    await browser.key('Escape');
    assert.deepEqual(besideNow(browser), inEach('#/couplings/'), 'nothing');
    await browser.follow(chosen()[1]);
    assert.deepEqual(besideNow(browser), inEach(second), 'another, after the picture and Esc');
    await browser.back();
    assert.deepEqual(besideNow(browser), inEach('#/couplings/'), 'a way back');
    await browser.forward();
    await browser.follow(second);
    assert.equal(browser.hash, second);
    assert.equal(browser.element('.at-commit'), null);
});

test('what is brought into sight stops below the line of the commit, and not under it', async () => {
    const browser = await openedAt('/couplings/');
    for (const [width, line] of [[390, 45], [1280, 37]]) {
        await browser.turnTo(width);
        const [, row] = browser.element('.ties').querySelectorAll('a');
        browser.lays(node => (node === row ? { top: 1500 - browser.scroll, bottom: 1540 - browser.scroll } : node.tag === 'aside' ? { top: 440, bottom: 800 } : {}));
        await browser.scrollTo(1480); // the row is 20 px from the top, below the line in part
        await browser.touch(row);
        assert.equal(browser.scroll, 1500 - line - 16, `at ${width} px`);
        await browser.key('Escape');
    }
});

test('at a commit what is chosen in the picture is not in sight while a part of it is under the line that stays', async () => {
    const browser = await openedAt('/couplings/');
    const START = 3000;
    const inPicture = inFrame(838, START);
    browser.lays(node => (node.attributes.id === 'picture' ? { top: START - 60 - scrollY, bottom: START - 34 - scrollY, reach: () => scrollTo(0, START - 60 - 53) } : inPicture(node)));
    const box = () => browser.element('.picture').querySelector('.wide').querySelectorAll('.box')[0];
    await browser.scrollTo(START - 200);
    await browser.touch(box());
    for (const [at, isMoved] of [[30, true], [52, true], [53, false]]) {
        await browser.scrollTo(browser.scroll + box().getBoundingClientRect().top - at);
        const before = browser.scroll;
        await browser.touch(browser.element('.deep').querySelector('a'));
        assert.equal(browser.scroll !== before, isMoved, `with its top at ${at} px, where the line ends at 37`);
        assert.ok(box().getBoundingClientRect().top >= 37 + 16);
    }
    writeFor('');
});

test('a coupling chosen in the picture is told with no move of the page, and closing it gives the focus back to its line', async () => {
    const browser = await opened('#/couplings/');
    laidOut(browser, { row: 1900, line: 700 });
    await browser.scrollTo(420);
    const picked = lineIn(browser);
    await browser.touch(picked.querySelector('.line'));
    assert.deepEqual([browser.hash, browser.focused, browser.scroll], [LINE, 'chosen', 420]);
    assert.equal(browser.asked.length, 1, 'nothing is asked again');
    await browser.key('Escape');
    assert.deepEqual([document.activeElement === lineIn(browser), browser.scroll], [true, 420]);
    await browser.back();
    assert.equal(browser.scroll, 420);
    await browser.back();
    assert.deepEqual([document.activeElement === lineIn(browser), browser.scroll], [true, 420], 'and so does the way back');
    await browser.forward();
    assert.deepEqual([browser.focus, browser.scroll], ['Close', 420], 'what had the focus there has it again');
});

test('a box or a line that is pressed in the picture has the focus again when it is closed', async () => {
    const browser = await opened('#/couplings/');
    const links = [...browser.element('.picture').querySelectorAll('.box'), ...browser.element('.picture').querySelectorAll('.tie')].filter(({ tag }) => tag === 'a');
    for (const link of links) {
        await browser.touch(link);
        await browser.key('Escape');
        assert.ok(document.activeElement === link, link.attributes.href);
    }
});

test('a row chosen where the sheet comes is brought above it, and the page moves no more', async () => {
    const browser = await opened('#/couplings/');
    browser.isWide(1023);
    laidOut(browser, { row: 1100 });
    await browser.scrollTo(420);
    await browser.touch(rowIn(browser));
    assert.equal(browser.scroll, 1140 - (440 - 16), 'the end of the row is 16 px above the sheet');
    await browser.key('Escape');
    assert.deepEqual([browser.hash, document.activeElement === rowIn(browser), browser.scroll], ['#/couplings/', true, 716]);
    await browser.touch(rowIn(browser));
    await browser.scrollTo(3000);
    await browser.key('Escape');
    assert.deepEqual([document.activeElement === rowIn(browser), browser.scroll], [true, 1100 - 16], 'after the person moved the page the row is brought back in sight');
    await browser.key('Escape');
    assert.equal(browser.hash, '#/couplings/', 'with nothing chosen the key does nothing');

    browser.isWide(1024);
    await browser.scrollTo(420);
    await browser.touch(rowIn(browser));
    assert.equal(browser.scroll, 420, 'beside the list it covers nothing');
});

test('an address that names a coupling gives the focus to its title, and has its row in sight', async () => {
    const browser = await browserAt(LINE, panel);
    browser.givesLines(answersOf);
    laidOut(browser, { row: 1100 });
    await browser.press('Try again');
    await settled();
    assert.deepEqual([browser.focused, browser.scroll], ['chosen', 1100 - 16]);
    assert.equal(rowIn(browser).attributes['aria-current'], 'true');
});

/** All that a page has, to compare two of them. */
const written = node => (typeof node === 'string' ? node : [node.tag, Object.entries(node.attributes).filter(([name]) => !['data-more', 'data-room'].includes(name)).sort(), node.children.map(written)]);

test('a choice only marks the page, which is then as if it was drawn again, and the way back too', async () => {
    const browser = await opened('#/couplings/?modules=shown', address => small(address.split('?')[1]));
    const list = browser.element('.ties');
    const drawnAgain = async address => {
        const { value, chosen } = routeOf(address);
        const { content } = await drawnAt(value, { chosen, open: [] });
        return written(content);
    };
    const addresses = ['modules=shown&from=internal%2Forder&to=internal%2Fstore', 'modules=shown&chosen=internal%2Fstore', 'modules=shown&chosen=tools', 'modules=shown&chosen=x.io%2Fsql', 'modules=shown'].map(each => `#/couplings/?${each}`);
    for (const address of addresses) {
        await go(browser, address);
        assert.deepEqual(written(browser.element('.page')), await drawnAgain(address), address);
    }
    for (const address of addresses.toReversed().slice(1)) {
        await browser.back();
        assert.deepEqual(written(browser.element('.page')), await drawnAgain(address), `back to ${address}`);
    }
    assert.equal(browser.element('.ties'), list, 'no row was drawn again');
    assert.equal(browser.asked.length, 1);
});

test('an address written by hand that names nothing is told in the page that is shown already', async () => {
    const browser = await opened('#/couplings/');
    await browser.scrollTo(300);
    await go(browser, '#/couplings/?chosen=nowhere');
    assert.match(browser.said, /nowhere.* is not in this analysis/);
    assert.deepEqual([browser.focused, browser.scroll], ['h1', 0]);
});

test('what is chosen says on which side it goes on, and is a stop of the keyboard only then', async () => {
    const browser = await opened(LINE);
    const box = browser.element('.deep');
    browser.lays(node => (node === box ? { scrollHeight: 500, clientHeight: 300 } : {}));
    const signs = () => [browser.element('.chosen').querySelector('.cut').attributes['data-more'], text(document.getElementById('chosen-cut')), box.attributes.tabindex];
    await browser.scrollBox(box, 100);
    assert.deepEqual(signs(), ['top bottom', 'More of this text is out of sight above and below.', '0']);
    await browser.scrollBox(box, 200);
    assert.deepEqual(signs(), ['top', 'More of this text is out of sight above.', '0']);
    browser.lays(() => ({}));
    await browser.scrollBox(box, 0);
    assert.deepEqual(signs(), [undefined, '', undefined]);
});

test('the room that what was chosen had at the end of the page is taken away as the person goes up, and the page never moves', async () => {
    const browser = await opened('#/couplings/');
    browser.isWide(390);
    let end = 2000; // where the last thing of the page ends
    browser.lays(node => ((node.attributes.class ?? '') === 'page' ? { top: -browser.scroll, bottom: end - browser.scroll } : { top: 100, bottom: 140 }));
    const room = () => browser.element('.couplings').attributes['data-room'];
    await browser.touch(rowIn(browser));
    await browser.scrollTo(1600);
    assert.equal(room(), 'kept', 'it is there while something is chosen');
    await browser.key('Escape');
    assert.deepEqual([browser.scroll, room()], [1600, 'kept'], 'it is in sight');
    await browser.scrollTo(1500);
    assert.equal(room(), 'kept', 'some of it still is');
    await browser.scrollTo(1232);
    assert.equal(room(), undefined);
    await browser.scrollTo(1600);
    assert.equal(room(), undefined, 'and it does not come back');

    await browser.touch(rowIn(browser));
    assert.equal(room(), 'kept');
    await browser.scrollTo(700);
    await browser.key('Escape');
    assert.equal(room(), undefined, 'out of sight it goes at once');
    end = 500;
    await browser.touch(rowIn(browser));
    await browser.scrollTo(0);
    await browser.key('Escape');
    assert.equal(room(), undefined, 'a page that is at its start cannot move');
});

test('a name with more lines than its room moves with the rest of what is told, and the focus stays on it', async () => {
    const browser = await opened('#/couplings/');
    const isLong = (node, high) => node.tag === 'h2' && node.attributes.id === 'chosen' && { scrollHeight: high, clientHeight: 125 };
    browser.lays(node => isLong(node, 125) || {});
    await browser.touch(rowIn(browser));
    const topic = () => browser.element('.topic');
    assert.equal(browser.element('.deep').contains(topic()), false, 'one that fits stays above');
    await browser.key('Escape');
    browser.lays(node => isLong(node, 164) || {});
    await browser.touch(rowIn(browser));
    assert.equal(browser.element('.deep').children[0], topic());
    assert.equal(browser.focused, 'chosen');
    const own = ownLooksAt(320);
    const [close, name] = [byClass(topic(), 'close')[0], topic().querySelector('h2')];
    assert.deepEqual([own(close, 'position'), own(name, 'max-height'), own(name, 'overflow')], ['absolute', 'none', 'visible']);
    assert.deepEqual(all(topic(), 'a').map(text), ['Close'], 'the next stop of the keyboard after the name');
    assert.equal(ownLooksAt(320)(browser.element('.deep'), 'position'), undefined, 'else what closes it would move too');
});

test('a list that is far below a high picture has a link above the picture', async () => {
    const page = async () => links(all((await drawnAt('package=internal%2Fstore', { graph })).content, 'header')[0]);
    const graph = small('package=internal%2Fstore');
    assert.ok(!(await page()).some(link => link.startsWith('The list')));
    const [first] = graph.couplings;
    for (let i = 0; i < 12; i++) {
        graph.nodes.push({ ...graph.nodes[first.from], path: `more/p${i}`, name: `./more/p${i}` });
        graph.couplings.push({ ...first, from: graph.nodes.length - 1 });
        graph.picture.couplings.push(graph.couplings.length - 1);
    }
    assert.ok((await page()).includes('The list -> #/couplings/?package=internal%2Fstore&section=list'));
    const { content } = await drawnAt('package=internal%2Fstore', { graph });
    assert.ok(all(content, 'h2').some(({ attributes }) => attributes.id === 'list'));
});

test('what is chosen again gets the focus, and the page does not go to its start', async () => {
    const browser = await opened('#/couplings/?from=cmd%2Fshop&to=internal%2Forder');
    await browser.scrollTo(300);
    await browser.follow('#/couplings/?from=cmd%2Fshop&to=internal%2Forder');
    assert.equal(browser.focused, 'chosen');
    assert.equal(browser.scroll, 300);
});

test('the picture stays where it was moved to, also on the way back', async () => {
    const browser = await opened('#/couplings/');
    browser.lays(inFrame(250));
    await browser.scrollBox(browser.element('.picture').querySelector('.wide'), 0, 340);
    await browser.follow('#/couplings/?chosen=internal%2Fstore');
    assert.equal(browser.element('.picture').querySelector('.wide').scrollLeft, 340);
    await go(browser, '#/packages/tools');
    await browser.back();
    assert.equal(browser.element('.picture').querySelector('.wide').scrollLeft, 340);
});

test('a picture that is wider than its frame opens on the package that it is of, and one of a directory, which is of no package, at its start', async () => {
    for (const [query, width] of [['modules=shown&package=internal%2Fstore', 358], ['modules=shown&package=internal%2Fstore', 200], ['', 200]]) {
        const { scope: { package: subject } } = small(query);
        const browser = await opened('#/');
        browser.lays(inFrame(width));
        await go(browser, couplingsAddress(query));
        const frame = browser.element('.picture').querySelector('.wide');
        const { scrollWidth } = frame;
        assert.ok(scrollWidth > width, `${query} is ${scrollWidth} px wide`);
        const box = browser.element('.picture').querySelector('.is-subject');
        if (!subject) {
            assert.deepEqual([box, frame.scrollLeft], [null, 0]);
            continue;
        }
        const { left, right } = box.getBoundingClientRect();
        assert.deepEqual([routeOf(box.attributes.href).chosen.chosen, isInFrame(browser, box)], [subject, true]);
        assert.ok(Math.abs((left + right) / 2 - width / 2) < 1 || [0, scrollWidth - width].includes(frame.scrollLeft), 'in the middle, or as near to it as the picture goes');
    }
});

test('the picture has in sight both ends of the line that is chosen, or the one that its row names first where it has no room for the two', async () => {
    const SHADE = 24;
    const BORDER = 1.5;
    const seen = { both: 0, clear: 0, one: 0 };
    for (const [query, width] of [['modules=shown&package=internal%2Fstore', 356], ['modules=shown&package=internal%2Fstore', 260], ['', 356], ['', 260], ['modules=shown', 320]]) {
        const graph = small(query);
        const browser = await opened('#/');
        browser.lays(inFrame(width));
        await go(browser, couplingsAddress(query));
        const frame = () => browser.element('.picture').querySelector('.wide');
        const boxOf = at => frame().querySelectorAll('.box').findLast(({ attributes }) => attributes.href === couplingsAddress(graph.query, { chosen: graph.nodes[at].path }));
        for (const { from, to, direction } of graph.picture.couplings.map(at => graph.couplings[at])) {
            const address = couplingsAddress(graph.query, { from: graph.nodes[from].path, to: graph.nodes[to].path });
            for (const start of [0, 1000]) {
                frame().scrollLeft = start;
                await browser.touch(browser.element('.parts').querySelectorAll('li').map(row => row.querySelector('a')).find(link => link?.attributes.href === address));
                const ends = (direction === 'out' ? [to, from] : [from, to]).map(at => boxOf(at).getBoundingClientRect());
                const [left, right] = [Math.min(...ends.map(end => end.left)), Math.max(...ends.map(end => end.right))];
                const what = `${address} from ${start} in ${width} px: ${left.toFixed(1)} to ${right.toFixed(1)}`;
                const isWhole = end => end.left >= BORDER - 1 && end.right <= width - BORDER + 1;
                if (right - left + 2 * BORDER + 1 <= width) {
                    seen.both++;
                    assert.ok(ends.every(isWhole), what);
                } else if (right - left > width) {
                    seen.one++;
                    assert.ok(isWhole(ends[0]), `${what}, and the first is at ${ends[0].left.toFixed(1)}`);
                }
                if (right - left + 2 * BORDER + 2 * SHADE > width) {
                    await browser.key('Escape');
                    continue;
                }
                seen.clear++;
                const sides = (frame().parent.attributes['data-more'] ?? '').split(' ');
                if (sides.includes('left')) assert.ok(left - BORDER >= SHADE, `${what}, under the shade on the left`);
                if (sides.includes('right')) assert.ok(right + BORDER <= width - SHADE, `${what}, under the shade on the right`);
                await browser.key('Escape');
            }
        }
    }
    assert.ok(Object.values(seen).every(count => count >= 4), JSON.stringify(seen));
});

test('two ends that have room by little are both in sight, then with their borders, and then with the first clear of the shade', async () => {
    const [SHADE, BORDER] = [24, 1.5];
    const query = 'modules=shown&package=internal%2Fstore';
    const graph = small(query);
    const browser = await opened('#/');
    let width = 1000;
    browser.lays(node => inFrame(width)(node));
    await go(browser, couplingsAddress(query));
    const frame = () => browser.element('.picture').querySelector('.wide');
    const placeOf = at => frame().querySelectorAll('.box').find(({ attributes }) => attributes.href === couplingsAddress(graph.query, { chosen: graph.nodes[at].path })).getBoundingClientRect();
    let clear = 0;
    for (const { from, to, direction } of graph.couplings.filter(each => ['in', 'out'].includes(each.direction))) {
        const ends = () => (direction === 'in' ? [from, to] : [to, from]).map(placeOf); // the package of the page is the last
        const [one, other] = ends();
        const span = Math.max(one.right, other.right) - Math.min(one.left, other.left);
        for (const more of [0, 1, 2, 3, 4, 5, 12, 27, 29, 34, 50, 52]) {
            for (const start of [0, 1000]) {
                width = Math.ceil(span) + more;
                frame().scrollLeft = start;
                await browser.follow(couplingsAddress(graph.query, { from: graph.nodes[from].path, to: graph.nodes[to].path }));
                const [first, last] = ends();
                const isLeft = first.left < last.left;
                const [before, after] = isLeft ? [first.left, width - last.right] : [width - first.right, last.left];
                const what = `${direction}, ${(width - span).toFixed(1)} px to spare: ${before.toFixed(1)} and ${after.toFixed(1)}`;
                assert.ok(Math.min(before, after) > -1, what);
                if (width - span >= 2 * BORDER + 1) assert.ok(Math.min(before, after) >= BORDER, what);
                if (width - span >= 2 * BORDER + SHADE + 1 && frame().parent.attributes['data-more'].split(' ').includes(isLeft ? 'left' : 'right')) {
                    clear++;
                    assert.ok(before >= BORDER + SHADE, what);
                }
                width = 1000;
                await browser.key('Escape');
            }
        }
    }
    assert.ok(clear > 4, `${clear}`);
});

test('on a narrow screen the link to the picture leads to both ends of the line that is chosen, and a press on a line moves no page', async () => {
    const query = 'modules=shown&package=internal%2Fstore';
    const graph = small(query);
    const [START, END, WIDTH] = [1500, 440, 356]; // of the picture in the page, of the screen above the sheet, and of the frame
    const browser = await opened('#/');
    const inPicture = inFrame(WIDTH, START);
    browser.lays(node => {
        if (node.tag === 'aside') return { top: END, bottom: 800 };
        if (node.attributes.id === 'picture') return { top: START - 60 - scrollY, bottom: START - 34 - scrollY, reach: () => scrollTo(0, START - 76) };
        return inPicture(node);
    });
    await browser.narrow(true);
    await go(browser, couplingsAddress(query));
    const frame = () => browser.element('.picture').querySelector('.wide');
    let [led, out] = [0, 0];
    for (const { from, to } of graph.picture.couplings.map(at => graph.couplings[at])) {
        const address = couplingsAddress(graph.query, { from: graph.nodes[from].path, to: graph.nodes[to].path });
        const boxes = () => [from, to].map(at => frame().querySelectorAll('.box').find(({ attributes }) => attributes.href === couplingsAddress(graph.query, { chosen: graph.nodes[at].path })).getBoundingClientRect());
        await browser.follow(address);
        frame().scrollLeft = 0; // the person moved it
        await browser.follow(couplingsAddress(graph.query, { from: graph.nodes[from].path, to: graph.nodes[to].path }, 'picture'));
        led++;
        assert.ok(boxes().every(({ left, right, top, bottom }) => left >= 0 && right <= WIDTH && top >= 0 && bottom <= END), `${address}: ${JSON.stringify(boxes())}`);
        await browser.key('Escape');

        const line = frame().querySelectorAll('.tie').find(({ attributes }) => attributes.href === address);
        const { top } = line.getBoundingClientRect();
        scrollTo(0, scrollY + top - 16); // the line begins where the screen does, and a box at its end may begin before that
        const before = browser.scroll;
        out += boxes().filter(box => box.top < 16).length;
        await browser.touch(line);
        assert.equal(browser.scroll, before, address);
        await browser.key('Escape');
    }
    assert.ok(led >= 4 && out >= 4, `${led}, ${out}`);
});

test('on a phone both ends of a coupling of Helm are above the sheet, though its picture has no room for the two across', async () => {
    const helm = JSON.parse(readFileSync(new URL('helm-couplings.json', import.meta.url), 'utf8'));
    // As the critic measured it: the frame of the picture is 93 px below the top of its title, and the sheet begins at 464 px of 844.
    const [START, BELOW, WIDTH, SHEET, HIGH] = [2000, 93, 356, 464, 844];
    for (const [graph, from, to, first, needs, was] of [
        [helm.internal, 'internal/fileutil', 'internal/third_party/dep/fs', 'internal/fileutil', 125, 21],
        [helm.downloader, 'pkg/downloader', 'internal/third_party/dep/fs', 'internal/third_party/dep/fs', 314, 27],
    ]) {
        const browser = await browserAt('#/', panelOf(graph));
        browser.givesLines(() => graph);
        const inPicture = inFrame(WIDTH, START + BELOW);
        browser.lays(node => {
            if (node.tag === 'aside') return { top: SHEET, bottom: HIGH };
            if (node.attributes.id === 'picture') return { top: START - scrollY, bottom: START + 26 - scrollY, reach: () => scrollTo(0, START - 16) };
            return inPicture(node);
        });
        globalThis.innerHeight = HIGH;
        await browser.turnTo(390);
        await go(browser, couplingsAddress(graph.query, { from, to }));
        await browser.touch(browser.element('.deep').querySelector('a'));
        const boxOf = path => browser.element('.picture').querySelector('.wide').querySelectorAll('.box').find(({ attributes }) => attributes.href === couplingsAddress(graph.query, { chosen: path }));
        const ends = [from, to].map(path => boxOf(path).getBoundingClientRect());
        const [top, bottom, left, right] = [Math.min(...ends.map(end => end.top)), Math.max(...ends.map(end => end.bottom)), Math.min(...ends.map(end => end.left)), Math.max(...ends.map(end => end.right))];
        assert.equal(bottom - top, needs, 'they have room down the screen');
        assert.ok(right - left > WIDTH, 'and none across');
        assert.equal(bottom + browser.scroll - (START - 16) - SHEET, was, 'with the title at the top of the screen, one is so far under the sheet');
        assert.ok(top >= 16 && bottom <= SHEET - 16, `${from} → ${to}: ${top} to ${bottom}`);
        assert.ok(isInFrame(browser, boxOf(first)), 'the one that the row names first is in sight across too');
    }
});

test('the way to the picture moves no page where what is chosen is in sight already, as when it was pressed there', async () => {
    const query = 'modules=shown&package=internal%2Fstore';
    const START = 300;
    const browser = await opened('#/');
    const inPicture = inFrame(838, START);
    browser.lays(node => {
        if (node.attributes.id === 'picture') return { top: START - 79 - scrollY, bottom: START - 53 - scrollY, reach: () => scrollTo(0, START - 95) };
        return inPicture(node);
    });
    await go(browser, couplingsAddress(query));
    const boxes = () => browser.element('.picture').querySelector('.wide').querySelectorAll('.box').filter(({ attributes }) => !attributes.class.includes('is-subject'));
    let out = 0;
    for (const at of boxes().keys()) {
        await browser.touch(boxes()[at]);
        const before = browser.scroll;
        await browser.touch(browser.element('.deep').querySelector('a'));
        assert.equal(browser.scroll, before, boxes()[at].attributes.href);
        assert.equal(browser.focused, 'picture');
        assert.equal(ownLooksIn(':focus', 1280)(document.activeElement, 'outline'), '2px solid var(--link)', 'the title has a ring however it got the focus');
        await browser.touch(boxes()[at]);
        await browser.scrollTo(START - 60); // the title is above the screen, and all the boxes are on it
        const [there, said] = [boxes()[at].getBoundingClientRect(), browser.said];
        if (there.top >= 16 && there.bottom <= 784) {
            out++;
            await browser.touch(browser.element('.deep').querySelector('a'));
            assert.equal(browser.scroll, START - 60);
            const frame = browser.element('.picture').querySelector('.wide');
            assert.ok(document.activeElement === frame && !document.isByKeyboard);
            assert.equal(frame.attributes['data-led'], '', 'with the mouse too');
            assert.equal(ownLooksIn(':focus', 1280)(frame, 'outline'), '2px solid var(--link)');
            assert.equal(browser.said, said, 'what was heard already is not said again');
            assert.match(said, /^It is marked in the list and in the picture\.$/);
        }
        await browser.scrollTo(3000); // the way is there still for who went on
        await browser.touch(browser.element('.deep').querySelector('a'));
        const { top, bottom } = boxes()[at].getBoundingClientRect();
        assert.ok(top >= 16 && bottom <= 784, `${top} to ${bottom}`);
        await browser.key('Escape');
    }
    assert.ok(out > 1, `${out}`);
});

test('what a choice marks is said, and not its name, which is heard with the focus', async () => {
    const graph = answers.hub['package=in%2Fhub'];
    const browser = await browserAt('#/', panelOf(graph));
    browser.givesLines(() => graph);
    await go(browser, couplingsAddress(graph.query));
    assert.equal(browser.said, graph.summary);
    const choose = path => browser.follow(couplingsAddress(graph.query, { from: path, to: 'in/hub' }));
    await choose('a19');
    assert.equal(browser.said, 'It is marked in the list and in the picture.');
    await go(browser, couplingsAddress(graph.query, { from: 'a20', to: 'in/hub' }));
    assert.equal(browser.focused, 'chosen');
    assert.equal(text(document.getElementById(document.activeElement.attributes['aria-describedby'])), 'Not in the picture, which has only the first 20 of the 22 that depend on ./in/hub.');
    assert.equal(browser.said, 'It is marked in the list.');
    await browser.key('Escape');
    assert.equal(browser.said, 'Nothing is chosen.');
    const large = await opened(couplingsAddress('', { chosen: 'internal/store' }), address => ({ ...answersOf(address), picture: { couplings: [], text: 'Too many.' } }));
    await large.follow(couplingsAddress('', { chosen: 'internal/order' }));
    assert.equal(large.said, 'It is marked in the list.', 'with no picture at all');
});

test('another filter asks the server, and the filters stay open but on a narrow screen', async () => {
    const browser = await opened('#/couplings/');
    await browser.toggle('filters', true);
    await browser.scrollTo(200);
    await browser.follow('#/couplings/?strength=Contract');
    await settled();
    assert.equal(browser.element('.filters').attributes.open, '');
    assert.equal(browser.said, '2 couplings between 3 packages.');
    assert.equal(browser.scroll, 0);
    assert.deepEqual(browser.asked, ['/api/graph', '/api/graph?strength=Contract']);
    await browser.narrow(true);
    await browser.follow('#/couplings/');
    await settled();
    assert.equal(browser.element('.filters').attributes.open, undefined);
    assert.equal(browser.asked.length, 2, 'what was given is kept');
});

test('a screen that gets narrow has the list first', async () => {
    const browser = await opened('#/couplings/');
    const at = word => browser.text.indexOf(word);
    assert.ok(at('An arrow goes') < at('Couplings of the code 4'));
    await browser.narrow(true);
    assert.ok(at('An arrow goes') > at('Couplings of the code 4'));
});

test('couplings that the server refuses, or that do not arrive, are told with what to do', async () => {
    const refused = await opened('#/couplings/?package=nope', () => ({ status: 404, text: 'No package "nope" is in this analysis.\n' }));
    assert.match(refused.text, /There are no such couplings No package "nope" is in this analysis\. See the couplings of the whole project/);
    assert.equal(refused.said, 'No package "nope" is in this analysis.');

    const browser = await opened('#/couplings/', () => new Error('Failed to fetch'));
    assert.match(browser.text, /The couplings could not be loaded\. The command that serves this panel may have ended \(Failed to fetch\)/);
    await browser.press('Try again');
    await settled();
    assert.match(browser.text, /still could not be loaded, after 2 tries/);
    browser.givesLines(answersOf);
    await browser.press('Try again');
    await settled();
    assert.match(browser.text, /The couplings of the whole project/);
});

test('a link to what is far in a list opens the list', async () => {
    const browser = await opened('#/couplings/?directory=b', () => structuredClone(answers.large['directory=b']));
    assert.match(browser.text, /Show all 61/);
    const last = answers.large['directory=b'].couplings.at(-1);
    const { nodes } = answers.large['directory=b'];
    await go(browser, couplingsAddress('directory=b', { from: nodes[last.from].path, to: nodes[last.to].path }));
    assert.doesNotMatch(browser.text, /Show all 61/);
});

test('the picture is saved as a file with the name of its part', async () => {
    const browser = await opened('#/couplings/?directory=internal%2Forder');
    Object.assign(globalThis, {
        getComputedStyle: looksIn('light'),
        XMLSerializer: class { serializeToString(node) { return `<${node.tag}>${text(node)}`; } },
    });
    let saved;
    document.clicked = link => { saved = link; };
    await browser.press('Save the picture (SVG)');
    assert.equal(saved.attributes.download, 'couplings-internal-order.svg');
    assert.match(await (await import('node:buffer')).resolveObjectURL(saved.attributes.href).text(), /^<svg>The couplings inside \.\/internal\/order\//);
    assert.equal(browser.said, 'The picture is saved as couplings-internal-order.svg.');
    assert.ok(browser.links.includes('Save these couplings (JSON) -> /api/graph?directory=internal%2Forder'));
    assert.ok(el);
});
