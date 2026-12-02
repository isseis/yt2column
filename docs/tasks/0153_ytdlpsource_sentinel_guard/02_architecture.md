# アーキテクチャ設計書：internal/ytdlpsource の公開の番兵を固定するガード

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-03 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **数え方を 1 か所に置く:** 公開の番兵（[01_requirements.md](01_requirements.md) §6）を数える処理を、テストのビルドでだけ使うパッケージ `internal/sentineltestutil` に置く。2 つのガードはそれを呼び、期待する一覧と失敗のメッセージだけを自分で持つ（AC-07）。
-   **既存の形にそろえる:** 新しいパッケージは、テストのビルドでだけ使う既存のパッケージ `internal/maketestutil` と同じ形にする。具体的には、`internal/` の直下に置き、すべての `.go` ファイルの 1 行目を `//go:build test` にし、テストの失敗を受け取る `testing.TB` を引数に取る。
-   **本番のコードに触れない:** 変えるのはテスト、テスト専用のパッケージ、文書だけである（AC-09）。
-   **図の省略（簡易プロセス）:** 本タスクは、テストの補助の関数を 1 つ足し、2 つのテストがそれを呼ぶだけで、実行時のデータの流れを持たない。そのため Mermaid の図を省く。

### 1.2. 設計の際に決めたこと（2026-12-03）

-   **数える処理を新しいテスト専用のパッケージで共有する。** 2 つのガードが同じ 1 つの定義で数えることを、写しの一致に頼らずに保つため（AC-07）。`CLAUDE.md` の「DRY」にも合う。選ばなかった案は、`internal/ytdlpsource` のテストに `exportedErrNames` の写しを置く案である。この案は変更が小さいが、2 つの写しが食い違っても気づけない。人は推奨どおり共有を選んだ。ADR: なし（テストの補助の置き場所はこのタスクの中で閉じる）。
-   **置き場所は `internal/transcript/testutil` ではなく、`internal/` の直下の新しいパッケージにする。** `internal/transcript/testutil` は `internal/transcript` を import している（`internal/transcript/testutil/mocks.go:9`、`origin/main` `87c79727`）。そのため、`internal/transcript` のパッケージの中のテストがそれを import すると、import が循環する。パッケージの名前は、人に示した仮の名前 `internal/sentineltestutil` とする（`internal/maketestutil` と同じ「<領域>testutil」の形）。ADR: なし（同上）。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置と既存コードとの関係

本番のバイナリと WebAssembly のモジュールに入るパッケージは変えない。変える箇所と足す箇所は次のとおりである（今の状態は、いずれも `origin/main` `87c79727` で確かめた）。

| 箇所 | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `internal/sentineltestutil/`（新しいパッケージ） | ない | 公開の番兵を数える関数を置く（§3.1。F-001・F-002） |
| `internal/transcript/sentinel_test.go` | `TestExportedSentinelErrorsUnchanged`（18 行目）が、自分で走査し（19-40 行目）、補助の `exportedErrNames`（49 行目）と `parsePackageFile`（73 行目）を持つ | テストの走査を §3.1 の関数の呼び出しに替える。期待する 6 つの名前（23-30 行目）と失敗のメッセージ（43 行目）は変えない。使わなくなる 2 つの補助を消す。`internal/transcript` のほかのファイルは `parsePackageFile` を使っていない（F-002） |
| `internal/ytdlpsource/sentinel_test.go`（新しいファイル） | ない | 公開の番兵が 0 個であることを固定するガードを置く（§3.2。F-001） |
| `internal/ytdlpsource/json3_test.go` | `parsePackageFile`（478 行目）を `TestTimestampReadingIsUnified`（437 行目）が使う | 変えない。§3.1 の関数は、ファイルの解析をその中に持つ |
| `internal/pipeline/pipeline_test.go` | `testOnlyPackageDirs`（540-549 行目）が、`testutil/` の外にあるテスト専用のパッケージを並べる。`TestFakesCarryBuildTag`（556 行目）は、そこに並んだパッケージの `_test.go` でないファイルの 1 行目が `//go:build test` であることを確かめる。`TestPackageReferenceListsPackages`（632 行目）は、すべてのパッケージの行が `package_reference.md` にあることを確かめる | `internal/sentineltestutil` を `testOnlyPackageDirs` に足す |
| `docs/dev/conventions/package_reference.md` | テスト専用のパッケージの行の 1 つに `internal/maketestutil`（156 行目）がある | `internal/sentineltestutil` の行を足す |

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
-   **結果:** 名前を並べ替えて返す。番兵が 0 個のときは空を返す。呼び出す側は、期待する一覧とそのまま比べる。

