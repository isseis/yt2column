# 実装計画書：開発フロー全体のレビューのタイミングと役割を解説する開発者向けのガイドを作る

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-02 |
| Review date | - |
| Reviewer | - |
| Comments | `01_requirements.md`・`02_architecture.md` の決定の変更に伴って draft に戻した |

## 1. 実装概要 (Implementation Overview)

### 1.1. 目的

`01_requirements.md`（F-001〜F-007・AC-01〜AC-24）と `02_architecture.md` に基づき、レビュー体制のガイド `docs/dev/guides/review_system.md` を作り、`CLAUDE.md` の Quick Links からリンクし、ADR-0013 の食い違いの記述を消す。

### 1.2. 実装方針

-   ガイドは、`02_architecture.md` の 3.2 節の章立てで、日本語の常体で書く。中身は、実装の時点の `origin/main` の `.claude/commands/` と `_context.md` を読んで書き、各行・各節の出典をその場でリンクする（`01_requirements.md` の AC-13・AC-15）。
-   表と図には、手順のステップ番号、チェックリストの項目、記録行の文法、具体的なモデルの名前と ID を書かない（`01_requirements.md` の AC-20）。
-   ガイドを書くときに参照した、進行中のタスクの変更は入れない。実装の時点の `origin/main` にあるものだけを書く（`01_requirements.md` の 5 章）。
-   `CLAUDE.md` の行と ADR-0013 のリンクは、ガイドと同じ PR で足す（`02_architecture.md` の 2.2 節と 8 章）。
-   テストのコードは変えない（`01_requirements.md` の「要件定義の際に決めたこと」）。

### 1.3. 既存コード調査結果

コミット `83312137` 時点の調査結果は次のとおりである。

-   `docs/dev/guides/review_system.md` はない。`docs/dev/guides/` には、`chief_guide.md`・`claude_output_limit.md`・`cli.md`・`development.md`・`fixprguard_guide.md`・`generation.md`・`mergepr_guide.md`・`numreserve_guide.md`・`openai_output_limit.md`・`pricing_update.md`・`tools_guide.md` がある。
-   `CLAUDE.md` の Quick Links の「Development Guides」は 15 行目から始まり、最後の行は `Developer Tools` の行（27 行目）である。18〜27 行目は `- [<名前>](<パス>) - <説明>` の形で、16〜17 行目は `- <名前>: [<ファイル名>](<パス>) - <説明>` の形である。
-   `internal/devguard/docpaths_test.go:65-89` の `instructionDocs` は、`CLAUDE.md`・`AGENTS.md`・`.claude/commands/`・`.agents/skills/`・`docs/dev/` の下の `.md` を、`readmeGuides`（`generation.md`・`cli.md`・`development.md`、`internal/devguard/helpers_test.go:49`）を除いて集める。`TestInstructionDocPaths`（`internal/devguard/docpaths_test.go:38`）は、それらの相対リンクと、コードスパンに書いた `docs/dev/` の下の `.md` のパスの実在を確かめる。新しいガイドも `CLAUDE.md` も対象になる。
-   ADR-0013 の決定 2（本 PR で足す）は、ガイドを `docs/dev/guides/` の下の名前 `review_system.md` として書き、ガイドがまだないことの食い違いの記述を持つ。
-   ガイドの表と対応表が述べる中身の出典は、`02_architecture.md` の 3.4 節と 3.5 節に挙げた。
-   新しいテストのヘルパーは要らない。

### 1.4. 計画の際に決めたこと（2026-12-02）

-   実装モデル要件を `high` にする。
    -   理由: ガイドは、`.claude/commands/` の約 1 万行の手順を、走る条件・役割・系統を取り違えずに要約する作業である。正本の細部を書き写す、条件を言い換えて意味を変える、といった失敗が起きやすい。
    -   採らなかった案: `low`（`mkplan2.md` step 4 の引き金を字面どおりに当てた値。取り違えを防ぐレビューがない）、`standard+high-review`（PR を開く前に上位モデルのレビューで食い違いを見る案）。
    -   人の答え: `high`。
    -   ADR: なし（値の選択はこのタスクの中で閉じるため）。
