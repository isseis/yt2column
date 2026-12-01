# 実装計画書：fixprguard finish の commit 専用制限時間の導入

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-01 |
| Review date | 2026-12-01 |
| Reviewer | isseis |
| Comments | - |

## 1. 実装の概要 (Implementation Overview)

**目的:** [01_requirements.md](01_requirements.md)（以下、要件書）と [02_architecture.md](02_architecture.md)（以下、設計書）に従い、`fixprguard finish` の `git commit` にだけ 30 分の制限時間を掛け、ほかのすべての `git` 呼び出しを 2 分のまま保つ。あわせて、[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md)（以下、ガイド）に制限時間と時間切れの扱いを書く。

**実装原則:**

- 構造は設計書 3.2 節に従う。制限時間を引数で受け取る非公開の関数を足し、`git`・`gitRaw` はシグネチャを変えずにそれらへ `gitTimeout` を渡す。30 分を渡すのは `Worktree.commit` の 1 か所だけである。
- 停止の種類・標準エラーの診断・終了コード・プロトコル番号は変えない（AC-04、AC-05）。`internal/fixprguard/errors.go`・`cmd/fixprguard/main.go`・`internal/fixprguard/types.go`・`.claude/commands/fixpr.md`・`.claude/commands/runpr.md` には手を入れない。
- テストは実時間で 2 分や 30 分を待たない（要件書 4.1）。
- Go のコメント・識別子・文字列リテラルは英語で書く。
- テストを書いた後、対象を壊してテストが失敗することを確かめ、その結果をコミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」、設計書 7.5 節）。
- 一時スクリプト（`_checks/`）は作らない（要件書 5 章）。

### 1.1. 既存コード調査結果

行番号は `origin/main`（`b1f9ae6e`）で確かめた。設計書が確かめたコミット `65b25d86` から、下の箇所の行番号は変わっていない。

- **`git` 呼び出しの経路（`internal/fixprguard/gitstate.go`）:**
  - 25-26 行目: `gitTimeout = 2 * time.Minute` と、そのコメント `// gitTimeout bounds every git call, including ls-remote and push.`。commit だけが 30 分になるので、このコメントは事実と合わなくなる（ステップ 1-2 で直す）。
  - 436-445 行目: `Worktree.git`。コメントは「`gitTimeout` の下で実行する」と書いており、変更後も正しい。
  - 457-461 行目: `Worktree.gitRaw`。`context.WithTimeout(ctx, gitTimeout)` を作り、`w.gitRun.Run` を呼ぶ。`gitRun.Run` を呼ぶのはここだけである。
  - 463-471 行目: `gitFailure`。`context.DeadlineExceeded` を包むエラーを `<rule> timed out` にする。変えない。
  - 513-532 行目: `configListFailure`。期限切れを設定の変化（`PartConfig`）と読む。コメント 519-520 行目の「期限は `gitTimeout` のものとして読む」は、`configList` が `gitRaw` を通り続けるので変更後も正しい。
- **無視されるファイルの走査（`internal/fixprguard/ignored.go`）:** 190-196 行目の `defaultTargetLimits.timeout` が `gitTimeout`。274 行目の `collectTargetsWith` がその期限で `ctx` を作り、`listRun` を呼ぶ。変えない。
- **`Worktree`（`internal/fixprguard/worktree.go`）:**
  - 24-25 行目: `makeTimeout = 30 * time.Minute`。
  - 58-64 行目: `Worktree` の構造体。70-75 行目: `NewWorktree`。
  - 310-319 行目: `Worktree.commit`。315 行目で `w.git(ctx, "commit", args...)` を呼び、失敗を `undoStage(ctx, base, err)` に渡す。
  - 447-453 行目: `undoStage`。受け取った `ctx` で `CheckState` と `git reset` を実行する。
