# 実装計画書：internal/ytdlpsource の公開の番兵を固定するガード

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-03 |
| Review date | 2026-12-03 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md) と [02_architecture.md](02_architecture.md) に従い、公開の番兵を数える関数を `internal/sentineltestutil` に置き、`internal/transcript` のガードをそれに替え、`internal/ytdlpsource` に公開の番兵が 0 個であることを固定するガードを置く。

**実装原則:**

-   変えるのは `02_architecture.md` §2.1 の表の箇所、本タスクの `_checks/`、本計画書の進捗と記録だけである。
-   Go のコメント、識別子、文字列リテラルは英語で書く。
-   テストを書いた後、対象を壊してテストが失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。

### 1.1. 既存コード調査結果

`origin/main`（`87c79727`）で確かめた。

-   `internal/transcript/sentinel_test.go`: `TestExportedSentinelErrorsUnchanged`（18 行目）、`exportedErrNames`（49 行目）、`parsePackageFile`（73 行目）。`internal/transcript` の中で `exportedErrNames` と `parsePackageFile` を使うのはこのファイルだけである（`git grep -n 'exportedErrNames\|parsePackageFile' -- internal/transcript` の結果が 6 行で、すべてこのファイルの行である）。
-   `internal/ytdlpsource/json3_test.go`: `parsePackageFile`（478 行目）を `TestTimestampReadingIsUnified`（437 行目）が使う。本タスクでは変えない。
-   `internal/ytdlpsource` の `_test.go` でない `.go` ファイル（`cache.go`・`doc.go`・`exec.go`・`info.go`・`json3.go`・`test_helpers.go`・`test_helpers_cache_seed.go`・`ytdlp.go`）に、公開の番兵はない。
-   `internal/pipeline/pipeline_test.go`: `testOnlyPackageDirs`（540-549 行目）、`TestFakesCarryBuildTag`（556 行目）、`TestPackageReferenceListsPackages`（632 行目）。
-   `internal/maketestutil/make.go`: 1 行目が `//go:build test` のテスト専用のパッケージで、`package_reference.md` の 156 行目に行がある。新しいパッケージの形の手本にする。
-   `internal/llm/llmhttp/llmhttptest/source.go:36` の `ParseDir` は同じ走査でファイルを読むが、関数とメソッドの宣言だけを返す。使わない理由は `02_architecture.md` §1.2 にある。`ParseDir` 自身のテスト（`source_test.go:39`）は `t.TempDir()` に Go のソースを置いて確かめており、`internal/sentineltestutil` のテストの形の手本にする。
-   新しいテストのヘルパーのファイル（`testutil/`・`test_helpers*.go`）は要らない。`internal/sentineltestutil` は、`testOnlyPackageDirs` に並べるテスト専用のパッケージとして置く（`internal/pipeline/pipeline_test.go:534-539` のコメント）。

### 1.2. 計画の際に決めたこと（2026-12-03）

-   **フェーズと PR の構成:** 共有のパッケージ（`internal/sentineltestutil`）と 2 つのガードは互いに依存するので、1 つのフェーズ、1 本の PR にする。`実装モデル要件` は `low`、`自動送信` は `auto` にする。人に問う必要のある未決の選択はなかった。ADR: なし（実装の順序と PR の分け方はこのタスクの中で閉じる）。

### 1.3. 実装の際に決めたこと（2026-12-03）

-   **AC-06 の差分の確かめに、ガードのファイル全体の比較を加える。** レビューで、`_checks/test_only_change.sh` の AC-06 の確かめが、基点の 6 つの名前と失敗のメッセージの行が消されていないことだけを見ており、`internal/transcript/sentinel_test.go` への無関係な追加を検出できないことが分かった。AC-06 は差分が共有する処理への置き換えと使わなくなった補助・import の削除に限られると定めているので、先端のファイルが、その置き換えを施した後の内容と 1 バイトも違わないことを同じ確かめに加える。人は推奨どおり拡張を選んだ。ADR: なし（テストの確かめ方はこのタスクの中で閉じる）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 公開の番兵のガードの共有と追加

