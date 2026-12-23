---
description: "Internal: deterministic harness detection, abstract operation catalog, and OpenCode fallback rules (not a command)"
---

# Harness Adapter Entry

This document is the shared entry point for harness-independent command
definitions and shared procedures under `.claude/commands/`. It defines how to
detect the active harness deterministically, lists the 11 abstract operations
that commands reference, and specifies the fallback behavior for OpenCode (or
any other harness without a dedicated adapter).

Model identifiers, launch mechanisms, and verification patterns live solely in
`.claude/commands/_context.md` ("Harness model mapping"). Neither this file nor
the harness adapters hardcode concrete versioned model IDs in subagent or worker
prompts.

## Deterministic Harness Detection

Evaluate the session's declared built-in tools in the exact order below and
load the first matching adapter. Do not guess the harness from prose, paths, or
environment variables.

| Order | Harness | Required built-in tools | Adapter to load |
|---|---|---|---|
| 1 | `Antigravity` | Both `ask_question` and `run_command` are available (`swarm` availability is checked individually by `subagent-role` and `pinned-worker`) | `.claude/commands/_lib/harness-antigravity.md` |
| 2 | `Claude Code` | All three of `AskUserQuestion`, `Bash`, and `Agent` are available | `.claude/commands/_lib/harness-claude.md` |
| 3 | `OpenCode` (or other) | Neither row 1 nor row 2 matches | None (follow "OpenCode Fallback Rules" below) |

Keeping `swarm` out of row 1 ensures that an Antigravity context where `swarm`
is unavailable (such as inside a nested `invoke_subagent`) still loads
`harness-antigravity.md` and enforces its sandbox and prohibited-command rules.
When `subagent-role` or `pinned-worker` runs without `swarm`, it follows the
safe fallback or stop rules in `harness-antigravity.md`.

## Abstract Operation Catalog

Command bodies and shared procedures reference the 11 operations below instead
of naming harness-specific built-in tools directly. Both
`harness-claude.md` and `harness-antigravity.md` implement these 11 sections
with identical numbers and names.

| # | Operation | Purpose |
|---|---|---|
| 1 | `select-question` | Ask the user structured multiple-choice questions (1–4 questions per call, 2–4 options per question, recommended option first; re-ask rather than guessing if the reply matches no option). |
| 2 | `file-io` | Read, create, and edit files in the work tree or scratchpad. |
| 3 | `scratchpad` | Create and read session-scoped temporary files outside the git work tree (never tracked or committed). |
| 4 | `shell-run` | Run shell commands with timeouts, sandbox rules, and prohibited-command enforcement. |
| 5 | `web-lookup` | Look up external specifications or documentation (report explicitly if unavailable rather than silently skipping). |
| 6 | `subagent-inherit` | Spawn a general subagent that inherits the session's model (self-review, panel review, `/fixpr` Triage/Fix, `runplan` code and test reviews, `mktrans` translation check). |
| 7 | `subagent-role` | Spawn a role-tiered general subagent (`high`, `standard`, or `low` from `_context.md` "Harness model mapping"), without verifying its model ID. `standard` and `low` are used by `japrose`, `fixpr` Phase 6, and verification passes. `high` is only for an agent that edits files: Triage and Fix of a `/fixpr` run with the creating-command declaration (`fixpr.md`), which may use `standard` too, and the triage and fixes of a local CLI review given a FIXER (`_lib/local-cli-review.md`). Not every adapter defines `high`; where an adapter does not define it, the agent cannot be launched, and no other model takes its place (OpenCode, which has no adapter, follows its fallback rule 7). |
| 8 | `pinned-worker` | Spawn a strictly model-pinned and model-verified worker (`high`, `cross-check`, or `cross-check-light` from `_context.md` "Harness model mapping", used by the high-model review, cross-check partial review, post-merge check, and PR-review escalation). |
| 9 | `timer-wait` | Supervise a 30-minute (1,800-second) timeout and cancel timers on every exit path. |
| 10 | `notify-user` | Notify the user when long-running work finishes or opens a PR (falls back to the final report when no push-notification tool exists, per `_context.md` "Reviewer ping"). |
| 11 | `long-run` | Run one long command so that no caller-imposed time limit stops it, wait for it to end, and return one of three kinds of result (`finished`, `capped`, `interrupted`); see "The `long-run` contract" below. |

## The `long-run` contract

`shell-run` runs short commands, and a harness may move one that outlasts its
foreground time limit to the background or stop it. `long-run` is for the
commands a command definition names as long ones (today `/fixpr` names
`fixprguard finish` in Phase 4, `/relayreview` names `fixprguard
relay-finish`, and `_lib/cross-check-review.md`, "Entry 5: merge gate", which
`/runpr` runs, names the build checks and `git commit`).
It runs the command so that no time limit of the caller stops it,
waits until it ends, and returns a result whose kind the caller branches on,
without reading the harness's own wording again. Each adapter's `11. long-run`
says how its harness does it.

