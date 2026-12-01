# アーキテクチャ設計書：fixprguard finish の commit 専用制限時間の導入

## Document Status

| Item | Value |
|---|---|
| Status | `approved` |
| Created | 2026-12-01 |
| Review date | 2026-12-01 |
| Reviewer | isseis |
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

- **長い制限時間の範囲:** 長い制限時間は呼び出し 1 か所に閉じる。制限時間を引数で受け取る非公開の関数を足し、既存の `git`・`gitRaw` は今のシグネチャのまま、それらに `gitTimeout` を渡すだけにする。30 分を渡すのは `Worktree.commit` の 1 か所だけである。既定の経路が 2 分のままなので、今後足される `git` 呼び出しも何もしなければ 2 分になる（要件書 4.5、[design_handoff.md](design_handoff.md) H-01）。
- **時間切れの後片付け:** commit の期限に巻き込まない。commit 用の `ctx` は、制限時間を掛ける関数の中だけで作って閉じる。`undoStage` には `Finish` から受け取った `ctx` をそのまま渡すので、`undoStage` の各 `git` 呼び出しには新しい 2 分の制限時間が掛かる（要件書 4.3）。
- **停止の分類とメッセージ:** 変えない。時間切れの分類は既存の `gitFailure` に任せ、規則の名前も `commit` のままにする。停止の種類（`git-failed`・`git-state-changed`）、標準エラーの診断（`commit timed out`）、終了コード、プロトコル番号はどれも変わらない（AC-04、AC-05）。
- **フック:** 飛ばさない。`git commit` の引数は変えず、`--no-verify` などを足さない（AC-03）。

**設計の際に決めたこと（2026-12-01）:**

- **commit の制限時間の持ち方:** `Worktree` に非公開フィールド `commitLimit` を持たせ、`NewWorktree` が定数 `commitTimeout`（30 分）で設定する。`Worktree.commit` はこのフィールドの値を制限時間として渡す。
  - 理由: 要件書 4.3 の「commit の時間切れの後の `undoStage` が commit の期限に巻き込まれない」ことを自動テストで確かめるには、commit の `ctx` を実際に期限切れにする必要がある。フィールドなら、テストは自分の `Worktree` だけで値を短くできる。`t.Parallel` のほかのテストにも影響しない。
  - 採らなかった案: パッケージの定数だけにする案（30 分を待たずに、commit の `ctx` から `undoStage` の `ctx` を作る誤りを見つける方法がない）。パッケージ変数をテストで差し替える案（並列のテストと衝突する）。
  - 人が選んだ。
  - ADR: なし。`fixprguard` の内部構造とテストの組み立て方で、ほかのタスクや構成要素を縛らない。
- **ガイドの制限時間の確かめ方:** ガイドに書く制限時間（30 分・2 分）は、`cmd/fixprguard/docs_test.go` で実装の定数と照合せず、PR レビューで読んで確かめる（`manual`）。
  - 理由: `docs_test.go` は既存の制限時間の記述（`interaction-limits` の 2 分、`review-state` の 15 分など）をどれも照合していない。値はめったに変わらない。照合するには、`cmd/fixprguard` から非公開の定数を参照する手段を足す必要があり、手間が誤りの害に見合わない（`CLAUDE.md`「Testing Strategy」の文書テストの規則）。
  - 採らなかった案: 定数を参照できるようにして `docs_test.go` で照合する案。
  - 人が選んだ。
  - ADR: なし。本タスクの検証方法の選択で、ほかのタスクを縛らない。
- **commit の途中で `finish` が外から止められる危険の扱い:** 受け入れる。`fixprguard` にシグナルの処理は足さず、`/fixpr` のコマンドの定義も変えない。ガイドに、止められた後の確かめ方と片付け方を書く（3.4 節、4 章）。
  - 理由: 要件書 2.3 節はコマンドの定義を変えないと決めており、シグナルの処理を足すと要件書の決定を変えることになる。危険は、利用者が手順に従えば片付けられる。
  - 採らなかった案: `fixprguard` がシグナルを受けたら `undoStage` を実行する案（範囲が広がり、要件書の変更が要る）。要件書を `draft` に戻して残余リスクを足す案。
  - `/fixpr` が `finish` を十分に長い制限時間で実行するようにする変更は、本タスクの外で扱う。
  - 人が選んだ。
  - ADR: なし。`fixprguard` と本タスクの中で閉じる判断である。

### 1.1. 申し送りへの対応

