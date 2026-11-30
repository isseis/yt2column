# 実装計画書：Sourcery AI の自動の PR レビューを切り、手動依頼のみの運用に揃える

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-30 |
| Review date | 2026-11-30 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装概要 (Implementation Overview)

### 1.1. 目的

`01_requirements.md`（F-001〜F-004・AC-01〜AC-09）および `02_architecture.md` に基づき、Sourcery AI の PR レビュー運用を手動依頼のみに揃え、コマンド定義・関連文書・文書ガードテストを更新する。

### 1.2. 実装方針

- `internal/fixprguard/` および `cmd/fixprguard/` には手を加えず、プロトコル番号 `9` と既存の JSON/CLI 契約を維持する（`02_architecture.md` §1.1）。
- `.claude/commands/_context.md` と `cmd/yt2column/fixpr_docs_test.go` は同じ PR で更新し、グリーンゲート（`make test && make lint`）を通す。
- `docs/dev/adr/0042-implementation-model-tiers.md` の背景文修正は編集上の訂正としてコミットメッセージに `Editorial correction:` 行を記録する（`docs/dev/conventions/adr.md`「Editorial corrections」）。
- `docs/dev/adr/0013-review-setup.md` および `docs/dev/adr/README.md` は本 3 文書 PR で改訂済みのため、実装 PR では追加変更しない。

### 1.3. 既存コード調査結果

コミット `4aa6725e2bcd` 時点の調査結果は以下のとおり。

- `.claude/commands/_context.md:375, 379, 384`: `Guard tool` 行（375 行）が `read manual and automatic PR review state (review-state)` と記述し、`### PR reviewers` 表の説明（379 行）のあとの `sourcery-ai` 行（384 行）の `Mode` 列が `` `auto+manual` `` になっている。
- `cmd/yt2column/fixpr_docs_test.go:452-457, 612, 695, 734, 773, 775, 777`: `wantPRReviewers` の `sourcery-ai` の `mode` が `"auto+manual"`、`TestContextAndCommandsAgree`（695 行）が実ファイル `_context.md` を `wantPRReviewers` と照合し、`TestContextReviewerRowsMalformed` の `sourceryRow` および一部テストケースが `` `auto+manual` `` を参照している。`checkPRReviewers`（612 行）は `"manual"` と `"auto+manual"` を宣言済みモードとして受理する。
- `.claude/commands/runpr.md:2, 17, 71-73, 433-450, 529-557, 586-588, 779-797, 1094-1095, 1152, 1169-1171, 1214-1237, 1374-1399`: `TIMED_OUT_AUTO`・`FIRST_SEEN_AUTO` の状態変数、自動の PR レビューの待機条件・変化検知・詳細ファイル記載・要約 kind 16 の優先順 2〜3・手動依頼時の `autoReview` 重複防止分岐（および 1376-1377 行の括弧内理由）が存在する。
- `.claude/commands/fixpr.md:142-146` および `.claude/commands/_lib/pr-review-escalation.md:7-10, 22-25`: Sourcery AI の push 時自動の PR レビューを前提とする記述がある。
- `CLAUDE.md:287-295`: `Sourcery AI reviews a PR automatically on push` と自動の PR レビュー待機・要約表示を説明する段落がある。
- `docs/dev/guides/fixprguard_guide.md:313, 319, 326, 358, 376`: `review-state` の `autoReview` 仕様と値表がある。`cmd/fixprguard/docs_test.go:152-164`（`TestGuideListsReviewStateValues`）が `**自動の PR レビューの状態。**` の表を `fixprguard.AutoReviewStates()` と照合するため、表は維持し `/runpr` が無視する旨のみ注記する。
- `docs/translation_glossary.md:119-121`: `手動の PR レビュー`・`完了の印`・`自動の PR レビュー` に Sourcery AI の自動の PR レビュー運用の記述がある。
- `docs/dev/adr/0042-implementation-model-tiers.md:13`: 背景に「CodeRabbit に手動で頼む」とあり、Sourcery AI が抜けている。
- `internal/fixprguard/types.go:21`: `const Protocol = 9`。変更不要。
- 新規のテストヘルパー（`testutil/` や `test_helpers.go`）は不要である。

