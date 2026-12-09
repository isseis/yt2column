# アーキテクチャ設計書：/runpr の状態確認を 1 回の fixprguard 呼び出しにまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-09 |
| Review date | 2026-12-10 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）の複合サブコマンドを、どの部品で、どの順に、どの守りで実現するかを定める。複合サブコマンドの名前は `pr-state` とする（1.2）。行番号の引用は、コミット `317bd2df` の時点のものである。

### 1.1. 設計原則

-   **項目の読み取りは、単独のサブコマンドと同じ関数を呼ぶ:** `pr-state` は、各項目について、単独のサブコマンドが呼ぶ `internal/fixprguard` の関数をそのまま呼ぶ。対応は次のとおりである。読み取りと検査を書き直さないので、項目ごとの結果と保証は単独と同じになる（要件 AC-05・AC-06、要件 4.5）。
    -   `head` → `GitHub.Head`
    -   `interaction-limits` → `GitHub.InteractionLimits`
    -   `mentions` → `GitHub.PRMentions`
    -   `review-state` → `GitHub.PRReviewState`
    -   `list` → `GitHub.List`
    -   `ci-checks` → `GitHub.CIChecks`
-   **判定は `internal/fixprguard` に置く:** 新しく足す判定は、比べのもとにする head の読み取り、比べのもとにする head を求められないときの `ci-checks` の結果、全体の上限を過ぎたときの `list` の結果、head の一致の判定である。どれも `internal/fixprguard` に置き、テストで確かめる（[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md)）。
-   **呼び出しの順序と出力の組み立ては `cmd/fixprguard` に置く:** 引数の解釈と呼び出しの順序は `cmd/fixprguard`、判定は `internal/fixprguard` に置く。これは利用ガイドの 9 章の分け方であり、`pr-state` もこれに従う。
-   **読み直しは呼び出し側が決める:** `pr-state` は読み直さず、待たず、次の 1 手も決めない（要件 AC-13、2.3）。止まる・待つ・読み直すの規則は、今と同じく `runpr.md` と `fixpr.md` が持つ。
-   **項目を明示して選ぶ:** 読む項目は `--read` で名指しする。値のフラグの有無から項目を推さない（`CLAUDE.md` の「Declare, don't infer」）。

### 1.2. 設計の際に決めたこと（2026-12-09）

**人に問うて決めたこと:** 次の 4 つ（H-nn は設計への申し送りの項目番号で、対応は付録 B に示す）は、選択肢と推奨を示して人に問い、どれも人が推奨のとおり選んだ。

-   **名前と項目の指定のしかた（H-01）:** 名前は `pr-state` とする。読む項目は `--read ITEM` で明示する（6 種類。どれも 1 回まで）。値は、単独のサブコマンドと同じ名前のフラグで渡す。`mentions` は `--observed-bot` と `--request`、`list` は `--reviewer`、`ci-checks` は `--head` である。`review-state` だけは、行ごとに別のレビュアーと依頼の文面をとるので、`--review PROFILE=LOGIN`（プロファイルごとに繰り返す）と `--review-request PROFILE=TEXT` で渡す（3.1）。
    -   理由: 値の文法と検査を単独のサブコマンドと共有でき（要件 AC-03）、文書の呼び出しを確かめるガードのテストも、プレースホルダーの確かめ方をそのまま使える。項目を明示すれば、選んだつもりのない項目を読む余地がない。`review-state` の値を `mentions` の `--observed-bot`・`--request` と分けるのは、場面によって読む行が違うためである。ステップ 4 の依頼の後のポーリングは、`review-state` を選んだ行だけ、`mentions` をすべての行で読む（`.claude/commands/runpr.md:1576-1577`）。
    -   採らなかった案: `--read` を設けず、値のフラグの有無で項目を選ぶ案。値のない `head`・`interaction-limits`・`ci-checks` には別の真偽値のフラグが必要になり、選び方が 2 通りになる。`review-state` の値を 1 つのフラグにプロファイル・レビュアー・依頼の文面の組で渡す案（申し送りの案）。1 つの行に依頼の文面が複数あるとき、同じプロファイルとレビュアーを文面の数だけ繰り返すことになる。
    -   ADR: なし。ツールの出力と引数の取り決めで、仕様は利用ガイドが持つためである。
-   **読む順序と全体の時間の上限（H-02）:** 項目は並べずに順に読む。順序は `head` → `interaction-limits` → 比べのもとにする head → `mentions` → `review-state`（`--review` の順） → `list` → `ci-checks` とする。1 回の起動の全体の上限は 8 分とし、`runpr.md` と `fixpr.md` は 9 分の時間の上限を付けて呼ぶ（3.5）。
    -   理由: 要件は、1 回の呼び出しの所要時間を短くすることを求めていない（要件 4.1）。並べると `gh` の同時の呼び出しが増え、GitHub の二次レート制限に触れるかは確かめていない。上限の 8 分は、Claude Code の前景のコマンドの最長の 10 分（`.claude/commands/_lib/harness-claude.md:48-56`）より短く、呼び出し側の 9 分との間に 1 分の余裕を残す。並べるかどうかは、#1378（`mentions` の中の読み取りの並列化）の結果を見て決める（9 章）。
    -   採らなかった案: 項目を並べて読む案。
    -   ADR: なし。
-   **1 つの状態だけを読む箇所（H-04、要件 AC-20）:** CI の待機の 2 回目以降のポーリングなど、ほかの状態と続けずに 1 つだけ読む箇所も、1 項目の `pr-state` にする。`runpr.md` と `fixpr.md` は、6 つの単独のサブコマンドを呼ばない（6.1）。
    -   理由: 状態確認の呼び出しが 1 つの形にそろい、時間の上限の付け方も 1 つで済む。「状態確認の単独のサブコマンドを呼ばない」ことをガードのテストで確かめられる。単独のサブコマンドは、利用ガイドが拒否の理由を調べるために残す（要件 AC-18）。
    -   採らなかった案: 単独のサブコマンドのまま残す案（申し送りの案）。`runpr.md` の差分は小さくなるが、2 つの形が混ざる。
    -   ADR: なし。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 4 の範囲に収まるためである。
-   **`CLAUDE.md` の「Declare, don't infer」の例外の文（H-05、要件 AC-08）:** 書き足さない。
    -   理由: `pr-state` が新しく読むのは、形を確かめた 40 桁のコミットの ID と、それらが等しいかだけである。これは外部のテキストの中身を解釈して振る舞いを選ぶことに当たらない。同じ比べには前例があり、どちらも例外の文に書かれていない。
        -   `review-state` が、ページの `headRefOid` を最初に読んだ head と比べること（`internal/fixprguard/review_state.go:428-441`・`:944`）。
        -   `internal/ghci` が、期待する head と `headRefOid` を比べること（`internal/ghci/ghci.go:585-586`）。
    -   採らなかった案: `fixprguard` の例外の段落に、範囲・理由・境界を書き足す案。
    -   ADR: なし。`CLAUDE.md` の規則の文で、ADR の対象でないためである。

**この文書の中で決めたこと:** 次は、要件と上の答えから一つに定まるか、影響がこのタスクの中で閉じるので、人に問わずに決めた。どれも ADR の対象でない。

-   **出力の形（H-01）:** 項目ごとの結果を `items` に、項目の名前を鍵にして入れる。値は、単独のサブコマンドが標準出力に書く JSON と同じものである（`review-state` は配列）。読まなかった項目は `notRead` に、head の一致は `headMatch` に入れる。終了コード `1` では、止まった項目の種類を最上位の `stop` にも入れる（3.3）。
    -   理由: 最上位の `stop` は、「終了コード `1` の標準出力は `stop` を持つ」というツール全体の取り決め（`docs/dev/guides/fixprguard_guide.md` の 4 章、`.claude/commands/runpr.md:40-43`）を `pr-state` でも保つためである。
-   **比べのもとにする head の求め方（H-03）:** `--head` を渡されたときは、その値を使う。渡されないときは、`review-state` と同じ REST の `pulls/<n>` を 1 回読み、`head.sha` を使う。求められないときは `ci-checks` を読まず、その結果を、単独の `ci-checks` が同じ理由（呼び出しの失敗か拒否）で読めなかったときと同じ `unreadable` にする（3.4）。
    -   REST を読む理由: `review-state` の head と同じ源から読めば、GitHub が push の後に GraphQL の `headRefOid` を遅れて更新すること（`.claude/commands/runpr.md:533-535`）で、`review-state` との比べが `differed` になることがない。REST の `head.sha` が遅れないことは確かめていないが、遅れても、今の 2 つの `review-state` の head の比べと同じ振る舞いになる（4.3）。GraphQL の遅れは、今と同じく `ci-checks` の `head-changed` に現れる。今も `ci-checks --head` には `review-state` の REST の head を渡しているので、これは今の振る舞いと同じである（`.claude/commands/runpr.md:729-742`）。
    -   別に読む理由: `review-state` の行の head をもとにすると、どの行をもとにするかが行の順序で決まり、そのもとの行が読めなかったときに比べのもとを失う。到着時は、行がすべて読めなくても、比べのもとがあれば `ci-checks` を読める。読み取りが 1 回増えるのが代価である。
    -   採らなかった案: GraphQL の `headRefOid` を読む案（上の遅れで、`fixpr` の push の後に読み直しを繰り返す）。最初に head を読めた `review-state` の行の head をもとにする案（上の理由）。
    -   `unreadable` にする理由: 呼び出し側は、今の `ci-checks` の規則をそのまま当てられる。つまり、`call-failed` は約 30 秒ごとに約 15 分まで読み直し、`rejected` は止まる（要件 AC-22）。
-   **`--head` と `review-state` の組み合わせ（要件 AC-03・AC-11）:** ツールは受け付け、文書の呼び出しは使わない（3.1・6.1）。
    -   理由: 要件 AC-03 と AC-11 は、`ci-checks` の期待する head を `review-state` と一緒に渡したときの振る舞いを定めており、ツールがそれを拒めば要件を狭めることになる。一方、呼び出し側がこの組で `review-state-head` を読み直すと、比べのもとが変わらず `differed` が続きうるので、文書の呼び出しには使わない。
