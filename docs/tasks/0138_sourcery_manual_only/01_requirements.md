# 要件定義書：Sourcery AI の自動の PR レビューを切り、手動依頼のみの運用に揃える

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `simple` |
| Created | 2026-11-30 |
| Review date | 2026-11-30 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** Sourcery AI の push 時の自動の PR レビューを運用対象から外し、CodeRabbit と同じく `/runpr` のマージの質問で利用者が選んだときだけ手動の PR レビューを依頼する運用に揃える。

**対応 issue:** [#1230](https://github.com/isseis/yt2column/issues/1230)

**背景:**

[ADR-0013](../../dev/adr/0013-review-setup.md) と `.claude/commands/_context.md:381-384`（`### PR reviewers` 表、384 行目が `sourcery-ai` 行）は、Sourcery AI の Mode を `auto+manual` とし、`/runpr` が `head` 上の自動の PR レビューを最大 15 分待機してマージの質問の要約に示す設計になっている（`.claude/commands/runpr.md:529-552, 1214-1237`）。

しかし 2026-11-30 の確認時点で、Sourcery AI 側の設定は `review labels: ['sourcery-ai']` に絞られており、ラベルの付かない通常の PR では push 時の `Sourcery review` CheckRun が `completed / skipped`（タイトル `⏭️ Skipped`）になる。直近 15 件の PR（#1204〜#1229）で自動の PR レビューは走っておらず、最後の自動の PR レビューは #1103（2026-11-24）だった。

なお、`internal/fixprguard/review_state.go:489-495, 1471-1472` は `COMPLETED / SKIPPED / ⏭️ Skipped` を `RunSkipped`・`AutoSkipped`（`"skipped"`）として即座に終了状態に分類し、`.claude/commands/runpr.md:529-552` は `autoReview.state == "running"` の間だけ待機する。そのため、現在の `/runpr` は `⏭️ Skipped` を受けて 15 分待ちきることはなく、即座に抜けて要約に `自動 スキップ` を表示する（一方、手動の PR レビューの依頼に対する `RunSkipped` は `state: "skipped"` として `/runpr` を停止させる。`review_state.go:1288-1289`・`runpr.md:511-514`）。

実態に合わせて Sourcery AI を手動依頼のみの運用に正式に揃え、コマンド定義・関連文書・ガードテスト・ADR の記述と前提を一致させる。

**本書が決めること・設計書に委ねること:**

- 本書は、Sourcery AI を手動依頼のみとする運用範囲、`/runpr`・`/fixpr`・エスカレーション手順・`_context.md`・関連文書・ガードテストに求める観測可能な振る舞い、および `fixprguard` 本体を変更しない境界を定める。
- 各ファイルの具体的な変更構成、ガードテストの更新範囲・対象テスト名、変更後の整合確認の設計は `02_architecture.md` に委ねる。

### issue #1230 で決めたこと

- Sourcery AI の push での自動の PR レビューを切る運用に正式に移り、CodeRabbit と同じく `/runpr` のマージの質問で利用者が選んだときだけ手動で依頼する。
  - 理由: 実態として自動の PR レビューが動いておらず、手動依頼のみの運用に揃えることで前提のずれと無駄な待機・表示をなくすため。
- `.claude/commands/_context.md` の `PR reviewers` 表で `sourcery-ai` の `Mode` を `manual` にする。
  - 理由: 運用実態と `PR reviewers` 表の宣言を一致させるため。
- `/runpr`（`runpr.md`・`_lib/pr-review-escalation.md`・`fixpr.md`）から Sourcery AI の自動の PR レビューの待機とマージの質問の要約での表示を外す。
  - 理由: 手動依頼のみの運用では自動の PR レビューの待機や要約表示が不要であり、毎回のマージの質問に `自動 スキップ` が残るノイズをなくすため。
- `CLAUDE.md`・`docs/dev/guides/fixprguard_guide.md`・`docs/translation_glossary.md`・ADR-0013・ADR-0042・ADR-0047・文書ガードテスト（`cmd/yt2column/*_docs_test.go`・`cmd/fixprguard/docs_test.go`）の記述を確認し、整合させる。
  - 理由: 仕様書・運用ガイド・ADR・ガードテストの間で前提が食い違うのを防ぐため。

### 要件定義の際に決めたこと（2026-11-30）

- **進め方:** 簡易な進め方（`simple`）を採る（除外判定の上書き）。
  - 除外判定と理由: 除外対象と判断した。`docs/dev/conventions/requirements_process.md`（「Simple Process」→「Excluded changes」）の「開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）を変える変更：`fixprguard` の変更、またはツールを変えなくても Bot への依頼やレビュー関門の扱いに影響する変更」に該当するため。
  - 上書きの理由: 変更対象が主にコマンド定義と関連文書の整理であり、`fixprguard` 本体を変更しない方針と合わせて 3 文書を 1 本の PR でまとめてレビューするほうが適切と利用者が判断したため。
  - ADR の判断: なし（タスクの進め方の選択は本タスク内に閉じるため）。
- **`fixprguard review-state` の扱い:** `fixprguard` のコードとプロトコル番号（現在 `9`、`internal/fixprguard/types.go:21`）は変更せず、`/runpr` 側で `review-state` 出力の `autoReview` フィールドを無視する。
  - 理由: `fixprguard` の再インストール（プロトコル番号の引き上げ）を避け、変更をコマンド定義・文書・文書ガードテストに限定するため。`fixprguard` の `autoReview` 出力および `docs/dev/guides/fixprguard_guide.md` の値表はバイナリの実装に合わせて維持し、`/runpr` が `autoReview` を無視する旨をガイドに注記する。
  - ADR の判断: [ADR-0013](../../dev/adr/0013-review-setup.md) を更新する（PR レビューの運用方式と `review-state` の利用方針は既存 ADR-0013 の決定事項であり、その変更は主要決定に当たるため）。
- **Sourcery 側の設定と手動依頼の前提:** Sourcery 側のラベル許可リスト設定（`['sourcery-ai']`）は変更せず維持し、ラベルのない PR に対しても `@sourcery-ai review` の手動依頼が通る前提で進める。
  - 理由: Sourcery の仕様上ラベル許可リストが自動の PR レビューを止める手段になっており、実 PR での事前観測を待たずに進めることを利用者が選んだため。万一、運用時にラベルなし PR への `@sourcery-ai review` が `⏭️ Skipped` などで通らないことが判明した場合は、後続のタスクで Sourcery 側の設定変更または手動依頼時のラベル付与を検討する（未検証リスクとして記録する）。
  - ADR の判断: [ADR-0013](../../dev/adr/0013-review-setup.md) を更新する（自動の PR レビューの停止手段と手動依頼の前提は既存 ADR-0013 の「PR レビューの依頼」の決定事項であるため）。
- **既存 ADR-0042・ADR-0047・ADR-0015 の扱い:** [ADR-0042](../../dev/adr/0042-implementation-model-tiers.md) の背景文（「CodeRabbit に手動で頼む」の箇所）の整合修正は決定の変更を伴わない編集上の訂正とする。[ADR-0047](../../dev/adr/0047-runpr-merge-question.md) は「決定」がすでに CodeRabbit と Sourcery AI の併用として整合しており、履歴の記述もそのまま維持するため変更しない。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の `fixprguard mentions` による `sourcery-ai[bot]` 定型コメント（レビューガイド・7 日間予算超過通知）の除外は手動の PR レビューでも必要であるため変更しない。
  - 理由: 決定が変わるのは ADR-0013 のみであるため。
  - ADR の判断: なし（ADR-0042 の背景文の修正は編集上の訂正であり、ADR-0047・ADR-0015 は変更しないため）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- Sourcery AI の PR レビュー運用を CodeRabbit と同じ「手動依頼のみ」に統一する。
- `/runpr`・`/fixpr`・エスカレーション手順から、Sourcery AI の自動の PR レビューの待機・状態追跡・要約表示を取り除く。
- `_context.md`・`CLAUDE.md`・`fixprguard_guide.md`・`translation_glossary.md`・ADR-0013・ADR-0042・ガードテストの整合を保つ。

### 2.2. スコープ (In Scope)

- `.claude/commands/_context.md` の `### PR reviewers` 表（`sourcery-ai` の `Mode` を `manual` へ変更）および `Guard tool` の説明の更新。
- `.claude/commands/runpr.md` のフロントマター・冒頭説明・step 3・step 4 からの自動の PR レビュー待機・`TIMED_OUT_AUTO`・`FIRST_SEEN_AUTO`・`autoReview` 参照の削除。
- `.claude/commands/fixpr.md`（Convergence policy）および `.claude/commands/_lib/pr-review-escalation.md` の自動の PR レビュー前提の記述の更新。
- `_context.md` の `### PR reviewers` 表を検証する文書ガードテストの更新。
- `CLAUDE.md`・`docs/dev/guides/fixprguard_guide.md`・`docs/translation_glossary.md`・`docs/dev/adr/0042-implementation-model-tiers.md`（編集上の訂正）の更新。
- `docs/dev/adr/0013-review-setup.md` と `docs/dev/adr/README.md` の改訂（本 3 文書 PR で実施済み）。

### 2.3. スコープ外 (Out of Scope)

- `internal/fixprguard/` および `cmd/fixprguard/` のコード変更・プロトコル番号の引き上げ（`autoReview` はバイナリに残し `/runpr` 側で無視する決定）。
- `cmd/fixprguard/docs_test.go` のテスト変更（`fixprguard` 本体とガイドの表が変わらないため）。
- Sourcery AI の GitHub App / ダッシュボード設定の変更、および手動依頼時の自動ラベル付与（ラベル許可リスト維持・`@sourcery-ai review` が通る前提）。
- 自動レビュアーの一覧（`Automated reviewer list`）および拒否するメンション（`Rejected mentions`）からの `sourcery-ai` の削除（手動の PR レビューとスレッド処理は継続するため）。
- `internal/ghci` による CI チェックと外部レビュアー CheckRun の分離の変更（手動の PR レビュー時にも外部 CheckRun の失敗・未完了で CI を止めない挙動を維持するため）。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: `_context.md` の `PR reviewers` 表とガードテストの更新

`.claude/commands/_context.md` の `### PR reviewers` 表で Sourcery AI のモードを手動のみにし、対応するガードテストを合わせる。

**Acceptance Criteria**:
- **AC-01**: `.claude/commands/_context.md` の `### PR reviewers` 表の差分は、`sourcery-ai` 行の `Mode` 列を `` `auto+manual` `` から `` `manual` `` に変えることだけに限られること。
- **AC-02**: `_context.md` の `### PR reviewers` 表を検証する既存の文書ガードテストが `sourcery-ai` の `Mode` を `` `manual` `` として検証し、既存の文書ガードテスト一式が通ること。

#### F-002: `/runpr`・`/fixpr`・エスカレーション手順からの自動の PR レビュー待機の撤去

`/runpr` が `fixprguard review-state` の `autoReview` を無視し、CodeRabbit と Sourcery AI をどちらも手動依頼のみとして扱うようにする。

**Acceptance Criteria**:
- **AC-03**: `.claude/commands/runpr.md` のフロントマター（`description`）・冒頭説明・step 3・step 4 に、Sourcery AI が自動の PR レビューを行う・待機する前提の記述が残らないこと。step 3 および step 4 が `fixprguard review-state` 出力の `autoReview` フィールドを無視して手動依頼（`state`・`request`・`response`・`markers`）のみを参照し、`TIMED_OUT_AUTO`・`FIRST_SEEN_AUTO` の管理、自動の PR レビューの待機条件（15 分上限を含む）、`autoReview` の変化を理由とした step 3 への差し戻し、詳細ファイルへの `autoReview` 記載、および手動依頼時の `autoReview` による重複防止分岐を持たないこと。
- **AC-04**: `.claude/commands/runpr.md` の step 4 マージの質問の要約（kind 16: `PR レビュー (Sourcery AI)`）が、CodeRabbit の kind 15 と同様に最新の手動依頼の `state`・完了の印（`markers`）・`unreadable`（`limit`）のみを表示すること（異常終了した手動依頼として `rate-limited`・`skipped`・`unrecognized`・`timed-out` を扱い、`markers` が非空なら直前の完了を併記する）。自動の PR レビューの状態行（`自動 完了`・`自動 スキップ`・`自動 判定できない終わり方`・`自動 時間切れ`）を表示せず、`request`・`markers`・`unreadable (limit)` のいずれも該当しない場合は `autoReview` が非 null であっても kind 16 の行自体を表示しないこと。直近のレビュー済みコミット（`LAST_REVIEWED`）の和集合判定および `head` 未レビューのレビュアーが残る場合の「先に PR レビューを依頼」と依頼先選択（CodeRabbit・Sourcery AI・マージの質問に戻る）は維持されること。
- **AC-05**: `.claude/commands/fixpr.md` の「Convergence policy」および `.claude/commands/_lib/pr-review-escalation.md` の冒頭・`LAST_REVIEWED` 説明が、CodeRabbit・Sourcery AI のいずれも自動の PR レビューを行わず手動依頼のみである前提で書かれていること。

#### F-003: `fixprguard` の無変更維持と関連文書の整合

`fixprguard` のバイナリ契約を変えずに、開発ガイド・用語集・`CLAUDE.md`・関連 ADR の記述を新しい運用に揃える。

**Acceptance Criteria**:
- **AC-06**: 本タスクの実装 PR において、`internal/fixprguard/` および `cmd/fixprguard/` に変更が入らないこと（変更ファイル一覧にこれら配下のファイルが含まれないこと）。
- **AC-07**: 次の 5 文書が新運用に揃っていること。(1) `CLAUDE.md` の PR レビュー運用の段落が CodeRabbit・Sourcery AI とも手動依頼のみである旨に更新されていること、(2) `.claude/commands/_context.md` の `Guard tool` 行と `### PR reviewers` 表の説明が手動の PR レビュー状態の運用に揃っていること、(3) `docs/dev/guides/fixprguard_guide.md` の `review-state` の節に「`fixprguard` は `autoReview` 出力を保持するが、現在の `/runpr` 運用では Sourcery AI を手動依頼のみとして `autoReview` を無視する」旨の注記があること、(4) `docs/translation_glossary.md` の `手動の PR レビュー`・`完了の印`・`自動の PR レビュー` の説明が新運用に揃っていること、(5) `docs/dev/adr/0042-implementation-model-tiers.md` の背景文が「CodeRabbit または Sourcery AI に手動で頼む」に更新されていること。
- **AC-08**: `docs/dev/guides/fixprguard_guide.md` の `review-state` の各値表が `fixprguard` の実装と一致したまま維持され、`fixprguard` の文書ガードテスト一式が通ること。

#### F-004: ADR-0013 の改訂

PR レビュー体制の決定変更を [ADR-0013](../../dev/adr/0013-review-setup.md) と索引に記録する。

**Acceptance Criteria**:
- **AC-09**: `docs/dev/adr/0013-review-setup.md` の題名・`決定`・`採らなかった案`・`結果`・`経緯`、および `docs/dev/adr/README.md` の ADR-0013 の行が、Sourcery AI の手動依頼のみ運用への移行（2026-11-30 の確認結果、`fixprguard` 無変更と `/runpr` での `autoReview` 無視、Sourcery 側のラベル許可リスト維持の前提と未検証リスク）を反映しており、既存の ADR ガードテストが通ること。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- N/A（実行時コードの変更はなく、`/runpr` が Sourcery AI の自動の PR レビューを待たなくなることで待機時間は短縮側にのみ働く）。

### 4.2. セキュリティ (Security)

- N/A（`docs/dev/security.md` の適用条件 — `yt-dlp` 起動・API キー・キャッシュ・LLM API 通信・記事への信頼できないテキスト埋め込み — に該当しない）。
- 開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）については、`fixprguard` の `head`・`interaction-limits`・`mentions`・`review-state`・`list`・`ci-checks`、自動レビュアーの一覧（`coderabbitai`・`sourcery-ai`、`.claude/commands/_context.md:373`）、および拒否するメンション（`@codex`・`@coderabbitai`・`@sourcery-ai`・`@sourceryai`、`.claude/commands/_context.md:374`）の検査をすべて現状のまま維持し、外部入力の検証を緩めない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- 既存のフェイルクローズ挙動（`.claude/commands/runpr.md:502-520`）を維持する。具体的には、(1) 手動依頼の有無を問わない `indeterminate`・`unreadable`（`rejected`、および 15 分連続の `call-failed`）での `/runpr` 停止、および (2) この実行が待機した手動依頼の異常終了（`rate-limited`・`skipped`・`unrecognized`・`timed-out`・待機中の `unreadable (limit)`）での `/runpr` 停止をそのまま保つ。

### 4.4. 互換性 (Compatibility)

- `fixprguard` のプロトコル番号（`9`、`internal/fixprguard/types.go:21`）と CLI・JSON 契約を維持するため、既存のインストール済み `fixprguard` を再インストールせずに `/runpr` をそのまま実行できる。

### 4.5. 保守性 (Maintainability)

- CodeRabbit と Sourcery AI の `/runpr` 手順を対称な「手動依頼のみ」に揃えることで、`runpr.md` の分岐と状態管理を簡素化する。

## 5. 制約条件 (Constraints)

- `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」および `CLAUDE.md` の文書言語・ガードテスト方針に従う。
- 未検証リスク: Sourcery 側のラベル許可リスト（`['sourcery-ai']`）を維持した状態で、ラベルのない PR に対する `@sourcery-ai review` の手動依頼が実際にレビューを実行するかは未観測である。手動依頼が `⏭️ Skipped` で終わる場合は、既存の `state: "skipped"` 停止経路で検出される。
- `docs/dev/adr/0042-implementation-model-tiers.md` の背景文の修正は編集上の訂正として扱い、コミットメッセージに `Editorial correction:` 行を残す（`docs/dev/conventions/adr.md`「Editorial corrections」）。

## 6. 用語集 (Glossary)

用語は `docs/translation_glossary.md` と統一する。

- **手動の PR レビュー（manual PR review）:** 依頼のコメントで始まる CodeRabbit または Sourcery AI の PR レビュー。
- **完了の印（completion marker）:** 手動の PR レビューがあるコミットまでのレビューを終えたことを示す CheckRun の値（`fixprguard review-state` の `markers`）。
- **自動の PR レビュー（automatic PR review）:** 依頼のコメントなしに push を契機として行われる PR レビュー。本タスク以降、`/runpr` は待機も表示も行わず、`fixprguard review-state` の `autoReview` 出力は無視する。

## 変更履歴

- 2026-11-30 承認（isseis、#1236）
