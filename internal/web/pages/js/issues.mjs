import { el, pathParts, withCode, withPaths } from './dom.mjs';
import { FIRST_OF_A_LIST, SEVERITIES, command, count, heading, linkTo, listOf, missing, page, project } from './parts.mjs';
import { addressOf } from './route.mjs';

const inLowerCase = severity => severity.toLowerCase();

/** A text of the analysis, whose paths break as those of a list do. */
export const prose = text => withCode(text).map(part => (typeof part === 'string' ? withPaths(part) : part));

// Its colour is only of what counts for the grade: the others have the word, in an outline.
const badge = ({ severity, counts_for_grade: counts }) => el('span', { class: counts ? `severity severity-${inLowerCase(severity)}` : 'severity' }, severity);

/** The source and the target of an issue, once when they are the same. Each is a package or a count. */
function ends(issue, write) {
    const source = write(issue.source, issue.source_package);
    return issue.source === issue.target ? source : [source, ' → ', write(issue.target, issue.target_package)];
}
const endsInWords = issue => [ends(issue, name => name)].flat().join('');

/** What to do in a project of which no issue was found, which proves nothing. The first page has the link in its own list. */
export const noIssue = (hasLink = true) => el('p', null, 'No issue was found. That is no proof that there is none',
    hasLink ? [': ', el('a', { href: addressOf('overview', '', 'not-analyzed') }, 'see what was not analyzed')] : null,
    '. To keep it so, let ', command('golang-coupling --check --fail-on medium'), ' fail a build that brings one that counts for the grade.');

const toIssues = () => el('a', { href: addressOf('issues') }, 'See the issues');

/** How many issues of a severity there are, or of all of them, as the document tells it. */
const numberOf = (panel, severity) => (severity ? panel.summary[`${inLowerCase(severity)}_issues`] : panel.total_issues);

/** The issues of a severity, or all of them, in the order of the report. The first thing to do there is to open one. */
export function issuesPage(panel, filter, open) {
    const severity = SEVERITIES.find(each => inLowerCase(each) === filter);
    if (filter && !severity) return missing(panel, '', toIssues());
    const number = numberOf(panel, severity);
    const title = severity ? `${severity} issues` : 'Issues';
    const said = count(number, severity ? `${severity} issue` : 'issue');
    return page(panel, title, el('div', { class: 'page' },
        el('header', { class: 'title' }, project(panel), heading(title), number ? el('p', { class: 'quiet' }, panel.issue_standings[filter || 'all']) : null),
        panel.total_issues ? severityFilter(panel, severity) : noIssue(),
        listIn(panel, severity, number, open)), said);
}

function listIn(panel, severity, number, open) {
    const all = panel.total_issues;
    if (number) {
        const shown = severity ? panel.issues.filter(issue => issue.severity === severity) : panel.issues;
        return el('section', { 'aria-label': 'Issues' }, listOf(shown, FIRST_OF_A_LIST, 'list-issues', open,
            some => el('ul', { id: 'list-issues', class: 'list issues' }, some.map(issue => row(issue))), number));
    }
    return all ? el('p', null, `No issue of this project is ${severity}. `, el('a', { href: addressOf('issues') }, all === 1 ? 'See the other issue' : `See all ${all} issues`)) : null;
}

function severityFilter(panel, chosen) {
    const choice = (name, number, address, isChosen) => el('li', null, number || isChosen
        ? el('a', { href: address, ...(isChosen && { 'aria-current': 'page' }) }, `${name} ${number}`)
        : el('span', null, `${name} 0`));
    return el('nav', { 'aria-label': 'Severity' }, el('ul', { class: 'filter' },
        choice('All', numberOf(panel), addressOf('issues'), !chosen),
        SEVERITIES.map(name => choice(name, numberOf(panel, name), addressOf('issues', inLowerCase(name)), name === chosen))));
}

// All that a row says is in its link, for who goes from one link to the next. The issue may be of the project at another commit.
const row = (issue, at) => el('li', null, el('a', { href: addressOf('issue', issue.id, '', at) },
    el('span', { class: 'level' }, badge(issue), issue.diagnostic ? [' ', el('span', null, 'Diagnostic')] : null), ' ',
    el('span', { class: 'named' }, el('span', { class: 'kind' }, issue.issue_type), ' ', el('span', { class: 'ends' }, ends(issue, name => pathParts(name))), issue.was ? [' ', el('span', { class: 'ends' }, issue.was)] : null)));

/** A list of issues of the project at a commit. */
export const issuesAt = (issues, at, id, open) => listOf(issues.map(issue => row(issue, at)), FIRST_OF_A_LIST, id, open, shown => el('ul', { id, class: 'list issues' }, shown));

/** The issues of a package: those that count for the grade, and the others behind how many they are. The names of its lists end
 *  as this one, for a page that has many packages. */
export function issuesOf(panel, { counted, others, others_left_out: leftOut }, end, open) {
    const list = (name, places) => listOf(places.map(place => row(panel.issues[place])), FIRST_OF_A_LIST, `${name}${end}`, open,
        shown => el('ul', { id: `${name}${end}`, class: 'list issues' }, shown));
    if (counted.length === 0) return list('others', others);
    const id = `rest${end}`;
    return [list('counted', counted), leftOut ? el('details', { id, ...(open.includes(id) && { open: '' }) }, el('summary', null, leftOut), list('others', others)) : null];
}

