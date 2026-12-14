# アーキテクチャ設計書：/runpr が `merge-gate` の `SKIP none` から COVERAGE を読み、`coverage` の呼び出しを省く

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-14 |
| Review date | 2026-12-15 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）の F-001・F-002 を、`runpr.md` のどの箇所に、どの値と条件で書くかを定める。変えるのは、`.claude/commands/runpr.md` のステップ 3 と、`docs/dev/guides/review_system.md` の記述だけである。判定のツール `decide` とその起動スクリプトは変えない（要件 AC-04）。行番号の引用は、コミット `aad21b80` の時点のものである。

本書で使う「通過」は、ステップ 3 の「Merge gate」の項目に着いてから、続く「Escalation」の項目を出るまでの、1 回の流れを指す。途中でステップ 3 の始めに戻るか、`/runpr` が止まったときも、そこで通過は終わる。`runpr.md` では「one pass through step 3」と書くことにする。

### 1.1. 設計原則

-   **判定はツールの出力からだけ決まる:** COVERAGE の `ALL` は、今と同じく、`origin/main` からビルドした判定のツールの出力から決まる。違うのは、その出力が新しい `coverage` の呼び出しではなく、同じ通過の中で呼んだ `merge-gate` の出力であることだけである。`merge-gate` の契約は、`SKIP none` を「`coverage` なら `ALL` を出す」と定めている（`internal/decide/review_records.go:475-477`）。また、`coverage` と `merge-gate` の 2 つのモードは、「見たと分からないコミット」を 1 つの関数で判定する（`internal/decide/review_records.go:489-491`、`internal/decide/merge_gate.go:59-63`）。`runpr.md` はこの契約を写さずに指す（要件 4.5）。
-   **確かめられないときは今の手順に倒す:** 使い回しの条件のどれかが成り立たないとき、または確かめるための値がツールの結果として一字一句そのまま残っていないときは、今の COVERAGE の手順をそのまま走らせる（要件 AC-02・4.3）。使い回しは、今の手順の途中に差し込む近道であり、今の手順を置き換えない。
-   **使い回しは 1 つの通過の中で閉じる:** 使い回すための値は、`merge-gate` を呼んだ通過の「Escalation」でだけ使い、「Merge gate」に着いたとき、「Escalation」を出るとき、文脈が圧縮されたとき（要約から続けたセッションを含む）に消す。ステップ 4 の求め直しと、ステップ 4 からステップ 3 への戻りの記述は変えない（要件 AC-05）。値の消し方だけで、ステップ 4 では値を使えないようにし、ステップ 3 への戻りでは、戻った流れが `merge-gate` を呼び直して `SKIP none` を得ない限り値を使えないようにする（3.2）。
-   **今の規則を変えない:** `SKIP none`・`SKIP own-fixes`・`REVIEW`・`WHOLE` の読み方、COVERAGE の読み方と推奨への写し方、失敗と head の不一致の扱い、終了コード `3` での停止は変えない（要件 AC-06）。

### 1.2. 設計の際に決めたこと（2026-12-14）

**人に問うて決めたこと:** なし。設計への申し送り（[design_handoff.md](design_handoff.md)）の 3 項目（H-01〜H-03）は、要件と今の `runpr.md` の文から 1 つを選べたので、人には問わず、下の「本書の中で決めたこと」に理由とともに記録する。H-02 だけは、今の規則にほかの読み方がありうる（その項目に書く）。今の規則の文が手がかりを MERGE_GATE_RESULT と名指ししていることから 1 つを選んだが、PR のレビューで確かめてもらう点として PR の説明に挙げる。Claude Code では見えないコマンドの承認の問いを条件 2 で数えられない危険を受け入れたこと（7.6）も、人に問わずに決めたので、同じく PR のレビューで確かめてもらう点とする。

**本書の中で決めたこと:** 次は、要件と今の手順から 1 つに定まるか、影響がこのタスクの中で閉じるので、人に問わずに決めた。どれも ADR の対象でない。

-   **使い回すための値（H-01）:** 実行ごとの値 `COVERAGE_REUSE` を、ステップ 3 の「Merge gate」の冒頭の宣言（`.claude/commands/runpr.md:838-841`）に足す。この値は、この通過の `merge-gate` の呼び出しが終了コード `0` で `SKIP none` の 1 行だけを出し、その結果を COVERAGE に使ってよいことを示し、その呼び出しを指す。それ以外の結果では値を置かない（3.1）。
    -   理由: 使い回すのは `SKIP none` だけなので、ほかの結果を持っても使い道がない。申し送りの案は、`merge-gate` を呼ぶたびに結果を保持するものだった。しかし、使わない結果まで保持すると、保持した値がどの結果かを読み分ける規則が増える。値は呼び出しを指す印であり、比べる値はツールの結果から読む（要件 AC-02）。そのため、`COVERAGE_REUSE` に呼び出しの中身を写さない。名前は、出力の語（`SKIP none`）ではなく、使い道（COVERAGE への使い回し）を表すものにした。
    -   MERGE_GATE_RESULT を使わない理由: MERGE_GATE_RESULT も `SKIP none` の理由を持つ（`.claude/commands/runpr.md:871-872`）。しかし、MERGE_GATE_RESULT はステップ 4 の要約まで残る（`.claude/commands/runpr.md:1462-1469`）。通過の中だけで効く値をそこに重ねると、ステップ 4 の求め直しが、残った `SKIP none` を使い回してよい印と読み違えうる。そのため、寿命の違う別の値にし、条件の文に「MERGE_GATE_RESULT の `SKIP none` は使い回しの印にならない」と書く（3.3 の条件 1）。
    -   採らなかった案: 呼び出しの結果を scratchpad のファイルに書いて持つ案。ファイルは会話の要約を経ずに残るので、文脈の圧縮にも強い。しかし、ターンの終わりや人の答えの待ちを挟んでも残るので、要件 AC-01 の 1 つ目の条件を、ファイルの有無では確かめられない。消し忘れたファイルを別の通過が読むおそれもある。要件 4.2 も、使う出力を同じ通過の中のツールの結果に限っている。
