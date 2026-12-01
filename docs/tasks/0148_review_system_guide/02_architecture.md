# アーキテクチャ設計書：開発フロー全体のレビューのタイミングと役割を解説する開発者向けのガイドを作る

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-02 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **正本は動かさない:** 手順の正本は `.claude/commands/` の各コマンドの定義と `_lib/` の共通の手順、役割とモデルの対応の正本は `.claude/commands/_context.md` の「Harness model mapping」、決定の理由の正本は各 ADR である。ガイドはそれらを解説し、リンクするだけで、どれも変えない（`01_requirements.md` の F-006）。
-   **全体像の粒度で書く:** ガイドが持つのは、レビューが走る段階・順序・条件、実施者と役割、系統、割り当てである。この粒度は、保守の決まりの「全体像の水準の事実」（`01_requirements.md` の「要件定義の際に決めたこと」）と同じにする。そのため、手順の細部を変える PR はガイドを直さずに済み、全体像の水準の事実を変える PR だけがガイドを直す。
-   **モデルは役割で書く:** 具体的なモデルの名前と ID は書かない。系統（Anthropic、Gemini など）は、役割とハーネスの組から引く 1 つの対応表に集める（`01_requirements.md` の AC-10・AC-12）。
-   **既存の検査に任せる:** ガイドの相対リンクは、既存の `TestInstructionDocPaths`（`cmd/yt2column/docpaths_test.go:157`）が確かめる。新しいガードテストは足さない（`01_requirements.md` の「要件定義の際に決めたこと」）。

### 1.2. 設計の際に決めたこと（2026-12-02）

-   **ファイル名は `review_system.md` にする。** ガイドは `docs/dev/guides/review_system.md` に置く。
    -   理由: `docs/dev/guides/` では、`*_guide.md` は道具のガイド（`chief_guide.md`・`fixprguard_guide.md`・`mergepr_guide.md`・`numreserve_guide.md`・`tools_guide.md`）の名前で、主題のガイドは `development.md`・`generation.md`・`cli.md` のように主題の名前である。このガイドは道具ではなく、主題（レビュー体制）のガイドである。
    -   採らなかった案: `review_guide.md`（道具のガイドと紛れる）、`review_overview.md`（理由は記録されていない）。
    -   人の答え: `review_system.md`。
    -   ADR: なし（ファイル名の選択で、このタスクの中で閉じるため）。
-   **系統の列には役割を書き、役割とハーネスと系統の対応表を 1 つ置く。** コマンド別の表の系統の列には、系統がハーネスで変わる行では役割（セッションのモデル、`standard`、`high`、重い側、軽い側など）を書き、変わらない行では系統をその場で書く。系統は、別に置く 1 つの対応表から引く。
    -   理由: どのハーネスで走るかによって系統が変わる行が多い。すべてのセルで 3 つのハーネスの系統を書き下すと、同じ内容の繰り返しが表を埋める。対応表を 1 つにすれば、ハーネスの割り当てが変わったときに直す場所も 1 つで済む。
    -   採らなかった案: すべてのセルで、ハーネスごとに系統を書き下す案。繰り返しが多くなる。
    -   人の答え: 役割を書き、対応表を 1 つ置く。
    -   ADR: なし（ガイドの書き方の選択のため）。
-   **フロー図は流れごとに 4 枚に分ける。** 文書の PR、実装の PR、PR 作成からマージまで、Antigravity での引き継ぎの 4 枚である（3.3）。
    -   理由: 1 枚にまとめると、ノードの数が多くなりすぎて読めない。流れごとに分ければ、各図がコマンド別の表のまとまり（3.4）と対応する。
    -   採らなかった案: 全体を 1 枚の図で示す案。読めない大きさになる。
    -   人の答え: 流れごとに 4 枚。
    -   ADR: なし（ガイドの書き方の選択のため）。

### 1.3. 概念モデル

