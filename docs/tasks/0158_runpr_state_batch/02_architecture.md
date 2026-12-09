# アーキテクチャ設計書：/runpr の状態確認を 1 回の fixprguard 呼び出しにまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-09 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）の複合サブコマンドを、どの部品で、どの順に、どの守りで実現するかを定める。複合サブコマンドの名前は `pr-state` とする（1.2）。行番号の引用は、コミット `317bd2df` の時点のものである。

### 1.1. 設計原則

-   **項目の読み取りは、単独のサブコマンドと同じ関数を呼ぶ:** `pr-state` は、各項目について、単独のサブコマンドが呼ぶ `internal/fixprguard` の関数をそのまま呼ぶ。対応は次のとおりである。読み取りと検査を写し直さないので、項目ごとの結果と保証は単独と同じになる（要件 AC-05・AC-06、4.5）。
    -   `head` → `GitHub.Head`
    -   `interaction-limits` → `GitHub.InteractionLimits`
    -   `mentions` → `GitHub.PRMentions`
    -   `review-state` → `GitHub.PRReviewState`
    -   `list` → `GitHub.List`
    -   `ci-checks` → `GitHub.CIChecks`
-   **新しく足す判定は 2 つだけにする:** 比べのもとにする head の読み取りと、head の一致の判定である。どちらも `internal/fixprguard` に置き、テストで確かめる（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。
-   **呼び出しの順序と出力の組み立ては `cmd/fixprguard` に置く:** 引数の解釈と呼び出しの順序は `cmd/fixprguard`、判定は `internal/fixprguard` に置く。これは利用ガイドの 9 章の分け方であり、`pr-state` もこれに従う。
-   **読み直しは呼び出し側が決める:** `pr-state` は読み直さず、待たず、次の 1 手も決めない（要件 AC-13、2.3）。止まる・待つ・読み直すの規則は、今と同じく `runpr.md` と `fixpr.md` が持つ。
-   **項目を明示して選ぶ:** 読む項目は `--read` で名指しする。値のフラグの有無から項目を推さない（`CLAUDE.md` の「Declare, don't infer」）。

### 1.2. 設計の際に決めたこと（2026-12-09）

**人に問うて決めたこと:** 次の 4 つは、選択肢と推奨を示して人に問い、どれも人が推奨のとおり選んだ。

-   **名前と項目の指定のしかた（H-01）:** 名前は `pr-state` とする。読む項目は `--read ITEM` で明示する（6 種類。どれも 1 回まで）。値は、単独のサブコマンドと同じ名前のフラグで渡す。`mentions` は `--observed-bot` と `--request`、`list` は `--reviewer`、`ci-checks` は `--head` である。`review-state` だけは、行ごとに別のレビュアーと依頼の文面をとるので、`--review PROFILE=LOGIN`（プロファイルごとに繰り返す）と `--review-request PROFILE=TEXT` で渡す（3.2）。
    -   理由: 値の文法と検査を単独のサブコマンドと共有でき（要件 AC-03）、文書の呼び出しを確かめるガードのテストも、プレースホルダーの確かめ方をそのまま使える。項目を明示すれば、選んだつもりのない項目を読む余地がない。
    -   採らなかった案: `--read` を設けず、値のフラグの有無で項目を選ぶ案。値のない `head`・`interaction-limits`・`ci-checks` には別の真偽値のフラグが必要になり、選び方が 2 通りになる。
    -   ADR: なし。ツールの出力と引数の取り決めで、仕様は利用ガイドが持つためである。
-   **読む順序と全体の時間の上限（H-02）:** 項目は並べずに順に読む。順序は `head` → `interaction-limits` → 比べのもとにする head → `mentions` → `review-state`（`--review` の順） → `list` → `ci-checks` とする。1 回の起動の全体の上限は 8 分とし、`runpr.md` と `fixpr.md` は 9 分の時間の上限を付けて呼ぶ（3.5）。
    -   理由: 要件は、1 回の呼び出しの所要時間を短くすることを求めていない（要件 4.1）。並べると `gh` の同時の呼び出しが増え、GitHub の二次レート制限に触れるかは確かめていない。上限の 8 分は、Claude Code の前景のコマンドの最長の 10 分（`.claude/commands/_lib/harness-claude.md:48-56`）より短く、呼び出し側の 9 分との間に 1 分の余裕を残す。並べるかどうかは、#1378（`mentions` の中の読み取りの並列化）の結果を見て決める（9 章）。
    -   採らなかった案: 項目を並べて読む案。
    -   ADR: なし。
-   **1 つの状態だけを読む箇所（H-04、要件 AC-20）:** CI の待機の 2 回目以降のポーリングなど、ほかの状態と続けずに 1 つだけ読む箇所も、1 項目の `pr-state` にする。`runpr.md` と `fixpr.md` は、6 つの単独のサブコマンドを呼ばない（6.1）。
    -   理由: 状態確認の呼び出しが 1 つの形にそろい、時間の上限の付け方も 1 つで済む。「状態確認の単独のサブコマンドを呼ばない」ことをガードのテストで確かめられる。単独のサブコマンドは、利用ガイドが拒否の理由を調べるために残す（要件 AC-18）。
    -   採らなかった案: 単独のサブコマンドのまま残す案（引き継ぎの案）。`runpr.md` の差分は小さくなるが、2 つの形が混ざる。
    -   ADR: なし。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 4 の範囲に収まるためである。
-   **`CLAUDE.md` の「Declare, don't infer」の例外の文（H-05、要件 AC-08）:** 書き足さない。
    -   理由: `pr-state` が新しく読むのは、形を確かめた 40 桁のコミットの ID と、それらが等しいかだけである。これは外部のテキストの中身を解釈して振る舞いを選ぶことに当たらない。同じ比べには前例があり、どちらも例外の文に書かれていない。
        -   `review-state` が、ページの `headRefOid` を最初に読んだ head と比べること（`internal/fixprguard/review_state.go:428-441`・`:944`）。
        -   `internal/ghci` が、期待する head と `headRefOid` を比べること（`internal/ghci/ghci.go:585-586`）。
    -   採らなかった案: `fixprguard` の例外の段落に、範囲・理由・境界を書き足す案。
    -   ADR: なし。`CLAUDE.md` の規則の文で、ADR の対象でないためである。

**この文書の中で決めたこと:** 次は、要件と上の答えから一つに定まるか、影響がこのタスクの中で閉じるので、人に問わずに決めた。

-   **出力の形（H-01）:** 項目ごとの結果を `items` に、項目の名前を鍵にして入れる。値は、単独のサブコマンドが標準出力に書く JSON と同じものである（`review-state` は配列）。読まなかった項目は `notRead` に挙げる。head の一致は `headMatch` に入れる（3.3）。
-   **比べのもとにする head の求め方（H-03）:** `--head` を渡されたときは、その値を使う。渡されないときは、`gh pr view <PR> --json headRefOid` を 1 回読む。求められないときは `ci-checks` を読まない。そのときの `ci-checks` の結果は、単独の `ci-checks` が同じ理由（呼び出しの失敗か拒否）で読めなかったときと同じ `unreadable` とする（3.4）。
    -   理由: `unreadable` の結果なら、呼び出し側は今の `ci-checks` の規則をそのまま当てられる。つまり、`call-failed` は約 30 秒ごとに約 15 分まで読み直し、`rejected` は止まる（要件 AC-22）。
-   **到着時に読んだ CI の結果の使い方（H-04、要件 AC-20）:** 到着時の読み取りの後、`fixpr` を走らせず、利用者に問わずに CI の待機に進んだときだけ、到着時の `ci-checks` の結果を CI の待機の最初の結果として使う。そうでなければ、CI を読み直す（6.2）。
-   **古いツールの見分け方（H-04、要件 AC-19）:** 新しいツールは、引数の誤りの診断に必ず詳細を付ける。詳細のない `usage` だけの診断は、引数がないときと、知らないサブコマンドのときにしか出さない。そのため、`pr-state` の呼び出しがこの診断だけで終了コード `2` になれば、`pr-state` を知らない古いツールだと分かる（4.2）。
-   **OpenCode での時間の上限:** `.claude/commands/_lib/harness.md` の OpenCode の規則に、1 つのコマンドに時間の上限を付ける方法を足す（3.5）。`/runpr` は OpenCode で走るためである（`.claude/commands/_context.md` の「Command routing」の `runpr` の行）。