-   **値を消す時点（H-01）:** `COVERAGE_REUSE` は、実行の始めには置かれていない。次のどれでも消す（3.2）。
    -   「Merge gate」に着いたとき（条件を調べる前）。
    -   「Escalation」の項目を出るとき（COVERAGE を決めたかどうか、「Escalation」を飛ばしたかどうかによらない）。
    -   文脈が圧縮されたとき、または要約から続けたセッション。要約が値を「置かれている」と書いていても、置かれていないとする。
    -   理由: 「Merge gate」に着くたびに消せば、`MERGE_GATE_DONE` が置かれて `merge-gate` を呼ばない通過で、前の通過の値が残らない。「Escalation」を出るときに消せば、ステップ 4 の要約の求め直し（`.claude/commands/runpr.md:1436-1446`）は、値のない状態で COVERAGE を求める。「Escalation」に入る条件が成り立たずに COVERAGE を決めなかった通過でも同じである。圧縮で消すのは、`COVERAGE_REUSE` が置かれたという印は要約に残りやすいが、それが指すツールの結果は残らないためである。これは状態チェックの「Lost context」の扱い（`.claude/commands/_lib/decide-tool.md:176-179`）と同じ考え方である。この 3 つの消し方により、ステップ 4 とステップ 3 への戻りの記述を変えなくても、ステップ 4 では今のとおり `coverage` を呼ぶ。ステップ 3 への戻りでも、戻った流れが `merge-gate` を呼び直して `SKIP none` を得ない限り、今のとおり `coverage` を呼ぶ（要件 AC-05）。
-   **使い回しの条件を書く箇所（H-01）:** 条件は、ステップ 3 の「Escalation」の COVERAGE の項目に書く。`git fetch origin main` と、PR の head と `git rev-parse HEAD` の比べは、今のとおり先に行う。head が違えば、今のとおり `PARTIAL` とする。そのあと、今の手順の 3 行の呼び出し（1 行目は `origin/main` を解決する `git rev-parse --verify`、2 行目は起動スクリプトの取り出し、3 行目は `coverage` の実行。`.claude/commands/runpr.md:937-939`）の 1 行目を走らせ、3.3 の条件 1〜5 がすべて成り立てば、2 行目と 3 行目を走らせずに COVERAGE を `ALL` とする（3.3）。条件の文は、使い回しが正しい理由として、`internal/decide/review_records.go` の冒頭の注記の `merge-gate` モードの契約を指す（要件 4.5）。
    -   理由: 比べに使う `origin/main` のコミットは、取り直した後の 1 行目の出力だからである。条件を今の手順の途中に差し込むので、head の比べ・1 行目の失敗・終了コード `3` の規則は、今の文のまま残る（要件 AC-06）。ステップ 4 は COVERAGE の求め方をこの項目に任せている（`.claude/commands/runpr.md:1436-1446`）。それでも、値がないので使い回しは起こらない（上の項目）。読み手が気づけるように、条件の文には「ステップ 4 の求め直しと、ステップ 3 への戻りでは、その通過で `merge-gate` を呼び直さない限り値がない」ことを添える。
-   **前の失敗と後の `SKIP none`（H-02）:** 前の通過で `merge-gate` が失敗し、後の通過の呼び出しが `SKIP none` を返したときは、要件 AC-01 を当てはめる。前の失敗による `PARTIAL` の規則（`.claude/commands/runpr.md:955-960`）は、この場合には当たらない。この読み方は、`runpr.md` の条件の文にも書く（3.4）。
    -   理由: 今の規則は「この実行で、ゲートが最後に判定してから、ゲートの判定が失敗した」ときに COVERAGE を `PARTIAL` とし、その手がかりを MERGE_GATE_RESULT に置く（`.claude/commands/runpr.md:955-960`）。MERGE_GATE_RESULT は、`MERGE_GATE_DONE` が置かれていない限り、通過のたびに書き直される。条件が成り立たなければその理由を置き（`.claude/commands/runpr.md:842-843`）、`SKIP none` ならその理由を置く（`.claude/commands/runpr.md:871-872`）。そのため、後の通過で `SKIP none` を返せば、MERGE_GATE_RESULT は失敗を示さない。今の手順でも、このとき `coverage` が呼ばれ、その出力で COVERAGE が決まる。これは申し送りの案の読み方であり、今の規則と食い違わない。1 つの通過では `merge-gate` の結果を多くても 1 つしか読まないので、同じ通過の中で失敗と `SKIP none` が並ぶことはない（Antigravity でサンドボックスに拒まれて昇格して走らせ直した呼び出しは、走らせ直した側の結果だけを読む）。
    -   `runpr.md` に書く理由: 「ゲートが最後に判定してから」を「ゲートが最後に走ってから（`MERGE_GATE_DONE`）」と読むこともできる。ただし、今の規則の文は手がかりとして MERGE_GATE_RESULT を括弧で名指ししており（`.claude/commands/runpr.md:957-958`）、`MERGE_GATE_DONE` には触れない。そのため、本書は MERGE_GATE_RESULT による読み方をとる。`MERGE_GATE_DONE` による読み方をとると、今の手順が `PARTIAL` とするところを、使い回しが `ALL` とすることになる。使い回しの経路では 3 行目を走らせないので、「この呼び出しが何を出しても」という今の文も手がかりにならない。そのため、失敗の規則が先に立つこと（MERGE_GATE_RESULT が失敗を示せば、使い回しを考えずに `PARTIAL`）を、条件の文に書く。
-   **`review_system.md` で直す記述（H-03）:** 1.3 節の図の「記録から「見た」かの判定」のノードのラベル、4.2 節の「どのコミットをレビューが見たか」と「マージの前のクロスチェックが何を見るか」の項目、4.3 節の「判定のたびに」の文を直す。3.6 節と 1.3 節の箇条は直さない（5.3 の表）。
    -   理由: [ADR-0013](../../dev/adr/0013-review-setup.md) の決定 2 は、判定のツール `decide` が決めることを、全体像の水準の事実に数える。上の 4 か所は、エスカレーションの COVERAGE を「いつも `coverage` が決める」「判定のたびにツールを走らせる」と読める。変更の後は、同じ通過の `merge-gate` の `SKIP none` も COVERAGE を決めるので、そのままでは正しくない。3.6 節と 1.3 節の箇条は、COVERAGE をどのモードが出すかに触れないので、変更の後も正しい。