#### ステップ 1-1: `internal/sentineltestutil`

-   **変更対象ファイル:** `internal/sentineltestutil/sentinel.go`・`internal/sentineltestutil/sentinel_test.go`（新しいファイル）、`internal/pipeline/pipeline_test.go`、`docs/dev/conventions/package_reference.md`
-   **作業内容:**
    -   [x] `internal/sentineltestutil/sentinel.go` を置き、`02_architecture.md` §3.1 の `ExportedErrNames` を書く。1 行目は `//go:build test` にし、パッケージの doc コメントを書く。数え方は、`internal/transcript/sentinel_test.go` の今の走査（33-40 行目）と `exportedErrNames`（49-69 行目）から移す。移した処理は、`02_architecture.md` §3.1 の「内部の分け方」のとおり、名前の一覧とエラーを返す非公開の関数に置く。
    -   [x] `internal/sentineltestutil/sentinel_test.go` を置き、`t.TempDir()` に置いた Go のソースで非公開の関数について、次の 2 つを確かめる。
        -   AC-03 の各項目: 数える場合（var、const、グループの宣言、ビルド制約の付いたファイル）と、数えない場合（`_test.go`、サブディレクトリ、非公開の名前、`Err` で始まらない公開の名前）。
        -   AC-04: ディレクトリがない場合、読めないファイル（指す先のないシンボリックリンク）がある場合、解析できないファイルがある場合。
    -   [x] 同じファイルで、`ExportedErrNames` に AC-04 のディレクトリを渡すと、テストを失敗させて名前を返さないことを確かめる。失敗は、`testing.TB` を埋め込み、失敗を記録して止まる偽の値で受ける。
    -   [x] 壊しての確かめ: 数え方の条件を 1 つずつ一時的に変えたときと、エラーを返さないようにしたとき、`ExportedErrNames` がエラーを捨てるようにしたときに、このテストが失敗することを確かめ、元に戻す。
    -   [x] `internal/pipeline/pipeline_test.go` の `testOnlyPackageDirs` に `internal/sentineltestutil` を足す。
    -   [x] `docs/dev/conventions/package_reference.md` に `internal/sentineltestutil` の行を足す。書く内容は、責務の要約と `ExportedErrNames` である（ADR-0044 の行の書き方）。
-   **完了条件:** `go test -tags test ./internal/sentineltestutil ./internal/pipeline` が通り、壊しての確かめの結果がコミットメッセージにある。

#### ステップ 1-2: `internal/transcript` のガードの置き換え

-   **変更対象ファイル:** `internal/transcript/sentinel_test.go`
-   **作業内容:**
    -   [x] `TestExportedSentinelErrorsUnchanged` の走査を `sentineltestutil.ExportedErrNames(t, ".")` の呼び出しに替える。期待する 6 つの名前と失敗のメッセージは変えない。
    -   [x] 使わなくなった `exportedErrNames` を消す。
    -   [x] 使わなくなった `parsePackageFile` を消す。
    -   [x] 壊しての確かめ: `internal/transcript/errors.go` の番兵を一時的に 1 つ足したとき、1 つ消したときに、このガードが失敗することを確かめ、元に戻す。
-   **完了条件:** `go test -tags test -run TestExportedSentinelErrorsUnchanged ./internal/transcript` が通り、壊しての確かめの結果がコミットメッセージにある。

#### ステップ 1-3: `internal/ytdlpsource` のガード