- **`Worktree` を作る箇所:** `NewWorktree` だけである。呼び出しは `cmd/fixprguard/main.go:410`、`cmd/fixprguard/test_helpers.go:218,228,247`、`internal/fixprguard/test_helpers_git.go:357`、`internal/fixprguard/worktree_test.go:27`。`b1f9ae6e` で `grep -rn "Worktree{" internal/fixprguard cmd/fixprguard` を走らせると、当たりは `worktree.go:74`（`NewWorktree` の中の `&Worktree{...}`）だけだった。したがって今は、新しいフィールドがゼロ値のまま使われる経路はない。ただしこれは今の時点の事実である。ステップ 1-3 のガードが限るのはフィールドの参照だけなので、`commitLimit` を省いた複合リテラルが将来足されることは防げない。
- **テスト用の仕組み（`internal/fixprguard/test_helpers_git.go`）:**
  - 42-53 行目: `gitRouter`（`real`・`List`・`fake`・`Calls`・`ConfigList`・`Before`）。
  - 58-65 行目: `listRoute.Run`。無視されるファイルの走査は `gitRouter.Run` を通らず、ここを通る。期限の記録はこの 2 か所に要る。`listRoute.Run` が `Calls` に記録する名前は `git ls-files` で、`gitRaw` 経由の `ls-files`（`changes.go:144`・`gitstate.go:738`・`worktree.go:432`）と同じ文字列になる。名前だけでは、走査の記録とほかの記録を見分けられない。
  - 67-81 行目: `gitRouter.Run`。`git` 以外の呼び出し（`make`・`gh`）は偽物に回し、`git` は `Before` と `ConfigList` を処理してから本物を実行する。
  - 348-358 行目: `newTestWorktree`。`Worktree` と `gitRouter` を返す。399-424 行目の `mustBaseline`・`mustInspect` は自前の `Worktree` で `Begin`・`Inspect` を実行し、`gitRouter` を返さない。
  - 期限を記録する前例は `internal/fixprguard/github_test.go:429-451` の `deadlineRunner` である（`gh` 用）。
- **既存のテスト:**
  - `worktree_flow_test.go:18-87` に `prepared`・`prepareRound`・`finish`・`finishBody`・`mustFinish` がある。`finishBody`（41-46 行目）は `newTestWorktree` を内部で呼ぶので、`commitLimit` を短くしたいテストは自分で `newTestWorktree` を呼ぶ。
  - フックが実行されることは、`TestFinishPostCommitTreeCheck`（268-334 行目）と `TestFinishStopsWhenHooksChangeConfig`（336-369 行目）が確かめている（設計書 3.3 節）。
  - `TestPushRechecks`（`worktree_flow_test.go:625`）と `TestPushReviewed`（`review_test.go:262`）が、`Push`・`PushReviewed` を実行する準備を持つ。
  - `git` の制限時間の値を確かめるテストはない（`internal/fixprguard/*_test.go` を `gitTimeout`・`Deadline()` で `grep` した。当たりは `github_test.go:444` だけ）。
- **構築のガード（`internal/fixprguard/construction_test.go`）:** 42 行目の `restrictedFields` が、フィールドを参照してよい関数とメソッドを限る（`Reviewers.logins`・`WorktreeDir.rootDir`）。66-69 行目の `restrictedFieldOwners` が、そのフィールドを宣言してよい型を挙げる。ここにない型の宣言の中のフィールドは、検出の対象になる。192 行目の `TestRestrictedTypesBuiltByConstructors` は、`_test.go` と `test_helpers*` を除いた本番のファイルを走査する。同じテストの表は、検出する形ごとに 1 行を持つ。
- **ガイド:** `finish` の節は 166-184 行目、8 章の表の `git-failed` の行は 685 行目、`git-state-changed` の行は 675 行目である。675 行目の対処は、commit を `git reset HEAD^` で取り消して修正を作業ツリーに残す方法を書いている。`/fixpr` が停止の後に commit の有無を見分ける方法は `.claude/commands/fixpr.md:877-880` にある。
- **文書のガード:** `cmd/fixprguard/docs_test.go:506` の `TestDocumentedProtocolMatches` が、`.claude/commands/fixpr.md`・`runpr.md` の `--protocol` と `Protocol` の一致を確かめる。制限時間の記述を照合するテストはない（設計書 1 章「ガイドの制限時間の確かめ方」）。
- **新しいテストのヘルパーのファイル:** 要らない。`gitRouter` の拡張と、期限を確かめる補助は既存の `test_helpers_git.go`（`//go:build test`）に置く（`docs/dev/conventions/test_organization.md` の Classification B）。
- **具体型での振り分け:** 本タスクは具体型で振る舞いを選ばない。新しい非公開フィールド `commitLimit` の書き込みと読み取りは、構築のガードで `NewWorktree` と `Worktree.commit` に限る（1.2 節）。`Worktree` の値の作り方そのもの（`restrictedConstructors`）は限らない。

