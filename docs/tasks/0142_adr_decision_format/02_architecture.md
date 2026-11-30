# アーキテクチャ設計書：ADR の策定手順を改訂し、問題・選択肢・選んだもの・理由を先に示す形にする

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

- **形の正本:** 新しい形の定義は [adr.md](../../dev/conventions/adr.md) の「Template」と「Writing an ADR」だけに置く。ほかの文書は、ADR が持つものの分担を述べる文だけを規約とそろえ、形そのものは写さない。
- **テストの読み取り:** `TestADRRecords` は、規約の「Template」のコードブロックから `##` 見出しだけを数える（`cmd/yt2column/adr_test.go:192-198`、`d7ba32c4f4a0` 時点）。骨組みには `##` 見出しを足さず、`###` 見出しと太字のラベルの行だけを足すので、テストの読み取りも検査も変えずに済む（`01_requirements.md` の AC-18・AC-19）。
- **例と規約の一致:** 規約が例として指す ADR-0050 が、規約の文と食い違わないようにする。ADR-0050 は背景のラベルだけを直す（`01_requirements.md` の F-003）。ADR-0050 の決定の小見出しに論点の番号がないことは、#1053 で補う（`01_requirements.md` の「小見出しと論点の対応」）。

### 1.2. 設計の際に決めたこと（2026-11-30）

- **テンプレートの骨組み:** 規約の「Template」のコードブロックに、新しい形の骨組みを加える。背景には 4 つのラベルを示す。決定には、まとめの段落と、`### <番号>. <要旨>（論点 <番号>）` の小見出し、その下の「選んだもの」「理由」を示す。採らなかった案には、`### <論点の名前>（決定 <番号>）` の小見出しを示す。説明の文は「Writing an ADR」に置く。
  - 理由: 一目で形が分かり、ADR を書くエージェントが写しやすいため。`TestADRRecords` は `##` 見出しだけを数えるので、骨組みを足しても検査は変わらない。
  - 採らなかった案: 「Template」を `##` 見出しだけのままにし、形を文章だけで説明する案。形が一目で分からず、写しにくい。
  - 人の答え: 骨組みを加える。
  - ADR の判断: [ADR-0039](../../dev/adr/0039-adr-writing-criteria.md) を更新する（ADR の書き方の基準の一部のため）。
- **ADR が持つものを述べる文:** 次の 6 か所で、ADR が持つものを「決定が答える問題と選択肢、今の決定とその理由、採らなかった案、経緯」と挙げる形にそろえる。`CLAUDE.md` の「Quick Links」の ADR Index の行と「Design decisions (ADR)」の「Who holds what」の項目、規約の冒頭の段落と「Writing an ADR」の分担の文、索引 `docs/dev/adr/README.md` の冒頭の段落、`requirements_process.md` の「Document Status Format」で ADR を述べる文である。
  - 理由: issue #1052 の完了の条件にある「食い違わない」を、文面の上でもはっきりさせるため。人が選んだのは `CLAUDE.md` と規約の分担の文の 2 か所だが、同じことを述べる文はほかに 4 か所あり、2 か所だけ変えると残りと食い違うため。
  - 採らなかった案: 文を変えない案。今の文は新しい形と矛盾しないが、ADR が問題と選択肢を持つことが文面に表れず、食い違わないことがはっきりしない。
  - 人の答え: `CLAUDE.md` と規約の両方に加える。残りの 4 か所は、レビューでの指摘を受け、同じ理由で対象に加えた。
  - ADR の判断: ADR-0039 を更新する（同上）。

`01_requirements.md` の 2 回目の確認で決めた「小見出しと論点の対応」「選択肢の記録がない ADR」「旧形式の ADR に足す論点の置き場所」は、3.3 節と 3.4 節の書き方に反映する。

### 1.3. 概念モデル

N/A（簡易な進め方。変更は規約・`CLAUDE.md`・ADR などの文書だけで、実行時の構成要素もデータの流れもないため、Mermaid 図は省く）。

## 2. システム構成 (System Structure)

このタスクは Go と拡張のコードを変えない。変える文書は次のとおりである。

- **規約:** `docs/dev/conventions/adr.md`、`docs/dev/conventions/requirements_process.md`、`docs/dev/conventions/document_formatting.md`（英語）。
- **エージェントの指示:** `CLAUDE.md`（英語）。
- **ADR:** `docs/dev/adr/0039-adr-writing-criteria.md`、`docs/dev/adr/0050-fable-partial-review.md`、索引 `docs/dev/adr/README.md`（日本語）。

