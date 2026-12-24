const byText = (a, b) => (a < b ? -1 : Number(a > b));

/** The packages that have every word of the query in their directory, the nearest first. When none has, those that have it in
 *  their import path: the name of the project is in all of them, and would find them all. */
export function search(packages, query) {
    const wanted = query.trim().toLowerCase().replace(/^\.\//, '').replace(/(.)\/$/, '$1');
    if (!wanted) return [];
    const words = wanted.split(/\s+/);
    const having = pathOf => packages.filter(pkg => words.every(word => pathOf(pkg).toLowerCase().includes(word)));
    const byDirectory = having(pkg => pkg.path);
    const found = byDirectory.length ? byDirectory : having(pkg => pkg.import_path);
    const last = words.at(-1).split('/').at(-1);
    return found
        .map(pkg => ({ pkg, far: distance(pkg.path.toLowerCase(), wanted, last) }))
        .sort((a, b) => a.far - b.far || a.pkg.path.length - b.pkg.path.length || byText(a.pkg.path, b.pkg.path))
        .map(({ pkg }) => pkg);
}

function distance(path, wanted, last) {
    const name = path.split('/').at(-1);
    if (path === wanted) return 0;
    if (name === last) return 1;
    if (name.startsWith(last)) return 2;
    return name.includes(last) ? 3 : 4;
}
