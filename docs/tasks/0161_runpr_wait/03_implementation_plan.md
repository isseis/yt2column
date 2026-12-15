# 実装計画書：/runpr の待機を fixprguard の wait に置き換える

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-16 |
| Review date | - |
| Reviewer | - |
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
    | PR-4 | 4 | `runpr.md`・`_context.md`・`_lib/harness.md`・`_lib/pr-review-escalation.md`・`package_reference.md`、呼び出し箇所のガードのテスト、要件書 AC-26 の差分の確かめ |

-   **ツールと手順の順序:** `fixprguard` はインストール型のツールである。PR-4 の手順書は、利用者が `wait` を持つツールを `main` から入れ直した後に始める（設計書 4.2・8 章）。そのため PR-4 の自動送信は `hold` にする。PR-1〜PR-3 は手順書を変えないので、`main` の手順書は、今の `pr-state` の待機のまま動き続ける。
-   **1 つの PR で入れるもの:** `wait` の呼び出しの形、出力、トークンの検査は、PR-3 で `main` に入る（設計書 8 章）。PR-1 と PR-2 は `internal/fixprguard` の部品だけで、ツールの利用者からは見えない。PR-3 の後でトークンの形を変えるときは、利用者が入れ直したツールとの食い違いが生じるので、変えずに済むように PR-1 で確定させる。
-   **プロトコル番号:** 上げない（要件書 AC-30）。どの PR も `internal/fixprguard/types.go` の `const Protocol = 12` を変えない。
-   **`pr-state` との共有:** ラウンドの読み取りは、`readPRState` を `pr-state` と共有する（設計書 3.2）。`pr-state` の出力は変えない（要件書 AC-32）。
-   **時間を待たないテスト:** `wait` のテストは、`env` に渡す偽の時計で時間を進める（設計書 7.2）。読みかけの読み取りが期限で切れる場面だけは、本物の時計と短い上限と、既存の `cmdrunnertestutil.Deadline`（`internal/cmdrunner/testutil/mocks.go:292`）で確かめる。

### 1.3 既存コード調査結果（基準コミット `bb5ff3e96`）

設計書の行番号はコミット `1f3992121` の時点のものである。`1f3992121` から `bb5ff3e96` までに、`cmd/`・`internal/`・`.claude/commands/`・`docs/dev/guides/fixprguard_guide.md`・`docs/dev/conventions/package_reference.md` の変更はない（`git diff --stat 1f3992121 bb5ff3e96 -- cmd internal .claude/commands docs/dev/guides/fixprguard_guide.md docs/dev/conventions/package_reference.md` の出力が空）。そのため、設計書の行番号はそのまま使える。

