# ADR-0038: make deadcode の範囲をモジュール全体とし、データ競合の検出を CI のテストと make test-race に置き、時間の判定を -race なしで行う

## 状態

| 項目 | 値 |
|---|---|
| 状態 | `有効` |

## 背景

この ADR は、開発の確認の範囲についての 3 つの決定を持つ。到達できない関数を報告する `make deadcode` が何を解析し、いつ失敗するか、通常のテスト実行経路で `-race` とフラグをどうそろえるか、そしてテストの時間の判定（コピーした字幕のパーサの時間の期限と、表示用の Markdown の無害化の線形時間の判定）をどのビルドで行うかである。

到達できない関数の報告は、ほかの `main` パッケージやほかのパッケージのテストから届く関数まで含むと数百件のノイズになり、本当に到達できない関数を見逃す。報告があっても失敗しなければ、タスクの完了の条件に使えない（[0047 要件定義書](../../tasks/0047_deadcode_scope/01_requirements.md) §1）。

`make test` と CI の `Test` ジョブは全パッケージを `-race` 付きで実行する一方、pre-commit の `go-test` フックは `-race` なしで実行していた。Go は `-race` の有無と `-v` の有無をそれぞれキャッシュの鍵に含めるため、フラグが異なるとビルドキャッシュとテスト結果キャッシュが分断され、`make test` の直後でも pre-commit が全パッケージをビルド・再実行していた。また、pre-commit に `-race` が付いていないため、コミット前にデータ競合を検出できなかった。`origin/main`（`c3f73dbe`）での交互 3 回ずつの計測では、`./...` 全体の `-race` の実時間増は平均 +10.8%（79.96 秒 → 88.58 秒、中央値 +6.4%）にとどまり、`make test` 直後の同一 `PATH` での実行は `-v` なしではキャッシュヒット 0/65 件（88.16 秒）、`-v` ありでは 65/65 件（3.52 秒）であった。なお、git フック実行時のように `PATH` 先頭に `git --exec-path` が加わる場合は、ビルドキャッシュは全パッケージで共有される一方、`PATH` を参照する 22 パッケージがテスト結果キャッシュを外し、キャッシュヒットは 43/65 件（129.95 秒）であった（[0135 要件定義書](../../tasks/0135_unify_test_race/01_requirements.md) §1）。

コピーした字幕のパーサには、記事の生成を始める前の入力の検査の中で解析を終えるための予算がある（[0015 設計書](../../tasks/0015_copied_transcript_source/02_architecture.md) §7.3）。`-race` 付きのビルドでは長い入力の解析が手元の計測で約 23〜31 倍遅くなる。本番の CLI と拡張の記事生成モジュールは `-race` なしでビルドされる。WASM は `-race` でビルドできない（[0039 要件定義書](../../tasks/0039_large_input_test_timeout/01_requirements.md) §1、[0090 設計書](../../tasks/0090_extension_only_architecture/02_architecture.md)）。issue #1166 の計測では、`go test -race ./...` の全体の実行の中で、4 MiB の入力 7 つを `-race` 付きのビルドで解析するテストに約 101 秒かかり、`-race` 付きの実行で最も時間のかかるテストの 1 つである（[0129 要件定義書](../../tasks/0129_race_test_speedup/01_requirements.md) §1）。

表示用の Markdown の無害化には、入力を 4 倍にしたときの処理時間の比が 8 未満であることを確かめる線形時間のテストがある。このテストは、`-race` 付きと `-race` なしの全体の実行の中で、ほかのパッケージのテストと並行に走っていた。#1166 の並列化で同時に走るパッケージが増え、`-race` 付きの全体の実行で、CPU の競合のために時間比（4 倍の入力と元の入力の処理時間の比）が 11.3 になって失敗した。時間比の余裕は、線形の処理で期待される約 4 倍に対して 8 倍で、約 2 倍しかない（[0133 要件定義書](../../tasks/0133_linear_time_test_norace/01_requirements.md) §1）。

**決めることと選択肢：** 0155 では、`fixprguard finish` が、失敗した make のターゲットの出力の末尾だけを返すことが問題になり、次の 1 つの論点を決める必要があった。0155 より前の決定の論点は、この形では記録していない。

1.  **テストの実行経路のフラグの `-v`：** `make test` の 1 つ目の `go test` と、それと同じフラグで走らせる実行経路（pre-commit の `go-test` フック、`make doc-guard`、製品側と開発側の手元用のターゲット）に `-v` を付けるか。`-v` があると、パッケージの並びで失敗したパッケージより後ろにあるパッケージの、通ったテストのログが末尾を埋め、失敗したテストとパッケージの行を押し出す（PR #1352）。選択肢は、`-v` を付けたままそろえる、`-v` を外してそろえる、`-v` を残して出力から失敗箇所を取り出す、`finish` だけを `-v` なしの別のターゲットで走らせる、の 4 つである。

0156 では、複数の worktree で並行して開発すると、手元の `-race` 付きのテストがマシンのメモリを使い切ることが問題になり、次の 2 つの論点を決める必要があった。18 GiB の macOS で、3 つの worktree の `go test` が同時に走ったとき、スワップは 12 GiB 中 11.4 GiB を使い、`-race` 付きの `fixprguard.test` 1 つが 1.6 GiB を使っていた（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md) §1）。

