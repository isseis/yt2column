# 実装計画書：/runpr の状態確認を 1 回の fixprguard 呼び出しにまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-10 |
| Review date | 2026-12-10 |
| Reviewer | isseis |
| Comments | - |

---

## 1. 実装概要

### 1.1 目的

承認済みの [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、次の 3 つを実装する。

1.  `internal/fixprguard` に、比べのもとにする head の読み取り、比べのもとを渡す CI の読み取り、全体の上限の下の `list`、head の一致の判定、要求の公開の検査を足す（設計書 3.4〜3.6）。
2.  `cmd/fixprguard` に複合サブコマンド `pr-state` を足し、利用ガイドに書く（設計書 3.1〜3.3・3.5・4.1・4.2）。
3.  `runpr.md` と `fixpr.md` の状態確認を `pr-state` に切り替え、呼び出し箇所を固定するガードのテストを合わせる（設計書 4.3・6 章・7.4）。

本書の用語（複合サブコマンド、項目、確認 1 回、止まる結果、比べのもとにする head、head の一致）は要件書 6 章のとおりである。`pr-state` の引数・出力・終了コードは設計書 3 章・4 章のとおりで、本書では繰り返さない。

### 1.2 実装方針

-   **PR の分け方:** 設計書 8 章の優先順位 1〜4 を、3 つの PR に分ける（1.4 の決定 1）。

    | 本書 | 設計書 8 章 | 中身 |
    |---|---|---|
    | PR-1 | 1 | `internal/fixprguard` の新しい関数と型、そのテスト、テストの実行器の包み、`package_reference.md` の行 |
    | PR-2 | 2・3 | `cmd/fixprguard` の `pr-state`、位置引数の誤りの診断、利用ガイドの 4 章・5 章、値の表のテスト |
    | PR-3 | 4 | `runpr.md`・`fixpr.md`・`_context.md`・`_lib/` の 3 つの文書・ADR-0015 の記述の切り替え、呼び出し箇所のガードのテスト、AC-22 の差分の確かめ、実地の確かめ |

-   **ツールと手順の順序:** `fixprguard` はインストール型のツールである。PR-3 の手順書が `main` に入る前に、利用者が `pr-state` を持つツールを `main` から入れ直す必要がある（設計書 4.2・8 章）。そのため PR-3 は、PR-2 のマージの後、利用者が `make install-fixprguard` を実行してから始める（自動送信は `hold`）。PR-1 と PR-2 は手順書を変えないので、`main` の手順書は今の単独のサブコマンドのまま動き続ける。
-   **プロトコル番号:** 上げない（要件書 AC-19、設計書 4.2）。PR-2 の位置引数の誤りの診断の変更は、標準エラーの文面だけを変える。
-   **単独のサブコマンドとの共有:** 項目の読み取りは、単独のサブコマンドと同じ `internal/fixprguard` の関数を呼ぶ（設計書 1.1）。`cmd/fixprguard` の要求の組み立ては関数に切り出し、`pr-state` と単独のサブコマンドが共有する（設計書 3.1 の「値の検査の共有」）。
-   **テストの実行器:** テストの偽の `gh`（`cmdrunnertestutil.Fake`）は文脈を見ない。一方、本物の実行器は、期限の切れた文脈ではコマンドを起動しない（1.3）。上限切れのテストは、この本物の振る舞いを再現する実行器の包みを使う（ステップ 1-1）。

### 1.3 既存コード調査結果（基準コミット `d671710e`）

設計書の行番号はコミット `317bd2df` の時点のものである。`317bd2df` から `d671710e` までに、`cmd/`・`internal/`・`.claude/commands/`・`docs/dev/guides/fixprguard_guide.md` の変更はない（`git diff --stat 317bd2df d671710e -- cmd internal .claude/commands docs/dev/guides/fixprguard_guide.md` の出力が空）。そのため、設計書の行番号はそのまま使える。

-   **単独のサブコマンド（そのまま使う）:** `cmd/fixprguard/main.go` に、`head`（`:635`）、`interactionLimits`（`:655`）、`reviewState`（`:673`）、`mentions`（`:710`）、`ciChecks`（`:743`）、`list`（`:767`）がある。どれも要求をその場で組み立てる。要求の組み立てを関数に切り出す（ステップ 2-1）。
    -   `head`・`interaction-limits`・`review-state`・`mentions`・`ci-checks` は `NewGitHubWithoutReviewer` で（`head` は `main.go:639`）、`list` は `githubFor`（`main.go:605-611`。`--reviewer` から `NewGitHub`）で `GitHub` を作る。
    -   `review-state` は `--reviewer` をちょうど 1 つ受け付ける（`main.go:682-691`）。`pr-state` は、`--review PROFILE=LOGIN` を `ParseObservedBot`（`internal/fixprguard/mentions.go:37`）で読む（設計書 3.1）。
-   **要求の検査（公開にする）:** `validateMentionScanRequest`（`internal/fixprguard/mentions.go:281`）と `validateRequestTexts`（`:312`）は非公開で、`PRMentions`（`:198`）と `PRReviewState`（`internal/fixprguard/review_state.go:527-532`）の中で走る。これを `MentionScanRequest.Validate` と `ReviewStateRequest.Validate` にする（ステップ 1-2）。不正な要求を並べた今のテストは、`TestParseObservedBotAndValidation`（`mentions_test.go:697`）の `request/` の部分テストと `TestReviewStateArguments`（`review_state_test.go:748`）である。`TestPRMentionsErrors`（`mentions_test.go:509`）は、正しい要求での読み取りの失敗の表である。
-   **`head.sha` の読み取り（切り出す）:** `readHead`（`review_state.go:662-684`）は、`restGet`（`:640-657`）で `--include` 付きで読み、`head.sha` を厳格に取り出す。`head.sha` を取り出す部分だけを切り出し、`ReadBaseHead` と共有する（ステップ 1-3）。
-   **リポジトリの解決の理由:** `ciRepoErrorReason`（`internal/fixprguard/ci_checks.go:86-99`）は、`ghci.UnreadableLimit` を `limit` のまま返す。`ReadBaseHead` は、その結果の `limit` を `rejected` にまとめる（設計書 3.4。`BaseHeadFailure` は `rejected` と `call-failed` の 2 つ）。
-   **`List` の上限切れ:** `List`（`internal/fixprguard/github.go:469-499`）は、最初に `Head` を呼ぶ。権限の照会の失敗は、スレッドの判定の理由として記録される（`internal/fixprguard/trust.go:93-95`・`:139-143`）。そのため、`ListWithin` が戻りの後に期限を確かめる（ステップ 1-4）。
-   **`interaction-limits` の上限切れ:** 共有の期限を過ぎた失敗は `unverifiable`（`timeout`）になる（`internal/fixprguard/limits.go:173-188`）。
-   **構築のガード:** `internal/fixprguard/construction_test.go:17-31` の `restrictedConstructors` と `zeroLiteralAllowed` が、ゼロ値を使えない型の構築を許す関数を列挙する。ガードはメソッドを構築を許す関数として数えない（`construction_test.go:179-181` の注釈と、自己テストの `method_named_like_constructor` の行（`:324`））。そのため、`BaseHead` の値は非公開の普通の関数で作り、`ReadBaseHead` はそれを呼ぶ。欄の読み書きは `restrictedFields`（`:45` から）と `restrictedFieldOwners`（`:144-153`）で守り、許す関数の外では報告させる。ゼロ値は「拒否された比べのもと」なので、空のリテラルは許す（ステップ 1-3）。本書はこのガードで構築を守る形を採り、構築と書き込みの形ごとに自己テストの行を足す。`BaseHead` を葉のパッケージに移す形は採らない。`ReadBaseHead` が `GitHub` のメソッドで、同じパッケージの読み取りを使うためである。
-   **引数の解釈:** 知らないサブコマンドは詳細のない `errUsage` で拒否される（`cmd/fixprguard/main.go:361-364`）。位置引数の数の誤りも詳細のない `errUsage` である（`main.go:409`）。後者に詳細を付ける（ステップ 2-2）。繰り返せるフラグは `multiFlags`（`main.go:304-313`）に並ぶ。`read`・`review`・`review-request` を足す。
-   **`env`:** `env`（`main.go:251-261`）に、全体の上限の欄はない。欄を足し、`osEnv`（`main.go:273-288`）が定数の 8 分を入れる（設計書 3.5）。
-   **`specs` を一巡するテスト:** `TestGhTargetEnvRejected`（`cmd/fixprguard/main_test.go:238`）は、`specs` のうち `gh` を使うすべてのサブコマンドに行を求める。`pr-state` の行を足す（ステップ 2-3）。一方、`TestProtocolMismatch` と `TestReviewerFlag`（`main_test.go:89-110`）が使う `validArgs`（`main_test.go:30`）は、`specs` のすべての行を求めない（`relay-*` の行はない）。`TestReviewerFlag` は、`validArgs` の各行について、`--reviewer` を必ず求めるか必ず拒否するかを `parse` で確かめる。`pr-state` の `--reviewer` は `--read list` のときだけ必要で、その組み合わせは `parse` の後の形の検査が確かめるので、`pr-state` の行はこのテストに合わない。そのため `validArgs` には `pr-state` の行を足さない（ステップ 2-3）。
-   **テストの偽の `gh`:** `cmdrunnertestutil.Fake.RunInput`（`internal/cmdrunner/testutil/mocks.go:61`）は文脈を見ない。一方、本物の実行器は、`exec.CommandContext`（`internal/cmdrunner/runner.go:146`）と `runGroup` の確かめ（`:181`）により、期限の切れた文脈ではコマンドを起動せずに `ctx.Err()` を包んだ誤りを返す。設計書 3.5 の「上限を過ぎた後にまだ呼んでいない項目は `gh` を起動しない」をテストで確かめるには、この振る舞いを再現する包みが必要である（ステップ 1-1）。
-   **テストの補助（そのまま使う）:** `internal/fixprguard/test_helpers.go` の `newTestGitHub`・`headStep`・`repoStep`・`includeStep`・`permissionStep`、`cmd/fixprguard/test_helpers.go` の `newTestRun`・`args`・`ghStep`・`headStep`・`repoStep` を使う。新しい補助は、必要になった分だけ同じファイルに足す。
-   **単独のサブコマンドの既存のテスト（変えない）:** `TestInteractionLimitsRun`（`main_test.go:482`）、`TestReviewStateRun`（`:600`）、`TestMentionsRun`（`:751`）、`TestCIChecksRun`（`:841`）、`TestCIChecks`（`internal/fixprguard/ci_checks_test.go:39`）、`TestHeadRequiresSameRepository`（`internal/fixprguard/github_test.go:116`）、`TestPRMentions`（`mentions_test.go:231`）。要件書 AC-18 の確かめに使う。
-   **文書のガードのテスト（直す）:** 設計書 7.4 の表のとおりである。行番号は `d671710e` でも同じである。
    -   `internal/devguard/fixpr_docs_test.go`: `TestRunprDocContract/head_before_checkout`（`:158-172`）、`TestFixprguardCallSites`（`:283-342`）
    -   `cmd/fixprguard/docs_test.go`: `checkDocumentedReviewer`（`:279-322`）、`TestDocumentedInvocationsParse`（`:353-385`）、`TestCheckDocumentedReviewer`（`:387-421`）、`TestGuideDescribesReviewerList`（`:471-505`）
    -   `TestGuideDescribesReviewerList` は、`--reviewer` を受け付けるサブコマンドのすべてについて、ガイドの見出しに `--reviewer LOGIN ...` を求める。`pr-state` は `list` の項目のために `--reviewer` を繰り返し受け付けるので、PR-2 でガイドの `pr-state` の見出しにこれを書く。
-   **文書の呼び出しと言及:** 次の検索で、`fixprguard` を前に付けた状態確認のサブコマンドの名指しを列挙した。この検索は、バッククォートで囲んだサブコマンドの名前だけの言及（`runpr.md` のステップ 3 と 4 の head の比べなど）を拾わない。それらは、設計書 4.3・6.1 が切り替えを求める箇所として、ステップ 3-1 で直す。`rg -n 'fixprguard (head|interaction-limits|mentions|review-state|list|ci-checks)\b' .claude/commands docs/dev/guides CLAUDE.md AGENTS.md .agents`
    -   `runpr.md` のコードブロックの呼び出し: `:280`・`:305`・`:553`・`:562`・`:649`・`:733`・`:930`・`:931`・`:1147`・`:1552`・`:1576`・`:1577`・`:1641`。
    -   `runpr.md` の本文の言及: `:148`・`:153`・`:160`・`:165`・`:515`・`:568`・`:675`・`:755`・`:1024`・`:1259`・`:1593`・`:1637`・`:1697`・`:1753`。冒頭の説明（`:16-34`）とプレースホルダーの説明（`:44-63`）も、サブコマンドを名指しする。
    -   `fixpr.md`: 呼び出し `:423`・`:447`、言及 `:427`。上の検索が拾わない名前だけの言及として、最初の呼び出しを書く文（`:117-119`）と、「Authorization」の Phase 0 の読み取りの説明（`:158-163`）もある。
    -   ほかの文書: `.claude/commands/_lib/simple-process.md:399`・`:487`、`.claude/commands/_lib/pr-review-escalation.md:63-65`・`:90`（`:65` は名前だけの言及）。ADR は上の検索の範囲の外なので、`docs/dev/adr` を同じ形で別に検索した。ADR-0015 の `0015-untrusted-review-threads.md:58`・`:67`・`:147` と ADR-0013 の `0013-review-setup.md:84`・`:360` は、`/runpr` と `/fixpr` が単独のサブコマンドで読むという今の記述で、ステップ 3-3 で直す。ADR-0013 の `:273`・`:340`・`:374`・`:377` と ADR-0015 の `:164` は、サブコマンドの振る舞いや過去の経緯の記述で、単独のサブコマンドが残るので変えない。
    -   変えない文書: `CLAUDE.md:321`・`:570-572` は、`review-state` と `mentions` の読み取り（`review_state.go` と `mentions.go`）を例外として名指しする。`pr-state` の項目も同じ関数で読むので、文は正しいままである（設計書 1.2 の H-05）。`docs/dev/guides/fixprguard_guide.md` の単独のサブコマンドの例（`:96`・`:106`・`:282`・`:338`・`:437`・`:484`・`:1103`）は、単独のサブコマンドが残るので変えない（要件書 AC-18）。ただし、ガイドのうち `/runpr` と `/fixpr` の呼び出しの順序を書く文（`:84`・`:279` など）は、PR-3 で直す（ステップ 3-3）。
-   **申し送り:** `implementation_handoff.md` はない。`design_handoff.md` の H-01〜H-05 は、設計書の付録 B にすべて記録されている。

### 1.4 計画の際に決めたこと（2026-12-10）

決定 1〜3 は、選択肢と推奨を示して人に問い、どれも人が推奨のとおり選んだ。決定 3 の対象の PR は、その後の計画のレビューで細部を直した。決定 4 は人に問わずに決めた。4 つとも、このタスクの中で閉じる決定なので、ADR はない（`CLAUDE.md` の「Design decisions (ADR)」の基準で重要な決定に当たらない）。

1.  **PR を 3 つに分ける:** `internal/fixprguard`（PR-1）、`cmd/fixprguard` と利用ガイド（PR-2）、手順書の切り替え（PR-3）に分ける。
    -   理由: 信頼しない入力の新しい読み取り（`ReadBaseHead`）と head の一致の判定（PR-1）を、引数の検査・読む順序・出力・終了コード（PR-2）と分けて、それぞれ小さく見られるようにするためである。手順書の切り替えは、ツールの入れ直しの後にしかマージできないので、どの案でも別の PR にする。PR-2 の要求の組み立ての切り出し（ステップ 2-1）と位置引数の誤りの診断（ステップ 2-2）は、`pr-state` のためにだけ行う変更で、既存の単独のサブコマンドのテスト（要件書 AC-18）が守るので、`pr-state` と同じ PR に置く。
    -   採らなかった案: 2 つの PR（ツール一式と手順書）に分ける案。ツールの PR が、テストを含めて大きくなる。
2.  **AC-22 は `_checks/` のスクリプトで確かめる:** `runpr.md` と `fixpr.md` の差分は十数か所、数百行に及ぶ見込みで、`requirements_process.md` の「`diff` verification」の記録した差分を読む形（小さい差分に限る）に合わない。スクリプトは、消した `fixprguard` の行が状態確認の 6 つのサブコマンドの呼び出しだけであることと、足した `fixprguard` の行が `pr-state` の呼び出しだけであることを機械的に確かめ、残りの差分を箇所ごとに出力する。変更の種類が要件書 AC-22 の一覧に当たるかは、その出力を PR のレビューで読む（`manual`）。
    -   採らなかった案: 記録した差分を読む案。呼び出しの種類を機械的に確かめられない。
3.  **実地の確かめを入れる:** PR-3 で、入れ直した `fixprguard` の `pr-state` を、設計書 6.1 の場面ごとの項目の組で、実際の PR に対して 1 回ずつ実行し、終了コードと出力の形を記録する（7.3）。対象は、利用者が選ぶこのリポジトリの PR を 1 つとし、なければ PR-2 の PR（マージ済み）とする。fork の PR は対象にしない。PR-3 自身の PR は、記録を書く時点ではまだない。マージ済みの PR では、CI の待ちや未完了のレビューのような、開いた PR の状態は現れない。実行は読み取りだけのネットワーク操作で、実行の前に利用者の承認を求める（`CLAUDE.md` の「Tool Execution Safety」）。
    -   理由: ガードのテストは文書の呼び出しの形を、`cmd/fixprguard` のテストは偽の `gh` での振る舞いを確かめる。本物の GitHub の応答で全体の上限の中に収まることと、出力の形は、どちらのテストも確かめないためである。
    -   採らなかった案: 実地の確かめをしない案。

4.  **`package_reference.md` の `internal/fixprguard` の行は PR-1 で足す:** 設計書 8 章は、この行を優先順位 4（手順書の切り替え）に並べる。本書は、新しい公開の名前が入る PR-1 で足す。この行は手順書と違ってツールの入れ直しに依らず、PR-3 まで待つと、その間の `main` の説明が古くなるためである。これは人に問わずに、計画のレビューを受けて決めた。順序だけの変更で、設計書の決定は変えない。

### 1.5 実装の際に決めたこと

-   **読み取りの後の `ErrInvalidInput` に至る経路はない（ステップ 2-4）。** `pr-state` は、項目の関数を呼ぶ前に、単独のサブコマンドと同じ検査ですべての値を確かめる（`cmd/fixprguard/pr_state.go` の `buildPRStateRequest`）。項目の関数が `ErrInvalidInput` を返すのは、次のどれかのときだけで、どれもこの検査を通った値では起きない。
    -   `GitHub.Head`・`GitHub.CIChecks`・`GitHub.CIChecksAt` の使えない PR 番号（`internal/fixprguard/github.go:132`、`internal/fixprguard/ci_checks.go:38`、`internal/fixprguard/pr_state.go:110`）。`GitHub.List` は自分では PR 番号を確かめず、`GitHub.Head` を通る。PR 番号は `ParsePRNumber` を通ったものだけである。
    -   `GitHub.List` の信頼する名前の一覧がないこと（`internal/fixprguard/github.go:470`・`:63`）。`pr-state` は、`list` を読むときは `--reviewer` の一覧で `GitHub` を作る（`cmd/fixprguard/pr_state.go` の `prState`）。
    -   `GitHub.PRMentions` と `GitHub.PRReviewState` の `Validate`（`internal/fixprguard/mentions.go:199`、`internal/fixprguard/review_state.go:527`）。`pr-state` は同じ `Validate` を先に呼ぶ。
    -   `GitHub.CIChecks` の `ghci.ReadPR` の失敗（`internal/fixprguard/ci_checks.go:57`）。`ghci.ReadPR` が誤りを返すのは `validateRequest`（`internal/ghci/ghci.go:517`）だけで、その所有者とリポジトリの名前は、`ghci.ResolveRepo` が同じ `validOwner`・`validRepoName` で確かめた値である（`internal/ghci/ghci.go:282`）。
    -   `GitHub.CIChecks` の期待する head の形（`internal/fixprguard/ci_checks.go:41`）。`--head` の値は `ExpectedBaseHead` が同じ 40 桁の小文字の 16 進数の検査で先に確かめ、GitHub から読んだ比べのもとは `pullHeadSHA` が同じ検査を通したものだけである（`internal/fixprguard/review_state.go:700`）。

    そのため、`TestPRStateExitCodes` にこの場合の行は入れない。要件（項目の関数が `ErrInvalidInput` を返したら、ほかの結果を捨てて終了コード `2` にする）は、コードを読んで確かめる。`readPRState` はその誤りを出力の前にそのまま返し（`cmd/fixprguard/pr_state.go` の `readPRState`）、`run` は `ErrInvalidInput` を終了コード `2` にして標準出力に何も書かない。この `run` の扱いは、`TestPRStateUsageErrors` の値の誤り（`ErrInvalidInput`）の行が確かめる。

---

## 2. 実装ステップ

各ステップの完了条件は、そのステップで足すテストが通り、`make fmt`・`make test`・`make lint` が通ることである。各テストは、確かめる実装を壊して失敗することを確かめ、そのことをコミットメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。単独の 6 つのサブコマンドのテスト（1.3 と 7.1 の AC-18 の一覧）は、既存の行の期待を変えない（要件書 AC-18）。その表に確かめを足すのは、ステップ 1-2 の `Validate` だけである。`specs` を一巡するテストと文書のガードのテストには、ステップ 2-3・3-4 のとおり行を足し、直す。

### フェーズ 1: `internal/fixprguard` の判定と読み取り

#### ステップ 1-1: テストの実行器の包み

-   **変更するファイル:** `internal/cmdrunner/testutil/mocks.go`、`internal/cmdrunner/testutil/mocks_test.go`、`docs/dev/conventions/package_reference.md`（`internal/cmdrunner/testutil` の行）
-   [x] `Run` と `RunInput` の両方を包む実行器を足す（1.3 の「テストの偽の `gh`」）。期限の切れた文脈では、元の実行器を呼ばずに `ctx.Err()` を包んだ誤りを返す。期限の前は元の実行器にそのまま渡す。
-   [x] 同じ包みに、指定した回の呼び出しで文脈が終わるまで待ち、`ctx.Err()` を包んだ誤りを返す指定を持たせる。上限が実行の途中で過ぎる場合を、時計に頼らずに作るためである（ステップ 1-4・2-4）。
-   [x] `Run` と `RunInput` のそれぞれで、期限の切れた文脈では `Fake` の手順を消費しないこと、返す誤りが `errors.Is(err, context.DeadlineExceeded)` に当たること、期限の前は元の実行器に呼び出しを渡すこと、指定した回で待って文脈の誤りを返すことをテストする。
-   [x] `package_reference.md` の `internal/cmdrunner/testutil` の行に、この包みを足す。

#### ステップ 1-2: 要求の公開の検査

-   **変更するファイル:** `internal/fixprguard/mentions.go`、`internal/fixprguard/review_state.go`、`internal/fixprguard/mentions_test.go`、`internal/fixprguard/review_state_test.go`
-   [x] `validateMentionScanRequest` を `MentionScanRequest.Validate` にし、`PRMentions` はこれを呼ぶ（設計書 3.1・3.6）。
-   [x] `ReviewStateRequest.Validate` を足し、`PRReviewState` の入口の検査（`review_state.go:527-532`）をこれに置き換える。
-   [x] 公開した検査が、読み取りの関数と同じ値を拒否することを、既存の表のテストで確かめる。`TestParseObservedBotAndValidation`（`mentions_test.go:697`）の `request/` の部分テストと `TestReviewStateArguments`（`review_state_test.go:748`）の各行で、読み取りの関数に加えて `Validate` も `ErrInvalidInput` を返すことを確かめる。どちらも不正な要求の表である。新しい表は作らない。

#### ステップ 1-3: 比べのもとにする head（`BaseHead`・`ExpectedBaseHead`・`ReadBaseHead`）

-   **変更するファイル:** `internal/fixprguard/pr_state.go`（新規）、`internal/fixprguard/pr_state_test.go`（新規）、`internal/fixprguard/review_state.go`、`internal/fixprguard/construction_test.go`
-   [x] `readHead` から `head.sha` を取り出す処理を関数に切り出し、`readHead` と `ReadBaseHead` が共有する（設計書 3.4）。`readHead` の振る舞い（`--include` と `Date` ヘッダの読み取りを含む）は変えない。`TestReviewStateDateHeader`（`review_state_test.go:1048`）・`TestReviewStateReadBounds`（`:552`）・`TestReviewStateUnreadable`（`:397`）が通ることを、このステップの完了条件に含める。
-   [x] `BaseHeadFailure`・`BaseHead`・`ExpectedBaseHead`・`GitHub.ReadBaseHead` を足す（設計書 3.4・3.6）。`BaseHead` の値は、非公開の普通の関数（成功と失敗の 2 つ）でだけ作り、`ReadBaseHead` と `ExpectedBaseHead` はそれを呼ぶ。1.3 の「構築のガード」のとおり、ガードがメソッドを構築を許す関数として数えないためである。外から見て `BaseHead` を作るのが `ExpectedBaseHead` と `ReadBaseHead` だけであることは、設計書 3.6 のとおりである。
-   [x] `ReadBaseHead` は、リポジトリを `ghci.ResolveRepo` で求める。その呼び出しには、`CIChecks` と同じ `githubTimeout` の時間の上限を付ける。失敗の理由は 1.3 のとおり `call-failed` か `rejected` に対応させる。`pulls/<n>` の応答が出力の上限を超えた誤り（`cmdrunner.ErrOutputTooLarge`）は、`rejected` にする。設計書 3.4 が大きさの上限を拒否に入れ、`BaseHeadFailure` が 2 つの値しか持たないためである（`readHead` はこれを `limit` にするが、その対応は使わない）。
-   [x] 構築のガードに `BaseHead` を足す。`restrictedConstructors` に `BaseHead` と非公開の 2 つの関数を、`zeroLiteralAllowed` に `BaseHead` を足す。欄の名前は、パッケージの中でほかの名前と重ならないものにし、`restrictedFields` に読み書きを許す関数とともに足して、`restrictedFieldOwners` に `BaseHead` を足す。
-   [x] ガードの自己テストに、`BaseHead` について、許す関数での構築（報告なし）、メソッドの中のリテラル、ほかの関数のリテラル、`new`、`var` の宣言、ほかの関数での欄の書き込みと読み取り、同じ名前の欄を持つ構造体の行を足す（報告あり）。
-   [x] `ReadBaseHead` を、設計書 7.3 の「比べのもとにする head の応答」の場合でテストする。リポジトリの解決の失敗の理由ごとの対応（`call`・`rejected`・`limit`・時間の上限）と、応答の大きさの上限ちょうどと 1 バイト超えの行も入れる。`ExpectedBaseHead` が 40 桁の小文字の 16 進数でない値を `ErrInvalidInput` にすることもテストする。

#### ステップ 1-4: `CIChecksAt`・`ListWithin`

-   **変更するファイル:** `internal/fixprguard/pr_state.go`、`internal/fixprguard/pr_state_test.go`
-   [x] `GitHub.CIChecksAt` を足す（設計書 3.4 の「`ci-checks` の扱い」）。比べのもとがないときは `gh` を呼ばず、失敗の種類に応じた `unreadable` を返す。
-   [x] `GitHub.ListWithin` を足す（設計書 3.5 の `list`）。
-   [x] `CIChecksAt` を、設計書 7.1 のとおりテストする。比べのもとがない場合は、偽の `gh` に手順を 1 つも渡さずに呼び、呼び出しがないことを確かめる。
-   [x] `ListWithin` を、3 つの場合でテストする。期限がない場合は `List` の結果をそのまま返す。`List` 自身が止まる場合（`thread-cap` など）は、その結果を保つ。権限の照会の途中で期限を過ぎる場合は、ステップ 1-1 の待つ指定で作り、上限切れの結果を返す。

#### ステップ 1-5: head の一致の判定

-   **変更するファイル:** `internal/fixprguard/pr_state.go`、`internal/fixprguard/pr_state_test.go`
-   [x] `HeadMatchResult`・`HeadMatchReason`・`HeadMatch`・`HeadMatchInput`・`JudgeHeadMatch` を足す（設計書 3.4・3.6）。列挙は `MarshalText` で文字列にし、値の一覧を返す `HeadMatchResults()`・`HeadMatchReasons()` を持たせる（設計書 3.6 の末尾）。
-   [x] `JudgeHeadMatch` を、設計書 7.1 の場合を含む表のテストで確かめる。規則ごとに、その規則だけが当たる入力にする。
-   [x] 2 つの列挙の `MarshalText` が範囲の外の値を誤りにすることを、`TestReviewStateEnumsRejectOutsideValues` と同じ形でテストする。

#### ステップ 1-6: 全体の上限を過ぎたときの結果と、パッケージの説明

-   **変更するファイル:** `internal/fixprguard/pr_state_test.go`、`docs/dev/conventions/package_reference.md`
-   [x] 期限の切れた文脈で、7 つの関数（`Head`・`InteractionLimits`・`PRMentions`・`PRReviewState`・`ListWithin`・`CIChecks`・`ReadBaseHead`）を、ステップ 1-1 の包みを通して呼び、どれも `gh` を起動しないことを確かめる（要件書 AC-23）。7 つのどれについても、上限切れの結果（設計書 3.5）を確かめる。既存のテスト（`limits_test.go:95`・`mentions_test.go:686`・`review_state_test.go:638`・`ci_checks_test.go:276`）は、応答を返した後に期限に気づく経路を確かめており、`gh` を起動しない経路の結果は確かめていないためである。
-   [x] `package_reference.md` の `internal/fixprguard` の行に、新しい公開の名前（`GitHub.ReadBaseHead`（`BaseHead`・`ExpectedBaseHead`）、`GitHub.CIChecksAt`、`GitHub.ListWithin`、`JudgeHeadMatch`（`HeadMatch`・`HeadMatchInput`）、`MentionScanRequest.Validate`、`ReviewStateRequest.Validate`）と、設計書 3.4〜3.6 への参照を足す（1.4 の決定 4）。

### PR-1 作成ポイント: fixprguard base head, head match, and deadline reads

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6

**推奨タイトル**: `feat(0158): fixprguard に比べのもとにする head の読み取りと head の一致の判定を足す`

**レビュー観点**: `ReadBaseHead` が信頼しない応答を厳格に扱い、本文を漏らさず、出力の上限超えを `readHead` と違って `rejected` にしているか / `BaseHead` の構築と欄の読み書きを構築のガードが形ごとに報告するか / `JudgeHeadMatch` の 4 つの規則が設計書 3.4 のとおりで、`readHead` の切り出しの後も単独の `review-state` が変わらないか / テストの実行器の包みが、本物の実行器の期限の切れた文脈での振る舞いを再現しているか

**実装モデル要件**: high

**判定理由**: ステップ 1-3 の `ReadBaseHead` は信頼しない GitHub の応答の新しい読み取りで、ステップ 1-5 の `JudgeHeadMatch` は `/runpr` がレビューと CI の結果を今の head のものとして使うかを決める（`mkplan.md` の panel mode の security-gate の trigger）。軽いモデルでは、失敗の理由の対応の取り違え、構築のガードの形の漏れ、誤った `agreed` が起こりやすく、古いレビューや CI の結果のまま `/runpr` が進んでしまう

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1402
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: `pr-state` サブコマンドと利用ガイド

#### ステップ 2-1: 単独のサブコマンドの要求の組み立てを切り出す

-   **変更するファイル:** `cmd/fixprguard/main.go`
-   [x] 単独のサブコマンドの要求の組み立てを、GitHub を呼ばない関数に切り出す（設計書 3.1 の「値の検査の共有」）。切り出す単位は、それぞれの文法で読んだ後の値（PR、プロファイル、レビュアー、依頼の文、観測済みのボット）から要求（`ReviewStateRequest`・`MentionScanRequest`・`CIChecksRequest`）を組み立てる関数である。単独のサブコマンドと `pr-state` は、自分の文法でフラグを読んだ後に、これを呼ぶ。
-   [x] 単独のサブコマンドの既存のテスト（1.3 の一覧）が通ることを、このステップの完了条件に含める。

#### ステップ 2-2: 位置引数の誤りの診断に詳細を付ける

-   **変更するファイル:** `cmd/fixprguard/main.go`、`cmd/fixprguard/main_test.go`
-   [x] `readPositional` の数の誤り（`main.go:409`）に詳細を付ける（設計書 4.2）。終了コードと標準出力は変えない。
-   [x] `TestUsageDiagnosticDetail` を足す（要件書 AC-19）。位置引数を取るサブコマンドのそれぞれで、数の誤りの診断が詳細のない `usage` の 1 行でないことを確かめる。詳細のない 1 行（`fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)`）は、引数のない呼び出しと知らないサブコマンドでだけ出ることを確かめる。

#### ステップ 2-3: `pr-state` の引数の検査

-   **変更するファイル:** `cmd/fixprguard/pr_state.go`（新規）、`cmd/fixprguard/pr_state_test.go`（新規）、`cmd/fixprguard/main.go`、`cmd/fixprguard/main_test.go`、`docs/dev/guides/fixprguard_guide.md`
-   [x] `pr-state` の `spec`、フラグ `read`・`review`・`review-request`（`multiFlags` に足す）、項目の列挙 `prStateItem` と `prStateItems()` を足す（設計書 3.1・3.6）。`prStateItem` の `MarshalText` が範囲の外の値を誤りにすることもテストする。
-   [x] 引数の検査と要求の組み立てを、GitHub を呼ばない 1 つの関数にまとめ、形の検査と値の解析の 2 つに分ける（設計書 3.1 の「GitHub を呼ぶ前にすべて検査する」）。形の検査は、PR-3 のガードのテストが文書の呼び出しに使うので、関数として呼べるようにする。
-   [x] `GitHub` は 1 つ作る。`--read list` があるときは `--reviewer` から `NewGitHub` で、ないときは `NewGitHubWithoutReviewer` で作る（1.3）。
-   [x] `TestPRStateUsage` を足す（要件書 AC-03）。形の検査が `--read` の順によらず読む順で項目を返すことと、1 つのプロファイルの複数の `--review-request` の文面が、その `review-state` の 1 つの行に与えた順で入ることを確かめる。受け付けるほかの組み合わせ（複数の `--review` と、`--head` と `--read review-state` の組）は、`TestPRStateMatchesStandalone`（2 つの行の `review-state`）と `TestPRStateBaseHead`（`given_head`）が通しで確かめる。
-   [x] `TestPRStateUsageErrors` を足す（要件書 AC-04）。設計書 3.1 の使い方の誤りのそれぞれで、終了コード `2`、標準出力が空、`gh` の呼び出しが 0 回であること、標準エラーが詳細のない `usage` の 1 行でないこと（要件書 AC-19）を確かめる。
-   [x] `TestGhTargetEnvRejected` の `lines` に `pr-state` の行を足す。`validArgs` には足さない（1.3）。`TestReviewerFlag` と `TestProtocolMismatch` は変えない（要件書 AC-18）。`pr-state` の `--protocol` の不一致は、`TestPRStateUsageErrors` の使い方の誤りの 1 つとして確かめる。
-   [x] 利用ガイドの 5 章に、`pr-state` の節の見出しだけを足す。見出しは `--reviewer LOGIN ...` を含む形にする。`TestGuideDescribesReviewerList`（`cmd/fixprguard/docs_test.go:471-505`）が、`--reviewer` を受け付けるサブコマンドのすべてに見出しを求めるためである（1.3）。節の中身はステップ 2-5 で書く。

#### ステップ 2-4: `pr-state` の読み取り・出力・終了コード

-   **変更するファイル:** `cmd/fixprguard/pr_state.go`、`cmd/fixprguard/pr_state_test.go`、`cmd/fixprguard/main.go`、`cmd/fixprguard/test_helpers.go`
-   [x] `env` に全体の上限の欄を足し、`osEnv` は定数の 8 分を入れる。テストの `newTestRun` は短い値を入れられるようにする（設計書 3.5）。
-   [x] 設計書 3.5 の順序で項目を読み、3.3 の出力と 4.1 の終了コード・標準エラーの診断を組み立てる。`head` の止まる結果、項目の関数が返す `ErrInvalidInput`、出力を書けないときの扱いは、設計書 3.3・3.5・4.1 のとおりにする。
-   [x] 設計書 7.2 と 7.3 の `pr-state` のテストを足す。単独との一致は、同じ偽の `gh` の応答で単独のサブコマンドを実行し、その標準出力と `items` の項目を JSON の値として比べる（`TestPRStateMatchesStandalone`）。そのほかのテストの名前は 7.1 の表のとおりである。
-   [x] `TestPRStateItemFailureIsolated` で、1 つの項目が読めない・止まる結果でも、ほかの項目の結果が単独と同じであることを確かめる（要件書 AC-06）。
-   [x] `TestPRStateExitCodes` に、次の場合を入れる（要件書 AC-16・AC-17）。終了コード `0` では、項目が読めない場合。終了コード `1` では、`list` の止まる結果。`head` の止まる結果（`cross-repository` と `response-rejected`）の終了コード `1` と診断は、同じ場面を作る `TestPRStateHeadStop` で、上限切れの止まる結果（終了コード `1` と ` (timed out)` の診断）は `TestPRStateDeadline` で確かめる。終了コード `2` では、読み取りの後に項目の関数が `ErrInvalidInput` を返した場合。このほか、出力を書けない場合も入れる。読み取りの後の `ErrInvalidInput` に至る経路がないときは、その理由を `file:line` とともに 1.5 に記録し、要件の確かめ方を書く。
-   [x] `TestPRStateDeadline` は、ステップ 1-1 の待つ指定で、上限の前に読み終えた項目と、上限の後の項目を 1 つずつ以上作る。前の項目は結果を保ち、後の項目は `gh` を起動しないことを確かめる（要件書 AC-23）。
-   [x] `TestPRStateBaseHead` の `differed` の場合で、偽の `gh` に手順を余分に渡さずに、読み直さないことを確かめる（要件書 AC-13）。
-   [x] `TestPRStateOutputHasNoBody` は、本文・`title`・`details_url` に加えて、偽の `gh` の `*cmdrunner.ExitError` の標準エラーにも目印を入れ、終了コード `1` と `2` の診断の両方で、目印が標準出力にも標準エラーにも出ないことを確かめる（要件書 AC-07）。

#### ステップ 2-5: 利用ガイドと値の表のテスト

-   **変更するファイル:** `docs/dev/guides/fixprguard_guide.md`、`cmd/fixprguard/docs_test.go`
-   [x] 4 章の共通の約束の表に、`pr-state` が受け付けるフラグ（`--read`・`--review`・`--review-request`）を足す（要件書 AC-24）。終了コードの表に、終了コード `1` の `pr-state` の出力（設計書 4.1）を足す。既存の行のうち、`pr-state` も受け付けるフラグ（`--reviewer`・`--observed-bot`・`--request`・`--head`）、`[PR]`、フラグの位置（繰り返せるフラグの一覧）の行に、`pr-state` を書き足す。終了コード `2` の古いツールの手がかり（設計書 4.2 の (c)・(d)）に (d) を足し、(c) の文を直す。
-   [x] 5 章の `pr-state` の節（ステップ 2-3 の見出し）に、項目と指定のしかた、出力、head の一致の結果、読む順序、全体の上限、終了コード、副作用を書く（要件書 AC-24）。
-   [x] `TestGuideListsPRStateValues` を足す。`TestGuideListsCIChecksValues`（`docs_test.go:194`）と同じ形で、ガイドの `pr-state` の節の値の表（項目の名前、`headMatch` の `result` と `reason`）を `prStateItems()`・`HeadMatchResults()`・`HeadMatchReasons()` と照らす（設計書 7.4 の末尾）。4 章の表の `pr-state` のフラグも、`specs` の `pr-state` のフラグと照らす。

### PR-2 作成ポイント: pr-state subcommand and guide

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5

**推奨タイトル**: `feat(0158): fixprguard に状態をまとめて読む pr-state サブコマンドを足す`

**レビュー観点**: `head` が止まったときにほかの項目と比べのもとを読まない順序と、終了コード `0`・`1`・`2` の分け方 / 出力と標準エラーに本文と外部のコマンドの標準エラーを出さないこと、上限が実行の途中で過ぎたときの項目の結果 / 単独のサブコマンドとの結果の一致と、単独のサブコマンドの振る舞いを変えないこと / 使い方の誤りの診断と古いツールの手がかり

**実装モデル要件**: high

**判定理由**: ステップ 2-4 は信頼境界のガードの入口で、fork の PR で止まる順序と終了コードを新しく決める（`mkplan.md` の panel mode の security-gate の trigger）。軽いモデルでは、止まるべき場面でほかの項目を読む、終了コードを取り違えるといった誤りが、`/runpr` の守りをそのまま弱める

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1406
- [x] PR がマージされた
- [x] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 3: 手順書の切り替え

このフェーズは、PR-2 のマージの後、利用者が `main` から `make install-fixprguard` を実行してから始める（1.2）。

-   ステップ 3-1・3-2・3-4 は、1 つのコミットの単位にする。ステップ 3-1 で `runpr.md` を書き換えた時点で、今の呼び出し箇所のガードのテスト（1.3）が失敗するためである。この 3 つのステップの完了条件（`make test` が通ること）は、ステップ 3-4 の終わりにまとめて確かめ、途中の状態はコミットしない。ステップ 3-3 は、同じコミットに含めるか、ステップ 3-4 の後に別のコミットにする。

#### ステップ 3-1: `runpr.md` の切り替え

-   **変更するファイル:** `.claude/commands/runpr.md`
-   [x] 書き換える前に、入っている `fixprguard` が `pr-state` を知っていることを確かめる。引数のない `fixprguard pr-state` を実行し、終了コード `2` で、詳細の付いた診断が出ることを確かめる（ネットワークを使わない）。詳細のない `usage` の 1 行なら古いツールなので、ここで止めて、利用者に入れ直しを頼む。あわせて、`go version -m` で入っている `fixprguard` の `vcs.revision` を読み、それが PR-2 のマージの commit を含む `main` の commit であること（`git merge-base --is-ancestor`）を確かめる。確かめられないときも止めて、利用者に `main` からの入れ直しを頼む。
-   [x] 1.3 のコードブロックの呼び出しを、設計書 6.1 の表の場面ごとの項目の組の `pr-state` に置き換える。設計書 6.1 が呼び出しを置く場面のうち、今は本文だけで読む箇所（`runpr.md:755` のマージの前の条件の読み直しと `:1753` の記録の commit の後の `list`）と、もう一方の行の読み直し（設計書 6.1 の表の下）も、コードブロックの `pr-state` の呼び出しとして書く。ステップ 3-4 の期待する集まりは、これらのコードブロックの呼び出しを数える。値のフラグは設計書 3.2 のプレースホルダーで書く。すべての呼び出しに 9 分の時間の上限を付けることも書く（設計書 3.5）。
-   [x] 出力の読み方を、設計書 4.3 のとおりに書く（出力の形の確かめ、項目の結果を読む位置、規則を当てる順序、`headMatch` の表）。`runpr.md` のステップ 3 の到着時の流れは設計書 6.2 のとおりに、`runpr.md` のステップ 3 と 4 の head の比べ（`runpr.md:565-567`、`:948-979`）は設計書 4.3 のとおり `headMatch` で書く。ステップ 3 の比べは、メンションと `review-state` の止まる規則と再試行の規則の後に移す。ステップ 1 の `pr-state` は `headMatch` を持たないので、ステップ 1 には head の比べを書かない。
-   [x] `runpr.md` のステップ 1 に、終了コード `2` の古いツールの案内を書く（設計書 4.2）。
-   [x] 単独のサブコマンドの出力や規則を名指しする本文を、`pr-state` の出力の項目から読む形に書き換える。対象は 1.3 の検索で見つけた言及と、設計書 4.3・6.1 が切り替えを求める箇所である。冒頭の説明、プレースホルダーの説明（`<review>`・`"<review-request>"` を足す。設計書 3.2）、「Authorization」の段落（`pr-state` を名指しする。要件書 AC-25）も直す。
-   [x] 要件書 AC-22 の一覧に当たらない変更をしない。

#### ステップ 3-2: `fixpr.md` の Phase 0 の切り替え

-   **変更するファイル:** `.claude/commands/fixpr.md`
-   [x] 設計書 6.3 のとおり、`_context.md` の「PR reviewers」の表を読む手順を interaction limits の確認の前に移し、`--read interaction-limits --read mentions` の `pr-state` を 1 回呼ぶ。結果の読み方、時間の上限、古いツールの案内も、設計書 6.3 のとおりに書く。
-   [x] `fixpr.md:427` の言及を書き換える。最初の呼び出しを書く文（`:117-119`。直接実行の Phase 0 の最初の呼び出しは `pr-state` になる）と、「Authorization」の Phase 0 の読み取りの説明（`:158-163`。`pr-state` を名指しする）も直す（1.3）。

#### ステップ 3-3: ほかの文書

-   **変更するファイル:** `.claude/commands/_context.md`、`.claude/commands/_lib/harness.md`、`.claude/commands/_lib/simple-process.md`、`.claude/commands/_lib/pr-review-escalation.md`、`docs/dev/adr/0015-untrusted-review-threads.md`、`docs/dev/adr/0013-review-setup.md`、`docs/dev/guides/fixprguard_guide.md`
-   [x] `_context.md` の「Guard tool」の行に `pr-state` を名指しする（要件書 AC-25）。
-   [x] `_lib/harness.md` の OpenCode の規則 4 に、1 つのコマンドの時間の上限の付け方を足す（設計書 3.5 の OpenCode の項目。適用は `pr-state` の呼び出しに限る）。
-   [x] `_lib/simple-process.md:399`・`:487` と `_lib/pr-review-escalation.md:63-65`・`:90` を、設計書 6.1 の「ほかの文書の名指し」のとおりに直す。`:65` の `review-state` の `head` との比べは、`headMatch` での比べにする（設計書 4.3）。
-   [x] ADR-0015 の「`interaction limits` とメンション検査」の項目（`0015-untrusted-review-threads.md:58`）、決定 1 の「選んだもの」（`:67`）、結果の項目（`:147`）は、`/runpr` と `/fixpr` が単独のサブコマンドで読むと書く。ADR-0013 の `0013-review-setup.md:84` も、`/runpr` の CI の待機を `fixprguard ci-checks` で読むと書き、`:360` も `/runpr` のステップ 3 の `fixprguard list` を名指しする。どれも `pr-state` の項目で読む形に直し、「正本」の手順書の位置を直す。名指しするサブコマンドは決定の一部なので、`docs/dev/conventions/adr.md` の「Editorial corrections」に従い、決定の変更として扱う。変更は `adr.md` の決定の変更の規則（基準より前の ADR では、背景の「決めることと選択肢」の項目、決定の小見出し、採らなかった案の `（決定 N）` の小見出しを足す）に従い、それぞれの ADR の経緯に、ADR-0015 の決定 4 に合わせて読み方を変えた項目を足す。PR-3 のレビューとマージが、この変更を承認する。
-   [x] `docs/dev/guides/fixprguard_guide.md` のうち、`/runpr` と `/fixpr` の呼び出しの順序を書く文（4 章の終了コード `2` の行の「最初の呼び出し」、5 章の `interaction-limits` の節の、`/runpr` と `/fixpr` のどこで呼ぶかの文など）を、`pr-state` の呼び出しに直す。PR-2 では、`main` の手順書がまだ単独のサブコマンドで呼ぶので直さない。

#### ステップ 3-4: 呼び出し箇所のガードのテスト

-   **変更するファイル:** `internal/devguard/fixpr_docs_test.go`、`cmd/fixprguard/docs_test.go`
-   [x] 設計書 7.4 の表の 5 行のとおりに直す。`TestFixprguardCallSites` は、`pr-state` の呼び出しを 1 つずつ数え、ステップ（`fixpr.md` は Phase 0）ごとに、呼び出しの `--read` の組の集まりを、同じ組が何回あるかも含めて、期待する集まりと比べる。期待する集まりは次のように作る。設計書 6.1 の場面（表の行と、表の下に書かれた場面。たとえば、もう一方の行の結果を読み直す場面）を、`runpr.md` がその場面を置くステップに割り当て、呼び出しの箇所ごとに数える。`runpr.md` と `fixpr.md` のコードブロックに単独の 6 つのサブコマンドの呼び出しがないことも確かめる。
-   [x] `TestDocumentedInvocationsParse` は、`pr-state` の呼び出しをステップ 2-3 の形の検査に通す。
-   [x] `checkDocumentedReviewer` に `pr-state` の規則を足す。値のフラグは、その項目を読む呼び出しにだけ現れる。`--reviewer` は `--read list` のときちょうど 1 つ `<reviewer>` で、`--observed-bot`・`--request`・`--review`・`--review-request` は、それぞれちょうど 1 つ、設計書 3.2 のプレースホルダーで書く。`TestCheckDocumentedReviewer` に、`list` のない呼び出しの `--reviewer` なし（通る）と、`--read list` のない `--reviewer`（誤り）の行を足す。
-   [x] 直した `TestFixprguardCallSites` が、場面の呼び出しから項目を 1 つ消した文書、場面の呼び出しを 2 つに分けた文書、単独のサブコマンドの呼び出しを 1 つ残した文書で失敗することを確かめる。

#### ステップ 3-5: AC-22 の差分の確かめと実地の確かめ

-   **変更するファイル:** `docs/tasks/0158_runpr_state_batch/_checks/ac22_diff.sh`（新規）、`docs/tasks/0158_runpr_state_batch/03_implementation_plan.md`（7.2・7.3 の記録）
-   [x] 7.2 の一時的なスクリプトを書き、破壊の確かめと、PR 作成の前の実行をして、記録を書く。
-   [x] 利用者の承認を得て、7.3 の実地の確かめを実行し、記録を書く。

### PR-3 作成ポイント: switch runpr and fixpr to pr-state

**対象ステップ**: 3-1 / 3-2 / 3-3 / 3-4 / 3-5

**推奨タイトル**: `feat(0158): runpr と fixpr の状態確認を pr-state の 1 回の呼び出しに切り替える`

**レビュー観点**: 場面ごとの `--read` の組が設計書 6.1 と一致し、止まる規則の順序が変わらないこと、ガードのテストがステップ 3-4 の 3 つの壊し方で失敗すること / `headMatch` での head の比べ、古いツールの案内、`_lib/harness.md` の時間の上限の規則、ADR-0015 の記述 / 差分が要件書 AC-22 の一覧の変更に限られること（7.2 の出力）と、実地の確かめの記録

**実装モデル要件**: high

**判定理由**: ステップ 3-1・3-2 は、守りの手順を、ツールの入れ直しを前提に移す（`mkplan.md` の panel mode の migration の trigger）。軽いモデルでは、止まる規則の抜けや順序の入れ替わりを、文書のガードのテストが見ない文の中に持ち込みやすい

**自動送信**: hold

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1407
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   フェーズ 1 → フェーズ 2 → フェーズ 3 の順に実装する。フェーズ 2 はフェーズ 1 の関数を呼ぶ。フェーズ 3 のガードのテストは、フェーズ 2 の形の検査を呼ぶ。
-   フェーズ 3 の前に、利用者が `main` から `fixprguard` を入れ直す（1.2）。
-   ステップ 1-1 の包みは、ステップ 1-4・1-6・2-4 のテストが使うので、フェーズ 1 の最初に置く。

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6 | `internal/fixprguard` の比べのもとにする head・`CIChecksAt`・`ListWithin`・head の一致の判定・公開の検査、テストの実行器の包み、`package_reference.md` の行 | high | auto |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 | `cmd/fixprguard` の `pr-state`、位置引数の誤りの診断、利用ガイドと値の表のテスト | high | auto |
| PR-3 | 3-1 / 3-2 / 3-3 / 3-4 / 3-5 | `runpr.md`・`fixpr.md` とほかの文書の切り替え、呼び出し箇所のガードのテスト、AC-22 の差分の確かめ、実地の確かめ | high | hold |

PR-3 の自動送信が `hold` なのは、PR-2 のマージと PR-3 の `/runplan` の間に、利用者がツールを入れ直す作業があるためである（1.2）。

### 3.3 マイルストーン

| マイルストーン | 成果物 |
|---|---|
| M1 | `internal/fixprguard` の新しい関数とテストが `main` に入る |
| M2 | `pr-state` と利用ガイドが `main` に入り、利用者がツールを入れ直す |
| M3 | `runpr.md` と `fixpr.md` が `pr-state` で状態を読む形で `main` に入る |

---

## 4. テスト戦略

### 4.1 単体テスト

-   `internal/fixprguard`: 設計書 7.1 と 7.3 の「比べのもとにする head の応答」（ステップ 1-2〜1-6）。
-   `internal/cmdrunner/testutil`: 包みの振る舞い（ステップ 1-1）。

### 4.2 結合テスト

-   `cmd/fixprguard`: 偽の `gh` で `run` を通す `pr-state` のテスト（設計書 7.2・7.3。ステップ 2-3・2-4）。単独のサブコマンドとの一致は、同じ応答で両方を実行して比べる。
-   実地の確かめ（7.3。ステップ 3-5）。本物の GitHub に対して、場面ごとの項目の組を 1 回ずつ実行する。

### 4.3 文書のガードのテスト

-   利用ガイドの値の表とコードの一覧の照合（ステップ 2-5）。
-   呼び出し箇所の固定（ステップ 3-4）。信頼境界のコマンドを固定するテストで、`CLAUDE.md` の「Document tests」の例外に当たる。
-   文の意味は確かめない。利用ガイドの文、手順書の読み方の文、ADR は、PR のレビューで読む（`manual`）。
-   手順書の 9 分の時間の上限とコードの 8 分の定数の関係、手順書が引用する古いツールの診断の 1 行とコードの診断の一致は、テストにしない。どちらも食い違ったときは、`/runpr` と `/fixpr` が失敗として止まる側に倒れ、害が小さい。値の書き方がハーネスごとに異なり、確かめる手間に見合わないためでもある（`CLAUDE.md` の「Document tests」）。

### 4.4 互換性

-   単独の 6 つのサブコマンドの既存のテストは、既存の行の期待を変えずに通る（要件書 AC-18）。その表に確かめを足すのは、ステップ 1-2 の `Validate` だけである。ステップ 1-3 とステップ 2-1 の切り出しの後も通ることを、それぞれの完了条件に含める。
-   プロトコル番号は変えない。PR-1・PR-2 の後も、`main` の手順書は単独のサブコマンドで動く。

---

## 5. リスク管理

| リスク | 対策 |
|---|---|
| 利用者がツールを入れ直す前に PR-3 がマージされ、古いツールの `/runpr` が最初の呼び出しで止まる | PR-3 の自動送信を `hold` にし、フェーズ 3 の冒頭に入れ直しを書く（1.2）。止まっても、手順書が古いツールとして案内する（ステップ 3-1） |
| `pr-state` のブランチからツールを入れてしまい、`main` に入った後の取り決めと食い違う | `main` に入っていないブランチからツールを入れない（設計書 5.2 の残る危険）。PR-3 の実地の確かめは、`main` から入れ直したツールで行う |
| `runpr.md` の書き換えが、要件書 AC-22 の一覧にない振る舞いの変更を含む | 7.2 のスクリプトで消した呼び出しと足した呼び出しの種類を機械的に確かめ、残りの差分を箇所ごとに出力して、PR のレビューで読む |
| 全体の上限 8 分が、本物の GitHub で足りない。または実地の確かめで `pr-state` の欠陥が見つかる | 実地の確かめ（7.3）で所要時間と出力の形を記録する。通らなければ PR-3 を止め、ツールを直す PR をプロトコル番号を上げて作り（`CLAUDE.md` の「Protocol numbers」）、利用者が `main` から入れ直した後に PR-3 を続ける。PR-3 のブランチは `main` をマージで取り込み、`pr-state` の呼び出しの `--protocol` を合わせる。上限の変更は決定の変更として扱う |
| 単独のサブコマンドの切り出し（ステップ 2-1）で、単独の振る舞いが変わる | 既存の単独のテストを変えずに通す（4.4） |
| PR-3 の `/runpr` が、PR-3 のブランチの新しい `runpr.md` で動き、その欠陥で PR-3 自身のマージが進まない | 欠陥を PR-3 の中で直す。直せないときは、手で状態を確かめた後に `/mergepr` でマージする |
| 入れ子の出力の止まる結果を、軽いモデルの呼び出し側が読み落とす | 設計書 5.2 の残る危険として受け入れる。止まるべき項目をツールが列挙する形は #1384 で検討する |

---

## 6. 実装チェックリスト

-   [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 1-6）
-   [x] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5）
-   [x] 利用者が `main` から `fixprguard` を入れ直した
-   [x] PR-3 マージ済み（対象ステップ: 3-1 / 3-2 / 3-3 / 3-4 / 3-5）

---

## 7. 受け入れ基準の検証

### 7.1 検証の表

テストの名前は予定の名前で、実装のときに変えたら、この表を同じコミットで直す。

| AC | 種類 | 検証 |
|---|---|---|
| AC-01 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateMatchesStandalone`（6 項目を指定した出力が `protocol` と各項目を持つ 1 行の JSON） |
| AC-02 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateReadsOnlyRequestedItems`（偽の `gh` が、指定しない項目の呼び出しを受けない） |
| AC-03 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateUsage`（`--read` の順と、1 つの行の複数の `--review-request`）、`TestPRStateMatchesStandalone`（2 つの行の `review-state`）、`TestPRStateBaseHead`（`given_head`。`--head` と `--read review-state` の組）、`internal/fixprguard` の `TestParseObservedBotAndValidation`（`request/`）・`TestReviewStateArguments`（`Validate` の確かめ） |
| AC-04 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateUsageErrors` |
| AC-05 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateMatchesStandalone`、`TestPRStateBaseHead`（`ci-checks` に期待する head を渡したときの単独との一致） |
| AC-06 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateMatchesStandalone`（読めない結果と止まる結果を含む）、`TestPRStateItemFailureIsolated`、`internal/fixprguard/pr_state_test.go::TestDeadlineResults`、`TestListWithin` |
| AC-07 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateOutputHasNoBody`（外部のコマンドの標準エラーの目印を含む）、`internal/fixprguard/pr_state_test.go::TestReadBaseHead`（拒否の中身が漏れない） |
| AC-08 | test・manual | `internal/fixprguard/pr_state_test.go::TestReadBaseHead`（`head.sha` のほかのメンバーを読まない）、`TestJudgeHeadMatch`。`CLAUDE.md` を変えないことは設計書 1.2 の決定で、PR のレビューで読む |
| AC-09 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateHeadStop`（fork の PR と拒否された応答で、ほかの項目と比べのもとにする head の `gh` の呼び出しがない） |
| AC-10 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateMatchesStandalone`（`head` を指定しない `list` の `cross-repository` を含む） |
| AC-11 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateBaseHead`、`internal/fixprguard/pr_state_test.go::TestJudgeHeadMatch` |
| AC-12 | test | `internal/fixprguard/pr_state_test.go::TestCIChecksAt`、`cmd/fixprguard/pr_state_test.go::TestPRStateBaseHead`（GitHub から読んだ比べのもとで、単独の `ci-checks --head` と一致） |
| AC-13 | test | `internal/fixprguard/pr_state_test.go::TestJudgeHeadMatch`、`cmd/fixprguard/pr_state_test.go::TestPRStateBaseHead`（`differed` で読み直さない） |
| AC-14 | test | `internal/fixprguard/pr_state_test.go::TestJudgeHeadMatch`、`cmd/fixprguard/pr_state_test.go::TestPRStateReadsOnlyRequestedItems`（`review-state` も `ci-checks` もないとき `headMatch` がない） |
| AC-15 | test | `internal/fixprguard/pr_state_test.go::TestReadBaseHead`（リポジトリの解決の失敗の対応と、大きさの上限の境界を含む）、`construction_test.go` の `BaseHead` の行 |
| AC-16 | test・manual | `cmd/fixprguard/pr_state_test.go::TestPRStateExitCodes`（終了コード `0` の項目が読めない場合、`list` の止まる結果の終了コード `1`、出力を書けない場合）、`TestPRStateHeadStop`（`head` の止まる結果の終了コード `1`）、`TestPRStateDeadline`（上限切れの止まる結果の終了コード `1`）。読み取りの後の終了コード `2` は、そこに至る経路がないことを 1.5 の記録で読む |
| AC-17 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateExitCodes`（`list` の止まる結果の標準エラーの 1 行の診断）、`TestPRStateHeadStop`（`head` の止まる結果の診断）、`TestPRStateDeadline`（上限切れの ` (timed out)` の診断） |
| AC-18 | test・manual | 1.3 の一覧と、`TestStopKinds`（`main_test.go:1139`）・`TestStopOutputDetails`（`:1438`）・`TestListRunnerRejectsStderr`（`:313`）・`TestReviewerFlag`（`:89`）・`TestReviewStateArguments`（`review_state_test.go:748`）・`TestReviewStateDateHeader`（`:1048`）・`TestReviewStateReadBounds`（`:552`）・`TestReviewStateUnreadable`（`:397`）を `make test` で通す。既存の行の期待を変えていないことは、PR のレビューでテストの差分を読む |
| AC-19 | test・manual | `cmd/fixprguard/main_test.go::TestUsageDiagnosticDetail`（ステップ 2-2）、`cmd/fixprguard/pr_state_test.go::TestPRStateUsageErrors`（詳細のない 1 行を出さない）。利用ガイドの (c)・(d) と、`runpr.md` のステップ 1・`fixpr.md` の Phase 0 の案内の文は PR のレビューで読む |
| AC-20 | test・manual | `internal/devguard/fixpr_docs_test.go::TestRunprDocContract/head_before_checkout`、`TestFixprguardCallSites`（呼び出しごとの `--read` の組）、`cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse`、`TestCheckDocumentedReviewer`。到着時の流れ（設計書 6.2）の文は PR のレビューで読む。7.3 の実地の確かめ |
| AC-21 | test・manual | `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`（Phase 0 の `pr-state` の呼び出しが 1 つで、`interaction-limits` と `mentions` を読む）。`_context.md` を読む手順の位置と止まる規則の文は PR のレビューで読む |
| AC-22 | diff・manual | `docs/tasks/0158_runpr_state_batch/_checks/ac22_diff.sh`（7.2 の記録）。出力した差分の箇所が要件書 AC-22 の一覧に当たるかは、PR のレビューで読む |
| AC-23 | test・manual | `internal/cmdrunner/testutil/mocks_test.go` の包みのテスト、`internal/fixprguard/pr_state_test.go::TestDeadlineResults`、`TestListWithin`、`cmd/fixprguard/pr_state_test.go::TestPRStateDeadline`。手順書の 9 分の時間の上限と `_lib/harness.md` の規則の文は PR のレビューで読む（4.3） |
| AC-24 | test・manual | `cmd/fixprguard/docs_test.go::TestGuideListsPRStateValues`（5 章の値の表と 4 章のフラグ）、`TestGuideDescribesReviewerList`。節の文は PR のレビューで読む |
| AC-25 | manual | `_context.md` の「Guard tool」の行と `runpr.md` の「Authorization」の段落の文を、PR のレビューで読む |
| AC-26 | manual | ADR-0015 の決定 4 の文は、要件書の PR（#1386）で足し、そのレビューで読んだ。本書は決定 4 を変えない。PR-3 で直す「`interaction limits` とメンション検査」の記述（ステップ 3-3）は、PR-3 のレビューで読む |

### 7.2 一時的なスクリプト

`requirements_process.md` の「Temporary scripts (`_checks/`)」と「`diff` verification」に従う。スクリプトは shell で書く。

**一時的なスクリプトの記録（`ac22_diff.sh`）:**

-   **スクリプト:** `docs/tasks/0158_runpr_state_batch/_checks/ac22_diff.sh`。目的は、`.claude/commands/runpr.md` と `.claude/commands/fixpr.md` の、merge-base と比べるコミットの差分が、要件書 AC-22 の一覧の変更に限られることを確かめる材料を出すことである。確かめる AC は AC-22 である。
-   **確かめ:**
    -   `removed-calls`: 差分で消した行のうち、`fixprguard ` で始まる行（行頭の空白と `>` を除く）が、状態確認の 6 つのサブコマンドの呼び出しだけである。
    -   `added-calls`: 差分で足した行のうち、`fixprguard ` で始まる行が、`pr-state` の呼び出しだけである。

    各確かめは、少なくとも 1 つの壊し方で失敗すること。確かめのほかに、上の 2 つに当たらない差分の箇所を、ファイルと箇所ごとに出力する。この出力は確かめではなく、PR のレビューで読む材料である（1.4 の決定 2）。
-   **予定の実行:**
    -   PR-3 の PR を作る前（`/runplan` が実行する）。
    -   PR のレビューの修正（`/fixpr` のラウンド）で `runpr.md` か `fixpr.md` が変わったときは、その変更をコミットした後に、コミットした内容で再び実行し、記録を別のコミットにする（`requirements_process.md` の「Commit IDs」）。
    -   レビューの修正で `ac22_diff.sh` そのものが変わったときは、`runpr.md` と `fixpr.md` が変わらなくても、破壊の確かめとそれまでの実行をやり直し、両方の記録を書き直す（`requirements_process.md` の「Rewriting」）。
    -   どちらにも当たらないときは、再び実行しない。
-   **テスト:** コミットしない。
-   **破壊の記録:** 確かめた内容は `daf7ec306e4c1d89c11198f1d2e48efb1d5abd30` のスクリプトである。どの壊し方も、そのコミットの上に、ref を動かさずに `git commit-tree` で作ったコミットを、スクリプトの引数に渡して比べた。
    -   `removed-calls`: `runpr.md` の `fixprguard reply` の呼び出しの行（状態確認でない呼び出し）を 1 行消した。`FAIL removed-calls` で、終了コード `1` になった。
    -   `added-calls`: `fixpr.md` の末尾に、単独の `fixprguard list` の呼び出しのコードブロックを足した。`FAIL added-calls` で、終了コード `1` になった。
-   **実行の記録:** （実行した者が記入する。出力と 2 つのコミットの ID は、下の差分の記録に書く）
    -   PR-3 の PR を作る前（`/runplan`）: `daf7ec306e4c1d89c11198f1d2e48efb1d5abd30` の内容で実行し、通った（終了コード `0`）。この後、レビューの修正で `runpr.md` と `fixpr.md` が変わったので、次の実行で記録を置き換えた。
    -   PR-3 の PR を作る前、レビューの修正の後（`/runplan`）: スクリプトは変わっていない。`1c60307335f8265e2a761ed3c2c31e6075ed5ffc` の内容で実行し、通った（終了コード `0`）。出力と 2 つのコミットの ID は、下の差分の記録にある。

差分の記録（AC-22）:

-   比べるパス: `.claude/commands/runpr.md`、`.claude/commands/fixpr.md`
-   Merge-base: `a6f78807bd17d0926d5265c833faaad6bd9537ce`
-   比べたコミット: `1c60307335f8265e2a761ed3c2c31e6075ed5ffc`

`ac22_diff.sh` の出力:

````text
merge-base: a6f78807bd17d0926d5265c833faaad6bd9537ce
compared:   1c60307335f8265e2a761ed3c2c31e6075ed5ffc
PASS removed-calls (15 lines)
PASS added-calls (14 lines)
== other changes, by file and hunk (read in the PR review)
+++ b/.claude/commands/fixpr.md
@@ -117 +117 @@ GitHub. Its subcommands, outputs, and stop kinds are in
-  merge `main` into the branch first. The first call (`interaction-limits` in
+  merge `main` into the branch first. The first call (`pr-state` in
@@ -158 +158 @@ before `begin`, for the PR kind), and `git fetch --prune` (Phase
-4, run by this session). On a direct run, Phase 0 also makes three reads:
+4, run by this session). On a direct run, Phase 0 also makes two reads:
@@ -161 +161 @@ commit, head branch, and base branch), and the reads `fixprguard` makes for
-`interaction-limits` and `mentions` (`gh repo view`, `gh pr view` for the
+`pr-state` and its items `interaction-limits` and `mentions` (`gh repo view`, `gh pr view` for the
@@ -419,16 +419,2 @@ pushed.
-   the values of step 4.
-3. **The interaction limits.** Run, once:
-
-   ```
-   ```
-
-   Read the result by the table of `runpr.md` step 1 (the bullet that runs
-   `fixprguard interaction-limits`), which this command does not copy: continue
-   on `active`; on `expiring`, show the warning that bullet describes,
-   continue, and repeat it in the Final report; on every row of that table
-   that stops (`none`, `weak`, `predates`, `unverifiable`, and every other
-   result, a failed call included),
-   stop, and report as that bullet says, with this command in place of
-   `/runpr` where it says what the user does.
-4. **The mentions.** Read `<guard-commit>`'s copy of `_context.md`
+   the values of step 3.
+3. **The "PR reviewers" values.** Read `<guard-commit>`'s copy of `_context.md`
@@ -439,4 +425,6 @@ pushed.
-   report it and stop. `<observed-bot>` is `<pr-profile>=<pr-reviewer>` for
-   a row, and `<accepted-request>` is a value of the rows' `Accepted requests`
-   column. As in `runpr.md`, the block below writes each repeatable flag
-   once: pass one `--observed-bot <observed-bot>` for every row and one
+   report it and stop, without calling `fixprguard`. `<observed-bot>` is
+   `<pr-profile>=<pr-reviewer>` for a row, and `<accepted-request>` is a value
+   of the rows' `Accepted requests` column.
+4. **The interaction limits and the mentions.** As in `runpr.md`, the block
+   below writes each repeatable flag once: pass one
+   `--observed-bot <observed-bot>` for every row and one
@@ -444 +432,2 @@ pushed.
-   rows. Run, once:
+   rows. Run, once, with a time limit of nine minutes, as `runpr.md`,
+   "Reading `pr-state`", says:
@@ -447 +436 @@ pushed.
@@ -450,7 +439,25 @@ pushed.
-   Read the result as `runpr.md` step 3, "Mentions by other accounts", says,
-   with one difference: on `state` `unreadable` with `reason` `call-failed`,
-   stop at once instead of retrying. So: stop on any `unreadable` result, and
-   on any entry with both `byUser` and `byBot` false, showing each such
-   entry's `url` and never its body; for the entries with `byBot` true, ask
-   the user with one `select-question` call whether to continue, showing their
-   `url`s, and stop unless the user answers to continue.
+   When it exits `2` with exactly the one line
+   `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` on standard
+   error, the installed tool may predate `pr-state`: stop, and tell the user
+   as `runpr.md` step 1 says (the commit `go version -m` shows, and
+   installing it again from an up-to-date `main`), with this command in place
+   of `/runpr`. Any other exit code but `0`, output that is not JSON, an
+   item missing from `items`, or an item whose `protocol` is not `12` stops
+   this phase, as a failed call. Apply the
+   rules of the two items in this order:
+   - the `interaction-limits` item, by the table of `runpr.md` step 1 (the
+     bullet that reads the `interaction-limits` item), which this command does
+     not copy: continue on `active`; on `expiring`, show the warning that
+     bullet describes, continue, and repeat it in the Final report; on every
+     row of that table that stops (`none`, `weak`, `predates`,
+     `unverifiable`, and every other result, a failed call included), stop,
+     and report as that bullet says, with this command in place of `/runpr`
+     where it says what the user does;
+   - the `mentions` item, as `runpr.md` step 3, "Mentions by other
+     accounts", says, with one difference: on `state` `unreadable` with
+     `reason` `call-failed`, stop at once instead of retrying. So: stop on any
+     `unreadable` result, and on any entry with both `byUser` and `byBot`
+     false, showing each such entry's `url` and never its body; for the
+     entries with `byBot` true, ask the user with one `select-question` call
+     whether to continue, showing their `url`s, and stop unless the user
+     answers to continue.
+++ b/.claude/commands/runpr.md
@@ -18,4 +18,5 @@ review state, and CI check state only through the guard tool
-`fixprguard` (`_context.md`, "Guard tool"; `head` and `interaction-limits` in
-step 1, `mentions`, `review-state`, `list`, `ci-checks`, and the merge
-gate's `review-begin`, `review-check`, and `review-push` in step 3,
-`mentions`, `review-state`, and `list` in step 4), which parses GitHub's
+`fixprguard` (`_context.md`, "Guard tool"): every such read is one
+`fixprguard pr-state` call, which reads the items its `--read` flags name
+(`head` and `interaction-limits` in step 1, `mentions`, `review-state`,
+`list`, and `ci-checks` in steps 3 and 4), and the merge gate of step 3 runs
+`review-begin`, `review-check`, and `review-push`. The tool parses GitHub's
@@ -24 +25 @@ responses strictly, never prints a comment body, CheckRun `title`, or
-What `list` prints and what `fixpr` reports from the threads
+What the `list` item holds and what `fixpr` reports from the threads
@@ -31,7 +32,7 @@ before the first `fixprguard` call, and pass the same one to every
-`fixprguard` call written with `--reviewer <reviewer>` (`list`, `begin`,
-`inspect`, and `reply`; `review-state` takes one `--profile <pr-profile>`, one
-`--reviewer <pr-reviewer>`, and one or more `--request "<accepted-request>"`;
-`mentions` takes one or more `--observed-bot <observed-bot>` and one or more
-`--request "<accepted-request>"`; the other subcommands, `head`,
-`interaction-limits`, `ci-checks`, and the three `review-` subcommands of the
-merge gate among them, take no `--reviewer`):
+`fixprguard` call written with `--reviewer <reviewer>` (`pr-state` when it
+reads `list`, `begin`, `inspect`, and `reply`; `pr-state` takes
+`--review <review>` and one or more `--review-request "<review-request>"`
+when it reads `review-state`, and one or more `--observed-bot <observed-bot>`
+and one or more `--request "<accepted-request>"` when it reads `mentions`;
+the other subcommands, among them `pr-state` reading no `list` and the
+three `review-` subcommands of the merge gate, take no `--reviewer`):
@@ -43 +44,2 @@ printed, or, for exit code `2`, which prints no JSON, its one-line diagnostic
-on standard error.
+on standard error. A `pr-state` call is read as "Reading `pr-state`" below
+says.
@@ -54,10 +56,17 @@ the run):
-- `<observed-bot>` is `<pr-profile>=<pr-reviewer>` for a row.
-
-In the fenced command blocks below, repeatable flags (`--observed-bot`,
-`--request`) are written once each without `...`. When invoking `mentions`,
-pass one `--observed-bot <pr-profile>=<pr-reviewer>` for every row in `PR
-reviewers` and one `--request "<accepted-request>"` for every accepted request
-across all rows. When invoking `review-state` for a row, pass that row's
-`--profile <pr-profile>`, `--reviewer <pr-reviewer>`, and one
-`--request "<accepted-request>"` for each value in that row's `Accepted
-requests` column.
+- `<observed-bot>` is `<pr-profile>=<pr-reviewer>` for a row;
+- `<review>` is `<pr-profile>=<pr-reviewer>` for a row whose `review-state`
+  the call reads;
+- `<review-request>` is `<pr-profile>=<accepted-request>` for a row whose
+  `review-state` the call reads, one for each value in that row's `Accepted
+  requests` column.
+
+In the fenced command blocks below, repeatable flags (`--read` aside:
+`--observed-bot`, `--request`, `--review`, `--review-request`, and
+`--reviewer`) are written once each without `...`. When a `pr-state` call
+reads `mentions`, pass one `--observed-bot <pr-profile>=<pr-reviewer>` for
+every row in `PR reviewers` and one `--request "<accepted-request>"` for every
+accepted request across all rows. When it reads `review-state`, pass one
+`--review <review>` for each row it reads (every row, unless the step names
+one) and, for each of those rows, one `--review-request "<review-request>"`
+for each value in that row's `Accepted requests` column. `<review>` has the
+form of `<observed-bot>`, but it stands only for the rows the call reads.
@@ -68,0 +78,50 @@ run it.
+**Reading `pr-state`.** `pr-state` prints one JSON line: `items` holds each
+item it read under the item's name, with the same members and values the
+subcommand of that name prints alone (`review-state` is an array in
+`--review` order, each element naming its row by `profile`); `notRead` lists
+the items it did not read because `head` stopped; `headMatch` says whether
+the items that carry a head read the same head of the PR (guide, chapter 5,
+the `pr-state` section). Read every call this way:
+
+- **Time limit.** Run every `pr-state` call with a time limit of nine
+  minutes, by the `shell-run` operation's rule for a time limit on one
+  command (`_lib/harness.md`): the tool stops its own reads after eight
+  minutes. When that rule says the call failed (it reached the limit, or
+  the adapter treats its move to the background as a failure), treat it as
+  a failed call, stop, and never use a result that arrives later.
+- **The output's shape.** Stop as for any failed call when the exit code is
+  neither `0` nor `1` or the output is not JSON (for exit code `2`, step 1
+  says how to tell an installed tool that predates `pr-state`), and when exit
+  code `1` comes without `items` (such as `{"protocol":12,"stop":"failed"}`):
+  report its `stop`. Stop and report a tool failure when an item the call
+  names is in neither `items` nor `notRead`, when an item's `protocol` is not
+  `12`, or when a call that reads `review-state` or `ci-checks` has no
+  `headMatch` or one whose `result` and `reason` are not in the table below
+  (a call that also reads `head` has none when `head` stopped).
+- **Where an item is read.** Read each item's result at the place of this
+  document that reads that item, by that place's rules. Exit code `1` is a
+  stop result of `head` or `list`: read it, too, at the place that reads that
+  item, so the rules of the items read before it there (a stop on `mentions`
+  and what it reports included) come first. Use no item's result before the
+  procedure reaches the place that reads it: the arrival read of step 3 holds
+  its `list` and `ci-checks` results for the thread fetch and the CI wait, and
+  discards them, stop results included, when step 3 waits or reads again under
+  the `mentions` or `review-state` rules (a `call-failed` retry included).
+- **The order of the rules.** Within one read, apply first the stop rules and
+  the retry rules (such as the retries of `call-failed`) of the items read at
+  this place; then, when none of them stops or retries, `headMatch`, by the
+  table below; then the other rules of
+  the place (wait, return to an earlier step, continue). When the only item
+  of a read that carries a head is a held `ci-checks` (a read with `--head`),
+  read `headMatch` at the CI wait, after the `ci-checks` rules. Never compare
+  the heads of the items yourself.
+
+| `headMatch` | Then |
+|---|---|
+| `result` `agreed`, `reason` empty | continue |
+| `result` `differed`, `reason` `review-state-head` | discard the read and read again at once with the same items, as when two `review-state` heads differ |
+| `result` `differed`, `reason` `ci-head-changed` | apply the `ci-checks` rule for `head-changed` where the `ci-checks` result is read (the CI wait of step 3): return to the start of step 3 |
+| `result` `undecided`, `reason` `base-call-failed` | as for `call-failed`: read again about every thirty seconds; after about fifteen minutes of such results, stop and report |
+| `result` `undecided`, `reason` `base-rejected` | as for `rejected`: stop and report |
+| `result` `undecided`, `reason` `no-item-head` | stop and report |
+
@@ -105,2 +164,3 @@ CodeRabbit or Sourcery AI, only when the user chooses it in step 4),
-operations `fixprguard` makes for `head`, `interaction-limits`, `mentions`,
-`review-state`, `list`, `ci-checks`, and `reply` — `gh pr view`,
+operations `fixprguard` makes for `pr-state` (its items `head`,
+`interaction-limits`, `mentions`, `review-state`, `list`, and `ci-checks`,
+and the PR head it compares them with) and `reply` — `gh pr view`,
@@ -108 +168 @@ operations `fixprguard` makes for `head`, `interaction-limits`, `mentions`,
-threads, and resolving a thread), `gh api` (user login,
+threads, and resolving a thread), `gh api` (user login, the PR head,
@@ -148 +208 @@ untrusted threads, moving deferred threads to a tracking issue, or overriding
-excluded threads). Whenever `fixprguard list` reports one or more unresolved
+excluded threads). Whenever the `list` item of `fixprguard pr-state` reports one or more unresolved
@@ -153 +213 @@ review thread. When step 2 finds "A return in progress" whose return commit
-lists any `Returned thread:` entry that `fixprguard list` still shows
+lists any `Returned thread:` entry that the `list` item still shows
@@ -160 +220 @@ discard any remaining `mergepr` preparation as that step says and return first,
-and stop in step 3 under this rule if `fixprguard list` finds any unresolved
+and stop in step 3 under this rule if the `list` item finds any unresolved
@@ -165 +225 @@ and threads open afterward, returning to step 3 stops under this rule once
-`fixprguard list` finds them. When `--staff` is not passed, this paragraph does
+the `list` item finds them. When `--staff` is not passed, this paragraph does
@@ -277 +337,2 @@ not apply and every step runs unchanged.
-  repository:
+  repository, and read the state of the interaction limits, once in this run,
+  in one call:
@@ -280 +341 @@ not apply and every step runs unchanged.
@@ -284,5 +345,15 @@ not apply and every step runs unchanged.
-  `.claude/commands/` into the work tree, so run this first. Unless it exits
-  `0` with `sameRepository` true, stop and report that the PR head is not a
-  branch of this repository (or the stop kind it printed). Do nothing else for
-  the PR: no checkout, no thread fetch, no `fixpr`, no merge. One exit code
-  `2` is not about the PR: when its diagnostic contains
+  `.claude/commands/` into the work tree, so run this first; the tool reads
+  `head` before `interaction-limits`, and reads nothing else when `head`
+  stops. Unless it exits `0` with `items.head.sameRepository` true, stop and
+  report that the PR head is not a branch of this repository (or the stop
+  kind it printed). Do nothing else for
+  the PR: no checkout, no thread fetch, no `fixpr`, no merge. Two exit codes
+  `2` are not about the PR. When standard error is exactly the one line
+  `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)`, the
+  installed tool may predate `pr-state`: do not report it as a fork or as a
+  problem of the PR; stop, and tell the user that the tool may be older than
+  this document, that `go version -m "$(command -v fixprguard)"` shows the
+  commit it was built from as `vcs.revision`, and that they install it again
+  with `make install-fixprguard` from an up-to-date `main` and run `/runpr`
+  again (chapter 4 of `docs/dev/guides/fixprguard_guide.md`, exit code `2`).
+  When the diagnostic contains
@@ -301,11 +372,6 @@ not apply and every step runs unchanged.
-- Right after `head` passes, before the PR's branch is checked out, read the
-  state of the interaction limits, once in this run:
-
-  ```
-  ```
-
-  A `MERGED` or `CLOSED` PR never reaches this call, since the bullets above
-  stop first; for a standalone change it runs after the PR is created, as
-  `head` does. Nothing reads the state again in this run, however many `fixpr`
-  rounds follow. The call prints one JSON line, such as
+- Once `head` passes, before the PR's branch is checked out, read the
+  `interaction-limits` item of the same call. A `MERGED` or `CLOSED` PR never
+  reaches the call, since the bullets above stop first; for a standalone
+  change it runs after the PR is created. Nothing reads the state again in
+  this run, however many `fixpr` rounds follow. The item is one JSON object,
+  such as
@@ -313,3 +379,3 @@ not apply and every step runs unchanged.
-  with exit code `0` for every state. Decide by the result: the stop rule at
-  the top of this command still holds, and exit code `0` also stops for the
-  states the table says:
+  for every state. Decide by the result: the stop rule at the top of this
+  command still holds, and exit code `0` also stops for the states the table
+  says:
@@ -515,2 +581,2 @@ names, so never add that label to a PR (ADR-0013). This command never waits for
-automatic PR review or shows one: it ignores the `autoReview` member of `fixprguard review-state`'s
-output, and reads only `state`, `reason`, `indeterminateReason`, `head`,
+automatic PR review or shows one: it ignores the `autoReview` member of each
+`review-state` result of `fixprguard pr-state`, and reads only `state`, `reason`, `indeterminateReason`, `head`,
@@ -545,6 +611,6 @@ wait for CI, the merge gate, and Escalation; then step 4.
-  comment body, CheckRun `title`, or `details_url`). On arriving at this step,
-  and on every poll while waiting for a manual PR review, read:
-  - PR mentions across conversation comments, line comments, and PR reviews
-    (pass one `--observed-bot <pr-profile>=<pr-reviewer>` per row and one
-    `--request "<accepted-request>"` per accepted request across all rows of
-    `_context.md`'s `PR reviewers` table):
+  comment body, CheckRun `title`, or `details_url`). Each read takes PR
+  mentions across conversation comments, line comments, and PR reviews
+  (`mentions`, with every row of `_context.md`'s `PR reviewers` table) and
+  the PR review state of every row of that table (`review-state`, one
+  `--review` per row). On arriving at this step, read them with the
+  unresolved review threads and the CI checks, in one call (the arrival read):
@@ -552,3 +618,3 @@ wait for CI, the merge gate, and Escalation; then step 4.
-    ```bash
-    ```
+  ```bash
+  ```
@@ -556,4 +622,3 @@ wait for CI, the merge gate, and Escalation; then step 4.
-  - the PR review state for each row of `_context.md`'s `PR reviewers` table
-    (once per row, passing that row's `--profile <pr-profile>`,
-    `--reviewer <pr-reviewer>`, and one `--request "<accepted-request>"` for
-    each entry in that row's `Accepted requests` column):
+  Hold its `list` and `ci-checks` results for the thread fetch and the CI
+  wait below ("Reading `pr-state`"). On every poll while waiting for a manual
+  PR review, read the two alone:
@@ -561,3 +626,3 @@ wait for CI, the merge gate, and Escalation; then step 4.
-    ```bash
-    ```
+  ```bash
+  ```
@@ -565,4 +630,8 @@ wait for CI, the merge gate, and Escalation; then step 4.
-  When both `review-state` calls succeed (`state != "unreadable"`) and their
-  `head` values differ (a push landed between the two calls), discard the pair
-  and read both again.
-- **Mentions by other accounts.** Check `fixprguard mentions`'s result on every
+  On each read, apply "Mentions by other accounts" and the errors and
+  immediate stops of "PR review state and waiting" below first, and when
+  none of them stops or retries, the `headMatch` table of "Reading
+  `pr-state`": on `review-state-head` (a push landed during the read),
+  discard the read and read again with the same items. Then apply the
+  waiting condition and the outcomes after it. A `ci-head-changed` of the
+  arrival read is read with the held `ci-checks` result at the CI wait.
+- **Mentions by other accounts.** Check the `mentions` item on every
@@ -571,3 +640,4 @@ wait for CI, the merge gate, and Escalation; then step 4.
-    - `reason` `call-failed`: retry about every thirty seconds; stop and report
-      (`reason` and `stage`) after about fifteen minutes of consecutive
-      `call-failed` results.
+    - `reason` `call-failed`: retry about every thirty seconds, discarding
+      the held `list` and `ci-checks` results of the arrival read; stop and
+      report (`reason` and `stage`) after about fifteen minutes of
+      consecutive `call-failed` results.
@@ -597 +667,2 @@ wait for CI, the merge gate, and Escalation; then step 4.
-  `review-state` results together in this order (errors before waiting):
+  `review-state` results together in this order (errors before waiting, and
+  `headMatch` between them, as "Reading the PR" says):
@@ -618,2 +689,3 @@ wait for CI, the merge gate, and Escalation; then step 4.
-    and both `review-state` calls about every thirty seconds (waiting between
-    polls rather than spinning) while any of these holds (when both reviewers
+    and both `review-state` rows about every thirty seconds (waiting between
+    polls rather than spinning, and discarding the held `list` and
+    `ci-checks` results of the arrival read) while any of these holds (when both reviewers
@@ -646 +718,6 @@ wait for CI, the merge gate, and Escalation; then step 4.
-- Fetch the unresolved review threads:
+- Fetch the unresolved review threads. When step 3 went from the arrival
+  read to here without waiting, the held `list` result of that read is the
+  fetch. Otherwise (after waiting for a manual PR review, after a `fixpr`
+  that pushed nothing, and on a return from step 4 to "LAST_REVIEWED"),
+  discard any held result and read the threads and the CI checks again, with
+  `<head>` the `headMatch.base` of the read just before:
@@ -648,2 +725,2 @@ wait for CI, the merge gate, and Escalation; then step 4.
-  ```
+  ```bash
@@ -652 +729,3 @@ wait for CI, the merge gate, and Escalation; then step 4.
-  It follows every page itself, so no thread past the first 100 is left open
+  Hold its `ci-checks` result for the CI wait, as for the arrival read. The
+  last of these reads (the arrival read, or the read above) is the latest
+  thread and CI read. The `list` item follows every page itself, so no thread past the first 100 is left open
@@ -671 +750,4 @@ wait for CI, the merge gate, and Escalation; then step 4.
-  `list`, Escalation, and CI are checked again on the new head.
+  `list`, Escalation, and CI are checked again on the new head. After a
+  `fixpr` run of this step that pushed nothing (by this item or by an item
+  below), read the threads and the CI checks again as the fetch above says,
+  and take the set from that read.
@@ -675 +757 @@ wait for CI, the merge gate, and Escalation; then step 4.
-  `fixprguard list` reports any unresolved thread (`trusted` true or false; see
+  the `list` item reports any unresolved thread (`trusted` true or false; see
@@ -729,2 +811,10 @@ wait for CI, the merge gate, and Escalation; then step 4.
-- Wait for the repository's GitHub Actions CI checks on `<head>` (the agreed
-  `head` from `review-state`) to finish, ignoring external reviewer CheckRuns:
+- Wait for the repository's GitHub Actions CI checks on `<head>` (the
+  `headMatch.base` of the latest thread and CI read, the head whose PR state
+  was checked) to finish, ignoring external reviewer CheckRuns. When no
+  `fixpr` ran and no question was asked of the user (a question about
+  mentions or about untrusted threads) after the latest thread and CI read,
+  its held `ci-checks` result is the first result of this wait: apply the
+  rules below to it, then, when none of them stops or retries, that read's
+  `headMatch` ("Reading `pr-state`").
+  Otherwise discard it and read the CI checks again; read them this way on
+  every later poll as well:
@@ -733 +823 @@ wait for CI, the merge gate, and Escalation; then step 4.
@@ -755,3 +845,10 @@ wait for CI, the merge gate, and Escalation; then step 4.
-       that was not passed to `fixpr`: read `fixprguard list` and both
-       `review-state` calls once more now; when a new thread or a manual
-       request appeared while CI ran, go back to the start of step 3.
+       that was not passed to `fixpr`: read the threads and both
+       `review-state` rows once more now,
+
+       ```bash
+       ```
+
+       and read its `headMatch` by the table of "Reading `pr-state`"; when a
+       new thread or a manual request appeared while CI ran, go back to the
+       start of step 3.
@@ -930,2 +1027 @@ before it:
@@ -934 +1030 @@ fixprguard review-state --protocol 12 --profile <pr-profile> --reviewer <pr-revi
-Apply step 3's "Mentions by other accounts" to `mentions` (for `unreadable`
+Apply step 3's "Mentions by other accounts" to the `mentions` item (for `unreadable`
@@ -941 +1037 @@ and no merge).
-`review-state` results:
+`review-state` results and the read's `headMatch`:
@@ -952,2 +1048,5 @@ and no merge).
-- When both calls succeed (`state != "unreadable"`) and their `head` values
-  differ, discard the pair and read both again.
+- Then read `headMatch` by the table of "Reading `pr-state`": on
+  `review-state-head`, discard the read and read again; on a result of that
+  table that stops, discard any preparation when it exists
+  (`mergepr discard --protocol 4 --state <state-file>`) and stop with no
+  question and no merge.
@@ -972,5 +1071,5 @@ and no merge).
-- Confirm that both `review-state` `head` values, the prepared `headRefOid`
-  (when `prepare` has run), and `git rev-parse HEAD` are all equal. When any
-  pair differs: discard the preparation when it exists
-  (`mergepr discard --protocol 4 --state <state-file>`); if `review-state`'s
-  `head` differs from `git rev-parse HEAD`, bring the checked-out branch up to
+- With `headMatch` `agreed`, confirm that its `base`, the prepared
+  `headRefOid` (when `prepare` has run), and `git rev-parse HEAD` are all
+  equal. When any pair differs: discard the preparation when it exists
+  (`mergepr discard --protocol 4 --state <state-file>`); if `headMatch.base`
+  differs from `git rev-parse HEAD`, bring the checked-out branch up to
@@ -979 +1078 @@ and no merge).
-  `review-state`'s `head`; then return to step 2.
+  `headMatch.base`; then return to step 2.
@@ -1024 +1123 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-   latest `fixprguard list` still shows unresolved (step 3 keeps them for this
+   latest `list` item still shows unresolved (step 3 keeps them for this
@@ -1146,2 +1245,2 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-   ```
+   ```bash
@@ -1259 +1358 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-     from `fixprguard review-state` for both CodeRabbit and Sourcery AI — each
+     from the `review-state` item for both CodeRabbit and Sourcery AI — each
@@ -1549 +1648,2 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-      re-read the chosen reviewer's state:
+      re-read the chosen reviewer's state (`<review>` and
+      `<review-request>` for the chosen row only):
@@ -1552 +1652 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
@@ -1559,12 +1659,16 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-      - `state == "waiting"` (a manual request is already in progress): do not
-        post a second request; run
-        `mergepr discard --protocol 4 --state <state-file>` and go to sub-step
-        3 below to wait on the existing request.
-      - Otherwise (`none`, `completed`, `rate-limited`, `skipped`,
-        `unrecognized`, `timed-out`): run
-        `mergepr discard --protocol 4 --state <state-file>`, then post one
-        request comment with `gh pr comment <number> --body "<post-request>"`.
-        This is the sole posting command exempt from `<mention-check>`, and is
-        allowed only here in step 4. Save the numeric ID after
-        `#issuecomment-` at the end of the URL `gh pr comment` prints as
-        `<posted-id>`.
+      - Otherwise read `headMatch` by the table of "Reading `pr-state`": on
+        `review-state-head`, read again; on a result of that table that
+        stops, run `mergepr discard --protocol 4 --state <state-file>`, then
+        stop and report. Then, by `state`:
+        - `state == "waiting"` (a manual request is already in progress): do
+          not post a second request; run
+          `mergepr discard --protocol 4 --state <state-file>` and go to
+          sub-step 3 below to wait on the existing request.
+        - Otherwise (`none`, `completed`, `rate-limited`, `skipped`,
+          `unrecognized`, `timed-out`): run
+          `mergepr discard --protocol 4 --state <state-file>`, then post one
+          request comment with `gh pr comment <number> --body "<post-request>"`.
+          This is the sole posting command exempt from `<mention-check>`, and
+          is allowed only here in step 4. Save the numeric ID after
+          `#issuecomment-` at the end of the URL `gh pr comment` prints as
+          `<posted-id>`.
@@ -1576,2 +1680 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
@@ -1582,0 +1686,3 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
+      - Then read `headMatch` by the table of "Reading `pr-state`" (on
+        `review-state-head`, read again; on a result that stops, stop and
+        report) before the rules below.
@@ -1593 +1699,2 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-      running `fixprguard list` and `fixpr`, running Escalation/COVERAGE when
+      reading the threads and the CI checks again as step 3's thread fetch
+      says, running `fixpr`, running Escalation/COVERAGE when
@@ -1598,0 +1706,13 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
+      - The other reviewer's re-read, when it is needed: before
+        `LAST_REVIEWED`, read the other row only (`<review>` and
+        `<review-request>` for that row):
+
+        ```bash
+        ```
+
+        Read that row's result by step 3's "Errors and immediate stops" and
+        "Non-stopping outcomes once nothing is waiting" (a `call-failed`
+        result retried as they say), then its `headMatch` by the table of
+        "Reading `pr-state`". The stop of the sentence above applies to the
+        chosen reviewer's result only.
@@ -1637 +1757 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-      limited to the threads the latest `fixprguard list` still shows
+      limited to the threads the latest `list` item still shows
@@ -1640,2 +1760,2 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-      ```
+      ```bash
@@ -1697 +1817 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-      the return commit's list that the current `fixprguard list` still shows
+      the return commit's list that the current `list` item still shows
@@ -1753,2 +1873,7 @@ character as 2) except the kinds the summary names as unlimited; the line shapes
-     rations are for. Fetch the unresolved threads again with `fixprguard list`
-     (step 3). If a new thread appeared, an untrusted one included, do not
+     rations are for. Fetch the unresolved threads again (step 3):
+
+     ```bash
+     ```
+
+     If a new thread appeared, an untrusted one included, do not
````

