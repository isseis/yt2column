# 実装計画書：cmd/yt2column と internal/mergepr の直列のテストを並列にして 2 つのパッケージのテストを速くする

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-29 |
| Review date | 2026-11-29 |
| Reviewer | isseis |
| Comments | - |

本計画の F-NNN・AC-NN は [01_requirements.md](01_requirements.md)（以下、要件書）の項番を、節番号は [02_architecture.md](02_architecture.md)（以下、設計書）の節を指す。本タスクに `design_handoff.md` と `implementation_handoff.md` はない。

## 1. 実装の概要 (Implementation Overview)

### 1.1. 目的

`cmd/yt2column` と `internal/mergepr` の独立したトップレベルのテストに `t.Parallel()` を入れ、`cmd/yt2column` と `internal/mergepr` を単独で実行した実時間の中央値を、変更前より短くする（F-001）。`./...` の実時間は縮まらないと考えられ、記録だけにする。テストの判定は変えない（F-002）。直列に残すテストには理由のコメントを書く（F-005）。変更前と変更後の比較は、`_checks/compare.sh` で行う（設計書 3.5 節）。

### 1.2. 実装の原則

-   テストの判定と入力の値は変えない（設計書 1 章の設計原則）。変えてよいのは、`t.Parallel()` の呼び出し、`Serial: ` の理由のコメント、直列に残すテストが呼ぶヘルパー、`newGitRepo` の環境の隔離の仕方だけである（設計書 3.2 節・3.3 節）。
-   製品のコードは変えない（AC-05）。
-   サブテストに新しく `t.Parallel()` を足さない（設計書 1 章）。
-   Go のコメント、識別子、文字列リテラルは英語で書く。

### 1.3. 計画の際に決めたこと（2026-11-29）

-   実装の PR は 1 本とする。フェーズは、比較のスクリプト、`internal/mergepr`、`cmd/yt2column`、計測と記録の 4 つに分ける。
    -   理由: 変更の中心は `t.Parallel()` の機械的な追加で、レビューの観点は「並列にしてはならないテスト（共有の状態、ロックの 2 回目の取得、書いた直後の実行ファイルの起動）を並列にしていないか」に絞れる。AC-01 の判定は、両方のパッケージを変えた後にしかできない。前例はタスク 0128 である。
    -   採らなかった案: PR-1 で `cmd/yt2column`、PR-2 で `internal/mergepr` と計測を行う案。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
-   変更前と変更後の比較は、`_checks/compare.sh` が、マージベースと `HEAD` を一時ディレクトリに clone した 2 つの木で、`go test` を交互に 3 回ずつ実行して行う（設計書 3.5 節）。
    -   理由: 同じ機械で交互に測るので、機械の負荷の揺れが比に入りにくい。実装の前に手で保存した出力と比べると、保存した時点と比べる時点が離れる。
    -   採らなかった案: 実装の前に変更前の値を手で測って保存し、後で比べる案。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
-   本計画書のステップは、書き方 A（`- [ ] **ステップ N-M**`）で書く。chief が確実に読める書き方だからである（タスク 0113 の要件書 1 章）。
    -   ADR: なし。本タスクの中で閉じる。

**実装の際に決めたこと（2026-11-29）:**

-   AC-01 の基準を「`./...` の実時間の中央値が変更前の 90% 以下」から「`cmd/yt2column` と `internal/mergepr` を単独で実行した実時間の中央値が、それぞれ変更前より短い」に変える。`./...` の実時間の中央値の比は記録するが、判定はしない。当初の F-001 の「`./...` の 90% 以下」の目標は、このタスクでは達成しない。
    -   理由: 実装して `_checks/compare.sh` で測ると、`./...` の中央値の比は、測るたびに 0.928、0.977、0.972 と変わり、同じコードを 2 回測ったときのばらつき（約 3〜7%）の範囲だった。パッケージごとの時間を見ると、変更後の `./...` でも `cmd/yt2column` が全体の実時間を決めている（約 83 秒）が、単独では約 46 秒で終わる。残りの時間は、同時に走るほかのパッケージとの CPU の取り合いによるものと考えられ、全体の実時間は 2 つのパッケージではなく CPU の総量で決まっていると考えられる。一方、2 つのパッケージを単独で実行すると、中央値は `cmd/yt2column` が 61.7 秒から 46.5 秒（比 0.754）、`internal/mergepr` が 25.6 秒から 16.9 秒（比 0.660）に短くなり、ばらつきより十分に大きい。並列化の効果は単独の実行で確かめられるので、それを AC-01 の基準にする。全体の実時間を縮めるには CPU の総量を減らす必要があり、#1208 で検討する。
    -   採らなかった案: `./...` の 90% 以下を保つ案（測定のばらつきと同じ大きさの差で、このタスクの範囲では届かない）。`./...` の中央値が変更前より短いことを基準にする案（ばらつきの範囲で、通っても効果の証拠にならない）。
    -   人が選んだ（パッケージ単独の時間で判定し、PR に `./...` が縮まなかったことを書く）。
    -   ADR: なし。本タスクの中で閉じる。

### 1.4. 既存コード調査結果

コミット `2d7cc2f5`（`origin/main`）で確かめた。

-   トップレベルのテストのうち本体の頭で `t.Parallel()` を呼ぶものは、`cmd/yt2column` で 159 のうち 11（直列 148）、`internal/mergepr` で 108 のうち 26（直列 82）である。テストの集合は `go test -tags test -list '^Test'` でとり、本体の頭の `t.Parallel()` を数えた。
-   `t.Setenv`・`t.Chdir` を呼ぶのは、次の箇所である（`grep`）。
    -   `internal/mergepr/test_helpers_git.go:59-60`（`newGitRepo`）
    -   `internal/mergepr/protocolcheck_test.go:255`（`TestReadRevisionProtocols` のサブテスト `GIT_DIR`）
    -   `internal/mergepr/corrections_test.go:256`（`TestTrailerReadingIgnoresConfig`）
    -   `internal/mergepr/mergemain_test.go:1243-1247`（`TestNewMergemainIgnoresTheCallersGitEnvironment`）
    -   `internal/mergepr/mergepr_test.go:1711`（`TestMergeStopsAfterTheMergeKnown`）
    -   `cmd/yt2column/outpath_test.go:123`（`TestOutPathInsideCacheDir`）
    -   `cmd/yt2column/run_test.go:504`（`executionPathRows` の行。`TestRunExecutionPaths` が `run_test.go:929` で使う）
    -   `os.Setenv`・`os.Unsetenv` は `TestMain` の中だけである（`cmd/yt2column/main_test.go:35`・`:41`）。
-   `newGitRepo` を使うのは、`TestRangeLines`・`TestMergedLines`・`TestTrailerReading`・`TestTrailerReadingIgnoresConfig`（`corrections_test.go`）、`TestNewMergemainIgnoresTheCallersGitEnvironment`（`mergemain_test.go`）、`TestBaseCommitReadsTheRefItself`・`TestCheckProtocolHistories`・`TestCheckProtocolSummary`・`TestCheckProtocolUnreadable`・`TestReadRevisionProtocols`（`protocolcheck_test.go`）である（`grep`）。
-   製品の処理の作り方（設計書 3.3 節）:
    -   `newGitRunner`（`internal/mergepr/runner.go:27-29`）は、`gitEnviron`（`:20-22`、プロセスの環境）で git を起動する。
    -   `newProtocolCheck`（`internal/mergepr/protocolcheck.go:423-425`）は runner を受け取る。`gitRepo.Check`（`test_helpers_git.go:166-172`）と `readValues`（`protocolcheck_test.go:180-191`）は、`newGitRunner` でこれを作る。`readValues` を呼ぶのは、直列に残す `TestReadRevisionProtocols` だけである。
    -   `newGitCorrectionSource`（`internal/mergepr/corrections.go:76-78`）は、`reader` と `env` のフィールド（`:65-72`）に `newGitRunner` と `gitEnviron` を入れる。
    -   `newGitRepo` を使う、並列にするテストの中でこれらを呼ぶ箇所は、設計書 3.3 節が並べるとおりである（`grep -n 'newGitRunner\|newGitCorrectionSource\|\.Check('`）。
    -   `takeInEnv`（`test_helpers_git.go:255-266`）は、`t.Setenv` を使わずに隔離した環境を作る、同じパッケージの前例である。ただし `GIT_CONFIG_NOSYSTEM=1` も足すので、そのままは使わない（設計書 3.3 節）。
