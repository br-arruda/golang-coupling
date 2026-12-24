/** An element with these attributes and children. A child that is a string is a text and never read as a page: the names of a
 *  project may hold anything. What is null, undefined or false is left out. */
export function el(tag, attributes, ...children) {
    const node = document.createElement(tag);
    for (const [name, value] of Object.entries(attributes || {})) node.setAttribute(name, value);
    node.append(...children.flat(Infinity).filter(child => (child ?? false) !== false).map(child => (typeof child === 'number' ? String(child) : child)));
    return node;
}

// What fits in a line of a screen of 320 px, in the letters of a title and in those of the text.
const FITS_A_TITLE = 22;
export const FITS_A_LINE = 30;

/** The parts of a path, between which a line may break and nowhere else. One that fits in no line breaks where it must. */
export function pathParts(path) {
    return path.split(/(?<=\/)/).flatMap(part => {
        if (part.length > FITS_A_LINE) return [part, el('wbr')];
        return [el('span', { class: part.length > FITS_A_TITLE ? 'part long' : 'part' }, part), el('wbr')];
    }).slice(0, -1);
}

export const isPath = word => /[^/]\//.test(word);

/** A text whose paths break as those of a list do. */
export const withPaths = (text, parts = pathParts) => text.split(/(\s+)/).map(word => (isPath(word) ? parts(word) : word));

// A path of this length is in one piece in the cell of a table, and a longer one breaks in a column that is as wide as this.
const FITS_A_CELL = 24;
export const isLongPath = word => isPath(word) && word.length > FITS_A_CELL;
export const cellParts = path => (isLongPath(path) ? pathParts(path) : el('span', { class: 'part' }, path));

/** A text with what is between two backquotes as code. */
export const withCode = text => text.split(/`([^`]+)`/).map((part, i) => (i % 2 ? el('code', null, part) : part));
