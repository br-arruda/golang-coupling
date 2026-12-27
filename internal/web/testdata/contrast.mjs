/** How much one colour is told from another, as the rules of access count it. */
export function contrast(...colours) {
    const light = colours.map(colour => {
        const [r, g, b] = [1, 3, 5].map(at => parseInt(colour.slice(at, at + 2), 16) / 255).map(part => (part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4));
        return 0.2126 * r + 0.7152 * g + 0.0722 * b;
    });
    return (Math.max(...light) + 0.05) / (Math.min(...light) + 0.05);
}
