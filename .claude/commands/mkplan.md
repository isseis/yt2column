---
description: "Create 03_implementation_plan.md with its PR boundaries for a task (requires approved architecture) and open its PR for review"
argument-hint: "<task>"
---

> **Project context (read first)**: Read `.claude/commands/_context.md` — it is
> canonical for every project-specific path, document name, status value, build
> check, and layout this command names. Porting instructions live there too; this
> body's parts that need editing are the domain-specific examples in steps 5–6
> (the symbol-verification `rg` example, the `ErrNoSubtitles` before/after
> example) and the Go test-helper rules (`testutil/`, `test_helpers.go`,
> `//go:build test`). The review step follows
> `.claude/commands/_lib/review-subagent-pattern.md`.
> The branch setup and the PR handoff follow `.claude/commands/_lib/task-pr-handoff.md`.
>
> **Harness.** Every harness-specific operation this command and its shared
> procedures name (such as `select-question` or `shell-run`) is defined in
> `.claude/commands/_lib/harness.md`: read it and the adapter it selects for
> this session before step 1.

Your goal is to create `03_implementation_plan.md` for one task under `docs/tasks/`.

`/mkreq` uses steps 4 to 8 and step 8.5 of this command through
`.claude/commands/_lib/simple-process.md` when it writes and reviews the three
documents of the simple process; a change that renumbers those steps or changes
what they do must check that file in the same PR.

Work in the following order.

1. Identify the target task directory by following the rules in `docs/dev/conventions/task_identification.md`.

   Then read the task's process record before reading or writing anything else:
   run `git fetch origin main`, then read the `Process` row of the task's
   `01_requirements.md` on `origin/main`, following
   `.claude/commands/_lib/simple-process.md`, "Reading the process record".
   - If the record is `` `simple` ``, do not create `03_implementation_plan.md`:
     report that this task takes the simple process and that `/mkreq` writes
     its three documents, then stop. When `origin/main` lacks
     `02_architecture.md` or `03_implementation_plan.md`, report that mismatch
     instead, as "Reading the process record" says.
   - If the record is broken, stop and report as that section says.
   - If the record is absent, `` `full` ``, or `origin/main` has no
     `01_requirements.md` for the task, go on; the checks below stop on a
     document that is not `approved`.

1.5. Prepare the branch: follow `.claude/commands/_lib/task-pr-handoff.md`, Part A,
   with **TASK_DIR** = the target task directory, **REPORT** = the step 11
   report, and the task-document values of the other inputs, with COMMAND =
   `mkplan` in CROSS_CHECK.

2. Read `02_architecture.md` in the target task directory.

3. Verify that implementation planning is allowed.
- Check the document status in `01_requirements.md` and `02_architecture.md`.
- If `03_implementation_plan.md` already exists, stop and report: revising it goes through its PR (`/fixpr`, `/runpr`), and adding PR boundaries to an older plan is `/mkplan2`.
- If either status is not `approved`, do not create `03_implementation_plan.md`.
- In that case, stop and report that implementation planning cannot begin until both `01_requirements.md` and `02_architecture.md` are `approved`, naming which one is not.

4. Read the remaining required input documents.
- `01_requirements.md` in the target task directory
- `docs/dev/conventions/requirements_process.md`
- `docs/dev/conventions/test_organization.md`
- `design_handoff.md` and `implementation_handoff.md` in the target task directory, if they exist (review concerns deferred to design and to implementation; see `_context.md`)

5. Inspect the current codebase before writing the plan.
- Check the relevant packages, tests, and test helpers under `cmd/` and `internal/`.
- Identify existing functions, tests, and helper utilities that should be reused. Do not plan to re-implement logic or add duplicate tests when the repository already has suitable coverage or reusable helpers.
- For each relevant area, note: what already exists, what is missing, and what needs to change. Omit areas where the existing code requires no attention.
- **Verify symbols and enumerate all instances before writing.** Confirm every cited function, test, variable, or error name exists in the expected file; note which file when similar names appear in multiple locations. For any symbol or pattern the plan will change or delete, find ALL occurrences across code, comments, test names, error strings, docs, and translations. Cover all search variants: function/variable names, CLI flags, error messages, numeric values, old terminology, and comment phrases. Map each result to its enclosing function and planned action. Add explicit cleanup tasks for stale comments and documentation.
  - Example: `rg -n "func TestParseJSON3" internal/ytdlpsource/` to confirm the test file; `rg -n "\.Generate\(" -g '*.go' internal` to map every `LLMClient.Generate` call site.
