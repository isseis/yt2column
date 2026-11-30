# 実装計画書：ADR の策定手順を改訂し、問題・選択肢・選んだもの・理由を先に示す形にする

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

`01_requirements.md`（F-001〜F-005・AC-01〜AC-22）と `02_architecture.md` に基づき、ADR の規約に新しい形を定め、ADR が持つものを述べる文をそろえ、例とする ADR-0050 の背景のラベルを直す。

### 1.2. 実装方針

- 規約 `docs/dev/conventions/adr.md` は英語で、`02_architecture.md` の 3.3 節〜3.5 節のとおりに改める。改めるのは、冒頭の段落、「Template」、「Writing an ADR」、および「Classifying a change」のうち旧形式の ADR の項目だけである。
- `CLAUDE.md`・索引・`requirements_process.md` は、ADR が持つものを述べる文だけを改める（`02_architecture.md` の 3.5 節）。
- ADR-0050 の直しは編集上の訂正として行い、そのコミットのメッセージに訂正の行を書く（[adr.md](../../dev/conventions/adr.md)「Editorial corrections」、[requirements_process.md](../../dev/conventions/requirements_process.md)「Recording in the PR description」）。PR の説明には訂正の段落を書く。
- ADR-0039 と索引の ADR-0039 の行は、要件・設計・計画の 3 文書をまとめて出す PR（以下「3 文書の PR」）で改めたので、実装の PR では、ADR-0039 に 3 文書の PR が置いた規約とのずれの記述を消すことだけを行う（`02_architecture.md` の 3.8 節）。
- テストのコードは変えない（`01_requirements.md` の AC-19）。

### 1.3. 既存コード調査結果

コミット `d7ba32c4f4a0` 時点の調査結果は次のとおりである。

- `docs/dev/conventions/adr.md`:
  - 「Template」の節は、コードブロックに `##` 見出しを 6 つ持つ。
  - 「Writing an ADR」の節は、冒頭の節ごとの箇条、分担の文、「Who 背景 and 決定 are for」「What 背景 holds」「What 決定 holds」「Format」「Links」の段落を持つ。「What 決定 holds」が「Write one item for each rule a later change must keep.」と述べる。
  - 冒頭の段落と「Editorial corrections」の「Classifying a change」にも、ADR が持つものと、旧形式の ADR を変える PR の規則を述べる文がある。
- `cmd/yt2column/adr_test.go:192-198`: `readADRDefinitions` は、「Template」のコードブロックのうち `HeadingLevel(line) == 2` の行だけを節として数え、6 つであることを求める。`###` の行と太字の行は数えない。
- `cmd/yt2column/adr_test.go:268-308`: `checkADRFile` は、ADR の `##` 見出しの並びと状態の値だけを確かめる。
- ADR が持つものを述べる文は、`CLAUDE.md` の「Quick Links」の ADR Index の行と「Who holds what」の項目、規約の冒頭の段落と分担の文、索引 `docs/dev/adr/README.md` の冒頭の段落、`requirements_process.md` の「Document Status Format」の 6 か所にある。どれも今は、今の決定・理由・採らなかった案・経緯だけを挙げており、問題と選択肢を挙げていない。
- `docs/dev/adr/0050-fable-partial-review.md` の「背景」: 最上位のラベルが `問題`・`実績`・`制約`・`費用と役割（0131）`・`決めることと選択肢` の順に並ぶ。`実績` の下に `効いた条件`・`弱点` の入れ子の箇条がある。
- 規約の「Template」を読むほかのコードはない。`internal/decide/adr_candidates.go` は ADR のパスだけを扱い、中身の構造は読まない。
- 新しいテストのヘルパーは要らない。

### 1.4. 計画の際に決めたこと（2026-11-30）

設計書（`02_architecture.md`）から、人が判断すべき計画上の分岐は生じなかった。

- 変更は既存の 7 つの文書に閉じ、どれも小さいので、1 つのフェーズ・1 つの PR にする。ADR-0039 のずれの記述は、規約を改めるのと同じ PR で消す必要があるので、分けない。
  - ADR の判断: なし（実装の分け方は、このタスクで閉じるため）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 規約の改訂と例の直し

#### ステップ 1-1: 規約の「Template」と「Writing an ADR」の改訂（F-001・F-002）

- **変更対象ファイル:**
  - `docs/dev/conventions/adr.md`
- **作業内容:**
  - [x] 「Template」のコードブロックを、`02_architecture.md` の 3.3 節の骨組みに改め、骨組みの意味は「Writing an ADR」にあるという 1 文をコードブロックの前に足す。
  - [x] 「Writing an ADR」の冒頭の節ごとの箇条、「Who 背景 and 決定 are for」「What 背景 holds」「What 決定 holds」「Format」の段落、分担の文を、`02_architecture.md` の 3.4 節のとおりに改め、採らなかった案の段落を足し、ADR-0050 へのリンクを置く。
  - [x] 「Editorial corrections」の「Classifying a change」の旧形式の ADR の項目を、`02_architecture.md` の 3.4 節のとおりに改める。
  - [x] 冒頭の段落で ADR が持つものを述べる文を、`02_architecture.md` の 3.5 節のとおりに改める。
- **完了基準:**
  - `make doc-guard` が通ること。

