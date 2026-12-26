import { ownLooksAt } from './looks.mjs';

// As much of the page of a browser as the scripts of the panel use to write in it.
class Node {
    constructor(tag) {
        this.tag = tag;
        this.attributes = {};
        this.children = [];
        this.listeners = {};
        this.scrollTop = 0;
    }
    setAttribute(name, value) { this.attributes[name] = String(value); }
    append(...children) { this.replaceChildren(...this.children, ...children); }
    replaceChildren(...children) {
        this.children = children;
        for (const child of children) if (typeof child !== 'string') child.parent = this;
    }
    after(node) { this.parent.replaceChildren(...this.parent.children.flatMap(child => (child === this ? [child, node] : [child]))); }
    addEventListener(name, listener) { this.listeners[name] = listener; }
    get localName() { return this.tag; }
    focus() {
        document.activeElement = this;
        const content = document.getElementById?.('content');
        if (content?.contains(this)) content.listeners.focusin?.({ target: this });
    }
    scrollIntoView() {
        document.shownFrom = this.attributes.id ?? this.tag;
        layout(this).reach?.();
    }
    removeAttribute(name) { delete this.attributes[name]; }
    getAttribute(name) { return this.attributes[name] ?? null; }
    get dataset() { return Object.fromEntries(Object.entries(this.attributes).filter(([name]) => name.startsWith('data-')).map(([name, value]) => [name.slice(5), value])); }
    /** Where the page has it, as the test lays the page out: at the top of the window, with no height, when it does not. */
    getBoundingClientRect() { return { top: 0, bottom: 0, left: 0, right: 0, ...layout(this) }; }
    /** A browser moves a box by whole pixels, not before its start, and no farther than what is in it goes, where that is laid out. */
    set scrollLeft(to) { this.movedTo = Math.max(0, Math.round(to)); }
    get scrollLeft() {
        const { scrollWidth = Infinity, clientWidth = 0 } = layout(this);
        return Math.min(this.movedTo ?? 0, Math.max(0, scrollWidth - clientWidth));
    }
    get scrollWidth() { return layout(this).scrollWidth ?? 0; }
    get clientWidth() { return layout(this).clientWidth ?? 0; }
    get scrollHeight() { return layout(this).scrollHeight ?? 0; }
    get clientHeight() { return layout(this).clientHeight ?? 0; }
    get clientLeft() { return layout(this).clientLeft ?? 0; }
    querySelector(selector) { return this.querySelectorAll(selector)[0] ?? null; }
    /** The selector is a tag, a class, a class of a tag, or "*" for all that is in it. */
    querySelectorAll(selector) {
        if (selector === '*') return within(this, node => node !== this);
        const [tag, name] = selector.split('.');
        return within(this, node => (!tag || node.tag === tag) && (!name || (node.attributes.class ?? '').split(' ').includes(name)));
    }
    contains(node) { return this === node || this.children.some(child => typeof child !== 'string' && child.contains(node)); }
    /** The only state that is asked for: whether the browser shows the focus, as it does for who uses the keyboard. */
    matches(state) { return state === ':focus-visible' && Boolean(document.isByKeyboard); }
    blur() { document.activeElement = null; }
    closest(tag) { return this.tag === tag ? this : this.parent?.closest(tag) ?? null; }
    prepend(child) {
        child.remove();
        if (child.contains(document.activeElement)) document.activeElement = null; // as a browser does with what is moved
        this.replaceChildren(child, ...this.children);
    }
    replaceWith(node) { this.parent.replaceChildren(...this.parent.children.map(child => (child === this ? node : child))); }
    remove() { this.parent.children = this.parent.children.filter(child => child !== this); }
    click() {
        if (document.getElementById('content').contains(this)) document.follow(this);
        else document.clicked?.(this);
    }
    set textContent(value) { this.children = [value]; this.told?.push(value); }
    get textContent() { return this.children.map(child => (typeof child === 'string' ? child : child.textContent)).join(''); }
}

globalThis.document = { createElement: tag => new Node(tag), createElementNS: (_, tag) => new Node(tag) };

/** The elements of a page that are wanted, in its order, which are put in one list: a test asks for them thousands of times. */
function within(node, isWanted, found = []) {
    if (typeof node === 'string') return found;
    if (isWanted(node)) found.push(node);
    for (const child of node.children) within(child, isWanted, found);
    return found;
}

