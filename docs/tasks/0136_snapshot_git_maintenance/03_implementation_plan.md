# 実装計画書：共有スナップショット用 git フィクスチャの自動メンテナンス無効化

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-11-29 |
| Review date | 2026-11-29 |
| Reviewer | isseis |
| Comments | - |

本計画の F-NNN・AC-NN は [01_requirements.md](01_requirements.md)（以下、要件書）の項番を、節番号は [02_architecture.md](02_architecture.md)（以下、設計書）の節を指す。本タスクに `design_handoff.md` と `implementation_handoff.md` はない。

## 1. 実装の概要 (Implementation Overview)

### 1.1. 目的

`cmd/yt2column` の `gitFixture` と `internal/mergepr` の `takeIn`（`Origin` と `Work`）の初期化時に、`gc.auto=0` と `maintenance.auto=false` をローカル設定に書き込み、共有スナップショットの `CopyTo` と git の自動メンテナンスが競合しないようにする（F-001）。あわせて設定を確かめるユニットテストを追加し、壊し確認・繰り返し実行・グリーンゲート（`make test && make lint`）で品質を確かめる（F-002）。

### 1.2. 実装の原則

-   製品のコードおよび `internal/snapshottest` は変更しない（AC-04）。
-   自動メンテナンスの無効化は各リポジトリのローカル設定のみで行い、`gitIn` や `gitInput` のコマンドライン引数には `-c` を足さない（設計書 1 章）。
-   Go のソースコードのコメント・識別子・文字列リテラルは英語で書く。
-   新しいテストヘルパーファイルは追加せず、既存の `test_helpers_*.go` と `*_test.go` を更新する（`docs/dev/conventions/test_organization.md`）。

### 1.3. 計画の際に決めたこと（2026-11-29）

-   1 フェーズ・1 PR で実装する。
    -   理由: 変更対象は 2 パッケージのテストコード計 4 ファイルのみで、変更内容も同型であり、1 本の PR でまとめてレビューする方が見通しがよい。
    -   採らなかった案: パッケージごとに 2 フェーズ・2 PR に分ける案。
    -   人が選んだ。
    -   ADR: なし。本タスクの中で閉じる。
-   本計画書のステップは `- [ ] **ステップ 1-M**` の形式で書く。
    -   ADR: なし。本タスクの中で閉じる。

### 1.4. 既存コード調査結果

コミット `694c769f`（`origin/main`）で確かめた。

-   `internal/snapshottest` の利用者（`rg -n 'snapshottest' --glob '*.go'`）は、`cmd/yt2column`（`test_helpers_gitfixture.go`・`review_records_test.go`・`high_review_decision_test.go`・`main_test.go`）と `internal/mergepr`（`test_helpers_git.go`・`mergemain_test.go`・`main_test.go`）の 2 パッケージのみである（ほかは `internal/snapshottest` 自身と `internal/pipeline/pipeline_test.go:547` のパッケージ一覧）。
-   `cmd/yt2column/test_helpers_gitfixture.go:50-60` の `newGitFixtureIn` は `f.gitIn(dir, "init", "-q", "-b", "main", f.repo)` の後に `gc.auto`・`maintenance.auto` を設定していない。`buildRRBase`（`review_records_test.go:171`）と `buildHRDBase`（`high_review_decision_test.go:52`）はいずれも `newGitFixtureIn` を使う。
-   `internal/mergepr/test_helpers_git.go:283-292` の `buildTakeInBase` は `k.Origin`（bare）を `git init` し、`k.Work` を `git clone` したあと、`k.Work` に `user.name`・`user.email`・`commit.gpgSign`・`core.ignorecase` を設定しているが、`gc.auto`・`maintenance.auto` は `k.Origin`・`k.Work` のどちらにも設定していない。`takeIn.OriginGit`（`:401-404`）と `takeIn.Git`（`:395-398`）が既に存在する。
-   `cmd/yt2column/fixture_snapshot_test.go:87` の `TestFixtureSnapshotsMatchRebuilt` と `internal/mergepr/takein_snapshot_test.go:150` の `TestTakeInSnapshotsMatchRebuilt` は、それぞれ `repoShape`（`:40`）と `takeInShape`（`:61-62`）で `git config --local --list` を比較する。
-   外部ツールの仕様確認（`git version 2.50.1`、`man git-config`）: `gc.auto=0` は `git gc --auto` のすべての自動実行を無効化し、`maintenance.auto=false`（既定 `true`）は `git maintenance run --auto` の自動実行を無効化する。本番の `internal/cmdrunner/git.go:26-27` でも同じ設定値の組を使っている。