-   **`_lib/local-cli-review.md` の記述:** 直さない。`.claude/commands/_lib/local-cli-review.md:288-290` は、`runpr.md` のステップ 3 が見た範囲の行を `coverage` のモードで読むと書く。変更の後も、`SKIP none` は `coverage` と同じ関数の判定であり、使い回しが成り立たないときは `coverage` を呼ぶ。そのため、この記述は正しいままである。7.4 の AC-05 の確かめ方も、変わるファイルを `runpr.md`・`review_system.md`・タスク文書に限る。
-   **ID の比べ（3.3 の条件 3・4）:** 40 桁のコミットの ID が等しいかは、エージェントがツールの結果を読んで比べる。比べのためのコマンドは足さない。
    -   理由: 今の手順も、PR の head と `git rev-parse HEAD` の比べ（`.claude/commands/runpr.md:926-929`）や、`review-begin` の `head` と `merge-gate` に渡した `<HEAD>` の比べ（`.claude/commands/runpr.md:884-886`）を、エージェントの読み取りで行っている。比べのコマンドを足すと、このタスクが減らそうとする往復が 1 つ増える。
    -   受け入れる危険: `origin/main` が通過の中の数秒で動き、しかもエージェントが違う ID を等しいと読み誤ったときは、古い `origin/main` からビルドしたツールの判定（数えるクロスチェックの記録の規則を含む）を使うことになる。どちらもまれなので、この危険を受け入れる。PR のレビューで確かめてもらう点として PR の説明に挙げる。

**ADR の変更:** なし。要件の「ADR の判断」のとおり、`decide` とその契約も、COVERAGE を判定のツールの出力から決めること（[ADR-0013](../../dev/adr/0013-review-setup.md) の決定）も変えない。上の判断はどれも `runpr.md` のステップ 3 の中で閉じる。

### 1.3. 概念モデル

