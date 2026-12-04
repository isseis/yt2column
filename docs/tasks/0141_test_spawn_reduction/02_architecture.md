# アーキテクチャ設計書：CPU 時間の大きいテストで、子プロセスの起動を減らす

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-04 |
| Review date | - |
| Reviewer | - |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。F-NNN・AC-NN は要件書の項番を指す。

-   **確かめたコミット:** 既存のファイルについての記述は、選定のコミット `bfa5a595`（2.1）のファイルで確かめた。`file:line` は、このコミットの行番号を指す。
-   **申し送り:** 要件の起草で設計に申し送られた事項（[design_handoff.md](design_handoff.md) の H-01〜H-08）への対応は、付録 A にまとめる。
-   **計測の機械:** 本書の計測は、すべて次の機械で行った。
    -   **機械:** Apple M3 Pro（12 コア）、macOS 26.6.2（Darwin 25.6.0、arm64）。
    -   **ツール:** Go 1.27.1。`PATH` の最初の git は `/Library/Developer/CommandLineTools/usr/bin/git`（2.50.1、Apple Git-155）で、xcrun のスタブではない。`PATH` の bash は `/opt/homebrew/bin/bash`（5.3.15）、`/bin/bash` は 3.2.57 である。
    -   **`GOMAXPROCS`:** 設定しない。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **起動の数を減らす:** CPU 時間を減らす手段は、子プロセスの起動の数を減らすことだけにする。並列の度合いは下げない（AC-16）。起動 1 回あたりの費用を下げる手段（起動を代わりに行う小さなプロセスを置く、など）も採らない（9 章）。要件書は、起動を 1 つも減らさずに目標に届く手段を、issue の目的に反するとして退けているためである（要件書 1 章の「並列の度合いを下げる手段は許さない」）。
-   **テストの側を先に減らす:** 費用が大きく危険の小さいテストの側から減らす。ツールの側は、人が選んだ 3 つのツール（`decide`・`mergepr`・`fixprguard`）の内部だけを変える。契約（引数・出力・終了コード）は変えない（1.2 の決定 3・4）。
-   **守りの読み直しは消さない:** ツールの中で減らすのは、次の 2 つだけである。
    -   **1 回の実行の中の重複:** 1 回のサブコマンドの実行の中で、間に結果を変えうるもの（コミット、hook、ビルド、ネットワークの待ち、ほかのサブコマンド）を挟まない同じ読み取りの繰り返し。
    -   **まとめられる読み取り:** 同じ情報を 1 回の起動で返せる読み取りの組。

    サブコマンドの間や、コミット・hook・ビルドの前と後の読み直しは、守り（AC-20）なので残す。
-   **証拠は機械で取る:** 検証の強度は、次の 4 つで確かめる（3.4）。名前の集まり（AC-10）、カバレッジ（AC-11・AC-12・AC-17）、ツールの振る舞いの差分（AC-17）、壊したときの失敗（AC-13・AC-17・AC-20）。期待する出力を読むことは、PR のレビューに残す（要件書 4.5）。
-   **計測の手順は 1 つにする:** 選定・見込み・F-002 の判定・起動の内訳は、すべて `_checks/measure.sh` の同じ手順で測る（2.1、3.4）。

### 1.2. 設計の際に決めたこと（2026-12-04）

本節が使う語は 1.3 で定義する。

人間のレビュアーが決めたもの:

1.  **計測の手順（H-01）:** パッケージごとのテストのバイナリを先に `go test -c` でビルドし、その実行だけを `/usr/bin/time -l` で測る。パッケージの準備の費用は、関数を 1 つも選ばない実行（`-test.run '^$'`）で別に測る。
    -   **理由:** ファイルごとに `go test` を走らせると、そのたびにテストのバイナリのリンク（約 2 コア秒）が入り、テストを変えないファイルの値も揺れる。
    -   **採らなかった案:** ファイルごとに `go test -run` を走らせ、リンクも含めて測る案。
    -   **ADR:** なし。このタスクの計測の手順で、このタスクの中で閉じる。
2.  **起動元の見分け方（H-02）:** `PATH` に置いた記録用のラッパーで、起動したコマンドの種類を数える。起動元は、テストのバイナリの実行トレース（`-test.trace`）の、起動ごとのスタックで分ける（2.2）。
    -   **理由:** `fixprguard`・`mergepr`・`decide` は、テストと同じプロセスの中で関数として呼ばれる。そのため、`PATH` の記録だけでは起動元を見分けられない。スタックなら、起動を呼んだコードのファイルで分けられる。
    -   **採らなかった案:** テストの補助の関数の側で起動を数える案。補助の関数を変えることになり、計測のためにテストを変える。
    -   **ADR:** なし（同上）。
3.  **対象のファイル（AC-02）:** 選定の規則が選んだ 13 ファイルのすべてを対象にする。規則は、上限の 10 ファイルを超えた（2.1）。
    -   **理由:** 規則のとおりに選んだので、要件書は変わらない。上限は範囲が際限なく広がるのを防ぐためのもので、13 は有限である。小さいファイルは、変えずに残してもよい。
    -   **採らなかった案:** 境目までの 9 ファイルにする案（AC-02 の決定の変更になる）と、設計を始めずに選び方を見直す案。
    -   **ADR:** なし。このタスクの範囲で、ほかのタスクを縛らない。
4.  **目標の値（AC-04）:** 70% のままにする。見込みは約 68% である（2.3）。
    -   **理由:** `decide` の内部も変えれば、見込みが目標に届く。届かないときは、AC-06 のとおり、最後の実装の PR の前に止まって諮る。
    -   **採らなかった案:** 75% に緩める案と、80% に緩める案。どちらも要件書の決定の変更になる。
    -   **ADR:** なし。このタスクの目標で、ほかのタスクを縛らない。
5.  **変えるツール（AC-05、要件書 1 章の「ツールごとに、変えてよい範囲を分ける」）:** `decide`（内部だけ）・`mergepr`・`fixprguard` の内部を変える。ほかの開発ツールは変えない（2.4）。変えないのは、`testsplit`・`coveragecompare`・`fixprroute`・cross-check の状態チェックの手順の文書のスクリプト・`make deadcode` の手順である。
    -   **理由:** 3 つのツールで、ツールの側の起動の 9 割を占める（2.2）。`testsplit` は見込みが約 -10 コア秒あるが、ほかの開発ツールを変える費用（守りの一覧と証拠）に見合わない。目標に届かないときの予備にする（9 章）。
    -   **ADR:** なし。このタスクの手段の範囲で、ツールの契約を変えない。
6.  **`mergepr`・`fixprguard` の契約:** 変えない。プロトコル番号も上げない。
    -   **理由:** 内部の変更だけで見込みが目標に届く。プロトコル番号を上げると、利用者の入れ直しと、手順の文書の変更が要る。
    -   **採らなかった案:** 効果が大きければ契約も変える案。
    -   **ADR:** なし。既存の契約を保つだけである。
7.  **契約の読み方（要件書 1 章の「契約の定め方」）:** 子プロセスの数と種類は、契約に含めない。ただし、契約を変えない変更でも、ツールがリポジトリ・ref・ファイルに残す結果は変えない。また、ネットワークに触れるコマンドの種類と呼び方を変える変更は、契約を変える変更として扱う。
    -   **理由:** 起動を減らす変更のたびにプロトコル番号を上げないで済む。一方、`CLAUDE.md` の「Tool Execution Safety」はコマンドの種類ごとにネットワークの操作を承認しているので、その範囲は契約として保つ。
    -   **採らなかった案:** この読み方を、このタスクの文書だけに書く案。
    -   **ADR:** [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) を更新した（決定 3）。インストール型ツール全般の契約の読み方で、後のタスクも縛るためである。規約の本文は [dev_tools.md](../../dev/conventions/dev_tools.md) の Rule 4 に足した。
8.  **`decide` の変え方:** オブジェクトの読み取りを、`decide` の 1 回の実行ごとに 1 つの `git cat-file --batch` のプロセスにまとめる（3.2.1）。
    -   **理由:** 1 回の実行の中の同じ読み取りの重複は 1 割に満たない（2.4）。覚えておくだけでは、ほとんど減らない。
    -   **採らなかった案:** 同じ問い合わせを覚えておくだけにする案。約 -5 コア秒で、目標に届かない見込みになる。
    -   **ADR:** なし。ツールの中で閉じる実装の選択で、0137 の決定（replace ref と graft を無視する、git の失敗を契約の失敗として扱う）は保つ。
9.  **`decide_launcher_test.go` のビルド:** 起動スクリプトは変えない。空のキャッシュでのビルドを確かめる対象にしないケースだけ、パッケージで 1 回温めたビルドキャッシュを、ケースの実行の ID の場所に写して使う（3.1.3）。
    -   **理由:** 実測で、本物の `decide` のビルドは、空のキャッシュで 10.6 コア秒かかった。写したキャッシュでは 0.47 コア秒で、写す費用は 0.22 コア秒だった（2.3）。キャッシュの隔離を確かめるケースは、空のキャッシュのまま残すので、0137 の隔離（H-06）は弱めない。
    -   **採らなかった案:** 変えない案。約 50 コア秒が減らず、目標に届かない。
    -   **ADR:** なし。テストの作りで、起動スクリプトとその決定（ADR-0014 の決定 1 のビルドキャッシュ）を変えない。
10. **`fixprguard` の push 先の読み方:** すでに読んだ `git config --list --show-origin -z` の出力から push 先を求め、`git config --get` を使わない（3.2.3）。
    -   **理由:** `fixprguard` で最も多い起動元である（`worktree_flow_test.go` で 724 回）。push 先は、基準と比べ終えた一覧から読むことになるので、今より厳しくなる。
    -   **採らなかった案:** 状態を確かめるだけの実行（`finish`・`check`）では push 先を求めない案（案 A′）。新しい読み取りはないが、減り方が小さい（約 -7 コア秒）。
    -   **ADR:** なし。ツールの中で閉じる。`CLAUDE.md` の「Declare, don't infer」の `internal/gitstate` の例外の文は、実装の PR で広げる。

設計で決めたもの（人間のレビュアーに諮らず、理由とともに記す。PR のレビューで確かめる）:

-   **`mergepr` の変え方:** 3 つの手段を採る（3.2.2）。
    -   1 回の実行の中で、名前の変わったパスの集まりを 1 回だけ求めて渡す。
    -   両側で変わったパスの集まりを、名前の変わったパスを読んだ `diff-tree -M` の出力から求める。
    -   オブジェクトの ID ごとの blob を、1 回の実行の中で覚えておく。

    `rev-parse` の 1 回の呼び出しにまとめる案（受け付ける出力の形を広げ、例外の文を直す要がある）と、`show-ref` をまとめる案（`refCommit` の読み方の守りに触れる）は、効果が小さいので採らない。ADR: なし。ツールの中で閉じる。
-   **履歴を作る補助を共有する:** `mergepr` のテストの `git fast-import` の補助（`internal/mergepr/test_helpers_git.go:572`）を、テストだけの新しいパッケージ `internal/fastimporttest` へ移す。`internal/devscripts`・`internal/fixprroute`・`internal/fixprguard`・`internal/coveragecompare` のフィクスチャも、これで履歴を作る（3.1.1）。理由: 5 つのパッケージが同じ書き出しを要るので、写さずに共有する（`CLAUDE.md` の「DRY」）。ADR: なし。テストのコードの置き場所で、製品のコードはこのパッケージに依らない。
-   **ツールの振る舞いの差分の確かめ方（H-08）:** 変えるのは読み取りだけで、書き込みとネットワークのコマンドの経路は変えない（3.2 の各節）。そのうえで、コミットの前と後で、書き込みかネットワークに当たるコマンドの並びを比べる（3.4.4）。ADR: なし。このタスクの確かめの手順である。
-   **ツールのコミットのカバレッジの比べ方（H-07）:** 関数ごとに、テストから実行されない文の数を比べる一時スクリプトを置く（3.4.3）。ADR: なし（同上）。

