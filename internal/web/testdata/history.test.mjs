import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { mock, test } from 'node:test';

import { all, browserAt, links, text } from './dom.mjs';
import { ownLooksAt, ownLooksIn } from './looks.mjs';
import { shop } from './shop.mjs';
import { drawingFor, fileNameOf } from '../pages/js/couplings.mjs';
import { timeLeft } from '../pages/js/history.mjs';
import { placesIn } from '../pages/js/picture.mjs';
import { addressOf, givenAt, routeOf, samePageAt, writeFor } from '../pages/js/route.mjs';
import { revisionPage } from '../pages/js/revision.mjs';
import { pageOf } from '../pages/js/views.mjs';

// What the server gives of the history, which a test of the command writes.
const histories = JSON.parse(readFileSync(new URL('histories.json', import.meta.url), 'utf8'));
const [A, B, C, D] = ['a', 'b', 'c', 'd'].map(letter => letter.repeat(12));
const given = (name, more = {}) => ({ left: 0, history: structuredClone(histories[name]), ...more });
const part = more => given('part', { left: 2, seconds: 2400, running: 'b'.repeat(40), ...more });
const drawn = (told, open = [], answer = {}) => pageOf(shop(), { view: 'history', value: '', section: '' }, open, undefined, { told, ...answer });
const row = (node, short) => all(node, 'li').find(each => each.attributes.id === `row-${short}`);

test('the page of the history says first whether and when the grade changed, and leads to what changed with it', () => {
    const { content, said, title } = drawn(given('whole'));
    const answer = `The grade went from B to A between ${A} of 2026-07-01 and ${B} of 2026-07-02, with 10 commits between the two that were not analyzed.`;
    assert.match(text(content), /^example\.com\/shop History The grade went from B to A between /);
    assert.equal(said, answer);
    assert.equal(title, 'History · example.com/shop · golang-coupling');
    assert.deepEqual(links(all(content, 'header')[0]).slice(1), [`See what changed with it -> #/history/?${B}`]);
    assert.match(text(all(content, 'header')[0]), /From the oldest commit to the newest: High 1 → 0 \(-1\) · .*\. 4 of 4 commits analyzed\.$/);
    const twice = links(all(drawn(given('twice')).content, 'header')[0]).slice(1);
    assert.deepEqual(twice, [`From A to B between ${A} of 2026-07-01 and ${B} of 2026-07-02 -> #/history/?${B}`, `From B to A between ${B} of 2026-07-02 and ${C} of 2026-07-03 -> #/history/?${C}`].reverse());
    assert.match(text(drawn(given('one')).content), /There is one commit to show, so there is no change to tell\. The grade at it is A\. 1 of 1 commit analyzed\./);
});

