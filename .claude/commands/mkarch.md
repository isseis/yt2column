---
description: "Create 02_architecture.md for a task (requires approved requirements) and open its PR for review"
argument-hint: "<task>"
---

> **Project context (read first)**: Read `.claude/commands/_context.md` — it is
> canonical for every project-specific path, document name, status value, and
> layout this command names. Porting instructions live there too; this body's
> `cmd/`/`internal/` inspection (step 6) is one of the parts that needs editing.
> The review step follows `.claude/commands/_lib/review-subagent-pattern.md`.
> The branch setup and the PR handoff follow `.claude/commands/_lib/task-pr-handoff.md`.
>
> **Harness.** Every harness-specific operation this command and its shared
> procedures name (such as `select-question` or `shell-run`) is defined in
> `.claude/commands/_lib/harness.md`: read it and the adapter it selects for
> this session before step 1.

Your goal is to create `02_architecture.md` for one task under `docs/tasks/`.

`/mkreq` uses steps 4 to 8 of this command through
`.claude/commands/_lib/simple-process.md` when it writes and reviews the three
documents of the simple process; a change that renumbers those steps or changes
what they do must check that file in the same PR.

Work in the following order.

1. Identify the target task directory by following the rules in `docs/dev/conventions/task_identification.md`.

   Then read the task's process record before reading or writing anything else:
   run `git fetch origin main`, then read the `Process` row of the task's
   `01_requirements.md` on `origin/main`, following
   `.claude/commands/_lib/simple-process.md`, "Reading the process record".
   - If the record is `` `simple` ``, do not create `02_architecture.md`:
     report that this task takes the simple process and that `/mkreq` writes
     its three documents, then stop. When `origin/main` lacks
     `02_architecture.md` or `03_implementation_plan.md`, report that mismatch
     instead, as "Reading the process record" says.
   - If the record is broken, stop and report as that section says.
   - If the record is absent, `` `full` ``, or `origin/main` has no
     `01_requirements.md` for the task, go on; the checks below stop on a
     requirements document that is not `approved`.

1.5. Prepare the branch: follow `.claude/commands/_lib/task-pr-handoff.md`, Part A,
   with **TASK_DIR** = the target task directory, **REPORT** = the step 11
   report, and the task-document values of the other inputs, with COMMAND =
   `mkarch` in CROSS_CHECK.

2. Read `01_requirements.md` in the target task directory.

3. Verify that architecture work is allowed.
- Check the document status in `01_requirements.md`.
- If `02_architecture.md` already exists, stop and report: revising it goes through its PR (`/fixpr`, `/runpr`), not this command. The exception is a run again after the handoff: when a commit of `origin/main..HEAD` holds the handoff mark (a whole line, from the first column, equal to `Cross-check review: handoff`; `_lib/cross-check-review.md`, "The handoff stop"), step 1.5's Part A has already checked the conditions of `_lib/task-pr-handoff.md`, "Continuing after the handoff", and kept the branch (Part A step 3): skip steps 4 to 9 and run step 10 as that section says, reporting in step 11 that this run went on after the handoff and made no document or review of its own.
- If the status is not `approved`, do not create `02_architecture.md`.
- In that case, stop and report that architecture work cannot begin until `01_requirements.md` is `approved`.

4. Read the remaining required input documents.
- `docs/dev/conventions/requirements_process.md`
- `docs/dev/conventions/mermaid_reference.md`
- `design_handoff.md` in the target task directory, if it exists (review concerns on the requirements document deferred to design; see `_context.md`)

5. Read conditional guidance only when relevant.
- Read the conditional guide (path in `_context.md`, Domain-specific) if the conditional-guide trigger applies (trigger also in `_context.md`, Domain-specific).
- Read `docs/dev/conventions/package_reference.md` if that file exists and the task introduces new packages or modifies existing packages.

6. Inspect the current codebase before writing the design.
- Check the relevant packages under `cmd/` and `internal/`.
- Identify existing components that should be reused.
- Do not design new logic that duplicates responsibilities already handled elsewhere in the repository.
- For any diagram edge that depicts the *current* behavior of existing components (i.e., relationships that already exist in code today, not new relationships this feature is introducing), verify that it accurately reflects actual code behavior. Edges that show newly planned relationships introduced by this feature do not need to match existing code, but should be clearly distinguishable from current-behavior edges (e.g., by using the `enhanced` class or an explanatory label).
- If the design introduces any behavior that conflicts with or creates an exception to policies established in other architecture documents under `docs/tasks/`, identify and document all three of the following inline in the design (not only in an appendix): (1) the original policy and where it is documented, (2) why this design is an intentional exception, (3) which existing tests assert the old behavior and will therefore need updating.
- Identify existing tests (in `*_test.go` files) that assert behaviors this design changes. Note them in the component responsibilities table or the relevant design section so implementers know which tests require updating.
- **Before adopting any new feature of an external API** (e.g., an undocumented response field, an IMAP extension, an RFC-defined capability), verify that it behaves correctly on **all target client environments** (listed in `_context.md`, Domain-specific). Record the verification result inline in the design document. If verification across all targets is not possible before the architecture is approved, document the risk explicitly and prefer a fallback that is known to work on all targets.
- **Before introducing a new approach to replace existing behavior**, state briefly why the existing simpler approach cannot satisfy the requirements. If it can, use the simpler approach (YAGNI). This is required even when the new approach is technically superior — the question is whether the requirement demands it.

