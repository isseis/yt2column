# アーキテクチャ設計書：/runpr が `merge-gate` の `SKIP none` から COVERAGE を読み、`coverage` の呼び出しを省く

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-14 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）の F-001・F-002 を、`runpr.md` のどの箇所に、どの値と条件で書くかを定める。変えるのは、`.claude/commands/runpr.md` のステップ 3 と、`docs/dev/guides/review_system.md` の記述だけである。判定のツール `decide` とその起動スクリプトは変えない（要件 AC-04）。行番号の引用は、コミット `aad21b80` の時点のものである。

### 1.1. 設計原則

-   **判定はツールの出力からだけ決まる:** COVERAGE の `ALL` は、今と同じく、`origin/main` からビルドした判定のツールの出力から決まる。違うのは、その出力が新しい `coverage` の呼び出しではなく、同じ通過の中で呼んだ `merge-gate` の出力であることだけである。`merge-gate` の契約は、`SKIP none` を「`coverage` なら `ALL` を出す」と定めている（`internal/decide/review_records.go:475-477`）。また、2 つのモードは「見たと分からないコミット」を 1 つの関数で判定する（`internal/decide/review_records.go:489-491`、`internal/decide/merge_gate.go:59-63`）。`runpr.md` はこの契約を写さずに指す（要件 4.5）。
-   **確かめられないときは今の手順に倒す:** 使い回しの条件のどれかが成り立たないとき、または確かめるための値がツールの結果として一字一句そのまま残っていないときは、今の COVERAGE の手順をそのまま走らせる（要件 AC-02・4.3）。使い回しは、今の手順の前に置く近道であり、今の手順を置き換えない。
-   **使い回しは 1 つの通過の中で閉じる:** 使い回すための値は、`merge-gate` を呼んだ通過の、すぐ後に続くエスカレーションの COVERAGE でだけ使い、使った後とその通過の外では消す。ステップ 4 の求め直しと、ステップ 4 からステップ 3 への戻りの記述は変えない（要件 AC-05）。値の消し方だけで、それらの箇所が値を使えないようにする（3.2）。
-   **今の規則を変えない:** `SKIP none`・`SKIP own-fixes`・`REVIEW`・`WHOLE` の読み方、COVERAGE の読み方と推奨への写し方、失敗と head の不一致の扱い、終了コード `3` での停止は変えない（要件 AC-06）。

### 1.2. 設計の際に決めたこと（2026-12-14）

**人に問うて決めたこと:** なし。設計への申し送り（[design_handoff.md](design_handoff.md)）の 3 項目は、どれも要件と今の `runpr.md` の読み方から 1 つに決まり、選び方によって結果が大きく変わる論点が残らなかった。そのため人には問わず、下の「この文書の中で決めたこと」に理由とともに記録する。

**この文書の中で決めたこと:** 次は、要件と今の手順から 1 つに定まるか、影響がこのタスクの中で閉じるので、人に問わずに決めた。どれも ADR の対象でない。

-   **使い回すための値（H-01）:** 実行ごとの値 `MERGE_GATE_SKIP_NONE` を、ステップ 3 の「Merge gate」の冒頭の宣言（`.claude/commands/runpr.md:838-841`）に足す。この値は、この通過の `merge-gate` の呼び出しが終了コード `0` で `SKIP none` の 1 行だけを出したことを示し、その呼び出し（起動スクリプトに渡した `origin/main` のコミットと 4 つの値）を指す。それ以外の結果では値を置かない（3.1）。
    -   理由: 使い回すのは `SKIP none` だけなので、ほかの結果を持っても使い道がない。申し送りの案は、`merge-gate` を呼ぶたびに結果を持つものだった。しかし、使わない結果を持つと、持っている値がどの結果かを読み分ける規則が増える。値は呼び出しを指す印であり、比べる値はツールの結果から読む（要件 AC-02）。そのため、名前の値に呼び出しの中身を写さない。
    -   採らなかった案: 呼び出しの結果を scratchpad のファイルに書いて持つ案。ファイルは会話の要約を経ずに残るので、文脈の圧縮にも強い。しかし、ターンの終わりや人の答えの待ちを挟んでも残るので、要件 AC-01 の 1 つ目の条件を、ファイルの有無では確かめられない。消し忘れたファイルを別の通過が読むおそれもある。要件 4.2 も、使う出力を同じ通過の中のツールの結果に限っている。
