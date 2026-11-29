# 要件定義書：テストの `-race` の扱いの統一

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

**目的:** 本書は、Go のユニットテストで `-race` を付けるかどうかと実行フラグを、`make test`・pre-commit の `go-test` フック・CI の `Test` ジョブの間でそろえるための要件を定義する。

**背景:**

`origin/main`（`c3f73dbe`）時点で、Go テストの実行経路ごとに `-race` の有無とフラグが異なっている。

| 実行経路 | 現在のコマンド | `-race` | 出典 |
|---|---|---|---|
| `make test`（手元の確認・グリーンゲート〔§6 参照〕） | `go test -tags test -race -v ./...` の後に `make test-parse-norace` | あり | `Makefile:94-96` |
| pre-commit の `go-test` フック（Go ファイル変更時） | `go test -tags test ./...` | なし | `.pre-commit-config.yaml:4-9` |
| CI の `Test` ジョブ | `make test-ci`（`go test -tags test -race -count=1 -coverprofile=coverage.out ./...`）の後に `make test-parse-norace` | あり | `.github/workflows/ci.yml:165-169`、`Makefile:100-101` |
| CI の `doc-guard` ジョブ（全 PR） | 7 パッケージの `go test -tags test -count=1` | なし | `.github/workflows/ci.yml:290-291` |

pre-commit の `go-test` フックだけ `-race` なしであるため、次の問題がある。

