# 実装計画書：fixprguard mentions の GitHub 読み取りの並列化

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-10 |
| Review date | 2026-12-10 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md)（以下「要件書」）と [02_architecture.md](02_architecture.md)（以下「設計書」）に従い、`fixprguard mentions` の 3 つの読み取り（会話コメント・行コメント・PR レビュー）を同時に進める。出力・終了コード・失敗したときの `reason` と `stage`・プロトコル番号は変えない。

**実装原則:**

-   変えるのは、設計書 §2.2 の表に挙げたファイルと、本計画書の進捗と記録だけである。設計の詳細（調整役、結果の枠、取り消しの範囲、`ConcurrentFake` の振る舞い）は設計書 §3 に従い、本書では繰り返さない。
-   Go のコメント、識別子、文字列リテラルは英語で書く。ソースのコメントに `AC-NN` や `F-NNN` を書かない。
-   テストを書いた後、設計書 §7.1 の表の 3 列目の変更を加えてテストが失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
-   並列化は 1 つのコミットにまとめる。そのコミットのメッセージに、正しさの条件（同時に進めた結果が直列のときと一致すること）と、それを固定するテストの名前を書く（`CLAUDE.md`「Performance」、設計書 §8）。
-   `fixprguard` は入れ直さない。エージェントはインストールもビルドもしない（`CLAUDE.md`「Tool Execution Safety」）。

### 1.1. 既存コード調査結果

`origin/main`（`e1feb2d5`）で確かめた。設計書は `317bd2df` で行番号を確かめており、下に挙げる範囲では行番号は同じである。

-   `internal/fixprguard/mentions.go`:
    -   `PRMentions`（198-243 行）が 5 つの段を直列に読む。3 つの読み取りは 216-233 行で、1 つの `reviewReader`（210 行）の `scanCommentMentions`（329 行）と `scanReviewMentions`（377 行）を順に呼ぶ。235-237 行は、`findings` が `nil` のとき空の配列にする。`TestPRMentions/empty_lists_return_ok_with_non_nil_slice` がこれを固定している。
    -   出力の型と JSON のメンバ名と値の定義は 56-187 行（`MentionScanRequest` 56 行から `MentionScanResult` 182-187 行まで）。`unreadableMentions`（245 行）・`repoErrorReason`・`mentionFailureReason`（274 行）は再利用し、変えない。
-   `internal/fixprguard/types.go:21`: `const Protocol = 12`。変えない。
-   `internal/cmdrunner/testutil/mocks.go`: `TB`（13-17 行）、`Step`（24-30 行）、`Fake`（32-89 行）。`Fake.RunInput` は context を使わず、順が違えば `Fatalf` を呼ぶ。`ConcurrentFake` はこのファイルに足し、`Fake`・`Step`・`TB` は変えない。
-   `internal/cmdrunner/testutil/mocks_test.go`: `recorder`（14-24 行）は `Fatalf` だけを記録する。`ConcurrentFake` のテストには、`ErrorTB` を満たし `Errorf` を記録する、別の名前の記録係を新しく作る（設計書 §7.1）。
-   `internal/fixprguard/mentions_test.go`:
    -   `msInput.restSteps`（140 行）と `msInput.steps`（162-211 行）が直列の手順を作る。`stop` や `fail` で止めた段より後の段の手順は作らない。
    -   `runMentionsCtx`（218-229 行）が、220 行で `cmdrunnertestutil.New` に手順を渡す。`runMentions`（213 行）と、このファイルの 10 か所の呼び出し（235・272・312・334・356・365・393・445・495・689 行）は、すべて `runMentionsCtx` を通る。このため、偽の runner の付け替えは `runMentionsCtx` と `msInput` の組み立てに集まる。
    -   `TestPRMentionsErrors`（509 行）の表: `repo`・`user` の失敗の事例は 534-558 行、3 つの読み取りの失敗の事例は 559-667 行、期限を過ぎた 2 つの事例は 668-679 行。
    -   `output_has_no_body_text`（348-370 行）。
    -   762 行の `cmdrunnertestutil.New(t)` は、引数の誤りで `gh` を呼ばない事例に使う。付け替えない。
-   `internal/fixprguard/test_helpers.go`: `includeStep`（189 行）と `repoStep`（202 行）が `Step` を作る。`Route` は `Step` を埋め込むので、そのまま使える。変えない。
-   `cmd/fixprguard/test_helpers.go`: `newTestRun`（284-299 行）が `gh` の手順を `cmdrunnertestutil.New` に渡す。`newTestRun` の呼び出しは `cmd/fixprguard` のテストに 71 か所ある。`gh` に任意の `cmdrunner.InputRunner` を渡す補助を別の関数として足し（設計書 §2.2）、`newTestRun` はその補助を呼ぶ形にする。`newTestRun` の引数と振る舞いは変えない。`env.gh` の型は `cmdrunner.InputRunner`（`cmd/fixprguard/main.go:253`）なので、`ConcurrentFake` を渡せる。
-   `cmd/fixprguard/main_test.go`: `TestMentionsRun`（751 行）の `ok` と `unreadable_exits_0` の 2 つの事例が、`newTestRun` で `Fake` を使う。
-   `testing/synctest`: `internal/ghci/ghci_test.go:1304` と `internal/ciskip/github_test.go` が使っている。`go.mod` の Go の版は `1.26.5` で、`synctest.Test` と `synctest.Wait` を使える。
-   `docs/dev/conventions/package_reference.md:148`: `internal/cmdrunner/testutil` の行が `Fake` だけを挙げる。
-   `docs/dev/guides/fixprguard_guide.md`: 5 章の `mentions` の節（432 行から）。段の表は 461-467 行。
-   テストの補助のファイル（`testutil/`・`test_helpers*.go`）の新しいファイルは必要ない。`ConcurrentFake` は既存の `internal/cmdrunner/testutil/mocks.go` に、`cmd/fixprguard` の補助は既存の `cmd/fixprguard/test_helpers.go` に足す。
-   型による構築の強制（設計が具体的な型で振る舞いを分けるか）: 該当しない。設計は具体的な型で分岐しない。

