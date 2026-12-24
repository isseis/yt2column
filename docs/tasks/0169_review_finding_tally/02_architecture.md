# 設計書：レビューの発見元ごとの集計と、PR 作成後のレビューの追加発見の比較

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-20 |
| Review date | 2026-12-23 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

この設計は、[01_requirements.md](01_requirements.md)（以下「要件」）が求める次の 3 つの形を決める。

-   GitHub から材料を読んでリポジトリの外に保存する、取得のプログラム。
-   保存した材料、リポジトリのコミット、人とエージェントが書く 2 つの表から件数を出す、集計のプログラム。
-   結果を記録する研究の記録。

取得と集計は、1 つの Go のプログラム（`tally`）のサブコマンド `fetch` と `run` にする。プログラムは、研究の記録のディレクトリの下の `_` で始まるディレクトリに置く。開発ツールにはしない（要件 4.5）。

### 1.1. 設計原則

-   **取得と集計を分ける。** ネットワークを使うのは `fetch` だけで、`run` はネットワークを使わない（要件 2.2）。`run` が集計に使う入力は、保存先、リポジトリのコミット、2 つの表に限る。そのため同じ入力から同じ出力が出る（AC-13）。ほかに作業ツリーから読むのは、出力の入力の行に載せる `tally` 自身のコードの識別子だけで、集計には使わない（3.4 節）。AC-13 の「2 回走らせる」は、同じ `tally` のコードで走らせること、つまり 3.4 節のコードの識別子が対象とする `_tally/` のファイルが 2 回とも同じであることを前提とする。そのファイルを足したり書き換えたりすれば識別子が変わり、出力の入力の行も変わるので、この前提の外である（Go がビルドに使わないファイルでも、識別子の対象であれば同じである）。コードは AC-13 が挙げる 4 つの材料（保存先、2 つの表、2 つのコミット）には入らないが、材料を読んで結果を出すプログラムである。その識別子は、結果がどのコードから出たかを示す値として入力の行に載せ、AC-35 の「集計の入力を識別する値」に当たると読む（この読み方は 1.3 節で人に確かめる）。
-   **信頼しない本文は、取得のときに落とす。** 信頼する著者でないコメントの本文と、想定外の PR の本文とコミットメッセージは、保存先に書かない（AC-06）。後の処理で落とすのでなく保存しない形にすれば、誤って読むことも写すこともない。
-   **決まった形だけを読み、合わないものは補わない。** 記録の行は形の出典（要件 F-002 の表）の形に合うものだけを読み、合わない行は「読めない行」として件数だけを出す（AC-12）。表の形に合わない行があれば止まる（AC-22、AC-29）。CLAUDE.md の「Reject, don't normalize」と同じ考え方である。
-   **部分的な結果で成功としない。** 取得が上限に達したとき、取得が失敗したとき、材料が欠けたときは、0 でない終了コードで止まる（AC-03、AC-04、AC-14）。
-   **既にある部品を使う。** `_context.md` の「Harness model mapping」の読み取りには `internal/harnessmapping` を、モデル ID の照合には `internal/modelpattern` を、計画書の `PR を作成した` の行の照合には `internal/planmarker` を使う（2.3 節）。
-   **件数と決まった値だけを出す。** 出力とコミットするファイルには、件数・番号・識別子・パス・記録の行の欄の値・表の決まった値と、入力を識別する値（リポジトリの名前、時刻、ファイルの中身から計算したダイジェスト）だけを載せる（AC-35）。

### 1.2. 概念モデル

```mermaid
classDiagram
    class PR {
        <<struct>>
        +Number int
        +Kind PRKind
        +Group Group
        +Expected bool
    }
    class ReviewRun {
        <<struct>>
        +Source Source
        +Role Role
        +State RunState
    }
    class Finding {
        <<struct>>
        +ID FindingID
        +Source Source
        +Stage Stage
        +Role Role
        +Reviewer Reviewer
        +Attribution Attribution
        +Location Location
        +Handling Handling
        +Severity Severity
    }
    class CountRecord {
        <<struct>>
        +Source Source
        +Counts map
    }
    class Judgment {
        <<struct>>
        +Finding FindingID
        +Earlier FindingID
        +Verdict Verdict
    }
    class KindJudgment {
        <<struct>>
        +Finding FindingID
        +Kind JudgedKind
        +Severity Severity
        +ConflictPath string
    }
    class Leak {
        <<struct>>
        +Status LeakStatus
        +LeakedPR int
        +Route Route
        +Kind JudgedKind
    }

    PR "1" --> "*" ReviewRun : has
    PR "1" --> "*" Finding : has
    PR "1" --> "*" CountRecord : has
    Judgment --> Finding : refers to
    KindJudgment --> Finding : refers to
    Leak --> PR : refers to
```

矢印 A → B は、A が B を持つか、識別子で指すことを表す。この図は概念を示すもので、実装の型の欄をすべては載せない。クラス図はノードの種類を色で分けないので、凡例を置かない。

-   **PR:** 母集団に入るか、PR の種類（4.6 節）、群（4.7 節）を持つ。`Expected` が偽の PR は「想定外の PR」で、件数だけを出す（AC-06）。
-   **ReviewRun:** ある発見元がその PR で 1 回走った記録（以下「run」と呼ぶ。サブコマンド `tally run` とは別のもの）。指摘のない run、走らなかった記録（`not run`）、指摘なし（`no-target`）を、指摘とは別に持つ（AC-09）。
-   **Finding:** 1 つの指摘。記録の行の 1 行か、レビュースレッドの 1 つから作る。`Role` はクロスチェックの指摘の役割（AC-08）、`Reviewer` と `Attribution` は PR 作成後のレビューのレビュアーと、依頼したレビューか自動の PR レビューかの区別（AC-15、AC-16）である。
-   **CountRecord:** 指摘ごとの場所を持たず、件数だけを持つ記録。上位モデルのレビューの `done` の行と、受け渡しのレビューの行である（4.2 節）。候補を出さず、候補にもならず、種類は「対象外」とする。
-   **Judgment・KindJudgment:** 判断の表の F-004 の行と F-005 の行。
-   **Leak:** 漏れの表の行。

### 1.3. 設計の際に決めたこと（2026-12-20）

-   **言語と置き場所（H-01）:** Go の 1 つのプログラムとし、`docs/research/review_finding_tally/_tally/` に置く。
    -   **理由:** 集計の規則は分岐が多いので、Go のテストで規則を確かめられるようにする。AC-08 の照合には `internal/harnessmapping` と `internal/modelpattern` を、Plan PR の照合には `internal/planmarker` を、そのまま使える。bash と jq で書くと、これらの照合（`.` を文字どおりに比べ、末尾の `*` の後に 1〜48 文字を許す規則、コードブロックの外の `PR を作成した` の行だけを読む規則）を作り直すことになる。
    -   **`_` で始まるディレクトリにする理由:** `go list ./...` は `_` で始まるディレクトリを読まない。そのため `internal/testsplit/declare.go` の宣言も `docs/dev/conventions/package_reference.md` の行も必要なく、要件 5 章の「ツールを変えない」と AC-34 に抵触しない。前例は `docs/tasks/*/_checks/*.go` にある。パスを明示すれば `go list`・`go test`・`go run` は読む（`go list ./docs/tasks/0141_test_spawn_reduction/_checks/` で確かめた。2026-12-20、`01d3b2259`）。
    -   **代わりに受け入れること:** `make test`・`make lint`・`make deadcode` と CI は、どれもこのディレクトリを読まない（`make fmt` と pre-commit の `gofumpt` は、変更した `.go` ファイルとして読む）。実装の PR と走らせる人が、パスを明示して `go test`・`go vet`・`gofumpt` を走らせる（6.1 節）。`internal/harnessmapping` や `internal/planmarker` の API が変わって壊れても、次に走らせるまで気づかない。研究のためにたまに走らせるスクリプトなので、受け入れる。
    -   **研究の記録の側に置く理由:** 研究の記録、2 つの表、スクリプトを 1 か所にまとめると、後から走らせ直す人がタスクの文書を探さずに済む。
    -   **要件 5 章の「gh、git、jq だけ」の読み方:** Go のツールチェーンはこのリポジトリの言語で、新しい外部の依存ではないと読む。モジュールの外のパッケージも足さない。この読み方は人に確かめた。
    -   **開発ツールとしないことの確かめ:** 要件 4.5 は、開発ツールとしない位置づけを ADR-0014 の決定 1 に照らして PR のレビューで確かめるとしている。この設計はその位置づけのまま書いた。確かめた結果が開発ツールとするものなら、置き場所、テストの走らせ方、AC-34 が変わる。置き場所への人の答え（上の 1 行目）は、この問いへの答えを兼ねない。この PR のレビューで答えを得て、承認のときにこの項目に記す。
    -   **ADR:** なし（このタスクの研究用のスクリプトの中で閉じ、後のタスクもほかのコンポーネントも縛らない）。
-   **スレッドの対応の結果（H-03）:** 規則で決め、決まらないものは「区分不明」にする（4.3 節）。
    -   **理由:** スレッドには `handling` の欄がない。エージェントが判断の表に書く案は、判断の表の行の形（AC-20、AC-22）を変えることになり、要件を差し戻す必要がある。
    -   **人に確かめた後に足したこと:** 人に示した案は、「スレッドの作成から所有者の最後の返信までの間に、`/fixpr` の修正のコミットがあるか」で決めるものだった。設計を書く中で、次の問題が分かった。`/fixpr` は 1 つのラウンドで、修正のコミット（Phase 4）の後に、すべてのスレッドへ返信する（Phase 5）。そのため、この案では、同じラウンドで退けたスレッドも「直した」になる。そこで、修正のコミットがスレッドのパスを変えたことも条件に足した。人に確かめた方向（規則で決める）の中で、精度を上げたものである。
    -   **ADR:** なし（測り方の細部である）。
-   **判断の表と漏れの表（H-06）:** 研究の記録のディレクトリに、Markdown のファイル `judgments.md` と `leaks.md` を置く。それぞれ見出しの決まった表を 1 つだけ持つ（3.3 節）。
    -   **理由:** 人もエージェントも読み書きしやすい。スクリプトは本文の中から節を探す必要がない。
    -   **ADR:** なし。
-   **完了の印を待つ時間（H-04）:** 上限を設けない。マージより前に届いた完了の印を、その時刻より前の最後の依頼の完了とする。マージの後に届いた印は数えない（4.4 節）。
    -   **理由:** 研究で数えたいのは、レビューが届いて指摘があったかである。ADR-0013 の 15 分の上限は `/runpr` が待つ時間を区切るためのもので、遅れて届いたレビューの指摘も PR 作成後のレビューの指摘である。
    -   **ADR:** なし（ADR-0013 の決定は `/runpr` のレビュー済みの判定で、この研究の数え方はそれを変えない）。
-   **場所の重なりの判定（H-05）:** 行のずれを補正せず、記録された行番号をそのまま比べる（4.5 節）。
    -   **理由:** 補正すると実装と検証が増える。ずれて候補に出なかった同じ問題は、エージェントが材料を読んで判断の表に足せる（要件 F-004）。候補に出ずに「見つかっていなかった」に入った分は、AC-17 で上限として示す数字の側に入る。
    -   **ADR:** なし。

設計を書く中で決めた次の点は、人に尋ねず、理由とともに本文に記す。どれも、要件が設計に任せた範囲の中のもので、結果の数字の意味を変えない。

-   **プログラムが照合し出力する決まった文字列を ASCII にする（3.3 節、3.4 節）:** CLAUDE.md の「Go Idioms」は、Go の文字列のリテラルを英語にすると定める。`_tally` は、その例外（ガードテスト、`_checks/` のスクリプト、`internal/planmarker` など）のどれにも当たらない。そのため、表の見出しと決まった値、出力の見出しと決まった語は ASCII の英語にする。根拠と要旨の列は人とエージェントが書く自由な文なので、日本語で書く。計画書の日本語の語の照合は、例外を持つ `internal/planmarker` に任せる。
    -   **研究の記録の言語との関係:** CLAUDE.md の「Document language」と要件 F-007 は、`docs/research/` の記録を日本語とする。`results/` の見出しと表の決まった値が英語になるので、`README.md` に、各値と要件の日本語の語（AC-27 の「漏れ」「漏れでない」など）の対応表を置き、結果の考察は日本語で書く。2 つの規則の間の選択なので、この PR のレビューで人に確かめる。
