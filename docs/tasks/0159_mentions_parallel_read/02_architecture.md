# アーキテクチャ設計書：fixprguard mentions の GitHub 読み取りの並列化

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-09 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像 (Design Overview)

本書は、[01_requirements.md](01_requirements.md)（以下「要件書」）が定める `fixprguard mentions` の 3 つの読み取りの並列化を設計する。対象は、`internal/fixprguard` の `PRMentions` の中の進め方と、そのテストに使う偽の runner である。行番号は `origin/main` `317bd2df` で確かめた。以下の行番号もすべて同じである。

### 1.1. 設計原則

-   **変えるのは 3 つの読み取りの進め方だけ:** `repo` と `user` の段は、今と同じく直列に先に読む（AC-02）。その後の会話コメント・行コメント・PR レビューの 3 つの読み取りを、それぞれ別の goroutine で同時に始める（AC-01）。1 つの読み取りの中のページは、今と同じく `restPages`（`internal/fixprguard/review_state.go:689-713`）が 1 ページ目から順に読む。
-   **結果は直列の順に組み立てる:** 3 つの読み取りの結果は、終わった順ではなく、直列の順（`issue-comments` → `line-comments` → `reviews`）に並んだ「結果の枠」（§1.2 で定義）に入れる。出力の `mentions` の順序（AC-03）と、返す `stage` の選び方（AC-05）は、この枠の順だけで決める。
-   **失敗が 1 つでもあれば `ok` を返さない:** `ok` を返すのは、3 つの枠がどれも成功のときだけである。それ以外は、失敗した枠のうち直列の順で最初のものを `stage` として返す（§3.2）。
-   **取り消すのは順が後の読み取りだけ:** ある読み取りが失敗したら、それより順が後で、まだ結果が届いていない読み取りだけを取り消す。順が前の読み取りは終わるまで待つ（§3.3、H-02）。
-   **理由は読み取りが終わった時点で決める:** 失敗した読み取りの `reason` は、その読み取りが戻った直後に、その読み取りの goroutine の中で決める（AC-06）。
-   **起動した `gh` がすべて戻るまで返さない:** `PRMentions` は、3 つの読み取りの goroutine がすべて戻るのを待ってから結果を返す（AC-12）。
-   **共有の部品は変えない:** 読み取りごとに別の `reviewReader` を使う（§3.1、H-01）。`reviewReader` の型、`restGet`・`restPages`・`readUser`、`review-state` の処理は変えない（AC-10）。
-   **標準ライブラリだけで書く:** 本番のコードは goroutine・`context`・チャネルだけを使い、テストは `testing/synctest` も使う（要件書 §5）。

### 1.2. 用語と概念モデル

本書では、次の 2 つの語を区別して使う。

-   **読み取りの表:** 3 つの読み取りを直列の順に並べた表。各行は、段（`MentionScanStage`）と、その段の読み取りを行う関数の組である。関数は、その呼び出しの `user` と `req` を使うので、表は `PRMentions` の呼び出しごとに作る。
-   **結果の枠:** 読み取りの表の行と同じ順に並ぶ、3 つの置き場所。各読み取りの結果（成功して読んだ項目、または失敗とその理由）を入れる。

「段」は出力の `stage` が示す単位（要件書 §6）であり、「読み取り」はその段で行う、全ページの読み取りの処理を指す。取り消すのは読み取りであり、返すのは段である。本書の「取り消す」は、要件書の「中断する」と同じ意味である。また、本書の「偽の runner」は、要件書の「偽の実行器」と同じものを指す。H-01〜H-04 は、要件書の段階で挙がった設計への申し送り（[design_handoff.md](design_handoff.md)）の番号であり、本書での扱いは §3.7 にまとめる。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    REPO["段 repo<br>(ghci.ResolveRepo)"]
    USER["段 user<br>(readUser)"]
    IC["読み取り issue-comments"]
    LC["読み取り line-comments"]
    RV["読み取り reviews"]
    SLOTS[("結果の枠<br>(直列の順に 3 つ)")]
    OUT[("MentionScanResult")]

    REPO --> USER
    USER --> IC
    USER --> LC
    USER --> RV
    IC -.->|"結果"| SLOTS
    LC -.->|"結果"| SLOTS
    RV -.->|"結果"| SLOTS
    SLOTS -.->|"組み立て"| OUT

    class REPO,USER process
    class IC,LC,RV enhanced
    class SLOTS,OUT data

    subgraph Legend["凡例"]
        L1["変えない部品"]
        L2["本タスクで変える・足す部品"]
        L3[("データ")]
    end
    class L1 process
    class L2 enhanced
    class L3 data
