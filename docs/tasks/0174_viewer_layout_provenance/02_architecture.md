# アーキテクチャ設計書：ビューアの配置を見直し、記事に出典と作成情報を示す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-26 |
| Review date | 2026-12-26 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下、要件書）の F-001〜F-008 を実現する設計を定める。Go は、コピーする Markdown と保存するファイルの完成した文字列に加えて、本文・記事のタイトル・出典・モデルを分けた値として返す。ビューアは、分けた値から画面を組み立て、完成した文字列をコピーと保存に使う。本書が挙げる既存のコードの行番号と挙動は、コミット `43fb5c68` で確かめたものである。

用語は要件書 §3.1 と [用語集](../../translation_glossary.md) に従う。「値」と書くときは、動画のタイトル・チャンネル名・記事のタイトル・本文・モデル名のように、外部か LLM から来る文字列を指す。

### 1.1. 設計原則

-   **書式は Go の 1 か所:** 出典の行、作成情報の文、エスケープ、無効化、モデルをまとめるかの判断は `internal/publisher` に置く。拡張は、Go が返した文字列を加工しない（[ADR-0049](../../dev/adr/0049-wasm-core-sharing.md)）。
-   **型による役割の受け渡し:** ビューアは、記事のタイトル・出典・モデルを Markdown の中身から取り出さず、結果の欄として受け取る（[CLAUDE.md](../../../CLAUDE.md)「Declare, don't infer」、[ADR-0017](../../dev/adr/0017-viewer-markdown-rendering.md)）。
-   **不正な値の拒否:** 形に合わない動画のタイトル、版、結果の欄は拒否する（同「Reject, don't normalize」）。
-   **ポップアップの表示の維持:** ポップアップと共有する描画と文言は残し、ビューアだけの描画を分ける。

### 1.2. 設計の際に決めたこと（2026-12-26）

人と決めたこと（H-NN は、§1.3 で述べる設計への申し送りの番号である）:

-   **Markdown を組み立てる場所（H-01・H-02）:** 無効化した本文、コピーする Markdown、保存するファイルの 3 つを、Go が完成した文字列で返す。
    -   理由: 書式と無効化の規則が Go の 1 か所に収まり、CLI と食い違わない。
    -   大きさ: 本文は結果に 3 回入る。8,000 字の日本語の本文は 1 回が約 24 KB なので、3 回で約 72 KB になり、上限の 256 KiB に収まる。結果に収まる本文の最大は、概算で約 4.3 万字から約 2.9 万字に減る。
    -   採らなかった案: Go が前後の部分と本文を分けて返し、拡張が連結する案。結果は小さくなるが、連結の規則が拡張にも必要になる。
    -   ADR の判断: ADR-0049 の決定（規則を Go に置く）は変えず、結果の形への参照だけを足す。完成した記事が持つ欄が増えるので、[ADR-0027](../../dev/adr/0027-article-job-api.md) を更新する。
-   **版の渡し方（H-01）:** `generate` のリクエストに、必須のメンバ `appVersion` を足す。拡張が、動いている manifest の `version` を渡し、Go が形を検査する。`inputDigest` には含めない。
    -   理由: 版の出どころが manifest の 1 か所のままになる。
    -   採らなかった案: ビルドのときに WASM へ埋め込む案。manifest と WASM の版が食い違わないようにする検査が必要になる。
    -   ADR の判断: 境界の形が変わるので、[ADR-0049](../../dev/adr/0049-wasm-core-sharing.md) を更新する。
-   **文節の境目での改行（AC-50）:** CSS の `word-break: auto-phrase` を使う。
    -   理由: 依存もコードも足さずに済む。効かないブラウザでは通常の改行になるだけで、表示は壊れない。
    -   未確認の点: このリポジトリでは、Chrome でも Brave でも効き目を確かめていない。実装の PR で両方を目で確かめる（§7.3）。どちらかで効かなければ、AC-50 を満たさないので、人に扱いを尋ねる。
    -   採らなかった案: 設計の承認前に両方のブラウザで確かめる案（手作業が 1 回増える）と、文節の分割を自作する案（辞書か規則の保守が必要になる）。
    -   ADR の判断: なし（ビューアの中で閉じる）。
-   **閉じていないコードブロック（取り下げ）:** 本文のコードブロックが閉じていないと末尾の作成情報がコードの中に入る、という残余のリスクを受け入れるかを尋ねたが、前提が誤っていた。LLM の出力の検査は、閉じていないコードブロックと生の HTML を持つ本文をすでに拒否する（`internal/writer/markdown.go:45-50`、`internal/writer/output.go:78`）。このリスクは存在しないので、決定も取り下げる。

設計者が決めたこと（人に尋ねなかったもの。どれもこのタスクの中で閉じるので、ADR は作らない）:

-   **エスケープする文字（H-03）:** §3.3 のとおり、行の途中で記法になりうる 10 個の記号に限る。
-   **記録が捨てられた状態の置き場所（H-05）:** `JobDisplay` ではなく、ビューアだけが使う `ViewerState` に足す。申し送りの候補と違うのは、`JobDisplay` に足すと、起こりえない状態の分岐がポップアップにも必要になるためである。
-   **モデルの欄の形:** 1 つにまとめるか工程ごとに書くかを Go が決め、種類を宣言した値で返す。同じ判断を Go と拡張の 2 か所に書かないためである。
-   **開発用のコマンドの版:** `cmd/yt2column-extjob` は、固定の版 `0.0.1` を渡す。拡張の外で動き、manifest を持たないためである。
-   **Mattermost の実機での確認:** 求めない。`@` を無効化するかどうかの規則は変えず、新しく加わるエスケープと `[` の扱いは、0083 が記録したソースの読解と CommonMark の規則で判断できるためである。実機で確かめていない点は §5.3 に残す。

