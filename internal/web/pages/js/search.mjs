/** The directory of a package, by its true name: the document has it where the address, which is for a link alone, is another text. */
const directoryOf = pkg => pkg.directory ?? pkg.path;
const byName = (a, b) => (directoryOf(a) < directoryOf(b) ? -1 : Number(directoryOf(a) > directoryOf(b)));
const depth = pkg => directoryOf(pkg).split('/').length;

/** A name without what a text of the command writes around it: "./", the quotes when it needs them, and the "/" of a directory. */
const bare = name => name.toLowerCase().replace(/^"(\.\/.*?)"?$/s, '$1').replace(/^\.\//, '').replace(/(.)\/$/, '$1');
const wordsOf = query => bare(query.trim()).split(/\s+/).filter(Boolean);

/** What a package is called: its directory has that name, and the pages show the other. */
const namesOf = pkg => [directoryOf(pkg).toLowerCase(), bare(pkg.name)];
const importPathsOf = pkg => [pkg.import_path, pkg.import_name ?? ''].map(path => path.toLowerCase());
const isNamed = (pkg, name) => namesOf(pkg).some(each => `/${each}`.endsWith(`/${name}`));
/** Whether the query is a whole name, letter by letter: two packages may differ in the quotes, or in a space at the end. */
const isWhole = (pkg, query) => [directoryOf(pkg), `./${directoryOf(pkg)}`, pkg.name].includes(query);

/** The name that the query looks for, which some of these packages have exactly: the whole query, as a name may have spaces, or its
 *  last word. It is undefined when none has either. */
export const nameIn = (packages, query) => [bare(query), bare(query.trim()), wordsOf(query).at(-1)].find(name => name && packages.some(pkg => isNamed(pkg, name)));

/** The packages that have every word of the query in their name: those with exactly this name first, the ones with the fewest
 *  directories above them before the others, and then the rest by name. When none has, those that have it in their import path: the
 *  name of the project is in all of them, and would find them all. */
export function search(packages, query) {
    const words = wordsOf(query);
    if (words.length === 0) return [];
    const having = textsOf => packages.filter(pkg => words.every(word => textsOf(pkg).some(text => text.includes(word))));
    const byDirectory = having(namesOf);
    const found = byDirectory.length ? byDirectory : having(importPathsOf);
    const name = nameIn(found, query);
    const isIt = pkg => name !== undefined && isNamed(pkg, name);
    return [
        ...found.filter(isIt).sort((a, b) => isWhole(b, query) - isWhole(a, query) || depth(a) - depth(b) || byName(a, b)),
        ...found.filter(pkg => !isIt(pkg)).sort(byName),
    ];
}