```

実線の矢印 A → B は、「B は A が成功して終わった後に始まる」ことを表す。`user` から 3 つの読み取りへの 3 本の実線は、3 つが互いを待たずに始まることを表す。点線の矢印 A ⇢ B は、A の結果が B に入ることを表す。

### 1.3. 設計の際に決めたこと（2026-12-09）

-   **失敗したときの取り消しの範囲（H-02）:** ある読み取りが失敗したら、それより順が後で、まだ結果が届いていない読み取りだけを取り消す。順が前の読み取りは、終わるまで待つ。返す段は、失敗した枠のうち直列の順で最初のものとする（§3.2・§3.3）。理由: 順が前の読み取りを取り消すと、その読み取りが取り消しによる `call-failed` で終わり、直列のときと違う `stage` と `reason` を返しうる（AC-05・AC-11）。逆に、何も取り消さずに 3 つとも待つ案は仕組みが単純だが、失敗が決まった後も、最長で期限（2 分）まで待つことがある。人は推奨どおりに選んだ。ADR: なし（`PRMentions` の中で閉じ、ほかのタスクや部品を縛らない）。
-   **読み取りごとの `reviewReader`（H-01）:** 3 つの読み取りは、それぞれ専用の `reviewReader` を使う。`g`・`repo`・`pr` には、3 つとも同じ値を入れる。理由: `restGet` が書き込む `r.now`（`review_state.go:656`）を、3 つの読み取りが共有しなくなる。共有の部品を変えないので、`review-state` の振る舞いが変わらない（AC-10）。`r.now` への書き込みを排他制御で守る案は、`review_state.go` を変えることになり、AC-10 を確かめる範囲が広がるので採らない。人は推奨どおりに選んだ。ADR: なし（同上）。
-   **テストに使う偽の runner（H-03）:** `internal/cmdrunner/testutil` に、新しい偽の runner を足す（§3.4）。既存の `Fake` は変えない。理由: `Fake` は多くのパッケージのテストが使う部品で、直列を前提にしている（`internal/cmdrunner/testutil/mocks.go:32-81`）。これに手を入れると、ほかのテストの振る舞いが変わりうる。`cmd/fixprguard` のテスト（`TestMentionsRun`、`cmd/fixprguard/main_test.go:751`）も同じ偽の runner を使うので、`internal/fixprguard` のテストの中だけに置く案は採らない。人は推奨どおりに選んだ。ADR: なし（テストだけの部品で、ほかのタスクを縛らない）。
-   **H-04（二次レート制限）は新たに決めることがない:** 制限の応答を区別しないこと、`/runpr` の呼び直しの間隔を変えないことは、要件定義で決まっている（要件書 §1・4.3）。本書は、それが出力の契約を変えないことを §5.3 で確かめるだけである。

本書のどの決定も、[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 3 にある例外（すでに行っている読み取りだけの `gh` の呼び出しを同時に進める変更は、契約を変えない）の範囲に収まる。例外そのものは、要件定義の PR（#1385）で ADR-0014 に加えた。本書は、ADR を新しく作ることも、変えることもしない。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CMD["cmd/fixprguard<br>mentions"]
    PM["fixprguard.GitHub<br>PRMentions"]
    RR["reviewReader"]
    RUN["cmdrunner.InputRunner"]
    GH["gh"]
    CF["cmdrunnertestutil<br>ConcurrentFake"]

    CMD -->|"呼ぶ"| PM
    PM -->|"読み取りごとに作って使う"| RR
    RR -->|"呼ぶ"| RUN
    RUN -->|"起動する"| GH
    CF -.->|"テストで RUN に代わる"| RUN

    class CMD,RR,RUN,GH process
    class PM,CF enhanced

    subgraph Legend["凡例"]
        L1["変えない部品"]
        L2["本タスクで変える・足す部品"]
    end
    class L1 process
    class L2 enhanced
```

実線の矢印 A → B は、A が B を呼ぶか作ることを表す。`cmd/fixprguard` → `PRMentions`（`cmd/fixprguard/main.go:728`）、`PRMentions` → `reviewReader`（`internal/fixprguard/mentions.go:210`）、`reviewReader` → runner（`review_state.go:603`・`:638`。`internal/fixprguard/github.go:68-76` の `runGH` を通る）は、今もある関係である。本タスクで変わるのは、`PRMentions` が作る `reviewReader` の数（1 つから、`user` の段で 1 つ、3 つの読み取りで 1 つずつの計 4 つ）だけである。点線の矢印は、テストでの置き換えを表す。

### 2.2. 変えるファイルと既存コードとの関係

| ファイル | 今の状態 | 本タスクでの扱い |
|---|---|---|
| `internal/fixprguard/mentions.go` の `PRMentions`（198-243 行） | 5 つの段を直列に読み、失敗した時点で `unreadableMentions` を返す | `repo` と `user` は今のまま。3 つの読み取りを、§3.1 の調整役で同時に進める |
| 同、`PRMentions` の下に足す非公開の型と関数 | ない | §3.1 の読み取りの表、結果の型、調整役を足す |
| 同、56-187 行（出力の型、JSON のメンバ名と値の定義） | — | 変えない（AC-08） |
| 同、`scanCommentMentions`・`scanReviewMentions`・`classifyMention` 以下（329 行以降） | 1 つの `reviewReader` のメソッドとして呼ばれる | 変えない。読み取りごとの `reviewReader` から呼ぶ |
| `internal/fixprguard/review_state.go` | `reviewReader`・`restGet`・`restPages`・`readUser` を、`review-state` と `mentions` で共有する | 変えない（AC-10） |
| `internal/fixprguard/types.go:21` の `Protocol` | `12` | 変えない（AC-08） |
| `cmd/fixprguard` のテストでないコード | `mentions` の引数・出力・終了コードを決める | 変えない（AC-08） |
| `internal/cmdrunner/testutil/mocks.go` | 直列の偽の runner `Fake` と `Step`・`TB` を持つ | §3.4 の `ConcurrentFake` を足す（テスト用の偽の実装は `testutil/mocks.go` に置く、`docs/dev/conventions/test_organization.md`）。`Fake`・`Step`・`TB` は変えない |
| `internal/cmdrunner/testutil/mocks_test.go` | `Fake` 自身のテスト | `ConcurrentFake` 自身のテストを足す（§7.1） |
| `internal/fixprguard/mentions_test.go` | `msInput.steps`（162-211 行）が直列の手順を作り、`runMentionsCtx`（218-229 行）が `Fake` に渡す | 偽の runner の作りと呼び出し方だけを変える（AC-13、§7.2）。並列化のテストを足す（§7.1） |
| `cmd/fixprguard/test_helpers.go` | `newTestRun`（284-299 行）が `gh` の手順を `Fake` に渡す | `newTestRun` の引数と振る舞いは変えない。`gh` に任意の `cmdrunner.InputRunner` を渡せる補助を、別の関数として足す |
| `cmd/fixprguard/main_test.go` の `TestMentionsRun` | 2 つの事例とも `Fake` を使う | 事例の表に、`gh` の runner を持つ項目を足す。`ok` の事例だけ `ConcurrentFake` を使う（AC-13） |
| `docs/dev/guides/fixprguard_guide.md` の 5 章 `mentions`（432 行からの節） | 直列を前提に書いている | AC-09 の 2 点を書き足す（§3.6） |
| `docs/dev/conventions/package_reference.md:148` | `internal/cmdrunner/testutil` の行が `Fake` だけを挙げる | `ConcurrentFake` を書き足す |