test('each commit has its numbers, what differs from the one before and the way to the project as it was then', () => {
    const { content } = drawn(given('whole'));
    assert.deepEqual(all(content, 'h3').map(text), [`${D} of 2026-07-04`, `${C} of 2026-07-03`, `${B} of 2026-07-02`, `${A} of 2026-07-01`], 'the newest first');
    assert.deepEqual(all(content, 'h3').flatMap(links), [D, C, B, A].map((name, i) => `${name} of 2026-07-0${4 - i} -> #/at/${name}/`));
    assert.match(text(row(content, B)), /Grade A Balance score 1\.000 · 1 package · 20 couplings · 1 issue: 1 Low What differs from aaaaaaaaaaaa, the one before here, with 10 commits between the two: /);
    assert.match(text(row(content, D)), /with 1 commit between the two: no number and no issue\.$/);
    assert.match(text(row(content, A)), /It is the oldest of these commits, so there is none to compare it with\.$/);

    const moved = row(content, B);
    assert.match(text(moved), /The grade went from B to A\. Before Driven by 1 high issue\(s\), of ?a ?\. Here No graded coupling issues\./);
    assert.equal(all(moved, 'details').length, 0, 'what changed with the grade is not folded');
    assert.match(text(moved), /Issues that differ: 24 only in the one before, 1 only here/);
    assert.ok(links(moved).some(link => /gone -> #\/at\/aaaaaaaaaaaa\/issue\/[0-9a-f]+$/.test(link)), 'an issue that is only in the one before is there');
    assert.ok(links(moved).some(link => /come -> #\/at\/bbbbbbbbbbbb\/issue\/[0-9a-f]+$/.test(link)));
    assert.deepEqual(all(moved, 'button').map(text), ['Show all 24']);

    const [folded] = all(row(content, C), 'details');
    assert.deepEqual([folded.attributes.open, text(all(folded, 'summary')[0])], [undefined, 'Issues that differ: 1 worse here, 1 only here']);
    assert.match(text(folded), /In both, and worse here: 1 Medium Global Complexity .* It was Low/);
    assert.equal(all(row(drawn(given('whole'), [`differs-${C}`]).content, C), 'details')[0].attributes.open, '');
    assert.doesNotMatch(text(content), /new issue|resolved/i);
});

test('a commit that has no numbers says whether it waits, is analyzed now, or could not be and what to do', () => {
    const { content } = drawn(part());
    assert.match(text(row(content, B)), /Being analyzed now…$/);
    assert.match(text(row(content, A)), /Waiting to be analyzed\.$/);
    assert.match(text(row(content, C)), /What differs from the commit before it here is told once that one is analyzed\.$/);
    assert.match(text(all(content, 'header')[0]), /So far, with 2 of 4 commits analyzed, the grade is A at each of them\. 2 of 4 commits analyzed, about 40 minutes left at the pace so far\. The analyses go on when you leave this page\.$/);
    const lost = drawn(given('lost')).content;
    assert.match(text(row(lost, B)), /It could not be analyzed: the directory internal\/ ?shop did not exist\. Start the panel again to have it tried again\.$/);
    assert.deepEqual(links(row(lost, B)), [], 'there is no project to open');
    assert.match(text(lost), /2 of 3 commits analyzed, and 1 could not be\./);
});

test('what is left is told as a person says it', () => {
    for (const [seconds, want] of [[9, 'a few seconds'], [14, 'about 10 seconds'], [89, 'about 90 seconds'], [90, 'about 2 minutes'], [2400, 'about 40 minutes'], [5400, 'about 1.5 hours'], [7200, 'about 2 hours']]) assert.equal(timeLeft(seconds), want);
});

test('a project that is awaited is told with the time that its analysis takes only where that is known', () => {
    for (const [more, want] of [[{}, 'Analyzing the project as it was on 2026-07-02. It takes about 40 seconds…'], [{ seconds: undefined }, 'Analyzing the project as it was on 2026-07-02…'], [{ seconds: undefined, is_ready: true }, 'Loading the project as it was on 2026-07-02…']]) {
        assert.equal(revisionPage(shop(), B, { commit: about(B, more) }).said, want);
    }
});

test('with no history the page says why in the words of the command, and leads on', () => {
    const why = 'There is no history to show: the panel was started with --no-git, and git has the commits; start it again without that flag.';
    const { content, said } = drawn({ left: 0, why });
    assert.match(text(content), /started with --no-git/);
    assert.equal(said, why);
    assert.deepEqual(links(content), ['example.com/shop -> #/', 'See the project as it is now -> #/']);
});

test('an address has the commit before it, in every view, and leads to the same page of another commit or of now', () => {
    try {
        writeFor(B);
        for (const [view, value, section] of [['overview', '', ''], ['overview', '', 'not-analyzed'], ['package', 'a b/c#?%', 'used-by'], ['issues', 'low', ''], ['report', '', 'contents'], ['search', 'a/b', '']]) {
            const address = addressOf(view, value, section);
            assert.ok(address.startsWith(`#/at/${B}/`), address);
            assert.deepEqual(routeOf(address), { view, value, section, at: B });
            assert.deepEqual(routeOf(samePageAt(address)), { view, value, section });
            assert.equal(samePageAt(samePageAt(address), C), address.replace(B, C));
        }
        assert.equal(givenAt('/api/graph?package=a'), `/at/${B}/api/graph?package=a`);
        assert.equal(addressOf('history', '', B, ''), `#/history/?${B}`);
    } finally {
        writeFor();
    }
    assert.deepEqual(routeOf(`#/at/${B}`), { view: 'overview', value: '', section: '', at: B });
    assert.deepEqual(routeOf(`#/at/${B}/couplings/?package=a&chosen=b`), { view: 'couplings', value: 'package=a', section: '', chosen: { chosen: 'b' }, at: B });
    assert.deepEqual(routeOf(`#/at/${B}/history/?${C}`), { view: 'history', value: '', section: C }, 'the history is of no commit alone');
    for (const none of ['#/at/', `#/at/${B}/nothing`]) assert.equal(routeOf(none).view, 'none', none);
});

/** The project as it was at a commit, as the server gives it. */
const at = (short, day = '2026-07-02') => shop({ revision: { commit: short, short, day }, grade_label: `At ${short}` });
const about = (short, more = {}) => ({ commit: short, short, day: '2026-07-02', seconds: 40, is_point: true, ...more });

/** A server that answers with what is given for each path, and at once. */
const answering = byPath => address => {
    const answer = byPath[address];
    if (answer === undefined) return { status: 404, text: `nothing at ${address}` };
    return typeof answer === 'function' ? answer() : answer;
};

/** A second passes, for all that waits for one. */
async function second(browser) {
    mock.timers.tick(1000);
    for (let i = 0; i < 4; i += 1) await browser.settle();
}
const timed = run => async () => {
    mock.timers.enable({ apis: ['setTimeout'] });
    try {
        await run();
    } finally {
        mock.timers.reset();
    }
};

test('the history goes on arriving while its page is there, and what a person has there stays', timed(async () => {
    const answers = [{ left: 0, is_reading: true }, { left: 4, history: histories.none }, part({ seconds: 40 }), part({ seconds: 30 }), given('further', { left: 1, seconds: 10, running: 'a'.repeat(40) }), given('whole')];
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ '/api/history': () => (answers.length > 1 ? answers.shift() : answers[0]) }));
    await browser.follow('#/history/');
    assert.match(browser.text, /Reading which commits there are…/);
    await second(browser);
    assert.match(browser.text, /No commit was analyzed yet, so nothing is known of the grade\. 0 of 4 commits analyzed\. How long the rest takes is not known yet\. The analyses go on/);
    assert.equal(browser.focus, 'History');
    const heard = browser.told.length;
    await second(browser);
    assert.match(browser.text, /2 of 4 commits analyzed, about 40 seconds left at the pace so far\./);
    const [before] = all(document.getElementById(`row-${C}`), 'a');
    await browser.tabTo(before);
    await second(browser);
    assert.match(browser.text, /about 30 seconds left/);
    assert.equal(document.activeElement, before, 'a row in which nothing is another is left as it was');
    await second(browser);
    assert.match(browser.text, /3 of 4 commits analyzed/);
    assert.notEqual(document.activeElement, before);
    assert.equal(browser.focus, `${C} of 2026-07-03`, 'the row is another one, and its link has the focus still');
    await second(browser);
    assert.match(browser.text, /The grade went from B to A/);
    assert.equal(browser.told.length, heard + 1, 'it is heard when all is there, and not at each step');
    assert.match(browser.said, /^All the commits are analyzed\. The grade went from B to A/);
    const { length } = browser.asked;
    await second(browser);
    assert.equal(browser.asked.length, length, 'nothing is asked for any more');
}));

test('a person who comes back to a history that went on has what it is now at once', timed(async () => {
    const answers = [part(), given('further', { left: 1, seconds: 10 })];
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ '/api/history': () => (answers.length > 1 ? answers.shift() : answers[0]) }));
    await browser.follow('#/history/');
    await browser.follow('#/');
    mock.method(Date, 'now', () => new Date().getTime() + 60000);
    try {
        await browser.back();
        assert.match(browser.text, /2 of 4/);
        mock.timers.tick(0);
        for (let i = 0; i < 4; i += 1) await browser.settle();
        assert.match(browser.text, /3 of 4/);
    } finally {
        Date.now.mock.restore();
    }
}));