-   パッケージの変数を差し替えるのは、`TestPrepareRemovesWorkDirOnWriteFailure`（`mergepr_test.go:772`）と `TestPrepareReportsFailedRemovalOfPartialWorkDir`（`mergepr_test.go:808-809`）で、変数は `writeFile`・`removeAllDir`（`internal/mergepr/mergepr.go:240`・`:244`）である（`grep`）。
-   ロック（設計書 1 章・3.2 節）:
    -   `cmd/yt2column` のテストは、`runEnv.run`（`run_test.go:203-205`）で CLI を同じプロセスの中で走らせる。CLI は `internal/job/job.go:105` でキャッシュのディレクトリのロックを取る。`runEnv.run` は、`run_test.go`・`cost_test.go`・`token_test.go`・`signal_test.go` が使う。`run` を直接呼ぶのは `startHolder`（`run_test.go:377-388`）である。
    -   `cachelock.Acquire` を直接呼ぶのは、`signal_test.go:224`（`waitForLockFree`）と `:244`（`TestSIGKILLWithoutYtDlp`）である。`TestSIGKILLWhileYtDlpRuns` は、`waitForLockFree` の後に同じディレクトリで CLI を走らせる（`signal_test.go:208-214`）。
    -   `internal/mergepr` は `internal/cachelock` に依存しない（`go list -deps ./internal/mergepr`）。
-   書いた直後の実行ファイル（設計書 1 章・3.2 節）:
    -   偽の `yt-dlp` は、`internal/transcript/testutil/helpers.go:139-146` の `writeScript` が `os.WriteFile` で書く。`cmd/yt2column` では `run_test.go:379`・`:524`・`:791`・`:1152` と `signal_test.go` がこれを使う（`grep`）。
    -   `newRunEnv` は、どのテストにも tripwire の偽の `yt-dlp` を書く（`run_test.go:127`）。tripwire をわざと起動させるテストに、`TestRunResumeFetchesTranscript` のサブテスト「fetches when the cache is gone」（`run_test.go:1869-1880`）、`TestRunCostLinesBeforeLLM` の「transcript failure」（`cost_test.go:514`）、`TestRunTokenLinesBeforeLLM` の「transcript failure」（`token_test.go:260-264`）がある。CLI が字幕を取りに行くかは、テストごとに確かめる（設計書 3.2 節）。
    -   すでに並列のテストが使い、実行ファイルを書いてすぐに起動するヘルパーに、`writeDeadcodeStub`（`deadcode_test.go:368`）、`deadcode_test.go:423` の `mktemp` のスタブ、`newRecipeStub`（`makefile_test.go:400`）、`preReceive`（`mergemain_test.go:793`）がある（`grep -n '0o7[0-9][0-9])'`）。書き込みを `syscall.ForkLock` で守る（設計書 1 章）。
    -   `syscall.ForkLock` は、`$GOROOT/src/syscall/exec_unix.go:19-65` で定められ、fork の間は書き込みのロックで取られる（`forkpipe.go`・`forkpipe2.go`、Go 1.27.1）。
    -   `newGitCorrectionSource` を通して `rangeLines`・`mergedLines` を呼ぶのは `TestRangeLines`・`TestMergedLines` だけで、ほかの呼び出し（`corrections_test.go:258`・`:738`、`test_helpers.go:387`）は `trailers` だけを使う（設計書 3.3 節）。
    -   タスク 0005 の決定は、`docs/tasks/0005_cli_assembly/03_implementation_plan.md:373`・`:716` にある。
-   `gitInput`（`test_helpers_git.go:82-101`）は、今 `cmdrunner.GitEnv(os.Environ())` で git を起動する（`:89`）。
-   `cmd/yt2column` の git のフィクスチャは、子プロセスの環境を自分で作り、プロセスの環境変数を書き換えない（`cmd/yt2column/test_helpers_gitfixture.go:88`）。子プロセスの CLI の環境は、許可リストで作る（`cmd/yt2column/test_helpers.go:71-74`）。
-   `makeDryRun`（`cmd/yt2column/makefile_test.go`）は、リポジトリのトップレベルで `make -n` を実行する。リポジトリに書かないことは、実装の際に確かめる（設計書 3.4 節）。
-   新しいテストのヘルパーのファイルは要らない。直列に残すテストが呼ぶヘルパーは、既存の `test_helpers.go` に足す（`docs/dev/conventions/test_organization.md`）。

## 2. 実装のステップ (Implementation Steps)

### フェーズ 1: 比較のスクリプト（設計書 3.5 節、AC-01・AC-03・AC-05・AC-06・AC-11）

- [x] **ステップ 1-1**: 比較のスクリプト
    - 追加するファイル: `docs/tasks/0134_serial_test_parallel/_checks/compare.sh`
    - 設計書 3.5 節のとおりに書く。判定は、時間の中央値の比（AC-01）、テストの名前の集合と `fail` の有無（AC-03）、変わったファイルの一覧（AC-05）、直列のテストの `Serial: ` のコメント（AC-06）、`_test.go` の差分の行（AC-11）の 5 つである。判定できないときは終了コード 2 を返す
    - 計測の段と判定の段に分ける（設計書 3.5 節）
    - スクリプトをコミットしてから、テストのファイルに変更のない `HEAD` で端末の前面で実行し、AC-01 と AC-06 が通らず、AC-03・AC-05 が通ることを確かめる（設計書 8 章）。この実行の計測の段の出力を、壊し方の確認の入力にする
    - 各判定が少なくとも 1 つの壊し方で失敗することを、判定の段の入力を壊して確かめる。結果は 7.1 節の一時スクリプトの記録に書く
    - 完了の条件: スクリプトがコミットされ、7.1 節に壊し方の記録がある

### フェーズ 2: internal/mergepr の並列化（設計書 3.2〜3.4 節、F-002〜F-005）

- [x] **ステップ 2-1**: `newGitRepo` の環境の隔離
    - 変えるファイル: `internal/mergepr/test_helpers_git.go`、`newGitRepo` を使う `_test.go`
    - 設計書 3.3 節のとおりに、`newGitRepo` から `t.Setenv` をなくす。代わりに、隔離した環境（`HOME` と `XDG_CONFIG_HOME` の 2 つ）を作り、`gitRepo` が起動する git と、製品の処理に渡す runner の両方に使う。製品の処理の呼び出しのうち、設計書 3.3 節が並べる、並列にするテストの中のものだけを、この runner を通す形に変える。`readValues` と、直列に残すテストの中の呼び出しは変えない
    - 直列に残す `newGitRepo` のテスト（`TestReadRevisionProtocols`・`TestTrailerReadingIgnoresConfig`・`TestNewMergemainIgnoresTheCallersGitEnvironment`・`TestRangeLines`・`TestMergedLines`）のために、今の `newGitRepo` の動きをそのまま残したリポジトリの作り方を足し、これらのテストのリポジトリを作る呼び出しだけをそれに替える（設計書 3.3 節、AC-08・AC-11）
    - `gitRepo` の doc コメントと、このステップのコミットメッセージに、並列のテストが製品の処理を `gitRepo` の runner を通してだけ呼ぶという義務を書く（設計書 3.3 節）
    - 製品の処理の呼び方を変えたテストを、変更の前と後の呼び方とともに 7.3 節に書く（AC-09）
    - コミットした内容の上で、要件書 AC-08 の 2 つの製品の処理を 1 つずつ一時的に壊し、対応するテストが失敗することを確かめる。壊し方は確かめた後に戻し、コミットしない。結果（確かめたコミット、壊し方、失敗したテスト）を 7.4 節に書く（AC-08）
    - 完了の条件: `go test -tags test -race ./internal/mergepr` が通る
