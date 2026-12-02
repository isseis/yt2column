# 実装計画書：internal/ytdlpsource の公開の番兵を固定するガード

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-03 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md) と [02_architecture.md](02_architecture.md) に従い、公開の番兵を数える関数を `internal/sentineltestutil` に置き、`internal/transcript` のガードをそれに替え、`internal/ytdlpsource` に公開の番兵が 0 個であることを固定するガードを置く。

**実装原則:**

-   変えるのは `02_architecture.md` §2.1 の表の箇所、本タスクの `_checks/`、本計画書の進捗と記録だけである。
-   Go のコメント、識別子、文字列リテラルは英語で書く。
-   テストを書いた後、対象を壊してテストが失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。

### 1.1. 既存コード調査結果

`origin/main`（`87c79727`）で確かめた。

-   `internal/transcript/sentinel_test.go`: `TestExportedSentinelErrorsUnchanged`（18 行目）、`exportedErrNames`（49 行目）、`parsePackageFile`（73 行目）。`internal/transcript` の中で `exportedErrNames` と `parsePackageFile` を使うのはこのファイルだけである（`git grep -n 'exportedErrNames\|parsePackageFile' -- internal/transcript` の結果が、このファイルの 4 行だけ）。
-   `internal/ytdlpsource/json3_test.go`: `parsePackageFile`（478 行目）を `TestTimestampReadingIsUnified`（437 行目）が使う。本タスクでは変えない。
-   `internal/ytdlpsource` の `_test.go` でない `.go` ファイル（`cache.go`・`doc.go`・`exec.go`・`info.go`・`json3.go`・`test_helpers.go`・`test_helpers_cache_seed.go`・`ytdlp.go`）に、公開の番兵はない。
-   `internal/pipeline/pipeline_test.go`: `testOnlyPackageDirs`（540-549 行目）、`TestFakesCarryBuildTag`（556 行目）、`TestPackageReferenceListsPackages`（632 行目）。
-   `internal/maketestutil/make.go`: 1 行目が `//go:build test` のテスト専用のパッケージで、`package_reference.md` の 156 行目に行がある。新しいパッケージの形の手本にする。
-   新しいテストのヘルパーのファイル（`testutil/`・`test_helpers*.go`）は要らない。`internal/sentineltestutil` は、`testOnlyPackageDirs` に並べるテスト専用のパッケージとして置く（`docs/dev/conventions/test_organization.md`、`internal/pipeline/pipeline_test.go:534-539` のコメント）。

### 1.2. 計画の際に決めたこと（2026-12-03）

-   **フェーズと PR の構成:** 補助のパッケージと 2 つのガードは互いに依るので、1 つのフェーズ、1 本の PR にする。`実装モデル要件` は `low`、`自動送信` は `auto` にする。人に問う必要のある未決の選択はなかった。ADR: なし（実装の順序と PR の分け方はこのタスクの中で閉じる）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 公開の番兵のガードの共有と追加

#### ステップ 1-1: `internal/sentineltestutil`

-   **変更対象ファイル:** `internal/sentineltestutil/sentinel.go`（新しいファイル）、`internal/pipeline/pipeline_test.go`、`docs/dev/conventions/package_reference.md`
-   **作業内容:**
    -   [ ] `internal/sentineltestutil/sentinel.go` を置き、`02_architecture.md` §3.1 の `ExportedErrNames` を書く。1 行目は `//go:build test` にし、パッケージの doc コメントを書く。数え方は `internal/transcript/sentinel_test.go` の今の走査（33-40 行目）と `exportedErrNames`（49-69 行目）を移す。
    -   [ ] `internal/pipeline/pipeline_test.go` の `testOnlyPackageDirs` に `internal/sentineltestutil` を足す。
    -   [ ] `docs/dev/conventions/package_reference.md` に `internal/sentineltestutil` の行を足す。書く内容は、責務の要約と `ExportedErrNames` である（ADR-0044 の行の書き方）。
-   **完了条件:** `go test -tags test ./internal/sentineltestutil ./internal/pipeline` が通る。

#### ステップ 1-2: `internal/transcript` のガードの置き換え

-   **変更対象ファイル:** `internal/transcript/sentinel_test.go`
-   **作業内容:**
    -   [ ] `TestExportedSentinelErrorsUnchanged` の走査を `sentineltestutil.ExportedErrNames(t, ".")` の呼び出しに替える。期待する 6 つの名前と失敗のメッセージは変えない。
    -   [ ] 使わなくなった `exportedErrNames` を消す。
    -   [ ] 使わなくなった `parsePackageFile` を消す。
    -   [ ] 壊しての確かめ: `internal/transcript/errors.go` の番兵を一時的に 1 つ足したとき、1 つ消したときに、このガードが失敗することを確かめ、元に戻す。