### 1.4. 計画の際に決めたこと（2026-11-30）

設計書（`02_architecture.md`）から追加で人が判断すべき実装計画上の分岐は生じなかった。

- 変更対象がコマンド定義・関連文書・文書ガードテストに閉じ、`_context.md` と `cmd/yt2column/fixpr_docs_test.go` を同時に更新する必要があるため、単一フェーズ・単一 PR の構成とする。
  - ADR の判断: なし（実装の分割はタスク内に閉じるため）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: Sourcery AI 手動依頼のみ運用への移行

#### ステップ 1-1: `_context.md` とガードテストの更新（F-001）

- **変更対象ファイル:**
  - `.claude/commands/_context.md`
  - `cmd/yt2column/fixpr_docs_test.go`
- **作業内容:**
  - [x] `.claude/commands/_context.md` の `### PR reviewers` 表で `sourcery-ai` 行の `Mode` を `` `auto+manual` `` から `` `manual` `` に変更し、表の説明文と `Guard tool` 行の説明を手動の PR レビュー状態に揃える（`02_architecture.md` §3.2）。
  - [x] `cmd/yt2column/fixpr_docs_test.go` の `wantPRReviewers` の `sourcery-ai` の `mode` を `"manual"` に変更する。
  - [x] `cmd/yt2column/fixpr_docs_test.go` の `TestContextReviewerRowsMalformed` で `sourceryRow` および関連テストケースの `Mode` 列を `` `manual` `` に更新する。
  - [x] `_context.md` の `sourcery-ai` 行を一時的に `` `auto+manual` `` へ戻したときに `go test -tags test -run 'TestContextAndCommandsAgree|TestContextReviewerRowsMalformed' ./cmd/yt2column` が失敗することを確認し、元に戻す。
- **完了基準:**
  - `go test -tags test ./cmd/yt2column` が通ること。

#### ステップ 1-2: `/runpr`・`/fixpr`・エスカレーション手順の更新（F-002）

- **変更対象ファイル:**
  - `.claude/commands/runpr.md`
  - `.claude/commands/fixpr.md`
  - `.claude/commands/_lib/pr-review-escalation.md`
- **作業内容:**
  - [x] `.claude/commands/runpr.md` のフロントマター・冒頭説明・step 3・step 4 から、`TIMED_OUT_AUTO`・`FIRST_SEEN_AUTO`・自動の PR レビューの待機条件・`autoReview` 変化での差し戻し・詳細ファイルと要約 kind 16 での `autoReview` 表示・手動依頼時の `autoReview` 重複防止分岐（および 1376-1377 行の括弧内理由）を削除し、`fixprguard review-state` の `autoReview` は無視する旨を明記する（`02_architecture.md` §3.3）。
  - [x] `.claude/commands/runpr.md` の要約 kind 16 を kind 15 と対称な最新依頼の `state` 起点の構成に揃え（`autoReview` のみ非 null のときは行自体を表示しない）、手動依頼の異常終了（`skipped` を含む）・直近のレビュー済みコミット（`LAST_REVIEWED`）和集合・マージの質問の依頼先選択が維持されていることを確認する（`02_architecture.md` §3.3）。
  - [x] `.claude/commands/fixpr.md` の「Convergence policy」から Sourcery AI の自動の PR レビュー前提の記述を外す（`02_architecture.md` §3.2）。
  - [x] `.claude/commands/_lib/pr-review-escalation.md` の冒頭と `LAST_REVIEWED` 説明から Sourcery AI の自動の PR レビュー前提の記述を外す（`02_architecture.md` §3.2）。
- **完了基準:**
  - `go test -tags test ./cmd/fixprguard ./cmd/yt2column` が通り、`runpr.md`・`fixpr.md` の `fixprguard` 呼び出し構文とプロトコル番号 `9` の検証がすべて通ること。

#### ステップ 1-3: 関連文書・ガイド・用語集・ADR-0042 の整合（F-003）

- **変更対象ファイル:**
  - `CLAUDE.md`
  - `docs/dev/guides/fixprguard_guide.md`
  - `docs/translation_glossary.md`
  - `docs/dev/adr/0042-implementation-model-tiers.md`
