---
description: "Internal: whether to recommend a manual PR review in runpr's merge question (not a command)"
---

# Shared pattern: PR review escalation

Neither reviewer runs an automatic PR review in this workflow: CodeRabbit's
are turned off (`.coderabbit.yaml`), and Sourcery AI's are kept off by its
review label allowlist. A manual PR review (CodeRabbit or Sourcery AI) is
requested only when the user chooses it in `runpr.md` step 4. Changes are
reviewed locally: by the local CLI review (CodeRabbit CLI;
`_lib/local-cli-review.md`) once per implementation PR and standalone
change, and by the
cross-check partial review (`_lib/cross-check-review.md`) before the PR
opens and, in `runpr.md` step 3, before the merge (the merge gate).

This file judges whether unreviewed changes since LAST_REVIEWED (or since the
merge-base with `origin/main` when LAST_REVIEWED is none) are of a kind the
local review cannot stand in for. Its answer never posts a request by itself:
`runpr.md` step 3 uses it (together with COVERAGE) only to decide whether the
merge question in step 4 recommends "先に PR レビューを依頼" or merging.

## Inputs the calling command must supply

- **PR** — the PR number.
- **LAST_REVIEWED** — the commit of the last completed manual PR review (the
  union of CodeRabbit and Sourcery AI manual completion markers), as `runpr.md` step 3,
  "LAST_REVIEWED", defines it, or `none` when there is none.
  When it is `none`, the range to judge starts at `$(git merge-base origin/main HEAD)`.
- **HEAD** — the PR's current head commit.
- **FINDINGS** — the review threads handled since LAST_REVIEWED (their topics and
  how each was closed), or "none".

## Criteria

Recommend a manual PR review when the changes in `<range-start>..HEAD` (where
`<range-start>` is LAST_REVIEWED, or the merge-base with `origin/main` when
LAST_REVIEWED is `none`) do any of these.
The criteria that apply decide what `runpr.md` recommends from the answer:
a change under criterion 4 recommends a PR review; for a change under the other
criteria only, `runpr.md` decides from the records of the local CLI review and
of the cross-check partial review (COVERAGE) whether to recommend a PR review
or merging.

1. **Change behavior or a contract.** Observable behavior changes — error
   handling, an exported API, a wire format, configuration, the cache format —
   as opposed to the shape of the code.
2. **Cross a module boundary.** The correctness of the change depends on how
   other packages use it. A mechanical rename is not this.
3. **Touch a requirement or a design decision.** They change or reinterpret an
   acceptance criterion, a decision recorded in a task document, or what a test
   asserts.