### 1.2. 計画の際に決めたこと（2026-12-10）

-   **PR の分け方:** 2 つの PR に分ける。PR-1 は、偽の runner `ConcurrentFake` とテストの付け替え（フェーズ 1・2）である。PR-2 は、`PRMentions` の並列化とガイドの追記（フェーズ 3・4）である。理由: テストの付け替えが事例の意味を変えていないこと（AC-13）を、直列の実装のまま 1 つの PR で確かめられる。また、並行処理を含む本体の変更を、テストの基盤の変更と分けてレビューできる。1 つの PR にまとめる案は、レビューと CI が 1 回で済むが、付け替えと並列化が同じ PR に混じるので採らない。人は推奨どおりに選んだ。ADR: なし（PR の分け方はこのタスクの中で閉じる）。
-   **AC-09 の確かめ方:** 差分を読んだ記録にする。ガイドの差分は数行の追記で小さく、読めば足りる。一時スクリプトにすると、変わってよい行の判定を作ることになり、差分に比べて作りが過大になる。人は推奨どおりに選んだ。ADR: なし（確かめ方の選択はこのタスクの中で閉じる）。
-   **AC-13 と AC-10 の確かめ方:** `test` と `diff` にする。`test`: 付け替えたテストが、PR-1 では直列の実装のまま、PR-2 では並列化した実装で、`make test` で通ることを確かめる。`diff`: `_checks/diff_scope.sh` の `test-cases` で確かめる。既存のテストの関数の中で変わった行が、`mentions_test.go` では偽の runner を組み立てる部分と事例を実行する部分の中だけに、`main_test.go` では `TestMentionsRun` の事例を実行する部分の中だけにあることである。PR-1 と PR-2 の両方で走らせる。経緯: 初めは `test` と `manual`（事例の表を PR のレビューで読む）を選んだ。しかし、計画のレビューで、`manual` は文書の自然言語の内容だけを定める AC に限られ（[requirements_process.md](../../dev/conventions/requirements_process.md) §4）、Go のテストの変更の前後の関係を述べる AC-13 には使えないと指摘された。これを受け、人は推奨どおり `diff` のスクリプトに変えることを選んだ。Go の構文は解析せず、削られた行の位置を関数の見出しの行で見つけた範囲と比べるだけなので、壊れやすくはない。ADR: なし（同上）。
-   **`ConcurrentFake` を PR-1 に入れる理由:** PR-1 の判定理由は、ステップ 1-1 を並行処理の部品としている。PR の境界の「高リスクのステップを分ける」原則に照らすと、これを単独の PR にする案もある。`ConcurrentFake` 自身の振る舞いはステップ 1-2 のテストで確かめるので、単独の PR にしても確かめのない部品にはならない。それでも PR-1 に入れるのは、`ConcurrentFake` が実際の `mentions` のテストに合うことを、同じ PR のテストの付け替え（直列の実装のまま全事例が通ること）で示せ、レビューの往復も 1 回減るためである。この選択は人に問うていない。ADR: なし（同上）。
-   **AC-08 の一時スクリプトの言語:** シェルにする。`git diff` と `git show` と `grep`・`awk` で足り、ほかの言語を使う理由がない。macOS の `/bin/bash` は 3.2 なので、3.2 にない機能は使わない。想定運用環境は既定（手元の作業ツリー）で、テストはコミットしない。ADR: なし（同上）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 偽の runner `ConcurrentFake`

#### ステップ 1-1: `ConcurrentFake` を足す

-   **変更対象ファイル:** `internal/cmdrunner/testutil/mocks.go`
-   **作業内容:**
    -   [x] 設計書 §3.4 の `Route`・`ErrorTB`・`ConcurrentFake`・`NewConcurrentFake`・`Run`・`RunInput`・`Calls`・`InFlight`・`MaxInFlight`・`Done` を足す。振る舞いは設計書 §3.4 の箇条書きのとおりにする。
    -   [x] `Release` や context を待つ間は、内部の排他制御を持たないようにする（設計書 §7.1「待つ間は排他制御を外す」）。
    -   [x] `Fake`・`Step`・`TB` を変えていないことを、差分で確かめる。
-   **完了条件:** `go test -tags test -race ./internal/cmdrunner/...` が通る。

#### ステップ 1-2: `ConcurrentFake` のテスト

-   **変更対象ファイル:** `internal/cmdrunner/testutil/mocks_test.go`
-   **作業内容:**
    -   [x] `ErrorTB` を満たし `Errorf` を記録する記録係を、`recorder` と別の名前で足す。読み取りの goroutine から同時に呼ばれうるので、記録は排他制御で守る。既存の `recorder` は変えない。
    -   [x] 設計書 §7.1 の末尾の箇条書きの 6 点（一致しない呼び出しと 2 回目の呼び出し、呼ばれない必須の `Route`、`Effect` と重複した `Route`、終わった context、`Release`・context・`IgnoreContext` による終わり方、`Calls`・`InFlight`・`MaxInFlight` の数え方）を確かめるテストを足す。待ちを含む事例は `synctest.Test` の中で書く。
    -   [x] 各テストについて、確かめる振る舞いを `ConcurrentFake` から外すと失敗することを確かめ、コミットメッセージに書く。
-   **完了条件:** 上のテストが `-race` 付きで通る。

#### ステップ 1-3: パッケージの一覧の行