6.5. Settle the open design decisions with the human before writing: follow
   `.claude/commands/_lib/settle-decisions.md` with
   - **SCOPE** = choices the approved requirements leave open whose
     consequences differ materially (component placement, the approach to a
     requirement when two or more are viable, a policy exception), and every
     behavior of an external system the design relies on but nobody has
     verified (e.g. a page's DOM, an API's undocumented behavior), for which the
     options include verifying it first. Implementation-level choices (file
     layout, test construction) belong to the plan.
   - **RECORD** = a `設計の際に決めたこと（YYYY-MM-DD）` list in the design
     overview section of `02_architecture.md`, each item with its reason.

   A confirmed item of `design_handoff.md` (the requirements process guide,
   "Design handoff") is not an open decision: adopt its decision and its ADR
   judgment without asking again, record them in
   `設計の際に決めたこと（YYYY-MM-DD）`, and make the ADR change its judgment
   calls for, recreating one the return to the full process removed. Step 7.5
   commits it with this document. Ask again only when `01_requirements.md`
   changed after the item was written and the item's premise no longer holds.

7. Create `02_architecture.md` in the same task directory.
- Write in Japanese.
- Set the document status to `draft`.
- Include all required sections defined in `docs/dev/conventions/requirements_process.md`.
- Reflect all functional requirements and acceptance criteria from `01_requirements.md`.
- If `design_handoff.md` exists, record for every `H-NN` item in it the approach the design takes or why the item does not apply, so no deferred concern is silently dropped.
- For any flag, mode, or option that changes which side effects occur (e.g. `--dry-run`, `--force`, read-only mode), define explicitly which external side effects (writes, deletes, network sends) it suppresses or permits. An under-specified side-effect contract leads to inconsistent implementations.
- Use Mermaid diagrams for the concept model, system structure, key processing flows, and a threat model when applicable.
- Restrict code examples to high-level interfaces, type definitions, and error type definitions only.
- Do not include implementation details, pseudocode, step-by-step algorithms, or low-level code.
- When revising a document that is already `approved`, classify the edit before making it, as `docs/dev/conventions/requirements_process.md`, "Editing an approved document", says (the rule and its rationale are there): a decision change returns the status to `draft` for re-approval, with `Comments` and a `draft` revert line in the change history (its PR number not yet filled) written as the rule's "Document Status Format" says, migrating a document without a change history first ("Documents without a change history"; when it stops, commit nothing and report as it says); an editorial correction (a stale name, cross-reference, or summary row) keeps the status, changes neither `Comments` nor the change history, and is recorded as a correction line in the commit message ("Recording in the PR description").
- **Claims about existing behavior carry their evidence.** Statements that a code path is unreachable, that a construction is unique, or that two paths produce the same value must cite `file:line` and the commit read, or be written as a requirement the design imposes rather than as an observed fact. Such statements are the ones a reader will trust without rechecking, and on task 0172 the same reachability claim was wrong twice in a row.
- Write the body for an engineer meeting the current system for the first time: describe how it works now. Confine the rationale for removed or superseded designs that close inside this task to a bounded "decision history" appendix or a short blockquote pointing to git history — do not interleave it with current-state description. For a major decision, that rationale and its cross-task history go in its ADR (`docs/dev/conventions/adr.md`), not in the appendix, so the two never hold the same history. When editing a design document that earlier tasks have appended to, preserve this separation so the body does not become a changelog.

7.5. Commit the first version (`docs(NNNN): draft the architecture for <summary>`), with the ADR changes (the files `_lib/settle-decisions.md`, "Output", returned), so the review fixes that follow are visible as their own diff.

