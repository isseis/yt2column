# 設計書：cmd/yt2column と internal/mergepr の直列のテストを並列にして 2 つのパッケージのテストを速くする

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-29 |
| Review date | 2026-11-29 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像

本タスクでは、`cmd/yt2column` と `internal/mergepr` のトップレベルのテストのうち、互いに独立したものに `t.Parallel()` を入れる（[01_requirements.md](01_requirements.md) F-001）。`internal/mergepr` の `newGitRepo` は、`t.Setenv` を使わずに git の設定を隔離するよう変える。テストの判定は変えない（F-002）。製品のコードも変えない（F-004）。直列に残すテストには、理由をコメントに書く（F-005）。変更前と変更後の比較は、本タスクの `_checks/` に置く一時スクリプトで行う（AC-01・AC-03・AC-05・AC-06・AC-11）。環境変数か作業ディレクトリに対する製品の扱いを確かめる直列のテストは、製品の処理の呼び方を変えない。製品の処理を壊すとこれらのテストが失敗することも保つ（AC-08）。

**設計原則:**

-   **独立したテストだけを並列にする。** 独立したテストとは、次の 4 つを満たすテストである。
    -   プロセス全体の状態に結果が左右されず、その状態を書き換えもしない。プロセス全体の状態とは、環境変数、作業ディレクトリ、umask、パッケージの変数（代入と、スライスやマップの中身の書き換えの両方）である。
    -   ほかのテストと共有するファイルやディレクトリに書かない。
    -   同じテストの中で、同じファイルの flock を 2 回以上取らない（1 章の、ロックを 2 回以上取るテストを直列に残す決定）。
    -   書いた直後の実行ファイルを起動しない（1 章の、タスク 0005 に従う決定）。
-   **確かめる内容を変えない。** 並列にするために変えてよいのは、テストの実行の仕方だけである。`t.Parallel()` の呼び出しを足すこと、直列に残す理由のコメントを足すこと、`newGitRepo` の環境の隔離の仕方を変えること（3.3 節）がこれに当たる。判定の式と入力の値は変えない。
-   **利用者の git の設定がテストに届かないことを保つ。** 今の `newGitRepo` は、`HOME` と `XDG_CONFIG_HOME` を空のディレクトリに向けてこれを保っている（`internal/mergepr/test_helpers_git.go:34-38`・`:59-60`）。変えた後も、同じ 2 つの変数で同じ隔離を保つ（3.3 節）。OS の設定（`/etc/gitconfig`）は、今も隔離していない。本タスクでも変えない。

**設計の際に決めたこと（2026-11-29）:**

-   並列にするのは、トップレベルのテストだけとする。サブテストに新しく `t.Parallel()` を足すことはしない。
    -   理由: issue の方針がトップレベルのテストである。クリティカルパスを決めているのは直列のトップレベルのテストの合計で、トップレベルを並列にすれば直列の部分は直列に残すテストだけになる。サブテストまで並列にすると、親テストの共有の値と本体の順序を、サブテストごとに確かめる手間が増える（タスク 0128 の設計書 3.3 節）。
    -   AC-01 に届かなかったときは、その時点で決定の変更として人に相談する（`docs/dev/conventions/requirements_process.md`「Editing an approved document」）。長い親テストのサブテストを並列にすることは、そのときに検討する。
    -   採らなかった案: 独立したサブテストにも `t.Parallel()` を足す案。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
-   `cmd/yt2column` の signal のテスト（`signal_test.go`）も、独立したものは並列にする。並列にして AC-04 の実行で不安定になったテストは、直列に戻し、理由をコメントに書く。判定の時間（`ignoredSignalWindow` など、`cmd/yt2column/signal_test.go:29`）は変えない（F-002）。
    -   理由: signal のテストは、子プロセスの CLI を起こして待つので、時間の多くが待ち時間である。issue は、待ち時間の多い部分（`cmd/yt2column` のそのほかの 16.9 秒）を並列にする対象としている。`TestIgnoredSignalNotSubscribed` は、遅い機械では失敗しない側に倒れるよう書かれている（`cmd/yt2column/signal_test.go:261-265`）。
    -   偽の `yt-dlp` を起動する signal のテストは、この決定より、次のタスク 0005 に従う決定を先に当てて、直列に残す。
    -   採らなかった案: 時間に敏感なので、はじめから直列に残す案。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
-   直列に残す理由は、テストの doc コメントに英語で書き、実装の計画書にも一覧を載せる（3.2 節）。
    -   理由: 要件書 1 章の決定のとおりである。コメントの形を決めておけば、比較のスクリプトが、理由のない直列のテストを機械的に見つけられる（3.5 節）。
    -   人が選んだ（理由をコメントと計画書の両方に書くこと）。コメントの形（3.2 節）は、この決定を確かめられる形にするために本書で定めた。人には尋ねていない。PR のレビューで確かめてもらう。
    -   ADR: なし。本タスクの中で閉じる。