- **ビルドとテスト結果キャッシュの分断:** Go は `-race` の有無で別のビルドキャッシュとテスト結果キャッシュを持つ。`make test` を通した直後の pre-commit でも、`-race` なしで全パッケージをビルドし直し、テストを再実行する。
- **pre-commit でのデータ競合の未検出:** 並列化（[#1207](https://github.com/isseis/yt2column/issues/1207)）を進めるほど、コミット前にデータ競合を検出する価値が高まる。

**計測とキャッシュ確認の結果（`origin/main` `c3f73dbe`、macOS arm64、Go 1.27.1）:**

issue #1217 の手順に従い、`go test -tags test -count=1 ./...` と `go test -tags test -race -count=1 ./...` を交互に 3 回ずつ実行した。

| 回 | `-race` なし実時間（real） | `-race` あり実時間（real） | 実時間増減 | `-race` なし user / sys（計） | `-race` あり user / sys（計） | CPU 計増減 |
|---|---:|---:|---:|---:|---:|---:|
| 1 | 85.53s | 88.38s | +3.3% | 149.76s / 310.14s（459.90s） | 230.49s / 447.25s（677.74s） | +47.4% |
| 2 | 71.28s | 82.94s | +16.4% | 148.07s / 302.46s（450.53s） | 227.49s / 442.77s（670.26s） | +48.8% |
| 3 | 83.07s | 94.43s | +13.7% | 144.08s / 297.43s（441.51s） | 230.20s / 469.39s（699.59s） | +58.5% |
| **平均** | 79.96s | 88.58s | +10.8% | 147.30s / 303.34s（450.65s） | 229.39s / 453.14s（682.53s） | +51.5% |
| **中央値** | 83.07s | 88.38s | +6.4% | 148.07s / 302.46s（450.53s） | 230.20s / 447.25s（677.74s） | +50.4% |

実時間（real）の延びは平均 +10.8%（中央値 +6.4%）であり、issue #1217 の判断目安（30% 以上）を大きく下回った。

続けて、`make test`（`go test -tags test -race -v ./...` と `make test-parse-norace`）の直後に、`-v` なしと `-v` ありでキャッシュの共有を確認した。

| 手順 | コマンド | 実時間（real） | user / sys | `(cached)` 件数 |
|---|---|---:|---:|---:|
| 2a | `make test` | 91.79s | 233.09s / 488.88s | — |
| 2b | `go test -tags test -race ./...`（`-v` なし、2a 直後） | 88.16s | 233.52s / 490.91s | 0 / 65 |
| 2c | `go test -tags test -race -v ./...`（`-v` あり、2b 直後、同一 `PATH`） | 3.52s | 2.37s / 8.50s | 65 / 65 |
| 2d | `PATH="$(git --exec-path):$PATH" go test -tags test -race -v ./...`（git フック実行時の `PATH` を模擬） | 129.95s | 225.89s / 464.75s | 43 / 65 |

`-v` は Go のテスト結果キャッシュの鍵に入るため、`-race` だけをそろえて `-v` を省くと 1 パッケージもキャッシュが効かない（0 / 65）。同一 `PATH` で `-v` までそろえると全 65 パッケージがキャッシュにヒットし 3.52 秒で完了した。一方、git フック実行時のように `PATH` の先頭に `git --exec-path` が追加される環境では、ビルドキャッシュは全パッケージで共有されるものの、`PATH` を参照する 22 パッケージ（`cmd/yt2column`・`internal/fixprguard`・`internal/mergepr`・`internal/ytdlpsource`・`internal/chief` など）はテスト結果キャッシュを外して再実行され、残り 43 パッケージのみ `(cached)` となった（実時間 129.95 秒）。これらの値はいずれも、先行する実行から Go のソースが変わっていない状態で測った実測値であり、保証値ではない（成立条件は §4.1）。

対応 issue: [#1217](https://github.com/isseis/yt2column/issues/1217)（関連: [#1206](https://github.com/isseis/yt2column/issues/1206)・[#1207](https://github.com/isseis/yt2column/issues/1207)・[#1208](https://github.com/isseis/yt2column/issues/1208)）

**本書の記述範囲:** 本書は、テスト実行経路ごとの `-race` およびフラグ統一の対象範囲、設定・ガードテスト・文書更新の要件、計測結果の記録を定める。ガードテストの配置と解析方法、変更ファイル一覧は `02_architecture.md` で決める。

**issue #1217 で決めたこと:**

- **時間の判定の継続:** `make test-parse-norace` は現行どおり `-race` なしで続ける（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）。
- **計測に基づく判断:** `./...` 全体での `-race` の費用と、`make test` 直後のキャッシュ共有を実測したうえで、そろえるかどうかと範囲を決め、ADR に記録する。

**要件定義の際に決めたこと（2026-11-29）:**

- **進め方:** 簡易な進め方（`simple`）をとる。変更が `.pre-commit-config.yaml`・ガードテスト・`CLAUDE.md`・ADR にとどまり、新しい仕組みを作らず、ADR-0038 の既存決定（`test-parse-norace` 等）を覆さないためである。人がこの推奨のとおりに選んだ。ADR: なし（進め方の選択はこのタスクの中で閉じる）。
- **除外の判断:** 簡易な進め方の除外には当たらない。`docs/dev/security.md` の規則と前提、開発ツールの信頼の境界（`fixprguard`・`mergepr`）、外部依存のいずれも変更しないためである。ADR: なし。
- **計測とキャッシュ確認のタイミング:** 要件定義の時点で先に実行し、実測値に基づいて方針を確定した。実装時までの条件分岐と手戻りを避けるためである。ADR: なし（タスク内の作業順序の選択）。
- **フラグの統一範囲と内容:** `make test`・pre-commit の `go-test` フック・CI の `Test` ジョブを `-race` 付きにそろえ、pre-commit の `go-test` フックの `entry` を `go test -tags test -race -v ./...` に変更する（`Makefile` は変えない）。実測で `-race` の実時間増が平均 +10.8% に収まり、ビルドキャッシュが全パッケージで共有されるほか、同一 `PATH` では全 65 パッケージがテスト結果キャッシュにヒット（3.52 秒）し、git フックで `PATH` が変わる場合も `PATH` を読まない 43 パッケージがキャッシュにヒットする（いずれも先行する実行からソースが変わっていない状態の実測。成立条件は §4.1）ためである。pre-commit は成功時の出力を抑止するため、`-v` を付けても通常時の出力ノイズは増えない。CI の `doc-guard` ジョブ（`.github/workflows/ci.yml:290-291`）は文書のみの PR でも走る軽量チェックであるため対象外とし、`-race` なしのまま残す。ADR: [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) を更新する（テスト実行経路ごとの `-race` の扱いは今後のタスクと複数設定ファイルを縛る主要決定であり、既存の `-race` なし例外と同じ ADR で一覧できるため）。
- **ガードテストの追加:** `.pre-commit-config.yaml` の `go-test` フックと `Makefile` の `test`・`test-ci` のフラグ一致を検証する Go のガードテストを追加する。片方だけの変更でキャッシュ共有や `-race` 検出が黙って壊れるのを防ぐためである。ADR: なし（確認手段の選択はこのタスクの中で閉じる）。
- **計測結果の記録場所:** 計測結果とキャッシュ確認結果は本書（§1）に表として記録し、[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) に決定の根拠となる要約を記す。別ファイル（`04_investigation.md` 等）は作らない。ADR: なし（記録場所はこのタスクの中で閉じる）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

- pre-commit の `go-test` フックを `make test` と同じ `-tags test -race -v ./...` にそろえ、コミット前のデータ競合検出と、`make test` とのビルド・テスト結果キャッシュ共有（成立条件は §4.1）を実現する。
- 設定の一致をガードテストで固定し、将来の乖離を機械的に検出できるようにする。
- 計測結果・決定・変更後の挙動を ADR と開発者向け文書に反映する。

### 2.2. スコープ (In Scope)

- `.pre-commit-config.yaml` の `go-test` フックの `entry` の変更。
- `Makefile`（`test`・`test-ci`）と `.pre-commit-config.yaml`（`go-test`）のフラグ一致を検証するガードテストの追加。
- `CLAUDE.md`（「Test Commands」および「Development Notes」）の記述更新。
- [ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md) および [docs/dev/adr/README.md](../../dev/adr/README.md) の更新（本 PR で実施）。

### 2.3. スコープ外 (Out of Scope)

- **CI の `doc-guard` ジョブ（`.github/workflows/ci.yml:290-291`）の変更:** 文書のみの PR の実行時間を軽く保つため、`-race` なしのまま残す。
- **`Makefile` の `test`・`test-ci`・`test-parse-norace` の変更:** すでに `-race`（時間の判定は `-race` なし）であり、変更不要。
- **テスト自体の並列化や CPU 削減:** [#1207](https://github.com/isseis/yt2column/issues/1207)・[#1208](https://github.com/isseis/yt2column/issues/1208) で独立に進める。
- **ブラウザ拡張のテスト:** 本タスクの対象は Go のテストのみである。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: pre-commit の `go-test` フックを `make test` と同じ `-race -v` にそろえる

`.pre-commit-config.yaml` の `go-test` フックを `make test` の 1 つ目の `go test` コマンドと同じフラグにし、ビルドとテスト結果のキャッシュ共有およびコミット前のデータ競合検出を有効にする。

**Acceptance Criteria**:
- **AC-01**: `.pre-commit-config.yaml` の `id: go-test` フックの `entry` が `go test -tags test -race -v ./...` であり、`Makefile` の `test` ターゲットが最初に実行する `go test` コマンドと一致する。
- **AC-02**: `Makefile` の `test` ターゲットの 1 つ目の `go test` コマンドは `-tags test`・`-race`・`-v`・`./...` を持ち、`test-ci` ターゲットの `go test` コマンドは `-tags test`・`-race`・`-count=1`・`./...` を持つ。`make test-parse-norace` と CI の `doc-guard` ジョブは `-race` なしのままである。
- **AC-03**: `.pre-commit-config.yaml` の変更前からの差分は、`go-test` フックの `entry` 行およびその直近の説明コメントに限られる。

#### F-002: 設定の一致を検証するガードテストを追加する

`Makefile` と `.pre-commit-config.yaml` のテスト実行フラグが乖離したときに検出する Go のガードテストを追加する。

**Acceptance Criteria**:
- **AC-04**: Go のガードテストが、`Makefile` の `test` ターゲットの 1 つ目の `go test` コマンド、`.pre-commit-config.yaml` の `go-test` フックの `entry`、`Makefile` の `test-ci` ターゲットの `go test` コマンドの 3 箇所を読み取り、いずれかが条件を満たさない場合に失敗する。条件は、3 箇所すべてが `-tags test`・`-race`・`./...` を持つこと、`test` と `go-test` が `-v` を含めて一致すること、`test-ci` が `-count=1` を持つことである。このテストは `make test` および CI の `doc-guard` ジョブ（`.github/workflows/ci.yml:291`）の実行対象パッケージに含まれる。

#### F-003: 開発者向け文書を更新する

`CLAUDE.md` に、pre-commit の `go-test` フックが `-race` 付きかつ `make test` と同じフラグで動作することを反映する。

**Acceptance Criteria**:
- **AC-05**: `CLAUDE.md` の「Test Commands」（`CLAUDE.md:217-224`）に pre-commit の `go-test` フックが `make test` と同じ `-tags test -race -v ./...` で実行されビルドとテスト結果のキャッシュを共有する旨が、テスト結果キャッシュの成立条件（§4.1）とあわせて追記されており、あわせて「Development Notes」（`CLAUDE.md:976-989` 付近）の pre-commit `go test` の記述もそれに整合している。
- **AC-06**: すべての変更後、`make test`（`make test-parse-norace` を含む）と `make lint` が通る。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

- `make test` と pre-commit の `go-test` フック（`go test -tags test -race -v ./...`）の間で、Go のビルドキャッシュが全パッケージで共有されること。テスト結果キャッシュの再利用は、先行する実行からそのパッケージの Go のソースが変わっていないことを条件とし、ソースが変わったパッケージと、`PATH` を参照するパッケージで `PATH` が変わった場合は再実行されること。
- テスト結果キャッシュのヒット件数と実行時間は、上記の条件を満たす状態で測った実測値であり、保証値ではない。§1 の実測では、`make test` の直後かつ同一 `PATH` で 65 パッケージのすべてがヒットし（3.52 秒）、git フック実行時のように `PATH` 先頭に `git --exec-path` が追加される環境では `PATH` を参照しない 43 パッケージがヒットして `PATH` を参照する 22 パッケージが再実行された（129.95 秒）。

### 4.2. セキュリティ (Security)

- N/A: 外部コマンド `yt-dlp` の呼び出し、API キーの扱い、キャッシュディレクトリへの読み書き、ネットワーク送信、信頼できないテキストの埋め込みのいずれも対象外であり、`docs/dev/security.md` の適用条件に当たらない。

### 4.3. 信頼性・可用性 (Reliability/Availability)

- N/A: 開発時のテスト実行設定とガードテストの変更であり、本番ランタイムの可用性には影響しない。

### 4.4. 互換性 (Compatibility)

- macOS と Linux（CI の `ubuntu-latest`）の双方で `make test`・`make lint`・ガードテストが通ること。

### 4.5. 保守性 (Maintainability)

- ガードテストは `CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」に従い、設定ファイルの値と `Makefile` の展開結果のみを検証し、文書の自然言語の文言を検査しない。

## 5. 制約条件 (Constraints)

- `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」および `CLAUDE.md` に従う。
- `make test-parse-norace` の `-race` なし実行（[ADR-0038](../../dev/adr/0038-deadcode-and-race-free-timing.md)）と `internal/transcript/makefile_test.go`・`internal/publisher/makefile_test.go` の既存ガードテストの契約を壊さない。
- Go のテストコードのコメント・識別子・文字列リテラルは英語で書く（`CLAUDE.md`「Go Idioms」）。

## 6. 用語集 (Glossary)

- 用語は `docs/translation_glossary.md` に統一する。
- **グリーンゲート:** PR を開く前に通過が必須の検証コマンド（`make test && make lint`、`.claude/commands/_context.md`）。
- **実時間:** 処理に実際にかかった時間（wall-clock time）。

## 変更履歴

- 2026-11-29 承認（isseis、#1219）
