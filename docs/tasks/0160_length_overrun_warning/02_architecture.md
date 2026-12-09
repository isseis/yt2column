# アーキテクチャ設計書：記事の本文の字数の超過を、失敗ではなく警告にする

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-09 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下、要件書）の F-001〜F-006 を実現する設計を定める。本文の字数が上限（4,000 字）を超えた記事は、失敗せず、**超過の警告**を付けて利用者に届く。警告は Go の writer が作り、型として CLI と拡張のビューアまで運ばれる。本書が挙げるコードの行番号は、`origin/main` の `591f434f` で確かめたものである。

### 1.1. 設計原則

-   **字数の確認を 1 か所にまとめる:** 字数を上限と比べて警告を作るのは、writer の**最終の字数の確認**だけとする。字数の調整の後の確認（`internal/writer/shorten.go:37-38`）と、`--after review` の事前の確認（`checkReusedReviewLength`、`internal/writer/writer.go:491-502`）はなくす。最終の字数の確認は、どの工程を省いても必ず行う（H-02・H-03）。
-   **警告は型で運び、文字列から推し量らない:** 警告は、writer の `writer.LengthWarning`、記事生成モジュールの結果の `lengthWarning` の欄、拡張の `ArticleResult` の `lengthWarning` の欄として運ぶ。拡張と CLI は、記事の Markdown やメッセージの文字列の中身から警告の有無を決めない（[CLAUDE.md](../../../CLAUDE.md) の「Declare, don't infer」、要件書 AC-08）。
-   **上限の値は Go の 1 か所から運ぶ:** 警告は、本文の字数と上限の 2 つの値を持つ。上限は `maxBodyChars`（`internal/writer/length.go:9`）から入り、拡張の TypeScript とメッセージのカタログは、受け取った値を表示するだけである（要件書 §4.5）。
-   **記事の中身と、保存・コピーの経路を変えない:** 警告は記事の Markdown・保存するファイル・コピーする Markdown に入らない。ビューアの別の要素と、CLI の標準エラー出力にだけ現れる（要件書 AC-10・AC-18）。
-   **今の形の検査を広げて受理し、直して受理しない:** 拡張は、警告の欄を、記事生成モジュールの結果・完成の知らせ・ジョブの記録を読む今の厳格な検査の中で確かめる。形に合わない値は、今の形の不正と同じく拒否する（[CLAUDE.md](../../../CLAUDE.md) の「Reject, don't normalize」、要件書 F-006）。
-   **ポップアップと共有する描画は変えない:** 警告は、ビューアだけが描く要素に置く。ポップアップとビューアが共有する状態の描画（`extension/src/ui/renderJob.ts` の `jobStateNodes` と `jobStateSummary`）には加えない（要件書 AC-11）。

### 1.2. 設計の際に決めたこと（2026-12-09）

人と決めたこと:

-   **警告の欄は、拡張の `ArticleResult` の中に、省略できる欄として置く。** 結果・完成の知らせ・ジョブの記録の 3 つは、どれも同じ読み取りの関数 `articleResult`（`extension/src/core/wasmResult.ts:262`）で記事を読む。記事の中に欄を置けば、読み取りと検査が 1 か所で済み、3 つの形に同時に入る。完成でない状態は記事を持たないので、「欄を持てるのは完成だけ」（要件書 AC-34）は、今の厳格な検査がそのまま守る。ビューアは記事を `jobArticle`（`extension/src/core/jobView.ts:102`）から受け取るので、完成の記録でも、記録が記事を保持できない `unstored` でも、同じ経路で警告を示せる（要件書 AC-09）。採らなかった案は、結果・知らせ・記録のそれぞれで `article` と並べて置く案である。読み取りと「完成のときだけ」の規則を 3 か所に書くことになる。ADR の判断: ADR にしない。形を定めるのは設計書の役目で、[ADR-0027](../../dev/adr/0027-article-job-api.md) と [ADR-0049](../../dev/adr/0049-wasm-core-sharing.md) は形の置き場所として設計書を指すだけだからである。両 ADR の参照に本書を加える（編集上の訂正。H-08）。
-   **ビューアの警告は、状態の節と記事の間に、ビューアだけが描く要素として置く。** 見た目は、ポップアップの警告と同じ警告の記号（`extension/src/ui/icons.ts:67` の `checkIcon` の `warning`）と警告の色（`--warn-bg`・`--warn-text`・`--warn`）を使う。支援技術への告知は、警告の文を状態の要約の末尾に足して行う（§3.4）。今の既存の記事の告知（`#existing` と、`renderViewer.ts:247` の `stateSummary`）と同じ作りである。採らなかった案は、記事の後に置く案（記事を読み終えるまで目に入りにくい）と、状態の節の中に置く案（ポップアップと共有する描画に手を入れ、ポップアップに出さない分け方が要る）である。ADR の判断: ADR にしない（このタスクの中で閉じる）。
-   **開発用の fake に、縮めても上限を超える記事の種類 `overlong` を加える。** 今の種類（`standard`・`long`・`elements`）は、どれも縮めた後に上限以内になる。`overlong` があれば、`make ext-build-dev FAKE_ARTICLE=overlong` でビューアの警告を手で確かめられ、extjob と開発用のコマンドのテストにも使える。ADR の判断: ADR にしない（開発用の fake の種類で、このタスクの中で閉じる）。

