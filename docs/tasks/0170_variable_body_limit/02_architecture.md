# アーキテクチャ設計書：記事の本文の字数の上限を、動画の長さに応じて変える

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-22 |
| Review date | 2026-12-23 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下、要件書）の F-001〜F-006 を実現する設計を定める。writer が、字幕の字数から区分を 1 つ選び、生成のプロンプト・字数の調整・最終の字数の確認に同じ区分の値を渡す。本書が挙げるコードの行番号は、`origin/main` の `c9d1dbaa` で確かめたものである。

用語は要件書 §3.1 に従う。「区分」は、字幕の字数で決まる、記事の長さに関する値の組である。

### 1.1. 設計原則

-   **値の置き場所:** 区分の境目と値は、`internal/writer/length.go` の 1 つの表だけに置く。テンプレート・字数の調整・最終の字数の確認・警告は、選ばれた行の値を受け取るだけで、数字を持たない（要件書 AC-04）。
-   **選択は 1 回:** 1 回の `Write` で区分を選ぶのは 1 回だけで、その値を後の工程に引数で渡す。工程ごとに選び直さないので、プロンプトの指示とコードの確認が食い違わない。
-   **字幕は字数だけを見る:** 区分の選択に使うのは、字幕の字数だけである。内容では選ばない（要件書 §4.2）。
-   **区分の選択は入口に置かない:** CLI と拡張は、どちらも writer の `WriteWithProgress` を通る。区分の選択を writer の中に置くので、同じ字幕からは同じ区分が選ばれる（要件書 AC-03）。
-   **外に見える形は変えない:** 記事生成モジュールの結果、ジョブの記録、保存した出力の形は変えない。変わるのは、超過の警告が持つ上限の値だけである（要件書 §4.4）。

### 1.2. 設計の際に決めたこと（2026-12-22）

人と決めたこと:

-   **区分 2・3 を有効にする手順（H-04）:** 先の PR で、区分を選ぶ仕組みと、区分 1 だけの表を入れる。次の PR で、表に区分 2・3 の行を加え、評価の記録も入れる。残りの文書の更新は、その後の PR に分ける（2026-12-23 に、計画の際に人と決めて改めた。評価の承認と、多くの文書の確認を、1 つの PR で同時に行わずに済むようにするためである）。評価は、区分 2・3 の行を加える PR のブランチのビルドで行う。こうすると、評価の結果で値が変わっても、節の数が 3 通りか 4 通りの範囲なら、直す製品のコードは表の行だけで済み（§9）、有効・無効を切り替えるスイッチも残らない。ADR の判断: ADR にしない（このタスクの中で閉じる）。採らなかった案は次の 2 つである。
    -   **すべてを 1 つの PR に入れる案:** 差分が大きくなり、評価が終わるまで何もマージできない。
    -   **3 つの区分を先に入れ、スイッチで無効にする案:** 評価の後に消すコードと、その状態のテストが増える。
-   **開発用の fake の長い記事（H-05）:** `long` の下書きと、`overlong` の下書き・縮めた後の文章を、8,000 字より長くする。どの長さの字幕でも、字数の調整と超過の警告がシナリオのとおりに働き、シナリオだけで結果が決まるという [ADR-0045](../../dev/adr/0045-dev-fake-llm.md) の決定を保てるためである。採らなかった案は、記事を変えず、短い字幕で使うよう [development.md](../../dev/guides/development.md) に書く案である。この案では、ADR-0045 の決定に例外ができる。ADR の判断: ADR は変えない（ADR-0045 の決定を保つ）。

設計者が決めたこと（要件書とコードの制約から選択肢が 1 つに絞られるもの、またはこのタスクの中で閉じるもの）:

-   **値をテンプレートに渡す形（H-01）:** 桁区切りのある数は整形済みの文字列で、個数と答えの目安は整数で渡す。節の数ごとの目安は、同じ順に並んだ 3 つの列（Go のスライス）で渡し、テンプレートが `index` で取り出す（§3.2）。日本語の文はテンプレートに残す。ADR: なし。採らなかった案は次の 2 つである。
    -   **`if` で区分ごとの文を選ぶ案:** 区分によって変わる値がテンプレートに数字で残り、要件書 AC-04 に反する。
    -   **目安の文全体を Go で組み立てて渡す案:** Go に日本語の文字列リテラルが必要になり、[CLAUDE.md](../../../CLAUDE.md) の言語の規則に反する。
-   **生成のテンプレートだけの型（H-02）:** 素材の 4 つの値の型 `templateData` は変えず、それを埋め込んだ生成用の型を新しく設ける（§3.2）。参照できる値を組ごとの型で限る [ADR-0034](../../dev/adr/0034-template-allowlist.md) の決定に従う形であり、決定は変えない。ADR: なし。
-   **テンプレートの版:** 新しい生成のテンプレートを `v8` と呼ぶ。`v6`・`v7` は、0018 の評価で試した版の名前として使われている（`docs/tasks/0018_article_quality/generation/`）。`v8` は `prompts/` のファイルそのものを指し、コピーをタスクのディレクトリに置かない。`v5` までと違い、試した版を並べて比べるのではなく、文面は git の履歴に残るためである。段階 1 の後に生成のテンプレートを変えたときは、版を `v9` に進め、版を書いた文書も合わせて改める。この決まりは、段階 1 で `prompts/README.md` の版の説明に書く。版の定義は §3.3 の置き換えの表である。`prompts/README.md` の `v5` へのリンクは、この表へのリンクに替える。ADR: ADR-0004 の版の記述を、テンプレートを変える段階 1（§8.1）の PR で改める。
-   **区分の値の来歴:** 保存した出力には、区分の値を記録しない（§3.5）。採らなかった案は、区分の値をテンプレートの識別子の計算に含める案である。識別子が「テンプレートの内容のダイジェスト」（[security.md](../../dev/security.md) §6）でなくなり、同じテンプレートのファイルから複数の識別子ができる。区分の値を後から知る必要があるのは評価のときだけで、評価記録で足りる。ADR: なし（[ADR-0023](../../dev/adr/0023-artifact-resume.md) の保存の単位と識別子の決定は変えない）。
-   **評価記録の置き場所:** `docs/tasks/0170_variable_body_limit/04_evaluation.md` とする。`02`・`03` は設計書と実装計画書が使うためである。ADR: なし。

