# 実装計画書：テストの `-race` の扱いの統一

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-29 |
| Review date | 2026-11-29 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md) と [02_architecture.md](02_architecture.md) に従い、pre-commit の `go-test` フックを `make test` と同じ `-tags test -race -v ./...` にそろえ、設定一致のガードテストと `CLAUDE.md` の更新を行う。

**実装原則:**

- 本計画書の進捗・差分記録を除き、`02_architecture.md` §3.1 の 3 ファイル（`.pre-commit-config.yaml`・`cmd/yt2column/makefile_test.go`・`CLAUDE.md`）のみを変更する。`Makefile` と `.github/workflows/ci.yml` は変更しない。
- Go テストのコメント・識別子・文字列リテラルはすべて英語で書く（`CLAUDE.md`「Go Idioms」）。
- ガードテストの実装後、設定を意図的に壊してテストが失敗する壊し確認を行い、結果をコミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。

### 1.1. 既存コード調査結果

`origin/main`（`c3f73dbe`）で確認した既存コードと設定の状態は次のとおりである。

- `.pre-commit-config.yaml:4-9`: `id: go-test` フックの `entry` が `go test -tags test ./...` になっている。
- `Makefile:94-96`: `test` ターゲットが `$(GOTEST) -tags test -race -v ./...` の後に `$(MAKE) --no-print-directory test-parse-norace` を実行する。
- `Makefile:100-102`: `test-ci` ターゲットが `$(GOTEST) -tags test -race -count=1 -coverprofile=coverage.out ./...` を実行する。
- `.github/workflows/ci.yml:165-169,290-291`: `Test` ジョブが `make test-ci` と `make test-parse-norace` を実行し、`doc-guard` ジョブが `./cmd/yt2column` を含む 7 パッケージで `go test -tags test -count=1` を実行する。
- `cmd/yt2column/makefile_test.go:215-235`: `makeDryRun(t, target)` が `Makefile` をテストプロセスから `os.ReadFile` で開いた上で `make -n <target>` の展開結果を返す。本タスクのガードテストでそのまま再利用できる。
- `internal/transcript/makefile_test.go`・`internal/publisher/makefile_test.go`: `test-parse-norace` の引数・環境変数と `make test`・CI からの呼び出しを検証済みであり、変更不要。
- `internal/ytdlpsource/ytdlp_test.go:1748-1786`: `.pre-commit-config.yaml` の `golangci-lint` と `go vet -tags integration` を検証しているが、`go-test` フックは対象外。
- `CLAUDE.md:217-224`（「Test Commands」）および `CLAUDE.md:976-989`（「Development Notes」の pre-commit `go test` の記述）: pre-commit の `go-test` が `-tags test -race -v ./...` で動くこととキャッシュ共有の記述を追加する対象箇所。
- 新規のテストヘルパーファイル（`testutil/`・`test_helpers*.go`）は不要（`docs/dev/conventions/test_organization.md`）。

### 1.2. 計画の際に決めたこと（2026-11-29）

- **フェーズと PR の構成:** 変更が 3 ファイルかつ密結合（設定変更・ガードテスト・文書更新）であるため、単一フェーズ（フェーズ 1）・1 本の PR とする。`実装モデル要件` は `low`、`自動送信` は `auto` とする。ADR: なし（実装順序と PR 分割はこのタスクの中で閉じる）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: pre-commit の `-race -v` 統一・ガードテスト追加・`CLAUDE.md` 更新

#### ステップ 1-1: `.pre-commit-config.yaml` の `go-test` フック更新

- **変更対象ファイル:** `.pre-commit-config.yaml`
- **作業内容:**
  - [x] `.pre-commit-config.yaml` の `id: go-test` フックの `entry` を `go test -tags test ./...` から `go test -tags test -race -v ./...` に変更する（`02_architecture.md` §3.1）。
  - [x] 必要に応じて、`Makefile` の `test` ターゲットとフラグをそろえている理由（データ競合検出とビルド・テスト結果キャッシュの共有）を直近のコメントに英語で簡潔に記す。
- **完了条件:**
  - `.pre-commit-config.yaml` の差分が `go-test` フックの `entry` 行（および直近のコメント）に限られること。

#### ステップ 1-2: ガードテストの追加と壊し確認