設計者が決めたこと（未決の問いとして挙げなかったもの）:

-   **writer の警告は、ゼロ値が「警告なし」の値の型 `writer.LengthWarning` とし、欄を非公開にする。** 値を作れるのは writer だけなので、「本文の字数が上限より大きい」という不変条件を型が守る（[CLAUDE.md](../../../CLAUDE.md) の「Enforce invariants with the type」）。値の型なので、`writer.Article` は今のまま `==` で比べられ（`internal/writer/writer.go:16-17` のコメント）、警告は値として比べられる。ポインタ（nil が警告なし）にしないのは、工程の結果の欄（`Shorten`・`Review`）と違って中身が 2 つの整数だけで、ポインタにすると `==` が値でなく同一性を比べるようになるためである。ADR: なし（型の形で、このタスクの中で閉じる）。
-   **CLI の警告の行は、工程の要約の行の後、使用量と費用の行の前に出す（H-06）。** 記事を公開した報告と、その記事についての知らせを並べ、費用の行の塊を分けないためである。ADR: なし。
-   **ビューアの数は、表示の言語の数の書式で示す。** 今ある `formatCount`（`extension/src/core/i18n/locale.ts:38`）を使い、`4,213` のように桁を区切る。ポップアップの字数の表示と同じ書式にするためである。ADR: なし。

### 1.3. 設計への申し送りへの対応

[design_handoff.md](design_handoff.md) の各項目に、次のとおり対応する。

| 項目 | 対応 |
|---|---|
| H-01 警告を運ぶ型と欄 | writer は `writer.LengthWarning`、記事生成モジュールの結果は `ArticleResult` の `lengthWarning`（`{bodyChars, limit}`、警告がないときは欄がない）、拡張は `ArticleResult` の省略できる `lengthWarning` とする（§3.1〜§3.3）。完成の知らせとジョブの記録は、記事を持つので欄を足さずに運ぶ。結果の大きさの検査（`maxResultSize`、`internal/extjob/run.go:279`）は、欄を含む記事を描いて測るので、変えずに新しい欄を数える。`BroadcastChannel` のメッセージには加えない |
| H-02 `ErrTooLong` をなくした後の writer の流れ | 字数の調整の後の確認と `checkReusedReviewLength` をなくし、最終の字数の確認だけで警告を作る（§3.1・§6.1）。上限を超えた字数の調整の結果は、ほかの結果と同じく、工程が終わったときに保存される。`WriteWithProgress` の進捗の契約のコメントも直す |
| H-03 `--no-shorten` の最終の確認 | 最終の字数の確認を、字数の調整の有無によらず行う（`w.shorten != nil` の条件をなくす） |
| H-04 開発用の fake のシナリオ | 記事の種類 `overlong` を加える（§3.5） |
| H-05 ビューアの表示 | 状態の節と記事の間の要素、警告の記号と色、状態の要約に足す告知、表示の言語の数の書式とする（§3.4）。共有の描画には加えない |
| H-06 CLI の警告の行 | 工程の要約の行の後、使用量と費用の行の前に 1 行出す（§3.6） |
| H-07 失敗を確かめている既存のテスト | 失敗を確かめるテストは、警告を確かめるテストに書き換える。消すテストは作らない予定である（§7.1） |
| H-08 形を指す ADR の参照 | ADR-0027 の「記録の形」の参照と、ADR-0049 の「関数と JSON の形」の参照に、本書の §3.3 を加える（本書の PR の編集上の訂正） |

### 1.4. 概念モデル

超過の警告は、最終の字数の確認で作られ、2 つの入口の出力まで値として運ばれる。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CHECK["最終の字数の確認<br>(internal/writer)"]
    ART[("writer.Article<br>LengthWarning")]
    CLI["CLI の成功の報告<br>(cmd/yt2column)"]
    STDERR[("標準エラー出力の警告の行")]
    RES[("記事生成モジュールの結果<br>article.lengthWarning")]
    TSART[("拡張の ArticleResult<br>lengthWarning")]
    VIEW["ビューアの警告の要素と<br>状態の要約"]

    CHECK -->|"作る"| ART
    ART -->|"CLI の経路"| CLI
    CLI -->|"書く"| STDERR
    ART -->|"extjob が JSON にする"| RES
    RES -->|"articleResult が検査して読む"| TSART
    TSART -->|"描く"| VIEW

    class CHECK,CLI,VIEW enhanced
    class ART,STDERR,RES,TSART data

    subgraph Legend["Legend"]
        L1[("運ばれる値")]
        L2["変える部品"]
    end
    class L1 data
    class L2 enhanced
