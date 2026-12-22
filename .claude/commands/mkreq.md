---
description: "Create 01_requirements.md for a task from a GitHub issue and open its PR for review"
argument-hint: "<issue> [task]"
---

> **Project context (read first)**: Read `.claude/commands/_context.md` — it is
> canonical for every project-specific path, document name, status value, branch
> name, and reviewer this command names. The review step follows
> `.claude/commands/_lib/review-subagent-pattern.md`; the branch setup and the PR
> handoff follow `.claude/commands/_lib/task-pr-handoff.md`. The choice between
> the full process and the simple process, and the simple process's procedures,
> follow `docs/dev/conventions/requirements_process.md` ("Process record" and
> "Simple Process") and `.claude/commands/_lib/simple-process.md`.
>
> **Harness.** Every harness-specific operation this command and its shared
> procedures name (such as `select-question` or `shell-run`) is defined in
> `.claude/commands/_lib/harness.md`: read it and the adapter it selects for
> this session before step 1.

Your goal is to turn one GitHub issue into the first version of a task's
`01_requirements.md`, review it, open its PR, and hand the PR to the human
reviewer. The issue comes first: a requirements document is not written without
one. This command does not wait for the merge. The reviewer reviews the PR and
then runs `/runpr <PR>` by hand, which drives the review threads and the
merge.

Every requirements document records the process its task takes, chosen by the
human in step 5: the full process, in which this command writes
`01_requirements.md` alone, or the simple process, in which it writes all three
task documents and opens one PR for them, the three-document PR.

**Input.** `$ARGUMENTS` is `<issue> [task]`:

- `<issue>` (required) — an issue number (`330`, `#330`) or its URL. If it is
  missing, stop and ask the user to re-run with one.
- `[task]` (optional) — an existing task directory to write into (`0030` or
  `0030_<name>`). Without it, a new task directory is created.

