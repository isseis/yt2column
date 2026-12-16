# 実装計画書：staff の待機中の Herdr の読み取りの一時的な失敗を許す

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-14 |
| Review date | 2026-12-15 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md) と [02_architecture.md](02_architecture.md) に従い、次の 4 つを行う。

-   Herdr の読み取りの失敗の種類と、連続の失敗の数を表す型を定義する。
-   staff の 3 つの待機で、Herdr の読み取りの失敗を、連続 3 回に達するまで（連続 2 回まで）許す。
-   chief のプロトコル番号を上げる（要件書 F-005）。
-   `docs/dev/chief_architecture.md` の `StaffNextOutput` の節と信頼の境界の章の照合の段落を直す（要件書 F-006）。

**実装原則:**

-   変えるのは、`02_architecture.md` §2.1 の表の箇所と、本計画書の進捗と記録だけである。
-   Go のコメント、識別子、文字列リテラルは英語で書く。
-   テストを書いた後、対象を壊してテストが失敗することを確かめ、その結果をコミットメッセージに書く（`CLAUDE.md`「Testing Strategy」）。
-   エージェントは `chief` を入れない（`CLAUDE.md`「Tool Execution Safety」）。

### 1.1. 既存コード調査結果

`origin/main`（`59ff7ce6`）で確かめた。

-   `internal/chief/staff.go`:
    -   待ちの定数は 28-42 行目にあり、`staffFetchAttempts = 3`（34 行目）がある。`detail` の名前は 59-98 行目にあり、`staffHerdrUnreadable`（89 行目）を使うのは、`awaitEnd` の 1584 行目と `staff-release` の 1881 行目の 2 か所である（`git grep -n staffHerdrUnreadable`。定義を含めて 3 行）。
    -   `recheckCaller`（659 行目）を呼ぶのは 9 か所ある。待機のループの中は、`awaitNoQuestion` の 821 行目、`awaitIdle` の 1114 行目、`awaitEnd` の 1578 行目の 3 か所である。残りの 1151・1213・1270・1287・1306・1741 行目は、排他の中で `held.WorkspaceRecords` を渡す照合で、本タスクでは変えない（`02_architecture.md` §2.1）。
    -   `workerAgents`（696 行目）を呼ぶのは、821 行目の後の 824 行目（`awaitNoQuestion`）、1117 行目（`awaitIdle`）、1352 行目（`readyToSend`）、1582 行目（`awaitEnd`）である。変えるのは 1582 行目の扱いだけである。
    -   `awaitNoQuestion` は待ちに `n.deps.Sleep` を直接使い、待った時間を数えない（828 行目）。`awaitIdle` と `awaitEnd` は `n.sleep`（688 行目）で数える。
-   `internal/chief/staff_ancestry.go`:
    -   `ancestryError`（58-61 行目）は `refusal` と `detail` を持ち、`errNotStaffPane` を包む。
    -   `staffAncestry.processes`（312-318 行目）が Herdr の失敗を拒否に替える。照合の中で Herdr を読むのはここだけである。`checkStaffNextCaller`（357-384 行目）は、ほかに `records.StaffActive` と `a.ancestors`（OS のプロセスの一覧）を読む。
-   エラーの型と番兵: `context.DeadlineExceeded` と `*cmdrunner.ExitError` の `errors.Join`（`internal/cmdrunner/runner.go:120-131`）、`cmdrunner.ErrOutputTooLarge`（同 86 行目）、`errHerdrOutput`（`internal/chief/herdr.go:19`）。読み取りの時間の上限は `Commands.runCapped`（`internal/chief/runner.go:161-171`）が課す。
-   テスト:
    -   staff の世界（`internal/chief/staff_world_test.go` の `staffWorld`、`newStaffWorld` は 204 行目）は、`w.rec.reply` と `w.rec.replyFunc` で `herdr agent list` と `herdr pane process-info --pane <id>`（311-313 行目）の答えを差し替えられる。`w.onSleep` で待ちの回ごとに状態を替えられる。
    -   `TestStaffNextResumeWithHerdrUnreadable`（`internal/chief/staff_next_test.go:1103`）は、`herdr agent list` を `errors.New("herdr is gone")` で失敗させ続け、「during the assignment」の場合に `detail` が `staffHerdrUnreadable` であることを確かめる（1112 行目）。この失敗は §3.1 の見分け方で `herdr_failed` になるので、期待する `detail` を直す。
    -   排他の中の照合のテストは、`TestStaffNextRecheckBeforeWrite`（同 577 行目）と `TestStaffNextRecheckAfterPhase9Reads`（同 973 行目）がある。
    -   プロトコル番号は `cmd/chief/docs_test.go` の `TestDocumentedProtocolMatches`（270 行目）と `TestGuideProtocolMatchesTool`（649 行目）が確かめる。
