# 設計書：ローカルのテストを既定で `-race` なしにし、fixprguard のテストのメモリを減らす

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-09 |
| Review date | 2026-12-09 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像

本タスクは、手元で走らせる Go のテストの実行経路から `-race` を外し、`-race` 付きの全体の実行を新しいターゲット `make test-race` に移す（[01_requirements.md](01_requirements.md)、以下、要件書。F-001・F-002）。あわせて次の 4 つを行う。

- **パーサの時間の期限:** 判定を環境変数 `YT2COLUMN_TEST_TIMING` の下に置く（F-003）。
- **ガード:** フラグの関係をガードのテストで固定する（F-004）。
- **パッケージの一覧:** 製品側と開発側のパッケージの一覧が `-race` の有無で変わらないことを確かめる（F-005）。
- **fixprguard のメモリと計測:** `internal/fixprguard` のテストのメモリ使用量を調べて減らし、変更の前後を計測する（F-006・F-007）。

変えるのは `Makefile`・`.pre-commit-config.yaml`・テストのコード・`internal/testsplit`（開発用のツール）・文書と、タスクの一時スクリプトである。製品のコードと CI のワークフローは変えない。

本書の AC-nn は要件書の受け入れ基準、F-nnn は機能、H-nn は設計への申し送り（[design_handoff.md](design_handoff.md)。対応は付録）を指す。

**設計原則:**

-   **`make test` のフラグを 1 か所で決める。** 手元の実行経路のフラグは、`Makefile` の 1 つの変数から作る。ガードのテストは、`make test` のフラグそのものだけを文字列で固定し、ほかの実行経路は `make test` のフラグとの関係で確かめる（要件書 4.5 節）。
-   **既にある仕組みを使う。** 時間の判定の切り替えは、線形時間のテストが使う `internal/maketestutil` の `TimingEnabled` を使う。ガードのテストは、`internal/devguard` の既存のヘルパー（`makeDryRun`・`goTestCalls`・`splitGoTestArgs`・偽の `go`）を使う。パッケージの一覧の比較は、`ComputeLists` が既に作っている `race` なしの一覧を使い、`go list` を増やさない。
-   **黙って落とさず、止める。** `-race` の有無で一覧が違うときは、どちらかに合わせて黙って進めず、`go test` の前に失敗する（`CLAUDE.md`「Reject, don't normalize」）。
-   **測るものを取り違えない。** 計測は、テストのバイナリの値を、コンパイルやリンクの値と混ぜずに取る。取れない値は推定であることを記録に書く（H-01）。

**設計の際に決めたこと（2026-12-09）:**

-   **全体の実行での常駐サイズの合計の最大値の測り方:** `go test -exec` にラッパーを渡す。ラッパーは、テストのバイナリを `/usr/bin/time -l -o <ファイル>` の下で走らせ、バイナリごとの最大常駐サイズと、走り始めと終わりの時刻を、パッケージごとのファイルに書く。合計の最大値は、同じ時点に走っていたバイナリの最大常駐サイズの和の最大値として求める。これは、実際の合計の最大値を下回らない上限である（6.2 節）。
    -   理由: 一定の間隔で `ps` を取る方法は、間に現れて消えたピークを取り逃がし、値が実際より小さくなりうる。上限なら、1 回の実行の中で同時に載りえたメモリを下回って見せることはない。
    -   この値の限界: この上限は 1 回の実行ごとの値であり、2 つの上限の差は、実際の差の上限にも推定にもならない。区間の重なり方は、テストの時間やパッケージの数で変わるからである。そのため、変更の前後の合計の上限は参考の値として記録し、減った量としては扱わない。前後の値を比べる AC（AC-17）は、パッケージ単位の値だけを使う。
    -   代償: テストのバイナリの親のプロセスが 1 段増える。テストが失敗した回は記録に使わず、止めて人に判断を求める（6.3 節）。
    -   採らなかった案: 一定の間隔で `ps` を取る案、上限と間隔の値の両方を取る案（どの AC も全体の合計の前後の差で合否を決めないので、2 つ目の値を取る手間に見合わない）。
    -   2026-12-09 に人が推奨のとおりに選んだ。
    -   ADR: なし。計測の方法はこのタスクの中で閉じる。
-   **計測のときのビルドキャッシュ:** ビルド済みの状態で測る。組み合わせごとに、計測の前に同じコマンドを 1 回走らせて捨て、ビルドキャッシュを温める（6.2 節）。
    -   理由: 手元のふだんの実行に近い。
    -   採らなかった案: 空のキャッシュで測る案（実時間がコンパイルに支配される）。空のキャッシュは、`GOCACHE` に一時ディレクトリを指定すれば、ユーザーのキャッシュを消さずに作れる。本書の最初の版は、空にするには `go clean -cache` でユーザーのキャッシュを消す必要があると書いていたが、これは誤りで、PR の前のレビューで直した。人の選択は、この誤った理由を見て行われたので、PR のレビューで選択を確かめてもらう。
    -   2026-12-09 に人が推奨のとおりに選んだ。
    -   ADR: なし。計測の条件はこのタスクの中で閉じる。
