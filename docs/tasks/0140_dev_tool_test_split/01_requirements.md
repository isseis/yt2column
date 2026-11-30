# 要件定義書：製品の側と開発の側のテストの分離

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Process | `full` |
| Created | 2026-11-30 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、Go のテストを製品の側と開発の側に分け、CI が PR の変更の影響する側のテストだけを走らせるための要件を定める。あわせて、開発プロセスのテストを `cmd/yt2column` から製品のコードを取り込まないパッケージへ移すことと、片側だけを走らせる make のターゲットを定める。

**背景:**

`origin/main`（`c33f3a53`）の時点で、Go のテストは製品と開発ツールの区別なく 1 つにまとまっている。

- **CI の変更の分類が 2 つの側を区別しない。** `check-changes` ジョブは、`*.md`・`docs/`・`.claude/`・`LICENSE` 以外のファイルが変わると `has-code-changes=true` にし（`.github/workflows/ci.yml:44-57`）、`Test` ジョブが `make test-ci`、つまり `go test ./...` の全体を走らせる（`.github/workflows/ci.yml:150-172`、`Makefile:99-101`）。`extension/` だけを変えた PR でも、Go の全体のテストと lint が走る。拡張のジョブだけは、記事生成モジュールが依存するパッケージのディレクトリで分けている（`.github/workflows/ci.yml:59-80`、`extension/scripts/wasm-dep-dirs.sh`、`extension/scripts/has-extension-changes.sh`）。
- **`cmd/yt2column` に開発プロセスのテストが同居する。** CLI のパッケージ `cmd/yt2column` に、`.claude/commands/_lib/` のスクリプトを走らせるテスト（`review_records_test.go`・`high_review_decision_test.go`・`adr_candidates_docs_test.go`・`cross_check_state_docs_test.go`）や、手順書・ADR・タスクの記録・`.claude/settings.json`・`make deadcode` のターゲット・手元の git を確かめるテストがある。issue #1181 のコメントの計測（`5bba819a`、macOS arm64、12 コア、各 1 回）では、パッケージ全体の CPU 351 コア秒のうち、スクリプトを走らせる 4 つのファイルが約 320 コア秒（91%）を占め、CLI 本体のテストは 2% 未満だった。
- **製品のコードを変えるたびに、スクリプトのテストも走り直す。** `cmd/yt2column` は製品のコードのほぼすべてに依存する（`go list -deps ./cmd/yt2column`）。そのため、製品のコードをどこか変えると、Go のテスト結果キャッシュが無効になり、約 320 コア秒のスクリプトのテストも走り直す（issue #1181 のコメント）。
- **今、`.claude/` だけを変えた PR でスクリプトのテストが走るのは `doc-guard` だけである。** `.claude/` は CI の分類で非コードであり（`.github/workflows/ci.yml:49`）、`internal/ciskip` の非コードの規則も同じである（`internal/ciskip/git.go:196-201`）。スクリプトのテストが `.claude/` の変更で走るのは、`doc-guard` ジョブがすべての PR で `cmd/yt2column` を走らせているからである（`.github/workflows/ci.yml:277-291`）。
- **パッケージのディレクトリの下の `.md` は非コードになる。** 上の分類は拡張子 `.md` をどこでも非コードとするので、`internal/publisher/testdata/golden/`・`internal/chief/testdata/plans/`・`cmd/yt2column/testdata/review_records/` などの `.md` のテストデータだけを変えた PR では、そのパッケージのテストが CI で走らない（`git ls-files` で、`cmd/`・`internal/`・`prompts/` の下の `.md` は 115 個ある）。
- **実際の依存は疎である。** 製品のコマンド（`cmd/yt2column`・`cmd/yt2column-extjob`・`cmd/yt2column-wasm`・`cmd/yt2column-wasm-dev`）と開発ツールのコマンド（`cmd/chief`・`cmd/ciskip`・`cmd/coveragecompare`・`cmd/fixprguard`・`cmd/mergepr`・`cmd/numreserve`）がともに依存する内部パッケージは `internal/strictjson`・`internal/cachelock`・`internal/signalrun` の 3 つだけである（`go list -deps`、2026-11-30）。