```

矢印 A → B は、A が B を作るか、B へ値を渡すことを表す。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    subgraph GoSide["Go"]
        WR["internal/writer<br>WriteWithProgress"]
        FAKE["internal/llm/devfake<br>(開発用)"]
        EXT["internal/extjob<br>articleResult"]
        CMD["cmd/yt2column<br>reportSuccess"]
    end

    subgraph Page["拡張のページ"]
        WASMR["core/wasmResult.ts<br>articleResult"]
        RUNNER["viewerRunner.ts"]
        COORD["jobCoordinator.ts (SW)"]
        STORE[("chrome.storage.session<br>ジョブの記録")]
        JREC["core/jobRecord.ts<br>core/jobMessages.ts"]
        RV["ui/renderViewer.ts"]
        POP["ポップアップ<br>(ui/renderJob.ts)"]
    end

    FAKE -->|"LLM の応答"| WR
    WR -->|"writer.Article"| EXT
    WR -->|"writer.Article"| CMD
    EXT -->|"結果の JSON"| WASMR
    WASMR -->|"GenerateResult"| RUNNER
    RUNNER -->|"完成の知らせ"| JREC
    JREC -->|"検査した知らせ"| COORD
    COORD -->|"書く"| STORE
    STORE -->|"読み直して検査"| JREC
    JREC -->|"JobRecord"| RV
    RUNNER -->|"unstored の記事"| RV
    JREC -->|"JobRecord"| POP

    class WR,FAKE,EXT,CMD,WASMR,RV enhanced
    class RUNNER,COORD,JREC,POP process
    class STORE data

    subgraph Legend["Legend"]
        L1[("保存されるデータ")]
        L2["変えない部品"]
        L3["変える部品"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

矢印 A → B は、A の出力が B の入力になることを表す。ここに描いた関係は、どれも今のコードにある。`jobRecord.ts` と `jobMessages.ts` は、記事を `wasmResult.ts` の `articleResult` で読むので（`extension/src/core/jobRecord.ts:23`、`extension/src/core/jobMessages.ts:26`）、コードを変えずに新しい欄を検査する。`jobCoordinator.ts` は、完成の知らせの記事をそのまま記録に入れる（`extension/src/jobCoordinator.ts:739`）。

### 2.2. コンポーネント配置

本タスクで変えるファイルと、変えずに新しい欄を運ぶファイルを挙げる。

| ファイル | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `internal/writer/length.go` | `maxBodyChars`・`targetBodyChars`・`bodyChars` を持つ | `LengthWarning` の型と、最終の字数の確認の関数を置く（§3.1） |
| `internal/writer/writer.go` | `Article`（16-28 行目）。最終の確認は `w.shorten != nil` のときだけ行い、超えれば `ErrTooLong`（480-483 行目）。`checkReusedReviewLength`（491-502 行目）が `--after review` の本文を事前に拒否する | `Article` に `LengthWarning` の欄を足す。最終の確認を必ず行い、警告を付ける。`checkReusedReviewLength` とその呼び出し（414 行目）をなくす。`WriteWithProgress` の進捗の契約のコメントを直す |
| `internal/writer/shorten.go` | 縮めた本文が上限を超えれば `ErrTooLong`（37-38 行目）。`tooLongError`（43-47 行目） | 字数の確認と `tooLongError` をなくす |
| `internal/writer/errors.go` | `ErrTooLong`（20-22 行目） | なくす（要件書 AC-06） |
| `internal/writer/output.go` | `newArticle`（216 行目）が記事を組み立てる | 警告を記事に入れる |
| `internal/extjob/run.go` | `ArticleResult`（27-35 行目）、`articleResult`（220 行目） | `ArticleResult` に `LengthWarning` の欄を足し、`articleResult` が writer の警告から作る（§3.2） |
| `internal/llm/devfake/` | 記事の種類 `standard`・`long`・`elements`。字数の調整の応答は、記事の種類によらず `long_shortened.md` | 種類 `overlong` と、その下書き・縮めた本文の 2 つの記事のファイルを足す。字数の調整の応答を記事の種類から選ぶ（§3.5） |
| `cmd/yt2column/run.go` | `reportSuccess`（769 行目）、`reportStepHints` の `ErrTooLong` のヒント（890-894 行目） | 警告の行を足し、`ErrTooLong` のヒントをなくす（§3.6） |
| `extension/src/core/wasmResult.ts` | `ArticleResult`（119 行目）、`articleResult`（262 行目） | `LengthWarning` の型と、省略できる `lengthWarning` の欄を足し、`articleResult` で検査する（§3.3） |
| `extension/src/core/jobRecord.ts`・`jobMessages.ts`・`extension/src/jobCoordinator.ts` | 記事を `articleResult` で読み、そのまま書く | コードは変えない。コメントに形の変更が要るかは計画で確かめる |
| `extension/src/core/i18n/catalog.ts`・`en.ts`・`ja.ts` | ビューアのメッセージを持つ | 警告の文を足す（§3.4） |
| `extension/static/viewer.html`・`viewer.css` | `#state` の後に `#state-status` と `#article` がある | `#state-status` と `#article` の間に警告の要素を足し、警告の色で描く |
| `extension/src/viewer.ts`・`extension/src/ui/renderViewer.ts` | `ViewerElements`、`renderViewer`、`stateSummary` | 警告の要素を見つけて描き、状態の要約に警告の文を足す（§3.4） |
| `extension/test/style.test.ts` | 警告の色のコントラストを、規則のセレクタの一覧で確かめる | ビューアの警告のセレクタを一覧に足す |
| 文書 | 要件書 F-005 が挙げる箇所が、超過を失敗と述べる | 要件書 AC-25〜AC-28 のとおり直す。ADR-0002 の「食い違い」の項を消す（§8） |

