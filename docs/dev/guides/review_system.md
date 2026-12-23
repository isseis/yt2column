# レビュー体制のガイド

本書は、開発フロー（`/mkreq` から `/runpr` まで）に組み込まれたレビューの全体像を解説する。どの段階で何のレビューが走り、それぞれが何を受け持ち、どのモデルの系統で走り、どの利用枠を消費するかを、1 か所で見渡せるようにする。

-   **範囲:** 今のレビュー体制の解説だけである。再設計の案は書かない。再編は [#1104](https://github.com/isseis/yt2column/issues/1104) の各段階で扱う。
-   **正本との関係:** 手順とチェックリストの正本は、`.claude/commands/` の各コマンドの定義と `_lib/` の共通の手順である。決定の理由の正本は各 ADR である。本書はそれらを要約してリンクするだけで、手順の細部（ステップ番号、チェックリストの項目、記録行の文法、具体的なモデルの名前）は写さない。本書と正本が食い違えば、正本に従う。

## 扱わないもの

-   **機械的な検査:** グリーンゲート（[_context.md](../../../.claude/commands/_context.md)）、`make doc-guard`（[Makefile](../../../Makefile)）、CI（[.github/workflows/](../../../.github/workflows/)）、`mergepr` の検査（[mergepr_guide.md](mergepr_guide.md)）、`fixprguard` の検査（[fixprguard_guide.md](fixprguard_guide.md)）などは、判断を伴うレビューではないので扱わない。

## 本書を最新に保つ決まり

全体像の水準の事実を変える PR は、同じ PR で本書を直す。決まりの決定は [ADR-0013](../adr/0013-review-setup.md) の決定 2 にある。全体像の水準の事実は、次のものである。

-   レビューの追加と削除
-   レビューが走る段階・順序・並行して走るか・走る条件
-   各レビューの対象と、受け持つもの・見ないもの
-   実施者と役割
-   レビューするモデルの系統と系列
-   消費する利用枠
-   ハーネスごとに役割を起動できるかと、起動できないときの扱い（引き継ぎを含む）
-   記録行の種類と、判定のツール `decide` が決めること
-   各レビューの正本の置き場所と、関係する ADR

**迷ったときの判断:** PR の変更によって、本書のどの記述であれ正しくなくなるなら、その PR が本書を直す。手順の細部（ステップ番号、チェックリストの個々の項目、記録行の文法）だけを変える PR は、本書を直さずに済む。

## 1. 全体像

開発フローのレビューは、5 つの流れに分けて示す。文書の PR、実装の PR、PR を作成してからマージするまで、Antigravity での引き継ぎ、作成コマンドが人のレビューより前に依頼する手動の PR レビューである。5 枚の図は同じ記法で描く。

-   **色（誰が行うか）:**
    -   **人（緑、太枠）:** 人が決める、または人がレビューする。
    -   **エージェント（橙）:** ハーネスのモデルが行う。動作に揺れがある。ラベルの括弧の中は、モデルを決める役割（2.1 と 2.7）。
    -   **外部のサービス（桃）:** CodeRabbit CLI や手動の PR レビューなど、手元で制御できないモデルが行う。動作に揺れがあり、割り当てが切れると走らない。
    -   **ツール（青）:** スクリプト、判定のツール `decide`、`fixprguard`、`make` の検査など、モデルを使わないプログラムが行う。同じ入力には同じ結果を返す。
-   **形（何をするか）:** 四角はレビュー、角の丸い四角はレビューでない手順（判断、コミット、待つことなど）、菱形は条件である。条件の色は、誰が決めるかを示す。青の条件は判定のツールや検査が決め、橙の条件はセッションのモデルが計画や記録を読んで決める。円は流れの始まり、二重丸は終わりで、実施者を示さないので灰色にする。条件の中身は短く書き、細部は 2 章の表の「走る条件」の列に任せる。
-   **辺:**
    -   **並行して走るもの:** 1 つのノードから「並行」の 2 本の辺で分け、合流するノードで受ける。
    -   **点線:** レビューが走れなかったときの経路である。「走らなかった」を記録して先へ進むか、勧めを安全な側に倒す。
    -   **灰色の細い辺と、薄い「止まる」の二重丸:** 例外の経路である。止まったら、人が理由に対処し（`main` の取り込みを含む）、同じコマンドを開始から走らせ直す。止まる箇所は主なものだけを描き、判定のツールのビルドの失敗や作業ツリーの汚れなど、どこでも起こりうるものは描かない。
-   **図に出る用語:** ハーネス、重い側・軽い側、merge check、実装モデル要件は 2 章（2.1 と 2.7、2.3 の表）で、記録行・実装の記録・チェックポイントの印・判定のツール `decide` は 4 章で説明する。通常の進め方と簡易な進め方は [requirements_process.md](../conventions/requirements_process.md) の「Review Flow」と「Simple Process」にある。

### 1.1. 文書の PR

文書のコマンド（`/mkreq`・`/mkarch`・`/mkplan`）は、人に未決の判断を問うてから文書を書き、セルフレビューと `japrose` を経て、共通の引き渡しに入る。承認済みの計画書に PR の境界を入れる経路（[pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md)）は共通の引き渡しを通らず、`/runpr` の作成の経路で PR を開く。共通の引き渡しは、PR を開く前にローカルの CLI レビューを走らせない。PR を開く前のレビューは、クロスチェックの部分レビューだけである。チェックポイントでクロスチェックの記録を確かめ、クロスチェックが見ていないコミットがあれば、部分レビューを単独で走らせる（単独の経路）。新しいブランチには記録がないので、初めのチェックポイントで必ず走る。指摘はセッションが単独でトリアージし、直したコミットは修正の範囲として記録に残る。その修正を PR を開く前に見直すレビューはなく、`/runpr` のマージの前のクロスチェック（1.3）が見る。push の直前にもう一度、クロスチェックの記録を確かめ、手動の PR レビューが必要かを判定する（1.5）。

ここでの「見た」は記録があることで、クロスチェックが走れずに「走らなかった」と記録した範囲も含む。その範囲は実際には見られないまま、PR の説明に「走らなかった」の行として載り、単独の `/crosscheck` で見直せる（2.6）。チェックポイントと push の直前の判定は、記録を残さずに止まった範囲（引き継ぎなど）と、走らせ直す前にブランチに入ったコミット（人の手直し、前の実行の途中までのコミット、`main` の取り込みのマージコミット）を拾うためにある。

```mermaid
flowchart TD
    classDef human fill:#e8f5e8,stroke:#2e8b57,stroke-width:3px,color:#006400;
    classDef agent fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef external fill:#ffe8f5,stroke:#d946ef,stroke-width:1px,color:#701a75;
    classDef determ fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef neutral fill:#f2f2f2,stroke:#888888,stroke-width:1px,color:#333333;
    classDef stopnode fill:#ffffff,stroke:#bbbbbb,stroke-width:1px,color:#999999;

    START(("コマンドの開始<br>（走らせ直しを含む）"))
    ASK("未決の判断を人に問う<br>（/mkreq は進め方も）")
    WRITE("文書を書く<br>（/mkreq の簡易な進め方は 3 文書）")
    SIMPLE{"簡易な進め方か"}
    SELF["セルフレビュー<br>（/mkreq は単体、/mkarch はパネル、<br>/mkplan は既定が単体で条件によりパネル）<br>（セッションのモデル）"]
    PHASES{"/mkplan で、<br>フェーズが 2 つ以上か"}
    PRB["PR の境界のレビュー<br>（セッションのモデル）"]
    RISK{"危険が高いか<br>（計画がパネルで見るものか、<br>除外の判断を人が上書きしたか）"}
    THREE["3 文書をまとめたレビュー<br>（セッションのモデル）"]
    PERDOC["文書ごとに、それぞれの<br>コマンドのレビュー<br>（セッションのモデル）"]
    JA["japrose<br>（standard）"]
    COMMIT("修正のコミット")
    CP{"チェックポイント:<br>クロスチェックが見ていない<br>コミットがあるか"}
    XC["クロスチェックの部分レビュー<br>（単独の経路。/mkreq・/mkarch は<br>重い側、/mkplan は軽い側）"]
    MC["merge check<br>（high）"]
    TRI("指摘のトリアージと修正<br>（セッションのモデル）")
    README{"英語版の README が<br>README.md とずれているか"}
    TR["README の同期の<br>翻訳のレビュー<br>（セッションのモデル）"]
    GUARD("文書のガード")
    PP{"push の直前:<br>クロスチェックが見ていない<br>コミットがあるか"}
    REM2["見ていないコミットの<br>クロスチェック<br>（単独の部分レビューか merge check）"]
    RECHK("README の同期・文書のガード・<br>記録の最後の確かめ")
    PR((("要否の判定と<br>PR の作成（1.5）")))
    STOP1((("止まる")))
    STOP2((("止まる")))
    STOP3((("止まる")))

    START --> ASK
    ASK --> WRITE
    WRITE --> SIMPLE
    SIMPLE -->|"いいえ"| SELF
    SIMPLE -->|"はい"| RISK
    SELF --> PHASES
    PHASES -->|"はい"| PRB
    PHASES -->|"いいえ"| JA
    RISK -->|"高くない"| THREE
    RISK -->|"高い"| PERDOC
    PRB --> JA
    THREE --> JA
    PERDOC --> JA
    JA --> COMMIT
    COMMIT --> CP
    CP -->|"ある<br>（新しいブランチでは必ず）"| XC
    CP -->|"未確認の<br>マージコミットだけがある"| MC
    CP -->|"なく、未確認の<br>マージコミットもない"| README
    XC --> TRI
    XC -.->|"走れなければ<br>not run を記録"| README
    MC --> TRI
    MC -.->|"走れなければ<br>not run を記録"| README
    TRI -->|"修正の範囲を記録"| README
    README -->|"はい"| TR
    README -->|"いいえ"| GUARD
    TR --> GUARD
    GUARD -->|"落ちれば直して<br>やり直す"| GUARD
    GUARD --> PP
    PP -->|"あるか、未確認の<br>マージコミットがある"| REM2
    PP -->|"なく、未確認の<br>マージコミットもない"| PR
    REM2 --> RECHK
    RECHK --> PR
    TRI --> STOP1
    TR --> STOP2
    RECHK --> STOP3

    class START,PR neutral
    class ASK human
    class STOP1,STOP2,STOP3 stopnode
    class WRITE,SELF,PRB,THREE,PERDOC,JA,XC,MC,TRI,TR,REM2,SIMPLE,PHASES,RISK agent
    class COMMIT,CP,README,GUARD,PP,RECHK determ

    subgraph LegendActor["Legend: 誰が行うか（色）"]
        direction TB
        L1["人"] ~~~ L2["エージェント"] ~~~ L3["外部のサービス"] ~~~ L4["ツール"]
    end
    subgraph LegendKind["Legend: 何をするか（形）"]
        direction TB
        L5["レビュー"] ~~~ L6("レビューでない手順") ~~~ L7{"条件"}
    end
    class L1 human
    class L2 agent
    class L3 external
    class L4 determ
    class L5,L6,L7 neutral
    linkStyle 32,33,34 stroke:#bbbbbb,stroke-width:1px;
```

-   **ローカルの CLI レビューは走らない:** `/mkreq`・`/mkarch`・`/mkplan` が開くタスク文書の PR では、CodeRabbit CLI は PR を開く前にも、PR を作成した後にも見ない。例外は、承認済みの計画書に PR の境界を入れる経路である。この経路は `/runpr` の単独の変更の作成の経路で PR を開くので、PR を開く前にローカルの CLI レビューが走り、クロスチェックの部分レビューは走らない。
-   **見ていないコミットのクロスチェック:** チェックポイントと push の直前で、クロスチェックが見ていないコミットがあれば、単独の部分レビューを走らせる。確かめていないマージコミットだけが残っていれば、merge check を走らせる。
-   **チェックポイントの後のコミット:** README の同期と文書のガードの修正は、チェックポイントの印の後にあるので、クロスチェックの記録を無効にしない。どのレビューも見ていないまま PR に入り、PR の説明に挙がる。マージの前のクロスチェックが見る。
-   **手動の PR レビュー:** 判定の結果によっては、PR を開いた直後、人のレビューより前に走る（1.5）。
-   **Antigravity の重い側:** `/mkreq`・`/mkarch` を Antigravity で走らせると、重い側のクロスチェックを起動できないので、チェックポイントで push の前に止まって Claude Code に引き継ぐ（1.4）。

### 1.2. 実装の PR（`/runplan`）

`/runplan` は、フェーズグループごとに、コードのレビューとテストのレビューを走らせる。実装が決定の変更に当たれば、実装を止めて人に問う。PR の前の最後のフェーズグループでは、ブランチ全体のローカルの CLI レビューと軽い側のクロスチェックの部分レビューが並行する。ローカルの CLI レビューは PR ごとに 1 回の試行で、ブランチに試行の記録がすでにあれば走らせず、クロスチェックだけを走らせる。PR のチェックポイントでは、クロスチェックの記録を確かめた後、グリーンゲートを通し、PR の前の手順（ローカルの CLI レビューの安全網と上位モデルのレビュー、どちらも条件付き）を経て、共通の引き渡しに合流する。

```mermaid
flowchart TD
    classDef human fill:#e8f5e8,stroke:#2e8b57,stroke-width:3px,color:#006400;
    classDef agent fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef external fill:#ffe8f5,stroke:#d946ef,stroke-width:1px,color:#701a75;
    classDef determ fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef neutral fill:#f2f2f2,stroke:#888888,stroke-width:1px,color:#333333;
    classDef stopnode fill:#ffffff,stroke:#bbbbbb,stroke-width:1px,color:#999999;

    START(("コマンドの開始<br>（走らせ直しを含む）"))
    IMPL("フェーズグループの実装<br>（セッションのモデル）")
    DCQ{"決定の変更に<br>当たったか"}
    ASK("人に問う")
    CODE["コードのレビュー<br>（セッションのモデル）"]
    TESTQ{"テストを<br>足したか変えたか"}
    TEST["テストのレビュー<br>（セッションのモデル）"]
    LAST{"PR の前の最後の<br>フェーズグループか"}
    ATT{"ブランチに、ローカルの CLI の<br>試行の記録があるか"}
    CLI["ブランチ全体の<br>ローカルの CLI レビュー<br>（PR ごとに 1 回の試行）"]
    XCQ{"クロスチェックが見ていない<br>コミットがあるか"}
    XC["軽い側のクロスチェックの<br>部分レビュー（PR の全コミット）"]
    TRI("指摘のトリアージと修正<br>（セッションのモデル）")
    REC("実装の記録とレビューの記録")
    NEXT{"次は何か"}
    CP{"チェックポイント:<br>クロスチェックが見ていない<br>コミットがあるか"}
    REM1["見ていないコミットの<br>クロスチェック<br>（単独の部分レビューか merge check）"]
    GG("グリーンゲート")
    B1{"安全網: ブランチに、<br>ローカルの CLI の<br>試行の記録があるか"}
    BCLI["ブランチ全体の<br>ローカルの CLI レビュー"]
    B2{"上位モデルのレビューが必要か<br>（実装モデル要件と実装の記録）"}
    HIGH["上位モデルのレビュー<br>（high）"]
    README{"英語版の README が<br>README.md とずれているか"}
    TR["README の同期の<br>翻訳のレビュー<br>（セッションのモデル）"]
    GG2("グリーンゲート")
    REDO{"上位モデルのレビューが<br>必要か（決め直す）"}
    HIGH2["上位モデルのレビュー<br>（high）"]
    PP{"push の直前:<br>クロスチェックが見ていない<br>コミットがあるか"}
    REM2["見ていないコミットの<br>クロスチェック"]
    REDO2{"上位モデルのレビューが<br>必要か（決め直す）"}
    HIGH3["上位モデルのレビュー<br>（high）"]
    RECHK("README の同期・グリーンゲート・<br>記録の最後の確かめ")
    PR((("要否の判定と<br>PR の作成（1.5）")))
    STOP1((("止まる")))
    STOP2((("止まる")))
    STOP3((("止まる")))
    STOP4((("止まる")))
    STOP5((("止まる")))

    START --> IMPL
    IMPL --> DCQ
    DCQ -->|"はい"| ASK
    ASK -->|"答えを受けて続ける"| IMPL
    DCQ -->|"いいえ"| CODE
    CODE --> TESTQ
    TESTQ -->|"はい"| TEST
    TESTQ -->|"いいえ"| LAST
    TEST --> LAST
    LAST -->|"いいえ"| REC
    LAST -->|"はい"| ATT
    ATT -->|"ない（並行）"| CLI
    ATT -->|"ない（並行）"| XCQ
    ATT -->|"ある（CLI は<br>走らせない）"| XCQ
    XCQ -->|"ある"| XC
    XCQ -->|"ない"| TRI
    CLI --> TRI
    CLI -.->|"走れなければ<br>not run を記録"| TRI
    XC --> TRI
    XC -.->|"走れなければ<br>not run を記録"| TRI
    TRI --> REC
    REC --> NEXT
    NEXT -->|"同じ PR のフェーズグループ"| IMPL
    NEXT -->|"PR のチェックポイント"| CP
    CP -->|"あるか、未確認の<br>マージコミットがある"| REM1
    CP -->|"なく、未確認の<br>マージコミットもない"| GG
    REM1 --> GG
    GG -->|"落ちれば直して<br>やり直す"| GG
    GG --> B1
    B1 -->|"ない"| BCLI
    B1 -->|"ある"| B2
    BCLI --> B2
    BCLI -.->|"走れなければ<br>not run を記録"| B2
    B2 -->|"必要"| HIGH
    B2 -->|"必要ない"| README
    HIGH --> README
    README -->|"はい"| TR
    README -->|"いいえ"| GG2
    TR --> GG2
    GG2 -->|"直すコミットができた"| REDO
    GG2 -->|"通った"| PP
    REDO -->|"必要"| HIGH2
    REDO -->|"必要ない"| PP
    HIGH2 --> PP
    PP -->|"あるか、未確認の<br>マージコミットがある"| REM2
    PP -->|"なく、未確認の<br>マージコミットもない"| PR
    REM2 --> REDO2
    REDO2 -->|"必要"| HIGH3
    REDO2 -->|"必要ない"| RECHK
    HIGH3 --> RECHK
    RECHK --> PR
    REM1 --> STOP1
    HIGH --> STOP2
    TR --> STOP3
    BCLI --> STOP4
    RECHK --> STOP5

    class START,PR neutral
    class ASK human
    class STOP1,STOP2,STOP3,STOP4,STOP5 stopnode
    class IMPL,DCQ,CODE,TESTQ,TEST,LAST,XC,TRI,NEXT,REM1,HIGH,TR,HIGH2,REM2,HIGH3 agent
    class CLI,BCLI external
    class ATT,XCQ,REC,CP,GG,B1,B2,README,GG2,REDO,PP,REDO2,RECHK determ

    subgraph LegendActor["Legend: 誰が行うか（色）"]
        direction TB
        L1["人"] ~~~ L2["エージェント"] ~~~ L3["外部のサービス"] ~~~ L4["ツール"]
    end
    subgraph LegendKind["Legend: 何をするか（形）"]
        direction TB
        L5["レビュー"] ~~~ L6("レビューでない手順") ~~~ L7{"条件"}
    end
    class L1 human
    class L2 agent
    class L3 external
    class L4 determ
    class L5,L6,L7 neutral
    linkStyle 51,52,53,54,55 stroke:#bbbbbb,stroke-width:1px;
```

-   **ローカルの CLI レビューは PR ごとに 1 回:** 試行は、ブランチ全体（`main` との分岐点から）を 1 回だけ見る。始める前に「試行を始めた」印の空のコミットを作るので、試行の途中で止まった実行を走らせ直しても、CLI をもう一度呼ばない。CLI が失敗しても待たず、呼び直さずに「走らなかった」を記録する。トリアージで直したコミットも CLI に見せず、その範囲を「走らなかった」として記録する。それらは `/runpr` のマージの前のクロスチェック（1.3）が見る。例外として、`/runplan` が自分で依頼した手動の PR レビューの指摘を直したときは、その修正の範囲だけを CLI がもう 1 回見る（1.5）。
-   **安全網:** どのフェーズグループも最後と判断されず、ブランチに試行の記録がないまま PR のチェックポイントに来たときだけ、PR の前の手順の初めにブランチ全体のローカルの CLI レビューを走らせる。試行の記録があれば、「走らなかった」の記録しかなくても走らせ直さない。
-   **共通の引き渡しとの違い:** README の同期から後は、手動の PR レビューの要否の判定（1.5）を含めて、共通の引き渡しと同じである。ただし、`/runplan` では、共通の引き渡しのチェックポイントを PR のチェックポイントで先に済ませているので、引き渡しの中ではもう一度走らせない。
-   **チェックポイントを置く位置:** チェックポイントは、グリーンゲートと上位モデルのレビューより前にある。見ていないコミットのクロスチェックの修正を、上位モデルのレビューの範囲に入れるためである。
-   **上位モデルのレビューは走れなければ止まる:** ほかのレビューと違い、走れなかったときに「走らなかった」を記録して先へ進むことはせず、PR を開かずに止まる。
-   **エージェントが決める条件と、ツールが決める条件:** 「テストを足したか変えたか」「PR の前の最後のフェーズグループか」「次は何か」は、セッションのモデルが計画やコミットの記録を読んで決める。試行の記録があるかは、判定のツールが決める（`cli-attempts`、4.2）。
-   **実装の記録を書けないハーネス:** Antigravity と OpenCode は、自分のモデルを確かめられないので、実装の記録を書かない。そのため、チェックポイントの印の後に選んだどのフェーズグループも、PR の前の最後のフェーズグループとして扱い、軽い側のクロスチェックを走らせる。ローカルの CLI レビューは、試行の記録があるので 2 回目からは走らない。

### 1.3. PR を作成してからマージするまで（`/runpr`・`/fixpr`）

人が PR をレビューしてから `/runpr` を走らせる。作成コマンドが依頼した手動の PR レビュー（1.5）は、ふつうはその前に済んでいる。作成コマンドが止まったときや、スレッドを片付けずに渡したときは、`/runpr` が完了を待ち、残ったスレッドを片付ける。PR のない単独の変更では、`/runpr` が、ブランチ全体のローカルの CLI レビュー（1 回の試行）と README の同期を経て PR を作る。ローカルの CLI が見なかったコミットは、PR の説明に挙げるだけで、見直さない。`/runpr` は手動の PR レビューとレビューのスレッドを待ち、スレッドを `/fixpr` で片付け、CI を待つ。`/fixpr` の修正をその場で見るレビューはない。CI が通った後、最後の手動の PR レビューの後に未レビューの変更があれば、マージの前のクロスチェックが、記録から「見た」と分からないコミットを見る。マージの前のクロスチェックは 1 回の `/runpr` で最大 1 回走り、その修正と記録を push した後、新しい head で CI とスレッドを確かめ直す。その後、エスカレーションの判定がマージの質問の勧めを決める。`/runpr` の中では、手動の PR レビューは、利用者がマージの質問で選んだときだけ走る。PR を作成した後、`/runpr` の前に、利用者は `/relayreview` で、別のサービスのレビュアーに追加のレビューを頼める（受け渡しのレビュー。3.10）。

```mermaid
flowchart TD
    classDef human fill:#e8f5e8,stroke:#2e8b57,stroke-width:3px,color:#006400;
    classDef agent fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef external fill:#ffe8f5,stroke:#d946ef,stroke-width:1px,color:#701a75;
    classDef determ fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef neutral fill:#f2f2f2,stroke:#888888,stroke-width:1px,color:#333333;
    classDef stopnode fill:#ffffff,stroke:#bbbbbb,stroke-width:1px,color:#999999;

    START(("/runpr の開始<br>（走らせ直しを含む）"))
    HAS{"PR があるか"}
    COQ{"チェックアウトした<br>ブランチか"}
    SCLI["ブランチ全体の<br>ローカルの CLI レビュー<br>（1 回の試行）"]
    README{"英語版の README が<br>README.md とずれているか"}
    TR["README の同期の<br>翻訳のレビュー<br>（セッションのモデル）"]
    MKPR("PR の作成<br>（ローカルの CLI が見なかった<br>コミットを説明に挙げる）")
    HUMAN["人のレビュー<br>（/runpr を走らせる前）"]
    WAIT("手動の PR レビューと<br>レビューのスレッドを待つ")
    THR{"未解決で、/fixpr に<br>まだ渡していない<br>スレッドがあるか"}
    FIX("/fixpr のラウンドの<br>トリアージと修正<br>（セッションのモデル）")
    CI("CI を待つ")
    GQ{"マージの前のクロスチェックを<br>走らせるか（未レビューの変更があり、<br>この実行でまだ走らせず、<br>見ていないコミットがある）"}
    LCHK{"この文脈で<br>ワーカーを起動できるか<br>（Harness model mapping の<br>役割の行とアダプタの条件）"}
    GATE["マージの前のクロスチェック<br>（PR の種類の側）"]
    GPUSH("修正と記録の push<br>（fixprguard review-push）")
    UNR{"最後の手動の PR レビューの後に<br>未レビューの変更があるか"}
    COV("記録から「見た」かの判定<br>（coverage。同じ流れの merge-gate が<br>SKIP none を返し、使い回せるときは<br>その結果を使う）")
    ESC["エスカレーションの判定<br>（high）"]
    MQ{"マージの質問"}
    MAN["手動の PR レビュー<br>（CodeRabbit か Sourcery AI）"]
    RET("通常の進め方へ戻す<br>（3 文書の PR）")
    RELAY["受け渡しのレビュー<br>（/relayreview。別のサービスの<br>レビュアーと結果のフェーズ）"]
    MERGE((("マージ")))
    STOP1((("止まる")))
    STOP2((("止まる")))
    STOP3((("止まる")))
    STOP4((("止まる")))
    STOP5((("止まる")))
    STOP6((("止まる")))

    START --> HAS
    HAS -->|"ない（単独の変更）"| COQ
    COQ -->|"はい"| SCLI
    COQ -->|"いいえ"| MKPR
    SCLI --> README
    SCLI -.->|"走れなければ<br>not run を記録"| README
    README -->|"はい"| TR
    README -->|"いいえ"| MKPR
    TR --> MKPR
    MKPR --> WAIT
    HAS -->|"ある（作成コマンドが開いた）"| HUMAN
    HUMAN --> WAIT
    WAIT --> THR
    THR -->|"ある"| FIX
    FIX -->|"push の後、新しい head で<br>確かめ直す"| WAIT
    THR -->|"ない"| CI
    CI --> GQ
    GQ -->|"走らせる"| LCHK
    LCHK -->|"起動できる"| GATE
    GATE --> GPUSH
    GATE -.->|"走れなければ<br>not run を記録"| GPUSH
    GPUSH -->|"新しい head で<br>確かめ直す"| WAIT
    GQ -->|"走らせない"| UNR
    UNR -->|"ある"| COV
    UNR -->|"ない"| MQ
    COV --> ESC
    ESC --> MQ
    ESC -.->|"走れなければ<br>PR レビューを勧める"| MQ
    MQ -->|"先に PR レビューを依頼"| MAN
    MAN -->|"完了の後、スレッドの片付けへ戻る"| WAIT
    MQ -->|"通常の進め方へ戻す（3 文書の PR）"| RET
    RET -->|"スレッドの片付けとマージの質問へ戻る"| WAIT
    MQ -->|"マージ"| MERGE
    WAIT --> STOP1
    FIX --> STOP2
    SCLI --> STOP3
    TR --> STOP4
    GATE --> STOP5
    LCHK -->|"起動できない<br>（記録も push も<br>マージの質問もしない）"| STOP6
    HUMAN -->|"利用者が選んだとき"| RELAY
    RELAY -->|"修正と記録の push の後"| WAIT

    class START,MERGE neutral
    class HUMAN,MQ human
    class STOP1,STOP2,STOP3,STOP4,STOP5,STOP6 stopnode
    class MKPR,FIX,ESC,TR,GATE,RET,LCHK agent
    class SCLI,MAN,RELAY external
    class HAS,COQ,README,WAIT,THR,CI,GQ,GPUSH,UNR,COV determ

    subgraph LegendActor["Legend: 誰が行うか（色）"]
        direction TB
        L1["人"] ~~~ L2["エージェント"] ~~~ L3["外部のサービス"] ~~~ L4["ツール"]
    end
    subgraph LegendKind["Legend: 何をするか（形）"]
        direction TB
        L5["レビュー"] ~~~ L6("レビューでない手順") ~~~ L7{"条件"}
    end
    class L1 human
    class L2 agent
    class L3 external
    class L4 determ
    class L5,L6,L7 neutral
    linkStyle 33,34,35,36,37,38 stroke:#bbbbbb,stroke-width:1px;
```

-   **人の判断:** マージの質問に答えるのは人である。マージ、文書の承認、手動の PR レビューの依頼、簡易な進め方から通常の進め方へ戻すことは、この答えで決まる。通常の進め方へ戻すことは、マージの質問の前の、後回しのスレッドの問いでも選べる。マージの質問の要約は、記録から「見た」かの判定と、マージの前のクロスチェックの結果（走らせなかったときはその理由）を示す。
-   **マージの前のクロスチェックが見るもの:** 判定のツール（`merge-gate`、4.2）が、エスカレーションの判定と同じ範囲のうち、ローカルの CLI レビューかクロスチェックの記録から「見た」と分からないコミットを挙げる。`/fixpr` の修正、共通の引き渡しのチェックポイントの後のコミット、ローカルの CLI レビューの後の修正、通常の進め方へ戻すコミットは、ここで見る。確かめる必要のあるマージコミットは、手で解決した箇所と `main` が持ち込んだ文書を参照する箇所も見る。見ていないコミットが前のマージの前のクロスチェックの修正だけなら、走らせない。
-   **一度走った後の変更:** マージの前のクロスチェックが走った後の `/fixpr` の修正などは、その実行では見られず、未レビューの変更として記録の判定に数えられる。`/runpr` をもう一度走らせると、その実行のマージの前のクロスチェックが見る。
-   **守り:** マージの前のクロスチェックの修正と記録のコミットは、`fixprguard` の `review-begin` で取った基準と git の状態を比べながら作り（`review-check`）、`review-push` だけが push する。
-   **受け渡しのレビュー:** 利用者が選んだときだけ、`/runpr` の外で走る。修正のコミットは、その場ではどのレビューも見ず、未レビューの変更としてマージの前のクロスチェックが見る。記録の行は判定のツールの判定に数えない（4.1）。
-   **エスカレーションの判定の役目:** `/runpr` では、判定は勧めを決めるだけで、手動の PR レビューの依頼を自分では投稿しない。判定が走れなかったときは、PR レビューを勧める側に倒す。
-   **止まる箇所:** 待つ間には、CI の失敗、ほかの人の書き込み、未解決のまま残るスレッドなどで止まる。`/fixpr` のラウンドは、範囲の外の変更、ビルドの失敗、実装の PR での除外のスレッドなどで止まる。マージの前のクロスチェックは、守りの比べ合わせで状態が違ったとき、ワーカーの前後で状態が変わったとき、長いコマンドが制限時間で止められたときに止まる。
-   **起動できない文脈:** マージの前のクロスチェックのワーカーを起動できない文脈（OpenCode の `/runpr` と、重い側の PR を Antigravity で走らせた `/runpr` など）では、`/runpr` は見ていないコミットがあると、マージの前のクロスチェックに入る前に止まる。記録の commit も push もマージの質問もせず、Claude Code で `/runpr` を走らせるよう示す（Claude Code でもその役割を起動できない表のときは、表を直して `/runpr` を走らせ直すよう示す）。止まった `/runpr` は記録を残さないので、Claude Code の `/runpr` は同じ範囲を見る。起動できる文脈でワーカーが走れなかったとき（利用枠が尽きた、時間切れなど）は、今のとおり「走らなかった」を記録して先へ進む（図の点線）。

### 1.4. Antigravity での引き継ぎ

Antigravity は重い側の役割を起動できない。そのため、Antigravity の `/mkreq`・`/mkarch` は、共通の引き渡しのチェックポイントで重い側のクロスチェックが必要になると、push の前に止まり、Claude Code に引き継ぐ。利用者は、同じ作業ツリーの同じブランチで、Claude Code の `/crosscheck` を走らせ、その後で Antigravity の同じコマンドを走らせ直す。軽い側のクロスチェック（`/mkplan`・`/runplan`）は、Antigravity でも Claude の利用枠で走る。利用枠が尽きていれば止まらず、「走らなかった」を記録して先へ進む（1.1・1.2 の点線）。

```mermaid
flowchart TD
    classDef human fill:#e8f5e8,stroke:#2e8b57,stroke-width:3px,color:#006400;
    classDef agent fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef external fill:#ffe8f5,stroke:#d946ef,stroke-width:1px,color:#701a75;
    classDef determ fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef neutral fill:#f2f2f2,stroke:#888888,stroke-width:1px,color:#333333;

    AG(("Antigravity で<br>/mkreq か /mkarch<br>を開始"))
    SELF["セルフレビューと japrose<br>（セッションのモデル、standard）"]
    STOP("チェックポイントで<br>push の前に止まり、<br>引き継ぎの印をコミット")
    CC("利用者が Claude Code で<br>/crosscheck を走らせる")
    XC["重い側のクロスチェックの<br>部分レビュー"]
    TRI("指摘のトリアージと修正<br>（セッションのモデル）")
    REC("記録のコミット<br>（修正の範囲を含む。push しない）")
    AG2("利用者が Antigravity で<br>同じコマンドを走らせ直す")
    V{"チェックポイント:<br>クロスチェックが見ていない<br>コミットがあるか"}
    STOP2("再び止まる<br>（引き継ぎの印は重ねない）")
    README{"英語版の README が<br>README.md とずれているか"}
    TR["README の同期の<br>翻訳のレビュー<br>（セッションのモデル）"]
    GUARD2("文書のガード")
    PPC{"push の直前:<br>クロスチェックが見ていない<br>コミットがあるか"}
    PR((("要否の判定と<br>PR の作成（1.5）")))

    AG --> SELF
    SELF --> STOP
    STOP --> CC
    CC --> XC
    XC --> TRI
    XC -.->|"走れなければ<br>not run を記録"| REC
    TRI --> REC
    REC --> AG2
    AG2 --> V
    V -->|"ある（/crosscheck を<br>走らせていない）"| STOP2
    STOP2 --> CC
    V -->|"ない"| README
    README -->|"はい"| TR
    README -->|"いいえ"| GUARD2
    TR --> GUARD2
    GUARD2 -->|"落ちれば直して<br>やり直す"| GUARD2
    GUARD2 --> PPC
    PPC -->|"ある"| STOP2
    PPC -->|"ない"| PR

    class AG,PR neutral
    class CC,AG2 human
    class SELF,XC,TRI,TR agent
    class STOP,REC,V,STOP2,README,GUARD2,PPC determ

    subgraph LegendActor["Legend: 誰が行うか（色）"]
        direction TB
        L1["人"] ~~~ L2["エージェント"] ~~~ L3["外部のサービス"] ~~~ L4["ツール"]
    end
    subgraph LegendKind["Legend: 何をするか（形）"]
        direction TB
        L5["レビュー"] ~~~ L6("レビューでない手順") ~~~ L7{"条件"}
    end
    class L1 human
    class L2 agent
    class L3 external
    class L4 determ
    class L5,L6,L7 neutral
```

-   **止まる場所:** 新しいブランチにはクロスチェックの記録がないので、初めの実行は共通の引き渡しのチェックポイントで、README の同期の前に止まる。走らせ直した後も、チェックポイントか push の直前の確かめでクロスチェックが見ていないコミットがあると分かれば、再び止まる。ここでの「止まる」は例外ではなく、引き継ぎの手順の一部である。
-   **`/crosscheck` の修正:** `/crosscheck` は、指摘を直したコミットを記録のコミットの修正の範囲に残し、ローカルの CLI レビューには見せない。マージの前のクロスチェックが見る。
-   **走らせ直したとき:** 決定を問い直さず、文書も書き直さず、共通の引き渡しを初めから進める。チェックポイントは `/crosscheck` の記録を有効と読み、チェックポイントの印を残す。
-   **走らなかった記録:** `/crosscheck` が「走らなかった」記録を残したときも、判定はそれを記録として数えるので、走らせ直したコマンドは PR を開く。PR の説明に、走らなかったことと理由が載る。
-   **マージの前のクロスチェックは引き継がない:** 重い側の PR（`/mkreq`・`/mkarch` の PR）で `/runpr` を Antigravity で走らせると、見ていないコミットがあるときは、マージの前のクロスチェックに入る前に、記録を残さずに止まる（1.3 の「起動できない文脈」）。報告は、Claude Code で `/runpr` を走らせるよう示す。これは `/crosscheck` への引き継ぎではない。OpenCode では、どちらの側の PR でも同じである。

### 1.5. 作成コマンドが人のレビューより前に依頼する手動の PR レビュー

作成コマンド（`/mkreq`・`/mkarch`・`/mkplan`・`/runplan`）は、push の直前に、この PR に手動の PR レビュー（CodeRabbit だけ）が必要かを判定する。`high` の役割のワーカーが、エスカレーションの判定と同じ 5 つの基準でブランチ全体を見て、判定のツール（`request-decision`、4.2）が、その答えと「見た」コミットの記録から次の 3 つのどれかに決める。

-   **(A) 依頼する:** PR を開いた直後に、人に問わずに依頼する。完了を待ち、スレッドを `/fixpr` で片付けてから人に渡す。
-   **(B) 人に問う:** ワーカーが走らなかったとき、答えが決まった形でないか食い違うとき、ワーカーが迷ったとき。人が「頼む」と答えれば (A) と同じ流れで進む。
-   **(C) 依頼しない:** そのまま人に渡す。

```mermaid
flowchart TD
    classDef human fill:#e8f5e8,stroke:#2e8b57,stroke-width:3px,color:#006400;
    classDef agent fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef external fill:#ffe8f5,stroke:#d946ef,stroke-width:1px,color:#701a75;
    classDef determ fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef neutral fill:#f2f2f2,stroke:#888888,stroke-width:1px,color:#333333;
    classDef stopnode fill:#ffffff,stroke:#bbbbbb,stroke-width:1px,color:#999999;

    START(("push の直前の<br>クロスチェックの記録の<br>確かめが済む"))
    WORKER["エスカレーションのワーカー<br>（high。origin/main の基準）"]
    DEC{"要否の判定<br>（request-decision）"}
    REC("判定の記録のコミットと<br>PR の作成")
    RES{"判定の結果"}
    ASK{"頼むかを<br>人に問う"}
    PRE{"依頼の前の確かめを<br>通るか"}
    MAN["手動の PR レビュー<br>（CodeRabbit、1 回だけ）"]
    DEF{"PR が、確かめの手順の<br>定義を変えていないか"}
    FIX("作成コマンドの宣言付きの<br>/fixpr（振り分けが指す役割）")
    CLIQ{"/runplan で、<br>修正があるか"}
    CLI["修正だけの<br>ローカルの CLI レビュー"]
    OUT("PR の説明への追記<br>（修正があるときと、完了せずに<br>渡すときなどは、結果の<br>記録のコミットも）")
    HAND((("人に渡す")))
    STOP1((("止まる")))
    STOP2((("止まる")))
    STOP3((("止まる")))
    STOP4((("止まる")))
    STOP5((("止まる")))

    START --> WORKER
    WORKER --> DEC
    WORKER -.->|"走れなければ (B)"| DEC
    DEC --> REC
    REC --> RES
    RES -->|"(A)"| PRE
    RES -->|"(B)"| ASK
    RES -->|"(C)"| HAND
    ASK -->|"頼む"| PRE
    ASK -->|"頼まない"| OUT
    PRE -->|"通る"| MAN
    MAN -->|"完了した"| DEF
    MAN -.->|"完了しなければ<br>頼み直さない"| OUT
    DEF -->|"変えていない"| FIX
    DEF -->|"変えている"| OUT
    FIX --> CLIQ
    FIX -.->|"起動できなければ<br>処理しない"| OUT
    CLIQ -->|"はい"| CLI
    CLIQ -->|"いいえ"| OUT
    CLI --> OUT
    OUT --> HAND
    PRE -->|"通らない"| STOP1
    FIX --> STOP2
    DEC --> STOP3
    MAN --> STOP4
    CLI --> STOP5

    class START,HAND neutral
    class ASK human
    class STOP1,STOP2,STOP3,STOP4,STOP5 stopnode
    class WORKER,FIX agent
    class MAN,CLI external
    class DEC,REC,RES,PRE,DEF,CLIQ,OUT determ

    subgraph LegendActor["Legend: 誰が行うか（色）"]
        direction TB
        L1["人"] ~~~ L2["エージェント"] ~~~ L3["外部のサービス"] ~~~ L4["ツール"]
    end
    subgraph LegendKind["Legend: 何をするか（形）"]
        direction TB
        L5["レビュー"] ~~~ L6("レビューでない手順") ~~~ L7{"条件"}
    end
    class L1 human
    class L2 agent
    class L3 external
    class L4 determ
    class L5,L6,L7 neutral
    linkStyle 21,22,23,24,25 stroke:#bbbbbb,stroke-width:1px;
```

-   **依頼は 1 回だけ:** 1 回の実行で依頼するのは多くても 1 回で、修正の後に頼み直さない。完了しなかったときも頼み直さず、手動の PR レビューなしで人に渡す。人は `/runpr` のマージの質問で依頼できる。
-   **スレッドを片付けるモデル:** `/fixpr` の振り分けが指す役割で直す。その役割を起動できないとき（Antigravity など）は、セッションのモデルで代えず、スレッドを片付けずに人に渡す。
-   **確かめの手順の定義を変える PR:** `.claude/` の下のファイル（手順書とハーネスの設定）、ガードツールのガイド、文書の規約、指示ファイルを変える PR では、人がまだ読んでいない手順で信頼しないスレッドを扱わないよう、スレッドを片付けずに人に渡す。
-   **ローカルの CLI レビュー:** 走るのは `/runplan` だけで、見るのは `/fixpr` の修正だけである。タスク文書の PR では走らない。
-   **対象にしないもの:** `/fixpr` を単独で走らせたときと、`/runpr` が単独の変更で作る PR では、判定しない。
-   **止まる箇所:** 判定のツールの失敗とワーカーの前後の状態の違いは PR を開く前に、依頼の前の確かめ、待つ間のほかの人の書き込み、`/fixpr` の守りの停止、修正のローカルの CLI レビューの停止は PR を開いた後に止まる。
-   **正本:** [pr-review-request.md](../../../.claude/commands/_lib/pr-review-request.md)。

## 2. コマンド別のレビューの一覧

コマンドのまとまりごとに、5 つの表でレビューを示す。1 行が 1 つのレビューである。表の下に、役割とハーネスと系統の対応表を置く。

### 2.1. 列の読み方

-   **タイミング:** レビューが走る時点と、その手順の正本へのリンク。
-   **実施者:** 誰がレビューするか。1 章の図の色の区分に、次のように当たる。表はレビューだけを挙げるので、ツール（判定のツールや `make` の検査）は実施者に出てこない。
    -   **人:** 開発者が PR を読んで判断する。表では、2.5 の表の人のレビューの行だけである。
    -   **エージェント:** サブエージェント（ハーネスのモデルで走る、レビュー用の下位のエージェント）、クロスチェックのワーカー、上位モデルのワーカー（`high` の役割に固定し、モデルを確かめて走らせるワーカー）。モデルは「系統」の列で引く。
    -   **外部のサービス:** CodeRabbit CLI、手動の PR レビュー（CodeRabbit か Sourcery AI）、受け渡しのレビューのレビュアー（利用者が選んだ別のサービスのエージェント）。
-   **系統:** レビューをするモデルの系統。系統がハーネスで変わる行は役割を書き、2.7 の対応表で系統を引く。役割は次のとおりである。
    -   **セッションのモデル:** コマンドを走らせているセッションのモデル。サブエージェントは、ふつうこのモデルを引き継ぐ。
    -   **`standard`・`high`:** `.claude/commands/_context.md` の「Harness model mapping」の役割。
    -   **重い側・軽い側:** クロスチェックの部分レビューの役割（`cross-check`・`cross-check-light`）。
-   **時点:** レビューが PR の作成の前に走るか、後に走るか。「PR 作成前」は、PR を開く前に走るレビューである。「PR 作成後」は、PR を作成した後に走るレビューである。手動の PR レビューと人のレビューのほか、`/runpr` の中で開発者の手元で走るもの（マージの前のクロスチェック、エスカレーションの判定）も含む。利用者が走らせる単独のコマンドは「走らせた時点による」。PR を開く前のレビューの偏りは、「PR 作成前」の行で見る。
-   **消費する利用枠:** そのレビューが消費する利用枠。
    -   **利用枠:** ハーネスの利用枠、CodeRabbit CLI の割り当て、CodeRabbit の PR レビューの割り当て、Sourcery AI の割り当て、受け渡しのレビューのレビュアーのハーネスの利用枠、なし（人）、なし（役割が走らない）のどれか。CodeRabbit CLI の割り当ては、PR レビューの割り当てとは別である。CodeRabbit の PR レビューの割り当ては、利用者の PR レビュー全体で共有する。
    -   **Antigravity のハーネスの利用枠:** Gemini の利用枠と Claude の利用枠が別である。Claude の利用枠は、軽い側のクロスチェック（軽い側の PR のマージの前のクロスチェックを含む）と、利用者が Claude のモデルを選んだセッションが消費する。行ごとの書き分けは、2.7 の対応表で系統を引いて読む（Gemini の系統の行は Gemini の利用枠、Anthropic の系統の行は Claude の利用枠）。
-   **確かめ直し:** セルフレビュー・コードのレビュー・テストのレビュー・`japrose`・README の同期の翻訳のレビューは、Critical か Major の指摘を直した後、確かめ直しのレビューを走らせる（[review-subagent-pattern.md](../../../.claude/commands/_lib/review-subagent-pattern.md)）。確かめ直しは、セッションが `high` の役割のモデルだと確かめられるときは `standard` の役割で走り、そうでないときはセッションのモデルで走る。ただし、役割を決めて走るレビュー（`japrose` は `standard`）は、確かめ直しも同じ役割で走る。

### 2.2. 文書のコマンド（`/mkreq`・`/mkarch`・`/mkplan`、簡易な進め方）

| タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
|---|---|---|---|---|---|---|---|
| 要件定義書を書いてコミットした後（[mkreq.md](../../../.claude/commands/mkreq.md)） | 要件定義書と ADR の変更 | サブエージェント（単体） | 要件のチェックリスト（issue の網羅、AC の検証可能性、決定とその理由の記録、今の振る舞いの出典など） | 通常の進め方の `/mkreq` | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
| 設計書を書いてコミットした後（[mkarch.md](../../../.claude/commands/mkarch.md)） | 設計書と ADR の変更 | サブエージェント 2 体のパネル（設計者と SRE、並行） | 設計者: 構造、境界、再実装、用語、Mermaid、AC との対応。SRE: 故障の扱い、安全側の倒し方、競合、運用、移行 | 毎回 | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
| 計画書を書いてコミットした後（[mkplan.md](../../../.claude/commands/mkplan.md)） | 計画書と ADR の変更 | サブエージェント（既定は単体。危険が高いか大きい計画では、実装と検証に分けたパネル） | AC を実装と検証に漏れなく割り当てたか、再利用、テストの網羅、確かめの種類、一時スクリプトの釣り合い | 毎回 | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
| PR の境界を設計した後（[pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md)） | 計画書の PR の境界 | サブエージェント（単体） | PR の大きさ、独立したビルド、危険の切り分け、実装モデル要件の値とその理由 | `/mkplan` で計画のフェーズが 2 つ以上のとき、または承認済みの計画書に境界を入れるとき | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
| 3 文書を書いてコミットした後（[simple-process.md](../../../.claude/commands/_lib/simple-process.md)） | 3 文書と ADR の変更 | サブエージェント（単体） | 3 つのコマンドのチェックリストを合わせたもの（PR の印のある計画書には PR の境界のチェックリストも）と、文書どうしの食い違い | 簡易な進め方の `/mkreq` で、危険が高くないとき | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
| 3 文書を書いてコミットした後（[simple-process.md](../../../.claude/commands/_lib/simple-process.md)） | 3 文書のそれぞれ | 各コマンドのセルフレビューと同じ（設計書はパネル。PR の印のある計画書には PR の境界のレビューも） | 各コマンドのセルフレビューと同じ | 簡易な進め方の `/mkreq` で、危険が高いとき（`/mkplan` がパネルで見る計画か、除外の判断を人が上書きしたとき） | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
| セルフレビューの指摘を直した後（[japrose.md](../../../.claude/commands/japrose.md)） | 書いた文書と ADR の変更 | サブエージェント | 日本語の文章の質（`japrose.md` の観点）。技術的な中身は変えない | 毎回 | `standard`（Antigravity で起動できないときはセッションのモデル） | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。Gemini を起動できずセッションのモデルで走るときは、そのモデルの提供元の利用枠） |

### 2.3. `/runplan`

| タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
|---|---|---|---|---|---|---|---|
| フェーズグループを実装した後（[runplan.md](../../../.claude/commands/runplan.md)） | フェーズグループのコードの変更 | サブエージェント | 設計との一致、AC の確かめ、テストの網羅、再実装、新しく書いた成果物の確かめ | 毎フェーズグループ | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
| コードのレビューの後（[runplan.md](../../../.claude/commands/runplan.md)） | フェーズグループのテストの変更 | サブエージェント | 重複したテスト、自明なテスト、エラーの文字列の照合、テストの規則（壊すと落ちるか など） | フェーズグループがテストを足すか変えたとき | セッションのモデル | PR 作成前 | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
| PR の前の最後のフェーズグループで、テストのレビューの後（[runplan.md](../../../.claude/commands/runplan.md)、[local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)） | ブランチ全体（`main` との分岐点から） | CodeRabbit CLI | CodeRabbit の観点（`CLAUDE.md` を規則として渡す） | ブランチにローカルの CLI の試行の記録がないとき。PR ごとに 1 回の試行で、失敗しても呼び直さず、トリアージの修正も CLI に見せない | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| ローカルの CLI レビューと並行。試行の記録がすでにあれば単独で（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | PR の全コミットのうち、4 つの基準に当たる箇所 | クロスチェックのワーカー | 信頼の境界、前の文書が決めていない点や離れた点、外部の振る舞いについての主張、人に問わずに決めたこと | PR の前の最後のフェーズグループで、クロスチェックが見ていないコミットがあるとき（実装の記録を書けないハーネスでは、チェックポイントの印の後のどのフェーズグループでも） | 軽い側 | PR 作成前 | ハーネスの利用枠（Antigravity では Claude の利用枠。OpenCode ではなし（役割が走らない）） |
| PR のチェックポイントで、グリーンゲートの前（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | クロスチェックが見ていないコミット | クロスチェックのワーカー（単独の部分レビュー） | 部分レビューと同じ | クロスチェックが見ていないコミットがあるとき | 軽い側 | PR 作成前 | ハーネスの利用枠（Antigravity では Claude の利用枠。OpenCode ではなし（役割が走らない）） |
| PR のチェックポイントで、グリーンゲートの前（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | 確かめていないマージコミット（手で解決した箇所と、`main` が持ち込んだ文書を参照する箇所） | 上位モデルのワーカー（merge check） | マージで入った食い違いや古い参照 | 記録は有効で、確かめていないマージコミットだけが残るとき | `high` | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode ではなし（役割が走らない）） |
| グリーンゲートの後、上位モデルのレビューの前（安全網。[runplan.md](../../../.claude/commands/runplan.md)） | ブランチ全体 | CodeRabbit CLI | CodeRabbit の観点 | ブランチにローカルの CLI の試行の記録がないとき（どのフェーズグループも PR の前の最後と判断されなかったときなど）。試行の記録があれば、「走らなかった」の記録しかなくても走らない | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| PR を開く前（[high-review.md](../../../.claude/commands/_lib/high-review.md)） | PR の全コミット | 上位モデルのワーカー 2 体（並行）。確かめ直しも上位モデル | 正しさ（バグ、要件・設計・計画との食い違い）と、弱いモデルの失敗（字面の指示を満たして判断を落とすこと）。再利用・簡素化・効率は見ない | 実装モデル要件が `high`・`standard+high-review`・読めない値で、済ませた記録がなく、除外できるコミット（空のコミットと、計画書か `README.en.md` だけを変えるコミット）を除くコミットのうち、`high` の役割で実装した記録（自分のモデルを確かめられるハーネスのもの）の範囲に入らないものが 1 つでもあるとき。共通の引き渡しで、グリーンゲートを通す修正のコミットができたときと、見ていないコミットのクロスチェックを走らせたときは決め直す | `high` | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode では走らせられず、PR を開かずに止まる） |

### 2.4. 共通の引き渡し（`_lib/task-pr-handoff.md` の Part B）

共通の引き渡しは、PR を開く前にローカルの CLI レビューを走らせない。タスク文書の PR では、CodeRabbit CLI はどの時点でも見ない。

| タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
|---|---|---|---|---|---|---|---|
| チェックポイント（Part B の手順 1.5）。セルフレビューと `japrose` の修正をコミットした後（[task-pr-handoff.md](../../../.claude/commands/_lib/task-pr-handoff.md)、[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | クロスチェックが見ていないコミットのうち、4 つの基準に当たる箇所（文書のコマンドでは、前の文書・ADR・同じ PR のほかの文書との食い違い） | クロスチェックのワーカー（単独の経路。指摘はセッションが単独でトリアージし、修正は記録の修正の範囲に残す） | 4 つの基準 | 文書のコマンドで、クロスチェックが見ていないコミットがあるとき（新しいブランチでは必ず）。`/mkreq`・`/mkarch` は重い側、`/mkplan` は軽い側。`/runplan` は PR のチェックポイントで済ませているので、ここでは走らない | 重い側か軽い側 | PR 作成前 | ハーネスの利用枠（重い側は Claude Code の利用枠で、Antigravity からは引き継ぐ。軽い側は Antigravity では Claude の利用枠。OpenCode ではどちらもなし（役割が走らない）） |
| push の直前（Part B の手順 2.6。[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | クロスチェックが見ていないコミット | クロスチェックのワーカー（単独の経路） | 4 つの基準 | クロスチェックが見ていないコミットがあるとき | PR の種類の側（重い側か軽い側） | PR 作成前 | ハーネスの利用枠（重い側は Claude Code の利用枠で、Antigravity からは引き継ぐ。軽い側は Antigravity では Claude の利用枠。OpenCode ではなし（役割が走らない）） |
| チェックポイントと push の直前（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | 確かめていないマージコミット | 上位モデルのワーカー（merge check） | マージで入った食い違いや古い参照 | 記録は有効で、確かめていないマージコミットだけが残るとき | `high` | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode ではなし（役割が走らない）） |
| `README.md` の同期で英語版を訳した後（[mktrans.md](../../../.claude/commands/mktrans.md)） | `README.en.md` の訳 | サブエージェント | 抜け、原文にない付け足し、誤訳、用語の不統一、読みやすさ | `README.md` が変わり、`README.en.md` がそれとずれているとき。共通の引き渡しのほか、`/runplan`・`/fixpr`・`/crosscheck` と、`/runpr`（単独の変更で PR を作る前、PR のブランチに `main` を取り込んだとき、通常の進め方へ戻したとき、マージの前のクロスチェックの修正が `README.md` を変えたとき）も同じ下位の手順として走らせる | セッションのモデル | PR 作成前（PR を作成した後に走るとき、つまり `/fixpr`、PR のある `/runpr`、PR を作成した後の `/crosscheck` では PR 作成後） | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |
| push の直前の確かめの後（Part B の手順 2.8。[pr-review-request.md](../../../.claude/commands/_lib/pr-review-request.md)） | ブランチ全体（`main` との分岐点から） | 上位モデルのワーカー（エスカレーションのワーカー） | エスカレーションの判定と同じ 5 つの基準（`origin/main` の版で読む） | 毎回 | `high` | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode ではなし（役割が走らず、人に問う (B) になる）） |
| PR を開いた直後（Part B の手順 4.5。[pr-review-request.md](../../../.claude/commands/_lib/pr-review-request.md)） | PR | 手動の PR レビュー（CodeRabbit だけ） | CodeRabbit の観点 | 要否の判定が (A) のときと、(B) で人が「頼む」と答えたとき。1 回の実行で多くても 1 回 | CodeRabbit | PR 作成後 | CodeRabbit の PR レビューの割り当て（利用者の PR レビュー全体で共有） |
| その手動の PR レビューの指摘を `/fixpr` が直した後（[pr-review-request.md](../../../.claude/commands/_lib/pr-review-request.md)、[local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)） | `/fixpr` の修正のコミットだけ | CodeRabbit CLI（指摘は、`/fixpr` と同じ役割のサブエージェントがトリアージして直す） | CodeRabbit の観点 | `/runplan` で、修正のコミットがあるとき。1 回の試行 | CodeRabbit | PR 作成後 | CodeRabbit CLI の割り当て |

### 2.5. `/runpr`（`/fixpr` を含む）

| タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
|---|---|---|---|---|---|---|---|
| 作成コマンドが開いた PR では `/runpr` を走らせる前、どの PR でもマージの質問（[runpr.md](../../../.claude/commands/runpr.md)） | PR 全体 | 人 | 中身の判断、文書の承認、マージの可否、手動の PR レビューを頼むか | 毎 PR | 人 | PR 作成後 | なし（人） |
| `/runpr` が PR を作る前（[runpr.md](../../../.claude/commands/runpr.md)） | ブランチ全体 | CodeRabbit CLI | CodeRabbit の観点 | PR のない単独の変更で、チェックアウトしているブランチのとき。1 回の試行で、失敗しても呼び直さず、トリアージの修正も CLI に見せない。見なかったコミットは PR の説明に挙げるだけである | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| CI が通った後、エスカレーションの判定の前（[runpr.md](../../../.claude/commands/runpr.md)、[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md) の「Entry 5: merge gate」） | 最後の手動の PR レビューから head まで（なければ `main` との分岐点から）のうち、ローカルの CLI レビューかクロスチェックの記録から「見た」と分からないコミット（判定のツールが範囲かコミットの一覧で挙げる。確かめる必要のあるマージコミットの、手で解決した箇所と `main` が持ち込んだ文書を参照する箇所を含む） | クロスチェックのワーカー（マージの前のクロスチェック。指摘はセッションが単独でトリアージする） | 4 つの基準と、マージコミットの解決と参照の食い違い | 未レビューの変更があり、待っている手動の PR レビューも、`/fixpr` にまだ渡していないスレッドもなく、手元の HEAD が PR の head と一致し、判定のツールが見るものを挙げたとき。1 回の `/runpr` で最大 1 回。見ていないコミットが前のマージの前のクロスチェックの修正だけなら走らない | PR の種類の側（重い側か軽い側） | PR 作成後 | ハーネスの利用枠（重い側は Claude Code だけで走る。軽い側は Antigravity では Claude の利用枠。ワーカーを起動できない文脈（Antigravity の重い側、OpenCode のどちらの側）では走らせず、見ていないコミットがあれば `/runpr` が記録を残さずに止まる） |
| マージの質問の前（[pr-review-escalation.md](../../../.claude/commands/_lib/pr-review-escalation.md)） | 最後の手動の PR レビューから head まで（なければ `main` との分岐点から） | 上位モデルのワーカー | 5 つの基準（振る舞いや契約の変更、モジュールの境界、要件や設計の決定、信頼の境界・セキュリティ・永続性、新しい仕組み）。ワーカーは判断と当たった基準を返し、`/runpr` がそれと、ローカルの CLI かクロスチェックの部分レビュー（PR の種類の側で数える記録）がその範囲を見たかから、手動の PR レビューかマージかの勧めを決める | マージの前のクロスチェックの後で、未レビューの変更があり、待っている手動の PR レビューも、`/fixpr` にまだ渡していないスレッドもないとき | `high` | PR 作成後 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode では走らせられず、PR レビューを勧める） |
| マージの質問で依頼を選んだ後（[runpr.md](../../../.claude/commands/runpr.md)、[ADR-0013](../adr/0013-review-setup.md)） | PR | 手動の PR レビュー（CodeRabbit か Sourcery AI） | 各サービスの観点 | 利用者がマージの質問で選んだとき（利用者が手で依頼を投稿したときも、`/runpr` はその完了を待つ） | CodeRabbit か Sourcery AI | PR 作成後 | CodeRabbit の PR レビューの割り当て（利用者の PR レビュー全体で共有）か、Sourcery AI の割り当て |

### 2.6. 単独のコマンド（`/crosscheck`・`/weakreview`・`/relayreview`）

| タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
|---|---|---|---|---|---|---|---|
| 利用者が走らせたとき（[crosscheck.md](../../../.claude/commands/crosscheck.md)） | 判定のツールが決める範囲のうち、4 つの基準に当たる箇所 | クロスチェックのワーカー | 4 つの基準 | 判定のツールがレビューを必要としたとき（クロスチェックが見ていないコミットがあるとき）。主な使いどころは、引き継ぎで止まったブランチと、記録が「走らなかった」のブランチである | 引数のコマンドの側（重い側か軽い側） | 走らせた時点による | ハーネスの利用枠（重い側は Claude Code だけで走る。軽い側は Antigravity では Claude の利用枠。起動できないハーネスでは、記録を残さずに止まる） |
| 利用者が走らせたとき（[weakreview.md](../../../.claude/commands/weakreview.md)） | 指定の範囲（既定は今のブランチ） | 上位モデルのワーカー 2 体（並行） | 上位モデルのレビューと同じ（正しさと弱いモデルの失敗） | 利用者が走らせたとき（軽いモデルで実装した後、マージの前を想定する） | `high` | 走らせた時点による | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode では走らせられず、止まる） |
| PR を作成した後、利用者が走らせたとき（[relayreview.md](../../../.claude/commands/relayreview.md)、[ADR-0060](../adr/0060-relay-review.md)） | `main` との分岐点から PR の head まで（変えたファイルと周りのファイル） | 外部のサービス（受け渡しのレビューのレビュアー。指摘は、結果のフェーズのセッションが反証を先にして判定する） | PR の種類ごとの役割と観点（コードは信頼の境界・上限・設計との食い違い・失敗し得ないテスト、文書は AC の網羅・文書どうしの食い違い・外部の振る舞いの主張・ADR との整合、エージェントへの指示は手順の抜けと読み違え）。作成者かクロスチェックと同じ系統なら、すでに見た箇所の外と、テストが落ちうるか | 利用者が走らせたとき。PR が open で、base が `main` で、手元の HEAD が PR の head と同じこと | 利用者が選ぶ。作成者ともクロスチェックとも違う系統を勧める | PR 作成後 | 受け渡しのレビューのレビュアーのハーネスの利用枠と、2 つのフェーズを走らせるハーネスの利用枠 |

### 2.7. 役割とハーネスと系統の対応表

行は役割、列はハーネスである。セルには、系統とモデルの系列（「Anthropic（Opus）」のように、版を除いたモデルの名前）か、役割を起動できないときに起きることを書く。OpenCode は、このプロジェクトでは役割を起動せず、セッションもサブエージェントも 1 つのモデルで走るので、その系統と系列を書く。

| 役割 | Claude Code | Antigravity | OpenCode |
|---|---|---|---|
| セッションのモデル（セッション自身と、それを引き継ぐサブエージェント） | Anthropic。系列は「Command routing」がコマンドごとに定める（文書のコマンドと、実装モデル要件が `high` の `/runplan` は Opus、`standard+high-review` の `/runplan` は Sonnet） | セッションで選んだモデル（`/runplan` を走らせるセッションに勧めるのは、Gemini の Neon か Hydrogen） | DeepSeek（Flash） |
| `standard` | Anthropic（Sonnet） | Gemini（Neon。`japrose` と確かめ直しは、Gemini を起動できないときセッションのモデルで走る） | 役割では起動しない。サブエージェントは DeepSeek（Flash）で走る |
| `low` | Anthropic（Haiku） | Gemini（Hydrogen） | 役割では起動しない。サブエージェントは DeepSeek（Flash）で走る |
| `high` | Anthropic（Opus） | Gemini（Neon）。ファイルを直すエージェントとしては起動できない | 起動できない。上位モデルのレビューは止まり、エスカレーションの判定は PR レビューを勧め（作成コマンドの要否の判定では、人に問う）、merge check は走らずに記録だけ残す |
| 重い側（`cross-check`） | Anthropic（Fable） | 起動できない。PR を開く前は引き継ぎで Claude Code に渡す（単独の `/crosscheck` は記録を残さずに止まる）。マージの前のクロスチェックの前では、見ていないコミットがあれば `/runpr` が記録を残さずに止まる | 起動できない。PR を開く前は走らずに記録だけ残す（単独の `/crosscheck` は記録を残さずに止まる）。マージの前のクロスチェックの前では、見ていないコミットがあれば `/runpr` が記録を残さずに止まる |
| 軽い側（`cross-check-light`） | Anthropic（Opus） | Anthropic（Opus） | 起動できない。PR を開く前は走らずに記録だけ残す（単独の `/crosscheck` は記録を残さずに止まる）。マージの前のクロスチェックの前では、見ていないコミットがあれば `/runpr` が記録を残さずに止まる |

-   **同じ系統の中の違い:** Claude Code では、どの役割も Anthropic で、セッションのモデルと同じ系統である。補い合いは、系統の違いではなく系列の違い（Opus で書いたものを Fable が見る、など）による。系統の違いで補い合うのは、Antigravity（Gemini と Anthropic）と、外部のサービス（CodeRabbit、Sourcery AI）である。
-   **モデルの版と ID:** 各役割のモデルの版と ID は、[_context.md](../../../.claude/commands/_context.md) の「Harness model mapping」にある。どのコマンドを既定でどのハーネスとモデルで走らせるかは、同じファイルの「Command routing」にある。たとえば、`/runpr` と、実装モデル要件が `low` の `/runplan` は、既定で OpenCode に送る。OpenCode の `/runpr` は、見ていないコミットがあると、マージの前のクロスチェックに入る前に記録を残さずに止まり、Claude Code で `/runpr` を走らせるよう示す。OpenCode の `/runplan` が PR を開く前に止まったときに、PR を開くために引き継ぐ先も「Command routing」にある。
-   **ハーネスごとの起動の仕組み:** [harness.md](../../../.claude/commands/_lib/harness.md) と、各ハーネスのアダプタ（[harness-claude.md](../../../.claude/commands/_lib/harness-claude.md)・[harness-antigravity.md](../../../.claude/commands/_lib/harness-antigravity.md)）にある。OpenCode にはアダプタがなく、`harness.md` の OpenCode の決まりに従う。

## 3. レビューの種類ごとの役割分担

10 種類のレビューのそれぞれについて、受け持つもの、見ないもの、ほかのレビューとどう補い合うかを述べる。

### 3.1. セルフレビュー（単体のレビュー、パネルのレビュー）

-   **受け持つもの:** 作成コマンドが書いた文書（実装では、フェーズグループのコードとテスト）が、そのコマンドのチェックリストを満たすか。パネルのレビューは、2 人のレビュアーに受け持ちを分けて深く見る（設計書では設計者と SRE、計画書では実装と検証）。
-   **見ないもの:** 日本語の文章の質（`japrose`）。セッションと違う系統の目（実装の PR と単独の変更では、ローカルの CLI レビュー）。
-   **補い合い:** 書いたセッションと同じ系統で走るので、同じ見落としをしやすい。実装の PR では、CodeRabbit CLI が別の系統で、クロスチェックの部分レビューが別の役割と絞った範囲で、それを補う。タスク文書の PR では、CodeRabbit CLI は見ず、補うのはクロスチェックの部分レビューだけである。Claude Code では、クロスチェックの部分レビューもセッションと同じ Anthropic の系統なので、タスク文書の PR に別の系統の目が入るのは、手動の PR レビューが走ったとき（作成コマンドの要否の判定か、利用者の依頼による）だけである。
-   **正本:** [review-subagent-pattern.md](../../../.claude/commands/_lib/review-subagent-pattern.md)、各コマンドの定義（[mkreq.md](../../../.claude/commands/mkreq.md)・[mkarch.md](../../../.claude/commands/mkarch.md)・[mkplan.md](../../../.claude/commands/mkplan.md)・[runplan.md](../../../.claude/commands/runplan.md)）、PR の境界のレビューの [pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md)、簡易な進め方の [simple-process.md](../../../.claude/commands/_lib/simple-process.md)。

### 3.2. `japrose`

-   **受け持つもの:** 日本語の文書の読みやすさ（直訳調、不自然な語、読みにくい一文、未定義語の先行使用、用語の不統一など。観点の一覧は正本にある）。
-   **見ないもの:** 技術的な中身、事実、数値、構成。これらは変えない。
-   **補い合い:** セルフレビューの Critical と Major の指摘を直した後に走るので、書き直される文章を磨くことがない。中身の正しさはセルフレビューが、文章の質は `japrose` が受け持つ。
-   **正本:** [japrose.md](../../../.claude/commands/japrose.md)。

### 3.3. ローカルの CLI レビュー

-   **受け持つもの:** コミット済みの変更を、Claude 以外のモデルの CLI（CodeRabbit CLI）で見ること。PR ごとに 1 回、ブランチ全体を 1 回の試行で見る。走るのは、`/runplan` の PR の前の最後のフェーズグループ（そこで走らなかったときは、PR の前の手順の安全網）と、`/runpr` が単独の変更の PR を作る前である。加えて、`/runplan` が自分で依頼した手動の PR レビューの指摘を `/fixpr` が直したとき、その修正だけを見る（1.5）。指摘はトリアージし、直すか、理由を添えて退けるか、後回しにする。
-   **見ないもの:** タスク文書の PR（`/mkreq`・`/mkarch`・`/mkplan`、簡易な進め方の 3 文書）。PR を作成した後の変更（1.5 の例外を除く `/fixpr` の修正、通常の進め方へ戻すコミット）と、クロスチェックの修正。試行の後のトリアージの修正（「走らなかった」として記録する）。手順が渡す前の文書やチェックリストに照らした判断。CodeRabbit は、規則として `CLAUDE.md` を受け取るだけである。
-   **補い合い:** セッションのモデルと違う系統で、セルフレビューやコードのレビューの見落としを補う。CLI が失敗しても待たず、呼び直さないので、割り当てが切れているときは見られないまま進む。CLI が見ない変更は、マージの前のクロスチェックが見る。どのコミットを見たかは記録に残り、判定のツールが、マージの前のクロスチェックの対象とエスカレーションの判定に使う。
-   **正本:** [local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)、指摘の分類は [triage-pattern.md](../../../.claude/commands/_lib/triage-pattern.md)。

### 3.4. クロスチェックの部分レビュー（重い側、軽い側、merge check、マージの前のクロスチェック）

-   **受け持つもの:** PR の変更のうち、4 つの基準（信頼の境界、前の文書、外部の振る舞いについての主張、人に問わずに決めたこと）に当たる箇所だけ。PR の種類によって、重い側（要件・設計・3 文書の PR）か軽い側（計画書だけの PR と実装の PR）の役割で走る。merge check は、確かめていないマージコミットについて、手で解決した箇所と `main` が持ち込んだ文書を参照する箇所を、`high` の役割で見る。マージの前のクロスチェックは、`/runpr` がマージの質問の前に、記録から「見た」と分からないコミットを、PR の種類の側の役割で見る。確かめる必要のあるマージコミットは、手で解決した箇所と `main` が持ち込んだ文書を参照する箇所も見る。
-   **見ないもの:** 4 つの基準に当たらない箇所。範囲を絞ることで、費用を抑えて深く見る。
-   **補い合い:** 実装の PR の最後のフェーズグループでは、ローカルの CLI レビューと並行して走り、指摘はそのトリアージに加わる。そのほか（タスク文書の PR、見ていないコミットのクロスチェック、`/crosscheck`、マージの前のクロスチェック）では単独で走り、セッションが指摘を単独でトリアージする。直したコミットは、記録の修正の範囲（`Cross-check fixes:`、`Merge gate fixes:`）に残る。タスク文書の PR では、PR を開く前にはどのレビューもそれを見直さない。実装の PR では、上位モデルのレビューが走るとき（実装モデル要件が `high`・`standard+high-review`・読めないもののどれかで、上位モデルで実装したと記録されていないコミットがあるとき）、チェックポイントのクロスチェックの修正を含むブランチ全体を、その後で見る（1.2 の「チェックポイントを置く位置」）。どのフェーズグループも最後と判断されず、ブランチにローカルの CLI レビューの試行の記録がないときは、チェックポイントの安全網（1.2）の CLI レビューが、その修正を含むブランチ全体を見る。上位モデルのレビューもこの安全網も走らないときは、PR を開く前にはどのレビューも見直さない。その修正と PR を作成した後の変更は、マージの前のクロスチェックが見る。ただし、マージの前のクロスチェック自身の修正を見る自動のレビューはない。全体を見るレビュー（セルフレビュー、ローカルの CLI レビュー）に対し、判断の誤りが重い箇所を別の役割で絞って見る。クロスチェックが見ていないコミットを残したまま PR を開かないように、チェックポイントと push の直前で記録を確かめる。走れないときは止めずに「走らなかった」と記録し、PR の説明に載せる（PR を開く前の Antigravity の重い側だけは引き継ぐ）。この記録も有効な記録として数えるので、その範囲は見られないまま PR に入る。
-   **正本:** [cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)、単独で走らせる [crosscheck.md](../../../.claude/commands/crosscheck.md)、マージの前のクロスチェックを走らせる条件と守りは [runpr.md](../../../.claude/commands/runpr.md)。

### 3.5. 上位モデルのレビュー（`/weakreview` で単独に走らせる場合を含む）

-   **受け持つもの:** 2 つのレビューの組である。正しさのレビューは、バグと、要件・設計・計画との食い違いを見る。弱いモデルの失敗のレビューは、軽いモデルが `runplan.md` に従うときにしがちな、字面の指示を満たして判断を落とす失敗を見る。2 つは `high` の役割で並行して走り、確かめ直しも `high` の役割で走る。
-   **見ないもの:** 再利用、簡素化、効率（`/simplify` の範囲）。
-   **補い合い:** 実装モデル要件が `high`・`standard+high-review`・読めない値の PR で、PR を開く前に、PR の全コミットを `high` の役割で見る。`low` の PR と、値のない PR では走らない。除外できるコミットを除くすべてのコミットが、自分のモデルを確かめられるハーネス（Claude Code）で `high` の役割で実装したと記録されていれば、実装した時点で上位モデルが見ているので、走らせない。記録のないコミットが 1 つでもあれば、記録のあるコミットも含めて PR の全コミットを見る。Antigravity と OpenCode は実装の記録を書かないので、そこで実装したコミットがあればレビューが走る。`/weakreview` は、同じレビューを利用者が任意の範囲に走らせるものである。
-   **正本:** [high-review.md](../../../.claude/commands/_lib/high-review.md)、[weakreview.md](../../../.claude/commands/weakreview.md)。

### 3.6. エスカレーションの判定

-   **受け持つもの:** 最後の手動の PR レビューの後の変更が、ローカルのレビューで代えられない種類のもの（5 つの基準）かを判定し、マージの質問の勧め（PR レビューかマージか）を決めること。信頼の境界・セキュリティ・永続性に触れる変更は、PR レビューを勧める。それ以外の基準だけに当たる変更は、その範囲をローカルの CLI かクロスチェックの部分レビュー（マージの前のクロスチェックを含む）が見たかで勧めが変わる。クロスチェックは、判定のツールが PR の種類の側で数える記録（`run` の記録と、理由が `no-target` の `not run` の記録）の範囲だけを見たとする。どの記録を数えるかは 4.2 にある。`/runpr` の記帳のコミットは問わない（記帳のコミットに数えるものも 4.2 節の「どのコミットをレビューが見たか」にある）。マージの前のクロスチェック自身の修正は「見た」に数えない。マージの前のクロスチェックの判定が失敗したときと、手元の HEAD が PR の head と違うときは、範囲のすべてを見たとはしない。マージの質問の要約は、この判定（`記録で判定`）と、クロスチェックの記録の結果を、PR を開く前のものとマージの前のものに分けて示す。
-   **作成コマンドでの使い方:** 作成コマンドも、push の直前に同じワーカーと基準でブランチ全体を見る。答えは勧めではなく、手動の PR レビューの要否の判定（1.5）に使う。
-   **見ないもの:** 変更の中身の正しさ。`/runpr` では、判定は依頼を投稿せず、勧めを決めるだけである。
-   **補い合い:** 手動の PR レビューの割り当てを、ローカルのレビューで足りない変更に絞って使う。判定は、セッションのモデルではなく `high` の役割で走る。軽いセッションのモデルが「必要ない」と答えて関門を弱めないためである。走れないときは、PR レビューを勧める側に倒す。
-   **正本:** [pr-review-escalation.md](../../../.claude/commands/_lib/pr-review-escalation.md)、勧めへの読み替えは [runpr.md](../../../.claude/commands/runpr.md)。

### 3.7. 手動の PR レビュー

-   **受け持つもの:** 作成した PR を、外部のレビューサービス（CodeRabbit か Sourcery AI）が GitHub の上でレビューすること。指摘はスレッドになり、`/fixpr` が片付ける。
-   **見ないもの:** 依頼より後の変更。自動の PR レビューは、どちらのサービスでも走らない。
-   **補い合い:** ローカルの CLI レビューとは別の割り当てで、PR 全体を見る。依頼を投稿するのは 2 か所だけである。作成コマンドは、PR を開いた直後に、要否の判定が (A) のときか、(B) で人が「頼む」と答えたときに、CodeRabbit に 1 回だけ依頼する（1.5）。`/runpr` は、利用者がマージの質問で選んだときだけ投稿し、エスカレーションの判定がいつ勧めるかを決める。利用者が GitHub で手で投稿した依頼も、`/runpr` は完了を待つ。
-   **正本:** [runpr.md](../../../.claude/commands/runpr.md)、作成コマンドの依頼は [pr-review-request.md](../../../.claude/commands/_lib/pr-review-request.md)、[ADR-0013](../adr/0013-review-setup.md)。依頼先の一覧は [_context.md](../../../.claude/commands/_context.md) の「PR reviewers」。

### 3.8. 人のレビュー

-   **受け持つもの:** PR の中身の判断と、マージの質問への答え。文書の PR では、文書を承認する。簡易な進め方では、3 文書を 1 回の答えで承認するか、通常の進め方へ戻す。作成コマンドが人に問わずに決めたことも、ここで確かめる。
-   **見ないもの:** 機械が確かめられる細部。ほかのレビューが、人のレビューの前に直しておく。
-   **補い合い:** すべての自動のレビューの後に、最後の判断として置かれる。手動の PR レビューを頼むかも、エスカレーションの判定の勧めと、マージの前のクロスチェックの結果を見て人が決める。例外は、作成コマンドの要否の判定が (A) のときの依頼で、人のレビューより前に、人に問わずに走る（1.5）。
-   **正本:** [runpr.md](../../../.claude/commands/runpr.md)、承認の流れは [requirements_process.md](../conventions/requirements_process.md) の「Review Flow」と「Simple Process」。

### 3.9. README の同期の翻訳のレビュー

-   **受け持つもの:** `README.md` の変更を `README.en.md` に訳したとき、その訳の正確さ（抜け、原文にない付け足し、誤訳、用語の不統一）と読みやすさ。
-   **見ないもの:** `README.md` そのものの中身。`README.md` が変わらないときは走らない。
-   **補い合い:** 訳を作ったセッションの見落としを、別のサブエージェントが補う。同期の確かめ自体は、テスト（`TestReadmeSyncMarker`）が機械的に行う。
-   **正本:** [mktrans.md](../../../.claude/commands/mktrans.md)。

### 3.10. 受け渡しのレビュー（`/relayreview`）

-   **受け持つもの:** 作成者とも、クロスチェックとも違うかもしれない系統の目で、PR を作成した後にもう一度見ること。レビュアーは、利用者が選んだ別のサービスのエージェントで、プロンプトのファイルを読み、結果のファイルを書く。結果のフェーズは、結果のファイルを信頼しない入力として `fixprguard` で検査し、指摘ごとに反証を先にして、自分で確かめた証拠があるものだけを必要か任意とする。必要の指摘はその場で直し、任意と未検証の指摘は利用者が選んだものだけを直す。
-   **見ないもの:** 修正のコミットそのもの（その場ではどのレビューも見ない）。PR 本文とコミットメッセージへの指摘は、直さずに記録だけ残す。
-   **補い合い:** 系統の違いで、ほかのレビューの見落としを補う。同じ系統のレビュアーも止めず、すでにクロスチェックが見た箇所の外と、テストが落ちうるかに観点を向ける。修正のコミットは、`/runpr` のマージの前のクロスチェックが見る。記録の行は、判定のツールの判定にもエスカレーションの判定にも数えないので、このレビューを走らせても、ほかのレビューが走るかは変わらない（修正のコミットが未レビューの変更に加わることのほか）。
-   **正本:** [relayreview.md](../../../.claude/commands/relayreview.md)、決定は [ADR-0060](../adr/0060-relay-review.md)、守りの道具は [fixprguard_guide.md](fixprguard_guide.md) の 5 章。

## 4. 記録と判定

各レビューは、コミットメッセージに記録行を残す。判定のツール `decide` は、ブランチの記録行を読み、レビューを走らせるか、記録が有効か、どのコミットをレビュー済みとみなすか、マージの前のクロスチェックが何を見るかを決める。記録行の文法は本書に書かない。各手順の記録行の節（[local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)・[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)・[high-review.md](../../../.claude/commands/_lib/high-review.md) の「Record lines」と、[pr-review-request.md](../../../.claude/commands/_lib/pr-review-request.md) の「The outcome record line」）と [decide-tool.md](../../../.claude/commands/_lib/decide-tool.md) を参照する。

### 4.1. 記録行の種類

-   **ローカルの CLI レビュー:** 見た範囲、見なかった範囲（CLI の失敗のほか、試行の後のトリアージの修正）、退けた・後回しにした・判断のつかない指摘。加えて、`/runplan` が CLI を呼ぶ直前に空のコミットに残す、試行を始めたことを示す印がある。見た範囲は、マージの前のクロスチェックの対象とエスカレーションの判定に使う。試行の記録（見た範囲、CLI の失敗の範囲、試行を始めた印）は、CLI をもう一度呼ぶかの判定に使う。後回しにした指摘と判断のつかない指摘は、PR の説明に載せる。退けた指摘はコミットメッセージにだけ残る。
-   **クロスチェックの部分レビュー:** 走ったか（走らなかったときは理由）、見た範囲、基準に当たる箇所と外した箇所の一覧、指摘。単独の経路と merge check の修正の範囲（`Cross-check fixes:`）もある。加えて、チェックポイントで記録を確かめたことを示す印と、Antigravity で引き継ぎのために止まったことを示す印がある。
-   **マージの前のクロスチェック:** クロスチェックの部分レビューと同じ記録に、マージの前のクロスチェックの記録であることを示す印（`Cross-check review: merge-gate`）と、その修正の範囲（`Merge gate fixes:`）を加えて、1 つの記録のコミットに残す。印は、マージの質問の要約が PR を開く前の記録とマージの前の記録を分けることと、判定のツールが前のマージの前のクロスチェックの修正を見分けることに使う。
-   **merge check:** 走ったか、確かめたマージコミット、見た箇所、指摘。
-   **上位モデルのレビュー:** レビューを済ませたことを示して再実行を省く記録と、人が退けた指摘を後のレビューに伝える記録の 2 種類がある。
-   **実装の記録:** フェーズグループの範囲と、それを実装したモデル。自分のモデルを確かめられるハーネス（Claude Code）だけが書く。
-   **手動の PR レビュー（作成コマンドが依頼したもの）:** 要否の判定の行（`Manual PR review decision:`。結果、判定した範囲、当たった基準、(B) になった理由、ワーカーのモデル）を PR を開く前の空のコミットに、依頼の結果の行（`Manual PR review outcome:`。結果と (B) の人の答え）を PR を開いた後の空のコミットに残す。後者は、依頼が完了して修正がなかったときと (C) では作らない。今はどの判定もこの 2 つの行を読まない（読み手は [#1234](https://github.com/isseis/yt2column/issues/1234) で足す）。
-   **受け渡しのレビュー:** プロンプトの識別子、見た範囲、PR の種類、宣言のレビュアーの系統、作成者とクロスチェックとの系統の比べ、区分ごとの数、直した指摘。修正のコミットの後の空の記録のコミットに、`fixprguard` が書く。判定のツールは、この行を読まず、どの判定にも数えない。記録のコミットは空なので、「見た」かの判定では見たコミットとして扱われ、修正のコミットだけが未レビューの変更に加わる。

### 4.2. 判定のツール `decide` が決めること

-   **上位モデルのレビューを走らせるか:** 実装モデル要件と、実装の記録と、済ませた記録から決める。
-   **クロスチェックの記録が有効か:** 記録が有効か、確かめていないマージコミット（merge check が必要なもの）があるかを、起動（`/runplan` の最後のフェーズグループ）、チェックポイント、push の直前で判定する（`cross-check`）。`/crosscheck` は、見る範囲もこのツールで決める。
-   **ローカルの CLI の試行の記録があるか:** `/runplan` の最後のフェーズグループと PR の前の手順の安全網が、CLI を呼ぶかを決めるために問う（`cli-attempts`）。見た範囲、CLI の失敗の範囲、試行を始めた印のどれかがあれば、試行の記録があるとする。修正の範囲の行は数えない。
-   **どのコミットをレビューが見たか:** ローカルの CLI の見た範囲に加え、数えるクロスチェックの記録の範囲、空のコミット、計画書のチェックボックスだけのコミット、`/runpr` の記帳のコミットを「見た」とする（`coverage`）。記帳のコミットは、`PRE_MERGE` が承認などを書き込むだけのコミットで、その後に記帳のコミット・空のコミット・計画書のチェックボックスだけのコミットしかないものだけを数える。数えるクロスチェックの記録は、呼び出しが渡す PR の種類の側で変わる。重い側では重い側の役割の記録だけを、軽い側では両方の役割の記録を数える。修正の範囲の行（`Cross-check fixes:`・`Merge gate fixes:`）と、ローカルの CLI の「走らなかった」の範囲は、「見た」に数えない。エスカレーションの判定の前（`/runpr`）と、タスク文書の PR の説明でどのレビューも見ていないコミットを挙げるとき（共通の引き渡し）に使う。規則の正本は `internal/decide/review_records.go` の冒頭の注釈である。ただし、エスカレーションの判定の前では、同じ流れ（マージの前のクロスチェックを走らせるかの判定から、続くエスカレーションの判定まで）の `merge-gate` が `SKIP none` を返し、使い回しの条件を満たすときは、`coverage` を呼ばずにその結果で代える。`merge-gate` を呼び始めてから、ターンの終わりや、セッションが知ることのできる人の答えの待ちを挟んだとき（Claude Code でセッションに知らされないコマンドの承認の問いは数えない）、渡した値や `origin/main` のコミットが変わったとき、確かめる値が会話に残っていないときは使い回さず、`coverage` を呼ぶ。
-   **ローカルの CLI が見なかったコミット:** 実装の PR と単独の変更の PR の説明に挙げる未レビューの一覧は、ローカルの CLI の見た範囲だけを数える（`unreviewed`）。
-   **クロスチェックの修正のコミット:** タスク文書の PR の説明に、PR を開く前のクロスチェックの指摘を直したコミットを挙げる（`cross-check-fixes`）。
-   **マージの前のクロスチェックが何を見るか:** `coverage` と同じ範囲と規則で「見た」と分からないコミットを挙げ、それが前のマージの前のクロスチェックの修正だけなら走らせないとし、そうでなければ、見る範囲（記録の始まりから head まで）か、見るコミットの一覧と、確かめる必要のあるマージコミットを返す（`merge-gate`）。一覧が大きすぎるときや、確かめられないマージコミットがあるときは、PR 全体を見るとする。マージコミットのうち、`main` が持ち込んだ文書を参照する PR の箇所は、merge check と同じく `merge-reference` が探す。「見た」と分からないコミットがなく `SKIP none` を返したときは、使い回しの条件を満たせば、同じ流れのエスカレーションがその結果を `coverage` の `ALL` として使う。
-   **PR を開く前に手動の PR レビューの依頼が必要か:** エスカレーションのワーカーの答えと、`coverage` と同じ規則で数えた「見た」コミットから、人のレビューの前に依頼する (A)、人に問う (B)、依頼しない (C) のどれかに読み替え、要否の判定の記録の行（`Manual PR review decision:`）を作る（`request-decision`）。作成コマンドが、共通の引き渡しで push の直前の確かめの後に呼ぶ（1.5）。ワーカーが走らなかったときや、答えが決まった形でないときは、答えを直して読まずに (B) とする。
-   **受け渡しのレビューの材料:** プロンプトのフェーズで、見る範囲、PR の種類、変えたファイルと周りのファイル、作成者とクロスチェックのモデルとその系統と系列（`_context.md` の「Model families」の表で引く）を読む（`relay-inputs`）。判定はせず、プロンプトの材料だけを出す。
-   **ワーカーの前後で状態が変わったかを比べるハッシュ:** モデルを固定したワーカー（クロスチェックの部分レビュー、マージの前のクロスチェック、merge check、上位モデルのレビュー、エスカレーション）と、Antigravity で役割のモデルを使うサブエージェントの前後で、この worktree の git の状態をとってハッシュにする（`worktree-state`）。比べるのは手順で、ツールは比べない。1 回のレビューの実行のどの呼び出しも、ワーカーの起動の前に解決した同じ `origin/main` のコミットからビルドする。

### 4.3. 判定のツールの走らせ方

手順は、判定のツールを呼ぶたびに、`origin/main` の起動スクリプトで、同じ `origin/main` のコミットから `decide` をビルドして走らせる。エスカレーションの判定の前に `merge-gate` の `SKIP none` を使い回すとき（4.2）も、使うのは同じ流れで `origin/main` からビルドしたツールの出力であり、使い回すのは使い回しの条件を満たす場合に限る。作業ツリーの `decide` は使わない。そのため、レビューされるブランチの変更が判定を変えることはない。判定を決める規則をエージェントの読み取りに任せず、テストのある Go のツールに置く方針は [ADR-0014](../adr/0014-deterministic-checks-in-go.md) にある。

## 5. 正本への参照

### 5.1. 手順の正本

| 正本 | 何の正本か |
|---|---|
| [mkreq.md](../../../.claude/commands/mkreq.md)・[mkarch.md](../../../.claude/commands/mkarch.md)・[mkplan.md](../../../.claude/commands/mkplan.md) | 文書のコマンドのセルフレビュー |
| [pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md) | PR の境界のレビュー |
| [simple-process.md](../../../.claude/commands/_lib/simple-process.md) | 簡易な進め方の 3 文書のレビュー |
| [runplan.md](../../../.claude/commands/runplan.md) | フェーズグループごとのレビュー、最後のフェーズグループのローカルの CLI レビュー、PR の前の手順 |
| [task-pr-handoff.md](../../../.claude/commands/_lib/task-pr-handoff.md) | 共通の引き渡し（Part B） |
| [runpr.md](../../../.claude/commands/runpr.md)・[fixpr.md](../../../.claude/commands/fixpr.md) | PR を作成してからマージするまでのレビュー（マージの前のクロスチェックを走らせる条件と守りを含む） |
| [review-subagent-pattern.md](../../../.claude/commands/_lib/review-subagent-pattern.md) | サブエージェントのレビューの共通の手順（単体、パネル、確かめ直し） |
| [japrose.md](../../../.claude/commands/japrose.md) | 日本語の文章の質のレビュー |
| [local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)・[triage-pattern.md](../../../.claude/commands/_lib/triage-pattern.md) | ローカルの CLI レビューと指摘のトリアージ |
| [cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)・[crosscheck.md](../../../.claude/commands/crosscheck.md) | クロスチェックの部分レビュー、merge check、マージの前のクロスチェック、引き継ぎ |
| [high-review.md](../../../.claude/commands/_lib/high-review.md)・[weakreview.md](../../../.claude/commands/weakreview.md) | 上位モデルのレビュー |
| [pr-review-escalation.md](../../../.claude/commands/_lib/pr-review-escalation.md) | エスカレーションの判定 |
| [pr-review-request.md](../../../.claude/commands/_lib/pr-review-request.md) | 作成コマンドの、手動の PR レビューの要否の判定、依頼、完了の後の処理 |
| [mktrans.md](../../../.claude/commands/mktrans.md) | README の同期の翻訳のレビュー |
| [relayreview.md](../../../.claude/commands/relayreview.md) | 受け渡しのレビュー（プロンプトのフェーズと結果のフェーズ） |
| [decide-tool.md](../../../.claude/commands/_lib/decide-tool.md) | 判定のツール `decide` の呼び出し |
| [_context.md](../../../.claude/commands/_context.md) | 役割とモデルの対応（「Harness model mapping」）、コマンドの送り先（「Command routing」）、PR レビューの依頼先（「PR reviewers」） |
| [harness.md](../../../.claude/commands/_lib/harness.md) | ハーネスの見分け方と、OpenCode での扱い |

### 5.2. 関係する ADR と承認の流れ

| 正本 | 何の正本か |
|---|---|
| [ADR-0013](../adr/0013-review-setup.md) | PR レビュー（CodeRabbit と Sourcery AI の手動の併用）とローカルの CLI レビューの体制（PR ごとに 1 回の試行、PR を作成した後の変更をマージの前のクロスチェックで見ること）、本書の保守の決まり |
| [ADR-0014](../adr/0014-deterministic-checks-in-go.md) | 決定的な判定をテストのある Go の開発ツールに置く方針（判定のツール `decide` など） |
| [ADR-0015](../adr/0015-untrusted-review-threads.md) | レビューのスレッドと Bot への依頼を信頼しない扱い |
| [ADR-0042](../adr/0042-implementation-model-tiers.md) | 実装モデル要件と、上位モデルのレビューを走らせる条件 |
| [ADR-0047](../adr/0047-runpr-merge-question.md) | `/runpr` のマージの質問の形 |
| [ADR-0050](../adr/0050-fable-partial-review.md) | クロスチェックの部分レビュー、マージの前のクロスチェック、Antigravity の重い側の引き継ぎ |
| [ADR-0055](../adr/0055-harness-independent-commands.md) | 手順の正本をハーネスから切り離し、ハーネスごとの差をアダプタに置く方針 |
| [ADR-0060](../adr/0060-relay-review.md) | 受け渡しのレビューを独立したコマンドにし、その記録をほかのレビューの判定に数えないこと |
| [requirements_process.md](../conventions/requirements_process.md) の「Review Flow」と「Simple Process」 | 文書の承認の流れ（通常の進め方と簡易な進め方） |
