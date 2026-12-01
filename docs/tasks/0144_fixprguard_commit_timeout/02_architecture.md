# アーキテクチャ設計書：fixprguard finish の commit 専用制限時間の導入

## Document Status

| Item | Value |
|---|---|
| Status | `draft` |
| Created | 2026-12-01 |
| Review date | - |
| Reviewer | - |
| Comments | - |

## 1. 設計の全体像

本書は、[01_requirements.md](01_requirements.md)（以下、要件書）の F-001・F-002 を実現する設計を定める。`fixprguard finish` が実行する `git commit` にだけ 30 分の制限時間を掛け、ほかのすべての `git` 呼び出しは今までどおり 2 分とする。あわせて、[fixprguard_guide.md](../../dev/guides/fixprguard_guide.md)（以下、ガイド）に制限時間と時間切れの扱いを書く。

本書の行番号は、コミット `65b25d86`（`origin/main`）で確かめた。

**現状の仕組み:**

- `fixprguard` の `git` 呼び出しには 2 つの経路がある。
  - **`Worktree.gitRaw` 経由:** `Worktree.gitRaw`（`internal/fixprguard/gitstate.go:457-461`）が、渡された `ctx` から `gitTimeout`（2 分、`gitstate.go:26`）の `context.WithTimeout` を作って `gitRun` で `git` を起動し、戻る前に `cancel` する。`Worktree.git`（`gitstate.go:439-445`）は `gitRaw` を呼び、失敗を `gitFailure`（`gitstate.go:463-471`）で `ErrGitFailed`（規則の名前と `timed out` などの理由だけを持つ）に変える。`gitRun.Run` を呼ぶのは `gitRaw` の 1 か所だけである（`gitstate.go:460`）。
  - **無視されるファイルの走査:** `listRun` 経由で、走査全体に `defaultTargetLimits.timeout`（値は `gitTimeout`、`internal/fixprguard/ignored.go:195`）の制限時間を掛ける（`ignored.go:274`）。
- `finish` の commit は `Worktree.commit`（`internal/fixprguard/worktree.go:310-319`）が `w.git(ctx, "commit", args...)` で実行するため、2 分の制限時間が掛かる。失敗すると `undoStage(ctx, base, err)`（`worktree.go:447-453`）が、`commit` が受け取った `ctx`（`Finish` の `ctx`）で `CheckState` と `git reset` を実行する。
- `make` の各ターゲットは `Worktree.runMake`（`worktree.go:371-374`）が `makeTimeout`（30 分、`worktree.go:25`）で実行する。
- CLI の `main` は `context.Background()` を渡す（`cmd/fixprguard/main.go:194`）。`Finish` の `ctx` に期限はない。

**設計原則:**

- **長い制限時間は呼び出し 1 か所に閉じる。** 制限時間を引数で受け取る非公開の関数を 1 つ足し、既存の `git`・`gitRaw` は今のシグネチャのまま、それに `gitTimeout` を渡すだけにする。30 分を渡すのは `Worktree.commit` の 1 か所だけである。既定の経路が 2 分のままなので、今後足される `git` 呼び出しも何もしなければ 2 分になる（要件書 4.5、[design_handoff.md](design_handoff.md) H-01）。
- **時間切れの後片付けは commit の期限に巻き込まない。** commit 用の `ctx` は、制限時間を掛ける関数の中だけで作って閉じる。`undoStage` には `Finish` から受け取った `ctx` をそのまま渡すので、`undoStage` の各 `git` 呼び出しには新しい 2 分の制限時間が掛かる（要件書 4.3）。
- **停止の分類とメッセージは変えない。** 時間切れの分類は既存の `gitFailure` に任せ、規則の名前も `commit` のままにする。停止の種類（`git-failed`・`git-state-changed`）、標準エラーの診断（`commit timed out`）、終了コード、プロトコル番号はどれも変わらない（AC-04、AC-05）。
- **フックは飛ばさない。** `git commit` の引数は変えず、`--no-verify` などを足さない（AC-03）。

**設計の際に決めたこと（2026-12-01）:**

