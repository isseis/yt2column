# アーキテクチャ設計書：Sourcery AI の自動 PR レビューを切り、手動依頼のみの運用に揃える

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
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

N/A（簡易プロセス。新規パッケージや実行時データフローの追加はなく、コマンド定義・文書・ガードテストの更新にとどまるため Mermaid 図は省略する）。

## 2. システム構成 (System Structure)

本タスクは Go の本番・ツール実行コード（`cmd/yt2column` 本体・`cmd/fixprguard`・`internal/`）を変更しない。変更対象は `.claude/commands/` 配下のコマンド定義・共有手順、`CLAUDE.md`・`docs/` 配下の運用文書および ADR、ならびに `_context.md` を検証する文書ガードテスト（`cmd/yt2column/fixpr_docs_test.go`）に限る。

`fixprguard review-state` はバイナリ契約を維持するため、`--profile sourcery` 呼び出し時に引き続き `autoReview` フィールドを JSON 出力に含める（`internal/fixprguard/review_state.go:395, 588, 1312`、`4aa6725e2bcd` 時点）。`/runpr` はこの `autoReview` を読み捨て、`state`・`reason`・`indeterminateReason`・`head`・`request`・`response`・`indeterminateUrls`・`markers` のみを参照する。

## 3. コンポーネント設計 (Component Design)

### 3.1. データ構造・インターフェース

N/A（新規の型・インターフェース・エラー型の追加および既存型の変更はない）。

### 3.2. コンポーネント責務と変更対象ファイル一覧

| ファイル | 役割と変更内容 | 対応 F / AC |
|---|---|---|
| `.claude/commands/_context.md` | `### PR reviewers` 表（381 行、`4aa6725e2bcd` 時点）の `sourcery-ai` 行の `Mode` を `` `manual` `` に変更し、表の説明（376 行）と `Guard tool` の説明（372 行）を「手動 PR レビュー状態」の運用に揃える | F-001 (AC-01), F-003 (AC-07) |
| `cmd/yt2column/fixpr_docs_test.go` | `wantPRReviewers`（454 行、`4aa6725e2bcd` 時点）の `sourcery-ai` の `mode` を `"manual"` に変更し、`TestContextReviewerRowsMalformed`（734, 773, 775, 777 行）の `sourceryRow` および期待行を `"manual"` に更新する | F-001 (AC-02) |
| `.claude/commands/runpr.md` | frontmatter（2 行）・冒頭説明（17, 71-73 行）・step 3（433-450, 529-557, 586-588 行）・step 4（779-797, 1094-1095, 1152, 1169-1171, 1214-1237, 1374-1400 行）から `TIMED_OUT_AUTO`・`FIRST_SEEN_AUTO`・自動 PR レビュー待機・`autoReview` 変化での差し戻し・詳細ファイルと要約 kind 16 での `autoReview` 表示・手動依頼時の `autoReview` 重複防止分岐を削除し、`autoReview` は無視する旨を明記する。手動依頼の `skipped` 扱いと `LAST_REVIEWED` 和集合・依頼先選択は維持する | F-002 (AC-03, AC-04) |
| `.claude/commands/fixpr.md` | 「Convergence policy」（142-146 行、`4aa6725e2bcd` 時点）の自動 PR レビューに関する記述を、CodeRabbit・Sourcery AI とも自動 PR レビューなし（手動依頼のみ）に改める | F-002 (AC-05) |
| `.claude/commands/_lib/pr-review-escalation.md` | 冒頭（7-10 行）および `LAST_REVIEWED` 説明（22-25 行、`4aa6725e2bcd` 時点）から Sourcery AI 自動 PR レビュー前提の記述を外す | F-002 (AC-05) |
| `CLAUDE.md` | PR レビュー運用の段落（286-295 行、`4aa6725e2bcd` 時点）を、CodeRabbit・Sourcery AI とも手動依頼のみである記述に更新する | F-003 (AC-07) |
| `docs/dev/guides/fixprguard_guide.md` | `review-state` の節（313, 319, 326, 358, 376 行付近、`4aa6725e2bcd` 時点）で、`fixprguard` の実装と値表（`AutoReviewStates` を含む）は維持したまま、現在の `/runpr` 運用では Sourcery AI を手動のみとして `autoReview` を無視する旨を注記する | F-003 (AC-07, AC-08) |
| `docs/translation_glossary.md` | `手動の PR レビュー`・`完了の印`・`自動の PR レビュー`（119-121 行、`4aa6725e2bcd` 時点）の定義を、手動依頼のみ運用および `fixprguard` が `autoReview` を保持しつつ `/runpr` が無視する実態に合わせる | F-003 (AC-07) |
| `docs/dev/adr/0042-implementation-model-tiers.md` | 背景（13 行、`4aa6725e2bcd` 時点）の「CodeRabbit に手動で頼む」を「CodeRabbit または Sourcery AI に手動で頼む」へ改める（決定の変更を伴わない編集上の訂正） | F-003 (AC-07) |
| `docs/dev/adr/0013-review-setup.md` / `docs/dev/adr/README.md` | 本 3 文書 PR で改訂済み。題名・決定・採らなかった案・結果・経緯および索引行を新運用に整合させる | F-004 (AC-09) |

