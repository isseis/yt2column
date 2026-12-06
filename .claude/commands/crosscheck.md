---
description: "Run the cross-check partial review alone on the current task branch, with its triage, fixes, and record commit, and push nothing"
argument-hint: "<command> <task>"
---

> **Project context (read first)**: Read `.claude/commands/_context.md`. It is the
> single source of truth for the task root, the feature branch name, the build
> checks, `<mention-check>`, and the "Harness model mapping" table. Where this
> command names such a value, treat the entry in `_context.md` as canonical.
> The review itself is the shared procedure in
> `.claude/commands/_lib/cross-check-review.md`.
>
> **Harness.** Every harness-specific operation this command and its shared
> procedures name (such as `pinned-worker` or `shell-run`) is defined in
> `.claude/commands/_lib/harness.md`: read it and the adapter it selects for
> this session before step 1.

## Purpose

This command runs the cross-check partial review of
`_lib/cross-check-review.md` on the current branch of a task, by itself:
the worker, the triage, the fixes, and the record commit. It runs no local
CLI review: the fixes are recorded on the record commit's `Cross-check fixes:`
line, and the merge gate of `/runpr` sees them before the merge. It pushes nothing and writes nothing to GitHub.

Use it on a branch where the cross-check partial review did not run: a
branch an Antigravity `/mkreq` or `/mkarch` left at the handoff
(`_lib/cross-check-review.md`, "The handoff stop"), or a branch whose last
record is `not run`. Whether the review is needed, and over which range, is
decided only by the decision tool built from `origin/main`
(`_lib/decide-tool.md`), never by reading the record lines.

## Arguments

`/crosscheck <command> <task>`, both required:

- `<command>`: the command whose PR the branch is for, one of the COMMAND
  values of `_lib/cross-check-review.md`, "The PR kind" (`mkreq`, `mkarch`,
  `mkplan`, `runplan`). That table gives the side, the role, and
  KIND; this command never infers them from the branch.
- `<task>`: the task, resolved by rule 1 of
  `docs/dev/conventions/task_identification.md`.

## Authorization

Invoking this command approves, for its task and its branch only, these
network operation: `git fetch origin main` (for the validity decision). It
approves no push, no `gh` call, and no write
to GitHub (a PR, an issue, a comment, or a review thread); it does not check
whether the branch has a PR. Anything else that touches the network is asked
for first.

## Procedure

Every stop below makes no commit unless it says otherwise, and reports what
could not be done, why (the failed condition or the decision's first line),
and what to run next.

1. **Arguments.** Stop when there are not exactly two arguments, or when
   `<command>` is not a COMMAND of "The PR kind" (byte for byte), and report
   the accepted values. Keep COMMAND's row.
2. **Task.** Resolve TASK_DIR by applying rule 1 of
   `docs/dev/conventions/task_identification.md` to `<task>` alone; stop when
   no directory matches, or when more than one does.
   PLAN is TASK_DIR's `03_implementation_plan.md`, repository-relative (it
   need not exist).
3. **Branch.** Stop when the current branch's name does not follow the
   feature branch name of `_context.md` for TASK_DIR (another task's branch,
   or `main`). Compare the part after the first `/` (`<slug>-<NN>`) and
   require some text before that `/`; do not resolve the GitHub user name,
   which would need `gh`.
4. **Work tree.** Stop when `git status --short` is not empty, committing and
   discarding nothing, and report the files that changed.
5. **The role.** Read this harness's row for COMMAND's role in
   `_context.md`, "Harness model mapping" (the harness that
   `_lib/harness.md` detected). Stop when the row is missing or its
   `Launch` is `none`, and report the role and the harnesses whose row for it
   has `Launch` `agent` or `swarm` (for the heavy role, Claude Code). Write
   no `not run` record: this command did not get as far as the review.
