# Review finding tally: summary

- Repository: isseis/yt2column
- Fetched PRs merged after: 2026-11-26T07:16:49Z
- Fetched at: 2026-12-23T14:16:27Z
- Compared PRs merged after: 2026-11-26T07:16:49Z
- _context.md commit: 6cd4aaa764f7d640bdc391a13af42542e8ba0e34
- Commit that split the cross-check roles: b962a4d2bad4e086060f381e4d1d548f258c46d1
- Tally code commit: ff82b1f26d735adc140d9d941f3c3ffed69f0dcf
- Tally code changes after the commit: none
- judgments.md: sha256 a9313dfc1be1df453735ec95963e7e0bdae562cb31228ceaf0d100d33186e855
- leaks.md: sha256 33d6cbb6c9164c45e1c8927ebf1c4953e18f003a53842d6d57b5e8a09a86eb40

## Findings by source

| source | run records | fixed | rejected | deferred | unclear | invalid | unknown | total | no location | unreadable lines | PRs ran | PRs no-target | PRs not-run | PRs no-record |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| self-review | no-record | no-record | no-record | no-record | no-record | no-record | no-record | no-record | no-record | no-record | 0 | 0 | 0 | 225 |
| local-cli | 340 | no-record | 214 | 72 | 1 | no-record | 2 | 289 | 35 | 1 | 164 | 0 | 10 | 51 |
| cross-check | 190 | 1046 | 41 | 36 | 8 | 1 | 0 | 1132 | 1 | 5 | 187 | 0 | 27 | 11 |
| cross-check (after creation) | 11 | 40 | 3 | 1 | 1 | 0 | 0 | 45 | 0 | 0 | 11 | 0 | 0 | 214 |
| merge-gate | 85 | 270 | 16 | 18 | 4 | 0 | 0 | 308 | 0 | 1 | 67 | 3 | 24 | 131 |
| merge-check | 1 | 2 | 0 | 0 | 0 | 0 | 0 | 2 | 0 | 0 | 1 | 0 | 0 | 224 |
| high-review | 54 | no-record | 2 | 0 | no-record | no-record | 244 | 246 | 244 | 0 | 54 | 0 | 0 | 171 |
| relay | 63 | 227 | 3 | 19 | 0 | 0 | 11 | 260 | no-record | 0 | 61 | 0 | 0 | 164 |
| pr-review (coderabbitai) | no-record | 209 | 34 | 0 | no-record | no-record | 0 | 243 | 0 | no-record | 108 | 0 | 0 | 117 |
| pr-review (sourcery-ai) | no-record | 61 | 0 | 0 | no-record | no-record | 0 | 61 | 0 | no-record | 7 | 0 | 0 | 218 |
| human | no-record | 7 | 0 | 0 | no-record | no-record | 0 | 7 | 0 | no-record | 2 | 0 | 0 | 223 |

no-record in a cell: the source's material never tells this value. PRs no-record: PRs without material of the source that could be read. unknown: the material does not tell how the finding was handled.

run records counts the runs that left a record line. A relay review that fixed nothing leaves none.

no location counts the findings known only from a high-review count too.

## Cross-check findings by role

| source | role | run records | no-target records | not-run records | fixed | rejected | deferred | unclear | invalid | unknown | total | no location |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| cross-check | heavy | 82 | 0 | 0 | 692 | 17 | 14 | 4 | 0 | 0 | 727 | 0 |
| cross-check | light | 108 | 1 | 0 | 354 | 24 | 22 | 4 | 1 | 0 | 405 | 1 |
| cross-check | unknown | 0 | 0 | 29 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| cross-check (after creation) | heavy | 3 | 0 | 0 | 19 | 0 | 1 | 0 | 0 | 0 | 20 | 0 |
| cross-check (after creation) | light | 8 | 0 | 0 | 21 | 3 | 0 | 1 | 0 | 0 | 25 | 0 |
| cross-check (after creation) | unknown | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| merge-gate | heavy | 33 | 0 | 0 | 154 | 1 | 1 | 3 | 0 | 0 | 159 | 0 |
| merge-gate | light | 52 | 4 | 0 | 116 | 15 | 17 | 1 | 0 | 0 | 149 | 0 |
| merge-gate | unknown | 0 | 0 | 38 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

## Severity by source

| source | critical | major | minor | unreadable | n/a |
|---|---|---|---|---|---|
| self-review | no-record | no-record | no-record | no-record | no-record |
| local-cli | 0 | 0 | 0 | 0 | 289 |
| cross-check | 0 | 191 | 941 | 0 | 0 |
| cross-check (after creation) | 0 | 7 | 38 | 0 | 0 |
| merge-gate | 0 | 28 | 280 | 0 | 0 |
| merge-check | 0 | 0 | 2 | 0 | 0 |
| high-review | 0 | 30 | 216 | 0 | 0 |
| relay | 0 | 0 | 0 | 0 | 260 |
| pr-review (coderabbitai) | 0 | 28 | 215 | 0 | 0 |
| pr-review (sourcery-ai) | 0 | 15 | 46 | 0 | 0 |
| human | 0 | 0 | 6 | 0 | 1 |