-   プロトコル番号: `internal/chief/records.go:29` の `const Protocol = 14`。`.claude/commands/chief.md` に `--protocol` が 17 か所、`.claude/commands/staff.md` に番号を持つ呼び出しが 6 か所ある（`grep -c -- --protocol` で数えた行の数。staff.md の 8 行のうち 2 行は番号を持たない説明の文である）。
-   `docs/dev/chief_architecture.md` の 1122 行目が、`staff-next` の止め方と、送る前に Herdr を読めないときの読み直しを述べる。`herdr_unreadable` は 1132 行目の `staff-release` の `reason` にだけ書かれている。
-   テストの補助のファイル（`testutil/`・`test_helpers*.go`）は新しく必要ない。

### 1.2. 計画の際に決めたこと（2026-12-14）

-   人に問う未決の計画の選択はなかった。 種類、数、照合の印、待機の直しは互いに依存し、どれも `internal/chief` の中で閉じるので、1 つのフェーズ、1 本の PR にする。実装モデル要件は §3.2 の判定理由のとおり `standard+high-review`、自動送信は `auto` とする。どちらも `.claude/commands/_lib/pr-boundaries.md` の規則から決まる。ADR: なし（実装の順序と PR の分け方はこのタスクの中で閉じる）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 待機中の Herdr の読み取りの失敗を許す

#### ステップ 1-1: 失敗の種類と連続の失敗の数

-   **変更対象ファイル:** `internal/chief/staff.go`、`internal/chief/staff_test.go`
-   **作業内容:**
    -   [x] `staffHerdrReadAttempts = 3` を `staffFetchAttempts` の隣に定義する。定数のコメントに、Herdr の読み取りの回数も述べる。
    -   [x] `02_architecture.md` §3.1 の `herdrFailure` と `herdrFailureOf` と `detail` を定義する。4 つの `detail` の名前（要件書 AC-13）を、ほかの `detail` の名前と並べて定数にする。
    -   [x] `02_architecture.md` §3.2 の `herdrStreak` を置き、`staffNext` に持たせる。
    -   [x] `herdrFailureOf` の表のテストを書く（4 つの種類、時間切れと終了コードの `errors.Join`、取り消しと終了コード `-1` の `errors.Join`、終了コード `-1` だけ、取り消しと正の終了コードの `errors.Join`）。
-   **完了条件:** `go test -tags test ./internal/chief` が通る。

#### ステップ 1-2: 照合の拒否の印

-   **変更対象ファイル:** `internal/chief/staff_ancestry.go`、`internal/chief/staff_ancestry_test.go`
-   **作業内容:**
    -   [x] `ancestryError` に Herdr の読み取りの失敗による拒否の印（真偽値）を持たせ、`staffAncestry.processes` だけがそれを立てる（`02_architecture.md` §3.3）。`Error()` の文、`ancestryRefusalOf` の返す値、拒否の種類は変えない。
    -   [x] `herdrReadRefusal` を定義する。
    -   [x] テストを書く。`processes` の Herdr の失敗による拒否は印を持つ。`AncestryProcessChanged`・`AncestryNotAncestor` の拒否と、`a.ancestors` の失敗による拒否は印を持たない。
-   **完了条件:** `go test -tags test ./internal/chief` が通る。

#### ステップ 1-3: 3 つの待機の直し

-   **変更対象ファイル:** `internal/chief/staff.go`
-   **作業内容:**
    -   [x] `02_architecture.md` §3.4 の `pollCaller` を定義する。`pollCaller` は数を 0 に戻さない。取り消しのための分岐は設けない（§3.1 の「呼び出しの取り消し」）。
    -   [x] `awaitEnd` を §3.4 のとおりに直す。
        -   照合の失敗の回は、一覧を読まない。
        -   一覧の失敗は数え、3 回目で `keep(StaffStopUnreadable, <種類の detail>)` で止める。
        -   数を 0 に戻すのは、一覧を読めた時点だけである。
        -   失敗の回も上限の確かめと `n.sleep` を通る。3 回目の失敗は、上限の確かめより先に扱う。
    -   [x] `awaitIdle` と `awaitNoQuestion` の照合を `pollCaller` に替え、照合が通った時点で数を 0 に戻す。`retry` の回は一覧を読まない。待ちの関数（`awaitIdle` は `n.sleep`、`awaitNoQuestion` は `n.deps.Sleep`）と一覧の読み取りの失敗の扱いは変えない。
    -   [x] `awaitEnd`・`awaitIdle`・`awaitNoQuestion` の関数のコメント（契約）を、新しい振る舞いに合わせて直す。
    -   [x] `staffHerdrUnreadable` のコメントか定数の並びで、`staff-release` だけが使うことが分かるようにする。
