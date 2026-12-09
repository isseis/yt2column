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

本書は、[01_requirements.md](01_requirements.md)（以下「要件書」）が定める `fixprguard mentions` の 3 つの読み取りの並列化を設計する。対象は `internal/fixprguard` の `PRMentions` の中の進め方と、そのテストに使う偽の runner である。行番号は `origin/main` `317bd2df` で確かめた。以下の行番号もすべて同じである。

### 1.1. 設計原則

-   **変えるのは 3 つの読み取りの進め方だけ:** `repo` と `user` の段は、今と同じく直列に先に読む（AC-02）。その後の会話コメント・行コメント・PR レビューの 3 つの読み取りを、それぞれ別の goroutine で同時に始める（AC-01）。1 つの読み取りの中のページは、今と同じく `restPages`（`internal/fixprguard/review_state.go:689-713`）が 1 ページ目から順に読む。
-   **結果は直列の順に組み立てる:** 3 つの読み取りの結果は、終わった順ではなく、直列の順（`issue-comments` → `line-comments` → `reviews`）に並べた固定の表に入れる。出力の `mentions` の順序（AC-03）と、返す `stage` の選び方（AC-05）は、この表の順だけで決める。
-   **取り消すのは順が後の段だけ:** ある段が失敗したら、それより順が後で、まだ終わっていない段だけを取り消す。順が前の段は終わるまで待つ（§3.3、H-02）。
-   **取り消したことは調整役が記録する:** 読み取りを取り消したかどうかは、取り消した側（§3.1 の調整役）が記録する。エラーの種類や context の状態から推し量らない（`CLAUDE.md`「Declare, don't infer」）。
-   **理由は読み取りが終わった時点で決める:** 失敗した読み取りの `reason` は、その読み取りが戻った直後に、その読み取りの goroutine の中で決める（AC-06）。
-   **起動した `gh` がすべて戻るまで返さない:** `PRMentions` は、3 つの読み取りの goroutine がすべて戻るのを待ってから結果を返す（AC-12）。
-   **共有の部品は変えない:** 読み取りごとに別の `reviewReader` を使う（§3.1、H-01）。`reviewReader` の型、`restGet`・`restPages`・`readUser` と、`review-state` の処理は変えない（AC-10）。
-   **標準ライブラリだけで書く:** goroutine・`context`・チャネル・`sync` だけを使う（要件書 §5）。

### 1.2. 概念モデル

`mentions` の読み取りは、直列の 2 段（`repo`・`user`）と、同時に進む 3 つの読み取りに分かれる。3 つの読み取りの結果は、直列の順の表に集まる。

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
    TABLE[("結果の表<br>(直列の順に 3 枠)")]
    OUT[("MentionScanResult")]

    REPO --> USER
    USER --> IC
    USER --> LC
    USER --> RV
    IC --> TABLE
    LC --> TABLE
    RV --> TABLE
    TABLE --> OUT

    class REPO,USER process
    class IC,LC,RV enhanced
    class TABLE,OUT data

    subgraph Legend["凡例"]
        L1["今のまま変えない段"]
        L2["本タスクで同時に進める読み取り"]
        L3[("データ")]
    end
    class L1 process
    class L2 enhanced
    class L3 data