2.  **手元のテストの実行経路の `-race`：** `make test` と、それと同じフラグで走らせる実行経路に `-race` を付けるか、付けないなら手元で `-race` 付きの実行をいつどう走らせるか。選択肢は、今のまま `-race` を付ける、`-race` をコミットの前（pre-commit の `go-test` フック）と CI だけに付ける、手元の実行経路をすべて `-race` なしにして `-race` 付きの全体の実行を明示して走らせるターゲットを設ける、の 3 つである。設けるターゲットについては、手順の義務にするか（`/runplan` が PR を開く前に毎回走らせる）、時間の判定（`make test-parse-norace`）も走らせるか、既存の `make test-ci` を使うかが選択肢になった。
3.  **パーサの時間の期限を判定する実行：** `make test` の本体と pre-commit のフックを `-race` なしにすると、`-race` なしのビルドで常に判定するパーサの時間の期限が、ほかのパッケージと並行して走る実行の中で判定されることになる。選択肢は、それを受け入れる、期限の判定も線形時間のテストの時間比と同じく環境変数が判定を求めるときだけにする、の 2 つである。

## 決定

`make deadcode` の解析範囲と実行場所、通常のテスト実行経路のフラグの統一と `-race` の置き場所（CI のテストのジョブと `make test-race`）、および時間の判定を `-race` なしの単独の実行で行う規則を次のとおり定める。

- **解析の起点と失敗条件:** `make deadcode` は、モジュール全体と、`test`・`integration` のタグのテストを起点に、到達できない関数を報告し、出力があれば失敗する。どの `main` パッケージから届く関数も、どのテストから届く関数も到達できると数え、本当に到達できない関数をノイズに紛れさせないためである。失敗させるのは、報告の有無を終了コードで示し、タスクの完了の条件に使えるようにするためである（[0047 要件定義書](../../tasks/0047_deadcode_scope/01_requirements.md)「issue #361 で決めたこと」「要件定義の際に決めたこと（2026-10-28）」）。合否は終了コードと出力の有無だけで決め、出力の中身を読まない。解析の範囲と失敗の条件は、[CLAUDE.md](../../../CLAUDE.md) の「Code Quality」の `make deadcode` の項に従う。
- **`make deadcode` の実行場所:** `make deadcode` は手元で実行するターゲットで、CI では実行しない。CI で実行するには、CI の環境に `deadcode` コマンドを入れる手順とその版の固定が要り、issue がそれを求めていなかったためである（0047 要件定義書「要件定義の際に決めたこと（2026-10-28）」）。
- **通常テスト実行経路のフラグの統一:** pre-commit の `go-test` フックは `make test` の 1 つ目の `go test` コマンドと同じフラグで実行する。製品側と開発側それぞれの手元用の make のターゲットも、同じフラグで走らせる（[0140 要件定義書](../../tasks/0140_dev_tool_test_split/01_requirements.md) AC-31）。`make test` と pre-commit の間でビルドキャッシュとテスト結果キャッシュを共有するためである（[0135 要件定義書](../../tasks/0135_unify_test_race/01_requirements.md)「要件定義の際に決めたこと（2026-11-29）」）。これらの手元の実行経路は `-race` を付けず、CI の製品側と開発側のテストのジョブ（[ADR-0057](0057-product-dev-test-split.md)）は `-race` を付ける（決定 2）。設定の正本は [Makefile](../../../Makefile)・[.pre-commit-config.yaml](../../../.pre-commit-config.yaml)・[.github/workflows/ci.yml](../../../.github/workflows/ci.yml) に置き、説明は [CLAUDE.md](../../../CLAUDE.md) の「Test Commands」と「Development Notes」に置く。
- **pre-commit の `go-test` フックの `PATH`:** pre-commit の `go-test` フックは、`go test` を `tools/without-git-exec-path.sh` 経由で走らせ、git がフックのために `PATH` の先頭に加えた `git --exec-path` の項目を外す。Go のテスト結果キャッシュはテストが読んだ環境変数の値を鍵に含め、コマンドを探すテストは `PATH` を読むので、フラグをそろえても `PATH` が違えば、そのパッケージは `make test` の直後でも走り直すためである。外すのは、先頭の項目が `git --exec-path` の出力と一致するときのその 1 項目だけで、git が加えたものを戻すだけにとどめる。スクリプトの説明は [tools_guide.md](../guides/tools_guide.md) にある。
- **文書ガードの `-race`:** 手元で文書ガードを走らせる `make doc-guard` は、`make test` の 1 つ目の `go test` コマンドと同じフラグで走らせる。直前の `make test` のビルドキャッシュとテスト結果キャッシュを使えるようにするためである。`-race` は付けない（決定 2）。同じシェルから走らせた pre-commit の `go-test` フックの後でも、ビルドキャッシュとテスト結果キャッシュを使える（[0139 要件定義書](../../tasks/0139_doc_guard_make_target/01_requirements.md)「要件定義の際に決めたこと（2026-11-30）」）。CI の `doc-guard` ジョブが走らせる `make doc-guard-ci` も、`-race` なしで走らせる。文書のみの変更を含む全 PR で走る軽量チェックであり、`-race` ビルドの費用を負わせないためである（[0135 要件定義書](../../tasks/0135_unify_test_race/01_requirements.md)「要件定義の際に決めたこと（2026-11-29）」）。仕様は [Makefile](../../../Makefile) の `doc-guard` と `doc-guard-ci` にある。
- **パーサの時間の期限:** パーサの時間の期限は、`-race` なしのビルドだけで確かめる。`make test` は、1 つ目の `go test` の後に `make test-parse-norace` を実行し、そこで時間を確かめる（どの実行が判定するかは決定 3 による）。CI の製品側のテストのジョブも別の手順として同じターゲットを実行する（[.github/workflows/ci.yml](../../../.github/workflows/ci.yml)）。期限が守るのは本番の解析（拡張の記事生成モジュールと CLI）で、本番は `-race` なしでビルドされ、`-race` 付きのビルドの時間は本番のパーサの性能を表さないためである（[0039 要件定義書](../../tasks/0039_large_input_test_timeout/01_requirements.md)「要件定義の際に決めたこと（2026-10-23）」）。`make test` と `make test-parse-norace` の振る舞いは、[CLAUDE.md](../../../CLAUDE.md) の「Test Commands」の `make test` と `make test-parse-norace` の項に従う。
- **線形時間のテストの時間比:** 線形時間のテストの時間比は、`make test-parse-norace` の実行だけで判定する。判定は、`-race` なしのビルドで、テストの環境変数が判定を求めるときだけ行い、その環境変数はこのターゲットだけが設定する。ターゲットは、時間を確かめる 2 つのテストを、ほかのテストと並行に走らせずに 1 つずつ走らせる。全体の実行（`-race` 付きと `-race` なし）では、同時に走るほかのパッケージとの CPU の競合で時間比がぶれ、テストの並列化を進めるほど競合が強まるためである。ビルドタグだけで切り替えると、`-race` なしの全体の実行（`go test ./...` や `make coverage-compare`）で判定し続けてしまう（[0133 要件定義書](../../tasks/0133_linear_time_test_norace/01_requirements.md)「要件定義の際に決めたこと（2026-11-28）」）。環境変数の名前と値、ターゲットのレシピは、[0133 設計書](../../tasks/0133_linear_time_test_norace/02_architecture.md)「設計の際に決めたこと（2026-11-28）」に定める。
- **`-race` 付きのビルドでの確認の継続:** `-race` 付きのビルドでも、時間以外は確かめ続ける。パーサのテストは、どちらのビルドでも、解析の成功、セグメントの数、メモリの確保量の上限を確かめる。ビルドごとに違う値は、ビルドタグ `race` と `!race` のテストのファイルに置く。手元の計測ではメモリの確保量が単独の実行と並行の実行で 1% 未満しか違わず、0015 が確かめようとした性質（メモリの確保量が入力の長さに比例すること）を、時間の上限を持たずに確かめ続けられるためである（0039 要件定義書「要件定義の際に決めたこと（2026-10-23）」）。
- **時間比を判定しないときの線形時間テスト:** 線形時間のテストは、時間比を判定しないときも、無害化が成功することと出力の契約を確かめる。`-race` 付きのビルドと、環境変数のない `-race` なしの実行でも、意味のある確認を残すためである（[0133 要件定義書](../../tasks/0133_linear_time_test_norace/01_requirements.md)「要件定義の際に決めたこと（2026-11-28）」）。
- **`-race` 付きのビルドの入力の大きさ:** `-race` 付きのビルドでは、4 MiB より小さい入力で確かめる。4 MiB の入力での確認は `-race` なしのビルドだけが行う。入力の大きさは、確保量が入力の長さの 2 乗に比例するように解析を壊したとき、4 MiB の入力と同じく確保量の上限を超えて失敗する大きさにする。実際に解析を壊して、失敗することを確かめる（[0129 要件定義書](../../tasks/0129_race_test_speedup/01_requirements.md) の AC-03）。`-race` 付きのビルドの時間は本番の性能を表さない。また、4 MiB の入力での確保量は `-race` なしのビルドがより厳しい上限で確かめ続けるので、`-race` 付きのビルドで 4 MiB の入力を解析しても、その時間に見合う確認は得られないためである（[0129 要件定義書](../../tasks/0129_race_test_speedup/01_requirements.md)「要件定義の際に決めたこと（2026-11-26）」）。