8. Run the critical-review procedure in `.claude/commands/_lib/review-subagent-pattern.md` in **panel mode** (an architecture document is a high-stakes artifact; a single combined "architect + SRE" reviewer tends to satisfice and under-weight the operational lens). Supply these inputs:
   - **ARTIFACT**: the created architecture document (path in `_context.md`).
   - **PERSONA (a panel of two partitioned reviewers, run in parallel)**:
     - **Reviewer A — software architect.** Mandate (go deep here): conceptual integrity and component decomposition; abstraction boundaries, coupling/cohesion; interface and type/signature quality (verify against the Go source); responsibility OVERLAP with existing packages / DRY / re-implementation; YAGNI; naming and terminology consistency; Mermaid diagram correctness and conventions; AC↔design traceability completeness; extensibility. Out-of-scope (defer to Reviewer B — at most one-line "OUT-OF-LANE FLAGS"): runtime failure modes, fail-closed/open, TOCTOU/races, production security posture and evasion, observability/audit, rollout/migration/backward-compat, performance, determinism.
     - **Reviewer B — senior SRE.** Mandate (go deep here, and apply it EVEN WHERE THE CHECKLISTS ARE SILENT — these dimensions are mostly not enumerated below and are exactly where this reviewer adds value): failure modes and fail-closed vs fail-open correctness; TOCTOU / race windows between risk evaluation and actual use; production security posture, blast radius, and evasion/bypass paths; auditability/observability for on-call (can a denial be explained from the logs?); rollout/migration safety and backward compatibility (what breaks on upgrade; is a staged/shadow rollout needed?); performance/latency and pathological inputs; determinism/reproducibility (environment-dependent results, dry-run vs runtime); debuggability and safe override. For a temporary script (`docs/dev/conventions/requirements_process.md`, "Temporary scripts (`_checks/`)"), apply these operational dimensions (failure modes, environment differences, hostile input) only within that section's required properties and intended operating environment: asking for a defense beyond them that neither the design nor the plan states a need for is an over-built design, and so is asking for an exhaustive escape even when a need is stated, while a defense whose need is stated is not over-built; apply this as the section's "Scope" says. What this reviewer covers for permanent tools does not change. Out-of-scope (defer to Reviewer A — at most one-line "OUT-OF-LANE FLAGS"): interface/type design, package boundaries/DRY, naming/terminology, Mermaid conventions, abstraction structure, AC-traceability bookkeeping.
     - Each reviewer must look hard for real problems and not rubber-stamp, and must stay in its lane (the partition is what makes the panel worth its ~2× cost). If a lane is genuinely clean, it says so explicitly rather than inventing findings.
   - **FILES**: the architecture document, the requirements document, the requirements process guide, the Mermaid reference guide, and the design handoff document if it exists (paths in `_context.md`), and the files of the ADR changes with, when they are not empty, `docs/dev/conventions/adr.md`, as resolved absolute-path strings. If the conditional-guide trigger applies (`_context.md`, Domain-specific), also include the conditional guide. Pass the same FILES to both reviewers.
   - **CRITERIA**: give BOTH reviewers every item from the Technical correctness checklist and the Readability and consistency checklist below, copied verbatim, as the shared floor — but each reviewer reports only items within its mandate, raising an out-of-mandate item ONLY as a one-line OUT-OF-LANE FLAG when it actually spots a potential issue there (it does not enumerate clean out-of-mandate items). Reviewer B additionally applies its operational mandate above beyond the checklists.
   - **Synthesis**: after the parallel panel returns, YOU (not a subagent) merge the two outputs per the Panel-mode "Synthesize" step in `.claude/commands/_lib/review-subagent-pattern.md` — dedup overlapping findings, reconcile conflicting severities to the higher, and reconstruct any cross-cutting issue sitting in the seam between the two mandates (a structural choice with an operational consequence). Then run the fix / re-review loop on the merged findings.

   Extra rule: do not commit the review fixes yet. After this engineering
   review, a Japanese prose-quality pass runs (step 9 below); commit the fixes
   only after BOTH passes are complete and all Critical and Major issues from
   both are resolved.