## 2. 実装のステップ (Implementation Steps)

### フェーズ 1: 共有スナップショット用 git フィクスチャの自動メンテナンス無効化と検証（設計書 3 章・7 章、AC-01〜AC-07）

- [x] **ステップ 1-1**: `internal/mergepr` の `takeIn` での自動メンテナンス無効化とテスト追加（AC-02・AC-03・AC-07）
    - 変更するファイル: `internal/mergepr/test_helpers_git.go`、`internal/mergepr/takein_snapshot_test.go`
    - 設計書 3.3 節のとおり、`buildTakeInBase` で `k.Origin`（`k.OriginGit`）と `k.Work`（`k.Git`）の両方に `gc.auto=0` と `maintenance.auto=false` をローカル設定として書き込む
    - `internal/mergepr/takein_snapshot_test.go` に `TestTakeInDisablesAutoMaintenance` を追加し、共有スナップショットからコピーした `takeIn` の `Origin` と `Work` の両方で `git config --get gc.auto` が `0`、`git config --get maintenance.auto` が `false` であることを確かめる
    - 壊し確認: `buildTakeInBase` の `Origin`・`Work` それぞれについて `gc.auto` と `maintenance.auto` の設定を 1 つずつ一時的に外し、いずれの場合も `TestTakeInDisablesAutoMaintenance` が失敗することを確かめ、設定を元に戻してから結果をコミットメッセージに記録する
    - 完了条件: `go test -tags test -race -count=1 ./internal/mergepr` が通り、`TestTakeInDisablesAutoMaintenance` と `TestTakeInSnapshotsMatchRebuilt` が通過する

- [x] **ステップ 1-2**: `cmd/yt2column` の `gitFixture` での自動メンテナンス無効化とテスト追加（AC-01・AC-03・AC-07）
    - 変更するファイル: `cmd/yt2column/test_helpers_gitfixture.go`、`cmd/yt2column/fixture_snapshot_test.go`
    - 設計書 3.2 節のとおり、`newGitFixtureIn` で `git init` の直後に `f.git("config", ...)` で `gc.auto=0` と `maintenance.auto=false` をローカル設定として書き込む
    - `cmd/yt2column/fixture_snapshot_test.go` に `TestGitFixtureDisablesAutoMaintenance` を追加し、共有スナップショットからコピーした `gitFixture` のリポジトリで `git config --get gc.auto` が `0`、`git config --get maintenance.auto` が `false` であることを確かめる
    - 壊し確認: `newGitFixtureIn` の `gc.auto` と `maintenance.auto` の設定を 1 つずつ一時的に外し、いずれの場合も `TestGitFixtureDisablesAutoMaintenance` が失敗することを確かめ、設定を元に戻してから結果をコミットメッセージに記録する
    - 完了条件: `go test -tags test -race -count=1 ./cmd/yt2column` が通り、`TestGitFixtureDisablesAutoMaintenance` と `TestFixtureSnapshotsMatchRebuilt` が通過する