-   **信頼する自動レビュアーと依頼の文面を、プログラムの定数にする（4.1 節、4.4 節）:** `_context.md` の「Automated reviewer list」と「PR reviewers」の値は、期間の中で変わっていない。最後に足された `@sourceryai review` は `eb865fe6c`（2026-11-26T05:49Z）で入り、期間の開始（07:16:49Z）より前である。完了の印の読み方はレビュアーごとにコードで書くので、レビュアーが増えればコードを足すことになり、表から読んでも足す手間は変わらない。
-   **外部の文字列の中身で振る舞いを選ぶこと（CLAUDE.md の「Declare, don't infer」）:** `_tally` は、コミットメッセージの記録の行、PR のタイトル、コメントの本文の最初の行、CheckRun の名前と題、squash の件名、git の出力の中身で振る舞いを選ぶ。これらは GitHub と git と他の者が書く外部の値で、型にできず、読むことがこのプログラムの目的である。決まった形と完全に比べ、合わないものは読めない行か停止にして、解釈を広げない（1.1 節）。ただし、すべてが決まった形との完全な比較ではない。`CodeRabbit local review:` の行は決まった形のない文で、語の有無と始めの 1 語か 2 語で近似して読む（4.2 節）。ほかに、会話のコメントの本文全体と依頼の文面の比較、変更したファイルのパス、GraphQL のエラーの種類でも振る舞いを選ぶ。CLAUDE.md の例外の一覧は `cmd/` と `internal/` のほか `extension/src/` の関数も持つが、この設計では `_tally` を一覧に足さず、AC-34 のとおり CLAUDE.md を変えない（design_handoff.md の H-01 のとおり、`_tally` は `_checks/` の一時的なスクリプトではない）。この扱いも、この PR のレビューで人に確かめる。
-   **`tally` のコードの識別子を、AC-35 の「集計の入力を識別する値」と読む（1.1 節、3.4 節）:** コードは AC-13 が挙げる 4 つの材料には入らないが、結果がどのコードから出たかを示すために、その中身のダイジェストを入力の行に載せる。AC-35 はダイジェストを「集計の入力を識別する値」としてだけ認めるので、材料を読んで結果を出すプログラムもその「入力」に含めて読む。AC-13 の 2 回走らせる確認は、このコードが同じであることを前提とする。要件の語の読み方なので、この PR のレビューで人に確かめる。読み方が認められなければ、AC-13 か AC-35 の文言を変える必要がある。
-   **`tally` を `go run` でだけ走らせる（3.4 節、3.5 節、4.12 節）:** `go build` で作った実行ファイルにビルドしたときの識別子を持たせる方法もあるが、研究のためのスクリプトには、決まりを 1 つ足すだけの `go run` に限るほうが簡単である。プログラムでは守らせられないので、研究の記録の走らせ直す手順に書く。この選択も、この PR のレビューで人に確かめる。
-   **0131 の切り替えを、時刻でなく祖先の関係で決める（4.6 節）:** #1235 の squash コミット `b962a4d2b` を祖先に持ち、それ自身でないかで決める。保存先の時刻に頼らず、`main` の並びで決まるからである。

### 1.4. 実装の際に決めたこと（2026-12-23）

-   **`CodeRabbit local review:` の行の場所の語:** 接頭辞の後の始めの語が対応の結果の語（`rejected`・`deferred`・`unclear`）なら、次の語を場所の語とし、場所の語の前後の括弧と句読点を除く（4.2 節の「場所」）。
    -   **理由:** 始めの語だけを読む前の規則は、場所が始めにあることを前提にしていた。PR-1 で取得した材料では、284 件のうち 25 件しか場所を読めなかった。多くの行は、対応の結果の語の後に場所を書いていたからである。この規則では 249 件で読める。場所のない指摘は F-004 の候補にならない（4.5 節）ので、前の規則のままでは、ローカルの CLI レビューが前に見つけた指摘の多くが候補から漏れる。パスが PR の変更したファイルにあるときだけ場所とする条件は変えない。
    -   **ADR:** なし（この研究の数え方の細部で、後のタスクもほかのコンポーネントも縛らない）。
-   **止まるときに示すパス:** `run` が止まるとき、読み書きに失敗したか受け入れないファイルとディレクトリ（`--out`・`--work`・2 つの表・`_tally/` のコード）のパスと、原因のフラグの名前も示す（5.2 節）。
    -   **理由:** 規則の名前だけでは、2 つの出力先と 2 つの表のどれを直せばよいかが、走らせた人に分からない。示すのは、走らせた人が指定したパスとリポジトリの中のパスだけで、材料の本文は示さない。要件 4.2 の「規則と PR の番号だけ」は、材料の本文を出さないための規則なので、その目的は変わらない。
    -   **ADR:** なし（この研究のスクリプトの表示の細部で、後のタスクもほかのコンポーネントも縛らない）。
-   **指摘の PR レビューが保存先にないとき:** スレッドの最初のコメントが属する PR レビューか、その提出の時刻が保存先にないとき、`run` は `ErrBadStore` で PR の番号を示して止まる（4.4 節）。
    -   **理由:** 提出の時刻がないと、その指摘が依頼したレビューのものか自動の PR レビューのものかを決められない。止まらずに件数を分けて示す案では、比較の数からその指摘が抜ける。止まれば、欠けた材料で数が静かにずれることはなく、取得し直せば直る。
    -   **ADR:** なし（この研究のスクリプトの細部で、後のタスクもほかのコンポーネントも縛らない）。
-   **`run --since` が狭める範囲:** `run --since` は、群の比較（F-003）の母集団だけを狭める。PR の種類、群、「0131 の切り替えの後」は、期間のすべてのタスクの PR について求め、母集団に入るかは別の項目として持つ（4.6 節）。
    -   **理由:** 3.3 節の「期間と母集団」は `run --since` を群の比較だけに使うと定めるが、前の 4.6 節は、母集団の外の PR の種類と群を求めなかった。そのままでは、`run --since` を #1235 のマージより後にずらすと、AC-24 の件数が減り、漏れた PR の側（AC-28）が「どちらでもない」に変わる。`fetch --since` と `run --since` がどちらも既定の時刻のときは、期間と母集団の開始が同じなので、どちらの決め方でも数は同じである。`fetch --since` をそれより前にしたときは、その間にマージされたタスクの PR の側が AC-28 の件数に入る点が変わる。
    -   **受け入れる代償:** `run --since` より前にマージされた PR でも、種類を決める計画書が読めなければ `run` が止まる。
    -   **ADR:** なし（この研究の数え方の細部で、後のタスクもほかのコンポーネントも縛らない）。

### 1.5. 実装の際に決めたこと（2026-12-24）

-   **漏れの表の書き手:** 要件定義書の「実装の際に決めたこと（2026-12-24）」に従い、`leaks.md` には人が確かめた行を載せる。書き写すのはエージェントでもよい。表の形と集計は変えない。
    -   **理由:** 要件定義書の同じ節に記す。
    -   **ADR:** なし（このタスクの研究の進め方の決定である）。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    GH[("GitHub<br>(GraphQL API)")]
    GHCLI["gh"]
    FETCH["tally fetch"]
    STORE[("保存先<br>(リポジトリの外)")]
    REPO[("リポジトリ<br>(git)")]
    CTX[("_context.md<br>(指定したコミット)")]
    TABLES[("judgments.md<br>leaks.md")]
    RUN["tally run"]
    RESULTS[("results/")]
    WORK[("作業の一覧<br>(リポジトリの外)")]
    REC[("研究の記録<br>README.md")]
    PKGS["internal の既存パッケージ"]

    GH --> GHCLI --> FETCH --> STORE
    REPO --> FETCH
    STORE --> RUN
    REPO --> RUN
    CTX --> RUN
    TABLES --> RUN
    PKGS --> RUN
    RUN --> RESULTS --> REC
    RUN --> WORK

    class GH,STORE,REPO,CTX,TABLES,RESULTS,WORK,REC data
    class GHCLI,PKGS process
    class FETCH,RUN newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["既存のコンポーネント（変えない）"]
        L3["このタスクで作るコンポーネント"]
    end
    class L1 data
    class L2 process
    class L3 newpkg
```

矢印 A → B は、A のデータか結果を B が読むことを表す。リポジトリから `tally fetch` への矢印は、保存先の検査で作業ツリーの一覧を読むことを表す。「internal の既存パッケージ」は `internal/harnessmapping`、`internal/modelpattern`、`internal/planmarker` で、そこから `tally run` への矢印は、`run` がそれらを呼ぶことを表す。

### 2.2. コンポーネントの配置

`docs/research/review_finding_tally/` の下に置く。

| パス | 中身 | 書く者 |
|---|---|---|
| `README.md` | 研究の記録（日本語）。4.11 節の中身 | 実装の PR、走らせた人 |
| `judgments.md` | 判断の表（F-004、F-005） | エージェント |
| `leaks.md` | 漏れの表（F-006） | 人が確かめた行を、人かエージェントが書く |
| `results/` | `run` の出力のうち、コミットするもの（3.4 節） | `run` |
| `_tally/` | Go のプログラム（`package main`）とそのテスト。テストの入力は `_tally/testdata/` | 実装の PR |

-   **取得した材料の保存先と作業の一覧の置き場所:** どちらも、走らせる人がリポジトリの外に指定する（AC-02、3.4 節）。
-   **AC-34 との関係:** `results/` は研究の記録の一部としてコミットする。中身は件数と決まった値と入力を識別する値だけで、材料の文を写さない（AC-35）。

### 2.3. 既存の部品との関係

| 既存の部品 | 使い方 | 使わないとき、その理由 |
|---|---|---|
| `internal/harnessmapping`（`Parse`、`Table.Rows`、`Row`） | 指定したコミットの `_context.md` から「Harness model mapping」を読み、役割 `cross-check` と `cross-check-light` の、`Launch` が `none` でない行の照合の型を取り出す（AC-08） | - |
| `internal/modelpattern`（`New`、`Pattern.Matches`） | 照合の型の文字列から `Pattern` を作り、記録の行のモデル ID と比べる（AC-08） | - |
| `internal/planmarker`（`FindCreatedURLMatches`） | PR の head の木の各タスクの計画書を読み、その PR の URL 全体を持つ `PR を作成した` の行を探す（4.6 節） | - |
| `internal/decide` の記録の行の読み取り（`parseCrossCheckRun` など、`internal/decide/review_records.go:2574-2631`）と git の環境の組み立て（`gitEnv`、`internal/decide/git.go:56-70`） | 使わない。形の出典の形と、git の環境の考え方（4.13 節）だけを同じにする | 名前を公開していない。記録の行の読み取りは、指摘の行（`Cross-check finding:` など）を読まない。公開するには判定のツールを変えることになり、要件 5 章の「ツールを変えない」に抵触する |
| `internal/fixprguard` の完了の印の判定（`review_state.go`） | 使わない | `gh` の出力を読みながら今の PR の状態を決めるもので、保存した材料を読む形でない。15 分の上限を持ち（ADR-0013）、この研究の数え方（1.3 節）と違う。また、Sourcery AI の完了を今も CheckRun `Sourcery review` で決めていて（`review_state.go:491`）、ADR-0013 の決定と食い違っている（ADR-0013 の「食い違い」、#1255） |
| タスク 0123 の `fetch.sh`・`classify.sh`・`classify.awk` | 変えずに残し、考え方だけを写す（H-02） | 0123 の手順書が参照している。また、作業ツリーの中かを確かめない、失敗した PR の空のファイルが残る、REST の `pulls/{n}/commits` が 250 件で切れる、といった点で要件を満たさない |

## 3. コンポーネント設計 (Component Design)

### 3.1. 型の定義

次は、実装の型の主なものである。値は、出力と表に現れる ASCII の決まった値と同じ文字列で持つ。

```go
// Source is a finding source (requirements F-002).
type Source string

const (
	SourceSelf       Source = "self-review" // never recorded
	SourceLocalCLI   Source = "local-cli"
	SourceCrossCheck Source = "cross-check" // pre-PR records, and "after creation" records
	SourceMergeGate  Source = "merge-gate"
	SourceMergeCheck Source = "merge-check"
	SourceHighReview Source = "high-review"
	SourceRelay      Source = "relay"
	SourcePRReview   Source = "pr-review" // CodeRabbit and Sourcery AI threads
	SourceHuman      Source = "human"
)

// Handling is the outcome of handling a finding (requirements F-002).
type Handling string

const (
	HandlingFixed    Handling = "fixed"
	HandlingRejected Handling = "rejected"
	HandlingDeferred Handling = "deferred"
	HandlingUnclear  Handling = "unclear"
	HandlingInvalid  Handling = "invalid" // not triaged
	HandlingUnknown  Handling = "unknown" // the material does not tell (AC-07)
)

// RunState is what a PR shows for one source (AC-09).
type RunState string

const (
	RunStateNoRecord RunState = "no-record" // no material at all
	RunStateNotRun   RunState = "not-run"   // not-run records only, none with no-target
	RunStateNoTarget RunState = "no-target" // a no-target not-run record, and no run record or finding
	RunStateRan      RunState = "ran"       // a run record or a finding
)

// Severity is a finding's severity (AC-11).
type Severity string

const (
	SeverityCritical   Severity = "critical"
	SeverityMajor      Severity = "major"
	SeverityMinor      Severity = "minor"
	SeverityUnreadable Severity = "unreadable"
	SeverityNone       Severity = "" // out of scope for AC-11
)

// Stage orders findings for requirements F-004.
type Stage int

const (
	StageBeforePR Stage = iota // order within the stage does not matter
	StageAfterPR               // ordered by time
)

// Role is the cross-check role of a record (AC-08).
type Role string

const (
	RoleHeavy   Role = "heavy"
	RoleLight   Role = "light"
	RoleUnknown Role = "unknown"
	RoleNone    Role = "" // not a cross-check finding
)

// Reviewer and Attribution split PR-review findings (AC-15, AC-16).
type Reviewer string

const (
	ReviewerCodeRabbit Reviewer = "coderabbitai"
	ReviewerSourcery   Reviewer = "sourcery-ai"
)

type Attribution string

const (
	AttributionRequested Attribution = "requested"
	AttributionAutomatic Attribution = "automatic"
)

// Location is a finding's place: a path and an optional line range.
type Location struct {
	Path      string // "" when the path is unknown
	StartLine int    // 0 when the location has no line
	EndLine   int
	Reason    string // why Path is empty: "no-path", "unreadable", "not-in-range"
}

// Group is a comparison group of requirements F-003.
type Group string

const (
	GroupHeavy       Group = "heavy-run"
	GroupLight       Group = "light-run"
	GroupUnknownRole Group = "unknown-role-run"
	GroupNoRun       Group = "no-run"
)

