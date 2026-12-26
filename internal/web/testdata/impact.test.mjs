import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { mock, test } from 'node:test';

import { all, browserAt, links, text } from './dom.mjs';
import { contrast } from './contrast.mjs';
import { EDGE, inFrame, isInFrame } from './frame.mjs';
import { looksIn, ownLooksAt } from './looks.mjs';
import { tooWide } from './room.mjs';
import { pkg, shop } from './shop.mjs';
import { el } from '../pages/js/dom.mjs';
import { placesIn } from '../pages/js/picture.mjs';
import { impactOf, routeOf, writeFor } from '../pages/js/route.mjs';
import { pageOf } from '../pages/js/views.mjs';

// What the server gives, which a test of internal/output holds.
const answers = JSON.parse(readFileSync(new URL('impacts.json', import.meta.url), 'utf8'));
const answerOf = name => structuredClone(answers[name]);
const names = new Map([...Object.values(answers).flatMap(({ nodes = [] }) => nodes.map(({ path, name }) => [path, { name }])), ['internal/api'], ['tools']]);
const panel = shop({ packages: [...names].map(([path, facts]) => pkg(path, facts)), couplings: [], modules: [] });

const byClass = (node, name) => node.querySelectorAll(`.${name}`);
async function drawnAt(name, { chosen = null, open, isLow, isNarrow, told = answerOf(name), load, section = '' } = {}) {
    return pageOf(panel, { view: 'impact', value: 'package=internal%2Fstore', chosen: chosen && { chosen }, section }, open, undefined, { told, places: await placesIn(told, load) }, { isLow: isLow || isNarrow, isNarrow });
}
/** The titles of the page in their order, and the drawing of the picture among them as "drawing". */
const orderOf = ({ content }) => content.querySelectorAll('*').filter(({ tag, attributes }) => tag === 'h2' || attributes.class === 'wide').map(each => (each.tag === 'h2' ? text(each) : 'drawing'));
const linesIn = ({ content }) => byClass(content, 'wide')[0].querySelectorAll('.tie');
const boxesIn = ({ content }) => byClass(content, 'wide')[0].querySelectorAll('.box');
const isMarked = each => each.attributes.class.endsWith(' is-chosen');
const nameIn = (told, reached) => told.nodes[reached.package].name;

test('an address has the package that changes, the limit and what is chosen, and leads back to them', () => {
    assert.equal(impactOf('internal/store'), '#/impact/?package=internal%2Fstore');
    const address = impactOf('.', { steps: 2 }, { chosen: 'cmd/shop' }, 'picture');
    assert.equal(address, '#/impact/?package=.&max-depth=2&chosen=cmd%2Fshop&section=picture');
    assert.deepEqual(routeOf(address), { view: 'impact', value: 'package=.&max-depth=2', chosen: { chosen: 'cmd/shop' }, section: 'picture' });
});

test('the page says what the server gave: how many, the farthest, the limits, and each package with how the change reaches it', async () => {
    for (const name of ['whole', 'cut', 'direct', 'large', 'large cut', 'strongest']) {
        const told = answerOf(name);
        const { content, said } = await drawnAt(name, { open: ['list-reached-0', 'list-reached-1'] });
        const words = text(content);
        assert.equal(text(all(content, 'h1')[0]).replaceAll(' ', ''), told.title.replaceAll(' ', ''));
        assert.equal(said, told.summary);
        for (const want of [told.summary, told.not_read, told.attention.title, told.attention.text, ...told.groups.flatMap(group => [group.title, group.text, ...(group.other ? [group.other.text] : [])])]) assert.ok(words.includes(want), `${want} in ${words}`);
        assert.deepEqual(byClass(content, 'reached').flatMap(list => all(list, 'li')).map(text), told.groups.flatMap(({ reached }) => reached).map(at => `${nameIn(told, told.reached[at])} ${told.reached[at].text}`), 'the list has all, and so all that is in the picture');
        assert.deepEqual(byClass(content, 'limits').flatMap(list => all(list, 'a')).map(text), told.depths.length > 1 ? told.depths.map(each => each.text) : []);
    }
});

