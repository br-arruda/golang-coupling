// As much of the page of a browser as the scripts of the panel use to write in it.
class Node {
    constructor(tag) {
        this.tag = tag;
        this.attributes = {};
        this.children = [];
        this.listeners = {};
    }
    setAttribute(name, value) { this.attributes[name] = String(value); }
    append(...children) { this.children.push(...children); }
    replaceChildren(...children) { this.children = children; }
    addEventListener(name, listener) { this.listeners[name] = listener; }
    focus() { document.activeElement = this; }
    set textContent(value) { this.children = [value]; }
    get textContent() { return this.children.map(child => (typeof child === 'string' ? child : child.textContent)).join(''); }
}

globalThis.document = { createElement: tag => new Node(tag) };

export function all(node, tag) {
    if (typeof node === 'string') return [];
    return [...(node.tag === tag ? [node] : []), ...node.children.flatMap(child => all(child, tag))];
}

// text is what a person reads, with a space between two elements.
export function text(node) {
    if (typeof node === 'string') return node;
    return node.children.map(text).join(' ').replace(/\s+/g, ' ').trim();
}

export const links = node => all(node, 'a').map(link => `${text(link)} -> ${link.attributes.href}`);
export const rows = node => all(node, 'tr').map(row => row.children.map(text).join(' | '));

const later = () => new Promise(done => setTimeout(done, 0));

/** A stand-in for the browser at this address, with the panel running in it: what a person does is a call, and what they see is
 *  a text. The answers are what the server gives to each request of the document, the last of them for good. */
export async function browserAt(hash, ...answers) {
    const ids = Object.fromEntries(['content', 'query', 'said', 'search', 'skip'].map(id => [id, new Node(id)]));
    const listeners = {};
    const entries = [{ hash, state: null }];
    let now = 0;
    const scrolled = [];
    const moveTo = place => { now = place; setTimeout(() => listeners.popstate({}), 0); };
    Node.prototype.querySelector = function (tag) { return all(this, tag)[0]; };
    Node.prototype.blur = () => { document.activeElement = null; };
    ids.query.value = '';
    Object.assign(document, { activeElement: null, title: '', getElementById: id => ids[id] ?? find(ids.content, id) });
    Object.assign(globalThis, {
        addEventListener: (name, listener) => { listeners[name] = listener; },
        scrollTo: (x, y) => scrolled.push(y),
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
        fetch: async () => {
            const answer = answers.length > 1 ? answers.shift() : answers[0];
            if (answer instanceof Error) throw answer;
            return { ok: answer.status === undefined, status: answer.status ?? 200, json: async () => answer };
        },
    });
    await import(`../pages/js/main.mjs?${browsers++}`);
    await later();
    const act = async action => { action(); await later(); await later(); };
    return {
        scrolled,
        get hash() { return location.hash; },
        get entries() { return entries.length; },
        get text() { return text(ids.content); },
        get said() { return ids.said.textContent; },
        get written() { return ids.query.value; },
        get focused() { return document.activeElement?.attributes.id === 'not-analyzed' ? 'not-analyzed' : document.activeElement?.tag ?? null; },
        follow: address => act(() => { document.activeElement = null; location.hash = address; }),
        back: () => act(() => history.back()),
        write: words => act(() => { ids.query.focus(); ids.query.value = words; ids.query.listeners.input({}); }),
        enter: () => act(() => ids.search.listeners.submit({ preventDefault() {} })),
        press: label => act(() => {
            const button = all(ids.content, 'button').find(each => text(each) === label);
            button.listeners.click?.({});
            ids.content.listeners.click({ target: { dataset: { clears: button.attributes['data-clears'] } } });
        }),
    };
}

let browsers = 0;

const find = (node, id) => {
    if (typeof node === 'string') return null;
    return node.attributes.id === id ? node : node.children.reduce((found, child) => found ?? find(child, id), null);
};