**Inputs.**

| Input | Value |
|---|---|
| COMMAND | One command and its arguments, as the calling document writes them; never change the arguments. It holds no output redirection, `&&`, `;`, pipe, or here-document. For `git commit`, write the message to a file in the scratchpad and pass it with `-F <file>`, and stage (`git add`) in an earlier, separate `shell-run`. |
| CAP | `none`, or 30 minutes. `none` for `fixprguard finish` and `fixprguard relay-finish`; 30 minutes for the merge gate's build checks and `git commit`. |

**Result.** Exactly one of three kinds, with the values of that kind:

| Kind | Meaning | Values |
|---|---|---|
| `finished` | The command ended and a non-signal exit status was read. | The exit status, and the per-run directory (`stdout` holds the command's standard output, `stderr` its standard error). |
| `capped` | CAP was exceeded and `long-run` or the harness stopped the command at CAP. This includes the case where the stop operation failed and the command may still be running. | The per-run directory, and whether the stop operation failed. |
| `interrupted` | Neither of the above: the harness showed the command was stopped from outside, it showed the command ended but no exit status can be read, or the exit status is a signal value (above 128). | Which of these three it was, and the per-run directory. |

**Rules.**

1. **Per-run directory.** Before starting, create a new directory outside the
   work tree, in the session's scratchpad (`scratchpad` operation): create the
   scratchpad directory first when it does not exist, then make
   `mktemp -d "<scratchpad>/long-run.XXXXXX"` (a `mktemp -d` without a path
   writes to `$TMPDIR`, so never use it). Never reuse the directory of an
   earlier run, and read the result only from files of this directory.
   - **What the caller reads.** On `finished`, the caller reads `stdout` as the
     command's standard output and `stderr` as its standard error, by the
     rules it already has; wherever those rules read standard error (the exit
     code `2` diagnostic of `finish`, the ignored-file rule name of a
     `git-failed`, the failure of a build check or of `git commit`), it reads
     `stderr`.
   - **What `long-run` adds.** After COMMAND, `long-run` appends the
     redirection of standard output to `<dir>/stdout` and of standard error to
     `<dir>/stderr`, and a part that writes COMMAND's exit status to
     `<dir>/status` (`; echo $? > "<dir>/status"`). The calling document never
     writes this part.
   - **Exception to "run every call as written".** This added part is an
     exception to the rule of `fixpr.md` ("The guard tool") that every
     `fixprguard` call runs as written. It applies only to the COMMAND a
     `long-run` runs; it does not reach the merge gate's GUARD
     (`fixprguard review-check`), which still runs as one call of its own. Nothing but the
     redirection and the exit status write is added, and no other command is
     joined.
   - **Permission rules.** The permission rules of
     `.claude/settings.json` are not widened for `echo` or for redirections,
     so a permission prompt may appear for the added part.
   - **Cleanup.** Never delete the directory; a final report that stops names
     it.
2. **Start without a caller-imposed time limit.** Start the command by the
   harness's way of running without a time limit. A harness with no such way
   starts it with the longest time limit it can use. How each harness does it
   is in its adapter.
3. **Never start twice.** Do not start the same COMMAND again before the
   earlier start is known to have ended. When the harness's sandbox refused a
   start and you start again, do so only after confirming the first start
   ended.
4. **Returned on the spot means ended.** When the harness returns the result
   at once and creates no background task, the command has ended: read
   `status` immediately.
5. **Moved to the background still means wait.** When the harness says it
   moved the command to the background, that is not the end: wait for its
   end notification.
6. **While waiting.** Do only two things: read the harness's state (whether
   the command ended) and show the user text. Do not change the work tree, the
   git state, or GitHub; do not go on to the calling document's next step; do
   not stop the command. The one exception is the stop at CAP (rule 8). When
   the wait begins, show the user the running command, the per-run directory,
   and that until it ends the user should not touch the work tree, end the
   session, or type another command.