ガイドと、それが解説してリンクする文書の関係を示す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    GUIDE[("docs/dev/guides/review_system.md<br>(新しいガイド)")]
    CMDS[(".claude/commands/<br>(手順の正本)")]
    CTX[(".claude/commands/_context.md<br>(役割とモデルの対応)")]
    ADRS[("ADR-0013 ほか<br>(決定の理由)")]
    RP[("requirements_process.md<br>(承認の流れ)")]
    CLAUDE[("CLAUDE.md<br>(Quick Links)")]
    ADR13[("ADR-0013<br>(保守の決まり)")]

    GUIDE -->|"解説してリンク"| CMDS
    GUIDE -->|"系統の対応表がリンク"| CTX
    GUIDE -->|"リンク"| ADRS
    GUIDE -->|"リンク"| RP
    CLAUDE -->|"入口と保守の決まり"| GUIDE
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

ガイドへの相対リンクと、コードスパンに書いた `docs/dev/` の下のパスは、`TestInstructionDocPaths` がファイルの実在を確かめる（`cmd/yt2column/docpaths_test.go:157-179`）。対象は `CLAUDE.md` と `docs/dev/` の下の文書（同 `:108-132`）である。本 PR ではガイドがまだないので、ADR-0013 は、ガイドを `docs/dev/guides/` の下の名前（`review_system.md`）として書き、リンクにしない。実装の PR が、ガイドと同時に、`CLAUDE.md` の行と ADR-0013 のリンクを足す。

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
| 3. レビューの種類ごとの役割分担 | 8 種類のレビューのそれぞれの、受け持つもの、見ないもの、ほかのレビューとの補い合い（3.6） | F-004 |
| 4. 記録と判定 | 記録行の種類と、判定のツール `decide` の役割（3.7） | F-005 |
| 5. 正本への参照 | 手順の正本と ADR の一覧（3.8） | F-006 |

### 3.3. 4 枚のフロー図

各図は `flowchart TD` で描き、`docs/dev/conventions/mermaid_reference.md` に従う。共通の形は次のとおりである。

-   **ノード:** レビューは `process` のクラスの四角のノード、条件は菱形のノード、コマンドの開始と PR の作成・マージは角の丸いノードにする。
-   **並行して走るもの:** 1 つのノードから 2 本の辺で分け、合流するノードで受ける。辺のラベルに「並行」と書く。
-   **条件によって走るもの:** 条件の菱形から、走るときと走らないときの 2 本の辺を引く。条件の中身は短く書き、細部はコマンド別の表（3.4）の「走る条件」の列に任せる。
-   **凡例:** 各図に `Legend` の subgraph を置く。

各図が示すものは次のとおりである。

1.  **文書の PR:**
    -   通常のプロセス: 作成コマンドのセルフレビュー（`/mkreq` は単体、`/mkarch` はパネル、`/mkplan` は既定が単体で条件によってパネル、`/mkplan2` は PR の境界のレビュー）、`japrose`、共通の引き渡し（ローカルの CLI レビューとクロスチェックの部分レビューを並行、まだレビューされていないコミットのローカルの CLI レビュー、push の直前の記録の確かめ）、PR の作成。
    -   簡易プロセス: 3 文書をまとめてレビューすることと、その後は通常のプロセスと同じ引き渡しを通ることを、同じ図の分岐で示す。
2.  **実装の PR（`/runplan`）:** フェーズグループごとのコードのレビュー、テストのレビュー、ローカルの CLI レビュー。最後のフェーズグループでは、ローカルの CLI レビューと軽い側のクロスチェックの部分レビューが並行する。PR を開く前の上位モデルのレビュー（条件付き）、merge check（マージコミットがあるとき）、共通の引き渡しへの合流。
3.  **PR 作成からマージまで（`/runpr`・`/fixpr`）:** 人のレビュー、`/fixpr` の各ラウンドのローカルの CLI レビュー、エスカレーションの判定、マージの質問、利用者が選んだときだけの手動の PR レビュー（CodeRabbit か Sourcery AI）、マージ。
4.  **Antigravity での引き継ぎ:** Antigravity の `/mkreq`・`/mkarch` が重い側に達して push の前に止まること、利用者が Claude Code で `/crosscheck` を走らせること、Antigravity で同じコマンドを走らせ直して PR を開くこと。

