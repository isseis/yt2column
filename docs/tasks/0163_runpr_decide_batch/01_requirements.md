# 要件定義書：/runpr が呼ぶ decide の判定を 1 回の呼び出しにまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-12-14 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`/runpr` のステップ 3 が判定のツール（`decide`）から得る判定を、同じ HEAD と同じ `origin/main` のコミットに対して 1 回の呼び出しで得るための要件を定める。具体的には、次の 3 点を定める。

-   `review-records` の `merge-gate`・`coverage`・`merge-reference` の 3 つの判定の結果を、1 回の起動でまとめて返す呼び出し（以下、まとめた判定）を `decide` に足す。
-   まとめた判定の判定ごとの結果と契約は、今の単独のモードと同じにする。
-   `runpr.md` のステップ 3 と、`_lib/cross-check-review.md` の「Entry 5: merge gate」の呼び出しを、まとめた判定に切り替える。

対応 issue: [#1382](https://github.com/isseis/yt2column/issues/1382)（親 issue: [#1379](https://github.com/isseis/yt2column/issues/1379)。関連: [#1380](https://github.com/isseis/yt2column/issues/1380)・[#1384](https://github.com/isseis/yt2column/issues/1384)）

**背景:**

親 issue #1379 は、過去の `/runpr` のトランスクリプトを集計し、所要時間の大半がモデルの往復の積み重ねであることを示した。その原因の 1 つとして、#1382 は「`decide` を 1 回の `/runpr` あたり約 9 回呼ぶ」ことを挙げる。今の呼び出し方には、次の性質がある。

-   **`/runpr` が `decide` を呼ぶ箇所:** 次の表のとおりである。どの呼び出しも、起動スクリプトを `origin/main` から取り出して走らせる 3 行の形をとる（`.claude/commands/_lib/decide-tool.md:33-41`）。

    | 場面 | 呼ぶもの | 場所 |
    |---|---|---|
    | ステップ 1 の PR の作成（単独の変更の PR を作るときだけ） | `review-records unreviewed` | `.claude/commands/runpr.md:282-291` |
    | ステップ 3 のマージの前のクロスチェックの条件 | `review-records merge-gate` | `.claude/commands/runpr.md:862-880` |
    | ステップ 3 のマージの前のクロスチェックの中（`reference` の行ごと） | `review-records merge-reference` | `.claude/commands/_lib/cross-check-review.md:756-779` |
    | ステップ 3 のエスカレーションの COVERAGE | `review-records coverage` | `.claude/commands/runpr.md:926-967` |
    | 上位モデルのワーカーの起動の前と終わり、その後の commit の直前（エスカレーションとマージの前のクロスチェック） | `worktree-state`（状態チェック） | `.claude/commands/_lib/decide-tool.md:134-191`、`.claude/commands/_lib/pr-review-escalation.md` の Procedure の 2 |

-   **呼び出しの内訳:** この作業の機械に残る Claude Code の `/runpr` の 43 回の実行の記録を、2026-12-14 に数えた。起動スクリプトの実行は計 425 回（1 回の実行あたり約 10 回）で、内訳は次のとおりだった。

    | 呼ぶもの | 回数 | 1 回の実行あたり |
    |---|---|---|
    | `worktree-state` | 255 | 約 5.9 |
    | `review-records coverage` | 113 | 約 2.6 |
    | `review-records merge-gate` | 48 | 約 1.1 |
    | `review-records merge-reference` | 9 | 約 0.2 |

-   **`merge-gate` と `coverage` の関係:** 2 つのモードは同じ 4 つの引数（LAST_REVIEWED・HEAD・PLAN・SIDE）をとり、「見たと分からないコミット」を 1 つの関数で判定する（`internal/decide/review_records.go:464-492`）。`merge-gate` は、`reference` の行を出すときに、その merge コミットについて `merge-reference` と同じ計算をしている（`internal/decide/review_records.go:509-514`）。
-   **呼び出しの順序:** ステップ 3 は、マージの前のクロスチェックの条件を順に調べ、最後の条件として `merge-gate` を呼ぶ（`.claude/commands/runpr.md:842-880`）。クロスチェックが走ると、その commit を push してステップ 3 の始めに戻る（`.claude/commands/runpr.md:909-915`）。走らないときは、続くエスカレーションで `git fetch origin main` を取り直し、`coverage` を呼ぶ（`.claude/commands/runpr.md:926-945`）。COVERAGE は head が変わるたびに求め直す（`.claude/commands/runpr.md:917-925`）。
-   **失敗の扱い:** 3 つのモードは、失敗すると決まった安全側の出力（`coverage` は `PARTIAL`、`merge-gate` と `merge-reference` は `FAIL`）を書いて終了コード `1` を返す（`internal/decide/review_records.go:633-660`）。`/runpr` は、`merge-gate` の失敗をクロスチェックを走らせない理由とし、そのときの COVERAGE を `PARTIAL` と読む（`.claude/commands/runpr.md:873-877`・`:955-960`）。Entry 5 の中の `merge-reference` の失敗も、`merge-gate` の失敗と同じに扱う（`.claude/commands/_lib/cross-check-review.md:774-779`）。起動スクリプトの終了コード `3`（ビルドできない）では手順を止める（`.claude/commands/_lib/decide-tool.md:86-115`）。
-   **契約を変える順序:** 判定のツールは `origin/main` からビルドされ、手順はブランチの文書を読む。そのため、ツールと文書を同じ PR で変えると、その PR 自身の手順が判定を得られない。契約を変えるときは、ツールを先に `main` に入れる（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1）。

**本書の記述範囲:** 本書は、次の事項を定める。

-   まとめた判定が返す判定と、その入力。
-   判定ごとの結果、1 つの判定の失敗がほかの判定に及ぼす影響、全体の失敗の読み方。
-   単独のモードの扱い。
-   `runpr.md` のステップ 3 と Entry 5 で切り替える呼び出しと、まとめて求めた COVERAGE を使い回す条件、変えないこと。

次の事項は `02_architecture.md` で決める。

-   まとめた判定を `review-records` の新しいモードにするか別のサブコマンドにするか、その名前、出力の形、終了コード。
-   ステップ 3 のどの位置でまとめた判定を呼ぶか、使い回しの条件をどう確かめるか。
-   3 つの判定を重ねて計算しない作りと、呼び出し箇所を固定しているガードのテストの直し方。

設計へ引き継ぐ論点は [design_handoff.md](design_handoff.md) に申し送る。

**issue #1382 で決めたこと:**

-   **判定をまとめて返すサブコマンドを設ける:** `/runpr` が必要とする判定の結果をまとめて返す呼び出しを `decide` に設ける。
    -   理由: 結果を見ながら順に呼ぶために増える往復を減らすためである。
-   **各判定の契約を変えない:** 入力が受け付けない形のときに安全側へ倒れる結果を含め、各判定の契約は今と同じに保つ。
    -   理由: レビューのゲートの判定を、まとめることで弱めないためである。

**要件定義の際に決めたこと（2026-12-14）:**

-   **プロセス:** 完全プロセスをとる。
    -   除外の判断: 除外の対象ではない。`fixprguard` と `mergepr` を変えず、レビューのスレッドと Bot への依頼の扱い（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の境界）にも触れないためである。`docs/dev/security.md` の規則と前提も変えず、外部の依存も足さない。
    -   理由: `decide` に新しい判定の呼び出しを足し、`runpr.md` のステップ 3 と Entry 5 も変える。どちらもレビューのゲートの一部である（`.claude/commands/_lib/pr-review-escalation.md` の基準 4）。さらに、ツールを先に `main` に入れる順序（1 章の背景）のため、実装は少なくとも 2 本の PR に分かれる。新しい仕組みを作り、複数の構成要素に及ぶので、完全プロセスを推奨し、人もそれを選んだ。
    -   ADR: なし。プロセスの選択はこのタスクの中で閉じるためである。
-   **まとめる範囲は 3 つの判定に限る:** まとめた判定は、`merge-gate`・`coverage`・`merge-reference` の 3 つを返す（F-001）。状態チェック（`worktree-state`）の呼び出しを減らすことと、起動スクリプトの 3 行の呼び出しを 1 回のコマンドにすることは、本書に含めない（2.3）。
    -   理由: 呼び出しの 6 割を占める状態チェックは、ワーカーの起動の前と終わりと commit の直前という時点に結び付いており、判定とまとめられない。その回数を減らすには状態チェックの規則（[ADR-0050](../../dev/adr/0050-fable-partial-review.md) の決定 6）を、起動の形を変えるには全コマンドの呼び出しの形（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1）を変えることになり、どちらも別の決定だからである。
    -   見込み: 3 つの判定をまとめて減るのは、1 回の実行あたり 1 回ほど（約 10 回から約 9 回）と見込む（1 章の背景の内訳からの概算で、実測ではない）。クロスチェックが走ると push で head が変わり、その後の COVERAGE は別の呼び出しになるためである。issue の「約 9 往復が 1〜2 往復になる」には届かない。それでもまとめるのは、#1384（次の 1 手を返すサブコマンド）が、判定をまとめて得る形を土台にするためである。
    -   ADR: なし。理由は「ADR の判断」の項目にある。
-   **判定ごとに独立させる:** まとめた判定の中で 1 つの判定が失敗しても、ほかの判定は単独のモードのときと同じ結果を返す（F-002）。
    -   理由: 今の別々の呼び出しと同じ結果になり、「各判定の契約を変えない」という issue の決定に合うためである。1 つでも失敗したらすべてを安全側にする案は、今より厳しくなり、たとえば `merge-reference` の失敗だけで COVERAGE の `ALL` を捨てることになる。`merge-gate` の失敗を COVERAGE の `PARTIAL` と読む `/runpr` の今の規則（1 章の背景）は、呼び出し側の規則として残る（AC-12）。
    -   ADR: なし。
-   **COVERAGE を使い回すのは、HEAD と `origin/main` のコミットがどちらも同じときに限る:** エスカレーションは、まとめた判定の COVERAGE を、HEAD と、取り直した `origin/main` のコミットが、どちらもまとめた判定を求めたときと同じときだけ使い、違えば求め直す（F-004）。
    -   理由: `origin/main` が動くと、判定の範囲（`origin/main` が届かないコミット）と、ビルドする判定のツールの版が変わりうるためである。HEAD が同じなら使い回す案は呼び出しが減るが、判定の入力と版が呼んだときとずれうる。
    -   ADR: なし。
-   **ADR の判断:** ADR は作らず、更新もしない。
    -   理由: 3 つの判定の契約と、それを決める [ADR-0013](../../dev/adr/0013-review-setup.md)・[ADR-0050](../../dev/adr/0050-fable-partial-review.md) の決定を変えない。判定のツールを `origin/main` からビルドすること、ビルドできないときに止まること、ツールを先に `main` に入れることなど、[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1 にも従う。呼び出しをまとめる取り決めは `decide` と `/runpr` のステップ 3 の中で閉じるので、`CLAUDE.md` の「Design decisions (ADR)」の基準で重要な決定に当たらない。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   `/runpr` のステップ 3 で、同じ HEAD と同じ `origin/main` のコミットに対する `review-records` の判定を、1 回の `decide` の呼び出しで得る。
-   その際、各判定の結果と安全側の結果、`/runpr` の判断の規則を変えない。

### 2.2. スコープ (In Scope)

-   `decide` への、まとめた判定の追加と、その契約の注記。
-   `runpr.md` のステップ 3 と、`_lib/cross-check-review.md` の「Entry 5: merge gate」の呼び出しの切り替え。
-   `_lib/decide-tool.md` の契約の置き場所の一覧と、`_lib/pr-review-escalation.md` の基準 4 が挙げるレビューのゲートの一覧の更新（まとめた判定がそこに含まれない形になるときだけ）。
-   呼び出し箇所を固定しているガードのテストの更新。

### 2.3. スコープ外 (Out of Scope)

-   **状態チェック（`worktree-state`）の呼び出しの削減:** 呼び出しの 6 割を占めるが、時点に結び付いた別の規則（ADR-0050 の決定 6）の変更になるので、本書では扱わない。必要なら別の issue にする。
-   **起動スクリプトの呼び出しを 1 回のコマンドにすること:** すべてのコマンドの `decide` の呼び出しの形（`_lib/decide-tool.md` の「The call」）の変更になるので、本書では扱わない。必要なら別の issue にする。
-   **ステップ 1 の `unreviewed`:** ほかの判定と同じ時点で呼ばないので、まとめても往復は減らない。今のまま残す。
-   **`/runpr` 以外のコマンドの呼び出し:** `_lib/task-pr-handoff.md` の Part B（`coverage`・`cross-check-fixes`）と、`_lib/cross-check-review.md` の「The merge check」（`merge-reference`）は変えない。
-   **各判定の規則:** 何を見たと数えるか、`SKIP`・`REVIEW`・`WHOLE` の選び方、`merge-reference` の場所の求め方は変えない（F-002）。
-   **`/runpr` の判断の規則:** 判定の結果から何を決め、何を示すかは変えない（AC-12）。
-   **次の 1 手を返すサブコマンド:** #1384 で扱う。
-   **`docs/dev/security.md`:** 製品のセキュリティの規則と前提は変えない（4.2）。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 3 つの判定をまとめて返す

まとめた判定は、1 回の起動で、`merge-gate`・`coverage`・`merge-reference` の 3 つの判定の結果を返す。

**Acceptance Criteria**:
- **AC-01**: まとめた判定は、`merge-gate` モードと同じ 4 つの引数（LAST_REVIEWED・HEAD・PLAN・SIDE）を、同じ文法と検査で受け付ける。1 回の起動で、次の結果をすべて標準出力に書く。
    -   その引数に対する `merge-gate` の結果。
    -   同じ引数に対する `coverage` の結果。
    -   `merge-gate` の結果にある `reference <M>` の行のそれぞれについて、その `M` と、引数の HEAD に対する `merge-reference` の結果。
- **AC-02**: `merge-gate` の結果に `reference` の行がないとき（`SKIP`・`FAIL` のとき、`REVIEW` か `WHOLE` で `reference` の行がないとき）、`merge-reference` の結果は 1 つも持たない。
- **AC-03**: 呼び出し側は、標準出力だけから、判定ごとに、その判定の結果と、その判定が失敗したかどうかを読み取れる。判定の結果の文字列（`ALL`・`PARTIAL <n>`・`SKIP none`・`REVIEW ...`・`CHANGED <n>` などの行）は、単独のモードの出力と同じ形で読み取れる。

#### F-002: 判定ごとの結果と契約は単独のモードと同じ

各判定の結果と契約は、単独のモードと変えない。1 つの判定の失敗は、ほかの判定の結果を変えない。

**Acceptance Criteria**:
- **AC-04**: 同じリポジトリの状態、同じ `origin/main` のコミット、同じ引数に対して、まとめた判定の中の各判定の結果は、単独のモードが標準出力に書く内容と同じである。失敗したときの安全側の出力（`coverage` の `PARTIAL`、`merge-gate` と `merge-reference` の `FAIL`）も含む。
- **AC-05**: 1 つの判定が失敗しても、ほかの判定の結果は AC-04 のとおりである。ただし、`merge-gate` が失敗したときは AC-02 のとおり `merge-reference` の結果を持たない。
- **AC-06**: 引数が受け付けない形のとき（4 つでない、SIDE が `heavy`・`light` でない、ID の形が違うなど）は、どの判定も単独のモードなら失敗するので、すべての判定が失敗した結果になる。
- **AC-07**: まとめた判定が読む入力は、3 つのモードが読むものだけである（コミットのメッセージ、計画書、`_context.md`、git の出力、PR が変えたファイルの中身）。各入力の受け付ける形、件数と大きさの上限、拒否の規則は、単独のモードと同じであり、受け付けない入力を直して受け付けることはしない。新しく読む入力はない。
- **AC-08**: 出力に、PR が変えたファイルの行の中身を書かない（`merge-reference` が今も書かないのと同じ）。標準エラーの診断は、単独のモードが書くものと同じ種類に限る。

#### F-003: 単独のモードを残す

**Acceptance Criteria**:
- **AC-09**: `review-records` の `coverage`・`merge-gate`・`merge-reference` と、ほかのモードとサブコマンドは残る。引数・出力・終了コードを変えない。理由は、`/runpr` 以外のコマンドがこれらを呼び（2.3）、手順が読むブランチの文書が古い呼び出しの形のままでも判定を得られなければならないためである（5 章）。

#### F-004: `/runpr` のステップ 3 の切り替え

`runpr.md` のステップ 3 と Entry 5 は、まとめた判定から 3 つの判定を得る。

**Acceptance Criteria**:
- **AC-10**: ステップ 3 は、マージの前のクロスチェックの条件の `merge-gate` を、まとめた判定から得る。Entry 5 は、`reference` の行の `merge-reference` を、同じまとめた判定の結果から得て、単独の `merge-reference` を呼ばない。
- **AC-11**: エスカレーションは、COVERAGE を求めるとき、次の 2 つがどちらも成り立てば、まとめた判定の `coverage` の結果を使い、呼び出しをしない。
    -   ステップ 3 が今と同じく比べる HEAD（`git rev-parse HEAD` と PR の head が等しいこと）が、まとめた判定に渡した HEAD と同じである。
    -   エスカレーションが取り直した `origin/main` のコミットが、まとめた判定を求めたときのコミットと同じである。

    どちらかが違うとき、またはそのステップ 3 の通過でまとめた判定をまだ求めていないとき（マージの前のクロスチェックの、`merge-gate` より前の条件で止まったときなど）は、COVERAGE を新しく求める。
- **AC-12**: 次の規則は今と変えない。
    -   `SKIP none`・`SKIP own-fixes`・`REVIEW`・`WHOLE` の読み方と、それぞれでクロスチェックを走らせるかどうか。
    -   COVERAGE の `ALL`・`PARTIAL <n>`・`PARTIAL`（数なし）の読み方と、推奨への写し方。
    -   `merge-gate` の失敗と、Entry 5 の入力（`merge-reference` を含む）を作れなかったことを、クロスチェックを走らせない理由とし、COVERAGE を `PARTIAL` と読むこと。
    -   HEAD と PR の head が違うときは判定を呼ばず、COVERAGE を `PARTIAL` と読むこと。
    -   起動スクリプトの終了コード `3` で止まること。
- **AC-13**: `runpr.md` と `_lib/cross-check-review.md` の差分は、`decide` の呼び出しの形、判定の結果を読む場所、AC-11 の使い回しの条件、およびそれらを説明する文に限る。
- **AC-14**: ステップ 3 の 1 回の通過で、同じ HEAD と同じ `origin/main` のコミットに対する `review-records` の呼び出しは、多くても 1 回である。

#### F-005: 契約と手順の文書

**Acceptance Criteria**:
- **AC-15**: まとめた判定の引数・出力・終了コード・入力・失敗は、今のモードと同じく、そのソースの冒頭の注記に書かれ、`_lib/decide-tool.md` の「The contract」の一覧から辿れる。
- **AC-16**: `_lib/pr-review-escalation.md` の基準 4 が挙げるレビューのゲートに、まとめた判定が含まれる（`review-records` のモードにするなら今の記述のままで含まれる）。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   往復の回数を減らすのが目的で、1 回の呼び出しの所要時間は求めない。3 つの判定はどれも手元の git の読み取りだけで、ネットワークに触れない。
-   まとめた判定は、`merge-gate` と `coverage` が共有する判定を 2 回計算しないことが望ましい。作りは設計で決める（[design_handoff.md](design_handoff.md) の H-03）。

### 4.2. セキュリティ (Security)

-   `docs/dev/security.md`: N/A。外部のコマンド（`yt-dlp`）・API キー・キャッシュ・LLM API・記事に埋め込む信頼できないテキストのどれにも触れないためである。
-   判定のツールの守りは変えない：`origin/main` から解決したコミットのツリーだけからビルドし、作業ツリーとブランチのコードをビルドしない。ファイルを書かず、ネットワークに触れない（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1）。
-   コミットのメッセージと PR が変えたファイルは、ブランチに書ける人が書いた信頼できない入力である。その扱いは AC-07・AC-08 のとおり単独のモードと同じで、`CLAUDE.md` の「Declare, don't infer」の判定のツールの例外の範囲を広げない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   起動スクリプトの終了コード `2`（起動か実行の失敗）と、決まった形でない出力は、すべての判定の失敗として読む（各判定の安全側の結果）。終了コード `3` は、今のとおり手順を止める（`.claude/commands/_lib/decide-tool.md:86-115`）。

### 4.4. 互換性 (Compatibility)

-   単独のモードを残すので（F-003）、古い `runpr.md` を持つブランチの手順も、新しい `origin/main` のツールで判定を得られる。
-   Claude Code・Antigravity CLI・OpenCode のどのハーネスで `/runpr` を走らせても、同じ呼び出しの形をとる。

### 4.5. 保守性 (Maintainability)

-   判定の規則は、単独のモードとまとめた判定で 1 か所に置き、写さない。AC-04 の「単独のモードと同じ」をテストで比べられるようにする。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   ツールを先に `main` に入れる（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1）。`runpr.md` と Entry 5 の切り替え（F-004）は、まとめた判定が `origin/main` に入った後の PR で行う。
-   `decide` はプロトコル番号を持たない main ビルド型ツールである（`docs/dev/conventions/dev_tools.md`）。

## 6. 用語集 (Glossary)

用語は `docs/translation_glossary.md` と統一する。本書で使う主な用語は次のとおりである。

-   **判定のツール:** `decide`。手順が `origin/main` からビルドして走らせる main ビルド型ツール。
-   **起動スクリプト:** `.claude/commands/_lib/decide-launcher.sh`。
-   **マージの前のクロスチェック:** `/runpr` がマージの質問の前に行うクロスチェックの部分レビュー（`_lib/cross-check-review.md` の「Entry 5: merge gate」）。
-   **状態チェック:** レビューのワーカーの前後で `worktree-state` が測る作業ツリーの状態の比べ（`_lib/cross-check-review.md` の「The state check」）。
-   **まとめた判定:** 本書が足す、`merge-gate`・`coverage`・`merge-reference` の結果を 1 回の起動で返す `decide` の呼び出し。名前は設計で決める。