### 1.3. 設計への申し送りへの対応

[design_handoff.md](design_handoff.md) の各項目に、次のとおり対応する。

| 項目 | 対応 |
|---|---|
| H-01 値を運ぶ型と組み立てる場所 | 候補のとおり、Go が完成した文字列を作る。版は `generate` のメンバで渡す（§3.2〜§3.4） |
| H-02 結果の大きさ | 本文を 3 回入れる。1 件の上限は変えない。`maxResultSize` は `articleResult` が作った記事を JSON にして測る（`internal/extjob/run.go:296`）ので、新しい欄も大きさに含まれる。記録の合計の上限への影響は §3.4 に書く |
| H-03 エスケープと無効化の順序 | 無効化を先、エスケープを後にする。バックスラッシュだけを使い、`@` はエスケープしない（§3.3） |
| H-04 出典の行の `[` | 本文より前の値に `[` があれば、本文の URL のパスの `/@` も無効化する（§3.3）。コードが置く `[` を数えなくてよいことを §5.2 で確かめた |
| H-05 記録が捨てられた後の状態 | `ViewerState` に `dropped` を足し、見出しなどの値を保つ（§3.6） |
| H-06 ポップアップと共有する描画 | 部品は共有したまま、見出しと重なる文だけを呼び出し側から渡す。ビューアは、記事を持つ状態では `jobStateNodes` を呼ばない（§3.7） |
| H-07 見出しと文言の重なり | 見出しと重なる文を除く。除いた後に理由か手順が残る状態には、ビューアだけの文言を足す。1 文だけの「準備中」「読み込み中」「生成中」には足さない（§3.7） |
| H-08 開発用のビルドの印 | 独立した要素にして、通知より前のページの先頭に置く（§3.7） |

### 1.4. 概念モデル

1 つの記事から、読む相手ごとに 3 種類の出力を作る。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    ART[("writer.Article")]
    VER[("拡張の版")]
    PUB["internal/publisher"]
    PARTS[("分けた値<br>(本文・タイトル・出典・モデル)")]
    COPY[("コピーする Markdown")]
    FILE[("保存するファイル")]
    OUT[("CLI の --out のファイル")]
    VIEW["ビューア"]

    ART --> PUB
    VER --> PUB
    PUB -->|"無効化あり"| PARTS
    PUB -->|"無効化あり"| COPY
    PUB -->|"無効化なし"| FILE
    PUB -->|"無効化なし・版なし"| OUT
    PARTS -->|"描く"| VIEW
    COPY -->|"そのままコピーする"| VIEW
    FILE -->|"そのまま保存する"| VIEW

    class ART,VER,PARTS,COPY,FILE,OUT data
    class PUB,VIEW enhanced

    subgraph Legend["Legend"]
        L1[("値")]
        L2["変える部品"]
    end
    class L1 data
    class L2 enhanced