`internal/cmdrunner/testutil` は、ビルドタグ `test` の付いたテスト専用のパッケージである（`mocks.go:1`）。AC-08 は、`fixprguard` のコードの差分を「`mentions` の 3 つの読み取りを進める処理」と「テスト」に限っている。`ConcurrentFake` はテストの側に数える。

### 2.3. データの流れ

次の図は、3 つの読み取りがどれも成功するときの流れである。失敗のときの流れは §6 に示す。

```mermaid
sequenceDiagram
    participant C as cmd/fixprguard
    participant P as PRMentions（調整役）
    participant I as 読み取り issue-comments
    participant L as 読み取り line-comments
    participant R as 読み取り reviews
    participant G as gh

    C->>P: PRMentions(ctx, req)
    P->>G: repo view（段 repo）
    G-->>P: owner/name
    P->>G: api user（段 user）
    G-->>P: login
    par 同時に始める
        P->>I: 開始（専用の reviewReader と取り消し用の context）
        I->>G: issues/N/comments の各ページ
        G-->>I: 応答
        I-->>P: 結果
    and
        P->>L: 開始
        L->>G: pulls/N/comments の各ページ
        G-->>L: 応答
        L-->>P: 結果
    and
        P->>R: 開始
        R->>G: pulls/N/reviews の各ページ
        G-->>R: 応答
        R-->>P: 結果
    end
    P->>P: 3 つの結果がそろうまで待ち、結果の枠の順に組み立てる
    P-->>C: MentionScanResult
```

実線の矢印は呼び出しか開始を、破線の矢印は戻りを表す。`par` の 3 つの区画は、互いの終わりを待たずに進む。

## 3. コンポーネント設計 (Component Design)

### 3.1. 読み取りの表と調整役

```go
// mentionRead is one row of the read table, in serial order.
type mentionRead struct {
	stage MentionScanStage
	scan  func(ctx context.Context, r *reviewReader) ([]MentionFinding, *reviewError)
}

// mentionReadResult is what one read ended with. ok is true only when the
// read succeeded, so the zero value is not a success. reason is set only
// when ok is false, and is judged when the read returns (AC-06).
type mentionReadResult struct {
	findings []MentionFinding
	ok       bool
	reason   UnreadableReason
}
```

`scan` は、渡された `reviewReader` で `scanCommentMentions` か `scanReviewMentions`（`mentions.go:329-421`）を呼ぶ。

調整役は、`PRMentions` を呼んだ goroutine そのものである。次のことを受け持つ。

-   **context の組み立て:** 呼び出し全体の期限の context（`mentions.go:202`、以下「期限の context」）から、読み取りごとに取り消せる context を 1 つずつ作る。`runGH` が呼び出しごとに足す期限（`github.go:69`）は今のまま残る。この期限が、期限の context の期限を超えることはない。
-   **読み取りの開始:** 読み取りの表の 3 行それぞれについて、専用の `reviewReader`（`g`・`repo`・`pr` は `user` の段のものと同じ値）と、その読み取りの context を渡して goroutine を始める。3 つとも、ほかの読み取りの終わりを待たずに始める（AC-01）。各 goroutine は `gh` を 1 本ずつ順に起動するので、同時に走る `gh` は 3 つまでである。
-   **結果の受け取り:** 各 goroutine は、読み取りが戻った直後に、失敗なら期限の context を見て `reason` を決める（今の `mentionFailureReason`、`mentions.go:274-279` と同じ判定）。そして、読み取りの表の行の番号と結果を、容量 3 のチャネルで調整役に送る。容量が 3 なので、送信は調整役が受け取らなくても止まらない。調整役は、結果を同じ番号の結果の枠に入れる。
-   **取り消し:** 受け取った結果が失敗なら、それより順が後で、まだ結果が届いていない読み取りの context を取り消す（§3.3）。
-   **待ち合わせと組み立て:** 3 つの結果がすべて届いてから、§3.2 の規則で結果を組み立てて返す。各 goroutine は、その読み取りの最後の `gh` が戻った後で結果を送るので、結果がすべて届いた時点で、起動した `gh` はすべて戻っている（AC-12）。

結果の枠は、調整役の goroutine だけが読み書きする。各読み取りの goroutine が使うのは、自分の `reviewReader` と、チャネルへの送信だけである。これにより、データの競合が起きない（`make test` の `-race` で確かめる、§7.1）。

`*GitHub` の値（`g`）は 3 つの読み取りで共有する。`GitHub` のフィールドは `run` と `reviewers` だけで（`github.go:31-34`）、読み取りの間はどちらも書き換えない。本番の runner（`cmdrunner.NewOS` が返す `osRunner`）は `opts` だけを持つ値で（`internal/cmdrunner/runner.go:96-98`）、呼び出しごとに出力のバッファを新しく作る（同 :106-107）。このため、複数の goroutine から同時に呼んでよい。`req` と `user` は、各読み取りが読むだけで書き換えない。

### 3.2. 返す結果の決め方

3 つの結果がすべて届いた後、調整役は次の規則で結果を決める。

1.  3 つの結果の枠がどれも成功なら、3 つの枠の `findings` を枠の順につないで、`MentionScanOK` を返す（AC-03）。
2.  そうでなければ、失敗した枠のうち直列の順で最初のものを選び、`unreadableMentions(その枠の reason, その枠の stage)` を返す。ほかの枠の `findings` は使わない（AC-04・AC-05）。

規則 1 の条件は「どの枠も成功」である。失敗した枠を探して見つからなかったことから成功とみなすのではなく、3 つの枠それぞれの `ok` が真であることを確かめる。`ok` のゼロ値は偽なので、結果の入っていない枠が成功に数えられることはない。また、調整役が取り消しを出すのは、順が前の枠に失敗の結果が入った後だけである。このため、取り消しをした呼び出しで規則 1 が成り立つことはなく、取り消しが `ok` を生むことはない。取り消された読み取りでも、最後の `gh` が取り消しより先に戻っていれば、その枠は成功になりうる。

