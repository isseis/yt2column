# アーキテクチャ設計書：fixprguard の応答の上限をテストから小さくできるようにし、上限を確かめるテストのメモリを減らす

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-15 |
| Review date | 2026-12-16 |
| Reviewer | isseis |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件」）の F-001〜F-004 を、`internal/fixprguard` のどこに、どの形で実現するかを定める。行番号の引用は、コミット `4a5d4e2d2da5` の時点のものである。

今の `internal/fixprguard` は、GitHub の 1 つの応答の長さを、パッケージの定数 `maxResponseBytes = 16 << 20`（`internal/fixprguard/threads.go:25-26`）と比べている。比べる箇所は要件 §1 の表の 12 か所である。本書の設計では、上限を `GitHub` の非公開のフィールドに持たせる。2 つの構築関数は、そのフィールドに定数 `maxResponseBytes` を入れる。12 か所の判定は、定数ではなくそのフィールドの値と比べる。テストは、`test` ビルドタグのファイルに置く補助だけを通して、そのフィールドを小さい値に変える。

### 1.1. 設計原則

- **上限を持つ単位:** 上限はパッケージの状態ではなく、`GitHub` の 1 つの値が持つ。そのため、テストが自分の `GitHub` の上限を変えても、並行に走るほかのテストの `GitHub` には届かない（要件 AC-03）。
- **本番の上限の定義は 1 か所:** 16 MiB の値は、今の定数 `maxResponseBytes`（`internal/fixprguard/threads.go:26`）だけで定義する。ビルドタグのないファイルに置き、テストのビルドでも値を変えない。`NewGitHub`・`NewGitHubWithoutReviewer` は、どちらもこの定数をフィールドに入れる（要件 AC-05）。
- **上限を変える経路の置き場所:** 上限を変える経路は、テストのビルドにだけ置く。上限を書き換える補助は、`//go:build test` のファイルに置く非公開のメソッドだけである。本番のコードには、上限を設定する公開の関数・メソッド・フィールドも、フラグ・環境変数・設定の読み取りも加えない（要件 AC-04）。
- **上限を変える向き:** 上限を緩める向きには変えられない。補助が受け入れるのは、1 以上 `maxResponseBytes` 以下の値だけである。それより大きい値も、1 未満の値も拒否する（要件 AC-02）。
- **判定の結果:** 判定の結果は変えない。12 か所の判定で変わるのは、比べる相手（定数か、渡された値か）だけである。上限を超えたときの番兵・種類、受け入れる応答の形は変えない（要件 AC-06）。
- **小さい上限を使う入力:** 小さい上限は、上限の境界の入力にだけ使う。上限を変えるのは、要件 §1 の 9 つのテスト関数の中で上限ちょうど・上限＋1 の入力を読む行とサブテストと、上限を設定する補助そのもののテスト（7.1 の AC-02 のテスト）だけである。それ以外の行とテストは、今のとおり 16 MiB の上限で動く（要件 AC-03・AC-07）。

### 1.2. 設計の際に決めたこと（2026-12-15）

**人に問うて決めたこと:** 次の 4 つは、人が推奨のとおりに選んだ。

- **受け手のない関数への上限の渡し方（H-01）:** メソッドでない関数（以下「受け手のない関数」）である `graphqlData`・`parseLimitsResponse`・`postedCommentID` に、上限を表す `int` の引数 `responseCap` を足す。`graphqlData` を呼ぶ受け手のない関数 `parseThreadPage`・`parseCommitsPage` にも、同じ引数を足す。呼び出し元の `*GitHub` と `*reviewReader` のメソッドは、自分の `GitHub` の上限をその引数に渡す（3.2）。
  - 理由: 解析の関数は、受け取ったバイト列だけを見る純粋な関数のまま残る。テストから解析の関数を直接呼ぶ箇所（`internal/fixprguard/test_helpers.go:295`、`internal/fixprguard/limits_test.go:331`）も、`GitHub` を作らずに上限を明示して呼べる。
  - 採らなかった案: これらの関数を `*GitHub` のメソッドに変える案。引数は増えないが、解析の関数が `GitHub` に依存し、直接呼ぶテストにも `GitHub` が必要になる。
  - ADR: なし（1 つのパッケージの中の関数の形であり、ほかのタスクや部品を縛らない）。
- **本番の上限の大きさで確かめる代表の読み取り（H-03）:** `NewGitHub` で作った `GitHub` の `List` にする（7.1）。
  - 理由: 設計への申し送り（H-03）が候補に挙げた読み取りである。要件定義の際の計測（`TestResponseSizeCap` 以外の 8 つを除いた実行）も、本番の上限の大きさの入力を `List` だけに残した形であり、変更の後の効果の見込みと合う。`List` は、上限を引数で受ける `graphqlData` を通る。そのため、フィールドから引数への受け渡しも、構築関数が入れた値も、1 つのテストで振る舞いとして確かめられる。
  - 採らなかった案: `NewGitHubWithoutReviewer` で作った `GitHub` の `PRReviewState` の `readUser`。本番のサブコマンドの多くはこちらの構築関数を使う（`cmd/fixprguard/main.go:670` など）。しかし、どちらの構築関数を選んでも、もう一方は同じ定数から値を得ることを静的に確かめる必要がある（7.4 の AC-05）。そのため、計測と合う `List` を選んだ。
  - ADR: なし（テストの選び方であり、このタスクの中で閉じる）。
- **`TestMain` の `testGCPercent`（H-06）:** 設定（`debug.SetGCPercent(10)`、`internal/fixprguard/testmain_test.go:25`・`:31`）は残す。説明の文（`internal/fixprguard/testmain_test.go:19-24`）だけを、本タスクの後の状態に合わせて直す（3.5）。
  - 理由: 設定は、テストが何を確かめるかを変えず、ガベージコレクションの頻度だけを変える。本タスクの後も、AC-08 のテストは 16 MiB の応答を作る。また、テストの補助やフィクスチャのヒープも残る。設定を外すかどうかを決めるには、設定ありとなしの計測を別に比べる必要がある。それは本タスクの範囲（応答の上限）の外である。
  - 採らなかった案: AC-10 の計測に設定なしの実行も加えて、このタスクの中で外すかどうかを決める案。計測の回数が倍になる。
  - ADR: なし。
- **不正な上限の値の拒否の示し方（H-02、要件 AC-02）:** 上限を設定する補助は、`ErrInvalidInput`（`internal/fixprguard/errors.go:18`）を包んだエラーを返し、上限を変えない（3.3）。テストの側は、そのエラーを見てテストを失敗させる。
  - 理由: 拒否したことを `errors.Is` でテストから確かめられる。
  - 採らなかった案: 補助が `testing.TB` を受け取り、`t.Fatal` で失敗させる案。拒否そのものをテストで確かめにくくなる。
  - ADR: なし。

**本書の中で決めたこと:** 次は、要件と今のコードから 1 つに定まる決定か、影響がこのタスクの中で閉じる決定なので、人に問わずに決めた。どれも ADR の対象でない。