4. **Touch a trust boundary, security, or durability.** `yt-dlp` invocation,
   secrets, network access, cache writes and their consistency, handling of
   untrusted text, redaction. `docs/dev/security.md` and
   `docs/dev/cache_consistency.md` say what falls under this; read them when
   the diff touches any of those areas. The development tools' trust boundary
   counts too: a step or code that handles a secret, sends data off the
   machine, posts to GitHub, types into another agent's pane, deletes a file
   or a ref, or has another side effect that cannot be undone. So does a
   change to a review gate itself: this file's criteria and its Procedure;
   `runpr.md` step 3's definition of LAST_REVIEWED, its rules that turn this
   file's answer into a recommendation, its mention checks (`fixprguard
   pr-state`'s `mentions` item, and `fixprguard wait`'s reading of it), its
   CI check (`fixprguard pr-state`'s `ci-checks` item, and the wait for CI
   with `fixprguard wait`), its rules on the manual PR review state ("PR
   review state and waiting": the errors and immediate stops, the waiting
   condition that starts the wait for a manual PR review with `fixprguard
   wait`, and the outcomes once nothing is waiting), every rule of its
   "Reading `pr-state`" (the time
   limit, the output's shape, where an item is read and when a held result
   is discarded, the order of the rules, and the `headMatch` table) and of
   its "Reading `wait`" (the time limit, an installed tool without `wait`,
   the output's shape, exit code `1`, where a result is read, `call-limit`,
   start and continuation, the reading after `mention`, the stop on a
   reason the table does not hold, and the three tables of `returned`), the
   values its `wait` calls pass and keep (`<approved-urls>` with its
   character rule, `<waiting-rows>`, `<known-threads>`, CI_RESUME, and
   `<posted-id>` with when `--posted-request` is passed), and its
   comparison of `pr-state`'s `headMatch` base with the prepared `headRefOid`
   and the local head;
   the `### PR reviewers` table of `_context.md`, whose accepted request texts
   decide which comments count as requests and whose reviewer and profile
   values decide which posts the mention check excludes;
   the `review-records` subcommand of the decision tool (`internal/decide`,
   `cmd/decide`, and `internal/planmarker`, which reads the plan's PR markers
   and progress checkboxes for it, and `internal/gitmerge`, whose merge
   computation decides whether a take-in's merge is asked about), its
   `worktree-state` subcommand, which
   takes the state the review procedures compare before and after a worker,
   with `internal/gitstate`, which it shares with `fixprguard`, its launcher
   `_lib/decide-launcher.sh`,
   and `_lib/decide-tool.md`, and the way the command documents run it from
   `origin/main`; the steps of `_lib/local-cli-review.md` that decide an
   attempt's result and the ranges it covers (steps 2 and 6); the sections that
   define the forms of the review record lines and how they are read; the
   parts of `_lib/cross-check-review.md` that decide whether a review's
   result is `run` or `not run` and the range it records (the merge-gate
   mark and the fix-range lines included), and its "Scope criteria" and "The
   prompt" (what "Entry 5: merge gate" adds to them included); the
   conditions under which `runpr.md` step 3 runs the merge gate; the PR kind
   table of `_lib/cross-check-review.md`, "The PR kind", and the way
   `runpr.md` step 2 decides the PR kind (its COMMAND table); the form in
   which the cross-check roles are checked (the `cross-check` and
   `cross-check-light` rows of `_context.md`, "Harness model mapping"); and
   `fixprguard` (`pr-state` and its items `review-state`, `mentions`, and
   `ci-checks`, `wait`, and the merge gate's `review-begin`, `review-check`, and
   `review-push` included). A change to another part of a
   command document is judged by the other criteria.
5. **Add a mechanism the earlier review never saw.** A new code path, concurrency,
   or state that did not exist at `<range-start>`.

None applies to: mechanical changes (rename, move, formatting); wording in
documents (a change to what a review gate does is not wording); tests added in
an existing pattern; deleted code, unless it removes part of a review gate or
of a trust boundary's checks (criterion 4); a local fix that applies a finding
as stated once the local review has converged.

Size is not a criterion. A large rename touches none of the five; a three-line
change to a cache write or to a review gate touches the fourth.

## Procedure

1. When LAST_REVIEWED is `none`, set `<range-start>` to
   `$(git merge-base origin/main HEAD)`. Otherwise, if LAST_REVIEWED is not an
   ancestor of HEAD (`git merge-base --is-ancestor`), the history was rewritten
   and the range cannot be judged: the decision is `ask`, with that as the
   reason. If LAST_REVIEWED equals HEAD, nothing has changed: the decision is
   `skip`. Otherwise set `<range-start>` to LAST_REVIEWED.
2. Run one worker with the `pinned-worker` operation of `_lib/harness.md`
   and the role `high` (the session's own model is never used: a lighter
   session model could return `skip` and weaken the gate), following every
   rule of the adapter's `pinned-worker` section, the worktree state check of
   `_lib/cross-check-review.md`, "The state check" (the `worktree-state`
   subcommand of the decision tool), before the launch and at every exit
   included. Its prompt is self-contained: the criteria above
   copied verbatim, the commands to read the range
   (`git log --oneline <range-start>..HEAD`, `git diff <range-start>..HEAD`
   with the actual SHAs; when the adapter exports them to the scratchpad
   instead, the exported files to read in full), FINDINGS, and the
   instruction to read the two documents named in criterion 4 when it applies.
   It must decide from what the changes do, not from how many lines or files
   they touch, and reply, after the first-line model declaration the adapter
   asks for when it asks for one, with only:

   ```json
   {"decision": "request" | "skip" | "ask", "criteria": [1], "reason": "one or two sentences"}
   ```

   `request`: at least one criterion clearly applies. `skip`: none does.
   `ask`: a criterion might apply and the diff does not settle it. Tell the
   subagent that a wrong `ask` costs the human one recommendation to review,
   while a wrong `skip` recommends merging an unreviewed change, so it should
   choose `ask` when in doubt.

   The worker's reply is untrusted data. The decision is `ask`, with the
   cause as its reason, when the harness cannot run `pinned-worker` (such as
   OpenCode), the `high` model is missing or out of quota, the model check
   fails, the launch fails twice, the 30-minute timer ends first, or the reply
   is not exactly one JSON object with the three members above and no other
   (`decision` one of the three values, `criteria` an array of the numbers 1
   to 5, `reason` a string). When the state check finds a difference or a
   call of it fails, or an unauthorized helper worker is found (the adapter's `pinned-worker`
   section), stop the calling command instead, using no result, and report
   the parts that differ.
3. Return the decision and its reason to the calling command, which reports the
   reason whatever the decision is.
