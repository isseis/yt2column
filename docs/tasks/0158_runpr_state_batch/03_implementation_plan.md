# 実装計画書：/runpr の状態確認を 1 回の fixprguard 呼び出しにまとめる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-10 |
| Review date | - |
| Reviewer | - |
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
    | PR-1 | 1 | `internal/fixprguard` の新しい関数と型、そのテスト、`package_reference.md` の行 |
    | PR-2 | 2・3 | `cmd/fixprguard` の `pr-state`、位置引数の誤りの診断、利用ガイドの 4 章・5 章、値の表のテスト |
    | PR-3 | 4 | `runpr.md`・`fixpr.md`・`_context.md`・`_lib/` の 3 つの文書の切り替え、呼び出し箇所のガードのテスト、AC-22 の差分の確かめ、実地の確かめ |

-   **ツールと手順の順序:** `fixprguard` はインストール型のツールである。PR-3 の手順書が `main` に入る前に、利用者が `pr-state` を持つツールを `main` から入れ直す必要がある（設計書 4.2・8 章）。そのため PR-3 は、PR-2 のマージの後、利用者が `make install-fixprguard` を実行してから始める（自動送信は `hold`）。PR-1 と PR-2 は手順書を変えないので、`main` の手順書は今の単独のサブコマンドのまま動き続ける。
-   **プロトコル番号:** 上げない（要件書 AC-19、設計書 4.2）。PR-2 の位置引数の誤りの診断の変更は、標準エラーの文面だけを変える。
-   **単独のサブコマンドとの共有:** 項目の読み取りは、単独のサブコマンドと同じ `internal/fixprguard` の関数を呼ぶ（設計書 1.1）。`cmd/fixprguard` の要求の組み立ては関数に切り出し、`pr-state` と単独のサブコマンドが共有する（設計書 3.1 の「値の検査の共有」）。
-   **テストの実行器:** テストの偽の `gh`（`cmdrunnertestutil.Fake`）は文脈を見ない。一方、本物の実行器は、期限の切れた文脈ではコマンドを起動しない（1.3）。上限切れのテストは、この本物の振る舞いを再現する実行器の包みを使う（ステップ 1-1）。

### 1.3 既存コード調査結果（基準コミット `d671710e`）

設計書の行番号はコミット `317bd2df` の時点のものである。`317bd2df` から `d671710e` までに、`cmd/`・`internal/`・`.claude/commands/`・`docs/dev/guides/fixprguard_guide.md` の変更はない（`git diff --stat 317bd2df d671710e -- cmd internal .claude/commands docs/dev/guides/fixprguard_guide.md` の出力が空）。そのため、設計書の行番号はそのまま使える。

-   **単独のサブコマンド（そのまま使う）:** `cmd/fixprguard/main.go` に、`head`（`:635`）、`interactionLimits`（`:655`）、`reviewState`（`:673`）、`mentions`（`:710`）、`ciChecks`（`:743`）、`list`（`:767`）がある。どれも要求をその場で組み立てる。要求の組み立てを関数に切り出す（ステップ 2-1）。
    -   `head`・`interaction-limits`・`review-state`・`mentions`・`ci-checks` は `NewGitHubWithoutReviewer` で、`list` は `githubFor`（`--reviewer` から）で `GitHub` を作る（`main.go:605-611`）。
    -   `review-state` は `--reviewer` をちょうど 1 つ受け付ける（`main.go:682-691`）。`pr-state` は、`--review PROFILE=LOGIN` を `ParseObservedBot`（`internal/fixprguard/mentions.go:37`）で読む（設計書 3.1）。
