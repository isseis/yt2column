# アーキテクチャ設計書：別のエージェントによる追加の PR レビューを、ファイルの受け渡しで行う /relayreview コマンド

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-03 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）の `/relayreview` を、どの部品で、どの順に、どの守りで実現するかを定める。行番号の引用は、コミット `57976e1a` の時点のものである。

### 1.1. 設計原則

-   **決定的な処理は道具に置き、判断はエージェントに残す:** 記録の行の読み取り、系統の表引き、PR の種類の判定、受け渡しの契約の検査、git の状態の比べ、書き込みの順序は、テストのある Go の道具に置く（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。エージェントが担うのは、次のことだけである。
    -   指摘の反証と判定。
    -   利用者への問い。
    -   修正の中身。
    -   自分の言葉で書く文（コミットメッセージの本文と、PR 本文の小見出しの本文）。
-   **副作用の有無で道具を分ける:** 副作用のない読み取りは、判定のツール `decide`（`origin/main` からビルドする main ビルド型ツール）に置く。作業ツリー・git・GitHub への書き込みと、受け渡しの検査は、インストール型ツール `fixprguard` に置く。`decide` は記録の行を読む処理をすでに持ち、`fixprguard` は git の状態の基準値と書き込みの守りをすでに持つので、どちらも既存の処理を使い回せる（2.2）。
-   **フェーズの間の値は、ファイルと引数で渡す:** プロンプトのフェーズの値は、プロンプトのファイルに書く。その要約値と git の状態の基準値は、受け渡しの識別子に入れ、利用者が結果のフェーズの引数で渡す。状態のファイルから基準を読み戻さない（`docs/dev/conventions/dev_tools.md` の「Rule 2」）。
-   **結果のファイルは信頼しない入力:** 結果のファイルの形は道具が確かめ、道具は決まった形の値だけを出力する。指摘の本文は、`fixprguard fence` と同じ区切りのブロックに入れてエージェントに渡す。エージェントは、本文をコミットメッセージにも PR 本文にも写さない（要件 AC-20）。
-   **PR に依存する部分を分ける:** 手順と道具は、PR に依存しない部分と依存する部分に分ける（3.11、design_handoff.md の H-10）。
    -   PR に依存しない部分: プロンプトを作る、結果を検査する、判定と修正のコミット、記録の行。
    -   PR に依存する部分: PR を読む、head を GitHub と比べる、push、PR 本文の節。
-   **既存の手順と判定は変えない:** `/fixpr`、`/runpr`、クロスチェックの部分レビュー、`decide` の既存の判定は変えない（要件 2.3）。`decide` と `fixprguard` には、サブコマンドを足すだけである。

### 1.2. 設計の際に決めたこと（2026-12-03）

**人に問うて決めたこと:** 次の 8 つは、選択肢と推奨を示して人に問い、どれも人が推奨のとおり選んだ。

