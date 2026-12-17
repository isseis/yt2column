# 実装計画書：マージの前のクロスチェックを起動できない文脈の /runpr を止め、Claude Code で走らせる

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-17 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** 承認済みの [01_requirements.md](01_requirements.md)（以下「要件」）と [02_architecture.md](02_architecture.md)（以下「設計」）に従い、次の 2 つを実装する。

-   起動できない文脈の `/runpr` が、見ていないコミットがあるときにマージの前のクロスチェックの前で止まるようにする（F-001・F-002）。
-   staff が、止まった `/runpr` の後に Claude Code の pane へ `/runpr` を送るようにする（F-003）。

あわせて、今の振る舞いを述べる文書を合わせる（F-004）。

**実装方針:**

-   **設計の契約を写す:** 起動の確かめの入る条件と決め方、止まるときにしないこと、報告の形、送り先の表の行、`no_threads_unasked` の条件、遷移の表、待ち受けの上限、止まる理由の詳細は、設計 3 章と 4 章のとおりにする。本書は、それをどの順に、どのファイルで作り、何で確かめるかを決める。手順の文の言い回し、誤りの文、テストの表の行は、書くときに決める。
-   **PR は設計 8 章のとおり 2 つにする:** PR-1 は手順の文書だけを変え、コードを変えない。PR-2 は staff の側のコード、送り先の表、文書を変える。
-   **表の読み取りの移動を先に、別のコミットで行う:** PR-2 の最初のステップで、「Harness model mapping」の読み取りを `internal/harnessmapping` に移す。振る舞いを変えない移動なので、判定のツールの今のテストを変えずに通すことで確かめる。移動と `decide-launcher.sh` の `EXTRACT_PATHS` の変更は、同じコミットに入れる（設計 8 章）。
-   **送り先の表の行と chief の読み取りは同じコミットに入れる:** どちらかだけでは、表を読むテスト（`internal/chief/routing_test.go`）が通らない（設計 8 章、H-04）。
-   **プロトコル番号:** `CLAUDE.md` の「Protocol numbers」に従い、本書は上げた後の番号を書かず、「`main` の値 + 1」と書く。今の値は `16` である（`internal/chief/records.go:29`、コミット `3ef8fee21`）。

### 1.1. 既存コード調査結果

コミット `3ef8fee21` で読んだ。設計が引く行番号は、設計を書いたコミット `55514f1fb` のものである。そのうち `.claude/commands/runpr.md` と `.claude/commands/_lib/cross-check-review.md` の行は、その後の変更でずれた。以下は `3ef8fee21` の行番号である。

**手順の文書（PR-1）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `.claude/commands/runpr.md:838-935` | ステップ 3 の「Merge gate」。項目 1（条件）、項目 2（`review-begin`）、項目 3（Entry 5）、項目 4（`review-push`）、項目 5（Back） | 項目 1 と 2 の間に起動の確かめを足す。項目 3 に、Entry 5 が「起動できない」を返したときの扱いを足す（ステップ 1-1） |
| `.claude/commands/runpr.md:926-932` | 項目 5 の「On a harness that cannot launch … records `not run agent-cannot-call` and the run goes on」 | F-001 の振る舞いに置き換える（ステップ 1-1、AC-18） |
| `.claude/commands/runpr.md:1531-1544` | 種類 17。`呼べない` のときに `（Claude Code で /runpr を走らせると実行される）` を添える | 添え書きを、ブランチに残る古い記録だけを指す文に改める（ステップ 1-1、AC-18、設計 3.2） |
| `.claude/commands/runpr.md:1528` | 種類 13 の `呼べない`（`agent-cannot-call`） | 変えない。古い記録を読むために残す（要件 4.4） |
| `.claude/commands/runpr.md:2050-2059` | 手順 5 の NEXT の行の定義。NEXT の行は手順 5 の報告にだけ書く | 変えない。止まった報告には NEXT の行を書かない（設計 3.2） |
| `.claude/commands/_lib/cross-check-review.md:255-261` | 起動の手順のステップ 2 の表。1 行目は「merge gate と、merge check の git の失敗の代わりの standalone path が来る」と書く | 1 行目から merge gate を外し、2 行目と合わせて、merge gate ではこの表で記録せずに呼び出し元へ返すことを書く（ステップ 1-2、AC-17） |
| `.claude/commands/_lib/cross-check-review.md:777-794` | Entry 5 のステップ 3。起動できないと STATUS を `not run agent-cannot-call` にしてステップ 5 へ進む（`:789-791`） | 記録の commit を作らず、ワーカーもタイマーも起動せずに「起動できない」を返す形に改める（ステップ 1-2、AC-06、設計 3.1.1） |
| `.claude/commands/_lib/cross-check-review.md:806-818` | Entry 5 のステップ 5 の「the same for `not run agent-cannot-call`」 | merge gate では `agent-cannot-call` の記録を作らないので、この括弧を外す（ステップ 1-2） |
| `.claude/commands/_lib/cross-check-review.md:1118-1119` | 「Record lines」の `agent-cannot-call` の説明 | merge gate ではこの理由を書かないこと、古い記録には残りうることを足す（ステップ 1-2、AC-17） |
| `.claude/commands/_lib/cross-check-review.md:496-505`・`:626-628`・`:1184` | 重い側の Antigravity の merge check の git の失敗、merge check の `high`、merge の後の確認の `agent-cannot-call` | 変えない。どれも merge gate ではない（設計 2.2 の `harness-antigravity.md` の行） |
| `.claude/commands/_lib/harness.md:259-272` | 「OpenCode Fallback Rules」の 8。クロスチェックの部分レビューは `not run agent-cannot-call` | merge gate では記録せずに止まることを足す（ステップ 1-3、AC-17） |
| `.claude/commands/_lib/harness-antigravity.md:293-297`・`:317-321` | `Launch` `none` の行の段落、`swarm` を宣言していないセッションの規則 | merge gate では記録せずに止まることを足す。ほかの経路は変えない（ステップ 1-3、AC-17） |
| `docs/dev/guides/review_system.md:474`・`:539` | 「マージの前のクロスチェックは引き継がない」の項、レビューの表のマージの前のクロスチェックの行の利用枠の列 | F-001 の振る舞いに改める（ステップ 1-4、AC-17） |
| `CLAUDE.md:327-329` | 「Claude Commands」の「the merge gate records `not run` and the escalation counts those commits as unseen」 | F-001 の振る舞いに改める（ステップ 1-4、AC-17） |
| `docs/dev/adr/0013-review-setup.md:122`・`0042-implementation-model-tiers.md:70`・`0050-fable-partial-review.md:159`・`0055-harness-independent-commands.md:38` | `#1427` を指す食い違いの文 | PR-1 で消す（ステップ 1-4）。消すのは編集上の訂正である（`docs/dev/conventions/adr.md` の「Discrepancy statements」） |
| `docs/dev/adr/0013-review-setup.md:85` | `#1255` を指す食い違いの文 | 変えない。このタスクのものではない |
| `docs/translation_glossary.md:229` ほか | 「runpr のワークフロー」。「起動できない文脈」の項はない | PR-1 で「起動できない文脈」を足し、PR-2 で「Claude Code の runpr の手順」を足して「runpr のワークフロー」を改める（ステップ 1-4・2-5） |

ADR-0013・ADR-0042・ADR-0050・ADR-0055 の決定と「結果」は、要件定義書の PR でもう F-001 に合わせてある（たとえば `docs/dev/adr/0050-fable-partial-review.md:134`・`:154`、`0013-review-setup.md:121`、`0042-implementation-model-tiers.md:69`・`:132`）。PR-1 で変えるのは食い違いの文だけで、ほかの記述は読んで F-001 と合うことを確かめる。