**取り消した読み取りが返らないこと（AC-11）。** 規則 2 が選ぶ枠は、調整役が取り消した読み取りにはならない。調整役が読み取り j を取り消すのは、j より順が前の読み取り k の失敗を受け取った後だけである。したがって、取り消された読み取りの枠より順が前には、必ず失敗した枠がある。直列の順で最初の失敗した枠は、取り消された枠ではありえない。

この結果、返す `stage` と `reason` は、取り消しがなかった場合に各読み取りが得る結果を直列の順に並べて見たとき、直列のときが返すものと同じになる。順が前の読み取りは取り消さないので、その結果は取り消しの影響を受けない。

### 3.3. 取り消しと期限

| 出来事 | 調整役がすること | その読み取りの結果 |
|---|---|---|
| 読み取り k の失敗の結果を受け取った | k より順が後で、まだ結果が届いていない読み取りの context を取り消す | k の枠は失敗になる |
| 取り消した読み取りの `gh` が戻った | 結果を枠に入れる。失敗ならさらに後の読み取りを取り消すが、それらは取り消し済みである | 多くは失敗（`call-failed`）。§3.2 により、返す段には選ばれない |
| 取り消した読み取りが、次のページの `gh` を起動する前だった | 同上 | 取り消し済みの context で呼ぶので、`gh` は起動されずに失敗して戻る（標準ライブラリの `os/exec` の `(*Cmd).Start` は、context が終わっていればプロセスを起動せずに `ctx.Err()` を返す。`gh` は `exec.CommandContext` で起動する。`runner.go:145-146`・`cmd/fixprguard/main.go:277`） |
| 期限の context が期限を過ぎた | 期限そのものでは何もしない | 実行中の `gh` は期限で止まり、読み取りは `call-failed` で終わる。調整役がその失敗を受け取れば、1 行目と同じく後の読み取りを取り消す |

`reason` を決めるときに見るのは、期限の context であり、読み取りごとの context ではない。読み取りごとの context は、調整役が取り消すと `context.Canceled` になる。一方、`mentionFailureReason` が見るのは、期限を過ぎたかどうか（`context.DeadlineExceeded`）だけである。このため、取り消しを期限と取り違えない。

**取り消しにかかる時間。** 取り消した `gh` は、`exec.CommandContext` によって止められる。止めた後に出力のパイプが閉じるのを待つ時間は、`WaitDelay`（10 秒、`cmd/fixprguard/main.go:52`・`:277`）が上限である。このため、失敗のときに `PRMentions` が戻るまでの時間は、最長でこの分だけ延びうる。取り消す読み取りは最大 2 つで、2 つは同時に止まるので、延びは足し合わされない。

**期限の意味の変化。** 期限は、今と同じく呼び出し全体で 1 つ（2 分）である。ただし、直列のときは 3 つの読み取りの合計がこの期限に収まる必要があったが、同時に進めると、最も遅い読み取りが収まればよい。このため、直列のときは期限を過ぎて `call-failed` になった PR が、`ok` になることがある。これは止める判断を緩めない。`ok` になるのは、3 つの読み取りがどれも全ページを読み、今と同じ検査をすべて通したときだけだからである。

### 3.4. テスト用の偽の runner

`internal/cmdrunner/testutil` に、呼び出しの順ではなく、コマンドの名前と引数で応答を選ぶ偽の runner `ConcurrentFake` を足す。名前は、同じ `internal/fixprguard` のテストにある `gitRouter`（`internal/fixprguard/test_helpers_git.go:43`、git だけを本物に渡す別の目的の runner）と区別するために選んだ。

```go
// Route scripts the answer to one command, chosen by its Step's name and
// arguments instead of call order. A Route is answered at most once.
// Step.Effect is not supported; NewConcurrentFake reports a Route that sets it.
type Route struct {
	Step

	// Optional marks a call that may not happen, such as a read cancelled
	// before it starts. A Route that is not Optional must be called once.
	Optional bool

	// Release, when not nil, holds the answer until it is closed. While held,
	// a done ctx ends the call with ctx's error unless IgnoreContext is set.
	Release       <-chan struct{}
	IgnoreContext bool
}

// ErrorTB is the part of testing.TB that ConcurrentFake needs. It reports
// failures with Errorf, which is safe from any goroutine, never with Fatalf.
type ErrorTB interface {
	Helper()
	Cleanup(func())
	Errorf(format string, args ...any)
}

// ConcurrentFake is a cmdrunner.InputRunner that is safe for concurrent calls.
type ConcurrentFake struct{ /* unexported */ }

var _ cmdrunner.InputRunner = (*ConcurrentFake)(nil)

func NewConcurrentFake(t ErrorTB, routes ...Route) *ConcurrentFake
func (f *ConcurrentFake) Run(ctx context.Context, name string, args ...string) ([]byte, error)
func (f *ConcurrentFake) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)

// Calls lists the name and arguments of each started call, in start order.
func (f *ConcurrentFake) Calls() [][]string

// InFlight is the number of calls started but not yet returned;
// MaxInFlight is the largest InFlight seen.
func (f *ConcurrentFake) InFlight() int
func (f *ConcurrentFake) MaxInFlight() int

// Done reports a Route that is not Optional and was not called; it also runs
// at cleanup.
func (f *ConcurrentFake) Done()
```

`ConcurrentFake` の振る舞いは次のとおりである。