`extension/src/ui/renderJob.ts`（ポップアップと共有する描画）、`internal/pipeline`、`internal/publisher` は変えない。

## 3. コンポーネント設計 (Component Design)

### 3.1. writer の超過の警告

`writer.LengthWarning` は、記事の本文が上限を超えたことを表す。ゼロ値は警告なしである。欄は非公開で、値を作れるのは writer の最終の字数の確認だけである。

```go
// LengthWarning reports that an article's body is over the length limit.
// The zero value means no warning. Only Write creates a non-zero value, and
// a non-zero value always has BodyChars greater than Limit.
type LengthWarning struct {
	bodyChars int
	limit     int
}

// Present reports whether the body is over the limit.
func (w LengthWarning) Present() bool

// BodyChars returns the body length counted as bodyChars; 0 when not present.
func (w LengthWarning) BodyChars() int

// Limit returns the length limit, maxBodyChars; 0 when not present.
func (w LengthWarning) Limit() int

type Article struct {
	// ... the current fields ...
	LengthWarning LengthWarning // the zero value when the body is within the limit
}
```

-   **最終の字数の確認:** `WriteWithProgress` は、検証・推敲（実行・再利用・省略のどれでも）の後、記事を組み立てる前に、最後の本文の字数を数える。上限を超えていれば、その字数と `maxBodyChars` を持つ警告を作る。超えていなければゼロ値である。この確認は、字数の調整と検証・推敲の有無、再開の段（`--after`）によらず必ず行う（要件書 AC-02・AC-03・AC-19〜AC-21）。
-   **字数の調整:** 縮める必要があるかの判定（本文が上限を超えるか、`writer.go:435`）は変えない。縮めた本文が上限を超えていても、失敗せずにその本文を次へ渡し、保存も今の規則のとおり行う（要件書 AC-01・AC-04・AC-21）。字数の調整は 1 回だけ呼ぶ。
-   **進捗の知らせ:** 字数の確認は失敗しなくなるので、上限を超えても、各工程は `StageFinished` を受け取る（要件書 AC-13）。
-   **`CheckPublishable`:** 警告を検査しない。値を作れるのが writer だけで、不変条件は型が守るためである。
-   **ほかのパッケージのテスト:** 欄が非公開なので、extjob と CLI のテストは、警告を持つ記事を fake の LLM を通した writer で作るか、`test` のビルドタグの付いた writer の補助で作る。どちらにするかは計画で決める。

### 3.2. 記事生成モジュールの結果

`internal/extjob` の `ArticleResult` に、省略できる欄を足す。

```go
// LengthWarning is the length overrun warning of a done article.
type LengthWarning struct {
	BodyChars int `json:"bodyChars"`
	Limit     int `json:"limit"`
}

type ArticleResult struct {
	// ... the current fields ...
	LengthWarning *LengthWarning `json:"lengthWarning,omitempty"` // nil when the article has no warning
}
```

