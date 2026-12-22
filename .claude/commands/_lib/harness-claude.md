---
description: "Internal: Claude Code harness adapter implementing the 11 abstract operations (not a command)"
---

# Harness Adapter: Claude Code

This adapter implements the 11 abstract operations defined in
`.claude/commands/_lib/harness.md` for Claude Code sessions (where
`AskUserQuestion`, `Bash`, and `Agent` are all available). Look up every
role-to-model mapping and verification pattern in
`.claude/commands/_context.md` ("Harness model mapping", `Claude Code` rows).

## 1. select-question

Use `AskUserQuestion`:

- Pass 1–4 questions per call, each with 2–4 options.
- Put the recommended option first and mark it as recommended when there is
  one.
- When a reply does not match any listed option, never infer an intent; ask
  again until a valid choice is given.

## 2. file-io

Use `Read`, `Write`, and `Edit` for reading, creating, and modifying files in
the repository and scratchpad.

## 3. scratchpad

Write temporary files (PR titles, PR bodies, commit message drafts for mention
checks, the launcher extracted from `origin/main`, review outputs) into the Claude Code
session's scratchpad directory outside the git work tree. Never place
scratchpad files inside the tracked repository tree or stage them in git.

## 4. shell-run

Use `Bash`.

- `.claude/settings.json` governs allow, ask, and deny permission rules.
- Follow `CLAUDE.md` ("Tool Execution Safety"),
  `docs/dev/conventions/dev_tools.md` Rule 5 (never install or build installed
  developer tools outside the development exception), and
  `docs/dev/guides/chief_guide.md` section 6 (never invoke mutating `herdr`
  subcommands or `git worktree` add/remove/move operations).
- Follow `.claude/commands/_context.md` ("Passing a title to `gh`") whenever
  passing a PR title to `gh` so shell expansion cannot leak environment
  variables.
- **A time limit on one command:** when a document asks for a limit of at
  most 10 minutes on a command (the state check call of
  `_lib/decide-tool.md`), run it in the foreground with `Bash`'s `timeout`
  set to that limit in milliseconds (600,000 for 10 minutes). When the
  result says the command was stopped at the limit, treat it as the failure
  the document names. When it says the command moved to the background
  instead, stop it with `TaskStop` (load it with `ToolSearch`,
  `select:TaskStop`, before its first use) and treat it as the same
  failure.

## 5. web-lookup

Use `WebSearch` and `WebFetch` to confirm external API, tool, or specification
behavior. If either is unavailable in the session, report that explicitly
instead of skipping silently.

## 6. subagent-inherit

Use `Agent` without setting `model` so the subagent inherits the session's
default model. Provide all required file paths as resolved absolute paths and
instruct the subagent to inspect git ranges directly when needed.

## 7. subagent-role

Look up `Model` in `.claude/commands/_context.md` ("Harness model mapping",
`Claude Code` row for `high`, `standard`, or `low`).

- Call `Agent` with `model` set to that `Model` value (`opus` for `high`,
  `sonnet` for `standard`, `haiku` for `low`).
- Never use the `fork` subagent type when setting `model`, because `fork`
  ignores `model`.
- The role `high` launches an agent that edits files, for the uses
  `_lib/harness.md` lists for it only. It is not `pinned-worker` (section 8):
  its model ID is not verified, and the worktree state check, which a file
  edit would fail, is not run.

## 8. pinned-worker

Look up `Model` and `Verification pattern` in `.claude/commands/_context.md`
("Harness model mapping", `Claude Code` row for `high`, `cross-check`, or
`cross-check-light`).

- **Launch:** call `Agent` with `subagent_type` set to `general-purpose` and
  `model` set to `<Model>`. Never use `fork`. Never write a concrete versioned
  model ID into the prompt.
- **Effort of the light role:** for the `cross-check-light` role, also pass
  `effort` set to `high`; this sentence is the instruction that sets the
  worker's effort. Pass no `effort` for any other role. The effort does not
  appear in the model ID, so the record cannot show it.
- **Verification by the role's row:** verify the model (below) with the
  `Verification pattern` of the row of the role the worker was launched
  with.
- **First-line model declaration and verification:** instruct the subagent to
  print `Model: <model-id>` as its very first output line, copied from its own
  system prompt, and begin the structured findings (or `No findings.` / JSON)
  on line 2. Write line 1 alone to a scratchpad file and check it against the
  row's `Verification pattern` without regex or glob evaluation: `.` matches
  only a literal `.`, and a trailing `*` matches the literal prefix followed by
  1–48 characters in `[a-z0-9.-]`.