-   **`readPRState`（変える）:** `cmd/fixprguard/pr_state.go:341-416`。`list` のエラーは、`itemStop`（`:421-426`）で止まる出力に変えられ、エラーそのものは返らない（`:386-397`）。エラーそのものも返すようにし、`pr-state` は今と同じ止まる出力にする（ステップ 2-1）。
-   **`pr-state` の要求の組み立て（そのまま使う）:** `buildPRStateRequest`（`pr_state.go:168-206`）と `reviewStateRequests`（`:208-252`）は、項目の値のフラグを検査して `prStateRequest`（`:146-157`）を作る。`wait` は、これを待つ対象ごとに呼んで要求を組み立てる（ステップ 2-3）。形の検査（`prStateItemsOf`、`:98-136`）は `--read` を前提にするので、`wait` は自分の形の検査を持つ。
-   **`pr-state` の出力の型（そのまま使う）:** `prStateResults`（`pr_state.go:271-278`）と `outcome[T]`（`:252-268`）。`wait` の `last.items` はこの型を使う（設計書 3.8）。
-   **`gh` の失敗（印を付ける）:** `ghFailure`（`internal/fixprguard/github.go:81-86`）と、`resolveRepository` の `ghci.UnreadableCall` の経路（`:105-109`）は、`ErrResponseRejected` を包んだエラーを作る。`StopKind`（`internal/fixprguard/errors.go:173-203`）は `errors.Is` で種類を決めるので、非公開の番兵を足しても、先に当たる分岐を足さない限り種類は変わらない（ステップ 1-1）。
-   **`env` と `osEnv`（足す）:** `cmd/fixprguard/main.go:269-282` と `:294-309`。`prStateLimit` と同じ形で、1 回の呼び出しの上限と時計を足す（ステップ 2-2）。テストの `newTestRun` と `newTestRunWithGH`（`cmd/fixprguard/test_helpers.go:284-309`）も同じ欄を埋める。
-   **フラグの解析（足す）:** `specs`（`main.go:162-253`）、`multiFlags`（`:327-339`）、`boolFlags`（`:342`。今は `flagCheck` だけ）。`--start` は `boolFlags` に足す。`--known-threads`・`--waiting-rows`・`--approved-urls`・`--posted-request`・`--resume`・`--for` は 1 回だけのフラグである。`spec` の `required` は待つ対象によらず必須のフラグしか表せないので、待つ対象ごとの必須は `wait` の形の検査が見る。
-   **診断の詳細（そのまま効く）:** `run`（`main.go:451-470`）は、`parse` のエラーを `fixprguard: <エラー> (see ...)` の 1 行にする。詳細のない `usage` だけの診断は、引数がないときと、知らないサブコマンドのとき（`main.go:383-390`）だけ出る。`TestUsageDiagnosticDetail`（`cmd/fixprguard/main_test.go:237`）は `specs` のすべてを回るので、`wait` を足せば位置引数の誤りの診断も確かめる。
-   **`specs` を回る既存のテスト（行を足す）:** `TestGhTargetEnvRejected`（`main_test.go:280`）は、`usesGH` の `spec` ごとに 1 行を求めて失敗する。`wait` の行を足す（ステップ 2-3）。
-   **既存の fake（使う）:** `cmdrunnertestutil.Fake`（`internal/cmdrunner/testutil/mocks.go:39`）は手順を順に返し、文脈を見ない。`cmdrunnertestutil.Deadline`（`:292-320`）は、指定した回の呼び出しで文脈が終わるまで待つ。`internal/fixprguard` の `review-state` の応答の組み立ては `test_helpers_review.go`（`rsInput.steps` など）、スレッドの応答は `cmd/fixprguard/test_helpers.go` の `threadsPage`（`:498`）にある。
-   **型の作り方のガード（行を足す）:** `internal/fixprguard/construction_test.go` の `restrictedConstructors`（`:17-29`）と `restrictedFields`（`:49-`）は、ゼロ値を使えない型を作れる関数を限る。新しい型のうち、作る関数が決まっているもの（`RequestID`、`WaitItemValues`、`WaitBinding`、`WaitState`、`KnownThreads`、`ApprovedURLs`）は、同じパッケージの中で複合リテラルやフィールドの書き込みでも作れる。そのため、このガードに足し、作れる関数を設計書 3.8 のものに限る（ステップ 1-2〜1-4）。葉のパッケージに移す案は採らない。`internal/fixprguard` の他の型（`BaseHead` など）と同じ守り方にそろえるためである。
-   **値の上限（そのまま使う）:** `validThreadID`（`internal/fixprguard/types.go:176`）、`maxListThreads = 2000`（`internal/fixprguard/threads.go:23`）、`validCommentURL`（`threads.go:394`）、`maxRESTItems = 3000`（`internal/fixprguard/review_state.go:68`）、`ProfileUnknown`（`review_state.go:86`）。
-   **利用ガイドの値の表のテスト（同じ形で足す）:** `TestGuideListsPRStateValues`（`cmd/fixprguard/docs_test.go:206-231`）は、5 章の節の値の表と、4 章のフラグの行が `pr-state` を名指しすることを確かめる。`wait` も同じ形にする（ステップ 3-2）。
-   **文書の呼び出しのテスト（足す）:** `TestDocumentedInvocationsParse`（`docs_test.go:430`）は、`runpr.md` などのコードブロックの `fixprguard` の呼び出しを `parse` に通し、`checkDocumentedReviewer`（`:353`）でプレースホルダーを確かめる。`pr-state` は `checkDocumentedPRState` に任せる。`wait` も同じく専用の確かめに任せる（ステップ 3-2・4-3）。
-   **呼び出し箇所のガード（直す）:** `TestFixprguardCallSites`（`internal/devguard/fixpr_docs_test.go:288-383`）は、`runpr.md` のステップ 3 とステップ 4 の `pr-state` の呼び出しの `--read` の組を、場面ごとに固定する。ステップ 3 の「a poll while waiting」と「a later CI poll」、ステップ 4 の「a poll after the request」の 3 つが `wait` に変わる。`TestRunprDocContract`（`:158-197`）は、ステップ 1 の `pr-state` と、ステップ 3 の `gh api` の呼び出しを確かめる（ステップ 4-3）。
-   **`runpr.md` の待機の場面（切り替える）:** 手動の PR レビューの待機は `.claude/commands/runpr.md:627` の呼び出しと `:688-696`、CI の待機は `:823` と `:811-836`、依頼の後の待機は `:1680` と `:1675-1698` である。到着時の読み取り（`:619`）は `ci-checks` を読むので、待機を切り替えた後も、`TestDocumentedInvocationsParse` が求める `pr-state` のすべての項目（`docs_test.go:438`）は `runpr.md` に残る。
-   **ほかの文書（足す）:** `_lib/harness.md:239-253`（OpenCode の規則 4 の時間の上限）、`_lib/pr-review-escalation.md:62-69`・`:94-96`（守りの部品の一覧）、`_context.md` の「Guard tool」の行、`package_reference.md` の `internal/fixprguard` の行（`:136`）。`docs/dev/guides/review_system.md` と `CLAUDE.md` は、待ち方に触れていないので変えない。
-   **ADR-0015 の決定 5（変えない）:** 要件書の PR（#1413）で足してある（`docs/dev/adr/0015-untrusted-review-threads.md:86-89`）。本書は変えない。

### 1.4 計画の際に決めたこと（2026-12-16）

1.  **4 つの PR に分ける（人に問うて決めた）:** 1.2 の表のとおりである。`internal/fixprguard` の部品を、判定（`JudgeWaitRound`）とそれ以外の 2 つに分ける。
    -   理由: `JudgeWaitRound` は、判定の順序 0〜5、続いた経過の更新、投稿した依頼の状態の遷移、待機全体の上限を持つ状態機械で、誤るとメンションの確認や止まる条件を失う。単独の PR にすれば、レビューが判定の順序と状態の遷移に集中できる。
    -   採らなかった案: 3 つの PR（`internal/fixprguard` を 1 つにまとめる）。`/runpr` は 1 回減るが、最初の PR が大きくなる。
    -   ADR: なし。PR の分け方はこのタスクの中で閉じる。
