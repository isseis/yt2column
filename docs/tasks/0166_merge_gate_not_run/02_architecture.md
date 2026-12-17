# アーキテクチャ設計書：マージの前のクロスチェックを起動できない文脈の /runpr を止め、Claude Code で走らせる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-17 |
| Review date | 2026-12-17 |
| Reviewer | isseis |
| Comments | - |

対応する要件定義書: [01_requirements.md](01_requirements.md)。設計への申し送り: [design_handoff.md](design_handoff.md)。

この設計で、承認済みの要件定義書の AC-10 を改める決定の変更をした。要件定義書は `draft` に戻してある（要件定義書 1 節の「設計の際の決定変更（2026-12-17）」）。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **止める判定は表から引く:** `/runpr` が起動できない文脈かどうかは、3 つの入力だけから決める。ハーネスの判定（`.claude/commands/_lib/harness.md` の「Deterministic Harness Detection」）、`_context.md` の「Harness model mapping」の PR の種類の役割の行、アダプタが定める起動の条件である。ハーネスの名前や会話の文からは推し量らない（要件定義書 4.3 節）。
-   **止まるときは何も残さない:** 止まる `/runpr` は、記録の commit、push、マージの質問、GitHub への書き込みのどれも行わない（AC-01・AC-06）。そのため、次の Claude Code の `/runpr` は止まる前と同じ範囲を見る（AC-07）。
-   **staff は自分の記録と状態から決める:** staff のツールは、ワーカーの報告の文を読まない（[ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 4）。Claude Code の runpr の手順に進むかは、GitHub の状態、`origin/main` の `_context.md`、staff 自身の記録から決める。判定のツールは呼ばない。
-   **送り先の値は送り先の表の 1 か所に置く:** Claude Code の runpr の手順の送り先は、送り先の表の新しい行が持つ。`runpr.md`・staff のツール・chief のツールは値を書き写さない（要件定義書 4.5 節）。
-   **今ある仕組みを使い、作り直さない:** 見ていない commit の判定は `/runpr` の今の判定（判定のツールの `merge-gate` のモード）を使う。staff の送信は 0149 の送信の手順を使う。新しく作るのは、`/runpr` の止まる段、staff の新しい手順と結果、送り先の表の行だけである。

### 1.2. 設計の際に決めたこと（2026-12-17）

-   **H-01 の確かめの結果:** 突き合わせた 0〜8 秒の `unavailable` の記録は、Antigravity の軽い側が書いた。手元に残る Antigravity の記録（`~/.gemini/antigravity-cli/brain/<会話>/.system_generated/logs/transcript.jsonl`）を、記録の commit と突き合わせた。
    -   #1351 の PR を開く前の記録（`unavailable; 0s`、commit `070b89731`）は、Antigravity の `/runplan 0149` のセッションが書いた。
    -   #1352 のマージの前のクロスチェックの記録（`unavailable; 2s`、commit `47b507f177` と `b05c5fb5bf`）は、Antigravity の `/runpr 1352` のセッションが書いた。そのセッションでは、軽い側の `swarm`（`claude-opus-5-5-high`）のワーカーの起動が 2 回とも `RESOURCE_EXHAUSTED (code 429): Third-party quota reached`（リセットまで約 81 時間）で失敗していた。
    -   `unavailable; 8s` の記録も、Antigravity の `/runpr 1352` と `/runplan 0141` のセッションの記録に現れた。
    -   OpenCode の記録（`~/.local/share/opencode/opencode.db`）には、該当する時刻のセッションも、記録の行を書いた操作もなかった。Claude Code の transcript にもなかった。
    -   #1353 の記録を書いたセッションは特定していない。入れ子の `/runpr` や staff が送った `/runpr` の記録は見つからなかった（staff は Antigravity の pane へ送らない）。
    -   結論: 突き合わせた記録の理由は正しく、要件定義書 1 節の背景が想定した「OpenCode の誤った記録」ではなかった。Claude Code の記録でもない。Antigravity の軽い側は起動できる文脈なので、F-002 のとおり記録して進む。この範囲は本タスクでは塞がらず、別の issue [#1439](https://github.com/isseis/yt2column/issues/1439) で扱う（人の承認を得て起こした）。要件定義書の背景の文には、この結果を書き足した。
    -   ADR: なし。確かめの結果であり、決定を変えないためである。
-   **止まる段の置き場所（H-02）:** `/runpr` の止まる段は、`runpr.md` の「Merge gate」の条件の直後、基準をとる前に置く。判定のツールには置かない。
    -   理由: 判定のツールは、どのハーネスで走っているかを知らない。ハーネスの判定は、セッションが自分の組み込みのツールから行うものである（`_lib/harness.md`）。条件の直後に置くと、「見ていない commit がある」と分かった場面でだけ止まるので、AC-03 の振る舞いが変わらない。
    -   ADR: なし。[ADR-0050](../../dev/adr/0050-fable-partial-review.md) の決定 10 を手順の上に置く方法であり、ほかのタスクを縛らないためである。
-   **staff が送るかの決め方（H-03）:** staff は、runpr の手順の依頼の間に人への質問がなかったことで、Claude Code の runpr の手順に進む。判定のツールは呼ばない。送り先が起動できない文脈のエージェントかは、重い側と軽い側のどちらかの役割のワーカーを起動できないかで決める。承認済みの要件定義書の AC-10 を改める決定の変更である（要件定義書 1 節の「設計の際の決定変更（2026-12-17）」）。
    -   理由: F-001 で止まる `/runpr` は人に質問をしない（AC-01）。マージの質問に人が答えた `/runpr` は質問をしている。staff は、ワーカーが質問で止まるたびに、待ちの記録を自分で書く（`internal/chief/staff.go:1257-1300`、commit `55514f1fb`）。この記録を見れば、止まった `/runpr` をふつうは送り漏らさず、人が断ったマージもふつうは聞き直さない。例外は 5.4 節に挙げる。
    -   採らなかった案: 判定のツールの `merge-gate` のモードの出力で決める案。次の 3 つの問題がある。
        -   引数を `runpr.md` と同じ元から求めると、手動の PR レビューの状態、計画書の PR、PR の種類を Go で読み直すことになる。`runpr.md` の文と実装が二重になる。
        -   最も保守的な引数（`LAST_REVIEWED` は `none`、PLAN は空、SIDE は `heavy`）で呼ぶと、軽い側の PR と実装の PR では条件がほとんど常に成り立つ（`internal/decide/review_records.go:87` と `:106-113`）。人が断ったマージを、そのたびに Claude Code で聞き直すことになる。また、PLAN を空にすると記録だけの commit の数え方が変わり（`internal/decide/bookkeeping.go:108-170`、`review_records.go:1504-1507`）、送るべきときに送らない場合がわずかに残る。
        -   どちらの引数でも、インストールされた staff のツールが判定のツールをビルドして走らせることになる。今の規則（`docs/dev/conventions/dev_tools.md` の「Main-built tools」）は、それを手順にしか認めていない。
    -   ADR: [ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 10 を更新した。
-   **止まった報告の NEXT の行（H-05）:** 止まった `/runpr` の報告には NEXT の行を書かない。Claude Code で `/runpr <PR>` を走らせることは、`NEXT` で始まらない行に書く。
    -   理由: chief の自動送信の照合は、NEXT の行がない pane を照合に通し、`NEXT: なし` の pane では自動送信を止める（`internal/chief/autosend.go:528-532`）。そのため、NEXT の行を書かなければ chief の照合を変えずに済む。今の `runpr.md` も、NEXT の行は手順 5 の報告にしか書かない（`.claude/commands/runpr.md:2052-2059`）。HEAD が detached のときの自動送信と `runpr` の行の pane の空け直しへの影響は、3.2 節に書く。
    -   採らなかった案: `NEXT: なし` を書き、chief の照合の規則を変える案。chief の読み取りとテストが増える。
    -   ADR: なし。報告の形はこのタスクの中で閉じるためである。
-   **待ち受けの上限（H-07）:** Claude Code の runpr の手順の待ち受けの上限は 240 分とし、runpr の手順の 120 分は変えない。
    -   理由: Claude Code の runpr の手順では、今の runpr の手順に次の作業が加わる。マージの前のクロスチェックのワーカー（上限 30 分）、直しのビルドの確かめ、記録の commit、新しい head の CI の待機（上限 60 分）である。人の答えを待つ間は上限に数えない（[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-25a）。240 分は、よくある場合が収まる値であり、最悪の場合の上限ではない。0149 の runpr の手順の 120 分と同じ考え方である。runpr の手順の上限を上げると、OpenCode の `/runpr` が詰まったときに気づくのが遅れる。
    -   ADR: なし。定数の値だからである。
-   **名前（H-04・H-06）:** 送り先の表の行は `runpr-merge-gate`、staff の手順は `runpr_merge_gate`、新しい結果は `no_threads_unasked` とする。
    -   理由: 行の名前にエージェントの名前を入れない。送り先の表は、行を書き換えるだけで別のエージェントへ移せる形だからである（`.claude/commands/_context.md` の「Command routing」）。結果の名前は、今の `no_threads` に「質問がなかった」を足したものとして読めるようにする。用語集の「Claude Code の runpr の手順」は、要件定義書の用語をそのまま使う。
    -   ADR: なし。名前はこのタスクの中で閉じるためである。
-   **表の読み取りの共有:** 「Harness model mapping」の読み取りを、判定のツールと staff のツールが共有するパッケージに移す。今の読み取り（`internal/decide/harness_mapping.go:64` の `parseHarnessMapping`）は判定のツールの中にあり、外から呼べない。
    -   理由: staff のツールも同じ表を読むので、読み取りの規則を 2 か所に持たない（DRY）。表の文法は `_context.md` が定め、それは変えない。
    -   ADR: なし。コードの置き場所であり、判定のツールの振る舞いも表の文法も変えないためである。

### 1.3. なぜ今の仕組みでは足りないか

-   **`/runpr`:** 今の `runpr.md` は、起動できない文脈でも止まらない。マージの前のクロスチェックの基準をとり（`fixprguard review-begin`）、「Entry 5: merge gate」のステップ 3 で起動できないと分かると、`not run agent-cannot-call` を記録して push し、マージの質問へ進む（`.claude/commands/runpr.md:895-932`、`.claude/commands/_lib/cross-check-review.md:789-791`）。この記録は範囲を見たものに数えないので、修正のラウンドの範囲はどのレビューも見ないまま残る。止まる段がないので、手順の文を少し直すだけでは F-001 を満たせない。
-   **staff:** 今の runpr のワークフローは、runpr の手順の後に PR が開いていてスレッドがなければ、`runpr_no_merge` で止まる（`internal/chief/staff_workflow.go:325`）。止まった理由を状態から見分ける手段がないので、F-003 には新しい結果と手順が要る。
-   **送り先の表:** 今の 13 行には、Claude Code へ staff の `/runpr` を送る行がない（`.claude/commands/_context.md:184-198`）。`runpr` の行を Claude Code に変える案は、要件定義で退けた。

### 1.4. 概念モデル

実線の矢印 A → B は「A の結果で B に進む」を表す。点線の矢印は「A の値を B が読む」を表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    MAP[("Harness model mapping")]
    WAITS[("staff の待ちの記録")]
    COND["Merge gate の条件"]
    LAUNCH{"起動の確かめ"}
    STOP["止まった /runpr"]
    STAFF["staff の結果の読み取り"]
    CCRUNPR["Claude Code の runpr の手順"]
    GATE["マージの前のクロスチェック"]

    COND --> LAUNCH
    LAUNCH -->|"起動できない"| STOP
    LAUNCH -->|"起動できる"| GATE
    STOP --> STAFF
    STAFF -->|"no_threads_unasked"| CCRUNPR
    CCRUNPR --> GATE
    MAP -.-> LAUNCH
    MAP -.-> STAFF
    WAITS -.-> STAFF

    class MAP,WAITS data
    class COND process
    class LAUNCH,STOP,STAFF,CCRUNPR,GATE enhanced

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["今ある仕組み（変えない）"]
        L3["足すか変える仕組み"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

-   **起動できない文脈:** `/runpr` を走らせているハーネスとセッションが、PR の種類の役割のマージの前のクロスチェックのワーカーを起動できない文脈（要件定義書 3.1 節）。
-   **起動の確かめ:** `runpr.md` の「Merge gate」に足す段。起動できない文脈なら止まる（3.1 節）。
-   **`no_threads_unasked`:** staff のツールが依頼の終わりに読む新しい結果。PR が開いていてスレッドがなく、依頼の送り先が起動できない文脈のエージェントで、その依頼の間に質問の待ちの記録がない（3.4 節）。
-   **Claude Code の runpr の手順:** runpr の手順が `no_threads_unasked` で終わった後に、送り先の表の `runpr-merge-gate` の行の pane へ staff の `/runpr` を送る手順（3.3 節）。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

矢印 A → B は「A が B を呼ぶか読む」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    WTCTX[("作業ツリーの _context.md")]
    MAINCTX[("origin/main の _context.md")]
    REC[("staff の記録")]
    RUNPR["runpr.md"]
    CCR["_lib/cross-check-review.md"]
    LAUNCHER["_lib/decide-launcher.sh"]
    DEC["internal/decide"]
    STAFFT["internal/chief"]
    HMAP["internal/harnessmapping"]

    RUNPR --> WTCTX
    RUNPR --> CCR
    RUNPR --> LAUNCHER
    LAUNCHER --> DEC
    DEC --> MAINCTX
    DEC --> HMAP
    STAFFT --> MAINCTX
    STAFFT --> REC
    STAFFT --> HMAP

    class WTCTX,MAINCTX,REC data
    class RUNPR,CCR,LAUNCHER,DEC,STAFFT enhanced
    class HMAP newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L3["変える仕組み"]
        L4["新しいパッケージ"]
    end
    class L1 data
    class L3 enhanced
    class L4 newpkg
```

`/runpr` は LLM のセッションなので、作業ツリーの `_context.md` を読む（`.claude/commands/_lib/harness-claude.md` など、今のアダプタと同じ）。staff のツールは送り先の表と同じく `origin/main` の版を読む。PR がこの表を変えるときは、2 つの読み方が食い違いうる。食い違うと、`/runpr` が止まったのに staff が送らないか、`/runpr` が進んで staff の判定に入らないかのどちらかになる。前者では staff は `runpr_no_merge` で止まり、人が Claude Code で `/runpr` を走らせる。表を変える PR はまれなので、この食い違いを受け入れる。

### 2.2. コンポーネント配置

| ファイル | 変更 | 責務 | 要件 |
|---|---|---|---|
| `.claude/commands/runpr.md` | 変更 | 「Merge gate」に起動の確かめの項目を足し、止まるときの報告の形を決める。「Back」の記録して進む文と、マージの質問の要約の種類 17 の添え書き（3.2 節）を改める | F-001・F-002・AC-18 |
| `.claude/commands/_lib/cross-check-review.md` | 変更 | Entry 5 のステップ 3 で起動できないと分かったときは、記録せずに呼び出し元へ返す。起動の手順のステップ 2 の表と「Record lines」の `agent-cannot-call` の説明を改める | AC-06・AC-17 |
| `.claude/commands/_lib/harness.md` | 変更 | 「OpenCode Fallback Rules」の 8 に、マージの前のクロスチェックでは記録せずに止まることを書く | AC-17 |
| `.claude/commands/_lib/harness-antigravity.md` | 変更 | マージの前のクロスチェックで起動できないときの扱いを、記録せずに止まる形に改める。重い側の `Launch` `none` の段落と、`swarm` を宣言していないセッションの規則（8 節の `pinned-worker` のステップ 1。軽い側にも当たる）の両方である。それ以外は変えない。重い側の PR を作る前の部分レビューは今のとおり受け渡しで止まり（`harness-antigravity.md` の重い側の段落と `cross-check-review.md` の「The handoff stop」）、`not run agent-cannot-call` を記録するのは、軽い側の PR を作る前の部分レビュー、merge check の git の失敗の代わりに走る standalone path、merge の後の確認で今のとおりである | AC-06・AC-17 |
| `.claude/commands/_context.md` | 変更 | 送り先の表に `runpr-merge-gate` の行を足し、注記の行の数を 14 にする。「Harness model mapping」の前文の読み手に staff のツールを足す | AC-09・AC-17 |
| `internal/harnessmapping`（新規） | 新規 | 「Harness model mapping」の読み取りと検査。`internal/decide/harness_mapping.go` から移す | AC-10 |
| `internal/decide/harness_mapping.go` | 変更 | 表の読み取りを `internal/harnessmapping` に移す。ほかの表の読み取りも使う補助とパターンの集め方は判定のツールに残す（3.7 節） | - |
| `internal/decide/review_records.go`・`internal/decide/high_review.go` | 変更 | `internal/harnessmapping` を使う。判定の振る舞いは変えない | - |
| `.claude/commands/_lib/decide-launcher.sh` | 変更 | `EXTRACT_PATHS` に `internal/harnessmapping` を足す。足さないと、`origin/main` で判定のツールのビルドがすべて失敗する | - |
| `internal/godepstest/godepstest_test.go` | 変更 | 判定のツールの依存の一覧に `internal/harnessmapping` を足す | - |
| `internal/devscripts/decide_launcher_test.go` | 変更なし | `EXTRACT_PATHS` を読み、判定のツールの依存と一致することを確かめる。一覧を値で持たないので、`internal/harnessmapping` を足すための変更はない | - |
| `docs/dev/conventions/package_reference.md` | 変更 | `internal/harnessmapping` の行を足す | - |
| `CLAUDE.md` | 変更 | 「Declare, don't infer」の判定のツールの例外の範囲に `internal/harnessmapping` を足す。「Claude Commands」の、起動できないハーネスで `not run` を記録するという記述を改める | AC-17 |
| `internal/chief/paneinput/paneinput.go` | 変更 | 送り先の行のキー `RouteRunprMergeGate` を `RouteRunpr` の次に足す。staff の `/runpr` を送り先の行つきで作れるようにする | AC-09・AC-13 |
| `internal/chief/routing.go` | 変更 | `runpr-merge-gate` の行を読む。chief 自身はこの行へ送らない | AC-09 |
| `internal/chief/staff_workflow.go` | 変更 | 手順 `runpr_merge_gate`、結果 `no_threads_unasked`、遷移、手順ごとの待ち受けの上限を宣言する | AC-10・AC-11・AC-12・AC-16・H-07 |
| `internal/chief/staff.go` | 変更 | 依頼の終わり（`result`）と次の依頼の判定（`decide`）で、同じ関数で `no_threads_unasked` を求める。待ち受けの上限を宣言から引く | AC-10・AC-14 |
| `internal/chief/records.go` | 変更 | chief のプロトコル番号を `main` の値 + 1 にする（3.6 節） | 4.4 |
| `.claude/commands/staff.md`・`.claude/commands/chief.md` | 変更 | `--protocol` の値。止まった理由の表の `no_pane` の行に、新しい詳細のときの人への案内を足す（3.6 節） | AC-14・AC-17 |
| `docs/dev/chief_architecture.md` | 変更 | staff のワークフローの手順・結果・止まる理由・読む入力。依頼の始めの記録の `command`（6.4.1 節）を「手順のコマンドの名前」とし、6.4.3 節の表で `step`（`fixpr`・`runpr`・`runpr_merge_gate`）と `command`（`fixpr`・`runpr`）の値を分ける。runpr の手順の `command` は `runpr` である（`internal/chief/staff_records.go:760-762`）。表の行を読むテスト（`internal/chief/staff_doc_test.go`）も合わせる | AC-17 |
| `docs/dev/guides/chief_guide.md` | 変更 | 2 章のプロトコル番号の表、staff の章、送り先の表の行の数、入れ直しの案内（3.6 節） | AC-17 |
| `docs/dev/guides/review_system.md` | 変更 | 起動できない文脈でのマージの前のクロスチェックの扱い | AC-17 |
| ADR-0013・ADR-0042・ADR-0050・ADR-0055 | 変更 | 要件定義書の AC-17 が挙げる記述。マージの前のクロスチェックの「食い違い」の項（ADR-0013・ADR-0042・ADR-0050 の決定 10・ADR-0055）を、PR-1 で除く | AC-17 |
| ADR-0058 | 変更 | 決定 10（この PR）。決定 3 のワークフローの手順を述べる記述と、決定 10 の「食い違い」の項（PR-2） | AC-17 |
| `docs/translation_glossary.md` | 変更 | 「起動できない文脈」「Claude Code の runpr の手順」を足し、「runpr のワークフロー」を改める | AC-17 |

`internal/chief/staff_records.go` は変えない。記録の手順と結果の名前は、`staff_workflow.go` の読み取り（`parseWorkflowStep`・`parseAssignmentOutcome`）を通して検査されるからである（`internal/chief/staff_records.go:756`・`:808`）。

### 2.3. データの流れ

staff のワークフローで、OpenCode の `/runpr` が止まり、Claude Code の `/runpr` がマージの前のクロスチェックを走らせるまでの流れを示す。

```mermaid
sequenceDiagram
    participant S as staff のツール
    participant O as OpenCode の pane
    participant G as GitHub と git
    participant C as Claude Code の pane

    S->>O: /runpr PR 番号 --staff (runpr の行)
    O->>G: merge-gate (origin/main の判定のツール)
    G-->>O: REVIEW
    O->>O: 起動の確かめ (起動できない)
    O-->>O: 止まる (記録・push・質問なし、NEXT の行なし)
    S->>G: PR の状態とスレッドを読む
    G-->>S: 開いている、スレッドなし
    S->>S: 依頼の agent を Harness model mapping で引く
    S->>S: その依頼の待ちの記録がないことを確かめる
    S->>C: /clear, /model opus, /effort medium, /runpr PR 番号 --staff
    C->>G: merge-gate (止まる前と同じ入力)
    G-->>C: REVIEW (止まる前と同じ範囲)
    C->>C: マージの前のクロスチェック、記録、push
    C->>C: マージの質問
```

## 3. コンポーネント設計 (Component Design)

### 3.1. `/runpr` の起動の確かめ（F-001、AC-01〜AC-06、H-02）

`runpr.md` のステップ 3 の「Merge gate」に、今の項目 1（条件）と項目 2（基準）の間に「起動の確かめ」の項目を足す。

-   **入る条件:** 項目 1 の条件がすべて成り立ち、`merge-gate` が `REVIEW` か `WHOLE` を出したとき。条件のどれかが成り立たないとき（`SKIP`、判定の失敗、head の違いなど）は、今のとおりこの項目を通らずにエスカレーションへ進む（AC-03）。
-   **決め方:** 次の 3 つだけから決める。文の解釈を減らすため、`runpr.md` は表を引く手順を短い固定の形で書く。
    1.  ハーネス: `_lib/harness.md` の「Deterministic Harness Detection」の結果（`Antigravity`・`Claude Code`・`OpenCode`）。
    2.  役割の行: 手順 2 の COMMAND から「The PR kind」で求めた役割（`cross-check` か `cross-check-light`）について、作業ツリーの `_context.md` の「Harness model mapping」のそのハーネスの行。
    3.  アダプタの起動の条件: セッションのアダプタ（`_lib/harness-<harness>.md`）と `_lib/harness.md` の「OpenCode Fallback Rules」が、この文脈ではワーカーを起動できないと定める条件。今は `harness-antigravity.md` の、入れ子の起動を禁じる規則と `swarm` を宣言していないセッションの規則、「OpenCode Fallback Rules」の 8（`pinned-worker` を使えない）である。
-   **起動できない文脈:** 次のどれかに当たるとき。`_lib/cross-check-review.md` の起動の手順のステップ 2 の表の 2 行と同じ区分である。
    -   表を読めたうえで、その役割の行がない（今は OpenCode の両方の役割）。表を読めないときは 4.1 節のとおり止まる。
    -   行の `Launch` が `none`（今は Antigravity の重い側）。
    -   アダプタの起動の条件に当たる。
-   **止まるときにすること:** 記録の commit、push、`fixprguard review-begin` の呼び出し、マージの質問、PR の説明・スレッド・コメントへの書き込みを、どれも行わない（AC-01）。3.2 節の報告を出して `/runpr` を終える。
-   **staff の `/runpr`:** `--staff` の `/runpr` も同じ項目を通る（AC-04）。0149 の AC-22（staff mode の差分は staff の `/runpr` の振る舞いに限る）は、F-001 には及ばない（要件定義書 5 節）。
-   **起動できる文脈:** Claude Code の `/runpr` と、軽い側の PR を `swarm` が使える Antigravity で走らせた `/runpr` は、この項目を通って今のとおり項目 2 へ進む（AC-05）。Antigravity の軽い側が利用上限で起動に失敗したときは、起動できる文脈での `not run unavailable` として今のとおり記録して進む（AC-08、1.2 節の H-01）。

#### 3.1.1. 基準の後に起動できないと分かったとき（AC-06）

起動の確かめで「起動できる」と読んだのに、実際には起動できないことがある。このときは、項目 2 で基準をとり、項目 3 で「Entry 5: merge gate」に入る。Entry 5 のステップ 3 で起動できないと分かったときの扱いを、次のとおり変える。

-   **今:** STATUS を `not run agent-cannot-call` にしてステップ 5 へ進み、記録の commit を作る（`.claude/commands/_lib/cross-check-review.md:789-791`）。`runpr.md` は push してマージの質問へ進む。
-   **変えた後:** 記録の commit を作らず、ワーカーもタイマーも起動しないまま、「起動できない」を呼び出し元へ返す。`runpr.md` の項目 3 はそれを受けて、push もマージの質問もせずに、3.2 節の報告で止まる。
-   **基準の記録のファイル:** `review-begin` が git のディレクトリに書いた記録のファイルは残る。次の `review-begin` が置き換えるので、後の Claude Code の `/runpr` の妨げにならない（`docs/dev/guides/fixprguard_guide.md` の `review-begin` の節）。

どちらの段で止まっても記録を残さないので、`merge-gate` のモードが次に出す範囲は止まる前と同じである（AC-07）。

#### 3.1.2. 変えないこと（F-002、AC-08）

起動できる文脈で走るマージの前のクロスチェックが `not run`（`unavailable`・`timeout`・`wrong-model`・`unreadable`・`no-target`）になったときは、今のとおり記録の commit を作って push し、エスカレーションとマージの質問へ進む。`not run … (agent-cannot-call)` の記録は、マージの前のクロスチェックでは書かれなくなる。PR を開く前の部分レビュー（OpenCode の `/runplan` など）では、今のとおり書かれる。

### 3.2. 止まった `/runpr` の報告（AC-02、H-05）

止まった `/runpr` は、最後の報告に次の 3 つを書く。

1.  この文脈では、マージの前のクロスチェックのワーカーを起動できないこと。ハーネスと役割を添える。
2.  見ていない commit があるので止まったこと。`merge-gate` の出力の 1 行目を添える。
3.  Claude Code で `/runpr <PR>` を走らせると、マージの前のクロスチェックが走ること。

報告には `NEXT` で始まる行を書かない（1.2 節）。chief の自動送信は、この報告を次のとおり扱う。chief は変えない。

-   **照合:** NEXT の行がない pane として通す（`internal/chief/autosend.go:530`）。後で Claude Code の `/runpr` がマージしたときの自動送信を止めない。
-   **HEAD が detached のときの自動送信:** chief は、`runpr` の行のエージェントの pane の最後の報告が、マージした PR と次の命令を挙げていることを求める（`internal/chief/autosend.go:585-601`）。staff の Claude Code の `/runpr` がマージしたときは、`runpr` の行の pane の最後の報告は止まった報告なので、自動送信は送らない。止める側に倒れるので、人が chief で次の命令を選ぶ。
-   **`runpr` の行の pane の空け直し:** 自動送信の後に `runpr` の行の pane を空ける処理も、最後の報告に NEXT の行がないので行わず、項目にも出さない（`internal/chief/autosend.go:915-921`）。止める側に倒れる。

マージの質問の要約にある `未実施・agent-cannot-call` の表示（種類 17）は、ブランチに残る古い記録を示すために残す。その添え書き「Claude Code で /runpr を走らせると実行される」は今の実行には当たらないので、古い記録だけを指す文に改める（AC-18）。

### 3.3. 送り先の表の行（AC-09、H-04）

`_context.md` の「Command routing」の、`runpr` の行の次に次の行を足す。

| Row | Command | Agent | Model | Effort |
|---|---|---|---|---|
| `runpr-merge-gate` | `/runpr` sent by staff after a `/runpr` of the `runpr` row stopped without a question | Claude Code | `opus` | `medium` |

-   **chief のツールの読み取り:** `internal/chief/routing.go` の `routingRows` に行を足し、`paneinput.RouteKeys()` の `RouteRunpr` の次に `RouteRunprMergeGate` を足す。chief のツールは今と同じく、表のすべての行がちょうど 1 回ずつあることを求める。行が欠けるか 2 回現れる表は読めず、chief と staff は何も送らない（AC-09）。
-   **chief 自身は送らない:** chief の提案と自動送信は、この行へ送らない。chief が人の選択で送る `/runpr` は、今のとおり `runpr` の行へ送る（要件定義書 2.3 節）。
-   **注記:** 新しい行の注記を足す。この行のエージェントは両方の役割のワーカーを起動できなければならず（そうでないと、送られた `/runpr` もまた止まり、`runpr_no_merge` で終わる）、chief はこの行へ送らない。「each of the thirteen rows」を 14 行に改め、`docs/dev/guides/chief_guide.md` の行の数の記述も合わせる（AC-17）。

### 3.4. staff の `no_threads_unasked` の判定（AC-10、H-03）

staff のツールは、依頼の終わりの結果を求めるとき、次のすべてが成り立てば結果を `no_threads_unasked` にする。成り立たないときは、今のとおり `no_threads` にする。

1.  PR が開いていて、未解決のスレッドがない。
2.  依頼の記録が 1 つ以上あり、最後の依頼の記録の `agent`（`claude_code` か `opencode`、`internal/chief/pending.go:316-326`）が示すハーネスについて、`origin/main` の `_context.md` の「Harness model mapping」で、`cross-check` と `cross-check-light` のどちらかの行がないか、`Launch` が `none` である。
3.  その run の待ちの記録（`StaffWait`、`internal/chief/staff_records.go:656-671`）に、段が `assignment_end` で、依頼の番号が最後の依頼の番号と同じものがない。

条件は手順によらずに求め、どの手順の後にどう進むかは遷移の表が決める（3.5 節）。run の始め（依頼の記録がなく、手順が `WorkflowStepNone`）では条件 2 が成り立たないので、結果は今のとおり `no_threads` になる。

-   **依頼の `agent` と表の `Harness` の対応:** 依頼の記録の `agent` は、今の `agentKindOf`（`internal/chief/staff.go:1762`）で `paneinput.AgentKind` に読む。`AgentClaudeCode` は `Claude Code`、`AgentOpenCode` は `OpenCode` の行に当たる。対応は staff のツールが型で持つ。staff は Antigravity の pane へ送らないので、Antigravity の値はない。対応にない値は「読めない」で止める。依頼の記録は送り先の表の行の名前を持たない（`internal/chief/staff_records.go:613-629`）。要件定義書の AC-10 のとおり、送るときにその行から決めた `agent` で決める。
-   **待ちの記録で足りる理由:** staff は依頼の終わりを待つ間、pane を繰り返し読む。ワーカーが質問で止まっていれば、待ちの記録を書いて `waiting_human` を返す（`internal/chief/staff.go:1624-1679`）。マージの質問は人の答えを待つので、ふつうは見落とさない。ただし、待ちの記録を書くのは、Herdr が pane を質問で止まった状態と示したときだけである（`internal/chief/staff.go:1651-1655`）。OpenCode のセッションが質問を番号つきの選択肢の平文で尋ねて手番を終えたとき（`.claude/commands/_lib/harness.md` の「OpenCode Fallback Rules」の 1）は、pane は止まった状態にならず、依頼は終わったと読まれる。このときも記録は残らず、OpenCode の pane の質問が答えられないまま Claude Code の `/runpr` を送る。staff が pane を読む間隔（5 秒、`internal/chief/staff.go:34`）より早く人が答えると記録が残らず、余分に送る側に倒れる。また、待ちの記録はどの pane の質問かを持たない（`internal/chief/staff_records.go:656-671`）ので、ワークスペースのほかの pane の質問でも送らない側に倒れる。
-   **求める箇所:** 結果は 2 か所で求める。依頼の終わりの記録を書くとき（`internal/chief/staff.go:1777-1862` の `result`）と、次の依頼を送る前の判定（`internal/chief/staff.go:926-1005` の `decide`）である。どちらも同じ関数を使い、同じ入力（PR の状態とスレッド、`origin/main` の `_context.md`、待ちの記録）から求める。`result` は終わりの記録に結果と次の手順を書き、`decide` は送る直前に状態を読み直して改めて求める。`result` は `origin/main` を fetch せず、`decide` の始めの条件の確かめ（マージの衝突など、`internal/chief/staff.go:1010-1043`）もしないので、2 つは食い違いうる。たとえば、`result` が次の手順を書いた後に、`decide` がマージの衝突で `conflict` として止まることがある。そのときは、今の手順と同じく `decide` の結果に従う。`decide` が `no_threads` と求めれば `runpr_no_merge` で止まる。
-   **読めないとき:** 「Harness model mapping」と待ちの記録を読めないときは、「読めない」で止める。`decide` では詳細を添える（4.2 節）。`result` では、今のほかの読み取りの失敗と同じく、詳細なしの `unreadable` とする（`internal/chief/staff.go:1817-1820`）。

この判定では、見ていない commit があるかは確かめない。止まった `/runpr` が見たのと同じ範囲を、Claude Code の `/runpr` が自分の `merge-gate` で判定する。見ていない commit がなければ、Claude Code の `/runpr` は今のとおりマージの質問へ進む。

### 3.5. 手順と遷移（AC-10〜AC-12・AC-16、H-06・H-07）

`internal/chief/staff_workflow.go` の宣言に、手順、結果、遷移、手順ごとの待ち受けの上限を足す。宣言を 1 か所に置く今の形（`staff_workflow.go:11-14`）を保つ。

```go
const (
	WorkflowStepNone WorkflowStep = iota
	WorkflowStepRunpr
	WorkflowStepFixpr
	// WorkflowStepRunprMergeGate sends the staff /runpr to the
	// runpr-merge-gate row after a step ended with
	// AssignmentOutcomeNoThreadsUnasked.
	WorkflowStepRunprMergeGate
)

const (
	AssignmentOutcomeUnreadable AssignmentOutcome = iota
	AssignmentOutcomeMerged
	AssignmentOutcomeClosed
	AssignmentOutcomeThreads
	AssignmentOutcomeNoThreads
	// AssignmentOutcomeNoThreadsUnasked is an open PR with no unresolved
	// thread, after an assignment sent to an agent whose harness cannot
	// launch the merge gate's worker of either role, during which staff
	// wrote no wait record.
	AssignmentOutcomeNoThreadsUnasked
)

// StepSpec gains the time an assignment of the step may take, without the
// time stopped on a question.
type StepSpec struct {
	command paneinput.CommandKind
	source  RouteSource
	row     paneinput.RouteKey
	wait    time.Duration
}
```

`paneinput.NewStaffRunpr` は、送り先の行を引数に取る形に改める。受け付けるのは `RouteRunpr` と `RouteRunprMergeGate` だけで、ほかは誤りを返す。

```go
func NewStaffRunpr(pr fixprguard.PRNumber, route RouteKey) (Command, error)
```

遷移の表に足す行と、今の行のうち関わるものを示す。

| 手順 | 結果 | 遷移 | 要件 |
|---|---|---|---|
| （run の始め） | `no_threads_unasked` | 表に載せない。3.4 節のとおり求まらない | - |
| runpr | `no_threads_unasked` | Claude Code の runpr の手順へ | AC-10 |
| runpr | `no_threads` | `runpr_no_merge` で止まる（今のとおり） | - |
| fixpr | `no_threads_unasked` | runpr の手順へ（`no_threads` と同じ） | AC-12 |
| fixpr | `no_threads` | runpr の手順へ（今のとおり `runpr` の行） | AC-12 |
| runpr_merge_gate | `merged`・`closed` | 終わる | AC-11 |
| runpr_merge_gate | `threads` | fixpr の手順へ（今の `/fixpr` の上限 3 回を当てる） | AC-11 |
| runpr_merge_gate | `no_threads`・`no_threads_unasked` | `runpr_no_merge` で止まる | AC-11 |

-   **続けて送らない:** Claude Code の runpr の手順の後は、どの結果でも Claude Code の runpr の手順に進まない（AC-11）。送り先が Claude Code なので `no_threads_unasked` は今は求まらないが、表は送り先の表の値によらずにこれを宣言する。
-   **`/fixpr` の上限:** 上限は fixpr の手順の依頼だけを数える（`internal/chief/staff_workflow.go:356-391`）。Claude Code の runpr の手順は数えない（AC-16）。
-   **待ち受けの上限:** runpr の手順は 120 分、fixpr の手順は 60 分、Claude Code の runpr の手順は 240 分を宣言に持つ。今の `awaitEnd` の手順ごとの分岐（`internal/chief/staff.go:1626-1629`）は、宣言から引く形に改める。
-   **修正のラウンドの費用:** `/fixpr` の commit はどの記録にも見られないので、fixpr の手順の後の runpr の手順（OpenCode）は、CI を待った後にたいてい F-001 で止まる。その後に Claude Code の runpr の手順が走る。1 回のワークフローで走る Claude Code の runpr の手順は、`/fixpr` の上限 3 回に最初の 1 回を足した 4 回までである。

### 3.6. 送信、待ち受け、記録、入れ直し（AC-13〜AC-15、H-06・H-07）

-   **送信の規則:** 0149 の送信の手順をそのまま当てる（AC-13）。pane を空にしてモデルと effort を確かめること、送る前の待ち受け、人の入力の確かめ、送れたかが分からない送信、送り先の pane の選び方である。起動の後に定義が変わっていないこと、worktree に変更がないことのガードも当てる。送る入力は `/clear`・`/model opus`・`/effort medium`・staff の `/runpr` で、0149 の AC-13 の範囲を超えない。
-   **送り先の pane:** 送り先の行のエージェント（Claude Code）の pane を、今の `destination`（`internal/chief/staff.go:1143-1154`）で選ぶ。staff の pane は候補に入らない。ちょうど 1 つでないときは `no_pane` で止まり、詳細を `merge_gate_pane_ambiguous` とする。`staff.md` の止まった理由の表の `no_pane` の行には、「詳細が `merge_gate_pane_ambiguous` のときは、Claude Code で `/runpr <PR>` を走らせてもよい」という人への案内を、どの `no_pane` でも同じ文として足す（AC-14）。staff の定義は詳細の値で振る舞いを選ばない（`staff.md` の規則 2）。詳細は人に示す値のままで、`chief_architecture.md` の `定義の使い方` も `示す` のままとする。
-   **時間切れ:** 240 分を超えると、今の時間切れと同じく `timeout` で止まり、staff 稼働中と終わりのない依頼の記録を残す（0149 の AC-04）。Claude Code の `/runpr` は見張られないまま続き、人が `staff-release` で解く。
-   **記録と表示:** 依頼の記録の `step` に `runpr_merge_gate`、終わりの記録の結果に `no_threads_unasked` を足す（AC-15）。staff の pane の表示は手順の名前を示すので、runpr の手順と見分けられる。`no_threads_unasked` の終わりの記録があれば、なぜ Claude Code へ送ったかは記録から説明できる。止まった OpenCode の `/runpr` 自身は git にも GitHub にも跡を残さない（AC-01）。#1433 の測定で止まった回数を数えるときは、この終わりの記録のうち、次の手順が `runpr_merge_gate` のものを数える。`fixpr` の手順の終わりの記録も `no_threads_unasked` になりうるので、それは数えない。数には、CI の失敗など、F-001 でない理由で質問をせずに止まった `/runpr` も入る（5.4 節）。一方で、同じ依頼の間に質問があった後に F-001 で止まった `/runpr`（`runpr_no_merge` で終わる）と、chief が送ったか人が打った `/runpr` は数に入らない。そのため、この数は止まった回数の上限でも下限でもない目安である。chief は起動の時に、走っている run のもの以外で 14 日より古い終わった記録を消す（`internal/chief/staff_records.go:1326-1344`）ので、数えるのはその前に行う。
-   **プロトコル番号:** `staff-next` の出力に新しい手順の名前と詳細が加わるので、chief のプロトコル番号を `main` の値 + 1 にする（CLAUDE.md の「Protocol numbers」）。
-   **入れ直しの間:** 送り先の表の行と chief の読み取りは同じ PR に入れる（8 章）。マージの後、利用者が chief のツールを入れ直すまで、chief と staff は表を読めずに何も送らない。0149 で staff の行を足したときと同じく、この間を受け入れる（要件定義書 4.4 節）。`chief_guide.md` の入れ直しの案内には、次の 2 つを書く。
    -   入れ直す前に、動いている staff のワークフローを終えるか解く。入れ直した後は、古い `staff.md` の `--protocol` では解けないからである。
    -   開いている PR のブランチで `/staff` を使う前に、`main` を取り込む。古い `staff.md` の `--protocol` は新しいツールに合わないからである。

### 3.7. 「Harness model mapping」の読み取りの共有

-   `internal/decide/harness_mapping.go` の読み取りと検査（表の文法、行の重複、パターンの検査）を、新しいパッケージ `internal/harnessmapping` に移す。判定のツールはこのパッケージを使い、振る舞いと出力は変えない。
-   staff のツールは、`origin/main` の `_context.md` を、送り先の表と同じ commit から読み、`internal/harnessmapping` に渡す。
-   表を読めないとき（文法の誤り、行の重複など）は、「読めない」でワークフローを止める。

```go
package harnessmapping

// Role is a Role cell of the table.
type Role string

const (
	RoleHigh            Role = "high"
	RoleStandard        Role = "standard"
	RoleLow             Role = "low"
	RoleCrossCheck      Role = "cross-check"
	RoleCrossCheckLight Role = "cross-check-light"
)

// Launch is a Launch cell of the table.
type Launch string

const (
	LaunchAgent Launch = "agent"
	LaunchSwarm Launch = "swarm"
	LaunchNone  Launch = "none"
)

// Row is one validated row. Harness is the harness name without its code
// span, compared as bytes; Pattern is "-" for no pattern.
type Row struct {
	Harness string
	Role    Role
	Launch  Launch
	Model   string
	Pattern string
}

// Table is a validated "Harness model mapping" table.
type Table struct{ /* unexported */ }

// Parse validates the whole table in the bytes of _context.md, as the
// decision tool does today, and fails with ErrMapping otherwise.
func Parse(contextDoc []byte) (Table, error)

// Rows returns the rows in table order.
func (t Table) Rows() []Row

// Find returns the row of harness and role, and false when the table has
// none.
func (t Table) Find(harness string, role Role) (Row, bool)

// ErrMapping reports a table that cannot be read.
var ErrMapping = errors.New("the Harness model mapping table cannot be read")
```

判定のツールの側には次を残す。

-   パターンの集め方（`highAgentPatterns` と、`review_records.go:1891-1910`・`high_review.go:198` の役割ごとの集め方）。`Rows` を使う。
-   `harness_mapping.go` にあり、ほかの表の読み取りも使う補助（`isHeadingLine`・`isPipeLine` など、`model_families.go` と `review_records.go` が使う）。判定のツールの別のファイルに移す。
-   誤りの形。判定のツールは表の読み取りの誤りを今の `errContextDoc` で包み、標準エラーの出力を変えない。`errMsg`（`internal/decide/high_review.go:99-106`）は前置きを 1 つしか除かないので、包むときに `ErrMapping` の前置きを除き、`errContextDoc` の後に今と同じ文が続くようにする。

`Find` の `harness` は表の書き方のままの文字列で、`paneinput.AgentKind` から文字列への対応は staff のツールが型で持つ（3.4 節）。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. `/runpr`

| 場面 | 扱い |
|---|---|
| 起動の確かめで起動できない文脈 | 記録・push・質問なしで止まる。3.2 節の報告 |
| Entry 5 のステップ 3 で起動できないと分かった | 同上（3.1.1 節） |
| 「Harness model mapping」を読めない（表が見つからないなど） | どのハーネスでも、起動の確かめで記録・push・質問なしで止まる。報告は 3.2 節の項目 1 と項目 3 の代わりに、表を読めないことと、表を直してから `/runpr <PR>` を走らせ直すことを書く |
| `merge-gate` が失敗した、head が違う | 今のとおり起動の確かめを通らず、エスカレーションへ進む（AC-03） |

表を読めないときは、起動の確かめで止めなくても、Entry 5 のステップ 3 で起動の手順のステップ 2 の表が役割の行を見つけられず、どのハーネスでも記録せずに止まる。そのため、表を読めない作業ツリーでは Claude Code の `/runpr` も進めない。AC-05 の起動できる文脈は、表を読める作業ツリーを前提とする。基準をとる前に止めれば `review-begin` を呼ばずに済み、報告で表を直すよう示せる。「役割の行がない」（起動できない文脈）とは、表を読めたうえで行がないことであり、表を読めないこととは分ける。

### 4.2. staff の止まる理由

止まる理由の種類は増やさず、詳細の値を足す。

| 場面 | 理由 | 詳細 |
|---|---|---|
| 「Harness model mapping」を読めない | `unreadable` | `harness_mapping_unreadable` |
| 依頼の記録の `agent` が対応にない、待ちの記録を読めない | `unreadable` | `records_unreadable`（今の値） |
| Claude Code の pane がちょうど 1 つでない | `no_pane` | `merge_gate_pane_ambiguous` |
| Claude Code の runpr の手順の待ち受けが 240 分を超えた | `timeout` | 今の値 |
| Claude Code の runpr の手順の後に、PR が開いていてスレッドがない | `runpr_no_merge` | 今の値 |

詳細は固定の英語の値で、外から来た文は写さない。`result` で読めないときは詳細を添えない（3.4 節）。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。変えるのは開発のコマンドと staff のツールだけで、製品のコード（拡張機能、記事の生成のモジュール、CLI）は変えない（要件定義書 4.2 節）。

### 5.2. 脅威モデル

実線の矢印 A → B は「A の値が B の判定に入る」を表す。点線の矢印は「入らない」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    BR[("レビューされるブランチ")]
    MAIN[("origin/main の _context.md")]
    REC[("staff の記録")]
    WREP["ワーカーの報告の文"]
    STAFF["staff の判定"]
    RUNPR["runpr.md の起動の確かめ"]

    MAIN --> STAFF
    REC --> STAFF
    BR --> RUNPR
    WREP -.->|"読まない"| STAFF
    BR -.->|"読まない"| STAFF

    class BR,MAIN,REC data
    class WREP problem
    class STAFF,RUNPR enhanced

    subgraph Legend["Legend"]
        L1[("データ")]
        L3["足す判定"]
        L4["信頼しない入力"]
    end
    class L1 data
    class L3 enhanced
    class L4 problem
```

| 脅威 | 守り |
|---|---|
| レビューされるブランチが「Harness model mapping」を書き換えて、staff の判定を変える | staff は表を `origin/main` から読み、作業ツリーの版を使わない（要件定義書 4.2 節） |
| レビューされるブランチが表を書き換えて、`/runpr` に起動できる文脈と読ませる | 起動できない文脈で「起動できる」と読んでも、Entry 5 のステップ 3 で起動できずに止まる（3.1.1 節）。記録の行で見たことにはならない |
| ワーカー（OpenCode）が報告の文で staff を誘導する | staff は報告の文を読まない（ADR-0058 の決定 4） |
| ワーカーが待ちの記録や依頼の記録を消すか偽って、送り先や送るかどうかを変える | 記録は同じ利用者のプロセスが書ける。0149 の残る危険と同じ範囲にとどまる（ADR-0058 の「結果」）。偽っても、送れるのは型で限った staff の `/runpr` だけで、その `/runpr` は自分で見ていない commit を判定する |
| 外から来た文が staff の出力や記録に流れる | 詳細は固定の値だけにする（4.2 節） |

### 5.3. 守ること

-   `review-begin`・`review-check`・`review-push` は変えない。起動の確かめで止まる `/runpr` は、それらを呼ぶ前に止まる（要件定義書 4.2 節）。
-   staff が送る入力の範囲と、送る前の確かめと定義のガードは変えない（AC-13）。
-   staff のツールが新しく行うネットワークの操作も、新しく起動する命令もない。読むのは、今も読んでいる `origin/main` の `_context.md` と、staff 自身の記録だけである。`CLAUDE.md` の `/staff` の承認の項は変えない。

### 5.4. 残る危険

-   **判定の失敗と head の違い:** 起動できない文脈でも、`merge-gate` の判定が失敗したときと head が違うときは、マージの前のクロスチェックを経ずにマージの質問へ進む（要件定義書 4.3 節）。
-   **Antigravity の軽い側の利用上限:** 起動できる文脈での `not run unavailable` として記録して進み、範囲が残る（1.2 節の H-01、#1439）。
-   **staff の送り漏れ:** 同じ runpr の手順の依頼の間に、F-001 で止まる前に別の質問（ほかの pane の質問を含む）があったときは送らず、`runpr_no_merge` で止まる。人が Claude Code で `/runpr <PR>` を走らせる。
-   **staff の余分な送信:** 質問をせずにマージしないまま終わった `/runpr`（CI の失敗など）の後も送る。staff が pane を読む間隔より早く人がマージの質問に答えたときも送る。OpenCode のセッションが質問を番号つきの選択肢の平文で尋ねて手番を終えたとき（`.claude/commands/_lib/harness.md` の「OpenCode Fallback Rules」の 1）も送り、OpenCode の pane の質問が答えられないまま Claude Code の `/runpr` が同じ PR で走る。OpenCode はふつう自分の質問の画面で尋ね、そのとき pane は止まった状態になるので、この場合はまれと見て受け入れる。Claude Code の `/runpr` も同じ理由で止まり、続けては送らない（AC-11）。
-   **chief の自動送信の見送り:** staff の Claude Code の `/runpr` がマージし、HEAD が detached のときは、chief は自動送信しない（3.2 節）。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. `/runpr` のステップ 3 の「Merge gate」

矢印 A → B は「A の次に B を行う」を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    C1{"1. 条件"}
    ESC["エスカレーションと<br>マージの質問"]
    LC{"起動の確かめ"}
    STOP["止まる"]
    B2["2. review-begin"]
    E3{"3. Entry 5 の起動"}
    REV["レビュー、直し、記録"]
    P4["4. review-push"]
    BACK["5. Back"]

    C1 -->|"成り立たない"| ESC
    C1 -->|"REVIEW か WHOLE"| LC
    LC -->|"起動できない"| STOP
    LC -->|"起動できる"| B2
    B2 --> E3
    E3 -->|"起動できない"| STOP
    E3 -->|"起動できる"| REV
    REV --> P4
    P4 --> BACK

    class C1,ESC,B2,REV,P4,BACK process
    class LC,STOP,E3 enhanced

    subgraph Legend["Legend"]
        L1["今ある段（変えない）"]
        L2["足すか変える段"]
    end
    class L1 process
    class L2 enhanced
```

### 6.2. staff の結果の読み取り

矢印 A → B は「A の次に B を調べる」を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    PR{"PR の状態"}
    END["merged・closed"]
    TH{"未解決のスレッド"}
    THR["threads"]
    CAP{"最後の依頼の送り先"}
    WAIT{"その依頼の待ちの記録"}
    NT["no_threads"]
    UN["no_threads_unasked"]
    UR["unreadable で止まる"]

    PR -->|"merged・closed"| END
    PR -->|"open"| TH
    TH -->|"あり"| THR
    TH -->|"なし"| CAP
    CAP -->|"両方の役割を起動できる"| NT
    CAP -->|"どちらかを起動できない"| WAIT
    CAP -->|"表を読めない、対応にない"| UR
    WAIT -->|"ある"| NT
    WAIT -->|"ない"| UN
    WAIT -->|"読めない"| UR

    class PR,END,TH,THR,NT process
    class CAP,WAIT,UN,UR enhanced

    subgraph Legend["Legend"]
        L1["今ある段（変えない）"]
        L2["足す段"]
    end
    class L1 process
    class L2 enhanced
```

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **遷移の表（`internal/chief/staff_workflow_test.go`）:** 3.5 節の表のすべての行を確かめる。runpr と `no_threads_unasked` から Claude Code の runpr の手順へ進むこと、Claude Code の runpr の手順の後のすべての結果の遷移、fixpr の後は `no_threads_unasked` でも `runpr` の行の runpr の手順であること、Claude Code の runpr の手順を `/fixpr` の上限に数えないこと、手順ごとの待ち受けの上限である（AC-10〜AC-12・AC-16）。
-   **`no_threads_unasked` の判定（`internal/chief/staff_test.go` など）:** 次を確かめる。
    -   送り先が `claude_code` のときは `no_threads` になる。
    -   `opencode` のときは、その依頼の `assignment_end` の待ちの記録がなければ `no_threads_unasked`、あれば `no_threads` になる。別の依頼の待ちの記録や、送る前の段の待ちの記録は数えない。
    -   表を読めないとき、対応にない `agent` のとき、待ちの記録を読めないときは、どれも `unreadable` で止まる。
    -   `result` と `decide` が同じ入力から同じ結果を求める。
-   **送り先の表（`internal/chief/routing_test.go`）:** 14 行の表を読めること、`runpr-merge-gate` の行が欠けるか 2 回現れる表を読めないこと（AC-09）。
-   **`internal/harnessmapping`:** 判定のツールの今の表のテストを移す。判定のツールの今のテストは、そのまま通ること。
-   **`paneinput`:** `NewStaffRunpr` が `RouteRunpr` と `RouteRunprMergeGate` だけを受け付けること。
-   **記録（`internal/chief/staff_records_test.go`）:** 新しい手順と結果の名前を書いて読み戻せること（AC-15）。

### 7.2. 結合テスト

-   **staff の模擬（`internal/chief/staff_next_test.go` の今の模擬）:** 次を確かめる（AC-10・AC-13・AC-14）。
    -   OpenCode の pane の runpr の手順が質問なしで終わり、PR が開いてスレッドがないとき、`result` が終わりの記録に `no_threads_unasked` と次の手順を書く。続く `decide` が Claude Code の pane へ `/clear`・`/model opus`・`/effort medium`・staff の `/runpr` を送る。
    -   同じ流れで、依頼の間に質問で止まって待ちの記録を書いたときは、`runpr_no_merge` で止まる。
    -   Claude Code の pane がないときは `no_pane`（`merge_gate_pane_ambiguous`）で止まる。

### 7.3. 文書のガードのテスト

-   `internal/chief` の送り先の表を読むテストは、`_context.md` の実物の表を読む。行を足すと、14 行を読めることをそのテストが確かめる。
-   `runpr.md` の NEXT の行の例を読むテスト（`internal/chief/runpr_next_doc_test.go`）は、止まった報告に NEXT の行を足さないので変わらない。
-   `staff.md`・`chief.md` の `--protocol` の値と `chief_guide.md` の 2 章の表は、`cmd/chief/docs_test.go`（`TestDocumentedProtocolMatches` と `chief_guide.md` のプロトコル番号の確かめ）が `chief.Protocol` と比べる。テストは変えず、文書の値を合わせる。
-   `staff.md` の止まった理由の表を読むテスト（`internal/chief/staff_doc_test.go` の `TestStaffDefinitionNamesToolValues`）は表の `stop` の列だけを読み、詳細の値は読まない。`no_pane` の行の案内は文なので、PR のレビューで読んで確かめる。
-   `chief_architecture.md` の 6.4.3 節の表を読むテスト（`internal/chief/staff_doc_test.go` の `TestStaffRecordNamesDocumented`）は、`手順` の行を `step` と `command` に分けるので、`staffRecordNames` に新しい行のキーを足す（2 章の変更の表）。
-   `internal/devscripts/decide_launcher_test.go` は、`EXTRACT_PATHS` が判定のツールの依存と一致することを確かめる。
-   `runpr.md`・`_lib/cross-check-review.md` の文の変更（起動の確かめ、AC-06 の止まり方、AC-18）は、文の意味を確かめるテストを書かず、PR のレビューで読んで確かめる（`manual`）。

### 7.4. 実地の確かめ

-   OpenCode の pane で、見ていない commit がある PR に `/runpr` を走らせ、起動の確かめで止まり、commit も push もしないことを確かめる（AC-01・AC-02）。
-   staff を起動し、OpenCode の `/runpr` が止まった後に Claude Code の pane へ送られ、マージの前のクロスチェックが走ることを確かめる（AC-07・AC-10）。

### 7.5. セキュリティのテスト

-   staff が「Harness model mapping」を `origin/main` の commit から読み、作業ツリーの `_context.md` を変えても判定が変わらないことを確かめる。
-   staff の出力と記録の詳細が、4.2 節の固定の値だけであることを確かめる。

## 8. 実装の優先順位 (Implementation Priorities)

2 つの PR に分ける。PR-1 のマージから PR-2 のマージまでの間は、`/runpr` が止まると staff は今の規則で `runpr_no_merge` で止まる。人が Claude Code で `/runpr` を走らせれば続けられる（要件定義書 4.4 節）。

1.  **PR-1: `/runpr` の止まる段（F-001・F-002、AC-17 のうち `/runpr` とクロスチェックとハーネスの文書、AC-18）**
    1.  `runpr.md` の起動の確かめの項目と報告の形、「Back」と種類 17 の添え書き。
    2.  `_lib/cross-check-review.md` の Entry 5 のステップ 3、起動の手順のステップ 2 の表、「Record lines」。
    3.  `_lib/harness.md`・`_lib/harness-antigravity.md`。
    4.  `review_system.md`・`CLAUDE.md` の「Claude Commands」・ADR-0013・ADR-0042・ADR-0050・ADR-0055（4 つの ADR のマージの前のクロスチェックの「食い違い」の項を除くことを含む）・用語集のうち `/runpr` の部分。
2.  **PR-2: staff の Claude Code の runpr の手順（F-003、AC-17 のうち staff と送り先の表の文書）**
    1.  `internal/harnessmapping` への移動、判定のツールの切り替え、`decide-launcher.sh` の `EXTRACT_PATHS` と依存の一覧のテスト、`package_reference.md`、`CLAUDE.md` の「Declare, don't infer」。移動と `EXTRACT_PATHS` は同じ commit に入れる。
    2.  送り先の表の行と、chief の読み取り、`paneinput` のキー、「Harness model mapping」の前文。
    3.  staff の手順・結果・遷移・待ち受けの上限、`no_threads_unasked` の判定、止まる理由の詳細。
    4.  chief のプロトコル番号を `main` の値 + 1 にし、`staff.md`・`chief.md` の `--protocol` と `chief_guide.md` の 2 章の表を合わせる（`chief_architecture.md` の 4.7 節）。
    5.  `chief_architecture.md`・`chief_guide.md`（入れ直しの案内を含む）・`staff.md`・ADR-0058 の決定 3 のワークフローの手順を述べる記述と決定 10 の「食い違い」の項・用語集の staff の部分。

送り先の表の行と chief の読み取りは、どちらかだけが `main` に入ると表を読めなくなるので、同じ PR-2 に入れる（H-04）。

## 9. 将来の拡張性 (Future Extensibility)

-   **Antigravity の軽い側の利用上限:** #1439 で扱う。利用上限のときも止める形にするなら、3.1 節の起動の確かめに条件を足すことになる。
-   **送り先の表の `runpr` の行を Claude Code に変えるとき:** 3.4 節の条件 2 が成り立たなくなり、Claude Code の runpr の手順には進まない。表を変えるだけで済み、ツールを変える必要はない。
-   **staff が質問の中身で見分けたくなったとき:** 今は質問があったかだけを見る。送り漏れ（5.4 節）が問題になったら、待ちの記録にマージの質問かどうかを足す（chief の画面の読み取りは、それを読める）。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 扱い |
|---|---|
| H-01 | 確かめた。突き合わせた 0〜8 秒の `unavailable` の記録は、Antigravity の軽い側が書いた（#1352 の記録は Claude の利用上限による。#1353 の記録を書いたセッションは特定していない）。#1439 を起こした（1.2 節） |
| H-02 | `runpr.md` の「Merge gate」の条件の直後に起動の確かめを置き、ハーネスの判定、役割の行、アダプタの起動の条件だけから決める。基準の後に分かったときも同じ止まり方にする（3.1 節） |
| H-03 | 判定のツールを呼ばず、依頼の送り先と待ちの記録から決める。要件定義書の AC-10 を改めた。新しいネットワークの操作はない。chief のプロトコル番号を上げる（3.4 節・3.6 節） |
| H-04 | 行の名前は `runpr-merge-gate`。行と chief の読み取りを同じ PR に入れ、マージの後の入れ直しを案内する（3.3 節・3.6 節） |
| H-05 | 止まった報告には NEXT の行を書かない。chief を変えない。detached のときの自動送信は見送られる（3.2 節） |
| H-06 | 手順 `runpr_merge_gate` と結果 `no_threads_unasked` を足し、送れる pane がないときは `no_pane` に詳細 `merge_gate_pane_ambiguous` を添える（3.5 節・3.6 節・4.2 節） |
| H-07 | Claude Code の runpr の手順だけ上限を 240 分にし、手順ごとの上限を宣言に持つ（3.5 節・3.6 節） |

## 付録 A. 受け入れ基準との対応

| AC | 設計 |
|---|---|
| AC-01 | 3.1 節 |
| AC-02 | 3.2 節 |
| AC-03 | 3.1 節（入る条件）、4.1 節 |
| AC-04 | 3.1 節（staff の `/runpr`） |
| AC-05 | 3.1 節（起動できる文脈） |
| AC-06 | 3.1.1 節 |
| AC-07 | 3.1.1 節（記録を残さない）、2.3 節 |
| AC-08 | 3.1.2 節 |
| AC-09 | 3.3 節 |
| AC-10 | 3.4 節、3.5 節 |
| AC-11 | 3.5 節 |
| AC-12 | 3.5 節 |
| AC-13 | 3.6 節 |
| AC-14 | 3.6 節、4.2 節 |
| AC-15 | 3.6 節 |
| AC-16 | 3.5 節 |
| AC-17 | 2.2 節、8 章 |
| AC-18 | 3.2 節 |

## 変更履歴

- 2026-12-17 承認（isseis、#1441）