| 項目 | 採った方法 |
|---|---|
| H-01（`git commit` だけに専用の制限時間を掛ける構造） | 制限時間を引数で受け取る非公開の関数（`git` 用と `gitRaw` 用の 2 つ）を足し、`git`・`gitRaw` はシグネチャと既定の 2 分を変えずにそれらを呼ぶ。30 分は `Worktree.commit` からだけ渡す（3.2 節）。30 分は `makeTimeout` の別名にせず、専用の定数 `commitTimeout` とする。`make` と commit の制限時間は理由が別なので、片方を変えてももう片方が変わらないようにするためである |
| H-02（実時間を待たずに検証するテスト手法） | テスト用の `gitRouter` に、各呼び出しが受け取った `ctx` の期限の記録と、指定した呼び出しを差し替える仕組みを足す。期限の範囲を確かめるテストと、`commitLimit` を短くして commit の `ctx` を実際に期限切れにするテスト（3 つ）の 2 系統を置く（7 章） |
| H-03（ガイドの記述を文書テストで照合するか） | 照合しない。PR レビューで読んで確かめる（上の「設計の際に決めたこと」） |

### 1.2. 概念モデル

矢印 A → B は「A が B を、ラベルの制限時間で実行する」を表す。緑のノードが、本タスクで制限時間が変わる呼び出しである。`undoStage` がいつ呼ばれるかは 6 章に示す。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    FIN["Worktree.Finish"]
    MAKE["Worktree.runMake"]
    GIT["Worktree.git・gitRaw 経由の git"]
    COMMIT["Worktree.commit の git commit"]
    UNDO["Worktree.undoStage"]

    FIN -->|"makeTimeout（30 分）"| MAKE
    FIN -->|"gitTimeout（2 分）"| GIT
    FIN -->|"commitLimit（30 分）"| COMMIT
    UNDO -->|"gitTimeout（2 分、呼び出しごとに新しく）"| GIT

    class FIN,MAKE,GIT,UNDO process
    class COMMIT enhanced

    subgraph Legend["Legend"]
        L1["制限時間が変わらない処理"]
        L2["制限時間が変わる呼び出し"]
    end
    class L1 process
    class L2 enhanced
```

## 2. システム構成

### 2.1. 全体構成

構成要素とその関係は変わらない。`cmd/fixprguard` が `fixprguard.NewWorktree`（`internal/fixprguard/worktree.go:70-75`）で `Worktree` を作り（`cmd/fixprguard/main.go:410`）、`finish` サブコマンドが `Worktree.Finish` を呼ぶ。変わるのは `internal/fixprguard` の中で、`git commit` に渡す制限時間だけである。

`NewWorktree` は `Worktree` のフィールド `commitLimit` に定数 `commitTimeout` を設定する（3.2 節）。次の図は、`git` を起動するまでの呼び出しの関係を示す。矢印 A → B は「A が B を呼ぶ」を表し、ラベルは渡す制限時間である。関数名 `gitWithin`・`gitRawWithin` は仮の名前で、実際の名前は実装計画で決める。

```mermaid
flowchart LR
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;

    CLI["cmd/fixprguard finish"]
    FIN["Worktree.Finish"]
    COMMIT["Worktree.commit"]
    GIT["Worktree.git"]
    RAW["Worktree.gitRaw"]
    WITHIN["Worktree.gitWithin（仮）"]
    RAWW["Worktree.gitRawWithin（仮）"]
    RUN["gitRun（cmdrunner.Runner）"]

    CLI --> FIN
    FIN --> COMMIT
    COMMIT -->|"commitLimit"| WITHIN
    GIT -->|"gitTimeout"| WITHIN
    RAW -->|"gitTimeout"| RAWW
    WITHIN --> RAWW
    RAWW --> RUN

    class CLI,FIN,GIT,RAW,RUN process
    class COMMIT,WITHIN,RAWW enhanced

    subgraph Legend["Legend"]
        L1["シグネチャと振る舞いを変えない処理"]
        L2["本タスクで足す・振る舞いを変える処理"]
    end
    class L1 process
    class L2 enhanced
