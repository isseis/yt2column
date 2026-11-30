# アーキテクチャ設計書：Sourcery AI の自動の PR レビューを切り、手動依頼のみの運用に揃える

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-30 |
| Review date | 2026-11-30 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

- **コマンド定義側での切り替え（`fixprguard` 無変更）:** `internal/fixprguard/`・`cmd/fixprguard/` とプロトコル番号（`9`、`internal/fixprguard/types.go:21`、`4aa6725e2bcd` 時点）は変更せず、`/runpr`（`.claude/commands/runpr.md`）が `fixprguard review-state` の出力のうち `autoReview` を無視して手動依頼（`state`・`request`・`response`・`markers`）のみを扱う。
- **CodeRabbit と Sourcery AI の対称化:** `_context.md` の `### PR reviewers` 表で両社の `Mode` を `manual` に揃え、`/runpr`・`/fixpr`・`_lib/pr-review-escalation.md` の手順から自動の PR レビュー固有の状態管理と分岐を取り除く。
- **信頼の境界の維持:** `fixprguard` の `head`・`interaction-limits`・`mentions`・`review-state`・`list`・`ci-checks`、および `internal/ghci` による外部 CheckRun と CI の分離は現状のまま維持する（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）。

### 1.2. 設計の際に決めたこと（2026-11-30）

要件定義（`01_requirements.md`）から追加で人が判断すべき設計上の分岐は生じなかった。要件定義で確定した方針に沿って、以下のように構造を定める。

- `cmd/yt2column/fixpr_docs_test.go:454`（`4aa6725e2bcd` 時点）の `wantPRReviewers` で `sourcery-ai` の `mode` を `"manual"` に改め、`TestContextReviewerRowsMalformed`（`fixpr_docs_test.go:734-777`）のフィクスチャ `sourceryRow` も `"manual"` に揃える。`checkPRReviewers`（`fixpr_docs_test.go:612`）の宣言済みモード文法（`"manual"` / `"auto+manual"`）はそのまま残し、`_context.md` の実値は `wantPRReviewers` で `"manual"` に固定する。
  - ADR の判断: なし（ガードテスト内部の期待値更新でありタスク内に閉じるため）。

### 1.3. 概念モデル

N/A（簡易な進め方。新規パッケージや実行時データフローの追加はなく、コマンド定義・文書・ガードテストの更新にとどまるため Mermaid 図は省略する）。

## 2. システム構成 (System Structure)

本タスクは Go の本番・ツール実行コード（`cmd/yt2column` 本体・`cmd/fixprguard`・`internal/`）を変更しない。変更対象は `.claude/commands/` 配下のコマンド定義・共有手順、`CLAUDE.md`・`docs/` 配下の運用文書および ADR、ならびに `_context.md` を検証する文書ガードテスト（`cmd/yt2column/fixpr_docs_test.go`）に限る。

`fixprguard review-state` はバイナリ契約を維持するため、`--profile sourcery` 呼び出し時に引き続き `autoReview` フィールドを JSON 出力に含める（`internal/fixprguard/review_state.go:395, 588, 1312`、`4aa6725e2bcd` 時点）。`/runpr` はこの `autoReview` を読み捨て、`state`・`reason`・`indeterminateReason`・`head`・`now`・`request`・`response`・`indeterminateUrls`・`markers` のみを参照する（`now` は `.claude/commands/runpr.md:1451` の手動依頼タイムアウト報告で使用）。

なお、`internal/fixprguard/review_state.go:576-590`（`4aa6725e2bcd` 時点）の非対称性（`coderabbit` は依頼コメント 0 件で早期終了するのに対し、`sourcery` は `autoReview` 構築のため依頼 0 件でも全コミットの CheckRun を GraphQL で取得する）は、プロトコル番号引き上げを避ける決定の受け入れコストとして残る。これに伴う残留失敗モードと対処は §4 に記す。

## 3. コンポーネント設計 (Component Design)

### 3.1. データ構造・インターフェース

N/A（新規の型・インターフェース・エラー型の追加および既存型の変更はない）。

### 3.2. コンポーネント責務と変更対象ファイル一覧