-   **値を消す時点（H-01）:** `MERGE_GATE_SKIP_NONE` は、実行の始めには置かれていない。「Merge gate」に着くたびに、条件を調べる前に消す。エスカレーションの COVERAGE が決まったら、使ったかどうかによらず消す（3.2）。
    -   理由: 「Merge gate」に着くたびに消せば、`MERGE_GATE_DONE` が置かれて `merge-gate` を呼ばない通過で、前の通過の値が残らない。COVERAGE が決まった時点で消せば、ステップ 4 の要約の求め直し（`.claude/commands/runpr.md:1436-1446`）と、手動の PR レビューの後のステップ 3 への戻り（`.claude/commands/runpr.md:1064-1070`・`:1699-1706`）は、どれも値のない状態で COVERAGE を求める。そのため、それらの記述を変えずに、今のとおり `coverage` を呼ぶことになる（要件 AC-05）。戻りの通過で `merge-gate` を呼び直したときは、その通過で新しく値が置かれ、使い回せる。これは要件の「そこで `merge-gate` を呼び直さない限り」に合う。
-   **使い回しの条件を書く箇所（H-01）:** 条件は、ステップ 3 の「Escalation」の COVERAGE の項目に書く。`git fetch origin main` と、PR の head と `git rev-parse HEAD` の比べは、今のとおり先に行う。head が違えば、今のとおり `PARTIAL` とする。そのあと、1 行目の `git rev-parse --verify` を走らせ、要件 AC-01 の条件がすべて成り立てば、2 行目と 3 行目を走らせずに COVERAGE を `ALL` とする（3.3）。
    -   理由: 比べに使う `origin/main` のコミットは、取り直した後の 1 行目の出力だからである。条件を今の手順の途中に差し込むので、head の比べ・1 行目の失敗・終了コード `3` の規則は、今の文のまま残る（要件 AC-06）。ステップ 4 は COVERAGE の求め方をこの項目に任せている（`.claude/commands/runpr.md:1436-1446`）。それでも、値がないので使い回しは起こらない（上の項目）。読み手がそれを読み取れるように、条件の文には「ステップ 4 の求め直しと、ステップ 3 への戻りでは、`merge-gate` を呼び直さない限り値がない」ことを添える。
-   **前の失敗と後の `SKIP none`（H-02）:** 前の通過で `merge-gate` が失敗し、後の通過の呼び出しが `SKIP none` を返したときは、要件 AC-01 を当てはめる。前の失敗による `PARTIAL` の規則（`.claude/commands/runpr.md:955-960`）は、この場合には当たらない（3.4）。
    -   理由: 今の規則は「この実行で、ゲートが最後に判定してから、ゲートの判定が失敗した」ときに COVERAGE を `PARTIAL` とし、その手がかりを MERGE_GATE_RESULT に置く（`.claude/commands/runpr.md:955-960`）。MERGE_GATE_RESULT は、`MERGE_GATE_DONE` が置かれていない限り、通過のたびに書き直される。条件が成り立たなければその理由を（`.claude/commands/runpr.md:842-843`）、`SKIP none` ならその理由を置く（`.claude/commands/runpr.md:871-872`）。そのため、後の通過で `SKIP none` を返せば、MERGE_GATE_RESULT は失敗を示さない。今の手順でも、このとき `coverage` が呼ばれ、その出力で COVERAGE が決まる。これは申し送りの案の読み方であり、今の規則と食い違わない。1 つの通過では `merge-gate` を多くても 1 回しか呼ばないので、同じ通過の中で失敗と `SKIP none` が並ぶことはない。
-   **`review_system.md` で直す記述（H-03）:** 1.3 節の図の「記録から「見た」かの判定」のノードのラベル、4.2 節の「どのコミットをレビューが見たか」と「マージの前のクロスチェックが何を見るか」の項目、4.3 節の「判定のたびに」の文を直す。3.6 節と 1.3 節の箇条は直さない（5.3 の表）。
    -   理由: [ADR-0013](../../dev/adr/0013-review-setup.md) の決定 2 は、判定のツール `decide` が決めることを、全体像の水準の事実に数える。上の 4 か所は、エスカレーションの COVERAGE を「いつも `coverage` が決める」「判定のたびにツールを走らせる」と読める。変更の後は、同じ通過の `merge-gate` の `SKIP none` も COVERAGE を決めるので、そのままでは正しくない。3.6 節と 1.3 節の箇条は、COVERAGE をどのモードが出すかに触れないので、変更の後も正しい。

**ADR の変更:** なし。要件の「ADR の判断」のとおり、`decide` とその契約も、COVERAGE を判定のツールの出力から決めること（[ADR-0013](../../dev/adr/0013-review-setup.md) の決定）も変えない。上の判断はどれも `runpr.md` のステップ 3 の中で閉じる。