```

矢印 A → B は、「B は A が成功して終わった後に始まる」か、「A の結果が B に入る」ことを表す。`user` から 3 つの読み取りへの 3 本の矢印は、3 つが互いを待たずに始まることを表す。

### 1.3. 設計の際に決めたこと（2026-12-09）

-   **失敗したときの取り消しの範囲（H-02）:** 段 k の読み取りが失敗したら、k より順が後で、まだ終わっていない段だけを取り消す。k より順が前の段は、終わるまで待つ。返す段は、取り消しで終わったもの以外の失敗のうち、順が最も前のものとする（§3.2・§3.3）。理由: 順が前の段を取り消すと、その段が取り消しによる `call-failed` で終わり、直列のときと違う `stage` と `reason` を返しうる（AC-05・AC-11）。逆に、何も取り消さずに 3 つとも待つ案は仕組みが単純だが、失敗が決まった後も、最長で期限（2 分）まで待つことがある。人は推奨どおりに選んだ。ADR: なし（`PRMentions` の中で閉じ、ほかのタスクや部品を縛らない）。
-   **読み取りごとの `reviewReader`（H-01）:** 3 つの読み取りは、それぞれ専用の `reviewReader` を使う。3 つとも、`g`・`repo`・`pr` には同じ値を入れる。理由: `restGet` が書き込む `r.now`（`review_state.go:656`）を、3 つの読み取りが共有しなくなる。共有の部品を変えないので、`review-state` の振る舞いが変わらない（AC-10）。`r.now` への書き込みを排他制御で守る案は、`review_state.go` を変えることになり、AC-10 を確かめる範囲が広がるので採らない。人は推奨どおりに選んだ。ADR: なし（同上）。
-   **テストに使う偽の runner（H-03）:** `internal/cmdrunner/testutil` に、新しい偽の runner を足す（§3.4）。既存の `Fake` は変えない。理由: `Fake` は 29 のテストファイルが使う部品で、直列を前提にしている（`internal/cmdrunner/testutil/mocks.go:32-81`）。これに手を入れると、ほかのテストの振る舞いが変わりうる。`cmd/fixprguard` のテスト（`TestMentionsRun`、`cmd/fixprguard/main_test.go:751`）も同じ偽の runner を使うので、`internal/fixprguard` のテストの中だけに置く案は採らない。人は推奨どおりに選んだ。ADR: なし（テストだけの部品で、ほかのタスクを縛らない）。
-   **H-04（二次レート制限）は新たに決めることがない:** 制限の応答を区別しないこと、`/runpr` の呼び直しの間隔を変えないことは、要件定義で決まっている（要件書 §1・4.3）。本書は、それが出力の契約を変えないことを §5.3 で確かめるだけである。

本書のどの決定も、[ADR-0014](../../dev/adr/0014-deterministic-checks-in-go.md) の決定 3 にある例外（すでに行っている読み取りだけの `gh` の呼び出しを同時に進める変更は、契約を変えない）の中にある。例外そのものは、要件定義の PR（#1385）で ADR-0014 に加えた。本書は、ADR を新しく作ることも、変えることもしない。

## 2. システム構成 (System Structure)

### 2.1. コンポーネント配置

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef newpkg fill:#ffe8f5,stroke:#d946ef,stroke-width:2px,color:#701a75;

    CMD["cmd/fixprguard<br>mentions"]
    PM["fixprguard.GitHub<br>PRMentions"]
    RR["reviewReader<br>(読み取りごとに 1 つ)"]
    RUN["cmdrunner.InputRunner"]
    GH["gh"]
    ROUTER["cmdrunnertestutil<br>の新しい偽の runner"]

    CMD -->|"呼ぶ"| PM
    PM -->|"作って使う"| RR
    RR -->|"呼ぶ"| RUN
    RUN -->|"起動する"| GH
    ROUTER -.->|"テストで RUN に代わる"| RUN

    class CMD,RUN,GH process
    class PM,RR enhanced
    class ROUTER newpkg

    subgraph Legend["凡例"]
        L1["変えない部品"]
        L2["本タスクで変える部品"]
        L3["本タスクで足すテストの部品"]
    end
    class L1 process
    class L2 enhanced
    class L3 newpkg
```

実線の矢印 A → B は、A が B を呼ぶか作ることを表す。`cmd/fixprguard` → `PRMentions`（`cmd/fixprguard/main.go:724-731`）、`PRMentions` → `reviewReader`（`internal/fixprguard/mentions.go:210`）、`reviewReader` → runner（`review_state.go:603`・`:638`、`internal/fixprguard/github.go:68-76` の `runGH` を通る）は今もある関係である。点線の矢印は、テストでの置き換えを表す。`reviewReader` を緑にしたのは、型を変えるからではない。1 つの呼び出しで作る数が 1 つから 4 つ（`user` の段に 1 つ、3 つの読み取りに 1 つずつ）に変わるからである。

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
| `internal/cmdrunner/testutil/mocks.go` | 直列の偽の runner `Fake` を持つ | `Fake` は変えない。§3.4 の新しい型を、同じパッケージに足す（新しいファイル） |
| `internal/fixprguard/mentions_test.go` | `msInput.steps`（162-211 行）が直列の手順を作り、`runMentionsCtx`（218-229 行）が `Fake` に渡す | 偽の runner の作りと呼び出し方だけを変える（AC-13、§7.2）。並列化のテストを足す（§7.1） |
| `cmd/fixprguard/main_test.go` の `TestMentionsRun` と、`cmd/fixprguard/test_helpers.go` の `newTestRun`（284-299 行） | `newTestRun` は `gh` の手順を `Fake` に渡す | `TestMentionsRun` の `ok` の事例だけ、新しい偽の runner を `gh` として渡す（AC-13）。そのための入口を `newTestRun` の周りに足す |
| `docs/dev/guides/fixprguard_guide.md` の 5 章 `mentions`（432 行からの節） | 直列を前提に書いている | AC-09 の 2 点を書き足す（§3.6） |
| `docs/dev/conventions/package_reference.md:148` | `internal/cmdrunner/testutil` の行が `Fake` だけを挙げる | 新しい型を書き足す |