### 3.2. 2 つのガード

| ガード | 置き場所 | 期待する一覧 | 失敗のメッセージ |
|---|---|---|---|
| `TestExportedSentinelErrorsUnchanged` | `internal/transcript/sentinel_test.go` | 今の 6 つの名前（変えない） | 今の文（変えない。AC-06） |
| `TestExportedSentinelErrorsUnchanged` | `internal/ytdlpsource/sentinel_test.go` | 空 | 見つけた名前、期待する一覧、`yt-dlp` の経路の番兵は ADR-0019 により `internal/transcript` に置くこと、足すなら呼び出し側とこのガードを見直すこと（英語。AC-02） |

-   2 つのガードは、どちらもテストを動かすパッケージのディレクトリ（`.`）を §3.1 の関数に渡す。Go のテストの作業ディレクトリは、テストするパッケージのディレクトリである。
-   2 つのガードは別のパッケージにあるので、同じ名前でも衝突しない。同じ名前にすると、`go test -run` で 2 つを一度に選べる。
-   どちらのファイルも、1 行目を `//go:build test` にする。`make test` は `-tags test` で走るので、2 つのガードを走らせる（AC-05）。

## 4. エラーハンドリング設計 (Error Handling Design)

-   ガードは、走査と解析のどの失敗でも失敗し、通ったことにしない（§3.1。AC-04・AC-08）。
-   新しい番兵や公開のエラーの型は足さない。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A。テストだけの変更で、要件書 §4.2 のとおり、条件付きのガイドの条件に当たらない。ガードが読むのは、リポジトリの中の 2 つのパッケージのディレクトリの Go のソースだけである。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A。2 つのガードが §3.1 の関数を 1 回呼び、結果を期待する一覧と比べるだけである。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト・ガードのテスト

-   **2 つのガード:** §3.2 のとおりである。
-   **`internal/sentineltestutil` 自身のテスト:** 置かない。この関数の振る舞いは 2 つのガードがすべて通るので、同じ行の表をもう 1 つ持つことになるためである（`CLAUDE.md`「Testing Strategy」の、補助の表のテストの重複の規則）。
-   **壊しての確かめ:** 実装のときに次を確かめ、結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
    -   `internal/ytdlpsource` に公開の番兵を一時的に足すと、`internal/ytdlpsource` のガードが失敗すること。
    -   `internal/transcript` の番兵を一時的に 1 つ足すか消すと、`internal/transcript` のガードが失敗すること。
    -   AC-03 の各項目は、`internal/ytdlpsource` のガードで、該当するファイルや宣言を一時的に足して確かめる。

### 7.2. 統合テスト・セキュリティテスト

N/A。外部のコマンドもネットワークも使わない。

### 7.3. `diff` による確かめ

-   AC-09 は、PR の差分のファイルの種類に関する基準なので、マージの基点と PR の先端を一度だけ比べて確かめる（`docs/dev/conventions/requirements_process.md` §4「`diff` verification」）。形は計画書で決める。

## 8. 実装優先順位 (Implementation Priorities)

1. `internal/sentineltestutil` を置き、`testOnlyPackageDirs` と `package_reference.md` に足す。
2. `internal/transcript` のガードを §3.1 の関数に替える。
3. `internal/ytdlpsource` のガードを置く。

## 9. 将来の拡張性 (Future Extensibility)

-   ほかのパッケージに同じガードを置くときは、§3.1 の関数を呼び、期待する一覧とメッセージだけを書けばよい。今は置かない（要件書 §2.3）。