-   **完了条件:** `go build ./internal/chief` が通る。

#### ステップ 1-4: 待機のテスト

-   **変更対象ファイル:** `internal/chief/staff_next_test.go`
-   **作業内容:**
    -   [x] `02_architecture.md` §7.1 の「依頼の終わりを待つ間」の 4 つの場合を書く（要件書 AC-01〜AC-04・AC-13）。
    -   [x] §7.1 の「待機中の照合」の場合を、3 つの待機のそれぞれについて書く（要件書 AC-05〜AC-07）。要件書 AC-08 は、新しい `TestStaffNextWaitsStopOnChangeAfterFailedRound` で、3 つの待機の先立つ失敗の回の後の不一致と run の替わりを確かめる（既存の `TestStaffNextChangeDuringWait` は変えない）。
    -   [x] §7.1 の「交互の失敗」の場合を書く（要件書 AC-10・AC-11）。間に成功を挟む場合は、失敗が合わせて 3 回以上ある並び（失敗・成功・失敗・失敗など）にする。
    -   [x] §7.1 の「送る直前の照合」と「失敗の回の上限の処理」の場合を新しく書く（要件書 AC-06・AC-09）。既存の `TestStaffNextRecheckBeforeWrite` と `TestStaffNextRecheckAfterPhase9Reads` は前面のプロセスグループの変化を確かめるもので、これに当たらない。
    -   [x] `TestStaffReleaseEdges` に、`herdr agent list` が失敗すると `reason` が `herdr_unreadable` になる場合を足す（要件書 AC-15。今はこの値を確かめるテストがない）。
    -   [x] `TestStaffNextResumeWithHerdrUnreadable` の「during the assignment」の場合の期待する `detail` を `herdr_failed` に直し、関数のコメントも直す。
    -   [x] 壊しての確かめ: `02_architecture.md` §7.1 の「壊しての確かめ」の 6 つを行い、元に戻す。
-   **完了条件:** `go test -tags test ./internal/chief` が通り、壊しての確かめの結果がコミットメッセージにある。

#### ステップ 1-5: プロトコル番号と今の仕様の文書

-   **変更対象ファイル:** `internal/chief/records.go`、`.claude/commands/chief.md`、`.claude/commands/staff.md`、`docs/dev/guides/chief_guide.md`、`docs/dev/chief_architecture.md`
-   **作業内容:**
    -   [x] `/runplan` が取得した `origin/main` の `internal/chief/records.go` の `Protocol` の値を読み、その値 + 1 を新しい番号にする（`CLAUDE.md`「Protocol numbers」）。
    -   [x] `Protocol` の定数を新しい番号にする（要件書 AC-16）。
    -   [x] `.claude/commands/chief.md` と `.claude/commands/staff.md` のすべての `--protocol`（`git grep -- '--protocol'` で、chief を呼ぶ定義がほかにないことも確かめる）と、`docs/dev/guides/chief_guide.md` の 2 章の値の表を、新しい番号にする（要件書 AC-17）。
    -   [x] `docs/dev/chief_architecture.md` の `StaffNextOutput` の節（5.4.37 節。1122 行目の段落）に、待機中の Herdr の読み取りの失敗を連続 3 回に達するまで（連続 2 回まで）許すこと、一覧の失敗で止めたときの 4 つの `detail` の名前と意味、照合の連続の失敗が今の拒否になることを足す。信頼の境界の章の照合の段落（200 行目）に、待機の各回の照合の Herdr の読み取りの失敗は連続 3 回に達するまで拒まずに次の回に回り、その回には何も送らないことを足す（要件書 AC-18）。
    -   [x] `make doc-guard` を走らせ、通ることを確かめる。
-   **完了条件:** 定数、定義、ガイドの番号が等しく、`make doc-guard` が通る。

#### ステップ 1-6: グリーンゲートと記録