`internal/cmdrunner/testutil` は、ビルドタグ `test` の付いたテスト専用のパッケージである（`mocks.go:1`）。AC-08 は、`fixprguard` のコードの差分を「`mentions` の 3 つの読み取りを進める処理」と「テスト」に限っている。新しい偽の runner はテストの側に数える。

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
        I-->>P: 結果（findings）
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
    P->>P: 3 つの結果がそろうまで待ち、直列の順に組み立てる
    P-->>C: MentionScanResult
```

実線の矢印は呼び出しか開始を、破線の矢印は戻りを表す。`par` の 3 つの枠は、互いの終わりを待たずに進む。

## 3. コンポーネント設計 (Component Design)

### 3.1. 読み取りの表と調整役

`PRMentions` の中に、3 つの読み取りを直列の順に並べた固定の表を置く。表の各行は、段（`MentionScanStage`）と、その段の読み取りを行う関数の組である。関数は、渡された `reviewReader` を使って `scanCommentMentions` か `scanReviewMentions` を呼ぶ。

```go
// mentionRead is one of the three reads, in serial order.
type mentionRead struct {
	stage MentionScanStage
	scan  func(ctx context.Context, r *reviewReader) ([]MentionFinding, *reviewError)
}

// mentionReadResult is what one read ended with. reason is judged when the
// read returns (AC-06); cancelled is set only by the coordinator, when it
// cancelled this read after an earlier read in serial order failed (AC-11).
type mentionReadResult struct {
	findings  []MentionFinding
	failed    bool
	reason    UnreadableReason
	cancelled bool
}
```

**調整役**は、`PRMentions` を呼んだ goroutine そのものである。次のことを受け持つ。

-   **context の組み立て:** 呼び出し全体の期限の context（`mentions.go:202`、以下「期限の context」）から、読み取りごとに取り消せる context を 1 つずつ作る。`runGH` が呼び出しごとに足す期限（`github.go:69`）は、今のまま残る。この期限は、期限の context より後には来ない。
-   **読み取りの開始:** 表の 3 行それぞれについて、専用の `reviewReader`（`g`・`repo`・`pr` は `user` の段のものと同じ値）と、その読み取りの context を渡して goroutine を始める。3 つとも、ほかの読み取りの終わりを待たずに始める（AC-01）。同時に走る `gh` は、各読み取りの goroutine が 1 本ずつなので 3 つまでである。
-   **結果の受け取り:** 各 goroutine は、読み取りが戻った直後に、失敗なら期限の context を見て `reason` を決める（今の `mentionFailureReason`、`mentions.go:274-279` と同じ判定）。そして、表の行の番号と結果を、調整役に 1 つのチャネルで送る。調整役は、結果を表の同じ番号の枠に入れる。
-   **取り消し:** 調整役が受け取った結果が失敗で、その枠に取り消しの記録がないとき、それより順が後で、まだ結果が届いていない枠のすべてに取り消しの記録を付け、その読み取りの context を取り消す（§3.3）。
-   **待ち合わせと組み立て:** 3 つの結果がすべて届いてから、§3.2 の規則で結果を組み立てて返す。各 goroutine は、その読み取りの最後の `gh` が戻った後で結果を送る。このため、結果がすべて届いた時点で、起動した `gh` はすべて戻っている（AC-12）。

取り消しの記録と結果の表は、調整役の goroutine だけが読み書きする。各読み取りの goroutine は、自分の `reviewReader` と、チャネルへの送信だけを使う。これにより、データの競合が起きない（`make test` の `-race` で確かめる、§7.1）。

`*GitHub` の値（`g`）は 3 つの読み取りで共有する。`GitHub` のフィールドは `run` と `reviewers` だけで（`github.go:31-34`）、読み取りの間はどちらも書き換えない。本番の runner（`cmdrunner.NewOS` が返す `osRunner`）は、`opts` だけを持つ値で（`internal/cmdrunner/runner.go:96-98`）、呼び出しごとに出力のバッファを新しく作る（同 :106-107）。このため、複数の goroutine から同時に呼んでよい。

### 3.2. 返す結果の決め方

3 つの結果がすべて届いた後、調整役は次の規則で結果を決める。

1.  表の順（`issue-comments` → `line-comments` → `reviews`）に枠を見て、「失敗し、取り消しの記録がない」最初の枠を探す。
2.  見つかれば、`unreadableMentions(その枠の reason, その枠の stage)` を返す。ほかの枠の `findings` は捨てる（AC-04・AC-05）。
3.  見つからなければ、3 つの枠の `findings` を表の順につないで、`MentionScanOK` を返す（AC-03）。

取り消しの記録がある枠は、規則 1 で数えない（AC-11）。それでも返す段が直列のときと変わらないのは、次の不変条件が成り立つからである。

-   **不変条件:** 取り消しの記録がある枠 j には、必ず、j より順が前で、失敗していて、取り消しの記録がない枠がある。

理由: 枠 j に記録が付くのは、j より順が前の枠 k の失敗を調整役が受け取り、その k に記録がなかったときだけである。その k に後から記録が付くこともない。k に記録が付くのは、k が終わる前に限るからである。したがって、記録のない失敗が 1 つでもあれば、規則 1 はそのうち順が最も前のものを返す。取り消した枠の読み取りを最後まで進めていたとしても、直列のときに返る段はそれより前にあるので、返す段と理由は変わらない（AC-11）。

取り消しの記録が付く前に、その枠の読み取りが本当の失敗で終わっていた場合も、その結果は規則 1 で数えない。この場合も不変条件により、それより順が前に、記録のない失敗がある。

### 3.3. 取り消しと期限

| 出来事 | 調整役がすること | その読み取りの結果 |
|---|---|---|
| 枠 k の読み取りが失敗した（記録なし） | k より順が後で、まだ結果のない枠に記録を付け、その context を取り消す | k は規則 1 の対象になる |
| 取り消した読み取りの `gh` が戻った | 何もしない（結果を枠に入れるだけ） | 記録があるので、規則 1 で数えない |
| 取り消した読み取りが、次のページの `gh` を起動する前だった | 何もしない | 取り消し済みの context で呼ぶので、`gh` は起動されずに失敗して戻る（`exec.Cmd.Start` は、終わった context では起動しない）。記録があるので数えない |
| 期限の context が期限を過ぎた | 何もしない（取り消しはしない） | 実行中の `gh` は期限で止まり、読み取りは `call-failed` で終わる。記録がないので、規則 1 の対象になる |

期限による失敗には、取り消しの記録が付かない。このため、期限を過ぎて終わった読み取りは、直列のときと同じく `call-failed` の段として返りうる（AC-06・AC-12）。調整役が取り消すのは、読み取りごとの context だけで、期限の context は取り消さない。

`reason` を決めるときに見るのは、期限の context である。読み取りごとの context は見ない。読み取りごとの context は、調整役が取り消すと `context.Canceled` になるが、`mentionFailureReason` が見るのは期限を過ぎたかどうか（`context.DeadlineExceeded`）だけなので、取り消しを期限と取り違えない。

### 3.4. テスト用の偽の runner

`internal/cmdrunner/testutil` に、呼び出しの順ではなく、コマンドの名前と引数で応答を選ぶ偽の runner を足す。型の名前は実装計画で決めてよい。本書では仮に `Router` と呼ぶ。

```go
// Route scripts the answer to one command, chosen by its name and arguments
// instead of call order. A Route is answered at most once.
type Route struct {
	Name string
	Args []string
	Out  string
	Err  error

	// Optional marks a call that may not happen, such as a read cancelled
	// before it starts. A Route that is not Optional must be called once.
	Optional bool

	// Release, when not nil, holds the answer until it is closed. While held,
	// a done ctx ends the call with ctx's error unless IgnoreContext is set.
	Release       <-chan struct{}
	IgnoreContext bool
}