2.  **実地の確かめは PR-4 自身の `/runpr` で行う（人に問うて決めた）:** 設計書 7.5 の実地の確かめは、PR-4 の PR の `/runpr` を、`/staff` と OpenCode のワーカーで走らせて行う。マージの質問で PR レビューの依頼（CodeRabbit か Sourcery AI）を 1 回選び、依頼の後の待機も通す。観測と記録は 7.3 のとおりである。
    -   理由: `wait` の間に Herdr がワーカーを `working` と示し続けなければ、PR-4 をマージしてはいけない（設計書 7.5）。そのため、確かめはマージの前に要る。PR-4 自身の `/runpr` は、新しい `runpr.md` と入れ直したツールで走るので、確かめ用の PR を別に作る必要がない。
    -   採らなかった案: 確かめ用の PR を別に作る案。PR を作る手間と、閉じる後始末が増える。
    -   ADR: なし。確かめのやり方はこのタスクの中で閉じる。
3.  **型の作り方は、既存のガードに足して守る:** 1.3 の「型の作り方のガード」のとおりである。人に問わずに決めた。
    -   ADR: なし。

---

## 2. 実装ステップ

各ステップの完了の条件は、そのステップのテストを含めて `make test` と `make lint` が通ることである。ステップごとに書くのは、それに加える条件だけである。テストを足すステップでは、確かめる対象を壊してテストが失敗することを確かめ、そのことをコミットのメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。

### フェーズ 1: `internal/fixprguard` の部品

#### ステップ 1-1: `gh` の失敗の印と `IsGHCallFailure`

-   **変更するファイル:** `internal/fixprguard/github.go`、`internal/fixprguard/github_test.go`
-   [ ] `ghFailure` と、`resolveRepository` の `ghci.UnreadableCall` の経路が作るエラーに、非公開の番兵を `ErrResponseRejected` と一緒に含める。出力の大きさの上限（`cmdrunner.ErrOutputTooLarge`）による失敗には付けない（設計書 3.4）。
-   [ ] 公開の関数 `IsGHCallFailure` を足す（設計書 3.8 の宣言）。
-   [ ] テスト `TestIsGHCallFailure` を足す。`gh` の呼び出しの失敗、時間の上限、リポジトリの解決の呼び出しの失敗、`ListWithin` の期限で `true` になり、出力の大きさの上限、応答の拒否、`cross-repository`、`thread-cap` で `false` になることを確かめる。どの場合も `StopKind` が今と同じ値を返すことも確かめる（設計書 7.1）。
-   **完了の条件:** 既存の `TestStopKinds`（`cmd/fixprguard/main_test.go:1186`）と `TestStopOutputDetails`（`:1485`）が、期待を変えずに通る。

#### ステップ 1-2: 列挙の型と、呼び出し側の値の解析

-   **変更するファイル:** `internal/fixprguard/wait.go`（新規）、`internal/fixprguard/wait_test.go`（新規）、`internal/fixprguard/construction_test.go`
-   [ ] 列挙の型 `WaitTarget`・`WaitReturn`・`WaitLimit`・`WaitLimitItem`・`WaitNext` を足す。`MarshalText` と、利用ガイドとテストが値の一覧を得る関数（`WaitReturns()` など）を持たせる（設計書 3.8）。待つ対象ごとに返しうる戻る理由の一覧（設計書 3.3 の表の「返す待つ対象」）も、同じく関数で得られるようにする。ステップ 4-3 のガードのテストが使う。
-   [ ] `RequestID` と `ParseRequestID` を足す（設計書 3.1 の `--posted-request`）。
-   [ ] `KnownThreads`・`ApprovedURLs` と、`ParseKnownThreads`・`ParseApprovedURLs`・`ParseWaitingRows`、`WaitLists` を足す（設計書 3.1 の一覧のフラグ）。
-   [ ] `construction_test.go` に、`RequestID`・`KnownThreads`・`ApprovedURLs` の行を足す。
-   [ ] テストを足す。
    -   `TestWaitEnums`: 列挙の値の名前、ゼロ値の扱い（`WaitTarget` のゼロ値は名前を持たない、`WaitReturn` のゼロ値は `stop-result`）。
    -   `TestParseRequestID`: 受け付ける形と、先頭の `0`・符号・`int64` の範囲の外を拒否すること。
    -   `TestParseWaitLists`: 空の文字列が空の一覧になること、空の要素・重複・形の違い・数の上限を拒否すること、`--waiting-rows` の `--review` にないプロファイルを拒否すること（設計書 7.1 の「一覧の解析」）。

#### ステップ 1-3: 束ねた値

-   **変更するファイル:** `internal/fixprguard/wait.go`、`internal/fixprguard/wait_test.go`、`internal/fixprguard/construction_test.go`
-   [ ] `WaitItemValues`・`NewWaitItemValues`、`WaitBinding`・`NewWaitBinding`・`WaitBinding.Target` を足す。束ねた値の要約は、設計書 3.6 の「束ねた値の符号化」で求める。
-   [ ] `construction_test.go` に、`WaitItemValues`・`WaitBinding` の行を足す。
-   [ ] テスト `TestWaitBindingDigest` を足す。値の境だけが違う 2 つの束ねた値の要約が違うことを、設計書 7.1 の「束ねた値の符号化」の組（フラグの間で境が動いたもの、同じフラグの中で境が動いたもの、`--posted-request` のあるなし）で確かめる。

#### ステップ 1-4: 待機の状態とトークン