対応 issue: [#1181](https://github.com/isseis/yt2column/issues/1181)（前提: [#1166](https://github.com/isseis/yt2column/issues/1166)・[#1167](https://github.com/isseis/yt2column/issues/1167)・[#1168](https://github.com/isseis/yt2column/issues/1168)・[#1169](https://github.com/isseis/yt2column/issues/1169)・[#1205](https://github.com/isseis/yt2column/issues/1205)・[#1207](https://github.com/isseis/yt2column/issues/1207)、いずれも完了済み。関連: [#1208](https://github.com/isseis/yt2column/issues/1208)・[#1238](https://github.com/isseis/yt2column/issues/1238)（タスク 0139））

**本書の記述範囲:** 本書は、変更の分類の規則、各ジョブが走る条件と走らせるもの、`internal/ciskip` との整合、テストの移動とその確かめ、make のターゲット、文書と ADR の更新を定める。各テストの移し先のパッケージ、分類を実装する場所と方法、ジョブとターゲットの名前は `02_architecture.md` で決める。

**issue #1181 で決めたこと:**

- **同じリポジトリと同じ `go.mod` のまま論理的に分ける:** `go.mod` やリポジトリは分けない。`internal/strictjson` などを共有する費用と、`deadcode`・`coverage-compare`・`doc-guard`・プロトコル番号の管理への影響が大きいためである。
- **開発プロセスのテストを `cmd/yt2column` から切り出す:** CLI 本体に関係しない開発プロセス・スクリプト・手順書のガードのテストを、専用のパッケージへ移し、`doc-guard` の対象のパッケージも合わせて直す。製品のテストと開発ツールのテストを分けるためである。
- **CI の分類を 3 つに分ける:** `check-changes` で、製品の Go、開発ツールの Go、ブラウザ拡張（`extension/`）への影響を、変更したファイルと `go list -deps` に基づく依存のグラフで判定する。`extension/scripts/wasm-dep-dirs.sh` と同じ仕組みである。
- **テストのジョブを側ごとにする:** `extension/` だけの変更では Go のテストを走らせず、製品の側と開発ツールの側でそれぞれ必要なテストのジョブだけを走らせる。
- **フェイルセーフ:** 共有のパッケージ（`internal/strictjson` など）やビルドの設定のファイル（`go.mod`・`Makefile`・`.golangci.yml`・`.github/workflows/*` など）を変えたとき、依存の列挙に失敗したときは、両方の側を走らせる。
- **`internal/ciskip` との整合:** `internal/ciskip` のスキップの判定と、既存のガードのテストとの整合を保つ。
- **make のターゲット:** 全体を走らせる `make test` を残し、ローカルで片側だけを走らせるターゲットを用意する。
- **完了の条件:** issue の「完了条件」の 5 項目。本書では F-002・F-004・F-007 の受け入れ基準になる。

**要件定義の際に決めたこと（2026-11-30）:**

- **進め方:** フルプロセス（`full`）をとる。変更は CI・`internal/ciskip`・Makefile・テスト・文書にまたがり、新しい分類の仕組みを作り、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) の決定を変えるためである。人がこの推奨のとおりに選んだ。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
- **除外の判断:** シンプルプロセスの除外に当たる疑いがあると判断した。信頼の境界を守るガードのテスト（`fixprguard` の呼び出しの箇所と、メンションの確かめ。`cmd/yt2column/fixpr_docs_test.go`・`cmd/yt2column/review_mention_docs_test.go`）を移すので、それが走る場所と条件が変わり、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の境界に影響しうる。疑いがあるときは除外と判断する規則に従った。CI のジョブは今と同じアクションを同じ版で使い、外部の依存は足さない。ADR: なし。
- **スクリプトのテストは `.claude/` の変更で開発の側として走らせる:** 移したスクリプトのテストを `doc-guard` に入れず、`.claude/` の下のファイル（`.md` を含む）の変更を開発の側の変更として扱う。`internal/ciskip` も `.claude/` を非コードとしない。スクリプトのテストが読むのは `.claude/commands/` のスクリプトと文書なので、その変更で走れば足り、製品だけの PR では約 240 コア秒のスクリプトのテストを省ける。`doc-guard` に入れる案は、ciskip を変えずに済むが、製品だけの PR でもスクリプトのテストが走り、完了の条件の 1 つ目を満たさない。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) を作り、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) を更新する（ADR-0054 の非コードの規則を変えるため）。
- **lint はどちらかの Go の側の変更で走らせる:** lint のジョブ（golangci-lint・`go vet -tags integration`・`make wasm-check`・`go mod tidy` の確かめ）は、製品の側と開発の側のどちらかのテストのジョブが走るときに、1 つのジョブとして全体を走らせる。`extension/` だけの変更と非コードだけの変更では走らせない。golangci-lint はモジュールの全体を 1 回で見るので、側ごとに分けても条件の分岐が増えるだけである。今のまま `extension/` だけの変更でも走らせる案は、完了の条件の趣旨に合わない。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **make のターゲットは手元用と CI 用を足す:** 側ごとに、手元で走らせるターゲットと CI のジョブが走らせるターゲットを足し、CI はそれを呼ぶ。CI はどのみち側ごとのパッケージの一覧を要るので、その一覧を Makefile で手元と CI が共有する。テスト結果キャッシュがあれば手元のターゲットは要らないという見方もあるが（issue #1181 のコメント）、片側だけを手元で確かめられる利点が上回ると判断した。[タスク 0139](https://github.com/isseis/yt2column/issues/1238) が文書ガードで採るのと同じ形である。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md)。
- **パッケージのディレクトリの下のファイルは `.md` でもその側の変更とする:** 拡張子が `.md` でも、Go のパッケージのディレクトリの下にあるファイルは、そのパッケージの変更として扱う。`internal/ciskip` の非コードの規則もそろえる。パッケージのテストが読むテストデータの変更でテストが走らない、今の押し漏れを直すためである。issue はこれを求めていないが、ディレクトリで分類する仕組みでは自然に直り、ciskip の非コードの規則はどのみち `.claude/` のために変えるので、ここで合わせる。ADR: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) と [ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)。
- **ADR の扱い:** 分類の規則・フェイルセーフ・開発プロセスのテストの置き場所を新しい [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) に置く。ADR-0054 の主題は、親コミットで CI を通った後の文書だけのコミットでのスキップであり、通常の分類とは主題が違うためである。[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) は、非コードの規則と、親コミットで通過を求めるジョブの一覧を変えるので更新する。[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) は、`-race` 付きの実行経路の 1 つである CI の `Test` ジョブが側ごとの 2 つのジョブになるので更新する。[ADR-0016](../../dev/adr/0016-document-test-policy.md) は、文書を読むガードを `doc-guard` ですべての PR に走らせる決定が変わらず、対象のパッケージの一覧だけが変わるので、変えない。人がこの判断のとおりに選んだ。
- **移動はテストの名前の一致と `coverage-compare` で確かめる:** モジュールの全体のテストの関数の名前の集合が移動の前後で同じであることと、移動のコミットで `make coverage-compare` が PASS することを確かめる。移動は削除ではないが、`cmd/yt2column` からテストを除くので、`CLAUDE.md` の「Testing Strategy」の「Deleting a test is a claim that must be checked」の確かめを当てはめ、issue の完了の条件の「カバレッジが維持されている」を確かめるためである。ADR: なし（確かめの手段の選択はこのタスクの中で閉じる）。
- **完了の条件の「開発ツール群のテスト」から `doc-guard` を除く:** 製品だけの PR でも、`doc-guard` は `cmd/chief`・`internal/chief` などの開発ツールの文書ガードを走らせ続ける。issue は `doc-guard` を残して対象を直すとしており、文書を読むガードをすべての PR に走らせる [ADR-0016](../../dev/adr/0016-document-test-policy.md) の決定も変えないためである。完了の条件は、`doc-guard` の外のジョブと、`doc-guard` がスクリプトのテストを走らせないことで確かめる（F-004）。ADR: なし（issue の条件の読み方で、決定を変えない）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- PR の CI で、変更が影響しない側の Go のテストを走らせないようにする。
- 判定できない変更と判定の失敗では、両方の側を走らせ、テストの押し漏れを生まないようにする。
- 開発プロセスのテストを製品のコードを取り込まないパッケージへ移し、製品のコードを変えてもそのテスト結果キャッシュが効くようにする。