ADR-0039 と索引の ADR-0039 の行は、要件定義書・設計書・実装計画書をまとめて出すこの PR（以下「3 文書の PR」）ですでに改めた（`01_requirements.md` の F-004）。この PR は、ADR-0039 の「決定」に、規約とのずれの記述も置く。実装の PR は、それ以外を変え、規約を改めるのと同じ PR で ADR-0039 のずれの記述を消す。

## 3. コンポーネント設計 (Component Design)

### 3.1. データ構造・インターフェース

N/A（型もインターフェースも追加・変更しない）。

### 3.2. コンポーネント責務と変更対象ファイル一覧

| ファイル | 変更内容 | 対応 F / AC |
|---|---|---|
| `docs/dev/conventions/adr.md` | 冒頭の段落を改める。「Template」のコードブロックに骨組みを加える（3.3 節）。「Writing an ADR」を改める（3.4 節）。「Editorial corrections」の「Classifying a change」の旧形式の ADR の項目を改める（3.4 節） | F-001（AC-01〜AC-08）、F-002（AC-09） |
| `CLAUDE.md` | 「Quick Links」の ADR Index の行と、「Who holds what」で ADR が持つものを述べる項目を改める（3.5 節） | F-002（AC-09・AC-10） |
| `docs/dev/adr/README.md` | 冒頭の段落で ADR が持つものを述べる文を改める（3.5 節） | F-002（AC-09・AC-20） |
| `docs/dev/conventions/requirements_process.md` | 「Document Status Format」で ADR を述べる文を改める（3.5 節） | F-002（AC-09・AC-20） |
| `docs/dev/adr/0050-fable-partial-review.md` | 「背景」のラベル `実績` を `実績・根拠` に改め、`費用と役割（0131）` の段落を「実績・根拠」の下の箇条に移す（3.6 節） | F-003（AC-11〜AC-13） |
| `docs/dev/conventions/document_formatting.md` | 「Where the rules apply」に、ADR の決定を変える PR の例外を指す 1 文を足す（3.7 節） | F-001（AC-21） |
| `docs/dev/adr/0039-adr-writing-criteria.md` | この 3 文書の PR で改めた。実装の PR では、規約とのずれの記述を消す（3.8 節） | F-004（AC-14〜AC-16・AC-22） |
| 索引の ADR-0039 の行 | この 3 文書の PR で改めた。実装の PR では変えない | F-004（AC-17） |

**変更しないもの:**

- Go のファイル: 検査を足さない決定（`01_requirements.md` の AC-19）。
- 規約のうち、3.2 節の表に挙げた箇所の外（`01_requirements.md` の 2.3 節と AC-08）。
- ADR-0039・ADR-0050 以外の ADR: 書き直しは #1053 で行う。

### 3.3. 「Template」の骨組み

コードブロックの中身は次の形にする。`##` 見出しは今の 6 つのままで、`###` 見出しと太字のラベルの行だけを足す。`<…>` は書き手が埋める箇所である。

```markdown
# ADR-NNNN: <題名>

## 状態

| 項目 | 値 |
|---|---|
| 状態 | `有効` |

## 背景

**問題：** <決定が答える問題>

**実績・根拠：** <決定の根拠になった事実（あるときだけ）>

**制約：** <決定を縛る前提（あるときだけ）>

**決めることと選択肢：** <この問題に対して、次の N つを決める必要があった。>

1.  **<論点>：** <選択肢、または `選択肢は記録されていない`>

## 決定

<決定の全体を短くまとめた段落>

<正本の文書へのリンクの段落（あるときだけ）>

### 1. <選んだものの要旨>（論点 1）

-   **選んだもの：** <選んだもの>
-   **理由：** <理由>

## 採らなかった案

### <論点の名前>（決定 1）

-   **<採らなかった案>。** <採らなかった理由>

## 結果

## 経緯
```

コードブロックの前の文（「An ADR has exactly these `##` sections, in this order. Under them, `###` subheadings may be added; no other `##` heading may be.」）は残し、骨組みの意味は「Writing an ADR」で述べていることを示す 1 文を足す。

### 3.4. 規約の「Writing an ADR」と「Classifying a change」の改め方

