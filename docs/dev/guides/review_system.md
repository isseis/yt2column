# レビュー体制のガイド

本書は、開発フロー（`/mkreq` から `/runpr` まで）に組み込まれたレビューの全体像を解説する。どの段階で何のレビューが走り、それぞれが何を受け持ち、どのモデルの系統で走り、どの利用枠を消費するかを、1 か所で見渡せるようにする。

-   **範囲:** 今のレビュー体制の解説だけである。再設計の案は書かない。再編は [#1104](https://github.com/isseis/yt2column/issues/1104) の各段階で扱う。
-   **正本との関係:** 手順とチェックリストの正本は、`.claude/commands/` の各コマンドの定義と `_lib/` の共通の手順である。決定の理由の正本は各 ADR である。本書はそれらを要約してリンクするだけで、手順の細部（ステップ番号、チェックリストの項目、記録行の文法、具体的なモデルの名前）は写さない。本書と正本が食い違えば、正本に従う。

## 扱わないもの

-   **試行中の手順:** PR を作成した後に Gemini で追加のレビューを行う試行（2026-12-01〜）は、まだ手順として決まっていないので扱わない。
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

開発フローのレビューは、4 つの流れに分けて示す。文書の PR、実装の PR、PR を作成してからマージするまで、Antigravity での引き継ぎである。4 枚の図は同じ記法で描く。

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

文書のコマンド（`/mkreq`・`/mkarch`・`/mkplan`）は、人に未決の判断を問うてから文書を書き、セルフレビューと `japrose` を経て、共通の引き渡しに入る。承認済みの計画書に PR の境界を入れる経路（[pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md)）は共通の引き渡しを通らず、`/runpr` の作成の経路で PR を開く。共通の引き渡しでは、ブランチ全体のローカルの CLI レビューとクロスチェックの部分レビューが並行して走る。その後、チェックポイントと push の直前の 2 か所で、クロスチェックの記録を確かめる。クロスチェックが見ていないコミットがあれば、そのコミットをクロスチェックで見直す（見ていないコミットのクロスチェック）。

一度で走り切れば、クロスチェックが見ていないコミットは残らない。ここでの「見た」は記録があることで、クロスチェックが走れずに「走らなかった」と記録した範囲も含む。その範囲は実際には見られないまま、PR の説明に「走らなかった」の行として載り、単独の `/crosscheck` で見直せる（2.6）。クロスチェックの記録を確かめる 3 つの判定は、記録を残さずに止まった範囲（引き継ぎなど）と、走らせ直す前にブランチに入ったコミット（人の手直し、前の実行の途中までのコミット、`main` の取り込みのマージコミット）を拾うためにある。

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
    CLI["ブランチ全体の<br>ローカルの CLI レビュー"]
    XCQ{"クロスチェックが見ていない<br>コミットがあるか"}
    XC["クロスチェックの部分レビュー<br>（/mkreq・/mkarch は重い側、<br>/mkplan は軽い側）"]
    TRI("指摘のトリアージと修正<br>（セッションのモデル）")
    README{"英語版の README が<br>README.md とずれているか"}
    TR["README の同期の<br>翻訳のレビュー<br>（セッションのモデル）"]
    CP{"チェックポイント:<br>クロスチェックが見ていない<br>コミットがあるか"}
    REM1["見ていないコミットの<br>クロスチェック<br>（単独の部分レビューか merge check）"]
    REM1C["その修正の<br>ローカルの CLI レビュー"]
    GUARD("文書のガード")
    UNREV{"ローカルの CLI も<br>クロスチェック（重い側）も<br>見ていないコミットがあるか"}
    CLI2["そのコミットの<br>ローカルの CLI レビュー"]
    PP{"push の直前:<br>クロスチェックが見ていない<br>コミットがあるか"}
    REM2["見ていないコミットの<br>クロスチェック"]
    REM2C["その修正の<br>ローカルの CLI レビュー"]
    RECHK("README の同期・文書のガード・<br>記録の最後の確かめ")
    PR((("PR の作成")))
    STOP1((("止まる")))
    STOP2((("止まる")))
    STOP3((("止まる")))
    STOP4((("止まる")))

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
    COMMIT -->|"並行"| CLI
    COMMIT -->|"並行"| XCQ
    XCQ -->|"ある"| XC
    XCQ -->|"ない"| TRI
    CLI --> TRI
    CLI -.->|"走れなければ<br>not run を記録"| TRI
    XC --> TRI
    XC -.->|"走れなければ<br>not run を記録"| TRI
    TRI --> README
    README -->|"はい"| TR
    README -->|"いいえ"| CP
    TR --> CP
    CP -->|"あるか、未確認の<br>マージコミットがある"| REM1
    CP -->|"なく、未確認の<br>マージコミットもない"| GUARD
    REM1 --> REM1C
    REM1C -->|"README の同期を確かめ直す"| GUARD
    GUARD --> UNREV
    UNREV -->|"ある"| CLI2
    UNREV -->|"ない"| PP
    CLI2 --> PP
    PP -->|"あるか、未確認の<br>マージコミットがある"| REM2
    PP -->|"なく、未確認の<br>マージコミットもない"| PR
    REM2 --> REM2C
    REM2C --> RECHK
    RECHK --> PR
    GUARD -->|"落ちれば直して<br>やり直す"| GUARD
    TRI --> STOP1
    TR --> STOP2
    REM1C --> STOP3
    RECHK --> STOP4

    class START,PR neutral
    class ASK human
    class STOP1,STOP2,STOP3,STOP4 stopnode
    class WRITE,SELF,PRB,THREE,PERDOC,JA,XC,TRI,TR,REM1,REM2,SIMPLE,PHASES,RISK agent
    class CLI,CLI2,REM1C,REM2C external
    class COMMIT,XCQ,README,CP,GUARD,UNREV,PP,RECHK determ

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
    linkStyle 40,41,42,43 stroke:#bbbbbb,stroke-width:1px;
```

-   **見ていないコミットのクロスチェック:** クロスチェックが見ていないコミットがあれば、単独の部分レビューを走らせる。確かめていないマージコミットだけが残っていれば、merge check を走らせる。
-   **Antigravity の重い側:** `/mkreq`・`/mkarch` を Antigravity で走らせると、重い側のクロスチェックを起動できないので、push の前に止まって Claude Code に引き継ぐ（1.4）。

### 1.2. 実装の PR（`/runplan`）

`/runplan` は、フェーズグループごとに、コードのレビュー、テストのレビュー、ローカルの CLI レビューを走らせる。実装が決定の変更に当たれば、実装を止めて人に問う。PR の前の最後のフェーズグループでは、ローカルの CLI レビューと軽い側のクロスチェックの部分レビューが並行する。PR のチェックポイントでは、クロスチェックの記録を確かめた後、グリーンゲートを通し、PR の前の手順（ブランチ全体のローカルの CLI レビューと上位モデルのレビュー、どちらも条件付き）を経て、共通の引き渡しに合流する。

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
    CLI["フェーズグループの<br>ローカルの CLI レビュー"]
    CLI2["フェーズグループの<br>ローカルの CLI レビュー"]
    XCQ{"クロスチェックが見ていない<br>コミットがあるか"}
    XC["軽い側のクロスチェックの<br>部分レビュー（PR の全コミット）"]
    TRI("指摘のトリアージと修正<br>（セッションのモデル）")
    REC("実装の記録とレビューの記録")
    NEXT{"次は何か"}
    CP{"チェックポイント:<br>クロスチェックが見ていない<br>コミットがあるか"}
    REM1["見ていないコミットの<br>クロスチェック<br>（単独の部分レビューか merge check）"]
    REM1C["その修正の<br>ローカルの CLI レビュー"]
    GG("グリーンゲート")
    B1{"ブランチに、ローカルの CLI が<br>見なかった範囲の記録があるか"}
    BCLI["ブランチ全体の<br>ローカルの CLI レビュー"]
    B2{"上位モデルのレビューが要るか<br>（実装モデル要件と実装の記録）"}
    HIGH["上位モデルのレビュー<br>（high）"]
    README{"英語版の README が<br>README.md とずれているか"}
    TR["README の同期の<br>翻訳のレビュー<br>（セッションのモデル）"]
    GG2("グリーンゲート")
    REDO{"上位モデルのレビューが<br>要るか（決め直す）"}
    HIGH2["上位モデルのレビュー<br>（high）"]
    UNREV{"ローカルの CLI も<br>クロスチェック（重い側）も<br>見ていないコミットがあるか"}
    CLI3["そのコミットの<br>ローカルの CLI レビュー"]
    PP{"push の直前:<br>クロスチェックが見ていない<br>コミットがあるか"}
    REM2["見ていないコミットの<br>クロスチェック"]
    REM2C["その修正の<br>ローカルの CLI レビュー"]
    REDO2{"上位モデルのレビューが<br>要るか（決め直す）"}
    HIGH3["上位モデルのレビュー<br>（high）"]
    RECHK("README の同期・グリーンゲート・<br>記録の最後の確かめ")
    PR((("PR の作成")))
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
    LAST -->|"いいえ"| CLI
    LAST -->|"はい（並行）"| CLI2
    LAST -->|"はい（並行）"| XCQ
    XCQ -->|"ある"| XC
    XCQ -->|"ない"| TRI
    CLI2 --> TRI
    CLI2 -.->|"走れなければ<br>not run を記録"| TRI
    XC --> TRI
    XC -.->|"走れなければ<br>not run を記録"| TRI
    CLI --> REC
    CLI -.->|"走れなければ<br>not run を記録"| REC
    TRI --> REC
    REC --> NEXT
    NEXT -->|"同じ PR のフェーズグループ"| IMPL
    NEXT -->|"PR のチェックポイント"| CP
    CP -->|"あるか、未確認の<br>マージコミットがある"| REM1
    CP -->|"なく、未確認の<br>マージコミットもない"| GG
    REM1 --> REM1C
    REM1C --> GG
    GG -->|"落ちれば直して<br>やり直す"| GG
    GG --> B1
    B1 -->|"ある"| BCLI
    B1 -->|"ない"| B2
    BCLI --> B2
    B2 -->|"要る"| HIGH
    B2 -->|"要らない"| README
    HIGH --> README
    README -->|"はい"| TR
    README -->|"いいえ"| GG2
    TR --> GG2
    GG2 -->|"直すコミットができた"| REDO
    GG2 -->|"通った"| UNREV
    REDO -->|"要る"| HIGH2
    REDO -->|"要らない"| UNREV
    HIGH2 --> UNREV
    UNREV -->|"ある"| CLI3
    UNREV -->|"ない"| PP
    CLI3 --> PP
    PP -->|"あるか、未確認の<br>マージコミットがある"| REM2
    PP -->|"なく、未確認の<br>マージコミットもない"| PR
    REM2 --> REM2C
    REM2C --> REDO2
    REDO2 -->|"要る"| HIGH3
    REDO2 -->|"要らない"| RECHK
    HIGH3 --> RECHK
    RECHK --> PR
    REM1C --> STOP1
    HIGH --> STOP2
    TR --> STOP3
    BCLI --> STOP4
    RECHK --> STOP5

    class START,PR neutral
    class ASK human
    class STOP1,STOP2,STOP3,STOP4,STOP5 stopnode
    class IMPL,DCQ,CODE,TESTQ,TEST,LAST,XC,TRI,NEXT,REM1,B1,HIGH,TR,HIGH2,REM2,HIGH3 agent
    class CLI,CLI2,REM1C,BCLI,CLI3,REM2C external
    class XCQ,REC,CP,GG,B2,README,GG2,REDO,UNREV,PP,REDO2,RECHK determ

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
    linkStyle 55,56,57,58,59 stroke:#bbbbbb,stroke-width:1px;
```

-   **共通の引き渡しとの違い:** README の同期から後は、共通の引き渡しと同じである。ただし、`/runplan` では、共通の引き渡しの初めのブランチ全体のローカルの CLI レビューと、それと並行するクロスチェックは走らない。フェーズグループごとのレビューが、その代わりである。
-   **チェックポイントを置く位置:** チェックポイントは、グリーンゲートと上位モデルのレビューより前にある。merge check の修正を、上位モデルのレビューの範囲に入れるためである。
-   **上位モデルのレビューは走れなければ止まる:** ほかのレビューと違い、走れなかったときに「走らなかった」を記録して先へ進むことはせず、PR を開かずに止まる。
-   **エージェントが決める条件:** 「テストを足したか変えたか」「PR の前の最後のフェーズグループか」「次は何か」「ブランチに、ローカルの CLI が見なかった範囲の記録があるか」は、セッションのモデルが計画やコミットの記録を読んで決める。判定のツールは使わない。
-   **実装の記録を書けないハーネス:** Antigravity と OpenCode は、自分のモデルを確かめられないので、実装の記録を書かない。そのため、チェックポイントの印の後に選んだどのフェーズグループも、PR の前の最後のフェーズグループとして扱い、軽い側のクロスチェックを走らせる。

### 1.3. PR を作成してからマージするまで（`/runpr`・`/fixpr`）

人が PR をレビューしてから `/runpr` を走らせる。PR のない単独の変更では、`/runpr` が、ブランチ全体のローカルの CLI レビューと README の同期を経て、その後のコミットをローカルの CLI かクロスチェック（今は重い側の記録だけ）が見たことを確かめてから PR を作る。`/runpr` は CI とレビューのスレッドを待ち、スレッドを `/fixpr` で片付ける。`/fixpr` の各ラウンドの修正は、ローカルの CLI レビューが見る。未レビューの変更が残っていれば、エスカレーションの判定がマージの質問の勧めを決める。手動の PR レビューは、利用者がマージの質問で選んだときだけ走る。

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
    SCLI["ブランチ全体の<br>ローカルの CLI レビュー"]
    README{"英語版の README が<br>README.md とずれているか"}
    TR["README の同期の<br>翻訳のレビュー<br>（セッションのモデル）"]
    SUNREV{"ローカルの CLI も<br>クロスチェック（重い側）も<br>見ていないコミットがあるか"}
    SCLI2["そのコミットの<br>ローカルの CLI レビュー"]
    MKPR("PR の作成")
    HUMAN["人のレビュー<br>（/runpr を走らせる前）"]
    WAIT("CI とレビューのスレッドを待つ<br>（手で投稿した依頼の PR レビューも待つ）")
    THR{"未解決で、/fixpr に<br>まだ渡していない<br>スレッドがあるか"}
    FIX("/fixpr のラウンドの<br>トリアージと修正<br>（セッションのモデル）")
    FCQ{"ラウンドが<br>コミットを作ったか"}
    FCLI["修正の<br>ローカルの CLI レビュー"]
    UNR{"最後の手動の PR レビューの後に<br>未レビューの変更があるか"}
    ESC["エスカレーションの判定<br>（high）"]
    MQ{"マージの質問"}
    MAN["手動の PR レビュー<br>（CodeRabbit か Sourcery AI）"]
    RET["戻すコミットの<br>ローカルの CLI レビュー"]
    MERGE((("マージ")))
    STOP1((("止まる")))
    STOP2((("止まる")))
    STOP3((("止まる")))
    STOP4((("止まる")))

    START --> HAS
    HAS -->|"ない（単独の変更）"| COQ
    COQ -->|"はい"| SCLI
    COQ -->|"いいえ"| MKPR
    SCLI --> README
    SCLI -.->|"走れなければ<br>not run を記録"| README
    README -->|"はい"| TR
    README -->|"いいえ"| SUNREV
    TR --> SUNREV
    SUNREV -->|"ある"| SCLI2
    SUNREV -->|"ない"| MKPR
    SCLI2 --> MKPR
    MKPR --> WAIT
    HAS -->|"ある（作成コマンドが開いた）"| HUMAN
    HUMAN --> WAIT
    WAIT --> THR
    THR -->|"ある"| FIX
    FIX --> FCQ
    FCQ -->|"はい"| FCLI
    FCQ -->|"いいえ"| THR
    FCLI -->|"新しい head で確かめ直す"| WAIT
    THR -->|"ない"| UNR
    UNR -->|"ある"| ESC
    UNR -->|"ない"| MQ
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

    class START,MERGE neutral
    class HUMAN,MQ human
    class STOP1,STOP2,STOP3,STOP4 stopnode
    class MKPR,FIX,ESC,TR agent
    class SCLI,SCLI2,FCLI,MAN,RET external
    class HAS,COQ,README,SUNREV,WAIT,THR,FCQ,UNR determ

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
    linkStyle 31,32,33,34 stroke:#bbbbbb,stroke-width:1px;
```

-   **人の判断:** マージの質問に答えるのは人である。マージ、文書の承認、手動の PR レビューの依頼、簡易な進め方から通常の進め方へ戻すことは、この答えで決まる。通常の進め方へ戻すことは、マージの質問の前の、後回しのスレッドの問いでも選べる。
-   **エスカレーションの判定の役目:** 判定は勧めを決めるだけで、手動の PR レビューの依頼を自分では投稿しない。判定が走れなかったときは、PR レビューを勧める側に倒す。
-   **止まる箇所:** 待つ間には、CI の失敗、ほかの人の書き込み、未解決のまま残るスレッドなどで止まる。`/fixpr` のラウンドは、範囲の外の変更、ビルドの失敗、実装の PR での除外のスレッドなどで止まる。

### 1.4. Antigravity での引き継ぎ

Antigravity は重い側の役割を起動できない。そのため、Antigravity の `/mkreq`・`/mkarch` は、重い側のクロスチェックが要るところで push の前に止まり、Claude Code に引き継ぐ。利用者は、同じ作業ツリーの同じブランチで、Claude Code の `/crosscheck` を走らせ、その後で Antigravity の同じコマンドを走らせ直す。軽い側のクロスチェック（`/mkplan`・`/runplan`）は、Antigravity でも Claude の利用枠で走る。利用枠が尽きていれば止まらず、「走らなかった」を記録して先へ進む（1.1・1.2 の点線）。

```mermaid
flowchart TD
    classDef human fill:#e8f5e8,stroke:#2e8b57,stroke-width:3px,color:#006400;
    classDef agent fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef external fill:#ffe8f5,stroke:#d946ef,stroke-width:1px,color:#701a75;
    classDef determ fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef neutral fill:#f2f2f2,stroke:#888888,stroke-width:1px,color:#333333;

    AG(("Antigravity で<br>/mkreq か /mkarch<br>を開始"))
    SELF["セルフレビューと japrose<br>（セッションのモデル、standard）"]
    CLI["ブランチ全体の<br>ローカルの CLI レビュー<br>（クロスチェックは起動しない）"]
    STOP("push の前に止まり、<br>引き継ぎの印をコミット")
    CC("利用者が Claude Code で<br>/crosscheck を走らせる")
    XC["重い側のクロスチェックの<br>部分レビュー"]
    FQ{"指摘を直したか"}
    FIXCLI["修正の<br>ローカルの CLI レビュー"]
    REC("記録のコミット（push しない）")
    AG2("利用者が Antigravity で<br>同じコマンドを走らせ直す")
    README{"英語版の README が<br>README.md とずれているか"}
    TR["README の同期の<br>翻訳のレビュー<br>（セッションのモデル）"]
    V{"チェックポイント:<br>クロスチェックが見ていない<br>コミットがあるか"}
    STOP2("再び止まる<br>（引き継ぎの印は重ねない）")
    GUARD2("文書のガード")
    UNREV2{"ローカルの CLI も<br>クロスチェック（重い側）も<br>見ていないコミットがあるか"}
    CLI4["そのコミットの<br>ローカルの CLI レビュー"]
    PPC{"push の直前:<br>クロスチェックが見ていない<br>コミットがあるか"}
    PR((("PR の作成")))

    AG --> SELF
    SELF --> CLI
    CLI --> STOP
    STOP --> CC
    CC --> XC
    XC --> FQ
    FQ -->|"はい"| FIXCLI
    FQ -->|"いいえ"| REC
    FIXCLI --> REC
    REC --> AG2
    AG2 --> README
    README -->|"はい"| TR
    README -->|"いいえ"| V
    TR --> V
    V -->|"ある（/crosscheck を<br>走らせていない）"| STOP2
    STOP2 --> CC
    V -->|"ない"| GUARD2
    GUARD2 -->|"落ちれば直して<br>やり直す"| GUARD2
    GUARD2 --> UNREV2
    UNREV2 -->|"ある"| CLI4
    UNREV2 -->|"ない"| PPC
    CLI4 --> PPC
    PPC -->|"ある"| STOP2
    PPC -->|"ない"| PR

    class AG,PR neutral
    class CC,AG2 human
    class SELF,XC,FQ,TR agent
    class CLI,FIXCLI,CLI4 external
    class STOP,REC,README,V,STOP2,GUARD2,UNREV2,PPC determ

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

-   **止まる場所:** 共通の引き渡しの初めのローカルの CLI レビューの後に加え、チェックポイントと push の直前の確かめでクロスチェックが見ていないコミットがあると分かったときにも止まる。ここでの「止まる」は例外ではなく、引き継ぎの手順の一部である。
-   **走らせ直したとき:** 決定を問い直さず、文書も書き直さない。初めのローカルの CLI レビューも走らせず、README の同期から先に進む。
-   **走らなかった記録:** `/crosscheck` が「走らなかった」記録を残したときも、判定はそれを記録として数えるので、走らせ直したコマンドは PR を開く。PR の説明に、走らなかったことと理由が載る。

## 2. コマンド別のレビューの一覧

コマンドのまとまりごとに、5 つの表でレビューを示す。1 行が 1 つのレビューである。表の下に、役割とハーネスと系統の対応表を置く。

### 2.1. 列の読み方

-   **タイミング:** レビューが走る時点と、その手順の正本へのリンク。
-   **実施者:** 誰がレビューするか。1 章の図の色の区分に、次のように当たる。表はレビューだけを挙げるので、ツール（判定のツールや `make` の検査）は実施者に出てこない。
    -   **人:** 開発者が PR を読んで判断する。表では、2.5 の表の人のレビューの行だけである。
    -   **エージェント:** サブエージェント（ハーネスのモデルで走る、レビュー用の下位のエージェント）、クロスチェックのワーカー、上位モデルのワーカー（`high` の役割に固定し、モデルを確かめて走らせるワーカー）。モデルは「系統」の列で引く。
    -   **外部のサービス:** CodeRabbit CLI、手動の PR レビュー（CodeRabbit か Sourcery AI）。
-   **系統:** レビューをするモデルの系統。系統がハーネスで変わる行は役割を書き、2.7 の対応表で系統を引く。役割は次のとおりである。
    -   **セッションのモデル:** コマンドを走らせているセッションのモデル。サブエージェントは、ふつうこのモデルを引き継ぐ。
    -   **`standard`・`high`:** `.claude/commands/_context.md` の「Harness model mapping」の役割。
    -   **重い側・軽い側:** クロスチェックの部分レビューの役割（`cross-check`・`cross-check-light`）。
-   **時点:** レビューが PR の作成の前に走るか、後に走るか。「PR 作成前」は、PR を開く前に走るレビューである。「PR 作成後」は、PR を作成した後に走るレビューである。手動の PR レビューと人のレビューのほか、`/runpr` の中で開発者の手元で走るもの（`/fixpr` の修正のローカルの CLI レビュー、エスカレーションの判定など）も含む。利用者が走らせる単独のコマンドは「走らせた時点による」。PR を開く前のレビューの偏りは、「PR 作成前」の行で見る。
-   **消費する利用枠:** そのレビューが消費する利用枠。
    -   **利用枠:** ハーネスの利用枠、CodeRabbit CLI の割り当て、CodeRabbit の PR レビューの割り当て、Sourcery AI の割り当て、なし（人）、なし（役割が走らない）のどれか。CodeRabbit CLI の割り当ては、PR レビューの割り当てとは別である。CodeRabbit の PR レビューの割り当ては、利用者の PR レビュー全体で共有する。
    -   **Antigravity のハーネスの利用枠:** Gemini の利用枠と Claude の利用枠が別である。Claude の利用枠は、軽い側のクロスチェックと、利用者が Claude のモデルを選んだセッションが消費する。行ごとの書き分けは、2.7 の対応表で系統を引いて読む（Gemini の系統の行は Gemini の利用枠、Anthropic の系統の行は Claude の利用枠）。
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
| テストのレビューの後（[local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)） | フェーズグループのコミット | CodeRabbit CLI | CodeRabbit の観点（`CLAUDE.md` を規則として渡す） | 毎フェーズグループ | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| ローカルの CLI レビューと並行（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | PR の全コミットのうち、4 つの基準に当たる箇所 | クロスチェックのワーカー | 信頼の境界、前の文書が決めていない点や離れた点、外部の振る舞いについての主張、人に問わずに決めたこと | PR の前の最後のフェーズグループで、クロスチェックが見ていないコミットがあるとき（実装の記録を書けないハーネスでは、チェックポイントの印の後のどのフェーズグループでも） | 軽い側 | PR 作成前 | ハーネスの利用枠（Antigravity では Claude の利用枠。OpenCode ではなし（役割が走らない）） |
| PR のチェックポイントで、グリーンゲートの前（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | クロスチェックが見ていないコミット | クロスチェックのワーカー（単独の部分レビュー） | 部分レビューと同じ | クロスチェックが見ていないコミットがあるとき | 軽い側 | PR 作成前 | ハーネスの利用枠（Antigravity では Claude の利用枠。OpenCode ではなし（役割が走らない）） |
| PR のチェックポイントで、グリーンゲートの前（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | 確かめていないマージコミット（手で解決した箇所と、`main` が持ち込んだ文書を参照する箇所） | 上位モデルのワーカー（merge check） | マージで入った食い違いや古い参照 | 記録は有効で、確かめていないマージコミットだけが残るとき | `high` | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode ではなし（役割が走らない）） |
| 見ていないコミットのクロスチェックが何かを直した後（[local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)） | 見ていないコミットのクロスチェックの修正 | CodeRabbit CLI | CodeRabbit の観点 | 単独の部分レビューか merge check が修正のコミットを作ったとき | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| グリーンゲートの後、上位モデルのレビューの前（[runplan.md](../../../.claude/commands/runplan.md)） | ブランチ全体 | CodeRabbit CLI | CodeRabbit の観点 | ブランチに、ローカルの CLI が見なかった範囲の記録（CLI の失敗のほか、2 回目の試行の後の修正の記録も含む）があるとき。今の `main` との分岐点から始まる、上位モデルのレビューを済ませた記録があれば走らない | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| PR を開く前（[high-review.md](../../../.claude/commands/_lib/high-review.md)） | PR の全コミット | 上位モデルのワーカー 2 体（並行）。確かめ直しも上位モデル | 正しさ（バグ、要件・設計・計画との食い違い）と、弱いモデルの失敗（字面の指示を満たして判断を落とすこと）。再利用・簡素化・効率は見ない | 実装モデル要件が `high`・`standard+high-review`・読めない値で、済ませた記録がなく、除外できるコミット（空のコミットと、計画書か `README.en.md` だけを変えるコミット）を除くコミットのうち、`high` の役割で実装した記録（自分のモデルを確かめられるハーネスのもの）の範囲に入らないものが 1 つでもあるとき。共通の引き渡しで、グリーンゲートを通す修正のコミットができたときと、見ていないコミットのクロスチェックを走らせたときは決め直す | `high` | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode では走らせられず、PR を開かずに止まる） |

### 2.4. 共通の引き渡し（`_lib/task-pr-handoff.md` の Part B）

| タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
|---|---|---|---|---|---|---|---|
| セルフレビューと `japrose` の修正をコミットした後（[task-pr-handoff.md](../../../.claude/commands/_lib/task-pr-handoff.md)） | ブランチ全体 | CodeRabbit CLI | CodeRabbit の観点 | 文書のコマンドだけ（`/runplan` はフェーズグループごとに済ませている）。引き継ぎの後に走らせ直したときは走らない | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| 上のローカルの CLI レビューと並行（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | ブランチのうち、4 つの基準に当たる箇所（文書のコマンドでは、前の文書・ADR・同じ PR のほかの文書との食い違い） | クロスチェックのワーカー | 4 つの基準 | 文書のコマンドだけで、クロスチェックが見ていないコミットがあるとき。`/mkreq`・`/mkarch` は重い側、`/mkplan` は軽い側 | 重い側か軽い側 | PR 作成前 | ハーネスの利用枠（重い側は Claude Code の利用枠で、Antigravity からは引き継ぐ。軽い側は Antigravity では Claude の利用枠。OpenCode ではどちらもなし（役割が走らない）） |
| チェックポイントと push の直前（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | クロスチェックが見ていないコミット | クロスチェックのワーカー（単独の部分レビュー） | 4 つの基準 | クロスチェックが見ていないコミットがあるとき | PR の種類の側（重い側か軽い側） | PR 作成前 | ハーネスの利用枠（重い側は Claude Code の利用枠で、Antigravity からは引き継ぐ。軽い側は Antigravity では Claude の利用枠。OpenCode ではなし（役割が走らない）） |
| チェックポイントと push の直前（[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)） | 確かめていないマージコミット | 上位モデルのワーカー（merge check） | マージで入った食い違いや古い参照 | 記録は有効で、確かめていないマージコミットだけが残るとき | `high` | PR 作成前 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode ではなし（役割が走らない）） |
| 見ていないコミットのクロスチェックが何かを直した後（[local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)） | 見ていないコミットのクロスチェックの修正 | CodeRabbit CLI | CodeRabbit の観点 | 見ていないコミットのクロスチェックが修正のコミットを作ったとき | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| 文書のガードかグリーンゲートの後、push の直前の確かめの前（[task-pr-handoff.md](../../../.claude/commands/_lib/task-pr-handoff.md)） | ローカルの CLI もクロスチェックも見ていないコミット（`/runpr` が承認などを書き込むだけの記帳のコミットを除く。クロスチェックは重い側の役割の記録だけを数える） | CodeRabbit CLI | CodeRabbit の観点 | 判定のツールが、見ていないコミットがあるとしたとき | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| `README.md` の同期で英語版を訳した後（[mktrans.md](../../../.claude/commands/mktrans.md)） | `README.en.md` の訳 | サブエージェント | 抜け、原文にない付け足し、誤訳、用語の不統一、読みやすさ | `README.md` が変わり、`README.en.md` がそれとずれているとき。共通の引き渡しのほか、`/runplan`・`/fixpr`・`/crosscheck` と、`/runpr`（単独の変更で PR を作る前、PR のブランチに `main` を取り込んだとき、通常の進め方へ戻したとき）も同じ下位の手順として走らせる | セッションのモデル | PR 作成前（PR を作成した後に走るとき、つまり `/fixpr`、PR のある `/runpr`、PR を作成した後の `/crosscheck` では PR 作成後） | ハーネスの利用枠（Antigravity では、セッションで選んだモデルの提供元の利用枠） |

### 2.5. `/runpr`（`/fixpr` を含む）

| タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
|---|---|---|---|---|---|---|---|
| 作成コマンドが開いた PR では `/runpr` を走らせる前、どの PR でもマージの質問（[runpr.md](../../../.claude/commands/runpr.md)） | PR 全体 | 人 | 中身の判断、文書の承認、マージの可否、手動の PR レビューを頼むか | 毎 PR | 人 | PR 作成後 | なし（人） |
| `/runpr` が PR を作る前（[runpr.md](../../../.claude/commands/runpr.md)） | ブランチ全体 | CodeRabbit CLI | CodeRabbit の観点 | PR のない単独の変更で、チェックアウトしているブランチのとき | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| 上のレビューの後、PR を作る前（[task-pr-handoff.md](../../../.claude/commands/_lib/task-pr-handoff.md)） | ローカルの CLI もクロスチェックも見ていないコミット（記帳のコミットを除く。クロスチェックは重い側の役割の記録だけを数える） | CodeRabbit CLI | CodeRabbit の観点 | 上と同じ単独の変更で、判定のツールが、見ていないコミットがあるとしたとき | CodeRabbit | PR 作成前 | CodeRabbit CLI の割り当て |
| `/fixpr` のラウンドが修正を push した後（[fixpr.md](../../../.claude/commands/fixpr.md)） | そのラウンドの修正のコミット | CodeRabbit CLI | CodeRabbit の観点 | ラウンドがコミットを作ったとき | CodeRabbit | PR 作成後 | CodeRabbit CLI の割り当て |
| 戻すコミットを作った後（[runpr.md](../../../.claude/commands/runpr.md)） | 戻すコミット | CodeRabbit CLI | CodeRabbit の観点 | 3 文書の PR を、後回しのスレッドの問いかマージの質問で通常の進め方へ戻したとき（途中で止まった戻しを、次の `/runpr` が仕上げるときも） | CodeRabbit | PR 作成後 | CodeRabbit CLI の割り当て |
| マージの質問の前（[pr-review-escalation.md](../../../.claude/commands/_lib/pr-review-escalation.md)） | 最後の手動の PR レビューから head まで（なければ `main` との分岐点から） | 上位モデルのワーカー | 5 つの基準（振る舞いや契約の変更、モジュールの境界、要件や設計の決定、信頼の境界・セキュリティ・永続性、新しい仕組み）。ワーカーは判断と当たった基準を返し、`/runpr` がそれと、ローカルの CLI かクロスチェックの部分レビュー（重い側の役割の記録だけ）がその範囲を見たかから、手動の PR レビューかマージかの勧めを決める | 未レビューの変更があり、待っている手動の PR レビューも、`/fixpr` にまだ渡していないスレッドもないとき | `high` | PR 作成後 | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode では走らせられず、PR レビューを勧める） |
| マージの質問で依頼を選んだ後（[runpr.md](../../../.claude/commands/runpr.md)、[ADR-0013](../adr/0013-review-setup.md)） | PR | 手動の PR レビュー（CodeRabbit か Sourcery AI） | 各サービスの観点 | 利用者がマージの質問で選んだとき（利用者が手で依頼を投稿したときも、`/runpr` はその完了を待つ） | CodeRabbit か Sourcery AI | PR 作成後 | CodeRabbit の PR レビューの割り当て（利用者の PR レビュー全体で共有）か、Sourcery AI の割り当て |

### 2.6. 単独のコマンド（`/crosscheck`・`/weakreview`）

| タイミング | 対象 | 実施者 | 観点 | 走る条件 | 系統 | 時点 | 消費する利用枠 |
|---|---|---|---|---|---|---|---|
| 利用者が走らせたとき（[crosscheck.md](../../../.claude/commands/crosscheck.md)） | 判定のツールが決める範囲のうち、4 つの基準に当たる箇所 | クロスチェックのワーカー | 4 つの基準 | 判定のツールがレビューを要るとしたとき（クロスチェックが見ていないコミットがあるとき）。主な使いどころは、引き継ぎで止まったブランチと、記録が「走らなかった」のブランチである | 引数のコマンドの側（重い側か軽い側） | 走らせた時点による | ハーネスの利用枠（重い側は Claude Code だけで走る。軽い側は Antigravity では Claude の利用枠。起動できないハーネスでは、記録を残さずに止まる） |
| `/crosscheck` の修正の後（[crosscheck.md](../../../.claude/commands/crosscheck.md)） | 部分レビューの修正 | CodeRabbit CLI | CodeRabbit の観点 | 部分レビューが修正のコミットを作ったとき | CodeRabbit | 走らせた時点による | CodeRabbit CLI の割り当て |
| 利用者が走らせたとき（[weakreview.md](../../../.claude/commands/weakreview.md)） | 指定の範囲（既定は今のブランチ） | 上位モデルのワーカー 2 体（並行） | 上位モデルのレビューと同じ（正しさと弱いモデルの失敗） | 利用者が走らせたとき（軽いモデルで実装した後、マージの前を想定する） | `high` | 走らせた時点による | ハーネスの利用枠（Antigravity では Gemini の利用枠。OpenCode では走らせられず、止まる） |

### 2.7. 役割とハーネスと系統の対応表

行は役割、列はハーネスである。セルには、系統とモデルの系列（「Anthropic（Opus）」のように、版を除いたモデルの名前）か、役割を起動できないときに起きることを書く。OpenCode は、このプロジェクトでは役割を起動せず、セッションもサブエージェントも 1 つのモデルで走るので、その系統と系列を書く。

| 役割 | Claude Code | Antigravity | OpenCode |
|---|---|---|---|
| セッションのモデル（セッション自身と、それを引き継ぐサブエージェント） | Anthropic。系列は「Command routing」がコマンドごとに定める（文書のコマンドと、実装モデル要件が `high` の `/runplan` は Opus、`standard+high-review` の `/runplan` は Sonnet） | セッションで選んだモデル（`/runplan` を走らせるセッションに勧めるのは、Gemini の Neon か Hydrogen） | DeepSeek（Flash） |
| `standard` | Anthropic（Sonnet） | Gemini（Neon。`japrose` と確かめ直しは、Gemini を起動できないときセッションのモデルで走る） | 役割では起動しない。サブエージェントは DeepSeek（Flash）で走る |
| `low` | Anthropic（Haiku） | Gemini（Hydrogen） | 役割では起動しない。サブエージェントは DeepSeek（Flash）で走る |
| `high` | Anthropic（Opus） | Gemini（Neon） | 起動できない。上位モデルのレビューは止まり、エスカレーションの判定は PR レビューを勧め、merge check は走らずに記録だけ残す |
| 重い側（`cross-check`） | Anthropic（Fable） | 起動できない。引き継ぎで Claude Code に渡す（単独の `/crosscheck` は記録を残さずに止まる） | 起動できない。走らずに記録だけ残す（単独の `/crosscheck` は記録を残さずに止まる） |
| 軽い側（`cross-check-light`） | Anthropic（Opus） | Anthropic（Opus） | 起動できない。走らずに記録だけ残す（単独の `/crosscheck` は記録を残さずに止まる） |

-   **同じ系統の中の違い:** Claude Code では、どの役割も Anthropic で、セッションのモデルと同じ系統である。補い合いは、系統の違いではなく系列の違い（Opus で書いたものを Fable が見る、など）による。系統の違いで補い合うのは、Antigravity（Gemini と Anthropic）と、外部のサービス（CodeRabbit、Sourcery AI）である。
-   **モデルの版と ID:** 各役割のモデルの版と ID は、[_context.md](../../../.claude/commands/_context.md) の「Harness model mapping」にある。どのコマンドを既定でどのハーネスとモデルで走らせるかは、同じファイルの「Command routing」にある。たとえば、`/runpr` と、実装モデル要件が `low` の `/runplan` は、既定で OpenCode に送る。OpenCode の `/runplan` が PR を開く前に止まったときに、PR を開くために引き継ぐ先も「Command routing」にある。
-   **ハーネスごとの起動の仕組み:** [harness.md](../../../.claude/commands/_lib/harness.md) と、各ハーネスのアダプタ（[harness-claude.md](../../../.claude/commands/_lib/harness-claude.md)・[harness-antigravity.md](../../../.claude/commands/_lib/harness-antigravity.md)）にある。OpenCode にはアダプタがなく、`harness.md` の OpenCode の決まりに従う。

## 3. レビューの種類ごとの役割分担

9 種類のレビューのそれぞれについて、受け持つもの、見ないもの、ほかのレビューとどう補い合うかを述べる。

### 3.1. セルフレビュー（単体のレビュー、パネルのレビュー）

-   **受け持つもの:** 作成コマンドが書いた文書（実装では、フェーズグループのコードとテスト）が、そのコマンドのチェックリストを満たすか。パネルのレビューは、2 人のレビュアーに受け持ちを分けて深く見る（設計書では設計者と SRE、計画書では実装と検証）。
-   **見ないもの:** 日本語の文章の質（`japrose`）。セッションと違う系統の目（ローカルの CLI レビュー）。
-   **補い合い:** 書いたセッションと同じ系統で走るので、同じ見落としをしやすい。CodeRabbit CLI は別の系統で、クロスチェックの部分レビューは別の役割と絞った範囲で、それを補う。Claude Code では、クロスチェックの部分レビューもセッションと同じ Anthropic の系統である。
-   **正本:** [review-subagent-pattern.md](../../../.claude/commands/_lib/review-subagent-pattern.md)、各コマンドの定義（[mkreq.md](../../../.claude/commands/mkreq.md)・[mkarch.md](../../../.claude/commands/mkarch.md)・[mkplan.md](../../../.claude/commands/mkplan.md)・[runplan.md](../../../.claude/commands/runplan.md)）、PR の境界のレビューの [pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md)、簡易な進め方の [simple-process.md](../../../.claude/commands/_lib/simple-process.md)。

### 3.2. `japrose`

-   **受け持つもの:** 日本語の文書の読みやすさ（直訳調、不自然な語、読みにくい一文、未定義語の先行使用、用語の不統一など。観点の一覧は正本にある）。
-   **見ないもの:** 技術的な中身、事実、数値、構成。これらは変えない。
-   **補い合い:** セルフレビューの Critical と Major の指摘を直した後に走るので、書き直される文章を磨くことがない。中身の正しさはセルフレビューが、文章の質は `japrose` が受け持つ。
-   **正本:** [japrose.md](../../../.claude/commands/japrose.md)。

### 3.3. ローカルの CLI レビュー

-   **受け持つもの:** コミット済みの変更を、Claude 以外のモデルの CLI（CodeRabbit CLI）で見ること。指摘はトリアージし、直すか、理由を添えて退けるか、後回しにする。
-   **見ないもの:** 手順が渡す前の文書やチェックリストに照らした判断。CodeRabbit は、規則として `CLAUDE.md` を受け取るだけである。
-   **補い合い:** セッションのモデルと違う系統で、セルフレビューやコードのレビューの見落としを補う。PR を作成した後の変更（`/fixpr` の修正など）は、自動の PR レビューがなく、手動の PR レビューも依頼されるまで見ないので、このレビューが見る。どのコミットを見たかは記録に残り、判定のツールが、まだ見ていないコミットのレビューとエスカレーションの判定に使う。
-   **正本:** [local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)、指摘の分類は [triage-pattern.md](../../../.claude/commands/_lib/triage-pattern.md)。

### 3.4. クロスチェックの部分レビュー（重い側、軽い側、merge check）

-   **受け持つもの:** PR の変更のうち、4 つの基準（信頼の境界、前の文書、外部の振る舞いについての主張、人に問わずに決めたこと）に当たる箇所だけ。PR の種類によって、重い側（要件・設計・3 文書の PR）か軽い側（計画書だけの PR と実装の PR）の役割で走る。merge check は、確かめていないマージコミットについて、手で解決した箇所と `main` が持ち込んだ文書を参照する箇所を、`high` の役割で見る。
-   **見ないもの:** 4 つの基準に当たらない箇所。範囲を絞ることで、費用を抑えて深く見る。
-   **補い合い:** ローカルの CLI レビューと並行して走り、指摘はそのトリアージに加わる。修正はローカルの CLI レビューが見るので、人のレビューは直った PR から始まる。全体を見るレビュー（セルフレビュー、ローカルの CLI レビュー）に対し、判断の誤りが重い箇所を別の役割で絞って見る。クロスチェックが見ていないコミットを残したまま PR を開かないように、チェックポイントと push の直前で記録を確かめる。走れないときは止めずに「走らなかった」と記録し、PR の説明に載せる（Antigravity の重い側だけは引き継ぐ）。この記録も有効な記録として数えるので、その範囲は見られないまま PR に入る。
-   **正本:** [cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)、単独で走らせる [crosscheck.md](../../../.claude/commands/crosscheck.md)。

### 3.5. 上位モデルのレビュー（`/weakreview` で単独に走らせる場合を含む）

-   **受け持つもの:** 2 つのレビューの組である。正しさのレビューは、バグと、要件・設計・計画との食い違いを見る。弱いモデルの失敗のレビューは、軽いモデルが `runplan.md` に従うときにしがちな、字面の指示を満たして判断を落とす失敗を見る。2 つは `high` の役割で並行して走り、確かめ直しも `high` の役割で走る。
-   **見ないもの:** 再利用、簡素化、効率（`/simplify` の範囲）。
-   **補い合い:** 実装モデル要件が `high`・`standard+high-review`・読めない値の PR で、PR を開く前に、PR の全コミットを `high` の役割で見る。`low` の PR と、値のない PR では走らない。除外できるコミットを除くすべてのコミットが、自分のモデルを確かめられるハーネス（Claude Code）で `high` の役割で実装したと記録されていれば、実装した時点で上位モデルが見ているので、走らせない。記録のないコミットが 1 つでもあれば、記録のあるコミットも含めて PR の全コミットを見る。Antigravity と OpenCode は実装の記録を書かないので、そこで実装したコミットがあればレビューが走る。`/weakreview` は、同じレビューを利用者が任意の範囲に走らせるものである。
-   **正本:** [high-review.md](../../../.claude/commands/_lib/high-review.md)、[weakreview.md](../../../.claude/commands/weakreview.md)。

### 3.6. エスカレーションの判定

-   **受け持つもの:** 最後の手動の PR レビューの後の変更が、ローカルのレビューで代えられない種類のもの（5 つの基準）かを判定し、マージの質問の勧め（PR レビューかマージか）を決めること。信頼の境界・セキュリティ・永続性に触れる変更は、PR レビューを勧める。それ以外の基準だけに当たる変更は、その範囲をローカルの CLI かクロスチェックの部分レビューが見たかで勧めが変わる。クロスチェックは、判定のツールが数える記録（`run` の記録と、理由が `no-target` の `not run` の記録）の範囲だけを見たとする。今の `/runpr` は PR の種類を渡さないので、重い側の役割の記録だけを数える。`/runpr` の記帳のコミットは問わない（記帳のコミットに数えるものは 4.2 節の「どのコミットをレビューが見たか」にある）。
-   **見ないもの:** 変更の中身の正しさ。判定は依頼を投稿せず、勧めを決めるだけである。
-   **補い合い:** 手動の PR レビューの割り当てを、ローカルのレビューで足りない変更に絞って使う。判定は、セッションのモデルではなく `high` の役割で走る。軽いセッションのモデルが「要らない」と答えて関門を弱めないためである。走れないときは、PR レビューを勧める側に倒す。
-   **正本:** [pr-review-escalation.md](../../../.claude/commands/_lib/pr-review-escalation.md)、勧めへの読み替えは [runpr.md](../../../.claude/commands/runpr.md)。

### 3.7. 手動の PR レビュー

-   **受け持つもの:** 作成した PR を、外部のレビューサービス（CodeRabbit か Sourcery AI）が GitHub の上でレビューすること。指摘はスレッドになり、`/fixpr` が片付ける。
-   **見ないもの:** 依頼より後の変更。自動の PR レビューは、どちらのサービスでも走らない。
-   **補い合い:** ローカルの CLI レビューとは別の割り当てで、PR 全体を見る。`/runpr` が依頼を投稿するのは、利用者がマージの質問で選んだときだけで、エスカレーションの判定がいつ勧めるかを決める。利用者が GitHub で手で投稿した依頼も、`/runpr` は完了を待つ。
-   **正本:** [runpr.md](../../../.claude/commands/runpr.md)、[ADR-0013](../adr/0013-review-setup.md)。依頼先の一覧は [_context.md](../../../.claude/commands/_context.md) の「PR reviewers」。

### 3.8. 人のレビュー

-   **受け持つもの:** PR の中身の判断と、マージの質問への答え。文書の PR では、文書を承認する。簡易な進め方では、3 文書を 1 回の答えで承認するか、通常の進め方へ戻す。作成コマンドが人に問わずに決めたことも、ここで確かめる。
-   **見ないもの:** 機械が確かめられる細部。ほかのレビューが、人のレビューの前に直しておく。
-   **補い合い:** すべての自動のレビューの後に、最後の判断として置かれる。手動の PR レビューを頼むかも、エスカレーションの判定の勧めを見て人が決める。
-   **正本:** [runpr.md](../../../.claude/commands/runpr.md)、承認の流れは [requirements_process.md](../conventions/requirements_process.md) の「Review Flow」と「Simple Process」。

### 3.9. README の同期の翻訳のレビュー

-   **受け持つもの:** `README.md` の変更を `README.en.md` に訳したとき、その訳の正確さ（抜け、原文にない付け足し、誤訳、用語の不統一）と読みやすさ。
-   **見ないもの:** `README.md` そのものの中身。`README.md` が変わらないときは走らない。
-   **補い合い:** 訳を作ったセッションの見落としを、別のサブエージェントが補う。同期の確かめ自体は、テスト（`TestReadmeSyncMarker`）が機械的に行う。
-   **正本:** [mktrans.md](../../../.claude/commands/mktrans.md)。

## 4. 記録と判定

各レビューは、コミットメッセージに記録行を残す。判定のツール `decide` は、ブランチの記録行を読み、レビューを走らせるか、記録が有効か、どのコミットをレビュー済みとみなすかを決める。記録行の文法は本書に書かない。各手順の記録行の節（[local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)・[cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)・[high-review.md](../../../.claude/commands/_lib/high-review.md) の「Record lines」）と [decide-tool.md](../../../.claude/commands/_lib/decide-tool.md) を参照する。

### 4.1. 記録行の種類

-   **ローカルの CLI レビュー:** 見た範囲、見なかった範囲（CLI の失敗のほか、2 回目の試行の後の修正）、退けた・後回しにした・判断のつかない指摘。見た範囲は、後のレビューの要否の判定に使う。後回しにした指摘と判断のつかない指摘は、PR の説明に載せる。退けた指摘はコミットメッセージにだけ残る。
-   **クロスチェックの部分レビュー:** 走ったか（走らなかったときは理由）、見た範囲、基準に当たる箇所と外した箇所の一覧、指摘。加えて、チェックポイントで記録を確かめたことを示す印と、Antigravity で引き継ぎのために止まったことを示す印がある。
-   **merge check:** 走ったか、確かめたマージコミット、見た箇所、指摘。
-   **上位モデルのレビュー:** レビューを済ませたことを示して再実行を省く記録と、人が退けた指摘を後のレビューに伝える記録の 2 種類がある。
-   **実装の記録:** フェーズグループの範囲と、それを実装したモデル。自分のモデルを確かめられるハーネス（Claude Code）だけが書く。

### 4.2. 判定のツール `decide` が決めること

-   **上位モデルのレビューを走らせるか:** 実装モデル要件と、実装の記録と、済ませた記録から決める。
-   **クロスチェックの記録が有効か:** 記録が有効か、確かめていないマージコミット（merge check が要るもの）があるかを、起動、チェックポイント、push の直前の 3 か所で判定する。`/crosscheck` は、見る範囲もこのツールで決める。
-   **どのコミットをレビューが見たか:** ローカルの CLI の見た範囲に加え、数えるクロスチェックの記録の範囲と `/runpr` の記帳のコミットを「見た」とする（`coverage`）。記帳のコミットに数えるのは、条件を満たすコミットだけである。計画書の PR の `PRE_MERGE` が §6 の `PR-N マージ済み` の印も付けるコミットは記帳のコミットに数えないので、ほかの記録がなければ、マージをやめた後の再実行でも見ていないコミットとして残る。この食い違いは [ADR-0013](../adr/0013-review-setup.md) の「食い違い」に記録してある。数える記録は PR の種類（重い側か軽い側か）で変わり、種類を渡さない今の呼び出しでは、重い側の役割の記録だけを数える。PR を開く前のまだレビューされていないコミットのレビューと、エスカレーションの判定の後の勧めが使う。PR の説明の未レビューの一覧は、ローカルの CLI の見た範囲だけを数える（`unreviewed`）。規則の正本は `internal/decide/review_records.go` の冒頭の注釈である。
-   **ワーカーの前後で状態が変わったかを比べるハッシュ:** モデルを固定したワーカー（クロスチェックの部分レビュー、merge check、上位モデルのレビュー、エスカレーション）と、Antigravity で役割のモデルを使うサブエージェントの前後で、この worktree の git の状態をとってハッシュにする（`worktree-state`）。比べるのは手順で、ツールは比べない。1 回のレビューの実行のどの呼び出しも、ワーカーの起動の前に解決した同じ `origin/main` のコミットからビルドする。

### 4.3. 判定のツールの走らせ方

手順は、判定のたびに、`origin/main` の起動スクリプトで、同じ `origin/main` のコミットから `decide` をビルドして走らせる。作業ツリーの `decide` は使わない。そのため、レビューされるブランチの変更が判定を変えることはない。判定を決める規則をエージェントの読み取りに任せず、テストのある Go のツールに置く方針は [ADR-0014](../adr/0014-deterministic-checks-in-go.md) にある。

## 5. 正本への参照

### 5.1. 手順の正本

| 正本 | 何の正本か |
|---|---|
| [mkreq.md](../../../.claude/commands/mkreq.md)・[mkarch.md](../../../.claude/commands/mkarch.md)・[mkplan.md](../../../.claude/commands/mkplan.md) | 文書のコマンドのセルフレビュー |
| [pr-boundaries.md](../../../.claude/commands/_lib/pr-boundaries.md) | PR の境界のレビュー |
| [simple-process.md](../../../.claude/commands/_lib/simple-process.md) | 簡易な進め方の 3 文書のレビュー |
| [runplan.md](../../../.claude/commands/runplan.md) | フェーズグループごとのレビュー、PR の前の手順 |
| [task-pr-handoff.md](../../../.claude/commands/_lib/task-pr-handoff.md) | 共通の引き渡し（Part B） |
| [runpr.md](../../../.claude/commands/runpr.md)・[fixpr.md](../../../.claude/commands/fixpr.md) | PR を作成してからマージするまでのレビュー |
| [review-subagent-pattern.md](../../../.claude/commands/_lib/review-subagent-pattern.md) | サブエージェントのレビューの共通の手順（単体、パネル、確かめ直し） |
| [japrose.md](../../../.claude/commands/japrose.md) | 日本語の文章の質のレビュー |
| [local-cli-review.md](../../../.claude/commands/_lib/local-cli-review.md)・[triage-pattern.md](../../../.claude/commands/_lib/triage-pattern.md) | ローカルの CLI レビューと指摘のトリアージ |
| [cross-check-review.md](../../../.claude/commands/_lib/cross-check-review.md)・[crosscheck.md](../../../.claude/commands/crosscheck.md) | クロスチェックの部分レビュー、merge check、引き継ぎ |
| [high-review.md](../../../.claude/commands/_lib/high-review.md)・[weakreview.md](../../../.claude/commands/weakreview.md) | 上位モデルのレビュー |
| [pr-review-escalation.md](../../../.claude/commands/_lib/pr-review-escalation.md) | エスカレーションの判定 |
| [mktrans.md](../../../.claude/commands/mktrans.md) | README の同期の翻訳のレビュー |
| [decide-tool.md](../../../.claude/commands/_lib/decide-tool.md) | 判定のツール `decide` の呼び出し |
| [_context.md](../../../.claude/commands/_context.md) | 役割とモデルの対応（「Harness model mapping」）、コマンドの送り先（「Command routing」）、PR レビューの依頼先（「PR reviewers」） |
| [harness.md](../../../.claude/commands/_lib/harness.md) | ハーネスの見分け方と、OpenCode での扱い |

### 5.2. 関係する ADR と承認の流れ

| 正本 | 何の正本か |
|---|---|
| [ADR-0013](../adr/0013-review-setup.md) | PR レビュー（CodeRabbit と Sourcery AI の手動の併用）とローカルの CLI レビューの体制、本書の保守の決まり |
| [ADR-0014](../adr/0014-deterministic-checks-in-go.md) | 決定的な判定をテストのある Go の開発ツールに置く方針（判定のツール `decide` など） |
| [ADR-0015](../adr/0015-untrusted-review-threads.md) | レビューのスレッドと Bot への依頼を信頼しない扱い |
| [ADR-0042](../adr/0042-implementation-model-tiers.md) | 実装モデル要件と、上位モデルのレビューを走らせる条件 |
| [ADR-0047](../adr/0047-runpr-merge-question.md) | `/runpr` のマージの質問の形 |
| [ADR-0050](../adr/0050-fable-partial-review.md) | クロスチェックの部分レビューと、Antigravity の重い側の引き継ぎ |
| [ADR-0055](../adr/0055-harness-independent-commands.md) | 手順の正本をハーネスから切り離し、ハーネスごとの差をアダプタに置く方針 |
| [requirements_process.md](../conventions/requirements_process.md) の「Review Flow」と「Simple Process」 | 文書の承認の流れ（通常の進め方と簡易な進め方） |