// ErrorTB is the part of testing.TB the Router needs. It reports failures
// with Errorf, which is safe from any goroutine, never with Fatalf.
type ErrorTB interface {
	Helper()
	Cleanup(func())
	Errorf(format string, args ...any)
}

// Router is a cmdrunner.InputRunner that is safe for concurrent calls.
type Router struct{ /* unexported */ }

var _ cmdrunner.InputRunner = (*Router)(nil)

func NewRouter(t ErrorTB, routes ...Route) *Router
func (r *Router) Run(ctx context.Context, name string, args ...string) ([]byte, error)
func (r *Router) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error)

// WaitStarted waits until n calls have started, or ctx ends.
func (r *Router) WaitStarted(ctx context.Context, n int) error

// InFlight is the number of calls started but not yet returned;
// MaxInFlight is the largest InFlight seen.
func (r *Router) InFlight() int
func (r *Router) MaxInFlight() int

// Done reports a required Route that was not called; it also runs at cleanup.
func (r *Router) Done()
```

`Router` の振る舞いは次のとおりである。

-   **応答の選び方:** 呼び出しの名前と引数が完全に一致する `Route` の応答を返す。どの `Route` にも一致しない呼び出しと、2 回目の呼び出しは、`Errorf` で報告し、エラーを返す。`Fatalf` は呼ばない（テストの goroutine 以外から呼べないため。H-03）。
-   **同時の呼び出し:** 内部の状態（呼ばれた `Route`、実行中の数、最大値）は排他制御で守る。
-   **応答を返す時点:** `Release` が `nil` ならすぐに返す。そうでなければ、`Release` が閉じられるまで待つ。待つ間に `ctx` が終わったら、`IgnoreContext` でない限り `ctx.Err()` を返す。本物の `gh` が context で止められるときと同じく、読み取りは失敗する。
-   **終わりの確かめ:** `Done` は、`Optional` でない `Route` が呼ばれていなければ報告する。`NewRouter` は `Done` を `Cleanup` に登録する。

`Fake` と同じパッケージに置くが、`Fake` とは独立の型である。`Fake` の型、`TB` インターフェース、振る舞いは変えない。

### 3.5. 変えないもの

-   `reviewReader` の型（`review_state.go:513-519`）と、`restGet`・`restPages`・`readUser`・`callFailure`。`review-state`（`PRReviewState`、`review_state.go:526-596`）は 1 つの `reviewReader` で直列に読み、`r.now` を出力に使う。本タスクはこの経路に触れないので、その出力と終了コードは変わらない（AC-10）。
-   各読み取りの中の検査（受け付ける形、拒否の理由、件数と大きさの上限、読むメンバ、厳格な JSON 検査）。`scanCommentMentions`・`scanReviewMentions`・`classifyMention` 以下を変えないので、今のまま変わらない（要件書 4.2）。
-   `repoErrorReason`・`mentionFailureReason`・`unreadableMentions` の判定。
-   `cmd/fixprguard` の `mentions` の処理（`main.go:710-738`）、引数、出力、終了コード、プロトコル番号（AC-08）。

### 3.6. ガイドへの追記

`docs/dev/guides/fixprguard_guide.md` の 5 章 `mentions` の節に、次の 2 点だけを書き足す（AC-09）。

1.  `repo` と `user` の段を順に読んだ後、3 つのエンドポイントを同時に読むこと。
2.  2 つ以上の段が失敗したときは、`issue-comments` → `line-comments` → `reviews` の順で最初の段を `stage` として返し、`reason` はその段の読み取りが終わった時点で決めること。ほかの段の失敗を受けて `fixprguard` 自身が中断した読み取りは数えないこと。

出力のメンバ、状態の表、段の表は変えない。

### 3.7. 申し送りへの対応

| 項目 | 本書での扱い |
|---|---|
| H-01 3 つの読み取りが共有する状態 | 読み取りごとに `reviewReader` を作る（§1.3・§3.1）。`review-state` の出力が変わらないことは、既存のテストで確かめる（§7.2） |
| H-02 失敗したときに、ほかの読み取りを止めるか | 順が後の段だけを取り消し、順が前の段は待つ。取り消しは調整役が記録し、返す段を選ぶときに数えない。期限による失敗は取り消しと区別し、記録を付けない（§3.2・§3.3） |
| H-03 テストの作り方 | `cmdrunnertestutil` に、引数で応答を選び、同時の呼び出しに安全で、context を受け取り、応答を返す時点を制御できる偽の runner を足す（§3.4）。各 AC のテストは §7.1 |
| H-04 二次レート制限 | 制限の応答（`403`・`429`）は、今と同じく `restGet` で `200` でない応答として `call-failed` になる（`review_state.go:649-651`）。出力の契約は変わらない（§5.3） |

## 4. エラーハンドリング設計 (Error Handling Design)

新しいエラーの型も、新しい `reason` の値も足さない。失敗は、今と同じく `unreadableMentions` の結果として返し、`PRMentions` がエラーを返すのは引数の誤り（`ErrInvalidInput`）のときだけである（`mentions.go:193-201`）。

| 場合 | 返す `stage` | 返す `reason` |
|---|---|---|
| `repo` の段が失敗 | `repo` | `repoErrorReason`（今と同じ） |
| `user` の段が失敗 | `user` | `mentionFailureReason`（今と同じ） |
| 3 つの読み取りのうち 1 つ以上が失敗 | §3.2 の規則 1 で選んだ段 | その段の読み取りが終わった時点の `mentionFailureReason`（AC-06） |
| 3 つとも成功 | `""`（`MentionStageNone`） | `""` |

エラーの文言は出力に出ない。今と同じく、コメントや PR レビューの本文は、出力にもエラーにも入らない（AC-07）。調整役は、読み取りの結果のうち `findings`・`failed`・`reason` と自分の記録だけを扱い、本文や `gh` のエラーの文言を保持しない。

## 5. セキュリティ考慮事項 (Security Considerations)

### 5.1. 条件付きのガイド

`docs/dev/security.md`: N/A。本タスクは、外部コマンドとしての `yt-dlp`、API キー、キャッシュのディレクトリ、LLM API への送信、プロンプトや記事への信頼できない文字列の埋め込みのどれにも触れない（要件書 4.2）。

### 5.2. 信頼の境界と脅威

3 つのエンドポイントの応答は、信頼できない入力である。本タスクは、その応答を読む処理（各読み取りの中の検査）を変えず、読み取りを進める順序だけを変える。[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md) の守り（外部のアカウントのメンションを見つけたら止める）は、`mentions` の `state` を `/runpr` と `/fixpr` が読んで決める。本タスクはその判断を緩めない。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    RESP[("GitHub の応答<br>(信頼できない入力)")]
    SCAN["各読み取りの検査<br>(scanCommentMentions など)"]
    COORD["調整役<br>(§3.2 の規則)"]
    OUT[("mentions の出力<br>(state・reason・stage・mentions)")]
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
        L3["本タスクで足す部品"]
    end
    class L1 data
    class L2 process
    class L3 enhanced
```