-   同じテストの中で、同じキャッシュのディレクトリのロックを 2 回以上取るテストは、直列に残す。ロックが空いたことを確かめるために取って閉じた後で、また取るテストもこれに当たる。
    -   背景: 子プロセスは、fork してから exec するまでの間、親プロセスの fd の複製を持つ。ほかの並列のテストがその間に fork すると、あるテストが閉じたはずの flock がその子プロセスに残り、同じテストが次にロックを取るときに失敗しうる。タスク 0128 では、並列にしたテストの 1 回の失敗（ロックが `busy`）の原因を、この仕組みによるものと推測した。再現させて確かめてはいない（`docs/tasks/0128_chief_test_speedup/03_implementation_plan.md` 7.3 節）。`cmd/yt2column` のテストは CLI を同じプロセスの中で走らせ（`cmd/yt2column/run_test.go:203-205`）、CLI はキャッシュのディレクトリのロックを取る（`internal/job/job.go:105`）。並列にするテストの多くは、git・bash・make・CLI の子プロセスを起こす。
    -   理由: この失敗はまれにしか起きず、AC-04 の `-race -count=3` で見つかるとは限らない。並列にして失敗したものだけを戻す案では、失敗が後から出るおそれが残る。
    -   ロックを 1 回だけ取るテストは並列にする。子プロセスが持つ複製はそのテストのロックを長く保つだけで、そのテストの中で次の取得はないので、判定は変わらない。ほかのテストは別のキャッシュのディレクトリ（各テストの `t.TempDir()`）を使うので、そのロックを取らない。
    -   0128 は、子プロセスを起こすテストを直列に残すという、より広い決まりを採った。本タスクは、それより狭い 2 つの決まり（ロックの 2 回目の取得と、書いた直後の実行ファイルの起動）で足りると考える。fd の複製で判定が変わるのは、閉じたロックの後に同じファイルのロックをまた取るときと、書いたばかりのファイルを起動するときだからである。ほかのテストは別のキャッシュのディレクトリを使うので、残った複製に妨げられるのは、そのロックを閉じたテスト自身の後の取得（テストのプロセスの中でも、そのテストが起こす子プロセスの CLI でも）だけである。
    -   採らなかった案: すべて並列にし、AC-04 で失敗したものだけを直列に戻す案。0128 と同じく、子プロセスを起こすテストをすべて直列に残す案（`cmd/yt2column` のテストの多くが直列に残り、F-001 に届かない見込みが高い）。
    -   人が選んだ（2 回以上取るテストを直列に残すこと）。0128 との違いの理由は、レビューで足した説明である。PR のレビューで確かめてもらう。
    -   `CLAUDE.md`「Performance」の、正しさの義務を足す最適化に当たる（要件書 4.1 節）。義務の固定の仕方は 3.2 節のとおりである。
    -   ADR: なし。本タスクの中で閉じる。
-   書いた直後の実行ファイル（偽の `yt-dlp` を含む）を起動するテストは、直列に残す（要件書 1 章の決定）。
    -   背景: タスク 0005 の計画書は、偽の `yt-dlp` のスクリプトを起動するテストを `t.Parallel` にしないと決めている（`docs/tasks/0005_cli_assembly/03_implementation_plan.md:373`・`:716`）。並列のほかのテストが、スクリプトの書き込みの間に fork すると、子プロセスが書き込みの fd の複製を exec まで持つ。その間にスクリプトを起動すると、Linux では `ETXTBSY` で失敗しうる。ロックの決定と同じく、fork から exec までの fd の複製が原因である。
    -   起動するのがテスト自身でも、テストが呼ぶ製品の処理（偽の `yt-dlp` を起動する CLI）でも、同じく直列に残す。
    -   すでに並列のテストが使う、実行ファイルを書いてすぐに起動するヘルパー（`deadcode_test.go:368`・`:423`、`makefile_test.go:400`、`mergemain_test.go:793` など）は、テストを並列のままにし、書き込みから close までを `syscall.ForkLock` の読み取りのロックの中で行う（要件書 1 章の決定）。`os/exec` は fork の間このロックを書き込みのロックで取るので、その間は同じプロセスの中で fork が起きない（`$GOROOT/src/syscall/exec_unix.go:19-65`）。偽の `yt-dlp` を書く `internal/transcript/testutil` は本タスクの範囲の外なので、それを起動するテストは直列に残す。
    -   3 文書のレビューで見つかり、人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
