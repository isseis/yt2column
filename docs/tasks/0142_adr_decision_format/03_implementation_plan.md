# 実装計画書：ADR の策定手順を改訂し、問題・選択肢・選んだもの・理由を先に示す形にする

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装概要 (Implementation Overview)

### 1.1. 目的

`01_requirements.md`（F-001〜F-005・AC-01〜AC-19）と `02_architecture.md` に基づき、ADR の規約に新しい形を定め、`CLAUDE.md` の分担の文をそろえ、例とする ADR-0050 の背景のラベルを直す。

### 1.2. 実装方針

- 規約 `docs/dev/conventions/adr.md` は英語で、`02_architecture.md` の 3.3 節と 3.4 節のとおりに改める。改めるのは「Template」と「Writing an ADR」の節だけである。
- `CLAUDE.md` は、「Who holds what」で ADR が持つものを述べる項目だけを改める（`02_architecture.md` の 3.5 節）。
- ADR-0050 の直しは編集上の訂正として行い、そのコミットのメッセージに訂正の行を書く（[adr.md](../../dev/conventions/adr.md)「Editorial corrections」、[requirements_process.md](../../dev/conventions/requirements_process.md)「Recording in the PR description」）。PR の説明には訂正の段落を書く。
- ADR-0039 と索引の行は、この 3 文書の PR で改めたので、実装の PR では変えない。
- テストのコードは変えない（`01_requirements.md` の AC-19）。

### 1.3. 既存コード調査結果

コミット `d7ba32c4f4a0` 時点の調査結果は次のとおりである。

- `docs/dev/conventions/adr.md`:
  - 「Template」の節は、コードブロックに `##` 見出しを 6 つ持つ。
  - 「Writing an ADR」の節は、冒頭の節ごとの箇条、分担の文、「Who 背景 and 決定 are for」「What 背景 holds」「What 決定 holds」「Format」「Links」の段落を持つ。「What 決定 holds」が「Write one item for each rule a later change must keep.」と述べる。
- `cmd/yt2column/adr_test.go:192-198`: `readADRDefinitions` は、「Template」のコードブロックのうち `HeadingLevel(line) == 2` の行だけを節として数え、6 つであることを求める。`###` の行と太字の行は数えない。
- `cmd/yt2column/adr_test.go:268-308`: `checkADRFile` は、ADR の `##` 見出しの並びと状態の値だけを確かめる。
- `CLAUDE.md` の「Design decisions (ADR)」の「Who holds what」: 「An ADR holds the summary of the decision in effect, its reasons, the alternatives not taken, and its history across tasks.」という項目がある。
- `docs/dev/adr/0050-fable-partial-review.md` の「背景」: 最上位のラベルが `問題`・`実績`・`制約`・`費用と役割（0131）`・`決めることと選択肢` の順に並ぶ。`実績` の下に `効いた条件`・`弱点` の入れ子の箇条がある。
- 規約の「Template」を読むほかのコードはない。`internal/decide/adr_candidates.go` は ADR のパスだけを扱い、中身の構造は読まない。
- 新しいテストのヘルパーは要らない。

### 1.4. 計画の際に決めたこと（2026-11-30）

設計書（`02_architecture.md`）から、人が判断すべき計画上の分岐は生じなかった。

- 変更は 3 つの文書に閉じ、どれも小さいので、1 つのフェーズ・1 つの PR にする。
  - ADR の判断: なし（実装の分け方は、このタスクで閉じるため）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 規約の改訂と例の直し

#### ステップ 1-1: 規約の「Template」と「Writing an ADR」の改訂（F-001・F-002）

- **変更対象ファイル:**
  - `docs/dev/conventions/adr.md`
- **作業内容:**
  - [ ] 「Template」のコードブロックを、`02_architecture.md` の 3.3 節の骨組みに改め、骨組みの意味は「Writing an ADR」にあるという 1 文をコードブロックの前に足す。
  - [ ] 「Writing an ADR」の冒頭の節ごとの箇条、「What 背景 holds」「What 決定 holds」「Format」の段落、分担の文を、`02_architecture.md` の 3.4 節のとおりに改め、採らなかった案の段落を足し、ADR-0050 へのリンクを置く。
- **完了基準:**
  - `make doc-guard` が通ること。

#### ステップ 1-2: CLAUDE.md の分担の文の改訂（F-002）

- **変更対象ファイル:**
  - `CLAUDE.md`
- **作業内容:**
  - [ ] 「Design decisions (ADR)」の「Who holds what」で ADR が持つものを述べる項目を、`02_architecture.md` の 3.5 節のとおりに改める。ステップ 1-1 の規約の分担の文と同じものを挙げることを読んで確かめる。
- **完了基準:**
  - `make doc-guard` が通ること。

#### ステップ 1-3: ADR-0050 の背景のラベルの編集上の訂正（F-003）

- **変更対象ファイル:**
  - `docs/dev/adr/0050-fable-partial-review.md`
- **作業内容:**
  - [ ] `02_architecture.md` の 3.6 節のとおりに、`**実績：**` を `**実績・根拠：**` に改め、`**費用と役割（0131）：**` の段落を「実績・根拠」の下の箇条に移す。文は変えない。
  - [ ] このステップのコミットのメッセージに、訂正の行を 1 行書く。例: `Editorial correction: docs/dev/adr/0050-fable-partial-review.md: rename the background label 実績 to 実績・根拠 and move the 費用と役割（0131） paragraph under it; no decision changed`。
- **完了基準:**
  - `make doc-guard` が通ること。

