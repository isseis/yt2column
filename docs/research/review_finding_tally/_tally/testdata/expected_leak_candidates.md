# Review finding tally: leak candidates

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

## Leak candidates

| leaked PR | found by PR | trace | state |
|---|---|---|---|

fix-pr: the fix PR removed or rewrote lines the leaked PR last changed. b-finding: the leaked PR changed the document a finding of the finding PR conflicts with last before it.

## Traces without a candidate

| found by PR | trace | path or finding | reason |
|---|---|---|---|
| 1 | b-finding | 1:tT10 | no-conflict-path |

new-file, binary, added-only: the change has no earlier lines to read. no-conflict-path: the judgment names no document. no-period-change: no PR of the period changed the document before the finding's PR.
