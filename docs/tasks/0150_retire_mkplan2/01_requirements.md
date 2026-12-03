# 要件定義書：/mkplan2 を廃止し、PR の境界の設計手順を共有手順に移す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `full` |
| Created | 2026-12-02 |
| Review date | 2026-12-02 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、独立したコマンド `/mkplan2` を廃止し、PR の境界を設計する手順を `.claude/commands/_lib/` の共有手順（§6 で定義）に移すことについて、要件を定める。

対応 issue: [#1284](https://github.com/isseis/yt2column/issues/1284)（前提: [#1282](https://github.com/isseis/yt2column/pull/1282)、2026-12-02 にマージ済み）

**背景:**

`/mkplan2` は、PR の境界がない承認済みの実装計画書に、後から境界を入れるコマンドである（`.claude/commands/mkplan2.md:21`）。今は、独立したコマンドとして走る場面がない。

-   **後付けの対象が残っていない:** 2026-12-02 の `origin/main`（`79d162cb`）では、`docs/tasks/` の実装計画書 141 件のうち、`### フェーズ` の見出しが 2 つ以上あって `### PR-` の見出しがないものは 0 件である。
-   **境界は計画書を書くときに作られる:** `/mkplan` は step 8.5 で `mkplan2.md` の steps 4〜9（step 8.5 を除く）を走らせて境界を作る（`.claude/commands/mkplan.md:207-211`、`.claude/commands/mkplan2.md:21`）。簡易な進め方の `/mkreq` は、`_lib/simple-process.md` から steps 4〜8 を使い、step 9 のチェックリストをレビューに渡す（`.claude/commands/_lib/simple-process.md:158-166`、`.claude/commands/_lib/simple-process.md:202-206`）。issue #1284 によれば、境界を作った最近の PR（#1276、#1279、#1078、#784）は、どれも `/mkplan` の経路である。
-   **設計し直しは別の経路で足りる:** 承認の前なら、計画書の PR の上で `/fixpr` が直す。承認の後なら、`docs/dev/conventions/requirements_process.md` の「Editing an approved document」に従い、決定の変更として計画書を `draft` に戻す（`docs/dev/conventions/requirements_process.md:27-44`）。

`mkplan2.md` の手順のうち、`/mkplan` と簡易な進め方の `/mkreq` が使う steps 4〜9（step 8.5 を除く）の外にあるものは、独立したコマンドとして走るときだけ使われる。

-   **step 2（前提の確かめ）:** 計画書が `approved` でないとき、`### PR-` の節がすでにあって利用者が上書きを求めないとき、フェーズが 1 つのときは、止まる（`.claude/commands/mkplan2.md:32-35`）。
-   **step 8.5（`draft` に戻す）:** 計画書を `draft` に戻し、変更履歴に、要旨を `PR 境界を加えた` とした `draft` に戻した行を書く。変更履歴のない計画書は、先に変更履歴のある形へ移し替える。そのうえで、境界の最初の版をコミットする（`.claude/commands/mkplan2.md:125`）。
-   **step 9.5（`japrose`）と step 10（直しのコミット）:** 境界のレビューの後に `japrose` を走らせ、直しをまとめてコミットする（`.claude/commands/mkplan2.md:133`、`.claude/commands/mkplan2.md:135`）。
-   **steps 1・1.5・3・11・12:** タスクの特定、ブランチの準備、先行文書の読み込み、PR の作成と引き渡し（クロスチェックの部分レビューとローカルの CLI レビューを含む）、報告。

一方で、`/mkplan2` は PR の種類の 1 つとして、次の場所で扱われている。

-   **クロスチェックの PR の種類:** `_lib/cross-check-review.md` の COMMAND の値と「The PR kind」の表（`.claude/commands/_lib/cross-check-review.md:50`、`.claude/commands/_lib/cross-check-review.md:68`）、`/crosscheck` の引数（`.claude/commands/crosscheck.md:36-39`）。
-   **PR の引き渡し:** `_lib/task-pr-handoff.md` の呼び出し元の一覧・CROSS_CHECK の入力・Part A step 3（`.claude/commands/_lib/task-pr-handoff.md:8`、`.claude/commands/_lib/task-pr-handoff.md:57`、`.claude/commands/_lib/task-pr-handoff.md:103`）、`runpr.md` の呼び出し元の一覧（`.claude/commands/runpr.md:78`）。
-   **`_context.md`:** Reviewer ping の行、「PR marker conventions」の値の定義の所在、Auto-send の値の定義の所在、PR タイトルの節の前文と「Task-document PR title」の行（`.claude/commands/_context.md:52`、`.claude/commands/_context.md:66`、`.claude/commands/_context.md:147`、`.claude/commands/_context.md:261`、`.claude/commands/_context.md:267`）。PR タイトルの節の前文は、`推奨タイトル` の形を書き出す唯一の例外として、`mkplan2.md` が挿入する PR マーカーのひな形を挙げる。
-   **`/runplan` と `/mkplan`:** `/runplan` は、PR マーカーのない複数フェーズの計画書で止まり、`/mkplan2` を走らせるよう案内する（`.claude/commands/runplan.md:53-55`）。`/mkplan` は、計画書がすでにあるときの止まり方の文（step 3）で `/mkplan2` を挙げ、フェーズが 1 つのときのチェックリストの項目で `mkplan2.md` の step 4 と step 9 を参照し、step 8.5 のフェーズが 1 つのときの `PR 構成` の節の書き方で step 4 を参照する（`.claude/commands/mkplan.md:55`、`.claude/commands/mkplan.md:185`、`.claude/commands/mkplan.md:220`）。
-   **`_lib/simple-process.md`:** 使うほかのコマンドの手順の一覧、3 文書を書く手順、3 文書のレビューのチェックリストと危険が高いときのレビューで、`mkplan2.md` を参照する（`.claude/commands/_lib/simple-process.md:21`、`.claude/commands/_lib/simple-process.md:160-165`、`.claude/commands/_lib/simple-process.md:206`、`.claude/commands/_lib/simple-process.md:223-224`）。
-   **Antigravity の入口:** `.agents/skills/mkplan2/SKILL.md`。
-   **`CLAUDE.md`:** コマンドの一覧と、タスクの PR を作るコマンドとクロスチェックの役割の段落（`CLAUDE.md:258`、`CLAUDE.md:264`、`CLAUDE.md:271`、`CLAUDE.md:282`）。
-   **規約・ガイド・用語集:** `docs/dev/conventions/requirements_process.md`（`docs/dev/conventions/requirements_process.md:89`、`docs/dev/conventions/requirements_process.md:291`）、`docs/dev/guides/review_system.md`（`docs/dev/guides/review_system.md:47`、`docs/dev/guides/review_system.md:516`、`docs/dev/guides/review_system.md:523`、`docs/dev/guides/review_system.md:547`、`docs/dev/guides/review_system.md:600`、`docs/dev/guides/review_system.md:686`）、`docs/translation_glossary.md` の「軽い側の役割」の行（`docs/translation_glossary.md:212`）。
-   **ADR:** ADR-0050 の決定 1・4（`origin/main` の `docs/dev/adr/0050-fable-partial-review.md:41`、`:44`、`:66`。本 PR がこれらから `/mkplan2` を除く）、ADR-0042 の仕様の所在（`docs/dev/adr/0042-implementation-model-tiers.md:27`）、ADR-0055 の背景（`docs/dev/adr/0055-harness-independent-commands.md:11`）。
-   **Go のコードとテスト:** `cmd/chief/docs_test.go` は、`mkplan2.md` の step 6 から PR マーカーの形を読み、`chief` の計画書の読み方で読めることを確かめる（`cmd/chief/docs_test.go:58-100`、`cmd/chief/docs_test.go:158-177`）。`internal/chief/reset.go` は、コメントで `/mkplan2` の PR に触れる（`internal/chief/reset.go:24-26`）。

`decide` ツールと `chief` の振る舞いは、`mkplan2` という値を扱わない。

-   **`decide` ツール:** 受け取るのはクロスチェックの側（`heavy` か `light`）だけで、コマンドの名前は受け取らない（`internal/decide/review_records.go:482-491`）。コマンドの名前から側を引く表は、`_lib/cross-check-review.md` の「The PR kind」にしかない。
-   **`chief`:** 次のコマンドとして読むのは `/mkarch`・`/mkplan`・`/runplan` だけで（`internal/chief/screen_report.go:59`）、`/mkplan2` を送ることも読むこともない。

`mkplan2` という語は、過去の記録にも残っている。過去のタスク文書（`docs/tasks/` の 79 ファイル）と、`chief` のテストの入力にした実物の写し（`internal/chief/testdata/plans/real-0098.md:82`、`internal/chief/testdata/plans/real-0102.md:117`、`internal/chief/testdata/plans/real-0111.md:40`、`internal/chief/testdata/gh/pr-view-866-merged.json`）である。

**本書の記述範囲:** 本書は、移す手順の範囲と移したときに変えてよいもの、廃止するものとその後の振る舞い、直す参照の範囲、残す記録、ADR の扱いを定める。次の事項は `02_architecture.md` で決める。

-   共有手順のファイル名と、フェーズが 1 つのときの `PR 構成` の節の書き方を `mkplan.md` の step 8.5 に残すか共有手順に移すか（AC-03）。
-   参照の書き換えの具体的な文と、`/runplan` の止まるときの案内の文。
-   `cmd/chief/docs_test.go` が新しい置き場所から形を読む方法。

設計へ引き継ぐ論点は [design_handoff.md](design_handoff.md) に申し送る。

**issue #1284 で決めたこと:**

-   **`/mkplan2` を独立したコマンドとしては廃止する:** 後付けの対象が残っておらず、境界は `/mkplan` と簡易な進め方の `/mkreq` が作り、設計し直しは計画書の PR か `draft` に戻す経路で足りるためである。
-   **PR の境界を設計する手順（`mkplan2.md` の steps 4〜9）を `_lib/` の共有手順に移す:** `/mkplan` と簡易な進め方の `/mkreq` が使い続ける手順を、廃止するコマンドの文書の中に置いておけないためである。`mkplan.md` に取り込まず `_lib/` に置くのは、簡易な進め方の `/mkreq` も同じ手順を使い、あるコマンドの文書がほかのコマンドの手順を持つという今の形を繰り返さないためである。
-   **`.claude/commands/mkplan2.md` と `.agents/skills/mkplan2/SKILL.md` を削除する:** コマンドとして見える入口を残さないためである。
-   **クロスチェックの部分レビュー・`/crosscheck`・`decide` ツール・`chief` が扱う PR の種類から `mkplan2` を外す:** 廃止したコマンドの PR は、もう作られないためである。
-   **`CLAUDE.md` のコマンドの一覧と `review_system.md` のフロー図と表から `/mkplan2` を外し、ガイドの記述もこの issue で直す:** 前提の #1282 は、このガイドで `/mkplan2` を「廃止の予定」として扱った（`docs/dev/guides/review_system.md:47`）。

**要件定義の際に決めたこと（2026-12-02）:**

-   **進め方: 通常の進め方。** 次の 3 点から通常の進め方を勧め、人が選んだ。
    -   **及ぶ範囲:** コマンドの定義と共有手順、`_context.md`、`CLAUDE.md`、規約・ガイド・用語集、ADR、Go のテストの約 20 のファイルに及ぶ。
    -   **ADR の決定の変更:** ADR-0050 の決定（「`/mkplan2` も含める」）を変える。
    -   **新しい仕組み:** 作らない。手順の文を移すのが主な作業である。この点だけは簡易な進め方に向く。

    除外の判断: 除外に当たらない。`docs/dev/security.md` の規則と前提、開発ツールの信頼の境界（`fixprguard`・`mergepr`、レビューのスレッドと Bot への依頼の扱い）、外部の依存のどれも変えないためである。ADR: 進め方の選択はこのタスクの中で閉じるので、ADR はない。
-   `/runplan` は、PR マーカーのない複数フェーズの計画書で今と同じく止まり、案内だけを差し替える。案内の先は、共有手順の「承認済みの計画書に境界を入れる」節（3 つ目の決定）に従って PR の境界を入れ（計画書を `draft` に戻すのは節の手順である）、計画書の PR で承認を受ける経路とする。止まる判定を消すと、手で書いた計画書や古い形の計画書が境界なしで 1 本の PR として走ってしまうためである。人が推奨のとおり選んだ。ADR: [ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md) を作る（本 PR）。
-   承認済みの計画書に境界を入れる経路の手順を、共有手順の節として移す（セルフレビューの指摘を受けて人に尋ねた）。`mkplan2.md` のうち独立したコマンドとして走るときの手順である、冒頭の読み込み（`_context.md`、`_lib/harness.md` とそれが選ぶアダプタ）、前提の確かめ（step 2）、先行文書の読み込み（step 3）、`draft` に戻して変更履歴を書きコミットする手順（step 8.5）、境界のレビュー（step 9）、`japrose`（step 9.5）と直しのコミット（step 10）を、共有手順の「承認済みの計画書に境界を入れる」節に移す。ブランチの準備と PR の作成（steps 1.5・11。`_lib/task-pr-handoff.md` の Part A と Part B）は移さない。節を走らせるブランチの用意は設計で決める（AC-11）。この経路の PR は、`/runpr` の作成の経路で開く。そのため、クロスチェックの部分レビューは走らず、ローカルの CLI レビューだけが走る。今は対象が 0 件で、使う見込みが低いので、この差を受け入れる。人が推奨のとおり選んだ。ADR: [ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md) の決定 3 と「結果」に書く（本 PR）。
-   過去の記録に残る `mkplan2` はそのまま残す。対象は `docs/tasks/` の過去のタスク文書と、`internal/chief/testdata/` の実物の写しである。前者はタスクの記録である。後者は実物の写しなので、書き換えるとテストの入力が実物でなくなる。`mkplan2` を消す範囲は、今の手順・規約・ガイド・用語集・ADR の今の決定・コードに限る（F-005）。人が推奨のとおり選んだ。ADR: 廃止の範囲なので、ADR-0059 の「結果」に書く。
-   ADR: 新しい ADR（ADR-0059）を作る。「PR の境界は原則として計画書を書くときに設計し、その手順を共有手順に置いて、後から入れる専用のコマンドを持たない」という、開発プロセスとツールの方針の決定である。ADR-0050 の主題はクロスチェックの部分レビューなので、この決定の置き場所としてはずれる。ADR-0050 は、決定 1・4 の一覧から `/mkplan2` を外し、経緯に 1 行足す（本 PR）。ADR-0042 の仕様の所在の `mkplan2.md` は、共有手順ができる実装の PR で、編集上の訂正として直す。ADR-0055 の背景のコマンドの一覧は当時の記録なので直さない。人が推奨のとおり選んだ。ADR-0059 と ADR-0050 の食い違いの記述は issue #1284 にリンクするので、issue の本文に ADR-0059 の名前を足すことも、人が認めた（`docs/dev/conventions/adr.md` の「Discrepancy statements」）。ADR: [ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md) を作り、[ADR-0050](../../dev/adr/0050-fable-partial-review.md) を更新する（本 PR。どちらも実装までの食い違いを書く）。
-   `chief` のプロトコル番号は上げない（調べて確かめた）。`chief` は `/mkplan2` を送らず、次のコマンドとしても読まない（背景）。変わるのは `internal/chief/reset.go` のコメントと `cmd/chief/docs_test.go` が形を読む場所だけで、`chief` の引数・出力・終了コードの契約は変わらない。人に示したが、明示の承認はない（異論なし）。ADR: 契約を変えないので、ADR はない。
-   `decide` ツールのコードは変えない（調べて確かめた）。`decide` ツールはコマンドの名前を受け取らない（背景）。issue の「`decide` ツールが扱う PR の種類から外す」は、手順の側の表（`_lib/cross-check-review.md` の「The PR kind」）から外すことで満たす。人に示したが、明示の承認はない（異論なし）。ADR: なし（ADR-0059 の決定に含まれる）。

**実装の際に決めたこと（2026-12-03）:**

-   **PR #1312 が ADR-0013 と ADR-0050 に足した `/mkplan2` の扱い:** 計画書の承認後にマージされた PR #1312（`abc6f6d6`）が、`docs/dev/adr/0013-review-setup.md` の決定 3（`PR を開く前の 1 回`）・結果（`受け入れた危険`）・`経緯` と、`docs/dev/adr/0050-fable-partial-review.md` の決定 1（`。廃止まで残る \`/mkplan2\` を含む`）・`経緯` に `/mkplan2` を足した。この実装の PR で、ADR-0013 の決定 3 と結果の `/mkplan2` および ADR-0050 の決定 1 の「。廃止まで残る `/mkplan2` を含む」を編集上の訂正として除き、ADR-0013 の「経緯」は過去の記録として残して AC-18 の許可対象に加える（ADR-0050 の「経緯」はすでに AC-18 に含まれる）。
    -   理由: F-005（「ADR の今の決定から `mkplan2` を除き、過去の記録だけに残す」）および ADR-0050 の「廃止まで残る」の意図に合い、廃止後に現行決定へ古い参照を残さないためである。`## 経緯` は規約により書き換えない。
    -   人の答え: 推奨のとおり、編集上の訂正で除き、ADR-0013 の「経緯」を AC-18 の許可対象に加える。
    -   ADR: 決定の変更なし（ADR-0013・ADR-0050 とも `/mkplan2` 廃止に伴う古い参照の削除であり、`docs/dev/conventions/adr.md` の編集上の訂正に当たるため、`経緯` への追記はしない）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   PR の境界を設計する手順を、走らせるコマンドから独立した 1 つの共有手順に置き、`/mkplan` と簡易な進め方の `/mkreq` が今と同じ手順で境界を作れるようにする。
-   独立したコマンド `/mkplan2` と、それを PR の種類の 1 つとして扱う記述をなくし、維持の負担を減らす。

### 2.2. スコープ (In Scope)

-   `mkplan2.md` の steps 4〜9（step 8.5 を除く）の内容を共有手順に移すこと（F-001）。
-   `/mkplan`・簡易な進め方の `/mkreq`・`_context.md`・規約の参照を共有手順に替えること（F-001、F-003）。
-   `/mkplan2` のコマンドの定義と Antigravity の入口を削除し、PR の種類から外すこと（F-002）。
-   承認済みの計画書に境界を入れる手順を共有手順の節として移すことと、`/runplan` の止まるときの案内（F-003）。
-   `CLAUDE.md`・`review_system.md`・用語集の記述（F-004）。
-   `cmd/chief/docs_test.go` が形を読む場所と、`internal/chief/reset.go` のコメント（F-004）。
-   `mkplan2` を消す範囲の確かめ（F-005）。
-   ADR-0059 の作成と ADR-0050・ADR-0042 の更新（F-006）。

### 2.3. スコープ外 (Out of Scope)

-   **PR の境界の設計の規則そのもの:** 設計の原則、実装モデル要件の値と判定の条件、自動送信の値、PR マーカーの形、レビューのチェックリストの項目は変えない。理由: issue は置き場所を移すことだけを求めており、規則を変えると移し替えの誤りと仕様の変更が区別できなくなる。
-   **過去のタスク文書と `chief` の testdata の書き換え:** 理由は「要件定義の際に決めたこと（2026-12-02）」の 4 つ目。
-   **ADR-0055 の背景:** 当時のコマンドの一覧の記録なので直さない（「要件定義の際に決めたこと（2026-12-02）」の 5 つ目）。
-   **`decide` ツールと `chief` のコードの振る舞い・プロトコル番号:** 理由は「要件定義の際に決めたこと（2026-12-02）」の 6・7 つ目。
-   **承認済みの計画書の境界を設計し直す専用のコマンド:** 作らない。理由: 設計し直しは、計画書の PR の `/fixpr` か、共有手順の「承認済みの計画書に境界を入れる」節（F-003）の経路で足りる（issue #1284 で決めたこと）。
-   **その経路の PR でのクロスチェックの部分レビュー:** 走らせない。理由は「要件定義の際に決めたこと（2026-12-02）」の 3 つ目。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: PR の境界を設計する手順を共有手順に移す

`mkplan2.md` の steps 4〜9（step 8.5 を除く）を、`.claude/commands/_lib/` の共有手順（名前は設計で決める）に移す。`/mkplan` と簡易な進め方の `/mkreq` は、移した手順を使う。移した後も、両者が計画書に境界を作る手順と、境界のレビューで使うチェックリストは変わらない。

**Acceptance Criteria**:
- **AC-01**: `mkplan2.md` の steps 4・5・6・7・8・9（step 8.5 を除く）と、PR の境界のレビューのチェックリストの内容が、共有手順に変わらずにある。移す前の文との違いは、参照の書き換え（手順の番号、ファイルの名前、「this command」などコマンドとしての自分を指す語を、新しい置き場所に合わせて書き換えたもの）に限る。
- **AC-02**: 実装モデル要件の値（`high`・`standard+high-review`・`low`）の意味と判定の条件、`**判定理由**` の書き方、自動送信の値（`auto`・`hold`）を当てる条件を定める場所は、共有手順だけである。`_context.md` の「PR marker conventions」（part 1 の Values と「Auto-send field」）と「PR title and squash subject」の前文は、定義の所在と PR マーカーのひな形の所在として共有手順を挙げ、`mkplan2.md` を挙げない。
- **AC-03**: `/mkplan` の step 8.5 は、計画書の `### フェーズ` の見出しが 2 つ以上のとき、共有手順の設計・挿入・レビュー（AC-01 の範囲。移す前の steps 4〜9 のうち step 8.5 を除く部分）を走らせる。フェーズが 1 つのときに書く `PR 構成` の節の形は変わらない。`mkplan.md` の差分は、次のものに限る。
    -   `mkplan2.md` を指す参照（step 8 のチェックリストの単一フェーズの項目を含む）を、共有手順に替えたもの。
    -   step 3 の止まり方の文（AC-10）。
    -   設計で決めた場合に限り、step 8.5 のうちフェーズが 1 つのときの `PR 構成` の節の書き方を、内容を変えずに共有手順に移したもの。
- **AC-04**: 簡易な進め方の `/mkreq` は、フェーズが 2 つ以上の計画書で、共有手順の設計と挿入の部分（移す前の steps 4〜8 に当たる部分）を走らせ、境界のレビューのチェックリストを 3 文書のレビューに渡す。危険が高いときは、計画書に PR マーカーがあれば、共有手順の境界のレビューを走らせる（`.claude/commands/_lib/simple-process.md:223-224`）。`_lib/simple-process.md` の差分は、`mkplan2.md` を指す参照を共有手順に替えたものと、その参照を挙げる段落の見出しの語の直し（「ほかのコマンドの手順」に共有手順を含める直し）に限る。設計で AC-03 の 3 つ目のもの（フェーズが 1 つのときの書き方を共有手順に移すこと）を選んだときは、その書き方を指す `mkplan.md` の step 8.5 への参照を共有手順に替えたものも、この差分に含む。
- **AC-05**: `cmd/chief/docs_test.go` は、PR マーカーの形を共有手順から読み、フェーズが 1 つのときの `PR 構成` の節の形を、その書き方を持つ文書（`mkplan.md` の step 8.5 か共有手順）から読む。`mkplan2.md` を読まず、通る。

#### F-002: `/mkplan2` を廃止し、PR の種類から外す

`/mkplan2` のコマンドの定義と Antigravity の入口を削除し、`/mkplan2` を PR の種類の 1 つとして扱う記述を除く。

**Acceptance Criteria**:
- **AC-06**: `.claude/commands/mkplan2.md` と `.agents/skills/mkplan2/` がない。Antigravity の入口とコマンドの定義の対応を確かめるテスト（`internal/devguard/skills_docs_test.go`）が通る。
- **AC-07**: `_lib/cross-check-review.md` の COMMAND の値と「The PR kind」の表、`/crosscheck` の `<command>` の値、`_lib/task-pr-handoff.md` の呼び出し元の一覧と CROSS_CHECK の COMMAND の値、`runpr.md` の呼び出し元の一覧、`_context.md` の Reviewer ping の行と「Task-document PR title」の行が、`mkreq`・`mkarch`・`mkplan`・`runplan`（タスク文書のコマンドの一覧では `runplan` を除く 3 つ）だけを挙げ、`mkplan2` を挙げない。この AC に挙げた箇所の差分は、`mkplan2` を除く書き換えに限る。
- **AC-08**: `/crosscheck mkplan2 <task>` を走らせると、`<command>` が「The PR kind」の表にない値として引数の確かめで止まり、受け付ける値を報告する。ワーカーを起動せず、有効かの判定を走らせず、記録を書かない（今の表にない値と同じ振る舞い。`.claude/commands/crosscheck.md:59-61`、`.claude/commands/_lib/cross-check-review.md:71-74`）。
- **AC-09**: `_lib/task-pr-handoff.md` の Part A step 3 で、`/runplan` が続けて使えるブランチの条件は、タスク文書のコマンドのコミットを「`docs(<task-id>): draft` で始まる件名のコミット」だけで定め、`mkplan2.md` の PR の境界のコミットを挙げない。
- **AC-10**: `/mkplan` が step 3 で、計画書がすでにあるときに止まって示す文は、`/mkplan2` を挙げない。代わりに、承認済みの計画書に境界を入れる経路（AC-11 の節）を示す。

#### F-003: 境界のない計画書と、承認済みの計画書に境界を入れる経路

`/runplan` が PR マーカーのない複数フェーズの計画書に出会ったときの振る舞いと、承認済みの計画書に境界を入れる経路を定める。経路の手順は、`mkplan2.md` のうち独立したコマンドとして走るときの手順を、共有手順の節として移したものである。

**Acceptance Criteria**:
- **AC-11**: 共有手順に、承認済みの計画書に PR の境界を入れる節がある。節は、走らせる前に読むもの（`mkplan2.md` の冒頭と同じく、`_context.md`、`_lib/harness.md` とそれが選ぶアダプタ）を挙げ、次の手順をこの順に持つ。それぞれの内容は `mkplan2.md` の対応する箇所と変わらない（違いは参照の書き換えに限る）。
    -   前提の確かめ（step 2）: 計画書が `approved` でなければ止まる。`### PR-` の節がすでにあれば、利用者が求めない限り上書きせずに止まる。フェーズが 1 つなら止まる。
    -   要件定義書と設計書を読む（step 3）。
    -   境界の設計と挿入（AC-01 の範囲のうち、steps 4〜8 に当たる部分）。
    -   計画書を `draft` に戻し、変更履歴を書き、境界の最初の版をコミットする（step 8.5）。
    -   境界のレビュー（step 9）、`japrose`（step 9.5）、直しのコミット（step 10）。

    節は、`main` や detached `HEAD` の上ではコミットしない（`/runpr` は、`main` と detached `HEAD` からは PR を作らない。`.claude/commands/runpr.md:152-153`）。節は PR を開かない。節は、PR を `/runpr` の作成の経路で開くこと、この経路の PR ではクロスチェックの部分レビューが走らないことを述べる。ブランチの作り方と、PR が計画書の承認を受ける形は設計で決める（design_handoff.md の H-03）。
- **AC-12**: `/runplan` は、計画書の `### フェーズ` の見出しが 2 つ以上あって `### PR-` の見出しがないとき、今と同じく実装に進まずに止まり、報告する。報告は、PR の境界がないことと、AC-11 の節に従って境界を入れ、計画書の PR の承認を受けてから `/runplan` を走らせ直すことを示す。報告は `/mkplan2` を挙げない。`/runplan` は、自分で境界を入れない。
- **AC-13**: `docs/dev/conventions/requirements_process.md` の「Review Flow」は、`/mkplan2` の代わりに、承認済みの計画書に PR の境界を入れるときの経路（AC-11 の節）を述べる。同じ文書の変更履歴の PR 番号の項目で、PR より前に行を書く例の一覧は `/mkplan2` を挙げない。

#### F-004: ガイド・用語集・`CLAUDE.md`・`chief` の記述をそろえる

ガイド・用語集・`CLAUDE.md` と `chief` のコメントから `/mkplan2` を除き、廃止の後の状態を述べる。

**Acceptance Criteria**:
- **AC-14**: `CLAUDE.md` のコマンドの一覧に `/mkplan2` の行がなく、`/crosscheck` の行が挙げるコマンド、タスクの PR を作るコマンドの段落、クロスチェックの軽い側のコマンドの一覧が `/mkplan2` を挙げない。
- **AC-15**: `docs/dev/guides/review_system.md` は、`/mkplan2` と `mkplan2.md` を挙げない。PR の境界のレビューの行は、そのレビューを持つ共有手順を正本として挙げ、走る条件を「`/mkplan` で計画のフェーズが 2 つ以上のとき」と「承認済みの計画書に境界を入れるとき（AC-11 の節）」とする。簡易な進め方では、境界のチェックリストを 3 文書のレビューに渡すことを、今の記述（`docs/dev/guides/review_system.md:524`）のとおり述べる。§3.1 の正本の一覧と §5.1「手順の正本」の表は、PR の境界のレビューの正本として共有手順を挙げる（`docs/dev/guides/review_system.md:600`、`docs/dev/guides/review_system.md:686`）。フロー図の前の、`/mkplan2` を「廃止の予定」として図から外すと述べた文は、廃止の後の状態を述べる文に変わる。
- **AC-16**: `docs/translation_glossary.md` の「軽い側の役割」の行が挙げるコマンドは、`/mkplan`・`/runplan` である。
- **AC-17**: `internal/chief/reset.go` のコメントは、次のコマンドが決まらない PR の例に `/mkplan2` を挙げない。`internal/chief` の Go のコード（`_test.go` と `testdata/` を除く）の差分は、コメントに限る。`chief` のプロトコル番号は変わらない。`internal/decide` に差分がない。

#### F-005: `mkplan2` を消す範囲

今の手順・規約・ガイド・用語集・ADR の今の決定・コードから `mkplan2` を除き、過去の記録だけに残す。

**Acceptance Criteria**:
- **AC-18**: このタスクの最後の実装の PR の head で、`git grep -n mkplan2` の当たりは、次の場所に限る。
    -   `docs/tasks/` の下（過去のタスク文書と、このタスクの文書）。
    -   `internal/chief/testdata/` の下（実物の写し）。
    -   ADR-0013 の「経緯」、ADR-0050 の「採らなかった案」の「`/mkplan2` の除外」の項目と「経緯」、ADR-0055 の「背景」、ADR-0059 の全体。

    この確かめは、一時スクリプト（`docs/dev/conventions/requirements_process.md` の「Temporary scripts (`_checks/`)」）で行う。古い名前がないことを確かめる恒久的なテストは足さない（`CLAUDE.md` の「Testing Strategy」）。

#### F-006: ADR

廃止の決定を ADR-0059 に記録し、関係する ADR をそろえる。

**Acceptance Criteria**:
- **AC-19**: [ADR-0059](../../dev/adr/0059-pr-boundary-design-in-plan-writing.md) があり、ADR の索引に行がある。決定は、PR の境界は原則として計画書を書くとき（`/mkplan` と簡易な進め方の `/mkreq`）に設計し、その手順を共有手順に置き、後から入れる専用のコマンドを持たず、境界のない計画書では `/runplan` が止まって AC-11 の節の経路を示す、である。実装の前は、今の `mkplan2.md` が残っていることを食い違いとして決定に書き、このタスクの最後の実装の PR がその記述を除き、仕様の所在に共有手順を足す。この 2 つの直しは編集上の訂正として行い、コミットメッセージと PR の説明に訂正の行を残す（`docs/dev/conventions/adr.md` の「Editorial corrections」）。issue #1284 の本文は ADR-0059 の名前を挙げる。
- **AC-20**: ADR-0050 の決定 1 と決定 4 の一覧は `/mkplan2` を挙げず、決定 1 の「`/mkplan2` も含める」の項目がない。「採らなかった案」の「`/mkplan2` の除外」の項目は、`/mkplan2` が廃止されたことと、後継の承認済みの計画書に境界を入れる経路の PR が部分レビューの対象にならないこと（ADR-0059 の決定 3）を述べる。経緯に、`/mkplan2` の廃止で PR の種類から外したことと、後継の経路の PR が対象にならないことの 1 行がある。ADR-0050 の差分は、これらの項目と食い違いの記述、および PR #1312 が決定 1 に足した「。廃止まで残る `/mkplan2` を含む」の削除に限り、ほかの決定は変わらない。実装の前は、コマンドの定義と `CLAUDE.md` が `/mkplan2` を PR の種類として扱っていることを食い違いとして決定に書き、このタスクの最後の実装の PR がその食い違いの記述と決定 1 の「。廃止まで残る `/mkplan2` を含む」を除く。この直しは編集上の訂正として行い、コミットメッセージと PR の説明に訂正の行を残す（`docs/dev/conventions/adr.md` の「Editorial corrections」）。
- **AC-21**: 実装の後、ADR-0042 の「決定」が挙げる手順の所在は、`mkplan2.md` の代わりに共有手順を挙げ、ADR-0013 の決定 3（「PR を開く前の 1 回」）と結果（「受け入れた危険」）は `/mkplan2` を挙げない（ADR-0013 の「経緯」は変えない）。これらの直しは編集上の訂正として行い、コミットメッセージと PR の説明に訂正の行を残す（`docs/dev/conventions/adr.md` の「Editorial corrections」）。ADR-0055 の背景は変わらない。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   N/A。手順の文書の置き場所を移すだけで、実行時の処理を変えない。

### 4.2. セキュリティ (Security)

-   N/A。条件付きのガイド（`docs/dev/security.md`）の発動条件（外部コマンドの起動、API キー、キャッシュのディレクトリ、ネットワークへの送信、信頼しないテキストの埋め込み）のどれにも当たらない。開発ツールの信頼の境界（ADR-0015）も変えない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   **進行中のブランチ:** 2026-12-02 の時点で開いている PR（`gh pr list --state open` で得た #1278、#1283、#1285）は、どれも `/mkplan2` の PR ではない。廃止の後に `/crosscheck mkplan2` を走らせたときは AC-08 のとおり止まり、何も記録しない。
-   **過去の記録:** クロスチェックの記録の行はコマンドの名前を持たない（`.claude/commands/_lib/cross-check-review.md:902-903`）。そのため、`/mkplan2` の PR で書かれた過去の記録の読み方は変わらない。

### 4.4. 互換性 (Compatibility)

-   `/mkplan` と簡易な進め方の `/mkreq` が作る計画書の形（PR マーカー、`3.2 PR 構成` の表、§6 の一覧、フェーズが 1 つのときの `PR 構成` の節）は変わらない（AC-01、AC-03、AC-04）。`chief` と `decide` ツールが計画書を読む方法も変わらない。

### 4.5. 保守性 (Maintainability)

-   PR の境界の設計の規則は、共有手順の 1 か所にだけ置く（AC-02）。`/mkplan` と `_lib/simple-process.md` は、規則を写さずに共有手順を参照する。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   **文書のテスト:** 文書のテストは値・構造・実行できる例だけを確かめ、古い名前がないことを確かめる恒久的なテストは足さない（`CLAUDE.md` の「Testing Strategy」、[ADR-0016](../../dev/adr/0016-document-test-policy.md)）。AC-18 は 1 回の確かめで済ませる。
-   **言語:** 共有手順とコマンドの定義は英語、規約は英語、ガイド・ADR・用語集は日本語で書く（`CLAUDE.md` の「Document language」）。
-   **ADR の変更:** ADR-0059 の作成と ADR-0050 の決定の変更は本 PR で行い、ADR-0042 の訂正は実装の PR で行う（`CLAUDE.md` の「Design decisions (ADR)」、`docs/dev/conventions/adr.md`）。

## 6. 用語集 (Glossary)

-   用語は `docs/translation_glossary.md` と統一する。
-   **PR の境界:** 実装計画書を PR に分ける区切り。計画書では `### PR-N 作成ポイント` の節（PR マーカー）、`### 3.2 PR 構成` の表、§6 の PR ごとの一覧で表す。
-   **共有手順:** `.claude/commands/_lib/` に置き、複数のコマンドが名前で参照する手順の文書。本書では、PR の境界を設計する手順を移す先を指す。

## 変更履歴

- 2026-12-02 承認（isseis、#1287）
- 2026-12-03 セッション中の再承認：PR #1312 が ADR-0013 と ADR-0050 に足した /mkplan2 の扱い（編集上の訂正と AC-18 の許可対象の追加）（isseis、#1318）