**実装の際に決めたこと（2026-12-23）:**

-   **出力の上限の条件を満たす値がないまま、区分 2・3 を有効にする:** 評価で条件 (a) と (b) を両方満たす値がなくなり、人が、上限を 40,000 のままにして区分の値を採ると決めた（要件書の AC-16）。ADR の判断: [ADR-0025](../../dev/adr/0025-claude-output-limit.md) を改める。

### 1.3. 設計への申し送りへの対応

[design_handoff.md](design_handoff.md) の各項目に、次のとおり対応する。

| 項目 | 対応 |
|---|---|
| H-01 区分の値をテンプレートに渡す形 | 整形済みの文字列と整数を渡し、文はテンプレートに残す（§1.2・§3.2） |
| H-02 検証・推敲のテンプレートで参照できる値 | 生成のテンプレートだけの型を設ける。`templateData` と `MaterialID` は変えない（§3.2） |
| H-03 区分 1 を前提にした文 | 区分によって変わる数を含む行を洗い出し、値の参照に置き換える（§3.3） |
| H-04 評価の前に既定にしない手順 | 仕組みを先の PR、区分 2・3 の行と評価の記録を次の PR に入れる（§1.2・§8） |
| H-05 定数を読むテストと開発用の部品 | テストは区分の表を読むように直す（§7.1）。fake の長い記事は 8,000 字より長くする（§3.6） |
| H-06 評価の時間とトークン数の測り方 | 工程を 1 つずつ実行する測り方で 4 本の記事を作り、評価と出力の上限の確認を兼ねる（§6.2） |

### 1.4. 概念モデル

矢印 A → B は、A の値が B に渡ることを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    TR[("字幕のテキスト")]
    TABLE[("区分の表")]
    PICK["区分の選択"]
    TIER[("選ばれた区分")]
    GEN["生成"]
    SHORT["字数の調整"]
    REVIEW["検証・推敲"]
    CHECK["最終の字数の確認"]
    WARN[("超過の警告")]

    TR -->|"字数だけ"| PICK
    TABLE --> PICK
    PICK --> TIER
    TIER -->|"下限・上限・節の数・目安"| GEN
    TIER -->|"上限・目標"| SHORT
    TIER -->|"上限"| CHECK
    GEN -->|"本文"| SHORT
    SHORT -->|"本文"| REVIEW
    REVIEW -->|"本文"| CHECK
    CHECK --> WARN

    class TR,WARN data
    class TABLE,TIER,PICK,GEN,SHORT,CHECK enhanced
    class REVIEW process

    subgraph Legend["Legend"]
        L1[("変えない値")]
        L2["変えない処理"]
        L3["新設または変更する処理"]
        L4[("新設する値")]
    end
    class L1 data
    class L2 process
    class L3,L4 enhanced
```

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

実線の矢印 A → B は、A が B を呼ぶことを表す。破線の矢印 A → B は、A の内容が B で使われるか、A が B を返すことを表す。変えるのは writer・テンプレート・fake の記事だけで、2 つの入口と、警告を運ぶ経路は変えない。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CLI["cmd/yt2column<br>(internal/pipeline を経て)"]
    EXT["internal/extjob<br>(記事生成モジュール)"]

    subgraph Writer["internal/writer"]
        WRITE["writer.go<br>WriteWithProgress"]
        LENGTH["length.go<br>区分の表と選択"]
        PROMPT["prompt.go<br>テンプレートに渡す型"]
        SHORTEN["shorten.go<br>runShorten"]
        REVIEW["review.go<br>runReview"]
    end

    TMPL[("prompts/system.tmpl<br>prompts/user.tmpl")]
    FAKE[("internal/llm/devfake/articles<br>(開発用)")]
    LLM["LLMClient"]
    ART[("writer.Article<br>LengthWarning")]

    CLI --> WRITE
    EXT --> WRITE
    WRITE -->|"区分の選択、最終の字数の確認"| LENGTH
    WRITE -->|"生成の値の組み立て"| PROMPT
    TMPL -.-> WRITE
    WRITE -->|"本文と区分"| SHORTEN
    WRITE -->|"本文と素材"| REVIEW
    WRITE --> LLM
    SHORTEN --> LLM
    REVIEW --> LLM
    FAKE -.->|"開発用のビルドの応答"| LLM
    WRITE -.->|"戻り値"| ART

    class CLI,EXT,REVIEW,LLM process
    class ART data
    class WRITE,LENGTH,PROMPT,SHORTEN,TMPL,FAKE enhanced

    subgraph Legend["Legend"]
        L1[("変えないデータ")]
        L2["変えない部品"]
        L3["変える部品"]
        L4[("変えるファイル")]
    end
    class L1 data
    class L2 process
    class L3,L4 enhanced
```

### 2.2. データの流れ

`WriteWithProgress` は、字幕の検査と `newTemplateData` の後に区分を 1 回選ぶ（今の `internal/writer/writer.go:400-405` の位置）。再開した実行も同じ入口を通り、字幕を必ず受け取るので、`--after` の値によらず区分が決まる（要件書 AC-12）。

実線の矢印は呼び出しまたは内部の処理、破線の矢印は戻り値を表す。

```mermaid
sequenceDiagram
    participant E as 入口（CLI・記事生成モジュール）
    participant W as WriteWithProgress
    participant L as length.go
    participant G as 生成の LLMClient
    participant R as 検証・推敲の LLMClient

    E->>W: Transcript
    W->>W: 字幕を検査し、素材の 4 つの値を作る
    W->>L: 字幕のテキスト
    L-->>W: 選ばれた区分
    opt 保存した出力から再開する
        W->>W: 保存した出力を読む
    end
    opt 生成が走る
        W->>G: 区分の値を入れた生成のプロンプト
        G-->>W: 記事
    end
    opt 字数の調整が走り、本文が区分の上限を超える
        W->>G: 区分の目標と上限を入れたプロンプト
        G-->>W: 縮めた記事
    end
    opt 検証・推敲が走る
        W->>R: 素材と記事
        R-->>W: 直す箇所の一覧
    end
    W->>L: 最終の本文と区分の上限
    L-->>W: LengthWarning（上限以下ならゼロ値）
    W-->>E: Article
```