### 1.3. 用語

本書は、要件書 6 章の用語を同じ意味で使う。ほかに次の用語を使う。

-   **起動:** 子プロセスを 1 つ始めること。`fork` と `exec` の組を 1 回と数える。
-   **起動元の区分:** 実行トレースのスタックで決める、起動の分け方（2.2）。
    -   **テスト:** テストのコードが起動したもの（フィクスチャの組み立てや、状態の確かめ）。
    -   **ツール:** 検証の対象のツールのコードが起動したもの。テストが渡した実行の手段を通したものも含む。
    -   **共有の準備:** `internal/snapshottest` の共有の状態か、`TestMain` が作るものの中で起動したもの。
-   **1 回の実行:** ツールのサブコマンドを 1 回呼んでから返るまで。`decide` では、`decide.Run` の 1 回の呼び出しを指す。
-   **読み直し:** 前に読んだ状態を、間に何かが起きた後に読んで比べること。守りの一種である（AC-20）。
-   **まとめた読み取り:** 複数の読み取りの問いに、1 つの起動で答えること。`decide` の `cat-file --batch` が当たる。
-   **温めたキャッシュ:** `decide` の起動スクリプトが 1 回ビルドした後の、実行ごとのビルドキャッシュのディレクトリ。

### 1.4. 概念モデル

テストのファイル、ツール、子プロセス、計測の関係を示す。実線の矢印 A → B は「A が B を起動するか呼ぶ」ことを、点線の矢印 A -.-> B は「A は B を読んで値を出す」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#f6ffed,stroke:#52c41a,stroke-width:1px,color:#135200;

    TEST["対象のテスト"]
    HELPER["フィクスチャの補助"]
    TOOL["検証の対象のツール<br>（decide・mergepr・fixprguard）"]
    CHILD[("子プロセス<br>（git・bash・go）")]
    MEASURE["計測の一時スクリプト<br>（measure.sh）"]
    RECORD[("計測の記録")]

    TEST --> HELPER
    TEST --> TOOL
    HELPER --> CHILD
    TOOL --> CHILD
    MEASURE --> TEST
    RECORD -.-> MEASURE

    class TEST,HELPER,TOOL process
    class CHILD,RECORD data
    class MEASURE enhanced

    subgraph Legend["Legend"]
        L1["テストとツールの要素"]
        L2[("プロセスと記録")]
        L3["このタスクが足す要素"]
    end
    class L1 process
    class L2 data
    class L3 enhanced