### 7.3 実地の確かめの記録（PR-3 で記入）

-   **実行する者と時点:** PR-3 のブランチで、利用者が `main` から入れ直した `fixprguard` を使い、ステップ 3-5 で、利用者の承認を得てから実行する。
-   **対象:** 1.4 の決定 3 のとおり、利用者が選ぶ PR を 1 つ。なければ PR-2 の PR（マージ済み）。fork の PR は対象にしない。承認を求めるときは、対象の PR の番号と、実行する `pr-state` の呼び出しを示す。開いた PR を探すために一覧を読むときは、その読み取りも承認を求める対象に含める。
-   **実行する組:** 設計書 6.1 の表の場面ごとの `--read` と `--head` の組を、それぞれ 1 回。値のフラグは `_context.md` の表から展開する。
-   **記録すること:** 対象の PR、場面、終了コード、出力の最上位のメンバー（`items` の鍵、`notRead`、`deadlineExceeded`、`headMatch` の `result` と `reason`）、所要時間。出力に本文は入らないが、記録には上の値だけを書く。
-   **通る条件:** どの場面も、終了コードが `0`、`items` の鍵が `--read` の組と同じ、`deadlineExceeded` が `false`、所要時間が 8 分より短い。`headMatch` の `result` と `reason` は記録する。`differed` は、実行の間の push や GitHub の反映の遅れでも起こるので、それだけで通らないとは扱わない。通らなかったときは、その場面と値を記録し、ステップ 3-5 を終えずに人に報告する。