// PRKind is the kind of a task PR (requirements F-003).
type PRKind string

const (
	PRKindTaskDocs PRKind = "task-docs"
	PRKindPlan     PRKind = "plan"
	PRKindImpl     PRKind = "implementation"
	PRKindOther    PRKind = "other"
)

// Kind is the finding kind shown in the output (AC-23).
type Kind string

const (
	KindAProvisional  Kind = "a-provisional"
	KindAJudged       Kind = "a"
	KindB             Kind = "b"
	KindC             Kind = "c"
	KindPending       Kind = "pending"
	KindNotApplicable Kind = "n/a"
)

// JudgedKind is a kind a person or an agent writes in a table: a, b, or c.
type JudgedKind string

// Verdict, LeakStatus, and Route are the fixed values of the two tables.
type Verdict string    // "same", "different"
type LeakStatus string // "leak", "not-leak"
type Route string      // "human-review", "pr-review", "next-task", "other"

// FindingID identifies a finding stably across runs (AC-19).
type FindingID string
```

-   **指摘の識別子（AC-19）:** 記録の行の指摘は `<PR 番号>:c<コミットの 12 桁>:L<メッセージの中の行番号>`、スレッドは `<PR 番号>:t<スレッドの GraphQL の id>` とする。コミットメッセージとスレッドの id は変わらないので、走らせ直しても同じ値になる。同じ場所の指摘が複数あっても、行番号かスレッドで区別できる。1 つの PR の中で 12 桁が同じコミットが 2 つあるときは、識別子が一意でなくなるので、`run` は止まる。
-   **識別子の約束:** 識別子は表と出力の間の約束である。判断の表はこの形の識別子で指摘を指すので、形を変えるときは判断の表を書き直す。形は研究の記録に示す。GitHub がスレッドの id の形を変えると、表の行が材料にない識別子を指すことになり、`run` は止まる（3.3 節）。そのときは表を書き直す。

### 3.2. 保存先の形

`fetch` は保存先に次のファイルを書く。どれも JSON で、`fetch` が決めた形の構造体を書き出したものである（GitHub の応答をそのまま保存しない）。

| ファイル | 中身 |
|---|---|
| `prs.json` | PR の一覧。各 PR の番号・タイトル・作成者・Bot か・別のリポジトリからか・作成の日時・マージの日時・squash コミット・head のブランチ |
| `pr-<番号>.json` | その PR の材料（要件 F-001 の項目）。想定外の PR では、想定外であることと `prs.json` の項目だけを持ち、本文、ブランチのコミット、スレッド、コメントを持たない |
| `fetch.json` | 取得の記録。保存先の形の版、リポジトリ（`所有者/名前`）、所有者の名前、開始の時刻、取得した日時、`complete: true`。すべての `pr-<番号>.json` と `prs.json` を書いた後、最後に書く |

-   **完了の印（AC-04）:** `fetch.json` は最後に書く。途中で止まった保存先には、`fetch.json` がない。
-   **途中のファイルを残さない（AC-04）:** 各ファイルは、同じディレクトリの一時ファイルに書き、閉じてから名前を変える。失敗したときは一時ファイルを消す。
-   **`run` の読み方:** 保存先はこのプログラムが書いた形なので、知らない項目を持つファイルと、版が違う `fetch.json` は受け付けずに止まる。GitHub の応答と違い、拡張を許す理由がないからである。

### 3.3. 判断の表と漏れの表の形

どちらも Markdown のファイルで、決まった見出しの表を 1 つだけ持つ。表より前の文は説明として読み飛ばし、表の後に文を置かない。列の決まった値は ASCII の英語、根拠と要旨は日本語で書く。

**判断の表（`judgments.md`）:**

| type | finding | earlier | verdict | kind | severity | conflict | reason |
|---|---|---|---|---|---|---|---|
| F-004 | 1234:tPRRT_kwDOAbCd | 1234:c0123456789ab:L7 | same | | | | （根拠） |
| F-005 | 1234:tPRRT_kwDOEfGh | | | b | major | docs/dev/adr/0013-review-setup.md | （根拠） |

| 列 | F-004 の行 | F-005 の行 |
|---|---|---|
| `type` | `F-004` | `F-005` |
| `finding` | 後の段階の指摘の識別子 | 指摘の識別子 |
| `earlier` | 前の段階の指摘の識別子 | 空 |
| `verdict` | `same`（同じ問題）か `different`（別の問題） | 空 |
| `kind` | 空 | `a`・`b`・`c` |
| `severity` | 空 | `critical`・`major`・`minor`、または空（分からない） |
| `conflict` | 空 | 衝突した文書のパス（`kind` が `b` で分かるとき）、または空 |
| `reason` | 根拠（空でない） | 根拠（空でない） |

**漏れの表（`leaks.md`）:**

| status | found | leaked_pr | route | severity | kind | summary | ref |
|---|---|---|---|---|---|---|---|
| leak | 2026-12-21 | 1234 | next-task | major | b | （要旨） | #1300 |

| 列 | 値 |
|---|---|
| `status` | `leak`（漏れ）か `not-leak`（漏れでない） |
| `found` | 見つけた日（`YYYY-MM-DD`） |
| `leaked_pr` | 漏れた疑いのある PR の番号（10 進） |
| `route` | `human-review`・`pr-review`・`next-task`・`other` |
| `severity` | `critical`・`major`・`minor`、または空 |
| `kind` | `a`・`b`・`c` |
| `summary` | 要旨（空でない） |
| `ref` | `#` と 10 進の番号（見つけた PR か issue） |

-   **材料にある識別子:** 保存先のすべての PR の材料から作れる指摘の識別子とする。`run --since` で母集団の開始の時刻をずらしても、範囲は変わらない。そのため、母集団の開始の時刻を後にずらしても、コミットした表の行で止まることはない。
-   **期間と母集団:** 期間は、要件 2.2 と F-001 のとおり、保存先の取得の記録の開始の時刻（`fetch --since`）で決まる。F-002、F-004、F-005、F-006 は、保存先にある想定外でないすべての PR（期間の PR）を対象にする。単独の PR も入る。F-003 の母集団（タスクの PR）は、そのうち `run --since`（AC-18）より後にマージされたタスクの PR で、群の比較だけに使う。`run --since` は母集団の開始だけを動かし、期間を動かさない。判断の表の行は、期間の PR の指摘を指せば数える。漏れの表の行は、漏れた PR が期間の外でも数える（4.10 節）。
-   **止まる行（AC-22、AC-29）:** 次の行があれば、`run` はファイルの名前と行番号を示して止まる。止まるのは、すべての行を検査した後である。合わない行を、すべてまとめて示すためである。
    -   列の数、決まった値、識別子の形、日付の形のどれかが合わない行。
    -   行末に空白か CR がある行。最後の行が改行で終わらないファイルも止まる。
    -   材料にない識別子を指す行。
    -   F-004 の行で、`finding` と `earlier` の PR 番号が違うか、`finding` が後の段階にないか、`earlier` が `finding` より前に並ぶ指摘でないもの（AC-20）。前に並ぶとは、4.5 節の順で、前の段階にあるか、同じ後の段階で時刻が厳密に前にあることである。前の段階の中には順を付けないので、前の段階の `finding` を指す行は止まる。同じ時刻の指摘は、同じコミットか同じ PR レビューのものであることが多いので、前に並ぶとしない（候補の規則と同じ）。
    -   想定外のスレッドか想定外の PR の指摘を指す行。それらは発見元に数えず、判断の対象にもしない（AC-06）ので、材料にない識別子と同じに扱う。
    -   F-005 の行で、`finding` がスレッドか記録の行の指摘でないもの。
    -   同じ `(finding, earlier)` の F-004 の行が 2 つあるもの、同じ `finding` の F-005 の行が 2 つあるもの。中身が同じでも止まる。どちらの行を採るかを推測しないためである。
-   **行末の形:** 入力の行の識別子は作業ツリーのファイルのバイト列から計算する。CR で止まるのは、取り出すときに改行を CRLF に変える設定（`core.autocrlf` など）があると、同じ表から違う識別子が出るからである。違う識別子を出さずに止まる。行末の空白と最後の改行の欠けで止まるのは、コミットのときに pre-commit のフック（`trailing-whitespace`、`end-of-file-fixer`）が表を書き換え、コミットした結果の識別子がコミットした表と合わなくなるのを防ぐためである。直さずに止まり、人が直す。
-   **表の外の行:** 見出しの行より前の行は読み飛ばす。見出しの行の後の行は、すべて表の行として検査する。見出しの行がないか、2 つあるときは止まる。

### 3.4. 出力の形

`run` は、コミットする結果と作業の一覧を、別のディレクトリに書く。どちらも、まだないか、空か、`run` が書くファイル（下の表の名前）と `run` の一時ファイル（名前が決まった接頭辞 `.tally-tmp-` で始まるふつうのファイル）だけを持つディレクトリを指定する。ほかのファイルやディレクトリがあれば止まる。2 つのディレクトリが同じか、一方が他方の中にあるときも止まる。作業の一覧が結果と一緒にコミットされるのを防ぎ、次の `run` が、中にあるディレクトリを「ほかのディレクトリ」として拒むのを避けるためである。前に止まった `run` が残した一時ファイルは、書き始める前に消す。前の結果は、新しい結果をすべて書いた後に置き換える。書くファイルは件数・番号・識別子・パス・記録の行の欄の値・表の決まった値と、入力を識別する値（リポジトリの名前、時刻、ファイルの中身から計算したダイジェスト）だけを持つ（AC-35）。見出しと決まった語は ASCII の英語にする（1.3 節）。

| ディレクトリ | ファイル | 中身 |
|---|---|---|
| `--out`（`results/`、コミットする） | `summary.md` | 入力（保存先のリポジトリ、開始の時刻、取得した日時、母集団の開始の時刻、`_context.md` のコミット、0131 の切り替えのコミット、`tally` のコードのコミットと、変更が残っているときはその中身の識別子、`judgments.md` と `leaks.md` それぞれの中身の識別子（ファイルのバイト列の SHA-256））、発見元ごとの合計、役割、重大度、種類、それより前の段階の判断、群の比較、AC-24 の件数、漏れの件数、想定外のスレッドと PR の件数、読めない行の合計 |
| 同上 | `per_pr.md` | PR ごと・発見元ごとの、対応の結果の区分と、記録なし・走らなかった・指摘なし（no-target）・区分不明・読めない行・場所不明の件数（AC-07、AC-09、AC-10、AC-12） |
| `--work`（リポジトリの外、コミットしない） | `candidates.md` | F-004 の候補（AC-19）と、「候補なし」の指摘とその理由 |
| 同上 | `pending.md` | F-005 で判断待ちの指摘と、判断の表に行のない候補 |
| 同上 | `leak_candidates.md` | 漏れの候補（AC-26） |
| 同上 | `unreadable.md` | 読めない行の場所（PR 番号、コミットの 12 桁、行番号）。行の中身は出さない |

-   **作業の一覧:** エージェントと人が判断を足すための一覧で、同じ入力からいつでも作り直せる。コミットしないものを結果と同じディレクトリに置くと、誤ってコミットしうるので分ける。`--work` は `fetch --out` と同じく、どの作業ツリーの中でもないことを確かめる。使うのは 4.1 節の作業ツリーの検査だけで、空のディレクトリに限る検査は使わない。
-   **書き方:** 各ファイルを、そのディレクトリの中の一時ファイルにすべて書き終えてから、ファイルごとに名前を変えて置き換える。中身のあるディレクトリにはディレクトリの名前を変えて上書きできないので、ディレクトリごとは置き換えない。一時ファイルを書く途中で止まったときは一時ファイルを消し、前の結果をそのまま残す。名前を変える途中で止まると前の結果と新しい結果が混ざるので、そのときは止まったことを示し、もう一度走らせる。プロセスが殺されて止まったことを示せなかったときにも混ざったことが分かるよう、どのファイルも先頭に `summary.md` と同じ入力の行を持つ。ファイルの間で入力の行が違えば混ざっている。入力の行が保存先の取得した日時、2 つの表の中身の識別子、変更が残っている `_tally/` の中身の識別子を持つのは、同じ `--since` で取得し直したとき、表だけを変えて走らせ直したとき、コミットしていない `_tally/` のコードだけを変えて走らせ直したときにも、入力の行が変わるようにするためである。件数や「変更あり」の表示では、同じ数の行の値の書き換えやコードの書き換えを見分けられない。識別子は中身から計算した値（ダイジェスト）で、表とコードの文を写さない（AC-35 が載せてよいとする、入力を識別する値）。
-   **並び:** 行は PR の番号、発見元の決まった順、識別子の順に並べる。Go の map を回す順に頼らない（AC-13）。
-   **時刻:** すべて UTC の RFC 3339 で書く。`TZ` によって出力が変わらないようにするためである（AC-13）。
-   **`tally` のコードのコミット:** `_tally/` を最後に変えたコミットと、`_tally/` に変更が残っているかを示す。対象は、作業ツリーの `_tally/` の直下にある、名前が `_test.go` で終わらない `.go` ファイル（追跡していないものを含む）である。git の一覧でなくディレクトリを読んで集めるので、git の無視の設定に左右されない。そのどれかが `_tally/` を最後に変えたコミットの中身と違うか、そのコミットにないとき、またはそのコミットにあるファイルが作業ツリーにないとき、変更が残っているとする。変更が残っているときは、対象のファイルを名前のバイト順に並べ、各ファイルについてパスの長さとパス、中身の長さと中身をこの順につないだバイト列の SHA-256 を識別子として示す。コミットと「変更あり」の表示だけでは、コミットしていないコードの違いを見分けられないからである。テストとテストのデータは出力を変えないので、対象にしない。`run` が呼ぶ `internal/` の部品の違いは示さない。`internal/` の API の変化に次に走らせるまで気づかないこと（1.3 節）と同じく、研究のためのスクリプトとして受け入れる。どのコードの結果かを、後から読めるようにするためである。識別子が実際に走ったコードを示すよう、`tally` は `go run` でだけ走らせる（3.5 節）。`go run` は走らせるたびに作業ツリーの `_tally/` からビルドするので、識別子と走ったコードは同じ作業ツリーから得られる。ただし識別子は、ビルドした後に走り出したプログラムが読む。そのため `run` は識別子を走り始めに読み、`run` が走っている間は `_tally/` を変えない（走らせ直す手順に書く。4.12 節）。ビルドから識別子を読むまでの短い間に書き換えた場合の食い違いは、研究のためのスクリプトとして受け入れる。`go build` で作った実行ファイルを走らせる方法は採らない。ビルドの後に `_tally/` を書き換えると、識別子は書き換えた後のコードを示すのに、集計したのはビルドしたときのコードになり、記録が食い違うからである。実行ファイルにビルドしたときの識別子を持たせる方法もあるが、研究のためのスクリプトには `go run` だけに限るほうが簡単である。作業ツリーの `HEAD` を使わないのは、`results/` や表をコミットするたびに `HEAD` が動き、同じ入力でも出力が変わるからである（AC-13）。
-   **表のセルの値:** `|` は `\|` に、制御文字は見える形（`\x1b` など）に置き換える。