-   **変更するファイル:** `internal/fixprguard/wait.go`、`internal/fixprguard/wait_test.go`、`internal/fixprguard/construction_test.go`
-   [ ] `WaitState` と、`NewWaitState`・`DecodeWaitState`・`AddElapsed`・`ListDue`・`Token` を足す（設計書 3.6・3.8）。待機の状態が持つものは設計書 3.6 の表のとおりで、呼び出しをまたがないもの（前に `list` を読んでからの経過、すぐに読み直した回数）はトークンに入れない。
-   [ ] `DecodeWaitState` は、設計書 3.6 の「続きの呼び出しの検査」のすべてを行い、失敗を `ErrInvalidInput` にする。エラーは規則の名前を示し、トークンの値を含めない。
-   [ ] `construction_test.go` に、`WaitState` の行を足す。作れる関数は `NewWaitState` と `DecodeWaitState` だけにする。
-   [ ] テストを足す。
    -   `TestWaitStateToken`: 作ったトークンを戻すと同じ状態になること。トークンが ASCII の英数字と `-`・`_`・`.` だけから成り、4096 バイト以下であること。
    -   `TestDecodeWaitStateRejects`: 設計書 3.6 の各検査に 1 つずつ当たるように壊したトークン、1 文字を変えたトークン、未来の始まりの時刻、束ねた値の各要素の違い（項目の値は、1 つ変えたもの、足したもの、同じフラグの中で順を入れ替えたもの）を拒否すること（設計書 7.1 の「トークン」）。
    -   `TestWaitStateListDue`: 呼び出しの最初のラウンドと、前に `list` を読んでから 2 分の後の最初のラウンドでだけ `true` になること。

#### ステップ 1-5: ラウンドの判定（`JudgeWaitRound`）

-   **変更するファイル:** `internal/fixprguard/wait.go`、`internal/fixprguard/wait_test.go`
-   [ ] `WaitRound`・`WaitDecision`・`JudgeWaitRound` を足す（設計書 3.3・3.6・3.8）。判定の順序（0 と 1〜5）、続いた経過の更新（設計書 3.6 の「数え方」）、投稿した依頼の状態の更新、読み直しを選んだラウンドの後の待機全体の上限（設計書 3.6 の「上限」の順）を、この関数が行う。
-   [ ] 判定の表にない結果は `stop-result` を返す（設計書 3.3 の「判定の表にない結果」）。
-   [ ] テストを足す。表の行は実装のときに決める。
    -   `TestJudgeWaitRoundReturns`: 戻る理由ごとに、それだけが成り立つ入力で、その理由を返すこと（要件書 AC-06〜AC-13）。
    -   `TestJudgeWaitRoundOrder`: 設計書 7.1 の「判定」のうち、要件書 AC-12 の 1〜5 の順に関わる組（`mentions` と `review-state` の止まる結果の組、`ci-checks` の読み直しと `list` の戻る理由の組、`headMatch` が 1〜3 の何も言わないときだけ当たること、`stop-result`・`head-changed`・`new-thread` の優先）。`reviews` で、待機の始まりに `waiting` でなかった行の `limit` では戻らないこと。
    -   `TestJudgeWaitRoundPostedRequest`: 設計書 7.1 の「判定」の `chosen-review` の 3 つの項目（ID を渡したときに要件書 AC-09 の終わりの条件を当てないこと、引き継いだ置き換わりが `finished` と新しいメンションより先になること、投稿した依頼の状態が変わるラウンドと変わらないラウンド）。
    -   `TestJudgeWaitRoundLimits`: 設計書 7.1 の「上限」の各項目。上限の手前で戻らず、上限で戻ること。上限で戻るのは、そのラウンドがどの戻る条件も満たさないときだけであること。
-   [ ] 判定の順を入れ替える、続いた経過を足さない、投稿した依頼の状態を `call-failed` のラウンドで更新する、の 3 つの壊し方で、上のテストのどれかが失敗することを確かめる。

### フェーズ 2: `cmd/fixprguard` の `wait`

#### ステップ 2-1: `readPRState` の切り出し

-   **変更するファイル:** `cmd/fixprguard/pr_state.go`
-   [ ] `readPRState` が、`list` のエラーを止まる出力に変える前のエラーそのものも返すようにする（設計書 2.2・3.2）。`pr-state` は、今と同じ止まる出力と終了コードにする。
-   **完了の条件:** `cmd/fixprguard/pr_state_test.go` の既存のテストが、期待を変えずに通る（要件書 AC-32）。

#### ステップ 2-2: `env` の時計と 1 回の呼び出しの上限

-   **変更するファイル:** `cmd/fixprguard/main.go`、`cmd/fixprguard/test_helpers.go`、`cmd/fixprguard/test_helpers_wait.go`（新規、`//go:build test`）
-   [ ] `env` に、1 回の呼び出しの上限（7 分 30 秒）と、時計（今の時刻と、期限までで打ち切る待ち合わせ）の欄を足す（設計書 3.5）。`osEnv` は定数と本物の時計を入れる。環境変数からは読まない。
-   [ ] `newTestRun` は、本物の時計と定数の上限を入れる（既存のテストの振る舞いを変えない）。
-   [ ] `test_helpers_wait.go` に、偽の時計を足す。待ち合わせは、渡された時間（期限を過ぎるときは期限まで）だけ偽の時刻を進めてすぐに戻り、受け取った時間を記録する。`gh` の呼び出しごとに偽の時計を進める実行器の包みも足す（設計書 7.2 の「時間を待たない」）。

#### ステップ 2-3: `wait` の引数の検査と要求の組み立て

