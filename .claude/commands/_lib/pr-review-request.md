---
description: "Internal: shared manual PR review before the human review, for the commands that open a task PR (not a command)"
---

# Shared pattern: the manual PR review before the human review

A command that opens a task PR (`mkreq.md`, `mkarch.md`, `mkplan.md`,
`runplan.md`) decides whether its change needs a manual CodeRabbit PR review
before a human reviews the PR. The decision has one of three results:

- **(A)** request the review, wait for it, and process its threads, without
  asking the human;
- **(B)** ask the human whether to request it;
- **(C)** do not request it.

`_lib/task-pr-handoff.md`, Part B, is the only caller. It runs "The decision"
in its step 2.8 (before the push), writes "The decision section" into the PR
body in its step 3, and runs "After the PR opens" in its step 4.5. Everything
here runs in the calling command's own session, but for the agents it names.

This file reads the PR's state, waits, and processes threads by the rules of
`runpr.md` and `fixpr.md`. It names those rules and does not copy them; where
it gives another next step, it says so. The harness-specific operations it
names (`pinned-worker`, `select-question`, `scratchpad`, `file-io`,
`shell-run`) are in `_lib/harness.md`. `<mention-check>` is defined on
`_context.md`'s "Rejected mentions" row. Never write a rejected mention or a
reviewer's login into a command's own text.

## Inputs the caller must supply

- **COMMAND** and **TASK_DIR** — those of Part B's CROSS_CHECK. COMMAND's row
  of `_lib/cross-check-review.md`, "The PR kind", gives the side.
- **D** — for the decision, the commit ID step 2.6 of Part B returned.
- **`<command-run>`** — the run identifier of the calling command
  (`_lib/decide-tool.md`, "The run identifier").
- **`<number>`** — after the PR opens, its number, and its URL.
- **REPORT** — where the calling command gives its final report.

## The decision

The decision never depends on what kind of document or code the PR holds: it
comes from the escalation worker's reply and from which commits a review saw.
The table that turns them into a result is in the decision tool
(`review-records request-decision`), not here: never apply it yourself.

1. **The procedure and the criteria from `origin/main`.** Resolve the commit
   and write that commit's escalation file into the scratchpad, outside the
   work tree:

   ```bash
   git rev-parse --verify 'refs/remotes/origin/main^{commit}'
   git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/pr-review-escalation.md > <escalation-file>
   ```

   Read `<escalation-file>` and follow its "Procedure", and give the worker its
   criteria and its prompt, never the work tree's copy: a PR that loosens the
   criteria must not be judged by them. When a line fails, stop.
2. **The worker.** Run steps 1 to 3 of that "Procedure" with no PR,
   LAST_REVIEWED = `none`, HEAD = `D`, and FINDINGS = `none`, and ask its step
   3 for the worker's reply as it came and the launch result (`ran` or
   `not-run`) in place of the decision. The state check before the launch and
   at every exit is part of it. When the step 3 of that version has no words
   for returning the reply and the launch result, launch no worker: the launch
   result is `not-run`.
3. **A stop of the worker.** When the state check finds a difference or a call
   of it fails, or an unauthorized helper worker is found, use no reply: stop,
   and report the parts that differ.
4. **The arguments.** Declare them from the launch result, never from the
   wording of a reason:

   | Argument | When the worker ran and replied | When it did not run |
   |---|---|---|
   | `<WORKER>` | `ran` | `not-run`: this context cannot launch it (OpenCode among them), the `high` model is missing or out of quota, the model check failed, the launch failed twice, or the timer ended first |
   | `<REPLY>` | the path of a new scratchpad file that holds the reply as it came, without the first-line model declaration the adapter asks for | the empty argument `''` |
   | `<MODEL>` | the model ID `pinned-worker` verified | `none` |

   `<HEAD>` is `D`; `<PLAN>` is TASK_DIR's `03_implementation_plan.md` for
   COMMAND `runplan` and the empty argument `''` for the others; `<SIDE>` is
   the side of COMMAND. Write the reply to the file whatever its form is: the
   tool checks the form. Do not repair it, and do not judge it.