-   **変更対象ファイル:** `docs/dev/conventions/package_reference.md`
-   **作業内容:**
    -   [x] 148 行の `internal/cmdrunner/testutil` の行に、`ConcurrentFake`（コマンドの名前と引数で応答を選び、同時の呼び出しに安全で、応答を返す時点を制御できる偽の runner）を書き足す。
-   **完了条件:** `make doc-guard` が通る。

### フェーズ 2: 既存のテストの付け替えと差分の範囲の一時スクリプト

#### ステップ 2-1: `internal/fixprguard` の `mentions` のテストを付け替える

-   **変更対象ファイル:** `internal/fixprguard/mentions_test.go`
-   **作業内容:**
    -   [x] `msInput.steps` と `msInput.restSteps` は、直列の手順を作るまま残す。期限を過ぎた事例の `Fake` が使うためである。これとは別に、`msInput.steps` の各 `Step` を `Route` に包む関数を足す。
    -   [x] その関数は、`issue-comments`・`line-comments`・`reviews` のどれかで `stop` か `fail` により止まる事例に限り、それより後の段に空のページを返す `Optional` の `Route` を足す（設計書 §7.2）。`repo`・`user` で止まる事例（534-558 行）には、読み取りの `Route` を足さない。`repo`・`user` の `Route` だけを持つ `ConcurrentFake` で実行する（設計書 §7.1 の AC-02 の行）。
    -   [x] `runMentionsCtx` が、その関数の `Route` で作った `ConcurrentFake` を使うようにする。
    -   [x] 期限を過ぎた 2 つの事例（668-679 行）は、`msInput.steps` で作った `Fake` のまま残し、`synctest.Test` の中で実行する（設計書 §7.1 の AC-02 の行）。`t.Run` と `t.Parallel` は `synctest.Test` の外の `t` で呼ぶ。`synctest.Test` に渡した関数の中では、その関数が受け取る `t` から context を作り、関数の中の `t` では `t.Run`・`t.Parallel` を呼ばない。
    -   [x] 各事例の入力と期待する結果（`state`・`reason`・`stage`・`mentions`、本文が出力に現れないことの確かめ）を変えない（AC-13）。`msInput` と事例の表の構造体にフィールドを足さない。今より長い名前のフィールドを足すと、`gofumpt` が既存のフィールドの行の桁をそろえ直し、`test-cases` が既存の宣言の中の変更として数えるためである。
    -   [x] 付け替えた配線がテストを空回りさせないことを、直列の `PRMentions` を壊して確かめ、コミットメッセージに書く。たとえば、`reviews` の読み取りを飛ばすと、成功の事例が「呼ばれない必須の `Route`」で失敗することである。
-   **完了条件:** `PRMentions` を直列のまま変えずに、`go test -tags test -race ./internal/fixprguard/...` が通る。

#### ステップ 2-2: `cmd/fixprguard` の `TestMentionsRun` を付け替える

-   **変更対象ファイル:** `cmd/fixprguard/test_helpers.go`、`cmd/fixprguard/main_test.go`
-   **作業内容:**
    -   [x] `test_helpers.go` に、`gh` に任意の `cmdrunner.InputRunner` を渡して `testRun` を作る補助を足す。`newTestRun` は、`cmdrunnertestutil.New(t, gh...)` をその補助に渡す形に書き替え、`env` を組み立てる場所を 1 つにする。`newTestRun` の引数と振る舞いは変えない。
    -   [x] `TestMentionsRun` の `ok` と `unreadable_exits_0` の 2 つの事例が、`gh` に `ConcurrentFake` を渡すようにする（設計書 §7.2）。期待する出力と、本文が漏れないことの確かめは変えない。
    -   [x] `main_test.go` のほかのテストを変えない。
-   **完了条件:** `go test -tags test -race ./cmd/fixprguard/...` が通る。

#### ステップ 2-3: 差分の範囲を確かめる一時スクリプト