`runpr.md` の staff mode（`:202-236`）は、マージの前のクロスチェックに差分を持たない。起動の確かめを足せば、`--staff` の `/runpr` も同じ項目を通る（AC-04）。`runpr.md` を読む文書のテスト（`cmd/fixprguard/docs_test.go` の `fixprguard` の呼び出しの確かめ、`internal/chief/runpr_next_doc_test.go` の NEXT の行の例）は、呼び出しの形と NEXT の例を変えないので変わらない。

**判定のツールの表の読み取り（PR-2）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `internal/decide/harness_mapping.go:64-231` | `parseHarnessMapping`・`parseMappingRow`・`validateMappingRow`・`validateMappingPattern`、型 `harnessRow`・`harnessMapping`、定数 `roleHigh`・`roleCrossCheck`・`roleCrossCheckLight`・`launchAgent`・`launchNone` | 表の読み取りと検査を `internal/harnessmapping` に移す（ステップ 2-1、設計 3.7） |
| `internal/decide/harness_mapping.go:233-244` | `highAgentPatterns` | 判定のツールに残し、`Rows` を使う形にする（ステップ 2-1） |
| `internal/decide/harness_mapping.go:246-285` | `isHeadingLine`・`isMappingHeading`・`isPipeLine`・`isValidModelName`、定数 `minCodeSpanLen`・`asciiPrintableMin`・`asciiPrintableMax`、`mappingTableState`・`tableBefore`・`tableInside`・`tableAfter`、`mappingRowPrefix`・`mappingRowSuffix`・`mappingCellSep` | `model_families.go:41-134`・`review_records.go:1616`・`:2562`・`high_review.go:580` も使う。判定のツールの別のファイルに残す（ステップ 2-1、設計 3.7）。`internal/harnessmapping` には、自分が使う分を持たせる |
| `internal/decide/review_records.go:1891-1910` | `parseHarnessMapping` と `mapping.rows` から、役割ごとのパターンを集める | `harnessmapping.Parse` と `Rows` を使う（ステップ 2-1） |
| `internal/decide/high_review.go:198-202` | `parseHarnessMapping` と `highAgentPatterns` | `harnessmapping.Parse` を使う（ステップ 2-1） |
| `internal/decide/high_review.go:99-106` | `errMsg` は前置きを 1 つだけ除く | 表の読み取りの誤りを `errContextDoc` で包むとき、`ErrMapping` の前置きを除き、今と同じ標準エラーの文にする（ステップ 2-1、設計 3.7） |
| `internal/decide/harness_mapping_test.go` | 表の文法のテスト。誤りの文の一部を比べる行がある（`:145`） | 表の文法のテストを `internal/harnessmapping` に移す。誤りは `errors.Is(err, ErrMapping)` で見分ける。`highAgentPatterns` のテストは判定のツールに残す（ステップ 2-1） |
| `.claude/commands/_lib/decide-launcher.sh:49-62` | `EXTRACT_PATHS` | `internal/harnessmapping` を足す（ステップ 2-1） |
| `internal/godepstest/godepstest_test.go:120-136` | `./internal/decide` の依存の一覧を値で持つ | `internal/harnessmapping` を足す（ステップ 2-1） |
| `internal/devscripts/decide_launcher_test.go:468-494` | `TestDecideLauncherOfflineAndStdlibOnly` が `EXTRACT_PATHS` を読み、`./cmd/decide` の依存と比べる | 変えない。一覧を値で持たないので、`EXTRACT_PATHS` に足せばこのテストが比べる。設計 2.2 はこのファイルを「変更」とするが、変える箇所がない。設計の表を本書と同じ PR で直す（1.2 の 2 つ目の決定） |
| `docs/dev/conventions/package_reference.md:135`・`:140` | `internal/decide`・`internal/modelpattern` の行 | `internal/harnessmapping` の行を足す（ステップ 2-1） |
| `CLAUDE.md:994-1000` | 「Declare, don't infer」の判定のツールの例外（`internal/decide`、`internal/planmarker`、`internal/modelpattern`） | 範囲に `internal/harnessmapping` を足す（ステップ 2-1、設計 2.2） |

**chief と staff のツール（PR-2）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `internal/chief/paneinput/paneinput.go:190-217` | `RouteKey` と `RouteKeys()`。`RouteRunpr` の次は `RouteMergemain` | `RouteRunprMergeGate` を `RouteRunpr` の次に足す（ステップ 2-2） |
| `internal/chief/paneinput/paneinput.go:707-715` | `NewStaffRunpr(pr)`。送り先は `RouteRunpr` に固定 | 送り先の行を引数に取り、`RouteRunpr` と `RouteRunprMergeGate` だけを受け付ける（ステップ 2-2、設計 3.5） |
| `internal/chief/routing.go:31-44`・`:165-197` | `routingRows` と `ParseRouting`。すべての `RouteKeys()` の行と staff の行がちょうど 1 回ずつあることを求める | `runpr-merge-gate` を `routingRows` に足す（ステップ 2-2） |
| `internal/chief/routing.go:328-337` | `ReadRoutingAt` が `origin/main` の `_context.md` を `git show` で読む | 同じ読み方で「Harness model mapping」も読む（ステップ 2-3） |
| `internal/chief/staff_workflow.go:37-115` | `WorkflowStep`（`None`・`Runpr`・`Fixpr`）、`parseWorkflowStep`、`AssignmentOutcome`、`parseAssignmentOutcome` | 手順と結果を足す（ステップ 2-3、設計 3.5） |
| `internal/chief/staff_workflow.go:209-251` | `StepSpec`（`command`・`source`・`row`）と `Command`。`Command` は `NewStaffRunpr(pr)` を呼ぶ | `wait` を足し、`Command` は送り先の行を `NewStaffRunpr` に渡す（ステップ 2-3） |
| `internal/chief/staff_workflow.go:298-327` | `runprWorkflow()` の手順と遷移の表 | 設計 3.5 の行を足す（ステップ 2-3） |
| `internal/chief/staff.go:30-31`・`:1624-1629` | `staffRunprWait`（120 分）・`staffFixprWait`（60 分）と、`awaitEnd` の手順ごとの分岐 | 上限を `StepSpec` の宣言から引く形に改める（ステップ 2-3、設計 3.5） |
| `internal/chief/staff.go:926-1005` | `decide`。PR の状態とスレッドから結果を決めて `runprWorkflow().Decide` を呼ぶ | `no_threads_unasked` を求める関数を呼ぶ（ステップ 2-4、設計 3.4） |
| `internal/chief/staff.go:1777-1862` | `result`。`origin/main` を fetch しない | 同じ関数で結果を求める。`origin/main` は fetch せず、手元の `refs/remotes/origin/main` から読む（ステップ 2-4、設計 3.4） |
| `internal/chief/staff.go:1762-1770` | `agentKindOf` | 依頼の `agent` を読むのに使う（ステップ 2-4、設計 3.4） |
| `internal/chief/staff.go:1123-1124`・`:1410-1422` | `destination` で pane を選べないと `no_pane`（`pane_ambiguous`） | 手順が `runpr_merge_gate` のときは詳細を `merge_gate_pane_ambiguous` にする（ステップ 2-4、設計 3.6） |
| `internal/chief/staff.go:65-100` | 止まる理由の詳細の定数 | `harness_mapping_unreadable`・`merge_gate_pane_ambiguous` を足す（ステップ 2-4、設計 4.2） |
| `internal/chief/staff_records.go:656-671`・`:1201` | `StaffWait` と `StaffWaits(run)`。`phase` が `assignment_end` の記録は `assignment` に依頼の番号を持つ | 読むだけで変えない（設計 2.2）。記録の手順と結果の名前は `parseWorkflowStep`・`parseAssignmentOutcome` を通して検査される（`:756-762`） |
| `internal/chief/records.go:29` | `const Protocol = 16` | `main` の値 + 1 にする（ステップ 2-5） |

