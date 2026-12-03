---
description: "Internal: shared PR boundary design, single-phase PR structure, boundary review, and adding PR boundaries to an approved plan (not a command)"
---

# Shared procedure: PR boundaries

This file is the single source for designing and reviewing PR boundaries in an implementation plan, writing the `PR 構成` subsection of a single-phase plan, and adding PR boundaries to an approved plan that lacks them. Callers reference its `##` sections by heading:

- `.claude/commands/mkplan.md` step 8.5 runs "Designing the PR boundaries" and "Reviewing the PR boundaries" for a plan with two or more `### フェーズ` headers, and follows "Writing the PR structure of a single-phase plan" for a single-phase plan.
- `.claude/commands/_lib/simple-process.md` (for `/mkreq` in the simple process) runs "Designing the PR boundaries" for a plan with two or more phases and follows "Writing the PR structure of a single-phase plan" for a single-phase plan; it passes the PR boundary review checklist of "Reviewing the PR boundaries" to the three-document review, and runs "Reviewing the PR boundaries" when the risk is high and the plan has PR markers.
- A human or agent adding PR boundaries to an approved plan without them (or redesigning them when asked) follows "Adding PR boundaries to an approved plan".

A change that alters any section heading, step number, principle name (`Model requirement`, `Auto-send`), set of values, or section behavior in this file must check these files in the same PR: `.claude/commands/mkplan.md`, `.claude/commands/_lib/simple-process.md`, `.claude/commands/_context.md`, `.claude/commands/runplan.md`, `docs/dev/conventions/requirements_process.md`, `docs/dev/guides/review_system.md`, `docs/dev/adr/0042-implementation-model-tiers.md`, `docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md`, and `cmd/chief/docs_test.go`. Note that step 1 of "Designing the PR boundaries" references `.claude/commands/mkplan.md` step 8's panel-mode triggers and Conditional checks.

Project-specific values (including the green gate and the PR marker label/format conventions) and porting instructions live in `.claude/commands/_context.md`. The parts of this file that need editing when porting are the Go-specific design principles (the `internal/`→`cmd/` ordering rule, the build-independence gate). The review section follows `.claude/commands/_lib/review-subagent-pattern.md`.

## Designing the PR boundaries