-   **変更対象ファイル:** `docs/tasks/0159_mentions_parallel_read/_checks/diff_scope.sh`（新しいファイル）
-   **作業内容:**
    -   [x] マージの基点と比べるコミットを引数で受け取り、2 つのコミットの間の差分について次の 4 つの確かめを行うスクリプトを書く。各確かめの結果を 1 行ずつ出し、通ったかを終了コードで示す。一時スクリプトに必須の 4 つの性質（目的のものを検出する、正常なときに検出しない、決められないときは通ったと報告しない、呼び出し元を汚さない。[requirements_process.md](../../dev/conventions/requirements_process.md) §4「Temporary scripts (`_checks/`)」）だけを持たせ、それを超える防御は入れない。
        -   `scope`: `internal/` と `cmd/` の下で変わったファイルが、次の 6 つに限られること。`internal/fixprguard/mentions.go`、`internal/fixprguard/mentions_test.go`、`cmd/fixprguard/test_helpers.go`、`cmd/fixprguard/main_test.go`、`internal/cmdrunner/testutil/mocks.go`、`internal/cmdrunner/testutil/mocks_test.go`。`cmd/fixprguard` のテストでないコードと `internal/fixprguard/types.go`（プロトコル番号）が変わらないことも、これで確かめる。変わったファイルの一覧も出す。
        -   `output-types`: マージの基点の `internal/fixprguard/mentions.go` の、出力の型と JSON のメンバ名と値の定義（`e1feb2d5` では 56-187 行。`type MentionScanRequest struct {` の行から `MentionScanResult` の型を閉じる行まで）が、比べるコミットの `mentions.go` に、同じ並びのまま連続して含まれること。範囲は行番号でなく、この 2 つの行で見つける。どちらかが見つからないときは通らないと報告する。
        -   `reads-only`: `internal/fixprguard/mentions.go` で変わった行が、次の範囲だけにあること（AC-08）。削られた行は、`PRMentions` の関数の中（`func (g *GitHub) PRMentions(` の行から、その関数を閉じる行まで）だけにある。足された行は、`PRMentions` の関数の中か、マージの基点にあるどの宣言（関数と、トップレベルの `const`・`var`・`type` の宣言。`import` の宣言を除く）にも入らない場所（新しい関数や型、`import` の宣言の中）だけにある。新しく足した関数や型が 3 つの読み取りを進める処理に限られることは、PR-2 のレビューで読む。
        -   `test-cases`: 既存のテストの事例の入力と期待する結果の行が変わらないこと（AC-13・AC-10）。削られた行と足された行の両方を数える。
            -   `internal/fixprguard/mentions_test.go`: 削られた行が次の 2 か所の中だけにあり、足された行が次の 2 か所の中か、マージの基点にあるどの宣言（関数と、トップレベルの `const`・`var`・`type` の宣言。`import` の宣言を除く）にも入らない場所（新しい関数、`import` の宣言の中）だけにあること。(a) 偽の runner を組み立てる関数（`msInput` の手順を作るメソッド、`runMentions`、`runMentionsCtx`）。(b) `TestPRMentionsErrors` の事例を実行する部分（事例の表の後の `t.Run(tc.name, ...)` の行から関数の終わりまで）。事例の表、ほかの既存のテストの関数の行、事例の入力に使うトップレベルの宣言（`const` の宣言、`defaultMentionRequests`、`msComment`・`msReview`・`msInput` の型など）の行は許さない。
            -   `cmd/fixprguard/main_test.go`: 変わった行が、`TestMentionsRun` の最初の `t.Run(tc.name, ...)` の行から、次の `for _, tc := range` の行の前までだけにあること。期待する出力（`want`）を持つ事例の表の行は許さない。
            -   範囲は行番号でなく、宣言の見出しの行（`func `・`const `・`var `・`type ` で始まる行）、その宣言を閉じる 1 桁目の `}` か `)` の行（1 行で終わる宣言はその行だけ）、`t.Run(tc.name` の行、`for _, tc := range` の行で見つける。`reads-only` の範囲も同じ手がかりで見つける。削られた行の範囲はマージの基点のファイルで、足された行の範囲は比べるコミットのファイルで、同じ行を手がかりに見つける。手がかりの行が見つからないときは通らないと報告する。
            -   (a) と (b) の中の変更が事例の意味を変えていないこと（たとえば結果の比べ方を弱めていないこと）は、この確かめでは分からないので、PR のレビューで読む（§7.1 の AC-13 の行の manual）。
    -   [x] 実装の途中で、6 つ以外のファイルを変える必要や、`test-cases` が許す範囲の外の行を削る必要が出たときは、スクリプトを広げずに、決定の変更として人に問う。
    -   [x] 各確かめが少なくとも 1 つの壊し方で失敗することを確かめ、§7.2 の壊しの記録に書く。
-   **完了条件:** §7.2 の壊しの記録が埋まっている。

#### ステップ 2-4: PR-1 のグリーンゲートと記録

-   **変更対象ファイル:** 本計画書（記録だけ）
-   **作業内容:**
    -   [x] `make fmt` を走らせる。
    -   [x] `make test` と `make lint` を走らせ、どちらも通ることを確かめる。`PRMentions` は直列のままである（AC-13 の `test`）。
    -   [x] `make test` が、ステップ 1-1 で足した `//go:build test` の `mocks.go` を `-tags test` でコンパイルしていることを、`internal/cmdrunner/testutil` の結果の行で確かめる。
    -   [x] `make deadcode` を走らせ、出力がないことを確かめる。
    -   [x] `_checks/diff_scope.sh` を、マージの基点とフェーズ 2 を終えたコミットで走らせ、§7.2 の実行の記録（PR-1）と §7.4 に出力を書く。`scope` が出す一覧に `internal/fixprguard/mentions.go` がないこと（PR-1 では直列の実装を変えていないこと）を確かめ、実行の記録に書く。
    -   [x] 進捗の記録をコミットする。
-   **完了条件:** グリーンゲートと `make deadcode` が通り、`diff_scope.sh` の 4 つの確かめが通る。

### PR-1 作成ポイント: concurrent fake runner and mentions test migration

**対象ステップ**: 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4

**推奨タイトル**: `test(0159): 同時の呼び出しに安全な偽の runner を足し、mentions のテストを付け替える`

**レビュー観点**: ConcurrentFake が設計書 §3.4 の振る舞い（引数での選択、重複と未呼び出しの報告、Release と context、待つ間に排他制御を持たないこと）を満たすか / mentions_test.go と TestMentionsRun の事例の入力と期待する結果が変わっていないか（AC-13、diff_scope.sh の test-cases） / 直列の実装のまま全テストが通るか

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-1 は、同時の呼び出しに安全で synctest の中で正しく待つ偽の runner という並行処理の部品であり、上位でないモデルが実装すると、待つ間に排他制御を持つなどの誤りで、PR-2 の並列化のテストが止まったり、確かめたいことを確かめずに通ったりしやすいため。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1400
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: `PRMentions` の並列化

#### ステップ 3-1: 調整役を入れ、並列化のテストを足す