export const all = (node, tag) => within(node, each => each.tag === tag);

/** What the stylesheet has at the top of the window for the line of a commit, when the page has one. */
function rootLooksAt(width, content) {
    if (!content.querySelector('.at-commit')) return 'auto';
    const root = new Node('html');
    root.children = [content];
    return ownLooksAt(width)(root, 'scroll-padding-top');
}

// text is what a person reads, with a space between two elements.
export function text(node) {
    if (typeof node === 'string') return node;
    const isInWord = child => child.tag === 'wbr' || /^(part|name|end|day)\b/.test(child.attributes?.class);
    return node.children.reduce((all, child, i) => all + (i && !isInWord(child) && !isInWord(node.children[i - 1]) ? ' ' : '') + text(child), '').replace(/\s+/g, ' ').trim();
}

export const links = node => all(node, 'a').map(link => `${text(link)} -> ${link.attributes.href}`);
export const rows = node => all(node, 'tr').map(row => row.children.map(text).join(' | '));

// A turn of the program, and no time: the clock of Windows wakes one that waits 0 ms after some 16, and the tests wait thousands of times.
const later = () => new Promise(done => setImmediate(done));

/** A stand-in for the browser at this address, with the panel running in it: what a person does is a call, and what they see is
 *  a text. The answers are what the server gives to each request of the document, the last of them for good. What it gives of the
 *  code is told with givesLines. */
