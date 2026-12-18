# 実装計画書：/runpr の待機を fixprguard の wait に置き換える

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-16 |
| Review date | 2026-12-16 |
| Reviewer | isseis |
| Comments | - |

---

## 1. 実装概要

### 1.1 目的

承認済みの [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、次の 3 つを実装する。

1.  `internal/fixprguard` に、`gh` の失敗の印、待機の状態とトークン、呼び出し側の一覧の解析、ラウンドの判定（`JudgeWaitRound`）を足す（設計書 3.3・3.4・3.6・3.8）。
2.  `cmd/fixprguard` にサブコマンド `wait` を足し、利用ガイドに書く（設計書 3.1・3.2・3.5・3.7・4 章）。
3.  `runpr.md` の 3 つの待機の場面を `wait` の呼び出しに切り替え、関係する手順書と、呼び出し箇所を固定するガードのテストを合わせる（設計書 6 章・7.4）。

本書の用語（待機、待つ対象、戻る理由、1 回の呼び出しの上限、待機全体の上限、待機の始まりと続き、引き継ぐ値、既知のスレッド、確かめ済みの URL）は、要件書 6 章のとおりである。ラウンド、累計の経過、待機の状態、束ねた値、トークンは、設計書の 1.1・1.2・1.3・3.6 のとおりである。`wait` の引数・出力・終了コード・判定の順序は設計書 3 章・4 章のとおりで、本書では繰り返さない。

### 1.2 実装方針

-   **PR の分け方:** 設計書 8 章の優先順位 1〜4 を、4 つの PR に分ける（1.4 の決定 1）。

    | 本書 | 設計書 8 章 | 中身 |
    |---|---|---|
    | PR-1 | 1 の前半 | `gh` の失敗の印と `IsGHCallFailure`、列挙の型、一覧と `--posted-request` の解析、束ねた値、待機の状態とトークン |
    | PR-2 | 1 の後半 | `JudgeWaitRound`（判定の順序、続いた経過、投稿した依頼の状態、待機全体の上限） |
    | PR-3 | 2・3 | `readPRState` の切り出し、`cmd/fixprguard` の `wait`、利用ガイド、利用ガイドの値の表のテスト |
    | PR-4 | 4 | `runpr.md`・`_context.md`・`_lib/harness.md`・`_lib/pr-review-escalation.md`、呼び出し箇所のガードのテスト、要件書 AC-26 の差分の確かめ |

-   **ツールと手順の順序:** `fixprguard` はインストール型のツールである。PR-4 の手順書の切り替えは、利用者が `wait` を持つツールを `main` から入れ直した後に始める（設計書 4.2・8 章）。そのため PR-4 の自動送信は `hold` にする。PR-1〜PR-3 は手順書を変えないので、`main` の手順書は、今の `pr-state` の待機のまま動き続ける。
-   **1 つの PR で入れるもの:** 設計書 8 章は、`wait` の呼び出しの形、出力、トークンの検査を、1 つの PR で `main` に入れることを求める。PR-1 と PR-2 が足す `internal/fixprguard` の部品は、`cmd/fixprguard` から呼ばれないので、ツールの利用者には届かない。利用者に届くのは PR-3 で、呼び出しの形、出力、トークンの検査はそろって `main` に入る。トークンの形は PR-3 のマージまでは変えてよい。マージの後に変えると、利用者が入れ直したツールと食い違う。
-   **プロトコル番号:** 上げない（要件書 AC-30）。どの PR も `internal/fixprguard/types.go` の `const Protocol = 12` を変えない。
-   **`pr-state` との共有:** ラウンドの読み取りは、`readPRState` を `pr-state` と共有する（設計書 3.2）。`pr-state` の出力は変えない（要件書 AC-32）。
-   **時間を待たないテスト:** `wait` のテストは、`env` に渡す偽の時計で時間を進める（設計書 7.2）。読みかけの読み取りが期限で切れる場面だけは、本物の時計と短い上限と、既存の `cmdrunnertestutil.Deadline`（`internal/cmdrunner/testutil/mocks.go:292`）で確かめる。

### 1.3 既存コード調査結果（基準コミット `bb5ff3e96`）

設計書の行番号はコミット `1f3992121` の時点のものである。`1f3992121` から `bb5ff3e96` までに、`cmd/`・`internal/`・`.claude/commands/`・`docs/dev/guides/fixprguard_guide.md`・`docs/dev/conventions/package_reference.md` の変更はない（`git diff --stat 1f3992121 bb5ff3e96 -- cmd internal .claude/commands docs/dev/guides/fixprguard_guide.md docs/dev/conventions/package_reference.md` の出力が空）。そのため、設計書の行番号はそのまま使える。

-   **`readPRState`（変える）:** `cmd/fixprguard/pr_state.go:341-416`。`list` のエラーは、`itemStop`（`:421-426`）で止まる出力に変えられ、エラーそのものは返さない（`:386-397`）。これを、エラーそのものも返すように変え、`pr-state` は今と同じ止まる出力にする（ステップ 2-1）。呼び出し元は `prState`（`:330`）だけである。
-   **`pr-state` の要求の組み立て（そのまま使う）:** `buildPRStateRequest`（`pr_state.go:168-206`）と `reviewStateRequests`（`:210-`）は、項目の値のフラグを検査して `prStateRequest`（`:146-157`）を作る。`wait` は、これを待つ対象ごとに呼んで要求を組み立てる（ステップ 2-3）。形の検査（`prStateItemsOf`、`:98-136`）は `--read` を前提にするので、`wait` は自分の形の検査を持つ。
-   **`pr-state` の出力の型（そのまま使う）:** `prStateResults`（`pr_state.go:271-278`）と `outcome[T]`（`:252-268`）。`wait` の `last.items` はこの型を使う（設計書 3.8）。
-   **`gh` の失敗（印を付ける）:** `ghFailure`（`internal/fixprguard/github.go:81-86`）と、`resolveRepository` の `ghci.UnreadableCall` の経路（`:105-109`）は、`ErrResponseRejected` を包んだエラーを作る。`StopKind`（`internal/fixprguard/errors.go:173-203`）は `errors.Is` で種類を決める。`stop()`（`cmd/fixprguard/main.go:478-490`）は、エラーの `Error()` の文をそのまま標準エラーに書く。`ghFailure` を呼ぶのは `pr-state` だけでなく、`head`・`list`・`begin`・`inspect`・`reply`・`edit-pr`・`append-pr`・`relay-*` の経路もある（`github.go`・`threads.go`・`write.go`・`relay_pr.go`・`relay_section.go`）。そのため、印は `StopKind` も `Error()` の文も変えない形にする（ステップ 1-1）。
-   **`env` と `osEnv`（足す）:** `cmd/fixprguard/main.go:269-282` と `:294-309`。`prStateLimit` と同じ形で、1 回の呼び出しの上限と時計を足す（ステップ 2-2）。テストの `newTestRun` と `newTestRunWithGH`（`cmd/fixprguard/test_helpers.go:284-309`）も同じ欄を埋める。
-   **フラグの解析（足す）:** `specs`（`main.go:162-253`）、`multiFlags`（`:327-339`）、`boolFlags`（`:342`。今は `flagCheck` だけ）。`--start` は `boolFlags` に足す。`--known-threads`・`--waiting-rows`・`--approved-urls`・`--posted-request`・`--resume`・`--for` は 1 回だけのフラグである。`spec` の `required` は待つ対象によらず必須のフラグしか表せないので、待つ対象ごとの必須は `wait` の形の検査が見る。
-   **診断の詳細（そのまま効く）:** `run`（`main.go:451-470`）は、`parse` のエラーを `fixprguard: <エラー> (see ...)` の 1 行にする。詳細のない `usage` だけの診断は、引数がないときと、知らないサブコマンドのとき（`main.go:383-390`）だけ出る。`TestUsageDiagnosticDetail`（`cmd/fixprguard/main_test.go:237`）は `specs` のすべてを回るので、`wait` を足せば位置引数の誤りの診断も確かめる。
-   **`specs` を回る既存のテスト（`wait` を足すと当たる）:**
    -   `TestGhTargetEnvRejected`（`main_test.go:280`）は、`usesGH` の `spec` ごとに 1 行を求めて失敗する。`wait` の行を足す（ステップ 2-3）。
    -   `TestGuideDescribesReviewerList`（`cmd/fixprguard/docs_test.go:582-616`）は、`--reviewer` を取るサブコマンドごとに、利用ガイド 5 章に `--reviewer LOGIN ...` を含む `` ### ` `` の見出しを求める。`wait` の `spec` を足すステップ 2-3 で、この見出しも足す。
-   **既存の fake とテストの部品（使う）:**
    -   `stepRunner`（`cmd/fixprguard/pr_state_test.go:209`）は、`mentions` が並行して読む 3 つの入口だけ順を問わず、ほかは順に返す。並行の呼び出しに安全である。`cmdrunnertestutil.Fake`（`internal/cmdrunner/testutil/mocks.go:39`）は順を厳しく問うので、`mentions` を読む `wait` のテストには使わない。
    -   `cmdrunnertestutil.Step.Effect`（`mocks.go:25-34`）は、結果を返す前に呼ばれる。
    -   `cmdrunnertestutil.Deadline`（`mocks.go:292-320`）は、指定した回の呼び出しで文脈が終わるまで待つ。同時に来た呼び出しでは、どれが指定の回になるかが決まらない。
    -   `pr_state_test.go` の応答の部品（`mentionsOKSteps`・`listOKSteps`・`ciSteps`、`prStateRun`、`standalone`・`checkMatchesStandalone`・`sameJSON`）と、本文を出さないことの確かめ（`TestPRStateOutputHasNoBody`、`:849`）。スレッドの応答は `cmd/fixprguard/test_helpers.go` の `threadsPage`（`:498`）にある。
-   **型の作り方のガード（行を足す）:** `internal/fixprguard/construction_test.go` は、同じパッケージの中の作り方を 2 つの表で限る。`restrictedConstructors`（`:17-29`）は、複合リテラル・`new`・型だけの宣言で作れる関数を限る。`restrictedFields`（`:49-`）は、フィールドを読み書きできる関数を限る。`zeroLiteralAllowed`（`:35`）の型は、空の複合リテラルを許す。パッケージの外（`cmd/fixprguard`）はフィールドに触れないが、ゼロ値は作れるので、既存の型は `usable()` でゼロ値を拒む（`types.go:113` など）。新しい型の守り方はステップ 1-2〜1-5 のとおりで、リーフパッケージに移す案は採らない（1.4 の決定 4）。
-   **値の上限（そのまま使う）:** `validThreadID`（`internal/fixprguard/types.go:176`）、`maxListThreads = 2000`（`internal/fixprguard/threads.go:23`）、`validCommentURL`（`threads.go:394`）、`maxRESTItems = 3000`（`internal/fixprguard/review_state.go:68`）、`ProfileUnknown`（`review_state.go:86`）。トークンの中身は、`internal/fixprguard` がすでに使う `internal/strictjson` で読む。
-   **利用ガイドの値の表のテスト（同じ形で足す）:** `TestGuideListsPRStateValues`（`cmd/fixprguard/docs_test.go:206-231`）は、5 章の節の値の表と、4 章のフラグの行が `pr-state` を名指しすることを確かめる。`wait` も同じ形にする（ステップ 3-2）。`TestGuideTable`（`:257`）は表を探す関数 `guideTable` のテストで、その関数は変えないので、このテストも変えない。
-   **文書の呼び出しのテスト（足す）:** `TestDocumentedInvocationsParse`（`docs_test.go:430`）は、`runpr.md` などのコードブロックの `fixprguard` の呼び出しを `parse` に通し、`checkDocumentedReviewer`（`:353`）でプレースホルダーを確かめる。`checkDocumentedReviewer` は、`pr-state` を先に `checkDocumentedPRState` に任せて戻り（`:354-356`）、それ以外の `--reviewer` を取るサブコマンドには `--reviewer` の数の規則を当てる（`:357-368`）。`wait` は `--reviewer` を取るが、`--for reviews` と `--for chosen-review` の呼び出しは `--reviewer` を渡さない。そのため、`wait` も先に専用の確かめに任せる（ステップ 3-2）。プレースホルダーは `strings.Fields` で分けるので、引用符ごと値になる（`acceptedRequestPlaceholder` と同じ）。
-   **呼び出し箇所のガード（直す）:** `TestFixprguardCallSites`（`internal/devguard/fixpr_docs_test.go:288-383`）は、`runpr.md` のステップ 3 とステップ 4 の `pr-state` の呼び出しの `--read` の組を、場面ごとに固定する。ステップ 3 の「a poll while waiting」と「a later CI poll」、ステップ 4 の「a poll after the request」の 3 つが `wait` に変わる。`TestRunprDocContract`（`:158-197`）は、ステップ 1 の `pr-state` と、ステップ 3 の `gh api` の呼び出しを確かめる（ステップ 4-3）。
-   **`runpr.md` の待機の場面（切り替える）:** 3 つの待機の場面は、場面 A（ステップ 3 の手動の PR レビューの待機）が `.claude/commands/runpr.md:627` の呼び出しと `:688-696`、場面 B（ステップ 3 の CI の待機）が `:823` と `:811-836`、場面 C（ステップ 4 の依頼の後の待機）が `:1680` と `:1675-1698` である（場面の名は設計書 6.2 のとおり）。`:627` と `:1680` の呼び出しは、残す `:1027`（質問の前の読み取り）と字面が同じである。到着時の読み取り（`:619`）は `ci-checks` を読むので、待機を切り替えた後も、`TestDocumentedInvocationsParse` が `runpr.md` に求める `pr-state` のすべての項目（`docs_test.go:439`）は残る。
-   **ほかの文書（足す）:** `_lib/harness.md:239-253`（OpenCode の規則 4 の時間の上限）、`_lib/pr-review-escalation.md:62-69`・`:94-96`（守りの部品の一覧）、`_context.md` の「Guard tool」の行、`package_reference.md` の `internal/fixprguard` の行（`:136`。主な公開の名前を足す PR-1・PR-2 で直す）。`docs/dev/guides/review_system.md` と `CLAUDE.md` は、待ち方に触れていないので変えない。
-   **ADR-0015 の決定 5（変えない）:** 要件書の PR（#1413）で足してある（`docs/dev/adr/0015-untrusted-review-threads.md:86-89`）。本書は変えない。

### 1.4 計画の際に決めたこと（2026-12-16）

1.  **4 つの PR に分ける（人に問うて決めた）:** 1.2 の表のとおりである。`internal/fixprguard` の部品を、判定（`JudgeWaitRound`）とそれ以外の 2 つに分ける。
    -   理由: `JudgeWaitRound` は、判定の順序 0〜5、続いた経過の更新、投稿した依頼の状態の遷移、待機全体の上限を持つ状態機械で、誤るとメンションの確認や止まる条件を失う。単独の PR にすれば、レビューが判定の順序と状態の遷移に集中できる。
    -   採らなかった案: 3 つの PR（`internal/fixprguard` を 1 つにまとめる）。`/runpr` は 1 回減るが、最初の PR が大きくなる。
    -   ADR: なし。PR の分け方はこのタスクの中で閉じる。
2.  **実地の確かめは PR-4 自身の `/runpr` で行う（人に問うて決めた）:** 設計書 7.5 は、実際の PR で `/runpr` を 1 回走らせることと、staff と OpenCode の組でも走らせることを求める。PR-4 の PR の `/runpr` を、`/staff` と OpenCode のワーカーで 1 回走らせ、この 2 つを 1 回で満たす。マージの質問で PR レビューの依頼（CodeRabbit か Sourcery AI）を 1 回選び、依頼の後の待機も通す。観測と記録は 7.3 のとおりである。
    -   理由: `wait` の間に Herdr がワーカーを `working` と示し続けなければ、PR-4 をマージしてはいけない（設計書 7.5）。そのため、確かめはマージの前に必要である。PR-4 自身の `/runpr` は、新しい `runpr.md` と入れ直したツールで走るので、確かめ用の PR を別に作る必要がない。Claude Code の Bash の時間の上限に関する AC（要件書 AC-17・AC-29）は、`TestWaitCallLimitMidRead`・`TestWaitLimitConstants` と、手順書の文の読み合わせで確かめる。実地の確かめで新しく分かるのは Herdr の表示で、それは OpenCode の組で観測する（設計書 6.4）。
    -   採らなかった案: 確かめ用の PR を別に作る案。PR を作る手間と、閉じる後始末が増える。
    -   ADR: なし。確かめのやり方はこのタスクの中で閉じる。
3.  **トークンの検査を PR-1 に入れる（人に問わずに決めた）:** 設計書 8 章は、`wait` の呼び出しの形、出力、トークンの検査を 1 つの PR で `main` に入れることを求める。`DecodeWaitState` は PR-1 で入るが、`cmd/fixprguard` から呼ばれるのは PR-3 からである（1.2）。
    -   理由: 設計書 8 章の求めの目的は、利用者が入れ直すツールに、呼び出しの形と出力とトークンの検査がそろって入ることである。PR-1 と PR-2 の部品は利用者に届かないので、この目的を損なわない。トークンの形は、PR-3 のマージまでは変えてよい。
    -   ADR: なし。
4.  **型の作り方は、既存のガードに足して守る（人に問わずに決めた）:** 新しい型をリーフパッケージに移さず、`construction_test.go` の表に足す。守り方は型ごとに、ステップ 1-2〜1-5 のとおりにする。
    -   理由: 作れる関数とフィールドを読み書きできる関数の両方を限る守り方は、`internal/fixprguard` の他の型（`BaseHead`・`RelayToken`・`Reviewers` など）とそろえる。これらの型は作った後に書き換える関数を持たないが、フィールドも限っている。フィールドを限ると、同じ名前のフィールドを持つ別の構造体を宣言できなくなり、同じ形の構造体からの変換で `New*`・`Parse*` を迂回することも防げる。そこで、フィールドを持つ新しい構造体（`RequestID`・`KnownThreads`・`ApprovedURLs`・`WaitItemValues`・`WaitBinding`・`WaitState`）はどれもフィールドを限る。`WaitState` を変える `JudgeWaitRound` は、`ReviewProfile` などの同じパッケージの型を使うので、リーフパッケージに分けにくい。
    -   ADR: なし。

---

## 2. 実装ステップ

各ステップの完了の条件は、そのステップのテストを含めて `make test` と `make lint` が通ることである。そのため、ステップが足すテストは、そのステップかそれより前のステップが足す名前と振る舞いだけを使う。ステップごとに書くのは、それに加える条件だけである。テストを足すステップでは、確かめる対象を壊してテストが失敗することを確かめ、そのことをコミットのメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。

### フェーズ 1: `internal/fixprguard` の部品

#### ステップ 1-1: `gh` の失敗の印と `IsGHCallFailure`

-   **変更するファイル:** `internal/fixprguard/github.go`、`internal/fixprguard/github_test.go`
-   [x] `ghFailure` と、`resolveRepository` の `ghci.UnreadableCall` の経路が作るエラーに、非公開の番兵の印を付ける。出力の大きさの上限（`cmdrunner.ErrOutputTooLarge`）による失敗には付けない（設計書 3.4）。印を付けたエラーは、`errors.Is(err, ErrResponseRejected)` も `Error()` の文も今と同じにする。`fmt.Errorf` で番兵を `%w` に足す形や `errors.Join` は、`Error()` の文を変えるので使わない。
-   [x] 公開の関数 `IsGHCallFailure` を足す（設計書 3.8 の宣言）。
-   [x] テスト `TestIsGHCallFailure` を足す。`ghFailure` を直接呼ばず、実際の経路（`gh` の呼び出しの失敗と時間の上限、リポジトリの解決の呼び出しの失敗、`ListWithin` の期限）を fake で通したエラーで `true` になること、出力の大きさの上限、応答の拒否、`cross-repository`、`thread-cap` で `false` になることを確かめる。`true` の各場合で、`StopKind` の値と `Error()` の文が印を付ける前と同じであることも確かめる（設計書 7.1）。
-   **完了の条件:** 既存の `TestStopKinds`（`cmd/fixprguard/main_test.go:1186`）と `TestStopOutputDetails`（`:1485`）が、期待を変えずに通る。

#### ステップ 1-2: 列挙の型と、呼び出し側の値の解析

-   **変更するファイル:** `internal/fixprguard/wait.go`（新規）、`internal/fixprguard/wait_test.go`（新規）、`internal/fixprguard/construction_test.go`
-   [x] 列挙の型 `WaitTarget`・`WaitReturn`・`WaitLimit`・`WaitLimitItem` を足す。`MarshalText` と、利用ガイドとテストが値の一覧を得る関数（`WaitReturns()` など）を持たせる（設計書 3.8）。`WaitNext` は、それを使う `WaitDecision` と一緒にステップ 1-5 で足す。
-   [x] PR-1 で足す公開の名前は、PR-1 のテストが呼ぶものに限る。`make deadcode`（`runplan.md` が実行する）は、テストからも届かない公開の関数を報告するためである。
-   [x] `RequestID` と `ParseRequestID` を足す（設計書 3.1 の `--posted-request`）。
-   [x] `KnownThreads`・`ApprovedURLs` と、`ParseKnownThreads`・`ParseApprovedURLs`・`ParseWaitingRows`、`WaitLists` を足す（設計書 3.1 の一覧のフラグ）。
-   [x] `construction_test.go` の `restrictedConstructors` に、`RequestID`・`KnownThreads`・`ApprovedURLs` の行を足し、作れる関数を `Parse*` に限る。`KnownThreads` と `ApprovedURLs` は、ゼロ値が空の一覧で意味が正しいので、`zeroLiteralAllowed` にも足す。`--posted-request` を渡さなかったことは、`NewWaitBinding` の `posted` が `nil` であることで表す（設計書 3.8）。そのため `RequestID` のゼロ値に意味はなく、`RequestID` は `usable()` を持ってゼロ値を拒む。3 つの型のフィールドは `restrictedFields` にも足し（`restrictedFieldOwners` にも型を足す）、読み書きできる関数を `Parse*` とその型のメソッドに限る（1.4 の決定 4）。ガードの自己テストの行（`reviewers_*` と同じ形）を、型ごとに 1 つ以上足す。
-   [x] テストを足す。
    -   `TestWaitEnums`: 各列挙の値の一覧の関数が返すすべての値の名前と、ゼロ値の扱い（`WaitTarget` のゼロ値は名前を持たない、`WaitReturn` のゼロ値は `stop-result`）。
    -   `TestParseRequestID`: 受け付ける形と、先頭の `0`・符号・`int64` の範囲の外を拒否すること。境の値（`int64` の最大と、その次）を含める。
    -   `TestParseWaitLists`: 空の文字列が空の一覧になること、空の要素・重複・形の違い・数の上限を拒否すること、`--waiting-rows` の `--review` にないプロファイルを拒否すること（設計書 7.1 の「一覧の解析」）。数の上限は、上限ちょうどを受け付け、1 つ多いと拒否することを確かめる。

#### ステップ 1-3: 束ねた値

-   **変更するファイル:** `internal/fixprguard/wait.go`、`internal/fixprguard/wait_test.go`、`internal/fixprguard/construction_test.go`
-   [x] `WaitItemValues`・`NewWaitItemValues`、`WaitBinding`・`NewWaitBinding`・`WaitBinding.Target` を足す。束ねた値の要約は、設計書 3.6 の「束ねた値の符号化」で求める。
-   [x] `construction_test.go` の `restrictedConstructors` に、`WaitItemValues`・`WaitBinding` の行を足し、作れる関数を `New*` に限る。どちらも `usable()` を持つ。設計書 3.8 の `NewWaitBinding` は誤りを返さないので、ゼロ値の `WaitItemValues` を渡されたときは、使えない値（`usable()` が偽）を返す。使えない束ねた値を渡された `NewWaitState` と `DecodeWaitState` の扱いは、それらを足すステップ 1-4 で決める。2 つの型のフィールドは `restrictedFields` にも足し（`restrictedFieldOwners` にも型を足す）、読み書きできる関数を `New*` とその型のメソッドに限る（1.4 の決定 4）。ガードの自己テストの行も足す。
-   [x] テスト `TestWaitZeroInputs` を足す。ゼロ値の `WaitItemValues` を渡した `NewWaitBinding` が、使えない値を返すことを確かめる。`NewWaitState` と `DecodeWaitState` の確かめは、それらを足すステップ 1-4 でこのテストに足す。
-   [x] テスト `TestWaitBindingDigest` を足す。値の境だけが違う 2 つの束ねた値の要約が違うことを、設計書 7.1 の「束ねた値の符号化」の組（フラグの間で境が動いたもの、同じフラグの中で境が動いたもの、`--posted-request` のあるなし）で確かめる。

#### ステップ 1-4: 待機の状態とトークン

-   **変更するファイル:** `internal/fixprguard/wait.go`、`internal/fixprguard/wait_test.go`、`internal/fixprguard/construction_test.go`、`docs/dev/conventions/package_reference.md`
-   [x] `WaitState` と、`NewWaitState`・`DecodeWaitState`・`AddElapsed`・`ListDue`・`Token` を足す（設計書 3.6・3.8）。待機の状態が持つものは設計書 3.6 の表のとおりで、呼び出しをまたがないもの（前に `list` を読んでからの経過、すぐに読み直した回数）はトークンに入れない。
-   [x] `DecodeWaitState` は、設計書 3.6 の「続きの呼び出しの検査」のすべてを行い、失敗を `ErrInvalidInput` にする。検査の規則ごとに非公開の番兵を持たせ、`ErrInvalidInput` と一緒に包む。テストは `errors.Is` で規則を見分ける。エラーの文は規則の名前を示し、トークンの値を含めない。
-   [x] トークンを復号する前に、トークンの全体が設計書 3.6 の文字（ASCII の英数字と `-`・`_`・`.`）だけから成ることを確かめる。base64url は `base64.RawURLEncoding.Strict()` で復号する。`Strict()` でも改行は読み飛ばされるので、先の文字の確かめで拒む。中身は `internal/strictjson` で読む。
-   [x] `construction_test.go` の `restrictedConstructors` に `WaitState` の行を足し、作れる関数を `NewWaitState` と `DecodeWaitState` に限る。`WaitState` のフィールドは `restrictedFields` にも足し（`restrictedFieldOwners` にも `WaitState` を足す）、読み書きできる関数を `NewWaitState`・`DecodeWaitState` と `WaitState` のメソッドに限る。`JudgeWaitRound` とその補助の関数は、ステップ 1-5 で足す。`restrictedFields` はフィールドの名前でパッケージ全体を見るので、`WaitState` のフィールドには、ほかの構造体（ステップ 1-5 の `WaitRound`・`WaitDecision` を含む）と重ならない名前を付ける。`WaitState` も `usable()` を持ち、ゼロ値を渡された `Token`・`AddElapsed`・`ListDue` は使えない値として扱う。設計書 3.8 の `NewWaitState` は誤りを返さないので、使えない束ねた値を渡されたときは、使えない `WaitState` を返す。使えない `WaitState` は、このステップとステップ 1-5 のとおり誤りか `stop-result` になる。`DecodeWaitState` は使えない束ねた値に、そのための非公開の番兵を `ErrInvalidInput` と一緒に包んで返す。ガードの自己テストの行（フィールドの書き込みを含む）も足す。
-   [x] `docs/dev/conventions/package_reference.md` の `internal/fixprguard` の行に、PR-1 で足す公開の名前のうち主な型と関数と、設計書への参照を足す（規約の「What a row holds」）。
-   [x] テストを足す。
    -   `TestWaitStateToken`: 作ったトークンを戻すと同じ状態になること。トークンが ASCII の英数字と `-`・`_`・`.` だけから成ること。最も大きくなる状態（すべての続いた経過が走っていて、すべてのプロファイルが `--waiting-rows` にあり、投稿した依頼の状態があるもの）のトークンが 4096 バイト以下であること。ゼロ値の `WaitState` の `Token` が誤りを返すこと。
    -   `TestDecodeWaitStateRejects`: 設計書 3.6 の各検査に 1 つずつ当たるように壊したトークンが、その規則の番兵で拒否されること。中身を変える行は、要約（`check`）を計算し直して、要約の検査を通るようにする。要約の検査そのものは、1 文字を変えたトークンで確かめる。未来の始まりの時刻、累計の経過と時刻の差の許容（ちょうど 1 秒の差を受け付け、それを 1 ミリ秒超えると拒否する）、始まりの時刻と今の時刻が等しい場合、4096 バイトと 4097 バイトのトークン、改行を含むトークン、使わない末尾のビットが 0 でないトークン（中身の部分と要約の部分のそれぞれ）を含める。束ねた値の各要素の違い（項目の値は、1 つ変えたもの、足したもの、同じフラグの中で順を入れ替えたもの）も拒否すること（設計書 7.1 の「トークン」）。
    -   `TestWaitZeroInputs`（ステップ 1-3 で足したテストに足す）: 使えない束ねた値を渡した `NewWaitState` が、使えない値を返すこと（`NewWaitState` の値の `Token` が誤りを返すこと）、使えない束ねた値を渡した `DecodeWaitState` が上の番兵で拒否すること。
    -   `TestWaitStateListDue`: 呼び出しの最初のラウンドと、前に `list` を読んでから 2 分の後の最初のラウンドでだけ `true` になること。2 分ちょうどと、それより短い経過を含める。

### PR-1 作成ポイント: wait state, token, and list parsing

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4

**推奨タイトル**: `feat(0161): fixprguard の待機の状態・トークン・一覧の解析を足す`

**レビュー観点**: `gh` の失敗の印が既存のサブコマンドの `StopKind` と標準エラーの文を変えないこと / トークンの検査が設計書 3.6 のすべての規則を、修復せずに拒否すること / 新しい型の作り方のガードと `usable()` がそろっていること

**実装モデル要件**: high

**判定理由**: ステップ 1-4 のトークンと呼び出し側の値の検査は、設計書 5.2 で判定と同じく「このタスクで足す守り」に入る部品（mkplan の panel mode の security-gate）で、軽いモデルは base64 の改行や末尾のビットの読み飛ばしなど、書き換えたトークンを受け付ける抜けを残しやすい

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1436
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

#### ステップ 1-5: ラウンドの判定（`JudgeWaitRound`）

-   **変更するファイル:** `internal/fixprguard/wait.go`、`internal/fixprguard/wait_test.go`、`internal/fixprguard/construction_test.go`、`docs/dev/conventions/package_reference.md`
-   [x] `WaitNext`・`WaitRound`・`WaitDecision`・`JudgeWaitRound` を足す（設計書 3.3・3.6・3.8）。
-   [x] 待つ対象ごとに返しうる戻る理由の一覧を返す関数 `WaitTarget.Returns` と、待つ対象ごとに `wait-limit` で返しうる上限の一覧を返す関数 `WaitTarget.Limits` を足す（設計書 3.3 の表の「返す待つ対象」と 3.6 の「上限」）。設計書 3.8 にない公開の名前で、下のテストとステップ 4-3 のガードのテストが使う。この 2 つの関数の返す値は、定数を同じ文字の並びと比べるテストにせず、下のテストで `JudgeWaitRound` の振る舞いと結び付ける。判定の順序（0 と 1〜5）、続いた経過の更新（設計書 3.6 の「数え方」）、投稿した依頼の状態の更新、読み直しを選んだラウンドの後の待機全体の上限（設計書 3.6 の「上限」の順）は、`JudgeWaitRound` が行う。`call-limit` は `cmd/fixprguard` が決めるので、この関数は返さない。
-   [x] 判定の表にない結果、ゼロ値の `WaitTarget`、使えない `WaitState` には `stop-result` を返す（設計書 3.3 の「判定の表にない結果」）。
-   [x] `construction_test.go` の `restrictedFields` の `WaitState` の行に、`JudgeWaitRound` とその補助の関数を読み書きできる関数として足す。
-   [x] `package_reference.md` の `internal/fixprguard` の行に、PR-2 で足す公開の名前のうち主な型と関数（`JudgeWaitRound` と `WaitDecision`）を足す。規約（「What a row holds」）が主な名前に限るので、ほかの名前は足さない。
-   [x] テストを足す。表の行は実装のときに決める。
    -   `TestJudgeWaitRoundReturns`: `call-limit` 以外の戻る理由ごとに、それだけが成り立つ入力で、その理由を返すこと（要件書 AC-06〜AC-13）。どの行の戻る理由も、その待つ対象の `WaitTarget.Returns` にあり、`WaitTarget.Returns` のどの理由（`call-limit` を除く）も、いずれかの行で返ること。確かめ済みの URL が、`byUser` も `byBot` も偽のメンションを抑えないことを含める。判定の表にない値、ゼロ値の `WaitTarget` で `stop-result` を返すことも含める。
    -   `TestJudgeWaitRoundOrder`: 設計書 7.1 の「判定」のうち、要件書 AC-12 の 1〜5 の順に関わる組（`mentions` と `review-state` の止まる結果の組、`ci-checks` の読み直しと `list` の戻る理由の組、`headMatch` が 1〜3 の何も言わないときだけ当たること、`stop-result`・`head-changed`・`new-thread` の優先）。`reviews` で、待機の始まりに `waiting` でなかった行の `limit` では戻らないこと。
    -   `TestJudgeWaitRoundPostedRequest`: 設計書 7.1 の「判定」の `chosen-review` の 3 つの項目（ID を渡したときに要件書 AC-09 の終わりの条件を当てないこと、引き継いだ置き換わりが `finished` と新しいメンションより先になること、投稿した依頼の状態が変わるラウンドと変わらないラウンド）。
    -   `TestJudgeWaitRoundLimits`: 設計書 7.1 の「上限」の各項目。上限の手前で戻らず、上限ちょうどで戻ること。`wait-limit` の行の上限は、その待つ対象の `WaitTarget.Limits` にあり、`WaitTarget.Limits` のどの上限も、いずれかの行で返ること。上限で戻るのは、そのラウンドがどの戻る条件も満たさないときだけであること。すぐに読み直す（`review-state-head`）ラウンドが続いて上限を越えたときも、上限で戻ること。
-   [x] 次の壊し方で、括弧の中のテストが失敗することを確かめる。判定の順を入れ替える（`TestJudgeWaitRoundOrder`）。続いた経過を足さない（`TestJudgeWaitRoundLimits`）。投稿した依頼の状態を `call-failed` のラウンドで更新する（`TestJudgeWaitRoundPostedRequest`）。

### PR-2 作成ポイント: JudgeWaitRound

**対象ステップ**: 1-5

**推奨タイトル**: `feat(0161): fixprguard の待機のラウンドの判定を足す`

**レビュー観点**: 判定の順序 0〜5 が設計書 3.3 のとおりであること / 続いた経過と投稿した依頼の状態の更新が設計書 3.6 のとおりであること / 判定の表にない結果とゼロ値が `stop-result` になること

**実装モデル要件**: high

**判定理由**: ステップ 1-5 はメンションの確認と止まる条件を決める守りの状態機械（mkplan の panel mode の security-gate）で、軽いモデルは判定の順序や状態の遷移を取り違え、外部の人のメンションを確かめずに進む誤りを残しやすい

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1442
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: `cmd/fixprguard` の `wait`

#### ステップ 2-1: `readPRState` の切り出し

-   **変更するファイル:** `cmd/fixprguard/pr_state.go`
-   [x] `readPRState` が、`list` のエラーを止まる出力に変える前のエラーそのものも返すようにする（設計書 2.2・3.2）。`pr-state` は、今と同じ止まる出力と終了コードにする。
-   **完了の条件:** `cmd/fixprguard/pr_state_test.go` の既存のテストが、期待を変えずに通る（要件書 AC-32）。

#### ステップ 2-2: `env` の時計と 1 回の呼び出しの上限

-   **変更するファイル:** `cmd/fixprguard/main.go`、`cmd/fixprguard/test_helpers.go`、`cmd/fixprguard/test_helpers_wait.go`（新規、`//go:build test`）
-   [x] `env` に、1 回の呼び出しの上限（7 分 30 秒）と、時計（今の時刻と、期限までで打ち切る待ち合わせ）の欄を足す（設計書 3.5）。`osEnv` は定数と本物の時計を入れる。環境変数からは読まない。
-   [x] 読み取りの文脈の期限は、時計の今の時刻から求めた残りの時間で決める。偽の時計のテストでは、ラウンドの始まりに偽の時刻の残りを数秒以上残し、読み取りが実際の時間で切れないようにする。残りがそれより短い文脈を作ったときは、偽の時計がテストを失敗させる。偽の時刻が読み取りの途中で期限を越えたときは、設計書 3.5 のとおり、そのラウンドを判定し、戻る理由があればそれで、なければ `call-limit` で戻る、をテストの期待とする。読み取りが実際に期限で切れる場面は、ステップ 2-4 の `TestWaitCallLimitMidRead` で確かめる。
-   [x] `newTestRun` は、本物の時計と定数の上限を入れる（既存のテストの振る舞いを変えない）。
-   [x] `test_helpers_wait.go` に、次の 2 つを足す（設計書 7.2 の「時間を待たない」）。どちらも並行の呼び出しに安全にする（`mentions` は 3 つの入口を並行して読む）。
    -   偽の時計: 待ち合わせは、渡された時間（期限を過ぎるときは期限まで）だけ偽の時刻を進めてすぐに戻り、受け取った時間を記録する。1 つのテストで続けて呼ぶ `wait` の呼び出し（始まりと続き）には、同じ偽の時計を渡す。時刻を戻さない。
    -   `gh` の応答器: 呼び出しをコマンド行（GraphQL の `query=` の値を除く。`ci-checks` の GraphQL、`list` の head・リポジトリ・GraphQL、`mentions` の 3 つの入口、`review-state` の読み取り、base の読み取り）で見分け、コマンド行ごとに用意した結果を順に返す（最後の結果は、その後の呼び出しにも返す）。同じコマンド行の呼び出しは、項目をまたぐもの（リポジトリの読み取り、`mentions` と `review-state` が読む会話のコメントなど）も、`review-state` の行ごとの GraphQL も、1 つの結果の列から呼び出しの順に受け取る。そのため、項目をまたぐ呼び出しが同じ結果を受け取るのは、その列に最後の結果だけが残り、それが繰り返されるときである。呼び出しごとに偽の時計を進め、コマンド行と偽の時刻を記録する。どのコマンド行にも当たらない呼び出しは、テストの失敗にする。ラウンドの数が多いテストで、呼び出しの順をすべて書かずに済むようにするためである。既存の `cmdrunnertestutil.NewConcurrentFake`（`mocks.go:96`）は経路ごとに 1 回だけ答えるので、ラウンドごとに同じ呼び出しを繰り返す `wait` には使えない。

#### ステップ 2-3: `wait` の引数の検査と要求の組み立て

-   **変更するファイル:** `cmd/fixprguard/main.go`、`cmd/fixprguard/wait.go`（新規）、`cmd/fixprguard/wait_test.go`（新規）、`cmd/fixprguard/main_test.go`、`docs/dev/guides/fixprguard_guide.md`
-   [x] `wait` の `spec` と、フラグ `for`・`start`・`resume`・`known-threads`・`waiting-rows`・`approved-urls`・`posted-request` を足す。`--start` は `boolFlags` に足す（設計書 2.2）。
-   [x] 形の検査を足す。設計書 3.1 の表の、待つ対象ごとの必須のフラグと任意のフラグ、`--start` と `--resume` のどちらか一方、`--for chosen-review` の `--review` がちょうど 1 回、を値を見ずに確かめる。文書のプレースホルダーのまま確かめられるようにする（設計書 3.1 の「GitHub を呼ぶ前にすべて検査する」）。
-   [x] 値の検査と要求の組み立て（`waitRequest`）を足す。項目の値は `buildPRStateRequest` を待つ対象の項目の組で呼んで検査し、`list` を読む要求と読まない要求を作る。一覧・`--posted-request`・トークンは、フェーズ 1 の関数で検査する。トークンの検査に使う今の時刻は `env` の時計から得る。
-   [x] 使い方の誤りの診断は、どの規則に当たったかを必ず示し、値を含めない（設計書 3.1 の「診断には必ず詳細を付ける」）。
-   [x] `TestGhTargetEnvRejected` の行に `wait` を足す。
-   [x] 利用ガイドの 5 章に、`TestGuideDescribesReviewerList` が求める `wait` の見出し（`` ### `wait ...` `` の形で、`--reviewer LOGIN ...` を含む）だけを足す。節の中身はステップ 3-1 で書く。
-   [x] テストを足す。
    -   `TestWaitUsageErrors`: 設計書 3.1 の「使い方の誤り」の各項目が、`gh` を一度も呼ばずに終了コード `2` になり、標準出力が空で、診断が当たった規則を示すこと（詳細のない `usage` だけの 1 行でないこと）。

#### ステップ 2-4: ラウンドの繰り返し・出力・終了コード

-   **変更するファイル:** `cmd/fixprguard/wait.go`、`cmd/fixprguard/wait_test.go`
-   [x] ラウンドを繰り返す流れを足す（設計書 3.2・3.5）。期限は、検査を終えた時点から 1 回の呼び出しの上限だけ後とし、読み取りは期限までの文脈の下で行う。各ラウンドは `readPRState` の結果を `WaitRound` に詰め替え、`AddElapsed` の後に `JudgeWaitRound` を呼ぶ。`--for ci` のラウンドでは、`ListDue` の前にも、そのラウンドの始まりまでの経過を `AddElapsed` で足す（足さないと、`list` を読むのが毎回 1 ラウンド遅れる）。`list` のエラーは `IsGHCallFailure` で読み直す対象かを見分ける。
-   [x] 出力（`waitOutput`・`waitLast`）と終了コードを足す（設計書 3.7・4.1）。戻るときは、トークンを作る前に、最後の判定から戻るまでの経過を足す。`list` の読み直す対象でない止まる結果では、最上位の `stop`、標準エラーの 1 行（`fixprguard: wait: list: <止まった種類>`）、終了コード `1` にする。項目の読み取りが `ErrInvalidInput` を返したときは、読んだ結果を捨てて終了コード `2` にする（設計書 4.1）。出力かトークンを書けないときは `{"protocol":12,"stop":"failed"}` で終了コード `1` にする。
-   [x] テストを足す（設計書 7.2・7.3）。`gh` の fake は、ラウンドが 1 つか 2 つのテストでは `stepRunner` を、ラウンドが多いテストではステップ 2-2 の応答器を使う。
    -   `TestWaitInterval`: 偽の時計の待ち合わせが受け取る時間がどれもちょうど 30 秒であること。`review-state-head` の後は続けて 3 回まで待ち合わせがなく、4 回目からは、すぐに読み直す判定が続くかぎり、読み直しのたびに 30 秒の待ち合わせがあること。すぐに読み直す以外の判定で、続けた回数が 0 に戻ること（設計書 3.2）。
    -   `TestWaitListDue`: `--for ci` の `list` が、呼び出しの最初のラウンドと、前の `list` から 2 分の後の最初のラウンドでだけ読まれること（応答器の記録で確かめる）。
    -   `TestWaitWholeLimit`: 戻ったときの累計の経過が、上限以上で、上限と 30 秒と 1 つのラウンドの所要時間の和以下であること。複数の呼び出しにまたがるとき（トークンを渡す）、待ち合わせの途中で期限が来る呼び出しを数回続けたとき、`list` が毎回失敗し `ci-checks` が `pending` のままのとき（`limitItem` が `list`）も確かめる。
    -   `TestWaitCallLimit`: 上限を短い値にし、待ち合わせの途中で期限が来ると `call-limit` で戻ること。`last` に最後のラウンドの結果があること。
    -   `TestWaitCallLimitMidRead`: 本物の時計と短い上限と `cmdrunnertestutil.Deadline` で、読みかけの項目が時間の上限の結果になって `call-limit` で戻ること。止める呼び出しは、順に読む呼び出し（`--for ci` の `list` か `ci-checks`、`--for reviews` の base の読み取りか `review-state`）にし、並行して読む `mentions` の入口にはしない。切れた項目が `call-failed`、`base-call-failed`、読み直す対象の `list` の失敗として見えることを確かめる（要件書 AC-18）。呼び出しが上限と小さな余裕の和より前に戻ることも確かめる。
    -   `TestWaitLimitConstants`: 1 回の呼び出しの上限の定数と `waitDelay` の和が 8 分より短いこと。
    -   `TestWaitMatchesPRState`: 同じ fake の応答で、3 つの待つ対象の `last.items` と `last.headMatch` が、同じ項目の `pr-state` の `items` と `headMatch` とバイトで等しいこと（`standalone`・`sameJSON` を使う）。待つ対象ごとに、設計書 3.2 の表の項目だけを読むこと。出力が `protocol` を持つ 1 行の JSON であること。終了コード `0` の `last.items.list` の止まる結果が、`pr-state` の `list` の止まる結果とバイトで等しいこと（設計書 3.7）。
    -   `TestWaitNewThread`: `--for ci` で、既知でないスレッドが現れると `new-thread` で戻ること。既知のスレッドだけなら戻らないこと。既知のスレッドが空の一覧のときも確かめる。
    -   `TestWaitExitCodes`: `list` の止まる結果で終了コード `1` と、標準エラーのちょうど 1 行（`fixprguard: wait: list: <止まった種類>`）になること。上限で戻り、最後の `list` が読み直す対象の失敗のときは終了コード `0` で、`last.items.list` が止まる結果の形を持つこと。項目の読み取りが `ErrInvalidInput` を返したときの終了コード `2`。出力を書けないときの `failed`。
    -   `TestWaitOutputHasNoBody`: `TestPRStateOutputHasNoBody` と同じ目印（本文、CheckRun の `title`・`details_url`、`gh` の標準エラー）を入れた fake の応答で、どの戻る理由でも、標準出力・標準エラー・トークンの中身に目印が現れないこと。トークンの中身は、設計書 3.6 の形に従い、テストが base64url の部分を復号して読む。
    -   `TestWaitNoWrites`: `git` と `gitList` の fake を手順なし（`TestGhTargetEnvRejected` と同じ形）にして、`git` を一度も呼ばないこと。応答器の記録で、`gh` の呼び出しがどれも読み取りの形であること。呼び出しの前と後で、作業ディレクトリとホームディレクトリのファイルの一覧と中身が同じであること。
    -   `TestWaitResumeBinding`: 始まりの呼び出しが出力したトークンを渡す続きの呼び出しで、待つ対象・PR の番号・`--posted-request`・項目の値のフラグ（`--head`・`--reviewer`・`--observed-bot`・`--request`・`--review`・`--review-request`）のそれぞれを、値を変える・足す・境を動かす形で変えると、終了コード `2` になり、診断が束ねた値の規則を示すこと。足す形は、形の検査と値の検査の両方を通るものに限る（たとえば `--review` は対応する `--review-request` と一緒に足す）。足せないフラグ（`--head`、`chosen-review` の `--review` など）は足す形の行を持たない。待つ対象の違いは、`--review` を 1 つ渡した `reviews` の待機のトークンを `chosen-review` の続きに渡す形で確かめる。この行が当たる規則は、設計書 3.6 の検査の順で実装のときに決め、テストはその規則を確かめる。既知のスレッドの ID と確かめ済みの URL を変えても拒否しないこと（設計書 7.2 の「使い方の誤り」）。

### フェーズ 3: 利用ガイドと値の表のテスト

#### ステップ 3-1: 利用ガイド

-   **変更するファイル:** `docs/dev/guides/fixprguard_guide.md`
-   [x] 5 章の `wait` の節（ステップ 2-3 で見出しを足したもの）の中身を書く。要件書 AC-33 の項目（待つ対象、フラグ、読む項目と間隔、戻る理由の種類、1 回の呼び出しの上限と待機全体の上限、待機の始まりと続き、呼び出し側が渡す値の形、出力のメンバー、終了コード、副作用）を書く。`resume` の中身は書かない（設計書 3.7 の「公開する値」）。戻る理由・上限・上限の項目の値は、それぞれ表にする（ステップ 3-2 のテストが読む）。
-   [x] 1 章の役割分担の表と、7.2.4 の基準値を持たないサブコマンドの一覧に、`wait` を足す。
-   [x] 4 章の共通の約束の表を直す。新しいフラグの行を足す。既存の `--reviewer`・`--observed-bot`・`--request`・`--review`・`--review-request`・`--head` の行に `wait` を足す。`--reviewer` の行の「ほかのサブコマンドには渡せない」と、「フラグの位置」の行の値を取らないフラグの一覧（今は `--check` だけ）に `--start` を足す。`[PR]` を省略できないサブコマンドと、複数回渡せるフラグの説明にも `wait` を足す。
-   [x] 4 章の終了コード `2` の説明に、古いツールの手がかり (e) を足す（設計書 4.2）。

#### ステップ 3-2: 利用ガイドの値の表と、文書の呼び出しの確かめ

-   **変更するファイル:** `cmd/fixprguard/docs_test.go`
-   [x] `TestGuideListsWaitValues` を足す。5 章の `wait` の節の値の表が、戻る理由・上限・上限の項目の値の一覧の関数と一致することと、4 章の `wait` のフラグの行が `wait` を名指しすることを確かめる（`TestGuideListsPRStateValues` と同じ形）。
-   [x] 文書の `wait` の呼び出しを確かめる関数を足し、`checkDocumentedReviewer` の最初で、`pr-state` と同じく `wait` をこの関数に任せて戻る。呼び出しをステップ 2-3 の形の検査に通し、各フラグがプレースホルダーであることを確かめる（設計書 7.4）。新しいプレースホルダーは、設計書 6.1 のとおり引用符を含む形（`"<waiting-rows>"`・`"<known-threads>"`・`"<approved-urls>"`）で比べ、`<resume>` は設計書 6.1 のとおり引用符なしで比べる。
-   [x] この関数のテストを、`TestCheckDocumentedReviewer` に行を足すか、同じ形の新しいテストで書く。正しい呼び出しと、プレースホルダーでない値・形の誤りの行を含める。

### PR-3 作成ポイント: wait subcommand and guide

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 3-1 / 3-2

**推奨タイトル**: `feat(0161): fixprguard に wait サブコマンドを足す`

**レビュー観点**: 期限と偽の時計の扱いで 1 回の呼び出しが 8 分を越えないこと / `pr-state` の出力と終了コードが変わらないこと / 出力・標準エラー・トークンに本文が現れないこと / 利用ガイドの値の表と 4 章のフラグの行

**実装モデル要件**: high

**判定理由**: ステップ 2-4 は本文を出さない出力の境と、入れ直した後は変えられない呼び出しの形を決める守りの部品（mkplan の panel mode の security-gate）で、期限の下の並行の読み取りも扱うため、軽いモデルは本文や gh の標準エラーを出力やトークンに漏らす誤りや、9 分の時間の上限を越える呼び出しを残しやすい

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1445
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 4: 手順書の切り替え

PR-3 のマージの後、利用者が `main` から `make install-fixprguard` を実行してから始める。

#### ステップ 4-1: `runpr.md` の切り替え

-   **変更するファイル:** `.claude/commands/runpr.md`
-   [x] 3 つの待機の場面を、設計書 6.1 の呼び出しに切り替える。間隔を置いて読み直す指示、`sleep` やタイマーで待つ指示、`TaskStop` で待ちを止める指示は書かない（要件書 AC-27）。
-   [x] 場面 B の CI_RESUME（CI の待機が `new-thread` で戻ったときに持つ `resume` と `--head`。設計書 6.2）の扱いと、保持した `ci-checks` の結果を最初の結果にする今の規則を、設計書 6.1 のとおりに書く。
-   [x] 「Reading `pr-state`」の後に「Reading `wait`」を足す。出力の形の検査（設計書 4.3）、9 分の時間の上限（設計書 6.3）、古いツールの案内（設計書 4.2）、3 つの場面の表（設計書 6.2）、`mention` で戻った後に続けるときの判定（設計書 3.3）、`call-limit` の `last` と終了コード `0` の `last.items.list` を止まる理由として読まないこと（設計書 3.5・3.7）を書く。
-   [x] 新しいプレースホルダー 4 つを、冒頭の展開の規則の近くに定める（設計書 6.1 の表）。`<approved-urls>` の文字の確かめと、それに当たらないときに止まることも書く。
-   [x] 設計書 6.2 の「ほかの変える箇所」の 4 つ（冒頭の説明と繰り返すフラグの規則と `autoReview` を無視する対象、未解決のスレッドの取得、マージゲートの条件の前置き、承認の一覧）を直す。

#### ステップ 4-2: ほかの手順書と規約

-   **変更するファイル:** `.claude/commands/_context.md`、`.claude/commands/_lib/harness.md`、`.claude/commands/_lib/pr-review-escalation.md`
-   [x] `_context.md` の「Guard tool」の行に、`runpr.md` が `wait` で待つことを足す（要件書 AC-33）。
-   [x] `_lib/harness.md` の OpenCode の規則 4 の「A time limit on one `fixprguard pr-state` call」を、`pr-state` と `wait` の呼び出しに広げる。中身は変えない（設計書 6.3）。
-   [x] `_lib/pr-review-escalation.md` の守りの部品の一覧（`:62-69`・`:94-96`）に `wait` を足す。

#### ステップ 4-3: 呼び出し箇所のガードのテスト

-   **変更するファイル:** `internal/devguard/fixpr_docs_test.go`、`cmd/fixprguard/docs_test.go`
-   [x] `TestFixprguardCallSites` を直す。ステップ 3 とステップ 4 の `pr-state` の場面の一覧から、待機の 3 つの場面を除く。`wait` の呼び出しを、場面ごとに、`--for` の値と始まり（`--start`）と続き（`--resume`）の 2 つの形で固定する。ステップ 4 の `--for chosen-review` の呼び出しが `--posted-request` を持つことも固定する。待機の場面に `pr-state` の読み直しの呼び出しが残っていないことは、`pr-state` の呼び出しの数の確かめで見る（設計書 7.4）。
-   [x] `TestRunprDocContract` に部分テストを足す。「Reading `wait`」の 3 つの場面の表の `returned` の値が、その待つ対象の `WaitTarget.Returns` と一致し、`wait-limit` の行の上限の値が `WaitTarget.Limits` と一致することを確かめる（要件書 AC-28）。表は `internal/doctestutil` の既存の関数（`MarkdownTables` など）で探す。足りなければ `internal/doctestutil` に関数とそのテストを足す。
-   [x] `TestDocumentedInvocationsParse` の `runpr.md` の行の求めるサブコマンドに `wait` を足す。
-   [x] 次の壊し方で、括弧の中のテストが失敗することを確かめる。ステップ 3 とステップ 4 の間で場面の `--for` を入れ替える（`TestFixprguardCallSites`）。ステップ 3 の中で場面 A と場面 B の `--for` を入れ替える（`TestDocumentedInvocationsParse` の `wait` の確かめ）。続きの形を消す（`TestFixprguardCallSites`）。場面 C の `--posted-request` を消す（`TestFixprguardCallSites`）。表から戻る理由か上限を 1 つ消す（`TestRunprDocContract`）。

#### ステップ 4-4: 要件書 AC-26 の差分の確かめ

-   **変更するファイル:** `docs/tasks/0161_runpr_wait/_checks/ac26_diff.sh`（新規）、`docs/tasks/0161_runpr_wait/03_implementation_plan.md`（7.2 の記録）
-   [x] 7.2 の `ac26_diff.sh` を書き、破壊の確かめと、PR 作成の前の実行をして、記録を書く。

### PR-4 作成ポイント: runpr procedure switch to wait

**対象ステップ**: 4-1 / 4-2 / 4-3 / 4-4

**推奨タイトル**: `feat(0161): /runpr の待機を fixprguard wait に切り替える`

**レビュー観点**: 3 つの場面の呼び出しと「Reading `wait`」の表が設計書 6.1・6.2 のとおりであること / `runpr.md` の差分が要件書 AC-26 の一覧に限ること / 呼び出し箇所のガードのテストが場面ごとの形を固定すること / 7.3 の実地の確かめの記録

**実装モデル要件**: high

**判定理由**: ステップ 4-1 は守りの手順の移行（mkplan の panel mode の migration）で、軽いモデルは場面ごとの次の手や CI_RESUME の扱いを取り違え、止まるべき結果で待ち続ける手順を残しやすい

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1448
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   フェーズ 1 は GitHub を呼ばずにテストできる部品で、フェーズ 2 が使う。ステップ 1-5 の `JudgeWaitRound` は、ステップ 1-2〜1-4 の型と待機の状態を使う。
-   フェーズ 2 のステップ 2-3 と 2-4 は、ステップ 2-1 の切り出しとステップ 2-2 の時計を使う。
-   フェーズ 3 は、フェーズ 2 の `spec` と、フェーズ 1 の値の一覧の関数を読む。
-   フェーズ 4 は、利用者が PR-3 のマージの後のツールを入れ直してから始める（1.2）。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 | `gh` の失敗の印、列挙の型、一覧の解析、束ねた値、待機の状態とトークン | high | auto |
| PR-2 | 1-5 | `JudgeWaitRound` | high | auto |
| PR-3 | 2-1 / 2-2 / 2-3 / 2-4 / 3-1 / 3-2 | `cmd/fixprguard` の `wait`、利用ガイドとその値の表のテスト | high | auto |
| PR-4 | 4-1 / 4-2 / 4-3 / 4-4 | `runpr.md` などの手順書の切り替え、呼び出し箇所のガードのテスト、AC-26 の差分の確かめ、実地の確かめ | high | hold |

PR-4 の自動送信を `hold` にするのは、PR-3 のマージの後、PR-4 の `/runplan` の前に、利用者が `main` から `make install-fixprguard` を実行するためである。PR-4 の実装モデル要件は、移行の手順と守りの部品の一覧を変えるステップ 4-1・4-2 による。PR-3 には、リスクの高いステップ 2-4 に続けて、利用ガイドのステップ 3-1・3-2 も入る。1.4 の決定 1 で 4 つの PR に分けたため、利用ガイドのステップも PR-3 に入る。そこで PR-3 全体を `high` にして、レビューの重さでステップ 2-4 のリスクを補う。

### 3.3 マイルストーン

| マイルストーン | 成果物 |
|---|---|
| M1 | `internal/fixprguard` の待機の状態・トークン・一覧の解析（PR-1） |
| M2 | `JudgeWaitRound`（PR-2） |
| M3 | `fixprguard wait` と利用ガイド（PR-3）。利用者が入れ直す |
| M4 | `runpr.md` の待機が `wait` に切り替わり、実地の確かめが通る（PR-4） |

---

## 4. テスト戦略

### 4.1 単体テスト

-   `internal/fixprguard/wait_test.go` と `github_test.go` で、判定・上限・トークン・一覧・`gh` の失敗の印を、GitHub を呼ばずに確かめる（フェーズ 1）。
-   `cmd/fixprguard/wait_test.go` で、偽の時計と `gh` の fake を使い、間隔・`list` の読む回・上限・出力・終了コード・`pr-state` との一致を確かめる（フェーズ 2）。8 分や 60 分を実際には待たない。読みかけの読み取りが期限で切れる 1 つのテストだけは、本物の時計と短い上限を使う。

### 4.2 結合の確かめ

-   単体テストは `gh` を fake にする。実際の GitHub での確かめは、7.3 の実地の確かめで行う。

### 4.3 文書のガードのテスト

-   `TestGuideListsWaitValues`、文書の `wait` の呼び出しの確かめ、`TestDocumentedInvocationsParse`（`cmd/fixprguard/docs_test.go`）。
-   `TestFixprguardCallSites`、`TestRunprDocContract`（`internal/devguard/fixpr_docs_test.go`）。

これらは、信頼境界のコマンドを固定するテストと、文書の値をコードと比べるテストで、`CLAUDE.md` の「Document tests」の規則に当たる。文の内容は PR のレビューで読む。

### 4.4 互換性

-   既存のサブコマンドの出力と終了コードは、既存のテストが通ることで確かめる。既存のテストの期待を変えていないことは、7.2 の `ac30_32_diff.sh` で確かめる（要件書 AC-32）。
-   古いツールが `wait` を拒否したときの診断は、今のツールの `TestUsageDiagnosticDetail` の「unknown_subcommand」の行と同じ形である。`wait` を持つツールの診断が必ず詳細を持つことは、`TestWaitUsageErrors` で確かめる。

---

## 5. リスク管理

| リスク | 影響 | 対策 |
|---|---|---|
| 判定の順序の誤りで、メンションの確認や止まる条件を失う | 外部の人のメンションを確かめずに進むか、止まるべき結果で待ち続ける | 判定を単独の PR（PR-2）にする。ステップ 1-5 のテストを、判定の順を入れ替える壊し方で確かめる |
| トークンの検査の抜け | 書き換えや写し間違いを受け付け、上限や待機の始まりの状態が狂う | ステップ 1-4 の文字の確かめ・`Strict()`・`strictjson` と `TestDecodeWaitStateRejects`、ステップ 2-4 の `TestWaitResumeBinding` |
| `gh` の失敗の印で既存のサブコマンドの診断が変わる | 既存の手順が読む標準エラーの文が変わる | ステップ 1-1 で `Error()` の文を変えない形にし、`TestIsGHCallFailure` で文を比べる |
| 1 回の呼び出しが 9 分の時間の上限を越える | 呼び出しが失敗として扱われ、`/runpr` が止まる | 7 分 30 秒の期限と `TestWaitLimitConstants`・`TestWaitCallLimitMidRead`。7.3 で所要時間を記録する |
| `wait` の間、Herdr がワーカーを `idle` か `done` と示す | staff が待機中の pane に次のコマンドを送りうる（設計書 6.4 の前提が崩れる） | 7.3 の実地の確かめ。崩れたときは PR-4 をマージせず、決定の変更として扱う |
| 利用者がツールを入れ直す前に PR-4 の手順書を使う | 最初の `wait` の呼び出しで止まる | PR-4 の自動送信を `hold` にする。古いツールの案内（ステップ 3-1・4-1） |
| `list` の API の消費 | ほかのセッションと分け合う割り当てを使う | 設計書 1.2 の見積もりのとおり 2 分ごとにする。値は定数で、変えられる（設計書 9 章） |

スケジュールの余裕: PR-4 の実地の確かめで PR レビューの枠を 1 回使う。枠が尽きているときは、枠が戻るまで PR-4 のマージを待つ。

---

## 6. 実装チェックリスト

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4）
- [x] PR-2 マージ済み（対象ステップ: 1-5）
- [x] PR-3 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 3-1 / 3-2）
- [ ] 利用者が `main` から `make install-fixprguard` を実行した
- [ ] PR-4 の 7.3 の実地の確かめが通った
- [ ] PR-4 マージ済み（対象ステップ: 4-1 / 4-2 / 4-3 / 4-4）

---

## 7. 受け入れ基準の検証

### 7.1 検証の表

テストの名前は予定の名前で、実装のときに変えたら、この表を同じコミットで直す。`manual` は PR のレビューで読む。

| AC | 種類 | 検証 |
|---|---|---|
| AC-01 | test | `internal/fixprguard/wait_test.go::TestWaitEnums`、`cmd/fixprguard/wait_test.go::TestWaitUsageErrors`（知らない `--for`、2 つの待つ対象） |
| AC-02 | test | `cmd/fixprguard/wait_test.go::TestWaitMatchesPRState`（待つ対象ごとの読む項目と、`pr-state` と同じ結果） |
| AC-03 | test | `cmd/fixprguard/wait_test.go::TestWaitInterval`、`TestWaitListDue`、`internal/fixprguard/wait_test.go::TestWaitStateListDue` |
| AC-04 | test | `cmd/fixprguard/wait_test.go::TestWaitMatchesPRState`（`last.items`・`last.headMatch` のバイトの一致、`protocol`、1 行の JSON） |
| AC-05 | test | `cmd/fixprguard/wait_test.go::TestWaitUsageErrors` |
| AC-06 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundReturns` |
| AC-07 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundReturns`、`cmd/fixprguard/wait_test.go::TestWaitNewThread` |
| AC-08 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundReturns`（`ci-checks` の `head-changed` と `headMatch` の `ci-head-changed`） |
| AC-09 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundReturns`、`TestJudgeWaitRoundOrder`（即時の停止） |
| AC-10 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundPostedRequest` |
| AC-11 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundReturns`（`byUser` と `byBot` の組、確かめ済みの URL） |
| AC-12 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundOrder`、`TestJudgeWaitRoundReturns` |
| AC-13 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundReturns`（`review-state-head` ですぐに読み直す）、`cmd/fixprguard/wait_test.go::TestWaitInterval`（続けて 3 回まで） |
| AC-14 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundReturns`（`call-failed` と `base-call-failed` で読み直す） |
| AC-15 | test | `internal/fixprguard/github_test.go::TestIsGHCallFailure`、`cmd/fixprguard/wait_test.go::TestWaitExitCodes`（読み直す対象の `list` の失敗で終了コード `1` にならない） |
| AC-16 | test | `cmd/fixprguard/wait_test.go::TestWaitCallLimit` |
| AC-17 | test・manual | `cmd/fixprguard/wait_test.go::TestWaitCallLimitMidRead`（上限と小さな余裕の和より前に戻る）、`TestWaitLimitConstants`。手順書の 9 分の時間の上限の文は PR-4 のレビューで読む |
| AC-18 | test | `cmd/fixprguard/wait_test.go::TestWaitCallLimitMidRead`（期限で切れた項目が `call-failed`・`base-call-failed`・読み直す対象の `list` の失敗で見える） |
| AC-19 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundLimits`、`cmd/fixprguard/wait_test.go::TestWaitWholeLimit` |
| AC-20 | test | `internal/fixprguard/wait_test.go::TestWaitStateToken`・`TestWaitStateAddElapsed`、`cmd/fixprguard/wait_test.go::TestWaitWholeLimit`（呼び出しをまたぐ）、`TestWaitNoWrites`（ファイルを作らない） |
| AC-21 | test | `internal/fixprguard/wait_test.go::TestDecodeWaitStateRejects`・`TestDecodeWaitStateClock`、`cmd/fixprguard/wait_test.go::TestWaitResumeBinding`、`TestWaitUsageErrors`（始まりと続きの明示） |
| AC-22 | test・manual | `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`（場面ごとの始まりと続きの形）。始まりか続きかを決める規則と CI_RESUME の扱いの文は PR-4 のレビューで読む |
| AC-23 | test | `internal/fixprguard/wait_test.go::TestParseWaitLists`、`TestParseRequestID`、`TestJudgeWaitRoundReturns`（ID と URL のバイト列の一致だけで比べる） |
| AC-24 | manual | `runpr.md` の「Reading `wait`」の 3 つの表を、要件書 AC-25 の表と並べて読む（設計書 7.5）。7.3 の実地の確かめ |
| AC-25 | test・manual | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundLimits`（上限の値）。次の手の文は AC-24 と同じ読み合わせで読む |
| AC-26 | diff・manual | `docs/tasks/0161_runpr_wait/_checks/ac26_diff.sh`（7.2 の記録）。出力した差分の箇所が要件書 AC-26 の一覧に当たるかは、PR-4 のレビューで読む |
| AC-27 | test・manual | `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`（待機の 3 つの場面が `wait` を呼び、`pr-state` の読み直しの呼び出しが残らない）。`sleep`・タイマー・`TaskStop` の指示がないことは PR-4 のレビューで読む |
| AC-28 | test・manual | `internal/devguard/fixpr_docs_test.go::TestRunprDocContract`（3 つの表の `returned` と上限の値が、`WaitTarget.Returns`・`WaitTarget.Limits` と一致する）。示さない理由で止まる文と次の手の文は PR-4 のレビューで読む |
| AC-29 | manual | `runpr.md` の「Reading `wait`」の時間の上限の文と、`_lib/harness.md` の規則 4 の文を、PR-4 のレビューで読む |
| AC-30 | diff | `docs/tasks/0161_runpr_wait/_checks/ac30_32_diff.sh` の確かめ `protocol-unchanged`（7.2 の記録。PR-1〜PR-3 のそれぞれ） |
| AC-31 | test・manual | `cmd/fixprguard/wait_test.go::TestWaitUsageErrors`（`wait` の診断が必ず詳細を持つ）、`cmd/fixprguard/main_test.go::TestUsageDiagnosticDetail`。利用ガイドの (e) と `runpr.md` の案内の文は PR-3・PR-4 のレビューで読む |
| AC-32 | test・diff・manual | 既存のテスト（`cmd/fixprguard/pr_state_test.go` のすべて、`main_test.go::TestStopKinds`・`TestStopOutputDetails`）が `make test` で通る。`internal/fixprguard/github_test.go::TestIsGHCallFailure`（`Error()` の文が変わらない）。`docs/tasks/0161_runpr_wait/_checks/ac30_32_diff.sh` の確かめ `tests-unchanged`（7.2 の記録。PR-1〜PR-3 のそれぞれ）。差分が `wait` の追加と読み取りの切り出しに限ることは、PR-1〜PR-3 のレビューで差分を読む |
| AC-33 | test・manual | `cmd/fixprguard/docs_test.go::TestGuideListsWaitValues`（5 章の値の表と 4 章のフラグの行）。節の文、1 章・7.2.4・`_context.md`・`_lib/pr-review-escalation.md`・`runpr.md` の承認の一覧は PR-3・PR-4 のレビューで読む |
| AC-34 | manual | ADR-0015 の決定 5 は、要件書の PR（#1413）で足し、そのレビューで読んだ。本書は決定 5 を変えない |
| AC-35 | manual | 設計書 5.3 の理由は、設計書の PR（#1422）のレビューで読んだ。本書は `CLAUDE.md` を変えない |
| AC-36 | test | `cmd/fixprguard/wait_test.go::TestWaitExitCodes` |
| AC-37 | test | `cmd/fixprguard/wait_test.go::TestWaitOutputHasNoBody`、`TestWaitNoWrites` |

### 7.2 一時的なスクリプト

`requirements_process.md` の「Temporary scripts (`_checks/`)」と「`diff` verification」に従う。どちらのスクリプトもシェルで書き、テストはコミットしない。各確かめは、少なくとも 1 つの壊し方で失敗すること。出力と 2 つのコミットの ID（merge-base と、それと比べるコミット）は、下の「AC ごとの検証の記録」に書き、実行の記録はその記録を指す。

**一時的なスクリプトの記録（`ac26_diff.sh`）:**

-   **スクリプト:** `docs/tasks/0161_runpr_wait/_checks/ac26_diff.sh`。目的は、`.claude/commands/runpr.md` の、merge-base と比べるコミットの差分が、要件書 AC-26 の一覧の変更に限られることを確かめる材料を出すことである。確かめる AC は AC-26 である。
-   **確かめ:**
    -   `removed-calls`: 差分で消した行のうち、`fixprguard ` で始まる行（行頭の空白と `>` を除く）が、merge-base の `runpr.md` の待機の 3 つの場面の `pr-state` の呼び出しの行だけである。行頭の空白を除くと同じ呼び出し（merge-base `d7be7982d` の `:627`・`:1763` と `:1096`）があるので、消した行は字面ではなく、merge-base の側の行番号で見分ける。3 つの行番号は、実行する者が merge-base の `runpr.md` を読んで引数で渡し、記録に書く。スクリプトは、渡された各行が `pr-state` の呼び出しで、`--read` の組が場面のもの（`mentions`+`review-state` が 2 つ、`ci-checks`+`--head` が 1 つ）であることを確かめ、違えば止まる。
    -   `added-calls`: 差分で足した行のうち、`fixprguard ` で始まる行が、`wait` の呼び出しだけである。

    確かめのほかに、上の 2 つに当たらない差分の箇所を、hunk の範囲だけで出力する。この出力は確かめではなく、PR のレビューで読む材料である。
-   **予定の実行:**
    -   PR-4 の PR を作る前（`/runplan` が実行する）。
    -   PR のレビューの修正で `runpr.md` が変わったときは、その修正をした `/fixpr` のラウンドが、修正をコミットした後に、コミットした内容で再び実行し、記録を別のコミットにする。
-   **破壊の記録:** 確かめた内容のコミットは `d7e3f14faddeec6a76a0cc7645f6a4e8b5d3c325` である。各壊し方は作業ツリーの `runpr.md` で行い、`git stash create` で HEAD もスタッシュの一覧も動かさないコミットにして、それを `<commit>` に、行番号に `627 823 1763` を渡して実行し、作業ツリーを戻した。
    -   `removed-calls`: ステップ 4 の質問の前の読み取り（merge-base の 1096 行。待機の呼び出しと字面が同じもの）を消した。`removed-call: -1096` と `removed-calls: FAIL` で、終了コードは `1` だった。
    -   `added-calls`: ステップ 3 の CI の待機の呼び出しの前に、`fixprguard pr-state --protocol 12 --read list --reviewer <reviewer> --head <head> <number>` の行を足した。`added-call: -823 +993,3` と `added-calls: FAIL` で、終了コードは `1` だった。
    -   名指した行が待機の `pr-state` の呼び出しの組でないとき（`627 823 760`）、同じ行番号を 2 度渡したとき（`627 823 627`）、行番号が 2 つのときは、終了コード `2` だった。
-   **実行の記録:** （実行した者が記入する。日付と、AC-26 の検証の記録を指す）
    -   2026-12-18 に、受け渡しのレビューの修正（`78b0dfc9cc16df22ccd918fea055b68f371bfa38`）が `runpr.md` を変えた後のコミット `746207db6c591b120f9a63f3af03375ba3ec8883` を比べた。スクリプトの最後の変更は `d7e3f14faddeec6a76a0cc7645f6a4e8b5d3c325` である。2 つの確かめとも `PASS` で、終了コードは `0` だった。出力は下の「AC ごとの検証の記録」の AC-26 の行にある。それより前の、`d7e3f14faddeec6a76a0cc7645f6a4e8b5d3c325` と `5981cb232595464e0cf778d5aec0aedd44653c27` を比べた実行は、その後の `runpr.md` の変更より前のものなので、数えない。

**一時的なスクリプトの記録（`ac30_32_diff.sh`）:**

-   **スクリプト:** `docs/tasks/0161_runpr_wait/_checks/ac30_32_diff.sh`。目的は、merge-base と比べるコミットの差分で、プロトコル番号と既存のテストの期待が変わっていないことを確かめることである。確かめる AC は AC-30 と AC-32 である。`types.go` もテストもコードなので、差分を読む形（文書の小さな変更のためのもの）ではなく、スクリプトにする。
-   **確かめ:**
    -   `protocol-unchanged`: `internal/fixprguard/types.go` の差分に、`const Protocol` の行を消す行も足す行もない。
    -   `tests-unchanged`: 要件書 AC-32 が守る既存のサブコマンドの期待を持つ `cmd/fixprguard/pr_state_test.go` と `cmd/fixprguard/main_test.go` の差分で、各 hunk の消した行が、同じ hunk の足した行と順に 1 対 1 で対応し、行頭と行末の空白を除いて同じ中身である（行の揃え直しだけである。行の中の空白の違いは中身の違いとする）。そうでない消した行があれば、そのファイルと hunk の範囲を出力して失敗する。確かめのほかに、merge-base にある関数（テストの関数に限らず、補助の関数も含む）の中に行を足した hunk の範囲と、新しい `TestMain` か `init` を足した hunk の範囲を出力する。この出力は、期待を弱める行（`t.Skip`、補助の関数の早い `return` など）がないかを PR のレビューで読む材料である。`wait` のテストが使う補助の関数をこの 2 つのファイルで書き換えず、広げる必要があれば新しい補助を `wait_test.go` か `test_helpers_wait.go` に足す。ほかのテストのファイル（`docs_test.go`・`construction_test.go`・`github_test.go` など）の差分は、PR のレビューで読む。
-   **予定の実行:** PR-1・PR-2・PR-3 のそれぞれで、PR を作る前に（`/runplan` が実行する）。PR のレビューの修正でこれらのファイルが変わったときは、その修正をした `/fixpr` のラウンドが再び実行し、記録を別のコミットにする。
-   **破壊の記録:** 確かめた内容のコミットは `6aedbfd7e96dec881a299d6295db425282101719` である（ローカル CLI レビューとクロスチェックの指摘で、`git diff` に `--text` を足し、`<upstream>` の検査と、比べるコミットが merge-base と等しいときの終了コード `2` を足した後の内容）。各壊し方は作業ツリーで行い、`git stash create` で HEAD もスタッシュの一覧も動かさないコミットにして、それを `<commit>` に渡して実行し、作業ツリーを戻した。
    -   `protocol-unchanged`: `internal/fixprguard/types.go` の `const Protocol = 12` を `13` にした。`protocol-unchanged: FAIL` で、終了コードは `1` だった。
    -   `tests-unchanged`: `cmd/fixprguard/pr_state_test.go` の `sameJSON` の `if !reflect.DeepEqual(g, w) {` を `if false && !reflect.DeepEqual(g, w) {` にした。`changed: cmd/fixprguard/pr_state_test.go -325 +325` と `tests-unchanged: FAIL` で、終了コードは `1` だった。
    -   確かめでない出力: `main_test.go` の `t.Helper()` の行の字下げだけを変えたときは、`tests-unchanged: PASS`（終了コード `0`）で、各 hunk を `added-in-function` として出力した。`sameJSON` の中に `t.Skip()` を足し、`main_test.go` に `TestMain` を足したときは、`added-in-function: cmd/fixprguard/pr_state_test.go -317,0 +318` と `added-TestMain-or-init: cmd/fixprguard/main_test.go -2387,0 +2388,2` を出力した。
    -   引数が 1 つのとき、`<upstream>` がコミットでないとき、2 つの引数を入れ替えて比べるコミットが merge-base になるときは、終了コード `2` だった。
-   **実行の記録:** （実行した者が記入する。PR ごとの日付と、AC-30・AC-32 の検証の記録を指す）
    -   PR-1: 2026-12-17 に、スクリプトの最後の変更（`6aedbfd7e96dec881a299d6295db425282101719`）の後のコミット `5a1445b0b71d5285fa6b033c1d177675a7102f81` を比べた。2 つの確かめとも `PASS` で、終了コードは `0` だった。出力は下の「AC ごとの検証の記録」の AC-30・AC-32 の PR-1 の行にある。
    -   PR-2: 2026-12-17 に、スクリプトの最後の変更（`6aedbfd7e96dec881a299d6295db425282101719`）の後のコミット `5ec7b4976e70cbe54bd861b38dfb5923500d194a` を比べた。2 つの確かめとも `PASS` で、終了コードは `0` だった。出力は下の「AC ごとの検証の記録」の AC-30・AC-32 の PR-2 の行にある。
    -   PR-3: 2026-12-17 に、スクリプトの最後の変更（`6aedbfd7e96dec881a299d6295db425282101719`）の後のコミット `a9f4584d72d8fa92f0a57db6d48b73af9787057d` を比べた。2 つの確かめとも `PASS` で、終了コードは `0` だった。出力は下の「AC ごとの検証の記録」の AC-30・AC-32 の PR-3 の行にある。

**AC ごとの検証の記録:**

-   AC-26（PR-4）: （実行した者が記入する。出力、merge-base のコミットの ID、それと比べるコミットの ID、渡した行番号）
    -   merge-base は `d7be7982d40533f99175c6b3b9722678a236f784`、比べたコミットは `746207db6c591b120f9a63f3af03375ba3ec8883` で、渡した行番号は `627 823 1763`（merge-base の `runpr.md` の場面 A・場面 B・場面 C の `pr-state` の呼び出し）である。出力は次のとおりで、終了コードは `0` だった。`other-hunk` は、要件書 AC-26 の一覧に当たるかを PR のレビューで読む箇所である。

        ```text
        merge-base: d7be7982d40533f99175c6b3b9722678a236f784
        compared: 746207db6c591b120f9a63f3af03375ba3ec8883
        lines: 627 823 1763
        other-hunk: -21,2 +21,5
        other-hunk: -33,2 +36,2
        other-hunk: -36 +39,3
        other-hunk: -45 +50
        other-hunk: -66 +71,2
        other-hunk: -68 +74,2
        other-hunk: -77,0 +85,20
        other-hunk: -108,2 +135,3
        other-hunk: -127,0 +156,117
        other-hunk: -166 +311,2
        other-hunk: -582 +728
        other-hunk: -623,2 +769,3
        other-hunk: -630 +778
        other-hunk: -636 +784,3
        other-hunk: -638 +788,2
        other-hunk: -640,2 +791,3
        other-hunk: -666 +818
        other-hunk: -683,12 +835,18
        other-hunk: -696,0 +855,3
        other-hunk: -723 +884,4
        other-hunk: -819,2 +983,15
        other-hunk: -826,12 +1004,18
        other-hunk: -869 +1053,4
        other-hunk: -1758,3 +1945,7
        other-hunk: -1766,16 +1958,8
        removed-calls: PASS
        added-calls: PASS
        ```
-   AC-30・AC-32（PR-1・PR-2・PR-3 のそれぞれ。PR の行の下に分ける）: （実行した者が記入する。出力、merge-base のコミットの ID、それと比べるコミットの ID）
    -   PR-1: merge-base は `9fe955ed11a57cc8d36b5734c26be9036c2c100f`、比べたコミットは `5a1445b0b71d5285fa6b033c1d177675a7102f81` である。出力は次のとおりで、終了コードは `0` だった。

        ```text
        merge-base: 9fe955ed11a57cc8d36b5734c26be9036c2c100f
        compared: 5a1445b0b71d5285fa6b033c1d177675a7102f81
        protocol-unchanged: PASS
        tests-unchanged: PASS
        ```
    -   PR-2: merge-base は `87542309ddb2444ecb908cfd4ecd1741cb4206c5`、比べたコミットは `5ec7b4976e70cbe54bd861b38dfb5923500d194a` である。出力は次のとおりで、終了コードは `0` だった。

        ```text
        merge-base: 87542309ddb2444ecb908cfd4ecd1741cb4206c5
        compared: 5ec7b4976e70cbe54bd861b38dfb5923500d194a
        protocol-unchanged: PASS
        tests-unchanged: PASS
        ```
    -   PR-3: merge-base は `45bdc9d497306cf629d1efe1c4e86f1ad9e1c1ca`、比べたコミットは `a9f4584d72d8fa92f0a57db6d48b73af9787057d` である。出力は次のとおりで、終了コードは `0` だった。`added-in-function` の hunk は、`TestGhTargetEnvRejected` の表に `wait` の行を 1 つ足したもので、期待を弱める行ではない。

        ```text
        merge-base: 45bdc9d497306cf629d1efe1c4e86f1ad9e1c1ca
        compared: a9f4584d72d8fa92f0a57db6d48b73af9787057d
        protocol-unchanged: PASS
        added-in-function: cmd/fixprguard/main_test.go -302,0 +303
        tests-unchanged: PASS
        ```

### 7.3 実地の確かめ（PR-4 の `/runpr` で行う）

-   **実行する者と時点:** 利用者が、PR-4 の PR を作った後に、その PR の workspace で `/staff` を走らせる。ワーカーは OpenCode で、`/runpr` を走らせる。ツールは、PR-3 のマージの後に `main` から入れ直したものである。
-   **通す場面:**
    -   ステップ 3 の CI の待機（`wait --for ci`）。CI が終わるまでに 1 回以上の呼び出しがある。
    -   ステップ 4 のマージの質問で PR レビューの依頼（CodeRabbit か Sourcery AI）を 1 回選び、依頼の後の待機（`wait --for chosen-review`）を通す。
-   **観測すること:** `wait` の呼び出しの間、Herdr がワーカーの pane を `working` と示し続けるか（chief の表で見る）。各 `wait` の呼び出しの戻る理由と所要時間（ワーカーの画面で見る）。
-   **通る条件:** どの `wait` の呼び出しの間も `working` が続く。どの呼び出しも 9 分の時間の上限より前に戻る。戻る理由ごとに、`runpr.md` の表のとおりの次の手をとる。
-   **通らなかったとき:** `idle` か `done` を示したときは、PR-4 をマージせず、決定の変更として扱う（設計書 7.5）。ほかの条件が通らなかったときも、マージせずに報告する。
-   **記録:** 利用者が、マージの前に、PR-4 の PR の説明に「実地の確かめ」の節を書く（利用者が書くか、利用者の指示でエージェントが書く）。観測した場面、戻る理由、所要時間、Herdr の表示を書く。記録はマージの前に読む。

---

## 8. 完了基準

-   要件書のすべての AC が、7.1 の検証で確かめられている。
-   `make test` と `make lint` が通る。
-   7.2 の 2 つのスクリプトの実行の記録と、7.3 の実地の確かめの記録がある。
-   `runpr.md` の待機の 3 つの場面が `wait` を呼び、`pr-state` の読み直しの呼び出しが残っていない（ステップ 4-3 のガードのテスト）。
-   信頼しない入力の扱いの確かめ（要件書 AC-23・AC-37）が通る: `TestDecodeWaitStateRejects`、`TestWaitResumeBinding`、`TestWaitOutputHasNoBody`、`TestWaitNoWrites`、`construction_test.go` の新しい行。

---

## 9. 次のステップ

-   本書のレビューと承認の後、`/runplan 0161` で PR-1 から実装する。
-   PR-3 のマージの後、利用者が `main` から `make install-fixprguard` を実行し、PR-4 を始める。
-   PR-4 のマージの後、#1384（次の 1 手を返すサブコマンド）で、`wait` の戻る理由を使う形を検討する（設計書 9 章）。

## 変更履歴

- 2026-12-16 承認（isseis、#1431）