high-review counts the findings of the done records; its kept findings are among them. The severity of a finding whose record line has none is the one of the judgment table.

## Findings by kind

| source | a-provisional | a | b | c | pending | n/a |
|---|---|---|---|---|---|---|
| self-review | no-record | no-record | no-record | no-record | no-record | no-record |
| local-cli | 254 | 35 | 0 | 0 | 0 | 0 |
| cross-check | 546 | 489 | 54 | 43 | 0 | 0 |
| cross-check (after creation) | 21 | 20 | 1 | 3 | 0 | 0 |
| merge-gate | 141 | 139 | 15 | 13 | 0 | 0 |
| merge-check | 0 | 0 | 2 | 0 | 0 | 0 |
| high-review | 2 | 0 | 0 | 0 | 0 | 244 |
| relay | 0 | 0 | 0 | 0 | 0 | 260 |
| pr-review (coderabbitai) | 0 | 233 | 3 | 7 | 0 | 0 |
| pr-review (sourcery-ai) | 0 | 53 | 5 | 3 | 0 | 0 |
| human | 0 | 7 | 0 | 0 | 0 | 0 |

a: a mismatch within the PR's own changes. b: a conflict with a document of another task or a decision record. c: an effect on something outside the changes.

a-provisional is told by the location alone, so b and c are lower bounds. pending: the kind takes a judgment, and the judgment table has none.

n/a counts the findings known only from a count.

## Late findings on light-side PRs

| source | b | c |
|---|---|---|
| cross-check (after creation) | 0 | 0 |
| merge-gate | 1 | 0 |
| merge-check | 0 | 0 |
| pr-review (coderabbitai) | 0 | 1 |
| pr-review (sourcery-ai) | 0 | 0 |
| human | 0 | 0 |
| leak table | 0 | 0 |
| total | 1 | 1 |

The findings of kind b or c, major or critical, made after the PR was created, on the plan and implementation PRs merged after the cross-check was split into two roles, compared or not. leak table counts the leaks of the table on such a PR, and may repeat a finding counted in another row. A row of the leak table without a severity is not counted. Apart from such repeats, the counts are lower bounds: the severity of a review thread is known only from the judgment table.

## Findings an earlier review had found

| source | found earlier | unjudged | not found earlier | n/a |
|---|---|---|---|---|
| self-review | no-record | no-record | no-record | no-record |
| local-cli | 0 | 0 | 289 | 0 |
| cross-check | 0 | 0 | 1132 | 0 |
| cross-check (after creation) | 1 | 0 | 44 | 0 |
| merge-gate | 37 | 0 | 271 | 0 |
| merge-check | 0 | 0 | 2 | 0 |
| high-review | 0 | 0 | 2 | 244 |
| relay | 0 | 0 | 0 | 260 |
| pr-review (coderabbitai) | 30 | 0 | 213 | 0 |
| pr-review (sourcery-ai) | 7 | 0 | 54 | 0 |
| human | 0 | 0 | 7 | 0 |

unjudged: no earlier finding is judged the same problem, and a candidate has no judgment. not found earlier includes the findings without a candidate, and so every finding made before the PR was created: those have no order among them.

n/a counts the findings known only from a count.

## PRs by group and kind

| group | kind | PRs | coderabbitai requested | coderabbitai not completed | coderabbitai not requested | coderabbitai automatic | sourcery-ai requested | sourcery-ai not completed | sourcery-ai not requested | sourcery-ai automatic |
|---|---|---|---|---|---|---|---|---|---|---|
| heavy-run | task-docs | 70 | 37 | 0 | 33 | 2 | 5 | 0 | 65 | 0 |
| heavy-run | plan | 4 | 0 | 0 | 4 | 0 | 0 | 0 | 4 | 0 |
| heavy-run | implementation | 6 | 1 | 0 | 5 | 0 | 0 | 0 | 6 | 0 |
| heavy-run | other | 1 | 0 | 0 | 1 | 0 | 0 | 0 | 1 | 0 |
| light-run | task-docs | 4 | 1 | 0 | 3 | 0 | 0 | 0 | 4 | 0 |
| light-run | plan | 25 | 8 | 0 | 17 | 0 | 2 | 0 | 23 | 0 |
| light-run | implementation | 77 | 49 | 0 | 28 | 1 | 1 | 1 | 76 | 0 |
| light-run | other | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| unknown-role-run | task-docs | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| unknown-role-run | plan | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| unknown-role-run | implementation | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| unknown-role-run | other | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| no-run | task-docs | 1 | 0 | 0 | 1 | 0 | 0 | 0 | 1 | 0 |
| no-run | plan | 2 | 1 | 0 | 1 | 0 | 0 | 0 | 2 | 0 |
| no-run | implementation | 24 | 7 | 0 | 17 | 0 | 0 | 0 | 24 | 0 |
| no-run | other | 2 | 0 | 0 | 2 | 0 | 0 | 0 | 2 | 0 |