### 1.3. 概念モデル

エスカレーションの COVERAGE は、使い回しの条件がすべて成り立てば `merge-gate` の `SKIP none` から決まり、そうでなければ今の手順で決まる。図の矢印 A → B は、「A の値から B が決まる」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    GATECALL[("merge-gate の呼び出し<br>（origin/main のコミット、4 つの値、出力）")]
    MARK[("MERGE_GATE_SKIP_NONE")]
    ESCVAL[("エスカレーションの値<br>（取り直した origin/main のコミット、<br>4 つの値、PR の head、HEAD）")]
    REUSE["使い回しの条件"]
    NOW["今の COVERAGE の手順<br>（coverage の呼び出しを含む）"]
    COV[("COVERAGE")]

    GATECALL --> MARK
    MARK --> REUSE
    GATECALL --> REUSE
    ESCVAL --> REUSE
    REUSE -->|"すべて成り立つ: ALL"| COV
    REUSE -->|"どれかが成り立たないか、<br>確かめられない"| NOW
    ESCVAL --> NOW
    NOW --> COV

    class GATECALL,MARK,ESCVAL,COV data
    class NOW process
    class REUSE newpkg

    subgraph Legend["Legend"]
        L1[("値")]
        L2["今の手順"]
        L3["このタスクで足す手順"]
    end
    class L1 data
    class L2 process
    class L3 newpkg
```

-   **`merge-gate` の呼び出し:** ステップ 3 の「Merge gate」の条件の最後に呼ぶ（`.claude/commands/runpr.md:862-877`）。出力・終了コード・コマンドの行は、ツールの結果として会話に残る。
-   **`MERGE_GATE_SKIP_NONE`:** その呼び出しが `SKIP none` だけを出したことを示す実行ごとの値である（3.1）。
-   **使い回しの条件:** 要件 AC-01 の 4 つの条件である（3.3）。
-   **今の COVERAGE の手順:** `.claude/commands/runpr.md:926-967` の手順である。使い回しが成り立たないときは、これをそのまま走らせる。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

変えるのは手順の文書だけである。判定のツールと、それを呼ぶほかの手順は変えない。図の矢印 A → B は、「A が B を読むか呼ぶ」を表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    RUNPR["runpr.md のステップ 3<br>（Merge gate と Escalation）"]
    STEP4["runpr.md のステップ 4<br>（要約の COVERAGE の求め直し）"]
    LAUNCH["decide-launcher.sh<br>（origin/main の版）"]
    DECIDE["decide<br>（review-records の merge-gate と coverage）"]
    GUIDE[("review_system.md")]
    DTOOL[("_lib/decide-tool.md")]

    RUNPR -->|"merge-gate と coverage"| LAUNCH
    LAUNCH --> DECIDE
    STEP4 -->|"ステップ 3 の COVERAGE の手順に任せる"| RUNPR
    RUNPR -->|"呼び方を読む"| DTOOL
    GUIDE -->|"全体像として要約する"| RUNPR

    class RUNPR enhanced
    class GUIDE enhanced
    class STEP4,LAUNCH,DECIDE process
    class DTOOL data

    subgraph Legend["Legend"]
        L1["このタスクで変える文書"]
        L2["変えない手順とツール"]
        L3[("変えない文書")]
    end
    class L1 enhanced
    class L2 process
    class L3 data
```

`review_system.md` は文書なので、データの形にする規約に従えば円筒になる。ここでは変える対象であることを示すため、変える文書の色で塗る。

### 2.2. コンポーネントの配置

| ファイル | 変更 | 内容 |
|---|---|---|
| `.claude/commands/runpr.md` | 変える | ステップ 3 の「Merge gate」の冒頭の値の宣言に `MERGE_GATE_SKIP_NONE` を足す。その条件の `merge-gate` の項目に、値を置く規則を足す。「Escalation」の COVERAGE の項目に、使い回しの条件と値を消す規則を足す（3 章）。 |
| `docs/dev/guides/review_system.md` | 変える | 1.3 節の図のノードのラベル、4.2 節の 2 項目、4.3 節の 1 文（5.3）。 |
| `cmd/decide`・`internal/decide`・`.claude/commands/_lib/decide-launcher.sh` | 変えない | 要件 AC-04。 |
| `.claude/commands/_lib/cross-check-review.md`・`_lib/pr-review-escalation.md`・`_lib/decide-tool.md` | 変えない | 要件 AC-05。 |
| `internal/devguard/review_records_test.go` | 変えない | `TestReviewRecordsCallSite`（`:170-191`）は、ステップ 3 の `coverage` と `merge-gate` の 3 行の呼び出しがあることを確かめる。`coverage` の 3 行は今の手順として残るので、このテストは変わらず通る（7.2）。 |