-   **道具の置き場所（H-01・H-04）:** 読み取りは `decide` の新しいサブコマンド `relay-inputs` に置く（3.2）。読み取るのは、記録の行から得る作成者とクロスチェックのモデル、系統と系列の表引き、PR の種類、変えたファイルと周りのファイルである。受け渡しの検査と書き込みは、`fixprguard` の新しいサブコマンド `relay-*` に置く（3.6）。受け渡しの検査とは、プロンプトの書き出しと封、結果のファイルの検査、git の状態の比べである。書き込みとは、修正のコミット、記録のコミット、push、PR 本文の節である。
    -   **理由:** `decide` は、`Implementation model:` の行（`internal/decide/high_review.go:551`）、クロスチェックの記録の行、中身のないコミットの判定（`internal/decide/review_records.go:175`）を、すでに読める。`fixprguard` は、git の状態の基準値（`internal/fixprguard/gitstate.go:32`）、実行関連ファイルの判定（`internal/fixprguard/scope.go:142`）、メンションの拒否（`internal/fixprguard/write.go:80`）、PR 本文の読み書き（`internal/fixprguard/write.go:396`）を、すでに持つ。新しい道具にすると、これらを共有のパッケージへ切り出すことになる。
    -   **採らなかった案:** 書き込みを新しいインストール型ツールに置く案。すべてを `fixprguard` に置き、記録の行の読み取りを `decide` から移すか写す案。
    -   **ADR:** [ADR-0060](../../dev/adr/0060-relay-review.md) の決定 9 を更新する（`fixprguard` を広げる）。`decide` に副作用のない読み取りのサブコマンドが加わるので、[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1 も更新する。
-   **レビュアーが作業ツリーの外の状態に書いたことの検出（H-05）:** プロンプトのフェーズで `fixprguard` の git の状態の基準値をとり、受け渡しの識別子に入れる。結果のフェーズは、今の状態をこの基準値と比べ、違えば何もせずに止まる（`git-state-changed`）。比べるのは、config・info・hooks と、git が無視するファイルのうち監視の一覧に当たるものである。
    -   **理由:** レビュアーの起動はコマンドの外にある。比べる時点は、プロンプトのフェーズと結果のフェーズの 2 つしかない。基準値を引数で渡せば、状態のファイルから読み戻さずに済む。
    -   **採らなかった案:** 作業ツリーと HEAD だけを確かめ、ほかの変化を受け入れる危険とする案。比べても警告にとどめる案。
    -   **ADR:** ADR-0060 の決定 9 を更新する（守りの道具が、フェーズの間の状態も比べる）。
-   **作成者とクロスチェックの系統と系列（H-03）:** `.claude/commands/_context.md` に「Model families」の表を置く。表は、モデルの ID の形と、系統・系列の対応である。`decide relay-inputs` は、この表を `origin/main` から読み、記録の行のモデルの ID を引く。表にない ID は `unknown` として出力し、エージェントが利用者に問う。レビュアーの系列は、宣言の 4 項目にない。そのため、利用者が作成者かクロスチェックと同じ系統を選んだときに、プロンプトのフェーズで利用者に問う（3.3）。
    -   **理由:** 系統を文字列から推し量らず、宣言した表で引くためである（`CLAUDE.md` の「Declare, don't infer」）。表は、モデルの対応の正本である `_context.md` の「Harness model mapping」と同じ場所に置く。
    -   **採らなかった案:** 毎回利用者に問う案。Go のコードに表を持つ案。
    -   **ADR:** ADR-0060 の決定 5 を更新する。
-   **止まった後の記録の仕上げ（H-04、要件 AC-28・AC-29）:** 節の文は、書く前に `build/` の下のファイルに置く。push の前後で止まったときは、止まったことの報告に、利用者が手で走らせる `fixprguard` のコマンドを示す（3.10）。コマンドは、残っている push と、節の書き込みである。
    -   **理由:** 要件 AC-14 は、引数の形を 2 つに限っている。仕上げのためのフェーズを足すと、承認済みの要件を変えることになる。
    -   **採らなかった案:** push の前に止まったら、push していないコミットを取り消し、結果のフェーズをやり直す案。3 つ目の引数の形を足す案。
    -   **ADR:** なし。このコマンドの止まり方の扱いで、このタスクの中で閉じるためである。
-   **節が落ちる危険（H-08）:** 次の書き換えは、PR 本文を書き直すので、受け渡しのレビューの節を落としうる。この危険を受け入れ、ADR-0060 に書く。
    -   後で走る `/fixpr` の Phase 6 の、PR の説明の書き換え。
    -   `/runpr` の、通常の進め方への戻し。
    -   **理由:** 要件は `/fixpr` と `/runpr` を変えないとした（要件 2.3）。修正のコミットを作った取り込みは、記録の行がブランチのコミットに残る。
    -   **採らなかった案:** 受け入れたうえで、`/fixpr` に節を残させる手当てを別の issue にする案。
    -   **ADR:** ADR-0060 の「結果」の「節が落ちる危険」を、受け入れる危険に改める。
-   **プロンプトのファイルの書き手（H-01・H-06）:** 決まった部分は、`fixprguard relay-prompt` が書く。決まった部分とは、先頭の値の区画、レビュアーへの禁止事項（要件 AC-03）、指摘の欄と重大度の定義（要件 AC-05・AC-06）、結果のファイルの形（要件 AC-07・AC-17）である。エージェントは、PR ごとの観点と材料だけをファイルにして渡す（3.5）。
    -   **理由:** 結果のファイルの形の説明を、それを検査する Go のコードと同じ場所の定義から書く。説明と検査がずれないようにするためである。
    -   **採らなかった案:** エージェントがひな形から全文を書き、道具は要約値をとって封するだけにする案。
    -   **ADR:** ADR-0060 の決定 9 の更新に含める（受け渡しの契約を守りの道具が持つ）。
-   **記録の行を置くコミット（H-09）:** 修正のコミットの後に、空の記録のコミットを作る。記録の行は、`fixprguard relay-record` が、検査した値から組み立てる（3.7）。
    -   **理由:** エージェントの文と、決まった形の値を、同じメッセージに混ぜないためである。
    -   **採らなかった案:** 修正のコミットのメッセージの末尾に記録の行を置く案。
    -   **ADR:** ADR-0060 の決定 4 がすでに「記録のコミットの記録の行」としているので、変えない。
-   **PR 本文の上限（H-08）:** 書き換えた後の PR 本文が上限を超えるときは、書き込まずに止まる。節の文は `build/` の下に残り、上の「止まった後の記録の仕上げ」と同じく、利用者が手で仕上げる。上限は、`fixprguard append-pr` と同じ 64 KiB（バイト数。`internal/fixprguard/write.go:18`）とする。
    -   **理由:** 古い小見出しを縮めると、前の記録を道具が勝手に変えることになる。
    -   **採らなかった案:** 古い小見出しの、指摘ごとの行を省く案。
    -   **ADR:** なし。このタスクの中で閉じる。

**設計で決めたこと（人には個別に問うていない。PR のレビューで確かめる）:**

-   **受け渡しの識別子とファイルの名前（H-02）:** プロンプトの識別子は `relay-` に 16 桁の小文字の 16 進を続けたもので、`relay-prompt` が暗号論的な乱数から作る。プロンプトのファイルと結果のファイルの名前は、PR の番号とプロンプトの識別子を含む（3.1）。プロンプトを作り直すと、識別子もファイルも新しくなる。そのため、走っている途中のレビュアーの結果が、新しいプロンプトに照らして拒否されることはない。ADR: なし（このタスクの中で閉じる）。
-   **PR の種類と周りのファイル（H-06）:** `decide relay-inputs` が、変えたファイルのパスから、3 つの種類（コード・文書・エージェントへの指示）の集合を決める。周りのファイルも、決まった規則で選ぶ（3.4）。種類の混ざった PR では、観点を合わせ、同じ系統のときの勧めは強いほうの書き方にする。ADR: なし。
-   **任意と未検証の指摘の問い（H-07）:** 一覧を会話に示し、「すべて直す」「どれも直さない」「番号を選ぶ」の 3 つから選ばせる。「番号を選ぶ」のときは、番号を続けて問う（3.9）。ADR: なし。
-   **PR 本文の節の見出し（H-08）:** 節の見出しは `## 受け渡しのレビュー` の 1 行に、小見出しは `### ` に続けてプロンプトの識別子から始まる行にする。どちらも `fixprguard relay-section` が書き、見つける（3.8）。節の見出しは日本語の文字列なので、`CLAUDE.md` の「Go Idioms」に、この文字列に限った例外を加える。ADR: なし。
-   **README の同期:** `README.md` を直したときは、エージェントが `/mktrans` の「When a caller runs it」の確かめを、変更の集合を確かめる前に行う。`relay-finish` は build checks の中で `make test` を走らせ、`TestReadmeSyncMarker` が同期を確かめる（要件 AC-25）。ADR: なし。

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

-   **受け渡しの識別子:** 結果のフェーズの 3 つ目の引数である。プロンプトの識別子、プロンプトのファイルの要約値、git の状態の基準値を含む。中身はエージェントも利用者も解釈せず、`fixprguard` だけが組み立てて読む（`CLAUDE.md` の「Keep internals unobservable」）。
-   **プロンプトの識別子:** 受け渡しの識別子の一部で、プロンプトのファイルに書かれる。レビュアーは、それを結果のファイルの宣言に写す。PR 本文の小見出しも、これで見分ける。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

下の図の矢印 A → B は、「A が B を呼ぶか読む」ことを表す。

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
    CTX[("_context.md<br>Model families")]
    GIT[("git のリポジトリ")]
    GH[("GitHub の PR")]
    BUILD[("build/ の下の<br>受け渡しのファイル")]

    SKILL --> CMD
    CMD --> LAUNCH
    LAUNCH --> DECIDE
    DECIDE --> CTX
    DECIDE --> GIT
    CMD --> FPG
    FPG --> GIT
    FPG --> GH
    FPG --> BUILD

    class CTX,GIT,GH,BUILD data
    class LAUNCH process
    class CMD,SKILL,DECIDE,FPG enhanced

    subgraph Legend["Legend"]
        L1[("データ・外部の状態")]
        L2["既存の部品（変えない）"]
        L3["加える・変える部品"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

-   **`relayreview.md`:** 2 つのフェーズの手順の正本である（要件 AC-32）。ハーネスに固有の操作は、`_lib/harness.md` の抽象操作で書く。上位モデルの役割も、モデルを固定したワーカーも使わない。
-   **`decide relay-inputs`:** プロンプトのフェーズの材料を読む。`_lib/decide-tool.md` の呼び出しの形で、`origin/main` からビルドして走らせる。
-   **`fixprguard relay-*`:** 受け渡しの検査と、すべての書き込みを行う。利用者が `main` からインストールする。

### 2.2. コンポーネントの配置

**加える・変えるファイル:**

| ファイル | 変更 | 責務 |
|---|---|---|
| `.claude/commands/relayreview.md` | 新規 | 2 つのフェーズの手順の正本。引数の読み取り、利用者への問い、指摘の判定、修正、道具の呼び出しの順序、報告。PR に依存しない節と依存する節に分ける（3.11）。承認するネットワークの操作の一覧（要件 AC-33） |
| `.agents/skills/relayreview/SKILL.md` | 新規 | Antigravity の入口。`.agents/skills/crosscheck/SKILL.md` と同じ形で、正本を指すだけにする |
| `internal/decide/relay_inputs.go` | 新規 | `relay-inputs` サブコマンド。契約はソースの冒頭の注記に置く（`dev_tools.md` の「Rule 4」） |
| `internal/decide/decide.go` | 変更 | サブコマンドの振り分け（`internal/decide/decide.go:66-72`）に `relay-inputs` を足す |
| `internal/decide/model_families.go` | 新規 | `_context.md` の「Model families」の表を読み、検査する。モデルの ID の照合は、`internal/decide/harness_mapping.go:80` の `modelPattern` を使い回す |
| `internal/fixprguard/relay_*.go` | 新規 | 受け渡しの識別子、プロンプトのファイルの書き出し、結果のファイルの検査、変更の集合、コミット、記録の行、push、PR 本文の節 |
| `cmd/fixprguard/main.go` | 変更 | `relay-*` サブコマンドの引数と出力 |
| `internal/fixprguard/types.go` | 変更 | `const Protocol` を `main` の値 + 1 にする（`CLAUDE.md` の「Protocol numbers」） |
| `.claude/commands/_context.md` | 変更 | 「Model families」の表を足す。「Guard tool」の行に `/relayreview` の呼び出しを足す |
| `CLAUDE.md` | 変更 | 「Claude Commands」の一覧（要件 AC-34）、「Tool Execution Safety」の承認（要件 AC-33）、「Declare, don't infer」の例外（要件 AC-38、3.12）、「Go Idioms」の例外（節の見出し） |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | `relay-*` サブコマンド、止まる種類、保証すること・しないこと |
| `docs/dev/guides/review_system.md` | 変更 | 要件 AC-35 の各章 |
| `docs/translation_glossary.md` | 変更 | 要件 6 章の語（要件 AC-37） |
| `docs/dev/conventions/requirements_process.md` | 変更 | 訂正の段落の `<書いた手順>` に `/relayreview` を足す（要件 AC-40） |
| `docs/dev/conventions/adr.md` | 変更 | 「After the PR is created」に `/relayreview` の結果のフェーズを足す（要件 AC-40） |
| `.claude/commands/_lib/decide-tool.md`、`docs/dev/conventions/dev_tools.md`、`docs/dev/conventions/package_reference.md` | 変更 | `decide` のサブコマンドと契約の置き場所の一覧に `relay-inputs` を足す |
| `docs/dev/adr/0060-relay-review.md`、`docs/dev/adr/0014-deterministic-checks-in-go.md` | 変更（本 PR） | 1.2 の ADR の判断 |
| テスト（3.13） | 新規・変更 | `internal/decide`、`internal/fixprguard`、`cmd/fixprguard`、`internal/devguard` |

**使い回す既存の処理:** 次の既存の処理を使い回し、同じ責務を新しく書かない。

| 既存の処理 | 使い道 |
|---|---|
| `decide` の記録の行の読み取り（`parseImplRecordLine`、クロスチェックの記録の行の形、中身のないコミットの判定） | 作成者とクロスチェックのモデル、範囲を持たないコミット（要件 AC-10） |
| `decide` の `modelPattern`（`internal/decide/harness_mapping.go:71-99`） | 「Model families」の表のモデルの ID の照合 |
| `fixprguard` の基準値（`Begin`・`CheckState`。`internal/fixprguard/worktree.go:102`、`internal/fixprguard/gitstate.go:583`） | フェーズの間の状態の比べ、書き込みの前の比べ |
| `fixprguard` の `head` の確かめ（フォーク） | PR の head が同じリポジトリにあること（要件 AC-01） |
| `fixprguard` の実行関連ファイルの判定（`isExecutionRelated`。`internal/fixprguard/scope.go:142`） | 修正が実行関連ファイルに及ぶかの検出（要件 AC-24・AC-39） |
| `fixprguard` の `Finish` の順序（整形、build checks、stage、commit の確かめ。`internal/fixprguard/worktree.go:247`） | 修正のコミット |
| `fixprguard` の `Push` の確かめ（`internal/fixprguard/worktree.go:631`） | push |
| `fixprguard` のメンションの拒否と本文のファイルの検査（`internal/fixprguard/write.go:28`・`:80`・`:103`） | コミットメッセージ、節の文、訂正の段落 |
| `fixprguard` の PR 本文の読み取りと標準入力での書き込み（`internal/fixprguard/write.go:396`・`:445`） | 節の置き換え |
| `fixprguard fence`（`internal/fixprguard/fence.go:33`） | 結果のファイルの指摘の本文を、区切りのブロックでエージェントに渡す |
| `_lib/triage-pattern.md` の `verdict` と `severity` | 指摘の判定の尺度（要件 AC-23）。写さずに名前で指す |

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
    A->>G: git fetch origin
    A->>F: relay-check PR
    F->>G: gh pr view（open・base・同じリポジトリ・head）
    F-->>A: PR の番号と head
    A->>D: relay-inputs HEAD（launcher から）
    D-->>A: 範囲、種類、作成者・クロスチェックのモデルと系統・系列、周りのファイル
    A->>U: 表にない作成者・クロスチェックの系統と系列、レビュアーの系統（と系列）を問う
    U-->>A: 答え
    A->>A: 材料のファイルを書く（観点、設計の節、決まった事項）
    A->>F: relay-prompt（値の引数、材料のファイル）
    F->>G: PR の head を確かめ直す
    F->>F: 基準値をとり、プロンプトのファイルを書き、要約値をとる
    F-->>A: プロンプトのファイルのパス、結果のファイルのパス、受け渡しの識別子
    A->>U: パス、/relayreview PR take 識別子、レビュアーに渡す一文
```

**結果のフェーズ:**

```mermaid
sequenceDiagram
    participant U as 利用者
    participant A as エージェント（relayreview.md）
    participant F as fixprguard
    participant G as GitHub と origin

    U->>A: /relayreview PR take 識別子
    A->>G: git fetch origin
    A->>F: relay-take PR 識別子
    F->>F: ファイルの種類、要約値、git の状態の比べ
    F->>G: gh pr view、git ls-remote（head のずれ）
    F->>F: 結果のファイルの検査
    F-->>A: 宣言の値、指摘の番号と場所、形の合わない指摘、区切りのブロック
    A->>A: 指摘ごとに反証し、判定する
    A->>U: 任意・未検証の一覧、実行関連ファイルへの修正の確かめ
    U-->>A: 選んだ指摘
    alt 直すものがある
        A->>A: 直す
        A->>F: relay-changes
        F-->>A: 変更の集合（実行関連ファイルがあれば終了コード 3）
        A->>F: relay-finish（集合、メッセージのファイル）
        F-->>A: 修正のコミット
        A->>F: relay-record
        F-->>A: 記録のコミット
        A->>A: 節の文を build/ に書く
        A->>F: relay-section --check
        A->>F: relay-push
        F->>G: git push（force でない）
    else 直すものがない
        A->>A: 節の文を build/ に書く
        A->>F: relay-section --check
    end
    A->>F: relay-section
    F->>G: PR 本文の書き換え
    A->>U: 区分ごとの数、直した指摘、コミット、push、小見出し
```

## 3. コンポーネント設計 (Component Design)

### 3.1. 識別子とファイルの名前（H-02）

-   **プロンプトの識別子:** `relay-` に 16 桁の小文字の 16 進（64 ビットの乱数）を続けたもの。`relay-prompt` が暗号論的な乱数から作る。結果のファイルの宣言の値の形（要件 AC-17）は、この形とバイト単位で一致することである。
-   **受け渡しの識別子:** プロンプトの識別子と、プロンプトのファイルの SHA-256（64 桁の小文字の 16 進）と、`fixprguard` の基準値を、道具が決めた区切りでつないだ 1 つの文字列である。文字は ASCII の英数字と `.`・`-` だけにし、引数として引用なしに渡せるようにする。形の誤り（要件 AC-14）は、`relay-take` が GitHub と git を読む前に、使い方の誤り（終了コード `2`）として拒否する。形は `fixprguard_guide.md` に書くが、手順は形を解釈せず、示されたとおりに渡すだけにする。
-   **ファイルの名前:** どれも `build/` の直下に置く（要件 AC-08）。下の `<PR>` は 10 進の PR 番号、`<id>` はプロンプトの識別子である。

    | ファイル | 名前 | 書き手 |
    |---|---|---|
    | プロンプトのファイル | `build/relayreview-<PR>-<id>-prompt.md` | `relay-prompt` |
    | 結果のファイル | `build/relayreview-<PR>-<id>-result.md` | レビュアー |
    | 節の文のファイル | `build/relayreview-<PR>-<id>-section.md` | 結果のフェーズのエージェント |
    | 訂正の段落のファイル（あるとき） | `build/relayreview-<PR>-<id>-correction.md` | 結果のフェーズのエージェント |

    どれも名前が `.md` で終わるので、`fixprguard` の監視の一覧（`*.go` などの名前）に当たらない。そのため、基準値は、これらのファイルの作成と書き換えで変わらない。

-   **`build/` の確かめ:** `relay-prompt` と `relay-take` は、`build/` がシンボリックリンクでなくディレクトリであること、ファイルのパスに通常のファイルでないものがないことを確かめる。確かめは、最後の要素を含めてシンボリックリンクをたどらない開き方で行う。`relay-prompt` は、`build/` がないときはそれを作る。プロンプトのファイルは新しいファイルとして作り、同じ名前のファイルがあれば止まる。

### 3.2. `decide relay-inputs`（要件 AC-02・AC-10・AC-11・AC-12）

-   **呼び出し:** `decide relay-inputs <HEAD>`。`<HEAD>` は 40 桁のローカルの `HEAD` である。`origin/main` は、起動スクリプトが解決したコミットとする（`_lib/decide-tool.md`）。
-   **入力:** git のオブジェクトと、`origin/main` の `.claude/commands/_context.md` の「Model families」の表だけを読む。作業ツリーのファイルは読まない。ほかの `decide` のサブコマンドと同じく、ネットワークを使わず、ファイルを書かない。
-   **出力:** 1 行目は `OK`、続いて次の種類の行を出す。パスとクロスチェックの範囲の箇所の文字列は、`fixpr-route` と同じく、制御文字などを見える形に引用して出す（`internal/decide/fixpr_route.go:225`）。

    | 行 | 中身 |
    |---|---|
    | `range <base40>..<head40>` | `origin/main` と `<HEAD>` の分岐点から `<HEAD>` まで |
    | `kind <code\|docs\|instructions>` | PR の種類。1〜3 行（3.4） |
    | `author record <model-id> <family> <series> <START12>..<END12>` | 範囲を持つ `Implementation model:` の行ごと。表にないときの系統と系列は `unknown` |
    | `author missing <commit40>` | 範囲のコミットのうち、どの `Implementation model:` の行の範囲にも入らず、中身のないコミットでもないもの |
    | `cross-check run <model-id> <family> <series> <START12>..<END12>` | 有効な `Cross-check review: run` の記録ごと |
    | `cross-check not-run <reason> <START12>..<END12>` | 有効な `Cross-check review: not run` の記録ごと |
    | `scope-in <START12>..<END12> <location>` | `run` の記録と同じコミットにある `Cross-check scope: in` の行ごと。`not run` の記録の箇所は出さない（要件 AC-12） |
    | `must-see <commit40>` | 最後の `run` の記録の範囲の後のコミットと、`not run` の記録の範囲のコミット（要件 AC-12） |
    | `changed <path>` | 範囲で変わったファイル |
    | `nearby <path>` | 周りのファイル（3.4） |

-   **記録の行の読み方:** 行の形と、範囲の確かめは、既存の `review-records` と `high-review` の規則を使い回す。古い形（`Fable review:` など）も読む（要件 AC-10）。中身のないコミットは、`review-records` の `cross-check` モードの規則 1 と同じ規則で決める（`internal/decide/review_records.go:175-178`）。空のコミット、`README.en.md` だけを変えるコミット、計画書のチェックボックスだけを付けるコミットである。計画書のほかの行を変えるコミットは、中身のあるコミットとする。`_lib/high-review.md` の「Excludable commit」は使わない（要件 AC-10）。
    -   計画書のパスが要る規則は、範囲で変わったファイルのうち `docs/tasks/*/03_implementation_plan.md` に当たるものに当てる。当たるファイルが 2 つ以上あるときは、規則を当てずに中身のあるコミットとする（安全側。作成者を問う範囲が広がるだけである）。
-   **失敗:** git の失敗、引数の形の誤り、表が読めないとき（3.3）は、`FAIL` の 1 行と標準エラーの診断を出し、終了コード `1` で終わる。手順は、ビルドの失敗（終了コード `3`）と同じく、プロンプトのフェーズを止めて報告する。この判定には安全側の結果がないので、推し量って続けない。

### 3.3. 「Model families」の表（H-03）

-   **置き場所:** `.claude/commands/_context.md` の「Harness model mapping」の後に、見出し `### Model families` の節として置く。表の最初の列の見出しを `Model pattern` にする。PR の区切りの印の表、「Command routing」、「Harness model mapping」の読み手（`internal/planmarker/planmarker.go:479`、`internal/chief/routing.go:57`、`internal/decide/harness_mapping.go:111`）が、この表を読まないようにするためである。読まないことは、実装でテストして確かめる（3.13）。
-   **形:** 列は `Model pattern`、`Family`、`Series` の 3 つで、どのセルも 1 つのコードスパンにする。

    | 列 | 値 |
    |---|---|
    | `Model pattern` | 「Harness model mapping」の `Verification pattern` と同じ文法（正確な一致か、末尾の `*`）。正規表現としては評価しない |
    | `Family` | `Anthropic`、`Gemini`、`DeepSeek`、`OpenAI`、`Other` のどれか（要件 AC-17 の一覧と同じ語） |
    | `Series` | 1〜32 文字の ASCII の英数字と `-`（例: `Opus`、`Fable`、`Neon`） |

    初めの行は、今の記録の行に現れうる ID の形を挙げる（`claude-opus-*`、`claude-sonnet-*`、`claude-haiku-*`、`claude-fable-*`、`gemini-4-neon-*`、`gemini-4-hydrogen-*`）。

-   **表の検査:** 表の全体を、読む前に検査する。形の誤り、同じパターンの重なり、1 つのモデルの ID に 2 つの行が当たりうるパターンの組（「Harness model mapping」の重い側と軽い側の重なりの確かめと同じ）は、失敗にする。
-   **表にない ID:** 系統と系列を `unknown` として出す。手順は、その ID と記録の行の範囲を示して、利用者に系統と系列を問う。
-   **利用者に問う形:** `select-question` は、1 問に 4 つまでの選択肢しか持てない（`_lib/harness.md`）。そのため、系統の問いは `Anthropic`・`Gemini`・`DeepSeek`・`OpenAI` の 4 つを選択肢にし、どれでもないときは自由な答えで `Other` と書いてもらう。答えが 5 つの値のどれともバイト単位で一致しなければ、問い直す。系列は、自由な答えで、上の `Series` の形に合うものを受け付ける。
-   **作成者のモデルが記録にないコミット（`author missing`）:** そのコミットの一覧を示し、作成者の系統と系列を 1 組問う。コミットごとに作成者が違うと利用者が答えたときは、コミットごとに問う。
-   **レビュアーの系統と系列（要件 AC-11・AC-12）:** レビュアーの系統は、上と同じ形で問う。勧める系統は、作成者ともクロスチェックとも違う系統である。勧めの理由は、PR の種類で書き分ける（3.4）。利用者が作成者かクロスチェックと同じ系統を選んだときだけ、レビュアーの系列を問う。系列の比べ（要件 AC-13・AC-27）は、この答えと作成者・クロスチェックの系列で行い、PR 本文には利用者の答えによる比べであることを添える。

### 3.4. PR の種類と周りのファイル（H-06）

-   **種類の規則:** 範囲で変わったパスごとに、次の表の最初に当たる行の種類をとる。PR の種類は、その集合である。

    | 種類 | パス |
    |---|---|
    | `instructions` | `.claude/` か `.agents/` の下、最上位の `CLAUDE.md`・`AGENTS.md` |
    | `code` | `docs/tasks/*/_checks/` の下 |
    | `docs` | `docs/` の下、名前が `.md` で終わるファイル |
    | `code` | ほかのすべて |

-   **観点:** プロンプトの観点（要件 AC-04）は、集合のすべての種類の観点を合わせたものにする。
-   **同じ系統のときの勧め（要件 AC-11）:** 集合に `docs` か `instructions` があるときは、文書の PR の書き方（別の系統を強く勧める）をとる。`code` だけのときは、コードの PR の書き方（同じ系統でも一定の効果があることを添える）をとる。
-   **周りのファイル（要件 AC-02）:** 範囲で変わり、`HEAD` に残っているファイルごとに、次のファイルを選ぶ。変えたファイル自身は除く。
    -   同じディレクトリにあり、git が追跡し、名前の拡張子が同じファイル。
    -   変えたファイルが `docs/tasks/<dir>/` の直下にあるときは、同じディレクトリの `01_requirements.md`・`02_architecture.md`・`03_implementation_plan.md`。
    -   全体で 100 件までとし、超えた分は数だけを `nearby-truncated <n>` の行で出す。

    パスを読んで種類と周りのファイルを決めるので、`CLAUDE.md` の「Declare, don't infer」の例外に加える（3.12）。

### 3.5. プロンプトのファイル（要件 AC-02〜AC-09）

**作り方:** `relay-prompt` が、決まった部分と、エージェントが渡す材料のファイルを、次の順に並べて書く。

| 区画 | 書き手 | 中身 |
|---|---|---|
| 値の区画 | 道具 | 最初の行から、決まった順の `key: value` の行。プロンプトの識別子、PR の URL、範囲（40 桁の両端）、PR の種類、作成者とクロスチェックのモデル・系統・系列・出どころ（記録の行か利用者の答えか）、利用者が選んだレビュアーの系統と系列、観点を変えたか、変えたならその理由（作成者かクロスチェックのどちらと同じ系統か） |
| レビュアーへの指示 | 道具 | 役割（PR の種類ごと。要件 AC-04）、禁止事項（要件 AC-03）、指摘の欄と根拠の求め（要件 AC-05）、重大度の 3 つの区分（要件 AC-06）、決まった事項を蒸し返すのは具体的な失敗の筋書きがあるときだけだという指示（要件 AC-02） |
| 材料 | エージェント | 変えたファイルと周りのファイルの一覧、PR が実装する設計の節と計画書の `レビュー観点`、決まった事項（要件 AC-02）、観点を変えたときの、すでにレビューされた箇所と必ず見る範囲（要件 AC-12） |
| 結果のファイルの形 | 道具 | 結果のファイルのパス、宣言の項目と終わりの印、指摘の区切りと欄、場所の種類、「指摘なし」の行、上限（3.6.2）。会話にはパスと指摘の数だけを返すこと（要件 AC-07） |

-   **観点を変えたか:** 道具が、値の引数から決める。決め方は、利用者が選んだ系統が、作成者かクロスチェックの系統のどれかと同じであることである。`Other` はどの値とも同じとしない（要件 AC-13）。
-   **材料のファイル:** エージェントがスクラッチパッドに英語で書き、`relay-prompt` に渡す。道具は、`fixprguard` の本文のファイルと同じ検査（通常のファイル、上限、有効な UTF-8、NUL を含まない）だけを行う。中身は解釈しない。材料には、ブランチの記録の行やタスク文書の文（外部のレビューに由来しうる）が入る。結果のフェーズが値の区画だけを読むので、材料に何が書かれても、結果のフェーズの値は変わらない。
-   **値の引数:** エージェントは、`decide relay-inputs` の出力と利用者の答えを、`relay-prompt` の引数（`--author`、`--cross-check`、`--reviewer-family`、`--reviewer-series`、`--kind` など。繰り返せるもの）に写す。道具は、引数の値の形を検査する。系統は 5 つの値、系列は 3.3 の形、モデルの ID は記録の行の形でなければならない。
-   **値の区画の読み戻し:** 結果のフェーズは、要約値の照合を通ったプロンプトのファイルの、値の区画だけを読む（要件 AC-15）。区画の後の部分は読まない。
-   **`relay-prompt` の確かめ:** 書く前に次のことを確かめ、どれかに当たれば何も書かずに止まる。
    -   要件 AC-01 の条件（3.6.1）。
    -   範囲の両端が、`refs/remotes/origin/main` と `HEAD` から求め直したものと同じこと。
    -   `build/` の条件（3.1）。

    書いた後、基準値をとり、ファイルの要約値をとって、受け渡しの識別子を出す。プロンプトのファイルは基準値に影響しない（3.1）。

### 3.6. `fixprguard` の `relay-*` サブコマンド（H-01・H-04）

すべてのサブコマンドは、既存のサブコマンドと同じ共通の約束に従う。`--protocol` が必須で、標準出力は 1 行の JSON である。標準エラーは 1 行の診断で、拒否した規則の名前だけを示す。終了コードは `0`・`1`・`2`・`3` である（`fixprguard_guide.md` の 4 章）。どのサブコマンドも、結果のファイルの中身、PR 本文、コミットメッセージを出力しない。

| サブコマンド | フェーズ | 役目 | 副作用 |
|---|---|---|---|
| `relay-check <PR>` | プロンプト | `<PR>` の形（このリポジトリの PR の番号か URL）と要件 AC-01 の条件を確かめ、PR の番号と head を返す | GitHub の読み取り |
| `relay-prompt` | プロンプト | 3.5 のとおりにプロンプトのファイルを書き、受け渡しの識別子を返す | GitHub の読み取り、`build/` の下のファイルの作成、基準値の記録のファイル（利用者のためのもの） |
| `relay-take <PR> <識別子>` | 結果 | 3.6.1 と 3.6.2 の検査。宣言の値、指摘の番号と場所、形の合わない指摘の番号、区切りのブロックを返す | GitHub と `git ls-remote` の読み取り |
| `relay-changes` | 結果 | git の状態を基準値と比べ、作業ツリーの変更を数え上げて、変更の集合の識別子を返す。実行関連ファイルか通常のファイルでない変更があれば、一覧を示して終了コード `3` | なし |
| `relay-finish` | 結果 | 修正のコミット（3.6.3） | 整形、build checks の書き込み、stage、commit |
| `relay-record` | 結果 | 記録のコミット（3.7） | 空の commit |
| `relay-push` | 結果 | push の直前の確かめと push（3.6.4） | `git ls-remote`、GitHub の読み取り、push |
| `relay-section` | 結果 | PR 本文の節の置き換えと、訂正の段落の追加（3.8）。`--check` のときは、確かめだけをして書かない | GitHub の読み取りと、PR 本文の書き込み |

基準値は、プロンプトのフェーズでとったものを、受け渡しの識別子から取り出して使う。`relay-take` は、手順が以後の呼び出しに渡す基準値を出力する。`/fixpr` と同じく、基準値はセッションが持ち、次の呼び出しの引数で渡す。

#### 3.6.1. `relay-take` の確かめる順（要件 AC-15・AC-16・AC-18）

-   **確かめる順:** 次の順に確かめ、最初に当たったもので止まる。どの段で止まっても、指摘を判定させず、何も書かない。

    1.  引数の形（PR の形、識別子の形）。違えば終了コード `2`。
    2.  `build/` とプロンプトのファイルと結果のファイルの種類（3.1）。ないときは `missing-file`、通常のファイルでないときは `not-regular`。
    3.  プロンプトのファイルの要約値が、識別子に含まれる要約値と同じこと（`prompt-changed`）。git を起動する前に、ファイルだけで確かめる。
    4.  git の状態を基準値と比べる。比べる順は、`fixprguard inspect` と同じである（config・info・hooks を git の設定の一覧より前に比べ、その後に監視の対象のファイル）。HEAD とブランチの違いは `head-drift` で、ほかの部分の違いは `git-state-changed` で止まる（`parts` で違った部分の名前を示す）。作業ツリーの変更は `dirty-work-tree` で止まる。
    5.  GitHub の PR を読む（要件 AC-01）。open でなければ `pr-closed`、base が `main` でなければ `base-not-main`、フォークなら `cross-repository`、チェックアウトしているブランチが PR の head のブランチでなければ `wrong-branch` で止まる。GitHub の PR の head がプロンプトの head と違えば `head-drift` で止まる。
    6.  結果のファイルの検査（3.6.2）。拒否は、規則の名前（`encoding`、`too-large`、`header`、`prompt-id`、`range`、`findings`）だけを示す。

-   **順の理由:** git の状態を、`gh` と git の多くのコマンドより前に比べる。書き換えられた hooks や config で git を起動しないためである（`fixprguard_guide.md` の 7.1）。

#### 3.6.2. 結果のファイルの形（要件 AC-17〜AC-19、H-01）

-   **宣言:** ファイルの最初の行から始まる。次の 4 項目の行を、それぞれちょうど 1 回、任意の順で並べ、`Relay-Review-End` の行で終える。

    | 行 | 値の形 |
    |---|---|
    | `Relay-Review-Model: <値>` | 1〜100 文字の印字可能な ASCII。空白を含んでよいが、空白だけでなく、先頭と末尾は空白でない。`@`、`` ` ``、`<`、`>`、`[`、`]`、`|`、`#` を含まない |
    | `Relay-Review-Family: <値>` | `Anthropic`、`Gemini`、`DeepSeek`、`OpenAI`、`Other` のどれかに、バイト単位で一致する |
    | `Relay-Review-Range: <値>` | `<40 桁の小文字の 16 進>..<40 桁の小文字の 16 進>` |
    | `Relay-Review-Prompt: <値>` | プロンプトの識別子の形（3.1） |

-   **宣言の後:** 空の行のほかに何も置かずに、`No findings.` の 1 行だけが続くか、1〜30 件の指摘が続く。
-   **指摘の区切り:** 指摘は、行の全体が `### F<n>` の行で始まる。`<n>` は 1 から順に続く 10 進の整数である。指摘の本文は、次の `### F<n>` の行かファイルの終わりまでである。
-   **指摘の欄:** 欄は、行の先頭の `<見出し>: ` で始まる。続く行は、次の欄の見出しの行か、指摘の終わりまでその欄の値に含める。見出しは次の 7 つである。

    | 見出し | 必須 | 中身（要件 AC-05・AC-06） |
    |---|---|---|
    | `Location` | 必須 | 場所（下の形） |
    | `Problem` | 必須 | 問題 |
    | `Introduced` | 必須 | この PR で入ったか（`this-pr`）、以前からあるか（`pre-existing`）。値は道具では検査しない |
    | `Harm` | 必須 | 害に至る経路と、それを止める後段の防御がないことの根拠 |
    | `Verification` | 必須 | 根拠を確かめた方法（再現・壊して確かめたこと・計算・引用した行） |
    | `Severity` | 任意 | `critical`（重大）、`medium`（中）、`minor`（軽） |
    | `Suggestion` | 任意 | 提案 |

-   **コードブロック:** 行の先頭の 3 つ以上の `` ` `` で始まる行から、同じ数以上の `` ` `` だけの行までは、コードブロックである。中の行は、指摘の区切りとも、欄の見出しとも、宣言とも、`No findings.` とも読まない。ファイルの終わりまで閉じないコードブロックは、`findings` で拒否する。
-   **場所の欄の形:** 値の全体（前後の空白を除く）が、次のどれかに当たる。どれも、空白、制御文字、ASCII でない文字、`@`、`` ` ``、`#`、`|`、`<`、`>`、`[`、`]` を含まず、200 文字以下である。

    | 種類 | 形 |
    |---|---|
    | PR 本文 | `pr-body` |
    | コミットメッセージ | `commit:<40 桁の小文字の 16 進>`。範囲のコミットでなければならない |
    | ファイルの行 | `<パス>:<行>` か `<パス>:<開始>-<終わり>`。行は 1 以上の 10 進で、開始は終わり以下 |
    | ファイル | `<パス>` |

    上から順に照らす。最後の `:` の後が行の形に合うときだけ、ファイルの行とする。パスは、`.` と `..` の要素と先頭の `/` を含まず、範囲で変わったファイルか、`HEAD` で git が追跡するファイルを指す。git が無視するファイルと、`.git` の下のファイルは当たらない。

-   **拒否と形の合わない指摘:** 宣言とファイル全体の規則の違反は、要件 AC-18 の規則の名前で、ファイルの全体を拒否する。宣言が受け付けられた後の 1 件の指摘の欄の誤りは、要件 AC-19 のとおり、その番号を形の合わない指摘として返す。
-   **出力:** 次のものを返す。
    -   宣言のモデルと系統。
    -   指摘ごとの番号と、場所の種類と値（パス、行、コミット ID）。
    -   形の合わない指摘の番号。
    -   指摘の本文を `fence` と同じ区切りのブロックで囲んだ文字列。
    -   系統の比べの結果（作成者とクロスチェックのそれぞれと、同じ・違う・比べられない。要件 AC-13）。
    -   宣言の系統が、利用者の選んだ系統と違うか。

    場所の値は形を確かめたものなので、手順はそれを PR 本文のコードスパンの中に写してよい（要件 AC-20）。

#### 3.6.3. 修正のコミット（要件 AC-24・AC-25・AC-28・AC-39）

-   **`relay-changes`:** git の状態を基準値と比べてから、作業ツリーの変更を数え上げる。比べる順は `inspect` と同じである。返すのは、変更の集合の識別子と、次の一覧である。
    -   実行関連ファイル（`fixprguard_guide.md` の 6 章の拒否リスト）に当たる変更。
    -   通常のファイルでない変更。

    一覧が空でなければ、終了コード `3` で返す。手順は、この一覧を利用者に示して確かめる。断られたときは、その修正を戻して `relay-changes` をやり直す。手順は、実行関連ファイルを変える修正を、直す前にも利用者に確かめる（要件 AC-24）。`relay-changes` は、それが守られなかったときの裏の守りである。

-   **`relay-finish`:** `--changed-set <識別子>` と `--message-file <ファイル>` をとる。集合が実行関連ファイルを含むときは、`--accept-execution <識別子>` も求める。これは、手順が利用者に確かめたことの宣言で、ないときは何もせずに止まる。順序は `finish` の (1)〜(9) と同じである（`fixprguard_guide.md` の 5 章）。build checks は `make fmt`・`make test`・`make lint` の決まった値で、`make test` が README の同期も確かめる。
-   **コミットメッセージ:** 件名は道具が決める（`fix: address relay review <プロンプトの識別子> on PR #<PR>`）。本文は、メッセージのファイルの中身で、エージェントが自分の言葉で書く。書くのは、指摘の番号と区分と確かめた方法と、あるときは訂正の行である。本文のファイルは、`finish` の本文と同じ検査（`internal/fixprguard/write.go:125`）に加えて、次のどれかを含めば、`make` の前に終了コード `2` で拒否する（要件 AC-28）。
    -   `@` と `<`、拒否するメンション。
    -   close・fix・resolve の語形（大文字と小文字を区別しない）に、issue の参照（`#<n>`、`<owner>/<repo>#<n>`、issue の URL）が続く形。
    -   `decide` が読む記録の行と、受け渡しのレビューの記録の行の接頭辞（`Local CLI review`、`Local CLI reviewed:`、`Cross-check `、`Fable `、`Merge check`、`Implementation model:`、`Relay review:`、`CodeRabbit local review:`）で始まる行。これらの記録の行を偽れないようにするためである（要件 AC-30）。

    `Editorial correction: ` で始まる行は、`requirements_process.md` の「Recording in the PR description」の訂正の行として受け付ける。

#### 3.6.4. push と書き込みの直前の確かめ（要件 AC-16）

-   **`relay-push`:** `--commit <記録のコミット>` をとり、次のことを確かめる。違えば push せずに止まり、当たった条件と、push していないコミットを示す。
    -   git の状態が基準値と同じこと（作業ツリーと監視の対象のファイルを含む）。
    -   HEAD がその記録のコミットであること。
    -   記録のコミットの親が修正のコミットで、修正のコミットの親がプロンプトの head であること。どちらも親が 1 つであること。
    -   PR が open で、base が `main` で、head が同じリポジトリにあること。
    -   GitHub の PR の head と、`git ls-remote` が示す head のブランチの OID が、どちらもプロンプトの head であること。

    すべて通れば、確かめた記録のコミットの OID を、明示した refspec で、タグとサブモジュールを伴わずに、force でなく push する（既存の `push` と同じ。`internal/fixprguard/worktree.go:655`）。

-   **`relay-section`:** 書き込みの直前に、次のことを確かめる。
    -   PR が open で、base が `main` で、head が同じリポジトリにあること。
    -   GitHub の PR の head が、`--expect-head` の値であること。手順は、push した走らせでは push したコミットを、push のない走らせではプロンプトの head を渡す。道具は、その値が、ローカルの HEAD と、プロンプトの head か基準値から続く記録のコミットのどちらかであることも確かめる。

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

-   **組み立てる者:** `relay-record` が組み立てる。範囲、識別子、種類、系統、比べの結果は、要約値を確かめ直したプロンプトのファイルの値の区画と、検査し直した結果のファイルの宣言から、道具が自分で得る。エージェントが渡すのは、区分ごとの数と、直した指摘の番号だけである。道具は、これらの数が指摘の数と合うことと、番号が結果のファイルの指摘の番号であることを確かめる。
-   **記録のコミット:** 修正のコミットの直後に、空の commit として作る。件名は `chore: record relay review <prompt-id>`、本文は記録の行だけである。修正のコミットがないときは作らない（要件 AC-25）。
-   **`decide` との関係:** 接頭辞 `Relay review: ` は、`decide` が読む記録の行の接頭辞（`internal/decide/review_records.go:325-338`）のどれとも前方一致しない。`decide` は、この行を読まない。記録のコミットは空なので、`review-records` の `coverage` モードは、見たコミットとして扱う（`internal/decide/review_records.go:41`）。`cross-check` モードは、中身のないコミットとして扱う（同 `:175-178`）。修正のコミットだけが、ローカルの CLI が見ていないコミットとして判定に入る（要件 AC-30）。この関係は、`internal/decide` のテストで固定する（3.13）。

### 3.8. PR 本文の節（要件 AC-26〜AC-28、H-08）

-   **形:** 節は `## 受け渡しのレビュー` の行で始まり、次のレベル 2 以上の見出しか、本文の終わりで終わる。節の中に、走らせごとの小見出しを置く。小見出しの行は `### <プロンプトの識別子>` で始まり、道具が書く。小見出しの本文は、エージェントが書いた節の文のファイルの中身である（要件 AC-27 の項目。下の「小見出しの本文」）。見出しの行を探すときは、コードブロックの中の行を読まない。
-   **置き換えの規則:**

    | PR 本文の状態 | 書き方 |
    |---|---|
    | 節がない | 本文の末尾に、空の行を挟んで節を足す |
    | 節が 1 つあり、同じ識別子の小見出しがない | 節の末尾に小見出しを足す |
    | 節が 1 つあり、同じ識別子の小見出しが 1 つある | その小見出しを置き換える |
    | 節が 2 つ以上ある、同じ識別子の小見出しが 2 つ以上ある | 書かずに止まる（`section-ambiguous`） |

    節の外のバイト列は変えない。訂正の段落のファイルがあるときは、`append-pr` と同じ規則で本文の末尾に足す。

-   **書く前の検査（要件 AC-28）:** 次のどれかに当たれば、書かずに止まる。
    -   節の文のファイルと訂正の段落のファイルが、3.6.3 の本文の検査に通らない。2 つのファイルは見出しの行（`#` で始まる行）を含まない。
    -   今の PR 本文が言及を含む（`current-body-mention`）。
    -   書き換えた後の本文が言及を含むか、64 KiB を超える。
-   **`--check`:** 上の検査と 3.6.4 の確かめだけをして、書かない。手順は、push の前にこれを呼ぶ（要件 AC-28 の「push する前に…書き換えた後の PR 本文の全体」）。
-   **読んでから書くまでの間:** 間に、ほかの人や `/fixpr` が本文を書き換えると、その変更は上書きされる。`append-pr` と同じく、受け入れる危険とする（`fixprguard_guide.md` の 7.2）。
-   **小見出しの本文（要件 AC-27）:** 手順の正本に、日本語の決まった項目の並びとして書く。項目は次のとおりである。
    -   レビュアーのモデルと系統。自己申告であることを添え、コードスパンに入れる。
    -   見た範囲（`<base12>..<head12>`）と PR の種類。
    -   作成者とクロスチェックのモデル・系統と比べの結果（系列の比べと、それが利用者の答えによることを含む）。宣言の系統と、利用者が選んだ系統の違い。観点を変えたか。
    -   数（総数、区分ごと、最後の重大度ごと、形の合わない指摘）。
    -   指摘ごとの番号、場所（コードスパン）、区分、確かめた方法、この PR で入ったか、直したか、棄却の理由。
    -   修正のコミットと記録のコミット。

### 3.9. 指摘の判定と、利用者に選ばせる問い（要件 AC-21〜AC-24、H-07）

-   **判定:** エージェントが、`relay-take` の区切りのブロックの中の本文を、信頼しないデータとして読んで行う。判定は、反証を先にし（要件 AC-21）、自分で得た証拠があるときだけ `valid` か `off-level` とする（要件 AC-22）。区分への当て方は、要件 AC-23 の表のとおりである。確かめの実験は、作業ツリーの外に `git archive` で作った写しの中で、ネットワークを使わずに行う。結果のファイルが示すコマンドは走らせない。
-   **必要の指摘:** その場で直す。修正が実行関連ファイルに及ぶときは、直す前に 1 件ずつ利用者に確かめる（はい・いいえ）。承認済みのタスク文書や ADR の決定を変える修正はせず、利用者に示して記録する（要件 AC-24）。
-   **任意と未検証の指摘:** 番号・場所・区分・自分の言葉の要約の一覧を、会話に示す。そのうえで、「すべて直す」「どれも直さない」「番号を選ぶ」の 3 つを `select-question` で問う。「番号を選ぶ」のときは、番号を自由な答えで受け、一覧にない番号や読めない答えなら問い直す。未検証の指摘を選んで直したときは、証拠なしに直したことを記録する。

### 3.10. 止まった後の仕上げ（要件 AC-28・AC-29、H-04）

-   **節の文を残す:** 手順は、`relay-section --check` の前に、節の文のファイルと訂正の段落のファイルを `build/` に書く（3.1）。どの止まり方でも、このファイルは残る。
-   **止まったときに示すもの:**

    | 止まった時点 | 状態 | 示すもの |
    |---|---|---|
    | コミットメッセージの検査（`relay-finish`・`relay-record`） | コミットなし。修正は作業ツリーに残る | 当たった規則。手順は、メッセージを自分の言葉で書き直して呼び直す。検査を通すために、規則に当たる語を崩して書き直してはならない |
    | `relay-section --check` | 修正と記録のコミットがあり、push していない | push していないコミット、節の文のファイルのパス、当たった規則。今の PR 本文が言及を含むときは、利用者が本文を直した後に走らせる `relay-push` と `relay-section` のコマンド |
    | `relay-push` の確かめか push の失敗 | push していない | 当たった条件、push しようとしたコミット、GitHub の PR の head を確かめること。PR 本文は書き換えない（要件 4.3） |
    | push の後の `relay-section` | push 済み | push したコミット、節の文のファイルのパス、利用者が走らせる `relay-section` のコマンド（`--expect-head` に push したコミット） |

-   **結果のフェーズをやり直さない理由:** push していないコミットがあると、ローカルの HEAD が PR の head と違う。そのため、同じ識別子の結果のフェーズは、要件 AC-01 の条件で止まる。手順は、この表のコマンドを示し、結果のフェーズのやり直しは勧めない。

### 3.11. 手順の分け方（H-10）

`relayreview.md` は、次の節に分ける。後で mk* や `/runplan` に組み込むタスクは、PR に依存しない節を共有の手順（`_lib/` の下）へ移し、PR に依存する節を呼び出し元の手順に置き換える。

| 節 | PR への依存 | 使う道具 |
|---|---|---|
| 引数と承認 | 依存する | なし |
| PR の確かめ | 依存する | `relay-check` |
| 材料と問い | 依存しない（範囲は `HEAD` と `origin/main` で決まる） | `decide relay-inputs` |
| プロンプトの書き出し | 依存しない（PR の URL を値に書くだけ） | `relay-prompt` |
| 結果の検査 | head を GitHub と比べる部分だけ依存する | `relay-take` |
| 判定と修正のコミット、記録の行 | 依存しない | `relay-changes`・`relay-finish`・`relay-record` |
| push と PR 本文の節 | 依存する | `relay-push`・`relay-section` |

道具の側では、コミットのサブコマンドと PR 本文のサブコマンドを分けて呼べる（3.6）。GitHub を読む確かめは、`relay-prompt` と `relay-take` の中で、ほかの確かめとは別の段にする。組み込むときは、その段を外す引数を足せば済む（その変更は組み込むタスクが行う）。

### 3.12. 文書の更新（要件 AC-32〜AC-40）

-   **`CLAUDE.md`:**
    -   「Claude Commands」に `/relayreview <PR> [take <識別子>]` の行を足す（要件 AC-34）。
    -   「Tool Execution Safety」に、`/mergemain` の項目と同じ形で、`/relayreview` を呼ぶことによる、その PR に限った承認を足す。挙げる操作は、要件 AC-33 のもの（`gh pr view`、`gh repo view`、`git fetch origin`、head のブランチの `git ls-remote`、head のブランチへの force でない `git push`、PR 本文の節の書き換えと訂正の段落の追加）だけである。承認しない操作も挙げる。
    -   「Declare, don't infer」に例外を 2 つ足す（要件 AC-38）。
        -   **`fixprguard` の受け渡しのレビュー:** `fixprguard` の `relay-*` が、結果のファイルと PR 本文の中身で振る舞いを選ぶ。範囲は、結果のファイルの宣言・区切り・欄・場所の形と、PR 本文の節と小見出しの見出しの行である。理由は、ほかのエージェントや人が書いた外の値で、型で表せないためである。境界は、形に合わないものを拒否し、読み替えないことである。
        -   **`decide relay-inputs`:** パスから PR の種類と周りのファイルを決め、モデルの ID を表で引く。範囲は、3.4 の表の照合と、「Model families」の表の照合である。境界は、表にない ID は `unknown` にし、推し量らないことである。
    -   「Go Idioms」の例外に、`internal/fixprguard` の節の見出しの文字列 `## 受け渡しのレビュー`（PR 本文の見出しと一致させなければならない文字列）を足す。
-   **`docs/dev/guides/review_system.md`（要件 AC-35）:** 冒頭の「扱わないもの」から試行中の手順を外す。1 章の図、2 章の表（2.6 の単独のコマンドの表に行を足す）、3 章の役割分担（新しい小節）、4 章の記録（記録の行を書くが判定に数えない）、5 章の正本と ADR の一覧に、受け渡しのレビューを加える。系統は利用者が選び、消費する利用枠は、レビュアーのハーネスのものと、2 つのフェーズを走らせるハーネスのものとする。
-   **`docs/translation_glossary.md`（要件 AC-37）:** 要件 6 章の語を足す。本書で使う「受け渡しの識別子」「プロンプトの識別子」も足す。
-   **`fixprguard_guide.md`:** 5 章に `relay-*` を、7 章に保証すること・しないこと（フェーズの間の状態の比べ、PR 本文の上書きの危険、節が落ちる危険）を、8 章に止まる種類を足す。
-   **`requirements_process.md`・`adr.md`（要件 AC-40）:** 訂正の段落の `<書いた手順>` に `/relayreview` を足す。ADR の編集上の訂正をしてよい手順に、`/relayreview` の結果のフェーズを足す。
-   **`decide` の文書:** `_lib/decide-tool.md` のサブコマンドの一覧、`dev_tools.md` の「Rule 4」の契約の置き場所の一覧、`package_reference.md` の `internal/decide` と `internal/fixprguard` の行に足す。

### 3.13. 既存のテストへの影響

-   **`cmd/fixprguard/docs_test.go`:** ガイドとコードの一致を確かめる。`relay-*` のサブコマンドと止まる種類を足すと、表を足すまで落ちうる（`TestGuideCoversStopKindsAndScope`、`TestDocumentedInvocationsParse`、`TestDocumentedProtocolMatches`）。
-   **`internal/devguard/fixpr_docs_test.go` の `TestFixprguardCallSites`:** `fixprguard` の呼び出しの場所を確かめる。`relayreview.md` の呼び出しの場所の行を足す。信頼の境界のコマンドなので、`CLAUDE.md` の「Document tests」の例外に当たる。
-   **`internal/devguard/skills_docs_test.go` の `TestSkillsMatchCommands`:** コマンドと Antigravity の入口の対応を確かめる。新しい入口で通るようにする。
-   **`internal/doctestutil/protocol_test.go`:** 文書が渡す `--protocol` の番号を確かめる。番号を上げると、`fixpr.md` と `runpr.md` の呼び出しの番号も変える。
-   **`_context.md` を読むテスト:** 新しい表を足しても、`internal/planmarker`、`internal/chief`、`internal/decide` の表の読み手のテストが通ることを確かめる。

### 3.14. 型の概略

高い水準の型だけを示す。名前は実装で変わりうる。

```go
// internal/fixprguard

// Family is the reviewer's or a model's family, one of five fixed values.
type Family string

const (
	FamilyAnthropic Family = "Anthropic"
	FamilyGemini    Family = "Gemini"
	FamilyDeepSeek  Family = "DeepSeek"
	FamilyOpenAI    Family = "OpenAI"
	FamilyOther     Family = "Other"
)

// Comparison is the result of comparing two families (Other never equals).
type Comparison int

const (
	ComparisonDifferent Comparison = iota
	ComparisonSame
	ComparisonIncomparable
)

// RelayPromptID is "relay-" followed by 16 lowercase hex digits; only
// ParseRelayPromptID and the generator construct it.
type RelayPromptID struct{ value string }

// RelayToken is the take identifier: opaque to callers, parsed only by
// ParseRelayToken.
type RelayToken struct {
	promptID     RelayPromptID
	promptDigest [32]byte
	baseline     Baseline
}

// LocationKind is the kind of a finding's location.
type LocationKind int

const (
	LocationFileLines LocationKind = iota + 1
	LocationFile
	LocationPRBody
	LocationCommit
)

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
```

## 4. エラーハンドリング設計 (Error Handling Design)

-   **止まる種類:** `relay-*` は、既存の `stop` の JSON（`fixprguard_guide.md` の 8 章）に、次の種類を足す。

    | 種類 | 意味 | サブコマンド |
    |---|---|---|
    | `pr-closed`・`base-not-main`・`cross-repository`・`wrong-branch` | 要件 AC-01 の条件 | `relay-check`・`relay-prompt`・`relay-take`・`relay-push`・`relay-section` |
    | `dirty-work-tree` | 作業ツリーの変更（既存） | `relay-check`・`relay-prompt`・`relay-take` |
    | `head-drift` | プロンプトの head と、ローカルの HEAD か GitHub の PR の head が違う | `relay-take`・`relay-push`・`relay-section` |
    | `missing-file`・`not-regular` | 受け渡しのファイルがないか、通常のファイルでない | `relay-prompt`・`relay-take`・`relay-section` |
    | `prompt-changed` | プロンプトのファイルの要約値が違う | `relay-take`・`relay-record` |
    | `git-state-changed` | 基準値と違う（既存。`parts` を示す） | `relay-take`・`relay-changes`・`relay-finish`・`relay-record`・`relay-push` |
    | `rejected` | 結果のファイルの拒否。`rule` に要件 AC-18 の規則の名前だけを示す | `relay-take`・`relay-record` |
    | `current-body-mention` | 今の PR 本文が言及を含む（既存） | `relay-section` |
    | `section-ambiguous` | 節か同じ識別子の小見出しが 2 つ以上ある | `relay-section` |
    | `body-too-large` | 書き換えた後の PR 本文が上限を超える | `relay-section` |

-   **報告の形:** どの止まり方でも、利用者には次のことを示す。
    -   当たった条件の名前。
    -   コミットと push の状態（push していないコミットがあればその ID）。
    -   次にすること。プロンプトの作り直し（`head-drift`、`prompt-changed`、`git-state-changed` のとき）か、3.10 の仕上げのコマンド。

    結果のファイルの中身と PR 本文は示さない（要件 AC-18）。
-   **エージェントの側の失敗:** 次のときも、結果のフェーズは何も書かずに止まる。
    -   `decide relay-inputs` が失敗したとき（3.2）。
    -   系統や番号の答えが読めず、問い直しても決まらないとき。

## 5. セキュリティ考慮事項 (Security Considerations)

**`docs/dev/security.md`:** N/A（要件 4.2。製品のコードを変えない）。

**脅威モデル:** 下の図の矢印 A → B は、「A の値や操作が B に届きうる」ことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    EXT["外部のレビューのスレッド<br>（記録の行・タスク文書に由来）"]
    REV["レビュアー"]
    PF[("プロンプトのファイル")]
    RF[("結果のファイル")]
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
    RF --> TAKE
    GITS --> TAKE
    PF --> TAKE
    TAKE --> AG
    AG --> WR
    WR --> GH

    class PF,RF,GITS,GH data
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
| レビュアーが hooks・config・監視の対象のファイル（`.claude/` の下、`*.go` など）を書き換え、build checks や git の起動で実行させる | 基準値を識別子で渡し、git の多くのコマンドより前に比べる（`git-state-changed`）。書き込みの各サブコマンドも比べ直す |
| レビュアーがコミットや push をして、古い範囲のレビューを新しい head に当てさせる | `head-drift` で止まる。push の直前と PR 本文の書き換えの直前にも確かめ直す |
| 結果のファイルの指示に従わせる（コマンドを走らせる、GitHub に書く） | 本文は区切りのブロックで渡し、指示に従わない（要件 AC-20）。書き込みは `fixprguard` の決まった操作だけで、承認された操作の外に出ない |
| 結果のファイルの文を GitHub に写させ、言及や issue を閉じるキーワードで通知や操作を起こす | GitHub に写すのは、形を確かめた宣言のモデル・系統と場所の値だけで、どれもコードスパンに入れる。コミットメッセージと節の文は、`@`・`<`・言及・閉じるキーワードを道具が拒否する（3.6.3・3.8） |
| 記録の行を偽り、`decide` の判定（レビュー済み、クロスチェックの記録）を通す | 修正のコミットの本文は、記録の行の接頭辞で始まる行を拒否する。受け渡しのレビューの記録の行は道具が組み立て、`decide` はそれを読まない（3.7） |
| 大きすぎるか形の崩れた結果のファイルで、道具やエージェントを止める | 1 MiB と 30 件の上限、閉じないコードブロックの拒否（3.6.2） |
| 秘密のファイルを読ませる、プロンプトに秘密を入れる | プロンプトに入るのは、リポジトリのファイルへの参照と記録の行・タスク文書の内容だけで、秘密の値は入らない。レビュアーにも結果のフェーズにも、秘密のファイルを読むことを禁じる（要件 AC-03・AC-22） |

**受け入れる危険:** 次の危険は、守りで閉じずに受け入れる。

-   **自己申告:** レビュアーのモデル・系統・見た範囲は自己申告で、確かめられない（ADR-0060 の「結果」）。
-   **作業ツリーの外の書き込み:** 基準値が比べない場所への書き込みは見つけられない。ユーザーの設定のファイル、`PATH` の上のプログラム、`fixprguard` のバイナリ自身などである。これは `fixprguard` と状態チェックが受け入れている危険と同じである（`fixprguard_guide.md` の 7.2、ADR-0050 の決定 6）。
-   **PR 本文の上書き:** PR 本文を読んでから書くまでの間の、ほかの人の編集は上書きされる（3.8）。
-   **節が落ちる:** `/fixpr` の Phase 6 や `/runpr` の通常の進め方への戻しが、節を落としうる（1.2）。

## 6. 処理フロー詳細 (Processing Flow Details)

**結果のフェーズの流れ:** 下の図の矢印は処理の順を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    S(["/relayreview PR take 識別子"]) --> T["relay-take"]
    T -->|"止まる"| STOP1["止まる<br>（何も書かない）"]
    T -->|"通る"| J["反証と判定"]
    J --> Q["任意・未検証の選択<br>実行関連の確かめ"]
    Q --> FIXQ{"直すものがあるか"}
    FIXQ -->|"ない"| SEC0["節の文を書く"]
    SEC0 --> CHK0["relay-section --check"]
    FIXQ -->|"ある"| E["直す"]
    E --> CH["relay-changes"]
    CH -->|"終了コード 3"| CONF{"利用者が認めるか"}
    CONF -->|"いいえ"| REV["その修正を戻す"]
    REV --> CH
    CONF -->|"はい"| FIN["relay-finish"]
    CH -->|"終了コード 0"| FIN
    FIN --> REC["relay-record"]
    REC --> SEC1["節の文を書く"]
    SEC1 --> CHK1["relay-section --check"]
    CHK1 -->|"止まる"| STOP2["止まる<br>（push していないコミットを示す）"]
    CHK1 -->|"通る"| PUSH["relay-push"]
    PUSH -->|"止まる"| STOP2
    PUSH -->|"通る"| WRITE["relay-section"]
    CHK0 -->|"止まる"| STOP3["止まる<br>（書いていない）"]
    CHK0 -->|"通る"| WRITE
    WRITE -->|"止まる"| STOP4["止まる<br>（仕上げのコマンドを示す）"]
    WRITE -->|"通る"| END(["報告"])

    class S,END process
    class T,FIN,REC,CH,PUSH,WRITE,CHK0,CHK1 enhanced
    class STOP1,STOP2,STOP3,STOP4 problem

    subgraph Legend["Legend"]
        L1["始まりと終わり"]
        L2["道具の呼び出し"]
        L3["止まる"]
    end
    class L1 process
    class L2 enhanced
    class L3 problem
```

-   **修正のコミットの後の build checks の失敗:** `relay-finish` が `build-checks-failed` で止まったときは、`/fixpr` と同じく、エージェントが直してから `relay-changes` からやり直す。直せないときは、修正を戻して利用者に示し、その指摘を「直さなかった」と記録する。
-   **終わりの報告（要件 AC-31）:** 区分ごとの数、直した指摘、修正のコミットと記録のコミットと push の結果、PR 本文に書いた小見出しを示す。修正のコミットがあるときは、マージの前のクロスチェックが `/runpr` で見ることも示す。

## 7. テスト戦略 (Test Strategy)

-   **`decide relay-inputs` の単体テスト:** 一時的なリポジトリに記録の行を持つコミットを作り、次のことを確かめる。
    -   範囲、作成者の記録と範囲を持たないコミット、中身のないコミットの除き方（計画書のチェックボックスと、ほかの行の変更）。
    -   クロスチェックの `run` と `not run`、`scope-in` と `must-see`、古い形の行。
    -   PR の種類、周りのファイルと上限。
    -   表にない ID の `unknown`、表の形の誤りと重なりの失敗。
-   **`decide` が受け渡しのレビューの記録の行を数えないこと:** 同じ枝に `Relay review: run …` の行を持つ空のコミットを足しても、`review-records` の各モードと `high-review` の出力が変わらないことを確かめる（ADR-0060 の「結果」）。
-   **`fixprguard relay-*` の単体テスト:** 次のものを確かめる。
    -   識別子の形と要約値の照合（`prompt-changed`）。
    -   基準値の比べ（hooks・config・監視の対象のファイルを書き換えた場合と HEAD を進めた場合）。
    -   `build/` とファイルの種類（シンボリックリンク、ディレクトリ）。
    -   結果のファイルの検査の各規則と、形の合わない指摘。規則ごとに、その規則だけが当たる入力を使い、ほかの規則が当たらないことも確かめる（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。コードブロックの中の区切りも含める。
    -   コミットメッセージの拒否（`@`、`<`、言及、閉じるキーワード、記録の行の接頭辞）。
    -   実行関連ファイルの終了コード `3` と `--accept-execution`。
    -   記録の行の組み立てと、数の照合。
    -   push の前の確かめ。
    -   節の置き換えの表のすべての行と、上限。

    GitHub は、既存のテストと同じく偽の `gh` で置き換える。
-   **文書のガード:** 3.13 のテストを更新する。手順の文の意味は、テストせず、PR のレビューで読む（`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」）。
-   **結合の確かめ:** 実装の最後の PR で、実際の PR に対して 2 つのフェーズを手で走らせ、その記録を PR 本文に残す。
-   **セキュリティのテスト:** 上の単体テストのうち、次のものが 5 章の守りのテストに当たる。
    -   基準値の比べ。
    -   要約値の照合。
    -   本文の拒否。
    -   接頭辞の拒否。
    -   `decide` が行を数えないこと。

各テストは、守る処理を壊して落ちることを確かめる（`CLAUDE.md` の「Every test must be able to fail for its stated reason」）。

## 8. 実装の優先順位 (Implementation Priorities)

**前提:** 実装は、次の 2 つが `main` に入った後に始める。

-   **タスク 0151 のマージの前のクロスチェック:** 要件 5 章による。修正のコミットを、マージの前のクロスチェックに見させるためである。
-   **タスク 0152 の `fixprguard` の基準値の変更:** `relay-*` は基準値を使うので、比べる範囲と基準値の版の変更を、先に取り込んでおく。

**順序:** 次の 3 つの PR に分ける。

1.  **`decide relay-inputs` と「Model families」の表:** main ビルド型ツールなので、ツールを先に `main` に入れる（`dev_tools.md` の「Rule 4」）。`_context.md` の表、`decide` の文書、ADR-0014 の経緯を含む。
2.  **`fixprguard` の `relay-*`:** プロトコル番号を `main` の値 + 1 にする。`fixprguard_guide.md`、既存の呼び出しの番号、ガードのテストを含む。利用者は、この PR の `/runpr` の前に、ブランチからツールを入れ直す。
3.  **`/relayreview` の手順と文書:** `relayreview.md`、Antigravity の入口、`CLAUDE.md`、`_context.md` の「Guard tool」の行、`review_system.md`、用語集、`requirements_process.md`、`adr.md`、ADR-0060 の経緯。最後に、結合の確かめを行う。

PR の境界とモデルの要件は、計画書で決める。

## 9. 将来の拡張性 (Future Extensibility)

-   **mk* や `/runplan` への組み込み:** 3.11 の分け方で、PR に依存しない節を共有の手順に移す。GitHub を読む段を外す引数を `relay-prompt` と `relay-take` に足せば、PR を作る前に走らせられる。そのときは、記録の行から PR の説明の節を書く（クロスチェックの部分レビューと同じ形）。組み込むタスクが、要件 AC-32 の正本の置き場所と ADR-0060 を変える。
-   **自動の呼び出し:** chief や staff（#928、#1280）が、プロンプトのファイルのパスをほかのペインや CLI に渡し、結果のファイルを待てば足せる。受け渡しの契約は変わらない。
-   **系統の表の追加:** 新しいモデルは、「Model families」の表に行を足すだけでよい。`decide` は `origin/main` から読むので、入れ直しは要らない。
-   **効果の分析:** 記録の行の値は決まった形なので、`git log` から PR ごとの区分の数と系統の比べを集計できる。

## 付録 A. 要件の受け入れ基準と設計の対応

| AC | 設計の節 |
|---|---|
| AC-01 | 3.5（`relay-prompt` の確かめ）、3.6（`relay-check`）、3.6.1 |
| AC-02 | 3.2、3.4、3.5 |
| AC-03〜AC-07 | 3.5、3.6.2 |
| AC-08 | 3.1、3.5 |
| AC-09 | 2.3、3.1 |
| AC-10 | 3.2、3.3 |
| AC-11 | 3.3、3.4 |
| AC-12 | 3.2（`scope-in`・`must-see`）、3.5 |
| AC-13 | 3.3、3.6.2（比べの結果）、3.8 |
| AC-14 | 3.1、3.6.1 |
| AC-15・AC-16 | 3.6.1、3.6.4 |
| AC-17〜AC-19 | 3.6.2 |
| AC-20 | 1.1、3.6.2、3.6.3、3.8 |
| AC-21〜AC-24 | 3.9、3.6.3 |
| AC-25 | 1.2（README の同期）、3.6.3、3.7 |
| AC-26・AC-27 | 3.8 |
| AC-28・AC-29 | 3.6.3、3.8、3.10 |
| AC-30 | 3.7 |
| AC-31 | 6 章 |
| AC-32 | 2.1、2.2、3.11 |
| AC-33・AC-34 | 3.12 |
| AC-35〜AC-37 | 3.12 |
| AC-38 | 3.12 |
| AC-39 | 3.6、3.6.3 |
| AC-40 | 3.12 |

## 付録 B. 設計への申し送り（design_handoff.md）の扱い

| 項目 | 扱い |
|---|---|
| H-01 | 受け渡しの検査を `fixprguard relay-take` に、読み取りを `decide relay-inputs` に置いた（1.2）。欄の見出し、宣言の終わりの印、コードブロック、場所の種類の語は 3.6.2 |
| H-02 | 識別子の形とファイルの名前は 3.1。要約値は SHA-256。プロンプトを作り直すと識別子とファイルが新しくなるので、走っている途中のレビュアーの結果は拒否されない |
| H-03 | 「Model families」の表を `_context.md` に置き、`decide` が引く。表にない ID と、同じ系統のときのレビュアーの系列は、利用者に問う（3.3） |
| H-04 | `fixprguard` を広げる（1.2）。実行関連ファイルの検出は `relay-changes` の終了コード `3` と `relay-finish` の `--accept-execution` で、build checks の前に守る（3.6.3）。止まった後の仕上げは 3.10 |
| H-05 | プロンプトのフェーズの基準値を識別子で渡し、結果のフェーズで比べて、違えば止まる（1.2、3.6.1） |
| H-06 | PR の種類と周りのファイルの規則は 3.4。プロンプトの決まった部分は道具が、観点と材料はエージェントが書く（3.5） |
| H-07 | 一覧を会話に示し、3 つの選択肢と番号の問いにする（3.9） |
| H-08 | 節と小見出しの形、置き換えの規則、上限は 3.8。節が落ちる危険と上書きの危険は受け入れる（1.2、5 章） |
| H-09 | 接頭辞は `Relay review: `、形は 3.7。記録の行は、別の空の記録のコミットに置く |
| H-10 | 手順と道具の分け方は 3.11 |
