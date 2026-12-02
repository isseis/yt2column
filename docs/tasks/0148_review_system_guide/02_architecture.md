# アーキテクチャ設計書：開発フロー全体のレビューのタイミングと役割を解説する開発者向けのガイドを作る

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-02 |
| Review date | 2026-12-02 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **正本は動かさない:** 手順の正本は `.claude/commands/` の各コマンドの定義と `_lib/` の共通の手順、役割とモデルの対応の正本は `.claude/commands/_context.md` の「Harness model mapping」、決定の理由の正本は各 ADR である。ガイドはそれらを解説し、リンクするだけで、どれも変えない（`01_requirements.md` の F-006）。
-   **全体像の粒度で書く:** ガイドが持つ事実の粒度は、保守の決まりの「全体像の水準の事実」（`01_requirements.md` の「要件定義の際に決めたこと」が定義する）と同じにする。一覧はそこだけに置き、ここには写さない。そのため、手順の細部を変える PR はガイドを直さずに済み、全体像の水準の事実を変える PR だけがガイドを直す。
-   **モデルは役割で書く:** 具体的なモデルの名前と ID は書かない。系統（Anthropic、Gemini など）は、役割とハーネスの組から引く 1 つの対応表に集める（`01_requirements.md` の AC-10・AC-12）。
-   **既存の検査に任せる:** ガイドの相対リンクは、既存の `TestInstructionDocPaths`（`internal/devguard/docpaths_test.go:38`（`83312137` 時点））が確かめる。新しいガードテストは足さない（`01_requirements.md` の「要件定義の際に決めたこと」）。

### 1.2. 設計の際に決めたこと（2026-12-02）

設計の段階で人に確かめた分岐はない。ファイル名、系統の書き方（役割と 1 つの対応表）、フロー図を 4 枚に分けることは、ガイドの読み手に見える中身なので、`01_requirements.md` の「要件定義の際に決めたこと」に記録した。この設計書は、それを前提に、各図・各表が示すものを定める（3 章）。

### 1.3. 概念モデル

ガイドと、それが解説してリンクする文書の関係を示す。矢印 A → B は、A が B へリンクするか、B の中身を定めることを表し、ラベルがその中身を示す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    GUIDE[("docs/dev/guides/review_system.md<br>(新しいガイド)")]
    CMDS[(".claude/commands/<br>(手順の正本)")]
    CTX[(".claude/commands/_context.md<br>(役割とモデルの対応)")]
    ADRS[("ADR-0014・ADR-0042 ほか<br>(決定の理由)")]
    RP[("requirements_process.md<br>(承認の流れ)")]
    CLAUDE[("CLAUDE.md<br>(Quick Links)")]
    ADR13[("ADR-0013<br>(保守の決まり)")]

    GUIDE -->|"解説してリンク"| CMDS
    GUIDE -->|"系統の対応表がリンク"| CTX
    GUIDE -->|"リンク"| ADRS
    GUIDE -->|"リンク"| RP
    CLAUDE -->|"入口と保守の決まり"| GUIDE
    GUIDE -->|"リンク"| ADR13
    ADR13 -->|"保守の決まりの決定"| GUIDE

    class CMDS,CTX,ADRS,RP data
    class GUIDE,CLAUDE,ADR13 enhanced

    subgraph Legend["Legend"]
        L1[("変えない文書")]
        L2[("足すか変える文書")]
    end
    class L1 data
    class L2 enhanced