7. **User input while waiting.** Answer only that the command is running and
   which command it is, and do nothing else. When the user asks you to stop
   the command, do not stop it yourself: say how the user can stop it (the
   adapter's way), and that a command stopped this way ends as `interrupted`,
   so the calling document's steps for a stop apply, and keep waiting. When the harness has no screen
   operation that stops one background command, say that there is no way to
   stop it. A new command typed while waiting is not defined; the display of
   rule 6 asks the user not to.
8. **The only limit is CAP.** With CAP `none`, `long-run` has no limit of its
   own: wait until the command ends or is stopped from outside. With CAP of
   30 minutes, stop the command when it passes 30 minutes.
   - **Order of starting.** Start COMMAND first. When the harness returns the
     result at once (rule 4), start no timer. Only when a background task is
     created, start a timer bound to that task's ID and the per-run directory.
   - **Before stopping.** When the timer ends and `status` already holds an
     exit status, do not stop: the command ended first. Decide the kind by
     rule 9, from item 2 on. Likewise, when the harness's state already shows
     the command stopped from outside, do not stop it: the result is
     `interrupted` (item 2), not `capped`.
   - **After stopping.** When the stop operation succeeded, the result is
     `capped` even if `status` appears afterwards, because between the stop
     and the shell's end the stop itself can cause an exit status (for
     example `1` from a command that caught the signal). When the stop
     operation failed, read the harness's state: only if it confirms that the task has ended, read
     `status` again and decide by rule 9, from item 2 on; if it is still running,
     or the state cannot be read, the result is `capped` and carries that the stop failed and the command
     may still be running. Do not keep waiting in either case.
   - **Binding the timer.** On every exit (the command ended first, a
     `capped` or `interrupted` result, or the last `long-run` of a phase),
     stop the timer as soon as the result is known, and in any case before
     the next `long-run` starts. A timer of an ended run that ends
     later stops nothing; a timer stops only its own run's command.
9. **Deciding the kind.** Check in this order and take the first that holds:
   1. Rule 8 decided `capped` (the stop operation succeeded, or it failed and
      the command is still running), or the harness showed that it stopped
      the command at CAP (30 minutes) → `capped`.
   2. The harness showed the command was stopped from outside, cancelled, or
      stopped by a time limit → `interrupted` (stopped from outside), even
      when `status` holds an integer.
   3. `status` does not exist → `interrupted` (no exit status can be read).
   4. `status` is not readable as an integer → `interrupted` (no exit status
      can be read).
   5. The integer in `status` is above 128 → `interrupted` (ended by a
      signal).
   6. Otherwise → `finished`.

   Only items 1 and 2 read the harness's display, and which display counts is
   confined to the adapter. With CAP `none`, item 1 never holds. The display
   is used only on the stopping side: never take an "ended" display as the
   ground for `finished`.

**Why the end notification alone is not enough.** OpenCode reports even a
command its time limit stopped as `state="completed"`, so classifying by the
notification's state would read a stopped command as one that ended. `status`
is not written when the shell is stopped with it, and holds a signal value
when only the command is stopped, so either way item 3 or 5 gives
`interrupted`. When a command catches the signal and ends with a value of 128
or less while the outer shell survives, `status` holds an ordinary failure
value; item 2 covers that case from the harness's "stopped" display. Because
only the stopping side's display is used, a misread display never moves the
procedure forward.

**Why a signal value is `interrupted`.** The commands named above
(`fixprguard`, `git`, `make`) return no exit status above 128
unless a signal ended them: `fixprguard` returns `0` to `3`, `git` returns
`128` for a fatal failure, `make` returns `2` for a failure. Reading a signal
value as `finished` would let a command that was stopped alone (with its
shell still alive) be treated as an ordinary failure and the procedure go on
(for example, a build check of the merge gate would be read as failed and
fixed again). The contract makes every way of stopping give the same kind.

## Self-Verification of Implementation Model

Whether a session may write `Implementation model:` record lines in commit
messages is governed by `_context.md` ("Harness model mapping"):

- When the harness has `Launch` = `agent` for `Role` = `high` (Claude Code),
  the session can read its own model ID from its system prompt and writes
  `Implementation model:` lines as required by `runplan.md`.
- When the harness has `Launch` = `swarm` or `none` (Antigravity, OpenCode),
  the session cannot self-verify its model ID from its system prompt and writes
  no `Implementation model:` line. For PRs whose implementation model
  requirement is `high`, `standard+high-review`, or unreadable, the high-model
  review therefore runs before the PR opens unless a valid done record already
  covers the branch.

## OpenCode Fallback Rules

When neither the Antigravity nor the Claude Code detection row matches (for
example, OpenCode running `/runpr` or a `low`-tier `/runplan`), apply the
following rules for the 11 operations:

1. `select-question`: use OpenCode's native question mechanism if available, or
   ask in plain text with numbered options and re-ask if the answer matches no
   option.
2. `file-io`: use OpenCode's built-in file read/write/edit tools.
3. `scratchpad`: write temporary files to a directory outside the git work
   tree (never tracked or committed).
