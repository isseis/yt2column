# アーキテクチャ設計書：テストの `-race` の扱いの統一

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-29 |
| Review date | 2026-11-29 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

- **既存設定と既存ヘルパーの再利用:** `Makefile` の `test`・`test-ci` ターゲットおよび `cmd/yt2column/makefile_test.go` の `makeDryRun`（`cmd/yt2column/makefile_test.go:215`、`origin/main` `c3f73dbe` で確認）を再利用し、新しいヘルパーパッケージや外部ツールを追加しない。
- **キャッシュの正当性の保証:** ガードテストはテストプロセス自身から `Makefile` と `.pre-commit-config.yaml` を直接開いて読むことで、Go のテスト結果キャッシュが両ファイルの変更を検知できるようにする（`cmd/yt2column/makefile_test.go:217-222` と同じ方針）。
- **文書テストの原則の遵守:** `CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」に従い、ガードテストは設定値と `make -n` の展開結果のみを検査し、`CLAUDE.md` の自然言語の文言は検査しない。
- **図の省略（簡易な進め方）:** 本タスクは設定 1 行の変更・既存テストファイルへの 1 テスト追加・文書更新のみで構成要素間の実行時データフローを持たないため、Mermaid 図は省略する。

### 1.2. 設計の際に決めたこと（2026-11-29）

- **ガードテストの配置と検査範囲:** ガードテストは `cmd/yt2column/makefile_test.go` に追加し、`Makefile` の `test` ターゲットの 1 つ目の `go test` コマンド、`.pre-commit-config.yaml` の `go-test` フックの `entry`、`Makefile` の `test-ci` ターゲットの `go test` コマンドの 3 経路を検査する。`cmd/yt2column` は `makeDryRun` をすでに持ち、かつ CI の `doc-guard` ジョブ（`.github/workflows/ci.yml:291`、`c3f73dbe`）の対象パッケージであるため、設定や文書だけの PR でも不一致を機械的に検出できる。ADR: なし（テストの配置と検査範囲はこのタスクの中で閉じる）。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置と既存コードとの関係

本タスクは本番バイナリおよびブラウザ拡張のパッケージを変更しない。変更と参照の対象は次の 5 箇所（変更 3 ファイル・参照のみ 2 ファイル）である（いずれも `origin/main` `c3f73dbe` で確認）。

| 箇所 | 現状 | 本タスクでの扱い |
|---|---|---|
| `.pre-commit-config.yaml:4-9` | `id: go-test` フックの `entry` が `go test -tags test ./...` | `entry` を `go test -tags test -race -v ./...` に変更する（F-001、AC-01・AC-03） |
| `Makefile:94-102` | `test` が `go test -tags test -race -v ./...` の後に `test-parse-norace`、`test-ci` が `go test -tags test -race -count=1 -coverprofile=coverage.out ./...` | 変更しない。ガードテストの照合元として読む（F-001、AC-02） |
| `.github/workflows/ci.yml:165-169,290-291` | `Test` ジョブが `make test-ci` と `make test-parse-norace`、`doc-guard` ジョブが 7 パッケージの `go test -tags test -count=1` | 変更しない（F-001、AC-02） |
| `cmd/yt2column/makefile_test.go` | `makeDryRun`（215 行目）で `Makefile` のターゲット展開結果を検証するテスト群がある | 3 経路のフラグ一致を検証するガードテストを追加する（F-002、AC-04） |
| `CLAUDE.md:217-224,976-989` | `Test Commands` に `make test`、`Development Notes` に pre-commit フックの `go test` の記述がある | pre-commit の `go-test` が `make test` と同じ `-tags test -race -v ./...` で動き、キャッシュを共有する旨を追記する（F-003、AC-05） |

既存テストとの責務の分担は次のとおりで、重複しない。

- `internal/transcript/makefile_test.go`（`c3f73dbe`）: `test-parse-norace` の引数・環境変数および `make test`・CI の `Test` ジョブからの呼び出しを検証する。本タスクでは変更しない。
- `internal/publisher/makefile_test.go`（`c3f73dbe`）: `test-parse-norace` の `-run` に線形時間テストが含まれることを検証する。本タスクでは変更しない。
- `internal/ytdlpsource/ytdlp_test.go:1748-1786`（`c3f73dbe`）: `Makefile`・`.pre-commit-config.yaml`・`ci.yml` の `golangci-lint` と `go vet -tags integration` を検証する。`go-test` フックは扱っていないため、本タスクのガードテストと重複しない。

## 3. コンポーネント設計 (Component Design)

### 3.1. 変更対象ファイルと責務一覧

| ファイル | 区分 | 責務と変更内容 | 対応要件 |
|---|---|---|---|
| `.pre-commit-config.yaml` | 変更 | `id: go-test` フックの `entry` を `go test -tags test -race -v ./...` に更新し、必要なら直近に `Makefile` とそろえている理由の短いコメントを置く | F-001（AC-01・AC-03） |
| `cmd/yt2column/makefile_test.go` | 変更 | `TestPreCommitGoTestMatchesMakeTest` を追加し、`make test`・`.pre-commit-config.yaml` の `go-test`・`make test-ci` の 3 経路の `go test` フラグを検証する | F-002（AC-04）、F-001（AC-01・AC-02） |
| `CLAUDE.md` | 変更 | 「Test Commands」と「Development Notes」に、pre-commit の `go-test` フックが `-tags test -race -v ./...` で `make test` と同じフラグを持ち、ビルドとテスト結果のキャッシュを共有する旨を反映する | F-003（AC-05） |

### 3.2. ガードテストの設計（`TestPreCommitGoTestMatchesMakeTest`）

新しい型や公開インターフェースは追加しない。`cmd/yt2column/makefile_test.go` に追加する `TestPreCommitGoTestMatchesMakeTest` は次の 3 点を検証する。

1. **`Makefile` の `test` ターゲットの 1 つ目の `go test` コマンド:** `makeDryRun(t, "test")` の出力から最初の `go test` 行を取り出し、その引数列が `-tags`、`test`、`-race`、`-v`、`./...` を含み、期待するコマンド列 `go test -tags test -race -v ./...` であることを確かめる（AC-01・AC-02）。
2. **`.pre-commit-config.yaml` の `go-test` フック:** テストプロセスから `.pre-commit-config.yaml` を読み込み、`local` リポジトリの `id: go-test` ブロック内のフィールドを取り出す。フックが見つからない・重複する・`entry:` が欠けている場合、フィールドが `id`・`name`・`entry`・`language`・`types`・`pass_filenames` 以外を含む場合、`language` が `system` でない場合、`types` が `[go]` でない場合、`pass_filenames` が `false` でない場合は失敗とし、`entry:` の値が `make test` の 1 つ目の `go test` コマンドと完全一致することを確かめる（AC-01・AC-04）。`args` は `entry` に引数を足し、`pass_filenames: true` はステージしたファイル名を足す。`files`・`exclude`・`stages` はフックが走る対象や時期を変え、`language` は `entry` をどの実行環境で走らせるかを変える。どれも `entry` だけを読む検査をすり抜けるため、フックのフィールド全体を見る。
3. **`Makefile` の `test-ci` ターゲットの `go test` コマンド:** `makeDryRun(t, "test-ci")` の出力から `go test` 行を取り出し、`-tags`、`test`、`-race`、`-count=1`、`./...` が含まれることを確かめる（AC-02・AC-04）。

## 4. エラーハンドリング設計 (Error Handling Design)

N/A: 本番コードおよびエラー型の追加・変更はない。ガードテストは解析失敗（ファイル読み取り失敗・対象フック不在・フラグ不一致）時に `testing.T` で即座に失敗させる。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A: `docs/dev/security.md` の適用条件（外部コマンド `yt-dlp`、API キー、キャッシュディレクトリ、ネットワーク送信、信頼できないテキストの埋め込み）のいずれにも該当しない。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A: 実行時の処理フローを追加・変更せず、静的設定ファイル・ガードテスト・開発者向け文書の更新のみを行う。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニット・ガードテスト

- **配置:** `cmd/yt2column/makefile_test.go`（`//go:build test`、既存ファイル）。新規テストヘルパーファイルは不要。
- **実行経路:** `make test`（`-race` 付き）および CI の `doc-guard` ジョブ（`go test -tags test -count=1 ./cmd/yt2column ...`）の両方で実行される。
- **壊し確認の義務:** 実装時に、`.pre-commit-config.yaml` の `go-test` から `-race` または `-v` を外した場合、および `Makefile` の `test-ci` から `-race` を外した場合に、`TestPreCommitGoTestMatchesMakeTest` が失敗することを実際に壊して確認し、コミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。

### 7.2. 統合テスト・セキュリティテスト

- N/A: 外部コマンドやネットワーク・セキュリティ境界を対象としない。

## 8. 実装優先順位 (Implementation Priorities)

変更は 3 ファイルかつ密結合（設定変更＋ガードテスト＋文書更新）のため、単一フェーズ（フェーズ 1）で実施する。

1. **フェーズ 1: pre-commit の `-race -v` 統一・ガードテスト追加・`CLAUDE.md` 更新**
   - `.pre-commit-config.yaml` の `go-test` フックの更新
   - `cmd/yt2column/makefile_test.go` への `TestPreCommitGoTestMatchesMakeTest` の追加と壊し確認
   - `CLAUDE.md` の記述更新
   - `make test`・`make lint`・`doc-guard` 相当コマンドの実行確認

## 9. 将来の拡張性 (Future Extensibility)

N/A: 本タスクは既存のテスト実行フラグの統一と固定にとどまり、将来の拡張機構を導入しない。

## 変更履歴

- 2026-11-29 承認（isseis、#1219）
