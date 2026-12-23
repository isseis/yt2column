---
description: "Internal: shared branch setup and PR handoff for the commands that produce a task PR (not a command)"
---

# Shared pattern: task branch and PR handoff

The commands that produce a task PR — the task-document commands `mkreq.md`,
`mkarch.md`, and `mkplan.md`, and `runplan.md` at a PR
checkpoint — each work on their own feature branch and end by opening the PR
and handing it to the human reviewer. This file defines those two parts once. A
calling command invokes them by saying "follow `_lib/task-pr-handoff.md`,
Part A" (before it writes anything) and "Part B" (after its last commit), and
supplies the inputs below.

Project-specific values (feature branch name, reviewer ping, task root, green
gate) are in `.claude/commands/_context.md`. Before the PR opens, Part B runs
no local CLI review (`.claude/commands/_lib/local-cli-review.md`): a
task-document PR gets none, and `runplan.md` runs it before Part B (its step
7.7 and "Before the PR", B1). The review before the PR opens is the
cross-check partial review (`.claude/commands/_lib/cross-check-review.md`).
After the PR opens, step 4.5 may request a manual PR review and process its
threads (`.claude/commands/_lib/pr-review-request.md`); only there, and only
for `runplan.md`, the local CLI review runs once more, on the fixes made for
those threads.

`<mention-check>` is the mention-check command defined on `_context.md`'s
"Rejected mentions" row (one `-e` per rejected mention). Never write the
rejected mentions into a command's own text; read them from `_context.md` when
you run it.

These commands do not wait for the human's review or the merge. They wait only
for a manual PR review they requested themselves (Part B step 4.5), and
process its threads, before they hand the PR over. The reviewer reviews the
PR and then runs `/runpr <PR>` by hand, which drives it to the merge. It waits for CI and any review threads, resolves the threads, and then asks
the merge question, which covers the merge and the bookkeeping committed just
before it (for a task-document PR, setting the document to `approved`), after
a deferred question when deferred review threads are left. `/runpr` shows the
next command after the merge and never runs it (`runpr.md` steps 2, 4, and 5).

## Inputs the calling command must supply

- **TASK_DIR** — the target task directory under the task root.
- **REPORT** — where the calling command gives its final report.
- **CHECKS** — what runs before the push: for a task-document command, the
  documentation guards (`make doc-guard`);
  for `runplan.md`, the green gate (`_context.md`).
- **PR_TEXT** — the PR title and what the body must name: for a task-document
  command, the "Task-document PR title" of `_context.md`, "PR title and squash
  subject"; for `runplan.md`, the title its step 5a writes from the PR marker's
  `推奨タイトル`, the marker's `レビュー観点`, and the high-model review result
  (`runplan.md` step 5a, "Before the PR", item 5).
- **ISSUE** (`mkreq.md` only) — the task's issue number. Every other
  caller leaves it out, and Part A reads it from the `対応 issue` line of
  TASK_DIR's `01_requirements.md` on `origin/main`
  (`git show origin/main:<TASK_DIR>/01_requirements.md`); a task whose
  requirements name no issue has none.
- **AFTER_CREATE** (optional) — what the calling command does once the PR
  exists (`runplan.md`: mark `PR を作成した` with the
  PR URL, commit, and push).
- **CROSS_CHECK** — the `COMMAND`, `TASK_DIR`, and `SELF_REJECTED` passed to
  `_lib/cross-check-review.md` (Part B steps 1.5 and 2.6), whose "The PR
  kind" table turns COMMAND into the side, the role, and KIND: for a
  task-document command, COMMAND = its own name (`mkreq`, `mkarch`, or
  `mkplan`), TASK_DIR, and SELF_REJECTED = the findings the
  calling command's self-review (and, in the simple process, its review of
  the three documents) rejected in this session, each as its location and
  your own summary (`_lib/cross-check-review.md`, "Inputs and outputs"); for
  `runplan.md`, COMMAND = `runplan`, TASK_DIR, and SELF_REJECTED = the
  findings steps 7 and 7.5 rejected in this session (empty when the session
  runs the checkpoint alone). A command run again after the handoff passes
  an empty SELF_REJECTED ("Continuing after the handoff").