- **Worktree state check:** take the worktree state check before launch,
  compare all parts on every exit (completion, mismatch, error, timeout, or
  caller stop), and run the post-exit comparison before subsequent commits as
  required by the calling procedure, each with the state check call of
  `_lib/decide-tool.md`. Keep the pinned commit and baseline hashes in
  session context (never only in scratchpad). On any difference, a failed
  call, or a missing baseline, discard all results and stop Fail-Closed
  immediately.
- **Timeout and retry:** pair the launch with a 30-minute (1,800-second)
  timer (`timer-wait`). Cancel the timer via `TaskStop` on every exit path.
  Retry at most once on a transient error or usage limit; never retry on model
  mismatch, timeout, state-check difference, or failed state-check call.
- **Parallel workers (high-model review):** launch both discovery workers in
  parallel; if either fails model verification or triggers a state-check
  difference or a failed state-check call, stop all active workers with `TaskStop`, cancel the timer, run
  the exit state check, and stop Fail-Closed.
- **Failure contract (never substitute another model):**
  - High-model review: Fail-Closed stop (no PR, no push, no fix commits).
  - Cross-check partial review / post-merge check: Fail-Open `not run`
    (`unavailable`, `timeout`, `wrong-model`, or `unreadable`), except a
    state-check difference or a failed state-check call, which stops
    Fail-Closed.
  - PR-review escalation: Fail-Safe `ask` on unavailability, mismatch, timeout,
    or invalid JSON; Fail-Closed stop on a state-check difference or a failed
    state-check call.
- **Cost recording:** record duration (seconds from notification `duration_ms`
  or wall-clock elapsed time) and total tokens (`subagent_tokens`, or `unknown`
  when absent).
- **Self-verifying implementation model:** Claude Code sessions know their own
  model ID from the system prompt and record `Implementation model:` lines at
  the end of each phase group (`runplan.md` step 7.8).

## 9. timer-wait

Start a background timer with `Bash` running `sleep <seconds>` with
`run_in_background` enabled (1,800 seconds for 30-minute review supervision).
Keep the returned task ID and stop the timer (or an overdue subagent) with
`TaskStop` on every exit path. Because `TaskStop` is a deferred tool, load it
first with `ToolSearch` (`select:TaskStop`) before its first call.

## 10. notify-user

When `PushNotification` is available, send a Japanese notification containing
the PR URL and the next action (`_context.md`, "Reviewer ping"). Always repeat
the PR URL and next action in the final report, which serves as the sole
channel when `PushNotification` is unavailable or not sent.

## 11. long-run

Implements the contract of `_lib/harness.md`, "The `long-run` contract".

- **Start (rule 2):** call `Bash` with `run_in_background` set, once. Claude
  Code applies no time limit to a background command (observed for 125
  minutes), so CAP `none` needs nothing more. The foreground time limit (2
  minutes by default, 10 at most) is why the command is never run in the
  foreground.
- **Knowing it ended:** wait for the task's end notification (its code is that of
  the whole line, so it is not COMMAND's exit status: read `status`); you may end your response until it arrives, and the
  session resumes by itself. Read `status`, `stdout`, and `stderr` of the
  per-run directory after it (rule 1).
- **CAP of 30 minutes (rules 8 and 9, item 1):** after the background `Bash`
  call returns the task's ID, start the 30-minute timer of `timer-wait`
  (operation 9). When the timer ends first and `status` holds no exit status,
  first read the task's state: if it shows the command already stopped from
  outside (the user stopped it), the result is `interrupted` and no stop is
  made. Otherwise stop the command with `TaskStop` (a deferred tool: load it with
  `ToolSearch`, `select:TaskStop`, before its first use, as `timer-wait`
  does). `TaskStop` stops the shell's whole process group and `status` is not
  written; its success (`Successfully stopped task`) makes the result
  `capped`.
  Whichever ends first, and whatever the result, stop the timer with
  `TaskStop` as soon as the result is known.
- **The display that counts as stopped from outside (rule 9, item 2):** the
  task's output holding `[killed]` (observed for `TaskStop`, and for a user's
  stop from the screen, below: on 2026-12-03 the output held `[killed]` and
  the end notification said `status: killed` and `stopped by the user`). The
  screen itself shows no text, so the session learns of a user's stop from the
  output or the notification; when `status` is missing, item 3 gives
  `interrupted` either way.
- **How the user stops one command (rule 7):** from the status bar entry such
  as `1 shell`, select the task with the down arrow, open its detail screen
  with `Enter`, and press `x`. The detail screen closes by itself and the
  response resumes; no notification text appears on screen (observed on
  2026-12-02, Claude Code v2.1.334, by stopping a background `sleep 600`).