```

このタスクは、`HELPER --> CHILD` と `TOOL --> CHILD` の起動の数を減らす。`TEST --> TOOL` の呼び出し（確かめる実行）の数は減らさない。

## 2. システム構成 (System Structure)

### 2.1. 選定の記録（AC-01〜AC-03）

**着手の条件（AC-01）:** `/mkarch` は、設計の前に条件を確かめた。0137 と 0140 の実装計画のすべての PR に `PR がマージされた` の印が付いた後の `origin/main` で、計測した。

**計測したコミット:**

-   **選定のコミット:** `bfa5a595`（`origin/main`、#1330 のマージ）。
-   **実際に走らせたコミット:** 計測の一時スクリプトを足したコミットで走らせた。どれも親が `bfa5a595` で、`docs/tasks/0141_test_spawn_reduction/_checks/` の外のファイルは同じである。
    -   全体の CPU 時間: `14b38586`。
    -   ファイルごとの CPU 時間: `00d61d1d`。
    -   起動の内訳: `40b9ad4f`。

    これらのコミットは、スクリプトを直したときに書き換えたので、ブランチには残らない。

**環境:** 本書の冒頭の計測の機械である。`load` は、ファイルごとの計測の各ラウンドの前に 2.2〜3.6 だった。

**コマンド:**

-   **全体:** ビルドキャッシュを温めた後（`go test -tags test -race -count=1 -exec /usr/bin/true ./...`）、次を 3 回走らせた。

    ```
    /usr/bin/time -l -o <file> go test -tags test -race -count=1 ./...
    ```

-   **ファイルごと:** パッケージごとにテストのバイナリを作る。

    ```
    go test -c -tags test -race -o <bin> <package>
    ```

    パッケージのディレクトリで、ファイルの最上位のテスト関数だけを走らせる。これを、すべてのファイルについて 3 ラウンド行った。

    ```
    /usr/bin/time -l -o <file> <bin> -test.paniconexit0 -test.timeout=10m -test.count=1 -test.v=test2json -test.run '^(<関数>|<関数>...)$'
    ```

    最上位のテスト関数の一覧は `_checks/listtests.go` が求め、バイナリの `-test.list` と突き合わせる。どの実行でも、選んだ関数がすべて `pass` か `skip` で終わり、`fail` がないことを確かめた（3.4.1）。

-   **手順:** 手順の全体は `_checks/measure.sh` の `overall`・`files`・`select` である。

**全体の CPU 時間:**

| 回 | user | sys | 和 |
|---:|---:|---:|---:|
| 1 | 321.35 | 518.46 | 839.81 |
| 2 | 321.43 | 513.62 | 835.05 |
| 3 | 322.20 | 499.19 | 821.39 |

中央値は 835.05 コア秒で、半分は 417.52 コア秒である。

**ファイルごとの単独の CPU 時間**（コア秒。上位から、選んだ最後のファイルの次の 1 ファイルまで）:

| 順位 | ファイル | 3 回の値 | 中央値 | 累計 | 選定 |
|---:|---|---|---:|---:|---|
| 1 | `internal/devscripts/review_records_test.go` | 128.28 / 134.14 / 135.35 | 134.14 | 134.14 | 累計 |
| 2 | `internal/devscripts/decide_launcher_test.go` | 84.87 / 87.36 / 85.96 | 85.96 | 220.10 | 累計 |
| 3 | `internal/mergepr/mergemain_test.go` | 51.72 / 49.53 / 50.31 | 50.31 | 270.41 | 累計 |
| 4 | `internal/fixprguard/worktree_flow_test.go` | 43.80 / 45.71 / 43.21 | 43.80 | 314.21 | 累計 |
| 5 | `internal/coveragecompare/run_test.go` | 30.75 / 32.19 / 31.66 | 31.66 | 345.87 | 累計 |
| 6 | `internal/fixprguard/review_test.go` | 22.38 / 21.34 / 22.32 | 22.32 | 368.19 | 累計 |
| 7 | `internal/testsplit/boundary_test.go` | 17.83 / 18.02 / 18.20 | 18.02 | 386.21 | 累計 |
| 8 | `internal/fixprguard/gitstate_test.go` | 17.39 / 17.09 / 16.31 | 17.09 | 403.30 | 累計 |
| 9 | `internal/fixprroute/fixprroute_test.go` | 17.21 / 16.92 / 17.05 | 17.05 | 420.35 | 境目 |
| 10 | `cmd/fixprguard/main_test.go` | 16.40 / 16.00 / 16.34 | 16.34 | 436.69 | 境目の近く |
| 11 | `internal/devguard/deadcode_test.go` | 14.98 / 14.59 / 14.95 | 14.95 | 451.64 | 境目の近く |
| 12 | `internal/devscripts/high_review_decision_test.go` | 14.90 / 14.86 / 15.13 | 14.90 | 466.54 | 境目の近く |
| 13 | `internal/devscripts/cross_check_state_docs_test.go` | 13.88 / 14.00 / 14.14 | 14.00 | 480.54 | 境目の近く |
| 14 | `internal/fixprguard/ignored_test.go` | 11.12 / 10.67 / 12.33 | 11.12 | - | 選ばない（14.00 の 90% 未満） |

-   **規則の結果:** 規則は 13 ファイルを選び、上限の 10 を超えた。AC-02 のとおり設計を始めずに人に尋ね、人は 13 ファイルのすべてを選んだ（1.2 の決定 3）。
-   **対象の合計:** 13 ファイルの中央値の合計は 480.54 コア秒である。
-   **最上位のテスト関数:** 選んだファイルの最上位のテスト関数は、付録 B に挙げる。

**全体と単独の差（H-05）:**

-   **単独の値の合計:** 296 ファイルの単独の値の中央値の合計は 619.95 コア秒で、全体の中央値より 215.10 コア秒少ない。差は、全体の計測にだけ入るものである。
    -   約 76 個のテストのバイナリのリンク。
    -   並列のときの sys の膨らみ。
-   **パッケージの準備の費用:** 中央値の合計は 0.22 コア秒で、ファイルごとの値への影響はない。

### 2.2. 起動の内訳（AC-05）

選定のコミットで、対象のファイルごとに、そのファイルの最上位のテスト関数だけを 1 回走らせて数えた（`measure.sh spawns`）。

**数え方:**

-   **コマンドの種類:** `PATH` のラッパーが数える。親のプロセスの種類も記録する。
-   **起動元:** テストのバイナリの実行トレースで数える（`_checks/forkorigin.go`）。起動 1 回は、スタックに `syscall/forkpipe.go` の最初の `fcntl` を持つ 1 つの事象である。起動元の区分は、スタックのフレームのファイルで決める（1.3）。
    -   **共有の準備:** `internal/snapshottest` か `TestMain` のフレームがある。
    -   **ツール:** テストだけでビルドされるファイル（`_test.go` か `test` のビルドタグのファイル）でないモジュールのファイルのフレームがある。`internal/cmdrunner` は除く。
    -   **テスト:** そのほか。

| ファイル | 合格した末端の名前 | 総数（ラッパー） | 1 ケースあたり | git | bash | go | そのほか | テストのプロセスから（ラッパー） | トレースの総数 | テスト | ツール | 共有の準備 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `review_records_test.go` | 246 | 8148 | 33.1 | 8142 | 0 | 0 | 6 | 8142 | 8171 | 1062 | 5381 | 1728 |
| `decide_launcher_test.go` | 23 | 1124 | 48.9 | 424 | 34 | 21 | 645 | 244 | 211 | 211 | 0 | 0 |
| `mergemain_test.go` | 95 | 3537 | 37.2 | 3537 | 0 | 0 | 0 | 3537 | 3557 | 521 | 2908 | 128 |
| `worktree_flow_test.go` | 54 | 3997 | 74.0 | 3975 | 0 | 0 | 22 | 3975 | 3993 | 169 | 3824 | 0 |
| `coveragecompare/run_test.go` | 41 | 1728 | 42.1 | 1728 | 0 | 0 | 0 | 1653 | 1796 | 685 | 1111 | 0 |
| `fixprguard/review_test.go` | 29 | 1303 | 44.9 | 1303 | 0 | 0 | 0 | 1303 | 1293 | 649 | 644 | 0 |
| `boundary_test.go` | 5 | 304 | 60.8 | 200 | 0 | 104 | 0 | 106 | 106 | 8 | 98 | 0 |
| `gitstate_test.go` | 93 | 1244 | 13.4 | 1244 | 0 | 0 | 0 | 1244 | 1236 | 110 | 1126 | 0 |
| `fixprroute_test.go` | 69 | 1012 | 14.7 | 1012 | 0 | 0 | 0 | 1012 | 1013 | 774 | 239 | 0 |
| `cmd/fixprguard/main_test.go` | 220 | 1563 | 7.1 | 1561 | 0 | 0 | 2 | 1561 | 1557 | 167 | 1390 | 0 |
| `deadcode_test.go` | 23 | 149 | 6.5 | 0 | 0 | 31 | 118 | 24 | 24 | 24 | 0 | 0 |
| `high_review_decision_test.go` | 44 | 1121 | 25.5 | 1121 | 0 | 0 | 0 | 1121 | 1124 | 234 | 706 | 184 |
| `cross_check_state_docs_test.go` | 2 | 2981 | 1490.5 | 597 | 30 | 0 | 2354 | 64 | 64 | 64 | 0 | 0 |

**表の読み方:**

-   **1 ケースあたり:** ラッパーの総数を、合格した末端の名前の数で割った値である。
-   **共有の準備:** ケースの間で共有する準備の起動は「共有の準備」の列にあり、テストとツールの列とは別に数える（AC-08）。
-   **ツールの列の内訳:** 起動元のパッケージは次のとおりである。
    -   `review_records_test.go` と `high_review_decision_test.go`: `internal/decide`。
    -   `mergemain_test.go`: `internal/mergepr`。
    -   `fixprguard` の 4 ファイル: `internal/fixprguard`。
    -   `coveragecompare/run_test.go`・`boundary_test.go`・`fixprroute_test.go`: それぞれのパッケージ。

**数えられない起動（限界）:**

-   **絶対パスでの起動:** `/bin/bash`・`/bin/sh` などは、ラッパーに出ない。例: `internal/devscripts/bash_helpers_test.go:28`、起動スクリプトの `env -i` の後の起動。
-   **git の内部の補助:** git が自分の exec-path から起動する補助も、ラッパーに出ない。
-   **トレースの範囲:** トレースは、テストのプロセスが起動したものだけを数える。トレースの総数とラッパーの「テストのプロセスから」の差が、ラッパーを通らなかった起動である。
-   **種類と起動元の表:** 種類と起動元は別々に数えるので、両者の組の表にはならない。
-   **待たれない子孫（H-01）:** git の自動の保守のように、親が待たない子孫は CPU 時間に入らない。ラッパーの記録には、`gc`・`maintenance`・`repack`・`prune` の起動が 1 つもなかった。`decide`・`mergepr`・`fixprguard` は、git を `-c gc.auto=0 -c maintenance.auto=false` で走らせる（`internal/cmdrunner/git.go:19-29`）。

**起動の主な呼び出し元**（`forkorigin.go -sites` で数えた。ツールの側は、起動を呼んだ関数とその呼び出し元）:

-   **`decide`（`review_records_test.go`）:** 実行は 246 回で、1 回あたり約 22 回の起動がある。
    -   `readCommitObject` 778、`(*rrState).objectType` 739、`revList` 719、`isAncestor` 651、`(*rrState).resolve12` 477。
    -   `topLevel` 261、`mergeBase` 260、`verifyCommit` 259、`loadBranch` 257、`contentless` 235、`catFileBlob` 234、`checkRegularFile` 174。
-   **`fixprguard`（`worktree_flow_test.go`）:**
    -   `gitConfig` < `resolvePushTarget` 724、`enumerateChanges` 693、`scanTargets` 389、`hooksState` 332。
    -   `CheckState` の `configList` 281、`headState` 265、`checkIndexFlags` 242、`commitObject` 224。
-   **`mergepr`（`mergemain_test.go`）:** 多くの関数に散らばっていて、最大は `branchProtocolTools` の `readRevision` 158 である。
-   **テストの側:**
    -   `review_records_test.go`: `gitFixture.git`（共有の準備 1679、ケース 772）、`originMainOID` 290。
    -   `fixprroute_test.go`: `repo.commit` 262、`newRepo` 193、`repo.head` 138。
-   **ビルドと外部のツール:**
    -   `decide_launcher_test.go`: CPU の 3 分の 2 以上が user で、起動スクリプトが走らせる `go build` が占める。
    -   `deadcode_test.go`: 外部の `deadcode` の解析が占める。
    -   `cross_check_state_docs_test.go`: 手順の文書のスクリプトが、ファイルごとに `shasum` と `cut` を起動する（924 回と 925 回）。

### 2.3. 目標の見込み（AC-04）

見込みは、手段ごとに減る起動の数を推定し、それにファイルごとの起動 1 回あたりの CPU（ファイルの単独の値を起動の総数で割った値。git の多いファイルで 11〜17 ミリ秒）を掛けて求めた。`decide_launcher_test.go` だけは、ビルドの実測から求めた。

| 手段 | 対象のファイル | 減る量（コア秒） | 根拠 |
|---|---|---:|---|
| 温めたキャッシュ（3.1.3） | `decide_launcher_test.go` | 約 50 | 空のキャッシュのビルド 1 回は、小さい `decide` で数コア秒、本物の `decide` で 10.6 コア秒かかる。写したキャッシュでは 0.47 コア秒、写す費用は 0.22 コア秒である（起動スクリプトを手で走らせて測った） |
| 履歴を `fast-import` で作る、同じ値を読み直さない（3.1.1・3.1.2） | `review_records_test.go` | 約 27 | テストと共有の準備の 2790 回のうち、約 1700 回を減らす |
| 同上 | `fixprroute_test.go`・`coveragecompare/run_test.go`・`fixprguard/review_test.go`・`high_review_decision_test.go`・`mergemain_test.go`・`cmd/fixprguard/main_test.go` | 約 32 | テストの側の起動の 6 割前後を減らす |
| `decide` のまとめた読み取り（3.2.1） | `review_records_test.go`・`high_review_decision_test.go` | 約 31 | 1 回の実行で正味約 7 回減る（まとめられる読み取りは 4 種類で計 2010 回。1 回の実行に batch のプロセスを 1 つ足す） |
| `fixprguard` の push 先（3.2.3） | `fixprguard` の 4 ファイル | 約 12 | `compareState` と `Baseline` の 1 回ごとに 3 回減る |
| `mergepr` の 3 つの手段（3.2.2） | `mergemain_test.go` | 約 4 | `merge` と `push` の 1 回ごとに 5〜8 回減る |
| 合計 | | 約 156 | 480.54 → 約 325（約 68%） |

-   **余裕:** 目標の 70% までの余裕は、約 9 コア秒しかない。
-   **見込みの確かさ:** 0127 では、設計の前の見込みが実装の際の計測で約 0.03 外れた（`docs/tasks/0127_git_fixture_test_speedup/02_architecture.md` の 1.2「実装の際に決めたこと」）。
-   **届かないとき:** 実装の PR ごとに割合の積を記録し、届かない見込みになった時点で諮る（AC-06）。その時の予備の手段は、`testsplit` の `go list` をまとめることである（約 -10 コア秒。9 章）。
-   **人の確かめ:** 人は、この見込みを見て目標を 70% のままにした（1.2 の決定 4）。

### 2.4. ツールごとの比べ（AC-05、H-03）

ツールごとに、2.2 の内訳を挙げて比べた。どのツールも、契約は変えない。

| ツール | ツールの起動（対象のファイルの合計） | 減らす手段 | 減る量 | 危険と費用 | 決定 |
|---|---:|---|---:|---|---|
| `decide` | 6087 | オブジェクトの読み取りを `cat-file --batch` にまとめる | 約 31 | git の出力を新しく読む（AC-21）。信頼の境界の判定のツールで、守りのテストのない箇所に先にテストを足す | 変える（内部だけ） |
| `fixprguard` | 6984 | push 先を読み済みの設定の一覧から求める | 約 12 | `internal/gitstate` が設定の値を新しく読む。例外の文を広げる。優先の順序と拒否のテストが今はない | 変える |
| `mergepr` | 2908 | 1 回の実行の中の重複を除き、同じ情報の読み取りをまとめる | 約 4 | 読み取りは、例外の範囲（`diff-tree` が出すエントリ）の中にとどまる。名前の変わったパスを両側に足すことのテストが今はない | 変える |
| `coveragecompare` | 1111 | git の読み取りをまとめる | 約 6 | ほかの開発ツール。守りの一覧と証拠の費用に見合わない | 変えない |
| `testsplit` | 98（`go list`） | `go list` を 1 回にまとめる | 約 10 | ほかの開発ツール。CI の振り分けの判定を変える | 変えない（予備） |
| `fixprroute` | 239 | blob の読み取りをまとめる | 約 1 | `decide` と `chief` が共有する。効果が小さい | 変えない |
| cross-check の状態チェックのスクリプト | 2354（`shasum`・`cut` など） | 1 回の `shasum` にまとめる | 約 6 | 手順の文書の中のスクリプトで、ほかの開発ツールに当たる | 変えない |
| `make deadcode` と外部の `deadcode` | 外部のツールの解析 | なし | - | 外部のツール | 変えない |

**1 回の実行の中の重複の調べ:** `review_records_test.go`・`mergemain_test.go`・`worktree_flow_test.go` を、git の引数と作業のディレクトリまで記録して走らせ、同じ読み取りの繰り返しを数えた。

-   **`decide`:** 同じ読み取りの繰り返しは少なかった。`rev-list` 56、`rev-parse --disambiguate` 49、`cat-file -t` 49、`diff-tree` 41、`merge-base --is-ancestor` 34 などである。
-   **`fixprguard`:** 繰り返しの多く（`ls-files --others --ignored` 331、`config --list` 286、`rev-parse --git-path hooks` 275 など）は、サブコマンドの間や、`make`・`git add`・`git commit` の前と後の読み直しで、守りである（3.5）。

## 3. コンポーネント設計 (Component Design)

### 3.1. テストの側

#### 3.1.1. 履歴を `git fast-import` で作る補助

-   **今の作り:** フィクスチャの多くは、ファイルを書くたびに `git add -A` と `git commit` を起動する。例: `internal/devscripts/review_records_test.go:203`（`work`）、`internal/fixprroute/test_helpers.go:231`（`commit`）。
-   **先例:** `internal/mergepr` のテストは、`git fast-import` に流れを渡して、複数のコミットを 1 回の起動で作る（`internal/mergepr/test_helpers_git.go:557-563`・`:572`）。
-   **変更:** この流れを書く補助を、テストだけの新しいパッケージ `internal/fastimporttest` に移す。対象のファイルのフィクスチャが使う。
    -   **使う場所:** 対象のファイルのフィクスチャの補助（`internal/devscripts`・`internal/fixprroute`・`internal/fixprguard`・`cmd/fixprguard`・`internal/coveragecompare`・`internal/mergepr`）のうち、続けて複数のコミットを作る箇所。
    -   **残す場所:** 次の 2 つは、git を起動する今の作りを残す。どの箇所を移すかは、実装計画で決める。
        -   作った後の git の状態（作業ツリー、インデックス、設定、hook）がケースの前提になる箇所。例: `git status` の結果を確かめるケース。
        -   普通の git の振る舞いを前提の検査が確かめる箇所（付録 C）。
    -   **ファイルの属性:** パッケージは `test` のビルドタグのファイルだけを持つ。製品のコードは依らない。`docs/dev/conventions/package_reference.md` に行を足す。

```go
// Commit is one commit of a fast-import stream. Files maps a path to its
// content; a nil value deletes the path. Parent is the mark of the first
// parent, or 0 for none.
type Commit struct {
	Ref     string
	Mark    int
	Parent  int
	Subject string
	Time    int64
	Files   map[string]*string
}

