# 要件定義書：ローカルのテストを既定で `-race` なしにし、fixprguard のテストのメモリを減らす

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-12-08 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、手元で走らせる Go のテストを既定で `-race` なしにすること、`-race` 付きの全体の実行を明示して走らせるターゲットを設けること、`internal/fixprguard` のテストのメモリ使用量を調べて減らすこと、そしてその効果を測ることについての要件を定義する。

**背景:**

複数の worktree で並行して開発していると、マシンのメモリが足りなくなる。issue #1363 は、2026-12-08 に 18 GiB・12 コアの macOS で次の状態を観測した。

- **メモリの状況:** スワップは 12 GiB 中 11.4 GiB を使っていた。圧縮されたページは約 39 GiB 分あり、6.5 GiB に詰め込まれていた。
- **その時に走っていたもの:** 3 つの worktree で同時に `go test` が走っていた。2 つは `go test -tags test -race -v ./...` で、1 つは 1 パッケージのテストである。
- **テストのメモリ:** `fixprguard.test` 1 つが 1.6 GiB、もう 1 つが 750 MiB を使っていた。`-race` 付きの実行が 2〜3 本重なると、それだけで物理メモリを超える。
- **常に載っている分:** ブラウザ、エディタ、エージェントのセッション、worktree ごとの `gopls` が合わせて 10 GiB 前後を使い、テストに回せる余裕は数 GiB しかない。

今は、手元のテストの実行経路はすべて `-race` 付きである。

| 実行経路 | 今のコマンド | 出典 |
|---|---|---|
| `make test` の 1 つ目の `go test` | `go test -tags test -race -v ./...`。その後に `make test-parse-norace` を走らせる | `Makefile:96-97` |
| pre-commit の `go-test` フック | `tools/without-git-exec-path.sh go test -tags test -race -v ./...` | `.pre-commit-config.yaml:12` |
| `make doc-guard` | `make test` の 1 つ目の `go test` と同じフラグで `DOC_GUARD_PKGS` を走らせる | `Makefile:188` |
| `make test-product`・`make test-dev` | `make test` の 1 つ目の `go test` と同じフラグで、それぞれの側のパッケージを走らせる | `Makefile:131`・`Makefile:135` |
| CI の製品側・開発側のテストのジョブ | `make test-product-ci`・`make test-dev-ci`（`-tags test -race -count=1`） | `.github/workflows/ci.yml:232`・`.github/workflows/ci.yml:256`、`Makefile:141`・`Makefile:144` |
| `make test-ci` | `-tags test -race -count=1 -coverprofile=coverage.out ./...` | `Makefile:103` |
| CI の `doc-guard` ジョブ | `make doc-guard-ci`（`-race` なし） | `Makefile:200-201` |