test('while what is above gets longer, what is in sight stays where it is', timed(async () => {
    const answers = [part(), given('further', { left: 1, seconds: 10 })];
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ '/api/history': () => (answers.length > 1 ? answers.shift() : answers[0]) }));
    await browser.follow('#/history/');
    browser.scrollTo(600);
    let isFurther = false;
    // The commit that is read is the third, and the two above it are 300 px higher once they say what differs.
    browser.lays(node => {
        isFurther = /3 of 4/.test(browser.text);
        const top = { [`row-${B}`]: isFurther ? 400 : 100 }[node.attributes?.id];
        return top === undefined ? { top: -500, bottom: -200 } : { top, bottom: top + 80 };
    });
    await second(browser);
    assert.ok(isFurther);
    assert.equal(browser.scroll, 900);
}));

test('the numbers of the page agree while the analyses go on, and a time that is over is not told as a few seconds', () => {
    const { content } = drawn(part({ left: 1, seconds: 3 })); // the server had one more by then
    assert.match(text(all(content, 'header')[0]), /So far, with 2 of 4 commits analyzed, .* 2 of 4 commits analyzed, a few seconds left\./);
    const late = more => text(all(drawn(part(more)).content, 'header')[0]);
    assert.match(late({ seconds: 3, is_late: true }), /2 of 4 commits analyzed\. What is left takes longer than it seemed\. The analyses go on/);
    assert.match(late({ seconds: 40, is_late: true }), /about 40 seconds left/, 'what is told grows with it');
    assert.match(late({ seconds: undefined }), /2 of 4 commits analyzed\. How long the rest takes is not known yet\./, 'the first was ready after the time was asked for');
});

