# アーキテクチャ設計書：/fixpr を PR の振り分けの区分ごとの送り先へ送り、直接実行したときにもガードと案内を行う

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-01 |
| Review date | - |
| Reviewer | - |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。既存のファイルの内容は、commit `4a11bfe5`（`origin/main`）で確かめた。`file:line` の行番号は、この commit での行番号である。F-NNN・AC-NN は要件書の項番を、H-NN は [design_handoff.md](design_handoff.md)（以下、申し送り）の項番を指す。申し送りへの対応は 10 章に、受け入れ基準との対応は付録 A にまとめる。

本書は、要件書 6 章の用語（振り分けの区分・文書の PR・その他の PR・未解決のスレッド・プランの PR・想定外の著者のスレッド）を、要件書と同じ意味で使う。そのほかに、次の用語を使う。

-   **区分の判定パッケージ:** 新しく作る Go のパッケージ `internal/fixprroute`。PR の振り分けの区分を決める規則（F-002）を持つ唯一の場所で、`chief` と判定のツール `decide` の両方がこれを使う（3.1）。
-   **判定のツール `decide`:** タスク 0137 が作った、`origin/main` のコミットから呼び出しのたびに build して走らせる開発ツール（`cmd/decide` と `internal/decide`）。手順は起動スクリプト `.claude/commands/_lib/decide-launcher.sh` を通して呼ぶ。本タスクは、これにサブコマンド `fixpr-route` を足す（3.3）。
-   **解決した `origin/main`（C）:** 1 回の区分の判定の初めに `refs/remotes/origin/main` を解いて得た、40 桁のコミット ID。その判定で読む計画書・旧値の表・送り先の表は、すべて C から読む（決定 1、申し送り H-02）。
-   **判定するコミット（H）:** 1 回の区分の判定の初めに worktree の `HEAD` を解いて得た、40 桁のコミット ID。PR の head のコミットと一致するときだけ判定を続け、以後は ref を読み直さず、H の木だけを読む。
-   **PR の事実:** 区分の判定が GitHub から受け取る値。PR の番号・URL・head のコミット・head のブランチの名前・ベースのブランチの名前の 5 つである（3.1.2）。タイトル・説明・スレッドは含まない。
-   **スレッドの状態:** `chief` が GitHub から読む、PR のレビューのスレッドごとの解決済みかどうかの真偽値の一覧と、それから数えた未解決のスレッドの数（F-004、3.5）。
-   **`/fixpr` の提案:** `chief detail` が出力する、`/fixpr` を送れるか、送り先、区分、未解決のスレッドの数、送れないときの理由の組（3.6）。
-   **案内:** `/fixpr` を直接実行したときに示す、区分と推奨のエージェントとモデル（F-005 の AC-30〜AC-32）。
-   **ガード:** `/fixpr` を直接実行したときに、スレッドを読む前に行う、interaction limits とメンションの確かめ（F-005 の AC-30a）。
-   **直接実行:** `/fixpr` の実行のうち、`/runpr` の step 3 が「`/runpr` からの呼び出し」と明示して走らせたもの以外のすべて。人が打った `/fixpr` と、`chief` が送った `/fixpr` は、どちらも直接実行である（3.9.1）。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **区分の判定は Go の 1 か所に置く。** 区分の規則（F-002）は `internal/fixprroute` だけが持つ。`chief` はこれを直接呼び、`/fixpr` の案内は `decide fixpr-route` を通してこれを呼ぶ。決定的な判定をエージェントに任せず、テストのある Go の道具に置くという [ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定に従い、`chief` と案内で区分が食い違わないようにする（要件書 4.5）。
-   **区分は宣言された入力だけから決める。** 入力は、PR の事実、H の木、C の木の 3 つである。PR のタイトル・説明・スレッドの本文は、判定の入力の型に入れない（AC-12）。読めない入力は推し量らず、区分を決めない（AC-11）。
-   **1 回の判定は 2 つのコミット ID の上で閉じる。** 判定の初めに H と C を解き、以後は ref を読み直さない。判定の途中で `origin/main` が進んでも、ある版の計画書と別の版の送り先の表を組み合わせることはない（申し送り H-02）。
-   **送る入力の範囲は型で縛る。** `chief` が新しく送るのは `/fixpr <PR 番号>` だけである。これを `paneinput` のコマンドの種類に 1 つ足して表し、自由な文を受け取る口を作らない（AC-18）。
-   **送ることと示すことを分ける。** 作業中のコマンドの表示では `/fixpr` を読むが、自動送信とリセットの条件では、今のとおり人の入力として読む（AC-24・AC-25）。両者を 1 回の transcript の走査から、別々の値として返す（3.8）。
-   **既存の部品を使い回す。** 再利用するのは次のものである。
    -   計画書の行・フェンス・PR マーカー・実装モデル要件・旧値の読み方: `internal/planmarker`（タスク 0137）。
    -   ブランチの名前とタスクのディレクトリの名前の形: `internal/tasknaming`。
    -   JSON の厳しい読み方: `internal/strictjson`。
    -   送信の手順（pane の確かめ・`/clear`・`/model`・`/new`・送信の記録・停止）: `internal/chief` の `sendContext.sendCommand`（`internal/chief/send.go:409-443`）。
    -   pane の報告の控え: `keepPaneReport`（`internal/chief/detail.go:657-681`）。
    -   会話が消えることの判定: コンフリクトの項目の `ConversationLost` と同じ判定（`internal/chief/conflict.go:406`）。
    -   interaction limits とメンションの確かめ: `fixprguard interaction-limits` と `fixprguard mentions`（道具は変えない）。

### 1.2. 設計の際に決めたこと（2026-12-01）

以下をレビュアーと確認して決めた。

-   **決定 1. 区分の判定の置き場所（H-02）:**
    -   **決定と理由:** 区分の判定を、新しい共有のパッケージ `internal/fixprroute` に置く。`chief` はこれを直接呼ぶ。`/fixpr` の案内は、`decide` の新しいサブコマンド `fixpr-route` としてこれを呼ぶ。`decide fixpr-route` は区分と送り先の表の行の名前（`fixpr-high` など）を返し、案内は C の `_context.md` のその行からエージェントとモデルを示す。これは `/runplan` の案内（`.claude/commands/_context.md` の「PR marker conventions」の 5）と同じ形である。判定を Go の 1 か所に置けば、`chief` と案内の区分が食い違わないことをテストで守れる（要件書 4.5、ADR-0014）。`decide` は `origin/main` から毎回 build されるので、`/fixpr` を走らせるブランチの版によらず、`main` の規則で判定する。
    -   **採らなかった案:** `chief` の中だけで判定し、`/fixpr` の案内は `fixpr.md` に書いた手順をエージェントがたどる案。作る量は少ないが、2 つの判定が食い違いうるうえ、決定的な判定をエージェントに任せることになり、ADR-0014 に合わない。
    -   **ADR の判断:** [ADR-0046](../../dev/adr/0046-chief-of-staff.md) を更新する（決定 3「区分の判定を、chief と判定のツールが共有する Go のパッケージ 1 か所に置く」）。区分の判定の置き場所は、`chief` と `/fixpr` の 2 つの構成要素を縛るためである。
-   **決定 2. タスク 0137 との順序:**
    -   **決定と理由:** 本タスクの実装は、タスク 0137 の PR-4（`chief` の計画書の読み取りを `internal/planmarker` へ切り替える）がマージされてから始める。そうすれば、`chief` が `/runplan` の送り先のために読む実装モデル要件の値と、区分の判定が読む値が、同じ `planmarker` の読み方になる。0137 の PR-3 が作る `decide` の呼び出しの決まり（`.claude/commands/_lib/decide-tool.md`）も、`fixpr.md` から `decide fixpr-route` を呼ぶ前提になる。
    -   **採らなかった案:** 0137 の PR-3 の後に始める案。PR-4 と `internal/chief` の変更が重なり、しばらくは `chief` の中に 2 つの読み方が並ぶ。
    -   **ADR の判断:** ADR なし（タスク内の実装の順序であり、タスクの中で閉じるため）。
-   **決定 3. スレッドの状態を読む回数（要件書 4.1、H-03）:**
    -   **決定と理由:** `chief` は、スレッドの状態を `chief detail` で詳細を示すときと、`/fixpr` の `chief send` で送る直前の 2 回だけ読む。待ち受けのラウンドでは読まず、状況の表に未解決のスレッドの数を出さない。`/fixpr` を示すかどうかは詳細を示すときにだけ決めればよく（AC-14）、ラウンドごとに読むと、GitHub の API の呼び出しがレビュー待ちの PR の数とラウンドの数に比例して増えるためである。
    -   **採らなかった案:** 待ち受けのラウンドごとに、レビュー待ちのすべての PR について読み、状況の表に件数を出す案。
    -   **ADR の判断:** ADR なし（読む操作の種類は ADR-0046 の決定 1 と `CLAUDE.md` の承認が持ち、回数はタスクの中で閉じるため）。
-   **決定 4. `origin/main` を取り直せていることの確かめ（AC-11、H-02）:**
    -   **決定と理由:** `chief detail` と、`/fixpr` の `chief send` は、区分を決める前に、chief の worktree で `git fetch origin main` を自分で行う。失敗したら区分を決めない（`origin/main` を取り直せていない）。この操作は `/chief` の起動ですでに承認されており（`CLAUDE.md` の「Tool Execution Safety」）、人が選んで送る `/mergemain` も送る直前に同じことをしている（`internal/chief/request.go:355`）。
    -   **採らなかった案:** 待ち受けのラウンドの fetch の結果を記録に残し、`chief detail` と `chief send` がそれを読む案。記録の形が増え、記録を書いた後に別の fetch が走った場合の扱いも要る。
    -   **ADR の判断:** ADR なし（承認済みの操作を使う、タスク内の手順の選択であるため）。
-   **決定 5. `/fixpr` を直接実行したときのメンションの読み取りの失敗（H-08）:**
    -   **決定と理由:** `/fixpr` のガードは `fixprguard mentions` を 1 回だけ読み、結果が `call-failed` なら読み直さずに止まって報告する。`/runpr` は待ち受けの中で約 15 分まで読み直す（`.claude/commands/runpr.md:471-476`）が、`/fixpr` には待ち受けの繰り返しがない。止まっても、人が `/fixpr` を実行し直せば済む。
    -   **採らなかった案:** `/runpr` と同じく約 30 秒ごとに約 15 分まで読み直す案。一時的な失敗で止まりにくくなるが、`chief` が送った pane が最大 15 分止まったままになり、手順も長くなる。
    -   **ADR の判断:** ADR なし。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 1 は「`/runpr` が止まる結果のときは止まる」を持ち、読めないときに止まることはそれに含まれる。読み直すかどうかはタスクの中で閉じる。

### 1.3. なぜ今の仕組みでは足りないか

-   **`/runpr` の中の `/fixpr`:** `/runpr` は未解決のスレッドがある間、自分のセッションで `/fixpr` を走らせる（`.claude/commands/runpr.md:559-561`）。`/runpr` の送り先は区分によらず OpenCode の Flash である（`.claude/commands/_context.md:179`）ので、この経路のままでは、区分ごとのモデルで直すこと（要件書 2.1）ができない。
-   **`chief` が送れる入力:** `paneinput` のコマンドの種類は 6 つで、`/fixpr` はない（`internal/chief/paneinput/paneinput.go:92-109`）。`chief send` の `--command` も `/fixpr` を受け付けない（`internal/chief/request.go:60-68`）。
-   **送り先の表:** `chief` は送り先の表の 7 行の名前を固定で持ち、知らない行のある表を拒む（`internal/chief/routing.go:27-35,117-121`）。区分ごとの行を足すには、`chief` の読み方も変える必要がある。
-   **スレッドの状態:** `chief` が読む `gh pr view` の項目は、スレッドが解決済みかどうかを含まない（`internal/chief/detail.go:29`）。`gh pr view` はその項目を持たないので、新しい問い合わせが要る。
-   **区分の判定:** 今の「Plan PR」の判定（`.claude/commands/_context.md` の「Plan PR」）は、PR マーカーとの結びつけ（AC-06）も実装モデル要件の値も扱わない。`chief` の計画書の読み方（`internal/chief/task.go` の `ParsePlan`・`NextPR`）は `origin/main` の計画書だけを読み、head の木の `PR を作成した` の行の位置を読まない。
-   **直接実行のガード:** 単独で実行した `/fixpr` は、interaction limits もメンションも確かめない（`docs/dev/guides/fixprguard_guide.md:651`）。

### 1.4. 概念モデル

図 1-1 は、本設計の主な概念と、その間の関係を示す。矢印 A → B は「A から B が決まる」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    FACTS[("PR の事実<br>（番号・URL・head・ブランチ・ベース）")]
    HTREE[("H の木<br>（差分と計画書）")]
    CTREE[("C の木<br>（計画書と _context.md）")]
    CLASS["振り分けの区分"]
    ROW["送り先の表の fixpr の行"]
    ROUTE["送り先<br>（エージェントとモデル）"]
    THREADS[("スレッドの状態")]
    OFFER["/fixpr の提案"]
    GUIDE["案内"]

    FACTS --> CLASS
    HTREE --> CLASS
    CTREE --> CLASS
    CLASS --> ROW
    CTREE --> ROW
    ROW --> ROUTE
    ROUTE --> OFFER
    THREADS --> OFFER
    ROUTE --> GUIDE

    class FACTS,HTREE,CTREE,THREADS data
    class CLASS newpkg
    class ROW,ROUTE enhanced
    class OFFER,GUIDE enhanced
```

**凡例（図 1-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    L1[("判定に使う入力")]
    L2["新しいパッケージが決めるもの"]
    L3["本タスクで足すか変えるもの"]

    class L1 data
    class L2 newpkg
    class L3 enhanced
```

-   区分は、PR の事実・H の木・C の木だけから決まる。スレッドの状態は区分に入らず、`/fixpr` を示すかどうかだけを決める（AC-14・AC-15）。
-   区分は送り先の表の行の名前を 1 つ決め、送り先そのもの（エージェントとモデル）は C の送り先の表のその行が決める（AC-01・AC-03・AC-23）。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

図 2-1 は、構成要素と、その間の呼び出しと読み取りを示す。矢印 A → B は「A が B を呼ぶか読む」を表す。点線の矢印は、人の選択を経て起きる送信を表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CHIEFMD["/chief の定義<br>chief.md"]
    DETAIL["chief detail"]
    SEND["chief send --command fixpr"]
    THREADS["スレッドの状態の読み取り<br>internal/chief"]
    ROUTING["送り先の表の読み取り<br>internal/chief/routing.go"]
    PANEINPUT["paneinput<br>CommandFixpr・fixpr の行"]
    RUNNING["作業中のコマンドの読み取り<br>internal/chief"]
    FIXPRROUTE["区分の判定<br>internal/fixprroute"]
    PLANMARKER["internal/planmarker"]
    DECIDE["decide fixpr-route<br>internal/decide"]
    FIXPRMD["/fixpr の定義<br>fixpr.md"]
    RUNPRMD["/runpr の定義<br>runpr.md"]
    FIXPRGUARD["fixprguard<br>interaction-limits・mentions"]
    GH[("GitHub<br>gh pr view・gh api graphql")]
    GIT[("git の木<br>H と C")]
    CONTEXT[("C の _context.md<br>送り先の表")]
    PANE["作業側の pane"]

    CHIEFMD --> DETAIL
    CHIEFMD -.-> SEND
    DETAIL --> FIXPRROUTE
    DETAIL --> THREADS
    DETAIL --> ROUTING
    SEND --> FIXPRROUTE
    SEND --> THREADS
    SEND --> ROUTING
    SEND -.-> PANE
    THREADS --> GH
    DETAIL --> GH
    SEND --> GH
    ROUTING --> CONTEXT
    ROUTING --> PANEINPUT
    FIXPRROUTE --> PLANMARKER
    FIXPRROUTE --> GIT
    RUNNING --> PANEINPUT
    FIXPRMD --> FIXPRGUARD
    FIXPRMD --> DECIDE
    FIXPRMD --> CONTEXT
    DECIDE --> FIXPRROUTE
    FIXPRGUARD --> GH
    RUNPRMD --> FIXPRMD

    class CHIEFMD,DETAIL,SEND,THREADS,ROUTING,PANEINPUT,RUNNING,DECIDE,FIXPRMD,RUNPRMD enhanced
    class FIXPRROUTE newpkg
    class PLANMARKER,FIXPRGUARD,PANE process
    class GH,GIT,CONTEXT data
```

**凡例（図 2-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    L1[("外の入力")]
    L2["変えない構成要素"]
    L3["本タスクで変える構成要素"]
    L4["新しいパッケージ"]

    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

-   `chief` と `decide` は、どちらも `internal/fixprroute` を呼び、互いを呼ばない。`decide` は `internal/chief` を import しない（`decide` は呼び出しのたびに build されるので、依存を小さく保つ）。
-   `fixprguard` は変えない。`/fixpr` の定義が、`/runpr` と同じ 2 つのサブコマンドを呼ぶ形を足すだけである。

### 2.2. コンポーネント配置

| 置き場所 | 何を持つか | 新規・変更 |
|---|---|---|
| `internal/fixprroute` | 区分の型、PR の事実の型と読み方、区分の判定、区分から送り先の表の行の名前への対応、git を読む口（インタフェース） | 新規 |
| `internal/planmarker` | 計画書の `PR を作成した` の行と、その行を含む PR マーカーの番号の読み方（3.2） | 変更 |
| `internal/decide` | サブコマンド `fixpr-route` と、git を読む口の実装 | 変更 |
| `internal/chief/paneinput` | コマンドの種類 `CommandFixpr`、`/fixpr` の行の 5 つの経路の鍵、`NewFixpr` | 変更 |
| `internal/chief` | 送り先の表の 5 行の読み取り、git を読む口の実装、スレッドの状態の読み取り、`/fixpr` の提案、`/fixpr` の送信、作業中のコマンドの表示と条件の読み分け、プロトコル番号 | 変更 |
| `cmd/chief` | `send --command fixpr` の受け付け（`internal/chief` の検証を呼ぶだけ） | 変更 |
| `.claude/commands/_context.md` | 送り先の表の 5 行と、表・PR marker conventions・Plan PR の説明 | 変更 |
| `.claude/commands/fixpr.md` | 直接実行のガード（新しい Phase 0）と案内（Phase 1 の終わり）、呼び出し元の宣言、承認 | 変更 |
| `.claude/commands/runpr.md` | `/fixpr` を「`/runpr` からの呼び出し」と明示して走らせる指示 | 変更 |
| `.claude/commands/chief.md` | 詳細の示し方と `/fixpr` を送る選択肢、`--protocol` | 変更 |

### 2.3. データの流れ

`chief` の中では、区分の判定の入力と出力は次の順に流れる。

1.  `git fetch origin main` を行い、失敗したら区分を決めない（決定 4）。
2.  C（`refs/remotes/origin/main`）と H（worktree の `HEAD`）を、それぞれ 40 桁のコミット ID に解く。
3.  `gh pr view` の出力から PR の事実を作る。
4.  `internal/fixprroute` に PR の事実・C・H を渡し、区分（またはその他の PR の理由、または区分を決めない理由）を受け取る。
5.  C の `_context.md` の送り先の表を読み、区分の行から送り先を得る。
6.  スレッドの状態を読み、未解決のスレッドの数を数える。
7.  行の状態（レビュー待ちか）と pane の数と送信の停止を合わせて、`/fixpr` の提案を作る。

`/fixpr` の案内では、エージェントが `gh pr view` の出力をスクラッチパッドのファイルに書き、`decide fixpr-route` にそのファイルを渡す。`decide` は 2 と 4 を行い、区分と行の名前を出力する。エージェントは C の `_context.md` から行を引いて示す（3.9.2）。

## 3. コンポーネント設計 (Component Design)

### 3.1. 区分の判定 `internal/fixprroute`（F-002、AC-05〜AC-12、決定 1、申し送り H-02）

#### 3.1.1. 型と入口

型と入口の形を次に示す（名前は計画で確かめる）。

```go
// Class is the routing class of a PR for /fixpr. The zero value is
// ClassUnknown, which no decided reading gives and which has no row.
type Class int

const (
	ClassUnknown Class = iota
	ClassDocuments          // a documents PR
	ClassHigh               // a plan PR whose requirement is high
	ClassStandardHighReview // a plan PR whose requirement is standard+high-review
	ClassLow                // a plan PR whose requirement is low
	ClassOther              // any other PR
)

// RoutingRow returns the name of the routing-table row of c, such as
// "fixpr-high", or "" for ClassUnknown and a value outside the range.
func (c Class) RoutingRow() string

// OtherReason says why a PR is ClassOther. The zero value is OtherNone.
type OtherReason int

const (
	OtherNone           OtherReason = iota
	OtherAnotherTask                // the line is in a plan of a task the branch does not name
	OtherNoPlanOnMain               // origin/main has no plan at the line's path
	OtherNotNextMarker              // the line is not in origin/main's next marker (or the single PR was already created)
	OtherValueUnreadable            // the marker's value cannot be read
	OtherValueAbsent                // the marker has no value
	OtherNoPlanLine                 // no line and no task document changed
)

// Undecided says why no class is decided. The zero value is UndecidedNone.
type Undecided int

const (
	UndecidedNone          Undecided = iota
	UndecidedFetch                   // origin/main could not be fetched again (set by the caller)
	UndecidedPRView                  // the PR's facts could not be read (set by the caller)
	UndecidedGit                     // a git read failed
	UndecidedHeadMismatch            // HEAD is not the PR's head commit
	UndecidedBaseNotMain             // the PR's base branch is not main
	UndecidedSeveralLines            // two or more lines name the PR's URL
	UndecidedPlanUnreadable          // a plan cannot be read in its fixed form
)

// PRFacts are the PR's facts the decision reads, validated by its
// constructor; the zero value is no PR.
type PRFacts struct { /* unexported: number, url, head, headRef, baseRef */ }

// NewPRFacts validates the five facts: a PR number, a URL of the form
// https://github.com/<owner>/<repo>/pull/<number> naming the same number, a
// 40-hex head commit, a non-empty head branch name, and a base branch name.
func NewPRFacts(number int, url, head, headRef, baseRef string) (PRFacts, error)

// ParsePRView reads `gh pr view --json number,url,headRefOid,headRefName,baseRefName`
// strictly (strictjson, no unknown member) into PRFacts.
func ParsePRView(out []byte) (PRFacts, error)

// Repo is the git reading the decision needs, implemented by chief and by
// decide over their own hardened git runners. Every read names a commit by
// its ID, never a ref, so the trees read do not change during one decision.
type Repo interface {
	ResolveHead(ctx context.Context) (CommitID, error)
	MergeBase(ctx context.Context, a, b CommitID) (CommitID, error)
	// ChangedTaskDocuments reports whether base..head adds or modifies a
	// task document (status A, M, or T with rename detection off).
	ChangedPaths(ctx context.Context, base, head CommitID) ([]Change, error)
	// PlansNaming lists the plan paths under docs/tasks at rev whose text
	// holds s, by a fixed-string search; only these are read whole.
	PlansNaming(ctx context.Context, rev CommitID, s string) ([]string, error)
	// Show returns the blob at path in rev, ok false when rev has none, and
	// an error past the size cap.
	Show(ctx context.Context, rev CommitID, path string) (data []byte, ok bool, err error)
}

// Reading is what the decision found.
type Reading struct {
	Class     Class
	Other     OtherReason
	Undecided Undecided
	Task      string             // the task number of a plan PR, "" otherwise
	Target    planmarker.Target  // the marker N or single, for a plan PR
	Value     planmarker.Reading // the requirement as read from C, for a plan PR
}

// Classify decides the routing class of pr at the worktree's HEAD with
// originMain as C. It reads only through repo, never the network.
func Classify(ctx context.Context, repo Repo, pr PRFacts, originMain CommitID) Reading
```

-   **区分を決めないことの表し方:** `Reading.Undecided` が `UndecidedNone` でないとき、`Class` は `ClassUnknown` である。呼び出し元は、`ClassUnknown` から送り先を引けない（`RoutingRow` が空を返す）。区分を決めないことと、その他の PR（`ClassOther`）とは、型の上で別の値である（AC-11 の「その他の PR にもしない」）。
-   **呼び出し元が付ける理由:** `UndecidedFetch` と `UndecidedPRView` は、`Classify` を呼ぶ前に呼び出し元が決める。`Classify` を呼べないときも、呼び出し元は同じ型で理由を表し、`chief` の出力と `decide` の出力で同じ名前を使う（4.1）。
-   **番兵:** 呼び出し元の側で、`chief` は `UndecidedPRView` を `errGHOutput`（`internal/chief/detail.go:20`）と、計画書を読めないことを `errTaskDocument`（`internal/chief/task.go:28`）と結びつけて詳細の理由に書く（AC-11 の最後の段落）。`internal/fixprroute` の中のエラーは、パッケージの番兵で包み、`errors.Is` で分類できるようにする（4.2）。
-   **`CommitID`:** 40 桁の小文字の 16 進のコミット ID を表す型である。`internal/chief` にはすでに `CommitID`（`ParseCommitID`）がある。`internal/fixprroute` に置くか、両者が使える小さなパッケージに移すかは計画で決める。どちらでも、型のコンストラクタが形を確かめる。

#### 3.1.2. PR の事実

-   **読む項目:** `number`・`url`・`headRefOid`・`headRefName`・`baseRefName` の 5 つだけである。`title`・`body`・`reviews` などは型に入らない（AC-12）。
-   **URL の形:** `https://github.com/<owner>/<repo>/pull/<number>` で、`<number>` が `number` と同じでなければ拒む。この URL の全体を、計画書の行の照合に使う（3.1.3 の 3）。
-   **`chief` の読み方:** `chief` は今の `gh pr view` の項目（`internal/chief/detail.go:29`）に `baseRefName` を足し、`parsePRView` の結果から `NewPRFacts` を呼ぶ。新しい `gh` の呼び出しは足さない。
-   **`decide` の読み方:** `/fixpr` のエージェントが書いた `gh pr view --json number,url,headRefOid,headRefName,baseRefName` の出力のファイルを `ParsePRView` で読む。値をシェルの引数として渡さないので、ブランチの名前に含まれうる文字を引用する必要がない（3.3）。

#### 3.1.3. 判定の順序

図 3-1 は、`Classify` が区分を決める順序を示す。

```mermaid
flowchart TD
    Start(["PR の事実・C"]) --> Base{"ベースのブランチが<br>main か"}
    Base -->|"いいえ"| UBase["区分を決めない<br>base_not_main"]
    Base -->|"はい"| Head{"H が PR の<br>head のコミットか"}
    Head -->|"いいえ"| UHead["区分を決めない<br>head_mismatch"]
    Head -->|"はい"| Lines["H の計画書から<br>URL の行を数える"]
    Lines -->|"2 つ以上"| USev["区分を決めない<br>several_lines"]
    Lines -->|"読めない計画書"| UPlan["区分を決めない<br>plan_unreadable"]
    Lines -->|"0"| Docs{"マージベースから H までで<br>タスク文書を加えるか変えるか"}
    Docs -->|"はい"| CDocs["文書の PR"]
    Docs -->|"いいえ"| CNoLine["その他の PR<br>no_plan_line"]
    Lines -->|"1"| Task{"行の計画書が<br>ブランチのタスクのものか"}
    Task -->|"いいえ"| CTask["その他の PR<br>another_task"]
    Task -->|"はい"| Main{"C に同じ計画書があるか"}
    Main -->|"いいえ"| CMain["その他の PR<br>no_plan_on_main"]
    Main -->|"はい"| Next{"行が C の<br>次の PR マーカーの中か"}
    Next -->|"C の計画書を読めない"| UPlan
    Next -->|"いいえ"| CNext["その他の PR<br>not_next_marker"]
    Next -->|"はい"| Value{"C のその PR マーカーの<br>実装モデル要件"}
    Value -->|"high・standard+high-review・low<br>（旧値の読み替えを含む）"| CPlan["同じ名前の区分"]
    Value -->|"読めない値"| CUnr["その他の PR<br>value_unreadable"]
    Value -->|"値がない"| CAbs["その他の PR<br>value_absent"]
```

順序の各段は次のとおりである。git の読み取りがどこかで失敗したら、その時点で区分を決めない（`UndecidedGit`）。

1.  **ベースのブランチ（AC-05・AC-11）:** `baseRefName` が `main` でなければ区分を決めない。
2.  **H（AC-05・AC-11）:** `Repo.ResolveHead` で H を得て、PR の head のコミットと比べる。違えば区分を決めない。以後、H の木はコミット ID で読み、作業ツリーのコミットしていない変更は読まない。
3.  **URL の行（AC-06・AC-11）:** H の `docs/tasks/*/03_implementation_plan.md` のうち、PR の URL を含むものを固定文字列の検索で絞り（`Repo.PlansNaming`）、絞った計画書は全体を読む。全体を読んだ計画書の中で、コードフェンスの外にあり、`planmarker` の読み方で `PR を作成した` の行であり、その行の中に PR の URL の全体がある行を数える。「全体」とは、URL の後ろが数字で続かないことである（`.../pull/41` を探すとき `.../pull/410` を数えない。`.claude/commands/_context.md` の「Plan PR」の「Match」と同じ）。
    -   絞った計画書のどれかが閉じていないコードフェンスを持つか、大きさの上限（3.1.4）を超えるときは、区分を決めない（`UndecidedPlanUnreadable`）。
    -   すべての計画書を合わせて 2 つ以上あれば、区分を決めない（`UndecidedSeveralLines`）。同じ計画書の中に 2 つある場合も含む。
4.  **行がないとき（AC-08・AC-09）:** `Repo.MergeBase` で C と H のマージベース（M）を求め、`Repo.ChangedPaths` で M から H までの変更を読む。件数で切らずに、すべての変更を読む。`docs/tasks/<タスクのディレクトリ>/` の直下の `01_requirements.md`・`02_architecture.md`・`03_implementation_plan.md` のどれかを、加えるか変える変更（rename の検出を切った git の状態で `A`・`M`・`T`）があれば文書の PR、なければその他の PR（`OtherNoPlanLine`）とする。`<タスクのディレクトリ>` は `tasknaming.ParseTaskDir` の形に合うものだけを数える。消すだけの変更（`D`）は数えない。
5.  **行が 1 つのとき（AC-06・AC-07）:** 次の順に確かめる。
    1.  行のある計画書のディレクトリが、PR の head のブランチの名前が示すタスクのものか。`tasknaming.ParseBranch` でブランチの名前からタスクの番号とスラグを得て、ディレクトリの名前の番号が同じで、`_` を `-` に替えたものがスラグと同じときだけ、そのタスクのものとする。`chief` が workspace のタスクを決める規則（`internal/chief/task.go` の `branchTask`・`taskDirMatches`）と同じである。違えば `OtherAnotherTask`。
    2.  C に同じパスの計画書があるか。なければ `OtherNoPlanOnMain`。
    3.  C の計画書の PR マーカーを `planmarker` で読む。読めなければ（閉じていないコードフェンス、受け付けない見出し、番号の重なり、進み具合のチェックボックスの欠けか重なり）、区分を決めない（`UndecidedPlanUnreadable`）。
    4.  C の計画書が PR マーカーを持つとき: `PR を作成した` が未チェックの最初の PR マーカー（`chief` が次の PR として読むもの。`internal/chief/task.go` の `NextPR`）の番号 N を得る。H の計画書で、行を含む PR マーカーの番号が N でなければ `OtherNotNextMarker`。行がどの PR マーカーにも含まれないときも、未チェックの PR マーカーがないときも同じである。PR マーカーの対応は、見出しの全体ではなく、`### PR-N 作成ポイント` の番号 N で取る（申し送り H-02 の 1 つ目）。見出しの英語の要約は計画の改訂で変わりうるが、番号は PR を指す名前として変わらないためである。
    5.  C の計画書が PR マーカーを持たないとき: C の計画書に `PR を作成した` の行が 1 つもなければ（ただ 1 つの PR がまだ作られていない）、行は H の計画書のどこにあってもよい。1 つでもあれば `OtherNotNextMarker`。H の計画書に PR マーカーがあるかどうかは見ない（`runplan.md` は PR マーカーのない計画書では記録をチェックリストの節に書くが、行の位置は条件にしない。AC-06）。
    6.  値（AC-06・AC-07）: C の計画書の、そのターゲット（N か `single`）の実装モデル要件を `planmarker.ReadRequirement` で読む。旧値の表は C の `_context.md` から `planmarker.ParseOldValues` で読む。`high`・`standard+high-review`・`low` は同じ名前の区分、読めない値は `OtherValueUnreadable`、値がないときは `OtherValueAbsent` とする。

-   **ブランチの編集で選べる値（AC-10）:** 値は C から読むので、H の計画書で値を書き換えても区分は変わらない。行を H の別の PR マーカーの下に移すと、4 の確かめで `OtherNotNextMarker` になる。ブランチの編集で選べるのは、C の次の PR マーカーの値だけである。
-   **読まないもの（AC-12）:** 型に入らないので、タイトル・説明・スレッドの本文は判定に使われない。PR の head のブランチの名前は、タスクを決めるためにだけ使う。

#### 3.1.4. 読む量の上限

-   **計画書 1 つ:** 1 MiB を上限とする。`main` の最も大きい計画書は約 160 KB である（`docs/tasks/0065_adr_remaining/03_implementation_plan.md`、`4a11bfe5`）。H の木はブランチで書き換えられる信頼できない入力なので、上限を超える計画書は読み切らずに、区分を決めない（`UndecidedPlanUnreadable`）。C の計画書にも同じ上限を当てる。
-   **`_context.md`:** 1 MiB を上限とする。超えたら区分を決めない（`UndecidedGit` ではなく、旧値の表を読めないものとして `UndecidedPlanUnreadable`）。
-   **変更の一覧:** 件数の上限を置かない（AC-05 の「件数で切った一覧を使わない」）。1 行は NUL で区切ったパスなので、行の長さの上限を置かない読み方（出力を全部読んでから分ける）にする。
-   **絞り込みの結果:** URL を含む計画書の数に上限を置かない。URL の全体に一致する行の数は 2 つで判定が止まるので、数が多くても読むのは絞った計画書だけである。

#### 3.1.5. 日本語のリテラル

`PR を作成した` などの計画書の文字に一致させる日本語のリテラルは、`internal/fixprroute` に置かない。必要な読み方は `internal/planmarker` に足し（3.2）、`internal/fixprroute` はその関数を呼ぶ。`CLAUDE.md` の「Go Idioms」の `internal/planmarker` の例外の範囲に収め、新しい例外を作らないためである。

### 3.2. `internal/planmarker` に足す読み方（申し送り H-02）

区分の判定に要る、次の 2 つの読み方を `internal/planmarker` に足す。どちらも、今の `Lines`（フェンスの追跡）・`IsMarkerHeading`・`ReadCheckbox` の上に組み、PR マーカーの見出しと `PR を作成した` のチェックボックスの読み方を新しく書かない。

-   **URL を持つ `PR を作成した` の行の位置:** 計画書と URL を受け取り、コードフェンスの外で `PR を作成した` のチェックボックスであり、URL の全体を含む行を、それぞれが含まれる PR マーカーの番号（どの PR マーカーにも含まれないときはそのこと）とともに返す。閉じていないコードフェンスはエラーにする。
-   **未チェックの最初の PR マーカー:** 計画書を受け取り、PR マーカーの並びと、`PR を作成した` が未チェックの最初の PR マーカーの番号（ないときはそのこと）、PR マーカーのない計画書では `PR を作成した` の行の数を返す。計画書を決まった形で読めないとき（`chief` の `ParsePlan` が拒む形。`internal/chief/task.go:546`）はエラーにする。

0137 の PR-4 の後、`chief` の `ParsePlan` と `NextPR` は `planmarker` の上に組まれる（0137 の設計書 3.3.3）。上の 2 つ目は、それと同じ読み方を `planmarker` の公開の関数として持つもので、`chief` の `NextPR` と区分の判定が同じ PR マーカーを次の PR として読むことを、計画で 1 つの関数にまとめて保つ。まとめ方（`chief` が新しい関数を使うか、テストで一致を確かめるか）は計画で決める。

### 3.3. `decide fixpr-route`（F-005 の AC-30・AC-32、決定 1）

#### 3.3.1. 契約

| 項目 | 内容 |
|---|---|
| 呼び出し | 起動スクリプトを通して `fixpr-route <PR の事実のファイル>`。ファイルは `gh pr view <番号> --json number,url,headRefOid,headRefName,baseRefName` の出力である |
| 読むもの | 引数のファイル、`Dir` の worktree の git（H と、起動スクリプトが渡した C）。標準入力・環境の一覧・ネットワークは読まない |
| 書くもの | 標準出力と標準エラーだけ。ファイルは書かない |
| 終了コード `0` | 区分を決めたか、決めないと分かった。標準出力に結果の行を書く |
| 終了コード `1` | 契約の失敗（引数の誤り、ファイルを読めない、PR の事実の形の誤り）。標準出力に何も書かず、標準エラーに理由を書く |

標準出力の行の形は次のとおりである。行の順と綴りは計画で固める。

-   区分を決めたとき: `CLASS <区分の名前>`（`documents`・`high`・`standard+high-review`・`low`・`other`）と、`ROW <送り先の表の行の名前>`。プランの PR では、読んだ実装モデル要件を `VALUE <値>` で、旧値から読み替えたときはもとの値も書く。その他の PR では `OTHER <理由の名前>` を書く。
-   区分を決めないとき: `UNDECIDED <理由の名前>` の 1 行だけを書く。

-   **値の文字:** 読めない値は、C の計画書に書かれた文字そのものである。C の文書はレビューとマージを経た入力だが、1 行に収めるため、制御文字を見える形に置き換えて書く（`chief` の `Sanitize` と同じ考え方）。
-   **`decide` の今の契約との関係:** `decide` の今のサブコマンドと同じく、ファイルを書かず、ネットワークに接続しない（`internal/decide/decide.go:1-7`）。C は起動スクリプトが渡す値を使い、`refs/remotes/origin/main` を読み直さない（0137 の設計書 3.2.3）。区分を決めないことは結果であって失敗ではないので、終了コード `0` で返す。手順は、終了コード `1` と起動スクリプトの失敗（終了コード `2`・`3`）を「区分を判定できなかった」として示し、止まらない（AC-33）。
-   **契約の本文の置き場所:** 0137 の決定 17 に従い、サブコマンドを実装する Go のソースの冒頭の注記に置く。`docs/dev/conventions/dev_tools.md` の Rule 4 の契約の一覧（0137 の PR-3 が作る）に、この行を足す。

#### 3.3.2. git の読み方

`decide` の今の git の守り（`cmdrunner.GitHardening`・固定の環境・`GIT_NO_LAZY_FETCH=1` など。0137 の設計書 3.2.3）を、`internal/fixprroute.Repo` の実装でそのまま使う。部分クローンで足りないオブジェクトは取りに行かず、git の失敗（`UndecidedGit`）にする。

### 3.4. 送り先の表と `paneinput`（F-001、AC-01〜AC-04・AC-23、申し送り H-01）

#### 3.4.1. `_context.md` の 5 行

送り先の表（`.claude/commands/_context.md:172-180`）の `mergemain` の行の後に、次の 5 行を足す。

| Row | Command | Agent | Model |
|---|---|---|---|
| `fixpr-documents` | `/fixpr` for a documents PR | Claude Code | `opus` |
| `fixpr-high` | `/fixpr` for a plan PR of the requirement `high` | Claude Code | `opus` |
| `fixpr-standard+high-review` | `/fixpr` for a plan PR of the requirement `standard+high-review` | Claude Code | `opus` |
| `fixpr-low` | `/fixpr` for a plan PR of the requirement `low` | OpenCode | `DeepSeek V4.1 Flash 1017 OpenCode Go` |
| `fixpr-other` | `/fixpr` for any other PR | Claude Code | `opus` |

-   **行の名前（H-01）:** `/runplan` の行（`runplan-high` など）と同じく、コマンドの名前と区分の名前を `-` でつないだ形にする。区分の名前は `Class.RoutingRow` が返す名前と同じで、`chief` と `decide` は同じ関数から行の名前を得る。
-   **表の説明の直し（AC-43）:** 「`runplan.md` and `runpr.md` show them from here」に `fixpr.md` を加え、「each of the seven rows above must stay, once」を 12 行に改める。区分の定義は `_context.md` に写さず、本タスクの文書と `internal/fixprroute` の注記を指す。
-   **ほかの読み手に入らないこと（H-01）:** `ParseOldValues`（`internal/planmarker` と `internal/chief/task.go:284`）は「PR marker conventions」の節の 2 列の行だけを旧値として読み、節は `### Command routing` の見出しで終わる。送り先の表の行は 4 列なので、どの旧値の読み方にも入らない。「Harness model mapping」の読み方も、見出しと 5 列の固定の見出し行で表を探すので入らない。計画で、5 行を足した `_context.md` に対してこれらの読み方のテストを走らせて確かめる。

#### 3.4.2. `paneinput` と `chief` の読み方

-   **経路の鍵:** `RouteKey` に `/fixpr` の 5 つの鍵を足し、`RouteKeys` に表の順で加える。`ParseRouting` は今のとおり、すべての鍵の行がちょうど 1 つずつある表だけを受け付ける（`internal/chief/routing.go:99-103`）。5 行のどれかが欠けるか重なるか、エージェントかモデルが受け付ける値でない表は、今の 7 行と同じく読めない表になり、どのコマンドも送らない（AC-04）。
-   **行の名前と鍵の対応:** `routingRows`（`internal/chief/routing.go:27-35`）に 5 行を足す。名前は `fixprroute.Class.RoutingRow` から作り、`Class` から鍵への対応を `chief` の 1 か所に置く。
-   **コマンドの種類:** `CommandKind` に `CommandFixpr` を足し、`Name` は `fixpr`、引数は PR の番号とする。`NewFixpr(pr, route)` は、`route` が `/fixpr` の 5 つの鍵のどれかのときだけ `Command` を作り、それ以外は `ErrInvalid` を返す（`NewRunplan` と同じ形。`internal/chief/paneinput/paneinput.go:356-365`）。経路の鍵は区分から決め、文字からは決めない。
-   **`origin/main` から読む（AC-03）:** `chief` は送り先の表を今のとおり `origin/main` から読む（`internal/chief/routing.go:164-170`）。`/fixpr` の判定では、決定 4 の fetch の後に解いた C から表を読み、判定と同じ版を使う（2.3）。

### 3.5. スレッドの状態の読み取り（F-004、AC-26〜AC-29、決定 3、申し送り H-03）

#### 3.5.1. 問い合わせ

`chief` は次の 1 つの GraphQL の問い合わせだけでスレッドの状態を読む。問い合わせは読み取りだけで、mutation を含まない。

```graphql
query($owner: String!, $repo: String!, $n: Int!, $after: String) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $n) {
      reviewThreads(first: 100, after: $after) {
        nodes { isResolved }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}
```

-   **呼び方:** `gh api graphql -F owner={owner} -F repo={repo} -F n=<PR 番号> -f query=<上の問い合わせ>` で、2 ページ目からは `-f after=<前のページの endCursor>` を足す。`gh` は chief の worktree で走らせ、`{owner}` と `{repo}` は今の issue の読み取り（`internal/chief/issue.go:74-80`）と同じく `gh` がリモートから埋める。
-   **カーソルの渡し方:** `endCursor` は GitHub が返した信頼できない文字列なので、`-F` ではなく `-f` で渡す。`-F` は `@` で始まる値をファイルとして読み、数字や `true` を型に変えるが、`-f` は文字列としてそのまま渡す。加えて、カーソルは印字できる ASCII で空白を含まず、1 KiB 以下のものだけを受け付け、それ以外はスレッドの状態を読めないものとする。`gh` はシェルを通さずに引数の配列で呼ぶ。
-   **求める要素:** スレッドごとに `isResolved` だけを求め、著者・本文・パス・行・URL は求めない（AC-26・AC-27）。

#### 3.5.2. 応答の読み方（AC-28）

-   **形:** 1 ページの応答は `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[...],"pageInfo":{...}}}}}}` だけを受け付ける。`strictjson` で読み、各オブジェクトは宣言した要素だけを持つこと（`CollectOnly`）、要素が 1 回ずつ現れることを確かめる。`errors` の要素がある応答、`pullRequest` が `null` の応答は、読めないものとする。
-   **型:** `isResolved` と `hasNextPage` は真偽値である。`endCursor` は、`hasNextPage` が真のときは空でない文字列、偽のときは `null` か文字列である。それ以外（`null` の `isResolved`、数の `hasNextPage` など）は拒む。
-   **拒む入力:** 有効でない UTF-8、対になっていないサロゲートのエスケープ、末尾に続くデータ、要素の重複・欠け・型の違いは、`strictjson` の読み方で拒む（`internal/strictjson/strictjson.go:72-74`）。補正も部分受理もせず、`errGHOutput` で包む。
-   **大きさ:** 1 ページの応答は 64 KiB を上限とする（今の issue の読み取りの上限 `issueResponseMax` と同じ。`internal/chief/issue.go:52-55`）。100 件の `{"isResolved":false}` は 2 KiB ほどなので、上限は形の外れた応答だけを拒む。1 ページの `nodes` が 100 件を超えるときも拒む。

#### 3.5.3. ページと数え方（AC-29）

-   **ページの数の上限:** 20 ページ（2000 スレッド）とする。`fixprguard list` の上限（`internal/fixprguard/threads.go:17-24` の `maxListThreads`）と同じで、それより多いスレッドの PR では、`/fixpr` も `/runpr` もすべてを処理できないためである。上限までに `hasNextPage` が偽にならなければ、読めないものとする。
-   **同じカーソル:** 前のページと同じ `endCursor` が返ったときは、読めないものとする（同じページを読み続けないため）。
-   **数え方:** すべてのページを読み終えてから、`isResolved` が偽のものを数える。途中のページで読めなくなったら、それまでの数を使わない。
-   **出力:** スレッドの状態から出力に含めるのは、未解決のスレッドの数と、読めたかどうか（読めないときは理由の種類）だけである（AC-27）。

#### 3.5.4. 読む場所

`chief detail` と、`/fixpr` の `chief send` の 2 か所だけで読む（決定 3）。`snapshot`・`tick`・`wait` は読まない。`internal/chief/network_test.go` の、サブコマンドごとに走らせてよい外のコマンドの一覧のテスト（`TestDetailAndSendRunOnlyReadsInTheRightPlaces` など）を改め、`detail` と `send` だけがこの問い合わせを走らせ、ほかのサブコマンドが走らせないことを確かめる。

### 3.6. `chief detail` の `/fixpr` の提案（F-003 の AC-13〜AC-16・AC-20、申し送り H-07）

#### 3.6.1. 集める順

`Detail`（`internal/chief/request.go:616`）は、今の処理の前に、決定 4 の fetch と C の解決を行い、送り先の表を C から読む。`/runpr` の提案も、この表から作る（1 回の詳細で読む送り先の表を 1 つにするため）。そのうえで、今の `CollectDetail` に次を加える。

1.  PR の事実を作る（`gh pr view` の出力に `baseRefName` を足す。3.1.2）。
2.  `fixprroute.Classify` で区分を決める。fetch に失敗していれば `UndecidedFetch`、`gh pr view` を読めなければ `UndecidedPRView` とする。
3.  区分が決まれば、C の送り先の表のその行から送り先を得る。
4.  スレッドの状態を読む（3.5）。
5.  行の状態を、`chief send` と同じ読み方で作り直す（`readWorkspace` と `classifyWorkspace`。`internal/chief/request.go:255-263`）。レビュー待ちか（どのエージェントも作業中でも質問で止まってもおらず、PR がコンフリクトでない）を、この行の状態で決める。
6.  送り先のエージェントの pane の数（ちょうど 1 つか）と、workspace の送信の停止を読む。
7.  Claude Code の送り先では、会話が消えるかを、コンフリクトの項目と同じ判定（3.8 の条件の側の `LaterInput` が `LaterInputAfter` か `LaterInputNoTaskInput`。`internal/chief/conflict.go:406`）で決める。
8.  以上から `/fixpr` の提案を作る。

#### 3.6.2. 提案を示す条件

次のすべてを満たすときだけ、提案を送れるものにする（AC-14）。満たさないときは、満たさない条件を理由として提案に入れる（AC-15・AC-16）。

| 条件 | 満たさないときの理由 |
|---|---|
| 区分と送り先が決まる | 区分を決めない理由（4.1）、または送り先の表を読めない |
| スレッドの状態を読める | スレッドの状態を読めない |
| 未解決のスレッドが 1 つ以上ある | 未解決のスレッドがない |
| 行がレビュー待ちである | 行の状態（作業中・質問で停止・コンフリクトなど） |
| workspace に送り先のエージェントの pane がちょうど 1 つある | pane がない、または 2 つ以上ある |
| workspace への送信が止まっていない | 送信が止まっている |

-   区分が決まらないときも、未解決のスレッドの数と、読めなかったものを示す。どれか 1 つの条件を満たさないときに、ほかの項目の読み取りをやめない（今の詳細と同じく、読めた項目は示す）。
-   区分と送り先は、提案を送れないときにも示す（AC-13）。人が送り先の正しさを確かめられるようにするためである。

#### 3.6.3. 項目の ID

提案には、項目の ID を付ける。ID は、workspace、PR の番号、PR の head のコミット、区分、送り先のエージェントとモデルから作る（今の `itemID` の作り方。`internal/chief/conflict.go:379-381` と同じ形）。未解決のスレッドの数は ID に入れない。`chief send` は、作り直した提案の ID が人の選んだ ID と同じときだけ送る（3.7）。ID は今の項目の ID と同じく、中身を読み取れない値であり、`/chief` の定義は渡すだけで読まない。

#### 3.6.4. 出力

`DetailOutput`（`docs/dev/chief_architecture.md` の 5.4.20）に、`fixpr` の項目（`FixprOutput`、null あり）を足す。項目の名前と型は計画で固める。持つものは次のとおりである。

| 持つもの | 意味 | 定義の使い方 |
|---|---|---|
| 区分 | `documents`・`high`・`standard+high-review`・`low`・`other`、または区分を決めないこと | 示す |
| 読んだ値 | プランの PR の実装モデル要件。旧値から読み替えたときはもとの値、読めない値はその文字（無害化してある）、値がないときはそのこと | 示す |
| その他の PR の理由 | `OtherReason` の名前 | 示す |
| 区分を決めない理由 | `Undecided` の名前 | 示す |
| 未解決のスレッドの数 | 数。読めないときは null | 示す |
| スレッドの状態を読めない理由 | 理由の種類 | 示す |
| 提案 | `NextOutput`（5.4.6）と同じ項目（コマンド・`request`・`sendable`・エージェント・モデル・`problem`）に、項目の `id` と、会話が消えるか（`conversation_lost`）を足したもの | `sendable` で分岐し、`id` を渡す |

-   `NextOutput` の `request` の値の集合に `fixpr` を足す（`docs/dev/chief_architecture.md` の 5.4.6）。
-   外から来た文字列（読めない値の文字、モデルの名前）は、今の出力と同じく無害化して入れる。

### 3.7. `chief send --command fixpr`（F-003 の AC-17〜AC-23）

#### 3.7.1. 引数

-   `--command fixpr` と `--item <項目の ID>` を必須とし、`--pr` と `--issue` は受け付けない。`mergemain` と同じ形である（`internal/chief/request.go:120-130`）。PR は workspace の行の開いている PR で、引数で受け取らない。
-   `ParseSendRequest` の受け付ける値の集合（`requestKinds`）に `fixpr` を足す。

#### 3.7.2. 送る前の確かめの順

`Send`（`internal/chief/request.go:228`）は、`RequestFixpr` のとき、人が選んで送る `/mergemain`（`mergemainSend.send`。`internal/chief/request.go:331-397`）と同じ形の別の経路を通る。workspace の排他を持ったまま、次の順に確かめる。どれかに当たれば何も送らず、その理由を `NotSentConditions` などで返す（AC-17）。

1.  決定 4 の fetch を行い、C を解き、C から送り先の表を読む。
2.  行を作り直し、行がレビュー待ちで、開いている PR があることを確かめる。PR が開いていない（閉じられたかマージされた）ときは送らない。
3.  `gh pr view` を読み直し、PR の事実を作る。
4.  `fixprroute.Classify` で区分を決め直し、送り先を引く。
5.  スレッドの状態を読み直す。未解決のスレッドがない、または読めないときは送らない。数が 1 つ以上のまま変わっただけでは止めない。
6.  workspace の pane と送信の停止を読み直す（AC-14 の条件）。
7.  2〜6 から提案を作り直し、その ID が人の選んだ ID と同じことを確かめる。PR の head のコミット、区分、送り先のどれかが変わっていれば、ID が変わるので送らない。
8.  Claude Code の送り先では、pane の報告の控えを作れるだけ作る（`keepPaneReport`。控えを作れなくても送る。`/mergemain` と同じ。`internal/chief/request.go:392-394`）。
9.  `sendCommand`（`internal/chief/send.go:409-443`）で送る。Claude Code の pane には `/clear`・`/model`・`/fixpr <PR 番号>` を、モデルが切り替わったことを確かめてから送り、OpenCode の pane にはモデルが合っていることを確かめて `/new`・`/fixpr <PR 番号>` を送る（AC-19・AC-23）。

-   **送るもの（AC-18）:** `paneinput.NewFixpr` が作る `/fixpr <PR 番号>` だけで、番号は作り直した行の PR の番号である。スレッドの ID・指紋・自由な文は、型に入らないので送れない。
-   **送れたかが分からない送信（AC-21）:** `sendCommand` の今の扱い（入力の後の失敗は送り直さず、workspace の送信を止める）のままである。
-   **送った後:** `/runpr` の後のような pane のリセットはしない（`resetMaker` は `/runpr` の後だけ。`internal/chief/request.go:299-301`）。
-   **送信の記録:** 送信の始めの記録に、コマンドの種類 `fixpr` と引数の PR 番号を書く（`buildSendRecord`。`internal/chief/send.go:448-474`）。OpenCode の pane の作業中のコマンドは、この記録から読む（3.8）。

#### 3.7.3. 自動送信に入らないこと（AC-22）

マージの後の自動送信は、計画書の次のコマンド（`TaskNextKind`。`internal/chief/state.go:74-92`）だけを送り、マージコンフリクトの解消の自動送信は `/mergemain` だけを送る。どちらも `/fixpr` を作る経路を持たないので、変えない。計画で、2 つの自動送信が `CommandFixpr` を作らないことをテストで確かめる。

### 3.8. 作業中のコマンドと、自動送信とリセットの条件（F-003 の AC-24・AC-25、申し送り H-06）

#### 3.8.1. 今の読み方

`readRunningCommand`（`internal/chief/screen_transcript.go:335-359`）は、transcript の人の入力を 1 回走査し、`taskCommandOf`（`:363-376`）が `paneinput.ParseCommandKind` で読める入力を「タスクのコマンド」として、次の 2 つを返す。

-   表示する作業中のコマンド（`RunningCommand`）。
-   最後のタスクのコマンドの後に人の入力があるか（`LaterInput`）。これは、作業中の表示の `＋指示` と、マージコンフリクトの解消の自動送信の条件（`conflictRecordConditions`。`internal/chief/conflict.go:292-305`）と、会話が消えることの判定（`:406`）に使われる。

`CommandFixpr` を足すと `ParseCommandKind` が `fixpr` を読むようになり、そのままでは `/fixpr` が「タスクのコマンド」になる。すると `/fixpr` の後の pane で `LaterInput` が `LaterInputNone` になり、AC-25 の 2 つ目（マージコンフリクトの解消の `/mergemain` を自動では送らない）を満たさなくなる。

#### 3.8.2. 読み分け

-   **2 つの集合を型で分ける:** `CommandKind` に、そのコマンドが「条件のタスクのコマンド」（今の 6 つ）かどうかを返す関数を足す。`/fixpr` は表示のためのコマンドで、条件のタスクのコマンドではない。文字ではなく種類で決める。
-   **1 回の走査から 2 つの値を返す:** `readRunningCommand` は、同じ走査の中で次を求めて返す。
    -   表示の側: 最後の表示のコマンド（7 つのどれか）と、その後に人の入力があるか。作業中の表示（`RunningShown` の `Command` と `Later`）はこちらを使う。`/fixpr` の後に何も打っていなければ `＋指示` は付かない。
    -   条件の側: 最後の条件のタスクのコマンド（6 つのどれか）の後に人の入力があるか（`LaterInput`）。`/fixpr` は人の入力として数える。自動送信の条件と会話が消えることの判定は、今のとおりこちらを使う。
-   **リセットの条件:** `/runpr` の後のリセットは、人が最後に入力した行が PR を作ったコマンドかを名前で比べる（`internal/chief/reset.go:55-65`）。`/fixpr` は PR を作ったコマンドの名前に一致しないので、人が最後に入力した行が `/fixpr` の pane は今のとおり空にされず、選択肢としても示されない（`other_input`）。読み方は変えない。
-   **OpenCode の pane:** 作業中のコマンドは、chief がその pane へ最後に送ったコマンドの記録から読む（`lastSentCommand`。`internal/chief/running.go:152-171`）。記録の種類を `ParseCommandKind` で読むので、`CommandFixpr` を足せば `/fixpr` を示す（AC-24）。OpenCode の pane には人の入力の記録がないので、条件の側は変わらない。
-   **引数:** `validRunningArg`（`internal/chief/running.go:51-64`）で、`/fixpr` の引数を PR 番号として確かめる。番号の形でない引数は今の 6 つと同じく落とす。
-   **状態の詳細:** `progressOf`（`internal/chief/position.go:294-310`）は、知らない種類を `ProgressCreating`（作成中）に落とす。`/fixpr` は PR を作るコマンドではないので、`CommandFixpr` を `ProgressRunning`（実行中）に対応させる case を足す。状況の表の語は「作業中」のままで、新しい日本語の語は足さない。
-   **transcript の標本:** 人がコマンドを打った行の形は、コマンドの名前によらず今の標本（`internal/chief/testdata/transcript/claude-running-command.jsonl` など）と同じである。読み方の形を広げないので、新しい標本は要らない。テストの入力は、今の標本のコマンドの名前を替えた断片で作る。実画面で `/fixpr` の行を確かめることは、実装の PR の実地の確かめ（7.4）で行う。

### 3.9. `/fixpr` の直接実行のガードと案内（F-005、AC-30a〜AC-34、決定 5、申し送り H-04・H-08）

#### 3.9.1. 呼び出し元の宣言（H-04）

-   `fixpr.md` に「Caller」の段落を足す。ガード（Phase 0）と案内を省くのは、`runpr.md` の step 3 が、その 1 回の実行について「`/runpr` から呼んでいる」と明示して `fixpr.md` を走らせたときだけである。
-   その明示は、その 1 回の `fixpr.md` の実行にだけ効き、終わると効力を失う。同じセッションで前に `/runpr` を実行していても、明示のない実行は直接実行である（AC-30b）。
-   明示は `/fixpr` の引数には置かない。引数で省けるなら、人や `chief` が打つ `/fixpr` でもガードを省けてしまうためである。`/fixpr` の引数（PR 番号）は変えない。
-   `runpr.md` の step 3 の「run `.claude/commands/fixpr.md` for `<number>`」（`.claude/commands/runpr.md:559-561`）に、この明示を添える指示を足す。`runpr.md` の差分はこれに限る（AC-38）。

#### 3.9.2. 新しい Phase 0 と案内の位置

`fixpr.md` の手順を次のように変える。直接実行でないときは、Phase 0 と案内をどちらも飛ばし、今の手順と同じになる。

| 位置 | 何をするか | 止まるか |
|---|---|---|
| Phase 0（新、Phase 1 の前） | PR を解く。ガードの 2 つの確かめを行う | ガードが止まる結果なら止まる |
| Phase 1（今のまま） | `git fetch origin main`、`fixprguard begin`、PR の種類 | 今のまま |
| Phase 1 の終わり（新） | 案内を示す | 止まらない |
| Phase 2 以後 | 今のまま | 今のまま |

-   **Phase 0 の順:**
    1.  `gh pr view [<番号>] --json number,url,headRefOid,headRefName,baseRefName` を、スクラッチパッドのファイルに書く。引数がないときは今の `begin` と同じく、今のブランチの PR を解く。PR の番号は、この出力から `--jq .number` で読む。読めなければ止まる（ガードを確かめられないため）。
    2.  `fixprguard interaction-limits --protocol 9 <番号>` を 1 回読む。結果の扱いは `runpr.md` の step 1 の表（`.claude/commands/runpr.md:244-262`）と同じで、`fixpr.md` は表を写さず、その表を名前で参照する。`/runpr` が止まる状態（制限なし・弱い・確かめられない・制限より前の PR）では止まる。
    3.  `fixprguard mentions --protocol 9 --observed-bot … --request … <番号>` を 1 回読む。`--observed-bot` と `--request` の作り方、`byUser`・`byBot` の扱いは `runpr.md` の step 3 の「Reading the PR」と「Mentions by other accounts」（`.claude/commands/runpr.md:444-496`）を名前で参照する。違うのは、`call-failed` を読み直さずに止まること（決定 5）だけである。利用者以外の人のメンションがあれば、`url` だけを示して止まる。`byBot` のメンションは、`/runpr` と同じく `select-question` で続けるかを尋ねる。
    4.  止まるときは、スレッドを読まず（`begin` を呼ばず）、何も直さず、返信もせず、理由を示す（AC-30a）。
-   **案内の順（Phase 1 の終わり、Phase 2 の前）:**
    1.  `git rev-parse --verify 'refs/remotes/origin/main^{commit}'` で C を得る（Phase 1 の fetch の後）。
    2.  起動スクリプトで `decide fixpr-route <Phase 0 のファイル>` を走らせる。呼び出しの形は `_lib/decide-tool.md`（0137 の PR-3）に従う。
    3.  区分を決めたときは、`git show <C>:.claude/commands/_context.md` の送り先の表から `ROW` の行を引き、エージェントとモデルを示す。行が見つからないか、表を読めないときは、その旨を示す（AC-32）。
    4.  プランの PR では、読んだ値を示す。区分を決めないときは、理由を示す。`decide` が失敗したとき（終了コード `1`・`2`・`3`）は、区分を判定できなかったことを示す。
    5.  セッションのモデルとの照らし合わせ（AC-31）は次のとおりである。
        -   **Claude Code:** 推奨のモデル（`opus` など）と、セッションのモデルの ID を、`_context.md` の「Harness model mapping」の、`Harness` が `Claude Code` で `Model` がそのモデルの行の照合パターンで比べ、合っているかを示す。照合のしかたは `harness-claude.md` の「pinned-worker」の照合と同じ（正規表現にしない）である。
        -   **OpenCode:** 確かめられないことを示す。
        -   **Antigravity:** 送り先の表に行がないので、「Harness model mapping」の `Antigravity` の行のモデルを推奨として示す。区分が `low` のときは `low` の役割、ほかの区分のときは `high` の役割の行である（`/runplan` の案内と同じ。`.claude/commands/_context.md` の「PR marker conventions」の 5）。確かめられないことも示す。
    6.  どの結果でも止まらず、Phase 2 へ進む。処理するスレッド・トリアージ・修正・push・返信は、案内がないときと同じである（AC-33）。
-   **案内を Phase 1 の後に置く理由:** 区分の判定は、Phase 1 の `git fetch origin main` の後の C を使える。Phase 1 の fetch が失敗すると今の手順は止まるので、案内のために別の fetch を足さない。トリアージ（Phase 2）の前なので、AC-30 の「トリアージと修正の前に」を満たす。
-   **`begin` の作業ツリーの確かめとの関係:** Phase 0 のファイルはスクラッチパッドに書くので、`begin` の「作業ツリーに変更がない」の確かめ（`.claude/commands/fixpr.md:366-367`）を妨げない。

#### 3.9.3. 承認（AC-37）

`fixpr.md` の「Authorization」（`.claude/commands/fixpr.md:119-137`）に、直接実行のときに Phase 0 が行う 3 つの読み取りを加える。`gh pr view`（このセッションが走らせ、PR の 5 つの項目を読む）、`fixprguard interaction-limits` と `fixprguard mentions`（`fixprguard` が GitHub の API を読む）である。`decide fixpr-route` はネットワークに接続しないので、承認に加えない。

### 3.10. プロトコル番号（申し送り H-05）

-   **`chief`:** 上げる。`origin/main` の値に 1 を足す（`CLAUDE.md` の「Protocol numbers」）。`send --command` の受け付ける値に `fixpr` を足し、`DetailOutput` に項目を足し、`NextOutput` の `request` の値の集合を広げ、pane へ送る条件を変えるためである。`docs/dev/chief_architecture.md` の 4.5 の表の「出力の JSON に項目を足す」と「既存のフラグに値の集合を足す」（`detail` の出力が古い定義の呼び出しにも現れるので、4.3 の条件 (3) が成り立たない）と、「副作用の条件」に当たる。変える場所は、`internal/chief/records.go:29` の `Protocol`、`chief.md` のすべての `--protocol`、`docs/dev/guides/chief_guide.md` の 2 章の値の表である（`docs/dev/chief_architecture.md` の 4.7）。
-   **`fixprguard`:** 上げない。道具は変えず、`fixpr.md` が今のサブコマンドを今の `--protocol 9` で呼ぶ形を足すだけである。
-   **`decide`:** プロトコル番号を持たない。呼び出しのたびに `origin/main` から build されるので、手順と道具の版は同じコミットにそろう（0137 の設計書 3.2）。
-   **入れ直しまでの間:** 表を変える PR がマージされた後、入れ直す前の古い `chief` は、知らない 5 行のある表を読めず、どのコマンドも送らない（要件書 4.4）。安全側に倒れる。PR の説明と最終の報告で、`make install-chief` の入れ直しを案内する。

### 3.11. 文書と ADR（F-007、AC-39〜AC-43）

| 文書 | 直すこと |
|---|---|
| ADR-0042・ADR-0046・ADR-0015 | 要件書の決定は要件書の PR（#1254）ですでに入っている。本 PR は ADR-0046 に決定 3（区分の判定の置き場所）を足す（1.2 の決定 1） |
| `CLAUDE.md` の「Tool Execution Safety」の `/chief` の項 | 読み取りだけの操作に、スレッドの状態を読む `gh api graphql` の 1 つの問い合わせ（`reviewThreads` の `isResolved` とページの情報）を加える（AC-41） |
| `CLAUDE.md` の「Declare, don't infer」 | `internal/fixprroute` の例外を、範囲・理由・境界とともに加える（5.4、AC-41） |
| `CLAUDE.md` の「Claude Commands」 | `/fixpr` の行に、直接実行のガードと案内を加える |
| `docs/dev/chief_architecture.md` | 信頼する入力の段落（PR の head の木を信頼できない入力として読むこと、選べる値は C の次の PR マーカーの値だけであること、残る危険）、3.5 の判定の表（`/fixpr` の提案と送信）、5.1 の `send` の行、5.4.6・5.4.20 と新しい `FixprOutput`（AC-42） |
| `.claude/commands/chief.md` | 詳細の示し方（区分・値・送り先・未解決のスレッドの数・読めなかったもの）、レビュー待ちの項目の選択肢に「`/fixpr` を送る」（4 つの選択肢）、`chief send --command fixpr --item` の呼び方、`--protocol` |
| `docs/dev/guides/chief_guide.md` | レビュー待ちの項目の流れ、作業中のコマンドの一覧に `/fixpr`、ネットワークの操作の一覧（AC-41・AC-42）、2 章の値の表 |
| `docs/dev/guides/fixprguard_guide.md` | 7.2.6 の「`/fixpr` を単独で実行したときは止まらず」を、直接実行の `/fixpr` も止まることに改める（AC-42） |
| `.claude/commands/_context.md` | 送り先の表の 5 行と説明、「PR marker conventions」の 1（値を読むものに `internal/fixprroute`）と 5（読み方ごとの `/fixpr` の行の列）、「Plan PR」（区分の判定が使う木：worktree の `HEAD` が PR の head と一致するときの H）（AC-43） |
| `docs/dev/conventions/package_reference.md` | `internal/fixprroute` の行を足し、`internal/decide`・`internal/planmarker` の行を直す |
| `docs/dev/conventions/dev_tools.md` | Rule 4 の `decide` の契約の一覧に `fixpr-route` を足す（3.3.1） |

-   **`_context.md` の「PR marker conventions」の 5:** 読み方ごとの表に `/fixpr` の行の列を足す。`high` → `fixpr-high`、`standard+high-review` → `fixpr-standard+high-review`、`low` → `fixpr-low`、読めない値と値がない → `fixpr-other`。この節は `_lib/high-review-decision.sh` と `decide` が旧値の表として読む節の中にあるので、足す列が旧値の行の形（2 列）にならないことを、計画で 3.4.1 と同じテストで確かめる。

### 3.12. 既存のテストへの影響

| テスト | 変わること |
|---|---|
| `internal/chief/routing_test.go` | 表の行が 12 行になる。5 行のそれぞれの欠け・重なり・受け付けない値の表を拒むことを足す（AC-04） |
| `internal/chief/snapshot_test.go` | 本物の `_context.md` を読むテストは、12 行の表を読む |
| `internal/chief/paneinput/paneinput_test.go` | `CommandFixpr`・`NewFixpr`・`/fixpr` の経路の鍵 |
| `internal/chief/running_test.go`・`screen_transcript` のテスト | `/fixpr` の表示と、条件の側で人の入力として読むこと（AC-24・AC-25） |
| `internal/chief/conflict_test.go`・`conflict_manual_test.go` | `/fixpr` の後の pane で、自動送信が `other_input`（後の入力）で止まり、人が選ぶ `/mergemain` に会話が消えることを添えること |
| `internal/chief/position_test.go` | `/fixpr` の状態の詳細が実行中であること |
| `internal/chief/detail_test.go` | `gh pr view` の項目に `baseRefName` が加わる。`/fixpr` の提案 |
| `internal/chief/send_test.go` | `fixpr` の送信と、送る直前の確かめ（AC-17） |
| `internal/chief/network_test.go` | `detail` と `send` の外のコマンドに、`git fetch origin main` とスレッドの状態の問い合わせが加わる |
| `cmd/chief/main_test.go`・`docs_test.go` | `send --command fixpr --item` の受け付けと使い方の誤り、文書のプロトコル番号、`chief.md` の呼び出しの形 |
| `cmd/fixprguard/docs_test.go`（`TestDocumentedInvocationsParse` など） | `fixpr.md` に足す `interaction-limits` と `mentions` の呼び出しも、決まった形で書かれていることを確かめる |
| `internal/decide` のテスト | `fixpr-route` の契約 |

### 3.13. コンポーネントの責務（新しく作るファイルと変えるファイル）

| ファイル | 責務 |
|---|---|
| `internal/fixprroute/`（新） | 区分・その他の PR の理由・区分を決めない理由の型、PR の事実の型と `gh pr view` の読み方、`Repo` のインタフェース、`Classify`、区分から送り先の表の行の名前への対応 |
| `internal/planmarker/planmarker.go` | URL を持つ `PR を作成した` の行とその PR マーカーの番号、未チェックの最初の PR マーカー（3.2） |
| `internal/decide/`（`fixpr_route.go` など） | サブコマンド `fixpr-route`、`Repo` の実装 |
| `internal/chief/paneinput/paneinput.go` | `CommandFixpr`、条件のタスクのコマンドかを返す関数、`/fixpr` の 5 つの経路の鍵、`NewFixpr` |
| `internal/chief/routing.go` | 5 行の名前と鍵の対応、C から表を読む関数 |
| `internal/chief/` の新しいファイル（スレッドの状態） | 問い合わせ、応答の読み方、ページと数え方 |
| `internal/chief/` の `Repo` の実装 | `chief` の git の呼び出しで `fixprroute.Repo` を満たす |
| `internal/chief/detail.go`・`request.go`・`output.go` | `/fixpr` の提案、`fixpr` の送信、出力 |
| `internal/chief/screen_transcript.go`・`running.go`・`position.go` | 表示と条件の読み分け、引数の確かめ、状態の詳細 |
| `internal/chief/records.go` | `Protocol` |
| `cmd/chief/main.go` | `--command fixpr` の使い方の説明 |
| `.claude/commands/fixpr.md`・`runpr.md`・`chief.md`・`_context.md` | 3.9・3.11 |
| `CLAUDE.md`・`docs/dev/chief_architecture.md`・`docs/dev/guides/chief_guide.md`・`docs/dev/guides/fixprguard_guide.md`・`docs/dev/conventions/package_reference.md`・`docs/dev/conventions/dev_tools.md` | 3.11 |
| `docs/dev/adr/0046-chief-of-staff.md` | 決定 3 |

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 理由の名前

区分を決めない理由とその他の PR の理由は、`chief` の出力と `decide fixpr-route` の出力で同じ名前を使う。名前は型の `String` が返し、両者は同じ関数を呼ぶ。

| 型 | 値 | 名前（案） | 人に示す意味 |
|---|---|---|---|
| `Undecided` | `UndecidedFetch` | `fetch_failed` | `origin/main` を取り直せなかった |
| | `UndecidedPRView` | `pr_unreadable` | PR の情報を読めなかった |
| | `UndecidedGit` | `git_failed` | 差分・head の木・`origin/main` の計画書を git で読めなかった |
| | `UndecidedHeadMismatch` | `head_mismatch` | worktree の `HEAD` が PR の head のコミットと違う |
| | `UndecidedBaseNotMain` | `base_not_main` | PR のベースのブランチが `main` でない |
| | `UndecidedSeveralLines` | `several_lines` | PR の URL を持つ `PR を作成した` の行が 2 つ以上ある |
| | `UndecidedPlanUnreadable` | `plan_unreadable` | 計画書を決まった形で読めない |
| `OtherReason` | `OtherAnotherTask` | `another_task` | 行がブランチのタスクでない計画書にある |
| | `OtherNoPlanOnMain` | `no_plan_on_main` | `origin/main` に同じ計画書がない |
| | `OtherNotNextMarker` | `not_next_marker` | 行が `origin/main` の次の PR マーカーの中にない |
| | `OtherValueUnreadable` | `value_unreadable` | 実装モデル要件の値を読めない |
| | `OtherValueAbsent` | `value_absent` | 実装モデル要件の値がない |
| | `OtherNoPlanLine` | `no_plan_line` | 行がなく、タスク文書も変えていない |

### 4.2. エラーの型

-   `internal/fixprroute` は、パッケージの番兵（例: git の失敗、計画書を読めない、PR の事実の形の誤り）を持ち、`Classify` の中の失敗を `Reading.Undecided` の値に変える。呼び出し元が分類に使うのは `Reading` の値であり、エラーの文言ではない。
-   `NewPRFacts` と `ParsePRView` は、形の誤りを番兵で包んで返す。`chief` は `errGHOutput` で包み直し（`internal/chief/detail.go:20`）、`decide` は終了コード `1` にする。
-   スレッドの状態の読み取りは、形の誤りを `errGHOutput` で包み、`gh` の失敗はそのエラーを返す。どちらも「スレッドの状態を読めない」として、提案の理由に種類だけを書く。

### 4.3. 失敗の向き

| 失敗 | 向き | 結果 |
|---|---|---|
| 区分を決めない | 送らない向き | `/fixpr` を示さず、理由を示す（AC-11・AC-16） |
| 値を読めない・値がない・結びつけが合わない | 上位のモデルへ送る向き | その他の PR として Opus に送る（AC-07）。失うのは費用だけである |
| スレッドの状態を読めない | 送らない向き | `/fixpr` を示さない（AC-16）。送る直前なら送らない（AC-17） |
| 送り先の表を読めない | 送らない向き | どのコマンドも送らない（AC-04） |
| 送れたかが分からない | 送らない向き | 送り直さず、workspace の送信を止める（AC-21） |
| ガードが確かめられない | 止まる向き | スレッドを読まずに止まる（AC-30a、決定 5） |
| 案内の判定ができない | 止まらない向き | その旨を示して続ける（AC-33）。案内は `/fixpr` の動作を変えないので、誤っても害は案内の表示に限られる |

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。本タスクは開発ツールだけを変え、製品の外部コマンド・API キー・キャッシュ・LLM API への送信・記事やプロンプトへの信頼できない文字列の埋め込みに触れない（要件書 4.2）。

### 5.2. 脅威モデル

図 5-1 は、本タスクが足す入力の信頼の境界を示す。矢印 A → B は「A の値が B に入る」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    subgraph Untrusted["信頼できない入力"]
        HT[("H の木<br>ブランチの計画書と差分")]
        GQL[("スレッドの状態の応答")]
        PRV[("gh pr view の出力")]
        THR[("スレッドの本文と著者")]
    end
    subgraph Trusted["レビューとマージを経た入力"]
        CT[("C の木<br>計画書と _context.md")]
    end

    CLS["区分の判定"]
    CNT["未解決のスレッドの数"]
    SEND["/fixpr PR 番号 の送信"]
    FG["fixprguard"]
    FIX["/fixpr の修正のフェーズ"]

    HT --> CLS
    PRV --> CLS
    CT --> CLS
    GQL --> CNT
    CLS --> SEND
    CNT --> SEND
    THR --> FG
    FG --> FIX

    class HT,GQL,PRV,THR problem
    class CT data
    class CLS,CNT,SEND enhanced
    class FG,FIX process
```

**凡例（図 5-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    L1[("信頼できない入力")]
    L2[("信頼する入力")]
    L3["本タスクで足す判定と送信"]
    L4["変えない構成要素"]

    class L1 problem
    class L2 data
    class L3 enhanced
    class L4 process
```

| 脅威 | 経路 | 守り |
|---|---|---|
| ブランチの編集で送り先を下げる | H の計画書の値を `low` に書き換える。URL の行を `low` の PR マーカーの下に移す | 値は C から読む。行は C の次の PR マーカーの中にあるときだけ結びつける（3.1.3 の 5、AC-10） |
| 偽の `PR を作成した` の行を足す | 文書の PR やその他の PR が、C の次の PR マーカーの下に偽の行を足す。同じタスクの後の PR が行を移す | 受け入れる（5.5）。選べる値は C の次の PR マーカーの値だけである |
| 判定をあいまいにする | 行を 2 つ置く。閉じないフェンスを置く。巨大な計画書を置く | 区分を決めず、送らない（3.1.3 の 3、3.1.4） |
| タイトルや説明で区分を選ばせる | PR のタイトルに `docs(...)` と書く | タイトル・説明は型に入らない（AC-12） |
| 応答で数を偽る | 重複した要素、`null` の真偽値、対のないサロゲート、巨大な応答、終わらないページ | `strictjson` で厳しく読み、上限で拒む（3.5.2・3.5.3） |
| カーソルで `gh` に別の動きをさせる | `@/path` で始まるカーソル | `-f` で文字列として渡し、形と長さを確かめる（3.5.1） |
| スレッドの本文が `chief` に届く | — | `chief` は本文と著者を求めず、出力にも含めない（AC-26・AC-27）。本文を読むのは今のとおり `fixprguard` だけである |
| 判定と送信の間に状態が変わる | 人に示した後に push、別の区分への変化、スレッドの解決 | 送る直前に読み直し、項目の ID で比べる（3.7.2）。判定は H と C のコミット ID の上で閉じる（1.1） |
| ガードを省かせる | `/fixpr` の引数や、前の `/runpr` の実行で省く | 省くのは `runpr.md` の明示がある 1 回だけで、引数では省けない（3.9.1） |

### 5.3. 守ること

-   **送る入力の範囲:** `chief` が新しく送るのは `paneinput.NewFixpr` が作る `/fixpr <PR 番号>` だけで、人が選んだときだけ送る（AC-18・AC-22）。
-   **送り先の値は C から:** 送り先の表と実装モデル要件の値と旧値の表は C から読む（AC-03・AC-06）。
-   **新しい fetch の範囲:** PR の head の木は手元の worktree から読み、head のブランチを取りに行かない（AC-05）。`chief` が新しく行う fetch は `git fetch origin main` だけで、すでに承認された操作である（決定 4）。
-   **スレッドの扱い:** スレッドの本文と著者を読み、処理するかを決めるのは、今のとおり `fixprguard` だけである（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）。`chief` が送る `/fixpr` も、直接実行なのでガードを通ってからスレッドを読む（AC-30a）。
-   **送るデータの行き先:** `low` の区分の `/fixpr` は、今の `/runpr` と同じく、OpenCode を通して DeepSeek のサービスに、リポジトリのコード・スレッド・コマンドの定義を送る。ほかの区分は Claude Code を通して Anthropic のサービスに送る（要件書 4.2）。

### 5.4. 「Declare, don't infer」の例外（AC-41）

`CLAUDE.md` の「Declare, don't infer」に、次の例外を加える。

-   **範囲:** `internal/fixprroute` が、区分を決めるために、PR の差分のパス（タスク文書の 3 つのファイルの名前か、`docs/tasks/<タスクのディレクトリ>/` の形か）と、H と C の計画書の行（コードフェンス、PR マーカーの見出しとその番号、`PR を作成した` のチェックボックスとその中の PR の URL）と、PR の head のブランチの名前（`tasknaming` の形）を読むこと。計画書の文字に一致させる読み方は `internal/planmarker` が持ち、`internal/fixprroute` は日本語のリテラルを持たない。
-   **理由:** 差分と計画書は、ブランチに書き込める者が書いた値で、道具が型で表せない外の値である。区分を決めることは、それらを読むことそのものである。
-   **境界:** 実装モデル要件の値は C からだけ読み、H の値は読まない。H の行が使えるのは、C の次の PR マーカーとの結びつけを満たすときだけである。決まった形で読めない計画書、2 つ以上の行、`HEAD` と head の不一致は、推し量らず区分を決めない。PR のタイトル・説明・スレッドの本文は読まない。結果は区分と理由の型だけで、送る入力は `paneinput` の型から作る。

### 5.5. 残る危険

-   **偽の `PR を作成した` の行（受け入れる）:** 文書の PR やその他の PR になるはずの PR が、C の次の PR マーカーの下に偽の行を足したとき、または同じタスクで後の PR が行を次の PR マーカーへ移したとき、区分は C の次の PR マーカーの値（たとえば `low`）になりうる。そのとき直しは軽いモデルで行われ、送り先が Anthropic のサービスから OpenCode を通した DeepSeek のサービスに変わる。ブランチに書き込める者が偽の記録を書いたときだけ起こり、害は今の `/runpr` がすべての PR の直しで行っていることと同じである（要件書 4.2、ADR-0046 の「結果」の「モデルと送り先」）。
-   **案内の判定の誤り:** 案内は `/fixpr` の動作を変えないので、誤っても示す推奨が違うだけである（AC-33）。
-   **判定と `/fixpr` の実行の間:** `chief` が送った後、`/fixpr` が `begin` でスレッドを読むまでに PR が push されうる。`/fixpr` は自分の `begin` の時点のスレッドを処理し、区分の判定はやり直さない。送った時点の区分のモデルで直すことになるが、区分を変えるには計画書か送り先の表を `main` で変える必要があり、その間に起きることはまれである。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. `chief detail` で `/fixpr` を示す

図 6-1 は、人がレビュー待ちの項目を選んでから、`/fixpr` の提案が示されるまでを示す。

```mermaid
sequenceDiagram
    participant H as 人
    participant S as /chief のセッション
    participant D as chief detail
    participant G as git
    participant GH as GitHub
    participant R as fixprroute

    H->>S: レビュー待ちの項目を選ぶ
    S->>D: chief detail --workspace W
    D->>G: git fetch origin main
    D->>G: C と H を解く
    D->>GH: gh pr view（baseRefName を含む）
    D->>R: Classify（PR の事実・C）
    R->>G: H と C の木を読む
    R-->>D: 区分・理由
    D->>G: C の送り先の表を読む
    D->>GH: スレッドの状態（ページごと）
    D-->>S: DetailOutput（fixpr の提案を含む）
    S-->>H: 詳細と選択肢（/runpr・/fixpr・送らない・ほかの PR）
```

### 6.2. `chief send --command fixpr`

図 6-2 は、人が「`/fixpr` を送る」を選んでから送るまでを示す。

```mermaid
sequenceDiagram
    participant S as /chief のセッション
    participant C as chief send
    participant G as git
    participant GH as GitHub
    participant R as fixprroute
    participant P as 送り先の pane

    S->>C: chief send --command fixpr --item ID
    C->>C: workspace の排他を取る
    C->>G: git fetch origin main・C と H を解く
    C->>C: 行を作り直す（レビュー待ちか）
    C->>GH: gh pr view
    C->>R: Classify
    C->>GH: スレッドの状態
    C->>C: 提案を作り直し、ID を比べる
    alt ID が違う、または条件を満たさない
        C-->>S: 送らなかった理由
    else 送る
        C->>C: 報告の控え（Claude Code のとき）
        C->>P: /clear・/model（または /new）
        C->>P: /fixpr PR 番号
        C-->>S: 送った結果
    end
```

### 6.3. `/fixpr` の直接実行

図 6-3 は、直接実行の `/fixpr` のガードと案内の位置を示す。

```mermaid
flowchart TD
    Start(["/fixpr を実行"]) --> Caller{"runpr.md の明示が<br>この実行にあるか"}
    Caller -->|"ある"| P1["Phase 1"]
    Caller -->|"ない"| P0A["gh pr view を<br>スクラッチパッドに書く"]
    P0A --> P0B["interaction-limits"]
    P0B -->|"止まる状態"| Stop(["止まる<br>スレッドを読まない"])
    P0B -->|"続ける"| P0C["mentions を 1 回"]
    P0C -->|"止まる結果"| Stop
    P0C -->|"続ける"| P1
    P1 --> Direct{"直接実行か"}
    Direct -->|"はい"| Guide["案内<br>decide fixpr-route と送り先の表"]
    Direct -->|"いいえ"| P2["Phase 2 以後"]
    Guide --> P2
```

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **区分の判定（`internal/fixprroute`）:** 試験用の git のリポジトリを作り、`Repo` の実装を通して `Classify` を呼ぶ。少なくとも次を表のテストで確かめる。
    -   文書の PR（3 つのファイルのそれぞれ、加える・変える）と、消すだけの PR がその他の PR になること（AC-08・AC-09）。
    -   プランの PR の 3 つの値と、旧値の読み替え（AC-06）。
    -   AC-07 の各理由と、AC-11 の各理由。
    -   AC-10 の 2 つの例（値を書き換えた PR が `high` のまま、行を移した PR がその他の PR）。
    -   同じ計画書の中の 2 つの行、2 つのタスクにまたがる行（AC-11）。
    -   コードフェンスの中の行を数えないこと、`.../pull/41` が `.../pull/410` に一致しないこと。
    -   上限を超える計画書（3.1.4）。
    -   PR マーカーのない計画書（C に行がないとき、あるとき）。
-   **層の分け方:** 区分を決めない理由のテストは、その理由だけが働く入力を作る（`CLAUDE.md` の「A layered path needs inputs only one layer can handle」）。たとえば `head_mismatch` の入力は、ほかの条件をすべて満たす。
-   **AC-12:** タイトル・説明は型に入らないので、入力を変えるテストは書けない。代わりに、`ParsePRView` が `title`・`body` を持つ出力を拒むか、読まないかを決めて確かめる（`gh pr view --json` で求めない項目は出力に現れないので、現れたら知らない要素として拒む）。
-   **PR の事実:** URL の形、番号の不一致、知らない要素、要素の重複。
-   **スレッドの状態:** AC-28 の拒む入力のそれぞれ、ページの上限、同じカーソル、カーソルの形、`errors` のある応答。
-   **`paneinput`:** `NewFixpr` が `/fixpr` の 5 つの鍵だけを受け付けること、条件のタスクのコマンドの集合が今の 6 つのままであること。
-   **作業中のコマンド:** `/fixpr` の表示、`/fixpr` の後の `＋指示`、条件の側の `LaterInput`（AC-24・AC-25）、`progressOf`。

### 7.2. 結合テスト

-   **`chief detail`:** 偽の `gh` と git の結果を使い、提案の各条件（3.6.2）で `sendable` と理由が変わることを確かめる（AC-13〜AC-16・AC-20）。
-   **`chief send`:** 送る直前の各確かめ（AC-17）、Claude Code と OpenCode の送り方（AC-19・AC-23）、送れたかが分からない送信（AC-21）。
-   **自動送信:** マージの後の自動送信とマージコンフリクトの解消の自動送信が `/fixpr` を送らないこと（AC-22）。
-   **`decide fixpr-route`:** `Run` を試験用のリポジトリで呼び、出力の行と終了コードを確かめる。`chief` と同じ入力で同じ区分になることを、同じ表のテストの入力を両方に通して確かめる（要件書 4.5）。

### 7.3. 文書のガードのテスト

-   送り先の表は、`internal/chief` の今のテストが本物の `_context.md` を読むので、5 行の追加は既存のテストで確かめられる。
-   `fixpr.md` に足す `fixprguard` の呼び出しは、`cmd/fixprguard/docs_test.go` の呼び出しの形の確かめに入る（`CLAUDE.md` の「Document tests」の例外：信頼の境界で走らせるコマンド）。
-   `chief.md` の `--protocol` と呼び出しの形は、`cmd/chief/docs_test.go` が確かめる。
-   `CLAUDE.md` の `/chief` の承認の一覧と、`chief_guide.md` のネットワークの操作の一覧は、文の追加なので、PR のレビューで読んで確かめる（`manual`）。

### 7.4. 実地の確かめ

-   使い捨ての workspace で、レビュー待ちの PR に未解決のスレッドを置き、`chief detail` が区分と件数を示し、`chief send --command fixpr` が Claude Code の pane に `/clear`・`/model`・`/fixpr` を送ること、送った後の作業中の表示が `/fixpr <PR 番号>` になることを確かめる。実画面の確かめは人が行い、エージェントは画面を読むだけにする（`docs/dev/chief_architecture.md` の 4.9）。
-   `/fixpr` を直接実行し、ガードと案内が示されること、`/runpr` の中では示されないことを確かめる。

### 7.5. セキュリティのテスト

-   AC-10 の 2 つの例と、偽の行で区分が C の次の PR マーカーの値にしかならないこと（5.2）。
-   スレッドの状態の応答の拒む入力（AC-28）と、カーソルを `-f` で渡すこと。
-   `chief` の出力にスレッドの本文・著者・URL が入らないこと（AC-27）。`chief` が求める問い合わせに `isResolved` とページの情報のほかの要素がないことを、問い合わせの文字列の読み取りではなく、偽の `gh` が受け取った引数で確かめる。
-   直接実行のガード：`runpr.md` の明示のない実行で、ガードが止まる結果のときに `begin` を呼ばないこと（手順の文書なので、PR のレビューで読む。`manual`）。

## 8. 実装の優先順位 (Implementation Priorities)

実装は、タスク 0137 の PR-4 がマージされてから始める（決定 2）。

1.  **区分の判定と `decide`（PR-1）:** `internal/planmarker` の読み方の追加、`internal/fixprroute`、`decide fixpr-route`、`CLAUDE.md` の「Declare, don't infer」の例外、`package_reference.md`・`dev_tools.md`。`chief` も `/fixpr` も、まだこれを使わない。
2.  **`chief`（PR-2）:** 送り先の表の 5 行（`_context.md` と `routing.go` を同じ PR で）、`paneinput`、スレッドの状態、`/fixpr` の提案と送信、作業中のコマンドの読み分け、プロトコル番号、`chief.md`・`chief_architecture.md`・`chief_guide.md`・`CLAUDE.md` の `/chief` の承認。表の 5 行と `chief` の読み方は、同じ PR で変える。表だけが先に `main` に入ると、入れ直す前の `chief` も入れ直した後の `chief` も、表を読めなくなるためである。
3.  **`/fixpr` のガードと案内（PR-3）:** `fixpr.md` の Phase 0・案内・Caller・承認、`runpr.md` の明示、`fixprguard_guide.md`、`cmd/fixprguard/docs_test.go`。PR-1 の後なら、PR-2 と前後してよい。

## 9. 将来の拡張性 (Future Extensibility)

-   **`/runpr` のマージ専用化（親 issue #1231 の子 issue 3）:** `/runpr` から `/fixpr` の呼び出しを外すと、`runpr.md` の明示（3.9.1）と、Caller の段落が要らなくなる。そのときは、すべての `/fixpr` が直接実行になり、ガードと案内を常に行う。
-   **Web レビューの要否の判定（子 issue 2）:** 区分の判定は `internal/fixprroute` の 1 か所にあるので、差し戻しの直しの後の判定にも同じ区分を使える。
-   **状況の表の件数:** 決定 3 で表に件数を出さないことにした。出すときは、待ち受けのラウンドで読む回数と GitHub の API の呼び出しの数を測ってから決める。
-   **`chief` の Antigravity 対応:** 送り先の表のエージェントの値の集合を広げる変更で、`/fixpr` の 5 行も同じ集合を使う。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 採った方法 | 本書の場所 |
|---|---|---|
| H-01 行の名前と読み方 | `fixpr-documents`・`fixpr-high`・`fixpr-standard+high-review`・`fixpr-low`・`fixpr-other`。名前は `Class.RoutingRow` から作り、`chief` と `decide` が同じ関数を使う。旧値の読み方に入らないことをテストで確かめる | 3.4 |
| H-02 判定の置き場所と共有 | `internal/fixprroute` に置き、`chief` は直接、案内は `decide fixpr-route` で使う（決定 1）。PR マーカーは番号で対応づける。ブランチのタスクは `chief` と同じ規則。計画書は 1 MiB を上限とする。PR マーカーのない計画書は C の行の数で確かめ、H の行の位置を問わない。`origin/main` を取り直せたかは自分の fetch で確かめる（決定 4）。1 回の判定は H と C の 2 つのコミット ID の上で閉じる | 1.2・3.1・3.2 |
| H-03 スレッドの状態の問い合わせ | `reviewThreads` の `isResolved` とページの情報だけを求め、1 ページ 100 件、20 ページ、1 ページ 64 KiB を上限とする。`strictjson` の `CollectOnly` で読む。読むのは詳細と送る直前だけ（決定 3）。`network_test.go` と `CLAUDE.md`・`chief_guide.md` の一覧を直す | 3.5・3.11 |
| H-04 `/runpr` からの呼び出しを知る方法 | `runpr.md` の step 3 が、その 1 回の実行について明示する。引数では省けない。明示のない実行は、前の `/runpr` があっても直接実行 | 3.9.1 |
| H-05 プロトコル番号 | `chief` は `main` の値 + 1。`fixprguard` は上げない。`decide` は番号を持たない | 3.10 |
| H-06 作業中のコマンドとしての読み方 | `CommandFixpr` を足し、条件のタスクのコマンドの集合を型で分け、1 回の走査から表示と条件の 2 つの値を返す。報告の読み取りには加えない。標本は今の形のままで足りる。報告の控えは `keepPaneReport` を共有する。会話が消えることはコンフリクトの項目と同じ判定を使う。リセットと自動送信の条件は今のまま `/fixpr` の後で見送られる | 3.8・3.6.1・3.7.2 |
| H-07 詳細の出力と表の語 | `DetailOutput` に `fixpr`（区分・値・理由・件数・提案と項目の ID と `conversation_lost`）を足す。状況の表は「作業中」のままで、新しい日本語の語を足さない（状況の表の例外の範囲を変えない） | 3.6.4・3.8.2 |
| H-08 ガードの呼び方 | `fixpr.md` は `runpr.md` の step 1 と step 3 を名前で参照し、手順を写さない。`mentions` は 1 回だけ読み、`call-failed` は止まる（決定 5）。`fixprguard` のプロトコル番号は上げない | 3.9.2・3.10 |

## 付録 A. 受け入れ基準との対応

| AC | 本書の場所 |
|---|---|
| AC-01〜AC-04 | 3.4 |
| AC-05 | 3.1.3 の 1・2・4、3.1.4 |
| AC-06 | 3.1.3 の 3・5、3.2 |
| AC-07 | 3.1.3 の 5、4.1 |
| AC-08・AC-09 | 3.1.3 の 4 |
| AC-10 | 3.1.3、5.2 |
| AC-11 | 3.1.1、3.1.3、4.1、決定 4 |
| AC-12 | 3.1.2、3.1.3 |
| AC-13〜AC-16 | 3.6 |
| AC-17 | 3.7.2 |
| AC-18 | 3.7.2、3.4.2 |
| AC-19〜AC-21 | 3.7.2、3.6.1 |
| AC-22 | 3.7.3 |
| AC-23 | 3.4、3.7.2 |
| AC-24・AC-25 | 3.8 |
| AC-26〜AC-29 | 3.5 |
| AC-30a・AC-30b | 3.9.1・3.9.2 |
| AC-30〜AC-34 | 3.9.2 |
| AC-35・AC-36 | `fixpr.md` の Phase 2・Phase 3 を変えず、上位モデルのレビューを呼ばない（3.9.2 の「Phase 2 以後は今のまま」） |
| AC-37・AC-38 | 3.9.1・3.9.3 |
| AC-39〜AC-40a | 要件書の PR で入った ADR の決定と、3.11 |
| AC-41〜AC-43 | 3.11、5.4 |
