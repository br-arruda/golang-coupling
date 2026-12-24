/** An element with these attributes and children. A child that is a string is a text and never read as a page: the names of a
 *  project may hold anything. What is null or false is left out. */
export function el(tag, attributes, ...children) {
    const node = document.createElement(tag);
    for (const [name, value] of Object.entries(attributes || {})) node.setAttribute(name, value);
    node.append(...children.flat().filter(child => child !== null && child !== false).map(child => (typeof child === 'number' ? String(child) : child)));
    return node;
}

export function button(text, action) {
    const node = el('button', { type: 'button' }, text);
    node.addEventListener('click', action);
    return node;
}