-   `newGitRepo` は、`t.Setenv` を呼ばず、隔離した環境を、自分が起動する git と、テストが製品の処理に渡す runner の両方に渡す（3.3 節）。製品のコードは変えない。
    -   理由: 要件書 1 章の決定のとおりである。製品の処理のうち `protocolCheck` は runner を受け取り（`internal/mergepr/protocolcheck.go:423-425`）、`gitCorrectionSource` は runner と環境をパッケージの中のフィールドで持つ（`internal/mergepr/corrections.go:65-72`）。同じパッケージのテストからは、隔離した環境の runner をこれらに渡せる。
    -   人が選んだ（ヘルパーだけを変えて並列にすること）。runner の渡し方、`newGitRepo` の環境の作り方、直列に残すテストのための別の作り方、`newGitCorrectionSource` を確かめるテストを直列に残すこと、2 つめの義務を固定しないこと（3.3 節）は、3 文書のレビューを受けて本書で定めた。人には尋ねていない。PR のレビューで確かめてもらう。
    -   ADR: なし。本タスクの中で閉じる。

**実装の際に決めたこと（2026-11-29）:**

-   AC-01 の基準を「`./...` の実時間の中央値が変更前の 90% 以下」から「`cmd/yt2column` と `internal/mergepr` を単独で実行した実時間の中央値が、それぞれ変更前より短い」に変える。`./...` の実時間の中央値の比は記録するが、判定はしない。当初の F-001 の「`./...` の 90% 以下」の目標は、このタスクでは達成しない。
    -   理由: 実装して `_checks/compare.sh` で測ると、`./...` の中央値の比は、測るたびに 0.928、0.977、0.972 と変わり、同じコードを 2 回測ったときのばらつき（約 3〜7%）の範囲だった。パッケージごとの時間を見ると、変更後の `./...` でも `cmd/yt2column` が全体の実時間を決めている（約 83 秒）が、単独では約 46 秒で終わる。残りの時間は、同時に走るほかのパッケージとの CPU の取り合いによるものと考えられ、全体の実時間は 2 つのパッケージではなく CPU の総量で決まっていると考えられる。一方、2 つのパッケージを単独で実行すると、中央値は `cmd/yt2column` が 61.7 秒から 46.5 秒（比 0.754）、`internal/mergepr` が 25.6 秒から 16.9 秒（比 0.660）に短くなり、ばらつきより十分に大きい。並列化の効果は単独の実行で確かめられるので、それを AC-01 の基準にする。全体の実時間を縮めるには CPU の総量を減らす必要があり、#1208 で検討する。
    -   採らなかった案: `./...` の 90% 以下を保つ案（測定のばらつきと同じ大きさの差で、このタスクの範囲では届かない）。`./...` の中央値が変更前より短いことを基準にする案（ばらつきの範囲で、通っても効果の証拠にならない）。
    -   人が選んだ（パッケージ単独の時間で判定し、PR に `./...` が縮まなかったことを書く）。
    -   ADR: なし。本タスクの中で閉じる。

本書の行番号は、コミット `2d7cc2f5`（`origin/main`）で確かめた。

概念モデルとシステム構成の Mermaid の図は省く。変えるのは 2 つのパッケージのテストの実行の仕方で、コンポーネントの関係は変わらない（`docs/dev/conventions/requirements_process.md`「Simple Process」の「May be omitted」）。

## 2. システム構成

N/A。コンポーネントの構成とデータの流れを変えない。

## 3. コンポーネント設計

### 3.1. 変更するファイル

| ファイル | 変更 | 責務 |
|---|---|---|
| `cmd/yt2column/*_test.go` | 変更 | 独立したトップレベルのテストに `t.Parallel()` を足す。直列に残すテストに理由のコメントを足す（3.2 節）。実行ファイルを書くヘルパーの書き込みを `syscall.ForkLock` で守る（1 章） |
| `cmd/yt2column/test_helpers.go` | 変更 | 直列に残すテストが呼ぶヘルパーを 1 つ足す（3.2 節） |
| `internal/mergepr/*_test.go` | 変更 | `cmd/yt2column` と同じ。`newGitRepo` を使う並列のテストは、3.3 節の runner で製品の処理を呼ぶ |
| `internal/mergepr/test_helpers_git.go` | 変更 | `newGitRepo` の隔離を `t.Setenv` から、git に渡す環境に移す。直列に残す 3 つのテストのために、今の動きを残したリポジトリの作り方を足す（3.3 節） |
| `internal/mergepr/test_helpers.go` | 変更 | 直列に残すテストが呼ぶヘルパーを 1 つ足す（3.2 節） |
| `docs/tasks/0134_serial_test_parallel/_checks/compare.sh` | 追加 | 変更前と変更後を比べる一時スクリプト（3.5 節） |

製品のコード（2 つのパッケージのほかのファイル）は変えない（AC-05）。`TestMain`（`cmd/yt2column/main_test.go:24`、`internal/mergepr/main_test.go:19`）は変えない。

### 3.2. 並列にするテストと直列に残すテスト