- **CHECKPOINT** — `run` for a task-document command (Part B step 1.5 runs
  Entry 3 of `_lib/cross-check-review.md`, whose remedy runs the PR's
  cross-check partial review on the standalone path, and which leaves the
  checkpoint mark before CHECKS); `done` for `runplan.md`, which already ran
  Entry 3 in its step 5a or step 8.
- **AFTER_REMEDY** (optional) — what the calling command runs after a remedy
  in Part B step 2.6, before README sync and CHECKS (`runplan.md`: redo the
  high-model review decision; omitted by task-document commands).

## Authorization

Invoking a calling command approves, for its task and its PR only, the network
operations this file names: `gh api user`, `gh pr list`, `gh pr view`,
`git fetch origin main`, `gh issue develop` and the issue operations of
"Choosing the issue to link" (Part A step 4, for the task's issue and its link
sub-issues only), `gh issue view` to read the labels of the task's issue
(Part B step 3), `git push` (including `-u` and
`git push origin <D>:refs/heads/<current-branch>`),
`git branch --set-upstream-to` (Part B step 3), and `gh pr create`. It also
approves, for that PR only, what Part B step 4.5
(`_lib/pr-review-request.md`) runs, in a run the `chief` tool sent by itself
after a merge too:

- posting one request comment with `gh pr comment`, whose body is the
  `Post request` value;
- the reads and writes of `fixprguard`'s `pr-state`, `wait`, `append-pr`,
  `review-begin`, `review-check`, and `review-push`;
- the operations the "Authorization" of `fixpr.md` lists, in the one run of
  `/fixpr` it starts with the creating-command declaration;
- `coderabbit review` on the fixes of an implementation PR.

It approves no merge and no request to another reviewer. Anything else that
touches the network is asked for first.

## Part A — prepare the branch