-   **変更対象ファイル:** `internal/fixprguard/mentions.go`、`internal/fixprguard/mentions_test.go`
-   **作業内容:**
    -   [x] `PRMentions` の 3 つの読み取り（216-233 行）を、設計書 §3.1 の読み取りの表・結果の型・調整役に替える。`repo` と `user` の段は変えない。結果の決め方は設計書 §3.2、取り消しと期限は設計書 §3.3 に従う。設計書の Go のコードは形を示すもので、そのコメントの `AC-NN` は写さない。
    -   [x] `ok` のときに `findings` が `nil` なら空の配列にする処理（235-237 行）を残す。3 つの空の枠をつなぐと `nil` になるためである。
    -   [x] 読み取りごとに専用の `reviewReader` を作る（設計書 §1.3、H-01）。`review_state.go` は変えない。
    -   [x] 設計書 §7.1 の表の AC-01・AC-02・AC-03・AC-05・AC-11・AC-06・AC-07・AC-12 の行のテストを、`synctest.Test` と `ConcurrentFake` で `mentions_test.go` に足す。AC-01 のテストでは、複数のページを持つ読み取りについて、`Calls` で各エンドポイントのページが 1 ページ目から順に呼ばれたことも確かめる。
    -   [x] 失敗した読み取りより順が後の読み取り（設計書 §3.1 の読み取りの表で後ろに並ぶ読み取り）が、先に項目を見つけて成功する事例を足す（AC-04）。たとえば、`reviews` が項目を返して成功した後に `issue-comments` が失敗し、`mentions` が空であることを確かめる。既存の失敗の事例は、後の段が `Optional` の空のページなので、後の読み取りの項目が混じらないことを確かめていないためである。
    -   [x] テストが止まったままにならないための注意（設計書 §7.1 の 2 つの箇条書き）を守る。加えて、次の 3 点を守る。`t.Run` と `t.Parallel` は `synctest.Test` の外で呼ぶ。`Release` は 1 度だけ閉じる（`t.Cleanup` では、まだ閉じていないものだけを閉じる）。`PRMentions` の結果を返すチャネルは容量 1 以上にする。
    -   [x] 各テストについて、設計書 §7.1 の表の 3 列目の変更を加えると失敗することを確かめ、コミットメッセージに書く。期限を過ぎた事例では、`go test` の 10 分の期限まで止まったままにならないことも確かめる。AC-07 の行は表の 3 列目が「—」なので、結果を組み立てるときに失敗した読み取りの応答の本文を出力に混ぜる変更で失敗することを確かめる。
    -   [x] AC-04 は、失敗のときにほかの枠の `findings` を返す変更を加え、付け替えた `TestPRMentionsErrors` の事例（`line_comments_rejected_discards_issue_findings`・`reviews_rejected_discards_earlier_findings`・`reviews_output_too_large`）と、上で足した事例が失敗することを確かめ、コミットメッセージに書く。
    -   [x] 既存の事例の表（`TestPRMentions`・`TestPRMentionsObservedExclusions`・`TestPRMentionsErrors`）と期待する結果は変えない。偽の runner を組み立てる関数を変えるときは、既存の呼び出しの振る舞いを保ったまま足す（AC-13）。ステップ 2-1 と同じく、`msInput` と事例の表の構造体にフィールドを足さず、新しいテストの入力は新しい補助の関数か `Route` の組み立てで作る。新しいテストは既存のテストの関数の中に足さず、新しい関数にする（`test-cases` は既存の関数の中で足された行も数える）。
    -   [x] 調整役と新しいテストを 1 つのコミットにまとめる。そのコミットのメッセージに、正しさの条件と、それを固定するテストの名前を書く（§1 の実装原則）。
-   **完了条件:** `go test -tags test -race ./internal/fixprguard/... ./cmd/fixprguard/...` が通る。

### フェーズ 4: ガイドの追記と記録

#### ステップ 4-1: ガイドに追記する

-   **変更対象ファイル:** `docs/dev/guides/fixprguard_guide.md`
-   **作業内容:**
    -   [x] 5 章の `mentions` の節に、設計書 §3.6 の 2 点を書き足す。出力のメンバ、状態の表、理由の表、段の表、発生元の表は変えない。
    -   [x] 書き足した内容が、ステップ 3-1 の実装（同時に読む範囲、返す段の決め方、`reason` を決める時点、取り消した読み取りを数えないこと）と合うことを、実装を読んで確かめる。
-   **完了条件:** `make doc-guard` が通る。

#### ステップ 4-2: PR-2 のグリーンゲートと記録

-   **変更対象ファイル:** 本計画書（記録だけ）
-   **作業内容:**
    -   [x] `make fmt` を走らせる。
    -   [x] `make test` と `make lint` を走らせ、どちらも通ることを確かめる。
    -   [x] `make deadcode` を走らせ、出力がないことを確かめる。
    -   [x] `_checks/diff_scope.sh` を、マージの基点とフェーズ 4 を終えたコミットで走らせ、§7.2 の実行の記録（PR-2）と §7.4 に出力を書く。
    -   [x] AC-09 の差分を、requirements_process.md §4「`diff` verification」の決まったコマンド（Fixed commands）で §7.3 に記録する。
    -   [x] 進捗の記録をコミットする。
-   **完了条件:** グリーンゲートと `make deadcode` が通り、`diff_scope.sh` の 4 つの確かめが通り、§7.3 の記録がある。

### PR-2 作成ポイント: parallel mentions reads and guide

**対象ステップ**: 3-1 / 4-1 / 4-2

**推奨タイトル**: `perf(0159): fixprguard mentions の 3 つの読み取りを同時に進める`

**レビュー観点**: 失敗が 1 つでもあれば ok を返さず、返す stage と reason が直列のときと同じか（AC-04〜AC-06・AC-11） / 順が後の読み取りだけを取り消し、起動した gh がすべて戻るまで返さないか（AC-12） / データの競合がなく、review-state の経路と既存の事例を変えていないか（AC-10・AC-13） / ガイドの追記が実装と合い、5 章 mentions の節の 2 点に限られるか（AC-09）

**実装モデル要件**: high