### 1.2. 計画の際に決めたこと（2026-12-01）

- **`commitLimit` を構築のガードに加える:** `construction_test.go` の `restrictedFields` に `commitLimit` を足し、参照してよいのを `NewWorktree`（設定）と `Worktree.commit`（読み取り）だけにする。
  - 理由: 設計書は「別の値を設定するのはこのパッケージのテストだけ」とコメントで約束している。本番コードのほかの箇所が `commitLimit` を使うと、AC-02 が崩れる。「制限時間の範囲」のテストが見つけるのは、そのテストが通る経路だけである。既存の仕組みに 1 項目と数行の表を足すだけで、`make test` がそれを見つける（`CLAUDE.md`「Enforce invariants with the type, not with convention」）。ガードは本番のファイルだけを走査するので、テストが値を短くすることは妨げない。
  - 採らなかった案: コメントだけで守る案。
  - この案は人が選んだ。
  - ADR: なし。パッケージの中のテストの組み立てで、ほかのタスクや構成要素を縛らない。
- **関数の名前:** 設計書の仮の名前 `gitWithin`・`gitRawWithin` をそのまま使う。ADR: なし（関数の名前は本タスクで閉じる）。
- **フェーズと PR の構成:** 設計書 8 章のとおり 2 つのフェーズにし、実装は 1 本の PR にする。ガイドは実装の値を書くので、同じ PR で実装と合わせて読めるほうがよい。ADR: なし（実装の順序と PR の分け方は本タスクで閉じる）。

## 2. 実装ステップ (Implementation Steps)

### フェーズ 1: 制限時間の分離とテスト

#### ステップ 1-1: `gitRouter` の拡張

- **変更対象ファイル:** `internal/fixprguard/test_helpers_git.go`
- **作業内容:**
  - [x] `gitRouter` に、`git` の各呼び出しの始まりに受け取った `ctx` の期限までの残り時間を記録する仕組みを足す。記録には、`Calls` と同じ名前と、どちらの runner を通ったか（`gitRouter.Run` の `git` の経路か、`listRoute.Run` か）を持たせる。名前だけでは走査の記録を見分けられないからである（1.1 節）。期限がない呼び出しは、期限なしと分かる値で記録する。`make`・`gh` の呼び出しは記録しない（設計書 7.1 節）。
  - [x] 呼び出しの名前で指定した `git` 呼び出しを、本物の `git` ではなくテストの関数に処理させる仕組みを足す。その関数は `ctx` を受け取り、出力とエラーを返す。既存の `Before`・`ConfigList` は残し、それらを使う既存のテストは変えない（設計書 7.1 節）。
  - [x] 記録した残り時間を調べる補助を足す。`git` の記録のうち、`git commit` は 30 分の範囲、それ以外（`listRoute.Run` の記録を含む）は 2 分の範囲にあることを確かめる。期待する範囲は AC-01・AC-02 の値（30 分・2 分）から書き、実装の定数を参照しない（設計書 7.1 節「制限時間の範囲」）。