-   1 つのフェーズ・1 つの PR にする。ガイド、`CLAUDE.md` の行、ADR-0013 のリンクは、同時に足さないと `TestInstructionDocPaths` が落ちるか、ADR-0013 の食い違いの記述が残る（`02_architecture.md` の 2.2 節）。ガイドの中身を 2 つの PR に分けることもしない。保守の決まりはガイドを作る PR のマージから効くので、章の欠けたガイドが決まりのもとに置かれ、2 本目の PR まで、決まりが直させる記述が足りない。
    -   人には問わなかった。PR のレビューで、この分け方を確かめる。
    -   ADR: なし（実装の分け方は、このタスクの中で閉じるため）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: ガイドの作成とリンク

#### ステップ 1-1: ガイドの冒頭と全体像の図（F-001・F-002・F-007）

-   **変更対象ファイル:**
    -   `docs/dev/guides/review_system.md`（新規）
-   **作業内容:**
    -   [x] 冒頭に、範囲、正本との関係、扱わないもの（試行中の手順、機械的な検査とその正本へのリンク）、保守の決まりを書く（`02_architecture.md` の 3.2 節）。
    -   [x] 1 章に、4 枚のフロー図を `02_architecture.md` の 3.3 節のとおりに描き、各図に短い説明を添える。
    -   [x] 図の各レビューと順序・並行・条件が、実装の時点の `origin/main` のコマンドの定義と `_lib/` の手順と食い違わないことを、正本を読んで確かめる。
-   **完了基準:**
    -   `make doc-guard` が通ること。

#### ステップ 1-2: コマンド別の表と系統の対応表（F-003）

-   **変更対象ファイル:**
    -   `docs/dev/guides/review_system.md`
-   **作業内容:**
    -   [x] 2 章に、`02_architecture.md` の 3.4 節の 5 つの表を、7 つの列で書く。
    -   [x] 2 章に、`02_architecture.md` の 3.5 節の対応表を書き、表の下で `_context.md` の「Harness model mapping」と「Command routing」へリンクする。対応表の中身は、実装の時点の `origin/main` の `_context.md`・`_lib/harness.md`・各アダプタで確かめ直す。
    -   [x] 各行の走る条件・系統・消費する利用枠を、行の出典の正本と照合して確かめる。
-   **完了基準:**
    -   `make doc-guard` が通ること。

#### ステップ 1-3: 役割分担、記録と判定、正本への参照（F-004・F-005・F-006）

-   **変更対象ファイル:**
    -   `docs/dev/guides/review_system.md`
-   **作業内容:**
    -   [x] 3 章に、9 種類のレビューのそれぞれの節を、`02_architecture.md` の 3.6 節のとおりに書く。
    -   [x] 4 章に、記録行の種類と判定のツール `decide` の役割を、`02_architecture.md` の 3.7 節のとおりに書く。記録行の文法は書かない。
    -   [x] 5 章に、手順の正本と 7 つの ADR と `requirements_process.md` の 2 つの節を、`02_architecture.md` の 3.8 節のとおりに一覧にする。
    -   [x] ガイドの全体を読み、手順のチェックリストの項目の写し、記録行の文法、具体的なモデルの名前と ID がないことを確かめる。
-   **完了基準:**
    -   `make doc-guard` が通ること。

#### ステップ 1-4: CLAUDE.md の行と ADR-0013 のリンク（F-007）

-   **変更対象ファイル:**
    -   `CLAUDE.md`
    -   `docs/dev/adr/0013-review-setup.md`
-   **作業内容:**
    -   [x] `CLAUDE.md` の Quick Links の「Development Guides」の末尾に、`02_architecture.md` の 3.9 節の 1 行を英語で足す。
    -   [x] ADR-0013 の決定 2 から、ガイドがまだないことの食い違いの記述を消し、ガイドの名前をガイドへの相対リンクにする。このコミットのメッセージに、訂正の行を 1 行書く（[adr.md](../../dev/conventions/adr.md)「Editorial corrections」）。