**テストと文書のガード（PR-2）:**

| 場所 | 今あるもの | 本書での扱い |
|---|---|---|
| `internal/chief/paneinput/paneinput_test.go:255`（`TestNewStaffRunpr`）・`:549`（`TestRouteKeysAreTheTwelveRows`） | 12 のキーを並びで比べる | 13 のキーにし、テストの名前を今の数に合わせる。`NewStaffRunpr` の受け付ける行と拒む行を足す（ステップ 2-2） |
| `internal/chief/routing_test.go:61`（`TestRoutingReadsRepositoryContext`）・`:182`（`TestRoutingRejects`）・`:402`（`TestRoutingChiefRowsUnchanged`） | 実物の `_context.md` の表を読む。行の欠けと重複を拒む | 実物の表で新しい行を読めること、その行が欠けるか 2 回現れる表を拒むことを確かめる（ステップ 2-2、AC-09） |
| `internal/chief/staff_workflow_test.go:20`（`TestRunprWorkflowTransitions`）・`:68`（`TestRunprWorkflowFixprCap`）・`:190`（`TestStaffWorkflowNamesReadBack`） | 遷移、`/fixpr` の上限、名前の読み戻し | 設計 3.5 の行を足す（ステップ 2-3） |
| `internal/chief/staff_test.go:674`（`TestStaffNextTimeouts`） | 手順ごとの待ち受けの上限を、`designFixprWait`・`designRunprWait` で確かめる | Claude Code の runpr の手順の上限を足す（ステップ 2-4） |
| `internal/chief/staff_test.go:316`（`TestStaffStartRefusesNonClaudeStaffRow`） | `w.commit("main", …)` で `origin/main` の `_context.md` を書き換える | 同じ形で、作業ツリーの表を変えても判定が変わらないことを確かめるのに使う（ステップ 2-4、設計 7.5） |
| `internal/chief/staff_world_test.go`・`internal/chief/test_helpers.go` | staff の模擬の世界（`newStaffWorld`） | 新しいテストでも使う。新しい補助のファイルは作らない |
| `internal/chief/staff_doc_test.go:80-118`（`staffRecordNames`）・`:121`（`TestStaffRecordNamesDocumented`）・`:158`（`TestStaffNextOutputNamesDocumented`）・`:217`（`TestStaffDefinitionNamesToolValues`） | 6.4.3 節の表の「手順」の行は、`step` と `command` の両方の名前を 1 行で持つ | `step` と `command` を別の行に分け、`staffRecordNames` に新しい行のキーを足す（ステップ 2-5、設計 2.2） |
| `cmd/chief/docs_test.go:270`（`TestDocumentedProtocolMatches`）と `chief_guide.md` の値の確かめ | 文書の `--protocol` の値とガイドの表を `chief.Protocol` と比べる | 変えない。文書の値を合わせる（ステップ 2-5） |

**文書（PR-2）:** `.claude/commands/_context.md:184-206`（送り先の表と注記。`:201` に「each of the thirteen rows」）、`.claude/commands/_context.md` の「Harness model mapping」の前文、`.claude/commands/staff.md:140`（止まった理由の表の `no_pane` の行）、`.claude/commands/staff.md` と `.claude/commands/chief.md` の `--protocol 16`（6 か所と 16 か所）、`docs/dev/chief_architecture.md`（staff のワークフローの手順、`next` の値、止まる理由、staff が読む入力、6.4.1 節、6.4.3 節、4.7 節）、`docs/dev/guides/chief_guide.md`（2 章の `:30` の表と版ごとの入れ替えの段落、3.5 節の staff）、`docs/dev/adr/0058-staff-workflow.md`（決定 3 のワークフローの手順を述べる記述、`:93` の食い違いの文）、`docs/translation_glossary.md:229`。

`chief_guide.md:46`・`:48` は、過去の版への入れ替えを述べる段落であり、その時点の行の数（12 行・13 行）を書く。これは変えず、新しい版の段落を足す。

**型の作り方:** `StepSpec`・`Transition`・`StaffWorkflow` は `runprWorkflow` だけが作る（`internal/chief/staff_workflow.go:210`・`:270`・`:287`、`guardedTypes`）。本書は新しい型を作らず、`StepSpec` に項目を 1 つ足すだけなので、この作り方を保つ。`harnessmapping.Table` は設計 3.7 のとおり外から作れない形（中身を公開しない構造体）にし、`Parse` だけが作る。

### 1.2. 計画の際に決めたこと（2026-12-17）

-   **PR は設計 8 章のとおり 2 つにし、表の読み取りの移動は PR-2 の最初のステップの別のコミットにする:** 移動を独立した PR にする案は採らなかった。人が選んだ。
    -   理由: 移動は判定のツールの振る舞いを変えず、今のテストを変えずに通すことで確かめられるので、別のコミットにすればレビューで分けて読める。PR を 3 つにすると、設計 8 章と食い違って設計の再承認が必要になり、PR の往復も 1 回増える。
    -   ADR: なし。PR の分け方はこのタスクの中で閉じるためである。
-   **設計 2.2 の表の `internal/devscripts/decide_launcher_test.go` の行を直す（編集上の訂正）:** このファイルを変えるファイルから外し、`EXTRACT_PATHS` を読んで依存と比べるだけで変えないことを書く。本書と同じ PR で直す。
    -   理由: 調べると、このテストは一覧を値で持たない（`internal/devscripts/decide_launcher_test.go:468-494`、コミット `3ef8fee21`）。設計 7.3 も、このテストを「確かめる」ものとして書いている。何を作るかは変わらないので、設計は `approved` のままにし、訂正行と PR の説明に記録する。
    -   ADR: なし。表の 1 つのセルの訂正だからである。