## 3. コンポーネント設計 (Component Design)

### 3.1. 区分の表と選択（F-001、AC-01〜AC-04）

`internal/writer/length.go` の定数 `maxBodyChars`・`targetBodyChars`（9 行目・14 行目）を、区分の表に置き換える。型と選択の関数は公開しない。

```go
// lengthTier is one row of the tier table: every length value that depends on
// how long the transcript is.
type lengthTier struct {
	minTranscriptChars int // the smallest transcript that gets this tier
	minBodyChars       int
	maxBodyChars       int
	targetBodyChars    int
	sections           []sectionGuide // one per allowed section count, ascending
	maxAnswerChars     int            // one answer of an interview article
}

// sectionGuide is the length guide of each section for one section count.
type sectionGuide struct {
	count    int
	minChars int
	maxChars int
}

// transcriptChars returns the number of characters of a transcript text that
// are not white space.
func transcriptChars(transcriptText string) int

// lengthTierFor returns the tier of a transcript text. It reads only the
// number of characters that are not white space.
func lengthTierFor(transcriptText string) lengthTier

// finalLengthWarning is the only creator of a non-zero LengthWarning.
func finalLengthWarning(body string, limit int) LengthWarning
```

-   **字幕の字数:** `templateData.Transcript`（各区間のテキストを改行でつないだもの。`internal/writer/prompt.go:89-100`）から、`unicode.IsSpace` が真になる文字を除いたコードポイントの数とする。`unicode.IsSpace` が Unicode の White_Space の性質と一致することは、Go の今のツールチェーンで全コードポイントについて照合して確かめた。区間をつなぐ改行は空白として除かれるので、区間の区切り方は字数に影響しない（AC-02）。
-   **どの字数にも 1 つの区分:** 各行は、その区分になる最小の字数だけを持つ（0・14,001・20,001）。先頭の行が 0 で、昇順に並んでいれば、どの字数もちょうど 1 つの行に当たる。区分を加えるときも、ほかの行を変えずに済む。
-   **節と主な論点の数:** 専用の欄を置かず、`sections` の最初と最後の `count` から求める。同じ値を 2 か所に書かないためである。
-   **表の正しさ:** 値は利用者が変えられないので、実行時の検査は置かない。次の性質を、本番の表に対するテストで確かめる。
    -   最小の字数が 0 から始まる昇順で、`count` が 1 つずつ増える。
    -   目標が上限より小さく、下限の目安が上限より小さい。
    -   `sections` が 3 行か 4 行である。既定のテンプレートが目安を書けるのは、この 2 通りだけである（§3.3）。
    -   どの節の数でも、リード文の上限 400 字とすべての節の目安の最大値の合計が、本文の上限を超えない。
-   **表の書き方:** 値は整数のリテラルで書く。`prompts/README.md` と照合するテストは、`internal/pipeline` から writer のソースを構文解析して読むためである（§7.1）。
-   **「Declare, don't infer」の例外:** この変更で、文字列の内容から振る舞いを選ぶことになるのは `lengthTierFor` だけである。例外の範囲・理由・境界を `CLAUDE.md` に書く（AC-22）。

### 3.2. テンプレートに渡す型（F-002、H-01・H-02）

生成のテンプレートの型を、`templateData` から次の `generationTemplateData` に変える。

```go
// generationTemplateData is the only value passed to a generation template:
// the material and the length values of the chosen tier.
type generationTemplateData struct {
	templateData // Title, ChannelName, Description, Transcript

	MinBodyCharsText    string   // with a thousands separator, such as "2,500"
	MaxBodyCharsText    string   // with a thousands separator
	MinSections         int
	MaxSections         int
	TooManySections     int      // MaxSections + 1
	SectionCounts       []int    // the allowed section counts, ascending
	SectionMinCharsText []string // parallel to SectionCounts
	SectionMaxCharsText []string // parallel to SectionCounts
	MaxAnswerChars      int
}

// newGenerationTemplateData is the only builder of generationTemplateData.
func newGenerationTemplateData(material templateData, tier lengthTier) generationTemplateData
```

-   **組み立て:** 桁区切りを入れること、3 つの列の長さをそろえること、`TooManySections` を求めることは、`newGenerationTemplateData` だけが受け持つ。検証・推敲には、今と同じく素材の `templateData` をそのまま渡す。
-   **名前の `Text`:** 桁区切りのある整形済みの文字列であることを表す。字数の調整の型は、桁区切りのない整数の `MaxBodyChars` を持つ（`internal/writer/prompt.go:29-35`）。同じ名前で形が違うことを避ける。
-   **列を 3 つに分ける理由:** テンプレートの検査は、参照した値のさらに先のフィールドを拒否する（`internal/writer/template.go` の `checkField` と `NodeChain`）。構造体の列では中の値を取り出せない。`index` と `len` は今の許可リストにあるので、使える構文と関数は増やさない。
-   **`TooManySections`:** 「6 個以上にしない」の 6 を表す。テンプレートでは足し算ができないので、値として渡す。
-   **変えない型:** `templateData`・`reviewTemplateData`・`shortenTemplateData` の欄は変えない。検証・推敲のテンプレートからは区分の値を参照できず、`MaterialID`（`internal/writer/artifact.go:148-151`）の値も変わらない。字数の調整の `TargetBodyChars`・`MaxBodyChars` には、選ばれた区分の値を入れる。
-   **上書きのテンプレート:** 今の 4 つの値はそのまま参照できるので、区分の値を参照しない上書きのテンプレートは今と同じく受け付けられる。字数の調整と最終の字数の確認は、テンプレートによらず区分の値を使う（AC-08）。`v5` をコピーした上書きのテンプレートは、長い字幕でも 4,000 字と指示し続ける。このことを `prompts/README.md` に書く。

### 3.3. 既定のテンプレート（F-002、AC-05〜AC-07、H-03）

区分によって変わる数を含む行は次のとおりである。数だけを値の参照に置き換え、文は変えない。

