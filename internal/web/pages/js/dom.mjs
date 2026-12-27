/** An element with these attributes and children. A child that is a string is a text and never read as a page: the names of a
 *  project may hold anything. What is null, undefined or false is left out. */
export const el = (tag, ...rest) => filled(document.createElement(tag), ...rest);

// It names what the elements of a drawing are, and is no address: nothing asks for it.
const DRAWING = 'http://www.w3.org/2000/svg';

/** An element of a drawing, as el makes one of a page. */
export const drawn = (tag, ...rest) => filled(document.createElementNS(DRAWING, tag), ...rest);

function filled(node, attributes, ...children) {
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

/** A text whose paths break as those of a list do, and whose days do not. */
export const withPaths = (text, parts = pathParts) => text.split(/(\s+)/).map(word => (isPath(word) ? parts(word) : isDay(word) ? el('span', { class: 'day' }, word) : word));

// A line would break after each "-" of it.
const isDay = word => /^\d{4}-\d\d-\d\d\b/.test(word);

// A path of this length is in one piece in the cell of a table, and a longer one breaks in a column that is as wide as this.
const FITS_A_CELL = 20;
export const isLongPath = word => isPath(word) && word.length > FITS_A_CELL;
export const cellParts = path => (isLongPath(path) ? pathParts(path) : el('span', { class: 'part' }, path));

/** A sentence of the command with what is between two backquotes as code. One that comes after a "\" is of a name, as a "\" after
 *  another is. */
export const withCode = text => [...text.matchAll(/`([^`]+)`|(?:\\[\\`]|[^`])+|`/g)]
    .map(([part, code]) => (code ? el('code', null, code) : part.replace(/\\([\\`])/g, '$1')));