test('a day is in one line, and so is the line that stays', () => {
    const { content } = drawn(given('whole'));
    const days = content.querySelectorAll('.day');
    assert.equal(days.length, 6, 'two in the answer, and that of each commit');
    for (const day of days) assert.equal(ownLooksAt(390)(day, 'white-space'), 'nowrap');
});

test('a history that stops arriving is told, with what to do, and what is there stays', timed(async () => {
    const answers = [part(), new Error('Failed to fetch'), given('whole')];
    const browser = await browserAt('#/history/', shop());
    browser.givesLines(answering({ '/api/history': () => answers.shift() }));
    await browser.press('Try again');
    await second(browser);
    assert.match(browser.text, /2 of 4 commits analyzed\. The rest does not arrive: the command that serves this panel may have ended \(Failed to fetch\)\. Try again/);
    assert.match(browser.text, /Being analyzed now/);
    assert.match(browser.said, /does not arrive any more/);
    await browser.press('Try again');
    assert.match(browser.text, /4 of 4 commits analyzed\./);
}));

test('an address of a commit of the history leads to its row, and one that it does not have is told', async () => {
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ '/api/history': given('whole') }));
    location.hash = `#/history/?${B}`;
    await browser.settle();
    await browser.settle();
    assert.equal(browser.focused, B);
    assert.equal(browser.shownFrom, B);
    location.hash = `#/history/?${'e'.repeat(12)}`;
    await browser.settle();
    assert.match(browser.text, /eeeeeeeeeeee is not among the commits of this history\./);
});