### 2.3. データの流れ

1 つの通過の中で、`merge-gate` が `SKIP none` を返したときの流れを示す。

```mermaid
sequenceDiagram
    participant R as /runpr（ステップ 3）
    participant G as git と gh
    participant L as 起動スクリプトと decide

    Note over R: Merge gate に着く。MERGE_GATE_SKIP_NONE を消す
    R->>G: git fetch origin main、PR の head、git rev-parse HEAD
    R->>G: git rev-parse --verify origin/main（コミット M1）
    R->>L: review-records merge-gate LR H P S（M1 からビルド）
    L-->>R: 終了コード 0、SKIP none
    Note over R: MERGE_GATE_RESULT に理由を、<br>MERGE_GATE_SKIP_NONE にこの呼び出しを置く
    Note over R: Escalation の COVERAGE
    R->>G: git fetch origin main
    R->>G: PR の head と git rev-parse HEAD を比べる
    R->>G: git rev-parse --verify origin/main（コミット M2）
    alt 条件がすべて成り立つ（M2 = M1、4 つの値が等しい、head が等しい）
        Note over R: COVERAGE は ALL。2 行目と 3 行目を走らせない
    else どれかが成り立たないか、確かめられない
        R->>L: review-records coverage LR H P S（M2 からビルド）
        L-->>R: ALL か PARTIAL n か失敗
    end
    Note over R: MERGE_GATE_SKIP_NONE を消す
```

LR・H・P・S は、LAST_REVIEWED・HEAD・PLAN・SIDE である。

## 3. コンポーネント設計 (Component Design)

### 3.1. 実行ごとの値 `MERGE_GATE_SKIP_NONE`（要件 AC-01・AC-02、H-01）

`runpr.md` は実行ごとの値を名前で持つ（`MERGE_GATE_DONE`・`MERGE_GATE_RESULT`。`.claude/commands/runpr.md:838-841`）。同じ形で 1 つ足す。

| 項目 | 内容 |
|---|---|
| 名前 | `MERGE_GATE_SKIP_NONE` |
| 宣言する箇所 | ステップ 3 の「Merge gate」の冒頭（`MERGE_GATE_DONE` と `MERGE_GATE_RESULT` の宣言の隣） |
| 意味 | この通過の `merge-gate` の呼び出しが、終了コード `0` で、`SKIP none` の 1 行だけを出したこと。その呼び出しの 1 行目が出した `origin/main` のコミットと、3 行目に渡した LAST_REVIEWED・HEAD・PLAN・SIDE は、その呼び出しのツールの結果（コマンドの行と出力）から読む |
| 置く時点 | 「Merge gate」の条件で `merge-gate` を呼び、上の意味の結果だったとき |
| 置かない場合 | `SKIP own-fixes`・`REVIEW`・`WHOLE`・失敗・形の違う出力・終了コード `3`、および `merge-gate` を呼ばなかった通過 |
| 消す時点 | 「Merge gate」に着いたとき（条件を調べる前）と、エスカレーションの COVERAGE が決まったとき（使ったかどうかによらない） |
| 実行の始め | 置かれていない |

値は会話の中の印であり、ファイルには書かない。比べる値（`origin/main` のコミット、4 つの値、出力）は、名前の値に写さず、その呼び出しのツールの結果から読む。そのため、文脈が圧縮されて結果がそのまま残っていなければ、値が置かれていても使えない（3.3 の条件 5）。

### 3.2. 値の寿命と、使い回しが起こらない箇所（要件 AC-05、H-01）

値は「Merge gate」に着いたときに消え、その通過の `merge-gate` が `SKIP none` を返したときだけ置かれ、すぐ後のエスカレーションの COVERAGE が決まると消える。そのため、使い回しが起こるのは、`merge-gate` を呼んだ通過の、すぐ後のエスカレーションだけである。ほかの箇所は、記述を変えずに、値のない状態で今のとおり `coverage` を呼ぶ。

