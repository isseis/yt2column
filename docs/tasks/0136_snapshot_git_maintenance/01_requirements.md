# 要件定義書：共有スナップショット用 git フィクスチャの自動メンテナンス無効化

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

**目的:** 本書は、共有スナップショット（`internal/snapshottest`）で git リポジトリを共有するテストフィクスチャにおいて、git の自動メンテナンスがバックグラウンドで実行されないようにし、`CopyTo` 時の `maintenance.lock` 競合によるテストの間欠的な失敗（フレーク）を防ぐ要件を定める。

対応 issue: [#1218](https://github.com/isseis/yt2column/issues/1218)（関連: [#1207](https://github.com/isseis/yt2column/issues/1207)、[#1216](https://github.com/isseis/yt2column/pull/1216)）

**背景:**

-   PR #1216 の CI（`Documentation guard` ジョブ、head `f98928fd`、文書のみの変更）で、`TestReviewRecordsCoverage/path-bash/START_not_an_ancestor_of_END` が 1 回失敗し、再実行で通過した（issue #1218）。
-   失敗ログは `review_records_test.go:1009: copy the shared rrCase: open state/repo/.git/objects/maintenance.lock: no such file or directory` であった。
-   `snapshottest.Snapshot.CopyTo` は共有スナップショットのディレクトリを各テストの一時ディレクトリへ `os.CopyFS` でコピーし、失敗すると `t.Fatalf` でテストを落とす（`internal/snapshottest/snapshot.go:273-288`）。
-   `START not an ancestor of END` のセットアップは `git merge` を実行する（`cmd/yt2column/review_records_test.go:545-553`）。git は `git merge`・`git commit`・`git receive-pack` などの後にバックグラウンドで `git maintenance run --auto` または `git gc --auto` を起動し、`.git/objects/maintenance.lock` を作って消す。スナップショット構築関数の終了後にそのバックグラウンドプロセスが `maintenance.lock` を消すと、`CopyTo` が一覧取得の直後にそのファイルを開こうとして ENOENT で失敗する。
-   `cmd/yt2column` の `gitFixture`（`cmd/yt2column/test_helpers_gitfixture.go:50-60`）と、`internal/mergepr` の `takeIn`（`internal/mergepr/test_helpers_git.go:283-292`）は、どちらも `internal/snapshottest` で git リポジトリを共有するフィクスチャだが、リポジトリで `gc.auto` や `maintenance.auto` を無効化していない。なお、開発ツール本体が git を呼ぶ `cmdrunner.GitHardening` ではすでに `-c gc.auto=0` と `-c maintenance.auto=false` を指定している（`internal/cmdrunner/git.go:26-27`）。
-   タスク 0134（#1207）の F-008 は `_test.go` の差分を並列化に必要な変更に限っているため、本修正は 0134 とは独立したタスクとして扱う。

以上の行番号は、コミット `694c769f`（`origin/main`）で確かめた。

**本書の記述範囲:** 本書は、対象とするフィクスチャの範囲、自動メンテナンス無効化の観測可能な振る舞い、変更しない範囲、および検証の条件を定める。設定の記述箇所・方法や検証テストの具体的な構成は `02_architecture.md` と `03_implementation_plan.md` で定める。

**issue #1218 で決めたこと:**

-   テストコードだけを変え、製品のコードは変えない。
-   タスク 0134（#1207）の実装 PR には入れず、独立した変更として扱う。
-   Linux の CI と同じコマンド（`go test -tags test -count=1 ./cmd/yt2column`）で繰り返し実行しても `maintenance.lock` の競合で落ちないことを確かめる。
-   直し方を壊すと失敗することを確かめる。競合そのものの再現が難しいときは、その旨と確かめた範囲を記録する。
-   `make test`・`make lint`・CI の `Documentation guard` ジョブが通る。

**要件定義の際に決めたこと（2026-11-29）:**

-   進め方は簡易な進め方（`simple`）とする。
    -   理由: 変えるのは 2 つのパッケージのテストコードだけで、製品の振る舞いは変えない。既存の ADR の決定を変えず、新しい仕組みも作らない。
    -   除外の判断: 除外される変更に当たらない（`docs/dev/conventions/requirements_process.md`「Simple Process」の「Excluded changes」）。`docs/dev/security.md` の規則と前提を変えず、外部依存も変えない。`internal/mergepr` のテストヘルパーに触れるが、`mergepr` の判定や開発ツールの信頼境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）は変えない。除外の判断の上書きはない。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる、進め方の選択である。
-   修正の方針は、作る側（共有スナップショットを作るフィクスチャでの自動メンテナンス無効化）のみとし、読む側（`internal/snapshottest` のコピー処理）は変えない。
    -   理由: `internal/snapshottest` は git に依存しない汎用ディレクトリコピーの仕組みであり、構築終了後にバックグラウンドプロセスがスナップショットを書き換えること自体が原因である。読む側で `.git` 下の `*.lock` を無視・再試行すると、汎用パッケージに git 固有の知識が入り、別原因でのスナップショット変更も見逃すおそれがある。
    -   採らなかった案: 作る側と読む側の両方を入れる案、読む側のみを入れる案。
    -   人が選んだ。
    -   ADR: なし。テストヘルパー内の閉じた決定であり、製品コンポーネントや他タスクの契約を拘束しない。
-   作る側の修正の対象範囲は、`cmd/yt2column`（`gitFixture`）と `internal/mergepr`（`takeIn`）の両方とする。
    -   理由: どちらも `internal/snapshottest` で git リポジトリを共有し、スナップショット構築中に `git commit`・`git merge`・`git push` を実行するため、同じ競合の条件を持つ。両方を同時に直すことで同種のフレークを防ぐ。
    -   採らなかった案: 失敗が観測された `cmd/yt2column` のみを対象とする案。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
-   `AC-05`（後述の §3.1）の繰り返し実行の回数は 3 回とし、`AC-01`・`AC-02` はリポジトリのローカル設定（`gc.auto=0`・`maintenance.auto=false`、`02_architecture.md` 1 章）が `git config --get` で読めることを観測可能な条件とする。
    -   理由: issue #1218 は繰り返し実行の具体的な回数を定めていないため、先行タスク（0134）に合わせて測定可能な基準として 3 回を置いた。また、`git-receive-pack` を含むすべての git 実行に効かせるためローカル設定を採ることを設計確認で人と合意した。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   共有スナップショットを使う git フィクスチャで自動メンテナンス（`git gc --auto` および `git maintenance run --auto`）が走らないようにし、`CopyTo` 時の `maintenance.lock` 競合によるフレークをなくす。
-   設定の無効化が外れたときにテストで検出できるようにする。

### 2.2. スコープ (In Scope)

-   `cmd/yt2column` の共有スナップショット用 git フィクスチャ（`gitFixture`）での自動メンテナンス無効化と、その設定を確かめるテスト。
-   `internal/mergepr` の共有スナップショット用 git フィクスチャ（`takeIn` の `Origin` と `Work`）での自動メンテナンス無効化と、その設定を確かめるテスト。

### 2.3. スコープ外 (Out of Scope)

-   `internal/snapshottest` のコピー処理の変更（1 章の決定により、作る側のみを直す）。
-   製品のコード（テストビルドタグのない `.go` ファイル）および既存テストの判定ロジックの変更。
-   共有スナップショットを使わないテスト用 git リポジトリ（`internal/mergepr` の `newGitRepo` など）の変更。共有スナップショットの `CopyTo` と競合しないため対象外とする。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: 共有スナップショット用 git フィクスチャの自動メンテナンス無効化

`cmd/yt2column` の `gitFixture` および `internal/mergepr` の `takeIn` が作成するリポジトリにおいて、git の自動ガベージコレクション（`gc.auto`）および自動メンテナンス（`maintenance.auto`）が無効になっていること。

**Acceptance Criteria**:
-   **AC-01**: `cmd/yt2column` の `gitFixture` が作成し共有スナップショットからコピーされたリポジトリで、`git config --get gc.auto` が `0` を返し、`git config --get maintenance.auto` が `false` を返すこと。
-   **AC-02**: `internal/mergepr` の `takeIn` が作成し共有スナップショットからコピーされた `Origin`（bare リポジトリ）および `Work`（作業ツリー）の両方で、`git config --get gc.auto` が `0` を返し、`git config --get maintenance.auto` が `false` を返すこと。
-   **AC-03**: 共有スナップショットと再構築したリポジトリの一致を確かめる既存のテスト（`TestFixtureSnapshotsMatchRebuilt` および `internal/mergepr/takein_snapshot_test.go` のテスト）が引き続き通ること。

#### F-002: 変更範囲の限定と回帰防止

本タスクの変更はテストコードに限られ、壊し確認および繰り返し実行で安定性が確かめられること。

**Acceptance Criteria**:
-   **AC-04**: 実装 PR の差分は、`cmd/yt2column` と `internal/mergepr` のテストコード（`*_test.go` および `//go:build test` を持つ `test_helpers_*.go`）と本タスクのディレクトリ（`docs/tasks/0136_snapshot_git_maintenance/`）に限られ、製品のコードおよび `internal/snapshottest` への変更を含まないこと。
-   **AC-05**: `go test -tags test -count=1 ./cmd/yt2column ./internal/mergepr` を 3 回繰り返し実行しても、`maintenance.lock` の競合を含むエラーなくすべて通ること。
-   **AC-06**: `make test`、`make lint`、および CI の `Documentation guard` ジョブが通ること。
-   **AC-07**: 自動メンテナンス無効化の設定を 1 つ外す壊し確認を実施し、競合そのものの再現が難しい旨と確かめた範囲を記録すること。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   共有スナップショットの構築コストを実質的に増やさないこと。

### 4.2. セキュリティ (Security)

-   N/A。`_context.md`「Conditional-guide trigger」のいずれにも該当しない（テスト用の一時ローカル git リポジトリの設定変更のみであり、`yt-dlp`・API キー・キャッシュ・ネットワーク通信・信頼できない入力を扱わない）。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   macOS および Linux（CI の `Documentation guard` ジョブを含む）の両方で、`gc.auto=0` と `maintenance.auto=false` が有効に機能すること。

### 4.4. 互換性 (Compatibility)

-   既存の git 設定シナリオテスト（`rrConfigScenarios`、`cmd/yt2column/review_records_test.go:810-822`）や、`TestFixtureSnapshotsMatchRebuilt`・`takein_snapshot_test.go` の比較条件と衝突しないこと。

### 4.5. 保守性 (Maintainability)

-   自動メンテナンス無効化の設定を共有スナップショットを構築する入口に集約し、設定の欠落を検証できる形に保つこと。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」および `CLAUDE.md` の規約に従う。
-   Go のソースコードのコメント・識別子・文字列リテラルは英語で書く。
-   信頼できない入力の境界は本タスクに存在しないため、該当する規則は適用しない。

## 6. 用語集 (Glossary)

-   **共有スナップショット**: `internal/snapshottest` によりテストプロセス内で 1 回だけ構築し、各テストケースの一時ディレクトリへコピーして再利用するディレクトリ状態。
-   **自動メンテナンス**: `git merge`・`git commit`・`git receive-pack` などの後に git が自動起動する `git maintenance run --auto` および `git gc --auto`。`gc.auto=0` と `maintenance.auto=false` で無効化できる。
-   **壊し確認**: 確かめの対象を壊して、確かめが失敗することを確かめる手順（`docs/translation_glossary.md`）。

## 変更履歴

- 2026-11-29 承認（isseis、#1220）