5. **The tool.** Run once, through `origin/main`'s launcher, as
   `_lib/decide-tool.md` says, but from the pinned commit:

   ```bash
   git --no-replace-objects show <pinned-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>
   bash <launcher> --run <command-run> <pinned-commit> review-records request-decision <WORKER> <REPLY> <MODEL> <HEAD> <PLAN> <SIDE>
   ```

   `<pinned-commit>` is the commit item 1 printed. Never resolve the ref again
   here: the worker ran in between and could have moved it. When that commit
   is no longer in this session's context word for word, stop.

   On exit `0`, standard output has exactly two lines:
   - line 1, `<result> <cause>`: the result is `A`, `B`, or `C`; keep both
     values as they are;
   - line 2, the decision record line, starting `Manual PR review decision: `.
     Its form is in the tool's contract (the comment at the top of
     `internal/decide/review_records.go`). Step 2.8 of Part B writes it into
     the commit it makes, byte for byte.
6. **A failure of the tool.** Exit `3` stops as `_lib/decide-tool.md`, "A build
   failure", says. Any other exit status but `0`, an output of another form,
   and a failure of the write-out line stop too. There is no safe-side
   result to go on with.

Every stop of this section stops the calling command before the push: push
nothing, open no PR, and report as "Reports" says.

**The latest decision line.** A run of `/runplan` that stopped between step
2.8 and the opening of the PR leaves its decision line on the branch, and the
next run adds another. The latest line is the last one on the branch, and its
`<END12>` is the parent of the commit that holds it; read no earlier one. No
procedure reads these lines yet.

## The decision section

Part B's step 3 puts this section last in the PR body, only in a run whose
step 2.8 ran. Its heading is exactly this line:
`## 手動の PR レビューの要否の判定`

Under it, in Japanese:

- the result ((A), (B), or (C)) and what it means;
- the reason: the worker's decision, the criteria that applied, and the gist
  of its reason, in your own words, never copied; whether every commit of the
  range is known to be seen by a review, when the tool counted them (the cause
  `seen` or `unseen`);
- for (B), its cause. When the cause is `malformed` or `not-run`, give the
  cause alone and summarize nothing of the reply.

The section ends where the next heading starts. The body it is in goes through
step 3's mention check.

## After the PR opens

Part B runs this in its step 4.5, after AFTER_CREATE, by the result of the
decision:

- **(A)**: go on from "The checks before the request".
- **(B)**: go to "The question of (B)".
- **(C)**: do nothing more. Make no outcome commit and append nothing: the
  decision section says it all.

One run posts at most one request, never a second one after fixes, and never a
request to Sourcery AI.

## The question of (B)

Ask one question with `select-question`, with two options, 「頼む」 and
「頼まない」, and no recommended mark. Before the question, show in your own
words why the result is (B) (the cause) and, unless the cause is `malformed`
or `not-run`, the criteria and the gist of the reason the worker gave.

- 「頼む」: go on from "The checks before the request". The answer is
  `request`.
- 「頼まない」: the outcome is `not-requested` and the answer is `decline`.
  Hand over, as "Handing over" says.
- Any other answer matches neither: ask again.

## The checks before the request

1. **The values.** Read the "PR reviewers" values and the rejected mentions
   from `origin/main`'s `_context.md`, never the work tree's, as `fixpr.md`
   Phase 0, items 2 and 3, says; the PR may change the work tree's copy. The
   placeholders are those `runpr.md` expands at its top. `<post-request>` is
   the `Post request` value of the CodeRabbit row. `<review>` and
   `<review-request>` stand for the CodeRabbit row only; `<observed-bot>` and
   `<accepted-request>` for every row. `<approved-urls>` starts empty and is
   kept as `runpr.md` says (its list of the values a `wait` call takes).