not completed counts the PRs among the requested ones on which no requested review completed. automatic counts the PRs with an automatic review, requested or not.

## Requested review findings by group and kind

| group | kind | reviewer | completed PRs | fixed | rejected | deferred | unclear | invalid | unknown | total | no location | fixed per PR | fixed and not found earlier | fixed and not found earlier per PR | fixed and unjudged | automatic findings | findings of not completed PRs |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| heavy-run | task-docs | coderabbitai | 37 | 82 | 5 | 0 | no-record | no-record | 0 | 87 | 0 | 2.22 | 77 | 2.08 | 0 | 3 | 0 |
| heavy-run | task-docs | sourcery-ai | 5 | 49 | 0 | 0 | no-record | no-record | 0 | 49 | 0 | 9.80 | 43 | 8.60 | 0 | 0 | 0 |
| heavy-run | plan | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | plan | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | implementation | coderabbitai | 1 | 0 | 2 | 0 | no-record | no-record | 0 | 2 | 0 | 0.00 | 0 | 0.00 | 0 | 0 | 0 |
| heavy-run | implementation | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | other | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| heavy-run | other | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | task-docs | coderabbitai | 1 | 1 | 2 | 0 | no-record | no-record | 0 | 3 | 0 | 1.00 | 0 | 0.00 | 0 | 0 | 0 |
| light-run | task-docs | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | plan | coderabbitai | 8 | 10 | 0 | 0 | no-record | no-record | 0 | 10 | 0 | 1.25 | 10 | 1.25 | 0 | 0 | 0 |
| light-run | plan | sourcery-ai | 2 | 12 | 0 | 0 | no-record | no-record | 0 | 12 | 0 | 6.00 | 11 | 5.50 | 0 | 0 | 0 |
| light-run | implementation | coderabbitai | 49 | 84 | 23 | 0 | no-record | no-record | 0 | 107 | 0 | 1.71 | 74 | 1.51 | 0 | 0 | 0 |
| light-run | implementation | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | other | coderabbitai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| light-run | other | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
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
| no-run | plan | coderabbitai | 1 | 2 | 0 | 0 | no-record | no-record | 0 | 2 | 0 | 2.00 | 0 | 0.00 | 0 | 0 | 0 |
| no-run | plan | sourcery-ai | 0 | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | - | 0 | - | 0 | 0 | 0 |
| no-run | implementation | coderabbitai | 7 | 26 | 1 | 0 | no-record | no-record | 0 | 27 | 0 | 3.71 | 23 | 3.29 | 0 | 0 | 0 |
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
| heavy | next-task | 0 | 0 | 0 | 0 |
| heavy | other | 2 | 1 | 0 | 3 |
| light | human-review | 0 | 0 | 0 | 0 |
| light | pr-review | 0 | 0 | 0 | 0 |
| light | next-task | 0 | 0 | 0 | 0 |
| light | other | 1 | 0 | 0 | 1 |
| neither | human-review | 0 | 0 | 0 | 0 |
| neither | pr-review | 0 | 0 | 0 | 0 |
| neither | next-task | 0 | 0 | 0 | 0 |
| neither | other | 1 | 0 | 0 | 1 |

The side is that of the leaked PR, from the role of its cross-check before it was created. neither: no role, not a task PR, or a PR outside the fetched period.

## Leak candidates

| trace | checked | unchecked |
|---|---|---|
| fix-pr | 4 | 15 |
| b-finding | 2 | 43 |

checked: a row of the leak table names the leaked PR and the PR that found it. unchecked candidates are not counted as leaks. Findings of one PR that point to the same leaked PR give one candidate. A pair of PRs both traces give is counted once for each.

Rows of the leak table judged not a leak: 3.

## Other counts

| count | value |
|---|---|
| PRs in the store | 225 |
| unexpected PRs | 0 |
| PRs outside the compared ones | 9 |
| unexpected threads | 3 |
| unreadable record lines | 7 |
| cross-check records after creation | 11 |
| completed CodeRabbit check runs that are not a completed review | 1066 |
| high-review severities with more kept than done findings | 0 |
| relay runs that fixed more than they judged necessary or optional | 1 |

The counts after the first three rows are of every expected PR, compared or not. The cross-check records are the readable ones, whether the review ran or not.