| 場所 | 今の数 | 置き換える値 |
|---|---|---|
| `prompts/system.tmpl:48` | 主な論点 3〜5 個 | `MinSections`・`MaxSections` |
| `prompts/system.tmpl:60` | 節 3 個以上 5 個以下、6 個以上にしない | `MinSections`・`MaxSections`・`TooManySections` |
| `prompts/system.tmpl:73` | 本文 2,500〜4,000 字、節の数ごとの目安 | `MinBodyCharsText`・`MaxBodyCharsText` と、`SectionCounts` ほか 2 つの列 |
| `prompts/system.tmpl:74`・`:76` | 4,000 字 | `MaxBodyCharsText` |
| `prompts/system.tmpl:75` | 2,500 字 | `MinBodyCharsText` |
| `prompts/system.tmpl:98` | 答え 300 字程度 | `MaxAnswerChars` |
| `prompts/user.tmpl:23` | 節 3〜5 個 | `MinSections`・`MaxSections` |
| `prompts/user.tmpl:24` | 本文 2,500〜4,000 字、4,000 字 | `MinBodyCharsText`・`MaxBodyCharsText` |

-   **数字のまま残すもの:** タイトルの 40 字、リード文の 200〜400 字、1 節の質問 2 つは、どの区分でも同じなので残す。
-   **目安の行の数:** 節の数は、区分 1・2 が 3 通り、区分 3 が 4 通りである。4 つ目の目安は、`SectionCounts` の長さを見る `if` の中に置く。区分の表に目安を増やしたのに、テンプレートに反映し忘れることは、すべての区分の目安がプロンプトに現れることを確かめるテストで見つける（§7.1）。
-   **答えの目安と節の目安の優先:** 1 節に 2 つの答えを目安いっぱいに書くと、節の目安の上限を超える組がある。区分 2 の 6 節（1,000 字と 900 字）と、区分 3 の 7 節・8 節（1,200 字と、1,050 字・950 字）である。節の目安を優先することは、今の「1 つの節を書き終えたら、その節が目安の上限を超えていないかを見直し、超えていれば細部を削ってください」（`prompts/system.tmpl:74`）で伝わるので、文を足さない。足りないかどうかは、区分 3 のインタビューの動画の評価で確かめる。7 節か 8 節の記事が 1 本も出なければ、確かめられなかったことを評価記録に書く。文を足すときは、区分 1 のプロンプトが変わらないよう、`if` の中に置く。
-   **水増しの禁止:** 下限を下回ってよいことと、水増しをしないことの指示（`prompts/system.tmpl:75`、`prompts/user.tmpl:24`）は、どの区分でも同じ文で残る（AC-07）。
-   **ほかの既定のテンプレート:** 字数の調整のテンプレートは、すでに値を参照しており変えない。検証・推敲のテンプレートは、本文の長さの数を含まないので変えない。

### 3.4. 字数の調整・最終の字数の確認・超過の警告（F-003、AC-09〜AC-12）

| 箇所 | 今 | 変更後 |
|---|---|---|
| 字数の調整を走らせる条件（`internal/writer/writer.go:430`） | 本文の字数が `maxBodyChars` を超える | 本文の字数が区分の上限を超える |
| 字数の調整の値（`internal/writer/shorten.go:21-22`） | 定数 2 つ | 区分の目標と上限 |
| 最終の字数の確認（`internal/writer/length.go:47-53`） | `maxBodyChars` と比べる | 引数で受け取る区分の上限と比べる |

`LengthWarning` の型は変えない。ゼロ値でない `LengthWarning` を作るのが最終の字数の確認だけである点も変えない。記事生成モジュールは警告が持つ上限をそのまま結果に入れ（`internal/extjob/run.go:247`）、拡張は受け取った値を表示する。拡張の製品のコードには 4,000 の定数がない（`extension/src/` を検索して確かめた）。そのため、CLI の警告の行もビューアの警告も、コードを変えずに区分の上限を示す（AC-11）。

### 3.5. 副作用と既存のフラグ

外に出る副作用（ファイルの書き込み、LLM の呼び出し）を選ぶフラグは、増やさず、意味も変えない。

-   **`--no-shorten`:** 字数の調整の呼び出しを省く。最終の字数の確認は、区分の上限で行う。
-   **`--after`:** 飛ばした工程の LLM を呼ばない。区分は、その実行の字幕と、実行している CLI の表から選ぶ。

保存した出力の形は変えない（要件書 §4.4 の「中間生成物」）ので、区分は保存した出力に書かない。その代わり、次の点を受け入れる。今は、長さの指示を変えるとテンプレートの識別子が変わる。変更後は、表の値だけを変えてもテンプレートの識別子が変わらないので、保存した出力からは、どの表の値で書いた記事かが分からない。表の値が違う CLI で保存した出力から再開すると、前の値で書いた本文に、今の値の上限を適用する。この振る舞いを `cli.md` に書く。評価では、表の値とビルドのコミットを評価記録に書いて補う（§6.2）。

### 3.6. 開発用の fake の記事（H-05）

`internal/llm/devfake/articles/` の 3 つの文章を延ばす。どれも架空の内容とし、実在の動画・人・組織を書かない今の決まりに従う。

| ファイル | 今の長さ | 変更後の本文の字数 |
|---|---|---|
| `long_draft.md` | 4,000 字を少し超える | 8,000 字を超える |
| `overlong_draft.md` | 同上 | 8,000 字を超え、縮めた後より長い |
| `overlong_shortened.md` | 同上 | 8,000 字を超える |

`long_shortened.md`・`standard.md`・`elements.md` は、どの区分の上限も下回るので変えない。今後、最も大きい区分の上限を上げるときは、この 3 つの文章も延ばす。`devfake` が依存してよいのは `internal/llm` と標準ライブラリだけで（`internal/llm/devfake/scenario.go:5-6`）、writer を使えない。そのため、字幕の長さによらずシナリオどおりになることは、writer を使う外部テストで確かめる（§7.1）。

### 3.7. コンポーネントの責務

「段階」は §8 の段階を表す。