- **commit の制限時間の持ち方:** `Worktree` に非公開フィールド `commitTimeout` を持たせ、`NewWorktree` が定数 `commitTimeout`（30 分）で設定する。`Worktree.commit` はこのフィールドの値を制限時間として渡す。
  - 理由: 要件書 4.3 の「commit の時間切れの後の `undoStage` が commit の期限に巻き込まれない」ことを自動テストで確かめるには、commit の `ctx` を実際に期限切れにする必要がある。フィールドなら、テストは自分の `Worktree` だけで値を短くできる。`t.Parallel` のほかのテストにも影響しない。
  - 採らなかった案: パッケージの定数だけにする案（30 分を待たない限り、commit の `ctx` から `undoStage` の `ctx` を作る誤りを自動テストで見つけられない）。パッケージ変数をテストで差し替える案（並列のテストと衝突する）。
  - 人が選んだ。
  - ADR: なし。`fixprguard` の内部構造とテストの組み立て方で、ほかのタスクや構成要素を縛らない。
- **ガイドの制限時間の確かめ方:** ガイドに書く制限時間（30 分・2 分）は、`cmd/fixprguard/docs_test.go` で実装の定数と照合せず、PR レビューで読んで確かめる（`manual`）。
  - 理由: `docs_test.go` は既存の制限時間の記述（`interaction-limits` の 2 分、`review-state` の 15 分など）をどれも照合していない。値はめったに変わらない。照合するには、`cmd/fixprguard` から非公開の定数を参照する手段を足す必要があり、手間が誤りの害に見合わない（`CLAUDE.md`「Testing Strategy」の文書テストの規則）。
  - 採らなかった案: 定数を参照できるようにして `docs_test.go` で照合する案。
  - 人が選んだ。
  - ADR: なし。本タスクの検証方法の選択で、ほかのタスクを縛らない。

### 1.1. 申し送りへの対応

| 項目 | 採った方法 |
|---|---|
| H-01（`git commit` だけに専用の制限時間を掛ける構造） | 制限時間を引数で受け取る非公開の関数を 1 つ足し、`git`・`gitRaw` はシグネチャと既定の 2 分を変えずにそれを呼ぶ。30 分は `Worktree.commit` からだけ渡す（3.2 節）。30 分は `makeTimeout` の別名にせず、専用の定数 `commitTimeout` とする。`make` と commit の制限時間は理由が別なので、片方を変えてももう片方が変わらないようにするためである |
| H-02（実時間を待たずに検証するテスト手法） | テスト用の `gitRouter` に、各呼び出しが受け取った `ctx` の期限の記録と、指定した呼び出しを差し替える仕組みを足す。期限の範囲を確かめるテストと、`commitTimeout` を短くして commit の `ctx` を実際に期限切れにするテストの 2 種類を置く（7 章） |
| H-03（ガイドの記述を文書テストで照合するか） | 照合しない。PR レビューで読んで確かめる（上の「設計の際に決めたこと」） |

### 1.2. 概念モデル

矢印 A → B は「A が B を、ラベルの制限時間で実行する」を表す。緑のノードが本タスクで変わる部分である。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    FIN["Worktree.Finish"]
    MAKE["make fmt / test / lint"]
    OTHER["git（commit 以外）<br>status・config・add・diff など"]
    COMMIT["git commit<br>（pre-commit フックを実行）"]
    UNDO["undoStage<br>CheckState と git reset"]
    T2[("gitTimeout<br>2 分")]
    T30M[("makeTimeout<br>30 分")]
    T30C[("commitTimeout<br>30 分")]

    FIN -->|"makeTimeout"| MAKE
    FIN -->|"gitTimeout"| OTHER
    FIN -->|"commitTimeout"| COMMIT
    COMMIT -->|"失敗・時間切れのとき"| UNDO
    UNDO -->|"gitTimeout（呼び出しごとに新しく）"| OTHER
    T2 -.- OTHER
    T30M -.- MAKE
    T30C -.- COMMIT

    class FIN,MAKE,OTHER,UNDO process
    class COMMIT enhanced
    class T2,T30M data
    class T30C enhanced

    subgraph Legend["Legend"]
        L1["既存の処理"]
        L2[("既存の制限時間の値")]
        L3["本タスクで変わる処理・値"]
    end
    class L1 process
    class L2 data
    class L3 enhanced
