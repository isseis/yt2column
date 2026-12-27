# アーキテクチャ設計書：staff をツールにし、staff の pane で作業を完結させる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-23 |
| Review date | 2026-12-25 |
| Reviewer | isseis |
| Comments | - |

対応する要件定義書: [01_requirements.md](01_requirements.md)。設計への引き継ぎ: [design_handoff.md](design_handoff.md)。

本書で `file:line` を付けて書く今の振る舞いは、commit `6c212c82c` のコードで確かめた。

## 1. 設計の全体像 (Design Overview)

staff は、人がシェルの pane で `chief staff runpr <PR>` を打つと動く 1 つのプロセスになる。プロセスの中は、ワークフローを進める部品、画面と入力を受け持つ部品、GitHub の状況を読む部品の 3 つに分かれ、並行して動く。

### 1.1. 設計原則

-   **進行と表示を分ける:** 送信の判断をする部品は staff の pane の描き方を知らず、描く部品はワーカーの pane へ何も送らない。表示のための読み取りの失敗や遅れは、進行に影響しない。
-   **今の規則を使い、作り直さない:** ワークフローの宣言、送る前の確かめ、依頼の終わりの読み方、chief の中継の判定は、今のものをそのまま使う。変えるのは、呼び出しごとに終わっていた待ちを、1 つのプロセスの中の待ちにすることである。
-   **分からなければ残す:** staff が始めた作業が終わったと確かめられないときは、staff 稼働中の記録を残す。作業中のワーカーの pane へ chief が送ることを避けるためである。
-   **信頼できない文を判断に混ぜない:** 問いの上に見えている文は専用の型で運び、照合値、記録、送る入力のどの型にも、それを入れる項目を作らない。
-   **端末は必ず戻す:** どの終わり方でも、ツールが後始末を実行できるかぎり、端末の設定と画面を起動の前の状態に戻す。

### 1.2. 概念モデル