```

## 2. システム構成 (System Structure)

### 2.1. 変更するファイル

| ファイル | PR | 変更 | 対応する要件 |
|---|---|---|---|
| `docs/tasks/0148_review_system_guide/` の 3 文書 | 本 PR | 作る | - |
| `docs/dev/adr/0013-review-setup.md` | 本 PR | 決定 2（保守の決まり）、論点 2、採らなかった案、結果、経緯を足す。ガイドがまだないことの食い違いの記述を置く | F-007（AC-24） |
| `docs/dev/guides/review_system.md` | 実装の PR | 作る | F-001〜F-007 |
| `CLAUDE.md` | 実装の PR | Quick Links の「Development Guides」に 1 行を足す | F-007（AC-21〜AC-23） |
| `docs/dev/adr/0013-review-setup.md` | 実装の PR | 食い違いの記述を消し、ガイドの名前をリンクにする | F-007（AC-24） |

コマンドの定義、`_lib/` の手順、`_context.md`、Go のコードとテストは変えない。

### 2.2. 実装の PR の前後で、ガイドへのリンクを置く順

ガイドへの相対リンクと、コードスパンに書いた `docs/dev/` の下のパスは、`TestInstructionDocPaths` がファイルの実在を確かめる（`internal/devguard/docpaths_test.go:38-60`）。対象は `CLAUDE.md` と `docs/dev/` の下の文書（同 `:65-89`）である。本 PR ではガイドがまだないので、ADR-0013 は、ガイドを `docs/dev/guides/` の下の名前（`review_system.md`）として書き、リンクにしない。実装の PR が、ガイドと同時に、`CLAUDE.md` の行と ADR-0013 のリンクを足す。

## 3. コンポーネント設計 (Component Design)

### 3.1. データ構造・インターフェース

N/A（文書だけの変更で、型もインターフェースもないため）。

### 3.2. ガイドの章立て

章立ては、issue #1099 の「盛り込みたい内容」の順に合わせる。

| 章 | 中身 | 対応する要件 |
|---|---|---|
| 冒頭（章の前） | 範囲（今の体制の解説だけで、再設計の案を含まない）、正本との関係（食い違えば正本に従う）、扱わないもの（試行中の手順、機械的な検査）、保守の決まり | F-001（AC-02〜AC-04）、F-007（AC-22） |
| 1. 全体像 | 4 枚のフロー図（3.3）と、各図の短い説明 | F-002 |
| 2. コマンド別のレビューの一覧 | まとまりごとの 5 つの表（3.4）と、役割とハーネスと系統の対応表（3.5） | F-003 |
| 3. レビューの種類ごとの役割分担 | 9 種類のレビューのそれぞれの、受け持つもの、見ないもの、ほかのレビューとの補い合い（3.6） | F-004 |
| 4. 記録と判定 | 記録行の種類と、判定のツール `decide` の役割（3.7） | F-005 |
| 5. 正本への参照 | 手順の正本と ADR の一覧（3.8） | F-006 |

### 3.3. 4 枚のフロー図

各図は `flowchart TD` で描き、`docs/dev/conventions/mermaid_reference.md` に従う。共通の形は次のとおりである。

-   **ノード:** レビューは `process` のクラスの四角のノード、条件は菱形のノード、コマンドの開始と PR の作成・マージは角の丸いノードにする。
-   **並行して走るもの:** 1 つのノードから 2 本の辺で分け、合流するノードで受ける。辺のラベルに「並行」と書く。
-   **条件によって走るもの:** 条件の菱形から、走るときと走らないときの 2 本の辺を引く。条件の中身は短く書き、細部はコマンド別の表（3.4）の「走る条件」の列に任せる。
-   **凡例:** 各図に `Legend` の subgraph を置く。

各図が示すものは次のとおりである。

1.  **文書の PR:** 次の順に示す。
    1.  作成コマンドのセルフレビュー。`/mkreq` は単体、`/mkarch` はパネル、`/mkplan` は既定が単体で条件によってパネルである。`/mkplan` は、計画のフェーズが 2 つ以上のときだけ、さらに PR の境界のレビューを行い、`/mkplan2` は PR の境界のレビューだけを行う。簡易な進め方では 3 文書をまとめてレビューする。危険が高いとき（`/mkplan` がパネルで見る計画か、除外の判断を人が上書きしたとき）は、各文書をそれぞれのコマンドのレビューに切り替える。`/mkarch` の部分はパネル、`/mkplan` の部分は条件によってパネルで、PR の印のある計画には PR の境界のレビューも走る。この切り替えは同じ図の分岐で示す。
    2.  `japrose`。
    3.  共通の引き渡し（Part B）。ブランチ全体のローカルの CLI レビューとクロスチェックの部分レビューを並行させる。次に、チェックポイントで記録を確かめ、文書のガード、まだレビューされていないコミットのローカルの CLI レビュー、push の直前の記録の確かめの順に進む。チェックポイントと push の直前の確かめは、どちらも、記録がなければ単独の部分レビューを、確かめていないマージコミットがあれば merge check を見ていないコミットのクロスチェックとして走らせ、その修正をローカルの CLI レビューが見る。`README.md` が変わったときは、README の同期の翻訳のレビューも走る。
    4.  PR の作成。
2.  **実装の PR（`/runplan`）:** 次の順に示す。
    1.  フェーズグループごとのコードのレビュー、テストのレビュー、ローカルの CLI レビュー。PR の前の最後のフェーズグループでは、ローカルの CLI レビューと軽い側のクロスチェックの部分レビューが並行する。実装の記録を書けないハーネス（Antigravity・OpenCode）では、チェックポイントの印の後に選んだどのフェーズグループも最後のフェーズグループとして扱う（`.claude/commands/runplan.md:66`）。
    2.  チェックポイント。クロスチェックの記録がなければ単独の部分レビューを、マージコミットがあれば merge check を走らせ、その修正をローカルの CLI レビューが見る。チェックポイントは、merge check の修正が次の上位モデルのレビューの範囲に入るように、グリーンゲートより前に置かれている。
    3.  グリーンゲート。
    4.  PR の前の手順。ブランチ全体のローカルの CLI レビュー（条件付き）、上位モデルのレビュー（条件付き）の順である。
    5.  共通の引き渡しへの合流。ブランチ全体のローカルの CLI レビューと、それと並行して走るクロスチェックは `/runplan` では走らない。通るのは、README の同期の翻訳のレビュー（`README.md` が変わったとき）、まだレビューされていないコミットのローカルの CLI レビュー、push の直前の記録の確かめ（見ていないコミットのクロスチェックを含む）である。グリーンゲートを通すための修正のコミットができたときと、push の直前の確かめが見ていないコミットのクロスチェックを走らせたときは、上位モデルのレビューを走らせるかを決め直し、要れば走らせ直す（`.claude/commands/runplan.md:118-131`）。
3.  **PR 作成からマージまで（`/runpr`・`/fixpr`）:** 人のレビュー、`/fixpr` の各ラウンドのローカルの CLI レビュー、エスカレーションの判定、マージの質問、利用者が選んだときだけの手動の PR レビュー（CodeRabbit か Sourcery AI）、マージ。PR のない単独の変更では、`/runpr` が PR を作る前に、ブランチ全体のローカルの CLI レビューと、まだレビューされていないコミットのローカルの CLI レビューを走らせる。簡易な進め方から通常の進め方へ戻すときは、戻すコミットをローカルの CLI レビューが見る。これらを分岐で示す。次の 2 つは、前の段階へ戻る辺で示す。
    -   手動の PR レビューが終わると、残ったスレッドを `/fixpr` が片付け、エスカレーションの判定と CI を経て、マージの質問へ戻る。手で投稿した依頼も待つ。
    -   通常の進め方へ戻したときは、戻すコミットのローカルの CLI レビューの後、スレッドの片付けとマージの質問へ戻る。
4.  **Antigravity での引き継ぎ:** Antigravity の `/mkreq`・`/mkarch` が重い側に達して push の前に止まること、利用者が Claude Code で `/crosscheck` を走らせること、Antigravity で同じコマンドを走らせ直して PR を開くこと。

### 3.4. コマンド別の表

表は、コマンドのまとまりごとに 5 つに分ける。どの表も、AC-09 の 7 つの列（タイミング、対象、実施者、観点、走る条件、系統、消費する利用枠）を持ち、1 行が 1 つのレビューである。

| 表 | 行にするレビュー | 主な正本 |
|---|---|---|
| 文書のコマンド（`/mkreq`・`/mkarch`・`/mkplan`・`/mkplan2`、簡易な進め方） | セルフレビュー（単体・パネル、セルフレビューの確かめ直し）、PR の境界のレビュー、簡易な進め方の 3 文書のレビューと危険が高いときの文書ごとのレビュー、`japrose` | 各コマンドの定義、`_lib/review-subagent-pattern.md`、`_lib/simple-process.md`、`japrose.md` |
| `/runplan` | コードのレビュー、テストのレビュー、ローカルの CLI レビュー、軽い側のクロスチェックの部分レビュー、チェックポイントの単独の部分レビューと merge check とその修正を見るローカルの CLI レビュー、PR の前のブランチ全体のローカルの CLI レビュー（条件付き）、上位モデルのレビュー（共通の引き渡しの中で走らせ直す場合を含む） | `runplan.md`、`_lib/local-cli-review.md`、`_lib/cross-check-review.md`、`_lib/high-review.md` |
| 共通の引き渡し（Part B） | ブランチ全体のローカルの CLI レビューと、それと並行するクロスチェックの部分レビュー（重い側か軽い側。どちらも文書のコマンドだけ）、チェックポイントと push の直前の記録の確かめが走らせる見ていないコミットのクロスチェック（単独の部分レビューか merge check）とその修正を見るローカルの CLI レビュー、まだレビューされていないコミットのローカルの CLI レビュー、`README.md` が変わったときの README の同期の翻訳のレビュー | `_lib/task-pr-handoff.md`、`_lib/cross-check-review.md` |
| `/runpr`（`/fixpr` を含む） | `/fixpr` の各ラウンドのローカルの CLI レビュー、単独の変更の PR を作る前のブランチ全体のローカルの CLI レビューと、まだレビューされていないコミットのローカルの CLI レビュー、通常の進め方へ戻すときのローカルの CLI レビュー、エスカレーションの判定、手動の PR レビュー、人のレビュー | `runpr.md`、`fixpr.md`、`_lib/pr-review-escalation.md` |
| 単独のコマンド | `/crosscheck`（引数のコマンドが示す側のクロスチェックの部分レビューと、その修正を見るローカルの CLI レビュー。重い側を起動できるのは Claude Code だけ）、`/weakreview`（上位モデルのレビュー） | `crosscheck.md`、`weakreview.md` |

表に共通の扱いは次のとおりである。

-   **README の同期の翻訳のレビュー:** `README.md` が変わったときだけ走る共通の下位の手順である（`.claude/commands/mktrans.md`）。行は共通の引き渡しの表に 1 つだけ置き、走らせるほかのコマンド（`/runplan`・`/runpr`・`/fixpr`・`/crosscheck`）を走る条件の列に挙げる。
-   **確かめ直し:** 指摘を直した後の確かめ直しのレビュー（`.claude/commands/_lib/review-subagent-pattern.md`）は、セルフレビュー・コードのレビュー・テストのレビューのそれぞれの行の中で述べる。上位モデルのレビューの確かめ直しは `high` の役割で走る（`.claude/commands/_lib/high-review.md`）。

列の書き方は次のとおりである。

-   **走る条件:** 条件は、全体像の水準で 1 行に書く（例: 「実装モデル要件が `high`・`standard+high-review`・読めない値で、上位モデルで実装した記録のないコミットがあるとき」）。条件の判定の手順は、正本へのリンクに任せる。
-   **系統:** `01_requirements.md` の「要件定義の際に決めたこと」のとおり、役割か系統を書く。CodeRabbit CLI と CodeRabbit の PR レビューの系統は「CodeRabbit」、Sourcery AI の PR レビューは「Sourcery AI」、人のレビューは「人」と書く。
-   **消費する利用枠:** 「ローカル」か「PR 作成後」と、消費する利用枠（ハーネスの利用枠、CodeRabbit CLI の割り当て、CodeRabbit の PR レビューの割り当て（利用者の PR レビュー全体で共有）、Sourcery AI の割り当て、なし（人）、なし（役割が走らない））を書く。Antigravity のハーネスの利用枠は、Gemini の利用枠と Claude の利用枠を分けて書く。Claude の利用枠は、軽い側のクロスチェックと、利用者が Claude のモデルを選んだセッションが消費する（[ADR-0050](../../dev/adr/0050-fable-partial-review.md) の結果）。起動できない役割の行は、実際に走らせるハーネスの利用枠を書き（引き継いだ重い側は Claude Code の利用枠）、走らないときは「なし（役割が走らない）」と書く。

### 3.5. 役割とハーネスと系統の対応表

行を役割、列をハーネス（Claude Code・Antigravity・OpenCode）とし、セルに系統か、起動できないときに起きることを書く。行と、`origin/main`（`83312137`）の今の中身は次のとおりである。実装では、実装の時点の `origin/main` で確かめ直す。

| 役割 | Claude Code | Antigravity | OpenCode |
|---|---|---|---|
| セッションのモデル（セッション自身と `subagent-inherit`） | Anthropic | セッションで選んだモデルの系統（`/runplan` を走らせるセッションに勧めるのは Gemini） | セッション自身は「Command routing」が定めるモデル（今は DeepSeek）。`subagent-inherit` は OpenCode の既定のサブエージェントの仕組み（モデルは OpenCode の設定による） |
| `standard`・`low`（`subagent-role`） | Anthropic | Gemini（`japrose` と確かめ直しは、Gemini を起動できないときセッションのモデルで走る） | OpenCode の既定のサブエージェントの仕組み（モデルは OpenCode の設定による） |
| `high`（`pinned-worker`） | Anthropic | Gemini | 起動できない。上位モデルのレビューは止まり、エスカレーションの判定は PR レビューを勧め、merge check は走らずに記録だけ残す |
| 重い側（`cross-check`） | Anthropic | 起動できない。引き継ぎで Claude Code に渡す（単独の `/crosscheck` は記録を残さずに止まる） | 起動できない。走らずに記録だけ残す（単独の `/crosscheck` は記録を残さずに止まる） |
| 軽い側（`cross-check-light`） | Anthropic | Anthropic | 起動できない。走らずに記録だけ残す（単独の `/crosscheck` は記録を残さずに止まる） |

-   **出典:** Claude Code と Antigravity の役割は `.claude/commands/_context.md:209-221`。Antigravity の `subagent-inherit` は `.claude/commands/_lib/harness-antigravity.md:99-102`、`subagent-role` は同 `:121-127`、Gemini を起動できないときの扱いは同 `:149-155`。単独の `/crosscheck` が起動できない役割で止まることは `.claude/commands/crosscheck.md:74-79`。OpenCode の扱いは `.claude/commands/_lib/harness.md:89-105`。OpenCode で走るコマンドとそのモデルは `.claude/commands/_context.md:177`・`:179`、OpenCode の `low` の行は同 `:221`。
-   **Antigravity のセッションのモデル:** 「Command routing」には Antigravity の行がない（`.claude/commands/_context.md:125-127`）ので、ガイドは系統を決めつけず、セッションで選んだモデルの系統と書く。ただし、`/runplan` を走らせるセッションには、`/runplan` 自身と、次に `/runplan` を示す `/runpr` が、Antigravity の行の Gemini のモデルを勧める（同 `:127-130`）ので、そのことを添える。
-   **OpenCode のサブエージェント:** 手順は「OpenCode の既定のサブエージェントの仕組み」と書くだけで、そのモデルを定めない（`.claude/commands/_lib/harness.md:89-105`）。ガイドも系統を決めつけない。
-   **ガイドの表には書かないもの:** 具体的なモデルの名前と ID。表の下で「Harness model mapping」と「Command routing」へリンクする。

### 3.6. レビューの種類ごとの役割分担

9 種類のレビュー（`01_requirements.md` の AC-14）のそれぞれに節を置き、次の 3 つを書く。

-   **受け持つもの:** そのレビューだけが見る観点。
-   **見ないもの:** ほかのレビューに任せている観点。たとえば、上位モデルのレビューは再利用・簡素化・効率の観点を見ない（`.claude/commands/_lib/high-review.md:20-21`）。クロスチェックの部分レビューは、4 つの基準に当たらない箇所を見ない（`.claude/commands/_lib/cross-check-review.md:655-656`）。
-   **補い合い:** 系統の違い（Anthropic のセルフレビューと CodeRabbit CLI など）、範囲の違い（全体を見るレビューと絞って見るレビュー）、時点の違い（PR を開く前と後）で、どのレビューがどのレビューの見落としを補うか。

### 3.7. 記録と判定

-   **記録行の種類:** ローカルの CLI レビュー（見た範囲、指摘、走らなかったこと）、クロスチェックの部分レビュー（走ったか、範囲、指摘、チェックポイントの印、引き継ぎの印）、merge check、上位モデルのレビュー、実装の記録（どの役割のモデルで実装したか）を、それぞれ何のために残すかの水準で書く。
-   **判定のツール `decide`:** 記録行を読み、次のことを決めると書く。
    -   上位モデルのレビューを走らせるか。
    -   クロスチェックの記録が有効か、確かめていないマージコミット（merge check が要るもの）があるか。起動、チェックポイント、push の直前の 3 か所で判定する。`/crosscheck` は、見る範囲もこのツールで決める。
    -   どのコミットをローカルの CLI レビューが見たか。PR を開く前のまだレビューされていないコミットのレビュー、エスカレーションの判定、PR の説明の未レビューの一覧が使う。
-   **上位モデルのレビューの記録:** 走ったことを示して再実行を省く記録と、人が退けた指摘を後のレビューに伝える記録の 2 種類があることを書く。
-   **判定のツールの走らせ方:** `origin/main` の起動スクリプトからビルドして走らせ、ブランチの変更で判定が変わらないことも書く（`.claude/commands/_lib/decide-tool.md`）。
-   **書かないもの:** 記録行の文法。各手順の「Record lines」の節と `decide-tool.md` へリンクする。

### 3.8. 正本への参照

5 章に、手順の正本（コマンドの定義と `_lib/` の手順）と、`01_requirements.md` の AC-18 の 7 つの ADR、`requirements_process.md` の「Review Flow」と「Simple Process」を、それぞれが何の正本かとともに一覧にする。1〜4 章の各節も、その節の中身の正本へリンクする。

### 3.9. CLAUDE.md の行と ADR-0013

-   **`CLAUDE.md`:** Quick Links の「Development Guides」の末尾（`Developer Tools` の行の後）に、18〜27 行目と同じ形（`- [<名前>](<パス>) - <説明>`）の 1 行を足す。説明は英語で書く（`CLAUDE.md` は原則 (b) の文書）。説明は次の 2 つを述べる。1 つは、ガイドが解説するもの（どの段階で何のレビューが走り、それぞれが何を受け持ち、どの系統で、どの利用枠を消費するか）である。もう 1 つは、ガイドの冒頭が定める全体像の水準の事実（英語では "overview-level facts"）を変える PR は同じ PR でガイドを直す、という決まりである。事実の一覧は写さない。

-   **ADR-0013:** 本 PR で、論点 2、決定 2、採らなかった案（決定 2）、結果の「レビュー体制のガイドの保守」、経緯の 1 行を足した。決定 2 は、ガイドがまだないことの食い違いの記述を持つ。実装の PR は、その記述を消し、決定 2 のガイドの名前をガイドへの相対リンクにする。

## 4. エラーハンドリング設計 (Error Handling Design)

N/A（文書だけの変更で、実行するものがないため）。

## 5. セキュリティ考慮事項 (Security Considerations)

N/A（`docs/dev/security.md` を当てはめる条件のどれにも当たらないため。`01_requirements.md` の 4.2）。

## 6. 処理フロー詳細 (Processing Flow Details)

N/A（処理の流れを持たないため。ガイドが示す流れは 3.3 にある）。

## 7. テスト戦略 (Test Strategy)

-   **リンクの実在:** 既存の `TestInstructionDocPaths` が、ガイドの相対リンクと、`CLAUDE.md` のガイドへのリンクの実在を確かめる。`make doc-guard` で走らせる。
-   **中身の正しさ:** 表、対応表、図、役割分担が実装の時点の `origin/main` の手順と食い違わないことは、PR のレビューで読んで確かめる（`manual`）。
-   **差分の範囲:** 実装の PR の `CLAUDE.md` と ADR-0013 の差分が要件の範囲に収まることは、差分を記録して読むことで確かめる（`diff` の記録した差分の読み取り）。
-   **新しいテスト:** 足さない（1.1 の「既存の検査に任せる」）。

## 8. 実装の優先順位 (Implementation Priorities)

1 つのフェーズで、1 つの PR にする。ガイドを書き、`CLAUDE.md` の行と ADR-0013 のリンクを同じ PR で足す。ガイドより先にリンクを足すと、`TestInstructionDocPaths` が落ちるためである（2.2）。

## 9. 将来の拡張性 (Future Extensibility)

-   #1104 の再編の各段階が体制を変えるたびに、保守の決まりにより、同じ PR でガイドを直す。
-   #1106 は、コマンド別の表の系統と消費する利用枠の列を、偏りを見る材料に使う。
-   PR 作成後の Gemini のレビューが手順として決まったら、そのとき体制に加え、ガイドにも載せる。

## 変更履歴

- 2026-12-02 承認（isseis、#1275）
