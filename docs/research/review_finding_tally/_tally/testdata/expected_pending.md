# Review finding tally: pending judgments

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

## Candidates without a judgment

| PR | finding | source | location | candidate | candidate source | candidate location |
|---|---|---|---|---|---|---|
| 3 | 3:cd1c36e3ed626:L4 | cross-check (after creation) | a.go:1-2 | 3:c3ef4851c05e4:L4 | cross-check | a.go:1-2 |
| 3 | 3:cd1c36e3ed626:L4 | cross-check (after creation) | a.go:1-2 | 3:c3ef4851c05e4:L5 | cross-check | a.go:1-2 |
| 3 | 3:cd1c36e3ed626:L4 | cross-check (after creation) | a.go:1-2 | 3:tT1 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:cd1c36e3ed626:L4 | cross-check (after creation) | a.go:1-2 | 3:tT6 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:cd1c36e3ed626:L4 | cross-check (after creation) | a.go:1-2 | 3:tT9 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:cd1c36e3ed626:L4 | cross-check (after creation) | a.go:1-2 | 3:tT5 | pr-review (sourcery-ai) | a.go:1 |
| 3 | 3:c4081409db3c6:L5 | merge-gate | a.go:1-2 | 3:c3ef4851c05e4:L4 | cross-check | a.go:1-2 |
| 3 | 3:c4081409db3c6:L5 | merge-gate | a.go:1-2 | 3:c3ef4851c05e4:L5 | cross-check | a.go:1-2 |
| 3 | 3:c4081409db3c6:L5 | merge-gate | a.go:1-2 | 3:cd1c36e3ed626:L4 | cross-check (after creation) | a.go:1-2 |
| 3 | 3:c4081409db3c6:L5 | merge-gate | a.go:1-2 | 3:tT1 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:c4081409db3c6:L5 | merge-gate | a.go:1-2 | 3:tT6 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:c4081409db3c6:L5 | merge-gate | a.go:1-2 | 3:tT9 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:c4081409db3c6:L5 | merge-gate | a.go:1-2 | 3:tT5 | pr-review (sourcery-ai) | a.go:1 |
| 3 | 3:cb35d3ca257d5:L4 | merge-check | a.go:1-2 | 3:c3ef4851c05e4:L4 | cross-check | a.go:1-2 |
| 3 | 3:cb35d3ca257d5:L4 | merge-check | a.go:1-2 | 3:c3ef4851c05e4:L5 | cross-check | a.go:1-2 |
| 3 | 3:cb35d3ca257d5:L4 | merge-check | a.go:1-2 | 3:cd1c36e3ed626:L4 | cross-check (after creation) | a.go:1-2 |
| 3 | 3:cb35d3ca257d5:L4 | merge-check | a.go:1-2 | 3:c4081409db3c6:L5 | merge-gate | a.go:1-2 |
| 3 | 3:cb35d3ca257d5:L4 | merge-check | a.go:1-2 | 3:tT1 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:cb35d3ca257d5:L4 | merge-check | a.go:1-2 | 3:tT6 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:cb35d3ca257d5:L4 | merge-check | a.go:1-2 | 3:tT9 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:cb35d3ca257d5:L4 | merge-check | a.go:1-2 | 3:tT5 | pr-review (sourcery-ai) | a.go:1 |
| 3 | 3:tT1 | pr-review (coderabbitai) | a.go:1 | 3:c3ef4851c05e4:L5 | cross-check | a.go:1-2 |
| 3 | 3:tT6 | pr-review (coderabbitai) | a.go:1 | 3:c3ef4851c05e4:L4 | cross-check | a.go:1-2 |
| 3 | 3:tT6 | pr-review (coderabbitai) | a.go:1 | 3:c3ef4851c05e4:L5 | cross-check | a.go:1-2 |
| 3 | 3:tT9 | pr-review (coderabbitai) | a.go:1 | 3:c3ef4851c05e4:L4 | cross-check | a.go:1-2 |
| 3 | 3:tT9 | pr-review (coderabbitai) | a.go:1 | 3:c3ef4851c05e4:L5 | cross-check | a.go:1-2 |

## Findings without a kind

| PR | finding | source | location |
|---|---|---|---|
| 3 | 3:c3ef4851c05e4:L9 | local-cli | (unreadable) |
| 3 | 3:c3ef4851c05e4:L5 | cross-check | a.go:1-2 |
| 3 | 3:cd1c36e3ed626:L4 | cross-check (after creation) | a.go:1-2 |
| 3 | 3:c4081409db3c6:L5 | merge-gate | a.go:1-2 |
| 3 | 3:cb35d3ca257d5:L4 | merge-check | a.go:1-2 |
| 3 | 3:tT2 | pr-review (coderabbitai) | (no-path) |
| 3 | 3:tT6 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:tT8 | pr-review (coderabbitai) | a.go:9 |
| 3 | 3:tT9 | pr-review (coderabbitai) | a.go:1 |
| 3 | 3:tT3 | human | b.go:1 |
| 4 | 4:c140a9696d7f3:L7 | high-review | a.go:4 |
| 4 | 4:tT7 | pr-review (sourcery-ai) | a.go:1 |