- **作業内容:**
  - [x] `CLAUDE.md` の PR レビュー運用の段落を、CodeRabbit・Sourcery AI とも手動依頼のみである記述に更新する（`02_architecture.md` §3.2）。
  - [x] `docs/dev/guides/fixprguard_guide.md` の `review-state` の節に、`/runpr` が Sourcery AI を手動依頼のみ運用として `autoReview` を無視する旨を注記する（既存の値表と `AutoReviewStates` の表は変更しない、`02_architecture.md` §3.2）。
  - [x] `docs/translation_glossary.md` の `手動の PR レビュー`・`完了の印`・`自動の PR レビュー` の説明を新運用に揃える（`02_architecture.md` §3.2）。
  - [x] `docs/dev/adr/0042-implementation-model-tiers.md` の背景（13 行目付近）の「CodeRabbit に手動で頼む」を「CodeRabbit または Sourcery AI に手動で頼む」に改め、そのコミットのメッセージに `Editorial correction: docs/dev/adr/0042-implementation-model-tiers.md: update background mention of manual PR reviewer from CodeRabbit to CodeRabbit or Sourcery AI; no decision changed` を記録する（`02_architecture.md` §3.2）。
- **完了基準:**
  - `go test -tags test ./cmd/fixprguard ./cmd/yt2column ./internal/pipeline` がすべて通ること。

#### ステップ 1-4: 全体検証と差分記録（F-003, F-004）

- **変更対象ファイル:**
  - `docs/tasks/0138_sourcery_manual_only/03_implementation_plan.md`（AC-01・AC-06・AC-08 の Diff record 記入）
- **作業内容:**
  - [x] `make test && make lint`（グリーンゲート）を実行してすべて通ることを確認する。
  - [x] `requirements_process.md` §4「Fixed commands」のコマンドで AC-01（`.claude/commands/_context.md`）・AC-06（`internal/fixprguard`・`cmd/fixprguard` と全変更 File list）・AC-08（`docs/dev/guides/fixprguard_guide.md`）の Path diff と File list を取得し、§7 の各 Diff record に記録する。
  - [x] `git diff --name-only` に `internal/fixprguard/`・`cmd/fixprguard/` 配下のファイルが含まれないことを確認する。
- **完了基準:**
  - グリーンゲートが通り、AC-01・AC-06・AC-08 の Diff record が記録されていること。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

- **M1（フェーズ 1 完了）:** 全ファイル更新・ガードテスト・グリーンゲート・AC-06 の Diff record 記入が完了し、PR を作成できる状態。

### 3.2 PR 構成

本計画は単一フェーズのため、PR 境界マーカーは設けず、フェーズ 1 の完了時に 1 本の PR を作成する。

**実装モデル要件**: high

**判定理由**: ステップ 1-1・1-2 がレビュー関門（`_context.md` の `PR reviewers` 表と `runpr.md` の `review-state` 評価）を変更するため security-gate の契機に該当し、上位役割より軽いモデルでは手動依頼の `skipped` 停止や `LAST_REVIEWED` 判定・メンション検査の契約を誤って削るおそれがある。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

- **文書ガードテスト（`make test` に含まれる）:**
  - `cmd/yt2column/fixpr_docs_test.go`（`TestContextAndCommandsAgree`・`TestContextReviewerRowsMalformed`）で `_context.md` の `PR reviewers` 表を検証する。
  - `cmd/fixprguard/docs_test.go`（`TestDocumentedInvocationsParse`・`TestDocumentedProtocolMatches`・`TestGuideListsReviewStateValues` 等）でコマンド文書と `fixprguard_guide.md` の整合を検証する。
  - `cmd/yt2column/adr_test.go`（`TestADRRecords`）で ADR-0013・ADR-0042 と索引の整合を検証する。
- **差分検証（`diff`）:**
  - AC-06 について記録した差分の読み取り（recorded diff reading：`internal/fixprguard`・`cmd/fixprguard` の Path diff と全変更 File list）を §7 に記録する。
- **後方互換性・統合テスト:**
  - `fixprguard` のプロトコル番号 `9` とバイナリを変更しないことで既存ツールとの後方互換性を保つ。統合テストは対象外（Go 本番コード変更なし）。

## 5. リスク管理 (Risk Management)