- **変更対象ファイル:** `cmd/yt2column/makefile_test.go`
- **作業内容:**
  - [x] `cmd/yt2column/makefile_test.go` に `TestPreCommitGoTestMatchesMakeTest` を追加する（`02_architecture.md` §3.2）。`makeDryRun(t, "test")` と `makeDryRun(t, "test-ci")` を再利用し、テストプロセスから `.pre-commit-config.yaml` を直接読み込む。
  - [x] 次の 3 点を検証する: (1) `make test` の 1 つ目の `go test` コマンドが `go test -tags test -race -v ./...` であること、(2) `.pre-commit-config.yaml` の `local` リポジトリの `id: go-test` フックが一意に見つかり、その `entry` が `make test` の 1 つ目の `go test` コマンドと完全一致し、フックのフィールドが `id`・`name`・`entry`・`language`・`types`・`pass_filenames` に限られ、`language` が `system`、`types` が `[go]`、`pass_filenames` が `false` であること（`args` など、実効のコマンド・実行環境・実行条件を変えるフィールドを黙って足せないようにするため）、(3) `make test-ci` の `go test` コマンドが `-tags`・`test`・`-race`・`-count=1`・`./...` を含むこと。
  - [x] 壊し確認を行う: 一時的に `.pre-commit-config.yaml` の `go-test` から `-race` を外した場合、`-v` を外した場合、および `Makefile` の `test-ci` から `-race` を外した場合に、`go test -tags test -run '^TestPreCommitGoTestMatchesMakeTest$' ./cmd/yt2column` が失敗することを確認し、元に戻した上でコミットメッセージに記録する。
- **完了条件:**
  - `go test -tags test -race -count=1 -run '^TestPreCommitGoTestMatchesMakeTest$' ./cmd/yt2column` が通ること。
  - 3 パターンの壊し確認でテストが失敗し、その結果をコミットメッセージに記録したこと。

#### ステップ 1-3: `CLAUDE.md` の記述更新

- **変更対象ファイル:** `CLAUDE.md`
- **作業内容:**
  - [x] `CLAUDE.md` の「Test Commands」（`CLAUDE.md:217-224`）に pre-commit の `go-test` フックが `make test` と同じ `go test -tags test -race -v ./...` で実行されビルドとテスト結果のキャッシュを共有する旨を英語で追記し、「Development Notes」（`CLAUDE.md:976-989` 付近）の pre-commit `go test` の記述もそれに整合させる（`02_architecture.md` §3.1）。
- **完了条件:**
  - `CLAUDE.md` の両セクションの記述が `.pre-commit-config.yaml` および `Makefile` の実態と一致していること。

#### ステップ 1-4: グリーンゲートおよび差分記録の確認

- **変更対象ファイル:** `docs/tasks/0135_unify_test_race/03_implementation_plan.md`（差分記録の記入のみ）
- **作業内容:**
  - [x] `make fmt` を実行する。
  - [x] `make test` と `make lint`（グリーンゲート）を実行し、両方通ることを確認する。
  - [x] CI の `doc-guard` 相当コマンド（`go test -tags test -count=1 ./cmd/yt2column ./cmd/fixprguard ./cmd/chief ./cmd/mergepr ./cmd/numreserve ./internal/pipeline ./internal/chief`）を実行し、通ることを確認する。
  - [x] AC-02・AC-03 の差分記録（§7 の `Diff record (AC-02)`・`Diff record (AC-03)`）を `requirements_process.md` §4「`diff` verification」の固定コマンドで取得し、本計画書に記録してコミットする。
- **完了条件:**
  - `make test`・`make lint`・`doc-guard` 相当コマンドがすべて通ること。
  - `Diff record (AC-02)` と `Diff record (AC-03)` が本計画書に記録されていること。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

- **M1（フェーズ 1 完了）:** `.pre-commit-config.yaml` の更新、`cmd/yt2column/makefile_test.go` へのガードテスト追加と壊し確認、`CLAUDE.md` の更新、グリーンゲートおよび `doc-guard` 相当コマンドの通過、AC-02・AC-03 の差分記録の完了。

### 3.2 PR 構成

本タスクは単一フェーズ（ステップ 1-1〜1-4）であり、実装は 1 本の PR で行う。

**実装モデル要件**: low

**判定理由**: 高リスク条件・未決手法・複数の Conditional checks のいずれにも該当しないため。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

- **ユニット・ガードテスト:** `cmd/yt2column/makefile_test.go::TestPreCommitGoTestMatchesMakeTest` で `make test`・`.pre-commit-config.yaml` の `go-test`・`make test-ci` のフラグ一致を検証する（`02_architecture.md` §7.1）。
- **既存テストとの整合:** `internal/transcript/makefile_test.go`（`TestMakeTestParseNorace`・`TestMakeTestRunsParseNorace`・`TestCIRunsParseNorace`）、`internal/publisher/makefile_test.go`、`internal/ytdlpsource/ytdlp_test.go`（`TestLintTagsIncludeIntegration`）がすべて通り続けることを `make test` で確認する。
- **後方互換性:** `Makefile` と `.github/workflows/ci.yml` を変更しないため、既存の `make` ターゲットと CI ジョブの挙動は変わらない。

## 5. リスク管理 (Risk Management)