-   **完了条件:** `go test -tags test -run TestExportedSentinelErrorsUnchanged ./internal/transcript` が通り、壊しての確かめの結果がコミットメッセージにある。

#### ステップ 1-3: `internal/ytdlpsource` のガード

-   **変更対象ファイル:** `internal/ytdlpsource/sentinel_test.go`（新しいファイル）
-   **作業内容:**
    -   [ ] `02_architecture.md` §3.2 の `TestExportedSentinelErrorsUnchanged` を書く。期待する一覧は空、失敗のメッセージは AC-02 の 3 つを示す英語の文にする。1 行目は `//go:build test` にする。
    -   [ ] 壊しての確かめ: 次の変更を 1 つずつ一時的に入れ、ガードが失敗することを確かめ、元に戻す。AC-02 のメッセージが出ることも、そのときの出力で確かめる。
        -   `_test.go` でないファイルに公開の var の番兵を足す。
        -   公開の const の番兵を足す。
        -   グループの宣言（`var ( ... )`）の中に公開の番兵を足す。
        -   `//go:build test` の付いた `test_helpers.go` に公開の番兵を足す。
        -   Go のソースとして解析できない `.go` ファイルを足す（AC-04）。
    -   [ ] 数えないものの確かめ: 次の変更を 1 つずつ一時的に入れ、ガードが通ることを確かめ、元に戻す。
        -   `_test.go` のファイルに公開の番兵を足す。
        -   サブディレクトリの `.go` ファイルに公開の番兵を足す。
        -   `Err` で始まらない公開の var を足す。
-   **完了条件:** `go test -tags test -run TestExportedSentinelErrorsUnchanged ./internal/ytdlpsource` が通り、2 種類の確かめの結果がコミットメッセージにある。

#### ステップ 1-4: AC-07・AC-09 の一時スクリプト

-   **変更対象ファイル:** `docs/tasks/0153_ytdlpsource_sentinel_guard/_checks/test_only_change.sh`（新しいファイル）
-   **作業内容:**
    -   [ ] シェルのスクリプトを置く。マージの基点と PR の先端を受け取り、次の 2 つを確かめる。
        -   AC-09: 差分のファイルがすべて、名前が `_test.go` で終わるか、1 行目が `//go:build test` か、`docs/` の下にあること。
        -   AC-07: 先端の 2 つの `sentinel_test.go` がどちらも `internal/sentineltestutil` を import し、`go/ast` と `go/parser` を import しないこと。
    -   [ ] §7 の一時スクリプトの記録の、壊しての確かめを埋める。各確かめは、少なくとも 1 つの壊し方で失敗する。
-   **完了条件:** スクリプトが先端で通り、壊しての確かめが記録にある。

#### ステップ 1-5: グリーンゲートと記録

-   **変更対象ファイル:** `docs/tasks/0153_ytdlpsource_sentinel_guard/03_implementation_plan.md`（記録だけ）
-   **作業内容:**
    -   [ ] `make fmt` を走らせる。
    -   [ ] `make test` と `make lint` を走らせ、どちらも通ることを確かめる。`make test` の出力に、2 つのパッケージの `TestExportedSentinelErrorsUnchanged` の `--- PASS` の行があることを確かめる（AC-05）。
    -   [ ] `make deadcode` を走らせ、出力がないことを確かめる。
    -   [ ] 一時スクリプトを PR の前に走らせ、その出力と 2 つのコミットの ID を §7 に書く。
    -   [ ] 記録をコミットする。
-   **完了条件:** グリーンゲートと `make deadcode` が通り、一時スクリプトの記録が埋まっている。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

-   **M1（フェーズ 1 完了）:** ステップ 1-1〜1-5 が終わり、グリーンゲートが通り、一時スクリプトの記録がある。

### 3.2 PR 構成

本タスクは 1 つのフェーズ（ステップ 1-1〜1-5）で、実装は 1 本の PR で行う。

**実装モデル要件**: low

**判定理由**: 新しい設計の判断、パネルの条件、競合する手法、2 つ以上の Conditional checks、孤立した高リスクのステップのいずれにも当たらないため。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