-   **呼び出し側の読み方（要件 AC-22）:** 呼び出し側は、項目の結果を、今その項目を読んでいる手順の位置で、今の規則で読む。到着時の `list` と `ci-checks` の結果は、今それを読む手順まで持っておく。`headMatch` は、その読み取りの止まる規則と再試行の規則の後に読む。`review-state` を読むすべての場面で読むので、今は head を比べていない場面（マージの前のクロスチェックの条件の読み直しと、ステップ 4 の依頼の前と後）でも読む（4.3）。
    -   理由: 要件 AC-11 は、`review-state` を読むすべての呼び出しで head の一致を返すことを求め、要件 AC-22 は、head の一致を読む変更をその読み方とともに認めている。そのため、これらの場面で読み直しと停止が加わることも、要件の範囲の中にある。
-   **到着時に読んだ CI の結果の使い方（H-04、要件 AC-20）:** スレッドと CI を読んだ最後の読み取り（到着時、待った後、push しなかった `fixpr` の後）の後、`fixpr` を走らせず、利用者に問わずに CI の待機に進んだときだけ、その `ci-checks` の結果を CI の待機の最初の結果として使う。そうでなければ、CI を読み直す。`fixpr` が push しなかったときは、スレッドと CI を読み直してから未解決のスレッドを扱う（6.2）。
-   **全体の上限を過ぎたときの `list`（要件 AC-23）:** `list` を読んでいる間に全体の上限を過ぎたときは、`list` の結果を `response-rejected` の止まる結果にする（3.5）。
    -   理由: `GitHub.List` は、権限の照会の失敗をスレッドの判定の理由（`permission-unavailable`）として記録し、成功を返す（`internal/fixprguard/trust.go:93-95`・`:139-143`）。そのため、照会の途中で上限を過ぎると、上限切れが終了コード `0` の「想定外の著者のスレッド」に化ける。
-   **古いツールの見分け方（H-04、要件 AC-19）:** 新しいツールは、引数の誤りの診断に必ず詳細を付ける。詳細のない `usage` だけの診断は、引数がないときと、知らないサブコマンドのときにしか出さない。そのため、`pr-state` の呼び出しがこの診断だけで終了コード `2` になれば、`pr-state` を知らない古いツールだと分かる（4.2）。
-   **OpenCode での時間の上限:** `.claude/commands/_lib/harness.md` の OpenCode の規則 4 に、1 つのコマンドに時間の上限を付ける方法を足す（3.5）。`/runpr` は OpenCode で走るためである（`.claude/commands/_context.md` の「Command routing」の `runpr` の行）。

**ADR の変更:** なし。上の判断はどれも ADR の対象でなく、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の決定 4（要件の PR で足した）を変えない。

### 1.3. 概念モデル

`pr-state` の 1 回の起動は、呼び出し側が指定した項目を読み、項目ごとの結果、読まなかった項目、head の一致を 1 つの出力にまとめる。図の矢印 A → B は、「A の値から B が決まる」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    REQ[("指定した項目と値<br>（--read と各項目のフラグ）")]
    HEADI["head の項目"]
    ITEM["ほかの項目の読み取り<br>（単独と同じ関数）"]
    BASE["比べのもとにする head"]
    RES[("items<br>（項目ごとの結果）")]
    NR[("notRead<br>（読まなかった項目）")]
    HM[("headMatch<br>（head の一致）")]
    EXIT[("終了コードと stop")]

    REQ --> HEADI
    REQ --> ITEM
    REQ --> BASE
    HEADI --> NR
    HEADI --> RES
    ITEM --> RES
    BASE --> HM
    RES --> HM
    RES --> EXIT

    class REQ,RES,NR,HM,EXIT data
    class HEADI,ITEM process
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
    LIST["GitHub.ListWithin"]
    CI["GitHub.CIChecksAt"]
    JUDGE["JudgeHeadMatch"]
    GH["gh と GitHub"]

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
    class HEAD,LIM,MEN,RS process
    class BH,LIST,CI,JUDGE newpkg

    subgraph Legend["Legend"]
        L2["既存の関数（変えない）"]
        L3["変える文書と部品"]
        L4["新しく足す関数"]
    end
    class L2 process
    class L3 enhanced
    class L4 newpkg
```

`gh と GitHub` は外部のコマンドとサービスで、色を付けない。`GitHub.ListWithin` は `GitHub.List` を、`GitHub.CIChecksAt` は `GitHub.CIChecks` を呼ぶ薄い関数である（3.4・3.5）。`GitHub.Head` から `GitHub.CIChecks` までの 6 つは、今の単独のサブコマンドが呼ぶ関数で、本書では読み取りを変えない（`cmd/fixprguard/main.go:635-780`）。

### 2.2. コンポーネントの配置

| 場所 | 新規・変更 | 担うこと |
|---|---|---|
| `internal/fixprguard/pr_state.go` | 新規 | 比べのもとにする head の読み取り（`GitHub.ReadBaseHead`）、比べのもとを渡す CI の読み取り（`GitHub.CIChecksAt`）、全体の上限の下の `list`（`GitHub.ListWithin`）、head の一致の判定（`JudgeHeadMatch`）、その型（3.4〜3.6） |
| `internal/fixprguard/pr_state_test.go` | 新規 | 上の関数のテスト（7 章） |
| `internal/fixprguard/mentions.go`・`review_state.go` | 変更 | 要求の検査を公開の `Validate` メソッドにする（3.1）。`pulls/<n>` の応答から `head.sha` を取り出す処理を、`readHead` と `ReadBaseHead` が共有する関数に切り出す（3.4） |
| `cmd/fixprguard/pr_state.go` | 新規 | `pr-state` の引数の検査、項目を読む順序、全体の上限、出力の組み立て、終了コード（3.1〜3.5） |
| `cmd/fixprguard/pr_state_test.go` | 新規 | `pr-state` のテスト。単独のサブコマンドとの比べを含む（7 章） |
| `cmd/fixprguard/main.go` | 変更 | `pr-state` の `spec`、フラグ `read`・`review`・`review-request`、単独のサブコマンドの要求の組み立ての共有、位置引数の誤りの診断に詳細を付けること（4.2） |
| `cmd/fixprguard/docs_test.go` | 変更 | 文書の `pr-state` の呼び出しの確かめ、利用ガイドの値の表の確かめ（7.4） |
| `internal/devguard/fixpr_docs_test.go` | 変更 | 呼び出し箇所の確かめを `pr-state` と場面ごとの項目の組に合わせる（7.4） |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | 4 章の共通の約束の表と終了コードの表（終了コード `1` の `pr-state` の出力、終了コード `2` の古いツールの手がかり）、5 章の `pr-state` の節（項目と指定のしかた、出力、head の一致、読む順序、全体の上限、終了コード、副作用）（要件 AC-19・AC-24） |
| `.claude/commands/runpr.md` | 変更 | 状態確認の呼び出しを `pr-state` に切り替える。冒頭の説明、プレースホルダー、承認の一覧、古いツールの案内も変える（4.3・6.1、要件 AC-20・AC-22・AC-25） |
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
    F->>G: gh api repos/<owner>/<repo>/pulls/<n>
    G-->>F: 応答（信頼しない入力）
    F-->>C: 比べのもとにする head
    C->>F: PRMentions
    C->>F: PRReviewState（行ごと）
    C->>F: ListWithin
    C->>F: CIChecksAt（比べのもとにする head を期待する head にする）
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
| `review-state` | `--review PROFILE=LOGIN`（プロファイルごとに 1 回）、`--review-request PROFILE=TEXT`（`--review` のプロファイルごとに 1 回以上） | `--review` の 1 つが、単独の `review-state` の 1 回の呼び出しに当たる。`PROFILE=LOGIN` は `--observed-bot` と同じ文法で、同じ解析の関数（`ParseObservedBot`。`internal/fixprguard/mentions.go:37`）で読む。`TEXT` は `--request` と同じ文法である |
| `list` | `--reviewer LOGIN`（1 回以上） | `list` と同じフラグ |
| `ci-checks` | `--head SHA`（任意） | `ci-checks` と同じフラグ。渡した値は、head の一致の比べのもとにもなる（3.4） |

-   **`PR`:** 省略できない（要件 AC-04）。10 進数の PR 番号だけを受け付ける。
-   **使い方の誤り（終了コード `2`）:** 次のどれかに当たれば、GitHub を一度も呼ばずに終了コード `2` で止まる（要件 AC-04）。標準出力には何も書かない。
    -   `--read` がない。
    -   `--read` に知らない項目がある。
    -   同じ項目の `--read` が 2 つある。`review-state` も含む。複数の行の `review-state` は `--review` の繰り返しで指定する（要件 AC-03。付録 A）。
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
-   **値の検査の共有:** 値は、単独のサブコマンドと同じ検査に通す。今は、依頼の文面の検査（`validateRequestTexts`）と `mentions` の要求の検査（`validateMentionScanRequest`）が非公開で、読み取りの関数の中で走る（`internal/fixprguard/mentions.go:199-201`・`:281-327`、`internal/fixprguard/review_state.go:526-532`）。これを公開の `MentionScanRequest.Validate` と `ReviewStateRequest.Validate` にし、読み取りの関数も `pr-state` もこれを呼ぶ。`cmd/fixprguard` の単独のサブコマンドが組み立てている要求（`MentionScanRequest`・`ReviewStateRequest`・`CIChecksRequest`・`Reviewers`）の組み立ても関数に切り出し、`pr-state` と単独のサブコマンドが共有する（要件 4.5）。
-   **`--head` と `--read review-state` の組み合わせ:** 受け付ける。比べのもとは `--head` の値になり、`review-state` の head はそれと比べる（要件 AC-03・AC-11・AC-13）。ただし、文書の呼び出しはこの組み合わせを使わない（6.1）。比べのもとが固定されるので、`review-state` の head がそれと違えば、同じ組で読み直しても `differed` が続くためである。
-   **GitHub を呼ぶ前にすべて検査する:** 引数の検査と要求の組み立ては、GitHub を呼ばない 1 つの関数にまとめ、最初の `gh` の起動より前に終える。これで、`head` を読んだ後に `--review-request` の誤りが分かる、ということが起きない。この関数は 2 段に分ける。
    -   形の検査: `--read` の項目、項目ごとに必要なフラグとあってはならないフラグ、フラグの組み合わせを確かめる。値の中身は見ない。
    -   値の解析と要求の組み立て: PR 番号や `--head` などの値を単独のサブコマンドと同じ検査に通し、要求を組み立てる。

    文書の呼び出しは値をプレースホルダー（3.2）で書くので、ガードのテストは形の検査だけでそれを確かめる（7.4）。

### 3.2. 文書のプレースホルダー

文書は、単独のサブコマンドと同じプレースホルダーで値を書く。`review-state` の 2 つのフラグには、新しいプレースホルダーを 2 つ定める。

| フラグ | プレースホルダー | 展開 |
|---|---|---|
| `--observed-bot` | `<observed-bot>` | 今と同じ（`<pr-profile>=<pr-reviewer>`。すべての行） |
| `--request` | `"<accepted-request>"` | 今と同じ（すべての行の受け付ける依頼の文面） |
| `--reviewer` | `<reviewer>` | 今と同じ（`Automated reviewer list` の名前） |
| `--review` | `<review>` | 読む行の `<pr-profile>=<pr-reviewer>`。行ごとに 1 回 |
| `--review-request` | `"<review-request>"` | 読む行の `<pr-profile>=<accepted-request>`。行の受け付ける依頼の文面ごとに 1 回 |
| `--head` | `<head>` | 6.1 の head |

`<review>` の展開は `<observed-bot>` と同じ形だが、別の名前にする。`<observed-bot>` はいつもすべての行に展開するのに対し、`<review>` は場面によって選んだ行だけに展開するためである。`runpr.md` の冒頭のプレースホルダーの説明（`.claude/commands/runpr.md:44-60`）に、`<review>` と `"<review-request>"` を足す。

### 3.3. 出力（要件 AC-01・AC-05・AC-09・AC-11・AC-14・AC-17）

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
 "deadlineExceeded":false,
 "headMatch":{"base":"<40 桁>","result":"agreed","reason":""}}
```

