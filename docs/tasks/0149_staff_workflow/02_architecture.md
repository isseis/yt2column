# アーキテクチャ設計書：宣言したワークフローを staff が進め、手順ごとにワーカーへ依頼を送る

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-04 |
| Review date | - |
| Reviewer | - |
| Comments | - |

本書は [01_requirements.md](01_requirements.md)（要件定義書。以下、要件書）の設計である。既存のファイルの内容は、commit `13b7ee71`（`origin/main`。タスク 0143 の PR-5 までを含み、PR-6 を含まない）で確かめた。`file:line` の行番号は、この commit での行番号である。F-NNN・AC-NN は要件書の項番を、H-NN は [design_handoff.md](design_handoff.md)（以下、申し送り）の項番を指す。申し送りへの対応は 10 章に、受け入れ基準との対応は付録 A にまとめる。

本書は、要件書 6 章の用語（staff、ワーカー、ワークフロー、ワークフローの手順、依頼、依頼の記録、runpr のワークフロー、staff の `/runpr`、staff 稼働中）を、要件書と同じ意味で使う。そのほかに、次の用語を使う。

-   **staff のサブコマンド:** `chief` の道具に足す 3 つのサブコマンド `staff-start`・`staff-next`・`staff-release`（3.2）。本書で「staff の道具」と書くときは、この 3 つを指す。
-   **staff のコマンド:** 人が staff の pane で打つ `/staff <PR>`。定義は `.claude/commands/staff.md` に置く（3.8）。
-   **staff の pane のプロセス:** staff の pane の前面のプロセスグループの ID。Herdr の `herdr pane process-info` が `foreground_process_group_id` として返す値で、staff の pane で動く Claude Code のプロセスにあたる（3.3）。
-   **祖先の照合:** staff のサブコマンドが、自分を呼んだプロセスの親をたどり、その中に決まったプロセスがあることを確かめること（3.3）。
-   **ワークスペースのロック:** chief が送る間に持つ、worktree ごとの排他（`.yt2column.lock` の `flock`。`internal/chief/records.go:664-673`）。本タスクでは、staff もこれを取る（3.5）。
-   **staff 稼働中の記録:** staff 稼働中であることを示す、worktree ごとのディレクトリの記録（3.6）。
-   **staff の pane の記録:** どの pane が staff の pane かを示す、worktree ごとのディレクトリの記録。staff 稼働中を解いた後も残る（3.6）。
-   **起動の定義:** `staff-start` が確かめた PR の head のコミットの `.claude/commands/runpr.md` と `.claude/commands/fixpr.md` の内容（git の blob の ID）。staff の `/runpr` を送る前の比べる相手である（AC-11）。
-   **C と H:** タスク 0143 の設計書（[0143 設計書](../0143_fixpr_routing/02_architecture.md)）と同じ意味である。C は判定の初めに解いた `origin/main` のコミット、H は判定の初めに解いた worktree の `HEAD` のコミットである。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **判定と送信と待つことは道具に置く:** 次の手順の決定、送る前の確かめ、送信、依頼の終わりの待ち受けは、すべて `chief` の道具の staff のサブコマンドが行う。staff のセッションは、サブコマンドを呼び、その出力を示すだけである（要件書 F-002、[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。
-   **既存の部品を使い回す:** 送信の手順（pane の確かめ、`/clear`・`/model`・`/new`、入力の後の確かめ）、画面と transcript の読み取り、送り先の表の読み取り、PR の振り分けの区分（`internal/fixprroute`）、スレッドの状態の読み取り（`internal/chief/threads.go`）、定義の一致の確かめ（タスク 0143 の PR-6 で入る）は、`internal/chief` の今のものを呼ぶ。新しく作るのは、ワークフローの定義、staff の記録、祖先の照合、effort の切り替えと照合である。
-   **送る入力は型から組み立てる:** staff が送る入力は、`paneinput` の型（手順の種類、検証した PR の番号、送り先の表の effort）からだけ組み立てる。staff のセッションは送る文字列を道具に渡さない（AC-19）。
-   **ハーネスに依存しない守りにする:** 起動の後の呼び出しの守り（3.3）、chief との排他（3.5）、staff の pane の見分け方（3.6.2）は、Herdr と OS が宣言する値だけで行い、Claude Code の transcript には頼らない。後で staff をほかのハーネスで動かすときに、守りを作り直さずに済むようにするためである。Claude Code に頼るのは、要件書が決めた 2 つ（起動と解除の `ask` の規則、Claude Code のワーカーの transcript の読み取り）だけである。
-   **止める側に倒す:** 読めない値、確かめられない状態、送れたかが分からない送信では、送らずにワークフローを止める（AC-17・AC-28）。止めた後に送り続けることはない。
-   **chief の守りを弱めない:** chief が送る条件は、staff 稼働中を読む条件を足すだけで、ほかは変えない（AC-35〜AC-37）。

### 1.2. 設計の際に決めたこと（2026-12-04）

以下をレビュアーと確認して決めた。

-   **決定 1. staff の道具の置き場所（H-04・H-05）:**
    -   **決定と理由:** staff の道具は、`chief` の道具のサブコマンド（`staff-start`・`staff-next`・`staff-release`）として `internal/chief` に置く。画面と transcript の読み取り、送信の手順、送り先の表の読み取り、区分の判定の呼び出しを、そのまま使えるためである。新しい読み取り（effort の記録と状態行の effort）も `screen` で始まるファイルに置くので、`CLAUDE.md` の「Declare, don't infer」の chief の画面の読み取りの例外の範囲（ファイルの範囲）は変えずに済む（例外の文に読む中身を足すだけ。3.11）。プロトコル番号は chief と共有する。
    -   **採らなかった案:** 別の道具（`cmd/staff`）にする案。入れる手順、利用ガイド、プロトコル番号、許可の規則がすべて新しく要り、画面の読み取りの例外の範囲も別のパッケージへ広げることになる。
    -   **ADR の判断:** [ADR-0058](../../dev/adr/0058-staff-workflow.md) を更新する（決定 9）。
-   **決定 2. 起動の後の呼び出しの守り（H-05・AC-39）:**
    -   **決定と理由:** `staff-next` は、呼んだプロセスの祖先に、`staff-start` が staff 稼働中の記録に書いた staff の pane のプロセスがあり、その pane の今の前面のプロセスグループが同じプロセスであるときだけ通す（祖先の照合。3.3）。ワーカーは別の pane のプロセスの子孫なので、確認なしに `chief staff-next` を呼んでも依頼を送れない。プロセスの親子の関係は環境変数（`HERDR_PANE_ID`）と違って偽れず、Herdr と OS の値だけを使うので、ハーネスに依存しない。この方法が成り立つことは、本書を書くときに、Claude Code の Bash から呼んだプロセスの祖先に、その pane の前面のプロセスグループ（Claude Code のプロセス）とその pane のシェルが並ぶことで確かめた（4 段の `ps -o pid=,ppid=` と `herdr pane process-info --pane <pane>` の出力を照らした）。
    -   **採らなかった案:** ワークフロー全体を起動の 1 回の長い呼び出しの中で進める案。人の答えを待っていることを staff の pane に示すには呼び出しを終える必要があり、続けるたびに `ask` の確認をもう一度通ることになる。起動のときに合言葉を発行して後の呼び出しに渡させる案。合言葉は状態のディレクトリや transcript から読まれうる。
    -   **ADR の判断:** ADR-0058 を更新する（決定 9）。
-   **決定 3. chief との競合（H-10）:**
    -   **決定と理由:** staff は、staff 稼働中の記録を作るときと、依頼の入力を送るたびに、chief と同じワークスペースのロックを取る。chief は、送るたびに取るワークスペースのロックの中で staff 稼働中の記録を読み直す。2 つが同じ排他の下で読み書きするので、chief が「staff 稼働中でない」を読んでから送るまでの間に staff が稼働中になる窓は残らない（3.5）。
    -   **採らなかった案:** chief が送る直前に読み直すだけにし、残る窓を ADR-0058 に残る危険として書く案。
    -   **ADR の判断:** ADR-0058 を更新する（決定 9。「結果」の送信の競合の項を直す）。
-   **決定 4. chief が staff の pane を見分ける方法（H-12・AC-36a）:**
    -   **決定と理由:** `staff-start` が、祖先の照合で決めた staff の pane の ID と、その pane のプロセスを、staff の pane の記録に書く。この記録は staff 稼働中を解いた後も残す。chief は、記録の pane の今の前面のプロセスグループが記録のプロセスと同じときだけ、その pane を送り先とリセットの候補から外す。違うとき（pane のエージェントを起動し直したとき）は記録を古いものとし、その workspace には送らずに行を要確認にする。記録の pane がもうないときは、記録を消して今のとおり振る舞う（3.6.2）。Herdr と OS の値だけを使うので、ハーネスに依存しない。
    -   **残る危険:** 同じ利用者のプロセスが記録を偽って書くと、ワーカーの pane が候補から外され、chief が staff の pane へ送りうる。これは ADR-0058 がすでに受け入れている「記録は同じ利用者のプロセスが書ける」と同じ種類の危険であり、chief もこれを守らない（`docs/dev/guides/chief_guide.md` の 5.2）。
    -   **採らなかった案:** Claude Code の transcript の人の入力の最後のコマンドが `/staff` の pane を staff の pane とする案。ワーカーは人の入力の行を作れないので偽りに強いが、Claude Code の transcript に依存し、staff をほかのハーネスに替えるときに作り直すことになる。
    -   **ADR の判断:** ADR-0058 を更新する（決定 9。「結果」の記録と残る危険の項を直す）。
-   **決定 5. 待ち受けの時間の上限（H-09・AC-08a・AC-25a）:**
    -   **決定と理由:** runpr の手順の依頼の終わりを待つ上限は 120 分、fixpr の手順の依頼の終わりを待つ上限は 60 分、送る前に staff 以外のエージェントが入力を待つ状態になるのを待つ上限は 30 分、依頼の始まり（送り先のエージェントが動いている状態）を見るまでの上限は 60 秒とする。どの上限も、workspace のエージェントが質問で止まっている時間を数えない。`/runpr` は CI を 60 分、CI のない間を 5 分、メンションの読み直しを 15 分まで待ち（`.claude/commands/runpr.md:715-723`・`:472-474`）、手動の PR レビューの依頼の間も待つので、runpr の手順の上限はこれらより長くする。fixpr の手順は CI を待たないので短くし、固まったワーカーで chief の送信が止まったままになる時間を短くする。
    -   **採らなかった案:** すべての上限を 120 分にする案。固まったワーカーに気づくのが遅れる。
    -   **ADR の判断:** ADR なし（値の選択で、タスクの中で閉じるため）。
-   **決定 6. 送り先の表の Effort の列の最初の値（H-14）:**
    -   **決定と理由:** Claude Code の行は `high`、OpenCode の行は状態行が今示す `high`、staff の行は `-` とする。今の送り先の pane の状態に合わせ、Effort の列を足すことで送り先の振る舞いを変えないためである（`internal/chief/testdata/screens/` の OpenCode の状態行は `Build · DeepSeek V4.1 Flash 1017 OpenCode Go · high`）。
    -   **採らなかった案:** `fixpr-*` の Claude Code の行だけ `xhigh` にする案。直しの質は上がりうるが、費用も上がり、本タスクの目的（区分に見合うモデルで直すこと）を超える。
    -   **ADR の判断:** ADR なし（表の値で、表の直しで変えられるため）。
-   **決定 7. staff の行の Model の列（H-08・H-11）:**
    -   **決定と理由:** staff の行の Model の列には、`_context.md` の「Harness model mapping」の照合パターンと同じ文法のモデルの ID のパターン（最初は `claude-haiku-*`）を書く。staff は人が起動し、`/model` で切り替えないので、表に要るのは staff のセッションが自分のモデルの ID を照らす相手だけである。パターンの文法は Claude のモデルの名前に限らないので、Claude Code の接続先を Anthropic 互換の API に替えてほかのサービスのモデルで動かすとき（DeepSeek は Anthropic 互換の API を `https://api.deepseek.com/anthropic` で案内し、モデルの ID は `deepseek-v4-flash` などで `claude-` で始まらない。公開の文書で確かめ、実際には動かしていない）も、表の直しだけで差し替えられる。
    -   **採らなかった案:** `/model` の引数（`haiku`）を書き、照合パターンは「Harness model mapping」に staff の役割の行を足して持つ案。値を 2 か所で直すことになる。
    -   **ADR の判断:** ADR なし（表の書き方で、タスクの中で閉じるため）。
-   **決定 8. 依頼の記録を残す期間（F-007・AC-34）:**
    -   **決定と理由:** chief の `start` が、終わりの記録があり 14 日より古い依頼の記録を消す。終わりの記録のない依頼の記録は消さない（AC-33）。PR の詳細の控えと報告の控えと同じ期間（`docs/dev/chief_architecture.md` の 6.5）で、#930 が近い過去の依頼を読むには足りる。
    -   **採らなかった案:** 消さない案。記録が増え続け、人が消すことになる。
    -   **ADR の判断:** ADR なし（期間の値で、タスクの中で閉じるため）。

### 1.3. なぜ今の仕組みでは足りないか

-   **chief の道具のロック:** `chief` の道具は、`start` 以外のサブコマンドで、呼び出し元が chief のロック（`lock.json`）の持ち主であることを確かめる（`cmd/chief/main.go:215`、`internal/chief/records.go:380`）。staff は chief のセッションではないので、staff のサブコマンドにはこの確かめを当てられず、別の守り（祖先の照合）が要る。
-   **入力を書く口:** `PaneWriter`（`internal/chief/herdr.go:465-520`）は、chief 自身の workspace の pane へ書くことを拒み、ほかの workspace の pane へ書く。staff は自分の workspace の、staff の pane でない pane へ書くので、拒む pane の決め方が違う。
-   **送信の記録と停止:** 今の送信の手順（`internal/chief/send.go:409-444` の `sendCommand`）は、送信の記録（`send-<ID>-start.json`・`-end.json`）を書き、入力の後に失敗すると workspace の送信の停止（`stop.json`）を書く（`internal/chief/send.go:579-591`）。staff の失敗は、送信の停止ではなく、staff 稼働中と終わりのない依頼の記録として残す（AC-04・AC-05）ので、記録の書き手を差し替えられる形が要る。
-   **effort:** 送り先の表に Effort の列がなく（`internal/chief/routing.go:21-23`）、chief は `/effort` を送らず、Claude Code の transcript の effort の切り替えの記録も、OpenCode の状態行の effort も返さない（`internal/chief/screen_opencode.go:380-394` は最後の ` · ` の後を捨てる）。
-   **送り先の表の行:** chief は、Claude Code の行のモデルを `opus` か `sonnet` に限り、知らない行の名前のある表を拒む（`internal/chief/routing.go:94-103`、`internal/chief/paneinput/paneinput.go:250-259`）。staff の行を足すには読み方を変える必要がある。
-   **`/runpr` の中の `/fixpr`:** `runpr.md` は、未解決のスレッドがある間、自分のセッションで `fixpr.md` を走らせる（`.claude/commands/runpr.md:564-575`）。staff の `/runpr` では止まる振る舞いが要る。
-   **chief が staff 稼働中を知る口:** chief の行の組み方（`internal/chief/state.go:517-590`）、送信（`internal/chief/request.go:410` の `holdWorkspace` の下）、自動送信（`internal/chief/autosend.go:710-774`）、リセット、削除の候補（`internal/chief/removal.go:380-404`）のどれも、staff 稼働中を読まない。

### 1.4. 概念モデル

図 1-1 は、本設計の主な概念と、その間の関係を示す。矢印 A → B は「A が B を決めるか、A が B を書く」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    DEF["ワークフローの定義<br>(runpr のワークフロー)"]
    STATE[("git・GitHub・pane の状態")]
    TABLE[("送り先の表<br>(origin/main)")]
    STEP["次の手順"]
    ROUTE["送り先<br>(エージェント・モデル・effort)"]
    ASSIGN["依頼"]
    AREC[("依頼の記録")]
    ACTIVE[("staff 稼働中の記録")]
    SPANE[("staff の pane の記録")]
    CHIEF["chief の送信"]

    DEF --> STEP
    STATE --> STEP
    STEP --> ROUTE
    TABLE --> ROUTE
    ROUTE --> ASSIGN
    ASSIGN --> AREC
    ACTIVE --> CHIEF
    SPANE --> CHIEF

    class STATE,TABLE,AREC,ACTIVE,SPANE data
    class DEF,STEP,ASSIGN newpkg
    class ROUTE enhanced
    class CHIEF process
```

**凡例（図 1-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    L1[("読み書きする値と記録")]
    L2["今の部品（本タスクで条件を足す）"]
    L3["今の部品を広げるもの"]
    L4["新しく作る概念"]

    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

-   次の手順は、ワークフローの定義と、git・GitHub・pane の状態だけから決まる。staff のセッションの判断は入らない（F-002）。
-   送り先は、手順の種類（runpr の手順なら表の `runpr` の行、fixpr の手順なら区分の行）と送り先の表から決まる（AC-10・AC-12）。
-   chief の送信は、staff 稼働中の記録と staff の pane の記録を読んで、送るかと、どの pane を候補にするかを決める（F-008）。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

図 2-1 は、staff の構成要素と、その間の呼び出しを示す。実線の矢印 A → B は、A が B を呼ぶか、B に書くか、B を読むことを表す。点線の矢印 A -.-> B は、A の信頼できない文字列が B に入ることを表す。緑の部品は本タスクで変えるか足すもの、紫の部品は新しく作るものである。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    HUMAN["人"]
    STAFFDEF[(".claude/commands/staff.md")]
    STAFFS["staff のセッション<br>(Claude Code)"]
    SETTINGS[(".claude/settings.json<br>(ask の規則)")]
    TOOL["chief の道具<br>(staff のサブコマンド)"]
    WF["ワークフローの定義<br>(internal/chief)"]
    SEND["送信の手順<br>(internal/chief/send.go)"]
    READ["画面と transcript の読み取り<br>(internal/chief/screen*.go)"]
    ROUTE["区分の判定<br>(internal/fixprroute)"]
    STATEDIR[("状態のディレクトリ<br>(staff の記録・依頼の記録)")]
    MAIN[("origin/main<br>(送り先の表・計画書)")]
    HERDR["Herdr"]
    GH["gh・git"]
    WORKER["ワーカーの pane<br>(Claude Code・OpenCode)"]
    CHIEFT["chief の道具<br>(chief のサブコマンド)"]

    HUMAN -->|"/staff PR"| STAFFS
    STAFFDEF --> STAFFS
    SETTINGS --> STAFFS
    STAFFS -->|"staff-start・staff-next・staff-release"| TOOL
    TOOL --> WF
    TOOL --> SEND
    TOOL --> READ
    TOOL --> ROUTE
    TOOL --> STATEDIR
    TOOL --> GH
    ROUTE --> MAIN
    TOOL --> MAIN
    SEND --> HERDR
    READ --> HERDR
    HERDR --> WORKER
    CHIEFT --> STATEDIR
    WORKER -.->|"画面・transcript"| READ

    class STAFFDEF,SETTINGS,STATEDIR,MAIN data
    class HUMAN,HERDR,GH,ROUTE process
    class STAFFS,WF newpkg
    class TOOL,SEND,READ,CHIEFT enhanced
    class WORKER process
```

**凡例（図 2-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    L1[("定義・設定・記録")]
    L2["今のまま使う部品と外の道具"]
    L3["本タスクで変えるか足す部品"]
    L4["新しく作る部品"]

    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

### 2.2. コンポーネント配置

| 部品 | 置き場所 | 役割 |
|---|---|---|
| staff のコマンドの定義 | `.claude/commands/staff.md`（新） | 引数の形の確かめ、モデルの照らし合わせ、サブコマンドの呼び出し、出力の提示 |
| staff のサブコマンドの入口 | `cmd/chief/main.go`（変更） | `staff-start`・`staff-next`・`staff-release` の引数の確かめと振り分け。chief のロックの持ち主の確かめを当てない |
| staff の本体 | `internal/chief` の `staff` で始まるファイル（新） | ワークフローの定義、次の手順の決定、送る前の確かめ、依頼、待ち受け、記録、祖先の照合、解除 |
| 送信の手順 | `internal/chief/send.go`（変更） | 記録の書き手と、書いてよい pane の決め方を差し替えられる形にし、`/effort` の手順を足す |
| 画面と transcript の読み取り | `internal/chief/screen_transcript.go`・`screen_opencode.go`（変更） | effort の切り替えの記録、状態行の effort、質問への答えの見分け |
| 送り先の表の読み取り | `internal/chief/routing.go`・`paneinput`（変更） | Effort の列と staff の行 |
| chief の送信と表 | `internal/chief` の `state.go`・`snapshot.go`・`request.go`・`autosend.go`・`conflict.go`・`reset.go`・`removal.go`・`pending.go`・`table.go`・`send.go`（変更） | staff 稼働中の workspace に送らない、staff の pane を候補に数えない |
| 記録 | `internal/chief/records.go`（変更）と新しい `staff` の記録のファイル | 記録の作成、読み取り、片付け。`Protocol` |
| `/runpr` の定義 | `.claude/commands/runpr.md`（変更） | staff の `/runpr` で止まる振る舞い |

### 2.3. データの流れ

図 2-2 は、1 回の依頼で値がどこからどこへ流れるかを示す。矢印 A → B は、A の値が B に入ることを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    GHSTATE[("PR の状態・head・ベース<br>未解決のスレッドの数")]
    GITSTATE[("worktree のブランチ・HEAD<br>変更の有無")]
    PANESTATE[("エージェントの状態<br>画面・transcript")]
    TABLE[("送り先の表 (C)")]
    DECIDE["次の手順の決定"]
    BUILD["入力の組み立て<br>(paneinput)"]
    AREC[("依頼の記録")]
    OUT[("道具の出力<br>(宣言した種類・ID・数・時刻)")]

    GHSTATE --> DECIDE
    GITSTATE --> DECIDE
    PANESTATE --> DECIDE
    TABLE --> BUILD
    DECIDE --> BUILD
    DECIDE --> AREC
    DECIDE --> OUT

    class GHSTATE,GITSTATE,PANESTATE,TABLE,AREC,OUT data
    class DECIDE,BUILD newpkg
```

-   画面と transcript からは、エージェントの状態、質問で止まっているか、人の入力、モデルと effort の切り替えの結果だけを取り出し、文字列は依頼の記録にも道具の出力にも入れない（AC-32、要件書 4.2）。
-   入力は手順の種類、PR の番号、送り先の表の値だけから組み立てる（AC-19）。

## 3. コンポーネント設計 (Component Design)

### 3.1. ワークフローの定義（F-002、AC-12）

ワークフローの定義は、`internal/chief` の 1 つのファイルに、型と値で宣言する。

```go
// WorkflowKind names a workflow. The zero value is no workflow.
type WorkflowKind int

const (
	WorkflowUnknown WorkflowKind = iota
	WorkflowRunpr                 // the runpr workflow
)

// StepKind names a step of a workflow. The zero value is no step.
type StepKind int

const (
	StepUnknown StepKind = iota
	StepRunpr                // sends the staff /runpr to the runpr row
	StepFixpr                // sends /fixpr to the row of the PR's routing class
)

// Outcome is what the tool read after an assignment ended, from git, GitHub,
// and the panes only. The zero value is unreadable.
type Outcome int

const (
	OutcomeUnreadable Outcome = iota
	OutcomeMerged             // the PR is merged
	OutcomeClosed             // the PR is closed without a merge
	OutcomeThreads            // the PR is open with one or more unresolved threads
	OutcomeNoThreads          // the PR is open with no unresolved thread
)

// Transition is the next thing the workflow does after a step ends with an
// outcome: another step, the end, or a stop with its reason.
type Transition struct {
	next StepKind
	end  bool
	stop StopReason
}

// Workflow declares the steps of one workflow and the transition for each
// pair of a step and an outcome. A pair the declaration does not list stops
// the workflow as unreadable.
type Workflow struct {
	kind  WorkflowKind
	first func(threads int) StepKind
	table map[stepOutcome]Transition
}
```

runpr のワークフローの宣言は次の表のとおりである。表にない組は「読めない」で止める。

| 手順 | 結果 | 次 |
|---|---|---|
| 起動 | 未解決のスレッドが 1 つ以上 | fixpr の手順（AC-07） |
| 起動 | 未解決のスレッドがない | runpr の手順（AC-07） |
| fixpr の手順 | マージされた・閉じられた | 終わり（AC-08・AC-03） |
| fixpr の手順 | 未解決のスレッドがある | 止める：人の判断が要るスレッドが残る（AC-08・AC-23） |
| fixpr の手順 | 未解決のスレッドがない | runpr の手順（AC-08） |
| runpr の手順 | マージされた・閉じられた | 終わり（AC-09・AC-03） |
| runpr の手順 | 未解決のスレッドがある | fixpr の手順（AC-09）。ただし、この run の fixpr の手順の依頼がすでに 3 回なら止める：`/fixpr` の上限（AC-24） |
| runpr の手順 | 未解決のスレッドがない | 止める：`/runpr` がマージせずに終わった（AC-09） |

-   **回数の数え方（AC-24）:** その run の依頼の記録のうち、手順が fixpr の手順のものの数で数える。数を別の変わる値として持たない（3.6.3）。
-   **送り先（AC-12）:** 手順の種類から送り先の表の行を決める。runpr の手順は `runpr` の行、fixpr の手順は `fixprroute.Class.RoutingRow` が返す区分の行（0143 の 5 行）である。行のエージェントとモデルと effort は、その依頼の判定の初めに解いた C の送り先の表から読む。
-   **送るコマンド:** 手順の種類から `paneinput` の型で組み立てる。runpr の手順は staff の `/runpr`（3.7）、fixpr の手順は `paneinput.NewFixpr`（0143 の PR-6 で入る）である。

### 3.2. staff のサブコマンド（F-001、AC-38・AC-39、決定 1）

#### 3.2.1. サブコマンドと引数

| サブコマンド | 必須のフラグ | 何をするか | 許可の規則 |
|---|---|---|---|
| `staff-start` | `--protocol`、`--pr` | 起動の確かめ（3.4）をして、staff 稼働中の記録と staff の pane の記録を作る。依頼は送らない | `ask`（毎回確認） |
| `staff-next` | `--protocol` | 次の手順を決め、送り、依頼の終わりまで待ち、結果を返す。人の答えを待つ状態になったら、そのことを返す | `allow`（`Bash(chief *)`）。祖先の照合で守る |
| `staff-release` | `--protocol` | 解く操作（3.9）。staff 稼働中を解き、終わりの記録のない依頼の記録を「人が解いた」で閉じる | `ask`（毎回確認） |

-   **`--pr` の形（F-001）:** ASCII の 10 進の数字だけで、先頭が `0` でなく、10 桁以下のものだけを受け付ける。今の `--pr` の形の確かめ（`fixprguard.PRNumber`）を使い、合わなければ使い方の誤り（終了コード `2`）とする。staff のコマンドの定義も、道具を呼ぶ前に同じ形を確かめて「引数が不正」を示す。
-   **`staff-next` は PR を引数に取らない:** PR は staff 稼働中の記録から読む。ワーカーの文に誘われたセッションが別の PR を渡す口を作らないためである。
-   **確かめの順:** 今の順（`docs/dev/chief_architecture.md` の 5.3）の 1〜7 をそのまま行い、8 のロックの持ち主の確かめの代わりに、祖先の照合（3.3）を行う。chief のロックがあってもなくても動く（chief を動かしていない workspace でも staff を使えるようにするため）。
-   **終了コード:** 今の意味（`docs/dev/chief_architecture.md` の 5.2）に従う。ワークフローを止めたことは、送らなかった判断なので終了コード `0` で、出力が理由を持つ。祖先の照合に通らないときは、何もせずに拒む（終了コード `3`、理由 `not_staff_pane`）。

#### 3.2.2. 出力

出力は、ほかのサブコマンドと同じく標準出力の 1 つの JSON とする。項目の名前と型は計画で固める。持つものは次のとおりである。ワーカーの画面・質問・報告の文、PR のタイトルと説明、スレッドの本文は持たない（要件書 4.2 の道具の出力）。

| 型 | 持つもの | 定義の使い方 |
|---|---|---|
| `StaffStartOutput` | 起動できたか、起動できなかった条件（AC-01 の 1〜9 の番号と理由の種類）、PR の番号、staff の行のモデルのパターン（AC-06）、最初の手順 | 起動できたかで分岐し、パターンでモデルを照らす |
| `StaffNextOutput` | 種類（`assigned`・`waiting_human`・`ended`・`stopped`）、手順、送り先の pane とエージェントとモデルと effort、依頼の記録の ID、結果の種類、PR の状態と head のコミットと未解決のスレッドの数、止めた理由の種類、人の答えを待つ pane の ID、staff 稼働中を解いたか | 種類で分岐し、ほかは示す |
| `StaffReleaseOutput` | 解いたか、解けなかった理由、動いているか質問で止まっているか読めない pane の ID | 示す |

-   **`assigned`:** 依頼が終わり、次の手順へ進む。セッションは示して、もう一度 `staff-next` を呼ぶ。
-   **`waiting_human`:** workspace のエージェントが質問で止まっている（AC-25）。セッションは、どの pane が人の答えを待っているかを示して、もう一度 `staff-next` を呼ぶ。次の `staff-next` は、質問が消えるまで上限なしに待ってから続ける。
-   **`ended`・`stopped`:** ワークフローが終わったか止まった。セッションは示して終わる。

#### 3.2.3. 呼び方と待ち方（AC-29）

-   `staff-start` と `staff-release` は前面で呼ぶ（読み取りと記録だけで、長く待たない）。
-   `staff-next` は、Claude Code の Bash の背景の実行（`run_in_background`）で呼ぶ。待つ間、セッションはモデルを呼ばず、呼び出しが終わったときの通知で動き出す。前面の呼び出しの時間の上限（10 分）は、runpr の手順の待ち受けに足りないためである。chief の `wait` と同じ使い方である（`.claude/commands/chief.md:620`）。
-   `staff-next` は、1 回の呼び出しで高々 1 つの依頼を送る。送ってから終わりまで待ち、結果を返す。

### 3.3. 祖先の照合（AC-39、決定 2、H-05・H-12）

```go
// staffProcess identifies the agent process of the staff pane: the pane and
// the foreground process group Herdr reported for it when staff-start ran.
type staffProcess struct {
	pane PaneID
	pgid int64
}
```

-   **読むもの:** `herdr pane process-info --pane <pane>` の `foreground_process_group_id` と `shell_pid`（今の `parsePaneProcessInfo` が読む形。`internal/chief/herdr.go:732-780`）と、OS の親のプロセス（`ps -o ppid= -p <pid>`。macOS と Linux で同じ形）である。`ps` の出力は 1 つの 10 進の整数だけを受け付け、ほかの形は「読めない」とする。
-   **たどり方:** 道具の親のプロセスから始め、PID 1 に着くまで親をたどる。たどる段の数に上限（64）を置き、超えたら読めないとする。
-   **`staff-start` での決め方:** workspace の pane のうち、その pane の `shell_pid` か `foreground_process_group_id` が祖先にある pane を、呼んだ pane とする。ちょうど 1 つでなければ拒む。その pane のエージェントが Claude Code であることを Herdr のエージェントの種類で確かめ（AC-06）、前面のプロセスグループの ID を staff 稼働中の記録と staff の pane の記録に書く。`HERDR_PANE_ID` は使わない（引き継いだ値で取り違えうるため。`docs/dev/guides/chief_guide.md:238`）。
-   **`staff-next` での照合:** staff 稼働中の記録の pane の今の前面のプロセスグループが、記録のプロセスと同じで、そのプロセスが祖先にあるときだけ通す。どちらかが違えば、何もせずに拒む（`not_staff_pane`）。staff のセッションを起動し直した後（記録のプロセスがもういないとき）も拒むので、人は 3.9 の解く操作で解いてから起動し直す。
-   **`staff-release` での照合:** 記録の staff の pane の `shell_pid` か今の前面のプロセスグループが祖先にあるときだけ通す。落ちたセッションの代わりに同じ pane で始めたセッションから呼べるようにするため、記録のプロセスとの一致は求めない（AC-05）。
-   **守れないもの:** 同じ pane の中のプロセス（staff のセッション自身が走らせるもの）は照合を通る。staff のセッションが道具の出力をデータとして扱うこと（3.8）と、送る入力が型で限られること（AC-13・AC-19）で守る。

### 3.4. 起動の確かめ（AC-01・AC-02・AC-06）

`staff-start` は、次の順に確かめる。どれかに当たれば何も作らず、当たった条件を返す。

1.  呼んだ pane を祖先の照合で決め、エージェントが Claude Code であることを確かめる（AC-06。違えば起動の確かめの失敗）。
2.  `git fetch origin main` を行い、C を解き、C の送り先の表を読む（読めなければ「送り先の表が読めない」）。
3.  `gh pr view <PR> --json state,baseRefName,headRefOid,headRefName,isCrossRepository,mergeable` を読み、条件 1〜3（開いている、ベースが `main`、head がこのリポジトリのブランチ）を確かめる。
4.  worktree のブランチと `HEAD` を読み、条件 4・5 を確かめる。
5.  条件 6（追跡していないファイルを含めて変更がなく、`skip-worktree`・`assume-unchanged` のフラグもない）を、0143 の PR-6 が足す `work_tree_dirty` の確かめで確かめる。
6.  ワークスペースのロックを取る（取れなければ、chief が送っている途中なので条件 9 の失敗）。
7.  ロックの中で、条件 7（staff 稼働中の記録がない）、条件 8（終わりの記録のない依頼の記録がない）、条件 9（送信の停止 `stop.json` がなく、終わりの記録のない送信の記録もない）を確かめる。
8.  ロックの中で、起動の定義（H の `runpr.md` と `fixpr.md` の blob の ID）を読み、staff 稼働中の記録を、同じ名前があれば作らない形で作る（AC-02）。続けて staff の pane の記録を置き換える（3.6.2）。
9.  ロックを放す。

-   **モデル（AC-06）:** 道具は staff のセッションのモデルを知らないので、出力に staff の行のモデルのパターンを入れ、セッションが自分のモデルの ID と照らして、合わなければ推奨を示して続ける（3.8）。照らし方は `harness-claude.md` の「pinned-worker」と同じく正規表現にしない。
-   **staff の行のエージェントが Claude Code でないとき（AC-06）:** 起動の確かめの失敗とする。

### 3.5. chief との排他（H-10、決定 3、AC-36b）

図 3-1 は、staff と chief がワークスペースのロックの下で何を読み書きするかを示す。矢印 A → B は、A が B を、ロックの中で読むか書くことを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    LOCK[("ワークスペースのロック<br>(.yt2column.lock)")]
    ACTIVE[("staff 稼働中の記録")]
    SEND[("送信の記録・送信の停止")]
    STAFF["staff のサブコマンド"]
    CHIEF["chief の送信<br>(send・relay・reset・自動送信)"]

    STAFF -->|"取る"| LOCK
    CHIEF -->|"取る"| LOCK
    STAFF -->|"作る・解く"| ACTIVE
    STAFF -->|"読む"| SEND
    CHIEF -->|"読む"| ACTIVE
    CHIEF -->|"書く"| SEND

    class LOCK,ACTIVE,SEND data
    class STAFF,CHIEF enhanced
```

**凡例（図 3-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    L1[("ロックと記録")]
    L2["本タスクで変えるか足す部品"]

    class L1 data
    class L2 enhanced
```

-   **chief の側:** `holdWorkspace`（`internal/chief/request.go:410`）でロックを取った後、送るかを確かめる今の手順（`settleHeld`。`internal/chief/request.go:437-458`）の初めで staff 稼働中の記録を読み、あれば `staff_active`、読めなければ `staff_unreadable` で送らない（AC-35・AC-36b・AC-37）。自動送信の `recheck`（`internal/chief/autosend.go:781-826`）と、コンフリクトの解消の自動送信も、同じ確かめを通る。
-   **staff の側:** staff 稼働中の記録を作るとき（3.4 の 6〜9）と、依頼の入力を送る間（3.10 の送る段）はロックを持つ。依頼の終わりを待つ間はロックを持たない（chief の `start` の片付けと状況の表の組み立てを止めないため）。ロックは待たずに失敗する形（`internal/cachelock/cachelock.go:72-100`）なので、送る前に取れなければ、送る前の待ち受け（30 分の上限）の中で取り直す。
-   **残る窓がないこと:** chief が送るのは、ロックの中で staff 稼働中の記録がないと読んだときだけで、staff が記録を作るのもロックの中なので、2 つは重ならない。staff 稼働中が解かれた後に chief が送り始めることは、要件書が求める振る舞いである（AC-36）。

### 3.6. 記録（F-007、AC-02・AC-30〜AC-34、H-06・H-12・H-13、決定 4・決定 8）

記録はすべて、chief の状態のディレクトリの worktree ごとのディレクトリに置く（`docs/dev/chief_architecture.md` の 6.4）。作り方と読み方は今の記録と同じで、`0600` で作り、同じ名前があれば作らず上書きせず（`privatefile.Create`）、読むときは利用者のものでないファイル・`0600` でないファイル・シンボリックリンクを読まない。JSON は知らない項目、重なった項目のある記録を読めないものとする（`internal/chief/records.go:161-175`）。1 つの記録の大きさの上限は今の `recordLimit`（512 KiB）とする。

| 記録 | ファイル | 中身 | 書くとき | 消えるとき |
|---|---|---|---|---|
| staff 稼働中の記録 | `staff-active.json` | run の ID、ワークフローの種類、PR の番号、staff の pane とそのプロセス、起動の定義（`runpr.md`・`fixpr.md` の blob の ID）、起動した時刻 | `staff-start`（ロックの中） | ワークフローの終わりか、依頼の前・終わりを確かめた後に止めたとき（AC-03・AC-04）と、`staff-release`（ロックの中） |
| staff の pane の記録 | `staff-pane.json` | staff の pane の ID、そのプロセス、書いた時刻 | `staff-start` と `staff-release`（どちらもロックの中で、前の記録を消してから作る） | chief か staff のサブコマンドが、記録の pane が Herdr にもうないことを確かめたとき |
| 依頼の記録 | `assign-<run の ID>-<番号>-start.json`・`assign-<run の ID>-<番号>-end.json` | 3.6.3 | 始めは送る前、終わりは依頼の終わりか止めたとき | 終わりがあり 14 日より古いものを chief の `start` が消す（決定 8）。終わりのないものは消さない |

#### 3.6.1. staff 稼働中の記録（AC-02・AC-05、H-06・H-13）

-   **結びつける単位（H-13）:** workspace（worktree）に結びつける。PR の番号は中身の 1 つで、ファイルの名前には入れない。後で 1 つのタスクを通して進めるワークフロー（#1306）を足すときに、マージをまたいで staff 稼働中を保てるようにするためである。
-   **chief の送信の停止と分ける（H-06）:** 送信の停止（`stop.json`）とは別の記録にする。停止は「送れたかが分からない chief の送信がある」、staff 稼働中は「staff がワークフローを進めている」で、解き方も解く者も違う。記録を作り、解くのは staff のサブコマンドだけである。chief の `release` は staff 稼働中の記録を解かない。
-   **解き方:** 記録を消すことで解く。消す前に、依頼の記録の終わりを書く（3.6.3）。

#### 3.6.2. staff の pane の記録（AC-36a、H-01・H-12、決定 4）

-   **chief の読み方:** chief は、workspace の pane を読むたび（状況の表の組み立て、送信、リセット、自動送信）に、この記録を読む。
    -   記録の pane が Herdr の pane の一覧にあり、その今の前面のプロセスグループが記録のプロセスと同じとき: その pane を、送り先とリセットの候補にも、作業中のコマンドを読む pane にも数えない（AC-36a）。
    -   記録の pane があり、前面のプロセスグループが違うとき（staff の pane で別のエージェントを起動したなど）: 記録を古いものとし、その workspace には何も送らず、行を要確認にする。理由として、staff の pane で `staff-release` を呼ぶか、pane を閉じるよう示す。
    -   記録の pane がないとき: 記録を消し、今のとおり振る舞う。
    -   記録を読めないとき: その workspace に何も送らず、行を要確認にする（AC-37 と同じ扱い）。
-   **記録のない staff の pane:** 人が staff の pane を作ってから一度も `staff-start` を通していない間は記録がないので、chief はその pane をほかの pane と同じに数える。Claude Code の pane が 2 つになるので、chief は「pane を選べない」で送らない（`internal/chief/send.go:372-385` の `targetPane`）。これを利用ガイドに書く（H-12）。
-   **偽った記録:** 1.2 の決定 4 の残る危険のとおりである。

#### 3.6.3. 依頼の記録（AC-30〜AC-34、H-13）

```go
// AssignmentStart is written before the first input of an assignment.
type AssignmentStart struct {
	Version   int    // the record's form; a version the tool does not know is unreadable
	Run       string // the run ID of the staff-active record
	Seq       int    // 1, 2, ... within the run
	Workflow  string // "runpr"
	Step      string // "runpr" or "fixpr"
	Branch    string // the worktree's branch
	PR        *int   // the PR number; nil for a later workflow step with no PR
	Command   string // the command kind sent (never its text from a screen)
	Pane      string
	Session   string // the destination pane's agent session before the first input
	Agent     string
	Model     string
	Effort    string
	Head      string // the PR's head commit just before the send
	Threads   int    // unresolved threads just before the send
	Class     string // fixpr step only: the routing class and the row
	SentAt    time.Time
}

// AssignmentEnd is written when the assignment ended or the workflow stopped.
type AssignmentEnd struct {
	Version   int
	Run       string
	Seq       int
	EndedAt   time.Time
	State     *string // the PR's state after the assignment; nil when unreadable
	Head      *string // nil when unreadable
	Threads   *int    // nil when unreadable
	Outcome   string  // the Outcome, or the stop reason, or "released"
	Next      string  // the next step, "end", or "stop"
}
```

-   **2 つのファイルで 1 つの記録:** 同じ run の ID と番号を持つ始めと終わりの 2 つのファイルを、1 つの依頼の記録とする（chief の送信の記録と同じ形）。上書きしない作成で、要件書の「同じ依頼の記録に加える」を満たす。
-   **始めを書くとき:** 送り先の pane に最初の入力（`/clear`・`/new`）を打つ前に書く。始めを書けなければ、何も送らずに止める。
-   **終わりのない記録:** 送れたかが分からない送信として扱い、送り直さない（AC-17・AC-33）。`staff-start` で見つけたら、AC-01 の条件 8 の失敗とする。
-   **#1306 を妨げない形（H-13）:** `Workflow`・`Step`・`Branch` を必ず持ち、`PR` は値がないこともある形にする。PR のない依頼（`/runplan` など）を足すときは、`Step` の値を足すだけで、記録の形と #930 の読み方を作り直さずに済む。
-   **含めないもの（AC-32）:** ワーカーの画面、transcript、報告の本文、PR の説明、スレッドの本文、PR のタイトル。`Command` はコマンドの種類の名前だけを持つ。
-   **形を書く場所（AC-34）:** `docs/dev/chief_architecture.md` の 6.4 の記録の表に、3 つの記録の行を足し、依頼の記録の項目の一覧を 6 章に書く。記録の形は今の記録と同じく、`chief` の道具と定義の間の約束に含めない（同 4.1）。#930 は、この節を読む形を決める。

### 3.7. staff の `/runpr`（F-004、AC-20〜AC-22、H-03）

#### 3.7.1. 区別して送る形

-   **形:** `/runpr <PR> --staff` とする。`paneinput` に、`CommandRunpr` の種類で引数に `--staff` を持つ `Command` を作る構築子（`NewStaffRunpr(pr)`）を足す。chief の `/runpr` は今の `NewRunpr` で作るので、型の構築子で 2 つが分かれる（H-03）。
-   **0143 の宣言と取り違えない:** 0143 の「`/runpr` の宣言」は、`runpr.md` が `fixpr.md` を走らせるときに、その実行に与える指示の文である（`.claude/commands/runpr.md:123-129`）。staff の `/runpr` は、`/runpr` の引数の決まった語である。`runpr.md` では「staff mode」と呼び、「`/runpr` declaration」とは別の段落に置く。
-   **chief の読み方:** chief の作業中のコマンドの読み取り（`validRunningArg`。`internal/chief/running.go:51-64`）は、`/runpr` の引数に `<PR> --staff` の形も受け付け、作業中のコマンドとして `/runpr` を示す。自動送信とリセットの条件の読み方は、コマンドの名前で読むので変えない。

#### 3.7.2. `runpr.md` の変え方

-   **引数:** step 1 の引数の解き方に、`<PR 番号> --staff` の形を足す。`--staff` の付いた実行を staff mode とする。`--staff` は PR の番号とだけ組み、ブランチやタスクとは組まない。ほかの形は今のとおり解く。
-   **止まる 1 つの規則（H-03）:** `runpr.md:123-129` の段落の後に、staff mode の段落を 1 つ足す。中身は、「staff mode では、下の `fixpr.md` を走らせるどの箇所にも、`fixpr` の報告のスレッドを人に尋ねるどの箇所にも入らず、その箇所の直前で止まる。止まるときは、未解決のスレッドがあるために止まったことを報告し、PR にもスレッドにも何も書き込まない」である。該当する箇所は、step 3 の未解決のスレッドの直し（`:564-575`）、`fixpr` の報告のスレッドの扱い（deferred・除外・変わったスレッド：`:661-685`）、想定外の著者のスレッドの扱い（`:687-707`）、step 4 の deferred の質問（`:837` 以下）と、除外を覆す扱い（`:1264-1274` 付近）である。箇所を 1 つずつ書き換えず、段落の規則で覆う。8 か所すべてが「`fixpr.md` を走らせる」か「`fixpr` の報告から扱う」に当たるので、規則に当たらない箇所は残らない。計画で、`runpr.md` の `fixpr.md` を名指すすべての行を挙げ、規則に当たることを `diff` の確かめで記録する。
-   **マージの質問（AC-21）:** staff mode でも、未解決のスレッドがないときのマージの質問は今のとおり人に尋ねる。人が PR レビューの依頼を選び、その後にスレッドが開けば、step 3 に戻ったところで規則のとおり止まる。
-   **差分の範囲（AC-22）:** `runpr.md` の差分は、step 1 の引数の形と、staff mode の段落と、そこからの参照に限る。staff mode でない実行の手順の文は変えない。計画で `diff` の確かめを行う。

### 3.8. staff のコマンドの定義（F-001・F-006、AC-06・AC-25・AC-26）

`.claude/commands/staff.md` は、`chief.md` と同じく Claude Code だけのコマンドとする（`.agents/skills/` の入口を作らない）。`CLAUDE.md` の「Claude Commands」の、Antigravity の入口を持たないコマンドに `/staff` を加える。手順は次のとおりである。

1.  引数が F-001 の形でなければ「引数が不正」を示して終わる。道具を呼ばない。
2.  `chief staff-start --protocol <N> --pr <PR>` を前面で呼ぶ。起動できなければ、成り立たなかった条件を示して終わる。
3.  出力の staff の行のパターンと、自分のモデルの ID を照らす。合わなければ推奨を示して続ける（AC-06）。
4.  `chief staff-next --protocol <N>` を背景の実行で呼び、終わるのを待つ。
5.  出力の種類で分岐する。`assigned` と `waiting_human` は示して 4 へ戻る。`ended` と `stopped` は示して終わる。
6.  道具が拒んだ（終了コード `3`）か失敗した（終了コード `1`）ときは、示して終わる。送り直さない。

-   **データとして扱う（要件書 4.2）:** 定義は、道具の出力を示すだけのデータとし、その中身で手順を選ばない（種類で分岐するだけ）。ワーカーの pane を読まず、ワーカーの質問に答えず、質問の中身を道具にも別のワーカーにも渡さない（AC-26）。herdr を直接呼ばない（`.claude/settings.json` の拒否のまま。AC-39）。
-   **示すこと:** 止めた理由の種類ごとに、人がすることを示す（解く操作が要るときは 3.9 の手順、OpenCode の pane のモデルか effort が表と合わないときはその pane で切り替えてから起動し直すこと（AC-14）、人の判断が要るスレッドが残るときは人が直接 `/runpr` を実行すること（AC-08）など）。示す文は定義に書き、道具の出力からは理由の種類だけを読む。

### 3.9. 解く操作（AC-05、H-06）

`staff-release` は次の順に行う。

1.  祖先の照合（3.3 の `staff-release` の照合）を行う。
2.  workspace のエージェントを Herdr から読み、呼んだ staff の pane を除くすべてのエージェントが入力を待っている（動いておらず、質問で止まってもいない）ことを確かめる。当たらないか読めなければ、解かずに、その pane の ID を返す。
3.  ワークスペースのロックを取り、終わりの記録のない依頼の記録に、結果を「人が解いた」とする終わりを書き、staff 稼働中の記録を消す。staff 稼働中の記録がなく、終わりのない依頼の記録だけが残っているときも、同じく閉じる。
4.  staff の pane の記録を、今の staff の pane のプロセスで置き換える（staff のセッションを起動し直した後でも、chief が staff の pane を候補から外し続けるため。3.6.2）。

-   **確かめられないこと:** 送った依頼が、解いた後に遅れて始まらないこと。人は解く前に送り先の pane を見て確かめる。利用ガイドに書き、ADR-0058 の「結果」の残る危険のとおりとする。

### 3.10. 依頼の手順（F-002・F-003、AC-07〜AC-19・AC-25・AC-25a・AC-27）

`staff-next` の 1 回の呼び出しは、次の段を順に行う。

| 段 | すること | 止める理由（AC-27 の種類） |
|---|---|---|
| 1. 照合 | 祖先の照合。staff 稼働中の記録を読む | 拒む（`not_staff_pane`）、読めない |
| 2. 前の依頼 | この run の最後の依頼の記録に終わりがないときは、送れたかが分からないので止める | 送れたかが分からない |
| 3. 状態 | `git fetch origin main`、C と H を解き、`gh pr view` と未解決のスレッドの数を読む。PR がマージされたか閉じられていれば終わり。worktree のブランチと `HEAD` と PR のベースが起動のときの条件を外れていれば止める（AC-27 の最後の項の 2 つの除外は、依頼の前の `HEAD` が今の `HEAD` の祖先であることで確かめる） | 読めない、起動のときの条件を外れた、マージコンフリクト（`mergeable` が `CONFLICTING`） |
| 4. 次の手順 | ワークフローの定義（3.1）で次の手順を決める | 定義が止めるもの |
| 5. 送り先 | 手順の行を C の送り先の表から引く。fixpr の手順は `fixprroute.Classify` で区分を決める（0143 の判定をそのまま呼ぶ。H-07） | 送り先の表が読めない、区分を決められない |
| 6. ガード | fixpr の手順: H の `fixpr.md`・`runpr.md` が C と同じ（0143 の PR-6 の定義の一致の確かめ）。runpr の手順: H の `runpr.md`・`fixpr.md` の blob の ID が起動の定義と同じ。どちらも、worktree に変更も変更を隠す index のフラグもない（`work_tree_dirty`）（AC-11） | 定義が違う |
| 7. 送る前の待ち | staff の pane を除く workspace のエージェントがすべて入力を待つまで待つ（30 分。質問で止まっている間は数えず、`waiting_human` を返す）（AC-15・AC-25・AC-25a） | 時間切れ |
| 8. 送り先の pane | staff の pane を除いて、送り先の種類のエージェントの pane がちょうど 1 つ（AC-18） | 送り先の pane を選べない |
| 9. 送る段 | ワークスペースのロックを取り、chief の送信の停止と終わりのない送信の記録がないことを確かめ、送り先の pane を確かめ（入力欄・質問・人の入力：3.11.2）、依頼の記録の始めを書き、入力を送る（3.10.1） | 入力が残っている、人の入力がある、モデルか effort を確かめられない・合わない、送れたかが分からない |
| 10. 始まり | 送り先のエージェントが動いている状態を、60 秒の内に見る（AC-08a） | 依頼が始まらない |
| 11. 終わりの待ち | 動いている状態の後に、入力を待つ状態に戻り、質問で止まっていないことを見る。runpr の手順は 120 分、fixpr の手順は 60 分（質問で止まっている間は数えず、`waiting_human` を返す）。この間は、worktree のブランチと `HEAD` を確かめない（AC-27） | 時間切れ、読めない |
| 12. 結果 | PR の状態と head と未解決のスレッドの数を読み、結果の種類を決め、依頼の記録の終わりを書く | 読めない（読めなかった項目は記録に残す） |

-   **質問で止まった後に戻るとき:** `waiting_human` を返した後の次の `staff-next` は、段 1・2 の後、質問が消えるまで上限なしに待ち、止まる前にいた段（7 か 11）から続ける。どの段にいたかは、依頼の記録の始めがあり終わりがないこと（段 11）と、ないこと（段 7）から決める。段 11 で待っていた依頼は、段 2 の「送れたかが分からない」に当たらない。これは、終わりのない依頼の記録のうち、`waiting_human` を返したものに限る。その区別のため、`waiting_human` を返すときは依頼の記録とは別に、同じ run の ID と番号の待ちの記録（`assign-<run の ID>-<番号>-wait-<n>.json`）を作る。待ちの記録は、続けるときの手がかりで、送り直しの手がかりにはしない。
-   **止めたときの記録（AC-04）:** 段 1〜9 の入力を 1 つも打つ前か、段 12 の後に止めたときは、依頼の記録があれば終わりに止めた理由を書き、ロックの中で staff 稼働中の記録を消す。段 9 で入力を 1 つでも打った後から段 12 の前までに止めたときは、staff 稼働中の記録も依頼の記録もそのまま残す。

#### 3.10.1. 送る入力（AC-13・AC-14・AC-19）

| 送り先 | 送る入力の順 | 確かめ |
|---|---|---|
| Claude Code | `/clear` → `/model <model>` → `/effort <effort>` → コマンド | `/model` の後に transcript のモデルの切り替えの記録（今の `awaitModel`）、`/effort` の後に transcript の effort の切り替えの記録（3.11.1）を、500 ms の間隔で最大 30 回読み直して確かめる |
| OpenCode | `/new` → コマンド | `/new` の前に、状態行のモデルと effort が表と同じこと（3.11.1） |

-   **組み立て:** `paneinput` に effort の型（`ClaudeEffort`。`low`・`medium`・`high`・`xhigh`・`max` の 5 つ）と `SwitchEffort` の入力を足す。OpenCode の effort は状態行と比べるだけで、送らない。
-   **報告の控え（AC-14）:** Claude Code の pane に `/clear` を送る前に、chief と同じく `keepPaneReport`（`internal/chief/detail.go:657-683`）で pane の報告の控えを作れるだけ作る。作れなくても送る。
-   **送信の手順の使い回し:** 今の `sendCommand` の段（pane の確かめ、`await`、`awaitAccepting`）を使う。記録の書き手（送信の記録と送信の停止を書くか、依頼の記録を書くか）と、書いてよい pane の決め方（chief の workspace を除くか、staff の pane を除くか）を、引数で差し替えられる形に分ける。staff の書き手は送信の停止を書かない。`PaneWriter` は、staff のときは staff の pane へ書くことを拒む（AC-13）。
-   **送ってよい入力の範囲（AC-13）:** staff の組み立てが作れる入力は、`ClearSession`・`NewSession`・`SwitchModel`・`SwitchEffort`・`NewStaffRunpr`・`NewFixpr` の 6 つだけである。質問の選択肢を選ぶ入力（`SelectOption`）は、staff の経路からは作らない。

### 3.11. 画面と transcript の読み取り（AC-14〜AC-16・AC-25・AC-28、H-02・H-04・H-14）

#### 3.11.1. 新しく読むもの（effort）

-   **Claude Code の effort の切り替えの記録:** `/effort <値>` の後の `<local-command-stdout>Set effort level to <値> (...)` の行を、今のモデルの切り替えの記録（`readModelSwitch`。`internal/chief/screen_transcript.go:46`）と同じ形で読む。本書を書くときに、手元の transcript にこの形の行があることを確かめた（括弧の中は `saved as your default for new sessions` で、`/effort` も `/model` と同じく、新しいセッションの既定を書き換える）。値は、読んだ文字列が `ClaudeEffort` の 5 つのどれかと全体で同じときだけ受け付ける。実画面の標本を `internal/chief/testdata/transcript/` に採る。
-   **OpenCode の状態行の effort:** 今の `openCodePrompt`（`internal/chief/screen_opencode.go:340-401`）が区切って捨てている、最後の ` · ` の後の文字列を `Screen` の新しい項目（`OpenCodeEffort`）として返す。区切りが 1 つの状態行（effort のないモデル。標本 `opencode-model-no-effort.ansi`）は、effort がないことを返す。送り先の表の Effort が `-` の行は、effort がない状態行とだけ合う。
-   **既定の書き換え:** `/effort` が利用者の既定の effort を書き換えることは、`/model` と同じ既知の制限として利用ガイドに書く（`docs/dev/guides/chief_guide.md` の 8 章の `/model` の項と同じ扱い）。

#### 3.11.2. 人の入力（AC-16、H-02）

-   **基本の読み方:** chief の今の読み方を使う。人の入力の行は、Claude Code が `origin.kind` で人と宣言した行だけである（`internal/chief/screen_transcript.go:207`）。条件の側（`readRunningCommand` の `LaterInput`。`/fixpr` は人の入力として数える）で、`LaterInputAfter` か `LaterInputNoTaskInput` なら送らない。
-   **staff 自身が送った入力（H-02）:** staff が `/clear` を送ると、pane のセッションは新しい transcript のファイルになる。送り先の pane の今のセッションが、この run の前の依頼の記録の送り先の pane とセッションと同じなら、その transcript の人の入力の行は、staff が送った入力（`/model`・`/effort`・コマンド）と、種類と順で同じでなければならない。多い行が 1 つでもあれば、人の入力とする。セッションが違うか、この run でその pane に送っていないときは、上の基本の読み方による。比べる相手は、依頼の記録の始めの `Session` と、記録が持つ送った入力である（3.6.3）。
-   **質問への答え（H-02）:** 権限の確認の答えと、1 つを選ぶ問いの選択の答えは、transcript では `origin.kind` を持たない tool_result の行で、今の読み方は人の入力に数えない。本書を書くときに、手元の transcript の AskUserQuestion の答えの行が `origin` を持たず、`permissionDecision` を持つことを確かめた。ただし、質問の答えの中に人が自由に打った文（選択肢にない答え）があるときは、人の入力に数える。見分け方は、tool_result の `toolUseResult` が宣言する答えが、同じ tool_use の入力が宣言した選択肢のどれかと全体で同じかで決める。この形は実画面の標本で確かめ、確かめられない形の答えは、人の入力に数える（止める側）。
-   **OpenCode の pane:** 人の入力を確かめず、入力欄に送っていない文字がないことだけを確かめる（AC-15・AC-16）。

#### 3.11.3. 例外の範囲（H-04）

新しい読み取りは、`internal/chief` の `screen` で始まるファイルに置く。`CLAUDE.md` の「Declare, don't infer」の chief の画面の読み取りの例外は、ファイルの範囲を変えず、読む中身の一覧に「OpenCode の状態行の effort」「transcript の effort の切り替えの記録」「質問への答えが宣言した選択肢か」を足す。ほかのファイル（staff の本体を含む）は、読み取りが返す型だけで振る舞いを選ぶ。祖先の照合が読む `ps` と Herdr の値は、OS と Herdr が宣言する数で、文字列の中身で振る舞いを選ばないので、例外に当たらない。

### 3.12. 送り先の表（AC-06・AC-06a・AC-12、H-11・H-14、決定 6・決定 7）

0143 の PR-6 が 12 行にした表に、Effort の列と staff の行を足す。表の見出しの行は `| Row | Command | Agent | Model | Effort |` になる。

| Row | Command | Agent | Model | Effort |
|---|---|---|---|---|
| （今の 12 行） | （今のまま） | （今のまま） | （今のまま） | Claude Code の行は `high`、OpenCode の行は `high` |
| `staff` | `/staff` | Claude Code | `claude-haiku-*` | `-` |

-   **読み方:** `ParseRouting`（`internal/chief/routing.go:57-105`）は、5 列の見出しと区切りだけを受け付ける。Effort は、Claude Code の行では `ClaudeEffort` の 5 つのどれか、OpenCode の行では印字できる ASCII の語か `-`、staff の行では `-` だけを受け付ける。staff の行の Model は、「Harness model mapping」の照合パターンの文法（`_context.md` の「Strict grammar」）で読み、`opus`・`sonnet` の決まりを当てない（H-11）。
-   **chief が使うもの:** chief は Effort の列を読むが、送るときに使わない（H-14）。chief が使う行の送り先のエージェントとモデルは今と変わらない（AC-06a）。staff の行は chief の送り先にならない。
-   **表の説明:** `_context.md` の表の説明の「each of the ... rows above must stay, once」の行の数を 13 に改め、Effort の列と staff の行の Model の文法を書く。
-   **同じ PR で変える（要件書 4.4、H-11）:** 表の変更と chief の読み方の変更は同じ PR に入れる。表だけが先に `main` に入ると、どの chief も表を読めなくなるためである。
-   **ほかの読み手に入らないこと:** `ParseOldValues` と「Harness model mapping」の読み方は、0143 の設計書の 3.4.1 のとおり、見出しと列の数で表を探すので、5 列の表に入らない。計画で、変えた `_context.md` に対してこれらの読み方のテストを走らせて確かめる。

### 3.13. chief の変更（F-008、AC-35〜AC-37）

| 場所 | 変えること |
|---|---|
| 行の組み方（`state.go` の `classify`、`snapshot.go`） | staff 稼働中の workspace の行に staff 稼働中の印を付ける。行の状態と急ぎの度合いは今のとおり決める（質問で止まっていれば急ぎの行）。staff 稼働中を読めなければ要確認にする（AC-37） |
| 状況の表（`table.go`） | 行に「staff 稼働中」を示す。状況の表の例外（`CLAUDE.md` の「Go Idioms」の status table exception）の固定の語に加える |
| 人の判断を待つもの（`pending.go`） | staff 稼働中の workspace の行には、送る選択肢（提案、コンフリクト、レビュー、リセット、質問の中継、削除）を作らない（AC-35）。質問は示すが、中継の選択肢を作らない |
| 送信（`request.go` の `settleHeld`）・自動送信（`autosend.go` の `recheck`）・コンフリクトの自動送信（`conflict.go`）・リセット（`reset.go`）・中継（`Relay`） | ロックの中で staff 稼働中を読み直し、あれば送らない（3.5、AC-36b） |
| pane の選び方（`send.go` の `targetPane`、`running.go`、リセットの対象の選び方） | staff の pane の記録の pane を候補と作業中のコマンドの読み取りから外す（3.6.2、AC-36a） |
| 削除の候補（`removal.go` の `checkRemoval`） | staff 稼働中の workspace と、staff の pane の記録の読めない workspace を候補にしない（AC-35） |
| 片付け（`records.go` の `cleanup`） | 依頼の記録の片付け（決定 8）。staff 稼働中の記録と staff の pane の記録は片付けない |
| マージの後の自動送信（AC-36） | 変えない。PR が開いているのを見た記録は今のとおり書かれ、staff 稼働中が解かれた後の最初のラウンドで条件を満たせば送る |

### 3.14. プロトコル番号（H-05、要件書 4.4）

-   **`chief`:** 上げる。`origin/main` の値に 1 を足す（`CLAUDE.md` の「Protocol numbers」）。chief が送る条件（staff 稼働中で送らない、staff の pane を候補から外す）を変え、状況の表と出力に項目を足し、送り先の表の読み方を変えるためである（`docs/dev/chief_architecture.md` の 4.5 の「副作用の条件」「出力の JSON に項目を足す」）。新しい chief を入れ直す前に staff を使わないことを、利用ガイドと PR の説明に書く（要件書 4.4）。
-   **staff のサブコマンドを足す PR:** 古い `chief` の道具は知らないサブコマンドを使い方の誤りとして拒む。番号を上げるかは、実装の PR の中身で `docs/dev/chief_architecture.md` の 4 章の基準によって決める（計画で決める）。
-   **`fixprguard`・`decide`:** 変えない。

### 3.15. 文書と設定（F-009・F-010、AC-34・AC-38〜AC-41）

| 文書・設定 | 直すこと |
|---|---|
| `.claude/settings.json` | `ask` に `Bash(chief staff-start *)` と `Bash(chief staff-release *)` を足す。差分はこの 2 行に限る（AC-39） |
| `CLAUDE.md` の「Tool Execution Safety」 | `/staff` の起動による承認の項を足す。staff の道具の読み取り（`git fetch origin main`、その PR の `gh pr view`、スレッドの状態を読む `gh api graphql` の 1 つの問い合わせ）と、その PR について staff が送る `/runpr` と `/fixpr` がその定義のとおりに行うネットワークの操作（マージは今のとおりマージの質問で人が選ぶ）。staff の道具自身は書き込みをしない（AC-38・AC-40）。`/mergemain` の項と同じ形にする |
| `CLAUDE.md` の「Claude Commands」 | `/staff` の行。Antigravity の入口を持たないコマンドに加える |
| `CLAUDE.md` の「Declare, don't infer」 | chief の画面の読み取りの例外の読む中身を足す（3.11.3） |
| `CLAUDE.md` の「Go Idioms」 | 状況の表の固定の語に「staff 稼働中」を加える |
| `.claude/commands/staff.md`（新） | 3.8 |
| `.claude/commands/runpr.md` | 3.7.2 |
| `.claude/commands/_context.md` | 送り先の表（3.12） |
| `.claude/commands/chief.md` | staff 稼働中の行の示し方、`--protocol` |
| `docs/dev/chief_architecture.md` | 1 章の構成要素に staff のサブコマンド、2 章の信頼の境界（祖先の照合）、3.5 の判定の表（staff の判定と chief の条件）、5.1 のサブコマンドの表と出力の型、6.4 の記録の表と依頼の記録の項目（AC-34） |
| `docs/dev/guides/chief_guide.md` | staff の章（使い方、staff の pane の作り方と記録のない間の振る舞い、解く操作と解く前に確かめること、止めた理由ごとの対処、`/effort` の既定の書き換え、新しい chief を入れ直す前に使わないこと、許可の規則の外の書き方の残る危険）、6 章の `ask` の規則 |
| `docs/dev/adr/0058-staff-workflow.md` | 決定 9 を足し、「結果」の送信の競合と記録の項を直す（本 PR で行う） |
| `docs/translation_glossary.md` | 要件書の PR で 9 行が入っている（AC-41）。本書の新しい用語（staff のサブコマンド、祖先の照合など）は設計の中の語なので足さない |

### 3.16. 既存のテストへの影響

| テスト | 変わる理由 |
|---|---|
| `internal/chief/routing_test.go` | 表の見出しが 5 列になり、staff の行が足される |
| `internal/chief/network_test.go` | サブコマンドごとに走らせてよい外部のコマンドの一覧に、staff のサブコマンドを足す。staff のサブコマンドが走らせる `ps` を読み取りの一覧に足す |
| `internal/chief/herdr_test.go` の `PaneWriter` | 書いてよい pane の決め方を差し替える形にする |
| `internal/chief/send_test.go` | 記録の書き手を差し替える形にする。Claude Code の `/effort` の段 |
| `internal/chief/autosend_test.go`・`conflict_test.go`・`reset_test.go`・`request` の送信のテスト | staff 稼働中で送らない場合と、staff の pane を候補から外す場合を足す。今の場合は変わらない |
| `internal/chief/table_test.go`・`pending_test.go`・`removal_test.go` | staff 稼働中の行 |
| `internal/chief/screen_test.go`・`transcript_test.go` | 状態行の effort、effort の切り替えの記録、質問への答え |
| `cmd/chief/main_test.go` | サブコマンドとフラグの表 |
| `_context.md` を読むガード（`internal/planmarker` と `internal/decide` の旧値の読み方、「Harness model mapping」の読み方） | 変えた表で読み方が変わらないことを確かめる |

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 止めた理由の種類（AC-27）

```go
// StopReason is why the staff tool stopped a workflow. The zero value is
// unreadable, so a reason never set reads as a stop.
type StopReason int

const (
	StopUnreadable          StopReason = iota // reading an external value failed (AC-28)
	StopStartCondition                        // a start condition failed (AC-01)
	StopRunprNoMerge                          // /runpr ended without a merge (AC-09)
	StopUndecided                             // no routing class, no pane, or a definition differs (AC-10, AC-11, AC-18)
	StopRoutingTable                          // the routing table cannot be read (AC-12)
	StopModelOrEffort                         // model or effort not confirmed or not matching (AC-14)
	StopHumanInput                            // a human input after the last command (AC-16)
	StopUnknownSend                           // a send whose arrival is unknown (AC-17)
	StopThreadsLeft                           // unresolved threads after /fixpr (AC-08, AC-23)
	StopFixprCap                              // the fourth /fixpr (AC-24)
	StopInputLeft                             // unsent text in the destination's input line (AC-15)
	StopNotStarted                            // the assignment did not start (AC-08a)
	StopTimeout                               // a wait ran past its limit (AC-25a)
	StopConflict                              // the PR has a merge conflict
	StopDrift                                 // the branch, HEAD, or base left the start conditions
)
```

-   **細かい理由:** 種類ごとに、出力に細かい理由の名前（`definition_differs`・`pane_ambiguous`・`unreadable_threads` など）を添える。名前は今の chief の理由の名前と同じものを使う（0143 の設計書の 4.1）。
-   **引数が不正（F-001）:** 道具の側では使い方の誤り（終了コード `2`）、定義の側では道具を呼ぶ前の拒みである。止めた理由の種類には入れない（ワークフローが始まっていないため）。

### 4.2. エラーの型

-   **拒み:** 祖先の照合に通らないときは `not_staff_pane` で拒む（終了コード `3`）。今の拒みの理由（`not_in_herdr`・`protocol_mismatch`・`no_state_base`）は staff のサブコマンドにも当たる。
-   **道具の失敗:** 記録を作れない、外部のコマンドの失敗は、今のとおり終了コード `1` とする。staff のセッションは送り直さずに示して終わる（3.8）。依頼の記録の始めを書いた後の失敗は、記録の終わりを書かずに残すので、次の起動で AC-01 の条件 8 の失敗になる。
-   **読めない値:** 外部の値を読めないときは、今の `errHerdrOutput`・`errGHOutput` などで包み、止めた理由を `StopUnreadable` にする。

### 4.3. 失敗の向き

-   どの読めない値も、送らない側に倒す。止めた後に送り続けない（AC-28）。
-   chief の側でも、staff 稼働中の記録と staff の pane の記録を読めないときは、送らない側に倒す（AC-37）。
-   入力を 1 つでも打った後に止めたときは、記録を残し、人の解く操作に任せる（AC-04・AC-05）。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。staff は製品（字幕、プロンプト、記事、API キー）を扱わない（要件書 4.2）。

### 5.2. 脅威モデル

図 5-1 は、開発用ツールの信頼の境界での脅威と、それを止める守りを示す。矢印 A → B は、A が B を試みるか、A が B を止めることを表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    REVIEW[("レビューの文・PR の説明")]
    CCW["Claude Code のワーカー"]
    OCW["OpenCode のワーカー"]
    T1["staff-next を呼んで<br>依頼を送らせる"]
    T2["staff を起動するか<br>staff 稼働中を解く"]
    T3["定義を書き換えて<br>push する"]
    T4["状態のディレクトリの<br>記録を偽る"]
    G1["祖先の照合"]
    G2["ask の規則"]
    G3["起動の定義との比較<br>と定義の一致"]
    G4["止める側に倒す読み方"]

    REVIEW --> CCW
    REVIEW --> OCW
    CCW --> T1
    CCW --> T2
    OCW --> T1
    OCW --> T2
    CCW --> T3
    OCW --> T3
    CCW --> T4
    OCW --> T4
    G1 --> T1
    G1 --> T2
    G2 --> T2
    G3 --> T3
    G4 --> T4

    class REVIEW data
    class CCW,OCW,T1,T2,T3,T4 problem
    class G1,G2,G3,G4 enhanced
```

**凡例（図 5-1）**

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    L1[("信頼できない文字列")]
    L2["脅威を起こしうるものと脅威"]
    L3["守り"]

    class L1 data
    class L2 problem
    class L3 enhanced
```

| 脅威 | 守り | 残るもの |
|---|---|---|
| T1: ワーカーが `staff-next` を呼んで依頼を送らせる | 祖先の照合（3.3）。ワーカーは staff の pane のプロセスの子孫でない。環境変数を偽っても通らない | なし（同じ pane のプロセスは通るが、それは staff のセッション自身） |
| T2: ワーカーが staff を起動するか、staff 稼働中を解く | Claude Code のワーカー: `ask` の規則（AC-39）。どのワーカーも: 祖先の照合（`staff-start` は呼んだ pane を staff の pane とし、その pane のエージェントが Claude Code でなければ拒むので、OpenCode のワーカーは起動できない。`staff-release` は記録の staff の pane の子孫でなければ拒む） | Claude Code のワーカーが、規則の外の書き方で自分の pane を staff の pane として起動しうる（5.4） |
| T3: `/fixpr` の依頼が定義を書き換えて push し、次の staff の `/runpr` で人が読んでいない定義が走る | 起動の定義との比較（AC-11）、fixpr の手順の定義の一致、`work_tree_dirty` | 比べない参照先（`CLAUDE.md`、`_lib/*`）の書き換え（0143 と同じく受け入れる） |
| T4: 記録を偽る | 読めない記録は止める側に倒す。偽った staff 稼働中の記録は chief を止める向きにだけ働く | 偽った staff の pane の記録で chief が staff の pane へ送りうる（決定 4） |

### 5.3. 守ること

-   **送る入力:** AC-13 の 6 種類だけで、型から組み立てる（3.10.1）。
-   **出力と記録:** 宣言した種類、pane と PR の識別子、コミット、数、時刻だけで、ワーカーの文、PR のタイトルと説明、スレッドの本文を含まない（AC-32、要件書 4.2）。
-   **GitHub の応答:** chief と 0143 が今読む形だけを受け付ける。スレッドは解決済みかどうかだけを読む（`internal/chief/threads.go`）。
-   **秘密:** 読まず、出力にも記録にも含めない。
-   **ネットワーク:** staff の道具は読み取りだけ（AC-38）。

### 5.4. 残る危険

-   **規則の外の書き方での起動と解除:** パスで書いた呼び出しには `ask` の確認が出ない（要件書 4.2）。祖先の照合が、別の pane からの起動と解除を止めるので、残るのは「ワーカーが自分の pane で staff を起動する」ことだけになる。そのとき送り先の種類の pane がほかにあれば送りうる（Claude Code のワーカーの pane で staff を起動すると、その pane を除いた Claude Code の pane がもう 1 つあるときに送りうる）。起動はその PR の runpr のワークフローだけを進め、送る入力は型で限られる。
-   **解いた後に遅れて始まる依頼:** 3.9。
-   **OpenCode の pane の会話:** 人がその pane で続けた会話は、次の依頼の `/new` で消えうる（要件書 1 節）。
-   **古いブランチの `/runpr`:** `--staff` を知らない `runpr.md` は、今の `/runpr` として走りうる（要件書 1 節）。
-   **偽った staff の pane の記録:** 決定 4。
-   **`/effort` の既定の書き換え:** 3.11.1。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. 起動から終わりまで

```mermaid
sequenceDiagram
    actor Human as 人
    participant Staff as "staff のセッション"
    participant Tool as "chief の道具<br>(staff のサブコマンド)"
    participant Herdr as Herdr
    participant Worker as "ワーカーの pane"
    participant GH as "git・gh"

    Human->>Staff: /staff PR
    Staff->>Tool: staff-start (ask の確認)
    Tool->>Herdr: pane とプロセスを読む
    Tool->>GH: fetch・PR・スレッド
    Tool-->>Staff: 起動できた・staff の行のパターン
    loop ワークフローが終わるか止まるまで
        Staff->>Tool: staff-next (背景の実行)
        Tool->>GH: 状態を読む・次の手順を決める
        Tool->>Herdr: 送る前の待ち・送り先の確かめ
        Tool->>Worker: /clear・/model・/effort・コマンド
        Tool->>Herdr: 始まりと終わりを待つ
        Tool->>GH: 結果を読む
        Tool-->>Staff: assigned・waiting_human・ended・stopped
        Staff-->>Human: 示す
    end
```

矢印 A → B は、A が B を呼ぶか、B に入力を送ることを表す。点線の矢印は、呼び出しの戻りを表す。

### 6.2. 人の答えを待つとき

```mermaid
sequenceDiagram
    actor Human as 人
    participant Staff as "staff のセッション"
    participant Tool as "staff-next"
    participant Worker as "ワーカーの pane"

    Tool->>Worker: 状態を読む
    Worker-->>Tool: 質問で止まっている
    Tool-->>Staff: waiting_human (pane の ID)
    Staff-->>Human: どの pane が答えを待つかを示す
    Staff->>Tool: staff-next (背景の実行)
    Human->>Worker: 答える
    Tool->>Worker: 状態を読む
    Worker-->>Tool: 動いている → 入力を待つ
    Tool-->>Staff: assigned など
```

矢印の意味は 6.1 と同じである。

### 6.3. 解く操作

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    Start(["人が staff の pane で staff-release を呼ぶ"]) --> Ask{"ask の確認を許すか"}
    Ask -->|"許さない"| End1(["何もしない"])
    Ask -->|"許す"| Anc{"祖先に staff の pane があるか"}
    Anc -->|"ない"| End2(["拒む"])
    Anc -->|"ある"| Idle{"ほかのエージェントが<br>すべて入力を待つか"}
    Idle -->|"いいえ・読めない"| End3(["解かずに pane を示す"])
    Idle -->|"はい"| Close["ロックの中で依頼の記録を閉じ、<br>staff 稼働中の記録を消し、<br>staff の pane の記録を置き換える"]
    Close --> End4(["解いた"])

    class Ask,Anc,Idle process
    class Close enhanced
```

矢印 A → B は、A の次に B を行うことを表す。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **ワークフローの定義:** 3.1 の表のすべての組と、表にない組が止めることを、表のテストで確かめる。`/fixpr` の回数の上限（3 回で止まり、4 回目を送らない）。
-   **祖先の照合:** 偽の `ps` と Herdr の出力で、祖先にあるとき・ないとき・前面のプロセスグループが違うとき・たどる段の上限を超えるとき・`ps` の出力の形が違うとき。`HERDR_PANE_ID` を偽っても通らないこと。
-   **依頼の手順:** 3.10 の段ごとの止める理由と、`waiting_human` の後に続ける段の決め方。送った後に止めたときに記録を残し、送る前に止めたときに解くこと（AC-04）。
-   **送信:** Claude Code の `/effort` の段と確かめ、OpenCode の effort の照合、staff の pane へ書かないこと、送信の停止を書かないこと。
-   **読み取り:** 状態行の effort、effort の切り替えの記録、質問への答えの見分けを、実画面と実際の transcript の標本で確かめる。
-   **送り先の表:** 5 列の表、Effort の値、staff の行の Model の文法、知らない値の表を拒むこと、chief の行の送り先が変わらないこと（AC-06a）。
-   **chief の変更:** staff 稼働中で送らないこと（送信、自動送信、コンフリクト、リセット、中継）、staff の pane を候補から外すこと、古い記録で要確認になること、記録の pane がないときに消すこと、削除の候補にしないこと。
-   **記録:** 上書きしないこと、知らない項目を拒むこと、片付けが終わりのない記録を消さないこと。

各テストは、`CLAUDE.md` の「Every test must be able to fail for its stated reason」のとおり、守るものを壊して落ちることを確かめる。

### 7.2. 結合テスト

-   chief の今のテストの形（偽の Herdr・git・gh を記録して答える `recorder`）で、起動から終わりまで（fixpr の手順 → runpr の手順 → マージ）、スレッドが残って止まる場合、質問で止まって続ける場合を走らせる。
-   chief と staff が同じ worktree のロックを取り合う場合に、chief が staff 稼働中を読み直して送らないこと。

### 7.3. 文書のガードのテスト

-   `.claude/settings.json` の `ask` の規則と `staff.md` の呼び出しの形（`CLAUDE.md` の「Document tests」の例外の、信頼の境界で走らせるコマンド）。
-   `chief_guide.md` の値の表のプロトコル番号と `staff.md` の `--protocol`。
-   `runpr.md` の差分は、`diff` の確かめで記録する（AC-22）。

### 7.4. 実地の確かめ

-   実際の Herdr の workspace で、staff の pane から起動し、Claude Code と OpenCode のワーカーへ依頼を送り、マージまで進めること。ワーカーの pane から `chief staff-next` を呼んで拒まれること。
-   `/effort` の記録と状態行の effort の標本を採ること。

### 7.5. セキュリティのテスト

-   5.2 の T1・T2・T4 を、単体テストで再現して止まることを確かめる。

## 8. 実装の優先順位 (Implementation Priorities)

実装は、タスク 0143 の PR-6（chief の `/fixpr` の送信、定義の一致の確かめ、`work_tree_dirty`、送り先の表の 5 行、`paneinput.NewFixpr`）がマージされてから始める（要件書 5 章）。PR の順は次のとおりとし、PR の境界は計画で決める。

1.  **chief の側:** 送り先の表の Effort の列と staff の行と、chief の読み方（同じ PR で）。staff 稼働中の記録と staff の pane の記録の読み方と、chief が送らない条件、状況の表、削除の候補。chief のプロトコル番号を上げる。この PR の後は、新しい chief を入れ直すまで staff を使わない。
2.  **`/runpr` の staff mode:** `runpr.md` の変更と `diff` の確かめ。
3.  **staff の道具:** 祖先の照合、記録、ワークフローの定義、依頼の手順、effort の送信と読み取り、送信の手順の差し替え、`staff-release`。
4.  **staff のコマンドと承認:** `staff.md`、`.claude/settings.json`、`CLAUDE.md`、`chief_architecture.md`、`chief_guide.md`。

1 を先にするのは、staff が送り始める前に、chief が staff 稼働中の workspace に送らないことを入れておくためである。

## 9. 将来の拡張性 (Future Extensibility)

-   **タスクを通して進めるワークフロー（#1306）:** staff 稼働中の記録は workspace に結びつけ、依頼の記録は PR のない依頼を持てる形にしたので（3.6、H-13）、ワークフローの定義に手順（`/runplan` など）を足し、承認の範囲を変えるだけで済む。
-   **chief への報告（#930）:** chief は依頼の記録を 6 章の形で読める（AC-34）。
-   **ほかのハーネスの staff:** 起動の後の守り、chief との排他、staff の pane の見分け方はハーネスに依存しない（1.1）。Claude Code に依存して残るのは、`ask` の規則と staff の行のエージェントの決まりである。
-   **2 つ目のワークフロー:** 宣言ファイルを読む形にするかを、そのときに見直す（ADR-0058 の決定 2）。
-   **OpenCode の effort の切り替え（#1315）:** 今は照合だけで、切り替えは #1315 で扱う。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 採った方法 | 本書の場所 |
|---|---|---|
| H-01 staff の pane が chief の pane の選び方を崩さない | staff の pane の記録を chief が読み、pane のプロセスが合うときだけ候補から外す。記録の pane がなければ記録を消す | 3.6.2・3.13 |
| H-02 人がワーカーの pane で答えた入力の見分け | 質問への答えは今の読み方で人の入力に数えない（origin のない tool_result）。自由に打った答えは、宣言した選択肢と比べて見分け、見分けられなければ数える。staff が送った入力は、同じセッションの人の入力の行を送った入力と照らして除く | 3.11.2 |
| H-03 staff の `/runpr` の区別と止まる場面 | `/runpr <PR> --staff` を型の構築子で作る。`runpr.md` は 1 つの段落の規則で、`fixpr.md` を走らせる箇所と `fixpr` の報告から扱う箇所のすべての直前で止まる | 3.7 |
| H-04 画面と transcript の読み取りの例外の範囲 | 道具を `internal/chief` に置き、新しい読み取りを `screen` で始まるファイルに置く。例外の文には読む中身を足す | 3.11.3・決定 1 |
| H-05 道具の置き場所、コマンドの形、プロトコル番号 | `chief` のサブコマンド 3 つ。起動の後の守りは祖先の照合。`ask` は起動と解除だけ。規則の外の書き方の限りは 5.4 に書く。chief のプロトコル番号は上げる | 3.2・3.3・3.14・決定 1・決定 2 |
| H-06 staff 稼働中の記録と、残った記録の解き方 | 送信の停止と別の記録。作るのと解くのは staff のサブコマンドだけ。解く操作は、ほかのエージェントが入力を待つことを確かめてから解く | 3.6.1・3.9 |
| H-07 0143 の区分の判定とガードの使い方 | 区分は `fixprroute.Classify` をそのまま呼ぶ。エージェントの状態は送る前の待ち（AC-15）、コンフリクトは止める理由で満たし、人のレビューの終わりは起動が人のレビューの後であることで代える。0143 の PR-6 の後に実装する | 3.10・8 章 |
| H-08 staff のモデルの確かめ | staff の行の Model を照合パターンにし、セッションが自分のモデルの ID と照らして、合わなければ推奨を示して続ける。Claude のモデルの名前に限らない。DeepSeek の Anthropic 互換の API は公開の文書で確かめた | 3.4・3.12・決定 7 |
| H-09 待ち受けの時間の上限の値 | runpr の手順 120 分、fixpr の手順 60 分、送る前 30 分、始まり 60 秒。質問で止まっている時間は数えない | 決定 5・3.10 |
| H-10 staff 稼働中の排他と chief の送信の競合 | chief と同じワークスペースのロックを共有し、窓を残さない | 3.5・決定 3 |
| H-11 送り先の表の staff の行と chief の表の文法 | 5 列の表と staff の行を、chief の読み方の変更と同じ PR に入れ、プロトコル番号を上げる。staff の行の Model は照合パターンの文法 | 3.12・3.14 |
| H-12 staff 自身の pane の見分け方 | 祖先の照合で決めた pane とプロセスを、staff 稼働中を解いた後も残る記録に持たせる。画面の文字列は使わない。偽った記録は残る危険。記録のない間の振る舞いは利用ガイドに書く | 3.3・3.6.2・決定 4 |
| H-13 #1306 を妨げない形 | staff 稼働中を workspace に結ぶ。依頼の記録はワークフローの種類と手順とブランチを持ち、PR の番号を持たない記録も書ける | 3.6.1・3.6.3 |
| H-14 effort の切り替えと照合 | Effort の列を全行に置き、effort のない行は `-`。Claude Code は `/effort` と transcript の記録、OpenCode は状態行の最後の ` · ` の後と照合。chief は列を読むだけ | 3.10.1・3.11.1・3.12 |

## 付録 A. 受け入れ基準との対応

| AC | 本書の場所 |
|---|---|
| AC-01・AC-02 | 3.4、3.6.1、3.5 |
| AC-03・AC-04 | 3.1、3.10 の止めたときの記録 |
| AC-05 | 3.9、3.3 |
| AC-06・AC-06a | 3.4、3.8、3.12 |
| AC-07〜AC-09 | 3.1 |
| AC-08a | 3.10 の段 10・11 |
| AC-10・AC-11 | 3.10 の段 5・6 |
| AC-12 | 3.1、3.12 |
| AC-13・AC-14・AC-19 | 3.10.1、3.11.1 |
| AC-15・AC-16 | 3.10 の段 7・9、3.11.2 |
| AC-17 | 3.6.3、3.10 の段 2 |
| AC-18 | 3.10 の段 8 |
| AC-20〜AC-22 | 3.7 |
| AC-23・AC-24 | 3.1 |
| AC-25・AC-25a | 3.2.2、3.10、決定 5 |
| AC-26 | 3.8 |
| AC-27 | 4.1、3.10 |
| AC-28 | 4.3、3.6 |
| AC-29 | 3.2.3 |
| AC-30〜AC-34 | 3.6.3 |
| AC-35〜AC-37 | 3.5、3.13、3.6.2 |
| AC-38〜AC-40 | 3.2、3.3、3.15 |
| AC-41 | 3.15（要件書の PR で入っている） |