-   **変更するファイル:** `cmd/fixprguard/main.go`、`cmd/fixprguard/wait.go`（新規）、`cmd/fixprguard/wait_test.go`（新規）、`cmd/fixprguard/main_test.go`
-   [ ] `wait` の `spec` と、フラグ `for`・`start`・`resume`・`known-threads`・`waiting-rows`・`approved-urls`・`posted-request` を足す。`--start` は `boolFlags` に足す（設計書 2.2）。
-   [ ] 形の検査を足す。設計書 3.1 の表の、待つ対象ごとの必須のフラグと任意のフラグ、`--start` と `--resume` のどちらか一方、`--for chosen-review` の `--review` がちょうど 1 回、を値を見ずに確かめる。文書のプレースホルダーのまま確かめられるようにする（設計書 3.1 の「GitHub を呼ぶ前にすべて検査する」）。
-   [ ] 値の検査と要求の組み立て（`waitRequest`）を足す。項目の値は `buildPRStateRequest` を待つ対象の項目の組で呼んで検査し、`list` を読む要求と読まない要求を作る。一覧・`--posted-request`・トークンは、フェーズ 1 の関数で検査する。トークンの検査に使う今の時刻は `env` の時計から得る。
-   [ ] 使い方の誤りの診断は、どの規則に当たったかを必ず示し、値を含めない（設計書 3.1 の「診断には必ず詳細を付ける」）。
-   [ ] `TestGhTargetEnvRejected` の行に `wait` を足す。
-   [ ] テストを足す。
    -   `TestWaitUsageErrors`: 設計書 3.1 の「使い方の誤り」の各項目が、`gh` を一度も呼ばずに終了コード `2` になり、標準出力が空で、診断が詳細を持つこと（詳細のない `usage` だけの 1 行でないこと）。
    -   `TestWaitResumeBinding`: 始まりの呼び出しが出力したトークンを渡す続きの呼び出しで、待つ対象・PR の番号・`--posted-request`・項目の値の 6 つのフラグのそれぞれを、値を変える・足す・境を動かす形で変えると、終了コード `2` になること。既知のスレッドの ID と確かめ済みの URL を変えても拒否しないこと（設計書 7.2 の「使い方の誤り」）。

#### ステップ 2-4: ラウンドの繰り返し・出力・終了コード

-   **変更するファイル:** `cmd/fixprguard/wait.go`、`cmd/fixprguard/wait_test.go`
-   [ ] ラウンドを繰り返す流れを足す（設計書 3.2・3.5）。期限は検査を終えた時点から 1 回の呼び出しの上限の後で、読み取りは期限までの文脈の下で行う。各ラウンドは `readPRState` の結果を `WaitRound` に詰め替え、`AddElapsed` の後に `JudgeWaitRound` を呼ぶ。`list` のエラーは `IsGHCallFailure` で読み直す対象かを見分ける。
-   [ ] 出力（`waitOutput`・`waitLast`）と終了コードを足す（設計書 3.7・4.1）。戻るときは、トークンを作る前に、最後の判定から戻るまでの経過を足す。`list` の読み直す対象でない止まる結果では、最上位の `stop`、標準エラーの 1 行（`fixprguard: wait: list: <止まった種類>`）、終了コード `1` にする。出力かトークンを書けないときは `{"protocol":12,"stop":"failed"}` で終了コード `1` にする。
-   [ ] テストを足す（設計書 7.2・7.3）。
    -   `TestWaitInterval`: 偽の時計の待ち合わせが受け取る時間がどれもちょうど 30 秒であること、`review-state-head` の後は続けて 3 回まで待ち合わせがないこと。
    -   `TestWaitListDue`: `--for ci` の `list` が、呼び出しの最初のラウンドと、前の `list` から 2 分の後の最初のラウンドでだけ読まれること（fake の呼び出しの記録で確かめる）。
    -   `TestWaitWholeLimit`: 戻ったときの累計の経過が、上限以上で、上限と 30 秒と 1 つのラウンドの所要時間の和以下であること。複数の呼び出しにまたがるとき（トークンを渡す）、待ち合わせの途中で期限が来る呼び出しを数回続けたとき、`list` が毎回失敗し `ci-checks` が `pending` のままのとき（`limitItem` が `list`）も確かめる。
    -   `TestWaitCallLimit`: 上限を短い値にし、待ち合わせの途中で期限が来ると `call-limit` で戻ること。
    -   `TestWaitCallLimitMidRead`: 本物の時計と短い上限と `cmdrunnertestutil.Deadline` で、読みかけの項目が時間の上限の結果になって `call-limit` で戻ること。
    -   `TestWaitLimitConstants`: 1 回の呼び出しの上限の定数と `waitDelay` の和が 8 分より短いこと。
    -   `TestWaitMatchesPRState`: 同じ fake の応答で、3 つの待つ対象の `last.items` と `last.headMatch` が、同じ項目の `pr-state` の `items` と `headMatch` とバイトで等しいこと。待つ対象ごとに、設計書 3.2 の表の項目だけを読むこと。
    -   `TestWaitNewThread`: `--for ci` で、既知でないスレッドが現れると `new-thread` で戻ること。既知のスレッドだけなら戻らないこと。
    -   `TestWaitExitCodes`: `list` の止まる結果で終了コード `1` と診断の 1 行になること。上限で戻り、最後の `list` が読み直す対象の失敗のときは終了コード `0` で、`last.items.list` が止まる結果の形を持つこと。出力を書けないときの `failed`。
    -   `TestWaitOutputHasNoBody`: 本文、CheckRun の `title`・`details_url`、`gh` の標準エラーに目印を入れた fake の応答で、どの戻る理由でも、標準出力・標準エラー・トークンを復号した中身に目印が現れないこと。
    -   `TestWaitNoWrites`: fake の記録で、`gh` の書き込みの呼び出しも git の呼び出しもないこと。

### フェーズ 3: 利用ガイドと値の表のテスト

#### ステップ 3-1: 利用ガイド