#### ステップ 1-2: ADR が持つものを述べるほかの文の改訂（F-002）

- **変更対象ファイル:**
  - `CLAUDE.md`
  - `docs/dev/adr/README.md`
  - `docs/dev/conventions/requirements_process.md`
  - `docs/dev/conventions/document_formatting.md`
- **作業内容:**
  - [x] `CLAUDE.md` の「Quick Links」の ADR Index の行と、「Who holds what」で ADR が持つものを述べる項目を、`02_architecture.md` の 3.5 節のとおりに改める。
  - [x] 索引の冒頭の段落と、`requirements_process.md` の「Document Status Format」で ADR を述べる文を、`02_architecture.md` の 3.5 節のとおりに改める。
  - [x] 6 か所の文が同じものを挙げることを、読み比べて確かめる。
  - [x] `docs/dev/conventions/document_formatting.md` の「Where the rules apply」に、`02_architecture.md` の 3.7 節の 1 文を足す。
- **完了基準:**
  - `make doc-guard` が通ること。

#### ステップ 1-3: ADR-0050 と ADR-0039 の編集上の訂正（F-003・F-004）

- **変更対象ファイル:**
  - `docs/dev/adr/0050-fable-partial-review.md`
  - `docs/dev/adr/0039-adr-writing-criteria.md`
- **作業内容:**
  - [x] ステップ 1-1 と 1-2 を終えてから、ADR-0039 の「決定」にある規約とのずれの記述（issue #1052 へリンクする項目）を消す（`02_architecture.md` の 3.8 節）。そのコミットのメッセージに、訂正の行を 1 行書く。例: `Editorial correction: docs/dev/adr/0039-adr-writing-criteria.md: remove the discrepancy statement about the convention, fixed by this PR; no decision changed`。
  - [x] `02_architecture.md` の 3.6 節のとおりに、`**実績：**` を `**実績・根拠：**` に改め、`**費用と役割（0131）：**` の段落を「実績・根拠」の下の箇条に移す。文は変えない。
  - [x] このステップのコミットのメッセージに、訂正の行を 1 行書く。例: `Editorial correction: docs/dev/adr/0050-fable-partial-review.md: rename the background label 実績 to 実績・根拠 and move the 費用と役割（0131） paragraph under it; no decision changed`。
- **完了基準:**
  - `make doc-guard` が通ること。

#### ステップ 1-4: 全体の確かめと差分の記録（F-001〜F-005）

- **変更対象ファイル:**
  - `docs/tasks/0142_adr_decision_format/03_implementation_plan.md`（7 章の差分の記録）
- **作業内容:**
  - [x] グリーンゲート（`make test && make lint`）を走らせ、通ることを確かめる。
  - [x] [requirements_process.md](../../dev/conventions/requirements_process.md) の「Fixed commands」のコマンドで、AC-08・AC-10・AC-12・AC-19〜AC-22 の差分を取り、7 章の差分の記録に書く。
- **完了基準:**
  - グリーンゲートが通り、AC-08・AC-10・AC-12・AC-19〜AC-22 の差分の記録が書かれていること。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

- **M1（フェーズ 1 の完了）:** 規約・`CLAUDE.md`・索引・`requirements_process.md`・ADR-0050 を改め、グリーンゲートが通り、差分の記録を書き、PR を作れる状態。

### 3.2 PR 構成

この計画は 1 つのフェーズなので、PR の境界の印は置かず、フェーズ 1 を終えたときに 1 つの PR を作る。

**実装モデル要件**: low

**判定理由**: 文書だけの変更で、前例のない設計の決定も複数の実装の案もなく、パネルの契機のどれにも当たらない。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

- **文書のガード（`make doc-guard`、`make test` にも含まれる）:**
  - `cmd/yt2column/adr_test.go` の `TestADRRecords` が、変更後の規約の「Template」から 6 つの `##` 見出しを読み、すべての ADR と索引を照合する（AC-01 の `##` 見出しの部分、AC-17、AC-18）。
  - `TestInstructionDocPaths` が、規約と ADR の相対リンクの先があることを確かめる。
- **`diff` による確かめ:** AC-08・AC-10・AC-12・AC-19〜AC-22 は、記録した差分の読み取りで確かめる（7 章）。
- **PR のレビューで読む（`manual`）:** 文の中身を述べる AC は、PR のレビューで読んで確かめる（7 章）。
- **新しいテスト:** 足さない（AC-19）。テストを消すこともない。

## 5. リスク管理 (Risk Management)

- **技術的リスク 1（規約の文と ADR-0050 の食い違い）:** 規約の文が、例とする ADR-0050 の構造（9 つの論点に 7 つの小見出し、`（決定 1・2）` の形の小見出し）を許さない書き方になるおそれがある。
  - 緩和策: ステップ 1-1 で、`01_requirements.md` の「小見出しと論点の対応」と `02_architecture.md` の 3.4 節のとおりに書き、ADR-0050 と読み比べる（ADR-0050 の小見出しに論点の番号がないことは、規約に書く例外として扱う）。
- **技術的リスク 2（骨組みの `##` 見出しの数）:** 骨組みに `##` 見出しを足すと、`TestADRRecords` が規約を読めなくなる。
  - 緩和策: 骨組みには `###` 見出しと太字の行だけを足し、`make doc-guard` で確かめる。