`articleResult`（`internal/extjob/run.go:220`）は、`writer.Article.LengthWarning.Present()` のときだけ欄を作る。失敗の結果は記事を持たないので、欄を持たない。結果の大きさの検査（`maxResultSize`）は、`articleResult` で描いた記事を測るので、欄の大きさも数える（数は 2 つの整数で、高々数十バイトである）。

結果の JSON の例（記事の欄の一部）:

```json
{"status":"done","steps":{"draft":"done","shorten":"done","review":"done"},
 "article":{"markdown":"…","mentionsNeutralized":false,"videoTitle":"…","channelName":"…",
            "file":"…","cost":{"state":"known","usd":"0.3612"},"durationMs":182000,
            "lengthWarning":{"bodyChars":4213,"limit":4000}}}
```

### 3.3. 拡張の形

`extension/src/core/wasmResult.ts` の `ArticleResult` に、省略できる欄を足す。

```ts
/** The length overrun warning: the body's length and the limit, from the module. */
export interface LengthWarning {
  readonly bodyChars: number;
  readonly limit: number;
}

export interface ArticleResult {
  // ... the current members ...
  /** Present only when the body is over the limit. */
  readonly lengthWarning?: LengthWarning;
}
```

`articleResult`（`wasmResult.ts:262`）は、記事の欄に `lengthWarning` があるときだけ、それを含めた欄の集合で検査する（今の `internalDetail` の読み方と同じ作り）。`lengthWarning` は、次をすべて満たすときだけ受理する（要件書 AC-30）。

-   欄は `bodyChars` と `limit` のちょうど 2 つである。
-   どちらも JavaScript の安全な整数で、0 より大きい。
-   `bodyChars` が `limit` より大きい。

1 つでも外れれば `ShapeMismatch` で、読み取り全体が失敗する。この読み取りを使う 3 つの境界は、今の形の不正と同じ扱いになる（§4）。

| 境界 | 読み取り | 形に合わないとき |
|---|---|---|
| 記事生成モジュールの結果 | `readGenerateResult` → `articleResult` | 内部の失敗 `internal`（詳細 `result_shape`）。結果のどの部分も使わない（AC-31） |
| ビューアから SW への完成の知らせ | `jobMessages.ts` の `runResult` → `articleResult` | SW が知らせを拒否し、記録を変えない（AC-32） |
| `chrome.storage.session` から読み直した記録 | `jobRecord.ts` の `done` → `articleResult` | 記録をないものとして扱う（AC-33） |

完成でない状態（`running`・`failed`・`stopped`）の結果・知らせ・記録は、記事の欄を持たない（`exactMembers` が拒否する）。そのため、警告の欄を持てるのは完成だけである（要件書 AC-34）。

SW の送り直しの判定（`jobCoordinator.ts:191`）は、記録の記事と知らせの記事を `JSON.stringify` で比べる。どちらも `articleResult` が同じ順に組み立てた値なので、警告の欄があっても比べ方は変わらない。

### 3.4. ビューアの警告の表示

-   **要素:** `viewer.html` の `#state-status` と `#article` の間に、`<section id="length-warning" hidden>` を置く。`renderViewer` は、示す記事（`jobArticle` の結果）が `lengthWarning` を持つときだけ要素を示し、中に 1 つの段落を描く。段落は、警告の記号（`checkIcon(doc, "warning")`、支援技術からは隠す）と警告の文からなる。見出しや一覧の要素は使わない（要件書 AC-17）。示す記事がないか、警告を持たないときは、要素を隠して中を空にする。文が変わらないときは描き直さない（今の `drawExisting`、`renderViewer.ts:273` と同じ作り）。
-   **警告の文:** カタログの関数で、本文の字数と上限を、`formatCount` で整えた文字列として受け取る。`textContent` で入れるので、値は文字として扱われる。文案は次のとおりで、最終の文言は実装の際に `/japrose` の対象の文書と合わせて整える。
    -   ja: `本文が {bodyChars} 字で、上限の {limit} 字を超えています。`
    -   en: `The article body is {bodyChars} characters, over the {limit}-character limit.`
-   **色と形:** 段落の背景を `--warn-bg`、文を `--warn-text`、記号を `--warn` にする。ポップアップの警告の行（`.check-row-warning`）と同じ組み合わせで、ライトとダークの両方のコントラストは `extension/test/style.test.ts` の一覧で確かめている。ビューアのセレクタをその一覧に足す（要件書 AC-15・AC-16）。アニメーションは加えない。
-   **告知:** `stateSummary`（`renderViewer.ts:247`）は、状態の文の後に、示す記事が警告を持つときだけ警告の文を足す。状態の要約は 1 つの告知領域（`#state-status`）に 1 回で書かれ、文が変わったときだけ書き直される（`renderJob.ts:205` の `writeStatusSummary`）。そのため、実行中のビューアで記事が完成したときは、完成の文と警告の文が同じ書き込みで告知され、どちらも失われない。後から開いたビューアでも、最初の描画で同じく告知される（要件書 AC-14）。フォーカスは動かさない。
-   **ポップアップ:** `renderJob.ts` を変えないので、ポップアップの表示と告知は、警告を持たない完成の記録と同じである（要件書 AC-11）。
-   **保存とコピー:** 保存は `article.file`、コピーは `article.markdown` を使い、警告の欄を読まない（要件書 AC-10）。