- **冒頭の節ごとの箇条:** 背景・決定・採らなかった案の 3 つの箇条を、新しい形に合わせて改める。「背景」は 4 項目を、「決定」はまとめの段落と論点ごとの小見出しを、「採らなかった案」は同じ論点に分けることを、それぞれ 1 行で述べ、詳細は下の段落へ送る。状態・結果・経緯の箇条は変えない。
- **「Who 背景 and 決定 are for」:** 読み手の説明は残し、続く段落の数を述べる文を、足した段落に合わせて改める。
- **「What 背景 holds」:** 次を述べる（AC-02）。
  - 4 つの項目、固定のラベル、順序。
  - 必ず書く項目（問題・決めることと選択肢）と、あるときだけ書く項目（実績・根拠・制約）。
  - 各項目の下に入れ子のラベルの箇条を置けること。
  - 調査の数字は、決定の根拠になるものだけを `実績・根拠` に書くこと（今の規則を新しい形の中に置き直す）。
  - 元になった文書に選択肢の記録がないときは、`選択肢は記録されていない` と書くこと。
  - 論点を既存の決定から言い直しても、新しい事実を足したことにはならないこと。
  - 前の決定は経緯へ、退けた形は採らなかった案へ置き、背景に重ねないこと。前の規則の中身とその出どころも、それ自体が決定の根拠でない限り書かないこと（どちらも今の規則）。
- **「What 決定 holds」:** 「後の変更が守る規則を 1 項目ずつ書く」という文を、次に置き換える（AC-03・AC-07）。
  - まとめの段落と、あるときだけ置く正本へのリンクの段落。
  - 論点ごとの小見出しと「選んだもの」「理由」。必要なら補足の太字のラベルの項目を足せること。
  - 1 つの小見出しが複数の論点に答えてよく、答える論点の番号を見出しの末尾に `（論点 N）` の形で書くこと。どの論点にも、いずれかの小見出しが答えること。
  - 論点が 1 つだけの ADR は小見出しを省けること。
  - 小見出しかリンクの段落で、仕様の正本の場所（文書と節の見出し、またはパッケージかファイル）を、行番号なしで示すこと（今の「Give each item … the place of its specification」の規則を、新しい形の中に置き直す）。

  正本の一覧や腐りやすい細部を書き写さない規則、`理由は記録されていない` の規則、ずれの記述の規則は、そのまま残す。
- **採らなかった案の段落（新設）:** 決定と同じ論点に分け、小見出しの末尾に `（決定 N）`（複数の決定に答えるときは `（決定 1・2）`）を付けること、論点が 1 つだけの ADR は 1 つの箇条書きでよいことを述べる（AC-04）。今の「採らなかった案」の箇条にある `理由は記録されていない` の規則は残す。
- **例:** 新しい形の例として ADR-0050 へ相対リンクする（AC-05）。ADR-0050 の決定の小見出しには論点の番号がまだないことも 1 文で述べる。
- **「Format」:** 「The formatting applies to the whole section」と「the formatting still applies to the whole section」の 2 つの文を、下の例外を除くと述べる文に改め、「決定を変える PR は変える部分だけを基準に合わせる」という今の文に、次を足す（AC-06）。
  - 旧形式の ADR では、変える論点を、背景の末尾の `決めることと選択肢` の項目、決定の既存の記述の後の小見出し、採らなかった案の既存の記述の後の `（決定 N）` の小見出しとして足すこと。
  - この足し方が [document_formatting.md](../../dev/conventions/document_formatting.md)「Where the rules apply」の例外であることと、その理由（変える部分だけを合わせる決定を保つため）。
  - 例外の範囲: PR が変えない旧形式の記述は、内容の基準にも書式の規約にも合わせ直さなくてよく、PR が足す論点は新しい形と書式の規約に従うこと。
  - 全体の書き直しは、編集上の訂正の 1 つ目の種類として行えること。
- **分担の文:** 「決定」の箇条にある「The ADR holds the reasons, the alternatives, and the history.」を、決定が答える問題と選択肢、今の決定とその理由、採らなかった案、経緯を挙げる文に改める（AC-09）。
- **「Classifying a change」:** 「A PR that changes the decision of an ADR written before these criteria brings only the part it changes to the criteria.」の項目を、「Writing an ADR」の「Format」を指す文に改め、2 か所で規則が食い違わないようにする（AC-06・AC-08）。

### 3.5. ADR が持つものを述べるほかの文の改め方

次の 5 つの文を、決定が答える問題と選択肢、今の決定とその理由、採らなかった案、経緯を挙げる文に改める（6 か所目の、規約の分担の文は 3.4 節で改める）。それぞれ、その文のほかは変えない（AC-09・AC-10・AC-20）。