### 1. テストの実行経路のフラグに `-v` を付けない（論点 1）

-   **選んだもの：** `make test` の 1 つ目の `go test` と、それと同じフラグで走らせる実行経路（pre-commit の `go-test` フック、`make doc-guard`、製品側と開発側の手元用のターゲット）から `-v` を外す。`-race` の有無は決定 2 による。`make test-parse-norace` と `make readme-sync-check` は `-v` を残す。フラグの正本は [Makefile](../../../Makefile) と [.pre-commit-config.yaml](../../../.pre-commit-config.yaml) にある。
-   **理由：** 次の 3 つである（[0155 要件定義書](../../tasks/0155_build_check_failure_log/01_requirements.md)「issue #1356 で決めたこと」「要件定義の際に決めたこと（2026-12-07）」）。
    -   `-v` がなければ、通ったパッケージの出力は 1 パッケージ 1 行に収まる。出力の中身を解析しなくても、失敗したパッケージが 1 つなら、それより後ろの出力（通ったパッケージの行と標準エラー出力）が末尾に収まる限り、`fixprguard finish` が返す末尾にそのパッケージの行が残る。そのパッケージの出力もあわせて末尾に収まる限り、失敗したテストの行も残る。
    -   すべての実行経路から同時に外すので、フラグは一致したままであり、ビルドキャッシュとテスト結果キャッシュの共有は変わらない。
    -   `make test-parse-norace` と `make readme-sync-check` は、`-run` で 1〜2 個のテストだけを走らせるので出力が小さく、`make test` の 1 つ目の `go test` とキャッシュを共有する対象でもない。`make readme-sync-check` は、`-v` の出す行でテストが走ったことを確かめている。