- **完了条件:** 既存のテストが変更なしで通る。

#### ステップ 1-2: 制限時間の分離

- **変更対象ファイル:** `internal/fixprguard/gitstate.go`、`internal/fixprguard/worktree.go`
- **作業内容:**
  - [x] `gitstate.go` に `gitRawWithin`・`gitWithin` を足し、`gitRaw` の本体を `gitRawWithin(ctx, gitTimeout, args...)` に、`git` の本体を `gitWithin(ctx, gitTimeout, rule, args...)` にする。制限時間を掛けた `ctx` は `gitRawWithin` の中で作り、戻る前に `cancel` する（設計書 3.2 節）。
  - [x] `gitstate.go:25` の `gitTimeout` のコメント（今は「すべての `git` 呼び出し」を限ると書く）を、`finish` の `git commit` を除くこと、その制限時間は `commitLimit` であることが分かるように直す。
  - [x] `worktree.go` の定数の組に `commitTimeout = 30 * time.Minute` を足す。コメントは、pre-commit フック（テストと lint）を実行する `finish` の `git commit` の既定の制限時間であることを書く。`makeTimeout` の別名にしない（設計書 1.1 節 H-01）。
  - [x] `Worktree` に非公開フィールド `commitLimit time.Duration` を足し、`NewWorktree` が `commitTimeout` を設定する。フィールドのコメントは、`NewWorktree` が設定し、別の値を設定するのはこのパッケージのテストだけであることを書く。
  - [x] `Worktree.commit` の `w.git(ctx, "commit", args...)` を、`w.gitWithin(ctx, w.commitLimit, "commit", args...)` にする。失敗はこれまでどおり、受け取った `ctx` で `undoStage(ctx, base, err)` に渡す。`git commit` の引数は変えない（AC-03）。
- **完了条件:** `make test` が通る。`git`・`gitRaw`・`gitFailure`・`undoStage` のシグネチャは変わっていない。

#### ステップ 1-3: 構築のガード

- **変更対象ファイル:** `internal/fixprguard/construction_test.go`
- **作業内容:**
  - [x] `restrictedFields` に `commitLimit` を足す。所有する型は `Worktree`、参照してよいのは `NewWorktree` と `Worktree.commit` である（1.2 節）。
  - [x] `restrictedFieldOwners` に `Worktree` を足す。足さないと、`Worktree` の宣言の中の `commitLimit` そのものが検出される（1.1 節）。
  - [x] `TestRestrictedTypesBuiltByConstructors` の表に、`commitLimit` の行を足す。許す形（`Worktree` の宣言、`NewWorktree` の中の設定、`Worktree.commit` の中の読み取り）と、検出する形（ほかのメソッドでの読み取り、ほかの関数での書き込み、同じ名前のフィールドを持つ別の構造体）をそれぞれ少なくとも 1 行置く。
- **完了条件:** `package` という名前のサブテストが本番のファイルで通り、足した行がすべて通る。

#### ステップ 1-4: 制限時間と時間切れのテスト

