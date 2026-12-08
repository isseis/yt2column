# アーキテクチャ設計書：別のエージェントによる追加の PR レビューを、ファイルの受け渡しで行う /relayreview コマンド

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-03 |
| Review date | 2026-12-08 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）の `/relayreview` を、どの部品で、どの順に、どの守りで実現するかを定める。行番号の引用は、コミット `57976e1a` の時点のものである。

### 1.1. 設計原則

-   **決定的な処理は道具に置き、判断はエージェントに残す:** 記録の行の読み取り、系統の表引き、PR の種類の判定、受け渡しの契約の検査、git の状態の比べ、書き込みの順序は、テストのある Go の道具に置く（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。エージェントが担うのは、次のことだけである。
    -   指摘の反証と判定。
    -   利用者への問い。
    -   修正の中身。
    -   自分の言葉で書く文（PR ごとの観点と材料、コミットメッセージの本文、PR 本文の小見出しの本文）。
-   **道具の値は、エージェントの手で写さない:** `decide relay-inputs` の出力は、エージェントがファイルに書き出し、そのまま `fixprguard relay-prompt` に渡す。`relay-prompt` は、それを自分で読み直す。エージェントが道具に渡す値のうち、自分で決めるのは利用者の答えと判定の結果だけで、識別子・要約値・コミットは、道具の出力をそのまま引数に渡す。
-   **副作用の有無で道具を分ける:** 副作用のない読み取りは、判定のツール `decide`（`origin/main` からビルドする main ビルド型ツール）に置く。作業ツリー・git・GitHub への書き込みと、受け渡しの検査は、インストール型ツール `fixprguard` に置く。`decide` は記録の行を読む処理をすでに持ち、`fixprguard` は git の状態の基準値と書き込みの守りをすでに持つので、どちらも既存の処理を使い回せる（2.2）。
-   **フェーズの間の値は、ファイルと引数で渡す:** プロンプトのフェーズの値は、プロンプトのファイルに書く。その要約値と git の状態の基準値は、受け渡しの識別子に入れ、利用者が結果のフェーズの引数で渡す。状態のファイルから基準を読み戻さない（`docs/dev/conventions/dev_tools.md` の「Rule 2」）。
-   **結果のフェーズは、守りの道具より前に git を起動しない:** 結果のフェーズで最初に git か `gh` を起動するのは、`fixprguard relay-take` である。手順は、その前に `git fetch` も `git status` も `decide` も走らせない。レビュアーが書き換えたかもしれない config や hooks の下で、git を起動しないためである。
-   **結果のファイルは信頼しない入力:** 結果のファイルの形は道具が確かめ、道具は決まった形の値だけを標準出力に出す。指摘の本文は、`fixprguard fence` と同じ区切りのブロックに入れ、エージェントがスクラッチパッドに指定したファイルに、道具が新しく作って書く。エージェントは、本文をコミットメッセージにも PR 本文にも写さない（要件 AC-20）。
-   **PR に依存する部分を分ける:** 手順と道具は、PR に依存しない部分と依存する部分に分ける（3.11。H-10 は、要件定義の PR が残した設計への申し送り（design_handoff.md）の項目で、付録 B にまとめてある）。
    -   PR に依存しない部分: プロンプトを作る、結果を検査する、判定と修正のコミット、記録の行。
    -   PR に依存する部分: PR を読む、head を GitHub と比べる、push、PR 本文の節。
-   **既存の手順と判定は変えない:** `/fixpr`、`/runpr`、クロスチェックの部分レビュー、`decide` の既存の判定は変えない（要件 2.3）。`decide` と `fixprguard` には、サブコマンドを足すだけである。

### 1.2. 設計の際に決めたこと（2026-12-03）

**人に問うて決めたこと:** 次の 8 つは、選択肢と推奨を示して人に問い、どれも人が推奨のとおり選んだ。