-   **食い違い：** 今の [Makefile](../../../Makefile)・[.pre-commit-config.yaml](../../../.pre-commit-config.yaml)・[CLAUDE.md](../../../CLAUDE.md)・`internal/devguard`（pre-commit のフックとフラグの一致を確かめるテストの期待値）は、まだ `-v` を付けている。この決定と上の「通常テスト実行経路のフラグの統一」「文書ガードの `-race`」の項、「結果」の `-v` の項に合わせるのは [#1356](https://github.com/isseis/yt2column/issues/1356) である。

### 2. 手元のテストの実行経路を `-race` なしにし、データ競合の検出を CI と `make test-race` に置く（論点 2）

-   **選んだもの：** 次の 3 つである。フラグの正本は [Makefile](../../../Makefile) と [.pre-commit-config.yaml](../../../.pre-commit-config.yaml) に、説明は [CLAUDE.md](../../../CLAUDE.md) の「Test Commands」にある。
    -   **手元の実行経路：** `make test` の 1 つ目の `go test` と、それと同じフラグで走らせる実行経路（pre-commit の `go-test` フック、`make doc-guard`、製品側と開発側の手元用のターゲット）から `-race` を外す。フラグが同じという関係は保つ。`make test-parse-norace` は今のまま `make test` の後段で走らせる。
    -   **CI：** CI の製品側と開発側のテストのジョブ（`make test-product-ci`・`make test-dev-ci`）と、それをモジュール全体で走らせる `make test-ci` は `-race` を付けたまま残す。
    -   **`make test-race`：** `-race` 付きの全体の実行を明示して走らせるターゲット `make test-race` を設ける。`make test` の 1 つ目の `go test` のフラグに `-race` を足して `./...` を走らせ、`make test-parse-norace` は走らせない。走らせるのは手順の義務ではなく、並行処理を変えたときなどに開発者が判断して走らせる。
-   **理由：** 次の 5 つである（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md)「issue #1363 で決めたこと」「要件定義の際に決めたこと（2026-12-08）」）。
    -   手元の 1 回あたりのメモリと CPU を減らし、複数の worktree で並行して開発してもマシンのメモリが足りなくならないようにする。
    -   CI のテストのジョブが `-race` 付きで走るので、テストのジョブを走らせる PR は、マージの前に `-race` 付きの実行を経る。ただし、検出できるのは実行の中で実際に起きた競合に限られる。
    -   手元の実行経路のフラグが同じままなので、`make test` と pre-commit の `go-test` フックの間のキャッシュの共有は変わらない。
    -   時間比の判定は、判定を求める環境変数を付け、ほかのテストと並行させずに走らせる `make test-parse-norace` でしかできない。時間の判定は `make test` が後段で走らせる `make test-parse-norace` が行うので、`make test-race` で繰り返す必要はない。
    -   `make test-race` は `make test` のフラグに `-race` を足すだけなので、続けて走らせるときにテスト結果キャッシュを使える。