-   **要求の検査（公開にする）:** `validateMentionScanRequest`（`internal/fixprguard/mentions.go:281`）と `validateRequestTexts`（`:312`）は非公開で、`PRMentions`（`:199`）と `PRReviewState`（`internal/fixprguard/review_state.go:527-532`）の中で走る。これを `MentionScanRequest.Validate` と `ReviewStateRequest.Validate` にする（ステップ 1-2）。今の検査のテストは `TestParseObservedBotAndValidation`（`mentions_test.go:697`）と `TestPRMentionsErrors`（`:509`）である。
-   **`head.sha` の読み取り（切り出す）:** `readHead`（`review_state.go:662-684`）は、`restGet`（`:640-657`）で `--include` 付きで読み、`head.sha` を厳格に取り出す。`head.sha` を取り出す部分だけを切り出し、`ReadBaseHead` と共有する（ステップ 1-3）。
-   **リポジトリの解決の理由:** `ciRepoErrorReason`（`internal/fixprguard/ci_checks.go:86-99`）は、`ghci.UnreadableLimit` を `limit` のまま返す。`ReadBaseHead` は、その結果の `limit` を `rejected` にまとめる（設計書 3.4。`BaseHeadFailure` は `rejected` と `call-failed` の 2 つ）。
-   **`List` の上限切れ:** `List`（`internal/fixprguard/github.go:469-499`）は、最初に `Head` を呼ぶ。権限の照会の失敗は、スレッドの判定の理由として記録される（`internal/fixprguard/trust.go:93-95`・`:139-143`）。そのため、`ListWithin` が戻りの後に期限を確かめる（ステップ 1-4）。
-   **`interaction-limits` の上限切れ:** 共有の期限を過ぎた失敗は `unverifiable`（`timeout`）になる（`internal/fixprguard/limits.go:173-188`）。
-   **構築のガード:** `internal/fixprguard/construction_test.go:17-31` の `restrictedConstructors` と `zeroLiteralAllowed` が、ゼロ値を使えない型の構築を許す関数を列挙する。`BaseHead` は、ここに `ExpectedBaseHead` と `GitHub.ReadBaseHead` を構築を許す関数として足す。ゼロ値は「拒否された比べのもと」なので、空のリテラルも許す（ステップ 1-3）。本書はこのガードで構築を守る形を採る。`BaseHead` を葉のパッケージに移す形は採らない。
-   **引数の解釈:** 知らないサブコマンドは詳細のない `errUsage` で拒否される（`cmd/fixprguard/main.go:361-364`）。位置引数の数の誤りも詳細のない `errUsage` である（`main.go:409`）。後者に詳細を付ける（ステップ 2-2）。繰り返せるフラグは `multiFlags`（`main.go:304-313`）に並ぶ。`read`・`review`・`review-request` を足す。
-   **`env`:** `env`（`main.go:251-261`）に、全体の上限の欄はない。欄を足し、`osEnv`（`main.go:273-288`）が定数の 8 分を入れる（設計書 3.5）。
-   **`specs` を一巡するテスト:** `TestGhTargetEnvRejected`（`cmd/fixprguard/main_test.go:238`）と、`TestProtocolMismatch` が使う `validArgs`（`main_test.go:30`）は、`specs` のすべてのサブコマンドに行を求める。`pr-state` の行を足す（ステップ 2-3）。
-   **テストの偽の `gh`:** `cmdrunnertestutil.Fake.RunInput`（`internal/cmdrunner/testutil/mocks.go:61`）は文脈を見ない。一方、本物の実行器は、`exec.CommandContext`（`internal/cmdrunner/runner.go:146`）と `runGroup` の確かめ（`:181`）により、期限の切れた文脈ではコマンドを起動せずに `ctx.Err()` を包んだ誤りを返す。設計書 3.5 の「上限を過ぎた後にまだ呼んでいない項目は `gh` を起動しない」をテストで確かめるには、この振る舞いを再現する包みが必要である（ステップ 1-1）。
-   **テストの補助（そのまま使う）:** `internal/fixprguard/test_helpers.go` の `newTestGitHub`・`headStep`・`repoStep`・`includeStep`・`permissionStep`、`cmd/fixprguard/test_helpers.go` の `newTestRun`・`args`・`ghStep`・`headStep`・`repoStep` を使う。新しい補助は、必要になった分だけ同じファイルに足す。
-   **単独のサブコマンドの既存のテスト（変えない）:** `TestInteractionLimitsRun`（`main_test.go:482`）、`TestReviewStateRun`（`:600`）、`TestMentionsRun`（`:751`）、`TestCIChecksRun`（`:841`）、`TestCIChecks`（`internal/fixprguard/ci_checks_test.go:39`）、`TestHeadRequiresSameRepository`（`internal/fixprguard/github_test.go:116`）、`TestPRMentions`（`mentions_test.go:231`）。要件書 AC-18 の確かめに使う。
-   **文書のガードのテスト（直す）:** 設計書 7.4 の表のとおりである。行番号は `d671710e` でも同じである。
    -   `internal/devguard/fixpr_docs_test.go`: `TestRunprDocContract/head_before_checkout`（`:158-172`）、`TestFixprguardCallSites`（`:283-342`）
    -   `cmd/fixprguard/docs_test.go`: `checkDocumentedReviewer`（`:279-322`）、`TestDocumentedInvocationsParse`（`:353-385`）、`TestCheckDocumentedReviewer`（`:387-421`）、`TestGuideDescribesReviewerList`（`:471-505`）
    -   `TestGuideDescribesReviewerList` は、`--reviewer` を受け付けるサブコマンドのすべてについて、ガイドの見出しに `--reviewer LOGIN ...` を求める。`pr-state` は `list` の項目のために `--reviewer` を繰り返し受け付けるので、PR-2 でガイドの `pr-state` の見出しにこれを書く。