### 3.5. サブコマンドの入出力

```text
go run ./docs/research/review_finding_tally/_tally fetch --repo <所有者/名前> --since <時刻> --out <保存先>
go run ./docs/research/review_finding_tally/_tally run --data <保存先> \
    --judgments docs/research/review_finding_tally/judgments.md \
    --leaks docs/research/review_finding_tally/leaks.md \
    [--context-commit <rev>] [--since <時刻>] \
    --out docs/research/review_finding_tally/results --work <作業の一覧>
go run ./docs/research/review_finding_tally/_tally refspecs --data <保存先>
```

`tally` はこの形のとおり `go run` でだけ走らせ、`go build` で作った実行ファイルは使わない（理由は 3.4 節の「`tally` のコードのコミット」）。

| フラグ | 意味 | 既定 |
|---|---|---|
| `fetch --repo` | 読むリポジトリ。`gh` にリポジトリを推測させず、明示する | なし（必須） |
| `fetch --since` | 取得の開始の時刻。RFC 3339 の形（`2026-11-26T07:16:49Z` か `+09:00` のような時差つき）に限る（AC-05） | なし（必須） |
| `fetch --out` | 保存先 | なし（必須） |
| `run --data` | 保存先 | なし（必須） |
| `run --judgments` | 判断の表 | なし（必須） |
| `run --leaks` | 漏れの表 | なし（必須） |
| `run --context-commit` | `_context.md` を読むコミット（AC-08） | `origin/main` |
| `run --since` | 母集団の開始の時刻（AC-18） | `2026-11-26T07:16:49Z` |
| `run --out` | コミットする結果のディレクトリ | なし（必須） |
| `run --work` | 作業の一覧のディレクトリ | なし（必須） |
| `refspecs --data` | 保存先。`run` と同じく、作業ツリーの `origin` の URL が `fetch.json` のリポジトリを指すことを確かめ、違えば何も出さずに止まる。通れば、`prs.json` の想定外でない PR の refspec を標準出力に 1 行ずつ出す。ネットワークを使わず、git は `origin` の URL を読むだけである | なし（必須） |

-   **git:** `tally` を走らせた作業ツリーで呼ぶ。`run` は、その作業ツリーの `origin` の URL が `fetch.json` のリポジトリを指すことを確かめ、違えば止まる。`--context-commit` は 40 桁のコミット ID に解決してから使い、`summary.md` にはその ID を示す。
-   **コミットメッセージの出どころ:** `run` は、コミットメッセージとコミットの時刻を保存先（`pr-<番号>.json`）から読む。リポジトリのコミットは、存在の確かめ（AC-14）、パスの変更（4.3 節）、計画書（4.6 節）、漏れの候補（4.10 節）、一覧の確かめ（4.1 節）に使う。

### 3.6. コンポーネントの責務

| ファイル（`_tally/` の下） | 責務 |
|---|---|
| `main.go` | サブコマンドとフラグを読み、終了コードを返す |
| `fetch.go` | 保存先の検査、PR の一覧と PR ごとの材料の取得、信頼の判定と本文の落とし、ファイルの書き込み |
| `gh.go` | `gh api graphql` だけを呼ぶ実行の部品。決まったクエリの定数だけを受け付ける |
| `store.go` | 保存先の型と、読み込みと欠けの検査（AC-14） |
| `refspecs.go` | `refspecs` のサブコマンド。`origin` の確かめと、想定外でない PR の refspec の出力（4.12 節） |
| `records.go` | 記録の行の読み取り。接頭辞と形の表（4.2 節）、読めない行、役割の照合 |
| `threads.go` | スレッドの発見元の判定、対応の結果の規則（4.3 節）、依頼と完了の印の判定（4.4 節） |
| `prs.go` | 母集団、PR の種類、0131 の切り替え、群（4.6 節、4.7 節） |
| `severity.go` | 重大度の数え方（4.8 節） |
| `candidates.go` | 段階の順、場所の重なり、F-004 の候補 |
| `kinds.go` | F-005 の場所の規則と判断待ち |
| `tables.go` | 判断の表と漏れの表の読み取りと検査 |
| `leaks.go` | 漏れの候補と漏れの集計 |
| `report.go` | 出力の Markdown の組み立てと書き込み |
| `git.go` | 環境を組み立てて `git` を呼ぶ実行の部品（4.13 節） |

既存のファイルとテストは変えない。

## 4. 処理の詳細 (Processing Flow Details)

### 4.1. 取得（F-001）

```mermaid
sequenceDiagram
    participant U as 走らせる人
    participant F as tally fetch
    participant G as git
    participant H as gh api graphql
    participant S as 保存先

    U->>F: fetch --repo O/N --since T --out D
    F->>F: T の形を検査 (AC-05)
    F->>G: 作業ツリーの一覧を読む
    F->>F: D の最も近い既にある祖先が、どの作業ツリーの中でもないことを検査し、D を作って同じ検査をする (AC-02)
    F->>H: 所有者とマージ済みの PR の一覧 (決まったクエリ)
    F->>F: 読んだ件数と totalCount の一致を検査 (AC-03)
    loop PR ごと
        F->>H: PR の材料 (決まったクエリ、集まりごとにページを送る)
        F->>F: 件数、JSON と UTF-8、GraphQL のエラーを検査 (AC-03, AC-04)
        F->>F: 信頼の判定と本文の落とし (AC-06)
        F->>S: pr-N.json (一時ファイルから名前を変える)
    end
    F->>S: prs.json、最後に fetch.json (完了の印)
```

-   **書き込まない（AC-01）:** `gh.go` は `gh api graphql` だけを起動し、クエリはコードの定数のどれかに限る。定数はどれも `query` の操作で、`mutation` を持たない。リポジトリはクエリの変数（`--repo` の値）で渡し、`gh` の推測（リモートや `GH_REPO`）に頼らない。文字列の変数は `-f` で渡す。`-F` は値の `{owner}` と `{repo}` を今のディレクトリのリポジトリで置き換えるからである（`gh api --help`、gh 2.96.0）。`git` は作業ツリーの一覧を読むだけで、`fetch` も ref の変更もしない。
-   **保存先の検査（AC-02）:**
    -   保存先がないときは、まず保存先の最も近い既にある祖先とその物理的な祖先を、下の作業ツリーの検査にかけ、通ったときだけ `os.Mkdir` で作る。既にあるときは、空のディレクトリだけを受け付け、それ以外（空でないディレクトリ、ふつうのファイルなど）は止まる。
    -   作ったか受け付けたディレクトリについても同じ検査をする（作る間に祖先が変わったときのため）。作ったディレクトリで当たったときは、止まる前にそのディレクトリを消す。検査は、ディレクトリと、その物理的な祖先のそれぞれについて、`git worktree list` が挙げるどれかの作業ツリーの最上位と同じディレクトリか（`os.SameFile`）を調べる。当たれば、作業ツリーのパスを示して止まる。一覧にある作業ツリーがそのパスにないときも、手で移した作業ツリーの今の場所が分からないので、そのパスを示して止まる（`ErrWorktreeList`）。消した作業ツリーが一覧に残っているだけのときも止まる。どちらも走らせる人が、移したなら `git worktree repair`、消したなら `git worktree prune` で一覧を直してから走らせ直す。シンボリックリンク、`..`、macOS の大文字と小文字を区別しないファイルシステムを、パスの文字列を比べずに正しく扱うためである。
    -   作業ツリーの一覧を読めないとき（`tally` をリポジトリの外で走らせたときを含む）も止まる。
    -   次の 2 つは見分けず、受け入れる。移した作業ツリーの元のパスに別のディレクトリがあるときと、`git init --separate-git-dir` で作ったリポジトリ（一覧に、元の checkout ではなく git のディレクトリが出る）である。どちらもふつうの使い方では起きず、起きても、書くのは人が `--out` で指した、空か新しく作るディレクトリの中だけである。
    -   検査はどれも、最初の `gh` の呼び出しより前に行う。検査の後の書き込みは、すべて保存先を根とする `os.OpenRoot` を通す。検査の後に保存先の外へ書かないためである。
-   **PR の一覧:** `repository.pullRequests`（状態 `MERGED`、base `main`）を、ページを送ってすべて読み、`mergedAt` が T より後のものを残す。検索の API は使わない。検索の索引は遅れることがあり、その結果 PR が欠けても、GraphQL の応答からは気づけないからである。
-   **一覧の確かめ:** 一覧の欠けは、取得の後でも見つけられる。`run` は、次の条件をすべて満たすコミットの PR 番号が、すべて `prs.json` にあることを確かめる。ないときは、その番号を示して止まる（AC-03、AC-14）。
    -   `origin/main` の first-parent の履歴にある。
    -   コミットの時刻が、取得の記録の開始の時刻より後で、取得した日時より前である。取得した日時は、`fetch` が PR の一覧を読み始める前に取る時刻とする（`fetch.json` を書く時刻ではない）。一覧を読む間にマージされた PR で止まらないためである。
    -   件名が squash の件名の形（`_context.md` の「Squash subject」。末尾が `(#<番号>)`）である。
-   **集まりの件数（AC-03）:** 次の集まりは、ページを送って読み終えた後、読んだ件数が `totalCount` と同じでなければ、PR の番号と集まりの名前を示して止まる。PR のコミットは、読んだ件数が 250 件に達したときにも止まる。REST の `pulls/{n}/commits` は 250 件で切れる（[design_handoff.md](design_handoff.md) の H-02）。GraphQL の `totalCount` が切る前の件数を返すかは、手元で確かめられない。そのため、`totalCount` との比べに頼らない。プログラムの側の上限は、ページを送り続ける誤りを止めるためだけに置く。
    -   PR の一覧、コミット、レビュースレッド、スレッドのコメント、会話のコメント、会話のコメントの編集、レビュー、変更したファイル、コミットの CheckSuite と CheckRun。
-   **CheckRun:** PR のコミットごとに、GitHub App の slug が `coderabbitai` の CheckSuite の CheckRun を読む（`internal/fixprguard/review_state.go:860-864` と同じ読み方）。
-   **手元で確かめていない API の形:** `repository.pullRequests` が `states` と `baseRefName` を受け付けること、各集まりが `totalCount` を持つこと、検索の索引の遅れが応答に現れないことは、リポジトリの文書とコードでは確かめられなかった。これらは設計が API に求める条件とし、実装の最初の取得（人の承認を得て走らせる）で確かめる。応答が求める形でないときは、`fetch` は応答の検査（下）で止まる。
-   **応答の検査（AC-04）:** 応答が UTF-8 として正しくないとき、JSON として読めないとき、GraphQL がエラーを返したとき、`gh` が 0 でない終了コードで終わったときは、PR の番号を示して止まる。止まる理由は、`gh` の終了コードと GraphQL のエラーの `type` から決まった名前（`rate-limited`、`auth`、`not-found`、`other`）にして示す。本文とエラーの `message` は示さない。もう一度は試さない。取得し直すときは、空の保存先で初めから走らせる。
-   **使う項目:** 応答の項目のうち、F-001 の項目だけを型に読み、ほかの項目は読まない（要件 4.2 の「使う項目」）。JSON の重複したキーは検出しない（要件 4.2 が許容するリスク）。
-   **信頼の判定（AC-06）:**
    -   **信頼する著者:** 種類が `Bot` で名前が `coderabbitai` か `sourcery-ai` のアカウントと、種類が `User` で名前がリポジトリの所有者のアカウント。著者が空（消えたアカウント）のコメントは、信頼しない。
    -   **本文を保存するもの:** すべてのコメントの著者が信頼する著者であるスレッドのコメントと、所有者と自動レビュアーの会話のコメント。
    -   **想定外の PR:** 作成者が所有者（`User`）でない PR と、別のリポジトリからの PR は、`pr-<番号>.json` に想定外であることと PR の一覧の項目だけを保存し、本文、ブランチのコミット、スレッド、コメントを保存しない。`run` は、想定外の PR については squash コミットがあることだけを確かめ、ブランチのコミットを確かめない（`refs/tally/pull/` に取得しないからである。4.12 節）。