-   **食い違い：** 今の [Makefile](../../../Makefile)・[.pre-commit-config.yaml](../../../.pre-commit-config.yaml)・[CLAUDE.md](../../../CLAUDE.md)・`internal/devguard`（フラグの関係を確かめるテストの期待値）は、まだ手元の実行経路に `-race` を付けており、`make test-race` もない。この決定と上の「通常テスト実行経路のフラグの統一」「文書ガードの `-race`」「パーサの時間の期限」の項、「結果」の `-race` の項に合わせるのは [#1363](https://github.com/isseis/yt2column/issues/1363) である。

### 3. パーサの時間の期限も、判定を求められたときだけ判定する（論点 3）

-   **選んだもの：** パーサの時間の期限の判定を、線形時間のテストの時間比と同じく、環境変数 `YT2COLUMN_TEST_TIMING` が判定を求める `-race` なしのビルドでだけ行う。その環境変数は `make test-parse-norace` だけが設定する。期限を判定しない実行でも、解析の成功、セグメントの数、メモリの確保量の上限は確かめる。
-   **理由：** `make test` の本体と pre-commit のフックが `-race` なしになると、期限をほかのパッケージと並行に走る中で判定することになる。メモリが足りずスワップしているマシンでは、期限を超えてコミットが止まりうる。時間の判定を、単独で走らせる `make test-parse-norace` に集める（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md)「要件定義の際に決めたこと（2026-12-08）」）。
-   **食い違い：** 今のパーサのテスト（`internal/transcript`）は、`-race` なしのビルドで常に期限を判定している。上の「パーサの時間の期限」の項と「結果」の期限の項、この決定に合わせるのは [#1363](https://github.com/isseis/yt2column/issues/1363) である。

## 採らなかった案

`make deadcode` の解析範囲・実行場所、`-race` の置き場所、および時間の判定の扱いについて、次の案は採らなかった。

- **CLI の `main` パッケージ限定の `make deadcode`:** 解析の起点を `./cmd/yt2column` とそのテストに限ると、ほかの `main` パッケージかほかのパッケージのテストから届く関数まで報告し、本当の候補を数百件の報告から探すことになる（[0047 要件定義書](../../tasks/0047_deadcode_scope/01_requirements.md) §1）。
- **`-test` を外した `make deadcode`:** テストを解析の起点に含めないと、`test` のタグの付いたテストヘルパーが到達できないと数えられ、422 件の報告が出た。タグも外すと、意図した足場とテストが使う公開関数の 44 件が報告された（[0047 要件定義書](../../tasks/0047_deadcode_scope/01_requirements.md)「要件定義の際に決めたこと（2026-10-28）」）。
- **報告があっても終了コード 0 の `make deadcode`:** 報告の有無が終了コードに現れないので、完了の条件に使えない（[0047 要件定義書](../../tasks/0047_deadcode_scope/01_requirements.md) §1・「要件定義の際に決めたこと（2026-10-28）」）。
- **CI での `make deadcode` 実行:** CI の環境に `deadcode` コマンドを入れる手順と、その版の固定が要る。issue はそれを求めていない（[0047 要件定義書](../../tasks/0047_deadcode_scope/01_requirements.md)「要件定義の際に決めたこと（2026-10-28）」）。
- **`make test` 内のリポジトリ自身への `make deadcode` テスト:** 検査が働くのは `deadcode` コマンドのある手元だけで、`deadcode` コマンドのない CI との差が大きくなる（[0047 設計書](../../tasks/0047_deadcode_scope/02_architecture.md)「1.2. 設計の際に決めたこと（2026-10-28）」）。
- **`make test` を `-race` 付きのまま、pre-commit だけを `-race` なしにする案:** ビルドキャッシュとテスト結果キャッシュの二重化が残り、コミット前にデータ競合を検出できない。実測で `-race` の実時間増は平均 +10.8% に収まった（[0135 要件定義書](../../tasks/0135_unify_test_race/01_requirements.md)「要件定義の際に決めたこと（2026-11-29）」）。この案を退けた理由のうち、コミット前にデータ競合を検出できないという点は 0135 のときのものである。0156 はメモリを減らすためにこの点を受け入れ、pre-commit と `make test` をあわせて `-race` なしにした（決定 2）。キャッシュの二重化という理由は、今も成り立つ。
- **`make test` を `-v` のままにし、pre-commit だけを `-race` 付き・`-v` なしで実行する案:** Go のテスト結果キャッシュは `-v` を鍵に含めるため、フラグがそろわず、`make test`（`-v` あり）の直後でもキャッシュヒット 0/65 件となり全パッケージが再実行された（[0135 要件定義書](../../tasks/0135_unify_test_race/01_requirements.md) §1）。
- **フックでの `PATH` の固定値への置き換え:** `make test` とフックの両方で `PATH` を決まった値にすれば、シェルが違ってもキャッシュを共有できる。しかし、テストが探すコマンド（git・make・bash 4 以降・jq など）の置き場所は開発者の環境ごとに違い、リポジトリが固定値を持てない。
- **シェルごとに変わる `PATH` の項目（fnm の `fnm_multishells` など）の除去:** 特定の道具の項目の形をリポジトリが読むことになり、開発者の環境に依存する。シェルが違うときのキャッシュの共有は、開発者の環境の設定で解く。
- **CI の `doc-guard` ジョブへの `-race` 追加:** 文書のみの PR でも `-race` 付きビルドが走り、CI の実行時間とビルド費用が増える（[0135 要件定義書](../../tasks/0135_unify_test_race/01_requirements.md)「要件定義の際に決めたこと（2026-11-29）」）。
- **`-race` 付きの `make test` での時間期限の確認:** 0015 の決定である。0015 の予算が守るのは本番のサーバの解析で、本番は `-race` なしでビルドされる。`-race` 付きのビルドでは、データ競合の検出器の負担のため、解析が手元の計測で `-race` なしの約 23〜31 倍かかり、本番のパーサの性能を表さない（[0039 要件定義書](../../tasks/0039_large_input_test_timeout/01_requirements.md)「要件定義の際に決めたこと（2026-10-23）」）。
- **原因未調査での時間上限の変更:** 原因が分からないまま上限だけを変えると、本当の劣化を見逃すおそれがある（[0039 要件定義書](../../tasks/0039_large_input_test_timeout/01_requirements.md)「issue #463 で決めたこと」）。
- **`-race` 付きのビルドでの 4 MiB 入力の維持:** このテストが、`-race` 付きの実行で最も時間のかかるテストの 1 つであり続ける（[0129 要件定義書](../../tasks/0129_race_test_speedup/01_requirements.md)「要件定義の際に決めたこと（2026-11-26）」）。
- **`-race` 付きのビルドからの大きな入力テストの除外:** `-race` 付きのビルドが、解析の成功・セグメントの数・確保量を確かめなくなり、「`-race` 付きのビルドでも、時間以外は確かめ続ける」に反する（[0129 要件定義書](../../tasks/0129_race_test_speedup/01_requirements.md)「要件定義の際に決めたこと（2026-11-26）」）。
- **4 MiB 入力の別テスト関数への分離:** 7 つの入力を作る処理と解析を、2 つのテストで二重に持つことになる（[0129 要件定義書](../../tasks/0129_race_test_speedup/01_requirements.md)「要件定義の際に決めたこと（2026-11-26）」）。
- **パーサの改善:** CI で上限を超えた原因は `-race` 付きのビルドの時間で、本番の解析の時間ではない。改善しても本番の時間はほとんど変わらず、受理と拒否の規則を保つことを新たに保証する負担が加わる（[0039 調査の記録](../../tasks/0039_large_input_test_timeout/04_investigation.md) §7.2）。
- **CI の `doc-guard` ジョブへの `-race` なし確認の追加:** `doc-guard` は文書だけの PR でも走り、`Test` ジョブとは走る条件が違う（[0039 設計書](../../tasks/0039_large_input_test_timeout/02_architecture.md)「1.2. 設計の際に決めたこと（2026-10-23）」）。
- **`test-parse-norace` の `make test` 前提条件（prerequisite）化:** `make -j` では `-race` 付きの実行と並行に走り、時間の確認がその負荷を受ける（[0039 設計書](../../tasks/0039_large_input_test_timeout/02_architecture.md) §3.2）。0156 で `make test` の 1 つ目の `go test` は `-race` なしになったが（決定 2）、`make -j` で並行に走る実行の負荷を時間の確認が受けることは変わらない。
- **線形時間テストのビルドタグのみでの切り替え:** `-race` なしの全体の実行で、ほかのパッケージと並行に走る中で時間比を判定し続け、そこで失敗しうる。`make coverage-compare` はその失敗で止まる（[0133 要件定義書](../../tasks/0133_linear_time_test_norace/01_requirements.md)「要件定義の際に決めたこと（2026-11-28）」）。
- **線形時間テストの `-race` ビルドでの成功のみの確認:** 時間以外の確認が成功だけになり、同じファイルにある出力の契約の確認を長い入力に当てられるのに当てない（[0133 要件定義書](../../tasks/0133_linear_time_test_norace/01_requirements.md)「要件定義の際に決めたこと（2026-11-28）」）。
- **`test-parse-norace` の汎用名への改名:** `CLAUDE.md`、この ADR、ガードのテスト、CI の手順の名前をまとめて変えることになる（[0133 要件定義書](../../tasks/0133_linear_time_test_norace/01_requirements.md)「要件定義の際に決めたこと（2026-11-28）」）。
- **時間確認の別テスト関数への分離:** 7 つの入力を作る処理と解析を、2 つのテストで重複させる（[0039 設計書](../../tasks/0039_large_input_test_timeout/02_architecture.md)「1.2. 設計の際に決めたこと（2026-10-23）」）。

### テストの実行経路のフラグの `-v`（決定 1）

-   **`-v` を付けたままの統一。** 0135 の決定である。`fixprguard finish` が返す出力の末尾を、パッケージの並びで失敗したパッケージより後ろにあるパッケージの、通ったテストのログが埋め、失敗したテストとパッケージの行を押し出す（[0155 要件定義書](../../tasks/0155_build_check_failure_log/01_requirements.md) §1）。
-   **出力からの失敗箇所の抽出。** `--- FAIL:` などの行を出力から取り出すと、信頼できない出力の中身で振る舞いを選ぶことになる。そのため、`CLAUDE.md` の「Declare, don't infer」に新しい例外の項が必要になる。テストの中で実行されたコードは偽の失敗の行も出力できるうえ、Go の出力の形式の変更に合わせる保守も続く（[0155 要件定義書](../../tasks/0155_build_check_failure_log/01_requirements.md)「issue #1356 で決めたこと」）。
-   **`finish` だけを `-v` なしの別のターゲットで走らせる。** `finish` の `git commit` が pre-commit の `go-test` フックを走らせる。フラグが違うとキャッシュが効かず、`-race` 付きの全テストをコミットのたびにやり直すことになる（[0155 要件定義書](../../tasks/0155_build_check_failure_log/01_requirements.md)「issue #1356 で決めたこと」）。0156 でフックは `-race` なしになったが、フラグが違えば `make test` のテスト結果キャッシュを使えず、`make test` で走らせたテストをフックがやり直すことは変わらない（決定 2）。

### 手元のテストの実行経路の `-race`（決定 2）

-   **手元の実行経路を `-race` 付きのまま残す案。** 0135 の決定である。`-race` 付きの実行は 1 プロセスのメモリを大きく増やし、複数の worktree のテストが重なると物理メモリを超える。18 GiB の macOS で、スワップを 12 GiB 中 11.4 GiB 使う状態が観測された（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md) §1）。
-   **`-race` をコミットの前と CI だけに付ける案。** エージェントはフェーズごと、指摘の修正ごとにコミットするので、`-race` 付きの実行の回数はあまり減らず、メモリが最も膨らむ時点が確認のテストからコミットに移るだけである。テスト結果キャッシュはフラグごとに分かれるので、変わったパッケージとそれに依存するパッケージを、コミットのたびに `-race` なしと `-race` 付きの両方で回すことになり、合計の仕事量はむしろ増える（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md)「issue #1363 で決めたこと」）。
-   **`make test-race` を `/runplan` が PR を開く前に毎回走らせる案。** メモリの最も膨らむ時点が PR を開く時点に移るだけで、CI と重複し、コマンドの定義の変更も増える（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md)「要件定義の際に決めたこと（2026-12-08）」）。
-   **`make test-race` で `make test-parse-norace` も走らせる案。** 時間の判定は `make test` が後段で走らせる `make test-parse-norace` が行うので、`-race` 付きの実行で繰り返す必要がない（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md)「要件定義の際に決めたこと（2026-12-08）」）。
-   **新しいターゲットを設けず、`make test-ci` を使う案。** `make test-ci` は `-count=1` でテスト結果キャッシュを使わず、カバレッジのファイルも書く（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md)「要件定義の際に決めたこと（2026-12-08）」）。
-   **`make test` の後段から `make test-parse-norace` を外す案。** 決定 3 により、パーサの時間の期限も線形時間のテストの時間比も `make test-parse-norace` でだけ判定するので、外すと手元ではどちらも判定しなくなる（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md)「要件定義の際に決めたこと（2026-12-08）」）。