pre-commit の `go-test` フックが `make test` の 1 つ目の `go test` と一致することは `TestPreCommitGoTestMatchesMakeTest`（`internal/devguard/makefile_test.go:38-63`）が固定している。`make doc-guard` のフラグは `TestMakeDocGuardTargets`（`internal/devguard/makefile_test.go:86` 以降）が、製品側と開発側の手元用のターゲットのフラグは `internal/devguard/product_dev_targets_test.go:30-33` の表が、同じものに固定している。この統一は [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定「通常テスト実行経路の `-race` とフラグの統一」による。

タスク 0155（[#1356](https://github.com/isseis/yt2column/issues/1356)）が、同じ実行経路のフラグから `-v` を外す作業を進めている（ADR-0038 の決定 1）。本書は、フラグを文字列で固定せず、「`make test` の 1 つ目の `go test` と同じフラグ」という関係で要件を書く。どちらのタスクが先に `main` に入っても、要件が変わらないようにするためである。

対応 issue: [#1363](https://github.com/isseis/yt2column/issues/1363)（関連: [#1356](https://github.com/isseis/yt2column/issues/1356)）

**本書の記述範囲:** 本書は、手元と CI のテストの実行経路それぞれの `-race` の有無、新しいターゲット `make test-race` の振る舞い、ガードのテストが固定する関係、文書の更新、`internal/fixprguard` のテストのメモリを減らす作業の進め方と範囲、計測の記録を定める。Makefile のレシピの形、ガードのテストの置き場所と構成、メモリを測る具体的な手順は `02_architecture.md` で決める。

**issue #1363 で決めたこと:**

- **`-race` をコミット前と CI だけにする案は採らない:** エージェントはフェーズごと、指摘の修正ごとにコミットするので、`-race` 付きの実行の回数はあまり減らず、メモリが最も膨らむ時点が確認のテストからコミットに移るだけである。また、テストの結果のキャッシュはフラグごとに分かれるので、コミットのたびに `-race` なしと `-race` 付きの両方で全パッケージを回すことになり、合計の仕事量はむしろ増える。
- **手元の既定を `-race` なしにする:** `make test`、pre-commit の `go-test` フック、`make doc-guard` を `-race` なしにし、`-race` 付きの実行は新しいターゲット `make test-race` で明示して走らせる。CI のテストのジョブは `-race` 付きのまま残すので、データ競合はマージの前に必ず検出される。代わりに、データ競合に気付く時点が手元から PR の CI に移る。
- **pre-commit の `go-test` フックは `make test` と同じフラグのままにする:** ビルドキャッシュとテストの結果のキャッシュの共有を保つためである。
- **fixprguard のテストのメモリを調べる:** `fixprguard.test` は `-race` 付きで 1 プロセス 1.6 GiB を使い、1 パッケージとしては突出している。どのテストがメモリを使っているかを特定し、検出の力を落とさずに減らせるなら直す。減らせないなら理由を記録する。
- **効果を測る:** 変更の前後で、`-race` 付きと `-race` なしの最大常駐サイズと実行時間を、少なくとも `internal/fixprguard` と全体（`./...`）について比べ、数字を記録する。測るのは、ほかの worktree のテストが走っていない、空いた状態のときである。
- **ADR:** 全タスクの開発手順を縛る方針なので、ADR に記録する。

**要件定義の際に決めたこと（2026-12-08）:**

- **進め方:** 通常の進め方（`full`）をとる。[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定を変えるうえ、`internal/fixprguard` のメモリの調査と前後の計測を含むためである。人が推奨のとおりに選んだ。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
- **除外の判断:** 簡易な進め方の除外に当たると判断した。`internal/fixprguard` のテストを変える可能性があり、開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）に触れないと言い切れず、迷うときは除外と判断する規則に従った。ADR: なし。
- **`make test-race` を走らせる時機:** 手順の義務にはしない。並行処理を変えたときなどに、開発者が判断して明示して走らせる。マージの前の検出は CI のテストのジョブが保証する。`/runplan` が PR を開く前に毎回走らせると、メモリの最も膨らむ時点が PR を開く時点に移るだけで、CI と重複し、コマンドの定義の変更も増えるためである。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する（手元の実行経路の `-race` の扱いの一部である）。
- **`make test-parse-norace` の扱い:** 今のまま `make test` の後段に残す。`make test` の本体を `-race` なしにすればパーサの時間の期限は本体の実行でも確かめられる。しかし、線形時間のテストの時間比は、判定を求める環境変数を付け、ほかのテストと並行させずに走らせる実行でしか判定できない。後段から外すと、時間比の判定が CI でしか行われなくなるためである。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の既存の決定（「パーサの時間の期限」「線形時間のテストの時間比」）を変えない。
- **`make test-product`・`make test-dev`:** `make test` と同じく `-race` なしにする。今の決定どおり、`make test` の 1 つ目の `go test` と同じフラグで走らせる。CI 用の `make test-product-ci`・`make test-dev-ci` と、モジュール全体を CI と同じ形で走らせる `make test-ci` は `-race` 付きのまま残す。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する。
- **`make test-race` の中身:** `make test` の 1 つ目の `go test` のフラグに `-race` を足して `./...` を走らせる 1 回の `go test` だけにし、`make test-parse-norace` は走らせない。時間の判定は `make test` が行うので、`-race` 付きの実行で繰り返す必要がないためである。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する。
- **fixprguard のメモリを減らす目標:** 数値の目標は置かない。使用量の大きいテストを特定し、検出の力を保てる範囲で減らし、減らさなかったものは理由を記録する。原因が分かる前に置いた上限には根拠がないためである。ADR: なし（このタスクの中で閉じる判断である）。
- **fixprguard の変更の範囲:** テストのコード（`_test.go` のファイルと、テストでだけビルドされるヘルパー）だけを変える。本体のコードを変えないと減らせない原因は、理由を記録して別の issue にする。本体を変えると開発ツールの信頼の境界の確認が加わり、タスクが重くなるためである。ADR: なし（このタスクの中で閉じる判断である）。
- **計測の記録の場所:** 変更の前後の値はどちらも実装の時に空いた状態で測り、`03_implementation_plan.md` の記録に残す。要件定義の時点のマシンはメモリが足りない状態で、issue の求める空いた状態で測れないためである。ADR: なし（記録の場所はこのタスクの中で閉じる）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- 手元でのテスト 1 回あたりのメモリと CPU を減らし、複数の worktree で並行して開発してもメモリが足りなくならないようにする。
- データ競合の検出は、CI の `-race` 付きのテストのジョブで、マージの前に必ず行われる状態を保つ。
- 手元で `-race` 付きの全体の実行を明示して走らせる手段を用意する。
- `internal/fixprguard` のテストのメモリ使用量の原因を特定し、検出の力を落とさずに減らす。
- 変更の効果を、前後の計測で数字として残す。

### 2.2. スコープ (In Scope)

- `Makefile` の `test`・`doc-guard`・`test-product`・`test-dev` のターゲットの `go test` のフラグからの `-race` の削除。
- `.pre-commit-config.yaml` の `go-test` フックのフラグからの `-race` の削除（`make test` の 1 つ目の `go test` と同じフラグのまま）。
- 新しいターゲット `make test-race` の追加。
- `internal/devguard` のガードのテストの更新と、`make test-race` のフラグの関係を固定するガードの追加。
- `internal/fixprguard` のテストのメモリ使用量の調査と、テストのコードの範囲での削減。
- 変更の前後の計測と、その記録。
- `CLAUDE.md` の「Test Commands」と「Development Notes」の更新。
- [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) と [ADR の索引](../../dev/adr/README.md) の更新（本 PR で行う）。実装の際は、ADR-0038 に置く食い違いの記述を外し、`-race` の扱いの記述が実装の後の状態と一致しない ADR（[ADR-0016](../../dev/adr/0016-document-test-policy.md) の `make doc-guard` と `make doc-guard-ci` の違いの記述など）を直す。

### 2.3. スコープ外 (Out of Scope)

- **CI のテストのジョブと `make test-ci`、`make doc-guard-ci` の変更:** CI のテストのジョブと `make test-ci` は `-race` 付きのまま、`make doc-guard-ci` は `-race` なしのまま残す（issue #1363 の「変えること」の表）。
- **`make test-parse-norace` の変更:** 今のまま `make test` の後段に残す（「要件定義の際に決めたこと」）。
- **`/runplan` などのコマンドの定義で `make test-race` を走らせる手順:** 手順の義務にしない（「要件定義の際に決めたこと」）。
- **`internal/fixprguard` の本体のコードの変更:** テストのコードだけを変える。本体を変えないと減らせない原因は別の issue にする（「要件定義の際に決めたこと」）。
- **`internal/fixprguard` 以外のパッケージのテストのメモリの削減:** issue #1363 が調べる対象として挙げたのは `internal/fixprguard` だけである。
- **worktree の数や常駐するアプリケーションの運用:** エディタのウィンドウ、`gopls`、エージェントのセッションを閉じることなど（issue #1363 の「範囲外」）。
- **マシン全体でテストの実行を 1 本ずつにするロック:** 本書の変更の効果を測った後、まだ足りなければ別の issue にする（issue #1363 の「範囲外」）。
- **`-v` の扱い:** タスク 0155（[#1356](https://github.com/isseis/yt2column/issues/1356)）が決める。本書は `-v` の有無を要件にしない。
- **ブラウザ拡張のテスト:** 対象は Go のテストだけである。

## 3. 機能要件 (Functional Requirements)

本章で「`make test` のフラグ」は、`make test` が最初に走らせる `go test` の、パッケージ以外の引数を指す。

### 3.1. 機能一覧

#### F-001: 手元のテストの実行経路を既定で `-race` なしにする

`make test`、pre-commit の `go-test` フック、`make doc-guard`、`make test-product`、`make test-dev` を `-race` なしにする。`make test` と同じフラグで走らせる関係は保つ。

**Acceptance Criteria**:

- **AC-01**: `make test` は、最初に `./...` を `-race` なしの `go test` で走らせる。そのフラグは `-tags test` を持つ。その後に `make test-parse-norace` を走らせる。
- **AC-02**: `.pre-commit-config.yaml` の `go-test` フックの `entry` は、`tools/without-git-exec-path.sh` の後に、`make test` の最初の `go test` コマンド（`go test`、`make test` のフラグ、`./...`）をそのまま続けたものに等しい。フックのほかのフィールドは変わらない。
- **AC-03**: `make doc-guard` の `go test` のフラグは `make test` のフラグに等しく、`-race` を持たない。走らせるパッケージは変わらない。
- **AC-04**: `make test-product` と `make test-dev` の `go test` のフラグは `make test` のフラグに等しく、`-race` を持たない。`make test-product` は今と同じく、その後に `make test-parse-norace` を走らせる。
- **AC-05**: CI 側の実行経路は変わらない。`.github/workflows/ci.yml` の変更前からの差分はない。`make test-product-ci`・`make test-dev-ci` の `go test` のフラグは `-tags test`・`-race`・`-count=1` を持ち、`make test-ci` の `go test` のフラグは `-tags test`・`-race`・`-count=1` を持ち、`./...` を走らせる。`make doc-guard-ci` の `go test` のフラグは `-race` を持たない。

#### F-002: `-race` 付きの全体の実行を明示して走らせる `make test-race` を設ける

**Acceptance Criteria**:

- **AC-06**: `make test-race` は、`go test` を 1 回だけ走らせる。そのフラグは、`make test` のフラグに `-race` を 1 つ足したものであり、パッケージは `./...` である。`make test-parse-norace` は走らせない。
- **AC-07**: `make test-race` の終了コードは、それが走らせた `go test` の終了コードに従う。テストが 1 つでも失敗すれば 0 以外で終わり、すべて通れば 0 で終わる。
- **AC-08**: 2 つの goroutine が同期せずに同じ変数に書くテストを一時的に加えた作業ツリーで、`make test-race` は 0 以外で終わり、その出力に `WARNING: DATA RACE` の行が含まれる。同じ作業ツリーで、そのテストのパッケージを `make test` のフラグで走らせても、データ競合の報告は出ない。確認の後、一時的なテストは削除し、コミットしない。

#### F-003: フラグの関係をガードのテストで固定する

**Acceptance Criteria**:

- **AC-09**: `make test` に含まれる Go のテストは、次のいずれかが成り立たないときに失敗する。
  - `make test` のフラグが `-tags test` を持ち、`-race` を持たない（AC-01）。
  - pre-commit の `go-test` フックが AC-02 の形である。
  - `make doc-guard`、`make test-product`、`make test-dev` のフラグが `make test` のフラグに等しい（AC-03、AC-04）。
  - `make test-race` が AC-06 の形である。
  - `make test-product-ci`、`make test-dev-ci`、`make test-ci` のフラグが AC-05 の引数を持ち、`make doc-guard-ci` のフラグが `-race` を持たない。
- **AC-10**: AC-09 のテストのパッケージは、CI の `doc-guard` ジョブが走らせるパッケージ（`Makefile` の `DOC_GUARD_PKGS`）に含まれる。

#### F-004: `internal/fixprguard` のテストのメモリ使用量を調べて減らす

**Acceptance Criteria**:

- **AC-11**: `03_implementation_plan.md` の記録に、`internal/fixprguard` のテストを `-race` 付きで走らせたときのメモリ使用量の調査の結果がある。結果は、トップレベルのテスト関数ごと（またはテスト関数をまとめた組ごと）に走らせたときの最大常駐サイズと、使用量の大きいテストとその原因（大きな入力を抱えたままにしている、`t.Parallel` で並列に走るテストのメモリが重なっている、など）を挙げる。
- **AC-12**: AC-11 で挙げた原因それぞれについて、テストのコードを変えて減らしたか、減らさなかったかと、減らさなかった理由が記録にある。本体のコードを変えないと減らせない原因については、そのために作った issue へのリンクがある。
- **AC-13**: F-004 による `internal/fixprguard` の変更は、`_test.go` のファイルと、ビルドタグ `test` を持つテストでだけビルドされるファイルに限られる。`git diff` で、それ以外の `internal/fixprguard` と `cmd/fixprguard` のファイルに差分がない。
- **AC-14**: F-004 で変えたテストは、変える前と同じものを検出する。変えたテストそれぞれについて、そのテストが確かめるコードを壊したときに失敗することを実際に壊して確かめ、その結果を `CLAUDE.md` の「Every test must be able to fail for its stated reason」に従ってコミットメッセージに書く。テストを削除したときは、`CLAUDE.md` の「Deleting a test is a claim that must be checked」に従い、削除だけのコミットで `make coverage-compare` を通す。
- **AC-15**: F-004 の変更の後の `internal/fixprguard` のテストを `-race` 付きで走らせたときの最大常駐サイズは、変更の前の値を超えない（AC-16 の計測で比べる）。

#### F-005: 変更の効果を測って記録する

**Acceptance Criteria**:

- **AC-16**: `03_implementation_plan.md` の記録に、変更の前と後のそれぞれについて、次の 4 つの組み合わせの最大常駐サイズ（テストのバイナリのうち最大のもの）と実時間がある。
  - `internal/fixprguard` を `-race` 付きで走らせたとき
  - `internal/fixprguard` を `-race` なしで走らせたとき
  - 全体（`./...`）を `-race` 付きで走らせたとき
  - 全体（`./...`）を `-race` なしで走らせたとき
- **AC-17**: AC-16 の記録は、測ったコミットの ID、マシンの OS・コア数・物理メモリ、走らせたコマンド、テストの結果のキャッシュを使わなかったこと、そして測ったときにほかの worktree のテストが走っていなかったことを書く。

#### F-006: 文書と ADR を更新する

**Acceptance Criteria**:

- **AC-18**: `CLAUDE.md` の「Test Commands」は、`make test`・pre-commit の `go-test` フック・`make doc-guard`・`make test-product`・`make test-dev` が `-race` なしで走ること、`make test-race` が何を走らせ、いつ走らせるか（並行処理を変えたときなどに明示して走らせ、手順の義務ではなく、マージの前の検出は CI が行うこと）、そして CI のテストのジョブが `-race` 付きであることを述べる。「Development Notes」の pre-commit の `go test` の記述も、それと食い違わない。`make test-parse-norace` の項の、`make test` の `-race` 付きの実行に触れる記述も、実装の後の状態と食い違わない。
- **AC-19**: 実装の PR がマージされた時点で、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定は本書の決定と一致し、決定 2 の食い違いの記述は外されている。`-race` の扱いについて、実装の後の状態と食い違う記述が、ほかの ADR に残っていない。
- **AC-20**: すべての変更の後、`make test` と `make lint` が通り、PR の CI の製品側と開発側のテストのジョブ（`-race` 付き）が通る。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- 手元のテストの実行経路から `-race` を外すことで、1 回あたりのメモリと CPU が減ることを期待する。期待する量は数値の目標として置かず、AC-16 の計測で実際の量を記録する。
- `make test`、pre-commit の `go-test` フック、`make doc-guard` の間のビルドキャッシュとテストの結果のキャッシュの共有は、今と同じ条件で成り立つ（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の「結果」）。フラグの関係は AC-09 が固定する。
- `make test-race` は `make test` と別のフラグで走るので、`make test` の結果のキャッシュを使わない。`make test-race` を走らせると、`-race` 付きのビルドとテストを全パッケージでやり直す。これは明示して走らせるときの代償として受け入れる。

### 4.2. セキュリティ (Security)

- N/A: 外部コマンド `yt-dlp` の呼び出し、API キーの扱い、キャッシュディレクトリへの読み書き、ネットワークへの送信、信頼できないテキストの埋め込みのいずれも行わず、`docs/dev/security.md` の適用の条件に当たらない。`internal/fixprguard` の変更はテストのコードに限るので（AC-13）、開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）の振る舞いは変わらない。
- 信頼できない入力: N/A。本書の要件は、外部から来る値を新しく読まない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- データ競合の検出は、CI の製品側と開発側のテストのジョブが `-race` 付きで行う（AC-05）。手元で `-race` なしにしても、マージの前に `-race` 付きの実行を経ない PR はない。CI がスキップするのは、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) と [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の判定でテストのジョブを走らせない変更だけで、その扱いは変わらない。
- 代償として、データ競合に気付く時点が、手元の確認から PR の CI に移る。

### 4.4. 互換性 (Compatibility)

- macOS と Linux（CI の `ubuntu-latest`）の両方で、`make test`・`make test-race`・`make lint`・ガードのテストが通る。
- 最大常駐サイズの計測（AC-16）は、計測した開発者のマシン（macOS）の値でよい。

### 4.5. 保守性 (Maintainability)

- ガードのテストは、`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」に従い、`Makefile` と `.pre-commit-config.yaml` の値だけを確かめ、文書の文の中身を確かめない。
- AC-09 のガードは、フラグを文字列のまま固定せず、`make test` のフラグとの関係で確かめる。タスク 0155 が `-v` を外しても、ガードのテストを変えずに済むようにするためである。

## 5. 制約条件 (Constraints)

- `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」と `CLAUDE.md` に従う。
- [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) のうち、本書が変えない決定（`make deadcode`、パーサの時間の期限、線形時間のテストの時間比、`-race` 付きのビルドでの確認の継続と入力の大きさ、pre-commit の `go-test` フックの `PATH`）を壊さない。`-race` と `!race` のビルドタグで分けたテストのファイル（`internal/transcript/copied_format_race_test.go` など）は、手元の `make test` では `!race` の側が、CI と `make test-race` では `race` の側が走る。
- `make test-parse-norace` のレシピと、それを確かめる `internal/transcript/makefile_test.go`・`internal/publisher/makefile_test.go` のガードのテストの契約を壊さない。
- タスク 0155（[#1356](https://github.com/isseis/yt2column/issues/1356)）と同じ行（`Makefile` の `test` のレシピ、`.pre-commit-config.yaml` の `go-test` フック、`internal/devguard` のテスト、`CLAUDE.md`、ADR-0038）を変える。後に `main` へ入る方が、先に入った変更を取り込んで合わせる。
- Go のテストのコードのコメント・識別子・文字列リテラルは英語で書く（`CLAUDE.md` の「Go Idioms」）。

## 6. 用語集 (Glossary)

- 用語は `docs/translation_glossary.md` に統一する。
- **`make test` のフラグ:** `make test` が最初に走らせる `go test` の、パッケージ以外の引数（§3 の冒頭）。
- **最大常駐サイズ:** プロセスが実行中に使った物理メモリの最大値（maximum resident set size）。macOS では `/usr/bin/time -l` が `maximum resident set size` として出す。
- **データ競合:** 2 つ以上の goroutine が同期せずに同じメモリに触れ、少なくとも 1 つが書き込むこと。`-race` 付きのビルドの検出器が報告する。