The calling command runs Part A before it reads any task document, so it reads
the documents (their status, the plan's checkboxes) from the branch the work
lands on, not from a stale checkout.

1. Check the working tree with `git status --short`. It must be clean; stop and
   report otherwise. (Approving the previous document is not a working-tree
   edit: `/runpr` commits it at the merge, on the reviewer's answer.)
2. `git fetch origin main`.
3. Use the current branch when its name follows the feature branch convention
   (`_context.md`) for TASK_DIR and one of these holds:
   - the branch has no commits of its own (`HEAD` is an ancestor of
     `origin/main`: the branch `/runpr` created after the previous merge, even
     if more was merged since); fast-forward it with
     `git merge --ff-only origin/main`; or
   - the calling command is `runplan.md`, the branch has commits beyond
     `origin/main`, none of them a task-document command's commit (a subject
     starting `docs(<task-id>): draft`),
     and it has no PR yet (`gh pr view <branch>` finds none): the PR group in
     progress, continued with its next phase group; or
   - the calling command is `mkreq.md`, continuing a stopped simple-process
     run on this branch because the branch meets every condition of
     `_lib/simple-process.md`, "Resuming a stopped run" (`mkreq.md` step 1
     checked them and checked it out): keep it as it is, without merging
     `origin/main` into it; or
   - the calling command is `mkreq.md` or `mkarch.md`, run again after the
     handoff, and the branch meets every condition of "Continuing after the
     handoff" below: keep it as it is, without merging `origin/main` into it.
     `mkreq.md` step 1 checked the conditions; for `mkarch.md`, whose Part A
     runs before its step 3, check them here when a commit of
     `origin/main..HEAD` holds the handoff mark, and when one fails, stop and
     report each condition that failed.

   A convention-named branch for TASK_DIR in any other state (commits beyond
   `origin/main` with a PR, or with no PR when the caller is a task-document
   command and neither case above applies) is a reason to stop and report.
4. Otherwise create a new branch from `origin/main`:
   - Get the GitHub user name with `gh api user --jq .login`.
   - Choose `NN` one above the highest sequence number this task's branches have
     used, looking at local branches, `origin` branches, and the head branches
     of all PRs (`gh pr list --state all --limit 1000 --json headRefName`); merged
     branches are deleted, so the PR list is what remembers them. With none,
     `NN` is `01`.
   - When the task has an issue (ISSUE), create the branch as one linked to
     it, so the PR opened from it appears in the issue's Development section
     without a closing keyword in its body. An issue holds at most ten linked
     pull requests, so first choose the issue to link (LINK_ISSUE) by
     "Choosing the issue to link" below, then run
     `gh issue develop <LINK_ISSUE> --name <branch> --base main --checkout`. This
     creates the branch on `origin` at the head of `main` and checks it out
     with upstream tracking. The repository's "Auto-close issues with merged
     linked pull requests" setting is off, so merging such a PR leaves the
     issue open; `/runpr` closes it after the task's final plan PR
     (`runpr.md` step 5). Confirm `git rev-parse HEAD` equals
     `git rev-parse origin/main` after a `git fetch origin main`; if `main`
     moved in between, fast-forward with `git merge --ff-only origin/main`.
   - Without an issue: `git switch -c <branch> origin/main`.

### Choosing the issue to link

A task usually needs more than ten PRs only when its plan has many PR
checkpoints. The PRs beyond ten are linked to a sub-issue of ISSUE made for
holding them (a **link sub-issue**), not to ISSUE itself.

1. Count an issue's links: its linked PRs, open or closed, plus its linked
   branches that have no PR yet (a branch's entry is replaced by its PR's
   once the PR is opened):

   ```bash
   gh api graphql -F owner='{owner}' -F repo='{repo}' -F n=<issue> -f query='
     query($owner: String!, $repo: String!, $n: Int!) {
       repository(owner: $owner, name: $repo) {
         issue(number: $n) {
           closedByPullRequestsReferences(first: 20, includeClosedPrs: true) {
             nodes { headRefName }
           }
           linkedBranches(first: 20) { nodes { ref { name } } }
         }
       }
     }'
   ```

   The count is the PR nodes plus the branch nodes whose name is no PR
   node's `headRefName`.
2. When ISSUE has fewer than ten links, LINK_ISSUE is ISSUE.
3. Otherwise list ISSUE's sub-issues
   (`gh api repos/{owner}/{repo}/issues/<issue>/sub_issues --paginate`) and
   take the open link sub-issues, those titled `#<issue> の PR リンク (<k>)`.
   LINK_ISSUE is the one with the highest `<k>` when it has fewer than ten
   links (step 1).
4. When there is none, or that one is full, create the next one with `<k>` one
   above the highest (`2` for the first) and add it as a sub-issue of ISSUE.
   Write its body (below) to `<file>` first, and run the mention check on it:
   **Mention check.** Before posting, run `<mention-check> <file>`
   on each file of text to post. Post only when it exits `1` for every file: exit
   code `0` means the text contains a rejected mention, and any other code means the
   check failed. Never rewrite the text to get past the check.
   When the check fails, do not create the link sub-issue: stop and report.
   Otherwise run:

   ```bash
   gh issue create --title "#<issue> の PR リンク (<k>)" --body-file <file>
   gh api -X POST repos/{owner}/{repo}/issues/<issue>/sub_issues \
     -F sub_issue_id="$(gh api repos/{owner}/{repo}/issues/<new> --jq .id)"
   ```

   The body, in Japanese, says that the issue exists only to hold the task's
   PRs beyond the ten the parent issue can link, that the task is tracked on
   the parent issue, and that `/runpr` closes it together with the parent.
   `sub_issue_id` is the issue's numeric `id`, not its number. LINK_ISSUE is
   the new issue.

## Continuing after the handoff

A task-document command that stopped at the handoff
(`_lib/cross-check-review.md`, "The handoff stop") is run again on the same
branch after the user ran `/crosscheck` in Claude Code. `mkreq.md` step 1,
and Part A step 3 for `mkarch.md`, check the conditions below when the
branch holds a handoff mark.

**Conditions.** Go on only when every one holds; otherwise stop, as
`mkreq.md` step 1 or (for `mkarch.md`) Part A step 3 says, and report each
condition that did not hold:

- the current branch's name follows the feature branch convention
  (`_context.md`) for TASK_DIR;
- a commit of `origin/main..HEAD` holds the handoff mark (a whole line, from
  the first column, equal to `Cross-check review: handoff`);
- the branch has no PR, open or closed
  (`gh pr list --head <branch> --state all --json number` prints `[]`);
- `git status --short` is empty;
- for `/mkreq`: the requirements document that names the issue as its own
  is not on `origin/main` and is on the current branch only (a local branch
  and the `origin` branch of the same name count as one), and, when `[task]`
  was passed, it is in that task's directory;
- for `/mkarch`: `02_architecture.md` of TASK_DIR is on the current branch
  and not on `origin/main`.

Whether the `origin` branch of the same name moved past the current commit
is not a condition: `/mkarch` fetches only `origin/main`, and checking would
need a network operation no command here approves; `/mkreq`, which fetches
`origin`, could check, but does not, so the two commands keep the same
conditions. The non-force push of
Part B step 3 is refused then, and the push failure stops the PR.

**How it goes on.**

- Decide no new task number (no `numreserve` call), create no branch, ask
  no decision again, and write no document again.
- Run Part B from step 1 as written. Step 1.5's decision reads the record
  `/crosscheck` made as valid: the `Cross-check fixes:` line of its record
  commit covers its fixes.
- Pass SELF_REJECTED empty: the findings the stopped session rejected are
  not in this session.

## Part B — open the PR and hand it over

Run this after the calling command's last commit, with a clean working tree.

1. Run no local CLI review: a task-document PR runs none, and `runplan.md`
   ran it before Part B. Go on to step 1.5.

1.5. When CHECKPOINT is `run`, run the checkpoint entry (`Entry 3`) of
   `.claude/commands/_lib/cross-check-review.md` with **CROSS_CHECK** so the checkpoint
   mark is in place before CHECKS. On a branch without a cross-check record,
   its first decision reads `MISSING <merge-base>`, and its remedy runs the
   PR's cross-check partial review on the standalone path, which triages the
   worker's findings alone and records its fixes on a `Cross-check fixes:`
   line. When it stops, push nothing and stop;
   this includes a stop for the handoff ("The handoff stop"), which comes
   before the README sync below. When CHECKPOINT is `done`, run no entry
   here.

   **README sync.** Then, whatever CHECKPOINT is, run the README sync check
   once, as `.claude/commands/mktrans.md`, "When a caller runs it", says (the
   remedy's fixes may have changed `README.md`). For `translated`, commit
   `README.en.md` alone, with a message such as
   `docs: sync README.en.md with README.md`; CHECKS then
   runs on that commit, and step 3 lists the reported terms in the PR body.
   For `stopped`, stop before step 2: nothing is pushed.

2. Run CHECKS. If they fail, fix, commit, and run them again; do not go on to
   the push until they pass.
2.6. Re-check the cross-check record right before pushing: run the pre-push entry
   (`Entry 4`) of `.claude/commands/_lib/cross-check-review.md` with **CROSS_CHECK**.
   1. Run Entry 4's first stage. On `VALID`, keep the returned `D` (the
      exact commit ID passed as `<HEAD>`) and the `origin/main` commit ID
      from which the launcher was extracted, and continue to step 2.8. When it
      stops, a stop for the handoff ("The handoff stop") included, write its
      stop report in REPORT and stop: push nothing and do not open the PR.
   2. When the first stage ran a remedy (`REMEDY` = `done`), run the
      re-checks in this order:
      1. AFTER_REMEDY, if supplied (`runplan.md` redoes the high-model
         review decision); when it stops, push nothing and stop.
      2. The README sync check of step 1.5 (for `stopped`, push nothing and
         stop).
      3. Step 2's CHECKS (fix, commit, and rerun until they pass; these
         commits follow the checkpoint mark and do not invalidate the cross-check
         record).
   3. Run Entry 4's final stage. On `VALID`, keep the returned `D` and the
      `origin/main` commit ID, and continue to step 2.8. When it stops, write
      its stop report (reason, first line of the decision output, stderr on
      failure, current `HEAD`, and commits created) in REPORT and stop: push
      nothing and do not open the PR.

