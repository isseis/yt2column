# 要件定義書：cmd/yt2column と internal/mergepr の直列のテストを並列にして 2 つのパッケージのテストを速くする

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `simple` |
| Created | 2026-11-29 |
| Review date | 2026-11-29 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`cmd/yt2column` と `internal/mergepr` の直列のトップレベルのテストを並列に実行できるようにし、テストが確かめる範囲を保ったまま、`cmd/yt2column` と `internal/mergepr` を単独で実行した実時間を短くする要件を定める。`./...` の実時間は、全体の CPU の総量で決まると考えられ、縮めることは本書の範囲に入れない。

対応 issue: [#1207](https://github.com/isseis/yt2column/issues/1207)（前提: [#1206](https://github.com/isseis/yt2column/issues/1206)、関連: [#1181](https://github.com/isseis/yt2column/issues/1181)・[#1208](https://github.com/isseis/yt2column/issues/1208)）

**背景:**

-   issue #1207 は、コミット `5bba819a` で `go test -tags test -race -count=1 ./...` を計測した結果を報告している（macOS arm64、12 コア）。
    -   全体の実時間は約 115〜123 秒である。CPU の時間（user と sys の和）は 946 コア秒で、平均すると 7.7 コアしか使っていない。12 コアで割った下限は約 79 秒である。
    -   クリティカルパスは `cmd/yt2column` で、全体の実行の中で 110.6 秒かかる（うち直列の部分が 54.4 秒）。単独で実行しても 76 秒かかる。2 番目に遅いのは `internal/mergepr` である（直列の部分が 46.1 秒）。
    -   直列の部分の多くは CPU をほとんど使わない待ち時間である（issue の表。`cmd/yt2column/makefile_test.go` は実時間 10.2 秒に対して CPU 1.1 秒）。
-   Go の `testing` パッケージは、`t.Parallel()` を呼んだトップレベルのテストを一時停止させ、直列のトップレベルのテストがすべて終わってから再開する（`go doc testing.T.Parallel`）。このため、直列のテストの時間は、そのままパッケージの時間に加わる。
-   コミット `2d7cc2f5`（`origin/main`）で、`-tags test` でビルドされるトップレベルのテスト（`go test -tags test -list '^Test'` が並べるもの）のうち、関数の本体の頭で `t.Parallel()` を呼ぶものを数えた。
    -   `cmd/yt2column`: 159 のうち並列 11、直列 148。
    -   `internal/mergepr`: 108 のうち並列 26、直列 82。
-   並列にできないテストがある。Go の `testing` パッケージでは、1 つのテストが `t.Setenv` か `t.Chdir` と `t.Parallel()` の両方を呼ぶと、どちらの順でも panic する。祖先のテストが `t.Parallel()` を呼んだ後に、子のテストが `t.Setenv` か `t.Chdir` を呼んでも panic する（Go 1.27.1 の `src/testing/testing.go` の `T.Parallel` と `denyParallel`、`:1912-1919`・`:1996`）。
    -   `internal/mergepr` のテストのリポジトリを作る `newGitRepo` は、`t.Setenv("HOME", …)` と `t.Setenv("XDG_CONFIG_HOME", …)` を呼ぶ（`internal/mergepr/test_helpers_git.go:59-60`）。これを使うのは `protocolcheck_test.go`・`corrections_test.go`・`mergemain_test.go` の 10 のテストである。issue は、`protocolcheck_test.go`（17.3 秒）と `corrections_test.go`（8.4 秒）を直列の部分の主なものとして挙げている。製品のプロトコル番号の確認は `newGitRunner` で git を起動し、git はプロセスの環境変数を受け継ぐ（`internal/mergepr/runner.go:20-29`）。
    -   テストの中で `t.Setenv` か `t.Chdir` を直接呼ぶのは、`TestReadRevisionProtocols`（`internal/mergepr/protocolcheck_test.go:255`）、`TestTrailerReadingIgnoresConfig`（`internal/mergepr/corrections_test.go:256`）、`TestNewMergemainIgnoresTheCallersGitEnvironment`（`internal/mergepr/mergemain_test.go:1243-1247`）、`TestMergeStopsAfterTheMergeKnown`（`internal/mergepr/mergepr_test.go:1711`）、`TestOutPathInsideCacheDir`（`cmd/yt2column/outpath_test.go:123`）、`TestRunExecutionPaths` の表の行（`cmd/yt2column/run_test.go:504`）である。
    -   `TestPrepareRemovesWorkDirOnWriteFailure` と `TestPrepareReportsFailedRemovalOfPartialWorkDir` は、パッケージの変数 `writeFile`・`removeAllDir`（`internal/mergepr/mergepr.go:240`・`:244`）を差し替える（`internal/mergepr/mergepr_test.go:772`・`:808-809`）。
-   子プロセスは、fork してから exec するまでの間、親プロセスの fd の複製を持つ。タスク 0128 では、並列にしたテストの 1 回の失敗（ロックが `busy`）の原因を、並列のテストが子プロセスを起こしている間に、ほかのテストが閉じたはずの flock が残ったためと推測した。再現させて確かめてはいない（`docs/tasks/0128_chief_test_speedup/03_implementation_plan.md` 7.3 節）。`cmd/yt2column` のテストは CLI を同じプロセスの中で走らせ（`cmd/yt2column/run_test.go:203-205`）、CLI はキャッシュのディレクトリのロックを取る（`internal/job/job.go:105`）。たとえば `TestSIGKILLWhileYtDlpRuns` は、ロックが空いたことを確かめるために取って閉じた直後に、同じディレクトリでもう一度 CLI を走らせる（`cmd/yt2column/signal_test.go:208-214`）。
-   タスク 0005 の計画書は、偽の `yt-dlp` のスクリプトを起動するテストを `t.Parallel` にしないと決めている（`docs/tasks/0005_cli_assembly/03_implementation_plan.md:373`・`:716`）。Linux では、書いた直後の実行ファイルの起動が `ETXTBSY` で失敗しうるからである。並列のほかのテストが書き込み中に fork すると、子プロセスが書き込みの fd の複製を exec まで持つ。`cmd/yt2column` では、`run_test.go` と `signal_test.go` のテストが、各テストの一時ディレクトリに偽の `yt-dlp` を書いて起動する（`internal/transcript/testutil/helpers.go:139-146` の `writeScript`）。
-   前提の #1206 は、タスク 0133 で片づいた（`2d7cc2f5`、#1214）。#1181 は始まっていないので、本タスクは現在の `cmd/yt2column` のテストを対象にする。

以上の行番号は、コミット `2d7cc2f5`（`origin/main`）で確かめた。

**本書の記述範囲:** 本書は、実時間の目標、テストが確かめる範囲を保つ条件、安定して通る条件、変えてよい範囲、直列に残すテストの扱いを定める。どのテストを並列にするか、`newGitRepo` をどう変えるか、変更前と変更後をどう比べるかは `02_architecture.md` で定める。手順と検証の記録は `03_implementation_plan.md` で定める。

**issue #1207 で決めたこと:**

-   `cmd/yt2column` と `internal/mergepr` の直列のトップレベルのテストに `t.Parallel()` を付ける。
-   `TestCrossCheckStateCheckBlock`（`cmd/yt2column/cross_check_state_docs_test.go:48`）は、前の状態との比較を積み上げる構造なので、サブテストに分けない。トップレベルに `t.Parallel()` を付けるだけにする。
-   `t.Setenv` や `t.Chdir` を使うテストは直列のまま残す。
-   プロセス全体の状態（作業ディレクトリ、環境変数、共有のフィクスチャ）に頼るテストがないかを確かめてから、`t.Parallel()` を付ける。
-   スコープ外: メタ検証（`TestFixtureSnapshotsMatchRebuilt`、`internal/mergepr/takein_snapshot_test.go`、`TestMakeDeadcodeScope/isolation`）を既定の実行から外すこと、`-race` を外すこと（理由は 2.3 節）。
-   変更の前後で `go test -tags test -race -count=1 ./...` の実時間を複数回測って記録する。1 回ごとのぶれが約 8% あるからである。
-   `make test` と `make lint` が通る。

**要件定義の際に決めたこと（2026-11-29）:**

-   進め方は簡易な進め方（`simple`）とする。
    -   理由: 変えるのは 2 つのパッケージのテストのコードだけで、製品の振る舞いは変えない（F-004）。既存の ADR の決定を変えず、新しい仕組みも作らない。前例はタスク 0128（`internal/chief` のテストの並列化、`simple`）である。
    -   除外の判断: 除外される変更に当たらない（`docs/dev/conventions/requirements_process.md`「Simple Process」の「Excluded changes」）。`docs/dev/security.md` の規則と前提を変えず、外部依存も変えない。`internal/mergepr` のテストには触れるが、`mergepr` の判定と、開発の道具の信頼境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）は変えない。信頼境界を守るテストのうち、製品が環境変数や作業ディレクトリをどう扱うかを確かめるものは、製品の処理の呼び方を変えない（AC-08）。除外の判断の上書きはない。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる、進め方の選択である。
-   `newGitRepo` を使うテストは、テストのヘルパーを変えて並列にする。製品のコードは変えない（F-004）。製品が環境変数や作業ディレクトリをどう扱うかを確かめるテスト（上の背景で `t.Setenv`・`t.Chdir` を直接呼ぶテスト）は、直列に残す。
    -   理由: issue の書き方どおりに `newGitRepo` を使う 10 のテストを直列に残すと、issue が直列の部分の主なものに挙げた `protocolcheck_test.go` がほとんど縮まない。ヘルパーの中で git に渡す環境を隔離すれば、`t.Setenv` は要らない。
    -   採らなかった案: 製品のコード（`newGitRunner` など）を変え、環境を受け取れるようにする案（製品の変更になり、レビューの対象が増える）。10 のテストを直列のまま残す案。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
-   実時間の目標は、`cmd/yt2column` と `internal/mergepr` を、変更前の木と変更後の木で単独に 3 回ずつ実行し、それぞれの変更後の中央値を変更前の中央値より短くすることとする。`./...` の中央値は記録するが判定しない（F-001、「実装の際に決めたこと」）。計測の間は、同じ機械でほかの重い処理を走らせない。
    -   理由: 数値で完了を判定でき、時間の値そのものは機械と負荷で変わるので、同じ機械で測った比で判定する。当初は `./...` の中央値の 90% 以下を基準にしていた（issue の見込み 115 秒から 85〜95 秒は、変更前の 74〜83% に当たる）。この基準は、下の「実装の際に決めたこと」で改めた。
    -   採らなかった案: 数値の基準を置かず記録だけにする案（完了の判定が人に任される）。
    -   人が選んだ。当初の `./...` の 90% 以下の基準は、「実装の際に決めたこと」が置き換えた。
    -   ADR: なし。本タスクの中で閉じる。
-   テストが確かめる範囲を保つことは、`pass` と `skip` になったテストとサブテストの名前の集合が変更前と変更後で同じであることで確かめる（F-002）。安定して通ることは、2 つのパッケージを `-race -count=3` で実行して確かめる（F-003）。
    -   理由: 前例のタスク 0128 と同じ方法である。並列化はテストを消さず、名前も変えないので、テストが減っていないことは名前の集合で確かめられる。`-race` と複数回の実行は、共有の状態による失敗を見つけるためである。名前の集合は、テストが製品の処理をどう呼ぶかの変化を映さない。そのため、`newGitRepo` の変更で呼び方が変わるテストは、別に扱う（AC-08・AC-09）。AC-08・AC-09 は 3 文書のレビューで足したもので、人には尋ねていない。PR のレビューで確かめてもらう。
    -   採らなかった案: 加えて `make coverage-compare` で関数ごとのカバレッジを比べる案（テストを消さない変更には名前の集合で足りる）。`make test` が通るだけにする案。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
-   書いた直後の実行ファイル（偽の `yt-dlp` を含む）を起動するテストは、タスク 0005 の決定に従って直列に残す。
    -   理由: Linux の CI でまれに `ETXTBSY` で失敗する危険を持ち込まないためである。手元の macOS では起きないので、AC-04 の実行では見つからない。
    -   F-001 に届かなかったときは、その時点で決定の変更として人に相談する。
    -   採らなかった案: 0005 の決定の例外として並列にする案（Linux の CI で時々失敗する危険を受け入れることになる）。テストのヘルパーに、固定のラッパーを通してスクリプトを読ませる仕組みを足す案（新しい仕組みが増える）。
    -   3 文書のレビューで見つかった、0005 の決定との食い違いについて、人が選んだ。
-   すでに並列のテストが使う、実行ファイルを書いてすぐに起動するヘルパーは、書き込みを `syscall.ForkLock` の読み取りのロックの中で行うよう変える。テストは並列のままにする。
    -   理由: 本タスクで fork の多いテストが並列に加わると、すでに並列のテストが書いたスタブを起動するときに `ETXTBSY` になる危険が増える。`os/exec` は fork の間 `ForkLock` を書き込みのロックで取る（`$GOROOT/src/syscall/exec_unix.go:19-65`、`forkpipe.go`、`forkpipe2.go`）。書き込みと close の間に読み取りのロックを持てば、同じプロセスの中ではその間に fork が起きず、子プロセスが書き込みの fd を持たない。
    -   採らなかった案: 危険が増えることをリスクとして記録するだけにする案。それらのテストも直列にする案（重いテストが直列になり、F-001 に届かないおそれがある）。
    -   3 文書の 2 回目のレビューで見つかり、人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
    -   ADR: なし。0005 の決定はタスクの文書の中の決定で、本タスクはそれに従う。
-   テストのファイルの変更を、並列化に要る形に限る（F-008）。
    -   理由: テストとサブテストの名前の集合（F-002）は、名前を変えずに判定を消す変更を見つけられない。差分の形を限れば、テストの判定が変わっていないことを機械的に確かめられる（`docs/dev/conventions/requirements_process.md` 1 章の、変更の前と後の関係を差分の限定で書く規則）。
    -   ローカルの CLI レビューの指摘を受けて足した。人には尋ねていない。PR のレビューで確かめてもらう。
    -   ADR: なし。本タスクの中で閉じる。
-   直列に残すトップレベルのテストには、直列に残す理由をテストのコメントに書く。実装の計画書にもその一覧を載せる（F-005）。
    -   理由: issue の完了の条件「並列化を見送ったテストにはその理由がある」を満たし、後でテストを読む人がコードの場所で理由を知れるようにするためである。
    -   採らなかった案: 理由を設計書か計画書だけに書く案。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。

**実装の際に決めたこと（2026-11-29）:**

-   AC-01 の基準を「`./...` の実時間の中央値が変更前の 90% 以下」から「`cmd/yt2column` と `internal/mergepr` を単独で実行した実時間の中央値が、それぞれ変更前より短い」に変える。`./...` の実時間の中央値の比は記録するが、判定はしない。当初の F-001 の「`./...` の 90% 以下」の目標は、このタスクでは達成しない。
    -   理由: 実装して `_checks/compare.sh` で測ると、`./...` の中央値の比は、測るたびに 0.928、0.977、0.972 と変わり、同じコードを 2 回測ったときのばらつき（約 3〜7%）の範囲だった。パッケージごとの時間を見ると、変更後の `./...` でも `cmd/yt2column` が全体の実時間を決めている（約 83 秒）が、単独では約 46 秒で終わる。残りの時間は、同時に走るほかのパッケージとの CPU の取り合いによるものと考えられ、全体の実時間は 2 つのパッケージではなく CPU の総量で決まっていると考えられる。一方、2 つのパッケージを単独で実行すると、中央値は `cmd/yt2column` が 61.7 秒から 46.5 秒（比 0.754）、`internal/mergepr` が 25.6 秒から 16.9 秒（比 0.660）に短くなり、ばらつきより十分に大きい。並列化の効果は単独の実行で確かめられるので、それを AC-01 の基準にする。全体の実時間を縮めるには CPU の総量を減らす必要があり、#1208 で検討する。
    -   採らなかった案: `./...` の 90% 以下を保つ案（測定のばらつきと同じ大きさの差で、このタスクの範囲では届かない）。`./...` の中央値が変更前より短いことを基準にする案（ばらつきの範囲で、通っても効果の証拠にならない）。
    -   人が選んだ（パッケージ単独の時間で判定し、PR に `./...` が縮まなかったことを書く）。
    -   ADR: なし。本タスクの中で閉じる。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   `cmd/yt2column` と `internal/mergepr` を単独で実行した実時間を、変更前より短くする。`./...` の実時間は、全体の CPU の総量で決まると考えられ、このタスクでは縮まらない。縮めることは #1208 など、後続のタスクで検討する。
-   テストが確かめる範囲を変えない。
-   並列に実行しても、テストが安定して通るようにする。

### 2.2. スコープ (In Scope)

-   `cmd/yt2column` と `internal/mergepr` のテスト（`_test.go`）と、テストのヘルパー（`//go:build test` の `test_helpers*.go`）の変更。
-   並列にするのは、トップレベルのテストである。サブテストに新しく `t.Parallel()` を足すことは、F-001 に届かないときに、決定の変更として人に相談する（設計書で定める）。
-   変更前と変更後の比較に使う一時スクリプト（本タスクの `_checks/`）。

### 2.3. スコープ外 (Out of Scope)

-   **ほかのパッケージのテスト。** issue の対象ではない。
-   **メタ検証のテストを既定の実行から外すこと。** issue で範囲の外とした。CPU の時間が合わせて約 25 コア秒しかなく、外しても効果が小さい。`TestFixtureSnapshotsMatchRebuilt` と `takein_snapshot_test.go` は、`CLAUDE.md`「Performance」が求める、最適化の義務を固定するテストである。`TestMakeDeadcodeScope/isolation` は、`CLAUDE.md`「Testing Strategy」の layered path の規則が求める検証である。
-   **`-race` を外すこと。** issue で範囲の外とした。コストの大半は子プロセスにあり、外しても実時間は約 5% しか短くならない。
-   **CPU の総量を減らすこと（git と bash の起動を減らすこと）。** #1208 の範囲である。
-   **開発の道具のテストを別のパッケージに分けること。** #1181 の範囲である。
-   **製品のコードの変更。** F-004 のとおりである。
-   **新しいテストの追加と、既存のテストの確かめる内容の変更。** issue は求めていない。
-   **すでに並列で、書いた直後の実行ファイルを起動するテストを直列に戻すこと。** それらのテストが使うヘルパー（`deadcode_test.go:368`・`:423`、`makefile_test.go:400`、`mergemain_test.go:793` など）は、書き込みを `syscall.ForkLock` で守るだけにする（1 章の決定）。偽の `yt-dlp` を書く `internal/transcript/testutil` は本タスクの範囲の外なので変えず、それを起動するテストは直列に残す。
-   **`t.Parallel()` を呼ばないテストを見つけるリンタ（`paralleltest`・`tparallel` など）の導入。** issue は求めていない。リポジトリ全体の規則になり、本タスクの範囲を超える。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 2 つのパッケージの実時間を変更前より短くする

**Acceptance Criteria**:

-   **AC-01**: 同じ機械で、`go test -tags test -race -count=1 -json ./...` を変更前の木と変更後の木（6 章）で、交互に 3 回ずつ実行する。`-json` は、AC-03 のテストの名前を同じ実行から取るために、issue の計測のコマンドに足したものである。計測の間は、同じ機械でほかのテストやビルドなどの重い処理を走らせない。変更後の 3 回の実時間の中央値が、変更前の 3 回の実時間の中央値より短い（比が 1 未満である）かどうかを、`./...` では判定せず記録する。判定するのは次である: 同じ機械で、`go test -tags test -race -count=1 ./cmd/yt2column` と `go test -tags test -race -count=1 ./internal/mergepr` を、それぞれ変更前の木と変更後の木で、交互に 3 回ずつ実行し、パッケージごとに、変更後の 3 回の中央値が変更前の 3 回の中央値より短い。
-   **AC-02**: AC-01 の計測の結果（各回の実時間、2 つの中央値、その比、計測したコミット、計測の間の負荷についての確認）が、実装の計画書の検証の記録と PR の説明に記録されている。

#### F-002: テストが確かめる範囲を保つ

**Acceptance Criteria**:

-   **AC-03**: AC-01 の 6 回の実行のどれにも、`fail` になったテストとサブテストがない。`pass` になったテストとサブテストの名前の集合と、`skip` になったものの名前の集合が、6 回の実行で同じである。

#### F-003: 並列に実行しても安定して通る

**Acceptance Criteria**:

-   **AC-04**: 変更後の木で、`go test -tags test -race -count=3 ./cmd/yt2column ./internal/mergepr` が終了コード 0 で終わる。

#### F-004: 製品のコードを変えない

**Acceptance Criteria**:

-   **AC-05**: マージベースと変更後の木の差分で変わったファイルが、次のどれかに限られる。消したファイルと名前を変えたファイルはない。
    -   `cmd/yt2column/` と `internal/mergepr/` の直下にある `_test.go` のファイル
    -   同じ場所にある、`test_helpers` で始まり、変更後の木でも `//go:build test` の行を持つファイル
    -   本タスクのディレクトリ（`docs/tasks/0134_serial_test_parallel/`）の下のファイル

#### F-005: 直列に残すテストに理由がある

**Acceptance Criteria**:

-   **AC-06**: 変更後の木で、`cmd/yt2column` と `internal/mergepr` の `-tags test` でビルドされるトップレベルのテスト（`go test -tags test -list '^Test'` が並べるもの）のうち `t.Parallel()` を呼ばないものは、どれもそのテストのコメントに、直列に残す理由を持つ。
-   **AC-07**: 実装の計画書の検証の記録に、AC-06 のテストの一覧が、テストごとの理由とともにある。

#### F-006: 製品の処理の呼び方の変化を確かめられるようにする

**Acceptance Criteria**:

-   **AC-08**: 変更後の木で、製品の処理から次の処理を一時的に除くと、それぞれに対応するテストが失敗する。これらのテストは、今と同じく、プロセスの `HOME` と `XDG_CONFIG_HOME` を一時のディレクトリに向けて製品の処理を呼ぶ（F-008 の AC-11）。
    -   git を起動する環境から、呼び出し元の `GIT_*` の環境変数を外す処理（`internal/mergepr/runner.go:20-22` の `gitEnviron`）: `TestReadRevisionProtocols` と `TestNewMergemainIgnoresTheCallersGitEnvironment`。
    -   トレーラの読み取りの環境を狭め、利用者とリポジトリの git の設定を読まないようにする処理（`internal/mergepr/runner.go:40-52` の `newTrailerRunner`）: `TestTrailerReadingIgnoresConfig`。
-   **AC-09**: 実装の計画書の記録に、`newGitRepo` の変更に伴って製品の処理の呼び方を変えたテストの一覧が、テストごとの変更の前と後の呼び方とともにある。

#### F-007: 既存の確認が通る

**Acceptance Criteria**:

-   **AC-10**: 変更後の木で、`make test` と `make lint` が通る。

#### F-008: テストのファイルの変更を並列化に要る形に限る

**Acceptance Criteria**:

-   **AC-11**: マージベースと変更後の木の差分のうち、`cmd/yt2column/` と `internal/mergepr/` の `_test.go` のファイルの変更は、次に限られる。
    -   `t.Parallel()` を呼ぶ行の追加
    -   `// Serial: ` で始まるコメントの行の追加
    -   直列に残すテストが呼ぶヘルパーを呼ぶ行の追加
    -   `newGitRepo` を使うテストの中の、製品の処理の呼び方の変更（AC-09 の記録が並べるテストの中のもの）と、直列に残す `newGitRepo` のテストがリポジトリを作る呼び出しの変更
    -   すでに並列のテストが使う、実行ファイルを書くヘルパーの中の、書き込みを `syscall.ForkLock` で守る変更

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   F-001 のとおりである。
-   本タスクは `CLAUDE.md`「Performance」の、正しさの義務を足す最適化に当たる。義務は 2 つある。1 つは、次の 3 種類のテストを直列に残すことである。プロセス全体の状態に頼るテスト、同じキャッシュのディレクトリのロックを同じテストの中で 2 回以上取るテスト、書いた直後の実行ファイルを起動するテストである。もう 1 つは、`newGitRepo` を使う並列のテストが、製品の処理をそのリポジトリの隔離した環境を通してだけ呼ぶことである。義務は実装のコミットメッセージに書き、テストのコメントにも書く（F-005）。1 つめの義務を破って並列にしたときにテストが失敗するようにする方法は、設計書で定める。2 つめの義務は、破ったときにテストが失敗する形で固定できない（設計書 3.3 節）。これは、義務をテストで固定するという `CLAUDE.md`「Performance」の規則の例外である。理由は、並列のテストが製品の処理を利用者の環境のまま呼んでも、利用者の git の設定によっては結果が変わらず、テストの中から見分けられないからである。代わりに、`gitRepo` の doc コメントとコミットメッセージに義務を書き、PR のレビューで読む。この例外は 3 文書のレビューで足したもので、人には尋ねていない。PR のレビューで確かめてもらう。

### 4.2. セキュリティ (Security)

-   N/A。`docs/dev/security.md` の条件（外部コマンド `yt-dlp` の起動、API キー、キャッシュのディレクトリ、ネットワークへの送信、信頼しないテキストの埋め込み）のどれにも、本タスクの変更は当たらない。変えるのはテストの実行の仕方だけで、`yt-dlp` とキャッシュのディレクトリを使うテストは、これまでどおり偽の `yt-dlp` と各テストの一時ディレクトリを使う。`newGitRepo` を変えても、利用者の git の設定がテストに届かないことは保つ（設計書で定める）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   F-003 のとおりである。

### 4.4. 互換性 (Compatibility)

-   N/A。製品のコードと、テストを実行するコマンド（`make test` などの Makefile のターゲットと CI）を変えない。

### 4.5. 保守性 (Maintainability)

-   テストが本来の理由で失敗できることを変えない。並列化はテストの実行の仕方を変えるだけで、テストの判定を変えない（F-002）。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   `CLAUDE.md`「Testing Strategy」「Performance」と `docs/dev/conventions/test_organization.md` に従う。
-   一時スクリプトは、`docs/dev/conventions/requirements_process.md`「Temporary scripts (`_checks/`)」に従う。

## 6. 用語集 (Glossary)

-   **変更前の木・変更後の木:** 変更前の木はマージベース（`git merge-base origin/main HEAD`）の木、変更後の木は PR のブランチの `HEAD` の木である。
-   **実時間:** 処理に実際にかかった時間（`docs/translation_glossary.md`）。本書では、1 回の `go test` のコマンドが始まってから終わるまでの時間である。
-   **直列に残す:** そのテストも、その祖先のテストも `t.Parallel()` を呼ばないことである。
-   用語は `docs/translation_glossary.md` と統一する。

## 変更履歴

- 2026-11-29 承認（isseis、#1216）
- 2026-11-29 セッション中の再承認：AC-01 の基準を「`./...` の実時間が 90% 以下」から「2 つのパッケージを単独で実行した実時間が、それぞれ変更前より短い」に変えた（isseis、#1225）