- **変更対象ファイル:** `internal/fixprguard/worktree_flow_test.go`（`Push`・`PushReviewed` の範囲を確かめる部分は、準備を持つ `review_test.go` に分けてもよい。分けたときは、7 章の表に両方のテストを書く）
- **作業内容:** 設計書 7.1 節の 4 つのテストを足す。エラーの種類は `errors.Is`・`errors.AsType` と `StopKind` で確かめ、`commit timed out` はエラーの文字列に含まれるかで確かめる（設計書 7.1 節「エラーの確かめ方」）。
  - [x] 制限時間の範囲（例: `TestGitCallTimeouts`）: 本物の `git` で成功する `Finish` の各呼び出しの残り時間を、ステップ 1-1 の補助で確かめる。`Begin`・`Inspect` は、`mustBaseline`・`mustInspect` を使わず、テストが自分で `newTestWorktree` で作った `Worktree` から呼び、同じ記録を確かめる。`Push`・`PushReviewed` も同じく確かめる。`CheckReviewState`・`WriteBeginRecord`・`Baseline` は、同じ `gitRaw` と走査の経路を通るので挙げない。記録した `git commit` がちょうど 1 回あること、`listRoute.Run` を通った記録が少なくとも 1 つあり 2 分の範囲にあることも確かめる。
  - [x] 時間切れで stage を取り消す（例: `TestFinishCommitTimeoutUndoesStage`）: `commitLimit` を短くした `Worktree` で、`git commit` を時間切れを起こす差し替え関数にする。差し替え関数の振る舞い（期限が長すぎれば待たずに失敗する、テスト側の上限で打ち切る）は設計書 7.1 節に従う。`ErrGitFailed` を返して `*GitStateError` を含まないこと、`StopKind` が `git-failed` であること、`git reset` が実行されて stage が取り消され、修正したファイルの内容が作業ツリーに残ること、`git commit` より後の呼び出しの残り時間が 2 分の範囲にあること、エラーの文字列が `commit timed out` を含むことを確かめる。
  - [x] 時間切れの間に状態が変わる（例: `TestFinishCommitTimeoutStateChanged`）: 差し替え関数が戻る前に `.git/config` を書き換える。`Parts` が `config` を含むこと、`StopKind` が `git-state-changed` であること、`git reset` が実行されず stage が残ること、エラーの文字列が `commit timed out` を含むことを確かめる。
  - [x] 時間切れの後の比較・`git reset` の失敗（例: `TestFinishCommitTimeoutUndoFailures`）: (1) commit より後の `git config --list` だけを `cmdrunner.ErrOutputTooLarge` を包むエラーにする場合、(2) `git reset` を失敗に差し替える場合の 2 つを、サブテストで確かめる。どちらも `StopKind` が `git-failed` であること、(1) では `git reset` が実行されないこと、(2) では `git reset` の失敗がエラーに含まれることを確かめる。
- AC-04 の診断が 1 行であることと終了コード `1` は、停止を出力に対応づける `cmd/fixprguard` の既存の処理（変えない）に任せ、既存の `cmd/fixprguard` のテストがグリーンゲートで確かめる（設計書 7.2 節）。
- **完了条件:** 4 つのテストが通り、実時間で長く待たない（`go test -run` で数秒で終わる）。

#### ステップ 1-5: 壊し確認

- **変更対象ファイル:** なし（一時的に壊して戻す）
- **作業内容:**
  - [x] 設計書 7.5 節の 5 つの壊し方を 1 つずつ入れ、括弧内のテストが失敗することを確かめて戻す。
  - [x] 設計書 7.5 節が挙げていない次の壊し方も 1 つずつ入れ、名前を挙げたテストが失敗することを確かめて戻す。どう壊すかは実装の際に決める。
    - 無視されるファイルの走査の制限時間が 2 分でなくなる（`TestGitCallTimeouts`）。
    - `undoStage` が、`CheckState` の `ErrGitFailed` の後も `git reset` に進む（`TestFinishCommitTimeoutUndoFailures` の (1)）。
    - `undoStage` が `git reset` の失敗を捨てる（`TestFinishCommitTimeoutUndoFailures` の (2)）。
    - stage の取り消しが作業ツリーの変更も捨てる（`TestFinishCommitTimeoutUndoesStage`）。
    - 時間切れの診断が `commit timed out` でなくなる（`TestFinishCommitTimeoutUndoesStage`・`TestFinishCommitTimeoutStateChanged`）。
    - `gitRaw` などほかのメソッドが `w.commitLimit` を読む（`TestRestrictedTypesBuiltByConstructors`）。
  - [x] 結果を、そのテストを足すコミットのメッセージに記録する。
- **完了条件:** すべての壊し方で、名前を挙げたテストが失敗した記録がある。