2.8. Decide whether the PR needs a manual PR review before the human review,
   and record the decision in a commit.
   1. Follow `_lib/pr-review-request.md`, "The decision", with COMMAND and
      TASK_DIR of CROSS_CHECK, the `D` step 2.6 returned, and this run's
      `<command-run>`. Keep its result, its cause, and the decision record
      line. When it stops, push nothing, open no PR, and stop with its
      report.
   2. Write a message file in the scratchpad: a subject line that starts with
      no record line prefix (such as
      `chore: record the manual PR review decision`), and in the body the
      decision record line, byte for byte as the tool printed it.

      **Mention check.** Before the commit, run `<mention-check> <file>` on
      the message file. Commit only when it exits `1`: exit code `0` means the
      text contains a rejected mention, and any other code means the check
      failed. Never rewrite the text to get past the check.
      When the check does not pass, push nothing and stop.
   3. Confirm `git rev-parse HEAD` equals `D`, run
      `git commit --allow-empty -F <file>`, and let `R` be the commit ID
      `git rev-parse HEAD` then prints.
   4. Confirm that `R` has exactly one parent and it is `D`
      (`git --no-replace-objects rev-list --parents -n 1 <R>` prints `R` and
      `D` alone), and that both have the same tree
      (`git --no-replace-objects rev-parse '<R>^{tree}' '<D>^{tree}'` prints
      one ID twice). Then `R` takes the place of `D` for the rest of Part B.
      `R` changes no file, so neither CHECKS nor step 2.6 runs again.

   When a confirmation or a command of this step fails, push nothing, open no
   PR, and stop with the report `_lib/pr-review-request.md`, "Reports", gives.

