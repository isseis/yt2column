# Review finding tally: summary

- Repository: example/tally-fixture
- Fetched PRs merged after: 2026-01-01T00:00:00Z
- Fetched at: 2026-02-01T12:00:00Z
- Compared PRs merged after: 2026-01-01T00:00:00Z
- _context.md commit: 7f0a65b453979166f047df7989809e6845720500
- Commit that split the cross-check roles: e97ec7b0fe161d652f82f2a6eb7616e8099b9108
- Tally code commit: e97ec7b0fe161d652f82f2a6eb7616e8099b9108
- Tally code changes after the commit: none
- judgments.md: sha256 f73143a111b3551c93bf21271905d1a2d94aa4c17155d36875eb9e5e37e7e873
- leaks.md: sha256 407a7ee74030eef25664af4d3deb81c49a2a3ec919b5fb55b05f6570115734a2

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
| pr-review (coderabbitai) | no-record | 4 | 0 | 1 | no-record | no-record | 1 | 6 | 1 | no-record | 3 | 0 | 0 | 1 |
| pr-review (sourcery-ai) | no-record | 0 | 0 | 2 | no-record | no-record | 0 | 2 | 0 | no-record | 2 | 0 | 0 | 2 |
| human | no-record | 0 | 0 | 2 | no-record | no-record | 0 | 2 | 0 | no-record | 2 | 0 | 0 | 2 |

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
| pr-review (coderabbitai) | 0 | 1 | 1 | 0 | 4 |
| pr-review (sourcery-ai) | 1 | 0 | 0 | 0 | 1 |
| human | 0 | 1 | 0 | 0 | 1 |

high-review counts the findings of the done records; its kept findings are among them. The severity of a finding whose record line has none is the one of the judgment table.

## Findings by kind

| source | a-provisional | a | b | c | pending | n/a |
|---|---|---|---|---|---|---|
| self-review | no-record | no-record | no-record | no-record | no-record | no-record |
| local-cli | 1 | 0 | 0 | 0 | 1 | 0 |
| cross-check | 0 | 0 | 0 | 1 | 1 | 0 |
| cross-check (after creation) | 0 | 0 | 0 | 0 | 1 | 0 |
| merge-gate | 0 | 0 | 0 | 0 | 1 | 0 |
| merge-check | 0 | 0 | 0 | 0 | 1 | 0 |
| high-review | 1 | 0 | 0 | 0 | 1 | 2 |
| relay | 0 | 0 | 0 | 0 | 0 | 7 |
| pr-review (coderabbitai) | 0 | 1 | 0 | 1 | 4 | 0 |
| pr-review (sourcery-ai) | 0 | 0 | 0 | 1 | 1 | 0 |
| human | 0 | 0 | 1 | 0 | 1 | 0 |

a: a mismatch within the PR's own changes. b: a conflict with a document of another task or a decision record. c: an effect on something outside the changes.

a-provisional is told by the location alone, so b and c are lower bounds. pending: the kind takes a judgment, and the judgment table has none.

n/a counts the findings known only from a count.

## Late findings on light-side PRs

| source | b | c |
|---|---|---|
| cross-check (after creation) | 0 | 0 |
| merge-gate | 0 | 0 |
| merge-check | 0 | 0 |
| pr-review (coderabbitai) | 0 | 1 |
| pr-review (sourcery-ai) | 0 | 0 |
| human | 1 | 0 |
| leak table | 0 | 0 |
| total | 1 | 1 |

The findings of kind b or c, major or critical, made after the PR was created, on the plan and implementation PRs merged after the cross-check was split into two roles, compared or not. leak table counts the leaks of the table on such a PR, and may repeat a finding counted in another row. A row of the leak table without a severity is not counted. Apart from such repeats, the counts are lower bounds: the severity of a review thread is known only from the judgment table.

## Findings an earlier review had found

| source | found earlier | unjudged | not found earlier | n/a |
|---|---|---|---|---|
| self-review | no-record | no-record | no-record | no-record |
| local-cli | 0 | 0 | 2 | 0 |
| cross-check | 0 | 0 | 2 | 0 |
| cross-check (after creation) | 0 | 1 | 0 | 0 |
| merge-gate | 0 | 1 | 0 | 0 |
| merge-check | 0 | 1 | 0 | 0 |
| high-review | 0 | 0 | 2 | 2 |
| relay | 0 | 0 | 0 | 7 |
| pr-review (coderabbitai) | 1 | 2 | 3 | 0 |
| pr-review (sourcery-ai) | 0 | 0 | 2 | 0 |
| human | 0 | 0 | 2 | 0 |

unjudged: no earlier finding is judged the same problem, and a candidate has no judgment. not found earlier includes the findings without a candidate, and so every finding made before the PR was created: those have no order among them.