-   **`-race` の有無で一覧が違うときに止める層:** `Repo.Packages`（`testsplit run` と `testsplit packages` が通る層）で止める。比べるのは、`Repo.Packages` だけが呼ぶ `Lists.JobPatterns` で、違えばエラーを返し、`Repo.Packages` がそれを返す。`classify`（CI の `check-changes` ジョブ）は変えない（3.5 節）。
    -   理由: make のターゲットが走らせるのは `testsplit run` だけで、`classify` は CI の `check-changes` ジョブだけが走らせる（`cmd/testsplit/main.go:10-15`）。そのような PR では、CI のテストのジョブの `testsplit run` が `go test` の前に失敗するので、問題はマージの前に表に出る。`classify` は `-race` 付きの CI のジョブを選ぶだけで、`race` 付きの一覧はそのジョブにとって正しい。
    -   採らなかった案: `ComputeLists` で比べ、`classify` も新しい `Reason` で両方のジョブに倒す案（`Reason` の値と、それを読む `internal/ciskip` の扱いが増えるが、テストのジョブの失敗で既に止まるので、得るものがない）。
    -   2026-12-09 に人が推奨のとおりに選んだ。
    -   ADR: なし。要件書のとおり [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の決定（手元と CI のターゲットが一覧を共有すること）は変えない。
-   **計測用のスクリプトの置き場所:** タスクの `_checks/` に一時スクリプトとしてコミットする（3.7 節）。変更の前と後で同じスクリプトを走らせ、レビューでも中身を読めるようにする。`docs/dev/conventions/requirements_process.md`「Temporary scripts (`_checks/`)」に従う。
    -   採らなかった案: リポジトリに置かず、中身を計画書の記録のコードブロックに書く案（前後で同じものを走らせたことを、コミットで示せない）。
    -   2026-12-09 に人が推奨のとおりに選んだ。
    -   ADR: なし。
-   **手元の実行経路のフラグを持つ `Makefile` の変数:** `make test`・`make doc-guard`・`make test-product`・`make test-dev`・`make test-race` の `go test` のフラグを、`Makefile` の 1 つの変数（3.2 節では仮に `LOCAL_GO_TEST_FLAGS` と呼ぶ。名前は計画で決める）から作る。`make test-race` は、その変数の後に `-race` を足す（H-03）。
    -   理由: 後で `make test` のフラグを変えるとき、`make test-race` などの行を別に直さずに済む。
    -   本書を書く際に決めた。人には尋ねていない。PR のレビューで確かめてもらう。
    -   ADR: なし。変数はこのタスクの中で閉じる。フラグの関係そのものは [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定 2 にある。
-   **ガードのテストの置き場所:** `internal/devguard` の既存のテストを変え、`make test-race` のテストを同じファイル（`internal/devguard/makefile_test.go`）に足す（3.3 節、H-02）。
    -   理由: フラグの関係を確かめるテストは、すべて `internal/devguard` にあり、このパッケージは `DOC_GUARD_PKGS` に含まれる（AC-11）。
    -   本書を書く際に決めた。人には尋ねていない。
    -   ADR: なし。
-   **一覧の比較の範囲:** 比べるのは、そのジョブ（製品側か開発側）のパッケージのうち、`race` 付きの一覧に載るものと、`race` なしの一覧に載るものである。`ComputeLists` が一覧を作るすべてのホストの `GOOS`（`linux` と `darwin`）について比べ、どれか 1 つでも違えば止める（3.5 節）。
    -   理由: AC-12 は「それぞれの側」の一覧を求める。ほかの側だけに影響する違いで、この側のターゲットを止めない。すべての `GOOS` で比べるのは、CI のテストのジョブは `linux` で走るが、`darwin` だけの違いもマージの前に見つけるためである。2 つの `GOOS` の一覧は既にあるので、`go list` は増えない。
    -   本書を書く際に決めた。人には尋ねていない。
    -   ADR: なし。

-   **変更の前に測るコミット:** AC-19 は、変更の前に測ったコミットを「実装の最初のブランチの分岐元」とする。本書は、分岐元にスクリプトだけを足したコミットで測る（6.3 節）。記録には両方の ID と、2 つのコミットの差が `_checks/` の中だけであることを書く。
    -   理由: 前後で同じスクリプトを走らせたことをコミットで示せる。`go list ./...` は `_` で始まるディレクトリを無視するので、測られる Go のコードは分岐元と同じである。
    -   本書を書く際に決めた。人には尋ねていない。AC-19 の文言からの読み替えなので、PR のレビューで確かめてもらう。
    -   ADR: なし。
-   **メモリが逼迫した回を外す:** AC-18 は、各組み合わせを 3 回以上測った各回の値とその中央値を求める。本書は、AC-17 の合否に使う `internal/fixprguard` の `-race` 付きの組み合わせだけ、メモリが逼迫した回を無効にし、有効な回の値で中央値と最大値をとる（3.7 節）。無効な回も記録に残す。
    -   理由: 逼迫した回は最大常駐サイズが小さく出るので、その回を混ぜると、メモリが減っていなくても AC-17 が通りうる。
    -   本書を書く際に決めた。人には尋ねていない。AC-17・AC-18 が合否に使う回を絞るので、PR のレビューで確かめてもらう。
    -   ADR: なし。

本書の `file:line` は、コミット `a5982471`（`origin/main`）で確かめた。

上の各項の ADR の判断のとおり、本 PR に ADR の変更はない。ADR-0038 の決定 2・3 は要件書の PR で更新済みで、本書はそれを実装する。ADR-0038 の食い違いの記述を外すことと、ADR-0016 の古くなる記述を直すことは、実装の PR で行う（3.8 節）。

### 1.1. 概念モデル

テストの実行経路と、それぞれの `-race` の有無の関係を示す。矢印 A → B は「A は B のフラグをそのまま使う」を表す。点線の矢印 A -.-> B は「A は B のフラグに `-race` を足して使う」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    FLAGS[("Makefile の手元のフラグの変数")]
    TEST["make test"]
    HOOK["pre-commit の go-test フック"]
    DG["make doc-guard"]
    SIDE["make test-product<br>make test-dev"]
    RACE["make test-race"]
    CI["make test-product-ci<br>make test-dev-ci<br>make test-ci"]

    TEST --> FLAGS
    HOOK --> TEST
    DG --> FLAGS
    SIDE --> FLAGS
    RACE -.-> FLAGS

    class FLAGS data
    class TEST,HOOK,DG,SIDE,RACE enhanced
    class CI process

    subgraph Legend["Legend"]
        L1[("Makefile の値")]
        L2["変える・足す実行経路"]
        L3["変えない実行経路"]
    end
    class L1 data
    class L2 enhanced
    class L3 process
```

変数の値は `-tags test` である。`CI` の節点は、この変数を使わず、手元の実行経路と関係しないことを示すために置く。pre-commit のフックは `Makefile` の変数を読めないので、`.pre-commit-config.yaml` に `make test` の 1 つ目の `go test` と同じコマンドを書き、ガードのテストが一致を確かめる（3.3 節）。CI の 3 つのターゲットは、今のフラグ（`-tags test -race -count=1`、`make test-ci` はそれに `-coverprofile`）のまま変えない（AC-05）。

**実装の際に決めたこと（2026-12-13）:**

-   **計測のスクリプトの前提の確かめで、スクリプト自身のテストのバイナリを数えない:** 3.7 節の前提の確かめは、スクリプト自身の `go test` が作業用の一時ディレクトリ（`GOTMPDIR`）に作ったテストのバイナリを数えない。
    -   理由: `internal/ytdlpsource` のテストは、`go test` が終わった後も、自分のテストのバイナリの写しを補助のプロセスとして最長で約 3 分残す。そのため、計測自身が残したプロセスで次の回の確かめが止まった。AC-19 が求めるのは、ほかの worktree のテストが走っていなかったことであり、除くのはこの計測自身が作ったバイナリだけである。
    -   代償: 残った補助のプロセスが次の回と重なりうる。眠るだけのプロセスなので、値への影響は小さいとみて受け入れる。重なったかどうかは出力に出ない。
    -   ADR: なし（このタスクの計測のスクリプトの中で閉じる判断である）。
    -   2026-12-13 に、`/runplan` のセッションで人が承認した。
-   **その時点のスワップの使用量と圧縮されたページの数を記録しない:** 3.7 節の「環境の記録」が参考として記録するとした `sysctl vm.swapusage` と `vm_stat` の `Pages stored in compressor` を、計測のスクリプトは記録しない。
    -   理由: どちらも逼迫の判定にも AC-17 の合否にも使わない参考の値である。PR-1 の受け渡しのレビューで記録していないことが見つかったが、足すとスクリプトの変更になり、§1.3（計画書）の決まりで壊し確認と変更の前・PR-1 の時点の計測をすべてやり直すことになる（約 2 時間）。逼迫は、各回の前後の `Compressions` と `Swapouts` の累計の差で判定し、記録している。
    -   代償: 変更の前と後を比べるとき、各回の時点でスワップと圧縮がどれだけ残っていたかを記録から見られない。
    -   ADR: なし（このタスクの計測のスクリプトの中で閉じる判断である）。
    -   2026-12-13 に、`/relayreview` のセッションで人が承認した。

## 2. システム構成

### 2.1. 実行経路と時間の判定

`make test` の流れと、各実行経路でどちらのビルドタグのファイルが走り、どこで時間を判定するかを示す。矢印 A → B は「A が B を走らせる」を表す。点線の矢印 A -.-> B は「A が環境変数 B を設定する」を表す。`make test` の本体は `go test -tags test ./...`（`!race` のファイル）を、`make test-race` は `go test -tags test -race ./...`（`race` のファイル）を走らせる。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    TEST["make test"]
    BODY["make test の本体"]
    PN["make test-parse-norace"]
    ENV[("YT2COLUMN_TEST_TIMING=1")]
    RACE["make test-race"]
    RBODY["make test-race の go test"]
    PARSE["TestParseCopiedLargeInputs"]
    LIN["TestNeutralizedDisplayMarkdownLinearTime"]

    TEST --> BODY
    TEST --> PN
    PN -.-> ENV
    PN --> PARSE
    PN --> LIN
    BODY --> PARSE
    BODY --> LIN
    RACE --> RBODY
    RBODY --> PARSE
    RBODY --> LIN

    class ENV data
    class TEST,BODY,RACE,RBODY,PARSE enhanced
    class PN,LIN process

    subgraph Legend["Legend"]
        L1[("環境変数")]
        L2["変える・足すもの"]
        L3["変えないもの"]
    end
    class L1 data
    class L2 enhanced
    class L3 process
```

2 つの時間のテストは、3 つの実行のどれでも走る。時間を判定するのは、環境変数を設定する `make test-parse-norace` の実行だけである。

- **`make test` の本体（`-race` なし）:** `!race` のファイルの定数で 4 MiB の入力を解析する。`YT2COLUMN_TEST_TIMING` を設定しないので、パーサの期限も線形時間の時間比も判定しない（AC-08）。pre-commit のフックと `make doc-guard`、`make test-product`・`make test-dev` も同じである。
- **`make test-parse-norace`:** 今のまま、`YT2COLUMN_TEST_TIMING=1` を設定し、`-p 1` で 2 つのテストを 1 つずつ走らせる。ここだけが両方の時間を判定する（AC-09）。レシピは変えない（要件書 2.3 節）。
- **`make test-race` と CI のテストのジョブ（`-race` 付き）:** `race` のファイルの定数で 1 MiB の入力を解析し、環境変数があっても時間を判定しない（AC-08）。

### 2.2. コンポーネントの配置

| 場所 | 役割 | 本タスクでの扱い |
|---|---|---|
| `Makefile` | テストのターゲットとフラグの正本 | 変える（3.2 節） |
| `.pre-commit-config.yaml` | pre-commit の `go-test` フック | `entry` から `-race` を外す（3.2 節） |
| `internal/devguard` | フラグの関係のガード | 変えて足す（3.3 節） |
| `internal/transcript` | パーサのテスト | 期限の判定の条件を変える（3.4 節） |
| `internal/testsplit` | 製品側と開発側のパッケージの一覧 | `-race` の有無の比較を足す（3.5 節） |
| `cmd/testsplit` | `testsplit` の入口 | 説明のコメントだけを直す（3.5 節） |
| `internal/publisher`・`internal/writer` | 時間のテストとテストの道具 | コメントだけを直す（3.1 節） |
| `internal/fixprguard` | `fixprguard` の本体とテスト | テストのコードだけを変えうる（3.6 節） |
| `docs/tasks/0156_local_test_without_race/_checks/` | 計測の一時スクリプト | 新しく置く（3.7 節） |
| `CLAUDE.md`・`docs/dev/conventions/package_reference.md`・ADR | 説明 | 実装の後の状態に合わせる（3.8 節） |

## 3. コンポーネント設計

### 3.1. 変更するファイル

| ファイル | 変更 | 内容 | 期待値を変えるテスト |
|---|---|---|---|
| `Makefile` | 変更 | 手元のフラグの変数を足し、`test`・`doc-guard`・`test-product`・`test-dev` で使う。`test-race` を足し、`.PHONY` に加える。`-race` について述べるコメントを直す（3.2 節） | `internal/devguard/makefile_test.go` の `TestPreCommitGoTestMatchesMakeTest`（`:38-63`。`make test` の 1 つ目の `go test` を文字列 `go test -tags test -race ./...` で固定している。`:40`） |
| `.pre-commit-config.yaml` | 変更 | `go-test` フックの `entry` から `-race` を外し、そのフックの説明のコメントを直す（3.2 節） | 同上 |
| `internal/devguard/makefile_test.go` | 変更 | 3.3 節のとおり | - |
| `internal/devguard/product_dev_targets_test.go` | 変更 | 期待値は `make test` のフラグから取るので（`:38-46`）、コードは変えない。`-race` について述べるコメントがあれば直す | - |
| `internal/transcript/copied_format_test.go` | 変更 | `TestParseCopiedLargeInputs`（`:1065`）の期限の判定を、`TimingEnabled` と `copiedParseChecksDeadline` の両方が真のときだけにする。定数の宣言の前のコメント（`:1024-1044`）とテストのコメントを直す（3.4 節） | - |
| `internal/transcript/copied_format_norace_test.go`・`copied_format_race_test.go` | 変更 | 定数の意味と、どの実行がこのファイルを走らせるかを述べるコメントだけを直す（3.4 節） | - |
| `internal/transcript/makefile_test.go` | 変更 | `make test` の本体が `-race` 付きと述べるコメントがあれば直す。`TestMakeTestParseNorace` のコメント（`:43`）の、環境変数が線形時間のテストだけに時間比を求めるという記述を、パーサの期限の判定にも効くことに合わせる。テストのコードは変えない | - |
| `internal/publisher/display_render_race_test.go` | 変更 | このファイルを走らせる実行（「`make test` と `make test-ci`」、`:10`）のコメントだけを直す | - |
| `internal/publisher/testutil/mocks_test.go`・`internal/writer/testutil/mocks_test.go` | 変更 | 「the race detector (make test)」（`:52`、`:199`）のコメントを、`make test-race` と CI のテストのジョブに直す | - |
| `internal/testsplit/lists.go` | 変更 | `race` なしの一覧も `GOOS` ごとに残し、`JobPatterns` で比べる（3.5 節）。make のターゲットが `go test -race` で走ると述べるコメント（`:29-30`・`:64-66`）と、`JobPatterns` の契約のコメント（`:99-104`）を直す | - |
| `internal/testsplit/classify.go` | 変更 | `Packages` が比較のエラーを返し、`PackagesFailureLine` がその理由を書く（3.5 節） | - |
| `internal/testsplit/packages_test.go` | 変更 | 3.5 節のとおり | `host_packages_of_each_job`（`:22`。`race` だけの `internal/rdep` を期待している）、`not_race_only_package_left_out`（`:42`。`!race` だけのパッケージを黙って落とすことを確かめている）、`patterns_sorted_after_the_slash_is_dropped`（`:88-97`。`listedByGOOS` だけを持つ `Lists` を作り、`JobPatterns` の値を 1 つで受けている）。`TestPackagesCommand` の最上位の `repo` を使うほかのサブテストも、`Packages` が比較のエラーを返さない偽のモジュールに替える |
| `cmd/testsplit/main.go` | 変更 | `run` と `packages` の失敗の説明（`:16-38`）に、一覧の比較の失敗を加える。コードは変えない | - |
| `internal/fixprguard/*_test.go` と、ビルドタグ `test` のヘルパー | 変更しうる | 3.6 節の調査で減らせると分かったテストだけ（AC-15） | 変えたテストそのもの |
| `docs/tasks/0156_local_test_without_race/_checks/` | 追加 | 計測の一時スクリプト（3.7 節） | - |
| `CLAUDE.md` | 変更 | 「Test Commands」と「Development Notes」（3.8 節） | `internal/devguard` の `TestProductDevMakeTargets` は、「Test Commands」の 4 つの行の頭を確かめる。`make test-race` の行の有無は確かめない（3.3 節） |
| `docs/dev/conventions/package_reference.md` | 変更 | `internal/testsplit` の行（`:142`）に、足すセンチネルエラーの名前を加える | - |
| `docs/dev/adr/0038-deadcode-and-race-free-timing.md` | 変更 | 決定 2・3 の「食い違い」の項を外す。実装が本書とずれたときは、そのずれも直す（3.8 節） | - |
| `docs/dev/adr/0016-document-test-policy.md` | 変更 | 「2 つのターゲットの `-race` の違い」（`:27`）を、どちらも `-race` なしになった状態に合わせる（3.8 節） | - |

`.github/workflows/` の下のファイルと、`Makefile` の `test-product-ci`・`test-dev-ci`・`test-ci`・`doc-guard-ci`・`test-parse-norace` のレシピは変えない（AC-05、要件書 2.3 節）。`DOC_GUARD_PKGS` の値も変えない（AC-03）。

### 3.2. `Makefile` と `.pre-commit-config.yaml`

-   **手元のフラグの変数:** 値は `-tags test` とする（AC-01）。`test` の 1 つ目の `go test`、`doc-guard` の `go test`、`test-product`・`test-dev` の `run_side_tests` の第 2 引数は、この変数を使う（AC-03・AC-04）。
-   **`make test`:** `$(GOTEST)` に手元のフラグと `./...` を渡す 1 行の後に、今のまま `$(MAKE) --no-print-directory test-parse-norace` の行を置く（AC-01）。
-   **`make test-race`:** 1 行だけのレシピとし、`$(GOTEST)` に手元のフラグ、`-race`、`./...` を渡す（AC-06）。`test-parse-norace` は呼ばない。レシピが 1 つのコマンドなので、make の終了コードは `go test` の終了コードに従う（AC-07）。
-   **`.pre-commit-config.yaml`:** `go-test` フックの `entry` を `tools/without-git-exec-path.sh go test -tags test ./...` にする（AC-02）。フックの説明のコメント（`:4-9`）の「a flag that differs here splits them and drops the race detector from commits」は、キャッシュの分断だけを述べる形に直す。ほかのフックとフィールドは変えない。
-   **コメント:** `Makefile` の `test`（`:91-94`）、`run_side_tests` の説明（`:106-121`）、`test-parse-norace`（`:146-156`。「`make test` calls this from its recipe after the -race run」）、`doc-guard`（`:171-181`）のコメントのうち、`-race` 付きの実行と述べる所を直す。`test-parse-norace` のコメントの、`YT2COLUMN_TEST_TIMING=1` が線形時間のテストだけに時間の比較を求めるという記述（`:151-152`）も、パーサの期限の判定にも効くことに合わせる（AC-21）。`test-race` には、走らせるもの、手順の義務ではないこと、`make test` のキャッシュを使わないことを書く。

`make -n` での読み取り（`doctestutil.FirstGoTestArguments`、`internal/doctestutil/make.go:41-50`）は、変数を展開した後の行を読むので、変数を使っても今のガードの読み方は変わらない。

### 3.3. ガードのテスト（`internal/devguard`）

AC-10 の 5 つの条件を、次のように確かめる。`make -n` の出力の読み取りには、今の `makeDryRun`（`internal/devguard/helpers_test.go:39-42`）、`goTestCalls`・`splitGoTestArgs`（`internal/devguard/makefile_test.go:660-697`）と `doctestutil.FirstGoTestArguments` を使う。

| AC-10 の条件 | 確かめるテスト | 確かめ方 |
|---|---|---|
| `make test` のフラグが `-tags test` だけ | `TestPreCommitGoTestMatchesMakeTest`（変える） | `make -n test` の 1 つ目の `go test` の引数を、フラグとパッケージに分ける。フラグが `["-tags", "test"]`、パッケージが `["./..."]` に等しいことを確かめる。文字列でフラグを固定するのは、ここだけにする |
| pre-commit のフックが AC-02 の形 | `TestPreCommitGoTestMatchesMakeTest`（変える） | 期待する `entry` を、`tools/without-git-exec-path.sh`、`go test`、上で読んだ `make test` の引数をこの順につないで作り、フックの `entry` と比べる。フックのほかのフィールドの確かめ（`:22-30` のコメントのとおり）は変えない |
| `make doc-guard`・`make test-product`・`make test-dev` のフラグが `make test` のフラグに等しい | `TestMakeDocGuardTargets`（変えない）、`TestProductDevMakeTargetsRunTestsplit`（変えない） | 今のまま、`make test` のフラグから期待値を作る（`makefile_test.go:97-100`、`product_dev_targets_test.go:38-46`） |
| `make test-race` が AC-06 の形 | 新しいテスト（例: `TestMakeTestRace`） | `make -n test-race` の `go test` がちょうど 1 つであることを確かめる（`$(MAKE)` の行は `make -n` でも実行され、下位の make の `go test` も出る。レシピに `test-parse-norace` の呼び出しを足す壊し方で、このテストが失敗することを確かめる）。そのフラグから `-race` をちょうど 1 つ除いたものが `make test` のフラグに順まで等しく、パッケージが `["./..."]` に等しいことを確かめる |
| CI のターゲットのフラグ | `TestPreCommitGoTestMatchesMakeTest`（`make test-ci`）、`TestProductDevMakeTargetsRunTestsplit`（`make test-product-ci`・`make test-dev-ci`）、`TestMakeDocGuardTargets`（`make doc-guard-ci`）。どれも変えない | 今のまま確かめる。`make test-ci` は `-tags test`・`-race`・`-count=1`・`./...`、`make test-product-ci`・`make test-dev-ci` は `-tags test -race -count=1` に等しいこと、`make doc-guard-ci` は `-race` を持たないこと |

-   **AC-07（`make test-race` の終了コード）:** 新しいテストで、`PATH` の先頭に偽の `go` を置いて `make test-race` を実際に走らせる。偽の `go` が `0` で終わるときに make が `0` で終わり、`1` で終わるときに `0` 以外で終わることを確かめる。偽の `go` は、`TestMakeDocGuardOutput` の `newDocGuardStub`（`makefile_test.go:708-728`）を使う。この偽の `go` は、切り替えのファイルがあるかどうかで成功と失敗を選べる。今の `docGuardStub.run`（`:970`）は make のターゲットを `doc-guard` に固定しているので、ターゲットを引数に取る形に変え、`TestMakeDocGuardOutput` もそれに合わせる。
-   **テストのコメント:** `TestPreCommitGoTestMatchesMakeTest` のコメント（`:22-37`）の「without -race, drops the data race check from the commit」は、キャッシュの分断だけを述べる形に直す。
-   **AC-11:** `internal/devguard` は既に `DOC_GUARD_PKGS` に含まれる（`Makefile:182-185`）。`TestDocGuardRunsDevGuards`（`makefile_test.go:71-79`）がそれを確かめているので、足すものはない。
-   **`CLAUDE.md` の `make test-race` の行:** ガードで行の有無を確かめない。行の中身は文の確かめになり、`CLAUDE.md`「Document tests check values, structure, and executable examples, never prose」に当たるので、PR のレビューで読む（AC-20 は `manual`）。

### 3.4. パーサの時間の期限（`internal/transcript`）

-   `TestParseCopiedLargeInputs` は、最初に `maketestutil.TimingEnabled(os.LookupEnv)` で `YT2COLUMN_TEST_TIMING` を読む。エラーなら、受け付ける値と読んだ値を示して `t.Fatalf` で失敗する（AC-09。線形時間のテストと同じ読み方。`internal/publisher/display_render_test.go:239-243`）。
-   期限と比べるのは、`TimingEnabled` が真で、かつ `copiedParseChecksDeadline` が真のときだけである（AC-08）。`copiedParseChecksDeadline` は、今のまま「このビルドが期限を判定できるか」を表す。`-race` なしのファイルでは真、`race` のファイルでは偽のままにする。
-   解析の成功、セグメントの数、メモリの確保量の上限の確かめは、環境変数によらず今のまま行う（AC-08）。`t.Logf` での時間の出力も残す。
-   定数の名前（`copiedParseChecksDeadline`）は変えない。線形時間のテストの `neutralizedLinearTimeChecksRatio` と同じく、ビルドが判定できるかを表す定数として意味は保たれ、名前を変えると差分が広がるだけである。
-   `copied_format_norace_test.go` のコメント（`:13-15`）は、期限の判定にはこの定数に加えて環境変数が必要であることを書く。`copied_format_race_test.go` のコメント（`:31-34`）は、このファイルを走らせる実行を「`make test-race` と CI のテストのジョブ、`make test-ci`」に、`!race` のファイルを走らせる実行を「`make test` の本体と `make test-parse-norace`」に直す（AC-21）。定数の宣言の前のコメント（`:1024-1044`。期限を比べるのは `-race` なしのビルドだけと述べる）と `TestParseCopiedLargeInputs` のコメント（`:1050-1064`）も、期限を判定する条件に合わせる。
-   線形時間のテストのコードは変えない。

### 3.5. 製品側と開発側のパッケージの一覧（`internal/testsplit`）

今は、`ComputeLists` が各ホストの構成（`linux`・`darwin` のそれぞれで、`race` のタグありとなし）の一覧を作る。ジョブのパッケージを絞るのに使うのは、そのうち `race` のタグありの一覧だけで、これを `listedByGOOS` に残している（`internal/testsplit/lists.go:59-68`）。`race` なしの一覧も同じ関数の中で作っている（`sides.listed`、`lists.go:148-188`）。

**0140 の設計の決定の変更:**

1.  **元の方針と場所:** [0140 設計書](../0140_dev_tool_test_split/02_architecture.md)「`testsplit packages` は、`race` のタグ付きの一覧で絞る」（`:74`）と 3.4 節の `packages` の項（`:445`）は、`race` のタグ付きの一覧で絞ると定めている。そのため、`//go:build !race` のファイルだけを持つパッケージは、一覧から黙って落ちる。
2.  **例外にする理由:** 手元の `make test-product`・`make test-dev` は `-race` なしで走るので、`race` だけで絞ると、`race` なしでだけビルドされるパッケージを手元の実行から黙って落とす。逆に `race` なしだけで絞ると、CI の `-race` 付きのジョブで、そのパッケージがビルドできずに失敗する。一覧を手元と CI で分ける案は ADR-0057 の共有の決定を変えるので、要件書で採らなかった（要件書 1 章「製品側と開発側のパッケージの一覧の前提」）。
3.  **古い振る舞いを確かめるテスト:** `internal/testsplit/packages_test.go` の `not_race_only_package_left_out`（`:42-57`）と `host_packages_of_each_job`（`:22-40`）。

**変更:**

-   `Lists` に、ホストの `GOOS` ごとの `race` なしの一覧を、今の `listedByGOOS` と同じ形で残す。`go list` は増えない。
-   `JobPatterns` は、ジョブのパッケージのうち `race` 付きの一覧に載るものと、`race` なしの一覧に載るものを、一覧のあるすべての `GOOS` について求める。どの `GOOS` でも 2 つが等しければ、引数の `goos` の一覧を返す。どれかが違えば、新しいセンチネルエラー（例: `ErrRaceListingMismatch`）を返す。このエラーは `fmt.Errorf` で包み、そのメッセージに、どちらか一方だけに載るパッケージとその `GOOS` を書く。シグネチャは次のとおり変わり、契約のコメントもこれに合わせる。

    ```go
    // ErrRaceListingMismatch reports that a job's packages differ between the
    // listing with the race tag and the listing without it.
    var ErrRaceListingMismatch = errors.New("testsplit: the job's packages differ with and without the race tag")

    func (l Lists) JobPatterns(side Side, goos string) ([]string, error)
    ```

-   `Repo.Packages` は、`JobPatterns` のエラーをそのまま返す（AC-12）。空の一覧の確かめ（`ErrEmptyPackageList`）は、比較の後に今のまま行う。
-   `PackagesFailureLine` に `errors.Is(err, ErrRaceListingMismatch)` の分岐を足す。足さないと、今の既定の分岐が `goListReason` を通って `go_list_failed` と書いてしまう（`classify.go:187-192`・`:343-353`）。その分岐は、理由と、`failureDetail`（`%q` で引用し、長さを `maxDetailBytes` に抑える。`classify.go:381-397`）を通したエラーの文を 1 行に書く。パッケージのディレクトリは、ホストの `go list` がこのリポジトリについて出した値で、利用者の入力ではない。
-   `cmd/testsplit` のコードは変えない。`Packages` がエラーを返すと、今のまま `PackagesFailureLine` を標準エラー出力に書いて `1` で終わり、`run` は `go test` を走らせない（`cmd/testsplit/main.go:31-38`）。
-   `Classify` と `ComputeLists` が返す一覧（`ProductJob`・`DevJob`・`Triggers` など）は変えない。`classify` は今のまま `race` 付きと `race` なしの和でジョブを選ぶ。

今の `main` では、`go list -tags test ./...` と `go list -tags test,race ./...` の出力は、`darwin` と `linux` のどちらでも同じである（コミット `a5982471`、macOS で `GOOS` を変えて確かめた）。そのため、この変更で今のターゲットが止まることはない。

### 3.6. `internal/fixprguard` のテストのメモリの調査（F-006）

調べ方を次のとおり定める。使用量の大きいテストの特定と原因の推定までを調査とし、何を変えるかは調査の結果で決める（要件書「fixprguard のメモリを減らす目標」）。

1.  **バイナリを作る:** `go test -c -race -tags test -o <スクラッチパッドのパス> ./internal/fixprguard` で、`-race` 付きのテストのバイナリを作る。ビルドは計測に含めない。
2.  **パッケージ全体の値:** `internal/fixprguard` のディレクトリでバイナリを `/usr/bin/time -l` の下で走らせ、最大常駐サイズと実時間を取る。
3.  **テスト関数ごとの値（AC-13）:** バイナリの `-test.list .` でトップレベルのテスト関数の名前を列挙する。関数ごとに `-test.run '^<名前>$'` を付けて、同じく `/usr/bin/time -l` の下で 1 回ずつ走らせ、最大常駐サイズを取る。関数の数が多く（今は 255。`grep -c '^func Test'` の合計）、時間がかかりすぎるときは、ファイルごとの組で測り、大きい組だけを関数ごとに分けてよい。どちらで測ったかを記録に書く。
4.  **並列の重なりの値:** パッケージ全体を `-test.parallel=1` で走らせた値と、2 の値を比べる。差が大きければ、`t.Parallel` で並列に走るテストのメモリの重なりが原因の 1 つである。
5.  **原因の推定:** 使用量の大きいテストについて、`-test.memprofile` のプロファイルを、確保した量の合計（`go tool pprof -sample_index=alloc_space -top`）で見て、大きな確保をしている場所を探す。プロファイルはバイナリの終わりに書かれるので、既定の使用中の量では、終わる前に解放された一時的な確保が見えない。ピークの大きさは 3 の値で見る。`-race` のシャドウメモリは Go のヒープの外にあるので、プロファイルの値と最大常駐サイズは一致しない。プロファイルは原因の手がかりとして使う。
6.  **減らすかどうか:** 原因ごとに、テストのコードだけで減らせるか、検出の力を保てるかを判断し、記録に書く（AC-14）。本体のコードを変えないと減らせない原因は、記録に書き、利用者の承認を得て別の issue にする（AC-14・AC-15）。

`/usr/bin/time -l` の最大常駐サイズは、テストのバイナリとそれが待った子孫のプロセスのうち、最大のプロセスの値である。どのプロセスの値かは分からない（H-01）。`internal/fixprguard` のテストは `git` などを子のプロセスとして走らせる。本書は、その子のプロセスがテストのバイナリより小さいと仮定し、この値をテストのバイナリの値として扱う。これは確かめた事実ではなく仮定であり、記録にもそう書く。手がかりとして、直接走らせたプロセスだけの値である `peak memory footprint` もあわせて記録する。

テストを変えたときの確かめ（AC-16）は、7 章による。

### 3.7. 計測の一時スクリプト（F-007、`_checks/`）

AC-18 の計測を走らせるスクリプトを、`docs/tasks/0156_local_test_without_race/_checks/` に置く。言語は shell と `awk` を基本とし、別の言語が必要になるときは計画にその理由を書く（`requirements_process.md`「`diff` verification」の「Script」と同じ既定）。スクリプトの分け方とファイルの名前は計画で決める。

-   **持つ機能:**
    -   **パッケージ単位の計測:** 3.6 節の 1・2 と同じ手順で、`internal/fixprguard` を `-race` 付きと `-race` なしでそれぞれ測る。
    -   **全体の計測:** `go test -count=1 -exec <ラッパー> <フラグ> ./...` を `/usr/bin/time -l` の下で走らせ、実時間を取る。ラッパーが書いたファイルから、バイナリの最大常駐サイズの最大値と、合計の最大値の上限を求める（6.2 節）。
    -   **前提の確かめ（AC-19）:** 温めの回を含む各回の前と後に、`go test`・`go build`・`go run`・`go vet`・`go install` のプロセスとテストのバイナリ（名前が `.test` で終わるプロセス）が走っていないことを確かめる。ただし、スクリプト自身の `go test` が作業用の一時ディレクトリに作ったテストのバイナリは除く（テストが残した補助のプロセスで止まらないためである）。前に見つかれば計測せずに、後に見つかればその回を無効にして、`0` 以外で終わる。`gopls` が走らせる短い `go list` などは対象にしない。後の確かめは、スクリプト自身が走らせた `go test` が終わり、待ち終えてから行う。確かめるのは各回の前と後の時点だけで、回の途中で始まって終わった実行は見えない。記録にもそう書く。
    -   **環境の記録:** `go version` を記録し、前後で違えば記録にそう書く。計測する人のシェルや `.envrc` が設定しうる `GOGC`・`GOMEMLIMIT`・`GOMAXPROCS`・`GOFLAGS` は、前後で値が変わると数字が変わるので、これらの設定を外して `go` を走らせる。各回の前と後に、`vm_stat` の累積の数である `Compressions`（圧縮したページの累計）と `Swapouts`（スワップに書き出したページの累計）を記録する。macOS では、メモリが逼迫すると、ページはまず圧縮され、さらに逼迫するとスワップに回る。どちらでもページは常駐の集合から外れ、最大常駐サイズが小さく出る。圧縮はスワップの使用量を変えないので、スワップだけでは逼迫を見逃す。その時点の量であるスワップの使用量（`sysctl vm.swapusage`）と圧縮されたページの数（`Pages stored in compressor`）は、逼迫の判定には使わない。テストのバイナリが終わるとその圧縮されたページとスワップは解放されるので、回の後の値は回の途中の逼迫を表さないからである（macOS 26 の `man vm_stat` で、前の 2 つが累計で、後の 2 つがその時点の量であることを確かめた）。この 2 つは記録しない（冒頭の「実装の際に決めたこと（2026-12-13）」）。圧縮されたページを含む `peak memory footprint`（`/usr/bin/time -l` が同時に出す。直接走らせたプロセスだけの値）も記録する。
    -   **メモリが逼迫した回:** AC-17 の合否に使う `internal/fixprguard` の `-race` 付きの組み合わせでは、`Swapouts` が増えた回と、`Compressions` の増えた数がしきい値（値は計画で決める）を超えた回を無効にする。どちらもマシン全体の値で、ほかのプロセスの分も含むので、無効にする側に倒れる。この組み合わせだけは、回数の上限（例: 6 回。値は計画で決める）まで走らせ、有効な回が 3 回そろえば終える。無効な回も印を付けて出力に残す。上限までに 3 回そろわなければ、スワップと圧縮の値を示して `0` 以外で終わり、人に判断を求める。これは最初から決めた回数の中で走らせるもので、6.3 節が禁じる「黙ってやり直す」ことには当たらない。ほかの組み合わせは AC-17 の合否に使わないので、無効にせず、逼迫したことを記録に印す。
    -   **出力:** 各回の値と中央値、マシンの OS・コア数・物理メモリ、`go version`、走らせたコマンド、測ったコミットを、計画書に写せる形で標準出力に書く（AC-18・AC-19）。全体の合計の値には「バイナリごとの値の和の上限」と書き、バイナリごとの値は、テストのバイナリとそれが待った子孫のプロセスのうち最大のプロセスの値であることを添える。全体の「最大のバイナリ」の値も、子のプロセスの値でありうることを添える。
-   **意図する実行環境:** 計測する開発者の macOS の手元（`main` か、リンクした worktree の作業ツリー）だけである（要件書 4.4 節）。`/usr/bin/time -l -o <ファイル>`（BSD の `time`。macOS 26 の `man time` で `-l` と `-o` を確かめた）に頼る。Linux とクラウドのセッションは対象にしない。
-   **必須の性質:**
    -   **測るべきものを測る:** バイナリごとの値をラッパーから取り、`go` コマンドとコンパイラの値を混ぜない。ラッパーは、記録のファイルを作業ディレクトリ（パッケージのディレクトリ）のリポジトリからの相対パスで名付ける。バイナリの名前で名付けると、`cmd/chief` と `internal/chief` のように同じ名前のバイナリの記録が重なるためである。
    -   **正常な状態で誤って止まらない:** テストが通り、ほかのテストが走っていないときは、値を出して `0` で終わる。
    -   **決められないときは通さない:** 次のときは、値を出さずに `0` 以外で終わり、どの確かめで止まったか、何回目か、足りないか余分なパッケージを、標準エラー出力に 1 行で書く。
        -   `go test` が `0` 以外で終わったとき（原因を問わない。6.3 節）。
        -   記録のファイルのパッケージの集合が、期待する集合と等しくないとき。期待する集合は、同じビルドのフラグ（`-tags test`、`-race` の組み合わせでは `-race` も）の `go list` でテストのファイル（`TestGoFiles` か `XTestGoFiles`）を持つパッケージである。テストのファイルのないパッケージ（今は `cmd/decide` と `prompts`）では `go test` はバイナリを走らせないので、`go list ./...` の全体とは比べない。数でなく集合で比べ、足りなくても余分でも止まる。
        -   ファイルが読めない形のとき。
        -   前提の確かめが、その回を無効にしたとき。逼迫で無効にした回は、上の「メモリが逼迫した回」による。
    -   **呼び出し元を汚さない:** 作業ファイルは作業ツリーの外の一時ディレクトリに置き、中断（`INT`・`TERM`）を含むどの終わり方でも消す。ビルドキャッシュは消さない（温めるだけ）。
-   **ここまでの性質を超える防御:** 入れない。前提の確かめは AC-19 が記録を求める条件（ほかの worktree のテストが走っていないこと）による。環境の記録と、メモリが逼迫した回の扱いを入れるのは、この計測をするマシンが issue #1363 のとおりメモリの足りない 18 GiB の macOS であり、変更の前と後で計測の日が違うからである。
-   **テスト:** コミットしない。壊し方の確かめと記録は、計画書の一時スクリプトの記録に残す（`requirements_process.md`「Temporary scripts (`_checks/`)」）。

### 3.8. 文書、コメント、ADR（F-008）

-   **`CLAUDE.md`「Test Commands」:** AC-20 のとおり書き直す。
    -   `make test`（`:220`）: `-race` なしで全体を走らせ、その後に `make test-parse-norace` を走らせること。
    -   `make test-product`（`:221`）・`make test-dev`: フラグが `make test` の 1 つ目の `go test` と同じ（`-tags test`）であること。`go test` を走らせずに止まる条件に、ジョブのパッケージが `race` のタグの有無で違うことを足す（3.5 節）。`make test-product-ci`・`make test-dev-ci` の行も、同じパッケージを使うので同じく止まることを足す。
    -   pre-commit の `go-test` フックの行（`:226`。今は `go test -tags test -race ./...`）: `go test -tags test ./...` にし、`make test-race` が別であることを足す。
    -   `make test-race` の行を足す。走らせるもの、並行処理を変えたときなどに明示して走らせ、手順の義務ではないこと、マージの前の `-race` 付きの実行は CI のテストのジョブが行うこと、`make test` のキャッシュを使わないこと。
    -   `make test-parse-norace`（`:229`）と `go test -tags test -v ./...`（`:232`）: パーサの期限も、線形時間の時間比と同じく `YT2COLUMN_TEST_TIMING` を設定した `-race` なしの実行でだけ判定すること。直接の `go test` は、どちらも判定しないこと。
    -   `make doc-guard`: フラグが `make test` と同じであることは今のまま。
-   **`CLAUDE.md`「Development Notes」:** pre-commit の `go test` を `go test -tags test -race ./...` と書く所（`:1248`）を、「Test Commands」と同じにする。
-   **コメント:** 3.1 節の表のとおり（AC-21）。
-   **ADR-0038:** 決定 2 と決定 3 の「食い違い」の項（`docs/dev/adr/0038-deadcode-and-race-free-timing.md:65`・`:71`）を外す。ほかの決定と「結果」の文が実装と一致することを読み、ずれがあれば直す（AC-22）。
-   **ADR-0016:** 「2 つのターゲットの `-race` の違いは、ADR-0038 が定める」（`docs/dev/adr/0016-document-test-policy.md:27`）を、`make doc-guard` も `make doc-guard-ci` も `-race` を付けないことと、それを ADR-0038 が定めることに合わせる（AC-22）。
-   ほかの ADR と、`docs/dev/guides/`・`docs/dev/conventions/`・`.claude/commands/` には、手元の実行経路の `-race` を述べる記述はない（`-race` と `race detect` で検索した。コミット `a5982471`）。

## 4. エラーハンドリング設計

-   **`make test-race`:** `go test` の終了コードをそのまま返す（AC-07）。
-   **パーサのテスト:** `YT2COLUMN_TEST_TIMING` が空でも `1` でもないとき、`maketestutil.ErrTestTimingValue` を包んだエラーで、受け付ける値と読んだ値を示して失敗する（AC-09）。
-   **`internal/testsplit`:** 3.5 節の `ErrRaceListingMismatch` を足す。`testsplit run` と `testsplit packages` は、このエラーで `go test` を走らせず、1 行の理由を標準エラー出力に書いて `1` で終わる。理由の行は、`testsplit: ` で始まる今の形に合わせる。
    -   例: `testsplit: the job's packages differ with and without the race tag: "darwin: only with race: internal/x/; only without race: internal/y/"`（形は計画で決める。`Reason` の値は足さない）
    -   この文言は利用者に見せる説明で、呼び出し元はこれを読まない。呼び出し元が読むのは終了コードだけである。
-   **ガードのテスト:** 失敗したとき、読んだ値と期待した値を両方示す（今のガードと同じ形）。
-   **計測の一時スクリプト:** 3.7 節の「決められないときは通さない」による。

## 5. セキュリティ考慮事項

N/A。`docs/dev/security.md` の条件のどれにも当たらない（要件書 4.2 節）。

- `internal/fixprguard` の変更はテストのコードに限る（AC-15）ので、開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）の振る舞いは変わらない。
- `internal/testsplit` の変更は、`go list` の出力から既に作っている 2 つの一覧を比べるだけで、新しい外部の値を読まない。CLAUDE.md の「Declare, don't infer」の `internal/testsplit` の例外の範囲（`go list` が出すディレクトリ）も変わらない。
- 計測の一時スクリプトは、ローカルのプロセスとファイルだけを読み、ネットワークに触れない。

## 6. 処理フローの詳細

### 6.1. `testsplit run` の流れ

矢印は呼び出しと戻り値を表す。

```mermaid
sequenceDiagram
    participant M as make test-product
    participant T as testsplit run
    participant R as Repo.Packages
    participant L as Lists.JobPatterns
    participant G as go test

    M->>T: run product -- -tags test
    T->>R: Packages(product, ホストの GOOS)
    R->>L: JobPatterns(product, GOOS)
    alt race 付きと race なしの一覧が等しい
        L-->>R: パッケージの一覧
        R-->>T: パッケージの一覧
        T->>G: go test -tags test <パッケージ>（プロセスを置き換える）
    else 一覧が違う
        L-->>R: ErrRaceListingMismatch
        R-->>T: エラー
        T-->>M: 1 行の理由、終了コード 1（go test は走らない）
    end
```

### 6.2. 全体の実行の計測

`go test -exec <ラッパー>` は、各パッケージのテストのバイナリを `<ラッパー> <バイナリ> <引数>...` の形で、そのパッケージのディレクトリで走らせる（`go help run` の `-exec`、`go help testflag`）。矢印 A → B は「A が B を走らせるか、B に書く」を表す。点線の矢印 A -.-> B は「A が B を読む」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;

    S["計測のスクリプト"]
    GT["go test -count=1 -exec"]
    W["ラッパー"]
    TB["テストのバイナリ"]
    REC[("バイナリごとの記録<br>最大常駐サイズ・開始・終了")]
    OUT[("各回の値と中央値")]

    S --> GT
    GT --> W
    W --> TB
    W --> REC
    S --> OUT
    S -.-> REC

    class S,W enhanced
    class GT,TB process
    class REC,OUT data

    subgraph Legend["Legend"]
        L1["本タスクの一時スクリプト"]
        L2["既にあるもの"]
        L3[("記録")]
    end
    class L1 enhanced
    class L2 process
    class L3 data
```

1.  **温め:** 組み合わせ（`-race` 付きか、なしか）ごとに、同じコマンドを 1 回走らせて結果を捨てる。ビルドキャッシュを温めるためである。
2.  **計測の各回:** 3 回以上走らせる（AC-18）。各回、`/usr/bin/time -l` で `go test` 全体の実時間を取る。`-count=1` でテスト結果キャッシュを使わない（AC-19）。
3.  **ラッパー:** バイナリの前後で、1 秒より細かい精度の時刻（例: `date +%s.%N`。本書のレビューの際に macOS 26 で使えることを確かめた）を取り、バイナリを `/usr/bin/time -l -o <ファイル>` の下で走らせる。バイナリの標準出力・標準エラー出力・終了コードはそのまま返し、`go test` の読み方を変えない。
4.  **バイナリの最大値:** 各回、記録の最大常駐サイズの最大値をとる。
5.  **合計の上限:** 各回、バイナリごとの区間［開始, 終了］とその最大常駐サイズから、ある時点を含む区間の最大常駐サイズの和の最大値を求める。時刻の精度で丸めるときは、開始を切り下げ、終了を切り上げる。区間が広がるだけなので、上限であることは保たれる。秒単位に丸めると短いバイナリが同じ 1 秒に重なり、上限が粗くなるので、1 秒より細かい時刻を使い、その精度を記録に書く。記録には「上限」と書く（AC-19）。
6.  **中央値:** 組み合わせごとに、3 つの値（バイナリの最大値、合計の上限、実時間）それぞれの中央値をとる。

パッケージ単位の計測（`internal/fixprguard`）は、3.6 節の 1・2 の手順を 3 回以上繰り返す。ビルドを計測から外すため、ラッパーは使わない。

### 6.3. 計測の前と後

-   **変更の前:** 実装の最初のブランチで、最初のコミットに計測のスクリプトだけを入れ、Go のコードを変える前に測る。`go list ./...` は `_` で始まるディレクトリを無視するので、測られるパッケージは分岐元のコミットと同じである。記録には、分岐元のコミットの ID（AC-19）と、スクリプトを入れたコミットの ID を書く。
    -   分岐元のコミットにはスクリプトがないので、分岐元を取り出して測ると、スクリプトを作業ツリーの外に別に用意することになり、前後で同じスクリプトを走らせたことをコミットで示せない。スクリプトだけを足したコミットで測れば、測るパッケージは分岐元と同じで、スクリプトも後の計測と同じになる。
-   **変更の後:** すべての変更（3.6 節の削減を含む）を入れた後に、同じスクリプトで測る。記録には、そのコミットの ID を書く。
-   **ほかのタスクの変更:** タスクを複数の PR に分けると、前と後の計測の間に `main` が進み、ほかのタスクの変更が入る。変更の後の記録には、2 つのコミットの間に入ったほかのタスクのコミットのうち、次の 2 種類を挙げる。
    -   `internal/fixprguard` のテストのバイナリがリンクするこのモジュールのパッケージか、`go.mod`・`go.sum` を変えたもの。リンクするパッケージは、前と後の 2 つのコミットそれぞれの `go list -deps -test -tags test ./internal/fixprguard` と `go list -deps -test -tags test -race ./internal/fixprguard` のうち、このモジュールのものの和である。`internal/fixprguard` のテストのファイルはどれもビルドタグ `test` を持つので、`-tags test` がないと、テストのファイルだけが使うパッケージ（`internal/fixprguard/fixprguardtest` など）が一覧から抜ける。
    -   パッケージを足すか消したもの。

    1 つ目の種類のコミットがあるか、`go version` が前後で違うときは、AC-17 の合否を記録の値だけで決めず、人に示して扱いを決めてもらう。
-   **テストが失敗した回:** ラッパーの下か否か、たまたまか否かを問わず、失敗した回は無効にして計測を止め、失敗したパッケージを人に示して進め方を決めてもらう。失敗した回も記録に残し、黙ってやり直さない。中央値を都合よく選ばないためである。
-   **AC-17 の比較:** 3.6 節でテストのファイルを変えたときは、変更の後の `internal/fixprguard` の `-race` 付きの最大常駐サイズの中央値が、変更の前の各回の値の最大値を超えないことを、記録の値で確かめる。

## 7. テスト戦略

各 AC の確かめ方を示す。壊し方と失敗の確認は、`CLAUDE.md`「Every test must be able to fail for its stated reason」に従い、コミットメッセージに書く。一時スクリプトの壊し方は、計画書の一時スクリプトの記録に書く。

| AC | 確かめ方 |
|---|---|
| AC-01 | `TestPreCommitGoTestMatchesMakeTest`（3.3 節）と、今の `internal/transcript` の `TestMakeTestRunsParseNorace`（`make test` の最後が `test-parse-norace` であること）。`make test` のフラグに `-race` を戻すか `-v` を足して、前者が失敗することを確かめる |
| AC-02 | `TestPreCommitGoTestMatchesMakeTest`。フックの `entry` に `-race` を戻して失敗することを確かめる。`.pre-commit-config.yaml` の差分が `go-test` フックの `entry` の行とそのコメントに限られることは、計画で `diff` の確かめにする |
| AC-03 | `TestMakeDocGuardTargets`。`doc-guard` の行だけに `-race` を戻して失敗することを確かめる。`DOC_GUARD_PKGS` の値が変わらないことは `diff` の確かめにする |
| AC-04 | `TestProductDevMakeTargetsRunTestsplit`。`test-dev` の行だけに `-race` を戻して失敗することを確かめる |
| AC-05 | 3.3 節の CI のターゲットの確かめ（変えないテスト）。`.github/workflows/` と CI の 4 つのレシピが変わらないことは `diff` の確かめにする |
| AC-06 | 新しい `make test-race` のテスト。`-race` を外す、`-race` を 2 つにする、`./...` を変える、`test-parse-norace` を呼ぶ行を足す、のそれぞれで失敗することを確かめる |
| AC-07 | 偽の `go` で `make test-race` を走らせるテスト。レシピを `-` で始めて失敗を無視させると失敗することを確かめる |
| AC-08 | `TestParseCopiedLargeInputs`。パーサを一時的に遅くし（期限を超えるように）、`-race` なしで環境変数なしの実行が通ること、`-race` 付きで環境変数 `1` の実行が通ることを確かめる。確保量の上限を一時的に下げて、環境変数なしでも失敗することを確かめる |
| AC-09 | 同じく遅くしたパーサで、`make test-parse-norace` が失敗することを確かめる。環境変数を `2` にした実行が値の確かめで失敗することを確かめる |
| AC-10 | 3.3 節の各テスト（AC-01〜AC-07 の行の壊し方） |
| AC-11 | 今の `TestDocGuardRunsDevGuards`（変えない） |
| AC-12 | `internal/testsplit/packages_test.go`。偽のモジュールに、`race` 付きの一覧だけに載るパッケージと、`race` なしの一覧だけに載るパッケージをそれぞれ置き、`Packages` が `ErrRaceListingMismatch` を返すことを `errors.Is` で確かめる。`host_packages_of_each_job` などの `Packages` のテストは、`newFakeModule(t)` で作った後に `internal/rdep/` を `linux test`・`darwin test` の一覧にも足した、そのテストだけのモジュールを使い、一覧が等しいときの値を確かめる（`not_race_only_package_left_out` が今 `:45-52` でしている足し方と同じ）。`newFakeModule` と、それを使う `lists_test.go`・`classify_test.go`・`golist_test.go` は変えない。`internal/rdep` が `race` だけにあることは、それらのテストが意図して使っている。`darwin` だけで違う場合を `linux` の `Packages` 呼び出しで止めることも確かめる。`cmd/testsplit` の `run` が `Packages` のエラーで `go test` を走らせないことは、今のテスト（`cmd/testsplit/main_test.go` の `fakeRepo` を使うもの）が確かめる。比較を外して失敗することを確かめる |
| AC-13・AC-14 | 計画書の調査の記録を PR のレビューで読む（`manual`） |
| AC-15 | `diff` の確かめ（`internal/fixprguard` と `cmd/fixprguard` の下の変更されたファイルの一覧） |
| AC-16 | 変えたテストごとに、それが確かめるコードを壊して失敗することを確かめ、コミットメッセージに書く。テストを削除したときは、削除だけのコミットで `make coverage-compare` を通す |
| AC-17 | 計画書の計測の記録の値で確かめる（6.3 節） |
| AC-18・AC-19 | 計測の一時スクリプト（`test`。その記録）と、計画書の記録を PR のレビューで読む |
| AC-20 | PR のレビューで `CLAUDE.md` の記述を読む（`manual`） |
| AC-21 | PR のレビューでコメントを読む（`manual`）。3.1 節の表のファイルを確かめる |
| AC-22 | PR のレビューで ADR を読む（`manual`）。`TestADRRecords` が ADR の形を確かめる |
| AC-23 | `make test`・`make lint`・`make test-race` と、PR の CI |

`make test-race` はこのタスクの中で 1 回は走らせ、`race` のファイルのテストが通ることを確かめる（AC-23 の CI と同じフラグの手元の確かめ）。

## 8. 実装の優先順位

計測の前の値を、どの変更よりも先に取る必要がある（6.3 節）。PR の分け方は計画で決める。

1.  **計測のスクリプトと変更の前の計測:** `_checks/` のスクリプトを入れ、壊し方を確かめ、変更の前の 4 つの組み合わせを測る（AC-18・AC-19）。
2.  **fixprguard の調査と削減:** 3.6 節の調査を行い、テストのコードで減らせるものを減らす（AC-13〜AC-16）。
3.  **パーサの時間の期限:** 3.4 節（AC-08・AC-09）。手順 5 より前に入れる。`make test` の本体を `-race` なしにした時点で、期限を並行の実行の中で判定しないようにするためである。
4.  **パッケージの一覧の比較:** 3.5 節（AC-12）。手順 5 より前に入れる。`make test-product`・`make test-dev` を `-race` なしにする前に、一覧の前提を確かめられるようにするためである。
5.  **フラグの変更とガード:** 3.2 節と 3.3 節（AC-01〜AC-07・AC-10・AC-11）。
6.  **文書とコメント、ADR:** 3.8 節（AC-20〜AC-22）。
7.  **変更の後の計測と AC-17 の確かめ:** すべての変更の後に測る（AC-17〜AC-19）。

## 9. 将来の拡張性

-   本タスクの計測の後もメモリが足りないときは、マシン全体でテストの実行を 1 本ずつにするロックを別の issue で検討する（要件書 2.3 節）。そのときは、本タスクの計測の記録を比べる基準に使える。
-   `!race` か `race` のファイルだけを持つパッケージを後で足すときは、3.5 節の比較で止まる。そのときは、パッケージの作り方を変えるか、一覧の決め方を改めて決める。

## 付録：設計への申し送りへの対応

| 項目 | 採った方法 |
|---|---|
| H-01 メモリの測り方 | パッケージ単位は `go test -c` で作ったバイナリを `/usr/bin/time -l` の下で直接走らせる（3.6 節・6.2 節）。全体は `-exec` のラッパーでバイナリごとの最大常駐サイズと区間を取り、合計の上限を求める（6.2 節）。`-count=1` でテスト結果キャッシュを使わず、ビルドキャッシュは温めた状態で測る（1 章） |
| H-02 ガードの置き場所と `make test-race` の確かめ方 | `internal/devguard/makefile_test.go` の既存のテストを変え、`make test-race` のテストを足す。`make test-race` は `make -n` のフラグから `-race` を 1 つ除いたものが `make test` のフラグに等しいことで確かめる（3.3 節） |
| H-03 タスク 0155 の後の状態からの変更 | 実装の基準は ADR-0038 の決定 1・2 と要件書の AC とし、0155 の文書のフラグの文字列は参照しない。`make test-race` のフラグは `Makefile` の手元のフラグの変数から作る（1 章、3.2 節） |
| H-04 パッケージの一覧の合わせ方 | `Repo.Packages` が通る `Lists.JobPatterns` で `race` 付きと `race` なしの一覧を比べ、違えば `ErrRaceListingMismatch` で止める。`classify` は変えない。偽のモジュールの `internal/rdep` は、`Packages` のテストでは `race` なしの一覧にも載せる（3.5 節） |
| H-05 パーサの時間の期限の切り替え方 | `internal/maketestutil` の `TimingEnabled` を使い、`copiedParseChecksDeadline` との両方が真のときだけ期限を判定する（3.4 節） |

## 変更履歴

- 2026-12-09 承認（isseis、#1368）
- 2026-12-13 セッション中の再承認：計測のスクリプトの前提の確かめで、スクリプト自身の一時ディレクトリのテストのバイナリを数えない（isseis、#未記入）
- 2026-12-13 セッション中の再承認：計測のスクリプトは、その時点のスワップの使用量と圧縮されたページの数を記録しない（isseis、#未記入）
