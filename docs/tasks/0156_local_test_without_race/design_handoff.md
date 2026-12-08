# 設計への申し送り：0156 ローカルのテストを既定で -race なしにし、fixprguard のテストのメモリを減らす

要件定義（[01_requirements.md](01_requirements.md)）の段階で挙がった、設計（`02_architecture.md`）で決める事項である。設計書は、各項目について採った方法か、当てはまらない理由を記録する。

## H-01: メモリの測り方

**懸念:** AC-13 と AC-18 は、テストのバイナリの最大常駐サイズと、全体（`./...`）の実行で並行に走るテストのバイナリの常駐サイズの合計の最大値を求める。`go test` は、パッケージごとにテストのバイナリをビルドして子プロセスとして走らせる。`/usr/bin/time -l go test ...` の `maximum resident set size` は、`go` コマンドが待った子孫のプロセスのうち最大のものの値で、1 パッケージなら多くはテストのバイナリの値になるが、コンパイルやリンクの方が大きいとその値になる。そのため、テストのバイナリの値を表すとは限らない。また、一定の間隔で今の常駐サイズを取る方法は、取る時点の間に現れて消えたピークを取り逃がすので、取った値の最大値は実際の最大値より小さくなりうる。
**重要な理由:** 測る対象を取り違えると、前後の比較（AC-17）が意味を持たない。
**候補:** パッケージ単位の値（AC-13 と AC-18 の `internal/fixprguard` の 2 つの組み合わせ）と、全体の実行の値（AC-18 の `./...` の 2 つの組み合わせ）は測り方が違うので、どちらか一方を選ぶのでなく、それぞれの測り方を設計で決める必要がある。
- パッケージ単位の値の候補: `go test -c` でテストのバイナリを作り、それを `/usr/bin/time -l` の下で直接走らせる。
- 全体の実行の値の候補: テストのバイナリごとに OS が記録する最大常駐サイズ（`go test -exec` で各バイナリを `/usr/bin/time -l` の下で走らせる、など）を取る。並行に走るバイナリの合計の最大値は、各バイナリの最大値と走っていた期間から、同じ時点に走っていたバイナリの最大値の和（実際の合計の最大値を下回らない上限）として求めるか、一定の間隔で取る。どちらを使ったかを記録に書く。
- 一定の間隔で取る方法を使うときは、その間隔を記録に書き、記録する値が「取った値のうちの最大値」であって実際の最大値ではないことを明記する。

あわせて、テスト結果キャッシュを使わないための指定（`-count=1` など）と、ビルドキャッシュをどちらの状態で測るかを決める。
**関連:** F-006、F-007、AC-13、AC-17、AC-18、AC-19

## H-02: ガードのテストの置き場所と、`make test-race` のフラグの関係の確かめ方

**懸念:** AC-10 は、`make test-race` のフラグが「`make test` のフラグに `-race` を 1 つ足したもの」であることなど、フラグの関係を確かめるテストを求める。今のガードは `internal/devguard/makefile_test.go` の `TestPreCommitGoTestMatchesMakeTest`（`make test` の 1 つ目の `go test` を文字列 `go test -tags test -race ./...` で固定している。`:40`）と `TestMakeDocGuardTargets`、`internal/devguard/product_dev_targets_test.go` にある。
**重要な理由:** 今のガードは `make test` のコマンドを文字列で固定しているので、`make test` のフラグを変えるたびにその文字列を直すことになる。ほかの実行経路のフラグを `make test` のフラグとの関係で確かめれば、フラグを変えるときに直す確認を、`make test` のフラグそのものを確かめる 1 か所にとどめられる（§4.5）。
**候補:** `make test` の 1 つ目の `go test` には、フラグが `-tags test` だけであることを求める（AC-10）。`make test-race` は、`make -n` で展開したフラグが `make test` のフラグに `-race` を足したものに等しいことを確かめる。新しいテストを `internal/devguard` に置くか、既存のテストに加えるかを設計で決める。
**関連:** F-002、F-004、AC-06、AC-10、AC-11

## H-03: タスク 0155 の後の状態からの変更

**懸念:** タスク 0155（[#1356](https://github.com/isseis/yt2column/issues/1356)）の実装は [#1366](https://github.com/isseis/yt2column/pull/1366) でマージ済みで、`Makefile` の `test` のレシピ、`.pre-commit-config.yaml`、`internal/devguard`、`CLAUDE.md`、ADR-0038 の同じ行から `-v` を外した。本タスクはその後の状態からこれらを変える。0155 の要件定義書と設計書はフラグを `-tags test -race` の文字列で書いているが、0155 は完了したタスクなので直さない（要件定義書 §1「タスク 0155 との関係」）。
**重要な理由:** 0155 の文書を手本にすると、本タスクが外す `-race` を書き戻すおそれがある。今の決定は ADR-0038 の決定 1（`-v`）と決定 2（`-race`）が持つ。
**候補:** フラグの正本は ADR-0038 と本書の AC とし、0155 の文書のフラグの文字列は参照しない。`make test-race` のフラグは `make test` のフラグから作り（Make の変数を共有するなど）、後で `make test` のフラグを変えるときに `make test-race` の行を別に直さずに済むようにする。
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