-   **文書の呼び出しと言及:** 次の検索で、状態確認のサブコマンドの名指しを列挙した。`rg -n 'fixprguard (head|interaction-limits|mentions|review-state|list|ci-checks)\b' .claude/commands docs/dev/guides CLAUDE.md AGENTS.md .agents`
    -   `runpr.md` のコードブロックの呼び出し: `:280`・`:305`・`:553`・`:562`・`:649`・`:733`・`:930`・`:931`・`:1147`・`:1552`・`:1576`・`:1577`・`:1641`。
    -   `runpr.md` の本文の言及: `:148`・`:153`・`:160`・`:165`・`:515`・`:568`・`:675`・`:755`・`:1024`・`:1259`・`:1593`・`:1637`・`:1697`・`:1753`。冒頭の説明（`:16-34`）とプレースホルダーの説明（`:44-63`）も、サブコマンドを名指しする。
    -   `fixpr.md`: 呼び出し `:423`・`:447`、言及 `:427`。
    -   ほかの文書: `.claude/commands/_lib/simple-process.md:399`・`:487`、`.claude/commands/_lib/pr-review-escalation.md:63-64`・`:90`。
    -   変えない文書: `CLAUDE.md:321`・`:570-572` は、`review-state` と `mentions` の読み取り（`review_state.go` と `mentions.go`）を例外として名指しする。`pr-state` の項目も同じ関数で読むので、文は正しいままである（設計書 1.2 の H-05）。`docs/dev/guides/fixprguard_guide.md` の単独のサブコマンドの例（`:96`・`:106`・`:282`・`:338`・`:437`・`:484`・`:1103`）は、単独のサブコマンドが残るので変えない（要件書 AC-18）。
-   **申し送り:** `implementation_handoff.md` はない。`design_handoff.md` の H-01〜H-05 は、設計書の付録 B にすべて記録されている。

### 1.4 計画の際に決めたこと（2026-12-10）

次の 3 つは、選択肢と推奨を示して人に問い、どれも人が推奨のとおり選んだ。どれもこのタスクの中で閉じる決定なので、ADR はない（`CLAUDE.md` の「Design decisions (ADR)」の基準で重要な決定に当たらない）。

1.  **PR を 3 つに分ける:** `internal/fixprguard`（PR-1）、`cmd/fixprguard` と利用ガイド（PR-2）、手順書の切り替え（PR-3）に分ける。
    -   理由: 信頼しない入力の新しい読み取り（`ReadBaseHead`）と head の一致の判定（PR-1）を、引数の検査・読む順序・出力・終了コード（PR-2）と分けて、それぞれ小さく見られるようにするためである。手順書の切り替えは、ツールの入れ直しの後にしかマージできないので、どの案でも別の PR にする。
    -   採らなかった案: 2 つの PR（ツール一式と手順書）に分ける案。ツールの PR が、テストを含めて大きくなる。
2.  **AC-22 は `_checks/` のスクリプトで確かめる:** `runpr.md` と `fixpr.md` の差分は十数か所、数百行に及ぶ見込みで、`requirements_process.md` の「`diff` verification」の記録した差分を読む形（小さい差分に限る）に合わない。スクリプトは、消した呼び出しと足した呼び出しの種類を機械的に確かめ、残りの差分を箇所ごとに出力する。変更の種類が要件書 AC-22 の一覧に当たるかは、その出力を PR のレビューで読む（`manual`）。
    -   採らなかった案: 記録した差分を読む案。
3.  **実地の確かめを入れる:** PR-3 で、入れ直した `fixprguard` の `pr-state` を、設計書 6.1 の場面ごとの項目の組で、実際の PR に対して 1 回ずつ実行し、終了コードと出力の形を記録する（7.3）。対象は PR-2 の PR（マージ済み）とする。PR-3 自身の PR は、記録を書く時点ではまだない。実行は読み取りだけのネットワーク操作で、実行の前に利用者の承認を求める（`CLAUDE.md` の「Tool Execution Safety」）。
    -   理由: ガードのテストは文書の呼び出しの形を、`cmd/fixprguard` のテストは偽の `gh` での振る舞いを確かめる。本物の GitHub の応答で全体の上限の中に収まることと、出力の形は、どちらのテストも確かめないためである。
    -   採らなかった案: 実地の確かめをしない案。

### 1.5 実装の際に決めたこと

まだない。

---

## 2. 実装ステップ

各ステップの完了条件は、そのステップで足すテストが通り、`make fmt`・`make test`・`make lint` が通ることである。各テストは、確かめる実装を壊して失敗することを確かめ、そのことをコミットメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。

### フェーズ 1: `internal/fixprguard` の判定と読み取り

#### ステップ 1-1: 期限の切れた文脈でコマンドを起動しない、テストの実行器の包み

-   **変更するファイル:** `internal/cmdrunner/testutil/mocks.go`、`internal/cmdrunner/testutil/mocks_test.go`
-   [ ] `cmdrunner.InputRunner` を包み、文脈の期限が切れていれば、包んだ実行器を呼ばずに `ctx.Err()` を包んだ誤りを返す関数を足す（1.3 の「テストの偽の `gh`」）。期限が切れていなければ、包んだ実行器に渡す。
-   [ ] 期限の切れた文脈で `Fake` の手順を消費しないこと、返す誤りが `errors.Is(err, context.DeadlineExceeded)` に当たること、期限の前は渡すことをテストする。

#### ステップ 1-2: 要求の公開の検査

