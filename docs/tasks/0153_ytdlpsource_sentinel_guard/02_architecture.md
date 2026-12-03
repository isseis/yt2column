# アーキテクチャ設計書：internal/ytdlpsource の公開の番兵を固定するガード

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-03 |
| Review date | 2026-12-03 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **数え方を 1 か所に置く:** 公開の番兵（[01_requirements.md](01_requirements.md) §6）を数える処理を、テストのビルドでだけ使うパッケージ `internal/sentineltestutil` に置く。2 つのガードはそれを呼び、期待する一覧と失敗のメッセージだけを自分で持つ（AC-07）。
-   **既存の形にそろえる:** 新しいパッケージは、`testutil/` の外に置くテスト専用のパッケージ（`internal/pipeline/pipeline_test.go:534-549` の `testOnlyPackageDirs`。`internal/maketestutil`・`internal/doctestutil` など）と同じく、`_test.go` でないすべての `.go` ファイルの 1 行目を `//go:build test` にする。公開の関数の形は、ディレクトリの Go のソースを読む既存の補助 `llmhttptest.ParseDir`（`internal/llm/llmhttp/llmhttptest/source.go:36`）にそろえる。`testing.TB` とディレクトリを受け取り、失敗したときは `t` で失敗させて止まる。
-   **本番のコードに触れない:** 変えるのはテスト、テスト専用のパッケージ、文書だけである（AC-09）。
-   **図の省略（簡易プロセス）:** 本タスクは、テストの補助の関数を 1 つ足し、2 つのテストがそれを呼ぶだけで、実行時のデータの流れを持たない。そのため Mermaid の図を省く。

### 1.2. 設計の際に決めたこと（2026-12-03）

数える処理を 2 つのガードで共有することは、要件定義の際に決めた（要件書 §1）。ここでは、その置き場所を決めた。

-   **置き場所:** `internal/` の直下の新しいテスト専用のパッケージ `internal/sentineltestutil` にする。選ばなかった案と理由は次のとおりである。
    -   **`internal/transcript/testutil` に置く案:** このパッケージは `internal/transcript` を import している（`internal/transcript/testutil/mocks.go:9`、`origin/main` `87c79727`）ので、`internal/transcript` のパッケージの中のテストから import すると循環する。ガードを外部のテストのパッケージ（`package transcript_test`）に移せば循環は避けられる。しかし、番兵を数える処理は字幕のステージに固有のものではないうえ、`internal/ytdlpsource` のテストが、字幕のステージ用の fake のパッケージに依存することになる。
    -   **既存の `llmhttptest.ParseDir`（`internal/llm/llmhttp/llmhttptest/source.go:36`）を使う案、または、それと新しい走査を 1 つのパッケージにまとめる案:** `ParseDir` はディレクトリを同じように走査してファイルを読むが、返すのは関数とメソッドの宣言だけで、var・const の宣言を返さない。`llmhttptest` は LLM の HTTP の送信の経路を試すためのパッケージで、番兵を数える処理はその責務の外にある。走査を 1 つにまとめると、変更が `internal/llm/llmhttp` のテストに広がる。そのため、ディレクトリを読んでファイルを解析する数行が重なることを受け入れる。

    人は、`llmhttptest` があることを知ったうえで、推奨どおり新しいパッケージを選んだ。パッケージの名前は `internal/sentineltestutil` とする（`internal/maketestutil` と同じ「<領域>testutil」の形）。ADR: なし（テストの補助の置き場所はこのタスクの中で閉じる）。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置と既存コードとの関係

本番のバイナリと WebAssembly のモジュールに入るパッケージは変えない。変える箇所と足す箇所は次のとおりである（今の状態は、いずれも `origin/main` `87c79727` で確かめた）。