3. Push and create the PR for the current branch. Ignore the calling command's
   `$ARGUMENTS` here (it is a task or an issue, not a PR or a branch). Let
   `<D>` be the commit ID `R` step 2.8 made; for a caller that writes a
   PR body from this step without running steps 2.6 and 2.8 (such as `runpr.md`
   step 4's return to the full process), `<D>` is `HEAD`. Read the branch's commit
   messages and diffs for the body from `origin/main..<D>` and
   `origin/main...<D>`, not `HEAD`. First
   write the title and the body to files, as below, read the issue labels,
   and run the mention check on both files:
   **Mention check.** Before posting, run `<mention-check> <file>`
   on each file of text to post. Post only when it exits `1` for every file: exit
   code `0` means the text contains a rejected mention, and any other code means the
   check failed. Never rewrite the text to get past the check.
   When the check fails, do not create the PR: stop and report.

   Right before pushing, confirm `git rev-parse HEAD` equals `<D>`:
   - When step 2.8 ran in this run and `HEAD` differs from `<D>` (its `R`),
     push nothing, open no PR, and stop: the decision did not see the commits
     after `R`. Report `R`, the current `HEAD`, and the commits between them,
     as `_lib/pr-review-request.md`, "Reports", says. The next item is not for
     this case.
   - When step 2.8 did not run and `HEAD` differs from `<D>`, do not push.
     Run step 2's CHECKS, then
     run "The validity decision" of `_lib/cross-check-review.md` once
     (`<ENTRY>` = `checkpoint`, `<HEAD>` = `git rev-parse HEAD`, `<SIDE>` =
     the side of CROSS_CHECK's COMMAND by "The PR kind", no remedy).
     When it prints `VALID`, set `<D>` to that `<HEAD>` (and keep the new
     `origin/main` commit ID), rewrite the title and body files from the new
     `<D>`, re-run the mention check and the label read, and confirm
     `git rev-parse HEAD` equals `<D>` once more. When that decision is not
     `VALID` (or fails), or when `HEAD` differs from `<D>` a second time,
     push nothing, do not open the PR, and stop and report the stop reason,
     the first line of the decision output, stderr on failure, the current
     `HEAD`, the commits created, and the commits between `<D>` and `HEAD`.
   - When `HEAD` equals `<D>`, run
     `git push origin <D>:refs/heads/<current-branch>`. When it fails (a
     refused non-force push included), run no `gh pr create`: stop and
     report the push's error and `<D>`; when git reports a refused push,
     add that the `origin` branch may have moved past the local one, for the
     user to reconcile them before running the command again. Otherwise run
     `gh pr create --base main --head <current-branch> --title "$(cat "<title-file>")" --body-file <file> --assignee @me <label-flags>`,
     and then `git branch --set-upstream-to=origin/<current-branch>`. When
     `git branch --set-upstream-to` fails, report the PR URL and `<D>` and
     stop without running AFTER_CREATE.

   Write the title and the body to files in the scratchpad with the `file-io`
   and `scratchpad` operations of `_lib/harness.md` (`_context.md`, "Passing a
   title to `gh`"). `--assignee @me` assigns the PR
   to the GitHub user `gh` is authenticated as, the user who runs the command.
   `<label-flags>` carries over the labels of the task's issue (ISSUE, or the
   `対応 issue` Part A read; not LINK_ISSUE, a link sub-issue): read them with
   `gh issue view <issue> --json labels --jq '.labels[].name'` and pass one
   `--label '"<name>"'` per line printed. `gh` reads the value as CSV and
   splits it at commas, so the name is one CSV field in double quotes (write
   each `"` in a name as `""`), and the whole value is in single quotes so the
   shell expands nothing in it (write each `'` as `'\''`). With no issue or no
   label, it is empty. Do not pause for the user to
   adjust the title or body; the reviewer can edit them on GitHub. The title is
   PR_TEXT's and follows `_context.md`, "PR title and squash subject". The title
   and the body use the terms of the translation glossary, as `_context.md`,
   "Translation glossary", says. The body is in Japanese (`CLAUDE.md`,
   "Language"):
   - summarizes the change;
   - lists the decisions made with the reviewer during this run, if any;
   - names the points the reviewer should check (for `runplan.md`, the
     `レビュー観点`), including every `unclear` or `deferred` finding of the
     local CLI reviews, including earlier records: this run's SUMMARY, and the finding
     lines earlier sessions recorded in commit messages on the branch
     (`git log origin/main..<D>`; the `CodeRabbit local review:` lines, read as
     `_lib/local-cli-review.md`,
     "Reading the record lines", says; a `not run` line is not a finding),
     and every `unclear` or `deferred` cross-check finding (its
     `Cross-check finding:` line, or a legacy `Fable finding:` line, read as `_lib/cross-check-review.md`, "Reading the record lines", says).
     Describe a cross-check finding only by its location and
     your own summary, as the record line does, never with the
     cross-check worker's text;
   - by the PR kind, which CROSS_CHECK's COMMAND declares (a call without
     COMMAND is a mistake in the procedure: stop before writing the body),
     names what no review saw. Run each mode below through the decision tool
     built from `origin/main`'s launcher (`_lib/decide-tool.md`), writing the
     launcher to a new scratchpad file outside the work tree and using the
     full commit ID from the first command, with `<HEAD>` = `<D>`. When a
     third command exits `3` (a build failure), stop while writing the body:
     push nothing and create no PR, and report as `_lib/decide-tool.md`, "A
     build failure", says.
     - **COMMAND `runplan`** (a plan PR): name the commits of this PR that
       the local CLI did not review, if any, by the `unreviewed` mode of
       `review-records`, with `<PLAN>` = `TASK_DIR`'s
       `03_implementation_plan.md` (repository-relative, even when the plan
       does not exist yet):

       ```bash
       git rev-parse --verify 'refs/remotes/origin/main^{commit}'
       git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
       bash <launcher> --run <command-run> <origin-main-commit> review-records unreviewed <HEAD> <PLAN>
       ```

       On exit `0` with `ALL` alone, no commit is unreviewed. On exit `0`
       with `PARTIAL <n>` followed by exactly `<n>` lines each of the form
       `<12-hex-id> <subject>`, list those commits. On any other outcome
       (command failure, a non-zero exit other than `3`, unexpected first
       line, mismatched line count, or a line of another form), list every
       commit of `origin/main..<D>` and state that the unreviewed list could
       not be determined.
     - **Any other COMMAND** (a task-document PR): state that a
       task-document PR runs no local CLI review. Then list the commits that
       fixed the findings of the cross-check partial review before the PR
       opened, by the `cross-check-fixes` mode:

       ```bash
       git rev-parse --verify 'refs/remotes/origin/main^{commit}'
       git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
       bash <launcher> --run <command-run> <origin-main-commit> review-records cross-check-fixes <HEAD>
       ```

       `NONE` alone lists none; `LIST <n>` followed by exactly `<n>` lines of
       the form `<12-hex-id> <subject>` lists those. On any other outcome
       but exit `3`, list every commit of `origin/main..<D>`. This list
       names fixes; it does not say which review saw them. Which commits no
       review saw is decided by the `coverage` mode, with `<PLAN>` the empty
       argument `''` and `<SIDE>` the side of COMMAND's row of "The PR
       kind":

       ```bash
       git rev-parse --verify 'refs/remotes/origin/main^{commit}'
       git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
       bash <launcher> --run <command-run> <origin-main-commit> review-records coverage none <HEAD> <PLAN> <SIDE>
       ```

       On exit `0` with `ALL` alone, name none. On exit `0` with
       `PARTIAL <n>` and exactly `<n>` lines of the form
       `<12-hex-id> <subject>`, name those commits as seen by no review. On
       any other outcome but exit `3`, list every commit of
       `origin/main..<D>`, as the `runplan` branch above does, and state
       that which commits no review saw could not be determined. Add one sentence:
       the commits after the checkpoint mark (CHECKS fixes, the README sync,
       and the fixes of step 2.6's re-checks) — those `coverage` listed, or
       all of them when it failed — are seen by no review until the merge
       gate of `/runpr`;
   - for `runplan.md`, gives PR_TEXT's high-model review result: whether the
     high-model review ran, and with what result, or which condition kept it from
     running;
   - carries the cross-check partial review section, written from the
     cross-check lines (the `Cross-check` lines and the legacy `Fable` lines)
     of `git --no-replace-objects log --reverse origin/main..<D>`, read as
     `_lib/cross-check-review.md`, "Reading the record lines", says (the
     seen-range lines do not go into the body):
     - the heading `## クロスチェックの部分レビュー`, and under it, first one line for
       the pre-push validity check:
       `push の直前の判定: VALID（判定のツール: origin/main <12-hex>、D: <12-hex>、役割: <role>）`
       (using the `origin/main` commit ID from which step 2.6 extracted the
       launcher and the `D` step 2.6 returned, not the `R` of step 2.8, each
       cut to 12 hex characters, and `<role>` = the
       side passed to the validity decision that returned that `D`, written
       with the translation glossary's terms: `` 重い側（`cross-check`） `` for
       `heavy`, `` 軽い側（`cross-check-light`） `` for `light`, or `なし` when a
       procedure passed none), or
       `push の直前の判定: なし` when step 2.6 did not run (such as `runpr.md`
       step 4's return);
     - then, for each cross-check record, whether it ran (`run`, or `not run` with
       its reason) and its range; the places put in scope with their criteria
       and the places left out with their reasons; the number of fixed
       findings; each rejected finding with its reason; and the `deferred`
       and `unclear` findings, each by its location and your own summary;
     - after it, `<details><summary>クロスチェックの行</summary>`, holding a
       `text` code block with the lines "Reading the record lines" reads as
       a cross-check record and as its scope and finding lines (legacy lines
       included; not the marks nor the `Cross-check fixes:` and
       `Merge gate fixes:` lines), oldest commit first, exactly as
       written in the commit messages, and `</details>`. A later script
       reads this block from the merged PR's body;
     - when the body would exceed GitHub's limit (65,536 characters),
       leave the `Cross-check scope:` and legacy `Fable scope:` lines out of
       the code block and say so, and
       that they are in the branch's commits; when it would exceed the
       limit still, leave the code block out and say so;
     - with no cross-check record on the branch, write `記録なし` under the
       pre-push validity check line;
   - carries the merge check section when
     `git --no-replace-objects log --reverse origin/main..<D>` holds any
     merge check record (`Merge check: run` or `Merge check: not run`, read
     as `_lib/cross-check-review.md`, "Reading the record lines", says): the
     heading `## merge の後の確認`, and under it, for each record, whether it
     ran (`run`, or `not run` with its reason), the named merge commit (cut
     to 12 hex characters), the range entries with their criteria
     (`Merge check scope:`), the count of fixed findings, and each rejected,
     `deferred`, and `unclear` finding by its location and your own summary
     (never copying the worker's text). Omit this section when there is no
     merge check record, and add no `<details>` block of raw lines;
   - lists the terms the README sync (step 1.5) reported as
     missing from the translation glossary, if any;
   - when `git log origin/main..<D>` has correction lines (read from the
     commits, not from what this session remembers), carries the correction
     paragraph written from them, and when the branch's change-history lines
     (`git diff origin/main...<D>`) record a `draft` revert or a session
     re-approval, names those decision changes; both as
     `docs/dev/conventions/requirements_process.md`, "Recording in the PR
     description", says. The correction paragraph is in the body file the
     mention check reads;
   - contains `Refs #<issue>` for the issue the requirements document names
     as its own (`対応 issue`), never a closing keyword (`Closes`, `Fixes`,
     `Resolves`): the issue stays open until the task is implemented. The
     Development link comes from the branch (Part A step 4), not from the
     body. A task whose requirements name no issue gets no such line;
   - only when step 2.8 ran in this run, ends with the section
     `_lib/pr-review-request.md`, "The decision section", gives, as the last
     section of the body.
4. Run AFTER_CREATE, if supplied. Before running it (before it makes its
   commit or runs `git push`), confirm `git rev-parse HEAD` still equals
   `<D>`; when it differs, stop and report the PR URL, `<D>`, and the
   current `HEAD` without committing or pushing.
4.5. When step 2.8 ran in this run, follow `_lib/pr-review-request.md`, "After
   the PR opens", with the result step 2.8 kept: for (A) it requests the manual
   PR review, waits for it, and processes its threads; for (B) it asks the
   human first; for (C) it does nothing. Go on to step 5 when it ends without
   a stop, a hand-over included. When it stops, do not run steps 5 and 6: give
   its stop report in REPORT, ping the human reviewer with the PR URL and that
   report's reason and next action, and stop.
5. Ping the human reviewer (`_context.md`, "Reviewer ping") in Japanese with the
   PR URL and the next action: review the PR, then run `/runpr <PR>`. If the ping tool is
   unavailable or the ping is not sent, the report in step 6 carries the same
   message.
6. In REPORT, give the PR URL, the review results, the result of step 2.8 with
   its reason, what step 4.5 did (`_lib/pr-review-request.md`, "Reports"), and
   the same next action. Then stop: do not wait for the human's review, request
   no other PR review, and do not merge.