-   **変更するファイル:** `internal/fixprguard/mentions.go`、`internal/fixprguard/review_state.go`、`internal/fixprguard/mentions_test.go`、`internal/fixprguard/review_state_test.go`
-   [ ] `validateMentionScanRequest` を `MentionScanRequest.Validate` にし、`PRMentions` はこれを呼ぶ（設計書 3.1・3.6）。
-   [ ] `ReviewStateRequest.Validate` を足し、`PRReviewState` の入口の検査（`review_state.go:527-532`）をこれに置き換える。
-   [ ] 公開した検査が、読み取りの関数の中の検査と同じ値を拒否することをテストする（設計書 7.1 の `Validate`）。既存の `TestParseObservedBotAndValidation` と `TestPRMentionsErrors` の行と重なる行は足さず、`ReviewStateRequest.Validate` の側と、公開の検査を直接呼ぶ行だけを足す。

#### ステップ 1-3: 比べのもとにする head（`BaseHead`・`ExpectedBaseHead`・`ReadBaseHead`）

-   **変更するファイル:** `internal/fixprguard/pr_state.go`（新規）、`internal/fixprguard/pr_state_test.go`（新規）、`internal/fixprguard/review_state.go`、`internal/fixprguard/construction_test.go`
-   [ ] `readHead` から `head.sha` を取り出す処理を関数に切り出し、`readHead` と `ReadBaseHead` が共有する（設計書 3.4）。`readHead` の振る舞い（`--include` と `Date` ヘッダの読み取りを含む）は変えない。
-   [ ] `BaseHeadFailure`・`BaseHead`・`ExpectedBaseHead`・`GitHub.ReadBaseHead` を足す（設計書 3.4・3.6）。リポジトリは `ghci.ResolveRepo` で求め、その失敗の理由を 1.3 のとおり `call-failed` か `rejected` に対応させる。
-   [ ] `construction_test.go` の `restrictedConstructors` に `BaseHead`（許す関数は `ExpectedBaseHead` と `GitHub.ReadBaseHead`）を、`zeroLiteralAllowed` に `BaseHead` を足す。欄を埋めたリテラルを許していない関数に書くとガードが失敗することを確かめる。
-   [ ] `ReadBaseHead` の拒否・失敗・受け付け・漏れを、設計書 7.3 の「比べのもとにする head の応答」の場合でテストする。`ExpectedBaseHead` が 40 桁の小文字の 16 進数でない値を `ErrInvalidInput` にすることもテストする。

#### ステップ 1-4: `CIChecksAt`・`ListWithin`

-   **変更するファイル:** `internal/fixprguard/pr_state.go`、`internal/fixprguard/pr_state_test.go`
-   [ ] `GitHub.CIChecksAt` を足す（設計書 3.4 の「`ci-checks` の扱い」）。比べのもとがないときは `gh` を呼ばず、失敗の種類に応じた `unreadable` を返す。
-   [ ] `GitHub.ListWithin` を足す（設計書 3.5 の `list`）。
-   [ ] `CIChecksAt` と `ListWithin` を、設計書 7.1 のとおりテストする。`ListWithin` のテストは、権限の照会の途中で期限を過ぎる手順を、ステップ 1-1 の包みで作る。比べのもとがない `CIChecksAt` のテストは、偽の `gh` に手順を 1 つも渡さずに呼び、呼び出しがないことを確かめる。

#### ステップ 1-5: head の一致の判定

-   **変更するファイル:** `internal/fixprguard/pr_state.go`、`internal/fixprguard/pr_state_test.go`
-   [ ] `HeadMatchResult`・`HeadMatchReason`・`HeadMatch`・`HeadMatchInput`・`JudgeHeadMatch` を足す（設計書 3.4・3.6）。列挙は `MarshalText` で文字列にし、値の一覧を返す `HeadMatchResults()`・`HeadMatchReasons()` を持たせる（設計書 3.6 の末尾）。
-   [ ] `JudgeHeadMatch` を、設計書 7.1 の場合を含む表のテストで確かめる。規則ごとに、その規則だけが当たる入力にする。

#### ステップ 1-6: 全体の上限を過ぎたときの結果と、パッケージの説明

-   **変更するファイル:** `internal/fixprguard/pr_state_test.go`、`docs/dev/conventions/package_reference.md`
-   [ ] 期限の切れた文脈で、`Head`・`InteractionLimits`・`PRMentions`・`PRReviewState`・`ListWithin`・`CIChecks`・`ReadBaseHead` を呼び、それぞれが設計書 3.5 の上限切れの結果を返すことをテストする（要件書 AC-23）。偽の `gh` はステップ 1-1 の包みで包み、`gh` を起動しないことも確かめる。
-   [ ] `package_reference.md` の `internal/fixprguard` の行に、新しい公開の名前（`GitHub.ReadBaseHead`（`BaseHead`・`ExpectedBaseHead`）、`GitHub.CIChecksAt`、`GitHub.ListWithin`、`JudgeHeadMatch`（`HeadMatch`・`HeadMatchInput`）、`MentionScanRequest.Validate`、`ReviewStateRequest.Validate`）と、設計書 3.4〜3.6 への参照を足す。

### フェーズ 2: `pr-state` サブコマンドと利用ガイド

#### ステップ 2-1: 単独のサブコマンドの要求の組み立てを切り出す

