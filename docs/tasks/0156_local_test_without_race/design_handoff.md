# 設計への申し送り：0156 ローカルのテストを既定で -race なしにし、fixprguard のテストのメモリを減らす

要件定義（[01_requirements.md](01_requirements.md)）の段階で挙がった、設計（`02_architecture.md`）で決める事項である。設計書は、各項目について採った方法か、当てはまらない理由を記録する。

## H-01: メモリの測り方

**懸念:** AC-13 と AC-18 は、テストのバイナリの最大常駐サイズと、全体（`./...`）の実行で並行に走るテストのバイナリの常駐サイズの合計の最大値を求める。`go test` は、パッケージごとにテストのバイナリをビルドして子プロセスとして走らせる。`/usr/bin/time -l go test ...` の `maximum resident set size` は、`go` コマンドが待った子孫のプロセスのうち最大のものの値で、1 パッケージなら多くはテストのバイナリの値になるが、コンパイルやリンクの方が大きいとその値になる。そのため、テストのバイナリの値を表すとは限らない。
**重要な理由:** 測る対象を取り違えると、前後の比較（AC-17）が意味を持たない。
**候補:** 次のどれかを設計で選ぶ。
- `go test -c` でテストのバイナリを作り、それを `/usr/bin/time -l` の下で直接走らせる（パッケージ単位の値）。
- 全体の実行では、実行中のテストのバイナリの常駐サイズを一定の間隔で取り、バイナリごとの最大値と、同じ時点の合計の最大値を取る。

あわせて、テスト結果キャッシュを使わないための指定（`-count=1` など）と、ビルドキャッシュをどちらの状態で測るかを決める。
**関連:** F-006、F-007、AC-13、AC-17、AC-18、AC-19

## H-02: ガードのテストの置き場所と、`make test-race` のフラグの関係の確かめ方

**懸念:** AC-10 は、`make test-race` のフラグが「`make test` のフラグに `-race` を 1 つ足したもの」であることなど、フラグの関係を確かめるテストを求める。今のガードは `internal/devguard/makefile_test.go` の `TestPreCommitGoTestMatchesMakeTest`（`make test` の 1 つ目の `go test` を文字列 `go test -tags test -race -v ./...` で固定している。`:40`）と `TestMakeDocGuardTargets`、`internal/devguard/product_dev_targets_test.go` にある。
**重要な理由:** 今のガードは `make test` のコマンドを文字列で固定しているので、タスク 0155（`-v` を外す）と本タスク（`-race` を外す）のどちらが先に入っても、もう一方がその文字列を直すことになる。ほかの実行経路のフラグを `make test` のフラグとの関係で確かめれば、片方の変更で直す確認を、`make test` のフラグの `-v` の有無を確かめる 1 か所にとどめられる（§4.5）。
**候補:** `make test` の 1 つ目の `go test` には、文字列ではなく「`-tags test` を持ち、`-race` を持たず、ほかには `-v` しか持たず、`-v` の有無が本タスクの実装の PR をマージする時点の `main` のガードと同じ」を求める（AC-10）。`make test-race` は、`make -n` で展開したフラグが `make test` のフラグに `-race` を足したものに等しいことを確かめる。新しいテストを `internal/devguard` に置くか、既存のテストに加えるかを設計で決める。
**関連:** F-002、F-004、AC-06、AC-10、AC-11

## H-03: タスク 0155 との順序

**懸念:** タスク 0155（[#1356](https://github.com/isseis/yt2column/issues/1356)）は、`Makefile` の `test` のレシピ、`.pre-commit-config.yaml`、`internal/devguard`、`CLAUDE.md`、ADR-0038 の同じ行を変える。本書を書いた時点の `origin/main` には 0155 の計画が入っており（#1361）、実装の PR はまだである。0155 の計画は、ここで置き換える 0155 の AC を満たす手順と `diff` の確かめを持つので、要件定義書 §1「タスク 0155 との関係」のとおり、0155 の実装の時に直す。
**重要な理由:** 両タスクの関係は要件定義書 §1「タスク 0155 との関係」が決めた。本タスクの実装の PR の範囲と、ADR-0038 の食い違いの記述を外す時機は、0155 の進み方に左右される。
**候補:** 本タスクの実装を始める前に 0155 の実装の PR がマージ済みかを確かめ、マージ済みならその状態から始める。まだなら、関係で書いたガード（H-02）を使い、取り込むときの衝突を `Makefile` の行、`make test` のフラグの `-v` の有無を確かめる 1 か所、文書にとどめる。`make test-race` のフラグは `make test` のフラグから作り（Make の変数を共有するなど）、0155 が `-v` を外すときに `make test-race` の行を別に直さずに済むようにする（§1「タスク 0155 との関係」）。
**関連:** F-001、F-004、F-008、AC-22

## H-04: 製品側と開発側のパッケージの一覧の合わせ方

**懸念:** `internal/testsplit` は、`make test-product`・`make test-dev` が `-race` で走ることを前提に、`-race` 付きのビルドのパッケージの一覧を使っている（`internal/testsplit/lists.go:64-68`）。同じ一覧を、CI の `make test-product-ci`・`make test-dev-ci`（`-race` 付き）も使う。
**重要な理由:** AC-12 は、手元と CI のターゲットが一覧を共有したまま、`-race` の有無で一覧が変わるときに止まることを求める（ADR-0057 の共有の決定を保つ）。今は 2 つの一覧に違いが出るパッケージはないが、`!race` のファイルだけのパッケージができると、手元のターゲットから黙って落ちる。
**候補:** 一覧を作るときに、`-race` 付きと `-race` なしの両方のビルドで一覧を作って比べ、違うときは失敗する。make のターゲットが走らせるのは `testsplit run`（`Makefile:124`）で、`testsplit classify` は CI の `check-changes` ジョブだけが走らせる（`cmd/testsplit/main.go:10-15`）。そのため、比べる処理は `run` が通る層（`internal/testsplit/lists.go` の一覧の計算か、`Repo.Packages`）に置く必要があり、`classify` だけに置くと AC-12 を満たさない。置く層と、`classify` も一覧の違いで止まるか両方のジョブに倒すか、失敗の報告の形を設計で決める。`internal/testsplit/lists_test.go` の偽のモジュールには `race` のファイルだけのパッケージ（`internal/rdep/`）があり、その扱いも決める。
**関連:** F-005、AC-12

## H-05: パーサの時間の期限を判定するかどうかの切り替え方

**懸念:** AC-08 と AC-09 は、期限の判定を環境変数 `YT2COLUMN_TEST_TIMING` の下に置くことを求める。今は、ビルドタグのファイルの定数 `copiedParseChecksDeadline` で切り替えている（`internal/transcript/copied_format_norace_test.go:19`）。線形時間のテストは、すでに環境変数で切り替えている（`internal/publisher/display_render_norace_test.go`）。
**重要な理由:** 環境変数の読み方を 2 つのパッケージで別々に持つと、名前や値が食い違いうる。
**候補:** 線形時間のテストと同じ読み方（`internal/maketestutil` の `TestTimingEnv` など）を使い、`-race` なしのビルドで環境変数が判定を求めるときだけ期限を判定する。
**関連:** F-003、AC-08、AC-09
