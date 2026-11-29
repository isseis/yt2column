# アーキテクチャ設計書：共有スナップショット用 git フィクスチャの自動メンテナンス無効化

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-29 |
| Review date | 2026-11-29 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像

本タスクでは、共有スナップショット（`internal/snapshottest`）で git リポジトリを共有する 2 つのテストフィクスチャ（`cmd/yt2column` の `gitFixture` と `internal/mergepr` の `takeIn`）の初期化時に、リポジトリのローカル設定に `gc.auto=0` と `maintenance.auto=false` を書き込む（[01_requirements.md](01_requirements.md)（以下、要件書）F-001）。製品のコードおよび `internal/snapshottest` は変えない（F-002）。

**設計原則:**

-   原因側（スナップショットの構築側）で止める。 共有スナップショットの構築中に起動した git で自動メンテナンスがバックグラウンド実行されないようにし、`CopyTo` との競合を根本から防ぐ。
-   ローカル設定（`.git/config` / `origin.git/config`）に固定する。 コマンドラインの `-c` オプションではなくリポジトリのローカル設定に書くことで、`git push` で `origin.git` 側に起動する `git-receive-pack` を含め、そのリポジトリに対するすべての git 実行で自動メンテナンスを止める。
-   既存のテスト契約を壊さない。 スナップショットと再構築リポジトリの比較（`TestFixtureSnapshotsMatchRebuilt`・`takein_snapshot_test.go`）および git 設定シナリオテスト（`rrConfigScenarios`）と整合する形を保つ。

**設計の際に決めたこと（2026-11-29）:**

-   自動メンテナンスの無効化は、各リポジトリのローカル設定（`git config gc.auto 0`、`git config maintenance.auto false`）のみで行う。`gitIn` や `gitInput` のコマンドライン引数に `-c` は足さない。
    -   理由: `internal/mergepr` の `takeIn` では `Work` から `Origin`（bare リポジトリ）へ `git push` する際、`Origin` 側で動く `git-receive-pack` にクライアントの `-c` が渡らないため、ローカル設定が必須である。ローカル設定はスナップショットのコピー後にも残るため、フィクスチャ経由以外の git 呼び出しにも効く。初期化直後に設定すれば、`init`・`clone` 以降のすべての `commit`・`merge`・`push` に適用され、二重の設定を避けられる。
    -   採らなかった案: ローカル設定に加えて `gitIn`・`gitInput` にも毎回 `-c gc.auto=0 -c maintenance.auto=false` を付ける案。
    -   人が選んだ。
    -   ADR: なし。テストヘルパー内の閉じた設計であり、他タスクや製品コンポーネントを拘束しない。
-   「直し方を壊すと失敗する」ことの検証は、共有スナップショットからコピーしたリポジトリに対して `git config --get gc.auto`（期待値 `0`）と `git config --get maintenance.auto`（期待値 `false`）を確かめるユニットテストを `cmd/yt2column` と `internal/mergepr` に追加して行う。
    -   理由: `maintenance.lock` の競合は macOS で再現せず Linux CI でもまれにしか起きない（issue #1218）。ローカル設定の検証は OS に依存せず決定的に実行でき、設定を 1 つ外せば必ず失敗する。
    -   採らなかった案: 設定テストに加えて、実際に `git maintenance` の自動起動条件を満たした状態で動かないことを確かめるテストも追加する案（大量の未パックオブジェクト（loose object）の作成や git 内部条件への依存が必要になり、遅く壊れやすい）。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。

本書の行番号は、コミット `694c769f`（`origin/main`）で確かめた。

概念モデルおよびシステム構成の Mermaid 図は省く。変更は既存テストフィクスチャの初期化にローカル設定を 2 項目足すのみであり、コンポーネントの構成や関係は変わらない（`docs/dev/conventions/requirements_process.md`「Simple Process」の「May be omitted」）。

## 2. システム構成

N/A。コンポーネントの構成とデータの流れを変えない。

## 3. コンポーネント設計

### 3.1. 変更するファイルと責務