### フェーズ 2: ガイドの更新

フェーズ 1 の実装を前提にする（ガイドは実装の値と振る舞いを書く）。

#### ステップ 2-1: ガイドの記述

- **変更対象ファイル:** `docs/dev/guides/fixprguard_guide.md`
- **作業内容:**
  - [x] `finish` の節（166-184 行目）に、設計書 3.4 節の 1〜5 項を書く。5 項の取り消しのコマンドは `git reset --mixed <基準値の commit>` とし、ほかのモードを使わないことも書く。`--mixed` は commit と stage を取り消して作業ツリーの変更を残すが、`--keep`・`--merge` は作業ツリーを基準値に戻して修正を捨て、`--soft` は stage を残し、`--hard` はすべてを捨てるからである。
  - [x] 同じ節に、基準値の commit の確かめ方を書く。基準値の commit は `begin` を実行した時点の HEAD であり、`begin` が出力した `baseline` の `.` で分けた 2 番目の欄から取る。`git reflog` では推測しない（前のラウンドの commit や `git reset` のエントリと見分けがつかなくなるため。`baseline` が手元にないときだけ `git reflog --date=iso` を代わりに使う）。`HEAD^` には頼らない。commit が作られていなければ正当な commit を、フックが commit を足していれば別の commit を指すからである。commit を作ったかどうかの見分け方は `.claude/commands/fixpr.md:877-880` と合わせる。
  - [x] 8 章の表の `git-failed` の行（685 行目）の対処に、設計書 3.4 節の「8 章の表の `git-failed` の行」の箇条の内容（`dirty-work-tree` で止まったときの片付け方と、検証されていない commit を次の `begin` が取り込むこと）を足す。
  - [x] `build-checks-failed` の行は変えない（設計書 3.4 節）。
- **完了条件:** AC-06 の 3 点が書かれており、書いた制限時間と停止の扱いが、`gitstate.go`・`worktree.go` の実装と一致する。

#### ステップ 2-2: グリーンゲートと記録

- **変更対象ファイル:** `docs/tasks/0144_fixprguard_commit_timeout/03_implementation_plan.md`（記録だけ）
- **作業内容:**
  - [x] `make fmt` を走らせる。
  - [x] `make test` と `make lint` を走らせ、どちらも通ることを確かめる。
  - [x] `make doc-guard` を走らせ、通ることを確かめる。
  - [x] 7 章の `Diff record (AC-05)` を、`requirements_process.md` §4「`diff` verification」の決まったコマンドで取り、本計画書に記録する。
  - [x] 記録をコミットする。
- **完了条件:** グリーンゲートと `make doc-guard` が通り、差分の記録がある。

### PR-1 作成ポイント: finish commit timeout and guide

**対象ステップ**: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 2-1 / 2-2

**推奨タイトル**: `fix(0144): fixprguard finish の git commit に専用の 30 分の制限時間を設ける`

**レビュー観点**: 30 分が Worktree.commit からだけ渡り、ほかの git 呼び出しと undoStage が 2 分のままであること / 時間切れのテストが commit の ctx を実際に期限切れにし、実時間を待たないこと / 停止の種類・診断・プロトコル番号が変わらないこと / ガイドの制限時間と片付けの手順が実装と合うこと

**実装モデル要件**: standard+high-review

**判定理由**: ステップ 1-4 は、時間切れの後に stage を取り消す回復の経路（undoStage）を、commit の ctx を実際に期限切れにして確かめる、孤立した高リスクのステップに当たる。上位のモデルでなければ、commit の ctx から undoStage の ctx を作る誤りを見逃すテストや、実時間を待つ差し替え関数を書くおそれがあるため

**自動送信**: auto

- [x] グリーンゲート（`_context.md` の "Green gate" 参照）がパスしていることを確認した
- [x] PR を作成した: https://github.com/isseis/yt2column/pull/1270
- [x] PR がマージされた
- [-] 次のブランチへ切り替えた（次ステップは新しいブランチで作業する）