### 3.4. コマンド別の表

表は、コマンドのまとまりごとに 5 つに分ける。どの表も、AC-09 の 7 つの列（タイミング、対象、実施者、観点、走る条件、系統、割り当て）を持ち、1 行が 1 つのレビューである。

| 表 | 行にするレビュー | 主な正本 |
|---|---|---|
| 文書のコマンド（`/mkreq`・`/mkarch`・`/mkplan`・`/mkplan2`、簡易プロセス） | セルフレビュー、`japrose` | 各コマンドの定義、`_lib/review-subagent-pattern.md`、`_lib/simple-process.md`、`japrose.md` |
| `/runplan` | コードのレビュー、テストのレビュー、ローカルの CLI レビュー、軽い側のクロスチェックの部分レビュー、上位モデルのレビュー、merge check | `runplan.md`、`_lib/local-cli-review.md`、`_lib/cross-check-review.md`、`_lib/high-review.md` |
| 共通の引き渡し（Part B） | ブランチ全体のローカルの CLI レビューと、並行するクロスチェックの部分レビュー（重い側か軽い側）、まだレビューされていないコミットのローカルの CLI レビュー、push の直前の記録の確かめが走らせる救済のレビュー | `_lib/task-pr-handoff.md`、`_lib/cross-check-review.md` |
| `/runpr`（`/fixpr` を含む） | `/fixpr` の各ラウンドのローカルの CLI レビュー、エスカレーションの判定、手動の PR レビュー、人のレビュー | `runpr.md`、`fixpr.md`、`_lib/pr-review-escalation.md` |
| 単独のコマンド | `/crosscheck`（重い側のクロスチェックの部分レビュー）、`/weakreview`（上位モデルのレビュー） | `crosscheck.md`、`weakreview.md` |

列の書き方は次のとおりである。

-   **走る条件:** 条件は、全体像の水準で 1 行に書く（例: 「実装モデル要件が `high`・`standard+high-review`・読めない値で、上位モデルで実装した記録のないコミットがあるとき」）。条件の判定の手順は、正本へのリンクに任せる。
-   **系統:** 1.2 の決定のとおり、役割か系統を書く。CodeRabbit CLI と CodeRabbit の PR レビューの系統は「CodeRabbit」、Sourcery AI の PR レビューは「Sourcery AI」、人のレビューは「人」と書く。
-   **割り当て:** 「ローカル」か「PR 作成後」と、使う枠（ハーネスの利用枠、CodeRabbit CLI の割り当て、CodeRabbit の PR レビューの割り当て（利用者の PR レビュー全体で共有）、Sourcery AI の割り当て、枠なし（人））を書く。

### 3.5. 役割とハーネスと系統の対応表

行を役割、列をハーネス（Claude Code・Antigravity・OpenCode）とし、セルに系統か、起動できないときに起きることを書く。行と、`origin/main`（`f62b651d`）の今の中身は次のとおりである。実装では、実装の時点の `origin/main` で確かめ直す。

| 役割 | Claude Code | Antigravity | OpenCode |
|---|---|---|---|
| セッションのモデル（セッション自身と `subagent-inherit`） | Anthropic | セッションで選んだモデルの系統 | DeepSeek |
| `standard`・`low`（`subagent-role`） | Anthropic | Gemini | セッションのモデルと同じ |
| `high`（`pinned-worker`） | Anthropic | Gemini | 起動できない。上位モデルのレビューは止まり、エスカレーションの判定は PR レビューを勧め、merge check は走らずに記録だけ残す |
| 重い側（`cross-check`） | Anthropic | 起動できない。引き継ぎで Claude Code に渡す | 起動できない。走らずに記録だけ残す |
| 軽い側（`cross-check-light`） | Anthropic | Anthropic | 起動できない。走らずに記録だけ残す |