-   **変更対象ファイル:** `docs/tasks/0164_staff_herdr_read_retry/03_implementation_plan.md`（記録だけ）
-   **作業内容:**
    -   [x] `make fmt` を走らせる。
    -   [x] `make test` と `make lint` を走らせ、どちらも通ることを確かめる。
    -   [x] `make deadcode` を走らせ、出力がないことを確かめる。
    -   [x] 進捗の記録をコミットする。
-   **完了条件:** グリーンゲートと `make deadcode` が通る。

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

-   **M1（フェーズ 1 完了）:** ステップ 1-1〜1-6 が終わり、グリーンゲートが通る。

### 3.2 PR 構成

本タスクは 1 つのフェーズ（ステップ 1-1〜1-6）で、実装は 1 本の PR で行う。

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-3 は staff の待機の状態の流れを変える、単独で高リスクのステップで、軽いモデルは照合の不一致まで数えて守りを弱めるか、失敗の回の一覧の結果を使って質問や終わりを読み違えやすい。

**自動送信**: auto

## 4. テスト戦略 (Test Strategy)

-   **失敗の種類と照合の印:** ステップ 1-1 と 1-2 の単体のテストが、エラーの型ごとの種類と、照合の拒否の印の有無を確かめる。
-   **待機の振る舞い:** ステップ 1-4 の staff の世界のテストが、`herdr agent list` と `herdr pane process-info` の答えを回ごとに替えて、待機が続くこと、`unreadable` で止まること、照合が拒むこと、上限、数の戻し方を確かめる。
-   **プロトコル番号:** 既存の `cmd/chief/docs_test.go` のテストが確かめる。
-   **実行の経路:** どのテストも `make test` で走る。

## 5. リスク管理 (Risk Management)

-   **照合の守りを弱めること:** 照合の不一致や記録の読み取りの失敗まで数えると、staff 以外の呼び出しを拒む守りが遅れる。§3.3 の印は `staffAncestry.processes` だけが設定し、ステップ 1-2 と 1-4 のテストと壊しての確かめで、不一致を数えないことを確かめる。
-   **失敗の回の値を使うこと:** 失敗の回に一覧の古い値や部分的な値で判定すると、質問や終わりを読み違える。ステップ 1-4 で、失敗の回に `waiting_human` にならないことを確かめる。
-   **入れ直し:** 番号を上げる PR なので、人が実装の PR の `/runpr` の前に、その PR のブランチで chief を入れ直す（§9）。

## 6. 実装チェックリスト (Implementation Checklist)

-   [x] ステップ 1-1: 失敗の種類と連続の失敗の数
-   [x] ステップ 1-2: 照合の拒否の印
-   [x] ステップ 1-3: 3 つの待機の直し
-   [x] ステップ 1-4: 待機のテスト
-   [x] ステップ 1-5: プロトコル番号と今の仕様の文書
-   [x] ステップ 1-6: グリーンゲートと記録
-   [x] PR を作成した: https://github.com/isseis/yt2column/pull/1425
-   [x] PR がマージされた

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