| ファイル | 変更 | 段階 |
|---|---|---|
| `internal/writer/length.go` | 区分の型・表・選択を加える。最終の字数の確認が上限を引数で受け取る。段階 2 で区分 2・3 の行を加える | 1・2 |
| `internal/writer/prompt.go` | `generationTemplateData` と `newGenerationTemplateData` を加える。`templateData` と `shortenTemplateData` のコメントを実態に合わせる | 1 |
| `internal/writer/writer.go` | 区分を 1 回選び、生成・字数の調整・最終の字数の確認に渡す。生成のテンプレートの型を変える | 1 |
| `internal/writer/shorten.go` | 区分の目標と上限を受け取る | 1 |
| `internal/writer/template.go` | `allowedFuncs` のコメントを、`index` が列の要素も返すことに合わせる | 1 |
| `prompts/system.tmpl`・`prompts/user.tmpl` | 数を値の参照に置き換える（`v8`） | 1 |
| `internal/llm/devfake/articles/*.md` | 3 つの文章を延ばす | 1 |
| `internal/llm/devfake/articles.go`・`client.go`・`scenario.go` | 「body limit」を超えるというコメントを、どの区分の上限も超えることに合わせる | 1 |
| `prompts/README.md` | 段階 1 で、生成のテンプレートで参照できる値、テンプレートの版、区分 1 だけの表。段階 2 で、表に区分 2・3 の行 | 1・2 |
| `CLAUDE.md` | 段階 1 で「Declare, don't infer」の例外。段階 2 で、境界に区分が 3 つであることを加える | 1・2 |
| `docs/dev/production_profile.md`・`docs/dev/adr/0004-production-profile.md` のテンプレートの版 | `v5` を `v8` に改める | 1 |
| `docs/tasks/0170_variable_body_limit/04_evaluation.md` | 評価の記録（新設） | 2 |
| 要件書 F-004・F-006 の文書（上の行の版の記述を除く）と、`docs/dev/guides/claude_output_limit.md` | §3.8 のとおり | 2 |
| `internal/llm/claude/request.go`・`internal/llm/provider/provider_test.go` | 評価の結果によって、出力の上限か、テストの測定値を改める（AC-16） | 2 |

変更が必要な既存のテストは §7.1 に挙げる。

### 3.8. 文書（F-004・F-006、AC-13・AC-18〜AC-23）

-   **区分の表の置き場所:** すべての値を持つ表は、`prompts/README.md` の新しい節「字数の区分」に置く。テンプレートで参照できる値の仕様の文書であり、コードと照合するテスト（`TestPromptsREADMEMatchesContract`）がすでにあるためである。ほかの文書は、上限の 3 つの値など、読者に必要な値だけを書き、表にリンクする。

| 文書 | 変更 | 要件書の AC |
|---|---|---|
| `docs/dev/production_profile.md` | パイプライン、テンプレートの版 `v8`、品質の目標の基準、区分 2・3 の評価の結果と本数、製品の制約の 5（上限）と「費用」、評価していない字幕の制約。出力の上限を変えるときは、本番の上限の値も改める | AC-13・AC-16・AC-18・AC-20・AC-21 |
| `docs/dev/project_overview.md` | パイプラインの上限と目標、動画の長さの想定 | AC-18 |
| `docs/dev/guides/generation.md` | 上限と目標、OpenAI で打ち切られうること | AC-18・AC-23 |
| `docs/dev/guides/cli.md` | 上限、表の値が違う CLI の出力から再開したときの振る舞い（§3.5） | AC-18 |
| `docs/dev/guides/development.md` | 上限 | AC-18 |
| `docs/dev/guides/openai_output_limit.md` | 「測り直すとき」に区分の表の変更を加える。OpenAI で打ち切られうることと、測り直しの issue へのリンク | AC-23 |
| `docs/dev/guides/claude_output_limit.md` | 「測り直すとき」に区分の表の変更を加える。「更新するもの」の根拠の記録に、評価記録も置き場所として加える（今回の根拠は `04_evaluation.md` に置く）。「現在の記録」は、根拠の測定が替わったときに改める | AC-16 |
| `docs/translation_glossary.md` | 「超過の警告」の行を改め、「字幕の字数」「字数の区分」の行を加える | AC-18 |
| `INSTALL.md` | 上限が 4,000・6,000・8,000 文字のどれかになること、費用の目安 | AC-19・AC-20 |
| `README.md`・`README.en.md`・`docs/store/chrome_web_store.md` | 費用の目安が実態と合わなくなるときだけ直す | AC-20 |
| ADR-0002・ADR-0004 | 「食い違い」の記述を除く | AC-18 |
| ADR-0025 | 出力の上限を変えるときと、条件を満たす値がないときに、値と根拠を改める | AC-16 |

2 つの出力の上限のガイドは、今はテンプレートの変更を測り直しのきっかけに挙げている。変更後は、長さの指示がテンプレートの外の表にあるので、表の変更もきっかけに加えないと、測り直しが漏れる。段階 1 でもテンプレートのファイルは変わるが、展開した後のプロンプトは変更前と同じなので（AC-05）、測り直さない。

## 4. エラーハンドリング設計 (Error Handling Design)

新しいエラーの型も、新しい失敗の経路も加えない。

-   **区分の選択:** 失敗しない。空の字幕は、選択より前の `validateTranscript`（`internal/writer/prompt.go:50-84`）が今と同じく拒否する。
-   **字数の超過:** 今と同じく失敗ではなく、超過の警告になる（[ADR-0002](../../dev/adr/0002-post-generation-steps.md)）。
-   **上書きのテンプレート:** 範囲の外の `index`（区分 1 で `{{index .SectionCounts 3}}` など）は、構築時の検査を通り、展開時に `ErrInvalidTemplate` で失敗する。`{{index .Title 100}}` と同じ扱いである。区分によって列の長さが変わることを `prompts/README.md` に書く。
-   **打ち切りと時間切れ:** 今と同じく失敗し、記事は出ない。拡張の案内（やり直すこと）も変えない。区分 2・3 の値は、出力の上限が条件 (a)・(b)（§6.2）を満たすことを確かめてから有効にするためである（満たす値がなかったときの扱いは、1.2 の「実装の際に決めたこと」）。評価で打ち切りか時間切れが起きたときは、案内を変えるかどうかも含めて、人に判断を求める（§6.2）。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 脅威モデル