| メンバー | 内容 |
|---|---|
| `protocol` | バイナリのプロトコル番号 |
| `stop` | 終了コード `1` のときだけ持つ。止まった項目の止まった種類（`cross-repository`・`response-rejected`・`thread-cap` など）。ツール全体の「終了コード `1` の標準出力は `stop` を持つ」を保つ |
| `items` | 読んだ項目の結果。鍵は項目の名前（`--read` の値）で、指定しなかった項目と `notRead` の項目は持たない。値は、同じ引数と同じ GitHub の応答に対して、単独のサブコマンドが標準出力に書く JSON と同じメンバーと同じ値を持つ（要件 AC-05）。例外は、要件 AC-05 が挙げる 3 つ（読まなかった項目、3.5 の上限切れ、3.4 の `ci-checks`）である。`head` と `list` の止まる結果では、単独が終了コード `1` で書く出力（`protocol`・`stop` と種類ごとの詳細）を持つ。`review-state` は、`--review` の順に並べた配列である。各要素の `profile` で行が分かる |
| `notRead` | 指定したが読まなかった項目の名前の配列。読む順（3.5）に並べる。読まなかったのは `head` が止まる結果のときだけで（要件 AC-09）、それ以外は空の配列 |
| `deadlineExceeded` | 全体の上限（3.5）を過ぎたかどうか。過ぎたときは、後の項目の `call-failed` や `response-rejected` が上限切れによるものだと分かる |
| `headMatch` | head の一致（3.4）。`review-state` か `ci-checks` を指定し、かつ `head` が止まらなかったときだけ持つ（要件 AC-09・AC-14）。それ以外ではメンバーそのものがない |

-   **公開する値と順序:** `items` の鍵、`notRead` の順序、`review-state` の配列の順序、`headMatch` と `deadlineExceeded` の値は、どれも利用ガイドに仕様として書く。中身を推して使う値はない（`CLAUDE.md` の「Keep internals unobservable」）。
-   **出力を書けないとき:** JSON の書き出しに失敗したときは、今の `stop` と同じく、`{"protocol":12,"stop":"failed"}` と終了コード `1` にする（`cmd/fixprguard/main.go:455-461`）。この出力は `items` を持たない（4.3）。
-   **出力に入れないもの:** コメントとレビューの本文、レビューのスレッドの本文、CheckRun の `title` と `details_url` は入れない（要件 AC-07）。`items` は単独の出力と同じなので本文を持たない。新しいメンバー（`stop`・`notRead`・`deadlineExceeded`・`headMatch`）は、ツールの列挙の値、真偽値、形を確かめたコミットの ID しか持たない。

### 3.4. 比べのもとにする head と head の一致（要件 AC-11〜AC-15、H-03）

**比べのもとにする head の求め方:**

-   `--head` を渡されたときは、その値である。GitHub を読まない。
-   渡されないときは、`GitHub.ReadBaseHead` で `gh api repos/<owner>/<repo>/pulls/<n>` を 1 回読み、`head.sha` を使う。`<owner>` と `<repo>` は、`ci-checks` と同じく `ghci.ResolveRepo` を直接呼んで `gh` から求め、その失敗の理由を `ci-checks` と同じ対応（`internal/fixprguard/ci_checks.go:86-99` の `ciRepoErrorReason`）で `call-failed` と `rejected` に分ける。`ghci.UnreadableCall` と時間の上限は `call-failed`、`ghci.UnreadableRejected` と `ghci.UnreadableLimit` は `rejected` である。`resolveRepository`（`internal/fixprguard/github.go:98-119`）は使わない。どの失敗も `ErrResponseRejected` にまとめ、区別が誤りの文面にしか残らないためである。読むのは、`review-state` か `ci-checks` を指定し、`head` が止まらなかったときだけである（要件 AC-09・AC-11）。この応答は信頼しない入力であり、次のとおりに扱う（要件 AC-15）。
    -   `gh` の呼び出しには、ほかの呼び出しと同じ 2 分の上限をかける（`internal/fixprguard/github.go:23`・`:68-75`）。
    -   応答の大きさが `head` の応答と同じ上限（`maxResponseBytes`。`internal/fixprguard/threads.go:26`、`internal/fixprguard/github.go:137-139`）を超えれば拒否する。
    -   `strictjson` で 1 つの JSON のオブジェクトとして検査する。不正な UTF-8、対になっていないサロゲート、重複したメンバー、後続のデータは拒否する。
    -   読むのは `head` のオブジェクトの `sha` だけである。ないとき、2 つ以上あるとき、文字列でないとき、40 桁の小文字の 16 進数でないときは、直さずに拒否する。ほかのメンバーは読まずに受け付ける。
    -   `head.sha` を取り出す処理は、`review-state` の `readHead`（`internal/fixprguard/review_state.go:662-684`）から関数に切り出して共有する。`readHead` は `--include` で `Date` ヘッダも読むが（`review_state.go:640-657`）、`ReadBaseHead` はヘッダを読まない。要件 AC-15 が受け付ける形に、ヘッダの条件はないためである。
    -   結果は、コミットの ID か、読めなかった理由のどちらかである。理由は `call-failed`（`gh` の呼び出しの失敗。時間の上限を含む）と `rejected`（上の検査に通らない。大きさの上限を含む）の 2 つで、途中まで読んだ値は使わない。拒否の中身は、標準出力にも標準エラーにも出さない。

**`ci-checks` の扱い（要件 AC-12）:** `GitHub.CIChecksAt` が担う。

-   比べのもとにする head があれば、それを期待する head として `GitHub.CIChecks` に渡す。PR の head が違えば、単独の `ci-checks --head` と同じく `head-changed` になる。
-   比べのもとにする head を求められないときは、`GitHub.CIChecks` を呼ばない。結果は、単独の `ci-checks` が同じ理由で読めなかったときと同じ形にする。つまり、`state` が `unreadable`、`reason` が `call-failed` か `rejected`、`head` は空、`suites` と `checks` は `0`、`failing` は空の配列である（`internal/fixprguard/ci_checks.go:77-84` の `unreadableCIChecks` と同じ形）。`passed` は返さない。理由の値は、`internal/fixprguard` の `UnreadableCall`・`UnreadableRejected` から、`internal/ghci` の同じ名前の値に対応させる。

**head の一致（`headMatch`）:**

| メンバー | 値 |
|---|---|
| `base` | 比べのもとにする head（40 桁の小文字の 16 進数）。求められなかったときは空の文字列 |
| `result` | `agreed`（そろった）・`differed`（そろわない）・`undecided`（決められない） |
| `reason` | `result` が `undecided` か `differed` のときだけ値を持つ。`undecided` では、`base-call-failed`・`base-rejected`（比べのもとにする head を求められない）か、`no-item-head`（要件 AC-13 の規則 3）。`differed` では、`review-state-head`（`review-state` のどれかの head が違う）か、`ci-head-changed`（違うのは `ci-checks` の `head-changed` だけ）。両方に当たるときは `review-state-head` とする。`agreed` では空の文字列 |

`result` は、次の順に調べて最初に当たるものである（要件 AC-13）。

1.  比べのもとにする head を求められない → `undecided`（`reason` は `base-call-failed` か `base-rejected`）。
2.  `review-state` の結果のどれかで、`head` が空でなく、比べのもとにする head と違う → `differed`（`reason` は `review-state-head`）。`ci-checks` の `reason` が `head-changed` → `differed`（`reason` は `ci-head-changed`）。
3.  `review-state` の結果のどれも `head` が空で、かつ、`ci-checks` を指定していないか `ci-checks` の `state` が `unreadable` → `undecided`（`reason` は `no-item-head`）。
4.  それ以外 → `agreed`。