### 3.5. 開発用の fake の記事の種類 `overlong`

`internal/llm/devfake` に、記事の種類 `overlong` を足す。

-   下書きの呼び出しは上限を超える本文を、字数の調整の呼び出しも上限を超える本文を返す。検証・推敲は今の fake と同じく、直す箇所のない一覧を返す。そのため、記事は 3 つの工程を終えて、超過の警告を持つ。
-   記事の 2 つのファイル（下書きと縮めた本文）は、今の記事と同じく `articles/` に置く日本語の架空の文章である。縮めた本文が上限を超え、下書きより短いことは、devfake のテストで確かめる。
-   字数の調整の呼び出しの応答を、記事の種類から選ぶ（今は種類によらず `long_shortened.md`、`internal/llm/devfake/client.go:85`）。
-   `-fail-at shorten`（`FAKE_FAIL_AT=shorten`）は、字数の調整の呼び出しがある `long` と `overlong` のときに受理する（今は `long` だけ、`internal/llm/devfake/scenario.go:254`）。
-   綴り `overlong` は、`cmd/yt2column-extjob` の `-article` と、`make ext-build-dev` の `FAKE_ARTICLE` の両方で受理される。どちらも `devfake` の綴りの定義を読むので、ほかのコードは変えない。`docs/dev/guides/development.md` の 2 つの表と、組み合わせの規則の文を直す。

### 3.6. CLI の警告の行

`reportSuccess`（`cmd/yt2column/run.go:769`）は、記事が警告を持つとき、工程の要約の行（`reportStepSummary`）の後に、次の 1 行を `stderrWriter` で書く。

```text
yt2column: warning: the article body is 4213 characters, over the 4000-character limit
```

-   行が含む値は、本文の字数と上限の 2 つの整数だけである（要件書 AC-24）。
-   警告を持たない記事では書かない（要件書 AC-22）。
-   終了コード、`--out` のファイル、キャッシュの削除は、警告を持たない成功と同じである（要件書 AC-18）。
-   `reportStepHints` の `ErrTooLong` の分岐（`--no-shorten` を勧めるヒント）をなくす（要件書 AC-23）。`--no-review` のヒントは残す。

## 4. エラーハンドリング設計 (Error Handling Design)

-   **なくすエラー:** 番兵の `writer.ErrTooLong` と、それを包む `tooLongError` をなくす。writer は、本文の字数を理由とするエラーを返さない（要件書 AC-06）。拡張の `classifyWrite`（`internal/extjob/run.go:196`）は `ErrTooLong` を扱っておらず、規則は変えない。
-   **残す失敗:** 空の応答、打ち切り、応答の形式の不正、検証・推敲の一覧の拒否、時間切れ、API キーの拒否は、今のまま記事全体の失敗である。上限を超えた本文で次の工程が失敗したときも、記事は失敗する（要件書 AC-05）。
-   **新しいエラーはない:** Go の側にも TypeScript の側にも、新しいエラーの型や失敗の値を加えない。拡張で警告の欄が形に合わないときは、今の失敗の値（`internal` と詳細 `result_shape`）、今の知らせの拒否、今の記録の扱い（ないものとする）を使う（§3.3）。

## 5. セキュリティ考慮事項 (Security Considerations)

要件書 §4.2 のとおり、[security.md](../../dev/security.md) の条件に当たる。記事（LLM の出力と字幕に由来する信頼できないテキスト）を表示・保存・コピーするからである。