矢印は、信頼できない字幕が影響を与える先を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    ATT["字幕に細工をする者"]
    TR[("字幕のテキスト")]
    PICK["区分の選択"]
    TIER[("コードの表の 1 行")]
    PROMPT["プロンプトの展開"]
    COST["LLM の呼び出し"]

    ATT -->|"文字を水増しする"| TR
    TR -->|"字数だけ"| PICK
    PICK -->|"最大でも区分 3"| TIER
    TIER -->|"コードが決めた数"| PROMPT
    TR -->|"素材として埋め込む（今と同じ）"| PROMPT
    PROMPT --> COST

    class ATT problem
    class TR data
    class PICK,TIER enhanced
    class PROMPT,COST process

    subgraph Legend["Legend"]
        L1["脅威の主体"]
        L2[("信頼できないデータ")]
        L3["新設する部品"]
        L5[("新設する値")]
        L4["既存の部品"]
    end
    class L1 problem
    class L2 data
    class L3,L5 enhanced
    class L4 process
```

| 脅威 | 対応 |
|---|---|
| 目に見えない文字などで字数を水増しし、長い記事を書かせて費用を増やす | 選ばれるのは区分 3 までで、上限は 8,000 字を超えない。1 回の出力は、今と同じく出力トークンの上限で止まる。残る影響は、区分 3 の記事 1 本分の費用であり、受け入れる |
| 字幕の内容で、区分の値として任意の文をプロンプトに入れる | 区分の値は、コードの表の数だけから作る。字幕からは字数しか使わない |
| 上書きのテンプレートで、参照できない値を取り出す | 組ごとの型による検査は変えない。加わる値は、秘密ではない数だけである |

### 5.2. そのほか

-   **送るデータ:** LLM に送るデータの種類は増えない（[security.md](../../dev/security.md) §4）。
-   **大きさの上限:** 記事 1 本の結果の上限は 256 KiB である（`internal/extjob/run.go:20`）。結果は記事を 2 回（表示用と保存用）含むので、8,000 字の日本語の本文なら UTF-8 で合わせて約 48 KB になる。本文が上限を超えた記事も警告を付けて出るが、余裕は十分にあるので、上限は変えない。
-   **時間の上限:** LLM の呼び出しは最大 3 回で、1 回の期限は 15 分である。拡張では、この期限は応答のヘッダが届くまでに限られ、応答の本文の途中で止まった呼び出しは、実行の全体の期限 50 分（`extension/src/viewerRunner.ts:45`）で止まる（[security.md](../../dev/security.md) §8.1）。どちらの期限も変えない。
-   **評価の素材:** 字幕と記事の全文は、リポジトリの外に置く（要件書 §4.2）。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. 区分の適用

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    A["字幕の検査"] --> B["区分を選ぶ"]
    B --> C{"生成から始めるか"}
    C -->|"はい"| D["区分の値で生成する"]
    C -->|"いいえ"| E["保存した出力を読む"]
    D --> F{"字数の調整を行う実行で、<br>本文が区分の上限を超えるか"}
    E --> F
    F -->|"はい"| G["区分の目標へ縮める"]
    F -->|"いいえ"| H["検証・推敲<br>（行う実行だけ）"]
    G --> H
    H --> I{"最終の本文が<br>区分の上限を超えるか"}
    I -->|"はい"| J["警告を付けて記事を返す"]
    I -->|"いいえ"| K["警告なしで記事を返す"]

    class A,E,H,K process
    class B,D,F,G,I,J enhanced

    subgraph Legend["Legend"]
        L1["変えない処理"]
        L2["区分の値を使う処理"]
    end
    class L1 process
    class L2 enhanced
```

矢印は処理の順を表す。

### 6.2. 評価と、出力の上限の確認（F-005、AC-14〜AC-17、H-06）

評価は、[claude_output_limit.md](../../dev/guides/claude_output_limit.md) の「測り方」に従い、工程を 1 つずつ実行する。1 回の生成で、記事の採点と、出力の大きさ・速さの測定を兼ねる。使うのは今の CLI のフラグだけで、評価のためのコードを製品に足さない。

1.  **ビルド:** 区分 2・3 の行を加えたコミットから、`make build` で CLI を作る。評価記録に、そのコミットの ID と区分の表の値を書く。次の手順の字幕の取得と字数の確認も、このコミットのコードで行う。
2.  **準備:** 人が区分 3 の動画を選び、期待する形式と主な論点を 2 本とも確定する。字幕の取得は、人の承認を得てから行う。CLI には字幕だけを取得するフラグがないので、手順 1 の CLI を、`--artifacts` に空のディレクトリ、`--out` にまだないパス（どちらもリポジトリとキャッシュの外）を渡し、`--after generation --no-shorten --no-review --keep-cache` で実行する。`--no-shorten` と `--no-review` を付けると、LLM のクライアントが作られないので、ディレクトリに保存した出力が残っていても課金は起きない（`cmd/yt2column/run.go:517-534`）。この実行は、字幕を取得した後、LLM を呼ぶ前に、保存した出力がないという失敗で止まり、キャッシュが残る（`internal/pipeline/pipeline.go:100-108`、`internal/writer/writer.go:404-411`、`internal/job/job.go:142-143`）。`--keep-cache` は、保存した出力が残っていて実行が成功したときにも、キャッシュを残すために付ける。手順 1 のコミットの `transcriptChars` と `lengthTierFor` に、取得した字幕を CLI と同じ読み方で渡し、字幕の字数と、見込みの区分が選ばれることを、課金の前に確かめる。別の手段で数えると、CLI が実際に選ぶ区分とずれうるためである。そのための一時的なコードの形は実装計画書で決める。動画の URL・長さ・字幕の字数・区分と、確定した期待する形式・主な論点は、生成の前に評価記録へ書いてコミットする（AC-14）。
3.  **承認:** 呼び出しの回数の見込みと費用の上限（USD）を示して、人の承認を得る。費用が上限に達したら止め、改めて尋ねる。
4.  **実行:** 2 本の動画を 2 回ずつ、1 つずつ順に実行する。環境変数は、本番の構成のほかには、字幕を用意したキャッシュの場所（`YT2COLUMN_CACHE_DIR`）と、必ず失敗する `yt-dlp` のパス（`YT2COLUMN_YTDLP_PATH=/usr/bin/false`）だけとし、どの実行にも `--keep-cache` を付ける。`--artifacts` には記事 1 本ごとに新しいディレクトリを、`--out` には CLI の呼び出しごとに新しいパスを渡す。どちらもリポジトリとキャッシュの外に置く。
5.  **記録:** 工程ごとの出力のトークン数・実時間・推定コストと、生成の直後と最終の本文の字数、警告の有無を書く（AC-15）。本文の字数は、工程ごとの `--out` の記事を `docs/tasks/0008_column_prompt/check_article.py` で数える。
6.  **採点:** 0008 の F-006 の観点を、要件書 F-004 のとおり読み替えて判定する。`check_article.py` の本文の長さと節の数の合否は、区分 1 の値で固定されているので使わず、数だけを読んで、区分の基準と比べる。
7.  **判定:** 出力の上限の条件 (a)・(b) を、既存の測定と合わせて確かめる（AC-16）。
8.  **承認:** 人が評価の記録を承認してから、区分 2・3 の行を加える PR をマージする（AC-17）。