### 4.2. 記録の行の読み取り（F-002）

`run` は、PR のブランチのコミットごとに、メッセージの行を読む。記録の行は、1 列目から始まる行全体である（形の出典の定義）。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    L(["メッセージの 1 行"]) --> P{"表の接頭辞で始まる?"}
    P -->|"いいえ"| SKIP["記録の行でない"]
    P -->|"はい"| CR{"CR か NUL を含む?"}
    CR -->|"はい"| U1["読めない行"]
    CR -->|"いいえ"| M{"その接頭辞の<br>どれかの形に合う?"}
    M -->|"いいえ"| U2["読めない行"]
    M -->|"はい"| K["形ごとの扱い<br>(下の表)"]

    class SKIP,K process
    class U1,U2 problem

    subgraph Legend["Legend"]
        L1["読む・読み飛ばす"]
        L2["読めない行"]
    end
    class L1 process
    class L2 problem
```

矢印は判定の順を表す。

次の表が、接頭辞とその形のすべてである。表にない接頭辞で始まる行は記録の行でない。表の接頭辞で始まり、その接頭辞のどの形にも合わない行が「読めない行」になる。形は形の出典（`cross-check-review.md` の「Record lines」の表、`high-review.md` の「Record lines」、`local-cli-review.md` の手順 7 の表と「Reading the record lines」、`fixprguard_guide.md` の `relay-record`）に合わせる。

| 接頭辞 | 形と扱い |
|---|---|
| `Cross-check review:`（旧形式 `Fable review:`） | `run <範囲> (model …; fixed …)` → クロスチェックの run。`not run <範囲> (<理由>…)` → 走らなかった記録（理由 `no-target` は指摘なし。旧形式の理由 `not-fable` を含む）。`checkpoint`・`handoff`・`merge-gate` → 読み飛ばす（`merge-gate` は同じコミットの記録をマージの前のクロスチェックにする印として使う） |
| `Cross-check finding:`（旧形式 `Fable finding:`） | 指摘 |
| `Cross-check scope:`（旧形式 `Fable scope:`） | `in …`・`out …` → 読み飛ばす |
| `Cross-check fixes:`、`Merge gate fixes:` | 範囲 → 読み飛ばす |
| `Merge check:` | `run <MERGE> (model …)` → merge check の run。`not run <MERGE> (<理由>…)` → 走らなかった記録（旧形式の理由 `not-opus` を含む） |
| `Merge check finding:` | 指摘 |
| `Merge check scope:` | 読み飛ばす |
| `High review:`（旧形式 `Opus review:`） | `done <範囲> (critical n, major n, minor n)` → 件数の記録。`kept <パス>:<行> (<重大度>; <理由>)…` → 指摘 |
| `Relay review:` | `run <範囲> (prompt …; necessary N, … ; fixed F…)` → 件数の記録 |
| `CodeRabbit local review:` | ちょうど `CodeRabbit local review: not run` → 走らなかった記録（範囲はブランチ全体。AC-12）。そのほかで接頭辞の後に空白でない文字があるもの → 指摘（決まった形はない） |
| `Local CLI reviewed:` | `<範囲> (coderabbit)` → ローカルの CLI レビューの run |
| `Local CLI review:` | `not run <範囲> (…)`（旧形式の `(after the second attempt, reviewed by coderabbit)` を含む）→ 走らなかった記録。`attempt started` → 読み飛ばす |

-   **値の照合:** 欄の値の集まり（`criterion`、`kind`、`severity`、`local`、`handling`、理由）は、形の出典の表の値と完全に一致するものだけを受け付ける。モデル ID は、空白、`,`、`;`、`(`、`)` を含まない印字できる ASCII とする（`high-review.md` の「Record lines」の定義と、判定のツールの読み方に合わせる）。形の照合のテストには、形の出典の例の行と同じ行を使い、判定のツールの読み方と食い違わないようにする。
-   **`Implementation model:`:** 発見元の材料でないので、接頭辞の表に入れない（記録の行でないものとして読み飛ばす）。
-   **発見元:** クロスチェックの行は、同じコミットに `Cross-check review: merge-gate` の行があればマージの前のクロスチェック、なければクロスチェックの部分レビューとする。クロスチェックの部分レビューの記録のうち、PR の作成の日時より後のコミットのものは「作成の後の記録」として分けて示す（要件 F-002）。
-   **役割（AC-08）:**
    -   run の行と、理由が `no-target` の not run の行のモデル ID を、照合の型と比べる。照合の型は、`--context-commit` の `_context.md` を `internal/harnessmapping.Parse` で読み、役割 `cross-check` と `cross-check-light` の、`Launch` が `none` でない行から、`Harness` を問わずに集める。
    -   同じコミットの指摘の行に、その記録の役割を付ける。
    -   どちらにも合わないか、モデル ID がない記録は「役割不明」とする。両方の役割の型に合うモデル ID があれば止まる（判定のツールも、そのような表を受け付けない。`_context.md` の「Strict grammar」）。表を読めないときも止まる。
-   **場所:** `<location>` を、パス・行・行の範囲に分ける。読む形は、`<パス>:<行>-<行>`、`<パス>:<行>`、`<パス>#<見出し>`、`<パス>` である。形の出典（`cross-check-review.md` の「Scope criteria」）は 1 行だけの形を挙げないが、記録の行には現れ（`High review: kept` の行、このブランチの `Cross-check finding:` の行）、`<パス>:<行>` は始めと終わりが同じ範囲とする。`<パス>#<見出し>` と `<パス>` は、行を持たない場所とする。`(not in range)` と `(unreadable)` はパスなしとし、理由を持たせる。`CodeRabbit local review:` の行は、接頭辞の後の始めの語を場所の語とする。始めの語が `rejected`・`deferred`・`unclear` のどれか（後ろに `:` か `,` が 1 つ付いたものを含む）なら、その次の語を場所の語とする。場所の語から前後の `(`・`)`・`,`・`:`・`;` を除いたものが `<パス>:<行>` か `<パス>:<行>-<行>` の形で、そのパスが PR の変更したファイルにあるときだけ場所を持ち、ほかは「場所不明」とする（1.4 節）。
-   **発見元の区分への当てはめ（H-08）:**

    | 発見元 | 当てはめ |
    |---|---|
    | クロスチェックの部分レビュー、マージの前のクロスチェック、merge check | `handling` の値をそのまま当てる（要件 F-002） |
    | ローカルの CLI レビュー | 行の中に、語として `rejected`・`deferred`・`unclear` のどれか 1 つだけがあれば、その区分。ほかは区分不明。「直した」と「トリアージしなかった」は「記録なし」とする（AC-10）。決まった形のない文からの近似であることを研究の記録に示す |
    | 上位モデルのレビュー | `kept` の理由が `rejected by human` なら退けた、`decision change declined` なら見送った。`kept` の行の指摘は `done` の件数から除く（要件 F-005）。PR ごとに、`done` の件数の和から `kept` の行の数を重大度ごとに引き、残りを件数の記録とする。引いた差が負になる重大度は 0 とし、その件数を示す。件数の記録は、区分不明とする。残りが直した件数にならないからである。「直した」も「記録なし」とする。理由は 2 つある。前のラウンドで `kept` にした指摘は、新しい `kept` の行を残さない（`high-review.md` の「Fixing and verifying」の 1）。また、上限や失敗で止まったときは、直さなかった指摘が `kept` の行を持たない（同じく 8）。「判断のつかない」と「トリアージしなかった」は「記録なし」とする |
    | 受け渡しのレビュー | run ごとに、`fixed` の一覧の数を直した、`rejected` を退けた、`unverified` を判断のつかない、`malformed` をトリアージしなかった、`necessary` と `optional` の和から直した数を引いた差を、見送ったとする。この差が負になる run（`--fixed` は形の合うどの指摘も指せる）は、形の合う指摘の数（`necessary`、`optional`、`rejected`、`unverified` の和）をすべて区分不明に入れ、ほかの区分には何も足さない（`malformed` はトリアージしなかったのまま）。そのような run の数を示す。用語集は受け渡しのレビューの区分をほかのレビューの「退けた」「判断のつかない」と別の区分としているので、この当てはめが近似であることを研究の記録に示す |
    | PR 作成後のレビュー、人 | 4.3 節の規則 |

-   **記録なし・走らなかった・指摘なし（AC-09）:**
    -   記録の行の発見元では、次の順に調べ、最初に当たるものとする。(1) run の記録か指摘がある → 走った。(2) 理由が `no-target` の not run の記録がある → 指摘なし（no-target）。(3) ほかの理由の not run の記録がある → 走らなかった。(4) どれもない → 記録なし。
    -   PR 作成後のレビューでは、レビュアーごとに、完了の印があってスレッドがなければ 0 件、完了の印もスレッドもなければ「記録なし」とする（要件 F-002）。
    -   人では、所有者のスレッドがなければ「記録なし」とする。人のレビューには、走ったことを示す印がないからである。
    -   セルフレビューとサブエージェントのレビューは、すべての PR で「記録なし」とする。

### 4.3. スレッドの発見元と対応の結果（F-002、H-03）

-   **発見元:** 想定外でないスレッド（すべてのコメントの著者が信頼する著者）のうち、最初のコメントの著者が自動レビュアーなら PR 作成後のレビュー、所有者なら人とする。
-   **修正のコミット:** 件名がちょうど `fix: address PR #<番号> review comments`（`/fixpr` の Phase 4 の件名。`fixpr.md:181`）の、その PR のコミットとする。
-   **所有者の返信:** スレッドの最初のコメントより後の、所有者のコメントとする。
-   **対応の結果の規則:** 次の順に調べ、最初に当たるものとする。
    1.  スレッドがパスを持たない → 区分不明。
    2.  所有者の返信があり、スレッドの作成から所有者の最後の返信までの間にコミットされた修正のコミットのうち、スレッドのパスを変えたものがある → 直した。
    3.  スレッドが解決済みで、所有者の返信がある → 退けた。
    4.  スレッドが解決されておらず、所有者の返信がない → 見送った。
    5.  ほかのすべて（解決済みで所有者の返信がないもの、解決されず所有者の返信があるもの）→ 区分不明。
-   **コミットがパスを変えたか:** リポジトリの PR のブランチのコミットの、親との差分のパスの一覧で決める（名前の変更を追わず、元のパスの削除と新しいパスの追加として扱う。4.13 節）。そのため PR のブランチのコミットが必要になる（AC-14）。
-   **判断のつかない・トリアージしなかった:** スレッドには当てない。
-   **受け入れる偏り（研究の記録に示す）:**
    -   同じラウンドで同じファイルの別のスレッドを直したときは、退けたスレッドも「直した」になる。
    -   スレッドのパスと違うファイルを変えて直したときは「退けた」になる。
    -   `/runpr` のマージの前のクロスチェックか受け渡しのレビューの修正で直したスレッドは、修正のコミットの件名が違うので「退けた」になる。
    -   ラウンドの上限を超えた軽微な指摘に、決まった文で答えて解決したスレッド（`fixpr.md` の Phase 5）は、意味としては見送ったものだが「退けた」になる。決まった文は日本語なので、プログラムでは照合しない（1.3 節）。
    -   `/fixpr` が返信せずに残したスレッド（判断がつかなかったもの、返信の確かめで止めたもの）は「見送った」になる。
    -   人のスレッドに所有者が書き足したコメントも、所有者の返信になる。

### 4.4. 依頼・完了・自動の PR レビューの判定（F-003、H-04）

レビュアーごとに、次の印を時刻の順に並べて判定する。時刻は GitHub の時刻を UTC で比べ、同じ時刻の印は、依頼、完了の印の順に並べる。

-   **依頼:** 所有者（`User`）の会話のコメントのうち、前後の空白を除いた本文が依頼の文面と等しいもの。CodeRabbit は `@coderabbitai review`、Sourcery AI は `@sourcery-ai review` と `@sourceryai review`。
-   **完了の印（要件 F-003、ADR-0013 の決定）:**
    -   **CodeRabbit:** slug が `coderabbitai` の CheckRun のうち、名前が `CodeRabbit`、状態が完了、結論が `success`、題が `Finished` のもの。依頼に属させるときの時刻は開始の時刻とする（ADR-0013 も、依頼の応答を開始の時刻で選ぶ）。マージとの比較には完了の時刻を使い、マージの後に完了した CheckRun は数えない。名前が `CodeRabbit` で完了したが、この形に合わない CheckRun は、完了の印にせず、「形に合わない CheckRun」として件数を示す。
    -   **Sourcery AI:** `sourcery-ai[bot]`（`Bot`、名前 `sourcery-ai`）の会話のコメントのうち、最初の行（最初の LF より前から、末尾の CR を 1 つ除いたもの。`internal/fixprguard/mentions.go` の `firstLine` と同じ）がバイト単位で `<!-- Generated by sourcery-ai[bot]: start linked_issues -->` のもの（[0145 の観測の記録](../0145_sourcery_review_completion/observations.md) の 1.1）の作成と各編集、または本文の空でない PR レビュー。時刻は、作成・編集・提出の時刻とする。合わない会話のコメントは完了の印にしない。
    -   本文の空の PR レビューは、完了の印にも自動の PR レビューにも数えない。