-   **出典:** Claude Code と Antigravity の役割は `.claude/commands/_context.md:210-221`。Antigravity の `subagent-inherit` は `.claude/commands/_lib/harness-antigravity.md:99-102`、`subagent-role` は同 `:121-127`。OpenCode の扱いは `.claude/commands/_lib/harness.md:89-105`。OpenCode で走るコマンドとそのモデルは `.claude/commands/_context.md:178`・`:180`。
-   **Antigravity のセッションのモデル:** 「Command routing」には Antigravity の行がない（`.claude/commands/_context.md:125-127`）ので、ガイドは系統を決めつけず、セッションで選んだモデルの系統と書く。
-   **ガイドの表には書かないもの:** 具体的なモデルの名前と ID。表の下で「Harness model mapping」と「Command routing」へリンクする。

### 3.6. レビューの種類ごとの役割分担

8 種類のレビュー（`01_requirements.md` の AC-14）のそれぞれに節を置き、次の 3 つを書く。

-   **受け持つもの:** そのレビューだけが見る観点。
-   **見ないもの:** ほかのレビューに任せている観点。たとえば、上位モデルのレビューは片付け（再利用・簡素化・効率）を見ない（`.claude/commands/_lib/high-review.md:20-21`）。クロスチェックの部分レビューは、4 つの基準に当たらない箇所を見ない（`.claude/commands/_lib/cross-check-review.md:655-656`）。
-   **補い合い:** 系統の違い（Anthropic のセルフレビューと CodeRabbit CLI など）、範囲の違い（全体を見るレビューと絞って見るレビュー）、時点の違い（PR を開く前と後）で、どのレビューがどのレビューの見落としを補うか。

### 3.7. 記録と判定

-   **記録行の種類:** ローカルの CLI レビュー（見た範囲、指摘、走らなかったこと）、クロスチェックの部分レビュー（走ったか、範囲、指摘、チェックポイントの印、引き継ぎの印）、merge check、上位モデルのレビュー、実装の記録（どの役割のモデルで実装したか）を、それぞれ何のために残すかの水準で書く。
-   **判定のツール `decide`:** 記録行を読み、レビューを走らせるか（上位モデルのレビュー、クロスチェックの部分レビュー）、記録が有効か（push の直前の判定）、どのコミットをローカルの CLI レビューが見たか（エスカレーションと PR の説明の未レビューの一覧）を決めることを書く。`origin/main` の起動スクリプトからビルドして走らせ、ブランチの変更で判定が変わらないことも書く（`.claude/commands/_lib/decide-tool.md`）。
-   **書かないもの:** 記録行の文法。各手順の「Record lines」の節と `decide-tool.md` へリンクする。

### 3.8. 正本への参照

5 章に、手順の正本（コマンドの定義と `_lib/` の手順）と、`01_requirements.md` の AC-18 の 7 つの ADR、`requirements_process.md` の「Review Flow」と「Simple Process」を、それぞれが何の正本かとともに一覧にする。1〜4 章の各節も、その節の中身の正本へリンクする。

### 3.9. CLAUDE.md の行と ADR-0013

-   **`CLAUDE.md`:** Quick Links の「Development Guides」の末尾に、ほかの行と同じ形（`- [<名前>](<パス>) - <説明>`）の 1 行を足す。説明は英語で書く（`CLAUDE.md` は原則 (b) の文書）。説明は、ガイドが解説するもの（どの段階で何のレビューが走り、それぞれが何を受け持ち、どの系統と割り当てを使うか）と、全体像の水準の事実を変える PR は同じ PR でガイドを直すことを述べる。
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
-   #1106 は、コマンド別の表の系統と割り当ての列を、偏りを見る材料に使う。
-   PR 作成後の Gemini のレビューが手順として決まったら、そのとき体制に加え、ガイドにも載せる。