/** An issue, and what it rests on. The first thing to do there is to read the code of its evidence, so the first is open. */
export function issuePage(panel, id, open, code) {
    const issue = panel.issues.find(each => each.id === id);
    if (!issue) return missing(panel, 'This issue', toIssues());
    const kind = panel.kinds[issue.issue_type];
    const name = (text, at) => (at === undefined ? text : linkTo(panel, { package: at }));
    return page(panel, `${issue.issue_type}: ${endsInWords(issue)}`, el('div', { class: 'page' },
        el('header', { class: 'title' },
            el('nav', { 'aria-label': 'Way back' }, el('a', { href: addressOf('overview') }, pathParts(panel.project)), el('a', { href: addressOf('issues') }, 'Issues')),
            heading(issue.issue_type),
            el('p', { class: 'ends' }, ends(issue, name)),
            el('p', { class: 'standing' }, badge(issue), el('span', null, issue.standing))),
        el('div', { class: 'halves' },
            el('section', { 'aria-labelledby': 'found' }, el('h2', { id: 'found' }, 'What was found'),
                el('p', null, withPaths(issue.description)), el('p', { class: 'quiet' }, prose(kind.why))),
            el('section', { 'aria-labelledby': 'to-do' }, el('h2', { id: 'to-do' }, 'What to do'), el('p', null, prose(issue.suggestion)))),
        el('section', { 'aria-labelledby': 'evidence' }, el('h2', { id: 'evidence' }, 'Evidence'),
            el('p', { class: 'quiet' }, kind.evidence), evidenceIn(panel, issue, open, code))));
}

function evidenceIn(panel, issue, open, code) {
    if (issue.evidence.length === 0) {
        const at = issue.source_package ?? issue.target_package;
        return at === undefined ? null : el('p', null, 'See what the volatility of the package rests on: ', linkTo(panel, { package: at }));
    }
    const items = issue.evidence.map((evidence, i) => {
        const { line, what } = evidence;
        const told = [el('span', { class: 'place' }, pathParts(line ? `${fileName(evidence)}:${line}` : fileName(evidence))), el('span', { class: 'what' }, what), manyMore(panel, evidence)];
        if (!line) return el('li', { class: 'told' }, told);
        const id = `evidence-${i}`;
        return el('li', null, el('details', { id, ...(open.includes(id) && { open: '' }) },
            el('summary', null, told), el('div', { id: `lines-${id}`, class: 'code' }, linesOf(evidence, id, code.get(keyOf(evidence))))));
    });
    return listOf(items, FIRST_OF_A_LIST, 'list-evidence', open, some => el('ul', { id: 'list-evidence', class: 'evidence' }, some));
}

/** Of which coupling the place is an example. */
function manyMore(panel, { package: at, references }) {
    if (!references) return null;
    const pkg = panel.packages[at];
    return el('span', { class: 'quiet' }, pathParts(pkg.name), `, ${count(references, 'reference')}`);
}

/** The name of the file of an evidence, as the terminal prints it. */
const fileName = ({ file, name = file }) => name;

/** The place of an evidence, which is what the server gives lines around. */
export const keyOf = ({ file, line }) => `${file}:${line}`;

/** The evidence that has this id in the page of a route, if it has a line. */
export function evidenceAt(panel, route, id) {
    if (route.view !== 'issue' || !id.startsWith('evidence-')) return undefined;
    const evidence = panel.issues.find(each => each.id === route.value)?.evidence[id.slice('evidence-'.length)];
    return evidence?.line ? evidence : undefined;
}

/** What is open in the page of a route that nobody saw yet. */
export const openFirst = (panel, route) => (evidenceAt(panel, route, 'evidence-0') ? ['evidence-0'] : []);

const rangeOf = ({ lines }) => `lines ${lines[0].number} to ${lines.at(-1).number}`;

/** What happened to the lines, which were tried so many times. */
const failureOf = tries => (tries > 1 ? `The lines still could not be shown, after ${tries} tries.` : 'The lines could not be shown.');

/** What is said of the lines to a person who does not see them arrive. */
export function saidOf(evidence, { around, why, isTrying, tries }) {
    if (isTrying) return `Loading the lines of ${fileName(evidence)}…`;
    return why ? failureOf(tries) : `${fileName(evidence)}, ${rangeOf(around)}`;
}

/** The code around a place: what the server gave, why it gave nothing, or that it is awaited. */
export function linesOf(evidence, id, state = {}) {
    const { around, why, isRefused, isTrying, tries, isPast } = state;
    if (around) {
        const { lines, changed } = around;
        return [
            changed ? el('p', { class: 'notice' }, 'This file changed after the analysis began, so the line may be another. Run the command again to see it as it is now.') : null,
            el('pre', { tabindex: '0', role: 'group', 'aria-label': `${fileName(evidence)}, ${rangeOf(around)}` }, el('span', { class: 'whole' }, lines.map(each => {
                const isIt = each.number === evidence.line;
                return el(isIt ? 'mark' : 'span', { class: 'line' }, el('span', { class: 'at' }, each.number),
                    el('span', { class: 'text' }, each.text, each.cut ? el('span', { class: 'quiet' }, ' … the line goes on') : null, '\n'));
            }))),
        ];
    }
    if (!why) return el('p', { class: 'quiet wait' }, 'Loading the lines…');
    return el('div', { class: 'failure' },
        el('p', null, `${failureOf(tries)} `, isRefused ? withPaths(why) : `The command that serves this panel may have ended (${why}).`),
        isRefused && isPast ? null : el('p', null, isRefused ? 'Run the command again to analyze the project as it is now: ' : 'Start it again, then try again: ', command('golang-coupling --web')),
        el('button', { type: 'button', 'data-does': 'read', 'data-evidence': id, 'aria-disabled': Boolean(isTrying) }, isTrying ? 'Trying…' : 'Try again'));
}