- [x] **ステップ 2-2**: `internal/mergepr` のテストの並列化
    - 変えるファイル: `internal/mergepr/*_test.go`・`internal/mergepr/test_helpers.go`
    - ファイルごとに設計書 3.4 節を確かめ、独立したトップレベルのテストに `t.Parallel()` を足す
    - 書いた直後の実行ファイルを起動するテストを探し、直列に残す（設計書 3.2 節・3.4 節）
    - `preReceive`（`mergemain_test.go:793`）の書き込みを、`syscall.ForkLock` の読み取りのロックの中で行うよう変える（設計書 1 章）
    - 直列に残すテストに `Serial: ` の理由のコメントを書く。環境変数と作業ディレクトリのほかの理由で直列に残すテストは、冒頭で `test_helpers.go` に足すヘルパーを呼ぶ（設計書 3.2 節）
    - ヘルパーを足すコミットのメッセージに、正しさの義務（設計書 1 章・3.2 節）を書く。ヘルパーを呼ぶテストの 1 つに一時的に `t.Parallel()` を足し、panic で失敗することを確かめ、そのこともメッセージに書く（`CLAUDE.md`「Performance」「Testing Strategy」）
    - 直列に残したテストとその理由を、7.3 節に書く
    - ファイルの組ごとに `go test -tags test -race ./internal/mergepr` を通してからコミットする
    - 完了の条件: パッケージのテストが通り、7.3 節に記録がある

### フェーズ 3: cmd/yt2column の並列化（設計書 3.2 節・3.4 節、F-002〜F-005）

- [x] **ステップ 3-1**: `cmd/yt2column` のテストの並列化
    - 変えるファイル: `cmd/yt2column/*_test.go`・`cmd/yt2column/test_helpers.go`
    - ファイルごとに設計書 3.4 節を確かめ、独立したトップレベルのテストに `t.Parallel()` を足す。`TestCrossCheckStateCheckBlock` はトップレベルに足すだけで、サブテストに分けない（要件書 1 章）
    - 同じテストの中でキャッシュのディレクトリのロックを 2 回以上取るテストを探す（1.4 節のロックの項）。当たるテストは直列に残す
    - 偽の `yt-dlp` など、書いた直後の実行ファイルを起動するテストを探し、直列に残す（設計書 3.2 節・3.4 節）。`newRunEnv` の tripwire を CLI が起動するテスト（1.4 節）と、signal のテストもこれに当たれば直列に残す
    - `writeDeadcodeStub`・`deadcode_test.go:423` のスタブ・`newRecipeStub` の書き込みを、`syscall.ForkLock` の読み取りのロックの中で行うよう変える（設計書 1 章）
    - 直列に残すテストに `Serial: ` の理由のコメントを書く。環境変数と作業ディレクトリのほかの理由で直列に残すテストは、冒頭で `test_helpers.go` に足すヘルパーを呼ぶ（設計書 3.2 節）
    - ヘルパーを足すコミットのメッセージに、正しさの義務と、ステップ 2-2 と同じ panic の確かめを書く
    - 直列に残したテストとその理由を、7.3 節に書く
    - ファイルの組ごとに `go test -tags test -race ./cmd/yt2column` を通してからコミットする
    - 完了の条件: パッケージのテストが通り、7.3 節に記録がある

### フェーズ 4: 計測と記録（AC-01〜AC-11）

- [x] **ステップ 4-1**: 安定性の確かめ
    - `go test -tags test -race -count=3 ./cmd/yt2column ./internal/mergepr` を実行し、終了コードと実行したコミットを 7.2 節に書く（AC-04）。失敗したテストは、設計書 1 章のとおり直列に戻して理由のコメントを書き、実行し直す。この後に 2 つのパッケージのテストが変わったとき（レビューの直し、`origin/main` の取り込み）は、変えた人が実行し直して 7.2 節を書き直す
    - 完了の条件: 7.2 節に終了コード 0 の記録がある
- [x] **ステップ 4-2**: 計測と記録
    - 計測の前に、同じ機械でほかのテストやビルドなどの重い処理が走っていないかを人に尋ね、走っていないという答えを得てから計測する（要件書 AC-01）。`/runplan` のセッションからは、ほかの workspace の負荷を確かめられないためである。人の答えを記録に書く
    - `git fetch origin main` の後に、`compare.sh` を実行する。実行には 15 分前後かかり、SIGINT・SIGHUP・SIGTERM のどれかが無視された状態で始まると、計測の段は判定できないとして止まる（設計書 3.5 節）。止まったときや、セッションのコマンドの時間制限に収まらないときは、人に端末の前面で実行してもらい、その出力を受け取る
    - どの回かにテストが失敗したときは、設計書 3.5 節の「失敗した実行」のとおりにし、すべての実行を 7.0 節に書く
    - 出力と 2 つのコミットを 7.0 節に書き、7.1 節の実行の記録からその場所を指す（`docs/dev/conventions/requirements_process.md`「Temporary script record」）
    - PR を作る前に、計測したコミットから `HEAD` までの `git diff --name-only` が、本タスクのディレクトリの下のファイルだけであることを確かめる。ほかのファイルが変わっていれば、`compare.sh` を実行し直す
    - AC-01（パッケージ単独の実時間が変更前より短い）が通らないときは、作業を止めて人に知らせる。サブテストを並列にすることは、設計書 1 章のとおり決定の変更になる
    - `make fmt`・`make test`・`make lint` を通す（AC-10）
    - PR の説明に、`compare.sh` の出力（各回の実時間、2 つの中央値、その比、2 つのコミット、直列のテストの一覧）を写す（AC-02・AC-07）
    - 完了の条件: 7 章の記録があり、`make fmt`・`make test`・`make lint` が通る

### PR-1 作成ポイント: parallel top-level tests of cmd/yt2column and internal/mergepr

**対象ステップ**: 1-1 / 2-1 / 2-2 / 3-1 / 4-1 / 4-2

**推奨タイトル**: `test(0134): cmd/yt2column と internal/mergepr の直列のテストを並列にする`

**レビュー観点**: プロセス全体の状態・パッケージの変数・ロックの 2 回目の取得に頼るテストを並列にしていないか / 書いた直後の実行ファイルを起動するテストを直列に残し、すでに並列のスタブのヘルパーを ForkLock で守っているか / newGitRepo の変更で git の設定の隔離と製品の処理の確かめる内容が保たれているか / compare.sh の記録が AC-01・AC-03・AC-05・AC-06・AC-11 を満たすか

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 2-2・3-1 は並行性に関わる危険度の高い単独のステップで、ステップ 2-1 は製品の処理の呼び方を変える。`high` 役割のモデルより軽いモデルがプロセス全体の状態やロックの 2 回目の取得を見落として並列にすると、`-race -count=3` でも見つからないまれな失敗を持ち込む

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1225
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装の順序とマイルストーン (Implementation Order and Milestones)

### 3.1 マイルストーン

| マイルストーン | 成果物 |
|---|---|
| M1（フェーズ 1） | 比較のスクリプトとその壊し方の記録 |
| M2（フェーズ 2） | `internal/mergepr` の並列化、`newGitRepo` の変更、直列に残したテストの一覧 |
| M3（フェーズ 3） | `cmd/yt2column` の並列化、直列に残したテストの一覧 |
| M4（フェーズ 4） | `-count=3` の記録、計測の記録 |

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 2-1 / 2-2 / 3-1 / 4-1 / 4-2 | 比較のスクリプト、2 つのパッケージの並列化、計測と記録 | standard+high-review | auto |