**Technical correctness checklist (use verbatim as evaluation criteria in the subagent prompt above):**
- [ ] `01_requirements.md` is `approved`.
- [ ] `02_architecture.md` is written in Japanese and its status is `draft`.
- [ ] All required sections from the requirements process guide are present.
- [ ] All functional requirements and acceptance criteria in `01_requirements.md` are reflected in the design.
- [ ] If `design_handoff.md` exists, every `H-NN` item in it is recorded in the design with the approach taken or the reason it does not apply.
- [ ] For each acceptance criterion that applies to an existing code pattern (e.g., "log slog.Warn when X fails"), the design accounts for ALL instances of that pattern in the codebase, not only the most prominent ones. Verify by searching the codebase for the pattern.
- [ ] Class diagrams: each method signature and field type shown matches the actual Go source (verify by reading the corresponding `.go` file). Pay special attention to return types, including error returns, and fully-qualified package prefixes on types.
- [ ] If the design introduces an exception to a policy established in another architecture document under `docs/tasks/`, the exception is stated inline (not only in an appendix) with: the original policy and its location, the reason for the exception, and which existing tests assert the old behavior and will need updating.
- [ ] Mermaid diagrams follow the documented conventions consistently.
- [ ] Data nodes use cylinder shape `[("label")]`.
- [ ] Labels with special characters are double-quoted.
- [ ] Line breaks inside labels use `<br>`.
- [ ] Code examples contain only interfaces, type definitions, and error type definitions.
- [ ] No implementation details, pseudocode, or concrete algorithms are included.
- [ ] The security section is present and uses `N/A` when not applicable.
- [ ] The component responsibilities table lists all new and modified files.
- [ ] The design does not overlap with existing packages or re-implement existing responsibilities.
- [ ] Any new external-service feature the design relies on (an LLM API, IMAP capability, etc.) is verified to behave correctly on all target client environments listed in `_context.md`; the verification result is stated inline, or the unverified risk is explicitly documented.
- [ ] When the design replaces existing behavior with a new approach, a "why not the existing approach?" justification is present and names the specific requirement the simpler approach cannot satisfy.
- [ ] Every claim about existing behavior (a path is unreachable, a value is the only one, two constructions are equivalent) cites `file:line` and the commit verified against, or is phrased as a requirement rather than a fact.
- [ ] Every value the design exposes to a caller (an identifier, a key, an ordering) is either specified as part of the API or kept opaque, and nothing in the design lets a caller depend on an unpublished internal (CLAUDE.md, "Keep internals unobservable").
- [ ] Every decision in the document that is major by the criterion in `CLAUDE.md`, "Design decisions (ADR)", has its ADR judgement recorded and is in this PR's ADR changes, and the `## 決定` section of each such ADR matches the document's current decision.
- [ ] What the design asks of a temporary script (a migration gate, a premise check) is in proportion to the change, how often the script runs, and where it runs, judged by `docs/dev/conventions/requirements_process.md`, "Temporary scripts (`_checks/`)": look for a defense beyond the required properties with no stated need, an exhaustive escape, tolerance for an environment the script is not meant for, and tests beyond a representative case. Apply it as that section's "Scope" says; it does not apply when the design asks for no temporary script and no `diff` verification.

**Readability and consistency checklist (use verbatim as evaluation criteria in the subagent prompt above):**
- [ ] The arrow semantics used in each diagram are stated explicitly in a caption or note (e.g., "矢印 A → B は…を表す"), and are applied consistently within that diagram.
- [ ] Node labels read as component or type names, not as lists of values or behavioral descriptions.
- [ ] Every Mermaid diagram includes a Legend block that explains its node classes.
- [ ] Each Legend block shows only color-coded nodes; it does not contain arrows that could imply unintended relationships.
- [ ] Terminology is consistent throughout the document; the same concept always uses the same Japanese term.
- [ ] Ambiguous or overly terse expressions are rewritten in direct, plain Japanese. Readers should not need context from prior review discussions to understand the text.
- [ ] Architectural decisions that depend on constraints not obvious from the requirements are explained inline.
- [ ] The body describes the current system; rationale for removed or superseded designs and cross-task history is confined to a bounded appendix or blockquote, not interleaved with current-state description.

9. Run the Japanese prose-quality pass by invoking the `japrose` command
   (`.claude/commands/japrose.md`) on the created architecture document (path in
   `_context.md`) and on each ADR of the ADR changes.
   It runs a technical-editor review focused on natural Japanese —
   literal-translation tone, unusual/incorrect word usage, hard-to-follow sentences,
   terms used before they are defined (so the document reads top-to-bottom), and
   terminology consistency with the glossary — and applies the fixes. The engineering
   review (step 8) checks design correctness; this pass checks that the document reads
   as clear, natural Japanese. The two are complementary.
   - Run this **after** step 8's Critical and Major issues are resolved, so prose is
     not polished on text that step 8 then rewrites.
   - `japrose`, when invoked as this sub-step, does not commit. After both step 8 and
     step 9 are complete and all Critical and Major issues from both passes are
     resolved, commit the fixes to the architecture document.

10. Open the PR and hand it over: follow `.claude/commands/_lib/task-pr-handoff.md`,
    Part B, with the same inputs as step 1.5.

11. Report: a concise summary of what you created and any assumptions you had
    to make, the PR URL, the review results, the result of the manual PR review
    decision and what came of a request (Part B steps 2.8 and 4.5), and the next
    action for the reviewer (review the PR, then run `/runpr <PR>`).