- **技術的リスク 1（`runpr.md` の手動 `skipped` 処理の誤削除）:** `autoReview` 削除時に手動依頼の `state == "skipped"` 停止や `kind 16` の `スキップ` 表示まで消してしまうおそれがある。
  - 緩和策: ステップ 1-2 で手動依頼の `skipped` 維持を明示的に確認し、上位モデルのレビューと PR レビューで照合する。
- **技術的リスク 2（Sourcery 側のラベル許可リスト下での手動依頼失敗・ラベル誤付与時の競合）:** ラベルのない PR への `@sourcery-ai review` が `⏭️ Skipped` になる可能性、および誤って `sourcery-ai` ラベルが付いた PR での自動の PR レビューとの競合（`competing-runs`）がある（`02_architecture.md` §5）。
  - 緩和策: `fixprguard review-state` の `state: "skipped"`・`indeterminate (competing-runs)` 停止経路を維持しているため誤ってレビュー済みにはならない。実運用で問題が出た場合は後続タスクで対処する。
- **スケジュールリスク:** 単一 PR で完結するため特段のバッファは不要。

## 6. 実装チェックリスト (Implementation Checklist)

- [x] フェーズ 1 完了（ステップ 1-1〜1-4）
- [x] `make test && make lint` が通ること
- [x] AC-01・AC-06・AC-08 の Diff record 記入・再確認済み
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1239
- [x] PR がマージされた

## 7. 受入条件の検証 (Acceptance Criteria Verification)

| AC | 種別 | 検証対象・方法 | 対応ステップ |
|---|---|---|---|
| AC-01 | `static`, `diff` | `cmd/yt2column/fixpr_docs_test.go::TestContextAndCommandsAgree` および記録した差分の読み取り（下の `Diff record (AC-01)` で `### PR reviewers` 表の差分が `sourcery-ai` 行の `Mode` 列のみに限られることを確認） | 1-1, 1-4 |
| AC-02 | `test` | `cmd/yt2column/fixpr_docs_test.go::TestContextAndCommandsAgree`, `TestContextReviewerRowsMalformed`（`go test -tags test ./cmd/yt2column`） | 1-1 |
| AC-03 | `manual`, `static` | PR レビューでの `.claude/commands/runpr.md`（フロントマター・冒頭説明・step 3・step 4）の自然言語手順の確認（`autoReview` 無視・`TIMED_OUT_AUTO`/`FIRST_SEEN_AUTO` 削除・自動の PR レビュー待機/差し戻し/詳細ファイル/重複防止分岐の削除）、および `cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse`, `TestDocumentedProtocolMatches` | 1-2 |
| AC-04 | `manual` | PR レビューでの `.claude/commands/runpr.md` のマージの質問の要約（kind 16 の最新依頼 `state` 起点化および `autoReview` のみ非 null 時の非表示）・`LAST_REVIEWED` 和集合・依頼先選択の確認 | 1-2 |
| AC-05 | `manual` | PR レビューでの `.claude/commands/fixpr.md`・`.claude/commands/_lib/pr-review-escalation.md` の自然言語記述の確認 | 1-2 |
| AC-06 | `diff` | 記録した差分の読み取り（recorded diff reading：下の `Diff record (AC-06)` で `internal/fixprguard`・`cmd/fixprguard` に差分がないことと全変更ファイル一覧を確認） | 1-4 |
| AC-07 | `manual` | PR レビューでの `CLAUDE.md`・`.claude/commands/_context.md`・`docs/dev/guides/fixprguard_guide.md`・`docs/translation_glossary.md`・`docs/dev/adr/0042-implementation-model-tiers.md` の自然言語整合の確認 | 1-1, 1-3 |
| AC-08 | `static`, `diff` | `cmd/fixprguard/docs_test.go::TestGuideListsReviewStateValues`, `TestDocumentedProtocolMatches`（`go test -tags test ./cmd/fixprguard`）および記録した差分の読み取り（下の `Diff record (AC-08)` で `review-state` の各値表に変更が入っていないことを確認） | 1-3, 1-4 |
| AC-09 | `static`, `manual` | `cmd/yt2column/adr_test.go::TestADRRecords` および本 3 文書 PR での `docs/dev/adr/0013-review-setup.md`・`docs/dev/adr/README.md` の確認 | 本 3 文書 PR で実施済み |