test('a commit opens the project as it was then, every page says which commit it is, and one link leads back to now', async () => {
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ '/api/history': given('whole'), [`/at/${B}/api/commit`]: about(B, { earlier: A, later: C }), [`/at/${B}/api/panel`]: at(B), [`/at/${B}/api/report`]: { title: 'Report', blocks: [], sections: [] } }));
    await browser.follow('#/history/');
    await browser.follow(`#/at/${B}/`);
    await browser.settle();
    const band = () => all(document.getElementById('content'), 'nav').find(each => each.attributes.class === 'at-commit');
    assert.equal(text(band()), `At ${B}, 2026-07-02 Back to now Earlier : ${A} Later : ${C} History`);
    assert.match(browser.text, new RegExp(`At ${B}`));
    assert.equal(document.title, `Overview at ${B} · example.com/shop · golang-coupling`);
    assert.equal(browser.said, `The project at ${B}, of 2026-07-02.`);
    assert.doesNotMatch(browser.text, /as it was when the command started/);
    for (const address of ['package/', 'packages/internal/order', 'issues/', 'directories/internal', 'start/', 'search/order', 'report/', 'packages/gone']) {
        location.hash = `#/at/${B}/${address}`;
        await browser.settle();
        await browser.settle();
        assert.match(text(band()), new RegExp(`^At ${B}, 2026-07-02 Back to now`), address);
        assert.match(document.title, new RegExp(` at ${B} · `), address);
        const [, ...beside] = links(band()).map(link => link.split(' -> ')[1]);
        assert.deepEqual(beside.slice(0, 2), [`#/at/${A}/${address}`, `#/at/${C}/${address}`]);
        const outside = browser.links.filter(link => !link.includes(`-> #/at/${B}/`));
        assert.deepEqual(outside, links(band()), `${address}: every other link stays at the commit`);
    }
    assert.deepEqual(browser.asked.slice(1), [`/at/${B}/api/commit`, `/at/${B}/api/panel`, `/at/${B}/api/report`]);
    location.hash = `#/at/${B}/packages/internal/order`;
    await browser.settle();
    await browser.follow('#/packages/internal/order');
    assert.equal(band(), undefined);
    assert.equal(document.title, './internal/order · example.com/shop · golang-coupling');
    await browser.back();
    assert.equal(document.title, `./internal/order at ${B} · example.com/shop · golang-coupling`);
});

test('the mark leads to the first page of the commit that is shown, and only what leaves it says so', async () => {
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ [`/at/${B}/api/commit`]: about(B), [`/at/${B}/api/panel`]: at(B), '/at/nothing/api/commit': { status: 404, text: 'There is none.' } }));
    const home = () => document.getElementById('home').attributes.href;
    const goTo = async hash => {
        location.hash = hash;
        for (let i = 0; i < 4; i += 1) await browser.settle();
        return [home(), links(all(document.getElementById('content'), 'header')[0])[0]];
    };
    assert.deepEqual(await goTo(`#/at/${B}/packages/internal/order`), [`#/at/${B}/`, `example.com/shop -> #/at/${B}/`]);
    assert.deepEqual(await goTo('#/packages/internal/order'), ['#/', 'example.com/shop -> #/']);
    assert.deepEqual(await goTo('#/at/nothing/packages/internal/order'), ['#/', 'example.com/shop -> #/'], 'nothing of it can be shown');
});

test('at an end of the history the word of that side keeps its place and leads nowhere', async () => {
    const browser = await browserAt(`#/at/${A}/`, shop());
    browser.givesLines(answering({ [`/at/${A}/api/commit`]: about(A, { later: B }), [`/at/${A}/api/panel`]: at(A) }));
    await browser.press('Try again');
    assert.match(browser.text, new RegExp(`^At ${A}, 2026-07-02 Back to now Earlier Later : ${B} History`));
    const [earlier] = all(document.getElementById('content').querySelector('.at-commit'), 'li')[1].children;
    for (const width of [390, 1280]) assert.equal(ownLooksAt(width)(earlier, 'min-height'), width === 390 ? '44px' : '36px');
    assert.deepEqual(browser.links.slice(0, 3), ['Back to now -> #/', `Later : ${B} -> #/at/${B}/`, `History -> #/history/?${A}`]);
});

test('while the project at a commit is analyzed the page says so and for how long, and waits behind another one', timed(async () => {
    const busy = { status: 503, text: 'The panel analyzes one commit at a time.' };
    const answers = [busy, busy, at(B)];
    const browser = await browserAt('', shop());
    let open;
    browser.givesLines(answering({ '/api/history': given('whole'), [`/at/${B}/api/commit`]: about(B), [`/at/${B}/api/panel`]: () => answers.shift() }));
    await browser.follow('#/history/');
    open = browser.slow();
    await browser.follow(`#/at/${B}/`);
    assert.match(browser.text, new RegExp(`The project at ${B} Loading the commit…`));
    assert.equal(browser.focus, `The project at ${B}`);
    open();
    for (let i = 0; i < 8; i += 1) await browser.settle();
    assert.match(browser.text, /Two other commits are analyzed first, one at a time\./);
    await second(browser);
    await second(browser);
    assert.match(browser.text, new RegExp(`At ${B}`));
    assert.equal(answers.length, 0);
}));