## 4. テスト戦略 (Test Strategy)

-   新しいテストは足さない。既存のテストの判定と入力は変えない（1.2 節）。製品の処理の呼び方を変えたテスト（ステップ 2-1）は 7.3 節に記録し、判定と入力が変わっていないことを PR のレビューで読む（設計書 7 章）。
-   AC-01・AC-03・AC-05・AC-06・AC-11 は、`compare.sh` の実行で確かめる。スクリプトの各判定が失敗できることは、ステップ 1-1 の壊し方の確認で確かめる。
-   AC-04 は、`-race -count=3` の実行で確かめる。
-   AC-08 は、ステップ 2-1 で製品の処理を一時的に壊して確かめる。AC-09 は、7.3 節の記録を PR のレビューで読む。
-   AC-10 は、`make test` と `make lint` で確かめる。
-   直列に残すテストのヘルパー（設計書 3.2 節）は、並列にすると panic することをステップ 2-2・3-1 で確かめる。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| 並列のテストが子プロセスを起こした間に、ほかのテストが閉じたはずのロック（flock）がその子プロセスに引き継がれて残り、そのテストが次にロックを取るときに失敗する。まれにしか起きず、`-count=3` では見つからないことがある | 同じテストの中でロックを 2 回以上取るテストを直列に残し、ヘルパーで固定する（設計書 1 章・3.2 節） |
| `newGitRepo` から `t.Setenv` をなくしたことで、利用者の git の設定が製品の処理に届く | 並列にするテストは隔離した環境の runner で製品の処理を呼び、直列に残すテストは `t.Setenv` で隔離を保つ（設計書 3.3 節） |
| 製品の処理の呼び方を変えたテストが、`newGitRunner` などの作り方を確かめなくなる | `newGitRunner`・`newGitCorrectionSource`・`gitEnviron` は、直列に残すテストから引き続き呼ばれる（設計書 3.3 節）。呼び方を変えたテストを 7.3 節に記録して PR のレビューで読む |
| 並列の負荷で、実際の時間で待つテスト（signal のテストなど）が遅れて失敗する | ステップ 4-1 で `-count=3` を実行し、失敗したテストは直列に戻す。判定の時間は変えない（設計書 1 章） |
| トップレベルの並列化だけでは AC-01 に届かない | ステップ 4-2 で止めて人に知らせる。サブテストの並列化は決定の変更として扱う（設計書 1 章） |
| テストのヘルパーが作る runner が、製品の `newGitRunner` の作り方を写したものになり、後で `newGitRunner` が変わっても並列のテストに伝わらない | ヘルパーの runner は `newGitRunner` と同じく `cmdrunner.GitEnv` を通す（設計書 3.3 節）。`newGitRunner` そのものは、直列に残すテストが引き続き呼ぶ |
| 並列のテストが書き込み中に fork した子プロセスが、ほかのテストの書いたばかりの実行ファイルの書き込みの fd を持ち、その起動が Linux で `ETXTBSY` で失敗する。手元の macOS では起きない | 書いた直後の実行ファイルを起動するテストを直列に残す（設計書 1 章・3.2 節、タスク 0005 の決定）。すでに並列のテストのスタブのヘルパーは、書き込みを `syscall.ForkLock` で守る（設計書 1 章） |
| `newGitRepo` を使う並列のテストが、後で製品の処理を `newGitRunner(r.Dir)` などで直接呼び、利用者の git の設定がテストに届く | 機械的には防げないので、`gitRepo` の doc コメントとコミットメッセージに義務を書き、PR のレビューで読む（設計書 3.3 節） |
| 計測の間にほかの重い処理が走り、比が歪む | 計測の前に人に尋ねる（ステップ 4-2）。交互に 3 回ずつ測り、中央値で比べる（設計書 3.5 節） |
| 並行して、同じテストのファイルを変えるほかのタスク（#1181・#1208 など）の PR が先にマージされる | 衝突は、`origin/main` を取り込んで解く。取り込みで 2 つのパッケージのテストが変わったら、`compare.sh` と `-race -count=3` を実行し直す（7.1 節・7.2 節） |

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 2-1 / 2-2 / 3-1 / 4-1 / 4-2）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 種類 | 検証 |
|---|---|---|
| AC-01 | `diff` | `_checks/compare.sh` の、2 つのパッケージを単独で実行した時間の中央値の判定。`./...` の中央値の比は記録だけで、判定しない。この行の記録は、2 つのコミットと出力を置いた 7.0 節である |
| AC-02 | `manual` | PR のレビューで、7.0 節と PR の説明に、各回の実時間、2 つの中央値、その比、2 つのコミット、計測の間の負荷についての確認があることを読む |
| AC-03 | `diff` | `_checks/compare.sh` の名前の集合と `fail` の有無の判定。この行の記録は、2 つのコミットと出力を置いた 7.0 節である |
| AC-04 | `test` | `go test -tags test -race -count=3 ./cmd/yt2column ./internal/mergepr` の実行。記録は 7.2 節に書く |
| AC-05 | `diff` | `_checks/compare.sh` の変わったファイルの一覧の判定。この行の記録は、2 つのコミット、出力、差分の全体のファイルの一覧を置いた 7.0 節である |
| AC-06 | `static` | `_checks/compare.sh` の `Serial: ` のコメントの判定（7.1 節の一時スクリプトの記録）。出力は 7.0 節に書く |
| AC-07 | `manual` | PR のレビューで、7.0 節に `_checks/compare.sh` が出した直列のテストの一覧（パッケージ、テストの名前、理由）がそのまま写されていることを読む。一覧のテストの集合は AC-06 の判定が出すので、7.3 節は理由をこの一覧から引く |
| AC-08 | `test` | 製品の処理を一時的に壊して 1 回だけ行う確かめ（ステップ 2-1）。壊すと失敗するテストは `internal/mergepr::TestReadRevisionProtocols`・`internal/mergepr::TestNewMergemainIgnoresTheCallersGitEnvironment`（`gitEnviron` を壊す）、`internal/mergepr::TestTrailerReadingIgnoresConfig`（`newTrailerRunner` を壊す）。記録は 7.4 節に書く |
| AC-09 | `manual` | PR のレビューで、7.3 節の呼び方を変えたテストの一覧を、PR の差分と照らして読む |
| AC-10 | `test` | `make test`・`make lint` |
| AC-11 | `diff` | `_checks/compare.sh` の `_test.go` の差分の行の判定。この行の記録は、2 つのコミット、出力、判定の段が表示した行を置いた 7.0 節である。表示した行は、PR のレビューで AC-09 の記録と照らして読む |

### 7.0. `compare.sh` の出力（AC-01・AC-03・AC-05・AC-06・AC-07・AC-11）

ステップ 4-2 で書いた。`_checks/compare.sh all` を、クリーンな作業ツリーで、`PATH` の先頭を実の git にして、`3239add6f91917f0673ade4eb81f59e9820f1fa8`（変更後。テストのファイルは、この後 7.2 節の確認まで変わっていない）で実行した。変更前はマージベース `694c769f54107e489386ddb14405b7cbc880c2a2` である。計測の間の負荷について、人に尋ね、2 度とも「ほかに重い処理は走っていない」という答えを得た。1 度目の実行は、人が「バックグラウンドで重い処理が走っている」と知らせたので、途中で止めて捨てた。人が「重い処理が終わった」と知らせた後の実行が、次の出力である（2026-11-30。`exit=0`）。

AC-01 の結果: `cmd/yt2column` を単独で実行した中央値は 61.7 秒から 46.5 秒（比 0.754）、`internal/mergepr` は 25.6 秒から 16.9 秒（比 0.660）で、どちらも変更後が短い。`./...` の中央値は 88.1 秒から 85.6 秒（比 0.972）で、同じコードを測り直したときのばらつき（0.928、0.977、0.972）の範囲であり、判定していない（1.3 節）。AC-07 の直列のテストの一覧は、この出力の末尾の AC-06 の節（19 件）と、下の補足の一覧（21 件）である。最終の一覧は、補足のものである。