-   **変更するファイル:** `cmd/fixprguard/main.go`
-   [ ] `reviewState`・`mentions`・`ciChecks`・`list` の要求の組み立て（`ReviewStateRequest`・`MentionScanRequest`・`CIChecksRequest`・`Reviewers`）を、GitHub を呼ばない関数に切り出す。単独のサブコマンドはこれを呼ぶ（設計書 3.1 の「値の検査の共有」）。
-   [ ] 既存の単独のサブコマンドのテスト（1.3）が、変えずに通ることを確かめる。

#### ステップ 2-2: 位置引数の誤りの診断に詳細を付ける

-   **変更するファイル:** `cmd/fixprguard/main.go`、`cmd/fixprguard/main_test.go`
-   [ ] `readPositional` の数の誤り（`main.go:409`）に詳細を付ける（設計書 4.2）。終了コードと標準出力は変えない。
-   [ ] 位置引数の誤りの診断が詳細のない `usage` の 1 行でないこと、知らないサブコマンドと引数のない呼び出しの診断が `fixprguard: usage (see docs/dev/guides/fixprguard_guide.md)` の 1 行であることをテストする（要件書 AC-19）。

#### ステップ 2-3: `pr-state` の引数の検査

-   **変更するファイル:** `cmd/fixprguard/pr_state.go`（新規）、`cmd/fixprguard/pr_state_test.go`（新規）、`cmd/fixprguard/main.go`、`cmd/fixprguard/main_test.go`
-   [ ] `pr-state` の `spec`、フラグ `read`・`review`・`review-request`（`multiFlags` に足す）、項目の列挙 `prStateItem` と `prStateItems()` を足す（設計書 3.1・3.6）。
-   [ ] 引数の検査と要求の組み立てを、GitHub を呼ばない 1 つの関数にまとめ、形の検査と値の解析の 2 段に分ける（設計書 3.1 の「GitHub を呼ぶ前にすべて検査する」）。形の検査は、PR-3 のガードのテストが文書の呼び出しに使うので、関数として呼べるようにする。
-   [ ] 設計書 3.1 の使い方の誤りのそれぞれで、終了コード `2`、標準出力が空、`gh` の呼び出しが 0 回であることをテストする（要件書 AC-04）。
-   [ ] `TestGhTargetEnvRejected` の `lines` と `validArgs` に `pr-state` の行を足す。

#### ステップ 2-4: `pr-state` の読み取り・出力・終了コード

-   **変更するファイル:** `cmd/fixprguard/pr_state.go`、`cmd/fixprguard/pr_state_test.go`、`cmd/fixprguard/main.go`、`cmd/fixprguard/test_helpers.go`
-   [ ] `env` に全体の上限の欄を足し、`osEnv` は定数の 8 分を入れる。テストの `newTestRun` は短い値を入れられるようにする（設計書 3.5）。
-   [ ] 設計書 3.5 の順序で項目を読み、3.3 の出力と 4.1 の終了コード・標準エラーの診断を組み立てる。`head` の止まる結果、項目の関数が返す `ErrInvalidInput`、出力を書けないときの扱いは、設計書 3.3・3.5・4.1 のとおりにする。
-   [ ] 設計書 7.2 と 7.3 の `pr-state` のテスト（単独との一致、指定しない項目、`head` が止まったとき、比べのもとにする head、終了コードと診断、全体の上限、出力に本文を入れない、fork の PR）を足す。単独との一致は、同じ偽の `gh` の応答で単独のサブコマンドを実行し、その標準出力と `items` の項目を JSON の値として比べる。全体の上限のテストは、ステップ 1-1 の包みと短い上限で作る。

#### ステップ 2-5: 利用ガイドと値の表のテスト

-   **変更するファイル:** `docs/dev/guides/fixprguard_guide.md`、`cmd/fixprguard/docs_test.go`
-   [ ] 4 章の共通の約束の表に、`pr-state` が受け付けるフラグ（`--read`・`--review`・`--review-request`）を足す（要件書 AC-24）。終了コードの表に、終了コード `1` の `pr-state` の出力（設計書 4.1）を足す。終了コード `2` の古いツールの手がかりに (d) を足し、(c) の文を直す（設計書 4.2）。
-   [ ] 5 章に `pr-state` の節を足す。見出しは `--reviewer LOGIN ...` を含む形にする（1.3）。節には、項目と指定のしかた、出力、head の一致の結果、読む順序、全体の上限、終了コード、副作用を書く（要件書 AC-24）。
-   [ ] `TestGuideListsCIChecksValues`（`docs_test.go:194`）と同じ形で、ガイドの `pr-state` の節の値の表（項目の名前、`headMatch` の `result` と `reason`）を、`prStateItems()`・`HeadMatchResults()`・`HeadMatchReasons()` と照らすテストを足す（設計書 7.4 の末尾）。
-   [ ] `TestGuideDescribesReviewerList` が `pr-state` の見出しで通ることを確かめる。

### フェーズ 3: 手順書の切り替え

