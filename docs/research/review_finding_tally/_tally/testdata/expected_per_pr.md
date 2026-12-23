# Review finding tally: by PR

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

## Findings by PR and source

| PR | source | state | fixed | rejected | deferred | unclear | invalid | unknown | total | no location | unreadable lines |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | self-review | no-record | - | - | - | - | - | - | - | - | no-record |
| 1 | local-cli | no-record | - | - | - | - | - | - | - | - | 0 |
| 1 | cross-check | no-record | - | - | - | - | - | - | - | - | 0 |
| 1 | merge-gate | no-record | - | - | - | - | - | - | - | - | 0 |
| 1 | merge-check | no-record | - | - | - | - | - | - | - | - | 0 |
| 1 | high-review | no-record | - | - | - | - | - | - | - | - | 0 |
| 1 | relay | no-record | - | - | - | - | - | - | - | - | 0 |
| 1 | pr-review (coderabbitai) | ran | 0 | 0 | 1 | no-record | no-record | 0 | 1 | 0 | no-record |
| 1 | pr-review (sourcery-ai) | no-record | - | - | - | - | - | - | - | - | no-record |
| 1 | human | ran | 0 | 0 | 1 | no-record | no-record | 0 | 1 | 0 | no-record |
| 3 | self-review | no-record | - | - | - | - | - | - | - | - | no-record |
| 3 | local-cli | ran | no-record | 1 | 0 | 0 | no-record | 1 | 2 | 1 | 0 |
| 3 | cross-check | ran | 1 | 0 | 0 | 0 | 1 | 0 | 2 | 0 | 1 |
| 3 | cross-check (after creation) | ran | 0 | 0 | 1 | 0 | 0 | 0 | 1 | 0 | 0 |
| 3 | merge-gate | ran | 0 | 0 | 0 | 1 | 0 | 0 | 1 | 0 | 0 |
| 3 | merge-check | ran | 0 | 1 | 0 | 0 | 0 | 0 | 1 | 0 | 0 |
| 3 | high-review | ran | no-record | 1 | 0 | no-record | no-record | 2 | 3 | 2 | 0 |
| 3 | relay | ran | 1 | 1 | 1 | 1 | 1 | 0 | 5 | no-record | 0 |
| 3 | pr-review (coderabbitai) | ran | 4 | 0 | 0 | no-record | no-record | 1 | 5 | 1 | no-record |
| 3 | pr-review (sourcery-ai) | ran | 0 | 0 | 1 | no-record | no-record | 0 | 1 | 0 | no-record |
| 3 | human | ran | 0 | 0 | 1 | no-record | no-record | 0 | 1 | 0 | no-record |
| 4 | self-review | no-record | - | - | - | - | - | - | - | - | no-record |
| 4 | local-cli | not-run | - | - | - | - | - | - | - | - | 0 |
| 4 | cross-check | no-target | - | - | - | - | - | - | - | - | 0 |
| 4 | cross-check (after creation) | no-record | - | - | - | - | - | - | - | - | 1 |
| 4 | merge-gate | no-record | - | - | - | - | - | - | - | - | 0 |
| 4 | merge-check | no-record | - | - | - | - | - | - | - | - | 0 |
| 4 | high-review | ran | no-record | 0 | 1 | no-record | no-record | 0 | 1 | 0 | 0 |
| 4 | relay | ran | 0 | 0 | 0 | 0 | 0 | 2 | 2 | no-record | 0 |
| 4 | pr-review (coderabbitai) | no-record | - | - | - | - | - | - | - | - | no-record |
| 4 | pr-review (sourcery-ai) | ran | 0 | 0 | 1 | no-record | no-record | 0 | 1 | 0 | no-record |
| 4 | human | no-record | - | - | - | - | - | - | - | - | no-record |
| 5 | self-review | no-record | - | - | - | - | - | - | - | - | no-record |
| 5 | local-cli | no-record | - | - | - | - | - | - | - | - | 0 |
| 5 | cross-check | ran | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| 5 | merge-gate | no-record | - | - | - | - | - | - | - | - | 0 |
| 5 | merge-check | no-record | - | - | - | - | - | - | - | - | 0 |
| 5 | high-review | no-record | - | - | - | - | - | - | - | - | 0 |
| 5 | relay | no-record | - | - | - | - | - | - | - | - | 0 |
| 5 | pr-review (coderabbitai) | ran | 0 | 0 | 0 | no-record | no-record | 0 | 0 | 0 | no-record |
| 5 | pr-review (sourcery-ai) | no-record | - | - | - | - | - | - | - | - | no-record |
| 5 | human | no-record | - | - | - | - | - | - | - | - | no-record |

The state tells why a row has no counts. A row for the records after creation is there only when the PR has one.

## Other counts by PR

| PR | kind | unreadable lines | unexpected threads | kept over done | relay runs over |
|---|---|---|---|---|---|
| 1 | expected | 0 | 0 | 0 | 0 |
| 2 | unexpected | 0 | 0 | 0 | 0 |
| 3 | expected | 1 | 1 | 0 | 0 |
| 4 | expected | 1 | 0 | 1 | 2 |
| 5 | expected | 0 | 0 | 0 | 0 |