// Write appends c to buf as git fast-import commands.
func Write(buf *bytes.Buffer, c Commit)
```

-   **同じであることの確かめ:** 流れで作ったコミットが、今の作りのコミットと同じ木・親・メッセージを持つことは、ケースの期待する出力で確かめる。ケースの期待する出力は、コミットの ID ではなく、ファイルと記録の行で決まる。コミットの日時が変わってもケースの結果は変わらないことを、実装計画で一度確かめる。

#### 3.1.2. 同じ値を読み直さない

-   **`originMainOID`:** `internal/devscripts/gitfixture_helpers_test.go:202` の `originMainOID` は、`decide` を走らせるたびに `git rev-parse` を起動する（`review_records_test.go` で 290 回）。フィクスチャが `refs/remotes/origin/main` を書くときに値を覚え、以後はそれを使う。
-   **HEAD:** `rrFixture.head`（`review_records_test.go:196`）も同じく、フィクスチャが HEAD を動かしたときに覚える。
-   **覚えた値の正しさ:** 覚えた値が ref と食い違うと、ケースは違うコミットで `decide` を走らせる。そこで、ケースの終わりに一度だけ ref を読み、覚えた値と比べる検査を置く。

#### 3.1.3. `decide_launcher_test.go` の温めたキャッシュ

**今の作り:** 各ケースは、自分の `TMPDIR` で起動スクリプト（`.claude/commands/_lib/decide-launcher.sh`）を走らせる。起動スクリプトは、`${TMPDIR}/decide-launcher-cache-<uid>/<実行の ID>` を実行ごとのビルドキャッシュにする（同 `:245-256`）。そのため、どのケースも空のキャッシュでビルドする。

**変更:** 共有の準備として、温めたキャッシュを作り、ケースに写す。

-   **作るもの:** 小さい `decide` のフィクスチャと本物の `decide` について、起動スクリプトを 1 回ずつ走らせた後の実行ごとのキャッシュのディレクトリを、`internal/snapshottest` の共有の状態にする。
-   **写す先:** 温めたキャッシュを使うケースは、ケースの `TMPDIR` のキャッシュの根に、ケースが渡す実行の ID の名前で写しを置く。起動スクリプトは、キャッシュの根と実行のディレクトリが本人だけ書けることを確かめる（同 `:249`・`:260`）。`os.CopyFS` はディレクトリをこの権限で作らないので、写した後に権限を本人だけにする。
-   **空のキャッシュのまま残すケース:** 次のどれかを確かめるケースである。今の関数のうち当たるのは、`TestDecideLauncherEnvAndCacheIsolation` のキャッシュの共有・根の確かめ・24 時間の掃除の各サブテストと、`TestDecideLauncherExitCodes` のビルドの失敗のサブテストである。一覧は実装計画で決める。
    -   キャッシュのディレクトリの作り・中身・共有・掃除。
    -   呼び出し元の `GOCACHE` を使わないこと。
    -   ビルドそのものの出力。
-   **起動スクリプトとの関係:** 起動スクリプトは変えない。キャッシュの隔離（ADR-0014 の決定 1 の、実行ごとのキャッシュ）は、本番の振る舞いとしてそのまま残る。テストは、自分の `TMPDIR` に、自分が作ったキャッシュを置くだけである。
-   **前提の検査（AC-13）:** 温めたキャッシュを使うケースには、ビルドがキャッシュを使ったことを確かめる検査を置く。写しが使われずに空のキャッシュでビルドしても、ケースは通ってしまい、費用だけが戻る。これを見逃さないためである。

#### 3.1.4. 共有の準備の失敗と隔離（H-04）

-   **使う仕組み:** 準備を共有する箇所は、どれも `internal/snapshottest` を使う。新しい共有の仕組みは作らない。この仕組みは、準備の失敗と skip を、それに依るケースに伝える（`internal/snapshottest/snapshot.go:161`）。
-   **ケースの隔離:** 共有の状態を写した後も、ケースは自分の `HOME`・`TMPDIR` を持つ（`internal/devscripts/gitfixture_helpers_test.go:79-85`）。

### 3.2. ツールの側

どのツールでも、次の 3 つを守る。

-   **変えるのは読み取りだけ:** 書き込み（コミット、ref、インデックス、作業ツリー、記録のファイル）とネットワークに触れるコマンドの経路は変えない。
-   **最適化と振る舞いの変更を分ける:** 最適化は、それを促した振る舞いの変更とは別のコミットにする（`CLAUDE.md` の「Performance」）。正しさの義務を足すときは、義務をコミットのメッセージに書き、義務を壊すと失敗するテストを置く（AC-17）。
-   **守りのテストを先に足す:** 変える関数の守り（3.5）のうち、それを取り除くと失敗するテストがないものは、ツールを変える前に、テストだけを変えるコミットでテストを足す（AC-20）。

#### 3.2.1. `decide`: オブジェクトの読み取りをまとめる

**まとめる読み取り:** 次の 4 つの読み取りを、`decide` の 1 回の実行ごとに 1 つの `git cat-file --batch` のプロセスで答える。

| 今の読み取り | 今のコマンド | まとめた後の問い | 意味を合わせる点 |
|---|---|---|---|
| `gitClient.readCommitObject`（`internal/decide/git.go:204`） | `cat-file commit <id>` | `<id>` | 種類が `commit` でなければ、今の失敗と同じ `errGit` にする |
| `(*rrState).objectType`（`internal/decide/review_records.go:657`） | `cat-file -t <name>` | `<name>` の種類 | `missing` は今の失敗と同じにする |
| `gitClient.verifyCommit`（`internal/decide/git.go:126`）と `resolveShortCommit`（`internal/decide/high_review.go:433`） | `rev-parse --verify --quiet <spec>^{commit}` | `<spec>^{commit}` | `missing` と `ambiguous` は、今の終了コード 1 と同じ扱いにする |
| `gitClient.catFileBlob`（`internal/decide/git.go:178`） | `cat-file blob <rev>:<path>` | `<rev>:<path>` | 種類が `blob` でなければ `errGit` にする（今の `cat-file blob` は木や gitlink で失敗する） |

**まとめない読み取り:**

-   **`checkRegularFile`:** モードを読む。`ls-tree` が重複するエントリを拒むので、`cat-file` では同じに読めない。
-   **`resolve12` の `--disambiguate`:** ref の名前の解き方と、タグの扱いが違う。
-   **そのほか:** `revList`・`isAncestor`・`mergeBase`・`topLevel`・`diff-tree`。

ただし、`resolve12` の結果と `isAncestor` の組は、1 回の実行の中で覚える。新しい読み取りは足さない。

**batch のプロセスの作りと寿命:**

-   **起動:** 最初の読み取りで、今の `gitClient` と同じ引数と環境で起動する（`buildArgs`、`internal/decide/git.go:81`、と環境）。`--no-replace-objects` と `-c` の設定、`GIT_NO_REPLACE_OBJECTS=1`・`GIT_GRAFT_FILE=/dev/null`・`GIT_NO_LAZY_FETCH=1` は、そのまま当たる。
-   **終わり:** `decide.Run` が返る前に、入力を閉じて終わりを待つ。終了コードが 0 でなければ、それまでの読み取りの成否に関わらず `errGit` にする。
-   **問いの拒否:** 改行か NUL を含む問いは、送らずに拒む（`errGit`）。`high-review` の `BASE` のように、検査されていない引数が問いになるためである（`internal/decide/high_review.go:167`）。

```go
// batchResult is one answer of git cat-file --batch.
type batchResult struct {
	kind    batchKind // found, missing, or ambiguous
	objType string    // set when kind is found
	content []byte    // set when kind is found
}

// objectBatch answers object reads of one decide run through one
// git cat-file --batch process.
type objectBatch interface {
	read(ctx context.Context, name string) (batchResult, error)
	close() error
}
```

**出力の受け付ける形（AC-21）:**

| 項目 | 定め |
|---|---|
| 見つかった答え | 1 行目は `<40 桁の小文字の 16 進数> SP <種類> SP <10 進の大きさ> LF`。種類は `commit`・`tree`・`blob`・`tag` のどれか。続いて大きさのとおりのバイトと、LF が 1 つ |
| 見つからない答え | `<問い> SP missing LF`。問いは送ったものとバイトで同じ |
| あいまいな答え | `<問い> SP ambiguous LF`。同上 |
| 拒否する出力 | 上のどれでもない行。大きさが 10 進でないもの、先頭の 0 のある大きさ、途中で終わった中身、中身の後に LF がないもの、送っていない問いへの答え、答えの前の EOF。どれも直さず、`errGit` にして実行を止める |
| 大きさの上限 | 1 行目は 256 バイトまで。中身には上限を置かない。今の `decide` は git の出力に上限を置いていない（`internal/decide/git.go:75`）ので、それを保つ |
| 読む部分 | 1 行目の 3 つの欄と中身。中身は、今の読み取りと同じ関数が読む |

**例外の文:** `CLAUDE.md` の「Declare, don't infer」の、判定のツールの例外（`internal/decide`）は、読む git の出力に `cat-file` を挙げている。実装の PR で、`cat-file --batch` の答えの形を読むことを、その文に足す（AC-21 の 3 つめ）。

**正しさの義務（AC-17）:** 次の 2 つをコミットのメッセージに書き、壊すと失敗するテストを置く。

-   **同じ答え:** まとめた読み取りは、まとめる前の読み取りと同じ答えを返す。
-   **答えの対応:** 問いと答えを 1 対 1 で、送った順に対応させる。

**守り:** 3.5.1 の一覧である。

#### 3.2.2. `mergepr`: 1 回の実行の中の重複を除く

3 つの手段を採る。

-   **名前の変わったパスの集まり:** `checkMergeDrivers` が `renamedPaths`（`internal/mergepr/mergemain.go:965`）で求めた集まりを、同じ実行の `classifyConflicts`（同 `:868`）へ渡し、同じ `diff-tree -M` を 2 回起動しない。
    -   **集まりの持ち方:** 集まりは、求めたときの 3 つのコミット（基準、こちら、取り込む側）の ID とともに持つ。違う組で使おうとしたら止める。
    -   **正しさの根拠:** コミットは書き換えられない。`--no-replace-objects` で読むので、間の書き込みで結果は変わらない。
-   **両側で変わったパスの集まり:** `changedOnBothSides` が起動する `diff-tree --no-renames --name-only`（同 `:1033`）を、`renamedPaths` が読んだ `diff-tree -M --name-status` の出力から求める。名前の変わったレコードは、もとのパスと先のパスの両方として数える。
    -   **正しさの義務:** 求めた集まりが、`--no-renames` の集まりと同じであること。名前の変更・中身の変更・削除・種類の変更のケースで、2 つの集まりを比べるテストで固定する。
-   **blob を覚える:** 1 回の実行の中で、オブジェクトの ID ごとに blob の中身を覚える（`Mergemain.blob`、同 `:1067`）。
    -   **覚える範囲:** 実行の入口で作り、長く生きる `Mergemain` には持たせない。完全な ID だけを鍵にする（今の `blob` は、それ以外を拒む）。

**例外の範囲:** どの手段も、`CLAUDE.md` の `mergepr` の取り込みのサブコマンドの例外の範囲（`git diff-tree` が出すエントリ、`git diff-tree -M` の名前の変更）に収まる。

**採らない読み取りの変更:** 次の読み取りは、守りなので変えない（3.5.2）。

-   `push` の前の取り直し。
-   `refCommit` の `show-ref` と、それに続く `rev-parse` の組。
-   `classifyConflicts` の `check-attr`。
-   `readRevisions` の `git grep`。複数の版を 1 回にまとめると、読めない版を「ツールなし」と読みうるためである。

#### 3.2.3. `fixprguard`: push 先を読み済みの設定の一覧から求める

**今の作り:** `resolvePushTarget`（`internal/fixprguard/gitstate.go:492`）は、`branch.<b>.pushRemote`・`remote.pushDefault`・`branch.<b>.remote` を、`gitConfig`（同 `:277`）で 1 つずつ `git config --get` で読む。同じ実行の少し前に、`CheckState` か `Baseline` が `git config --list --show-origin -z` を読み、基準と比べている（同 `:312`・`:571`）。

**変更:**

-   **一覧から求める:** `resolvePushTarget` を、その一覧を解析した項目と枝の名前から push 先を求める純粋な関数にする。
-   **`gitConfig` を消す:** ほかに呼び出し元がないので消す。
-   **`ConfigItem` が返すもの:** `internal/gitstate` の `ConfigItem` が、設定の名前の 3 つの部分と、値と値の有無を返すようにする。

```go
// Key returns the section, the subsection, and the variable of the
// setting as git listed them; git lowercases the section and the variable.
func (i ConfigItem) Key() (section, subsection, variable string)