矢印 A → B は、A の結果が B に渡ることを表す。

| 脅威 | 対策 |
|---|---|
| 同時に進めたことで、失敗した読み取りがあるのに `ok` を返す（止めるべき PR が進む） | `ok` は、3 つの枠がどれも「失敗」でないときだけ返す（§3.2 の規則 3）。取り消しの記録がある枠は、必ず記録のない失敗を伴う（不変条件）ので、取り消しによって `ok` に倒れることはない |
| ほかの読み取りの `findings` が、失敗のときに出力に混じる | 失敗のときは `unreadableMentions` が空の `mentions` を返し、枠の `findings` を使わない（AC-04） |
| 終わった順で `stage`・`reason` が変わり、`/runpr` の呼び直しの判断（`call-failed` なら呼び直す）が変わる | 返す段は表の順だけで、`reason` はその段の読み取りが終わった時点で決める（AC-05・AC-06）。終わった順は結果に入らない |
| データの競合で結果が壊れる | 共有の状態を持たない（§3.1）。`-race` 付きのテストで確かめる（§7.1） |
| 本文が出力やエラーに漏れる | 調整役は本文を扱わない（§4、AC-07） |

### 5.3. 二次レート制限（H-04）

同時に走る `gh api` は、1 本から 3 本に増える。制限の応答は `200` でないので、今と同じく `call-failed` になる。`mentions` はその応答を区別しない。待ち方を変える改善もしない（要件書 4.3）。このため、出力のメンバ・値・終了コードは変わらない（AC-08）。失敗のときのリクエストが増えることと、制限に当たった後の `/runpr` の呼び直しの間隔を変えないことは、要件定義で受け入れている。