| ファイル | 役割と変更内容 | 対応 F / AC |
|---|---|---|
| `.claude/commands/_context.md` | `### PR reviewers` 表（384 行、`4aa6725e2bcd` 時点）の `sourcery-ai` 行の `Mode` を `` `manual` `` に変更し、表の説明（379 行）と `Guard tool` の説明（375 行）を「手動の PR レビュー状態」の運用に揃える | F-001 (AC-01), F-003 (AC-07) |
| `cmd/yt2column/fixpr_docs_test.go` | `wantPRReviewers`（454 行、`4aa6725e2bcd` 時点）の `sourcery-ai` の `mode` を `"manual"` に変更し、`TestContextReviewerRowsMalformed`（734, 773, 775, 777 行）の `sourceryRow` および期待行を `"manual"` に更新する | F-001 (AC-02) |
| `.claude/commands/runpr.md` | フロントマター（2 行）・冒頭説明（17, 71-73 行）・step 3（433-450, 529-557, 586-588 行）・step 4（779-797, 1094-1095, 1152, 1169-1171, 1214-1237, 1374-1399 行）から `TIMED_OUT_AUTO`・`FIRST_SEEN_AUTO`・自動の PR レビュー待機・`autoReview` 変化での差し戻し・詳細ファイルと要約 kind 16 での `autoReview` 表示・手動依頼時の `autoReview` 重複防止分岐（および 1376-1377 行の括弧内理由）を削除し、`autoReview` は無視する旨を明記する。手動依頼の `skipped` 扱いと直近のレビュー済みコミット（`LAST_REVIEWED`）和集合・依頼先選択は維持する | F-002 (AC-03, AC-04) |
| `.claude/commands/fixpr.md` | 「Convergence policy」（142-146 行、`4aa6725e2bcd` 時点）の自動の PR レビューに関する記述を、CodeRabbit・Sourcery AI とも自動の PR レビューなし（手動依頼のみ）に改める | F-002 (AC-05) |
| `.claude/commands/_lib/pr-review-escalation.md` | 冒頭（7-10 行）および `LAST_REVIEWED` 説明（22-25 行、`4aa6725e2bcd` 時点）から Sourcery AI の自動の PR レビュー前提の記述を外す | F-002 (AC-05) |
| `CLAUDE.md` | PR レビュー運用の段落（287-295 行、`4aa6725e2bcd` 時点）を、CodeRabbit・Sourcery AI とも手動依頼のみである記述に更新する | F-003 (AC-07) |
| `docs/dev/guides/fixprguard_guide.md` | `review-state` の節（313, 319, 326, 358, 376 行付近、`4aa6725e2bcd` 時点）で、`fixprguard` の実装と値表（`AutoReviewStates` を含む）は維持したまま、現在の `/runpr` 運用では Sourcery AI を手動依頼のみとして `autoReview` を無視する旨を注記する | F-003 (AC-07, AC-08) |
| `docs/translation_glossary.md` | `手動の PR レビュー`・`完了の印`・`自動の PR レビュー`（119-121 行、`4aa6725e2bcd` 時点）の定義を、手動依頼のみ運用および `fixprguard` が `autoReview` を保持しつつ `/runpr` が無視する実態に合わせる | F-003 (AC-07) |
| `docs/dev/adr/0042-implementation-model-tiers.md` | 背景（13 行、`4aa6725e2bcd` 時点）の「CodeRabbit に手動で頼む」を「CodeRabbit または Sourcery AI に手動で頼む」へ改める（決定の変更を伴わない編集上の訂正） | F-003 (AC-07) |
| `docs/dev/adr/0013-review-setup.md` / `docs/dev/adr/README.md` | 本 3 文書 PR で改訂済み。題名・決定・採らなかった案・結果・経緯および索引行を新運用に整合させる | F-004 (AC-09) |

**変更しないコンポーネントと理由:**

- `internal/fixprguard/`・`cmd/fixprguard/`・`cmd/fixprguard/docs_test.go`: プロトコル番号 `9` とバイナリ契約を維持する決定（AC-06, AC-08）。
- `docs/dev/adr/0047-runpr-merge-question.md`: 「決定」はすでに CodeRabbit・Sourcery AI の手動併用と整合しており、「採らなかった案」「経緯」は過去の判断記録であるため変更しない。
- `docs/dev/adr/0015-untrusted-review-threads.md`: `fixprguard mentions` の `sourcery-ai[bot]` 定型コメント除外は手動の PR レビューでも必要であるため変更しない。

### 3.3. `runpr.md` の変更詳細（境界と維持する振る舞い）

- **step 3（待機と再チェック）:**
  - `TIMED_OUT_AUTO` と `FIRST_SEEN_AUTO` の状態変数を削除する。
  - 待機条件は「いずれかのレビュアーが `unreadable`（`call-failed`、15 分上限内）」または「いずれかのレビュアーが `state == "waiting"`（手動依頼が進行中）」のみとする。
  - `fixpr` が新しい `head` を push した後に step 3 の先頭へ戻る理由は、`mentions`・`review-state`（`LAST_REVIEWED` と手動依頼状態）・`list`・Escalation・CI を新しい `head` で再確認するためとし、Sourcery AI の自動の PR レビュー待機への言及を削除する。
