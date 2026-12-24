import { el, pathParts, withCode } from './dom.mjs';
import { FIRST_OF_A_LIST, SEVERITIES, command, count, heading, linkTo, listOf, missing, page, project } from './parts.mjs';
import { addressOf } from './route.mjs';

const inLowerCase = severity => severity.toLowerCase();

/** A text of the analysis, whose paths break as those of a list do. */
export const prose = text => withCode(text).map(part => (typeof part === 'string'
    ? part.split(/(\s+)/).map(word => (/[^/]\//.test(word) ? pathParts(word) : word)) : part));

// Its colour is only of what counts for the grade: the others have the word, in an outline.
const badge = ({ severity, counts_for_grade: counts }) => el('span', { class: counts ? `severity severity-${inLowerCase(severity)}` : 'severity' }, severity);

/** The source and the target of an issue, once when they are the same. Each is a package or a count. */
function ends(issue, write) {
    const source = write(issue.source, issue.source_package);
    return issue.source === issue.target ? source : [source, ' → ', write(issue.target, issue.target_package)];
}
const endsInWords = issue => [ends(issue, name => name)].flat().join('');

/** What to do in a project of which no issue was found, which proves nothing. */
export const noIssue = () => el('p', null, 'No issue was found. That is no proof that there is none: ',
    el('a', { href: addressOf('overview', '', 'not-analyzed') }, 'see what was not analyzed'),
    '. To keep it so, let ', command('golang-coupling --check --fail-on medium'), ' fail a build that brings one that counts for the grade.');

const toIssues = () => el('a', { href: addressOf('issues') }, 'See the issues');

/** The issues of a severity, or all of them, in the order of the report. The first thing to do there is to open one. */
export function issuesPage(panel, filter, open) {
    const severity = SEVERITIES.find(each => inLowerCase(each) === filter);
    if (filter && !severity) return missing(panel, '', toIssues());
    const all = panel.issues;
    const shown = severity ? all.filter(issue => issue.severity === severity) : all;
    const title = severity ? `${severity} issues` : 'Issues';
    const said = `${shown.length} ${severity ? `${severity} ` : ''}${shown.length === 1 ? 'issue' : 'issues'}`;
    return page(panel, title, el('div', { class: 'page' },
        el('header', { class: 'title' }, project(panel), heading(title), shown.length ? el('p', { class: 'quiet' }, whatCounts(shown)) : null),
        all.length ? severityFilter(all, severity) : noIssue(),
        listIn(shown, severity, all.length, open)), said);
}

function listIn(shown, severity, all, open) {
    if (shown.length) {
        return el('section', { 'aria-label': 'Issues' }, listOf(shown, FIRST_OF_A_LIST, 'list-issues', open,
            some => el('ul', { id: 'list-issues', class: 'list issues' }, some.map(row))));
    }
    return all ? el('p', null, `No issue of this project is ${severity}. `, el('a', { href: addressOf('issues') }, all === 1 ? 'See the other issue' : `See all ${all} issues`)) : null;
}

/** How many of these issues the grade has, and which it leaves out. */
function whatCounts(all) {
    const graded = all.filter(issue => issue.counts_for_grade).length;
    const hasLow = all.some(issue => issue.severity === 'Low');
    const hasDiagnostic = all.some(issue => issue.diagnostic);
    const order = all.length > 1 ? 'The worst first. ' : '';
    if (graded === all.length) return `${order}${all.length === 1 ? 'It counts' : `All ${all.length} count`} for the grade.`;
    let left = hasLow ? 'Low issues do not.' : 'Diagnostics do not.';
    if (hasLow && hasDiagnostic) left = 'Low issues and diagnostics do not.';
    const what = hasDiagnostic ? ' A diagnostic is a place to look into, and no verdict.' : '';
    return `${order}${graded} of ${all.length} ${graded === 1 ? 'counts' : 'count'} for the grade. ${left}${what}`;
}

function severityFilter(all, chosen) {
    const choice = (name, number, address, isChosen) => el('li', null, number || isChosen
        ? el('a', { href: address, ...(isChosen && { 'aria-current': 'page' }) }, `${name} ${number}`)
        : el('span', null, `${name} 0`));
    return el('nav', { 'aria-label': 'Severity' }, el('ul', { class: 'filter' },
        choice('All', all.length, addressOf('issues'), !chosen),
        SEVERITIES.map(name => choice(name, all.filter(issue => issue.severity === name).length, addressOf('issues', inLowerCase(name)), name === chosen))));
}

// All that a row says is in its link, for who goes from one link to the next.
const row = issue => el('li', null, el('a', { href: addressOf('issue', issue.id) },
    el('span', { class: 'level' }, badge(issue), issue.diagnostic ? [' ', el('span', null, 'Diagnostic')] : null), ' ',
    el('span', { class: 'named' }, el('span', { class: 'kind' }, issue.issue_type), ' ', el('span', { class: 'ends' }, ends(issue, name => pathParts(name))))));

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
            el('p', { class: 'standing' }, badge(issue), el('span', null, standing(issue)))),
        el('div', { class: 'halves' },
            el('section', { 'aria-labelledby': 'found' }, el('h2', { id: 'found' }, 'What was found'),
                el('p', null, prose(issue.description)), el('p', { class: 'quiet' }, prose(kind.why))),
            el('section', { 'aria-labelledby': 'to-do' }, el('h2', { id: 'to-do' }, 'What to do'), el('p', null, prose(issue.suggestion)))),
        el('section', { 'aria-labelledby': 'evidence' }, el('h2', { id: 'evidence' }, 'Evidence'),
            el('p', { class: 'quiet' }, kind.evidence), evidenceIn(panel, issue, open, code))));
}