n/a counts the findings known only from a count.

## PRs by group and kind

| group | kind | PRs | coderabbitai requested | coderabbitai not completed | coderabbitai not requested | coderabbitai automatic | sourcery-ai requested | sourcery-ai not completed | sourcery-ai not requested | sourcery-ai automatic |
|---|---|---|---|---|---|---|---|---|---|---|
| heavy-run | task-docs | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| heavy-run | plan | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| heavy-run | implementation | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| heavy-run | other | 2 | 2 | 0 | 0 | 0 | 0 | 0 | 2 | 1 |
| light-run | task-docs | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| light-run | plan | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| light-run | implementation | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| light-run | other | 1 | 0 | 0 | 1 | 0 | 1 | 1 | 0 | 0 |
| unknown-role-run | task-docs | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| unknown-role-run | plan | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| unknown-role-run | implementation | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| unknown-role-run | other | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| no-run | task-docs | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| no-run | plan | 1 | 0 | 0 | 1 | 0 | 0 | 0 | 1 | 0 |
| no-run | implementation | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| no-run | other | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

not completed counts the PRs among the requested ones on which no requested review completed. automatic counts the PRs with an automatic review, requested or not.

## Requested review findings by group and kind

| group | kind | reviewer | completed PRs | fixed | rejected | deferred | unclear | invalid | unknown | total | no location | fixed per PR | fixed and not found earlier | fixed and not found earlier per PR | fixed and unjudged | automatic findings | findings of not completed PRs |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| heavy-run | task-docs | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | task-docs | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | plan | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | plan | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | implementation | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | implementation | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | other | coderabbitai | 2 | 3 | 0 | 0 | no-record | no-record | 1 | 4 | 1 | 1.50 | 1 | 0.50 | 1 | 1 | 0 |
| heavy-run | other | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 1 | 0 |
| light-run | task-docs | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | task-docs | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | plan | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | plan | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | implementation | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | implementation | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | other | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | other | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 1 |
| unknown-role-run | task-docs | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| unknown-role-run | task-docs | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| unknown-role-run | plan | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| unknown-role-run | plan | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| unknown-role-run | implementation | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| unknown-role-run | implementation | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| unknown-role-run | other | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| unknown-role-run | other | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| no-run | task-docs | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| no-run | task-docs | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| no-run | plan | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 1 | 0 |
| no-run | plan | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| no-run | implementation | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| no-run | implementation | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| no-run | other | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| no-run | other | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |

The outcomes, the total, and fixed per PR count only the findings of requested reviews on the completed PRs: those on which a requested review completed.

fixed and not found earlier leaves out the findings an earlier review had found and the unjudged ones. Together with fixed and unjudged it is the upper bound of what the reviews added.

## Leaks

| side | route | a | b | c | total |
|---|---|---|---|---|---|
| heavy | human-review | 0 | 0 | 0 | 0 |
| heavy | pr-review | 0 | 0 | 0 | 0 |
| heavy | next-task | 0 | 1 | 0 | 1 |
| heavy | other | 0 | 0 | 0 | 0 |
| light | human-review | 0 | 0 | 0 | 0 |
| light | pr-review | 0 | 0 | 0 | 0 |
| light | next-task | 0 | 0 | 0 | 0 |
| light | other | 0 | 0 | 0 | 0 |
| neither | human-review | 0 | 0 | 0 | 0 |
| neither | pr-review | 0 | 0 | 1 | 1 |
| neither | next-task | 0 | 0 | 0 | 0 |
| neither | other | 1 | 0 | 0 | 1 |

The side is that of the leaked PR, from the role of its cross-check before it was created. neither: no role, not a task PR, or a PR outside the fetched period.

## Leak candidates

| trace | checked | unchecked |
|---|---|---|
| fix-pr | 0 | 0 |
| b-finding | 0 | 0 |

checked: a row of the leak table names the leaked PR and the PR that found it. unchecked candidates are not counted as leaks. Findings of one PR that point to the same leaked PR give one candidate. A pair of PRs both traces give is counted once for each.

Rows of the leak table judged not a leak: 1.

## Other counts

| count | value |
|---|---|
| PRs in the store | 5 |
| unexpected PRs | 1 |
| PRs outside the compared ones | 0 |
| unexpected threads | 1 |
| unreadable record lines | 2 |
| cross-check records after creation | 1 |
| completed CodeRabbit check runs that are not a completed review | 1 |
| high-review severities with more kept than done findings | 1 |
| relay runs that fixed more than they judged necessary or optional | 2 |

The counts after the first three rows are of every expected PR, compared or not. The cross-check records are the readable ones, whether the review ran or not.