- **スケジュールリスク:** 1 つの PR で終わるので、特別な余裕は要らない。

## 6. 実装チェックリスト (Implementation Checklist)

- [x] フェーズ 1 の完了（ステップ 1-1〜1-4）
- [x] `make test && make lint` が通ること
- [x] AC-08・AC-10・AC-12・AC-19〜AC-22 の差分の記録を書き、確かめ直したこと
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1249
- [x] PR がマージされた

## 7. 受入条件の検証 (Acceptance Criteria Verification)

| AC | 種別 | 検証の対象と方法 | 対応ステップ |
|---|---|---|---|
| AC-01 | `test`、`manual` | `TestADRRecords` が「Template」の 6 つの `##` 見出しを読んで通ること。骨組みの中身は PR のレビューで読む | 1-1 |
| AC-02 | `manual` | 「Writing an ADR」の背景の段落を PR のレビューで読む | 1-1 |
| AC-03 | `manual` | 「Writing an ADR」の決定の段落を PR のレビューで読む | 1-1 |
| AC-04 | `manual` | 「Writing an ADR」の採らなかった案の段落を PR のレビューで読む | 1-1 |
| AC-05 | `manual` | ADR-0050 へのリンクを PR のレビューで読む。リンクの先は `TestInstructionDocPaths` が確かめる | 1-1 |
| AC-06 | `manual` | 「Format」の段落を PR のレビューで読む | 1-1 |
| AC-07 | `manual` | 「What 決定 holds」の段落と、ずれの記述・リンクの規則が残っていることを PR のレビューで読む | 1-1 |
| AC-08 | `diff` | 記録した差分の読み取り（下の Diff record (AC-08)） | 1-4 |
| AC-09 | `manual` | ADR が持つものを述べる 6 か所の文を PR のレビューで読み比べる | 1-1、1-2 |
| AC-10 | `diff` | 記録した差分の読み取り（下の Diff record (AC-10)） | 1-4 |
| AC-11 | `manual` | ADR-0050 の背景のラベルを PR のレビューで読む | 1-3 |
| AC-12 | `diff` | 記録した差分の読み取り（下の Diff record (AC-12)） | 1-4 |
| AC-13 | `manual` | ステップ 1-3 のコミットの訂正の行と、PR の説明の訂正の段落を PR のレビューで読む | 1-3 |
| AC-14 | `manual` | ADR-0039 の形を、この 3 文書の PR のレビューで読む | （3 文書の PR） |
| AC-15 | `manual` | ADR-0039 の決定・採らなかった案・結果を、書き直しの前の版と読み比べて、この 3 文書の PR のレビューで読む。全体の書き直しは、差分の範囲を限る形では確かめられないので、`diff` ではなく読み比べで確かめる | （3 文書の PR） |
| AC-16 | `manual` | ADR-0039 の経緯の末尾の 2 つの項目を、この 3 文書の PR のレビューで読む | （3 文書の PR） |
| AC-17 | `test` | `TestADRRecords` が、索引の題名と ADR の 1 行目の題名の食い違いを報告しないこと | （3 文書の PR）、1-4 |
| AC-18 | `test` | `make doc-guard` が通ること | 1-4 |
| AC-19 | `diff` | 記録した差分の読み取り（下の Diff record (AC-19)）。AC-19 はファイルの変更を限る AC なので、記録に差分全体のファイルの一覧（File list）を含め、そこに `.go` のファイルがないことを読む | 1-4 |
| AC-20 | `diff` | 記録した差分の読み取り（下の Diff record (AC-20)） | 1-4 |
| AC-21 | `diff`、`manual` | 記録した差分の読み取り（下の Diff record (AC-21)）。足した文の中身は PR のレビューで読む | 1-2、1-4 |
| AC-22 | `diff`、`manual` | 実装の PR の ADR-0039 の差分を、記録した差分の読み取りで確かめる（下の Diff record (AC-22)）。この 3 文書の PR のずれの記述と、訂正の行・訂正の段落は PR のレビューで読む | （3 文書の PR）、1-3、1-4 |

AC-08・AC-10・AC-12・AC-19〜AC-22 は、差分が小さい文書の変更なので、スクリプトを書かず、記録した差分の読み取りで確かめる。

Diff record (AC-08):

- Compared paths: `docs/dev/conventions/adr.md`
- Merge-base: `79b45f4dec94dcd4198504929d80cac7db861669`
- Compared commit: `d718d5a48b111bb73b549b9b02e40823b825a39c`

Path diff:

````text
diff --git a/docs/dev/conventions/adr.md b/docs/dev/conventions/adr.md
index b448c7fbe6ea424a962117194824fcaa86b31447..e5b0ee14a8a52c99eba1ee99314dce2c6f05a851 100644
--- a/docs/dev/conventions/adr.md
+++ b/docs/dev/conventions/adr.md
@@ -1,8 +1,9 @@
 # Architecture Decision Records (ADR)