-   トップレベルのテストの関数の頭で `t.Parallel()` を呼ぶ。サブテストには新しく足さない（1 章）。今サブテストで `t.Parallel()` を呼んでいるテストは、そのままにする。
-   **直列に残す**とは、そのテストも、その祖先のテストも `t.Parallel()` を呼ばないことである（要件書 6 章）。
-   次のテストは直列に残す。
    -   **環境変数と作業ディレクトリ:** `t.Setenv`・`t.Chdir`・`os.Setenv`・`os.Chdir` を、そのテストかそのサブテストの中で呼ぶテスト。コミット `2d7cc2f5` では、`TestReadRevisionProtocols`・`TestTrailerReadingIgnoresConfig`・`TestNewMergemainIgnoresTheCallersGitEnvironment`・`TestMergeStopsAfterTheMergeKnown`・`TestOutPathInsideCacheDir`・`TestRunExecutionPaths` が当たる（要件書 1 章の背景）。`TestRunExecutionPaths` は、表の 1 行が `t.Chdir` を呼ぶ（`cmd/yt2column/run_test.go:503-505`）ので、テスト全体を直列に残す。
    -   **書いた直後の実行ファイルの起動:** テストか、テストが呼ぶ製品の処理が、そのテストの中で書いた実行ファイルを起動するテスト（1 章）。偽の `yt-dlp`（`internal/transcript/testutil/helpers.go:139-146` の `writeScript` で書く）を CLI に起動させるテストと、スタブのスクリプトを書いて実行するテストが当たる。`newRunEnv` は、どのテストにも偽の `yt-dlp` の tripwire を書く（`cmd/yt2column/run_test.go:127`）。CLI が字幕を取りに行くテスト（tripwire をわざと起動させるものを含む）が当たり、キャッシュがあって起動しないテストは当たらない。
    -   **パッケージの変数:** パッケージの変数を書き換えるテスト。コミット `2d7cc2f5` では、`writeFile`・`removeAllDir` を差し替える `TestPrepareRemovesWorkDirOnWriteFailure`・`TestPrepareReportsFailedRemovalOfPartialWorkDir` が当たる。
    -   **ロックの 2 回目の取得:** 同じテストの中で、同じキャッシュのディレクトリのロックを 2 回以上取るテスト（1 章）。「取る」とは、ロックの取得が成功することである。テストのプロセスの中で取ったロックを閉じた後に、同じテストが同じディレクトリのロックをまた取るなら、2 回目が子プロセスの CLI（`startCLIChild`、`cmd/yt2column/test_helpers.go:194`）の取得でも当たる。取得が失敗すると確かめる呼び出し（`TestSIGKILLWithoutYtDlp` の `cmd/yt2column/signal_test.go:244`）と、子プロセスの CLI が先に取るロックは数えない。どのテストが当たるかは、実装の際に、次の 3 つの入口の呼び出しをテストごとに数えて確かめる。
        -   テストのプロセスの中で CLI を走らせる `runEnv.run`（`cmd/yt2column/run_test.go:203-205`。`run_test.go`・`cost_test.go`・`token_test.go`・`signal_test.go` が使う）
        -   `run` の直接の呼び出し（`startHolder`、`run_test.go:377-388`）
        -   `cachelock.Acquire` の直接の呼び出し（`waitForLockFree`、`signal_test.go:224`）
    -   3.4 節で、並列にできないと判断したテスト。
-   **理由のコメント:** 直列に残すトップレベルのテストの doc コメントに、`Serial: ` で始まる行を 1 つ置き、その後に理由を英語で書く（例: `// Serial: it calls t.Chdir.`）。比較のスクリプトは、この行の有無を確かめる（3.5 節）。
-   **義務の固定:** 直列に残すテストを後で誰かが並列にしたとき、テストが失敗するようにしておくことである。
    -   環境変数と作業ディレクトリの理由で直列に残すテストは、関数の頭に `t.Parallel()` を足すと panic する。1 つのテストが `t.Setenv` か `t.Chdir` と `t.Parallel()` の両方を呼ぶとどちらの順でも panic し、祖先が `t.Parallel()` を呼んだ後に子が `t.Setenv` か `t.Chdir` を呼んでも panic するからである（Go 1.27.1 の `src/testing/testing.go` の `T.Parallel` と `denyParallel`、`:1912-1919`・`:1996`）。そのため、義務は Go の `testing` パッケージが守る。
    -   環境変数と作業ディレクトリのほかの理由（パッケージの変数、ロックの 2 回目の取得、書いた直後の実行ファイルの起動、3.4 節の理由）で直列に残すテストは、それだけでは守られない。これらのテストは、冒頭で 3.1 節のヘルパーを呼ぶ。ヘルパーはテスト用の環境変数を 1 つ `t.Setenv` で置くだけで、テストの判定と入力は変えない。そのテストかその祖先が後で `t.Parallel()` を呼ぶと panic し、テストは失敗する。タスク 0128 の `fixUmask`（`internal/chief/test_helpers.go`）と同じ固定の仕方である。
    -   ヘルパーが置く環境変数は、テストのほかに読むもののない名前にする。`cmd/yt2column` の子プロセスの CLI の環境は許可リストで作るので、そこには渡らない（`cmd/yt2column/test_helpers.go:71-74`）。
    -   ヘルパーを呼ぶテストは、`TestMain` が作るスナップショット（3.4 節）を読まない。スナップショットを読むテストは `t.Setenv` を使ってはならないからである（`internal/snapshottest/snapshot.go:106-109`）。

