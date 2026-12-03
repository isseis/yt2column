# アーキテクチャ設計書：ローカルの CLI レビューを PR ごとに 1 回にまとめ、PR を作成した後の修正をマージの前のクロスチェックで見る

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-03 |
| Review date | 2026-12-04 |
| Reviewer | isseis |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。既存のファイルの内容は、commit `a03b0411`（`origin/main`）で確かめた。`file:line` の行番号は、この commit での行番号である。本書は、タスク文書の PR でローカルの CLI レビューを走らせないことにした版（#1312、commit `abc6f6d6`）の要件書を読んで設計した。F-NNN・AC-NN は要件書の項番を、H-NN は [design_handoff.md](design_handoff.md)（以下、申し送り）の項番を指す。申し送りへの対応は 10 章に、受け入れ基準との対応は付録 A にまとめる。本書のレビューで出た、実装の計画で決める項目は [implementation_handoff.md](implementation_handoff.md) に集める。

本書は、要件書 6 章の用語（マージの前のクロスチェック、タスク文書の PR、見た）と、翻訳の用語集の用語（ローカルの CLI レビュー、試行、クロスチェックの部分レビュー、重い側、軽い側、エスカレーションの判定、引き継ぎ、基準値）を、同じ意味で使う。そのほかに、次の用語を使う。