-   **応答の選び方:** 呼び出しの名前と引数が完全に一致する `Route` の応答を返す。どの `Route` にも一致しない呼び出しと、同じ `Route` への 2 回目の呼び出しは、`Errorf` で報告してエラーを返す。`Fatalf` は呼ばない（テストの goroutine 以外から呼べないため。H-03）。
-   **終わった context:** 呼ばれた時点で `ctx` が終わっていれば、`Route` を使わずに `ctx.Err()` を返す。呼び出しは始まったものとして数えない。本物の runner が、終わった context ではプロセスを起動しないこと（§3.3）に合わせる。
-   **応答を返す時点:** `Release` が `nil` なら、すぐに返す。そうでなければ、`Release` が閉じられるまで待つ。待つ間に `ctx` が終わったら、`IgnoreContext` でない限り `ctx.Err()` を返す。本物の `gh` が context で止められるときと同じく、読み取りは失敗する。
-   **同時の呼び出し:** 内部の状態（呼ばれた `Route`、呼び出しの記録、実行中の数、最大値）は排他制御で守る。
-   **終わりの確かめ:** `Done` は、`Optional` でない `Route` が呼ばれていなければ報告する。`NewConcurrentFake` は `Done` を `Cleanup` に登録する。

`Route` は既存の `Step`（`mocks.go:24-30`）を埋め込むので、`msInput.restSteps` のような既存の `Step` の組み立てをそのまま使える（§7.2）。`Fake` の型、`TB` インターフェース、振る舞いは変えない。

新しいテストでは、`ConcurrentFake` を標準ライブラリの `testing/synctest` の中で使う（§7.1）。synctest の中では、時計が仮想の時計になる。また、`synctest.Wait` で、ほかの goroutine がすべて止まるまで待てる。これにより、応答を返す順と、調整役が結果を受け取る順を、テストが決定的に決められる。`ConcurrentFake` が「呼び出しが n 本始まるまで待つ」仕組みを持たないのは、`synctest.Wait` がその役目を果たすためである。synctest はこのリポジトリのテストですでに使っている（`internal/ghci/ghci_test.go:1304` など）。

### 3.5. 変えないもの

-   `reviewReader` の型（`review_state.go:513-519`）と、`restGet`・`restPages`・`readUser`・`callFailure`。`review-state`（`PRReviewState`、`review_state.go:526-596`）は 1 つの `reviewReader` で直列に読み、`r.now` を出力に使う。本タスクはこの経路に触れないので、その出力と終了コードは変わらない（AC-10）。
-   各読み取りの中の検査（受け付ける形、拒否の理由、件数と大きさの上限、読むメンバ、厳格な JSON 検査）。`scanCommentMentions`・`scanReviewMentions`・`classifyMention` 以下を変えないので、今のまま変わらない（要件書 4.2）。
-   `repoErrorReason`・`mentionFailureReason`・`unreadableMentions` の判定。
-   `cmd/fixprguard` の `mentions` の処理（`main.go:710-738`）、引数、出力、終了コード、プロトコル番号（AC-08）。

### 3.6. ガイドへの追記

`docs/dev/guides/fixprguard_guide.md` の 5 章 `mentions` の節に、次の 2 点だけを書き足す（AC-09）。

1.  `repo` と `user` の段を順に読んだ後、3 つのエンドポイントを同時に読むこと。
2.  2 つ以上の段が失敗したときは、`issue-comments` → `line-comments` → `reviews` の順で最初の段を `stage` として返し、`reason` はその段の読み取りが終わった時点で決めること。ほかの段の失敗を受けて `fixprguard` 自身が取り消した読み取りは数えないこと。

出力のメンバ、状態の表、段の表は変えない。

### 3.7. 申し送りへの対応

| 項目 | 本書での扱い |
|---|---|
| H-01 3 つの読み取りが共有する状態 | 読み取りごとに `reviewReader` を作る（§1.3・§3.1）。`review-state` の出力が変わらないことは、既存のテストで確かめる（§7.2） |
| H-02 失敗したときに、ほかの読み取りを止めるか | 順が後の読み取りだけを取り消し、順が前の読み取りは待つ。返す段は失敗した枠のうち直列の順で最初のもので、取り消した読み取りはそれに選ばれない（§3.2）。期限による失敗と取り消しは、`reason` を決めるときに見る context を分けて区別する（§3.3） |
| H-03 テストの作り方 | `cmdrunnertestutil` に、引数で応答を選び、同時の呼び出しに安全で、context を受け取り、応答を返す時点を制御できる `ConcurrentFake` を足す（§3.4）。時刻の制御と順序の決定には `testing/synctest` を使う。各 AC のテストは §7.1 |
| H-04 二次レート制限 | 制限の応答（`403`・`429`）は、今と同じく `restGet` で `200` でない応答として `call-failed` になる（`review_state.go:649-651`）。出力の契約は変わらない（§5.3） |

## 4. エラーハンドリング設計 (Error Handling Design)

新しいエラーの型も、新しい `reason` の値も足さない。失敗は、今と同じく `unreadableMentions` の結果として返す。`PRMentions` がエラーを返すのは、引数の誤り（`ErrInvalidInput`）のときだけである（`mentions.go:193-201`）。

| 場合 | 返す `stage` | 返す `reason` |
|---|---|---|
| `repo` の段が失敗 | `repo` | `repoErrorReason`（今と同じ） |
| `user` の段が失敗 | `user` | `mentionFailureReason`（今と同じ） |
| 3 つの読み取りのうち 1 つ以上が失敗 | §3.2 の規則 2 で選んだ段 | その段の読み取りが終わった時点の `mentionFailureReason`（AC-06） |
| 3 つとも成功 | `""`（`MentionStageNone`） | `""` |

エラーの文言は出力に出ない。今と同じく、コメントや PR レビューの本文は、出力にもエラーにも入らない（AC-07）。調整役が扱うのは、読み取りの結果のうち `findings`・`ok`・`reason` だけで、本文や `gh` のエラーの文言は保持しない。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 条件付きのガイド

`docs/dev/security.md`: N/A。本タスクは、外部コマンドとしての `yt-dlp`、API キー、キャッシュのディレクトリ、LLM API への送信、プロンプトや記事への信頼できない文字列の埋め込みのどれにも触れない（要件書 4.2）。

### 5.2. 信頼の境界と脅威