-   **「head を読めた」の意味:** `review-state` の結果の `head` が空でないことである。`state` が `unreadable` でも、head を読んだ後に失敗したときは `head` を持つ（`internal/fixprguard/review_state.go:539-545`）。要件 AC-13 は「head を読めた `review-state`」を比べに入れるので、そうした結果も比べに入れる。
    -   **今の手順との違い:** 今の `runpr.md` は、2 つの `review-state` がどちらも読めたときだけ head を比べている（`.claude/commands/runpr.md:565-567`・`:948-949`）。そのため、読めなかった行の head が違うときにも読み直す、という違いが出る。たとえばステップ 4 で、ある行が `unreadable`（`limit`）のまま止まらずに続く場合（`:962-964`）である。これは要件 AC-13 が求める違いで、要件 AC-22 が認める「head の一致の結果を読む変更」に含まれる。読み直しが起きやすい側に寄るだけで、止まる条件は変わらない。
-   **`differed` の理由をツールが返すわけ:** 呼び出し側は、どの項目の head が違ったかで扱いを変える（4.3）。それを呼び出し側が `items` の head どうしを比べて決めると、要件 AC-22 の「呼び出し側は head どうしを比べない」に反する。そのため、ツールが `reason` で返す。
-   **`ci-checks` から見るもの:** 規則 2 で `ci-checks` から見るのは `reason` だけである。`ci-checks` は期待する head を渡されて読むので、違えば必ず `head-changed` になる（`internal/ghci/ghci.go:585-586`）。
-   **比べの源:** `review-state` の head と比べのもとは、どちらも REST の `pulls/<n>` の `head.sha` である。`ci-checks` は GraphQL の `headRefOid` を比べる。そのため、`agreed` は、2 つの源の両方が同じ head を示したことを意味する。
-   **比べるもの:** 比べるのは、どれも形を確かめた 40 桁のコミットの ID どうしが、バイトとして等しいかだけである（1.2 の H-05）。
-   **head を持たない項目:** `interaction-limits`・`mentions`・`list` は比べに入れない（要件 AC-14）。

### 3.5. 読む順序と時間の上限（要件 AC-06・AC-09・AC-23、H-02）

-   **順序:** `head` → `interaction-limits` → 比べのもとにする head → `mentions` → `review-state`（`--review` の順） → `list` → `ci-checks` である。指定しなかった項目は飛ばす。比べのもとにする head は、3.4 の条件のときだけ読む。
-   **`head` が止まったとき:** `head` が止まる結果（単独なら終了コード `1`）のときは、ほかの項目も比べのもとにする head も読まない。読まなかった項目は `notRead` に入れる（要件 AC-09）。
-   **1 つの項目が読めなかったとき:** ほかの項目は今の順序どおりに読む。`list` の止まる結果も、`ci-checks` を読むのを止めない（要件 AC-06・AC-16）。`list` が `head` と同じ確認で `cross-repository` になったときも同じである。`ci-checks` は書き込みをせず、作業ツリーにも触れないので、fork の PR の CI を読んでも害はない。止まるかどうかは、終了コード `1` で呼び出し側が決める。
-   **項目ごとの上限:** 単独のサブコマンドと同じである。`interaction-limits`・`mentions`・`review-state`・`ci-checks` は、全体に 2 分の上限を持つ。`head`・`list`・比べのもとにする head は、`gh` の呼び出しごとに 2 分の上限を持つ。
-   **全体の上限:** 1 回の起動の全体に 8 分の上限をかける。上限を持つ文脈（`context`）を 1 つ作り、すべての項目の読み取りをその下で行う。
    -   上限を過ぎた後の項目は、単独のサブコマンドが時間の上限を過ぎたときと同じ結果になる（要件 AC-23）。結果は次のとおりで、本書はこれを設計の要求とし、項目ごとにテストで確かめる（7.1）。
        -   `head`: `gh` の失敗として `response-rejected` で止まる（`internal/fixprguard/github.go:80-85`）。
        -   `list`: `response-rejected` で止まる。`GitHub.List` は、権限の照会の途中で上限を過ぎると、失敗をスレッドの判定の理由として記録して成功を返す（`internal/fixprguard/trust.go:93-95`・`:139-143`）。そのため、`GitHub.ListWithin` が `GitHub.List` の戻りの後に全体の上限を確かめ、過ぎていれば結果を捨てて `response-rejected` にする。
        -   `interaction-limits`: `unverifiable`（理由は `timeout`）（`internal/fixprguard/limits.go:173-188`）。
        -   `mentions`・`review-state`・`ci-checks`: `unreadable`（理由は `call-failed`）（`internal/fixprguard/mentions.go:198-214`、`internal/fixprguard/review_state.go:526-546`、`internal/fixprguard/ci_checks.go:46-66`）。
        -   比べのもとにする head: `call-failed`。
    -   上限を過ぎた後にまだ呼んでいない項目も、関数を呼べば、`gh` を起動せずに上の結果を返す。そのため、読まなかった項目として扱う特別な経路は作らない。
    -   上限の値は、`cmd/fixprguard` の `env` の欄で渡し、`osEnv` は定数の 8 分を入れる。テストだけが短い値を入れる。環境変数からは読まない。
-   **全体の上限の値と、残る危険:** 8 分とする（1.2）。項目の上限の和（項目 6 つと比べのもとにする head で最長 14 分。`list` はさらに長くなりうる）より短い。GitHub が長く応答しないと、前の項目が上限を使い切り、後の `list` が `response-rejected` で止まる。単独の `list` も、`gh` の呼び出しが時間の上限を過ぎれば同じく止まる（`internal/fixprguard/github.go:80-85`）ので、止まる側に倒れる点は今と同じである。利用者は、`deadlineExceeded` と標準エラーの診断（4.1）で上限切れだと分かり、やり直せる。
-   **呼び出し側の上限:** `runpr.md` と `fixpr.md` は、`pr-state` の呼び出しのすべてに 9 分の時間の上限を付ける。付け方は `_lib/harness.md` の `shell-run` の操作によって、ハーネスごとに次のとおりである。
    -   Claude Code: `Bash` の `timeout` に 540,000 を渡す。前景のコマンドは最長 10 分まで付けられる（`.claude/commands/_lib/harness-claude.md:48-56`）。背景に回ったと返されたときは止めて、失敗として扱う。この規則は今のままでよい。
    -   Antigravity: `.claude/commands/_lib/harness-antigravity.md` の「A time limit on one command」の手順による。今のままでよい。10 秒を超える呼び出しは背景のタスクとタイマーの手順を通るので、往復が増える。Antigravity は `/runpr` の行の担い手ではなく（`.claude/commands/_context.md` の「Command routing」）、受け入れる。
    -   OpenCode: `.claude/commands/_lib/harness.md` の OpenCode の規則 4 に、次を足す。シェルのツールの `timeout` にミリ秒で渡す。前景のコマンドが `timeout` を過ぎると、止まらずに背景に回る。これは OpenCode v2.4.3 の bash ツールの説明文に書かれており、2026-12-09 に確かめた（"When it expires, a foreground command moves to the background and a background command is stopped."）。背景に回ったときは、その呼び出しを失敗として扱う。後で届くその背景の結果の知らせは、古い結果として、どの手順の結果にも使わない。背景の結果の知らせの形は、規則 11（`long-run`）が書くとおりである。
        -   **残る危険:** 9 分で背景に回ったのは、全体の上限の 8 分を過ぎても `pr-state` が終わらなかったことを意味する。その背景の `pr-state` は止めずに残す。`.claude/commands/_lib/harness.md` の OpenCode の規則 11 は、背景のコマンドを止める方法として利用者の画面の操作しか挙げておらず、エージェントが止める方法は確かめていないためである。`pr-state` は読み取りだけで、書き込みも作業ツリーへの変更もしないので、これを受け入れる。
        -   **ほかの手順との境:** この足し書きは `pr-state` の呼び出しに限る。`_lib/decide-tool.md` の状態の確認の呼び出しが背景に回ったときに止めることを求める規則（「A time limit of 10 minutes」）は変えない。

### 3.6. 型の概略

`internal/fixprguard` に足す型と関数である。

```go
// HeadMatchResult is whether the items that carry a head read the same head
// of the PR. The zero value is undecided.
type HeadMatchResult int

const (
	HeadMatchUndecided HeadMatchResult = iota // "undecided"
	HeadMatchAgreed                           // "agreed"
	HeadMatchDiffered                         // "differed"
)

// HeadMatchReason says why the result is undecided or differed; it is empty
// for agreed.
type HeadMatchReason int

const (
	HeadMatchReasonNone           HeadMatchReason = iota // ""
	HeadMatchReasonBaseCallFailed                        // "base-call-failed"
	HeadMatchReasonBaseRejected                          // "base-rejected"
	HeadMatchReasonNoItemHead                            // "no-item-head"
	HeadMatchReasonReviewStateHead                       // "review-state-head"
	HeadMatchReasonCIHeadChanged                         // "ci-head-changed"
)

// HeadMatch is the headMatch member of pr-state's output.
type HeadMatch struct {
	Base   string          `json:"base"`
	Result HeadMatchResult `json:"result"`
	Reason HeadMatchReason `json:"reason"`
}

// BaseHeadFailure is why a base head could not be obtained. The zero value
// is rejected, so a BaseHead that no constructor built never reads as a
// failed call that may be retried.
type BaseHeadFailure int

const (
	BaseHeadRejected   BaseHeadFailure = iota // "rejected"
	BaseHeadCallFailed                        // "call-failed"
)

// BaseHead is the head the items are compared with: a validated commit ID, or
// the failure that kept it from being obtained. Its fields are unexported;
// only ExpectedBaseHead and GitHub.ReadBaseHead build one, and the zero value
// is a rejected base.
type BaseHead struct {
	sha     string
	failure BaseHeadFailure // read only when sha is ""
}

// ExpectedBaseHead returns the caller's expected head as the base. A value that
// is not 40 lowercase hex characters is ErrInvalidInput.
func ExpectedBaseHead(sha string) (BaseHead, error)

// ReadBaseHead reads head.sha of the PR once, strictly. It never returns an
// error: a failed gh call is BaseHeadCallFailed, and any response that fails
// the checks is BaseHeadRejected.
func (g *GitHub) ReadBaseHead(ctx context.Context, pr PRNumber) BaseHead

// CIChecksAt reads the CI checks with the base as the expected head. Without a
// base it calls nothing and returns the unreadable result of the base's failure.
func (g *GitHub) CIChecksAt(ctx context.Context, pr PRNumber, base BaseHead) (CIChecksResult, error)

// ListWithin runs List and, when ctx's deadline passed before List returned,
// discards its result and returns the response-rejected stop List returns for
// a timed-out call.
func (g *GitHub) ListWithin(ctx context.Context, pr PRNumber) (ThreadList, error)

// HeadMatchInput is what JudgeHeadMatch compares. CIChecks is nil when the
// caller did not ask for ci-checks.
type HeadMatchInput struct {
	Base         BaseHead
	ReviewStates []PRReviewState
	CIChecks     *CIChecksResult
}

// JudgeHeadMatch applies the four rules in order and returns the first that
// holds. It reads nothing. A zero Base is a rejected base (rule 1).
func JudgeHeadMatch(in HeadMatchInput) HeadMatch

// Validate checks the request as PRMentions and PRReviewState do before any
// call, so a caller can check every value before the first gh call.
func (r MentionScanRequest) Validate() error
func (r ReviewStateRequest) Validate() error
```

