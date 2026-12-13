# 要件定義書：ローカルのテストを既定で `-race` なしにし、fixprguard のテストのメモリを減らす

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `full` |
| Created | 2026-12-08 |
| Review date | 2026-12-09 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、手元で走らせる Go のテストを既定で `-race` なしにすること、`-race` 付きの全体の実行を明示して走らせるターゲットを設けること、`internal/fixprguard` のテストのメモリ使用量を調べて減らすこと、そしてその効果を測ることについての要件を定義する。

**背景:**

複数の worktree で並行して開発していると、マシンのメモリが足りなくなる。issue #1363 は、2026-12-08 に 18 GiB・12 コアの macOS で観測した次の状態を報告している。

- **メモリの状況:** スワップは 12 GiB 中 11.4 GiB を使っていた。圧縮されたページは約 39 GiB 分あり、6.5 GiB に詰め込まれていた。
- **その時に走っていたもの:** 3 つの worktree で同時に `go test` が走っていた。2 つは `go test -tags test -race -v ./...` で、1 つは 1 パッケージのテストである。
- **テストのメモリ:** `fixprguard.test` 1 つが 1.6 GiB、もう 1 つが 750 MiB を使っていた。`-race` 付きの実行が 2〜3 本重なると、それだけで物理メモリを超える。
- **常に載っている分:** ブラウザ、エディタ、エージェントのセッション、worktree ごとの `gopls` が合わせて 10 GiB 前後を使い、テストに回せる余裕は数 GiB しかない。

今は、手元で全体を走らせる次の実行経路が `-race` 付きである。`make test-parse-norace`・`make readme-sync-check`・`make coverage-compare` は手元の実行でも `-race` を付けない。

| 実行経路 | 今のコマンド | 出典 |
|---|---|---|
| `make test` の 1 つ目の `go test` | `go test -tags test -race ./...`。その後に `make test-parse-norace` を走らせる | `Makefile:96-97` |
| pre-commit の `go-test` フック | `tools/without-git-exec-path.sh go test -tags test -race ./...` | `.pre-commit-config.yaml:12` |
| `make doc-guard` | `make test` の 1 つ目の `go test` と同じフラグで `DOC_GUARD_PKGS` を走らせる | `Makefile:188` |
| `make test-product`・`make test-dev` | `make test` の 1 つ目の `go test` と同じフラグで、それぞれの側のパッケージを走らせる | `Makefile:131`・`Makefile:135` |

CI と、CI と同じ形の実行経路は次のとおりである。

| 実行経路 | 今のコマンド | 出典 |
|---|---|---|
| CI の製品側・開発側のテストのジョブ | `make test-product-ci`・`make test-dev-ci`（`-tags test -race -count=1`）。製品側のジョブは、別の手順で `make test-parse-norace` も走らせる | `.github/workflows/ci.yml:232-236`・`.github/workflows/ci.yml:256-257`、`Makefile:141`・`Makefile:144` |
| `make test-ci` | `-tags test -race -count=1 -coverprofile=coverage.out ./...` | `Makefile:103` |
| CI の `doc-guard` ジョブ | `make doc-guard-ci`（`-race` なし） | `Makefile:200-201` |

フラグの関係は、次のガードのテストが固定している。

- pre-commit の `go-test` フックが `make test` の 1 つ目の `go test` と一致すること: `TestPreCommitGoTestMatchesMakeTest`（`internal/devguard/makefile_test.go:38-63`）。
- `make doc-guard` のフラグ: `TestMakeDocGuardTargets`（`internal/devguard/makefile_test.go:86` 以降）。
- 製品側と開発側の手元用のターゲットのフラグ: `internal/devguard/product_dev_targets_test.go:30-31` と `wantGoTestFlags`（同 `:38-46`）。

この統一は [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定「通常テスト実行経路の `-race` とフラグの統一」（本 PR の変更の前の内容）による。

時間の判定には、今は次の 2 つがある（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)「パーサの時間の期限」「線形時間のテストの時間比」）。

- **パーサの時間の期限:** `-race` なしのビルドでは常に判定する（`internal/transcript/copied_format_norace_test.go:19`、`internal/transcript/copied_format_test.go:1101`）。4 MiB の入力 7 つを解析し、入力ごとの時間を期限と比べる。今は、`make test` の本体と pre-commit のフックが `-race` 付きなので、手元のこれらの実行経路では判定せず、`make test-parse-norace` の単独の実行でだけ判定している。
- **線形時間のテストの時間比:** 環境変数 `YT2COLUMN_TEST_TIMING` が判定を求めるときだけ判定する（`internal/publisher/display_render_test.go:231` 付近）。その環境変数は `make test-parse-norace` だけが設定する。

`make test-product`・`make test-dev` が使う製品側と開発側のパッケージの一覧は、`-race` 付きのビルドで走らせる前提で作られている（`internal/testsplit/lists.go:64-68`）。