test('no number, no bound and no order is made in the page', async () => {
    const told = answerOf('large cut');
    told.summary = 'What the server says of 1234.';
    told.groups[1].title = 'Those at least 4321';
    told.groups[1].count = 5678;
    told.groups[1].reached.reverse();
    told.depths[0].text = '1 step: 8765 packages';
    const { content } = await drawnAt('', { told });
    const words = text(content);
    for (const want of ['What the server says of 1234.', 'Those at least 4321', 'Show all 5678', '1 step: 8765 packages']) assert.ok(words.includes(want), want);
    assert.equal(text(byClass(content, 'reached')[1].children[0].querySelector('.kind')), nameIn(told, told.reached.at(-1)));
    const source = readFileSync(new URL('../pages/js/impact.mjs', import.meta.url), 'utf8');
    assert.doesNotMatch(source, /\.(?:sort|toSorted|reduce)\(|at least|depended_on_by|depends_on/i);
});

test('a search that its limit cut says so where its numbers are, and the limit is marked among the others', async () => {
    const { content } = await drawnAt('large cut');
    assert.match(text(all(content, 'header')[0]), /At least 49 packages, at least .* so these are lower bounds\. .*Review attention: HIGH, 100 of 100/);
    assert.match(text(all(content, 'header')[0]), /The farthest of those found are 24 packages, each 2 steps away\. The first of them: \.\/far\/0/);
    assert.ok(orderOf({ content }).includes('Depend on it through others at least 24'));
    const limits = all(byClass(content, 'limits')[0], 'a');
    assert.deepEqual(limits.map(each => [text(each), each.attributes.href, each.attributes['aria-current']]), [
        ['1 step: 25 packages', '#/impact/?package=internal%2Fstore&max-depth=1', undefined], ['2 steps: 49 packages', '#/impact/?package=internal%2Fstore&max-depth=2', 'page'], ['No limit: 50 packages', '#/impact/?package=internal%2Fstore', undefined],
    ]);
});

test('every link of a search that its limit cut keeps the limit, but for those that are about another one', async () => {
    for (const screen of [{}, { isLow: true }, { isNarrow: true }]) {
        const { content } = await drawnAt('large cut', { chosen: 'far/9', open: ['list-reached-0', 'list-reached-1'], ...screen });
        const limitOf = link => new URLSearchParams(routeOf(link.attributes.href).value).get('max-depth');
        const ofThis = all(content, 'a').filter(({ attributes }) => attributes.href?.startsWith('#/impact/?package=internal%2Fstore'));
        const others = [...all(byClass(content, 'filter')[0], 'a'), ...ofThis.filter(link => limitOf(link) !== '2')];
        assert.deepEqual([...new Set(others)].map(text), answerOf('large cut').depths.map(each => each.text), 'only the limits are of another search');
        for (const where of ['header', '.reached', '.steps', '.topic']) assert.ok(content.querySelector(where).querySelectorAll('a').some(link => limitOf(link) === '2'), where);
    }
    const browser = await opened(impactOf('internal/store', { steps: 2 }), () => answerOf('large cut'));
    await browser.touch(browser.element('.reached').querySelector('a'));
    assert.equal(new URLSearchParams(routeOf(browser.hash).value).get('max-depth'), '2');
    await browser.key('Escape');
    assert.equal(browser.hash, impactOf('internal/store', { steps: 2 }));
    assert.deepEqual(browser.asked, ['/api/impact?package=internal%2Fstore&max-depth=2'], 'and no other search was made');
});

test('the farthest is one sentence that chooses it, and its path is only where the path of any other is', async () => {
    const link = page => all(byClass(all(page.content, 'header')[0], 'ways')[0], 'a').map(each => [text(each), routeOf(each.attributes.href).chosen]);
    assert.deepEqual(link(await drawnAt('large')), [['The farthest is 3 steps away: ./third', { chosen: 'third' }]]);
    assert.equal(byClass((await drawnAt('large')).content, 'steps').length, 0);
    assert.equal(byClass(all((await drawnAt('direct')).content, 'header')[0], 'ways').length, 0, 'where each is direct none is the farthest');
});

test('what is chosen has its path, a package in each row with its steps, and is marked with it in the picture', async () => {
    const page = await drawnAt('large', { chosen: 'third' });
    const [aside] = byClass(page.content, 'chosen');
    assert.match(text(aside), /^\.\/third Close See it in the picture 3 steps away, through \.\/near\/0 first The path of the change It starts at \.\/internal\/store, and each package relies on the one before it\. 1 \.\/near\/0 2 \.\/far\/0 3 \.\/third See what/);
    assert.deepEqual(links(aside), [
        'Close -> #/impact/?package=internal%2Fstore', 'See it in the picture -> #/impact/?package=internal%2Fstore&chosen=third&section=picture', './near/0 -> #/impact/?package=internal%2Fstore&chosen=near%2F0', './far/0 -> #/impact/?package=internal%2Fstore&chosen=far%2F0',
        'See what a change of this package may reach -> #/impact/?package=third', 'See the page of this package -> #/packages/third',
    ]);
    const whole = await drawnAt('whole', { chosen: 'cmd/shop' });
    const markedIn = parts => parts.filter(isMarked).map(each => routeOf(each.attributes.href).chosen.chosen);
    assert.deepEqual([markedIn(linesIn(whole)), markedIn(boxesIn(whole))], [['internal/store/sql', 'cmd/shop'], ['internal/store/sql', 'cmd/shop']]);
    assert.deepEqual(byClass(whole.content, 'reached').flatMap(list => all(list, 'a')).filter(row => row.attributes['aria-current']).map(row => text(row.querySelector('.kind'))), ['./cmd/shop']);
    assert.match(text(byClass((await drawnAt('large', { chosen: 'near/7' })).content, 'chosen')[0]), /^\.\/near\/7 Close Not in the picture, which has only the path to the farthest\./);
    assert.doesNotMatch(text(byClass(whole.content, 'chosen')[0]), /Not in the picture/);
});

test('what is chosen leads to the picture at every width, or says why the picture does not have it, and then no link does', async () => {
    const seen = { has: 0, lacks: 0, none: 0 };
    for (const name of ['whole', 'large', 'large cut', 'odd', 'strongest', 'cut']) {
        const told = answerOf(name);
        for (const screen of [{}, { isLow: true }, { isNarrow: true }]) {
            for (const reached of told.reached) {
                const { path } = told.nodes[reached.package];
                const { content } = await drawnAt(name, { chosen: path, ...screen });
                const [title] = all(byClass(content, 'topic')[0], 'h2');
                const [first] = byClass(content, 'deep')[0].children;
                const [above] = all(byClass(content, 'numbers')[0], 'a').filter(link => text(link) === 'The picture');
                const drawing = byClass(content, 'wide')[0];
                const what = `${name}, ${path}, ${JSON.stringify(screen)}`;
                if (!drawing) {
                    seen.none++;
                    assert.doesNotMatch(text(byClass(content, 'chosen')[0]), /the picture/i, what);
                } else if (drawing.querySelectorAll('.box').some(box => isMarked(box) && routeOf(box.attributes.href).chosen.chosen === path)) {
                    seen.has++;
                    const [address] = all(first, 'a').map(link => link.attributes.href);
                    assert.deepEqual([text(first), routeOf(address)], ['See it in the picture', { ...routeOf(address), section: 'picture', chosen: { chosen: path } }], what);
                    assert.equal(title.attributes['aria-describedby'], undefined);
                    if (above) assert.equal(above.attributes.href, address, what);
                } else {
                    seen.lacks++;
                    assert.match(text(first), /^Not in the picture, which has only the paths? to .+\.$/, what);
                    assert.equal(title.attributes['aria-describedby'], first.attributes.id, 'it is read with the title that gets the focus');
                    assert.deepEqual([above.attributes.href, above.attributes.class], [undefined, 'away'], what);
                }
            }
        }
    }
    assert.ok(Object.values(seen).every(count => count > 10), JSON.stringify(seen));
});

test('the picture has the line of each path that the server says to draw, and the package that changes, which is no choice', async () => {
    for (const name of ['whole', 'large']) {
        const told = answerOf(name);
        const page = await drawnAt(name);
        assert.deepEqual(linesIn(page).map(line => [line.attributes.class, routeOf(line.attributes.href).chosen.chosen]), told.picture.couplings.map(at => [`tie ${told.couplings[at].kind}`, told.nodes[told.couplings[at].from].path]));
        assert.deepEqual(boxesIn(page).filter(box => box.tag === 'g').map(box => [box.attributes.class, text(box)]), [['box changed is-subject', './internal/ store']]);
        assert.ok(boxesIn(page).every(box => box.tag === 'g' || box.attributes.class === 'box package'));
        const [drawing] = all(byClass(page.content, 'wide')[0], 'svg');
        const [left, top, width, height] = drawing.attributes.viewBox.split(' ').map(Number);
        for (const { attributes: { d } } of byClass(drawing, 'touch')) {
            for (const [x, y] of [...d.matchAll(/(-?[\d.]+) (-?[\d.]+)/g)].map(([, ...point]) => point.map(Number))) {
                assert.ok(x - 7 >= left && x + 7 <= left + width && y - 7 >= top && y + 7 <= top + height, `${x}, ${y} in ${drawing.attributes.viewBox}`);
            }
        }
    }
    const [key] = byClass((await drawnAt('whole')).content, 'key');
    assert.deepEqual(all(key, 'li').map(text), ['It depends directly on the package that changes', 'It depends on it through others', 'The path to the package that is chosen', 'The package that changes']);
});

test('each kind of line and of box differs by its width or its dashes, and not only by its colour', async () => {
    const page = await drawnAt('whole', { chosen: 'cmd/shop' });
    el('main', null, page.content);
    const looks = looksIn('light');
    const strokeOf = part => ['stroke-width', 'stroke-dasharray'].map(name => looks(part).getPropertyValue(name)).join(' ');
    const line = kind => strokeOf(byClass(linesIn(page).find(each => each.attributes.class.startsWith(`tie ${kind}`)), 'line')[0]);
    assert.deepEqual([line('direct'), line('through')], ['2px none', '2px 6px 4px']);
    const bandOf = each => looks(byClass(each, 'band')[0]).getPropertyValue('stroke');
    assert.deepEqual([...new Set(linesIn(page).filter(isMarked).map(bandOf))], ['#0969da']);
    assert.deepEqual([...new Set(linesIn(page).filter(each => !isMarked(each)).map(bandOf))], ['none'], 'the path that is chosen is 12 px wide, and no other');
    const boxOf = kind => strokeOf(all(boxesIn(page).find(each => each.attributes.class.startsWith(`box ${kind}`)), 'rect')[0]);
    assert.notEqual(boxOf('changed'), boxOf('package'));
    for (const theme of ['light', 'dark']) {
        for (const box of boxesIn(page)) {
            const colourOf = part => looksIn(theme)(part).getPropertyValue('fill');
            for (const name of all(box, 'text')) assert.ok(contrast(colourOf(name), colourOf(all(box, 'rect')[0])) >= 4.5, `${text(name)} in ${box.attributes.class}, ${theme}`);
        }
    }
    for (const box of boxesIn(page).filter(({ tag }) => tag === 'a')) {
        const edgeOf = () => ['stroke', 'stroke-width'].map(name => looksIn('light')(all(box, 'rect')[0]).getPropertyValue(name)).join(' ');
        const before = edgeOf();
        box.isUnderPointer = true;
        assert.equal(edgeOf(), isMarked(box) ? before : '#1f2328 2px', 'one that is chosen looks so under the pointer too');
        assert.equal(before, isMarked(box) ? '#0969da 3px' : '#818b98 1px');
    }
    const samples = all(byClass(page.content, 'key')[0], 'svg');
    assert.deepEqual(samples.slice(0, 3).map(sample => strokeOf(byClass(sample, 'line')[0])), ['2px none', '2px 6px 4px', '2px 6px 4px']);
    assert.equal(bandOf(samples[2]), '#0969da');
});

test('a picture of all the paths is before the lists on a wide screen, and any other is after them', async () => {
    const near = name => `Depend on it directly ${answers[name].groups[0].count}`;
    const at = async (name, isLow, more) => orderOf(await drawnAt(name, { isLow, ...more }));
    const isFirst = (order, name) => order.indexOf('drawing') >= 0 && order.indexOf('drawing') < order.indexOf(near(name));
    assert.ok(isFirst(await at('whole', false), 'whole'));
    for (const [name, isLow] of [['whole', true], ['large', true], ['large', false]]) {
        const order = await at(name, isLow);
        assert.ok(order.includes('drawing') && !isFirst(order, name), `${name}: ${order}`);
        const header = links(all((await drawnAt(name, { isLow })).content, 'header')[0]);
        assert.ok(header.some(link => link.startsWith('The picture -> ')), header.join('\n'));
    }
    assert.match(text((await drawnAt('large')).content), /Nobody could follow a picture of 50 packages, so it has only the path to the farthest\. The list has them all\./);
    assert.deepEqual((await at('direct', false)), ['How far to search', near('direct'), 'Depend on it through others 0', 'About this answer', 'Picture'].slice(answers.direct.depths.length > 1 ? 0 : 1));
    assert.match(text((await drawnAt('direct')).content), /Picture There is no path to draw: each package that was found depends on it directly\./);
    const failed = await drawnAt('whole', { load: () => Promise.reject(new Error('Failed to fetch')) });
    assert.match(text(failed.content), /The picture could not be drawn.*did not load \(Failed to fetch\)\. The list has every package, each with its path\./);
    assert.ok(orderOf(failed).indexOf('Picture') > orderOf(failed).indexOf('Depend on it through others 2'));
});

test('a high picture of all the paths has a link to the list above it', async () => {
    const told = answerOf('whole');
    const header = async () => links(all((await drawnAt('', { told })).content, 'header')[0]);
    assert.ok(!(await header()).some(link => link.startsWith('The list')));
    for (let i = 0; i < 12; i++) {
        told.nodes.push({ kind: 'package', path: `more/p${i}`, name: `./more/p${i}` });
        const at = told.nodes.length - 1;
        told.picture.couplings.push(told.couplings.length);
        told.couplings.push({ from: at, to: 0, kind: 'direct' });
        told.reached.push({ package: at, steps: 1, path: [0, at], text: 'Model · 1 reference' });
    }
    assert.ok((await header()).includes('The list -> #/impact/?package=internal%2Fstore&section=direct'));
});

test('the first screen says what was not read at every width: with its sentence, or on a narrow one with a link to it', async () => {
    const wide = await drawnAt('large');
    assert.match(text(all(wide.content, 'header')[0]), /A note of this run .* Review attention: HIGH/);
    assert.ok(links(all(wide.content, 'header')[0]).includes('What was not analyzed -> #/not-analyzed'));
    assert.deepEqual(orderOf(wide).slice(-3), ['About this answer', 'Picture', 'drawing']);
    assert.match(text(wide.content), /About this answer To keep this answer in a file/, 'the rest is above');
    const low = await drawnAt('large', { isLow: true });
    assert.match(text(all(low.content, 'header')[0]), /A note of this run/);
    assert.doesNotMatch(text(all(low.content, 'header')[0]), /Review attention/);
    assert.ok(links(all(low.content, 'header')[0]).includes('What was not analyzed -> #/not-analyzed'));
    assert.match(text(low.content), /About this answer Review attention: HIGH, 100 of 100\./);

    const narrow = await drawnAt('large', { isNarrow: true });
    assert.doesNotMatch(text(all(narrow.content, 'header')[0]), /note of this run|Review attention/);
    const inLine = page => links(byClass(all(page.content, 'header')[0], 'numbers')[0]);
    assert.deepEqual(inLine(narrow), ['Its page -> #/packages/internal/store', 'The picture -> #/impact/?package=internal%2Fstore&section=picture', 'What was not read -> #/impact/?package=internal%2Fstore&section=about-this-answer']);
    assert.deepEqual(orderOf(low), ['How far to search', 'Depend on it directly 25', 'Depend on it through others 25', 'About this answer', 'Picture', 'drawing']);
    assert.match(text(narrow.content), /About this answer A note of this run .* Review attention: HIGH, 100 of 100\. A heuristic .* See what was not analyzed/);

    const told = answerOf('large');
    delete told.not_read;
    assert.deepEqual(inLine(await drawnAt('', { told, isNarrow: true })).map(link => link.split(' ->')[0]), ['Its page', 'The picture', 'About this answer'], 'and none says so when all was read');
});

test('the last link above leads to the section with the command at every width, and says so where the section tells what was not read', async () => {
    const told = answerOf('large');
    const read = answerOf('large');
    delete read.not_read;
    for (const screen of [{}, { isLow: true }, { isNarrow: true }]) {
        for (const [each, words] of [[told, screen.isNarrow ? 'What was not read' : 'About this answer'], [read, 'About this answer']]) {
            const { content } = await drawnAt('', { told: each, ...screen });
            const above = all(byClass(all(content, 'header')[0], 'numbers')[0], 'a');
            const toSection = above.filter(link => routeOf(link.attributes.href).section === 'about-this-answer');
            assert.deepEqual(toSection.map(text), [words]);
            assert.ok(toSection[0] === above.at(-1));
            const section = content.querySelectorAll('section').find(({ attributes }) => attributes['aria-labelledby'] === 'about-this-answer');
            assert.match(text(section), /^About this answer .*golang-coupling --impact/);
            assert.equal(text(section).includes('A note of this run'), words === 'What was not read', 'the name is true of the section');
        }
    }
});

test('between the title of a list and its first package there is only the sentence of its order', async () => {
    for (const isLow of [false, true]) {
        const sections = byClass((await drawnAt('large', { isLow })).content, 'reached').map(list => list.parent.children.map(each => each.tag));
        assert.deepEqual(sections.map(each => each.slice(0, 3)), [['h2', 'p', 'ul'], ['h2', 'p', 'ul']]);
    }
});

test('a change that reaches nothing says so, with what the answer rests on and no empty list', async () => {
    for (const isLow of [false, true]) {
        const page = await drawnAt('nothing', { isLow });
        assert.match(text(page.content), /No package of the project depends on it, so a change of it reaches no other\. A note of this run .* The page of this package/);
        assert.deepEqual([orderOf(page), byClass(page.content, 'chosen').length], [['About this answer'], 0]);
    }
    const { attention, not_read: notRead, kept } = answerOf('nothing');
    for (const screen of [{}, { isLow: true }, { isNarrow: true }]) {
        const { content } = await drawnAt('nothing', screen);
        const [header, about] = ['header', 'section'].map(tag => text(content.querySelector(tag)));
        for (const want of [attention.title, attention.text, notRead]) assert.ok(header.includes(want), `${want} is above, as nothing is between the two: ${header}`);
        assert.equal(about, `About this answer ${kept.text} ${kept.command}`);
        assert.deepEqual(links(content).filter(link => /not (?:read|analyzed)/.test(link)), ['What was not analyzed -> #/not-analyzed']);
    }
});

test('the page has the command that gives the same answer, or says why it has none', async () => {
    const about = async told => text(byClass((await drawnAt('', { told })).content, 'above-parts')[0].querySelectorAll('section').find(each => each.attributes['aria-labelledby'] === 'about-this-answer'));
    const told = answerOf('whole');
    assert.equal(await about(told), `About this answer ${told.kept.text} golang-coupling --impact ./internal/store --json`);
    told.kept = { text: 'No command is shown.' };
    assert.equal(await about(told), 'About this answer No command is shown.');
});

test('nothing of the page is wider than a narrow screen, whatever the names and the path of the project are', async () => {
    const LONG = 'apps/provisioning/pkg/generated/clientset/versioned/typed/provisioning/v0alpha1';
    const longest = answerOf('large');
    for (const at of [0, 1, longest.nodes.length - 1]) Object.assign(longest.nodes[at], { path: `${LONG}/${at}`, name: `./${LONG}/${at}` });
    Object.assign(longest, { name: `./${LONG}`, title: longest.title.replace('./internal/store', `./${LONG}`) });
    const states = { ...answers, longest };
    for (const project of ['', ' /home/somebody/projects/github/a-long-name-of-an-organization-that-has-no-end/provisioning', " 'C:\\Users\\somebody\\projects\\a-long-name-of-an-organization-that-has-no-end\\provisioning'"]) {
        for (const [name, answer] of Object.entries(states)) {
            const told = structuredClone(answer);
            if (told.kept) told.kept.command = `golang-coupling --impact ${told.name} --json --max-depth 12${project}`;
            const chosen = told.reached?.at(-1);
            for (const screens of [[320, 390, 600, 767], [768]]) {
                const isNarrow = screens[0] < 768;
                const page = told.nodes ? await drawnAt('', { told, isNarrow, isLow: true, chosen: chosen && told.nodes[chosen.package].path })
                    : pageOf(panel, { view: 'impact', value: 'package=store', chosen: null, section: '' }, [], undefined, { isRefused: true, ...told }, { isNarrow, isLow: true });
                el('main', null, page.content);
                for (const screen of screens) assert.deepEqual(tooWide(page.content, screen), [], `${name} at ${screen} px${project}`);
            }
        }
    }
});

test('a command breaks after each part of a path, and in one that has no room, but not after what the path starts with', async () => {
    const told = answerOf('whole');
    told.kept.command = "golang-coupling --impact ./internal/store --json '/home/a b/shop'";
    const { content } = await drawnAt('', { told });
    const [code] = all(byClass(content, 'above-parts')[0], 'code');
    assert.deepEqual(byClass(code, 'part').map(text), ['golang-coupling', '--impact', './internal/', 'store', '--json', "'/home/", 'a', 'b/', "shop'"]);
    assert.equal(text(code), told.kept.command, 'and it is copied as it is');
});

/** The lines of a command in a room of so many letters, each piece in the first that has room for it. */
function linesOf(code, letters) {
    const lines = [''];
    for (const piece of code.children.filter(({ tag }) => tag !== 'wbr').map(child => (typeof child === 'string' ? child : text(child)))) {
        if ((lines.at(-1) + piece).trimEnd().length > letters) lines.push('');
        lines[lines.length - 1] += piece;
    }
    return lines.map(line => line.trim());
}

test('no line of a command ends with the "./" of a path on a narrow screen', async () => {
    const [LETTER, SCREEN, BESIDE] = [14 * 0.602, 320, 2 * 16 + 10]; // the space of the page and that of the code
    for (const [project, want] of [['', ['golang-coupling --impact', './internal/store --json']], [' ../projects/shop', ['golang-coupling --impact', './internal/store --json', '../projects/shop']]]) {
        const told = answerOf('whole');
        told.kept.command += project;
        const { content } = await drawnAt('', { told, isNarrow: true, isLow: true });
        const lines = linesOf(all(byClass(content, 'above-parts')[0], 'code')[0], Math.floor((SCREEN - BESIDE) / LETTER));
        assert.deepEqual(lines, want);
    }
});

test('on a narrow screen how far to search is folded, with the limit of the answer', async () => {
    const folded = page => all(page.content, 'details').map(each => [text(all(each, 'summary')[0]), all(each, 'a').length, 'open' in each.attributes]);
    assert.deepEqual(folded(await drawnAt('large', { isNarrow: true })), [['How far to search: no limit', 3, false]]);
    assert.deepEqual(folded(await drawnAt('large cut', { isNarrow: true, open: ['limits'] })), [['How far to search: 2 steps', 3, true]]);
    assert.deepEqual(folded(await drawnAt('large', { isLow: true })), []);
    assert.deepEqual(folded(await drawnAt('direct', { isNarrow: true })), [], 'nothing to choose from');
});

test('an address that chooses what is not here says so in true words', async () => {
    for (const [chosen, want] of [['nowhere', '"nowhere" is not in this analysis.'], ['internal/store', './internal/store is the package that changes.'],
        ['tools', './tools is in the project, and is not among the packages that were found here.']]) {
        const page = await drawnAt('whole', { chosen });
        assert.equal(text(byClass(page.content, 'notice')[0]), want);
        assert.ok(page.said.startsWith(want));
        assert.equal(byClass(page.content, 'is-empty').length, 1);
    }
});

test('a package has in the whole page the name of the terminal, and every link to it has its address', async () => {
    const raw = String.raw;
    const user = raw`x\xff/user`;
    const { content } = await drawnAt('odd', { chosen: user, told: { ...answerOf('odd'), farthest: { text: 'The farthest is 2 steps away:', reached: [6] } } });
    const [toUser, toIts] = [user, raw`x\xff`].map(chosen => impactOf('internal/store', undefined, { chosen }));
    const inWords = raw`"./x\xff/user". 2 steps away, through "./x\xff"`;
    assert.deepEqual(links(content).filter(link => link.endsWith(` -> ${toUser}`)), [
        raw`The farthest is 2 steps away: "./x\xff/user" -> ${toUser}`, `${inWords} -> ${toUser}`, raw`${inWords} "./x\xff/ user" -> ${toUser}`, raw`"./x\xff/user" 2 steps away, through "./x\xff" -> ${toUser}`,
    ], 'above, on the line and the box of the picture, and in the list');
    const [aside] = byClass(content, 'chosen');
    assert.match(text(aside), /^"\.\/x\\xff\/user" Close See it in the picture 2 steps away, through "\.\/x\\xff" .* 1 "\.\/x\\xff" 2 "\.\/x\\xff\/user"/);
    assert.deepEqual(links(aside).slice(2), [raw`"./x\xff" -> ${toIts}`, raw`See what a change of this package may reach -> #/impact/?package=x%5Cxff%2Fuser`, 'See the page of this package -> #/packages/x%5Cxff/user']);
    assert.doesNotMatch(content.textContent, /\u202e/);
    assert.equal(byClass(content, 'reached').flatMap(list => all(list, 'li')).filter(row => text(row).startsWith('./`c`|_d_')).length, 2, 'and what is of code for a text is of the name here');
});

test('a package whose name is not read as it is has its own page, and is offered and awaited by that name', async () => {
    const raw = String.raw;
    const itself = await opened(raw`#/impact/?package=x%5Cxff`, () => answerOf('odd itself'));
    assert.match(document.title, /^What a change of "\.\/x\\xff" may reach/);
    assert.match(itself.text, /What a change of "\.\/x\\xff" may reach .* No command that keeps this answer is shown, as the name "\.\/x\\xff" has a character/);
    assert.deepEqual(itself.asked, ['/api/impact?package=x%5Cxff']);
    const waiting = pageOf(panel, { view: 'impact', value: 'package=x%5Cxff', chosen: null, section: '' }, [], undefined, {}, {});
    assert.equal(waiting.said, raw`Finding what a change of "./x\xff" may reach…`);
    const several = await opened('#/impact/?package=user', () => ({ status: 404, document: answerOf('odd several') }));
    assert.deepEqual(links(several.element('.failure').querySelector('.list')), [
        './`c`|_d_/user -> #/impact/?package=%60c%60%7C_d_%2Fuser', raw`"./in/r\u202el/a b/user" -> #/impact/?package=in%2Fr%E2%80%AEl%2Fa+b%2Fuser`, raw`"./x\xff/user" -> #/impact/?package=x%5Cxff%2Fuser`]);
    const none = await opened('#/impact/?package=x%5Cxff%2Fnone', () => ({ status: 404, document: answerOf('odd none') }));
    assert.ok(none.text.includes(raw`No package of the project has the name "x\xff/none".`));
});

test('the way in is on the page of a package and where one is chosen among the couplings, and not on the first page', () => {
    const of = (view, value, more = {}) => links(pageOf(shop(more), { view, value, section: '' }).content).filter(link => link.includes('#/impact/'));
    assert.deepEqual(of('package', 'internal/order'), ['See what a change of it may reach -> #/impact/?package=internal%2Forder']);
    assert.deepEqual(of('overview', ''), []);
    assert.deepEqual(of('package', 'gone', { packages: [pkg('gone', { not_read: true, volatility: {} })] }), [], 'nobody can say it of a package that was not analyzed');
    const couplings = JSON.parse(readFileSync(new URL('couplings.json', import.meta.url), 'utf8')).small[''];
    const inPanel = path => links(byClass(pageOf(shop({ packages: couplings.nodes.map(node => pkg(node.path, node.not_read ? { not_read: true, volatility: {} } : {})), start: { ranking: { packages: [] } } }),
        { view: 'couplings', value: '', chosen: { chosen: path }, section: '' }, [], undefined, { told: couplings, places: null }).content, 'chosen')[0]).filter(link => link.includes('#/impact/'));
    assert.deepEqual(inPanel('internal/store'), ['See what a change of it may reach -> #/impact/?package=internal%2Fstore']);
    assert.deepEqual(inPanel(couplings.nodes.find(node => node.not_read).path), []);
});

// ---- The measures of the stylesheet ----

const pixels = value => (value === undefined ? 0 : Function(`return ${value.replace(/calc|px/g, '')}`)());

test('what is pressed in the page is a row at every width, with 8 px above and below its lines', async () => {
    const { content } = await drawnAt('large', { chosen: 'third' });
    el('main', null, content);
    const [rows, steps, filters] = [byClass(content, 'reached').flatMap(list => all(list, 'a')), byClass(content, 'steps').flatMap(list => all(list, 'a')), byClass(content, 'limits').flatMap(list => all(list, 'a'))];
    for (const [width, high] of [[390, 44], [767, 44], [768, 36], [1280, 36]]) {
        const [own, looks] = [ownLooksAt(width), looksIn('light', width)];
        for (const row of rows) {
            const [name, told] = [row.querySelector('.kind'), row.querySelector('.ends')].map(part => own(part, 'display'));
            assert.deepEqual([own(row, 'padding'), looks(row).getPropertyValue('line-height'), name, told, own(row, 'display')], ['8px 12px', '1.5', 'block', 'block', 'block'], 'two lines, of 24 and 21 px: 61 px with the space around them');
        }
        for (const step of steps) assert.deepEqual([own(step, 'min-height'), own(step, 'padding'), looks(step).getPropertyValue('line-height') ?? '24px'], [`${high}px`, '8px 0', '24px'], `${text(step)} at ${width} px`);
        for (const each of byClass(content, 'order').flatMap(told => all(told, 'a'))) assert.deepEqual([own(each, 'min-height'), own(each, 'min-width'), own(each, 'padding')], [`${high}px`, `${high}px`, '0']);
        for (const each of filters) assert.deepEqual([own(each, 'min-height'), own(each, 'min-width')], [`${high}px`, `${high}px`]);
        assert.equal(pixels(own(byClass(content, 'steps')[0], 'gap')), 8);
        const [title, farthest] = [all(content, 'header')[0], all(content, 'header')[0].querySelector('.ways')];
        assert.equal(pixels(own(title, 'gap')) + pixels(own(farthest, 'margin-bottom')), 8, 'two rows of links, one below the other');
        assert.equal(own(all(farthest, 'a')[0], 'line-height') ?? '24px', '24px');
    }
});

test('every piece of a path in a link is underlined at every width, in the rows and in what is chosen', async () => {
    const told = answerOf('whole');
    Object.assign(told.nodes[told.reached.at(-1).package], { path: 'pkg/registry/apis/provisioning', name: './pkg/registry/apis/provisioning' });
    const { content } = await drawnAt('', { told, chosen: 'pkg/registry/apis/provisioning' });
    el('main', null, content);
    for (const width of [390, 767, 768, 1280]) {
        const own = ownLooksAt(width);
        for (const piece of byClass(content, 'part').filter(each => each.closest('a') && each.closest('aside'))) {
            assert.equal(own(piece, 'text-decoration'), width < 768 ? 'underline' : undefined, `${text(piece)} at ${width} px`);
        }
        for (const row of byClass(content, 'reached').flatMap(list => all(list, 'a'))) {
            assert.equal(own(row.querySelector('.kind'), 'text-decoration'), 'underline');
            for (const piece of byClass(row, 'part')) assert.notEqual(own(piece, 'display'), 'inline-block', 'a piece that is no box in the line has the underline of the name');
        }
    }
});

test('what is chosen is a sheet over the end of the screen below 1024 px, and else a column that stays', async () => {
    const { content } = await drawnAt('large', { chosen: 'third' });
    el('main', null, content);
    const [aside] = byClass(content, 'chosen');
    for (const [width, want] of [[390, ['fixed', 'calc(45vh - 0px)', undefined]], [1023, ['fixed', 'calc(45vh - 0px)', undefined]], [1024, ['sticky', 'calc(100vh - 109px - 0px)', 'grid']], [1280, ['sticky', 'calc(100vh - 109px - 0px)', 'grid']]]) {
        const own = ownLooksAt(width);
        assert.deepEqual([own(aside, 'position'), own(aside, 'max-height'), own(byClass(content, 'couplings')[0], 'display')], want, `at ${width} px`);
        assert.equal(own(byClass(content, 'deep')[0], 'overflow-y'), 'auto');
    }
    // It starts beside the title, below the bar and the space around the page, and ends 16 px above the end of the screen.
    assert.ok(byClass(content, 'couplings')[0].contains(all(content, 'header')[0]));
    const [bar, page] = [el('header', { class: 'bar' }), el('main')].map(each => ownLooksAt(1280)(each, 'padding'));
    assert.deepEqual([bar, page], ['12px 24px', '24px 24px 48px'], '12 + 44 + 12 + 1 + 24 + 16 = 109');
    assert.deepEqual(byClass(content, 'deep')[0].contains(byClass(content, 'close')[0]), false, 'the way to close it does not move');
});

// ---- In the browser ----

const STORE = '#/impact/?package=internal%2Fstore';
const settled = () => new Promise(done => setTimeout(done, 60));
const given = address => answerOf(address.includes('max-depth=1') ? 'cut' : 'whole');
async function opened(hash, answer = given, layout = () => ({})) {
    const browser = await browserAt('#/packages/internal/store', panel);
    browser.givesLines(answer);
    browser.lays(layout);
    location.hash = hash;
    for (let i = 0; i < 8; i++) await browser.settle();
    await settled();
    return browser;
}

test('while the answer is awaited the page says of which package, and then it says what was found', async () => {
    const browser = await browserAt('#/packages/internal/store', panel);
    browser.givesLines(given);
    const answer = browser.slow();
    await browser.follow(STORE);
    assert.match(browser.text, /What a change may reach Finding what a change of \.\/internal\/store may reach…/);
    answer();
    await settled();
    assert.equal(browser.said, answers.whole.summary);
    assert.deepEqual(browser.asked, ['/api/impact?package=internal%2Fstore']);
});

test('at a commit the ways to another one lead to what is chosen in the page of a change too', async () => {
    const at = '818fd2e734a2';
    const revision = { commit: at, short: at, day: '2026-10-26' };
    const browser = await opened(`#/at/${at}/impact/?package=internal%2Fstore`, address => ({ [`/at/${at}/api/commit`]: { ...revision, earlier: 'a'.repeat(12) }, [`/at/${at}/api/panel`]: { ...panel, revision } })[address] ?? given(address));
    const back = () => links(browser.element('.at-commit')).slice(0, 2).map(link => link.split(' -> ')[1]);
    const rows = () => browser.element('.parts').querySelectorAll('li').map(item => item.querySelector('a')).filter(link => link?.attributes.href.includes('chosen='));
    for (const i of [0, 1]) {
        const { href } = rows()[i].attributes;
        await browser.follow(href);
        const here = `#${href.slice(`#/at/${at}`.length)}`;
        assert.deepEqual(back(), [here, `#/at/${'a'.repeat(12)}${here.slice(1)}`]);
        await browser.key('Escape');
        assert.equal(back()[0], STORE);
    }
});

test('the farthest is chosen by one press, and closing it gives the focus back to where it was chosen', async () => {
    const browser = await opened(STORE);
    const far = impactOf('internal/store', undefined, { chosen: 'cmd/shop' });
    const inHeader = () => browser.element('header').querySelectorAll('a').find(link => link.attributes.href === far);
    const inList = () => browser.element('.parts').querySelectorAll('li').map(item => item.querySelector('a')).find(link => link?.attributes.href === far);
    const inPicture = () => browser.element('.picture').querySelectorAll('a').find(link => link.attributes.href === far);
    for (const link of [inHeader, inList, inPicture]) {
        await browser.touch(link());
        assert.deepEqual([browser.hash, browser.focused], [far, 'chosen']);
        assert.match(text(browser.element('.steps')), /^1 \.\/internal\/store\/sql 2 \.\/cmd\/shop$/);
        await browser.key('Escape');
        assert.deepEqual([browser.hash, document.activeElement === link()], [STORE, true]);
    }
    assert.equal(browser.asked.length, 1, 'nothing is asked again');
});

test('a package of the path is chosen where the path is, and the way back chooses the one before', async () => {
    const browser = await opened(impactOf('internal/store', undefined, { chosen: 'cmd/shop' }));
    assert.equal(browser.focused, 'chosen');
    await browser.follow(impactOf('internal/store', undefined, { chosen: 'internal/store/sql' }));
    assert.match(text(browser.element('.chosen')), /^\.\/internal\/store\/sql Close See it in the picture Strength Model · 1 reference/);
    assert.equal(browser.focused, 'chosen');
    await browser.back();
    assert.match(text(browser.element('.chosen')), /^\.\/cmd\/shop Close/);
});

test('a choice only marks the page, which is then as if it was drawn again', async () => {
    const written = node => (typeof node === 'string' ? node : [node.tag, Object.entries(node.attributes).filter(([name]) => !['data-more', 'data-room'].includes(name)).sort(), node.children.map(written)]);
    const browser = await opened(STORE);
    const list = browser.element('.reached');
    for (const chosen of ['cmd/shop', 'internal/order', null]) {
        if (chosen) await browser.touch(browser.element('.parts').querySelectorAll('a').find(link => routeOf(link.attributes.href).chosen?.chosen === chosen));
        else await browser.key('Escape');
        assert.deepEqual(written(browser.element('.page')), written((await drawnAt('whole', { chosen })).content), String(chosen));
    }
    assert.equal(browser.element('.reached'), list, 'no row was drawn again');
});

test('on the way back what is chosen is where it was left in its box, with the focus on what was pressed there', async () => {
    const chosen = impactOf('internal/store', undefined, { chosen: 'cmd/shop' });
    const deep = browser => browser.element('.deep');
    for (const next of ['#/packages/cmd/shop', impactOf('cmd/shop'), impactOf('internal/store', undefined, { chosen: 'internal/store/sql' })]) {
        const browser = await opened(chosen);
        await browser.narrow(true);
        assert.equal(deep(browser).scrollTop, 0);
        await browser.scrollTo(300);
        await browser.scrollBox(deep(browser), 240);
        await browser.touch(deep(browser).querySelectorAll('a').find(link => link.attributes.href === next));
        assert.equal(browser.element('.deep')?.scrollTop ?? 0, 0, `${next} starts at its top`);
        await browser.back();
        await settled();
        assert.deepEqual([browser.hash, browser.scroll, deep(browser).scrollTop, document.activeElement.attributes.href], [chosen, 300, 240, next]);
        assert.ok(deep(browser).contains(document.activeElement));
    }
});

test('what is chosen says that more of it is out of sight, and is a stop of the keyboard, also on the way back to it', async () => {
    const [first, next] = ['cmd/shop', 'internal/store/sql'].map(chosen => impactOf('internal/store', undefined, { chosen }));
    const browser = await opened(first, given, node => (node.attributes.class === 'deep' ? { scrollHeight: 900, clientHeight: 300 } : {}));
    const signs = () => [browser.hash, browser.element('.deep').parent.attributes['data-more'], browser.element('.deep').attributes.tabindex];
    assert.deepEqual(signs(), [first, 'bottom', '0']);
    await browser.follow(next);
    assert.deepEqual(signs(), [next, 'bottom', '0']);
    await browser.back();
    assert.deepEqual(signs(), [first, 'bottom', '0']);
});

/** An answer with this many packages at each step, whose picture has all their paths. Each is reached through one of the step before, in
 *  their order or as throughAt says. */
function reaching(counts, nameAt = (step, i) => `internal/area${String(step).padStart(2, '0')}/part${String(i).padStart(2, '0')}`, throughAt = () => undefined) {
    const told = answerOf('whole');
    const nodes = [told.nodes[0]];
    const reached = [];
    let before = [{ package: 0, path: [0] }];
    counts.forEach((count, at) => {
        const step = Array.from({ length: count }, (_, i) => {
            const path = nameAt(at + 1, i);
            nodes.push({ kind: 'package', path, name: `./${path}` });
            const { path: way } = before[throughAt(at + 1) ?? Math.floor(i * before.length / count)];
            return { package: nodes.length - 1, steps: at + 1, path: [...way, nodes.length - 1], text: 'Model' };
        });
        reached.push(...step);
        before = step;
    });
    const places = reached.map((_, i) => i);
    return {
        ...told, nodes, reached, total: reached.length, farthest: { text: 'The farthest is', reached: [reached.length - 1] },
        groups: [{ ...told.groups[0], reached: places.slice(0, counts[0]) }, { ...told.groups[1], reached: places.slice(counts[0]) }],
        couplings: reached.map(({ path, steps }) => ({ from: path.at(-1), to: path.at(-2), kind: steps === 1 ? 'direct' : 'through' })), picture: { couplings: places },
    };
}

test('a picture that is wider than its frame opens on the package that changes, and shows whole what is chosen in it', async () => {
    const wide = reaching([5, 6, 3, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 2, 4, 6, 8, 7, 4]);
    const long = reaching([1, 1, 1, 1, 1, 1, 1], step => ['pkg/services/sqlstore/migrator', 'pkg/services/search/model', 'pkg/services/org', 'pkg/login/social', 'pkg/services/ssosettings/models', 'pkg/api', 'pkg/cmd'][step - 1]);
    for (const [what, told] of Object.entries({ wide, long })) {
        for (const width of [840, 358]) {
            const at = `${what} in ${width} px`;
            const name = place => told.nodes[told.reached[place].package].path;
            const choose = place => impactOf('internal/store', undefined, { chosen: name(place) });
            const browser = await opened(STORE, () => told, inFrame(width));
            const boxOf = place => browser.element('.picture').querySelectorAll('.box').find(({ attributes }) => attributes.href === choose(place));
            const changed = () => browser.element('.picture').querySelector('.wide').querySelector('.changed');
            const isIn = box => isInFrame(browser, box);
            assert.ok(isIn(changed()), at);
            assert.ok(isIn(boxOf(0)), `${at}, with what depends on it directly beside it`);

            await browser.touch(boxOf(0));
            assert.ok(isIn(boxOf(0)) && isIn(changed()), `${at}, with a path that fits`);
            const last = told.reached.length - 1;
            await browser.touch(boxOf(last));
            assert.ok(isIn(boxOf(last)), `${at}, with the farthest`);
            assert.ok(!isIn(changed()));
            const near = width === 840 ? told.reached.findIndex(({ steps }) => steps === 3) : 0;
            await browser.touch(boxOf(near));
            assert.ok(isIn(boxOf(near)) && isIn(changed()), `${at}, back near the start`);

            const direct = await opened(choose(last), () => told, inFrame(width));
            assert.ok(isInFrame(direct, direct.element('.picture').querySelectorAll('.box').find(({ attributes }) => attributes.href === choose(last))), `${at}, opened by the address`);
        }
    }
});

test('what was pressed in the picture has the focus again when it is closed, a box or a line, and the page stays where it is', async () => {
    const told = helm(); // whose lines are as high as the screen
    const close = { Escape: browser => browser.key('Escape'), Close: browser => browser.touch(browser.element('.close')), Back: browser => browser.back() };
    for (const [screen, width, start] of [[1280, 840, 480], [390, 358, 3500]]) {
        for (const [how, closeIn] of Object.entries(close)) {
            const inPicture = inFrame(width, start);
            const sheet = { top: 440, bottom: 800 };
            const browser = await opened(impactOf('pkg/chart/common'), () => told, node => (node.tag === 'aside' && screen < 1024 ? sheet : inPicture(node)));
            await browser.turnTo(screen);
            const picture = browser.element('.picture').querySelector('.wide');
            const pressed = [...picture.querySelectorAll('.box').filter(box => box.tag === 'a'), ...picture.querySelectorAll('.tie')];
            assert.equal(pressed.length, 2 * told.reached.length);
            for (const link of pressed) {
                const { top, bottom } = link.getBoundingClientRect();
                scrollTo(0, Math.max(0, scrollY + (top + bottom) / 2 - 300)); // where a person has its middle in sight
                const pressedAt = browser.scroll;
                await browser.touch(link);
                assert.equal(browser.focused, 'chosen');
                const want = how === 'Back' ? pressedAt : browser.scroll; // the way back has the page as it was left
                await closeIn(browser);
                const what = `${link.attributes.class} ${link.attributes.href}, ${how} at ${screen} px`;
                assert.ok(document.activeElement === link, `${what}: the focus is on ${document.activeElement.attributes.class}`);
                assert.equal(browser.scroll, want, what);
            }
        }
    }
});

test('a box whose page was drawn again to open its list has the focus again when it is closed, and not its line', async () => {
    const told = reaching([25, 1]);
    const browser = await opened(STORE, () => told);
    const link = browser.element('.picture').querySelectorAll('.box').findLast(box => box.attributes.href?.endsWith('part24'));
    await browser.touch(link);
    assert.ok(!browser.element('.page').contains(link), 'the row of the package was not in the list that was shown');
    await browser.key('Escape');
    assert.deepEqual([document.activeElement.attributes.class, document.activeElement.attributes.href], ['box package', link.attributes.href]);
});

test('a box that is wider than the frame is shown from its beginning, where its name is', async () => {
    const long = 'apps/provisioning/pkg/generated/clientset/versioned/typed/provisioning/v0alpha1';
    const told = reaching([1, 1], step => `${long}/${step}`);
    Object.assign(told.nodes[0], { path: long, name: `./${long}` });
    const browser = await opened(impactOf(long), () => told, inFrame(358));
    const startOf = box => box.getBoundingClientRect().left;
    assert.equal(Math.round(startOf(browser.element('.picture').querySelector('.is-subject'))), 24, 'clear of the shade');
    const far = browser.element('.picture').querySelectorAll('.box').find(({ attributes }) => attributes.href?.includes('chosen') && attributes.href.endsWith('2'));
    await browser.touch(far);
    assert.equal(Math.round(startOf(far)), EDGE, 'the first box of the picture has no more before it');
    const near = browser.element('.picture').querySelectorAll('.box').find(({ attributes }) => attributes.href?.endsWith('1'));
    await browser.touch(near);
    assert.equal(Math.round(startOf(near)), 24, 'and so has one that is chosen');
});

test('what the farthest leads to is brought in sight in a picture that is on the screen, down as well as across', async () => {
    const wide = reaching([5, 6, 3, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 2, 4, 6, 8, 7, 4]);
    const fits = reaching([1, 12]);
    const chooseFar = async (told, start) => {
        const far = impactOf('internal/store', undefined, { chosen: told.nodes[told.reached.at(-1).package].path });
        told.farthest.reached = [told.reached.length - 1];
        const inPicture = inFrame(840, start);
        const browser = await opened(STORE, () => told, node => (node.closest?.('header') ? { top: 250 - scrollY, bottom: 290 - scrollY } : inPicture(node)));
        await browser.touch(browser.element('header').querySelectorAll('a').find(link => link.attributes.href === far));
        const boxes = browser.element('.picture').querySelector('.wide').querySelectorAll('.box');
        const isOnScreen = box => box.getBoundingClientRect().top >= 16 && box.getBoundingClientRect().bottom <= 784;
        return { browser, chosen: boxes.find(({ attributes }) => attributes.href === far), isOnScreen, subject: boxes.find(box => box.tag === 'g'), first: boxes.find(({ attributes }) => attributes.href?.endsWith('part00') && attributes.class.endsWith('is-chosen')) };
    };
    for (const start of [400, 700]) {
        const { browser, chosen, isOnScreen } = await chooseFar(wide, start);
        assert.ok(isOnScreen(chosen) && isInFrame(browser, chosen), `from ${start}`);
        await browser.key('Escape');
        assert.ok(browser.scroll <= 250 - 16, 'and what was pressed is back in sight when it is closed');
    }
    const whole = await chooseFar(fits, 600);
    assert.ok([whole.chosen, whole.first, whole.subject].every(whole.isOnScreen), 'a path that fits is in sight from one end to the other');
    const tall = await chooseFar(reaching([20, 1], (step, i) => (step === 1 ? `a/part${i}` : 'a/last')), 600);
    assert.ok(tall.isOnScreen(tall.chosen));
    assert.equal((await chooseFar(fits, 900)).browser.scroll, 0, 'a picture that is not on the screen moves nothing');
});

// What the server gave for ./pkg/chart/common of Helm.
const helm = () => JSON.parse(readFileSync(new URL('helm.json', import.meta.url), 'utf8'));

/** The page of an answer on a screen of this width, where the picture is so far down in it and its frame is so far below its title. */
async function openedAt(screen, told, { start, below }) {
    const [width, high] = { 1280: [838, 800], 390: [356, 844] }[screen]; // a frame has a border on each side
    const inPicture = inFrame(width, start + below);
    const end = screen < 1024 ? high * 0.55 : high; // what is chosen is over the rest
    const browser = await opened(impactOf(told.nodes[0].path), () => told, node => {
        if (node.tag === 'aside' && screen < 1024) return { top: end, bottom: high };
        if (node.attributes.id === 'picture') return { top: start - scrollY, bottom: start + 26 - scrollY, reach: () => scrollTo(0, start - 16) };
        if (node.localName === 'a' && node.closest('header')) return { top: 200 - scrollY, bottom: 240 - scrollY };
        return inPicture(node);
    });
    globalThis.innerHeight = high;
    await browser.turnTo(screen);
    const frame = () => browser.element('.picture').querySelector('.wide');
    const boxes = () => frame().querySelectorAll('.box');
    return {
        browser, frame, boxes, width,
        linkIn: name => browser.element('header').querySelectorAll('a').find(link => text(link) === name),
        farthest: () => browser.element('header').querySelector('.ways').querySelector('a'),
        boxOf: link => boxes().find(({ attributes }) => attributes.href === link.attributes.href),
        isInSight: box => {
            const { left, right, top, bottom } = box.getBoundingClientRect();
            return left >= 0 && right <= width && top >= 0 && bottom <= end;
        },
        /** How much of the picture that is on the screen is above the first box that is in sight across. */
        /** How much of the screen is above the first box that is on it, below the top of the picture. */
        blankOnScreen: () => Math.min(...boxes().map(box => box.getBoundingClientRect()).filter(({ left, right, top, bottom }) => right > 0 && left < width && bottom > 0 && top < end).map(({ top }) => top)) - Math.max(frame().getBoundingClientRect().top, 0),
        blank: () => Math.min(...boxes().map(box => box.getBoundingClientRect()).filter(({ left, right }) => right > 0 && left < width).map(({ top }) => top)) - Math.max(frame().getBoundingClientRect().top, 0),
    };
}

test('on a narrow screen the link to the picture leads to what is chosen in it, however far below its title that is', async () => {
    const told = helm();
    const isTitleOut = [];
    for (let at = 0; at < told.reached.length; at += 4) {
        const { browser, linkIn, farthest, boxOf, isInSight, frame } = await openedAt(390, { ...told, farthest: { ...told.farthest, reached: [at] } }, { start: 2000, below: 150 });
        const link = farthest();
        await browser.touch(link);
        await browser.touch(linkIn('The picture'));
        assert.ok(isInSight(boxOf(link)), `${text(link)}: ${JSON.stringify(boxOf(link).getBoundingClientRect())}`);
        const title = browser.element('.picture').querySelector('h2');
        const isOut = title.getBoundingClientRect().top < 8;
        isTitleOut.push(isOut);
        assert.ok(document.activeElement === (isOut ? frame() : title), 'what has the focus is on the screen, with its ring');
        frame().scrollLeft = 0;
        scrollTo(0, 0);
        await browser.touch(linkIn('The picture')); // its address is the one of the page now
        assert.ok(isInSight(boxOf(link)), 'and so does the same link again');
        await browser.key('Escape');
        await browser.touch(linkIn('The picture'));
        assert.deepEqual([browser.scroll, browser.focused], [1984, 'picture'], 'with nothing chosen it leads to its title');
    }
    assert.deepEqual([...new Set(isTitleOut)].sort(), [false, true]);
});

test('a title whose ring would be off the screen does not have the focus, and the picture has it', async () => {
    const told = reaching([2, 1]);
    // The title goes up by as much as the picture is farther below it, until it is off the screen.
    const seen = {};
    for (let below = 200; below < 500; below += 4) {
        const { browser, linkIn, farthest, frame } = await openedAt(390, told, { start: 2000, below });
        await browser.touch(farthest());
        await browser.touch(linkIn('The picture'));
        const title = browser.element('.picture').querySelector('h2');
        const { top } = title.getBoundingClientRect();
        seen[top < 0 ? 'off' : top < 8 ? 'at the edge' : 'on'] = true;
        assert.ok(document.activeElement === (top < 8 ? frame() : title), `with the title at ${top} px`);
        if (top < -20) break;
    }
    assert.deepEqual(Object.keys(seen), ['on', 'at the edge', 'off']);
});

test('a link to what is far down in a picture leaves no blank above it, unless more than that would go off the screen', async () => {
    const told = reaching([20, 1, 1, 1, 1, 1, 1], undefined, step => (step === 2 ? 19 : undefined));
    for (const screen of [1280, 390]) {
        const { browser, linkIn, farthest, boxOf, isInSight, blank } = await openedAt(screen, told, { start: screen === 1280 ? 480 : 2000, below: 60 });
        const link = farthest();
        await browser.touch(link);
        if (screen === 390) await browser.touch(linkIn('The picture'));
        assert.ok(isInSight(boxOf(link)));
        assert.equal(blank(), 16, `at ${screen} px`);
    }
    const near = await openedAt(1280, reaching([5, 6, 3, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 2, 4, 6, 8, 7, 4]), { start: 480, below: 60 });
    const before = near.frame().getBoundingClientRect().top;
    await near.browser.touch(near.farthest());
    assert.ok(near.isInSight(near.boxOf(near.farthest())));
    assert.ok(near.blank() > 24 && near.blank() < near.frame().getBoundingClientRect().top - 16, `${near.blank()} px of blank, and ${near.frame().getBoundingClientRect().top} px of page above it`);
    assert.ok(before - near.frame().getBoundingClientRect().top < 24, 'so the page moved only as much as what was chosen takes');
});

test('the link to the picture leaves no blank between the top of the screen and the first box on it, also where others are above that', async () => {
    const told = helm();
    const passed = [];
    for (let at = 0; at < told.reached.length; at += 1) {
        const { browser, linkIn, farthest, boxOf, isInSight, frame, blankOnScreen } = await openedAt(390, { ...told, farthest: { ...told.farthest, reached: [at] } }, { start: 2000, below: 60 });
        const link = farthest();
        await browser.touch(link);
        await browser.touch(linkIn('The picture'));
        assert.ok(isInSight(boxOf(link)));
        const above = Math.max(frame().getBoundingClientRect().top - 16, 0);
        if (blankOnScreen() > Math.max(24, above)) passed.push(`${text(link)}: ${blankOnScreen()}, of ${above}`);
    }
    assert.deepEqual(passed, []);
});

test('on a phone the way to the picture moves the page only when more of a path of Helm comes in sight', async () => {
    const told = helm();
    const seen = { kept: 0, gained: 0, whole: 0 };
    const { browser, boxes, frame } = await openedAt(390, told, { start: 2000, below: 93 });
    const [START, END] = [16, 464.2 - 16];
    for (const { attributes: { href } } of boxes().filter(({ tag }) => tag === 'a')) {
        const box = () => boxes().find(({ attributes }) => attributes.href === href);
        await browser.scrollTo(browser.scroll + box().getBoundingClientRect().top - 269); // where the critic pressed ./pkg/chart/v2/util
        await browser.touch(box());
        const inSight = () => [...boxes().filter(isMarked), frame().querySelector('.is-subject')].filter(each => {
            const { top, bottom, left, right } = each.getBoundingClientRect();
            return top >= START && bottom <= END && left >= 0 && right <= 356;
        }).length;
        const [before, had] = [browser.scroll, inSight()];
        await browser.touch(browser.element('.deep').querySelector('a'));
        assert.ok(inSight() >= had, href);
        const path = [...boxes().filter(isMarked), frame().querySelector('.is-subject')];
        const spanOf = (from, to) => Math.max(...path.map(each => each.getBoundingClientRect()[to])) - Math.min(...path.map(each => each.getBoundingClientRect()[from]));
        if (spanOf('top', 'bottom') <= END - START && spanOf('left', 'right') <= 356) {
            seen.whole += Number(had < path.length);
            assert.equal(inSight(), path.length, `${href}: all of a path that has room is in sight`);
        }
        if (inSight() === had) {
            seen.kept++;
            assert.equal(browser.scroll, before, `${href}: nothing more is in sight`);
        } else seen.gained++;
        if (href.endsWith('chosen=pkg%2Fchart%2Fv2%2Futil')) assert.equal(browser.scroll, before, 'the case of the critic');
        await browser.key('Escape');
    }
    assert.ok(seen.kept > 5 && seen.gained > 1 && seen.whole > 1, JSON.stringify(seen));
});

test('from the last row of Helm what is chosen leads to its path in the picture, and at a commit below the line that stays', async () => {
    const told = helm();
    const at = '818fd2e734a2';
    const revision = { commit: at, short: at, day: '2026-10-26' };
    for (const [screen, start, line] of [[1280, 480, 0], [390, 6000, 0], [1280, 520, 37], [390, 6000, 45]]) {
        const { browser, boxOf, frame } = await openedAt(screen, told, { start, below: 93 });
        if (line) {
            browser.givesLines(address => ({ [`/at/${at}/api/commit`]: revision, [`/at/${at}/api/panel`]: { ...panel, revision } })[address] ?? told);
            location.hash = `#/at/${at}${impactOf(told.nodes[0].path).slice(1)}`;
            for (let i = 0; i < 12; i++) await browser.settle();
            await settled();
        }
        const row = browser.element('.parts').querySelectorAll('li').map(item => item.querySelector('a')).filter(link => link?.attributes.href.includes('chosen=')).at(-1);
        // The bottom of the picture is 1,983 px above the screen at 1280, and far below it at 390, where the lists come first.
        const far = screen === 1280 ? start + 93 + Number(frame().querySelector('svg').attributes.height) + 1983 : 300;
        await browser.scrollTo(far);
        await browser.touch(row);
        const before = browser.scroll;
        await browser.touch(browser.element('.deep').querySelector('a'));
        const { top, bottom, left, right } = boxOf(row).getBoundingClientRect();
        const [width, end] = screen === 1280 ? [838, 800] : [356, 464.2];
        const what = `${screen}, with a line of ${line} px: ${top} to ${bottom}`;
        assert.ok(top >= line + 16 && bottom <= end - 16 && left >= 0 && right <= width, what);
        await browser.back();
        assert.equal(browser.scroll, before, 'and the way back to the row');
        writeFor(''); // the addresses that the tests write are of now again
    }
});

test('a box that is pressed in the picture has all the room that its path leaves between it and the shade', async () => {
    const SHADE = 24;
    const { browser, frame, boxes, width } = await openedAt(390, helm(), { start: 2000, below: 150 });
    const whole = Number(frame().querySelector('svg').attributes.width);
    const clear = [];
    for (const box of boxes().filter(({ tag }) => tag === 'a')) {
        frame().scrollLeft += box.getBoundingClientRect().left - (width - 150) / 2; // where a person has it in sight
        await browser.touch(box);
        const { left, right } = box.getBoundingClientRect();
        const path = [...boxes().filter(isMarked), frame().querySelector('.is-subject')].map(each => each.getBoundingClientRect());
        const free = width - 3 - (Math.max(...path.map(each => each.right)) - Math.min(...path.map(each => each.left))); // of the borders
        const want = free < -3 ? SHADE : Math.min(SHADE, free); // less than a pixel, as the picture moves by whole ones
        const { scrollLeft } = frame();
        if (scrollLeft > 8) assert.ok(left - 1.5 > want - 1, `${box.attributes.href} is ${left} px from the shade on the left, of ${want}`);
        if (whole - width - scrollLeft > 8) assert.ok(width - right - 1.5 > want - 1, `${box.attributes.href} is ${width - right} px from the shade on the right, of ${want}`);
        if (free >= SHADE - 3 && free < 2 * SHADE) {
            clear.push(box);
            assert.doesNotMatch(frame().parent.attributes['data-more'], /right/, `${box.attributes.href}: the package that changes is at the end of the picture, and has no shade over it`);
        }
        await browser.key('Escape');
    }
    assert.ok(clear.length >= 3, 'the paths that have room at one end alone');
});

test('a box that is pressed in the picture moves neither end of its path off the edge, nor under a shade that was not there', async () => {
    const { browser, frame, boxes, width } = await openedAt(390, helm(), { start: 2000, below: 150 });
    const marked = () => [...boxes().filter(isMarked), frame().querySelector('.is-subject')].map(each => each.getBoundingClientRect());
    const sides = () => frame().parent.attributes['data-more'] ?? '';
    const outOf = ends => Math.max(-Math.min(...ends.map(({ left }) => left)), Math.max(...ends.map(({ right }) => right)) - width);
    const withBorders = () => [...boxes().filter(isMarked), frame().querySelector('.is-subject')].map(each => {
        const { left, right } = each.getBoundingClientRect();
        const half = parseFloat(looksIn('light')(each.querySelector('rect')).getPropertyValue('stroke-width')) / 2;
        return { left: left - half, right: right + half };
    });
    let fits = 0;
    const endedAt = new Map();
    for (const box of boxes().filter(({ tag }) => tag === 'a')) {
        for (const at of [0, 200, 409, 1000]) {
            frame().scrollLeft = at;
            const { left, right } = box.getBoundingClientRect();
            if (left < 0 || right > width) continue;
            await browser.touch(box);
            const ends = marked();
            if (Math.max(...ends.map(each => each.right)) - Math.min(...ends.map(each => each.left)) <= width) {
                fits++;
                assert.ok(outOf(ends) < 1, `${box.attributes.href} from ${at}: ${outOf(ends)} px of its path are out of sight`);
                const span = Math.max(...ends.map(each => each.right)) - Math.min(...ends.map(each => each.left));
                if (span + 4 <= width) assert.ok(outOf(withBorders()) <= 0, `${box.attributes.href} from ${at}: ${outOf(withBorders())} px of its border are out of sight`);
                if (span + 3 + 48 > width) endedAt.set(box, [...endedAt.get(box) ?? [], frame().scrollLeft]);
            }
            await browser.key('Escape');
        }
    }
    assert.ok(fits > 10, `${fits} paths`);
    assert.ok([...endedAt.values()].filter(ends => ends.length > 1).length > 3);
    for (const [box, ends] of endedAt) assert.equal(new Set(ends).size, 1, `${box.attributes.href} has one place, and ended at ${ends}`);

    // The path has 24.2 px beside it, all of them on the sides of its two ends.
    const pressed = boxes().find(({ attributes }) => attributes.href?.endsWith('chosen=internal%2Fchart%2Fv3%2Flint'));
    const subject = frame().querySelector('.is-subject');
    const ends = () => [pressed.getBoundingClientRect().left, width - subject.getBoundingClientRect().right].map(each => each.toFixed(1));
    await browser.scrollBox(frame(), 0, 409);
    assert.deepEqual([ends(), sides()], [['15.4', '8.8'], 'left']);
    await browser.touch(pressed);
    assert.deepEqual([ends(), sides()], [['22.4', '1.8'], 'left'], 'a sign on the right would put a shade over the package that changes');
    assert.equal(frame().parent.querySelector('.unseen').textContent, 'More of this picture is out of sight on the left.');
});

test('less than a pixel of a picture that is out of sight has no sign, and more than one has', async () => {
    const { browser, frame, boxes, width } = await openedAt(390, helm(), { start: 2000, below: 150 });
    const signed = [];
    for (const at of [0, 8, 9, ...Array.from({ length: 14 }, (_, i) => Number(frame().querySelector('svg').attributes.width) - width - i)]) {
        await browser.scrollBox(frame(), 0, at);
        const all = boxes().map(each => each.getBoundingClientRect());
        for (const [side, out] of [['left', -Math.min(...all.map(({ left }) => left))], ['right', Math.max(...all.map(({ right }) => right)) - width]]) {
            const isSigned = (frame().parent.attributes['data-more'] ?? '').split(' ').includes(side);
            if (out < 1) assert.ok(!isSigned, `${out} px on the ${side}`);
            if (out > 1) assert.ok(isSigned, `${out} px on the ${side}`);
            signed.push(isSigned);
        }
    }
    assert.deepEqual([...new Set(signed)].sort(), [false, true]);
});

// ---- When the place of the page is kept ----

/** Runs with a clock that goes only as it is told. */
async function byTheClock(run) {
    mock.timers.enable({ apis: ['setTimeout'] });
    try {
        await run(ms => mock.timers.tick(ms));
    } finally {
        mock.timers.reset();
    }
}
const kept = () => history.state.scroll;

test('where the page is scrolled to is kept once the scroll has ended, and not at each step of it', async () => {
    const browser = await opened(STORE);
    await byTheClock(async pass => {
        browser.scrollTo(300);
        assert.equal(kept(), 0);
        pass(149);
        assert.equal(kept(), 0, 'a browser refuses to keep a place many times in a second');
        pass(1);
        assert.equal(kept(), 300);
    });
});

test('a scroll that goes on is kept once, where it ended', async () => {
    const browser = await opened(STORE);
    await byTheClock(async pass => {
        for (const at of [100, 200, 300]) {
            browser.scrollTo(at);
            pass(100);
            assert.equal(kept(), 0, `${at} is no end`);
        }
        pass(50);
        assert.equal(kept(), 300);
    });
});

test('a scroll that had not ended when the person went back keeps nothing in the page that they went back to', async () => {
    const browser = await opened(STORE);
    await browser.scrollTo(300);
    await browser.follow('#/packages/internal/store');
    await byTheClock(async pass => {
        browser.scrollTo(500);
        await browser.back();
        assert.deepEqual([browser.hash, kept()], [STORE, 300]);
        scrollTo(0, 420); // the page is moved before it hears so
        pass(150);
        assert.equal(kept(), 300, 'the wait was for the page that was left');
    });
});

test('another limit asks the server, whose answer says that its numbers are lower bounds', async () => {
    const browser = await opened(STORE);
    await browser.follow(impactOf('internal/store', { steps: 1 }));
    await settled();
    assert.deepEqual(browser.asked, ['/api/impact?package=internal%2Fstore', '/api/impact?package=internal%2Fstore&max-depth=1']);
    assert.match(browser.said, /^At least 4 packages, .*lower bounds\.$/);
});

test('a reload has the page where it was and what is chosen at its top, where its title has the focus', async () => {
    const chosen = impactOf('internal/store', undefined, { chosen: 'cmd/shop' });
    const browser = await opened(chosen);
    await browser.scrollTo(300);
    await browser.scrollBox(browser.element('.deep'), 240);
    await browser.reload();
    await settled();
    assert.deepEqual([browser.hash, browser.scroll, browser.element('.deep').scrollTop, browser.focused], [chosen, 300, 0, 'chosen']);
});

test('what is chosen is where it was left in its box also when the way back has to ask for the answer again', async () => {
    const chosen = impactOf('internal/store', undefined, { chosen: 'cmd/shop' });
    const browser = await opened(chosen);
    await browser.scrollTo(300);
    await browser.scrollBox(browser.element('.deep'), 240);
    await browser.touch(browser.element('.deep').querySelectorAll('a').find(link => link.attributes.href === '#/packages/cmd/shop'));
    await browser.reload();
    const answer = browser.slow();
    await browser.back();
    assert.match(browser.text, /Finding what a change of/);
    await browser.scrollTo(0); // which the page that waits, being short, does by itself
    answer();
    await settled();
    assert.deepEqual([browser.hash, browser.scroll, browser.element('.deep').scrollTop, document.activeElement.attributes.href], [chosen, 300, 240, '#/packages/cmd/shop']);
});

test('below 1024 px the lists are before the picture, also when the screen gets so', async () => {
    const browser = await opened(STORE);
    const isPictureFirst = () => browser.text.indexOf('An arrow goes') < browser.text.indexOf('Depend on it directly 4');
    assert.ok(isPictureFirst());
    await browser.narrow(true);
    assert.ok(!isPictureFirst());
    browser.isWide(1023);
    await browser.follow('#/packages/internal/store');
    await browser.back();
    assert.ok(!isPictureFirst());

    const wide = await opened(STORE);
    const order = () => [wide.text.indexOf('An arrow goes') < wide.text.indexOf('Depend on it directly 4'), wide.text.indexOf('Review attention') < wide.text.indexOf('Depend on it directly 4')];
    for (const [width, isWide] of [[1024, true], [1023, false], [1024, true]]) {
        await wide.turnTo(width);
        assert.deepEqual(order(), [isWide, isWide], `the picture and what the answer asks for are above the lists at ${width} px`);
    }
});

test('on a narrow screen the link to what was not read leads to its sentence, with what is chosen as it was', async () => {
    const browser = await opened(impactOf('internal/store', undefined, { chosen: 'cmd/shop' }));
    await browser.narrow(true);
    await browser.follow(impactOf('internal/store', undefined, { chosen: 'cmd/shop' }, 'about-this-answer'));
    assert.deepEqual([browser.focused, browser.shownFrom], ['about-this-answer', 'about-this-answer']);
    assert.match(text(browser.element('.chosen')), /^\.\/cmd\/shop Close/);
});

test('who depends on the package directly has the other order as a link, and the address keeps it', async () => {
    const asked = address => answerOf(address.includes('order=strongest') ? 'strongest' : 'whole');
    const browser = await opened(STORE, asked);
    const names = () => browser.element('.reached').querySelectorAll('.kind').map(each => text(each).replaceAll(' ', ''));
    const strongest = '#/impact/?package=internal%2Fstore&order=strongest';
    assert.deepEqual(names(), ['./internal/billing', './internal/order', './internal/store/memory', './internal/store/sql']);
    await browser.follow(`${strongest}&section=direct`);
    await settled();
    assert.deepEqual(browser.asked, ['/api/impact?package=internal%2Fstore', '/api/impact?package=internal%2Fstore&order=strongest']);
    assert.deepEqual([names(), browser.focused], [['./internal/order', './internal/store/memory', './internal/billing', './internal/store/sql'], 'direct'], 'the server gave this order');
    assert.match(browser.text, /Depend on it directly 4 The strongest first, among equals the most references, and then by name\. See them by name/);

    assert.ok(browser.links.includes('1 step: 4 packages -> #/impact/?package=internal%2Fstore&max-depth=1&order=strongest'));
    await browser.follow(`${strongest}&chosen=cmd%2Fshop`);
    await browser.key('Escape');
    assert.equal(browser.hash, strongest, 'and so does what is chosen, and closed');
    assert.ok(browser.links.includes('See them by name -> #/impact/?package=internal%2Fstore&section=direct'));
});

test('another order of a list leaves the other list as it was', async () => {
    const browser = await opened(STORE, () => answerOf('large'));
    for (let i = 0; i < 2; i++) await browser.press('Show all 25');
    const rowsIn = () => browser.element('.parts').querySelectorAll('.reached').map(list => list.children.length);
    assert.deepEqual(rowsIn(), [25, 25]);
    await browser.follow('#/impact/?package=internal%2Fstore&order=strongest&section=direct');
    await settled();
    assert.deepEqual(rowsIn(), [20, 25]);
});

test('a link to what is far in a list opens that list alone', async () => {
    const browser = await opened(impactOf('internal/store', undefined, { chosen: 'far/9' }), () => answerOf('large'));
    assert.match(browser.text, /Show all 25/);
    assert.equal(browser.element('.parts').querySelectorAll('.reached')[1].children.length, 25);
    assert.equal(browser.element('.parts').querySelectorAll('.reached')[0].children.length, 20);
    const large = answerOf('large');
    for (const [at, rows] of [[19, 20], [20, 25]]) {
        const { path } = large.nodes[large.reached[large.groups[0].reached[at]].package];
        const edge = await opened(impactOf('internal/store', undefined, { chosen: path }), () => answerOf('large'));
        assert.equal(edge.element('.reached').children.length, rows, `for the row ${at + 1} of the list`);
        assert.equal(edge.element('.reached').querySelectorAll('a').filter(link => link.attributes['aria-current'] === 'true').length, 1);
    }
});

test('a name that is of no package, or an answer that does not arrive, is told with what to do', async () => {
    const none = await opened('#/impact/?package=stor&max-depth=2', () => ({ status: 404, document: answerOf('none') }));
    assert.match(none.text, /There is no answer for this address No package of the project has the name "stor"\. Search the packages for stor See all the packages/);
    assert.equal(none.said, 'No package of the project has the name "stor".');
    assert.ok(none.links.includes('Search the packages for stor -> #/search/stor'));
    const several = await opened('#/impact/?package=store&max-depth=2', () => ({ status: 404, document: answerOf('several') }));
    assert.match(several.text, /The name "store" fits 2 packages\. Choose the one that changes\./);
    assert.deepEqual(links(several.element('.failure').querySelector('.list')).map(link => link.replaceAll('/ ', '/')), [
        './internal/store -> #/impact/?package=internal%2Fstore&max-depth=2', './lib/store -> #/impact/?package=lib%2Fstore&max-depth=2'], 'and the limit stays');
    assert.ok(!several.text.includes('Search the packages'));
    const withRoot = await opened('#/impact/?package=shop', () => ({ status: 404, document: answerOf('several with the root') }));
    assert.deepEqual(links(withRoot.element('.failure').querySelector('.list')).map(link => link.replaceAll('/ ', '/')), [
        '. (package at the root of the project) -> #/impact/?package=.', './cmd/shop -> #/impact/?package=cmd%2Fshop']);
    const support = await opened('#/impact/?package=kit', () => ({ status: 404, document: answerOf('test support') }));
    assert.match(support.text, /There is no answer for this address The name "kit" is that of test support \(\.\/tests\/kit\): each file there .* is not known\. See all the packages/);
    assert.equal(support.said, answers['test support'].why);
    assert.ok(!support.text.includes('Search the packages'), 'which would find none');
    const wrong = await opened('#/impact/?max-depth=2', () => ({ status: 400, text: 'The address has to say the package that changes.\n' }));
    assert.match(wrong.text, /The address has to say the package that changes\. See all the packages/);

    const browser = await opened(STORE, () => new Error('Failed to fetch'));
    assert.match(browser.text, /What a change may reach could not be loaded\. The command that serves this panel may have ended \(Failed to fetch\)/);
    const button = () => { const each = browser.element('.failure').querySelector('button'); return [text(each), each.attributes['aria-disabled']]; };
    assert.deepEqual(button(), ['Try again', 'false']);
    browser.givesLines(given);
    const answer = browser.slow();
    await browser.press('Try again');
    assert.deepEqual(button(), ['Trying…', 'true']);
    await browser.press('Trying…');
    assert.equal(browser.asked.length, 2, 'a press while it is tried asks nothing more');
    answer();
    await settled();
    assert.match(browser.text, /What a change of \.\/internal\/store may reach/);
});