- [x] **ステップ 1-3**: 変更範囲の一時スクリプト・繰り返し実行・グリーンゲートの確認（AC-04・AC-05・AC-06・AC-07）
    - 追加・変更するファイル: `docs/tasks/0136_snapshot_git_maintenance/_checks/check_scope.sh`、`docs/tasks/0136_snapshot_git_maintenance/03_implementation_plan.md`（§7 の記録の追記のみ）
    - `docs/dev/conventions/requirements_process.md` §4「Temporary scripts (`_checks/`)」に従い、`origin/main` とのマージベースから対象コミットまでの変更ファイル一覧が許可範囲（`cmd/yt2column` と `internal/mergepr` のテストコード、および `docs/tasks/0136_snapshot_git_maintenance/`）に収まることを確かめる一時スクリプト `_checks/check_scope.sh` を作成する。作成したスクリプトがコミット済みの内容の上で少なくとも 1 つの壊し方で失敗することを確認し、結果を §7.1 に記録する（テストはコミットしない）
    - `go test -tags test -count=1 ./cmd/yt2column ./internal/mergepr` を 3 回繰り返し実行し、`maintenance.lock` の競合を含むエラーなく通ることを確かめ、結果と「macOS では競合そのものが再現しないため設定の検証テストと繰り返し実行で確かめた」旨を §7.2 に記録する
    - `make test && make lint`（グリーンゲート）を実行し、すべて通ることを確かめる
    - 完了条件: グリーンゲートが通り、`_checks/check_scope.sh` の実行結果・壊し記録（§7.1）および繰り返し実行・再現範囲の記録（§7.2）がコミットされている

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

1.  **M1（`internal/mergepr` 完了）**: ステップ 1-1 完了。`takeIn` の `Origin`・`Work` の自動メンテナンス無効化とテスト・壊し確認が完了する。
2.  **M2（`cmd/yt2column` 完了）**: ステップ 1-2 完了。`gitFixture` の自動メンテナンス無効化とテスト・壊し確認が完了する。
3.  **M3（検証・PR 作成可能）**: ステップ 1-3 完了。変更範囲の確認（`_checks/check_scope.sh`）・3 回繰り返し実行・グリーンゲートが通過し、結果の記録が完了する。

### 3.2 PR 構成

本計画は単一フェーズであり、すべてのステップ（ステップ 1-1〜1-3）を 1 本の PR で実装する。

**実装モデル要件**: low

**判定理由**: 実装モデル要件の引き上げ条件（未経験の設計判断、パネルモードの条件、既存コード調査結果での複数案の競合、条件付きチェックの 2 件以上の該当、高リスクな手順）のいずれも該当しない。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

-   **ユニットテスト**: `TestTakeInDisablesAutoMaintenance`（`internal/mergepr/takein_snapshot_test.go`）と `TestGitFixtureDisablesAutoMaintenance`（`cmd/yt2column/fixture_snapshot_test.go`）で、共有スナップショットからコピーしたリポジトリの `gc.auto`・`maintenance.auto` を直接検証する。
-   **既存テストとの整合**: `TestTakeInSnapshotsMatchRebuilt`・`TestFixtureSnapshotsMatchRebuilt`・`TestReviewRecordsCoverage`（`rrConfigScenarios` を含む）が回帰なく通ることを確かめる。
-   **繰り返し実行**: `go test -tags test -count=1 ./cmd/yt2column ./internal/mergepr` を 3 回連続実行する（AC-05）。
-   **グリーンゲート**: `make test && make lint` を実行する（AC-06）。
-   **ビルドタグ**: 変更する `test_helpers_*.go` は既存の `//go:build test` を維持する（新規ファイルは追加しない）。

## 5. リスク管理 (Risk Management)

-   **技術的リスク**: macOS では `maintenance.lock` 競合そのものを再現できないため、手元だけではバックグラウンドの競合消失を直接観測できない。
    -   **軽減策**: `git-config(1)` の仕様に基づき `gc.auto=0` と `maintenance.auto=false` の両方をローカル設定に固定し、設定の有無をユニットテストで決定的に検証する。あわせて Linux の CI（`Documentation guard` ジョブ）で通過を確認する。