このフェーズは、PR-2 のマージの後、利用者が `main` から `make install-fixprguard` を実行してから始める（1.2）。

#### ステップ 3-1: `runpr.md` の切り替え

-   **変更するファイル:** `.claude/commands/runpr.md`
-   [ ] 1.3 のコードブロックの呼び出しを、設計書 6.1 の表の場面ごとの項目の組の `pr-state` に置き換える。値のフラグは設計書 3.2 のプレースホルダーで書き、すべての呼び出しに 9 分の時間の上限を付けることを書く（設計書 3.5）。
-   [ ] 出力の読み方を、設計書 4.3 のとおりに書く（出力の形の確かめ、項目の結果を読む位置、規則を当てる順序、`headMatch` の表）。ステップ 3 の到着時の流れは、設計書 6.2 のとおりに書く。
-   [ ] ステップ 1 に、終了コード `2` の古いツールの案内を書く（設計書 4.2）。
-   [ ] 1.3 の本文の言及を、`pr-state` の出力の項目から読む形に書き換える。冒頭の説明、プレースホルダーの説明（`<review>`・`"<review-request>"` を足す。設計書 3.2）、「Authorization」の段落（`pr-state` を名指しする。要件書 AC-25）も直す。
-   [ ] 要件書 AC-22 の一覧に当たらない変更をしない。

#### ステップ 3-2: `fixpr.md` の Phase 0 の切り替え

-   **変更するファイル:** `.claude/commands/fixpr.md`
-   [ ] 設計書 6.3 のとおり、`_context.md` の「PR reviewers」の表を読む手順を interaction limits の確認の前に移し、`--read interaction-limits --read mentions` の `pr-state` を 1 回呼ぶ。結果の読み方、時間の上限、古いツールの案内も、設計書 6.3 のとおりに書く。
-   [ ] `fixpr.md:427` の言及を書き換える。

#### ステップ 3-3: ほかの文書

-   **変更するファイル:** `.claude/commands/_context.md`、`.claude/commands/_lib/harness.md`、`.claude/commands/_lib/simple-process.md`、`.claude/commands/_lib/pr-review-escalation.md`
-   [ ] `_context.md` の「Guard tool」の行に `pr-state` を名指しする（要件書 AC-25）。
-   [ ] `_lib/harness.md` の OpenCode の規則 4 に、1 つのコマンドの時間の上限の付け方を足す（設計書 3.5 の OpenCode の項目。適用は `pr-state` の呼び出しに限る）。
-   [ ] `_lib/simple-process.md:399`・`:487` と `_lib/pr-review-escalation.md:63-64`・`:90` を、設計書 6.1 の「ほかの文書の名指し」のとおりに直す。

#### ステップ 3-4: 呼び出し箇所のガードのテスト

-   **変更するファイル:** `internal/devguard/fixpr_docs_test.go`、`cmd/fixprguard/docs_test.go`
-   [ ] 設計書 7.4 の表の 5 行のとおりに直す。`TestFixprguardCallSites` は、ステップ（`fixpr.md` は Phase 0）ごとに `--read` の値の集まりを確かめ、`runpr.md` と `fixpr.md` のコードブロックに単独の 6 つのサブコマンドの呼び出しがないことも確かめる。
-   [ ] `TestDocumentedInvocationsParse` は、`pr-state` の呼び出しをステップ 2-3 の形の検査に通す。`checkDocumentedReviewer` と `TestCheckDocumentedReviewer` に、`pr-state` の 5 つの値のフラグのプレースホルダー（設計書 3.2）の行を足す。
-   [ ] 直したテストが、場面の項目を 1 つ消した文書と、単独のサブコマンドの呼び出しを 1 つ残した文書で失敗することを確かめる。

#### ステップ 3-5: AC-22 の差分の確かめと実地の確かめ

-   **変更するファイル:** `docs/tasks/0158_runpr_state_batch/_checks/ac22_diff.sh`（新規）、`docs/tasks/0158_runpr_state_batch/03_implementation_plan.md`（7.2・7.3 の記録）
-   [ ] 7.2 の一時的なスクリプトを書き、破壊の確かめと、PR 作成の前の実行をして、記録を書く。
-   [ ] 利用者の承認を得て、7.3 の実地の確かめを実行し、記録を書く。

---

## 3. 実装順序とマイルストーン

### 3.1 依存関係と順序

-   フェーズ 1 → フェーズ 2 → フェーズ 3 の順に実装する。フェーズ 2 はフェーズ 1 の関数を呼ぶ。フェーズ 3 のガードのテストは、フェーズ 2 の形の検査を呼ぶ。
-   フェーズ 3 の前に、利用者が `main` から `fixprguard` を入れ直す（1.2）。
-   ステップ 1-1 の包みは、ステップ 1-4・1-6・2-4 のテストが使うので、フェーズ 1 の最初に置く。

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

### 4.4 互換性

-   単独の 6 つのサブコマンドの既存のテストは、変えずに通る（要件書 AC-18）。ステップ 2-1 の切り出しの後もそのまま通ることを確かめる。
-   プロトコル番号は変えない。PR-1・PR-2 の後も、`main` の手順書は単独のサブコマンドで動く。

