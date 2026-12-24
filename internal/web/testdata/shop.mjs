const kinds = {
    'Global Complexity': { why: 'Strong coupling to a distant package.', evidence: 'The references, the strongest first.' },
    'Hidden Coupling': { why: 'They changed together.', evidence: 'The two files. The history names files, and no line.' },
    'Primitive Obsession': { why: 'A caller may swap them.', evidence: 'The place where the function is declared.' },
};

const issuesOfShop = () => [
    issue('worst', {
        description: 'It writes the variable Limit at cmd/shop/main.go:21 (`unsafe`).', suggestion: 'Consider a function.', target: './internal/order', target_package: 1,
        evidence: [{ file: 'cmd/shop/main.go', line: 21, what: 'writes the variable Limit' }, { file: 'cmd/shop/main.go', line: 9, what: 'calls Of' }],
    }),
    issue('hidden', {
        issue_type: 'Hidden Coupling', diagnostic: true, counts_for_grade: false, standing: 'A diagnostic. It does not count for the grade.', target: './internal/store', target_package: 3,
        evidence: [{ file: 'cmd/shop/main.go', what: 'changed in 3 commits together with the other' }, { file: 'internal/store/store.go', what: 'changed in 3 commits together with the other' }],
    }),
    ...['a', 'b', 'c', 'd', 'e'].map(name => issue(name, {
        issue_type: 'Primitive Obsession', severity: 'Low', counts_for_grade: false, standing: 'A Low issue does not count for the grade.', target: `${name}: 4 of 4 parameters`,
        evidence: [{ file: `cmd/shop/${name}.go`, line: 5, what: `declares ${name}` }],
    })),
];

/** An issue of cmd/shop, which is Medium and counts for the grade unless the facts say another thing. */
export const issue = (id, facts = {}) => ({
    id, issue_type: 'Global Complexity', severity: 'Medium', counts_for_grade: true, standing: 'It counts for the grade.', source: './cmd/shop', target: './cmd/shop', source_package: 0,
    description: 'Found.', suggestion: 'Do.', evidence: [], ...facts,
});

export const pkg = (path, facts = {}) => ({
    path, name: path === '.' ? '.' : `./${path}`, import_path: path === '.' ? 'example.com/shop' : `example.com/shop/${path}`,
    volatility: { level: 'High', basis: '14 commits' }, functions: 3, types: 1,
    couplings_out: 0, couplings_in: 0, depends_on: [], depended_on_by: [], ...facts,
});

// A project with cmd/shop, internal/order, internal/order/tax and internal/store.
export const shop = (changes = {}) => ({
    schema_version: 1, analyzer_version: '1.2.3', project: 'example.com/shop', grade_label: 'Healthy',
    summary: { health_grade: 'B', total_packages: 4, internal_couplings: 3, critical_issues: 0, high_issues: 0, medium_issues: 2, low_issues: 5 },
    grade_rationale: { summary: 'Driven by 1 medium issue(s).' },
    diagnostics: { critical_issues: 0, high_issues: 0, medium_issues: 1, low_issues: 0 },
    analysis_manifest: { notes: [{ area: 'wide-commits', description: '8 commits were left out.' }], blind_spots: [{ area: 'local-complexity', description: 'It is not looked for.' }] },
    packages: [
        pkg('cmd/shop', { couplings_out: 1, depends_on: [1], issues: { counted: [0], others: [] }, ranked: { place: 2, why: 'Weight of its issues: 2; a change may reach 0 packages' } }),
        pkg('internal/order', { couplings_out: 2, couplings_in: 1, depends_on: [2, 3], depended_on_by: [0],
            issues: { counted: [0], others: [1], others_left_out: '1 other issue does not count for the grade' }, ranked: { place: 1, why: 'Weight of its issues: 2; a change may reach 1 package' } }),
        pkg('internal/order/tax', { couplings_in: 1, depended_on_by: [1], volatility: { basis: 'no evidence' } }),
        pkg('internal/store', { couplings_in: 1, depended_on_by: [1] }),
    ],
    directories: [
        { path: '', packages: 4, couplings_out: 0, couplings_in: 0, depends_on: [], depended_on_by: [], entries: [{ package: 0 }, { directory: 1 }] },
        { path: 'internal', packages: 3, couplings_out: 0, couplings_in: 1, depends_on: [], depended_on_by: [{ package: 0, packages: 1 }], entries: [{ directory: 2 }, { package: 3 }] },
        { path: 'internal/order', packages: 2, couplings_out: 1, couplings_in: 1, depends_on: [{ package: 3, packages: 1 }], depended_on_by: [{ package: 0, packages: 1 }], entries: [{ package: 1 }, { package: 2 }] },
    ],
    total_issues: 7, issues: issuesOfShop(), kinds,
    issue_standings: { all: '1 of 7 counts for the grade.', medium: '1 of 2 counts for the grade.', low: '0 of 5 count for the grade.' },
    start: {
        ranking: {
            order: 'First come those whose issues weigh the most.', not_here: 'A package with no such issue is not here.', review: 'Confirm the shared reason for change.', total: 2,
            packages: [1, 0],
        },
        changed_together: {
            about: 'This is what the history shows, evidence to confirm and not issues.', 
            issues: '1 of the pairs leads to an issue.', notes: ['8 commits were left out.'], total: 2,
            pairs: [
                { file_a: 'cmd/shop/main.go', file_b: 'internal/store/store.go', commits: 'at least 3', ratio: '100%', issue: 1 },
                { file_a: 'cmd/shop/main.go', file_b: 'internal/order/order.go', commits: '4', ratio: '57%' },
            ],
            lists: [
                { name: 'ratio', order: '2 pairs of files, from the highest ratio.', total: 2, pairs: [0, 1] },
                { name: 'commits', order: '2 pairs of files, from the most commits together.', total: 2, pairs: [1, 0] },
                { name: 'issues', order: '1 of 2 pairs of files, from the highest ratio.', total: 1, pairs: [0] },
            ],
        },
    },
    ...changes,
});
