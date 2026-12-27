import { readFileSync } from 'node:fs';

// What a browser makes of the stylesheet of the panel, on a screen of a width and in a theme: the rules that match an element where it
// is in the page now, by its own classes and by those of what it is in, the strongest of them, and else what it has from its parent.
// Nothing is laid out: where a line breaks is not known here.
const text = readFileSync(new URL('../pages/css/panel.css', import.meta.url), 'utf8').replace(/\/\*[^]*?\*\//g, '');

function rulesOf(sheet) {
    const rules = [];
    for (const [, selectors, body] of sheet.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
        const declared = [...body.matchAll(/([a-z-]+):\s*([^;]+);/g)].map(([, name, value]) => [name, value.trim()]);
        for (const selector of selectors.split(',')) rules.push({ selector: selector.trim(), declared });
    }
    return rules;
}

// The sheet in its order, each part with what it asks of the screen.
const parts = [...text.matchAll(/@media ([^{]+)\{((?:[^{}]|\{[^{}]*\})*)\}|[^{}@]+\{[^{}]*\}/g)].map(([all, asked, body]) => ({ asked: asked?.trim() ?? '', rules: rulesOf(body ?? all) }));

function rulesAt(width, theme) {
    const isMet = asked => asked.split(',').some(each => {
        const [, side, pixels] = each.match(/\((min|max)-width: (\d+)px\)/) ?? [];
        if (side) return side === 'min' ? width >= Number(pixels) : width <= Number(pixels);
        return each === '' || each.includes(`prefers-color-scheme: ${theme}`); // and no finger
    });
    return parts.filter(({ asked }) => isMet(asked)).flatMap(({ rules }) => rules);
}

const classesOf = element => (element.attributes.class ?? '').split(' ').filter(Boolean);

/** Whether an element is what a part of a selector with no space says: a tag, classes, attributes, and a tag that it has. The only state
 *  is that of an element that a test puts under the pointer. */
function isPart(element, whole) {
    const part = element.isUnderPointer ? whole.replace(':hover', '') : whole;
    const [, start, inside] = part.match(/^(:root|[^:]+):has\(([\w.-]+)\)$/) ?? [];
    if (inside) return isPart(element, start) && element.querySelector(inside) !== null;
    if (part.includes(':') && part !== ':root') return false;
    if (part === ':root') return !element.parent;
    const [, tag, rest] = part.match(/^([a-z0-9]*|\*)(.*)$/);
    if (tag && tag !== '*' && element.tag !== tag) return false;
    return (rest.match(/\.[\w-]+|\[[^\]]+\]/g) ?? []).every(each => (each[0] === '.'
        ? classesOf(element).includes(each.slice(1)) : element.attributes[each.slice(1, -1).split(/[~=]/)[0]] !== undefined));
}

function isMatched(element, parts) {
    const own = parts.at(-1);
    if (!isPart(element, own)) return false;
    const above = parts.slice(0, -1);
    if (above.length === 0) return true;
    if (above.at(-1) === '+') {
        const beside = element.parent?.children.filter(child => typeof child !== 'string') ?? [];
        const before = beside[beside.indexOf(element) - 1];
        return Boolean(before) && isMatched(before, above.slice(0, -1));
    }
    if (above.at(-1) === '>') return Boolean(element.parent) && isMatched(element.parent, above.slice(0, -1));
    for (let each = element.parent; each; each = each.parent) if (isMatched(each, above)) return true;
    return false;
}

const strengthOf = selector => (selector.match(/\.|\[|:root|:hover/g) ?? []).length * 100 + (selector.replace(/[.:][\w-]+|\[[^\]]*\]/g, '').match(/[a-z]+\d?/g) ?? []).length;

const AT_FIRST = { fill: 'rgb(0, 0, 0)', stroke: 'none', 'stroke-width': '1px', 'stroke-dasharray': 'none', 'stroke-linecap': 'butt', 'font-size': '16px', 'font-weight': '400', 'font-family': 'serif' };

function valueOf(element, name, rules) {
    const found = strongest(element, name, rules);
    if (!found) return element.parent ? valueOf(element.parent, name, rules) : AT_FIRST[name];
    return found.value.replace(/var\((--[\w-]+)\)/g, (_, variable) => valueOf(element, variable, rules));
}

// The rules that say something of a name are found once for all the elements of a page.
const known = new WeakMap();
function declaring(rules, name) {
    if (!known.has(rules)) known.set(rules, new Map());
    const byName = known.get(rules);
    if (!byName.has(name)) {
        byName.set(name, rules.flatMap(({ selector, declared }) => {
            const value = declared.findLast(([each]) => each === name)?.[1];
            return value === undefined ? [] : [{ value, strength: strengthOf(selector), parts: selector.split(/\s+/) }];
        }));
    }
    return byName.get(name);
}

/** What the sheet says of the element itself, and not of what it is in. */
function strongest(element, name, rules) {
    let found; // an attribute is weaker than any rule
    if (!name.startsWith('--') && element.attributes[name] !== undefined) found = { value: element.attributes[name], strength: -1 };
    for (const { value, strength, parts } of declaring(rules, name)) {
        if ((!found || strength >= found.strength) && isMatched(element, parts)) found = { value, strength };
    }
    return found;
}

/** What getComputedStyle gives in a theme. As that of a browser, it is read when it is asked, and not before. */
export function looksIn(theme, width = 1280) {
    const rules = rulesAt(width, theme);
    return element => ({ getPropertyValue: name => valueOf(element, name, rules) });
}

/** What the sheet says of an element itself at a width, for what no element has from its parent; undefined when it says nothing. */
export function ownLooksAt(width) {
    const rules = rulesAt(width, 'light');
    return (element, name) => strongest(element, name, rules) && valueOf(element, name, rules);
}

/** What the sheet says of an element in a state, as ":focus-visible", or of what is drawn in it, as "::after": of all that it says there,
 *  what the strongest selector does. */
export function ownLooksIn(state, width) {
    const rules = rulesAt(width, 'light').filter(({ selector }) => selector.endsWith(state)).map(({ selector, declared }) => ({ selector: selector.slice(0, -state.length), declared }));
    return (element, name) => strongest(element, name, rules)?.value;
}

/** The looks of a file that is opened alone: there is no stylesheet. */
export const looksAlone = element => ({ getPropertyValue: name => valueOf(element, name, []) });