```

矢印 A → B は、値 A を部品 B が受け取るか、部品 A が値 B を作ることを表す。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    subgraph GoSide["Go"]
        WR["internal/writer"]
        PB["internal/publisher"]
        EXT["internal/extjob"]
        CLI["cmd/yt2column"]
    end

    subgraph Page["拡張"]
        MAN[("manifest の version")]
        RUNNER["viewerRunner.ts"]
        READ["core/wasmResult.ts"]
        COORD["jobCoordinator.ts"]
        STORE[("ジョブの記録")]
        APP["viewerApp.ts"]
        PHASE["core/viewerPhase.ts"]
        TITLE["core/viewerTitle.ts"]
        RV["ui/renderViewer.ts"]
        RJ["ui/renderJob.ts"]
        POP["ui/render.ts<br>(ポップアップ)"]
    end

    WR -->|"writer.Article"| EXT
    WR -->|"writer.Article"| CLI
    EXT -->|"記事と版"| PB
    CLI -->|"記事"| PB
    MAN -->|"appVersion"| RUNNER
    RUNNER -->|"generate のリクエスト"| EXT
    EXT -->|"結果の JSON"| READ
    READ -->|"検査した結果"| RUNNER
    RUNNER -->|"完成の知らせ"| COORD
    COORD -->|"書く"| STORE
    STORE -->|"検査した記録"| APP
    MAN -->|"作成情報の版"| APP
    APP -->|"状態"| PHASE
    PHASE -->|"見出しの種類"| RV
    PHASE -->|"タブの印の種類"| TITLE
    TITLE -->|"タブのタイトル"| APP
    APP -->|"状態と記事"| RV
    RJ -->|"記事を持たない状態の部品"| RV
    RJ -->|"状態の部品"| POP

    class MAN,STORE data
    class COORD process
    class WR,PB,EXT,CLI,RUNNER,READ,APP,PHASE,TITLE,RV,RJ,POP enhanced

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["変えない部品"]
        L3["変える・加える部品"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

矢印 A → B は、A の出力が B の入力になることを表す。新しい関係は、`manifest の version` から出る 2 本と、`core/viewerPhase.ts` に出入りする 3 本である。ほかは今のコードにある関係で、運ぶ値の形だけが変わる。`cmd/yt2column` から `internal/publisher` へは、記事が `internal/pipeline` を経て渡る。

### 2.2. コンポーネント配置

| ファイル | 本タスクでの扱い |
|---|---|
| `internal/writer/writer.go` | `Article` に `VideoTitle` を足す。`Body` は出典のブロックを含まなくなる |
| `internal/writer/output.go` | `sourceLabel`・`sourceBlock`・`bodySeparator` をなくす（29-33・241 行目）。`CheckVideoTitle` を足し、`CheckChannelName` と規則を共有する |
| `internal/writer/errors.go`・`article.go`・`prompt.go` | `ErrInvalidVideoTitle` を足し、`CheckPublishable` と `validateTranscript` で動画のタイトルを検査する |
| `internal/publisher/provenance.go`（新規） | 版の型、出典の行、作成情報の文、エスケープ、モデルのまとめ方 |
| `internal/publisher/display_render.go` | 分けた値とコピーする Markdown を作る。`NeutralizedDisplayMarkdown` と `NeutralizeHeading` を `NeutralizeArticle` に置き換える |
| `internal/publisher/file_render.go`・`file.go` | `generator` を足し、`FileContent` に版を渡す。使われなくなる `escapeLeadingMarkdown` と、それだけが使う関数（87-198 行目）をなくす |
| `internal/extjob/extjob.go` | `Prepare` で動画のタイトルを検査する。`Prepared.videoTitle` をなくす |
| `internal/extjob/module.go` | `generate` のリクエストに `appVersion` を足す |
| `internal/extjob/run.go` | `ArticleResult` に欄を足す。`Run` が版を受け取る |
| `cmd/yt2column-extjob/run.go` | リクエストに固定の版を入れる |
| `prompts/system.tmpl`・`shorten_system.tmpl` | 文言を改める（AC-40） |
| `extension/src/core/wasmResult.ts` | `ArticleResult` の新しい欄を検査する |
| `extension/src/core/articleMarkdown.ts` | 記事のタイトルの見出しの規則をなくす |
| `extension/src/core/viewerPhase.ts`（新規） | 状態から、見出しとタブのタイトルの種類を決める |
| `extension/src/core/viewerTitle.ts`・`jobView.ts` | タブの印と記事のタイトルを足す。`ViewerState` に `dropped` を足す |
| `extension/src/core/i18n/catalog.ts`・`en.ts`・`ja.ts` | 見出し、ビューアだけの文言、出典・作成情報・タブのタイトルの文言を足す |
| `extension/src/browser/chromeDeps.ts`・`viewer.ts` | manifest の `version` を読む関数を足し、渡す |
| `extension/src/viewerRunner.ts` | `generate` のリクエストに `appVersion` を入れる |
| `extension/src/viewerApp.ts` | 記録が捨てられた状態と、2 組の操作を扱う |
| `extension/src/ui/renderViewer.ts`・`articleBody.ts`・`icons.ts` | 新しい配置を描く。節の見出しを `h2` にする。外部リンクの印を足す |
| `extension/src/ui/renderJob.ts`・`render.ts` | 見出しと重なる文を、呼び出し側から受け取る。ポップアップの表示は変えない |
| `extension/static/viewer.html`・`viewer.css` | 要素の並びと見た目を改める |
| 文書 | AC-41〜AC-44 が挙げる文書 |

次のファイルは変えない。`extension/src/core/jobRecord.ts`・`jobMessages.ts`・`jobCoordinator.ts` は、記事を `articleResult` で読むか、そのまま運ぶ（`extension/src/jobCoordinator.ts:730-740`）ので、新しい欄もそのまま検査され、運ばれる。`--artifacts` の中間生成物は、本文を出典のブロックなしで持つ（`internal/writer/artifact.go:61`）ので、形は変わらない。

## 3. コンポーネント設計 (Component Design)

### 3.1. 動画のタイトルの検査（F-007）

```go
// ErrInvalidVideoTitle is wrapped by CheckVideoTitle.
var ErrInvalidVideoTitle = errors.New("invalid video title")

// CheckVideoTitle applies the rules of CheckChannelName to a video title.
// The empty title means "no title" and passes.
func CheckVideoTitle(title string) error

type Article struct {
	Title      string
	VideoTitle string // the video's title; empty when there is none
	Body       string // Markdown, without the source line and the creation note
	// ... the other fields stay as they are ...
}
```

検査は、チャンネル名と同じ 3 か所に置く。拡張の入力の入口（`Prepare`。`ErrInvalidInput`）、LLM を呼ぶ前（`validateTranscript`。`ErrInvalidTranscript`）、出力の直前（`CheckPublishable`。`ErrInvalidArticle`）である。後の 2 か所のエラーは `ErrInvalidVideoTitle` も包む。エラーは破った規則だけを示し、値を含まない。

### 3.2. 版の型

```go
// AppVersion is the version the creation note and the front matter name. The
// zero value declares that the entry point has no version (the CLI).
type AppVersion struct{ value string }

// NewAppVersion accepts one to four integers from 0 to 65535 joined by ".",
// with no leading zeros. The rule is this package's own; it is meant to accept
// every version Chrome accepts in a manifest.
func NewAppVersion(value string) (AppVersion, error)
```

欄は非公開なので、検査を通らない文字列は版になれない。版がないことはゼロ値で宣言し、空文字の受け渡しから推し量らない。`NewAppVersion("")` はエラーである。

### 3.3. 出典の行と作成情報の文（F-005）

`internal/publisher` は、次の 2 つの入口を持つ。どちらも最初に `CheckPublishable` を通す。

```go
// NeutralizedArticle is an article as the viewer shows and copies it, with
// the mentions of every value neutralized.
type NeutralizedArticle struct {
	Title       string
	VideoTitle  string // empty when there is none
	ChannelName string // empty when there is none
	Models      Models
	Body        string
	Markdown    string // the whole copied Markdown; holds Body unchanged
	Neutralized bool   // whether Markdown has at least one inserted U+200B
}

func NeutralizeArticle(a writer.Article, v AppVersion) (NeutralizedArticle, error)