Go の `testing` パッケージは、`t.Parallel()` を呼んだトップレベルのテストを一時停止させ、直列のトップレベルのテストがすべて終わってから再開する（`go doc testing.T.Parallel`）。そのため、直列に残したトップレベルのテストは、並列のトップレベルのテストと同時には走らない。直列のテストが書き換えた環境変数、作業ディレクトリ、パッケージの変数を、並列のテストが読むことはない。直列のテストが取るロックも、並列のテストが起こす子プロセスには受け継がれない。

### 3.3. `newGitRepo` の環境の隔離

-   `newGitRepo` は、今と同じ空の `HOME` を作り、環境を作って `gitRepo` に持たせる。環境は、今の `gitInput` と同じく `cmdrunner.GitEnv(os.Environ())` で呼び出し元の `GIT_*` を外したものの、`HOME` をその空のディレクトリに、`XDG_CONFIG_HOME` を `<HOME>/.config` に替えたものである。`GIT_*` を外すので、pre-commit のフックの中で走るテストでも、フックの `GIT_INDEX_FILE` などが実のリポジトリに及ばない。`t.Setenv` は呼ばない。隔離する変数は今と同じ 2 つで、`takeInEnv`（`internal/mergepr/test_helpers_git.go:255-266`）が足す `GIT_CONFIG_NOSYSTEM=1` は足さない。製品の処理が git を起動する環境を、今と変えないためである。
-   `gitRepo` が自分で起動する git（`gitInput`、`internal/mergepr/test_helpers_git.go:82-101`）は、その環境で起動する。
-   並列にするテストが製品の処理を呼ぶときは、`gitRepo` が、その環境を持つ runner を返す。runner は、ディレクトリとその環境を `cmdrunner.NewOS` に渡して作る（`newGitRunner` と同じく、`GIT_*` を外した環境である）。`protocolCheck` には `newProtocolCheck` でその runner を渡す。`gitCorrectionSource` には、パッケージの中のフィールド（`reader` と `env`）にその runner と環境を入れて作る。
-   この形に変えるのは、`newGitRepo` を使う、並列にするテストの中の `newGitRunner`・`newGitCorrectionSource` の呼び出しだけである。`TestTrailerReading` の呼び出し（`corrections_test.go:636`）は `t.TempDir()` を渡すので、ディレクトリは変えず、環境と runner だけを変える。コミット `2d7cc2f5` では次の箇所が当たる。
    -   `gitRepo.Check`（`internal/mergepr/test_helpers_git.go:166-172`）。呼ぶのは `TestCheckProtocolHistories`（`protocolcheck_test.go:458`）・`TestCheckProtocolSummary`（`:501`）・`TestCheckProtocolUnreadable`（`:602`）である。
    -   `TestBaseCommitReadsTheRefItself`（`protocolcheck_test.go:748`）。
    -   `TestTrailerReading`（`corrections_test.go:636`）。