## 6. 処理フロー詳細 (Processing Flow Details)

調整役が、読み取りの結果を 1 つ受け取るたびに行う処理を示す。

```mermaid
flowchart TD
    START(["結果を 1 つ受け取る（枠 k）"]) --> STORE["枠 k に結果を入れる"]
    STORE --> FAILED{"枠 k は失敗で、<br>取り消しの記録がないか"}
    FAILED -->|"はい"| CANCEL["k より順が後で、まだ結果のない枠に<br>記録を付け、その context を取り消す"]
    FAILED -->|"いいえ"| ALL{"3 つの結果がそろったか"}
    CANCEL --> ALL
    ALL -->|"いいえ"| WAIT(["次の結果を待つ"])
    ALL -->|"はい"| PICK{"表の順で、失敗し記録のない<br>最初の枠があるか"}
    PICK -->|"ある"| UNREAD(["その枠の stage と reason で<br>unreadable を返す"])
    PICK -->|"ない"| OK(["findings を表の順につなぎ、<br>ok を返す"])
```

矢印は処理の順を表す。この図は分岐だけの流れ図なので、色分けと凡例を付けない。

失敗のときの例を 2 つ挙げる。

-   **`line-comments` が先に失敗し、その後 `issue-comments` も失敗する:** `line-comments` を受け取った時点で `reviews` を取り消す。`issue-comments` は待つ。`issue-comments` が失敗したら、返す段は `issue-comments` である。直列のときも、`issue-comments` が失敗した時点で止まるので同じ結果になる（AC-05）。
-   **`reviews` が `rejected` で失敗した後、ほかの 2 つが期限を過ぎてから成功する:** 返す段は `reviews`、`reason` は `rejected` である。`reason` は `reviews` が戻った時点で決まっているので、その後に期限を過ぎても変わらない（AC-06）。本物の `gh` は期限で止まるので、この順序は実際には起きにくい。§7.1 では、偽の runner の `IgnoreContext` を使って、この場合を作る。