| 箇所 | 値があるか | COVERAGE の求め方 |
|---|---|---|
| ステップ 3 の、`merge-gate` が `SKIP none` を返した通過のエスカレーション | ある | 3.3 の条件がすべて成り立てば `ALL`。そうでなければ今の手順 |
| ステップ 3 の、`merge-gate` を呼ばなかった通過（`MERGE_GATE_DONE` が置かれている、head が違う、未レビューの変更がない、など） | ない（「Merge gate」に着いたときに消える） | 今の手順 |
| ステップ 4 の要約の、ラウンドごとの求め直し（`.claude/commands/runpr.md:1436-1446`） | ない（ステップ 3 の COVERAGE が決まったときに消える） | 今の手順 |
| 手動の PR レビューの状態が変わった後や、依頼した PR レビューが終わった後の、ステップ 3 への戻り（`.claude/commands/runpr.md:1064-1070`・`:1699-1706`） | その戻りで `merge-gate` を呼び直し、`SKIP none` を返したときだけある | 値があれば 1 行目、なければ 2 行目と同じ |

ステップ 4 は COVERAGE の求め方を「Escalation」に任せているので、その手順の中の使い回しの条件を読む。しかし、そこでは値がないので、条件の 1 つ目で成り立たない。条件の文にこのことを添え、ステップ 4 では使わないことを読み取れるようにする（1.2）。

### 3.3. 使い回しの条件（要件 AC-01・AC-02・AC-03）

「Escalation」の COVERAGE の項目は、今の手順の順に進め、`git rev-parse --verify` の 1 行目を走らせた後、2 行目の前で次の条件を調べる。すべて成り立てば COVERAGE を `ALL` とし、2 行目と 3 行目を走らせない。

| # | 条件 | 要件 |
|---|---|---|
| 1 | `MERGE_GATE_SKIP_NONE` が置かれている | AC-01 の 1 つ目 |
| 2 | その `merge-gate` の呼び出しから今までに、ターンの終わりも、人の答えの待ちもない | AC-01 の 1 つ目 |
| 3 | その呼び出しに渡した LAST_REVIEWED・HEAD・PLAN・SIDE が、このエスカレーションが `coverage` に渡すはずの値とそれぞれ等しい | AC-01 の 2 つ目 |
| 4 | その呼び出しの 1 行目が出した `origin/main` のコミットが、このエスカレーションの 1 行目が出したコミットと等しい | AC-01 の 3 つ目 |
| 5 | 条件 1〜4 を確かめる値（その呼び出しのコマンドの行・終了コード・出力、1 行目の出力）が、この通過のツールの結果として一字一句そのまま残っている。会話の要約から読んだ値は、残っているとしない | AC-02 |

-   **PR の head と `git rev-parse HEAD`:** 要件 AC-01 の 4 つ目の条件である。今の手順がこの比べを 1 行目の前に行い、違えば判定を呼ばずに COVERAGE を `PARTIAL` とする（`.claude/commands/runpr.md:926-930`）。使い回しの条件を調べるのは、この比べで等しかったときだけである。
-   **1 行目の失敗:** 今の手順のとおり COVERAGE を `PARTIAL` とする（要件 AC-02）。比べる値がないので、使い回しの条件は調べない。
-   **成り立たないとき:** 今の手順のとおり 2 行目と 3 行目を走らせる。終了コード `3` での停止、出力の読み方、`merge-gate` の失敗による `PARTIAL` の規則も、今の文のままである（要件 AC-06）。
-   **報告と要約:** `ALL` を、`coverage` が `ALL` を出したときと同じに扱う。ステップ 4 の要約に残す「出力の 1 行目」は `ALL` とし、出どころは示さない（要件 AC-03）。推奨の規則（`.claude/commands/runpr.md:962-993`）は、COVERAGE の値だけを読むので変わらない。
-   **4 つの値の比べ:** `merge-gate` の呼び出しの値は、今も「Escalation が `coverage` に渡す値」として作る（`.claude/commands/runpr.md:869-870`）。そのため、同じ通過の中では、ふつうは等しい。比べるのは、HEAD や LAST_REVIEWED を読み直した結果が変わる場合に、別の値の `SKIP none` を使わないためである。

### 3.4. `merge-gate` の失敗の規則との関係（要件 AC-06、H-02）

`merge-gate` の失敗は、終了コード `0` の `SKIP none` ではないので、値を置かない（3.1）。そのため、失敗した通過では使い回しは起こらず、今の規則のとおり COVERAGE は `PARTIAL` になる。

前の通過で失敗し、後の通過で `SKIP none` を返したときは、1.2 の H-02 の項目のとおり、MERGE_GATE_RESULT が `SKIP none` の理由に書き直される。そのため、前の失敗による `PARTIAL` の規則（`.claude/commands/runpr.md:955-960`）は当たらず、3.3 の条件で COVERAGE が決まる。今の手順でも、この場合は `coverage` の出力で COVERAGE が決まるので、規則の読み方は変わらない。