// FileContent returns the front matter and the Markdown, not neutralized.
func FileContent(a writer.Article, v AppVersion) (string, error)

// Models names the models an article's steps used. Kind declares which fields
// are set; its zero value is not a kind, and a reader rejects it.
type Models struct {
	Kind    ModelsKind // ModelsSingle or ModelsPerStep
	Model   string     // ModelsSingle only
	Draft   string     // ModelsPerStep only, as are the two below
	Shorten string     // empty when the step did not run
	Review  string     // empty when the step did not run
}
```

-   **組み立ての共有:** コピーする Markdown と、保存するファイルのフロントマターより後の部分は、同じ組み立ての関数に、無効化した値か元の値を渡して作る。両者の違いは無効化の有無だけになる（AC-30）。`FilePublisher` はゼロ値の版を渡す（AC-31）。
-   **区切り:** 本文の後ろには、今と同じく必ず `\n\n` を加えてから区切り線を置く。本文がどう終わっていても空行ができるので、`---` が見出しの下線として読まれない（AC-23）。閉じていないコードブロックと生の HTML を持つ本文は、LLM の出力の検査が拒否する（`internal/writer/output.go:78`）ので、末尾の作成情報がコードや HTML の一部になることもない。
-   **作成情報の文:** 作成情報の文は、記事だけが別の場所へ渡っても AI の生成だと分かるようにするためのものである。強調の記法は使わず、料金と所要時間は含めない（AC-28）。名前は、開発用のビルドでも `ヨムドウガ` である（AC-29）。
-   **モデルのまとめ方:** 記事が経た工程は、`Model` と、nil でない `Shorten`・`Review` である。フロントマターがモデルを書く条件（`internal/publisher/file_render.go:52-59`）と同じで、`--after` で再利用した工程も含む（AC-27）。モデル名が同じかどうかは、無効化とエスケープの前の値で比べる。

**値の加工の順序（H-03）。** 動画のタイトル・チャンネル名・モデル名は、無効化してからエスケープする。記事のタイトルと本文は、今と同じく無効化だけをする。

-   **エスケープする文字:** `\`・`` ` ``・`*`・`_`・`[`・`]`・`<`・`>`・`&`・`~` の 10 個の直前に `\` を置く。これらの値は必ず行の途中に入るので、行頭でだけ働く記号（`#`・`-`・`+`・数字と `.`）は対象にしない。`!` は、直後の `[` がエスケープされるので画像にならない。`~` は CommonMark の記法ではないが、Mattermost などの打ち消し線を防ぐために含める。
-   **順序の理由:** Markdown の値が、画面に示す値に `\` を足しただけのものになり、U+200B の位置が画面と一致する（AC-32）。先にエスケープすると、語の途中の `&#64;` の直前が `\` に変わり、画面の値では無効化しない箇所まで無効化する。
-   **`@` の直前の扱い（AC-32）:** `\` を置くのは 10 個の記号の直前だけで、`@` は含まない。そのため、`Tech@here` の `@` の直前に `\` が入ることはない。`_@here` のように記号の直後にある `@` は、もともと対象の `@` として無効化される。語の途中の文字参照（`Tech&#64;here`）は無効化されず、`Tech\&#64;here` になる。エスケープした `&` は CommonMark では文字参照を始めないので、`&#64;` という文字のまま表示され、`@` にはならない。
-   **タイトルがないとき:** 出典の行は、検証済みの動画 ID から作った `SourceURL` の自動リンクになる（AC-25）。

**無効化の規則（H-04）。** `neutralizeAts` は変えない。値ごとに、URL のパスの `/@` を変えずに残すかどうか（今の引数 `keepURLPaths`）を次のように渡す。

| 値 | URL のパスの `/@` |
|---|---|
| 記事のタイトル | 今と同じ条件で残す |
| 動画のタイトル・チャンネル名・モデル名 | 無効化する |
| 本文 | 今と同じ条件で残す。ただし、記事のタイトル・動画のタイトル・チャンネル名のどれかに `[` があれば無効化する |

本文より前に `[` があると、今の判定は本文のどの `/@` も残さない（`internal/publisher/mention.go` の `urlPathTracker.step` は、`[` の後では URL を始めない）。そのため、この場合に `keepURLPaths` に偽を渡せば、本文を分けて無効化しても、全体を 1 つの文字列として無効化したときと同じ結果になる。

値ごとに無効化するので、値の先頭の `@` は直前の文字によらず対象になる。

### 3.4. 記事生成モジュールの境界（AC-46）

`generate` のリクエストのメンバは、`{inputDigest, appVersion, settings}` の閉じた集合になる。`appVersion` がないか、文字列でないか、`NewAppVersion` を通らないときは、今のリクエストの形が不正な場合と同じく `internal`（詳細は `request_shape`）で失敗する。この検査は LLM を呼ぶ前に終わる。

```go
type ArticleResult struct {
	Title               string `json:"title"`
	Body                string `json:"body"`
	Markdown            string `json:"markdown"`
	MentionsNeutralized bool   `json:"mentionsNeutralized"`
	VideoTitle          string `json:"videoTitle"`
	ChannelName         string `json:"channelName"`
	Models              Models `json:"models"`
	File                string `json:"file"`
	// ... Cost, DurationMs and LengthWarning stay as they are ...
}

// Models is {"kind":"single","model"} or
// {"kind":"per_step","draft","shorten"?,"review"?}.
type Models struct {
	Kind    string `json:"kind"`
	Model   string `json:"model,omitempty"`
	Draft   string `json:"draft,omitempty"`
	Shorten string `json:"shorten,omitempty"`
	Review  string `json:"review,omitempty"`
}
```