test('a request for the project at a commit is left when the person goes elsewhere', async () => {
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ '/api/history': given('whole'), [`/at/${B}/api/commit`]: about(B), [`/at/${B}/api/panel`]: at(B), [`/at/${C}/api/commit`]: about(C), [`/at/${C}/api/panel`]: at(C) }));
    await browser.follow('#/history/');
    const open = browser.slow();
    await browser.follow(`#/at/${B}/`);
    await browser.back();
    assert.deepEqual(browser.left, [`/at/${B}/api/commit`]);
    open();
    await browser.settle();
    assert.match(browser.text, /History The grade went from B to A/, 'what was left is not shown');
    await browser.follow(`#/at/${C}/`);
    await browser.settle();
    assert.match(browser.text, new RegExp(`At ${C}`));
});

test('the project at a commit that was left while it was awaited is asked for again by who comes back', async () => {
    const browser = await browserAt('', shop());
    let open;
    browser.givesLines(answering({ [`/at/${B}/api/commit`]: () => { open = browser.slow(); return about(B); }, [`/at/${B}/api/panel`]: at(B) }));
    location.hash = `#/at/${B}/`;
    for (let i = 0; i < 4; i += 1) await browser.settle();
    await browser.back();
    assert.deepEqual(browser.left, [`/at/${B}/api/panel`]);
    open();
    await browser.settle();
    await browser.forward();
    for (let i = 0; i < 4; i += 1) await browser.settle();
    open();
    for (let i = 0; i < 4; i += 1) await browser.settle();
    assert.match(browser.text, new RegExp(`At ${B}`));
    assert.doesNotMatch(browser.text, /could not be loaded/);
});

test('a commit that was left does not touch the one that is awaited after it, which can be left too', async () => {
    const browser = await browserAt('', shop());
    const opened = [];
    const slowly = short => () => { opened.push(browser.slow()); return about(short); }; // the answer that comes after it is slow
    browser.givesLines(answering({ [`/at/${B}/api/commit`]: slowly(B), [`/at/${B}/api/panel`]: at(B), [`/at/${C}/api/commit`]: slowly(C), [`/at/${C}/api/panel`]: at(C) }));
    const settled = async () => { for (let i = 0; i < 4; i += 1) await browser.settle(); };
    location.hash = `#/at/${B}/`;
    await settled();
    location.hash = `#/at/${C}/`;
    await settled();
    opened[0](); // what was left ends now, and the commit that is awaited is asked for
    await settled();
    assert.match(browser.text, new RegExp(`The project at ${C} Analyzing the project as it was`));
    location.hash = '#/';
    await settled();
    assert.deepEqual(browser.left, [`/at/${B}/api/panel`, `/at/${C}/api/panel`]);
    opened[1]();
    await settled();
    assert.equal(document.title, 'Overview · example.com/shop · golang-coupling');
    assert.doesNotMatch(browser.text, /could not be loaded|Analyzing/);
});

test('a grade that is what it is because the clone lacks commits says so where the grade is told, with what gives them', timed(async () => {
    const reason = '1 of 1 high/critical issue(s) at worst case: the whole history would settle this.';
    const remedy = 'The history starts here; `fetch` the whole of it.';
    const { content, said } = drawn(given('cut'));
    assert.equal(said, `The grade is C at all 2 commits. ${reason} ${remedy}`);
    const [answer, how] = all(content, 'header')[0].querySelector('.live').children;
    assert.equal(text(answer), `The grade is C at all 2 commits. ${reason}`);
    assert.match(text(how), /^The history starts here; fetch ?the whole of it\.$/);
    assert.deepEqual(all(how, 'code').map(text), ['fetch']);
    assert.doesNotMatch(text(content.querySelector('.about-history')), /starts here/, 'it is said once');
    assert.match(text(content.querySelector('.about-history')), /More commits\./);

    // It is not known before the first analysis, and comes with it.
    const answers = [given('cut, to come', { left: 2 }), given('cut, in part', { left: 1 }), given('cut')];
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ '/api/history': () => answers.shift() }));
    await browser.follow('#/history/');
    assert.doesNotMatch(browser.text, /worst case/);
    await second(browser);
    assert.match(browser.text, /So far, with 1 of 2 commits analyzed, the grade is C at that one\. 1 of 1 high\/critical issue\(s\) at worst case/);
    await second(browser);
    assert.equal(browser.said, `All the commits are analyzed. The grade is C at all 2 commits. ${reason} ${remedy}`);
}));