-An ADR records one subject of major decisions: the decision in effect now, why
-it was made, the alternatives that were not taken, and how the decision changed
-across tasks. ADRs are living documents. When a decision changes, the same ADR
+An ADR records one subject of major decisions: the problem the decision answers
+and the options it chose among, the decision in effect now and why it was made,
+the alternatives that were not taken, and how the decision changed across
+tasks. ADRs are living documents. When a decision changes, the same ADR
 is rewritten to the current decision and the change is added to its history; a
 new ADR does not replace an old one. The task documents stay as the unchanging
 record of what each task decided and why.
@@ -49,7 +50,8 @@ and fails when it cannot read them.
 ## Template

 An ADR has exactly these `##` sections, in this order. Under them, `###`
-subheadings may be added; no other `##` heading may be.
+subheadings may be added; no other `##` heading may be. This skeleton is the
+shape that "Writing an ADR" describes.

 ```markdown
 # ADR-NNNN: <題名>
@@ -62,10 +64,33 @@ subheadings may be added; no other `##` heading may be.

 ## 背景

+**問題：** <決定が答える問題>
+
+**実績・根拠：** <決定の根拠になった事実（あるときだけ）>
+
+**制約：** <決定を縛る前提（あるときだけ）>
+
+**決めることと選択肢：** <この問題に対して、次の N つを決める必要があった。>
+
+1.  **<論点>：** <選択肢、または `選択肢は記録されていない`>
+
 ## 決定

+<決定の全体を短くまとめた段落>
+
+<正本の文書へのリンクの段落（あるときだけ）>
+
+### 1. <選んだものの要旨>（論点 1）
+
+-   **選んだもの：** <選んだもの>
+-   **理由：** <理由>
+
 ## 採らなかった案

+### <論点の名前>（決定 1）
+
+-   **<採らなかった案>。** <採らなかった理由>
+
 ## 結果

 ## 経緯
@@ -128,16 +153,22 @@ is not major. The human may correct the judgement together with the decision
 ## Writing an ADR

 - **状態:** the `状態` row, as "Status" says.
-- **背景:** only the problem the decision answers and the assumptions that
-  bind it ("What 背景 holds" below).
-- **決定:** only the decision in effect now; past decisions go in 経緯. When a
+- **背景:** the four items in a fixed order, beginning with the problem and the
+  options the decision chose among ("What 背景 holds" below).
+- **決定:** a paragraph that summarizes the decision, then one subheading for
+  each decision it summarizes, each holding the thing chosen and its reasons
+  ("What 決定 holds" below). Only the decision in effect now goes here; past
+  decisions go in 経緯. When a
   document holds the current specification of the subject (for example
   `docs/dev/security.md` for the threat model, `docs/dev/production_profile.md`
   for the production profile, `CLAUDE.md` and `.claude/commands/_context.md`
   for the development process), summarize the decision and link to that
   document instead of restating the specification: the specification has one
-  source. The ADR holds the reasons, the alternatives, and the history.
-- **採らなかった案:** each alternative with the reason it was not taken. When
+  source. The ADR holds the problem the decision answers and the options it
+  chose among, the decision in effect now and its reasons, the alternatives not
+  taken, and the history.
+- **採らなかった案:** each alternative with the reason it was not taken, under
+  the same issues as 決定 ("What 採らなかった案 holds" below). When
   the source document gives no reason, write that no reason is recorded
   (`理由は記録されていない`); do not supply one.
 - **結果:** the constraints the decision puts on later tasks and components,
@@ -151,41 +182,83 @@ split between the ADRs, the task documents, `docs/dev/project_overview.md`, and

 **Who 背景 and 決定 are for.** A later developer reads an ADR to learn the
 decision on a subject they are about to change, and why it was made. Write