`Run` は版を引数に加える。

```go
func Run(ctx context.Context, p Prepared, v publisher.AppVersion, deps Deps, obs Observer) Result
```

動画のタイトルは `writer.Article` が持つようになるので、`complete`・`articleResult`・`maxResultSize` は、別の引数として受け取らなくなる。

拡張の側の型は次のとおりである。`articleResult` は、欄の集合が種類ごとにちょうど合うことと、`title`・`body`・モデル名が空でないことを確かめる。

```ts
export type ArticleModels =
  | { readonly kind: "single"; readonly model: string }
  | {
      readonly kind: "per_step";
      readonly draft: string;
      readonly shorten?: string;
      readonly review?: string;
    };
```

結果とジョブの記録の大きさの上限、記録の版は変えない。8,000 字の記事なら 50 件でも約 4 MB で、記録の合計の上限（8 MiB。`extension/src/jobCoordinator.ts:65`）に収まる。1 件が上限の 256 KiB に近い記事ばかりなら、約 32 件で合計の上限に達し、今と同じく、超えた分の記録が捨てられる。前の形の記録は欄の集合が合わないので、記録がないものとして扱われる。拡張の更新で記録は消える（[ADR-0027](../../dev/adr/0027-article-job-api.md)）ので、この扱いが利用者に見えることはない。

### 3.5. 本文の解釈（AC-02・AC-33）

`parseArticleMarkdown` には `body` だけを渡す。`# ` か、`#` とタブで始まる行の規則をなくすので、その行は段落か、リストの項目の続きの行になり、行頭の記号を含む文字のまま示される。行の中の強調などの記法は、ほかの段落と同じく働く。`ArticleBlock` の見出しは節の見出しだけになり、`level` をなくして `h2` で描く。この変更は [0063 要件定義書](../0063_viewer_markdown/01_requirements.md) §3.2 の B-2 を改めるもので、理由は ADR-0017 の決定 1 にある。今の挙動を確かめるテストは §7.1 に挙げる。

### 3.6. ビューアの状態（F-003・F-004）

`ViewerState` に、記事の表示中に記録が捨てられた状態を足す。

```ts
export type ViewerState =
  // ... the current kinds ...
  /** The record was dropped while its article was shown; only this page holds the article. */
  | { readonly kind: "dropped"; readonly article: ArticleResult };

/** What the main heading and the page title show for a state. */
export type ViewerPhase =
  | { readonly kind: "preparing" | "loading" | "generating" | "failed" | "stopped" | "unknown" | "lost" | "invalid-link" }
  | { readonly kind: "article"; readonly title: string };

export function viewerPhase(state: ViewerState): ViewerPhase;
```

-   **見出しとタブのタイトル:** `viewerPhase` は要件書 F-003 の表の「状態」の列に当たる。見出しの文言とタブの印は、どちらもこの値から選ぶので、食い違わない。タブのタイトルの `<動画>` の部分（要件書 F-003）は、今の `viewerTitle` の決め方のままとする。
-   **記録がなくなったとき:** 記事を示していれば `dropped` に移り、出典の値、タブのタイトルの元、保存するファイルの名前（`fileTitle`）を書き換えない。示していなければ、今と同じくビューアの URL が持つ値に戻して「記事が失われた」を示す。
-   **記録に書けなかった記事:** このページが実行して持っている結果（`viewerApp.ts` の `held`）を示している間に記録がなくなっても、`unstored` のまま、値も保つ。知らせる内容が同じだからである。
-   **読み込み直し:** `dropped` はページのメモリにだけある。読み込み直すと記録が見つからず、「記事が失われた」になる（AC-22）。

```mermaid
stateDiagram-v2
    state "準備中・生成中・失敗など" as NoArticle
    state "完了" as Done
    state "記録に書けなかった" as Unstored
    state "記録が捨てられた" as Dropped
    state "記事が失われた" as Lost

    [*] --> NoArticle
    NoArticle --> Done : 完成の記録
    NoArticle --> Unstored : 記録にない完成の結果
    NoArticle --> Lost : 記録がない
    Done --> Dropped : 記録がなくなる
    Dropped --> Lost : 読み込み直し
    Unstored --> NoArticle : 読み込み直し
```

矢印 A → B は、書かれた出来事でビューアの状態が A から B へ移ることを表す。`[*]` は、ページを開いた時点である。図の「準備中・生成中・失敗など」は、記事を持たない状態のうち「記事が失われた」を除いたものをまとめている。「記録に書けなかった」から読み込み直すと、残っている記録の状態（ふつうは失敗）を示し、記録もなければ「記事が失われた」になる。

### 3.7. ビューアの配置と描画（F-001〜F-004・F-006）

ページの要素は次の順に並べる。DOM の順、読み上げの順、フォーカスの順は同じである（AC-01）。

| 順 | 要素 | 示す状態 |
|---|---|---|
| 1 | 開発用のビルドの印 | 開発用のビルドのすべての状態 |
| 2 | 通知（既存の記事、記事を保持できなかった・記録が捨てられた、字数の超過の順） | 当てはまるとき |
| 3 | 主見出し（`h1`） | すべて |
| 4 | 出典（`dl`） | 「リンクが正しくない」を除くすべて |
| 5 | 状態の内容 | 記事を持たない状態 |
| 6 | 操作の組（前） | 記事を持つ状態 |
| 7 | 本文 | 記事を持つ状態 |
| 8 | 操作の組（後） | 記事を持つ状態 |
| 9 | 作成情報 | 記事を持つ状態 |