-   `TestRangeLines`（`corrections_test.go:78`・`:105`）と `TestMergedLines`（`:168`）は、直列に残し、直列のための別の作り方（下の「直列に残すテストの扱い」）を使う。製品の `newGitCorrectionSource` を通して `rangeLines`・`mergedLines` を呼ぶテストは、この 2 つだけである。並列にして呼び方を替えると、`newGitCorrectionSource` が runner を作る部分（`internal/mergepr/corrections.go:76-78`）を確かめるテストがなくなる（F-002）。
-   直列に残すテストだけが呼ぶヘルパー（`readValues`、`protocolcheck_test.go:180-191`）と、直列に残すテストの中の呼び出し（`protocolcheck_test.go:227`、`corrections_test.go:258`）は変えない。`newGitRepo` を使わないテスト（`TestBaseRefRejectsInvalidNames`、`protocolcheck_test.go:703`。`TestTrailerReadingRefusesUnlistableParent`、`corrections_test.go:738`）の呼び出しも変えない。
-   **直列に残すテストの扱い:** `newGitRepo` を使い、製品が環境変数や作業ディレクトリをどう扱うかを確かめるテスト（`TestReadRevisionProtocols`・`TestTrailerReadingIgnoresConfig`・`TestNewMergemainIgnoresTheCallersGitEnvironment`）は、製品の `newGitRunner`・`newGitCorrectionSource`・`NewMergemain` をプロセスの環境で呼んだときの動きを確かめる。たとえば `TestReadRevisionProtocols` のサブテスト `GIT_DIR` は、`t.Setenv` で置いた `GIT_DIR` を `gitEnviron` が外すことを確かめる（`protocolcheck_test.go:252-258`）。サブテスト `user configuration` と、`TestTrailerReadingIgnoresConfig` の前提の確かめ（素の git が設定を読むこと、`corrections_test.go:250`）は、プロセスの `HOME` が `gitRepo` の `HOME` を指していることに頼る。そのため、これらのテストには、今の `newGitRepo` の動き（`t.Setenv` で `HOME` を空のディレクトリに、`XDG_CONFIG_HOME` を `<HOME>/.config` に向け、`gitInput` もその時のプロセスの環境で git を起動する）をそのまま残した別の作り方を用意する。3 つのテストと、上の `TestRangeLines`・`TestMergedLines` は、リポジトリを作る呼び出しをそれに替えるだけで、ほかは変えない（AC-08・AC-11）。そのため、`newGitRunner`・`newGitCorrectionSource`・`gitEnviron` は、直列に残すテストから引き続き呼ばれる。
-   並列にするテストは、製品の処理を `newGitRunner` ではなく、この節の runner を通して呼ぶようになる。判定と入力は変えない。どのテストがこの形に変わったかは、変更の前と後の呼び方とともに実装の計画書に記録し、PR のレビューで読む（AC-09）。
-   **義務:** `newGitRepo` を使う並列のテストは、製品の処理をこの節の runner を通してだけ呼ぶ（要件書 4.1 節の 2 つめの義務）。並列のテストが `newGitRunner(r.Dir)` などを直接呼ぶと、利用者の git の設定がテストに届く。これを、並列にすると失敗する形で固定する安い仕組みはない。そのため、`gitRepo` の doc コメントと実装のコミットメッセージに書き、PR のレビューで読む。

### 3.4. 並列にするときに確かめること

テストを並列にする前に、テストごとに次のことを確かめる。

-   **プロセス全体の状態。** テストとそのヘルパーが、3.2 節の直列に残す理由のどれかに当たらないか確かめる。`grep` で `Setenv`・`Chdir`・パッケージの変数への代入を探し、ヘルパーの中も見る。
-   **共有のファイル。** テストが、ほかのテストと同じパスに書かないか確かめる。`os.TempDir()` の下の決まった名前と、リポジトリの中のファイルが当たる。たとえば `makeDryRun` は、リポジトリのトップレベルで `make -n` を実行する（`cmd/yt2column/makefile_test.go`）。リポジトリに書かないことを確かめる。
-   **共有のフィクスチャ。** `TestMain` が作るスナップショットの置き場（`snapshotStore`、`cmd/yt2column/test_helpers_gitfixture.go:35`、`internal/mergepr/test_helpers_git.go:24`）を、テストが読むだけであることを確かめる。今並列のテスト（`review_records_test.go`・`mergemain_test.go`）は、すでにこれを使っている。
-   **ロック。** テストが同じキャッシュのディレクトリのロックを 2 回以上取らないか確かめる（3.2 節）。
-   **書いた実行ファイル。** テストか、テストが呼ぶ製品の処理が、そのテストの中で書いた実行ファイルを起動しないか確かめる（3.2 節）。偽の `yt-dlp` を書くヘルパー（`transcripttestutil` の呼び出し）と、`os.WriteFile` で実行の権限を付けて書く箇所を探す。
-   **時間に依存する判定。** 実際の時間で待つテストが、並列の負荷で遅れて失敗しないか、AC-04 の実行で確かめる。失敗するなら、そのテストは直列に残し、理由のコメントを書く（1 章）。判定の時間は変えない。

### 3.5. 比較の一時スクリプト

`docs/tasks/0134_serial_test_parallel/_checks/compare.sh` は、AC-01・AC-03・AC-05・AC-06・AC-11 を判定する。言語はシェル（bash）とし、`git`・`go`・`jq`・`awk` を使う。`jq` は `make test` が前提にしている（`CLAUDE.md`「Development Notes」）。スクリプトは、計測の段と判定の段の 2 つに分ける。計測の段は 15 分前後かかり、判定の段は保存した出力を読むだけなので、壊し方の確認を判定の段だけで行えるようにするためである。