test('the page keeps the last three commits that were opened, and asks for an older one again', async () => {
    const E = 'e'.repeat(12);
    const browser = await browserAt('', shop());
    browser.givesLines(address => { const [, , short, , what] = address.split('/'); return what === 'commit' ? about(short) : at(short); });
    const visit = async short => {
        location.hash = `#/at/${short}/`;
        for (let i = 0; i < 4; i += 1) await browser.settle();
        assert.match(browser.text, new RegExp(`At ${short}`));
        return browser.asked.length;
    };
    let asked;
    for (const short of [B, C, D]) asked = await visit(short);
    assert.equal(await visit(B), asked, 'it is there still');
    await visit(E);
    assert.ok(await visit(B) > asked + 2);
});

test('what is saved of the couplings at a commit names it', async () => {
    const [, graph] = Object.entries(JSON.parse(readFileSync(new URL('couplings.json', import.meta.url), 'utf8')).small)[0];
    const panel = shop({ revision: { commit: B, short: B, day: '2026-07-02' }, levels: { classification: [] } });
    assert.equal(fileNameOf(panel, graph), `couplings-at-${B}`);
    assert.match(drawingFor(panel, graph, await placesIn(graph)).textContent, new RegExp(`The project at ${B}, of 2026-07-02\\.`));
    try {
        writeFor(B);
        const { content } = pageOf(panel, { view: 'couplings', value: '', section: '', chosen: null }, [], undefined, { told: graph, places: await placesIn(graph) });
        assert.ok(links(content).some(link => link.startsWith(`Save these couplings (JSON) -> /at/${B}/api/graph`)));
    } finally {
        writeFor();
    }
});

test('a commit that cannot be shown says why, and leads to the history and to now', async () => {
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ '/at/nothing/api/commit': { status: 404, text: '"nothing" is none of the 131 commits that can be shown.' } }));
    location.hash = '#/at/nothing/packages/internal/order';
    for (let i = 0; i < 3; i += 1) await browser.settle();
    assert.match(browser.text, /This commit cannot be shown "nothing" is none of the 131 commits that can be shown\./);
    assert.deepEqual(browser.links.slice(-2), ['See the history -> #/history/', 'See the project as it is now -> #/']);
});

test('the lines of the evidence are those that the commit had', async () => {
    const lines = { file: 'cmd/shop/main.go', line: 21, lines: [{ number: 21, text: 'as it was' }] };
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ [`/at/${B}/api/commit`]: about(B), [`/at/${B}/api/panel`]: at(B), [`/at/${B}/api/lines?file=cmd%2Fshop%2Fmain.go&line=21`]: lines }));
    location.hash = `#/at/${B}/issue/worst`;
    for (let i = 0; i < 4; i += 1) await browser.settle();
    assert.match(browser.text, /21 ?as it was/);
    location.hash = '#/issue/worst';
    for (let i = 0; i < 2; i += 1) await browser.settle();
    assert.doesNotMatch(browser.text, /as it was/, 'the lines of now are asked for apart');
    assert.ok(browser.asked.includes('/api/lines?file=cmd%2Fshop%2Fmain.go&line=21'));
});

test('what the band above a page looks like reaches nothing of a picture', async () => {
    const graph = JSON.parse(readFileSync(new URL('couplings.json', import.meta.url), 'utf8')).small[''];
    const { content } = pageOf(shop({ levels: { classification: [] } }), { view: 'couplings', value: '', section: '', chosen: null }, [], undefined, { told: graph, places: await placesIn(graph) });
    const lines = content.querySelectorAll('.band');
    assert.ok(lines.length > 0, 'a line of the picture has a part of that name');
    for (const line of lines) for (const name of ['display', 'padding', 'background', 'border']) assert.ok(!ownLooksAt(1280)(line, name), name);
});