-   **警告は 2 つの整数だけを運ぶ:** 値は Go が数えた本文の字数と `maxBodyChars` である。記事の文字列を警告に入れない。CLI の行も、ビューアの文も、固定の文と 2 つの数から作る（要件書 AC-24）。
-   **表示の経路は変えない:** ビューアは警告の文を `textContent` で入れる（security.md §8.1、`renderViewer.ts` の先頭のコメント）。記事の描画・保存・コピーの経路は変えない。
-   **信頼できない入力の検査を広げる:** 新しい境界は作らない。今の 3 つの境界の検査に、警告の欄の形を加える（§3.3）。形に合わない値は直さずに拒否する。[ADR-0006](../../dev/adr/0006-threat-model.md) の脅威モデルは変えない。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    WORKER[("Worker の結果の文字列")]
    MSG[("ビューアからの完成の知らせ")]
    SESSION[("storage.session の記録")]
    READ["articleResult の検査<br>(欄の集合・正の安全な整数・字数 > 上限)"]
    USE["ビューアの表示<br>(textContent)"]
    REJ["拒否<br>(result_shape・知らせの拒否・記録なし)"]

    WORKER --> READ
    MSG --> READ
    SESSION --> READ
    READ -->|"受理"| USE
    READ -->|"形に合わない"| REJ

    class WORKER,MSG,SESSION data
    class READ enhanced
    class USE,REJ process

    subgraph Legend["Legend"]
        L1[("信頼できない入力")]
        L2["検査を広げる部品"]
        L3["変えない部品"]
    end
    class L1 data
    class L2 enhanced
    class L3 process
```

矢印 A → B は、A の値が B へ渡ることを表す。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. writer の流れ

```mermaid
flowchart TD
    G["下書きの生成<br>(または再利用)"] --> C1{"字数の調整を行い、<br>本文が上限を超える?"}
    C1 -->|"はい"| S["字数の調整 (1 回)<br>結果が上限を超えても続ける"]
    C1 -->|"いいえ"| R
    S --> R["検証・推敲<br>(実行・再利用・省略)"]
    R --> F{"最終の字数の確認:<br>本文が上限を超える?"}
    F -->|"はい"| W["警告を持つ記事"]
    F -->|"いいえ"| N["警告のない記事"]
```

矢印は処理の順を表す。どの工程の失敗も、今のまま記事全体の失敗である（図には描かない）。最終の字数の確認は、再開の段と省いた工程によらず必ず通る。

### 6.2. 拡張で記事が完成するときの流れ

```mermaid
sequenceDiagram
    participant M as 記事生成モジュール (Worker)
    participant V as 実行するビューア
    participant SW as Service Worker
    participant S as storage.session
    participant O as ほかのビューア

    M-->>V: generate の結果 (article.lengthWarning を含む)
    V->>V: readGenerateResult で検査
    alt 形に合わない
        V->>SW: internal / result_shape の失敗を知らせる
    else 受理
        V->>SW: 完成の知らせ (article をそのまま)
        SW->>SW: runResult で検査
        SW->>S: done の記録を書く (article に警告を含む)
        SW-->>V: 書き込みの後に応答
        V->>V: 警告の要素を示し、状態の要約に完成の文と警告の文を書く
        S-->>O: 変更の知らせ
        O->>O: 記録を検査して読み、同じく警告を示す
    end
