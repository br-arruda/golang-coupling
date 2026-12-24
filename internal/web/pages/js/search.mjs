const byPath = (a, b) => (a.path < b.path ? -1 : Number(a.path > b.path));

/** The packages that have every word of the query in their directory: those whose name is the last word first, and each group
 *  by name. When none has, those that have it in their import path: the name of the project is in all of them, and would find
 *  them all. */
export function search(packages, query) {
    const wanted = query.trim().toLowerCase().replace(/^\.\//, '').replace(/(.)\/$/, '$1');
    if (!wanted) return [];
    const words = wanted.split(/\s+/);
    const having = pathOf => packages.filter(pkg => words.every(word => pathOf(pkg).toLowerCase().includes(word)));
    const byDirectory = having(pkg => pkg.path);
    const found = byDirectory.length ? byDirectory : having(pkg => pkg.import_path);
    const last = words.at(-1);
    const isExact = ({ path }) => `/${path.toLowerCase()}`.endsWith(`/${last}`);
    return [...found.filter(isExact).sort(byPath), ...found.filter(pkg => !isExact(pkg)).sort(byPath)];
}