## 3. 実装順序とマイルストーン (Implementation Order and Milestones)

### 3.1. マイルストーン

- **M1（フェーズ 1 完了）:** ステップ 1-1〜1-5 が終わり、`git commit` だけが 30 分、ほかの `git` 呼び出しが 2 分で実行され、4 つのテストと構築のガードが通り、壊し確認の記録がある。
- **M2（フェーズ 2 完了）:** ステップ 2-1〜2-2 が終わり、ガイドが実装と一致し、グリーンゲートと `make doc-guard` が通り、差分の記録がある。

### 3.2. PR 構成

| PR | 対象ステップ | 主な変更内容 | 実装モデル要件 | 自動送信 |
|---|---|---|---|---|
| PR-1 | 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 2-1 / 2-2 | `git commit` 専用の制限時間、`gitRouter` の拡張、構築のガード、4 つのテスト、ガイドの更新 | standard+high-review | auto |

## 4. テスト戦略 (Test Strategy)

- **ユニットテスト:** `internal/fixprguard` に設計書 7.1 節の 4 つのテストを置く。本物の `git` を使い、`git commit` の時間切れだけを差し替える。差し替える理由は設計書 7.1 節「差し替える理由」のとおりである。
- **構築のガード:** `construction_test.go` の `TestRestrictedTypesBuiltByConstructors` に `commitLimit` を加え、本番のファイルで `commitLimit` を設定できるのが `NewWorktree`、読めるのが `Worktree.commit` だけであることを確かめる。
- **既存のテストの再利用:** フックが実行されること（AC-03）は、既存の `TestFinishPostCommitTreeCheck` と `TestFinishStopsWhenHooksChangeConfig` が確かめる。CLI の契約と停止の出力は、既存の `cmd/fixprguard` のテストがグリーンゲートで確かめる（設計書 7.2 節）。
- **後方互換性:** プロトコル番号とコマンドの文書を変えないことは、`Diff record (AC-05)` と既存の `TestDocumentedProtocolMatches` で確かめる。
- **統合テスト:** なし（設計書 7.2 節）。

## 5. リスク管理 (Risk Management)

- **制限時間の範囲のテストの不安定さ:** 残り時間は各呼び出しの始まりで測り、制限時間は呼び出しごとに新しく掛かるので、`Finish` 全体が遅くても値は縮まない（設計書 7.1 節）。範囲の下側の境界（29 分・1 分）には十分な余裕がある。それでも失敗したときは、テストではなく、期限の作り方（呼び出しの外で `ctx` を作るなど）を疑う。
- **時間切れのテストの待ち時間:** 差し替え関数がテスト側の上限で打ち切るので、誤った実装でもテストは長く待たない（設計書 7.1 節）。
- **フックの子孫のプロセス:** 時間切れで止めるのは直接の子の `git` だけで、残余リスクは要件書 4.2 節・設計書 5 章のとおり変わらない。ガイドに確かめ方を書く（ステップ 2-1）。
- **再インストールまでの食い違い:** マージの後、利用者が最新の `main` から `make install-fixprguard` を実行するまでは、インストールされたツールは 2 分のままである（設計書 8 章）。9 章の次のステップに書く。

## 6. 実装チェックリスト (Implementation Checklist)

- [x] PR-1 マージ済み（対象ステップ: 1-1 / 1-2 / 1-3 / 1-4 / 1-5 / 2-1 / 2-2）

## 7. 受け入れ基準の検証 (Acceptance Criteria Verification)

**ラベル:** ラベルは `test`・`static`・`diff`・`manual` のどれかである（`requirements_process.md` §4）。テストの名前は、同じ目的のまま実装の際に変えてよい。変えたときは、この表を同じコミットで直す。