- **step 4（ラウンドごとの確認・要約・手動依頼）:**
  - ラウンドごとの変化検知は `state`・`reason`・`request.id`・`markers` のみを対象とし、`autoReview` の変化では step 3 に戻さない。
  - 詳細ファイルから `autoReview` の記載を外す。
  - 要約 kind 16（`PR レビュー (Sourcery AI)`）の表示条件を `request != null`、`len(markers) > 0`、または `state == "unreadable"`（`reason == "limit"`）とし（いずれも該当しなければ `autoReview` が非 null でも行自体を表示しない）、CodeRabbit の kind 15（`.claude/commands/runpr.md:1203-1213`、`4aa6725e2bcd` 時点）と対称に、最新依頼の `state` で分岐する構成に揃える。
    - 最新依頼が `completed`: `PR レビュー (Sourcery AI): <12-hex SHA> 完了（<URL>、本文に指摘やレビューしなかったファイルの知らせがありうる）`
    - 最新依頼が実行前に異常終了済み（`rate-limited`・`skipped`・`unrecognized`・`timed-out`）: `PR レビュー (Sourcery AI): <割り当て切れ|スキップ|判定できない終わり方|時間切れ>（<request.url>）`（`response.url` があれば併記し、`markers` が非空なら直前の完了の印を `；直前の完了 <12-hex SHA>（<URL>、本文に指摘やレビューしなかったファイルの知らせがありうる）` として併記する）
    - `unreadable`（`reason == "limit"`）: `PR レビュー (Sourcery AI): 読めない（上限）`
    （最新依頼の `state` を先に見ることで、同一 `head` 上で過去に完了した手動依頼のあとに再依頼が異常終了した場合でも、最新の失敗が要約から隠れない。）
  - 手動の PR レビュー依頼（step 4 項目 3 の sub-step 2、`.claude/commands/runpr.md:1374-1399`）から `autoReview` による待機・重複防止分岐、および 1376-1377 行の自動の PR レビュー前提の括弧内理由（`(so returning to the merge question on an already-timed-out automatic review keeps the preparation intact)`）を削除し、CodeRabbit と同じ手順で `state` のみを見て `mergepr discard` および `gh pr comment` を実行する。

## 4. エラーハンドリング設計 (Error Handling Design)

新規エラー型の追加や `fixprguard` のエラー分類変更はない。`/runpr` の既存のフェイルクローズ停止（手動依頼の有無を問わない `indeterminate`・`unreadable (rejected)`・15 分連続の `unreadable (call-failed)`、および待機中の手動依頼の `rate-limited`・`skipped`・`unrecognized`・`timed-out`・`unreadable (limit)`）は維持する。

**`fixprguard` 無変更に伴う残留失敗モードと対処:**

`internal/fixprguard/review_state.go:576-590`（`4aa6725e2bcd` 時点）で `ProfileSourcery` は手動依頼 0 件でも GraphQL `readRuns` を実行するため、Sourcery へ手動依頼していない PR でも以下が発生しうる。

- **`unreadable (call-failed)`:** GraphQL 呼び出しの失敗や読取中の head 更新。`/runpr` は最大 15 分リトライ後に停止する。回復手順は一過性障害の解消後に `/runpr` を再実行する。
- **`unreadable (rejected)`:** Sourcery 側の CheckRun 形式変化による厳密検査失敗。`/runpr` は即座に停止する。回復手順は `fixprguard` の判定を直すか、緊急時は利用者が GitHub で確認のうえ `/mergepr <PR>` を直接実行する。
- **`unreadable (limit)`:** コミット数・CheckSuite 数・CheckRun 数上限超過。手動依頼待機中でなければ停止せず、マージの質問の要約 kind 16 に `読めない（上限）` と表示し `markers` を空として続行する。

## 5. セキュリティ考慮事項 (Security Considerations)