列挙の型は、今の列挙（`ReviewProfile` など）と同じく、`MarshalText` で文字列にし、利用ガイドとテストが値の一覧を得る関数（`HeadMatchResults()` など）を持つ。

`cmd/fixprguard` には、項目の列挙と出力の型を足す。

```go
// prStateItem is an item pr-state reads, in the order it reads them. The
// zero value is not an item, so an unparsed --read value names none.
type prStateItem int

const (
	itemHead prStateItem = iota + 1 // "head"
	itemInteractionLimits           // "interaction-limits"
	itemMentions                    // "mentions"
	itemReviewState                 // "review-state"
	itemList                        // "list"
	itemCIChecks                    // "ci-checks"
)

// prStateItems lists the items in reading order, for the guide's check.
func prStateItems() []prStateItem

// outcome is a head or list item: exactly one of ok and stop is set, and it
// is encoded as that one value.
type outcome[T any] struct {
	ok   *T
	stop *stopReport
}

// prStateOutput is pr-state's output.
type prStateOutput struct {
	Protocol         int                   `json:"protocol"`
	Stop             string                `json:"stop,omitempty"` // exit code 1 only
	Items            prStateResults        `json:"items"`
	NotRead          []prStateItem         `json:"notRead"`
	DeadlineExceeded bool                  `json:"deadlineExceeded"`
	HeadMatch        *fixprguard.HeadMatch `json:"headMatch,omitempty"`
}

// prStateResults holds one member per item read.
type prStateResults struct {
	Head              *outcome[fixprguard.HeadInfo]     `json:"head,omitempty"`
	InteractionLimits *fixprguard.InteractionLimitsInfo `json:"interaction-limits,omitempty"`
	Mentions          *fixprguard.MentionScanResult     `json:"mentions,omitempty"`
	ReviewState       []fixprguard.PRReviewState        `json:"review-state,omitempty"`
	List              *outcome[fixprguard.ThreadList]   `json:"list,omitempty"`
	CIChecks          *fixprguard.CIChecksResult        `json:"ci-checks,omitempty"`
}
```

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 終了コードと出力（要件 AC-16・AC-17）

| 終了コード | 条件 | 標準出力 | 標準エラー |
|---|---|---|---|
| `0` | `1` と `2` のどちらにも当たらない。ほかの項目が `unreadable` や `unverifiable` のとき、3.4 で `ci-checks` を読まなかったとき、全体の上限で `head` と `list` 以外を読み終えなかったときも含む | 3.3 の JSON | なし |
| `1` | `head` か `list` が止まる結果。`head` が止まってほかを読まなかったときと、全体の上限で `head` か `list` が `response-rejected` になったときを含む | 3.3 の JSON（最上位の `stop` と、すべての項目の結果） | 1 行の診断 `fixprguard: pr-state: <項目>: <止まった種類>`。全体の上限を過ぎていたときは、後に ` (timed out)` を付ける。これは `deadlineExceeded` と同じく、全体の上限の文脈の状態から決め、誤りの文面からは推さない |
| `2` | 3.1 の使い方の誤り、または、ある項目が単独なら終了コード `2` になる誤りを返したとき（GitHub を読んだ後に分かるものを含む） | なし | 1 行の診断（今の `run` と同じ。`cmd/fixprguard/main.go:422-431`・`:450-462`） |

-   **終了コード `1` の診断:** 項目の名前、止まった種類（ツールの列挙の値）、全体の上限を過ぎたかどうかだけを書く。`gh` の呼び出しごとの 2 分の上限切れは区別しない。今の `ghFailure` はそれを誤りの文面にしか残さないためである（`internal/fixprguard/github.go:80-85`）。`head` と `list` の両方が止まることはない（`head` が止まれば `list` を読まない）。そのため、診断に挙げる項目は 1 つである。GitHub から来た値は含めない（要件 AC-07・AC-17）。
-   **項目が返す使い方の誤り:** 項目の関数が `ErrInvalidInput` を返したときは、ほかの項目の結果を捨てる。そして、今の `stop` と同じく終了コード `2` で止まる。引数はすべて先に検査するので、これは文書の呼び出しでは起きない経路である。単独と同じ扱いにするために持つ。
-   **利用ガイドの終了コードの表:** 終了コード `1` の行に、`pr-state` は `stop` に加えて項目ごとの結果も書くことを足す。

### 4.2. 古いツールの診断（要件 AC-19、H-04）

-   **今の振る舞い:** `fixprguard` は、知らないサブコマンドを、`--protocol` を照合する前に `usage` だけの診断で拒否する（`cmd/fixprguard/main.go:357-364`）。この診断は `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` で、終了コードは `2` である。今のツールは、位置引数の数の誤りでも同じ診断を出す（`cmd/fixprguard/main.go:399-418`）。そのため、利用ガイドの (c) は、この診断を「手がかり」にとどめている（`docs/dev/guides/fixprguard_guide.md` の 4 章）。
-   **変更:** 新しいツールは、`readPositional` の誤りに詳細を付ける（たとえば `usage: positional arguments`）。これで、詳細のない `usage` だけの診断は、引数がないときと、知らないサブコマンドのときにしか出なくなる。`pr-state` を知るツールは、`pr-state` の呼び出しにこの診断を出さない。この変更は標準エラーの文面だけを変え、どのサブコマンドの標準出力も終了コードも変えない。そのため、プロトコル番号を上げない条件（利用ガイドの 9 章）に当たる。
-   **手順書の読み方:** `runpr.md` のステップ 1 と `fixpr.md` の Phase 0 は、`pr-state` の呼び出しが次のときに止まる。
    -   **条件:** 終了コード `2` で、標準エラーがちょうど `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` の 1 行である。
    -   **報告:** fork の PR や PR の問題としては報告しない。インストール済みのツールが `pr-state` を持たない古いものである可能性を示す。
    -   **確かめ方:** `go version -m "$(command -v fixprguard)"` の `vcs.revision` で、ツールが作られたコミットを確かめる。
    -   **直し方:** 最新の `main` から `make install-fixprguard` を実行してインストールし直し、コマンドをやり直す。

    `--protocol does not match` を含む診断は、今のステップ 1 の案内のとおりに扱う。ほかの終了コード `2` は、今の規則のとおり止まって診断を示す。
-   **利用ガイド:** 4 章の終了コード `2` の古いツールの手がかりに、(d) を足す。(d) は、`pr-state` の呼び出しで `usage` だけの診断が出たら `pr-state` を持たない古いツールである、というものである。(c) の「新しいツールも同じ診断を出す」の文も、この変更に合わせて直す。

### 4.3. 呼び出し側の読み方（要件 AC-22）

`runpr.md` と `fixpr.md` は、`pr-state` の出力を次のとおりに読む。

1.  **出力の形:** 次のときは、今と同じく止まる（4.2 の古いツールの案内を含む）。
    -   終了コードが `0` と `1` 以外か、出力が JSON でない。
    -   終了コード `1` で `items` がない（`stop` が `failed` の出力など）。止まった種類を報告する。
    -   指定した項目が `items` にも `notRead` にもないか、項目の `protocol` が渡した番号と違う。ツールの失敗として報告する。
    -   `headMatch` を持つはずの出力（3.3）が持たないか、`headMatch` の値が下の表にない。ツールの失敗として報告する。
2.  **項目の結果を読む位置:** 各項目の結果は、今その項目を読んでいる手順の位置で、今の規則で読む。終了コード `1` も、止まった項目の結果をその位置で読む。そのため、`list` が止まっても、それより前の手順の `mentions` の止まる結果（その報告の内容を含む）が先に当たる。今の手順で項目を読まない位置まで進まないうちは、その項目の結果を使わない。
    -   ステップ 3 の到着時の `list` と `ci-checks` は、今それを読む手順（未解決のスレッドの取得と CI の待機）まで持っておく。`mentions` と `review-state` の規則で待つことになったときは、その `list` と `ci-checks` の結果を、止まる結果も含めて捨てる。待った後に読み直すためである（6.2）。