-   **変更対象ファイル:** `internal/ytdlpsource/sentinel_test.go`（新しいファイル）
-   **作業内容:**
    -   [x] `02_architecture.md` §3.2 の `TestExportedSentinelErrorsUnchanged` を書く。期待する一覧は空、失敗のメッセージは、AC-02 が求める 3 つの点（見つけた名前と期待する一覧、ADR-0019 による番兵の置き場所、足すなら呼び出し側とガードを見直すこと）を示す英語の文にする。1 行目は `//go:build test` にする。
    -   [x] 壊しての確かめ: `internal/ytdlpsource` の `_test.go` でないファイルに公開の番兵を一時的に足し、ガードが失敗して AC-02 のメッセージが出ることを確かめ、元に戻す。
-   **完了条件:** `go test -tags test -run TestExportedSentinelErrorsUnchanged ./internal/ytdlpsource` が通り、壊しての確かめの結果がコミットメッセージにある。

#### ステップ 1-4: AC-06・AC-07・AC-09 の一時スクリプト

-   **変更対象ファイル:** `docs/tasks/0153_ytdlpsource_sentinel_guard/_checks/test_only_change.sh`（新しいファイル）
-   **作業内容:**
    -   [x] シェルのスクリプトを置く。マージの基点と PR の先端を受け取り、次の 3 つを確かめる。
        -   AC-09: 差分のファイルがすべて、名前が `_test.go` で終わるか、先端での 1 行目がちょうど `//go:build test` か（基点にもあるファイルは、基点での 1 行目もそうであること）、`docs/` の下にあること。消したファイル、読めないファイルは失敗とする。
        -   AC-06: 基点の `internal/transcript/sentinel_test.go` の、期待する 6 つの名前の行（23-30 行目）と失敗のメッセージの行（43 行目）が、どれも基点と先端の `git diff` で消された行に入らないこと。先端の同じファイルが、その置き換えを施した後の内容と 1 バイトも違わないこと（無関係な追加や削除も失敗とする）。
        -   AC-07: 先端の `internal/transcript/sentinel_test.go` と `internal/ytdlpsource/sentinel_test.go` がどちらも `internal/sentineltestutil` を import し、`go/ast` と `go/parser` を import しないこと。
    -   [x] 各確かめについて、少なくとも 1 つの壊し方でスクリプトが失敗することを確かめ、§7 の一時スクリプトの記録の「壊しての確かめの記録」に書く。
-   **完了条件:** スクリプトが先端で通り、壊しての確かめが記録にある。

#### ステップ 1-5: グリーンゲートと記録

-   **変更対象ファイル:** `docs/tasks/0153_ytdlpsource_sentinel_guard/03_implementation_plan.md`（記録だけ）
-   **作業内容:**
    -   [x] `make fmt` を走らせる。
    -   [x] `make test` と `make lint` を走らせ、どちらも通ることを確かめる。`make test` の出力に、2 つのパッケージの `TestExportedSentinelErrorsUnchanged` の `--- PASS` の行があることを確かめる（AC-05）。
    -   [x] `make deadcode` を走らせ、出力がないことを確かめる。
    -   [x] 一時スクリプトを PR の前に走らせ、その出力と 2 つのコミットの ID（マージの基点と、確かめたコミット）を §7 の AC-09 の行の下に書く。§7 の一時スクリプトの記録にある「実行の記録」は、この出力を指す。
    -   [x] 記録をコミットする。
-   **完了条件:** グリーンゲートと `make deadcode` が通り、一時スクリプトの記録が埋まっている。グリーンゲートと `make deadcode` はこのステップで判定し、ステップごとには判定しない（ステップ 1-1 の後は `ExportedErrNames` を呼ぶものがまだない）。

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
-   **`internal/sentineltestutil` 自身のテスト:** `t.TempDir()` に置いた Go のソースで、AC-03 の各項目と AC-04 を確かめる（`02_architecture.md` §7.1）。
-   **実行の経路:** どのテストも `make test` で走る。
-   **一時スクリプト:** `_checks/test_only_change.sh` は、PR の前に 1 回だけ手で走らせる。`make test` と CI は走らせない。

## 5. リスク管理 (Risk Management)