2. **The read.** Run one call:

   ```bash
   fixprguard pr-state --protocol 13 --read head --read interaction-limits --read mentions --read review-state --observed-bot <observed-bot> --request "<accepted-request>" --review <review> --review-request "<review-request>" <number>
   ```

   Read the call as `runpr.md`, "Reading `pr-state`", says, and its items in
   this order, each by the rules `/runpr` reads it by:
   - `head`: `runpr.md` step 1. When the PR's head is not a branch of this
     repository (a fork's PR), stop without posting, and say in the report and
     in the PR description that no review was requested because it is a fork's
     PR.
   - `interaction-limits`: the table of `runpr.md` step 1; on `expiring`, put
     its warning in the report.
   - `mentions`: `runpr.md` step 3, "Mentions by other accounts". When the user
     answers to continue past a mention, add its `url` to `<approved-urls>`.
   - `review-state`: `runpr.md` step 4, the read before a manual PR review is
     requested (its retry of `call-failed` included).
   - `headMatch`: the table of "Reading `pr-state`".

   A retry repeats this whole call. Every result at which `/runpr` stops,
   `indeterminate` and `unreadable` of `review-state` included, stops here too,
   without posting.
3. **The head.** The `base` of `headMatch` must equal `git rev-parse HEAD`.
   GitHub may not show the push of AFTER_CREATE yet, so when they differ, wait
   about one minute and run item 2 once more, from its start. When they still
   differ, stop without posting: the review would be of a head this session
   does not have.

This read must be the last thing before the post. When the user answered a
question about a mention, run item 2 once more after the answer.

## Posting the request

By the CodeRabbit row's `state`:

- `waiting`: post nothing. A request is already in progress; wait for that one.
- `none`, `completed`, `rate-limited`, `skipped`, `unrecognized`, or
  `timed-out`: post one request comment, whose body is the `Post request`
  value alone:

  ```bash
  gh pr comment <number> --body "<post-request>"
  ```

  Keep the URL it prints, and the digits after `#issuecomment-` at its end as
  `<posted-id>`. When it exits `0` and its output has no such URL, stop. When
  it fails, the outcome is `post-failed`: hand over.

This body is the one text this file posts without `<mention-check>`: it is a
mention, and it comes from `origin/main`'s `_context.md`. Besides `runpr.md`
step 4, only this section may post it.

## The wait

Wait with `wait --for chosen-review`, as `runpr.md` step 4 does after its
request: start it with the first line and go on with the second. When this run
posted a request:

```bash
fixprguard wait --protocol 13 --for chosen-review --start --observed-bot <observed-bot> --request "<accepted-request>" --review <review> --review-request "<review-request>" --approved-urls "<approved-urls>" --posted-request <posted-id> <number>
fixprguard wait --protocol 13 --for chosen-review --resume <resume> --observed-bot <observed-bot> --request "<accepted-request>" --review <review> --review-request "<review-request>" --approved-urls "<approved-urls>" --posted-request <posted-id> <number>
```

When it posted none (the `state` was `waiting`):

```bash
fixprguard wait --protocol 13 --for chosen-review --start --observed-bot <observed-bot> --request "<accepted-request>" --review <review> --review-request "<review-request>" --approved-urls "<approved-urls>" <number>
fixprguard wait --protocol 13 --for chosen-review --resume <resume> --observed-bot <observed-bot> --request "<accepted-request>" --review <review> --review-request "<review-request>" --approved-urls "<approved-urls>" <number>
```

Read each call as `runpr.md`, "Reading `wait`", says (the time limit, the
output's shape, `call-limit`, start and continuation, "After `mention`"), but
take the next step from the table of "Stop or hand over", not from the tables
of `runpr.md`.

Call it in the foreground, again and again, without ending your response
between the calls: the `chief` tool then shows this pane as working.

## After the review completes

### Whether the checking procedures are unchanged

This session follows the work tree's procedures. A PR that changes them must
not have its untrusted threads processed by text no human has read. Before
anything reads a thread, compare the PR's head with its merge-base:

```bash
git --no-replace-objects merge-base <origin-main-commit> HEAD
git --no-replace-objects diff-tree -r --no-renames --name-only <merge-base> <PR-HEAD>
```

`<origin-main-commit>` is the commit item 1 of "The decision" printed: never
resolve the ref again, because a worker that ran since could have moved it.
`<PR-HEAD>` is the commit ID `git rev-parse HEAD` prints. The check passes only
when `<origin-main-commit>` is still in this session's context word for word,
both commands succeed, the merge-base is not `<PR-HEAD>`, and none of these is among the paths printed.
Compare without letter case, and read a path git quotes by what is inside its
quotes:

- any file under `.claude/`: the command definitions, which the processing
  follows, and the harness's settings;
- `docs/dev/conventions/requirements_process.md` and
  `docs/dev/conventions/adr.md`, which decide the changes a fix must not make
  without the human;
- `docs/dev/guides/fixprguard_guide.md`;
- an instruction file in any directory, the top-level `CLAUDE.md` and
  `AGENTS.md` included: a file with a name the guide's chapter 6 lists as an
  instruction file (`claude.md`, `agents.md`, `claude.local.md`, `agent.md`,
  `gemini.md`, or `agents.override.md`).

A file the PR adds, changes, or deletes is printed alike, and so is a changed
file mode. When the check does not pass, start neither `/fixpr` nor the local
CLI review: the outcome is `not-processed`, with that reason. Hand over.

### The threads

Record `<pre-fix-head>` = `git rev-parse HEAD`. Then run
`.claude/commands/fixpr.md` for `<number>`, and start that run with this
instruction, which gives it the creating-command declaration (`fixpr.md`, "The
creating-command declaration") for that one run:

> This run of `fixpr.md` has the creating-command declaration: step 4.5 of
> `_lib/task-pr-handoff.md`, Part B, starts it.

Name no thread in it: never name an untrusted thread and never override an
exclusion. Those are choices the human makes in `/runpr`. `/fixpr` chooses the
model that fixes, and says whether it can be launched.

- It ended because its agents could not be launched, or an agent could not be
  launched later and no change is left in the work tree: the outcome is
  `not-processed`, with its reason. Hand over.
- It finished its round, or it ended in its Phase 1 with nothing to process
  (`processCount` `0`): the outcome is `completed`. Unresolved threads it
  left (`deferred`, untrusted, and the like) do not change that; the report
  lists them.
- Any other end is a stop ("Stop or hand over").

When the outcome is `completed`, go on in this order: the local CLI review of
the fixes, the outcome commit, and the appended paragraphs, each only when its
section says so; then go on with Part B (its steps 5 and 6).

### The local CLI review of the fixes

Only for COMMAND `runplan`, and only when `/fixpr` made a fix commit
(`git rev-parse HEAD` is no longer `<pre-fix-head>`). A task-document PR runs
none.

Take the baseline first, as step 1 of "The outcome commit" says. Then follow
`_lib/local-cli-review.md`, once, with:

- **BASE** = the commit `/fixpr`'s `begin` took its baseline at, the head
  before its fixes (`<pre-fix-head>`);
- **SCOPE** = the fixes of the manual PR review; **SUMMARY** = REPORT;
- **RECORD** = `return`: the outcome commit carries its record lines;
- **FIXER** = the launch form `/fixpr` gave in its Final report ("Launch
  form"). That agent triages and edits files only. This session runs every
  command, and triages and fixes nothing itself;
- **ROOT** and **BEGIN_HEAD** = those of the baseline;
- **GUARD** = this call:

  ```bash
  fixprguard review-check --protocol 13 --baseline <baseline>
  ```

Its fix commits stay local until the outcome commit is pushed with them. When
one of them has a correction line, "The appended paragraphs" says how it
reaches the PR description.

## Stop or hand over

Read this table from the top and take the first row that matches. A situation
no row names is a stop.

| Situation | Then |
|---|---|
| A check before the request gave a result at which `/runpr` stops, or the heads differ after the second read | Stop, without posting |
| `gh pr comment` failed | Hand over: `post-failed` |
| `finished`, the CodeRabbit row is `completed` | "After the review completes" |
| `finished`, the row is `rate-limited`, `skipped`, `timed-out`, or `unrecognized` | Hand over, with that word as the outcome |
| `finished`, the row has another state | Stop |
| `mention` | As `runpr.md`, "After `mention`", says; stop when the user does not answer to continue. The `finished` condition and the `review-state` stop results it applies are those of the `mention` and `stop-result` rows of `runpr.md`'s `wait --for chosen-review` table: a state other than `waiting` is not enough when this run posted the request, whose ID must match too. Where it says to take the next step of the `finished` row, take it from this table |
| `stop-result` | Stop |
| `request-replaced` | Stop |
| `call-limit` | Call again as a continuation |
| `wait-limit`, `limit` `call-failed` | Hand over: `call-failed` |
| `wait-limit`, `limit` `request-absent` | Hand over: `request-absent` |
| `wait-limit`, another `limit` | Stop |
| A `wait` call failed (its time limit, its output's shape, a `returned` that is not in this table) | Stop |
| `/fixpr` stopped: a stop of the guard tool, no certainty about the declaration, a failed push, or any other end "The threads" does not name | Stop |
| `_lib/local-cli-review.md` stopped | Stop |
| `review-begin`, `review-check`, or `review-push` stopped | Stop, but while handing over, as "A failure while handing over" says |

**No git after a guard stop.** After `review-begin`, `review-check`, or
`review-push` stops, or `/fixpr` or `_lib/local-cli-review.md` stops on the
guard tool, run no further git, while handing over too: the configuration or
the hooks may have been changed. Record each commit ID when the commit is made
or pushed, list the commits in the report from those IDs alone, and say what
is not known. `fixprguard append-pr`
is still run: it writes only the paragraph, and a paragraph it could not write
goes in the report.

### Handing over

The PR goes to the human as it is: no request again, no change to (B), and no
thread processed from here on. Make the outcome commit, append the outcome
paragraph, and go on with Part B (its steps 5 and 6). Say in the paragraph and
in the report:

- that the review did not complete, or that its threads were not processed, or
  that it was not requested, and the outcome's kind and reason;
- the request comment's URL, when one was posted;
- for `not-processed`, that `/runpr` processes the unresolved threads; for
  every other outcome, that the human can request the review in the merge
  question of `/runpr`;
- for `call-failed`, `limitItem` and `limitProfile`; when `limitItem` is
  `mentions`, that the mentions by other accounts could not be checked for
  about fifteen minutes;
- for `post-failed`, that the comment may have reached GitHub all the same,
  and `/runpr` then sees that request as `waiting` or `completed`.

**A failure while handing over.** When `review-begin`, `review-check`, or
`review-push` stops while handing over, keep handing over: say in the report
and in the outcome paragraph that the outcome record could not be written, and
list a commit left only in the local branch.

### Stopping

Make no outcome commit. Append what is known by then to the PR description,
and give the stop report of "Reports". Do not run steps 5 and 6 of Part B.

### A failure of the append

When `fixprguard append-pr` fails (`current-body-mention` included), or the
mention check does not pass, say so in the report with the text that was not
appended. It changes neither the result nor whether to stop or to hand over.

## The outcome record line

One line, at the first column, in this form:

```text
Manual PR review outcome: <outcome> (answer: <answer>)
```

- `<outcome>` is one of `completed`, `not-processed`, `rate-limited`,
  `skipped`, `timed-out`, `unrecognized`, `call-failed`, `request-absent`,
  `post-failed`, and `not-requested`. `not-processed`: the review completed,
  but its threads were not processed.
- `<answer>` is the human's answer in (B), `request` or `decline`, and `none`
  in (A).

Write it from these fixed values only. A run writes at most one. No procedure
reads it yet. Like the other record lines, it is written by the session under
review, so a well-formed false line is an accepted risk.

## The outcome commit

Make it when the outcome is `completed` and the run made fix commits, and
whenever the run hands over (`not-processed`, a request that did not complete,
`post-failed`, or `not-requested`). Make none for (C), none on a stop, and none
when the review completed and no fix commit was made: a commit would move the
head past the review's completion for nothing.

1. **The baseline.** Unless the local CLI review of the fixes already took it,
   run, from the worktree root, as a call of its own:

   ```bash
   fixprguard review-begin --protocol 13 <number>
   ```

   Keep its `baseline` as `<baseline>` and its `head` as BEGIN_HEAD, and keep
   ROOT, the worktree root, as `pwd` prints it. Take one baseline in a run.
2. **The message.** Write it to a file in the scratchpad: a subject line that
   starts with no record line prefix (such as
   `chore: record the manual PR review outcome`), then the outcome record line,
   then the record lines the local CLI review returned, if it ran, each on its
   own line.

   **Mention check.** Before the commit, run `<mention-check> <file>` on the
   message file. Commit only when it exits `1`: exit code `0` means the text
   contains a rejected mention, and any other code means the check failed. Never
   rewrite the text to get past the check.
   When the check does not pass and the message holds lines the local CLI
   review returned, remove from them what `_lib/local-cli-review.md` step 7,
   "Mention check", removes with FIXER, list each removed text in the report as
   not recorded, and run the check once more. Removing them is not rewriting
   the text to get past the check. When it still does not pass, make
   no commit, and go on as when `review-check` stops.
3. **The commit.** Run the check from ROOT, and only when it exits `0`, commit:

   ```bash
   fixprguard review-check --protocol 13 --baseline <baseline>
   git commit --allow-empty -F <file>
   ```

4. **The push.** Run, from ROOT:

   ```bash
   fixprguard review-push --protocol 13 --baseline <baseline>
   ```

   It pushes the fix commits of the local CLI review too. Push in no other way.

## The appended paragraphs

After the PR opened, its description is changed only by appending. Never read
the current description, look for a section in it, or rewrite it.

Append, each in a call of its own and in this order:

1. when a fix commit of the local CLI review has correction lines and is
   pushed, the correction paragraph written from them, in the form of
   `docs/dev/conventions/requirements_process.md`, "Recording in the PR
   description", with `手動の PR レビューの依頼` as `<書いた手順>` (`/fixpr`
   appends the paragraph of its own fixes itself);
2. the outcome paragraph, in Japanese, starting with today's date in this
   form:

   ```text
   **手動の PR レビューの依頼の結果（YYYY-MM-DD）**
   ```

   It gives the outcome (completed, threads not processed, the kind of a
   request that did not complete, or not requested), the human's answer in
   (B), the request comment's URL, how many threads were processed, and, when
   none was, why. On a stop it gives what is known by then. It holds no text of
   a review or of a thread, and no `@` or `<`, which the tool refuses.

**Mention check.** Before posting, run `<mention-check> <file>` on each file of
text to post. Post only when it exits `1` for every file: exit code `0` means
the text contains a rejected mention, and any other code means the check
failed. Never rewrite the text to get past the check.
When the check does not pass, append nothing, and go on as "A failure of the
append" says.

```bash
fixprguard append-pr --protocol 13 --body-file <paragraph-file> <number>
```

## Reports

Write every report from the members `fixprguard` returned and from the Final
report of `/fixpr` only. Never copy a review's or a thread's text, a CheckRun
`title`, or a `details_url`.

**After a completed review.** Give in REPORT:

- the review's URL (`response.url` of the CodeRabbit row's `review-state` in
  the last `wait`);
- the number of threads processed and how each was handled, the fix commits,
  and the threads still unresolved;
- the result of the local CLI review of the fixes, when it ran;
- that the review's own body may hold findings, or a notice of files it did
  not review, which no step here read.

**A stop or a hand-over.**

| Situation | What the report gives | Push and PR |
|---|---|---|
| The decision stopped, or step 2.8 could not confirm its commit | The reason, the parts that differ, `D`, and the current `HEAD` | Nothing pushed, no PR |
| `HEAD` is no longer the decision commit right before the push (step 3 of Part B) | The decision commit, the current `HEAD`, and the commits between them | Nothing pushed, no PR |
| A stop after the PR opened | The reason, the PR's URL, the request comment's URL when one was posted, the commits pushed and, apart from them, the commits only in the local branch, and the records not written | The PR stays as it is |
| A hand-over | What "Handing over" lists | The PR is open |

- **Before the PR opened**, the next action is to remove the cause. `/runplan`
  can then be run again, and its step 2.8 decides again over the new range.
  `/mkreq`, `/mkarch`, and `/mkplan` cannot: Part A stops on a branch that has
  commits and no PR. Say so, and leave the branch to the human.
- **After it opened**, never run the calling command again. The next action is
  to remove the cause, review the PR, and run `/runpr <PR>`, which waits for a
  request still `waiting` and handles the unresolved threads. When commits are
  left only in the local branch, or changes in the work tree, point to
  `docs/dev/guides/fixprguard_guide.md`, chapter 8, for the recovery.