| ファイル | 変更 | 責務 |
|---|---|---|
| `cmd/yt2column/test_helpers_gitfixture.go` | 変更 | `newGitFixtureIn` で `git init` の直後に `gc.auto=0` と `maintenance.auto=false` をローカル設定に書く（AC-01） |
| `cmd/yt2column/fixture_snapshot_test.go` | 変更 | 共有スナップショットからコピーした `gitFixture` のリポジトリで `gc.auto=0` と `maintenance.auto=false` が設定されていることを確かめるテストを追加する（AC-01） |
| `internal/mergepr/test_helpers_git.go` | 変更 | `buildTakeInBase` で `Origin`（bare リポジトリ）と `Work`（作業ツリー）の両方のローカル設定に `gc.auto=0` と `maintenance.auto=false` を書く（AC-02） |
| `internal/mergepr/takein_snapshot_test.go` | 変更 | 共有スナップショットからコピーした `takeIn` の `Origin` と `Work` の両方で `gc.auto=0` と `maintenance.auto=false` が設定されていることを確かめるテストを追加する（AC-02） |
| `docs/tasks/0136_snapshot_git_maintenance/_checks/check_scope.sh` | 追加 | 実装 PR の変更ファイルが許可範囲に収まっていることを確かめる一時スクリプト（AC-04） |

製品のコードおよび `internal/snapshottest/snapshot.go` は変更しない（AC-04）。新しいテストヘルパーファイルは追加しない（`docs/dev/conventions/test_organization.md`）。

### 3.2. `cmd/yt2column` の `gitFixture`

-   `cmd/yt2column` で共有スナップショットの git リポジトリを構築する入口は `newGitFixtureIn`（`cmd/yt2column/test_helpers_gitfixture.go:50-60`）に集約されている。`buildRRBase`（`cmd/yt2column/review_records_test.go:171`）および `buildHRDBase`（`cmd/yt2column/high_review_decision_test.go:52`）はいずれも `newGitFixtureIn` を呼び、`loadRRConfigGroup` や `loadRRCase` は `loadRRBase` のコピーの上に構築する（`cmd/yt2column/review_records_test.go:885-895`）。
-   `newGitFixtureIn` が `git init -q -b main <repo>` を実行した直後に、同じリポジトリに対して `gc.auto` を `0`、`maintenance.auto` を `false` に設定する。
-   これにより、スナップショット構築時の `commit`・`merge` およびコピー後のリポジトリで自動メンテナンスが走らなくなる。

### 3.3. `internal/mergepr` の `takeIn`

-   `internal/mergepr` で共有スナップショットの git リポジトリを構築する入口は `buildTakeInBase`（`internal/mergepr/test_helpers_git.go:283-292`）である。`takeInBaseKind` が `buildTakeInBase` で空の `origin.git`（bare）と `work`（clone）を作り、`takeInConflictKind`・`takeInPushFlowKind` は `initTakeInDir` 経由でそのコピーの上に構築する（`internal/mergepr/mergemain_test.go:617-645`）。
-   `buildTakeInBase` は現在 `k.Work` に `user.name`・`user.email`・`commit.gpgSign`・`core.ignorecase` を設定しているが、`gc.auto` と `maintenance.auto` は `k.Origin`・`k.Work` のいずれにも設定していない。
-   `buildTakeInBase` で、`k.Origin`（`OriginGit`）と `k.Work`（`Git`）の両方に `gc.auto` を `0`、`maintenance.auto` を `false` に設定する。
-   `k.Origin` にも設定することで、`conflictSetup` などの `git push` で起動する `git-receive-pack` が `origin.git` で自動メンテナンスを走らせるのを防ぐ。

### 3.4. 既存テストとの整合