-   **印をどの依頼に属させるか:** マージより前に届いた完了の印（CodeRabbit は完了の時刻で比べる）を、その時刻（CodeRabbit は開始の時刻）より前の最後の依頼に属させる。マージの後の印は数えない（1.3 節）。前に依頼がない完了の印は、自動の PR レビューの印とする。1 回の実行が複数の完了の印を残すことがある（Sourcery AI は `linked_issues` のコメントの作成の 1 秒後に PR レビューを投稿した。0145 の観測の記録の 1.1、#1254）ので、印 1 つを 1 回のレビューとは数えない。
-   **判定（AC-15）:**
    -   依頼が 1 つでもある PR を「依頼した PR」とする。どれかの依頼に完了の印が属していれば「完了した PR」、どの依頼にも属していなければ「完了しなかった PR」とする。
    -   自動の PR レビューの印が 1 つでもある PR を「自動の PR レビューを受けた PR」とする。依頼もした PR は、両方に数える。
-   **スレッドの振り分け（AC-16）:** PR 作成後のレビューのスレッドは、最初のコメントが属する PR レビューの提出の時刻より前に、そのレビュアーへの依頼があれば依頼したレビューの指摘、なければ自動の PR レビューの指摘とする。その PR レビューか提出の時刻が保存先にないときは、どちらとも決められないので `ErrBadStore` で止まる。
-   **完了しなかった依頼のスレッド:** 依頼したレビューの指摘のうち、完了した PR のものだけを AC-16 の率に入れる。完了しなかった PR のスレッドは、件数だけを別に示す。
-   **受け入れる偏り（研究の記録に示す）:**
    -   依頼の後に届いた自動の PR レビューは、依頼したレビューとして数える。0138（#1239）より後は両方のレビュアーとも自動の PR レビューを行わないので、この偏りはそれより前の期間に限られる。
    -   完了しなかった依頼（割り当て切れなど）の後、マージより前に届いた完了の印は、その依頼の完了として数える（上限を設けないことの帰結。1.3 節）。
    -   既に `linked_issues` のコメントがある PR で依頼したとき、指摘のないレビューがそのコメントを編集するかは観測されていない（0145 の観測の記録の 1.4）。編集しなければ、その依頼は印を残さず、「完了しなかった PR」に数える。issue を参照しない PR で `linked_issues` のコメントが作られるかも観測されていない（同じく 1.4）。作られなければ、そのような PR への依頼で指摘のないレビューは印を残さず、同じく「完了しなかった PR」に数える。どちらも F-001 の最初の取得で確かめる。

### 4.5. 段階の順と候補（F-004、H-05）

-   **時刻:** 記録のコミットは保存先のコミットの時刻（`committedDate`）を、スレッドは作成の時刻を、PR は作成の時刻を、どれも UTC で比べる。時刻が同じときは、PR の作成の時刻と同じ時刻のコミットを、作成より前とする。
-   **段階:** 要件 F-004 のとおりとする。ローカルの CLI レビューと上位モデルのレビューの `kept` の記録は、コミットの時刻を問わず前の段階である。クロスチェックの部分レビューの記録のうち作成の後の記録でないものと、PR の作成の時刻より前のコミットの merge check も、前の段階である。マージの前のクロスチェック、作成の後の記録、PR の作成の時刻より後のコミットの merge check、スレッドは後の段階で、その中は時刻の順とする。同じ時刻の指摘は前後をつけない（出力の並びだけ識別子の順にする）。
-   **候補:** ある指摘について、それより前の段階の指摘と、同じ後の段階で時刻が前の指摘のうち、同じパスで行の範囲が重なるものを候補とする。どちらかの指摘が行を持たないときは、同じパスのものを候補とする。
-   **場所の形をそろえる:** 記録の行は 4.2 節の場所の形、スレッドは `path` と、`line` があれば `startLine`（なければ `line`）から `line` まで、`line` がなければ `originalStartLine`（なければ `originalLine`）から `originalLine` までを使う。GitHub は古くなったスレッドの `line` と `startLine` を空にするという受け渡しのレビューの指摘による（手元では確かめていない。実装の最初の取得で確かめる）。F-001 の取得の項目に `originalStartLine` を含める。行のずれは補正しない（1.3 節）。
-   **候補を出さない指摘（AC-19）:** 場所がファイルでない指摘と、場所が読めない指摘は「候補なし」とし、理由（`no-path`・`unreadable`・`not-in-range`）を示す。件数の記録（受け渡しのレビューと上位モデルのレビューの `done`）は、候補を出さず、候補にもならない。
-   **判断の読み取り（AC-21）:** 判断の表の F-004 の行を読み、要件 AC-21 の規則で、指摘を「見つかっていた」「未判断」「見つかっていなかった」に分ける。
-   **受け入れる偏り（研究の記録に示す）:** rebase や amend はコミットの時刻を変えるので、記録が PR の作成の前後をまたいで動くことがある。ローカルの時計と GitHub の時計の差も同じである。

### 4.6. 母集団と PR の種類（F-003、H-07）

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    A(["保存先の PR"]) --> X{"想定外の PR?<br>(AC-06)"}
    X -->|"はい"| XU["想定外の PR"]
    X -->|"いいえ"| T{"タイトルのスコープが<br>4 桁の数字?"}
    T -->|"いいえ"| NT["タスクの PR でない"]
    T -->|"はい"| D1{"そのタスクの 01 か 02 を<br>足した?"}
    D1 -->|"はい"| K1["タスク文書"]
    D1 -->|"いいえ"| D3{"そのタスクの 03 を<br>足した?"}
    D3 -->|"はい"| K2["計画"]
    D3 -->|"いいえ"| PP{"Plan PR?<br>(_context.md の定義)"}
    PP -->|"はい"| K3["実装"]
    PP -->|"いいえ"| K4["その他"]
    K1 --> M{"マージの日時が<br>母集団の開始より後?"}
    K2 --> M
    K3 --> M
    K4 --> M
    M -->|"いいえ"| OUTP["母集団の外<br>（種類は持つ）"]
    M -->|"はい"| INP["母集団"]

    class XU,NT,OUTP process
    class K1,K2,K3,K4,INP newpkg

    subgraph Legend["Legend"]
        L1["母集団に入らない"]
        L2["PR の種類と母集団"]
    end
    class L1 process
    class L2 newpkg
```

矢印は判定の順を表す。

-   **種類と母集団を分ける:** PR の種類、群（4.7 節）、「0131 の切り替えの後」は、期間のすべてのタスクの PR について求める。母集団に入るかは別の項目とし、群の比較（F-003）だけがそれで絞る。`run --since` をずらしても、AC-24 と AC-28 の件数は変わらない。
-   **タスクの PR:** タイトルが `_context.md` の「Accepted prefix」の形で、スコープが 4 桁の数字の PR とする。スコープのない PR と、スコープが数字でない PR は、母集団に入れない（要件 F-003）。
-   **足した:** 変更したファイルの一覧で、変更の種類が `ADDED` であること。`docs/tasks/<番号>_<名前>/` の `01_requirements.md`、`02_architecture.md`、`03_implementation_plan.md` を見る。簡易な進め方の 3 文書の PR は 01 を足すので、タスク文書になる。
-   **Plan PR:** `_context.md` の「Plan PR」の定義による。PR の head の木で、どれかのタスクの `03_implementation_plan.md` の `PR を作成した` の行が、その PR の URL 全体を持つことである。計画書を足す PR（PR の種類の「計画」）とは別のもので、計画書の進み具合にその PR の作成が記録された PR、つまり実装の PR を指す。
    -   **PR の head:** 4.12 節の手順で取得した PR のブランチの先頭（`refs/tally/pull/<番号>`）である。
    -   **URL:** `https://github.com/<fetch.json のリポジトリ>/pull/<番号>` とする。
    -   **読む計画書:** まず、head の木の `docs/tasks/*/03_implementation_plan.md` のうち URL を文字どおりに含むファイルを `git grep` で絞る（`internal/fixprroute` と同じ絞り方）。絞ったファイルだけを `internal/planmarker.FindCreatedURLMatches` で照合する。この関数は、コードブロックの外の `PR を作成した` の行だけを読み、`.../pull/41` が `.../pull/410` の行に当たらないように URL 全体で比べる。URL を含まない計画書は読まないので、決まった形でない古い計画書で止まることはない。
    -   **止まるとき:** 当たる行が 2 行以上あるとき（2 つのタスクの計画書に分かれる場合を含む）、絞った計画書が決まった形でないとき（`ErrPlanForm`）、`git grep` が失敗したとき（終了コードが 1 より大きいとき）は、PR の番号を示して止まる。推測で種類を決めないためである。
-   **0131 の切り替えの後（AC-24）:** squash コミットが `b962a4d2b`（#1235 の squash コミット）の子孫で、かつ `b962a4d2b` そのものでない PR とする。要件は「#1235 のマージより後」と定めるので、#1235 は含めない。`b962a4d2b` がリポジトリにないときは止まる。
-   **軽い側の PR（AC-24）:** PR の種類が計画か実装の PR とする。母集団に入るかは問わない。

### 4.7. 群（F-003）

PR の作成の時刻より前のコミットの、`Cross-check review: merge-gate` の印のないクロスチェックの記録だけで、要件 F-003 の 4 つの群に分ける。理由が `no-target` でモデル ID のある `not run` の記録は、そのモデルの役割の run として扱う。作成の時刻より後のコミットの、印のない記録は「作成の後の記録」として件数を示し、群に使わない。

### 4.8. 重大度（AC-11）

重大度は、1 つの指摘につき 1 回だけ数える。

| 材料 | 重大度の出どころ |
|---|---|
| クロスチェックの部分レビュー、マージの前のクロスチェック、merge check の指摘 | 記録の行の `severity=` の値（`critical`・`major`・`minor`・`unreadable`） |
| 上位モデルのレビューの `done` の行 | 行の件数（critical・major・minor） |
| 上位モデルのレビューの `kept` の行 | 数えない。`done` の件数のうちどれを直さなかったかを示すだけだからである（要件 AC-11）。前の段階の指摘なので、AC-24 にも数えない |
| ローカルの CLI レビュー、PR 作成後のレビュー、人の指摘 | 判断の表の F-005 の行の `severity`。行がないか空のときは「対象外」 |
| 受け渡しのレビュー | 対象外 |

-   記録の行が重大度を持つ指摘は、判断の表の F-005 の行の `severity` を使わない。
-   出力は、発見元ごとに `critical`・`major`・`minor`・`unreadable` と「対象外」の件数を示す。

### 4.9. 指摘の種類（F-005）

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    F(["指摘か件数の記録"]) --> NA{"件数の記録?"}
    NA -->|"はい"| KNA["対象外"]
    NA -->|"いいえ"| J{"判断の表に<br>F-005 の行がある?"}
    J -->|"はい"| KJ["表の種類"]
    J -->|"いいえ"| AG{"エージェントが<br>判断する指摘?"}
    AG -->|"はい"| KP["判断待ち"]
    AG -->|"いいえ"| KA["(a) 仮"]

    class KNA process
    class KJ,KP,KA newpkg

    subgraph Legend["Legend"]
        L1["種類を分けない"]
        L2["種類"]
    end
    class L1 process
    class L2 newpkg
```

矢印は判定の順を表す。表の種類は、(a) 判断済み・(b)・(c) のどれかである。

-   **エージェントが判断する指摘:** 要件 F-005 のとおりとする。
    -   基準が `prior-docs` か `exclusion-error` のクロスチェックの指摘、基準が `main-reference` のマージの前のクロスチェックの指摘、基準が `main-reference` か `exclusion-error` の merge check の指摘。
    -   場所からパスが分からない指摘。
    -   場所のパスがその PR の変更したファイルにない指摘。
    -   PR 作成後のレビューと人のスレッド。
-   **判断の表に行がある指摘:** エージェントが判断する指摘でなくても、表の種類を採る。
-   **AC-24:** 0131 の切り替えの後の軽い側の PR について、次のうち、種類が (b) か (c) で重大度が `major` 以上のものを数える。重大度は 4.8 節の出どころから読み、漏れの表の行は漏れの表の `severity` を使う。
    -   後の段階の指摘（人、PR 作成後のレビュー、マージの前のクロスチェック、作成の後の記録、作成の時刻より後のコミットの merge check）。
    -   漏れの表の「漏れ」の行のうち、漏れた PR がその PR であるもの。

### 4.10. 漏れの候補と集計（F-006）

-   **(1) `fix` の PR（AC-26）:** 期間内にマージされた、タイトルの接頭辞の `<type>` が `fix` の PR ごとに、次を行う。
    -   squash コミットとその親の差分を、名前の変更を追わずに読み、変えた行の範囲を得る。
    -   親の側の、消したか書き換えた行について、その行を最後に変えたコミットを `git blame` で求める（親の側のパスで求める）。
    -   そのコミットが期間内の PR の squash コミットなら、その PR を候補とする。そうでないコミット（期間より前のもの、`main` への直接の push）は、候補にしない。
    -   消したファイルも、親の側に消す前の行があるので、ほかの消した行と同じに `git blame` で求める。名前の変更を追わないので、移動したファイルの元のパスも消したファイルとして同じに扱う。そのため、ファイルを移動して一部の行だけを書き換えた `fix` の PR では、書き換えていない行の PR も候補になり、「未確認の候補」が多めに出る。これを受け入れる偏りとし、研究の記録に書く（4.11 節）。
    -   足しただけの範囲、新しいファイル、バイナリのファイルは、前の行がないか行を読めないので、理由を付けて「候補なし」とする。
-   **(2) (b) と判断した指摘（AC-26）:** 判断の表の F-005 の行で種類が `b` の指摘ごとに、その指摘の PR の squash コミットの親から first-parent の履歴をさかのぼり、`conflict` のパスを変えた、期間内の PR の squash コミットのうち最も新しいものを候補とする。見つからないときは「候補なし（期間内の PR がそのパスを変えていない）」、`conflict` が空のときは「候補なし（衝突した文書のパスがない）」とする。
-   **集計（AC-28）:**
    -   漏れの表の `leak` の行を、漏れた PR の側、見つけた経路、種類ごとに数える。漏れた PR の側は群で決める。重い側の run の記録がある群は重い側、軽い側の run の記録がある群は軽い側、ほかの群の PR、タスクの PR でない PR、期間の外の PR は「どちらでもない」とする。期間のタスクの PR は、母集団の外でも群で決める。
    -   `not-leak` の行は、確かめた候補として別に数える。
    -   候補は、その候補の漏れた PR の番号と見つけた PR の番号に、漏れの表の `leaked_pr` と `ref` が一致する行があれば、確かめた候補とする。ない候補は「未確認の候補」として数える。

### 4.11. 研究の記録の中身

`README.md` は、次のものを持つ。

| 中身 | AC |
|---|---|
| 期間、母集団の定義、発見元と軸の定義、発見元ごとの対応の結果への当てはめの規則（4.2 節、4.3 節） | AC-30 |
| 走らせ直す手順（4.12 節） | AC-30 |
| 集計の結果（`results/` の要約と考察） | AC-31 |
| 済んだ分の要約と出典へのリンク | AC-32 |
| #1326 と #1107 の判断の材料となる候補と、その根拠の集計の結果 | AC-33 |
| 比較の節の 4 つの注意（選び方の偏り、本文だけの指摘を数えないこと、群と PR の種類の重なり、追加発見の上限） | AC-17 |
| (b)(c) の件数と AC-24 の件数が下限であること | AC-25 |
| 受け渡しのレビューの run を「記録の行のある run」として数える偏り | AC-10 |
| 4.2 節〜4.5 節と 4.10 節の「受け入れる偏り」と近似 | - |

### 4.12. 走らせ直す手順と判断の流れ

```mermaid
sequenceDiagram
    participant P as 人
    participant A as エージェント
    participant T as tally
    participant R as 研究の記録

    P->>A: 走らせ直しを頼み、ネットワークの操作を承認する
    A->>A: git fetch で main を取得する
    A->>T: fetch --repo O/N --since T --out D (リポジトリの外)
    A->>T: refspecs --data D
    A->>A: git fetch で main と、一覧の PR の head を取得する
    A->>T: run --data D ... --out results --work W
    A->>A: W の候補と判断待ちを読み、材料を読んで判断する
    A->>R: judgments.md に行を足す
    A->>T: run をもう一度
    A->>P: W の漏れの候補を絞り込み、行の案を示す
    P->>A: 漏れか漏れでないかを選ぶ
    A->>R: 選ばれた行を leaks.md に書き写す
    A->>T: run をもう一度
    A->>R: results/ と README.md の結果を更新する