3.  **規則を当てる順序:** 1 回の読み取りの中では、次の順に当てる。
    1.  項目ごとの止まる規則と、再試行の規則（`call-failed` の読み直しなど）。当てるのは、今の位置で読む項目だけである。2 で持っておいた項目には、その項目を読む位置で当てる。
    2.  `headMatch`（下の表）。今の位置で読む項目に 1 を当て終えた後に読む。ただし、`headMatch` に入る項目（`review-state` と `ci-checks`）のうち今の位置で読むのが持っておいた `ci-checks` だけのとき（待った後、push しなかった `fixpr` の後、ステップ 4 から戻ったときの `--read list --read ci-checks --head <base>`）は、CI の待機の位置で、`ci-checks` に 1 を当てた後に読む。今 head を比べている位置（`.claude/commands/runpr.md:565-567`・`:948-949`）は、この順序に合わせる。ステップ 3 では、今は head の比べがメンションと `review-state` の規則（`:568-618`）より前にあるので、それらの止まる規則と再試行の規則の後に移す。ステップ 4 は、今の位置のままでこの順序になる。
    3.  そのほかの項目の規則（待つ、ステップ 3 に戻る、「LAST_REVIEWED」に戻る、続ける、など）。ステップ 4 の「状態の変化」の扱い（`.claude/commands/runpr.md:950-964`）は、今と同じく head の比べの後に当てる。

| `headMatch` | 呼び出し側がすること |
|---|---|
| `differed` の `ci-head-changed` | `ci-checks` の結果を読む位置（2）で、今の `ci-checks` の規則（ステップ 3 の最初に戻る）を当てる。ステップ 3 の到着時は、持っておいた `ci-checks` の結果として CI の待機の位置で当てるので、今と同じく、スレッドを扱った後にステップ 3 の最初に戻る |
| `differed` の `review-state-head` | 2 つの `review-state` の head が違ったときと同じく、同じ組ですぐに読み直す |
| `headMatch` がない（`review-state` か `ci-checks` を指定し、`head` が止まらなかったとき）、または表にない `result` と `reason` の組 | ツールの失敗として止まって報告する |
| `undecided` の `base-call-failed` | `call-failed` と同じく、約 30 秒ごとに約 15 分まで読み直し、その後は止まって報告する |
| `undecided` の `base-rejected` | `rejected` と同じく止まって報告する |
| `undecided` の `no-item-head` | 止まって報告する（要件 AC-22）。3 の順序で 1 を先に当てるので、読み直すか止まる `review-state` と `ci-checks`（`unreadable` のどの理由も、`ci-checks` の規則で読み直すか止まるかステップ 3 の最初に戻る）は、ここまで来ない |
| `agreed` | 続ける |

-   **`base-call-failed` と `base-rejected` と `ci-checks`:** このとき `ci-checks` も同じ理由の `unreadable` になる（3.4）。到着時でなければ、ふつうは 3.1 の `ci-checks` の規則が先に当たる。
-   **head の比べがなかった場面:** マージの前のクロスチェックの条件の読み直し、ステップ 4 の依頼の前と依頼の後のポーリングでは、今は head を比べていない。新しく `headMatch` を読むので、push が重なったときの読み直しと、比べのもとを読めないときの読み直しと停止（上の表）が加わる。これは要件 AC-11 が `review-state` を読むすべての呼び出しに head の一致を求める結果で、要件 AC-22 が認める「head の一致の結果を読む変更」に含まれる（1.2）。比べのもとは `review-state` と同じ REST の head なので（3.4）、GraphQL の遅れでは `differed` にならない。REST の `head.sha` も push の直後に遅れて更新されるかは確かめていない。遅れるなら、push の直後に `review-state-head` の読み直しが続くことがある。これは、今の 2 つの `review-state` の head の比べ（`.claude/commands/runpr.md:565-567`）と同じ振る舞いである。
-   **ステップ 3 の head の比べを移すこと:** 止まる規則と再試行の規則が当たる読み取りでは、head が違っても読み直さずに、その規則のとおり止まるか読み直す。今は head の違いによる読み直しが先にあり、読み直した後の結果で止まるかが決まる。止まる条件そのものは変わらず、変わるのは止まる前に 1 回読み直すかどうかだけである。これは、要件 AC-22 の「項目ごとの止まる規則と再試行の規則を先に当て、そのどれも当たらないときだけ head の一致の結果を読む」に従う変更である。
-   **ステップ 4 の head の比べ:** 準備した `headRefOid` と `git rev-parse HEAD` との比べ（`.claude/commands/runpr.md:965-975`）は、`headMatch` が `agreed` のときに `headMatch.base` で行う。`review-state` のある行が head を持たないときにも比べられるようにするためである。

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

    class RESP,OUT data
    class CHK process
    class BCHK,AG enhanced

    subgraph Legend["Legend"]
        L1[("受け渡すデータ")]
        L3["既存の守り"]
        L4["このタスクで足す・変える守りと手順"]
    end
    class L1 data
    class L3 process
    class L4 enhanced
```

`外部の書き手` は信頼しない書き手で、色を付けない。

| 脅威 | 守り |
|---|---|
| fork の PR の作業ツリーを読み込む（その `CLAUDE.md` と `.claude/commands/` が入る） | `runpr.md` のステップ 1 は、`gh pr checkout` の前に `--read head` を含む `pr-state` を呼ぶ。`head` が止まればほかの項目を読まず、終了コード `1` で止まる（要件 AC-09・AC-16・AC-20）。手順書は終了コード `1` で PR に対して何もしない |
| 本文がエージェントの文脈に入る | 各項目の出力は単独と同じで、本文を持たない。新しいメンバーは列挙の値、真偽値、コミットの ID だけである。標準エラーには項目の名前、止まった種類、全体の上限を過ぎたかどうかだけを書く（要件 AC-07・AC-17） |
| 比べのもとにする head の応答が偽りか、形が違う | 3.4 の厳格な検査に通らなければ拒否し、`undecided` にする。`ci-checks` は読まず、`passed` を返さない（要件 AC-12・AC-15） |
| 古い head の CI の結果で `passed` と判断する | `ci-checks` は比べのもとにする head を期待する head として読む。到着時の CI の結果は、`fixpr` も問いも挟まなかったときだけ使う（6.2） |
| 全体の上限切れが、想定外の著者のスレッドに化ける | `GitHub.ListWithin` が、上限を過ぎた `list` の結果を `response-rejected` にする（3.5） |
| 呼び出し側が、止まる結果を見落として続ける | `head` と `list` の止まる結果は終了コード `1` と最上位の `stop` にする。終了コード `0` のまま fork の PR を見落とす経路を作らない（要件 AC-16）。手順書は、項目ごとの止まる規則を `headMatch` より先に当てる（4.3） |
| 呼び出しが終わらない | 全体の上限 8 分と、呼び出し側の 9 分の時間の上限で、結果を返さずに切られることを防ぐ（要件 AC-23、3.5） |
| ほかのリポジトリを読ませる | `GH_REPO` と `GH_HOST` が設定されていれば、終了コード `2` で止まる（今の `checkGHTarget`。`cmd/fixprguard/main.go:579-589`） |
| 古いツールが新しい文書の呼び出しを誤って判定する | 古いツールは `pr-state` を知らないサブコマンドとして、`--protocol` を照合する前に終了コード `2` で拒否する。手順書はそれを古いツールとして案内して止まる（4.2） |
| 上限を外部から変えられる | 全体の上限は `env` の欄で渡し、環境変数からは読まない（3.5） |

**残る危険:**

-   **入れ子の結果の読み落とし:** 止まる結果は 1 行の入れ子の JSON の中にある（`items["review-state"][1].state` など）。小さな別々の出力に比べ、軽いモデルの呼び出し側は読み落としやすい。`head` と `list` は終了コード `1` と最上位の `stop` で守るが、`review-state` の `indeterminate` などは手順書の規則に頼る。止まるべき項目をツールが列挙して返す形は、#1384（次の 1 手を返すサブコマンド）で検討する。
-   **配布の途中での取り決めの変更:** プロトコル番号を上げないので、古いツールの見分けは「`pr-state` を持たない」ことしか分からない。`pr-state` を足す PR が `main` に入った後に、その出力や引数の取り決めを変えるときは、プロトコル番号を上げる。まだ `main` に入っていない `pr-state` のブランチからツールをインストールしない（8 章）。

### 5.3. 「Declare, don't infer」との関係（要件 AC-08、H-05）

`pr-state` が振る舞いを選ぶために読む外部の値は、次の 3 つである。

-   項目ごとの応答。単独のサブコマンドと同じ関数が同じ規則で読む。
-   比べのもとにする head の `head.sha` の形。
-   コミットの ID どうしが等しいか。

後の 2 つは、形を確かめた ID のバイトの比べで、中身を解釈しない（1.2）。項目の選択は、呼び出し側が `--read` で宣言する。値のフラグから推さない。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. 呼び出し箇所ごとの項目の組（要件 AC-20・AC-21、H-04）

`runpr.md` と `fixpr.md` は、状態確認のすべてを `pr-state` で行い、単独の 6 つのサブコマンドを呼ばない（1.2）。各場面の項目の組は次のとおりである。値のフラグは 3.2 のプレースホルダーで書く。`mentions` には「PR reviewers」の表のすべての行の値を、`review-state` には読む行の値を渡す。

| 場面 | `--read` | `--head` | 今の呼び出し |
|---|---|---|---|
| ステップ 1（`gh pr checkout` の前、1 回の実行で 1 回） | `head`・`interaction-limits` | なし | `head` → `interaction-limits`（`.claude/commands/runpr.md:280`・`:305`） |
| ステップ 3 の到着時 | `mentions`・`review-state`（全行）・`list`・`ci-checks` | なし | `mentions`・`review-state`×2・`list`・`ci-checks`（`:553`・`:562`・`:649`・`:733`） |
| ステップ 3 の PR の読み取りの、待つ間のポーリング | `mentions`・`review-state`（全行） | なし | `mentions`・`review-state`×2（`:553`・`:562`） |
| ステップ 3 で待った後、ステップ 3 で push しなかった `fixpr` の後、ステップ 4 から「LAST_REVIEWED」に戻ったときの、スレッドと CI の読み直し | `list`・`ci-checks` | 直前の読み取りの `headMatch.base` | `list`・`ci-checks`（`:649`・`:733`） |
| ステップ 3 の CI の待機の 2 回目以降のポーリング | `ci-checks` | CI を最初に読んだときの期待する head | `ci-checks`（`:733`） |
| マージの前のクロスチェックの条件の読み直し | `list`・`review-state`（全行） | なし | `list`・`review-state`×2（`:755`） |
| ステップ 4 の各質問の直前 | `mentions`・`review-state`（全行） | なし | `mentions`・`review-state`×2（`:930`・`:931`） |
| ステップ 4 の手動の PR レビューの依頼の前 | `review-state`（選んだ行） | なし | `review-state`（`:1552`） |
| ステップ 4 の依頼の後のポーリング | `review-state`（選んだ行）・`mentions` | なし | `review-state`・`mentions`（`:1576`・`:1577`） |
| deferred のスレッドを移した後、通常の進め方への戻し、記録の commit の後 | `list` | なし | `list`（`:1147`・`:1641`・`:1753`） |
| 直接実行した `/fixpr` の Phase 0 | `interaction-limits`・`mentions` | なし | `interaction-limits`・`mentions`（`.claude/commands/fixpr.md:423`・`:447`） |

-   **`--head` を渡す場面:** どれも `review-state` を読まない場面である。`review-state` を `--head` と一緒に読むと、比べのもとが固定され、`review-state-head` の読み直しで `differed` が続きうるためである（3.1）。渡す head は、PR の状態を確かめた head である。
-   **ステップ 4 から「LAST_REVIEWED」に戻るときの、もう一方の行の読み直し:** `runpr.md` は、依頼したレビューが終わった後、`LAST_REVIEWED` を両方の行の手動の `markers` の和にするため、必要ならもう一方の行の `review-state` を読み直す（`.claude/commands/runpr.md:1590-1592`）。これは `--read review-state`（もう一方の行）だけの `pr-state` で、`--head` なしで読み、スレッドと CI の読み直し（上の表の 4 行目）より前に行う。`headMatch` は 4.3 のとおりに読む。
-   **ほかの文書の名指し:**
    -   `.claude/commands/_lib/simple-process.md:399`・`:487` の「今の `fixprguard list`」は、「今の `fixprguard pr-state` の `list` の項目」に書き換える。
    -   `.claude/commands/_lib/pr-review-escalation.md:63-64`・`:90` の、レビューの関所に当たる `fixprguard` のサブコマンドの一覧には、`pr-state` を足す。この一覧は、どの変更がレビューの関所の変更に当たるかを決めるものである。単独のサブコマンドの名前は、`pr-state` の項目として残す。
-   **変えないこと:** 止まる条件、待つ条件、読み直しと再試行の間隔と上限、利用者に示す内容、ほかの手順の順序は変えない（要件 AC-22）。変わるのは、要件 AC-22 が認める「head の一致の結果を読む変更」によるものだけである（4.3 の「head の比べがなかった場面」と、3.4 の「今の手順との違い」）。

### 6.2. ステップ 3 の到着時の流れ（要件 AC-20）

図の矢印 A → B は、「A の次に B を行う」を表す。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    S["ステップ 3 の最初"]
    A["到着時の pr-state<br>（mentions・review-state・list・ci-checks）と headMatch"]
    B["mentions と review-state の規則"]
    W["ポーリングの pr-state<br>（mentions・review-state）と headMatch"]
    T["待った後の pr-state<br>（list・ci-checks、--head）"]
    L["LAST_REVIEWED と<br>未解決のスレッドの扱い"]
    F["fixpr"]
    P["fixpr の後の pr-state<br>（list・ci-checks、--head）"]
    D{"スレッドと CI の最後の読み取りの後に<br>fixpr も問いも挟まなかったか"}
    U["持っておいた CI の結果を<br>最初の結果として使う"]
    R["pr-state で CI を読み直す<br>（ci-checks、--head）"]
    CI["CI の待機"]

    S --> A
    A --> B
    B -->|"待たない"| L
    B -->|"待つ"| W
    W --> B
    B -->|"待ち終えた"| T
    T --> L
    L -->|"fixpr に渡していない<br>未解決のスレッドがある"| F
    F -->|"push した"| S
    F -->|"push しなかった"| P
    P --> L
    L -->|"スレッドを扱い終えた"| D
    D -->|"はい"| U
    D -->|"いいえ"| R
    U --> CI
    R --> CI

    class A,W,T,P,R,U,D enhanced
    class S,B,L,F,CI process

    subgraph Legend["Legend"]
        L1["今と同じ手順"]
        L2["このタスクで変える手順"]
    end
    class L1 process
    class L2 enhanced
```