// Value returns the item's value, and false for an item git listed
// without one (a bare key, read as true).
func (i ConfigItem) Value() (value string, ok bool)
```

**`git config --get` と同じに読む規則（正しさの義務）:**

-   **最後の値:** 同じ名前の項目が複数あるときは、最後の項目を使う。最後の値が空か値なしなら、次の名前へ進む。
-   **名前の比べ方:** 節と変数の名前は、git が小文字で出すので、小文字のバイトで比べる。サブセクションは、枝の名前とバイトで比べる。`remote.pushDefault` は、サブセクションのない項目だけに当てる。
-   **読む範囲:** include・includeIf の項目も、一覧に出るとおりに読む（`--get` と同じ源を読む）。

これらは、本物の git の `git config --get` の結果と比べるテストで固定する。

**例外の文と、ほかの決定との関係:**

-   **例外の文:** `CLAUDE.md` の「Declare, don't infer」の `internal/gitstate` の例外は、今は「節 `branch` とサブセクションだけを読む」と書く。実装の PR で、上の 3 つの設定の名前と値を読むことを足す（AC-21 の 3 つめ）。
-   **読む一覧:** 読むのは、基準と比べ終えた一覧である。今の作りでは、比べた後の別の起動が、その間に書かれた設定を読みうる。変更の後は、比べた一覧と同じものから読むので、守りは強くなる。
-   **`ls-remote`:** 呼ぶ場所と呼び方は変えない（決定 7 の、ネットワークのコマンド）。

### 3.3. 変えないもの

-   **製品のコード:** 変えない（要件書 2.3）。
-   **起動スクリプト:** `.claude/commands/_lib/decide-launcher.sh` は変えない（AC-19）。
-   **`decide` のテスト:** 契約を確かめるテストの期待する出力と終了コードは変えない（AC-19）。
-   **並列の度合い:** すべての `t.Parallel()` の呼び出しは残す（AC-16）。
-   **テストの選び方:** Makefile のテストのターゲットと `.github/workflows/` のテストの手順は変えない（AC-16）。
-   **変えないツール:** 2.4 で「変えない」としたツールと、`cross_check_state_docs_test.go`・`deadcode_test.go`・`boundary_test.go` は変えない。これらのファイルは、対象のテストとして計測には入る。

### 3.4. 計測と確かめの一時スクリプト

すべて `docs/tasks/0141_test_spawn_reduction/_checks/` に置く。要件書と `docs/dev/conventions/requirements_process.md` の「Temporary scripts (`_checks/`)」の 4 つの性質を満たし、大きさは変更に見合うものにする（ADR-0056）。

-   **4 つの性質:** 目的を見つける、誤って警告しない、読めないときは失敗で止まる、作業ツリーを汚さない。

どのスクリプトも、このタスクの計測の機械で、人の手元の作業ツリーで走らせる。CI では走らせない。

#### 3.4.1. 計測（`measure.sh`・`listtests.go`・`forkorigin.go`、H-01・H-02）

すでにあるもの（この PR に入れた）:

-   **`overall`・`files`・`select`:** 2.1 の計測と選定である。
-   **`spawns`:** 2.2 の起動の内訳である。ラッパーは、`PATH` のすべての実行ファイルの名前に置く。
-   **`funcs`:** 最上位のテスト関数ごとの CPU を 1 回だけ測る。設計の参考で、F-002 の計測ではない。

どのサブコマンドも、作業ツリーがきれいなことを前と後で確かめる。計測の出力は作業ツリーの外に置く。読めない値は `measure: FAIL` で止まり、測っていない値を出さない。

実装計画で足すもの:

-   **F-002 の計測:** 走らせる関数の一覧を受け取り、BASE と AFTER のそれぞれで、対象のファイルごとに 3 回ずつ測る。中央値と PR の割合を出す。
    -   **関数の一覧:** そのコミットの対象のファイルの最上位のテスト関数から、このタスクの外の PR が選定のコミットの後に足した関数を除いたものである（要件書 F-002）。
    -   **BASE と AFTER:** 作業ツリーで交互に取り出して測る。git の worktree は作らない。
-   **AC-08 の起動の内訳:** `spawns` を同じ関数の一覧で走らせる。

#### 3.4.2. 名前の集まりの比べ（AC-10）

BASE と AFTER の `go test -tags test -race -count=1 -json` の出力から、名前の集まりを比べる。

-   **集める名前:** `pass` と `skip` の事象の `Package` と `Test` の組を集める。
-   **実行ごとの ID:** `-g` と 12 桁の 16 進数を、同じ記号に置き換える。
-   **入力:** 名前の対応（関数とファイルの対応）と、削ったケースの一覧を、ファイルで受け取る。
-   **比べ方:** BASE の最上位のテスト関数ごとに、集まりが同じであることを確かめる。`fail` の事象があれば失敗にする。

#### 3.4.3. ツールのコミットのカバレッジ（AC-17、H-07）

`make coverage-compare` は、削除だけの変更を比べる道具で、ほかの変更では止まる（ADR-0037、`internal/coveragecompare/classify.go:58`）。そこで、別の一時スクリプトを置く。

-   **走らせ方:** そのコミットの親とそのコミットで、モジュールのテスト全体を `-coverprofile` と `-coverpkg=./...` で走らせる。
-   **関数の対応:** 関数の範囲を `go/ast` で求める。関数は、ファイルと、受け手を含む名前で対応させる。行の位置がずれても対応する。
-   **数える値:** プロファイルのブロックから、関数ごとに実行されない文の数を数える。同じブロックが複数のテストのバイナリから出るときは、実行の回数の最大を使う。
-   **判定:**
    -   変えた関数で前と後の両方にあるものは、実行されない文の数が増えない。
    -   新しい関数は、文が 1 つ以上実行される。
    -   変えていない製品の関数は、文のカバレッジが下がらない。製品のコードの範囲は、`make coverage-compare` と同じである。
-   **割合で比べない理由:** 割合で比べると、実行された git の呼び出しを除いただけで割合が下がり、実行されない拒否の分岐を足すと割合が上がりうる。そのため、関数ごとの割合では比べない（H-07）。
-   **`coveragecompare` を広げない理由:** 比べ方が違ううえ、その道具の範囲を広げると、ADR-0037 の決定に触れる。

#### 3.4.4. ツールの振る舞いの差分（AC-17、H-08）

-   **出力と終了コード:** 既存のテストが確かめる。ツールのコミットでは、テストの期待する出力と終了コードを変えない（AC-17 の 1 つめ）。
-   **リポジトリ・ref・ファイルに残す結果と、ネットワークのコマンド:** 次の 2 つで確かめる。
    -   **差分を読む:** コミットの差分が、書き込みの経路（git の書き込みのコマンド、ファイルを書く Go のコード）とネットワークのコマンドの呼び出しを変えていないことを、差分を読んで確かめる。結果は実装計画に記録する。
    -   **コマンドの並びを比べる:** コミットの親とそのコミットで、そのツールのパッケージのテスト（親にある最上位のテスト関数だけ）を、引数まで記録するラッパーの下で走らせる。読み取りの決まった一覧に入らないコマンドを、引数とともに比べる。読み取りの一覧は `rev-parse`・`cat-file`・`config --get`・`config --list`・`ls-files`・`ls-tree`・`diff`・`diff-tree`・`merge-base`・`rev-list`・`for-each-ref`・`show-ref`・`symbolic-ref`（読む形）・`check-attr`・`check-ref-format`・`status`・`grep`・`log` である。比べるのは、書き込みのコマンドとネットワークのコマンド（`ls-remote`・`fetch`・`push`・`gh`）である。
        -   **比べ方:** 一時ディレクトリのパスとオブジェクトの ID を同じ記号に置き換え、並列のテストの順序に依らないように重複を数えた集まりとして比べる。違いがあれば失敗にする。

この比べは、テストが通らせたフィクスチャの上での振る舞いだけを見る。確かめていない入力の振る舞いは、差分を読むことと、ミューテーション（AC-17）で補う。

### 3.5. 変えるツールの関数の守り（AC-20）

変える関数ごとに、今の守りと、それを取り除くと失敗するテストを挙げる。「なし」の守りには、ツールを変える前に、テストだけを変えるコミットでテストを足す。

#### 3.5.1. `decide`

| 関数 | 守り | テスト |
|---|---|---|
| `readCommitObject` | replace ref を無視する | `internal/devscripts/review_records_test.go:2044` の「replace ref making a merge look confirmable」 |
| `readCommitObject` | graft を無視する | `review_records_test.go:2059`、`internal/decide/high_review_test.go` の `TestHighReviewIgnoresReplaceRefAndGraft` |
| `readCommitObject` | 生のバイト・CR・64 KiB を超える行を直さずに読む | `internal/decide/review_records_test.go` の `TestReviewRecordsRawBytes`、`high_review_test.go` の `TestHighReviewRawBytesCRInvalidUTF8AndLongLine` |
| `readCommitObject` | committer の後の `parent` の行を親として読まない | `review_records_test.go:2076` |
| `readCommitObject` | 読めないときは `errGit` | なし（足す） |
| `objectType` | HEAD か LAST_REVIEWED がコミットを指さなければ止める | `review_records_test.go:755`・`:758` |
| `objectType` | HEAD が木か blob を指せば止める | なし（足す） |
| `verifyCommit` | `^{commit}` で剥がし、コミットでなければ止める | `review_records_test.go:768`・`:772` |
| `verifyCommit` | `origin/main` を読み直さない | `TestReviewRecordsOriginMainFixedWhenRefMoves` と `high_review_test.go` の同じテスト |
| `resolveShortCommit` | 知っている名前・知らない名前・12 桁の枝の名前・終了コード 128 を分ける | `high_review_test.go` の `TestHighReviewGitExit128IsContractFailure` |
| `resolveShortCommit` | あいまいな短い名前 | なし（足す） |
| `catFileBlob` | 部分クローンで遅延取得しない | `TestReviewRecordsPartialCloneNoFetch`、`TestHighReviewPartialCloneNoLazyFetch` |
| `catFileBlob` | blob でないものは失敗にする | なし（足す） |
| `resolve12` | 枝の名前でもある短い名前を拒む | `review_records_test.go:571` |
| `resolve12` | あいまいな短い名前、ほかの種類のオブジェクトの中の 1 つのコミット | なし（足す） |
| `isAncestor` | 終了コード 0・1・128 を分け、128 は契約の失敗 | `TestHighReviewGitExit128IsContractFailure`、`TestReviewRecordsGitExit128IsContractFailure` |
| すべて | 環境と git の設定に左右されない | `TestDecideLauncherEnvAndCacheIsolation`、`review_records_test.go:787-797` の設定のシナリオ |

#### 3.5.2. `mergepr`

| 関数 | 守り | テスト |
|---|---|---|
| `classifyPath` | 名前の変わったパスを分類で止める（merge） | `internal/mergepr/mergemain_test.go` の `TestMergemainConflictClassification` の名前の変更のサブテスト |
| `classifyPath` | 同（push） | なし（足す） |
| `checkMergeDrivers` | 名前の変わったパスを両側の変更に足す | なし（足す） |
| `checkMergeDrivers` | 両側で変わったパスの merge ドライバを拒む | `TestMergemainRefusesOtherMergeDrivers` の「committed union driver」と「push of a union merge after main drops the rule」 |
| `blob` の使い手 | バイナリとシンボリックリンクを分類で止める | `TestMergemainConflictClassification` の「binary markdown」「symbolic link」 |
| `blob` の使い手 | ツールのファイルの中身とモードを確かめる | `TestMergemainPushChecksProtocolValues` |
| `blob` の使い手 | 復元で、merge が解いたプロトコルの衝突を確かめる | `TestMergemainRestoreSafeAndRefusesOtherChanges` |

変えない守り（読み直し）: `push` の後の取り直しと `FETCH_HEAD` の確かめ（`internal/mergepr/mergemain_push.go:128-137`）、2 回目の `readPR` と `checkOnBranch`（同 `:85`・`:92`）、`push` の前と後の `ls-remote`、`merge` と `push` の `refCommit`、書き込みの後の `workTreeClean` と `mergeHead`、`merge` の `checkStartState`、`mergeTree` の比べ、`classifyConflicts` の `check-attr`。

#### 3.5.3. `fixprguard`

| 関数 | 守り | テスト |
|---|---|---|
| `resolvePushTarget` | 優先の順序（`pushRemote`・`pushDefault`・`branch.remote`・`origin`） | なし（足す。今のテストはどれも `origin` を使う） |
| `resolvePushTarget` | `.`・`-` で始まる名前・LF や NUL を含む名前を拒む（`internal/fixprguard/gitstate.go:508`） | なし（足す） |
| `resolvePushTarget` | 空の値を飛ばす | なし（足す） |
| `resolvePushTarget` | 求めた先に `ls-remote` と `push` を向ける | `TestBaselineDetectsChange` の remote_moved、`TestPushRechecks`、`TestPushExplicitRefspec`、`TestPushFailure` |
| `configList` と `CheckState`（読み取りを使い回す元） | 読めない一覧と失敗の分け方 | `TestConfigListUnreadable`、`TestConfigListFailure`、`TestConfigListFailureKinds` |
| 同 | 設定が変わった後は `config --list` しか起動しない | `TestGitNotLaunchedAfterConfigChange` |
| 同 | git の前に設定のファイルの種類を確かめる | `TestConfigFileTypeCheckedBeforeGit` |
| 同 | 一覧の形の検査 | `TestParseConfigListRejects`、`TestConfigListDigestRejects` |
| 同 | git の呼び出しの時間の上限 | `TestGitCallTimeouts` |

変えない守り（読み直し）:

-   **`inspect`:** 2 回目の `CheckState`。間に `gh` とネットワークの待ちがある。
-   **`finish`:**
    -   3 回の変更の一覧の読み取り。
    -   `make test` の後の `CheckState`。
    -   `git add` と `git commit` の後の `CheckState`。
    -   `checkCommit` の `cat-file`。hook がオブジェクトを書き換えうるためである。
-   **`WriteBeginRecord`:** 2 回目の無視されたファイルの一覧（`internal/fixprguard/ignored.go:506-527`）。
-   **`hooksState`:** `rev-parse --git-path hooks`。git のパスの規則を写さないためである。

### 3.6. コンポーネントの責務

| ファイル | 種類 | 責務 |
|---|---|---|
| `internal/fastimporttest/`（新規、`test` のタグだけ） | テスト | `git fast-import` の流れを書く |
| `internal/mergepr/test_helpers_git.go` | テスト | 流れを書く補助を `internal/fastimporttest` へ移す |
| `internal/devscripts/gitfixture_helpers_test.go`・`review_records_test.go`・`high_review_decision_test.go` | テスト | 履歴を流れで作る。ref と HEAD を覚える |
| `internal/devscripts/decide_launcher_test.go` | テスト | 温めたキャッシュを共有の準備にし、ケースに写す |
| `internal/fixprroute/test_helpers.go`、`internal/fixprguard/test_helpers_git.go`、`cmd/fixprguard/test_helpers.go`、`internal/coveragecompare/test_helpers.go` | テスト | 履歴を流れで作る |
| `internal/decide/git.go`・`review_records.go`・`high_review.go` | ツール | まとめた読み取りと、1 回の実行の中で覚える値 |
| `internal/decide/*_test.go` | テスト | まとめた読み取りの形と拒否のテスト、先に足す守りのテスト |
| `internal/mergepr/mergemain.go`・`mergemain_push.go`・`mergemain_restore.go` | ツール | 3.2.2 の 3 つの手段 |
| `internal/mergepr/mergemain_test.go` | テスト | 先に足す守りのテスト、集まりが同じことのテスト |
| `internal/gitstate/configlist.go` | ツール | `ConfigItem` の名前と値 |
| `internal/fixprguard/gitstate.go`・`configlist.go` | ツール | push 先を一覧から求める |
| `internal/fixprguard/*_test.go`、`internal/gitstate/*_test.go` | テスト | 先に足す守りのテスト、`git config --get` と同じに読むテスト |
| `CLAUDE.md` | 規則 | `internal/decide` と `internal/gitstate` の「Declare, don't infer」の例外の文 |
| `docs/dev/conventions/package_reference.md` | 文書 | `internal/fastimporttest` の行 |
| `docs/tasks/0141_test_spawn_reduction/_checks/` | 一時スクリプト | 3.4 の計測と確かめ |
| `docs/dev/adr/0014-deterministic-checks-in-go.md`、`docs/dev/conventions/dev_tools.md` | ADR と規約 | 契約の読み方（この PR で変えた） |

### 3.7. 変わる既存のテスト

-   **期待する出力は変えない:** 対象のテストの期待する出力と失敗の条件は変えない。変えるのは、フィクスチャを作る関数と、共有の準備だけである。
-   **前提の検査:** 前提の検査（付録 C）のうち、準備の作りを変えるものは、変えた後も同じ前提を検査する（AC-13）。
-   **ツールのテスト:** ツールのテストは、守りと義務のテストを足すだけで、既存のテストの期待する出力は変えない（AC-17）。

## 4. エラーハンドリング設計 (Error Handling Design)

| 失敗 | 扱い |
|---|---|
| `decide` の batch のプロセスが起動できない、受け付ける形にない答えを返す、0 以外で終わる | `errGit` にし、今の git の失敗と同じく契約の失敗として扱う。判定を呼ぶ手順は、安全側の判定に進む（ADR-0014 の決定 1） |
| `decide` の batch のプロセスへの問いが改行か NUL を含む | 送らずに `errGit` |
| `fixprguard` の設定の一覧が形にない | 今の `configListDigest` と同じく `ErrGitFailed`（`internal/fixprguard/configlist.go:26`） |
| `fixprguard` の push 先が拒む名前 | 今と同じく `ErrGitFailed`（`internal/fixprguard/gitstate.go:508`） |
| `mergepr` の名前の変わったパスの集まりを、違うコミットの組で使う | 実行を止める（プログラムの誤りとして扱う） |
| 共有の準備（温めたキャッシュ、流れで作る履歴）が作れない | `internal/snapshottest` が、それに依るケースを失敗させる。skip にしない |
| 温めたキャッシュの写しが起動スクリプトの権限の検査を通らない | ケースが失敗する（起動スクリプトの終了コード 3）。前提の検査で気づく |
| 一時スクリプトが値を読めない | `FAIL` で止まり、値を出さない |

## 5. セキュリティ考慮事項 (Security Considerations)

-   **`docs/dev/security.md`:** N/A。このタスクは、テストと開発ツールの子プロセスの起動を減らすもので、条件付きのガイドの対象に当たらない（要件書 4.2）。
-   **開発ツールの信頼の境界:** 守り（3.5）は取り除かない。新しい入口もないので、脅威モデルの図は置かない。

    | 守り | どう保つか |
    |---|---|
    | `decide` の隔離 | batch のプロセスは、今の git と同じ引数と環境で起動する（3.2.1）。replace ref・graft・遅延取得の無視は、そのまま当たる。起動スクリプトとビルドキャッシュの隔離は変えない |
    | ネットワークの操作 | `ls-remote`・`fetch`・`push`・`gh` の種類と呼び方は変えない（1.2 の決定 7、3.4.4）。`CLAUDE.md` の「Tool Execution Safety」が承認する範囲は変わらない |
    | `fixprguard` の push 先 | 基準と比べ終えた一覧から読むので、比べた後に書かれた設定を読む窓がなくなる（3.2.3） |
    | テストの隔離 | 温めたキャッシュの写しは、ケースの `TMPDIR` の中だけに置く。利用者のキャッシュの根には書かない |

## 6. 処理フロー (Processing Flow Details)

### 6.1. `decide` のまとめた読み取り

`decide` の 1 回の実行の中の読み取りの流れを示す。矢印は呼び出しと答えを表す。

```mermaid
sequenceDiagram
    participant R as "decide.Run"
    participant C as "gitClient"
    participant B as "objectBatch"
    participant G as "git cat-file --batch"

    R->>C: "読み取り（コミット・種類・blob・^{commit}）"
    C->>B: "read(name)"
    alt "最初の読み取り"
        B->>G: "起動（今の git と同じ引数と環境）"
    end
    B->>G: "name LF"
    G-->>B: "答えの 1 行目と中身"
    alt "受け付ける形"
        B-->>C: "batchResult"
    else "受け付ける形にない"
        B-->>C: "errGit"
    end
    C-->>R: "今と同じ値か errGit"
    R->>B: "close（入力を閉じて終わりを待つ）"
```

### 6.2. 実装の PR ごとの確かめ

1 つの実装の PR で、計測と確かめをする流れを示す。矢印 A → B は「A の後に B をする」ことを表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;

    T["テストだけのコミット"]
    TC["coverage-compare（AC-12）"]
    G["守りのテストを足すコミット（AC-20）"]
    K["ツールのコミット"]
    KC["カバレッジ・振る舞いの差分・ミューテーション（AC-17）"]
    N["名前の集まり（AC-10）"]
    M["BASE と AFTER の計測（F-002・AC-08）"]
    REC[("実装計画の検証の節")]

    T --> TC
    G --> K
    K --> KC
    TC --> N
    KC --> N
    N --> M
    M --> REC

    class T,TC,G,K,KC,N,M process
    class REC data

    subgraph Legend["Legend"]
        L1["作業と確かめ"]
        L2[("記録")]
    end
    class L1 process
    class L2 data
```

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **`decide` のまとめた読み取り:** 受け付ける形の答えと、拒否する答え（3.2.1 の表のそれぞれ）を返す偽の答えで確かめる。本物の git で、まとめる前と後の答えが同じであることを確かめる（正しさの義務）。
-   **`mergepr`:** 両側で変わったパスの集まりが、`--no-renames` の集まりと同じであることを確かめる。名前の変更・中身の変更・削除・種類の変更のケースを使う。
-   **`fixprguard`:** push 先の求め方を、本物の git の `git config --get` の結果と比べる。最後の値、名前の大文字と小文字、値のない項目、include を確かめる。
-   **`internal/fastimporttest`:** 流れの書き出しは、使う側のテスト（フィクスチャを作るケース）が通ることで確かめる。単独のテストは置かない（`CLAUDE.md` の「Check for duplication before adding a table test for a helper」）。

### 7.2. 結合テスト

既存のツールのテスト（`internal/devscripts`・`internal/mergepr`・`internal/fixprguard`・`cmd/fixprguard`）が、変えたツールを通しで確かめる。

### 7.3. セキュリティのテスト

3.5 の守りのテストである。「なし」の守りには、ツールを変える前にテストを足す。

### 7.4. 受け入れ基準の検証

| AC | 設計 | 確かめ方 |
|---|---|---|
| AC-01 | 2.1 | `/mkarch` が設計の前に確かめた（本書 2.1） |
| AC-02 | 2.1、1.2 の決定 3 | 2.1 の表と `measure.sh select` の出力 |
| AC-03 | 2.1、付録 B | 本書の記録を読む |
| AC-04 | 2.3、1.2 の決定 4 | 本書の記録を読む |
| AC-05 | 2.2、2.4 | 本書の記録を読む |
| AC-06・AC-07 | 3.4.1 | 実装の PR ごとの計測（実装計画の検証の節） |
| AC-08 | 2.2、3.4.1 | `measure.sh spawns` の出力 |
| AC-09 | 8 章 | CI の実行のジョブの時間を記録する |
| AC-10 | 3.4.2 | 名前の集まりの比べのスクリプト |
| AC-11・AC-12 | 3.1、6.2 | `make coverage-compare`、ミューテーションの記録 |
| AC-13 | 3.1、付録 C | 準備を変えたコミットで前提を崩し、ケースが失敗することを見る |
| AC-14 | 3.1 | bash ごとのサブテストを持つ対象のテスト（`decide_launcher_test.go` の `TestDecideLauncherBash32`、`cross_check_state_docs_test.go`）は、bash ごとの実行を残す。PR の差分を読む |
| AC-15 | 3.1 | 設定のシナリオ（`review_records_test.go:887`）は、設定を入れたリポジトリでツールを走らせる今の作りを残す。PR の差分を読む |
| AC-16 | 3.3 | PR の差分を読む |
| AC-17 | 3.2、3.4.3、3.4.4 | カバレッジ、振る舞いの差分、ミューテーション、義務のテスト |
| AC-18 | 1.2 の決定 6 | 契約を変えないので当たらない |
| AC-19 | 3.3 | `decide` の契約のテストの差分が空であることを、PR の差分で読む |
| AC-20 | 3.5 | 守りのテストを取り除いて失敗を見る |
| AC-21 | 3.2.1、3.2.3 | 受け付ける形にない出力を与えるテスト、例外の文の差分 |
| AC-22 | 8 章 | 最後の実装の PR で `make test` と `make lint` |

## 8. 実装の優先順位 (Implementation Priorities)

実装の PR は、次の 3 つに分けることを提案する。境目は実装計画で決める。

1.  **PR-1 テストの側（3.1）:** 減る量が最も大きく（約 109 コア秒）、ツールを変えない。`internal/fastimporttest`、温めたキャッシュ、各パッケージのフィクスチャを変える。
2.  **PR-2 `decide`（3.2.1）:** 判定のツールで、信頼の境界にある。単独の PR にして、守りのテストを足すコミット、ツールのコミット、例外の文の順に入れる。契約を変えないので、ツールを先に `main` に入れる順序の制約（ADR-0014 の決定 1）は当たらない。
3.  **PR-3 `fixprguard` と `mergepr`（3.2.2・3.2.3）:** 守りのテストを先に足す。`internal/gitstate` の例外の文も同じ PR で直す。契約を変えないので、プロトコル番号は上げない。利用者がツールを入れ直す必要もない（入れ直しても振る舞いは同じである）。

**PR ごとの記録:** 実装計画の検証の節に、次のものを記録する。

-   **計測:** PR ごとの割合（AC-06）、起動の内訳（AC-08）、CI のジョブの時間（AC-09）。
-   **全体の CPU 時間（H-05）:** 最後の PR では、BASE と AFTER の全体の CPU 時間も 1 回ずつ測る。目標にはしない。

## 9. 将来の拡張性 (Future Extensibility)

-   **`testsplit`:** `go list` をまとめる手段は、目標に届かないときの予備である。使うときは、ほかの開発ツールを変えることとして、人に尋ねる（要件書 1 章）。
-   **`decide` の契約:** 起動をさらに減らす契約の案は、#1228 で扱う（AC-19）。
-   **Linux の CI:** CI の時間は記録だけにする（AC-09）。Linux では fork の費用が違うので、効果は別に読む。
-   **起動の費用を下げる手段:** 起動を代わりに行う小さなプロセスを置き、起動 1 回あたりの sys を下げる手段は、起動の数を減らさないので採らない（1.1）。

## 付録 A: 設計への申し送りへの対応

| 項目 | 対応 |
|---|---|
| H-01 測り方 | 1.2 の決定 1、2.1。リンクの費用を除くために先にビルドする。パッケージの準備は別に測った（合計 0.22 コア秒）。待たれない子孫はなかった（2.2）。すべての計測で、同じコマンド・フラグ・`GOMAXPROCS` を使う（3.4.1） |
| H-02 起動の内訳の数え方 | 1.2 の決定 2、2.2。ラッパーとトレース。数えられない起動の限界を 2.2 に記した |
| H-03 ツールの側の削減の比べ方 | 2.4。ツールごとに内訳と見込みと危険を並べ、人が決めた（1.2 の決定 5・6・8・10） |
| H-04 共有の準備の隔離と失敗 | 3.1.4。`internal/snapshottest` を使い、失敗はケースに伝える |
| H-05 sys の膨らみ | 2.1 に、全体と単独の合計の差（215.10 コア秒）を記した。最後の PR で全体の CPU 時間を測って記録する（8 章） |
| H-06 着手の時点のテストの形 | 2.2 と 3.1.3。`decide_launcher_test.go` が対象に入ったので、キャッシュの隔離を確かめるケースを空のキャッシュのまま残し、ほかのケースだけ温めたキャッシュを写す |
| H-07 ツールのコミットのカバレッジ | 3.4.3。関数ごとの実行されない文の数で比べる |
| H-08 ツールの振る舞いの差分 | 3.4.4。差分を読むことと、書き込みとネットワークのコマンドの並びの比べ |

## 付録 B: 選んだファイルの最上位のテスト関数（AC-03）

選定のコミットの `_checks/listtests.go` の出力から作った。

-   **`internal/devscripts/review_records_test.go`**（`github.com/isseis/yt2column/internal/devscripts`、7 関数）: `TestCrossCheckKindTable`・`TestReviewRecordsCoverage`・`TestReviewRecordsCrossCheck`・`TestReviewRecordsFableAlias`・`TestReviewRecordsMode`・`TestReviewRecordsReviewRange`・`TestReviewRecordsUnreviewed`
-   **`internal/devscripts/decide_launcher_test.go`**（`github.com/isseis/yt2column/internal/devscripts`、7 関数）: `TestDecideLauncherBash32`・`TestDecideLauncherEnvAndCacheIsolation`・`TestDecideLauncherExitCodes`・`TestDecideLauncherNoWorktreeOrPathWrite`・`TestDecideLauncherOfflineAndStdlibOnly`・`TestDecideLauncherRealDecide`・`TestDecideLauncherTreeIsolation`
-   **`internal/mergepr/mergemain_test.go`**（`github.com/isseis/yt2column/internal/mergepr`、26 関数）: `TestMergemainBeginMergeRestoreFlow`・`TestMergemainBeginPremisesAndNothingToTakeIn`・`TestMergemainBeginRefusesSubdirectory`・`TestMergemainBeginRejectsInvalidPRArg`・`TestMergemainBlockingPathIgnoresLetterCase`・`TestMergemainConflictClassification`・`TestMergemainExtCheckHint`・`TestMergemainMergeChecksArguments`・`TestMergemainMergeIgnoresConfiguredMergeOptions`・`TestMergemainMergeNoFastForward`・`TestMergemainMergeRefusesIgnoredOverwrite`・`TestMergemainProtocolUpdateAndRuleFacts`・`TestMergemainPushAfterItLandedAsksNoRestore`・`TestMergemainPushAfterOriginHasItAsksNoRestore`・`TestMergemainPushChecksParentsAndMain`・`TestMergemainPushChecksProtocolValues`・`TestMergemainPushRejectsNonHeadOrForce`・`TestMergemainPushRejectsOutOfScope`・`TestMergemainPushSuccessRejectedAndUnknown`・`TestMergemainReadsNoAttributesOutsideTheBaseHead`・`TestMergemainRefusesOtherMergeDrivers`・`TestMergemainReportsADRConflictFacts`・`TestMergemainRestoreSafeAndRefusesOtherChanges`・`TestMergemainZeroPRStopsBeforeAnything`・`TestNewMergemainIgnoresTheCallersGitEnvironment`・`TestParseMergemainPRRejectsMalformedValues`
-   **`internal/fixprguard/worktree_flow_test.go`**（`github.com/isseis/yt2column/internal/fixprguard`、29 関数）: `TestFinishAbsorbsFormatting`・`TestFinishAfterOutOfScope`・`TestFinishBuildCheckFailureOutput`・`TestFinishBuildCheckRunnerFailure`・`TestFinishCommitBody`・`TestFinishCommitSubject`・`TestFinishCommitTimeoutStateChanged`・`TestFinishCommitTimeoutUndoFailures`・`TestFinishCommitTimeoutUndoesStage`・`TestFinishDetectsRewrittenMessage`・`TestFinishEmptyJudgedSet`・`TestFinishOrder`・`TestFinishPostCommitTreeCheck`・`TestFinishRefusesUnpinnedChange`・`TestFinishRejectsBodyFile`・`TestFinishStageRollback`・`TestFinishStagesJudgedPathsOnly`・`TestFinishStopsOnIgnoredChange`・`TestFinishStopsOnJudgedSetMismatch`・`TestFinishStopsWhenBuildChecksRewrite`・`TestFinishStopsWhenHooksChangeConfig`・`TestGitCallTimeouts`・`TestInspectLeavesWorkTree`・`TestPushExplicitRefspec`・`TestPushFailure`・`TestPushRechecks`・`TestRoundIgnoresOtherBranchConfig`・`TestRoundStopsAtRightPlace`・`TestWorktreeIgnoresProcessDir`
-   **`internal/coveragecompare/run_test.go`**（`github.com/isseis/yt2column/internal/coveragecompare`、8 関数）: `TestDiffIgnoresUserGitConfig`・`TestExtTestGlobMatchesPackageJSON`・`TestRunAcceptsLargeOutput`・`TestRunCleansUp`・`TestRunDetectsUserStateChange`・`TestRunEndToEnd`・`TestRunStopsOnBaseFailure`・`TestRunStopsOnHeadFailure`
-   **`internal/fixprguard/review_test.go`**（`github.com/isseis/yt2column/internal/fixprguard`、6 関数）: `TestCheckReviewStateInput`・`TestCheckReviewStateLine`・`TestCheckReviewStateOrder`・`TestGitStateErrorText`・`TestPushReviewed`・`TestPushReviewedStops`
-   **`internal/testsplit/boundary_test.go`**（`github.com/isseis/yt2column/internal/testsplit`、5 関数）: `TestBoundaryDeclarations`・`TestBoundaryEveryPackageInOneJob`・`TestBoundaryExampleDirectories`・`TestBoundaryJobDependencies`・`TestBoundaryNoHiddenReads`
-   **`internal/fixprguard/gitstate_test.go`**（`github.com/isseis/yt2column/internal/fixprguard`、18 関数）: `TestBaselineDetectsChange`・`TestBaselineIgnoresIndexAndFetchHead`・`TestBaselineMalformedRejected`・`TestCommitObjectMessage`・`TestConfigDigestAtCurrentDir`・`TestConfigDigestKeepsItsRule`・`TestConfigFileTypeCheckedBeforeGit`・`TestConfigListFailure`・`TestConfigListFailureKinds`・`TestConfigListUnreadable`・`TestDigestErrorWrapping`・`TestGitEnvKeepsGitOnTheWorktree`・`TestGitNotLaunchedAfterConfigChange`・`TestHooksLoopAndInfoNonDirRecorded`・`TestLocateGitDirsErrorText`・`TestOpenRegularErrors`・`TestOtherBranchConfigIgnored`・`TestTopDirGitNameErrsPairEveryWatchedDir`
-   **`internal/fixprroute/fixprroute_test.go`**（`github.com/isseis/yt2column/internal/fixprroute`、15 関数）: `TestClassifyBranchEditsCannotLowerClass`・`TestClassifyDocumentsPR`・`TestClassifyIgnoresGitConfiguration`・`TestClassifyLineMatching`・`TestClassifyOtherReasons`・`TestClassifyPlanPR`・`TestClassifyReadsCommittedTreeAndEveryChange`・`TestClassifyStandaloneAndDeletedDoc`・`TestClassifyUndecidedReasons`・`TestDecidedRejectsInconsistentVerdicts`・`TestNewPRFacts`・`TestParsePRViewRejectsUntrustedTextFields`・`TestResolveCommits`・`TestRoutingRow`・`TestUndecidedKeepsOnlyNamedReasons`
-   **`cmd/fixprguard/main_test.go`**（`github.com/isseis/yt2column/cmd/fixprguard`、38 関数）: `TestAcceptThreadFlagParsing`・`TestAppendPRRun`・`TestBeginNothingToProcess`・`TestBeginOrder`・`TestBeginOutputFenced`・`TestBeginWritesRecord`・`TestCIChecksRun`・`TestCheckCommand`・`TestConfigStopOmitsNames`・`TestFenceSubcommand`・`TestFinishBodyFileRun`・`TestGhRunsWithoutGitVariables`・`TestGhTargetEnvRejected`・`TestIgnoredOutputOmitsNames`・`TestInspectChecksGitStateBeforeGh`・`TestInspectExitCode`・`TestInspectTrustsEveryReviewer`・`TestInteractionLimitsRun`・`TestListRunnerRejectsStderr`・`TestMentionsRun`・`TestOmittedPRUsesCurrentBranch`・`TestParseAppendPR`・`TestParseFinishBodyFile`・`TestPostTextMentionExitsUsage`・`TestPreviousBaselineRejected`・`TestProtocolMismatch`・`TestPushReviewCommand`・`TestReviewCommandsRefuse`・`TestReviewStateRun`・`TestReviewerFlag`・`TestReviewerFlagRepeats`・`TestReviewerOrderIrrelevant`・`TestRoundWithUnchangedTargets`・`TestRunInProcessDir`・`TestSecondReviewerBeginReply`・`TestStopKinds`・`TestStopOutputDetails`・`TestStopReplyNotResolvedWins`
-   **`internal/devguard/deadcode_test.go`**（`github.com/isseis/yt2column/internal/devguard`、2 関数）: `TestMakeDeadcodeScope`・`TestMakeDeadcodeVerdict`
-   **`internal/devscripts/high_review_decision_test.go`**（`github.com/isseis/yt2column/internal/devscripts`、1 関数）: `TestHighReviewDecision`
-   **`internal/devscripts/cross_check_state_docs_test.go`**（`github.com/isseis/yt2column/internal/devscripts`、2 関数）: `TestCrossCheckStateCheckBlock`・`TestCrossCheckStateCheckInfoInLinkedWorktree`

## 付録 C: ケースの前提の検査の一覧（AC-13）

選定のコミットの対象のテストと、それが使うテストの補助にある前提の検査である。メッセージに `checks nothing` を含まないものも、ケースが何も確かめていない状態を失敗にするものは含めた。「CN」は、メッセージに `checks nothing` を含むものに印を付ける。

### `internal/devscripts/review_records_test.go`（22 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 76 | `recordTableForm` | 文書の記録の形が、それぞれの置き換えの印を 1 回ずつ持つ |  |
| 81 | `recordTableForm` | フィクスチャが書く元の記録の行が、文書にある |  |
| 136 | `(*rrFixture).requireProbe` | 試しの配置で、期待する出力が出る（7 か所から呼ぶ） | ○ |
| 277 | `(*rrFixture).mainMerge` | origin/main のマージが、確かめられるマージのコミットである | ○ |
| 323 | `(*rrFixture).partial` | 期待する ID がすべて枝にある |  |
| 380 | `rrSubmodule` | 普通の git がサブモジュールの移動を示さない | ○ |
| 435 | `coverageCases` | コミットのオブジェクトが末尾の空白を保つ | ○ |
| 503 | `coverageCases` | replace ref が、普通の git から c1 の変更を隠す | ○ |
| 741 | `coverageCases` | 属性で、普通の git が計画をバイナリとして示す | ○ |
| 907 | `checkConfigScenarios` | 設定のない実行が、期待する出力の始まりを出す | ○ |
| 920 | `checkConfigScenarios` | 設定のシナリオが、普通の git の出力を変える | ○ |
| 1214 | `TestReviewRecordsCoverage` | 使い回す一覧の名前が、どれもケースに当たる |  |
| 1219 | `TestReviewRecordsCoverage` | 上書きが、どれも使い回すケースに当たる |  |
| 1586 | `crossCheckCases` | x の親が m2 で、merge-base が m3 である | ○ |
| 1669 | `crossCheckCases` | 属性で、普通の git が計画をバイナリとして示す | ○ |
| 2054 | `crossCheckCases` | replace ref が、普通の git でマージの 2 つめの親を変える | ○ |
| 2069 | `crossCheckCases` | graft のファイルが、普通の git でマージの 2 つめの親を変える | ○ |
| 2095 | `crossCheckCases` | 作ったコミットの親を、git がちょうど 1 つ読む | ○ |
| 2580 | `TestCrossCheckKindTable` | PR の種類の表がある |  |
| 2584 | `TestCrossCheckKindTable` | 表に列と 1 行以上の行がある |  |
| 2588 | `TestCrossCheckKindTable` | 対応の表がある |  |
| 2592 | `TestCrossCheckKindTable` | 対応の表に Role の列がある |  |

### `internal/devscripts/decide_launcher_test.go`（9 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 35 | `parseLauncherExtractPaths` | EXTRACT_PATHS の宣言がある |  |
| 39 | `parseLauncherExtractPaths` | EXTRACT_PATHS の塊が閉じている |  |
| 50 | `parseLauncherExtractPaths` | EXTRACT_PATHS の一覧が空でない |  |
| 329 | `TestDecideLauncherOfflineAndStdlibOnly` | go list が、どのパターンのパッケージも返した |  |
| 398 | `TestDecideLauncherOfflineAndStdlibOnly` | 普通の git は、壊していない remote から遅延取得できる |  |
| 432 | `TestDecideLauncherTreeIsolation` | 普通の git は、毒の refs/replace を当てる |  |
| 756 | `TestDecideLauncherEnvAndCacheIsolation` | rm のスタブが削除を止めた（失敗を起こせた） |  |
| 785 | `TestDecideLauncherEnvAndCacheIsolation` | TMPDIR の値が本当に相対である |  |
| 1004 | `TestDecideLauncherExitCodes` | SIGTERM の前に偽の go が始まった |  |

### `internal/mergepr/mergemain_test.go`（0 件）
なし。使う補助（`internal/mergepr/test_helpers_git.go`・`test_helpers.go`）にもない。
### `internal/fixprguard/worktree_flow_test.go`（6 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 285 | `TestFinishPostCommitTreeCheck` | git commit をした（コミットの後の確かめに届く） |  |
| 817 | `TestRoundIgnoresOtherBranchConfig` | ほかのセッションの手順が、設定の一覧を変える |  |
| 1068 | `wantCommitAttempted` | 時間切れにする git commit のスタブに届いた |  |
| 1093 | `TestGitCallTimeouts` | Begin が git を呼んだ |  |
| 1103 | `TestGitCallTimeouts` | Inspect が git を呼んだ |  |
| 1117 | `TestGitCallTimeouts` | 無視されたファイルの一覧が、確かめる呼び出しに入っている |  |

### `internal/coveragecompare/run_test.go`（1 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 599 | `readPIDs` | 偽のテストが PID を書いた |  |

### `internal/fixprguard/review_test.go`（1 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 291 | `TestPushReviewed` | push の前に HEAD が本当に動いた |  |

### `internal/testsplit/boundary_test.go`（8 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 80 | `computeRealModule`（`:59` の `t.Fatal` で失敗にする） | DevCommands が空でない |  |
| 157 | `TestBoundaryJobDependencies` | 製品側だけと開発側だけのパッケージの集まりが空でない |  |
| 188 | `TestBoundaryJobDependencies` | この GOOS のビルドに、確かめるパッケージがある |  |
| 219 | `TestBoundaryEveryPackageInOneJob` | 2 つのジョブの一覧が空でない |  |
| 257 | `TestBoundaryDeclarations` | 根の宣言が空でない |  |
| 283 | `TestBoundaryDeclarations` | モジュールが 1 つ以上のコマンドを持つ |  |
| 374 | `TestBoundaryNoHiddenReads` | go list が、この環境のパッケージを出した |  |
| 401 | `workTreeGoFiles` | 作業ツリーに Go のファイルがある |  |

### `internal/fixprguard/gitstate_test.go`（6 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 289 | `TestBaselineDetectsChange` | 編集の前は compareState が通る |  |
| 341 | `TestBaselineIgnoresIndexAndFetchHead` | fetch が FETCH_HEAD を書いた |  |
| 355 | `TestBaselineIgnoresIndexAndFetchHead` | ステージし直しでインデックスのバイトが変わった |  |
| 552 | `TestOtherBranchConfigIgnored` | 編集が、設定のファイルを変え、一覧を変えない |  |
| 555 | `TestOtherBranchConfigIgnored` | 編集が一覧を変える |  |
| 964 | `TestHooksLoopAndInfoNonDirRecorded` | 編集の前は CheckState が通る |  |

### `internal/fixprroute/fixprroute_test.go`（0 件）
このファイルにはない。使う補助にあるものは、末尾の「テストの補助」の表に挙げる。
### `cmd/fixprguard/main_test.go`（10 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 98 | `TestReviewerFlag` | 正しい引数が --reviewer を持つ |  |
| 261 | `TestGhTargetEnvRejected` | usesGH が、台本の行と合う |  |
| 381 | `TestPreviousBaselineRejected` | 今の基準が v4 で、10 個の欄を持つ |  |
| 433 | `TestConfigStopOmitsNames` | 隠す値が、どれも git config --list にある |  |
| 974 | `TestBeginOutputFenced` | 偽の区切りが、ほかの nonce を使う |  |
| 1262 | `TestStopKinds` | 止まる種類ごとに、状況がある |  |
| 1271 | `TestStopKinds` | 状況の数が、止まる種類の数と同じ |  |
| 1320 | `TestPostTextMentionExitsUsage` | replyArgs が --body-file を持つ |  |
| 1799 | `entryDigests` | ダイジェストを読む記録のファイルがある |  |
| 2417 | `TestRunInProcessDir` | 連結した worktree の .git のファイルが gitdir の行である |  |

### `internal/devguard/deadcode_test.go`（2 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 779 | `TestMakeDeadcodeScope` | deadcode を直接走らせた隔離の実行が通る |  |
| 783 | `TestMakeDeadcodeScope` | フィクスチャが、どの関数も 1 つの根だけから届くようにしている |  |

### `internal/devscripts/high_review_decision_test.go`（9 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 128 | `markersPlanWith` | 見本が、置き換える ': opus' の値を持つ |  |
| 149 | `singlePlanWith` | 見本が、置き換える ': sonnet' の値を持つ |  |
| 179 | `markersPlanWithFencedValue` | 見本が、囲む ': opus' の行を持つ |  |
| 198 | `markersPlanWithTwoValues` | 見本が、2 つにする ': opus' の行を持つ |  |
| 210 | `replaceMappingSection` | 対応の節がある |  |
| 214 | `replaceMappingSection` | 対応の節の後に見出しがある |  |
| 225 | `replaceContextRow` | 行の置き換えが文書を変えた |  |
| 263 | `mappingValidTableWithout` | 役割の行が除かれた |  |
| 553 | `TestHighReviewDecision` | alsoAbsent の名前が、どれもケースに当たる |  |

### `internal/devscripts/cross_check_state_docs_test.go`（4 件）
| 行 | 関数 | 前提 | CN |
|---:|---|---|---|
| 112 | `TestCrossCheckStateCheckInfoInLinkedWorktree` | 次の繰り返しの前に、info の部分が基準に戻った |  |
| 152 | `TestCrossCheckStateCheckBlock` | git status が skip-worktree の変更を示さない | ○ |
| 235 | `TestCrossCheckStateCheckBlock` | git が入れ子の .git のパスを一覧に出さない |  |
| 244 | `TestCrossCheckStateCheckBlock` | 見張るパスで、git status が変わらない | ○ |

### テストの補助（5 件）

| 場所 | 関数 | 前提 | 使う対象のファイル |
|---|---|---|---|
| `internal/fixprguard/test_helpers_git.go:430` | `requireNonRoot` | root でない（権限の失敗が起きる） | `gitstate_test.go` |
| `cmd/fixprguard/test_helpers.go:551` | `validBaseline` | テストの基準のトークンが解析できる | `cmd/fixprguard/main_test.go` |
| `cmd/fixprguard/test_helpers.go:562` | `requireNonRoot` | root でない（同上） | `cmd/fixprguard/main_test.go` |
| `internal/fixprroute/test_helpers.go:40` | `readPlanWords` | plan_words.txt のどの行も '=' を持つ | `fixprroute_test.go` |
| `internal/fixprroute/test_helpers.go:46` | `readPlanWords` | plan_words.txt がすべての語を持つ | `fixprroute_test.go` |

対象のファイルに 78 件、テストの補助に 5 件ある。

**数えなかったもの:**

-   **準備の失敗の扱い:** `t.Fatal(err)` のような準備の失敗、道具が `PATH` にないときの扱い（`internal/devguard/deadcode_test.go:691` の `t.Skip` を含む）。
-   **表の整合の検査:** ケースの名前の重複などである。
-   **`internal/snapshottest` の共有の状態の整合の検査。**
-   **結果の確かめ:** スタブが走ったかどうかのように、期待する結果の表に入っているものは、結果の確かめとして扱った。

## 変更履歴