**ADR の変更:** なし。上の判断はどれも ADR の対象でなく、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 4（要件の PR で足した）を変えない。

### 1.3. 概念モデル

`pr-state` の 1 回の起動は、呼び出し側が指定した項目を読み、項目ごとの結果、読まなかった項目、head の一致を 1 つの出力にまとめる。図の矢印 A → B は、「A が B を持つ、または B を決める」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    REQ[("指定した項目と値<br>（--read と各項目のフラグ）")]
    ITEM["項目の読み取り<br>（単独と同じ関数）"]
    BASE["比べのもとにする head"]
    RES[("items<br>（項目ごとの結果）")]
    NR[("notRead<br>（読まなかった項目）")]
    HM[("headMatch<br>（head の一致）")]
    EXIT[("終了コード")]

    REQ --> ITEM
    REQ --> BASE
    ITEM --> RES
    ITEM --> NR
    BASE --> HM
    RES --> HM
    RES --> EXIT

    class REQ,RES,NR,HM,EXIT data
    class ITEM process
    class BASE newpkg

    subgraph Legend["Legend"]
        L1[("入力と出力の値")]
        L2["既存の読み取り"]
        L3["このタスクで足す読み取り"]
    end
    class L1 data
    class L2 process
    class L3 newpkg
```

-   **項目:** 要件の 6 種類である。各項目の結果は、同じ名前の単独のサブコマンドの出力と同じである。
-   **読まなかった項目:** `head` が止まる結果のときに、ほかの指定した項目は読まない（要件 AC-09）。
-   **比べのもとにする head:** `--head` の値か、GitHub から読んだ PR の head である（要件 AC-11）。
-   **head の一致:** 「そろった」「そろわない」「決められない」の 3 つである（要件 AC-13）。
-   **終了コード:** `head` か `list` の止まる結果があれば `1`、なければ `0` である（要件 AC-16）。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

図の矢印 A → B は、「A が B を呼ぶ」を表す。

```mermaid
flowchart TD
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    RUNPR["runpr.md"]
    FIXPR["fixpr.md Phase 0"]
    CMD["cmd/fixprguard<br>pr-state"]
    HEAD["GitHub.Head"]
    LIM["GitHub.InteractionLimits"]
    BH["GitHub.ReadBaseHead"]
    MEN["GitHub.PRMentions"]
    RS["GitHub.PRReviewState"]
    LIST["GitHub.List"]
    CI["GitHub.CIChecks"]
    JUDGE["JudgeHeadMatch"]
    GH[("gh と GitHub")]

    RUNPR --> CMD
    FIXPR --> CMD
    CMD --> HEAD
    CMD --> LIM
    CMD --> BH
    CMD --> MEN
    CMD --> RS
    CMD --> LIST
    CMD --> CI
    CMD --> JUDGE
    HEAD --> GH
    LIM --> GH
    BH --> GH
    MEN --> GH
    RS --> GH
    LIST --> GH
    CI --> GH

    class RUNPR,FIXPR,CMD enhanced
    class HEAD,LIM,MEN,RS,LIST,CI process
    class BH,JUDGE newpkg
    class GH data

    subgraph Legend["Legend"]
        L1[("外部のコマンドとサービス")]
        L2["既存の関数（変えない）"]
        L3["変える文書と部品"]
        L4["新しく足す関数"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

`GitHub.Head` から `GitHub.CIChecks` までの 6 つは、今の単独のサブコマンドが呼ぶ関数で、本書では変えない（`cmd/fixprguard/main.go:635-780`）。

### 2.2. コンポーネントの配置

| 場所 | 新規・変更 | 担うこと |
|---|---|---|
| `internal/fixprguard/pr_state.go` | 新規 | 比べのもとにする head の読み取り（`GitHub.ReadBaseHead`）と、head の一致の判定（`JudgeHeadMatch`）、その型（3.4・3.6） |
| `internal/fixprguard/pr_state_test.go` | 新規 | 上の 2 つのテスト（7 章） |
| `cmd/fixprguard/pr_state.go` | 新規 | `pr-state` の引数の検査、項目を読む順序、全体の上限、出力の組み立て、終了コード（3.1〜3.5） |
| `cmd/fixprguard/pr_state_test.go` | 新規 | `pr-state` のテスト。単独のサブコマンドとの比べを含む（7 章） |
| `cmd/fixprguard/main.go` | 変更 | `pr-state` の `spec`、フラグ `read`・`review`・`review-request`、位置引数の誤りの診断に詳細を付けること（4.2） |
| `cmd/fixprguard/docs_test.go` | 変更 | 文書の `pr-state` の呼び出しの確かめ、利用ガイドの値の表の確かめ（7.3） |
| `internal/devguard/fixpr_docs_test.go` | 変更 | 呼び出し箇所の確かめを `pr-state` に合わせる（7.3） |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | 4 章の表と終了コード `2` の古いツールの手がかり、5 章の `pr-state` の節（要件 AC-19・AC-24） |
| `.claude/commands/runpr.md` | 変更 | 状態確認の呼び出しを `pr-state` に切り替える。冒頭の説明、承認の一覧、古いツールの案内も変える（6.1、要件 AC-20・AC-22・AC-25） |
| `.claude/commands/fixpr.md` | 変更 | Phase 0 を 1 回の `pr-state` にし、`_context.md` を読む手順を前に移す（6.3、要件 AC-21） |
| `.claude/commands/_context.md` | 変更 | 「Guard tool」の行に `pr-state` を名指しする（要件 AC-25） |
| `.claude/commands/_lib/harness.md` | 変更 | OpenCode の規則 4 に、1 つのコマンドの時間の上限の付け方を足す（3.5） |
| `.claude/commands/_lib/simple-process.md` | 変更 | `fixprguard list` を名指しする 2 か所を、`pr-state` の `list` の項目に書き換える（6.1） |
| `.claude/commands/_lib/pr-review-escalation.md` | 変更 | レビューの関所の一覧で `fixprguard` のサブコマンドを挙げる箇所に、`pr-state` を足す（6.1） |
| `docs/dev/conventions/package_reference.md` | 変更 | `internal/fixprguard` の行に、新しい公開の名前と本書への参照を足す |

単独の 6 つのサブコマンドの引数・出力・終了コードは変えない（要件 AC-18）。プロトコル番号も変えない（要件 AC-19）。

### 2.3. データの流れ

`/runpr` のステップ 3 の到着時の読み取りを例に示す。

```mermaid
sequenceDiagram
    participant R as runpr.md
    participant C as pr-state
    participant F as internal/fixprguard
    participant G as gh と GitHub

    R->>C: --read mentions/review-state/list/ci-checks と値（9 分の上限）
    C->>C: 引数をすべて検査する（誤りなら終了コード 2、GitHub を呼ばない）
    C->>F: ReadBaseHead（--head がないため）
    F->>G: gh pr view --json headRefOid
    G-->>F: 応答（信頼しない入力）
    F-->>C: 比べのもとにする head
    C->>F: PRMentions
    C->>F: PRReviewState（行ごと）
    C->>F: List
    C->>F: CIChecks（比べのもとにする head を期待する head にする）
    C->>F: JudgeHeadMatch
    C-->>R: 1 行の JSON と終了コード
```

項目の読み取りは、それぞれ単独のサブコマンドと同じ `gh` の呼び出しをする。図では省いた。

## 3. コンポーネント設計 (Component Design)

### 3.1. 呼び出しの形（要件 AC-01〜AC-04、H-01）

```
fixprguard pr-state --protocol 12 --read ITEM ... [項目の値のフラグ] PR
```

| 項目（`--read` の値） | 値のフラグ | 単独のサブコマンドとの関係 |
|---|---|---|
| `head` | なし | `head` と同じ |
| `interaction-limits` | なし | `interaction-limits` と同じ |
| `mentions` | `--observed-bot PROFILE=LOGIN`（1 回以上）、`--request TEXT`（1 回以上） | `mentions` と同じフラグ |
| `review-state` | `--review PROFILE=LOGIN`（プロファイルごとに 1 回）、`--review-request PROFILE=TEXT`（`--review` のプロファイルごとに 1 回以上） | `--review` の 1 つが、単独の `review-state` の 1 回の呼び出しに当たる。`PROFILE` と `LOGIN` は `--profile` と `--reviewer`、`TEXT` は `--request` と同じ文法である |
| `list` | `--reviewer LOGIN`（1 回以上） | `list` と同じフラグ |
| `ci-checks` | `--head SHA`（任意） | `ci-checks` と同じフラグ |

-   **`PR`:** 省略できない（要件 AC-04）。10 進数の PR 番号だけを受け付ける。
-   **使い方の誤り（終了コード `2`）:** 次のどれかに当たれば、GitHub を一度も呼ばずに終了コード `2` で止まる（要件 AC-04）。標準出力には何も書かない。
    -   `--read` がない。
    -   `--read` に知らない項目がある。
    -   同じ項目の `--read` が 2 つある。`review-state` も含む。複数の行の `review-state` は `--review` の繰り返しで指定する（要件 AC-03）。
    -   `--read review-state` があるのに `--review` がない。
    -   同じプロファイルの `--review` が 2 つある。
    -   `--review` のプロファイルに、`--review-request` が 1 つもない。
    -   `--review-request` のプロファイルに、`--review` がない。
    -   項目に必要な値のフラグがない。
    -   `--read` で選んでいない項目の値のフラグがある。`--read mentions` のない `--observed-bot` などである。
    -   値が、単独のサブコマンドなら拒否される形である。名前の文法、重複、空の文字列、1024 バイトを超える依頼の文面、40 桁の小文字の 16 進数でない `--head` などである。
    -   `PR` がないか、形が違う。
    -   `--protocol` が一致しない。
    -   `GH_REPO` か `GH_HOST` が設定されている。
-   **値の検査の共有:** 値は、単独のサブコマンドが使う関数で検査する（`ParseObservedBot`・`ParseReviewProfile`・`ParseLogin`・`ParseReviewers`・依頼の文面の検査・`--head` の形の検査）。`cmd/fixprguard` の単独のサブコマンドが組み立てている要求（`mentions` の `MentionScanRequest` など）の組み立てを関数に切り出し、`pr-state` と単独のサブコマンドが共有する（要件 4.5）。
-   **GitHub を呼ぶ前にすべて検査する:** 引数の検査と要求の組み立ては、GitHub を呼ばない 1 つの関数にまとめ、最初の `gh` の起動より前に終える。ガードのテストも、この関数で文書の呼び出しを確かめる（7.3）。

### 3.2. フラグの共有と、文書のプレースホルダー

文書は、単独のサブコマンドと同じプレースホルダーで値を書く。`review-state` の 2 つのフラグには、新しいプレースホルダーを 2 つ定める。

| フラグ | プレースホルダー | 展開 |
|---|---|---|
| `--observed-bot` | `<observed-bot>` | 今と同じ（`<pr-profile>=<pr-reviewer>`） |
| `--request` | `"<accepted-request>"` | 今と同じ（すべての行の受け付ける依頼の文面） |
| `--reviewer` | `<reviewer>` | 今と同じ（`Automated reviewer list` の名前） |
| `--review` | `<review>` | 「PR reviewers」の表の行の `<pr-profile>=<pr-reviewer>`。行ごとに 1 回 |
| `--review-request` | `"<review-request>"` | その行の `<pr-profile>=<accepted-request>`。行の受け付ける依頼の文面ごとに 1 回 |
| `--head` | `<head>` | 3.4・6.1 の head |

`runpr.md` の冒頭のプレースホルダーの説明（`.claude/commands/runpr.md:44-60`）に、`<review>` と `"<review-request>"` を足す。

### 3.3. 出力（要件 AC-01・AC-05・AC-09・AC-11・AC-14）

標準出力は 1 行の JSON である。例を示す（実際は 1 行）。

```json
{"protocol":12,
 "items":{
   "mentions":{"protocol":12,"state":"ok","reason":"","stage":"","mentions":[]},
   "review-state":[{"protocol":12,"profile":"coderabbit","state":"none","head":"<40 桁>","...":"..."},
                   {"protocol":12,"profile":"sourcery","state":"completed","head":"<40 桁>","...":"..."}],
   "list":{"protocol":12,"threads":[],"permissionLookups":{"used":0,"remaining":100}},
   "ci-checks":{"protocol":12,"state":"passed","reason":"","head":"<40 桁>","suites":3,"checks":9,"failing":[]}},
 "notRead":[],
 "headMatch":{"base":"<40 桁>","baseSource":"github","result":"agreed","reason":""}}
```

| メンバー | 内容 |
|---|---|
| `protocol` | バイナリのプロトコル番号 |
| `items` | 読んだ項目の結果。鍵は項目の名前（`--read` の値）で、指定しなかった項目と `notRead` の項目は持たない。値は、同じ引数と同じ GitHub の応答に対して、単独のサブコマンドが標準出力に書く JSON と同じメンバーと同じ値を持つ（要件 AC-05）。`head` と `list` の止まる結果では、単独が終了コード `1` で書く出力（`protocol`・`stop` と種類ごとの詳細）を持つ。`review-state` は、`--review` の順に並べた配列である。各要素の `profile` で行が分かる |
| `notRead` | 指定したが読まなかった項目の名前の配列。読む順（1.2）に並べる。読まなかったのは `head` が止まる結果のときだけで（要件 AC-09）、それ以外は空の配列 |
| `headMatch` | head の一致（3.4）。`review-state` か `ci-checks` を指定し、かつ `head` が止まらなかったときだけ持つ（要件 AC-09・AC-14）。それ以外ではメンバーそのものがない |

-   **公開する値と順序:** `items` の鍵、`notRead` の順序、`review-state` の配列の順序、`headMatch` の値は、どれも利用ガイドに仕様として書く。中身を推して使う値はない（`CLAUDE.md` の「Keep internals unobservable」）。
-   **時間の上限で読み終えなかった項目:** 単独のサブコマンドが時間の上限を過ぎたときの結果をそのまま持つ（要件 AC-23、3.5）。`notRead` には入れない。
-   **出力に入れないもの:** コメントとレビューの本文、レビューのスレッドの本文、CheckRun の `title` と `details_url` は入れない（要件 AC-07）。`items` は単独の出力と同じなので本文を持たない。新しいメンバー（`notRead`・`headMatch`）は、ツールの列挙の値と、形を確かめたコミットの ID しか持たない。

### 3.4. 比べのもとにする head と head の一致（要件 AC-11〜AC-15、H-03）

**比べのもとにする head の求め方:**

-   `--head` を渡されたときは、その値である（`baseSource` は `expected`）。GitHub を読まない。
-   渡されないときは、`GitHub.ReadBaseHead` で `gh pr view <PR> --json headRefOid` を 1 回読む（`baseSource` は `github`）。読むのは、`review-state` か `ci-checks` を指定し、`head` が止まらなかったときだけである（要件 AC-09・AC-11）。この応答は信頼しない入力であり、次のとおりに扱う（要件 AC-15）。
    -   `gh` の呼び出しには、ほかの呼び出しと同じ 2 分の上限をかける（`internal/fixprguard/github.go:23`・`:68-75`）。
    -   応答の大きさが `head` の応答と同じ上限（`maxResponseBytes`。`internal/fixprguard/threads.go:26`、`internal/fixprguard/github.go:137-139`）を超えれば拒否する。
    -   `strictjson` で 1 つの JSON のオブジェクトとして検査する。不正な UTF-8、対になっていないサロゲート、重複したメンバー、後続のデータは拒否する。
    -   読むメンバーは `headRefOid` だけである。ないとき、文字列でないとき、40 桁の小文字の 16 進数でないときは、直さずに拒否する。ほかのメンバーは読まずに受け付ける。
    -   結果は、コミットの ID か、読めなかった理由のどちらかである。理由は `call-failed`（`gh` の呼び出しの失敗。時間の上限を含む）と `rejected`（上の検査に通らない）の 2 つで、途中まで読んだ値は使わない。拒否の中身は、標準出力にも標準エラーにも出さない。
    -   `gh pr view` を使うのは、`internal/ghci` が CI を読むときに比べる値と同じ `headRefOid` だからである（`internal/ghci/ghci.go:91`・`:585`）。`internal/fixprguard/github.go:171-191` の `prViewString` と同じ読み方だが、`prViewString` は失敗の種類を `ErrResponseRejected` の 1 つにまとめる。そのため、`call-failed` と `rejected` を分けて返す関数を新しく足す。

**`ci-checks` の扱い（要件 AC-12）:**

-   比べのもとにする head を、期待する head として `GitHub.CIChecks` に渡す。PR の head が違えば、単独の `ci-checks --head` と同じく `head-changed` になる。
-   比べのもとにする head を求められないときは、`GitHub.CIChecks` を呼ばない。`ci-checks` の結果は、単独の `ci-checks` が同じ理由で読めなかったときと同じ形にする。つまり、`state` が `unreadable`、`reason` が求められなかった理由（`call-failed` か `rejected`）で、`head` は空、`suites` と `checks` は `0`、`failing` は空の配列である（`internal/fixprguard/ci_checks.go:77-84` の `unreadableCIChecks` と同じ形）。`passed` は返さない。

**head の一致（`headMatch`）:**

| メンバー | 値 |
|---|---|
| `base` | 比べのもとにする head（40 桁の小文字の 16 進数）。求められなかったときは空の文字列 |
| `baseSource` | `expected`（`--head` の値）か `github`（GitHub から読んだ値） |
| `result` | `agreed`（そろった）・`differ`（そろわない）・`undecided`（決められない） |
| `reason` | `result` が `undecided` のときだけ値を持つ。`base-call-failed`・`base-rejected`（比べのもとにする head を求められない）か、`no-item-head`（要件 AC-13 の規則 3）。ほかは空の文字列 |

`result` は、次の順に調べて最初に当たるものである（要件 AC-13）。

1.  比べのもとにする head を求められない → `undecided`（`reason` は `base-call-failed` か `base-rejected`）。
2.  `review-state` の結果のどれかで、`head` が空でなく、比べのもとにする head と違う。または、`ci-checks` の `reason` が `head-changed` → `differ`。
3.  `review-state` の結果のどれも `head` が空で、かつ、`ci-checks` を指定していないか `ci-checks` の `state` が `unreadable` → `undecided`（`reason` は `no-item-head`）。
4.  それ以外 → `agreed`。

-   **「head を読めた」の意味:** `review-state` の結果の `head` が空でないことである。`state` が `unreadable` でも、head を読んだ後に失敗したときは `head` を持つ（`internal/fixprguard/review_state.go:539-545`）。そのため、そうした結果も比べに入れる。今の `runpr.md` は、2 つの `review-state` がどちらも読めたときだけ head を比べている（`.claude/commands/runpr.md:565-567`）。新しい比べは、読めなかった結果の head も比べる分だけ、読み直しが起きやすい側に寄る。
-   **`ci-checks` の `head-changed` 以外の head:** 規則 2 で `ci-checks` から見るのは `reason` だけである。`ci-checks` は期待する head を渡されて読むので、違えば必ず `head-changed` になる（`internal/ghci/ghci.go:585-586`）。
-   **比べるもの:** 比べるのは、どれも形を確かめた 40 桁のコミットの ID どうしが、バイトとして等しいかだけである（1.2 の H-05）。
-   **head を持たない項目:** `interaction-limits`・`mentions`・`list` は比べに入れない（要件 AC-14）。

### 3.5. 読む順序と時間の上限（要件 AC-06・AC-09・AC-23、H-02）

-   **順序:** `head` → `interaction-limits` → 比べのもとにする head → `mentions` → `review-state`（`--review` の順） → `list` → `ci-checks` である。指定しなかった項目は飛ばす。比べのもとにする head は、3.4 の条件のときだけ読む。
-   **`head` が止まったとき:** `head` が止まる結果（単独なら終了コード `1`）のときは、ほかの項目も比べのもとにする head も読まない。読まなかった項目は `notRead` に入れる（要件 AC-09）。
-   **1 つの項目が読めなかったとき:** ほかの項目は今の順序どおりに読む。`list` の止まる結果も、`ci-checks` を読むのを止めない（要件 AC-06・AC-16）。
-   **項目ごとの上限:** 単独のサブコマンドと同じである。`interaction-limits`・`mentions`・`review-state`・`ci-checks` は、全体に 2 分の上限を持つ。`head`・`list`・比べのもとにする head は、`gh` の呼び出しごとに 2 分の上限を持つ。
-   **全体の上限:** 1 回の起動の全体に 8 分の上限をかける。上限を持つ文脈（`context`）を 1 つ作り、すべての項目の読み取りをその下で行う。
    -   上限を過ぎた後の項目は、単独のサブコマンドが上限を過ぎたときと同じ結果になる。項目の関数は、どれも上位の文脈の期限切れを自分の上限切れと同じに扱うからである（要件 AC-23）。
        -   `head`・`list`: `gh` の失敗として `response-rejected` で止まる（`internal/fixprguard/github.go:80-85`）。
        -   `interaction-limits`: `unverifiable`（理由は `timeout`）（`internal/fixprguard/limits.go:173-188`）。
        -   `mentions`・`review-state`・`ci-checks`: `unreadable`（理由は `call-failed`）（`internal/fixprguard/mentions.go:198-214`、`internal/fixprguard/review_state.go:526-546`、`internal/fixprguard/ci_checks.go:46-66`）。
        -   比べのもとにする head: `call-failed`。
    -   本書はこれを設計の要求とし、項目ごとにテストで確かめる（7.1）。上限を過ぎた後にまだ呼んでいない項目も、関数を呼べば同じ結果になる。そのため、読まなかった項目として扱う特別な経路は作らない。
    -   テストで上限を短くできるように、上限の値は `cmd/fixprguard` の `env` から渡す。
-   **呼び出し側の上限:** `runpr.md` と `fixpr.md` は、`pr-state` の呼び出しのすべてに 9 分の時間の上限を付ける。付け方は `_lib/harness.md` の `shell-run` の操作によって、ハーネスごとに次のとおりである。
    -   Claude Code: `Bash` の `timeout` に 540,000 を渡す。前景のコマンドは最長 10 分まで付けられる（`.claude/commands/_lib/harness-claude.md:48-56`）。背景に回ったと返されたときは止めて、失敗として扱う。この規則は今のままでよい。
    -   Antigravity: `.claude/commands/_lib/harness-antigravity.md` の「A time limit on one command」の手順による。今のままでよい。
    -   OpenCode: `.claude/commands/_lib/harness.md` の OpenCode の規則 4 に、次を足す。シェルのツールの `timeout` にミリ秒で渡す。前景のコマンドが `timeout` を過ぎると、止まらずに背景に回る。これは OpenCode v2.4.3 の bash ツールの説明文で、2026-12-09 に確かめた（"When it expires, a foreground command moves to the background and a background command is stopped."）。背景に回ったときは、その呼び出しを失敗として扱う。背景の `pr-state` は読み取りだけで、全体の上限の 8 分の内に終わる。
-   **全体の上限の値:** 8 分とする（1.2）。項目の上限の和（項目 6 つと比べのもとにする head で最長 14 分。`list` はさらに長くなりうる）より短いので、遅いときは後の項目が上限切れの結果になる。その結果は、呼び出し側が今の規則（`call-failed` の読み直しなど）で扱う。

### 3.6. 型の概略

`internal/fixprguard` に足す型と関数である。

```go
// HeadMatchResult is whether the items that carry a head read the same head
// of the PR. The zero value is undecided.
type HeadMatchResult int

const (
	HeadMatchUndecided HeadMatchResult = iota // "undecided"
	HeadMatchAgreed                           // "agreed"
	HeadMatchDiffer                           // "differ"
)

// HeadMatchReason says why the result is undecided; it is empty otherwise.
type HeadMatchReason int

const (
	HeadMatchReasonNone           HeadMatchReason = iota // ""
	HeadMatchReasonBaseCallFailed                        // "base-call-failed"
	HeadMatchReasonBaseRejected                          // "base-rejected"
	HeadMatchReasonNoItemHead                            // "no-item-head"
)

// BaseHeadSource says where the base head came from.
type BaseHeadSource int

const (
	BaseHeadExpected BaseHeadSource = iota + 1 // "expected": the caller's --head
	BaseHeadGitHub                             // "github": read from the PR
)

// HeadMatch is the headMatch member of pr-state's output.
type HeadMatch struct {
	Base       string          `json:"base"`
	BaseSource BaseHeadSource  `json:"baseSource"`
	Result     HeadMatchResult `json:"result"`
	Reason     HeadMatchReason `json:"reason"`
}

// BaseHead is the head the items are compared with: a validated commit ID, or
// the reason it could not be obtained. Its fields are unexported; only
// ExpectedBaseHead and GitHub.ReadBaseHead build one.
type BaseHead struct {
	sha    string
	source BaseHeadSource
	reason UnreadableReason // UnreadableCall or UnreadableRejected when sha is ""
}

// ExpectedBaseHead returns the caller's expected head as the base. A value that
// is not 40 lowercase hex characters is ErrInvalidInput.
func ExpectedBaseHead(sha string) (BaseHead, error)

// ReadBaseHead reads the PR's headRefOid once, strictly. It never returns an
// error: a failed gh call is UnreadableCall, and any response that fails the
// checks is UnreadableRejected.
func (g *GitHub) ReadBaseHead(ctx context.Context, pr PRNumber) BaseHead

// HeadMatchInput is what JudgeHeadMatch compares. CIChecks is nil when the
// caller did not ask for ci-checks.
type HeadMatchInput struct {
	Base         BaseHead
	ReviewStates []PRReviewState
	CIChecks     *CIChecksResult
}

// JudgeHeadMatch applies the four rules in order and returns the first that
// holds. It reads nothing.
func JudgeHeadMatch(in HeadMatchInput) HeadMatch
```

列挙の型は、今の列挙（`ReviewProfile` など）と同じく、`MarshalText` で文字列にし、利用ガイドとテストが値の一覧を得る関数（`HeadMatchResults()` など）を持つ。

`cmd/fixprguard` には、出力の型を足す。

```go
// prStateOutput is pr-state's output. Items holds the standalone outputs of
// the items read; HeadMatch is nil (and the member absent) when no item
// carries a head or head stopped.
type prStateOutput struct {
	Protocol  int                   `json:"protocol"`
	Items     prStateItems          `json:"items"`
	NotRead   []string              `json:"notRead"`
	HeadMatch *fixprguard.HeadMatch `json:"headMatch,omitempty"`
}

// prStateItems holds one member per item read. A head or list member is the
// standalone success output or the stopReport the standalone command prints.
type prStateItems struct {
	Head              any                         `json:"head,omitempty"`
	InteractionLimits *fixprguard.InteractionLimitsInfo `json:"interaction-limits,omitempty"`
	Mentions          *fixprguard.MentionScanResult    `json:"mentions,omitempty"`
	ReviewState       []fixprguard.PRReviewState  `json:"review-state,omitempty"`
	List              any                         `json:"list,omitempty"`
	CIChecks          *fixprguard.CIChecksResult  `json:"ci-checks,omitempty"`
}
```

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 終了コードと出力（要件 AC-16・AC-17）

| 終了コード | 条件 | 標準出力 | 標準エラー |
|---|---|---|---|
| `0` | `1` と `2` のどちらにも当たらない。ほかの項目が `unreadable` や `unverifiable` のとき、3.4 で `ci-checks` を読まなかったとき、全体の上限で `head` と `list` 以外を読み終えなかったときも含む | 3.3 の JSON | なし |
| `1` | `head` か `list` が止まる結果。`head` が止まってほかを読まなかったときと、全体の上限で `head` か `list` が `response-rejected` になったときを含む | 3.3 の JSON（すべての項目の結果） | 1 行の診断 `fixprguard: pr-state: <項目>: <止まった種類>` |
| `2` | 3.1 の使い方の誤り、または、ある項目が単独なら終了コード `2` になる誤りを返したとき（GitHub を読んだ後に分かるものを含む） | なし | 1 行の診断（今の `run` と同じ。`cmd/fixprguard/main.go:422-431`・`:450-462`） |

-   **終了コード `1` の診断:** 項目の名前と止まった種類（`cross-repository`・`response-rejected`・`thread-cap` など、ツールの列挙の値）だけを書く。`head` と `list` の両方が止まることはない（`head` が止まれば `list` を読まない）。そのため、診断に挙げる項目は 1 つである。GitHub から来た値は含めない（要件 AC-07・AC-17）。
-   **項目が返す使い方の誤り:** 項目の関数が `ErrInvalidInput` を返したときは、ほかの項目の結果を捨てる。そして、今の `stop` と同じく終了コード `2` で止まる。引数はすべて先に検査するので、これは文書の呼び出しでは起きない経路である。単独と同じ扱いにするために持つ。
-   **出力を書けないとき:** JSON の書き出しに失敗したときは、今の `stop` と同じく、`stop` が `failed` の出力と終了コード `1` にする（`cmd/fixprguard/main.go:455-461`）。

### 4.2. 古いツールの診断（要件 AC-19、H-04）

-   **今の振る舞い:** `fixprguard` は、知らないサブコマンドを、`--protocol` を照合する前に `usage` だけの診断で拒否する（`cmd/fixprguard/main.go:357-364`）。この診断は `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` で、終了コードは `2` である。今のツールは、位置引数の数の誤りでも同じ診断を出す（`cmd/fixprguard/main.go:399-418`）。そのため、利用ガイドの (c) は、この診断を「手がかり」にとどめている（`docs/dev/guides/fixprguard_guide.md` の 4 章）。
-   **変更:** 新しいツールは、`readPositional` の誤りに詳細を付ける（たとえば `usage: positional arguments`）。これで、詳細のない `usage` だけの診断は、引数がないときと、知らないサブコマンドのときにしか出なくなる。`pr-state` を知るツールは、`pr-state` の呼び出しにこの診断を出さない。この変更は標準エラーの文面だけを変え、どのサブコマンドの標準出力も終了コードも変えない。そのため、プロトコル番号を上げない条件（利用ガイドの 9 章）に当たる。
-   **手順書の読み方:** `runpr.md` のステップ 1 と `fixpr.md` の Phase 0 は、`pr-state` の呼び出しが次のときに止まる。
    -   **条件:** 終了コード `2` で、標準エラーがちょうど `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` の 1 行である。
    -   **報告:** fork の PR や PR の問題としては報告しない。インストール済みのツールが `pr-state` を持たない古いものである可能性を示す。
    -   **確かめ方:** `go version -m "$(command -v fixprguard)"` の `vcs.revision` で、ツールが作られたコミットを確かめる。
    -   **直し方:** 最新の `main` から `make install-fixprguard` を実行して入れ直し、コマンドをやり直す。

    `--protocol does not match` を含む診断は、今のステップ 1 の案内のとおりに扱う。ほかの終了コード `2` は、今の規則のとおり止まって診断を示す。
-   **利用ガイド:** 4 章の終了コード `2` の古いツールの手がかりに、(d) を足す。(d) は、`pr-state` の呼び出しで `usage` だけの診断が出たら `pr-state` を持たない古いツールである、というものである。(c) の「新しいツールも同じ診断を出す」の文も、この変更に合わせて直す。

### 4.3. 呼び出し側の読み方（要件 AC-22）

`runpr.md` と `fixpr.md` は、`pr-state` の出力を次の順に読む。

1.  終了コードが `0` と `1` 以外か、出力が JSON でなければ、今と同じく止まる（4.2 の古いツールの案内を含む）。
2.  終了コード `1` は、`head` か `list` の止まる結果として、今の単独の `head`・`list` の終了コード `1` の規則で扱う。
3.  終了コード `0` では、`items` の各項目を、今の単独のサブコマンドの規則で読む（止まる規則と読み直しの規則）。
4.  3 のどの規則も当たらないときだけ、`headMatch` を読む。
    -   `differ` で、その原因が `ci-checks` の `head-changed` のとき: 3 の `ci-checks` の規則が先に当たる（ステップ 3 の最初に戻る）。
    -   それ以外の `differ`: 2 つの `review-state` の head が違ったときと同じく、同じ組で読み直す。
    -   `undecided` の `base-call-failed`: `call-failed` と同じく、約 30 秒ごとに約 15 分まで読み直し、その後は止まって報告する。
    -   `undecided` の `base-rejected`: `rejected` と同じく止まって報告する。
    -   `undecided` の `no-item-head`: 止まって報告する。
    -   `agreed`: 続ける。

`base-call-failed` と `base-rejected` のときは、`ci-checks` も同じ理由の `unreadable` になる（3.4）。そのため、`ci-checks` を指定した呼び出しでは、ふつうは 3 の `ci-checks` の規則が先に当たる。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. `docs/dev/security.md`

N/A。`yt-dlp` を呼ばず、API キーとキャッシュを扱わず、LLM API に何も送らず、信頼できないテキストをプロンプトにも記事にも入れない（要件 4.2）。

### 5.2. 開発ツールの信頼境界

`pr-state` は、GitHub の応答（信頼しない入力）を読み、その結果でエージェントの次の手順を決めさせる。守りは、単独のサブコマンドが持つものを項目ごとにそのまま使い、新しい入力（比べのもとにする head の応答）にだけ新しい検査を足す。図の矢印 A → B は、「A の値が B に流れる」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    EXT["外部の書き手<br>（fork の作者・コメントの書き手・GitHub）"]
    RESP[("GitHub の応答")]
    CHK["項目ごとの厳格な検査<br>（単独と同じ）"]
    BCHK["比べのもとにする head の検査"]
    OUT[("pr-state の出力<br>（本文なし）")]
    AG["runpr.md・fixpr.md"]

    EXT --> RESP
    RESP --> CHK
    RESP --> BCHK
    CHK --> OUT
    BCHK --> OUT
    OUT --> AG

    class EXT problem
    class RESP,OUT data
    class CHK process
    class BCHK,AG enhanced

    subgraph Legend["Legend"]
        L1[("受け渡すデータ")]
        L2["信頼しない書き手"]
        L3["既存の守り"]
        L4["このタスクで足す・変える守りと手順"]
    end
    class L1 data
    class L2 problem
    class L3 process
    class L4 enhanced
```

| 脅威 | 守り |
|---|---|
| fork の PR の作業ツリーを読み込む（その `CLAUDE.md` と `.claude/commands/` が入る） | `runpr.md` のステップ 1 は、`gh pr checkout` の前に `--read head` を含む `pr-state` を呼ぶ。`head` が止まればほかの項目を読まず、終了コード `1` で止まる（要件 AC-09・AC-16・AC-20）。手順書は終了コード `1` で PR に対して何もしない |
| 本文がエージェントの文脈に入る | 各項目の出力は単独と同じで、本文を持たない。新しいメンバーは列挙の値とコミットの ID だけである。標準エラーには項目の名前と止まった種類だけを書く（要件 AC-07・AC-17） |
| 比べのもとにする head の応答が偽りか、形が違う | 3.4 の厳格な検査に通らなければ拒否し、`undecided` にする。`ci-checks` は読まず、`passed` を返さない（要件 AC-12・AC-15） |
| 古い head の CI の結果で `passed` と判断する | `ci-checks` は比べのもとにする head を期待する head として読む。到着時の CI の結果は、`fixpr` も問いも挟まなかったときだけ使う（6.2） |
| 呼び出し側が、止まる結果を見落として続ける | `head` と `list` の止まる結果は終了コード `1` にする。終了コード `0` のまま fork の PR を見落とす経路を作らない（要件 AC-16）。手順書は、項目ごとの規則を `headMatch` より先に当てる（4.3） |
| 呼び出しが終わらない | 全体の上限 8 分と、呼び出し側の 9 分の時間の上限で、結果を返さずに切られることを防ぐ（要件 AC-23、3.5） |
| ほかのリポジトリを読ませる | `GH_REPO` と `GH_HOST` が設定されていれば、終了コード `2` で止まる（今の `checkGHTarget`。`cmd/fixprguard/main.go:579-589`） |
| 古いツールが新しい文書の呼び出しを誤って判定する | 古いツールは `pr-state` を知らないサブコマンドとして、`--protocol` を照合する前に終了コード `2` で拒否する。手順書はそれを古いツールとして案内して止まる（4.2） |

### 5.3. 「Declare, don't infer」との関係（要件 AC-08、H-05）

`pr-state` が振る舞いを選ぶために読む外部の値は、次の 3 つである。

-   項目ごとの応答。単独のサブコマンドと同じ関数が同じ規則で読む。
-   比べのもとにする head の `headRefOid` の形。
-   コミットの ID どうしが等しいか。

後の 2 つは、形を確かめた ID のバイトの比べで、中身を解釈しない（1.2）。項目の選択は、呼び出し側が `--read` で宣言する。値のフラグから推さない。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. 呼び出し箇所ごとの項目の組（要件 AC-20・AC-21、H-04）

`runpr.md` と `fixpr.md` は、状態確認のすべてを `pr-state` で行い、単独の 6 つのサブコマンドを呼ばない（1.2）。各場面の項目の組は次のとおりである。値のフラグは 3.2 のプレースホルダーで書く。`mentions` には「PR reviewers」の表のすべての行の値を、`review-state` には行ごとの値を渡す。

| 場面 | `--read` | `--head` | 今の呼び出し |
|---|---|---|---|
| ステップ 1（`gh pr checkout` の前、1 回の実行で 1 回） | `head`・`interaction-limits` | なし | `head` → `interaction-limits`（`.claude/commands/runpr.md:280`・`:305`） |
| ステップ 3 の到着時 | `mentions`・`review-state`（全行）・`list`・`ci-checks` | なし | `mentions`・`review-state`×2・`list`・`ci-checks`（`:553`・`:562`・`:649`・`:733`） |
| ステップ 3 の PR の読み取りの、待つ間のポーリング | `mentions`・`review-state`（全行） | なし | `mentions`・`review-state`×2（`:553`・`:562`） |
| ステップ 3 で待った後と、ステップ 4 から「LAST_REVIEWED」に戻ったときの、スレッドと CI の読み直し | `list`・`ci-checks` | 直前の読み取りの `headMatch.base` | `list`・`ci-checks`（`:649`・`:733`） |
| ステップ 3 の CI の待機の 2 回目以降のポーリング | `ci-checks` | CI を最初に読んだときの期待する head | `ci-checks`（`:733`） |
| マージゲートの条件の読み直し | `list`・`review-state`（全行） | なし | `list`・`review-state`×2（`:755`） |
| ステップ 4 の各質問の直前 | `mentions`・`review-state`（全行） | なし | `mentions`・`review-state`×2（`:930`・`:931`） |
| ステップ 4 の手動の PR レビューの依頼の前 | `review-state`（選んだ行） | なし | `review-state`（`:1552`） |
| ステップ 4 の依頼の後のポーリング | `review-state`（選んだ行）・`mentions` | なし | `review-state`・`mentions`（`:1576`・`:1577`） |
| deferred のスレッドを移した後、完全プロセスへの戻し、記録の commit の後 | `list` | なし | `list`（`:1147`・`:1641`・`:1753`） |
| 直接実行した `/fixpr` の Phase 0 | `interaction-limits`・`mentions` | なし | `interaction-limits`・`mentions`（`.claude/commands/fixpr.md:423`・`:447`） |

-   **ステップ 4 の head の比べ:** ステップ 4 は、2 つの `review-state` の head を比べる代わりに `headMatch` を読む（4.3）。準備した `headRefOid` と `git rev-parse HEAD` との比べ（`.claude/commands/runpr.md:965-975`）は、今のまま `review-state` の `head` で行う。
-   **ほかの文書の名指し:**
    -   `.claude/commands/_lib/simple-process.md:399`・`:487` の「今の `fixprguard list`」は、「今の `fixprguard pr-state` の `list` の項目」に書き換える。
    -   `.claude/commands/_lib/pr-review-escalation.md:63-64`・`:90` の、レビューの関所に当たる `fixprguard` のサブコマンドの一覧には、`pr-state` を足す。この一覧は、どの変更がレビューの関所の変更に当たるかを決めるものである。単独のサブコマンドの名前は、`pr-state` の項目として残す。
-   **変えないこと:** 止まる条件、待つ条件、読み直しと再試行の間隔と上限、利用者に示す内容、ほかの手順の順序は変えない（要件 AC-22）。

### 6.2. ステップ 3 の到着時の流れ（要件 AC-20）

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    A["到着時の pr-state<br>（mentions・review-state・list・ci-checks）"]
    B["mentions と review-state の規則"]
    C["headMatch を読む"]
    W["待つ（ポーリングは<br>mentions・review-state）"]
    T["待った後の pr-state<br>（list・ci-checks、--head）"]
    L["LAST_REVIEWED と<br>未解決のスレッドの扱い"]
    D{"到着の後に fixpr も<br>問いも挟まなかったか"}
    U["読んだ CI の結果を<br>最初の結果として使う"]
    R["pr-state で CI を読み直す<br>（ci-checks、--head）"]
    CI["CI の待機"]

    A --> B
    B -->|"待たない"| C
    B -->|"待つ"| W
    W --> T
    T --> L
    C --> L
    L --> D
    D -->|"はい"| U
    D -->|"いいえ"| R
    U --> CI
    R --> CI

    class A,T,R,C enhanced
    class B,W,L,U,CI,D process

    subgraph Legend["Legend"]
        L1["今と同じ手順"]
        L2["このタスクで変える手順"]
    end
    class L1 process
    class L2 enhanced
```

図の矢印 A → B は、「A の次に B を行う」を表す。

-   **未解決のスレッドの結果:** 到着時か待った後の読み取りの `list` を、そのまま「未解決のスレッドの取得」の結果として使う（`.claude/commands/runpr.md:646-656`）。到着時の結果を使うのは、到着時の読み取りの後に待たずに進んだときだけである。待ったときは、待った後の読み取りの結果を使う（要件 AC-20）。
-   **`fixpr` が push したとき:** 今と同じく、ステップ 3 の最初に戻り、到着時の組で読み直す（`.claude/commands/runpr.md:664-667`）。
-   **CI の結果:** 到着時か待った後の読み取りの `ci-checks` は、スレッドを扱った後に使う（要件 AC-20）。その読み取りの後に `fixpr` を走らせず、利用者に問わなかったとき（信頼しないスレッドの問いなど）だけ、CI の待機の最初の結果として使う。そうでなければ、`--read ci-checks --head <その読み取りの headMatch.base>` で読み直す。どちらでも、期待する head は PR の状態を確かめた head である。2 回目以降のポーリングも同じ head を渡す。そのため、head が変われば `head-changed` になり、変わる前の head の CI の結果で `passed` と判断しない。

### 6.3. `/fixpr` の Phase 0（要件 AC-21）

今の Phase 0 は、次の順である（`.claude/commands/fixpr.md:390-455`）。

1.  PR を求める。
2.  `origin/main` を求める。
3.  interaction limits を読む。
4.  `_context.md` を読み、メンションを読む。

新しい Phase 0 は、`_context.md` の「PR reviewers」の表を読む手順を 3 の前に移す。そのうえで、`--read interaction-limits --read mentions` の `pr-state` を 1 回呼ぶ。

-   **`_context.md` を読めないとき:** 今と同じく報告して止まり、`fixprguard` を呼ばない。
-   **結果の読み方:** `interaction-limits` の項目は `runpr.md` のステップ 1 の表で、`mentions` の項目は今の Phase 0 の 4 の規則で読む（`call-failed` でもその場で止まる）。2 つの項目の規則を、interaction limits、メンションの順に当てる。止まる結果は今と同じで、止まったときは `begin` を呼ばず、スレッドを読まない。
-   **古いツール:** 終了コード `2` の古いツールの診断は、4.2 のとおりに案内して止まる。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト（`internal/fixprguard`）

-   **`JudgeHeadMatch`:** 要件 AC-13 の 4 つの規則を、規則ごとに、その規則だけが当たる入力で確かめる表のテストである。次の場合を含む。
    -   規則 2 は、`review-state` の head の違いと、`ci-checks` の `head-changed` を、それぞれ単独で当てる。
    -   `unreadable` で head を持つ `review-state` を比べに入れる。
    -   規則 3 は、`ci-checks` を指定しないときと、`unreadable` のときを当てる。
    -   規則 1 が規則 2 より先に当たる。
-   **`ReadBaseHead`:** fake の `gh` で、要件 AC-15 の拒否と失敗を確かめる。
    -   拒否: 重複した `headRefOid`、不正な UTF-8、対になっていないサロゲート、後続のデータ、大きさの上限を超える応答、`headRefOid` がない、文字列でない、40 桁の小文字の 16 進数でない（大文字を含む）。
    -   失敗: `gh` の失敗と時間の上限は `call-failed` になる。
    -   受け付け: ほかのメンバーが増えても受け付ける。
    -   漏れ: 拒否の中身が、返す値にも誤りにも出ない。
-   **時間の上限の結果:** 期限の切れた文脈で 6 つの項目の関数と `ReadBaseHead` を呼び、それぞれが 3.5 の上限切れの結果を返すことを確かめる（要件 AC-23）。

### 7.2. `pr-state` のテスト（`cmd/fixprguard`）

-   **単独との一致（要件 AC-05・AC-06）:** fake の `gh` に同じ応答を与え、単独のサブコマンドの標準出力と、`pr-state` の `items` の項目を、JSON の値として比べる。項目ごとに、読めた結果、読めない結果、止まる結果（`head` の `cross-repository`、`list` の `thread-cap` など）を含める。
-   **使い方の誤り（要件 AC-04）:** 3.1 の誤りのそれぞれで、終了コード `2`、標準出力が空、fake の `gh` の呼び出しが 0 回であることを確かめる。
-   **指定しない項目（要件 AC-02）:** 指定しない項目のための `gh` の呼び出しがないことを、fake の `gh` の呼び出しの記録で確かめる。
-   **`head` が止まったとき（要件 AC-09）:** ほかの項目と比べのもとにする head を読まないこと、`notRead`、`headMatch` がないこと、終了コード `1` を確かめる。
-   **比べのもとにする head（要件 AC-11・AC-12）:**
    -   `--head` を渡したときは GitHub から読まず、その値を `ci-checks` に渡す。
    -   渡さないときは読んだ値を渡す。
    -   求められないときは `ci-checks` の `gh` を呼ばず、3.4 の `unreadable` を返す。
-   **終了コードと診断（要件 AC-16・AC-17）:** `list` の止まる結果で終了コード `1`、ほかの項目の結果もすべて出力すること、標準エラーが 1 行で項目の名前と種類だけを持つことを確かめる。
-   **出力に本文を入れない（要件 AC-07）:** 応答の本文・`title`・`details_url` に目印の文字列を入れる。そして、その文字列が標準出力にも標準エラーにも出ないことを確かめる。
-   **全体の上限（要件 AC-23）:** `env` で上限を短くし、上限まで返らない fake の `gh` を使う。そのうえで、項目ごとの上限切れの結果と終了コードを確かめる。
-   **古いツールの診断（要件 AC-19）:** 位置引数の誤りの診断が `usage` だけでないこと、知らないサブコマンドの診断が `usage` だけであることを確かめる。

### 7.3. 文書のガードのテスト

信頼境界のコマンドを固定するテストである（`CLAUDE.md` の「Document tests」の例外）。次の既存のテストは、今の単独のサブコマンドの呼び出しを確かめているので、直す。

| テスト | 今の確かめ | 直し方 |
|---|---|---|
| `internal/devguard/fixpr_docs_test.go` の `TestRunprDocContract/head_before_checkout`（`:158-172`） | ステップ 1 で `head` → `interaction-limits` → `gh pr checkout` の順 | `--read head` と `--read interaction-limits` を含む `pr-state` の呼び出しが、`gh pr checkout` より前にある |
| 同じファイルの `TestFixprguardCallSites`（`:283-342`） | 各ステップの単独のサブコマンドの呼び出し | 各ステップに `fixprguard pr-state ` がある。`runpr.md` と `fixpr.md` に、単独の 6 つのサブコマンドのコードブロックの呼び出しがない |
| `cmd/fixprguard/docs_test.go` の `TestDocumentedInvocationsParse`（`:353-385`） | 文書の呼び出しが解析に通り、使うサブコマンドがそろう | 呼ぶサブコマンドの一覧を `pr-state` に替える。`pr-state` の呼び出しは、3.1 の引数の検査の関数にも通す |
| 同じファイルの `checkDocumentedReviewer`（`:278-322`）と `TestCheckDocumentedReviewer`（`:387-421`） | プレースホルダーの確かめ | `pr-state` の `--reviewer`・`--observed-bot`・`--request`・`--review`・`--review-request` のプレースホルダー（3.2）を足す |
| 同じファイルの `TestGuideDescribesReviewerList`（`:471-505`） | `--reviewer LOGIN ...` の見出し | `pr-state` の節の見出しに `--reviewer LOGIN ...` を書く |

利用ガイドの値の表（`headMatch` の `result`・`reason`・`baseSource`、項目の名前）は、`TestGuideListsCIChecksValues`（`cmd/fixprguard/docs_test.go:194`）と同じ形で、コードの一覧と照らす。文の意味は確かめない（`CLAUDE.md` の「Document tests」）。

### 7.4. 統合と手順書の確かめ

-   単独のサブコマンドの既存のテストは変えずに通る（要件 AC-18）。
-   `runpr.md` と `fixpr.md` の差分が要件 AC-22 の変更に限られることは、前後の関係を述べる受け入れ基準なので、差分の確かめ（`docs/dev/conventions/requirements_process.md` の「`diff` verification」）で確かめる。どの形にするかは、実装計画で決める。
-   利用ガイドの文（要件 AC-24）と ADR（要件 AC-26）は、PR のレビューで読む（`manual`）。
-   各テストは、確かめる実装を壊して失敗することを確かめ、そのことをコミットメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。

## 8. 実装の優先順位 (Implementation Priorities)

1.  `internal/fixprguard` に、`ReadBaseHead`・`JudgeHeadMatch` と、その型とテストを足す。
2.  `cmd/fixprguard` に `pr-state` を足し、位置引数の誤りの診断に詳細を付ける。テストも足す。
3.  利用ガイド（4 章・5 章）と、`cmd/fixprguard/docs_test.go` の値の表の確かめを足す。
4.  `runpr.md`・`fixpr.md`・`_context.md`・`_lib/harness.md`・`_lib/simple-process.md`・`_lib/pr-review-escalation.md` を切り替え、`internal/devguard/fixpr_docs_test.go` と `cmd/fixprguard/docs_test.go` の呼び出し箇所の確かめを直す。`package_reference.md` の行も足す。

4 は、`pr-state` を持つツールを利用者が入れ直した後に `main` に入れる必要がある。そうしないと、古いツールの `/runpr` が最初の呼び出しで止まる（4.2）。そのため、1〜3 と 4 は別の PR にすることを、実装計画で検討する。プロトコル番号は上げないので、1〜3 だけが入った `main` の文書は、今の単独のサブコマンドで動き続ける。

## 9. 将来の拡張性 (Future Extensibility)

-   **並べて読むこと:** #1378 で `mentions` の中の読み取りを並べた後、項目を並べるかを決める。並べても、出力の形と項目ごとの結果は変わらない。`head` を先に確かめる順序（要件 AC-09）は保つ。
-   **ツール側の待機（#1381）と次の 1 手（#1384）:** どちらも `pr-state` の項目の読み取りと `JudgeHeadMatch` を使う前提である（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の「結果」）。待機の規則と次の 1 手の決め方は、それぞれの issue で決める。
-   **項目を足すとき:** 項目の名前、値のフラグ、読む順序の位置、`headMatch` に入れるか（head を持つか）を決める。単独のサブコマンドと同じ関数を呼ぶ原則（1.1）を保つ。

## 付録 A. 要件の受け入れ基準と設計の対応

| 受け入れ基準 | 設計 |
|---|---|
| AC-01〜AC-04 | 3.1・3.2・3.3 |
| AC-05・AC-06 | 1.1・3.3・3.5・7.2 |
| AC-07 | 3.3・4.1・5.2・7.2 |
| AC-08 | 1.2（H-05）・5.3 |
| AC-09・AC-10 | 3.3・3.5。`head` を指定しないとき、`list` は `GitHub.List` の中で `head` と同じ確認をする（`internal/fixprguard/github.go:473-477`） |
| AC-11〜AC-15 | 3.4 |
| AC-16・AC-17 | 4.1 |
| AC-18 | 2.2・7.4 |
| AC-19 | 4.2 |
| AC-20〜AC-22 | 4.3・6.1・6.2・6.3 |
| AC-23 | 3.5 |
| AC-24・AC-25 | 2.2・4.2・6.1 |
| AC-26 | 1.2。ADR-0015 の決定 4 は要件の PR で足してあり、本書の決定はそれを変えない |

## 付録 B. 設計への申し送り（design_handoff.md）の扱い

| 項目 | 扱い |
|---|---|
| H-01: 名前、フラグ、出力の形 | 名前は `pr-state`、指定は `--read` と値のフラグ（1.2、3.1・3.2）。出力は 3.3、head の一致は 3.4、終了コード `1` の診断は 4.1 |
| H-02: 並べるか順に読むか、全体の上限 | 順に読み、全体は 8 分、呼び出し側は 9 分（1.2、3.5）。Antigravity と OpenCode での時間の上限の付け方も 3.5 で定めた |
| H-03: 比べのもとにする head の求め方 | `--head` がなければ `gh pr view --json headRefOid` を 1 回読む。求められないときの `ci-checks` は、同じ理由の `unreadable`（3.4） |
| H-04: 呼び出し箇所ごとの組とガードのテスト | 1 項目の箇所も `pr-state` にする（1.2）。組は 6.1、到着時の CI の結果の使い方は 6.2、古いツールの見分け方は 4.2、ガードのテストは 7.3、`fixpr.md` の Phase 0 は 6.3、`_lib/simple-process.md` と `_lib/pr-review-escalation.md` は 6.1 |
| H-05: `CLAUDE.md` の例外の文 | 書き足さない（1.2、5.3） |
