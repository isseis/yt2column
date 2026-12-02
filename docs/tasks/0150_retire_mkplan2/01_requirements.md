# 要件定義書：/mkplan2 を廃止し、PR の境界の設計手順を共有手順に移す

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-12-02 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、独立したコマンド `/mkplan2` を廃止し、PR の境界を設計する手順を `.claude/commands/_lib/` の共有手順に移すことについて、要件を定める。

対応 issue: [#1284](https://github.com/isseis/yt2column/issues/1284)（前提: [#1282](https://github.com/isseis/yt2column/pull/1282)、2026-12-02 にマージ済み）

**背景:**

`/mkplan2` は、PR の境界がない承認済みの実装計画書に、後から境界を入れるコマンドである（`.claude/commands/mkplan2.md:21`）。今は、独立したコマンドとして走る場面がない。

-   **後付けの対象が残っていない:** 2026-12-02 の `origin/main`（`79d162cb`）では、`docs/tasks/` の実装計画書 141 件のうち、`### フェーズ` の見出しが 2 つ以上あって `### PR-` の見出しがないものは 0 件である。
-   **境界は計画書を書くときに作られる:** `/mkplan` は step 8.5 で `mkplan2.md` の steps 4〜9 を走らせて境界を作る（`.claude/commands/mkplan.md:207-211`）。簡易な進め方の `/mkreq` は、`_lib/simple-process.md` から steps 4〜8 を使い、step 9 のチェックリストをレビューに渡す（`.claude/commands/_lib/simple-process.md:158-166`、`.claude/commands/_lib/simple-process.md:202-206`）。
-   **設計し直しは別の経路で足りる:** 承認の前なら、計画書の PR の上で `/fixpr` が直す。承認の後なら、`docs/dev/conventions/requirements_process.md` の「Editing an approved document」に従い、決定の変更として計画書を `draft` に戻す。

一方で、`/mkplan2` は PR の種類の 1 つとして、次の場所で扱われている。

-   **クロスチェックの PR の種類:** `_lib/cross-check-review.md` の COMMAND の値と「The PR kind」の表（`.claude/commands/_lib/cross-check-review.md:50`、`.claude/commands/_lib/cross-check-review.md:68`）、`/crosscheck` の引数（`.claude/commands/crosscheck.md:36-39`）。
-   **PR の引き渡し:** `_lib/task-pr-handoff.md` の呼び出し元の一覧・CROSS_CHECK の入力・Part A step 3（`.claude/commands/_lib/task-pr-handoff.md:8`、`.claude/commands/_lib/task-pr-handoff.md:57`、`.claude/commands/_lib/task-pr-handoff.md:103`）、`runpr.md` の呼び出し元の一覧（`.claude/commands/runpr.md:78`）。
-   **`_context.md`:** Reviewer ping の行、「PR marker conventions」の値の定義の所在、Auto-send の値の定義の所在、PR タイトルの節の前文と「Task-document PR title」の行（`.claude/commands/_context.md:52`、`.claude/commands/_context.md:66`、`.claude/commands/_context.md:147`、`.claude/commands/_context.md:261`、`.claude/commands/_context.md:267`）。
-   **`/runplan` と `/mkplan`:** `/runplan` は、PR マーカーのない複数フェーズの計画書で止まり、`/mkplan2` を走らせるよう案内する（`.claude/commands/runplan.md:52-55`）。`/mkplan` は、計画書がすでにあるときの止まり方の文で `/mkplan2` を挙げる（`.claude/commands/mkplan.md:55`）。
-   **Antigravity の入口:** `.agents/skills/mkplan2/SKILL.md`。
-   **`CLAUDE.md`:** コマンドの一覧と、タスクの PR を作るコマンドとクロスチェックの役割の段落（`CLAUDE.md:258`、`CLAUDE.md:264`、`CLAUDE.md:271`、`CLAUDE.md:282`）。
-   **規約・ガイド・用語集:** `docs/dev/conventions/requirements_process.md`（`docs/dev/conventions/requirements_process.md:89`、`docs/dev/conventions/requirements_process.md:291`）、`docs/dev/guides/review_system.md`（`docs/dev/guides/review_system.md:47`、`docs/dev/guides/review_system.md:516`、`docs/dev/guides/review_system.md:523`、`docs/dev/guides/review_system.md:547`、`docs/dev/guides/review_system.md:600`、`docs/dev/guides/review_system.md:686`）、`docs/translation_glossary.md` の「軽い側の役割」の行（`docs/translation_glossary.md:212`）。
-   **ADR:** ADR-0050 の決定 1・4（`docs/dev/adr/0050-fable-partial-review.md:41`、`docs/dev/adr/0050-fable-partial-review.md:44`、`docs/dev/adr/0050-fable-partial-review.md:66`）、ADR-0042 の仕様の所在（`docs/dev/adr/0042-implementation-model-tiers.md:27`）、ADR-0055 の背景（`docs/dev/adr/0055-harness-independent-commands.md:11`）。
-   **Go のコードとテスト:** `cmd/chief/docs_test.go` は、`mkplan2.md` の step 6 から PR マーカーの形を読み、`chief` の計画書の読み方で読めることを確かめる（`cmd/chief/docs_test.go:59-99`、`cmd/chief/docs_test.go:157-175`）。`internal/chief/reset.go` は、コメントで `/mkplan2` の PR に触れる（`internal/chief/reset.go:24-26`）。

`decide` ツールと `chief` の振る舞いは、`mkplan2` という値を扱わない。

-   **`decide` ツール:** 受け取るのはクロスチェックの側（`heavy` か `light`）だけで、コマンドの名前は受け取らない（`internal/decide/review_records.go:482-488`）。コマンドの名前から側を引く表は、`_lib/cross-check-review.md` の「The PR kind」にしかない。
-   **`chief`:** 次のコマンドとして読むのは `/mkarch`・`/mkplan`・`/runplan` だけで（`internal/chief/screen_report.go:59`）、`/mkplan2` を送ることも読むこともない。

`mkplan2` という語は、過去の記録にも残っている。過去のタスク文書（`docs/tasks/` の 79 ファイル）と、`chief` のテストの入力にした実物の写し（`internal/chief/testdata/plans/real-0098.md:82`、`internal/chief/testdata/plans/real-0102.md:117`、`internal/chief/testdata/plans/real-0111.md:40`、`internal/chief/testdata/gh/pr-view-866-merged.json`）である。

**本書の記述範囲:** 本書は、移す手順の範囲と移したときに変えてよいもの、廃止するものとその後の振る舞い、直す参照の範囲、残す記録、ADR の扱いを定める。次の事項は `02_architecture.md` で決める。

-   共有手順のファイル名と、`mkplan.md` に取り込む部分と `_lib/` に置く部分の分け方。
-   参照の書き換えの具体的な文と、`/runplan` の止まるときの案内の文。
-   `cmd/chief/docs_test.go` が新しい置き場所から形を読む方法。

設計へ引き継ぐ論点は [design_handoff.md](design_handoff.md) に申し送る。

**issue #1284 で決めたこと:**

-   **`/mkplan2` を独立したコマンドとしては廃止する:** 後付けの対象が残っておらず、境界は `/mkplan` と簡易な進め方の `/mkreq` が作り、設計し直しは計画書の PR か `draft` に戻す経路で足りるためである。
-   **PR の境界を設計する手順（`mkplan2.md` の steps 4〜9）を `_lib/` の共有手順に移す:** `/mkplan` と簡易な進め方の `/mkreq` が使い続ける手順を、廃止するコマンドの文書の中に置いておけないためである。
-   **`.claude/commands/mkplan2.md` と `.agents/skills/mkplan2/SKILL.md` を削除する:** コマンドとして見える入口を残さないためである。
-   **クロスチェックの部分レビュー・`/crosscheck`・`decide` ツール・`chief` が扱う PR の種類から `mkplan2` を外す:** 廃止したコマンドの PR は、もう作られないためである。
-   **`CLAUDE.md` のコマンドの一覧と `review_system.md` のフロー図と表から `/mkplan2` を外し、ガイドの記述もこの issue で直す:** 前提の #1282 は、このガイドで `/mkplan2` を「廃止の予定」として扱った（`docs/dev/guides/review_system.md:47`）。

**要件定義の際に決めたこと（2026-12-02）:**

-   **進め方: 通常の進め方。** 次の 3 点から通常の進め方を勧め、人が選んだ。
    -   **及ぶ範囲:** コマンドの定義と共有手順、`_context.md`、`CLAUDE.md`、規約・ガイド・用語集、ADR、Go のテストの約 20 のファイルに及ぶ。
    -   **ADR の決定の変更:** ADR-0050 の決定（「`/mkplan2` も含める」）を変える。
    -   **新しい仕組み:** 作らない。手順の文を移すのが主な作業である。この点だけは簡易な進め方に向く。

    除外の判断: 除外に当たらない。`docs/dev/security.md` の規則と前提、開発ツールの信頼の境界（`fixprguard`・`mergepr`、レビューのスレッドと Bot への依頼の扱い）、外部の依存のどれも変えないためである。ADR: 進め方の選択はこのタスクの中で閉じるので、ADR はない。
-   **`/runplan` は、PR マーカーのない複数フェーズの計画書で今と同じく止まり、案内だけを差し替える。** 案内の先は、「Editing an approved document」に従って計画書を `draft` に戻し、共有手順に従って PR の境界を入れ、計画書の PR を通す経路とする。止まる判定を消すと、手で書いた計画書や古い形の計画書が境界なしで 1 本の PR として走ってしまうためである。ADR: [ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md) を作る（本 PR）。
-   **過去の記録に残る `mkplan2` はそのまま残す。** 対象は `docs/tasks/` の過去のタスク文書と、`internal/chief/testdata/` の実物の写しである。前者はタスクの記録である。後者は実物の写しなので、書き換えるとテストの入力が実物でなくなる。`mkplan2` を消す範囲は、今の手順・規約・ガイド・用語集・ADR の今の決定・コードに限る（F-005）。ADR: 廃止の範囲なので、ADR-0059 の「結果」に書く。
-   **ADR: 新しい ADR（ADR-0059）を作る。** 「PR の境界は計画書を書くときにだけ設計し、その手順を共有手順に置いて、後から入れるコマンドを持たない」という、開発プロセスとツールの方針の決定である。ADR-0050 の主題はクロスチェックの部分レビューなので、この決定の置き場所としては主題がずれる。ADR-0050 は、決定 1・4 の一覧から `/mkplan2` を外し、経緯に 1 行足す（本 PR）。ADR-0042 の仕様の所在の `mkplan2.md` は、共有手順ができる実装の PR で、編集上の訂正として直す。ADR-0055 の背景のコマンドの一覧は当時の記録なので直さない。ADR: [ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md) を作り、[ADR-0050](../../dev/adr/0050-fable-partial-review.md) を更新する（本 PR。どちらも実装までの食い違いを書く）。
-   **`chief` のプロトコル番号は上げない（調べて確かめた）。** `chief` は `/mkplan2` を送らず、次のコマンドとしても読まない（背景）。変わるのは `internal/chief/reset.go` のコメントと `cmd/chief/docs_test.go` が形を読む場所だけで、`chief` の引数・出力・終了コードの契約は変わらない。ADR: 契約を変えないので、ADR はない。
-   **`decide` ツールのコードは変えない（調べて確かめた）。** `decide` ツールはコマンドの名前を受け取らない（背景）。issue の「`decide` ツールが扱う PR の種類から外す」は、手順の側の表（`_lib/cross-check-review.md` の「The PR kind」）から外すことで満たす。ADR: なし（ADR-0059 の決定に含まれる）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   PR の境界を設計する手順を、走らせるコマンドから独立した 1 つの共有手順に置き、`/mkplan` と簡易な進め方の `/mkreq` が今と同じ手順で境界を作れるようにする。
-   独立したコマンド `/mkplan2` と、それを PR の種類の 1 つとして扱う記述をなくし、維持の負担を減らす。

### 2.2. スコープ (In Scope)

-   `mkplan2.md` の steps 4〜9 の内容を共有手順に移すこと（F-001）。
-   `/mkplan`・簡易な進め方の `/mkreq`・`_context.md`・規約の参照を共有手順に替えること（F-001、F-003）。
-   `/mkplan2` のコマンドの定義と Antigravity の入口を削除し、PR の種類から外すこと（F-002）。
-   `/runplan` の止まるときの案内と、承認済みの計画書に境界を入れる経路の記述（F-003）。
-   `CLAUDE.md`・`review_system.md`・用語集の記述（F-004）。
-   `cmd/chief/docs_test.go` が形を読む場所と、`internal/chief/reset.go` のコメント（F-004）。
-   ADR-0059 の作成と ADR-0050・ADR-0042 の更新（F-006）。

### 2.3. スコープ外 (Out of Scope)

-   **PR の境界の設計の規則そのもの:** 設計の原則、実装モデル要件の値と判定の条件、自動送信の値、PR マーカーの形、レビューのチェックリストの項目は変えない。理由: issue は置き場所を移すことだけを求めており、規則を変えると移し替えの誤りと仕様の変更が区別できなくなる。
-   **過去のタスク文書と `chief` の testdata の書き換え:** 理由は「要件定義の際に決めたこと（2026-12-02）」の 3 つ目。
-   **ADR-0055 の背景:** 当時のコマンドの一覧の記録なので直さない（「要件定義の際に決めたこと（2026-12-02）」の 4 つ目）。
-   **`decide` ツールと `chief` のコードの振る舞い・プロトコル番号:** 理由は「要件定義の際に決めたこと（2026-12-02）」の 5・6 つ目。
-   **承認済みの計画書の境界を設計し直す専用のコマンド:** 作らない。理由: 設計し直しは、計画書の PR の `/fixpr` か、「Editing an approved document」の経路で足りる（issue #1284 で決めたこと）。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: PR の境界を設計する手順を共有手順に移す

`mkplan2.md` の steps 4〜9 を、`.claude/commands/_lib/` の共有手順（名前は設計で決める）に移す。`/mkplan` と簡易な進め方の `/mkreq` は、移した手順を使う。移した後も、両者が計画書に境界を作る手順と、境界のレビューで使うチェックリストは変わらない。

**Acceptance Criteria**:
- **AC-01**: `mkplan2.md` の steps 4〜9 の内容が、共有手順に変わらずにある。移す前の文との違いは、次のものに限る。
    -   参照の書き換え: 手順の番号、ファイルの名前、「this command」などコマンドとしての自分を指す語を、新しい置き場所に合わせて書き換えたもの。
    -   step 9 の手順で、独立したコマンドとしてだけ意味を持つ指示を除いたもの。
    -   `mkplan.md` が step 8.5 で `mkplan2.md` に送っている、手順の範囲についての説明を移したもの（設計で共有手順に取り込むと決めた場合だけ）。
- **AC-02**: 共有手順は、実装モデル要件の値（`high`・`standard+high-review`・`low`）とその判定の条件、`**判定理由**` の書き方、自動送信の値（`auto`・`hold`）を定める唯一の場所である。`_context.md` の「PR marker conventions」（part 1 の Values と「Auto-send field」）は、値の定義の所在として共有手順を挙げ、`mkplan2.md` を挙げない。
- **AC-03**: `/mkplan` の step 8.5 は、計画書の `### フェーズ` の見出しが 2 つ以上のとき、共有手順の設計・挿入・レビュー（移す前の steps 4〜9 に当たる部分）を走らせる。フェーズが 1 つのときの `PR 構成` の節の書き方は変わらない。`mkplan.md` の差分は、`mkplan2.md` を指す参照を共有手順に替えたものと、step 4 の前の止まり方の文（AC-09）に限る。
- **AC-04**: 簡易な進め方の `/mkreq` は、フェーズが 2 つ以上の計画書で、共有手順の設計と挿入の部分（移す前の steps 4〜8 に当たる部分）を走らせ、境界のレビューのチェックリスト（移す前の step 9 のチェックリスト）を 3 文書のレビューに渡す。`_lib/simple-process.md` の差分は、`mkplan2.md` を指す参照を共有手順に替えたものに限る。
- **AC-05**: `cmd/chief/docs_test.go` は、PR マーカーの形を共有手順から読む。共有手順の PR マーカーの形が `chief` の計画書の読み方で読めない形に変わると、テストが失敗する。

#### F-002: `/mkplan2` を廃止し、PR の種類から外す

`/mkplan2` のコマンドの定義と Antigravity の入口を削除し、`/mkplan2` を PR の種類の 1 つとして扱う記述を除く。

**Acceptance Criteria**:
- **AC-06**: `.claude/commands/mkplan2.md` と `.agents/skills/mkplan2/` がない。Antigravity の入口とコマンドの定義の対応を確かめるテスト（`internal/devguard/skills_docs_test.go`）が通る。
- **AC-07**: `_lib/cross-check-review.md` の COMMAND の値と「The PR kind」の表、`/crosscheck` の `<command>` の値、`_lib/task-pr-handoff.md` の呼び出し元の一覧と CROSS_CHECK の COMMAND の値、`runpr.md` の呼び出し元の一覧、`_context.md` の Reviewer ping の行と「Task-document PR title」の行が、`mkreq`・`mkarch`・`mkplan`・`runplan`（タスク文書のコマンドの一覧では `runplan` を除く 3 つ）だけを挙げ、`mkplan2` を挙げない。
- **AC-08**: `/crosscheck mkplan2 <task>` を走らせると、`<command>` が「The PR kind」の表にない値として引数の確かめで止まり、受け付ける値を報告する。ワーカーを起動せず、有効かの判定を走らせず、記録を書かない（今の表にない値と同じ振る舞い。`.claude/commands/crosscheck.md:59-61`、`.claude/commands/_lib/cross-check-review.md:71-74`）。
- **AC-09**: `/mkplan` が、計画書がすでにあるときに止まって示す文は、`/mkplan2` を挙げない。代わりに、承認済みの計画書に境界を入れる経路（F-003）を示す。
- **AC-10**: `_lib/task-pr-handoff.md` の Part A step 3 で、`/runplan` が続けて使えるブランチの条件は、タスク文書のコマンドのコミットを「`docs(<task-id>): draft` で始まる件名のコミット」だけで定め、`mkplan2.md` の PR の境界のコミットを挙げない。

#### F-003: 境界のない計画書と、承認済みの計画書の境界を設計し直す経路

`/runplan` が PR マーカーのない複数フェーズの計画書に出会ったときの振る舞いと、承認済みの計画書に境界を入れる経路を定める。

**Acceptance Criteria**:
- **AC-11**: `/runplan` は、計画書の `### フェーズ` の見出しが 2 つ以上あって `### PR-` の見出しがないとき、今と同じく実装に進まずに止まり、報告する。報告は、PR の境界がないことと、次の経路を利用者に示す。
    -   `docs/dev/conventions/requirements_process.md` の「Editing an approved document」に従い、決定の変更として計画書を `draft` に戻す。
    -   共有手順に従って PR の境界を入れる。
    -   計画書の PR を通して承認を受けてから、`/runplan` を走らせ直す。

    報告は `/mkplan2` を挙げない。`/runplan` は、自分で境界を入れない。
- **AC-12**: `docs/dev/conventions/requirements_process.md` の「Review Flow」は、`/mkplan2` の代わりに、承認済みの計画書に PR の境界を入れるか設計し直すときの経路（AC-11 の経路）を述べる。同じ文書の変更履歴の PR 番号の項目で、PR より前に行を書く例の一覧は `/mkplan2` を挙げない。

#### F-004: ガイド・用語集・`CLAUDE.md`・`chief` の記述をそろえる

**Acceptance Criteria**:
- **AC-13**: `CLAUDE.md` のコマンドの一覧に `/mkplan2` の行がなく、`/crosscheck` の行が挙げるコマンド、タスクの PR を作るコマンドの段落、クロスチェックの軽い側のコマンドの一覧が `/mkplan2` を挙げない。
- **AC-14**: `docs/dev/guides/review_system.md` は、`/mkplan2` と `mkplan2.md` を挙げない。PR の境界のレビューの行は、そのレビューを持つ共有手順を正本として挙げ、走る条件を「`/mkplan` で計画のフェーズが 2 つ以上のとき」と簡易な進め方の 3 文書の PR に限る。フロー図の前の、`/mkplan2` を「廃止の予定」として図から外すと述べた文は、廃止の後の状態を述べる文に変わる。
- **AC-15**: `docs/translation_glossary.md` の「軽い側の役割」の行が挙げるコマンドは、`/mkplan`・`/runplan` である。
- **AC-16**: `internal/chief/reset.go` のコメントは `/mkplan2` を挙げない。`internal/chief` の Go のコード（`_test.go` と `testdata/` を除く）の差分は、コメントに限る。`chief` のプロトコル番号は変わらない。`internal/decide` に差分がない。

#### F-005: `mkplan2` を消す範囲

**Acceptance Criteria**:
- **AC-17**: このタスクの最後の実装の PR の head で、`git grep -n mkplan2` の当たりは、次の場所に限る。
    -   `docs/tasks/` の下（過去のタスク文書と、このタスクの文書）。
    -   `internal/chief/testdata/` の下（実物の写し）。
    -   ADR の「背景」「採らなかった案」「経緯」と、ADR-0059 の全体（廃止の決定と経緯を述べる）。

    この確かめは、一時スクリプトか `diff` の確かめとして 1 回行う。古い名前がないことを確かめる恒久的なテストは足さない（`CLAUDE.md` の「Testing Strategy」）。

#### F-006: ADR

**Acceptance Criteria**:
- **AC-18**: [ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md) があり、ADR の索引に行がある。決定は、PR の境界は計画書を書くとき（`/mkplan` と簡易な進め方の `/mkreq`）にだけ設計し、その手順を共有手順に置き、後から入れるコマンドを持たず、境界のない計画書では `/runplan` が止まって「Editing an approved document」の経路を示す、である。実装の前は、今の `mkplan2.md` が残っていることを食い違いとして決定に書き、このタスクの最後の実装の PR がその記述を除く。
- **AC-19**: ADR-0050 の決定 1 と決定 4 の一覧は `/mkplan2` を挙げず、決定 1 の「`/mkplan2` も含める」の項目がない。経緯に、`/mkplan2` の廃止で PR の種類から外したことの 1 行がある。実装の前は、`_lib/cross-check-review.md` の表に `mkplan2` の行が残っていることを食い違いとして決定に書き、このタスクの最後の実装の PR がその記述を除く。
- **AC-20**: 実装の後、ADR-0042 の「決定」が挙げる手順の所在は、`mkplan2.md` の代わりに共有手順を挙げる。この直しは編集上の訂正として行い、コミットメッセージと PR の説明に訂正の行を残す（`docs/dev/conventions/adr.md` の「Editorial corrections」）。ADR-0055 の背景は変わらない。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   N/A。手順の文書の置き場所を移すだけで、実行時の処理を変えない。

### 4.2. セキュリティ (Security)

-   N/A。条件付きのガイド（`docs/dev/security.md`）の発動条件（外部コマンドの起動、API キー、キャッシュのディレクトリ、ネットワークへの送信、信頼しないテキストの埋め込み）のどれにも当たらない。開発ツールの信頼の境界（ADR-0015）も変えない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   **進行中のブランチ:** 2026-12-02 の時点で開いている PR（#1278、#1283、#1285）は、どれも `/mkplan2` の PR ではない。廃止の後に、古い手順で `/crosscheck mkplan2` を走らせたときは AC-08 のとおり止まり、何も記録しない。
-   **過去の記録:** クロスチェックの記録の行はコマンドの名前を持たない（`.claude/commands/_lib/cross-check-review.md:902-903`）。そのため、`/mkplan2` の PR で書かれた過去の記録の読み方は変わらない。

### 4.4. 互換性 (Compatibility)

-   `/mkplan` と簡易な進め方の `/mkreq` が作る計画書の形（PR マーカー、`3.2 PR 構成` の表、§6 の一覧、フェーズが 1 つのときの `PR 構成` の節）は変わらない（AC-01、AC-03、AC-04）。`chief` と `decide` ツールが計画書を読む方法も変わらない。

### 4.5. 保守性 (Maintainability)

-   PR の境界の設計の規則は、共有手順の 1 か所にだけ置く（AC-02）。`/mkplan` と `_lib/simple-process.md` は、規則を写さずに共有手順を参照する。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   **文書のテスト:** 文書のテストは値・構造・実行できる例だけを確かめ、古い名前がないことを確かめる恒久的なテストは足さない（`CLAUDE.md` の「Testing Strategy」、[ADR-0016](../../dev/adr/0016-document-test-policy.md)）。AC-17 は 1 回の確かめで済ませる。
-   **言語:** 共有手順とコマンドの定義は英語、規約は英語、ガイド・ADR・用語集は日本語で書く（`CLAUDE.md` の「Document language」）。
-   **ADR の変更:** ADR-0059 の作成と ADR-0050 の決定の変更は本 PR で行い、ADR-0042 の訂正は実装の PR で行う（`CLAUDE.md` の「Design decisions (ADR)」、`docs/dev/conventions/adr.md`）。

## 6. 用語集 (Glossary)

-   用語は `docs/translation_glossary.md` と統一する。
-   **PR の境界:** 実装計画書を PR に分ける区切り。計画書では `### PR-N 作成ポイント` の節（PR マーカー）、`### 3.2 PR 構成` の表、§6 の PR ごとの一覧で表す。
-   **共有手順:** `.claude/commands/_lib/` に置き、複数のコマンドが名前で参照する手順の文書。本書では、PR の境界を設計する手順を移す先を指す。
