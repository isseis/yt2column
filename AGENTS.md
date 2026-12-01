# AGENTS.md

Guidance for automated agents, including code reviewers, working on this repository. The project's conventions, design principles and testing rules are in [CLAUDE.md](CLAUDE.md); follow them. The review-relevant guides are [requirements_process.md](docs/dev/conventions/requirements_process.md) (approval gates, AC traceability), [test_organization.md](docs/dev/conventions/test_organization.md), and [security.md](docs/dev/security.md).

## Tool Execution Safety

These prohibitions apply to every harness that works in this repository, Antigravity CLI and OpenCode as well as Claude Code. They repeat the rules of [CLAUDE.md](CLAUDE.md), "Tool Execution Safety", [dev_tools.md](docs/dev/conventions/dev_tools.md) Rule 5, and [chief_guide.md](docs/dev/guides/chief_guide.md) section 6 (the `herdr` and `git worktree` rule), which are the authority. The Antigravity adapter, [harness-antigravity.md](.claude/commands/_lib/harness-antigravity.md), names the harness-specific rules (its sandbox and its prohibited commands) that apply on top of them.

- Never install or build an installed developer tool (`make install-<name>`, `go install`, `go build ./cmd/<name>`, `go run ./cmd/<name>`), except under the development exception of dev_tools.md Rule 5. When a step needs one, or a command fails because a tool is missing or its protocol number does not match, stop, ask the user, and show the command to run. A main-built tool (today `decide`) is not under this prohibition: a procedure builds and runs it at every call through `origin/main`'s launcher script, as [decide-tool.md](.claude/commands/_lib/decide-tool.md) says, and never from the work tree.
- Never run a mutating `herdr` subcommand, and never add, remove, or move a `git worktree`.
- Never create, change, or delete a record tag (a ref under `refs/tags/task-number/` or `refs/tags/adr-number/`), or change or disable the record ruleset that protects them, without the user's explicit approval (except through the `numreserve` calls CLAUDE.md allows without approval), and never run without the user's explicit approval a command that touches the network (other than the operations CLAUDE.md allows without approval), merges a pull request, or calls a real service (an LLM API).

## Code Review Rules

Besides the rules below, follow the conventions, design principles, and testing rules in [CLAUDE.md](CLAUDE.md); they are not repeated here.

- Report defects by their worst outcome when the code runs: broken behavior, a security hole, a failing build, or a test that cannot fail for its stated reason.
- Do not re-raise a finding that has been answered in its review thread unless the code it concerns has changed since the answer.
- An implementation commit that predates the `approved` status of its governing document (`01_requirements.md`, `02_architecture.md`, or `03_implementation_plan.md`) is a finding, regardless of what the commit history says about being told to proceed. The exception is a re-approval recorded by `/runpr` just before the merge of the same PR (a `docs(<task-id>): record the review of PR #N` commit), for a document that review on that PR returned to `draft`: the reviewer approved the change in that PR, before it reached `main`.
- For a diff that invokes an external command (`yt-dlp`), handles a secret (`DEEPSEEK_API_KEY`, `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`), reads or writes the cache, sends data over the network, or embeds untrusted text in a prompt or a published article, review it against `docs/dev/security.md`'s attack-vector list; a finding there is valid even when no acceptance criterion mentions it.

### Static guards in `internal/pipeline/pipeline_test.go`

These guards detect mistakes that developers and agents of this repository make while writing ordinary code. They are not a sandbox against code written to get around them. The threat model is in `docs/tasks/0001_pipeline_skeleton/02_architecture.md` §7.1.

- Do not report bypasses that need deliberately contrived code, for example a type alias declared only to route around a rule, `reflect`, or `unsafe`. (The guards themselves use `reflect`; that use is not a finding either.)
- The guards list the forms they allow and reject the rest. A form the guards reject although ordinary code would legitimately write it (a false positive) is worth reporting. An accepted form is worth reporting only if ordinary code would plausibly write it by mistake; say why.
- The guards pin design contracts across packages, not behavior: the exported field sets of the common types, the `context.Context`-first methods of the interfaces, the English contract clauses in the interface docs, `secret.Secret`'s exported method set, and the `//go:build test` first line of every `testutil` file. A legitimate contract change is expected to update its guard in the same change (including `TestFakesCarryBuildTag`'s fixed file count when a fake is added); report a contract change that leaves its guard stale, not a guard that the same change updated.
- Before reporting a package as untested, check the task's `02_architecture.md` test strategy (§7): some packages intentionally carry no `_test.go`, and their contracts are pinned by the guards instead.