-   **主見出し:** 記事のタイトルのときだけ `lang="ja"` を付け、ほかの状態では外す（AC-49）。
-   **出典:** `dt` と `dd` の組を 2 つ持つ。リンクの要素は状態が変わっても作り直さず、中の文字だけを変えるので、フォーカスが残る（AC-17）。リンク先は今と同じ検査を通った `videoUrl` である。動画のタイトルがないときの代わりの文字は、記事を持つ状態でも拡張が読んだ値を使う。リンクは 44×44 CSS ピクセル以上を保ち、ブラウザのフォーカスの枠を残す（AC-47）。
-   **外部リンクの印:** 印は `aria-hidden` の SVG で、「新しいタブで開く」は、画面に表示しない文字列としてリンクの中に置き、選択によるコピーに入らないようにする。タイトルの最後の文字と印の間で改行しないことは CSS で実現し、タイトルの文字列に文字を足さない。動画と作成情報のリンクで同じ部品を使う（AC-05・AC-10）。
-   **状態の内容:** 失敗・止まった・生成中などでは、`renderJob.ts` の部品を今と同じ条件で使う。`jobStateNodes`・`jobStateSummary`・`startFailure`・`startFailureSummary` は、見出しと重なる文を引数で受け取るようにし、ポップアップは今の文言を、ビューアはビューア向けの文言を渡す。最初の文が見出しと重なる「止まった」「開始の結果が不明」「失われた」「リンクが正しくない」では、重なる文を除いたビューアだけの文言をカタログに足して使う。「準備中」「読み込み中」「生成中」の今の文言は、見出しと重なる 1 文だけなので、ビューアだけの文言を足さない。「準備中」と「読み込み中」では待ちの印だけを、「生成中」では手順リストと経過時間だけを示す。ポップアップも使う今の文言は変えない。
-   **操作:** 2 組のどちらも、同じ処理を呼ぶ。コピーは塗りつぶしのボタン、保存は枠線のボタンとし、形で主従を示す（AC-34）。大きさとフォーカスの枠は出典のリンクと同じにする。結果は押した組の `role="status"` の行に書き、もう一方の行を空にする（AC-35）。
-   **本文:** 枠線と、枠線のための内側の余白をなくす（AC-03）。
-   **作成情報:** 版は動いている manifest の値、モデル・所要時間・料金は結果の値を使う。記録は拡張の更新で消えるので、この版は記事を作った版と同じになる。文の中のリンクは、動画へのリンクと同じ方法で、リンクの箱そのものを 44×44 CSS ピクセル以上にする（AC-47）。行の高さは、インラインの要素の箱の大きさに入らないので、当てにしない。リポジトリの URL、`ヨムドウガ`、工程の名前は、Go と拡張のそれぞれに置き、両者が同じことを 1 つのテストで照合する。
-   **描く順序:** 本文を最後に描く。本文の描画に失敗しても、通知、出典、両方の操作、作成情報は残る（AC-36）。
-   **双方向の文字:** 見出し、出典の値、モデル名は、`dir="auto"` か `bdi` と `unicode-bidi` で周りから分ける（AC-45）。
-   **支援技術への知らせ（AC-18・AC-20）:** 今の状態の要約の領域（`#state-status`）を使う。既存の記事の通知の文は状態の文の前に、字数の超過の警告の文は後に、今と同じ条件で入れる。その間に入れる状態の文は、次のとおりである。記事を持たない状態では、見出しの文と状態の内容の文を 1 回ずつ入れる。「準備中」と「読み込み中」では見出しの文だけを、「生成中」では見出しの文と手順の状態の要約を入れる。完了では、今と同じく記事ができたことを知らせる。`dropped` に移ったときは、捨てられた通知の文だけを入れ、完成の文を繰り返さない。
-   **改行と幅（AC-50）:** 主見出しと出典には、日本語のときだけ効く `word-break: auto-phrase` と、`overflow-wrap: anywhere` を当てる。

## 4. エラーハンドリング設計 (Error Handling Design)

| 起きること | 扱い |
|---|---|
| 動画のタイトルが規則に反する | 拡張は `invalid_body` の開始の拒否、CLI は `ErrInvalidTranscript`。LLM を呼ばない |
| `appVersion` がないか、形に合わない | `internal`（`request_shape`）。LLM を呼ばない |
| 結果が 256 KiB を超える | 今と同じ `article_too_large` |
| 結果か記録の欄が形に合わない | 今と同じく、結果は `result_shape`、知らせは拒否、記録はないものとする |
| 記録が捨てられた | 記事を示していれば `dropped`、示していなければ「記事が失われた」 |
| 保存を始められない | 今と同じく何も示さない（AC-35） |

新しいエラーの型は `ErrInvalidVideoTitle` と、`NewAppVersion` が返す `ErrInvalidAppVersion` の 2 つである。どちらのメッセージも、破った規則だけを示し、値を含まない。拡張の失敗の値と内部の詳細の値は増やさない。

## 5. セキュリティ考慮事項 (Security Considerations)

[security.md](../../dev/security.md) §6・§8.1 を適用し、AC-43 のとおり改める。

### 5.1. 脅威と守り

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    META[("動画のタイトル・チャンネル名")]
    LLM[("記事のタイトル・本文・モデル名")]
    CHECK["入力と出力の検査"]
    NEUT["無効化とエスケープ"]
    SHAPE["結果の形の検査"]
    DRAW["文字としての描画"]
    T1["偽のリンクや強調"]
    T2["貼り付け先でのメンション"]
    T3["スクリプトの実行"]

    META --> CHECK
    LLM --> CHECK
    CHECK --> NEUT
    NEUT --> SHAPE
    SHAPE --> DRAW
    NEUT -.-> T1
    NEUT -.-> T2
    DRAW -.-> T3

    class META,LLM data
    class CHECK,NEUT,SHAPE,DRAW enhanced
    class T1,T2,T3 problem

    subgraph Legend["Legend"]
        L1[("信頼できない値")]
        L2["守り"]
        L3["脅威"]
    end
    class L1 data
    class L2 enhanced
    class L3 problem