-   `TestFixtureSnapshotsMatchRebuilt`（`cmd/yt2column/fixture_snapshot_test.go:87-185`）は、`repoShape`（`:40`）で `git config --local --list` を比較する。コピー元と再構築の両方が `newGitFixtureIn` を通るため、同じ 2 行が両方に現れ出力は一致する（AC-03）。
-   `internal/mergepr/takein_snapshot_test.go` は、`takeInShape`（`:61-62`）で `Origin` と `Work` の `git config --local --list` を比較する。コピー元と再構築の両方が `buildTakeInBase` を通るため、出力は一致する（AC-03）。
-   `rrConfigScenarios`（`cmd/yt2column/review_records_test.go:810-822`）が検査する設定キー（`diff.noprefix`・`color.diff`・`diff.external`・`core.abbrev`・`diff.relative`・`diff.upper.textconv`・`i18n.logOutputEncoding`・`core.quotePath`）は `gc.auto`・`maintenance.auto` と重複しない。
-   なお、`internal/mergepr/test_helpers_git.go:52-67` の `newGitRepo` は共有スナップショットを使わないため変更しない（要件書 2.3 節）。

## 4. エラーハンドリング設計

N/A。新しいエラー型やエラーメッセージ形式は導入しない。`git config` が失敗した場合は、既存の `gitFixture.gitIn`（`cmd/yt2column/test_helpers_gitfixture.go:106-108`、`gitFixture.git` から呼ばれる）および `takeIn.gitInput`（`internal/mergepr/test_helpers_git.go:383-389`）が `t.Fatalf` で即座にテストを落とす。

## 5. セキュリティ考慮事項

N/A。要件書 4.2 節のとおり、`_context.md` の「Conditional-guide trigger」に該当しない。

## 6. 処理フロー詳細

N/A。既存の初期化フローに `git config` の設定を 2 項目足すのみであり、新しい処理フローや状態遷移はない。

## 7. テスト戦略

### 7.1. ユニットテスト戦略

-   `cmd/yt2column/fixture_snapshot_test.go` に、共有スナップショットからコピーした `gitFixture` のリポジトリで `git config --get gc.auto` が `0`、`git config --get maintenance.auto` が `false` であることを確かめるテストを追加する（AC-01）。
-   `internal/mergepr/takein_snapshot_test.go` に、共有スナップショットからコピーした `takeIn` の `Origin` と `Work` の両方で `git config --get gc.auto` が `0`、`git config --get maintenance.auto` が `false` であることを確かめるテストを追加する（AC-02）。
-   既存の `TestFixtureSnapshotsMatchRebuilt` および `takein_snapshot_test.go` の全テストが引き続き通ることを確かめる（AC-03）。

### 7.2. 統合テスト戦略

N/A。外部サービスとの連携や統合テストは対象外である。

### 7.3. セキュリティテスト戦略

N/A。5 章のとおりセキュリティ対象外である。

### 7.4. 壊し確認と繰り返し実行

-   実装時に、`newGitFixtureIn` と `buildTakeInBase`（`Origin`・`Work`）から `gc.auto` または `maintenance.auto` の設定を一時的に外し、対応するユニットテストが失敗することを確かめる（壊し確認）。結果はコミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。
-   `go test -tags test -count=1 ./cmd/yt2column ./internal/mergepr` を 3 回繰り返し実行し、`maintenance.lock` の競合を含めエラーなく通ることを確かめる（AC-05）。
-   `make test` および `make lint` が通ることを確かめる（AC-06）。

## 8. 実装優先順位

本タスクは 1 フェーズで実装する。

1.  **フェーズ 1: 共有スナップショット用 git フィクスチャの自動メンテナンス無効化と検証**
    -   `internal/mergepr/test_helpers_git.go` の更新と `internal/mergepr/takein_snapshot_test.go` へのテスト追加
    -   `cmd/yt2column/test_helpers_gitfixture.go` の更新と `cmd/yt2column/fixture_snapshot_test.go` へのテスト追加
    -   壊し確認、繰り返し実行、グリーンゲート（`make test && make lint`）の確認

## 9. 将来の拡張性

今後、`internal/snapshottest` を使って git リポジトリを共有する新しいテストフィクスチャを追加する場合は、同様に初期化時に `gc.auto=0` と `maintenance.auto=false` をローカル設定に書く必要がある。必要になった時点で共通の初期化ヘルパーへ切り出すことを検討するが、現時点では 2 か所のみであり YAGNI に従い各パッケージの既存ヘルパーに置く。

## 変更履歴

- 2026-11-29 承認（isseis、#1220）