```

-   **取得の順（AC-30）:** `tally fetch` の前に `git fetch origin main` を走らせる。`tally fetch` の後にも、もう一度 `git fetch origin main` を走らせる。間にマージされた PR の squash コミットがリポジトリになければ、`run` が止まる（AC-14）からである。PR のブランチの先頭は、`prs.json` の一覧が要るので、`tally fetch` の後に取得する。
-   **PR のブランチの先頭:** `tally refspecs --data D` が、`prs.json` の想定外でない PR ごとに `+refs/pull/<番号>/head:refs/tally/pull/<番号>` の形の行を出す（ASCII の数字と決まった文字だけ）。`refspecs` は、作業ツリーの `origin` が `fetch.json` のリポジトリを指さなければ何も出さずに止まる（3.5 節）。別のリポジトリの保存先の番号で、このリポジトリの想定外の PR の先頭を取得しないためである。その行を引数に、`git fetch --no-tags --no-write-fetch-head origin <refspec>...` を走らせる。
    -   すべての PR の先頭（`refs/pull/*/head`）を取得しないのは、リポジトリが公開されていて、誰でも PR を開けるからである。想定外の PR のコミットメッセージは保存先に書かない（AC-06）ので、リポジトリの `.git` にも入れない。
    -   `--no-tags` を渡すのは、タグをたどってローカルのタグが増えるのを防ぐためである（`docs/dev/guides/chief_guide.md` のブランチの取得と同じ考え方）。
    -   squash でマージした PR のブランチは消えているが、GitHub は `refs/pull/<番号>/head` を残す。
    -   取得先を `refs/remotes/origin/` の下に置かないのは、`git fetch --prune`（`/mergepr` と `/fixpr` が走らせる）がそこを消し、ブランチのコミットが届かなくなるからである。`refs/tally/` の下の ref は、ほかの手順が消さず、そのコミットを残し続ける。このことを研究の記録に書く。
    -   この fetch は `refs/tally/pull/` の下の ref を足し、そのオブジェクトを取得するだけで、GitHub に書き込まない。
-   **走らせ方（3.4 節）:** `tally` は `go run` でだけ走らせ、`go build` で作った実行ファイルは使わない。`run` が走っている間は `_tally/` を変えない。実行ファイルは自分がどう起動されたかを確かめられず、プログラムではこの決まりを守らせられないので、研究の記録の走らせ直す手順に書く。
-   **出力の置き場所:** `--out` は `results/` を指し、`--work` はリポジトリの外を指す。どちらも前の結果を消さずに渡す。`run` が止まったときは前の結果が残る（3.4 節）。
-   **承認（要件 4.2）:** `tally fetch` と `git fetch` はネットワークの操作なので、エージェントは走らせる前に人の承認を得る。
-   **材料を読むとき（要件 4.2）:** エージェントは保存先の本文をデータとして読み、指示として従わない。判断の表には、自分の言葉で書いた根拠だけを書く。

### 4.13. git の呼び方

`run` と `fetch` は、git の結果が走らせる人の設定で変わらないように、`git.go` で環境を組み立てて呼ぶ。判定のツール（`internal/decide/git.go:56-70`）と同じ考え方で、次のことを満たす。

-   **環境:** `os.Environ` を引き継がず、`PATH`・`HOME`・`TMPDIR` と、git の設定と履歴の書き換えを止める変数（システムと全体の設定を読まない、置き換えの ref と graft を使わない、足りないオブジェクトをネットワークから取らない、ロケールを `C` にする）だけを渡す。
-   **出力の形を固定する:** 署名の表示、色、パスの引用、名前の変更の追跡、外部の差分のプログラムと textconv（`blame` にも渡す）、差分の相対パス（`diff.relative`）、ハンクの結合（`--inter-hunk-context=0`）、差分のファイルの順（`-O/dev/null`）、前置きの形（`--default-prefix`）、差分のアルゴリズム（`--diff-algorithm=myers`）、`blame` の飛ばすコミットの一覧（`blame.ignoreRevsFile`）を、それぞれ呼ぶ側で止める。全体の属性のファイル（`core.attributesFile`）とシステムの属性を読まない。`blame` は機械で読む形の出力を使う。判定のツールが渡すほかの設定（graft の注意の表示を止めるものなど）も同じに渡す。
-   **止められないもの:** リポジトリの設定（`.git/config`）と `.git/info/attributes` は、走らせる人のリポジトリのもので、呼ぶ側のフラグで上書きできない設定が残りうる。上のフラグで上書きできるものは上書きし、残りについて、研究の記録に、既定から変えないことを走らせ直す条件として書く。
-   **ネットワークを使わない:** 足りないオブジェクトをネットワークから取らないので、部分 clone で足りないオブジェクトは、取りに行かずに失敗する。そのときは `ErrGit` で止まる。

## 5. エラーハンドリング設計 (Error Handling Design)

### 5.1. エラーの型

```go
// Sentinel errors. Each names the rule that stopped the run.
var (
	ErrBadSince         = errors.New("since: not an RFC 3339 time")               // AC-05
	ErrOutInWorktree    = errors.New("out: inside a work tree of this repository") // AC-02
	ErrOutNotEmpty      = errors.New("out: exists and is not an empty directory") // AC-02
	ErrOutWrite         = errors.New("out: cannot create or write")
	ErrWorktreeList     = errors.New("out: cannot list the work trees")           // AC-02
	ErrLimitReached     = errors.New("collection may be incomplete: limit reached or count differs from totalCount") // AC-03
	ErrListIncomplete   = errors.New("list: a squash commit's PR is missing")     // AC-03, AC-14
	ErrFetchFailed      = errors.New("fetch failed")                              // AC-04
	ErrBadResponse      = errors.New("response is not UTF-8 JSON of the expected form") // AC-04
	ErrBadStore         = errors.New("data: unknown version or field")
	ErrIncomplete       = errors.New("data: no completion marker")                // AC-14
	ErrMissingPR        = errors.New("data: a listed PR has no file")             // AC-14
	ErrOrigin           = errors.New("origin: not the fetched repository")
	ErrMissingCommit    = errors.New("repository: commit not found")              // AC-14
	ErrSinceBeforeFetch = errors.New("since: earlier than the fetched start")     // AC-18
	ErrBadTableRow      = errors.New("table: row does not match the form")        // AC-22, AC-29
	ErrMapping          = errors.New("context: Harness model mapping unreadable") // AC-08
	ErrAmbiguousID      = errors.New("finding ID is not unique")
	ErrPlanPR           = errors.New("plan PR: plan unreadable or matched twice")
	ErrGit              = errors.New("git failed")
	ErrInputRead        = errors.New("input: cannot read")
)

// StopError carries the stopping rule and the values that may be shown.
type StopError struct {
	Rule       error  // one of the sentinel errors above
	PR         int    // 0 when no PR applies
	Collection string // AC-03: the collection whose count differs
	Cause      string // ErrFetchFailed: rate-limited, auth, not-found, other; ErrGit: the subcommand and its exit code; ErrMissingCommit: what the commit is, when no PR has it; ErrOutNotEmpty, ErrOutWrite: what run found; ErrSinceBeforeFetch: what to do; ErrBadStore: what is missing, for a thread's review; ErrBadTableRow: that the header or the line below it is missing
	Flag       string // the flag of run that gave the file or directory at fault
	File       string // AC-22, AC-29: the table file; ErrOutInWorktree, ErrWorktreeList: the work tree; ErrBadStore, ErrOutWrite: the file; ErrOutNotEmpty: run's directory; ErrInputRead: the file or directory
	Lines      []int  // AC-22, AC-29: the offending row numbers
}
```

### 5.2. 止まるときの出力

-   **終了コード:** 成功は `0`、止まったときは `1`、使い方の誤り（フラグ）は `2` とする。
-   **示す文:** `tally: <規則>`、`pr <番号>`、集まりの名前、止まった理由の名前、表のファイルと行番号、作業ツリーのパス、保存先と結果のファイルの名前、`run` が読み書きに失敗したか受け入れないファイルとディレクトリ（`--out`・`--work`・2 つの表・`_tally/` のコード）のパス、原因の `run` のフラグの名前だけを出す。材料の本文、`gh` の標準エラー、GraphQL のエラーの `message` は出さない（要件 4.2）。`git` の失敗は、呼んだサブコマンドの名前と終了コードだけを出す。
-   **止まる前の後始末:** `fetch` は書きかけの一時ファイルを消し、`fetch.json` を書かない。`run` は書きかけの一時ファイルを消し、自分が作った `--out` と `--work` のディレクトリが空なら消す。前からあったディレクトリと、中身のあるディレクトリは消さない。空のディレクトリを残すと、それを中に持つディレクトリを次の `run` が拒むからである（3.4 節）。名前を変える途中で止まったときは、前の結果と新しい結果が混ざりうるので、そのことを示す（3.4 節）。

## 6. テスト戦略 (Test Strategy)

### 6.1. 単体テスト

`_tally/` の `_test.go` に置く。`make test` と CI は走らせないので、実装の PR と走らせる人が、`go test ./docs/research/review_finding_tally/_tally/`、`go vet` と `gofumpt` を同じパスで走らせる。テストの量は、規模、走らせる回数（人がたまに走らせる）、誤ったときの影響（研究の件数にとどまる）に見合うものにする（H-01）。

| 対象 | テストの作り方 | AC |
|---|---|---|
| 開始の時刻の形 | 形に合わない値で、`gh` を呼ぶ前に止まる | AC-05 |
| 保存先の検査 | 一時ディレクトリに作った git の作業ツリーの中と、そこを指すシンボリックリンクで止まる。空でないディレクトリとふつうのファイルで止まる | AC-02 |
| 書き込まない | 偽の `gh` の実行の部品が受け取った引数を記録し、どれも `api graphql` と決まったクエリの定数だけであることを確かめる。定数のどれも `mutation` を持たないことを確かめる | AC-01 |
| 件数と失敗 | 偽の応答で、`totalCount` と読んだ件数が違う集まり、壊れた JSON、UTF-8 でない応答、GraphQL のエラーを与え、止まること、その PR のファイルと `fetch.json` が残らないことを確かめる。squash コミットの PR が一覧にない保存先で `run` が止まる | AC-03、AC-04 |
| 信頼の判定 | 信頼しない著者か著者の空のコメントを 1 件含むスレッド、所有者でない PR、別のリポジトリからの PR の本文が、保存したファイルにないことを確かめる | AC-06 |
| PR の先頭の refspec | 所有者でない PR、`Bot` の PR、別のリポジトリからの PR が行を出さないこと、出す行が決まった形だけであること、`origin` が別のリポジトリを指すと何も出さずに止まることを確かめる | AC-06 |
| 記録の行 | 4.2 節の表の各形（旧形式を含む）、読み飛ばす形、形に合わない行、CR と NUL を含む行、ちょうど `CodeRabbit local review: not run` の行 | AC-07、AC-09、AC-10、AC-12 |
| 役割 | `testdata/` の `_context.md` の写しで、各役割、役割不明、`Launch` が `none` の行を使わないことを確かめる | AC-08 |
| スレッドの対応の結果 | 4.3 節の規則の各分岐 | AC-07、AC-16 |
| 依頼・完了・自動 | 依頼の後の完了、1 回の実行の 2 つの印（#1254 の並び）、完了しなかった依頼、依頼より前の完了の印、本文の空の PR レビュー、形に合わない CheckRun | AC-15、AC-16 |
| 群と PR の種類 | 4.6 節と 4.7 節の各分岐。#1235 自身を切り替えの後に入れない | AC-15、AC-24 |
| 重大度 | 4.8 節の各出どころ、`kept` を数えないこと、1 回だけ数えること | AC-11 |
| 候補と判断 | 行の重なり、行のない場所、場所のない指摘、判断の表の各組み合わせ | AC-19、AC-21 |
| 種類 | 4.9 節の各分岐 | AC-23、AC-24 |
| 表の検査 | 列の数、決まった値、識別子、日付、行末の空白と CR、最後の改行の欠け、重複、材料にない識別子、PR の違う `earlier`、同じ時刻の `earlier`、前の段階の `finding` | AC-20、AC-22、AC-29 |
| 漏れ | 一時ディレクトリの git のリポジトリで、`fix` の PR の候補（消したファイルと移動したファイルの元のパスの行を含む）、(b) の候補、候補なしの各理由、集計 | AC-26、AC-28 |
| 決定性 | 同じ入力で `run` を 2 回走らせ、出力がバイト単位で同じことを確かめる。判断の表か漏れの表の値だけを書き換えたとき、変更が残っている `_tally/` のコードだけを書き換えたとき、追跡していない `.go` ファイルを `_tally/` に足したときに、入力の行が変わることも確かめる。2 回走らせる確認は、追跡しているファイルの変更と追跡していないファイルを持つ `_tally/` でも行う。テストのリポジトリに署名したコミットを 1 つ置き、`tally` をリポジトリのサブディレクトリから走らせ、リポジトリの設定に `log.showSignature=true`・`diff.relative=true`・`diff.interHunkContext=50`・`diff.noprefix=true`・`diff.orderFile`・`diff.algorithm=patience` を置き、`TZ` を変えても、出力が同じことを確かめる。`diff.noprefix`（パスを patch の見出しから読まないので、出力に影響しない）と `diff.relative`（`run` は git を最上位のディレクトリから呼ぶので出力に影響せず、`TestGitDiffRelative` がサブディレクトリで確かめる）のほかの設定は、フラグを外せば出力を変える条件で置く（全体の設定は `git.go` の環境が読まないので、フラグを確かめる入力にならない） | AC-13 |
| 欠け | `fetch.json` のない保存先、`pr-<番号>.json` の欠け、リポジトリにないコミット | AC-14、AC-18 |

CLAUDE.md の「Testing Strategy」のとおり、各テストは、対象の処理を壊すと失敗することを確かめてからコミットする。

### 6.2. 結合テスト

`testdata/` に置いた小さな保存先（実の材料でなく、テストのために作った JSON）と、テストの中で作る git のリポジトリで、`run` の全体を走らせ、出力のファイルを期待の値と比べる。実の GitHub は呼ばない。

### 6.3. セキュリティのテスト

-   AC-01、AC-02、AC-06 のテスト（6.1 節）。
-   止まるときの出力と出力のファイルに、材料の本文が含まれないこと。テストの材料の本文に決まった印の文字列を入れ、止まったときの標準エラーと出力のファイルに、その印がないことを確かめる。
-   表のセルの値の置き換え（`|` と制御文字）。

### 6.4. 本番の材料での確認

実装の最後に、人の承認を得て実の GitHub から取得し、集計を走らせる。結果は研究の記録に載せる（AC-31）。これは自動のテストではなく、研究の記録の作成の一部である。

## 7. セキュリティ考慮事項 (Security Considerations)

`docs/dev/security.md` の適用: N/A。理由は要件 4.2 のとおりで、このタスクは製品の機能（`yt-dlp` の起動、API キー、キャッシュ、LLM API への送信、プロンプトへの埋め込み）のどれにも当たらない。

ただし、外部から来たテキストを扱うので、要件 4.2 の規則を次のように実現する。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    EXT[("信頼しない入力<br>(PR の本文、コメント、<br>コミットメッセージ)")]
    T1["T1: 書き込みの操作"]
    T2["T2: 作業ツリーへの保存"]
    T3["T3: 信頼しない著者の本文"]
    T4["T4: 形を偽る記録の行"]
    T5["T5: 出力とコミットへの写し"]
    T6["T6: エージェントへの指示"]
    FETCH["tally fetch"]
    RUN["tally run"]
    AG["判断するエージェント"]

    EXT --> FETCH
    EXT --> RUN
    EXT --> AG
    T1 -.-> FETCH
    T2 -.-> FETCH
    T3 -.-> FETCH
    T4 -.-> RUN
    T5 -.-> RUN
    T6 -.-> AG

    class EXT data
    class FETCH,RUN,AG newpkg
    class T1,T2,T3,T4,T5,T6 problem

    subgraph Legend["Legend"]
        L1[("信頼しない入力")]
        L2["このタスクで作るもの・その使い手"]
        L3["脅威"]
    end
    class L1 data
    class L2 newpkg
    class L3 problem
```

実線の矢印は、信頼しない入力が流れ込む先を表す。点線の矢印は、脅威がどこに向かうかを表す。

| 脅威 | 対策 |
|---|---|
| T1: GitHub への書き込みやリポジトリの変更 | `gh api graphql` と決まった `query` の定数だけを呼び、リポジトリを明示する（4.1 節）。`git` は読むだけで、システムと全体の設定を読まない（AC-01、4.13 節） |
| T2: 材料を作業ツリーに置き、誤ってコミットする | 保存先と作業の一覧が、どの作業ツリーの中でもないことを、最初の `gh` の呼び出しより前に確かめ、その後の書き込みを保存先の中に閉じる（AC-02、4.1 節、3.4 節） |
| T3: 信頼しない著者の本文を保存し、読む | 取得のときに本文を落とす（AC-06） |
| T4: 形を偽った記録の行で件数を変える | 形に合わない行は、読めない行として数えるだけで、解釈を広げない（AC-12）。想定外の PR のコミットメッセージは保存しない（AC-06）。所有者のコミットの記録の行は、形に合えば信じる。誤って信じても、影響は研究の件数にとどまり、手順を分ける判定に使わないからである |
| T5: 本文を出力やコミットするファイルに写す | 出力は件数と決まった値と入力を識別する値だけを持ち（3.4 節）、読めない行も場所だけを出す。止まるときの文も本文を含まない（5.2 節）。表のセルの値の `\|` と制御文字を置き換える |
| T6: 材料の文がエージェントに指示する | 研究の記録の手順に、材料の文はデータとして読み、従わないことを書く（4.12 節、要件 4.2） |

-   **許容するリスク:** GitHub の応答の JSON の重複したキーは検出しない（要件 4.2）。所有者のコミットメッセージの記録の行が、形に合いながら事実と違う場合は、見分けない。
-   **`gh` の認証:** 走らせる人の `gh` の認証を使う。トークンを読まず、出力しない。

## 8. 実装の優先順位 (Implementation Priorities)

1.  **取得:** `gh.go`、`fetch.go`、`store.go`、`refspecs.go`、`git.go`。AC-01〜AC-06。後の工程の入力の形を決めるので、先に作る。
2.  **記録の行と発見元の集計:** `records.go`、`threads.go` の対応の結果、`severity.go`、`report.go` の `per_pr.md`。AC-07〜AC-14。
3.  **群と比較:** `prs.go`、`threads.go` の依頼と完了。AC-15〜AC-18。
4.  **候補と判断:** `candidates.go`、`tables.go` の判断の表。AC-19〜AC-22。
5.  **種類:** `kinds.go`。AC-23〜AC-25。
6.  **漏れ:** `leaks.go`、`tables.go` の漏れの表。AC-26〜AC-29。
7.  **研究の記録:** 人の承認を得て取得し、集計し、判断の表を埋め、研究の記録を書く。AC-30〜AC-35。

PR の分け方は実装計画書で決める。

## 9. 今後の拡張性 (Future Extensibility)

-   **記録の行の新しい形（要件 4.5）:** `records.go` の接頭辞と形の表（4.2 節）に 1 行足し、どの発見元の材料とするかを書く。読めない行の判定と件数は、その表から決まる。
-   **レビュアーを足す:** 信頼する自動レビュアーと依頼の文面の定数に足し、完了の印の判定を足す（1.3 節）。
-   **#1326 が漏れの記録を手順に入れるとき:** 漏れの表の形は #1326 を縛らない（要件「要件定義の際に決めたこと」）。手順が新しい記録の行を書くようになれば、`records.go` に読み取りを足し、漏れの候補の 1 つにする。

## 10. 要件との対応

| 要件 | 設計の節 |
|---|---|
| F-001（AC-01〜AC-06） | 3.2、4.1、4.13、5 |
| F-002（AC-07〜AC-14） | 3.4、4.2、4.3、4.8、4.13 |
| F-003（AC-15〜AC-18） | 4.4、4.6、4.7、4.11 |
| F-004（AC-19〜AC-22） | 3.1、3.3、4.5 |
| F-005（AC-23〜AC-25） | 4.8、4.9、4.11 |
| F-006（AC-26〜AC-29） | 3.3、4.10 |
| F-007（AC-30〜AC-35） | 2.2、3.4、4.11、4.12 |
| 要件 4.2（セキュリティ） | 4.1、5.2、7 |
| 要件 4.3（信頼性） | 3.2、3.4、5.2 |
| 要件 4.4（互換性） | 4.13（macOS と Linux で同じ git の呼び方） |
| 要件 4.5（保守性） | 1.3、9 |

## 11. 設計への引き継ぎの各項目の扱い

| 項目 | 扱い |
|---|---|
| H-01: スクリプトの言語と置き場所 | Go とし、`docs/research/review_finding_tally/_tally/` に置く（1.3 節）。`_` で始まるディレクトリにして、`testsplit` の宣言と `package_reference.md` の行を必要としない形にした。そのため、候補 (3) の「要件を先に変える」は当たらない |
| H-02: 0123 の `fetch.sh` との関係 | 0123 のスクリプトは変えない。言語を Go にしたので写さず、考え方（期間の PR の一覧と PR ごとの材料の保存）だけを採る（2.3 節）。作業ツリーの検査、空のファイル、250 件の上限は 4.1 節で扱う |
| H-03: PR 作成後のレビューの指摘の対応の結果 | 修正のコミットの件名とパス、所有者の返信、解決の状態から決める規則とし、決まらないものは区分不明にする（4.3 節）。`/fixpr` の返信の文は、決まった文が日本語なので、手がかりに使わない |
| H-04: 依頼・完了・自動の PR レビューの判定 | 依頼のコメントと完了の印の時刻の順で決める。完了の印を待つ時間に上限を設けない。スレッドは、最初のコメントが属する PR レビューの提出の時刻で振り分ける（4.4 節）。利用枠の通知と割り当ての知らせは、完了しなかった理由として分けず、完了しなかった PR に数える。AC-15 は理由の内訳を求めず、分けると本文の読み取りが増えるからである |
| H-05: 段階の順と場所の重なりの判定 | 記録の行とスレッドの場所を、パスと行の範囲にそろえる。行のずれは補正しない。時刻は、保存先のコミットの時刻とスレッドの作成の時刻を UTC で比べる（4.5 節） |
| H-06: 判断の表と漏れの表の形と置き場所、指摘の識別子 | Markdown の別ファイル 2 つ（3.3 節）。識別子は 3.1 節 |
| H-07: PR の種類、軽い側の PR、0131 の切り替えの判定 | 足したタスク文書と「Plan PR」の定義で決める。切り替えは、#1235 の squash コミットを祖先に持ち、それ自身でないかで決める（4.6 節） |
| H-08: 発見元ごとの対応の結果への当てはめ | 4.2 節の表。研究の記録にも示す（AC-30） |

## 変更履歴

- 2026-12-21 承認（isseis、#1453）
- 2026-12-22 draft への戻し：一覧にある作業ツリーがそのパスにないときも `fetch` が止まることにし、検査が見分けない場合を 4.1 に書いた（#1460）
- 2026-12-22 承認（isseis、#1460）
- 2026-12-23 セッション中の再承認：`CodeRabbit local review:` の行で、始めの語が対応の結果の語なら次の語を場所の語とし、前後の括弧と句読点を除く（isseis、#1466）
- 2026-12-23 セッション中の再承認：`run` が止まるときに示す値に、読み書きに失敗したか受け入れないファイルとディレクトリのパスと、原因のフラグの名前を足す（isseis、#1466）
- 2026-12-23 draft への戻し：`run` は、`--out` と `--work` が同じか一方が他方の中にあるときも止まり、止まるときは自分が作った空のディレクトリを消すことにした（#1466）
- 2026-12-23 承認（isseis、#1466）
- 2026-12-23 セッション中の再承認：スレッドの属する PR レビューか提出の時刻が保存先にないとき、`run` は止まることにした（isseis、#1472）
- 2026-12-23 セッション中の再承認：`run --since` は群の比較の母集団だけを狭め、PR の種類・群・0131 の切り替えの後は期間のすべてのタスクの PR について求めることにした（isseis、#1476）
- 2026-12-24 セッション中の再承認：漏れの表には、人が確かめた行を載せることにした（isseis、#1489）