```

`Worktree.git`・`Worktree.gitRaw` は、本体が新しい関数を呼ぶだけになるが、シグネチャと振る舞い（2 分の制限時間）は変わらない。`Worktree.Finish` から `git` を起動するまでのデータの流れ（`ctx` と制限時間の受け渡し）は 6 章の処理フローに示す。図を分けて描くほどの新しい流れはないので、シーケンス図は省く。

### 2.2. コンポーネント配置

新しいパッケージやファイルは足さない。変更は `internal/fixprguard` の既存ファイルと、そのテスト、ガイドに閉じる（3.1 節）。

## 3. コンポーネント設計

### 3.1. 変更するファイルと責務

| ファイル | 変更 | 責務 |
|---|---|---|
| `internal/fixprguard/gitstate.go` | 変更 | 制限時間を引数で受け取る非公開の関数 `gitWithin`・`gitRawWithin`（仮の名前）を足し、`git`・`gitRaw` はそれらに `gitTimeout` を渡すだけにする。`git`・`gitRaw`・`gitFailure` のシグネチャと振る舞いは変えない（AC-02、AC-04） |
| `internal/fixprguard/worktree.go` | 変更 | 定数 `commitTimeout`（30 分）を足し、`Worktree` に非公開フィールド `commitLimit` を足して `NewWorktree` で設定する。`Worktree.commit` は `git commit` をこのフィールドの制限時間で `gitWithin` に渡し、失敗をこれまでどおり `undoStage` に渡す（AC-01、AC-03、AC-04） |
| `internal/fixprguard/test_helpers_git.go` | 変更 | `gitRouter` に、各呼び出しが受け取った `ctx` の残り時間の記録と、指定した `git` 呼び出しを関数で差し替える仕組みを足す（7 章） |
| `internal/fixprguard/worktree_flow_test.go` | 変更 | 制限時間と時間切れのテストを足す（7.1 節） |
| `docs/dev/guides/fixprguard_guide.md` | 変更 | `finish` の制限時間と時間切れの扱いを書く（3.4 節、AC-06） |

変えないもの:

- `internal/fixprguard/types.go:21` の `Protocol`（`9`）、`.claude/commands/fixpr.md`、`.claude/commands/runpr.md`（AC-05）。
- `internal/fixprguard/errors.go`（停止の種類とその分類）と `cmd/fixprguard/main.go`（終了コードと停止の出力）。
- `gitTimeout`・`makeTimeout`・`githubTimeout`（`internal/fixprguard/github.go:23`）の値と、無視されるファイルの走査の制限時間（`ignored.go:195`）。

`Worktree` を作るのは `NewWorktree` だけである（`cmd/fixprguard/main.go:410`、`cmd/fixprguard/test_helpers.go:218,228,247`、`internal/fixprguard/test_helpers_git.go:357`、`internal/fixprguard/worktree_test.go:27`。`Worktree{` の複合リテラルはない。`65b25d86` で `grep` して確かめた）。そのため、新しいフィールドがゼロ値のまま使われる経路はない。

### 3.2. 型と定数

関数名 `gitWithin`・`gitRawWithin` は仮の名前で、実際の名前は実装計画で決める。

```go
const (
	// gitTimeout bounds every git call but finish's git commit (unchanged).
	gitTimeout = 2 * time.Minute

	// commitTimeout is the default bound of finish's git commit, which runs
	// the pre-commit hooks (tests and lint).
	commitTimeout = 30 * time.Minute
)

type Worktree struct {
	dir     WorktreeDir
	gitRun  cmdrunner.Runner
	listRun cmdrunner.Runner
	makeRun cmdrunner.Runner
	rand    io.Reader
	// commitLimit bounds git commit; NewWorktree sets it to commitTimeout,
	// and only tests in this package set another value.
	commitLimit time.Duration
}

// gitRawWithin runs git behind cmdrunner.GitHardening under timeout and
// returns the runner's error unchanged (the body gitRaw has today).
func (w *Worktree) gitRawWithin(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error)

// gitWithin is gitRawWithin with a failure turned into ErrGitFailed naming
// rule (the body git has today).
func (w *Worktree) gitWithin(ctx context.Context, timeout time.Duration, rule string, args ...string) ([]byte, error)
```

- `gitRaw` は `gitRawWithin` に、`git` は `gitWithin` に `gitTimeout` を渡すだけになる。シグネチャは変わらない。`git`・`gitRaw` を呼ぶ既存の箇所（`configList`・`gitConfig`・`undoStage` など）は何も変えずに 2 分のままである。
- `Worktree.commit` は `gitWithin` に `w.commitLimit` と規則の名前 `commit` を渡す。失敗は今と同じく `gitFailure` で `ErrGitFailed` になり、これまでどおり `undoStage(ctx, base, …)` に渡る。規則の名前と `gitFailure` は変えないので、時間切れの診断は今と同じ `commit timed out` になる（`gitstate.go:463-466`）。
- 制限時間を掛けた `ctx` は `gitRawWithin` の中で作り、戻る前に `cancel` する。`undoStage` には、`Worktree.commit` が受け取った `ctx` をそのまま渡す。

定数 `commitTimeout` もフィールド `commitLimit` も公開しない。CLI の契約（サブコマンド・フラグ・出力・終了コード）に現れる値ではないからである。ガイドには利用者向けの説明として値を書く（3.4 節）。

### 3.3. 既存のテストとの関係

- `git commit` の制限時間や `gitTimeout` の値を確かめている既存のテストはない（`internal/fixprguard/*_test.go` を `gitTimeout`・`Deadline()` で `grep` して確かめた。`Deadline()` を読むのは `github_test.go:444` の `gh` 用の `deadlineRunner` だけである）。制限時間の値に依存する既存のテストはない。
- `gitstate_test.go:562,616` の `timed_out` の行は、`git config --list` の時間切れを `PartConfig` に分類する `configListFailure`（`gitstate.go:521-532`）を確かめている。本設計は `configList` の経路を変えないので、そのまま通る。
- pre-commit フックが `finish` の commit で実行されることは、既存の `TestFinishPostCommitTreeCheck`（`worktree_flow_test.go:268-334`。pre-commit フックが足した stage を検出する）と `TestFinishStopsWhenHooksChangeConfig` の `after_commit`・`after_failed_commit`（`worktree_flow_test.go:336-369`）が、本物の pre-commit フックの働きを前提に確かめている。本設計は commit の引数を変えないので、これらのテストが AC-03 の検証になる。

### 3.4. ガイドの更新（F-002）

ガイドの次の箇所に書く。文言の細部は実装計画で決める。

- **`finish` の節（ガイド 166-184 行目）:** 次を書く（AC-06）。
  1. `make fmt`・`make test`・`make lint` の各ターゲットの制限時間は 30 分である。`git commit` は pre-commit フック（テストと lint）を実行するので、専用の 30 分の制限時間で実行する。
  2. `git commit` 以外の `git` 呼び出しの制限時間は 2 分である。
  3. `git commit` が時間切れになったときの扱い。git の状態が基準値と一致し `git reset` が成功すれば、`git-failed`（標準エラーの診断は `commit timed out`）で止まり、stage を取り消して作業ツリーの変更を残す。`git reset` が失敗した場合も `git-failed` で止まる。基準値と一致しない場合（`git-state-changed`）と、比較そのものが失敗した場合（`git-failed`）は、stage を取り消さない。ただし、post-commit フックが止まった場合などには、`git` が commit を作り `HEAD` を進めた後で時間切れにより止められることがある。この比較は `HEAD` を比べないので、`git reset` は残った commit に対して成功し、作業ツリーは変更のない状態に見える。そのため、`commit timed out` で止まった後も、5 項と同じ方法で commit が残っていないことを確かめ、残っていれば同じく取り消す。
  4. 時間切れで止めるのは `git` だけで、フックが起動したプロセスは動き続けることがある。作業ツリーを確かめたり片付けたりする前に、フックのプロセスが残っていないことを確かめる（5 章の残余リスク）。
  5. `finish` が外から止められた場合（呼び出し元の制限時間など）は、`git commit` とフックのプロセスが残って動き続け、後から commit を作ることがある。まず、それらのプロセスが終わったことを確かめる。そのうえで、stage が残っていないことと、`finish` が commit を作っていないことを確かめる。commit を作ったかどうかは、`/fixpr` が停止の後にするのと同じく（`.claude/commands/fixpr.md:877-880`）、まず今のブランチが基準値のブランチであることを確かめ（別のブランチなら戻る）、そのうえで `HEAD` を基準値の commit と比べ、最新の commit の件名をラウンドの件名と比べて見分ける。`HEAD` が基準値の commit と異なれば、件名が一致しなくても commit が作られたものとして扱う。`commit-msg` フックが件名を書き換えることがあるからである。件名が一致しないときは、その commit を取り消す前に利用者が中身を確かめる。リモートのブランチより先に進んだ commit の数では見分けない。上流のブランチがないと数が出ず、push していない正当な commit も数に入るからである。残っていれば、作業ツリーの変更を残したまま取り消す。取り消した後は、次の `begin` が `dirty-work-tree` で止まるので、修正を調べて捨てるか commit してからやり直す。取り消しの具体的なコマンドは実装計画で決める（4 章、5 章）。
- **8 章の表の `git-failed` の行（ガイド 685 行目）:** 対処に、`commit timed out` で止まった後は、ふつうは変更が作業ツリーに残っており、次の `begin` が `dirty-work-tree` で止まることと、その片付け方を足す。本タスクのきっかけの事故（要件書の背景）で、利用者が手で片付けた状況にあたる。あわせて、`git` が commit を作った後で止められた場合は作業ツリーに変更が残らず、次の `begin` が止まらずにその検証されていない commit を基準値に取り込むことと、そのため `finish` の節の 3 項と 5 項の方法で commit が残っていないことを確かめることを足す。
- `build-checks-failed` の行には制限時間を書き足さない。`finish` の節に 30 分を書けば足り、行の条件（どのターゲットが失敗したか）は変わらないからである。

## 4. エラーハンドリング設計

新しいエラー型、停止の種類、メッセージの形は足さない。`git commit` の失敗は、制限時間によらず今と同じ経路で扱う。

| 状況 | エラー | 停止の種類（標準出力の `stop`） | stage |
|---|---|---|---|
| 30 分を超え、`undoStage` の `CheckState` が一致し `git reset` が成功 | `ErrGitFailed`（`commit timed out`） | `git-failed` | 取り消す。作業ツリーの変更は残す |
| 30 分を超え、`CheckState` が状態の変化を見つけた | `*GitStateError`（`parts` 付き）と上のエラーの `errors.Join` | `git-state-changed` | 取り消さない（`git reset` を実行しない） |
| 30 分を超え、`CheckState` が `ErrGitFailed` で失敗 | `ErrGitFailed` | `git-failed` | 取り消さない |
| 30 分を超え、`git reset` が失敗 | `ErrGitFailed` | `git-failed` | 取り消せていない |
| 30 分以内にフックが失敗した（今と同じ） | `ErrGitFailed`（`commit failed`。出力が 64 MiB を超えたときは `commit output over the cap`） | 上の 4 行と同じ分岐 | 上の 4 行と同じ |
| `finish` のプロセスが外から止められた | なし（`fixprguard` は何も出力しない） | なし | 残ることがある。`git` のプロセスが残って commit を作ることもあり、その commit は `checkCommit` を通っていない |

- 表の時間切れの行の「stage」の列は index の扱いである。`git` が commit を作り `HEAD` を進めた後で時間切れにより止められた場合も、`undoStage` の `CheckState` は `HEAD` を比べないので（`worktree.go:447-453`）、1 行目の経路で `git reset` が成功し、残った commit は取り消されない。その commit は `checkCommit` を通っておらず、作業ツリーが変更のない状態に見えるので、次の `begin` が基準値に取り込む。`undoStage` は変えず（AC-04）、ガイドに確かめ方と片付け方を書く（3.4 節）。
- 停止の種類は `StopKind`（`internal/fixprguard/errors.go:114`）が決める。`ErrGitStateChanged` を `ErrGitFailed` より先に調べるので（`errors.go:124-125,142-143`）、2 行目は `git-state-changed` になる。CLI は標準エラーにエラーの文字列を書き、終了コード `1` で止まる（`cmd/fixprguard/main.go:347-359`）。`errors.Join` で結んだエラーの文字列は改行で区切られるので、表の 2 行目と 4 行目の診断は 2 行になる。
- `gitFailure` は `git` の標準エラーを捨てる（`gitstate.go:463-471`）。そのため、フックが失敗したときの診断は `commit failed` だけで、どのフックかは分からない。これは今と同じである。制限時間が延びると、フックの失敗が時間切れより先に起きやすくなり、この診断を見る機会が増える。
- 表の最後の行（`finish` が外から止められる場合）の状況は今も起こりうるが、起こりうる時間が長くなる。
  - 今は、フックがハングしても `fixprguard` が 2 分で自分から止まり、`undoStage` が後片付けをする。
  - 30 分にすると、`finish` 全体（`make` の 3 つのターゲットと commit）の時間が呼び出し元の制限時間を超えやすくなり、commit の途中で外から止められることがありうる。`make` の途中で止められた場合は stage が残らないが、commit の途中では残りうる。
  - `main` はシグナルを扱わない（`cmd/fixprguard/main.go:194`）。`/fixpr` が `finish` を実行するときの制限時間は、コマンドの定義に書かれていない（`.claude/commands/fixpr.md:860-861`）。コマンドの定義は本タスクで変えない（要件書 2.3 節）ので、ガイドに確かめ方と片付け方を書く（3.4 節）。
  - `finish` は止められたときに commit の SHA を返さない。しかし、止められた後に `git` が commit を作り終えると、作業ツリーは変更のない状態になり、次のラウンドの `begin` がその commit を基準値に取り込む。そのラウンドの commit を push すると、検証されていない commit も一緒に push される。そのため、片付けでは stage だけでなく、`finish` が commit を作っていないことも確かめる（3.4 節）。

## 5. セキュリティ考慮事項

- **`docs/dev/security.md` の適用:** N/A（要件書 4.2 節）。
- **新しい信頼の境界:** なし。外部入力の検査は変えない（要件書 3.2 節）。
- **開発ツールのガード（[ADR-0015](../../dev/adr/0015-untrusted-review-threads.md)）:** 弱めない。
  - pre-commit フックを飛ばさない（3.3 節、AC-03）。
  - 2 分の制限時間は、`git commit` 以外のすべての `git` 呼び出しに残る。既定の経路（`git`・`gitRaw`）が 2 分のままなので、`git config --list` が FIFO で止まる場合（ガイド 616 行目）の上限は広がらない。無視されるファイルの走査（ガイド 753 行目）は別の経路（`listRun`）で、その制限時間 `defaultTargetLimits.timeout`（`ignored.go:195`）も変えない（AC-02）。
  - commit の前後の `CheckState`、`undoStage` の状態比較、`checkCommit` の検証は変えない。
- **残余リスク:**
  - フックがハングしたとき、`finish` が `git-failed` で止まるまでの最大の待ち時間が 2 分から 30 分に延びる（`make` の各ターゲットと同じ上限）。
  - 時間切れで止めるのは直接の子プロセスの `git` だけである（`git` 用の runner はプロセスグループを使わない。`cmd/fixprguard/main.go:208`、`internal/cmdrunner/runner.go:143-156` の `runDirect` は直接の子だけを止める）。フックが起動した子孫のプロセス（後に続くフックを含む）は、止めた後も動き続けうる。それらは `undoStage` の比較の後に作業ツリーを書き換えたり、`git reset` と競合して失敗させたりしうる。これは 2 分の今も同じであり、本タスクでは変えない（要件書 4.2 節）。ガイドで、片付けの前にフックのプロセスが残っていないことを確かめるよう書く（3.4 節）。
  - commit の途中で `finish` が外から止められると、stage が残ったり、検証されていない commit がローカルに残ったりしうる（4 章の最後の行）。利用者が片付けずに次のラウンドに進むと、その commit は次のラウンドの push に含まれうる。ガイドで片付け方を書く（3.4 節）。
  - `git commit` が commit を作った後で時間切れにより止められると、`undoStage` は `HEAD` を比べないので、`git-failed` で止まっても検証されていない commit がローカルに残りうる（4 章の注記）。これは 2 分の今も同じである。`undoStage` に `HEAD` の比較を足すことは、時間切れの振る舞いを現行のまま保つ AC-04 の範囲を超えるので、本タスクでは行わない。ガイドで、`commit timed out` で止まった後も commit が残っていないことを確かめるよう書く（3.4 節）。
  - 脅威の構成は変わらないので、脅威モデルの図は省く。

## 6. 処理フロー詳細

`finish` の commit から後の流れを示す。矢印 A → B は「A の次に B を実行する」を表す。分岐のラベルは前の処理の結果である。

```mermaid
flowchart TD
    classDef process fill:#fff1e6,stroke:#ff7f0e,stroke-width:1px,color:#8a3e00;
    classDef enhanced fill:#e8f5e8,stroke:#2e8b57,stroke-width:2px,color:#006400;
    classDef problem fill:#ffe6e6,stroke:#d62728,stroke-width:2px,color:#7b0000;

    STAGE["stage と確認<br>（各 git は 2 分）"]
    COMMIT["Worktree.commit の git commit<br>（commitLimit: 30 分）"]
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

`undoStage` の `CheckState` は、commit の期限を持つ `ctx` ではなく `Finish` が受け取った `ctx` で動く。もし commit の期限切れの `ctx` が渡ると、`CheckState` の最初の `git config --list` が期限切れで失敗し、`configListFailure` が設定の変化（`git-state-changed`、`parts` は `config`）と読み違える（`gitstate.go:518-520,525-526`）。7.1 節の「時間切れで stage を取り消す」のテストは、この誤りを見つけるためのものである（7.5 節の壊し確認で確かめる）。

## 7. テスト戦略

### 7.1. ユニットテスト戦略

すべて `internal/fixprguard` のテストとして置く。実時間で 2 分や 30 分を待たない（要件書 4.1）。

**テスト用の仕組み（`gitRouter` の拡張）:**

- `gitRouter`（`internal/fixprguard/test_helpers_git.go:42-81`）は、`Worktree` の `gitRun` と `listRun` の両方を受け持つ。各呼び出しで、受け取った `ctx` の期限までの残り時間を、呼び出しの名前（`Calls` と同じ形）とともに記録する。期限がない呼び出しは、期限なしと分かる値で記録する。方式は `github_test.go:429-451` の `deadlineRunner` と同じである。残り時間は各呼び出しの始まりで測る。制限時間は呼び出しごとに新しく掛かるので、`Finish` が長くかかっても値は縮まない。
- 呼び出しの名前で選んだ `git` 呼び出し（例: `git commit`）を、本物の `git` の代わりにテストの関数で処理できるようにする。その関数は `ctx` を受け取り、出力とエラーを返す。差し替えはその名前のすべての呼び出しに効く。後の呼び出しだけを差し替えたいときは、先の差し替え関数の中で次の差し替え（または既存の `ConfigList`）を設定する。既存の `Before` と `ConfigList`（`test_helpers_git.go:47-52,74-79`）は、それを使う既存のテストを変えないために残す。
- 時間切れを起こす差し替え関数は、まず `ctx` を確かめる。期限がないか、残り時間がテストで設定した短い `commitLimit` を超えているときは、待たずにテストを失敗させてエラーを返す。そうでなければ、`ctx` の期限切れか、テスト側の上限（例: 30 秒）の早いほうまで待つ。期限切れなら `ctx.Err()` を包んだエラーを返す（`gitFailure` が `timed out` と分類するのは `context.DeadlineExceeded` を包むエラーだけである。`gitstate.go:464`）。上限に達したら、テストを失敗させてエラーを返す。こうして、テストが長く待つことはない。

**テスト:**

| テスト | 確かめること | AC |
|---|---|---|
| 制限時間の範囲 | 実際の `git` で成功する `Finish` を実行し、`git commit` の残り時間が 30 分以下で、かつ 29 分より大きいことを確かめる。ほかのすべての `git` 呼び出し（無視されるファイルの走査を含む）の残り時間が 2 分以下で、かつ 1 分より大きいことを確かめる。期待する範囲は、実装の定数ではなく AC-01・AC-02 の値（30 分・2 分）から決める。定数の値を誤って変えたときに、期待する範囲が一緒に動かないようにするためである。`Begin`（`git status` を実行する `CheckClean` を含む）・`Inspect`・`Push`・`PushReviewed` の呼び出し（`status`・`ls-remote`・`push`・`symbolic-ref` など）も、残り時間が同じ 2 分の範囲にあることを確かめる | AC-01、AC-02 |
| 時間切れで stage を取り消す | `commitLimit` を短くした `Worktree` で、`git commit` を上の差し替え関数にする（フックのハングにあたる）。`Finish` が `ErrGitFailed` を返して `*GitStateError` を含まず、`StopKind` が `git-failed` であること、`git reset` が実行されて stage が取り消され、作業ツリーの変更（修正したファイルの内容）が残っていることを確かめる。`git commit` より後の `git` 呼び出し（`CheckState` の `config --list` など）と `git reset` の残り時間が、上と同じく 2 分の範囲にあることも確かめる。CLI が標準エラーに書く診断（エラーの文字列）が `commit timed out` を含むことも確かめる | AC-02、AC-04、要件書 4.3 |
| 時間切れの間に状態が変わる | 上と同じ差し替えで、関数が戻る前に `.git/config` を書き換える（フックによる設定の変更にあたる）。`*GitStateError` の `Parts` が `config` を含み、`StopKind` が `git-state-changed` で、`git reset` が実行されず、stage が残ることを確かめる。エラーの文字列が `commit timed out` を含むことも確かめる | AC-04 |
| 時間切れの後の比較・`git reset` の失敗 | 上と同じ差し替えに加え、次の 2 つの場合を確かめる。(1) 差し替え関数が戻る前に `ConfigList` を設定し、commit より後の `git config --list` だけを、`cmdrunner.ErrOutputTooLarge` を包むエラーにする。(2) `git reset` を失敗に差し替える。どちらも `StopKind` が `git-failed` になることと、(1) では `git reset` が実行されないことを確かめる | AC-04 |

- **差し替える理由:** 本物の pre-commit フックで `sleep` すると、時間切れで `git` を止めても子孫の `sleep` が出力のパイプを持ち続け、テストの実行が `sleep` の終わるまで待たされる（5 章の残余リスクと同じ理由。テスト用の runner には `WaitDelay` がない、`test_helpers_git.go:353`）。そのため、時間切れの経路は `git commit` を差し替えて確かめる。フックが実行されることは、本物のフックを使う既存のテストが確かめる（3.3 節）。
- **`ctx` の独立性（要件書 4.3）:** 2 つ目のテストで commit の `ctx` は実際に期限切れになる。このテストは、`undoStage` が `git reset` まで進み、`git-failed` で止まることを確かめる。commit の `ctx` が `undoStage` に渡る誤りでは、`CheckState` が `git-state-changed`（`config`）で止まり、`git reset` は実行されない（6 章）。テストがこの誤りを見つけることは、7.5 節の壊し確認で確かめる。`undoStage` の呼び出しの残り時間が 2 分以内であることだけを見る方法は採らない。commit の `ctx` から作った `ctx` も 2 分以内の期限を持つからである（[design_handoff.md](design_handoff.md) H-02）。
- **エラーの確かめ方:** エラーの種類は `errors.Is`・`errors.AsType` と `StopKind` で確かめる（`CLAUDE.md`「Testing Strategy」）。診断の文言 `commit timed out` は、CLI が標準エラーに書く出力の契約（ガイド 8 章）であり、エラーの種類を選ぶための照合ではない。そのため、CLI の診断の語を確かめる既存のテスト（`cmd/fixprguard/main_test.go:137-213`）と同じく、文言に語が含まれるかを確かめる。CLI はエラーの文字列をそのまま標準エラーに書く（`cmd/fixprguard/main.go:348`）ので、`Finish` のエラーの文字列で確かめれば足りる。

### 7.2. 統合テスト戦略

N/A。CLI の契約（`cmd/fixprguard`）と、停止の種類から出力と終了コードへの対応は変えない。既存の `cmd/fixprguard` のテストがそのまま通ることを、グリーンゲートで確かめる。

### 7.3. セキュリティテスト戦略

- 2 分の制限時間が `git commit` 以外に残ることは、7.1 節の「制限時間の範囲」と「時間切れで stage を取り消す」のテストで確かめる（AC-02）。
- フックが実行されることは、既存の `TestFinishPostCommitTreeCheck` と `TestFinishStopsWhenHooksChangeConfig` で確かめる（AC-03、3.3 節）。

### 7.4. 検証の対応

| AC | 検証の方法 |
|---|---|
| AC-01 | ユニットテスト（7.1 節「制限時間の範囲」） |
| AC-02 | ユニットテスト（7.1 節「制限時間の範囲」「時間切れで stage を取り消す」） |
| AC-03 | 既存のユニットテスト（3.3 節）。グリーンゲートで通ることを確かめる |
| AC-04 | ユニットテスト（7.1 節の時間切れの 3 つ） |
| AC-05 | `diff` 検証（記録した diff を読む）と既存の文書テスト。比べるパスは `.claude/commands/fixpr.md`・`.claude/commands/runpr.md` で、パスの diff が空であることを確かめる。プロトコル番号は、既存の `TestDocumentedProtocolMatches`（`cmd/fixprguard/docs_test.go:506`）が、これらの文書の `--protocol` と `Protocol` の一致を確かめる。文書が変わらずにこのテストが通れば、`Protocol` も変わっていない |
| AC-06 | 手動確認（PR レビューでガイドの記述を読む） |

### 7.5. 壊し確認

実装の際に次を一時的に入れ、括弧内のテストが失敗するかを確かめ、結果をコミットメッセージに記録する（`CLAUDE.md`「Testing Strategy」）。

- `Worktree.commit` が `gitTimeout` を使う（確かめるテスト: 「制限時間の範囲」と時間切れの 3 つ）。
- `gitRaw` または `git` が `commitLimit` や `commitTimeout` を使う（確かめるテスト: 「制限時間の範囲」）。
- 定数 `commitTimeout` を 10 分にする（確かめるテスト: 「制限時間の範囲」）。
- `Worktree.commit` が commit 用の `ctx` を `undoStage` に渡す（確かめるテスト: 「時間切れで stage を取り消す」）。
- `undoStage` の `CheckState` を飛ばす（確かめるテスト: 「時間切れの間に状態が変わる」）。

## 8. 実装優先順位

1 つの PR で実装する。

1. **フェーズ 1: 制限時間の分離とテスト**
   - `gitRouter` に期限の記録と呼び出しの差し替えを足す。
   - 制限時間を引数で受け取る関数、定数 `commitTimeout` とフィールド `commitLimit`、`Worktree.commit` の変更を入れる。
   - 7.1 節のテストを足し、壊し確認をする。
2. **フェーズ 2: ガイドの更新**
   - 3.4 節の内容をガイドに書く。
3. 最後に、グリーンゲート（`make test && make lint`）を通し、7.4 節の `diff` 検証を記録する。

実装 PR のマージの後、利用者が最新の `main` から `make install-fixprguard` で再インストールする。プロトコル番号は変えないので、コマンドの文書との組み合わせはどちらの版でも動く（要件書の「要件定義の際に決めたこと」）。再インストールするまでは、ガイドが 30 分と書いていても、インストールされたツールは 2 分のままである。プロトコル番号では見分けられないので、どの版かはガイド 3 章の方法（ビルドの元のコミット）で確かめる。

## 9. 将来の拡張性

- 別の `git` 呼び出しに長い制限時間が必要になったときは、`gitWithin`・`gitRawWithin`（仮の名前）に別の値を渡す。既定の経路は 2 分のままなので、長くする呼び出しは 1 つずつ明示して選ぶことになる。
- フックが起動した子孫のプロセスを時間切れで止めるには、`git` 用の runner をプロセスグループで動かす必要がある。`git` のすべての呼び出しに影響するので、別のタスクで検討する（5 章の残余リスク）。
- pre-commit フックの高速化は本タスクの対象外である（要件書 2.3 節）。高速化しても、30 分は上限として残る。

## 変更履歴

- 2026-12-01 承認（isseis、#1262）