-   **完了基準:**
    -   `make doc-guard` が通ること。

#### ステップ 1-5: 全体の確かめと差分の記録（F-001〜F-007）

-   **変更対象ファイル:**
    -   `docs/tasks/0148_review_system_guide/03_implementation_plan.md`（7 章の差分の記録）
-   **作業内容:**
    -   [x] グリーンゲート（`make test && make lint`）を走らせ、通ることを確かめる。
    -   [x] [requirements_process.md](../../dev/conventions/requirements_process.md) の「Fixed commands」のコマンドで、AC-23 と AC-24 の差分を取り、7 章の差分の記録に書く。
-   **完了基準:**
    -   グリーンゲートが通り、AC-23 と AC-24 の差分の記録が書かれていること。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

-   **M1（フェーズ 1 の完了）:** ガイド、`CLAUDE.md` の行、ADR-0013 のリンクがそろい、グリーンゲートが通り、差分の記録が書かれ、PR を作れる状態。


### 3.2 PR 構成

この計画は 1 つのフェーズなので、PR の境界の印は置かず、フェーズ 1 を終えたときに 1 つの PR を作る。

**実装モデル要件**: high

**判定理由**: 人の判断で high にした。約 1 万行の手順を、走る条件・役割・系統を取り違えずに要約するステップ 1-1〜1-3 は、軽いモデルでは正本の細部の書き写しや条件の言い換えの誤りが起きやすい。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

-   **文書のガード（`make doc-guard`、`make test` にも含まれる）:** `TestInstructionDocPaths` が、ガイドの相対リンクと、`CLAUDE.md` と ADR-0013 のガイドへのリンクの実在を確かめる（AC-19、AC-21 のリンクの部分）。`TestADRRecords` が、ADR-0013 の `##` 見出しの並びと索引を確かめる。
-   **`diff` による確かめ:** AC-23 と AC-24 は、記録した差分の読み取りで確かめる（7 章）。
-   **PR のレビューで読む（`manual`）:** ガイドの文と表と図の中身を述べる AC は、PR のレビューで、実装の時点の `origin/main` の正本と照合して読む（7 章）。
-   **新しいテスト:** 足さない。テストを消すこともない。

## 5. リスク管理 (Risk Management)

-   **技術的リスク 1（中身の食い違い）:** 表の走る条件や対応表の系統が、正本と食い違うおそれがある。
    -   緩和策: ステップ 1-1〜1-3 で、行ごとに出典の正本を読んで確かめ、各行から正本へリンクする。PR のレビューでも、出典の正本と照合して読む。
-   **技術的リスク 2（進行中のタスクとの衝突）:** 実装の間に、レビューの手順を変える PR がマージされうる。
    -   緩和策: PR を開く前に `origin/main` を取り込み、その時点の正本と照合し直す。保守の決まりはガイドがマージされた後に効くので、ガイドの PR より先にマージされた変更は、ガイドの PR が取り込む。取り込みはマージで行う。そのマージコミットには、`/runplan` のチェックポイントと push の直前の確かめが merge check を走らせる（`.claude/commands/runplan.md:109`）。

-   **スケジュールリスク:** 1 つの PR で終わるので、特別な余裕は要らない。

## 6. 実装チェックリスト (Implementation Checklist)