| 箇所 | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `internal/sentineltestutil/`（新しいパッケージ） | ない | 公開の番兵を数える関数と、その自身のテストを置く（§3.1・§7.1。F-001・F-002） |
| `internal/transcript/sentinel_test.go` | `TestExportedSentinelErrorsUnchanged`（18 行目）が、自分で走査し（19-40 行目）、補助の `exportedErrNames`（49 行目）と `parsePackageFile`（73 行目）を持つ | テストの走査を §3.1 の関数の呼び出しに替える。期待する 6 つの名前（23-30 行目）と失敗のメッセージ（43 行目）は変えない。使わなくなる 2 つの補助を消す。`internal/transcript` のほかのファイルは `parsePackageFile` を使っていない（F-002） |
| `internal/ytdlpsource/sentinel_test.go`（新しいファイル） | ない | 公開の番兵が 0 個であることを固定するガードを置く（§3.2。F-001） |
| `internal/ytdlpsource/json3_test.go` | `parsePackageFile`（478 行目）を `TestTimestampReadingIsUnified`（437 行目）が使う | 変えない。§3.1 の関数は、ファイルの解析をその中に持つ |
| `internal/pipeline/pipeline_test.go` | `testOnlyPackageDirs`（540-549 行目）が、`testutil/` の外にあるテスト専用のパッケージを並べる。`TestFakesCarryBuildTag`（556 行目）は、そこに並んだパッケージの `_test.go` でないファイルの 1 行目が `//go:build test` であることを確かめる。`TestPackageReferenceListsPackages`（632 行目）は、すべてのパッケージの行が `package_reference.md` にあることを確かめる | `internal/sentineltestutil` を `testOnlyPackageDirs` に足す |
| `docs/dev/conventions/package_reference.md` | テスト専用のパッケージの行の 1 つに `internal/maketestutil`（156 行目）がある | `internal/sentineltestutil` の行を足す |

このほか、AC-06・AC-07・AC-09 を確かめる一時スクリプトを本タスクの `_checks/` に置く（§7.3。形は計画書で決める）。

Go のテストを製品側と開発側に分ける仕組み（[ADR-0057](../../dev/adr/0057-product-dev-test-split.md)）の宣言は変えない。分け方は、宣言した起点から `go list` が返すビルドの依存で決まり、手で並べたパッケージの一覧からは決まらない（`internal/testsplit/declare.go:5-11`）。

## 3. コンポーネント設計 (Component Design)

### 3.1. `internal/sentineltestutil`

公開の関数を 1 つだけ持つ。

```go
// ExportedErrNames returns the exported sentinel names declared in the
// package directory dir, sorted.
func ExportedErrNames(t testing.TB, dir string) []string
```

-   **数える名前:** 要件書 §6「公開の番兵」と AC-03 のとおりである。`internal/transcript/sentinel_test.go:33-40`・`:49-69` の今の数え方と同じにする。
-   **失敗:** ディレクトリを読めない、ファイルを読めない、または Go のソースとして解析できないとき、`t` で失敗させて止まり、名前を返さない（AC-04・AC-08）。
-   **内部の分け方:** 走査して数える処理は、名前とエラーを返す非公開の関数に置き、`ExportedErrNames` はそのエラーを `t` の失敗にするだけにする。読めない・解析できない場合を、パッケージのビルドを壊さずに、自身のテスト（§7.1）で確かめるためである。
-   **結果:** 名前を並べ替えて返す。番兵が 0 個のときは空を返す。呼び出す側は、期待する一覧とそのまま比べる。

### 3.2. 2 つのガード

| ガード | 置き場所 | 期待する一覧 | 失敗のメッセージ |
|---|---|---|---|
| `TestExportedSentinelErrorsUnchanged` | `internal/transcript/sentinel_test.go` | 今の 6 つの名前（変えない） | 今の文（変えない。AC-06） |
| `TestExportedSentinelErrorsUnchanged` | `internal/ytdlpsource/sentinel_test.go` | 空 | 見つけた名前、期待する一覧、`yt-dlp` の経路の番兵は ADR-0019 により `internal/transcript` に置くこと、公開の番兵を足すときは呼び出し側とこのガードを見直すこと（英語。AC-02） |