Diff record (AC-01):

- Compared paths: `.claude/commands/_context.md`
- Merge-base: `c33f3a53694b6203c19faf48b9883d3dc527b664`
- Compared commit: `d459c0577b8dcaeba39e73a28647a0515cbeeffd`

Path diff:

````text
diff --git a/.claude/commands/_context.md b/.claude/commands/_context.md
index 44d0f5cb92e4b8429b127401cbf5c99d5ae5d6dd..8aef3e26d993de7805014b7b89663b07fa61d037 100644
--- a/.claude/commands/_context.md
+++ b/.claude/commands/_context.md
@@ -374,16 +374,16 @@ kind") use this definition.
 | Target client environments | Mattermost (pasting the Markdown copied in the Viewer). Slack is best effort and not a verification target |
 | Automated reviewer list | `coderabbitai`, `sourcery-ai` — the automated reviewers (CodeRabbit and Sourcery AI), in the GraphQL `author.login` form (without `[bot]`). `fixpr.md` and `runpr.md` pass every name on this list to `fixprguard`, each as its own `--reviewer`. A Bot's review-thread comments are trusted when its login is any name on this list |
 | Rejected mentions | `@codex`, `@coderabbitai`, `@sourcery-ai`, `@sourceryai` — mentions forbidden in any text a command posts from the user's account other than `Post request` in the `### PR reviewers` table below, compared case-insensitively in ASCII; Sourcery AI answers both of its forms, so both are listed; to name a reviewer, write `Codex`, `CodeRabbit`, or `Sourcery AI` without the `@`. The reason: a mention posted from the user's account can trigger an automated reviewer. One placeholder is built from this row's values (never repeat the literals elsewhere): `<mention-check>` expands to `grep -qiF` with one `-e '<mention>'` per value in this row followed by `--` (so `<mention-check> <file>` exits `1` only when clear) |
-| Guard tool | `fixprguard`, installed with `make install-fixprguard` ([fixprguard_guide.md](../../docs/dev/guides/fixprguard_guide.md)). `fixpr.md` and `runpr.md` call it for every author judgment, review-thread fetch, scope and git-state check, the fix round's commit and push, and every write to a review thread or the PR description; `runpr.md` also calls it to read the repository's interaction limits, scan PR mentions (`mentions`), read manual and automatic PR review state (`review-state`), and check GitHub Actions CI (`ci-checks`). In `fixpr.md` Phase 4.5 (the local CLI review of the fix), `check` compares the git state with the baseline at each point the phase names before it runs git, and `push-review` pushes the phase's commits; those commits get no scope check |
+| Guard tool | `fixprguard`, installed with `make install-fixprguard` ([fixprguard_guide.md](../../docs/dev/guides/fixprguard_guide.md)). `fixpr.md` and `runpr.md` call it for every author judgment, review-thread fetch, scope and git-state check, the fix round's commit and push, and every write to a review thread or the PR description; `runpr.md` also calls it to read the repository's interaction limits, scan PR mentions (`mentions`), read the manual PR review state (`review-state`, whose `autoReview` member `runpr.md` ignores), and check GitHub Actions CI (`ci-checks`). In `fixpr.md` Phase 4.5 (the local CLI review of the fix), `check` compares the git state with the baseline at each point the phase names before it runs git, and `push-review` pushes the phase's commits; those commits get no scope check |

 ### PR reviewers

-Automated PR reviewers awaited or requested by `runpr.md` (steps 3 and 4). `Reviewer` is the GraphQL `author.login` and `checkSuite.app.slug` form (without `[bot]`); `Post request` is the sole comment body `runpr.md` step 4 may post without passing `<mention-check>`.
+Automated PR reviewers that `runpr.md` requests only when the user chooses it in the merge question, and whose manual PR reviews it awaits (steps 3 and 4); neither reviewer's automatic PR review is awaited or shown. `Reviewer` is the GraphQL `author.login` and `checkSuite.app.slug` form (without `[bot]`); `Post request` is the sole comment body `runpr.md` step 4 may post without passing `<mention-check>`.

 | Reviewer | Profile | Mode | Post request | Accepted requests |
 |---|---|---|---|---|
 | `coderabbitai` | `coderabbit` | `manual` | `@coderabbitai review` | `@coderabbitai review` |