- **技術的リスク（pre-commit 環境でのキャッシュ不一致）:** git フック実行時は `PATH` の先頭に `git --exec-path` が追加されるため、`PATH` を参照する 22 パッケージ（`cmd/yt2column`・`internal/fixprguard`・`internal/mergepr` など）は `make test` 直後でもテスト結果キャッシュを外して再実行される（`01_requirements.md` §1 実測 129.95 秒）。ビルドキャッシュは全パッケージで共有され、`PATH` を参照しない 43 パッケージは `(cached)` となる。これは受容するコストとして ADR-0038「結果」に記録済みであり、実装時のコミットで pre-commit フックが正常に通過することを確認する。
- **スケジュールリスク:** 変更規模が 3 ファイルと小さく、計測も完了済みのためバッファは不要。

## 6. 実装チェックリスト (Implementation Checklist)

- [x] ステップ 1-1: `.pre-commit-config.yaml` の `go-test` フック更新
- [x] ステップ 1-2: `cmd/yt2column/makefile_test.go` へのガードテスト追加と壊し確認
- [x] ステップ 1-3: `CLAUDE.md` の記述更新
- [x] ステップ 1-4: グリーンゲート（`make test && make lint`）・`doc-guard` 相当確認・AC-02 / AC-03 差分記録
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1223
- [x] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | `.pre-commit-config.yaml` の `go-test` が `go test -tags test -race -v ./...` で `make test` と一致 | `test` | `cmd/yt2column/makefile_test.go::TestPreCommitGoTestMatchesMakeTest` | 1-1, 1-2 |
| AC-02 | `make test` と `make test-ci` が `-race` 付き、`test-parse-norace` と `doc-guard` は `-race` なしのまま | `test`, `diff` | `cmd/yt2column/makefile_test.go::TestPreCommitGoTestMatchesMakeTest`、`internal/transcript/makefile_test.go::TestMakeTestParseNorace`、`internal/transcript/makefile_test.go::TestCIRunsParseNorace`、および `Diff record (AC-02)`（`Makefile`・`.github/workflows/ci.yml` の記録済み差分読み取り。差分が空であることの確認） | 1-2, 1-4 |
| AC-03 | `.pre-commit-config.yaml` の差分が `go-test` の `entry` 行と直近コメントに限られる | `diff` | `Diff record (AC-03)`（`.pre-commit-config.yaml` の記録済み差分読み取り） | 1-1, 1-4 |
| AC-04 | ガードテストが 3 経路の不一致で失敗し、`make test` と `doc-guard` で実行される | `test` | `cmd/yt2column/makefile_test.go::TestPreCommitGoTestMatchesMakeTest`（壊し確認を含む）、`make test`、および `doc-guard` 相当コマンド | 1-2, 1-4 |
| AC-05 | `CLAUDE.md` に pre-commit の `-tags test -race -v ./...` とキャッシュ共有が反映されている | `manual` | PR レビューでの目視確認（自然言語の記述のみのため） | 1-3 |
| AC-06 | `make test` と `make lint` が通る | `static`, `test` | `make test`、`make lint` | 1-4 |

Diff record (AC-02):

- Compared paths: `Makefile` `.github/workflows/ci.yml`
- Merge-base: `6387be5074cfdb558f4524af27c645a01187b3be`
- Compared commit: `41df0be4c77dfaef6672a63856b5387b84244748`

Path diff:

```text
```

Diff record (AC-03):

- Compared paths: `.pre-commit-config.yaml`
- Merge-base: `6387be5074cfdb558f4524af27c645a01187b3be`
- Compared commit: `41df0be4c77dfaef6672a63856b5387b84244748`

Path diff:

```text
diff --git a/.pre-commit-config.yaml b/.pre-commit-config.yaml
index 8b54b374a804f5f668f8d4b10d0fafcf63ca7dd4..6daa10cac508898b14248a6c83750c06b6bbb4a1 100644
--- a/.pre-commit-config.yaml
+++ b/.pre-commit-config.yaml
@@ -1,9 +1,12 @@
 repos:
 -   repo: local
     hooks:
+    # Keep this identical to the first go test line of the Makefile's test
+    # target: Go keys its build and test result caches on the flags, so a flag
+    # that differs here splits them and drops the race detector from commits.
     -   id: go-test
         name: go test
-        entry: go test -tags test ./...
+        entry: go test -tags test -race -v ./...
         language: system
         types: [go]
         pass_filenames: false
```

## 8. 完了基準 (Success Criteria)

- `AC-01`〜`AC-06` がすべて検証済みである。
- `make test`・`make lint`・`doc-guard` 相当コマンドがすべて通る。
- ガードテストの壊し確認の結果がコミットメッセージに記録されている。
- `Diff record (AC-02)` と `Diff record (AC-03)` が本計画書に記録されている。

## 9. 次のステップ (Next Steps)

1. 本 3 文書 PR（`01_requirements.md`・`02_architecture.md`・`03_implementation_plan.md`・ADR-0038 更新）のレビューと承認・マージ（`/runpr`）。
2. マージ後、`/runplan 0135` でフェーズ 1 を実装し、実装 PR を開く。

## 変更履歴

- 2026-11-29 承認（isseis、#1219）
