# 要件定義書：internal/ytdlpsource の公開の番兵を固定するガード

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Process | `simple` |
| Created | 2026-12-03 |
| Review date | 2026-12-03 |
| Reviewer | isseis |
| Comments | - |

## 1. 概要 (Overview)

**目的:** 本書は、`internal/ytdlpsource` の公開の番兵を固定するガードのテストを置く要件を定める（「公開の番兵」と「ガード」は §6 で定義する）。あわせて、`internal/transcript` の同じ形のガードと、数える名前の定義をそろえる。数える処理をどこに置き、2 つのガードでどう共有するかは `02_architecture.md` で定める。

対応 issue: [#845](https://github.com/isseis/yt2column/issues/845)（関連: タスク 0084 の [#771](https://github.com/isseis/yt2column/issues/771)・[#843](https://github.com/isseis/yt2column/pull/843)）

**背景:**

-   公開の番兵を固定するガード `TestExportedSentinelErrorsUnchanged`（`internal/transcript/sentinel_test.go:18`）は、テストを動かすパッケージのディレクトリだけを走査し、6 つの名前と突き合わせる（同 :19-44）。数える名前は補助の `exportedErrNames`（同 :49-69）が決める。
-   タスク 0084 は、`yt-dlp` で字幕を取る処理を `internal/transcript` から `internal/ytdlpsource` に移した。その後、`json3.go`・`ytdlp.go` は走査の対象から外れた。ガードを `internal/transcript` に残すことは 0084 で決めて承認された（[0084 要件書](../0084_wasm_pipeline_poc/01_requirements.md) の AC-04 に関する決定）。
-   今の `internal/ytdlpsource` は公開の番兵を持たない。持つのは非公開の番兵だけである（`cache.go:34-39`、`info.go:15-18`、`json3.go:21-28`、`ytdlp.go:27`。`origin/main` `87c79727` で確かめた）。`yt-dlp` の経路の失敗の番兵（`ErrYtDlpExec`・`ErrNoSubtitles` など）は `internal/transcript/errors.go:10-19` にあり、この置き場所は [ADR-0019](../../dev/adr/0019-pipeline-component-interfaces.md) が決めている。
-   `internal/ytdlpsource` に公開の番兵を足すと、呼び出し側が `errors.Is` で区別するエラーが増える。しかし、それを検知して失敗するテストは今はない。

**issue #845 で決めたこと:**

-   **本番の動作を変えない。** 変更はテストだけにする。issue の「変わらないこと」の節に従う。
-   **ガードは今の 0 個を固定する。** 今の `internal/ytdlpsource` に公開の番兵がないため。

**要件定義の際に決めたこと（2026-12-03）:**

-   **プロセス: 簡易プロセス。** 変更はテストだけで、影響が及ぶのは 2 つのパッケージのテスト、新しく足すテスト用の補助、テスト専用のパッケージの一覧（`internal/pipeline` のテスト）、パッケージの参照の文書（`package_reference.md`）である。開いた決定は少なく、既存の ADR の決定を変えず、本番の仕組みを作らない。人は推奨どおり簡易プロセスを選んだ。ADR: なし（プロセスの選択はこのタスクの中で閉じる）。
-   **除外の判断: 除外に当たらない。** `docs/dev/security.md` の規則と前提、開発ツールの信頼の境界（`fixprguard`・`mergepr` とその扱う入力）、外部の依存のいずれにも触れないため。ADR: なし（同上）。
-   **ガードが固定する対象は、既存のガードと同じ定義にする（§6「公開の番兵」）。** issue が「同じ形のガード」を求めており、公開のエラーの型まで広げると issue の範囲を超えるため。人は推奨どおりに選んだ。ADR: なし（ガードの対象はこのタスクの中で閉じる）。
-   **公開の番兵を数える処理を、2 つのガードで共有する（AC-07）。** issue は、2 つのテストの走査の部分を共通にするかどうかを決めるよう求めている。2 つのガードが必ず同じ 1 つの定義で数えるようにするため、共有を選ぶ。`CLAUDE.md` の「DRY」にも合う。選ばなかった案は、`internal/ytdlpsource` のテストに走査の処理のコピーを置く案である。変更は小さいが、2 つのコピーが食い違っても気づけない。人は推奨どおり共有を選んだ。共有する処理の置き場所は `02_architecture.md` で決める。ADR: なし（テストの補助の共有はこのタスクの中で閉じる）。
-   **`internal/ytdlpsource` のガードの失敗のメッセージに、番兵の置き場所も示す（AC-02）。** 誤って `internal/ytdlpsource` に足した人が、ADR-0019 の置き場所に直せるようにするため。人は推奨どおりに選んだ。ADR: なし（ADR-0019 の決定を変えず、それを指すだけである）。

## 2. 目的とスコープ (Goals and Scope)

### 2.1. 目的 (Goals)

-   `internal/ytdlpsource` に公開の番兵を足したとき、`make test` が失敗する。
-   2 つのガードが、同じ定義で公開の番兵を数える。

### 2.2. スコープ (In Scope)

-   `internal/ytdlpsource` の公開の番兵のガードの追加（F-001）。
-   `internal/transcript` のガードを、固定する名前とメッセージを変えずに、F-001 と同じ定義で数える形にすること（F-002）。

### 2.3. スコープ外 (Out of Scope)

-   **公開のエラーの型（`error` を実装する公開の型）の固定。** 理由: issue は `Err` で始まる公開の var・const だけを求めている（要件定義の際に決めたこと）。
-   **ほかのパッケージへのガードの追加。** 理由: issue は `internal/ytdlpsource` だけを求めている。
-   **番兵の置き場所の変更（ADR-0019 の決定）。** 理由: 本タスクはテストの追加だけである。

## 3. 機能要件 (Functional Requirements)

### 3.1. 機能一覧

#### F-001: `internal/ytdlpsource` の公開の番兵のガード

`internal/ytdlpsource` のテストに、公開の番兵が 0 個であることを固定するガードを置く。

**Acceptance Criteria**:
-   **AC-01**: `internal/ytdlpsource` の公開の番兵が 0 個のとき（今の状態）、ガードは通る。
-   **AC-02**: `internal/ytdlpsource` に公開の番兵が 1 つ以上あるとき、ガードは失敗する。失敗のメッセージは英語で、次の 3 つを示す。
    -   見つけた名前と、期待する一覧（空）。
    -   `yt-dlp` の経路の番兵は、ADR-0019 により `internal/transcript` に置くこと。
    -   番兵を足すなら、呼び出し側とこのガードを見直すこと。
-   **AC-03**: ガードは §6「公開の番兵」の定義で数える。具体的には次のとおりである。
    -   var と const の両方を数え、グループの宣言（`var ( ... )`）の中の名前も数える。
    -   名前が `_test.go` で終わるファイルは数えない。
    -   ビルド制約の付いたファイル（`//go:build test` の `test_helpers.go` など）は、名前が `_test.go` で終わらなければ数える。
    -   サブディレクトリのファイルは数えない。
    -   非公開の名前と、`Err` で始まらない公開の名前は数えない。
-   **AC-04**: ガードが走査するディレクトリかファイルを読めないとき、またはファイルを Go のソースとして解析できないとき、ガードは失敗する。通ったことにはしない。
-   **AC-05**: ガードは `make test` で走る。

#### F-002: `internal/transcript` のガードの維持

`internal/transcript` のガード `TestExportedSentinelErrorsUnchanged` は、固定する名前と失敗のメッセージを変えずに、F-001 と同じ定義で数える。

**Acceptance Criteria**:
-   **AC-06**: `internal/transcript` のガードは、今の 6 つの名前（`ErrCopiedTranscriptFormat`・`ErrInvalidVideoURL`・`ErrNoSubtitles`・`ErrParseInfo`・`ErrParseSubtitles`・`ErrYtDlpExec`）を固定し続け、名前を 1 つ足しても、1 つ消しても失敗する。`internal/transcript/sentinel_test.go` の差分は、名前を得る処理を AC-07 の共有する処理の呼び出しに替えることと、使わなくなった補助とその import を消すことに限られる。
-   **AC-07**: 2 つのガードは、公開の番兵の名前を、共有する 1 つの数える処理だけから得る。得た結果には手を加えず、そのまま期待する一覧と比べる。どちらのガードも、自分では走査も解析もしない。
-   **AC-08**: `internal/transcript` のガードについても、AC-04 が成り立つ。

## 4. 非機能要件 (Non-Functional Requirements)

### 4.1. 性能 (Performance)

-   N/A。2 つのパッケージのソースを読むだけのテストで、`make test` の時間に目立つ影響はない。

### 4.2. セキュリティ (Security)

-   N/A。テストだけの変更で、外部のコマンドの起動、API キー、キャッシュのディレクトリ、ネットワーク、信頼しない文字列のいずれも扱わない（`docs/dev/security.md` を適用する条件に当たらない）。ガードが読むのはリポジトリの中の Go のソースだけである。

### 4.3. 信頼性・可用性 (Reliability/Availability)

-   N/A。本番の動作は変わらない。

### 4.4. 互換性 (Compatibility)

-   **AC-09**: 本番のバイナリと WebAssembly のモジュールに入るコードは変わらない。PR の差分は、名前が `_test.go` で終わるファイル、1 行目がちょうど `//go:build test` であるファイル（マージの基点にもあるファイルは、基点でも 1 行目がそうであるもの）、`docs/` の下の文書に限られる。

### 4.5. 保守性 (Maintainability)

-   公開の番兵を数える処理を変えるときは、1 か所を変えれば 2 つのガードの両方に反映される（AC-07）。

## 5. 制約条件 (Constraints)

-   `docs/dev/project_overview.md` の「決定済みの方針」「前提・制約」に従う。
-   番兵の置き場所は ADR-0019 に従う。
-   テストのビルドでだけ使うファイルは、1 行目を `//go:build test` にする（`docs/dev/conventions/test_organization.md`「Build Tags」）。`testutil/` の外に置くテスト専用のパッケージは、`internal/pipeline/pipeline_test.go:534-549` の `testOnlyPackageDirs` の規則に従う。
-   各テストは、対象を壊して失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。

## 6. 用語集 (Glossary)

-   **番兵（sentinel error）:** 呼び出し側が `errors.Is` で区別するための、パッケージレベルのエラーの値。issue #845 の「公開エラー値」はこのうちの公開のものを指す。
-   **公開の番兵:** あるパッケージのディレクトリにある、名前が `_test.go` で終わらない `.go` ファイルで、パッケージレベルに宣言された var・const のうち、公開で、名前が `Err` で始まるもの。今の `internal/transcript` のガードの数え方（`sentinel_test.go:33-40`・`:49-69`）と同じ定義である。
-   **ガード（guard test）:** コードの形を読み、決めた形からずれたときに失敗するテスト。

## 変更履歴

- 2026-12-03 承認（isseis、#1300）