-   2 つのガードは、どちらもテストを動かすパッケージのディレクトリ（`.`）を §3.1 の関数に渡す。Go のテストの作業ディレクトリは、テストするパッケージのディレクトリである。
-   2 つのガードは別のパッケージにあるので、同じ名前でも衝突しない。同じ名前にしてあるので、`go test -run` で 2 つを一度に選べる。
-   どちらのファイルも、1 行目を `//go:build test` にする。`make test` は `-tags test` で走るので、2 つのガードを走らせる（AC-05）。

## 4. エラーハンドリング設計 (Error Handling Design)

-   ガードは、走査と解析のどの失敗でも失敗し、通ったことにしない（§3.1。AC-04・AC-08）。
-   新しい番兵や公開のエラーの型は足さない。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A。テストだけの変更で、要件書 §4.2 のとおり、`docs/dev/security.md` を適用する条件に当たらない。ガードが読むのは、リポジトリの中の 2 つのパッケージのディレクトリの Go のソースだけである。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A。2 つのガードが §3.1 の関数を 1 回呼び、結果を期待する一覧と比べるだけである。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト・ガードのテスト

-   **2 つのガード:** §3.2 のとおりである。
-   **`internal/sentineltestutil` 自身のテスト:** `internal/sentineltestutil` に、`t.TempDir()` に置いた Go のソースで §3.1 の非公開の関数を確かめるテストを置く（AC-03・AC-04・AC-08）。`ExportedErrNames` についても、エラーになるディレクトリを渡したときにテストを失敗させ、名前を返さないことを、失敗を記録する偽の `testing.TB` で確かめる。ここでエラーを捨てると、空の一覧を期待する `internal/ytdlpsource` のガードが誤って通るためである。2 つのガードが渡すのは本物のパッケージのディレクトリだけなので、AC-03 の各項目（数えない場合を含む）と、読めない・解析できない場合は、ガードでは確かめられない。形は、`llmhttptest.ParseDir` 自身のテスト（`internal/llm/llmhttp/llmhttptest/source_test.go:39`）と同じである。
-   **壊しての確かめ:** 実装のときに次を確かめ、結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
    -   `internal/ytdlpsource` に公開の番兵を一時的に足すと、`internal/ytdlpsource` のガードが失敗すること。
    -   `internal/transcript` の番兵を一時的に 1 つ足すか消すと、`internal/transcript` のガードが失敗すること。
    -   `internal/sentineltestutil` のテストは、§3.1 の数え方の条件を 1 つずつ一時的に変えると失敗すること。

### 7.2. 統合テスト・セキュリティテスト

N/A。外部のコマンドもネットワークも使わない。

### 7.3. `diff` による確かめ

-   マージの基点と PR の先端を一度だけ比べて、AC-06（`internal/transcript/sentinel_test.go` の差分）と AC-09（PR の差分のファイルの種類）を確かめる（`docs/dev/conventions/requirements_process.md` §4「`diff` verification」）。
-   AC-07（2 つのガードの import）は、同じ一時スクリプトが PR の先端を読んで静的に確かめる。形は計画書で決める。

## 8. 実装優先順位 (Implementation Priorities)

1. `internal/sentineltestutil` を置き、`testOnlyPackageDirs` と `package_reference.md` に足す。
2. `internal/transcript` のガードを §3.1 の関数に替える。
3. `internal/ytdlpsource` のガードを置く。

## 9. 将来の拡張性 (Future Extensibility)

-   ほかのパッケージに同じガードを置くときは、§3.1 の関数を呼び、期待する一覧とメッセージだけを書けばよい。今は置かない（要件書 §2.3）。

## 変更履歴

- 2026-12-03 承認（isseis、#1300）