### 2.2. スコープ (In Scope)

- `.github/workflows/ci.yml` の `check-changes` の分類と、Go のテストのジョブと lint のジョブの条件と中身。
- `internal/ciskip` の非コードの規則と、親コミットで通過を求めるジョブの一覧。`cmd/ciskip` とそのガードのテスト（`internal/ciskip/workflow_pin_test.go`）を含む。
- `cmd/yt2column` の開発プロセスのテストの移動と、`doc-guard` の対象のパッケージの更新。
- 側ごとの手元用と CI 用の make のターゲット。
- `CLAUDE.md`・[package_reference.md](../../dev/conventions/package_reference.md) など、テストの置き場所・コマンド・ジョブを書いた文書の更新。
- [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) の作成、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)・[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)・[ADR の索引](../../dev/adr/README.md) の更新（本 PR で行う）。

### 2.3. スコープ外 (Out of Scope)

- **`go.mod` の分割とリポジトリの分割:** issue #1181 で対象外とした。
- **パッケージごとの細かさで CI のテストを選ぶこと:** issue はジョブを側ごとにするとしている。側のジョブは、走るときにその側の全体を走らせる。
- **拡張のジョブが走る条件:** 今の `has-extension-changes.sh` と `wasm-dep-dirs.sh` の判定のまま変えない（AC-09）。
- **`doc-guard` と `secret-scan` をすべての PR で走らせること:** 変えない（[ADR-0016](../../dev/adr/0016-document-test-policy.md)、[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)）。
- **`make test` の振る舞い:** 全体を走らせる今のレシピのまま変えない（AC-25）。pre-commit の `go-test` フックも変えない。
- **テストそのものの高速化:** git と bash の起動の削減は [#1208](https://github.com/isseis/yt2column/issues/1208) で別に進める。
- **`make deadcode` を CI で走らせること:** [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) のとおり手元だけのままにする。
- **`.gitignore` だけの変更で拡張の node のテストが走らないこと:** `CLAUDE.md` の「Development Notes」が述べる既存の制限で、拡張のジョブの条件に属するので扱わない。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 変更したファイルの分類

`check-changes` は、PR の変更したファイルの 1 つ 1 つを、製品の側、開発の側、両方の側、非コードのどれに当たるかで分類する。各側のテストのジョブは、その側に当たるファイルが 1 つでもあれば走る。用語は §6 で定める。

**Acceptance Criteria**:
- **AC-01**: 製品の側のパッケージのテストのビルドが依存するモジュール内のパッケージ（そのパッケージ自身を含む）のディレクトリの下のファイルを変えた PR では、製品の側のテストのジョブが走る。開発の側についても同じである。両方の側のパッケージのテストが依存するパッケージ（`internal/strictjson` など）のディレクトリの下のファイルでは、両方が走る。ディレクトリの下にはサブディレクトリを含み、ディレクトリの境界で比べる（`internal/llm/` は `internal/llmx/a.go` に当たらない）。
- **AC-02**: `.claude/` の下のファイルを変えた PR では、拡張子にかかわらず（`.md` を含む）、開発の側のテストのジョブが走る。`.claude/` の下のファイルだけを変えた PR では、製品の側のテストのジョブは走らない。
- **AC-03**: Go のパッケージのディレクトリの下のファイルは、拡張子が `.md` でも、AC-01 のとおりそのパッケージの側の変更になる。例えば `internal/publisher/testdata/golden/` の下の `.md` だけを変えた PR では、製品の側のテストのジョブが走る。
- **AC-04**: 次のファイル（非コード）だけを変えた PR では、どちらの側のテストのジョブも lint のジョブも走らない。Go のパッケージのディレクトリの下にも `.claude/` の下にもない `*.md`、`docs/` の下のファイル、`LICENSE`。`docs/` の下にある Go のファイル（タスクの `_checks/`）もここに入る。
- **AC-05**: AC-01 から AC-04 のどれにも当たらないファイルを変えた PR では、両方の側のテストのジョブが走る。`go.mod`・`go.sum`・`Makefile`・`.golangci.yml`・`.github/workflows/` の下のファイル・`.pre-commit-config.yaml`・リポジトリの直下の `testdata/` の下のファイル・`tools/` の下のファイルと、HEAD でパッケージのディレクトリでなくなったディレクトリの下のファイル（パッケージを消した場合）は、これに当たる。
- **AC-06**: 依存の列挙（`go list`）が失敗したとき、ディレクトリを 1 つも返さないとき、リポジトリの外のディレクトリを返したとき、または変更したファイルの一覧を読めないときは、両方の側のテストのジョブと lint のジョブが走る。このとき `check-changes` ジョブは失敗しない。
- **AC-07**: 名前を変えたファイルは、元の名前と新しい名前の両方で分類する。タブや改行などの制御文字を含むパスも、切らず、直さず、そのままのパスとして分類する。
- **AC-08**: 開発ツールのコマンドが依存せず、製品のコマンドも依存しないパッケージ（テストだけが使う補助のパッケージなど）のディレクトリの下のファイルを変えた PR では、そのパッケージをテストで使う側のジョブが走る。どちらの側のテストも使わないパッケージでは、両方の側のジョブが走る。
- **AC-09**: 拡張のジョブが走るかの判定は、変更の前と同じ変更の集合に対して、変更の前と同じ結果を返す。

#### F-002: CI のテストのジョブと lint のジョブ

**Acceptance Criteria**:
- **AC-10**: 製品の側のテストのジョブは、製品の側のすべてのパッケージのテストを `-race` 付き、テスト結果キャッシュを使わず（`-count=1`）に走らせ、続けて `make test-parse-norace` と `make build` を走らせる。
- **AC-11**: 開発の側のテストのジョブは、開発の側のすべてのパッケージのテストを `-race` 付き、テスト結果キャッシュを使わず（`-count=1`）に走らせる。
- **AC-12**: `go list ./...` が列挙するどのパッケージも、少なくとも一方の側のテストのジョブのパッケージの一覧にある。
- **AC-13**: lint のジョブは、どちらかの側のテストのジョブが走る PR で走り、どちらも走らない PR では走らない。走らせる確かめ（golangci-lint、`go vet -tags integration ./...`、`make wasm-check`、`go mod tidy` の確かめ）は今と同じである。
- **AC-14**: `extension/` の下のファイルだけを変えた PR では、どちらの側のテストのジョブも lint のジョブも走らず、拡張のジョブは走る。
- **AC-15**: 製品の側に当たるファイル（AC-01・AC-03）だけを変え、開発の側にも両方の側（AC-05）にも当たるファイルを変えていない PR では、開発の側のテストのジョブは走らない。
- **AC-16**: 開発の側に当たるファイル（AC-01・AC-02・AC-03）だけを変え、製品の側にも両方の側にも当たるファイルを変えていない PR では、製品の側のテストのジョブは走らない。
- **AC-17**: `doc-guard` ジョブと `secret-scan` ジョブは、変更の分類にかかわらず、すべての PR で走る。

#### F-003: `internal/ciskip` との整合

`internal/ciskip` は、親コミットで CI を通った PR の、文書だけの追加のコミットで重いジョブを省く（[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)）。

**Acceptance Criteria**:
- **AC-18**: `internal/ciskip` が非コードと判断するパスは、AC-04 の非コードのパスと同じである。`.claude/` の下のファイルと、Go のパッケージのディレクトリの下の `.md` は、非コードにならない。
- **AC-19**: `internal/ciskip` がスキップを認めるのは、親コミットの CI で、`check-changes` が `success` であり、両方の側のテストのジョブ・lint のジョブ・拡張のジョブのすべてが `success` または `skipped` で終わったときだけである。どれか 1 つでもその CI の実行のジョブの一覧にないときは、スキップしない。
- **AC-20**: AC-18 と AC-19 のほかの `internal/ciskip` の振る舞い（入力の検証、フォークの PR の除外、手動の再実行、`main` が進んでいないことの確かめ、`ci-base-sha` の記録）は変わらない。

#### F-004: 開発プロセスのテストの移動

**Acceptance Criteria**:
- **AC-21**: 移動の後の `cmd/yt2column` には、CLI と製品のコードを動かすテストと、製品の文書を製品のコードの値と照合するテストだけが残る。スクリプトのテストと、手順書・ADR・タスクの記録・`.claude/settings.json`・`make deadcode` のターゲット・手元の git の環境を確かめるテストは、開発の側のパッケージへ移る。
- **AC-22**: 移したテストのパッケージのテストのビルドは、製品の側だけのパッケージ（開発の側の何も依存しない、製品の側のパッケージ）に依存しない。
- **AC-23**: `doc-guard` ジョブが走らせるパッケージのテストは、スクリプトのテストを含まない。`doc-guard` ジョブの外で走るテストが、自分のテストのビルドが依存するパッケージのディレクトリの外で読むリポジトリのファイルは、すべて `.claude/` の下にあるか、AC-05 で両方の側に当たるファイルである。
- **AC-24**: 変更の前に `doc-guard` ジョブが走らせていたテストのうち、スクリプトのテストを除くすべてを、変更の後も `doc-guard` ジョブが走らせる。
- **AC-25**: モジュールの全体のテストの関数（`Test` で始まるトップレベルの関数）の名前の集合は、移動の前と後で同じである。
- **AC-26**: 移動のコミットで、その親を BASE とする `make coverage-compare` の最後の行が `coverage-compare: PASS` である。その出力は、`CLAUDE.md` の「Testing Strategy」の「Deleting a test is a claim that must be checked」のとおり、移動のコミットのメッセージと PR の説明に残る。
- **AC-27**: 移動の後、`make test` を走らせ、製品の側だけのパッケージのファイルを 1 つ変えて、`go test -tags test -race -v ./...` をもう一度走らせると、移したテストのパッケージはすべてテスト結果キャッシュを使う（`(cached)` と出る）。

#### F-005: make のターゲット

**Acceptance Criteria**:
- **AC-28**: `Makefile` の `test` のレシピの差分はない。
- **AC-29**: 製品の側と開発の側のそれぞれに、手元用のターゲットがある。各ターゲットは、その側のパッケージを、`make test` の 1 つ目の `go test` コマンドと同じフラグで走らせる。
- **AC-30**: 製品の側と開発の側のそれぞれに、CI 用のターゲットがあり、CI の各側のテストのジョブはそれを呼ぶ。各ターゲットは AC-10 と AC-11 のフラグで走らせる。手元用と CI 用のターゲットは、同じ側では同じパッケージの一覧を使う。
- **AC-31**: `CLAUDE.md` の「Test Commands」に、AC-29 と AC-30 のターゲットの項目がある。各項目は、走らせるパッケージ（どちらの側か）とフラグの選び方と使う場面を述べる。

#### F-006: 文書の更新

**Acceptance Criteria**:
- **AC-32**: `doc-guard` の対象のパッケージの一覧の正本（本タスクの実装の時点で [タスク 0139](https://github.com/isseis/yt2column/issues/1238) が入っていれば `Makefile` の `DOC_GUARD_PKGS`、入っていなければ `.github/workflows/ci.yml` と `CLAUDE.md` の「Development Notes」）は、AC-24 のテストを持つすべてのパッケージを挙げる。
- **AC-33**: テストの置き場所をパッケージで名指す文書（`CLAUDE.md` の `TestGitIsNotXcrunStub` の項など）は、移した後のパッケージを名指す。新しいパッケージには [package_reference.md](../../dev/conventions/package_reference.md) の行がある。
- **AC-34**: `CLAUDE.md` の「Development Notes」と「Commands」が述べる CI のジョブ（`Test` ジョブと、`check-changes` が非コードとする範囲）の説明は、変更の後のジョブと分類を述べる。

#### F-007: ADR と完了の確かめ

**Acceptance Criteria**:
- **AC-35**: [ADR-0057](../../dev/adr/0057-product-dev-test-split.md) が `有効` で、決定に、同じ `go.mod` のまま論理的に分けること、依存のグラフで 2 つの側に分けること、`.claude/` を開発の側とすること、パッケージのディレクトリの下のファイルを `.md` でもその側とすること、判定できない変更と失敗で両方を走らせること、lint をどちらかの側の変更で走らせること、側ごとの手元用と CI 用のターゲット、開発プロセスのテストを製品のコードを取り込まないパッケージに置くことがある。[ADR の索引](../../dev/adr/README.md) に行がある。
- **AC-36**: [ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md) の決定は、非コードの規則が AC-18 のとおりであることと、親コミットで通過を求めるジョブが AC-19 のとおりであることを述べ、経緯に本タスクの項目がある。[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) の決定は、CI の `-race` 付きの実行経路が側ごとの 2 つのテストのジョブであることを述べ、経緯に本タスクの項目がある。実装を終えた後、両方の ADR の決定の下に、#1181 を指す食い違いの文は残っていない。
- **AC-37**: すべての変更の後、`make test`・`make lint`・`make deadcode`・`make ext-check` が通る。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- 数値の目標は設けない。issue #1181 の完了の条件は、どのテストを走らせないかで述べており、時間では述べていないためである。
- 見込み（issue #1181 のコメント、1 回の計測）: 製品のコードを変えた後の手元の `cmd/yt2column` は、CLI 本体のテストの約 17 秒まで縮む。これは AC-27 のキャッシュの性質から来るもので、本書は時間を保証しない。
- 両方の側が走る PR では、共有のパッケージのテストが 2 つのジョブで走ることがある。この重複は受け入れる。

### 4.2. セキュリティ (Security)

- **`docs/dev/security.md` の適用:** 条件付きのガイドの条件（`yt-dlp` の起動、API キー、キャッシュのディレクトリ、LLM の API への送信、信頼できないテキストのプロンプトや記事への埋め込み）のどれにも当たらないので、N/A とする。
- **CI の権限:** ワークフローの権限は広げない。`actions: read` と `checks: read` は今のとおり `check-changes` ジョブだけに付け、書き込みの権限は付けない（[ADR-0054](../../dev/adr/0054-ci-skip-doc-only-commit.md)）。新しいアクションを足さず、アクションの版も変えない。
- **信頼できない入力の境界（変更したファイルのパス）:** パスは PR の作者が決められる値である。
  - **受け入れる形:** NUL で区切ったパスの並び。パスの中の制御文字はそのまま持ち、切らず、直さない（AC-07）。
  - **拒否:** 空のパス、NUL で終わらない並び、読み取りの失敗は、両方の側を走らせる（AC-06）。`internal/ciskip` では、今のとおりスキップしない `Reason` に写す。
  - **比べ方:** ディレクトリの境界で比べる（AC-01）。パスを正規化（`..` の解決、大文字と小文字の同一視、Unicode の正規化）してから比べない。
- **信頼できない入力の境界（`go list` の出力）:** 受け入れる形は、リポジトリのルートの下の絶対パスのディレクトリの、1 行に 1 つの並びである。リポジトリの外のディレクトリ、空の出力、`go list` の失敗は、両方の側を走らせる（AC-06）。
- **信頼の境界のガードのテスト:** `fixprguard` の呼び出しの箇所とメンションの確かめのテスト（`CLAUDE.md` の「Testing Strategy」が例外として残す、エージェントが信頼の境界で走らせるコマンドのテスト）は、移した後も、変更の前に走っていたすべての PR で走る（AC-23・AC-24）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- 分類の失敗は、CI を止めず、両方の側を走らせる方に倒す（AC-06）。
- 新しいパッケージを足したとき、どちらの側にも分類されなければ両方の側が走り（AC-08）、黙って走らないことはない。

### 4.4. 互換性 (Compatibility)

- 開発ツールのプロトコル番号と契約は変えない。`cmd/ciskip` は CI 専用ツールで、プロトコル番号を持たない。
- `mergepr` と `/runpr` は、CI のチェックが `SUCCESS` か `SKIPPED` であることを求めるので（`internal/ghci`）、走らないジョブがあっても今のとおりマージできる。ジョブの名前が変わる場合の、GitHub の必須のステータスチェックの設定との整合は設計で扱う（`design_handoff.md` の H-03）。

### 4.5. 保守性 (Maintainability)

- 開発ツールのコマンドを足すときは、その側の起点に加える。起点の置き場所と、加え忘れを見つける方法は設計で決める（`design_handoff.md` の H-02）。
- 開発プロセスのテストを足すときは、製品のコードを取り込まない開発の側のパッケージに置く（AC-22）。

## 5. 制約条件 (Constraints)

- `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
- 外部の依存を足さない。Go のモジュール、CI のアクション、その版を変えない。
- [タスク 0139](https://github.com/isseis/yt2column/issues/1238)（文書ガードの make のターゲット）と [#1208](https://github.com/isseis/yt2column/issues/1208)（同じテストのファイルに触れる）とは、実装の順序を計画で調整する（`design_handoff.md` の H-04）。

## 6. 用語集 (Glossary)

- **製品の側:** 製品のコマンド（`cmd/yt2column`・`cmd/yt2column-extjob`・`cmd/yt2column-wasm`・`cmd/yt2column-wasm-dev`）と、それらが依存するモジュール内のパッケージ。`cmd/yt2column-wasm` と `cmd/yt2column-wasm-dev` は `GOOS=js GOARCH=wasm` のビルドでの依存を含む。
- **開発の側:** 開発ツールのコマンド（`cmd/chief`・`cmd/ciskip`・`cmd/coveragecompare`・`cmd/fixprguard`・`cmd/mergepr`・`cmd/numreserve`）と、本タスクで開発プロセスのテストを移すパッケージと、それらが依存するモジュール内のパッケージ。
- **両方の側:** 製品の側と開発の側の両方に属するパッケージ（`internal/strictjson` など）と、AC-05 のファイル。
- **非コード:** AC-04 のファイル。どちらの側のテストも lint も走らせない。
- **スクリプトのテスト:** `.claude/commands/_lib/` の下のスクリプトを走らせて振る舞いを確かめるテスト（`TestReviewRecordsCoverage`・`TestHighReviewDecision`・`TestADRCorrectionCandidates`・`TestCrossCheckStateCheckBlock` など）。
- **文書ガード:** 文書を読み、その値や構造をコードや設定と照合する Go のテスト。`doc-guard` ジョブが走らせる。
- 用語は `docs/translation_glossary.md` と統一する。「開発ツール」は glossary の定義（`cmd/<名前>` と `internal/<名前>` の組で作る Go 製 CLI ツール）のとおりに使い、スクリプトのテストを含む広い範囲は「開発の側」と呼ぶ。