### 3.5. 型と値の概略

コードは変えないので、新しい型やエラーの型はない。足す値は 3.1 の `MERGE_GATE_SKIP_NONE` だけである。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 失敗と停止の扱い

新しい失敗の種類は足さない。使い回しの条件を調べる途中で起こりうることは、どれも今の規則で扱う。

| 起きたこと | 扱い | 今と同じか |
|---|---|---|
| PR の head と `git rev-parse HEAD` が違う | COVERAGE は `PARTIAL`。判定を呼ばない | 同じ |
| 1 行目（`git rev-parse --verify`）が失敗する | COVERAGE は `PARTIAL` | 同じ |
| 条件 1〜5 のどれかが成り立たない | 2 行目と 3 行目を走らせ、その結果で COVERAGE を決める | 同じ（今の手順をそのまま走らせる） |
| 3 行目が終了コード `3` を返す | 止まる（`.claude/commands/_lib/decide-tool.md` の「A build failure」） | 同じ |
| この実行の `merge-gate` が、ゲートが最後に判定してから失敗している | COVERAGE は `PARTIAL` | 同じ（失敗では値が置かれない） |

### 4.2. 今と結果が違いうる場合

要件 2.1 のとおり、条件がすべて成り立つときは、`merge-gate` と省いた `coverage` のあいだ（同じ通過の中の数秒）に起きたことで、今と結果が違いうる。

-   今なら `coverage` が一時的な理由で失敗して `PARTIAL` になる場合に、`ALL` になる。
-   今なら `coverage` の起動スクリプトが終了コード `3` を返して止まる場合に、止まらずに進む。
-   ref・オブジェクトのデータベース・`info/attributes`・git の設定がそのあいだに変わった場合に、今なら `PARTIAL` になりうるところが `ALL` になる。

どれも、同じ `origin/main` のコミットからビルドしたツールが、同じ 4 つの値に対して数秒前に出した判定を使う結果である。要件はこれを受け入れている。

### 4.3. 報告の文

新しい報告の文は足さない。COVERAGE の報告は、今の「Escalation」の報告（`.claude/commands/runpr.md:994-1004`）のままである。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. `docs/dev/security.md`

N/A。外部のコマンド（`yt-dlp`）・API キー・キャッシュ・LLM API・記事に埋め込む信頼できないテキストのどれにも触れない（要件 4.2）。

### 5.2. 開発ツールの信頼境界

レビューの関門の判定は、ブランチのコードで変えられてはならない（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1）。この設計は、次の理由でこの守りを保つ。

-   **出どころ:** 使い回す出力は、`origin/main` の起動スクリプトで `origin/main` のコミットからビルドした `decide` の出力である。作業ツリーのファイルには置かず、ツールの結果としてだけ読む。そのため、ブランチの変更がこの出力を書き換える経路はない。
-   **古い出力:** 値は「Merge gate」に着くたびと COVERAGE が決まるたびに消える（3.2）。`origin/main` のコミットと 4 つの値も比べる（3.3）。そのため、別の head・別の `origin/main`・別の LAST_REVIEWED で求めた `SKIP none` は使わない。
-   **要約による取り違え:** 文脈が圧縮されると、たとえば `SKIP own-fixes` が `SKIP` と縮められ、`SKIP none` と取り違えるおそれがある。条件 2 と条件 5 は、そうした要約から読んだ値を使わないことを求める（要件 AC-02）。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    T1["ブランチの変更が<br>判定を変える"]
    T2["別の head か origin/main の<br>SKIP none を使う"]
    T3["要約で縮められた結果を<br>SKIP none と読む"]
    D1["origin/main からビルドした<br>ツールの出力だけを使う"]
    D2["値を通過ごとに消し、<br>origin/main と 4 つの値を比べる"]
    D3["ターンの終わりと待ちを挟まず、<br>ツールの結果のまま残るときだけ使う"]
    GATE[("COVERAGE の ALL")]

    T1 -->|"防ぐ"| D1
    T2 -->|"防ぐ"| D2
    T3 -->|"防ぐ"| D3
    D1 --> GATE
    D2 --> GATE
    D3 --> GATE

    class T1,T2,T3 problem
    class D1,D2,D3 process
    class GATE data

    subgraph Legend["Legend"]
        L1["脅威"]
        L2["守り"]
        L3[("守る値")]
    end
    class L1 problem
    class L2 process
    class L3 data