-背景 and 決定 for that reader, as the next two paragraphs say.
-
-**What 背景 holds.** Write only the problem the decision answers and the
-assumptions that bind it. Do not write the content of an earlier rule, the
-figures of an investigation, or where a rule came from, unless it is itself a
-ground of the decision: an earlier decision goes in 経緯, and a rejected form
-in 採らなかった案. A figure the decision rests on stays in 背景, such as a
-measured slowdown that decides which build checks a time limit.
-
-**What 決定 holds.** Write one item for each rule a later change must keep.
-Give each item a short reason and the place of its specification: a document
-and the heading of its section, or a package or a file, without line numbers
-("Links" below). When the source document gives no reason for an item, write
-`理由は記録されていない`; do not supply one. Do not copy into 決定 a list that
-the document holding the specification has (a list of syntax, a list of
-exceptions), and do not write implementation details that go stale while the
-decision stays the same (the order of function calls, a list of call sites,
-the details of a procedure). When the decision, the document holding its
-specification, and the code disagree with one another, keep in 決定 a
-statement of the discrepancy (a discrepancy statement), linked to the issue
+背景 and 決定 for that reader, as the following paragraphs say.
+
+**What 背景 holds.** Write the four items in this order, with these fixed
+labels: `問題`, `実績・根拠`, `制約`, and `決めることと選択肢`. Write 問題 and
+決めることと選択肢 always; write 実績・根拠 and 制約 only when there is
+something to write, and leave the item out otherwise. Under each item, a
+bulleted list of nested labels may follow. In 決めることと選択肢, write each
+issue that had to be decided and the options for it. When the source document
+records no option for an issue, write `選択肢は記録されていない` and do not
+supply one: restating an issue from an existing decision adds no new fact.
+
+Do not write the content of an earlier rule, the figures of an investigation,
+or where a rule came from, unless it is itself a ground of the decision: an
+earlier decision goes in 経緯, and a rejected form in 採らなかった案. A figure
+the decision rests on stays in 実績・根拠, such as a measured slowdown that
+decides which build checks a time limit.
+
+**What 決定 holds.** Write a paragraph that summarizes the whole decision, and,
+when a document holds the specification of the subject, a paragraph after it
+that links to that document. Then write one subheading for each decision the
+paragraph summarizes, each with the thing chosen and its reasons; a further
+item with a bold label may be added where the decision needs it. One subheading
+may answer several issues. Number the subheadings in order (`### 1.`,
+`### 2.`, ...). Give each subheading, at its end, the numbers of the issues it
+answers, as `（論点 N）` (or `（論点 N・M）`), and make every issue of
+決めることと選択肢 answered by one of the subheadings. An ADR with a single
+issue may leave the subheadings out and put the thing chosen and its reasons
+right after the summary paragraph.
+
+In a subheading or a linking paragraph, give the place of the specification of
+the subject: a document and the heading of its section, or a package or a file,
+without line numbers ("Links" below). When the source document gives no reason
+for an item, write `理由は記録されていない`; do not supply one. Do not copy
+into 決定 a list that the document holding the specification has (a list of
+syntax, a list of exceptions), and do not write implementation details that go
+stale while the decision stays the same (the order of function calls, a list of
+call sites, the details of a procedure). When the decision, the document
+holding its specification, and the code disagree with one another, keep in 決定
+a statement of the discrepancy (a discrepancy statement), linked to the issue
 that handles it by the issue's full URL. "Editorial corrections", its
 "Discrepancy statements" paragraph, says who adds and removes one.