### パーサの時間の期限を判定する実行（決定 3）

-   **並行の実行での判定を受け入れる案。** メモリが足りずスワップしているマシンで、pre-commit のフックが期限を超えて失敗し、コミットが止まりうる。4 MiB の入力の解析で時間を比べる実行も、`make test` 1 回につき 2 回になる（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md)「要件定義の際に決めたこと（2026-12-08）」）。

## 結果

この決定により、テスト実行と静的確認の運用は次の制約とコストを負う。

- `make deadcode` は、どの `main` パッケージからもどのテストからも届かない関数だけを報告する。新しい `main` パッケージやパッケージを加えても、ターゲットを変えずに解析の範囲に入る。
- テストだけが呼ぶ本番のコードは報告されない。後の PR が呼ぶ予定の足場は、テストから届くようにするか、使う PR まで加えない。
- `make deadcode` は CI で実行されないので、手元で実行しなければ検査は働かない。`deadcode` コマンドの版は固定していない。解析の範囲を確かめるテストは、`deadcode` コマンドがないとスキップされ、CI ではスキップされる。
- `make test` と pre-commit の `go-test` フックの間でビルドキャッシュは全パッケージで共有される。テスト結果キャッシュは、フックが git の加えた `PATH` の先頭の項目を外すので、`make test` と同じシェルから `git commit` を実行すれば全パッケージで共有される。手元の計測では、`make test` の直後にフックと同じ `PATH` で走らせた `go test` は 65 パッケージすべてがキャッシュに当たり、約 4 秒で終わった（外さないときは 43/65 件、129.95 秒）。シェルごとに `PATH` の項目を作る道具を使っていると、別のシェルで走らせた `make test` のキャッシュは使えず、`PATH` を参照するパッケージ（`cmd/yt2column`・`internal/fixprguard`・`internal/mergepr` 等）は再実行される。外した後の `PATH` で本物の git が macOS の xcrun スタブより前にないと、フックの中でも `TestGitIsNotXcrunStub` が失敗する。`Makefile` の `test` と `.pre-commit-config.yaml` の `go-test`（`tools/without-git-exec-path.sh` 経由）の完全一致、および `make test-ci` が `-tags test`・`-race`・`-count=1`・`./...` を持つことは、`internal/devguard` のガードテストが確かめる（[0135 要件定義書](../../tasks/0135_unify_test_race/01_requirements.md) F-002）。
- データ競合に気付く時点は、手元の確認から PR の CI に移る。手元で検出するには `make test-race` を明示して走らせる。`make test-race` は `make test` とフラグが違うので `make test` のキャッシュを使わない。初めての `make test-race` は `-race` 付きのビルドとテストを全パッケージでやり直し、続けて走らせるときは変わったパッケージだけをやり直す。キャッシュなしで実行すると `-race` の計装により CPU 時間が約 50% 増える。
- `-race` と `!race` のビルドタグで分けたテストのファイルは、`make test` の本体と `make test-parse-norace`（手元と CI のどちらでも）では `!race` の側が、CI のテストのジョブと `make test-race` では `race` の側が走る。
- `-race` 付きのビルドと、時間の判定を求めない `-race` なしの実行（`make test` の本体、pre-commit のフック）では解析の時間を比べないので、解析が止まらないときは `go test` のパッケージのタイムアウトで失敗する。時間の劣化は `-race` なしの確認で見つける。
- `-race` 付きのビルドは 4 MiB の入力を解析しないので、4 MiB の入力でだけ現れる問題は `-race` なしの確認だけが見つける。データ競合の検出器は、4 MiB の入力の解析を一度も調べない。
- `make test-parse-norace` が担う時間の確認（パーサの期限と線形時間の時間比）は、`-run` で絞り、`-p 1` で 2 つのパッケージのテストを 1 つずつ走らせる 1 回の `go test` だけで行われる。テストの名前、`-race` の有無、`-count=1`、`-p 1`、渡すパッケージ、判定を求める環境変数の設定、`make test` と CI からの呼び出しが変わると、確認が黙って行われなくなるか、ほかのパッケージのテストと並行に走る。これを `internal/transcript` と `internal/publisher` のレシピのガードのテストが確かめる（[0133 設計書](../../tasks/0133_linear_time_test_norace/02_architecture.md)「設計の際に決めたこと（2026-11-28）」）。
- 期限は 7 つの入力に共通の 1 つの値で、入力の長さの 2 乗に比例するような桁の違う劣化だけを見つける。手元で `make test` をほかの重い処理と同時に実行すると、パーサの期限と線形時間の時間比の判定は、どちらもその負荷を受けうる。
- 表示用の Markdown の無害化が入力の長さの 2 乗に比例する時間に劣化しても、全体の実行では見つからない。`make test-parse-norace` の実行だけが見つける。
- パーサの期限も線形時間の時間比も、`make test-parse-norace` の実行だけで判定する（決定 3）。`-race` なしの全体の実行（`make test` の本体、pre-commit のフック、`make coverage-compare`）は、どちらも判定しない。
- 期限はネイティブのビルドで確かめる。拡張の記事生成モジュールでの解析の時間は測っていない。WASM の解析はネイティブより遅くなりうるが、桁の違う劣化を見つけるという期限の目的は変わらない。
- 手元の `make test` とそれにそろえる実行経路は、通ったテストの `t.Log` とスキップの表示を出さない。それを見るときは、`go test` に `-v` を付けて直接走らせる。失敗したテストの出力は、`-v` がなくても出る。