- `CLAUDE.md` の「Quick Links」の ADR Index の行（「The major design decisions in effect now, each with its reasons, …」）。
- `CLAUDE.md` の「Who holds what」の「An ADR holds the summary of the decision in effect, its reasons, the alternatives not taken, and its history across tasks.」。
- 規約 `adr.md` の冒頭の段落の 1 文目（「An ADR records one subject of major decisions: …」）。
- 索引 `docs/dev/adr/README.md` の冒頭の段落の「各 ADR は、主題ごとに、今効いている決定、その理由、採らなかった案、タスクをまたぐ経緯を持つ。」。
- `requirements_process.md` の「Document Status Format」の「An ADR under `docs/dev/adr/` holds a major decision across tasks: its current form, its reasons, the alternatives not taken, and its history; …」。

### 3.6. ADR-0050 の直し

- `**実績：**` を `**実績・根拠：**` に改める。
- `**費用と役割（0131）：**` の段落を、「実績・根拠」の下の箇条（`**効いた条件：**`・`**弱点：**`）の後に、同じ深さの箇条 `-   **費用と役割（0131）：** …` として移す。文は変えない。
- これは編集上の訂正の 1 つ目の種類（基準に合わせる書き直し）で、新しい事実を足さず、同じ節の中で段落を移すだけである。コミットのメッセージに訂正の行を書き、PR の説明に訂正の段落を書く（AC-13）。

### 3.7. 書式の規約の改め方

`document_formatting.md` の「Where the rules apply」の、触れた節の全体を規則に合わせるという段落の後に、1 文を足す。ADR の決定を変える PR が旧形式の ADR に論点を足すときは、`adr.md` の「Writing an ADR」の「Format」が定める例外に従う、という文である。ほかの文は変えない（AC-21）。

### 3.8. ADR-0039 のずれの記述

この 3 文書の PR は、ADR-0039 の「決定」の論点 1 の小見出しに、規約とのずれの記述を 1 項目置く。新しい形と例外が、まだ `adr.md` と `document_formatting.md` に書かれておらず、規約が今も規則を 1 項目ずつ書く形を定めていることを述べ、issue #1052 へ完全な URL でリンクする。実装の PR は、3.3 節〜3.5 節と 3.7 節の変更と同じ PR でこの項目を消し、訂正の行に記録する（AC-22）。

## 4. エラーハンドリング設計 (Error Handling Design)

N/A（実行時の処理がなく、エラーを扱わないため）。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A（`docs/dev/security.md` の適用条件に当たらない。外部コマンド、API キー、キャッシュ、ネットワーク、信頼しないテキストのどれも扱わないため）。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A（実行時の処理フローがないため、Mermaid 図は省く）。

## 7. テスト戦略 (Test Strategy)

- **文書のガード（`make doc-guard`）:** `TestADRRecords` が、変更後の規約の「Template」から 6 つの `##` 見出しを読み、すべての ADR と索引を照合して通ることを確かめる（AC-01 の `##` 見出しの部分、AC-17、AC-18）。`TestInstructionDocPaths` が、規約と ADR に足した相対リンクの先があることを確かめる。
- **`diff` による確かめ（記録した差分の読み取り）:** `adr.md`・`CLAUDE.md`・ADR-0050・`requirements_process.md`・索引・`document_formatting.md`・ADR-0039 の `origin/main` からの差分の範囲を確かめる（AC-08・AC-10・AC-12・AC-20〜AC-22）。Go のファイルを加えも変えもしないことは、差分全体のファイルの一覧で確かめる（AC-19）。
- **PR のレビューで読む（`manual`）:** 規約の文の中身（AC-01〜AC-07・AC-09）、ADR-0050 の直しの記録（AC-13）、ADR-0039 の形と中身（AC-14〜AC-16）は、文の意味の問題なので、PR のレビューで読んで確かめる。AC-15 は書き直しの前後の関係を述べるが、全体の書き直しは差分の範囲を限る形では表せないので、書き直しの前の版と読み比べて確かめる。

## 8. 実装の優先順位 (Implementation Priorities)

変更はどれも小さな文書の変更なので、1 つのフェーズにまとめる。

1. **フェーズ 1:** 規約・`CLAUDE.md`・索引・`requirements_process.md`・`document_formatting.md` の改訂、ADR-0050 と ADR-0039 の編集上の訂正、文書のガードと差分の確かめ。

## 9. 将来の拡張性 (Future Extensibility)

- 既存の ADR を新しい形に書き直す作業は #1053 で行う。書き直しは、この規約の新しい形を基準にした、編集上の訂正の 1 つ目の種類になる。ADR-0050 の決定の小見出しに論点の番号を補うことも、そこで行う。
- すべての ADR が新しい形になった後で、背景のラベルや決定の小見出しを検査で確かめるかは、そのときに改めて決める。

## 変更履歴

- 2026-11-30 承認（isseis、#1247）