-   **既存テストへの影響リスク**: ローカル設定の追加により `git config --local --list` の出力が増える。
    -   **軽減策**: コピー元と再構築の両方が同じ初期化関数を通るため一致が保たれる。実装時に `TestFixtureSnapshotsMatchRebuilt` と `TestTakeInSnapshotsMatchRebuilt` を実行して確かめる。

## 6. 実装チェックリスト (Implementation Checklist)

- [x] ステップ 1-1: `internal/mergepr` の `takeIn` で自動メンテナンスを無効化し、テストと壊し確認を完了した
- [x] ステップ 1-2: `cmd/yt2column` の `gitFixture` で自動メンテナンスを無効化し、テストと壊し確認を完了した
- [x] ステップ 1-3: `_checks/check_scope.sh` の作成・壊し確認・実行、3 回繰り返し実行、`make test && make lint` を完了した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1221
- [x] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 検証区分 | 検証対象 | 対応ステップ |
|---|---|---|---|
| AC-01 | `test` | `cmd/yt2column/fixture_snapshot_test.go::TestGitFixtureDisablesAutoMaintenance` | ステップ 1-2 |
| AC-02 | `test` | `internal/mergepr/takein_snapshot_test.go::TestTakeInDisablesAutoMaintenance` | ステップ 1-1 |
| AC-03 | `test` | `cmd/yt2column/fixture_snapshot_test.go::TestFixtureSnapshotsMatchRebuilt`、`internal/mergepr/takein_snapshot_test.go::TestTakeInSnapshotsMatchRebuilt` | ステップ 1-1、1-2 |
| AC-04 | `diff` | `docs/tasks/0136_snapshot_git_maintenance/_checks/check_scope.sh`（実行出力と両コミット ID は本表の直後の実行記録に置く。壊し記録と一時スクリプトの記録枠は §7.1） | ステップ 1-3 |
| AC-05 | `test` | `go test -tags test -count=1 ./cmd/yt2column ./internal/mergepr` の 3 回繰り返し実行（結果を §7.2 に記録） | ステップ 1-3 |
| AC-06 | `test`, `static` | `make test` および `make lint`（CI の `Documentation guard` は PR 上で確認） | ステップ 1-3 |
| AC-07 | `manual` | ステップ 1-1・1-2 の壊し確認（コミットメッセージの記録を PR レビューで確認）および §7.2 の再現範囲の記録の確認 | ステップ 1-1、1-2、1-3 |

AC-04 の実行記録:

- マージベース: `89993ac950287995616f7e1fecd76f5d74944ac9`
- 対象コミット: `da17e4c38ee1e645715dee32941e7a6cad8e0043`

実行出力:

```text
merge-base: 89993ac950287995616f7e1fecd76f5d74944ac9
commit: da17e4c38ee1e645715dee32941e7a6cad8e0043
changed files:
cmd/yt2column/fixture_snapshot_test.go
cmd/yt2column/test_helpers_gitfixture.go
docs/tasks/0136_snapshot_git_maintenance/03_implementation_plan.md
docs/tasks/0136_snapshot_git_maintenance/_checks/check_scope.sh
internal/mergepr/takein_snapshot_test.go
internal/mergepr/test_helpers_git.go
OK: all changed files are within scope
```

### 7.1. 一時スクリプトの記録