**記録（2026-12-12、`/runplan`）:** 利用者の承認を得て、PR-3 のブランチ（`a8d07bb3`）で、`main` の `a6f78807` から入れ直した `fixprguard`（`vcs.modified=false`）を使い、PR #1406（PR-2、マージ済み）に対して実行した。値のフラグは `_context.md` の「PR reviewers」の表から展開した。`--head` には、「ステップ 3 の到着時」の場面の出力の `headMatch.base` を渡した。`review-state` も `ci-checks` も読まない場面は、ガイドの `pr-state` の出力の表のとおり、`headMatch` を持たない。ステップ 4 の依頼の前と後の場面で選んだ行は `coderabbit=coderabbitai` である。どの場面も、`stop` を持たず、`notRead` は空だった。`headMatch` の `agreed` の `reason` は空の文字列だった。

| 場面 | 終了コード | `items` の鍵 | `deadlineExceeded` | `headMatch` | 所要時間 |
|---|---|---|---|---|---|
| ステップ 1 | `0` | `head`・`interaction-limits` | `false` | なし | 1.9 秒 |
| ステップ 3 の到着時 | `0` | `ci-checks`・`list`・`mentions`・`review-state` | `false` | `agreed` | 12.2 秒 |
| ステップ 3 の待つ間のポーリング | `0` | `mentions`・`review-state` | `false` | `agreed` | 8.8 秒 |
| スレッドと CI の読み直し（`--head`） | `0` | `ci-checks`・`list` | `false` | `agreed` | 2.5 秒 |
| CI の待機の 2 回目以降（`--head`） | `0` | `ci-checks` | `false` | `agreed` | 1.1 秒 |
| マージの前のクロスチェックの条件 | `0` | `list`・`review-state` | `false` | `agreed` | 8.8 秒 |
| ステップ 4 の各質問の直前 | `0` | `mentions`・`review-state` | `false` | `agreed` | 8.7 秒 |
| ステップ 4 の依頼の前（選んだ行） | `0` | `review-state` | `false` | `agreed` | 4.3 秒 |
| ステップ 4 の依頼の後のポーリング | `0` | `mentions`・`review-state` | `false` | `agreed` | 5.5 秒 |
| deferred の移動・戻し・記録の commit の後 | `0` | `list` | `false` | なし | 1.7 秒 |
| 直接実行した `/fixpr` の Phase 0 | `0` | `interaction-limits`・`mentions` | `false` | なし | 2.7 秒 |

どの場面も通る条件を満たした。

---

## 8. 完了基準

-   要件書のすべての AC が、7.1 の検証で確かめられている。
-   `make test` と `make lint` が通る。
-   7.2 の差分の記録と、7.3 の実地の確かめの記録がある。
-   `runpr.md` と `fixpr.md` のコードブロックに、単独の 6 つのサブコマンドの呼び出しがない（ステップ 3-4 のガードのテスト）。
-   信頼しない入力の扱いの確かめ（要件書 AC-07・AC-15）が通る: `TestPRStateOutputHasNoBody`、`TestReadBaseHead`、`construction_test.go` の `BaseHead` の行。

---

## 9. 次のステップ

-   本書のレビューと承認の後、`/runplan 0158` で PR-1 から実装する。
-   PR-2 のマージの後、利用者が `main` から `make install-fixprguard` を実行し、PR-3 を始める。
-   #1378（`mentions` の読み取りの並列化）の後、項目を並べて読むかを決める（設計書 9 章）。

---

## 変更履歴

- 2026-12-10 承認（isseis、#1394）