```

記録が記事を保持できないとき（`unstored`）は、実行するビューアが、受理した結果の記事から同じく警告を示す。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト

-   **writer:** 字数の調整が上限を超える本文を返す場合に、検証・推敲へ進み、字数の調整を 1 回だけ呼び、警告を持つ記事を返すこと（AC-01・AC-02）。検証・推敲が本文を上限の上へ伸ばす場合と、上限の下へ縮める場合（AC-02・AC-03）。縮めた本文が元より長い場合（AC-04）。`--no-shorten` に当たる設定と、`--after review`・`--after shorten` の再開で、上限を超えた本文に警告が付くこと（AC-19〜AC-21）。上限を超えた字数の調整の結果が保存されること（AC-21）。上限を超えた本文で検証・推敲が失敗したとき、記事が失敗すること（AC-05）。上限を超えても各工程が `StageFinished` を受けること（AC-13）。
-   **書き換える既存のテスト（H-07）:** 次のテストは `ErrTooLong` の失敗を確かめている。どれも警告を確かめるテストに書き換え、消さない。
    -   `internal/writer/steps_test.go:283` の `TestWriteTooLong`（3 つの場合）
    -   `internal/writer/artifact_test.go:481` の `TestResumeFinalLengthCheck`
    -   `internal/writer/progress_test.go` の表の 2 行（「reused review over the limit」と「final length check」）。失敗でなくなるので、成功の進捗の行として確かめる
    -   `internal/writer/usage_test.go:541` の `TestTokenUsageErrorTransparent`。`ErrTooLong` を番兵の例として使うだけなので、ほかの番兵に替える
    -   `cmd/yt2column/run_test.go:1451` の `TestRunTooLongHint`。警告の行を確かめ、`--no-shorten` のヒントが出ないことを確かめるテストに替える

    消すテストが出たときは、[CLAUDE.md](../../../CLAUDE.md) の「Deleting a test is a claim that must be checked」に従い、単独のコミットにしてカバレッジを比べる。
-   **extjob:** 警告を持つ記事の結果が `lengthWarning` を持ち、持たない記事の結果が欄を持たないこと（AC-07・AC-08）。結果の大きさの検査が欄を数えること。
-   **devfake:** `overlong` の下書きと縮めた本文が上限を超え、縮めた本文が下書きより短いこと。`-fail-at shorten` を `overlong` で受理すること。`overlong` の記事が警告を持つこと（extjob か開発用のコマンドのテストで）。
-   **CLI:** 警告を持つ記事で、`--out` のファイルが警告を持たない記事と同じ書式で、警告の行が出て、終了コードが 0 で、キャッシュが消えること（AC-18）。警告を持たない記事で行が出ないこと（AC-22）。行が記事の文字列を含まないこと（AC-24、今の `requireSafeOutput` を使う）。
-   **拡張の形の検査:** `articleResult` が AC-30 の形だけを受理すること。欄の追加の値、値の欠け、整数でない値、0 と負の値、字数が上限以下の値を拒否すること。3 つの境界で、拒否が `result_shape`・知らせの拒否・記録なしになること（AC-31〜AC-33）。完成でない状態が欄を持てないこと（AC-34）。
-   **ビューア:** 警告を持つ記録と `unstored` の記事で要素と文を示し、持たないときは示さず告知もしないこと（AC-09）。完成の文と警告の文が同じ状態の要約に入ること（AC-14）。ja と en のカタログに文があること（AC-12）。保存とコピーの内容が警告を含まないこと（AC-10）。
-   **ポップアップ:** 警告を持つ完成の記録の表示と告知が、警告を持たない記録と同じであること（AC-11）。
-   **スタイル:** ビューアの警告のセレクタが、`style.test.ts` のコントラストの一覧に入ること（AC-16）。

各テストは、確かめる振る舞いを壊すと失敗することを、コミットの前に確かめる（[CLAUDE.md](../../../CLAUDE.md) の「Every test must be able to fail for its stated reason」）。

### 7.2. 統合テスト・手動の確認

-   `make ext-build-dev FAKE_ARTICLE=overlong` の拡張で、ビューアの警告の表示、ライトとダークの見た目、スクリーンリーダーでの告知、閉じたタブの復元と読み込み直しの後の表示を手で確かめる（AC-09・AC-14〜AC-17）。
-   本物の LLM の呼び出しは行わない。

### 7.3. セキュリティテスト

-   §7.1 の拡張の形の検査のテストが、信頼できない入力の拒否を確かめる（AC-30〜AC-34）。
-   CLI の警告の行が記事の文字列を含まないことを確かめる（AC-24）。

### 7.4. 文書のテスト

-   `docs/dev/guides/development.md` の値を読むガードテスト（`extension/test/jobCodes.test.ts` はジョブの記録の値の表を、`cmd/yt2column/devbuild_docs_test.go` は `FAKE_ARTICLE` の受理する値を `devfake.Articles()` と比べる）が、表の変更に合わせて通ること。ジョブの記録の値の表に警告の欄の行を足すか、表の外の文で述べるかは、ガードテストの読み方を見て計画で決める（AC-28）。
-   文の意味は PR のレビューで読む（AC-25〜AC-27・AC-29）。

## 8. 実装優先順位 (Implementation Priorities)

次の順で実装する。PR の区切りは実装計画で決める。

1.  **writer と CLI:** `LengthWarning`、最終の字数の確認、`ErrTooLong` と `checkReusedReviewLength` の削除、CLI の警告の行とヒントの削除、既存のテストの書き換え。`ErrTooLong` を消すと CLI がビルドできなくなるので、同じ段で行う。CLI の仕様を述べる文書（cli.md・generation.md・project_overview.md・claude_output_limit.md）も直す。
2.  **extjob と開発用の fake:** `ArticleResult` の欄、`overlong` の種類、development.md の開発用のコマンドとビルドの表。
3.  **拡張:** 形の検査、ビューアの表示、カタログ、CSS とそのテスト。development.md のジョブの記録の節、INSTALL.md、production_profile.md を直す。
4.  **ADR の後始末:** 最後の段で、[ADR-0002](../../dev/adr/0002-post-generation-steps.md) の「食い違い」の項を消す（編集上の訂正の第 2 種）。コードと文書が決定に合った後でなければ消せないためである。

## 9. 将来の拡張性 (Future Extensibility)

-   **上限の見直し:** 上限そのものを変えるタスク（要件書 §2.3）は、`maxBodyChars` を変えるだけで、警告の値・ビューアの文・CLI の行がそれに従う。上限の値を書き写した場所はない。
-   **ほかの警告:** 記事についての別の知らせが要るようになったときは、`ArticleResult` に別の省略できる欄を足し、同じく `articleResult` で検査する。今は 1 種類なので、警告の一覧のような一般の仕組みは作らない（YAGNI）。