-   **変更するファイル:** `docs/dev/guides/fixprguard_guide.md`
-   [ ] 5 章に `wait` の節を足す。要件書 AC-33 の項目（待つ対象、フラグ、読む項目と間隔、戻る理由の種類、1 回の呼び出しの上限と待機全体の上限、待機の始まりと続き、呼び出し側が渡す値の形、出力のメンバー、終了コード、副作用）を書く。`resume` の中身は書かない（設計書 3.7 の「公開する値」）。戻る理由・上限・上限の項目の値は、それぞれ表にする（ステップ 3-2 のテストが読む）。
-   [ ] 1 章の役割分担の表、4 章の共通の約束の表（新しいフラグの行、`[PR]` を省略できないサブコマンド、複数回渡せるフラグ）、7.2.4 の基準値を持たないサブコマンドの一覧に、`wait` を足す。
-   [ ] 4 章の終了コード `2` の説明に、古いツールの手がかり (e) を足す（設計書 4.2）。

#### ステップ 3-2: 利用ガイドの値の表と、文書の呼び出しの確かめ

-   **変更するファイル:** `cmd/fixprguard/docs_test.go`
-   [ ] `TestGuideListsWaitValues` を足す。5 章の `wait` の節の値の表が、戻る理由・上限・上限の項目の値の一覧の関数と一致することと、4 章の `wait` のフラグの行が `wait` を名指しすることを確かめる（`TestGuideListsPRStateValues` と同じ形）。
-   [ ] 文書の `wait` の呼び出しを確かめる関数を足し、`checkDocumentedReviewer` から呼ぶ。呼び出しをステップ 2-3 の形の検査に通し、各フラグがプレースホルダー（`<waiting-rows>`・`<known-threads>`・`<approved-urls>`・`<resume>`・`<posted-id>` と既存のもの）であることを確かめる（設計書 7.4）。
-   [ ] この関数のテストを、`TestCheckDocumentedReviewer` に行を足すか、同じ形の新しいテストで書く。正しい呼び出しと、プレースホルダーでない値・形の誤りの行を含める。

### フェーズ 4: 手順書の切り替え

PR-3 のマージの後、利用者が `main` から `make install-fixprguard` を実行してから始める。

#### ステップ 4-1: `runpr.md` の切り替え

-   **変更するファイル:** `.claude/commands/runpr.md`
-   [ ] 3 つの待機の場面を、設計書 6.1 の呼び出しに切り替える。間隔を置いて読み直す指示、`sleep` やタイマーで待つ指示、`TaskStop` で待ちを止める指示は書かない（要件書 AC-27）。
-   [ ] 場面 B の CI_RESUME の扱いと、保持した `ci-checks` の結果を最初の結果にする今の規則を、設計書 6.1 のとおりに書く。
-   [ ] 「Reading `pr-state`」の後に「Reading `wait`」を足す。出力の形の検査（設計書 4.3）、9 分の時間の上限（設計書 6.3）、古いツールの案内（設計書 4.2）、3 つの場面の表（設計書 6.2）、`mention` で戻った後に続けるときの判定（設計書 3.3）、`call-limit` の `last` と終了コード `0` の `last.items.list` を止まる理由として読まないこと（設計書 3.5・3.7）を書く。
-   [ ] 新しいプレースホルダー 4 つを、冒頭の展開の規則の近くに定める（設計書 6.1 の表）。`<approved-urls>` の文字の確かめと、それに当たらないときに止まることも書く。
-   [ ] 設計書 6.2 の「ほかの変える箇所」の 4 つ（冒頭の説明と繰り返すフラグの規則と `autoReview` を無視する対象、未解決のスレッドの取得、マージゲートの条件の前置き、承認の一覧）を直す。

#### ステップ 4-2: ほかの手順書と規約

-   **変更するファイル:** `.claude/commands/_context.md`、`.claude/commands/_lib/harness.md`、`.claude/commands/_lib/pr-review-escalation.md`、`docs/dev/conventions/package_reference.md`
-   [ ] `_context.md` の「Guard tool」の行に、`runpr.md` が `wait` で待つことを足す（要件書 AC-33）。
-   [ ] `_lib/harness.md` の OpenCode の規則 4 の「A time limit on one `fixprguard pr-state` call」を、`pr-state` と `wait` の呼び出しに広げる。中身は変えない（設計書 6.3）。
-   [ ] `_lib/pr-review-escalation.md` の守りの部品の一覧（`:62-69`・`:94-96`）に `wait` を足す。
-   [ ] `package_reference.md` の `internal/fixprguard` の行に、フェーズ 1 の公開の名前と、設計書への参照を足す。

#### ステップ 4-3: 呼び出し箇所のガードのテスト

-   **変更するファイル:** `internal/devguard/fixpr_docs_test.go`、`cmd/fixprguard/docs_test.go`
-   [ ] `TestFixprguardCallSites` を直す。ステップ 3 とステップ 4 の `pr-state` の場面の一覧から、待機の 3 つの場面を除く。`wait` の呼び出しを、場面ごとに、`--for` の値と始まり（`--start`）と続き（`--resume`）の 2 つの形で固定する。待機の場面に `pr-state` の読み直しの呼び出しが残っていないことは、`pr-state` の呼び出しの数の確かめで見る（設計書 7.4）。
-   [ ] `TestRunprDocContract` に、3 つの場面の「Reading `wait`」の表の `returned` の値が、その待つ対象が返しうる戻る理由の一覧（ステップ 1-2 の関数）と一致することを確かめる部分テストを足す（要件書 AC-28）。
-   [ ] `TestDocumentedInvocationsParse` の `runpr.md` の行の求めるサブコマンドに `wait` を足す。
-   [ ] 各テストの壊し方（場面の `--for` を入れ替える、続きの形を消す、表から戻る理由を 1 つ消す）で失敗することを確かめる。

#### ステップ 4-4: 要件書 AC-26 の差分の確かめ