-| `sourcery-ai` | `sourcery` | `auto+manual` | `@sourcery-ai review` | `@sourcery-ai review`, `@sourceryai review` |
+| `sourcery-ai` | `sourcery` | `manual` | `@sourcery-ai review` | `@sourcery-ai review`, `@sourceryai review` |

 ### Domain examples referenced by commands

````

Diff record (AC-06):

- Compared paths: `internal/fixprguard`, `cmd/fixprguard`
- Merge-base: `c33f3a53694b6203c19faf48b9883d3dc527b664`
- Compared commit: `8032f315417ca1a1be5806b9afaf1d06022a883b`

Path diff:

````text
````

File list (only for an AC that limits which files change):

````text
.claude/commands/_context.md
.claude/commands/_lib/pr-review-escalation.md
.claude/commands/fixpr.md
.claude/commands/runpr.md
CLAUDE.md
cmd/yt2column/fixpr_docs_test.go
docs/dev/adr/0042-implementation-model-tiers.md
docs/dev/guides/fixprguard_guide.md
docs/tasks/0138_sourcery_manual_only/03_implementation_plan.md
docs/translation_glossary.md
````

Diff record (AC-08):

- Compared paths: `docs/dev/guides/fixprguard_guide.md`
- Merge-base: `c33f3a53694b6203c19faf48b9883d3dc527b664`
- Compared commit: `d459c0577b8dcaeba39e73a28647a0515cbeeffd`

Path diff:

````text
diff --git a/docs/dev/guides/fixprguard_guide.md b/docs/dev/guides/fixprguard_guide.md
index 48fb9080af22b4266b702390c20ec352aa76633c..2f3fad155c2970d0f09b97bb9f8439b1e890d073 100644
--- a/docs/dev/guides/fixprguard_guide.md
+++ b/docs/dev/guides/fixprguard_guide.md
@@ -318,6 +318,8 @@ fixprguard review-state --protocol 9 --profile coderabbit --reviewer coderabbita

 読む順は、リポジトリの名前（`gh repo view`）、PR の head（`pulls/<n>` の `head.sha`）、利用者の login（`gh api user`）、会話のコメント（`issues/<n>/comments`、100 件ずつ全ページ）、PR の commit の一覧と CheckRun（GraphQL）、レビュアーの PR レビュー（`pulls/<n>/reviews`、100 件ずつ全ページ）である。REST は `gh api --include` で読み、最後に読んだ REST の応答の `Date` ヘッダを GitHub の時刻とする。`coderabbit` では依頼のコメントがなければ `none` を返して、その後の読み取りをしない。`sourcery` では依頼のコメントが 0 件でも CheckRun を読み取って `autoReview` を構築する（依頼が 0 件なら `markers` は空であり、`pulls/<n>/reviews` は読まない）。

+**`/runpr` での扱い。** `fixprguard` は `sourcery` で `autoReview` の出力を保持するが、現在の `/runpr` の運用では Sourcery AI を手動依頼のみとして扱い、`autoReview` を無視する（待たず、マージの質問の要約にも示さない。[ADR-0013](../adr/0013-review-setup.md)）。下の表の `autoReview` に関する記述は、バイナリの出力の仕様である。
+
 **プロファイル。**

 | `profile` | 対象 CheckRun の `name` | 特徴 |
````

## 8. 成功基準 (Success Criteria)

- すべての受け入れ基準（AC-01〜AC-09）が §7 の検証方法で確認されていること。
- `make test && make lint` がエラーなく通ること。
- `internal/fixprguard/` および `cmd/fixprguard/` に変更が入っていないこと。
- `docs/dev/adr/0042-implementation-model-tiers.md` の編集上の訂正がコミットメッセージの `Editorial correction:` 行に記録されていること。

## 9. 次のステップ (Next Steps)

- 本 3 文書 PR（`01_requirements.md`・`02_architecture.md`・`03_implementation_plan.md`・`ADR-0013`）のレビューと承認・マージ後、`/runplan 0138` を実行してフェーズ 1 を実装する。

## 変更履歴

- 2026-11-30 承認（isseis、#1236）