```text
run 1 base: 88.1s (go test exit 0)
run 1 head: 82.5s (go test exit 0)
run 2 base: 86.1s (go test exit 0)
run 2 head: 85.6s (go test exit 0)
run 3 base: 95.7s (go test exit 0)
run 3 head: 92.5s (go test exit 0)
pkg cmd/yt2column run 1 base: 61.7s
pkg internal/mergepr run 1 base: 25.5s
pkg cmd/yt2column run 1 head: 49.1s
pkg internal/mergepr run 1 head: 17.3s
pkg cmd/yt2column run 2 base: 62.6s
pkg internal/mergepr run 2 base: 25.9s
pkg cmd/yt2column run 2 head: 45.9s
pkg internal/mergepr run 2 head: 16.9s
pkg cmd/yt2column run 3 base: 60.8s
pkg internal/mergepr run 3 base: 25.6s
pkg cmd/yt2column run 3 head: 46.5s
pkg internal/mergepr run 3 head: 16.8s
base commit: 694c769f54107e489386ddb14405b7cbc880c2a2
head commit: 3239add6f91917f0673ade4eb81f59e9820f1fa8
AC-01 ./... times: base [88.1 86.1 95.7 ] head [82.5 85.6 92.5 ]
AC-01 ./... medians (not judged): base 88.1s head 85.6s ratio 0.972
AC-01 cmd/yt2column alone: base [61.7 62.6 60.8 ] head [49.1 45.9 46.5 ]
AC-01 cmd/yt2column alone medians: base 61.7s head 46.5s ratio 0.754
AC-01 internal/mergepr alone: base [25.5 25.9 25.6 ] head [17.3 16.9 16.8 ]
AC-01 internal/mergepr alone medians: base 25.6s head 16.9s ratio 0.660
AC-03 names per run:    12273 (pass+skip), skipped:
  skip github.com/isseis/yt2column/cmd/yt2column TestOutPathInsideCacheDirCaseVariant
  skip github.com/isseis/yt2column/internal/cachelock TestLockInheritedHelperProcess
  skip github.com/isseis/yt2column/internal/cmdrunner TestEscapedDescendantHelperProcess
  skip github.com/isseis/yt2column/internal/snapshottest TestChildScenario
  skip github.com/isseis/yt2column/internal/ytdlpsource TestDetachedDescendantHelperProcess
  skip github.com/isseis/yt2column/internal/ytdlpsource TestExecutorHelperProcess
AC-05 changed files:
  M	cmd/yt2column/adr_candidates_docs_test.go
  M	cmd/yt2column/adr_test.go
  M	cmd/yt2column/copied_transcript_docs_test.go
  M	cmd/yt2column/cost_test.go
  M	cmd/yt2column/cross_check_state_docs_test.go
  M	cmd/yt2column/deadcode_test.go
  M	cmd/yt2column/devbuild_docs_test.go
  M	cmd/yt2column/devdeps_test.go
  M	cmd/yt2column/docpaths_test.go
  M	cmd/yt2column/docs_test.go
  M	cmd/yt2column/extension_docs_test.go
  M	cmd/yt2column/fixpr_docs_test.go
  M	cmd/yt2column/git_env_test.go
  M	cmd/yt2column/integration_env_test.go
  M	cmd/yt2column/makefile_test.go
  M	cmd/yt2column/outpath_test.go
  M	cmd/yt2column/output_layout_docs_test.go
  M	cmd/yt2column/readme_structure_test.go
  M	cmd/yt2column/readme_sync_test.go
  M	cmd/yt2column/review_mention_docs_test.go
  M	cmd/yt2column/review_records_test.go
  M	cmd/yt2column/run_test.go
  M	cmd/yt2column/settings_test.go
  M	cmd/yt2column/signal_test.go
  M	cmd/yt2column/skills_docs_test.go
  M	cmd/yt2column/store_listing_test.go
  M	cmd/yt2column/tasks_test.go
  M	cmd/yt2column/test_helpers.go
  M	cmd/yt2column/token_test.go
  M	docs/tasks/0134_serial_test_parallel/01_requirements.md
  M	docs/tasks/0134_serial_test_parallel/02_architecture.md
  M	docs/tasks/0134_serial_test_parallel/03_implementation_plan.md
  A	docs/tasks/0134_serial_test_parallel/_checks/compare.sh
  M	internal/mergepr/corrections_test.go
  M	internal/mergepr/mergemain_test.go
  M	internal/mergepr/mergepr_test.go
  M	internal/mergepr/protocolcheck_test.go
  M	internal/mergepr/runner_test.go
  M	internal/mergepr/test_helpers.go
  M	internal/mergepr/test_helpers_git.go
AC-11 diff lines outside the allowed kinds (read against the AC-09 record):
  cmd/yt2column/deadcode_test.go: +	"syscall"
  cmd/yt2column/deadcode_test.go: -	if err := os.WriteFile(stub.path, []byte(script), 0o755); err != nil {
  cmd/yt2column/deadcode_test.go: +	// The write holds syscall.ForkLock for reading, so no other test's fork can
  cmd/yt2column/deadcode_test.go: +	// copy the open file descriptor into a child process before the file is
  cmd/yt2column/deadcode_test.go: +	// closed; such a copy makes the later exec of the file fail with ETXTBSY on
  cmd/yt2column/deadcode_test.go: +	// Linux. os/exec holds the lock for writing while it forks.
  cmd/yt2column/deadcode_test.go: +	syscall.ForkLock.RLock()
  cmd/yt2column/deadcode_test.go: +	err := os.WriteFile(stub.path, []byte(script), 0o755) //nolint:gosec // the stub must be executable
  cmd/yt2column/deadcode_test.go: +	syscall.ForkLock.RUnlock()
  cmd/yt2column/deadcode_test.go: +	if err != nil {
  cmd/yt2column/deadcode_test.go: -	if err := os.WriteFile(filepath.Join(dir, "mktemp"), []byte(script), 0o755); err != nil {
  cmd/yt2column/deadcode_test.go: +	// The write holds syscall.ForkLock for reading, so no other test's fork can
  cmd/yt2column/deadcode_test.go: +	// copy the open file descriptor into a child process before the file is
  cmd/yt2column/deadcode_test.go: +	// closed; such a copy makes the later exec of the file fail with ETXTBSY on
  cmd/yt2column/deadcode_test.go: +	// Linux. os/exec holds the lock for writing while it forks.
  cmd/yt2column/deadcode_test.go: +	syscall.ForkLock.RLock()
  cmd/yt2column/deadcode_test.go: +	err := os.WriteFile(filepath.Join(dir, "mktemp"), []byte(script), 0o755) //nolint:gosec // the wrapper must be executable
  cmd/yt2column/deadcode_test.go: +	syscall.ForkLock.RUnlock()
  cmd/yt2column/deadcode_test.go: +	if err != nil {
  cmd/yt2column/makefile_test.go: -	if err := os.WriteFile(path, []byte(content), mode); err != nil { //nolint:gosec // a stub file inside the test's temporary directory
  cmd/yt2column/makefile_test.go: +	// The write holds syscall.ForkLock for reading, so no other test's fork can
  cmd/yt2column/makefile_test.go: +	// copy the open file descriptor into a child process before the file is
  cmd/yt2column/makefile_test.go: +	// closed; such a copy makes the later exec of the file fail with ETXTBSY on
  cmd/yt2column/makefile_test.go: +	// Linux. os/exec holds the lock for writing while it forks.
  cmd/yt2column/makefile_test.go: +	syscall.ForkLock.RLock()
  cmd/yt2column/makefile_test.go: +	err := os.WriteFile(path, []byte(content), mode) //nolint:gosec // a stub file inside the test's temporary directory
  cmd/yt2column/makefile_test.go: +	syscall.ForkLock.RUnlock()
  cmd/yt2column/makefile_test.go: +	if err != nil {
  internal/mergepr/corrections_test.go: -	r := newGitRepo(t)
  internal/mergepr/corrections_test.go: +	r := newProcessEnvGitRepo(t)
  internal/mergepr/corrections_test.go: -	origin := newGitRepo(t)
  internal/mergepr/corrections_test.go: +	origin := newProcessEnvGitRepo(t)
  internal/mergepr/corrections_test.go: -	local := newGitRepo(t)
  internal/mergepr/corrections_test.go: +	local := newProcessEnvGitRepo(t)
  internal/mergepr/corrections_test.go: -	r := newGitRepo(t)
  internal/mergepr/corrections_test.go: +	r := newProcessEnvGitRepo(t)
  internal/mergepr/corrections_test.go: -	src := newGitCorrectionSource(t.TempDir())
  internal/mergepr/corrections_test.go: +	src := r.CorrectionSource(t.TempDir())
  internal/mergepr/mergemain_test.go: +	"syscall"
  internal/mergepr/mergemain_test.go: -	if err := os.WriteFile(filepath.Join(dir, "pre-receive"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil { //nolint:gosec // the hook must be executable
  internal/mergepr/mergemain_test.go: +	// The write holds syscall.ForkLock for reading, so no other test's fork
  internal/mergepr/mergemain_test.go: +	// can copy the open file descriptor into a child process before the file
  internal/mergepr/mergemain_test.go: +	// is closed; such a copy makes the later exec of the hook fail with
  internal/mergepr/mergemain_test.go: +	// ETXTBSY on Linux. os/exec holds the lock for writing while it forks.
  internal/mergepr/mergemain_test.go: +	syscall.ForkLock.RLock()
  internal/mergepr/mergemain_test.go: +	err := os.WriteFile(filepath.Join(dir, "pre-receive"), []byte("#!/bin/sh\n"+script+"\n"), 0o700) //nolint:gosec // the hook must be executable
  internal/mergepr/mergemain_test.go: +	syscall.ForkLock.RUnlock()
  internal/mergepr/mergemain_test.go: +	if err != nil {
  internal/mergepr/mergemain_test.go: -	r := newGitRepo(t)
  internal/mergepr/mergemain_test.go: +	r := newProcessEnvGitRepo(t)
  internal/mergepr/protocolcheck_test.go: -	r := newGitRepo(t)
  internal/mergepr/protocolcheck_test.go: +	r := newProcessEnvGitRepo(t)
  internal/mergepr/protocolcheck_test.go: -		elsewhere := newGitRepo(t)
  internal/mergepr/protocolcheck_test.go: +		elsewhere := newProcessEnvGitRepo(t)
  internal/mergepr/protocolcheck_test.go: -	reader := gitReader{run: newGitRunner(r.Dir)}
  internal/mergepr/protocolcheck_test.go: +	reader := gitReader{run: r.Runner(r.Dir)}
AC-06 serial tests (package, test, reason):
  cmd/yt2column | TestRunCostLinesBeforeLLM | the transcript failure row makes the CLI start the yt-dlp tripwire script that newRunEnv wrote.
  cmd/yt2column | TestCoverageCompareRecipeForwardsSignal | it writes stub executables with newRecipeStub and has make start them at once.
  cmd/yt2column | TestOutPathInsideCacheDir | it calls t.Chdir.
  cmd/yt2column | TestRunExecutionPaths | a table row calls t.Chdir, and rows make the CLI run fake yt-dlp scripts written in the test.
  cmd/yt2column | TestRunEscapesUntrustedText | a row makes the CLI run a fake yt-dlp script written in the test.
  cmd/yt2column | TestRunResumeFetchesTranscript | a subtest makes the CLI start the yt-dlp tripwire script that newRunEnv wrote.
  cmd/yt2column | TestSignalDuringYtDlp | it starts a fake yt-dlp script written in the test.
  cmd/yt2column | TestSIGKILLWhileYtDlpRuns | it starts a fake yt-dlp script written in the test and takes the cache directory's lock twice.
  cmd/yt2column | TestRunTokenLinesBeforeLLM | the transcript failure row makes the CLI start the yt-dlp tripwire script that newRunEnv wrote.
  internal/mergepr | TestRangeLines | it builds its repository with newProcessEnvGitRepo, which changes HOME, to run newGitCorrectionSource under the process's environment.
  internal/mergepr | TestMergedLines | it builds its repositories with newProcessEnvGitRepo, which changes HOME, to run newGitCorrectionSource under the process's environment.
  internal/mergepr | TestTrailerReadingIgnoresConfig | it calls t.Chdir and builds its repository with newProcessEnvGitRepo, which changes HOME.
  internal/mergepr | TestNewMergemainIgnoresTheCallersGitEnvironment | it calls t.Chdir and t.Setenv, and builds its repository with newProcessEnvGitRepo, which changes HOME.
  internal/mergepr | TestPrepareRemovesWorkDirOnWriteFailure | it replaces the package variable writeFile.
  internal/mergepr | TestPrepareReportsFailedRemovalOfPartialWorkDir | it replaces the package variables writeFile and removeAllDir.
  internal/mergepr | TestMergeStopsAfterTheMergeKnown | a subtest calls t.Setenv (TMPDIR).
  internal/mergepr | TestReadRevisionProtocols | it calls t.Setenv (GIT_DIR) and builds its repositories with newProcessEnvGitRepo, which changes HOME.
  internal/mergepr | TestOSRunnerReturnsOutput | it writes a script with writeScript and runs it at once.
  internal/mergepr | TestOSRunnerReportsFailure | it writes a script with writeScript and runs it at once.
RESULT: PASS
```