-   **スレッドと CI の読み取り:** 本節では、到着時、待った後、push しなかった `fixpr` の後の 3 つの読み取りを、スレッドと CI の読み取りと呼ぶ。どれも `list` と `ci-checks` を読む。
-   **未解決のスレッドの結果:** 最後のスレッドと CI の読み取りの `list` を、そのまま「未解決のスレッドの取得」の結果として使う（`.claude/commands/runpr.md:646-656`）。到着時の結果を使うのは、到着時の読み取りの後に待たずに進んだときだけである。待ったときは、到着時の `list` と `ci-checks` を捨て、待った後の読み取りの結果を使う（要件 AC-20、4.3）。
-   **`fixpr` が push しなかったとき:** 前の `list` を使い回さず、`--read list --read ci-checks --head <直前の読み取りの headMatch.base>` の `pr-state` で読み直し、その `list` で未解決のスレッドを扱う。`fixpr` の間に足されたスレッドの ID を、まだ `fixpr` に渡していない ID として見つけ、`fixpr` を走らせ直すためである（`.claude/commands/runpr.md:658-663`）。前の `ci-checks` の結果は捨てる。
-   **`fixpr` が push したとき:** 今と同じく、ステップ 3 の最初に戻り、到着時の組で読み直す（`.claude/commands/runpr.md:664-667`）。
-   **CI の結果:** 最後のスレッドと CI の読み取りの `ci-checks` は、スレッドを扱った後に、CI の待機の規則で読む（要件 AC-20、4.3）。使い方は次の 4 つに分かれる。
    -   その読み取りの後に `fixpr` を走らせず、利用者に問わなかったときは、CI の待機の最初の結果として使う。
    -   `fixpr` を走らせて push したときは、今と同じくステップ 3 の最初に戻る。
    -   `fixpr` を走らせて push しなかったとき（commit のない回）は、上のとおりスレッドと CI を読み直す。その読み直しが、最後のスレッドと CI の読み取りになる。
    -   利用者に問うたとき（想定外の著者のスレッドの問いなど）は、`--read ci-checks --head <その読み取りの headMatch.base>` で読み直す。その間に時間がたち、ほかの者が push しうるためである。

    どの場合も、期待する head は PR の状態を確かめた head である。2 回目以降のポーリングも同じ head を渡す。そのため、head が変われば `head-changed` になり、変わる前の head の CI の結果で `passed` と判断しない。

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
    -   規則 2 は、`review-state` の head の違いと、`ci-checks` の `head-changed` を、それぞれ単独で当てる。両方に当たるときの `reason` が `review-state-head` になることも確かめる。
    -   `unreadable` で head を持つ `review-state` を比べに入れる。
    -   規則 3 は、`ci-checks` を指定しないときと、`unreadable` のときを当てる。
    -   規則 1 が規則 2 より先に当たる。ゼロ値の `BaseHead` は `base-rejected` になる。
-   **`CIChecksAt`:** 比べのもとがないとき、`gh` を呼ばず、失敗の種類に応じた `unreadable` を返す。あるとき、`CIChecks` に期待する head として渡す。
-   **`ListWithin`:** 権限の照会の途中で上限を過ぎる fake の `gh`（`collaborators/.../permission` で止まる）で、結果が `response-rejected` になることを確かめる。
-   **`Validate`:** 公開した検査が、読み取りの関数の中の検査と同じ値を拒否する。
-   **時間の上限の結果:** 期限の切れた文脈で 6 つの項目の関数（`List` は `ListWithin`）と `ReadBaseHead` を呼び、それぞれが 3.5 の上限切れの結果を返すことを確かめる（要件 AC-23）。

### 7.2. `pr-state` のテスト（`cmd/fixprguard`）

-   **単独との一致（要件 AC-05・AC-06）:** fake の `gh` に同じ応答を与え、単独のサブコマンドの標準出力と、`pr-state` の `items` の項目を、JSON の値として比べる。項目ごとに、読めた結果、読めない結果、止まる結果（`head` の `cross-repository`、`list` の `thread-cap` など）を含める。
-   **使い方の誤り（要件 AC-04）:** 3.1 の誤りのそれぞれで、終了コード `2`、標準出力が空、fake の `gh` の呼び出しが 0 回であることを確かめる。`head` の後に分かる値（1024 バイトを超える `--review-request` など）も含める。
-   **指定しない項目（要件 AC-02）:** 指定しない項目のための `gh` の呼び出しがないことを、fake の `gh` の呼び出しの記録で確かめる。
-   **`head` が止まったとき（要件 AC-09）:** ほかの項目と比べのもとにする head を読まないこと、`notRead`、`headMatch` がないこと、最上位の `stop`、終了コード `1` を確かめる。
-   **比べのもとにする head（要件 AC-11・AC-12）:**
    -   `--head` を渡したときは GitHub から読まず、その値を `ci-checks` に渡す。
    -   渡さないときは読んだ値を渡す。
    -   求められないときは `ci-checks` の `gh` を呼ばず、3.4 の `unreadable` を返す。
-   **終了コードと診断（要件 AC-16・AC-17）:** `list` の止まる結果で終了コード `1`、最上位の `stop`、ほかの項目の結果もすべて出力することを確かめる。標準エラーが 1 行で、項目の名前、種類、全体の上限を過ぎたかどうかだけを持つことも確かめる。
-   **全体の上限（要件 AC-23）:** `env` で上限を短くし、上限まで返らない fake の `gh` を使う。そのうえで、項目ごとの上限切れの結果、`deadlineExceeded`、終了コードを確かめる。
-   **古いツールの診断（要件 AC-19）:** 位置引数の誤りの診断が `usage` だけでないこと、知らないサブコマンドの診断が `usage` だけであることを確かめる。