---

## 5. リスク管理

| リスク | 対策 |
|---|---|
| 利用者がツールを入れ直す前に PR-3 がマージされ、古いツールの `/runpr` が最初の呼び出しで止まる | PR-3 の自動送信を `hold` にし、フェーズ 3 の冒頭に入れ直しを書く（1.2）。止まっても、手順書が古いツールとして案内する（ステップ 3-1） |
| `pr-state` のブランチからツールを入れてしまい、`main` に入った後の取り決めと食い違う | `main` に入っていないブランチからツールを入れない（設計書 5.2 の残る危険）。PR-3 の実地の確かめは、`main` から入れ直したツールで行う |
| `runpr.md` の書き換えが、要件書 AC-22 の一覧にない振る舞いの変更を含む | 7.2 のスクリプトで呼び出しの種類を機械的に確かめ、残りの差分を箇所ごとに出力して、PR のレビューで読む |
| 全体の上限 8 分が、本物の GitHub で足りない | 実地の確かめ（7.3）で所要時間を記録する。足りなければ、上限の変更を決定の変更として扱う |
| 単独のサブコマンドの切り出し（ステップ 2-1）で、単独の振る舞いが変わる | 既存の単独のテストを変えずに通す（4.4） |
| 入れ子の出力の止まる結果を、軽いモデルの呼び出し側が読み落とす | 設計書 5.2 の残る危険として受け入れる。止まるべき項目をツールが列挙する形は #1384 で検討する |

---

## 6. 実装チェックリスト

-   [ ] フェーズ 1（ステップ 1-1〜1-6）
-   [ ] フェーズ 2（ステップ 2-1〜2-5）
-   [ ] 利用者が `main` から `fixprguard` を入れ直した
-   [ ] フェーズ 3（ステップ 3-1〜3-5）

---

## 7. 受け入れ基準の検証

### 7.1 検証の表

テストの名前は予定の名前で、実装のときに変えたら、この表を同じ commit で直す。