+**What 採らなかった案 holds.** Write each alternative that was not taken with
+the reason it was not taken, grouped under the same issues as 決定. Give each
+subheading, at its end, the numbers of the decisions it answers, as
+`（決定 N）` (or `（決定 1・2）`), where N is the number of a 決定 subheading. An
+ADR with a single issue may write the
+alternatives as one bulleted list without subheadings. When the source document
+gives no reason for an alternative, write `理由は記録されていない`; do not
+supply one.
+
+**Example.** The example of this shape is
+[ADR-0050](../adr/0050-fable-partial-review.md). At the time these criteria
+were written, its 決定 subheadings did not yet carry the issue numbers; the
+rewrite in [#1053](https://github.com/isseis/yt2column/issues/1053) adds them.
+
 **Format.** An ADR follows the bold and many-item-section rules of the
 Japanese document formatting convention
 ([document_formatting.md](document_formatting.md)). The sections that tend to
 hold many items are 決定, 採らなかった案, and 結果; a short section may stay a
-bullet list, as the convention says. The formatting applies to the whole
-section, while the content criteria for what each section holds keep their
-current scope: a PR that changes the decision of an ADR written before these
-criteria brings only the part it changes to the content criteria; the formatting
-still applies to the whole section. Rewriting an existing ADR to the formatting
-convention is not required, but any PR may do it as the first kind of editorial
-correction ("Editorial corrections" below), a rewrite to the criteria, which now
-include this formatting convention.
+bullet list, as the convention says. The content criteria of this section and
+the formatting apply to a whole 背景, 決定, or 採らなかった案, with two
+exceptions. A change that only fixes a link, a name, or a heading, removes a
+discrepancy statement, or corrects a typo does not start this ("Where the rules
+apply" of the formatting convention). A PR that changes the decision of an ADR
+written before these criteria brings only the part it changes to the content
+criteria, and in such an ADR it adds a 決めることと選択肢 item at the end of
+背景 when the ADR has none, the issue it changes as an item in it, its
+subheading after the existing text of 決定, and its `（決定 N）` subheading
+after the existing text of 採らなかった案. This is the exception to "Where the
+rules apply" of the formatting convention, and its reason is to keep the
+decision that a PR changes only the part it changes: the old text of the
+touched sections is brought to neither the content criteria nor the formatting,
+and the issues the PR adds follow both. Rewriting an existing ADR as a whole is
+not required, but any PR may do it as the first kind of editorial correction
+("Editorial corrections" below), a rewrite to the criteria, which now include
+this formatting convention.

 **Links.** When an ADR states how the code behaves or what a document
 specifies, it links to the document that holds the specification, or to the
@@ -353,7 +426,8 @@ added to an ADR, and is not yet on `main`, is not an editorial correction.
   (`.claude/commands/_lib/settle-decisions.md`): in the task document, or in
   the PR description when the PR has no task document ("History entries").
 - A PR that changes the decision of an ADR written before these criteria
-  brings only the part it changes to the criteria.
+  brings only the part it changes to the criteria; "Writing an ADR", its
+  "Format" paragraph, says how it adds the part it changes.

 **Discrepancy statements.**

````
Diff record (AC-10):

- Compared paths: `CLAUDE.md`
- Merge-base: `79b45f4dec94dcd4198504929d80cac7db861669`
- Compared commit: `d718d5a48b111bb73b549b9b02e40823b825a39c`

Path diff:

```text
diff --git a/CLAUDE.md b/CLAUDE.md
index 958a95bf3a858617ffee64304a2e681066e8c9e5..9e596e4a6a5af62bb02f04ebb2f05d7f89112da3 100644
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -9,7 +9,7 @@ This file provides guidance to Claude Code (claude.ai/code) when working with co
 - [Production Profile](docs/dev/production_profile.md) - The production profile (the template, provider, model, and effort of each step), the quality target and the results behind it, and the product limitations of this profile (Japanese)
 - [Security Considerations](docs/dev/security.md) - yt-dlp invocation, secrets, network, cache, untrusted text
 - [Cache Consistency](docs/dev/cache_consistency.md) - What the transcript cache guarantees across failures and power loss, and why (Japanese). Check its checklist before changing cache code.
-- [ADR Index](docs/dev/adr/README.md) - The major design decisions in effect now, each with its reasons, the alternatives not taken, and its history across tasks (Japanese). Look here for the current decisions and their reasons before designing.
+- [ADR Index](docs/dev/adr/README.md) - The major design decisions: for each, the problem it answers and the options it chose among, the decision in effect now with its reasons, the alternatives not taken, and its history across tasks (Japanese). Look here for the current decisions and their reasons before designing.
 - [ADR Convention](docs/dev/conventions/adr.md) - How to write, change, and retire an ADR

 **Development Guides:**
@@ -169,8 +169,9 @@ change, retire, and withdraw an ADR is in the convention,
     and links to the ADR of each major one. The link is required of task
     documents written after this rule reached `main`; existing task documents
     are not changed to add one.
-  - An ADR holds the summary of the decision in effect, its reasons, the
-    alternatives not taken, and its history across tasks.
+  - An ADR holds the problem the decision answers and the options it chose
+    among, the decision in effect now with its reasons, the alternatives not
+    taken, and its history across tasks.
   - A document that holds the current specification of a subject (such as
     `docs/dev/security.md` or `docs/dev/production_profile.md`) keeps that
     specification; the ADR summarizes it and links to it.
```
Diff record (AC-12):

- Compared paths: `docs/dev/adr/0050-fable-partial-review.md`
- Merge-base: `79b45f4dec94dcd4198504929d80cac7db861669`
- Compared commit: `d718d5a48b111bb73b549b9b02e40823b825a39c`

Path diff:

```text
diff --git a/docs/dev/adr/0050-fable-partial-review.md b/docs/dev/adr/0050-fable-partial-review.md
index d2d7baba5ccb291ff6d1b745fde4dc4e7ce817cd..b1355e3471d443060c85475f36d822f60efe41be 100644
--- a/docs/dev/adr/0050-fable-partial-review.md
+++ b/docs/dev/adr/0050-fable-partial-review.md
@@ -10,15 +10,14 @@

 **問題：** タスクの PR は、開く前にサブエージェントのセルフレビューとローカルの CLI レビューを受け、開いたときの PR レビューはない（[ADR-0013](0013-review-setup.md)）。PR を開いた後に見つかった問題を直すと、人のレビューが始まった後に PR が変わる。この ADR を決めた時点では、開いたときに Codex の PR レビューを 1 回だけ受け、PR を開いた後の修正は Codex の PR レビューに見られなかった。

-**実績：** 開く前のレビューを通った PR に、作った後で Fable のサブエージェントのレビューを手作業で頼んだ。7 件のうち 6 件で、マージの前に直すべき Major 級の問題が見つかった。Codex の最初の PR レビューが指摘 0 件を返した PR もあった。
+**実績・根拠：** 開く前のレビューを通った PR に、作った後で Fable のサブエージェントのレビューを手作業で頼んだ。7 件のうち 6 件で、マージの前に直すべき Major 級の問題が見つかった。Codex の最初の PR レビューが指摘 0 件を返した PR もあった。

 -   **効いた条件：** 成果が大きかったのは、範囲を絞って役目を狭めた回と、文書の PR である。承認済みの設計を写した実装では、効果が薄かった。
 -   **弱点：** 受け取る側のトリアージで、正しい指摘を誤って却下した。その 1 件は、ローカルの CLI レビューの指摘を誤って却下したものと同じだった（[0098 要件定義書](../../tasks/0098_fable_partial_review/01_requirements.md) §1）。
+-   **費用と役割（0131）：** #985〜#1048 で Fable が走った 36 回では、1 回あたりの Major は要件だけの PR で 2.4、3 文書の PR で 2.2、設計の PR で 1.6 だったのに対し、計画書だけの PR で 0.4、実装の PR で 0.62 だった。1 回の費用は、段階によらず約 11 分・約 26 万トークンだった。計画書だけの PR と実装の PR の 13 回を、プロンプトを強めた Opus で再現すると、Fable の Major 10 件のうち 5 件を Major か Minor として見つけ、費用はおよそ Fable の 35% だった（[0131 要件定義書](../../tasks/0131_cross_check_light_role/01_requirements.md) §1）。Antigravity からは Fable を呼べない。

 **制約：** Fable は Claude Code の Agent ツールで選べるモデルの 1 つで、OpenCode からは呼べない。1 回の費用は、これまでの実績で 2〜16 分、出力 2k〜260k トークンである。また、Antigravity CLI（[ADR-0055](0055-harness-independent-commands.md)）では `invoke_subagent` で具体的なモデルを固定できず、サブエージェントもシステムプロンプトから自身のモデルの ID を読めない。モデルを固定して検証できるのは `swarm` ツールだけである。

-**費用と役割（0131）：** #985〜#1048 で Fable が走った 36 回では、1 回あたりの Major は要件だけの PR で 2.4、3 文書の PR で 2.2、設計の PR で 1.6 だったのに対し、計画書だけの PR で 0.4、実装の PR で 0.62 だった。1 回の費用は、段階によらず約 11 分・約 26 万トークンだった。計画書だけの PR と実装の PR の 13 回を、プロンプトを強めた Opus で再現すると、Fable の Major 10 件のうち 5 件を Major か Minor として見つけ、費用はおよそ Fable の 35% だった（[0131 要件定義書](../../tasks/0131_cross_check_light_role/01_requirements.md) §1）。Antigravity からは Fable を呼べない。
-
 **決めることと選択肢：** この問題に対して、次の 6 つ（1〜6）を決める必要があった。0131 では、さらに 7〜9 を決める必要があった。

 1.  **いつ見せるか：** PR を作った後（これまでの手作業の形）か、PR を開く前か。
```
Diff record (AC-19):

- Compared paths: `cmd/yt2column`
- Merge-base: `79b45f4dec94dcd4198504929d80cac7db861669`
- Compared commit: `d718d5a48b111bb73b549b9b02e40823b825a39c`

Path diff:

```text
```

File list (only for an AC that limits which files change):

```text
CLAUDE.md
docs/dev/adr/0039-adr-writing-criteria.md
docs/dev/adr/0050-fable-partial-review.md
docs/dev/adr/README.md
docs/dev/conventions/adr.md
docs/dev/conventions/document_formatting.md
docs/dev/conventions/requirements_process.md
docs/tasks/0142_adr_decision_format/03_implementation_plan.md
```
Diff record (AC-20):

- Compared paths: `docs/dev/conventions/requirements_process.md` `docs/dev/adr/README.md`
- Merge-base: `79b45f4dec94dcd4198504929d80cac7db861669`
- Compared commit: `d718d5a48b111bb73b549b9b02e40823b825a39c`

Path diff:

```text
diff --git a/docs/dev/adr/README.md b/docs/dev/adr/README.md
index c1fbb324830c32753c42b8e0af117c50e91b33a3..5cdf4462406732f499ce6e575fb57147cf67b517 100644
--- a/docs/dev/adr/README.md
+++ b/docs/dev/adr/README.md
@@ -1,6 +1,6 @@
 # ADR の索引

-この索引は、主要な設計の決定を記録した ADR（Architecture Decision Record）をすべて挙げ、今どの決定が効いているかを示す。各 ADR は、主題ごとに、今効いている決定、その理由、採らなかった案、タスクをまたぐ経緯を持つ。設計を始める前に、ここから関係する ADR を探して読む。
+この索引は、主要な設計の決定を記録した ADR（Architecture Decision Record）をすべて挙げ、今どの決定が効いているかを示す。各 ADR は、主題ごとに、決定が答える問題とその選択肢、今効いている決定とその理由、採らなかった案、タスクをまたぐ経緯を持つ。旧形式の ADR は、#1053 で書き直すまで、決定が答える問題と選択肢の項目を持たない。設計を始める前に、ここから関係する ADR を探して読む。

 状態が `有効` の ADR が、今効いている決定である。`廃止` の ADR は、主題が終わった決定の記録として残す。ADR の書き方、番号の付け方、状態の意味、どの決定を主要とするかは、規約 [docs/dev/conventions/adr.md](../conventions/adr.md) にある。ADR を足すか状態を変える PR は、同じ PR でこの表を直す。

diff --git a/docs/dev/conventions/requirements_process.md b/docs/dev/conventions/requirements_process.md
index 8a99d96c23c3134aa872a2ddf21581eb7f31f4bc..38a013b6b77fada6e8d35d13d1099dc350b73c17 100644
--- a/docs/dev/conventions/requirements_process.md
+++ b/docs/dev/conventions/requirements_process.md
@@ -137,8 +137,9 @@ reason. The PR description holds what that PR's reviewer reads once, such as an
 editorial correction. The commit message holds the correction line the PR
 description is written from; when the PR is squash-merged with `/mergepr`,
 the line also stays in the squash commit's body on `main`. An ADR under `docs/dev/adr/` holds a major
-decision across tasks: its current form, its reasons, the alternatives not
-taken, and its history; the task document that makes or changes the decision
+decision across tasks: the problem it answers and the options it chose among,
+the current decision and its reasons, the alternatives not taken, and its
+history; the task document that makes or changes the decision
 records it in its `…で決めたこと` section as well and links to the ADR
 ([adr.md](adr.md), and `CLAUDE.md`, "Design decisions (ADR)").
 The `Process` row of `01_requirements.md` is a value of the status table, like
```
Diff record (AC-21):

- Compared paths: `docs/dev/conventions/document_formatting.md`
- Merge-base: `79b45f4dec94dcd4198504929d80cac7db861669`
- Compared commit: `d718d5a48b111bb73b549b9b02e40823b825a39c`

Path diff:

```text
diff --git a/docs/dev/conventions/document_formatting.md b/docs/dev/conventions/document_formatting.md
index f12da8e12f607497c64e2eb75f9147dff2836807..262bed33602f13a4fac6dea555eb1d035023b77a 100644
--- a/docs/dev/conventions/document_formatting.md
+++ b/docs/dev/conventions/document_formatting.md
@@ -31,6 +31,12 @@ statement, or corrects a typo does not start this. Such a change is an editorial
 correction, and the section does not have to be rewritten for it. Do not rewrite
 a section the change does not touch.

+The exception in "Writing an ADR", its "Format" paragraph, of [adr.md](adr.md)
+applies before these rules: a PR that changes the decision of an ADR written
+before the ADR writing criteria adds the parts that paragraph names and does
+not have to rewrite the rest of the touched section, while a PR may still
+rewrite the ADR as a whole as an editorial correction.
+
 ## Bold

 Use bold for only two purposes:
```
Diff record (AC-22):

- Compared paths: `docs/dev/adr/0039-adr-writing-criteria.md`
- Merge-base: `79b45f4dec94dcd4198504929d80cac7db861669`
- Compared commit: `d718d5a48b111bb73b549b9b02e40823b825a39c`

Path diff:

```text
diff --git a/docs/dev/adr/0039-adr-writing-criteria.md b/docs/dev/adr/0039-adr-writing-criteria.md
index f03d4b096a4dca0050fc8a0bdfe3329e74694d88..df2ea5d5ad38661eb4a039326707b643d8738ec5 100644
--- a/docs/dev/adr/0039-adr-writing-criteria.md
+++ b/docs/dev/adr/0039-adr-writing-criteria.md
@@ -34,7 +34,6 @@ ADR は、問題と選択肢を「背景」で先に示し、論点ごとの選
 ### 1. 各節の形を、問題・選択肢・選んだもの・理由を先に示す形に決める（論点 1）

 -   **選んだもの：** 「背景」は、`問題`・`実績・根拠`・`制約`・`決めることと選択肢` の固定のラベルで、この順に書く。「問題」と「決めることと選択肢」は必ず書き、「実績・根拠」と「制約」はあるときだけ書く。各項目の下には、入れ子のラベルの箇条を置ける。「決定」は、決定の全体を短くまとめた段落（と、あるときは正本へのリンクの段落）の後に、論点ごとの小見出しを置き、それぞれに「選んだもの」と「理由」を示す。「採らなかった案」は、決定と同じ論点に分けて並べ、小見出しの末尾に答える決定の番号を `（決定 N）` の形で（複数なら `（決定 1・2）` の形で）書く。論点が 1 つだけの ADR は、小見出しを省いてよい。「状態」「結果」「経緯」の形は変えない。規約の「Template」は、この形の骨組みを示す。規約の「Writing an ADR」は、新しい形の例として [ADR-0050](0050-fable-partial-review.md) を指す。ADR-0050 の決定の小見出しには、まだ論点の番号がなく、[#1053](https://github.com/isseis/yt2column/issues/1053) で補う。
--   **規約とのずれ：** この決定の新しい形と、下の決定 3 の例外は、まだ規約 [adr.md](../conventions/adr.md) と [書式の規約](../conventions/document_formatting.md) に書かれていない。規約は今も、「決定」に後の変更が守る規則を 1 項目ずつ書く形を定め、書式を節の全体に当てると定めている。規約は https://github.com/isseis/yt2column/issues/1052 で改める。
 -   **小見出しと論点の対応：** 「決定」の 1 つの小見出しは、複数の論点にまとめて答えてよい。どの小見出しも、答える論点の番号を見出しの末尾に `（論点 N）` の形で書き、どの論点にも、いずれかの小見出しが答える。例とする ADR-0050 は 9 つの論点に 7 つの小見出しで答えており、まとめることを許す必要があるためである。番号を書けば、対応を読んで確かめられる（[0142 要件定義書](../../tasks/0142_adr_decision_format/01_requirements.md)「要件定義の際に決めたこと（2026-11-30）」）。
 -   **選択肢の記録がない決定：** 元の文書に選択肢の記録がないときは、論点を書き、選択肢に `選択肢は記録されていない` と書く。論点を既存の決定から言い直すことは、新しい事実を足すことに当たらない。旧形式の ADR を編集上の訂正で書き直すとき、新しい事実を足さずに書けるようにするためである（同上）。
 -   **調査の数字：** 調査の数字は、決定の根拠になるものだけを `実績・根拠` に書く。前の基準の「決定の根拠そのものである数字は残す」を、新しい形の中に置き直したものである（[0070 要件定義書](../../tasks/0070_adr_writing_criteria/01_requirements.md)「issue #728 で決めたこと」、0142 要件定義書「要件定義の際に決めたこと（2026-11-30）」）。
```
## 8. 成功基準 (Success Criteria)

- 7 章のすべての AC の検証が済んでいること。
- グリーンゲート（`make test && make lint`）が通ること。

## 9. 次のステップ (Next Steps)

- 既存の ADR を新しい形に書き直す作業を、#1053 で始める。

## 変更履歴

- 2026-11-30 承認（isseis、#1247）