export async function browserAt(hash, ...answers) {
    const onWidth = [];
    let screenWidth = 1280;
    const media = query => {
        const [, most] = query.match(/^\(max-width: (\d+)px\)$/);
        return { get matches() { return screenWidth <= Number(most); }, addEventListener: (_, listener) => { onWidth.push({ most: Number(most), listener }); } };
    };
    const ids = {};
    /** The page as the browser has it before the panel runs in it. */
    const empty = () => {
        for (const id of ['content', 'query', 'said', 'search', 'skip', 'home']) ids[id] = new Node(id);
        ids.said.told = [];
        ids.query.value = '';
        ids.query.disabled = true;
        onWidth.length = 0;
        document.activeElement = null;
    };
    const listeners = {};
    const entries = [{ hash, state: null }];
    let now = 0;
    let scroll = 0;
    const asked = [];
    const left = [];
    let lines = () => new Error('no lines');
    const moveTo = place => { now = place; setImmediate(() => listeners.popstate({})); };
    empty();
    wait = null;
    layout = () => ({});
    Object.assign(document, { title: '', getElementById: id => ids[id] ?? find(ids.content, id) });
    let height = 0;
    document.documentElement = { get scrollHeight() { return height; } };
    Object.defineProperty(globalThis, 'scrollY', { configurable: true, get: () => scroll });
    Object.assign(globalThis, {
        innerHeight: 800,
        matchMedia: media,
        getComputedStyle: element => (element === document.documentElement ? { scrollPaddingTop: rootLooksAt(screenWidth, ids.content) } : {}),
        addEventListener: (name, listener) => { listeners[name] = listener; },
        scrollTo: (x, y) => { scroll = y; },
        location: {
            get hash() { return entries[now].hash; },
            set hash(value) { entries.splice(now + 1, Infinity, { hash: value, state: null }); moveTo(now + 1); },
        },
        history: {
            get state() { return entries[now].state; },
            pushState(state, _, value) { entries.splice(now + 1, Infinity, { hash: value, state }); now += 1; },
            replaceState(state, _, value = entries[now].hash) { entries[now] = { hash: value, state }; },
            back() { moveTo(now - 1); },
        },
        fetch: async (address, { signal } = {}) => {
            if (address !== '/api/panel') asked.push(address);
            let isAnswered = false;
            signal?.addEventListener('abort', () => { if (!isAnswered) left.push(address); });
            await wait;
            if (signal?.aborted) throw new Error('it was left');
            isAnswered = true;
            const answer = address !== '/api/panel' ? lines(address) : (answers.length > 1 ? answers.shift() : answers[0]);
            if (answer instanceof Error) throw answer;
            const headers = { get: () => (answer.document ? 'application/json' : 'text/plain; charset=utf-8') }; // of what is refused
            return { ok: answer.status === undefined, status: answer.status ?? 200, headers, json: async () => answer.document ?? answer, text: async () => answer.text };
        },
    });
    const start = async () => {
        await import(`../pages/js/main.mjs?${browsers++}`);
        await later();
    };
    await start();
    const press = button => { button.focus(); ids.content.listeners.click({ target: button, preventDefault() { button.isStopped = true; } }); };
    document.follow = link => {
        press(link);
        if (!link.isStopped) location.hash = link.attributes.href;
    };
    const turnTo = async width => {
        const heard = onWidth.filter(({ most }) => (screenWidth <= most) !== (width <= most));
        screenWidth = width;
        await later();
        heard.forEach(({ listener }) => listener());
    };
    const act = async action => { action(); await later(); await later(); };
    return {
        get scroll() { return scroll; },
        get shownFrom() { return document.shownFrom; },
        get links() { return links(ids.content); },
        get canSearch() { return !ids.query.disabled; },
        /** What has the focus: its text, or its name when it has none. */
        get focus() { return document.activeElement && (text(document.activeElement) || document.activeElement.tag); },
        /** Lays the page out: what the function gives of each element is where it is. */
        lays: where => { layout = where; },
        /** How high the whole page is, in a window of 800 px. */
        isHigh: value => { height = value; },
        resize: () => listeners.resize({}),
        /** The screen is as narrow as that of a phone, or it is not. */
        narrow: isSo => turnTo(isSo ? 390 : 1280),
        /** The screen gets this wide, which the page hears where it asked for a width that is between that and the one it had. */
        turnTo,
        /** The page is loaded again. The browser keeps the history with the state of each entry, and nothing else. */
        reload: async () => {
            empty();
            scroll = 0;
            await start();
        },
        /** The screen is this wide, and as wide as that from then on: what the page heard of its width does not change. */
        isWide: value => { screenWidth = value; },
        key: name => act(() => listeners.keydown({ key: name })),
        element: selector => ids.content.querySelector(selector),
        /** The box of an element is scrolled by the person. */
        scrollBox: (box, y, x = 0) => { Object.assign(box, { scrollTop: y, scrollLeft: x }); listeners.scroll({ target: box }); return new Promise(done => setTimeout(done, 160)); },
        scrollTo: y => { scroll = y; listeners.scroll({ target: document }); return new Promise(done => setTimeout(done, 160)); },
        /** What the server answers to a request of lines, by its address: an answer, or an error. */
        givesLines: answer => { lines = answer; },
        /** The addresses of the lines that were asked for. */
        get asked() { return asked; },
        /** Those of the requests that were left before their answer. */
        get left() { return left; },
        slow: () => { let answer; wait = new Promise(done => { answer = done; }); return answer; },
        settle: later,
        get hash() { return location.hash; },
        get entries() { return entries.length; },
        get text() { return text(ids.content); },
        /** All that was put in the element that a reader of screens says, also what it had already. */
        get told() { return ids.said.told; },
        get said() { return ids.said.textContent; },
        get written() { return ids.query.value; },
        get focused() { return document.activeElement?.attributes.id ?? document.activeElement?.tag ?? null; },
        follow: address => act(() => {
            const link = all(ids.content, 'a').find(each => each.attributes.href === address);
            if (!link) throw new Error(`no link leads to ${address}`);
            press(link);
            if (!link.isStopped) location.hash = address;
        }),
        /** The focus gets to an element by the keyboard. */
        tabTo: element => act(() => { document.isByKeyboard = true; element.focus(); document.isByKeyboard = false; }),
        /** An element of the page is pressed, as what is drawn in a link of the picture. */
        touch: element => act(() => {
            press(element);
            const link = element.closest('a');
            if (!link.isStopped && !element.isStopped) location.hash = link.attributes.href;
        }),
        back: () => act(() => history.back()),
        forward: () => act(() => moveTo(now + 1)),
        write: words => act(() => { ids.query.focus(); ids.query.value = words; ids.query.listeners.input({}); }),
        enter: () => act(() => ids.search.listeners.submit({ preventDefault() {} })),
        press: label => act(() => press(all(ids.content, 'button').find(each => text(each) === label))),
        toggle: (id, open) => act(() => ids.content.listeners.toggle({ target: { id, open } })),
    };
}

let browsers = 0;
let wait = null;
let layout = () => ({});

const find = (node, id) => {
    if (typeof node === 'string') return null;
    return node.attributes.id === id ? node : node.children.reduce((found, child) => found ?? find(child, id), null);
};