-   **レビューの後の変更と、実時間の測り直しをしなかった理由（2026-11-30）:** 計測した `3239add6f91917f0673ade4eb81f59e9820f1fa8` の後に、次の変更をした。`compare.sh` の判定の段が、各回の時間のファイルが 1 つの正の数であることを確かめるようにした（コミット `36718266668f22417855fdbdf04849812ee0859b`）。`TestMakeTestIntegrationCLI` と `TestMakeOptInsAreTargetSpecific` を、`maketestutil` が書いたスタブを `make` がすぐ起動するので、直列に戻した。`gitRepo.Runner` と `CorrectionSource` が、`newProcessEnvGitRepo` のリポジトリでは `t.Fatal` するようにした（使われない分岐）。この 2 つのテストの単独の時間は、変更前の測定の出力で、それぞれ 1.3 秒前後だった（`TestMakeTestIntegrationCLI` 1.25 秒、`TestMakeOptInsAreTargetSpecific` 1.34 秒）。直列に戻したことで、`cmd/yt2column` の単独の実時間は、最大でも約 4 秒（2 つの合計に、並列の部分との重なりがなくなる分を足した上限）増えると見積もる。そのため `cmd/yt2column` の変更後の中央値は 46.5 秒から 50 秒以内（比 0.76〜0.81）、`internal/mergepr` は 16.9 秒前後のままと見積もり、どちらも変更前（61.7 秒、25.6 秒）より十分に短い。測定の変動（約 3〜7%）より、この見積もりの幅は小さいので、AC-01 の判定は変わらない。人（レビュアー）の指示で、実時間は測り直さず、この見積もりを記録とする。測り直した場合は、この節を書き直す。時間に左右されない確認（`-race -count=3`、AC-08、`compare.sh` の判定の壊し方の確認）は、`36718266` で実行し直した（7.1・7.2・7.4 節）。最終の直列のテストの一覧（AC-07、21 件）:

```text
AC-06 serial tests (package, test, reason):
  cmd/yt2column | TestRunCostLinesBeforeLLM | the transcript failure row makes the CLI start the yt-dlp tripwire script that newRunEnv wrote.
  cmd/yt2column | TestMakeTestIntegrationCLI | maketestutil writes a stub executable and make starts it at once.
  cmd/yt2column | TestMakeOptInsAreTargetSpecific | maketestutil writes a stub executable and make starts it at once.
  cmd/yt2column | TestCoverageCompareRecipeForwardsSignal | it writes stub executables with newRecipeStub and has make start them at once.
  cmd/yt2column | TestOutPathInsideCacheDir | it calls t.Chdir.
  cmd/yt2column | TestRunExecutionPaths | a table row calls t.Chdir, and rows make the CLI run fake yt-dlp scripts written in the test.
  cmd/yt2column | TestRunEscapesUntrustedText | a row makes the CLI run a fake yt-dlp script written in the test.
  cmd/yt2column | TestRunResumeFetchesTranscript | a subtest makes the CLI start the yt-dlp tripwire script that newRunEnv wrote.
  cmd/yt2column | TestSignalDuringYtDlp | it starts a fake yt-dlp script written in the test.
  cmd/yt2column | TestSIGKILLWhileYtDlpRuns | it starts a fake yt-dlp script written in the test and takes the cache directory's lock twice.
  cmd/yt2column | TestRunTokenLinesBeforeLLM | the transcript failure row makes the CLI start the yt-dlp tripwire script that newRunEnv wrote.
  internal/mergepr | TestRangeLines | it builds its repository with newProcessEnvGitRepo, which changes HOME, to run newGitCorrectionSource under the process's environment.
  internal/mergepr | TestMergedLines | it builds its repositories with newProcessEnvGitRepo, which changes HOME, to run newGitCorrectionSource under the process's environment.
  internal/mergepr | TestTrailerReadingIgnoresConfig | it calls t.Chdir and builds its repository with newProcessEnvGitRepo, which changes HOME.
  internal/mergepr | TestNewMergemainIgnoresTheCallersGitEnvironment | it calls t.Chdir and t.Setenv, and builds its repository with newProcessEnvGitRepo, which changes HOME.
  internal/mergepr | TestPrepareRemovesWorkDirOnWriteFailure | it replaces the package variable writeFile.
  internal/mergepr | TestPrepareReportsFailedRemovalOfPartialWorkDir | it replaces the package variables writeFile and removeAllDir.
  internal/mergepr | TestMergeStopsAfterTheMergeKnown | a subtest calls t.Setenv (TMPDIR).
  internal/mergepr | TestReadRevisionProtocols | it calls t.Setenv (GIT_DIR) and builds its repositories with newProcessEnvGitRepo, which changes HOME.
  internal/mergepr | TestOSRunnerReturnsOutput | it writes a script with writeScript and runs it at once.
  internal/mergepr | TestOSRunnerReportsFailure | it writes a script with writeScript and runs it at once.
```

-   AC-05 の補足: `git diff --name-only 3239add6f91917f0673ade4eb81f59e9820f1fa8 HEAD` は、本タスクのディレクトリの下のファイルだけである。
-   AC-11 の補足: 許す種類のほかに表示した行は、`syscall.ForkLock` で守る 3 つのヘルパー（`cmd/yt2column` の `writeDeadcodeStub`・`writeRecordingMktemp`・`writeStubFile`）と `internal/mergepr` の `preReceive` の書き込み、`newGitRepo` を使う直列の 5 つのテストの `newGitRepo` から `newProcessEnvGitRepo` への替え、`TestTrailerReading` と `TestBaseCommitReadsTheRefItself` の呼び方の替え、`syscall` の import の追加だけである。

### 7.1. 一時スクリプトの記録（`_checks/compare.sh`）

-   **スクリプト:** `docs/tasks/0134_serial_test_parallel/_checks/compare.sh`。変更前（マージベース）と変更後（`HEAD`）の木で、`./...` のテストと、`cmd/yt2column`・`internal/mergepr` の単独のテストを交互に 3 回ずつ実行して比べ、変更後の木の直列のテストのコメントと `_test.go` の差分の行を確かめる。AC-01・AC-03・AC-05・AC-06・AC-11 を確かめる。
-   **判定:**
    -   2 つのパッケージを単独で実行した時間の中央値（AC-01。`./...` の比は表示するだけ）
    -   テストの名前の集合と、`fail` の有無（AC-03）
    -   変わったファイルの一覧（AC-05）
    -   直列のテストの `Serial: ` のコメント（AC-06）
    -   `_test.go` の差分の行（AC-11）
    -   計測の段の、無視された signal と bash の版の確かめ
-   **壊し方の確認:** 各判定が少なくとも 1 つの壊し方で失敗することを、判定の段の入力（計測の段が保存した出力と、変更後の木のテストのファイル）を壊して確かめる。計測の段の signal と bash の版の確かめも、少なくとも 1 つの壊し方で失敗することを確かめる。壊し方は、コミットした内容の上で入れ、確かめた後に戻す。
-   **予定の実行:**
    -   テストのファイルに変更のない `HEAD` で、`/runplan` が 1 回実行する（ステップ 1-1）。
        -   実行した結果: `e45aac8f` の計測の段と `bf7fd603` の判定の段。`./...` の比は 1.033 で（当時の基準である `./...` の比の判定では）AC-01 は通らず、AC-03（名前の集合は 6 回で同じで、`fail` はない）と AC-05 は通り、AC-06 は 232 件で通らなかった。
    -   PR を作る前に、`/runplan` が 1 回実行する（ステップ 4-2）。結果は 7.0 節に書いた。
    -   その後にスクリプトか 2 つのパッケージのテストが変わったとき（レビューの直し、`origin/main` の取り込み）は、変えた人が実行し直す（`docs/dev/conventions/requirements_process.md`「Temporary script record」の「Rewriting」）。
-   **テスト:** コミットしない。
-   **壊し方の記録:** 確かめたコミットは `36718266668f22417855fdbdf04849812ee0859b`（`_checks/compare.sh` の最終の内容）である。判定の段の入力は、7.0 節の計測の段の出力を複製して壊した。AC-06 だけは、直列のテストにコメントを足した作業ツリーのテストのファイルを壊した。各壊し方は確かめた後に戻し、コミットしていない。壊す前の入力では、`RESULT: PASS`（終了コード 0）になる。
    -   AC-01: `cmd/yt2column` の変更後の 3 回を 70.0 秒にすると、`internal/mergepr` の変更後の 3 回を 30.0 秒にすると、それぞれ `FAIL: AC-01`（終了コード 1）。`internal/mergepr` の変更後の 2 回目のファイルを除くと `UNDECIDABLE`（終了コード 2）。`./...` の変更後の 3 回を 200.0 秒にしても `RESULT: PASS` のままである（表示するだけで判定しない設計のとおり）。
    -   時間のファイル: 変更後の 3 回目の `./...` の時間のファイルを空にする、変更後の `cmd/yt2column` の 1 回目のファイルの内容を `abc` にする、変更後の `internal/mergepr` の 2 回目のファイルを除く、のどれでも `UNDECIDABLE`（終了コード 2）。
    -   AC-03: 変更後の 2 回目の出力に `fail` の行を足すと `FAIL: AC-03`。変更後の 3 回目の出力から `TestCrossCheckStateCheckBlock` の行を除くと、名前の集合の差で `FAIL: AC-03`。変更後の 2 回目の `go test` の終了コードを 2 にすると `FAIL: AC-03`。変更後の 1 回目の出力を空にすると `UNDECIDABLE`。
    -   AC-05: 変更したファイルの一覧に `M Makefile` を足すと `FAIL: AC-05`。`D cmd/yt2column/run_test.go` を足すと `FAIL: AC-05`。
    -   AC-11: 許さない種類の行（`cost_test.go` の `x := 1` から `x := 2` への変更）を足すと `FAIL: AC-11`。サブテストの深さの `t.Parallel()`（タブ 2 つ）を足すと `FAIL: AC-11`。
    -   AC-06: `outpath_test.go` から `TestOutPathInsideCacheDir` の `// Serial: ` の行を除くと `FAIL: AC-06`。
    -   計測の段: SIGINT を無視して始めると `UNDECIDABLE`（終了コード 2）。`/bin/bash`（3.2）で実行すると `UNDECIDABLE`（終了コード 2）。作業ツリーに変更があると `UNDECIDABLE`（終了コード 2）。
    -   テストの名前の一部（`TestNewStoreRejectsBadDir`・`TestBaseCommitReadsTheRefItself` のサブテスト）に、一時ディレクトリの乱数とコミット ID が入り、実行のたびに違うことが分かった。名前の集合の比べ方の細部として、判定の段が `-g` の後の 12 桁の 16 進数と 6 桁以上の数字をこの順に伏せてから比べるようにした（設計書 3.5 節の判定の内容は変えない）。AC-01 の基準は 1.3 節のとおり変えたので、設計書 3.5 節の「計測の段」に、各パッケージを単独で実行する測定が加わった。