```

図の矢印 T → D は「脅威 T を守り D が防ぐ」を、D → COVERAGE は「守り D を通った値だけが COVERAGE の `ALL` になる」を表す。

### 5.3. `review_system.md` の直す箇所（要件 AC-05、H-03）

| 箇所 | 今の記述 | 直す向き |
|---|---|---|
| 1.3 節の図のノード `COV`（`docs/dev/guides/review_system.md:318`） | 「記録から「見た」かの判定（coverage）」 | 同じ通過の `merge-gate` が `SKIP none` を返したときは、その結果を使うことをラベルに添える |
| 4.2 節の「どのコミットをレビューが見たか」（`:661`） | `coverage` をエスカレーションの判定の前に使う | 同じ通過の `merge-gate` が `SKIP none` を返したときは、その結果で代えることを添える |
| 4.2 節の「マージの前のクロスチェックが何を見るか」（`:664`） | マージの前のクロスチェックが何を見るかだけを書く | `SKIP none` のときは、同じ通過のエスカレーションがその結果を COVERAGE の `ALL` として使うことを 1 文足す |
| 4.3 節（`:670`） | 「判定のたびに」ツールをビルドして走らせる | ツールを呼ぶたびにビルドして走らせることと、使い回すのも同じ通過で `origin/main` からビルドしたツールの出力であることに直す |
| 3.6 節・1.3 節の箇条 | COVERAGE をどのモードが出すかに触れない | 直さない |

手順の細部（値の名前、条件の番号、行の番号）はガイドに写さない（`docs/dev/guides/review_system.md:6`）。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. エスカレーションの COVERAGE の決め方

図の矢印は、手順の進む向きを表す。新しく足す判断は、このタスクで足す手順の色で示す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    START["git fetch origin main"]
    HEADQ{"PR の head と<br>git rev-parse HEAD が等しいか"}
    L1{"1 行目<br>（git rev-parse --verify）が<br>成功したか"}
    REUSEQ{"使い回しの条件 1〜5 が<br>すべて成り立つか"}
    L23["2 行目と 3 行目<br>（coverage）"]
    EXIT3{"3 行目の終了コードは 3 か"}
    ALL[("COVERAGE: ALL")]
    OUT[("COVERAGE: 出力の 1 行目か PARTIAL")]
    PART[("COVERAGE: PARTIAL")]
    STOP["止まる"]
    CLEAR["MERGE_GATE_SKIP_NONE を消す"]

    START --> HEADQ
    HEADQ -->|"違う"| PART
    HEADQ -->|"等しい"| L1
    L1 -->|"失敗"| PART
    L1 -->|"成功"| REUSEQ
    REUSEQ -->|"成り立つ"| ALL
    REUSEQ -->|"成り立たない"| L23
    L23 --> EXIT3
    EXIT3 -->|"3"| STOP
    EXIT3 -->|"ほか"| OUT
    ALL --> CLEAR
    OUT --> CLEAR
    PART --> CLEAR

    class START,HEADQ,L1,L23,EXIT3,STOP,CLEAR process
    class REUSEQ newpkg
    class ALL,OUT,PART data

    subgraph Legend["Legend"]
        L91["今の手順"]
        L92["このタスクで足す判断"]
        L93[("COVERAGE の値")]
    end
    class L91 process
    class L92 newpkg
    class L93 data
```

-   `OUT` の読み方と、`merge-gate` の失敗による `PARTIAL` の規則は、今の文（`.claude/commands/runpr.md:950-960`）のままである。
-   `CLEAR` は、COVERAGE が決まった後に値を消すことを示す。`STOP` では `/runpr` が止まるので、値は使われない。

### 6.2. 1 回の `/runpr` の中の通過

| 通過 | `merge-gate` | 値 | エスカレーションの COVERAGE |
|---|---|---|---|
| 1 回目（未レビューの変更があり、ゲートはまだ走っていない） | `SKIP none` | 置く | 条件が成り立てば `ALL`、`coverage` を呼ばない |
| 1 回目 | `SKIP own-fixes` | 置かない | `coverage` を呼ぶ（`PARTIAL <n>` の一覧が必要） |
| 1 回目 | `REVIEW` か `WHOLE` | 置かない | ゲートが走り、push してステップ 3 の始めに戻る。この通過ではエスカレーションに進まない |
| ゲートが走った後の通過 | 呼ばない（`MERGE_GATE_DONE`） | ない | `coverage` を呼ぶ |
| ステップ 4 の各ラウンド | 呼ばない | ない | `coverage` を呼ぶ |

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