function standing(issue) {
    if (issue.counts_for_grade) return 'It counts for the grade.';
    return issue.diagnostic ? 'A diagnostic. It does not count for the grade.' : 'A Low issue does not count for the grade.';
}

function evidenceIn(panel, issue, open, code) {
    if (issue.evidence.length === 0) {
        const at = issue.source_package ?? issue.target_package;
        return at === undefined ? null : el('p', null, 'See what the volatility of the package rests on: ', linkTo(panel, { package: at }));
    }
    const items = issue.evidence.map((evidence, i) => {
        const { file, line, what } = evidence;
        const told = [el('span', { class: 'place' }, pathParts(line ? `${file}:${line}` : file)), el('span', { class: 'what' }, what), manyMore(panel, evidence)];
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
export function saidOf({ file }, { around, why, isTrying, tries }) {
    if (isTrying) return `Loading the lines of ${file}…`;
    return why ? failureOf(tries) : `${file}, ${rangeOf(around)}`;
}

/** The code around a place: what the server gave, why it gave nothing, or that it is awaited. */
export function linesOf({ file, line }, id, state = {}) {
    const { around, why, isRefused, isTrying, tries } = state;
    if (around) {
        const { lines, changed } = around;
        return [
            changed ? el('p', { class: 'notice' }, 'This file changed after the analysis began, so the line may be another. Run the command again to see it as it is now.') : null,
            el('pre', { tabindex: '0', role: 'group', 'aria-label': `${file}, ${rangeOf(around)}` }, el('span', { class: 'whole' }, lines.map(each => {
                const isIt = each.number === line;
                return el(isIt ? 'mark' : 'span', { class: 'line' }, el('span', { class: 'at' }, each.number),
                    el('span', { class: 'text' }, each.text, each.cut ? el('span', { class: 'quiet' }, ' … the line goes on') : null, '\n'));
            }))),
        ];
    }
    if (!why) return el('p', { class: 'quiet wait' }, 'Loading the lines…');
    return el('div', { class: 'failure' },
        el('p', null, `${failureOf(tries)} `, isRefused ? prose(why) : `The command that serves this panel may have ended (${why}).`),
        el('p', null, isRefused ? 'Run the command again to analyze the project as it is now: ' : 'Start it again, then try again: ', command('golang-coupling --web')),
        el('button', { type: 'button', 'data-does': 'read', 'data-evidence': id, 'aria-disabled': Boolean(isTrying) }, isTrying ? 'Trying…' : 'Try again'));
}