## 7. テスト戦略 (Test Strategy)

### 7.1. ユニットテスト

すべて `-race` 付きで実行する（`make test`）。テストが待ち続けないよう、偽の runner を待つ箇所にはどれも期限を設ける。

| AC | テストの作り方 | 壊して確かめる方法 |
|---|---|---|
| AC-01 | 3 つの読み取りの 1 ページ目の `Route` に `Release` を付け、どれも解放しない。`WaitStarted(3)` が期限内に戻ることを確かめてから、すべてを解放する。`MaxInFlight` が 3 であることも確かめる | 調整役を直列に戻すと、1 つ目の読み取りが戻らないので `WaitStarted(3)` が期限で失敗する |
| AC-02 | 既存の `repo`・`user` の失敗の事例（`mentions_test.go:534-558` と、期限を過ぎた事例の `:668-679`）を、3 つのエンドポイントの `Route` を足さずに `Router` で実行する。呼ばれない `Route` がないので、3 つのエンドポイントを読み始めたら「一致しない呼び出し」として失敗する | `user` の段の失敗を無視して先に進めると、テストが失敗する |
| AC-03 | 3 つの読み取りの最後のページの `Release` を、複数の順（`reviews` が最初で `issue-comments` が最後、など）で解放し、出力が直列の期待値とバイト単位で一致することを確かめる | `findings` を終わった順につなぐと、順を変えた事例が失敗する |
| AC-04 | 既存の 3 つの読み取りの失敗の事例（`mentions_test.go:559-667`）を `Router` で実行する。順が後の段の `Route` は `Optional` にする | 失敗のときにほかの枠の `findings` を返すと失敗する |
| AC-05・AC-11 | 2 つ以上が失敗する事例を、終わる順を変えて実行する。たとえば `line-comments` を先に失敗させ、`issue-comments` を後から失敗させる。また、`reviews` を先に失敗させ、`line-comments` を後から失敗させる。どちらも、返す段が直列の順で最初の段になることを確かめる。取り消した読み取りは、`Release` を解放せずに context で終わらせる | 失敗したら全部を取り消すように変えると、前者で `issue-comments` が取り消しによる `call-failed` になり、期待する `reason` と一致しなくなる。取り消しの記録を数えるように変えると、取り消した段が返りうる |
| AC-06 | 期限が数秒先の context を渡す。`reviews` を `rejected` ですぐに失敗させ、それが戻ったことを確かめてから、期限が過ぎるのを待つ。その後、`IgnoreContext` を付けたほかの 2 つの `Route` を解放して成功させる。返す `reason` が `rejected` であることを確かめる。`reviews` が戻る前に期限を過ぎた場合は、前提が崩れたとしてテストを失敗させる | `reason` を、3 つがそろった後に期限の context を見て決めるように変えると、`call-failed` になって失敗する |
| AC-07 | 既存の `output_has_no_body_text`（`mentions_test.go:348-370`）を `Router` で実行し、2 つ以上が失敗する事例にも本文を入れて、出力に現れないことを確かめる | — （今のテストと同じ確かめ方） |
| AC-12 | `issue-comments` をすぐに失敗させ、`line-comments` の `Route` に `IgnoreContext` を付けて解放しないでおく。`PRMentions` を別の goroutine で呼び、しばらく戻らないことを確かめてから解放する。戻った時点で `InFlight` が 0 であることを確かめる | 3 つの結果を待たずに返すように変えると、`line-comments` を解放する前に戻り、`InFlight` が 1 になって失敗する |