-   **失敗した実行:** トークン数・費用とともに、すべて記録する。やり直しは、人の承認を得て、失敗した工程だけを行う。生成の失敗は生成からやり直し、それより後の工程の失敗は `--after` で再開する。打ち切りと時間切れは、やり直しが成功しても、AC-17 の判断の材料として人に示す。
-   **評価の後の変更:** 承認の前に、評価したコミットと PR の先頭の間で、評価に使った CLI を作るパッケージの差分を確かめる。対象は、`go list -deps ./cmd/yt2column` が挙げるパッケージのうち、このリポジトリのものすべてである。プロンプトと LLM の呼び出しだけでなく、字幕の取得と解析や、CLI のフラグと設定の扱いが変わっても、評価したものと違う記事になりうるためである。記事の生成に影響する変更があれば、評価をやり直すか、そのまま採るかを、人に確かめる。
-   **区分 2 だけを採る場合:** 20,001 字以上の字幕をどの値で扱うかは、要件書に定めがなく、評価もしていない。表に区分 2 の行だけを加えると、これらの字幕に、評価していない 6,000 字の上限が適用される。そのため、この場合は要件書（F-001 ほか）を改訂して再承認を受け、必要な評価を加えてから有効にする。
-   **どちらも採らない場合:** 段階 1 の仕組みは、区分 1 だけの表のまま残る。要件書・ADR-0002・ADR-0004 は、AC-17 のとおり合わせて改める。

**出力の上限の見込み。** 今の上限は 40,000 トークンである（`internal/llm/claude/request.go:31`）。根拠の測定（[0041 設計書](../0041_claude_effort_max_tokens/02_architecture.md) §1.4）は、最大の出力が 15,884 トークン、最も遅い速さが 1,364 トークンあたり 14.374 秒である。この速さは約 94.9 トークン/秒である。ここから、次のことが言える。

-   **条件 (a):** 評価での最大の出力が 20,000 トークンを超えると、40,000 は 2 倍以上という条件を満たさない。
-   **条件 (b):** 最も遅い速さが約 88.9 トークン/秒を下回ると、40,000 トークンの出力は期限の半分（7.5 分）に収まらない。今の測定との差は約 6% しかない。今の最も遅い測定は出力の短い呼び出しなので、評価でも、長い記事ではなく短い出力の呼び出しがこの値を決めることがありうる。そのときは、どの工程の測定かを添えて人に示す。
-   **両方を満たす値がない場合:** 今の最も遅い速さのままなら、最大の出力が約 21,351 トークンを超えると、(a) と (b) を両方満たす値がなくなる。このときは無理に値を選ばず、AC-17 のとおり人に判断を求める。ストリーミングや期限の変更は、同じガイドの「判定の仕方」のとおり別のタスクにする。

区分 3 の本文は今の 2 倍の長さになりうるので、両方を満たす値がなくなることは起こりうる。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

「段階」は §8.1 の段階を表す。区分 2・3 の値を使うテストは、表に行を加える段階 2 で加える。

| 対象 | 確かめること | AC | 段階 |
|---|---|---|---|
| 区分の選択 | 空白・改行・全角の空白を足しても、`transcriptChars` の値が変わらないこと | AC-02 | 1 |
| 区分の選択 | 14,000・14,001・20,000・20,001 字で選ばれる区分。境目の字数に空白を足しても変わらないこと | AC-01・AC-02 | 2 |
| 区分の表 | §3.1 の「表の正しさ」の性質 | AC-04 | 1 |
| 生成のプロンプト | system と user のそれぞれに、その区分の値を入れた指示の語句（「1 つの答えは 600 字程度」など）がすべて現れ、ほかの区分の語句が現れないこと。数だけで比べると、`500` が `1,500` に当たるような取り違えが起きる。期待する語句は日本語なので、Go のリテラルにせず、`internal/writer/testdata/` に置く | AC-06 | 1・2 |
| 生成のプロンプト | どの区分でも、下限を下回ってよいことと、水増しをしないことの指示が残ること | AC-07 | 2 |
| テンプレートの型 | 検証・推敲と字数の調整のテンプレートから、区分の値の参照が拒否されること。4 つの値だけの上書きのテンプレートが受け付けられること | AC-08 | 1 |
| 上書きのテンプレート | 区分 2・3 の字幕で、字数の調整と最終の字数の確認が区分の値を使うこと | AC-08 | 2 |
| 字数の調整と最終の確認 | 区分ごとに、字数の調整は、生成した本文が上限ちょうどでは走らず、1 字超えると走ること。警告は、最終の本文が上限以下なら、字数の調整で縮んだ場合も含めて付かず、1 字でも超えれば付くこと。字数の調整のプロンプトに区分の目標と上限が入ること | AC-09・AC-10 | 1・2 |
| `--no-shorten` と再開 | 区分 2・3 の字幕で、省いた工程によらず、区分の上限で警告が付くこと | AC-12 | 2 |
| fake の記事 | どの区分の字幕でも、記事の種類ごとに、字数の調整と警告の有無が同じになること | H-05 | 1・2 |

変更が必要な既存のテストは次のとおりである。どれも消さない。