-   **実行の記録:** 7.0 節に書いた。

### 7.2. `-race -count=3` の実行の記録

`go test -tags test -race -count=3 ./cmd/yt2column ./internal/mergepr` を、コミット `36718266668f22417855fdbdf04849812ee0859b` で実行し、2 つのパッケージとも `ok`、終了コード 0 だった（`cmd/yt2column` 129.5 秒、`internal/mergepr` 67.7 秒）。その前のコミット `103e28b8` でも同じ結果だった。この後に 2 つのパッケージのテストが変わったときは、実行し直す。

### 7.3. 直列に残したテストと、製品の処理の呼び方を変えたテスト

ステップ 2-1・2-2・3-1 で書いた。

-   直列に残したテスト（21 件。一覧は 7.0 節の補足のとおり）を、理由の種類ごとにまとめる。
    -   環境変数と作業ディレクトリ: `cmd/yt2column` の `TestOutPathInsideCacheDir`・`TestRunExecutionPaths`（`t.Chdir`）。`internal/mergepr` の `TestReadRevisionProtocols`（`t.Setenv` の `GIT_DIR`）、`TestTrailerReadingIgnoresConfig`（`t.Chdir`）、`TestNewMergemainIgnoresTheCallersGitEnvironment`（`t.Chdir`・`t.Setenv`）、`TestMergeStopsAfterTheMergeKnown`（サブテストの `t.Setenv`）。これらは、`t.Parallel()` を足すと Go の `testing` が panic する。
    -   プロセスの環境で製品の処理を呼ぶ確かめ: `internal/mergepr` の `TestRangeLines`・`TestMergedLines`。`newProcessEnvGitRepo` が `t.Setenv` を呼ぶので、これも `t.Parallel()` で panic する。
    -   パッケージの変数: `internal/mergepr` の `TestPrepareRemovesWorkDirOnWriteFailure`・`TestPrepareReportsFailedRemovalOfPartialWorkDir`（`requireSerial`）。
    -   書いた直後の実行ファイルの起動: `cmd/yt2column` の `TestRunEscapesUntrustedText`・`TestRunResumeFetchesTranscript`・`TestRunCostLinesBeforeLLM`・`TestRunTokenLinesBeforeLLM`・`TestSignalDuringYtDlp`・`TestSIGKILLWhileYtDlpRuns`（`requireSerial`）。`TestRunExecutionPaths` も、行が偽の `yt-dlp` を起動する。`TestMakeTestIntegrationCLI` と `TestMakeOptInsAreTargetSpecific`（`maketestutil` のスタブを `make` が起動する。CodeRabbit の指摘で、直列に戻した）も同じ理由である。スタブのスクリプトを書いてすぐに起動する `cmd/yt2column` の `TestCoverageCompareRecipeForwardsSignal` と、`internal/mergepr` の `TestOSRunnerReturnsOutput`・`TestOSRunnerReportsFailure`（`requireSerial`）も、設計書 3.2 節のとおり直列に残した（最初は並列にしたが、クロスチェックで指摘され、直列に戻した）。
    -   ロックの 2 回目の取得: `TestSIGKILLWhileYtDlpRuns`（`waitForLockFree` の後に同じディレクトリで CLI を走らせる）。
    -   共有のファイル・時間に依存する判定: 該当するテストはない。signal のテストの残り 5 件は、字幕のある cache で CLI を起動し、tripwire を起動しないので並列にし、`-race -count=3` で通った。
-   製品の処理の呼び方を変えたテスト（AC-09）。
    | テスト | 変更の前 | 変更の後 |
    |---|---|---|
    | `TestTrailerReading`（`corrections_test.go`） | `newGitCorrectionSource(t.TempDir())` | `r.CorrectionSource(t.TempDir())`（`newGitRepo` の隔離した環境の runner と環境） |
    | `TestBaseCommitReadsTheRefItself`（`protocolcheck_test.go`） | `gitReader{run: newGitRunner(r.Dir)}` | `gitReader{run: r.Runner(r.Dir)}` |
    | `TestCheckProtocolHistories`・`TestCheckProtocolSummary`・`TestCheckProtocolUnreadable`（`protocolcheck_test.go`） | `gitRepo.Check` が `newProtocolCheck(newGitRunner(dir))` | `gitRepo.Check` が `newProtocolCheck(r.Runner(dir))` |
-   直列に残す `newGitRepo` のテスト 5 件（`TestReadRevisionProtocols`・`TestTrailerReadingIgnoresConfig`・`TestNewMergemainIgnoresTheCallersGitEnvironment`・`TestRangeLines`・`TestMergedLines`）は、リポジトリを作る呼び出しだけを `newGitRepo` から `newProcessEnvGitRepo` に替えた。判定と入力は変えていない。
-   `newGitRepo` を使う並列のテストが製品の処理を直接呼ばないことは、機械では守れない（設計書 3.3 節の義務）。`gitRepo` の doc コメントと `cd46438d` のコミットメッセージに書いた。レビューで読む。

### 7.4. 製品の処理を壊した確かめの記録（AC-08）

ステップ 2-1 で書いた。確かめたコミットは `36718266668f22417855fdbdf04849812ee0859b` である（`cd46438d` で最初に確かめ、`test_helpers_git.go` が変わるたびに確かめ直した。最後に変わったのは `165cfccb`）。壊し方は確かめた後に戻し、コミットしていない。

-   `gitEnviron`（`internal/mergepr/runner.go`）が `cmdrunner.GitEnv(os.Environ())` の代わりに `os.Environ()` を返すようにした: `TestReadRevisionProtocols` と `TestNewMergemainIgnoresTheCallersGitEnvironment` が失敗した。
-   `newTrailerRunner` が環境を狭めずに `env` をそのまま渡すようにした: `TestTrailerReadingIgnoresConfig` が失敗した（`HOME`・`XDG_CONFIG_HOME`・`repository` のサブテスト）。

## 8. 成功基準 (Success Criteria)

-   **機能:** AC-01〜AC-11 の検証が、7 章のとおりに済んでいる。
-   **品質:** `make test`・`make lint` が通る。テストの名前の集合が変更前と同じである（AC-03）。
-   **セキュリティ:** N/A（要件書 4.2 節）。
-   **文書:** 7 章の記録と PR の説明に、計測の結果と直列のテストの一覧がある（AC-02・AC-07）。

## 9. 次のステップ (Next Steps)

-   PR のマージの後、issue #1207 を閉じる（`/runpr` が、タスクの最後の計画の PR の後に提案する）。
-   #1208（CPU の総量を減らす）は、本タスクの後に着手する（issue #1208 の前提）。

## 変更履歴

- 2026-11-29 承認（isseis、#1216）
- 2026-11-29 セッション中の再承認：AC-01 の基準を「`./...` の実時間が 90% 以下」から「2 つのパッケージを単独で実行した実時間が、それぞれ変更前より短い」に変えた（isseis、#1225）