-   **入力:** 作業ツリーのトップレベルで実行する。`git fetch origin main` は実行者が先に行う。
-   **計測の段:**
    -   作業ツリーに変更があれば、判定できないものとする（変更後の木は `HEAD` のコミットから作るので、コミットしていない変更は測れない）。
    -   マージベースと `HEAD` を、それぞれ一時ディレクトリに `git clone` して取り出す。取り出したものが、要件書 6 章の変更前の木と変更後の木である。`git archive` は使わない。展開した木には `.git` がなく、`./...` のすべてのテストが `.git` なしで走ることを確かめていないからである。`git worktree` も使わない（`docs/dev/guides/chief_guide.md` 6 節）。2 つの木を同じ形で作るので、置き場所の違いが時間に入りにくい。
    -   各木で、まず `go test -tags test -race -count=1 -run '^$' ./...` を 1 回実行して、ビルドを済ませる（計測しない）。その後、変更前の木と変更後の木で、`go test -tags test -race -count=1 -json ./...` を交互に 3 回ずつ実行する。各回の実時間を秒の単位で計る。交互に実行するのは、機械の負荷の揺れが比に入りにくくするためである。
    -   その後、`cmd/yt2column` と `internal/mergepr` のそれぞれを単独で、`go test -tags test -race -count=1 ./<パッケージ>` により、変更前の木と変更後の木で交互に 3 回ずつ実行し、各回の実時間を計る（AC-01）。
    -   変更後の木の 2 つのパッケージについて、`go test -tags test -list '^Test'` の出力も取る（AC-06）。
    -   各回の `-json` の出力、実時間、2 つのコミット、`-list` の出力、`git diff --name-status --no-renames <マージベース> HEAD` の出力、2 つのパッケージの `_test.go` の `git diff -U0 <マージベース> HEAD` の出力を、実行者が指定するディレクトリ（作業ツリーの外）に保存する。
    -   SIGINT・SIGHUP・SIGTERM のどれかが無視された状態で始まったときは、何も実行せずに、判定できないものとする（終了コード 2）。確かめは、bash 5 以上の `trap -p` が、受け継いだ無視を表示することで行う。bash 3.2 は受け継いだ無視を表示しないので、bash の版が 5 より前なら、同じく判定できないものとする（`CLAUDE.md` は `make test` に bash 4 以上を求めている）。バックグラウンドや `nohup` の実行ではこれらが無視された状態でテストが始まり、`skipIfIgnored`（`cmd/yt2column/signal_test.go:291-296`）が signal のテストを 6 回とも `skip` にする。そうなっても AC-03 の名前の集合は一致するので、判定が中身を失うのを防ぐためである。実行者は、端末の前面で実行する。
-   **判定の段:** 計測の段が保存したディレクトリと、変更後の木のテストのファイル（`HEAD` のもの）を読む。
    -   AC-01: 2 つのパッケージを単独で実行した実時間（各木で交互に 3 回ずつ）の中央値を、パッケージごとに比べ、変更後が変更前より短い（比が 1 未満である）ことを確かめる。`./...` の中央値の比は表示するが、判定しない。
    -   AC-03: 6 回の出力から、`pass` と `skip` のテストとサブテストの名前の集合を取り出し、6 回で同じであることを確かめる。どの回かに `fail` の行があれば、判定が通らないものとする。
    -   AC-05: 保存した `git diff --name-status` の各行が変更か追加で、パスが要件書 AC-05 のパスに合うことを確かめる。`test_helpers` で始まるファイルは、変更後の木で `//go:build test` の行を持つことも確かめる。
    -   AC-11: 保存した `_test.go` の差分の、追加と削除の行を分ける。`t.Parallel()` を呼ぶ行、`// Serial: ` で始まる行、直列に残すテストのヘルパーを呼ぶ行の追加は許す。それ以外の行は、`internal/mergepr` の `newGitRepo` を使うテストのファイル（`protocolcheck_test.go`・`corrections_test.go`・`mergemain_test.go`）と、`syscall.ForkLock` で守るヘルパーのファイル（`cmd/yt2column/deadcode_test.go`・`makefile_test.go`）の中にあるときだけ許し、PR のレビューで AC-09 の記録と 1 章の決定に照らして読めるよう、すべて表示する。ほかのファイルにあれば、判定は通らない。
    -   AC-06: `-list` の出力のテストのそれぞれについて、そのテストの関数を 2 つのパッケージの `_test.go` から探し、本体の頭に `t.Parallel()` のないものを並べる。どれもが、関数の直前の doc コメントに `// Serial: ` で始まる行を持つことを確かめる。ファイルは `gofumpt` で整形されているものとして、行の形で読む。テストの集合を `-list` からとるのは、raw 文字列の中の `func Test…`（`cmd/yt2column/deadcode_test.go` のフィクスチャ）と、`-tags test` でビルドされないテスト（`cmd/yt2column/integration_test.go`）を数えないためである。
-   **出力:** 各回の実時間、2 つの中央値とその比、2 つのコミット、各判定の結果、変わったファイルの一覧、AC-11 で表示する行、AC-06 の直列のテストの一覧（パッケージ、テストの名前、`Serial: ` の行の理由）を表示する。表示は、計画書の検証の記録と PR の説明に写す（AC-02・AC-07）。
-   **終了コード:**
    -   すべての判定が通れば 0、どれかが通らなければ 1 とする。
    -   `go test` がテストの失敗で 0 以外を返しても、出力が読めれば、出力から判定する。テストの失敗は AC-03 の判定が通らないものとして 1 になる。
    -   判定できないとき（作業ツリーの変更、コマンドの失敗、パッケージの行のない出力、保存したものの欠け）は 2 とする。判定できないときに 0 を返さない。