コードを変えないので、足す単体テストはない。`SKIP none` と `coverage` の `ALL` が同じ判定であることは、`merge-gate` の契約（`internal/decide/review_records.go:475-477`・`:490-492`）と、その既存のテストが受け持つ。

### 7.2. 文書のガードのテスト

-   `TestReviewRecordsCallSite`（`internal/devguard/review_records_test.go:170-191`）は、ステップ 3 に `coverage` と `merge-gate` の 3 行の呼び出しがあることを確かめる。`coverage` の 3 行は、使い回しが成り立たないときの今の手順として残る。そのため、テストを変えずに通る。
-   足すガードのテストはない。使い回しの条件は文で定める規則であり、`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」により、文の意味はテストで確かめない。

### 7.3. 受け入れ基準の確かめ方

| 受け入れ基準 | 確かめ方 |
|---|---|
| AC-01・AC-02・AC-03 | `manual`。PR のレビューで、ステップ 3 の文が 3.1〜3.3 の値と条件を定めているかを読む |
| AC-04 | `diff`。マージベースとの差分のファイルの一覧に、`cmd/decide`・`internal/decide`・`decide-launcher.sh` がないこと |
| AC-05 | `diff`。ファイルの一覧が `runpr.md`・`review_system.md`・タスク文書だけであることと、`runpr.md` の差分がステップ 3 の「Merge gate」の宣言と条件、「Escalation」の COVERAGE の項目に限られること。差分は小さいので、記録した差分の読み取りとする |
| AC-06 | `diff` と `manual`。上の `runpr.md` の差分で、今の規則の文が変わっていないことを読む |

確かめ方の細部（比べるパスと記録の形）は、`03_implementation_plan.md` で決める。

### 7.4. セキュリティのテスト

足さない。5.2 の守りは、AC-01・AC-02 の文と、`origin/main` からビルドする今の呼び出しの形（`TestDecideToolCallForm`、`internal/devguard/review_records_test.go:32`）が受け持つ。

## 8. 実装の優先順位 (Implementation Priorities)

PR は 1 本で、フェーズも 1 つである。`decide` を変えないので、ツールを先に `main` に入れる順序の制約はない（要件 4.4）。

1.  `runpr.md` のステップ 3 に、3.1 の値の宣言、`merge-gate` の項目の値を置く規則、「Escalation」の COVERAGE の使い回しの条件と値を消す規則を書く。
2.  `review_system.md` の 5.3 の 4 か所を直す。
3.  `make doc-guard` と `make test` を通し、AC-04〜AC-06 の差分を記録する。

## 9. 将来の拡張性 (Future Extensibility)

-   **次の 1 手を返すサブコマンド（#1384）:** ツールの中で次の 1 手を決めるようになれば、この使い回しはツールの中の関数の呼び出しに置き換わりうる。そのときは、本書の値と条件を `runpr.md` から外す。
-   **`merge-gate` の契約の変更:** `SKIP none` と `coverage` の `ALL` の対応を変えるタスクは、この使い回しの条件も確かめる（要件 5 章）。
-   **状態チェックと起動の形:** 状態チェックの回数の削減と、起動スクリプトの呼び出しを 1 回のコマンドにすることは、別の issue で扱う（要件 2.3）。

## 付録 A. 要件の受け入れ基準と設計の対応

| 受け入れ基準 | 設計 |
|---|---|
| AC-01 | 3.1、3.3 の条件 1〜4 と head の比べ |
| AC-02 | 3.3 の条件 5、成り立たないときと 1 行目の失敗の扱い、4.1 |
| AC-03 | 3.3 の「報告と要約」 |
| AC-04 | 2.2、7.3 |
| AC-05 | 2.2、3.2、5.3、7.3 |
| AC-06 | 1.1、3.3、3.4、4.1 |

## 付録 B. 設計への申し送り（design_handoff.md）の扱い

| 項目 | 扱い |
|---|---|
| H-01 | 採った。値は `SKIP none` のときだけ置き、`merge-gate` の結果を写さず、ツールの結果を指す印とした（1.2、3.1、3.2）。申し送りの案（呼ぶたびにすべての結果を持つ）とは、持つ結果の範囲だけが違う |
| H-02 | 採った。申し送りの案のとおり、後の `SKIP none` で失敗の記録が消える読み方が今の規則の読み方であることを確かめ、そのうえで AC-01 を当てはめる（1.2、3.4） |
| H-03 | 採った。申し送りの案の 4.2 節の 1 文に加え、1.3 節の図、4.2 節の `coverage` の項目、4.3 節を直す（1.2、5.3） |