## 経緯

- 2026-10-14 コピーした字幕のパーサに 4 MiB の入力の時間の上限を設け、`-race` 付きの `make test` の実行で満たすことにした。上限は 5 秒とし、実装の際に、`-race` 付きの実測が約 3 秒だったので 15 秒に改めた（[0015 設計書](../../tasks/0015_copied_transcript_source/02_architecture.md) §7.3「時間」）
- 2026-10-23 時間の上限を `-race` なしのビルドだけで確かめ、CI でも実行することにした。`-race` 付きのビルドでは、解析の成功・セグメントの数・メモリの確保量だけを確かめ続ける。0015 の決定を改めた（[0039 要件定義書](../../tasks/0039_large_input_test_timeout/01_requirements.md)「要件定義の際に決めたこと（2026-10-23）」）
- 2026-10-23 `-race` なしの確認を、新しいターゲット `test-parse-norace` として `make test` のレシピと CI の `Test` ジョブの別の手順から実行し、時間を確かめるかどうかをビルドタグのファイルの定数で定めることにした（[0039 設計書](../../tasks/0039_large_input_test_timeout/02_architecture.md)「1.2. 設計の際に決めたこと（2026-10-23）」）
- 2026-10-28 `make deadcode` の解析の起点をモジュール全体にし、`-test` を残し、`test` と `integration` のタグで解析することにした。報告か想定外の出力が 1 件でもあれば失敗させる。CI への組み込みはしない（[0047 要件定義書](../../tasks/0047_deadcode_scope/01_requirements.md)「要件定義の際に決めたこと（2026-10-28）」）
- 2026-11-12 パーサの時間の予算が守る解析を、localhost サーバのリクエストの中の解析から、拡張の記事生成モジュールと CLI の解析に改めた（[0090 設計書](../../tasks/0090_extension_only_architecture/02_architecture.md)）
- 2026-11-26 `-race` 付きのビルドでは、4 MiB より小さく、2 乗の確保を見分けられる大きさの入力で確かめ、4 MiB の入力での確認を `-race` なしのビルドだけに残すことにした（[0129 要件定義書](../../tasks/0129_race_test_speedup/01_requirements.md)「要件定義の際に決めたこと（2026-11-26）」）
- 2026-11-28 線形時間のテストの時間比の判定を全体の実行から外し、`make test-parse-norace` の中で、テストの環境変数が判定を求めるときだけ行うことにした。ターゲットは `-p 1` で、時間を確かめる 2 つのテストを 1 つずつ走らせる。判定しないときは、無害化の成功と出力の契約を確かめる（[0133 要件定義書](../../tasks/0133_linear_time_test_norace/01_requirements.md)「要件定義の際に決めたこと（2026-11-28）」、[0133 設計書](../../tasks/0133_linear_time_test_norace/02_architecture.md)「設計の際に決めたこと（2026-11-28）」）
- 2026-11-29 `make test`・pre-commit の `go-test` フック・CI の `Test` ジョブを `-race` 付きにそろえ、pre-commit の `go-test` フックを `make test` と同じ `-tags test -race -v ./...` にすることにした。CI の `doc-guard` ジョブは対象外とし `-race` なしのまま残す（[0135 要件定義書](../../tasks/0135_unify_test_race/01_requirements.md)「要件定義の際に決めたこと（2026-11-29）」）
- 2026-11-30 文書ガードを make のターゲットにし、手元の `make doc-guard` を `make test` と同じ `-tags test -race -v` で、CI の `make doc-guard-ci` を `-race` なしで走らせることにした（[0139 要件定義書](../../tasks/0139_doc_guard_make_target/01_requirements.md)「要件定義の際に決めたこと（2026-11-30）」）
- 2026-11-30 CI の `Test` ジョブを製品側と開発側の 2 つのテストのジョブに分け、どちらも `-race` 付きにし、製品側と開発側それぞれの手元用のターゲットを `make test` と同じフラグで走らせることにした（[0140 要件定義書](../../tasks/0140_dev_tool_test_split/01_requirements.md)「要件定義の際に決めたこと（2026-11-30）」）
- 2026-12-01 pre-commit の `go-test` フックは、git がフックのために `PATH` の先頭に加えた `git --exec-path` の項目を外して `go test` を走らせることにした。`make test` と同じシェルから走らせたフックが、`PATH` を読むパッケージのテスト結果キャッシュも使えるようにするためである（[PR #1253](https://github.com/isseis/yt2column/pull/1253)）
- 2026-12-07 `make test` の 1 つ目の `go test`・pre-commit の `go-test` フック・`make doc-guard`・製品側と開発側の手元用のターゲットのフラグから `-v` を外し、`-tags test -race` にそろえることにした。`fixprguard finish` が返す出力の末尾に、失敗したテストとパッケージの行を残すためである（[0155 要件定義書](../../tasks/0155_build_check_failure_log/01_requirements.md)「要件定義の際に決めたこと（2026-12-07）」）
- 2026-12-08 `make test` の 1 つ目の `go test`・pre-commit の `go-test` フック・`make doc-guard`・製品側と開発側の手元用のターゲットから `-race` を外し、CI のテストのジョブと `make test-ci` だけを `-race` 付きに残すことにした。`-race` 付きの全体の実行は、新しいターゲット `make test-race` で明示して走らせる。パーサの時間の期限の判定は、線形時間のテストの時間比と同じく `make test-parse-norace` の実行だけで行うことにした。手元のテストのメモリを減らし、並行の実行で時間を判定しないためである（[0156 要件定義書](../../tasks/0156_local_test_without_race/01_requirements.md)「issue #1363 で決めたこと」「要件定義の際に決めたこと（2026-12-08）」）