-   **ガードのテスト:** `internal/transcript/sentinel_test.go::TestExportedSentinelErrorsUnchanged` と `internal/ytdlpsource/sentinel_test.go::TestExportedSentinelErrorsUnchanged`（`02_architecture.md` §3.2・§7.1）。
-   **既存のテストとの整合:** `internal/pipeline` の `TestFakesCarryBuildTag` と `TestPackageReferenceListsPackages` が、新しいパッケージの 1 行目と `package_reference.md` の行を確かめる。`internal/ytdlpsource` の `TestTimestampReadingIsUnified` は変えない。
-   **`internal/sentineltestutil` 自身のテスト:** 置かない（`02_architecture.md` §7.1）。
-   **実行の経路:** どのテストも `make test` で走る。
-   **一時スクリプト:** `_checks/test_only_change.sh` は、PR の前に 1 回だけ手で走らせる。`make test` と CI は走らせない。

## 5. リスク管理 (Risk Management)

-   **補助の削除:** `parsePackageFile` を `internal/transcript` から消しても、`internal/ytdlpsource/json3_test.go` の同じ名前の関数は別のパッケージにあるので影響しない。`internal/transcript` の中のほかの使い道は §1.1 の検索でないことを確かめた。消した後にビルドが通ることは `make test` で確かめる。

## 6. 実装チェックリスト (Implementation Checklist)

-   [ ] ステップ 1-1: `internal/sentineltestutil`
-   [ ] ステップ 1-2: `internal/transcript` のガードの置き換え
-   [ ] ステップ 1-3: `internal/ytdlpsource` のガード
-   [ ] ステップ 1-4: AC-07・AC-09 の一時スクリプト
-   [ ] ステップ 1-5: グリーンゲートと記録
-   [ ] PR を作成した
-   [ ] PR がマージされた
-   [ ] 次のブランチへ切り替えた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 公開の番兵が 0 個のとき `internal/ytdlpsource` のガードが通る | `test` | `internal/ytdlpsource/sentinel_test.go::TestExportedSentinelErrorsUnchanged` | 1-3 |
| AC-02 | 公開の番兵があるとき失敗し、メッセージが 3 つのことを示す | `test`, `manual` | 同上（壊しての確かめを含む）。メッセージの文は PR のレビューで読む | 1-3 |
| AC-03 | 数える名前の定義（var・const、グループ、`_test.go`、ビルド制約、サブディレクトリ、非公開・`Err` 以外） | `test` | 同上（ステップ 1-3 の 2 種類の確かめを含む） | 1-1, 1-3 |
| AC-04 | 読めない・解析できないときに失敗する | `test` | 同上（解析できないファイルでの確かめを含む） | 1-1, 1-3 |
| AC-05 | ガードが `make test` で走る | `test` | `make test` の出力の `--- PASS` の行 | 1-5 |
| AC-06 | `internal/transcript` のガードが 6 つの名前と今のメッセージを保ち、足しても消しても失敗する | `test` | `internal/transcript/sentinel_test.go::TestExportedSentinelErrorsUnchanged`（壊しての確かめを含む） | 1-2 |
| AC-07 | 2 つのガードが 1 つの定義で数える | `static` | `_checks/test_only_change.sh`（下の一時スクリプトの記録） | 1-1, 1-4 |
| AC-08 | `internal/transcript` のガードにも AC-04 が成り立つ | `test` | AC-04 と同じ関数を通る。`internal/transcript/sentinel_test.go::TestExportedSentinelErrorsUnchanged` は `ExportedErrNames` を呼ぶ（AC-07 の確かめ） | 1-1, 1-2 |
| AC-09 | PR の差分が `_test.go`、`//go:build test` のファイル、`docs/` に限られる | `diff` | `_checks/test_only_change.sh`（下の一時スクリプトの記録） | 1-4, 1-5 |

一時スクリプトの記録（`_checks/test_only_change.sh`）:

-   **スクリプト:** `docs/tasks/0153_ytdlpsource_sentinel_guard/_checks/test_only_change.sh`。マージの基点と PR の先端を比べ、差分のファイルの種類と、2 つのガードの import を確かめる。AC-07 と AC-09 を確かめる。
-   **確かめ:** 差分のファイルの種類。2 つのガードの import。各確かめは、少なくとも 1 つの壊し方で失敗する。
-   **予定する実行:** PR を作る前に 1 回、`/runplan` が走らせる。
-   **テスト:** コミットしない。

## 8. 完了基準 (Success Criteria)

-   AC-01〜AC-09 がすべて確かめられている。
-   `make test`、`make lint`、`make deadcode` が通る。
-   壊しての確かめの結果がコミットメッセージにあり、一時スクリプトの記録が埋まっている。

## 9. 次のステップ (Next Steps)

1. 本 PR（3 つの文書）をレビューし、`/runpr` で承認してマージする。
2. マージの後、`/runplan 0153` でフェーズ 1 を実装し、実装の PR を開く。