-   **`parsePackageFile` の削除:** `parsePackageFile` を `internal/transcript` から消しても、`internal/ytdlpsource/json3_test.go` の同じ名前の関数は別のパッケージにあるので影響しない。`internal/transcript` の中にほかの使用箇所がないことは、§1.1 の検索で確かめた。消した後にビルドが通ることは `make test` で確かめる。

## 6. 実装チェックリスト (Implementation Checklist)

-   [x] ステップ 1-1: `internal/sentineltestutil`
-   [x] ステップ 1-2: `internal/transcript` のガードの置き換え
-   [x] ステップ 1-3: `internal/ytdlpsource` のガード
-   [x] ステップ 1-4: AC-06・AC-07・AC-09 の一時スクリプト
-   [x] ステップ 1-5: グリーンゲートと記録
-   [x] PR を作成した: https://github.com/isseis/yt2column/pull/1302
-   [x] PR がマージされた
-   [-] 次のブランチへ切り替えた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 公開の番兵が 0 個のとき `internal/ytdlpsource` のガードが通る | `test` | `internal/ytdlpsource/sentinel_test.go::TestExportedSentinelErrorsUnchanged` | 1-3 |
| AC-02 | 公開の番兵があるとき失敗し、メッセージが 3 つのことを示す | `test`, `manual` | 同上（壊しての確かめを含む）。メッセージの文は PR のレビューで読む | 1-3 |
| AC-03 | 数える名前の定義（var・const、グループ、`_test.go`、ビルド制約、サブディレクトリ、非公開・`Err` 以外） | `test` | `internal/sentineltestutil/sentinel_test.go` のテスト（壊しての確かめを含む） | 1-1 |
| AC-04 | 読めない・解析できないときに失敗する | `test` | 同上（非公開の関数と `ExportedErrNames` の両方） | 1-1 |
| AC-05 | ガードが `make test` で走る | `test` | `make test` の出力の `--- PASS` の行 | 1-5 |
| AC-06 | `internal/transcript` のガードが 6 つの名前と今のメッセージを保ち、足しても消しても失敗する | `test`, `diff` | `internal/transcript/sentinel_test.go::TestExportedSentinelErrorsUnchanged`（壊しての確かめを含む）。差分は `_checks/test_only_change.sh`（下の一時スクリプトの記録） | 1-2, 1-4 |
| AC-07 | 2 つのガードが共有する数える処理からだけ名前を得て、変えずに比べる | `static`, `manual` | `_checks/test_only_change.sh`（下の一時スクリプトの記録）。結果を変えずに比べていること、自分で走査も解析もしていないことは、2 つのガードの本体を PR のレビューで読んで確かめる | 1-2, 1-3, 1-4 |
| AC-08 | `internal/transcript` のガードにも AC-04 が成り立つ | `test`, `static` | `internal/sentineltestutil/sentinel_test.go` のテスト（AC-04）と、`internal/transcript` のガードが `ExportedErrNames` だけで名前を得ることの確かめ（AC-07 の行） | 1-1, 1-2, 1-4 |
| AC-09 | PR の差分が `_test.go`、`//go:build test` のファイル、`docs/` に限られる | `diff` | `_checks/test_only_change.sh`（下の一時スクリプトの記録） | 1-4, 1-5 |

AC-06・AC-07・AC-09 の一時スクリプトの出力（`/runplan` が埋める）:

```text
base 6086238aded0b1d0f83c39f27bc9c31c21e96f0d
head 5fdc9245608ecd7b86de87c5f2fdab1fbaee346f
OK: changed files are _test.go files, test-only files, or docs/
OK: the transcript guard keeps its expected names and failure message and changed only as expected
OK: both guards use internal/sentineltestutil and import neither go/ast nor go/parser
```

一時スクリプトの記録（`_checks/test_only_change.sh`）:

-   **スクリプト:** `docs/tasks/0153_ytdlpsource_sentinel_guard/_checks/test_only_change.sh`。マージの基点と PR の先端を比べ、差分のファイルの種類、`internal/transcript` のガードの差分、2 つのガードの import を確かめる。AC-06・AC-07・AC-09 を確かめる。
-   **確かめ:** 差分のファイルの種類。`internal/transcript` のガードの差分（基点の行が消されていないことに加え、先端のファイルが置き換え後の内容と 1 バイトも違わないこと）。2 つのガードの import。各確かめは、少なくとも 1 つの壊し方でスクリプトが失敗するものにする。
-   **予定する実行:** PR を作る前に 1 回、`/runplan` が走らせる。
-   **テスト:** コミットしない。
-   **壊しての確かめの記録:** 確かめたスクリプトのコミット: `5fdc9245608ecd7b86de87c5f2fdab1fbaee346f`。スクリプトはコミットの中の git の差分だけを読むので、スクラッチパッドに `git clone` で作った使い捨ての clone にこのコミットを取り出し、その中で壊し方ごとに一時的なコミットを作って、clone の中のサブディレクトリからスクリプトを走らせた。clone はリポジトリの外にあり、このセッションの間は同じ場所に残る。どの場合も終了コードは 1 だった。
    -   差分のファイルの種類（`779e096801d00e81d3253263dbc01d231cc348a7`）: `_test.go` でも `docs/` の下でもない `internal/ytdlpsource/json3.go` にコメントを足したところ、`FAIL: internal/ytdlpsource/json3.go is not a _test.go file, ...` で失敗した。
    -   差分のファイルの種類（改名、`154332f31f9f67e36e07ab0cf7484433c05fee07`）: `internal/ytdlpsource/doc.go` を `doc_test.go` に改名したところ、削除として `FAIL: the diff deletes files: internal/ytdlpsource/doc.go` で失敗した。
    -   ガードの差分（`f7a26986e368d5b97100620d16387eff5ca4e861`）: 基点のガードの期待する一覧から `ErrNoSubtitles` の行を消したところ、`line 26 is deleted` を出して `FAIL` した。
    -   ガードの差分（`efe52aebc7acffb09b12edc214d04d66af5073e1`）: ガードに別名付きの `ast "go/ast"` の import を足したところ、`FAIL: ... is not the expected post-change file ...` で失敗した。
    -   ガードの差分（無関係な追加、`254eb2c56e7af09b26b8be70861ecdf2416f47fe`）: ガードに無関係な関数を足したところ、`FAIL: ... is not the expected post-change file ...` で失敗した。
    -   2 つのガードの import（`3623ee4c519289fff72772c1182f7ef6fcc85229`）: `internal/ytdlpsource` のガードに別名と行末のコメントを付けた `ast "go/ast"` の import を足したところ、`FAIL: internal/ytdlpsource/sentinel_test.go imports go/ast or go/parser` で失敗した。
-   **実行の記録:** PR を作る前の 1 回を、作業ツリーで `5fdc9245608ecd7b86de87c5f2fdab1fbaee346f` に対して走らせ、3 つとも通り、終了コードは 0 だった。出力は上の AC-06・AC-07・AC-09 の行の下にある。

## 8. 完了基準 (Success Criteria)

-   AC-01〜AC-09 がすべて確かめられている。
-   `make test`、`make lint`、`make deadcode` が通る。
-   壊しての確かめの結果がコミットメッセージにあり、一時スクリプトの記録が埋まっている。

## 9. 次のステップ (Next Steps)

1. 本 PR（3 つの文書）をレビューし、`/runpr` で承認してマージする。
2. マージの後、`/runplan 0153` でフェーズ 1 を実装し、実装の PR を開く。

## 変更履歴

- 2026-12-03 承認（isseis、#1300）
- 2026-12-03 セッション中の再承認：AC-06 の差分の確かめに、ガードのファイル全体の比較を加える（isseis、#1302）
