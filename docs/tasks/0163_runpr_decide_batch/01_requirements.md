# 要件定義書：/runpr が `merge-gate` の `SKIP none` から COVERAGE を読み、`coverage` の呼び出しを省く

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `full` |
| Created | 2026-12-14 |
| Review date | 2026-12-14 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`/runpr` が判定のツール（`decide`）を呼ぶ回数を減らすための要件を定める。COVERAGE は、エスカレーションの判定の範囲のコミットを、レビューの記録から「見た」と分かるかどうかを表す値で、`ALL`・`PARTIAL <n>`・`PARTIAL` のどれかである（`.claude/commands/runpr.md:926-967`）。具体的には、`review-records merge-gate` が `SKIP none` を返したとき、同じステップ 3 の通過の中で続くエスカレーションが、入力が同じならその結果から COVERAGE を `ALL` と読み、`review-records coverage` を呼ばないための条件を定める。

対応 issue: [#1382](https://github.com/isseis/yt2column/issues/1382)（親 issue: [#1379](https://github.com/isseis/yt2column/issues/1379)。関連: [#1380](https://github.com/isseis/yt2column/issues/1380)・[#1384](https://github.com/isseis/yt2column/issues/1384)）

**背景:**

親 issue #1379 は、過去の `/runpr` のトランスクリプトを集計し、所要時間の大半がモデルの往復の積み重ねであることを示した。その原因の 1 つとして、#1382 は「`decide` を 1 回の `/runpr` あたり約 9 回呼ぶ」ことを挙げる。今の呼び出し方には、次の性質がある。

-   **`/runpr` が `decide` を呼ぶ箇所:** 次の表のとおりである。どの呼び出しも、起動スクリプトを `origin/main` から取り出して走らせる 3 行の形をとる（`.claude/commands/_lib/decide-tool.md:33-41`）。ただし、状態チェック（`worktree-state`）の、1 回のレビューの実行の中の 2 回目以降の呼び出しは、最初の呼び出しが解決したコミットを使い、`git rev-parse` を除いた 2 行の形をとる（`.claude/commands/_lib/decide-tool.md:22-24`・`:150-158`）。

    | 場面 | 呼ぶもの | 場所 |
    |---|---|---|
    | ステップ 1 の PR の作成（単独の変更の PR を作るときだけ） | `review-records unreviewed` | `.claude/commands/runpr.md:282-291` |
    | ステップ 3 のマージの前のクロスチェックの条件 | `review-records merge-gate` | `.claude/commands/runpr.md:862-877` |
    | ステップ 3 のマージの前のクロスチェックの中（`reference` の行ごと） | `review-records merge-reference` | `.claude/commands/_lib/cross-check-review.md:756-779` |
    | ステップ 3 のエスカレーションの COVERAGE | `review-records coverage` | `.claude/commands/runpr.md:926-967` |
    | ステップ 4 のマージの質問のラウンドごとの COVERAGE の求め直し（エスカレーションの COVERAGE と同じ手順） | `review-records coverage` | `.claude/commands/runpr.md:1436-1446` |
    | 手動の PR レビューの状態が変わった後や、依頼した PR レビューが終わった後の、ステップ 3 への戻り（エスカレーションを走らせ直す） | `review-records coverage` | `.claude/commands/runpr.md:1064-1070`・`:1699-1706` |
    | モデルを固定したワーカー（エスカレーションでは上位モデルの役割、マージの前のクロスチェックでは PR の種類の役割）の起動の前と終わり、およびマージの前のクロスチェックの commit の直前 | `worktree-state`（状態チェック） | `.claude/commands/_lib/decide-tool.md:134-191`、`.claude/commands/_lib/pr-review-escalation.md` の Procedure の 2、`.claude/commands/_lib/cross-check-review.md` の「Entry 5: merge gate」と「The state check」 |

-   **呼び出しの内訳:** 2026-12-14 に、この作業の機械に残る Claude Code のトランスクリプト（`~/.claude/projects/` の下の `*.jsonl`）を数えた。最初の数え方は、同じ呼び出しを、トランスクリプトの中で重ねて記録された回数だけ数えていた（1 回の呼び出しが 3 回に数えられていた）。クロスチェックの部分レビューのワーカーが読み取りだけで数え直した結果は次のとおりである。マージの前のクロスチェックができた 2026-12-07 以降の 17 回の実行で、1 回の実行あたり、`worktree-state` が約 5.9 回、`review-records coverage` が約 1.2 回、`review-records merge-gate` が約 1.1 回、`review-records merge-reference` が約 0.2 回、計約 8.5 回だった。issue #1382 が挙げた数（9 回の実行で 78 回、1 回の実行あたり約 9 回）とも近い。本書の作者は記録を読み直せなかったので（許可の確認で止められた）、この数え直しは確かめていない。

-   **`merge-gate` と `coverage` の関係:** `merge-gate` は `coverage` と同じ 4 つの値（LAST_REVIEWED・HEAD・PLAN・SIDE）をとり（`coverage` では PLAN と SIDE を省ける。`internal/decide/review_records.go:5`・`:464-473`）、`coverage` と同じ手順で「見たと分からないコミット」を求めてから、続きを判定する（`internal/decide/merge_gate.go:46-73`）。その契約は、`SKIP none` を「`coverage` が判定するコミットがすべて見たと分かる（`coverage` なら `ALL` を出す）」と定める（`internal/decide/review_records.go:475-477`）。
-   **呼び出しの順序:** ステップ 3 は、マージの前のクロスチェックの条件を順に調べ、最後の条件として `merge-gate` を呼ぶ（`.claude/commands/runpr.md:842-880`）。`SKIP none` と `SKIP own-fixes` ではクロスチェックを走らせず、その理由を残してエスカレーションに進む（`.claude/commands/runpr.md:842-843`・`:871-872`）。エスカレーションは、`git fetch origin main` を取り直し、PR の head と `git rev-parse HEAD` を比べてから `coverage` を呼ぶ（`.claude/commands/runpr.md:926-945`）。COVERAGE は head が変わるたびに求め直す（`.claude/commands/runpr.md:917-925`）。クロスチェックが走ると、その commit を push してステップ 3 の始めに戻る（`.claude/commands/runpr.md:909-915`）。
-   **失敗の扱い:** `merge-gate` が失敗したとき、`/runpr` はクロスチェックを走らせず、COVERAGE を `PARTIAL` と読む（`.claude/commands/runpr.md:873-877`・`:955-960`）。起動スクリプトの終了コード `3`（ビルドできない）では手順を止める（`.claude/commands/_lib/decide-tool.md:86-115`）。

**本書の記述範囲:** 本書は、COVERAGE を求める箇所が `merge-gate` の `SKIP none` を COVERAGE の `ALL` として使う条件と、使えないときの振る舞い、変えないことを定める。`runpr.md` のどの文をどう書くか、使い回しのために持つ値をどう持つかは、`02_architecture.md` で決める。設計へ引き継ぐ論点は [design_handoff.md](design_handoff.md) に申し送る。

**issue #1382 で決めたこと:**

-   **判定をまとめて返すサブコマンド:** `/runpr` が必要とする判定の結果をまとめて返す呼び出しを `decide` に設ける。
    -   理由: 結果を見ながら順に呼ぶために増える往復を減らすためである。
    -   本書での扱い: 採らない。「要件定義の際に決めたこと」の「方式」の項目にあるとおり、人に確かめて、手順だけで読む案に変えた。
-   **各判定の契約:** 入力が受け付けない形のときに安全側へ倒れる結果を含め、各判定の契約は今と同じに保つ。
    -   理由: レビューの関門の判定を弱めないためである。
    -   本書での扱い: 保つ。`decide` を変えない（F-002）。

**要件定義の際に決めたこと（2026-12-14）:**

-   **プロセス:** 完全プロセスをとる。
    -   除外の判断: 除外の対象ではない。変える箇所はレビューの関門の一部であり（`.claude/commands/_lib/pr-review-escalation.md` の基準 4、[ADR-0013](../../dev/adr/0013-review-setup.md) の決定）、その意味で開発ツールの守りに関わる。ただし、`docs/dev/conventions/requirements_process.md` の「Simple Process」の「Excluded changes」が除外とする信頼境界は、`fixprguard`・`mergepr` と、レビューのスレッドと Bot への依頼の扱い（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の境界）である。本書はそのどれにも触れない。`docs/dev/security.md` の規則と前提も変えず、外部の依存も足さない。
    -   理由: 選んだ時点では、`decide` に新しい呼び出しを足して `runpr.md` も変える案だった。新しい仕組みで複数の構成要素に及ぶので、完全プロセスを推奨し、人もそれを選んだ。その後、方式を手順だけで読む案に変えたが（次の項目）、`runpr.md` の変える箇所はレビューの関門の一部（`.claude/commands/_lib/pr-review-escalation.md` の基準 4）なので、プロセスは変えずに保つ。
    -   ADR: なし。プロセスの選択はこのタスクの中で閉じるためである。
-   **方式:** `decide` を変えず、`runpr.md` の手順で、`merge-gate` の `SKIP none` を COVERAGE の `ALL` と読む（F-001）。
    -   理由: `merge-gate` の契約は、`SKIP none` を「`coverage` なら `ALL`」と定めている（1 章の背景）。そのため、ツールを変えずに、この場合の `coverage` の呼び出しを省ける。PR は 1 本で済み、ツールを先に `main` に入れる順序（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1）も必要ない。
    -   採らなかった案（判定をまとめて返すモードを `decide` に足す）: `SKIP own-fixes` のときの `coverage` と、`merge-reference` の呼び出しも省ける。しかし、新しいモードと 2 本の PR が必要である。まとめたモードで余分に省けるのは、`SKIP own-fixes` の後の `coverage` と、1 回の実行あたり約 0.2 回の `merge-reference` だけで、差は小さい。#1384 が判定をまとめる形を土台にするという理由も考えたが、確かめた根拠はなかった。#1384 は次の 1 手をツールの中で決めるので、ツールの中の関数を直接使えば足りる見込みである。
    -   経緯: 最初は、まとめたモードを足す案を選んだ。自己レビューで、`coverage` の失敗は必ず `merge-gate` の失敗にもなることと、`SKIP none` が `coverage` の `ALL` と同じ意味であることが分かった。そこで人に確かめ直し、手順だけで読む案に変えた。まとめたモードの案で決めた「1 つの判定の失敗をほかの判定に及ぼさない」は、この方式では当てはまらないので外した。
    -   見込み: 減るのは、`merge-gate` が `SKIP none` を返した通過で、続くエスカレーションが求める COVERAGE の 1 回である。1 回省くごとに、起動スクリプトの取り出しと実行の 2 つのコマンドがなくなる。`git fetch origin main`、PR の head の読み取り、`git rev-parse` は残る。`SKIP none` の割合は数えていない。1 回の実行あたりで減る回数は、`coverage` の約 1.2 回（1 章の背景）を超えず、多くの実行で 1 回以下である。issue の「約 9 往復が 1〜2 往復になる」には届かない。
    -   ADR: なし。理由は「ADR の判断」の項目にある。
-   **まとめる範囲:** 状態チェック（`worktree-state`）の呼び出しを減らすことと、起動スクリプトの 3 行の呼び出しを 1 回のコマンドにすることは、本書に含めない（2.3）。
    -   理由: 呼び出しの 6 割を占める状態チェックは、ワーカーの起動の前と終わりと commit の直前という時点に結び付いており、判定とまとめられない。その回数を減らすには状態チェックの規則（[ADR-0050](../../dev/adr/0050-fable-partial-review.md) の決定 6）を、起動の形を変えるには全コマンドの呼び出しの形（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1）を変えることになり、どちらも別の決定だからである。
    -   ADR: なし。
-   **`SKIP none` を使う条件:** エスカレーションは、`merge-gate` に渡した 4 つの値と、そのとき起動スクリプトに渡した `origin/main` のコミットが、エスカレーションが `coverage` に渡すはずの値と、取り直した `origin/main` のコミットにすべて等しいときだけ、`SKIP none` を `ALL` と読む（F-001）。
    -   理由: `origin/main` が動くと、判定の範囲（`origin/main` が届かないコミット）と、ビルドする判定のツールの版が変わりうるためである。人は、HEAD と `origin/main` のコミットが同じときに限る案を選んだ。自己レビューで、COVERAGE は LAST_REVIEWED・PLAN・SIDE にもよると分かったので、それらも等しいことを条件に足した。条件を狭める向きの変更なので、人には確かめ直していない。
    -   ADR: なし。
-   **使い回す箇所:** 同じステップ 3 の通過の中で、`merge-gate` の後に続くエスカレーションだけで使い回す。ステップ 4 のマージの質問のラウンドごとの求め直しと、手動の PR レビューの後にステップ 3 へ戻ったときは、そこで `merge-gate` を呼び直さない限り、今のとおり `coverage` を呼ぶ（F-001）。
    -   理由: ステップ 4 のラウンドは人の答えを待つあいだに何時間も空くことがあり、その間に会話の文脈が圧縮されうる。圧縮後の要約では、たとえば `SKIP own-fixes`（`coverage` なら `PARTIAL <n>`）が `SKIP` と縮められ、`SKIP none` と取り違えて `ALL` と読むおそれがある。そうなると、レビューされていないコミットに「マージ」を推奨しうる。同じ通過の中なら、`merge-gate` の出力は数秒前のツールの結果としてそのまま残っている。数え直しでは `coverage` の呼び出しは 1 回の実行あたり約 1.2 回で、2 回以上呼ぶ実行は少ないので、ステップ 4 まで広げても減る回数はわずかである。
    -   経緯: 2 回目の自己レビューのあと、人に確かめてステップ 4 まで広げた。その理由は、`coverage` が 1 回の実行あたり約 2.6 回呼ばれるという数だった。クロスチェックの部分レビューで、その数が重ねて数えたものだったことと、上の取り違えの危険が分かった。そこで人に確かめ直し、ステップ 3 の同じ通過だけに戻した。
    -   ADR: なし。
-   **出どころの示し方:** `SKIP none` から得た `ALL` は、エスカレーションの推奨と報告で、`coverage` の `ALL` と同じに扱い、出どころを示さない（AC-03）。
    -   理由: 2 つは `merge-gate` の契約のうえで同じ意味であり、要約の形を変える理由がないためである。
    -   ADR: なし。
-   **ADR の判断:** ADR は作らず、更新もしない。
    -   理由: `decide` とその契約を変えず、COVERAGE を判定のツールの出力から決めること（[ADR-0013](../../dev/adr/0013-review-setup.md) の決定）も変えない。ADR-0013 は「判定のツールとその呼び方」をレビューの関門に含めるが、決めているのは、範囲のすべてのコミットをレビューしたかを判定のツールが決め、失敗したときは `PARTIAL` とすることである。`SKIP none` も同じ判定のツールの、契約で `ALL` と同じ意味と定めた出力であり、変わるのは `/runpr` の手順がどちらの出力を読むかだけなので、その決定は変わらない。この取り決めは `runpr.md` のステップ 3 の中で閉じ、後続のタスクを縛らないので、`CLAUDE.md` の「Design decisions (ADR)」の基準で重要な決定に当たらない。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   `/runpr` で、`merge-gate` が `SKIP none` を返した後、同じ入力に対する `coverage` の呼び出しを省く。
-   その際、COVERAGE の値と、`/runpr` の判断の規則を変えない。ただし、次の場合は例外として、今と結果が違いうる。どれも、`merge-gate` と、省いた `coverage` のあいだ（同じ通過の中の数秒）に起きた場合に限る。
    -   今なら `coverage` が一時的な理由（一時ディレクトリが作れないなど）で失敗して COVERAGE が `PARTIAL` になる場合は、成功したときの値である `ALL` になる。
    -   今なら `coverage` の起動スクリプトが終了コード `3`（ビルドできない）を返して手順が止まる場合は、止まらずに進む。
    -   `coverage` の判定は、4 つの値と `origin/main` のコミットのほかに、ref・オブジェクトのデータベース・リポジトリの `info/attributes`・git の設定にもよる（`internal/decide/review_records.go` の冒頭の注記）。これらが変われば、今なら `PARTIAL` になりうる場合に `ALL` になる。

### 2.2. スコープ (In Scope)

-   `runpr.md` のステップ 3 の、マージの前のクロスチェックの冒頭の実行ごとの値の宣言と条件、およびエスカレーションの COVERAGE の記述の変更。
-   `docs/dev/guides/review_system.md` の記述のうち、この変更で正しくなくなるものの修正（[ADR-0013](../../dev/adr/0013-review-setup.md) の決定 2）。

### 2.3. スコープ外 (Out of Scope)

-   **`decide` の変更:** 判定のツールとその契約は変えない（F-002）。判定をまとめて返すモードは足さない（1 章の「方式」）。
-   **`SKIP own-fixes` のときの `coverage`:** COVERAGE の `PARTIAL <n>` の一覧が必要なので、今のとおり呼ぶ。
-   **`merge-reference` の呼び出し:** `_lib/cross-check-review.md` の Entry 5 は変えない。
-   **状態チェック（`worktree-state`）の呼び出しの削減:** 呼び出しの 6 割を占めるが、時点に結び付いた別の規則（ADR-0050 の決定 6）の変更になるので、本書では扱わない。必要なら別の issue にする。
-   **起動スクリプトの呼び出しを 1 回のコマンドにすること:** すべてのコマンドの `decide` の呼び出しの形（`_lib/decide-tool.md` の「The call」）の変更になるので、本書では扱わない。必要なら別の issue にする。
-   **ステップ 4 の COVERAGE の求め直しと、手動の PR レビューの後のステップ 3 への戻り:** 今のとおり `coverage` を呼ぶ（1 章の「使い回す箇所」）。
-   **ステップ 1 の `unreviewed` と、`/runpr` 以外のコマンドの呼び出し:** 変えない。
-   **次の 1 手を返すサブコマンド:** #1384 で扱う。
-   **`docs/dev/security.md`:** 製品のセキュリティの規則と前提は変えない（4.2）。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: `SKIP none` から COVERAGE を読む

ステップ 3 のエスカレーションは、条件がそろえば、同じ通過の中で呼んだ `merge-gate` の `SKIP none` を COVERAGE の `ALL` として使い、`coverage` を呼ばない。ステップ 4 の求め直しは変えない。

**Acceptance Criteria**:
- **AC-01**: ステップ 3 のエスカレーションで次のすべてが成り立てば、COVERAGE を `ALL` とし、`review-records coverage` を呼ばない。
    -   同じステップ 3 の通過の中で、このエスカレーションの前に呼んだ `merge-gate` の出力が、終了コード `0` で、`SKIP none` の 1 行だけである。その間に、ターンの終わりや人の答えの待ちを挟まない。
    -   その `merge-gate` に渡した LAST_REVIEWED・HEAD・PLAN・SIDE が、エスカレーションが `coverage` に渡すはずの値とそれぞれ等しい。
    -   その `merge-gate` の呼び出しで起動スクリプトに渡した `origin/main` のコミットが、エスカレーションが `git fetch origin main` の後に解決した `origin/main` のコミットと等しい。
    -   エスカレーションが今と同じく比べる 2 つの値、PR の head と `git rev-parse HEAD` が等しい。
- **AC-02**: AC-01 の条件のどれかが成り立たないとき、またはそれを確かめるための値（`merge-gate` の出力、渡した値、`origin/main` のコミット）のどれかが、同じ通過の中のツールの結果として一字一句そのまま残っていないとき（会話の要約から読んだ値を含む）は、`SKIP none` を使わず、今のエスカレーションの COVERAGE の手順（`.claude/commands/runpr.md:926-967`）のとおりに COVERAGE を求める。つまり、PR の head と `git rev-parse HEAD` が違うときや、`origin/main` のコミットを解決できないときは、今のとおり `coverage` を呼ばずに COVERAGE を `PARTIAL` と読み、それ以外のときは `coverage` を呼ぶ。
- **AC-03**: AC-01 で `ALL` とした COVERAGE は、エスカレーションの推奨と報告で、`coverage` が `ALL` を出したときと同じに扱い、出どころを示さない。

#### F-002: 判定と判断の規則を変えない

判定のツールと、COVERAGE から推奨を決める規則は変えない。

**Acceptance Criteria**:
- **AC-04**: `decide`（`cmd/decide`・`internal/decide`）と起動スクリプトのファイルを変えない。
- **AC-05**: `runpr.md` の差分は、ステップ 3 のマージの前のクロスチェックの冒頭の実行ごとの値の宣言と条件、およびエスカレーションの COVERAGE の記述のうち、AC-01・AC-02 の条件と、`merge-gate` の結果と使い回しのための値を持っておくこと、およびそれらを説明する文に限る。`docs/dev/guides/review_system.md` の差分は、この変更で正しくなくなる記述の修正に限る。どの記述を直すかは設計で決める（[design_handoff.md](design_handoff.md) の H-03）。`_lib/cross-check-review.md`・`_lib/pr-review-escalation.md`・`_lib/decide-tool.md` の差分はない。
- **AC-06**: 次の規則は今と変えない。
    -   `SKIP none`・`SKIP own-fixes`・`REVIEW`・`WHOLE` の読み方と、それぞれでクロスチェックを走らせるかどうか。
    -   COVERAGE の `ALL`・`PARTIAL <n>`・`PARTIAL`（数なし）の読み方と、推奨への写し方。
    -   `merge-gate` の失敗のとき、クロスチェックを走らせず、COVERAGE を `PARTIAL` と読むこと（AC-01 の 1 つ目の条件は失敗では成り立たない）。この実行で前に `merge-gate` が失敗し、後の呼び出しが `SKIP none` を返したときに、前の失敗による `PARTIAL` の規則（`.claude/commands/runpr.md:955-960`）と AC-01 のどちらが先に立つかは、今の規則の読み方に合わせて `02_architecture.md` で 1 つに決める（[design_handoff.md](design_handoff.md) の H-02）。
    -   PR の head と `git rev-parse HEAD` が違うときは判定を呼ばず、COVERAGE を `PARTIAL` と読むこと。
    -   起動スクリプトの終了コード `3` で止まること。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   往復の回数を減らすのが目的である。AC-01 が成り立つエスカレーションごとに、`decide` の呼び出しが 1 回減る。ほかの場合の呼び出しの回数は変えない。

### 4.2. セキュリティ (Security)

-   `docs/dev/security.md`: N/A。外部のコマンド（`yt-dlp`）・API キー・キャッシュ・LLM API・記事に埋め込む信頼できないテキストのどれにも触れないためである。
-   判定のツールの守り（`origin/main` からビルドし、ブランチのコードで判定しないこと。[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1）は変えない。COVERAGE の `ALL` は、今と同じく `origin/main` からビルドした判定のツールの出力からだけ決まる。違うのは、その出力が新しい呼び出しではなく、セッションの文脈に残っている前の `merge-gate` の出力であることである。その出力は同じ通過の中のツールの結果としてだけ使い、作業ツリーやブランチのコードが書き換えられるファイルには置かず、そう確かめられないときは使わずに今の手順で COVERAGE を求める（AC-02）。ブランチが判定を変えられないという ADR-0014 の決定 1 の守りは、これで保たれる。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   AC-01 の条件を確かめられないときは、すべて `SKIP none` を使わず、今の手順で COVERAGE を求める側に倒す（AC-02）。2.1 の例外を除き、誤って `ALL` とすることはない。

### 4.4. 互換性 (Compatibility)

-   Claude Code・Antigravity CLI・OpenCode のどのハーネスで `/runpr` を走らせても、同じ手順をとる。
-   `decide` を変えないので、ツールと文書の版の順序の制約はない。

### 4.5. 保守性 (Maintainability)

-   `SKIP none` と `ALL` が同じ意味であることの正本は、`internal/decide/review_records.go` の冒頭の注記の `merge-gate` の契約である。`runpr.md` はそれを写さずに指す。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   `merge-gate` の契約の「`SKIP none` なら `coverage` は `ALL`」（`internal/decide/review_records.go:475-477`）に依存する。この契約を変えるタスクは、`runpr.md` の本書の取り決めも確かめる。

## 6. 用語集 (Glossary)

用語は `docs/translation_glossary.md` と統一する。本書で使う主な用語は次のとおりである。

-   **判定のツール:** `decide`。手順が `origin/main` からビルドして走らせる main ビルド型ツール。
-   **起動スクリプト:** `.claude/commands/_lib/decide-launcher.sh`。
-   **マージの前のクロスチェック:** `/runpr` がマージの質問の前に行うクロスチェックの部分レビュー（`_lib/cross-check-review.md` の「Entry 5: merge gate」）。
-   **状態チェック:** レビューのワーカーの前後で `worktree-state` が測る作業ツリーの状態の比べ（`_lib/cross-check-review.md` の「The state check」）。

## 変更履歴

- 2026-12-14 承認（isseis、#1415）