-   **後始末:** clone した一時ディレクトリは、終了の仕方によらず消す。作業ツリーとリポジトリには何も書かない。保存したディレクトリは、記録を写した後に実行者が消す。
-   **失敗した実行:** どの回かにテストが失敗して AC-03 が通らないときは、原因を調べる。変更前の木でも失敗するなど、本タスクの変更によらない失敗なら、スクリプトの全体を実行し直す。どちらの場合も、すべての実行を記録に残す。

このスクリプトは一時スクリプトであり、`docs/dev/conventions/requirements_process.md`「Temporary scripts (`_checks/`)」の 4 つの性質だけを持つ。それを超える備え（ほかの環境への対応、敵対的な入力への備え）は要らない。読む入力は、同じ実行者が同じ機械で作った `go test` の出力と、`git` の出力と、本タスクの PR のテストのファイルだけである。実行するのは、テストのファイルに変更のない `HEAD` での 1 回（8 章）、PR を作る前の 1 回、その後にスクリプトか 2 つのパッケージのテストが変わったとき（レビューの直し、`origin/main` の取り込み）だけである。

## 4. エラーハンドリング設計

N/A。製品のコードのエラーの扱いは変えない。比較のスクリプトの終了コードは 3.5 節のとおりである。

## 5. セキュリティ考慮事項

N/A。`docs/dev/security.md` の条件のどれにも当たらない（[01_requirements.md](01_requirements.md) 4.2 節）。`newGitRepo` の変更（3.3 節）は、利用者の git の設定がテストに届かないことを、今と同じ 2 つの変数で保つ。

## 6. 処理フローの詳細

N/A。製品の処理の流れは変わらない。テストの実行の順序は、3.2 節のとおり、直列のトップレベルのテストが先に終わり、その後に並列のテストが同時に走る。

## 7. テスト戦略

-   **AC-01・AC-03・AC-05・AC-06・AC-11:** 3.5 節の比較のスクリプトで確かめる。各判定は、少なくとも 1 つの壊し方で失敗することを、判定の段の入力（保存した出力と、変更後の木のテストのファイル）を壊して確かめ、計画書の一時スクリプトの記録に残す。計測の段の signal と bash の版の確かめも、少なくとも 1 つの壊し方で失敗することを確かめる。
-   **AC-08:** 変更後の木で、要件書 AC-08 の製品の処理を一時的に壊し、対応するテストが失敗することを確かめて、計画書に記録する。壊し方は確かめた後に戻し、コミットしない。
-   **AC-04:** `go test -tags test -race -count=3 ./cmd/yt2column ./internal/mergepr` を変更後の木で実行する。
-   **AC-10:** `make test` と `make lint` を実行する。
-   **AC-02・AC-07・AC-09:** 計画書の記録と PR の説明を、PR のレビューで読む。
-   **義務の固定（3.2 節）:** 3.1 節のヘルパーを呼ぶテストの 1 つに一時的に `t.Parallel()` を足し、テストが panic で失敗することを確かめて、実装のコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
-   新しいテストは足さない。3.3 節で製品の処理の呼び方が変わったテストは、判定と入力を変えていないことを PR のレビューで読む。

## 8. 実装の優先順位

1.  比較のスクリプトを書き、テストのファイルに変更のない `HEAD` で、AC-01 が通らず、AC-03・AC-05 が通り、AC-06 が通らない（理由のコメントがまだない）ことを確かめる。
2.  `internal/mergepr` の `newGitRepo` を変え（3.3 節）、パッケージのテストに `t.Parallel()` と理由のコメントを足す。
3.  `cmd/yt2column` のテストに `t.Parallel()` と理由のコメントを足す。
4.  比較のスクリプト、`-count=3` の実行、`make test`・`make lint` で確かめ、結果を記録する。

`internal/mergepr` を先にするのは、`newGitRepo` の変更が本タスクでただ 1 つ、`t.Parallel()` の追加を超える変更だからである。

## 9. 将来の拡張性

-   ほかのパッケージのテストを並列にするときも、3.2 節と 3.4 節の判断の仕方を使える。リポジトリ全体に `t.Parallel()` を求める規則（リンタなど）は、本タスクの範囲の外である（要件書 2.3 節）。

## 変更履歴

- 2026-11-29 承認（isseis、#1216）
- 2026-11-29 セッション中の再承認：AC-01 の基準を「`./...` の実時間が 90% 以下」から「2 つのパッケージを単独で実行した実時間が、それぞれ変更前より短い」に変えた（isseis、#1225）
