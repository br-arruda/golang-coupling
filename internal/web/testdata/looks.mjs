import { readFileSync } from 'node:fs';

// What a browser makes of the stylesheet of the panel, for the looks that a drawing has: the rules that match an element where it is
// in the page now, by its own classes and by those of what it is in, the strongest of them, and else what it has from its parent.
// It is a sheet with no width: what holds at every one, and in the dark theme when it is asked for.
const text = readFileSync(new URL('../pages/css/panel.css', import.meta.url), 'utf8').replace(/\/\*[^]*?\*\//g, '');

function rulesOf(sheet) {
    const rules = [];
    for (const [, selectors, body] of sheet.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
        const declared = [...body.matchAll(/([a-z-]+):\s*([^;]+);/g)].map(([, name, value]) => [name, value.trim()]);
        for (const selector of selectors.split(',')) rules.push({ selector: selector.trim(), declared });
    }
    return rules;
}

const [atEveryWidth] = text.split(/\n@media \(min-width: 768px\)/);
const media = /@media ([^{]+)\{((?:[^{}]|\{[^{}]*\})*)\}/g;
const plain = rulesOf(atEveryWidth.replace(media, ''));
const dark = [...atEveryWidth.matchAll(media)].filter(([, asked]) => asked.includes('prefers-color-scheme: dark')).flatMap(([, , body]) => rulesOf(body));

const classesOf = element => (element.attributes.class ?? '').split(' ').filter(Boolean);

/** Whether an element is what a part of a selector with no space says: a tag, classes and attributes. A state is of no element here. */
function isPart(element, part) {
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
    if (above.at(-1) === '>') return Boolean(element.parent) && isMatched(element.parent, above.slice(0, -1));
    for (let each = element.parent; each; each = each.parent) if (isMatched(each, above)) return true;
    return false;
}

const strengthOf = selector => (selector.match(/\.|\[|:root/g) ?? []).length * 100 + (selector.replace(/[.:][\w-]+|\[[^\]]*\]/g, '').match(/[a-z]+\d?/g) ?? []).length;

const AT_FIRST = { fill: 'rgb(0, 0, 0)', stroke: 'none', 'stroke-width': '1px', 'stroke-dasharray': 'none', 'stroke-linecap': 'butt', 'font-size': '16px', 'font-weight': '400', 'font-family': 'serif' };

function valueOf(element, name, rules) {
    let found; // an attribute is weaker than any rule
    if (!name.startsWith('--') && element.attributes[name] !== undefined) found = { value: element.attributes[name], strength: -1 };
    for (const { selector, declared } of rules) {
        const value = declared.findLast(([each]) => each === name)?.[1];
        if (value === undefined || !isMatched(element, selector.split(/\s+/))) continue;
        const strength = strengthOf(selector);
        if (!found || strength >= found.strength) found = { value, strength };
    }
    if (!found) return element.parent ? valueOf(element.parent, name, rules) : AT_FIRST[name];
    return found.value.replace(/var\((--[\w-]+)\)/g, (_, variable) => valueOf(element, variable, rules));
}

/** What getComputedStyle gives in a theme. As that of a browser, it is read when it is asked, and not before. */
export const looksIn = theme => element => ({ getPropertyValue: name => valueOf(element, name, theme === 'dark' ? [...plain, ...dark] : plain) });

/** The looks of a file that is opened alone: there is no stylesheet. */
export const looksAlone = element => ({ getPropertyValue: name => valueOf(element, name, []) });