-   **判定のツール:** `decide`（`internal/decide`）。`origin/main` からビルドして走らせる（`.claude/commands/_lib/decide-tool.md`）。
-   **ガードツール:** `fixprguard`（`internal/fixprguard`・`cmd/fixprguard`）。利用者がインストールする。
-   **CLI の共有の手順:** `.claude/commands/_lib/local-cli-review.md`。
-   **クロスチェックの共有の手順:** `.claude/commands/_lib/cross-check-review.md`。
-   **`merge-gate`:** マージの前のクロスチェックを手順とツールの中で呼ぶ英語の名前。`runpr.md` の `PRE_MERGE`（記帳のコミット。`.claude/commands/runpr.md:363`）と取り違えないよう、`pre-merge` という語は使わない。
-   **試行の記録:** ローカルの CLI レビューの試行を示す行。`Local CLI reviewed:` の行と、括弧の中が `coderabbit: ` で始まる `Local CLI review: not run` の行と、試行の開始の行（3.2.1）である。
-   **修正の範囲の行:** 修正のコミットの範囲を示す、決まった形の行（3.1.3）。次の 3 種類である。CLI の共有の手順が書く、理由が `fixes after the attempt` の `Local CLI review: not run` の行。クロスチェックの共有の手順が書く `Cross-check fixes:` の行と `Merge gate fixes:` の行。どれも試行の記録ではない。
-   **merge-gate の印:** `Cross-check review: merge-gate` の行（3.5.5）。今ある「チェックポイントの印」（`Cross-check review: checkpoint`）とは別の行である。
-   **数える記録:** 「見た」の判定が範囲を数える記録の行。`Local CLI reviewed:` の行と、クロスチェックの数える記録（3.7.4）である。
-   **問う merge commit:** `origin/main` を取り込む merge commit のうち、AC-28 が「見たか」を問うもの（3.7.4）。
-   **記帳のコミット:** `PRE_MERGE` のコミットのうち、記帳の行だけを変えたもの（3.7.5）。
-   **SIDE と COMMAND:** クロスチェックの共有の手順の「The PR kind」の表の入力。COMMAND は PR を作ったコマンドの種類、SIDE は重い側（`heavy`）か軽い側（`light`）かである（3.5.1）。
-   **B1:** `runplan.md` の「Before the PR」の最初の確かめ（3.2.2）。
-   **規則 2・規則 4:** 判定のツールの有効かの判定の規則（`internal/decide/review_records.go` の冒頭の注釈。3.5.4）。
-   **`LAST_REVIEWED`・`MERGE_GATE_DONE`:** `/runpr` のセッションの中の値。前者は最後に完了した PR レビューのコミット（今と同じ）、後者はこの実行でマージの前のクロスチェックを走らせたか（3.6）。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **規則は判定のツールの 1 か所に置く。** 「見た」の規則、マージの前のクロスチェックを走らせるかと見る対象、取り込みの merge を問うかの判定は、判定のツールが決める。手順はツールの出力の形だけを読む（要件書 4.5、[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。`coverage` と `merge-gate` は、同じ判定の関数を使う。
-   **既存の仕組みを使い回す。** マージの前のクロスチェックは、クロスチェックの共有の手順の「The standalone path」を使う。守りは、ガードツールの基準値と、今の `check`・`push-review` の比べ方（`compareState`）を使う。呼び出し元が Phase 4.5 だけの `check`・`push-review` は消す（3.9.4）。merge の計算は、`mergepr` の設定と拒む規則（`internal/mergepr/mergemain.go:104-111`、`:947-1024`）を共有のパッケージに移して使う（3.7.4）。
-   **記録の形で宣言する。** 修正のコミットは、記録の位置から推さずに、決まった形の行で宣言する（決定 4）。`no-target` の記録の役割は、照合済みのモデル ID で示す（決定 5）。ガードツールの起点は、サブコマンドで宣言する（決定 2）。
-   **迷ったら関門を緩めない側に倒す。** PR のタスクが決まらないとき、または SIDE を渡さない古い呼び出しのときは重い側とする（AC-40）。判定のツールが失敗したら「見た」としない（AC-23）。ガードツールが比べられないときは、git を起動せず push もしない（AC-19）。

### 1.2. 設計の際に決めたこと（2026-12-03）

人に問うて決めたことは次の 14 である。どれも推奨案が選ばれた。決定 10〜12 は、設計のレビューの指摘を受けて問うた。決定 13・14 と、決定 4 の行の形と、決定 6 の足す文書を先に見ることは、要件書の変更（#1312。タスク文書の PR ではローカルの CLI レビューを走らせない）を受けて問うた。

1.  **`/runplan` で CLI を PR ごとに 1 回にする決め方（H-01）。** 最後のフェーズグループと判断したグループで CLI を呼ぶのは、ブランチに試行の記録がまだないときだけにする。最後と見誤った後に足されたコミットは、CLI を呼び直さず、マージの前のクロスチェックに任せる。実装の記録を書けないハーネスも、同じ規則で 1 回に収まる（3.2）。
    -   理由: 要件書 4.1 の「多くても 1 回」を優先するためである。見誤った後のコミットは、どのみち PR の前のトリアージの修正と同じく、マージの前のクロスチェックが見る。
    -   人の答え: 推奨案（記録がないときだけ）。
    -   ADR: 不要。[ADR-0013](../../dev/adr/0013-review-setup.md) の決定 3（PR ごとに 1 回）の中の、手順の詳細であるため。
2.  **`/runpr` の守り（H-02）。** ガードツールに、スレッドを取らずに基準値だけを取るサブコマンド `review-begin` と、起点を「基準値のコミットの後」にして比べる `review-check`、push する `review-push` を足す（3.9）。起点はサブコマンドの名前で宣言し、`--commit` の値から推さない。プロトコル番号は `main` の値 + 1 に上げる。
    -   理由: `check` と `push-review` は、基準値のコミットを唯一の親とする Phase 4 のコミットを起点にする（`internal/fixprguard/gitstate.go:906-934`）。`/runpr` にはこの基準値も Phase 4 のコミットもない。`/fixpr` の新しいモードにすると、要らないスレッドの取得が付き、ツールの変更も結局要る。
    -   採らなかった案: マージの前のクロスチェックを `/fixpr` の新しいモードとして走らせる案。
    -   人の答え: 推奨案（新しいサブコマンド）。人に示した案はフラグで起点を選ぶ形だった。ガードツールのフラグはどれも値をとり（`cmd/fixprguard/main.go:110-135`）、「どちらか 1 つ」を表せないので、設計のレビューの後に、起点をサブコマンドの名前で宣言する形にした。宣言で選ぶという答えの範囲内の変更である。
    -   ADR: [ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) を更新する（決定 3 を足す）。
3.  **`/runpr` の手順 3 の中の位置（H-02）。** マージの前のクロスチェックは、スレッドの分け方で止まらず、CI が通った後に置く。エスカレーションの判定も CI の後へ移し、マージの前のクロスチェックの直後に置く（3.6.1）。
    -   理由: 止まる PR や CI の失敗した PR で、利用枠（クロスチェックと、エスカレーションの判定の `high` のワーカー）を使わないためである。
    -   採らなかった案: スレッドの分け方の後、CI の待ちの前に置く案。今のエスカレーションの位置に置く案（止まる場合も走る）。
    -   人の答え: 推奨案（CI の後）。
    -   ADR: 不要（`/runpr` の中の順序であり、このタスクの中で閉じる）。
4.  **修正のコミットを記録から見分ける形（H-03、AC-39・AC-15・AC-27・AC-09）。** 修正の範囲を、決まった形の行で記録する。CLI の共有の手順の、試行の後のトリアージの修正は `Local CLI review: not run <START12>..<END12> (fixes after the attempt)`、単独の部分レビューと merge check の修正は `Cross-check fixes: <S12>..<E12>`、マージの前のクロスチェックの修正は `Merge gate fixes: <S12>..<E12>` である（3.1.3）。
    -   理由: 有効かの判定の規則 2 は、記録のコミットの行の範囲で同じ実行の修正を見分ける（`internal/decide/review_records.go:179-183`）。この行を書けば、規則 2 は `Cross-check fixes:` の行を足して読むだけで済む（3.5.4）。クロスチェックの修正を `Local CLI review: not run` の形で書かないのは、タスク文書の PR のブランチにその行を置かないため（AC-09）である。PR の種類で形を書き分けないよう、どの PR でも同じ形にする。マージの前のクロスチェック自身の修正は、判定のツールが `Merge gate fixes:` の接頭辞と merge-gate の印で見分ける（3.7.3）。
    -   採らなかった案:
        -   行を足さず、記録の END から記録のコミットまでのコミットを修正とみなす案。古いブランチの判定が緩む。
        -   クロスチェックの修正も `Local CLI review: not run` の行に決まった理由（`cross-check fixes`・`merge-gate fixes`）で書く案。タスク文書の PR で AC-09 に反する。
        -   タスク文書の PR だけ新しい接頭辞の行にする案。同じ意味の行が 2 つの形になり、手順が PR の種類で書き分けることになる。
    -   人の答え: 推奨案（修正の範囲の行）。行の形は、要件書の変更の後にもう一度問い、推奨案（クロスチェックの修正は新しい接頭辞の行）が選ばれた。
    -   ADR: [ADR-0050](../../dev/adr/0050-fable-partial-review.md) を更新する（決定 9）。
5.  **`no-target` の記録の役割の読み方（AC-26）。** `no-target` の `not run` の行に、照合済みのモデル ID を `run` の行と同じ形（`model <model-id>`）で書く。判定のツールは、どのモードでも同じ読み方（1 つの解析の関数）で、モデルのある形とない形の両方を読む。役割は `run` の行と同じ照合で読み、モデルのない古い行は軽い側の PR でだけ数える（3.5.5・3.7.4）。
    -   理由: `no-target` になるのは、ワーカーの出力がモデルの照合を通った後だけである（`.claude/commands/_lib/cross-check-review.md:305`）。照合済みのモデル ID はすでに手元にある。
    -   採らなかった案: 役割の名前（`cross-check`・`cross-check-light`）を書く案。照合を通ったモデルとの結び付きを、行から確かめられない。
    -   人の答え: 推奨案（モデル ID を書く）。
    -   ADR: ADR-0050 を更新する（決定 9）。
6.  **`/runpr` が PR の種類を求める方法（H-02、AC-17・AC-40）。** `/runpr` は、手順 2 が分ける PR の種類と、PR が足す文書（足す文書がなければ変える文書）から求める（3.5.1）。対応は次のとおりである。計画の PR は `runplan`、タスク文書の PR は、`01_requirements.md` を足すものは `mkreq`、`02_architecture.md` を足すもの（`01` を足さないもの）は `mkarch`、`03_implementation_plan.md` を足すもの（`01`・`02` を足さないもの）は `mkplan` とする。どれも足さないタスク文書の PR は、変える文書で同じ順に決める。単独の変更は新しい行 `standalone`（軽い側）とする。SIDE は表の行の側を判定のツールに渡し、SIDE を渡さない古い手順の呼び出しは重い側とする（3.7.1）。
    -   理由: 手順 2 は、PR の種類をすでにブランチから読んでいる（`.claude/commands/runpr.md:330-343`）。新しい記録の行を足すと、それより前に開いた PR に行がない。
    -   採らなかった案: PR を作ったコマンドが残す新しい記録の行から読む案。
    -   足す文書を先に見る理由: `/mkplan` の PR は、先行文書との食い違いを直すために設計書や要件定義書の字句を直すことが多い。変える文書で決めると、その PR は重い側になり、PR を開く前の軽い側の記録が「見た」に数えられない。タスク文書の PR にローカルの CLI レビューがなくなったので、PR の全体が「見ていない」ものになる。その結果、Claude Code では PR の全体に重い側のマージの前のクロスチェックが走り、OpenCode では `/runpr` のたびに `not run` の記録と CI の待ちが加わる。足す文書で決めれば、PR を開いたコマンドの側と同じになり、関門は PR を開く前のレビューより緩まない。
    -   人の答え: 推奨案（手順 2 と文書から）。足す文書を先に見ることは、要件書の変更（#1312）の後の設計のレビューの指摘を受けて問い、推奨案（足す文書で決める）が選ばれた。設計のレビューでは、判定のツールが差分から重い側を読む案も考えたが、採らなかった。実装の PR の約半分が要件定義書か設計書を変えるので、軽い側と決めた PR（AC-17、要件定義の答え「単独の PR は軽い側」）の多くが重い側になり、人の答えと食い違う。
    -   ADR: ADR-0050 を更新する（決定 9）。
7.  **取り込みの merge を問うかの判定の置き場所（AC-28）。** 判定のツールが、merge の計算の結果との tree の比較と、`main-reference` の箇所を決まった規則で求める。PR を開く前の merge check も、`main-reference` の箇所をこの求め方で得る（3.7.4・3.7.6）。
    -   理由: 要件書 4.5 の「規則の置き場所を 1 か所にする」に合う。`main-reference` の定義が 2 つになると、PR を開く前とマージの前で、同じ merge の扱いが食い違いうる。
    -   採らなかった案: ツールはマージの前の判定にだけ使い、PR を開く前の merge check はセッションが求めたままにする案。
    -   人の答え: 推奨案（ツールで共有）。
    -   ADR: ADR-0050 を更新する（決定 9）。
8.  **merge commit を挟む範囲をワーカーに渡す形（AC-16）。** 判定のツールが、見る対象を一覧で返す。一覧は、見たと分からないコミットの最も古いものから HEAD までの、親が 1 つのコミットと、問う merge commit とその見方（`resolution`・`reference`）である。記録の範囲は `main` のコミットを含まない形にする（merge を挟むときは今のマージベースから HEAD まで）。確かめられない merge があるとき、または対象が上限を超えるときだけ、PR の全体を見る（3.7.3）。
    -   理由: 範囲の始まりが取り込みより前だと、`git diff <START>..HEAD` に `main` の変更が混ざる。判定のツールは、`origin/main` のコミットを含む範囲の記録を数えない（`internal/decide/review_records.go:139-144`）。
    -   採らなかった案: merge を挟むときは、いつも PR の全体を見る案。最も古い見ていないコミットより前のコミットまで見直すので、費用が増える。
    -   人の答え: 推奨案（対象の一覧）。
    -   ADR: ADR-0050 を更新する（決定 9）。
9.  **記帳のコミットを確かめる日本語のリテラルの置き場所（AC-24）。** `internal/planmarker` に置き、`CLAUDE.md` の「Go Idioms」の `internal/planmarker` の例外の範囲を、タスク文書の Document Status の表と変更履歴の行の読み取りに広げる。`internal/planmarker` はリテラルと行の分類だけを持ち、記帳かどうかの判定は判定のツールが行う（3.8）。
    -   理由: 計画書のチェックボックスの照合と同じく、タスク文書の日本語の文と一致させるリテラルである。新しいパッケージを作ると、例外が 1 つ増える。
    -   採らなかった案: 新しいパッケージを作り、例外を 1 つ足す案。
    -   人の答え: 推奨案（`internal/planmarker` を広げる）。
    -   ADR: 不要（`CLAUDE.md` の規則であり、ADR ではない）。
10. **初めての承認のコミット（AC-24）。** 変更履歴のない `draft` の文書（`Comments` が `-`）を初めて承認するとき、変更履歴の節を作って承認の行だけを書くコミットは、記帳のコミットとして「見た」に数える。移される項目（旧規則の Comments、状態表から写した承認の行）が加わるものは数えない（3.7.5）。
    -   理由: AC-24 は「変更履歴のない文書の移し替え」を除く。手順の上では、変更履歴の節を作ることも移し替え（`docs/dev/conventions/requirements_process.md` の「Documents without a change history」の手順 2）の一部である。しかし、新しい文書の初めての承認はほぼすべてこの形なので、除くと、マージをやめた後の `/runpr` で記帳だけのためにマージの前のクロスチェックが走る。それは AC-24 が避けたいことである。関門を緩めるので、人に問うた。
    -   採らなかった案: AC-24 の文字どおり、変更履歴を作るコミットを記帳から除く案。
    -   人の答え: 推奨案（数える）。
    -   ADR: ADR-0013 を更新する（決定 4）。
11. **チェックポイントの CLI の安全網（H-01）。** `/runplan` のチェックポイントで、ブランチに試行の記録が 1 つもないときだけ、ブランチ全体に CLI を 1 回呼ぶ（3.2.2）。
    -   理由: 最後のグループの判断はセッションが計画書を読んで行うので、見逃すと、PR を開く前の外部の目が 0 回になる。試行の記録がないときだけ呼ぶので、要件書 4.1 の上限は守られる。今の B1（`not run` を拾い直すブランチの見直し）は走らない（AC-08）。
    -   採らなかった案: 安全網を置かず、見逃した PR はマージの前のクロスチェックに任せる案。
    -   人の答え: 推奨案（置く）。
    -   ADR: ADR-0013 を更新する（決定 4。CLI を呼ぶ時点を、最後のフェーズグループのほかに足すため）。
12. **`main-reference` の照合の語（AC-16・AC-28）。** 照合する語は、文書をはっきり指すものに限る。`main` の側で変わった文書のパス、タスク文書ならタスクのディレクトリ名（`NNNN_<name>`）、ADR なら `ADR-NNNN` とファイル名、コマンドの定義なら `.claude/commands/` からの相対パスである。語の前後が区切り（英数字・`_`・`-`・`.` 以外、または行の端）であることを条件にする。素のファイル名と 4 桁の番号では照合しない。ただし、同じタスクのディレクトリのファイルの中では、そのタスクの文書を素のファイル名でも照合する。PR を開く前の merge check も、同じ定義を使う（3.7.6）。
    -   理由: 今の merge check の語（素のファイル名とタスク番号。`.claude/commands/_lib/cross-check-review.md:553-565`）は、セッションが「その文書を指すか」を判断しながら当てる前提だった。機械的に照合すると、`01_requirements.md` のように多くのタスクが同じ名前を持つため、ほぼすべての取り込みが問うものになり、AC-28 の節約がなくなる。
    -   採らなかった案: 今の語のまま照合する案。
    -   人の答え: 推奨案（文書を指す語に絞る）。同じタスクの中の素のファイル名を足したのは、設計のレビューの後である。同じタスクの文書は素のファイル名のリンクで前の文書を指すので、除くと、同じタスクの要件定義書が `main` で直された取り込みを問わなくなる。照合を広げる、安全側の変更である。
    -   ADR: ADR-0050 を更新する（決定 9）。
13. **タスク文書の PR の部分レビューを走らせる場所（AC-09）。** Part B の手順 1 は CLI を呼ばない。README の同期は手順 1.5 の後に 1 回だけ行う（3.3）。部分レビューは、手順 1.5 のチェックポイントの入口（Entry 3）が、記録がない（`MISSING`）と判定したときの救済として、今ある「The standalone path」で走らせる。重い側を起動できないハーネス（Antigravity）は、Entry 3 で今の規則どおり引き継ぎで止まる。Part B の入力 LOCAL_REVIEW は消す（3.3）。
    -   理由: Entry 3 は、記録がなければ部分レビューを単独で走らせる経路と、引き継ぎで止まる経路をすでに持つ。新しい経路も、引き継ぎで止まる新しい位置も要らない。指摘だけのトリアージは、「The standalone path」が今と同じく CLI の共有の手順の「Triage rules」で行う。ADR-0050 は、引き継ぎで止まる位置と単独の起動の置き場所を 0151 の設計に任せている。
    -   採らなかった案: Part B の手順 1 で単独の起動を明示して呼ぶ案。経路が 1 つ増え、Entry 3 の救済と同じことをする。
    -   人の答え: 推奨案（Entry 3 の救済で走らせる）。
    -   ADR: ADR-0050 を更新する（決定 4 の「止まる位置と印」と、決定 7 の「手順の置き場所」）。
14. **タスク文書の PR の説明に挙げる修正のコミットの求め方（AC-07）。** 判定のツールの新しいモード `cross-check-fixes` が、`Cross-check fixes:` の行の範囲のコミットを一覧で返す（3.7.8）。この一覧は修正の一覧であり、どのレビューが見たかは `coverage` モードで別に決める（3.3）。
    -   理由: 記録の行の読み方を手順に書かず、規則を判定のツールに置く（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。
    -   採らなかった案: セッションが `git log` から行を読んで一覧を作る案。弱いモデルが読み違えうる。
    -   人の答え: 推奨案（判定のツールの新しいモード）。
    -   ADR: 不要。説明に何を書くかは ADR-0013 が決めており、一覧の求め方はその中の手順の詳細である。

人に問わずに、要件の帰結か安全側の選択として決めたことは次のとおりである。どれもこのタスクの中で閉じ、ADR は要らない。

-   **止まる場合（H-02）。**
    -   ローカルの HEAD が PR の `headRefOid` と違うときは、マージの前のクロスチェックを走らせない（今の COVERAGE と同じく `PARTIAL`）。
    -   `/runpr` の実行の初めに、ローカルのブランチが取ってきたリモートのブランチより進んでいるときは止まり、マージしない（3.6.4）。
    -   リモートの head が動いて `review-push` が止めたときも、止まってマージしない。
    -   理由: どれも安全側である。push していないコミットは、`PRE_MERGE` の push に紛れると、守りを通らずにリモートへ届く。
-   **実行の中で走らせたかの記憶。** 1 回の `/runpr` の実行で走らせたかは、セッションの中の値 `MERGE_GATE_DONE` で覚える。ブランチの記録からは読まない。
    -   理由: AC-15 は「同じ `/runpr` の実行の中で」と定める。ブランチに残る記録では、前の実行と区別できない。
-   **merge-gate の印。** マージの前のクロスチェックの記録のコミットに、`Cross-check review: merge-gate` の行を書く（3.5.5）。判定のツールは、自身の修正を見分けるときにこの印を読む（3.7.3）。`/runpr` の要約も、PR を開く前とマージの前の記録を分けて示すときにこの印を使う（AC-22）。
    -   理由: 修正がないときは修正の範囲の行がないので、記録の行だけでは PR を開く前のものと区別できない。
-   **CLI の試行の記録の有無を判定のツールで読む。** 決定 1・11 の「試行の記録がまだないか」は、判定のツールの新しいモード `cli-attempts` が答える（3.7.2）。
    -   理由: 記録の行の読み方を手順ごとに書かずに済み、弱いモデルの読み違いを防ぐ。
-   **試行の開始の行。** `cli-attempts` で CLI を呼ぶかを決める呼び出し元は、CLI を起動する前に、試行の開始の行を書いた空のコミットを作る（3.2.1）。
    -   理由: 試行の結果の行は、CLI の後の記録のコミット（手順 7.8 など）に書く。CLI を起動した後、そのコミットの前に中断すると、再開したときに `cli-attempts` が `NONE` を返し、B1 が CLI をもう一度起動して、要件書 4.1 の上限を破る。起動の前に書いた行は中断の後も残る。中断で CLI の結果が失われた範囲は、決定 1 と同じく、マージの前のクロスチェックに任せる。
-   **上限の値。** `merge-gate` の対象の上限（50 コミット、200 箇所）と、`merge-reference` が読むファイルの上限（4 MiB）は、人に問わずに決めた。
    -   理由: どれも実装で変えうる値で、超えたときは PR の全体を見る側か、確かめられない側に倒れ、見る範囲は狭まらない（3.7.3・3.7.6）。
-   **取り込みの merge の箇所は、マージの前のクロスチェックのワーカーが見る。** PR を開く前の「The merge check」（`high` 役割のワーカー）は使い回さない（3.5.2）。
    -   理由: AC-17 は、マージの前のクロスチェックの役割を PR の種類の役割と定める。AC-24・AC-28 は、merge check の記録を「見た」の入力に挙げない。1 回の `/runpr` の実行で走らせるワーカーを 1 つに抑えられる。

### 1.3. なぜ今の仕組みでは足りないか

-   **CLI の回数。** CLI の共有の手順は、範囲ごとに最大 2 回試行する（`.claude/commands/_lib/local-cli-review.md:172-176`）。呼び出し元は 9 か所ある（同 `:9-24`）。1 回の試行に減らし、呼び出し元を 2 か所にするには、手順を変えるしかない。
-   **修正の見分け。** 今の有効かの判定は、2 回目の試行の範囲の記録（`Local CLI reviewed:`）か、`not run` の行で修正を見分ける（`internal/decide/review_records.go:179-183`、`:190-194`）。規則 4 は `Local CLI reviewed:` の行しか受けない。試行が 1 回になると、修正を見分ける行がなくなる。
-   **PR を作成した後の修正。** 今は `/fixpr` の Phase 4.5 が CLI で見る（`.claude/commands/fixpr.md:1096`）。それをやめると、どのレビューも見ない。今の仕組みでは `/runpr` に部分レビューを走らせる経路がない。
-   **`/runpr` の守り。** ガードツールの `check`・`push-review` は、`/fixpr` の Phase 4 のコミットを起点にする（`internal/fixprguard/worktree.go:606-683`、`internal/fixprguard/gitstate.go:906-934`）。`/runpr` にはその起点がない。
-   **「見た」の規則。** 今の `coverage` モードは、`Local CLI reviewed:` の範囲と、空のコミット、計画書のチェックボックスだけのコミットしか「見た」としない。merge commit はすべて「見ていない」（`internal/decide/review_records.go:40-51`）。クロスチェックの記録、取り込みの merge、記帳のコミットを扱う規則がない。
-   **`review-range` を広げない理由。** `review-range` は、PR を開く前のクロスチェックの記録だけを読み、範囲の始まりだけを返す（同 `:208-251`）。マージの前のクロスチェックは、`LAST_REVIEWED`、ローカルの CLI レビューの記録、記帳のコミット、問う merge commit を読み、見る対象の一覧を返す。入力も出力も違うので、`coverage` と判定の関数を共有する新しいモードにする。

### 1.4. 概念モデル

矢印 A → B は「A が B の結果を決める」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CLIREC[("CLI の試行の記録")]
    FIXREC[("修正の範囲の行")]
    CCREC[("クロスチェックの記録")]
    MARK[("merge-gate の印")]
    MERGE[("取り込みの merge commit")]
    BOOK[("記帳のコミット")]
    SEEN["「見た」の判定"]
    PM["マージの前のクロスチェック"]
    ESC["エスカレーションの判定"]

    CLIREC --> SEEN
    FIXREC --> SEEN
    CCREC --> SEEN
    MARK --> SEEN
    MERGE --> SEEN
    BOOK --> SEEN
    SEEN --> PM
    SEEN --> ESC

    class CLIREC,FIXREC,CCREC,MARK,MERGE,BOOK data
    class SEEN,PM enhanced
    class ESC process

    subgraph Legend["Legend"]
        L1[("ブランチの記録とコミット")]
        L2["今ある判定"]
        L3["変える、または新しい判定"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

マージの前のクロスチェックは、クロスチェックの記録、修正の範囲の行、merge-gate の印を書く。その記録は次の `/runpr` の実行の「見た」の判定に入る。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

矢印 A → B は「A が B を呼ぶ」を表す。

```mermaid
flowchart TB
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    subgraph Commands["コマンドの定義"]
        RUNPLAN["runplan.md"]
        HANDOFF["_lib/task-pr-handoff.md"]
        RUNPR["runpr.md"]
        FIXPR["fixpr.md"]
        CROSSCMD["crosscheck.md"]
    end
    subgraph Shared["共有の手順"]
        LCR["_lib/local-cli-review.md"]
        CCR["_lib/cross-check-review.md"]
        ESCF["_lib/pr-review-escalation.md"]
        SIMPLE["_lib/simple-process.md"]
    end
    subgraph Tools["Go のツール"]
        DECIDE["decide review-records"]
        GUARD["fixprguard"]
        PMK["internal/planmarker"]
        GMERGE["internal/gitmerge"]
        MERGEPR["internal/mergepr"]
    end

    RUNPLAN -->|"最後のグループ・安全網"| LCR
    HANDOFF -->|"Entry 3・4"| CCR
    HANDOFF -->|"cross-check-fixes"| DECIDE
    RUNPR -->|"単独の変更の 1 回"| LCR
    RUNPR -->|"Entry 5: merge gate"| CCR
    RUNPR -->|"review-begin・review-check・review-push"| GUARD
    RUNPR -->|"エスカレーション"| ESCF
    RUNPR -->|"戻し"| SIMPLE
    CROSSCMD -->|"単独の部分レビュー"| CCR
    LCR -->|"CROSS_CHECK"| CCR
    CCR -->|"cross-check・merge-reference"| DECIDE
    RUNPR -->|"coverage・merge-gate"| DECIDE
    RUNPLAN -->|"cli-attempts"| DECIDE
    RUNPLAN -->|"Launch alone・Entry 3"| CCR
    DECIDE -->|"文書の行の分類"| PMK
    DECIDE -->|"merge の計算"| GMERGE
    MERGEPR -->|"merge の計算"| GMERGE
    FIXPR -->|"Phase 4.5 をやめる"| LCR
    HANDOFF -->|"手順 1・2.5 の CLI をやめる"| LCR

    class RUNPLAN,HANDOFF,RUNPR,CCR,LCR,ESCF,SIMPLE,DECIDE,GUARD,PMK,CROSSCMD,MERGEPR enhanced
    class GMERGE newpkg
    class FIXPR problem

    subgraph Legend["Legend"]
        L2["変えるもの"]
        L3["新しいパッケージ"]
        L4["呼び出しをやめるもの"]
    end
    class L2 enhanced
    class L3 newpkg
    class L4 problem
```

`FIXPR -->|"Phase 4.5 をやめる"| LCR` と `HANDOFF -->|"手順 1・2.5 の CLI をやめる"| LCR` は、今ある呼び出しで、本タスクがなくすものである。ほかの矢印は、変えた後の呼び出しである。`HANDOFF -->|"Entry 3・4"| CCR` は今もある呼び出しで、タスク文書の PR の部分レビューはこの経路で走る（3.3）。`_lib/triage-pattern.md` と `_context.md` は、記述だけを直すので図に入れない（2.2）。

### 2.2. コンポーネント配置

| ファイル | 変更 | 関係する F・AC・決定 |
|---|---|---|
| `.claude/commands/_lib/local-cli-review.md` | 試行を 1 回にする。呼び出し元の一覧・RECORD の表・Terms・記録の行（修正の範囲の行）を変える。「Triage rules」の冒頭の、規則を使う手順の一覧に「Entry 5: merge gate」を足す。GUARD と ROOT を消す。出力 `HANDOFF` とその扱いを消す（3.5.3） | F-002、AC-05・AC-06・AC-36、決定 4・13 |
| `.claude/commands/runplan.md` | 手順 4・4.5・7.7・7.8・5a・8、「Before the PR」の B1 と B3 を変える。Part B に渡す LOCAL_REVIEW を消す | F-001・F-003、AC-01〜AC-04・AC-08、決定 1・11・13 |
| `.claude/commands/_lib/task-pr-handoff.md` | 入力 LOCAL_REVIEW と、Part B の手順 1 の CLI と手順 2.5 を消す。「Continuing after the handoff」の CLI の記述を直す。手順 3 は、計画の PR では未レビューの一覧を残し、タスク文書の PR では方針の文と修正のコミットの一覧に替える | F-002・F-003、AC-07〜AC-09・AC-36・AC-37、決定 13・14 |
| `.claude/commands/fixpr.md` | Phase 4.5 を消し、指す記述を直す | F-005、AC-13・AC-14 |
| `.claude/commands/runpr.md` | 「Authorization」、手順 1（単独の変更）、手順 2（PR の種類）、手順 3（順序とマージの前のクロスチェック）、手順 4（要約・戻し。戻しの PR の説明は Part B の手順 3 のタスク文書の PR の形で、COMMAND `mkreq` を宣言して書く） | F-003・F-004・F-006〜F-008、AC-07・AC-10・AC-12・AC-15〜AC-23・AC-32・AC-33、決定 2・3・6・14 |
| `.claude/commands/_lib/cross-check-review.md` | 冒頭の説明と入口の表、「The PR kind」、「What the entries take and return」、新しい入口「Entry 5: merge gate」と「Launch alone」、「The standalone path」、「Entry 3: checkpoint」、「The handoff stop」、「The merge check」、「Scope criteria」、「The prompt」、「Record lines」、「Reading the record lines」、「The validity decision」 | F-004・F-006・F-007、AC-09・AC-11・AC-16〜AC-18・AC-36・AC-39、決定 4〜8・12・13 |
| `.claude/commands/crosscheck.md` | 修正に CLI を呼ばない記述にする。Part B の手順 1 の「README sync」の段落を指す記述を、README の同期が手順 1.5 の後へ移った形に合わせる | AC-11・AC-37 |
| `.claude/commands/_lib/harness-antigravity.md` | 解決の箇所の差分を書き出す `git show --remerge-diff` の設定を、merge の計算と同じにする | AC-16・AC-28 |
| `.claude/commands/_lib/pr-review-escalation.md` | 基準 4 の関門の一覧に足す | AC-31 |
| `.claude/commands/_lib/triage-pattern.md` | 呼び出し元の一覧を直す（3.1.1） | AC-36 |
| `.claude/commands/_lib/simple-process.md` | 「The finish commit」と「Resuming a return」から、戻しの手順 3 の CLI を消す。3 文書の PR で Part B の手順 1 が CLI とクロスチェックを並列に走らせるという記述を直す | AC-09・AC-12・AC-37、決定 13 |
| `.claude/commands/_context.md` | 「Guard tool」の行、「Harness model mapping」の表を確かめるモードの一覧 | AC-37 |
| `.claude/commands/_lib/decide-tool.md` | `review-records` の役割の説明 | AC-37 |
| `internal/decide/review_records.go` ほか | 冒頭の注釈（契約）、`coverage` の規則と SIDE、新しいモード `merge-gate`・`merge-reference`・`cli-attempts`・`cross-check-fixes`、`cross-check` モードの規則 2・4、`no-target` の行と修正の範囲の行の解析 | F-006・F-007、AC-07・AC-15・AC-16・AC-24〜AC-29・AC-39・AC-40、決定 4〜8・10・12・14 |
| `internal/planmarker` | タスク文書の Document Status の表と変更履歴の行の分類 | AC-24、決定 9・10 |
| `internal/gitmerge`（新しいパッケージ） | `mergepr` の merge の設定と拒む規則を移す | AC-28 |
| `.claude/commands/_lib/decide-launcher.sh` | 取り出すパスの一覧 `EXTRACT_PATHS`（`:49-58`）に `internal/gitmerge` を足す。足さないと、判定のツールのビルドがいつも失敗する | AC-28 |
| `internal/mergepr` | merge の設定と拒む規則を `internal/gitmerge` から使う。振る舞いは変えない | AC-28 |
| `internal/fixprguard`・`cmd/fixprguard` | `review-begin`・`review-check`・`review-push`、基準値の種類、プロトコル番号。`check`・`push-review` を消す（3.9.4） | AC-19、決定 2 |
| `docs/dev/guides/fixprguard_guide.md` | 新しいサブコマンド、止まったときの対処、Phase 4.5 の記述 | AC-37 |
| `docs/dev/conventions/requirements_process.md` | 「Simple Process」の「Never omitted」から、PR を開く前のローカルの CLI レビューを外し、クロスチェックの部分レビューを挙げる | AC-09・AC-37、決定 13 |
| `docs/dev/conventions/adr.md` | 「After the PR is created」の、`/fixpr` のラウンドが Phase 4.5 のローカルの CLI レビューを含むという記述を直す | AC-13・AC-37 |
| `docs/dev/conventions/package_reference.md` | `internal/gitmerge` の行を足す。`internal/planmarker` の行に `DocLineKind`・`ReadTaskDoc` を足す | AC-24・AC-28 |
| `docs/dev/guides/review_system.md` | 図 1.1〜1.4、表 2.3〜2.7、節 2.1・3.1・3.3・3.4・3.6、4 章 | AC-35・AC-37 |
| `CLAUDE.md` | 「Claude Commands」（タスク文書の PR でローカルの CLI レビューを走らせないことを含む）、「Tool Execution Safety」の `coderabbit review` を「使う変更ごとに」とする記述、「Go Idioms」の `internal/planmarker` の例外、「Key Design Patterns」の判定のツールの例外と `mergepr` の取り込みの例外（`internal/gitmerge` を範囲に足す） | AC-28・AC-37、決定 7・9・12・13 |
| `docs/translation_glossary.md` | 「試行」「クロスチェックの部分レビュー」「フェーズ」「軽い側」の行、新しい行「マージの前のクロスチェック」 | AC-38 |
| ADR-0013・ADR-0015・ADR-0050 | 設計の決定を足す（1.2）。ADR-0050 は、0151 の設計に任せた点（引き継ぎで止まる位置と単独の起動の置き場所）も決める | 決定 2・4〜8・10〜13 |
| ADR-0042・ADR-0047 | 要件定義の PR で更新済み。本書の決定と食い違わないことだけを確かめる | AC-34 |

既存のテストへの影響は 3.11 にまとめる。

### 2.3. データフロー

マージの前のクロスチェックの 1 回の流れを示す。実線の矢印は呼び出しか操作、点線の矢印はその戻り値か出力を表す。

```mermaid
sequenceDiagram
    participant R as /runpr
    participant D as decide
    participant G as fixprguard
    participant W as クロスチェックのワーカー
    participant GH as リモート

    R->>D: merge-gate LAST_REVIEWED HEAD PLAN SIDE
    D-->>R: REVIEW START n form と対象の一覧
    R->>G: review-begin
    G-->>R: 基準値と HEAD
    R->>W: 対象の差分と箇所（Entry 5）
    W-->>R: 指摘（信頼しない出力）
    R->>R: トリアージ
    R->>G: review-check
    G-->>R: 一致
    R->>R: 修正のコミットと記録のコミット
    R->>G: review-push
    G->>GH: HEAD の OID を push
    R->>R: MERGE_GATE_DONE を立て、手順 3 の初めへ
```

`review-check` は、手順が定める git の起動（ビルドの確かめ、README の同期の確かめ、ステージ、コミット）のたびに呼ぶ。図はその 1 回を示す。

## 3. コンポーネント設計 (Component Design)

### 3.1. CLI の共有の手順（F-002、AC-05〜AC-07・AC-36）

#### 3.1.1. 呼び出し元

呼び出し元は次の 2 つにする（AC-36）。

| 呼び出し元 | 範囲 | RECORD | CROSS_CHECK |
|---|---|---|---|
| `runplan.md` の手順 7.7（最後のフェーズグループ）と、「Before the PR」の新しい B1（安全網） | ブランチ全体 | 手順 7.7 は `return`、B1 は `commit` | 手順 7.7 だけ渡す |
| `runpr.md` の手順 1（単独の変更） | ブランチ全体 | 渡さない（`commit` と同じ） | 渡さない |

なくなる呼び出しは、Part B の手順 1（タスク文書の PR。AC-09）と手順 2.5、今の B1（`not run` を拾い直すブランチの見直し）、`runpr.md` の手順 4 の戻し、`fixpr.md` の Phase 4.5、クロスチェックの共有の手順の「The standalone path」と「The merge check」である。GUARD と ROOT は Phase 4.5 だけが渡すので、入力から消す（AC-36）。`.claude/commands/_lib/triage-pattern.md:7` の、同じ尺度で指摘を分ける手順の一覧は、次のとおりに直す。`fixpr.md` の Phase 2、CLI の共有の手順（`runplan.md` の手順 7.7 と B1、`runpr.md` の手順 1）、クロスチェックの共有の手順の「The standalone path」「The merge check」「Entry 5: merge gate」（CLI の共有の手順の「Triage rules」を通して使う）である。タスク文書の PR のトリアージは「The standalone path」のものなので、この一覧に含まれる。

#### 3.1.2. 試行（AC-05・AC-06）

手順 6「Attempts」を、1 回の試行に変える。

-   **回数:** 1 回の呼び出しで、CodeRabbit CLI を 1 回だけ実行する。トリアージで直したときも、クロスチェックの指摘だけを直したときも、2 回目を実行しない（AC-05）。
-   **失敗:** rate limit を含め、CLI が失敗したときは待たず、呼び直さない。試行の結果は `none` になり、範囲を `Local CLI review: not run <START12>..<END12> (coderabbit: <kind>)` で記録して、呼び出し元の次の手順に進む（AC-06）。今の形と同じ行である（`.claude/commands/_lib/local-cli-review.md:186-200`）。
-   **Terms:** HEAD1 は試行の HEAD、HEAD3 は最後の修正のコミットの後の HEAD とする。HEAD2 はなくなる。見た範囲は BASE..HEAD1（試行が `coderabbit` のとき）、未レビューの範囲は BASE..HEAD1（試行が `none` のとき）と HEAD1..HEAD3（修正があるとき）である。

#### 3.1.3. 記録の行（決定 4）

修正の範囲の行を、次の形に定める。

| 書く手順 | 形 | 意味 |
|---|---|---|
| CLI の共有の手順 | `Local CLI review: not run <HEAD1_12>..<HEAD3_12> (fixes after the attempt)` | 試行の後のトリアージの修正 |
| クロスチェックの共有の手順の「The standalone path」と「The merge check」 | `Cross-check fixes: <S12>..<E12>` | 単独の部分レビュー（タスク文書の PR の部分レビュー、救済、`/crosscheck` を含む）と merge check の修正 |
| 同上、「Entry 5: merge gate」 | `Merge gate fixes: <S12>..<E12>` | マージの前のクロスチェックの修正 |

-   S は最初の修正の前の HEAD、E は最後の修正の後の HEAD である。「The standalone path」の S は RANGE の END（ワーカーが見た HEAD）、「The merge check」の S はその手順 4 を始めたときの HEAD である。S を誤ると、Entry 3 の 2 回目の判定が `MISSING` になって止まる。止まったときの扱いは今の Entry 3 の止まり方と同じで、本タスクは変えない。なお、タスク文書のブランチを直すために、単独の変更として `/runpr` で PR を作ってはならない（単独の変更ではローカルの CLI レビューが走り、AC-09 に反する）。`Merge gate fixes:` の行の S は、同じ記録のコミットにあるクロスチェックの記録の END（ワーカーが見た HEAD）と同じでなければならない（3.7.3）。
-   `Cross-check fixes:` と `Merge gate fixes:` の行は、クロスチェックの共有の手順の「Record lines」に定める。CLI の記録の行ではないので、CLI の共有の手順の「Reading the record lines」も `unreviewed` モードも読まない。クロスチェックの共有の手順の「Reading the record lines」は、この 2 つの行と merge-gate の印（3.5.5）を、記録の行ではない行として分類する。PR の説明のクロスチェックの節（Part B の手順 3）の `<details>` の生の行は、今は `Cross-check` で始まる行をすべて写す書き方なので、写す行を「Reading the record lines」が記録とする行に限ると書き直す。修正の範囲の行は、今の範囲の行と同じく写さない（3.3）。接頭辞は、ほかの記録の行の接頭辞と重ならない（3.11 の `TestRecordLinePrefixesDistinct`）。
-   **タスク文書の PR のブランチ:** CLI の共有の手順を呼ばず、クロスチェックの修正は新しい接頭辞の行で書くので、`Local CLI reviewed:` と `Local CLI review: not run` の行は、PR を開くまでにも開いた後にもできない（AC-09）。
-   どれも、修正のコミット自身には書けない（自分の SHA を書けない）。今の HEAD2..HEAD3 の行と同じく、記録のコミットか、RECORD が `return` のときは SUMMARY に書く。
-   試行の開始の行（`Local CLI review: attempt started`。3.2.1）も、CLI の共有の手順の手順 7 の表に定める。CLI の「Reading the record lines」は、この行を未レビューの範囲の行とも指摘の行とも読まない、試行があったことだけを示す行とする。
-   今の `(after the second attempt, reviewed by coderabbit)` の行は、もう書かない。読む側は今と同じく読む（要件書 4.4）。
-   修正の範囲の行を読む手順と判定のツールは、行を決まった形とバイトで比べる。形の違う行は、どの読み手にも当たらない。

#### 3.1.4. 未レビューの一覧（AC-07）

計画の PR と単独の変更の PR の説明の未レビューの一覧は、今と同じく `unreviewed` モードで作る（Part B の手順 3。`.claude/commands/_lib/task-pr-handoff.md:398`）。`unreviewed` モードは `Local CLI reviewed:` の行だけを読み、クロスチェックの記録で除かない。トリアージの修正のコミットは、`Local CLI reviewed:` の範囲の外にあるので、一覧に載る。タスク文書の PR の説明は、この一覧を持たない（3.3）。

### 3.2. `/runplan`（F-001・F-003、AC-01〜AC-04・AC-08、決定 1・11、H-01）

#### 3.2.1. 最後のフェーズグループの CLI

-   **手順 4:** 「The last phase group before the PR」の判断は今のまま残す（`.claude/commands/runplan.md:65`）。判断の結果は、クロスチェックの部分レビューを走らせるかと、CLI を呼ぶかの両方に使う。
-   **手順 7.7:** 最後のフェーズグループのときだけ、CLI を呼ぶかを決める。ほかのフェーズグループでは CLI もクロスチェックも呼ばず、`Local CLI reviewed:` と `Local CLI review: not run` の行を書かない（AC-01）。最後のフェーズグループでは、判定のツールの `cli-attempts` モード（3.7.2）で、ブランチに試行の記録があるかを確かめる。
    -   `NONE` のとき: 試行の開始の行を書いた空のコミットを作ってから、CLI の共有の手順を、BASE = `$(git merge-base origin/main HEAD)`、SCOPE = branch、RECORD = `return`、CROSS_CHECK あり（今と同じ）で呼ぶ（AC-02）。
    -   `SOME` のとき: CLI を呼ばない。クロスチェックだけを、クロスチェックの共有の手順の新しい節「Launch alone」で走らせる（3.5.3）。
    -   終了コード 3（ビルドの失敗）: 止まる（`.claude/commands/_lib/decide-tool.md` の「A build failure」）。
    -   ほかの失敗、または出力が `NONE`・`SOME` でないとき: CLI を呼ばず、「Launch alone」で走らせ、手順 8 の要約に判定の失敗を書く。CLI を呼ぶと、試行の記録がすでにあるとき 要件書 4.1 の上限を破る。呼ばない場合でも、チェックポイントの安全網（3.2.2）でもう一度確かめる。
-   **試行の開始の行:** `Local CLI review: attempt started` の 1 行だけの決まった行である。`cli-attempts` で呼ぶかを決めて CLI を呼ぶとき（手順 7.7 と B1）は、CLI を起動する前に、この行をメッセージに持つ空のコミットを作る。CLI を起動した後、試行の結果を書く記録のコミットの前に中断しても、再開したときの `cli-attempts` は `SOME` を返すので、CLI をもう一度起動しない（要件書 4.1）。中断で失われた試行の結果は書き直さず、その範囲はマージの前のクロスチェックが見る（決定 1）。空のコミットは、今と同じく `coverage` で「見た」とされ、CLI の見る差分も変えない。
-   **実装の記録を書けないハーネス:** 手順 4 の「No implementation record after a checkpoint mark」（`.claude/commands/runplan.md:66`）は、チェックポイントの印の後のどのグループも最後として扱う。CLI は `cli-attempts` が `NONE` のときだけ呼ぶので、2 つ目以降の「最後」では呼ばない。
-   **手順 7.8:** 実装の記録のコミットには、手順 7.7 が返した記録の行を今と同じく書く。今の「Every attempt of step 7.7 leaves ... so this commit is always made」（`.claude/commands/runplan.md:289`）は、「実装の記録か記録の行があるとき作る」に直す。どちらもないときは、空のコミットを作らない。

#### 3.2.2. チェックポイントの安全網（B1、決定 11）

「Before the PR」の B1 を、「ブランチの見直し」から「CLI の安全網」に替える。

-   `cli-attempts` が `NONE` のときだけ、試行の開始の行のコミット（3.2.1）を作ってから、BASE = マージベース、SCOPE = branch、RECORD = `commit` で CLI の共有の手順を 1 回呼ぶ。CROSS_CHECK は渡さない（クロスチェックは手順 5a の入口 3 が扱う）。
-   `SOME` のときは呼ばない。`not run` の行があっても、呼び直さない（AC-08）。ツールの終了コード 3 では止まり、ほかの失敗では呼ばずに要約に書く。
-   今の B1 の「ブランチ全体の見直し」は走らない（AC-08）。新しい B1 は、試行の記録が 1 つもないときだけ呼ぶので、要件書 4.1 の上限を守る。AC-08 の「B1 は走らない」との関係は、付録 A に記す。
-   B1 が修正のコミットを作ったときは、今と同じく、グリーンゲート、diff の記録の確かめ直し、一時的なスクリプトの記録の確かめを、手順 5a でもう一度行う。
-   「Before the PR」の冒頭の「Part B step 2.5 checks CLI coverage of the resulting branch」の文は消す。
-   B3 の、走らせ直すと B1 が `not run` の行のあるブランチをもう一度見るという記述（`.claude/commands/runplan.md:343-345`）を、試行の記録があれば B1 は呼ばない形に直す。
-   手順 4.5 の、`${PHASE_START}` を手順 7.7 の BASE に渡すという記述（`.claude/commands/runplan.md:74`）を、手順 7.7 の BASE はマージベースとする形に直す（3.2.1）。
-   手順 5a の、Part B の手順 1 の README の同期と手順 2.5 の修正を指す記述（`.claude/commands/runplan.md:120`、`:131`）を、同期が Part B の手順 1.5 の後へ移り、手順 2.5 がなくなった形に直す（3.3）。

#### 3.2.3. 変えないもの（AC-04）

手順 7（コードのレビュー）と手順 7.5（テストのレビュー）は、手順 7.7 を指す記述だけを変える。

### 3.3. Part B（F-002・F-003、AC-07〜AC-09、決定 13・14）

Part B は、タスク文書の PR と計画の PR を開く共有の手順である。どちらの PR でも、Part B は CLI を呼ばなくなる。計画の PR の CLI は、`/runplan` が Part B より前に呼ぶ（3.2）。

-   **入力 LOCAL_REVIEW を消す。** 今は、タスク文書のコマンドが `run`、`/runplan` が `done` を渡す（`.claude/commands/_lib/task-pr-handoff.md:38-39`、`.claude/commands/runplan.md:133`）。どちらの値でも Part B が CLI を呼ばなくなるので、入力は意味を持たない。
-   **手順 1:** CLI を呼ばない（AC-09）。README の同期は、手順 1.5 の後に 1 回だけ行う（下の「README の同期の位置」）。
-   **手順 1.5（タスク文書の PR の部分レビュー）:** チェックポイントの入口（Entry 3）を、今と同じく CROSS_CHECK で走らせる（決定 13）。
    -   PR を開く前の初めての実行では、ブランチにクロスチェックの記録がないので、有効かの判定は `MISSING <merge-base>` を返す（`.claude/commands/_lib/cross-check-review.md` の「The validity decision」の「With no cross-check record, START is the merge-base」）。Entry 3 は救済として、「The standalone path」を PR の種類の役割で走らせる。
    -   「The standalone path」は、ワーカーの指摘だけを CLI の共有の手順の「Triage rules」でトリアージし、修正する（ADR-0050 の「却下には根拠を確かめる」は、この規則に含まれる）。修正があれば、`Cross-check fixes:` の行（3.1.3）を記録のコミットに書く。
    -   Entry 3 の 2 回目の判定は、規則 2 でその修正を同じ実行の修正と読む（3.5.4）。記録が有効になり、Entry 3 はチェックポイントの印を残す。`not run` の記録（`no-target` を含む）のときも、今の救済と同じく記録のコミットを作って進む。
    -   **README の同期の位置:** README の同期を、手順 1 から手順 1.5 の後へ移し、`REMEDY`（Entry 3 が救済を走らせたかを示す値）によらず 1 回だけ行う。
        -   手順 1 で同期すると、タスク文書の PR はいつも救済を走らせて `REMEDY` が `done` になるので、同期が 2 回走る。
        -   Antigravity で同期が `stopped` になると、引き継ぎの印のないまま止まり、Part A の手順 3 が走らせ直しを拒む。手順 1.5 の後に置けば、引き継ぎは同期より前に止まり（今と同じ順）、救済の修正が `README.md` を変えても同期が拾う。
        -   `/runplan`（CHECKPOINT が `done`）では、同期の位置が手順 1 から手順 1.5 の後へ移るだけで、間に何も走らないので結果は変わらない。
        -   同期のコミットはチェックポイントの印より後の、`README.en.md` だけを変えるコミットであり、記録を無効にしない（有効かの判定の規則 1）。
-   **引き継ぎ:** PR の種類の役割の行の `Launch` が `none` のハーネス（重い側の Antigravity）では、Entry 3 は今の規則どおり、救済を走らせずに引き継ぎで止まる。止まる位置は、Part B の手順 1 から手順 1.5 に移る。止まるのは README の同期より前である（今と同じ順）。
    -   走らせ直したコマンドは、「Continuing after the handoff」の条件を確かめてから、Part B の手順 1 から書かれたとおりに進む。手順 1.5 の判定は、`/crosscheck` の記録で `VALID` になる。`/crosscheck` の修正は `Cross-check fixes:` の行で記録され、規則 2 が読む。
    -   「Continuing after the handoff」の「Part B の手順 1 でローカルの CLI レビューを飛ばす」の記述と、その理由（CLI が止まる前に走り、`/crosscheck` の CLI が修正を見た）は消す（AC-37）。
-   **手順 2.5 を消す。** ローカルの CLI が見ていないコミットのレビュー（`.claude/commands/_lib/task-pr-handoff.md:280`）は走らない（AC-08）。手順 2.6（push の直前のクロスチェックの記録の確かめ直し）は残す。手順 2.6 の救済が修正したときも、`Cross-check fixes:` の行で記録する。
-   **手順 3（PR の説明）:** 手順 3 を使うのは、タスク文書のコマンド、`/runplan`、`runpr.md` の手順 4 の戻し（`.claude/commands/runpr.md:1463-1466`）である（単独の変更の `/runpr` は自分で説明を書く。3.6.5）。PR の種類で書くことを分ける。分ける値は、入力 CROSS_CHECK の COMMAND（呼び出し元が宣言する値）である。戻しは CROSS_CHECK を渡さないので、戻しの手順が COMMAND `mkreq` を宣言して手順 3 を使う（3.6.5）。COMMAND のない呼び出しは、手順の誤りとして止まる。
    -   `<details>` のクロスチェックの行は、「Reading the record lines」が記録とする行だけを写す（3.1.3）。
    -   COMMAND が `runplan` のとき（計画の PR）: 今と同じく、`unreviewed` モードで未レビューの一覧を作る（3.1.4、AC-07）。
    -   COMMAND がそれ以外のとき（タスク文書の PR）: 未レビューの一覧の代わりに、タスク文書の PR ではローカルの CLI レビューを走らせないことを述べる。続けて、判定のツールの `cross-check-fixes` モード（3.7.8）が返すコミットを、PR を開く前のクロスチェックの指摘を直したコミットとして挙げる（AC-07、決定 14）。この一覧は修正の一覧であり、どのレビューが見たかの判定ではない。どのコミットをどのレビューも見ていないと書くかは、判定のツールの `coverage` モード（3.7.1）に `LAST_REVIEWED` を `none`、HEAD を手順 2.6 が返した `<D>`、PLAN を空の値、SIDE を PR の種類の行の側として渡した結果で決める。`coverage` の `<n>` 行に載る一覧のコミットだけを、どのレビューも見ていないコミットとして挙げる（引き継ぎの後に部分レビューを走らせ直して、前の修正がその記録の範囲に入ったときは、`coverage` は `ALL` を返すか、その修正を `<n>` 行に載せない）。`coverage` が失敗したときは、挙げ漏らさない側に倒し、一覧のすべてをどのレビューも見ていないものとして挙げる。あわせて、チェックポイントの印の後のコミット（CHECKS の直し、README の同期、手順 2.6 の確かめ直しの直し）は、`coverage` が失敗したときはすべてを、成功したときはその `<n>` 行に載るものを、マージの前のクロスチェックまでどのレビューも見ないと 1 文で述べる。`<HEAD>` は、`unreviewed` と同じく手順 2.6 が返した `<D>` とする。
    -   `cross-check-fixes` が終了コード 3（ビルドの失敗）で終わったときは、今の `unreviewed` と同じく、push せず PR を作らずに止まる。ほかの失敗や読めない出力のときは、今の `unreviewed` と同じく、PR のすべてのコミットを挙げる（挙げ漏らさない側に倒す）。
-   **CLI の回数:** タスク文書の PR を開くまでに 0 回である。引き継ぎの後に走らせ直したときも 0 回である（AC-09）。
-   **CLI を前提にした残りの記述:** 次も、Part B が CLI を呼ばない形に直す（AC-36・AC-37）。冒頭の「The local review is the local CLI review」（`.claude/commands/_lib/task-pr-handoff.md:16`）、「Authorization」の `coderabbit review` の文（同 `:82`）、入力 CROSS_CHECK の「(Part B steps 1, 1.5, and 2.6)」（同 `:52-53`。手順 1 を外す）、入力 CHECKPOINT の説明（同 `:65-68`。タスク文書の PR では Entry 3 が部分レビューも走らせる）。

### 3.4. `/fixpr`（F-005、AC-13・AC-14）

-   Phase 4.5（`.claude/commands/fixpr.md:1096-1189`）を消す。ラウンドの修正のコミットに CLI を呼ばない（AC-13）。
-   Phase 4（`.claude/commands/fixpr.md:1011`）は、Phase 4.5 を指す記述だけを変える（AC-14）。ラウンドの push は、今と同じくガードツールの `push` が行う。
-   Phase 4.5 を指すほかの記述（`runpr.md:570` の「It reviews the fix locally itself (Phase 4.5)」など）は、マージの前のクロスチェックが見るという記述に直す。

### 3.5. クロスチェックの共有の手順（F-004・F-006・F-007）

#### 3.5.1. PR の種類（決定 6、AC-17・AC-40）

「The PR kind」の表に 1 行を足す。

| COMMAND | SIDE | Role | KIND |
|---|---|---|---|
| `standalone` | `light` | `cross-check-light` | `standalone` |

-   **KIND `standalone`:** 基準 2（先行文書との照合）の先行文書を、変更が参照する ADR とタスク文書とする。前のタスク文書を持たない形である（申し送り H-02 の候補）。
-   **`/runpr` の求め方:** 手順 2 の種類から、次の表で COMMAND を決める。手順 2 は、計画の PR・タスク文書の PR・単独の変更のどれかに必ず分けるか、止まる（`.claude/commands/runpr.md:330-343`）。表にない COMMAND は、今の「The PR kind」の規則どおり手順の誤りとして止まる。

| `/runpr` の手順 2 の種類 | COMMAND |
|---|---|
| 計画の PR（簡易な進め方の実装の PR を含む） | `runplan` |
| タスク文書の PR で、`01_requirements.md` を足すもの（3 文書の PR を含む） | `mkreq` |
| タスク文書の PR で、`02_architecture.md` を足し、`01_requirements.md` を足さないもの | `mkarch` |
| タスク文書の PR で、`03_implementation_plan.md` を足し、`01`・`02` を足さないもの | `mkplan` |
| タスク文書の PR で、どの文書も足さないもの | 変える文書で上の 3 行と同じ順に決める（`01` を変えれば `mkreq`、`02` を変えれば `mkarch`、それ以外は `mkplan`） |
| 単独の変更 | `standalone` |

-   **TASK_DIR:** 計画の PR では、手順 2 が PR の URL の行で見つけた計画書のディレクトリとする（COMMAND は `runplan` のまま）。タスク文書の PR では、PR が変えるタスク文書のディレクトリとする。タスク文書の PR が 2 つ以上のタスクのディレクトリの文書を変えるときは、どのタスクの PR か分からないので、TASK_DIR を渡さず、SIDE を `heavy` とし、COMMAND は `mkreq` とする（AC-40 の「求められないときは重い側」。止まらない）。単独の変更では渡さない。
-   **足す文書を先に見る理由:** 決定 6 のとおり、PR を開いたコマンドの側に合わせ、`/mkplan` の PR が設計書や要件定義書の字句を直しただけで重い側にならないようにする。
-   **判定のツールに渡す側:** COMMAND の行の SIDE を、`coverage` と `merge-gate` に渡す（3.7.1）。表は、PR が足すか変える文書のパスから機械的に決まり、手順 2 の種類が読めなければ `/runpr` は止まるので、ツールが差分から側を読み直すことはしない。
-   この表と求め方は、エスカレーションの基準 4 の関門の一覧に入る（AC-31）。

#### 3.5.2. 新しい入口「Entry 5: merge gate」（F-006）

`/runpr` が呼ぶ入口を足す。

-   **入力:** COMMAND（3.5.1）、TASK_DIR（あれば）、判定のツールの `merge-gate` モードの出力（3.7.3）、GUARD（ガードツールの `review-check` の呼び出し）、ROOT。SELF_REJECTED は空である。
-   **役割:** COMMAND の行の役割で走らせる（AC-17）。重い側の役割を起動できないハーネスでは、`agent-cannot-call` として `not run` を記録する（3.6.7）。
-   **範囲と対象:**
    -   `REVIEW <START> <n> range` のときは、RANGE = `<START>..HEAD` とし、今の単独の部分レビューと同じく 1 つの差分を渡す。
    -   `REVIEW <START> <n> commits` のときは、ワーカーに、`commit` の行のコミットごとの差分（`git show <id>`）と、問う merge commit の箇所を渡す。`resolution` は「The merge check」の手順 1 と同じく `git show --remerge-diff` の箇所（属性の読み方は 3.5.3）、`reference` は `merge-reference` モードの箇所（3.7.6）である。`git diff <START>..HEAD` は渡さない（START がマージベースなので、すでに見た PR のコミットが混ざるため。AC-16）。
    -   `WHOLE <merge-base> <n>` のときは、RANGE = `<merge-base>..HEAD` とし、PR の全体を 1 つの差分で見る。あわせて、出力の `resolution`・`reference` の行の merge commit の箇所を、上と同じく渡す（3.7.3）。`reference` の箇所の合計が上限を超えて `WHOLE` になったときは、箇所の代わりに、その merge commit の `main` の側で変わった文書の一覧（`merge-reference` の `CHANGED`）を渡す。
-   **基準とプロンプト:** 「Scope criteria」と「The prompt」に次を足す。この 2 つの節はエスカレーションの基準 4 の関門の一覧に入る（AC-31）。
    -   `resolution` と `reference` の箇所は、基準 1〜4 のほかに、それぞれ「The merge check」の役割の文（どちらの側の意図も失われず、両側の文書とコードに食い違わないこと／`main` が持ち込んだ ADR・タスク文書・コマンドの定義と食い違わないこと）で見る。指摘の基準は `resolution`・`main-reference` とする。
    -   `resolution`・`reference` の箇所があるときは、それを範囲に入れた箇所とする。したがって、そのときは `no-target` にならない（「The merge check」に `no-target` がないのと同じ）。
    -   コミットごとの差分を渡すときは、差分のファイルの一覧と、各コミットの ID をプロンプトに書く。
-   **記録の範囲:** 記録の行の `<START12>..<END12>` は、ツールが出力した記録の START（3.7.3）から、ワーカーが見た HEAD までとする。この範囲は `origin/main` のコミットを含まない（決定 8）。
-   **流れ:** 「The standalone path」の手順 1・2・4 と同じ（起動、収集、トリアージ、修正、記録のコミット）。違いは次のとおりである。
    -   手順が定める git の起動（ビルドの確かめ、README の同期の確かめ、ステージ、コミット）の前に、GUARD を走らせる。GUARD が 0 以外で終われば、git を起動せず、止まる（AC-19）。
    -   修正の範囲の行は `Merge gate fixes:` とし、記録のコミットに merge-gate の印を書く（3.5.5）。
    -   起動できないハーネスや、ワーカーが走れないときも、`not run` の記録のコミットを作る（AC-21・AC-32）。
    -   push はしない。呼び出し元の `/runpr` が、ガードツールの `review-push` で行う（3.6.3）。
-   **トリアージ:** 今の単独の部分レビューと同じ規則（CLI の共有の手順の「Triage rules」）で行う（AC-18）。修正に CLI を呼ばない。
-   **時間の上限:** 今の単独の部分レビューと同じ 30 分である（要件書 4.1）。対象の量は、3.7.3 の上限で抑える。

#### 3.5.3. 「Launch alone」、「The standalone path」、「The merge check」（F-004、AC-11）

-   **新しい節「Launch alone」:** CLI と並べずにクロスチェックだけを走らせる経路である。`/runplan` の手順 7.7 で `cli-attempts` が `SOME` のときに使う（3.2.1）。入口 1 の手順 1〜2（PR の種類の表と有効かの判定）を行い、`VALID` と `MERGE` なら何もしない（入口 1 と同じく、確かめていない merge commit は手順 5a のチェックポイントの入口の merge check に任せる）。`MISSING <START>` なら、RANGE = `<START>..HEAD` で「The standalone path」を走らせ、記録のコミットは RECORD = `return` と同じく呼び出し元の次のコミット（手順 7.8）に任せる。
-   **「The standalone path」の手順 3:** CLI の共有の手順を呼ぶのをやめる。修正があれば、`Cross-check fixes:` の行を記録のコミットに書く（AC-11）。
-   **「The merge check」の手順 4:** 同じく CLI を呼ばない。修正があれば `Cross-check fixes:` の行を、merge check の記録のコミットに書く。
-   **冒頭の説明、入口の表、「Entry 3: checkpoint」、「The handoff stop」:** CLI の共有の手順に CROSS_CHECK を渡すのは、`/runplan` の手順 7.7 だけになる。タスク文書の PR の部分レビューは Entry 3 の救済として「The standalone path」で走り、指摘だけをトリアージすること、引き継ぎは Part B の手順 1.5 の Entry 3 で止まることを、これらの節に書く（3.3、AC-36）。今の Entry 3 の手順 3 が挙げる「Part B step 2.5 の CLI の修正と記録のコミット」は消す。
-   **CLI を前提にした残りの記述:** 「The standalone path」の「When the path stops (… or the local CLI review stops)」、Entry 3 の手順 2 と Entry 4 の救済の止まる理由の一覧の「local CLI review stopped」、入口の表の Pre-push の行の「after CHECKS and step 2.5」を消す。「Inputs and outputs」の COMMAND の行に `standalone` を足す（3.5.1）。
-   **`HANDOFF` を消す:** CLI の共有の手順に CROSS_CHECK を渡すのは軽い側の `/runplan` だけになり、軽い側の役割の行の `Launch` が `none` のハーネスはないので、入口 1 が `HANDOFF` を返す場面がなくなる。CLI の共有の手順の出力 `HANDOFF` とその扱い、Entry 2 の `HANDOFF` の文、「What the entries take and return」の `HANDOFF` の文、「The handoff stop」の表の Part B の手順 1 の行を消す（YAGNI）。入口 1 の手順 2 の表の 1 行目は、その条件（PR の種類の役割の行の `Launch` が `none`）を Entry 3・4 の救済が引くので残し、扱いを「`HANDOFF` を返す」から次に替える。Entry 3・4 は、今と同じく単独の経路を呼ぶ前に自分で引き継ぎの止まり方をとる。「Entry 5: merge gate」と、「The merge check」の手順 1 の失敗の代わりの単独の経路は、2 行目と同じく `not run agent-cannot-call` を記録する。
-   **「The merge check」の手順 1 の `main-reference`:** セッションの検索をやめ、判定のツールの `merge-reference` モード（3.7.6）の出力で、箇所と `main` の側で変わった文書の一覧を得る。ツールが失敗したときは、今の「Git failure」と同じく、「The standalone path」に回す。
-   **`git show --remerge-diff` の設定:** 解決の箇所の差分を作る `git show --remerge-diff`（「The merge check」の手順 1 と、「Entry 5: merge gate」の `resolution`）には、判定のツールの merge の計算（3.7.4）と同じ設定をすべて渡す。属性は作業ツリーの `.gitattributes` も利用者の属性のファイルも読まず、M^1 の木の属性だけを使う（`attr.tree` を M^1 にする。`core.attributesFile=/dev/null` は今のまま）。ほかに、`merge.directoryRenames=false`、`merge.renormalize=false`、`rerere.enabled=false`、名前の変更の上限を、`internal/gitmerge` と同じ値で渡す。
    -   設定をそろえる理由: `merge.directoryRenames` の既定の `conflict` では、ディレクトリの名前の変更をまたぐ解決の差分が空になる。M^2 の側が `olddir/` を `newdir/` に変え、M^1 の側が `olddir/f3.txt` を足し、`newdir/f3.txt` に置いて解決した M では、`false` の merge の計算は M の tree と違う（`resolution` になる）が、既定の設定の `git show --remerge-diff` は何も出さない（2026-12-03 に一時的なリポジトリで確かめた）。`merge.renormalize` を固定しないと、設定によって clean のコマンドが走る。
    -   `resolution` の merge commit の差分が空のときは、merge の計算と食い違ったものとして扱う。「The merge check」では、今の「Git failure」と同じく「The standalone path」に回す。「Entry 5: merge gate」では、判定のツールのほかの失敗と同じく走らせない（3.6.2）。
    -   理由: 今の呼び出しは `attr.tree` を渡さないので、Git は作業ツリーの `.gitattributes` を読む。それが `merge=union` などの組み込みの driver を選ぶと、再マージの結果と `resolution` の箇所が変わりうる。この差分は新しいマージの前のクロスチェックの入力にもなる。
    -   空の木は使わない。`binary` などの属性が merge の計算と食い違い、差分の形が tree の比較と合わなくなるためである。
    -   差分を作る前に、その merge commit が `internal/gitmerge` の拒む規則を通ることを確かめる。「The merge check」では `merge-reference` モードを `git show --remerge-diff` より先に走らせ、拒む規則に当たればツールの失敗として「The standalone path」に回す。「Entry 5: merge gate」の `resolution` の merge commit は、`merge-gate` モードがすでに拒む規則を通したものである（3.7.4）。
    -   Antigravity の手順で同じ差分を書き出す呼び出し（`.claude/commands/_lib/harness-antigravity.md:216`）も、同じ設定にする。今はこの呼び出しに `core.attributesFile=/dev/null` もない。
-   `/crosscheck` は「The standalone path」を通るので、同じく修正に CLI を呼ばない（AC-11）。

#### 3.5.4. 有効かの判定（AC-39）

-   **規則 2:** 記録のコミット H にある `Local CLI reviewed:` の行と `Local CLI review: not run` の行（今と同じく理由を問わない。`internal/decide/review_records.go:179-183`）に加え、`Cross-check fixes:` の行も、同じ実行の修正の範囲として読む。範囲の確かめは、ほかの行と同じである。`Merge gate fixes:` の行は読まない。マージの前のクロスチェックの修正は「見た」に数えない決定（AC-27）に合わせ、後の `/crosscheck` の記録がその修正を見たことにならないようにする。
-   **規則 4:** merge check の記録のコミット Q にある行のうち、`Local CLI reviewed:` の行に加え、`Cross-check fixes:` の行も受け付ける。`Local CLI review: not run` の行は、今と同じく受け付けない。
-   PR を開く前に、修正を見るためだけに部分レビューを走らせ直さない（AC-39）。

#### 3.5.5. 記録の行と入口の出力（決定 5、AC-17・AC-22）

-   **`no-target` の行:** `Cross-check review: not run <START12>..<END12> (no-target; model <model-id>; <seconds>s, tokens <tokens>)` にする。`<model-id>` は「Checking the output」を通ったモデルである。ほかの理由の `not run` の行は変えない。
-   **記録の行の表:** 「Record lines」の表の `Cross-check review: not run` の形に、理由が `no-target` のときの `; model <model-id>` の欄を足す。この欄は `no-target` の行だけが持ち、ほかの理由の行は今の形のままである。読み手は、この欄のある `no-target` の行を記録として読み、欄のない古い行も読む（3.7.4）。
-   **「What the entries take and return」:** 収集の入口が返す MODEL を、`run` のときだけでなく `no-target` のときも返すように直す。
-   **merge-gate の印:** `Cross-check review: merge-gate`。マージの前のクロスチェックの記録のコミットに、クロスチェックの記録の行と一緒に 1 行書く。判定のツールは、自身の修正を見分けるときにこの印を読む（3.7.3）。`/runpr` の要約は、PR を開く前とマージの前の記録を分けて示すときにこの印を使う（AC-22）。この印は「見た」の判定の入力になるので、エスカレーションの基準 4 の関門の一覧に入る（3.10）。
-   **「Reading the record lines」:** `Cross-check fixes:`・`Merge gate fixes:`・merge-gate の印を、記録の行ではない行として足す。`no-target` の `not run` の行は、`model <model-id>` の欄のある形も記録の行として読む（上の「記録の行の表」）。`/runpr` の状態表示（`runpr.md` の PR を開く前の記録の表示）も、この読み方で `no-target` の行を記録として読む。merge-gate の印は、`/runpr` の要約が PR を開く前の記録とマージの前の記録を分けるときに使うことを書く（3.6.6）。
-   **走った記録:** `run` の行の形は変えない。モデルは PR の種類の役割の照合の形に合う（AC-17）。

### 3.6. `/runpr`（F-003・F-004・F-006〜F-008）

#### 3.6.1. 手順 3 の順序（決定 3）

手順 3 を、次の順にする。

1.  **実行の初めの確かめ（3.6.4）。** 実行の中で 1 回目に手順 3 に入るときだけ行う。
2.  手動の PR レビューの待ち（`mentions`・`review-state`）と `LAST_REVIEWED`（今と同じ）。
3.  スレッドの取得と `/fixpr` の繰り返し（今と同じ）。
4.  スレッドの分け方（`deferred`・除いたもの・信頼しないスレッド・`changed`・止まるもの。今と同じ）。
5.  CI の待ち（今と同じ）。
6.  **マージの前のクロスチェック**（3.6.2）。push したときは、`MERGE_GATE_DONE` を立てて手順 3 の初めに戻る（AC-20）。
7.  **エスカレーションの判定**（今の位置から移す）。COVERAGE の呼び出しに SIDE を渡す（3.7.1）。エスカレーションの基準とワーカー、推奨への写し方は変えない（AC-30）。
8.  手順 4 へ。

#### 3.6.2. マージの前のクロスチェックの条件（AC-15・AC-23）

次のすべてを満たすときに走らせる。

-   待っている手動の PR レビューがなく、`/fixpr` にまだ渡していないスレッドもない。CI を待つ間に新しいスレッドや手動の依頼が来ていないかを、`fixprguard list` と `review-state` でもう一度確かめる。来ていれば、手順 3 の初めに戻る。
-   `LAST_REVIEWED` が `none` か、`head` より前にある。
-   `MERGE_GATE_DONE` が立っていない。立っているときは走らせず、`MERGE_GATE_RESULT` も書き替えない（前の結果を要約に示す）。
-   `git fetch origin main` の後、ローカルの HEAD が PR の `headRefOid` と同じである。違うときは走らせず、COVERAGE は今と同じく `PARTIAL` になる。
-   判定のツールの `merge-gate` モード（3.7.3）が `REVIEW` か `WHOLE` を出力した。`SKIP` なら走らせず、その理由（`none` か `own-fixes`）を `MERGE_GATE_RESULT` に覚える。

ツールが終了コード 3（ビルドの失敗）で終わったときは止まる。ほかの失敗と、出力が 3.7.3 の表の形でないときは走らせず、`MERGE_GATE_RESULT` に判定の失敗を覚えて、エスカレーションの判定に進む。このとき COVERAGE は、`coverage` の結果によらず、範囲の全部を見ていないものとする `PARTIAL` にする（AC-23、要件書 4.3）。

#### 3.6.3. 守りと push（AC-19〜AC-21、決定 2）

1.  **基準値:** `fixprguard review-begin --protocol <N> <number>` を実行する（3.9.1）。出力の `head` が、`merge-gate` モードに渡した HEAD と違えば止まる。`review-begin` が止まったとき、またはこの確かめに通らないときは、`/runpr` を止めて報告し、マージしない。
2.  **部分レビュー:** クロスチェックの共有の手順の「Entry 5: merge gate」を、GUARD = `fixprguard review-check --protocol <N> --baseline <token>` で走らせる。
3.  **push:** 記録のコミットができたら（`not run` のときも）、`fixprguard review-push --protocol <N> --baseline <token>` で push する。止まったら、`/runpr` を止めて報告し、マージしない。報告は、ガイドの止まったときの対処（3.10）を示す。
4.  **戻り:** push したら `MERGE_GATE_DONE` を立て、`MERGE_GATE_RESULT` に結果（`run`・`not run <理由>` と範囲）を覚えて、手順 3 の初めに戻る。新しい head の CI を待ち、スレッドを今と同じく扱う（AC-20）。

`<N>` は、ガードツールの新しいプロトコル番号である。

**Authorization の変更。** `runpr.md` の「Authorization」は、今は `git push` を手順の全体に許す（`.claude/commands/runpr.md:95-97`）。これを狭め、マージの前のクロスチェックの修正のコミットと記録のコミットは、`review-begin` から `review-push` が戻るまでの間、`review-push` だけが push するようにする。`PRE_MERGE` のコミット、手順 4 の戻しのコミット、手順 3 に戻った後の `/fixpr` のラウンドは、今と同じ仕組み（`git push`、ガードツールの `push`）で push する。`review-begin` のネットワークの読み取り（GitHub の読み取りと `git ls-remote`）を、許す操作の一覧に足す。マージの前のクロスチェックのコミットを `git push` で push しないことは、文書のガード（`TestRemovedCommandLiterals`）で固定する（3.11）。

#### 3.6.4. 止まる場合（H-02）

-   **push していないコミット:** 実行の中で 1 回目に手順 3 に入るとき、`git fetch origin <head branch>` の後、ローカルのブランチがリモートの追跡ブランチの子孫で、それと異なれば止まる。前の実行が push の前に止まり、マージの前のクロスチェックのコミットが残った場合である。実行の中で手順 3 に戻るとき（`/fixpr` や `review-push` が push した後）は確かめない。そのときの HEAD は、ガードツールが push したものだからである。
    -   比べる相手は、`gh pr view` の `headRefOid` ではなく、取ってきたリモートの追跡ブランチである。`headRefOid` は push の後に遅れて変わる（`.claude/commands/runpr.md:1543` が待つのと同じ理由）。
    -   報告は、残ったコミットの一覧と、ガイドの止まったときの対処（3.10）を示す。利用者が中身を確かめるまで、コミットを捨てる操作も push もしない。
-   **リモートの head が動いた:** `review-push` が `remote` で止まる。手順 3 の止まり方と同じく報告して止まる。
-   **ローカルとリモートが分かれた:** 実行の初めの確かめで、ローカルのブランチがリモートの追跡ブランチの子孫でも祖先でもないときも止まる。報告は上と同じである。
-   **HEAD と `headRefOid` が違う（上の 3 つのどれでもない）:** マージの前のクロスチェックを走らせず、COVERAGE は `PARTIAL` である（今と同じ）。例えば、`PRE_MERGE` の push が拒まれ、`git pull --rebase` の後に手順 3 に戻ったときがこれに当たる。実行の初めではないので先の確かめは行わず、push していない記帳のコミットがあるためである。取り込んだ他者のコミットは見ていないものとして `PARTIAL` に数えられ、PR レビューが勧められうる。これは安全側である。

#### 3.6.5. 手順 1・手順 4（AC-10・AC-12）

-   **手順 1（単独の変更）:** PR を作る前のブランチ全体の CLI（今の手順 1 の 1 回）は残す（AC-10）。README の同期の後に Part B の手順 2.5 を走らせる記述（`.claude/commands/runpr.md:177-180`）は、`unreviewed` モードで未レビューの一覧を作るだけにする（AC-07）。
-   **手順 4 の戻し:** 戻しの手順 3 のローカルの CLI レビュー（`.claude/commands/runpr.md:1448`）を消す（AC-12）。戻しのコミットは、マージの前のクロスチェックが見る。戻しの手順 5 の PR の説明は、Part B の手順 3 のタスク文書の PR の形で、COMMAND `mkreq` を宣言して書く（3.3。戻した PR は要件定義書だけを持つタスク文書の PR である）。

#### 3.6.6. 要約と報告（AC-22・AC-23・AC-33）

マージの質問の要約の行を、次のように変える。

-   **kind 13（未レビュー分）:** 今の「ローカル CLI 済／未」の書き方（`.claude/commands/runpr.md:1130`）をやめ、「見た」の判定の結果を `ALL` か `PARTIAL <n>` で示し、ローカルの CLI レビューとクロスチェックの記録で判定したことを示す。クロスチェックの記録は、「Reading the record lines」が記録とする行だけを読む（`Cross-check review: merge-gate` の印と修正の範囲の行を記録として読まない。3.5.5）。記録は、PR を開く前のもの（merge-gate の印のないコミットの記録）と、マージの前のもの（印のあるコミットの記録）を分けて示す（AC-22）。
-   **マージの前のクロスチェックの行（新しい kind）:** `MERGE_GATE_RESULT` を示す。`run <範囲>`、`not run <理由> <範囲>`、条件を満たさなかったこと（`SKIP` の理由と HEAD の不一致を含む）、判定のツールが失敗して走らせなかったこと（AC-23）のどれかである。起動できないハーネスのときは、Claude Code で `/runpr` を走らせれば走ることを添える（AC-33）。
-   `/runpr` の報告にも同じことを書く（AC-23）。走ったときと `not run` のときはブランチに記録が残る。走らせなかったときの理由は、要約と報告にだけ残る。

#### 3.6.7. 起動できないハーネス（F-008、AC-32・AC-33）

OpenCode（と、重い側のときの Antigravity）では、「Entry 5: merge gate」は入口 1 の手順 2 の表（OpenCode は 2 行目、Antigravity は 1 行目。どちらも Entry 5 では `agent-cannot-call`。3.5.3）に従い、ワーカーを起動せず `not run agent-cannot-call` を記録する。記録のコミットは、守りの下で push する（3.6.3）。止まらずに進む（AC-32）。

### 3.7. 判定のツール（F-006・F-007、決定 4〜8・10・12）

新しいモードと変えるモードは、次の使い方とする。入力と git の扱い（`internal/decide/review_records.go:59-75`）は、3.7.4 の merge の計算を除いて今と同じである。

```text
decide review-records coverage <LAST_REVIEWED> <HEAD> [<PLAN> [<SIDE>]]
decide review-records merge-gate <LAST_REVIEWED> <HEAD> <PLAN> <SIDE>
decide review-records merge-reference <MERGE> <HEAD>
decide review-records cli-attempts <HEAD>
decide review-records cross-check-fixes <HEAD>
decide review-records cross-check <ENTRY> <HEAD> <PLAN> [<SIDE>]     # 規則 2・4 と no-target の行の解析だけ変える
```

PLAN は、今と同じく空の値を PLAN なしと読む。`merge-gate` は 4 つの引数を必ずとり、計画の PR でないときは PLAN に空の値を渡す。

**記録の行の解析は 1 つにする。** `no-target` の行（モデルのある形とない形）と修正の範囲の行（`Cross-check fixes:`・`Merge gate fixes:` を含む）は、今の解析の関数（`parseCrossCheckRecord`・`parseLocalNotRunLine`。`internal/decide/review_records.go:1805-1846`）を変えて読み、`coverage`・`merge-gate`・`cross-check`・`review-range` のどのモードも同じ関数を使う。今の `notRunTail` は `)` か `; <cost>)` しか受けない（同 `:1784-1789`）ので、変えなければ新しい `no-target` の行はどのモードでも無視される。

#### 3.7.1. `coverage`（AC-24〜AC-30・AC-40）

-   **SIDE:** `heavy` か `light`。渡さないときは `heavy` とする（AC-40）。`cross-check` モードで SIDE を渡さないときの `light`（`internal/decide/review_records.go:104-111`）とは逆である。`cross-check` モードの既定は、今の呼び出し元のために変えない。この違いは冒頭の注釈に書く。
-   **判定するコミット:** 今と同じく `LAST_REVIEWED..HEAD` のうち `origin/main` が届かないもの。ただし、問わない merge commit（3.7.4）は判定するコミットから外す。
-   **見たとするコミット（AC-24）:** 判定するコミットのうち、次のどれかである。
    1.  空のコミット、計画書のチェックボックスだけのコミット（今と同じ）。
    2.  記帳のコミット（3.7.5）。
    3.  数える `Local CLI reviewed:` の行の範囲の中のコミット。範囲の始まりは、広げた START の確かめ（`internal/decide/review_records.go:139-144`）で確かめる（AC-28 の「取り込む前に書いた記録」）。
    4.  数えるクロスチェックの記録の範囲の中のコミット（3.7.4）。
    -   3 と 4 の範囲の中の merge commit も「見た」とする（`unreviewed` モードと同じ。`internal/decide/review_records.go:89-95`）。記録が merge commit より後に書かれていれば、その範囲は merge commit を含みうる（AC-28 の「見た後」）。
-   **見ないとするもの:** 修正の範囲の行（`Cross-check fixes:`・`Merge gate fixes:` を含む）と、ほかの `not run` の行は数えない（AC-25・AC-27）。マージの前のクロスチェック自身の修正のコミットは、どの数える記録の範囲にも入らない限り見ていない（AC-27）。
-   **出力:** 今と同じく `ALL` か `PARTIAL <n>` と、その後の `<n>` 行である。

#### 3.7.2. `cli-attempts`（決定 1・11）

-   **出力:** `origin/main..HEAD` のコミットのメッセージに、試行の記録（記録の行の形どおりの `Local CLI reviewed:` の行、括弧の中が `coderabbit: ` で始まる `Local CLI review: not run` の行、または試行の開始の行（3.2.1））が 1 つでもあれば `SOME`、なければ `NONE`。範囲の確かめは行わない（行があることだけを問う）。修正の範囲の行は数えない。
-   **失敗:** `FAIL` と、標準エラーの診断を出して終了コード 1 で終わる。呼び出し元の扱いは 3.2 のとおりである。

#### 3.7.3. `merge-gate`（AC-15・AC-16・AC-27）

`coverage` と同じ判定の関数で「見た」と分からないコミット（判定するコミットのうち、問う merge commit を含む）を求め、次のどれかを出力する。

| 出力 | 意味 |
|---|---|
| `SKIP none` | 見たと分からないコミットがない |
| `SKIP own-fixes` | 見たと分からないコミットが、すべてマージの前のクロスチェック自身の修正である（AC-15） |
| `REVIEW <START> <n> <form>` と `<n>` 行 | 見る対象。START は記録の START（40 桁）。form は、START から HEAD までに merge commit がなければ `range`、あれば `commits` である（問わない merge commit だけのときも `commits`） |
| `WHOLE <merge-base> <n>` と `<n>` 行 | PR の全体を見る（AC-16）。行は `resolution` と `reference` だけである |
| `FAIL`（終了コード 1） | 失敗。呼び出し元は走らせない（AC-23） |

-   **自身の修正:** `Merge gate fixes:` の行のうち、次のすべてを満たすものの範囲の中のコミットである。
    -   行が、merge-gate の印のある記録のコミット H にある。
    -   行の S が、H にあるクロスチェックの `run` の記録の END と同じである（`not run` の記録には指摘がなく、修正もない）。
    -   行の範囲が、数える記録の行と同じ確かめ（広げた START の確かめ）に通る。
-   **見る対象の一覧（`REVIEW` の行）:**
    -   `commit <id>`: 見たと分からないコミットのうち最も古いもの（`git rev-list --reverse --topo-order` の順）から HEAD までの、親が 1 つのコミットで、`origin/main` が届かないもの。見たと分かっているものと、前のマージの前のクロスチェック自身の修正も、最も古い見ていないコミットより後なら含む（AC-16）。記録の範囲にそれらが入るので、ワーカーに見せずに範囲だけに入れることを避けるためである（AC-27）。
    -   `resolution <id>`: 記録の範囲（下の「記録の START」）の問う merge commit のうち、tree が merge の計算と違うもの。
    -   `reference <id>`: 記録の範囲（下の「記録の START」）の問う merge commit のうち、`main-reference` の箇所があるもの。1 つの merge commit が両方に当たれば、2 行出す。
    -   問わない merge commit は出さない。
-   **記録の START:** 最も古い見ていないコミットの第 1 親とする。そこから HEAD までに merge commit があるときは、今のマージベースとし、form を `commits` にする（決定 8）。呼び出し元は form だけで渡し方を決め、一覧に merge commit の行があるかで推さない。このとき、`commit` の行は、`LAST_REVIEWED` によらず数える記録の範囲に入らない最も古いコミットから始める。`resolution`・`reference` の行も、この START から HEAD までの問う merge commit をすべて出す（`LAST_REVIEWED` で下限を切らない）。記録の範囲に入るコミットは、どれもワーカーが見たものか、別の数える記録で見たものにするためである（`LAST_REVIEWED` より前のコミットは、数える記録がなければ見たと言えない）。記録の範囲に入る merge commit も、解決と参照の行を渡さずに「見た」と数えないためである。
-   **`WHOLE` になる場合:** 見たと分からないコミットに確かめられない merge commit があるとき、または記録の START から HEAD までに確かめられない merge commit があるとき（記録の範囲に入り `coverage` が見たと数えるものも含む）、または `commit` の行が 50 を超えるか、`reference` の箇所の合計が 200 を超えるとき。上限は、ワーカーに渡すプロンプトの量を抑えるためのもので、人に問わずに決めた値である（1.2）。`WHOLE` の差分も大きくなりうるが、見る範囲から落ちるものはない。時間切れになれば `not run timeout` を記録し、エスカレーションの判定が PR レビューを勧める。
-   **`WHOLE` の行:** `WHOLE` でも、マージベースから HEAD までの問う merge commit について、`resolution` と `reference` の行を出す（`commit` の行は出さない）。上限を超えたことで `WHOLE` になったときも出す。
    -   理由: 手で解いて PR の側の変更を消した merge の解決の過程は、最終差分には現れない。それを渡さずに merge commit を記録の範囲に入れると、ワーカーが見ていない解決を「見た」と数えることになる。
    -   確かめられない merge commit は、merge の計算ができないので `resolution` の行を出さず、最終差分だけで見る。今の部分レビューが確かめられない merge commit を PR の全体で見るのと同じ扱いであり、受け入れる。
-   **出力の順:** `commit`・`resolution`・`reference` の行は、`git rev-list --reverse --topo-order` の順に並べる。順序は呼び出し元が差分を並べるためだけに使う。

#### 3.7.4. 数える記録と、問う merge commit（AC-26・AC-28・AC-29、決定 5・7）

-   **数えるクロスチェックの記録（AC-26）:** `run` の行と、理由が `no-target` の `not run` の行で、次のすべてを満たすもの。
    -   行の形が、今の記録の形（旧称の `Fable review:` を含む）に合う。
    -   範囲が、広げた START の確かめを含む今の確かめに通る（`cross-check` モードと同じ。`internal/decide/review_records.go:145-157`）。
    -   SIDE が `heavy` のとき: `run` の行のモデルが `cross-check` の照合の形に合う。`no-target` の行は、`model <model-id>` があり、そのモデルが `cross-check` の照合の形に合う。モデルのない古い `no-target` の行は数えない。
    -   SIDE が `light` のとき: `run` の行は、どちらかの役割の照合の形に合う。`no-target` の行は、モデルの有無を問わず数える。
    -   照合の形は、`cross-check` モードと同じく `origin/main` の `_context.md` の「Harness model mapping」から読む（`internal/decide/review_records.go:1214`）。`coverage` モードは今は `_context.md` を読まない（同 `:126-138`）ので、読むように変える。表が読めないときは、モードの失敗とする（`PARTIAL`）。
    -   PR を開く前の記録とマージの前の記録を区別しない（AC-24）。
-   **merge commit の分け方（AC-28）:** 判定するコミットのうち親が 2 つ以上のものを、次のように分ける。
    -   **確かめられないもの:** `cross-check` モードの「確かめられる merge commit」（親がちょうど 2 つで、第 1 親がマージベースか PR のコミット、第 2 親が `origin/main` の届くもの。`internal/decide/review_records.go:158-161`）でないもの。または、下の merge の計算が拒まれたか失敗したもの。
    -   **問わないもの:** 確かめられる merge commit M のうち、M^1 と M^2 の merge の計算の tree が M の tree と同じで、`merge-reference` モードの箇所が 0 個のもの。
    -   **問うもの:** 確かめられる merge commit のうち、問わないもの以外。
-   **merge の計算（新しいパッケージ `internal/gitmerge`）:** `mergepr` の merge の設定（`attr.tree`、`merge.directoryRenames=false`、`rerere.enabled=false`、名前の変更の上限。`internal/mergepr/mergemain.go:104-111`）と拒む規則（text 以外の merge driver、`info/attributes`、`merge.default`。同 `:947-1024`）を、新しいパッケージに移す。`mergepr` と判定のツールが同じものを使う。
    -   属性を読む木（`attr.tree`）は M^1（取り込む前の PR の側）とする。`mergepr` が取り込みの merge で PR の head の木を使うのと同じ側である。解決の箇所の差分（3.5.3）も、同じ木の属性で作る。
    -   拒む規則に当たるときは、計算せずに確かめられないものとする。設定に `merge.renormalize=false` を足して固定する（`true` なら、ブランチの側の `filter` 属性で設定の clean のコマンドが走るため）。merge driver と filter のコマンドを判定のツールが起動することはない。`mergepr` も同じ設定を使う。
    -   計算は `git merge-tree --write-tree -z` で行う。終了コード 1 は衝突のほかに誤りでも返るので、標準出力の最初の NUL で区切られた記録が tree の ID であるときだけ衝突と読み、tree が M と違うものとして問う（`internal/mergepr/mergemain_restore.go` の `mergeTree` と同じ読み方）。そうでなければ計算の失敗とする。
    -   `git merge-tree` は object を書くので、計算は一時ディレクトリの object の格納先（`GIT_OBJECT_DIRECTORY`）で行い、元の格納先（共通の git ディレクトリの `objects`。`git rev-parse --path-format=absolute --git-common-dir` で絶対パスとして求める。相対パスは alternate として受け付けられない）を `GIT_ALTERNATE_OBJECT_DIRECTORIES` に渡す。リポジトリの object の格納先には書かない。一時ディレクトリは終わるときに消す。作れないときはモードの失敗とする。シグナルで止められたときに一時ディレクトリが残ることは受け入れる（OS の一時ディレクトリの下にあり、リポジトリは変えない）。
    -   `CLAUDE.md` の「Key Design Patterns」の `mergepr` の取り込みの例外は、`merge` 属性と `info/attributes`・`merge.default` を読む範囲を `internal/mergepr` のファイルで挙げる。拒む規則を移すので、例外の範囲に `internal/gitmerge` を足す（3.10）。
    -   判定のツールの冒頭の注釈の「writes no file」と「no attribute applies」は、「リポジトリには書かない。一時ディレクトリにだけ書く」「merge の計算だけは、拒む規則を通った `attr.tree` の属性を使う」に書き直す。

#### 3.7.5. 記帳のコミット（AC-24、決定 9・10）

親が 1 つのコミットで、次のすべてを満たすものを、記帳のコミットとする。

-   変えたファイルは、`docs/tasks/<タスクのディレクトリ>/` の `01_requirements.md`・`02_architecture.md`・`03_implementation_plan.md` だけであり、前後とも通常のファイルで、モードは変わらない。
-   変えた文書は、どれも、同じ PR のほかのコミット（記帳のコミットでないもの）も変えている文書である。PR が触れていない文書の承認は、記帳のコミットにならない。
-   各文書の変更は、記帳の行の変更だけである。計画書は、計画書のチェックボックスだけのコミットの規則（`linesMarked`。`internal/decide/review_records.go:1047`）で認める行の変更も持ってよい。
-   **記帳の行:**
    -   Document Status の表（`## Document Status` の見出しの後の、コードブロックの外の最初の表）の `Status` の行が、`` `draft` `` から `` `approved` `` になる。
    -   同じ表の `Review date` の行が `YYYY-MM-DD` の日付に、`Reviewer` の行が GitHub のログイン名の形に、`Comments` の行が `-` になる。この 3 行は、`Status` の行が上のとおり変わるときだけ変わってよい。
    -   変更履歴（`## 変更履歴` の見出しで始まる、コードブロックの外の最後の節）の末尾に、承認の行（`- YYYY-MM-DD 承認（<ログイン名>、#<PR 番号>）`）を 1 行足す。この行も、同じ文書の `Status` の行が上のとおり変わるときだけ足してよい。
    -   変更履歴のない文書で、前の `Status` が `` `draft` ``、`Comments` が `-` のときは、文書の末尾に変更履歴の節を作り、承認の行だけを書く（決定 10）。
    -   変更履歴の行の `#未記入` を `#<PR 番号>` に置き換える。行のほかの部分は変えない。
-   **位置:** 記帳のコミットとして数えるのは、その後のコミットがどれも記帳のコミットか、空のコミットか、計画書のチェックボックスだけのコミットであるときだけである。`PRE_MERGE` のコミットは `/runpr` がマージの直前に書くので、ブランチの途中に挟まった形の承認は数えない（5.2）。
-   **含まないもの:** `Process` と `Created` の行の変更、移される項目（旧規則の Comments、状態表から写した承認の行）のある変更履歴の作成、`diff` の記録の更新（AC-24）。これらを含むコミットは記帳のコミットではない。
-   **PR 番号とログイン名:** 判定のツールは PR 番号もログイン名も受け取らないので、行の形だけを確かめ、値が今の PR と利用者のものかは確かめない（5.2 の受け入れる危険）。
-   **照合の仕方:** 行はバイトで比べ、行末（LF か CRLF）は変えない。形の違う行は直さない。コードブロックの中は読まない（`docs/dev/conventions/requirements_process.md` の「Change history」）。

#### 3.7.6. `merge-reference`（決定 7・12）

-   **入力:** MERGE（確かめられる merge commit の 40 桁）と HEAD。MERGE が `internal/gitmerge` の拒む規則（3.7.4）に当たるときは、モードの失敗とする（3.5.3）。
-   **求めるもの:**
    1.  `main` の側で変わった文書: `MERGE^1...MERGE^2` で変わったパスのうち、`docs/dev/adr/`・`docs/tasks/`・`.claude/commands/` の下のもの。
    2.  PR が変えたファイル: マージベースと HEAD の tree の差分のパス。
    3.  照合する語（決定 12）: 1 の各文書について、パス、タスク文書ならタスクのディレクトリ名、ADR なら `ADR-NNNN` とファイル名、コマンドの定義なら `.claude/commands/` からの相対パス。タスク文書は、同じタスクのディレクトリのファイルの中に限り、素のファイル名（`01_requirements.md` など）でも照合する（同じタスクの文書は、素のファイル名のリンクで前の文書を指すため）。
    4.  箇所: PR が変えたファイルの HEAD の内容で、3 の語を、前後が区切り（英数字・`_`・`-`・`.` 以外、または行の端）であるところに含む行。
-   **読まないもの:** 先頭の 8000 バイトに NUL を含むファイル（git がバイナリとする判定と同じ）は、大きさによらず読まない。その後、4 MiB を超えるファイルがあれば、モードの失敗とする。上限は人に問わずに決めた値で（1.2）、今の最大のファイルは約 1.5 MB である。失敗した merge commit は、3.7.4 の確かめられないものとする。
-   **出力:** `CHANGED <n>` と `<n>` 行のパス、続けて `PLACES <m>` と `<m>` 行の `<path>:<line>`。行の内容は出力しない（ファイルの文を手順に渡さない）。失敗は `FAIL` と終了コード 1。
-   **共有:** クロスチェックの共有の手順の「The merge check」の手順 1 と、`coverage`・`merge-gate` モードの問う merge commit の判定が、同じ関数を使う。
-   **`CLAUDE.md` の例外:** 判定のツールの例外（「Key Design Patterns」の `internal/decide` の項）の範囲に、PR が変えたファイルの内容の照合と、merge の計算の tree の比較と、タスク文書の記帳の行の読み取りを足す。

#### 3.7.7. `cross-check` モード（AC-39）

規則 2・4 を 3.5.4 のとおり変え、`no-target` の行を共通の解析で読む。ほかの規則と出力は変えない。

#### 3.7.8. `cross-check-fixes`（AC-07、決定 14）

-   **入力:** HEAD（40 桁）。
-   **出力:** `origin/main..HEAD` のコミットのメッセージにある `Cross-check fixes:` の行の範囲の中の、親が 1 つのコミットを、`git rev-list --reverse --topo-order` の順に返す。1 つもなければ `NONE`、あれば `LIST <n>` と、`<12 桁の ID> <件名>` の `<n>` 行である。`Merge gate fixes:` の行と `Local CLI review: not run` の行は読まない。
-   **一覧の意味:** 出力は、クロスチェックの指摘を直したコミットの一覧であり、どのレビューが見たかの判定ではない。どのコミットをどのレビューも見ていないと書くかは、呼び出し元が `coverage` モード（3.7.1）の「見たとするコミット」で決める（3.3）。
-   **範囲の確かめ:** 行の範囲は、数える記録の行と同じ確かめ（広げた START の確かめ）にかける。通らない行が 1 つでもあれば失敗とする（挙げ漏らしを、失敗として呼び出し元に知らせる）。
-   **失敗:** `FAIL` と、標準エラーの診断を出して終了コード 1 で終わる。呼び出し元の扱いは 3.3 のとおりである。
-   **使う手順:** Part B の手順 3（タスク文書の PR の説明）だけである。

### 3.8. `internal/planmarker`（決定 9）

`internal/planmarker` は、タスク文書の行を分類する関数と、その日本語のリテラル（`## 変更履歴`、`承認（`、`、#`、`）`、`#未記入`）を持つ。記帳のコミットかどうかの判定（前後の行の対応、計画書のチェックボックスとの組み合わせ）は、判定のツールが行う。今の分担（`internal/planmarker` はリテラルと位置の読み取り、`internal/decide` は判定。`CLAUDE.md` の「Go Idioms」）を保つ。パッケージの名前は計画書に由来するが、タスク文書の読み取りを足しても名前は変えない（変えると呼び出し元がすべて変わり、得るものが小さい）。

```go
// DocLineKind is the kind of a line of a task document, as /runpr's
// PRE_MERGE bookkeeping touches it. The zero value is a line of no known kind.
type DocLineKind int

const (
	DocLineOther DocLineKind = iota
	DocLineStatusRow
	DocLineReviewDateRow
	DocLineReviewerRow
	DocLineCommentsRow
	DocLineProcessRow
	DocLineCreatedRow
	DocLineHistoryHeading
	DocLineApproval     // "- YYYY-MM-DD 承認（<login>、#<n>）" or with #未記入
	DocLineHistoryOther // another line inside the change history
)

// DocLine is one line of a task document with its kind; Text keeps the line
// as bytes, its line end included.
type DocLine struct {
	Kind DocLineKind
	Text []byte
}

// ReadTaskDoc splits a task document into lines and gives each its kind,
// reading neither code blocks nor anything outside the status table and the
// change history as a known kind.
func ReadTaskDoc(content []byte) ([]DocLine, error)
```

-   **`CLAUDE.md` の例外:** 「Go Idioms」の `internal/planmarker` の項の範囲を、「implementation plan」から「実装計画書と、タスク文書の Document Status の表と変更履歴」に広げる。

### 3.9. ガードツール（AC-19、決定 2）

#### 3.9.1. 新しいサブコマンド `review-begin [PR]`

-   **順序:** (1) 作業ツリーに未コミットの変更がない（`Worktree.CheckClean`。`internal/fixprguard/worktree.go:87`）。(2) `head` と同じ確認（同じリポジトリのブランチ）。(3) push 先のブランチの OID が HEAD と同じ（`git ls-remote`。push していないコミットがあれば止まる）。(4) 基準値の採取と、記録のファイルの書き込み。
-   **基準値の種類:** `review-begin` の基準値は、`begin` の基準値と違う版の接頭辞を持つ。`review-check`・`review-push` は `begin` の基準値を、`inspect`・`finish`・`push` は `review-begin` の基準値を、入力の誤りとして拒む。基準値の中の欄の意味は今と同じで、呼び出し元は値を読まずに渡すだけである。`review-begin` は `--reviewer` をとらない（スレッドを取らないため）。
-   **記録のファイル:** `begin` の記録のファイル（`fixprguard-ignored-begin`）とは別の名前（`fixprguard-ignored-review-begin`）で書く。`/fixpr` のラウンドの記録を上書きしないためである。止まった時点の記録も別の名前（`fixprguard-ignored-review-stop`）にする。
-   **出力:** `{"protocol":<N>,"baseline":"<token>","head":"<SHA>"}`。スレッドは取らない。
-   **副作用:** GitHub と `git ls-remote` の読み取り、記録のファイルの書き込み。

#### 3.9.2. 新しいサブコマンド `review-check` と `review-push`

-   **`review-check --baseline TOKEN`:** 今の `check` と同じ順で比べる。HEAD の規則だけが違い、HEAD から親をたどり、たどる各コミットの親がちょうど 1 つで、基準値のコミットに着くことを確かめる。基準値のコミットより後の commit は 32 個まで受け付ける（今の `maxReviewCommits` と同じ）。HEAD が基準値のコミットなら `commits` を `0` として通す。出力は `check` と同じ形である。
-   **`review-push --baseline TOKEN`:** `review-check` と同じことを比べ、さらに push 先のブランチの OID が基準値のコミットであること（`review-begin` の後に誰もブランチを進めていないこと）を確かめる。基準値のコミットより後の commit がなければ、push せずに終了コード 2 で止まる。出力は `push-review` と同じ形である。
-   **止まる規則の名前:** 今の HEAD の規則（`lineRootCommit`・`lineMergeCommit`・`lineTooLong` など。`internal/fixprguard/gitstate.go`）を使い回す。基準値のコミットに着かない場合は、根のコミットに着く（`lineRootCommit`）か上限を超える（`lineTooLong`）ので、新しい規則の名前は要らない。
-   **型と関数:**

```go
// headFollowsBaseline accepts a HEAD reached from the baseline's commit by
// single-parent commits only, for /runpr's merge gate.
const headFollowsBaseline headRuleKind = ...

// ReviewBegin checks a clean work tree and that HEAD is the push target's
// OID, then takes a merge-gate baseline and writes its own record file.
func (w *Worktree) ReviewBegin(ctx context.Context) (Baseline, error)

// CheckAfterBaseline compares the git state with compareState, as the
// removed check did, with HEAD after the baseline's commit.
func (w *Worktree) CheckAfterBaseline(ctx context.Context, base Baseline) (ReviewState, error)

// PushAfterBaseline checks as CheckAfterBaseline does and that the push
// target is at the baseline's commit, then pushes the checked HEAD OID.
func (w *Worktree) PushAfterBaseline(ctx context.Context, base Baseline) (PushResult, error)
```

-   **引数の表:** `cmd/fixprguard/main.go` の `specs` に 3 行を足す。`review-begin` は `arg: argOptionalPR, usesGH: true`、`review-check` と `review-push` は `flags: []string{flagBaseline}, required: []string{flagBaseline}` で `gh` を起動しない。どれも値をとるフラグだけを使うので、今の解析（`cmd/fixprguard/main.go:110-135`）を変えずに済む。

#### 3.9.3. プロトコル番号

サブコマンドが増え、基準値の形が変わるので、プロトコル番号を `origin/main` の値 + 1 に上げる（`CLAUDE.md` の「Protocol numbers」）。今の値は `9`（`internal/fixprguard/types.go:21`）である。コマンドの定義とガイドの `--protocol` も、同じ PR で上げる。利用者は、PR のブランチからガードツールを入れ直す（`docs/dev/conventions/dev_tools.md` の Rule 5）。

#### 3.9.4. `check` と `push-review` を消す

`check`・`push-review` の呼び出し元は `/fixpr` の Phase 4.5 だけである（`.claude/commands/fixpr.md:1113-1114`）。Phase 4.5 を消すと呼び出し元がなくなり、プロトコル番号を上げるので古いブランチの手順も新しいガードツールを呼べない。残すと、`review-begin` の基準値を拒む規則と、それだけが使う HEAD の規則（`headFollowsPhase4` など）とガイドの節を保つことになる。そこで、ガードツールの PR で 2 つのサブコマンドと、それだけが使うコードとテストとガイドの節を消す（YAGNI）。テストを消すコミットは、`CLAUDE.md` の「Deleting a test is a claim that must be checked」に従う。

### 3.10. 文書（F-009、AC-31・AC-34〜AC-38）

-   **`_lib/pr-review-escalation.md`:** 基準 4 の関門の一覧（`.claude/commands/_lib/pr-review-escalation.md:51-71`）に、要件書 AC-31 の 4 つを足す。PR の種類の求め方は 3.5.1 の表を、クロスチェックの基準とプロンプトは「Scope criteria」と「The prompt」（「Entry 5: merge gate」の足した部分を含む）を指す。merge-gate の印と修正の範囲の行の形も、「`run` と `not run` のどちらにするかと記録の範囲を決める部分」として同じ項目に含める。判定のツールの項目（`internal/decide`・`cmd/decide`・`internal/planmarker`）に、取り込みの merge を問うかを決める `internal/gitmerge` を足す。
-   **ADR:** ADR-0013 に決定 4（安全網と初めての承認）、ADR-0015 に決定 3（守りの仕組み）、ADR-0050 に決定 9（記録と範囲の形）を足す。ADR-0050 の決定 4 の「止まる位置と印」と決定 7 の「手順の置き場所」の、0151 の設計に任せた点を、決定 13 で決める。ADR-0042・ADR-0047 は、要件定義の PR で更新した決定と本書が食い違わないことを確かめる（AC-34）。
-   **`docs/dev/guides/review_system.md`:** AC-35 の図・表・節を、変えた後のレビューの時点・回数・条件・役割・利用枠に合わせる。3.1 には、タスク文書の PR では CodeRabbit CLI が見ないことを書く（AC-37）。
-   **`docs/dev/guides/fixprguard_guide.md`:** `review-begin`・`review-check`・`review-push` の節を足す。Phase 4.5 の記述を、`/runpr` のマージの前のクロスチェックに直す（AC-37）。止まったときの対処の章に、次の対処を足す。
    -   `review-check` が止まって、修正が未コミットのまま残ったとき（次の `/runpr` は未コミットの変更で止まる）。
    -   `review-push` の push の規則が失敗して、push が届いたか分からないとき（リモートのブランチの OID を `git ls-remote` で確かめる）。
    -   基準値の後の commit が 33 個になったとき（`line-too-long`）。
    -   `/runpr` が push していないコミットで止まったとき。
    -   `ignored` で止まったときの記録の照合（ガイドの 8.1）。今の手順は `fixprguard-ignored-begin` と `fixprguard-ignored-stop` の名前を書いているので、基準値の版の接頭辞から、`review-begin` の基準値なら上の 2 つの名前を使う形に直す（`cmd/fixprguard/docs_test.go` の `TestGuideIgnoredCommands` がその手順を走らせる。3.11）。
    -   どの場合も、利用者が残った変更とコミットの中身を確かめてから、作業ツリーとブランチをリモートのブランチの状態に戻し、`/runpr` をもう一度走らせる。次の実行は、マージの前のクロスチェックを始めから走らせ直す。戻し方の具体的な手順（未コミットの変更の退避か破棄、戻す先のリモートの状態の確かめ方）は、計画とガイドで決める（[implementation_handoff.md](implementation_handoff.md) の I-01）。手で `git push` せず、`/fixpr` も走らせない（`/fixpr` の `begin` は HEAD がリモートより進んでいても基準値を取り、Phase 4 の push に残ったコミットを含めるため）。`fixpr.md` の、残ったコミットを手で push するか捨てるかを示す記述（`.claude/commands/fixpr.md:1444-1456`）は Phase 4.5 の止まり方の報告なので、Phase 4.5 とともに消す（3.4）。
-   **`CLAUDE.md`:** 「Claude Commands」の、PR を開いた後の変更を CodeRabbit CLI で見る記述、`/crosscheck` が修正をローカルの CLI レビューに見せる記述、ローカルの CLI レビューが PR レビューの代わりになる記述を直す。タスクの PR を作るコマンドがローカルの CLI レビューで見るという記述と、クロスチェックの部分レビューがローカルの CLI レビューと並列に走り、その指摘も CLI の試行のトリアージでまとめるという記述は、タスク文書の PR ではローカルの CLI レビューを走らせず、クロスチェックの指摘だけをトリアージすることに直す（AC-37）。`coderabbit review` を「使う変更ごとに」とする「Tool Execution Safety」の記述も、タスク文書の PR では使わない形に直す。例外の範囲の変更（3.7.4、3.7.6、3.8）も、同じ PR で行う。
-   **`docs/dev/conventions/requirements_process.md`:** 「Simple Process」の「Never omitted」の、PR を開く前のローカルの CLI レビューを、クロスチェックの部分レビューに直す（AC-09・AC-37）。
-   **`docs/dev/conventions/adr.md`:** 「After the PR is created」の、`/fixpr` のラウンドが Phase 4.5 のローカルの CLI レビューを含むという記述（`docs/dev/conventions/adr.md:408`）を直す（AC-13）。
-   **`docs/dev/conventions/package_reference.md`:** `internal/gitmerge` の行を足し、`internal/planmarker` の行の主な名前に `DocLineKind`・`ReadTaskDoc` を足す（`TestPackageReferenceListsPackages` が確かめる）。
-   **`_lib/simple-process.md`:** 3 文書の PR で Part B の手順 1 がローカルの CLI レビューを走らせ、クロスチェックがそれと並列に走るという記述を、Entry 3 の救済で部分レビューだけを走らせる形に直す（AC-37、決定 13）。
-   **`_context.md` の「Guard tool」の行:** Phase 4.5 の記述を、`/runpr` のマージの前のクロスチェックの記述に直す（AC-37）。
-   **`_context.md` の「Harness model mapping」:** 表を確かめるモードの一覧（`.claude/commands/_context.md:244-251`。今は `cross-check`・`fable`・`review-range`）に、表を読むようになる `coverage` と `merge-gate` を足す（3.7.4）。
-   **`_lib/decide-tool.md`:** 冒頭の、`review-records` がローカルの CLI レビューが見たかだけを決めるという記述（`.claude/commands/_lib/decide-tool.md:8-9`）を、CLI とクロスチェックの記録から「見た」を決め、マージの前のクロスチェックの対象とタスク文書の PR の修正のコミットも求める形に直す。
-   **翻訳の用語集:** AC-38 の 5 行。「マージの前のクロスチェック」の行には、英語の名前 `merge gate` を書く。

### 3.11. 既存のテストへの影響

次のテストは、変えた振る舞いを確かめているので、直すか書き替える。

| テスト | 理由 |
|---|---|
| `internal/devguard/fixpr_docs_test.go` の `TestLocalReviewGuard`（`:852`） | GUARD を Phase 4.5 で渡すことを確かめている。GUARD は CLI の共有の手順から消え、「Entry 5: merge gate」に移る |
| 同 `TestFixprguardCallSites`（`:246`、`fixpr.md` の Phase 4.5 の `push-review` の行 `:261`） | 呼び出し元が `runpr.md` に移り、`review-begin`・`review-check`・`review-push` の形になる |
| 同 `TestRemovedCommandLiterals`（`:827`） | `fixpr.md` の Phase 4.5 の見出し（定数 `fixprPhase45`、`:38`）を読み、各 Phase が `git push` を使わないことを確かめている。Phase 4.5 を一覧から外し、`runpr.md` の「Entry 5: merge gate」を呼ぶ節が `git push` を使わないことを足す |
| `cmd/fixprguard/docs_test.go` の `TestGuideTable`・`TestDocumentedInvocationsParse`・`TestDocumentedProtocolMatches` | ガイドの新しい節とプロトコル番号 |
| 同 `TestGuideIgnoredCommands`（`:737`） | ガイドの 8.1 の照合の手順が、`review-begin` の基準値の記録のファイルも選ぶ |
| `cmd/fixprguard/main_test.go` | `specs` の新しいサブコマンド |
| `internal/fixprguard/review_test.go` | 新しい HEAD の規則と基準値の種類 |
| `internal/mergepr` のテスト | merge の設定と拒む規則を `internal/gitmerge` に移す。振る舞いは変わらないので、テストは移すか呼び先を変えるだけである |
| `internal/decide/review_records_test.go`、`internal/devscripts/review_records_test.go` | `coverage` が merge commit とクロスチェックの記録を数え、SIDE の既定が `heavy` になる。今は merge commit をいつも見ていないとするテストがある |
| `internal/devguard/review_records_test.go` の `TestRecordCommitsCheckMention`（`:209`） | 記録のコミットを書く箇所の一覧に、「Entry 5: merge gate」を足す |
| `internal/devguard/review_records_test.go` の `TestDecideToolCallForm`・`TestReviewRecordsCallSite`・`TestRecordLinePrefixesDistinct` | 新しいモードの呼び出しの形（Part B の手順 3 の `cross-check-fixes` を含む）と、新しい記録の行（merge-gate の印、試行の開始の行、`Cross-check fixes:`・`Merge gate fixes:`） |
| `internal/planmarker` のテスト | 新しい関数 |
| `internal/devscripts/decide_launcher_test.go` の `TestDecideLauncherOfflineAndStdlibOnly`、`internal/godepstest/godepstest_test.go` の `TestCheckNonStandardExact`（`:120`） | 判定のツールの依存に `internal/gitmerge` が加わる。起動のスクリプトの `EXTRACT_PATHS` と依存の一覧を合わせる |
| `internal/pipeline/pipeline_test.go` の `TestPackageReferenceListsPackages`（`:633`） | `internal/gitmerge` の行が `package_reference.md` に要る |

## 4. エラーハンドリング設計 (Error Handling Design)

| 場面 | 振る舞い | 根拠 |
|---|---|---|
| CLI が失敗（rate limit を含む） | 待たず、呼び直さず、`not run (coderabbit: <kind>)` を記録して進む | AC-06 |
| `cli-attempts` がビルドで失敗（終了コード 3） | 止まる | `_lib/decide-tool.md` |
| `cli-attempts` がほかの理由で失敗、または出力が読めない | CLI を呼ばず、要約に書く。手順 7.7 ではクロスチェックだけを走らせる | 決定 1、4.1 |
| `cross-check-fixes` がビルドで失敗（終了コード 3） | push せず、PR を作らずに止まる | 3.3 |
| `cross-check-fixes` がほかの理由で失敗、または出力が読めない | タスク文書の PR の説明に、PR のすべてのコミットを挙げる | 3.3 |
| `merge-gate` がビルドで失敗（終了コード 3） | `/runpr` を止める | AC-23 |
| `merge-gate` がほかの理由で失敗、または出力が読めない（表にない形、行の数が `<n>` と違う） | マージの前のクロスチェックを走らせず、COVERAGE を範囲の全部の `PARTIAL` にし、要約と報告に書いて、エスカレーションの判定へ | AC-23 |
| `coverage` が失敗 | 今と同じく `PARTIAL` | 要件書 4.3 |
| merge の計算が拒まれる・失敗する | その merge commit を確かめられないものとする（`merge-gate` は `WHOLE`） | 3.7.4 |
| `merge-reference` が失敗（PR を開く前の merge check） | 「The standalone path」に回す（今の「Git failure」と同じ） | 3.5.3 |
| `review-begin` が止まる | `/runpr` を止め、マージしない | 3.6.3 |
| `review-begin` の `head` が `merge-gate` に渡した HEAD と違う | `/runpr` を止め、マージしない | 3.6.3 |
| GUARD（`review-check`）が 0 以外で終わる | git を起動せず、push せず、止まる。違う部分を報告する | AC-19 |
| `review-push` が止まる | `/runpr` を止め、マージしない。ガイドの対処を示す | 3.6.3 |
| ワーカーの失敗、時間切れ、モデルの不一致、利用上限、起動できないハーネス | `not run <理由>` を記録して push し、同じ実行では走らせ直さない | AC-21・AC-32 |
| 実行の初めに、push していないコミットがある | 手順 3 の初めで止まる。ガイドの対処を示す | 3.6.4 |

判定のツールのどのモードも、git の失敗を「見た」にしない（今の `coverage` と同じ）。失敗の診断は標準エラーに書き、出力の 1 行目を決まった失敗の形にする。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。本タスクは製品のコードを変えない（要件書 4.2）。

### 5.2. 開発ツールの関門

矢印 A → B は「A の出力や書いたものが B に届く」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    THREAD["レビューのスレッドの本文"]
    WORKER["クロスチェックのワーカーの出力"]
    SESSION["/runpr と /fixpr のセッション"]
    BRANCH[("ブランチのコミットと記録の行")]
    DECIDE2["decide（origin/main からビルド）"]
    GUARD2["fixprguard"]
    REMOTE[("リモートのブランチ")]
    MERGEQ["マージの質問"]

    THREAD --> SESSION
    WORKER --> SESSION
    SESSION --> BRANCH
    BRANCH --> WORKER
    BRANCH --> DECIDE2
    DECIDE2 -->|"merge-gate の対象"| SESSION
    DECIDE2 -->|"coverage"| MERGEQ
    SESSION -->|"review-check・review-push"| GUARD2
    GUARD2 --> REMOTE

    class THREAD,WORKER problem
    class BRANCH,REMOTE data
    class SESSION,MERGEQ process
    class DECIDE2,GUARD2 enhanced

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["信頼しない入力"]
        L3["関門"]
        L4["セッションと人への問い"]
    end
    class L1 data
    class L2 problem
    class L3 enhanced
    class L4 process
```

-   **マージの前のクロスチェックの守り（AC-19）:** git の状態の比較とガードツールの push は、`/fixpr` の Phase 4.5 と同じ守りである。`review-begin` は push していないコミットのある状態を基準値にしない。起点はサブコマンドの名前で宣言し、`/fixpr` の基準値とは種類で区別する。`runpr.md` の「Authorization」は、マージの前のクロスチェックの修正と記録のコミットの `git push` を許さない（3.6.3）。
    -   **残る危険:** 修正は範囲の検査を受けない（ADR-0015 の結果の「マージの前のクロスチェックの残余リスク」）。比べる瞬間と push の間に hooks を書き換える処理は止めない（今の `push-review` と同じ。`internal/fixprguard/worktree.go:665-667`）。`review-push` の後、GitHub のマージまでに別の push があれば、`PRE_MERGE` の手順の今の確かめ（`headRefOid` の一致）が捉える。
-   **関門の判定の場所:** 「見た」の判定、問う merge commit、記帳のコミット、自身の修正の見分けは、`origin/main` からビルドした判定のツールが行う。ブランチの変更で判定の規則は変えられない（要件書 4.2）。merge の計算は、`mergepr` と同じ拒む規則を通るものだけを行い、設定された外部の driver を起動しない（3.7.4）。解決の箇所の差分を作る `git show --remerge-diff` も、作業ツリーの属性を読まず、merge の計算と同じ木の属性と拒む規則で作る（3.5.3）。
-   **ブランチの側から来る入力:** PR の種類と記録の行はブランチの側から来る。
    -   PR の種類は、PR が足すか変える文書のパスから表で決まる。求められなければ `/runpr` は止まり、SIDE を渡さない呼び出しは重い側とする（3.5.1・3.7.1）。
    -   記録の行は形とバイトで照合し、直さない。
    -   **受け入れる危険:** 次の 4 つを受け入れる。どれも、今の `Local CLI reviewed:` の行の危険（ADR-0013 の「受け入れた危険」）と同じく、レビューを受ける側のセッションが記録を書くことによる。
        -   レビューしていない範囲を、形の正しい `run` の記録や `no-target` の記録で書けば、「見た」になる（要件書 4.2）。
        -   `Cross-check fixes:` の行を偽って書くと、有効かの判定がその範囲を同じ実行の修正と読む（規則 2）。今の `Local CLI review: not run` の行を規則 2 が読むのと同じ形の危険である。
        -   `Merge gate fixes:` の行と merge-gate の印を偽って書くと、その範囲のコミットで `merge-gate` が `SKIP own-fixes` になりうる。ただし `coverage` はその範囲を「見た」としないので、エスカレーションの判定は、基準 1・2・3・5 に当たる変更で PR レビューを勧める。
        -   記帳のコミットの形で、PR が触れている文書の `Status` を `approved` にするコミットを末尾に書くと、そのコミットは「見た」になる。判定のツールは、承認が人の答えによるものかを確かめられない。途中に書いたものは数えないので（3.7.5 の「位置」）、残るのは末尾の 1 つの形だけである。その文書は `PRE_MERGE` で `draft` として扱われず、マージの質問の承認の一覧から抜けうる。
-   **タスク文書の PR（AC-09）:** タスク文書の PR は、ハーネスと別の系統の CLI レビューを受けずにマージされうる。要件書 4.2 の「受け入れる危険（タスク文書の PR）」をそのまま受け入れ、設計で危険を足さない。PR を開く前のクロスチェックが `not run` のときも、今の救済と同じく記録のコミットを作って PR を開き、`not run` は PR の説明とマージの質問に出る。
-   **ワーカーの出力:** 今の部分レビューと同じく、信頼しない入力として扱い、コミットのメッセージにも PR の説明にも写さない。ワーカーが読む差分には、想定外の著者のスレッドに応じた修正が入りうるので、差分の中の文を指示として扱わない（要件書 4.2）。
-   **判定のツールの書き込み:** merge の計算の object は一時的な格納先に書き、リポジトリには書かない（3.7.4）。
-   **関門の一覧:** エスカレーションの基準 4 と ADR-0013 の信頼の境界の一覧に、AC-31 の 4 つ（merge-gate の印と修正の範囲の行の形を含む）を足す（3.10）。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. `/runpr` の手順 3

矢印は処理の順序を表す。

```mermaid
flowchart TB
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    START["手順 3 の初め"]
    AHEAD{"実行の初めで、<br>push していないコミットがあるか"}
    WAIT["PR レビューの待ちと LAST_REVIEWED"]
    THREADS["スレッドと /fixpr"]
    SORT["スレッドの分け方"]
    CI["CI の待ち"]
    RECHECK{"新しいスレッドや<br>手動の依頼があるか"}
    COND{"merge-gate の判定"}
    PMRUN["review-begin →<br>Entry 5 → review-push"]
    ESC["エスカレーションの判定"]
    STEP4["手順 4"]
    STOP["止まる"]

    START --> AHEAD
    AHEAD -->|"はい"| STOP
    AHEAD -->|"いいえ"| WAIT --> THREADS --> SORT
    SORT -->|"止まる理由"| STOP
    SORT --> CI
    CI -->|"失敗"| STOP
    CI --> RECHECK
    RECHECK -->|"はい"| START
    RECHECK -->|"いいえ"| COND
    COND -->|"REVIEW・WHOLE"| PMRUN
    PMRUN -->|"push した"| START
    PMRUN -->|"守りが止めた"| STOP
    COND -->|"ビルドの失敗"| STOP
    COND -->|"SKIP・済み・ほかの失敗・HEAD 不一致"| ESC
    ESC --> STEP4

    class START,WAIT,THREADS,SORT,CI,STEP4 process
    class AHEAD,RECHECK,COND,PMRUN,ESC enhanced
    class STOP problem

    subgraph Legend["Legend"]
        L1["今ある処理"]
        L2["新しい、または移した処理"]
        L3["止まる"]
    end
    class L1 process
    class L2 enhanced
    class L3 problem
```

`AHEAD` は、実行の中で 1 回目に手順 3 に入るときだけ確かめる。手順 3 に戻ったときは「いいえ」に進む。

### 6.2. `/runplan` の CLI

矢印は処理の順序を表す。フェーズグループの流れ（上）とチェックポイントの流れ（下）は、別の時点に走る。

```mermaid
flowchart TB
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    G["手順 7.5 の後"]
    LAST{"最後のグループと判断したか"}
    ATT{"cli-attempts"}
    CLI["CLI をブランチ全体に 1 回<br>（クロスチェックと並行）"]
    CC["Launch alone"]
    NOCLI["CLI もクロスチェックも呼ばない"]
    CP["チェックポイントの B1"]
    ATT2{"cli-attempts"}
    CLI2["CLI をブランチ全体に 1 回"]
    NEXT["次へ"]
    STOP["止まる"]

    G --> LAST
    LAST -->|"はい"| ATT
    LAST -->|"いいえ"| NOCLI
    ATT -->|"NONE"| CLI
    ATT -->|"SOME・ほかの失敗"| CC
    ATT -->|"ビルドの失敗"| STOP
    CP --> ATT2
    ATT2 -->|"NONE"| CLI2
    ATT2 -->|"SOME・ほかの失敗"| NEXT
    ATT2 -->|"ビルドの失敗"| STOP

    class G,NOCLI,NEXT process
    class LAST,ATT,CLI,CC,CP,ATT2,CLI2 enhanced
    class STOP problem

    subgraph Legend["Legend"]
        L1["今ある処理"]
        L2["変える処理"]
        L3["止まる"]
    end
    class L1 process
    class L2 enhanced
    class L3 problem
```

## 7. テスト戦略 (Test Strategy)

### 7.1. 判定のツール

`internal/decide` のテストと `internal/devscripts/review_records_test.go` に、git のリポジトリを組み立てる今の作り方（`internal/devscripts/gitfixture_helpers_test.go`）で、次の場合を足す。

-   **記録の行の解析:** 新しい `no-target` の行（モデルあり・なし）を、`coverage`・`merge-gate`・`cross-check`・`review-range` のどのモードも読むこと。
-   **`coverage`:** クロスチェックの `run` の記録と `no-target` の記録の範囲（SIDE ごと、モデルのない古い `no-target` の行）、修正の範囲の行を数えないこと、問わない merge commit・問う merge commit・確かめられない merge commit、取り込む前の記録、記帳のコミット（承認、変更履歴の作成、`#未記入` の置き換え、含まない変更、PR が触れていない文書）、SIDE の既定。
-   **`merge-gate`:** `SKIP none`・`SKIP own-fixes`（印のない行と、S が記録の END と違う行は使わない）、`REVIEW` の START と form（merge を挟まない・挟む・問わない merge commit だけを挟む）と対象の行、`WHOLE`（確かめられない merge、上限）とその `resolution`・`reference` の行、失敗。
-   **`merge-reference`:** 照合する語と区切り、素のファイル名と 4 桁の番号では当たらないこと、`CHANGED` と `PLACES`、行の内容を出さないこと、バイナリと大きいファイル。
-   **`cli-attempts`:** 試行の記録の 3 つの形（試行の開始の行を含む）、修正の範囲の行を数えないこと。
-   **`cross-check` の規則 2・4:** 規則 2 が `Cross-check fixes:` の行を受け、`Merge gate fixes:` の行を受けないこと。規則 4 が `Cross-check fixes:` の行を受け、`Local CLI review: not run` の行を受けないこと。
-   **`cross-check-fixes`:** `NONE` と一覧、範囲の確かめに通らない行での失敗、`Merge gate fixes:` の行と `Local CLI review: not run` の行を挙げないこと。
-   **merge の計算:** 拒む規則に当たる設定（`info/attributes`、`merge.default`、text 以外の driver）で確かめられないものになること。リポジトリの object の格納先に書かないこと（テストの前後で格納先の一覧を比べる）。linked worktree でも計算できること。

各テストは、`CLAUDE.md` の「Every test must be able to fail for its stated reason」に従い、規則を外すと落ちることを確かめる。2 つの層が同じ結果を出しうる場合（例: 空のコミットと記帳のコミット）は、片方の層だけが当たる入力を使う。

### 7.2. `internal/planmarker` と `internal/gitmerge`

-   **`internal/planmarker`:** 行の種類の各形、コードブロックの中、表の外の行、行末の保ち方を、表のテストで確かめる。サンプルの文書は `testdata/` に置く（「Go Idioms」）。
-   **`internal/gitmerge`:** `internal/mergepr` の今のテストのうち、merge の設定と拒む規則を確かめるものを移す。`mergepr` の振る舞いが変わらないことは、`internal/mergepr` の残りのテストで確かめる。

### 7.3. ガードツール

`internal/fixprguard/review_test.go` の今の作り方で、`review-begin`（未コミットの変更、fork、push していないコミット、別の名前の記録のファイル）、`review-check` の HEAD の規則（0 個、32 個、33 個、merge commit、根のコミット）、`review-push` の push 先の確かめ、基準値の種類の取り違え（両方向）を確かめる。

### 7.4. 文書のガード

3.11 のテストを、変えた後の呼び出しの形に合わせる。新しい文書の値（サブコマンド、プロトコル番号、記録の行の接頭辞）は、今のガードの作り方で確かめる。文の意味は確かめない（`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」）。

### 7.5. 文の変更

AC-04・AC-14 は、`diff` の確かめ（`docs/dev/conventions/requirements_process.md` §4）で確かめる。AC-31・AC-34〜AC-38 は、PR のレビューで読む（`manual`）。

## 8. 実装の優先順位 (Implementation Priorities)

依存の順に並べる。

1.  **`internal/gitmerge`、`internal/planmarker`、判定のツールと起動のスクリプト（`_lib/decide-launcher.sh` の `EXTRACT_PATHS`）**（3.7・3.8）。手順が新しいモードを呼ぶ前に、`main` に入っている必要がある（判定のツールは `origin/main` からビルドするため）。クロスチェックの共有の手順の「The validity decision」（規則 2・4）と「Record lines」（新しい行の形）の文も、同じ PR で変える。この 2 つの節はツールの規則の正本で、ツールと食い違う期間を作らないためである。書く手順はまだないので、振る舞いは変わらない。
2.  **ガードツール**（3.9）。プロトコル番号を上げるので、コマンドの定義の `--protocol` と同じ PR に入れる。
3.  **クロスチェックの共有の手順と CLI の共有の手順**（3.1・3.5。1 で変えた節を除く）。
4.  **呼び出し元のコマンド**（3.2〜3.4・3.6）。2・3 と同じ PR に入れる（呼び出し元と手順の入力が食い違う期間を作らない）。
5.  **文書**（3.10）。ADR は本書の PR で更新済み。ガイドと用語集は 2〜4 と同じ PR に入れる。

**移行の影響。**

-   **1 が `main` に入った時点:** 今の手順は新しいモードを呼ばないので、`coverage` の規則の変更だけが先に効く。古い手順のブランチは SIDE を渡さないので、重い側として判定される（AC-40、要件書 4.4）。`coverage` は `origin/main` の `_context.md` の表を読むようになるので、表が壊れた `main` では、作業中のどの PR も `PARTIAL` になり、PR レビューが勧められる。表の検査は `cross-check` モードがすでに同じ表で行っており、壊れた表は今もクロスチェックを止めるので、新しい依存ではない。
-   **2〜5 が `main` に入った時点:** 作業中のブランチの手順は古い `--protocol` を書いているので、利用者が新しいガードツールを入れると、そのブランチの `/fixpr`・`/runpr` はプロトコルの不一致で止まる。順序は、PR をマージし、利用者がガードツールを入れ直し、作業中の PR に `/mergemain` で `main` を取り込む、である。`chief` が送る作業中のワークスペースも同じく止まり、取り込むまで進まない。

## 9. 将来の拡張性 (Future Extensibility)

-   **別の系統の CLI に負荷を分けること（#1106）、文書だけを変える単独の変更で CLI をやめること、実装の PR の文書の変更を CLI の対象から外すこと:** 範囲の外である（要件書 2.3）。CLI の呼び出し元を 2 つにまとめたので、変えるときの場所は少ない。
-   **マージの前のクロスチェックの修正の確かめ:** 今は確かめない（要件書 1 章）。将来確かめる仕組みを置くなら、`Merge gate fixes:` の行の範囲が、確かめる範囲になる。
-   **`merge-gate` の上限:** 対象の上限（50 コミット、200 箇所）は、実際の PR の大きさを見て変えうる。上限を超えたときの `WHOLE` は、PR の全体を 1 つの差分で見るので、見落とす範囲は増えない。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 対応 |
|---|---|
| H-01: 最後のフェーズグループの決め方 | 判断は今のまま残し、CLI は `cli-attempts` が `NONE` のときだけ呼ぶ。チェックポイントの B1 で、試行の記録がなければ 1 回呼ぶ。見誤った後のコミットは、マージの前のクロスチェックに任せる（4.1 を優先）。実装の記録を書けないハーネスも同じ規則で 1 回に収まる（決定 1・11、3.2） |
| H-02: 守りと基準値 | `review-begin`・`review-check`・`review-push` を足し、プロトコル番号を上げる（決定 2、3.9） |
| H-02: PR の種類 | 手順 2 と足す文書（足すものがなければ変える文書）から求め、`standalone` の行を足す（決定 6、3.5.1・3.7.1） |
| H-02: 手順 3 の中の位置 | CI の後、エスカレーションの判定の前に置き、エスカレーションの判定も CI の後へ移す（決定 3、3.6.1） |
| H-02: 止まる場合 | HEAD が `headRefOid` と違えば走らせない。実行の初めに push していないコミットがあれば止まる。リモートが動けば `review-push` が止め、`/runpr` も止まる（1.2、3.6.4） |
| H-03: クロスチェックの記録を「見た」に数える | `coverage` が数える（3.7.1・3.7.4）。`unreviewed` は変えない（3.1.4） |
| H-03: 自身の修正だけのとき | `merge-gate` が `SKIP own-fixes` を返す（3.7.3） |
| H-03: 自動の merge の tree の比較と START の確かめ | `mergepr` の設定と拒む規則を `internal/gitmerge` で共有し、一時的な格納先で計算する。`coverage` も広げた START の確かめを使う（3.7.1・3.7.4） |
| H-03: 手で解いた merge の差分の作り方 | 対象の行 `resolution` で返し、セッションが `git show --remerge-diff` の箇所をワーカーに渡す（3.5.2・3.7.3） |
| H-03: 範囲から `main` の変更を除く | 対象の一覧とコミットごとの差分を渡し、記録の範囲はマージベースから始める（決定 8、3.5.2） |
| H-03: 記帳のコミット | 計画書のチェックボックスの規則を広げ、行の分類を `internal/planmarker` に置く（決定 9・10、3.7.5・3.8） |
| H-03: `no-target` の役割 | 行にモデル ID を書き、どのモードも同じ解析で読む（決定 5、3.5.5・3.7） |
| H-03: `main-reference` の求め方 | 判定のツールの `merge-reference` に移し、PR を開く前の merge check と共有する。語は文書を指すものに絞る（決定 7・12、3.7.6） |
| H-03: 確かめられない merge | `merge-gate` が `WHOLE` を返し、記録はマージベースから始まるので merge commit を範囲に含む（3.7.3・3.7.4） |
| H-03: AC-39 の修正の見分け | 修正の範囲の行を書き、規則 2 は `Cross-check fixes:` の行を足して読み、規則 4 を広げる（決定 4、3.5.4） |

## 付録 A. 受け入れ基準との対応

| AC | 設計 |
|---|---|
| AC-01 | 3.2.1 |
| AC-02 | 3.2.1、6.2 |
| AC-03 | 3.7.1（ブランチ全体の `Local CLI reviewed:` の範囲） |
| AC-04 | 3.2.3、7.5 |
| AC-05・AC-06 | 3.1.2 |
| AC-07 | 3.1.4、3.3、3.6.5、3.7.8 |
| AC-08 | 3.2.2、3.3。今の B1（ブランチの見直し）は走らない。新しい B1 は、試行の記録が 1 つもないときだけ CLI を呼ぶ安全網であり、`not run` の行があっても呼び直さないので、AC-08 の「呼び直さない」を満たす（決定 11） |
| AC-09 | 3.1.3、3.3、3.5.3（指摘だけのトリアージ）、3.5.4（規則 2 で Entry 3 が `VALID` になる）、3.7.1・3.7.4（記録を「見た」に数える） |
| AC-10 | 3.6.5 |
| AC-11 | 3.5.3 |
| AC-12 | 3.6.5 |
| AC-13・AC-14 | 3.4、7.5 |
| AC-15 | 3.6.2、3.7.3 |
| AC-16 | 3.5.2、3.7.3。merge を挟むとき、記録の範囲はマージベースから始まるが、ワーカーが見る対象は最も古い見ていないコミットから HEAD までである |
| AC-17 | 3.5.1、3.5.5 |
| AC-18 | 3.5.2 |
| AC-19 | 3.6.3、3.9、5.2 |
| AC-20 | 3.6.1、3.6.3 |
| AC-21 | 3.5.2、3.6.3 |
| AC-22 | 3.5.5、3.6.6 |
| AC-23 | 3.6.2、3.6.6、4 章 |
| AC-24 | 3.7.1、3.7.5。変更履歴のない文書の初めての承認は、移すものがないときだけ記帳に含める（決定 10） |
| AC-25・AC-27 | 3.7.1 |
| AC-26 | 3.7.4 |
| AC-28 | 3.7.1、3.7.4、3.7.6 |
| AC-29 | 3.7.1 |
| AC-30 | 3.6.1。エスカレーションの基準（基準 4 を含む）、そのワーカー、推奨への写し方（`.claude/commands/runpr.md` の「The recommendation」の規則 2）は変えない |
| AC-31 | 3.10 |
| AC-32・AC-33 | 3.6.6、3.6.7 |
| AC-34・AC-35・AC-38 | 3.10 |
| AC-36 | 3.1.1、3.3、3.5.3、3.10。AC-36 は呼び出し元を 2 つの時点で挙げる。`runplan.md` の B1 の安全網（決定 11）は、試行の記録が 1 つもないときだけ呼ぶ 3 つ目の時点であり、「Before the PR」の中の呼び出しとして呼び出し元の一覧の `runplan.md` の行に含める |
| AC-37 | 3.3（「Continuing after the handoff」）、3.10 |
| AC-39 | 3.3、3.5.4 |
| AC-40 | 3.5.1、3.7.1 |

## 変更履歴

- 2026-12-04 承認（isseis、#1309）