-   **実地の確かめ（設計 7.4）は、タスクの後に人が観察する:** 最後の PR のマージの後、条件に当たる PR が最初に現れたときに、OpenCode の `/runpr` が止まることと、staff が Claude Code の pane へ送ってマージの前のクロスチェックが走ることを観察する。結果は測定の issue [#1433](https://github.com/isseis/yt2column/issues/1433) に記録する。人が選んだ。
    -   理由: 起動の確かめで止まるのは見ていないコミットがあるときだけなので、PR-1 の `/runpr` でたまたま確かめられるとは限らない。わざと修正のラウンドを作って再現すると人の手間が増える。staff の側は、PR-2 のツールを入れるまで動かない。タスクの後に観察すれば、マージを止めずに済み、PR-2 の `自動送信` を `auto` のままにできる。
    -   ADR: なし。確かめの時期はこのタスクの中で閉じるためである。
-   **PR-1 の `/runpr` の扱い:** PR-1 は `runpr.md` を変えるので、PR-1 の `/runpr` は PR-1 の head の `runpr.md` で走る（要件 4.4）。PR-1 の head で見ていないコミットがあり、OpenCode で走れば、新しい起動の確かめで止まる。止まったら、報告に従って Claude Code で `/runpr` を走らせる。これは本書で新しく決めることではなく、PR-1 の説明に書いて人に知らせる。
    -   ADR: なし。

設計 1.2 の決定と、要件が決めた決定は、ADR の判断とその理由も含めて、そのまま引き継ぐ。ADR-0050・ADR-0013・ADR-0042・ADR-0055・ADR-0058 の決定は、要件定義書と設計書の PR でもう更新されている。本書の PR で ADR の決定は変えない。`implementation_handoff.md` はこのタスクにない。[design_handoff.md](design_handoff.md) の H-01〜H-07 は、設計 10 章が対応を記録している。

### 1.3. 用語

要件 6 章と設計 1.4 の用語（起動できない文脈、見ていないコミットがある、起動の確かめ、`no_threads_unasked`、Claude Code の runpr の手順）をそのまま使う。本書で足す用語はない。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: `/runpr` の止まる段（PR-1）

コードは変えない。変えるのは手順の文書とそれを述べる文書である（設計 8 章の PR-1）。

#### ステップ 1-1: `runpr.md` の起動の確かめと報告

**変更するファイル:** `.claude/commands/runpr.md`

-   [ ] ステップ 3 の「Merge gate」の項目 1 と項目 2 の間に、起動の確かめの項目を足す（設計 3.1）。
    -   入る条件: 項目 1 の条件がすべて成り立ち、`merge-gate` が `REVIEW` か `WHOLE` を出したときだけ。
    -   決め方: ハーネスの判定、作業ツリーの `_context.md` の「Harness model mapping」の、PR の種類の役割のそのハーネスの行、アダプタの起動の条件の 3 つだけから決める。表を引く手順は、短い固定の形で書く（H-02）。
    -   起動できない文脈の 3 つの場合（行がない、`Launch` が `none`、アダプタの起動の条件に当たる）を、`_lib/cross-check-review.md` の起動の手順のステップ 2 の表と同じ区分で書く。
    -   止まるときは、記録の commit、push、`review-begin`、マージの質問、PR の説明・スレッド・コメントへの書き込みのどれもしない（AC-01）。
    -   表を読めないときは、どのハーネスでも同じく止まり、報告の項目を設計 4.1 の表のとおりに置き換える。
-   [ ] 止まった `/runpr` の報告の形を書く（設計 3.2）。3 つの項目を挙げる。`NEXT` で始まる行は書かない（H-05）。
-   [ ] 項目 3 に、Entry 5 が「起動できない」を返したときの扱いを足す。push もマージの質問もせず、同じ報告で止まる（設計 3.1.1、AC-06）。
-   [ ] 項目 5（Back）の「On a harness that cannot launch …」の 2 文を、F-001 の振る舞いを指す文に置き換える（AC-18）。
-   [ ] 種類 17 の `呼べない` の添え書きを、ブランチに残る古い記録だけを指す文に改める（AC-18、設計 3.2）。種類 13 の `呼べない` は変えない。

**完了の条件:** `make doc-guard` が通る。ステップ 3 の「Merge gate」を設計 3.1・3.1.1・3.2・4.1 と照らして読み、食い違いがない。

#### ステップ 1-2: `_lib/cross-check-review.md` の Entry 5 と起動の手順

**変更するファイル:** `.claude/commands/_lib/cross-check-review.md`

-   [ ] Entry 5 のステップ 3 を改める。起動の手順のステップ 2 の表のどちらかの行に当たったときは、記録の commit を作らず、ワーカーもタイマーも起動せずに、「起動できない」を呼び出し元へ返す（設計 3.1.1、AC-06）。ステップ 7 の返すものにも、この場合を足す。
-   [ ] Entry 5 のステップ 5 の「the same for `not run agent-cannot-call`」を外す。
-   [ ] 起動の手順のステップ 2 の表の 1 行目から、merge gate が来るという記述を外す。merge gate では、この表に当たったときに記録せずに返すことを書く（AC-17）。
-   [ ] 「Record lines」の `agent-cannot-call` の説明に、merge gate では書かないこと、古い記録には残りうることを足す（AC-17）。
-   [ ] `agent-cannot-call` を述べるほかの箇所（「The handoff stop」の merge check の git の失敗、「The merge check」の `high`、merge の後の確認）を読み、merge gate を述べていないことを確かめる。変えない。

**完了の条件:** `make doc-guard` が通る。Entry 5 のステップ 3・5・7 と `runpr.md` の項目 3 の扱いが合う。

#### ステップ 1-3: ハーネスの文書

**変更するファイル:** `.claude/commands/_lib/harness.md`、`.claude/commands/_lib/harness-antigravity.md`

-   [ ] `harness.md` の「OpenCode Fallback Rules」の 8 の「Cross-check partial review」の項に、merge gate では記録せずに止まること（`runpr.md` の起動の確かめ）を足す（AC-17）。
-   [ ] `harness-antigravity.md` の `Launch` `none` の行の段落と、`pinned-worker` のステップ 1（`swarm` を宣言していないセッション）に、merge gate では記録せずに止まることを足す。ほかの経路（重い側の PR を作る前の受け渡し、軽い側の PR を作る前の部分レビュー、merge check の git の失敗の代わりの standalone path、merge の後の確認）は変えない（設計 2.2）。

**完了の条件:** `make doc-guard` が通る。

#### ステップ 1-4: 概要の文書、`CLAUDE.md`、ADR、用語集

**変更するファイル:** `docs/dev/guides/review_system.md`、`CLAUDE.md`、`docs/dev/adr/0013-review-setup.md`、`docs/dev/adr/0042-implementation-model-tiers.md`、`docs/dev/adr/0050-fable-partial-review.md`、`docs/dev/adr/0055-harness-independent-commands.md`、`docs/translation_glossary.md`

-   [ ] `review_system.md` の「マージの前のクロスチェックは引き継がない」の項と、レビューの表のマージの前のクロスチェックの行の利用枠の列を、F-001 の振る舞いに改める（AC-17）。概要の事実を変える PR なので、ガイドの冒頭が挙げる事実の一覧に当たるかも読む（`CLAUDE.md` の「Review System」）。
-   [ ] `CLAUDE.md` の「Claude Commands」の「on a harness that cannot launch the PR kind's cross-check role, the merge gate records `not run` …」の文を、F-001 の振る舞いに改める（AC-17）。
-   [ ] ADR-0013（`:122`）・ADR-0042（`:70`）・ADR-0050（`:159`）・ADR-0055（`:38`）の、`#1427` を指す食い違いの文を消す。消す前に、`git grep -nE 'issues/1427([^0-9]|$)' origin/main -- docs/dev/adr/` の結果を読み、消すのはステップ 1-1〜1-3 が直した食い違いだけであることを確かめる（ADR-0058 の文は PR-2 で消す）。編集上の訂正として、コミットメッセージの訂正行と PR の説明に記録する（`docs/dev/conventions/adr.md` の「Discrepancy statements」）。
-   [ ] AC-17 が挙げる ADR の記述（ADR-0050 の「結果」の「OpenCode」の項、ADR-0013 の決定 3 と「結果」、ADR-0055 の決定 1、ADR-0042 の直しを見るレビューの記述）を読み、F-001 と合うことを確かめる。合わない箇所があれば、決定を変えない範囲で直し、直したことを PR の説明に書く。
-   [ ] 用語集に「起動できない文脈」を足す（AC-17、要件 6 章）。

**完了の条件:** `make doc-guard` が通る。`TestADRRecords` が通る（`make test` に含まれる）。

#### ステップ 1-5: 確かめと記録

-   [ ] `grep -rn 'agent-cannot-call' .claude/commands docs/dev/guides CLAUDE.md` を実行し、出力を読む。merge gate で `agent-cannot-call` を記録して進むという記述が残っていないことを、PR の説明に記録する（AC-06・AC-17 の手動の確かめの補助）。
-   [ ] PR-1 の説明に、次の 2 つを書く。PR-1 の `/runpr` は PR-1 の head の `runpr.md` で走るので、OpenCode で見ていないコミットがあれば止まり、そのときは Claude Code で `/runpr` を走らせること（1.2 の 4 つ目）。PR-1 のマージから PR-2 のマージまでの間は、staff は止まった `/runpr` の後に `runpr_no_merge` で止まること（設計 8 章）。

**完了の条件:** グリーンゲート（`make test && make lint`）と `make doc-guard` が通る。

### PR-1 作成ポイント: runpr stop before an unlaunchable merge gate

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 1-5

**推奨タイトル**: `docs(0166): 起動できない文脈の /runpr をマージの前のクロスチェックの前で止める`

**レビュー観点**: 起動の確かめが `merge-gate` の `REVIEW`・`WHOLE` のときだけ入り、ハーネス・役割の行・アダプタの条件の 3 つだけから決まること / 止まる 2 つの段（起動の確かめと Entry 5 のステップ 3）が、記録・push・マージの質問のどれもしない同じ止まり方であること / 止まった報告に `NEXT` で始まる行がないこと / 起動できる文脈の `not run` が今のとおり記録して進むこと（F-002）

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-1・1-2 は、マージの前のクロスチェックという関門の止まり方を変える孤立した高リスクの手順で、OpenCode の弱いモデルが読む固定の形の文を書く。軽いモデルでは、2 つの段の止まり方が食い違って記録の commit が残ったり、起動できる文脈でも止まる条件を書いたりするおそれがある。設計が決め方と止まり方を決めており、未決の判断は残っていないので、`high` にはせず、高モデルのレビューで補う

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

### フェーズ 2: staff の Claude Code の runpr の手順（PR-2）

ステップの順はコミットの順である。ステップ 2-1 は振る舞いを変えない移動で、ほかの変更と混ぜない（1.2 の 1 つ目の決定）。

#### ステップ 2-1: 「Harness model mapping」の読み取りを `internal/harnessmapping` に移す

**変更するファイル:** `internal/harnessmapping/harnessmapping.go`（新規）、`internal/harnessmapping/harnessmapping_test.go`（新規）、`internal/decide/harness_mapping.go`、`internal/decide/harness_mapping_test.go`、`internal/decide/review_records.go`、`internal/decide/high_review.go`、`.claude/commands/_lib/decide-launcher.sh`、`internal/godepstest/godepstest_test.go`、`docs/dev/conventions/package_reference.md`、`CLAUDE.md`

-   [ ] `internal/harnessmapping` を作り、設計 3.7 の `Role`・`Launch`・`Row`・`Table`・`Parse`・`Rows`・`Find`・`ErrMapping` を置く。表の文法の検査は今の `parseHarnessMapping` と同じにする。
-   [ ] 判定のツールを `harnessmapping.Parse` に切り替える。`highAgentPatterns` と、`review_records.go` の役割ごとのパターンの集め方は判定のツールに残す。ほかの表の読み取りも使う補助と定数は判定のツールに残す（1.1 の表）。
-   [ ] 表の読み取りの誤りを `errContextDoc` で包み、`errMsg` の後の標準エラーの文が今と同じになるようにする（設計 3.7）。先に、今のコードで、表の読み取りの誤りのときの標準エラーの文全体を比べる確かめを判定のツールのテストに足すコミットを作り、移した後もそれが変えずに通ることで確かめる。
-   [ ] 表の文法のテストを `internal/harnessmapping` に移す。誤りは `errors.Is(err, ErrMapping)` で見分け、誤りの文の一部を比べる確かめは移さない（`CLAUDE.md` の「Error Testing」）。`Find` が行を返すことと、ない組で `false` を返すことの確かめを足す。
-   [ ] `decide-launcher.sh` の `EXTRACT_PATHS` に `internal/harnessmapping` を足す。`godepstest_test.go` の `./internal/decide` の依存の一覧にも足す。どちらも移動と同じコミットに入れる（設計 8 章）。
-   [ ] `package_reference.md` に `internal/harnessmapping` の行を足す。`CLAUDE.md` の「Declare, don't infer」の判定のツールの例外の範囲に `internal/harnessmapping` を足す（設計 2.2）。

**完了の条件:** 判定のツールの今のテスト（`internal/decide`、`internal/devscripts/decide_launcher_test.go`）が、足した標準エラーの確かめのほかはテストのファイルを変えずに通る。`TestDecideLauncherOfflineAndStdlibOnly` が通る。グリーンゲートが通る。

#### ステップ 2-2: 送り先の表の行と chief の読み取り

**変更するファイル:** `.claude/commands/_context.md`、`internal/chief/paneinput/paneinput.go`、`internal/chief/paneinput/paneinput_test.go`、`internal/chief/routing.go`、`internal/chief/routing_test.go`、`internal/chief/staff_workflow.go`（`NewStaffRunpr` の呼び出しだけ）

-   [ ] `_context.md` の「Command routing」の `runpr` の行の次に、設計 3.3 の `runpr-merge-gate` の行を足す。注記に、この行のエージェントは両方の役割のワーカーを起動できなければならないこと、chief はこの行へ送らないことを足し、「each of the thirteen rows」を 14 行に改める（設計 3.3）。「Harness model mapping」の前文の読み手に staff のツールを足す。
-   [ ] `paneinput` に `RouteRunprMergeGate` を `RouteRunpr` の次に足し、`RouteKeys()` にも足す。`NewStaffRunpr` を送り先の行を引数に取る形に改める（設計 3.5）。今の呼び出し（`StepSpec.Command`、テスト）は `RouteRunpr` を渡す。
-   [ ] `routing.go` の `routingRows` に `runpr-merge-gate` を足す。chief の提案と自動送信がこの行へ送らないことは変えない（chief は `NewStaffRunpr` を呼ばない）。
-   [ ] `TestRouteKeysAreTheTwelveRows` を 13 のキーに改め、名前を今の数に合わせる。`TestNewStaffRunpr` に、2 つの行を受け付けることと、ほかの行（たとえば `RouteMergemain`）を `ErrInvalid` で拒むことを足す。
-   [ ] `routing_test.go` で、実物の `_context.md` の表から `runpr-merge-gate` の行が Claude Code・`opus`・`medium` として読めること、この行が欠ける表と 2 回現れる表を拒むことを確かめる（AC-09）。

**完了の条件:** `internal/chief` と `internal/chief/paneinput` のテストが通る。グリーンゲートが通る。

#### ステップ 2-3: 手順・結果・遷移・待ち受けの上限の宣言

**変更するファイル:** `internal/chief/staff_workflow.go`、`internal/chief/staff_workflow_test.go`、`internal/chief/staff.go`（`awaitEnd` の上限だけ）

-   [ ] `WorkflowStepRunprMergeGate`（名前 `runpr_merge_gate`）と `AssignmentOutcomeNoThreadsUnasked`（名前 `no_threads_unasked`）を足し、`parseWorkflowStep` と `parseAssignmentOutcome` が読めるようにする（設計 3.5、H-06）。
-   [ ] `StepSpec` に待ち受けの上限を足し、runpr の手順 120 分、fixpr の手順 60 分、Claude Code の runpr の手順 240 分を宣言する（H-07）。`awaitEnd` の手順ごとの分岐を、宣言から引く形に改める。宣言にない手順は、今の `parseWorkflowStep` の失敗と同じく読めないものとして扱う。
-   [ ] `runprWorkflow()` に Claude Code の runpr の手順（`RouteSourceRow`、`RouteRunprMergeGate`）を足し、`StepSpec.Command` が送り先の行を `NewStaffRunpr` に渡すようにする。
-   [ ] 遷移の表に設計 3.5 の行を足す。runpr と `no_threads_unasked` から Claude Code の runpr の手順へ、fixpr と `no_threads_unasked` から runpr の手順へ、Claude Code の runpr の手順の後は `merged`・`closed` で終わり、`threads` で fixpr の手順へ（上限 3 回）、`no_threads`・`no_threads_unasked` で `runpr_no_merge` で止まる。run の始めの `no_threads_unasked` は表に載せない。
-   [ ] `TestRunprWorkflowTransitions` に設計 3.5 の表のすべての行を足す（AC-10〜AC-12）。runpr の手順と fixpr の手順の行き先の手順の送り先が、それぞれ `RouteRunpr` と `RouteRunprMergeGate` であることも確かめる（AC-12）。
-   [ ] `TestRunprWorkflowFixprCap` に、Claude Code の runpr の手順の依頼が `/fixpr` の上限に数えられないことを足す（AC-16）。
-   [ ] `TestStaffWorkflowNamesReadBack` に新しい手順と結果の名前を足す（AC-15）。
-   [ ] 手順ごとの待ち受けの上限が宣言の値であることを確かめるテストを足す。

**完了の条件:** 足した確かめが、確かめる行（遷移、上限、宣言）を外すと落ちることを確かめた（コミットメッセージに書く）。グリーンゲートが通る。

#### ステップ 2-4: `no_threads_unasked` の判定と送り先の pane

**変更するファイル:** `internal/chief/staff.go`、`internal/chief/staff_test.go`、`internal/chief/staff_next_test.go`、`internal/chief/staff_records_test.go`

-   [ ] `no_threads_unasked` を求める関数を足す（設計 3.4）。入力は PR の状態とスレッドの数、依頼の記録、`origin/main` の `_context.md` の「Harness model mapping」、その run の待ちの記録である。
    -   依頼の `agent` は `agentKindOf` で読み、`paneinput.AgentKind` から表の `Harness` の値への対応を型で持つ。対応にない値は読めないものとする。
    -   条件 2 は `harnessmapping.Table.Find` で、`cross-check` と `cross-check-light` のどちらかの行がないか、`Launch` が `none` かで決める。
    -   条件 3 は、`StaffWaits(run)` のうち、`phase` が `assignment_end` で `assignment` が最後の依頼の番号と同じものがあるかで決める。
-   [ ] `decide` と `result` の両方で、この関数を使って結果を求める。`decide` は今の fetch の後の `origin/main` を使う。`result` は fetch せず、手元の `refs/remotes/origin/main` を `fixprroute.ResolveOriginMain` で読む（設計 3.4）。表と待ちの記録を読めないときは、`decide` では詳細 `harness_mapping_unreadable` または `records_unreadable` を添えて `unreadable` で止め、`result` では詳細なしの `unreadable` にする（設計 4.2）。
-   [ ] 手順が `runpr_merge_gate` のとき、`destination` で Claude Code の pane をちょうど 1 つ選べなければ、`no_pane` で止め、詳細を `merge_gate_pane_ambiguous` にする（`staff.go:1123-1124`・`:1410-1422` の 2 か所、設計 3.6、AC-14）。
-   [ ] `staff_test.go` に、`no_threads_unasked` の判定の単体のテストを足す（設計 7.1）。送り先が `claude_code` なら `no_threads`。`opencode` なら、その依頼の `assignment_end` の待ちの記録がなければ `no_threads_unasked`、あれば `no_threads`。別の依頼の待ちの記録と `before_send` の待ちの記録は数えない。表を読めない、対応にない `agent`、待ちの記録を読めない、のどれも `unreadable`。
-   [ ] `staff_next_test.go` の模擬で、設計 7.2 の 3 つの流れを確かめる（AC-10・AC-13・AC-14）。
    -   OpenCode の pane の runpr の手順が質問なしで終わり、PR が開いてスレッドがないとき、終わりの記録に `no_threads_unasked` と次の手順 `runpr_merge_gate` を書き、続く呼び出しが Claude Code の pane へ `/clear`・`/model opus`・`/effort medium`・staff の `/runpr` を送ること。
    -   同じ流れで、依頼の間に質問で止まって待ちの記録を書いたときは、`runpr_no_merge` で止まること。
    -   Claude Code の pane がないときは、`no_pane`（`merge_gate_pane_ambiguous`）で止まること。
-   [ ] `TestStaffNextTimeouts` に、Claude Code の runpr の手順の 240 分の上限の場合を足す。
-   [ ] 作業ツリーの `_context.md` の「Harness model mapping」を変えても判定が変わらず、`origin/main` の表を変えると変わることを確かめる（設計 7.5）。`TestStaffStartRefusesNonClaudeStaffRow` と同じく `w.commit("main", …)` を使う。
-   [ ] `TestStaffOutputsCarryNoWorkerText` か新しいテストで、新しい止まり方の出力と記録の詳細が 4.2 節の固定の値だけであることを確かめる（設計 7.5）。
-   [ ] `staff_records_test.go` で、新しい手順と結果の名前を書いて読み戻せることを確かめる（AC-15）。
-   [ ] 依頼の記録の `command` が、Claude Code の runpr の手順でも `runpr` であることを確かめる（`internal/chief/staff_records.go:760-762` の検査、設計 2.2）。

**完了の条件:** 足した各テストの主な確かめが、確かめる処理を外すと落ちることを確かめた（コミットメッセージに書く）。グリーンゲートが通る。

#### ステップ 2-5: プロトコル番号と文書

**変更するファイル:** `internal/chief/records.go`、`.claude/commands/staff.md`、`.claude/commands/chief.md`、`docs/dev/chief_architecture.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/adr/0058-staff-workflow.md`、`docs/translation_glossary.md`、`internal/chief/staff_doc_test.go`

-   [ ] `internal/chief/records.go` の `Protocol` を `main` の値 + 1 にし、`staff.md`・`chief.md` のすべての `--protocol` と `chief_guide.md` の 2 章の表を同じ値にする（設計 3.6、`CLAUDE.md` の「Protocol numbers」）。
-   [ ] `staff.md` の止まった理由の表の `no_pane` の行に、詳細が `merge_gate_pane_ambiguous` のときは Claude Code で `/runpr <PR>` を走らせてよいという人への案内を、どの `no_pane` でも同じ文として足す（設計 3.6、AC-14）。staff の定義は詳細の値で振る舞いを選ばない。
-   [ ] `chief_architecture.md` の staff のワークフローの手順、`next` の値、止まる理由と詳細、staff が読む入力（`origin/main` の「Harness model mapping」と待ちの記録）、4.7 節のプロトコル番号を改める。6.4.1 節の `command` を「手順のコマンドの名前」とし、6.4.3 節の表で `step`（`fixpr`・`runpr`・`runpr_merge_gate`）と `command`（`fixpr`・`runpr`）を別の行に分ける。依頼の結果の行に `no_threads_unasked`、次の行に `runpr_merge_gate` が入る（AC-17）。`定義の使い方` は `示す` のままにする（設計 3.6）。
-   [ ] `staff_doc_test.go` の `staffRecordNames` を、6.4.3 節の分けた行に合わせる。`command` の行の名前は、`runprWorkflow()` の各手順の宣言のコマンドの名前から読む。
-   [ ] `chief_guide.md` の 3.5 節に Claude Code の runpr の手順を足す。2 章に、この版への入れ替えの段落を足す（送り先の表が 14 行になること、入れ直す前の chief と staff は表を読めず何も送らないこと、入れ直す前に動いている staff のワークフローを終えるか解くこと、開いている PR のブランチで `/staff` を使う前に `main` を取り込むこと。設計 3.6）。過去の版の段落（`:46`・`:48`）は変えない。
-   [ ] ADR-0058 の決定 3 のワークフローの手順を述べる記述を 3 つの手順に改め、`:93` の食い違いの文を消す。食い違いの文を消すことは編集上の訂正として記録する（ステップ 1-4 と同じ）。決定 3 の記述の変更は、決定 10 がもう決めた手順を決定 3 の記述に写すもので、決定は変えない。
-   [ ] 用語集に「Claude Code の runpr の手順」を足し、「runpr のワークフロー」を 3 つの手順に改める（AC-17）。

**完了の条件:** `TestDocumentedProtocolMatches`、`chief_guide.md` の値の確かめ、`TestStaffRecordNamesDocumented`、`TestStaffNextOutputNamesDocumented`、`TestStaffDefinitionNamesToolValues` が通る。`make doc-guard` が通る。

#### ステップ 2-6: 確かめと記録

-   [ ] `make deadcode` を実行し、何も出ないことを確かめる。
-   [ ] PR-2 の説明に、次の 2 つを書く。マージの後、利用者が chief のツールを `main` から入れ直すまで、chief と staff は表を読めずに何も送らないこと。入れ直す前に動いている staff のワークフローを終えるか解くこと（設計 3.6）。
-   [ ] PR-2 の説明に、staff の Claude Code の runpr の手順は PR-2 の `/runpr` では確かめられず、タスクの後に人が観察すること（1.2 の 3 つ目）を書く。

**完了の条件:** グリーンゲートと `make doc-guard` が通り、上の記録がそろう。

### PR-2 作成ポイント: staff merge-gate runpr step and routing row

**対象ステップ**: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6

**推奨タイトル**: `feat(0166): 止まった /runpr の後に staff が Claude Code の pane へ /runpr を送る`

**レビュー観点**: ステップ 2-1 が判定のツールの振る舞いと標準エラーを変えていないこと / `no_threads_unasked` の 3 つの条件が `decide` と `result` で同じ関数から求まり、表を `origin/main` から読み、待ちの記録をその依頼の `assignment_end` だけで数えること / 遷移の表が設計 3.5 のとおりで、Claude Code の runpr の手順が続けて送られず `/fixpr` の上限に数えられないこと / プロトコル番号が `origin/main` の値 + 1 で、文書のすべての `--protocol` が同じ値であり、PR の説明が入れ直しを書いていること

**実装モデル要件**: high

**判定理由**: 送り先の表の行と chief の読み取りの同時の切り替え、プロトコル番号の引き上げと入れ直しを伴う移行の手順（ステップ 2-2・2-5）を含み、mkplan の panel-mode の引き金に当たる。さらに staff の状態機械（ステップ 2-3・2-4）を変える。軽いモデルでは、`decide` と `result` の結果が食い違って送り漏れや余分な送信が起きたり、表と chief の読み取りがずれて chief と staff が何も送れなくなったりするおそれがある

**自動送信**: auto

- [ ] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [ ] PR を作成した
- [ ] PR がマージされた
- [ ] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

| マイルストーン | 成果物 | 確かめ |
|---|---|---|
| M1（PR-1） | 起動の確かめと止まった報告、Entry 5 の止まり方、ハーネスの文書、概要の文書・`CLAUDE.md`・ADR の食い違いの文・用語集 | グリーンゲートと `make doc-guard`。手順の文の振る舞いは PR のレビューで読む |
| M2（PR-2） | `internal/harnessmapping`、送り先の表の行と chief の読み取り、staff の手順・結果・遷移・上限・判定、プロトコル番号、staff と chief の文書 | グリーンゲート、`make doc-guard`、`make deadcode` |

### 3.2 PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 1-5 | `runpr.md` の起動の確かめと報告、`_lib/cross-check-review.md` の Entry 5、ハーネスの文書、概要の文書・`CLAUDE.md`・ADR・用語集。コードは変えない | standard+high-review | auto |
| PR-2 | 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6 | 表の読み取りの移動、送り先の表の行、staff の Claude Code の runpr の手順、プロトコル番号、文書 | high | auto |

PR-2 はプロトコル番号を上げる。PR-2 の `/runpr` は chief のツールを呼ばないので、PR-2 のブランチからの入れ直しは必要ない。マージの後、利用者は `main` から chief のツールを入れ直す（`docs/dev/guides/chief_guide.md` の 2 章、要件 4.4）。エージェントは入れ直さない。PR-1 はコードを変えないので、入れ直しは必要ない。

## 4. テスト戦略 (Test Strategy)

-   **単体テスト:** 設計 7.1 のとおりである。遷移・上限・名前は `staff_workflow_test.go`（ステップ 2-3）、`no_threads_unasked` の判定は `staff_test.go`（ステップ 2-4）、送り先の表は `routing_test.go` と `paneinput_test.go`（ステップ 2-2）、表の読み取りは `internal/harnessmapping` のテスト（ステップ 2-1）、記録は `staff_records_test.go`（ステップ 2-4）で確かめる。`internal/chief` のテストは今の `newStaffWorld` と `test_helpers.go` を使い、新しい補助のファイルは作らない（`docs/dev/conventions/test_organization.md`）。
-   **結合テスト:** 設計 7.2 のとおり、`staff_next_test.go` の今の模擬で、OpenCode の runpr の手順から Claude Code の runpr の手順までの流れを確かめる（ステップ 2-4）。`go test -tags test` で走る。
-   **セキュリティのテスト:** 設計 7.5 の 2 つを、ステップ 2-4 のテストに持たせる。
-   **後方互換:** 判定のツールの振る舞いと標準エラーは、今のテストをテストのファイルを変えずに通すことと、ステップ 2-1 で先に足す標準エラーの確かめで確かめる。古い `not run agent-cannot-call` の記録の読み方は変えないので、判定のツールの今のテストがそのまま確かめる（要件 4.4）。
-   **文書:** 値と構造は文書のガードのテスト（設計 7.3）が確かめる。`runpr.md`・`_lib/cross-check-review.md`・ハーネスの文書の手順の文と、ADR・概要の文書・用語集の文は、PR のレビューで読む（`CLAUDE.md` の「Document tests check values, structure, and executable examples, never prose」）。消した記述がないことを確かめる文書のテストは足さない。
-   **実地の確かめ:** タスクの後に人が観察し、#1433 に記録する（1.2 の 3 つ目、9 章）。
-   **テストが落ちうることの確かめ:** 足した各テストについて、実装者は、確かめる処理を外して落ちることを確かめ、コミットメッセージに書く（`CLAUDE.md` の「Testing Strategy」）。

## 5. リスク管理 (Risk Management)

| リスク | 対策 |
|---|---|
| 起動の確かめの文を OpenCode の弱いモデルが読み落とし、`review-begin` に進む | 設計 3.1.1 のとおり、Entry 5 のステップ 3 でも記録せずに止まる（ステップ 1-2）。2 つの段の止まり方を同じにし、PR-1 のレビュー観点に挙げる |
| 起動の確かめが起動できる文脈でも止まる条件を書いてしまい、Claude Code の `/runpr` も止まる | 決め方を表の行とアダプタの条件だけに限り、設計 3.1 と照らして読む。PR-1 を高モデルのレビューにかける |
| ステップ 2-1 の移動で、判定のツールの標準エラーの文が変わる | 移す前のコードに、標準エラーの文全体を比べる確かめを足してから移す（ステップ 2-1） |
| `EXTRACT_PATHS` に足し忘れ、`origin/main` で判定のツールのビルドがすべて失敗する | 移動と同じコミットに入れる。`TestDecideLauncherOfflineAndStdlibOnly` が依存との一致を確かめる |
| `decide` と `result` が別の結果を求め、送り漏れや余分な送信が起きる | 同じ関数から求め、模擬のテストで、`result` が書いた次の手順のとおりに `decide` が送ることを確かめる（ステップ 2-4）。`decide` が止まる場合は設計 3.4 のとおり `decide` に従う |
| PR-2 のマージの後、入れ直すまで chief と staff が何も送らない | 要件 4.4 が受け入れた間である。PR-2 の説明と `chief_guide.md` の 2 章に、入れ直しと、その前に staff を終えるか解くことを書く |
| PR-1 のマージから PR-2 のマージまで、staff が止まった `/runpr` の後に `runpr_no_merge` で止まる | 設計 8 章が受け入れた間である。人が Claude Code で `/runpr` を走らせれば続けられる。PR-1 の説明に書く |

## 6. 実装チェックリスト (Implementation Checklist)

- [ ] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 1-5）
- [ ] PR-2 マージ済み（対象ステップ: 2-1 / 2-2 / 2-3 / 2-4 / 2-5 / 2-6）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

テストの場所は、`internal/chief/` を `ic/` と略す。AC-01〜AC-08・AC-18 は、エージェントが読む手順の文の振る舞いであり、設計 7.3 のとおり PR のレビューで読む。手順の文を実行して確かめるテストはないので、`manual` とする。あわせて、`runpr.md` を読む今の文書のガード（`fixprguard` の呼び出しの形、NEXT の行の例）が `make doc-guard` で通ることを `static` として挙げる。

| AC | 種別 | 検証 | ステップ |
|---|---|---|---|
| AC-01 | manual + static | `runpr.md` の起動の確かめを設計 3.1 と照らして PR のレビューで読む。`cmd/fixprguard/docs_test.go`（`runpr.md` の `fixprguard` の呼び出しの形、`make doc-guard`） | 1-1 |
| AC-02 | manual + static | 止まった報告の 3 つの項目を設計 3.2 と照らして読む。NEXT の行の例は `ic/runpr_next_doc_test.go`（`make doc-guard`）が確かめ、止まった報告に NEXT の行がないことは PR のレビューで読む | 1-1 |
| AC-03 | manual | 起動の確かめの入る条件（`REVIEW`・`WHOLE` のときだけ）を PR のレビューで読む | 1-1 |
| AC-04 | manual | staff mode が「Merge gate」に差分を持たず、起動の確かめを通ることを PR のレビューで読む | 1-1 |
| AC-05 | manual | 起動できる文脈が項目 2 へ進むことを PR のレビューで読む | 1-1 |
| AC-06 | manual | `runpr.md` の項目 3 と `_lib/cross-check-review.md` の Entry 5 のステップ 3・5・7 を設計 3.1.1 と照らして読む。ステップ 1-5 の `grep` の出力を補助に使う | 1-1・1-2・1-5 |
| AC-07 | manual | 止まる 2 つの段が記録の commit を作らないことを PR のレビューで読む。`merge-gate` のモードの範囲の決め方は変えないので、判定のツールの今のテスト（`internal/decide/review_records_test.go`）がそのまま通ることを補助とする | 1-1・1-2 |
| AC-08 | manual | Entry 5 のステップ 4・5 の `not run` の扱いと「Back」が、起動できる文脈で今のとおりであることを PR のレビューで読む | 1-1・1-2 |
| AC-09 | test | `ic/routing_test.go::TestRoutingReadsRepositoryContext`（実物の表の 14 行）・`TestRoutingRejects`（`runpr-merge-gate` の行の欠けと重複）、`ic/paneinput/paneinput_test.go::TestRouteKeysAreTheTwelveRows`（改名後のテスト） | 2-2 |
| AC-10 | test | `ic/staff_workflow_test.go::TestRunprWorkflowTransitions`（runpr と `no_threads_unasked`）、`ic/staff_test.go` に足す `no_threads_unasked` の判定のテスト、`ic/staff_next_test.go` に足す模擬のテスト | 2-3・2-4 |
| AC-11 | test | `ic/staff_workflow_test.go::TestRunprWorkflowTransitions`（Claude Code の runpr の手順の後のすべての結果） | 2-3 |
| AC-12 | test | `ic/staff_workflow_test.go::TestRunprWorkflowTransitions`（fixpr の後の行き先の手順と送り先の行） | 2-3 |
| AC-13 | test | `ic/staff_next_test.go` に足す模擬のテスト（送る入力と送り先）。送信の規則と定義のガードは、今の `ic/staff_test.go::TestStaffNextStopReasons`・`TestStaffNextModelOrEffortStops` ほかが、手順によらない共通の経路として確かめる | 2-4 |
| AC-14 | test + manual | `ic/staff_next_test.go` に足す模擬のテスト（`no_pane`・`merge_gate_pane_ambiguous`）。`staff.md` の `no_pane` の行の案内の文は PR のレビューで読む | 2-4・2-5 |
| AC-15 | test | `ic/staff_workflow_test.go::TestStaffWorkflowNamesReadBack`、`ic/staff_records_test.go` に足す読み戻しの確かめ、`ic/staff_doc_test.go::TestStaffRecordNamesDocumented` | 2-3・2-4・2-5 |
| AC-16 | test | `ic/staff_workflow_test.go::TestRunprWorkflowFixprCap`（Claude Code の runpr の手順を数えない） | 2-3 |
| AC-17 | static + manual | 値と構造: `cmd/chief/docs_test.go::TestDocumentedProtocolMatches` とガイドの値の確かめ、`ic/staff_doc_test.go::TestStaffRecordNamesDocumented`・`TestStaffNextOutputNamesDocumented`・`TestStaffDefinitionNamesToolValues`、`TestADRRecords`。文の中身（`review_system.md`、`chief_guide.md`、ADR、`CLAUDE.md`、`_lib/cross-check-review.md`、ハーネスの文書、`chief_architecture.md`、`staff.md`、`_context.md` の注記、用語集）は PR のレビューで読む。ステップ 1-5 の `grep` の出力を補助に使う | 1-2〜1-5・2-1・2-2・2-5 |
| AC-18 | manual | `runpr.md` の項目 5 と種類 17 の差分を PR のレビューで読む | 1-1 |

`_checks/` の一時スクリプトと `diff` の確かめは使わない。AC-18 は前後の関係を述べるが、置き換えた後の文が F-001 に合うかは文の中身なので、PR のレビューで読む。

## 8. 完了基準 (Success Criteria)

-   **機能:** AC-01〜AC-18 が 7 章の検証で確かめられている。
-   **品質:** グリーンゲート（`make test && make lint`）と `make doc-guard` が通る。`make deadcode` が何も出さない。
-   **セキュリティ:** 設計 7.5 の 2 つのテストが通る。staff が送る入力の範囲、送る前の確かめと定義のガード、`review-begin`・`review-check`・`review-push` を変えていない（要件 4.2、設計 5.3）。staff のツールに新しいネットワークの操作を足していない。
-   **文書:** AC-17 が挙げる文書が、変更の後の振る舞いと食い違わない。ADR の `#1427` を指す食い違いの文がすべて消えている。

## 9. 次のステップ (Next Steps)

-   本書の承認の後、`/runplan 0166` で PR-1 を実装し、PR を開く。
-   PR-2 のマージの後、利用者が `main` から chief のツールを入れ直す（3.2）。
-   タスクの後、条件に当たる PR が最初に現れたときに、人が実地の確かめ（設計 7.4）を観察し、結果を #1433 に記録する（1.2 の 3 つ目）。
-   タスクの最後の PR のマージの後、issue #1427 は開いたまま残るので、`/runpr` の案内に従って閉じる。
