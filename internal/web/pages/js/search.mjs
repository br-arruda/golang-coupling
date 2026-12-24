const byPath = (a, b) => (a.path < b.path ? -1 : Number(a.path > b.path));
const depth = ({ path }) => path.split('/').length;

const wordsOf = query => query.trim().toLowerCase().replace(/^\.\//, '').replace(/(.)\/$/, '$1').split(/\s+/).filter(Boolean);

/** The word of the query that is read as the name of a package: the last one. */
export const nameIn = query => wordsOf(query).at(-1);

/** Whether the package has exactly the name that the query looks for. */
export const isNamed = (pkg, query) => `/${pkg.path.toLowerCase()}`.endsWith(`/${nameIn(query)}`);

/** The packages that have every word of the query in their directory: those with exactly this name first, the ones with the
 *  fewest directories above them before the others, and then the rest by name. When none has, those that have it in their
 *  import path: the name of the project is in all of them, and would find them all. */
export function search(packages, query) {
    const words = wordsOf(query);
    if (words.length === 0) return [];
    const having = pathOf => packages.filter(pkg => words.every(word => pathOf(pkg).toLowerCase().includes(word)));
    const byDirectory = having(pkg => pkg.path);
    const found = byDirectory.length ? byDirectory : having(pkg => pkg.import_path);
    return [
        ...found.filter(pkg => isNamed(pkg, query)).sort((a, b) => depth(a) - depth(b) || byPath(a, b)),
        ...found.filter(pkg => !isNamed(pkg, query)).sort(byPath),
    ];
}
