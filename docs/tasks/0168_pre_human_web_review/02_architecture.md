# アーキテクチャ設計書：PR を作るコマンドで手動の PR レビューの要否を判定し、人のレビューより前に済ませる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-20 |
| Review date | - |
| Reviewer | - |
| Comments | - |

対応する要件定義書: [01_requirements.md](01_requirements.md)。設計への申し送り: [design_handoff.md](design_handoff.md)。

本書の `file:line` は、特に断らない限り commit `9cc1306e86b9`（本書を書き始めた時点の `origin/main`）で確かめた。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **判定の手順は 1 か所に置く:** 作成コマンド 4 つ（`/mkreq`・`/mkarch`・`/mkplan`・`/runplan`）は、PR を開く手順を `_lib/task-pr-handoff.md` の Part B で共有している。要否の判定と (A)・(B) の手順は、新しい共有の手順書 `_lib/pr-review-request.md` に置き、Part B から呼ぶ。4 つのコマンドの定義には、手順を書き写さない（要件定義書 4.5 節）。
-   **今ある守りと部品を、そのまま使う:** 判定のワーカーには `_lib/pr-review-escalation.md` の基準と「Procedure」を使い、依頼の前の確かめと待機には `fixprguard pr-state` と `fixprguard wait --for chosen-review` を使う。スレッドの処理には `/fixpr` を使い、PR を開いた後のコミットの push には `fixprguard review-begin`・`review-check`・`review-push` を使う。どれも `/runpr` と `/fixpr` が今使っている形のまま呼ぶ。`fixprguard` のコードは変えないので、プロトコル番号は上がらない（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 6）。
-   **`/runpr` から見た手順は変えない:** `runpr.md` で変えるのは、依頼のコメントを投稿してよい場所の記述だけである。`_lib/pr-review-escalation.md` の「Procedure」も変えない。作成コマンドは、LAST_REVIEWED を `none`、FINDINGS を `none` として、今の入力の形で呼ぶ（AC-31）。
-   **PR を開く前に決めて、記録してから開く:** 判定は push の前に終える。判定の結果と当たった基準の記録の行は、push するコミットに入れる。PR を開いた後に行うのは、(A) の依頼と待機とスレッドの処理、(B) の問い、それらの結果の記録だけである。
-   **信頼しないものは読まずに足す:** PR を開いた後の PR の説明へは、`fixprguard append-pr` で末尾に足すだけで書き、今の本文を読まない（AC-23）。判定のワーカーの答えは、決まった形でなければ (B) にし、直して読まない（AC-07）。

### 1.2. 設計の際に決めたこと（2026-12-20）