テストの名前は実装で決める。下の表の `staff_next_test.go::<…>` は、ステップ 1-4 で書くテストを、その確かめる内容で示す。実装の PR は、名前を決めたときに本表を書き換える（編集上の訂正）。

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | 一覧の失敗 1 回の後に続き、同じ結果を返す | `test` | `internal/chief/staff_next_test.go::TestStaffNextAwaitEndTransientListFailure` | 1-3, 1-4 |
| AC-02 | 一覧の失敗の回は記録を書かず、上限の確かめと次の回に進む | `test` | `internal/chief/staff_next_test.go::TestStaffNextAwaitEndTransientListFailure`、`internal/chief/staff_next_test.go::TestStaffNextAwaitEndFailuresAtLimit` | 1-3, 1-4 |
| AC-03 | 一覧の連続 3 回の失敗で `unreadable` で止め、記録を残す | `test` | `internal/chief/staff_next_test.go::TestStaffNextAwaitEndListFailsThreeTimes`、`internal/chief/staff_next_test.go::TestStaffNextResumeWithHerdrUnreadable`（直す） | 1-3, 1-4 |
| AC-04 | 失敗の間も上限に数え、上限で `timeout`。3 回目の失敗は上限より先 | `test` | `internal/chief/staff_next_test.go::TestStaffNextAwaitEndFailuresAtLimit` | 1-3, 1-4 |
| AC-05 | 3 つの待機で、照合の失敗 1 回の後に続く | `test` | `internal/chief/staff_next_test.go::TestStaffNextWaitsTolerateRecheckFailure`（3 つの待機の場合） | 1-2, 1-3, 1-4 |
| AC-06 | 照合の失敗の回に一覧の結果を使わない | `test` | `internal/chief/staff_next_test.go::TestStaffNextWaitsTolerateRecheckFailure`（3 つの待機。失敗の回に一覧が質問を示す、または示さなくても結果を使わず、その回に一覧を読まない） | 1-3, 1-4 |
| AC-07 | 照合の連続 3 回の失敗でこれまでどおり `not_staff_pane` で拒む | `test` | `internal/chief/staff_next_test.go::TestStaffNextWaitsRefuseAfterThreeRecheckFailures` | 1-2, 1-3, 1-4 |
| AC-08 | 照合の不一致・run の替わりは数によらずその回に拒むか止める | `test` | `internal/chief/staff_ancestry_test.go::TestHerdrReadRefusalMark`、`internal/chief/staff_next_test.go::TestStaffNextWaitsStopOnChangeAfterFailedRound`（3 つの待機で、先立つ失敗の回の後の不一致と run の替わりを確かめる。`TestStaffNextChangeDuringWait` は変えない） | 1-2, 1-4 |
| AC-09 | 送る直前と記録を書く直前の照合は 1 回の失敗で拒む | `test` | `internal/chief/staff_next_test.go::TestStaffNextRecheckUnderExclusionRefusesOnOneFailure`（質問の記録の前と、失敗の回の上限の処理の 2 つの場合） | 1-4 |
| AC-10 | 待機の 1 回ごとに数え、成功の回で 0 に戻す | `test` | `internal/chief/staff_next_test.go::TestStaffNextAwaitEndAlternatingFailures`（間に成功を挟む場合）、`TestStaffNextAwaitEndTransientListFailure`、`TestStaffNextWaitsTolerateRecheckFailure` | 1-1, 1-3, 1-4 |
| AC-11 | 照合と一覧の交互の失敗も連続 3 回で止め、3 回目の種類で結果が分かれる | `test` | `internal/chief/staff_next_test.go::TestStaffNextAwaitEndAlternatingFailures` | 1-3, 1-4 |
| AC-13 | 止めたときの `detail` が最後の失敗の種類の名前 | `test` | `internal/chief/staff_test.go::TestHerdrFailureOf`、`internal/chief/staff_next_test.go::TestStaffNextAwaitEndListFailsThreeTimes` | 1-1, 1-4 |
| AC-14 | `detail` は決まった名前だけを含む | `test` | AC-13 のテストが `detail` を決まった名前と等しいか比べる | 1-1, 1-4 |
| AC-15 | `staff-release` の `herdr_unreadable` を変えない | `test` | `internal/chief/staff_next_test.go::TestStaffReleaseEdges`（`herdr agent list` が失敗すると `reason` が `herdr_unreadable` になる場合を足す） | 1-4 |
| AC-16 | プロトコル番号を `origin/main` の値 + 1 にする | `static` | マージのときに `mergepr` が `origin/main` の値 + 1 であることを確かめる（`CLAUDE.md`「Protocol numbers」）。実装の時点の値は PR のレビューで読む | 1-5 |
| AC-17 | 定義の `--protocol` とガイドの値の表が定数と等しい | `test` | `cmd/chief/docs_test.go::TestDocumentedProtocolMatches`、`cmd/chief/docs_test.go::TestGuideProtocolMatchesTool`（どちらも既存） | 1-5 |
| AC-18 | `chief_architecture.md` が新しい振る舞いと `detail` を述べる | `manual` | PR のレビューで `StaffNextOutput` の節と信頼の境界の章の照合の段落を読む | 1-5 |

## 8. 完了基準 (Success Criteria)

-   AC-01〜AC-18（欠番の AC-12 を除く）がすべて確かめられている。
-   `make test`、`make lint`、`make deadcode` が通る。
-   壊しての確かめの結果がコミットメッセージにある。

## 9. 次のステップ (Next Steps)

1. 本 PR（3 つの文書）をレビューし、`/runpr` で承認してマージする。
2. `/runplan 0164` でフェーズ 1 を実装し、実装の PR を開く。
3. 番号を上げる PR なので、人が実装の PR の `/runpr` の前に、その PR のブランチで `make install-chief` を走らせて chief を入れ直す（`docs/dev/guides/chief_guide.md` の 2 章）。
4. 実装の PR のマージの後、人が `main` を更新し、`make install-chief` で chief を入れ直す。

## 変更履歴

- 2026-12-15 承認（isseis、#1418）