-   **変更するファイル:** `docs/tasks/0161_runpr_wait/_checks/ac26_diff.sh`（新規）、`docs/tasks/0161_runpr_wait/03_implementation_plan.md`（7.2 の記録）
-   [ ] 7.2 の一時的なスクリプトを書き、破壊の確かめと、PR 作成の前の実行をして、記録を書く。

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   フェーズ 1 は GitHub を呼ばずにテストできる部品で、フェーズ 2 が使う。ステップ 1-5 の `JudgeWaitRound` は、ステップ 1-2〜1-4 の型と待機の状態を使う。
-   フェーズ 2 のステップ 2-3 と 2-4 は、ステップ 2-1 の切り出しとステップ 2-2 の時計を使う。
-   フェーズ 3 は、フェーズ 2 の `spec` と値の一覧の関数を読む。
-   フェーズ 4 は、利用者が PR-3 のマージの後のツールを入れ直してから始める（1.2）。

### 3.2 マイルストーン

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

-   既存のサブコマンドの出力と終了コードは、既存のテストが期待を変えずに通ることで確かめる（要件書 AC-32）。期待を変えていないことは、PR のレビューでテストの差分を読む。
-   古いツールが `wait` を拒否したときの診断は、今のツールの `TestUsageDiagnosticDetail` の「unknown_subcommand」の行と同じ形である。`wait` を持つツールの診断が必ず詳細を持つことは、`TestWaitUsageErrors` で確かめる。

---

## 5. リスク管理

| リスク | 影響 | 対策 |
|---|---|---|
| 判定の順序の誤りで、メンションの確認や止まる条件を失う | 外部の人のメンションを確かめずに進むか、止まるべき結果で待ち続ける | 判定を単独の PR（PR-2）にする。ステップ 1-5 のテストを、判定の順を入れ替える壊し方で確かめる |
| トークンの検査の抜け | 書き換えや写し間違いを受け付け、上限や待機の始まりの状態が狂う | ステップ 1-4 の `TestDecodeWaitStateRejects` と、ステップ 2-3 の `TestWaitResumeBinding` |
| 1 回の呼び出しが 9 分の時間の上限を超える | 呼び出しが失敗として扱われ、`/runpr` が止まる | 7 分 30 秒の期限と `TestWaitLimitConstants`・`TestWaitCallLimitMidRead`。7.3 で所要時間を記録する |
| `wait` の間、Herdr がワーカーを `idle` か `done` と示す | staff が待機中の pane に次のコマンドを送りうる（設計書 6.4 の前提が崩れる） | 7.3 の実地の確かめ。崩れたときは PR-4 をマージせず、決定の変更として扱う |
| 利用者がツールを入れ直す前に PR-4 の手順書を使う | 最初の `wait` の呼び出しで止まる | PR-4 の自動送信を `hold` にする。古いツールの案内（ステップ 3-1・4-1） |
| `list` の API の消費 | ほかのセッションと分け合う割り当てを使う | 設計書 1.2 の見積もりのとおり 2 分ごとにする。値は定数で、変えられる（設計書 9 章） |

スケジュールの余裕: PR-4 の実地の確かめで PR レビューの枠を 1 回使う。枠が尽きているときは、枠が戻るまで PR-4 のマージを待つ。

---

## 6. 実装チェックリスト