**変更しないコンポーネントと理由:**

- `internal/fixprguard/`・`cmd/fixprguard/`・`cmd/fixprguard/docs_test.go`: プロトコル番号 `9` とバイナリ契約を維持する決定（AC-06, AC-08）。
- `docs/dev/adr/0047-runpr-merge-question.md`: 「決定」はすでに CodeRabbit・Sourcery AI の手動併用と整合しており、「採らなかった案」「経緯」は過去の判断記録であるため変更しない。
- `docs/dev/adr/0015-untrusted-review-threads.md`: `fixprguard mentions` の `sourcery-ai[bot]` 定型コメント除外は手動レビューでも必要であるため変更しない。

### 3.3. `runpr.md` の変更詳細（境界と維持する振る舞い）

- **step 3（待機と再チェック）:**
  - `TIMED_OUT_AUTO` と `FIRST_SEEN_AUTO` の状態変数を削除する。
  - 待機条件は「いずれかのレビュアーが `unreadable`（`call-failed`、15 分上限内）」または「いずれかのレビュアーが `state == "waiting"`（手動依頼が進行中）」のみとする。
  - `fixpr` が新しい `head` を push した後に step 3 の先頭へ戻る理由は、`mentions`・`review-state`（`LAST_REVIEWED` と手動依頼状態）・`list`・Escalation・CI を新しい `head` で再確認するためとし、Sourcery AI 自動レビュー待機への言及を削除する。
- **step 4（ラウンドごとの確認・要約・手動依頼）:**
  - ラウンドごとの変化検知は `state`・`reason`・`request.id`・`markers` のみを対象とし、`autoReview` の変化では step 3 に戻さない。
  - 詳細ファイルから `autoReview` の記載を外す。
  - 要約 kind 16（`PR レビュー (Sourcery AI)`）の表示条件を `request != null`、`len(markers) > 0`、または `state == "unreadable"`（`reason == "limit"`）とし、優先順を (1) `markers` に `head` の完了の印あり、(2) 異常終了済みの手動依頼（`rate-limited`・`skipped`・`unrecognized`・`timed-out`）、(3) 祖先コミットの完了の印、(4) `unreadable`（`limit`）の 4 段階に整理する（CodeRabbit の kind 15 と対称にしつつ、Sourcery 固有の手動 `skipped` を保持する）。
  - 手動 PR レビュー依頼（step 4 項目 3 の sub-step 2）から `autoReview` による待機・重複防止分岐を削除し、CodeRabbit と同じ手順で `state` のみを見て `mergepr discard` および `gh pr comment` を実行する。

## 4. エラーハンドリング設計 (Error Handling Design)