- N/A（`docs/dev/security.md` の適用条件に該当しない）。
- 開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）について、`fixprguard` の厳密 JSON 検査、自動レビュアーの一覧（`coderabbitai`・`sourcery-ai`）、拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）、および手動依頼時の `state: "skipped"` 等によるフェイルクローズ停止はすべて維持する。
- **運用前提とラベル関連の失敗モード:**
  - **前提:** 通常の PR には `sourcery-ai` ラベルを付けない（Sourcery 側のラベル許可リスト `['sourcery-ai']` により自動の PR レビューが抑止されている前提）。
  - **ラベルなし PR での未検証リスク:** `@sourcery-ai review` が `⏭️ Skipped` を返す場合、`fixprguard review-state` は `state: "skipped"` を返して `/runpr` を停止させるため、未レビューの変更をレビュー済みと誤認することはない。
  - **誤って `sourcery-ai` ラベルが付いた場合（または外部設定のずれが生じた場合）の失敗モード:** `/runpr` は `autoReview` を待機・監視しないため、(1) `PRE_MERGE` コミット（`runpr.md` のマージ準備コミット）がない PR では step 3 の `fixprguard list` 後に自動の PR レビューが開いたスレッドを拾わずにマージへ進みうる、(2) 自動の PR レビューが `head` 上で進行中のときに手動依頼 `@sourcery-ai review` を投稿すると `responseOf`（`internal/fixprguard/review_state.go:1356-1393`、`4aa6725e2bcd` 時点）が重複 CheckRun を `indeterminate (competing-runs)` と判定して `/runpr` が停止する。対処として、`/runpr` が `autoReview` を無視する運用の間は `sourcery-ai` ラベルを手動付与しないこと。万一競合した場合は GitHub 上で進行中のレビューの完了を待ち、ラベルを外して再依頼するか `/runpr` を再実行する。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A（簡易な進め方。新たな実行時処理フローの追加はなく、既存 `/runpr` フローからの分岐削除のみのため Mermaid 図は省略する）。

## 7. テスト戦略 (Test Strategy)

- **文書ガードテスト（`go test -tags test ./cmd/yt2column ./cmd/fixprguard ./internal/pipeline`）:**
  - `cmd/yt2column/fixpr_docs_test.go` の `TestContextAndCommandsAgree`・`TestContextReviewerRowsMalformed` で `_context.md` の `sourcery-ai` 行が `manual` であること、および不正な `PR reviewers` 行が検出されることを検証する（AC-01, AC-02）。
  - `cmd/fixprguard/docs_test.go`（`TestDocumentedInvocationsParse`・`TestGuideListsReviewStateValues`・`TestDocumentedProtocolMatches` 等）で、`runpr.md`・`fixpr.md` の `fixprguard` 呼び出し構文・プロトコル番号 `9`・`fixprguard_guide.md` の全値表がバイナリと一致することを検証する（AC-08）。
  - `cmd/yt2column/adr_test.go` の `TestADRRecords` で ADR-0013・ADR-0042 と `docs/dev/adr/README.md` の整合を検証する（AC-09）。
- **差分検証（`diff`）:**
  - 実装 PR の全変更ファイル一覧（記録した差分の読み取り: recorded diff reading）により、`internal/fixprguard/` および `cmd/fixprguard/` に差分がないことを検証する（AC-06）。
- **PR レビューでの目視確認（`manual`）:**
  - 自然言語で記述された手順・ガイド・用語集・ADR 本文の整合（AC-03, AC-04, AC-05, AC-07）は PR レビューで確認する。
- **統合テスト・セキュリティテスト:** N/A（Go 実行コードの変更なし）。

## 8. 実装の優先順位 (Implementation Priorities)

変更対象がコマンド定義・関連文書・文書ガードテストに閉じており、`_context.md` と `cmd/yt2column/fixpr_docs_test.go` は同時に更新してグリーンゲート（`make test && make lint`）を通す必要があるため、単一フェーズ（フェーズ 1）で一括実装する。

1. **フェーズ 1:** `_context.md`・`cmd/yt2column/fixpr_docs_test.go`・`runpr.md`・`fixpr.md`・`_lib/pr-review-escalation.md`・`CLAUDE.md`・`fixprguard_guide.md`・`translation_glossary.md`・`ADR-0042`（編集上の訂正）の更新と検証。

## 9. 将来の拡張性 (Future Extensibility)

- 将来、別タスクで `fixprguard` のプロトコル番号を上げる機会があれば、その際に `review-state` の `autoReview` フィールド・`AutoReview`/`AutoReviewState` 型・依頼 0 件時の CheckRun 読み取りをまとめて整理できる。
- 万一、Sourcery 側のラベル許可リスト設定の下でラベルなし PR への `@sourcery-ai review` が通らないことが実運用で判明した場合は、後続タスクで Sourcery 側の設定変更または手動依頼時のラベル付与を検討する。

## 変更履歴

- 2026-11-30 承認（isseis、#1236）