**判定理由**: ステップ 3-1 は、ADR-0015 が守る mentions の止める判断（失敗したら ok を返さない）を並行処理で組み替える、セキュリティの関門の変更（mkplan.md の手順 8 のパネル方式の条件に当たる）であり、上位でないモデルが実装すると、取り消しの範囲や結果の枠の扱いを誤って、失敗のときに ok を返したり、終わった順で stage と reason が変わったりしやすいため。

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1405
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

フェーズの順は、設計書 §8 の実装優先順位（偽の runner → テストの付け替え → 並列化 → ガイド）に従う。

-   **M1（フェーズ 1・2 完了、PR-1）:** `ConcurrentFake` とそのテストがあり、`mentions` の既存のテストが直列の実装のまま `ConcurrentFake` で通る。
-   **M2（フェーズ 3・4 完了、PR-2）:** `PRMentions` が 3 つの読み取りを同時に進め、並列化のテストとガイドの追記がある。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4 | `ConcurrentFake` とそのテスト、パッケージの一覧の行、`mentions` のテストの付け替え、差分の範囲の一時スクリプト | standard+high-review | auto |
| PR-2 | 3-1 / 4-1 / 4-2 | `PRMentions` の並列化と並列化のテスト、ガイドの追記 | high | auto |

## 4. テスト戦略 (Test Strategy)

-   **ユニットテスト:** 並列化を確かめるテストは、設計書 §7.1 の表のとおり、`synctest.Test` の中で `ConcurrentFake` を使い、`internal/fixprguard/mentions_test.go` に置く。`ConcurrentFake` 自身のテストは `internal/cmdrunner/testutil/mocks_test.go` に置く。どれも `make test` が `-race` 付きで走らせる。
-   **既存のテストの付け替え:** PR-1 で、事例の入力と期待する結果を変えずに偽の runner だけを替え、直列の実装のまま通ることを確かめる（設計書 §7.2、AC-13）。事例の行が変わらないことは、PR-1 と PR-2 の両方で `_checks/diff_scope.sh` の `test-cases` が確かめる。`review-state` と、`mentions` 以外のテストは変えない（AC-10）。
-   **差分の確かめ:** AC-08・AC-10・AC-13 は `_checks/diff_scope.sh`、AC-09 は差分を読んだ記録で確かめる（設計書 §7.3、§1.2）。
-   **統合テスト:** 足さない。本物の `gh` を同時に起動するテストはネットワークに触れるので行わない（設計書 §7.4）。
-   **後方互換:** 引数・出力・終了コード・プロトコル番号を変えないことは、既存のテスト（`TestMentionsRun` を含む）と AC-08 の `scope` の確かめで確かめる。

## 5. リスク管理 (Risk Management)

-   **テストが止まったままになる:** synctest の中で `Release` を閉じ忘れたり、排他制御を持ったまま待ったりすると、テストが止まるか異常終了する。設計書 §7.1 の注意とステップ 3-1 の 3 点を守る。
-   **偽の runner の誤りでテストが空回りする:** `ConcurrentFake` が `Optional` でない `Route` の未呼び出しを報告しないと、読み取りが進まなくてもテストが通りうる。ステップ 1-2 で、報告の振る舞いを壊すとテストが失敗することを確かめる。
-   **事例の意味が付け替えで変わる:** PR-1 で、直列の実装のまま付け替えたテストを通す。変わった行の位置は `_checks/diff_scope.sh` の `test-cases` が確かめ、事例を実行する部分の変更の意味は PR のレビューで読む（AC-13）。
-   **変更が許した範囲の外に及ぶ:** `_checks/diff_scope.sh` の `scope` が 6 つのファイルの外の変更を、`test-cases` が既存の事例の行の変更を、`reads-only` が `mentions.go` の `PRMentions` の外の行の削除を検出する。必要が出たときは決定の変更として人に問う（ステップ 2-3）。
-   **予定の遅れ:** 本タスクは 1 つの関数とテストに閉じるので、予備は設けない。synctest の扱いで詰まったときは、設計書 §7.1 の注意から外れていないかを先に確かめる。

## 6. 実装チェックリスト (Implementation Checklist)