- **上限を持つ場所（H-01）:** `GitHub` に非公開のフィールド `responseCap int` を足す（3.1）。
  - 理由: 12 か所の判定はどれも、`*GitHub` のメソッドの中か、そこから呼ばれる関数の中にある（2.2 の表）。`*reviewReader` は、作られるときに `g *GitHub` を受け取る（`internal/fixprguard/review_state.go:513-519`・`:533`、`internal/fixprguard/mentions.go:210`・`:278`）。そのため、`GitHub` に持たせれば、12 か所のすべてに上限が届く。
  - 採らなかった案（パッケージの変数を `test` ビルドタグの補助が書き換える）: 並行に走るテストの間で上限が混ざり、データ競合にもなる（要件 AC-03 に反する）。
  - 採らなかった案（`test` ビルドタグで定数の値を変える）: 要件 AC-05 は、16 MiB の定義がビルドタグの有無で変わらないことを求める。また、テストのビルドの中に 16 MiB の上限で動く `GitHub` がなくなり、AC-08 のテストを書けない。
- **定数の名前:** 16 MiB の定義は、今の `maxResponseBytes` のままにする。意味は「本番の応答の上限であり、テストが設定できる上限の最大値」になる。名前を変えると、要件 AC-06 の範囲の外の差分（名前を参照する箇所の書き換え）が増える。
- **テストの小さい上限の値（H-02）:** テストの定数 `testResponseCap` を 1 つ置き、値を 256 KiB（`256 << 10`）にする（3.4）。小さい上限を使うテストは、すべてこの値を使う。
  - 理由: 9 つのテスト関数が読む経路の途中には、応答の上限より小さいバイト数の上限が 2 つある。interaction limits の応答の本文の上限 `maxLimitsBodyBytes = 64 << 10`（`internal/fixprguard/limits.go:123`・`:307`）と、PR の説明などの本文の上限 `maxTextFileBytes = 64 << 10`（`internal/fixprguard/write.go:18`、`AppendPR` の経路では `:415`）である。256 KiB は、どちらの 64 KiB にもヘッダや JSON の外側を足した長さを十分に上回る。そのため、16 MiB のときと同じく、応答の上限が途中の上限より大きいという関係は変わらない。それでいて、入力の大きさは今の 1/64 になる。
  - 値をテストごとに変えない理由: 値が 1 つなら、上のような途中の上限との関係を 1 度確かめれば足りる。
- **小さい上限を設定する範囲（H-02）:** 上限ちょうど・上限＋1 の入力を読む行とサブテストにだけ設定し、表のほかの行には設定しない（3.4）。
  - 理由: 表には、上限による拒否と同じ番兵・種類を期待する、別の上限の行がある。例えば `TestReviewStateReadBounds` の `suites_over_the_limit`・`runs_over_the_limit` は、応答の上限と同じ `UnreadableLimit` を期待する（`internal/fixprguard/review_state_test.go:552` からの表）。表の全行に小さい上限を設定すると、そうした行の応答が今か後の編集で 256 KiB を超えたとき、応答の上限が先に拒否する。それでもテストは通るので、その行が確かめていた上限（`maxCheckRuns` など）を確かめなくなったことに気づけない。境界の行だけに設定すれば、この弱まりは起こらない。
- **上限を設定する時点（H-01）:** テストの補助が `GitHub` を作るときに上限を設定し、上限を設定した `GitHub` だけを呼び出し元に返す（3.3）。読み取りを始めた後の `GitHub` の上限を書き換える呼び出し方は作らない。
  - 理由: `PRMentions` は、同じ `GitHub` を複数のゴルーチンから読む（`internal/fixprguard/mentions.go:264-280`）。作った後に上限を書き換えられる形だと、書き換えが読み取りと重なればデータ競合になる。上限を小さくするテストでは、この順序を補助の形で保つ。補助の外から `setResponseCap` を呼ぶことも、テストのファイルから `responseCap` に直接値を入れることもコンパイラが禁じないので、呼ぶ箇所を補助と AC-02 のテストに限ること、`responseCap` に値を入れる箇所を 2 つの構築関数と `setResponseCap` の中に限ることは、7.4 の AC-03 の静的な確認で確かめる。また、`runReviewStateStepsFor`（`internal/fixprguard/test_helpers_review.go:504-513`）は `GitHub` を作ってすぐ読むので、呼び出し元には上限を設定する機会がない。上限を補助に渡す形なら、この補助にも同じ方法で上限を渡せる。