1. Analyse the implementation steps and design PR groupings.

   Apply the following principles:
   - **Reviewability**: Each PR should have a single, coherent concern that a reviewer can evaluate independently (e.g. "all internal API changes", "cmd-layer wiring", "one high-risk subcommand").
   - **Buildability**: Every PR must pass the green gate (defined in `_context.md`) independently. Never split a tightly coupled unit (interface + implementation + test) across PRs.
   - **Risk isolation**: Place high-risk or complex steps (e.g. recovery flows, concurrency) in their own PRs so they can be reviewed in detail without unrelated noise.
   - **Internal-before-cmd**: Changes to `internal/` packages should land before the `cmd/` layer that depends on them.
   - **Small over large**: Prefer more, smaller PRs over fewer large ones; 3–6 PRs is a reasonable target for a medium-sized feature.
   - **Model requirement**: Decide how heavy each PR's implementation is and whether a high-model review is added, so the `high` role model (`_context.md`, "Harness model mapping") is spent where it pays off and the rest is left to a lighter role backed by one high-model review before the PR opens. This step is the only place that defines the values, their triggers, and how the `**判定理由**` is written; every other file names this step. The agent and model a value's `/runplan` session starts with are not defined here: `_context.md`, "PR marker conventions", part 5, names the row of "Command routing" that holds them. Label each PR with one value:
     - `high` — the PR needs the strongest implementation throughout (the `high` role). Its trigger: the PR contains a step that requires an unprecedented design decision (e.g. a Phase 0-style PoC or feasibility probe), or a step matching `mkplan.md` step 8's panel-mode triggers (a heavy integration-test / CI / external-resource surface, or a security-gate / migration step such as a staged rollout or simultaneous behavior raises and lowers).
     - `standard+high-review` — the `standard` role implements the PR, and one high-model review runs before the PR opens (`runplan.md` decides whether it runs, through `_lib/high-review.md`). Its trigger: the PR contains a step whose approach is not yet settled (the plan's `既存コード調査結果` section lists two or more competing implementation approaches for it), a step matching two or more of `mkplan.md`'s Conditional checks, or an isolated high-risk/complex step (e.g. recovery flows, concurrency, state machines).
     - `low` — the `low` role implements the PR with no high-model review. Its trigger: everything else.

     A PR takes the highest value any of its steps requires (`high` is the highest, `low` the lowest).

     Write the `**判定理由**` as a one-line Japanese justification. For `high` and `standard+high-review`, name the trigger that decided the value (the step ID and its unprecedented design decision, the panel-mode trigger it matches, the competing approaches in `既存コード調査結果`, or the Conditional checks it matches) together with what is likely to go wrong when a model lighter than the `high` role implements the step. For `low`, state that no trigger matched. Name no concrete model in it.

     Derive these values in the same analysis pass as **Risk isolation** — they read the same signals (step risk, complexity, external surface). Do not re-analyse the steps a second time for labelling.
   - **Auto-send**: Decide whether the `chief` tool may send each PR's `/runplan` by itself after the previous PR is merged. Label each PR with one value:
     - `hold` — the plan puts work outside `/runplan` between the previous PR's merge and this PR's `/runplan`: an interactive session, or a check done by hand.
     - `auto` — everything else.

     `_context.md`, "PR marker conventions", says how the field is read ("Auto-send field").

   Decide whether any steps need to be reordered within their phase to align with the PR groupings. Only reorder steps when necessary — do not change step order unless it is required to make a PR group coherent.

2. If reordering is needed, update the step sections:
   - Physically move the step sections into the new order.
   - Renumber steps consistently (e.g. `ステップ 1-1`, `ステップ 1-2`, …) using sequential numbers within each phase.
   - Update all cross-references to renumbered steps throughout the document (§3, §4, §5, §6, and any other section that names step numbers).

3. Insert `### PR-N 作成ポイント` sections after each PR group's last step, using the following format exactly:

   ```
   ### PR-N 作成ポイント: <scope label in English>

   **対象ステップ**: X-Y / X-Z / …

   **推奨タイトル**: `<type>(<task-id>): <Japanese summary>`

   **レビュー観点**: <key1> / <key2> / <key3>

   **実装モデル要件**: high | standard+high-review | low

   **判定理由**: <one line>

   **自動送信**: auto | hold

   - [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
   - [ ] PR を作成した
   - [ ] PR がマージされた
   - [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）
   ```

   Where:
   - `N` is a sequential integer starting from 1.
   - `<scope label>` is a short English description of the PR's concern (e.g. `internal API extensions`, `cmd boot layer`, `gc and reprocess subcommands`).
   - `**対象ステップ**` lists the step IDs covered by this PR, separated by ` / `.
   - `**推奨タイトル**` is the Japanese title `runplan.md` step 5a writes the PR
     title from, in the `推奨タイトル` form of `_context.md`, "PR title and squash subject"
     (`<type>` from its prefix table, no backquotes).
   - `**レビュー観点**` lists 2–4 key review points in Japanese.
   - `**実装モデル要件**` is exactly one of `high`, `standard+high-review`, or `low` (never an old value of `_context.md`, "PR marker conventions", part 4), chosen by applying the **Model requirement** principle in step 1 to the steps this PR covers.
   - `**判定理由**` is a one-line Japanese justification written as the **Model requirement** principle in step 1 says.
   - `**自動送信**` is exactly one of `auto` or `hold`, chosen by applying the **Auto-send** principle in step 1 to this PR.

4. Add or update a `### 3.2 PR 構成` subsection under §3 (or whichever section covers the implementation overview/test strategy) with a summary table:

   ```markdown
   ### 3.2 PR 構成

   | PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
   |---|---|---|---|---|
   | PR-1 | 1-1 / 1-2 / 1-3 | … | high | auto |
   | PR-2 | 1-4 / 1-5 / 1-6 | … | low | hold |
   …
   ```

5. Update §6 (checklist or completion criteria section) to be organised by PR rather than by phase. Replace any phase-based checklist entries with PR-based ones:

   ```markdown
   - [ ] PR-1 マージ済み（対象ステップ: X-Y / X-Z）
   - [ ] PR-2 マージ済み（対象ステップ: X-Y / X-Z）
   …
   ```

## Writing the PR structure of a single-phase plan

With one phase, there are no PR markers: `/runplan` opens the single PR when the
phase is done. Write one `### 3.2 PR 構成` subsection inside the `## 3.`
chapter (no other place: `/runplan` reads the value only from there): it says
the work is one PR, and it ends with the three lines `**実装モデル要件**: <value>`,
`**判定理由**: <one line>`, and `**自動送信**: <value>`, each starting in the
first column, in this order, with a blank line between each two. `/runplan`
and `/runpr` read the model requirement, and the `chief` tool reads both values,
from the subsection whose heading text, without its number, is `PR 構成`. Decide the first value and write the
`判定理由` as "Designing the PR boundaries", step 1, "Model requirement", says, and the last
value as its "Auto-send" says, applied to the
steps of the single phase. If the plan already has a `PR 構成` subsection, update
it instead; the plan never has two.

## Reviewing the PR boundaries

Run the critical-review subagent procedure in `.claude/commands/_lib/review-subagent-pattern.md` with these inputs:
- **ARTIFACT**: the PR boundary design.
- **PERSONA**: an experienced senior engineer and senior SRE. Direct it to surface PRs that are too large to review, PRs that cannot be built independently, missing risk isolation, and cross-references that were not updated after renumbering. Also direct it to assess whether each PR's `実装モデル要件` label is justified by the steps that PR covers — both an over-labelled PR (`high` or `standard+high-review` with no matching trigger) and an under-labelled one (a high-risk or unsettled step labelled `low`). Also direct it to check that each `判定理由` says what is likely to go wrong when a model lighter than the `high` role implements the step, for a `high` or `standard+high-review` PR.
- **FILES**: the implementation plan document, the architecture document, and the requirements document (paths in `_context.md`), as resolved absolute-path strings.
- **CRITERIA**: every item from the PR boundary review checklist below, copied verbatim.

**PR boundary review checklist (use verbatim as evaluation criteria in the subagent prompt above):**
- [ ] Every `### PR-N 作成ポイント` section appears after all steps it covers.
- [ ] Every step belongs to exactly one PR.
- [ ] No step that modifies an `internal/` interface lands in a later PR than the `cmd/` step that depends on it.
- [ ] Each PR group can pass the green gate (defined in `_context.md`) on its own without stubs from future steps.
- [ ] High-risk or complex steps (recovery, concurrency, state machines) are isolated in their own PR or placed last in a PR so they do not block review of simpler changes.
- [ ] Every PR marker's `実装モデル要件` label is consistent with its risk-isolation status — a PR containing an isolated high-risk step is not labeled `low`.
- [ ] Every PR marker has a `判定理由` line that names the specific trigger behind its `実装モデル要件` value and, for `high` and `standard+high-review`, what is likely to go wrong when a model lighter than the `high` role implements the step (or states that no trigger matched, for `low`).
- [ ] Every PR marker has a `**自動送信**` line whose value is `auto` or `hold`, and `hold` only for a PR whose `/runplan` the plan precedes with work outside `/runplan` (an interactive session, or a check done by hand).
- [ ] The `**対象ステップ**` field in each PR marker lists exactly the steps in that group and no others.
- [ ] The `### 3.2 PR 構成` table is present and consistent with the PR marker sections.
- [ ] §6 checklist entries reference PRs (not phases) and are consistent with the PR markers.
- [ ] All step-number cross-references in the document (§3, §4, §5, §6, step descriptions) reflect the final numbering after any reordering.
- [ ] `推奨タイトル` values match the `推奨タイトル` form of `_context.md`, "PR title and squash subject", and the value inside the code span contains no backquotes.
- [ ] `レビュー観点` items are specific and meaningful — not generic placeholders.

## Adding PR boundaries to an approved plan

**Project context (read first)**: Read `.claude/commands/_context.md` — it is
canonical for every project-specific value this procedure names, including the
green gate and the PR marker label/format conventions.

**Harness.** Every harness-specific operation this procedure and its shared
procedures name (such as `select-question` or `shell-run`) is defined in
`.claude/commands/_lib/harness.md`: read it and the adapter it selects for
this session before step 1.

**Session model.** Run this procedure in a session using the agent and model of
the `task-documents` row of `.claude/commands/_context.md`, "Command routing"
(the same as `/mkplan`), because this procedure decides each PR's
`実装モデル要件` value.

Work in the following order.

1. Identify the target task directory by following the rules in `docs/dev/conventions/task_identification.md`.

2. Prepare the branch:
   - Confirm the working tree is clean (`git status --short` is empty); if it is not, stop and report without committing anything or creating a branch.
   - Ask the user for explicit approval before running any network operation (`git fetch origin main`, `git ls-remote --heads origin`, `gh api user`, `gh pr list`), per `CLAUDE.md`, "Tool Execution Safety". If the user declines or any operation fails, stop without committing anything.
   - Run `git fetch origin main`.
   - Check the current branch:
     - If it follows the feature branch convention (`.claude/commands/_context.md`, "Feature branch name") for the target task directory and has no commits of its own (`HEAD` is an ancestor of `origin/main`), use it and fast-forward with `git merge --ff-only origin/main`.
     - If it follows the feature branch convention for the target task directory and has commits beyond `origin/main`, stop and report the branch (there is work in progress).
     - Otherwise, create a new branch from `origin/main` with `git switch -c <branch> origin/main` (do not run `gh issue develop`, do not link the branch to an issue, and never commit on `main` or a detached `HEAD`):
       - Get the GitHub user name with `gh api user --jq .login`.
       - Choose `NN` one above the highest sequence number this task's branches have used across local branches, `origin` branches read with `git ls-remote --heads origin`, and the head branches of all PRs (`gh pr list --state all --limit 1000 --json headRefName`), or `01` if none exist.
       - Confirm that no PR (open or closed) has `<branch>` as its head (`gh pr list --head <branch> --state all --json number` outputs `[]`). If one exists (for example, an older merged PR beyond the 1,000-PR limit), increment `NN` by 1 and check again until no PR matches.
   - If any command fails, stop without committing anything. If this step created a new branch and a later step stops, report that branch name so the user can delete it.

3. Read `03_implementation_plan.md` in the target task directory.
   - If the document status is not `approved`, stop and report. PR boundary design requires an approved plan.
   - If `### PR-` sections already exist, stop and report that PR boundaries are already defined. Do not overwrite them unless the user explicitly asks.
   - If the plan has fewer than two `### フェーズ` headers, stop and report: a single-phase plan has no PR boundaries, and `/runplan` opens its one PR.

4. Read `02_architecture.md` and `01_requirements.md` in the target task directory to understand the component structure and acceptance criteria.

5. Design and insert the PR boundaries by following steps 1 to 5 of "Designing the PR boundaries" above.

6. Set the plan's status back to `draft`, with `Review date` and `Reviewer` `-`: adding PR boundaries reorders and renumbers steps and splits the work, which is a decision the reviewer approves (`docs/dev/conventions/requirements_process.md`, "Editing an approved document"). Write `Comments` and the change history's `draft` revert line (its PR number not yet filled) as the rule's "Document Status Format" says, with the summary `PR 境界を加えた`; the past approval stays in the change history (for a plan without a change history, migrate it first, as its "Documents without a change history" says, so the copied approval line keeps it; when that section stops, commit nothing and report as it says). Then commit the inserted PR boundaries (the first version) with a message that explains the PR grouping rationale, so the review fixes that follow are visible as their own diff. `/runpr` offers the approval at the merge and shows `/runplan` as the next command.

7. Review the PR boundaries by following "Reviewing the PR boundaries" above.

8. Run the Japanese prose-quality pass by invoking `japrose` (`.claude/commands/japrose.md`) on the implementation plan document, after step 7's Critical and Major issues are resolved. It covers the Japanese text this procedure adds (`レビュー観点`, `判定理由`, the `3.2 PR 構成` table). As a sub-step it does not commit.

9. Commit the fixes from steps 7 and 8, only after all review passes are complete and all Critical and Major issues are resolved.

10. Run the documentation guards (`make doc-guard`). If any check fails, fix it, commit, and re-run `make doc-guard` until it passes.

11. Hand off without pushing or opening a PR. Report to the user a concise summary of the PR grouping decisions, any assumptions made, the review results, and the branch name, and instruct them to open and drive the PR by running `/runpr` with no arguments in this same session, in the worktree with this branch checked out (so any local CLI review fixes — including `実装モデル要件` values — run on the `task-documents` model). Include these points in the report:
    - Running `/runpr` with no arguments on a branch with no PR enters `/runpr`'s standalone PR-creation path, which runs the local CLI review before pushing and opening the PR (`.claude/commands/runpr.md`, step 1).
    - Do not run `/runpr <task>`: with no open PR for the task, it stops and reports that no matching PR exists.
    - Do not run `/runpr <branch>` from another checkout: the local CLI review runs only when the target branch is checked out.
    - The cross-check partial review does not run on a PR opened through this path (`docs/dev/adr/0059-pr-boundary-design-in-plan-writing.md`, decision 3); review the PR with that in mind.
    - `/runpr`'s merge question records the plan's `approved` status (filling in `#未記入` in the change history) and shows `/runplan <task>` as the next command.