| テスト | 変更 |
|---|---|
| `internal/writer/length_test.go`、`steps_test.go`、`progress_test.go`、`usage_test.go`、`writer_test.go`、`template_test.go` と、補助の `test_helpers.go` | 定数 `maxBodyChars`・`targetBodyChars` の参照を、区分の値に替える。`template_test.go` の生成のテンプレートの検査（402・447・448・546 行目）は、型を `generationTemplateData` に替える。`steps_test.go` の `requireLengthWarning` は、上限を引数で受け取るようにする |
| `internal/pipeline/pipeline_test.go` の `TestPromptsREADMEMatchesContract` | 生成の型を `generationTemplateData` にする。2 つの定数の代わりに、区分の表を読み、`prompts/README.md` の「字数の区分」の表と照合する |
| `internal/llm/devfake/articles_test.go` の `TestOverlongTexts`・`TestArticlesPassWriter` | `TestOverlongTexts` の 4,000 の固定の値をやめ、writer を通した結果で、どの区分の上限も超えることを確かめる。`TestArticlesPassWriter` に、長い字幕の場合を加える |

`cmd/yt2column/run_test.go`・`cost_test.go`・`token_test.go` と `internal/extjob/result_test.go` は、短い字幕を使うので区分 1 になり、4,000 字の警告を確かめる今の内容のまま変えない。

### 7.2. 変更の前後の比較

区分 1 のプロンプトが変更前と 1 バイトも違わないこと（AC-05）は、変更についての性質なので、恒久的なテストにしない。恒久的なテストにすると、以後はテンプレートを変えるたびにテストが失敗する。変更前のテンプレートと、変更後のテンプレートに同じ素材を与えて、展開した結果を比べる。比べるのは、段階 1 と、段階 2 の区分 2・3 の行を加える PR で、それぞれ 1 回である。比べた後に、同じ PR で記事の生成に関わるコードかテンプレートが変わったときは、マージの前にもう一度比べる。変更前の `prompts/system.tmpl`・`user.tmpl` は、`docs/tasks/0008_column_prompt/v5/` のファイルと同じ内容である（`diff` で確かめた）。比べる手段の形は実装計画書で決める。

### 7.3. 統合テスト

-   **2 つの入口:** 同じ長い字幕を、CLI の経路と `internal/extjob` の `Run` に fake の LLM で通し、どちらの警告も、本文の字数と、その字幕の区分の上限（区分 2 なら 6,000、区分 3 なら 8,000）を示すことを確かめる（AC-03・AC-11）。上限が同じことだけを比べると、両方が区分 1 の上限のままでも通ってしまう。区分 2・3 の値を使うので、段階 2 で加える。
-   **WASM:** `make wasm-check` で、記事生成モジュールのビルドを確かめる。
-   **実 API:** 自動のテストでは呼ばない。区分 2・3 の記事の質は §6.2 の評価で確かめる。

### 7.4. セキュリティのテスト

-   20,001 字を大きく超える字幕でも、区分 3 の上限が使われること。
-   字幕にテンプレートの構文や区分の値に似た文字列があっても、選ばれる区分と区分の値が、字数だけで決まること。

### 7.5. 文書

`prompts/README.md` の表は、§7.1 のテストでコードと照合する。同じ値を、ほかの文書でもテストすることはしない。文の内容は PR のレビューで読む（[ADR-0016](../../dev/adr/0016-document-test-policy.md)）。

## 8. 実装の優先順位 (Implementation Priorities)

### 8.1. 段階

| 段階 | 内容 | マージした後の `main` の振る舞い |
|---|---|---|
| 1. 仕組み | 区分の型と選択、区分 1 だけの表、テンプレート `v8`、生成のテンプレートの型、fake の記事、`CLAUDE.md` の例外、`prompts/README.md`、テンプレートの版の記述 | 記事の作り方は変わらない。区分 1 が、すべての字幕に適用される |
| 2. 値と評価 | 区分 2・3 の行、評価の記録、出力の上限の確認、残りの文書と ADR | 区分 2・3 が働く |

PR の境界は実装計画書で決める。ただし、区分 2・3 の行は、承認された評価の記録と同じ PR に入れる。テンプレートの 4 つ目の目安の分岐は、段階 1 では働かず、段階 2 の区分 3 で初めて働く。

### 8.2. 順序

1.  区分の型と表を加え、字数の調整・最終の字数の確認を区分の値に替える。
2.  生成のテンプレートの型と `v8` を加え、変更の前後のプロンプトを比べる（§7.2）。
3.  fake の記事を延ばす。
4.  区分 2・3 の行を加え、テストを広げる。
5.  評価を行い、記録する（§6.2）。
6.  OpenAI の測り直しの issue を、人の承認を得て作る（AC-23）。
7.  評価の結果で、出力の上限と文書を改める。

### 8.3. リスク

| リスク | 対応 |
|---|---|
| 評価の結果、区分 3 の出力が出力の上限の条件を満たさない | §6.2 のとおり人に判断を求める。段階 1 は先にマージされており、影響を受けない |
| 区分 2・3 で水増しや冗長さが増える | 評価の観点「冗長さ」で判定し、目標を満たさない記事があれば人が決める（AC-17） |
| 評価が 1 区分につき動画 1 本だけである | 本数を `production_profile.md` に書く（AC-21） |

## 9. 将来の拡張性 (Future Extensibility)

-   **区分の値を変えるとき:** 節の数が 3 通りか 4 通りの範囲なら、直す製品のコードは `internal/writer/length.go` の表だけである（要件書 §4.5）。それ以外の数にするときは、テンプレートの目安の行も直す必要がある。直し忘れは、§3.1 の表のテストで見つかる。最も大きい上限を上げるときは、fake の長い記事も延ばす（§3.6）。どの値を変えるときも、出力の上限の測り直しと記事の評価が必要かどうかを確かめる。表のコメントにもこのことを書く。
-   **字幕の分割処理（[#13](https://github.com/isseis/yt2column/issues/13)）:** 本設計は扱わない。区分の選択は字幕全体の字数だけに依存するので、生成の方法が変わっても使える。

## 変更履歴

- 2026-12-23 承認（isseis、#1465）
- 2026-12-23 draft への戻し：残りの文書の更新を区分 2・3 と別の PR に分け、評価の実行で `yt-dlp` を起動させない設定を加えた；変更の前後のプロンプトの比較を、段階 2 でも必ず行い、その後の変更のたびにやり直すようにした（#1469）
- 2026-12-23 承認（isseis、#1469）
- 2026-12-23 セッション中の再承認：出力の上限の条件を満たす値がないまま、区分 2・3 を有効にすることにした（isseis、#1480）