N/A（新規エラー型の追加や `fixprguard` のエラー分類変更はない。`/runpr` の手動依頼異常終了 — `indeterminate`・`unreadable`・`rate-limited`・`skipped`・`unrecognized`・`timed-out` — における停止動作は現状どおり維持する）。

## 5. セキュリティ考慮事項 (Security Considerations)

- N/A（`docs/dev/security.md` の適用条件に該当しない）。
- 開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）について、`fixprguard` の厳密 JSON 検査、信頼する自動レビュアー一覧（`coderabbitai`・`sourcery-ai`）、拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`）、および手動依頼時の `state: "skipped"` 等によるフェイルクローズ停止はすべて維持する。
- 未検証リスク（Sourcery 側のラベル許可リスト `['sourcery-ai']` の下でラベルなし PR への `@sourcery-ai review` が `⏭️ Skipped` になる可能性）は、発生しても `fixprguard review-state` が `state: "skipped"` を返して `/runpr` を停止させるため、未レビューの変更をレビュー済みと誤認することはない。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A（簡易プロセス。新たな実行時処理フローの追加はなく、既存 `/runpr` フローからの分岐削除のみのため Mermaid 図は省略する）。

## 7. テスト戦略 (Test Strategy)

- **文書ガードテスト（`go test -tags test ./cmd/yt2column ./cmd/fixprguard ./internal/pipeline`）:**
  - `cmd/yt2column/fixpr_docs_test.go` の `TestContextReviewers`・`TestContextReviewerRowsMalformed` で `_context.md` の `sourcery-ai` 行が `manual` であること、および不正な `PR reviewers` 行が検出されることを検証する（AC-01, AC-02）。
  - `cmd/fixprguard/docs_test.go`（`TestDocumentedInvocationsParse`・`TestGuideListsReviewStateValues`・`TestDocumentedProtocolMatches` 等）で、`runpr.md`・`fixpr.md` の `fixprguard` 呼び出し構文・プロトコル番号 `9`・`fixprguard_guide.md` の全値表がバイナリと一致することを検証する（AC-08）。
  - `cmd/yt2column/adr_test.go` の `TestADRRecords` で ADR-0013・ADR-0042 と `docs/dev/adr/README.md` の整合を検証する（AC-09）。
- **差分検証（`diff`）:**
  - 実装 PR の全変更ファイル一覧（recorded diff reading）により、`internal/fixprguard/` および `cmd/fixprguard/` に差分がないことを検証する（AC-06）。
- **PR レビューでの目視確認（`manual`）:**
  - 自然言語で記述された手順・ガイド・用語集・ADR 本文の整合（AC-03, AC-04, AC-05, AC-07）は PR レビューで確認する。
- **統合テスト・セキュリティテスト:** N/A（Go 実行コードの変更なし）。

## 8. 実装の優先順位 (Implementation Priorities)

変更対象がコマンド定義・関連文書・文書ガードテストに閉じており、`_context.md` と `cmd/yt2column/fixpr_docs_test.go` は同時に更新してグリーンゲートを通す必要があるため、単一フェーズ（フェーズ 1）で一括実装する。

1. **フェーズ 1:** `_context.md`・`cmd/yt2column/fixpr_docs_test.go`・`runpr.md`・`fixpr.md`・`_lib/pr-review-escalation.md`・`CLAUDE.md`・`fixprguard_guide.md`・`translation_glossary.md`・`ADR-0042`（編集上の訂正）の更新と検証。

## 9. 将来の拡張性 (Future Extensibility)

- 将来、別タスクで `fixprguard` のプロトコル番号を上げる機会があれば、その際に `review-state` の `autoReview` フィールド・`AutoReview`/`AutoReviewState` 型・依頼 0 件時の CheckRun 読み取りをまとめて整理できる。
- 万一、Sourcery 側のラベル許可リスト設定の下でラベルなし PR への `@sourcery-ai review` が通らないことが実運用で判明した場合は、後続タスクで Sourcery 側の設定変更または手動依頼時のラベル付与を検討する。