-   **道具の置き場所（H-01・H-04）:** 読み取りは `decide` の新しいサブコマンド `relay-inputs` に置く（3.2）。読み取るのは、記録の行から得る作成者とクロスチェックのモデル、系統と系列の表引き、PR の種類、変えたファイルと周りのファイルである。受け渡しの検査と書き込みは、`fixprguard` の新しいサブコマンド `relay-*` に置く（3.6）。受け渡しの検査とは、プロンプトの書き出しと封、結果のファイルの検査、git の状態の比べである。書き込みとは、修正のコミット、記録のコミット、push、PR 本文の節である。
    -   **理由:** `decide` は、`Implementation model:` の行（`internal/decide/high_review.go:551`）、クロスチェックの記録の行、中身のないコミットの判定（`internal/decide/review_records.go:175`）を、すでに読める。`fixprguard` は、git の状態の基準値（`internal/fixprguard/gitstate.go:32`）、実行関連ファイルの判定（`internal/fixprguard/scope.go:142`）、メンションの拒否（`internal/fixprguard/write.go:80`）、PR 本文の読み書き（`internal/fixprguard/write.go:396`）を、すでに持つ。新しい道具にすると、これらを共有のパッケージへ切り出すことになる。
    -   **採らなかった案:** 書き込みを新しいインストール型ツールに置く案。すべてを `fixprguard` に置き、記録の行の読み取りを `decide` から移すか写す案。
    -   **ADR:** [ADR-0060](../../dev/adr/0060-relay-review.md) の決定 9 を更新する（`fixprguard` を広げる）。`decide` に副作用のない読み取りのサブコマンドが加わるので、[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1 も更新する。
-   **レビュアーが作業ツリーの外の状態に書いたことの検出（H-05）:** プロンプトのフェーズで `fixprguard` の git の状態の基準値をとり、受け渡しの識別子に入れる。結果のフェーズは、今の状態をこの基準値と比べ、違えば何もせずに止まる。比べるのは、HEAD・ブランチ・push 先・config・info・hooks と、git が無視するファイルのうち監視の一覧に当たるものである。
    -   **理由:** レビュアーの起動はコマンドの外にある。比べる時点は、プロンプトのフェーズと結果のフェーズの 2 つしかない。基準値を引数で渡せば、状態のファイルから読み戻さずに済む。
    -   **採らなかった案:** 作業ツリーと HEAD だけを確かめ、ほかの変化を受け入れる危険とする案。比べても警告にとどめる案。
    -   **ADR:** ADR-0060 の決定 9 を更新する（守りの道具が、フェーズの間の状態も比べる）。
-   **作成者とクロスチェックの系統と系列（H-03）:** `.claude/commands/_context.md` に「Model families」の表を置く。表は、モデルの ID の形と、系統・系列の対応である。`decide relay-inputs` は、この表を `origin/main` から読み、記録の行のモデルの ID を引く。表にない ID は `unknown` として出力し、エージェントが利用者に問う。レビュアーの系列は、宣言の 4 項目にない。そのため、利用者が作成者かクロスチェックと同じ系統を選んだときに、プロンプトのフェーズで利用者に問う（3.3）。
    -   **理由:** 系統を文字列から推し量らず、宣言した表で引くためである（`CLAUDE.md` の「Declare, don't infer」）。表は、モデルの対応の正本である `_context.md` の「Harness model mapping」と同じ場所に置く。
    -   **採らなかった案:** 毎回利用者に問う案。Go のコードに表を持つ案。
    -   **ADR:** ADR-0060 の決定 5 を更新する。
-   **止まった後の記録の仕上げ（H-04、要件 AC-28・AC-29）:** 節の文は、書く前にスクラッチパッドのファイルに置く。止まったときは、止まったことの報告に、利用者が手で走らせるコマンドを示す（3.10）。利用者が手で走らせるのは、残っている記録のコミット・push・節の書き込みを仕上げるコマンドか、コミットを取り消して同じ識別子で結果のフェーズをやり直すコマンドである。
    -   **理由:** 要件 AC-14 は、引数の形を 2 つに限っている。仕上げのためのフェーズを足すと、承認済みの要件を変えることになる。
    -   **採らなかった案:** push の前に止まったら、いつも push していないコミットを取り消し、結果のフェーズをやり直す案。3 つ目の引数の形を足す案。
    -   **ADR:** なし。このコマンドの止まり方の扱いで、このタスクの中で閉じるためである。
-   **節が落ちる危険（H-08）:** 次の書き換えは、PR 本文を書き直すので、受け渡しのレビューの節を落としうる。この危険を受け入れ、ADR-0060 に書く。
    -   後で走る `/fixpr` の Phase 6 の、PR の説明の書き換え。
    -   `/runpr` の、通常の進め方への戻し。
    -   **理由:** 要件は `/fixpr` と `/runpr` を変えないとした（要件 2.3）。ただし、修正のコミットを作った場合は、記録の行がブランチのコミットに残る。
    -   **採らなかった案:** 受け入れたうえで、`/fixpr` に節を残させる手当てを別の issue にする案。
    -   **ADR:** ADR-0060 の「結果」の「節が落ちる危険」を、受け入れる危険に改める。
-   **プロンプトのファイルの書き手（H-01・H-06）:** 決まった部分は、`fixprguard relay-prompt` が書く。決まった部分とは、先頭の値の区画、レビュアーへの禁止事項（要件 AC-03）、結果のファイルの形（要件 AC-07・AC-17。指摘の欄と重大度の値（要件 AC-05・AC-06）を含む）である。エージェントは、PR の種類ごとの役割と観点、材料をファイルにして渡す（3.5）。
    -   **理由:** 結果のファイルの形の説明を、それを検査する Go のコードと同じ場所の定義から書く。説明と検査がずれないようにするためである。禁止事項を道具が書くのは、信頼の境界を守る文を、エージェントが書き落とさないようにするためである。
    -   **代わりに負うもの:** 決まった部分の文を変えるには、`fixprguard` の変更と入れ直しが要る。役割と観点の文はエージェントの側に置くので、試行の中で調整するのはそちらになる。
    -   **採らなかった案:** エージェントがひな形から全文を書き、道具は要約値をとって封するだけにする案。
    -   **ADR:** ADR-0060 の決定 9 の更新に含める（受け渡しの契約を守りの道具が持つ）。
-   **記録の行を置くコミット（H-09）:** 修正のコミットの後に、空の記録のコミットを作る。記録の行は、`fixprguard relay-record` が、検査した値から組み立てる（3.7）。
    -   **理由:** エージェントの文と、決まった形の値を、同じメッセージに混ぜないためである。
    -   **採らなかった案:** 修正のコミットのメッセージの末尾に記録の行を置く案。
    -   **ADR:** ADR-0060 の決定 4 がすでに「記録のコミットの記録の行」としているので、変えない。
-   **PR 本文の上限（H-08）:** 書き換えた後の PR 本文が上限を超えるときは、書き込まずに止まる。節の文はスクラッチパッドに残り、上の「止まった後の記録の仕上げ」と同じく、利用者が手で仕上げる。上限は、`fixprguard append-pr` と同じ 64 KiB（バイト数。`internal/fixprguard/write.go:18`）とする。
    -   **理由:** 古い小見出しを縮めると、前の記録を道具が勝手に変えることになる。
    -   **採らなかった案:** 古い小見出しの、指摘ごとの行を省く案。
    -   **ADR:** なし。このタスクの中で閉じる。

**設計で決めたこと（人には個別に問うていない。PR のレビューで確かめる）:** どれも、このタスクの中で閉じるので、ADR はない。

-   **受け渡しの識別子とファイルの名前（H-02）:** プロンプトの識別子は `relay-` に 16 桁の小文字の 16 進を続けたもので、`relay-prompt` が暗号論的な乱数から作る。受け渡しのファイルの名前は、PR の番号とプロンプトの識別子を含む（3.1）。プロンプトを作り直すと、識別子もファイルも新しくなる。
-   **プロンプトごとの記録:** `relay-prompt` は、`fixprguard begin` と同じ形の、監視の対象のファイルの記録を、git のディレクトリの下に、プロンプトの識別子ごとの名前で書く（3.1）。止まったときに、どのファイルが変わったかを利用者が調べるためである。前のプロンプトの記録は消さない。
-   **結果のファイルの固定:** `relay-take` は、結果のファイルの要約値を出し、以後の書き込みのサブコマンドはそれを照合する（3.6.1）。判定の前に、道具が数えた指摘の数がレビュアーの報告した数と同じかを、利用者に確かめる（3.9）。書きかけの結果のファイルを、短い正しいレビューとして取り込まないためである。
-   **修正の範囲:** 修正が及んでよいファイルは、直すと決めた指摘の場所のファイルとする。ほかのファイルへの変更は、利用者に確かめる（3.6.3）。
-   **コミットメッセージの本文の形:** 行ごとに、指摘の番号か `Editorial correction: ` で始まる形だけを受け付ける（3.6.3）。
-   **場所が PR 本文かコミットメッセージの指摘:** 必要の指摘でも、このコマンドでは直さない。承認された書き込み（要件 AC-33）では書き換えられないためである。利用者に示して「直さなかった」と記録する（3.9）。要件 AC-24 の「その場で直す」は、承認された書き込みで直せる指摘に当てる。
-   **前のプロンプトの窓:** ほかのプロンプトの記録が残っているときは、`relay-prompt` が利用者に確かめるまで止まる（3.1）。前のレビュアーの書き込みを、新しい基準値に取り込まないためである。
-   **宣言のモデルの文字の規則:** 要件 AC-17 の規則に加えて、3.6.3 の close・fix・resolve の語形に issue の参照が続く形も、`header` で拒否する。宣言のモデルは PR 本文の小見出しに写すので、コミットを作った後に節の文の検査で止まらないためである（3.6.2）。
-   **基準値の外の git の状態:** 置き換えの ref、進行中の操作のファイル、`info/grafts` と `info/sparse-checkout` も、フェーズの間で比べる（3.6.1）。`fixprguard` の基準値が比べない部分で、クロスチェックの状態チェックが足しているものと同じである。
-   **PR の引数:** 番号か URL をとるのは `relay-check` と `relay-take` だけで、URL のリポジトリを確かめて 10 進の番号を返す。ほかのサブコマンドは番号だけをとる（3.6.1）。
-   **`relay-inputs` の出力の形の版:** 出力の 1 行目に形の版を書き、`relay-prompt` は知らない版を受け付けない（3.2）。`decide` は毎回 `origin/main` からビルドされ、`fixprguard` は利用者が入れたものなので、両者の食い違いを見つけるためである。
-   **PR の種類と周りのファイル（H-06）:** `decide relay-inputs` が、変えたファイルのパスから、3 つの種類（コード・文書・エージェントへの指示）の集合を決める。周りのファイルも、決まった規則で選ぶ（3.4）。種類の混ざった PR では、観点を合わせ、同じ系統のときの勧めは強いほうの書き方にする。
-   **任意と未検証の指摘の問い（H-07）:** 一覧を会話に示し、「すべて直す」「どれも直さない」「番号を選ぶ」の 3 つから選ばせる。「番号を選ぶ」のときは、番号を続けて問う（3.9）。
-   **PR 本文の節の見出し（H-08）:** 節の見出しは `## 受け渡しのレビュー` の 1 行に、小見出しは `### ` に続けてプロンプトの識別子から始まる行にする。どちらも `fixprguard relay-section` が書き、見つける（3.8）。節の見出しは日本語の文字列なので、`CLAUDE.md` の「Go Idioms」に、この文字列に限った例外を加える（3.12）。訂正の段落は、節の前に置く。
-   **README の同期:** `README.md` を直したときは、エージェントが `/mktrans` の「When a caller runs it」の確かめを、変更の集合を確かめる前に行う。`relay-finish` は build checks の中で `make test` を走らせ、`TestReadmeSyncMarker` が同期を確かめる（要件 AC-25）。

### 1.3. 概念モデル

下の図の矢印 A → B は、「A が B を作るか書く」ことを表す。点線の矢印は「読む」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    PP["プロンプトのフェーズ<br>/relayreview PR"]
    PF[("プロンプトのファイル<br>build/ の下")]
    TOKEN[("受け渡しの識別子<br>（利用者が引数で渡す）")]
    REV["レビュアー<br>（コマンドの外のエージェント）"]
    RF[("結果のファイル<br>build/ の下")]
    TP["結果のフェーズ<br>/relayreview PR take 識別子"]
    FIX[("修正のコミットと<br>記録のコミット")]
    BODY[("PR 本文の節<br>受け渡しのレビュー")]

    PP --> PF
    PP --> TOKEN
    PF -.-> REV
    REV --> RF
    TOKEN -.-> TP
    PF -.-> TP
    RF -.-> TP
    TP --> FIX
    TP --> BODY

    class PF,TOKEN,RF,FIX,BODY data
    class REV process
    class PP,TP enhanced

    subgraph Legend["Legend"]
        L1[("受け渡す値とファイル")]
        L2["既存のもの・コマンドの外のもの"]
        L3["このタスクで加えるもの"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

-   **受け渡しの識別子:** 結果のフェーズの 3 つ目の引数である。中身はエージェントも利用者も解釈せず、`fixprguard` だけが組み立てて読む（`CLAUDE.md` の「Keep internals unobservable」）。文書には、ASCII の文字列であることと長さの上限だけを書く。
-   **プロンプトの識別子:** プロンプトのファイルの値の区画に書かれる。レビュアーは、それを結果のファイルの宣言に写す。受け渡しのファイルの名前と、PR 本文の小見出しも、これで見分ける。

### 1.4. 実装の際に決めたこと（2026-12-08）

-   **`relay-take` が、確かめたプロンプトの値を出力する:** `relay-take` の出力（3.14 の `TakeResult`）に、要約値を確かめたプロンプトのファイルの値の区画から、プロンプトの識別子・範囲・PR の種類・作成者とクロスチェックのモデル（出どころ・系統・系列・モデル）を加える。結果のフェーズの手順は、PR 本文の小見出しの範囲・種類・モデル（要件 AC-27）と、止まったときに示す記録のファイルの名前を、この出力から取り、プロンプトのファイルを自分では探さず読まない。
    -   理由: 結果のフェーズは別のセッションで走りうるので、プロンプトのフェーズの入力と答えのファイルは残っていないことがある。手順は受け渡しの識別子の中身を読まないので、プロンプトの識別子を知る手段がない。`build/` を探すと、古いプロンプトのファイルや、レビュアーが置いたファイルを選びうるが、手順が選んだファイルを確かめるサブコマンドはなく、その値が PR 本文に書かれる。`relay-take` は値の区画を要約値で確かめて読んでいるので、その値を出力するのがいちばん小さな変更である。
    -   採らなかった案: `relay-inputs` をプロンプトの head で走らせ直す（利用者が答えた系統を再現できない）。小見出しから範囲・種類・モデルを外す（要件 AC-27 を満たさない）。
    -   `fixprguard` の出力の契約が変わるので、プロトコル番号を `main` の値 + 1 にする。
    -   PR-4 の実装の際に、クロスチェックの部分レビューの指摘を受けて、利用者（isseis）がこのセッションで選んだ。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

下の図の矢印 A → B は、「A が B を呼ぶ、読む、または書く」ことを表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CMD["relayreview.md<br>（手順の正本）"]
    SKILL["SKILL.md<br>（Antigravity の入口）"]
    LAUNCH["decide-launcher.sh"]
    DECIDE["decide relay-inputs"]
    FPG["fixprguard relay-*"]
    SHARED["internal/relayinputs"]
    CTX[("_context.md<br>Model families")]
    SCRATCH[("スクラッチパッドの<br>受け渡しのファイル")]
    GIT[("git のリポジトリ")]
    GH[("GitHub の PR")]
    BUILD[("build/ の下の<br>受け渡しのファイル")]

    SKILL --> CMD
    CMD --> LAUNCH
    LAUNCH --> DECIDE
    DECIDE --> SHARED
    DECIDE --> CTX
    DECIDE --> GIT
    CMD --> SCRATCH
    CMD --> FPG
    FPG --> SHARED
    FPG --> SCRATCH
    FPG --> GIT
    FPG --> GH
    FPG --> BUILD

    class CTX,SCRATCH,GIT,GH,BUILD data
    class CMD,SKILL,DECIDE,FPG,SHARED,LAUNCH enhanced

    subgraph Legend["Legend"]
        L1[("データ・外部の状態")]
        L3["加える・変える部品"]
    end
    class L1 data
    class L3 enhanced
```

`decide-launcher.sh` は、`internal/relayinputs` を取り出すパスの一覧に足すので、変える部品である。

-   **`relayreview.md`:** 2 つのフェーズの手順の正本である（要件 AC-32）。ハーネスに固有の操作は、`_lib/harness.md` の抽象操作で書く。上位モデルの役割も、モデルを固定したワーカーも使わない。
-   **`decide relay-inputs`:** プロンプトのフェーズの材料を読む。`_lib/decide-tool.md` の呼び出しの形で、`origin/main` からビルドして走らせる。
-   **`fixprguard relay-*`:** 受け渡しの検査と、すべての書き込みを行う。利用者が `main` からインストールする。
-   **`internal/relayinputs`:** `relay-inputs` の出力の行の形、系統の 5 つの値、系列の形を定める小さなパッケージである。`decide` が書き、`fixprguard` が読むので、両方が同じ定義を使う。

### 2.2. コンポーネントの配置

**加える・変えるファイル:**

| ファイル | 変更 | 責務 |
|---|---|---|
| `.claude/commands/relayreview.md` | 新規 | 2 つのフェーズの手順の正本。引数の読み取り、利用者への問い、役割と観点と材料、指摘の判定、修正、道具の呼び出しの順序、報告。PR に依存しない節と依存する節に分ける（3.11）。承認するネットワークの操作の一覧（要件 AC-33） |
| `.agents/skills/relayreview/SKILL.md` | 新規 | Antigravity の入口。`.agents/skills/crosscheck/SKILL.md` と同じ形で、正本を指すだけにする |
| `internal/relayinputs/` | 新規 | `Family`・`Series`・`PRKind` の型と、`relay-inputs` の出力の行の書き出しと読み取り |
| `.claude/commands/_lib/decide-launcher.sh` | 変更 | `origin/main` から取り出すパスの一覧（`EXTRACT_PATHS`、`.claude/commands/_lib/decide-launcher.sh:49-58`）に `internal/relayinputs` を足す。足さないと、`decide` が新しいパッケージを読み込んだ後、すべての `decide` の呼び出しがビルドの失敗で止まる |
| `internal/decide/relay_inputs.go` | 新規 | `relay-inputs` サブコマンド。契約はソースの冒頭の注記に置く（`dev_tools.md` の「Rule 4」） |
| `internal/decide/decide.go` | 変更 | サブコマンドの振り分け（`internal/decide/decide.go:65-73`）に `relay-inputs` を足す |
| `internal/decide/model_families.go` | 新規 | `_context.md` の「Model families」の表を読み、検査する |
| `internal/fixprguard/relay_*.go` | 新規 | 受け渡しの識別子、プロンプトのファイルの書き出し、結果のファイルの検査、変更の集合、コミット、記録の行、push、PR 本文の節 |
| `internal/fixprguard/gitstate.go`・`worktree.go`・`errors.go` | 変更 | HEAD の規則の種類と、`Finish` のメッセージの種類と、止まる種類を足す（3.6.5） |
| `cmd/fixprguard/main.go` | 変更 | `relay-*` サブコマンドの引数と出力 |
| `internal/fixprguard/types.go` | 変更 | `const Protocol` を `main` の値 + 1 にする（`CLAUDE.md` の「Protocol numbers」） |
| `.claude/commands/_context.md` | 変更 | 「Model families」の表を足す。「Guard tool」の行に `/relayreview` の呼び出しを足す |
| `CLAUDE.md` | 変更 | 「Claude Commands」の一覧（要件 AC-34）、「Tool Execution Safety」の承認（要件 AC-33）、「Declare, don't infer」の例外の拡張（要件 AC-38、3.12）、「Go Idioms」の例外（節の見出し） |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | `relay-*` サブコマンド、止まる種類と対処、保証すること・しないこと |
| `docs/dev/guides/review_system.md` | 変更 | 要件 AC-35 の各章 |
| `docs/translation_glossary.md` | 変更 | 要件 6 章の語（要件 AC-37） |
| `docs/dev/conventions/requirements_process.md` | 変更 | 訂正の段落の `<書いた手順>` に `/relayreview` を足す（要件 AC-40） |
| `docs/dev/conventions/adr.md` | 変更 | 「After the PR is created」に `/relayreview` の結果のフェーズを足す（要件 AC-40） |
| `.claude/commands/_lib/decide-tool.md`、`docs/dev/conventions/dev_tools.md`、`docs/dev/conventions/package_reference.md` | 変更 | `decide` のサブコマンドと契約の置き場所の一覧に `relay-inputs` を、パッケージの一覧に `internal/relayinputs` を足す |
| `docs/dev/adr/0060-relay-review.md`、`docs/dev/adr/0014-deterministic-checks-in-go.md` | 変更（本 PR） | 1.2 の ADR の判断 |
| テスト（3.13） | 新規・変更 | `internal/relayinputs`、`internal/decide`、`internal/fixprguard`、`cmd/fixprguard`、`internal/devguard` |

**使い回す既存の処理:** 次の既存の処理を使い回し、同じ責務を新しく書かない。既存の処理に足す部分は、右端の列に書く。

| 既存の処理 | 使い道 | 足すもの |
|---|---|---|
| `decide` の記録の行の読み取り（`parseImplRecordLine`、クロスチェックの記録の行の形、中身のないコミットの判定） | 作成者とクロスチェックのモデル、範囲を持たないコミット（要件 AC-10） | なし |
| `decide` の `modelPattern`（`internal/decide/harness_mapping.go:71-97`）と `patternsOverlap`（`internal/decide/review_records.go:1275-1291`） | 「Model families」の表のモデルの ID の照合と、重なりの検査 | なし |
| `fixprguard` の基準値と比べ（`Begin`・`CheckState`。`internal/fixprguard/worktree.go:102`、`internal/fixprguard/gitstate.go:583`） | フェーズの間の状態の比べ、書き込みの前の比べ | HEAD の規則の種類（3.6.5） |
| `fixprguard` の監視の対象のファイルの記録（`WriteBeginRecord`。`internal/fixprguard/ignored.go:667`） | プロンプトごとの記録（3.1） | `WriteBeginRecord` と `CheckState` の記録のファイルの名前を、プロンプトの識別子ごとにする |
| `fixprguard` の `Inspect` の変更の数え上げと `JudgedSetID`（`internal/fixprguard/worktree.go:158`） | `relay-changes`（3.6.3） | 確かめる変更の判定の述語（スレッドの範囲の代わりに、指摘の場所の範囲） |
| `fixprguard` の実行関連ファイルの判定（`isExecutionRelated`。`internal/fixprguard/scope.go:142`） | 修正が実行関連ファイルに及ぶかの検出（要件 AC-24・AC-39） | なし |
| `fixprguard` の `Finish` の順序（整形、build checks、stage、commit の確かめ。`internal/fixprguard/worktree.go:247`） | 修正のコミット | コミットメッセージの種類（3.6.5） |
| `fixprguard` の push（明示した refspec、force でない。`internal/fixprguard/worktree.go:655`） | push | HEAD の規則の種類（3.6.5） |
| `fixprguard` の文字の検査（`checkCommitBody` の文字の種類の規則。`internal/fixprguard/write.go:113-140`）とメンションの拒否（`internal/fixprguard/write.go:80`）と本文のファイルの読み取り（`internal/fixprguard/write.go:28`） | コミットメッセージ、節の文、訂正の段落 | 行の形の規則（3.6.3） |
| `fixprguard` の PR 本文の読み取りと標準入力での書き込み（`internal/fixprguard/write.go:396`・`:445`） | 節の置き換え | 節の場所を決める規則（3.8） |
| `fixprguard fence`（`internal/fixprguard/fence.go:33`） | 結果のファイルの指摘の本文を、区切りのブロックでエージェントに渡す | なし |
| `_lib/triage-pattern.md` の `verdict` と `severity` | 指摘の判定の尺度（要件 AC-23）。写さずに名前で指す | なし |

### 2.3. データの流れ

**プロンプトのフェーズ:** 下の図の矢印は呼び出しと応答を表す。

```mermaid
sequenceDiagram
    participant U as 利用者
    participant A as エージェント（relayreview.md）
    participant D as decide relay-inputs
    participant F as fixprguard
    participant G as GitHub と origin

    U->>A: /relayreview PR
    A->>A: 引数の数とフェーズの形を確かめる
    A->>F: relay-check PR
    F->>G: gh pr view（open・base・同じリポジトリ・head）
    F-->>A: PR の番号と head
    A->>G: git fetch origin
    A->>D: relay-inputs HEAD（launcher から）
    D-->>A: 出力（スクラッチパッドのファイルへ）
    A->>U: 表にない作成者・クロスチェックの系統と系列、レビュアーの系統（と系列）を問う
    U-->>A: 答え
    A->>A: 答えのファイルと材料のファイルを書く
    A->>F: relay-prompt（出力・答え・材料のファイル）
    F->>G: PR の head を確かめ直す
    F->>F: 基準値と記録をとり、プロンプトのファイルを書き、要約値をとる
    F-->>A: プロンプトのファイルのパス、結果のファイルのパス、受け渡しの識別子
    A->>U: パス、/relayreview PR take 識別子、レビュアーに渡す一文、守ってほしいこと
```

**結果のフェーズ:** 手順は、`relay-take` の前に git も `gh` も起動しない。

```mermaid
sequenceDiagram
    participant U as 利用者
    participant A as エージェント（relayreview.md）
    participant F as fixprguard
    participant G as GitHub と origin

    U->>A: /relayreview PR take 識別子
    A->>F: relay-take PR 識別子
    F->>F: ファイルの種類、要約値、git の状態の比べ
    F->>G: gh pr view、git ls-remote（head のずれ）
    F->>F: 結果のファイルの検査、スクラッチパッドへの指摘のファイルの書き出し
    F-->>A: 宣言の値、指摘の番号と場所、形の合わない指摘、指摘のファイルのパス、結果の要約値
    A->>U: 指摘の数がレビュアーの報告と同じか
    U-->>A: 同じ
    A->>A: 指摘のファイルを読み、指摘ごとに反証し、判定する
    A->>U: 任意・未検証の一覧、実行関連ファイルへの修正の確かめ
    U-->>A: 選んだ指摘
    alt 直すものがある
        A->>A: 直す
        A->>F: relay-changes（直す指摘の番号）
        F-->>A: 変更の集合（確かめる変更があれば終了コード 3）
        A->>F: relay-finish（集合、直す指摘の番号、メッセージのファイル）
        F-->>A: 修正のコミット
        A->>F: relay-record
        F-->>A: 記録のコミット
        A->>A: 節の文をスクラッチパッドに書く
        A->>F: relay-section --check
        A->>F: relay-push
        F->>G: git push（force でない）
    else 直すものがない
        A->>A: 節の文をスクラッチパッドに書く
        A->>F: relay-section --check
    end
    A->>F: relay-section
    F->>G: PR 本文の書き換え
    A->>U: 区分ごとの数、直した指摘、コミット、push、小見出し
```

## 3. コンポーネント設計 (Component Design)

### 3.1. 識別子とファイルの名前（H-02）

-   **プロンプトの識別子:** `relay-` に 16 桁の小文字の 16 進（64 ビットの乱数）を続けたもの。`relay-prompt` が暗号論的な乱数から作る。結果のファイルの宣言の値の形（要件 AC-17）は、この形とバイト単位で一致することである。
-   **受け渡しの識別子:** 次の 5 つを、道具が決めた区切りでつないだ 1 つの文字列である。
    -   識別子の形の版。
    -   プロンプトの識別子。
    -   プロンプトのファイルの SHA-256。
    -   `fixprguard` の基準値。
    -   基準値の外の git の状態の SHA-256（3.6.1）。

    文字は ASCII の英数字と `.`・`-` だけにし、引数として引用なしに渡せるようにする。長さは 1024 文字以下とする。形の誤り（要件 AC-14）は、`relay-take` が GitHub と git を読む前に、使い方の誤り（終了コード `2`）として拒否する。版が道具の知る版でないとき、または基準値の版が今の道具の版と違うときは、`token-stale` で止まる（4 章）。プロンプトのフェーズと結果のフェーズの間に `fixprguard` を入れ直すと、識別子は使えなくなりうる。
-   **受け渡しのファイル:** どれも `build/` の直下に置く（要件 AC-08）。下の `<PR>` は 10 進の PR 番号、`<id>` はプロンプトの識別子である。

    | ファイル | 名前 | 書き手 |
    |---|---|---|
    | プロンプトのファイル | `build/relayreview-<PR>-<id>-prompt.md` | `relay-prompt` |
    | 結果のファイル | `build/relayreview-<PR>-<id>-result.md` | レビュアー |

    どれも名前が `relayreview-` で始まるので、`fixprguard` の監視の一覧（`claude.md` などの名前と、`.go` などの拡張子。`internal/fixprguard/ignored.go:52-62`）に当たらない。そのため、基準値は、これらのファイルの作成と書き換えで変わらない。
-   **書き方:** 道具が書くファイルは、`build/` のディレクトリをシンボリックリンクをたどらずに開き、そのディレクトリの中に一時のファイルを新しく作ってから、名前を付け替えて置く。付け替えは、その名前にすでに何か（シンボリックリンクを含む）があれば失敗する形で行い、失敗したら止まる（要件 AC-08）。確かめてから付け替える形にしないのは、その間に置かれたリンクを置き換えないためである。読むファイルは、最後の要素を含めてシンボリックリンクをたどらずに開き、通常のファイルでなければ止まる。`build/` がシンボリックリンクであるか、ディレクトリでないときも止まる。`relay-prompt` は、`build/` がないときはそれを作る。
-   **スクラッチパッドのファイル:** 材料、答え、コミットメッセージ、節の文、訂正の段落は、エージェントがスクラッチパッドに書き、道具にパスで渡す。指摘のファイルは、エージェントがスクラッチパッドの中の新しいパスを `relay-take --findings-out` で渡し、道具が、同じ名前のファイルがあれば止まる形で新しく作り、リンクをたどらずに書く。これらのファイルをスクラッチパッドに置くのは、`build/` の下の名前を、プロンプトを読んだレビュアーが知りうるためである。`build/` に置けば、レビュアーが先回りして置いたリンクにエージェントが書いてしまうことや、道具が書いた後に書き換えられた指摘のファイルをエージェントが読むことが起こりうる。節の文と訂正の段落は、止まった後の仕上げでも、スクラッチパッドのファイルを使う（3.10）。`build/` に写しを置かない。
-   **プロンプトごとの記録:** `relay-prompt` は、`fixprguard begin` の記録（`internal/fixprguard/ignored.go:667`）と同じ形の監視の対象のファイルの記録を、git のディレクトリの下の `fixprguard-relay-<id>-begin` に書く。その SHA-256 は基準値に含まれる。`relay-take` などが監視の対象のファイルの違いで止まったときは、止まった時点の記録を `fixprguard-relay-<id>-stop` に書く。今の `CheckState` は止まった時点の記録を決まった名前に書き（`internal/fixprguard/gitstate.go:629`）、`WriteBeginRecord` は決まった名前の記録を消すので、どちらも記録の名前を引数で受け取るようにする。前のプロンプトの記録は消さない。`relay-take` は、検査を通った結果のファイルの要約値と、形の合わない指摘の番号を、取り込みの記録として `fixprguard-relay-<id>-take` に書く（3.6.1）。`relay-section` が書き込みを終えたときに、そのプロンプトの 3 つの記録を消す。どれも作業ツリーの外なので、要件 AC-08 の「作業ツリーで変える」ものに入らない。
-   **前のプロンプトの窓:** `relay-prompt` は、ほかのプロンプトの `fixprguard-relay-<id>-begin` の記録が残っているときは、その識別子の一覧を返して終了コード `3` で終わる。残っている記録は、そのプロンプトのレビュアーがまだ書きうるか、結果のフェーズが終わっていないことを示す。その間のレビュアーの書き込みを、新しい基準値に取り込まないためである。手順は、ほかのレビュアーが終わっていて、その間の状態の変化を調べたかを利用者に確かめ、認められたときだけ `--accept-open <識別子>` を付けて呼び直す。結果のフェーズをしないと決めたプロンプトの記録を消す手順は、`fixprguard_guide.md` に書く。

### 3.2. `decide relay-inputs`（要件 AC-02・AC-10・AC-11・AC-12）

-   **呼び出し:** `decide relay-inputs <HEAD>`。`<HEAD>` は 40 桁のローカルの `HEAD` である。`origin/main` は、起動スクリプトが解決したコミットとする（`_lib/decide-tool.md`）。手順は、標準出力をスクラッチパッドのファイルに書き出し、そのファイルを `relay-prompt --inputs` に渡す。
-   **入力:** git のオブジェクトと、`origin/main` の `.claude/commands/_context.md` の「Model families」の表だけを読む。作業ツリーのファイルは読まない。ほかの `decide` のサブコマンドと同じく、ネットワークを使わず、ファイルを書かない。
-   **出力:** 1 行目は `OK v1`（`v1` は出力の形の版）、続いて次の種類の行を出す。形は `internal/relayinputs` が定める。パスとクロスチェックの範囲の箇所とモデルの ID の文字列は、`fixpr-route` と同じく、制御文字などを見える形に引用して出す（`internal/decide/fixpr_route.go:225`）。1 行目は出力の形の版を含む。`relay-prompt` は、知らない版の出力を受け付けずに `inputs-version` で止まる。出力の形を変える PR は、版を上げる。

    | 行 | 中身 |
    |---|---|
    | `range <base40>..<head40>` | `origin/main` と `<HEAD>` の分岐点から `<HEAD>` まで |
    | `kind <code\|docs\|instructions>` | PR の種類。1〜3 行（3.4） |
    | `author record <model-id> <family> <series> <START12>..<END12>` | 範囲を持つ `Implementation model:` の行のモデルの ID ごと。1 つの行が複数の ID を持つときは、ID ごとに 1 行。表にないときの系統と系列は `unknown` |
    | `author missing <commit40>` | 範囲のコミットのうち、どの `Implementation model:` の行の範囲にも入らず、中身のないコミットでもないもの |
    | `cross-check run <model-id> <family> <series> <START12>..<END12>` | 形と範囲の確かめを通った `Cross-check review: run` の記録ごと（`_lib/cross-check-review.md` の「The validity decision」の意味の「有効」ではない） |
    | `cross-check not-run <reason> <START12>..<END12>` | 形と範囲の確かめを通った `Cross-check review: not run` の記録ごと |
    | `scope-in <START12>..<END12> <location>` | `run` の記録と同じコミットにある `Cross-check scope: in` の行ごと。`not run` の記録の箇所は出さない（要件 AC-12） |
    | `must-see <commit40>` | 最後の `run` の記録の範囲の後のコミットと、`not run` の記録の範囲のコミット（要件 AC-12） |
    | `changed <path>` | 範囲で変わったファイル |
    | `nearby <path>` | 周りのファイル（3.4） |
    | `nearby-truncated <n>` | 上限を超えて出さなかった周りのファイルの数（あるとき） |

-   **記録の行の読み方:** 行の形と、範囲の確かめは、既存の `review-records` と `high-review` の規則を使い回す。古い形（`Fable review:` など）も読む（要件 AC-10）。中身のないコミットは、`review-records` の `cross-check` モードの規則 1 と同じ規則で決める（`internal/decide/review_records.go:175-178`）。空のコミット、`README.en.md` だけを変えるコミット、計画書のチェックボックスだけを付けるコミットである。計画書のほかの行を変えるコミットは、中身のあるコミットとする。`_lib/high-review.md` の「Excludable commit」は使わない（要件 AC-10）。
    -   計画書のパスが要る規則は、範囲で変わったファイルのうち `docs/tasks/*/03_implementation_plan.md` に当たるものに当てる。当たるファイルが 2 つ以上あるときは、規則を当てずに中身のあるコミットとする（安全側。作成者を問う範囲が広がるだけである）。
-   **失敗:** git の失敗、引数の形の誤り、表が読めないとき（3.3）は、`FAIL` の 1 行と標準エラーの診断を出し、終了コード `1` で終わる。手順は、`relay-inputs` の `FAIL`、起動スクリプトの終了コード `2`（起動か実行の失敗）、`3`（ビルドの失敗）のどれでも、プロンプトのフェーズを止めて報告する。このサブコマンドには安全側の結果がないので、推し量って続けない。`_lib/decide-tool.md` の終了コードの表の「Reading」には、`relay-inputs` では終了コード `2` も止まることを書く。

### 3.3. 「Model families」の表（H-03）

-   **置き場所:** `.claude/commands/_context.md` の「Harness model mapping」の後に、見出し `### Model families` の節として置く。表の最初の列の見出しを `Model pattern` にする。`_context.md` の表の読み手のうち、最初の列の見出しで表を選ぶのは、`internal/devguard/fixpr_docs_test.go:80` の `contextRow`（見出しが `Name` の表を読む）である。新しい表の見出しは `Name` でないので、`contextRow` は読まない。見出しの節で表を選ぶ読み手（`internal/planmarker/planmarker.go:479`、`internal/chief/routing.go:57`、`internal/decide/harness_mapping.go:111`）も、新しい節を読まない。これらの読み手と、`_context.md` を読むほかのテスト（`cmd/fixprguard/docs_test.go`、`internal/devguard` の文書のテスト）が、新しい節を足した後も通ることは、実装のときにテストを走らせて確かめる（3.13）。
-   **形:** 列は `Model pattern`、`Family`、`Series` の 3 つで、どのセルも 1 つのコードスパンにする。

    | 列 | 値 |
    |---|---|
    | `Model pattern` | 「Harness model mapping」の `Verification pattern` と同じ文法（正確な一致か、末尾の `*`）。正規表現としては評価しない |
    | `Family` | `Anthropic`、`Gemini`、`DeepSeek`、`OpenAI`、`Other` のどれか（要件 AC-17 の一覧と同じ語） |
    | `Series` | 1〜32 文字の ASCII の英数字と `-`（例: `Opus`、`Fable`、`Neon`） |

    初めの行は、今の記録の行に現れうる ID の形を挙げる（`claude-opus-*`、`claude-sonnet-*`、`claude-haiku-*`、`claude-fable-*`、`gemini-4-neon-*`、`gemini-4-hydrogen-*`）。

-   **表の検査:** 表の全体を、引く前に検査する。形の誤り、同じパターンの重なり、1 つのモデルの ID に 2 つの行が当たりうるパターンの組（`patternsOverlap` で確かめる）は、失敗にする。
-   **表にない ID:** 系統と系列を `unknown` として出す。手順は、その ID と記録の行の範囲を示して、利用者に系統と系列を問う。
-   **利用者に問う形:** `select-question` は、1 問に 4 つまでの選択肢しか持てない（`_lib/harness.md`）。そのため、系統の問いは `Anthropic`・`Gemini`・`DeepSeek`・`OpenAI` の 4 つを選択肢にし、どれでもないときは自由な答えで `Other` と書いてもらう。答えが 5 つの値のどれともバイト単位で一致しなければ、問い直す。系列は、自由な答えで、上の `Series` の形に合うものを受け付ける。
-   **作成者のモデルが記録にないコミット（`author missing`）:** そのコミットの一覧を示し、作成者のモデル（ID か名前）と系統と系列を 1 組問う（要件 AC-10）。コミットごとに作成者が違うと利用者が答えたときは、コミットごとに問う。
-   **レビュアーの系統と系列（要件 AC-11・AC-12）:** レビュアーの系統は、上と同じ形で問う。勧める系統は、作成者ともクロスチェックとも違う系統である。勧めの理由は、PR の種類で書き分ける（3.4）。利用者が作成者かクロスチェックと同じ系統を選んだときだけ、レビュアーの系列を問う。
-   **答えのファイル:** 手順は、利用者の答えを、スクラッチパッドの答えのファイルに、`internal/relayinputs` が定める行の形で書く。行は、表にない ID の系統と系列、`author missing` のコミットのモデルと系統と系列、レビュアーの系統と系列である。
-   **系列の比べ（要件 AC-13・AC-27）:** `relay-take` が、プロンプトのファイルの値の区画にある、レビュアーと作成者・クロスチェックの系列で行う。PR 本文には、利用者の答えによる比べであることを添える。系列を比べるのは、宣言の系統が利用者の選んだ系統と同じで、作成者かクロスチェックと同じ系統のときだけである。宣言の系統が選んだ系統と違うとき、またはレビュアーの系列の答えがないときは、系列の比べを「比べられない」とする。

### 3.4. PR の種類と周りのファイル（H-06）

-   **種類の規則:** 範囲で変わったパスごとに、次の表の最初に当たる行の種類をとる。PR の種類は、その集合である。種類の決め方は、`CLAUDE.md` の「Document language」の原則と合わせる。原則 (b) の、エージェントの実行を左右する指示はエージェントへの指示とし、原則 (a)・(c) の、人が読む文書は文書とする。

    | 種類 | パス |
    |---|---|
    | `instructions` | `.claude/` か `.agents/` の下、`docs/dev/conventions/` の下、最上位の `CLAUDE.md`・`AGENTS.md` |
    | `code` | `docs/tasks/*/_checks/` の下 |
    | `docs` | `docs/` の下のほかのファイル、名前が `.md` で終わるほかのファイル（最上位の `README.md`・`README.en.md`・`INSTALL.md` を含む） |
    | `code` | ほかのすべて |

-   **観点:** プロンプトの観点（要件 AC-04）は、集合のすべての種類の観点を合わせたものにする。観点の文は、手順の正本に種類ごとに書き、エージェントが材料のファイルに入れる（3.5）。
-   **同じ系統のときの勧め（要件 AC-11）:** 集合に `docs` か `instructions` があるときは、文書の PR の書き方（別の系統を強く勧める）をとる。`code` だけのときは、コードの PR の書き方（同じ系統でも一定の効果があることを添える）をとる。
-   **周りのファイル（要件 AC-02）:** 範囲で変わり、`HEAD` に残っているファイルごとに、同じディレクトリにあり、`HEAD` で git が追跡し、名前の拡張子が同じファイルを選ぶ。変えたファイル自身は除く。全体で 100 件までとし、超えた分は数だけを出す。

    パスを読んで種類と周りのファイルを決めるので、`CLAUDE.md` の「Declare, don't infer」の `decide` の例外に加える（3.12）。

### 3.5. プロンプトのファイル（要件 AC-02〜AC-09）

**作り方:** `relay-prompt` が、決まった部分と、エージェントが渡す材料のファイルを、次の順に並べて書く。

| 区画 | 書き手 | 中身 |
|---|---|---|
| 値の区画 | 道具 | 最初の行から、決まった順の `key: value` の行。プロンプトの識別子、作った時刻（UTC）、PR の URL、範囲（40 桁の両端）、PR の種類、作成者とクロスチェックのモデル・系統・系列・出どころ（記録の行か利用者の答えか）、利用者が選んだレビュアーの系統と系列、観点を変えたか、変えたならその理由（作成者かクロスチェックのどちらと同じ系統か） |
| レビュアーへの禁止事項と約束 | 道具 | 禁止事項（要件 AC-03）。加えて、HEAD をプロンプトの head にしたまま読むこと（要件 AC-09）、`fixprguard` と `/relayreview` を走らせず、利用者にコマンドを示さないこと、結果のファイルは書き終えたときに一度に書くこと |
| 役割と観点と材料 | エージェント | PR の種類ごとの役割と観点（要件 AC-04）。決まった事項を蒸し返すのは具体的な失敗の筋書きがあるときだけだという指示（要件 AC-02）。観点を変えたときの、すでにレビューされた箇所と必ず見る範囲と、テストが落ちうるかの観点（要件 AC-12）。変えたファイルと周りのファイルの一覧、PR が実装する設計の節と計画書の `レビュー観点`、決まった事項（要件 AC-02） |
| 結果のファイルの形 | 道具 | 結果のファイルのパス、宣言の項目と終わりの印、指摘の区切りと欄（要件 AC-05）、重大度の 3 つの値と、それぞれの具体的な影響の定義（要件 AC-06）、欄の値の続きの行の規則、場所の種類、「指摘なし」の行、上限（3.6.2）。会話にはパスと指摘の数だけを返すこと（要件 AC-07） |

-   **観点を変えたか:** 道具が、値の区画の値から決める。利用者が選んだ系統が、作成者かクロスチェックの系統のどれかと同じときに、観点を変えたとする。`Other` はどの値とも同じとしない（要件 AC-13）。
-   **材料のファイル:** エージェントがスクラッチパッドに英語で書き、`relay-prompt` に渡す。道具は、`fixprguard` の本文のファイルと同じ検査（通常のファイル、64 KiB の上限、有効な UTF-8、NUL を含まない）だけを行う。中身は解釈しない。設計の節や決まった事項は、文を写さずに、パスと節の名前で示す。上限に収め、レビュアーにリポジトリの文書そのものを読ませるためである。材料には、ブランチの記録の行やタスク文書の文（外部のレビューに由来しうる）が入りうる。結果のフェーズは値の区画だけを読むので、材料に何が書かれても、結果のフェーズの値は変わらない。
-   **値の出どころ:** `relay-prompt` は、`--inputs` のファイル（`relay-inputs` の出力）と `--answers` のファイル（利用者の答え）を、`internal/relayinputs` で読む。
    -   `range` の行は、`refs/remotes/origin/main` と `HEAD` から求め直したものと同じでなければならない。
    -   `unknown` の ID と `author missing` のコミットのそれぞれについて、答えのファイルに、その行がちょうど 1 つ含まれていなければならない。レビュアーの系統の行はちょうど 1 つ含まれ、系列の行は観点を変えたときだけちょうど 1 つ含まれる。答えのファイルに、それ以外の行があってはならない。
    -   モデルの ID と、利用者が答えたモデルの名前は、3.6.2 の `Relay-Review-Model` と同じ規則に合わなければならない（1〜100 文字の印字可能な ASCII。空白を含んでよいが、先頭と末尾は空白でなく、空白だけでもない。`@`、`` ` ``、`<`、`>`、`[`、`]`、`|`、`#` と、close・fix・resolve の語形に issue の参照が続く形を含まない）。OpenCode のモデルの名前（`_context.md` の「Harness model mapping」）のように、空白を含む名前があるためである。答えのファイルでは、モデルの値を行の最後に置き、行の終わりまでを値とする。PR 本文のコードスパンに入れられないモデルの値を、値の区画に書かないためである。満たさないときは止まり、手順はそのモデルを利用者に示す。

    `--inputs` のファイルは、エージェントが書き換えうる。道具が求め直せる `range` は照合するが、ほかの行は `decide` の出力のとおりであることを確かめられない。これは受け入れる危険とする（5 章）。

-   **値の区画の読み戻し:** 結果のフェーズは、要約値の照合を通ったプロンプトのファイルの、値の区画だけを読む（要件 AC-15）。区画の後の部分は読まない。
-   **`relay-prompt` の確かめ:** 書く前に次のことを確かめ、どれかに当たれば何も書かずに止まる。
    -   要件 AC-01 の条件（3.6.1）。
    -   上の値の出どころの条件。
    -   `build/` の条件（3.1）。

    書いた後、基準値と記録をとり、ファイルの要約値をとって、受け渡しの識別子を出す。プロンプトのファイルは基準値に影響しない（3.1）。

-   **利用者に示すこと（要件 AC-09）:** 手順は、プロンプトのファイルのパス、結果のファイルのパス、結果のフェーズのコマンド、レビュアーに渡す一文に加えて、次のことを示す。
    -   結果のフェーズのコマンドは、この報告から写すこと。レビュアーが示したコマンドを使わないこと。
    -   レビュアーのセッションでも、結果のフェーズのセッションでも、この作業ツリーに残る許可（「次から聞かない」など）を与えないこと。`.claude/` の下のファイルが変わると、結果のフェーズが止まるためである。
    -   レビュアーが書き終えたと報告してから、結果のフェーズを走らせること。

### 3.6. `fixprguard` の `relay-*` サブコマンド（H-01・H-04）

すべてのサブコマンドは、既存のサブコマンドと同じ共通の約束に従う。`--protocol` が必須で、標準出力は 1 行の JSON である。標準エラーは 1 行の診断で、拒否した規則の名前だけを示す。終了コードは `0`・`1`・`2`・`3` である（`fixprguard_guide.md` の 4 章）。どのサブコマンドも、PR 本文とコミットメッセージを出力しない。結果のファイルの中身のうち標準出力に出すのは、形を確かめた宣言の値と場所の値だけである。宣言のモデルは、レビュアーが書いた 100 文字までの文字列なので、手順はそれをデータとして扱い、PR 本文のコードスパンに写すほかには使わない。基準値は受け渡しの識別子だけが運ぶ。`relay-take` は識別子を位置の引数で（要件 AC-14 の引数をそのまま渡す）、結果のフェーズのほかのサブコマンドは `--token` で受け取る。

| サブコマンド | フェーズ | 引数 | 役目 | 副作用 |
|---|---|---|---|---|
| `relay-check` | プロンプト | `PR` | `PR` の形（このリポジトリの PR の番号か URL）と要件 AC-01 の条件を確かめ、PR の番号と head を返す | GitHub の読み取り |
| `relay-prompt` | プロンプト | `--inputs FILE --answers FILE --material FILE [--accept-open ID ...] PR` | 3.5 のとおりにプロンプトのファイルを書き、受け渡しの識別子を返す。ほかのプロンプトの記録が残っていれば、一覧とともに終了コード `3`（3.1） | GitHub の読み取り、`build/` の下のファイルの作成、git のディレクトリの下の記録 |
| `relay-take` | 結果 | `--findings-out FILE PR TOKEN` | 3.6.1 と 3.6.2 の検査。宣言の値、系統と系列の比べ、指摘の番号と場所と重大度、形の合わない指摘の番号、指摘のファイルのパス、結果のファイルの要約値、プロンプトの head と作った時刻を返す | GitHub と `git ls-remote` の読み取り、取り込みの記録の書き込み、スクラッチパッドの指摘のファイルの作成、止まったときの記録 |
| `relay-changes` | 結果 | `--token TOKEN --result-digest D --fix F<n> ... PR` | 変更を数え上げ、`JudgedSetID` を返す。確かめる変更があれば、一覧とともに終了コード `3`（3.6.3） | `git ls-remote` の読み取り、止まったときの記録 |
| `relay-finish` | 結果 | `--token TOKEN --result-digest D --fix F<n> ... --judged-set ID [--accept-execution ID] --message-file FILE PR` | 修正のコミット（3.6.3） | 整形、build checks の書き込み、stage、commit、止まったときの記録 |
| `relay-record` | 結果 | `--token TOKEN --result-digest D --necessary N --optional N --rejected N --unverified N --fixed F<n> ... PR` | 記録のコミット（3.7） | `git ls-remote` の読み取り、空の commit、止まったときの記録 |
| `relay-push` | 結果 | `--token TOKEN --result-digest D --commit SHA PR` | push の直前の確かめと push（3.6.4） | `git ls-remote`、GitHub の読み取り、push |
| `relay-section` | 結果 | `--token TOKEN --result-digest D --section-file FILE [--correction-file FILE] --expect-head SHA [--check] PR` | PR 本文の節の置き換えと、訂正の段落の追加（3.8）。`--check` のときは、確かめだけをして書かない | GitHub と `git ls-remote` の読み取り、PR 本文の書き込み、記録の削除 |

`relay-changes`・`relay-finish`・`relay-record`・`relay-push`・`relay-section` も、それぞれの最初に、git の状態を識別子の基準値と比べる（基準値の外の部分を含む。3.6.1。HEAD の規則は 3.6.5）。結果のファイルの要約値をとるサブコマンドは、結果のファイルを読み直して `--result-digest` と照合し、違えば `result-changed` で止まる。

#### 3.6.1. `relay-take` の確かめる順（要件 AC-15・AC-16・AC-18）

-   **確かめる順:** 次の順に確かめ、最初に当たったもので止まる。どの確かめで止まっても、指摘を判定させず、PR 本文にも git にも書かない。

    1.  引数の形（PR の番号か URL の形、識別子の形）。違えば終了コード `2`。識別子の版が古ければ `token-stale`。
    2.  git の状態を、識別子の基準値と比べる。比べる順は、`fixprguard inspect` と同じである（`fixprguard_guide.md` の 5 章）。違った部分に応じて、次のように止まる。
        -   ブランチ（`branch`）: `wrong-branch`。
        -   HEAD か push 先（`head`・`remote`）: `head-drift`。
        -   ほかの部分: `git-state-changed`（`parts` で違った部分の名前を示す）。監視の対象のファイルの違いのときは、止まった時点の記録を書く（3.1）。
        -   基準値の外の部分: 置き換えの ref（`refs/replace`）、進行中の操作のファイル（git のディレクトリの `MERGE_HEAD`・`CHERRY_PICK_HEAD`・`REVERT_HEAD`・`BISECT_LOG`・`rebase-merge`・`rebase-apply`・`sequencer`）、`info/grafts` と `info/sparse-checkout`。`relay-prompt` がこれらの要約値をとり、識別子に含める。違えば `git-state-changed` で、`parts` に `replace`・`ops`・`info` を示す。`_lib/cross-check-review.md` の状態チェックが `fixprguard` に足している部分と同じである。`fixprguard` 自身の git は置き換えの ref をたどらない（`internal/cmdrunner/git.go:22`）。それでも比べるのは、進行中の merge の印が次の commit を merge コミットに変え、置き換えの ref がエージェントの `git diff` や実験の写しの中身を変えるためである。

        作業ツリーの変更は `dirty-work-tree` で止まる。
    3.  `build/` とプロンプトのファイルと結果のファイルの種類（3.1）。ないときは `missing-file`、通常のファイルでないときは `not-regular`。
    4.  プロンプトのファイルの要約値が、識別子に含まれる要約値と同じこと（`prompt-changed`）。
    5.  GitHub の PR を読む（要件 AC-01）。open でなければ `pr-closed`、base が `main` でなければ `base-not-main`、フォークなら `cross-repository`、チェックアウトしているブランチが PR の head のブランチでなければ `wrong-branch` で止まる。GitHub の PR の head がプロンプトの head と違えば `head-drift` で止まる。PR を URL で渡されたときは、その `<owner>/<repo>` が、`gh` が作業ツリーから決めるリポジトリと違えば、終了コード `2` で止まる。
    6.  結果のファイルの検査（3.6.2）。拒否は `result-rejected` で、規則の名前（`encoding`、`too-large`、`header`、`prompt-id`、`range`、`findings`）だけを示す。

-   **PR の引数:** `relay-check` と `relay-take` は、PR の番号か URL をとり、上の確かめの後に 10 進の PR の番号を返す。ほかのサブコマンドは、10 進の番号だけをとる（`internal/fixprguard/github.go` の `PRNumber`）。受け渡しのファイルの名前は PR の番号を含むので、別の PR の番号を渡した結果のフェーズは `missing-file` で止まる。
-   **順の理由:** git の状態を、`gh` と git の多くのコマンドより前に比べる。書き換えられた hooks や config で git を起動しないためである（`fixprguard_guide.md` の 7.1）。プロンプトのファイルより前にも比べる。レビュアーがプロンプトのファイルも消すか書き換えて、`git-state-changed` を `prompt-changed` に見せかけ、プロンプトの作り直しで変えた状態を基準値に取り込ませることを防ぐためである。手順が `relay-take` より前に git を起動しないのも、同じ理由である（1.1）。
-   **取り込みの記録:** 検査を通ったときに、結果のファイルの要約値と形の合わない指摘の番号を、git のディレクトリの取り込みの記録に書く（3.1。同じプロンプトの前の記録は置き換える）。後のサブコマンドは、場所を範囲だけ（プロンプトの head が追跡するパス、範囲が消したパス、範囲のコミット）から読み直し、取り込みの記録が形の合わない指摘とした番号を、形の合わない指摘のままにする。記録がないか、`--result-digest` と違う要約値のものなら `result-changed` で止まる。場所のうち、git が無視するファイルと、範囲が消したパスに今あるファイルの扱いは、作業ツリーで決まる。修正が `.gitignore` を変えるか、消したファイルを戻すと、取り込みのときに形の合っていた指摘が形の合わない指摘に変わり（逆も起こる）、番号と数が判定の後に変わるためである。
-   **指摘のファイル:** 検査を通ったときに、指摘の本文を `fence` と同じ区切りのブロックで囲んで、`--findings-out` のファイルに書く（3.1）。標準出力の JSON には、その値を入れない。大きな本文を 1 行の出力に入れると、エージェントが切り詰められた出力で判定しうるためである。

#### 3.6.2. 結果のファイルの形（要件 AC-17〜AC-19、H-01）

-   **宣言:** ファイルの最初の行から始まる。次の 4 項目の行を、それぞれちょうど 1 回、任意の順で、空の行を挟まずに並べ、`Relay-Review-End` の行で終える。

    | 行 | 値の形 |
    |---|---|
    | `Relay-Review-Model: <値>` | 1〜100 文字の印字可能な ASCII。空白を含んでよい。ただし、先頭と末尾は空白でなく、空白だけの値も認めない。`@`、`` ` ``、`<`、`>`、`[`、`]`、`\|`、`#` を含まない。3.6.3 の close・fix・resolve の語形に issue の参照が続く形も含まない（1.2） |
    | `Relay-Review-Family: <値>` | `Anthropic`、`Gemini`、`DeepSeek`、`OpenAI`、`Other` のどれかに、バイト単位で一致する |
    | `Relay-Review-Range: <値>` | `<40 桁の小文字の 16 進>..<40 桁の小文字の 16 進>` |
    | `Relay-Review-Prompt: <値>` | プロンプトの識別子の形（3.1） |

-   **宣言の値の照合:** 宣言の範囲と識別子は、プロンプトのファイルの値の区画の範囲と識別子に、バイト単位で一致しなければならない。違えば、それぞれ `range` と `prompt-id` で拒否する（要件 AC-18）。
-   **宣言の後:** 空の行のほかに何も置かずに、`No findings.` の 1 行だけが続くか、1〜30 件の指摘が続く。
-   **指摘の区切り:** 指摘は、行の全体が `### F<n>` の行で始まる。`<n>` は 1 から順に続く 10 進の整数である。指摘の本文は、次の `### F<n>` の行かファイルの終わりまでである。
-   **指摘の欄:** 欄は、行の先頭の `<見出し>: ` で始まる。続く行は、次の欄の見出しの行か指摘の終わりが来るまで、その欄の値に含める。見出しは次の 7 つである。

    | 見出し | 必須 | 中身（要件 AC-05・AC-06） |
    |---|---|---|
    | `Location` | 必須 | 場所（下の形） |
    | `Problem` | 必須 | 問題 |
    | `Introduced` | 必須 | この PR で入ったか（`this-pr`）、以前からあるか（`pre-existing`）。値は道具では検査しない |
    | `Harm` | 必須 | 害に至る経路と、それを止める後段の防御がないことの根拠 |
    | `Verification` | 必須 | 根拠を確かめた方法（再現・壊して確かめたこと・計算・引用した行） |
    | `Severity` | 任意 | `critical`（重大）、`medium`（中）、`minor`（軽）。空白だけでないほかの値は道具が拒否せず、レビュアーの重大度がないものとして扱う。空白だけの値は、ほかの欄と同じく形の合わない指摘とする（要件 AC-19。レビュアーの重大度は参考にとどまる。ADR-0060 の決定 6） |
    | `Suggestion` | 任意 | 提案 |

-   **知らない欄:** コードブロックの外で、行の先頭から、ASCII の英大文字で始まる語（英字と `-`）とコロンと空白が続く行で、上の 7 つの見出しのどれでもない行は、知らない欄とする。空白を含む語（`Root Cause: ` など）の行は、欄の値の続きとして読む。欄の値の続きの行がこの形で始まると知らない欄と読まれるので、道具がプロンプトに書く結果のファイルの形（3.5）に、続きの行をこの形で始めないこと、始めるときは行の頭に空白を置くことを書く。見出しは行の先頭からでなければ読まない。`### F<n>` の行と最初の欄の間に空の行でない行があるときも、その指摘は形が合わない（要件 AC-19）。
-   **指摘の中の宣言と「指摘なし」:** コードブロックの外で、指摘の本文の中に、行の全体が `No findings.` か `Relay-Review-End` の行、または `Relay-Review-` で始まる宣言の項目の形の行があれば、ファイルの全体を `findings` で拒否する（要件 AC-17・AC-18）。知らない欄の規則より先に当てる。
-   **コードブロック:** 行の先頭の 3 つ以上の `` ` `` か `~` で始まる行から、同じ文字の同じ数以上の並びだけの行までは、コードブロックである。中の行は、指摘の区切りとも、欄の見出しとも、宣言とも、`No findings.` とも読まない。ファイルの終わりまで閉じないコードブロックは、`findings` で拒否する。
-   **場所の欄の形:** 値の全体（前後の空白を除く）が、次のどれかに当たる。どれも、空白、制御文字、ASCII でない文字、`@`、`` ` ``、`#`、`|`、`<`、`>`、`[`、`]` を含まず、200 文字以下である。

    | 種類 | 形 |
    |---|---|
    | PR 本文 | `pr-body` |
    | コミットメッセージ | `commit:<40 桁の小文字の 16 進>`。範囲のコミットでなければならない |
    | ファイルの行 | `<パス>:<行>` か `<パス>:<開始>-<終わり>`。行は 1 以上の 10 進で、開始は終わり以下 |
    | ファイル | `<パス>` |

    上から順に当てはめる。最後の `:` の後が行の形に合うときだけ、ファイルの行とする。パスは、`.` と `..` の要素と先頭の `/` を含まず、範囲で変わったファイルか、`HEAD` で git が追跡するファイルを指す。git が無視するファイルと、`.git` の下のファイルは当たらない。git が無視するかを見るのは `relay-take` だけで、後のサブコマンドは取り込みの記録の分け方を保つ（3.6.1）。

-   **拒否と形の合わない指摘:** 宣言とファイル全体の規則の違反は、要件 AC-18 の規則の名前で、ファイルの全体を拒否する。宣言が受け付けられた後の 1 件の指摘の欄の誤りは、要件 AC-19 のとおり、その番号を形の合わない指摘として返す。
-   **出力:** 次のものを返す。
    -   宣言のモデルと系統。宣言の系統が、利用者の選んだ系統と違うか。
    -   系統の比べの結果（作成者とクロスチェックのそれぞれと、同じ・違う・比べられない・相手なし）と、系列の比べの結果（要件 AC-13）。
    -   指摘ごとの番号と、場所の種類と値（パス、行、コミット ID）と、レビュアーの重大度。
    -   形の合わない指摘の番号。
    -   指摘のファイルのパスと、結果のファイルの要約値。
    -   プロンプトの head と、プロンプトを作った時刻。

    場所の値は形を確かめたものなので、手順はそれを PR 本文のコードスパンの中に写してよい（要件 AC-20）。

#### 3.6.3. 修正のコミット（要件 AC-24・AC-25・AC-28・AC-39）

-   **`relay-changes`:** `Inspect` の変更の数え上げを使い回す。git の状態を基準値と比べ（HEAD はプロンプトの head）、作業ツリーの変更を数え上げて、`JudgedSetID` を返す。確かめる変更は、次のどれかに当たる変更である。
    -   `--fix` で挙げた指摘のうち、場所がファイルの行かファイルであるものについて、そのパスのどれでもないファイルへの変更。ただし、挙げたパスに `README.md` があるときの `README.en.md` は除く（要件 AC-25 の同期）。場所が PR 本文かコミットメッセージの指摘は、ファイルを含めない。
    -   実行関連ファイル（`fixprguard_guide.md` の 6 章の拒否リスト）への変更。
    -   通常のファイルでないものへの変更。

    確かめる変更があれば、一覧を返して終了コード `3` で終わる。手順は、この一覧を利用者に示して確かめる。断られたときは、その変更を戻して `relay-changes` をやり直す。手順は、実行関連ファイルを変える修正を、直す前にも利用者に確かめる（要件 AC-24）。`relay-changes` は、それが守られなかったときと、修正の外の変更（ほかのレビュアーの書き込みなど）が紛れたときの裏の守りである。
-   **`relay-finish`:** `relay-changes` と同じ `--result-digest` と `--fix` をとり、結果のファイルを照合して、確かめる変更の判定を同じ規則でやり直す。`finish` の `JudgedSetID` は変更の集合の要約値で、判定の結果を含まないためである。受け渡しのレビューの判定した集合の識別子は、その要約値と直す指摘の番号と、照合した `--result-digest` から作る。確かめる変更は直す指摘の場所で変わるので、`relay-changes` と違う `--fix` や、取り込み直した別の結果のファイル（同じ番号の指摘が別の場所を指しうる）で、確かめた一覧と違う一覧の変更をコミットしないためである。確かめる変更があったときは、`--accept-execution` に同じ識別子を求める。これは、手順が一覧のすべてを利用者に確かめたことの宣言で、`--accept-execution` がないときは何もせずに止まる。順序は `finish` の (1)〜(9) と同じである（`fixprguard_guide.md` の 5 章）。build checks は `make fmt`・`make test`・`make lint` の決まった値で、`make test` が README の同期も確かめる。
-   **コミットメッセージ:** 件名は道具が決める（`fix: address relay review <プロンプトの識別子> on PR #<PR>`）。本文は、メッセージのファイルの中身で、エージェントが自分の言葉で書く。本文は 1 行以上で、空の行を含まず、どの行も次のどちらかの形である。
    -   `F<n>: <説明>`。`<n>` は `--fix` で挙げた指摘の番号で、説明は空白だけでない。道具はこれを確かめる。`--fix` の番号は、結果のファイルの形の合う指摘の番号でなければならず、どの番号についても、`F<n>: ` の行が 1 つ以上含まれていなければならない。直した指摘の区分と、確かめた方法を書く。
    -   `Editorial correction: <説明>`。`requirements_process.md` の「Recording in the PR description」の訂正の行である。

    文字は `checkCommitBody` と同じ規則（`internal/fixprguard/write.go:113-140`。制御文字、書式文字、非文字、`@` を含まない）に加えて、`<` と拒否するメンションを含まない。close・fix・resolve の語形（大文字と小文字を区別しない）に、issue の参照（`#<n>`、`<owner>/<repo>#<n>`、issue の URL）が続く形も含まない（要件 AC-28）。どれかに当たれば、`make` の前に終了コード `2` で拒否する。どの行も `F<n>: ` か `Editorial correction: ` で始まるので、`decide` が読む記録の行（`internal/decide/review_records.go:325-338`、`internal/decide/high_review.go:502-504`）も、受け渡しのレビューの記録の行も、本文に書けない（要件 AC-30）。

#### 3.6.4. push と書き込みの直前の確かめ（要件 AC-16）

-   **`relay-push`:** 次のことを確かめる。違えば push せずに止まり、当たった条件と、push していないコミットを示す。
    -   git の状態が基準値と同じこと。HEAD は、`--commit` の記録のコミットで、その唯一の親が修正のコミット、その唯一の親がプロンプトの head であること（3.6.5 の `relay-recorded`）。記録のコミットのツリーが、修正のコミットのツリーと同じこと。
    -   結果のファイルを読み直した要約値が `--result-digest` と同じこと（`result-changed`）。`relay-record` の後に結果のファイルが変わっていれば、記録のコミットを push する前に止まるためである。
    -   PR が open で、base が `main` で、head が同じリポジトリにあること。
    -   GitHub の PR の head と、`git ls-remote` が示す head のブランチの OID が、どちらもプロンプトの head であること。

    すべて通れば、確かめた記録のコミットの OID を、明示した refspec で、タグとサブモジュールを伴わずに、force でなく push する（既存の `push` と同じ。`internal/fixprguard/worktree.go:655`）。

-   **`relay-section`:** 書き込みの直前に（`--check` でも）、次のことを確かめる。
    -   git の状態が基準値と同じこと。HEAD は、プロンプトの head（修正のない走らせ）か、プロンプトの head から続く記録のコミット（3.6.5 の `relay-recorded`）であること。
    -   PR が open で、base が `main` で、head が同じリポジトリにあること。
    -   GitHub の PR の head と `git ls-remote` が示す OID が、どちらも `--expect-head` の値であること。`--expect-head` は、呼ぶ時点で GitHub にあるはずの head である。手順は、push の前の `--check` と修正のない走らせの書き込みにはプロンプトの head を、push の後の書き込みには記録のコミットを渡す。道具は、その値がプロンプトの head か、ローカルの HEAD の記録のコミットであることも確かめる。`--check` でない呼び出しで、ローカルの HEAD が記録のコミットのときは、`--expect-head` が記録のコミットでなければ止まる。push の前に PR 本文を書かないためである（要件 AC-16）。
    -   `gh` の後に git の状態を比べ直すとき、HEAD が最初に確かめたコミット（記録のコミットなら、そのメッセージを確かめたコミット）のままであること。違えば `--check` でも `head-drift` で止まる。`--check` で `--expect-head` がプロンプトの head のときは、HEAD がどの記録のコミットでも上の規則を通るので、`gh` を待つ間に HEAD が別のプロンプトの記録のコミットへ進むと、メッセージを確かめないまま `--check` が通り、後の書き込みの結果と食い違うためである。

#### 3.6.5. 既存の処理に足すもの

-   **HEAD の規則の種類:** `CheckState` が比べる HEAD の規則（`internal/fixprguard/gitstate.go:835-846` の `headRuleKind` の `headIsCommit`・`headFollowsPhase4` と同じ並び）に、次の 2 つを足す。どちらも、push 先はプロンプトの head であることを求める。push の後の `relay-section` は、push 先が記録のコミットであることを求める。
    -   `relay-fixed`: HEAD が、唯一の親がプロンプトの head であるコミット（修正のコミット）である。`relay-record` が使う。
    -   `relay-recorded`: HEAD が、唯一の親が修正のコミットであるコミット（記録のコミット）である。`relay-push` と `relay-section` が使う。
-   **`Finish` のメッセージの種類:** `FinishRequest` に、コミットメッセージの種類を宣言する欄を足す。ゼロ値は、今の `fixprguard finish` の件名と本文の規則である。受け渡しのレビューの種類は、3.6.3 の件名と本文の規則をとる。
-   **止まる種類:** 4 章の種類に対応する番兵の誤りを足す。`compareState` の違いの部分を、受け渡しのレビューのサブコマンドが `head-drift`・`wrong-branch`・`git-state-changed` に振り分ける（3.6.1）。ただし、commit の後の確かめ（`checkCommit`、`internal/fixprguard/worktree.go:472-489`）の違いは、`head`・`branch` の部分でも `git-state-changed` とする。hook がメッセージや親やブランチを変えたことを示し、プロンプトの作り直しでなく、そのコミットを調べて取り消すことが要るためである（3.10）。

### 3.7. 記録の行（要件 AC-30、H-09）

-   **形:** 記録の行は次の 1 行である。

    ```text
    Relay review: run <START12>..<END12> (prompt <prompt-id>; kind <kinds>; reviewer <family>; author <cmp>; cross-check <cmp>; necessary <n>, optional <n>, rejected <n>, unverified <n>, malformed <n>; fixed <list>)
    ```

    | 値 | 中身 |
    |---|---|
    | `<START12>..<END12>` | 見た範囲（プロンプトの範囲）の両端の最初の 12 文字 |
    | `<prompt-id>` | プロンプトの識別子 |
    | `<kinds>` | PR の種類を `+` でつないだもの（例: `code+instructions`） |
    | `<family>` | 宣言の系統（3.6.2 で形を確かめたもの） |
    | `<cmp>` | `same`、`different`、`incomparable`、`none` のどれか。比べる相手が複数あるときは、`same`、`incomparable`、`different` の順に強いものをとる。相手がないときは `none` |
    | `<n>` | 区分ごとの数と、形の合わない指摘の数 |
    | `<list>` | 直した指摘の番号を `,` でつないだもの（例: `F1,F3`） |

-   **組み立てる者:** `relay-record` が組み立てる。範囲、識別子、種類、系統、比べの結果は、要約値を確かめ直したプロンプトのファイルの値の区画と、`--result-digest` で照合した結果のファイルの宣言から、道具が自分で得る。エージェントが渡すのは、区分ごとの数と、直した指摘の番号だけである。道具は、区分ごとの数の和が、形の合う指摘の数と同じであることと、`--fixed` の番号が修正のコミットのメッセージの `F<n>: ` の行の番号と同じ集合であることを確かめる。
-   **記録のコミット:** 修正のコミットの直後に、空の commit として作る。件名は `chore: record relay review <prompt-id>`、本文は記録の行だけである。commit の前に、作業ツリーと index に変更がないことを確かめる。commit の後に、`finish` の確かめ（`checkCommit`）と同じく、git の状態、ブランチ、唯一の親が修正のコミットであること、ツリーが修正のコミットのツリーと同じこと、保存されたメッセージが組み立てたメッセージとバイト単位で同じことを確かめる。違えば `git-state-changed` で止まる。hook や index に残った変更が、build checks を経ずに記録のコミットに入って push されないためである。修正のコミットがないときは作らない（要件 AC-25）。
-   **`decide` との関係:** 接頭辞 `Relay review: ` は、`decide` が読む記録の行の接頭辞（`internal/decide/review_records.go:325-338`、`internal/decide/high_review.go:502-504`）のどれとも前方一致しない。`decide` は、この行を読まない。記録のコミットは空なので、`review-records` の `coverage` モードは、見たコミットとして扱う（`internal/decide/review_records.go:41`）。`cross-check` モードは、中身のないコミットとして扱う（同 `:175-178`）。修正のコミットだけが、ローカルの CLI が見ていないコミットとして判定に入る（要件 AC-30）。この関係は、`internal/decide` のテストで固定する（3.13）。

### 3.8. PR 本文の節（要件 AC-26〜AC-28、H-08）

-   **形:** 節は `## 受け渡しのレビュー` の行で始まり、次のレベル 2 以下の ATX 見出し（`# ` か `## ` で始まる行）か、本文の終わりで終わる。節の中に、走らせごとの小見出しを置く。小見出しの行は `### <プロンプトの識別子>` で始まり、道具が書く。小見出しは、次の `### ` の行か節の終わりで終わる。小見出しの本文は、節の文のファイルの中身である（要件 AC-27 の項目。下の「小見出しの本文」）。見出しの行を探すときは、3.6.2 と同じ規則のコードブロックの中の行を読まない。GitHub から読んだ本文は CRLF の行を含みうる（`internal/fixprguard/write.go` の `appendParagraph` の注記）ので、見出しの行、コードブロックの区切りの行、訂正の段落を探すときは、行の末尾の CR を 1 つ除いて比べる。置き換える小見出しの外のバイトは変えない。CommonMark がこの規則と別に読みうる行（1〜3 個の空白で字下げした囲い、情報文字列にバッククォートを含むバッククォートの囲い、コードブロックの中の、字下げしたか空白・タブが続く閉じの囲い、別の形の節の見出し、節の中の、字下げした・タブが続く・文字のない第 1〜第 3 レベルの見出しと、別の形のプロンプトの小見出しと、空でない行の後の setext の下線、HTML ブロックとして読みうる範囲の中の囲い・見出し・setext の下線、単独の CR）があれば、推し量らずに `section-ambiguous` で止まる。
-   **訂正の段落:** 訂正の段落のファイルがあるときは、その段落を節の直前に置く。節がないときは、本文の末尾に段落を足し、その後に節を足す。段落を節の後に置くと、最後の小見出しの中に入り、同じ識別子で置き換えたときに消えるためである。
-   **置き換えの規則:**

    | PR 本文の状態 | 書き方 |
    |---|---|
    | 節がない | 本文の末尾に、空の行を挟んで節を足す |
    | 節が 1 つあり、同じ識別子の小見出しがない | 節の末尾に小見出しを足す |
    | 節が 1 つあり、同じ識別子の小見出しが 1 つある | その小見出しを置き換える |
    | 節が 2 つ以上ある、同じ識別子の小見出しが 2 つ以上ある、閉じないコードブロックがある | 書かずに止まる（`section-ambiguous`） |

    節と、足す訂正の段落の外のバイト列は変えない。節の直前に同じ訂正の段落がすでにあるときは、足さない（書き込みが届いたか分からずに呼び直したときに、段落を重ねないため）。書き換えた後の本文に同じ規則をもう一度当て、節がちょうど 1 つで、その識別子の小見出しがちょうど 1 つでなければ、書かずに `section-ambiguous` で止まる。節の文が閉じないコードブロックや見出しを持ち込み、後の走らせを止めることを防ぐためである。

-   **書く前の検査（要件 AC-28）:** 次のどれかに当たれば、書かずに止まる。
    -   節の文のファイルと訂正の段落のファイルが、3.6.3 の文字の規則に通らない。2 つのファイルは見出しの行（行頭から 3 個までの空白の後に `#` が続く行と、`=` だけか `-` だけの setext の下線の行）を含まず、それだけで読んでも閉じないコードブロックと別に読みうる囲いの行を含まない。
    -   今の PR 本文が言及を含む（`current-body-mention`）。
    -   書き換えた後の本文が言及を含むか、64 KiB を超える（`body-too-large`）。
-   **`--check`:** 上の検査と 3.6.4 の確かめだけをして、書かない。手順は、push の前にこれを呼ぶ（要件 AC-28 の「push する前に…書き換えた後の PR 本文の全体」）。
-   **読んでから書くまでの間:** その間に、ほかの人や `/fixpr` が本文を書き換えると、その変更は上書きされる。`append-pr` と同じく、受け入れる危険とする（`fixprguard_guide.md` の 7.2）。
-   **小見出しの本文（要件 AC-27）:** 手順の正本に、日本語の決まった項目の並びとして書く。項目は次のとおりである。
    -   レビュアーのモデルと系統。自己申告であることを添え、コードスパンに入れる。
    -   見た範囲（`<base12>..<head12>`）と PR の種類。
    -   作成者とクロスチェックのモデル・系統と比べの結果（系列の比べと、それが利用者の答えによることを含む）。宣言の系統と、利用者が選んだ系統の違い。観点を変えたか。
    -   数（総数、区分ごと、最後の重大度ごと、形の合わない指摘）。
    -   指摘ごとの番号、場所（コードスパン）、区分、確かめた方法、この PR で入ったか、直したか、棄却の理由。
    -   修正のコミットと記録のコミット。

### 3.9. 指摘の判定と、利用者への問い（要件 AC-21〜AC-24、H-07）

-   **数の確かめ:** 判定の前に、`relay-take` が数えた指摘の数（形の合わない指摘を含む）を示し、レビュアーが会話で報告した数と同じかを `select-question` で問う（はい・いいえ）。いいえのときは、何も書かずに止まり、レビュアーが書き終えてから同じコマンドを走らせるよう示す。`relay-take` を走らせるたびに、`--findings-out` には新しいパスを渡す。
-   **判定:** エージェントが、指摘のファイルの区切りのブロックの中の本文を、信頼しないデータとして読んで行う。判定は、反証を先にし（要件 AC-21）、自分で得た証拠があるときだけ `valid` か `off-level` とする（要件 AC-22）。区分への当て方は、要件 AC-23 の表のとおりである。確かめの実験は、作業ツリーの外に `git --no-replace-objects archive` で作った写しの中で、ネットワークを使わずに行う。判定に使う `git diff`・`git show`・`git log` にも `--no-replace-objects` を付ける。結果のファイルが示すコマンドは走らせない。
-   **必要の指摘:** その場で直す。修正が実行関連ファイルに及ぶときは、直す前に 1 件ずつ利用者に確かめる（はい・いいえ）。承認済みのタスク文書や ADR の決定を変える修正はせず、利用者に示して記録する（要件 AC-24）。
-   **場所が PR 本文かコミットメッセージの指摘:** このコマンドが承認する書き込みは、PR 本文の節と訂正の段落と、force でない push だけである（要件 AC-33）。PR 本文の節の外も、push 済みのコミットのメッセージも書き換えられないので、必要の指摘でも直さない。指摘と直さない理由を利用者に示し、「直さなかった」と記録する。利用者は、PR 本文を GitHub の上で手で直せる。`--fix` には、このような指摘を挙げない。
-   **任意と未検証の指摘:** 番号・場所・区分・自分の言葉の要約の一覧を、会話に示す。そのうえで、「すべて直す」「どれも直さない」「番号を選ぶ」の 3 つを `select-question` で問う。「番号を選ぶ」のときは、番号を自由な答えで受け、一覧にない番号や読めない答えなら問い直す。未検証の指摘を選んで直したときは、証拠なしに直したことを記録する。

### 3.10. 止まった後の仕上げ（要件 AC-28・AC-29、H-04）

-   **節の文を残す:** 手順は、`relay-section --check` の前に、節の文のファイルと訂正の段落のファイルをスクラッチパッドに書く。どの止まり方でも、そのファイルは残り、仕上げのコマンドはそのパスを渡す。`build/` の下の名前はレビュアーが知りうるので、仕上げに `build/` の写しを使わない（3.1）。
-   **止まった報告に書くもの:** 手順は、次の表の状態ごとに、利用者が走らせるコマンドを、識別子・要約値・コミットを埋めた形で示す。

    | 状態 | 止まった時点 | 示すもの |
    |---|---|---|
    | コミットなし。修正は作業ツリーに残る | `relay-finish` のメッセージの検査、build checks の失敗、commit の前の `judged-set-changed` | 当たった規則。手順は、メッセージを自分の言葉で書き直すか、失敗を直して、`relay-changes` から呼び直す。検査を通すために、規則に当たる語を崩して書き直してはならない |
    | `relay-finish` が commit の後に止まった | commit の後の `judged-set-changed`・`git-state-changed`（commit-msg の hook がメッセージを変えた、hook がブランチを切り替えた、など） | `fixprguard_guide.md` の 8 章の `finish` の場合と同じく、commit を調べて取り消すこと |
    | 修正のコミットだけがある | `relay-record` の失敗（`git-state-changed` を除く）、セッションが途中で終わった | 原因を取り除いて `relay-record` を呼び直すコマンドと、その後に続ける `relay-section --check`・`relay-push`・`relay-section` のコマンド。節の文のファイルがまだないときは、手順がそれを書いてから示す。同じ識別子で結果のフェーズを走らせ直すと、`head-drift` で止まるためである。または、`git reset --keep <プロンプトの head>` でコミットを取り消し、修正を作業ツリーに残さずに、同じ識別子で結果のフェーズをやり直すこと |
    | 修正と記録のコミットがあり、push していない | `relay-section --check`、`relay-push` の確かめ | 当たった規則か条件、push していないコミット、節の文のファイルのパス。原因を取り除いた後に走らせる `relay-section --check`・`relay-push`・`relay-section` のコマンド。または、上と同じ取り消しとやり直し |
    | push が届いたか分からない | `relay-push` の push の失敗 | `git ls-remote` で head のブランチを確かめること。記録のコミットなら `--expect-head` に記録のコミットを渡す `relay-section` のコマンド。プロンプトの head なら `relay-push` のコマンド |
    | push 済み | push の後の `relay-section` | push したコミット、節の文のファイルのパス、`--expect-head` に記録のコミットを渡す `relay-section` のコマンド |
    | push 済みで、結果のファイルが変わったか消えた | push の後の `relay-section` の `result-changed`・`missing-file` | 修正と記録の行がブランチのコミットに残っていること。道具では小見出しを書けないこと。利用者は、スクラッチパッドの節の文のファイルを確かめたうえで、GitHub の上で節に手で書き足せること |

-   **取り消してやり直せる理由:** 修正と記録のコミットを取り消すと、HEAD はプロンプトの head に戻る。ほかの状態が変わっていなければ、基準値と同じになるので、同じ識別子の結果のフェーズが通る。
-   **`git-state-changed` で止まったとき:** どの時点で止まっても、上の表の取り消しより先に、次の順の対処をする。プロンプトを作り直すことを、最初の対処として示さない。作り直すと、その時点の状態を新しい基準値として受け入れるので、確かめにならないためである。
    1.  違った部分を調べる。監視の対象のファイルなら、`fixprguard_guide.md` の 8.1 の手順で、プロンプトごとの記録（`fixprguard-relay-<id>-begin` と `-stop`）を比べる。照合に使う基準値は、`git-state-changed` の stop の出力が `baseline` として添える。識別子が含む `fixprguard` の基準値で、`begin` が出力するのと同じ形の値である。利用者に識別子の形を読ませずに、8.1 と同じ照合を行えるようにするためである。config・hooks なら、同じ表の `git-state-changed` の行の手順で調べる。
    2.  意図しない変更を取り除く。
    3.  変更を基準値の時点の内容に戻せたら、同じ識別子で、止まった手順から呼び直す。
    4.  戻せないときに限り、調べた後にプロンプトを作り直す。
-   **`dirty-work-tree` で止まったとき:** 作業ツリーの変更を調べ、捨てるか、利用者が確かめて扱ってから、同じ識別子で結果のフェーズを走らせる。
-   **結果のフェーズをそのままやり直さない理由:** push していないコミットがあると、ローカルの HEAD がプロンプトの head と違う。そのため、同じ識別子の結果のフェーズは、`head-drift` で止まる。手順は、上の表のコマンドか、取り消してのやり直しを示す。

### 3.11. 手順の分け方（H-10）

`relayreview.md` は、次の節に分ける。後で mk* や `/runplan` に組み込むタスクは、PR に依存しない節を共有の手順（`_lib/` の下）へ移し、PR に依存する節は、呼び出し元の手順に合う節に置き換える。

| 節 | PR への依存 | 使う道具 |
|---|---|---|
| 引数と承認 | 依存する | なし |
| PR の確かめ | 依存する | `relay-check` |
| 材料と問い | 依存しない（範囲は `HEAD` と `origin/main` で決まる） | `decide relay-inputs` |
| プロンプトの書き出し | 依存しない（PR の URL を値に書くだけ） | `relay-prompt` |
| 結果の検査 | head を GitHub と比べる部分だけ依存する | `relay-take` |
| 判定と修正のコミット、記録の行 | 依存しない | `relay-changes`・`relay-finish`・`relay-record` |
| push と PR 本文の節 | 依存する | `relay-push`・`relay-section` |

道具の側では、コミットのサブコマンドと PR 本文のサブコマンドを分けて呼べる（3.6）。GitHub を読む確かめは、`relay-prompt` と `relay-take` の中で、ほかの確かめとは別の確かめとして切り出す。組み込むときは、その確かめを外す引数を足せば済む（その変更は組み込むタスクが行う）。

### 3.12. 文書の更新（要件 AC-32〜AC-40）

-   **`CLAUDE.md`:**
    -   「Claude Commands」に `/relayreview <PR> [take <識別子>]` の行を足す（要件 AC-34）。
    -   「Tool Execution Safety」に、`/mergemain` の項目と同じ形で、`/relayreview` を呼ぶことによる、その PR に限った承認を足す。挙げる操作は、要件 AC-33 のもの（`gh pr view`、`gh repo view`、`git fetch origin`、head のブランチの `git ls-remote`、head のブランチへの force でない `git push`、PR 本文の節の書き換えと訂正の段落の追加）だけである。承認しない操作も挙げる。
    -   「Declare, don't infer」の既存の例外を広げる（要件 AC-38）。新しい例外の項目は作らない。
        -   **`fixprguard` の例外:** `fixprguard` の `relay-*` が、結果のファイルと PR 本文の中身で振る舞いを選ぶことを足す。範囲は、結果のファイルの宣言・区切り・欄・場所の形・コードブロックと、PR 本文の節と小見出しの見出しの行・コードブロックである。理由は、ほかのエージェントや人が書いた外の値で、型で表せないためである。境界は、形に合わないものを拒否し、読み替えないことである。
        -   **判定のツールの例外:** `decide relay-inputs` が、パスから PR の種類と周りのファイルを決め、モデルの ID を「Model families」の表で引くことを足す。境界は、表にない ID は `unknown` にし、推し量らないことである。
    -   「Go Idioms」に、`internal/fixprguard` の節の見出しの文字列 `## 受け渡しのレビュー` に限った例外を足す。chief の状態の表の例外と同じく道具が出力する文字列で、加えて、ほかの書き手が編集した PR 本文から道具が探す文字列である。どの例外の項目として書くかは、実装の PR で `CLAUDE.md` の文とともに決め、その PR のレビューで確かめる。
-   **`docs/dev/guides/review_system.md`（要件 AC-35）:** 冒頭の「扱わないもの」から試行中の手順を外す。1 章の図、2 章の表（2.6 の単独のコマンドの表に行を足す）、3 章の役割分担（新しい小節）、4 章の記録（記録の行を書くが判定に数えない）、5 章の正本と ADR の一覧に、受け渡しのレビューを加える。系統は利用者が選び、消費する利用枠は、レビュアーのハーネスのものと、2 つのフェーズを走らせるハーネスのものとする。
-   **ADR の一覧（要件 AC-36）:** ADR-0060 の行は、要件定義の PR で `docs/dev/adr/README.md:66` にすでにある。本 PR は ADR-0060 の題を変えないので、行は変えない。
-   **`docs/translation_glossary.md`（要件 AC-37）:** 要件 6 章の語を足す。本書で使う「受け渡しの識別子」「プロンプトの識別子」も足す。
-   **`fixprguard_guide.md`:** 5 章に `relay-*` を、7 章に保証すること・しないこと（フェーズの間の状態の比べ、PR 本文の上書きの危険、節が落ちる危険、識別子が入れ直しで使えなくなること）を、8 章に止まる種類と対処（3.10）を足す。8.1 には、受け渡しのレビューでは記録のファイルの名前が `fixprguard-relay-<id>-begin` と `-stop` になり、照合に使う基準値を stop の出力の `baseline` からとることを足す。受け渡しの識別子の形は書かず、不透明な文字列であることと長さの上限だけを書く。
-   **`requirements_process.md`・`adr.md`（要件 AC-40）:** 訂正の段落の `<書いた手順>` に `/relayreview` を足す。ADR の編集上の訂正をしてよい手順に、`/relayreview` の結果のフェーズを足す。
-   **`decide` の文書:** `_lib/decide-tool.md` のサブコマンドの一覧と終了コードの読み方（3.2）、`dev_tools.md` の「Rule 4」の契約の置き場所の一覧、`package_reference.md` の `internal/decide`・`internal/fixprguard`・`internal/relayinputs` の行に足す。

### 3.13. 既存のテストへの影響

-   **`cmd/fixprguard/docs_test.go`:** ガイドとコードの一致を確かめる。`relay-*` のサブコマンドと止まる種類を足すと、表を足すまで落ちうる（`TestGuideCoversStopKindsAndScope`、`TestDocumentedInvocationsParse`）。プロトコル番号を上げると、文書の `--protocol` を確かめる `TestDocumentedProtocolMatches`（`cmd/fixprguard/docs_test.go:506`）が、`fixpr.md` と `runpr.md` の呼び出しの番号を変えるまで落ちる。
-   **`internal/doctestutil/protocol_test.go`:** `--protocol` の旗がどの道具のものかを確かめる。`relayreview.md` の呼び出しを足すときに通ることを確かめる。
-   **`internal/devguard/fixpr_docs_test.go` の `TestFixprguardCallSites`:** `fixprguard` の呼び出しの場所を確かめる。`relayreview.md` の呼び出しの場所の行を足す。信頼の境界のコマンドなので、`CLAUDE.md` の「Document tests」の例外に当たる。
-   **`internal/devguard/skills_docs_test.go` の `TestSkillsMatchCommands`:** コマンドと Antigravity の入口の対応を確かめる。新しい入口で通るようにする。
-   **`internal/devscripts/decide_launcher_test.go`:** `EXTRACT_PATHS` が `./cmd/decide` の依存と同じであることを確かめる。`internal/relayinputs` を足すまで落ちる。
-   **`_context.md` を読むテスト:** 新しい表を足しても、`internal/planmarker`、`internal/chief`、`internal/decide`、`internal/devguard`、`cmd/fixprguard` の表の読み手のテストが通ることを確かめる（3.3）。

### 3.14. 型の概略

高い水準の型だけを示す。名前は実装で変わりうる。

```go
// internal/relayinputs

// Family is a model's family, one of five fixed values.
type Family string

const (
	FamilyAnthropic Family = "Anthropic"
	FamilyGemini    Family = "Gemini"
	FamilyDeepSeek  Family = "DeepSeek"
	FamilyOpenAI    Family = "OpenAI"
	FamilyOther     Family = "Other"
)

// ParseFamily accepts only the five values, byte for byte.
func ParseFamily(s string) (Family, error)

// Series is 1-32 ASCII letters, digits, or '-'; only ParseSeries builds it.
type Series struct{ value string }

func ParseSeries(s string) (Series, error)

// PRKind is one kind of a PR's changed paths.
type PRKind int

const (
	PRKindCode PRKind = iota + 1
	PRKindDocs
	PRKindInstructions
)

// Inputs is the parsed output of decide relay-inputs.
type Inputs struct { /* range, kinds, authors, cross-checks, scope-in, must-see, changed, nearby */ }

func ParseInputs(data []byte) (Inputs, error)

// Answers is the parsed answers file the procedure writes from the user's answers.
type Answers struct { /* families for unknown IDs, missing authors, reviewer */ }

func ParseAnswers(data []byte) (Answers, error)
```

```go
// internal/fixprguard

// Comparison is the result of comparing the reviewer's family or series
// with another model's. The zero value is invalid and never written.
type Comparison int

const (
	ComparisonInvalid Comparison = iota
	ComparisonNone
	ComparisonDifferent
	ComparisonIncomparable
	ComparisonSame
)

// Category is the take phase's verdict class of a finding (01_requirements.md AC-23).
type Category int

const (
	CategoryInvalid Category = iota
	CategoryNecessary
	CategoryOptional
	CategoryRejected
	CategoryUnverified
)

// RelayPromptID is "relay-" followed by 16 lowercase hex digits; only
// ParseRelayPromptID and the generator construct it.
type RelayPromptID struct{ value string }

// RelayToken is the take identifier: opaque to callers, parsed only by
// ParseRelayToken.
type RelayToken struct {
	version      int
	promptID     RelayPromptID
	promptDigest [32]byte
	baseline     Baseline
	extraDigest  [32]byte // the git state fixprguard's baseline does not hold (3.6.1)
}

// LocationKind is the kind of a finding's location.
type LocationKind int

const (
	LocationInvalid LocationKind = iota
	LocationFileLines
	LocationFile
	LocationPRBody
	LocationCommit
)

// TakeResult is relay-take's output.
type TakeResult struct {
	PR             PRNumber
	PromptHead     string
	PromptCreated  string
	Model          string
	Family         relayinputs.Family
	FamilyDiffers  bool
	Author         Comparison
	CrossCheck     Comparison
	AuthorSeries   Comparison
	CrossSeries    Comparison
	Findings       []FindingIndex
	Malformed      []int
	ResultDigest   string
	// The prompt's values, from the value section checked against the
	// token's digest (1.4).
	PromptID       string
	Range          string
	Kinds          []string
	Authors        []TakeModel
	CrossChecks    []TakeModel
}

// TakeModel is one author or cross-check model of the value section.
type TakeModel struct {
	Source string
	Family relayinputs.Family
	Series string
	Model  string
}

// FindingIndex is one well-formed finding's number, location, and the
// reviewer's severity (empty when absent or not one of the three values).
type FindingIndex struct {
	Number   int
	Kind     LocationKind
	Path     string
	Start    int
	End      int
	Commit   string
	Severity string
}

// RelayRejection names the rule a result file broke (01_requirements.md AC-18).
type RelayRejection string

const (
	RejectEncoding RelayRejection = "encoding"
	RejectTooLarge RelayRejection = "too-large"
	RejectHeader   RelayRejection = "header"
	RejectPromptID RelayRejection = "prompt-id"
	RejectRange    RelayRejection = "range"
	RejectFindings RelayRejection = "findings"
)

// Sentinel errors for the stop kinds of chapter 4 that the existing
// errors.go does not have.
var (
	ErrTokenStale       = errors.New("relay token is stale")
	ErrHeadDrift        = errors.New("head drifted from the prompt head")
	ErrWrongBranch      = errors.New("not on the PR head branch")
	ErrPromptChanged    = errors.New("prompt file changed")
	ErrResultChanged    = errors.New("result file changed")
	ErrResultRejected   = errors.New("result file rejected")
	ErrMissingFile      = errors.New("handoff file missing")
	ErrNotRegular       = errors.New("handoff file is not a regular file")
	ErrSectionAmbiguous = errors.New("PR body section is ambiguous")
	ErrBodyTooLarge     = errors.New("PR body over the limit")
	ErrPRClosed         = errors.New("PR is not open")
	ErrBaseNotMain      = errors.New("PR base is not main")
	ErrInputsVersion    = errors.New("relay-inputs output version unknown")
)
```

## 4. エラーハンドリング設計 (Error Handling Design)

-   **止まる種類:** `relay-*` は、既存の `stop` の JSON（`fixprguard_guide.md` の 8 章）を使う。既存の種類のうち、`dirty-work-tree`・`cross-repository`・`git-state-changed`・`judged-set-changed`・`change-cap`・`build-checks-failed`・`git-failed`・`current-body-mention`・`response-rejected`・`failed` は、同じ意味で使う。次の種類を足す。

    | 種類 | 意味 | サブコマンド |
    |---|---|---|
    | `token-stale` | 識別子の版か、基準値の版が、今の道具のものと違う | 結果のフェーズのすべて |
    | `inputs-version` | `relay-inputs` の出力の形の版を、今の道具が知らない | `relay-prompt` |
    | `pr-closed`・`base-not-main` | 要件 AC-01 の条件 | `relay-check`・`relay-prompt`・`relay-take`・`relay-push`・`relay-section` |
    | `wrong-branch` | チェックアウトしているブランチが、PR の head のブランチでない | `relay-check`・`relay-prompt` と、結果のフェーズのすべて |
    | `head-drift` | プロンプトのフェーズでは、ローカルの HEAD と GitHub の PR の head が違う（要件 AC-01）。結果のフェーズでは、プロンプトの head と、ローカルの HEAD・push 先・GitHub の PR の head のどれかが違う | `relay-check`・`relay-prompt` と、結果のフェーズのすべて |
    | `missing-file`・`not-regular` | 受け渡しのファイルがないか、通常のファイルでない。`--findings-out` のファイルがすでにあるときは `not-regular` | `relay-prompt`・`relay-take`・`relay-changes`・`relay-finish`・`relay-record`・`relay-push`・`relay-section` |
    | `prompt-changed` | プロンプトのファイルの要約値が違う | `relay-take`・`relay-record` |
    | `result-changed` | 結果のファイルの要約値が、`relay-take` のときと違う | `relay-changes`・`relay-finish`・`relay-record`・`relay-push`・`relay-section` |
    | `result-rejected` | 結果のファイルの拒否。`rule` に要件 AC-18 の規則の名前だけを示す | `relay-take` |
    | `section-ambiguous` | 節か同じ識別子の小見出しが 2 つ以上ある、閉じないコードブロックがある | `relay-section` |
    | `body-too-large` | 書き換えた後の PR 本文が上限を超える | `relay-section` |

-   **報告の形:** どの止まり方でも、利用者には次のことを示す。結果のファイルの中身と PR 本文は示さない（要件 AC-18）。
    -   当たった条件の名前。
    -   コミットと push の状態（push していないコミットがあればその ID）。
    -   次にすること（3.10）。`git-state-changed` では調べることを示す。`head-drift`・`prompt-changed`・`token-stale` ではプロンプトの作り直しを示すが、作り直す前に、3.10 の `git-state-changed` のときと同じ順で状態を調べることを添える。`token-stale` では状態を比べておらず、`prompt-changed` はレビュアーの書き換えを示しうるためである。
-   **エージェントの側の失敗:** 次のときも、結果のフェーズは何も書かずに止まる。
    -   `decide relay-inputs` が失敗したとき（3.2）。
    -   系統や番号の答えが読めず、問い直しても決まらないとき。
    -   利用者が、指摘の数がレビュアーの報告と違うと答えたとき（3.9）。

## 5. セキュリティ考慮事項 (Security Considerations)

**`docs/dev/security.md`:** N/A（要件 4.2。製品のコードを変えない）。

**脅威モデル:** 下の図の矢印 A → B は、「A の値や操作が B に届きうる」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    EXT["外部のレビューのスレッド<br>（記録の行・タスク文書に由来）"]
    REV["レビュアー"]
    PF[("プロンプトのファイル")]
    RF[("結果のファイル")]
    BF[("build/ の下の名前")]
    GITS[("git の状態<br>hooks・config・監視の対象")]
    TAKE["fixprguard relay-take"]
    AG["結果のフェーズの<br>エージェント"]
    WR["fixprguard relay-finish・<br>relay-push・relay-section"]
    GH[("GitHub の PR")]

    EXT --> PF
    PF --> REV
    REV --> RF
    REV --> GITS
    REV --> PF
    REV --> BF
    RF --> TAKE
    GITS --> TAKE
    PF --> TAKE
    TAKE --> AG
    AG --> WR
    BF --> WR
    WR --> GH

    class PF,RF,BF,GITS,GH data
    class EXT,REV problem
    class TAKE,WR,AG enhanced

    subgraph Legend["Legend"]
        L1[("受け渡すデータ・状態")]
        L2["信頼しない書き手"]
        L3["このタスクで加える守り・手順"]
    end
    class L1 data
    class L2 problem
    class L3 enhanced
```

| 脅威 | 守り |
|---|---|
| レビュアーがプロンプトのファイルを書き換え、結果のフェーズの値を変える | 要約値を識別子で渡し、`relay-take` と `relay-record` が照合する（`prompt-changed`） |
| レビュアーが hooks・config・監視の対象のファイル（`.claude/` の下、`*.go` など）を書き換え、git の起動や build checks で実行させる | 結果のフェーズで最初に git を起動するのは `relay-take` で、手順はその前に何も起動しない（1.1）。`relay-take` は基準値を git の多くのコマンドより前に比べる（`git-state-changed`）。書き込みの各サブコマンドも比べ直す。止まったときは、プロンプトを作り直さずに調べる（3.10）。ただし、結果のフェーズのセッションが読む指示と設定の書き換えは、これでは防げない（下の「受け入れる危険」） |
| 前のプロンプトのレビュアーが書き換えた状態を、次のプロンプトの基準値に取り込ませる | `relay-prompt` は、ほかのプロンプトの記録が残っているとき、利用者に確かめるまで止まる（3.1） |
| レビュアーがコミットや push をして、古い範囲のレビューを新しい head に当てさせる | `head-drift` で止まる。push の直前と PR 本文の書き換えの直前にも確かめ直す |
| レビュアーが判定の後に結果のファイルを書き換えるか、書きかけのファイルを読ませる | 結果のファイルの要約値を `relay-take` が出し、書き込みのサブコマンドが照合する（`result-changed`）。判定の前に、指摘の数を利用者に確かめる（3.9） |
| レビュアーが `build/` の下の名前にリンクを先に置き、エージェントや道具に別のファイルを書かせる | エージェントはスクラッチパッドにだけ書き、指摘のファイルもスクラッチパッドに道具が新しく作る。道具は、`build/` にはリンクをたどらない開き方と、既存の名前を置き換えない付け替えで書く（3.1） |
| 結果のファイルの指示に従わせる（コマンドを走らせる、GitHub に書く、関係のないファイルを変える） | 本文は区切りのブロックで渡し、指示に従わない（要件 AC-20）。直す指摘の場所の外の変更は、利用者に確かめる（3.6.3）。書き込みは `fixprguard` の決まった操作だけで、承認された操作の外に出ない |
| 結果のファイルの文を GitHub に写させ、言及や issue を閉じるキーワードで通知や操作を起こす | GitHub に写すのは、形を確かめた宣言のモデル・系統と場所の値だけで、どれもコードスパンに入れる。コミットメッセージと節の文は、`@`・`<`・言及・閉じるキーワードを道具が拒否する（3.6.3・3.8） |
| 記録の行を偽り、`decide` の判定（レビュー済み、クロスチェックの記録、上位モデルのレビュー）を通す | 修正のコミットの本文は、行ごとに決まった形だけを受け付け、記録の行を書けない。受け渡しのレビューの記録の行は道具が組み立て、`decide` はそれを読まない（3.7） |
| 大きすぎるか形の崩れた結果のファイルで、道具やエージェントを止める | 1 MiB と 30 件の上限、閉じないコードブロックの拒否（3.6.2）。指摘の本文は標準出力でなくファイルで渡す（3.6.1） |
| 秘密のファイルを読ませる、プロンプトに秘密を入れる | プロンプトに入るのは、リポジトリのファイルへの参照と記録の行・タスク文書の内容だけで、秘密の値は入らない。レビュアーにも結果のフェーズにも、秘密のファイルを読むことを禁じる（要件 AC-03・AC-22） |

**受け入れる危険:** 次の危険は、守りで閉じずに受け入れる。

-   **自己申告:** レビュアーのモデル・系統・見た範囲は自己申告で、確かめられない（ADR-0060 の「結果」）。
-   **レビュアーが作る識別子:** レビュアーは同じ利用者として `fixprguard` を走らせられる。状態を書き換えた後に自分で `relay-prompt` を走らせれば、書き換えた状態を基準値とする識別子を作り、利用者に示しうる。識別子は不透明なので、利用者は見分けられない。プロンプトはレビュアーに道具を走らせることとコマンドを示すことを禁じ、手順は識別子をプロンプトのフェーズの報告から写すよう利用者に示す（3.5）。`relay-take` の報告は、プロンプトの head と作った時刻を示す。これより強い守りはなく、この危険を受け入れる。
-   **結果のフェーズのセッションが読む指示と設定:** 結果のフェーズのセッションは、`relayreview.md`・`CLAUDE.md`・`.agents/skills/relayreview/SKILL.md`・`.claude/settings*.json` を作業ツリーから読み、`relay-take` より前にそれに従う。レビュアーがこれらを書き換えると、書き換えた手順が `relay-take` を飛ばしうる。手順の正本は作業ツリーにある（要件 AC-32）ので、手順の中では防げない。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) が、チェックアウトした `CLAUDE.md` と `.claude/commands/` を攻撃者が書ける場合には守りが働かないとしているのと同じ危険で、受け入れる。新しいセッションが書き換えられた設定の hooks を使うかは、確かめていない。
-   **ハーネスの起動時の git:** 結果のフェーズのセッションを始めるとき、ハーネスが自分で `git status` などを走らせることがある。そのとき、書き換えられた config（`core.fsmonitor` など）が働きうる。手順はこれを止められない。`/fixpr` の基準値の窓の中には外の書き手がいないが、受け渡しのレビューの窓の中にはレビュアーがいるので、`fixprguard` が受け入れている危険より広い。
-   **作業ツリーの外の書き込み:** 基準値が比べない場所への書き込みは見つけられない。ユーザーの設定のファイル、`PATH` の上のプログラム、`fixprguard` のバイナリ自身などである。`fixprguard` と状態チェックも同じ危険を受け入れている（`fixprguard_guide.md` の 7.2、ADR-0050 の決定 6）。
-   **入力のファイルの書き換え:** `relay-prompt` に渡す `relay-inputs` の出力のファイルのうち、道具が求め直せない行は、エージェントが書き換えうる（3.5）。
-   **正当な書き込みによる止まり:** レビュアーのセッションが `.claude/` の下に書くと（許可の答えの保存など）、結果のフェーズが `git-state-changed` で止まる。外部のレビューの全体を、やり直すことになりうる。手順は、プロンプトのフェーズの報告で、残る許可を与えないよう示す（3.5）。
-   **PR 本文の上書き:** PR 本文を読んでから書くまでの間の、ほかの人の編集は上書きされる（3.8）。
-   **節が落ちる:** `/fixpr` の Phase 6 や `/runpr` の通常の進め方への戻しが、節を落としうる（1.2）。

## 6. 処理フロー詳細 (Processing Flow Details)

**結果のフェーズの流れ:** 下の図の矢印は処理の順を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    S(["/relayreview PR take 識別子"]) --> T["relay-take"]
    T -->|"止まる"| STOP1["止まる<br>（何も書かない）"]
    T -->|"通る"| CNT{"指摘の数は<br>レビュアーの報告と同じか"}
    CNT -->|"いいえ"| STOP1
    CNT -->|"はい"| J["反証と判定"]
    J --> Q["任意・未検証の選択<br>実行関連の確かめ"]
    Q --> FIXQ{"直すものがあるか"}
    FIXQ -->|"ない"| SEC0["節の文を書く"]
    SEC0 --> CHK0["relay-section --check"]
    FIXQ -->|"ある"| E["直す"]
    E --> CH["relay-changes"]
    CH -->|"終了コード 3"| CONF{"利用者が認めるか"}
    CONF -->|"いいえ"| REV["その変更を戻す"]
    REV --> CH
    CONF -->|"はい"| FIN["relay-finish"]
    CH -->|"終了コード 0"| FIN
    CH -->|"止まる"| STOP2
    FIN -->|"build checks の失敗"| E
    FIN -->|"止まる"| STOP2["止まる<br>（3.10 の対処を示す）"]
    FIN -->|"通る"| REC["relay-record"]
    REC -->|"止まる"| STOP2
    REC -->|"通る"| SEC1["節の文を書く"]
    SEC1 --> CHK1["relay-section --check"]
    CHK1 -->|"止まる"| STOP2
    CHK1 -->|"通る"| PUSH["relay-push"]
    PUSH -->|"止まる"| STOP2
    PUSH -->|"通る"| WRITE["relay-section"]
    CHK0 -->|"止まる"| STOP3["止まる<br>（書いていない）"]
    CHK0 -->|"通る"| WRITE
    WRITE -->|"止まる"| STOP2
    WRITE -->|"通る"| END(["報告"])

    class S,END process
    class T,FIN,REC,CH,PUSH,WRITE,CHK0,CHK1 enhanced
    class J,Q,E,SEC0,SEC1,REV,CNT,FIXQ,CONF newpkg
    class STOP1,STOP2,STOP3 problem

    subgraph Legend["Legend"]
        L1["始まりと終わり"]
        L2["道具の呼び出し"]
        L3["エージェントの判断と作業・利用者への問い"]
        L4["止まる"]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
    class L4 problem
```

-   **修正のコミットの後の build checks の失敗:** `relay-finish` が `build-checks-failed` で止まったときは、`/fixpr` と同じく、エージェントが直してから `relay-changes` からやり直す。直せないときは、修正を戻して利用者に示し、その指摘を「直さなかった」と記録する。
-   **終わりの報告（要件 AC-31）:** 区分ごとの数、直した指摘、修正のコミットと記録のコミットと push の結果、PR 本文に書いた小見出しを示す。修正のコミットがあるときは、マージの前のクロスチェックが `/runpr` で見ることも示す。

## 7. テスト戦略 (Test Strategy)

-   **`internal/relayinputs` の単体テスト:** 系統と系列の形、出力の行と答えの行の書き出しと読み取りの往復、形の誤りの拒否。
-   **`decide relay-inputs` の単体テスト:** 一時的なリポジトリに記録の行を持つコミットを作り、次のことを確かめる。
    -   範囲、作成者の記録（複数の ID を持つ行を含む）と範囲を持たないコミット、中身のないコミットの除き方（計画書のチェックボックスと、ほかの行の変更）。
    -   クロスチェックの `run` と `not run`、`scope-in` と `must-see`、古い形の行。
    -   PR の種類（3.4 の表のすべての行）、周りのファイルと上限。
    -   表にない ID の `unknown`、表の形の誤りと重なりの失敗。
-   **`decide` が受け渡しのレビューの記録の行を数えないこと:** 同じ枝に `Relay review: run …` の行を持つ空のコミットを足しても、`review-records` の各モードと `high-review` の出力が変わらないことを確かめる（ADR-0060 の「結果」）。
-   **`fixprguard relay-*` の単体テスト:** 次のものを確かめる。
    -   識別子の形と版（`token-stale`）、要約値の照合（`prompt-changed`・`result-changed`）。
    -   基準値の比べ（hooks・config・監視の対象のファイルを書き換えた場合、HEAD を進めた場合、ブランチを切り替えた場合）と、止まる種類への振り分け。止まった時点の記録と、プロンプトごとの記録が前のプロンプトの記録を消さないこと。
    -   `build/` とファイルの種類（シンボリックリンク、ディレクトリ）と、プロンプトのファイルの名前にリンクやファイルが先に置かれていれば書かずに止まること。
    -   値の出どころの照合（`range` の違い、答えの過不足、モデルの ID の文字）。
    -   結果のファイルの検査の各規則と、形の合わない指摘。規則ごとに、その規則だけが当たる入力を使い、ほかの規則が当たらないことも確かめる（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。コードブロックの中の区切りも含める。
    -   コミットメッセージの行の形と文字の拒否（`@`、`<`、言及、閉じるキーワード、決まった形でない行）。
    -   確かめる変更の判定（指摘の場所の外、実行関連ファイル、通常のファイルでないもの）と、`--accept-execution`。
    -   HEAD の規則の種類と、記録の行の組み立てと数の照合。
    -   push の前の確かめ（結果のファイルの照合を含む）。
    -   節の置き換えの表のすべての行、訂正の段落の位置、閉じないコードブロック、上限。

    GitHub は、既存のテストと同じく偽の `gh` で置き換える。
-   **文書のガード:** 3.13 のテストを更新する。手順の文の意味は、テストせず、PR のレビューで読む（`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」）。
-   **結合の確かめ:** 実装の最後の PR で、実際の PR に対して 2 つのフェーズを手で走らせ、その記録を PR 本文に残す。
-   **セキュリティのテスト:** 上の単体テストのうち、次のものが 5 章の守りのテストに当たる。
    -   基準値の比べと、記録の扱い。
    -   要約値の照合。
    -   リンクをたどらない書き込み。
    -   本文の行の形と文字の拒否。
    -   確かめる変更の判定。
    -   `decide` が行を数えないこと。

各テストは、守る処理を壊して落ちることを確かめる（`CLAUDE.md` の「Every test must be able to fail for its stated reason」）。

## 8. 実装の優先順位 (Implementation Priorities)

**前提と順序:** 実装は、タスク 0151 が `main` に入った後に始める（要件 5 章）。

-   **タスク 0151 のマージの前のクロスチェック:** 要件 5 章による。修正のコミットを、マージの前のクロスチェックに見させるためである。
-   **タスク 0152 との順序:** 0152 は `fixprguard` の基準値の版を変える。どちらが先に `main` に入ってもよく、後から入る側が他方に合わせる。識別子は基準値の版を含むので、食い違いは `token-stale` で止まる。

**順序:** 次の 3 つの PR に分ける。

1.  **`internal/relayinputs`、`decide relay-inputs`、「Model families」の表:** main ビルド型ツールなので、ツールを先に `main` に入れる（`dev_tools.md` の「Rule 4」）。`_context.md` の表、`decide` の文書、`decide-launcher.sh` の `EXTRACT_PATHS` を含む。
2.  **`fixprguard` の `relay-*`:** プロトコル番号を `main` の値 + 1 にする。`fixprguard_guide.md`、既存の呼び出しの番号、ガードのテストを含む。利用者は、この PR の `/runpr` の前に、ブランチからツールを入れ直す。
3.  **`/relayreview` の手順と文書:** `relayreview.md`、Antigravity の入口、`CLAUDE.md`、`_context.md` の「Guard tool」の行、`review_system.md`、用語集、`requirements_process.md`、`adr.md`、ADR-0060 の食い違いの段落の削除。最後に、結合の確かめを行う。

PR の境界とモデルの要件は、計画書で決める。

## 9. 将来の拡張性 (Future Extensibility)

-   **mk* や `/runplan` への組み込み:** 3.11 の分け方で、PR に依存しない節を共有の手順に移す。GitHub を読む確かめを外す引数を `relay-prompt` と `relay-take` に足せば、PR を作る前に走らせられる。そのときは、記録の行から PR の説明の節を書く（クロスチェックの部分レビューと同じ形）。組み込むタスクが、要件 AC-32 の正本の置き場所と ADR-0060 を変える。
-   **自動の呼び出し:** chief や staff（#928、#1280）が、プロンプトのファイルのパスをほかのペインや CLI に渡し、結果のファイルを待つ形で足せる。受け渡しの契約は変わらない。
-   **系統の表の追加:** 新しいモデルは、「Model families」の表に行を足すだけでよい。`decide` は `origin/main` から読むので、入れ直しは要らない。
-   **効果の分析:** 記録の行の値は決まった形なので、`git log` から PR ごとの区分の数と系統の比べを集計できる。

## 付録 A. 要件の受け入れ基準と設計の対応

| AC | 設計の節 |
|---|---|
| AC-01 | 3.5（`relay-prompt` の確かめ）、3.6（`relay-check`）、3.6.1 |
| AC-02 | 3.2、3.4、3.5 |
| AC-03〜AC-07 | 3.5、3.6.2 |
| AC-08 | 3.1、3.5 |
| AC-09 | 2.3、3.1、3.5（HEAD をプロンプトの head にしたまま読む指示、利用者に示すこと） |
| AC-10 | 3.2、3.3 |
| AC-11 | 3.3、3.4 |
| AC-12 | 3.2（`scope-in`・`must-see`）、3.5（エージェントが材料に書く） |
| AC-13 | 3.3（系列の比べ）、3.6.2（比べの結果）、3.8 |
| AC-14 | 3.1、3.6.1 |
| AC-15・AC-16 | 3.6.1、3.6.4 |
| AC-17〜AC-19 | 3.6.2 |
| AC-20 | 1.1、3.6.1、3.6.2、3.6.3、3.8 |
| AC-21〜AC-24 | 3.9、3.6.3 |
| AC-25 | 1.2（README の同期）、3.6.3、3.7 |
| AC-26・AC-27 | 3.8 |
| AC-28・AC-29 | 3.6.3、3.8、3.10 |
| AC-30 | 3.6.3、3.7 |
| AC-31 | 6 章 |
| AC-32 | 2.1、2.2、3.11 |
| AC-33・AC-34 | 3.12 |
| AC-35 | 3.12 |
| AC-36 | 3.12（要件定義の PR で満たされている） |
| AC-37 | 3.12 |
| AC-38 | 3.12 |
| AC-39 | 3.6、3.6.3 |
| AC-40 | 3.12 |

## 付録 B. 設計への申し送り（design_handoff.md）の扱い

| 項目 | 扱い |
|---|---|
| H-01 | 受け渡しの検査を `fixprguard relay-take` に、読み取りを `decide relay-inputs` に置いた（1.2）。欄の見出し、宣言の終わりの印、コードブロック、場所の種類の語は 3.6.2 |
| H-02 | 識別子の形とファイルの名前は 3.1。要約値は SHA-256。プロンプトを作り直すと識別子とファイルが新しくなるので、前のプロンプトの結果のファイルが新しいプロンプトの名前で読まれることはない。ただし、ほかの識別子の結果のフェーズが push すると head が進むので、残りの識別子の結果のフェーズは `head-drift` で止まる |
| H-03 | 「Model families」の表を `_context.md` に置き、`decide` が引く。表にない ID と、同じ系統のときのレビュアーの系列は、利用者に問う（3.3） |
| H-04 | `fixprguard` を広げる（1.2）。修正の範囲は直す指摘の場所のファイルとし、ほかの変更と実行関連ファイルは、`relay-changes` の終了コード `3` と `relay-finish` の `--accept-execution` で、build checks の前に守る（3.6.3）。止まった後の仕上げは 3.10 |
| H-05 | プロンプトのフェーズの基準値を識別子で渡し、結果のフェーズで比べて、違えば止まる（1.2、3.6.1）。結果のフェーズは `relay-take` より前に git を起動しない（1.1） |
| H-06 | PR の種類と周りのファイルの規則は 3.4。プロンプトの値の区画・禁止事項・結果のファイルの形は道具が、役割と観点と材料はエージェントが書く（3.5） |
| H-07 | 一覧を会話に示し、3 つの選択肢と番号の問いにする（3.9） |
| H-08 | 節と小見出しの形、訂正の段落の位置、置き換えの規則、上限は 3.8。節が落ちる危険と上書きの危険は受け入れる（1.2、5 章） |
| H-09 | 接頭辞は `Relay review: `、形は 3.7。記録の行は、別の空の記録のコミットに置く |
| H-10 | 手順と道具の分け方は 3.11 |

## 変更履歴

- 2026-12-04 承認（isseis、#1317）
- 2026-12-08 draft への戻し：relay-take が取り込みの記録を書き、後のサブコマンドが指摘の分け方をそれで保つ；判定した集合の識別子に結果のファイルの要約値を含める；relay-section の --check も、gh の後に HEAD が動けば止まる（#1362）
- 2026-12-08 承認（isseis、#1362）
- 2026-12-08 セッション中の再承認：relay-take が、要約値を確かめたプロンプトの値（識別子・範囲・PR の種類・作成者とクロスチェックのモデル）を出力し、結果のフェーズはプロンプトのファイルを読まない（isseis、#1367）