`Router` 自身のテストも同じパッケージに足す。一致しない呼び出しと 2 回目の呼び出しの報告、`Optional` でない `Route` が呼ばれないときの報告、`Release` と context による終わり方、`InFlight` と `MaxInFlight` の数え方を確かめる。報告は、`Errorf` を記録する偽の `ErrorTB` で確かめる（既存の `mocks_test.go` の `recorder` と同じ考え方）。

### 7.2. 既存のテストの扱い（AC-10・AC-13）

-   **`internal/fixprguard/mentions_test.go`:** `msInput.steps` が作る直列の手順を、`Router` の `Route` の集合に替える。`stop` で止めていた段より後の段は、`Optional` の `Route` として足す（同時に進めると呼ばれうるため）。`runMentionsCtx` は `Fake` の代わりに `Router` を渡す。各事例の入力と期待する結果（`state`・`reason`・`stage`・`mentions`、本文が現れないことの確かめ）は変えない（AC-13）。
-   **`cmd/fixprguard/main_test.go` の `TestMentionsRun`:** `ok` の事例は 3 つのエンドポイントを読むので、`gh` に `Router` を渡す。`unreadable_exits_0` の事例は `user` の段で止まり直列のままなので、`Fake` のままでよい。どちらも期待する出力は変えない。
-   **`review-state` と、`mentions` 以外のテスト:** 変えずに通ることを `make test` で確かめる（AC-10）。

並列化の前に、テストの偽の runner だけを `Router` に替えるコミットを置く（§8）。直列のままの実装でも、替えたテストはすべて通るはずである。これにより、テストの書き換えが事例の意味を変えていないこと（AC-13）を、実装の変更と切り離して確かめられる。

### 7.3. 統合テスト・セキュリティテスト

統合テストは足さない。本物の `gh` を同時に起動するテストは、ネットワークに触れるので行わない（`CLAUDE.md`「Testing Strategy」）。要件書 4.1 の所要時間の測定は、参考の記録であり、人の承認を得て行う。セキュリティの確かめは、§7.1 の AC-04・AC-05・AC-07 のテストが受け持つ。

## 8. 実装優先順位 (Implementation Priorities)

1.  **偽の runner:** `internal/cmdrunner/testutil` に `Router` とそのテストを足す。`package_reference.md` の行を直す。
2.  **テストの付け替え:** `mentions` の既存のテストを、`Router` を使う形に替える。実装は直列のまま変えず、すべて通ることを確かめる（§7.2）。
3.  **並列化:** `PRMentions` に §3 の調整役を入れ、§7.1 のテストを足す。`CLAUDE.md`「Performance」に従い、最適化は 1 つのコミットにまとめる。そのコミットのメッセージに、正しさについて満たすべき条件（同時に進めた結果が直列のときと一致すること）と、それを固定するテストを書く。
4.  **ガイド:** `fixprguard_guide.md` の 5 章に、§3.6 の 2 点を書き足す。

## 9. 将来の拡張性 (Future Extensibility)

-   **`review-state` との読み取りの重複:** 解消はスコープ外である（要件書 2.3）。将来扱うときも、本書の読み取りの表と調整役は `PRMentions` の中に閉じているので、`review-state` の経路とは独立に変えられる。
-   **1 つのエンドポイントの中のページの並列化:** スコープ外である。`restPages` は、次のページを読むかどうかを前のページの件数で決める（`review_state.go:709-711`）。このため、ページを同時に読むには、ページの数を先に知る仕組みが必要になる。
-   **二次レート制限への対応:** `retry-after` を読んで待つ改善をするなら、`restGet` の応答の分類と `/runpr` の手順の両方に関わる。本タスクの調整役は、各読み取りの結果を `reason` として受け取るだけなので、その改善の妨げにはならない。
-   **`Router` の再利用:** ほかのサブコマンドの読み取りを同時に進めるときも、`Router` をそのまま使える。