#### ステップ 1-4: 全体の確かめと差分の記録（F-001〜F-005）

- **変更対象ファイル:**
  - `docs/tasks/0142_adr_decision_format/03_implementation_plan.md`（7 章の差分の記録）
- **作業内容:**
  - [ ] グリーンゲート（`make test && make lint`）を走らせ、通ることを確かめる。
  - [ ] [requirements_process.md](../../dev/conventions/requirements_process.md) の「Fixed commands」のコマンドで、AC-08・AC-10・AC-12・AC-19 の差分を取り、7 章の差分の記録に書く。
- **完了基準:**
  - グリーンゲートが通り、AC-08・AC-10・AC-12・AC-19 の差分の記録が書かれていること。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

- **M1（フェーズ 1 の完了）:** 規約・`CLAUDE.md`・ADR-0050 を改め、グリーンゲートが通り、差分の記録を書き、PR を作れる状態。

### 3.2 PR 構成

この計画は 1 つのフェーズなので、PR の境界の印は置かず、フェーズ 1 を終えたときに 1 つの PR を作る。

**実装モデル要件**: low

**判定理由**: 文書だけの変更で、前例のない設計の決定も、複数の実装の案も、パネルの契機もなく、どの契機にも当たらない。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

- **文書のガード（`make doc-guard`、`make test` にも含まれる）:**
  - `cmd/yt2column/adr_test.go` の `TestADRRecords` が、変更後の規約の「Template」から 6 つの `##` 見出しを読み、すべての ADR と索引を照らす（AC-01 の `##` 見出しの部分、AC-17、AC-18）。
  - `TestInstructionDocPaths` が、規約と ADR の相対リンクの先があることを確かめる。
- **`diff` による確かめ:** AC-08・AC-10・AC-12・AC-19 は、記録した差分の読み取りで確かめる（7 章）。
- **PR のレビューで読む（`manual`）:** 文の中身を述べる AC は、PR のレビューで読んで確かめる（7 章）。
- **新しいテスト:** 足さない（AC-19）。テストを消すこともない。

## 5. リスク管理 (Risk Management)

- **技術的リスク 1（規約の文と ADR-0050 の食い違い）:** 規約の文が、例とする ADR-0050 の構造（9 つの論点に 7 つの小見出し、`（決定 1・2）` の形の小見出し）を許さない書き方になるおそれがある。
  - 緩和策: ステップ 1-1 で、`02_architecture.md` の 1.2 節の「論点と小見出しの対応」のとおりに書き、ADR-0050 と照らして読む。
- **技術的リスク 2（骨組みの `##` 見出しの数）:** 骨組みに `##` 見出しを足すと、`TestADRRecords` が規約を読めなくなる。
  - 緩和策: 骨組みには `###` 見出しと太字の行だけを足し、`make doc-guard` で確かめる。
- **スケジュールリスク:** 1 つの PR で終わるので、特別な余裕は要らない。

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] フェーズ 1 の完了（ステップ 1-1〜1-4）
- [ ] `make test && make lint` が通ること
- [ ] AC-08・AC-10・AC-12・AC-19 の差分の記録を書き、確かめ直したこと
- [ ] PR を作成した
- [ ] PR がマージされた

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
| AC-09 | `manual` | `CLAUDE.md` と規約の分担の文を PR のレビューで読み比べる | 1-1、1-2 |
| AC-10 | `diff` | 記録した差分の読み取り（下の Diff record (AC-10)） | 1-4 |
| AC-11 | `manual` | ADR-0050 の背景のラベルを PR のレビューで読む | 1-3 |
| AC-12 | `diff` | 記録した差分の読み取り（下の Diff record (AC-12)） | 1-4 |
| AC-13 | `manual` | ステップ 1-3 のコミットの訂正の行と、PR の説明の訂正の段落を PR のレビューで読む | 1-3 |
| AC-14 | `manual` | ADR-0039 の形を、この 3 文書の PR のレビューで読む | （3 文書の PR） |
| AC-15 | `manual` | ADR-0039 の決定・採らなかった案・結果を、書き直しの前の版と照らして、この 3 文書の PR のレビューで読む | （3 文書の PR） |
| AC-16 | `manual` | ADR-0039 の経緯の末尾の 2 つの項目を、この 3 文書の PR のレビューで読む | （3 文書の PR） |
| AC-17 | `test` | `TestADRRecords` が、索引の題名と ADR の 1 行目の題名の食い違いを報告しないこと | （3 文書の PR）、1-4 |
| AC-18 | `test` | `make doc-guard` が通ること | 1-4 |
| AC-19 | `diff` | 記録した差分の読み取り（下の Diff record (AC-19)）。`cmd/yt2column` に差分がないこと | 1-4 |

AC-08・AC-10・AC-12・AC-19 は、差分が小さい文書の変更なので、スクリプトを書かず、記録した差分の読み取りで確かめる。

Diff record (AC-08):

- Compared paths: `docs/dev/conventions/adr.md`

Diff record (AC-10):

- Compared paths: `CLAUDE.md`

Diff record (AC-12):

- Compared paths: `docs/dev/adr/0050-fable-partial-review.md`

Diff record (AC-19):

- Compared paths: `cmd/yt2column`

## 8. 成功基準 (Success Criteria)

- 7 章のすべての AC の検証が済んでいること。
- グリーンゲート（`make test && make lint`）が通ること。

## 9. 次のステップ (Next Steps)

- 既存の ADR を新しい形に書き直す作業を、#1053 で始める。
