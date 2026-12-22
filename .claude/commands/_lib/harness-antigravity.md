---
description: "Internal: Antigravity CLI harness adapter implementing the 11 abstract operations (not a command)"
---

# Harness Adapter: Antigravity CLI

This adapter implements the 11 abstract operations defined in
`.claude/commands/_lib/harness.md` for Antigravity CLI (`agy`) sessions (where
`ask_question` and `run_command` are available). Look up every role-to-model
mapping and verification pattern in `.claude/commands/_context.md` ("Harness
model mapping", `Antigravity` rows).

## 1. select-question

Use `ask_question`:

- Pass 1–4 questions per call, each with 2–4 options.
- Put the recommended option first and prefix it with `(Recommended)` when
  there is one.
- When a reply matches none of the listed options, never infer an intent; ask
  again until a valid choice is given.

## 2. file-io

Use `read_file`, `write_file`, and `edit_file` for reading, creating, and
editing files in the workspace and scratchpad. `read_file` returns at most 800
lines or 46,080 bytes per call; paginate with `StartLine`/`EndLine` or
`ByteOffset` until the entire file has been read.

## 3. scratchpad

Use the session's scratchpad directory
`<appDataDir>/brain/<conversation-id>/scratch/`, which lies outside the git
work tree. Never place scratchpad files inside the repository work tree or
stage them in git. Name exported input and output files with a unique
`<run-id>` prefix so concurrent or repeated runs cannot collide.

## 4. shell-run

Use `run_command`. Antigravity runs commands inside an OS sandbox by default
(`BypassSandbox: false`) and does not read `.claude/settings.json`.

### Sandbox Elevation Rules

1. **Try sandboxed first:** attempt every command kind with
   `BypassSandbox: false` first. Keep using `BypassSandbox: false` for every
   command kind that succeeds.
   **`long-run` exception:** a `long-run` (section 11) adds `; echo $? > ...`
   to its command, so the exit status of the whole line is that of `echo`
   (`0`) and Antigravity shows no notification that the sandbox refused the
   command. "Try sandboxed first" and the elevated retry of rule 2 do not work
   when a refusal is hidden, so a `long-run` whose hidden refusal could let
   the procedure go on is elevated from the start (`BypassSandbox: true`),
   by where `.git` is (read it as the next paragraph says):

   Read where `.git` is once, in a `shell-run` before the calling command's
   first `long-run` (for `/fixpr`, before Phase 4's `finish`; for `/runpr`,
   before the merge gate's `review-begin`; for `/relayreview`, after
   `relay-take` and before `relay-finish`, never before `relay-take`), and keep the
   result; never run that git command between a GUARD call and the command it
   guards. Read the output as follows: resolve the printed path (a relative
   one such as `.git` or `../.git` against the directory the command ran in)
   and the work tree's root (`git rev-parse --show-toplevel`) to their real
   paths, so a `.git` that is a symbolic link to an outside directory counts
   as outside; `.git` is inside only when its real path is below the root's. When
   the command fails in the sandbox (`fatal: not a git repository`, which is
   how an external worktree's `.git` shows itself), run it again elevated (an
   external git worktree `.git` access, rule 2) and read the output the same
   way; when it still cannot be read, treat `.git` as outside the work tree.

   | Where `.git` is | `long-run` runs elevated from the start | `long-run` runs started in the sandbox |
   |---|---|---|
   | Outside the work tree (an external worktree such as Herdr's: the path `git rev-parse --git-common-dir` prints is not below the work tree's root) | All (`fixprguard finish`, `fixprguard relay-finish`, and the merge gate's build check targets and `git commit`) | None |
   | Inside the work tree (the path `git rev-parse --git-common-dir` prints is below the work tree's root) | None | `fixprguard finish`, `fixprguard relay-finish`, and the merge gate's build check targets and `git commit` |

   - **Why everything is elevated for an external worktree:** `finish` and the
     merge gate's `git commit` (`_lib/cross-check-review.md`, "Entry 5: merge
     gate") write to the external `.git`, which is an elevation
     kind already. The build checks can also succeed while hiding a failure in
     the sandbox: `make fmt` hides the failure of the `git diff` that collects
     the changed Go files with `|| true`, so without access to the external
     `.git` it formats nothing and succeeds with `No changed Go files to
     format`.
   - **Why the sandboxed runs inside the work tree do not move the procedure
     forward:** `finish`, the build checks, and `git commit` use neither the
     network nor an external `.git`; a refusal still ends with a nonzero exit
     status and is treated as the failure it is (`finish` stops, the build
     checks and `git commit` count as a failed fix). None of them has a rule
     that records a failure and goes on: the merge gate goes on with a
     `not run` record only when its worker, in a context that can launch it,
     gives no usable result, never when a build check or a commit fails; when this context
     cannot launch its worker, `/runpr` stops with no record (`runpr.md`
     step 3, "Merge gate", the launch check).
2. **Minimal single-command elevation:** elevate with `BypassSandbox: true`
   only for command kinds that actually fail in the standard sandbox —
   specifically external git worktree `.git` access, network commands (`gh`,
   `coderabbit review`, `numreserve`, `git fetch`, `git push`, and
   `make ext-install` only when a command definition instructs it), `.git/objects`
   temporary writes such as `git show --remerge-diff`, or sandbox-blocked
   loopback sockets. Once a kind is confirmed blocked in the current session,
   subsequent single commands of that kind may set `BypassSandbox: true`
   directly while all other kinds remain `BypassSandbox: false`.
3. **One command per elevation:** a run of the decision tool's launcher
   (`_lib/decide-tool.md`), the state check call's included, counts as one
   command. Never chain file
   edits, builds, or tests onto an elevated command with `&&` or `;`.
   **`long-run` exception:** the added `; echo $? > "<dir>/status"` part of a
   `long-run` (section 11) is the only thing that may be joined with `;`,
   and the redirections of standard output and standard error are the only
   other additions.
4. **Prefix-matchable shapes and `toolSummary` consistency:** when retrying a
   command with `BypassSandbox: true`, keep `toolSummary` identical to the
   sandboxed attempt. Avoid unnecessary `$(...)`, shell variable expansions, or
   wrapper binaries (`env`, `eval`, `xargs`) so prefix-based user approvals
   apply cleanly. **Security exception:** always follow
   `.claude/commands/_context.md` ("Passing a title to `gh`") when passing a PR
   title so environment variables cannot expand into a published title; that
   safety rule overrides prefix-match convenience. **`long-run` exception:**
   the added part of a `long-run` uses the shell variable `$?` and a per-run
   directory whose name changes every time, so its elevated start may ask the
   user for approval every time; this part is the only exception, and the
   elevated start is otherwise kept in a prefix-matchable shape. The
   exception is for the reason that no other way of receiving the exit status
   lets the kind be decided independently of the harness (rule 9 of
   `_lib/harness.md`, "The `long-run` contract").

5. **The state check's mode is decided once per review run:** try each
   line of the run's first state check call (`_lib/decide-tool.md`, "The
   state check call") in the sandbox first, as rule 1 says, and elevate it
   only when the sandbox refuses it, as rule 2 says. Run every later state
   check call of the same review run (the exit comparisons, the comparisons
   before each later commit, and a new baseline before a later launch) in
   the modes that first call succeeded in, and
   never run a call that fails again in the other mode: the failure stops
   the review as a difference does. This is the one exception to rules 1
   and 2 ([ADR-0055](../../../docs/dev/adr/0055-harness-independent-commands.md),
   decision 3): an elevated retry after the worker ran would start a clean
   filter the worker planted outside the sandbox.

### A time limit on one command

`run_command` has no parameter that stops a command after a time limit:
`WaitMsBeforeAsync` only moves a command to a background task, and
`NotificationTimeoutSeconds` only sends a notification that it still runs
(checked on 2026-12-05 with Antigravity CLI 1.5.24). When a document asks
for a limit on a command (the state check call of `_lib/decide-tool.md`,
10 minutes on each line), make the limit this way. The limit counts from
the start of the call, and every step before the timer starts is part of
it: the wait before the command becomes a background task, and the time
between that result and the `schedule` call. A command that ends after the
limit from its start is a failure even when it ended normally.

1. Call `run_command` with `WaitMsBeforeAsync: 10000`, so a call that ends
   within 10 seconds returns at once. When the result carries no task ID,
   the command ended within that time: read its exit status and output,
   and start no timer. (The check above started its
   command with `500`; a longer wait only changes when the command becomes
   the background task of step 2.)
2. When the result carries `Tool is running as a background task with task
   id: <ID>`, measure the time since the call started immediately before
   this step's `schedule` call, from the two timestamps. Start a timer with
   `timer-wait` (section 9),
   `schedule(DurationSeconds: <the limit in seconds less that elapsed
   time>, TimerCondition: "never", Prompt: ...)`, naming the task ID in its
   prompt, and wait for whichever comes first: the system message
   `Task id "<ID>" finished with result:`, whose `Command exited with code
   <n>.` is the command's exit status, or the timer. The timer and the
   elapsed time then last no longer than the limit. When no time is left,
   start no timer and go to step 4 at once: the command has already run
   longer than the limit.
3. When the command finishes first, cancel the timer with
   `manage_task(Action: "kill", TaskId: <timer ID>)` and read the result.
4. When the timer ends first, read the task's `status` with `manage_task`;
   unless it is already `CANCELED`, stop the command with
   `manage_task(Action: "kill", TaskId: <ID>)`. Either way the command
   failed at its limit, even when it finished in the moment before the
   kill: treat it as the failure the document names.
   Stopping it this way stopped its child processes too, inside and outside
   the sandbox (checked as above with
   `bash -c 'sleep 901 & sleep 902; wait'`: no `sleep` was left).

Whether the harness keeps a command's standard output apart from its
standard error was not checked above, on either path. Take the output only
from what the harness returns for the command (step 1) or the task (step
3). When it returns one output for both streams, read that output where
the document reads standard output: the state check's success writes
nothing to standard error, so a merged output of another form fails as an
output of another form does, and its first line stands for the first line
of standard error in the report. When it returns no output for a line
whose standard output the document reads (the state check call's first
and third lines), the result cannot be read: treat it as the failure the
document names. A line whose standard output goes to a file (the second
line, which writes the launcher to a file) returns none on success: there read only
the exit status, and treat any output it returns on exit `0` as a failure.
The harness's own note that a command printed nothing is not output.

### Prohibited Commands

Because Antigravity has no repository-enforced mechanical `deny` file, the
three prohibitions below are enforced by instruction and user approval on
`BypassSandbox: true` (the residual risk of an agent disobeying instructions is
accepted per `docs/dev/adr/0055-harness-independent-commands.md` and
`docs/dev/adr/0014-deterministic-checks-in-go.md`):

1. **No installing or building installed developer tools:** never install or
   build `fixprguard`, `mergepr`, `chief`, or `numreserve`, except under the
   development exception in `docs/dev/conventions/dev_tools.md` Rule 5.
   Running the main-built decision tool through `origin/main`'s launcher, as
   `_lib/decide-tool.md` says, is not such a build.
2. **No mutating workspace/worktree operations:** never run mutating, writing,
   creating, or deleting `herdr` subcommands, and never add, remove, or move
   git worktrees (see the full list in `docs/dev/guides/chief_guide.md`
   section 6).
3. **No unauthorized record-tag, network, merge, or live-API operations:**
   never create, modify, or delete record tags (`refs/tags/task-number/`,
   `refs/tags/adr-number/`) or their ruleset outside the two approved
   `numreserve` forms in `CLAUDE.md` ("Tool Execution Safety"), and never run
   unapproved network commands, PR merges, or live LLM API calls.

## 5. web-lookup

Use `search_web` to verify external specifications or tool behavior. If it is
unavailable in the session, report that explicitly rather than silently
skipping.

## 6. subagent-inherit

Use `invoke_subagent` with `Model: "inherit"` (`TypeName: "self"`, or
`TypeName: "research"` when strictly read-only).

**External git worktree input export:** in an external git worktree, a
sandboxed subagent cannot run `git` or `gh`. Whenever a `subagent-inherit`
reviewer needs commit diffs, logs, or file lists (for example, `runplan.md`
steps 7 and 7.5), the main session exports them beforehand by direct shell
redirection into unique scratchpad files without printing them to the main
conversation:

```bash
GIT_OPTIONAL_LOCKS=0 git --no-replace-objects -c core.fsmonitor=false diff --no-ext-diff --no-textconv <RANGE> > "<scratchpad>/<run-id>-diff.patch"
GIT_OPTIONAL_LOCKS=0 git --no-replace-objects -c core.fsmonitor=false diff --no-ext-diff --no-textconv --name-only <RANGE> > "<scratchpad>/<run-id>-files.txt"
GIT_OPTIONAL_LOCKS=0 git --no-replace-objects -c core.fsmonitor=false log --no-ext-diff --no-textconv --stat <RANGE> > "<scratchpad>/<run-id>-log.txt"
```

Instruct the subagent to read every exported file completely via `read_file`
(paginating across all lines and bytes) and verify that every file in
`<run-id>-files.txt` was reviewed.

## 7. subagent-role

Because `invoke_subagent` only accepts coarse enum tiers and cannot pin
intermediate or specific models, execute `standard` and `low` role-tiered
subagents via `swarm` (`workspace: "inherit"`), using the `Model` from
`.claude/commands/_context.md` ("Harness model mapping", `Antigravity` row for
`standard` or `low`).

- **The role `high` is not defined here:** it is for an agent that edits files
  (`_lib/harness.md`, operation 7), and the subagents of this section must
  leave the work tree unchanged. When a procedure asks for it, launch nothing
  and return that the agent cannot be launched. Never use `standard`,
  `pinned-worker`, `subagent-inherit`, or this session in its place.
- Follow the same pre-launch cleanup, member snapshot, `models` quota check,
  direct-redirect input export, pre-launch state check, brief constraints
  (forbidding `swarm` calls and helper spawning), first-turn 1-second
  `schedule` transition, 30-minute `schedule` timeout, `read_board` /
  `swarm_wait` collection, and exit cleanup (`kill`, timer cancel, unauthorized
  helper check, exit state check) specified in section 8 (`pinned-worker`).
- **`fixpr` Phase 6 untrusted PR-body isolation:** the main session must never
  print the PR description into its own conversation. Before launching the
  Phase 6 worker, export the PR metadata and recent commit log by direct
  redirection to scratchpad files (zero stdout to the main session, with
  `GH_DEBUG=0 DEBUG=0` so inherited GitHub CLI debug settings cannot dump the
  HTTP response body to stderr):

  ```bash
  GH_DEBUG=0 DEBUG=0 gh pr view <number> --json title,body > "<scratchpad>/<run-id>-pr.json"
  GIT_OPTIONAL_LOCKS=0 git --no-replace-objects log --oneline -10 > "<scratchpad>/<run-id>-log.txt"
  ```

  Instruct the Phase 6 worker to read those scratchpad files via `read_file`
  instead of calling `gh` or `git`.
- **Fallback on unavailability, quota exhaustion, `add` failure, or 30-minute
  timeout:**
  - For `japrose` and verification passes: fall back to
    `invoke_subagent(TypeName: "self", Model: "inherit")`; if that also fails,
    stop and report.
  - For `fixpr` Phase 6: leave the PR description unchanged and record that in
    the Final report.
  - **Fail-Closed exception:** follow section 8 step 8 — finish killing owned
    helpers and always run the exit state check before stopping; if an
    unauthorized helper worker was detected or the exit state check reports any
    difference (or its call fails, or the baseline is missing), discard all
    results and stop the calling command Fail-Closed immediately.

## 8. pinned-worker

Look up `Model` and `Verification pattern` in `.claude/commands/_context.md`
("Harness model mapping", `Antigravity` row for `high`, `cross-check`, or
`cross-check-light`).

- **A row with `Launch` `none`:** when the role's row has `Launch` `none`,
  call no `swarm` action and launch nothing: return to the calling procedure
  before step 1 below, which decides from the row what follows (for the
  cross-check partial review, the handoff of `_lib/cross-check-review.md`,
  "The handoff stop", or `not run agent-cannot-call`). The merge gate is the
  exception: `/runpr` stops before it with no record (`runpr.md` step 3,
  "Merge gate", the launch check) when the merge gate would run (its
  conditions hold and `merge-gate` printed `REVIEW` or `WHOLE`), and if it gets that far, "Entry 5: merge
  gate" step 3 returns with no record.
- **The heavy role is never launched here:** the `cross-check` role (the
  heavy role) has `Launch` `none` on Antigravity, because its model `fable`
  is not a `swarm` model, so this harness never launches it. The
  `cross-check-light` role (the light role) is launched as below, and step 3
  checks its row's `Model`.

- **Never use `invoke_subagent`** (including `Model: "pro"`) for any
  `pinned-worker` call.
- **No self-reported `Model:` line:** Antigravity workers cannot read their own
  model ID from their system prompt. Never ask the worker to output a `Model:`
  first line and never trust text in the worker's response for model
  verification. Parse the response body starting from line 1 after validating
  and stripping the single `@coordinator` header line.
- **No `Implementation model:` record:** Antigravity sessions cannot
  self-verify their own model ID, so `runplan.md` step 7.8 writes no
  `Implementation model:` line.

Execute every `pinned-worker` invocation in this exact sequence:

1. **Check `swarm` availability:** if `swarm` is not declared in this session
   (for example inside a nested `invoke_subagent`), fail safely per gate:
   high-model review → Fail-Closed stop; cross-check partial review or
   post-merge check → `not run` with reason `agent-cannot-call`, except the
   merge gate, which `/runpr` stops before with no record when it would run
   (`runpr.md` step 3, "Merge gate", the launch check; "Entry 5: merge gate" step 3 returns
   with no record when it gets that far); PR-review escalation → `ask`.
2. **Clean up own leftovers and snapshot members (once per execution unit,
   before launching the first worker):** call `swarm(action: "status")`. Kill
   ONLY unfinished workers that this session previously launched and recorded
   in its own context — never kill unrelated workers belonging to the user or
   another session. Record the pre-launch member name list and
   `pre_launch_seq = status.head` (or `0` when absent) in session context.
   Assign each new worker a unique name carrying a command prefix and run ID
   (for example `high-correct-1`, `high-weak-1`, `cc-review-1`, `esc-1`).
3. **Verify model availability and remaining quota:** call
   `swarm(action: "models", all: true)`. Inspect ONLY:
   - `models` (string array): must contain `<Model>` by exact string match;
   - `quotas.<Model>.quota_remaining`: must be a percentage string ending in
     `%` whose numeric part is strictly greater than `0`.
   Ignore all other fields. If missing, wrong type, `0%` / `0.0%` / `<= 0`, or
   non-percentage text, treat as unavailable without falling back to another
   model (high-model review → Fail-Closed stop; cross-check / post-merge check
   → `not run` with reason `unavailable`; escalation → `ask`).
4. **Export git inputs directly to scratchpad (before pre-launch state
   check):** run the direct-redirect commands of section 6 (`diff`, `--name-only`,
   `log`, plus `GIT_OPTIONAL_LOCKS=0 git --no-replace-objects -c core.fsmonitor=false <overrides> <merge-settings> show --no-ext-diff --no-textconv --remerge-diff <MERGE> > "<scratchpad>/<run-id>-remerge.patch"`
   as a single elevated command when running a post-merge check, where
   `<overrides>` (`-c core.attributesFile=/dev/null` included) and
   `<merge-settings>` are those `_lib/cross-check-review.md`, "The merge
   check", step 1, gives, the same as the decision tool's merge
   computation). **Merge gate export:** for `_lib/cross-check-review.md`,
   "Entry 5: merge gate", export what its step 2 lists for the worker: in
   the `range` and `WHOLE` forms, the three commands of section 6 over
   RANGE; in the `commits` form, not `git diff <RANGE>` but, for each
   `commit <id>` line, `GIT_OPTIONAL_LOCKS=0 git --no-replace-objects -c core.fsmonitor=false show --no-ext-diff --no-textconv <id> > "<scratchpad>/<run-id>-commit-<n>.patch"`
   (`<n>` counting from 1), the files those commits change
   (`GIT_OPTIONAL_LOCKS=0 git --no-replace-objects -c core.fsmonitor=false show --no-ext-diff --no-textconv --name-only --format= <id>`
   for each, appended to `<run-id>-files.txt`), and the `log` command over
   RANGE. The files of each `resolution <id>` line (its remerge-diff and the
   diff of `main`'s side) are those Entry 5 step 2 writes to the
   scratchpad: they are the export, so they are not exported again. This export
   runs before the state check, so `.git/index`
   is untouched after the state check and huge diffs are never truncated in the
   main conversation.
5. **Pre-launch worktree state check:** run the worktree state check with
   the state check call of `_lib/decide-tool.md` (its mode decided as rule 5
   of section 4 says) and keep the pinned commit, all baseline hashes, and
   the modes the first call kept in this session's context (never only in a scratchpad file). If the call
   fails, or the baseline cannot be taken or is lost after compaction, stop
   Fail-Closed.
6. **Launch worker and verify JSON `"model"`:** call
   `swarm(action: "add", name: "<unique>", model: "<Model>", workspace: "inherit", brief: ...)`.
   The brief must:
   - forbid calling `swarm` or adding helper workers;
   - forbid modifying the worktree, index, HEAD, refs, stash, worktrees, or
     `.git`, pushing, writing to GitHub, using the network, or reading secrets;
   - direct the worker to read the exported scratchpad files via `read_file`
     across all pages (`StartLine`/`EndLine`/`ByteOffset`) and cross-check
     against `<run-id>-files.txt`;
   - require exactly ONE `post_message` whose first line is strictly
     `@coordinator` alone, with the structured response starting on line 2.

   Inspect ONLY `"model"` in the `add` JSON response (ignore all other fields):
   - When `"model"` is present: it must be a string byte-for-byte equal to
     `<Model>` (and matching the row's `Verification pattern`). If it is not a
     string (`null`, number, boolean) or does not match byte-for-byte, DO NOT
     consult `status`, do not retry, and do not substitute another model:
     immediately run step 8 (kill, cancel timers, unauthorized-helper check,
     exit state check) and fail as model mismatch (high-model review →
     Fail-Closed stop; cross-check / post-merge check → `not run` with reason
     `wrong-model`; escalation → `ask`).
   - ONLY when `"model"` is absent from the `add` response schema: call
     `swarm(action: "status")` once immediately after `add` and verify the new
     member's `"model"` byte-for-byte under the same fail rule.
   - On a transient `add` or execution error or usage limit: bring active
     workers to 0 (finish or kill any sibling parallel worker), run step 8's
     unauthorized-helper check and exit state check (stop Fail-Closed on any
     unauthorized helper, state difference, or failed state-check call), and retry at most ONCE. Keep an
     already-running 30-minute timer active across the single retry (so total
     supervision stays bounded by 30 minutes and no duplicate timer is created;
     if `add` failed before the timer started, start the timer once the retry's
     `add` succeeds). If the retry also fails, run step 8 (including canceling
     the timer) and fail without substituting another model (high-model review
     → Fail-Closed stop; cross-check / post-merge check → `not run` with reason
     `unavailable`; escalation → `ask`). Never retry on model mismatch,
     timeout, state-check difference, or failed state-check call.
7. **Supervise timeout and collect output (first-turn safe, no TOCTOU):**
   - Start a 30-minute timer via `timer-wait`
     (`schedule(DurationSeconds: 1800, TimerCondition: "never", Prompt: ...)`)
     so parallel tasks (such as CodeRabbit CLI) cannot cancel it early. If the
     30-minute timer fires before the worker completes, run step 8 immediately
     and fail without retrying or substituting another model (high-model review
     → Fail-Closed stop; cross-check / post-merge check → `not run` with reason
     `timeout`; escalation → `ask`).
   - If this is the first turn in which `swarm(action: "add")` ran (when
     `read_board` and `swarm_wait` are not yet declared), after completing any
     foreground parallel work (such as CodeRabbit CLI), unconditionally
     schedule `schedule(DurationSeconds: 1, TimerCondition: "never", Prompt: ...)`
     and end the turn so the next turn receives `read_board` and `swarm_wait`.
   - Maintain `last_seen_seq` initialized to `pre_launch_seq`. On the next turn
     (and after each wake), check `swarm(action: "status")` (treating an
     omitted `last_post_seq` as not yet posted) and drain all new messages by
     calling `read_board(since: last_seen_seq)` repeatedly while messages are
     returned, advancing `last_seen_seq` to the highest `seq` seen. Count a
     worker as having posted whenever a post authored by its `name` appears in
     the drained board messages (even if the earlier `status` snapshot still
     showed it `working` with no `last_post_seq`). While any launched worker
     has not posted yet and is still `working`, call
     `swarm_wait(since: last_seen_seq, mentions_only: false)` so even a post
     that omits `@coordinator` wakes immediately without hanging or spinning on
     already-read posts.
8. **Mandatory cleanup, unauthorized-helper check, and exit state check (on
   EVERY exit: completion, mismatch, error, timeout, or caller stop):**
   - Call `swarm(action: "kill", name: ...)` for every worker launched in this
     run. For parallel high-model discovery workers, a model mismatch,
     state-check difference, or failed state-check call on either worker kills BOTH immediately without
     retrying.
   - Cancel every active timer with `manage_task(Action: "kill", TaskId: ...)`
     (except when pausing to perform the single retry of step 6 with the same
     30-minute timer).
   - Call `swarm(action: "status")` and compare its members against the
     pre-launch snapshot and our killed worker(s):
     - When `read_board` is not yet declared (for example on a first-turn
       model-mismatch or `add`-error exit): if `status` shows no unexpected new
       member beyond the pre-launch snapshot and our killed worker(s), no
       descendant exists and you may proceed directly to the exit state check.
       If `status` shows any unexpected new member while `read_board` is
       undeclared, schedule `schedule(DurationSeconds: 1, TimerCondition: "never", Prompt: ...)`
       and end the turn so `read_board` becomes declared before reconciling
       ownership below.
     - Reconcile all board posts after `pre_launch_seq` (paginating
       `read_board(since: ...)` from `pre_launch_seq` until no more messages
       are returned) and `swarm(action: "status")` against the pre-launch
       snapshot. Identify any
       descendant worker whose brief was posted by our worker(s) or by an
       already-identified descendant, recursively `swarm(action: "kill")` ONLY
       those owned descendants, and re-check `read_board` and `status` until no
       owned descendants remain (never kill unrelated members launched by the
       user or another subject). If any unauthorized helper was detected, mark
       the run as having an unauthorized helper and discard all results, then
       continue to the exit worktree state check below (do not stop before
       running it).
   - Run the exit worktree state check (including when an unauthorized helper
     was detected). If any unauthorized helper was detected, or if any part
     differs (or the call fails, or the baseline is missing), discard all
     results, report any detected unauthorized helper(s) and state-check
     differences, and stop Fail-Closed immediately (even on `wrong-model`, `timeout`, or
     `unavailable` exits).
9. **Validate post framing and record cost:**
   - Across all board posts after `pre_launch_seq` (paginating `read_board`
     until drained), verify each launched worker made exactly ONE post authored
     by that worker's `name` (excluding coordinator brief posts)
     and that its trimmed first line is strictly `@coordinator`. Strip line 1,
     save the remaining body to `<scratchpad>/<run-id>-output.txt`
     (`OUTPUT_FILE`), and pass it to the calling procedure's parser. Multiple
     posts from the worker or a missing / malformed `@coordinator` line is
     treated as unreadable (`unreadable` for cross-check / post-merge check,
     `stopped-error` for high-model review, `ask` for escalation).
   - Because Antigravity `swarm` does not return worker token counts, record
     elapsed wall-clock seconds and `tokens unknown`.

## 9. timer-wait

Use `schedule(DurationSeconds: <seconds>, TimerCondition: "never", Prompt: ...)`
to create timers and `manage_task(Action: "kill", TaskId: <id>)` to cancel them
on every exit path. Never use a shell `sleep` command as a timer.

## 10. notify-user

Antigravity CLI has no push-notification tool. Repeat the PR URL and next
action in the final report in Japanese (`_context.md`, "Reviewer ping").

## 11. long-run

Implements the contract of `_lib/harness.md`, "The `long-run` contract".

- **Start (rule 2):** call `run_command` with `WaitMsBeforeAsync: 500` (the
  required minimum). A command still running after that time becomes a
  background task, which Antigravity does not stop by a time limit
  (observed for 125 minutes). Whether to start it elevated or in the sandbox
  follows the `long-run` table under "Sandbox Elevation Rules" (rule 1 of
  section 4). A start in the sandbox is not retried elevated: a failure it
  ends with is handled as the calling document handles it (rule 1 of
  section 4).
- **Knowing it ended:** when the result of `run_command` carries no task ID,
  the command already ended (rule 4): read `status` at once and start no
  timer. When it carries `Tool is running as a background task with task id:
  <ID>`, wait for the system message `Task id "<ID>" finished with result:`
  with `Command exited with code <n>.` (`<n>` is the code of the whole line,
  so it is not COMMAND's exit status: read `status`, `stdout`, and `stderr`
  of the per-run directory); you may end your response until it
  arrives, and the session resumes by itself. The state can be read (and only
  read) with `manage_task`'s `status` (`RUNNING`, `CANCELED`, ...).
- **The `idle for 30m` notification:** while the command runs, a notification
  `The conversation has been idle for 30m with background tasks or
  subagents still running.` arrives every 30 minutes. It is neither the end
  of the command nor the end of the CAP timer. On each one, read the task's
  `status` with `manage_task` (a read only): when it is `CANCELED`, the user
  stopped the command (the display of rule 9, item 2, below), and otherwise
  keep waiting. This is how a stop by the user is noticed while waiting,
  because the stop does not resume the waiting session (below).
- **CAP of 30 minutes (rules 8 and 9, item 1):** only when `run_command`
  returned a task ID, start a 30-minute timer with `timer-wait`
  (`schedule`), counting from the start of the call as "A time limit on one
  command" counts it, and naming the task ID and the per-run directory in
  its prompt.
  When the timer ends first and `status` holds no exit status, read the
  task's `manage_task` `status` first: `CANCELED` means the user already
  stopped it (`interrupted`, no kill); otherwise stop the command with
  `manage_task` (`Action: "kill"`), whose success is `capped`. Cancel the
  timer on every exit, as soon as the result is known.
- **The display that counts as stopped from outside (rule 9, item 2):**
  `manage_task`'s `status` `CANCELED`, and the system message `Task id "<ID>"
  was canceled with result: Tool execution was canceled` (priority LOW).
- **How the user stops one command (rule 7):** open the task list with
  `/tasks`, select the task, and press `k`. The command stops, `status`
  becomes `CANCELED`, and the per-run directory's `status` file is not written.
  The `was canceled` message does not resume a session that is waiting: it
  arrives at the start of the next turn (observed on 2026-12-02, Antigravity
  CLI 1.5.21, by stopping a `sleep 600`). Stopping the Antigravity session
  does not stop the task's process, so never offer it as a way to stop one
  command.