-   **Script**: `docs/tasks/0136_snapshot_git_maintenance/_checks/check_scope.sh` — 実装 PR の変更ファイル一覧が許可範囲（`cmd/yt2column`・`internal/mergepr` のテストコードと `docs/tasks/0136_snapshot_git_maintenance/`）に収まり、`test_helpers_*.go` はテスト用のビルドタグを持つ行で始まり、製品のコードと `internal/snapshottest` に変更がないことを確かめる（AC-04）。
-   **Checks**: `changed_files_within_scope`（少なくとも 1 つの壊し方で失敗することを確かめる）。
-   **Planned runs**: PR 作成前に `/runplan` が実行する。
-   **Breakage record**: `da17e4c38ee1` の内容で確かめた。このスクリプトはコミットした内容の差分を読むため、壊し方は一時コミットとして入れ、確かめた後に `git reset --hard` で捨てた。どれも作業ツリーには何も残していない。
    -   `internal/snapshottest/snapshot.go` に 1 行のコメントを足した: そのパスを `out of scope:` に挙げ、`FAIL: changed files outside the allowed scope` を標準エラーに出して終了コード 1 で失敗した。
    -   `cmd/yt2column/test_helpers_scope_probe.go` をビルドタグの行なしで足した: `test helper without a test build tag: cmd/yt2column/test_helpers_scope_probe.go` を標準エラーに出して終了コード 1 で失敗した。
    -   `internal/snapshottest/snapshot.go` を `docs/tasks/0136_snapshot_git_maintenance/` へ移した: 名前変更の検出を切ってあるため移動元のパスも一覧に残り、`out of scope: internal/snapshottest/snapshot.go` を出して終了コード 1 で失敗した。
    -   読めない入力を合格にしないことは、`$TMPDIR` の使い捨てのリポジトリで変更した `test_helpers_*.go` の blob を消して確かめた: `cannot read the test helper: cmd/yt2column/test_helpers_x.go` を出して終了コード 1 で失敗した。
-   **Run record**: AC-04 の実行記録（本表の直後）に、実行出力と両コミット ID を置いた。

### 7.2. 繰り返し実行と再現範囲の記録

`16c27c1526f0` の内容に対して `go test -tags test -count=1 ./cmd/yt2column ./internal/mergepr` を 3 回続けて実行し、3 回とも 2 パッケージが `ok` で終わり、`maintenance.lock` の競合を含むエラーは出なかった。

```text
=== run 1
ok  	github.com/isseis/yt2column/cmd/yt2column	55.029s
ok  	github.com/isseis/yt2column/internal/mergepr	22.921s
=== run 2
ok  	github.com/isseis/yt2column/cmd/yt2column	54.377s
ok  	github.com/isseis/yt2column/internal/mergepr	23.402s
=== run 3
ok  	github.com/isseis/yt2column/cmd/yt2column	54.804s
ok  	github.com/isseis/yt2column/internal/mergepr	22.705s
```

macOS では `maintenance.lock` の競合そのものが再現しないため、バックグラウンドのメンテナンスが走らなくなったことは直接には観測していない。代わりに、コピー元の各リポジトリのローカル設定に `gc.auto=0` と `maintenance.auto=false` が残ることを `TestTakeInDisablesAutoMaintenance`・`TestGitFixtureDisablesAutoMaintenance` で確かめた。3 回繰り返したのは macOS のこの環境だけで、Linux では CI の `Test` ジョブ（`make test-ci`、`-race -count=1`、1 回、2 パッケージとも）と `Documentation guard` ジョブ（`go test -tags test -count=1`、1 回、`./cmd/yt2column` のみ）が通ることを PR 上で確かめる範囲とした。

## 8. 成功基準 (Success Criteria)

-   AC-01〜AC-07 がすべて満たされている。
-   壊し確認で、設定を 1 つ外したときに追加テストが失敗することが確かめられ、コミットメッセージに記録されている。
-   `make test` と `make lint` がエラーなく通る。
-   PR 上で CI の `Documentation guard` ジョブを含む必須チェックが通る。

## 9. 次のステップ (Next Steps)

1.  本 3 文書 PR のレビューを受け、`/runpr` で承認・マージする。
2.  承認・マージ後、`/runplan 0136` でフェーズ 1 を実装し、実装 PR を開く。

## 変更履歴

- 2026-11-29 承認（isseis、#1220）