-   [x] フェーズ 1 の完了（ステップ 1-1〜1-5）
-   [x] `make test && make lint` が通ること
-   [x] AC-23 と AC-24 の差分の記録を書き、確かめ直したこと
-   [x] PR を作成した: https://github.com/isseis/yt2column/pull/1282
-   [ ] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 種別 | 検証の対象と方法 | 対応ステップ |
|---|---|---|---|
| AC-01 | `diff`、`test`、`manual` | ガイドがあり `CLAUDE.md` からリンクされていることは、AC-23 の差分の記録（`CLAUDE.md` に足した行）で読む。`TestInstructionDocPaths` は、そのリンクの先があることを確かめる。日本語の常体で書かれていることは PR のレビューで読む | 1-1、1-4、1-5 |
| AC-02 | `manual` | 冒頭の範囲の文を PR のレビューで読む | 1-1 |
| AC-03 | `manual` | 冒頭の正本との関係の文を PR のレビューで読む | 1-1 |
| AC-04 | `manual` | 冒頭の扱わないものの 2 行を PR のレビューで読む | 1-1 |
| AC-05 | `manual` | 1 章の 4 枚の図を PR のレビューで読む | 1-1 |
| AC-06 | `manual` | 各図の順序・並行・条件を、正本と照合して PR のレビューで読む | 1-1 |
| AC-07 | `manual` | 各図が Mermaid の決まりに従うことを PR のレビューで読む | 1-1 |
| AC-08 | `manual` | 2 章の 5 つの表が、挙げたコマンドと手順のすべてのレビューを行に持つことを、正本と照合して PR のレビューで読む | 1-2 |
| AC-09 | `manual` | 各表の 8 つの列を PR のレビューで読む | 1-2 |
| AC-10 | `manual` | 系統の列の書き方を PR のレビューで読む | 1-2 |
| AC-11 | `manual` | 時点の列と消費する利用枠の列の書き方を PR のレビューで読む | 1-2 |
| AC-12 | `manual` | 対応表と、その下のリンクを PR のレビューで読む | 1-2 |
| AC-13 | `manual` | 表と対応表の各行を、実装の時点の `origin/main` の正本と照合して PR のレビューで読む | 1-2 |
| AC-14 | `manual` | 3 章の 9 つの節を PR のレビューで読む | 1-3 |
| AC-15 | `manual` | 3 章の各節から正本へのリンクを PR のレビューで読む | 1-3 |
| AC-16 | `manual` | 4 章を PR のレビューで読む | 1-3 |
| AC-17 | `manual` | 4 章に記録行の文法がなく、正本へリンクしていることを PR のレビューで読む | 1-3 |
| AC-18 | `manual` | 5 章の一覧を PR のレビューで読む | 1-3 |
| AC-19 | `test` | `TestInstructionDocPaths` が、ガイドの相対リンクの先があることを確かめる（`make doc-guard`） | 1-5 |
| AC-20 | `manual` | ガイドの全体を PR のレビューで読む | 1-3 |
| AC-21 | `diff`、`test`、`manual` | 行があることは、AC-23 の差分の記録で読む。`TestInstructionDocPaths` は、行のリンクの先があることを確かめる。行の説明は PR のレビューで読む | 1-4、1-5 |
| AC-22 | `manual` | ガイドの冒頭と `CLAUDE.md` の行の保守の決まりを PR のレビューで読む | 1-1、1-4 |
| AC-23 | `diff` | 記録した差分の読み取り。比べるパスは `CLAUDE.md`。差分が 1 行の追加に限られることを読む | 1-5 |
| AC-24 | `diff`、`manual` | 実装の PR の ADR-0013 の差分を、記録した差分の読み取りで確かめる。比べるパスは `docs/dev/adr/0013-review-setup.md`。本 PR（3 文書の PR）の決定 2 と食い違いの記述は、この PR のレビューで読む | （3 文書の PR）、1-4、1-5 |

AC-23 と AC-24 は、差分が小さい文書の変更なので、スクリプトを書かず、記録した差分の読み取りで確かめる。

Diff record (AC-23):

- Compared paths: `CLAUDE.md`
- Merge-base: `041d1cc33f10e27994f868aba1a67da2d47ecb45`
- Compared commit: `70c9539fa17c7bb0e5231717855142bd02ebd0dc`

Path diff:

````text
diff --git a/CLAUDE.md b/CLAUDE.md
index 99aea19e81fa141b4d53574884057e38f98de14b..9f01ab10767a122a18ec199ffdec7b5a3edb9214 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -25,6 +25,7 @@ This file provides guidance to Claude Code (claude.ai/code) when working with co
 - [tools Guide](docs/dev/guides/tools_guide.md) - Purpose and usage of the developer scripts under `tools/`: the low-cost `/chief` launcher and the scripts that estimate `/chief`'s token cost
 - [numreserve Guide](docs/dev/guides/numreserve_guide.md) - Installation, invocation, stop reasons and what to do next, the record ruleset and removing a wrong record tag, and the cloud-session limits of the `numreserve` tool that decides task and ADR numbers
 - [Developer Tools](docs/dev/conventions/dev_tools.md) - Rules for adding or changing a developer tool: write it in Go with tests, install installed tools from `main` (the user installs them; agents never install or build them), and keep its arguments, output, and exit codes as a contract
+- [Review System](docs/dev/guides/review_system.md) - Overview of the reviews in the development flow (Japanese): at which stage each review runs, what it covers, which model family runs it, and which usage limit it consumes. A PR that changes an overview-level fact, as listed at the top of the guide, updates the guide in the same PR

 ## Documents

````

Diff record (AC-24):

- Compared paths: `docs/dev/adr/0013-review-setup.md`
- Merge-base: `041d1cc33f10e27994f868aba1a67da2d47ecb45`
- Compared commit: `70c9539fa17c7bb0e5231717855142bd02ebd0dc`

Path diff:

````text
diff --git a/docs/dev/adr/0013-review-setup.md b/docs/dev/adr/0013-review-setup.md
index 322be4706290906ce517ea8136a9cdc8091f382e..c81d49ffcd0f07adb6f3875b1f072003957f1ea6 100644
--- a/docs/dev/adr/0013-review-setup.md
+++ b/docs/dev/adr/0013-review-setup.md
@@ -105,9 +105,8 @@ PR レビューは CodeRabbit と Sourcery AI を手動で併用し、PR を開

 ### 2. 全体像の水準の事実を変える PR は、同じ PR でレビュー体制のガイドを直す（論点 2）

--   **選んだもの：** レビュー体制の全体像は、`docs/dev/guides/` のガイド `review_system.md` で解説する。レビューが走る段階や条件、役割、系統など、ガイドが述べる全体像の水準の事実を変える PR は、同じ PR でガイドを直す。何が全体像の水準の事実にあたるかは、ガイドの冒頭が定める。決まりは、ガイドを作る実装の PR がマージされた時から効く。
+-   **選んだもの：** レビュー体制の全体像は、`docs/dev/guides/` のガイド [review_system.md](../guides/review_system.md) で解説する。レビューが走る段階や条件、役割、系統など、ガイドが述べる全体像の水準の事実を変える PR は、同じ PR でガイドを直す。何が全体像の水準の事実にあたるかは、ガイドの冒頭が定める。決まりは、ガイドを作る実装の PR がマージされた時から効く。
 -   **理由：** レビュー体制の再編（[#1104](https://github.com/isseis/yt2column/issues/1104)）のタスクが、続けてレビューの手順を変える。決まりがなければ、再編の土台であるガイドがすぐ古くなる。ガイドは全体像の粒度で書くので、直す手間は小さい。
--   **食い違い：** ガイドはまだない。作るのは [#1099](https://github.com/isseis/yt2column/issues/1099) の実装の PR である。
 -   正本: [0148 要件定義書](../../tasks/0148_review_system_guide/01_requirements.md) の F-007 と「要件定義の際に決めたこと（2026-12-02）」。

 ## 採らなかった案
````

## 8. 成功基準 (Success Criteria)

-   7 章のすべての AC の検証が済んでいること。
-   グリーンゲート（`make test && make lint`）が通ること。

## 9. 次のステップ (Next Steps)

-   #1106 で、ガイドのコマンド別の表の系統と消費する利用枠の列を材料に、PR を開く前のレビューの偏りを見る。

## 変更履歴

- 2026-12-02 承認（isseis、#1275）
- 2026-12-02 draft への戻し：`01_requirements.md`・`02_architecture.md` の決定の変更に伴う（#1282）