### 7.3. セキュリティのテスト

-   **出力に本文を入れない（要件 AC-07）:** 応答の本文・`title`・`details_url` に目印の文字列を入れる。そして、その文字列が標準出力にも標準エラーにも出ないことを確かめる。
-   **比べのもとにする head の応答（要件 AC-15）:** `ReadBaseHead` の拒否と失敗を確かめる。
    -   拒否: 重複した `sha`、重複した `head`、不正な UTF-8、対になっていないサロゲート、後続のデータ、大きさの上限を超える応答、`head.sha` がない、文字列でない、40 桁の小文字の 16 進数でない（大文字を含む）。
    -   失敗: `gh` の失敗と時間の上限は `call-failed` になる。
    -   受け付け: ほかのメンバーが増えても受け付ける。
    -   漏れ: 拒否の中身が、返す値にも誤りにも出ない。
-   **fork の PR（要件 AC-09）:** `head` が `cross-repository` のとき、ほかのどの項目の `gh` の呼び出しも起きない。
-   **`GH_REPO`・`GH_HOST`:** 設定されていれば、`gh` を呼ばずに終了コード `2` で止まる。

### 7.4. 文書のガードのテスト

信頼境界のコマンドを固定するテストである（`CLAUDE.md` の「Document tests」の例外）。次の既存のテストは、今の単独のサブコマンドの呼び出しを確かめているので、直す。どの場面でどの状態を読むかを固定する強さは、今より弱めない。

| テスト | 今の確かめ | 直し方 |
|---|---|---|
| `internal/devguard/fixpr_docs_test.go` の `TestRunprDocContract/head_before_checkout`（`:158-172`） | ステップ 1 で `head` → `interaction-limits` → `gh pr checkout` の順 | `--read head` と `--read interaction-limits` を含む `pr-state` の呼び出しが、`gh pr checkout` より前にある |
| 同じファイルの `TestFixprguardCallSites`（`:283-342`） | 各ステップの単独のサブコマンドの呼び出し | 各ステップの `pr-state` の呼び出しのコードブロックから `--read` の値を取り出し、ステップごとに読む項目の集まりが今の行の集まりと同じであることを確かめる。`internal/devguard` は `package main` の `cmd/fixprguard` を読み込めないので、ここでは `--read` の値だけを取り出す。呼び出し全体が 3.1 の形の検査に通ることは、`cmd/fixprguard/docs_test.go` が確かめる（次の行）（`fixpr.md` の Phase 0 は `interaction-limits` と `mentions`、ステップ 4 は `mentions` と `review-state` など）。`runpr.md` と `fixpr.md` に、単独の 6 つのサブコマンドのコードブロックの呼び出しがないことも確かめる |
| `cmd/fixprguard/docs_test.go` の `TestDocumentedInvocationsParse`（`:353-385`） | 文書の呼び出しが解析に通り、使うサブコマンドがそろう | 呼ぶサブコマンドの一覧を `pr-state` に替え、文書ごとに読む項目の集まりも確かめる。`pr-state` の呼び出しは、3.1 の形の検査にも通す。値はプレースホルダーなので、値の解析には通さない（プレースホルダーは `checkDocumentedReviewer` が確かめる） |
| 同じファイルの `checkDocumentedReviewer`（`:279-322`）と `TestCheckDocumentedReviewer`（`:387-421`） | プレースホルダーの確かめ | `pr-state` の `--reviewer`・`--observed-bot`・`--request`・`--review`・`--review-request` のプレースホルダー（3.2）を足す |
| 同じファイルの `TestGuideDescribesReviewerList`（`:471-505`） | `--reviewer LOGIN ...` の見出し | `pr-state` の節の見出しに `--reviewer LOGIN ...` を書く |

利用ガイドの値の表（`headMatch` の `result`・`reason`、項目の名前）は、`TestGuideListsCIChecksValues`（`cmd/fixprguard/docs_test.go:194`）と同じ形で、コードの一覧（`HeadMatchResults()`・`prStateItems()` など）と照らす。文の意味は確かめない（`CLAUDE.md` の「Document tests」）。

### 7.5. 統合と手順書の確かめ

-   単独のサブコマンドの既存のテストは変えずに通る（要件 AC-18）。
-   `runpr.md` と `fixpr.md` の差分が要件 AC-22 の変更に限られることは、前後の関係を述べる受け入れ基準なので、差分の確かめ（`docs/dev/conventions/requirements_process.md` の「`diff` verification」）で確かめる。どの形にするかは、実装計画で決める。
-   利用ガイドの文（要件 AC-24）と ADR（要件 AC-26）は、PR のレビューで読む（`manual`）。
-   各テストは、確かめる実装を壊して失敗することを確かめ、そのことをコミットメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。

## 8. 実装の優先順位 (Implementation Priorities)

1.  `internal/fixprguard` に、`ReadBaseHead`・`CIChecksAt`・`ListWithin`・`JudgeHeadMatch`・`Validate` と、その型とテストを足す。
2.  `cmd/fixprguard` に `pr-state` を足し、位置引数の誤りの診断に詳細を付ける。テストも足す。
3.  利用ガイド（4 章・5 章）と、`cmd/fixprguard/docs_test.go` の値の表の確かめを足す。
4.  `runpr.md`・`fixpr.md`・`_context.md`・`_lib/harness.md`・`_lib/simple-process.md`・`_lib/pr-review-escalation.md` を切り替え、`internal/devguard/fixpr_docs_test.go` と `cmd/fixprguard/docs_test.go` の呼び出し箇所の確かめを直す。`package_reference.md` の行も足す。

4 は、利用者が `pr-state` を持つツールを `main` からインストールし直した後に、`main` へマージする必要がある。そうしないと、古いツールの `/runpr` が最初の呼び出しで止まる（4.2）。そのため、1〜3 と 4 は別の PR にすることを、実装計画で検討する。プロトコル番号は上げないので、1〜3 だけが入った `main` の文書は、今の単独のサブコマンドで動き続ける。1〜3 が `main` に入った後に `pr-state` の取り決めを変えるときは、プロトコル番号を上げる（5.2 の残る危険）。

## 9. 将来の拡張性 (Future Extensibility)

-   **並べて読むこと:** #1378 で `mentions` の中の読み取りを並べた後、項目を並べるかを決める。並べても、出力の形と項目ごとの結果は変わらない。`head` を先に確かめる順序（要件 AC-09）は保つ。
-   **ツール側の待機（#1381）と次の 1 手（#1384）:** どちらも `pr-state` の項目の読み取りと `JudgeHeadMatch` を使う前提である（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の「結果」）。待機の規則と次の 1 手の決め方は、それぞれの issue で決める。
-   **項目を足すとき:** 項目の名前、値のフラグ、読む順序の位置、`headMatch` に入れるか（head を持つか）を決める。単独のサブコマンドと同じ関数を呼ぶ原則（1.1）を保つ。

## 付録 A. 要件の受け入れ基準と設計の対応

| 受け入れ基準 | 設計 |
|---|---|
| AC-01〜AC-04 | 3.1・3.2・3.3。要件 AC-04 は「`review-state` 以外の同じ項目が 2 つある」を誤りとする。本書は `--read review-state` の重複も誤りとし、複数の行は `--review` の繰り返しで指定する（要件 AC-03 を満たす）。`--head` と `--read review-state` の組み合わせは受け付けるが、文書の呼び出しでは使わない（3.1・6.1） |
| AC-05・AC-06 | 1.1・3.3・3.5・7.2 |
| AC-07 | 3.3・4.1・5.2・7.3 |
| AC-08 | 1.2（H-05）・5.3 |
| AC-09・AC-10 | 3.3・3.5。`head` を指定しないとき、`list` は `GitHub.List` の中で `head` と同じ確認をする（`internal/fixprguard/github.go:473-477`） |
| AC-11〜AC-15 | 3.4 |
| AC-16・AC-17 | 3.3・4.1 |
| AC-18 | 2.2・7.5 |
| AC-19 | 4.2 |
| AC-20〜AC-22 | 4.3・6.1・6.2・6.3。head の一致を読むことで変わる場面は、4.3 の「head の比べがなかった場面」と 3.4 の「今の手順との違い」 |
| AC-23 | 3.5 |
| AC-24・AC-25 | 2.2・4.1・4.2・6.1 |
| AC-26 | 1.2。ADR-0015 の決定 4 は要件の PR で足してあり、本書の決定はそれを変えない |

## 付録 B. 設計への申し送り（design_handoff.md）の扱い

| 項目 | 扱い |
|---|---|
| H-01: 名前、フラグ、出力の形 | 名前は `pr-state`、指定は `--read` と値のフラグ（1.2、3.1・3.2）。出力は 3.3、head の一致は 3.4、終了コード `1` の診断は 4.1 |
| H-02: 並べるか順に読むか、全体の上限 | 順に読み、全体は 8 分、呼び出し側は 9 分（1.2、3.5）。Antigravity と OpenCode での時間の上限の付け方も 3.5 で定めた |
| H-03: 比べのもとにする head の求め方 | `--head` がなければ REST の `pulls/<n>` の `head.sha` を 1 回読む。`review-state` の head をもとにしない理由は 1.2。求められないときの `ci-checks` は、同じ理由の `unreadable`（3.4） |
| H-04: 呼び出し箇所ごとの組とガードのテスト | 1 項目の箇所も `pr-state` にする（1.2）。組は 6.1、呼び出し側の読み方は 4.3、到着時の CI の結果の使い方は 6.2、古いツールの見分け方は 4.2、ガードのテストは 7.4、`fixpr.md` の Phase 0 は 6.3、`_lib/simple-process.md` と `_lib/pr-review-escalation.md` は 6.1 |
| H-05: `CLAUDE.md` の例外の文 | 書き足さない（1.2、5.3） |

## 変更履歴

- 2026-12-10 承認（isseis、#1389）