4. `shell-run`: use OpenCode's built-in shell execution tool, obeying all
   prohibitions in `CLAUDE.md` ("Tool Execution Safety"), `AGENTS.md`,
   `docs/dev/conventions/dev_tools.md` Rule 5, and
   `docs/dev/guides/chief_guide.md` section 6.
   **A time limit on one `fixprguard pr-state` or `fixprguard wait` call**
   (`runpr.md`, "Reading `pr-state`" and "Reading `wait`", and `fixpr.md`
   Phase 0): pass the limit to the shell tool's
   `timeout` in milliseconds (540000 for nine minutes). When a foreground
   command outlasts its `timeout`, OpenCode moves it to the background
   instead of stopping it (the shell tool's description in OpenCode v2.4.3,
   checked on 2026-12-09: "When it expires, a foreground command moves to
   the background and a background command is stopped."). Treat a call
   moved to the background as a failed call, and never use the background
   result notification that arrives for it later (its form is in rule 11) as
   the result of any step. Leave that background `pr-state` or `wait`
   running: no way for the agent to stop one background command has been
   checked (rule 11 names only the user's screen), and `pr-state` and `wait`
   only read GitHub, writing nothing and changing nothing in the work tree.
   This rule covers only `pr-state` and `wait`; it does not change the rule
   of `_lib/decide-tool.md` that
   asks for a stop when its state check call moves to the background.
5. `web-lookup`: use OpenCode's web search/fetch tool if available; if none is
   available, report that explicitly rather than skipping silently.
6. `subagent-inherit`: use OpenCode's default subagent mechanism (for example,
   `/fixpr` Triage and Fix phases).
7. `subagent-role`: use OpenCode's default subagent mechanism.
8. `pinned-worker`: unavailable (OpenCode's row in `_context.md` has
   `Launch` `none`, and it has no row for the other roles). Never
   substitute the session's model; follow each gate's safe contract:
   - **High-model review**: Fail-Closed stop (open no PR, push nothing, make no
     fix commits, report unavailability).
   - **Cross-check partial review**: Fail-Open `not run` with reason
     `agent-cannot-call` (OpenCode has no row for either cross-check role).
     This is not the `Launch` `none` of a cross-check role's own row on a
     harness (the heavy role on Antigravity): that row means the handoff of
     `_lib/cross-check-review.md`, "The handoff stop", which the shared
     procedure decides from the row.
     **The merge gate is the exception:** `/runpr` stops before it, with no
     record (`runpr.md` step 3, "Merge gate", the launch check), when the merge gate would run (its conditions hold and `merge-gate`
     printed `REVIEW` or `WHOLE`); otherwise `/runpr` goes on as before. Whatever the
     table holds, never try to launch its worker on OpenCode, and write no
     `not run` record for it, neither `agent-cannot-call` nor `unavailable`.
   - **Post-merge check**: Fail-Open `not run` with reason `agent-cannot-call`.
   - **PR-review escalation**: Fail-Safe `ask`. In `/runpr`, it recommends
     requesting a manual PR review in the merge question. In a command that
     opens a PR (`_lib/pr-review-request.md`, "The decision"), the launch
     result is `not-run`, so `<WORKER>` is `not-run` and the result is (B),
     which asks the human; it is never (C).
9. `timer-wait`: use whatever wait mechanism the harness provides when needed.
10. `notify-user`: no notification tool is assumed; report the PR URL and next
    action in the final report (`_context.md`, "Reviewer ping").
11. `long-run`: start the command with the shell tool's `background: true`.
    For CAP `none`, pass no `timeout`; for a CAP of 30 minutes, pass
    `timeout: 1800000` (the harness stops it at exactly 1800 seconds and the
    notification says `Command timed out after 1800 seconds` with exit code
    143, `state="completed"`). Wait for the `<background-result kind="shell">`
    notification; you may end your response until it arrives, and the session
    resumes by itself. Match the display as rule 9 says: with a CAP of 30
    minutes, `Command timed out` is item 1 (`capped`); with CAP `none` the
    harness passes no `timeout`, so the same text means the harness stopped
    the command by a limit of its own, which is item 2 (`interrupted`). A stop by the user
    (the task management screen, `ctrl+d`, see below) arrives as `state="error"`
    with `Shell.NotFoundError`; read it as item 2 (`interrupted`) and do not
    read it as "the command did not run": the per-run directory shows whether
    it started. The user stops one background command by opening the screen
    `Subagents / Shell / Terminals` (arrow down), selecting the task, and
    pressing `ctrl+d`; the screen stays open after the stop, and the user closes it with
    `Esc` (it was not told whether the session resumes at the notification or
    at the closing). Stopping the OpenCode session
    also stops its background shells; do not offer that as a way to stop one
    command. No time limit stops a background command when no `timeout` is
    passed (observed to 125 minutes).
