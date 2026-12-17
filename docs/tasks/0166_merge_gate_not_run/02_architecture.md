# アーキテクチャ設計書：マージの前のクロスチェックを起動できない文脈の /runpr を止め、Claude Code で走らせる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-17 |
| Review date | - |
| Reviewer | - |
| Comments | - |

対応する要件定義書: [01_requirements.md](01_requirements.md)。設計への申し送り: [design_handoff.md](design_handoff.md)。

## 1. 設計の全体像 (Design Overview)

### 1.1. 設計原則

-   **止める判定は表から引く:** `/runpr` が起動できない文脈かどうかは、ハーネスの判定（`.claude/commands/_lib/harness.md` の「Deterministic Harness Detection」）と、`_context.md` の「Harness model mapping」の PR の種類の役割の行から決める。ハーネスの名前や会話の文からは推しはからない（要件定義書 4.3 節）。
-   **止まるときは何も残さない:** 止まる `/runpr` は、記録の commit、push、マージの質問、GitHub への書き込みのどれも行わない（AC-01・AC-06）。次の Claude Code の `/runpr` は、止まる前と同じ範囲を見る（AC-07）。
-   **staff は状態から決め、取りこぼさない側に倒す:** staff のツールは、ワーカーの報告の文を読まない（[ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 4）。Claude Code の runpr の手順に進むかは、判定のツールを最も保守的な引数で呼んで決める。`/runpr` が止まったのに staff が送らない、ということは起こさない（3.4 節）。
-   **送り先の値は送り先の表の 1 か所に置く:** Claude Code の runpr の手順の送り先は、送り先の表の新しい行が持つ。`runpr.md`・staff のツール・chief のツールは値を書き写さない（要件定義書 4.5 節）。
-   **今ある仕組みを使い、作り直さない:** 見ていない commit の判定は判定のツールの `merge-gate` のモードを、送信は 0149 の送信の手順をそのまま使う。新しく作るのは、止まる段の判定、staff の新しい手順と結果、送り先の表の行だけである。

### 1.2. 設計の際に決めたこと（2026-12-17）

-   **H-01 の確かめの結果: 0〜8 秒の `unavailable` は Antigravity の軽い側が書いた:** 手元に残る Antigravity の記録（`~/.gemini/antigravity-cli/brain/<会話>/.system_generated/logs/transcript.jsonl`）を、記録の commit と突き合わせた。
    -   #1351 の PR を開く前の記録（`unavailable; 0s`、commit `070b89731`）は、Antigravity の `/runplan 0149` のセッションが書いた。
    -   #1352 のマージの前のクロスチェックの記録（`unavailable; 2s`、commit `47b507f177` と `b05c5fb5bf`）は、Antigravity の `/runpr 1352` のセッションが書いた。そのセッションでは、軽い側の `swarm`（`claude-opus-5-5-high`）のワーカーの起動が 2 回とも `RESOURCE_EXHAUSTED (code 429): Third-party quota reached`（リセットまで約 81 時間）で失敗していた。
    -   `unavailable; 8s` の記録も、Antigravity の `/runpr 1352` と `/runplan 0141` のセッションの記録に現れた。
    -   OpenCode の記録（`~/.local/share/opencode/opencode.db`）には、該当する時刻のセッションも、記録の行を書いた操作もなかった。Claude Code の transcript にもなかった。
    -   結論: 理由の記録は正しく、要件定義書 1 節の背景が推した「OpenCode の誤った記録」ではなかった。Claude Code の記録でもない。Antigravity の軽い側は起動できる文脈なので、F-002 のとおり記録して進み、この範囲は本タスクでは塞がらない。別の issue [#1439](https://github.com/isseis/yt2column/issues/1439) で扱う（人の承認を得て起こした）。
    -   ADR: なし。確かめの結果であり、決定を変えないためである。
-   **`/runpr` の止まる段は、`runpr.md` の「Merge gate」の条件の直後、基準をとる前に置く（H-02）:** 判定のツールには置かない。
    -   理由: 判定のツールは、どのハーネスで走っているかを知らない。ハーネスの判定は、セッションが自分の組み込みのツールから行うものである（`_lib/harness.md`）。条件の直後に置くと、「見ていない commit がある」と分かった場面でだけ止まるので、AC-03 の振る舞いが変わらない。
    -   ADR: なし。[ADR-0050](../../dev/adr/0050-fable-partial-review.md) の決定 10 を手順の上に置く方法であり、ほかのタスクを縛らないためである。
-   **staff は、`merge-gate` のモードを最も保守的な引数で呼ぶ（H-03）:** `LAST_REVIEWED` は `none`、PLAN は空、SIDE は `heavy` とする。送り先が起動できない文脈のエージェントかは、重い側と軽い側のどちらかの役割のワーカーを起動できないかで決める。承認済みの要件定義書の AC-10 を改める決定の変更であり、要件定義書を `draft` に戻した（要件定義書 1 節の「設計の際の決定変更（2026-12-17）」）。
    -   理由: これらの引数では、見ていないとされる commit が `runpr.md` の判定の上位集合になる（3.4 節）。`runpr.md` と同じ元から求めると、手動の PR レビューの状態（GitHub）、計画書の PR、PR の種類を Go で読み直すことになる。`/staff` が承認する GitHub の読み取りも広がり、`runpr.md` の文と実装が二重になる。
    -   採らなかった案: `runpr.md` と同じ元から引数を求める案。
    -   ADR: [ADR-0058](../../dev/adr/0058-staff-workflow.md) の決定 10 を更新した。
-   **止まった `/runpr` の報告には NEXT の行を書かない（H-05）:** Claude Code で `/runpr <PR>` を走らせることは、`NEXT` で始まらない行に書く。
    -   理由: chief の自動送信の照合（`internal/chief/autosend.go:500-541`）は、NEXT の行がない pane を照合に通し、`NEXT: なし` の pane では自動送信を止める。NEXT の行を書かなければ、chief を変えずに済む。今の `runpr.md` も、NEXT の行は手順 5 の報告にしか書かない（`.claude/commands/runpr.md:2052-2059`）。
    -   採らなかった案: `NEXT: なし` を書き、chief の照合の規則を変える案。chief の読み取りとテストが増える。
    -   ADR: なし。報告の形はこのタスクの中で閉じるためである。
-   **Claude Code の runpr の手順の待ち受けの上限は 240 分とし、runpr の手順の 120 分は変えない（H-07）:**
    -   理由: Claude Code の runpr の手順では、マージの前のクロスチェックのワーカー（上限 30 分）、直しのビルドの確かめ（上限 30 分）、記録の commit（上限 30 分）、新しい head の CI の待機（上限 60 分）が、今の runpr の手順に加わる。人の答えを待つ間は上限に数えない（[0149 要件定義書](../0149_staff_workflow/01_requirements.md) の AC-25a）。runpr の手順の上限を上げると、OpenCode の `/runpr` が詰まったときに気づくのが遅れる。
    -   ADR: なし。定数の値だからである。
-   **送り先の表の行と手順の名前（H-04・H-06）:** 送り先の表の行は `runpr-merge-gate`、staff の手順の名前は `runpr_merge_gate`、新しい結果の名前は `unseen` とする。
    -   理由: 行の名前にエージェントの名前を入れない。送り先の表は、行を書き換えるだけで別のエージェントへ移せる形だからである（`.claude/commands/_context.md` の「Command routing」）。
    -   ADR: なし。名前はこのタスクの中で閉じるためである。
-   **「Harness model mapping」の読み取りを、判定のツールと staff のツールで共有するパッケージに移す:** 今の読み取り（`internal/decide/harness_mapping.go:64` の `parseHarnessMapping`）は、判定のツールの中にあり、外から呼べない。
    -   理由: staff のツールが同じ表を読むので、読み取りの規則を 2 か所に持たない（DRY）。表の文法は `_context.md` が定め、それは変えない。
    -   ADR: なし。コードの置き場所であり、振る舞いも表の文法も変えないためである。

### 1.3. なぜ今の仕組みでは足りないか

-   **`/runpr`:** 今の `runpr.md` は、マージの前のクロスチェックの基準をとり（`fixprguard review-begin`）、「Entry 5: merge gate」のステップ 3 で起動できないと分かったら `not run agent-cannot-call` を記録して push し、マージの質問へ進む（`.claude/commands/runpr.md:895-932`、`.claude/commands/_lib/cross-check-review.md:789-791`）。この記録は範囲を見たものに数えないので、修正のラウンドの範囲はどのレビューも見ないまま残る。止まる段がないので、F-001 は今の手順を少し変えるだけでは満たせない。
-   **staff:** 今の runpr のワークフローは、runpr の手順の後に PR が開いていてスレッドがなければ、`runpr_no_merge` で止まる（`internal/chief/staff_workflow.go:325`）。止まった理由を状態から見分ける手段がないので、F-003 には新しい結果と手順が要る。
-   **送り先の表:** 今の 13 行には、Claude Code へ staff の `/runpr` を送る行がない（`.claude/commands/_context.md:184-198`）。`runpr` の行を Claude Code に変える案は、要件定義で退けた。

### 1.4. 概念モデル

矢印 A → B は「A の結果で B に進む」を表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    MAP[("Harness model mapping")]
    COND["Merge gate の条件<br>(merge-gate が REVIEW か WHOLE)"]
    LAUNCH{"起動の確かめ"}
    STOP["止まる<br>(記録・push・質問なし)"]
    GATE["マージの前のクロスチェック"]
    STAFF["staff の結果の読み取り"]
    CCRUNPR["Claude Code の runpr の手順"]

    COND --> LAUNCH
    MAP --> LAUNCH
    LAUNCH -->|"起動できない"| STOP
    LAUNCH -->|"起動できる"| GATE
    STOP --> STAFF
    STAFF -->|"unseen"| CCRUNPR
    CCRUNPR --> GATE

    class MAP data
    class COND,GATE process
    class LAUNCH,STOP,STAFF,CCRUNPR enhanced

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
-   **`unseen`:** staff のツールが runpr の手順の後に読む新しい結果。PR が開いていてスレッドがなく、送り先が起動できない文脈のエージェントで、最も保守的な引数の `merge-gate` が見ていない commit を挙げた（3.4 節）。
-   **Claude Code の runpr の手順:** `unseen` の後に、送り先の表の `runpr-merge-gate` の行の pane へ staff の `/runpr` を送る手順（3.3 節）。

## 2. システム構成 (System Structure)

### 2.1. 全体構成

矢印 A → B は「A が B を呼ぶか読む」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CTX[("origin/main の _context.md")]
    RUNPR["runpr.md<br>(Merge gate)"]
    CCR["_lib/cross-check-review.md<br>(Entry 5)"]
    STAFFT["internal/chief<br>(staff のツール)"]
    HMAP["internal/harnessmapping"]
    DECIDE["判定のツール<br>(origin/main の launcher)"]
    DEC["internal/decide"]

    RUNPR -->|"起動の確かめ"| CTX
    RUNPR --> CCR
    RUNPR --> DECIDE
    STAFFT -->|"送り先の表と<br>Harness model mapping"| CTX
    STAFFT --> HMAP
    STAFFT -->|"merge-gate"| DECIDE
    DECIDE --> DEC
    DEC --> HMAP

    class CTX data
    class DECIDE process
    class RUNPR,CCR,STAFFT,DEC enhanced
    class HMAP newpkg

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["今ある仕組み（変えない）"]
        L3["変える仕組み"]
        L4["新しいパッケージ"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

### 2.2. コンポーネント配置

| ファイル | 変更 | 責務 | 要件 |
|---|---|---|---|
| `.claude/commands/runpr.md` | 変更 | 「Merge gate」に起動の確かめの段を足し、止まるときの報告の形を決める。「Back」の記録して進む文と、種類 17 の添え書きを改める | F-001・F-002・AC-18 |
| `.claude/commands/_lib/cross-check-review.md` | 変更 | Entry 5 のステップ 3 で起動できないと分かったときは、記録せずに呼び出し元へ返す。起動の手順のステップ 2 の表と「Record lines」の `agent-cannot-call` の説明を改める | AC-06・AC-17 |
| `.claude/commands/_lib/harness.md` | 変更 | 「OpenCode Fallback Rules」の 8 で、マージの前のクロスチェックは記録せずに止まることを書く | AC-17 |
| `.claude/commands/_lib/harness-antigravity.md` | 変更 | 重い側の merge gate の扱いを、記録せずに止まる形に改める | AC-17 |
| `.claude/commands/_context.md` | 変更 | 送り先の表に `runpr-merge-gate` の行を足し、注記の行の数を 14 にする | AC-09・AC-17 |
| `internal/harnessmapping`（新規） | 新規 | 「Harness model mapping」の読み取りと検査。`internal/decide/harness_mapping.go` から移す | AC-10 |
| `internal/decide/harness_mapping.go` | 変更 | 移した読み取りを使う。判定の振る舞いは変えない | - |
| `internal/chief/paneinput/paneinput.go` | 変更 | 送り先の行のキー `RouteRunprMergeGate` を足し、staff の `/runpr` を送り先の行つきで作れるようにする | AC-09・AC-13 |
| `internal/chief/routing.go` | 変更 | `runpr-merge-gate` の行を読む。chief 自身はこの行へ送らない | AC-09 |
| `internal/chief/staff_workflow.go` | 変更 | 手順 `runpr_merge_gate`、結果 `unseen`、遷移を足す | AC-10・AC-11・AC-12・AC-16 |
| `internal/chief/staff_gate.go`（新規） | 新規 | runpr の手順の後に `unseen` かを決める（送り先の起動の確かめと `merge-gate` の呼び出し） | AC-10 |
| `internal/chief/staff.go` | 変更 | 結果の読み取りで `unseen` を求める。新しい手順の待ち受けの上限（240 分）。送れる pane がないときの詳細 | AC-10・AC-14・H-07 |
| `internal/chief/staff_records.go` | 変更 | 新しい手順と結果の名前を記録と読み取りに足す | AC-15 |
| `internal/chief/records.go` | 変更 | chief のプロトコル番号を `main` の値 + 1 にする | 4.4 |
| `.claude/commands/staff.md`・`.claude/commands/chief.md` | 変更 | `--protocol` の値、止まった理由の表（`no_pane` の新しい詳細、`unreadable` の新しい詳細） | AC-14・AC-17 |
| `docs/dev/chief_architecture.md` | 変更 | staff のワークフローの手順・結果・止まる理由・読む入力 | AC-17 |
| `docs/dev/guides/chief_guide.md` | 変更 | staff の章、送り先の表の行の数、入れ直しの案内 | AC-17 |
| `docs/dev/guides/review_system.md` | 変更 | 起動できない文脈でのマージの前のクロスチェックの扱い | AC-17 |
| `CLAUDE.md` | 変更 | 「Claude Commands」の、起動できないハーネスで `not run` を記録するという記述 | AC-17 |
| ADR-0013・ADR-0042・ADR-0050・ADR-0055 | 変更 | 要件定義書 AC-17 が挙げる記述 | AC-17 |
| `docs/translation_glossary.md` | 変更 | 「起動できない文脈」「Claude Code の runpr の手順」を足し、「runpr のワークフロー」を改める | AC-17 |

### 2.3. データの流れ

staff のワークフローで、OpenCode の `/runpr` が止まり、Claude Code の `/runpr` がマージの前のクロスチェックを走らせるまでの流れを示す。

```mermaid
sequenceDiagram
    participant S as staff のツール
    participant O as OpenCode の pane
    participant G as GitHub と git
    participant D as 判定のツール
    participant C as Claude Code の pane

    S->>O: /runpr <PR> --staff (runpr の行)
    O->>D: merge-gate (runpr.md の引数)
    D-->>O: REVIEW
    O->>O: 起動の確かめ (OpenCode は起動できない)
    O-->>O: 止まる (記録・push・質問なし、NEXT の行なし)
    S->>G: PR の状態とスレッドを読む
    G-->>S: 開いている、スレッドなし
    S->>S: 依頼の記録の agent を Harness model mapping で引く
    S->>D: merge-gate none HEAD '' heavy
    D-->>S: REVIEW
    S->>C: /clear, /model opus, /effort medium, /runpr <PR> --staff
    C->>D: merge-gate (runpr.md の引数)
    D-->>C: REVIEW (止まる前と同じ)
    C->>C: マージの前のクロスチェック、記録、push
    C->>C: マージの質問
```

## 3. コンポーネント設計 (Component Design)

### 3.1. `/runpr` の起動の確かめ（F-001、AC-01〜AC-06、H-02）

`runpr.md` のステップ 3 の「Merge gate」に、今の項目 1（条件）と項目 2（基準）の間に「起動の確かめ」の項目を足す。

-   **入る条件:** 項目 1 の条件がすべて成り立ち、`merge-gate` が `REVIEW` か `WHOLE` を出したとき。条件のどれかが成り立たないとき（`SKIP`、判定の失敗、head の違いなど）は、今のとおりこの項目を通らずにエスカレーションへ進む（AC-03）。
-   **決め方:** 次の 2 つだけから決める。文の解釈を減らすため、`runpr.md` は表を引く手順を短い固定の形で書く。
    1.  ハーネス: `_lib/harness.md` の「Deterministic Harness Detection」の結果（`Antigravity`・`Claude Code`・`OpenCode`）。
    2.  役割の行: 手順 2 の COMMAND から「The PR kind」で求めた役割（`cross-check` か `cross-check-light`）について、`_context.md` の「Harness model mapping」のそのハーネスの行。
-   **起動できない文脈:** 次のどれかに当たるとき。`_lib/cross-check-review.md` の起動の手順のステップ 2 の表の 2 行と同じ区分である。
    -   その役割の行がない（今は OpenCode の両方の役割）。
    -   行の `Launch` が `none`（今は Antigravity の重い側）。
    -   アダプタが、この文脈ではワーカーを起動できないと定める（入れ子の `invoke_subagent` など、`harness-antigravity.md` の `pinned-worker` の規則）。
-   **止まるときにすること:** 記録の commit、push、`fixprguard review-begin` の呼び出し、マージの質問、PR の説明・スレッド・コメントへの書き込みを、どれも行わない（AC-01）。報告を出して `/runpr` を終える（3.2 節）。
-   **staff の `/runpr`:** `--staff` の `/runpr` も同じ項目を通る（AC-04）。0149 の AC-22（staff mode の差分は staff の `/runpr` の振る舞いに限る）は、F-001 には及ばない（要件定義書 5 節）。
-   **起動できる文脈:** Claude Code の `/runpr`、軽い側の PR を `swarm` が使える Antigravity で走らせた `/runpr` は、この項目を通って今のとおり項目 2 へ進む（AC-05）。Antigravity の軽い側が枠切れで起動に失敗したときは、起動できる文脈での `not run unavailable` として今のとおり記録して進む（AC-08、1.2 節の H-01）。

#### 3.1.1. 基準の後に起動できないと分かったとき（AC-06）

起動の確かめを誤って「起動できる」と読んだときは、項目 2 で基準をとり、項目 3 で「Entry 5: merge gate」に入る。Entry 5 のステップ 3 で起動できないと分かったときの扱いを、次のとおり変える。

-   **今:** STATUS を `not run agent-cannot-call` にしてステップ 5 へ進み、記録の commit を作る（`.claude/commands/_lib/cross-check-review.md:789-791`）。`runpr.md` は push してマージの質問へ進む。
-   **変えた後:** 記録の commit を作らず、ワーカーもタイマーも起動しないまま、「起動できない」を呼び出し元へ返す。`runpr.md` の項目 3 は、それを受けて、push もマージの質問もせずに 3.2 節の報告で止まる。
-   **基準の記録のファイル:** `review-begin` が git のディレクトリに書いた記録のファイルは残る。次の `review-begin` が置き換えるので、後の Claude Code の `/runpr` の妨げにならない（`docs/dev/guides/fixprguard_guide.md` の `review-begin` の節）。

これで、2 つの段のどちらで止まっても、記録・push・質問をしない同じ止まり方になる（要件定義書 4.3 節）。

#### 3.1.2. 変えないこと（F-002、AC-08）

起動できる文脈で走るマージの前のクロスチェックが `not run`（`unavailable`・`timeout`・`wrong-model`・`unreadable`・`no-target`）になったときは、今のとおり記録の commit を作って push し、エスカレーションとマージの質問へ進む。`not run … (agent-cannot-call)` の記録は、マージの前のクロスチェックでは書かれなくなる。PR を開く前の部分レビュー（OpenCode の `/runplan` など）では、今のとおり書かれる。

### 3.2. 止まった `/runpr` の報告（AC-02、H-05）

止まった `/runpr` は、最後の報告に次の 3 つを書く。

1.  この文脈では、マージの前のクロスチェックのワーカーを起動できないこと（ハーネスと役割を添える）。
2.  見ていない commit があるので止まったこと（`merge-gate` の出力の 1 行目を添える）。
3.  Claude Code で `/runpr <PR>` を走らせると、マージの前のクロスチェックが走ること。

報告には `NEXT` で始まる行を書かない（1.2 節）。chief の自動送信の照合は、この pane を NEXT の行がない pane として通す（`internal/chief/autosend.go:529-530`、commit `55514f1fb`）。そのため、後で Claude Code の `/runpr` がマージしたときの自動送信を止めない。マージの質問の要約にある `未実施・agent-cannot-call` の表示（種類 17）は、ブランチに残る古い記録を示すために残す。その添え書き「Claude Code で /runpr を走らせると実行される」は、今の実行には当たらないので、古い記録だけを指す文に改める（AC-18）。

### 3.3. 送り先の表の行（AC-09、H-04）

`_context.md` の「Command routing」に、次の行を足す。

| Row | Command | Agent | Model | Effort |
|---|---|---|---|---|
| `runpr-merge-gate` | `/runpr` sent by staff after a `/runpr` of the `runpr` row stopped before the merge gate | Claude Code | `opus` | `medium` |

-   **chief のツールの読み取り:** `internal/chief/routing.go` の `routingRows` に行を足す。chief のツールは今と同じく、表のすべての行がちょうど 1 回ずつあることを求める。行が欠けるか 2 回現れる表は読めず、chief と staff は何も送らない（AC-09）。
-   **chief 自身は送らない:** chief の提案と自動送信は、この行へ送らない。chief が人の選択で送る `/runpr` は、今のとおり `runpr` の行へ送る（要件定義書 2.3 節）。
-   **注記:** 「each of the thirteen rows」を 14 行に改め、`docs/dev/guides/chief_guide.md` の行の数の記述も合わせる（AC-17）。
-   **入れる順番:** 行の追加と chief のツールの読み取りは、同じ PR に入れる（8 章）。マージの後は、利用者が chief のツールを入れ直すまで、chief と staff は表を読めずに何も送らない。0149 で staff の行を足したときと同じく、この間を受け入れる（要件定義書 4.4 節）。

### 3.4. staff の `unseen` の判定（AC-10、H-03）

staff のツールは、依頼の終わりを読んだ後の結果の読み取り（`internal/chief/staff.go:926-1005` の `decide`）で、次のすべてが成り立つときに結果を `unseen` にする。成り立たないときは、今のとおり `no_threads` にする。

1.  直前の依頼の手順が runpr の手順である。Claude Code の runpr の手順の後では `unseen` を求めない（AC-11）。
2.  PR が開いていて、未解決のスレッドがない。
3.  直前の依頼の記録の `agent`（`claude-code` か `opencode`）が示すハーネスについて、`origin/main` の `_context.md` の「Harness model mapping」で、`cross-check` と `cross-check-light` のどちらかの行がないか、`Launch` が `none` である。
4.  判定のツールの `merge-gate` のモードを、次の引数で呼んだ出力の 1 行目が `REVIEW` か `WHOLE` である。
    -   `LAST_REVIEWED`: `none`
    -   HEAD: PR の head（作業ツリーの `HEAD` と一致することは、今の始めの条件の確かめが確かめている。`internal/chief/staff.go:1010-1043`）
    -   PLAN: 空
    -   SIDE: `heavy`

条件 3 と 4 は、この順で調べる。条件 3 が成り立たない（送り先が Claude Code など）ときは、判定のツールを呼ばない。

#### 3.4.1. 上位集合の性質（設計が課す要件）

条件 4 の引数で `merge-gate` が見ていないとする commit は、同じ head で `runpr.md` が求める引数のときに見ていないとされる commit の上位集合である。判定のツールの契約（`internal/decide/review_records.go` の先頭のコメント、commit `55514f1fb`）から、次のとおり言える。

-   **`LAST_REVIEWED` が `none`:** 判定する commit が `LAST_REVIEWED..HEAD` から `origin/main..HEAD` に広がる（`review_records.go:46-47`）。
-   **PLAN が空:** 計画書のチェックボックスの commit は、PLAN がないと見たものに数えない（`review_records.go:87`）。
-   **SIDE が `heavy`:** 数える部分レビューの記録が、重い側のモデルの記録に限られる（`review_records.go:106-113`）。前のマージの前のクロスチェックの直しと見なす commit も、数える記録が少ないぶん減る（`review_records.go:492-497`）。

どれも、見たとされる commit を減らすか、判定する commit を増やす向きにしか働かない。そのため、`runpr.md` の引数で `REVIEW` か `WHOLE` になる head では、条件 4 の引数でも `REVIEW` か `WHOLE` になる。

-   **送り漏れ:** `runpr` の行の `/runpr` が F-001 で止まったのに、staff が送らない、ということは起きない。
-   **余分な送信:** `runpr` の行の `/runpr` がマージせずに終わったときに、送ることがある。CI の失敗などで止まったとき、人がマージの質問で「マージしない」と答えたときがそれに当たる。要件定義書 1 節で受け入れた無駄と同じ範囲にとどまり、続けて送らない（AC-11）ので、`/runpr` 1 回に限られる。

この性質は判定のツールの今の契約に依る。判定のツールの規則を変えるタスクは、この性質を崩さないかを確かめる（9 章）。

#### 3.4.2. 判定のツールの呼び方

-   `.claude/commands/_lib/decide-tool.md` の「The call」と同じ形で呼ぶ。`refs/remotes/origin/main` を解決し、その commit の `.claude/commands/_lib/decide-launcher.sh` を `git --no-replace-objects show` で取り出し、作業ツリーの外の一時ファイルに書いて `bash` で走らせる。作業ツリーの判定のツールは使わない（要件定義書 4.2 節）。
-   run の識別子は、staff の次の依頼の呼び出しごとに 1 つ選ぶ（`staff-<UTC 時刻>-<8 桁の 16 進の乱数>`、`decide-tool.md` の「The run identifier」の形）。
-   launcher はネットワークにつながず、作業ツリーに書かない（`decide-tool.md` の「The call」）。staff のツールが新しく行うネットワークの操作はないので、`CLAUDE.md` の `/staff` の承認の項は変えない（要件定義書 4.2 節）。
-   **出力の読み方:** 終了コード 0 で、1 行目が `SKIP none`・`SKIP own-fixes`・`REVIEW <START> <n> <form>`・`WHOLE <merge-base> <n>` のどれかの形のときだけ読む。1 行目だけで決め、後の行は読まない。終了コード 3（ビルドの失敗）、そのほかの失敗、形の合わない出力は、どれも「読めない」でワークフローを止める（3.7 節）。

#### 3.4.3. 依頼の記録の `agent` とハーネスの対応

依頼の記録の `agent` の値と、「Harness model mapping」の `Harness` の値の対応は、staff のツールが型で持つ。`claude-code` は `Claude Code`、`opencode` は `OpenCode` である。staff は Antigravity の pane へ送らないので、Antigravity の値はない。対応にない値は「読めない」で止める。

### 3.5. 手順と遷移（AC-10〜AC-12・AC-16、H-06）

`internal/chief/staff_workflow.go` の宣言に、手順と結果と遷移を足す。

```go
const (
	WorkflowStepNone WorkflowStep = iota
	WorkflowStepRunpr
	WorkflowStepFixpr
	// WorkflowStepRunprMergeGate sends the staff /runpr to the
	// runpr-merge-gate row after a /runpr of the runpr row stopped
	// before the merge gate.
	WorkflowStepRunprMergeGate
)

const (
	AssignmentOutcomeUnreadable AssignmentOutcome = iota
	AssignmentOutcomeMerged
	AssignmentOutcomeClosed
	AssignmentOutcomeThreads
	AssignmentOutcomeNoThreads
	// AssignmentOutcomeUnseen is an open PR with no unresolved thread,
	// after a runpr step sent to an agent that cannot launch the merge
	// gate's worker, whose head has commits merge-gate lists as unseen.
	AssignmentOutcomeUnseen
)
```

遷移の表に足す行と、今の行のうち関わるものを示す。

| 手順 | 結果 | 遷移 | 要件 |
|---|---|---|---|
| runpr | `unseen` | Claude Code の runpr の手順へ | AC-10 |
| runpr | `no_threads` | `runpr_no_merge` で止まる（今のとおり） | - |
| runpr_merge_gate | `merged`・`closed` | 終わる | AC-11 |
| runpr_merge_gate | `threads` | fixpr の手順へ（今の `/fixpr` の上限 3 回を当てる） | AC-11 |
| runpr_merge_gate | `no_threads` | `runpr_no_merge` で止まる | AC-11 |
| fixpr | `no_threads` | runpr の手順へ（今のとおり `runpr` の行） | AC-12 |

-   **`unseen` を求めるのは runpr の手順の後だけ:** 3.4 節の条件 1 により、ほかの手順の後の結果は `unseen` にならない。表にない手順と結果の組は、今のとおり「読めない」で止まる。そのため、Claude Code の runpr の手順の後に、もう一度 Claude Code の runpr の手順になることはない（AC-11）。
-   **`/fixpr` の上限:** 上限は fixpr の手順の依頼だけを数える（`internal/chief/staff_workflow.go:356-391`）。Claude Code の runpr の手順は数えない（AC-16）。
-   **送る命令:** 送る入力は、今の staff の `/runpr`（`/runpr <PR> --staff`）と同じである。送り先の行だけが違う。`paneinput.NewStaffRunpr` は、送り先の行に `RouteRunpr` か `RouteRunprMergeGate` だけを受け付ける形に改める。

### 3.6. 送信と待ち受け（AC-13〜AC-15、H-06・H-07）

-   **送信の規則:** 0149 の送信の手順（pane を空にしてモデルと effort を確かめる、送る前の待ち受け、人の入力の確かめ、送れたかが分からない送信、送り先の pane の選び方）と、起動の後に定義が変わっていないこと・worktree に変更がないことのガードを、そのまま当てる（AC-13）。送る入力は `/clear`・`/model opus`・`/effort medium`・staff の `/runpr` で、0149 の AC-13 の範囲を超えない。
-   **送り先の pane:** 送り先の行のエージェント（Claude Code）の pane を、今の `destination`（`internal/chief/staff.go:1143-1154`）で選ぶ。staff の pane は候補に入らない。ちょうど 1 つでないときは、`no_pane` で止まり、詳細に `runpr_merge_gate` を添える。`staff.md` の止まった理由の表は、この詳細のときに、Claude Code で `/runpr <PR>` を走らせるよう示す（AC-14）。
-   **待ち受けの上限:** Claude Code の runpr の手順の依頼の終わりを待つ上限は 240 分とする（1.2 節）。runpr の手順の 120 分（`internal/chief/staff.go:30`）と fixpr の手順の 60 分は変えない。
-   **記録と表示:** 依頼の記録の `step` は `runpr_merge_gate`、終わりの記録の結果の名前は `unseen` を足す（AC-15）。staff の pane の表示は手順の名前を示すので、runpr の手順と見分けられる。chief が依頼の記録を読む箇所（staff 稼働中の表示）は、手順の名前の一覧に新しい名前を足す。

### 3.7. 「Harness model mapping」の読み取りの共有

-   `internal/decide/harness_mapping.go` の読み取りと検査（表の文法、行の重複、パターンの検査）を、新しいパッケージ `internal/harnessmapping` に移す。判定のツールは、移したパッケージを使う。判定のツールの振る舞いと出力は変えない。
-   staff のツールは、`origin/main` の `_context.md` を、送り先の表と同じ読み方（`internal/chief/routing.go` の `ReadRoutingAt` と同じ commit）で読み、`internal/harnessmapping` に渡す。
-   表を読めないとき（文法の誤り、行の重複など）は、「読めない」でワークフローを止める。

```go
package harnessmapping

// Harness is a harness name of the table. The zero value is no harness.
type Harness int

// Role is a role name of the table. The zero value is no role.
type Role int

// Launch is the Launch cell of a row. The zero value is no row.
type Launch int

// Mapping is a validated "Harness model mapping" table.
type Mapping struct{ /* unexported */ }

// Parse reads the table from the bytes of _context.md and validates the
// whole table as the decision tool does today.
func Parse(contextDoc []byte) (Mapping, error)

// Launch returns the Launch of the row of harness and role, and false when
// the table has no such row.
func (m Mapping) Launch(h Harness, r Role) (Launch, bool)

// ErrMapping reports a table that cannot be read.
var ErrMapping error
```

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. `/runpr`

| 場面 | 扱い |
|---|---|
| 起動の確かめで起動できない文脈 | 記録・push・質問なしで止まる。3.2 節の報告 |
| Entry 5 のステップ 3 で起動できないと分かった | 同上（3.1.1 節） |
| 「Harness model mapping」の行を読めない（表が見つからないなど） | 推しはからず、起動できない文脈として止まる。報告に、表を読めなかったことを添える |
| `merge-gate` が失敗した、head が違う | 今のとおり起動の確かめを通らず、エスカレーションへ進む（AC-03） |

「Harness model mapping」の行を読めないときに止まる側へ倒すのは、要件定義書 4.3 節の「誤って起動できないと読むと止まる。人の手間を増やすが、見ていない commit を残さない」による。

### 4.2. staff の止まる理由

止まる理由の種類は増やさない。詳細の値を足す。

| 場面 | 理由 | 詳細 |
|---|---|---|
| 「Harness model mapping」を読めない | `unreadable` | `harness_mapping_unreadable` |
| 依頼の記録の `agent` が対応にない | `unreadable` | `records_unreadable`（今の値） |
| 判定のツールのビルドの失敗（終了コード 3） | `unreadable` | `merge_gate_build_failed` |
| 判定のツールのそのほかの失敗、形の合わない出力 | `unreadable` | `merge_gate_unreadable` |
| Claude Code の pane がちょうど 1 つでない | `no_pane` | `runpr_merge_gate` |
| Claude Code の runpr の手順の待ち受けが 240 分を超えた | `timeout` | 今の値 |

詳細は固定の英語の値で、判定のツールの標準エラーや出力の文は写さない。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 製品

N/A。変えるのは開発のコマンドと staff のツールだけで、製品のコード（拡張機能、記事の生成のモジュール、CLI）は変えない（要件定義書 4.2 節）。

### 5.2. 脅威モデル

矢印 A → B は「A の値が B の判定に入る」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    BR[("レビューされるブランチ<br>(commit と作業ツリー)")]
    MAIN[("origin/main<br>(_context.md と launcher)")]
    REC[("依頼の記録")]
    WREP["ワーカーの報告の文"]
    DEC["判定のツール"]
    STAFF["staff の unseen の判定"]
    RUNPR["runpr.md の起動の確かめ"]

    MAIN --> DEC
    BR -->|"commit の記録の行"| DEC
    DEC --> STAFF
    MAIN --> STAFF
    REC --> STAFF
    MAIN --> RUNPR
    WREP -.->|"読まない"| STAFF

    class BR,REC data
    class MAIN data
    class WREP problem
    class DEC process
    class STAFF,RUNPR enhanced

    subgraph Legend["Legend"]
        L1[("データ")]
        L2["今ある仕組み"]
        L3["足す判定"]
        L4["信頼しない入力"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
    class L4 problem
```

| 脅威 | 守り |
|---|---|
| レビューされるブランチが判定のツールや「Harness model mapping」を書き換えて、staff の判定を変える | 判定のツールは `origin/main` の launcher で `origin/main` の源から作り、表も `origin/main` から読む（要件定義書 4.2 節）。作業ツリーの版を使わない |
| ブランチの commit に偽った記録の行を書いて、見ていない commit を見たことにする | 今の `/runpr` の判定と同じ危険であり、変えない。staff は SIDE を `heavy` にするので、重い側のモデルの記録しか数えず、`/runpr` より多くを見ていないとする向きに働く |
| ワーカー（OpenCode）が報告の文で staff を誘導する | staff は報告の文を読まない（ADR-0058 の決定 4） |
| 依頼の記録を偽って、送り先のエージェントを変える | 依頼の記録は同じ利用者のプロセスが書ける。0149 の残る危険と同じ範囲にとどまる（ADR-0058 の「結果」）。偽っても、送れるのは型で限った staff の `/runpr` だけである |
| 判定のツールの出力の文が端末や記録に流れる | 1 行目の形だけを読み、詳細は固定の値にする（4.2 節） |

### 5.3. 守ること

-   `review-begin`・`review-check`・`review-push` は変えない。起動の確かめで止まる `/runpr` は、それらを呼ぶ前に止まる（要件定義書 4.2 節）。
-   staff が送る入力の範囲と、送る前の確かめと定義のガードは変えない（AC-13）。
-   staff のツールが新しく行うネットワークの操作はない（3.4.2 節）。

### 5.4. 残る危険

-   **判定の失敗と head の違い:** 起動できない文脈でも、`merge-gate` の判定が失敗したときと head が違うときは、マージの前のクロスチェックを経ずにマージの質問へ進む（要件定義書 4.3 節）。
-   **Antigravity の軽い側の枠切れ:** 起動できる文脈での `not run unavailable` として記録して進み、範囲が残る（1.2 節の H-01、#1439）。
-   **判定のツールの規則の変更:** 3.4.1 節の上位集合の性質は、判定のツールの今の契約に依る。規則の変更でこの性質が崩れると、staff が送り漏れうる。送り漏れても staff は `runpr_no_merge` で止まり、人が Claude Code で `/runpr` を走らせれば続けられる。

## 6. 処理フローの詳細 (Processing Flow Details)

### 6.1. `/runpr` のステップ 3 の「Merge gate」

矢印 A → B は「A の次に B を行う」を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    C1{"1. 条件がすべて成り立つ<br>(REVIEW か WHOLE)"}
    ESC["エスカレーションと<br>マージの質問"]
    LC{"起動の確かめ"}
    STOP["止まる<br>(3.2 節の報告)"]
    B2["2. review-begin"]
    E3{"3. Entry 5 で起動できる"}
    REV["レビュー、直し、記録"]
    P4["4. review-push"]
    BACK["5. Back"]

    C1 -->|"いいえ"| ESC
    C1 -->|"はい"| LC
    LC -->|"起動できない"| STOP
    LC -->|"起動できる"| B2
    B2 --> E3
    E3 -->|"いいえ"| STOP
    E3 -->|"はい"| REV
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
    END["merged / closed"]
    TH{"未解決のスレッド"}
    THR["threads"]
    STEP{"直前の手順が runpr"}
    NT["no_threads"]
    CAP{"送り先のハーネスが<br>どちらかの役割を起動できない"}
    MG{"merge-gate<br>none HEAD '' heavy"}
    UN["unseen"]
    UR["unreadable で止まる"]

    PR -->|"merged・closed"| END
    PR -->|"open"| TH
    TH -->|"あり"| THR
    TH -->|"なし"| STEP
    STEP -->|"いいえ"| NT
    STEP -->|"はい"| CAP
    CAP -->|"いいえ"| NT
    CAP -->|"はい"| MG
    MG -->|"SKIP"| NT
    MG -->|"REVIEW・WHOLE"| UN
    MG -->|"失敗・形の誤り"| UR
    CAP -->|"表を読めない"| UR

    class PR,END,TH,THR,NT process
    class STEP,CAP,MG,UN,UR enhanced

    subgraph Legend["Legend"]
        L1["今ある段（変えない）"]
        L2["足す段"]
    end
    class L1 process
    class L2 enhanced
```

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

-   **遷移の表（`internal/chief/staff_workflow_test.go`）:** runpr と `unseen` から Claude Code の runpr の手順へ進むこと、Claude Code の runpr の手順の後の 4 つの結果の遷移、fixpr の後が `runpr` の行の runpr の手順であること、Claude Code の runpr の手順を `/fixpr` の上限に数えないことを確かめる（AC-10〜AC-12・AC-16）。
-   **`unseen` の判定（`internal/chief/staff_gate_test.go`）:** 判定のツールの呼び出しを差し替えられる形にし、次を確かめる。
    -   送り先が `claude-code` のときは判定のツールを呼ばずに `no_threads` になる。
    -   `opencode` のときに `REVIEW`・`WHOLE` で `unseen`、`SKIP` で `no_threads` になる。
    -   終了コード 3、失敗、形の合わない出力、表を読めないとき、対応にない `agent` のときは、どれも `unreadable` で止まる。
    -   渡した引数が `none`・HEAD・空・`heavy` である。
-   **上位集合の性質（`internal/decide` のテスト）:** 同じ branch で、`runpr.md` の引数（`LAST_REVIEWED` が head の手前、PLAN あり、SIDE が `light`）で `REVIEW` になる場合に、`none`・空・`heavy` でも `REVIEW` か `WHOLE` になることを、代表的な場合で確かめる。手動の PR レビューの後の範囲、計画書のチェックボックスの commit、軽い側の記録の 3 つを含む。
-   **送り先の表（`internal/chief/routing_test.go`）:** 14 行の表を読めること、`runpr-merge-gate` の行が欠けるか 2 回現れる表を読めないこと（AC-09）。
-   **`internal/harnessmapping`:** 移した検査のテストを移す。判定のツールの今のテストは、そのまま通ること。
-   **`paneinput`:** staff の `/runpr` が `RouteRunpr` と `RouteRunprMergeGate` だけを受け付けること。
-   **記録（`internal/chief/staff_records_test.go`）:** 新しい手順と結果の名前を書いて読み戻せること（AC-15）。

### 7.2. 結合テスト

-   **staff の模擬（`internal/chief/staff_next_test.go` の今の模擬）:** OpenCode の pane の runpr の手順が終わり、PR が開いてスレッドがないときに、判定のツールの差し替えが `REVIEW` を返すと Claude Code の pane へ `/clear`・`/model opus`・`/effort medium`・staff の `/runpr` を送ること（AC-10・AC-13）。Claude Code の pane がないときに `no_pane`（`runpr_merge_gate`）で止まること（AC-14）。

### 7.3. 文書のガードのテスト

-   `internal/chief` の送り先の表を読むテストは、`_context.md` の実物の表を読む。行を足すと、そのテストが 14 行を読めることを確かめる。
-   `runpr.md` の NEXT の行の例を読むテスト（`internal/chief/runpr_next_doc_test.go`）は、止まった報告に NEXT の行を足さないので変わらない。
-   `staff.md` の `--protocol` の値と止まった理由の表を読む今のテスト（`internal/chief/staff_doc_test.go`）は、プロトコル番号と詳細の値に合わせる。
-   `runpr.md`・`_lib/cross-check-review.md` の文の変更（起動の確かめ、AC-06 の止まり方、AC-18）は、文の意味を確かめるテストを書かず、PR のレビューで読んで確かめる（`manual`）。

### 7.4. 実地の確かめ

-   OpenCode の pane で、見ていない commit がある PR に `/runpr` を走らせ、起動の確かめで止まり、commit も push もしないことを確かめる（AC-01・AC-02）。
-   staff を起動し、OpenCode の `/runpr` が止まった後に Claude Code の pane へ送られ、マージの前のクロスチェックが走ることを確かめる（AC-07・AC-10）。

### 7.5. セキュリティのテスト

-   判定のツールを `origin/main` の launcher で呼ぶこと（作業ツリーの版でないこと）を、判定のツールの呼び出しの差し替えで、渡した commit が `origin/main` の commit であることとして確かめる。
-   判定のツールの出力の詳細の行が、staff の出力と記録に写らないことを確かめる。

## 8. 実装の優先順位 (Implementation Priorities)

2 つの PR に分ける。PR-1 の後、PR-2 の前の間は、`/runpr` が止まると staff は今の規則で `runpr_no_merge` で止まる。人が Claude Code で `/runpr` を走らせれば続けられる（要件定義書 4.4 節）。

1.  **PR-1: `/runpr` の止まる段（F-001・F-002、AC-17 のうち `/runpr` とクロスチェックとハーネスの文書、AC-18）**
    1.  `runpr.md` の起動の確かめの項目と報告の形、「Back」と種類 17 の添え書き。
    2.  `_lib/cross-check-review.md` の Entry 5 のステップ 3、起動の手順のステップ 2 の表、「Record lines」。
    3.  `_lib/harness.md`・`_lib/harness-antigravity.md`。
    4.  `review_system.md`・`CLAUDE.md`・ADR-0013・ADR-0042・ADR-0050・ADR-0055・用語集のうち `/runpr` の部分。
2.  **PR-2: staff の Claude Code の runpr の手順（F-003、AC-17 のうち staff と送り先の表の文書）**
    1.  `internal/harnessmapping` への移動と、判定のツールの切り替え。
    2.  送り先の表の行と、chief の読み取り、`paneinput` のキー。
    3.  staff の手順・結果・遷移、`unseen` の判定、待ち受けの上限、止まる理由の詳細、記録の名前。
    4.  chief のプロトコル番号を `main` の値 + 1 にし、`staff.md`・`chief.md` の `--protocol` を合わせる。
    5.  `chief_architecture.md`・`chief_guide.md`（入れ直しの案内を含む）・`staff.md`・ADR-0058 の決定 3 の記述・用語集の staff の部分。

送り先の表の行と chief の読み取りは、どちらかだけが `main` に入ると表を読めなくなるので、同じ PR-2 に入れる（H-04）。

## 9. 将来の拡張性 (Future Extensibility)

-   **Antigravity の軽い側の枠切れ:** #1439 で扱う。枠切れのときも止める形にするなら、3.1 節の起動の確かめに条件を足すことになる。
-   **判定のツールの規則の変更:** 3.4.1 節の上位集合の性質は、判定のツールの契約に依る。`review-records` の `coverage`・`merge-gate` の規則を変えるタスクは、`none`・空・`heavy` の引数で見ていないとされる commit が減らないかを確かめる。
-   **送り先の表の `runpr` の行を Claude Code に変えるとき:** Claude Code の runpr の手順には進まなくなる（3.4 節の条件 3 が成り立たない）。表を変えるだけで済み、ツールを変える必要はない。

## 10. 設計への申し送りの扱い (Design Handoff)

| 項目 | 扱い |
|---|---|
| H-01 | 確かめた。0〜8 秒の `unavailable` は Antigravity の軽い側が Claude の枠切れで書いた。#1439 を起こした（1.2 節） |
| H-02 | `runpr.md` の「Merge gate」の条件の直後に起動の確かめを置き、ハーネスの判定と役割の行だけから決める。基準の後に分かったときも同じ止まり方にする（3.1 節） |
| H-03 | 判定のツールを `origin/main` の launcher で、最も保守的な引数で呼ぶ。要件定義書の AC-10 を改めた。送り先の起動の確かめは依頼の記録の `agent` と「Harness model mapping」から決める。chief のプロトコル番号を上げる（3.4 節・8 章） |
| H-04 | 行の名前は `runpr-merge-gate`。行と chief の読み取りを同じ PR に入れ、マージの後の入れ直しを案内する（3.3 節） |
| H-05 | 止まった報告には NEXT の行を書かない。chief を変えない（3.2 節） |
| H-06 | 手順 `runpr_merge_gate` と結果 `unseen` を足し、送れる pane がないときは `no_pane` に詳細 `runpr_merge_gate` を添える（3.5 節・3.6 節・4.2 節） |
| H-07 | Claude Code の runpr の手順だけ上限を 240 分にする（3.6 節） |

## 付録 A. 受け入れ基準との対応

| AC | 設計 |
|---|---|
| AC-01 | 3.1 節 |
| AC-02 | 3.2 節 |
| AC-03 | 3.1 節（入る条件）、4.1 節 |
| AC-04 | 3.1 節（staff の `/runpr`） |
| AC-05 | 3.1 節（起動できる文脈） |
| AC-06 | 3.1.1 節 |
| AC-07 | 1.1 節、2.3 節（止まる前と同じ範囲） |
| AC-08 | 3.1.2 節 |
| AC-09 | 3.3 節 |
| AC-10 | 3.4 節 |
| AC-11 | 3.5 節 |
| AC-12 | 3.5 節 |
| AC-13 | 3.6 節 |
| AC-14 | 3.6 節、4.2 節 |
| AC-15 | 3.6 節 |
| AC-16 | 3.5 節 |
| AC-17 | 2.2 節、8 章 |
| AC-18 | 3.2 節 |