| AC | 種類 | 検証 |
|---|---|---|
| AC-01 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateMatchesStandalone`（6 項目を指定した出力が `protocol` と各項目を持つ 1 行の JSON） |
| AC-02 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateReadsOnlyRequestedItems`（偽の `gh` が、指定しない項目の呼び出しを受けない） |
| AC-03 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateUsage`（受け付ける組み合わせ。複数の `--review`、`--head` と `--read review-state` の組を含む）、`TestPRStateMatchesStandalone`（2 つの行の `review-state`） |
| AC-04 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateUsageErrors` |
| AC-05 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateMatchesStandalone`、`TestPRStateBaseHead`（`ci-checks` に期待する head を渡したときの単独との一致） |
| AC-06 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateMatchesStandalone`（読めない結果と止まる結果を含む）、`TestPRStateItemFailureIsolated`、`internal/fixprguard/pr_state_test.go::TestDeadlineResults` |
| AC-07 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateOutputHasNoBody`、`internal/fixprguard/pr_state_test.go::TestReadBaseHead`（拒否の中身が漏れない） |
| AC-08 | test・manual | `internal/fixprguard/pr_state_test.go::TestReadBaseHead`（`head.sha` のほかのメンバーを読まない）、`TestJudgeHeadMatch`。`CLAUDE.md` を変えないことは設計書 1.2 の決定で、PR のレビューで読む |
| AC-09 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateHeadStop`（fork の PR で、ほかの項目と比べのもとにする head の `gh` の呼び出しがない） |
| AC-10 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateMatchesStandalone`（`head` を指定しない `list` の `cross-repository` を含む） |
| AC-11 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateBaseHead`、`internal/fixprguard/pr_state_test.go::TestJudgeHeadMatch` |
| AC-12 | test | `internal/fixprguard/pr_state_test.go::TestCIChecksAt`、`cmd/fixprguard/pr_state_test.go::TestPRStateBaseHead` |
| AC-13 | test | `internal/fixprguard/pr_state_test.go::TestJudgeHeadMatch` |
| AC-14 | test | `internal/fixprguard/pr_state_test.go::TestJudgeHeadMatch`、`cmd/fixprguard/pr_state_test.go::TestPRStateReadsOnlyRequestedItems`（`review-state` も `ci-checks` もないとき `headMatch` がない） |
| AC-15 | test | `internal/fixprguard/pr_state_test.go::TestReadBaseHead` |
| AC-16 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateExitCodes` |
| AC-17 | test | `cmd/fixprguard/pr_state_test.go::TestPRStateExitCodes`（標準エラーの 1 行の診断） |
| AC-18 | test | 既存の単独のサブコマンドのテスト（1.3 の一覧）を変えずに `make test` で通す |
| AC-19 | test・manual | `cmd/fixprguard/main_test.go::TestUsageDiagnosticDetail`（ステップ 2-2）。利用ガイドの (c)・(d) と、`runpr.md` のステップ 1・`fixpr.md` の Phase 0 の案内の文は PR のレビューで読む |
| AC-20 | test・manual | `internal/devguard/fixpr_docs_test.go::TestRunprDocContract/head_before_checkout`、`TestFixprguardCallSites`、`cmd/fixprguard/docs_test.go::TestDocumentedInvocationsParse`。到着時の流れ（設計書 6.2）の文は PR のレビューで読む。7.3 の実地の確かめ |
| AC-21 | test・manual | `internal/devguard/fixpr_docs_test.go::TestFixprguardCallSites`（Phase 0 の `pr-state` が `interaction-limits` と `mentions` を読む）。`_context.md` を読む手順の位置と止まる規則の文は PR のレビューで読む |
| AC-22 | diff・manual | `docs/tasks/0158_runpr_state_batch/_checks/ac22_diff.sh`（7.2 の記録）。出力した差分の箇所が要件書 AC-22 の一覧に当たるかは、PR のレビューで読む |
| AC-23 | test・manual | `internal/fixprguard/pr_state_test.go::TestDeadlineResults`、`cmd/fixprguard/pr_state_test.go::TestPRStateDeadline`。手順書の 9 分の時間の上限と `_lib/harness.md` の規則の文は PR のレビューで読む |
| AC-24 | static・manual | `cmd/fixprguard/docs_test.go::TestGuideListsPRStateValues`、`TestGuideDescribesReviewerList`。節の文は PR のレビューで読む |
| AC-25 | manual | `_context.md` の「Guard tool」の行と `runpr.md` の「Authorization」の段落の文を、PR のレビューで読む |
| AC-26 | manual | ADR-0015 の決定 4 の文を、PR のレビューで読む（要件書の PR で足してあり、本書では変えない） |

### 7.2 一時的なスクリプト

`requirements_process.md` の「Temporary scripts (`_checks/`)」と「`diff` verification」に従う。スクリプトは shell で書く。

**一時的なスクリプトの記録（`ac22_diff.sh`）**

-   **スクリプト:** `docs/tasks/0158_runpr_state_batch/_checks/ac22_diff.sh`。目的は、`.claude/commands/runpr.md` と `.claude/commands/fixpr.md` の、merge-base と比べる commit の差分が、要件書 AC-22 の一覧の変更に限られることを確かめる材料を出すことである。確かめる AC は AC-22 である。
-   **確かめ:**
    -   `removed-calls`: 差分で消した行のうち、`fixprguard ` で始まる行（行頭の空白と `>` を除く）が、状態確認の 6 つのサブコマンドの呼び出しだけである。
    -   `added-calls`: 差分で足した行のうち、`fixprguard ` で始まる行が、`pr-state` の呼び出しだけである。
    -   `hunks`: 上の 2 つに当たらない差分の箇所を、ファイルと箇所ごとに出力する。この出力は PR のレビューで読む。

    各確かめは、少なくとも 1 つの壊し方で失敗すること。
-   **予定の実行:**
    -   PR-3 の PR を作る前（`/runplan` が実行する）。
    -   マージの直前（PR のレビューが終わった後、`/runpr` を走らせる人がエージェントに指示して実行し、記録を commit する）。
-   **テスト:** commit しない。
-   **破壊の記録:** （`/runplan` が記入する）
-   **実行の記録:** （実行した者が記入する。出力と 2 つの commit の ID は、下の差分の記録に書く）

差分の記録（AC-22）:

-   比べるパス: `.claude/commands/runpr.md`、`.claude/commands/fixpr.md`
-   Merge-base: （記入する）
-   比べた commit: （記入する）

### 7.3 実地の確かめの記録（PR-3 で記入）

-   **実行する者と時:** PR-3 のブランチで、利用者が `main` から入れ直した `fixprguard` を使い、ステップ 3-5 で、利用者の承認を得てから実行する。
-   **対象:** PR-2 の PR（マージ済み）。
-   **実行する組:** 設計書 6.1 の表の場面ごとの `--read` と `--head` の組を、それぞれ 1 回。値のフラグは `_context.md` の表から展開する。
-   **記録すること:** 場面、終了コード、出力の最上位のメンバー（`items` の鍵、`notRead`、`deadlineExceeded`、`headMatch` の `result` と `reason`）、所要時間。出力に本文は入らないが、記録には上の値だけを書く。

（記入する）

---

## 8. 完了基準

-   要件書のすべての AC が、7.1 の検証で確かめられている。
-   `make test` と `make lint` が通る。
-   7.2 の差分の記録と、7.3 の実地の確かめの記録がある。
-   `runpr.md` と `fixpr.md` のコードブロックに、単独の 6 つのサブコマンドの呼び出しがない（ステップ 3-4 のガードのテスト）。

---

## 9. 次のステップ

-   本書のレビューと承認の後、`/runplan 0158` で PR-1 から実装する。
-   PR-2 のマージの後、利用者が `main` から `make install-fixprguard` を実行し、PR-3 を始める。
-   #1378（`mentions` の読み取りの並列化）の後、項目を並べて読むかを決める（設計書 9 章）。