**ADR の変更:** なし。要件の判断のとおり、上限をテストから変える経路は 1 つのパッケージのテストの中で閉じ、ほかのタスクや部品を縛らない。本番の上限と拒否のしかたは変わらないので、[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の守りも変わらない。

### 1.3. 概念モデル

上限の値がどこで決まり、どこで比べられるかを示す。矢印 A → B は「A の値が B に渡る」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CONST[("定数 maxResponseBytes<br>(16 MiB, threads.go)")]
    TCAP[("テストの定数 testResponseCap<br>(256 KiB, //go:build test)")]
    CTOR["NewGitHub /<br>NewGitHubWithoutReviewer"]
    FIELD[("GitHub.responseCap")]
    SETTER["GitHub.setResponseCap<br>(//go:build test)"]
    CHECKS["12 か所の判定"]

    CONST --> CTOR
    CTOR --> FIELD
    TCAP --> SETTER
    CONST -->|"最大値"| SETTER
    SETTER --> FIELD
    FIELD --> CHECKS

    class CONST,TCAP,FIELD data
    class CTOR,CHECKS,SETTER enhanced

    subgraph Legend["Legend"]
        L1[("値")]
        L2["変える、または加える関数・判定"]
    end
    class L1 data
    class L2 enhanced
```

`setResponseCap` と `testResponseCap` は、テストのビルドにだけある。`setResponseCap` を呼ぶのは、`GitHub` を作るテストの補助と、補助そのものを確かめる AC-02 のテストだけである（3.3）。本番のビルドでは、`GitHub.responseCap` に値を入れるのは 2 つの構築関数だけである。

## 2. システム構成 (System Structure)

### 2.1. 全体の構成

変えるのは `internal/fixprguard` だけである。`cmd/fixprguard` は変えない。構築関数の呼び出し方（`cmd/fixprguard/main.go:641`・`:670` ほか、`cmd/fixprguard/pr_state.go:321`・`:323`、`cmd/fixprguard/relay.go:95` ほか）も引数も変わらないためである。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CMD["cmd/fixprguard"]
    GH["internal/fixprguard<br>GitHub と構築関数"]
    RR["internal/fixprguard<br>reviewReader"]
    PARSE["internal/fixprguard<br>受け手のない解析の関数"]
    TH["internal/fixprguard<br>テストの補助 (//go:build test)"]
    TESTS["internal/fixprguard<br>9 つのテスト関数と AC-08 のテスト"]

    CMD -->|"構築関数を呼ぶ"| GH
    GH -->|"g を渡して作る"| RR
    GH -->|"上限を引数で渡す"| PARSE
    RR -->|"上限を引数で渡す"| PARSE
    TESTS -->|"上限を渡して GitHub を作らせる"| TH
    TH -->|"作った GitHub の上限を書き換える"| GH

    class CMD process
    class GH,RR,PARSE,TH,TESTS enhanced

    subgraph Legend["Legend"]
        L1["変えない部品"]
        L2["変える、または加える部品"]
    end
    class L1 process
    class L2 enhanced
```

矢印 A → B は「A が B を呼ぶ、または B に値を渡す」を表す。`cmd/fixprguard` → `GitHub` と `GitHub` → `reviewReader` の矢印は今もある関係であり、ほかの矢印は本タスクで加えるか変える関係である。

### 2.2. コンポーネントの配置

12 か所の判定が、どの関数の中にあり、上限をどこから得るかを示す。「上限の出どころ」の列が、本タスクで変える点である。

| 箇所 | 関数 | 種類 | 上限の出どころ |
|---|---|---|---|
| `internal/fixprguard/github.go:138` | `(*GitHub).Head` | `*GitHub` のメソッド | `g.responseCap` |
| `internal/fixprguard/github.go:176` | `(*GitHub).prViewString` | `*GitHub` のメソッド | `g.responseCap` |
| `internal/fixprguard/github.go:227` | `(*GitHub).currentPRDigits` | `*GitHub` のメソッド | `g.responseCap` |
| `internal/fixprguard/pr_state.go:78` | `(*GitHub).ReadBaseHead` | `*GitHub` のメソッド | `g.responseCap` |
| `internal/fixprguard/relay_pr.go:113` | `(*GitHub).relayPRConditions` | `*GitHub` のメソッド | `g.responseCap` |
| `internal/fixprguard/trust.go:145` | `(*GitHub).queryPermission` | `*GitHub` のメソッド | `g.responseCap` |
| `internal/fixprguard/review_state.go:615` | `(*reviewReader).readUser` | `*reviewReader` のメソッド | `r.g.responseCap` |
| `internal/fixprguard/review_state.go:650` | `(*reviewReader).restGet` | `*reviewReader` のメソッド | `r.g.responseCap` |
| `internal/fixprguard/review_state.go:914` | `(*reviewReader).readRuns` | `*reviewReader` のメソッド | `r.g.responseCap` |
| `internal/fixprguard/limits.go:249` | `parseLimitsResponse` | 受け手のない関数 | 引数。呼び出し元 `(*GitHub).readInteractionLimits`（`internal/fixprguard/limits.go:191`・`:207`）が `g.responseCap` を渡す |
| `internal/fixprguard/write.go:263` | `postedCommentID` | 受け手のない関数 | 引数。呼び出し元 `(*GitHub).postReply`（`internal/fixprguard/write.go:241`・`:254`）が `g.responseCap` を渡す |
| `internal/fixprguard/threads.go:193` | `graphqlData` | 受け手のない関数 | 引数。呼び出し元は下の表 |

`graphqlData` の呼び出し元は次の 4 つである。どれも、`GitHub` の上限を引数で渡す。

| 呼び出し元 | 箇所 | 上限の出どころ |
|---|---|---|
| `parseThreadPage`（受け手のない関数） | `internal/fixprguard/threads.go:206-207` | 引数。呼び出し元 `(*GitHub).fetchThreadPage`（`internal/fixprguard/threads.go:108`・`:117`）が `g.responseCap` を渡す。テストの補助（`internal/fixprguard/test_helpers.go:295`）も直接呼ぶ |
| `(*GitHub).fetchBodies` | `internal/fixprguard/threads.go:146`・`:151` | `g.responseCap` |
| `(*GitHub).resolveThread` | `internal/fixprguard/write.go:308`・`:313` | `g.responseCap` |
| `parseCommitsPage`（受け手のない関数） | `internal/fixprguard/review_state.go:942-943` | 引数。呼び出し元 `(*reviewReader).readRuns`（`internal/fixprguard/review_state.go:890`・`:917`）が `r.g.responseCap` を渡す |

`graphqlData`・`parseLimitsResponse`・`postedCommentID`・`parseThreadPage`・`parseCommitsPage` の呼び出し元は、上の表のものと、テストの側の 2 か所だけである（`grep -n 'graphqlData(\|parseLimitsResponse(\|postedCommentID(\|parseThreadPage(\|parseCommitsPage('` をコミット `4a5d4e2d2da5` の `internal/fixprguard` で調べた）。テストの側の 2 か所は、テストの補助の `parseThreadPage` の呼び出し（`internal/fixprguard/test_helpers.go:295`）と、9 つの外の `TestLimitsStageErrors` の `parseLimitsResponse` の呼び出し（`internal/fixprguard/limits_test.go:331`）である。どちらも上限の境界を確かめないので、引数に `maxResponseBytes` を渡す。

### 2.3. 変える・加えるファイル

| ファイル | 区分 | 役割と変更 |
|---|---|---|
| `internal/fixprguard/github.go` | 変更 | `GitHub` に `responseCap` を足し、2 つの構築関数が `maxResponseBytes` を入れる。`Head`・`prViewString`・`currentPRDigits` の判定と、`github.go:168` のコメント |
| `internal/fixprguard/threads.go` | 変更 | `maxResponseBytes` の注記。`graphqlData`・`parseThreadPage` の引数と、`fetchThreadPage`・`fetchBodies` の呼び出し |
| `internal/fixprguard/pr_state.go` | 変更 | `ReadBaseHead` の判定と `pr_state.go:52` のコメント |
| `internal/fixprguard/relay_pr.go` | 変更 | `relayPRConditions` の判定 |
| `internal/fixprguard/trust.go` | 変更 | `queryPermission` の判定 |
| `internal/fixprguard/review_state.go` | 変更 | `readUser`・`restGet`・`readRuns` の判定、`parseCommitsPage` の引数と呼び出し |
| `internal/fixprguard/limits.go` | 変更 | `parseLimitsResponse` の引数と、`readInteractionLimits` の呼び出し |
| `internal/fixprguard/write.go` | 変更 | `postedCommentID` の引数と `postReply` の呼び出し、`resolveThread` の `graphqlData` の呼び出し、`write.go:442` のコメント |
| `//go:build test` のテストの補助のファイル（今の `test_helpers.go`・`test_helpers_review.go`、または新しいファイル） | 変更または追加 | `setResponseCap`、`testResponseCap`、上限を受け取って `GitHub` を作る補助（3.3）。`test_helpers.go:295` の呼び出しに `maxResponseBytes` を渡す |
| `internal/fixprguard/threads_test.go`・`mentions_test.go`・`limits_test.go`・`trust_test.go`・`review_state_test.go`・`write_test.go`・`pr_state_test.go` | 変更 | 9 つのテスト関数の境界の行とサブテスト（3.4）と、それらが使う `_test.go` の中の補助・表の型（例えば `runMentionsOn`・`msInput`、`runLimits`・`limitsCase`）。`threads_test.go` には AC-08 のテストを、いずれかのテストのファイルには AC-02 のテストを足す。`limits_test.go:331` の呼び出しに `maxResponseBytes` を渡す |
| `internal/fixprguard/testmain_test.go` | 変更 | `testGCPercent` の説明（3.5） |

`internal/fixprguard/mentions.go` と `cmd/fixprguard` は変えない。`mentions.go` は `reviewReader` を作るだけで、上限の判定を持たないためである。どのファイルに補助とテストを置くかの細部は、実装計画書で決める。

### 2.4. データの流れ

上限の値が、構築から判定まで流れる順を示す。外側の `alt` の `else` の枠は、上限の境界の入力を読むテストだけが通る流れである。矢印は呼び出しと戻りの順を表す。

```mermaid
sequenceDiagram
    participant C as 呼び出し元（cmd/fixprguard またはテスト）
    participant H as テストの補助（//go:build test）
    participant K as NewGitHub / NewGitHubWithoutReviewer
    participant G as GitHub
    participant P as 解析の関数（graphqlData など）

    alt 本番と、上限を変えないテスト
        C->>K: 構築関数を呼ぶ
        K->>G: responseCap = maxResponseBytes
    else 上限の境界の入力を読むテスト
        C->>H: 上限 testResponseCap を渡して GitHub を作らせる
        H->>K: 構築関数を呼ぶ
        K->>G: responseCap = maxResponseBytes
        H->>G: setResponseCap(testResponseCap)
        alt 1 以上 maxResponseBytes 以下
            G-->>H: nil（responseCap = testResponseCap）
        else 範囲の外
            G-->>H: ErrInvalidInput を包んだエラー（responseCap は変えない）
        end
        H-->>C: 上限を設定した GitHub
    end
    C->>G: 読み取り（List など）
    G->>G: gh を走らせて応答を得る
    alt 判定が GitHub か reviewReader のメソッドの中にある
        G->>G: len(応答) を responseCap と比べる
    else 判定が受け手のない関数の中にある
        G->>P: 応答と responseCap を渡す
        P->>P: len(応答) を引数 responseCap と比べる
    end
```

上限は、補助が `GitHub` を作る中で、最初の読み取りより前に設定する。補助は、読み取りが始まった後に上限を変える呼び出し方を提供しない（3.3）。

## 3. コンポーネント設計 (Component Design)

### 3.1. `GitHub` の上限のフィールド（要件 AC-04・AC-05・AC-06）

- `GitHub`（`internal/fixprguard/github.go:31-34`）に、非公開のフィールド `responseCap int` を足す。意味は「この `GitHub` が受け入れる 1 つの応答の長さの最大値（バイト）」である。
- `NewGitHub`（`internal/fixprguard/github.go:38-46`）と `NewGitHubWithoutReviewer`（`internal/fixprguard/github.go:53-58`）は、どちらも `responseCap` に `maxResponseBytes` を入れる。2 つの構築関数のほかに、本番のコードで `responseCap` に値を入れる箇所はない。
- `maxResponseBytes`（`internal/fixprguard/threads.go:25-26`）は、ビルドタグのないファイルに置いたまま残す。その注記を「本番の応答の上限であり、テストが設定できる上限の最大値」という意味に直す。
- **ゼロ値:** 構築関数を通らずに作った `GitHub`（パッケージの中の構造体リテラル）は `responseCap` が 0 になり、空でない応答をすべて上限で拒否する。安全な側に倒れるので、ゼロ値を 16 MiB と読み替える規則は置かない。コミット `4a5d4e2d2da5` の時点で、構造体リテラルで `GitHub` を作る箇所は、構築関数の 2 か所（`internal/fixprguard/github.go:45`・`:57`）のほかにない（テストのファイルを含めて `grep -n 'GitHub{'` で調べた）。

### 3.2. 判定と受け手のない関数の形（要件 AC-01・AC-05・AC-06）

- `*GitHub` のメソッドの 6 か所は、`len(out) > maxResponseBytes` を `len(out) > g.responseCap` に変える。`*reviewReader` のメソッドの 3 か所は、`r.g.responseCap` と比べる。
- 受け手のない関数には、応答のバイト列の直後に上限の引数 `responseCap int` を足す。引数の名前は `GitHub` のフィールドと同じ `responseCap` とし、`limit` は使わない。同じパッケージの interaction limits（`parseLimitsResponse` など）や `UnreadableLimit` の「limit」と紛れないようにするためである。形は次のとおりである（戻り値は変えない）。

```go
func graphqlData(out []byte, responseCap int) (strictjson.Object, error)
func parseThreadPage(out []byte, responseCap int) (threadPage, error)
func parseCommitsPage(out []byte, responseCap int, wantHead, reviewer, wantCheckName string) (commitsPage, error)
func parseLimitsResponse(out []byte, responseCap int) (limitsResponse, *limitsError)
func postedCommentID(out []byte, responseCap int) (int64, error)
```

- **引数に渡す値:** 本番のコードでこれらの関数を呼ぶ箇所（2.2 の表）は、`g.responseCap`、`r.g.responseCap`、または自分が受け取った `responseCap` の引数を、そのまま渡す。リテラルや定数は渡さない。定数 `maxResponseBytes` を直接渡してよいのは、上限の境界を確かめないテストの側の 2 か所（2.2）だけである。
- 上限を超えたときに返すもの（`rejected("response size")`、`failAt(UnverifiableOutputForm)`、`UnreadableLimit` など）は変えない。比べる式の向き（`>`。上限ちょうどは受け入れる）も変えない。
- `maxResponseBytes` を名指すコメント（`internal/fixprguard/github.go:168`、`internal/fixprguard/pr_state.go:52`、`internal/fixprguard/write.go:442`）は、「その `GitHub` の応答の上限」と読めるように直す。
- 本番のコードの差分は、上の 3 つ（判定の比べる相手、上限の受け渡し、コメント）と 3.1 のフィールド・構築関数・定数の注記に限る。これは要件 AC-06 の 3 つの分類に当たる。

### 3.3. テストから上限を設定する補助（要件 AC-02・AC-03・AC-04）

`//go:build test` のファイル（`_test.go` でないファイル）に、`*GitHub` の非公開のメソッド `setResponseCap` と、テストの定数 `testResponseCap`（3.4）を置く。`_test.go` でないファイルに置くのは、同じく `//go:build test` のファイルにある補助（`test_helpers_review.go` など）からも参照できるようにするためである。どのファイルに置くか（今の `internal/fixprguard/test_helpers.go` か、新しいファイルか）は実装計画書で決める。新しいファイルにするときは、`docs/dev/conventions/test_organization.md` の命名に従い `test_helpers_<category>.go` の名前にする。`TestFakesCarryBuildTag`（`internal/pipeline/pipeline_test.go:572`）と `TestRestrictedTypesBuiltByConstructors`（`internal/fixprguard/construction_test.go:311`）は、テストの補助のファイルを名前の頭の `test_helpers` で見分けるので、ほかの名前ではビルドタグの確認から外れ、本番のコードとして検査されるためである。

```go
// setResponseCap sets the response cap of g for a test. It accepts 1 through
// maxResponseBytes; any other value returns an error wrapping ErrInvalidInput
// and leaves the cap unchanged. Call it before the first read on g.
func (g *GitHub) setResponseCap(n int) error
```

- **受け入れる値:** 1 以上 `maxResponseBytes` 以下。この範囲の外の値は `ErrInvalidInput` を包んだエラーを返し、`responseCap` を変えない。上限を 16 MiB より大きくする経路は、ほかにもない（要件 AC-02）。
- **呼ぶ箇所:** `setResponseCap` を呼ぶのは、`GitHub` を作るテストの補助と、7.1 の AC-02 のテストだけである。補助は、上限を引数で受け取り、構築関数で作った `GitHub` に `setResponseCap` を呼んでから、その `GitHub` を返すか読み取りに使う。エラーが返ればテストを失敗させる。そのため、上限を書き換えるのはいつも、`GitHub` を作ったゴルーチンが最初の読み取りを始める前である。`GitHub` の読み取りの中には、複数のゴルーチンから同じ `GitHub` を読むもの（`PRMentions` の段の並行の読み取り、`internal/fixprguard/mentions.go:264-280`）があり、その途中で上限を書き換えるとデータ競合になる。この形により、上限を小さくするテストでは、そのデータ競合が起こらない。補助の外から呼ぶことも、テストのファイルから `responseCap` に直接値を入れることも型では禁じられないので、呼ぶ箇所が補助と AC-02 のテストに限られること、`responseCap` に値を入れる箇所が 2 つの構築関数と `setResponseCap` の中に限られることを、7.4 の AC-03 の静的な確認で確かめる（1.2）。
- **補助の形:** 今の `newTestGitHub`（`internal/fixprguard/test_helpers.go:245-259`）、`runReviewStateStepsFor`（`internal/fixprguard/test_helpers_review.go:504-513`）、`runMentionsOn`（`internal/fixprguard/mentions_test.go:260-270`。`GitHub` を作ってすぐ `PRMentions` を読む）に当たる、上限を受け取る補助を用意する。既存の補助を変えるか、上限を受け取る別の補助を足すかは、実装計画書で決める。どちらにしても、上限を渡さない呼び出しは今のとおり 16 MiB の `GitHub` を得る。上限の引数がいつも同じ値を受けると、`.golangci.yml` で有効な `unparam` が指摘しうるので、実装計画書はそれも踏まえて形を決める。
- **並行のテストとの関係:** 上限は `GitHub` の値ごとに持つので、あるテストが自分の `GitHub` の上限を変えても、ほかのテストの `GitHub` は 16 MiB のままである（要件 AC-03）。今のテストは、サブテストごとに `newTestGitHub` や `runReviewStateStepsFor` で自分の `GitHub` を作る。上限はパッケージの変数ではないので、テストの間で共有される書き込みはない。
- **本番のビルドとの関係:** このメソッドと定数は `test` ビルドタグのファイルにだけあり、`make install-fixprguard`（`go install ./cmd/fixprguard`、タグなし）が入れる `fixprguard` には含まれない（要件 AC-04）。

### 3.4. 小さい上限を使うテスト（要件 AC-07・AC-09）

- 定数 `testResponseCap = 256 << 10` を、`setResponseCap` と同じ `//go:build test` のファイルに 1 つ置く（値の理由は 1.2、置き場所の理由は 3.3）。
- 要件 §1 の 9 つのテスト関数は、上限の境界を確かめる入力を、`maxResponseBytes` ではなく `testResponseCap` から作る。上限ちょうどの入力は長さ `testResponseCap`、上限を超えた入力は長さ `testResponseCap + 1`（今 `maxResponseBytes` の長さの本文に外側を足して作っている入力は、同じく `testResponseCap` の長さの本文に外側を足す）にする。その入力を読む `GitHub` は、3.3 の補助に `testResponseCap` を渡して作る。
- **小さい上限を設定する範囲:** 9 つのテスト関数の中で、上限ちょうど・上限＋1 の入力を読む行とサブテストにだけ設定する。表のほかの行と、9 つの外のテストは、上限を渡さない呼び出しで 16 MiB の `GitHub` を使う（理由は 1.2、要件 AC-03）。行ごとに上限を渡す形（表の行に上限を持たせる、行の名前で補助を選ぶなど）は、実装計画書で決める。
- **境界の行のほかの段の応答:** 境界の行でも、上限を超えた入力の前に読む段の応答（例えば `PRReviewState` の利用者や PR の読み取り）は小さい上限と比べられる。コミット `4a5d4e2d2da5` の時点のそれらの応答は数 KiB 程度であり、256 KiB を大きく下回る。それらの段が先に上限で拒否されて、境界の入力の段に届かなくなっていないことは、7.1 の壊して確かめる手順で読み取りごとに確かめる。
- テスト関数・サブテスト・表の行は削除せず、期待する結果も変えない（要件 AC-07）。

### 3.5. `TestMain` の説明（H-06）

`testGCPercent` の値と `debug.SetGCPercent` の呼び出し（`internal/fixprguard/testmain_test.go:25`・`:31`）は変えない。説明（`internal/fixprguard/testmain_test.go:19-24`）は、「テストが 16 MiB の上限の大きさの応答を作る」という前提を、本タスクの後の状態（16 MiB の応答を作るのは本番の上限を確かめる 1 つのテストだけ）に合わせて直す。0156 の計測の記録への参照は残す。

### 3.6. 上限の大きさの入力を作るテストの数え直し（H-04）

要件 §1 の 9 つのテスト関数に見落としがないかを、コミット `4a5d4e2d2da5` の `internal/fixprguard` のテストのファイル・テストの補助・`internal/fixprguard/fixprguardtest` で数え直した。調べた語は、`maxResponseBytes`、`16 << 20`・`16<<20`、`1 << 24`・`1<<24`、`16777216`、`16 * 1024 * 1024`、ほかのバイト数の上限の名前（`maxDigestBytes`・`maxTargetFileBytes`・`maxTargetReadBytes`・`maxRelayResultBytes`）、上限の大きさを受け取る補助（`padded`・`paddedPullBody`）である。

- `maxResponseBytes` から入力を作る箇所は、要件 §1 の 9 つのテスト関数の行（`threads_test.go:153`・`:160`、`mentions_test.go:642`、`limits_test.go:215`、`trust_test.go:289`、`review_state_test.go:438`・`:618`、`write_test.go:851`、`pr_state_test.go:102`・`:127`）だけだった。
- 補助の `padded`（`limits_test.go:126`・`:197`）は `maxLimitsBodyBytes`（64 KiB）の大きさであり、`paddedPullBody` の呼び出しは `pr_state_test.go:102`・`:127` だけである。
- 1 MiB 以上の入力を作るほかの箇所は、スコープ外の上限のテストだけだった。`maxDigestBytes`（8 MiB、`changes_test.go:148-149`、`worktree_flow_test.go:180`）、`maxRelayResultBytes`（1 MiB、`relay_result_test.go:188`・`:227`、`relay_take_test.go:332`）、1 MiB の定数（`ignored_test.go:550`）である。`cmd/fixprguard/main_test.go:1801` の `16<<20+1` は、`internal/fixprguard` の外で、ファイルの大きさを `os.Truncate` で決めるテストである。

数え直しの結果、9 つのテスト関数に足すものはない。実装の後に AC-09 を確かめる静的な検索（7.4）で、同じ語を改めて調べる。テストのバイナリの関数ごとの最大常駐サイズの計測（申し送りの候補）は行わない。語の検索で数え直しが済み、AC-10 の前後の計測が全体の効果を示すためである。

## 4. エラーハンドリング設計 (Error Handling Design)

### 4.1. 上限を超えた応答

12 か所の判定が上限を超えた応答に返すものは、要件 §1 の表のとおりで変えない。番兵（`ErrResponseRejected`）も、種類（`BaseHeadRejected`・`CauseRejectedResponse`・`UnverifiableOutputForm`・`UnreadableLimit`）も、メッセージの語（`rejected("response size")` の `response size` など）も同じである。上限が 16 MiB でも、テストが設定した値でも、返すものは同じである（要件 AC-01）。

### 4.2. 不正な上限の値

`setResponseCap` は、範囲の外の値に、`ErrInvalidInput` を包んだエラーを返す。新しい番兵は足さない。`ErrInvalidInput` は、パッケージの中で「呼び出し元の渡した値が使えない」ことを表す既存の番兵であり（`internal/fixprguard/errors.go:18`、`NewGitHub` が使う `internal/fixprguard/github.go:40`・`:43`）、意味が合う。エラーの文は、拒否した理由（範囲の外）を示し、範囲の両端を含めてよい。テストの側は `errors.Is(err, ErrInvalidInput)` で確かめる。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. `docs/dev/security.md`

N/A。要件 §4.2 のとおり、本タスクは開発ツール `fixprguard` のテストの経路の変更であり、`docs/dev/security.md` の適用の条件（`yt-dlp` の起動、API キー、キャッシュ、LLM への送信、信頼しない文字列の埋め込み）のどれにも当たらない。

### 5.2. 信頼しない応答の大きさの上限

`fixprguard` は、`gh` の出力として受け取る GitHub の応答を信頼しない（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）。応答の上限は、その守りの 1 つである。本タスクの後も、本番の上限は 16 MiB のままで、外から緩める経路はない。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    GHOUT[("gh の出力<br>(信頼しない)")]
    CHECK["12 か所の判定<br>(responseCap と比べる)"]
    CTOR["構築関数<br>(maxResponseBytes を入れる)"]
    ENV[("フラグ・環境変数・設定")]
    SET["setResponseCap<br>(テストのビルドだけ)"]

    GHOUT --> CHECK
    CTOR --> CHECK
    SET -.->|"本番のビルドにない"| CHECK
    ENV -.->|"読まない"| CHECK

    class GHOUT,ENV data
    class CHECK,CTOR,SET enhanced

    subgraph Legend["Legend"]
        L1[("入力・外からの値")]
        L2["変える、または加える関数・判定"]
    end
    class L1 data
    class L2 enhanced
```

実線の矢印 A → B は「A の値が B に届く」を、点線の矢印 A -.-> B は「A の値は B に届かない」を表す。

| 脅威 | 守り |
|---|---|
| 本番の `fixprguard` の上限が、フラグや環境変数で緩められる | 上限を読むのは構築関数の定数だけで、フラグ・環境変数・設定を読む経路を足さない（要件 AC-04） |
| 本番のビルドに、上限を書き換える関数が残る | `setResponseCap` は `//go:build test` のファイルにだけ置き、非公開にする。`make install-fixprguard` はタグなしでビルドする（要件 AC-04） |
| 片方の構築関数だけ、上限が 16 MiB でなくなる | 2 つの構築関数がどちらも定数 `maxResponseBytes` を入れることを、静的に確かめる（7.4 の AC-05）。`NewGitHub` の側は AC-08 のテストでも振る舞いとして確かめる |
| 判定の一部が、フィールドでなく別の値と比べたまま残る | 12 か所と受け手のない関数の呼び出し元を 2.2 の表で列挙し、`maxResponseBytes` と比べる判定が残らないことを静的に確かめる（7.4 の AC-05） |
| 受け手のない関数を呼ぶ本番の箇所が、`GitHub` の上限でない値（リテラル、定数）を渡す | 本番のコードの呼び出しが `g.responseCap`・`r.g.responseCap`・受け取った引数だけを渡すことを、2.2 の表と突き合わせて静的に確かめる（7.4 の AC-05） |
| テストが上限を 16 MiB より大きくして、本番より緩い境界を確かめる | `setResponseCap` は `maxResponseBytes` を超える値を拒否する（要件 AC-02） |

上限を超えた応答の拒否のしかた、受け入れる応答の形、読む要素は変えない（要件 AC-06）。

## 6. 処理フロー詳細 (Processing Flow Details)

### 6.1. 上限の判定の流れ

1 つの読み取りが、応答の長さを判定するまでの流れを示す。矢印は処理の順を表す。この図は処理の順だけを示し、ノードを色で分けないので、凡例を置かない。

```mermaid
flowchart TD
    Start(["読み取りを呼ぶ"]) --> Run["gh を走らせる"]
    Run --> Failed{"gh は失敗したか"}
    Failed -->|"はい"| Fail(["今と同じ失敗の扱い"])
    Failed -->|"いいえ"| Where{"判定はどこにあるか"}
    Where -->|"GitHub / reviewReader の<br>メソッドの中"| CmpField["len(応答) と responseCap を比べる"]
    Where -->|"受け手のない関数の中"| Pass["responseCap を引数で渡す"]
    Pass --> CmpArg["len(応答) と引数を比べる"]
    CmpField --> Over{"上限を超えたか"}
    CmpArg --> Over
    Over -->|"はい"| Reject(["今と同じ番兵・種類で拒否"])
    Over -->|"いいえ"| Parse(["今と同じ解析に進む"])
```

`responseCap` は、本番と、上限を変えないテストでは 16 MiB（16777216 バイト）である。上限を渡して作った `GitHub`（9 つのテスト関数の境界の行とサブテスト、AC-02 のテスト）では、テストが設定した値である。

## 7. テスト戦略 (Test Strategy)

### 7.1. 単体テスト

- **小さい上限での境界（要件 AC-01・AC-07）:** 要件 §1 の 9 つのテスト関数の境界の行とサブテストを、3.4 のとおり `testResponseCap` で確かめるように変える。確かめる境界（上限ちょうどの受け入れ、上限＋1 の拒否）と期待する結果は、テスト関数ごとに今と同じである。
- **本番の上限での境界（要件 AC-08）:** `TestResponseSizeCap` とは別のテストを 1 つ足す。`newTestGitHub`（`NewGitHub` を通る）に上限を渡さずに作った `GitHub` の `List` に、長さ 16777216 バイトの応答を渡すと受け入れ、16777217 バイトの応答を渡すと `ErrResponseRejected` で拒否することを確かめる。入力は、今の `TestResponseSizeCap` と同じく、`stageOneResponse` を空白で埋めて作る（`internal/fixprguard/threads_test.go:147-150`）。長さは定数 `maxResponseBytes` ではなく、リテラル `16777216` から作る。定数を使うと、定数の値が変わったときにテストも一緒に変わり、本番の上限が 16 MiB であることを確かめられないためである。
- **上限を設定する補助（要件 AC-02）:** `setResponseCap` に 1 と `maxResponseBytes` を渡すと受け入れ、0・負の値・`maxResponseBytes + 1` を渡すと `ErrInvalidInput` を包んだエラーを返すことを確かめる。拒否が上限を変えないことは、16 MiB の入力を作らずに、振る舞いで確かめる。例えば、`testResponseCap` を設定した `GitHub` に範囲の外の値を渡して拒否された後も、長さ `testResponseCap` の応答を受け入れ、`testResponseCap + 1` の応答を拒否することである。フィールドの値を直接読んで比べる形はとらない。詳細は実装計画書で決める。
- **壊しての確かめ:** `CLAUDE.md` の「Testing Strategy」のとおり、加えたテストと変えたテストは、対象の振る舞いを壊すと失敗することを確かめ、そのことをコミットメッセージに書く。少なくとも次を行う。
  - 小さい上限で確かめる読み取りのそれぞれ（`List` の `graphqlData`、`PRMentions` の `restGet`、interaction limits の `parseLimitsResponse`、`queryPermission`、`PRReviewState` の `readUser`、`PRReviewState` の GraphQL の応答の判定、`AppendPR` の `prViewString`、`ReadBaseHead`）について、その判定を 1 つずつ `maxResponseBytes` との比べに戻し、その読み取りの小さい上限のテストが失敗すること。これで、上限を超えた入力が実際にその判定で拒否されていること（前の段で拒否されたり、別の上限が同じ結果を返したりしていないこと）を読み取りごとに確かめる。
  - 構築関数が入れる値を変えると、AC-08 のテストが失敗すること。
  - `setResponseCap` の範囲の検査を外すと、AC-02 のテストが失敗すること。

### 7.2. 統合テスト

なし。`cmd/fixprguard` のテストは、構築関数の呼び出し方が変わらないので、変えない。今のテストがそのまま通ることで、サブコマンドの振る舞いが変わらないことを確かめる。

### 7.3. セキュリティのテスト

7.1 の AC-08 のテストと AC-02 のテスト、7.4 の AC-04・AC-05 の静的な確認が、5.2 の守りを確かめる。並行のテストの間で上限が混ざらないこと（要件 AC-03）の主な根拠は、静的な事実である。上限はパッケージの変数ではなく `GitHub` の値ごとにあり、`setResponseCap` を呼ぶのは `GitHub` を作る補助と AC-02 のテストだけである（3.3）。CI のテストのジョブと `make test-race` の `-race` 付きの実行は、実際に起きた競合しか見つけないので、参考の証拠にとどまる。

### 7.4. 受け入れ基準の確かめ方

| AC | 確かめ方の種類 | 確かめること |
|---|---|---|
| AC-01 | test | 9 つのテスト関数の境界の行とサブテストが、`testResponseCap` で今と同じ境界と結果を確かめる（7.1） |
| AC-02 | test | `setResponseCap` の受け入れと拒否、拒否が上限を変えないこと（7.1） |
| AC-03 | static・test | 上限が `GitHub` の値ごとにあり、パッケージの変数を書き換えないこと。`setResponseCap` を呼ぶ箇所が 3.3 の範囲に限られること。テストのファイルを含めて、`responseCap` に値を入れる箇所が 2 つの構築関数と `setResponseCap` の中だけであること（static）。上限を渡さずに作った `GitHub` が 16 MiB の境界で判定すること（test、AC-08 のテスト）。`-race` 付きの実行は参考の証拠とする（7.3） |
| AC-04 | static | ビルドタグのないファイルに `responseCap` を書き換える箇所が構築関数の 2 か所だけであること。上限を設定する公開の名前がないこと。上限のためにフラグ・環境変数・設定を読む箇所がないこと |
| AC-05 | static・test | 12 か所の判定が `responseCap` かその受け渡しの引数と比べ、`maxResponseBytes` と直接比べる判定が残らないこと。受け手のない関数を呼ぶ本番の箇所が、`g.responseCap`・`r.g.responseCap`・受け取った引数だけを渡すこと（2.2 の表と突き合わせる）。2 つの構築関数が `maxResponseBytes` を入れること。`maxResponseBytes` がビルドタグのないファイルで 1 か所に定義されていること（static）。`NewGitHub` の側は AC-08 のテストでも確かめる（test） |
| AC-06 | diff | 本番のコードの差分が 3.2 の範囲に限られること |
| AC-07 | diff | 9 つのテスト関数とその表・補助の差分が、上限の変更・入力の大きさの変更・それに伴う補助の変更に限られ、関数・サブテスト・行の削除と期待する結果の変更がないこと |
| AC-08 | test | 7.1 の本番の上限での境界のテスト |
| AC-09 | static | 3.6 の語で `internal/fixprguard` のテストを検索し、16 MiB 以上の応答や出力を作るのが AC-08 のテストだけであること |
| AC-10 | manual | 7.5 の手順で前後を測って実装計画書に記録し、その記録を PR のレビューで読む |

AC-06 と AC-07 の `diff` の確かめ方は、タスクの `_checks/` に置く一時スクリプトにする。差分は Go のコードであり、`docs/dev/conventions/requirements_process.md` の「`diff` verification」は、記録した差分を読む形を、文書の小さい差分にだけ認めているためである。スクリプトは、同じ節の「Temporary scripts (`_checks/`)」の必須の性質を持ち、少なくとも次を確かめる。

- 差分のファイルの一覧が、2.3 の表のファイルとタスクの文書に限られること。
- 本番のファイルの差分が、3.1・3.2 の変更の形（上限の比べる相手、`responseCap` の引数と受け渡し、フィールドと構築関数、コメント）に限られること。
- 9 つのテスト関数から、`t.Run` の呼び出し・表の行・期待する結果が消えていないこと。

どの行をどの形として認めるかの細部は、実装計画書で決める。変更の小ささに見合う作りにし、Go の構文の完全な解析までは求めない。

### 7.5. 効果の計測（要件 AC-10、H-05）

申し送りの候補をとり、0156 §7.4 と同じ測り方にする。

- **前と後のコミット:** 「前」は本タスクの最初の実装のコミットの直前の `main` のコミット、「後」は計測の時点の、本タスクの最後の PR の head である。どちらのコミットも記録する。その間にマージで取り込んだ `main` の変更（ほかのタスクが足した `internal/fixprguard` のテストなど）も、測った差に含まれる。そうした変更があれば、記録にその旨を添える。
- **環境変数:** ビルドと実行の両方で、`GOGC`・`GOMEMLIMIT`・`GOMAXPROCS`・`GOFLAGS`・`GORACE` を外す（`env -u`）。`GOFLAGS` は実行の時ではなく `go` コマンドが読むので、ビルドの時に残っていると、例えば `-race` なしのつもりのバイナリが `-race` 付きでビルドされうる。`env -u` は `go env -w` で保存された設定（`GOENV` のファイル）を消さないので、測る前に、ビルドと同じく `GOFLAGS` を外した `env -u GOFLAGS go env GOFLAGS` が空であることを記録し、空でなければ測らずに止める。
- **ビルド:** それぞれのコミットのソースから、`go test -c -tags test` により `internal/fixprguard` のテストのバイナリを作る。`-race` 付きと `-race` なしの 2 つを作る。前のコミットのソースをどう取り出すかは実装計画書で決める（このリポジトリの設定がエージェントに禁じている `git worktree add` は使わない）。
- **実行:** それぞれのバイナリを、そのバイナリを作ったコミットの `internal/fixprguard` のディレクトリ（前は取り出した前のソースの、後は worktree の）で、上の環境変数を外して、`/usr/bin/time -l` の下でバイナリを走らせる。最大常駐サイズ（`maximum resident set size`）と実時間（`real`）を読む。テストのバイナリは起動したときの作業ディレクトリから自分のパッケージの `*.go` と `testdata/` を読む（`internal/fixprguard/fixprguardtest/isolate.go:55`）ので、取り出した前のソースは、交互の実行が終わるまで残す。
- **回数と順:** 前と後の 4 つのバイナリ（前後 × `-race` の有無）を、1 つのセッションの中で交互に（前・後・前・後・前・後）3 回ずつ走らせ、すべての値を記録する。日をまたいで測ると、機械の状態の違いが前後の差に混ざるためである。
- **条件と記録する環境:** ほかの worktree のテストが走っていない、空いた状態で測る（要件 §4.1）。Go の版、`PATH` で最初に見つかる `git` の場所、OS と機械を記録する。実時間は `git` の場所で大きく変わる（`CLAUDE.md` の「Development Notes」の xcrun のスタブ）ためである。
- **閾値:** 置かない。要件定義の際の見込み（`-race` 付きで約 0.49 GB、`-race` なしで約 0.15 GB）と比べた所見を、記録に添えてよい。

コマンドの正確な形と記録の書式は、実装計画書で決める。

## 8. 実装の優先順位 (Implementation Priorities)

1. **本番のコードの変更（AC-04〜AC-06）:** 3.1 と 3.2 の変更と、署名の変わる関数を直接呼ぶテストの側の 2 か所（2.2）に `maxResponseBytes` を渡す変更。この時点では、どのテストも上限を変えないので、今のテストがそのまま通る（16 MiB の入力のテストも通る）。
2. **補助と AC-02 のテスト:** 3.3 の `setResponseCap`・`testResponseCap`・上限を受け取る補助と、AC-02 のテスト。
3. **テストの変更（AC-01・AC-07〜AC-09）:** AC-08 のテストを足し、9 つのテスト関数の境界の行とサブテストを `testResponseCap` に変える。3.5 の `TestMain` の説明を直す。
4. **確かめと計測（AC-06・AC-07・AC-09・AC-10）:** 7.4 の静的な確認と `diff` の確かめ、7.5 の前後の計測。

PR の分け方は実装計画書で決める。手順 1 を手順 3 より先に置くのは、本番のコードの変更だけで今のテストが通ることを、テストを変える前に確かめるためである。

## 9. 将来の拡張性 (Future Extensibility)

- **判定を足すとき:** 新しい GitHub の応答の読み取りは、`g.responseCap`（受け手のない関数なら、引数で渡された上限）と比べる。そのテストは、3.3 の補助に `testResponseCap` を渡して作った `GitHub` で小さい上限の境界を確かめられ、16 MiB の入力を作らずに済む（要件 §4.5）。
- **ほかの上限:** `maxDigestBytes` などスコープ外の上限（要件 §2.3）に同じ仕組みを広げるときも、上限を値ごとに持ち、テストのビルドにだけ設定の経路を置く、という本書の形をそのまま使える。ただし、それらの上限は git の作業ツリーに書くファイルの大きさであり、上限を持つ値も `GitHub` ではないので、別のタスクで設計する。

## 付録 A. 要件の受け入れ基準と設計の対応

| AC | 設計の箇所 |
|---|---|
| AC-01 | 3.2、3.4、4.1、7.1 |
| AC-02 | 3.3、4.2、7.1 |
| AC-03 | 1.1、3.3、3.4、7.3 |
| AC-04 | 1.1、3.1、3.3、5.2、7.4 |
| AC-05 | 1.1、2.2、3.1、3.2、5.2、7.4 |
| AC-06 | 2.3、3.1、3.2、7.4 |
| AC-07 | 2.3、3.4、7.1、7.4 |
| AC-08 | 1.2、7.1 |
| AC-09 | 3.6、7.4 |
| AC-10 | 7.5、8 |

## 付録 B. 設計への申し送り（design_handoff.md）の扱い

| 項目 | 扱い |
|---|---|
| H-01 | 採った。上限を `GitHub` の非公開のフィールドに持たせ、2 つの構築関数が定数を入れ、受け手のない関数には引数で渡す（1.2、3.1、3.2） |
| H-02 | 採った。小さい上限は 256 KiB の定数 `testResponseCap` 1 つにそろえ、9 つのテスト関数の境界の行とサブテストにだけ使う。不正な値はエラーを返して拒否する（1.2、3.3、3.4、4.2） |
| H-03 | 採った。`NewGitHub` で作った `GitHub` の `List` を代表にし、`TestResponseSizeCap` とは別のテストを足す（1.2、7.1） |
| H-04 | 採った。語の検索で数え直し、9 つのテスト関数に足すものがないことを確かめた。関数ごとの最大常駐サイズの計測は行わない（3.6） |
| H-05 | 採った。0156 §7.4 と同じ測り方で、前後・`-race` の有無のそれぞれを 3 回ずつ測る（7.5） |
| H-06 | 採った。設定は残し、説明だけを直す。設定を外すかどうかの計測は本タスクで行わない（1.2、3.5） |

## 変更履歴

- 2026-12-16 承認（isseis、#1424）