**Authorization.** Invoking this command approves, for this issue and this PR
only, `gh issue view` (also for the issues the issue references),
`gh repo view`, `gh pr list` for the duplicate search and for the conditions
of continuing a stopped run (`_lib/simple-process.md`, "Resuming a stopped
run"), `numreserve task` in step 2 and `numreserve adr` when step 5 creates
an ADR (`_lib/settle-decisions.md`), each of which creates one record tag on
`origin` (`CLAUDE.md`, "Tool Execution Safety"), and the
network operations `_lib/task-pr-handoff.md` names ("Authorization"), which
include one manual PR review request right after the PR opens and the
processing of its threads (Part B step 4.5). Nothing
else that touches the network runs without asking.

Work in the following order.

1. Check the starting state.
   - Read the issue:
     `gh issue view <issue> --json number,title,body,state,url,comments`.
     If it is closed, stop and report. If its `url` is not under this
     repository's (`gh repo view --json url`), another repository's issue URL
     was given: stop and report rather than using its number. From here on,
     use the `number` it returns (`N`) wherever the issue is named — searches, commits, the PR
     body — never the raw argument, which may be `#330` or a URL.
   - Check whether the issue is a draft issue (`_context.md`, "Process
     convention", "Draft issue label"). Write the label names to a file in the
     scratchpad, outside the tracked tree, as one name per line:
     `gh issue view <N> --json labels --jq '.labels[].name' > <file>`.
     Run each of the two commands in a `shell-run` call of its own (`_lib/harness.md`) — one command per
     call — and read the exit code the tool reports for that call. Never run
     them in one call, joined with `&&`, `;`, a newline, or a pipe: an ordinary
     `gh` failure exits `1`, the same code `grep` uses for no matching line
     (`gh` also uses `2` and `4`), so a joined run cannot tell an unreadable
     label list from an issue that is not a draft.
     If the first command exits with a status other than 0, stop and report
     that the labels could not be read. Then run
     `command grep -qxF -- draft <file>` and read its exit code. `-x` and `-F`
     make the comparison exact, as the `Draft issue label` row defines it.
     - `0`: the issue is a draft issue. Stop and report that it is a draft
       issue, that removing the `draft` label makes it a regular issue, and
       that `/mkreq <N>` can be run again.
     - `1`: the issue is not a draft issue. Go on.
     - anything else: the check failed. Stop and report that it could not be
       checked.

     The exit code decides; do not read the file or compare label names
     yourself. Do not write a label name read from the file in the report; the
     `draft` label the report names is the fixed value of the `Draft issue
     label` row.
   - `git fetch origin`. Search for a requirements document that already names
     issue `N` as its own (`対応 issue: [#N]`) on `origin/main`, on every
     `origin` branch, and on every local branch
     (`git grep -l '対応 issue: \[#N\]' $(git for-each-ref --format='%(refname)' refs/heads refs/remotes/origin) -- docs/tasks`).
     The branches cover open PRs, a branch pushed by a run that stopped before
     opening its PR, and an unpushed branch in another worktree. If one
     exists, first look for a handoff mark on each branch the search found it
     on: a commit of `origin/main..<found-branch>` with a whole line, from the
     first column, equal to `Cross-check review: handoff`
     (`_lib/cross-check-review.md`, "The handoff stop"). When a found branch
     holds one, the run stopped at the handoff: TASK_DIR is the found
     document's task directory, and check the conditions of
     `_lib/task-pr-handoff.md`, "Continuing after the handoff" (one of them
     is that the current branch is that branch). When every one holds, skip
     step 2 (no new task number) and steps 4 to 7, run step 3, and run step 8
     as that section says. Otherwise stop and report each condition that
     failed: never send a marked branch to the simple-process resume. When
     no found branch holds a mark, check the conditions of
     `_lib/simple-process.md`, "Resuming a stopped run". When every one holds, continue that simple-process run as
     that section says: skip step 2 (no new task number), and go on from
     step 3. Otherwise stop and report the document and each condition that
     failed: revising an existing requirements document goes through its PR
     (`/fixpr`, `/runpr`), not this command.

2. Resolve the task directory.
   - With `[task]`: resolve it under the task root on `origin/main` as
     `docs/dev/conventions/task_identification.md` rule 1 describes. Stop if
     it does not exist there or already contains `01_requirements.md`.
   - Without it: choose the name `NNNN_<name>` (the directory is created in
     step 3). `NNNN` is decided by the number tool, never computed. First
     confirm `git status --short` is empty, and stop and report when it is
     not, before any number is decided: step 3 would stop on it, and the
     number would be left a gap. Then run

     ```bash
     numreserve task
     ```

     with a command time limit of at least five minutes (the tool bounds a
     run at three), and use the four-digit number it prints on standard
     output as `NNNN`.
     The tool creates the number's record tag on `origin`, so no other
     session, in any clone, gets the same number. When it exits with a status
     other than `0`, or is not installed, stop: create no branch and no task
     directory, choose no number yourself, and report the line it wrote to
     standard error (it names the stop reason) and the table of stop reasons
     in `docs/dev/guides/numreserve_guide.md`, which says what to do next for
     each reason. Run it once per new task, only here: each run creates a
     record tag that cannot be deleted. `<name>` is a short English snake_case
     name for the issue's subject, in the style of the existing directory names (e.g.
     `output_layout`, `native_messaging_relay`).

3. Create the feature branch: follow `.claude/commands/_lib/task-pr-handoff.md`,
   Part A, with **TASK_DIR** = the step 2 directory,
   **REPORT** = the step 9 report, **ISSUE** = the issue number from step 1
   (the requirements document that names it does not exist yet, unless step 1
   continues a stopped run), and the
   task-document values of the other
   inputs, with COMMAND = `mkreq` in CROSS_CHECK, in the full and the simple
   process alike. A new task's branch has sequence number `01`
   (e.g. `isseis/0027-remove-context-menu-01`). Then create the task directory
   chosen in step 2 on it. When step 1 continues a stopped run, the branch it
   checked out is the one Part A keeps, and the task directory already
   exists. When step 1 continues after the handoff, TASK_DIR is the one step
   1 set, Part A keeps the current branch (its step 3), and no directory is
   created.

4. Read the input material.
   - The requirements process guide, the requirements template
     (`docs/tasks/0000_template/requirements.md`), and the project overview.
   - The issue's body and comments, and every issue or task it references, as far
     as they bear on what to build.
   - The conditional guide when the conditional-guide trigger applies (both in
     `_context.md`, Domain-specific).
   - The code and the earlier task documents the issue touches, so the document
     states the current behavior correctly. A claim about current behavior cites
     `file:line` or the task document it comes from.

5. Settle the open decisions with the human: follow
   `.claude/commands/_lib/settle-decisions.md` with
   - **SCOPE** = what the requirements must fix and the issue leaves open: scope
     and out-of-scope boundaries, observable behavior (normal, error, and edge
     cases), user-visible messages and rejection reasons, compatibility, and any
     exception to a policy in the project overview, `CLAUDE.md`, or an earlier
     task. A choice of mechanism (API, data structure, test method) belongs to
     the design: record it for `design_handoff.md` (step 6).
   - **RECORD** = the `要件定義の際に決めたこと（YYYY-MM-DD）` list (step 6).

   When step 1 continues a stopped run, the process is already `` `simple` ``
   and is not asked again: settle only the decisions of the documents the
   branch lacks (`_lib/simple-process.md`, "Resuming a stopped run").
   Otherwise, the choice of process is always an open decision, so step 4 of
   `_lib/settle-decisions.md` ("If nothing is open") never applies here. Ask it
   in the first round, as one of that call's four questions, together with
   the requirements decisions; the rest go to further rounds:
   - Before asking, show the process you recommend and why, and whether the
     change is excluded and why (`_lib/simple-process.md`, "Recommending a
     process"). The options are the full process and the simple process; when
     you judged the change excluded, they are the full process and overriding
     the exclusion judgment to take the simple process.
   - An answer that is none of the options is not a choice: ask again. Never
     default to the simple process.
   - Record the chosen process with its reason, the exclusion judgment with its
     reason, and an override when the human chose one, as the requirements
     process guide, "Process record", says.

   When the human chose the simple process, settle the design decisions and
   then the plan decisions in later rounds, before writing anything, as
   `_lib/simple-process.md`, "Writing the three documents", step 1, says. When
   a design or plan decision needs an excluded change, follow
   `_lib/simple-process.md`, "When an excluded decision appears".

6. Write the first version of `01_requirements.md`. When step 1 continues a
   stopped run, write and commit only the documents the branch lacks, as
   `_lib/simple-process.md`, "Resuming a stopped run", step 3, says: a
   `01_requirements.md` already committed on the branch is not written again.
   - Start from the template. Write in Japanese. Status `draft`, `Process` the
     process chosen in step 5 (`` `full` `` or `` `simple` ``), `Created` today,
     `Review date` and `Reviewer` `-`.
   - In 概要, link the issue (`対応 issue: [#N](<url>)`, plus prerequisite and
     related issues), state what the document decides and what it leaves to
     `02_architecture.md`, and record the decisions in two lists: those the
     issue already made (`issue #N で決めたこと`) and those made in step 5
     (`要件定義の際に決めたこと（YYYY-MM-DD）`), each with its reason.
     `docs/tasks/0029_transcript_panel_read/01_requirements.md` is an example of
     this shape.
   - Follow the requirements process guide, section 1: acceptance criteria with
     document-wide unique IDs that state observable behavior, an AC that
     states a relation between the state before and after the change written
     as a limited diff, and the untrusted-input boundary rules where the
     requirement consumes untrusted input.
   - Put implementation-level concerns that came up in `design_handoff.md`
     (`H-NN` items) instead of the requirements.
   - Commit the task directory and the ADR changes (the files
     `_lib/settle-decisions.md`, "Output", returned):
     `docs(NNNN): draft requirements for <concise English summary>`, with
     `Refs #<issue>` in the body.
   - In the simple process, go on to write and commit `02_architecture.md` and
     `03_implementation_plan.md`, one commit each, as `_lib/simple-process.md`,
     "Writing the three documents", says.

7. Self-review. In the simple process, follow `_lib/simple-process.md`,
   "Reviewing the three documents", instead of this step: it reviews the three
   documents, runs `japrose` on them and on the ADR changes, and commits the
   fixes once. In the full process, run the critical-review procedure in
   `.claude/commands/_lib/review-subagent-pattern.md` in single-reviewer mode:
   - **ARTIFACT**: the requirements document.
   - **PERSONA**: an experienced requirements engineer and senior SRE, who reads
     the document as the architect who must design from it.
   - **FILES**: the requirements document, `design_handoff.md` if it exists, the
     requirements template, the requirements process guide, the project
     overview, and `CLAUDE.md`, plus the conditional guide when the trigger
     applies, and the files of the ADR changes with, when they are not empty,
     `docs/dev/conventions/adr.md`, as resolved absolute paths.
     Include the issue text by saving it to the scratchpad and passing that
     path.
   - **CRITERIA**: the checklist below, verbatim.

   Then run the Japanese prose-quality pass by invoking `japrose`
   (`.claude/commands/japrose.md`) on the requirements document and on each ADR
   of the ADR changes, after the Critical and Major issues of the review are
   resolved; as a sub-step it does not commit. When both passes are done, commit the fixes once.

   **Requirements checklist (use verbatim as evaluation criteria):**
   - [ ] The status is `draft`; `Review date` and `Reviewer` are `-`.
   - [ ] Every section of the template is present, or explicitly marked as not applicable.
   - [ ] The issue is linked, and every point the issue asks for is either covered by a requirement or listed as out of scope with a reason.
   - [ ] Nothing is required beyond the issue unless it is recorded as a decision with its reason.
   - [ ] Every decision is recorded with its reason, and none rests on an assumption that was not confirmed with the reviewer.
   - [ ] Every functional requirement has acceptance criteria; each criterion is specific, measurable, independently verifiable, and states observable behavior, not implementation.
   - [ ] Acceptance-criterion IDs are unique across the document and sequential on first creation.
   - [ ] Error and edge-case behavior is stated, including what the user sees.
   - [ ] For each untrusted input the requirements consume: the accepted form, the sentinel error a rejection maps to, any size or record limit, the consumed members and the ones declared extensible, and rejection (not repair) of input the standard library would silently repair, discard, or ignore.
   - [ ] No mechanism (API, selector, data structure, test method) is fixed unless the issue or a recorded decision fixed it; other implementation concerns are in `design_handoff.md`.
   - [ ] Every claim about current behavior cites `file:line` or the task document it comes from.
   - [ ] The document does not claim what a test would catch.
   - [ ] Any exception to a policy in the project overview, `CLAUDE.md`, or an earlier task is stated with the policy, its location, and the reason.
   - [ ] The security section applies the conditional guide when the trigger applies, and says `N/A` otherwise.
   - [ ] The same concept always uses the same Japanese term, consistent with the translation glossary.
   - [ ] What the requirements ask of a temporary script (a migration gate, a premise check) is in proportion to the change, how often the script runs, and where it runs, judged by `docs/dev/conventions/requirements_process.md`, "Temporary scripts (`_checks/`)": look for a defense beyond the required properties with no stated need, an exhaustive escape, tolerance for an environment the script is not meant for, and tests beyond a representative case. Apply it as that section's "Scope" says; it does not apply when the requirements ask for no temporary script and no `diff` verification.
   - [ ] Every decision in the document that is major by the criterion in `CLAUDE.md`, "Design decisions (ADR)", has its ADR judgement recorded and is in this PR's ADR changes, and the `## 決定` section of each such ADR matches the document's current decision.

8. Open the PR and hand it over: follow `.claude/commands/_lib/task-pr-handoff.md`,
   Part B, with the same inputs as step 3.

9. Report: the PR URL, the task directory, the decisions made in step 5, the
   review results (after the handoff, say instead that this run went on
   after the handoff and made no decisions and no reviews of its own), the
   result of the manual PR review decision and what came of a request (Part B
   steps 2.8 and 4.5), and the next action for the reviewer (review the PR,
   then run `/runpr <PR>`). When a simple-process run stops before it opens the PR (a
   failure or the user stopping it), report why it stopped and what to do next,
   as `_lib/simple-process.md`, "Resuming a stopped run" ("What to report when a
   run stops"), says.
