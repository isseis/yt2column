# Review finding tally: summary

- Repository: example/tally-fixture
- Fetched PRs merged after: 2026-01-01T00:00:00Z
- Fetched at: 2026-02-01T12:00:00Z
- Compared PRs merged after: 2026-01-01T00:00:00Z
- _context.md commit: 7f0a65b453979166f047df7989809e6845720500
- Commit that split the cross-check roles: e97ec7b0fe161d652f82f2a6eb7616e8099b9108
- Tally code commit: e97ec7b0fe161d652f82f2a6eb7616e8099b9108
- Tally code changes after the commit: none
- judgments.md: sha256 22857ccb9d3043e3273e35d21d5714073c6b7dc3f5a3b54fe968d50460f25878
- leaks.md: sha256 222474208dd3782173eafe4b88f38dc8259e83b3754d97f18415b2bf57965ec4

## Findings by source

| source | run records | fixed | rejected | deferred | unclear | invalid | unknown | total | no location | unreadable lines | PRs ran | PRs no-target | PRs not-run | PRs no-record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| self-review | no-record | no-record | no-record | no-record | no-record | no-record | no-record | no-record | no-record | no-record | 0 | 0 | 0 | 4 |
| local-cli | 1 | no-record | 1 | 0 | 0 | no-record | 1 | 2 | 1 | 0 | 1 | 0 | 1 | 2 |
| cross-check | 2 | 1 | 0 | 0 | 0 | 1 | 0 | 2 | 0 | 1 | 2 | 1 | 0 | 1 |
| cross-check (after creation) | 1 | 0 | 0 | 1 | 0 | 0 | 0 | 1 | 0 | 1 | 1 | 0 | 0 | 3 |
| merge-gate | 1 | 0 | 0 | 0 | 1 | 0 | 0 | 1 | 0 | 0 | 1 | 0 | 0 | 3 |
| merge-check | 1 | 0 | 1 | 0 | 0 | 0 | 0 | 1 | 0 | 0 | 1 | 0 | 0 | 3 |
| high-review | 2 | no-record | 1 | 1 | no-record | no-record | 2 | 4 | 2 | 0 | 2 | 0 | 0 | 2 |
| relay | 3 | 1 | 1 | 1 | 1 | 1 | 2 | 7 | no-record | 0 | 2 | 0 | 0 | 2 |
| pr-review (coderabbitai) | no-record | 1 | 0 | 0 | no-record | no-record | 1 | 2 | 1 | no-record | 2 | 0 | 0 | 2 |
| pr-review (sourcery-ai) | no-record | 0 | 0 | 2 | no-record | no-record | 0 | 2 | 0 | no-record | 2 | 0 | 0 | 2 |
| human | no-record | 0 | 0 | 1 | no-record | no-record | 0 | 1 | 0 | no-record | 1 | 0 | 0 | 3 |

no-record in a cell: the source's material never tells this value. PRs no-record: PRs without material of the source that could be read. unknown: the material does not tell how the finding was handled.

run records counts the runs that left a record line. A relay review that fixed nothing leaves none.

no location counts the findings known only from a high-review count too.

## Cross-check findings by role

| source | role | run records | no-target records | not-run records | fixed | rejected | deferred | unclear | invalid | unknown | total | no location |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cross-check | heavy | 2 | 0 | 0 | 1 | 0 | 0 | 0 | 1 | 0 | 2 | 0 |
| cross-check | light | 0 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| cross-check | unknown | 0 | 0 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| cross-check (after creation) | heavy | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| cross-check (after creation) | light | 1 | 0 | 0 | 0 | 0 | 1 | 0 | 0 | 0 | 1 | 0 |
| cross-check (after creation) | unknown | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| merge-gate | heavy | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| merge-gate | light | 1 | 0 | 0 | 0 | 0 | 0 | 1 | 0 | 0 | 1 | 0 |
| merge-gate | unknown | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

## Severity by source

| source | critical | major | minor | unreadable | n/a |
|---|---|---|---|---|---|
| self-review | no-record | no-record | no-record | no-record | no-record |
| local-cli | 0 | 0 | 0 | 0 | 2 |
| cross-check | 0 | 1 | 0 | 1 | 0 |
| cross-check (after creation) | 0 | 0 | 1 | 0 | 0 |
| merge-gate | 1 | 0 | 0 | 0 | 0 |
| merge-check | 0 | 0 | 1 | 0 | 0 |
| high-review | 0 | 2 | 1 | 0 | 0 |
| relay | 0 | 0 | 0 | 0 | 7 |
| pr-review (coderabbitai) | 0 | 0 | 0 | 0 | 2 |
| pr-review (sourcery-ai) | 0 | 0 | 0 | 0 | 2 |
| human | 0 | 0 | 0 | 0 | 1 |

high-review counts the findings of the done records; its kept findings are among them.

## Other counts

| count | value |
|---|---|
| PRs in the store | 5 |
| unexpected PRs | 1 |
| unexpected threads | 1 |
| unreadable record lines | 2 |
| high-review severities with more kept than done findings | 1 |
| relay runs that fixed more than they judged necessary or optional | 2 |