タスク 0155（[#1356](https://github.com/isseis/yt2column/issues/1356)）は、同じ実行経路のフラグから `-v` を外した（ADR-0038 の決定 1。実装は [#1366](https://github.com/isseis/yt2column/pull/1366) でマージ済み）。上の表のフラグは、その後の状態である。0155 の要件定義書の AC-01〜AC-03 と AC-13（[0155 要件定義書](../0155_build_check_failure_log/01_requirements.md) §3）と設計書は、フラグを `-tags test -race` の文字列で書いている。AC-13 は、ADR-0038 の決定の文がフラグを `-tags test -race` と書くことも求めている。今のガード `TestPreCommitGoTestMatchesMakeTest` も、`make test` の 1 つ目の `go test` を文字列 `go test -tags test -race ./...` で固定している（`internal/devguard/makefile_test.go:40`）。

対応 issue: [#1363](https://github.com/isseis/yt2column/issues/1363)（関連: [#1356](https://github.com/isseis/yt2column/issues/1356)）

**本書の記述範囲:** 本書は、手元と CI のテストの実行経路それぞれの `-race` の有無、新しいターゲット `make test-race` の振る舞い、パーサの時間の期限を判定する実行を定める。あわせて、ガードのテストが固定する関係、文書の更新、`internal/fixprguard` のテストのメモリを減らす作業の進め方と範囲、計測の記録を定める。Makefile のレシピの形、ガードのテストの置き場所と構成、メモリを測る具体的な手順は `02_architecture.md` で決める。

**issue #1363 で決めたこと:**

以下の決定のうち ADR に記録するものは、最後の項「ADR」にまとめる。

- **`-race` をコミットの前と CI だけにする案:** 採らない。エージェントはフェーズごと、指摘の修正ごとにコミットするので、`-race` 付きの実行の回数はあまり減らず、メモリが最も膨らむ時点が確認のテストからコミットに移るだけである。また、テスト結果キャッシュはフラグごとに分かれるので、変わったパッケージとそれに依存するパッケージを、コミットのたびに `-race` なしと `-race` 付きの両方で回すことになり、合計の仕事量はむしろ増える。
- **手元の既定:** `-race` なしにする。`make test`、pre-commit の `go-test` フック、`make doc-guard` を `-race` なしにし、`-race` 付きの実行は新しいターゲット `make test-race` で明示して走らせる。CI のテストのジョブは `-race` 付きのまま残すので、テストのジョブを走らせる PR は、マージの前に `-race` 付きの実行を経る。代わりに、データ競合に気付く時点が手元から PR の CI に移る。
- **pre-commit の `go-test` フックのフラグ:** `make test` と同じままにする。ビルドキャッシュとテスト結果キャッシュの共有を保つためである。
- **fixprguard のテストのメモリの調査:** `fixprguard.test` は `-race` 付きで 1 プロセス 1.6 GiB を使い、1 パッケージとしては突出している。どのテストがメモリを使っているかを特定し、検出の力を落とさずに減らせるなら直す。減らせないなら理由を記録する。
- **効果の計測:** 変更の前後で、`-race` 付きと `-race` なしの最大常駐サイズと実行時間を、少なくとも `internal/fixprguard` と全体（`./...`）について比べ、数字を記録する（最大常駐サイズは §6 で定義）。測るのは、ほかの worktree のテストが走っていない、空いた状態のときである。2026-12-13 に、変更の後の計測を F-006 の後の計測で代えた（下の「実装の際に決めたこと（2026-12-13）」）。
- **ADR:** 全タスクの開発手順を縛る方針なので、ADR に記録する。issue は「ADR を作る」と書いているが、新しい ADR は作らず、同じ主題の [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する。ADR は主題ごとに 1 つを生きた文書として保ち、決定が変わったときは同じ ADR の決定を書き換えるため（[docs/dev/conventions/adr.md](../../dev/conventions/adr.md)「Changing, retiring, and withdrawing」）である。上の各項は ADR-0038 の決定 2 と決定 3 に入れ、fixprguard の調査と計測はこのタスクの中で閉じるので ADR に入れない。

**要件定義の際に決めたこと（2026-12-08）:**

- **進め方:** 通常の進め方（`full`）をとる。[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定を変えるうえ、`internal/fixprguard` のメモリの調査と前後の計測を含むためである。人が推奨のとおりに選んだ。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
- **除外の判断:** 簡易な進め方の除外に当たると判断した。`internal/fixprguard` のテストを変える可能性があり、開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）に触れないと言い切れず、迷うときは除外と判断する規則に従った。ADR: なし。
- **`make test-race` を走らせる時機:** 手順の義務にはしない。並行処理を変えたときなどに、開発者が判断して明示して走らせる。マージの前の `-race` 付きの実行は CI のテストのジョブが行う。`/runplan` が PR を開く前に毎回走らせると、メモリの最も膨らむ時点が PR を開く時点に移るだけで、CI と重複し、コマンドの定義の変更も増えるためである。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する（手元の実行経路の `-race` の扱いの一部である）。
- **`make test-race` と `make test-ci`:** 新しいターゲットを設け、`make test-ci` は使わない。`make test-ci` も `-race` 付きでモジュール全体を走らせるが、`-count=1` でテスト結果キャッシュを使わず、カバレッジのファイルも書く。`make test-race` は `make test` のフラグに `-race` を足すだけにし、同じ `make test-race` を続けて走らせるときにテスト結果キャッシュを使えるようにする。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する。
- **`make test-parse-norace` の扱い:** 今のまま `make test` の後段に残す。線形時間のテストの時間比は、判定を求める環境変数を付け、ほかのテストと並行させずに走らせる実行でしか判定できず、後段から外すと時間比の判定が CI でしか行われなくなるためである。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の「線形時間のテストの時間比」の決定を変えない。
- **パーサの時間の期限を判定する実行:** 期限の判定も、線形時間のテストの時間比と同じく、環境変数 `YT2COLUMN_TEST_TIMING` が判定を求めるときだけ行う。その環境変数は `make test-parse-norace` だけが設定する。`make test` の本体と pre-commit のフックが `-race` なしになると、期限を、ほかのパッケージと並行に走る中で判定することになる。メモリが足りずスワップしているマシンでは、期限を超えてコミットが止まりうるためである。期限を判定しない実行でも、解析の成功、セグメントの数、メモリの確保量の上限は今までどおり確かめる。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の「パーサの時間の期限」の決定を更新する（決定 3）。
- **`make test-product`・`make test-dev`:** `make test` と同じく `-race` なしにする。今の決定どおり、`make test` の 1 つ目の `go test` と同じフラグで走らせる。CI 用の `make test-product-ci`・`make test-dev-ci` と、モジュール全体を CI と同じ形で走らせる `make test-ci` は `-race` 付きのまま残す。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する。
- **製品側と開発側のパッケージの一覧の前提:** 範囲に入れる。手元のターゲットと CI のターゲットは、今までどおり同じパッケージの一覧を共有する（[ADR-0057](../../dev/adr/0057-product-dev-test-split.md)、[0140 要件定義書](../0140_dev_tool_test_split/01_requirements.md) の AC-31・AC-32）。その一覧が `-race` 付きのビルドと `-race` なしのビルドのどちらでも同じであることを確かめ、違うときは止める。今は影響を受けるパッケージはないが、`internal/testsplit` の前提（`internal/testsplit/lists.go:64-68`）が実行経路と食い違ったままになるためである。これは、`!race` のファイルだけを持つパッケージを `race` のタグ付きの一覧で絞って落とす 0140 の設計の決定（[0140 設計書](../0140_dev_tool_test_split/02_architecture.md)「`testsplit packages` は、`race` のタグ付きの一覧で絞る」）を変え、そのようなパッケージを黙って落とさずに止める。一覧を手元と CI で分ける案は、ADR-0057 の共有の決定を変えることになるので採らなかった。人が推奨のとおりに選んだ（クロスチェックの部分レビューの指摘を受けて、2026-12-08 に決め直した）。ADR: なし（[ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の決定は変えない）。2026-12-13 に、この確かめをこのタスクから外した（下の「実装の際に決めたこと（2026-12-13）」）。
- **`make test-race` の中身:** `make test` の 1 つ目の `go test` のフラグに `-race` を足して `./...` を走らせる 1 回の `go test` だけにし、`make test-parse-norace` は走らせない。時間の判定は `make test` が後段で走らせる `make test-parse-norace` が行うので、`-race` 付きの実行で繰り返す必要がないためである。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する。
- **fixprguard のメモリを減らす目標:** 数値の目標は置かない。使用量の大きいテストを特定し、検出の力を保てる範囲で減らし、減らさなかったものは理由を記録する。原因が分かる前に置いた上限には根拠がないためである。ADR: なし（このタスクの中で閉じる判断である）。
- **fixprguard の変更の範囲:** テストのコード（`_test.go` のファイルと、テストでだけビルドされるヘルパー）だけを変える。本体のコードを変えないと減らせない原因は、理由を記録して別の issue にする。本体を変えると開発ツールの信頼の境界の確認が加わり、タスクが重くなるためである。ADR: なし（このタスクの中で閉じる判断である）。
- **メモリの指標:** 全体（`./...`）の実行では、テストのバイナリのうち最大のものの最大常駐サイズに加えて、並行に走るテストのバイナリの常駐サイズの合計の最大値も記録する。issue の問題（スワップ）を直接表すのは、同時に載るメモリの合計であるためである。測り方は設計で決める。合計の最大値をそのまま測れない測り方では、設計で決めた方法による推定値（上限や、一定の間隔で取った値のうちの最大値）を記録してよく、記録にはどちらの種類の値かを書く（AC-19）。ADR: なし（このタスクの中で閉じる判断である）。
- **計測の記録の場所:** 変更の前後の値はどちらも実装の時に空いた状態で測り、`03_implementation_plan.md` の記録に残す。要件定義の時点のマシンはメモリが足りない状態で、issue の求める空いた状態で測れないためである。ADR: なし（記録の場所はこのタスクの中で閉じる）。2026-12-13 に、変更の後の値を F-006 の後の値で代えた（下の「実装の際に決めたこと（2026-12-13）」）。
- **タスク 0155 との関係:** 本書は、0155 の要件定義書の AC-01〜AC-03 と設計書が、フラグとして書いている `-race` の部分を置き換える。置き換える 0155 の AC は、AC-01〜AC-03 と AC-13（ADR-0038 の決定の文が書くフラグ）の `-race` の部分である。`-v` の部分は 0155 の決定のままであり、0156 の実装は `-v` を戻さない。0155 の実装は先に `main` に入った（[#1366](https://github.com/isseis/yt2column/pull/1366)）ので、0156 の実装はその状態から始める。0155 は完了したタスクなので、その文書は直さず、今の決定は ADR-0038 が持つ。要件定義の時点では 0155 の実装がまだで、どちらが先に入っても後から入るタスクが合わせると決めていた（人が推奨のとおりに選んだ。クロスチェックの部分レビューの指摘を受けて、2026-12-08 に決めた）。その後 0155 の実装が先にマージされたので、同じ日にこの形に改めた（取り込みの際に人が承認した）。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)（決定 1 は `-v` だけを、決定 2 は `-race` を扱う）。

**実装の際に決めたこと（2026-12-13）:**

- **パッケージの一覧の確かめ（F-005）をこのタスクから外す:** 製品側と開発側のパッケージの一覧が `-race` の有無で同じであることを確かめて止める変更は、このタスクでは行わず、別の issue にする（#1410）。AC-12 は削除する。
  - 理由: このタスクの目的は、手元のテストを既定で `-race` なしにし、テストのメモリを減らすことである。今の `main` では、`-race` の有無で一覧に載るパッケージは変わらず（[02_architecture.md](02_architecture.md) 3.5 節）、この確かめは将来のパッケージに備える守りなので、目的に必要ない。外すと、`internal/testsplit` の関数の形の変更とそのテストが不要になる。
  - 代償: `internal/testsplit` は今のまま `race` のタグ付きの一覧でジョブのパッケージを絞る（`internal/testsplit/lists.go:64-68`）。後で `!race` のファイルだけを持つパッケージを足すと、そのパッケージは `-race` なしで走る手元の `make test-product`・`make test-dev` から黙って落ちる。そのコメントは、実装の後の状態に合わせて直す（AC-21）。
  - ADR: なし（[ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の決定は変えない）。
  - 2026-12-13 に、利用者との会話で人が承認した。
- **すべての変更の後には測らず、F-006 の後の計測で代える（F-007）:** 実行経路のフラグを切り替えた後の計測は行わない。AC-18 の「後」の値は、F-006 の変更をすべて入れた後に、変更の前と同じスクリプトで測った値（計画書 §7.5「PR-1 の時点」）で代える。この計測は、全体の `-race` 付きと `-race` なしの組み合わせを、同じコミット・同じマシン・同じ状態で測っているので、2 つの差が、手元の実行経路を `-race` なしにする効果を表す。AC-17 も、この計測で比べる（通った）。
  - 理由: 目的は、手元のテストを既定で `-race` なしにする最短の道である。CI のメモリ使用量は、当面そのまま受け入れる。計測のスクリプトは 4 つの組み合わせをすべて走らせたときだけ通るので、1 回の計測に 40 分前後と、人が用意する空いたマシンが必要になる。一方で、フラグを切り替えた後の `-race` なしの全体の実行は、切り替える前の `-race` なしの組み合わせと同じものを走らせるので、得られる情報は少ない。
  - 代償: 次のものは値に含まれない。F-006 の後のこのタスクのコミット（パーサのテストの変更など）と、その間に入ったほかのタスクの変更である。どの値も合否を決めないので、受け入れる。手元の実行経路が `-race` なしで走ることは、計測でなく F-004 のガードのテスト（AC-10）で、AC-01〜AC-07 の関係として確かめる。F-006 の後に `internal/fixprguard` のテストのファイルを変えるときは、AC-17 のためにもう一度測るか、人が扱いを決める。
  - ADR: なし（このタスクの中で閉じる判断である）。
  - 2026-12-13 に、利用者との会話で人が承認した。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- 手元でのテスト 1 回あたりのメモリと CPU を減らし、複数の worktree で並行して開発してもメモリが足りなくならないようにする。
- テストのジョブを走らせる PR が、マージの前に CI の `-race` 付きの実行を経る状態を保つ。
- 手元で `-race` 付きの全体の実行を明示して走らせる手段を用意する。
- `internal/fixprguard` のテストのメモリ使用量の原因を特定し、検出の力を落とさずに減らす。
- 変更の効果を、計測で数字として残す。

### 2.2. スコープ (In Scope)

- `Makefile` の `test`・`doc-guard`・`test-product`・`test-dev` のターゲットの `go test` のフラグからの `-race` の削除。
- `.pre-commit-config.yaml` の `go-test` フックのフラグからの `-race` の削除（`make test` の 1 つ目の `go test` と同じフラグのまま）。
- 新しいターゲット `make test-race` の追加。
- パーサの時間の期限の判定を、環境変数 `YT2COLUMN_TEST_TIMING` が判定を求めるときだけにする変更。
- `internal/devguard` のガードのテストの更新と、`make test-race` のフラグの関係を固定するガードの追加。
- `internal/fixprguard` のテストのメモリ使用量の調査と、テストのコードの範囲での削減。
- 変更の前と F-006 の後の計測と、その記録。
- `CLAUDE.md` の「Test Commands」と「Development Notes」の更新と、変える実行経路の `-race` の有無を述べているコメント（`Makefile`・`.pre-commit-config.yaml`・`internal/devguard`・`internal/testsplit` など）の更新。
- [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) と [ADR の索引](../../dev/adr/README.md) の更新（本 PR で行う）。実装の際は、ADR-0038 に置く食い違いの記述を外し、`-race` の扱いの記述が実装の後の状態と一致しない ADR（[ADR-0016](../../dev/adr/0016-document-test-policy.md) の `make doc-guard` と `make doc-guard-ci` の違いの記述など）を直す。

### 2.3. スコープ外 (Out of Scope)

- **CI のテストのジョブと `make test-ci`、`make doc-guard-ci` の変更:** CI のテストのジョブと `make test-ci` は `-race` 付きのまま、`make doc-guard-ci` は `-race` なしのまま残す（issue #1363 の「変えること」の表）。
- **`make test-parse-norace` のレシピの変更:** 今のまま `make test` の後段に残す（「要件定義の際に決めたこと」）。
- **`/runplan` などのコマンドの定義で `make test-race` を走らせる手順:** 手順の義務にしない（「要件定義の際に決めたこと」）。
- **`internal/fixprguard` の本体のコードの変更:** テストのコードだけを変える。本体を変えないと減らせない原因は別の issue にする（「要件定義の際に決めたこと」）。
- **`internal/fixprguard` 以外のパッケージのテストのメモリの削減:** issue #1363 が調べる対象として挙げたのは `internal/fixprguard` だけである。
- **worktree の数や常駐するアプリケーションの運用:** エディタのウィンドウ、`gopls`、エージェントのセッションを閉じることなど（issue #1363 の「範囲外」）。
- **マシン全体でテストの実行を 1 本ずつにするロック:** 本書の変更の効果を測った後、まだ足りなければ別の issue にする（issue #1363 の「範囲外」）。
- **パッケージの一覧が `-race` の有無で同じであることの確かめ（`internal/testsplit`）:** 別の issue にする（#1410。§1「実装の際に決めたこと（2026-12-13）」）。今は影響を受けるパッケージがなく、目的に必要ないためである。
- **`-v` の扱い:** タスク 0155（[#1356](https://github.com/isseis/yt2column/issues/1356)）が決め、手元の実行経路から外した。本書はその決定を変えない。
- **ブラウザ拡張のテスト:** 対象は Go のテストだけである。

## 3. 機能要件 (Functional Requirements)

本章で「`make test` のフラグ」は、`make test` が最初に走らせる `go test` の、パッケージ以外の引数を指す。「マージの基点」は、実装の PR の head と `origin/main` の共通の祖先のコミット（`git merge-base` が返すもの）を指す。

### 3.1. 機能一覧

#### F-001: 手元のテストの実行経路を既定で `-race` なしにする

`make test`、pre-commit の `go-test` フック、`make doc-guard`、`make test-product`、`make test-dev` を `-race` なしにする。`make test` と同じフラグで走らせる関係は保ち、CI 側の実行経路は変えない。

**Acceptance Criteria**:

- **AC-01**: `make test` は、最初に `./...` を `-race` なしの `go test` で走らせる。そのフラグは `-tags test` だけである。その後に `make test-parse-norace` を走らせる。
- **AC-02**: `.pre-commit-config.yaml` の `go-test` フックの `entry` は、`tools/without-git-exec-path.sh` の後に、`make test` の最初の `go test` コマンド（`go test`、`make test` のフラグ、`./...`）をそのまま続けたものに等しい。マージの基点からの `.pre-commit-config.yaml` の差分は、`go-test` フックの `entry` の行と、そのフックの説明のコメントに限られる。
- **AC-03**: `make doc-guard` の `go test` のフラグは `make test` のフラグに等しく、`-race` を持たない。マージの基点からの `Makefile` の差分に、`DOC_GUARD_PKGS` の値の変更は含まれない。
- **AC-04**: `make test-product` と `make test-dev` の `go test` のフラグは `make test` のフラグに等しく、`-race` を持たない。`make test-product` は、その後に `make test-parse-norace` を走らせる。
- **AC-05**: マージの基点からの本タスクの差分に、`.github/workflows/` の下のファイルの変更は含まれない。マージの基点からの `Makefile` の差分に、`test-product-ci`・`test-dev-ci`・`test-ci`・`doc-guard-ci` のレシピの変更は含まれない。そのため、これらのターゲットは今のフラグ（§1 の表）のまま走り、`make test-product-ci`・`make test-dev-ci` の `go test` のフラグは `-tags test`・`-race`・`-count=1` を持つ。`make test-ci` の `go test` のフラグは `-tags test`・`-race`・`-count=1` を持ち、`./...` を走らせる。`make doc-guard-ci` の `go test` のフラグは `-race` を持たない。

#### F-002: `-race` 付きの全体の実行を明示して走らせる `make test-race` を設ける

手元で `-race` 付きの全体の実行を走らせたいときのために、`make test` のフラグに `-race` を足して走らせるターゲットを設ける。

**Acceptance Criteria**:

- **AC-06**: `make test-race` は、`go test` を 1 回だけ走らせる。そのフラグは、`make test` のフラグに `-race` を 1 つ足したものであり、パッケージは `./...` である。`make test-parse-norace` は走らせない。
- **AC-07**: `make test-race` の終了コードは、それが走らせた `go test` の終了コードに従う。テストが 1 つでも失敗すれば 0 以外で終わり、すべて通れば 0 で終わる。

#### F-003: パーサの時間の期限を、判定を求められたときだけ判定する

パーサの時間の期限の判定を、線形時間のテストの時間比と同じく、環境変数 `YT2COLUMN_TEST_TIMING` が判定を求める `-race` なしのビルドでだけ行う。

**Acceptance Criteria**:

- **AC-08**: `-race` なしのビルドで、`YT2COLUMN_TEST_TIMING` が判定を求めていない実行では、パーサのテストは解析の時間を期限と比べない。解析の成功、セグメントの数、メモリの確保量の上限は確かめる。`-race` 付きのビルドでは、`YT2COLUMN_TEST_TIMING` が判定を求めていても、パーサのテストは解析の時間を期限と比べない。
- **AC-09**: `make test-parse-norace` の実行では、パーサのテストは今までどおり解析の時間を期限と比べ、期限を超えたときに失敗する。`YT2COLUMN_TEST_TIMING` の値の読み方は線形時間のテストと同じである。未設定か空なら判定を求めず、判定を求める値なら判定し、それ以外の値ならパーサのテストは失敗する（[0133 要件定義書](../0133_linear_time_test_norace/01_requirements.md) の AC-04）。

#### F-004: フラグの関係をガードのテストで固定する

F-001・F-002 の関係が後の変更で崩れたときに気付けるよう、ガードのテストで固定する。

**Acceptance Criteria**:

- **AC-10**: `make test` に含まれる Go のテストは、次のいずれかが成り立たないときに失敗する。
  - `make test` のフラグが `-tags test` だけである（AC-01）。
  - pre-commit の `go-test` フックの `entry` が AC-02 の形である。
  - `make doc-guard`、`make test-product`、`make test-dev` のフラグが `make test` のフラグに等しい（AC-03、AC-04）。
  - `make test-race` が AC-06 の形である。
  - `make test-product-ci`、`make test-dev-ci`、`make test-ci` のフラグが AC-05 の引数を持ち、`make doc-guard-ci` のフラグが `-race` を持たない。
- **AC-11**: AC-10 のテストのパッケージは、CI の `doc-guard` ジョブが走らせるパッケージ（`Makefile` の `DOC_GUARD_PKGS`）に含まれる。

#### F-005: 製品側と開発側のパッケージの一覧が `-race` の有無で変わらないことを確かめる（このタスクから外した）

2026-12-13 に、このタスクから外し、別の issue にした（§1「実装の際に決めたこと（2026-12-13）」）。

**Acceptance Criteria**:

- **AC-12**: 削除した（F-005 とともにこのタスクから外した）。

#### F-006: `internal/fixprguard` のテストのメモリ使用量を調べて減らす

`internal/fixprguard` のテストのメモリ使用量の原因を特定し、テストのコードの範囲で、検出の力を保ったまま減らす。

**Acceptance Criteria**:

- **AC-13**: `03_implementation_plan.md` の記録に、`internal/fixprguard` のテストを `-race` 付きで走らせたときのメモリ使用量の調査の結果がある。結果として、トップレベルのテスト関数ごと（またはテスト関数をまとめた組ごと）に走らせたときの最大常駐サイズと、使用量の大きいテストとその原因（大きな入力を抱えたままにしている、`t.Parallel` で並列に走るテストのメモリが重なっている、など）を挙げる。
- **AC-14**: AC-13 で挙げた原因それぞれについて、テストのコードを変えて減らしたかどうかと、減らさなかったときはその理由が記録にある。本体のコードを変えないと減らせない原因については、その原因と、別の issue にすることが記録にある。issue は、利用者の承認を得て作るか、利用者が作る。
- **AC-15**: マージの基点からの本タスクの差分のうち、`internal/fixprguard` と `cmd/fixprguard` の下のものは、`_test.go` のファイルと、ビルドタグ `test` を持つテストでだけビルドされるファイルに限られる。
- **AC-16**: F-006 で変えたテストは、変える前と同じものを検出する。変えたテストそれぞれについて、そのテストが確かめるコードを壊したときに失敗することを実際に壊して確かめ、その結果を `CLAUDE.md` の「Every test must be able to fail for its stated reason」に従ってコミットメッセージに書く。テストを削除したときは、`CLAUDE.md` の「Deleting a test is a claim that must be checked」に従い、削除だけのコミットで `make coverage-compare` を通す。
- **AC-17**: F-006 でテストのファイルを変えたときは、F-006 の変更をすべて入れた後の `internal/fixprguard` のテストを `-race` 付きで走らせたときの最大常駐サイズ（AC-18 の F-006 の後の計測の各回の値の中央値）は、変更の前の各回の値の最大値を超えない。F-006 の後に `internal/fixprguard` のテストのファイルを変えたときは、もう一度測って比べるか、人が扱いを決める。中央値どうしでなく前の最大値と比べるのは、同じコードでも回ごとに値が揺れるためである。前の中央値に揺れの幅を足した値と比べると、前のどの回よりも大きい値でも通りうるので、そうしない。F-006 でテストのファイルを変えなかったときは、この AC は当てはまらない。

#### F-007: 変更の効果を測って記録する

変更の前と、F-006 の変更をすべて入れた後のメモリと時間を、同じ条件で測って記録する。実行経路のフラグを切り替えた後には測らない。手元の実行経路を `-race` なしにする効果は、F-006 の後の計測の、全体の `-race` 付きと `-race` なしの組み合わせの差で示す（§1「実装の際に決めたこと（2026-12-13）」）。

**Acceptance Criteria**:

- **AC-18**: `03_implementation_plan.md` の記録に、変更の前と、F-006 の変更をすべて入れた後のそれぞれについて、次の 4 つの組み合わせの値がある。値は、各組み合わせを 3 回以上測った各回の値と、その中央値である。
  - `internal/fixprguard` を `-race` 付きで走らせたときの、テストのバイナリの最大常駐サイズと実時間
  - `internal/fixprguard` を `-race` なしで走らせたときの、テストのバイナリの最大常駐サイズと実時間
  - 全体（`./...`）を `-race` 付きで走らせたときの、テストのバイナリのうち最大のものの最大常駐サイズ、並行に走るテストのバイナリの常駐サイズの合計の最大値、実時間
  - 全体（`./...`）を `-race` なしで走らせたときの、同じ 3 つの値
- **AC-19**: AC-18 の記録は、次のことを書く。
  - 変更の前に測ったコミット（実装の最初のブランチの分岐元）と、F-006 の後に測ったコミットの ID。
  - F-006 の後のこのタスクのコミットとほかのタスクの変更が、値に含まれないこと。
  - マシンの OS・コア数・物理メモリ。
  - 走らせたコマンド。
  - テスト結果キャッシュを使わなかったことと、ビルドキャッシュの状態（ビルド済みか、空か）。同じ組み合わせの変更の前と F-006 の後は、同じビルドキャッシュの状態で測る。
  - 測ったときに、ほかの worktree のテストが走っていなかったこと。
  - 並行に走るテストのバイナリの常駐サイズの合計の最大値の求め方と、その値が実際の最大値か推定値（上限か、一定の間隔で取った値のうちの最大値か。後者ならその間隔）か。

#### F-008: 文書と ADR を更新する

変えた実行経路の説明を、`CLAUDE.md`、コメント、ADR で実装の後の状態に合わせる。

**Acceptance Criteria**:

- **AC-20**: `CLAUDE.md` の「Test Commands」は、次のことを述べる。
  - `make test`・pre-commit の `go-test` フック・`make doc-guard`・`make test-product`・`make test-dev` が `-race` なしで走ること。
  - `make test-race` が走らせるもの。並行処理を変えたときなどに明示して走らせ、手順の義務ではないこと。マージの前の `-race` 付きの実行は CI が行うこと。
  - CI のテストのジョブが `-race` 付きであること。
  - パーサの時間の期限と線形時間のテストの時間比が、`-race` なしのビルドで、環境変数 `YT2COLUMN_TEST_TIMING` が判定を求める実行でだけ判定されること（F-003、AC-08、AC-09）。その環境変数を設定するターゲットが `make test-parse-norace` であること。

  「Development Notes」の pre-commit の `go test` の記述は、「Test Commands」の記述と食い違わない。
- **AC-21**: 変えた実行経路の `-race` の有無と時間の判定を述べている `Makefile`・`.pre-commit-config.yaml`・`internal/devguard`・`internal/testsplit`・`internal/transcript`・`internal/publisher`（`display_render_race_test.go` と `testutil`）・`internal/writer/testutil` のコメントは、実装の後の状態と食い違わない。
- **AC-22**: 実装の PR がマージされた時点で、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定は本書の決定と一致し、決定 2 と決定 3 の食い違いの記述は外されている。`-race` の扱いと時間の判定について、実装の後の状態と食い違う記述が、ほかの ADR に残っていない。
- **AC-23**: すべての変更の後、`make test` と `make lint` が通り、PR の CI の製品側と開発側のテストのジョブ（`-race` 付き）が通る。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- 手元のテストの実行経路から `-race` を外すことで、1 回あたりのメモリと CPU が減ることを期待する。期待する量は数値の目標として置かず、AC-18 の計測（F-006 の後の、全体の `-race` 付きと `-race` なしの差）で実際の量を記録する。
- `make test` の本体と pre-commit のフックは、`YT2COLUMN_TEST_TIMING` が判定を求めていない実行では、パーサの時間の期限を判定しない（判定する条件は F-003 の AC-08 と AC-09 による）。このため、その環境変数を設定していないシェルでは、メモリが足りないマシンで、パーサの時間の期限を超えたためにコミットが止まることはない。
- `make test`、pre-commit の `go-test` フック、`make doc-guard` の間のビルドキャッシュとテスト結果キャッシュの共有は、今と同じ条件で成り立つ（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の「結果」）。フラグの関係は AC-10 が固定する。
- `make test-race` は `make test` と別のフラグで走るので、`make test` のキャッシュを使わない。`-race` 付きのテスト結果キャッシュは `-race` なしのものと別に残るので、`make test-race` を続けて走らせるときは、前の `make test-race` から変わったパッケージだけをやり直す。初めての `make test-race` は、`-race` 付きのビルドとテストを全パッケージでやり直す。これは明示して走らせるときの代償として受け入れる。

### 4.2. セキュリティ (Security)

- N/A: 外部コマンド `yt-dlp` の呼び出し、API キーの扱い、キャッシュディレクトリへの読み書き、ネットワークへの送信、信頼できないテキストの埋め込みのいずれも行わず、`docs/dev/security.md` の適用の条件に当たらない。`internal/fixprguard` の変更はテストのコードに限るので（AC-15）、開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）の振る舞いは変わらない。
- 信頼できない入力: N/A。本書の要件は、外部から来る値を新しく読まない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- CI の製品側と開発側のテストのジョブは `-race` 付きで走る（AC-05）。テストのジョブを走らせる PR は、マージの前にその実行を経る。テストのジョブを走らせない変更は、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) と [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の判定で決まり、その扱いは変わらない。
- データ競合の検出器が報告するのは、実行の中で実際に起きた競合だけである。手元で `-race` なしにすると、データ競合に気付く時点は手元の確認から PR の CI に移る。これを代償として受け入れる。

### 4.4. 互換性 (Compatibility)

- macOS と Linux（CI の `ubuntu-latest`）の両方で、`make test`・`make test-race`・`make lint`・ガードのテストが通る。
- 最大常駐サイズの計測（AC-18）は、計測した開発者のマシン（macOS）の値でよい。

### 4.5. 保守性 (Maintainability)

- ガードのテストは、`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」に従い、`Makefile` と `.pre-commit-config.yaml` の値だけを確かめ、文書の文の中身を確かめない。
- AC-10 のガードは、`make doc-guard`・`make test-product`・`make test-dev`・pre-commit の `go-test` フック・`make test-race` のフラグを、文字列のまま固定せず、`make test` のフラグとの関係で確かめる。後で `make test` のフラグを変えるときに、直す確認を `make test` のフラグそのものを確かめる 1 か所にとどめるためである。

## 5. 制約条件 (Constraints)

- `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」と `CLAUDE.md` に従う。
- [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) のうち、本書が変えない決定（`make deadcode`、線形時間のテストの時間比、`-race` 付きのビルドでの確認を続けることと、その入力の大きさ、pre-commit の `go-test` フックの `PATH`）を壊さない。
- `-race` と `!race` のビルドタグで分けたテストのファイル（`internal/transcript/copied_format_race_test.go` など）は、`make test` の本体と `make test-parse-norace`（手元と CI のどちらでも）では `!race` の側が、CI のテストのジョブと `make test-race` では `race` の側が走る。
- `make test-parse-norace` のレシピと、それを確かめる `internal/transcript/makefile_test.go`・`internal/publisher/makefile_test.go` のガードのテストの契約を壊さない。
- タスク 0155（[#1356](https://github.com/isseis/yt2column/issues/1356)）が変えた箇所（`Makefile` の `test` のレシピ、`.pre-commit-config.yaml` の `go-test` フック、`internal/devguard` のテスト、`CLAUDE.md`、ADR-0038）を、その後の状態から変える。両タスクの関係は §1「要件定義の際に決めたこと」の「タスク 0155 との関係」による。
- Go のテストのコードのコメント・識別子・文字列リテラルは英語で書く（`CLAUDE.md` の「Go Idioms」）。

## 6. 用語集 (Glossary)

- 用語は `docs/translation_glossary.md` に統一する。
- **`make test` のフラグ:** `make test` が最初に走らせる `go test` の、パッケージ以外の引数（§3 の冒頭）。
- **最大常駐サイズ:** プロセスが実行中に使った物理メモリの最大値（maximum resident set size）。macOS では `/usr/bin/time -l` が `maximum resident set size` として出す。
- **データ競合:** 2 つ以上の goroutine が同期せずに同じメモリに触れ、少なくとも 1 つが書き込むこと。`-race` 付きのビルドの検出器が、実行の中で起きたものを報告する。

## 変更履歴

- 2026-12-09 承認（isseis、#1364）
- 2026-12-13 セッション中の再承認：パッケージの一覧の確かめ（F-005・AC-12）を外し、すべての変更の後の計測をやめて F-006 の後の計測で代える（isseis、#1409）