```

実線の矢印 A → B は、値が A から B へ渡ることを表す。点線の矢印 A → B は、守り A が脅威 B を防ぐことを表す。

-   **リンク先:** 出典の URL は検証済みの動画 ID から作り、リポジトリの URL は定数である。どちらも値から作らない（AC-24）。
-   **描画:** 新しい値は、すべて文字のノードとして入れる。HTML としても Markdown としても解釈しない（AC-45）。本文のリンクの条件（`LinkUrl`）は変えない。
-   **版:** 拡張のページが渡す値だが、数字と `.` だけに限るので、Markdown とフロントマターの構造を変えられない。
-   **フロントマター:** `generator` も、今の値と同じ `strconv.Quote` で書く。

### 5.2. コードが置く `[` を数えない根拠（H-04）

URL のパスの `/@` を変えない条件に「URL より前に `[` がない」があるのは、Mattermost が、同じ段落に閉じていない `[` があると自動リンクを作らないためである（[0083 設計書](../0083_remove_slack_webhook/02_architecture.md) §6.3 の「自動リンクの条件」と U4）。同じ節が記録したソースの読解の範囲で、出典の行の `[` は次の理由で本文に影響しない。

-   **コピーする Markdown:** 出典の行は、空行で本文と区切られた別の段落である。値の `[` と `]` はエスケープするので、コードが置く `[` は、コードが置く `]` で閉じる。
-   **選択によるコピー:** 段落の切れ目が消えることがある（同 S3）が、コードが置く `[` は画面に現れない。値の `[` は画面に現れるので、数える。

この根拠は、0083 が読んだ版（`master` の `d504067` と `v11.11.3`）についてのものである。ほかの版で保証しないことは、今の security.md §6 と同じである。

### 5.3. 残余のリスク

要件書 §4.2 の残余のリスクに、次を加えて受け入れる。

-   貼り付け先が `\&` を CommonMark のとおりに扱わず、文字参照として解くと、値の中の `Tech&#64;here` の `@here` がメンションになりうる。Mattermost の Web の画面では確かめていない。動画のタイトルなどに `@` の文字参照がそのまま書かれ、かつ語の途中にあるときに限られる。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. 記事の完成から表示まで

```mermaid
sequenceDiagram
    participant V as 実行するビューア
    participant M as 記事生成モジュール
    participant P as internal/publisher
    participant S as Service Worker

    V->>M: generate(inputDigest, appVersion, settings)
    M->>M: リクエストの形と版を検査する
    alt 形に合わない
        M-->>V: failed (internal, request_shape)
    else 形に合う
        M->>M: 3 つの工程で記事を作る
        M->>P: NeutralizeArticle と FileContent
        P-->>M: 分けた値、Markdown、ファイル
        M->>M: 結果の大きさを検査する
        M-->>V: done (article)
        V->>V: 結果の形を検査する
        V->>S: 完成の知らせ
        S-->>V: 記録の変更の知らせ
        V->>V: 記事を持つ状態を描く
    end
```

矢印は、呼び出しか知らせ（実線）と、その結果（点線）を表す。

### 6.2. 記録がなくなったとき

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    EV[("記録がないという知らせ")]
    Q{"記事を示しているか"}
    H{"記録に書けなかった<br>記事か"}
    KEEP["unstored のまま"]
    DROP["dropped に移る"]
    LOST["「記事が失われた」を示す"]

    EV --> Q
    Q -->|"いいえ"| LOST
    Q -->|"はい"| H
    H -->|"はい"| KEEP
    H -->|"いいえ"| DROP

    class EV data
    class LOST process
    class Q,H,KEEP,DROP enhanced

    subgraph Legend["Legend"]
        L1[("入力")]
        L2["今と同じ処理"]
        L3["変える・加える処理"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

矢印は処理の順を表す。`unstored` と `dropped` では、出典、タブのタイトル、保存するファイルの名前を書き換えない。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト

新しく確かめること:

-   **動画のタイトル:** チャンネル名の検査と同じ表の値を、3 か所の検査に当てる。エラーに値が出ないことも確かめる。
-   **出典の行と作成情報の文:** タイトルとチャンネル名の有無、モデルのまとめ方、版の有無の組み合わせを、完成した文字列で確かめる。ASCII のすべての記号を含む値で、10 個の記号だけがエスケープされることも確かめる。
-   **無効化:** `[` が値にある場合と、コードが置く `[` だけがある場合とで、本文の URL の扱いが分かれること。`Tech&#64;here` が `Tech\&#64;here` になること。`Tech@here` の `@` の直前が変わらないこと。URL のパスの `/@` の扱いが値の種類ごとに違うこと。
-   **大きさ:** 8,000 字の日本語の本文を持つ記事が上限に収まること（AC-46）。
-   **拡張の形の検査:** 新しい欄の欠け、余分、型の違い、`models` の種類と欄の食い違いを拒否すること。
-   **状態:** 要件書 F-003 の表のすべての行、`dropped` への移り方、値が保たれること、2 組の操作の結果の行。
-   **コントラスト:** 新しい色の組を、`extension/test/style.test.ts` の今の表に足す（AC-48）。
-   **フォーカス:** 生成中から完了と失敗へ移っても、出典のリンクが同じ要素のままであること。

直す必要がある既存のテスト:

| テスト | 理由 |
|---|---|
| `internal/writer/output_test.go`、`steps_test.go`（293・561・598・625 行目） | 本文が出典のブロックを含まなくなる |
| `internal/writer/prompt_test.go`、`article_test.go` | 動画のタイトルの検査が加わる |
| `internal/pipeline/pipeline_test.go` の `TestCommonTypesFieldSets` | `writer.Article` の欄が増える |
| `internal/publisher` の `display_render_test.go`、`file_render_test.go`、`golden_test.go` と `testdata/golden` | 書式と関数が変わる。`TestEscapeLeadingMarkdown` と `TestRenderFileArticleChannelLine` は、確かめる関数と行がなくなるので消す。`TestNeutralizedDisplayMarkdownLinearTime` は `NeutralizeArticle` を測るように直して残し、名前を変えるなら、その名前を書いている `Makefile`・`internal/publisher/makefile_test.go`・`internal/transcript/makefile_test.go`・`CLAUDE.md` も変える |
| `internal/extjob` の `result_test.go`、`module_test.go`、`prepare_test.go`、`run_test.go`、`test_helpers.go` | 結果とリクエストの形が変わる。`TestResultWithinLimit` は 200 コードポイントを超える動画のタイトルを使う |
| `cmd/yt2column/output_layout_docs_test.go`、`run_test.go`（1531 行目）、`cmd/yt2column-extjob` のテスト | `cli.md` の例、`extjob.Run` の引数、リクエストの形が変わる |
| `extension/test/` の `wasmResult`、`jobRecord`、`jobMessages`、`jobCoordinator`、`viewerRunner`、`launch` と `helpers/record.ts` | 記事の欄とリクエストの形が変わる |
| `extension/test/` の `articleMarkdown`、`articleBody` と `helpers/articleDom.ts` | 記事のタイトルの見出しの規則がなくなり、節の見出しが `h2` になる |
| `extension/test/` の `renderViewer`、`renderJob`、`viewerApp`、`viewerTitle`、`style`、`catalog`、`popupHtml`、`metadataDocs` と `helpers/dom.ts` | 配置、タブのタイトル、文言が変わる |

テストを消すコミットは、CLAUDE.md の「Deleting a test is a claim that must be checked」に従う。

### 7.2. 統合テスト

-   開発用の fake で `Run` を通し、結果の JSON の欄と値を確かめる。
-   `cli.md` の `--out` の例が実際の出力と同じことを、今のガードテストで確かめる。

### 7.3. 手動の確認

開発用のビルドを使い、Chrome と Brave で次を確かめる。

-   保存したファイルを CommonMark の処理系で描画し、すべての ASCII の記号を含む値が元の文字のまま表示され、リンクが 2 つだけであること（AC-26）。
-   文節の境目での改行と、幅 320px で横にはみ出さないこと（AC-50）。
-   キーボードの操作、フォーカスの表示、操作の大きさ、明暗のテーマ（AC-47・AC-48）。
-   生成中から完了へ移るときのフォーカスと読み上げ（AC-17・AC-18）。
-   VoiceOver での #673 の手順。結果は #673 に記録する（AC-51）。

Mattermost の実機での確認は求めない（§1.2）。

### 7.4. セキュリティテスト

-   HTML、Markdown の記法、双方向の制御文字を含む値が、ビューアで文字のまま示されること。
-   `appVersion` に改行や記法を入れたリクエストが、LLM を呼ぶ前に失敗すること。

### 7.5. 受け入れ基準との対応

| AC | 設計の節 |
|---|---|
| AC-01〜AC-07 | §3.5、§3.7 |
| AC-08〜AC-13 | §3.3、§3.7 |
| AC-14〜AC-18 | §3.6、§3.7 |
| AC-19〜AC-22 | §3.6、§3.7、§6.2 |
| AC-23〜AC-33 | §3.2、§3.3、§3.5、§5.2、§7.3 |
| AC-34〜AC-36 | §3.7 |
| AC-37〜AC-39 | §3.1、§4 |
| AC-40〜AC-44 | §2.2、§8 |
| AC-45・AC-46 | §3.4、§3.7、§5.1、§7.1 |
| AC-47〜AC-51 | §3.7、§7.1、§7.3 |

## 8. 実装優先順位 (Implementation Priorities)

1.  **動画のタイトルの検査:** F-007 と、それを述べる文書。ほかの変更と独立している。
2.  **Markdown の形と結果の欄:** F-005、`appVersion`、拡張の結果の検査、本文の解釈。Go の結果と拡張の検査は、どちらも欄の食い違いを許さないので、同じ PR で変える。`body` が記事のタイトルを含まなくなるので、主見出しを記事のタイトルにする変更も同じ PR に入れる。あわせて、動画のタイトルが画面から消えないように、出典の表示（F-002）も入れる。
3.  **ビューアの残りの配置:** F-001、F-003、F-004、F-006。
4.  **プロンプトと残りの文書:** F-008。書式を述べる文書とガードテストのある例は、その書式を変える PR で直す。

PR の境界は実装計画書で決める。日本語のリテラルを加える PR は、その場所を [#726](https://github.com/isseis/yt2column/issues/726) に書き加える（要件書 §5）。

## 9. 将来の拡張性 (Future Extensibility)

-   **投稿日（[#879](https://github.com/isseis/yt2column/issues/879)）:** 画面の出典は `dl` なので、チャンネルの行に値を足せる。Markdown の出典の行は、`internal/publisher/provenance.go` だけを変えればよい。
-   **工程の追加:** `publisher.Models` と結果の JSON の `models` に欄を足す。結果の検査は閉じた集合なので、拡張も同じ PR で変える必要がある。

## 変更履歴

- 2026-12-26 承認（isseis、#1499）