エスカレーションの COVERAGE は、使い回しの条件がすべて成り立てば `merge-gate` の `SKIP none` から決まり、そうでなければ今の手順で決まる。図の実線の矢印 A → B は「A の値から B が決まる」を、点線の矢印 A -.-> B は「A が成り立たないとき、B に進む」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    GATECALL[("merge-gate の呼び出し")]
    MARK[("COVERAGE_REUSE")]
    ESCVAL[("エスカレーションの値")]
    REUSE["使い回しの条件"]
    NOW["今の COVERAGE の手順"]
    COV[("COVERAGE")]

    GATECALL --> MARK
    MARK --> REUSE
    GATECALL --> REUSE
    ESCVAL --> REUSE
    REUSE -->|"すべて成り立つ: ALL"| COV
    REUSE -.->|"どれかが成り立たないか、<br>確かめられない"| NOW
    ESCVAL --> NOW
    NOW --> COV

    class GATECALL,ESCVAL,COV data
    class NOW process
    class MARK,REUSE enhanced

    subgraph Legend["Legend"]
        L1[("今もある値")]
        L2["今の手順"]
        L3["このタスクで足す値と手順"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

`COVERAGE_REUSE` は値だが、このタスクで足すものなので、足す手順と同じ色で塗る。

-   **`merge-gate` の呼び出し:** ステップ 3 の「Merge gate」の条件の最後に呼ぶ（`.claude/commands/runpr.md:862-877`）。起動スクリプトに渡した `origin/main` のコミット、4 つの値（LAST_REVIEWED・HEAD・PLAN・SIDE）、終了コード、出力が、ツールの結果として会話に残る。
-   **`COVERAGE_REUSE`:** その呼び出しが `SKIP none` だけを出し、COVERAGE に使ってよいことを示す実行ごとの値である（3.1）。
-   **エスカレーションの値:** 取り直した `origin/main` のコミット、`coverage` に渡すはずの 4 つの値、PR の head、`git rev-parse HEAD` である。
-   **使い回しの条件:** 3.3 の条件 1〜5 である。
-   **今の COVERAGE の手順:** `.claude/commands/runpr.md:926-967` の手順で、`coverage` の呼び出しを含む。使い回しが成り立たないときは、これをそのまま走らせる。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

変えるのは手順の文書だけである。判定のツールと、それを呼ぶほかの手順は変えない。図の矢印 A → B は、「A が B を読むか呼ぶ」を表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    RUNPR[("runpr.md のステップ 3")]
    STEP4[("runpr.md のステップ 4")]
    GUIDE[("review_system.md")]
    DTOOL[("_lib/decide-tool.md")]
    LAUNCH["decide-launcher.sh<br>（origin/main の版）"]
    DECIDE["decide"]

    RUNPR -->|"merge-gate と coverage"| LAUNCH
    LAUNCH --> DECIDE
    STEP4 -->|"COVERAGE の求め方"| RUNPR
    RUNPR -->|"呼び方"| DTOOL
    GUIDE -->|"全体像として要約する"| RUNPR

    class RUNPR,GUIDE enhanced
    class STEP4,DTOOL data
    class LAUNCH,DECIDE process

    subgraph Legend["Legend"]
        L1[("このタスクで変える文書")]
        L2[("変えない文書")]
        L3["変えないツール"]
    end
    class L1 enhanced
    class L2 data
    class L3 process
```

文書はどれも円筒で示し、変える文書は、凡例の「このタスクで変える文書」の色で塗る。

### 2.2. コンポーネントの配置

| ファイル | 変更 | 内容 |
|---|---|---|
| `.claude/commands/runpr.md` | 変える | ステップ 3 の「Merge gate」の冒頭の値の宣言に、`COVERAGE_REUSE` と、それを置かない時点・消す時点（実行の始め、「Merge gate」に着いたとき、「Escalation」を出るとき、文脈の圧縮）を足す。「Merge gate」の条件のうち `merge-gate` を呼ぶ項目に、値を置く規則を足す。「Escalation」の COVERAGE の項目に、使い回しの条件 1〜5、`merge-gate` の契約への参照、失敗の規則が先に立つこと、ステップ 4 では値がないこと、戻りでは、戻った流れが `merge-gate` を呼び直して `SKIP none` を得ない限り値がないことを足す（3 章）。 |
| `docs/dev/guides/review_system.md` | 変える | 1.3 節の図のノードのラベル、4.2 節の 2 項目、4.3 節の 1 文（5.3）。 |
| `cmd/decide`・`internal/decide`・`.claude/commands/_lib/decide-launcher.sh` | 変えない | 要件 AC-04。 |
| `.claude/commands/_lib/cross-check-review.md`・`_lib/pr-review-escalation.md`・`_lib/decide-tool.md`・`_lib/local-cli-review.md` | 変えない | 要件 AC-05。`_lib/local-cli-review.md` の記述が正しいままである理由は 1.2 にある。 |
| `internal/devguard/review_records_test.go` | 変えない | `TestReviewRecordsCallSite`（`:170-191`）は、ステップ 3 の `coverage` と `merge-gate` の 3 行の呼び出しがあることを確かめる。`coverage` の 3 行は今の手順として残るので、このテストは変わらず通る（7.2）。 |

### 2.3. データの流れ

1 つの通過の中で、`merge-gate` が `SKIP none` を返したときの流れを示す。

```mermaid
sequenceDiagram
    participant R as /runpr（ステップ 3）
    participant G as git と gh
    participant L as 起動スクリプトと decide

    Note over R: Merge gate に着く。COVERAGE_REUSE を消す
    R->>G: git fetch origin main、PR の head、git rev-parse HEAD
    R->>G: git rev-parse --verify origin/main（コミット M1）
    R->>L: review-records merge-gate LR H P S（M1 からビルド）
    L-->>R: 終了コード 0、SKIP none
    Note over R: MERGE_GATE_RESULT に理由を置き、<br>COVERAGE_REUSE を置く
    Note over R: Escalation の COVERAGE
    R->>G: git fetch origin main
    R->>G: PR の head と git rev-parse HEAD を比べる
    R->>G: git rev-parse --verify origin/main（コミット M2）
    alt 3.3 の条件 1〜5 がすべて成り立つ
        Note over R: COVERAGE は ALL。2 行目と 3 行目を走らせない
    else どれかが成り立たないか、確かめられない
        R->>L: review-records coverage LR H P S（M2 からビルド）
        L-->>R: ALL か PARTIAL n か失敗
    end
    Note over R: Escalation を出るときに COVERAGE_REUSE を消す
```

LR・H・P・S は、LAST_REVIEWED・HEAD・PLAN・SIDE である。条件 4 は M1 と M2 が等しいことである。

## 3. コンポーネント設計 (Component Design)

### 3.1. 実行ごとの値 `COVERAGE_REUSE`（要件 AC-01・AC-02、H-01）

`runpr.md` は実行ごとの値に名前を付けて扱う（`MERGE_GATE_DONE`・`MERGE_GATE_RESULT`。`.claude/commands/runpr.md:838-841`）。同じ形で 1 つ足す。

| 項目 | 内容 |
|---|---|
| 名前 | `COVERAGE_REUSE` |
| 宣言する箇所 | ステップ 3 の「Merge gate」の冒頭（`MERGE_GATE_DONE` と `MERGE_GATE_RESULT` の宣言の隣）。置かない時点と消す時点も、この宣言の文に書く |
| 意味 | この通過の `merge-gate` の呼び出しが、終了コード `0` で、`SKIP none` の 1 行だけを出したので、その結果を COVERAGE に使ってよいこと。その呼び出しの 2 行目と 3 行目で起動スクリプトに渡した `origin/main` のコミットと、3 行目に渡した LAST_REVIEWED・HEAD・PLAN・SIDE は、その呼び出しのツールの結果（コマンドの行と出力）から読む |
| 置く時点 | 「Merge gate」の条件で `merge-gate` を呼び、上の意味の結果だったとき |
| 置かない場合 | `SKIP own-fixes`・`REVIEW`・`WHOLE`・失敗・形の違う出力・終了コード `3`、および `merge-gate` を呼ばなかった通過 |
| 消す時点 | 「Merge gate」に着いたとき（条件を調べる前）、「Escalation」の項目を出るとき（COVERAGE を決めたか、「Escalation」を飛ばしたかによらない）、文脈が圧縮されたとき |
| 実行の始め、要約から続けたセッション | 置かれていない。要約が値を「置かれている」と書いていても、置かれていないとする |

値は会話の中の印であり、ファイルには書かない。比べる値（`origin/main` のコミット、4 つの値、出力）は、`COVERAGE_REUSE` に写さず、その呼び出しのツールの結果から読む。そのため、文脈が圧縮されて結果がそのまま残っていなければ、値が置かれていても使えない（3.3 の条件 5）。

### 3.2. 値の寿命と、使い回しが起こらない箇所（要件 AC-05、H-01）

値は「Merge gate」に着いたときに消え、その通過の `merge-gate` が `SKIP none` を返したときだけ置かれ、「Escalation」を出るときに消える。そのため、使い回しが起こるのは、`merge-gate` を呼んだ通過の「Escalation」だけである。ほかの箇所は、記述を変えずに、値のない状態で今のとおり `coverage` を呼ぶ。

| 箇所 | 値があるか | COVERAGE の求め方 |
|---|---|---|
| ステップ 3 の、`merge-gate` が `SKIP none` を返した通過の「Escalation」 | ある | 3.3 の条件がすべて成り立てば `ALL`。そうでなければ今の手順 |
| ステップ 3 の、`merge-gate` を呼ばなかった通過（`MERGE_GATE_DONE` が置かれている、head が違う、未レビューの変更がない、など） | ない（「Merge gate」に着いたときに消える） | 今の手順 |
| ステップ 3 の、マージの前のクロスチェックの入力を作れずに「Escalation」に進んだ通過（`.claude/commands/runpr.md:898-900`） | ない（`REVIEW` か `WHOLE` では置かない） | 判定の失敗として `PARTIAL`（`.claude/commands/runpr.md:955-960`） |
| ステップ 4 の要約の、ラウンドごとの求め直し（`.claude/commands/runpr.md:1436-1446`） | ない（「Escalation」を出るときに消える） | 今の手順 |
| 手動の PR レビューの状態が変わった後や、依頼した PR レビューが終わった後の、ステップ 3 への戻り（`.claude/commands/runpr.md:1064-1070`・`:1699-1706`） | 戻りの流れが「Merge gate」を通り、そこで `merge-gate` が `SKIP none` を返したときだけある | 値があれば表の最初の行と同じ。なければ今の手順 |

戻りの記述は「Escalation/COVERAGE」を走らせ直すとだけ書き、「Merge gate」に触れない。戻りの流れが「Merge gate」を通らずに「Escalation」に進んでも、値は前の「Escalation」を出るときに消えているので、使い回しは起こらない。安全が保たれるのは、「Merge gate」を通るからではなく、この消し方のためである。

ステップ 4 は COVERAGE の求め方を「Escalation」に任せているので、その手順の中の使い回しの条件も読むことになる。ただし、そこでは値がないので、条件 1 が成り立たない。条件の文にこのことを添え、ステップ 4 では使わないことを読み取れるようにする（1.2）。

### 3.3. 使い回しの条件（要件 AC-01・AC-02・AC-03）

「Escalation」の COVERAGE の項目は、今の手順の順に進める。PR の head と `git rev-parse HEAD` が等しく（要件 AC-01 の 4 つ目）、1 行目の `git rev-parse --verify` が成功した後、2 行目の前で次の条件を調べる。すべて成り立てば COVERAGE を `ALL` とし、2 行目と 3 行目を走らせない。

| # | 条件 | 要件 |
|---|---|---|
| 1 | `COVERAGE_REUSE` が置かれている。MERGE_GATE_RESULT が `SKIP none` の理由を持つことは、この条件を満たさない | AC-01 の 1 つ目 |
| 2 | その `merge-gate` の呼び出しから今までに、ターンの終わりも、人の答えの待ちもない | AC-01 の 1 つ目 |
| 3 | その呼び出しに渡した LAST_REVIEWED・HEAD・PLAN・SIDE が、このエスカレーションが `coverage` に渡すはずの値とそれぞれ等しい | AC-01 の 2 つ目 |
| 4 | その呼び出しの 2 行目と 3 行目で起動スクリプトに渡した `origin/main` のコミットが、このエスカレーションの 1 行目が出したコミットと等しい | AC-01 の 3 つ目 |
| 5 | 条件 1〜4 を確かめる値（その呼び出しの 2 行目と 3 行目のコマンドの行、3 行目の終了コードと出力、このエスカレーションの 1 行目の出力）が、この通過のツールの結果として一字一句そのまま残っている。会話の要約から読んだ値は、残っているとしない | AC-02 |

-   **前提の比べ:** PR の head と `git rev-parse HEAD` の比べは、今の手順が 1 行目の前に行い、違えば判定を呼ばずに COVERAGE を `PARTIAL` とする（`.claude/commands/runpr.md:926-930`）。使い回しの条件を調べるのは、この比べで等しかったときだけである。
-   **条件 2 の数え方:** 起点は、`merge-gate` の呼び出しの 1 行目を走らせた時点である（要件 AC-01 の「その間」）。起点の後に応答を終えてセッションが再開したときは、`merge-gate` の呼び出しそのものを待った場合を含め、ターンの終わりに数える。同じ応答の中でハーネスが返すコマンドの完了の知らせは、ターンの終わりに数えない。人の答えの待ちには、手順が人に問う問いのほか、セッションが見ることのできるコマンドの承認の問いを含める。Antigravity では、起点の後に昇格したコマンド（`BypassSandbox: true`）を走らせたことを、承認の問いが出たかによらず、人の答えの待ちに数える（7.6）。数え方が分からないときは、成り立たないとする。
-   **失敗の規則が先に立つ:** MERGE_GATE_RESULT が、この実行で、「ゲートが最後に判定してから」（今の規則の文）判定が失敗したことを示すときは、使い回しを考えない。今の手順のとおり 1 行目から 3 行目を走らせ（1 行目が失敗すれば判定を呼ばずに `PARTIAL`、3 行目が終了コード `3` なら止まる）、出力によらず COVERAGE を `PARTIAL` とする（`.claude/commands/runpr.md:948-960`）。この通過の `merge-gate` が `SKIP none` を返したときは、MERGE_GATE_RESULT がその理由に書き直されているので、失敗を示さない（3.4）。
-   **1 行目の失敗:** 今の手順のとおり COVERAGE を `PARTIAL` とする（要件 AC-02）。比べる値がないので、使い回しの条件は調べない。
-   **成り立たないとき:** 今の手順のとおり 2 行目と 3 行目を走らせる。終了コード `3` での停止と出力の読み方も、今の文のままである（要件 AC-06）。
-   **報告と要約:** `ALL` を、`coverage` が `ALL` を出したときと同じに扱う。ステップ 4 の要約のために残す「出力の 1 行目」は `ALL` とし、出どころは示さない（要件 AC-03）。推奨の規則（`.claude/commands/runpr.md:967-992`）は、COVERAGE の値だけを読むので変わらない。
-   **4 つの値の比べ:** `merge-gate` の呼び出しの値は、今の手順でも「Escalation が `coverage` に渡す値」として作る（`.claude/commands/runpr.md:871`）。そのため、同じ通過の中では、ふつうは等しい。比べるのは、HEAD や LAST_REVIEWED を読み直した結果が変わる場合に、別の値の `SKIP none` を使わないためである。

### 3.4. `merge-gate` の失敗の規則との関係（要件 AC-06、H-02）

`merge-gate` の失敗は、終了コード `0` の `SKIP none` ではないので、値を置かない（3.1）。そのため、失敗した通過では使い回しは起こらず、今の規則のとおり COVERAGE は `PARTIAL` になる。

前の通過で失敗し、後の通過で `SKIP none` を返したときは、1.2 の H-02 の項目のとおり、MERGE_GATE_RESULT が `SKIP none` の理由に書き直される。そのため、前の失敗による `PARTIAL` の規則（`.claude/commands/runpr.md:955-960`）は当たらず、3.3 の条件で COVERAGE が決まる。今の手順でも、この場合は `coverage` の出力で COVERAGE が決まるので、規則の読み方は変わらない。`runpr.md` の条件の文は、この読み方と、失敗の規則が使い回しより先に立つことを書く（3.3 の「失敗の規則が先に立つ」）。

### 3.5. 型と値の概略

コードは変えないので、新しい型やエラーの型はない。足す値は 3.1 の `COVERAGE_REUSE` だけである。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 失敗と停止の扱い

新しい失敗の種類は足さない。使い回しの条件を調べる途中で起こりうることは、どれも今の規則で扱う。

| 起きたこと | 扱い | 今と同じか |
|---|---|---|
| PR の head と `git rev-parse HEAD` が違う | COVERAGE は `PARTIAL`。判定を呼ばない | 同じ |
| 1 行目（`git rev-parse --verify`）が失敗する | COVERAGE は `PARTIAL` | 同じ |
| 条件 1〜5 のどれかが成り立たない | 2 行目と 3 行目を走らせ、その結果で COVERAGE を決める | 同じ（今の手順をそのまま走らせる） |
| 3 行目が終了コード `3` を返す | 止まる（`.claude/commands/_lib/decide-tool.md` の「A build failure」） | 同じ |
| この実行の `merge-gate` の判定が、MERGE_GATE_RESULT のとおり失敗している | COVERAGE は `PARTIAL` | 同じ（失敗では値が置かれず、失敗の規則が先に立つ） |
| 文脈が圧縮された | 値は消え、今の手順で COVERAGE を求める | 同じ |

### 4.2. 今と結果が違いうる場合と、ステップ 4 の求め直し

要件 2.1 のとおり、条件がすべて成り立つときは、`merge-gate` と省いた `coverage` のあいだ（同じ通過の中の数秒）に起きたことの影響で、ステップ 3 の COVERAGE が今と違うことがある。

-   今なら `coverage` が一時的な理由で失敗して `PARTIAL` になる場合に、`ALL` になる。
-   今なら `coverage` の起動スクリプトが終了コード `3` を返して止まる場合に、止まらずに進む。
-   ref・オブジェクトのデータベース・`info/attributes`・git の設定がそのあいだに変わった場合に、今なら `PARTIAL` になりうるところが `ALL` になる。

どれも、同じ `origin/main` のコミットからビルドしたツールが、同じ 4 つの値に対して数秒前に出した判定を使う結果である。要件はこれを受け入れている。

`runpr.md` の文では、ステップ 4 の要約は、最初のラウンドを含むラウンドごとに、COVERAGE を今の手順で求め直す（`.claude/commands/runpr.md:1436-1446`）。文のとおりに進めば、使い回した通過の後も、マージの質問の前に `coverage` が 1 回呼ばれる。ただし、要件の数え直し（1 回の実行あたり `coverage` が約 1.2 回）からは、エージェントが最初のラウンドでいつもそうしているとは確かめられない。そのため、次の 2 点は、文のとおりに求め直したときに限る。

-   上の 2 つ目の場合は、ステップ 4 の呼び出しが同じビルドの失敗に当たり、そこで止まる。
-   使い回しの `ALL` とステップ 4 の求め直しが食い違えば、要約の 4 行目（ステップ 3 の推奨。例：`推奨: マージ`）と、ステップ 4 の要約の種類 13 の前半（ステップ 4 の求め直し。例：`記録で判定 未 <n> 件`）が食い違って見える。推奨を head が変わったときだけ決め直す今の規則（`.claude/commands/runpr.md:917-925`）は変えない。この食い違いは、人がマージの質問で読める手がかりになる。今の手順でも、ステップ 3 とステップ 4 の 2 回の `coverage` の呼び出しのあいだに同じ食い違いは起こりうる。

### 4.3. 報告の文

新しい報告の文は足さない。COVERAGE の報告は、今の「Escalation」の報告（`.claude/commands/runpr.md:994-1004`）のままである。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. `docs/dev/security.md`

N/A。外部のコマンド（`yt-dlp`）・API キー・キャッシュ・LLM API・記事に埋め込む信頼できないテキストのどれにも触れない（要件 4.2）。

### 5.2. 開発ツールの信頼境界

レビューの関門の判定は、ブランチのコードで変えられてはならない（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 1）。この設計は、次の理由でこの守りを保つ。

-   **出どころ:** 使い回す出力は、`origin/main` の起動スクリプトで `origin/main` のコミットからビルドした `decide` の出力である。作業ツリーのファイルには置かず、ツールの結果としてだけ読む。そのため、ブランチの変更がこの出力を書き換える経路はない。
-   **古い出力:** 値は「Merge gate」に着くたびと「Escalation」を出るたびに消える（3.2）。`origin/main` のコミットと 4 つの値も比べる（3.3）。そのため、別の head・別の `origin/main`・別の LAST_REVIEWED で求めた `SKIP none` は使わない。
-   **要約による取り違え:** 文脈が圧縮されると、たとえば `SKIP own-fixes` が `SKIP` と縮められ、`SKIP none` と取り違えられるおそれがある。圧縮で値を消すこと（3.1）、条件 2、条件 5 は、そうした要約から読んだ値を使わないための仕組みである（要件 AC-02）。
-   **残る危険:** 条件 2 と条件 5、および ID の比べ（条件 3・4）は、エージェント自身が判断する。機械的には確かめない。誤って使い回しても、推奨が `マージ` に倒れうるのは、`.claude/commands/_lib/pr-review-escalation.md` の判定が `request`（基準 4 を含まない）で、COVERAGE を読む規則 3 に当たるときだけである（`.claude/commands/runpr.md:985-986`）。人はマージの質問で PR レビューの依頼を選べ、ステップ 4 の求め直し（4.2）も、文のとおりに走れば食い違いを示す。また、これらの守りは `runpr.md` の文であり、文脈の圧縮でその文そのものが文脈から落ちれば効かない。ハーネスが圧縮の後にコマンドの定義を一字一句戻すかは、リポジトリの文書からは確かめられない。この危険は、`runpr.md` のほかの規則にも共通するものとして受け入れる。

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
    D3["圧縮で値を消し、待ちを挟まず、<br>ツールの結果のまま残るときだけ使う"]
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

図の矢印 T → D は「守り D が脅威 T を防ぐ」を、D → COVERAGE は「守り D を通った値だけが COVERAGE の `ALL` になる」を表す。

### 5.3. `review_system.md` の直す箇所（要件 AC-05、H-03）

| 箇所 | 今の記述 | 直す向き |
|---|---|---|
| 1.3 節の図のノード `COV`（`docs/dev/guides/review_system.md:318`） | 「記録から「見た」かの判定（coverage）」 | 同じ通過の `merge-gate` が `SKIP none` を返し、使い回しの条件を満たすときは、その結果を使うことをラベルに添える（下の限定を参照） |
| 4.2 節の「どのコミットをレビューが見たか」（`:661`） | `coverage` をエスカレーションの判定の前に使う | 同じ通過の `merge-gate` が `SKIP none` を返し、使い回しの条件を満たすときは、その結果で代えることを添える（下の限定を参照） |
| 4.2 節の「マージの前のクロスチェックが何を見るか」（`:664`） | マージの前のクロスチェックが何を見るかだけを書く | `SKIP none` のときは、使い回しの条件を満たせば、同じ通過のエスカレーションがその結果を COVERAGE の `ALL` として使うことを 1 文足す（下の限定を参照） |
| 4.3 節（`:670`） | 「判定のたびに」ツールをビルドして走らせる | ツールを呼ぶたびにビルドして走らせることと、使い回すのも同じ通過で `origin/main` からビルドしたツールの出力であることを書く。使い回すのは条件を満たす場合に限ることも書く（下の限定を参照） |
| 3.6 節・1.3 節の箇条 | COVERAGE をどのモードが出すかに触れない | 直さない |

上の 4 か所に添える限定は、どれも同じである。`SKIP none` の結果で `coverage` に代えるのは、使い回しの条件（3.3）を満たす場合に限り、満たさない場合は今のとおり `coverage` を呼ぶ。ガイドには、この限定を概要の水準で書く。たとえば、`merge-gate` を呼び始めてから、ターンの終わりや、セッションが知ることのできる人の答えの待ちを挟んだとき（Claude Code でセッションに知らされないコマンドの承認の問いは数えない。7.6）、渡した値や `origin/main` のコミットが変わったとき、確かめる値が残っていないときは使い回さない、という程度にとどめる。

手順の細部（値の名前、条件の番号、行の番号）はガイドに写さない（`docs/dev/guides/review_system.md:6`）。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. エスカレーションの COVERAGE の決め方

図の矢印は、手順の進む向きを表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    START["git fetch origin main"]
    HEADQ{"PR の head と<br>git rev-parse HEAD が等しいか"}
    FAILQ{"MERGE_GATE_RESULT が<br>判定の失敗を示すか"}
    L1{"1 行目<br>（git rev-parse --verify）が<br>成功したか"}
    REUSEQ{"使い回しの条件 1〜5 が<br>すべて成り立つか"}
    L23["2 行目と 3 行目<br>（coverage）"]
    EXIT3{"3 行目の終了コードは 3 か"}
    ALL[("COVERAGE: ALL")]
    OUT[("COVERAGE: 出力の 1 行目か PARTIAL")]
    PART[("COVERAGE: PARTIAL")]
    STOP["止まる"]
    CLEAR["Escalation を出るときに<br>COVERAGE_REUSE を消す"]

    START --> HEADQ
    HEADQ -->|"違う"| PART
    HEADQ -->|"等しい"| FAILQ
    FAILQ -->|"示す"| L23
    FAILQ -->|"示さない"| L1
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

    class START,HEADQ,L1,L23,EXIT3,STOP process
    class FAILQ,REUSEQ,CLEAR enhanced
    class ALL,OUT,PART data

    subgraph Legend["Legend"]
        L91["今の手順"]
        L92["このタスクで足す判断と手順"]
        L93[("COVERAGE の値")]
    end
    class L91 process
    class L92 enhanced
    class L93 data
```

-   `FAILQ` は、失敗の規則が使い回しより先に立つことを示す。失敗を示すときは、今の手順のとおり 1 行目から 3 行目を走らせ、その出力によらず COVERAGE を `PARTIAL` とする（`OUT` の読み方。`.claude/commands/runpr.md:950-960`）。図では、その経路を 2 行目と 3 行目にまとめている。この経路でも、1 行目が失敗すれば、今のとおり 2 行目と 3 行目を走らせずに `PARTIAL` とする。
-   `CLEAR` は、COVERAGE が決まった後に値を消すことを示す。`STOP` では `/runpr` が止まるので、値は使われない。

### 6.2. 1 回の `/runpr` の中の通過

| 通過 | `merge-gate` | 値 | エスカレーションの COVERAGE |
|---|---|---|---|
| 1 回目（未レビューの変更があり、マージの前のクロスチェックはまだ走っていない） | `SKIP none` | 置く | 条件が成り立てば `ALL`、`coverage` を呼ばない |
| 1 回目 | `SKIP own-fixes` | 置かない | `coverage` を呼ぶ（`PARTIAL <n>` の一覧が必要） |
| 1 回目 | `REVIEW` か `WHOLE` | 置かない | マージの前のクロスチェックが走れば、push してステップ 3 の始めに戻る。その入力を作れなければ、判定の失敗として push せずに「Escalation」に進み、COVERAGE は `PARTIAL`（`.claude/commands/runpr.md:898-900`・`:955-960`） |
| マージの前のクロスチェックが走った後の通過 | 呼ばない（`MERGE_GATE_DONE`） | ない | `coverage` を呼ぶ |
| ステップ 4 の各ラウンド | 呼ばない | ない | `coverage` を呼ぶ |

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

コードを変えないので、足す単体テストはない。`SKIP none` と `coverage` の `ALL` が同じ判定であることは、`merge-gate` の契約（`internal/decide/review_records.go:475-477`・`:489-491`）と、その既存のテストが受け持つ。

### 7.2. 文書のガードのテスト

-   `TestReviewRecordsCallSite`（`internal/devguard/review_records_test.go:170-191`）は、ステップ 3 に `coverage` と `merge-gate` の 3 行の呼び出しがあることを確かめる。`coverage` の 3 行は、使い回しが成り立たないときの今の手順として残る。そのため、テストを変えずに通る。
-   足すガードのテストはない。使い回しの条件は文で定める規則であり、`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」により、文の意味はテストで確かめない。

### 7.3. 統合テスト

足さない。変わるのはエージェントが読む手順の文だけで、`/runpr` の 1 回の実行を自動で走らせるテストの仕組みはない。手順が意図どおりに読まれるかは、PR のレビューで文を読んで確かめる（7.4）。

### 7.4. 受け入れ基準の確かめ方

| 受け入れ基準 | 確かめ方 |
|---|---|
| AC-01・AC-02・AC-03 | `manual`。PR のレビューで、ステップ 3 の文が 3.1〜3.3 の値と条件を定めているかを読む |
| AC-04 | `diff`。マージベースとの差分のファイルの一覧に、`cmd/decide`・`internal/decide`・`decide-launcher.sh` がないこと |
| AC-05 | `diff`。ファイルの一覧が `runpr.md`・`review_system.md`・タスク文書だけであることと、`runpr.md` の差分がステップ 3 の「Merge gate」の宣言と条件、「Escalation」の COVERAGE の項目に限られること。差分は小さいので、記録した差分の読み取りとする |
| AC-06 | `diff` と `manual`。上の `runpr.md` の差分で、今の規則の文が変わっていないことを読む |

確かめ方の細部（比べるパスと記録の形）は、`03_implementation_plan.md` で決める。

### 7.5. セキュリティのテスト

足さない。5.2 の守りは、AC-01・AC-02 の文と、`origin/main` からビルドする今の呼び出しの形（`TestDecideToolCallForm`、`internal/devguard/review_records_test.go:32`）が受け持つ。

### 7.6. ハーネスごとの読み方（要件 4.4）

手順の文は、どのハーネスでも同じである。条件が頼る概念は、ハーネスごとに次のように読む。これは観測した事実ではなく、設計が手順に課す読み方である。どれも、読めないときは使い回さない側に倒れる。

| 概念 | Claude Code | Antigravity CLI | OpenCode |
|---|---|---|---|
| ターンの終わり | `merge-gate` の呼び出しの後に応答を終えたこと。同じ応答の中のバックグラウンドのタスクの知らせは数えない | `merge-gate` の呼び出しの後に応答を終えたこと。非同期のコマンド（`merge-gate` の呼び出しそのものを含む）を待つために応答を終え、セッションが再開した場合を含む（`.claude/commands/_lib/harness-antigravity.md` の「11. long-run」と「4. shell-run」） | `merge-gate` の呼び出しの後に応答を終えたこと |
| 人の答えの待ち | 手順が人に問う問い。セッションから見えないコマンドの承認の問いは数えられない | 手順が人に問う問いと、昇格したコマンド（`BypassSandbox: true`）を走らせたこと。承認は接頭辞ごとに与えられ、セッションは問いが出たかを知らないので、走らせたことで数える（「4. shell-run」） | 手順が人に問う問いと、セッションが見ることのできるコマンドの承認の問い |
| ツールの結果が一字一句残っている | 会話にコマンドの出力がそのまま残っていること | 同じ | 同じ |
| 文脈の圧縮 | 自動の圧縮と、要約から続けたセッション | ハーネスの要約から続けたセッション | ハーネスの要約から続けたセッション |

Antigravity では、`merge-gate` の呼び出しを待って応答を終えたときや、`git fetch origin main` などを昇格して走らせたときに、条件 2 が成り立たず、今のとおり `coverage` を呼ぶ。そのため、Antigravity では使い回しがほとんど起こらない。これは安全な側にずれる違いであり、手順は同じである。

Claude Code では、コマンドの承認の問いが出たかも、その答えを待った時間も、セッションに知らされない。そのため、`merge-gate` の呼び出しの後の `git fetch origin main` などで承認の問いが出て、答えが何時間も後になっても、条件 2 は成り立つと読まれる。そのあいだに ref や git の設定が変われば、要件 2.1 の「数秒」を超えて、今なら `PARTIAL` になりうるところが `ALL` になる。この危険は受け入れる。理由は、条件 2 を確かめる手段が Claude Code にないことである。承認の問いがありうるときは使い回さないとすれば、Claude Code では使い回しがいつも成り立たず、このタスクの目的がなくなる。結果が違いうるのは 4.2 の 3 つ目の場合と同じ種類であり、推奨が `マージ` に倒れうる場合も 5.2 の「残る危険」と同じに限られる。人の答えを得ずに決めたので、PR のレビューで確かめてもらう点とする（1.2）。

## 8. 実装の優先順位 (Implementation Priorities)

PR は 1 本で、フェーズも 1 つである。`decide` を変えないので、ツールを先に `main` に入れる順序の制約はない（要件 4.4）。

1.  `runpr.md` のステップ 3 の「Merge gate」の冒頭の宣言に、3.1 の値と、それを置かない時点・消す時点を書く。
2.  同じ「Merge gate」の条件のうち `merge-gate` を呼ぶ項目に、値を置く規則を書く。
3.  「Escalation」の COVERAGE の項目に、使い回しの条件 1〜5、`internal/decide/review_records.go` の冒頭の注記の `merge-gate` モードの契約への参照、失敗の規則が先に立つこと、ステップ 4 では値がないこと、戻りでは、戻った流れが `merge-gate` を呼び直して `SKIP none` を得ない限り値がないこと（3.2）を書く。
4.  `review_system.md` の 5.3 の 4 か所を直す。
5.  `make doc-guard` と `make test` を通し、AC-04〜AC-06 の差分を記録する。

## 9. 将来の拡張性 (Future Extensibility)

-   **次の 1 手を返すサブコマンド（#1384）:** ツールの中で次の 1 手を決めるようになれば、この使い回しはツールの中の関数の呼び出しに置き換わりうる。そのときは、本書の値と条件を `runpr.md` から外す。
-   **`merge-gate` の契約の変更:** `SKIP none` と `coverage` の `ALL` の対応を変えるタスクは、この使い回しの条件も確かめる（要件 5 章）。
-   **状態チェックと起動の形:** 状態チェックの回数の削減と、起動スクリプトの呼び出しを 1 回のコマンドにすることは、別の issue で扱う（要件 2.3）。

## 付録 A. 要件の受け入れ基準と設計の対応

| 要件 | 設計 |
|---|---|
| AC-01 | 3.1、3.3 の前提の比べと条件 1〜4 |
| AC-02 | 3.1 の消す時点、3.3 の条件 5、1 行目の失敗と成り立たないときの扱い、4.1 |
| AC-03 | 3.3 の「報告と要約」 |
| AC-04 | 2.2、7.4 |
| AC-05 | 2.2、3.2、5.3、7.4 |
| AC-06 | 1.1、3.3、3.4、4.1 |
| 4.4（互換性） | 7.6 |

## 付録 B. 設計への申し送り（design_handoff.md）の扱い

| 項目 | 扱い |
|---|---|
| H-01 | 採った。値は `SKIP none` のときだけ置き、`merge-gate` の結果を写さず、ツールの結果を指す印とした。MERGE_GATE_RESULT とは寿命を分けた（1.2、3.1、3.2）。申し送りの案（呼ぶたびにすべての結果を持つ）とは、持つ結果の範囲だけが違う |
| H-02 | 採った。今の規則には `MERGE_GATE_DONE` による読み方もありうるが、規則の文が手がかりを MERGE_GATE_RESULT と名指ししていることから、申し送りの案のとおり、後の `SKIP none` で失敗の記録が消える読み方を選び、そのうえで AC-01 を当てはめる。この選び方は PR のレビューで確かめてもらう。失敗の規則が先に立つことを `runpr.md` にも書く（1.2、3.3、3.4） |
| H-03 | 採った。申し送りの案の 4.2 節の 1 文に加え、1.3 節の図、4.2 節の `coverage` の項目、4.3 節を直す（1.2、5.3） |

## 変更履歴

- 2026-12-15 承認（isseis、#1419）