```

点線は、制限時間の値とそれを使う処理の対応を表す。

## 2. システム構成

### 2.1. 全体構成

構成要素とその関係は変わらない。`cmd/fixprguard` が `fixprguard.NewWorktree`（`internal/fixprguard/worktree.go:70-75`）で `Worktree` を作り（`cmd/fixprguard/main.go:410`）、`finish` サブコマンドが `Worktree.Finish` を呼ぶ。変わるのは `internal/fixprguard` の中で、`git commit` に渡す制限時間だけである。

矢印 A → B は「A が B を呼ぶ」を表す。

```mermaid
flowchart LR
    classDef data fill:#e6f7ff,stroke:#1f77b4,stroke-width:1px,color:#0b3d91;
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CLI["cmd/fixprguard<br>finish"]
    NEW["NewWorktree"]
    WT[("Worktree<br>commitTimeout")]
    COMMIT["Worktree.commit"]
    GIT["Worktree.git"]
    RAW["Worktree.gitRaw"]
    WITHIN["制限時間を引数で受け取る<br>非公開の関数"]
    RUN["gitRun（cmdrunner.Runner）"]

    CLI --> NEW
    NEW -->|"commitTimeout を設定"| WT
    CLI --> COMMIT
    COMMIT -->|"commitTimeout を渡す"| WITHIN
    GIT --> RAW
    RAW -->|"gitTimeout を渡す"| WITHIN
    WITHIN --> RUN

    class CLI,GIT,RAW,RUN process
    class NEW,COMMIT enhanced
    class WT enhanced
    class WITHIN enhanced

    subgraph Legend["Legend"]
        L1["既存の処理（変更なし）"]
        L2["本タスクで足す・変える処理とデータ"]
    end
    class L1 process
    class L2 enhanced