test('the line of a commit stays at the top of the window, and all that stays with it leaves it its room', async () => {
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ [`/at/${B}/api/commit`]: about(B), [`/at/${B}/api/panel`]: at(B) }));
    location.hash = `#/at/${B}/not-analyzed`;
    for (let i = 0; i < 4; i += 1) await browser.settle();
    const content = document.getElementById('content');
    const [band] = content.querySelectorAll('.at-commit');
    const [line] = content.querySelectorAll('.commit-line');
    for (const [width, row, space] of [[320, 44, 16], [390, 44, 16], [768, 36, 24], [1280, 36, 24]]) {
        browser.isWide(width);
        const own = ownLooksAt(width);
        const stays = width < 768 ? line : band;
        assert.deepEqual([own(stays, 'position'), own(stays, 'top'), own(stays, 'z-index'), own(line, 'white-space')], ['sticky', '0', '2', 'nowrap'], `at ${width} px`);
        const now = line.children[1];
        assert.deepEqual([text(now), own(now, 'min-height'), own(now, 'padding')], ['Back to now', `${row}px`, '0'], 'it ends 1 px above the end of the line');
        assert.equal(own(band, 'display'), width < 768 ? 'contents' : 'flex', 'what is below the line goes with the page');
        assert.match(own(stays, 'margin'), new RegExp(`^-${space}px -${space}px `), 'it is from edge to edge');
        assert.equal(getComputedStyle(document.documentElement).scrollPaddingTop, `${row + 1}px`, 'a browser stops below it');
        for (const each of [stays]) assert.equal(own(each, 'height'), `${row + 1}px`);
    }
    // The commit is whole for who hears it and under the pointer, however much of it is seen.
    const which = line.children[0];
    assert.deepEqual([which.textContent, which.attributes.title], [`At ${B}, 2026-07-02`, `At ${B}, 2026-07-02`]);
    // A link in a line of text has more below it than its own height, and would answer past the edge.
    for (const item of all(band, 'li')) assert.equal(ownLooksAt(1280)(item, 'display'), 'flex');
    assert.equal(ownLooksIn(':focus-visible', 1280)(all(band, 'a')[0], 'outline-offset'), '-2px', 'its ring is inside the line');
    // Of what stays, at its width, the measure that has the line in it.
    const page = document.createElement('html');
    const inside = (looks, more) => { const node = document.createElement('aside'); node.setAttribute('class', looks); Object.entries(more ?? {}).forEach(([name, value]) => node.setAttribute(name, value)); return node; };
    const [sheet, contents] = [inside('chosen'), inside('contents')];
    page.append(content, sheet, contents);
    const measured = (width, node, name) => ownLooksAt(width)(node, name);
    assert.equal(measured(390, sheet, 'max-height'), 'calc(45vh - 45px)', 'the sheet and the line are 45% of the height');
    assert.equal(measured(768, sheet, 'max-height'), 'calc(45vh - 37px)');
    assert.deepEqual([measured(1280, sheet, 'top'), measured(1280, sheet, 'max-height')], ['calc(16px + 37px)', 'calc(100vh - 32px - 37px)']);
    assert.deepEqual([measured(1280, contents, 'top'), measured(1280, contents, 'max-height')], ['calc(16px + 37px)', 'calc(100vh - 80px - 37px)']);
});

test('what a person touches in the history and in the band is as high as a row', async () => {
    const browser = await browserAt('', shop());
    browser.givesLines(answering({ '/api/history': given('whole'), [`/at/${B}/api/commit`]: about(B), [`/at/${B}/api/panel`]: at(B) }));
    const heights = () => {
        const content = document.getElementById('content');
        const found = content.querySelector('.at-commit') ? all(content.querySelector('.at-commit'), 'a') : all(content, 'h3').flatMap(title => all(title, 'a'));
        return found.flatMap(link => [390, 1280].map(width => ownLooksAt(width)(link, 'min-height')));
    };
    await browser.follow('#/history/');
    assert.deepEqual(new Set(heights()), new Set(['44px', '36px']));
    await browser.follow(`#/at/${B}/`);
    await browser.settle();
    assert.equal(heights().length, 4);
    assert.deepEqual(new Set(heights()), new Set(['44px', '36px']));
});