- **Trace behavioral impact and coverage gaps.** When a function's return values or error conditions change, enumerate its callers and assess whether their observable behavior also changes. Before deleting a test, confirm each non-trivial invariant it verifies is covered by a surviving test, or add an explicit replacement test to the plan.
- **Verify external-tool, platform, and environment assumptions against ground truth.** Every command, config snippet, build/test flag, container image, or CI service definition the plan prescribes must be checked against an authoritative source before being written: the image's actual Dockerfile/contents for installed binaries (`bash`/`nc` may be absent), the CI platform's schema for supported keys (GitHub Actions `services.<id>` supports `options:`, not Compose's `healthcheck:`), the tool's own `go help`/`--help` for flag semantics (`go test -c -o` writes one file and fails for multi-package patterns), and the relevant RFC/spec or server behavior for protocol constraints. Prefer runtimes already guaranteed by the project's dev/CI environment (Go) over introducing new dependencies (Ruby, bashisms). Note the verification source for each non-trivial external assumption.
- **Enumerate analogous tasks, not just symbols.** The "all instances" rule above also applies to setup, teardown, suppressions, and constraints shared across analogous tasks: when sibling steps follow the same pattern (parallel tests, duplicated helpers, repeated CLI invocations), confirm each includes the same mandatory setup (e.g. a shared `loadXxxConfig(t)` first step), cleanup, and constraints, and apply any single-instance correctness fix to every instance (e.g. the same fix in both a Phase 2 and a Phase 4 helper).
- **Enumerate every construction and mutation path of a concrete type.** When the design exempts or dispatches on a concrete type, check whether production code in the defining package can create or mutate it through composite literals, field writes, or a constructor alias. If the constructor can be made the only path by moving the type to a leaf package, prefer that; otherwise enumerate every construction form and plan a guard check plus a mutation for each. Record which choice the plan makes in `既存コード調査結果`.

5.5. Settle the open planning decisions with the human before writing: follow
   `.claude/commands/_lib/settle-decisions.md` with
   - **SCOPE** = choices the approved architecture leaves open whose
     consequences differ materially: a step with two or more competing
     implementation approaches (the ones step 6 would list in
     `既存コード調査結果`), and a phase order or split that trades risk against
     review size. Choices the architecture already made are not reopened; a
     mistaken architecture is handled as step 6 "When the architecture is
     wrong" says.
   - **RECORD** = a `計画の際に決めたこと（YYYY-MM-DD）` list in the
     implementation overview of `03_implementation_plan.md`, each item with its
     reason.

   A confirmed item of `implementation_handoff.md` (the requirements process
   guide, "Design handoff") is not an open decision: adopt its decision and its
   ADR judgment without asking again, record them in
   `計画の際に決めたこと（YYYY-MM-DD）`, and make the ADR change its judgment
   calls for, recreating one the return to the full process removed. Step 7.5
   commits it with this document. Ask again only when `01_requirements.md`
   changed after the item was written and the item's premise no longer holds.

6. Create `03_implementation_plan.md` in the same task directory.

   **[Always required] structural and traceability rules — apply to every plan:**
   - Write in Japanese; set the document status to `draft`.
   - Include all required sections from `docs/dev/conventions/requirements_process.md`, plus explicit top-level sections for: Implementation Order and Milestones, Test Strategy, Implementation Checklist, Acceptance Criteria Verification. Do not let phase task lists implicitly substitute for these.
   - Add a `既存コード調査結果` subsection under the implementation overview (§1) with the findings from step 5. If none, state explicitly that no existing code changes are required.
   - Organize work into small, phase-based steps with checkboxes. When a step deletes multiple distinct, separately-named entities (e.g. several test functions), give each its own checkbox rather than a batch instruction (`Test*_全件削除`). (Uniform edits across many call sites may still be described by one pattern — see "change sites" below.)
   - Map each acceptance criterion to the tasks and tests that verify it. Every AC row in the Acceptance Criteria Verification section must name a **verification that will be executed**: a test location in `path::TestName` format, a `make` target, a committed script, a `_checks/` script together with its temporary script record (for an AC that states the behavior of a temporary script, labeled `test`; see `requirements_process.md` §4, "Temporary scripts (`_checks/`)"), or, for a `diff` verification, a script under the task's `_checks/` directory or a recorded diff reading with its compared paths. Do not use vague labels ("compile passes", "document review", "grep check", "none") — but do not answer vagueness with an unexecuted shell pipeline either. An AC that specifies only the natural-language content of a document (it states no behavior, value, structure, or executable example) is the exception: its verification is a `manual` reading in the PR review, and it needs no document test or `rg` check. A mixed AC still needs the test, static, or diff verification for its value or structure part.
   - **Put verification where it runs, not in prose.** A `static` check belongs in a guard test, a `make` target, or a script created by the same phase; the AC row names that artifact. The plan states the property that must hold; the artifact states the command. A command written only in the document is never executed until someone copies it by hand, so its defects (a `-e` list that ORs instead of ANDs, a pipe inside a Markdown table cell, a pattern that matches an identifier the same task introduces, a same-name symbol in an unrelated package, `git log` where a count comparison was meant) survive every review and reach the implementer intact.
   - If a one-off command genuinely must appear in the document, **run it while writing the plan** and record its actual output and the commit it was run against. An unexecuted command is an unverified claim.
   - Label each AC verification as `test` (executable, fails on wrong behavior; for an AC that states the behavior of a temporary script, its row names the `_checks/` script and the plan's temporary script record for it), `static` (a guard test, `make` target, or committed script that greps/compiles), `diff` (only for an AC that states a relation between the state before and after the change, such as "the diff of section S is limited to rewriting the one line of item X": a script committed under the task's `_checks/` directory, or a recorded diff reading of a small document change, each comparing the merge-base with a commit of the PR once on the PR branch, with the result and both commit IDs recorded in the plan — see `requirements_process.md` §4, "`diff` verification"), or `manual` (PR observation, deploy check). Every AC must have at least one `test`, `static`, or `diff` entry, except an AC that specifies only the natural-language content of a document (no behavior, value, structure, or executable example), for which a `manual` reading in the PR review is the verification; a mixed AC still needs its test, static, or diff verification; elsewhere `manual` supplements but never replaces them. A static `rg` check is valid only when the AC is purely about textual presence/absence in code or configuration (e.g. no residual reference to a deleted symbol), never for the presence or absence of a word in a document; behavior encoded in scripts, env handling, or command routing needs an executable test (for workflow YAML declarative conditions such as `if:` expressions, manual verification on a test branch is acceptable).
   - Keep tasks actionable, observable, and small enough to complete and verify. Include specific file paths where confidently known.
   - **Do not claim what a verification would catch.** State what a test or check asserts; do not write that it "fails if the implementation were X", that a row is "the only guarantee" of something, or that two constructions are equivalent — those are claims about code that does not exist yet, and they cannot be checked by reading. The requirement that a test be able to fail for its stated reason belongs to the implementer, who confirms it by breaking the thing and records that in the commit message (see CLAUDE.md, Testing Strategy); for a `_checks/` script the record goes in its temporary script record instead (`requirements_process.md` §4, "Temporary scripts (`_checks/`)"). Write the obligation as a task ("confirm this row fails when the check is reverted"), not as an assertion in prose.
   - **Match each mutation to the path it breaks.** When the plan prescribes a negative or mutation verification (e.g. "breaking X fails test Y"), first identify the branch or insertion point Y exercises. An "unchanged vs changed" comparison can pass through a different branch; require an assertion on the artifact that branch produces (the returned kind/type, the partial replacement, the membership/cardinality of a set) so the mutation reaches the named test.
   - **Claims about the existing code carry their evidence.** Any statement that a path is unreachable, that a value is the only one of its kind, or that two call sites share a value must cite `file:line` and the commit it was read at, or be written as a requirement rather than a fact.
   - Add a cross-search checklist **only** for items that `make lint` and `make test` cannot detect: deleted/renamed symbols with potential residual references, cross-package naming conflicts for generic identifiers, and doc/glossary consistency. Prefer converting a mechanical item into a guard test; document prose and glossary consistency are checked by reading them in the PR review (`manual`), not by a document test. Do not duplicate items already covered by the AC verification table — if the same check appears in both the AC table and a cross-search section, keep it in the AC table only. For purely additive tasks (new symbols with a unique prefix, single-package scope), a cross-search checklist is likely unnecessary.
   - **Renames get a ledger, not scattered edits.** When the plan renames a symbol, a file, or a test, put one table in the plan listing old name → new name, and make every other reference — task text, AC rows, cross-search checklist, and the architecture's component table — follow from that table in the same change. A rename spread across a long document leaves stragglers that no build check sees: task 0172's `ValidateGroupNames` → `ValidateIdentifiers` was flagged three separate times, in three different sections, after the rename had been "done".
   - If `implementation_handoff.md` exists, record for every `I-NN` item in it the task that addresses it or why it does not apply, so no deferred concern is silently dropped. If `design_handoff.md` has an `H-NN` item that `02_architecture.md` does not record, treat it as the architecture being stale (next rule).
   - **When the architecture is wrong, stop rather than diverge.** If planning reveals that the approved architecture is mistaken or stale, either get it corrected first or record a single blocking task saying so. Do not write the corrected version into the plan and leave the architecture saying something else — two documents that disagree generate a review finding every time either is read, and the implementer follows the design source (see `docs/dev/conventions/requirements_process.md`, "Editing an approved document", for which corrections need a re-approval and which do not).
   - **Keep the plan at planning altitude.** The plan says what to build and what must be verified, and where each lives. It does not write the test table row by row, the exact assertions, the shell pipeline, or the wording of an error message. Those are decided while writing the code, where they are executed and where a mistake surfaces in seconds; written a phase early they are unexecutable claims that only a careful reader can catch, and each one is a place for the plan to be wrong. As a rule of thumb, a phase whose task text runs past about 40 lines is holding detail that belongs in the code — move it there and leave the obligation behind.
   - Any planned Go source comment, identifier, or string literal must be written in English, except a literal the guard-test literal exception of `CLAUDE.md`, "Go Idioms", covers; the plan prose itself may be Japanese.
   - Reconcile templated/boilerplate sections with the document's actual state: the "next steps"/remaining-work section must not list steps already completed for this document (e.g. do not list reviewing or approving this plan when its status is past `draft`).

   **[When applicable] apply only when the trigger matches:**
   - Documentation-only ACs: verify the natural-language content by a `manual` reading in the PR review; verify values and structure (flags, exit codes, headings, command examples) with a document test that compares the value with the code or configuration that defines it, checks the heading structure, or parses or runs the command example (CLAUDE.md, "Document tests check values, structure, and executable examples, never prose"). A relation between the state before and after the change (such as "the diff of section S is limited to rewriting the one line of item X") is a `diff` verification, not a document test. Include every touched doc (glossaries, translations) in the AC table or cross-search checklist. Do not add an `rg` check for the presence or absence of a word.
   - New authored content (prose, tables, command examples, runbooks, translations): verify against ground truth, not only absence-search — run the documented command and confirm exit code/output, cite the source implementation the text describes, or diff a translation against its source. When a table groups several cases under one entry, confirm their behavior/remediation is truly identical, else split the entry.
   - Text edits to a string literal, error message, or source comment: state the complete before/after string, not just the substring to change. This prevents dropped prefixes, dangling `%w`, or stray trailing spaces.
     - Bad:  "Remove ` (see yt-dlp output)` from `ErrNoSubtitles`'s message."
     - Good: "Change `ErrNoSubtitles`'s message from `"transcript: no subtitles available for this video (see yt-dlp output)"` to `"transcript: no subtitles available for this video"`."
   - Plans with a `_checks/` script (`requirements_process.md` §4, "Temporary scripts (`_checks/`)"):
     - Follow that section for the script's proportion, required properties, intended operating environment, and tests; refer to it and do not copy its criteria into the plan.
     - For each script write its temporary script record frame, in the form of that section: the script (path, purpose, the ACs it verifies), its checks (names only), its planned runs (when, and who runs them), and, only when a test is committed, the test's path and the concrete reason. `/runplan` fills in the breakage record and the run records; the plan does not.
     - Do not tell the implementer to copy or model a script on an earlier task's `_checks/`.
     - For a script, write only that each check must fail under at least one breakage; do not enumerate the breakages.
     - "Match each mutation to the path it breaks" (above) and the checklist's mutation item apply to `test` and `static` verifications, not to the breakages of a `_checks/` script.
     - Apply these rules as that section's "Scope" says.
   - Plans with a `diff` verification (`requirements_process.md` §4, "`diff` verification"):
     - Build each `diff` verification in proportion to the diff it checks. A script's default language is shell; use another language only when the plan states why shell is not enough.
     - For a document change whose diff is small, the plan may choose a recorded diff reading instead of a script: state that the AC uses it and name the compared paths, never including this plan, which holds the record. `/runplan` records the diff; the plan does not. A plan that uses only recorded diff readings is covered by this bullet too.
   - Change sites spread across many locations: describe them by grep pattern (e.g. "all `_ = notifyXxx(...)` call sites"), not line numbers, which go stale. Use line numbers only when the pattern alone cannot locate the spot.

7. Apply test helper planning rules from `docs/dev/conventions/test_organization.md`.
- If new cross-package helpers or mocks are needed, plan them under `testutil/` with the correct file naming and package naming rules.
- If package-internal helpers are needed, plan them as `test_helpers.go` or `test_helpers_<category>.go` with `//go:build test`.
- Do not add helper files in the plan unless they are actually needed.

7.5. Commit the first version (`docs(NNNN): draft the implementation plan for <summary>`), with the ADR changes (the files `_lib/settle-decisions.md`, "Output", returned), so the review fixes that follow are visible as their own diff.

8. Run the critical-review procedure in `.claude/commands/_lib/review-subagent-pattern.md` with these inputs:
   - **ARTIFACT**: the created implementation plan document (path in `_context.md`).
   - **PERSONA**: default to a **single reviewer** — an experienced senior engineer and senior SRE. A single reviewer is sufficient for routine plans, because the plan checklists below are already exhaustive and leave little room for a combined reviewer to under-cover one lens. Use **panel mode** (per `.claude/commands/_lib/review-subagent-pattern.md`, two partitioned reviewers run in parallel) only for **high-risk or large plans** — e.g. a heavy integration-test / CI / external-resource surface, or a security-gate / migration plan (staged rollout, simultaneous behavior raises and lowers, many test updates). When panel mode is warranted, partition by **what to build vs. how to verify it** (the natural seam of a plan), NOT engineer-vs-SRE (those overlap on a plan):
     - **Reviewer A — implementation (SWE).** Mandate (go deep): every AC is addressed by ≥1 implementation task (AC→impl coverage); reuse / DRY vs re-implementation; file paths and package-boundary fit; **phase names/order match the approved architecture's priorities (this is the Conditional-checks phase-order item — it is A's, not B's)**; external-assumption verification (tool-flag semantics, real API/lifecycle-method existence, image/CI schema); English-only (no Japanese) in **production** Go comments, identifiers, and string literals, except the literals step 6 excludes (the guard-test literal exception of `CLAUDE.md`, "Go Idioms"); the plan references architecture instead of duplicating it. Out-of-scope (defer to Reviewer B — one-line OUT-OF-LANE FLAGS): test coverage/quality, test-infra isolation, helper-file organization, the Conditional checks **other than the phase-order item**.
     - **Reviewer B — test / test-infra (SDET).** Mandate (go deep): every AC has at least one concrete test/static/diff verification task, or a `manual` reading only for an AC that specifies prose alone (a mixed AC still needs its test, static, or diff verification; `diff` only for an AC that states a before/after relation), and an explicit AC-verification section (AC→test coverage); tests cover non-trivial logic, error paths, boundary values; creation tasks have ground-truth verification; no unjustified duplicate tests; test-helper files follow the test-organization guide; **the same English-only rule (no Japanese in comments, identifiers, or string literals, except the guard-test literal exception of `CLAUDE.md`, "Go Idioms") applied to Go test source** — `*_test.go`, `testutil/` helpers, AND package-internal test helpers `test_helpers.go` / `test_helpers_<category>.go` (`//go:build test`), which are Go source too and fall in B's lane not A's; AND the checklist's temporary script item (the proportion of each `_checks/` script and its tests, and of each `diff` verification's record, to what it checks); AND **every Conditional check below except the phase-order item** — i.e. the entire Conditional section (rerun isolation, normalization helpers, linter-suppression scoping, CI scripted-logic extraction, env-skip purity, resource cleanup/leak at acquisition, repeated-CLI startup validation, real cleanup/close/logout API existence **for test-code lifecycle calls**, build-tag compilation, …; this list is illustrative, B owns all of them). Out-of-scope (defer to Reviewer A — one-line OUT-OF-LANE FLAGS): production-code task decomposition, file paths, phase ordering, reuse of production code, and real-API/lifecycle existence for **production** code (that is A's).
     - The **seam both reviewers cover** is AC traceability — A checks AC→implementation-task, B checks AC→test-task — so the merged AC→{task,test} matrix catches any dropped AC from both ends; reconcile it in synthesis.
   - **FILES**: the implementation plan document, the architecture document, the requirements document, the requirements process guide, the test organization guide, and the design and implementation handoff documents if they exist (paths in `_context.md`), and the files of the ADR changes with, when they are not empty, `docs/dev/conventions/adr.md`, as resolved absolute-path strings. In panel mode, pass the same FILES to both reviewers.
   - **CRITERIA**: every item from the Technical correctness checklist, the Conditional checks section, and the Readability and consistency checklist below, copied verbatim. For Conditional checks, evaluate each item that applies to the plan; mark inapplicable items N/A (N/A is not a finding). In panel mode, give both reviewers all of them as the shared floor (option (b) in `.claude/commands/_lib/review-subagent-pattern.md`), but each reports only items within its mandate, raising an out-of-mandate item ONLY as a one-line OUT-OF-LANE FLAG when it actually spots a potential issue there (it does not enumerate clean out-of-mandate items); the Conditional checks are Reviewer B's, except the phase-names/order item which is Reviewer A's (it is an architecture-alignment concern in A's mandate).
   - **Synthesis** (panel mode only): after the parallel panel returns, YOU (not a subagent) merge the two outputs per the Panel-mode "Synthesize" step in `.claude/commands/_lib/review-subagent-pattern.md` — dedup overlapping findings, reconcile conflicting severities to the higher, reconstruct the full AC→{task,test} matrix from both reviewers' AC checks (so no AC is dropped from either the build or the verify side), and promote any confirmed OUT-OF-LANE FLAG. Then run the fix / re-review loop on the merged findings.

   Extra rule: do not commit the review fixes yet. After this engineering review (in panel mode, after the Synthesis step above), the PR boundaries are designed (step 8.5) and a Japanese prose-quality pass runs (step 9 below); commit the fixes only after all of them are complete and all Critical and Major issues are resolved.

**Technical correctness checklist (use verbatim as evaluation criteria in the subagent prompt above):**
- [ ] `02_architecture.md` is `approved`.
- [ ] `03_implementation_plan.md` is written in Japanese and its status is `draft`.
- [ ] All required sections from the requirements process guide are present.
- [ ] Every acceptance criterion in `01_requirements.md` is addressed by at least one implementation task.
- [ ] If `implementation_handoff.md` exists, every `I-NN` item in it is recorded in the plan with the task that addresses it or the reason it does not apply; if `design_handoff.md` exists, every `H-NN` item in it is recorded in `02_architecture.md`.
- [ ] For each acceptance criterion that covers an existing code pattern, the plan addresses ALL instances of that pattern in the codebase. Verify by searching the codebase for the pattern before assessing completeness.
- [ ] The plan includes an explicit acceptance criteria verification section.
- [ ] Every acceptance criterion has at least one concrete `test`, `static`, or `diff` verification task (per the labeling in step 6), or a `manual` reading when the AC specifies only the natural-language content of a document (a mixed AC still needs its test, static, or diff verification); `diff` is used only for an AC that states a before/after relation and names its script under the task's `_checks/` directory or a recorded diff reading with its compared paths (never including the plan itself); `static`-only is valid only for criteria that are purely about textual presence/absence in code or configuration; no `rg` check verifies the presence or absence of a word in a document.
- [ ] Every `static` verification names an artifact that will be executed (guard test, `make` target, committed script) rather than a shell command that exists only in the document. Any command quoted in the document was actually run while writing the plan, with its output and commit recorded.
- [ ] Test tasks cover non-trivial logic, error paths, and boundary values where applicable.
- [ ] Every mutation or negative check of a `test` or `static` verification (not the breakage of a `_checks/` script) names a test that exercises the code path the mutation breaks; an "unchanged vs changed" comparison asserts the artifact that path produces (e.g. the returned kind/type or the partial replacement), and a set-invariance criterion pins membership/cardinality or an equivalent detectable assertion.
- [ ] What the plan says about a temporary script (`_checks/`) is in proportion to the change, how often the script runs, and where it runs, judged by `requirements_process.md` §4, "Temporary scripts (`_checks/`)": look for a defense beyond the required properties with no stated need, an exhaustive escape, tolerance for an environment the script is not meant for, a committed test with no stated reason or beyond a representative case, a copy or model of an earlier task's `_checks/`, a list of breakages beyond "each check fails under at least one breakage", and a `diff` verification oversized for the diff it checks (weigh what the reviewer will read, the script or the recorded output, against the size of the diff; a script not in shell states why shell is not enough). Check that each script has a temporary script record frame. Apply it as that section's "Scope" says; it does not apply when the plan has no `_checks/` script and no `diff` verification.
- [ ] A design that dispatches on a concrete type enforces its construction at compile time (a leaf package with unexported fields) or enumerates every same-package construction/mutation form in the guard with a mutation for each; the plan states which.
- [ ] Creation tasks (new prose, tables, command examples, runbooks, translations) each have a verification task that checks the content against ground truth, not only an absence-search.
- [ ] The plan does not duplicate tests or re-test behavior that existing tests already cover without reason.
- [ ] The plan reuses existing implementations, tests, and helper utilities where appropriate.
- [ ] The plan references architecture sections instead of duplicating design details.
- [ ] No phase specifies detail that belongs in the code — per-row test tables, exact assertion text, shell pipelines, message wording. Phases whose task text runs well past ~40 lines are checked for this.
- [ ] The plan does not imply Japanese text in Go source comments, identifiers, or string literals, except a literal the guard-test literal exception of `CLAUDE.md`, "Go Idioms", covers.
- [ ] Any planned test helper files follow `docs/dev/conventions/test_organization.md`.
- [ ] Planned file paths are specific where known and do not conflict with existing package responsibilities.
- [ ] Every non-trivial external assumption (container image contents, CI platform schema, tool flag semantics, protocol/server behavior) is verified against an authoritative source (image Dockerfile, platform docs, `go help`/`--help`, RFC), and the plan uses runtimes already available in the project's dev/CI environment rather than introducing new dependencies.
- [ ] When a correctness rule, setup step, constraint, or suppression applies to one instance of a duplicated pattern (sibling tests, parallel helpers, repeated CLI invocations), it is applied to ALL analogous instances — no instance is left out.
- [ ] Templated sections (e.g. "next steps") reflect the document's actual state; actions already completed for this document are not listed as remaining work.
- [ ] The plan contains no counterfactual claims about unwritten code ("this row fails if the implementation is reverted to X", "this is the only thing that guarantees Y"). Such obligations appear as implementer tasks instead.
- [ ] Statements about existing behavior (reachability, uniqueness, equivalence of two constructions) cite `file:line` and the commit they were verified against.
- [ ] Every decision in the document that is major by the criterion in `CLAUDE.md`, "Design decisions (ADR)", has its ADR judgement recorded and is in this PR's ADR changes, and the `## 決定` section of each such ADR matches the document's current decision.
- [ ] A plan with one `### フェーズ` header (this item applies only once step 8.5 has written the subsection: at step 8, before it exists, mark it N/A — N/A is not a finding; step 8.5 and `_lib/simple-process.md`, "Reviewing the three documents", apply it to the written plan) has exactly one `PR 構成` subsection under §3, ending with the three lines `**実装モデル要件**: <value>`, `**判定理由**: <one line>`, and `**自動送信**: <value>`, where the first value is one of `high`, `standard+high-review`, or `low` and the `判定理由` is written as `mkplan2.md` step 4, "Model requirement", says, and the last value is `auto` or `hold`, decided as its "Auto-send" says. A plan with two or more phases is checked by `mkplan2.md` step 9's checklist instead.

**Conditional checks (apply each only when its trigger matches; mark N/A otherwise — N/A is not a finding):**
- [ ] Integration tests touch external/long-lived state (containers, DBs, mailboxes, queues, files outside `t.TempDir`) → rerun isolation is planned: identifiers unique per run (not just per test name), and tests locate their own artifacts by a stable marker instead of assuming result length/ordering. When a unique identifier is length-limited (e.g. a 32-char mailbox name), the stable prefix is truncated first and the uniqueness suffix appended afterward, so truncation never drops the suffix.
- [ ] Assertions on values returned by external systems (message IDs, headers, URLs) → a normalization helper compares normalized expected vs normalized actual, not exact string equality against the injected value.
- [ ] A security-linter-flagged construct is introduced (`InsecureSkipVerify`, `sql.Open` with interpolation, etc.) → a narrow `//nolint:<linter>` task scoped to the minimum block, with a rationale comment, is planned — never file- or package-wide. The suppression is mirrored on every analogous instance, including non-`_test.go` helpers (e.g. files under `testutil/` built with `//go:build test`), where `_test.go`-only linter exemptions do not apply. Where the plan states the construct's purpose, the wording scopes it to the specific test-only context — it must not read as a general or production capability.
- [ ] CI/workflow or change-detection **scripted logic** (e.g., complex shell steps) has two or more conditions → it is extracted to a standalone script with a test feeding representative inputs and asserting outputs. `actionlint` covers syntax only, not behavior. (Declarative `if:` conditions in GHA control job/step execution at the orchestrator level and cannot be extracted to scripts; manual verification is acceptable for those.) Change-detection predicates additionally cover the scripts and workflows that drive or validate the job itself (e.g. `.github/scripts/`), with a representative test case, so a change to the classifier cannot disable the very job it controls.
- [ ] Environment-variable skip logic exists → detection is a pure `missing...Env(getenv func(string) string) []string` helper with a thin `t.Skip` wrapper, unit-tested for missing required vars, invalid values (e.g. non-integer port), and successful propagation.
- [ ] Phase names/order match the approved architecture's implementation priorities. A prerequisite for a later phase is stated within that phase, not by renumbering; if the order must change, the architecture is revised first.
- [ ] Every cleanup/close/logout call in the plan (`store.Close()`, `conn.Logout()`, `t.Cleanup`, …) names a real API confirmed to exist, or an explicit task to add it — no invented lifecycle methods.
- [ ] Real external resources are acquired in tests (IMAP/DB/connection sessions, created mailboxes) → each acquisition registers an explicit `t.Cleanup`/`defer` close at the acquisition point (not only at test end, and even when later assertions fail), so sessions do not leak and exhaust a long-lived server. Any server-side ordering constraint is stated explicitly (e.g. close/deselect a mailbox before another session deletes it).
- [ ] A CLI/binary is invoked more than once in a test or runbook and each invocation re-runs the same startup validation (config/`Bootstrap`) → environment constraints required for that validation to pass (e.g. `--dry-run` when no API key is set) are applied to ALL invocations, not just the first; otherwise an AC can fail before reaching the behavior under test.
- [ ] New non-`_test.go` source is compiled only under build tags (`//go:build test`/`integration`) → the introducing phase's completion gate compiles those files under the SAME tags they will ultimately use (e.g. `go test -run '^$' -tags test,integration ./...`, not a `-c -o /dev/null` form that breaks for multi-package patterns), so type/signature errors surface in that PR rather than a later one.
- [ ] A procedure (rollback, disable, migration) changes one artifact that is pinned by multiple others (guard catalog, tests, docs) → the plan defines the operation on the atomic unit (revert the introducing commit, or `git revert -n` plus trimming) or enumerates every coupled artifact and runs the green gate in the same commit.

**Readability and consistency checklist (use verbatim as evaluation criteria in the subagent prompt above):**
- [ ] Terminology is consistent with `02_architecture.md`; the same concept always uses the same Japanese term.
- [ ] Task descriptions are phrased as clear, actionable instructions. Vague verbs (e.g., Japanese equivalents of "handle", "implement", "address") are replaced with specific actions where possible.
- [ ] Redundant or repetitive content is removed; design details already in the architecture document are referenced rather than restated.
- [ ] Ambiguous or overly terse expressions are rewritten in direct, plain Japanese so readers do not need prior context to understand what is expected.
- [ ] When a planning decision changes an artifact's name, extension, implementation language, or invocation, every reference to it (filename, section header, prose, completion/verification command) is updated consistently — no `.sh` filename paired with a `go run …go` description.

8.5. Design the PR boundaries, so the reviewer reviews the plan and its PR split
   in one PR. If the plan has two or more `### フェーズ` headers, follow
   `.claude/commands/mkplan2.md` steps 4, 5, 6, 7, 8, and 9 on this draft plan
   (its other steps — the approval check, branch, status, commit, japrose, and
   PR steps — do not apply). With one
   phase, there are no PR markers: `/runplan` opens the single PR when the
   phase is done. Write one `### 3.2 PR 構成` subsection inside the `## 3.`
   chapter (no other place: `/runplan` reads the value only from there) instead: it says
   the work is one PR, and it ends with the three lines `**実装モデル要件**: <value>`,
   `**判定理由**: <one line>`, and `**自動送信**: <value>`, each starting in the
   first column, in this order, with a blank line between each two. `/runplan`
   and `/runpr` read the model requirement, and the `chief` tool reads both values,
   from the subsection whose heading text, without its number, is `PR 構成`. Decide the first value and write the
   `判定理由` as `mkplan2.md` step 4, "Model requirement", says, and the last
   value as its "Auto-send" says, applied to the
   steps of the single phase. If the plan already has a `PR 構成` subsection, update
   it instead; the plan never has two. Step 8 ran before this subsection existed, so check
   the written subsection yourself against the single-phase item of step 8's
   Technical correctness checklist and fix it before step 9.

9. Run the Japanese prose-quality pass by invoking the `japrose` command
   (`.claude/commands/japrose.md`) on the created implementation plan document (path in
   `_context.md`) and on each ADR of the ADR changes.
   It runs a technical-editor review focused on natural Japanese —
   literal-translation tone, unusual/incorrect word usage, hard-to-follow sentences,
   terms used before they are defined (so the document reads top-to-bottom), and
   terminology consistency with the glossary and with `02_architecture.md` — and
   applies the fixes. The engineering review (step 8) checks plan correctness and AC
   traceability; this pass checks that the document reads as clear, natural Japanese.
   The two are complementary.
   - Run this **after** step 8's Critical and Major issues are resolved, so prose is
     not polished on text that step 8 then rewrites.
   - `japrose`, when invoked as this sub-step, does not commit. After both step 8 and
     step 9 are complete and all Critical and Major issues from both passes are
     resolved, commit the fixes to the implementation plan document (including
     the PR boundaries of step 8.5, with the PR grouping rationale in the commit
     message).

10. Open the PR and hand it over: follow `.claude/commands/_lib/task-pr-handoff.md`,
    Part B, with the same inputs as step 1.5.

11. Report: a concise summary of what you created and any assumptions you had
    to make, the PR URL, the review results, and the next action for the reviewer
    (review the PR, then run `/runpr <PR>`).