```

図の `CLI → COMMIT` は、実際には `Worktree.Finish` を経由する（`worktree.go:297`）。

### 2.2. コンポーネント配置

新しいパッケージやファイルは足さない。変更は `internal/fixprguard` の既存ファイルと、そのテスト、ガイドに閉じる（3.1 節）。

## 3. コンポーネント設計

### 3.1. 変更するファイルと責務

| ファイル | 変更 | 責務 |
|---|---|---|
| `internal/fixprguard/gitstate.go` | 変更 | 制限時間を引数で受け取る非公開の関数を足し、`gitRaw` はそれに `gitTimeout` を渡すだけにする。`git`・`gitRaw`・`gitFailure` のシグネチャと振る舞いは変えない（AC-02、AC-04） |
| `internal/fixprguard/worktree.go` | 変更 | 定数 `commitTimeout`（30 分）を足し、`Worktree` に非公開フィールド `commitTimeout` を足して `NewWorktree` で設定する。`Worktree.commit` は `git commit` をこのフィールドの制限時間で実行し、失敗を規則の名前 `commit` の `gitFailure` に変えて `undoStage` に渡す（AC-01、AC-03、AC-04） |
| `internal/fixprguard/test_helpers_git.go` | 変更 | `gitRouter` に、各呼び出しが受け取った `ctx` の残り時間の記録と、指定した `git` 呼び出しを関数で差し替える仕組みを足す（7 章） |
| `internal/fixprguard/worktree_flow_test.go` | 変更 | 制限時間と時間切れのテストを足す（7.1 節） |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | `finish` の制限時間と時間切れの扱いを書く（3.4 節、AC-06） |

変えないもの:

- `internal/fixprguard/types.go:21` の `Protocol`（`9`）、`.claude/commands/fixpr.md`、`.claude/commands/runpr.md`（AC-05）。
- `internal/fixprguard/errors.go`（停止の種類とその分類）と `cmd/fixprguard/main.go`（終了コードと停止の出力）。
- `gitTimeout`・`makeTimeout`・`githubTimeout`（`internal/fixprguard/github.go:23`）の値と、無視されるファイルの走査の制限時間（`ignored.go:195`）。

`Worktree` を作るのは `NewWorktree` だけである（`cmd/fixprguard/main.go:410`、`cmd/fixprguard/test_helpers.go:218,228,247`、`internal/fixprguard/test_helpers_git.go:357`、`internal/fixprguard/worktree_test.go:27`。`Worktree{` の複合リテラルはない。`65b25d86` で `grep` して確かめた）。そのため、新しいフィールドが 0 のまま使われる経路はない。

### 3.2. 型と定数

```go
const (
	// gitTimeout bounds every git call but finish's git commit (unchanged).
	gitTimeout = 2 * time.Minute

	// commitTimeout bounds finish's git commit, which runs the pre-commit
	// hooks (tests and lint).
	commitTimeout = 30 * time.Minute
)

type Worktree struct {
	dir     WorktreeDir
	gitRun  cmdrunner.Runner
	listRun cmdrunner.Runner
	makeRun cmdrunner.Runner
	rand    io.Reader
	// commitTimeout bounds git commit; NewWorktree sets it to the constant
	// commitTimeout, and only tests in this package set another value.
	commitTimeout time.Duration
}
```

制限時間を引数で受け取る非公開の関数は、`gitRaw` の今の本体（`context.WithTimeout`、`cmdrunner.GitHardening` を前に付けた引数、`gitRun.Run`）を持ち、`ctx` と制限時間と `git` の引数を受け取って出力とエラーを返す。名前は実装計画で決める。

- `gitRaw` はこの関数に `gitTimeout` を渡すだけになる。`git`・`configList`・`gitConfig` などの既存の呼び出しは何も変えずに 2 分のままである。
- `Worktree.commit` はこの関数に `w.commitTimeout` を渡す。失敗は `gitFailure("commit", err)` で `ErrGitFailed` に変え、これまでどおり `undoStage(ctx, base, …)` に渡す。規則の名前 `commit` と `gitFailure` は変えないので、時間切れの診断は今と同じ `commit timed out` になる（`gitstate.go:463-466`）。
- `undoStage` に渡す `ctx` は `Worktree.commit` が受け取った `ctx` であり、制限時間を掛けた `ctx` ではない。後者は関数の中で作り、戻る前に `cancel` する。

`commitTimeout` は公開しない。CLI の契約（サブコマンド・フラグ・出力・終了コード）に現れる値ではなく、ガイドには利用者向けの説明として値を書く（3.4 節）。

### 3.3. 既存のテストとの関係

- `git commit` の制限時間や `gitTimeout` の値を確かめている既存のテストはない（`internal/fixprguard/*_test.go` を `gitTimeout`・`Deadline()` で `grep` して確かめた。`Deadline()` を読むのは `github_test.go:444` の `gh` 用の `deadlineRunner` だけである）。値を変えても失敗する既存のテストはない。
- `gitstate_test.go:562,616` の `timed_out` の行は、`git config --list` の時間切れを `PartConfig` に分類する `configListFailure`（`gitstate.go:521-532`）を確かめている。本設計は `configList` の経路を変えないので、そのまま通る。
- pre-commit フックが `finish` の commit で実行されることは、既存の `TestFinishPostCommitTreeCheck`（`worktree_flow_test.go:268-334`。pre-commit フックが足した stage を検出する）と `TestFinishStopsWhenHooksChangeConfig` の `after_commit`・`after_failed_commit`（`worktree_flow_test.go:336-369`）が確かめている。`--no-verify` を足すとこれらは失敗する。本設計は commit の引数を変えないので、これらのテストが AC-03 の検証になる。

### 3.4. ガイドの更新（F-002）

ガイドの次の箇所に書く。文言と位置の細部は実装計画で決める。

- **`finish` の節（ガイド 166-184 行目）:** 次の 3 点を書く（AC-06）。
  1. `make fmt`・`make test`・`make lint` の各ターゲットの制限時間は 30 分である。`git commit` は pre-commit フック（テストと lint）を実行するので、専用の 30 分の制限時間で実行する。
  2. `git commit` 以外の `git` 呼び出しの制限時間は 2 分である。
  3. `git commit` が時間切れになったときの扱い。git の状態が基準値と一致し `git reset` が成功すれば、`git-failed`（標準エラーの診断は `commit timed out`）で止まり、stage を取り消して作業ツリーの変更を残す。`git reset` が失敗した場合も `git-failed` で止まる。基準値と一致しない場合（`git-state-changed`）と、比較そのものが失敗した場合（`git-failed`）は、stage を取り消さない。
- フックが起動した子孫のプロセスは時間切れの後も動き続けうること（4.2 節の残余リスク）は、ガイドの 7.2.4（git の状態の比較）の「保証しないこと」に足すかを実装計画で決める。要件書の AC-06 は求めていない。

## 4. エラーハンドリング設計

新しいエラー型、停止の種類、メッセージの形は足さない。`git commit` の失敗は、制限時間によらず今と同じ経路で扱う。

| 状況 | エラー | 停止の種類（標準出力の `stop`） | stage |
|---|---|---|---|
| 30 分を超え、`undoStage` の `CheckState` が一致し `git reset` が成功 | `ErrGitFailed`（`commit timed out`） | `git-failed` | 取り消す。作業ツリーの変更は残す |
| 30 分を超え、`CheckState` が状態の変化を見つけた | `*GitStateError`（`parts` 付き）と上のエラーの `errors.Join` | `git-state-changed` | 取り消さない（`git reset` を実行しない） |
| 30 分を超え、`CheckState` が `ErrGitFailed` で失敗 | `ErrGitFailed` | `git-failed` | 取り消さない |
| 30 分を超え、`git reset` が失敗 | `ErrGitFailed` | `git-failed` | 取り消せていない |

停止の種類は `StopKind`（`internal/fixprguard/errors.go:114`）が決める。`ErrGitStateChanged` を `ErrGitFailed` より先に調べるので（`errors.go:124-125,142-143`）、2 行目は `git-state-changed` になる。CLI は標準エラーに 1 行の診断を書き、終了コード `1` で止まる（`cmd/fixprguard/main.go:347-359`）。

## 5. セキュリティ考慮事項

- **`docs/dev/security.md` の適用:** N/A（要件書 4.2 節）。
- **新しい信頼の境界:** なし。外部入力の検査は変えない（要件書 3.2 節）。
- **開発ツールのガード（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）は弱めない。**
  - pre-commit フックを飛ばさない（3.3 節、AC-03）。
  - 2 分の制限時間は、`git commit` 以外のすべての `git` 呼び出しに残る。既定の経路（`gitRaw`）が 2 分のままなので、`git config --list` が FIFO で止まる場合（ガイド 616 行目）や無視されるファイルの走査（ガイド 753 行目）の上限は広がらない（AC-02）。
  - commit の前後の `CheckState`、`undoStage` の状態比較、`checkCommit` の検証は変えない。
- **残余リスク:** フックがハングしたとき、`finish` が `git-failed` で止まるまでの最大の待ち時間が 2 分から 30 分に延びる（`make` の各ターゲットと同じ上限）。時間切れで止めるのは直接の子プロセスの `git` だけである（`git` 用の runner はプロセスグループを使わず、`internal/cmdrunner/runner.go:143-156` の `runDirect` は直接の子だけを止める）。フックが起動した子孫のプロセスは、止めた後も動き続けて `undoStage` の比較の後に作業ツリーを書き換えうる。これは 2 分の今も同じであり、本タスクでは変えない（要件書 4.2 節）。脅威の構成は変わらないので、脅威モデルの図は省く。

## 6. 処理フロー詳細

`finish` の commit から後の流れを示す。矢印 A → B は「A の次に B を実行する」を表す。分岐のラベルは前の処理の結果である。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    STAGE["stage と確認<br>（各 git は 2 分）"]
    COMMIT["git commit<br>（commitTimeout: 30 分）"]
    CHECK["checkCommit<br>（各 git は 2 分）"]
    OK["commit の SHA を返す"]
    UNDOCS["undoStage: CheckState<br>（Finish の ctx から、各 git は 2 分）"]
    RESET["git reset（2 分）"]
    FAILED["git-failed<br>stage を取り消し済み"]
    CHANGED["git-state-changed<br>stage は残す"]
    GITFAIL["git-failed<br>stage は残す"]

    STAGE --> COMMIT
    COMMIT -->|"成功"| CHECK
    CHECK --> OK
    COMMIT -->|"失敗・時間切れ"| UNDOCS
    UNDOCS -->|"一致"| RESET
    UNDOCS -->|"状態の変化"| CHANGED
    UNDOCS -->|"git の失敗"| GITFAIL
    RESET -->|"成功"| FAILED
    RESET -->|"失敗"| GITFAIL

    class STAGE,CHECK,OK,UNDOCS,RESET process
    class COMMIT enhanced
    class FAILED,CHANGED,GITFAIL problem

    subgraph Legend["Legend"]
        L1["既存の処理（変更なし）"]
        L2["制限時間が変わる処理"]
        L3["停止"]
    end
    class L1 process
    class L2 enhanced
    class L3 problem
```

`undoStage` の `CheckState` は、commit の期限を持つ `ctx` ではなく `Finish` が受け取った `ctx` で動く。もし commit の期限切れの `ctx` が渡ると、`CheckState` の最初の `git config --list` が期限切れで失敗し、`configListFailure` が設定の変化（`git-state-changed`、`parts` は `config`）と読み違える（`gitstate.go:518-520,525-526`）。7.1 節のテストはこの誤りを捕まえる。

## 7. テスト戦略

### 7.1. ユニットテスト戦略

すべて `internal/fixprguard` のテストとして置く。実時間で 2 分や 30 分を待たない（要件書 4.1）。

**テスト用の仕組み（`gitRouter` の拡張）:**

- `gitRouter`（`internal/fixprguard/test_helpers_git.go:42-81`）は、`Worktree` の `gitRun` と `listRun` の両方を受け持つ。各呼び出しで、受け取った `ctx` の期限までの残り時間を呼び出しの名前（`Calls` と同じ形）とともに記録する。期限がない呼び出しも、ないことが分かる形で記録する。方式は `github_test.go:440-449` の `deadlineRunner` と同じである。
- 指定した `git` 呼び出し（例: `git commit`）を、本物の `git` の代わりにテストの関数で処理できるようにする。その関数は `ctx` を受け取り、出力とエラーを返す。既存の `Before`（呼び出しの前に関数を実行する）と `ConfigList`（`git config --list` の結果を差し替える）と同じ考え方である。

**テスト:**

| テスト | 確かめること | AC |
|---|---|---|
| 制限時間の範囲 | 実際の `git` で成功する `Finish` を実行し、`git commit` の残り時間が `commitTimeout` 以下で、かつ `commitTimeout` に近い（1 分程度の誤差を許す下限を置き、`gitTimeout` や 5 分・10 分では失敗する）ことを確かめる。ほかのすべての `git` 呼び出し（無視されるファイルの走査を含む）の残り時間が `gitTimeout` 以下で、かつ `gitTimeout` に近いことを確かめる。`Inspect` と `Push` の呼び出し（`ls-remote`・`push`・`symbolic-ref` など）も同じく確かめる | AC-01、AC-02 |
| 時間切れで stage を取り消す | `commitTimeout` を短くした `Worktree` で、`git commit` を「`ctx` の期限切れまで待ち、`ctx.Err()` を返す」関数に差し替える（フックのハングにあたる）。`Finish` が `ErrGitFailed` を返し、`*GitStateError` を含まず、`StopKind` が `git-failed` であることを確かめる。stage が取り消され、作業ツリーの変更が残り、`HEAD` が動かず、`git reset` が実行されたことも確かめる | AC-04、要件書 4.3 |
| 時間切れの間に状態が変わる | 上と同じ差し替えで、関数が戻る前に `.git/config` を書き換える（フックによる設定の変更にあたる）。`*GitStateError` の `Parts` が `config` を含み、`StopKind` が `git-state-changed` で、`git reset` が実行されず、stage が残ることを確かめる | AC-04 |
| 時間切れの後の比較・`git reset` の失敗 | 上と同じ差し替えに加え、commit の後の `git config --list` を出力の上限を超える結果に差し替える場合と、`git reset` を失敗に差し替える場合とで、どちらも `StopKind` が `git-failed` になることを確かめる。前者では `git reset` が実行されないことも確かめる | AC-04 |

- **差し替える理由:** 本物の pre-commit フックで `sleep` すると、時間切れで `git` を止めても子孫の `sleep` が出力のパイプを持ち続け、テストの実行がその終わりまで待たされる（5 章の残余リスクと同じ理由。テスト用の runner には `WaitDelay` がない、`test_helpers_git.go:353`）。そのため、時間切れの経路は `git commit` を差し替えて確かめる。フックが実行されることは、本物のフックを使う既存のテストが確かめる（3.3 節）。
- **`ctx` の独立性（要件書 4.3）:** 2 つ目のテストで commit の `ctx` は実際に期限切れになる。`Worktree.commit` が commit の `ctx` を `undoStage` に渡すと、`CheckState` が `git-state-changed`（`config`）で止まり、`git reset` は実行されないので、このテストは失敗する（6 章）。`undoStage` の呼び出しの残り時間が 2 分以内であることを見るだけでは、この誤りは見つからない（[design_handoff.md](design_handoff.md) H-02）。
- **エラーの確かめ方:** エラーは `errors.Is`・`errors.AsType` と `StopKind` で確かめ、エラーの文字列とは照合しない（`CLAUDE.md`「Testing Strategy」）。診断の文言 `commit timed out` は、変更しない `gitFailure` と規則の名前 `commit` から作られる。これらが変わらないことは、7.4 節の `diff` 検証で確かめる。

### 7.2. 統合テスト戦略

N/A。CLI の契約（`cmd/fixprguard`）と、停止の種類から出力と終了コードへの対応は変えない。既存の `cmd/fixprguard` のテストがそのまま通ることを、グリーンゲートで確かめる。

### 7.3. セキュリティテスト戦略

- 2 分の制限時間が `git commit` 以外に残ることは、7.1 節の「制限時間の範囲」のテストで確かめる（AC-02）。
- フックが実行されることは、既存の `TestFinishPostCommitTreeCheck` と `TestFinishStopsWhenHooksChangeConfig` で確かめる（AC-03、3.3 節）。

### 7.4. 検証の対応

| AC | 検証の方法 |
|---|---|
| AC-01 | ユニットテスト（7.1 節「制限時間の範囲」） |
| AC-02 | ユニットテスト（7.1 節「制限時間の範囲」） |
| AC-03 | 既存のユニットテスト（3.3 節）。グリーンゲートで通ることを確かめる |
| AC-04 | ユニットテスト（7.1 節の時間切れの 3 つ）。診断の文言は `diff` 検証（記録した diff を読む）で確かめる。比べるパスは `internal/fixprguard/gitstate.go` と `internal/fixprguard/worktree.go` で、`gitFailure` と規則の名前 `commit` が変わっていないことを読む |
| AC-05 | `diff` 検証（記録した diff を読む）。比べるパスは `internal/fixprguard/types.go`・`.claude/commands/fixpr.md`・`.claude/commands/runpr.md` で、差分がないことを確かめる |
| AC-06 | 手動確認（PR レビューでガイドの記述を読む） |

### 7.5. 壊し確認

実装の際に次を一時的に入れ、対応するテストが失敗することを確かめ、コミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。

- `Worktree.commit` が `gitTimeout` を使う（「制限時間の範囲」が失敗する）。
- `gitRaw` が `commitTimeout` を使う（「制限時間の範囲」が失敗する）。
- `Worktree.commit` が commit 用の `ctx` を `undoStage` に渡す（「時間切れで stage を取り消す」が失敗する）。
- `undoStage` の `CheckState` を飛ばす（「時間切れの間に状態が変わる」が失敗する）。

## 8. 実装優先順位

1 つの PR で実装する。

1. **フェーズ 1: 制限時間の分離とテスト**
   - `gitRouter` に期限の記録と呼び出しの差し替えを足す。
   - 制限時間を引数で受け取る関数、`commitTimeout` の定数とフィールド、`Worktree.commit` の変更を入れる。
   - 7.1 節のテストを足し、壊し確認をする。
2. **フェーズ 2: ガイドの更新**
   - 3.4 節の内容をガイドに書く。
3. 最後に、グリーンゲート（`make test && make lint`）を通し、7.4 節の `diff` 検証を記録する。

実装 PR のマージの後、利用者が最新の `main` から `make install-fixprguard` で再インストールする。プロトコル番号は変えないので、コマンドの文書との組み合わせはどちらの版でも動く（要件書の「要件定義の際に決めたこと」）。

## 9. 将来の拡張性

- 別の `git` 呼び出しに長い制限時間が必要になったときは、同じ関数に別の値を渡す。既定の経路は 2 分のままなので、長くする呼び出しは 1 つずつ明示して選ぶことになる。
- フックが起動した子孫のプロセスを時間切れで止めるには、`git` 用の runner をプロセスグループで動かす必要がある。`git` のすべての呼び出しに影響するので、別のタスクで検討する（5 章の残余リスク）。
- pre-commit フックの高速化は本タスクの対象外である（要件書 2.3 節）。高速化しても、30 分は上限として残る。