-   [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 2-1 / 2-2 / 2-3 / 2-4）
-   [ ] PR-2 マージ済み（対象ステップ: 3-1 / 4-1 / 4-2）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

### 7.1. 検証の表

テストの名前は実装のときに決める。下の表では、テストを置くファイルと、設計書 §7.1 の表のどの行の作り方で確かめるかを示す。`/runplan` は、テストを書いた後、`path::TestName` の形で名前を書き足す。

| AC | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|
| AC-01 | `test` | `internal/fixprguard/mentions_test.go` の並列化のテスト（設計書 §7.1 の AC-01 の行: `InFlight` が 3、`MaxInFlight` が 3。複数のページを持つ読み取りで、各エンドポイントのページが 1 ページ目から順に呼ばれたこと） | 3-1 |
| AC-02 | `test` | `internal/fixprguard/mentions_test.go` の並列化のテスト（設計書 §7.1 の AC-02 の行: `Calls` の 1 つ目と 2 つ目）と、`TestPRMentionsErrors` の `repo`・`user` の失敗と期限を過ぎた事例（付け替えたもの） | 2-1, 3-1 |
| AC-03 | `test` | `internal/fixprguard/mentions_test.go` の並列化のテスト（設計書 §7.1 の AC-03 の行: 複数の終わる順で、直列の期待値とバイト単位で一致）、`cmd/fixprguard/main_test.go::TestMentionsRun` の `ok` | 2-2, 3-1 |
| AC-04 | `test` | `internal/fixprguard/mentions_test.go::TestPRMentionsErrors` の 3 つの読み取りの失敗の事例（`ConcurrentFake` で実行。後の段は `Optional`）と、順が後の読み取りが項目を見つけて成功した後に前の読み取りが失敗する並列化のテスト | 2-1, 3-1 |
| AC-05 | `test` | `internal/fixprguard/mentions_test.go` の並列化のテスト（設計書 §7.1 の AC-05・AC-11 の行の 2 つの事例） | 3-1 |
| AC-06 | `test` | `internal/fixprguard/mentions_test.go` の並列化のテスト（設計書 §7.1 の AC-06 の行: 失敗の後に期限を過ぎても `rejected`） | 3-1 |
| AC-07 | `test` | `internal/fixprguard/mentions_test.go::TestPRMentions/output_has_no_body_text`（付け替えたもの）と、2 つ以上が失敗する並列化のテストでの本文の確かめ、`cmd/fixprguard/main_test.go::TestMentionsRun` | 2-1, 2-2, 3-1 |
| AC-08 | `diff`, `manual` | `_checks/diff_scope.sh` の `scope`・`output-types`・`reads-only`（§7.2 の記録。出力と 2 つのコミットの ID は §7.4）。PR-1 と PR-2 のそれぞれで走らせる。manual（補助）: PR-2 のレビューで、`mentions.go` に足した関数が 3 つの読み取りを進める処理に限られることを読む | 2-3, 2-4, 4-2 |
| AC-09 | `diff`, `manual` | diff: 差分を読んだ記録（§7.3、比べるパス `docs/dev/guides/fixprguard_guide.md`）。manual: PR-2 のレビューで、追記の内容が 2 点に限られ、実装と合うことを読む | 4-1, 4-2 |
| AC-10 | `test`, `diff` | test: `make test` で、`review-state` と `mentions` 以外の既存のテストが通る。diff: `_checks/diff_scope.sh` の `scope`（`review_state.go` とほかのテストのファイルが変わらないこと）と `test-cases`（`cmd/fixprguard/main_test.go` で変わった行が `TestMentionsRun` の事例を実行する部分の中だけにあること）。§7.2 の記録、出力は §7.4 | 2-2, 2-3, 2-4, 4-2 |
| AC-11 | `test` | `internal/fixprguard/mentions_test.go` の並列化のテスト（設計書 §7.1 の AC-05・AC-11 の行の事例 (1): 取り消した `reviews` が返す段にならない） | 3-1 |
| AC-12 | `test` | `internal/fixprguard/mentions_test.go` の並列化のテスト（設計書 §7.1 の AC-12 の行: 失敗の場合と期限を過ぎた場合の 2 つ。結果が届いた時点で `InFlight` が 0） | 3-1 |
| AC-13 | `test`, `diff`, `manual` | test: 付け替えた `mentions` のテスト（`internal/fixprguard/mentions_test.go` の全事例と `cmd/fixprguard/main_test.go::TestMentionsRun`）が、PR-1 の `make test` で直列の実装のまま、PR-2 の `make test` で並列化した実装で通る。diff: `_checks/diff_scope.sh` の `test-cases`（既存の関数の中で変わった行が、偽の runner を組み立てる部分と事例を実行する部分の中だけにあること）。§7.2 の記録、出力は §7.4。manual（補助）: PR のレビューで、偽の runner を組み立てる部分と事例を実行する部分の変更が事例の意味を変えていないことを読む | 2-1, 2-2, 2-3, 2-4, 3-1, 4-2 |

テストの名前（PR-2、すべて `internal/fixprguard/mentions_test.go`）: AC-01 `TestPRMentionsReadsStartTogether`、AC-02 `TestPRMentionsRepoAndUserFirst`、AC-03 `TestPRMentionsFindingsFollowTableOrder`、AC-04 `TestPRMentionsFailureDiscardsOtherReads`、AC-05・AC-11 `TestPRMentionsFirstFailureInTableOrder`、AC-06 `TestPRMentionsReasonJudgedWhenReadReturns`、AC-07 `TestPRMentionsMultipleFailuresKeepBodiesOut`、AC-12 `TestPRMentionsWaitsForEveryRead`。

### 7.2. 一時スクリプトの記録

#### `_checks/diff_scope.sh`

-   **スクリプト:** `docs/tasks/0159_mentions_parallel_read/_checks/diff_scope.sh`。マージの基点と比べるコミットの間の差分が、`mentions` の 3 つの読み取りを進める処理とテストに限られることを確かめる。確かめる AC: AC-08、AC-10、AC-13。
-   **確かめ:** `scope`、`output-types`、`reads-only`、`test-cases`。各確かめは、少なくとも 1 つの壊し方で失敗する。
-   **予定の実行:**
    -   PR-1 を作る前に、`/runplan` のエージェントが、フェーズ 2 を終えたコミットを比べるコミットにして 1 回走らせる。
    -   PR-2 を作る前に、`/runplan` のエージェントが、フェーズ 4 を終えたコミットを比べるコミットにして 1 回走らせる。
-   **テスト:** コミットしない。
-   **壊しの記録:** 確かめたコミット `838247eeb902`（レビューで、スクリプトの `grep` に `-F` を足し、最上位のディレクトリへ移り、`git diff` の失敗で止めるようにした後に、壊しの確かめをやり直した）。壊しは、このコミットの木から作った、どのブランチにも属さない一時のコミット（`git commit-tree`）で行い、作業木は変えていない。結果は終了コード。
    -   `scope`: `internal/fixprguard/types.go` に 1 行足した（`scope: FAIL`、終了 1）。同じファイルのプロトコル番号を `12` から `13` にした（`scope: FAIL`、終了 1）。
    -   `output-types`: 出力の型の JSON のメンバ名 `state` を `status` にした（`output-types: FAIL`、終了 1。`reads-only` も `FAIL`）。
    -   `reads-only`: `unreadableMentions` の中の 1 行を変えた（`reads-only: FAIL`、終了 1）。`PRMentions` の中の 1 行を削った場合は 4 つとも `PASS`（終了 0）で、誤検出はない。
    -   `test-cases`: `TestPRMentionsErrors` の事例の期待する `reason` を変えた、`TestMentionsRun` の期待する出力の `stage` を変えた、事例の入力に使う定数 `testSourceryReviewer` の値を変えた、のそれぞれで `test-cases: FAIL`（終了 1）。
    -   存在しないコミットを渡したときは、4 つの確かめを出さずに終了 2 で止まる。リポジトリの最上位でない `internal/` から実行しても、最上位からのときと同じ出力と終了 0 になる。
-   **実行の記録（PR-1）:** 比べるコミット `838247eeb902`、マージの基点 `e06691ac2609`（レビューによるスクリプトの変更の後にやり直した）。結果: 4 つの確かめが通った（終了 0）。出力は §7.4 に書いた。`scope` の一覧に `internal/fixprguard/mentions.go` はなく、PR-1 では直列の実装を変えていない。
-   **実行の記録（PR-2）:** 比べるコミット `fbc2a1aeb795`、マージの基点 `376813ca3f97`。結果: 4 つの確かめが通った（終了 0）。出力は §7.4 に書いた。`scope` の一覧は `internal/fixprguard/mentions.go` と `internal/fixprguard/mentions_test.go` の 2 つだけである。

### 7.3. 記録した差分の読み取り

AC-09 は、ガイドの小さな差分なので、差分を読んだ記録で確かめる（[requirements_process.md](../../dev/conventions/requirements_process.md) §4「`diff` verification」、§1.2）。`/runplan` が、ステップ 4-1 を実装したコミットの後で、同じ節の決まったコマンド（Fixed commands）を走らせ、下の形で記録する。AC-09 はファイルの範囲を限る AC ではないので、ファイルの一覧は記録しない。

Diff record (AC-09):

- Compared paths: `docs/dev/guides/fixprguard_guide.md`
- Merge-base: `376813ca3f97f578b7b3c4926167dbc5487af2e3`
- Compared commit: `fbc2a1aeb795d1eb9f3c005c2d8dc0499bb8f54a`

Path diff:

````text
diff --git a/docs/dev/guides/fixprguard_guide.md b/docs/dev/guides/fixprguard_guide.md
index 212d19640a1857d37def545d6f3a85a8fcafd19f..708efb006466508d2ade892ceff40d7e80008dfe 100644
--- a/docs/dev/guides/fixprguard_guide.md
+++ b/docs/dev/guides/fixprguard_guide.md
@@ -441,6 +441,8 @@ fixprguard mentions --protocol 12 --observed-bot coderabbit=coderabbitai --obser

 出力: `protocol`、`state`、`reason`、`stage`、`mentions`（要素は `source`・`url`・`createdAt`・`updatedAt`〔`review` は省略〕・`byUser`・`byBot`、順序は `issue-comment` → `line-comment` → `review` の API 返却順）。`ok`・`unreadable` のどちらも終了コード `0` で、引数の誤りだけ終了コード `2` になる。

+**読む順と失敗したときの段。** `repo`・`user` の段を順に読んだ後、3 つのエンドポイント（`issue-comments`・`line-comments`・`reviews`）を同時に読む。2 つ以上の段が失敗したときは、読み取りが終わった順ではなく `issue-comments` → `line-comments` → `reviews` の順で最初の段を `stage` として返し、`reason` はその段の読み取りが終わった時点で決める。ある段の失敗を受けて `fixprguard` 自身が取り消した読み取りは、失敗として数えない。
+
 **状態。**

 | `state` | 意味 |
````

### 7.4. diff スクリプトの出力

PR-1（比べるコミット `838247eeb902`、マージの基点 `e06691ac2609`）:

```text
changed files under internal/ and cmd/:
  cmd/fixprguard/main_test.go
  cmd/fixprguard/test_helpers.go
  internal/cmdrunner/testutil/mocks.go
  internal/cmdrunner/testutil/mocks_test.go
  internal/fixprguard/mentions_test.go
scope: PASS
output-types: PASS
reads-only: PASS
test-cases: PASS
```

PR-2（比べるコミット `fbc2a1aeb795`、マージの基点 `376813ca3f97`）:

```text
changed files under internal/ and cmd/:
  internal/fixprguard/mentions.go
  internal/fixprguard/mentions_test.go
scope: PASS
output-types: PASS
reads-only: PASS
test-cases: PASS
```

## 8. 完了基準 (Success Criteria)

-   AC-01〜AC-13 がすべて確かめられている。
-   `make test`、`make lint`、`make deadcode` が通る。
-   壊しての確かめの結果が、テストのコミットメッセージと §7.2 の壊しの記録にある。
-   並列化のコミットのメッセージに、正しさの条件と、それを固定するテストの名前がある。
-   ガイドの追記（AC-09）と、パッケージの一覧の行（ステップ 1-3）がある。

## 9. 次のステップ (Next Steps)

1. 本計画書の PR をレビューし、`/runpr` で承認してマージする。
2. `/runplan 0159` でフェーズ 1・2 を実装し、PR-1 を開く。
3. PR-1 のマージの後、`/runplan 0159` でフェーズ 3・4 を実装し、PR-2 を開く。
4. PR-2 のマージの後、人が `main` を更新し、`make install-fixprguard` で `fixprguard` を入れ直す。プロトコル番号は変わらないので、`/runpr`・`/fixpr` の手順は変わらない。
5. 要件書 4.1 のとおり、実際の PR で `mentions` の所要時間を測ってよい。参考の記録であり、GitHub を読む操作なので人の承認を得て行う。

## 変更履歴

- 2026-12-10 承認（isseis、#1391）