6. **The decision.** Record `ENTRY_HEAD` = `git rev-parse HEAD`. Run
   `git fetch origin main`; when it fails, stop as on a failure of the
   decision (below): a stale `origin/main` would give a wrong range. Stop
   when `HEAD` is an ancestor of `origin/main`
   (`git merge-base --is-ancestor HEAD origin/main` exits `0`): the branch
   has no commit of its own to review; an exit status other than `0` or `1`
   is a failure of the decision too. Then run the decision tool through
   `origin/main`'s copy of the launcher, which builds the tool from that
   commit (`_lib/decide-tool.md`), never the work tree's, as these three
   separate commands, writing the launcher to a new file in the scratchpad
   (`<launcher>`), outside the work tree:

   ```bash
   git rev-parse --verify 'refs/remotes/origin/main^{commit}'
   git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
   bash <launcher> --run <command-run> <origin-main-commit> review-records review-range <HEAD> <PLAN> <SIDE>
   ```

   `<origin-main-commit>` is the commit ID the first line printed, `<HEAD>`
   is `ENTRY_HEAD`, and `<SIDE>` is the SIDE of COMMAND's row. When the
   third line exits `3` (a build failure), run no review and stop, reporting
   as `_lib/decide-tool.md`, "A build failure", says. Otherwise the output is
   read only when the third line exits `0` and prints exactly one line,
   either `SKIP` or `REVIEW <START>` (`<START>` 40 lowercase hex
   characters). Any other outcome (a line that fails, an exit status other than `0` or `3`,
   `FAIL`, another form, or more lines) is a failure of the decision: stop,
   and report the first line and what the third line wrote to standard error.
7. **`SKIP`.** The last record counted is a valid run record (a merge commit
   after it may still wait for the merge check, which the command run again
   does at its checkpoint). Make no review and no commit, and report that
   none is needed, with the next step of step 9.
8. **`REVIEW <START>`.** Run `_lib/cross-check-review.md`, "The standalone
   path", with RANGE = `<START>..HEAD` and CROSS_CHECK = COMMAND,
   TASK_DIR, and an empty SELF_REJECTED (the session that rejected findings
   earlier is not this one). It launches the worker on COMMAND's role,
   compares the state ("The state check") with every constraint on the
   worker, triages and fixes, and writes the record commit, whose
   `Cross-check fixes:` line names the fix commits; a review that did not run (`unavailable`,
   `timeout`, `wrong-model`, `unreadable`, `no-target`) gets its
   `not run <reason>` record commit. The caller's summary the path passes on
   (SUMMARY) is the report of step 9. When the path stops (the state check
   or the mention check), stop: the fix commits made
   after the triage may be left on the branch, and none is deleted; report
   the reason and the commits made since `ENTRY_HEAD`.
   Then run the README sync paragraph of `_lib/task-pr-handoff.md` Part B
   step 1.5, in case a fix changed `README.md` (there is no PR body here: the
   report of step 9 lists the terms it reports as missing from the
   glossary); for `stopped`, stop and report the commits made.
9. **Report.** On `SKIP`, give only that no review is needed and the next
   step below. Otherwise give the commits this run made
   (`git log --format='%h %s' <ENTRY_HEAD>..HEAD`), the review's STATUS,
   RANGE, and the counts of its findings by handling, the terms the README
   sync reported as missing from the glossary, if any, and the next step:
   - when a commit of `origin/main..HEAD` holds the handoff mark
     (`Cross-check review: handoff`) and no commit after the last such one
     holds the checkpoint mark (`Cross-check review: checkpoint`), the branch
     waits for the handoff: run the original command again on Antigravity,
     in the same worktree (`/mkreq <issue>` or `/mkarch <task>`);
   - otherwise (no handoff mark, or a checkpoint mark after it: a run again
     already went past), the user pushes the branch.

   Always add that when the branch has a PR, its description's
   "クロスチェックの部分レビュー" section is not updated by this command and
   the record is in the branch's commits.

Never push, never call `gh`, and never open a PR.