3 つのエンドポイントの応答は、信頼できない入力である。本タスクは、その応答を読む処理（各読み取りの中の検査）を変えず、読み取りを進める順序だけを変える。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の守り（外部のアカウントのメンションを見つけたら止める）では、`/runpr` と `/fixpr` が `mentions` の `state` を読んで止めるかどうかを決める。本タスクはその判断を緩めない。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    RESP[("GitHub の応答<br>(信頼できない入力)")]
    SCAN["各読み取りの検査<br>(scanCommentMentions など)"]
    COORD["調整役<br>(PRMentions)"]
    OUT[("mentions の出力")]
    CALLER["/runpr・/fixpr"]

    RESP --> SCAN
    SCAN --> COORD
    COORD --> OUT
    OUT --> CALLER

    class RESP,OUT data
    class SCAN,CALLER process
    class COORD enhanced

    subgraph Legend["凡例"]
        L1[("データ")]
        L2["変えない部品"]
        L3["本タスクで変える・足す部品"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

矢印 A → B は、A の結果が B に渡ることを表す。

| 脅威 | 対策 |
|---|---|
| 同時に進めたことで、失敗した読み取りがあるのに `ok` を返す（止めるべき PR が進む） | `ok` は、3 つの枠がどれも成功のときだけ返す（§3.2 の規則 1）。取り消しは、順が前の枠に失敗が入った後にだけ出すので、取り消しが `ok` を生むことはない |
| ほかの読み取りの `findings` が、失敗のときに出力に混じる | 失敗のときは `unreadableMentions` が空の `mentions` を返し、枠の `findings` を使わない（AC-04） |
| 終わった順で `stage`・`reason` が変わり、`/runpr` の呼び直しの判断（`call-failed` なら呼び直す）が変わる | 返す段は枠の順だけで決め、`reason` はその段の読み取りが終わった時点で決める（AC-05・AC-06）。終わった順は結果に入らない |
| データの競合で結果が壊れる | 共有の状態を持たない（§3.1）。`-race` 付きのテストで確かめる（§7.1） |
| 本文が出力やエラーに漏れる | 調整役は本文を扱わない（§4、AC-07） |

### 5.3. 二次レート制限と資源（H-04）

同時に走る `gh api` は、1 本から 3 本に増える。制限の応答は `200` でないので、今と同じく `call-failed` になる。`mentions` はその応答を区別せず、待ち方を変える改善もしない（要件書 4.3）。このため、出力のメンバ・値・終了コードは変わらない（AC-08）。失敗のときのリクエストが増えることと、制限に当たった後の `/runpr` の呼び直しの間隔を変えないことは、要件定義で受け入れている。

使うメモリの最大値も、要件定義で受け入れている（要件書 4.3）。最悪の場合の目安は次のとおりである。

-   **`gh` の出力:** 実行中の `gh` の出力の保持は、1 本あたり標準出力と標準エラー出力のそれぞれ 32 MiB までである（`cmd/fixprguard/main.go:41-43`）。3 本が同時に持つと、合わせて 192 MiB までになる。
-   **解析中の応答:** 1 ページの応答は 16 MiB まで受け付ける（`internal/fixprguard/threads.go:26`）。最大 3 ページ分を同時に解析する。

## 6. 処理フロー詳細 (Processing Flow Details)

調整役が、読み取りの結果を 1 つ受け取るたびに行う処理を示す。

```mermaid
flowchart TD
    START(["結果を 1 つ受け取る（枠 k）"]) --> STORE["枠 k に結果を入れる"]
    STORE --> FAILED{"枠 k は失敗か"}
    FAILED -->|"はい"| CANCEL["k より順が後で、まだ結果のない<br>読み取りの context を取り消す"]
    FAILED -->|"いいえ"| ALL{"3 つの結果がそろったか"}
    CANCEL --> ALL
    ALL -->|"いいえ"| WAIT(["次の結果を待つ"])
    ALL -->|"はい"| PICK{"3 つの枠が<br>どれも成功か"}
    PICK -->|"はい"| OK(["findings を枠の順につなぎ、<br>ok を返す"])
    PICK -->|"いいえ"| UNREAD(["失敗した枠のうち直列の順で最初の<br>枠の stage と reason で unreadable を返す"])
```

矢印は処理の順を表す。この図は分岐だけの流れ図なので、色分けと凡例を付けない。

失敗のときの例を 2 つ挙げる。

-   **`line-comments` が先に失敗し、その後 `issue-comments` も失敗する:** `line-comments` の結果を受け取った時点で `reviews` を取り消す。`issue-comments` は待つ。`issue-comments` が失敗したら、返す段は `issue-comments` である。直列のときも、`issue-comments` が失敗した時点で止まるので、同じ結果になる（AC-05）。
-   **`reviews` が `rejected` で失敗した後、ほかの 2 つが期限を過ぎてから成功する:** 返す段は `reviews`、`reason` は `rejected` である。`reason` は `reviews` が戻った時点で決まっているので、その後に期限を過ぎても変わらない（AC-06）。本物の `gh` は期限で止まるので、この順序は実際には起きにくい。§7.1 では、`ConcurrentFake` の `IgnoreContext` を使ってこの場合を作る。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト

すべて `-race` 付きで実行する（`make test`）。並列化を確かめる新しいテストは、どれも `synctest.Test` の中で `ConcurrentFake` を使う。時刻は仮想の時刻なので、期限を待ってもテストの実時間は延びない。また、`synctest.Wait` で、ほかの goroutine がすべて止まった時点を待ってから、次の `Release` を閉じる。これにより、調整役が結果を受け取る順をテストが決める。

テストが止まったままにならないよう、次のことを守る。

-   **止まったときは失敗にする:** synctest の中で、すべての goroutine が止まったまま進まなくなると、`synctest.Test` は異常終了する。このため、待ち続けるのではなく失敗になる。
-   **`Release` を閉じ忘れない:** すべての `Release` を `t.Cleanup` で閉じる。
-   **別の goroutine から `t.Fatalf` を呼ばない:** 読み取りを `Release` で止めるテスト（AC-01・AC-03・AC-05・AC-06・AC-12）は、`PRMentions` を別の goroutine で呼び、結果をチャネルで返す。その goroutine からは `runMentionsCtx` も `t.Fatalf` も呼ばない。

synctest の中で正しく動くよう、次のことも守る。

-   **待つ間は排他制御を外す:** `ConcurrentFake` は、`Release` や context を待つ間、内部の排他制御を持たない。排他制御による待ちは、synctest では「止まった」に数えられないためである。
-   **context とチャネルは synctest の中で作る:** `Release` のチャネルと、`PRMentions` に渡す context は、`synctest.Test` に渡した関数の中で作る。外で作ったものを待つ goroutine は、止まったと数えられない。
-   **読み取りを止めたまま、結果を待たない:** 読み取りを `Release` で止めたまま、テストの goroutine が結果のチャネルを待つと、すべての goroutine が止まったと見なされる。すると仮想の時刻が期限まで進み、結果が変わる。テストは、`Release` を閉じるか `synctest.Wait` を使ってから、結果を待つ。

| AC | テストの作り方 | 壊して確かめる方法（テストが失敗することの確認） |
|---|---|---|
| AC-01 | 3 つの読み取りの 1 ページ目の `Route` に `Release` を付け、どれも閉じない。`synctest.Wait` の後に、`InFlight` が 3 であることを確かめてから、すべてを閉じる。終わった後に `MaxInFlight` が 3 であることも確かめる | 調整役を直列に戻すと、`synctest.Wait` の後の `InFlight` が 1 になって失敗する |
| AC-02 | 成功の事例で、`Calls` の 1 つ目が `repo` の段、2 つ目が `user` の段であることを確かめる。`repo`・`user` の失敗の事例（`mentions_test.go:534-558`）は、`repo`・`user` の `Route` だけを持つ `ConcurrentFake` で実行する。期限を過ぎた事例（`:668-679`）は、終わった context でも応答を返す `Fake` に頼るので `Fake` のまま残し、`synctest.Test` の中で実行する | `user` の段を `repo` の段より先に読むと `Calls` の順の確かめが失敗する。`user` の段の失敗を無視して先に進めると、`ConcurrentFake` が一致しない呼び出しを `Errorf` で報告して失敗する。期限を過ぎた事例では、`Fake` の `Fatalf` で読み取りの goroutine が結果を送らずに終わり、調整役の待ちを synctest がデッドロックとして報告して、すぐに失敗する（`go test` の 10 分の期限まで止まったままにならない） |
| AC-03 | 3 つの読み取りの最後のページの `Release` を、1 つ閉じるたびに `synctest.Wait` を挟んで、複数の順（`reviews` が最初で `issue-comments` が最後、など）で閉じる。出力が直列の期待値とバイト単位で一致することを確かめる | `findings` を終わった順につなぐと、順を変えた事例が失敗する |
| AC-04 | 既存の 3 つの読み取りの失敗の事例（`mentions_test.go:559-667`）を `ConcurrentFake` で実行する。失敗する段より順が後の段の `Route` は `Optional` にする | 失敗のときにほかの枠の `findings` を返すと、順が前の段が項目を見つけて成功する事例（`line_comments_rejected_discards_issue_findings`・`reviews_rejected_discards_earlier_findings`）が失敗する |
| AC-05・AC-11 | 3 つの読み取りの 1 ページ目の `Route` にすべて `Release` を付け、`synctest.Wait` の後に `InFlight` が 3 であることを確かめてから、次の 2 つの事例を進める。(1) `line-comments` の `Release` を閉じて `rejected` で失敗させ、`synctest.Wait` を挟む。その後、`issue-comments` の `Release` を閉じて、応答の大きさの上限を超える出力で `limit` にする（`review_state.go:642`）。`reviews` の `Release` は閉じず、取り消しで終わらせる。返す段が `issue-comments`、`reason` が `limit` であること、仮想の時刻が進んでいないこと（取り消しで `reviews` が終わり、期限まで待っていないこと）を確かめる。(2) `reviews` を先に失敗させ、`synctest.Wait` を挟んでから `line-comments` を失敗させ、`issue-comments` は成功させる。返す段が `line-comments` であることを確かめる | 失敗したら全部を取り消すように変えると、(1) で `issue-comments` が取り消しによる `call-failed` になり、期待する `limit` と一致しなくなる。返す段を「最初に届いた失敗」に変えると、(1) で `line-comments` が返って失敗する。後の読み取りを取り消さないように変えると、(1) で `reviews` が期限まで終わらず、仮想の時刻が 2 分進んで失敗する |
| AC-06 | 3 つの読み取りの 1 ページ目の `Route` にすべて `Release` を付け、`issue-comments` と `line-comments` には `IgnoreContext` も付ける。`synctest.Wait` の後に `reviews` の `Release` を閉じて `rejected` で失敗させる。`synctest.Wait` の後、仮想の時刻を期限（2 分）より先に進めてから、`issue-comments` と `line-comments` の `Release` を閉じて成功させる。返す `reason` が `rejected` であることを確かめる | `reason` を、3 つがそろった後に期限の context を見て決めるように変えると、`call-failed` になって失敗する |
| AC-07 | 既存の `output_has_no_body_text`（`mentions_test.go:348-370`）を `ConcurrentFake` で実行する。2 つ以上が失敗する事例にも本文を入れ、出力に現れないことを確かめる | — （今のテストと同じ確かめ方） |
| AC-12 | 3 つの読み取りの 1 ページ目の `Route` にすべて `Release` を付ける。`line-comments` の `Route` には `IgnoreContext` も付け、`reviews` の `Route` は context に従わせる。`PRMentions` を別の goroutine で呼び、`synctest.Wait` の後に `InFlight` が 3 であることを確かめる。`issue-comments` の `Release` を閉じて失敗させ、`synctest.Wait` の後に、まだ結果が届いていないこと（`line-comments` が止まったままであること）を確かめてから、`line-comments` の `Release` を閉じる。結果が届いた時点で `InFlight` が 0 であることを確かめる。期限を過ぎた場合の事例も足す。3 つの 1 ページ目をすべて `Release` で止め、`line-comments` には `IgnoreContext` を付ける。仮想の時刻を期限（2 分）より先に進め、`synctest.Wait` の後に、まだ結果が届いていないことを確かめてから `line-comments` の `Release` を閉じる。結果が届いた時点で `InFlight` が 0 であることを確かめる | 3 つの結果を待たずに返すように変えると、失敗の事例で `Release` を閉じる前に結果が届いて失敗する。期限の context が終わった時点で待つのをやめて返すように変えると、期限を過ぎた事例で `Release` を閉じる前に結果が届いて失敗する |

`ConcurrentFake` 自身のテストも、`mocks_test.go` に足す。次のことを確かめる。

-   一致しない呼び出しと 2 回目の呼び出しを報告すること。
-   `Optional` でない `Route` が呼ばれないときに報告すること。
-   `Effect` を持つ `Route` を報告すること。
-   終わった context で呼ばれたときに、呼び出しとして数えないこと。
-   `Release` と context による終わり方、`IgnoreContext` の振る舞い。
-   `Calls`・`InFlight`・`MaxInFlight` の数え方。

報告は、`Errorf` を記録する偽の `ErrorTB` で確かめる。既存の `mocks_test.go` の `recorder` は `Fatalf` だけを記録するので、同じ考え方で `Errorf` を記録するものを新しく作る。

### 7.2. 既存のテストの扱い（AC-10・AC-13）

-   **`internal/fixprguard/mentions_test.go`:** 3 つの読み取りに進む事例では、`msInput.steps` が作る手順を、`Step` を埋め込んだ `Route` の集合として `ConcurrentFake` に渡す。`stop` で止めていた段や `fail` で失敗させた段より後の段は、今の組み立てでは手順が作られない（`mentions_test.go:162-211`）。同時に進めると呼ばれうるので、これらの段にも空のページを返す `Route` を作り、`Optional` として足す。`repo`・`user` で止まる事例は、§7.1 の AC-02 のとおりに実行する。各事例の入力と期待する結果（`state`・`reason`・`stage`・`mentions`、本文が現れないことの確かめ）は変えない（AC-13）。
-   **`cmd/fixprguard/main_test.go` の `TestMentionsRun`:** `ok` の事例は 3 つのエンドポイントを読むので、`gh` に `ConcurrentFake` を渡す。`unreadable_exits_0` の事例は `user` の段で止まるが、誤って先へ進んだときに `Fake` の `Fatalf` で止まったままにならないよう、これも `repo`・`user` の `Route` だけを持つ `ConcurrentFake` で実行する。どちらも期待する出力は変えない。
-   **`review-state` と、`mentions` 以外のテスト:** 変えずに通ることを `make test` で確かめる（AC-10）。

並列化の前に、テストの偽の runner だけを付け替えるコミットを置く（§8）。直列のままの実装でも、付け替えたテストはすべて通るはずである。これにより、テストの書き換えが事例の意味を変えていないこと（AC-13）を、実装の変更と切り離して確かめられる。

### 7.3. 差分で確かめる受け入れ基準（AC-08・AC-09）

AC-08（`fixprguard` のコードの差分の範囲）と AC-09（ガイドの差分の範囲）は、変更の前後の関係を定める。そのため、マージベースとの `diff` 検証で確かめる（`docs/dev/conventions/requirements_process.md`、「`diff` verification」）。差分を読んだ記録は小さな文書の変更にだけ使えるので、Go のコードの差分を限る AC-08 は、一時スクリプトで確かめる。ガイドの差分を限る AC-09 を、一時スクリプトと差分を読んだ記録のどちらで確かめるかは、実装計画で決める。

### 7.4. 統合テスト・セキュリティテスト

統合テストは足さない。本物の `gh` を同時に起動するテストは、ネットワークに触れるので行わない（`CLAUDE.md`「Testing Strategy」）。要件書 4.1 の所要時間の測定は参考の記録であり、人の承認を得て行う。セキュリティの確かめは、§7.1 の AC-04・AC-05・AC-07 のテストが受け持つ。

## 8. 実装優先順位 (Implementation Priorities)

1.  **偽の runner:** `internal/cmdrunner/testutil` に `ConcurrentFake` とそのテストを足す。`package_reference.md` の行を直す。
2.  **テストの付け替え:** `mentions` の既存のテストを、§7.2 の形に替える。実装は直列のまま変えず、すべて通ることを確かめる。
3.  **並列化:** `PRMentions` に §3 の調整役を入れ、§7.1 のテストを足す。`CLAUDE.md`「Performance」に従い、最適化は 1 つのコミットにまとめる。そのコミットのメッセージに、正しさについて満たすべき条件（同時に進めた結果が直列のときと一致すること）と、それを固定するテストを書く。
4.  **ガイド:** `fixprguard_guide.md` の 5 章に、§3.6 の 2 点を書き足す。

**切り戻し。** 直列に戻す切り替えは設けない。戻すときは、手順 3 のコミットを revert するコミットを `main` に入れ、人が `main` から `fixprguard` を入れ直す。プロトコル番号も引数も出力も変えないので、`/runpr`・`/fixpr` の手順はどちらの版の `fixprguard` でもそのまま動く。

## 9. 将来の拡張性 (Future Extensibility)

-   **`review-state` との読み取りの重複:** 解消はスコープ外である（要件書 2.3）。将来扱うときも、読み取りの表と調整役は `PRMentions` の中に閉じているので、`review-state` の経路とは独立に変えられる。
-   **1 つのエンドポイントの中のページの並列化:** スコープ外である。`restPages` は、次のページを読むかどうかを前のページの件数で決める（`review_state.go:709-711`）。ページを同時に読むには、ページの数を先に知る仕組みが必要になる。
-   **二次レート制限への対応:** `retry-after` を読んで待つ改善をするなら、`restGet` の応答の分類と `/runpr` の手順の両方に関わる。調整役は各読み取りの結果を `reason` として受け取るだけなので、その改善の妨げにはならない。
-   **`ConcurrentFake` の再利用:** ほかのサブコマンドの読み取りを同時に進めるときも、そのまま使える。