次の図の矢印 A → B は、A が B へ値を渡すか、B を操作することを表す。緑の部品が、このタスクで足すか変えるものである。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    HUMAN["人（シェルの pane）"]
    VIEW["表示の部品"]
    ENGINE["進行の部品"]
    MONITOR["状況の読み取りの部品"]
    WORKER["ワーカーの pane"]
    RECORDS[("staff の記録")]
    GITHUB[("GitHub")]

    HUMAN -->|"番号と Enter"| VIEW
    VIEW -->|"一覧と問い"| HUMAN
    VIEW -->|"選んだ選択肢"| ENGINE
    ENGINE -->|"進み具合と問い"| VIEW
    ENGINE -->|"依頼と答えのキー"| WORKER
    WORKER -->|"状態と画面"| ENGINE
    ENGINE -->|"書く・読む"| RECORDS
    GITHUB -->|"判定に使う値"| ENGINE
    GITHUB -->|"表示だけに使う値"| MONITOR
    MONITOR -->|"状況"| VIEW

    class RECORDS,GITHUB data
    class HUMAN,WORKER process
    class VIEW,ENGINE,MONITOR enhanced

    subgraph Legend["凡例"]
        L1[("データ")]
        L2["今ある者・部品"]
        L3["足すか変える部品"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

### 1.3. 設計の際に決めたこと（2026-12-23）

人に尋ねて決めたことと、要件からほぼ 1 つに決まるので設計の中で決めたことを分けて書く。後者は PR のレビューで確かめる。

**人に尋ねて決めたこと:**

-   **端末の読み書き（H-02）:** 標準ライブラリの `syscall` で端末の設定を直接読み書きし、新しいパッケージ `internal/terminal` に閉じ込める。
    -   理由: Enter の前に選択肢の名前を示す（AC-25a）には、1 文字ずつ読む設定が必要である。外部のライブラリは使えない。`syscall` による設定の読み書き、大きさの読み取り、Enter なしの 1 文字の読み取り、設定の復元は、macOS（arm64）の疑似端末で試作して動くことを確かめた。
    -   採らなかった案: `/bin/stty` を子プロセスで呼ぶ案。復元が子プロセスの成否に左右され、大きさを読むたびにプロセスが増える。
    -   ADR: なし。タスクの中で閉じるためである。
-   **描き直し（AC-42・AC-44・AC-45）:** 代替画面（`vim` などと同じ別の画面）に全体を描き直し、終わるときに元の画面へ戻って、最後の一覧と理由を書く。
    -   理由: pane の幅が変わっても古い行が残らない。
    -   採らなかった案: 元の画面の下の数行を書き換える案。幅を狭めると行が折り返し、古い行が残る。
    -   ADR: なし。タスクの中で閉じるためである。
-   **起動できる者の確かめ（H-01）:** 要件の確かめに加えて、呼び出し元の pane の前面のプロセスグループが `chief staff` 自身であることを条件にする。要件の AC-09 の「呼び出したプロセスのある pane が決まる」ことは、祖先だけでなく前面のプロセスでも確かめるものとする。
    -   理由: 要件の確かめは、Herdr の「この pane にエージェントがいる」という宣言に頼る。Herdr が知らないエージェントの pane や、宣言を外された pane は、シェルの pane と見分けられない。エージェントが前面で動いていれば、その子から呼んだ `chief` のプロセス ID は前面のプロセスグループの ID と一致しないので、宣言がなくても拒める。
    -   代わりに失うもの: スクリプトやほかのコマンドに包んだ起動と、ジョブ制御のないシェルからの起動は、人が打ったものでも拒む。
    -   ADR: [ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 9 と「結果」を更新した。
-   **確かめていない外部の振る舞い（H-01・H-06）:** 3.10 節の振る舞いを、実装の最初の段階で人と一緒に確かめる。外れたときは設計に戻る。H-06 に当たる (b) の時期は、下の「実装の際に決めたこと（2026-12-23）」で改めた。
    -   理由: どれも、外れても staff は送らずに止まるか、記録を残して終わる作りにする。確かめるには人が pane を操作する必要があるが、そのために設計書の PR を待たせるほどの危険はない。
    -   ADR: なし。確かめる時期の決定だからである。
-   **staff が始めた作業の覚え方（H-03）:** 中継した答えで動き出した作業は、プロセスの中だけで覚え、新しい記録を作らない。
    -   理由: 1 つのプロセスが始めから終わりまでを進めるので、読む者はそのプロセスだけである。強制終了で忘れても、staff 稼働中の記録が残るので chief は送らず、解く操作はワーカーの状態を読み直す。
    -   採らなかった案: 中継した答えの記録を足す案。書式、読み取り、掃除、古い版の扱いが増えるが、読む部品がない。
    -   失うもの: 中継したことは記録に残らないので、staff の pane で選んだ答えと、ワーカーの pane で打った答えは、後から見分けられない（5.2 節）。
    -   ADR: なし。タスクの中で閉じるためである。
-   **止めるシグナル（H-03）:** `internal/signalrun` を使わず、staff 専用の扱いを作る。子プロセスは別のプロセスグループで動かす。
    -   理由: `signalrun` は 2 回目のシグナルを既定の動作に任せる（`internal/signalrun/signalrun.go:31-41`）ので、端末の設定と代替画面が戻らない。また、`chief` の子プロセスは同じプロセスグループで動く（`internal/chief/runner.go:161-171` は `ProcessGroup` を指定しない）ので、端末の Ctrl-C が送信中の `herdr` にも届き、送れたかどうかが分からなくなる。
    -   ADR: なし。タスクの中で閉じるためである。
-   **表示の部品の置き場所:** `internal/chief` の中に置き、進行の部品とはインターフェースで分ける。
    -   理由: 文字幅の計算、無害化、折り返し（`textwidth.go`・`sanitize.go`・`table.go`）を、公開せずに使える。
    -   採らなかった案: 新しいパッケージに分ける案。`internal/chief` の内部の部品をいくつも公開することになる。
    -   ADR: なし。タスクの中で閉じるためである。

**設計の中で決めたこと（PR のレビューで確かめる）:**

-   **古い記録の見分け（H-10）:** staff の記録の版を 1 つ上げ、前の版を「今の `/staff` が残した記録」とする。詳しくは 3.8 節に書く。
    -   ADR: なし。入れ替えの 1 回だけのことだからである。
-   **状況の読み取り（H-08）:** 30 秒ごとに、PR の状態、未解決のスレッドの数、CI の状態を並行して読む。CI は `internal/ghci` で読む。
    -   理由: 要件の範囲（5 秒より長く 2 分以下）の中で、1 時間に 360 回ほどの読み取りに収まる。
    -   ADR: なし。定数の値と、今ある部品の利用だからである。
-   **CI の知らない値（H-08）:** `ghci.Result` に、GitHub が定めた値にない `status` か `conclusion` があったことを示す項目を足す（3.9 節）。
    -   理由: 要件 4.2 節は、決めた値に一致しない CI の値を「不明」と示すことを求めるが、今の `ghci` の結果からは、知らない値があったことが分からない。
    -   影響: `ghci` は `mergepr` と `fixprguard` も使うが、2 つが読む項目は変えないので、判定は変わらない。`CLAUDE.md` にある `ghci` の例外の説明は変わる（3.13 節）。
    -   採らなかった案: 知らない値を、今の `ghci` のとおり実行中か失敗と示す案。要件 4.2 節に合わない。
    -   ADR: なし。項目を 1 つ足すだけで、ほかの使い手の判定を変えないためである。
-   **中継の共有（H-05）:** chief の中継のうち、送れる問いかの判定、照合、キー入力、送った後の確かめを 1 つの部品にし、chief と staff が使う。
    -   理由: 要件 4.5 節が同じ規則を 1 つの実装で使うことを求める。staff 稼働中の確かめと chief の送信の記録は、chief だけのものなので部品の外に残す。
    -   ADR: なし。規則は [ADR-0046](../../dev/adr/0046-chief-of-staff.md) のまま変わらないためである。
-   **問いの上の文の範囲（H-04）:** 問いの枠より上に見えている行のすべてとし、中身では選ばない。高さが足りないときは、問いに近い行を残す。
    -   理由: 中身で選ぶと、信頼できない文の内容で動作を選ぶことになる。
    -   ADR: なし。[ADR-0046](../../dev/adr/0046-chief-of-staff.md)「画面と transcript の読み取り」の範囲の中の決め方だからである。
-   **待ち受けの間の起動できる者の確かめ:** 送る直前だけで行い、5 秒ごとの確かめはやめる。
    -   理由: 5 秒ごとの確かめ（`internal/chief/staff.go:714` の `pollCaller`）は、起動と次の依頼が別のプロセスだったときに、staff のセッションが替わったことを見つけるためのものだった。1 つのプロセスでは、要件が定める送る直前の確かめ（AC-12）で足りる。
    -   ADR: なし。ADR-0058 の決定 9 は、送る直前のやり直しだけを定めているためである。
-   **終了コード（H-09）:** 止まったときの値として `4` を足す。
    -   理由: 今の値は `0`〜`3` である（`cmd/chief/main.go:35-40`）。
    -   ADR: なし。値の決定だからである。

**実装の際に決めたこと（2026-12-23）:**

-   **pane を閉じたときの後始末（3.7 節、3.10 節の (d)）:** pane を閉じたときと端末が切れたときも、ほかのシグナルと同じ後始末を始めるが、終わることは約束しない。間に合わなければ記録が残り、`chief staff release` で解く。
    -   理由: 3.10 節の (d) の確かめで、プロセスは最初のシグナルから 0.5 秒ほどで強制終了された。後始末の上限の 10 秒には足りない。
    -   採らなかった案と失うもの: [01_requirements.md](01_requirements.md) の「実装の際に決めたこと（2026-12-23）」に書いた。
    -   ADR: [ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 9 を更新した。
-   **中継した答えの形を確かめる時期（3.10 節の (b)）:** 実装の最初の段階から、staff の中継を作る PR-6 の最初に移す。
    -   理由: 今の Claude Code の問いの画面を chief が読めず、chief の中継で答えられない。読み取りの修正は今の chief にも必要なので、[#1477](https://github.com/isseis/yt2column/issues/1477) に分けた。それまでの PR は (b) に依存しない。
    -   採らなかった案: 修正が入るまで実装を始めない案。(b) に関係のない作業まで待つことになる。
    -   代わりに失うもの: (b) が外れると、PR-2〜PR-5 の後で設計に戻ることになる。
    -   ADR: なし。確かめの時期はタスクの中で閉じるためである。
-   **端末の設定（3.3 節）:** 1 文字ずつ読む間に `IEXTEN` も外す。
    -   理由: 残すと、macOS では Ctrl-O で最後の一覧と解き方まで消えうる。Ctrl-S と同じ扱いにする。
    -   採らなかった案: 設計のままにして、既知の制限とする案。防ぐ手間が小さい。
    -   ADR: なし。タスクの中で閉じるためである。
-   **対応する Linux（3.3 節）:** amd64 と arm64 に限る。理由は [01_requirements.md](01_requirements.md) の「実装の際に決めたこと（2026-12-23）」に書いた。
    -   ADR: なし。タスクの中で閉じるためである。

**実装の際に決めたこと（2026-12-24）:**

-   **入れ替わった問いの入力（3.9 節）:** 前の問いと入れ替えて示した問いは、書いてから 1 秒の間に打たれた入力を捨てる。
    -   理由: 問いの前の入力を捨てるだけでは、書いてから約 0.1 秒で受け付けが始まる。人が前の問いに向けて打った番号と Enter が、新しい問いの答えになりうる。
    -   採らなかった案: 今のままにして、残る危険とする案。防ぐ手間が小さく、失うのは入れ替わりの直後の 1 秒の入力だけである。
    -   ADR: なし。タスクの中で閉じるためである。

### 1.4. 引き継ぎの項目の扱い

| 項目 | 採った方法 | 書いた節 |
|---|---|---|
| H-01 | 祖先、Herdr の宣言、前面のプロセスグループの 3 つで決める。`release-agent` などで宣言を外せるかは、調べる操作が許可の確認で拒まれたので確かめていない。外せても、前面の確かめで多くを拒める | 3.2、3.10、5.2 |
| H-02 | `internal/terminal` で端末の設定を読み書きする | 3.3 |
| H-03 | staff 専用のシグナルの扱い、別のプロセスグループの子、残っている作業をプロセスの中で覚えること | 3.6、3.7、6.4 |
| H-04 | 問いの枠より上の行のすべてを、表示だけに使える型で返す | 3.5 |
| H-05 | 判定、照合、キー入力、送った後の確かめを共有し、記録と pane の守りを差し替える | 3.4 |
| H-06 | 今の読み方をそのまま使う。残り方は PR-6 の最初に確かめる | 3.10 |
| H-07 | 問いを画面に出す前に、待ちの記録を書く | 3.4、6.2 |
| H-08 | `internal/ghci` を使い、30 秒ごとに並行して読む | 3.9 |
| H-09 | `chief staff` を契約の別の節に分け、終了コード `4` を足す | 3.1、4.3 |
| H-10 | 記録の版を上げ、プロセスの項目を外す。前の版は、終わった記録だけ中身も読み、終わっていないものは種類だけを見分ける | 3.8 |

**実装の際に決めたこと（2026-12-26）:**

-   **状況の行と問いの上の文の優先（3.9 節）:** 高さが足りないときは、問いの上の文の本文が 1 行以上残るときだけ、状況の行を出す。
    -   理由: 上の文は、マージの要約のように、答えを決めるための情報である。状況の行は、入るときは通常どおり示せる。
    -   採らなかった案: 状況の行を常に先に置く案は、上の文が省いた行数の表示だけになることがある。上の文をすべて置いた残りにだけ出す案は、長い要約があると状況が出ず、AC-40 を満たさないことが多い。
    -   ADR: なし。画面の中で閉じる決定である。
-   **キー入力の読み取りの止め方（3.3 節）:** 入力が届くのを `select` で短い時間だけ待ち、届いているときだけ読む。
    -   理由: `SIGSTOP` で止められた間に、シェルが端末の設定を元に戻す。端末の設定だけに頼ると、再開した読み取りが 1 行の入力を待ち続け、後始末の途中なら、最後の一覧と解き方を示せず、代替画面も残る。
    -   採らなかった案: 端末の設定（`VMIN` と `VTIME`）だけに頼り、上の問題を既知の制限とする案。
    -   ADR: なし。タスクの中で閉じるためである。
-   **後始末の間の `SIGTERM`・`SIGHUP`（3.7 節）:** シグナルによらずに始まった後始末にも、受けた時から 10 秒の上限を付ける。後始末は切り上げない。
    -   理由: ワークフローがひとりでに終わったときの後始末には上限がなく、排他を待つ最長 3 分ほどの間、`kill` が効かない。
    -   採らなかった案: 何もしない案。人のキー（Ctrl-C）でしか終わらせられない。
    -   ADR: なし。タスクの中で閉じるためである。
-   **終わり方の種類と作業の状態の組み合わせの確かめ（7.1 節）:** 残っている作業の部品では作業の状態だけの表で確かめ、組み合わせの表は、終わり方から記録の扱いを決める処理を作る段階で確かめる。
    -   理由: 残っている作業の部品は、終わり方を受け取らない。終わり方で扱いが分かれるのは、staff 稼働中を作る前に止まったときとパニックのときで（6.3 節、4.4 節）、それを決める処理は進行の側にある。
    -   採らなかった案: 組み合わせの表をやめ、扱いが分かれる場合だけを個別に確かめる案。設計が求めた確かめが減る。
    -   ADR: なし。タスクの中で閉じるためである。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

次の図の実線の矢印 A → B は、A が B を呼ぶか使うことを表す。点線の矢印は、このタスクでなくなる関係を表す。緑は足すか変える部品、紫は新しいパッケージ、赤はなくなるものである。

```mermaid
flowchart TB
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    OLD["/staff のセッション"]
    MAIN["cmd/chief"]
    TERM["internal/terminal"]
    GHCI["internal/ghci"]

    subgraph CHIEF["internal/chief"]
        ENGINE["進行（staff.go・staff_relay.go・staff_work.go）"]
        SIGNAL["シグナルと一時停止（staff_signal.go）"]
        SCREEN["画面の読み取り（screen*.go）"]
        FLOW["ワークフローの宣言（staff_workflow.go）"]
        CALLER["起動できる者の確かめ（staff_ancestry.go）"]
        VIEW["表示（staff_view.go）"]
        MONITOR["状況の読み取り（staff_monitor.go）"]
        RELAY["中継の共有の部品（relay_core.go）"]
        CHIEFRELAY["chief の中継（relay.go）"]
        SEND["送信（send.go）"]
        RECORDS["記録（staff_records.go）"]
    end

    STATE[("状態のディレクトリ")]
    HERDR["herdr"]

    OLD -.-> MAIN
    MAIN --> ENGINE
    ENGINE --> SIGNAL
    ENGINE --> MONITOR
    ENGINE --> SCREEN
    RELAY --> SCREEN
    SIGNAL --> TERM
    ENGINE --> FLOW
    ENGINE --> CALLER
    ENGINE --> VIEW
    ENGINE --> RELAY
    ENGINE --> SEND
    ENGINE --> RECORDS
    VIEW --> TERM
    MONITOR --> GHCI
    MONITOR --> VIEW
    CHIEFRELAY --> RELAY
    RECORDS --> STATE
    CALLER --> HERDR
    RELAY --> HERDR
    SEND --> HERDR

    class STATE data
    class HERDR process
    class MAIN,SEND,GHCI,ENGINE,SIGNAL,SCREEN,FLOW,CALLER,VIEW,MONITOR,RELAY,CHIEFRELAY,RECORDS enhanced
    class TERM newpkg
    class OLD problem

    subgraph Legend["凡例"]
        L1[("データ")]
        L2["変えない部品"]
        L3["足すか変える部品"]
        L4["新しいパッケージ"]
        L5["なくなるもの"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
    class L5 problem
```

### 2.2. プロセスの中の分担

1 つのプロセスの中で、次の 3 つの部品を並行して動かす。どれか 1 つが外のコマンドの返事を待っていても、ほかは止まらない（要件 4.1 節）。シグナルは、この 3 つとは別に受け取る。端末への書き込みが詰まっていても（端末の側が出力を読まないときなど）、止めるシグナルに反応するためである。

| 部品 | 受け持つこと | しないこと |
|---|---|---|
| 進行 | 起動の条件、手順の判定、送信、終わりの待ち、問いの検出、答えの送信、記録、終わりの扱い | 端末の読み書き |
| 表示 | 画面を描くこと、キーの受け取り、経過時間 | pane への送信、記録、外のコマンドの実行 |
| 状況の読み取り | PR・スレッド・CI の読み取り | 進行への値の受け渡し |

pane へ入力を送るのは進行の部品だけである。進行の部品は状況の読み取りを始めさせ、止めさせるだけで、結果は受け取らない。結果は表示の部品だけに渡る。AC-41 の「次の手順の判定に影響しない」は、この経路を作らないことで満たす。

### 2.3. データの流れ

次の図は、起動から問いの中継、終わりまでの流れである。矢印は、呼び出しか値の受け渡しを表す。

```mermaid
sequenceDiagram
    participant H as 人
    participant V as 表示
    participant E as 進行
    participant W as ワーカーの pane
    participant R as 記録

    H->>E: chief staff runpr PR番号
    E->>E: 起動できる者と 9 つの条件を確かめる
    E->>R: staff 稼働中を作る
    E->>V: 進み具合
    E->>R: 依頼の始まりを書く
    E->>W: 依頼を送る
    loop 5 秒ごと
        E->>W: 状態を読む
    end
    W-->>E: 問いで止まった
    E->>R: 待ちの記録を書く
    E->>V: 問いと上の文
    H->>V: 番号と Enter
    V->>E: 問いの番号と選択肢の番号
    E->>W: 読み直して一致したらキーを送る
    W-->>E: 依頼が終わった
    E->>R: 依頼の終わりを書く
    E->>E: PR のマージを確かめる
    E->>R: staff 稼働中を解く
    E->>V: 終わりの一覧
    V->>H: 元の画面に一覧と結果を書く
```

## 3. コンポーネント設計 (Component Design)

### 3.1. コマンドの形と契約

`chief staff` は、人が打つコマンドとして、`chief` のほかのサブコマンドの契約（`--protocol` を取り、JSON を 1 つ出す）とは別の契約にする。`cmd/chief` は、最初の引数が `staff` のとき、フラグの解釈に入る前に専用の解釈に回す。

| 項目 | `chief staff` の契約 |
|---|---|
| 引数 | `runpr <PR>` か `release` だけ。フラグは 1 つも取らず、`--protocol` も使い方の誤りにする（AC-56） |
| `<PR>` | AC-04 の形。判定は今の `fixprguard.ParsePRNumber` を使う |
| 標準出力 | 人向けの日本語の表示。形は契約に含めず、ほかのプログラムが読むことを想定しない |
| 標準エラー出力 | 使い方の誤り、拒んだ理由、ツールの失敗の説明（日本語） |
| 終了コード | 4.3 節の表 |

確かめの順序は、引数、標準入出力が端末であること、起動できる者、の順とする。引数の誤りでは何も読まない。端末でないときと、起動できる者の確かめを通らないときは、状態のディレクトリを作らず、ネットワークの操作もしない（AC-11）。

今の `--protocol` を持つ形をそのまま使わない理由は、AC-56 がそれを拒むことと、人向けの描き直しの表示は 1 つの JSON にならないことである。

`cmd/chief` は、引数を解釈し、次の関数を呼び、結果の種類を終了コードに置き換えるだけである。端末を開くこと、部品の組み立て、人への表示は `internal/chief` が行う。

```go
// StaffExit is the result of one chief staff call. The zero value is a failure
// of the tool.
type StaffExit int

const (
	StaffExitFailure StaffExit = iota
	StaffExitEnded    // the PR was merged or closed, and the run ended
	StaffExitReleased // released
	StaffExitRefused  // refused without changing anything
	StaffExitStopped  // stopped, or stopped by the human
)

// StaffIO is the standard input, output, and error of the pane the tool was
// started in.
type StaffIO struct {
	In, Out, Err *os.File
}

// StaffDeps is what the entry point passes. It does not include the state
// directory (Store).
type StaffDeps struct {
	Env      Env
	Commands Commands
	Now      func() time.Time
}

func RunStaff(deps StaffDeps, tty StaffIO, pr fixprguard.PRNumber) StaffExit
func ReleaseStaff(deps StaffDeps, tty StaffIO) StaffExit
```

ほかのサブコマンドが使う `Deps`（`internal/chief/snapshot.go`）を受け取らないのは、`Deps` が開いた `Store` を持ち、`OpenStore`（`internal/chief/records.go:131`）が状態のディレクトリを作るためである。`internal/chief` は、起動できる者の確かめが通った後に `Store` を開く。開けなかったときの文も `staff_text.go` から引く。

**副作用の範囲:** `runpr` は、起動の条件がすべて成り立った後にだけ、記録を書き、pane へ送る。`release` は記録だけを変え、pane にもネットワークにも何も送らない。

### 3.2. 起動できる者の確かめ

今の 3 つの確かめ（`identifyStaffCaller`・`checkStaffNextCaller`・`checkStaffReleaseCaller`。`internal/chief/staff_ancestry.go`）を、起動・送る直前・解く操作で共通の 1 つにする。プロセスの一覧の読み取り（macOS の `/bin/ps`、Linux の `/proc`）と、祖先をたどる部品は、そのまま使う。

```go
// staffCaller is the pane and workspace of a caller that passed the check. Only
// the check function can make one (guardedTypes).
type staffCaller struct {
	pane      PaneID
	workspace string
}
```

ツール自身のプロセス ID は、今の `Env.PPID`（`internal/chief/records.go`）の隣に足し、入口が渡す。

次の条件がすべて成り立つときだけ通す。値を 1 つでも読めなければ拒む。

1.  worktree の root で動く pane が、ただ 1 つの Herdr の workspace にある。
2.  その workspace の中で、シェルのプロセスがツールの祖先にある pane がちょうど 1 つある。
3.  その pane に、Herdr がエージェントを宣言していない。
4.  その pane の前面のプロセスグループの ID が、ツール自身のプロセス ID と等しい（ツールがそのグループのリーダーである）。

リーダーであることを見るのは、エージェントが子プロセスを自分と同じグループで動かすときに、その子の `chief` がエージェントと同じ前面のグループに入るためである。このときのリーダーはエージェントなので、拒める。pane の前面のプロセスグループは、今も使っている `herdr pane process-info` の値で知る（`internal/chief/herdr.go:734-739`）。人がシェルの pane で `sleep` を動かしている間に採ったサンプル（`internal/chief/testdata/herdr/pane-process-info-busy.json`）では、この値が `sleep` のプロセス ID と等しい。

送る直前には、同じ確かめをやり直し、起動のときと同じ pane であることも見る。1 回でも通らなければ送らずに止める（AC-12）。`bg` で再開したツールは、3.7 節のとおり、送る処理に進む前にもう一度止まる。

ワーカーの一覧からは、起動のときに決めた自分の pane をいつも除く。Herdr が後からこの pane にエージェントを宣言しても、staff が自分の画面をワーカーの問いとして読むことはなく、次に送る直前の条件 3 で止まる。

### 3.3. 端末のパッケージ

`internal/terminal` は、端末の設定、キー入力の読み取り、大きさと前面のプロセスグループの読み取りだけを扱う。`unsafe` を使うのはこのパッケージだけにする。OS ごとの違いはビルドの条件で分け、macOS と Linux（amd64 と arm64）以外では「対応していない」というエラーを返す。

```go
// Terminal is a terminal that remembers its settings from before the start.
type Terminal struct { /* unexported fields */ }

// Size is the number of columns and rows of the terminal.
type Size struct {
	Columns int
	Rows    int
}

// ErrNotTerminal means that a file passed in is not a terminal.
// ErrUnsupported means that terminals cannot be handled on this OS or CPU.
var (
	ErrNotTerminal = errors.New("not a terminal")
	ErrUnsupported = errors.New("terminal control is not supported on this system")
)

// Open checks that standard input and standard output are both terminals. It
// changes no setting.
func Open(in, out *os.File) (*Terminal, error)

// EnterKeyMode switches to settings that read input one character at a time
// without echoing it to the screen. It also turns off the setting by which
// Ctrl-S stops the output, and resumes output that was stopped. Input that
// arrived before the switch is discarded.
func (t *Terminal) EnterKeyMode() error

// ReadKeys reads the input that has arrived. With no input it returns 0 after a
// short time. No terminal read is left pending between calls.
func (t *Terminal) ReadKeys(p []byte) (int, error)

// Restore puts back the settings from before the start. It may be called any
// number of times. Input that has arrived is discarded. It does not wait for
// output that has not finished being written.
func (t *Terminal) Restore() error

// ReadSize reads the current size.
func (t *Terminal) ReadSize() (Size, error)

// ForegroundGroup reads the ID of this terminal's foreground process group.
func (t *Terminal) ForegroundGroup() (int, error)
```

-   **Ctrl-C・Ctrl-Z・Ctrl-\:** シグナルを出す設定は変えないので、`SIGINT`・`SIGTSTP`・`SIGQUIT` が届く。
-   **読み取りを止める方法:** 表示の部品は `ReadKeys` を繰り返し呼び、一時停止の前には次の呼び出しをやめる（3.7 節）。入力が届くのを一定の時間だけ待ち（`select`）、届いているときだけ読む。1 文字ずつ読む端末の設定（`VMIN` と `VTIME`）だけに頼ると、`SIGSTOP` で止められた間にシェルが設定を戻したとき、再開した読み取りが 1 行の入力を待ち続けるためである。標準ライブラリの読み取りの期限（`SetReadDeadline`）を使うには、端末をノンブロッキングに変える必要がある。この設定は、同じ端末を開いたまま共有しているシェルにも及ぶので使わない。macOS の疑似端末で、入力がないときに決めた時間で戻り、入力があればすぐ戻ることを確かめた。
-   **Ctrl-S:** 1 文字ずつ読む設定の間は、出力を止めずに普通の 1 文字として届くようにする（`IXON` を外す）。出力が止まったまま終わり、最後の一覧と解き方を示せなくなること（AC-15・AC-45）を防ぐためである。設定を外すだけでは、すでに止まっていた出力は再開しないので、再開の操作（`TCOON`）もする。どちらも macOS の疑似端末で確かめた。
-   **Ctrl-O と Ctrl-V:** 1 文字ずつ読む設定の間は、`IEXTEN` も外す。macOS では、残すと Ctrl-O で以後の出力が捨てられ、Ctrl-V が次のキーを隠すためである。起動の前に打たれた Ctrl-O の効果も、起動の前の設定には含めず、端末を戻すときに解く。
-   **Ctrl-D:** 1 文字ずつ読む設定では、入力の終わりではなく普通の 1 文字として届く。表示の部品はそれを捨てる（AC-16a）。
-   **Linux:** 読み書きの部品は型が合うことだけを確かめた（`go vet` を `GOOS=linux` で amd64 と arm64 に対して実行）。動作は CI（Linux）の疑似端末のテストで確かめる。

### 3.4. 問いの中継

chief の `sendContext.relay`（`internal/chief/relay.go:218`）は、判定と chief の記録が 1 つの関数に入っている。これを、共有の部品 `relayQuestion` と、記録と書き手（pane へ入力を送る部品）を渡す側に分ける。

記録には、送信の部品が今使っている `sendRecorder`（`internal/chief/send.go:277`）をそのまま使う。chief と staff が送り方を共有し、記録だけを差し替えるために作られたもので、中継でも同じ場面（始める、送る前にやめる、届いたか分からない、終わる）に当てはまる。chief の中継は、終わりの記録に中継したことを示す文（`relaySentDetail`）を残すので、`chiefSendRecorder` に終わりの記録の文を項目として足し、今の記録の内容を保つ。この文は、終わりの記録を書けなかったときの理由にも使う。新しく作るのは、書き手と結果の型である。

```go
// relayKeyWriter sends only the key of an option's number.
type relayKeyWriter interface {
	SendKeys(ctx context.Context, target Agent, key paneinput.RelayKey) error
}

// relayOutcome is the result of a relay. The zero value is "unknown whether it
// arrived".
type relayOutcome int

const (
	relayUnknown  relayOutcome = iota // unknown whether the key arrived
	relayMismatch                     // the question changed or is gone; nothing was sent
	relayRefused                      // nothing was sent, for another reason
	relayLeft                         // the agent left the question
)

// relayResult is the outcome and its reason. failure is today's checkFailure,
// which also holds the pane's state and screen that chief shows in its output.
// A non-nil failure with relayLeft means that the key was sent but the end
// record could not be written.
type relayResult struct {
	outcome relayOutcome
	failure *checkFailure
}

func (s sendContext) relayQuestion(ctx context.Context, target relayTarget, check CheckValue, option int, rec sendRecorder, w relayKeyWriter) relayResult
```

| | 共有の部品 | chief が渡すもの | staff が渡すもの |
|---|---|---|---|
| 受け持つこと | 送れる問いかの判定（`relayable`）、照合値、エージェントが問いで止まっていること、選択肢、キー、直前の読み直し、送った後の確かめ | `chiefSendRecorder`（今の送信の記録と停止）、`PaneWriter` | `staffRelayRecorder`（3.6 節の残っている作業を更新する。ファイルは書かない）、`StaffPaneWriter` |
| pane の守り | エージェントの種類が分かり、worktree の root で動く pane だけを読み、送る（今の `findRelayTarget` の条件。`internal/chief/relay.go:157-161`） | chief の workspace への送信を拒む | 自分の pane と、ほかの workspace への送信を拒む |

-   **chief の振る舞い:** 変えない。staff 稼働中の確かめは、共有の部品の外の `holdWorkspace`（`internal/chief/request.go:420`）に残る（AC-35）。
-   **staff の書き手:** `StaffPaneWriter` は今、キーを送る関数を持たず、シェルの pane から来た呼び出し元を拒む（`internal/chief/staff_send.go:11-34`）。0149 の「staff は答えを送れない」という守りを型で表したものである。本タスクは AC-50 でこの方針を改めるので、キーを送る関数を足す。受け取るのは `paneinput.RelayKey` だけで、自由な文は型として渡せない。

**staff の中継の手順:**

1.  待ち受けの中で問いで止まったワーカーを見つけたら、画面に出す前に、待ちの記録を書く。記録を書けなければ、ツールの失敗として終わる（AC-32、H-07）。記録は、問いのない状態から問いのある状態に変わるたびに 1 つ書く。
2.  画面を読み、中継できる問いなら、番号を付けて表示の部品へ渡し、照合値はその番号とともに進行の部品が持つ。できない問いなら、pane と理由の種類を渡す（AC-29）。2 つ以上あれば pane の順に 1 つずつ渡し、残りの数を添える（AC-31）。
3.  答えを待つ間も 5 秒ごとに読み直す。問いが変わったかなくなったら、表示を取り下げる（AC-26）。Herdr の読み取りが続けて 3 回失敗したら、今と同じく止める。
4.  答えが届いたら、worktree の排他を取り、起動できる者の確かめと、staff 稼働中がこのプロセスの記録のままであることを確かめ、共有の部品で送る。排他を取れなければ送らず、その旨を示して問いを出し直す。
5.  照合値が違えば、何も送らずに読み直した問いを出し直す（AC-26）。ほかの理由で何も送らなかったときも、理由を示して読み直す。届いたか分からなければ、「送れたかが分からない」として止める（AC-28）。
6.  送れた後は、3.6 節の間隔をおいてから終わりの判定に戻る。

中継できない理由の種類は、権限の確認、複数を選ぶ問い、タブのある問い、読めない画面、扱わないエージェント、worktree の root で動いていない pane の 6 つを型で持つ。最後の 2 つでは、画面を読まない。

### 3.5. 問いの上の文

画面から文を切り出す部品を、問いを読む部品とは別に置く。`Question`（`internal/chief/screen.go:71`）は変えないので、`Question` から作る照合値と判定に、上の文は入らない。進行の部品は、読んだ文を中身に触れずに表示の部品へ渡す（AC-24）。

同じパッケージの中なので、型だけでは中身の読み出しを防げない。`lines` に触れるのが `screen_above.go` だけであることと、中身を読む関数 `displayRows` を呼ぶのが `staff_view*.go` だけであることは、ソースを調べるテストで守る。

```go
// aboveText is the lines that were visible above the question's frame. It is
// untrusted text.
type aboveText struct {
	state aboveState
	lines []string
}

// The zero value of aboveState is "unreadable".
type aboveState int

const (
	aboveUnreadable aboveState = iota
	aboveEmpty
	abovePresent
)
```

-   **範囲:** Claude Code では、問いの枠の上端の区切り線より上の行とする。OpenCode では、問いを読む部品が使う「Questions」の行と、そのすぐ上に続く空の左線の行を問いの枠の先頭とし、それより上の行とする。文のある左線の行は、会話の別の塊なので上の文に入れる。どちらの境目も、問いを読む部品が今使っている境目と同じ関数で決める。前後の空の行は除く。会話の中に見えているエージェントのロゴや人の入力も、そのまま含める。
-   **見分け方:** 表示の部品は、折り返しでできた行を含むすべての行の先頭に、決まった印を付ける。行の先頭にはいつもツールが書いた印があるので、ワーカーの文が staff の表示や問いに見える行を作ることはできない。見出しに、信頼できない文の写しであることと、これより前の文は示していないことを書く（AC-23）。
-   **無害化:** 文は `Sanitize` と同じ規則の表示の単位（`internal/chief/sanitize.go` の `sanitizeUnits`）に分け、改行とタブは空白にする。制御文字と双方向の制御文字は、見える文字の並びに置き換わる。

### 3.6. 残っている作業

進行の部品は、staff が始めた作業を pane ごとにプロセスの中で覚える。依頼の作業が残っていることは、今ある依頼の記録に始まりがあり終わりがないことで分かる。

| 状態 | なるとき | 解けるとき |
|---|---|---|
| 作業なし | 起動のとき | — |
| 終わりを確かめられる作業 | 中継した答えのキーを送る直前 | そのワーカーが入力を待つ状態に戻り、問いで止まっておらず、バックグラウンドの実行が残っていないと読めたとき。または、その pane へ送った依頼の終わりを、答えを送った後に確かめたとき。ほかの pane の依頼の終わりでは解けない |
| 終わりを確かめられない作業 | キーか依頼の入力が届いたか分からないとき、送信の途中で止められたか一時停止したとき | 解けない（記録を残して終わる） |

答えのキーを送ってから読み取りの間隔 1 回分（5 秒）がたつまでは、終わったと判断しない。ワーカーが動き出す前の状態を、終わりと読まないためである。この間に止められたら、作業が残っているものとする。

終わりの読み方は、依頼の終わりと同じ関数を使う。ワークフローが終わるか止まるときは、依頼の記録と、ここで覚えた作業の両方を見る。「終わりを確かめられる作業」が残っていれば、その場で 1 回だけ読み直す。読めなければ残っているものとする。

### 3.7. シグナルと子プロセス

| 起きたこと | 振る舞い |
|---|---|
| 最初の `SIGINT`・`SIGQUIT`・`SIGTERM`・`SIGHUP` | 新しい入力を送るのをやめ、待ち受けと読み取りを打ち切り、後始末をして終わる |
| 後始末の間の `SIGINT`・`SIGQUIT` | 端末を戻し、後始末を打ち切ってすぐ終わる。記録が残っていれば解き方を示す |
| 後始末の間の `SIGTERM`・`SIGHUP`・`SIGTSTP` | 後始末を切り上げない。後始末には、下に書く時間の上限がある。シグナルによらずに始まった後始末には、`SIGTERM`・`SIGHUP` を受けた時からその上限を付ける |
| `SIGTSTP` | 一時停止してよい所まで進行を進め、端末からの入力の読み取りを止め、端末を戻し、元の画面へ戻ってから、自分を止める |
| `SIGCONT` | 自分が端末の前面なら、端末の設定をやり直し、画面とエージェントの状態を読み直して続ける。前面でないか、前面を読めなければ、端末に触れずにもう一度自分を止める |
| 止まっている間の `SIGTERM`・`SIGHUP` | 再開したときに、もう一度止まるより先に扱い、後始末をして終わる。前面でなければ端末に触れない（止まる前に戻してある） |
| `SIGTTIN` | 無視する。背面での端末の読み取りは、プロセスを止めずに失敗する |
| `SIGWINCH` | 大きさを読み直して描き直す |

後始末を短く切り上げるのを人のキーに限るのは、pane を閉じる 1 回の操作で、シグナルが続けて届くことがあるためである。macOS の疑似端末で確かめたところ、zsh の前面のジョブには `SIGHUP` が 2 回、2.4 ミリ秒以内の間隔で届いた。

`SIGTTIN` を無視するのは、読み取りを続けたまま背面で再開すると、OS が `SIGTTIN` でもう一度プロセスを止め、`SIGTERM` の扱いまで進めないためである。`SIGTSTP` のときは止まる前に読み取りをやめるが、`SIGSTOP` で止められたときは、その機会がない。無視すれば `SIGTERM` を扱えることは、macOS の疑似端末で確かめた。背面での読み取りの失敗は、入力がないものとして扱う。入力の読み取りは、前面であることを確かめてから始め直す。

**一時停止で止めてよい所:** 自分を止める前に、進行の部品を次のように待機させる。再開しても、進行は、前面であることを確かめるまで動き出さない。

-   **読み取りの途中:** 読み取りを打ち切り、結果を捨てる。再開した後に読み直す。一時停止のために失敗した読み取りは、Herdr の連続の失敗にも、停止の理由にも数えない。
-   **送る直前の確かめの後、送信の記録（依頼の始まりの記録か、残っている作業）を書く前:** 送るのをやめ、再開した後に確かめからやり直す。
-   **送信の記録を書き始めた後、送れたことを確かめるまで（送信の途中）:** 動いている `herdr` の 1 回の呼び出しが返るのを待ってから止まる。再開しても残りの入力を送らずに、ワークフローを止める（AC-16a）。

-   **子プロセス:** staff が動かす `herdr`・`git`・`gh`・`ps` は、別のプロセスグループで動かす。今ある `cmdrunner.Options.ProcessGroup` を使い、staff のときだけ `Commands` が指定する。端末の Ctrl-C と Ctrl-Z は `chief` だけに届く。打ち切るときは、終わるための短い猶予（`GroupStopGrace`）を与える。`git fetch` を急に止めて、worktree が共有する git のロックを残さないためである。`chief` のほかのサブコマンドの動かし方は変えない。
-   **送信の途中の Ctrl-C:** 動いている `herdr` の 1 回の呼び出しは、今の時間の上限（10 秒）まで続けさせる。その後の入力は送らない。途中で止めた依頼は終わりの記録を持たないので、作業が残っているものとして扱う（AC-16）。
-   **一時停止していた時間:** 待ち受けの上限には数えない。止めたのは人で、ワーカーが詰まったことを示さないためである。外のコマンドの時間の上限も、上に書いた打ち切りと読み直しがあるので、一時停止の影響を受けない。
-   **後始末の時間:** 人が止めたときの後始末は、worktree の排他を待つ時間を含めて 10 秒を上限とする。ふだんの記録の書き込みは、排他を最長 3 分待つ（`internal/chief/staff.go:46`）。上限を過ぎたら、記録を残して解き方を示す（AC-14）。pane を閉じたときは、上限より前の 0.5 秒ほどで強制終了される（3.10 節の (d)）。特別な扱いはせず、同じ後始末を始める。途中で終わっても、実行の終わりの記録を書いてから staff 稼働中を消す順序なので、staff 稼働中が残り、解く操作で解ける。端末への最後の書き込みにも短い上限を設け、過ぎたら書くのをやめて終わる。端末の側が出力を読まないと、書き込みが返らず、staff の排他を持ったまま終われなくなるためである。Ctrl-S では出力が止まらないので（3.3 節）、これは端末が応答しないときに限られる。このときは最後の一覧と解き方を示せないが、記録の扱いは変わらない。
-   **後始末の守り:** staff 稼働中を解くときは、排他の中で、記録がこのプロセスの作ったもの（同じ実行の ID）であることだけを確かめる。起動できる者の確かめは条件にしない。pane が閉じられたときは pane がもう一覧になく、確かめを通らないためである。
-   **端末の認証の問い:** 子プロセスは前面にならないので、`git fetch` が端末でパスフレーズを尋ねることはできない。鍵のエージェント（ssh-agent など）を使わない環境では、1 回 120 秒の上限で 3 回試すので、失敗と分かるまで、長いと 6 分ほどかかる（`internal/chief/staff.go` の `staffFetchAttempts`）。利用ガイドに、鍵のエージェントが必要なことを書く。

**`signalrun` との違い:** `cmd/chief` は今、すべてのサブコマンドを `signalrun.Run` で包む（`cmd/chief/main.go:111`）。`chief staff` だけをその外に出す。

### 3.8. 記録

| 記録 | 変更 |
|---|---|
| `staff-active.json` | 版を上げる。エージェントのプロセスの項目（`pgid`）をなくす。`pane` は、人に示すために残す |
| `assign-*-start.json`・`assign-*-end.json` | 項目は変えない。書く版を上げる |
| `staff-wait-*.json` | 項目は変えない。書く版を上げる |
| `staff-end-*.json` | 止まった理由に 2 つの名前（4.1 節）が加わる。書く版を上げる |
| `staff-pane.json` | 書かず、中身も読まない |

**古い版の扱い（AC-57）:**

-   **終わった古い依頼の記録、待ちの記録、実行の終わりの記録:** 項目が同じなので、両方の版を読む。待ちの記録と実行の終わりの記録は、解く操作（`closeUnfinishedAssignments`）と、chief の起動のときの掃除（`cleanupStaffRecords`）が読む。読めないと、終わった古い実行のために解く操作が失敗し、AC-57 に反する。依頼の記録を無視しないのは、送る前の人の入力の確かめが、同じセッションに以前送った依頼の記録を使うためである（`internal/chief/staff.go:1588` の `lastAssignmentOfSession`）。無視すると、前の staff が打ったコマンドを人の入力と読んで止まり、AC-57 の「その後の依頼の送信も妨げない」を満たせない。要件 4.2 節の表の「AC-57 の区別ができる分だけを読む」は、この読み取りを含むものと解釈した。
-   **終わりのない古い依頼の記録と、古い staff 稼働中の記録:** 「古い版が残した記録」という種類を返す。起動も解く操作も、何も変えずに、記録のファイルのパスと対処を示して拒む。対処は、ワーカーの pane の会話が終わっていることを確かめてから、示したファイルを人が消すことである。
-   **版そのものを読めない記録:** 今と同じく「読めない」とする。
-   **chief:** 古い staff 稼働中の記録を「読めない」と同じに扱い、何も送らず、行を要確認にする（AC-51）。
-   **`staff-pane.json`:** 残っていても誰も中身を読まない。workspace を消すときに一緒に消せるように、`isRecordFile`（`internal/chief/records.go`）が知っている名前としてだけ残す。

**同時に 1 つだけ動くこと:** 今の `staff-next` の排他（`internal/chief/staff_records.go:1288` の `lockStaffNext`）を、staff 稼働中を作る前から終わるまで持ち続ける。解く操作もこれを取るので、staff が動いている間（一時停止の間を含む）は拒まれる（AC-19）。排他のディレクトリの名前 `staff-next` は変えない。入れ替えの間に古い `chief` が動いても、互いに締め出せるためである。

`staff-pane.json` を書かなくなると、`privatefile.Replace` の呼び出し元がなくなる（呼び出しは `internal/chief/staff_records.go:981` だけである）ので、この関数とそのテスト、`docs/dev/security.md` の説明を消す。

### 3.9. 進み具合の表示

**手順の名前と内容:** ワークフローの宣言（`internal/chief/staff_workflow.go`）に、表示する順の手順の一覧を足す。宣言の差分はこれに限る（AC-03）。

```go
// stepDisplay is the name and content shown on a step's line. The texts refer to
// the constants of staff_text.go.
type stepDisplay struct {
	step    WorkflowStep
	name    string
	content string
}
```

始める前の確認と終わりの確認の 2 行は、ワークフローの手順ではない。どのワークフローにもあるので、表示の部品が、宣言の一覧の前と後ろに置く。

**進行から表示への口:**

```go
// staffRow is the values of one line of the list. The display component adds the
// time of the current round to the total of the finished rounds and shows the
// sum as the step's elapsed time.
type staffRow struct {
	name, content string
	state         staffRowState
	rounds, limit int // a limit of 0 means no limit
	elapsed       time.Duration // total of the finished rounds
	running       time.Time     // start of the current round; zero when not running
	agent, model  string
	phase         staffPhase // the wait before the send, the wait for the end, and so on
}

// staffProgressState is the whole list.
type staffProgressState struct {
	pr      int
	started time.Time
	rows    []staffRow
}

// staffQuestion is the question to show. When relayable is false, no answer is
// accepted, and only blocked, the reason it is not relayed, and the pane are
// shown.
type staffQuestion struct {
	id        int // a new number each time a question is shown
	pane      PaneID
	agent     paneinput.AgentKind
	relayable bool
	blocked   relayBlockKind
	question  Question
	above     aboveText
	remaining int         // number of other workers stopped on a question
	notice    staffNotice // "the question changed", "not sent because the lock was not taken", and so on
}

// staffFrontend is the display component as the workflow component sees it.
// Every method except finish returns without waiting.
type staffFrontend interface {
	// progress replaces the whole of the current progress.
	progress(p staffProgressState)
	// ask replaces the question shown. It keeps the input typed so far only
	// when the number, the pane, the question, and the notice are unchanged. A
	// question shown again after an answer has a new number.
	ask(q staffQuestion)
	// withdraw removes the question and discards the input typed so far.
	withdraw()
	// answers returns the answers the human settled with Enter.
	answers() <-chan staffAnswer
	// finish restores the terminal and writes the last list and the result. It
	// waits until they are written.
	finish(end staffEnding)
}

// staffEnding is how the run ended and what was done with the record.
type staffEnding struct {
	exit      StaffExit
	prState   PRState         // the PR's state when the run ended because of it
	stop      StaffStopReason // the reason when stopped
	refusal   *staffRefusal   // the reason when refused (section 4.2)
	remedy    staffRemedy     // the kind of remedy that the stop reason alone does not decide
	detail    string          // sanitized before it is shown
	record    staffRecordFate // the staff-active record was not created, was released, or was left
	remaining []PaneID        // panes with work remaining
}

// staffAnswer is the number of the question shown and the number of the option
// the human chose.
type staffAnswer struct {
	question int
	option   int
}
```

進行の部品は、今示している問いの番号と違う答えを捨てる。問いを取り下げて出し直すと番号が変わるので、文が同じ問いでも、前に決めた答えが使われることはない（AC-27）。

**行の状態:** 状態は進行の部品が決める。表示の部品は記号と文字に置き換えるだけである。

| 状態 | なるとき |
|---|---|
| 未着手 | まだ一度も使っていない |
| 処理中 | その手順の送る前の待ち、送信、終わりの待ちと、その後に次の手順を決める読み取りの間。始める前の確認では、読み取りの間。終わりの確認では、PR が終わったと読めた後、残っている作業を確かめて記録を扱う間（6.3 節の 1〜3） |
| 人の答え待ち | その手順の間に、ワーカーが問いで止まっている |
| 済み | その手順の依頼が終わり、次の手順へ進んだか、PR が終わったと読めた。始める前の確認では、読み取りが終わった。終わりの確認では、記録の扱いが終わった |
| 飛ばした | PR がマージされたか閉じられて終わり、一度も使わなかった |
| 止まった | その手順でワークフローが止まった |

次の手順を決める読み取りを「終わりの確認」の行で示さないのは、ワークフローの途中でこの行が「済み」になり、PR が終わったように見えるのを避けるためである。この行は、PR が終わったと読めるまで未着手のままにする（要件 F-005 の表示の例と同じ）。

**描き方:**

-   **描き直すとき:** 進み具合、問い、状況、入力、大きさが変わったときと、1 秒ごとに描き直す。1 回の描き直しは 1 回の書き込みにまとめる。1 秒は、経過時間を秒で示すためであり、AC-42 の 5 秒より短い。
-   **幅:** 列をそろえる空白は `unitWidth`（`internal/chief/textwidth.go:19`）で数える。折り返し、切り方、省くかどうかの判定は、ASCII 以外の文字をすべて 2 桁と数える。曖昧な幅の文字（`…`・`│` など）を 2 桁で描く端末でも行が折り返さず、問いの全体が表示されないまま答えを受け付けることがないようにするためである（AC-30）。足りないときは、内容、送り先とモデル、経過時間、回数、手順の名前の順に省く。状態の記号と文字は最後まで残す（AC-44）。
-   **高さ:** 問いと入力欄を先に置き、残りに進み具合の一覧、その残りに問いの上の文を置く。状況の行は一覧の次に置き、上の文より先に場所を取る。ただし、入らないときと、出すと上の文の本文が 1 行も残らないときは、出さない。上の文は、問いに近い行を残し、省いた行数を示す。
-   **問いを示しきれないとき:** 問いの文とすべての選択肢（番号、ラベル、説明）と入力欄を折り返して置けなければ、答えを受け付けず、広げるかワーカーの pane で答えるよう示す（AC-30）。
-   **読めない大きさ:** 大きさを読めないか 0 なら、80 桁 24 行として描き、答えは受け付けない。

**問いの欄にいつも示すもの:**

-   どの pane の、どのエージェントの問いか（AC-22）と、ほかに問いで止まっているワーカーの数（AC-31）。
-   打つ番号は、示した選択肢の番号であること。上の文がスレッドの番号などで答えるよう案内していても、それは自由に書く答えなので、ワーカーの pane で打つこと（AC-25a）。
-   中継する問いでも、自由に書いて答えたいときは、その pane で答えられること（AC-29）。

**答えの入力:**

-   数字と、1 文字消すキーと Enter だけを扱う。矢印キーなど、制御文字で始まる並びは丸ごと捨てる。並びの中の数字を、打った番号と読まないためである。
-   Enter は、今の入力に対する選択肢の名前を画面に書いた後に届いたものだけを受け付ける。書く前に届いていた Enter は捨てる。番号と改行をまとめて貼り付けても、名前を見る前に答えが決まることはない（AC-25a）。
-   問いを画面に書く前に届いた入力は捨てる（AC-27）。
-   前の問いと入れ替えて示した問いは、書いてから 1 秒の間に打たれた入力を捨てる（AC-27）。前の問いに向けて打ったキーは、人が新しい問いを見るまで区別できないためである。

**状況の読み取り:** 進行の部品は、依頼を送ってから終わりを確かめるまで（問いで止まっている間も含む）、`staff_monitor.go` を動かす。PR の番号と URL は動かすときに渡す。`staff_monitor.go` は 30 秒ごとに次の 3 つを並行して読む。1 つの読み取りの上限は 30 秒とする（未解決のスレッドの読み取りの今の上限は 60 秒なので、表示のときは短くする）。更新の間隔は長くても 1 分ほどになる。前の読み取りが終わるまで、同じ項目の次の読み取りは始めない。読めなかった項目は、前の値を残さずに「不明」とする。

| 項目 | 読み方 |
|---|---|
| PR の状態 | 今の `gh pr view` の読み取り（`staffPRFields`）。画面に出すのは状態だけである |
| 未解決のスレッドの数 | 今の `ReadUnresolvedThreads`（`internal/chief/threads.go:64`） |
| CI の状態 | `ghci.ReadPR`（`internal/ghci/ghci.go:294`）。所有者とリポジトリの名前は、始める前の確認で読んだ PR の URL から取る。`gh repo view` は呼ばない |

CI の表示は `ghci` の結果から次のように決める。`passed` は成功、`failed` は失敗、`pending` で評価したスイートが 0 個なら「チェックなし」、ほかの `pending` は実行中、`unreadable` は不明とする。`ghci` は、チェックがないことを `pending` とスイートの数 0 で返す（`internal/ghci/ghci.go:916-923`）。

要件 4.2 節の CI の値の境界のうち、大きさの上限と使わない項目の扱いは、`ghci` の今の確かめで満たす。値の確かめは足りない。`ghci` は、`COMPLETED` でない `status` をすべて `pending`、`SUCCESS` と `SKIPPED` でない `conclusion` をすべて `failed` とするので、知らない値も実行中か失敗になる。そこで `ghci.Result` に、GitHub が定めた値にない `status` か `conclusion` があったことを示す項目を足し、staff はそのとき「不明」と示す。`COMPLETED` でないチェックの `conclusion` が `null` なのは、結果がまだないだけなので、知らない値に数えない（`COMPLETED` なのに `null` なら、`ghci` は今も `unreadable` とする）。定めた値は、[GitHub の GraphQL の参照文書](https://docs.github.com/en/graphql/reference/checks)の `CheckStatusState`（`COMPLETED`・`IN_PROGRESS`・`PENDING`・`QUEUED`・`REQUESTED`・`WAITING`）と `CheckConclusionState`（`ACTION_REQUIRED`・`CANCELLED`・`FAILURE`・`NEUTRAL`・`SKIPPED`・`STALE`・`STARTUP_FAILURE`・`SUCCESS`・`TIMED_OUT`）である。`State` の決め方は変えないので、`mergepr` と `fixprguard` の判定は変わらない。

**終わりの表示（AC-45）:** 代替画面を閉じて端末を戻した後、最後の進み具合の一覧、結果か止まった理由、対処、記録をどうしたかを、普通の出力として書く。端末が切れていれば何も書かない。端末が応答しないときは、3.7 節の上限で書くのをやめる。

**固定文（AC-46）:** 日本語の固定文は `internal/chief/staff_text.go` の 1 ファイルに置く。`cmd/chief` が使う文も、このファイルの関数から受け取る。止まった理由、起動の条件、起動できる者の拒否、中継しない理由、解く操作の拒否、行の状態の各種類から文を引く関数を持ち、種類の一覧のすべてに文があることをテストで確かめる。今は `detail` の文字列だけで見分けている 2 つの場合（「Harness model mapping」の表を読めない、Claude Code の runpr の手順の送り先を選べない）は、対処の種類として型で持ち、この一覧に含める（AC-06）。文の内容は、今の `.claude/commands/staff.md` の対応表を日本語にして移す。

### 3.10. 確かめていない外部の振る舞い

次の 4 つは、このリポジトリのサンプルからは確かめられなかった。(a)、(c)、(d) は実装の最初の段階で、(b) は PR-6 の最初に（1.3 節）、人が pane を操作し、実装する者が読み取りだけで結果を見る。

| 振る舞い | 確かめ方 | 外れたとき |
|---|---|---|
| (a) シェルの pane に問いの画面の写しが出ていても、Herdr がエージェントを宣言しない | 人がシェルの pane で `internal/chief/testdata/screens/` の問いのサンプルを表示し、`herdr agent list` を読む。`chief staff` ができた後に、もう一度実物で見る | 送る直前の条件 3 で止まるので、誤って送ることはない。staff は使えないので設計に戻る |
| (b) 番号のキーで中継した答えが、Claude Code の transcript に、人が選んだ答えと同じ形で残る | 人が Claude Code の問いに chief の中継で答え、transcript の記録の形をサンプル（`claude-answer-select.jsonl`）と比べる | 次の依頼の前に「人の入力」と読んで止まる。AC-33 を満たせないので設計に戻る |
| (c) `herdr` が、端末の背面のプロセスグループで動いても、止まらずに結果を返す（3.7 節で子プロセスを別のグループにするため。今 `ProcessGroup` を使う部品は `herdr` を呼んでいない） | 人がシェルの pane で、`herdr agent list` などの読み取りと、staff が使う 2 つの送信（依頼の入力とキー）を背面のジョブとして動かし、終わるかを見る。送信は、作業をしていない試しの pane へ送る | 読み取りなら、時間の上限で失敗し、送らずに止まる。送信だけなら、最初の入力が届いたか分からないとして、記録を残して止まる。どちらも、子プロセスの動かし方を決め直すために設計に戻る |
| (d) pane を閉じたとき、Herdr が後始末の時間を与える | 人が、届いたシグナルと時刻をファイルに書くプログラムを pane で動かし、その pane を閉じる | 後始末が終わらず記録が残る（AC-17）。chief は送らないので安全だが、AC-14 の「pane を閉じるとき」を満たせないので、要件に戻って人に尋ねる。2026-12-23 に確かめて外れ、AC-14 を改めた（1.3 節） |

(b) について分かっていることは、数字のキーが両方のエージェントで Enter なしに選択肢を選ぶこと（[0088 実装計画書](../0088_chief_of_staff/03_implementation_plan.md)）と、transcript の読み取りが、示した選択肢と一致する答えを人の入力に数えないことである。手元の chief の記録には、中継の例が残っていなかった。

### 3.11. chief の側の変更

-   **なくなるもの:** `StaffPaneCheck` とその確かめ（`checkStaffPane`）、staff の pane を候補から除く処理、状況の表の「staff の pane のプロセス不一致」と「staff の pane のみ稼働中」、出力の `staff_pane_process`、`running_unknown` の値 `staff_pane_only`、出力の型 `StaffStartOutput`・`StaffNextOutput`・`StaffReleaseOutput`（AC-52）。
-   **残るもの:** staff 稼働中の読み取りと、その間は何も送らないこと、`staff_active` の出力、状況の表の「staff 稼働中」（AC-51）。
-   **候補に入らない理由:** chief の送り先、リセットの候補、作業中のコマンドを読む pane は、どれも Herdr が宣言するエージェントの一覧から選ぶ。シェルの pane はこの一覧にないので、除く処理は必要ない（AC-53）。
-   **送り先の表:** `staff` の行の読み取り（`internal/chief/routing.go` の `Staff` と `StaffRoute`）を消す。行と読み取りは同じ PR で消す。表に知らない行があると、chief は表の全体を読めないものとするためである。
-   **プロトコル番号:** `main` の値 + 1 にする（AC-55）。

### 3.12. ファイルごとの責任

「更新するテスト」は、今の振る舞いを確かめているので直すか消す必要のあるテストである。

**新しいファイル:**

| ファイル | 責任 |
|---|---|
| `internal/terminal/terminal.go`・`terminal_ioctl.go`・`terminal_darwin.go`・`terminal_linux.go`・`terminal_other.go` | 端末の設定と大きさ |
| `internal/chief/relay_core.go` | chief と staff が共有する中継 |
| `internal/chief/staff_relay.go` | staff の中継の手順と `staffRelayRecorder` |
| `internal/chief/staff_work.go` | 残っている作業（3.6 節） |
| `internal/chief/staff_view.go`・`staff_view_input.go` | 描き直しと、答えの入力 |
| `internal/chief/staff_text.go` | 日本語の固定文 |
| `internal/chief/staff_monitor.go` | 表示のための状況の読み取り |
| `internal/chief/staff_signal.go` | シグナル、一時停止、後始末の上限 |
| `internal/chief/screen_above.go` | 問いの上の文の切り出し |
| `cmd/chief/staff.go` | `chief staff` の引数と終了コード |

**変えるか消すファイル（コードと設定）:**

| ファイル | 変更 | 更新するテスト |
|---|---|---|
| `cmd/chief/main.go` | 古い 3 つのサブコマンドを消し、`staff` を専用の解釈に回す。`signalrun` の外に出す | `cmd/chief/main_test.go`、`cmd/chief/docs_test.go` |
| `internal/chief/staff.go` | 1 つのプロセスの繰り返しに変える。`pollCaller` と、呼び出しをまたいで待ちを続ける処理を消す | `staff_test.go`、`staff_next_test.go`、`staff_integration_test.go`、`staff_world_test.go` |
| `internal/chief/staff_workflow.go` | 手順の表示の名前と内容、止まった理由 2 つを足す | `staff_workflow_test.go` |
| `internal/chief/staff_ancestry.go` | 確かめを 1 つにし、前面のグループの条件を足す | `staff_ancestry_test.go` |
| `internal/chief/staff_send.go` | 書き手にキーを送る関数を足す | `herdr_test.go`（`TestStaffPaneWriterRefuses`）、`staff_send_test.go`、`construction_test.go` |
| `internal/chief/staff_records.go`・`records.go` | 版を上げ、古い版の種類を足し、staff の pane の記録を消す | `staff_records_test.go` |
| `internal/chief/relay.go`・`send.go` | 中継の共有の部品を使う。送った後の確かめ（`poll`）を両方から使えるようにする | `relay_test.go`、`send_test.go` |
| `internal/chief/screen_claude.go`・`screen_opencode.go` | 問いの枠の境目を、上の文の切り出しと共有する | 今の画面のテスト（結果は変わらない） |
| `internal/chief/runner.go` | staff のときに子プロセスを別のグループで動かす。`ghci` に渡す `cmdrunner.Runner` を得られるようにする | `runner_test.go` |
| `internal/chief/routing.go` | `staff` の行の読み取りを消す | `routing_test.go` |
| `internal/chief/fixpr.go`・`output.go`・`removal.go`・`request.go`・`running.go`・`snapshot.go`・`state.go`・`table.go`・`tick.go` | staff の pane の記録に頼る処理を消す | `autosend_test.go`、`conflict_test.go`、`conflict_manual_test.go`、`detail_test.go`、`fixpr_test.go`、`maintask_test.go`、`network_test.go`、`output_test.go`、`removal_test.go`、`reset_test.go`、`resetoffer_test.go`、`running_test.go`、`send_test.go`、`snapshot_test.go`、`table_test.go` |
| `internal/fixprroute/fixprroute.go` | PR の URL の形の確かめから、所有者とリポジトリの名前を返せるようにする | `fixprroute_test.go` |
| `internal/ghci/ghci.go` | 結果に、知らない値があったことを示す項目を足す。パッケージの説明に、使う者として chief を足す | `ghci_test.go`（今の `State` の期待値は変わらない） |
| `internal/privatefile/privatefile.go` | `Replace` を消す | `privatefile_test.go` |
| `internal/chief` の `Protocol` の宣言 | `main` の値 + 1 | `cmd/chief/docs_test.go` |
| `.claude/settings.json` | `ask` の `staff-start` と `staff-release` を消し、`deny` に `chief staff`・`staff-start`・`staff-next`・`staff-release` の呼び出しを足す（AC-13） | `cmd/chief/docs_test.go` |
| `.claude/commands/staff.md` | 消す | `internal/devguard/skills_docs_test.go`、`internal/chief/staff_doc_test.go` |

**変える文書（AC-49・AC-54・AC-58・AC-59）:**

| ファイル | 変更 |
|---|---|
| `CLAUDE.md` | コマンドの一覧、`staff.md` に触れる箇所、画面の読み取りの例外（問いの上の文）、日本語の固定文の例外（`staff_text.go` を足し、なくなる語を消す）、`internal/ghci` の例外（知らない値を見分ける表と、呼び出し元が受け取る項目を足す）、「Tool Execution Safety」の `/staff` の項 |
| `AGENTS.md` | エージェントが `chief staff` を実行しないこと |
| `.claude/commands/_context.md`・`chief.md` | `staff` の行とその説明、プロトコル番号、`/staff` に触れる箇所 |
| `docs/dev/chief_architecture.md` | staff のサブコマンドの契約、記録の形、なくなる出力の値 |
| `docs/dev/guides/chief_guide.md` | 起動、答え方、止め方、解き方、止まった理由ごとの対処、入れ替えの手順、入れ直してから使うこと |
| `docs/dev/conventions/package_reference.md` | `internal/chief` の説明と、`internal/terminal` の行 |
| `docs/dev/conventions/dev_tools.md` | `chief staff` の契約が JSON と `--protocol` を持たないこと |
| `docs/dev/security.md` | `Replace` の説明を消す |
| `docs/dev/adr/0013-review-setup.md` | `/staff` という名前（編集上の訂正） |
| `docs/translation_glossary.md` | 「staff」と「フェーズ」の行、「問いの中継」の行 |

### 3.13. 方針の例外

要件定義書の 5 節が定めた例外のほかに、設計で足すか広げる例外が 3 つある。

-   **0149 の「staff の書き手はキーを送れない」という守り:**
    -   元の方針: `StaffPaneWriter` はキーを送る関数を持たず、問いに答えられないことを型で表す（`internal/chief/staff_send.go:11-20`、[0149 設計書](../0149_staff_workflow/02_architecture.md)）。
    -   例外にする理由: AC-25 と AC-50 が、人の選んだ番号のキーを staff が送ることを求めるためである。
    -   影響するテスト: `internal/chief/herdr_test.go` の `TestStaffPaneWriterRefuses`（書き手の関数が `Prompt` だけであることを確かめている）。
-   **`CLAUDE.md` の「Declare, don't infer」にある `internal/ghci` の例外:**
    -   元の方針: `status` と `conclusion` は `COMPLETED`・`SUCCESS`・`SKIPPED` とだけ比べ、呼び出し元は状態、読めない理由、数、失敗したチェックだけを受け取る。
    -   広げる範囲: GitHub が定めた値の表との一致を見ることと、知らない値があったことを示す項目を呼び出し元が受け取ることを足す。
    -   広げる理由: 要件 4.2 節の CI の値の境界を満たすためである（1.3 節）。値を GitHub が書くので、型で受け取れないことは今と同じである。
-   **`CLAUDE.md` の「Declare, don't infer」にある表示の幅の例外:**
    -   元の方針: 幅の数え方は、状況の表の配置にだけ使う。
    -   広げる範囲: `chief staff` の画面の折り返し、切り方、問いを示しきれるかの判定を足す。この判定は、答えを受け付けるかを左右する。
    -   広げる理由: 画面に示していない選択肢を人が選ばないようにするためである（AC-30）。

`CLAUDE.md` の「Declare, don't infer」については、`internal/terminal` と答えの入力は例外に当たらない。人が打つ 1 桁の番号は、決めた形に全体で一致したときだけ受け付ける入力の確かめであり、文の中身から動作を推し量るものではない。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 止まった理由

今の 16 種類（`internal/chief/staff_workflow.go` の `StaffStopReason`）の一覧の最後に、次の 2 つを足す。

| 型の値 | 記録に残す名前 | 意味 |
|---|---|---|
| `StaffStopHumanStopped` | `human_stopped` | 人が止めた（Ctrl-C、pane を閉じた、SIGTERM など） |
| `StaffStopCaller` | `caller_check` | 送る直前に、起動できる者の確かめを通らなかった |

### 4.2. エラーの種類

拒んだ理由は 1 つの型で返す。起動の条件は一度に複数が成り立たないことがあり、確かめなかった条件も示す（AC-01）ので、成り立たなかった条件と確かめなかった条件は、どちらも一覧で持つ。

```go
// staffRefusal is why the tool refused without changing anything.
type staffRefusal struct {
	kind      staffRefusalKind    // the caller, the terminal, the start conditions, old records, and so on
	failed    []StaffStartFailure // the ones that did not hold, when kind is the start conditions
	unchecked []int               // numbers of the conditions not checked because of an earlier condition
	paths     []string            // the files that remain, when kind is old records
	panes     []PaneID            // on release, the panes not waiting for input
	detail    string              // error text of an external command; sanitized before it is shown
}
```

-   **`StaffStartFailure`（`internal/chief/staff.go:327`）:** そのまま使う。`StaffStartOutcome` はなくし、`staffRefusal` に置き換える。
-   **`ancestryError` と `AncestryRefusal`（`internal/chief/staff_ancestry.go`）:** 起動できる者の確かめのエラーとして残す。種類は、今の 3 つから、プロセスが替わったこと（`AncestryProcessChanged`）をなくし、エージェントのいる pane、前面でないこと、worktree を開いている workspace が 1 つでないことを足す。JSON の値に直す `StaffRefusal` はなくす。

エラーの種類は `errors.Is` と `errors.AsType` で見分ける。人に見せる文は、エラーの文からではなく種類から `staff_text.go` で引く。

**文の形:** 何が起きたか、なぜか、次に何をするか、の順に書く。pane、PR、パスは値として添える。外から来た文字列は無害化する。

### 4.3. 終了コード

| 値 | `chief staff runpr` | `chief staff release` |
|---|---|---|
| `0` | PR がマージされたか閉じられて終わった | 解いた |
| `1` | ツールの失敗 | ツールの失敗 |
| `2` | 使い方の誤り | 使い方の誤り |
| `3` | 拒んだ（起動できる者、端末、起動の条件、古い記録） | 拒んだ（AC-19 の各場合、起動できる者、端末、古い記録） |
| `4` | 止まった、または人が止めた（AC-12 と 2 回目の Ctrl-C を含む） | — |

`chief` のほかのサブコマンドに、`4` を返すものはない。

### 4.4. ツールの失敗とパニック

記録を書けないなどのツールの失敗では、止まったときと同じく端末を戻し、staff が始めた作業を見て記録を扱い、`1` で終わる。staff が動かす並行の処理のどれかがパニックしたときも、端末を戻してから `1` で終わる。Go の既定では、パニックは終了コード `2` で終わり、使い方の誤りと見分けられず、端末も戻らないためである。このときは記録に触れない。

## 5. セキュリティ考慮事項 (Security Considerations)

製品の規則である `docs/dev/security.md` は `N/A`（適用しない）とする（要件 4.2 節）。開発用ツールの信頼の境界を扱う。

### 5.1. 守りの形

-   **送れるものを型で限る:** pane へ送る関数は、`paneinput.Prompt` と `paneinput.RelayKey` だけを受け取る。書き手は起動できる者の確かめを通った値からしか作れない（`construction_test.go` の `guardedTypes`）。
-   **送る直前に確かめ直す:** 依頼も答えも、worktree の排他の中で、起動できる者、staff 稼働中の実行の ID、送り先の状態を読み直してから送る。読めなければ送らない。
-   **表示の値が送信に届かない:** 状況の読み取りの結果は、進行の部品へ渡さない。問いの上の文は進行の部品を通るが、照合値、記録、送る入力のどの型にも、それを入れる項目がない。
-   **記録に文を残さない:** 待ちの記録は、今と同じく問い、答え、上の文を持たない。中継したことを新しく記録することもない。
-   **ネットワークの操作は読み取りだけ:** staff が呼ぶのは、`git fetch origin main`、`gh pr view`、スレッドの問い合わせ、CI の問い合わせだけである（AC-47・AC-48）。
-   **エージェントに呼ばせない:** `deny` の規則、ツールの確かめ、`CLAUDE.md` と `AGENTS.md` の規則の 3 つを重ねる。`deny` と文書の規則は、切り替えの PR を取り込んだブランチの worktree でだけ効く。取り込んでいないブランチでは、入れ直した `chief` の確かめだけが守る。

### 5.2. 脅威モデル

次の図の矢印 A → B は、A から B へ入力か値が届くことを表す。赤は信頼できない者か値、緑は守りである。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    HUMAN["人"]
    AGENT["エージェントの子プロセス"]
    DIRECT["herdr で直接打つ者"]
    SCREEN[("ワーカーの画面の文")]
    DENY["deny の規則"]
    CHECK["起動できる者の確かめ"]
    CLEAN["無害化と行の印"]
    MATCH["照合値と直前の読み直し"]
    STAFF["staff の進行"]
    VIEW["staff の表示"]
    PANE["ワーカーの pane"]

    HUMAN --> CHECK
    AGENT -->|"Claude Code"| DENY
    AGENT -->|"deny の効かないエージェント"| CHECK
    DENY --> CHECK
    CHECK --> STAFF
    SCREEN --> CLEAN
    CLEAN --> VIEW
    VIEW --> HUMAN
    STAFF --> MATCH
    MATCH --> PANE
    DIRECT --> CHECK
    DIRECT --> PANE

    class HUMAN,STAFF,VIEW,PANE process
    class DENY,CHECK,CLEAN,MATCH enhanced
    class AGENT,DIRECT,SCREEN problem

    subgraph Legend["凡例"]
        L1["守る対象"]
        L2["守り"]
        L3["信頼できない者"]
        L4[("信頼できない値")]
    end
    class L1 process
    class L2 enhanced
    class L3,L4 problem
```

| 脅威 | 守り | 残る危険 |
|---|---|---|
| エージェントが `chief staff` を呼ぶ | `deny`、Herdr の宣言、祖先、前面のグループ、端末の確かめ | 前面にいないエージェントや、自分でシェルの pane の前面を取るプロセス |
| エージェントが疑似端末（`script` など）を挟んで呼ぶ | 祖先は疑似端末をまたいでたどれる。pane の前面はエージェントのままなので条件 4 で拒む | 同上 |
| エージェントが自分の pane の宣言を外して呼ぶ | 条件 4（エージェントが前面にいる限り拒む） | 外せるかは確かめていない |
| `herdr` でシェルの pane へ直接打つ | なし（ツールを通らない） | 受け入れる。その者はワーカーの pane にも打てる |
| 偽の `herdr` を `PATH` に置く | なし | 受け入れる |
| ワーカーの文が staff の問いを装う | 無害化、すべての行の印、照合値に使わないこと | 人が文の内容を信じること |
| 上の文が案内する番号の取り違え | 入力欄の注意、Enter の前の名前 | 名前を見ずに Enter を押すこと |
| 古い問いへの答えが新しい問いに届く | 照合値、直前の読み直し、問いの前の入力を捨てること、入れ替わった問いの直後の 1 秒の入力を捨てること | 読み直しからキーが届くまでのわずかな間（chief の中継と同じ） |
| 記録のファイルの書き換え | 今の読み方の確かめ | 同じ利用者のプロセスは書き換えられる |
| 後から経緯をたどれない | 依頼、待ち、実行の終わりの記録 | 中継した答えと、作業が残ったまま止まった理由は記録に残らない。理由は画面に出るだけで、端末が切れていれば失われる |

要件 4.2 節の残る危険の 6 つは変わらない。条件 4 は、そのうちの「宣言されないエージェントの pane」と「宣言を外した pane」の範囲を狭める。この残る危険は [ADR-0058](../../dev/adr/0058-staff-workflow.md) の「結果」に書いた。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. 起動から終わりまで

次の図の矢印は、処理の順序を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    A["引数の解釈"] --> B["端末と起動できる者の確かめ"]
    B --> C["staff の排他を取り、9 つの条件を確かめる"]
    C --> D["staff 稼働中を作る"]
    D --> E["次の手順を決める"]
    E -->|"次の手順がある"| F["すべてのワーカーの入力待ちを待つ"]
    F --> G["worktree の排他の中で確かめ直して送る"]
    G --> H["依頼の終わりを待つ"]
    H --> I["結果を記録する"]
    I --> E
    E -->|"PR が終わった"| Z["終わりの扱い"]
    E -->|"止まる理由がある"| Z
    F -->|"止まる・人が止めた"| Z
    G -->|"止まる・人が止めた"| Z
    H -->|"止まる・人が止めた"| Z
    B -->|"通らない"| R["何も変えずに拒む"]
    C -->|"成り立たない"| R
    C -->|"人が止めた・ツールが失敗した"| Z

    class E,F,G,H,I process
    class A,B,C,D,Z enhanced
    class R problem

    subgraph Legend["凡例"]
        L1["規則を変えない処理"]
        L2["足すか変える処理"]
        L3["拒否"]
    end
    class L1 process
    class L2 enhanced
    class L3 problem
```

F と H の待ちの間にワーカーが問いで止まったら、6.2 節の中継に入り、終われば待ちに戻る。始める前の確認の間も、進み具合の一覧を描く。拒むときは一覧を閉じ、成り立たない条件と、前の条件のために確かめなかった条件を示す（AC-01）。条件を確かめる順序と、PR の 3 つの条件をまとめて示すことは、今と同じである（`internal/chief/staff.go` の `StaffStart` と `checkPRAndWorktree`）。

`awaitIdle`（`internal/chief/staff.go:1184`）は今、Herdr の失敗を `pollCaller` の中で数えている。`pollCaller` をなくすので、失敗を数える処理をエージェントの一覧の読み取りの側に移し、続けて 3 回で止める規則を保つ（要件 4.3 節）。

### 6.2. 問いの中継

次の図の矢印は、処理の順序を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    A["ワーカーが問いで止まったのを見る"] --> B["待ちの記録を書く"]
    B --> C{"中継できる問いか"}
    C -->|"できない"| D["pane と理由を示す"]
    C -->|"できる"| E["問いと上の文を示す"]
    D --> F["5 秒ごとに読み直す"]
    E --> F
    F -->|"問いが変わった"| C
    F -->|"問いがなくなった"| G["表示を消して待ち受けに戻る"]
    E -->|"番号と Enter"| H["worktree の排他の中で確かめ直す"]
    H -->|"一致しない・排他を取れない・ほかの理由で送れない"| C
    H -->|"起動できる者か実行の ID の確かめを通らない"| J
    H -->|"一致した"| I["残っている作業に加えてからキーを送る"]
    I -->|"問いを離れた"| G
    I -->|"書き手が送る前に拒んだ"| C
    I -->|"届いたか分からない"| J["止めて、6.3 節の終わりの扱いへ進む"]

    class A,F process
    class B,C,D,E,G,H,I enhanced
    class J problem

    subgraph Legend["凡例"]
        L1["規則を変えない処理"]
        L2["足すか変える処理"]
        L3["停止"]
    end
    class L1 process
    class L2 enhanced
    class L3 problem
```

問いを待つ間は、待ち受けの上限の時計を止める。今の実装では、呼び出しが終わることでこの時計が止まっている（AC-34）。

### 6.3. 終わりの扱い

PR が終わったとき、止まったとき、人が止めたとき、ツールが失敗したときは、同じ手順で記録を扱う（AC-05・AC-06・AC-14・AC-15）。

staff 稼働中を作る前（始める前の確認の間）に止められたか失敗したときは、解くものも残る作業もないので、1〜3 を行わず 4 へ進む。記録は何も変えていないことを示し、`chief staff release` は案内しない。

1.  3.6 節のとおり、作業が残っているかを決める。
2.  残っていなければ、worktree の排他の中で実行の終わりの記録を書き、staff 稼働中を消す。先に終わりの記録を書く順序は今と同じである（`finishStaffRun`）。
3.  残っているか、解けなかったら、記録を残し、残っている作業の pane と、`chief staff release` で解く方法を示す。
4.  端末を戻し、最後の進み具合の一覧と結果を書き、終了コードを返す。

### 6.4. 一時停止と再開

次の図の矢印は、状態の移り変わりを表す。

```mermaid
stateDiagram-v2
    state "動いている" as Running
    state "止まっている" as Suspended
    state "後始末" as Cleanup
    [*] --> Running
    Running --> Suspended : Ctrl-Z（端末を戻す）
    Suspended --> Running : fg（端末と画面を読み直す）
    Suspended --> Suspended : bg（何もせず止まり直す）
    Suspended --> Cleanup : SIGTERM・SIGHUP（fg か bg によらない）
    Suspended --> Cleanup : fg したが、送信の途中で止まっていた
    Running --> Cleanup : 終わり・停止・Ctrl-C・Ctrl-\・SIGTERM・SIGHUP
    Cleanup --> [*] : 端末を戻して終わる
    Cleanup --> [*] : 後始末の間の Ctrl-C か Ctrl-\（打ち切る）
```

再開したときは、示していた問いを取り下げ、画面を読み直してから出し直す。止まっている間に打たれた入力は、端末の設定を切り替えるときに捨てる。

### 6.5. 解く操作

`chief staff release` は、起動できる者の確かめを通った後、次の順で進む。拒んだときは、記録を何も変えない（AC-19）。

1.  記録のディレクトリがないか、解くものがなければ、その旨を示して拒む。古い版の記録があれば、3.8 節の対処を示して拒む。
2.  staff の排他を取る。取れなければ、staff がまだ動いているとして拒む。Ctrl-Z で一時停止したままのことがあるので、シェルのジョブを確かめるよう示す。
3.  workspace のエージェントがすべて入力を待っていることを確かめる。そうでない pane があれば示して拒む。
4.  worktree の排他を取り、記録を読み直す。終わりのない依頼のうち、送り先のセッションが記録されていないものがあれば、その pane の会話を確かめて空にするよう示す（AC-20）。書く前に示すのは、終わりを書いた後に強制終了されると、やり直しではその依頼がもう終わっていて、示せないためである。
5.  終わりのない依頼に「人が解いた」の終わりを書き、staff 稼働中があれば、実行の終わりの記録を書いてから、最後にそれを消す。

手順 5 の書き込みか削除が途中で失敗したときは、ツールの失敗として `1` で終わる。記録は一部だけ変わっていることがあり、元には戻さない。

-   **示すこと:** 記録が一部だけ変わった可能性があることと、原因を除いてから `chief staff release` をもう一度実行すること。
-   **やり直せる理由:** 書けた終わりの記録はそのまま使い、残りだけを書く。staff 稼働中があれば最後に消すので、消す前に失敗しても残り、chief はその間何も送らない。

staff の pane の記録と照合する今の処理はなくなる。確認の問いは出さない（AC-18）。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **起動できる者:** Herdr の偽の応答とプロセスの表で、エージェントのいる pane、宣言のないエージェントの子、同じグループの子、疑似端末を挟んだ子、ほかの workspace、読めない値を並べ、4 つの条件を 1 つずつ確かめる。
-   **中継:** 今の chief の中継のテストを、共有の部品に分けた後もそのまま通す。staff の側は、照合の不一致、問いの消滅、届いたか分からない場合、排他の競合、待ちの記録が答えより前に書かれることを、偽の表示の部品で確かめる。
-   **残っている作業:** 作業の状態と読み直しの結果を組み合わせた表で、記録を残すか解くかを確かめる。終わり方の種類と作業の状態を組み合わせた表は、終わり方から記録の扱いを決める処理を作る段階で確かめる。
-   **表示:** 大きさと状態から画面の行を作る処理を、端末から切り離して確かめる。80 桁の全角の行、狭い幅で省く順、高さが足りないときの問いの優先、問いを示しきれないときの拒否を含める。
-   **入力:** 問いの前の入力、まとめて貼り付けた番号と改行、矢印キー、Ctrl-D、問いの入れ替わりを確かめる。
-   **問いの上の文:** `internal/chief/testdata/screens/` のサンプルで、切り出す範囲と、文がない場合と読めない場合を確かめる。
-   **固定文:** 種類の一覧のすべてに文があることを確かめる。
-   **記録:** 古い版の記録について、終わったもの、終わりのないもの、待ちの記録、実行の終わり、staff 稼働中、壊れたものを並べ、起動、解く操作、chief の掃除のそれぞれで確かめる。実行の終わりを書いた直後に終わり、staff 稼働中が残った記録を解けることも確かめる。解く操作の書き込みか削除が途中で失敗したときに、失敗と示し、もう一度の実行で解けることと、会話を確かめる案内を書き込みの前に示すことも確かめる。

### 7.2. 結合テスト

-   **ワークフロー:** 今の `staff_integration_test.go` の筋書きを、1 回の呼び出しの形に直す。手順、送り先、上限、送る入力が変わらないことを、今の期待値で確かめる（AC-03）。
-   **端末とシグナル:** テストが作る疑似端末の上で、自分を子プロセスとして動かし、Ctrl-C、後始末の間の Ctrl-C、Ctrl-\、Ctrl-Z と再開、続けて届く `SIGHUP`、一時停止の間の `SIGHUP` と `SIGTERM`、`SIGSTOP` で止められて背面で再開した後の `SIGTERM`、Ctrl-S の後の終わりの表示、端末の側が出力を読まない間の `SIGTERM`、パニックの後に、設定が起動の前と同じことと、記録の扱いを見る。macOS と Linux（CI）で走らせる。疑似端末を作る部品はテスト専用とし、標準ライブラリだけで書く。

### 7.3. セキュリティのテスト

-   制御文字、双方向の制御文字、staff の問いに似せた行を含む画面を渡し、出力のすべての行の先頭に印があり、端末の制御文字が残らないことを確かめる。
-   `network_test.go` の「staff は読み取りだけをする」テストに CI の読み取りを足し、ほかの `gh` の呼び出しがないことを確かめる。
-   `construction_test.go` で、書き手と呼び出し元の型を作れる関数を限る。問いの上の文に触れる場所が 3.5 節のとおりであることも、ソースを調べて確かめる。
-   `.claude/settings.json` の `deny` の形の確かめは、今ある設定のテストに足す。

### 7.4. 人が確かめること

3.10 節の 4 つと、実際の pane での 1 回の通し（起動、マージの質問の中継、終わり）は、人が行う。文書の文の変更は、PR のレビューで読んで確かめる。

## 8. 実装の優先順位 (Implementation Priorities)

古い `/staff` は、切り替えの PR がマージされるまで動き続ける。それより前の PR は、振る舞いを変えずに部品だけを足す。PR の境界は実装計画書で決める。

1.  **前提の確かめ:** 3.10 節の (a)、(c)、(d) を確かめる。外れたら、(a) と (c) は設計に、(d) は要件に戻る。(b) は PR-6 の最初に確かめる（1.3 節）。
2.  **端末のパッケージ:** `internal/terminal` と、疑似端末のテスト。
3.  **中継の共有:** chief の中継を共有の部品に分け、問いの上の文の切り出しを足す。chief の振る舞いは変えない。
4.  **表示の部品:** 固定文、描き方、入力、状況の読み取り。
5.  **切り替え:** `chief staff` を足し、記録の版を上げ、古いサブコマンド、`/staff`、送り先の表の行、staff の pane の記録を消し、許可の規則と、テストで値を確かめている文書を直す。プロトコル番号はここで上げる。送り先の表の行と読み取り、文書とプロトコル番号は、片方だけでは動かないので 1 つの PR にする。
6.  **残りの文書:** 利用ガイド、用語集、パッケージの説明、ADR-0013 の訂正。

**入れ替えの手順:** 利用者は、切り替えの PR をマージする前に、動いているワークフローを終えるか解く。マージの後に `chief` を入れ直す。入れ直すまでの古い `chief` は、送り先の表に `staff` の行がないので表を読めず、何も送らない（`internal/chief/routing.go:209-210`）。戻すときは、PR を取り消して `chief` を入れ直す。新しい版の staff 稼働中の記録が残っていれば、古い `chief` はそれを読めないものとして扱って何も送らず、`/staff` も起動しない。終わった依頼の記録だけが残っているときは、chief は送るが、`/staff` は記録を読めずに起動しない。そのファイルを人が消せば起動する。

切り替えの前に作ったブランチの worktree には、`deny` の規則がまだない。利用ガイドに、staff を使う前に `main` を取り込むことを書く。

## 9. 将来の拡張性 (Future Extensibility)

-   **ワークフローを足すとき:** 起動の形（`chief staff <ワークフロー> …`）、起動できる者の確かめ、表示、中継は、ワークフローの宣言から値を受け取るので作り直さない。ワークフローを選ぶ仕組みや宣言の書式は、2 つ目が必要になるまで作らない。
-   **chief による集約（#930）:** 依頼と待ちの記録の項目は変えないので、後の段階で chief がこれらを読むことを妨げない。
-   **途中からの再開:** 残っている作業をプロセスの中だけで覚えるので、再開を作るときは、中継した答えの記録を足すかを決め直す必要がある。
-   **関門の移動:** マージの質問を staff の手順に移すときは、`staffFrontend` の問いを、画面から読んだ問いだけでなくツールが作る問いにも使えるようにする。今はその形を用意しない。

## 付録 A. 受け入れ条件と設計の対応

| 受け入れ条件 | 書いた節 |
|---|---|
| AC-01〜AC-03 | 2.3、3.9、6.1 |
| AC-04 | 3.1 |
| AC-05 | 3.6、6.3 |
| AC-06 | 3.9（固定文）、4.1、6.3 |
| AC-07 | 4.3 |
| AC-08〜AC-12 | 3.1、3.2、5.2 |
| AC-13 | 3.12、5.1 |
| AC-14〜AC-17 | 3.6、3.7、6.3、6.4 |
| AC-18〜AC-20 | 6.5 |
| AC-21 | 3.4 |
| AC-22 | 3.9（問いの欄、高さ） |
| AC-23・AC-24 | 3.5 |
| AC-25 | 3.4、3.9（答えの入力）、6.2 |
| AC-25a | 3.9（問いの欄、答えの入力） |
| AC-26〜AC-28 | 3.4、3.9、6.2 |
| AC-29 | 3.4、3.9（問いの欄） |
| AC-30 | 3.9（問いを示しきれないとき） |
| AC-31 | 3.4、3.9（問いの欄） |
| AC-32〜AC-35 | 3.4、3.10、6.2 |
| AC-36・AC-37 | 3.9（手順の名前、行の状態） |
| AC-38・AC-39 | 3.9（`staffRow`） |
| AC-40・AC-41 | 2.2、3.9 |
| AC-42〜AC-46 | 3.9 |
| AC-47〜AC-50 | 3.4、3.9、3.12、5.1 |
| AC-51〜AC-53 | 3.8、3.11 |
| AC-54〜AC-56 | 3.1、3.11、3.12 |
| AC-57 | 3.8、6.5 |
| AC-58・AC-59 | 3.12 |

## 変更履歴

- 2026-12-23 承認（isseis、#1468）
- 2026-12-23 セッション中の再承認：pane を閉じたときの後始末は、終わることを約束しないことにし、中継した答えの形を確かめる時期を PR-6 の最初に移し、端末の設定で `IEXTEN` も外し、対応する Linux を amd64 と arm64 に限った（isseis、#1482）
- 2026-12-24 セッション中の再承認：前の問いと入れ替えて示した問いは、書いてから 1 秒の入力を捨てることにした（isseis、#1490）
- 2026-12-25 draft への戻し：staff の画面の折り返しと切り方は、ASCII 以外の文字を 2 桁と数える（#1490）
- 2026-12-25 承認（isseis、#1490）
- 2026-12-26 セッション中の再承認：staff の画面で高さが足りないときは、問いの上の文の本文が 1 行も残らないなら状況の行を出さないことにした（isseis、#1496）
- 2026-12-26 セッション中の再承認：キー入力は `select` で短い時間だけ待って読むことにし、シグナルによらずに始まった後始末にも、`SIGTERM`・`SIGHUP` を受けた時から 10 秒の上限を付け、終わり方の種類と作業の状態を組み合わせた確かめを、進行を作る段階で行うことにした（isseis、#1501）