-   **判定と記録の行の置き場所（H-01）:** 判定は、Part B の step 2.6（push の直前の判定）が `D` を返した後、PR の本文を書く前に行う。判定の結果と当たった基準の記録の行（`Manual PR review decision:`）は、`D` だけを親とする空のコミット（判定の記録のコミット）に置き、push する commit をそのコミットに置き換える。`CHECKS` と push の直前の判定はやり直さない。依頼の結果と (B) の人の答えの記録の行（`Manual PR review outcome:`）は、PR を開いた後の記録のコミットに置く。ただし、(C) のときと、依頼が完了して修正のコミットがないときは、このコミットを作らず、PR の説明に足すだけにする。
    -   理由: 空のコミットは、クロスチェックの記録の有効性の判定で「中身のないコミット」に当たり、記録を無効にしない（`.claude/commands/_lib/cross-check-review.md:200-203`）。判定のツールの `coverage` も、空のコミットを見たコミットに数える（`internal/decide/review_records.go:79`）。そのため、`CHECKS` も判定もやり直さずに push できる。依頼が完了して修正がないときにコミットを足すと、head が手動の PR レビューの完了の印より先に進み、`/runpr` のエスカレーションがまた走る（`.claude/commands/runpr.md:1208-1216`）。依頼が完了しなかったときと (B) で頼まないと答えたときは、完了の印がないのでこの問題はなく、記録の行に残せば、[#1234](https://github.com/isseis/yt2column/issues/1234) の `/runpr` が「頼まないと答えた」と「答えがない」を記録から見分けられる（AC-24）。
    -   採らなかった案: すべての記録の行を PR を開いた後の 1 つの記録のコミットに置く案は、(C) でも push と CI がもう 1 回走り、依頼が完了して修正がないときに、上の問題が残る。
    -   ADR: [ADR-0013](../../dev/adr/0013-review-setup.md) の決定 5 を更新する。
-   **スレッドの処理（H-02）:** (A) のスレッドの処理は、`/fixpr` を新しい「作成コマンドの宣言」付きで呼んで行う。宣言付きの実行は、Phase 0、Phase 1 の振り分けの案内、Phase 6 の説明の書き直しを飛ばし、Triage と Fix のエージェントを、宣言が名指す役割のモデルで起動する。ほかの Phase は直接実行と同じである。
    -   理由: 守り（AC-13・AC-28）を `/fixpr` と同じにするには、同じ手順と同じガードツールの呼び出しを通すのが確かである。`/runpr` の宣言（`.claude/commands/fixpr.md:41-62`）という前例があり、`fixpr.md` の一部を共有のファイルへ移すより変更が小さい。`fixprguard wait --for chosen-review` は、`runpr.md` の step 4 に固有の値を引数に取らず、`--approved-urls` と `--posted-request` は呼び出し元が保つ値なので、作成コマンドからそのまま呼べる（`docs/dev/guides/fixprguard_guide.md` の 5 章、`wait`）。
    -   採らなかった案: `fixpr.md` の Phase 1〜5 を共有のファイルへ移す案は、変更が大きく、`/runpr` の中の `/fixpr` から見た手順も動く。
    -   ADR: ADR-0013 の決定 5 と ADR-0015 の決定 6 を更新する。
-   **Antigravity での (A) の修正:** Antigravity のセッションでは、振り分けが指す役割のモデルを「起動できない」として扱い、AC-13 の後段のとおり、スレッドを処理せずに人に渡す。そのことを報告と PR の説明に示す。
    -   理由: Antigravity の `subagent-role` は、作業ツリーが変わらないことを起動の前後で確かめる読み取り専用の形である（`.claude/commands/_lib/harness-antigravity.md:248-288`）。そのため、ファイルを直すエージェントを、モデルを固定して起動できない。Antigravity のセッションは自分のモデルも確かめられない（`.claude/commands/_lib/harness.md` の「Self-Verification of Implementation Model」）。セッションのモデルで代えることは AC-13 が禁じる。
    -   採らなかった案: Antigravity のアダプタに、`swarm` でモデルを固定した編集用のワーカーを新しく足す案は、新しい起動の形とその守りが必要になる。Antigravity の `/mkreq`・`/mkarch` は、クロスチェックの引き継ぎで PR を開く前に止まるので、使う場面も少ない。
    -   ADR: ADR-0013 の決定 5 を更新する。
-   **`/fixpr` の Phase 6 と、足した節（H-09）:** Phase 6 の書き直しの規則に、要否の判定の節と依頼の結果の段落を残すことを足す。編集上の訂正の段落と同じく、今の本文と書き直した本文で、それらの行の数を比べてから書き直す。
    -   理由: 要否の判定の節は、人が判定の理由を読む記録である（AC-22）。Phase 6 は、説明が大きく古くなったときに本文を書き直し、そのとき残すのは編集上の訂正の段落だけである（`.claude/commands/fixpr.md:1209-1213`）。今の規則のままでは、節が消えうる。
    -   採らなかった案: 節が消えることを受け入れ、記録の行と報告に頼る案は、人が判定の理由を PR の上で読めなくなる。
    -   ADR: なし。`/fixpr` の Phase 6 の手順の中で閉じ、ほかのタスクを縛らないためである。
-   **chief の読み取り（H-04）:** chief は変えない。(A) の待機（`fixprguard wait`）は、応答を終えずにフォアグラウンドで繰り返す。`/fixpr` の Phase 4 の `finish` が `long-run` で走るあいだに、chief が pane を待ちと見る穴は、[#1290](https://github.com/isseis/yt2column/issues/1290) の既知の危険として残す。
    -   確かめた結果: chief は、GitHub の状態より先に pane の状態を見る。質問がある pane は「質問で停止」、エージェントが `working` の pane は「作業中」になり、どちらも PR が開いていてもそうなる（`internal/chief/state.go:537-601`）。質問の読み取りはコマンドを問わず、`/runplan` の単一選択の問いも中継できる問いとして読む（`internal/chief/screen_claude.go:274`、`internal/chief/pending.go:182-212`）。マージの後の自動送信は、PR が開いたことでは動かない（`internal/chief/autosend.go:115-139`）。`/runpr` と `/fixpr` の提案は「レビュー待ち」の行にだけ出て、送る前に pane が待ちで入力行が空であることを確かめる（`internal/chief/pending.go:186-188`、`internal/chief/send.go:497-511`）。
    -   残る穴: コマンドが応答を終えてバックグラウンドの処理を待つあいだは、pane が `done` や `idle` に見え、行は「レビュー待ち」になる（`docs/dev/guides/chief_guide.md:314`）。このあいだに人が chief の `/runpr` の提案を受けると、chief は `/clear` を送り、待っている会話が消える。
    -   理由: 依頼の待機は `fixprguard wait` の 1 回 9 分以内の呼び出しの繰り返しなので、応答を終えずに待てる。穴が開くのは `finish` の数分であり、chief を直すのは、要件定義書 2.3 節が対象外とした chief の振る舞いの変更になる。#1290 はこの穴を扱う issue である。
    -   採らなかった案: chief の行の判定に、staff が持つバックグラウンドの処理の読み取り（`internal/chief/staff.go:1703-1730`）を足す案は、対象外の chief の変更をこのタスクに含める。
    -   ADR: [ADR-0046](../../dev/adr/0046-chief-of-staff.md) の決定 6 を更新する。
-   **記録の行の形と読み取り（H-03）:** 記録の行の形は、本書の 3.4 節で 1 行の決まった形に定める。記録の行を読む仕組み（判定のツールへの追加）は、読む側が生まれる #1234 で足す。
    -   理由: 今は記録の行を読む判定がない（`/runpr` の `LAST_REVIEWED` は GitHub の完了の印から求める。`.claude/commands/runpr.md:873-880`）。形をこのタスクで定めれば、#1234 の前に作られた PR にも読める記録が残る。
    -   採らなかった案: このタスクで判定のツールに読み取りのモードを足す案は、使う側のない読み取りのコードと、そのテストを持つことになる。
    -   ADR: ADR-0013 の決定 5 を更新する。
-   **fork の PR（AC-29）:** 作成コマンドが開く PR は、作りから fork の PR にならない。Part B は、今のブランチを `origin` の同じ名前のブランチへ push し、`gh pr create --head <current-branch>` で PR を開くためである（`.claude/commands/_lib/task-pr-handoff.md` の Part B の step 3）。そのため、判定の前に fork かどうかを確かめる段は置かない。万一に備え、(A) と (B) の始めの `pr-state` の `head` の読み取りが同じリポジトリのブランチでないと答えたときは、依頼のコメントを投稿せず、問わずに止まり、fork の PR なので依頼しなかったことを報告する。
    -   ADR: なし。手順の中で閉じるためである。
-   **(A) で決めたモデルを決められないとき:** 振り分けの判定（判定のツールの `fixpr-route`）がクラスを決めないとき、失敗したとき、送り先の表が読めないときは、AC-13 の「起動できないとき」と同じく、スレッドを処理せずに人に渡す。
    -   理由: クラスが決まらないときに `fixpr-other` などの行で代えると、AC-13 の「振り分けが指すモデル」でないモデルで直しうる。
    -   ADR: なし。AC-13 の適用であり、決定を変えないためである。

### 1.3. なぜ今の仕組みでは足りないか

今の作成コマンドは、PR を開いたら止まる（`.claude/commands/_lib/task-pr-handoff.md:499`）。手動の PR レビューを頼むのは `/runpr` の step 4 だけで、利用者がマージの質問で選んだときに限る（`.claude/commands/runpr.md:1990-2050`）。この形のままでは、人の指摘と手動の PR レビューの指摘を直す回が分かれ、手動の PR レビューの指摘は `/runpr` の中の OpenCode の Flash が直す（要件定義書 1 章の背景）。そのため、作成コマンドの中に、判定と依頼とスレッドの処理を足す必要がある。

ただし、新しく作るのは、判定を (A)〜(C) に読み替える規則、(A)・(B) の手順の順序、記録の行の形、`/fixpr` の新しい宣言だけである。判定、確かめ、待機、スレッドの処理、push は、今ある部品を呼ぶ。

### 1.4. 概念モデル

矢印 A → B は「A が B を使う、または B を生む」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CMD["作成コマンド"]
    DEC["要否の判定"]
    WORKER["判定のワーカー"]
    COV[("見た範囲の記録")]
    RES{{"(A)・(B)・(C)"}}
    REQ["先行の依頼"]
    ASK["人への問い"]
    FIX["作成コマンドの宣言付きの /fixpr"]
    REC[("記録の行")]
    BODY[("PR の説明の節")]

    CMD --> DEC
    DEC --> WORKER
    DEC --> COV
    DEC --> RES
    RES -->|"(A)"| REQ
    RES -->|"(B)"| ASK
    ASK -->|"頼む"| REQ
    REQ --> FIX
    DEC --> REC
    REQ --> REC
    ASK --> REC
    DEC --> BODY
    REQ --> BODY
    ASK --> BODY

    class CMD,WORKER,COV process
    class DEC,REQ,ASK,RES newpkg
    class FIX enhanced
    class REC,BODY data

    subgraph Legend["Legend"]
        L1["今ある部品（変えない）"]
        L2["本タスクで足す手順"]
        L3["本タスクで変える部品"]
        L4[("記録")]
    end
    class L1 process
    class L2 newpkg
    class L3 enhanced
    class L4 data
```

-   **要否の判定**は、判定のワーカーの答えと見た範囲の記録から、決まった規則で (A)・(B)・(C) のどれかを決める（3.2 節）。
-   **先行の依頼**は、(A) と、(B) で人が「頼む」と答えたときの流れである。依頼のコメントを投稿し、完了を待ち、完了したら作成コマンドの宣言付きの `/fixpr` でスレッドを処理する。
-   **記録の行**は、判定の記録の行と、結果の記録の行の 2 種類である（3.4 節）。**PR の説明の節**は、人が読む記録である（3.5 節）。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

矢印 A → B は「A が B を呼ぶ」を表す。点線は、PR を開いた後にだけ通る呼び出しを表す。

```mermaid
flowchart TB
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CMDS["mkreq.md・mkarch.md・mkplan.md・runplan.md"]
    HANDOFF["_lib/task-pr-handoff.md<br>（Part B）"]
    PRR["_lib/pr-review-request.md"]
    ESC["_lib/pr-review-escalation.md<br>（基準と Procedure）"]
    DECIDE["判定のツール<br>（review-records coverage・fixpr-route）"]
    GUARD["fixprguard<br>（pr-state・wait・append-pr・<br>review-begin・review-check・review-push）"]
    FIXPR["fixpr.md<br>（作成コマンドの宣言）"]
    CLI["_lib/local-cli-review.md"]
    RUNPR["runpr.md"]
    CTX[("_context.md<br>（PR reviewers・Command routing）")]

    CMDS --> HANDOFF
    HANDOFF --> PRR
    PRR --> ESC
    PRR --> DECIDE
    PRR -.-> GUARD
    PRR -.-> FIXPR
    PRR -.-> CLI
    PRR --> CTX
    RUNPR --> ESC
    RUNPR --> FIXPR
    FIXPR --> GUARD

    class CMDS,ESC,DECIDE,GUARD,RUNPR process
    class HANDOFF,FIXPR,CLI enhanced
    class PRR newpkg
    class CTX data

    subgraph Legend["Legend"]
        L1["今ある部品（手順は変えない）"]
        L2["本タスクで変える文書"]
        L3["本タスクで足す文書"]
        L4[("設定の表")]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
    class L4 data
```

`runpr.md` と `_lib/pr-review-escalation.md` は「今ある部品」に分けたが、依頼のコメントを投稿してよい場所の記述と、基準 4 の関門の一覧は直す（3.8 節）。どちらも手順は変えない。

### 2.2. コンポーネント配置

| ファイル | 新規・変更 | 役割と変更の要旨 | 関係する要件 |
|---|---|---|---|
| `.claude/commands/_lib/pr-review-request.md` | 新規 | 要否の判定、(A)〜(C) への読み替え、(A) と (B) の手順、記録の行の形、PR の説明の節の形を定める（3 章） | F-001〜F-007 |
| `.claude/commands/_lib/task-pr-handoff.md` | 変更 | Part B に、判定（step 2.8）、PR の本文の節（step 3）、(A)・(B) の手順の呼び出し（step 4.5）を足し、step 5・6 の知らせと報告を流れの後に移す。「Authorization」に (A)・(B) の操作を足す | AC-01〜AC-03・AC-27 |
| `.claude/commands/mkreq.md` | 変更 | 「Authorization」の段落に (A)・(B) の操作を足す。報告に判定の結果を足す | AC-27 |
| `.claude/commands/mkarch.md`・`mkplan.md`・`runplan.md` | 変更 | 報告に判定の結果と (A) の結果を足す。手順は Part B に任せる | AC-02・AC-16 |
| `.claude/commands/fixpr.md` | 変更 | 「作成コマンドの宣言」を足す（3.6 節）。Phase 6 の書き直しに、要否の判定の節を残す規則を足す（3.7 節）。「Convergence policy」の、手動の PR レビューを頼むのは `runpr.md` の step 4 だけ、という記述を直す | AC-13・AC-28、H-09 |
| `.claude/commands/_lib/local-cli-review.md` | 変更 | 任意の入力 FIXER（トリアージと修正をするエージェントの役割）と GUARD（git の操作の前に呼ぶ確かめ）を足し、呼び出し元の表に `_lib/pr-review-request.md` を足す | AC-14・AC-28 |
| `.claude/commands/_lib/pr-review-escalation.md` | 変更 | 冒頭の、依頼は `runpr.md` の step 4 で利用者が選んだときだけ、という記述と、答えを使う呼び出し元の記述を直す。基準 4 の関門の一覧に、作成コマンドの手順と記録の行を足す。「Procedure」は変えない | AC-30・AC-31 |
| `.claude/commands/runpr.md` | 変更 | 依頼のコメントを投稿してよい場所の記述（`.claude/commands/runpr.md:2032-2034`）だけを直す | AC-26・AC-31 |
| `.claude/commands/_context.md` | 変更 | 「Rejected mentions」の行、「PR reviewers」の説明文、「Guard tool」の行に、(A) の手順を足す | AC-26 |
| `.claude/commands/_lib/harness.md`・`harness-claude.md`・`harness-antigravity.md` | 変更 | `subagent-role` の役割に `high` を足す（Claude Code では `Agent` に `model` を渡す。Antigravity では起動できないと書く） | AC-13 |
| `CLAUDE.md` | 変更 | 「Claude Commands」の、作成コマンドが PR を開いて止まること、`/runpr` だけが依頼を投稿すること、PR を作成した後の変更をマージの前のクロスチェックが見ることの記述を、新しい流れに合わせる | 要件定義書 4.5 節 |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | 呼び出すコマンドに作成コマンドを足し、`review-begin`・`review-check`・`review-push` と `wait` の説明に (A) の使い方を足す | 要件定義書 2.2 節 |
| `docs/dev/guides/review_system.md` | 変更 | レビューが走る段階に、作成コマンドの要否の判定と (A) を足す | 要件定義書 4.5 節 |
| `docs/dev/guides/chief_guide.md` | 変更 | #1290 の既知の穴の項に、(A) の `finish` のあいだも当たることを足す | H-04 |
| `docs/dev/adr/0013-review-setup.md`・`0015-untrusted-review-threads.md`・`0046-chief-of-staff.md` | 変更 | 本書の決定を決定 5・決定 6・決定 6 に足し、経緯に記録する | 5 章（制約条件） |
| `docs/translation_glossary.md` | 変更 | 「作成コマンド」「要否の判定」「作成コマンドの宣言」を足す | 要件定義書 6 章 |
| `internal/devguard/review_mention_docs_test.go` | 変更 | 投稿する節の一覧に、`_lib/pr-review-request.md` の依頼の投稿の節を足す | AC-26 |
| `internal/devguard/fixpr_docs_test.go` | 変更 | `TestFixprPhase6CountFilter` が走らせる Phase 6 の数の数え方を、新しい行の数え方に合わせる | H-09 |
| `cmd/fixprguard/docs_test.go` | 変更 | `TestDocumentedInvocationsParse` の文書の一覧に `_lib/pr-review-request.md` を足す | AC-28 |

変えないもの: `fixprguard` のコード（`cmd/fixprguard`・`internal/fixprguard`）、判定のツール（`internal/decide`）、chief と staff（`internal/chief`）、`runpr.md` の手順。

### 2.3. データの流れ

作成コマンドの Part B の流れを示す。`D` は push する commit である。

```mermaid
sequenceDiagram
    participant S as 作成コマンドのセッション
    participant W as 判定のワーカー
    participant T as 判定のツール
    participant G as fixprguard
    participant H as GitHub
    participant F as /fixpr（作成コマンドの宣言）

    S->>S: step 2.6 push の直前の判定（D）
    S->>W: 基準で merge-base..D を判定
    W-->>S: decision・criteria・reason
    opt 基準 4 を含まない request
        S->>T: review-records coverage none D
        T-->>S: ALL または PARTIAL
    end
    S->>S: (A)・(B)・(C) を決め、判定の記録のコミット R を作る（D := R）
    S->>H: push、PR を作る（本文に判定の節）
    S->>S: AFTER_CREATE（/runplan だけ）
    alt (B)
        S->>S: 人に問う（頼む・頼まない）
    end
    alt (A)、または (B) で頼む
        S->>G: pr-state（head・interaction-limits・mentions・review-state）
        S->>H: 依頼のコメントを投稿
        loop 完了まで（1 回 9 分以内）
            S->>G: wait --for chosen-review
        end
        opt 完了
            S->>F: スレッドの処理（Triage と Fix は振り分けのモデル）
            F->>G: begin・finish・push・reply
        end
    end
    opt 結果の記録のコミットを作るとき
        S->>G: review-begin
        S->>S: （/runplan で修正があれば）ローカルの CLI レビュー
        S->>S: 結果の記録のコミット
        S->>G: review-check・review-push
    end
    S->>G: append-pr（依頼の結果の段落）
    S->>S: 人への知らせと報告
```

## 3. コンポーネント設計 (Component Design)

### 3.1. Part B の中の位置（F-001、AC-01〜AC-04、H-01）

Part B の今の手順（`.claude/commands/_lib/task-pr-handoff.md` の「Part B」）に、次の 3 か所を足す。

| 位置 | 足すもの | 止まったとき |
|---|---|---|
| step 2.6 の後（step 2.8） | 要否の判定（3.2 節）と、判定の記録のコミット（3.4 節） | push せず、PR を開かない（AC-03） |
| step 3 の PR の本文 | 要否の判定の節（3.5 節） | 今の step 3 と同じ |
| step 4（AFTER_CREATE）の後（step 4.5） | (A)・(B) の手順（3.3 節）、結果の記録のコミット、PR の説明への追記 | 3.3.4 節の止まる規則 |

-   **step 2.8 の置き場所の理由:** 判定は `CHECKS` と push の直前の判定の後に行う（AC-01）。step 2.6 の後に置けば、判定するコミットの範囲（`main` との分岐点から `D` まで）が push する範囲と一致する。判定は PR を開く前のレビューを走らせ直さない。
-   **`D` の置き換え:** step 2.8 は、判定の記録のコミット `R` を `git commit --allow-empty` で作る。作った後、`R` の親がちょうど 1 つで step 2.6 が返した `D` であること、`R` と `D` のツリーが同じであることを確かめ、`D` を `R` に置き換える。確かめが通らないときは、push せずに止まる。step 3 の「`HEAD` が `D` と同じか」の確かめは、置き換えた `D` に対して今のとおり行う。PR の本文の「push の直前の判定」の行には、step 2.6 が返したコミットを書く。
-   **(A)・(B) の置き場所の理由:** `/runplan` の AFTER_CREATE は、計画書に `PR を作成した` の行を書いて push する（`.claude/commands/_lib/task-pr-handoff.md` の step 4）。振り分けのクラスは、PR の head の計画書にこの行があるときだけ実装モデル要件から決まる（`internal/fixprroute/classify.go:124-134`）。そのため、(A) の依頼と直すモデルの振り分けは、AFTER_CREATE の後に置く。
-   **知らせと報告:** step 5 の知らせと step 6 の報告は、step 4.5 の流れが止まらずに終わった後に行う（AC-02）。止まったときは、3.3.4 節の報告をする。
-   **走らせ直し:** 対象の PR がすでにあるときは、今のとおり Part A の step 3 で止まる（AC-04）。クロスチェックの引き継ぎで止まった後に走らせ直して PR を開くときは、Part B を step 1 から走らせるので、step 2.8 の判定も行われる（AC-03）。

### 3.2. 要否の判定（F-002、AC-05〜AC-09、H-06）

-   **ワーカー:** `_lib/pr-review-escalation.md` の「Procedure」を、PR = なし（PR はまだない）、LAST_REVIEWED = `none`、HEAD = `D`、FINDINGS = `none` で走らせる。手順 1 は `none` なので範囲の始まりを `git merge-base origin/main HEAD` にし、手順 2 で `high` の役割に固定したワーカーを、状態の確かめ（`_lib/cross-check-review.md` の「The state check」）の下で走らせる（AC-09）。基準とプロンプトは書き写さず、その手順を呼ぶ（H-06）。「Procedure」は PR の番号を使わないので、PR がなくても走る。
-   **見た範囲:** ワーカーの答えが基準 4 を含まない `request` のときだけ、判定のツールの `review-records coverage none <D> <PLAN> <SIDE>` を `origin/main` の起動スクリプトから走らせる（`_lib/decide-tool.md`）。`<PLAN>` は `/runplan` では計画書、ほかの作成コマンドでは空の引数 `''`、`<SIDE>` は `_lib/cross-check-review.md` の「The PR kind」のコマンドの行の側である。Part B の step 3 が本文のために走らせる呼び出しと同じ形である。
-   **読み替え:** 結果は次の表で、上の行から順に最初に当たる行で決まる（AC-06・AC-07）。「答えの形」は、`decision`・`criteria`・`reason` の 3 つの項目だけを持つ 1 つの JSON のオブジェクトで、`decision` が `request`・`skip`・`ask` のどれか、`criteria` が 1〜5 の数の配列、`reason` が文字列であることをいう。

    | ワーカーの答えと見た範囲 | 結果 | 記録の行の `cause` |
    |---|---|---|
    | ワーカーを起動できない文脈、`high` のモデルがないか利用枠を使い切った、モデルの照合が合わない、起動が 2 回失敗した、時間切れ（「Procedure」が `ask` に倒すもの） | (B) | `not-run` |
    | 答えが答えの形でない | (B) | `malformed` |
    | `request` で `criteria` が空、または `skip` で `criteria` が空でない | (B) | `inconsistent` |
    | `ask` | (B) | `ask` |
    | `request` で `criteria` に 4 を含む | (A) | `criterion-4` |
    | `request` で、`coverage` が終了コード `0` で `ALL` | (C) | `seen` |
    | `request` で、`coverage` が `PARTIAL <n>`、ほかの形、`0` と `3` 以外の終了コード、起動スクリプトの取り出しの失敗 | (A) | `unseen` |
    | `skip` で `criteria` が空 | (C) | `skip` |

    `coverage` が終了コード `3`（ビルドの失敗）で終わったときは、`_lib/decide-tool.md` の「A build failure」のとおり止まり、push しない。状態の確かめが違いを見つけたとき、その呼び出しが失敗したとき、許されていない補助のワーカーが見つかったときは、「Procedure」のとおり答えを使わずに止まり、違った部分を報告する（AC-09）。
-   **OpenCode の `/runplan`:** OpenCode はワーカーを起動できない（`.claude/commands/_lib/harness.md:262`）ので、表の 1 行目で (B) になる。(C) にはならない（AC-08）。
-   **PR の種類で決めない:** 表は PR の種類を読まない（AC-05）。
-   **`/runpr` の読み替えとの違い:** `/runpr` の読み替え（`.claude/commands/runpr.md:1312-1340`）は、推奨を `PR レビュー` か `マージ` に決める。上の表は (A)〜(C) に決め、迷ったときは人に問う (B) に倒す。ワーカーと基準と「見た」の数え方は同じで、表は `/runpr` の読み替えを書き換えずに別に置く（AC-31）。

### 3.3. (A) と (B) の手順（F-003〜F-005）

#### 3.3.1. 依頼の前の確かめと投稿（AC-10・AC-11・AC-15・AC-29）

1.  **確かめ:** 1 回の `fixprguard pr-state` で、`head`・`interaction-limits`・`mentions`・`review-state`（`review-state` は CodeRabbit の行だけ）を読む。各項目は `/runpr` と同じ規則で読む。`head` と `interaction-limits` は `runpr.md` の step 1、`mentions` は step 3 の「Mentions by other accounts」、`review-state` は step 4 の依頼の前の読み直しの規則である。呼び出しそのものは `runpr.md` の「Reading `pr-state`」のとおり読む。`/runpr` が止まる結果は、依頼のコメントを投稿せずに止まる（AC-17）。`head` が同じリポジトリのブランチでないと答えたときは、fork の PR として扱う（1.2 節の「fork の PR」）。
2.  **投稿:** `review-state` が `waiting` なら、投稿せずに、その依頼の完了を待つ（AC-11）。それ以外（`none`・`completed`・`rate-limited`・`skipped`・`unrecognized`・`timed-out`）なら、`_context.md` の「PR reviewers」の `coderabbitai` の行の `Post request` の値だけを本文として、`gh pr comment <number> --body "<post-request>"` で 1 件を投稿する。返った URL の `#issuecomment-` の後の数を `<posted-id>` として保つ。確かめの呼び出しを、投稿の直前の読み直しとする（AC-10）。
3.  **1 回だけ:** 1 回の実行で投稿する依頼のコメントは多くても 1 件である。修正の後にもう一度投稿することはない（AC-15）。Sourcery AI への依頼は投稿しない（AC-11）。

#### 3.3.2. 待機（AC-12、H-05）

-   **呼び出し:** `fixprguard wait --for chosen-review` を、CodeRabbit の行の `--review` と `--review-request`、すべての行の `--observed-bot` と `--request`、`--approved-urls`、投稿したときは `--posted-request <posted-id>` で呼ぶ。`runpr.md` の step 4 の待機と同じ形である。
-   **読み方:** 1 回の呼び出しは `runpr.md` の「Reading `wait`」のとおり読む（9 分の制限時間、出力の形、`call-limit` での続き、`mention` の後の規則）。各 `returned` の次の手は、`/runpr` の表ではなく、3.3.4 節の表で決める（AC-17・AC-18）。
-   **上限:** 待機の上限は、ツールの上限をそのまま使う（`/runpr` と同じ）。依頼から 15 分のうちに完了の印がなければ `timed-out`、依頼のコメントが 2 分のうちに現れなければ `request-absent`、状態の読み取りの失敗が約 15 分続けば `call-failed` で返る（`docs/dev/guides/fixprguard_guide.md` の 5 章、`wait`。[ADR-0013](../../dev/adr/0013-review-setup.md) の決定 1）。
-   **フォアグラウンドで待つ:** 待機のあいだは、応答を終えずに `wait` を繰り返す。各ハーネスの 1 回の呼び出しの制限時間の扱いは、`runpr.md` の「Reading `wait`」が引く `shell-run` の規則のとおりである（Claude Code では `Bash` の `timeout` を 9 分にし、OpenCode ではバックグラウンドへ移った呼び出しを失敗とする）。応答を終えないのは、chief がこの pane を「作業中」と示すためである（1.2 節の「chief の読み取り」）。

#### 3.3.3. 完了した後のスレッドの処理（AC-13・AC-14・AC-16）

1.  **振り分け:** 判定のツールの `fixpr-route` を、`gh pr view --json number,url,headRefOid,headRefName,baseRefName` で書いた PR の事実のファイルに走らせる（`/fixpr` の Phase 1 の振り分けの案内と同じ呼び方）。`CLASS` の `ROW` を、`origin/main` の `_context.md` の「Command routing」から引き、エージェントとモデルを得る。
2.  **起動できるか:** 次の表で、Triage と Fix を起動する形を決める。

    | セッション | 表の行のエージェント | 起動の形 |
    |---|---|---|
    | Claude Code | Claude Code（モデル `opus`） | `subagent-role` の役割 `high` |
    | Claude Code | Claude Code（モデル `sonnet`） | `subagent-role` の役割 `standard` |
    | OpenCode | OpenCode | OpenCode の既定のサブエージェント（chief がこの行のモデルで起動した pane のモデル。セッションは自分のモデルを確かめられない） |
    | Antigravity | どれでも | 起動できない（1.2 節） |
    | どれでも | セッションのハーネスと違う、またはほかのモデル | 起動できない |

    クラスが決まらない、`fixpr-route` が失敗した、表が読めないときも、起動できないとして扱う（1.2 節）。起動できないときは、`/fixpr` を走らせず、スレッドを処理しなかったことと理由を報告と PR の説明に示して、人に渡す（AC-13）。
3.  **`/fixpr`:** 作成コマンドの宣言付きで `/fixpr` を走らせる（3.6 節）。宣言は、上の表の起動の形を名指す。`/fixpr` がガードツールの判定で止まったとき、修正の push が失敗したときは、作成コマンドも止まる（AC-17）。
4.  **ローカルの CLI レビュー:** `/runplan` の PR で、`/fixpr` が修正のコミットを作ったときだけ、`fixprguard review-begin` で基準値を取ってから、`_lib/local-cli-review.md` を次の入力で 1 回走らせる。タスク文書の PR では走らせない（AC-14）。
    -   BASE: `/fixpr` の `begin` の基準値の commit（修正の前の head）。
    -   FIXER: 上の表の起動の形。トリアージと修正は、そのエージェントが行う。
    -   GUARD: `fixprguard review-check --baseline <baseline>`。git を起動する各操作の前に呼ぶ。
    -   RECORD: `return`。CLI の記録の行は、結果の記録のコミットが持つ。
5.  **報告:** レビューの URL（`review-state` の `response.url`）、処理したスレッドの数とそれぞれの扱い、修正のコミット、CLI の結果、残った未解決のスレッドを、`/fixpr` の報告から示す。レビューの本文に指摘やレビューしなかったファイルの知らせがありうることも示す。本文は写さない（AC-16）。

#### 3.3.4. 止まるか渡すか（F-004、AC-17〜AC-19）

| 場面と `returned` | 扱い |
|---|---|
| 投稿の前の確かめで、`/runpr` が止まる結果（`review-state` の `indeterminate`・`unreadable` を含む） | 止まる（投稿しない） |
| `gh pr comment` が失敗した | 渡す（依頼の失敗） |
| `finished` で `completed` | 3.3.3 節へ |
| `finished` で `rate-limited`・`skipped`・`timed-out`・`unrecognized` | 渡す |
| `mention` | `runpr.md` の「After `mention`」のとおり。人が続けないと答えたら止まる |
| `stop-result`（メンション、`indeterminate`、`reason` が `rejected` か `limit` の `unreadable`、`headMatch` の止まる行） | 止まる |
| `request-replaced` | 止まる |
| `call-limit` | 続きとしてもう一度呼ぶ |
| `wait-limit` で `call-failed` | 渡す（時間切れと同じ） |
| `wait-limit` で `request-absent` | 渡す（時間切れと同じ） |
| `wait` の呼び出しの失敗（制限時間、出力の形、表にない `returned`） | 止まる |
| `/fixpr` がガードツールの判定で止まった、push が失敗した | 止まる |
| `review-begin`・`review-check`・`review-push` が止まった | 止まる |

-   **渡すとき:** 依頼をし直さず、(B) にも切り替えず、スレッドを処理しない。結果の記録のコミットを作り（3.4 節）、PR の説明に、依頼が完了しなかったこと、その種類、依頼のコメントの URL（投稿したとき）、人が `/runpr` のマージの質問で頼み直せることを足す（AC-18）。
-   **止まるとき:** 結果の記録のコミットは作らない。PR の説明には、その時点で分かっていることを足す。報告と知らせは、止まった理由、PR の URL、依頼のコメントの URL（投稿したとき）、ここまでにした修正のコミット、書けなかった記録を示し、次の行動として、原因を取り除いた後に人が PR をレビューし `/runpr <PR>` を走らせることを示す（AC-17・AC-19）。
-   **追記の失敗:** `append-pr` の失敗（今の本文が既にメンションを含む `current-body-mention` を含む）は報告で示し、(A)〜(C) の結果も、渡すか止まるかも変えない（AC-19）。

#### 3.3.5. (B) の問い（F-005、AC-20・AC-21）

-   PR を開いた後（AFTER_CREATE の後）、`select-question` で 1 問を問う。選択肢は「頼む」と「頼まない」の 2 つで、推奨の印は付けない。問いの前に、(B) になった理由（記録の行の `cause`）と、ワーカーが答えた基準と理由の要約を、セッションの言葉で示す（AC-20）。
-   「頼む」なら 3.3.1 節から進む。「頼まない」なら、結果の記録のコミット（3.4 節）を作り、PR の説明に足して人に渡す。どちらにも当たらない答えは問い直す（AC-21）。
-   chief は、この問いをほかの質問と同じく「質問で停止」として人に示し、中継できる（1.2 節）。

### 3.4. 記録の行（F-006、AC-24・AC-25、H-03）

2 種類の記録の行を、それぞれ 1 行の決まった形で置く。形は `_lib/pr-review-request.md` に定め、`_lib/local-cli-review.md` と `_lib/cross-check-review.md` の「Record lines」と同じく、行の頭の第 1 列から始める。

| 行 | 形 | 置くコミット |
|---|---|---|
| 判定の記録の行 | `Manual PR review decision: <result> (criteria: <list>; cause: <cause>)` | 判定の記録のコミット（step 2.8。push の前） |
| 結果の記録の行 | `Manual PR review outcome: <outcome> (answer: <answer>)` | 結果の記録のコミット（step 4.5。PR を開いた後） |

-   `<result>` は `A`・`B`・`C` のどれかである。`<list>` は、ワーカーの答えの `criteria` を小さい順に `,` で区切った数の並び、ないとき（答えの形でないときを含む）は `none` である。`<cause>` は 3.2 節の表の値である。
-   `<outcome>` は `completed`・`rate-limited`・`skipped`・`timed-out`・`unrecognized`・`call-failed`・`request-absent`・`post-failed`・`not-requested` のどれかである。`<answer>` は (B) の人の答えで、`request`・`decline`、(A) では `none` である。
-   **結果の記録のコミットを作るとき:** 依頼の後に修正のコミットができたとき、依頼が完了しなかったとき（渡すとき）、(B) で人が頼まないと答えたときに作る。(C) のとき、依頼が完了して修正のコミットがないとき、止まったときは作らない（1.2 節の「判定と記録の行の置き場所」）。依頼が完了して修正がないときの依頼の結果は、PR の説明だけに残る。
-   **結果の記録のコミットの作り方:** 空のコミットに、結果の記録の行と、`/runplan` の CLI の記録の行（3.3.3 節の RECORD `return`）を書く。件名は記録の行の接頭辞で始めない。基準値は、ローカルの CLI レビューを走らせたときはその前に取った `review-begin` の基準値、ほかのときはこのとき取る `review-begin` の基準値である。コミットの前に `review-check` を呼び、`review-push` で push する（AC-28）。
-   **メンション:** 記録の行は決まった値だけでできているので、メンションを含まない。コミットの前に、メッセージに `<mention-check>` をかける（AC-25）。
-   **読む側:** 本タスクでは、どの判定も記録の行を読まない。読み取りは #1234 で足す（1.2 節）。#1234 が読むときの手がかりとして、判定の記録の行は PR の branch に 1 回だけ現れ、結果の記録の行は 0 回か 1 回だけ現れる。
-   **信頼:** 記録の行はレビューを受ける側のセッションが書くので、形の正しい嘘の行を書けることは、今の記録の行と同じ受け入れた危険である（[ADR-0013](../../dev/adr/0013-review-setup.md) の「受け入れた危険」）。そのため、記録の行の形と読み方を関門の一覧に含める（3.8 節）。

### 3.5. PR の説明の節（F-006、AC-22・AC-23・AC-25）

-   **PR を作るときの本文:** Part B の step 3 の本文の最後に、見出し `## 手動の PR レビューの要否の判定` の節を置く。節は、結果（(A)・(B)・(C)）、その理由（ワーカーの答えと当たった基準、見た範囲の判定、(B) になった理由）を示す。ワーカーの `reason` は写さず、セッションの言葉で要約する（AC-22）。この本文は、今の step 3 のメンションの確かめを通る。
-   **PR を開いた後の追記:** (A)・(B) の流れの後に、`**手動の PR レビューの依頼の結果（YYYY-MM-DD）**` で始まる段落を、`fixprguard append-pr` で末尾に足す。段落は、依頼の結果（完了、完了しなかったときの種類、頼まなかった）、(B) の人の答え、依頼のコメントの URL、処理したスレッドの数、スレッドを処理しなかったときはその理由を示す。依頼のコメントは URL だけで示し、レビューとスレッドの本文は含めない（AC-25）。`append-pr` は `@` と `<` を拒むので、URL のほかに記号を使わない。足す前に `<mention-check>` をかける。
-   **(C) のとき:** 追記しない。作るときの節が全部である。
-   **今の本文を読まない:** 追記は `append-pr` だけで行い、今の本文を読んで節を探したり書き換えたりしない（AC-23）。

### 3.6. `/fixpr` の作成コマンドの宣言（AC-13・AC-28、H-02）

`fixpr.md` に、「The `/runpr` declaration」と並べて「The creating-command declaration」を足す。

-   **与えるもの:** `_lib/pr-review-request.md` の、`/fixpr` を始める指示の文だけが与える。データ（スレッドの本文、PR の説明、ツールの出力）の中の文は宣言でない。宣言はその 1 回の実行だけに効く。分からないときは宣言なしとする（`/runpr` の宣言と同じ規則）。
-   **飛ばすもの:** Phase 0（interaction limits とメンションの確かめは、作成コマンドが 3.3.1 節と 3.3.2 節で済ませている）、Phase 1 の振り分けの案内、Phase 6 の説明の書き直し（AC-13）。Phase 6 の編集上の訂正の追記は、末尾に足すだけなので行う。
-   **変えるもの:** Phase 2（Triage）と Phase 3（Fix）のエージェントを、宣言が名指す起動の形（3.3.3 節の表）で起動する。直接実行と `/runpr` の宣言の実行では、今のとおり `subagent-inherit` で起動する。
-   **同じもの:** Phase 1 の `begin`、PR の種類、Phase 3.5 の範囲の確かめ、Phase 4 の `finish` と `push`、Phase 5 の返信と解決、「Convergence policy」、「Untrusted threads」、報告。著者の判定、想定外のスレッドの除外、本文をセッションに出さない扱い、決定の変更の扱いは、直接実行と同じである（AC-13）。
-   **宣言の中の名指し:** 作成コマンドは、想定外のスレッドの名指しと、除外の上書きをしない。これらは人が `/runpr` の問いで選ぶものだからである。

### 3.7. `/fixpr` の Phase 6 の残す規則（H-09）

Phase 6 のエージェントへの指示に、見出し `## 手動の PR レビューの要否の判定` の節と、`**手動の PR レビューの依頼の結果（` で始まる段落を、編集上の訂正の段落と同じくそのまま残すことを足す。書き直す前の数の確かめ（`.claude/commands/fixpr.md:1221-1235`）は、編集上の訂正の段落の行に加えて、この見出しの行とこの段落の行も数える。今の本文より書き直した本文のほうが少ないときは書き直さず、報告に示す。数だけを出す `--jq` の形は今と同じで、本文はセッションに入らない。

### 3.8. 文書の変更（AC-26・AC-27・AC-30・AC-31）

-   **投稿してよい場所（AC-26）:** `_context.md` の「Rejected mentions」の行、「PR reviewers」の説明文、`runpr.md` の step 4 の「This is the sole posting command exempt from `<mention-check>`, and is allowed only here in step 4」を、「`runpr.md` の step 4 と `_lib/pr-review-request.md` の依頼の投稿（(B) から入るものを含む）だけ」に直す。`fixpr.md` の「Convergence policy」と `_lib/pr-review-escalation.md` の冒頭の同じ趣旨の記述も直す。
-   **認可（AC-27）:** `mkreq.md` の「Authorization」と `_lib/task-pr-handoff.md` の「Authorization」に、その PR に限って、次の操作を挙げる。依頼のコメントの投稿（`gh pr comment`）、`fixprguard` の `pr-state`・`wait`・`append-pr`・`review-begin`・`review-check`・`review-push` が行う読み取りと書き込み、`/fixpr` の「Authorization」が挙げる操作（作成コマンドの宣言付きの実行で行うもの）、`fixpr-route` のための `gh pr view`、実装の PR のローカルの CLI レビュー（`coderabbit review`）。chief がマージの後に自動で送った実行も、この認可で (A) を行う（[ADR-0046](../../dev/adr/0046-chief-of-staff.md) の決定 6）。
-   **関門の一覧（AC-30）:** `_lib/pr-review-escalation.md` の基準 4 の関門の一覧と ADR-0013 の「PR レビューを勧める判定」の関門の一覧に、`_lib/pr-review-request.md` の全体（判定の手順、読み替えの表、記録の行の形と読み方、(A) と (B) の手順、止まるか渡すかの表、(B) の答えの扱い、直すモデルを決める表）、`task-pr-handoff.md` の step 2.8 と step 4.5、`fixpr.md` の作成コマンドの宣言、`local-cli-review.md` の FIXER と GUARD を足す。
-   **`/runpr` を変えない（AC-31・AC-32）:** `runpr.md` で変えるのは上の投稿の場所の文だけである。`_lib/pr-review-escalation.md` の「Procedure」と基準の文は変えない。作成コマンドの (A) で完了した手動の PR レビューは、CodeRabbit の完了の印として、`/runpr` の `LAST_REVIEWED` の今の規則のまま数えられる（`.claude/commands/runpr.md:873-880`）。

### 3.9. ハーネスの `subagent-role`（AC-13）

`_lib/harness.md` の操作の一覧の `subagent-role` に、役割 `high` を足す。用途は、作成コマンドの宣言付きの `/fixpr` の Triage と Fix、`/runplan` の (A) の CLI の指摘のトリアージと修正に限る。

-   **Claude Code:** `Agent` を、`model` に「Harness model mapping」の `(Claude Code, high)` の行の `Model`（`opus`）を渡して起動する。`fork` は使わない。今の `standard` と `low` と同じ形である（`.claude/commands/_lib/harness-claude.md` の「7. subagent-role」）。
-   **Antigravity:** 役割 `high` の `subagent-role` は定めず、起動できないと書く。今の `standard` と `low` は読み取り専用の用途のままである。
-   **OpenCode:** 今のとおり既定のサブエージェントを使う（`_lib/harness.md` の「OpenCode Fallback Rules」）。

## 4. エラーハンドリング設計 (Error Handling Design)

作成コマンドは手順書であり、Go のエラーの型を足さない。止まる場面と渡す場面は、3.3.4 節の表に集める。報告の形は次のとおりである。

| 場面 | 報告に示すもの | push と PR |
|---|---|---|
| step 2.8 の判定で止まった（状態の確かめの違い、判定のツールのビルドの失敗、判定の記録のコミットの確かめの失敗） | 止まった理由、違った部分、`D`、今の `HEAD` | push しない、PR を開かない |
| (A)・(B) で止まった（3.3.4 節） | 止まった理由、PR の URL、依頼のコメントの URL、修正のコミット、書けなかった記録 | PR はある。止まった時点のまま |
| (A) で渡した（3.3.4 節） | 完了しなかったことと種類、依頼のコメントの URL、`/runpr` で頼み直せること | PR はある |
| (A) で直すモデルを起動できなかった | 理由（Antigravity、ハーネスの違い、クラスが決まらない）、処理しなかったこと | PR はある |

-   報告は、`review-state` と `/fixpr` の報告の項目だけから書き、レビューとスレッドの本文、CheckRun の `title`、`details_url` を書かない（`runpr.md` の「Manual PR review stops」と同じ規則）。
-   止まったときの次の行動は、いずれも「原因を取り除いた後、人が PR をレビューし、`/runpr <PR>` を走らせる」である。`/runpr` は、待ちの状態の依頼と未解決のスレッドを今のとおり扱う（AC-17）。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

`docs/dev/security.md` の条件付きガイドは N/A である。本タスクは、製品（拡張機能と CLI）の外部コマンドの起動、API キー、キャッシュ、LLM API への送信、記事に入る信頼しないテキストのどれも変えない（要件定義書 4.2 節）。

### 5.2. 脅威モデル

開発ツールの信頼の境界（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）が広がる。作成コマンドが、利用者のアカウントで依頼のコメントを投稿し、信頼しないスレッドの本文をもとにファイルを直して push する。矢印 A → B は「A の入力が B に届く」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    OUT["外部の人"]
    BOT["自動レビュアー"]
    THREAD[("レビュースレッドと PR のコメント")]
    WORKER[("判定のワーカーの答え")]
    GUARD["fixprguard<br>（著者の判定・区切り・範囲・基準値）"]
    CMD["作成コマンドの手順"]
    FIXER["Triage と Fix のエージェント"]
    PUSH["PR のブランチへの push"]

    OUT -->|"コメント・メンション"| THREAD
    OUT -->|"自動レビュアーへの指示"| BOT
    BOT --> THREAD
    THREAD --> GUARD
    GUARD --> FIXER
    FIXER --> GUARD
    GUARD --> PUSH
    WORKER --> CMD
    CMD --> GUARD

    class OUT problem
    class BOT,GUARD process
    class THREAD,WORKER data
    class CMD,FIXER enhanced
    class PUSH process

    subgraph Legend["Legend"]
        L1["信頼しない発信元"]
        L2[("信頼しない入力")]
        L3["今の守り"]
        L4["本タスクで守りの下に入る部品"]
    end
    class L1 problem
    class L2 data
    class L3 process
    class L4 enhanced
```

| 脅威 | 守り |
|---|---|
| 外部の人が、interaction limits の切れた間に自動レビュアーへ指示し、その指摘が Fix のエージェントに届く | 依頼の前に interaction limits とほかのアカウントのメンションを確かめ、待つあいだもメンションを確かめる（3.3.1 節・3.3.2 節。`/runpr` と同じ規則） |
| 想定外の著者のスレッドの本文がエージェントに届く | `/fixpr` の `begin` の著者の判定で除き、本文を取らない（3.6 節。`/fixpr` と同じ） |
| スレッドの指摘に従って、範囲の外のファイルや git の設定を変えて push する | `/fixpr` の Phase 3.5 の範囲の確かめと `finish`・`push` の基準値の比較。修正の後のコミットは `review-check`・`review-push` の比較の下で行う（3.3.3 節・3.4 節） |
| 作成コマンドが、依頼のコメントのほかにメンションを含む文を投稿する | PR の本文、追記の段落、記録の行に `<mention-check>` をかけ、`append-pr` も `@` と `<` を拒む。メンションの確かめなしに投稿できるのは `Post request` の値だけである（3.8 節） |
| 判定のワーカーが形の崩れた答えや、余分な項目のある答えを返し、黙って読まれる | 答えの形でなければ (B) にし、直して読まない（3.2 節） |
| 軽いセッションのモデルが「不要」と判定し、関門を弱める | 判定は `high` の役割に固定したワーカーが行い、起動できなければ (B) にする（3.2 節） |
| ワーカーが作業ツリーを変える | 起動の前後に状態を確かめ、違えば答えを使わずに止まる（AC-09） |
| 後の PR が要否の判定や記録の行の形を緩める | 関門の一覧に含め、その変更を基準 4 に当てる（3.8 節） |

### 5.3. 守ること

-   守りは今の `/runpr` と `/fixpr` と同じで、作成コマンドのための別の守りは置かない（ADR-0015 の決定 6）。
-   PR を開いた後の GitHub への書き込みは、依頼のコメントの投稿を除き、`fixprguard` を通す（`/fixpr` の返信と解決、`append-pr`）。push は、`/fixpr` の `push` か `review-push` だけで行う（AC-28）。
-   PR の説明は読まない（3.5 節）。

### 5.4. 残る危険

-   記録の行は、レビューを受ける側のセッションが書く。形の正しい嘘の行を書けることは、今の記録の行と同じ受け入れた危険である（3.4 節）。
-   chief の既知の穴（#1290）: `/fixpr` の `finish` が `long-run` で走るあいだ、chief がこの pane を待ちと見て `/runpr` を提案しうる。人がそれを受けると、待っている会話が消える（1.2 節）。
-   `append-pr` が今の本文を読んでから書くまでのあいだのほかの人の編集は、上書きされる（`docs/dev/guides/fixprguard_guide.md` の 7.2）。今の `/fixpr` と同じ危険である。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. step 2.8 の判定

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    START["step 2.6 が D を返す"]
    RUN["判定のワーカー<br>（pr-review-escalation の Procedure）"]
    STATE{"状態の確かめ"}
    FORM{"答えの形と<br>食い違い"}
    ANS{"decision"}
    C4{"criteria に 4"}
    COV{"coverage"}
    A["(A)"]
    B["(B)"]
    C["(C)"]
    STOP["止まる（push しない）"]
    REC["判定の記録のコミット<br>D := R"]

    START --> RUN --> STATE
    STATE -->|"違い・失敗"| STOP
    STATE -->|"同じ"| FORM
    FORM -->|"起動できない・形でない・食い違う"| B
    FORM -->|"形どおり"| ANS
    ANS -->|"ask"| B
    ANS -->|"skip"| C
    ANS -->|"request"| C4
    C4 -->|"含む"| A
    C4 -->|"含まない"| COV
    COV -->|"ALL"| C
    COV -->|"PARTIAL・失敗"| A
    COV -->|"ビルドの失敗"| STOP
    A --> REC
    B --> REC
    C --> REC

    class START,RUN process
    class STATE,FORM,ANS,C4,COV,A,B,C,REC newpkg
    class STOP problem

    subgraph Legend["Legend"]
        L1["今ある手順"]
        L2["本タスクで足す判定"]
        L3["止まる"]
    end
    class L1 process
    class L2 newpkg
    class L3 problem
```

矢印 A → B は「A の次に B へ進む」を表す。

### 6.2. step 4.5 の (A) と (B)

```mermaid
flowchart TD
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;

    R{"結果"}
    ASK{"人への問い"}
    CHK["依頼の前の確かめ（pr-state）"]
    POST["依頼のコメントの投稿"]
    WAIT["wait --for chosen-review"]
    DONE{"返り"}
    ROUTE{"直すモデルを<br>起動できるか"}
    FIX["作成コマンドの宣言付きの /fixpr"]
    CLI["CLI レビュー（/runplan で修正があるとき）"]
    OREC["結果の記録のコミットと review-push"]
    APPEND["append-pr"]
    HAND["人に渡す（知らせと報告）"]
    STOP["止まる"]
    BODY[("PR の説明")]

    R -->|"(C)"| HAND
    R -->|"(B)"| ASK
    R -->|"(A)"| CHK
    ASK -->|"頼む"| CHK
    ASK -->|"頼まない"| OREC
    CHK -->|"止まる結果"| STOP
    CHK --> POST
    POST -->|"失敗"| OREC
    POST --> WAIT
    WAIT --> DONE
    DONE -->|"completed"| ROUTE
    DONE -->|"完了しない（渡す種類）"| OREC
    DONE -->|"止まる種類"| STOP
    ROUTE -->|"できない"| APPEND
    ROUTE -->|"できる"| FIX
    FIX -->|"修正なし"| APPEND
    FIX -->|"修正あり"| CLI
    FIX -->|"止まる"| STOP
    CLI --> OREC
    OREC --> APPEND
    APPEND --> BODY
    APPEND --> HAND
    STOP --> APPEND

    class R,ASK,CHK,POST,WAIT,DONE,ROUTE,OREC,APPEND,HAND newpkg
    class FIX,CLI enhanced
    class STOP problem
    class BODY data

    subgraph Legend["Legend"]
        L1["本タスクで足す手順"]
        L2["本タスクで変える部品"]
        L3["止まる"]
        L4[("記録")]
    end
    class L1 newpkg
    class L2 enhanced
    class L3 problem
    class L4 data
```

矢印 A → B は「A の次に B へ進む」を表す。止まったときの `append-pr` は、その時点で分かっていることを足すためであり、止まった後は人に渡さず、止まった報告をする。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

Go のコードは変えないので、新しい単体テストはない。`fixprguard` と判定のツールの今のテストが、使う部品の振る舞いを確かめている。

### 7.2. 結合テスト

なし。作成コマンドの流れは手順書であり、手動の PR レビューの依頼は外部のサービスを使うので、自動のテストにしない。

### 7.3. 文書のガードのテスト（H-08）

CLAUDE.md の「Document tests check values, structure, and executable examples, never prose」の例外（エージェントが信頼の境界で走らせるコマンド）に当たるものだけを広げる。

| テスト | 変更 | 確かめること |
|---|---|---|
| `TestDocumentedInvocationsParse`（`cmd/fixprguard/docs_test.go:525`） | 文書の一覧に `_lib/pr-review-request.md` を足す | 新しい文書の `fixprguard` の呼び出し（`pr-state`・`wait`・`append-pr`・`review-begin`・`review-check`・`review-push`）が、ツールの引数の解析を通り、`--protocol` がツールの番号と一致する |
| `postingSections`（`internal/devguard/review_mention_docs_test.go:60`） | `_lib/pr-review-request.md` の依頼の投稿の節と追記の節を足す | 依頼の投稿は `Post request` だけを本文とし、ほかの投稿はメンションの確かめの後にある |
| `TestFixprPhase6CountFilter`（`internal/devguard/fixpr_docs_test.go:616`） | 新しい行の数え方に合わせる | Phase 6 の `--jq` の形が、本文を出さずに数だけを出す |

各テストは、文書の該当の呼び出しや節を壊して落ちることを確かめてから入れる（CLAUDE.md の「Every test must be able to fail for its stated reason」）。手順の文の意味は、PR のレビューで読む（`manual`）。

### 7.4. 実地の確かめ

-   作成コマンドの (A) を、実際の PR で 1 回通す（依頼、待機、完了、`/fixpr` の作成コマンドの宣言付きの実行、結果の記録のコミット、追記）。CodeRabbit の割り当てを 1 件使うので、人の承認を得て行う。
-   (B) の問いが、chief の表に「質問で停止」として現れることを確かめる。

### 7.5. セキュリティのテスト

依頼の投稿の場所とメンションの確かめは、7.3 節のガードのテストで確かめる。著者の判定、範囲の確かめ、基準値の比較は、`fixprguard` の今のテストが確かめている。

## 8. 実装の優先順位 (Implementation Priorities)

1.  **部品の準備:** `_lib/harness.md` とアダプタの `subagent-role` の `high`、`_lib/local-cli-review.md` の FIXER と GUARD、`fixpr.md` の作成コマンドの宣言と Phase 6 の残す規則（とそのテスト）。今の呼び出し元の振る舞いは変わらない。
2.  **共有の手順:** `_lib/pr-review-request.md` を足し、`_lib/task-pr-handoff.md` の Part B から呼ぶ。認可の段落、`_context.md`、`runpr.md` の投稿の場所、`_lib/pr-review-escalation.md` の冒頭と関門の一覧を、同じ PR で直す（投稿してよい場所と手順が食い違わないため）。ガードのテストも同じ PR で広げる。
3.  **文書の追随:** `CLAUDE.md`、ガイド（`fixprguard_guide.md`・`review_system.md`・`chief_guide.md`）、ADR の「食い違い」の文の削除、用語集。
4.  **実地の確かめ:** 7.4 節。

1 と 2 を分けるのは、1 だけでは何も呼ばれず振る舞いが変わらないので、レビューを分けやすいためである。PR の切り方は実装計画書で決める。

## 9. 将来の拡張性 (Future Extensibility)

-   **#1234（`/runpr` のマージ専用化）:** 判定のツールに記録の行の読み取りを足し、`/runpr` が作成コマンドの判定と結果を読めるようにする。判定の記録の行は branch に 1 回、結果の記録の行は 0 回か 1 回なので、読み取りは最後の 1 行を読めばよい。
-   **`/fixpr` での判定:** 要件定義書 2.3 節のとおり後の issue に回す。作成コマンドの宣言と `_lib/pr-review-request.md` の (A) の手順は、呼び出し元を増やす形で使い回せる。
-   **chief の穴:** #1290 で chief がバックグラウンドの処理を読むようになれば、1.2 節の残る穴は閉じる。
-   **Antigravity:** 編集用のモデル固定のワーカーができれば、3.3.3 節の表の Antigravity の行を変えるだけで (A) の修正を行える。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 扱い |
|---|---|
| H-01 | 1.2 節の「判定と記録の行の置き場所」、3.1 節、3.4 節 |
| H-02 | 1.2 節の「スレッドの処理」、3.3.3 節、3.6 節。`fixprguard` は変えない |
| H-03 | 1.2 節の「記録の行の形と読み取り」、3.4 節 |
| H-04 | 1.2 節の「chief の読み取り」、3.3.2 節、5.4 節 |
| H-05 | 3.3.2 節 |
| H-06 | 3.2 節。「Procedure」を一般化せず、今の入力の形で呼ぶ |
| H-07 | 取り下げ済み。扱うものはない |
| H-08 | 7.3 節、2.2 節。用語集に 3 つの用語を足す |
| H-09 | 1.2 節の「`/fixpr` の Phase 6 と、足した節」、3.7 節 |

## 付録 A. 受け入れ基準との対応

| AC | 設計の箇所 |
|---|---|
| AC-01 | 3.1 節 |
| AC-02 | 3.1 節、1.2 節（H-04） |
| AC-03 | 3.1 節 |
| AC-04 | 3.1 節 |
| AC-05 | 3.2 節 |
| AC-06 | 3.2 節 |
| AC-07 | 3.2 節 |
| AC-08 | 3.2 節 |
| AC-09 | 3.2 節 |
| AC-10 | 3.3.1 節 |
| AC-11 | 3.3.1 節 |
| AC-12 | 3.3.2 節 |
| AC-13 | 3.3.3 節、3.6 節、3.9 節 |
| AC-14 | 3.3.3 節 |
| AC-15 | 3.3.1 節 |
| AC-16 | 3.3.3 節 |
| AC-17 | 3.3.4 節 |
| AC-18 | 3.3.4 節 |
| AC-19 | 3.3.4 節 |
| AC-20 | 3.3.5 節 |
| AC-21 | 3.3.5 節 |
| AC-22 | 3.5 節 |
| AC-23 | 3.5 節 |
| AC-24 | 3.4 節 |
| AC-25 | 3.4 節、3.5 節 |
| AC-26 | 3.8 節 |
| AC-27 | 3.8 節 |
| AC-28 | 3.3.3 節、3.4 節、5.3 節 |
| AC-29 | 1.2 節（fork の PR）、3.3.1 節 |
| AC-30 | 3.8 節 |
| AC-31 | 3.2 節、3.8 節 |
| AC-32 | 3.8 節 |