| AC | 要件の要約 | 種別 | 検証箇所・方法 | 対応ステップ |
|---|---|---|---|---|
| AC-01 | `finish` の `git commit` は 30 分の制限時間で実行される | `test` | `internal/fixprguard/worktree_flow_test.go::TestGitCallTimeouts` | 1-1, 1-2, 1-4 |
| AC-02 | `git commit` 以外のすべての `git` 呼び出し（無視されるファイルの走査を含む）は 2 分 | `test` | `internal/fixprguard/worktree_flow_test.go::TestGitCallTimeouts`、`internal/fixprguard/worktree_flow_test.go::TestFinishCommitTimeoutUndoesStage` | 1-1, 1-2, 1-4 |
| AC-02 | （同上。`commitLimit` を読めるのが `Worktree.commit` だけであること） | `static` | `internal/fixprguard/construction_test.go::TestRestrictedTypesBuiltByConstructors` | 1-3 |
| AC-03 | `git commit` はフックを無効にするオプションを渡さず、フックを実行する | `test` | 既存の `internal/fixprguard/worktree_flow_test.go::TestFinishPostCommitTreeCheck`、`internal/fixprguard/worktree_flow_test.go::TestFinishStopsWhenHooksChangeConfig` | 1-2 |
| AC-04 | 30 分を超えたときの 3 つの分岐の停止と stage の扱いが現行と同じ | `test` | `internal/fixprguard/worktree_flow_test.go::TestFinishCommitTimeoutUndoesStage`、`internal/fixprguard/worktree_flow_test.go::TestFinishCommitTimeoutStateChanged`、`internal/fixprguard/worktree_flow_test.go::TestFinishCommitTimeoutUndoFailures` | 1-1, 1-2, 1-4 |
| AC-05 | プロトコル番号を変えず、`fixpr.md`・`runpr.md` に差分がない | `diff` | `Diff record (AC-05)`（記録した差分の読み取り。下の記録） | 2-2 |
| AC-05 | （同上。文書の `--protocol` と `Protocol` の一致） | `static` | 既存の `cmd/fixprguard/docs_test.go::TestDocumentedProtocolMatches` | 2-2 |
| AC-06 | ガイドに `finish` の制限時間・ほかの `git` 呼び出しの制限時間・時間切れの扱いが実装と一致して書かれている | `manual` | PR のレビューでガイドを読み、`gitstate.go`・`worktree.go` の値と比べる。AC-06 は値（30 分・2 分）を含むが、文書のテストでは照合しない。設計書 1 章「ガイドの制限時間の確かめ方」がそう決めている。根拠は、手間が誤りの害に見合わない文書のテストを足さないという `CLAUDE.md`「Testing Strategy」の規則である | 2-1 |

Diff record (AC-05):

- Compared paths: `.claude/commands/fixpr.md`, `.claude/commands/runpr.md`, `internal/fixprguard/types.go`
- Merge-base: `181d1c1e20b83cbdda9cffcad52e89a3bbb5b62e`
- Compared commit: `56fd014c54566a312fca7f03b469e38673257bf9`

Path diff:

````text
````

期待する結果は、3 つのパスの差分が空であることである。`Protocol` を宣言する `internal/fixprguard/types.go` を比べるパスに含め、番号が変わっていないことを直接読めるようにする。

## 8. 完了基準 (Success Criteria)

- AC-01〜AC-06 がすべて確かめられている。
- `make test`、`make lint`、`make doc-guard` が通る。
- 壊し確認の結果が、各テストを足したコミットのメッセージにある。
- `Diff record (AC-05)` が本計画書にあり、差分が空である。

## 9. 次のステップ (Next Steps)

1. 本計画書の PR をレビューし、`/runpr` で承認してマージする。
2. マージの後、`/runplan 0144` でフェーズ 1・2 を実装し、実装の PR を開く。
3. 実装の PR のマージの後、利用者が最新の `main` から `make install-fixprguard` で再インストールする（設計書 8 章）。

## 変更履歴

- 2026-12-01 承認（isseis、#1267）