- [ ] フェーズ 1（ステップ 1-1〜1-5）
- [ ] フェーズ 2（ステップ 2-1〜2-4）
- [ ] フェーズ 3（ステップ 3-1〜3-2）
- [ ] 利用者が `main` から `make install-fixprguard` を実行した
- [ ] フェーズ 4（ステップ 4-1〜4-4）
- [ ] 7.3 の実地の確かめが通った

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
| AC-17 | test・manual | `cmd/fixprguard/wait_test.go::TestWaitCallLimitMidRead`、`TestWaitLimitConstants`。手順書の 9 分の時間の上限の文は PR-4 のレビューで読む |
| AC-18 | test | `cmd/fixprguard/wait_test.go::TestWaitCallLimitMidRead`（期限で切れた項目が `call-failed` などで見える） |
| AC-19 | test | `internal/fixprguard/wait_test.go::TestJudgeWaitRoundLimits`、`cmd/fixprguard/wait_test.go::TestWaitWholeLimit` |
| AC-20 | test | `internal/fixprguard/wait_test.go::TestWaitStateToken`、`cmd/fixprguard/wait_test.go::TestWaitWholeLimit`（呼び出しをまたぐ）、`TestWaitNoWrites`（記録のファイルを作らない） |
| AC-21 | test | `internal/fixprguard/wait_test.go::TestDecodeWaitStateRejects`、`cmd/fixprguard/wait_test.go::TestWaitResumeBinding`、`TestWaitUsageErrors`（始まりと続きの明示） |
| AC-22 | test・manual | `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`（場面ごとの始まりと続きの形）。始まりか続きかを決める規則と CI_RESUME の扱いの文は PR-4 のレビューで読む |
| AC-23 | test | `internal/fixprguard/wait_test.go::TestParseWaitLists`、`TestParseRequestID`、`TestJudgeWaitRoundReturns`（ID と URL のバイト列の一致だけで比べる） |
| AC-24 | manual | `runpr.md` の「Reading `wait`」の 3 つの表を、要件書 AC-25 の表と並べて読む（設計書 7.5）。7.3 の実地の確かめ |
| AC-25 | manual | AC-24 と同じ読み合わせ。上限の値は `TestJudgeWaitRoundLimits` が確かめる |
| AC-26 | diff・manual | `docs/tasks/0161_runpr_wait/_checks/ac26_diff.sh`（7.2 の記録）。出力した差分の箇所が要件書 AC-26 の一覧に当たるかは、PR-4 のレビューで読む |
| AC-27 | test・manual | `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`（待機の 3 つの場面が `wait` を呼び、`pr-state` の読み直しの呼び出しが残らない）。`sleep`・タイマー・`TaskStop` の指示がないことは PR-4 のレビューで読む |
| AC-28 | test・manual | `internal/devguard/fixpr_docs_test.go::TestRunprDocContract`（3 つの表の `returned` の値と、待つ対象が返しうる戻る理由の一覧の一致）。示さない理由で止まる文と次の手の文は PR-4 のレビューで読む |
| AC-29 | manual | `runpr.md` の「Reading `wait`」の時間の上限の文と、`_lib/harness.md` の規則 4 の文を、PR-4 のレビューで読む |
| AC-30 | diff | `internal/fixprguard/types.go` の差分の記録を読む（7.2 の差分の記録。PR-1〜PR-3 のそれぞれ） |
| AC-31 | test・manual | `cmd/fixprguard/wait_test.go::TestWaitUsageErrors`（`wait` の診断が必ず詳細を持つ）、`cmd/fixprguard/main_test.go::TestUsageDiagnosticDetail`。利用ガイドの (e) と `runpr.md` の案内の文は PR-3・PR-4 のレビューで読む |
| AC-32 | test・manual | 既存のテスト（`cmd/fixprguard/pr_state_test.go` のすべて、`main_test.go::TestStopKinds`・`TestStopOutputDetails`）が `make test` で通る。期待を変えていないことと、差分が `wait` の追加と読み取りの切り出しに限ることは、PR-1〜PR-3 のレビューで差分を読む |
| AC-33 | test・manual | `cmd/fixprguard/docs_test.go::TestGuideListsWaitValues`（5 章の値の表と 4 章のフラグの行）。節の文、1 章・7.2.4・`_context.md`・`_lib/pr-review-escalation.md`・`runpr.md` の承認の一覧は PR-3・PR-4 のレビューで読む |
| AC-34 | manual | ADR-0015 の決定 5 は、要件書の PR（#1413）で足し、そのレビューで読んだ。本書は決定 5 を変えない |
| AC-35 | manual | 設計書 5.3 の理由は、設計書の PR（#1422）のレビューで読んだ。本書は `CLAUDE.md` を変えない |
| AC-36 | test | `cmd/fixprguard/wait_test.go::TestWaitExitCodes` |
| AC-37 | test | `cmd/fixprguard/wait_test.go::TestWaitOutputHasNoBody`、`TestWaitNoWrites` |

### 7.2 一時的なスクリプトと差分の記録

`requirements_process.md` の「Temporary scripts (`_checks/`)」と「`diff` verification」に従う。

**一時的なスクリプトの記録（`ac26_diff.sh`）:**

-   **スクリプト:** `docs/tasks/0161_runpr_wait/_checks/ac26_diff.sh`。shell で書く。目的は、`.claude/commands/runpr.md` の、merge-base と比べるコミットの差分が、要件書 AC-26 の一覧の変更に限られることを確かめる材料を出すことである。確かめる AC は AC-26 である。
-   **確かめ:**
    -   `removed-calls`: 差分で消した行のうち、`fixprguard ` で始まる行（行頭の空白と `>` を除く）が、待機の 3 つの場面の `pr-state` の呼び出しだけである。
    -   `added-calls`: 差分で足した行のうち、`fixprguard ` で始まる行が、`wait` の呼び出しだけである。

    各確かめは、少なくとも 1 つの壊し方で失敗すること。確かめのほかに、上の 2 つに当たらない差分の箇所を出力する。この出力は確かめではなく、PR のレビューで読む材料である。
-   **予定の実行:**
    -   PR-4 の PR を作る前（`/runplan` が実行する）。
    -   PR のレビューの修正（`/fixpr` のラウンド）で `runpr.md` が変わったときは、その変更をコミットした後に、コミットした内容で再び実行し、記録を別のコミットにする。
-   **テスト:** コミットしない。
-   **破壊の記録:** （`/runplan` が記入する）
-   **実行の記録:** （実行した者が記入する。出力と 2 つのコミットの ID は、下の差分の記録に書く）

差分の記録（AC-26）:

-   比べるパス: `.claude/commands/runpr.md`

（`/runplan` が記入する）

**差分の記録（AC-30）:** 差分を読む形（recorded diff reading）にする。`internal/fixprguard/types.go` の差分は、どの PR でも空か、`Protocol` の行を含まない小さな差分の見込みである。PR-1・PR-2・PR-3 のそれぞれで、`/runplan` が記録する。

Diff record (AC-30):

- Compared paths: `internal/fixprguard/types.go`

（PR-1・PR-2・PR-3 で `/runplan` が記入する）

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
-   7.2 の差分の記録と、7.3 の実地の確かめの記録がある。
-   `runpr.md` の待機の 3 つの場面が `wait` を呼び、`pr-state` の読み直しの呼び出しが残っていない（ステップ 4-3 のガードのテスト）。
-   信頼しない入力の扱いの確かめ（要件書 AC-23・AC-37）が通る: `TestDecodeWaitStateRejects`、`TestWaitResumeBinding`、`TestWaitOutputHasNoBody`、`TestWaitNoWrites`、`construction_test.go` の新しい行。

---

## 9. 次のステップ

-   本書のレビューと承認の後、`/runplan 0161` で PR-1 から実装する。
-   PR-3 のマージの後、利用者が `main` から `make install-fixprguard` を実行し、PR-4 を始める。
-   PR-4 のマージの後、#1384（次の 1 手を返すサブコマンド）で、`wait` の戻る理由を使う形を検討する（設計書 9 章）。
